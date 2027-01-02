package core_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"pk95patch/internal/core"
	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func alerts(t *testing.T, c *core.Core, title string) int {
	t.Helper()
	list, err := c.St.Events(context.Background(), "", 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range list {
		if e.Title == title {
			n++
		}
	}
	return n
}

// scannedHost registers an agent host and answers its first scan with output.
func scannedHost(t *testing.T, c *core.Core, id, output string) string {
	t.Helper()
	reg, err := c.RegisterAgent(model.AgentRegister{Key: c.Settings().EnrollKey, AgentID: id, Hostname: id})
	if err != nil {
		t.Fatal(err)
	}
	agentRun(t, c, reg.HostID, output)
	return reg.HostID
}

// agentRun takes the next job of the host and answers it.
func agentRun(t *testing.T, c *core.Core, host, output string) model.Job {
	t.Helper()
	job, err := c.AgentPoll(context.Background(), host, time.Second)
	if err != nil || job.ID == 0 {
		t.Fatalf("no job: %+v %v", job, err)
	}
	if err := c.AgentResult(host, model.AgentResult{ID: job.ID, Output: output}); err != nil {
		t.Fatal(err)
	}
	j, _ := c.St.Job(job.ID)
	return j
}

// An installation longer than the time limit goes on as long as the agent reports it; its result
// counts. Without reports it ends, and in any case after a day.
func TestOverdueJob(t *testing.T) {
	now := time.Now()
	limit := time.Duration(hostscript.Timeout(model.JobUpgrade)) * time.Second
	start := func(t *testing.T) (*core.Core, string, int64, func(time.Duration)) {
		c := newCore(t, now)
		host := scannedHost(t, c, "m1", agentScan)
		at := func(d time.Duration) { c.SetNow(func() time.Time { return now.Add(d) }) }
		c.Tick() // the server has been running for long
		j, err := c.Enqueue(host, model.JobUpgrade, model.JobParams{Mode: model.ModeAll}, "test")
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := c.AgentPoll(context.Background(), host, time.Second); got.ID != j.ID {
			t.Fatalf("poll = %+v", got)
		}
		return c, host, j.ID, at
	}
	say := func(c *core.Core, host string, id int64) {
		if err := c.JobProgress(host, model.AgentProgress{ID: id, Log: "Setting up …", Overdue: true}); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("goes on", func(t *testing.T) {
		c, host, id, at := start(t)
		for d := limit + time.Minute; d < limit+2*time.Hour; d += 10 * time.Minute {
			at(d)
			say(c, host, id)
			c.Tick()
		}
		j, _ := c.St.Job(id)
		if j.State != model.JobRunning || !strings.Contains(j.Summary, "Dauert länger als 60 Minuten") {
			t.Fatalf("job = %s %q", j.State, j.Summary)
		}
		if n := alerts(t, c, "Update-Installation dauert länger"); n != 1 {
			t.Errorf("%d alerts", n)
		}
		if err := c.AgentResult(host, model.AgentResult{ID: id, Output: strings.Replace(agentScan, "@@reboot", "@@status\n0\n@@reboot", 1)}); err != nil {
			t.Fatal(err)
		}
		if j, _ := c.St.Job(id); j.State != model.JobOK {
			t.Errorf("late result = %s %q", j.State, j.Summary)
		}
	})
	t.Run("agent silent", func(t *testing.T) {
		c, host, id, at := start(t)
		at(limit + time.Minute)
		say(c, host, id)
		at(limit + 20*time.Minute)
		c.Tick()
		if j, _ := c.St.Job(id); j.State != model.JobFailed {
			t.Errorf("job = %s %q", j.State, j.Summary)
		}
	})
	t.Run("never reported", func(t *testing.T) { // an older agent
		c, _, id, at := start(t)
		at(limit + 6*time.Minute)
		c.Tick()
		if j, _ := c.St.Job(id); j.State != model.JobFailed {
			t.Errorf("job = %s %q", j.State, j.Summary)
		}
	})
	t.Run("not for ever", func(t *testing.T) {
		c, host, id, at := start(t)
		at(25 * time.Hour)
		say(c, host, id)
		c.Tick()
		if j, _ := c.St.Job(id); j.State != model.JobFailed {
			t.Errorf("job = %s %q", j.State, j.Summary)
		}
	})
	t.Run("agent restarted", func(t *testing.T) {
		c, host, id, at := start(t)
		at(5 * time.Minute)
		_, _ = c.AgentPoll(context.Background(), host, 10*time.Millisecond)
		if j, _ := c.St.Job(id); j.State != model.JobFailed {
			t.Errorf("job = %s", j.State)
		}
		// a scan follows: it shows what happened and releases what is still held
		if s := c.State(host).ScanAt; s != now.Add(15*time.Minute).Unix() {
			t.Errorf("next scan at %v", time.Unix(s, 0))
		}
	})
}

// Why a fix does not arrive: a package left over from an older release gets no updates, so its
// findings are not fixable; without a source for security updates they stay fixable and the client is
// in error, although its list of updates is empty.
func TestFixNotOffered(t *testing.T) {
	c := newCore(t, time.Now())
	none := strings.Replace(agentScan, "libssl3\t3.0.11-1~deb12u2\t3.0.15-1~deb12u1\t1\tDebian-Security:12/stable-security\n", "", 1)
	left := strings.Replace(none, "@@installed\n", "@@orphans\nlibssl1.1\n@@installed\nlibssl1.1\t1.1.1w-0+deb11u1\topenssl\t\tamd64\n", 1)
	host := scannedHost(t, c, "left", left)
	found := map[string]bool{}
	for _, f := range c.State(host).Software {
		if f.ID == "openssl" {
			found[f.Upstream] = f.NoSource
		}
	}
	if r, _ := c.Row(host); r.LastError != "" || len(found) != 2 || !found["1.1.1w"] || found["3.0.11"] {
		t.Errorf("left over: %v %q", found, r.LastError)
	}
	// the source is missing: that is the reason, not the packages
	host = scannedHost(t, c, "nosec", strings.Replace(left, "@@orphans\n", "@@nosecsrc\nmissing\n@@orphans\nlibssl3\n", 1))
	for _, f := range c.State(host).Software {
		if f.NoSource {
			t.Errorf("%s %s counts as left over", f.ID, f.Upstream)
		}
	}
	if r, _ := c.Row(host); r.State != core.StateError || !strings.Contains(r.LastError, "Keine Paketquelle für Sicherheitsupdates") {
		t.Errorf("no source for security updates: %s %q", r.State, r.LastError)
	}
}

// A client whose package sources did not load is not up to date.
func TestSourcesMissing(t *testing.T) {
	now := time.Now()
	c := newCore(t, now)
	none := strings.Replace(agentScan, "libssl3\t3.0.11-1~deb12u2\t3.0.15-1~deb12u1\t1\tDebian-Security:12/stable-security\n", "", 1)
	if none == agentScan {
		t.Fatal("sample changed")
	}
	host := scannedHost(t, c, "m1", none)
	if r, _ := c.Row(host); r.State != core.StateOK {
		t.Fatalf("complete scan: %s %q", r.State, r.LastError)
	}
	for _, tc := range []struct{ output, reason string }{
		{strings.Replace(none, "@@refresh\n0\n", "@@refresh\n100\n@@repoissues\nfetch-failed:repo.example.de\n", 1), "repo.example.de"},
		{strings.Replace(none, "@@refresh\n0\n", "@@refresh\n100\n", 1), "Exit-Code 100"},
	} {
		_, _ = c.Enqueue(host, model.JobScan, model.JobParams{}, "test")
		j := agentRun(t, c, host, tc.output)
		r, _ := c.Row(host)
		if r.State != core.StateError || !strings.Contains(r.LastError, tc.reason) || !strings.Contains(j.Summary, tc.reason) {
			t.Errorf("state %s error %q summary %q", r.State, r.LastError, j.Summary)
		}
	}
	if n := alerts(t, c, "Paketquellen nicht vollständig geprüft"); n != 1 {
		t.Errorf("%d alerts", n)
	}
	// the Proxmox enterprise repository without a subscription has its own hint
	_, _ = c.Enqueue(host, model.JobScan, model.JobParams{}, "test")
	agentRun(t, c, host, strings.Replace(none, "@@refresh\n0\n", "@@refresh\n100\n@@repoissues\nenterprise-unauthorized\n", 1))
	if r, _ := c.Row(host); r.State != core.StateOK {
		t.Errorf("enterprise: %s %q", r.State, r.LastError)
	}
}

// The updates cannot be worked out: the check failed, what was open stays open.
func TestUpdatesUnknown(t *testing.T) {
	now := time.Now()
	c := newCore(t, now)
	host := scannedHost(t, c, "m1", agentScan)
	c.SetNow(func() time.Time { return now.Add(time.Minute) })
	_, _ = c.Enqueue(host, model.JobScan, model.JobParams{}, "test")
	i, k := strings.Index(agentScan, "@@upgradable"), strings.Index(agentScan, "@@reboot")
	j := agentRun(t, c, host, agentScan[:i]+"@@error\napt kann die Updates nicht berechnen (E: Unmet dependencies)\n"+agentScan[k:])
	r, _ := c.Row(host)
	if j.State != model.JobFailed || !strings.Contains(r.LastError, "Unmet dependencies") || r.Security != 1 {
		t.Errorf("job %s, error %q, security %d", j.State, r.LastError, r.Security)
	}
}

const winScan = `
@@os
ID=windows
VERSION_ID="2022"
PRETTY_NAME="Windows Server 2022"
@@pkgmgr
winupdate
@@refresh
0
@@installed
%INSTALLED%
@@upgradable
%OPEN%
@@reboot
no
@@pkglog
now	%NOW%
%LOG%
@@end
`

// Rollout ring with Windows: an open update is called "verfügbar", an installed one "installiert" –
// the second ring must recognize it, from the history as well as from the job.
func TestRolloutRingWindows(t *testing.T) {
	t0 := time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local)
	now := t0
	c := newCore(t, t0)
	c.SetNow(func() time.Time { return now })
	lead := c.Groups()[0]
	follow, errs, err := c.SaveGroup(model.Group{Name: "Ring 2", Mode: model.ModeAll, Days: []int{0, 1, 2, 3, 4, 5, 6}, Start: "02:00", Duration: 180, After: lead.ID, AfterDays: 2})
	if err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	scan := func(open, installed, log string) string {
		return strings.NewReplacer("%OPEN%", open, "%INSTALLED%", installed, "%LOG%", log, "%NOW%", itoa(now.Unix())).Replace(winScan)
	}
	const kb = "KB5031364\t-\tverfügbar\t1\tWindows Update\tKB5031364\tCritical\tKumulatives Update"
	first := scannedHost(t, c, "win1", scan(kb, "7-Zip\t23.01\t-\t-\tx86_64", ""))
	second := scannedHost(t, c, "win2", scan(kb, "7-Zip\t23.01\t-\t-\tx86_64", ""))
	if err := c.SetGroup([]string{second}, follow.ID); err != nil {
		t.Fatal(err)
	}
	waiting := func() bool {
		d, err := c.Detail(second, nil)
		if err != nil || d.Policy.Ring == nil {
			t.Fatalf("%+v %v", d.Policy, err)
		}
		return slices.Contains(d.Policy.Ring.Waiting, "KB5031364")
	}
	// installed in the first ring; the job itself saw no change (it needs a restart)
	now = t0.Add(time.Hour)
	_, _ = c.Enqueue(first, model.JobScan, model.JobParams{}, "test")
	agentRun(t, c, first, scan("", "7-Zip\t23.01\t-\t-\tx86_64\nKB5031364\tinstalliert\t-\t-\tx86_64",
		"chg\t"+itoa(now.Unix()-60)+"\tinstall\tKB5031364\t-\t-\t-\tMoUpdateOrchestrator\tKumulatives Update (KB5031364)"))
	if !waiting() {
		t.Error("not waiting on day 0")
	}
	now = t0.Add(50 * time.Hour)
	if waiting() {
		t.Error("still waiting two days after the first ring installed it")
	}
}
