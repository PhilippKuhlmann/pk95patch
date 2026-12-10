package core_test

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"pk95patch/internal/core"
	"pk95patch/internal/fake"
	"pk95patch/internal/model"
	"pk95patch/internal/store"
)

const ourCmd = "apt-get -q -y --no-remove -o DPkg::Lock::Timeout=600 -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold install --only-upgrade a"

func i64(n int64) string { return strconv.FormatInt(n, 10) }

// logHost is an agent host whose jobs the test answers itself.
type logHost struct {
	t     *testing.T
	c     *core.Core
	id    string
	clock time.Time
	pm    string
}

func newLogHost(t *testing.T, pm string) *logHost {
	t.Helper()
	h := &logHost{t: t, clock: time.Now(), pm: pm}
	h.c = newCore(t, h.clock)
	h.c.SetNow(func() time.Time { return h.clock })
	if _, err := h.c.RegisterAgent(model.AgentRegister{Key: h.c.Settings().EnrollKey, AgentID: "m1", Hostname: "srv", Version: "1.0"}); err != nil {
		t.Fatal(err)
	}
	h.id = hostByName(t, h.c, "srv").ID
	return h
}

// run queues a job and answers it after 5 minutes; log gets the start of the job.
func (h *logHost) run(kind string, p model.JobParams, installed, plan string, log func(start int64) string) model.Job {
	h.t.Helper()
	want, err := h.c.Enqueue(h.id, kind, p, "Richtlinie Dienste")
	if err != nil {
		h.t.Fatal(err)
	}
	j, ok, err := h.c.St.ClaimJob(h.id, h.clock.Unix())
	for ok && j.ID != want.ID { // the scan an agent starts with
		j.State = model.JobFailed
		_ = h.c.St.FinishJob(j)
		j, ok, err = h.c.St.ClaimJob(h.id, h.clock.Unix())
	}
	if err != nil || !ok {
		h.t.Fatalf("claim: %v %v", ok, err)
	}
	h.clock = h.clock.Add(5 * time.Minute)
	h.c.Complete(j, "\n@@os\nID=x\n\n@@pkgmgr\n"+h.pm+"\n\n@@refresh\n0\n\n@@plan\n"+plan+"\n@@status\n0\n\n@@installed\n"+installed+
		"\n@@upgradable\n\n@@reboot\nno\n\n@@pkglog\nnow\t"+i64(time.Now().Unix())+"\n"+log(j.Started)+"\n@@end\n", "", 0, "")
	j, err = h.c.St.Job(j.ID)
	if err != nil || j.State != model.JobOK {
		h.t.Fatalf("%s: %s %s %v", kind, j.State, j.Summary, err)
	}
	return j
}

func (h *logHost) events(f store.PkgFilter) []model.PkgEvent {
	h.t.Helper()
	f.HostID = h.id
	p, err := h.c.PkgHistory(f)
	if err != nil {
		h.t.Fatal(err)
	}
	return p.Events
}

func TestPkgHistory(t *testing.T) {
	h := newLogHost(t, "apt")
	u := h.clock.Unix()
	// first scan: what happened before PK95 Patch
	h.run(model.JobScan, model.JobParams{}, "a\t1\ta\t1\tamd64\nb\t1\tb\t1\tamd64\n", "", func(int64) string {
		return "run\t" + i64(u-5000) + "\t" + i64(u-4990) + "\tsabine\tapt install a\nchg\t" + i64(u-4995) + "\tinstall\ta\tamd64\t-\t1\nchg\t" + i64(u-9000) + "\tinstall\tb\tamd64\t-\t1\n"
	})
	ev := h.events(store.PkgFilter{})
	if len(ev) != 2 || ev[0].Name != "a" || ev[0].JobID != 0 || ev[0].User != "sabine" || ev[0].Command != "apt install a" || ev[0].Source != "apt" || ev[1].Source != "dpkg" {
		t.Fatalf("backfill: %+v", ev)
	}
	// an upgrade: a by PK95 Patch, b by hand while our apt waited for the lock
	h.clock = h.clock.Add(time.Hour)
	j := h.run(model.JobUpgrade, model.JobParams{Mode: model.ModeAll}, "a\t2\ta\t2\tamd64\nb\t2\tb\t2\tamd64\n", "a\nb\n", func(st int64) string {
		return "run\t" + i64(st+10) + "\t" + i64(st+20) + "\t-\tapt upgrade\nchg\t" + i64(st+15) + "\tupgrade\tb\tamd64\t1\t2\nrun\t" + i64(st+30) + "\t" + i64(st+40) + "\t-\t" + ourCmd +
			"\nchg\t" + i64(st+35) + "\tupgrade\ta\tamd64\t1\t2\n"
	})
	if j.Params.Since != u-4995 {
		t.Errorf("since = %d, want the newest known change %d", j.Params.Since, u-4995)
	}
	if len(j.Changes) != 1 || j.Changes[0].Name != "a" {
		t.Errorf("the job claims foreign changes: %+v", j.Changes)
	}
	own, other := h.events(store.PkgFilter{By: "own"}), h.events(store.PkgFilter{By: "other"})
	if len(own) != 1 || own[0].Name != "a" || own[0].JobID != j.ID || own[0].Trigger != "Richtlinie Dienste" || own[0].From != "1" || own[0].To != "2" {
		t.Errorf("own: %+v", own)
	}
	if len(other) != 3 || other[0].Name != "b" || other[0].To != "2" {
		t.Errorf("other: %+v", other)
	}
	// the same entry again and a removal no log knows
	h.clock = h.clock.Add(24 * time.Hour)
	scanned := h.c.State(h.id).Scanned
	h.run(model.JobScan, model.JobParams{}, "a\t2\ta\t2\tamd64\n", "", func(int64) string { return "chg\t" + i64(own[0].TS) + "\tupgrade\ta\tamd64\t1\t2\n" })
	ev = h.events(store.PkgFilter{})
	if len(ev) != 5 || ev[0].Action != "remove" || ev[0].Name != "b" || ev[0].Since != scanned || ev[0].Source != "scan" || ev[0].JobID != 0 {
		t.Errorf("after the second scan: %+v", ev)
	}
	if e := h.events(store.PkgFilter{Query: "B"}); len(e) != 3 {
		t.Errorf("search: %+v", e)
	}
	if e := h.events(store.PkgFilter{Query: "%"}); len(e) != 0 {
		t.Errorf("%% is a wildcard: %+v", e)
	}
	p, _ := h.c.PkgHistory(store.PkgFilter{HostID: h.id, Limit: 3})
	q, _ := h.c.PkgHistory(store.PkgFilter{HostID: h.id, Limit: 3, BeforeTS: p.Events[2].TS, BeforeID: p.Events[2].ID})
	if !p.More || q.More || len(q.Events) != 2 || p.Own != 1 || p.Other != 4 {
		t.Errorf("pages: %d more %v, %d more %v, own %d other %d", len(p.Events), p.More, len(q.Events), q.More, p.Own, p.Other)
	}
	if err := h.c.DeleteHost(h.id); err != nil {
		t.Fatal(err)
	}
	if rest, _ := h.c.St.PkgEvents(store.PkgFilter{HostID: h.id, Limit: 10}); len(rest) != 0 {
		t.Error("the history outlives the host")
	}
}

// rpm knows the time, the comparison the version before; a repeated entry is not stored twice.
func TestPkgHistoryRPM(t *testing.T) {
	h := newLogHost(t, "dnf")
	u := h.clock.Unix()
	set := func(ts int64, v string) func(int64) string {
		return func(int64) string { return "chg\t" + i64(ts) + "\tset\tbash\tx86_64\t-\t" + v + "\n" }
	}
	h.run(model.JobScan, model.JobParams{}, "bash\t5.1-1\tbash-5.1-1.src.rpm\t\tx86_64\n", "", set(u-900, "5.1-1"))
	for range 2 {
		h.clock = h.clock.Add(time.Hour)
		h.run(model.JobScan, model.JobParams{}, "bash\t5.1-2\tbash-5.1-2.src.rpm\t\tx86_64\n", "", set(u+600, "5.1-2"))
	}
	ev := h.events(store.PkgFilter{})
	if len(ev) != 2 || ev[0].Action != "upgrade" || ev[0].From != "5.1-1" || ev[0].TS != u+600 || ev[0].JobID != 0 || ev[0].Source != "rpm" || ev[1].Action != "set" {
		t.Errorf("rpm: %+v", ev)
	}
}

// Windows: the client name decides; programs come from the comparison; a replaced KB is not removed.
func TestPkgHistoryWindows(t *testing.T) {
	h := newLogHost(t, "winupdate")
	h.run(model.JobScan, model.JobParams{}, "KB1000001\tinstalliert\t-\t-\tx86_64\nEdge\t1\t-\t-\tx86_64\n", "", func(int64) string { return "" })
	h.clock = h.clock.Add(time.Hour)
	h.run(model.JobUpgrade, model.JobParams{Mode: model.ModeAll}, "KB1000002\tinstalliert\t-\t-\tx86_64\nKB1000003\tinstalliert\t-\t-\tx86_64\nEdge\t2\t-\t-\tx86_64\n", "KB1000002\n", func(st int64) string {
		return "chg\t" + i64(st+60) + "\tinstall\tKB1000002\t-\t-\t-\tPK95 Patch\tUpdate 2\nchg\t" + i64(st+70) + "\tinstall\tKB1000003\t-\t-\t-\t-\tUpdate 3\n"
	})
	ev := h.events(store.PkgFilter{})
	own := map[string]bool{}
	for _, e := range ev {
		own[e.Name] = e.JobID > 0
	}
	if len(ev) != 3 || !own["KB1000002"] || own["KB1000003"] || own["Edge"] {
		t.Errorf("windows: %+v", ev)
	}
}

// The demo has a history from before and adds its own upgrades.
func TestPkgHistoryDemo(t *testing.T) {
	fake.JobDelay = 0
	c := newCore(t, time.Now())
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	web01 := hostByName(t, c, "web01")
	if _, err := c.Enqueue(web01.ID, model.JobUpgrade, model.JobParams{Mode: model.ModeSecurity}, "admin"); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	jobs, _ := c.St.Jobs(store.JobFilter{HostID: web01.ID, Kinds: []string{model.JobUpgrade}, Limit: 1})
	j, _ := c.St.Job(jobs[0].ID)
	p, err := c.PkgHistory(store.PkgFilter{HostID: web01.ID})
	if err != nil || p.Own == 0 || p.Own != len(j.Changes) || p.Other < 5 {
		t.Errorf("own %d (job %d) other %d: %v", p.Own, len(j.Changes), p.Other, err)
	}
	if !slices.ContainsFunc(p.Events, func(e model.PkgEvent) bool { return e.User == "sabine" && e.JobID == 0 }) {
		t.Error("the update by hand is missing")
	}
}
