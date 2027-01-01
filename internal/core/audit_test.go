package core_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"pk95patch/internal/core"
	"pk95patch/internal/fake"
	"pk95patch/internal/model"
	"pk95patch/internal/store"
)

// Regression tests of the audit of the core (12/2026).

// tamper runs the demo hosts and lets a test change what they answer.
type tamper struct {
	core.DemoRunner
	mu sync.Mutex
	f  func(host, kind string, p model.JobParams, out string) string
}

func (w *tamper) Run(h, kind string, p model.JobParams) (string, string, int, error) {
	out, log, exit, err := w.DemoRunner.Run(h, kind, p)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f != nil {
		out = w.f(h, kind, p, out)
	}
	return out, log, exit, err
}

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (k *testClock) now() time.Time {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.t
}

func (k *testClock) add(d time.Duration) {
	k.mu.Lock()
	k.t = k.t.Add(d)
	k.mu.Unlock()
}

func demoCore(t *testing.T, now time.Time) (*core.Core, *tamper, *testClock) {
	t.Helper()
	fake.JobDelay = 0
	k := &testClock{t: now}
	c := newCore(t, now)
	c.SetNow(k.now)
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	w := &tamper{DemoRunner: c.Demo}
	c.Demo = w
	return c, w, k
}

// agentHost registers an agent whose first scan answers out.
func agentHost(t *testing.T, c *core.Core, name, group, out string) string {
	t.Helper()
	reg, err := c.RegisterAgent(model.AgentRegister{Key: c.Settings().EnrollKey, AgentID: name, Hostname: name, Version: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if group != "" {
		if err := c.SetGroup([]string{reg.HostID}, group); err != nil {
			t.Fatal(err)
		}
	}
	answer(t, c, reg.HostID, model.JobScan, out)
	return reg.HostID
}

// answer takes the next job of an agent host, which must be of that kind, and reports out.
func answer(t *testing.T, c *core.Core, hostID, kind, out string) model.AgentJob {
	t.Helper()
	j, err := c.AgentPoll(context.Background(), hostID, time.Second)
	if err != nil || j.Kind != kind {
		t.Fatalf("poll: %q (%v), want %s", j.Kind, err, kind)
	}
	if err := c.AgentResult(hostID, model.AgentResult{ID: j.ID, Output: out}); err != nil {
		t.Fatal(err)
	}
	return j
}

func saveGroup(t *testing.T, c *core.Core, g model.Group) model.Group {
	t.Helper()
	g, errs, err := c.SaveGroup(g)
	if err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	return g
}

func eventCount(c *core.Core, title string) int {
	evs, _ := c.St.Events(context.Background(), "", 0, 500)
	n := 0
	for _, e := range evs {
		if e.Title == title {
			n++
		}
	}
	return n
}

func jobsOf(c *core.Core, hostID, kind string) []model.Job {
	js, _ := c.St.Jobs(store.JobFilter{HostID: hostID, Kinds: []string{kind}, Limit: 100})
	return js
}

const policyN = "Richtlinie „N“"

// The plan looks at the cluster again with fresh facts: after the scan of a node and right
// before its restart.
func TestPlanChecksClusterAgain(t *testing.T) {
	c, w, _ := demoCore(t, time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local))
	n1 := hostByName(t, c, "ceph01")
	for _, tc := range []struct {
		name, old, new, want string
		late                 bool // it happens while the guests are migrated away
	}{
		{"node down", "ceph03\t1\n", "ceph03\t0\n", "Nur 2 von 3 Knoten online", false},
		{"ceph broken", "ceph_health=ok", "ceph_health=err", "Ceph ist nicht gesund (err)", false},
		{"no answer", "tasks=0", "tasks=0\nunknown=yes", "Proxmox antwortet nicht", false},
		{"node down later", "ceph03\t1\n", "ceph03\t0\n", "Nur 2 von 3 Knoten online", true},
		{"ceph silent later", "ceph_health=noout", "ceph_health=unknown", "Ceph antwortet nicht", true},
	} {
		moved := false
		w.mu.Lock()
		w.f = func(_, kind string, p model.JobParams, out string) string {
			moved = moved || p.Action == model.PVEMigrate
			if tc.late && (!moved || kind == model.JobPVE) {
				return out
			}
			return strings.Replace(out, tc.old, tc.new, 1)
		}
		w.mu.Unlock()
		before := len(jobsOf(c, n1.ID, model.JobUpgrade))
		p, err := c.StartPlan(core.PlanRequest{Key: "ceph-prod", Mode: core.PlanMigrate, Always: true, Hosts: []string{n1.ID}}, "t")
		if err != nil {
			t.Fatal(tc.name, err)
		}
		p = runPlan(t, c, p.ID)
		if p.State != core.PlanPaused || !strings.Contains(p.Message, tc.want) {
			t.Errorf("%s: %s %q", tc.name, p.State, p.Message)
		}
		if n := len(jobsOf(c, n1.ID, model.JobUpgrade)) - before; (n == 1) != tc.late {
			t.Errorf("%s: %d upgrades", tc.name, n)
		}
		if n := len(jobsOf(c, n1.ID, model.JobReboot)); n != 0 {
			t.Fatalf("%s: node restarted", tc.name)
		}
		if _, err := c.PlanAction(p.ID, "cancel", "t"); err != nil {
			t.Fatal(err)
		}
		// put the guests and noout back for the next round
		w.mu.Lock()
		w.f = nil
		w.mu.Unlock()
		if tc.late {
			var mv []string
			for _, m := range p.Nodes[0].Moves {
				mv = append(mv, fmt.Sprintf("%s:%d:%s:ceph01", m.Type, m.ID, m.To))
			}
			_, _ = c.Enqueue(n1.ID, model.JobPVE, model.JobParams{Action: model.PVEMigrate, Moves: mv}, "t")
			waitIdle(t, c)
			_, _ = c.Enqueue(n1.ID, model.JobPVE, model.JobParams{Action: model.PVENooutUnset}, "t")
		}
		_, _ = c.Enqueue(n1.ID, model.JobScan, model.JobParams{}, "t")
		waitIdle(t, c)
	}
}

// A restart the host refuses again and again ends in one pause, not in an endless loop.
func TestPlanRestartRefused(t *testing.T) {
	c, w, _ := demoCore(t, time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local))
	n1 := hostByName(t, c, "ceph01")
	w.f = func(_, kind string, _ model.JobParams, out string) string {
		if kind == model.JobReboot {
			return "\n@@error\nNeustart zurückgestellt: auf dem Client laufen gerade Gäste oder Proxmox-Aufgaben (tasks=1).\n@@end\n"
		}
		return out
	}
	p, err := c.StartPlan(core.PlanRequest{Key: "ceph-prod", Mode: core.PlanMigrate, Hosts: []string{n1.ID}}, "t")
	if err != nil {
		t.Fatal(err)
	}
	p = runPlan(t, c, p.ID)
	if p.State != core.PlanPaused || !strings.Contains(p.Message, "5-mal zurückgestellt") {
		t.Errorf("plan %s %q", p.State, p.Message)
	}
	// first scan, one before each try
	if r, s := len(jobsOf(c, n1.ID, model.JobReboot)), len(jobsOf(c, n1.ID, model.JobScan)); r != 5 || s < 5 {
		t.Errorf("%d restarts tried, %d scans", r, s)
	}
	if a, b := eventCount(c, "Neustart zurückgestellt"), eventCount(c, "Patchplan angehalten"); a != 0 || b != 1 {
		t.Errorf("alerts: %d refused, %d paused", a, b)
	}
}

// A guest that starts after the evacuation goes away as well and comes back afterwards.
func TestPlanLateGuest(t *testing.T) {
	c, w, _ := demoCore(t, time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local))
	n1 := hostByName(t, c, "ceph01")
	evacuated, gone := false, false
	w.f = func(h, kind string, p model.JobParams, out string) string {
		if h != n1.ID {
			return out
		}
		if kind == model.JobPVE && strings.Contains(strings.Join(p.Moves, " "), "qemu:999:") {
			gone = true
			out = regexp.MustCompile(`(?m)^(qemu\t999\t\S+)\tfailed.*$`).ReplaceAllString(out, "$1\tok\t-")
		}
		if evacuated && !gone && kind == model.JobScan {
			out = strings.Replace(out, "@@guests\n", "@@guests\nqemu\t999\trunning\tneu\t0\n", 1)
		}
		evacuated = evacuated || p.Action == model.PVEMigrate
		return out
	}
	p, err := c.StartPlan(core.PlanRequest{Key: "ceph-prod", Mode: core.PlanMigrate, Hosts: []string{n1.ID}}, "t")
	if err != nil {
		t.Fatal(err)
	}
	p = runPlan(t, c, p.ID)
	i := slices.IndexFunc(p.Nodes[0].Moves, func(m core.PlanMove) bool { return m.ID == 999 })
	if p.State != core.PlanDone || i < 0 || !p.Nodes[0].Moves[i].Back {
		t.Errorf("plan %s %q moves %+v", p.State, p.Message, p.Nodes[0].Moves)
	}
}

var uptimeRe = regexp.MustCompile(`(@@uptime\n)[0-9.]+`)

// Ceph needs longer than the plan waits: "resume" must recognize the node that is back.
func TestPlanResumeAfterRestart(t *testing.T) {
	c, w, k := demoCore(t, time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local))
	n1 := hostByName(t, c, "ceph01")
	var boot time.Time
	health := "warn"
	w.f = func(_, kind string, _ model.JobParams, out string) string {
		if kind == model.JobReboot {
			boot = k.now()
		}
		if boot.IsZero() {
			return out
		}
		out = uptimeRe.ReplaceAllString(out, fmt.Sprintf("${1}%d", int(k.now().Sub(boot).Seconds())+1))
		return strings.Replace(out, "ceph_health=noout", "ceph_health="+health, 1)
	}
	p, err := c.StartPlan(core.PlanRequest{Key: "ceph-prod", Mode: core.PlanMigrate, Hosts: []string{n1.ID}}, "t")
	if err != nil {
		t.Fatal(err)
	}
	for range 40 {
		c.AdvancePlans()
		waitIdle(t, c)
		if p, _ = c.GetPlan(p.ID); p.State != core.PlanRunning {
			break
		}
		if p.Nodes[0].Step == "back" {
			k.add(11 * time.Minute)
		}
	}
	if p.State != core.PlanPaused || !strings.Contains(p.Message, "nicht gesund") {
		t.Fatalf("not paused: %s %q", p.State, p.Message)
	}
	k.add(time.Hour)
	w.mu.Lock()
	health = "noout"
	w.mu.Unlock()
	if _, err := c.PlanAction(p.ID, "resume", "t"); err != nil {
		t.Fatal(err)
	}
	if p = runPlan(t, c, p.ID); p.State != core.PlanDone {
		t.Errorf("after resume: %s %q", p.State, p.Message)
	}
}

const pveScan = "@@pve\nproduct=pve\nversion=8.3\nnode=%[1]s\ncluster=%[2]s\nquorate=yes\nvms=0\ncts=0\ntasks=0\n%[3]s\n@@pvenodes\n@@guests\n\n@@end"

func pveAgent(node, cluster, extra string) string {
	return strings.Replace(agentScan, "@@end", fmt.Sprintf(pveScan, node, cluster, extra), 1)
}

// soloPlan starts an in-place plan of a standalone agent node and answers its first scan.
func soloPlan(t *testing.T, c *core.Core) (host, plan string) {
	t.Helper()
	host = agentHost(t, c, "pve", "", pveAgent("pve", "", ""))
	c.AgentSeen(host, "1")
	p, err := c.StartPlan(core.PlanRequest{Key: "host:" + host, Mode: core.PlanInPlace, Always: true, Hosts: []string{host}}, "t")
	if err != nil {
		t.Fatal(err)
	}
	return host, p.ID
}

// waitQueued drives the plan until a job of the kind waits for the agent.
func waitQueued(t *testing.T, c *core.Core, hostID, kind string) model.Job {
	t.Helper()
	for range 100 {
		c.AdvancePlans()
		js, _ := c.St.Jobs(store.JobFilter{HostID: hostID, States: []string{model.JobQueued}})
		if len(js) > 0 && js[0].Kind == kind {
			return js[0]
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %s queued: %v", kind, kinds2(t, c, hostID))
	return model.Job{}
}

// Canceling a plan withdraws the restart that has not started yet.
func TestPlanCancelWithdrawsJob(t *testing.T) {
	c := newCore(t, time.Now())
	host, plan := soloPlan(t, c)
	for _, kind := range []string{model.JobScan, model.JobUpgrade, model.JobScan} {
		waitQueued(t, c, host, kind)
		answer(t, c, host, kind, strings.Replace(pveAgent("pve", "", ""), "@@end", "@@plan\n\n@@status\n0\n@@end", 1))
	}
	rb := waitQueued(t, c, host, model.JobReboot)
	if _, err := c.PlanAction(plan, "cancel", "t"); err != nil {
		t.Fatal(err)
	}
	if j, _ := c.St.Job(rb.ID); j.State != model.JobCanceled {
		t.Errorf("restart after the cancel: %+v", j)
	}
	if j, _ := c.AgentPoll(context.Background(), host, 10*time.Millisecond); j.ID != 0 {
		t.Errorf("handed out: %+v", j)
	}
}

// The server stopped between ending the scan and storing its report: the plan scans again.
func TestPlanLostReport(t *testing.T) {
	now := time.Now()
	c := newCore(t, now)
	host, plan := soloPlan(t, c)
	first := waitQueued(t, c, host, model.JobScan)
	first.State, first.Ended = model.JobOK, now.Unix()
	if err := c.St.FinishJob(first); err != nil {
		t.Fatal(err)
	}
	c.AdvancePlans()
	if n := len(jobsOf(c, host, model.JobScan)); n != 2 { // registration and plan
		t.Fatalf("%d scans while the report may still come", n)
	}
	c.SetNow(func() time.Time { return now.Add(3 * time.Minute) })
	waitQueued(t, c, host, model.JobScan)
	answer(t, c, host, model.JobScan, pveAgent("pve", "", ""))
	waitQueued(t, c, host, model.JobUpgrade)
	if p, _ := c.GetPlan(plan); p.State != core.PlanRunning {
		t.Errorf("plan %s %q", p.State, p.Message)
	}
}

// Two empty nodes whose upgrades end at the same moment: only one may restart.
func TestOneNodeRestartsAtATime(t *testing.T) {
	now := time.Date(2026, 11, 21, 3, 10, 0, 0, time.Local)
	c := newCore(t, now)
	g := saveGroup(t, c, model.Group{Name: "N", Mode: model.ModeAll, Start: "03:00", Duration: 120, Reboot: model.RebootNeeded, RebootPVE: true})
	ids := []string{agentHost(t, c, "a", g.ID, pveAgent("a", "cl", "")), agentHost(t, c, "b", g.ID, pveAgent("b", "cl", ""))}
	for _, id := range ids {
		c.AgentSeen(id, "1")
	}
	for range 25 {
		var wg sync.WaitGroup
		start := make(chan struct{})
		for _, id := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				if _, err := c.QueueRebootForTest(id, policyN, now.Add(time.Hour).Unix()); err != nil {
					t.Error(err)
				}
			}()
		}
		close(start)
		wg.Wait()
		js, _ := c.St.Jobs(store.JobFilter{Kinds: []string{model.JobReboot}, States: []string{model.JobQueued}})
		if len(js) != 1 {
			t.Fatalf("%d nodes restart at once", len(js))
		}
		for _, j := range js {
			_ = c.St.CancelJob(j.ID, "Test")
		}
	}
}

// Proxmox does not answer: nobody knows whether guests run, so no automatic restart.
func TestRebootHoldUnknown(t *testing.T) {
	now := time.Date(2026, 11, 21, 3, 10, 0, 0, time.Local)
	c := newCore(t, now)
	g := saveGroup(t, c, model.Group{Name: "N", Mode: model.ModeAll, Start: "03:00", Duration: 120, Reboot: model.RebootNeeded, RebootPVE: true})
	id := agentHost(t, c, "a", g.ID, pveAgent("a", "", "unknown=yes"))
	if hold, err := c.QueueRebootForTest(id, policyN, 0); err != nil || !strings.Contains(hold, "Proxmox antwortet nicht") {
		t.Errorf("hold %q %v", hold, err)
	}
}

func TestQueuedJobsWithOtherParams(t *testing.T) {
	c := newCore(t, time.Now())
	id := agentHost(t, c, "db", "", agentScan)
	add := func(kind string, p model.JobParams) int64 {
		j, err := c.Enqueue(id, kind, p, "u")
		if err != nil {
			t.Fatal(err)
		}
		return j.ID
	}
	hold := func(a, pkg string) int64 {
		return add(model.JobHold, model.JobParams{Action: a, Packages: []string{pkg}})
	}
	a := hold("hold", "nginx")
	if hold("hold", "nginx") != a {
		t.Error("the same lock twice")
	}
	if hold("hold", "mariadb-server") == a {
		t.Error("second lock dropped")
	}
	// lock, unlock, lock: the last one must run after the unlock
	un := hold("unhold", "mariadb-server")
	if again := hold("hold", "mariadb-server"); again <= un {
		t.Errorf("lock %d before unlock %d", again, un)
	}
	d := add(model.JobDocker, model.JobParams{Targets: []string{"a/a"}})
	if add(model.JobDocker, model.JobParams{Targets: []string{"b/b"}}) == d {
		t.Error("second container dropped")
	}
	if s := add(model.JobScan, model.JobParams{}); add(model.JobScan, model.JobParams{}) != s {
		t.Error("two scans queued")
	}
}

// An upgrade that ends after its window, or in a freeze entered meanwhile, restarts nothing.
func TestNoPolicyRestartOutsideWindow(t *testing.T) {
	for _, freeze := range []bool{false, true} {
		c, w, k := demoCore(t, time.Date(2026, 12, 19, 4, 0, 0, 0, time.Local)) // window 03:00–05:00
		web := hostByName(t, c, "web01")
		for _, h := range c.Hosts() { // the jump of the clock would let their queued jobs expire
			if h.Disabled = h.ID != web.ID; h.Disabled {
				if _, errs, err := c.SaveHost(h); err != nil || len(errs) > 0 {
					t.Fatal(err, errs)
				}
			}
		}
		w.f = func(h, kind string, _ model.JobParams, out string) string {
			if kind == model.JobUpgrade && h == web.ID {
				if !freeze {
					k.add(70 * time.Minute)
				} else if _, errs, err := c.SaveFreeze(model.Freeze{From: "2026-12-19", To: "2027-01-02", Scope: model.BlockAll}, "t"); err != nil || len(errs) > 0 {
					t.Error(err, errs)
				}
			}
			return out
		}
		c.Tick()
		waitIdle(t, c)
		if ks := kinds2(t, c, web.ID); !slices.Contains(ks, "upgrade:ok") || len(jobsOf(c, web.ID, model.JobReboot)) > 0 {
			t.Errorf("freeze %v: %v", freeze, ks)
		}
		if eventCount(c, "Neustart zurückgestellt") == 0 {
			t.Errorf("freeze %v: nobody was told", freeze)
		}
		if freeze {
			continue
		}
		// the next window makes up for it
		k.add(22*time.Hour + time.Minute)
		for range 3 {
			c.Tick()
			waitIdle(t, c)
		}
		if len(jobsOf(c, web.ID, model.JobReboot)) != 1 {
			t.Errorf("no restart in the next window: %v", kinds2(t, c, web.ID))
		}
	}
}

// A client that goes away during its window: the installation is repeated once when it is back in
// time, otherwise the next window takes over.
func TestClientAwayInWindow(t *testing.T) {
	k := &testClock{t: time.Now()} // jobs are stamped with the real time
	c := newCore(t, k.t)
	c.SetNow(k.now)
	g := saveGroup(t, c, model.Group{Name: "N", Mode: model.ModeAll, Start: k.t.Add(-30 * time.Minute).Format("15:04"), Duration: 240})
	id := agentHost(t, c, "pc", g.ID, agentScan)
	poll := func() model.AgentJob {
		c.AgentSeen(id, "1")
		j, _ := c.AgentPoll(context.Background(), id, 10*time.Millisecond)
		return j
	}
	lose := func() int64 {
		t.Helper()
		c.Tick()
		j := poll()
		if j.Kind != model.JobUpgrade {
			t.Fatalf("job = %q, want the installation (%v)", j.Kind, kinds2(t, c, id))
		}
		k.add(5 * time.Minute)
		if again := poll(); again.ID != 0 { // the agent is back without a result
			t.Fatalf("handed out %+v", again)
		}
		return j.ID
	}
	rescan := func() {
		t.Helper()
		c.Tick()
		if n := len(jobsOf(c, id, model.JobUpgrade)); poll().ID != 0 {
			t.Fatalf("a job before the check, %d installations", n)
		}
		k.add(11 * time.Minute)
		poll()
		c.Tick()
		answer(t, c, id, model.JobScan, agentScan)
	}
	first := lose()
	if e := titles(t, c, "ohne Ergebnis"); len(e) != 1 {
		t.Errorf("events = %v", e)
	}
	rescan()
	if second := lose(); second == first {
		t.Error("not repeated")
	}
	rescan()
	c.Tick()
	if n := len(jobsOf(c, id, model.JobUpgrade)); n != 2 {
		t.Errorf("%d installations in one window, want 2", n)
	}

	// the next window starts, the client is switched off before it fetches the job
	k.add(24*time.Hour - 32*time.Minute)
	poll()
	c.Tick()
	answer(t, c, id, model.JobScan, agentScan)
	c.Tick()
	k.add(4 * time.Hour)
	c.Tick()
	jobs := jobsOf(c, id, model.JobUpgrade)
	if len(jobs) != 3 || jobs[0].State != model.JobCanceled || len(titles(t, c, "Wartungsfenster verpasst")) != 1 || len(titles(t, c, "nicht ausgeführt")) != 0 {
		t.Errorf("missed: %d jobs, %+v", len(jobs), jobs[0])
	}
	k.add(20 * time.Hour)
	poll()
	c.Tick()
	answer(t, c, id, model.JobScan, agentScan)
	c.Tick()
	if j := poll(); j.Kind != model.JobUpgrade {
		t.Errorf("the next window does not make up for it: %q", j.Kind)
	}
}

func TestQueuedPolicyJobsAndFreeze(t *testing.T) {
	now := time.Date(2026, 12, 19, 23, 50, 0, 0, time.Local)
	k := &testClock{t: now}
	c := newCore(t, now)
	c.SetNow(k.now)
	g := saveGroup(t, c, model.Group{Name: "N", Mode: model.ModeAll, Start: "23:00", Duration: 120})
	freeze := func(f model.Freeze) {
		t.Helper()
		if _, errs, err := c.SaveFreeze(f, "t"); err != nil || len(errs) > 0 {
			t.Fatal(err, errs)
		}
	}
	id := agentHost(t, c, "db", g.ID, agentScan)
	other := agentHost(t, c, "other", "", agentScan)
	up := model.JobParams{Mode: model.ModeAll}
	end := now.Add(70 * time.Minute).Unix()

	// queued before the freeze was entered: withdrawn, other policies and manual jobs stay
	policy, _ := c.EnqueueUntil(id, model.JobUpgrade, up, policyN, end)
	manual, _ := c.Enqueue(id, model.JobUpgrade, up, "admin")
	foreign, _ := c.EnqueueUntil(other, model.JobUpgrade, up, "Richtlinie „Standard“", end)
	freeze(model.Freeze{From: "2026-12-20", To: "2027-01-02", Scope: model.BlockGroup, Target: g.ID})
	for id, want := range map[int64]string{policy.ID: model.JobCanceled, manual.ID: model.JobQueued, foreign.ID: model.JobQueued} {
		if j, _ := c.St.Job(id); j.State != want {
			t.Errorf("job %d (%s) = %s, want %s", id, j.Trigger, j.State, want)
		}
	}
	// queued with the freeze known: it must start before midnight
	j, err := c.EnqueueUntil(id, model.JobUpgrade, up, policyN, end)
	if midnight := time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local).Unix(); err != nil || j.Deadline != midnight {
		t.Errorf("deadline %v %v", time.Unix(j.Deadline, 0), err)
	}
	k.add(20 * time.Minute)
	if j, _ := c.AgentPoll(context.Background(), id, 10*time.Millisecond); j.ID != manual.ID {
		t.Errorf("handed out in the freeze: %+v", j)
	}
	if _, err := c.EnqueueUntil(id, model.JobUpgrade, up, policyN, end); !errors.Is(err, core.ErrFrozen) {
		t.Errorf("in the freeze: %v", err)
	}
	if _, err := c.EnqueueUntil(other, model.JobUpgrade, up, "Richtlinie „Standard“", now.Unix()); !errors.Is(err, core.ErrWindowOver) {
		t.Errorf("after the window: %v", err)
	}
}

// The container updates of the window wait until the host is back from its restart.
func TestLanesWaitForRestart(t *testing.T) {
	c, _, k := demoCore(t, time.Date(2026, 11, 21, 3, 10, 0, 0, time.Local))
	web := hostByName(t, c, "web02")
	c.Assess(context.Background(), web.ID)
	g, _ := c.Group(web.GroupID)
	g.Docker = "update"
	saveGroup(t, c, g)
	start, _ := core.WindowAt(g, k.now())
	restart := func() {
		c.UpdateStateForTest(web.ID, func(s *core.HostState) { s.PolicyWindow, s.DockerWindow = start.Unix(), 0 })
		_, _ = c.Enqueue(web.ID, model.JobReboot, model.JobParams{}, "t")
		waitIdle(t, c)
		c.Tick()
		waitIdle(t, c)
		if n := len(jobsOf(c, web.ID, model.JobDocker)); n != 0 {
			t.Fatalf("%d container updates while the host restarts", n)
		}
	}
	restart()
	k.add(2 * time.Minute) // the scan after the restart, then the containers
	for range 2 {
		c.Tick()
		waitIdle(t, c)
	}
	if n := len(jobsOf(c, web.ID, model.JobDocker)); n != 1 {
		t.Errorf("%d container updates after the restart", n)
	}
	// a host that never reports back does not hold its policy up for good
	_ = c.St.DeleteHostJobs(web.ID)
	c.UpdateStateForTest(web.ID, func(s *core.HostState) {
		s.DockerWindow, s.InvJob, s.RebootJob, s.RebootAt, s.ScanAt = 0, 1, 2, k.now().Unix(), 0
	})
	c.Assess(context.Background(), web.ID)
	c.Tick()
	waitIdle(t, c)
	if s := c.State(web.ID); s.DockerWindow != 0 {
		t.Error("policy went on during the restart")
	}
	k.add(31 * time.Minute)
	c.Tick()
	waitIdle(t, c)
	if s := c.State(web.ID); s.DockerWindow != start.Unix() {
		t.Error("policy still waits")
	}
}

func TestRingProof(t *testing.T) {
	now := time.Now()
	c := newCore(t, now)
	a := saveGroup(t, c, model.Group{Name: "A", Mode: model.ModeAll, Start: "03:00", Duration: 60})
	b := saveGroup(t, c, model.Group{Name: "B", Mode: model.ModeAll, Start: "03:00", Duration: 60, After: a.ID, AfterDays: 14})
	ha, hb := agentHost(t, c, "a", a.ID, agentScan), agentHost(t, c, "b", b.ID, agentScan)
	old := now.AddDate(0, 0, -15).Unix()
	job := func(j model.Job) {
		t.Helper()
		j.HostID = ha
		if _, err := c.St.ImportJob(j); err != nil {
			t.Fatal(err)
		}
	}
	ring := func() core.RingInfo {
		now = now.Add(2 * time.Minute) // past the cache
		at := now
		c.SetNow(func() time.Time { return at })
		d, _ := c.Detail(hb, nil)
		return *d.Policy.Ring
	}
	job(model.Job{Kind: model.JobUpgrade, State: model.JobOK, Created: old, Started: old, Ended: old, Changes: []model.PkgChange{{Name: "libssl3", To: "3.0.15-1~deb12u1"}}})
	// the client was offline: the job never ran and says nothing about the update
	job(model.Job{Kind: model.JobUpgrade, State: model.JobFailed, Created: now.Unix() - 9, Ended: now.Unix()})
	if r := ring(); r.Paused != "" || len(r.Waiting) != 0 {
		t.Errorf("after an expired job: %+v", r)
	}
	// a short history keeps the proof
	for range 55 {
		job(model.Job{Kind: model.JobScan, State: model.JobOK, Created: now.Unix(), Started: now.Unix(), Ended: now.Unix()})
	}
	if err := c.St.PruneJobs(7*24*time.Hour, 50, 120*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if r := ring(); len(r.Waiting) != 0 {
		t.Errorf("after pruning: %+v", r)
	}
	// an installation that ran and failed still stops the ring
	job(model.Job{Kind: model.JobUpgrade, State: model.JobFailed, Created: now.Unix() - 5, Started: now.Unix() - 5, Ended: now.Unix()})
	if r := ring(); r.Paused == "" {
		t.Error("failed installation ignored")
	}
}

// A freeze saved while another request loads the list must not get lost in the cache.
func TestFreezeCacheRace(t *testing.T) {
	now := time.Date(2026, 12, 19, 3, 0, 0, 0, time.Local)
	c := newCore(t, now)
	saved := false
	c.SetNow(func() time.Time { // Freezes asks for the time right after it has read the list
		if !saved {
			saved = true
			if _, errs, err := c.SaveFreeze(model.Freeze{From: "2026-12-19", To: "2026-12-20", Scope: model.BlockAll}, "t"); err != nil || len(errs) > 0 {
				t.Error(err, errs)
			}
		}
		return now
	})
	c.Freezes()
	if n := len(c.Freezes()); n != 1 {
		t.Errorf("%d freezes, want 1", n)
	}
}

func TestDeletedScopeNames(t *testing.T) {
	c := newCore(t, time.Date(2026, 12, 19, 3, 0, 0, 0, time.Local))
	g := saveGroup(t, c, model.Group{Name: "N", Mode: model.ModeAll, Start: "23:00", Duration: 120})
	host := agentHost(t, c, "db", "", agentScan)
	_, _, _ = c.SaveFreeze(model.Freeze{From: "2026-12-19", To: "2026-12-20", Scope: model.BlockGroup, Target: g.ID}, "t")
	_, _, _ = c.SaveBlock(model.Block{Pattern: "nginx", Scope: model.BlockGroup, Target: g.ID}, "t")
	_, _, _ = c.SaveBlock(model.Block{Pattern: "curl", Scope: model.BlockHost, Target: host}, "t")
	if err := errors.Join(c.DeleteGroup(g.ID), c.DeleteHost(host)); err != nil {
		t.Fatal(err)
	}
	if v := c.FreezeViews(); len(v) != 1 || v[0].ScopeName != "Gelöschte Richtlinie" {
		t.Errorf("freezes %+v", v)
	}
	for _, v := range c.BlockViews() {
		if !strings.HasPrefix(v.ScopeName, "Gelöschte") {
			t.Errorf("block %s: %q", v.Pattern, v.ScopeName)
		}
	}
}

// A small VM is back within seconds, its agent could not deliver the answer: no second restart
// on a guess, the scan decides.
func TestRebootNotTwice(t *testing.T) {
	c := newCore(t, time.Now())
	id := agentHost(t, c, "vm", "", agentScan)
	rb, _ := c.Enqueue(id, model.JobReboot, model.JobParams{}, "t")
	if j, _ := c.AgentPoll(context.Background(), id, time.Second); j.ID != rb.ID {
		t.Fatalf("poll = %+v", j)
	}
	if j, _ := c.AgentPoll(context.Background(), id, 10*time.Millisecond); j.ID != 0 {
		t.Errorf("restart handed out twice: %+v", j)
	}
	if j, _ := c.St.Job(rb.ID); j.State != model.JobFailed || c.State(id).ScanAt == 0 {
		t.Errorf("job %s %q, scan at %d", j.State, j.Summary, c.State(id).ScanAt)
	}
}

func TestRestartDidNotHelp(t *testing.T) {
	now := time.Now()
	k := &testClock{t: now}
	c := newCore(t, now)
	c.SetNow(k.now)
	scan := func(uptime int, need string) string {
		return strings.Replace(strings.Replace(agentScan, "@@reboot\nno", "@@reboot\n"+need, 1), "@@pkgmgr", fmt.Sprintf("@@uptime\n%d\n@@pkgmgr", uptime), 1)
	}
	id := agentHost(t, c, "vm", "", scan(900000, "kernel"))
	const title = "Neustart hat nicht gereicht"
	step := func(what string, want int, reboot bool, uptime int, need string) {
		t.Helper()
		if reboot {
			_, _ = c.Enqueue(id, model.JobReboot, model.JobParams{}, "t")
			answer(t, c, id, model.JobReboot, "\n@@reboot\nscheduled\n@@end\n")
		}
		k.add(5 * time.Minute)
		_, _ = c.Enqueue(id, model.JobScan, model.JobParams{}, "t")
		answer(t, c, id, model.JobScan, scan(uptime, need))
		if n := eventCount(c, title); n != want {
			t.Errorf("%s: %d alerts, want %d", what, n, want)
		}
	}
	step("not restarted yet", 0, true, 900300, "kernel")
	step("restarted, need stays", 1, false, 500, "kernel")
	step("next restart, same problem", 1, true, 200, "kernel")
	step("solved", 1, true, 200, "no")
	step("a new need later", 1, false, 500, "yes")
	step("that restart does not help either", 2, true, 200, "yes")
}

// A restart that was ordered but never came (somebody stopped the countdown, the shutdown hangs)
// must not stay "Neustart ausgelöst": the uptime tells.
func TestRestartDidNotHappen(t *testing.T) {
	const title = "Neustart hat nicht stattgefunden"
	for name, c := range map[string]struct {
		virt string
		up   func(ago int) int // uptime when the restart was ordered ago seconds earlier
		want int
	}{
		"still up":              {"none", func(ago int) int { return 900000 + ago }, 1},
		"restarted":             {"none", func(ago int) int { return ago - 60 }, 0},
		"container, host clock": {"docker", func(ago int) int { return 900000 + ago }, 0},
	} {
		t.Run(name, func(t *testing.T) {
			now := time.Now()
			k := &testClock{t: now}
			co := newCore(t, now)
			co.SetNow(k.now)
			scan := func(up int) string {
				return strings.Replace(agentScan, "@@pkgmgr", fmt.Sprintf("@@uptime\n%d\n@@virt\ncontainer=%s\nvm=none\n@@pkgmgr", up, c.virt), 1)
			}
			id := agentHost(t, co, "pc", "", scan(900000))
			_, _ = co.Enqueue(id, model.JobReboot, model.JobParams{}, "t")
			answer(t, co, id, model.JobReboot, "\n@@reboot\nscheduled\n@@end\n")
			look := func(after time.Duration) {
				k.add(after)
				_, _ = co.Enqueue(id, model.JobScan, model.JobParams{}, "t")
				answer(t, co, id, model.JobScan, scan(c.up(int(k.now().Sub(now).Seconds()))))
			}
			look(5 * time.Minute) // the countdown may still run: look again, no verdict yet
			if n := eventCount(co, title); n != 0 {
				t.Errorf("reported too early")
			}
			if at := co.State(id).ScanAt; (at > k.now().Unix()) != (c.want > 0) {
				t.Errorf("next look at %d", at)
			}
			look(25 * time.Minute)
			look(time.Hour)
			if n := eventCount(co, title); n != c.want {
				t.Errorf("%d reports, want %d", n, c.want)
			}
		})
	}
}

// Why a client refused the restart stands in the job.
func TestRestartRefusedReason(t *testing.T) {
	c := newCore(t, time.Now())
	id := agentHost(t, c, "pc", "", agentScan)
	rb, _ := c.Enqueue(id, model.JobReboot, model.JobParams{}, "t")
	answer(t, c, id, model.JobReboot, "\n@@error\nWindows hat den Neustart abgelehnt\n@@end\n")
	if j, _ := c.St.Job(rb.ID); j.State != model.JobFailed || !strings.Contains(j.Summary, "abgelehnt") {
		t.Errorf("job %s %q", j.State, j.Summary)
	}
}

// A window that began yesterday is still open after midnight.
func TestCalendarAfterMidnight(t *testing.T) {
	c := newCore(t, time.Date(2026, 12, 20, 0, 10, 0, 0, time.Local))
	g := saveGroup(t, c, model.Group{Name: "N", Mode: model.ModeAll, Start: "23:00", Duration: 120})
	agentHost(t, c, "db", g.ID, agentScan)
	e := c.Calendar(2)[0].Entries
	if len(e) != 2 || time.Unix(e[0].Start, 0).Day() != 19 || e[0].Hosts[0].Updates != 1 || e[1].Hosts[0].Updates != -1 {
		t.Errorf("entries = %+v", e)
	}
}

// The clock may be replaced while jobs run (the public demo does); fails under -race otherwise.
func TestSetNowWhileRunning(t *testing.T) {
	c := newCore(t, time.Now())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 100 {
			c.Freezes()
		}
	}()
	for range 100 {
		c.SetNow(time.Now)
	}
	<-done
}

// An installation after which the updates could not be worked out: what is still open stays listed.
func TestUpdatesUnknownAfterUpgrade(t *testing.T) {
	c := newCore(t, time.Date(2026, 12, 9, 12, 0, 0, 0, time.Local))
	head := "\n@@os\nid=debian\nversion_id=12\n"
	id := agentHost(t, c, "web01", "", head+"@@installed\na\t1\t\t\tamd64\nb\t1\t\t\tamd64\n@@upgradable\na\t1\t2\t0\tDebian\nb\t1\t2\t1\tDebian-Security\n@@end\n")
	if n := len(c.State(id).Inv.Upgradable); n != 2 {
		t.Fatalf("before: %d updates", n)
	}
	if _, err := c.Enqueue(id, model.JobUpgrade, model.JobParams{Mode: model.ModeAll}, "admin"); err != nil {
		t.Fatal(err)
	}
	answer(t, c, id, model.JobUpgrade, head+"@@plan\na\n@@status\n0\n@@installed\na\t2\t\t\tamd64\nb\t1\t\t\tamd64\n@@error\napt kann die Updates nicht berechnen\n@@end\n")
	if up := c.State(id).Inv.Upgradable; len(up) != 1 || up[0].Name != "b" {
		t.Errorf("after: %+v, want only b", up)
	}
}

// A client that refuses the restart of its policy again and again: one notification per window.
func TestRefusedRestartReportedOnce(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.Local)
	c := newCore(t, now)
	g := saveGroup(t, c, model.Group{Name: "Nacht", Mode: model.ModeAll, Days: []int{0, 1, 2, 3, 4, 5, 6}, Start: "11:00", Duration: 180, Reboot: model.RebootNeeded})
	id := agentHost(t, c, "web01", g.ID, "\n@@os\nid=debian\nversion_id=12\n@@installed\na\t1\t\t\tamd64\n@@upgradable\n@@reboot\nyes\n@@end\n")
	for range 3 {
		if hold, err := c.QueueRebootForTest(id, "Richtlinie „Nacht“", now.Add(time.Hour).Unix()); hold != "" || err != nil {
			t.Fatal(hold, err)
		}
		answer(t, c, id, model.JobReboot, "\n@@error\nNeustart zurückgestellt: dpkg ist gesperrt.\n@@end\n")
	}
	if n := eventCount(c, "Neustart zurückgestellt"); n != 1 {
		t.Errorf("%d notifications, want 1", n)
	}
}
