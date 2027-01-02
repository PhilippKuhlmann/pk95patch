package core_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"pk95patch/internal/core"
	"pk95patch/internal/fake"
	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
	"pk95patch/internal/notify"
	"pk95patch/internal/store"
	"pk95patch/internal/vuln"
)

func newCore(t *testing.T, now time.Time) *core.Core {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c, err := core.New(st, core.Options{Version: "test", DataDir: dir, Demo: true})
	if err != nil {
		t.Fatal(err)
	}
	c.SetNow(func() time.Time { return now })
	// no network in tests: lookups go to a server that knows nothing
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	c.OSV.Base, c.EOL.Base = srv.URL, srv.URL
	return c
}

// waitIdle waits until no job is queued or running.
func waitIdle(t *testing.T, c *core.Core) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	idle := 0
	for time.Now().Before(deadline) {
		busy := c.BusyForTest() // first: its follow-up jobs (a reboot after an upgrade) are in the list then
		list, _ := c.St.Jobs(store.JobFilter{States: []string{model.JobQueued, model.JobRunning}})
		if len(list) == 0 && !busy {
			if idle++; idle >= 5 {
				return
			}
		} else {
			idle = 0
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("jobs did not finish")
}

func hostByName(t *testing.T, c *core.Core, name string) model.Host {
	t.Helper()
	for _, h := range c.Hosts() {
		if h.Name == name {
			return h
		}
	}
	t.Fatalf("host %s missing", name)
	return model.Host{}
}

func TestWindows(t *testing.T) {
	loc := time.Local
	g := model.Group{Mode: model.ModeSecurity, Start: "23:00", Duration: 120, Days: []int{1}} // Monday 23:00–01:00
	mon := time.Date(2026, 11, 23, 23, 30, 0, 0, loc)                                         // a Monday
	if start, in := core.WindowAt(g, mon); !in || start.Hour() != 23 {
		t.Errorf("monday 23:30: %v %v", start, in)
	}
	if _, in := core.WindowAt(g, mon.Add(89*time.Minute)); !in {
		t.Error("tuesday 00:59 belongs to the monday window")
	}
	if _, in := core.WindowAt(g, mon.Add(90*time.Minute)); in {
		t.Error("tuesday 01:00 is the end of the window (exclusive)")
	}
	if _, in := core.WindowAt(g, mon.Add(150*time.Minute)); in {
		t.Error("tuesday 02:00 is outside")
	}
	if _, in := core.WindowAt(g, mon.AddDate(0, 0, 1)); in {
		t.Error("tuesday 23:30 is not a window day")
	}
	next := core.NextWindow(g, mon.Add(3*time.Hour))
	if next.Weekday() != time.Monday || next.Before(mon) || next.Sub(mon) < 6*24*time.Hour {
		t.Errorf("next = %v", next)
	}
	if !core.NextWindow(model.Group{Mode: model.ModeOff, Start: "03:00", Duration: 60}, mon).IsZero() {
		t.Error("mode off has a window")
	}
	daily := model.Group{Mode: model.ModeAll, Start: "03:00", Duration: 60}
	if n := core.NextWindow(daily, time.Date(2026, 11, 21, 4, 0, 0, 0, loc)); n.Day() != 22 || n.Hour() != 3 {
		t.Errorf("daily next = %v", n)
	}
}

func TestMatchAny(t *testing.T) {
	cases := []struct {
		name string
		pats []string
		want bool
	}{
		{"mysql-server-8.0", []string{"mysql-*"}, true},
		{"mariadb-server", []string{"mysql-*"}, false},
		{"linux-image-6.1.0-28-amd64", []string{"linux-image-*-amd64"}, true},
		{"libssl3", []string{"libssl?"}, true},
		{"openssl", []string{"openssl"}, true},
		{"openssl-libs", []string{"openssl"}, false},
	}
	for _, tc := range cases {
		if got := core.MatchAny(tc.name, tc.pats); got != tc.want {
			t.Errorf("%s %v = %v", tc.name, tc.pats, got)
		}
	}
}

func TestPolicyParams(t *testing.T) {
	now := time.Date(2026, 11, 21, 3, 0, 0, 0, time.Local)
	st := core.HostState{
		Inv: hostscript.Inventory{Held: []string{"tzdata"}, Upgradable: []hostscript.Upgrade{
			{Name: "openssl", New: "2", Security: true}, {Name: "mysql-server", New: "2", Security: true},
			{Name: "tzdata", New: "2", Security: true}, {Name: "curl", New: "2"}, {Name: "nginx", New: "2", Security: true},
		}},
		FirstSeen: map[string]int64{"openssl=2": now.AddDate(0, 0, -5).Unix(), "nginx=2": now.AddDate(0, 0, -1).Unix(), "curl=2": now.AddDate(0, 0, -9).Unix()},
	}
	g := model.Group{Mode: model.ModeSecurity, Exclude: []string{"mysql-*"}, Reboot: model.RebootNeeded}
	p, n := core.PolicyParams(g, st, now)
	if n != 2 || p.Mode != model.ModeSecurity || !p.Reboot || !slices.Equal(p.Exclude, []string{"mysql-*"}) {
		t.Errorf("security: %+v %d", p, n) // openssl, nginx (tzdata held, mysql excluded)
	}
	g.Delay, g.Mode = 3, model.ModeAll
	p, n = core.PolicyParams(g, st, now)
	if n != 2 || p.Mode != model.ModePackages || !slices.Equal(p.Packages, []string{"openssl", "curl"}) {
		t.Errorf("delay: %+v %d", p, n) // nginx is only one day old
	}
	// exactly the versions that waited long enough (audit 12/2026)
	if !slices.Equal(p.Pin, []string{"openssl@2", "curl@2"}) {
		t.Errorf("pin = %v", p.Pin)
	}
}

func TestPolicyRunInWindow(t *testing.T) {
	fake.JobDelay = 0
	now := time.Date(2026, 11, 21, 3, 10, 0, 0, time.Local) // inside the demo group "Webserver" (daily 03:00–05:00)
	c := newCore(t, now)
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c) // first scans
	web01 := hostByName(t, c, "web01")
	row, _ := c.Row(web01.ID)
	if row.State != core.StateSecurity || row.Security != 11 || row.GroupName != "Webserver" {
		t.Fatalf("before: %+v", row)
	}
	c.Tick()
	waitIdle(t, c)
	jobs, _ := c.St.Jobs(store.JobFilter{HostID: web01.ID})
	var kinds []string
	for _, j := range jobs {
		kinds = append(kinds, j.Kind+":"+j.State)
	}
	// newest first: the reboot the policy allows, the upgrade, the first scan
	if !slices.Equal(kinds, []string{"reboot:ok", "upgrade:ok", "scan:ok"}) {
		t.Fatalf("jobs = %v", kinds)
	}
	up, _ := c.St.Job(jobs[1].ID)
	if up.Params.Mode != model.ModeSecurity || !slices.Contains(up.Params.Exclude, "mariadb-*") || len(up.Changes) != 11 {
		t.Errorf("upgrade = %+v (changes %d)", up.Params, len(up.Changes))
	}
	if !strings.HasPrefix(up.Trigger, "Richtlinie") {
		t.Errorf("trigger = %q", up.Trigger)
	}
	row, _ = c.Row(web01.ID)
	if row.Security != 0 || row.Updates != 4 { // mariadb (excluded) and plain updates stay
		t.Errorf("after: %+v", row)
	}
	// once per window: another tick in the same window does nothing
	c.Tick()
	waitIdle(t, c)
	if again, _ := c.St.Jobs(store.JobFilter{HostID: web01.ID}); len(again) != len(jobs) {
		t.Errorf("second run in the same window: %d jobs", len(again))
	}
}

func kinds(t *testing.T, c *core.Core, hostID string) []string {
	t.Helper()
	jobs, _ := c.St.Jobs(store.JobFilter{HostID: hostID})
	var out []string
	for _, j := range jobs {
		out = append(out, j.Kind+":"+j.State)
	}
	return out
}

// Proxmox cluster "pve-cluster": pve01 runs guests, pve02 is empty. The policy upgrades both
// with a full-upgrade but restarts only empty nodes, one at a time.
func TestProxmoxClusterReboots(t *testing.T) {
	fake.JobDelay = 0
	now := time.Date(2026, 11, 21, 2, 10, 0, 0, time.Local) // window "Hypervisoren" 02:00–05:00
	c := newCore(t, now)
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	runner := c.Demo.(*fake.Runner)
	waitIdle(t, c)
	pve1, pve2 := hostByName(t, c, "pve01"), hostByName(t, c, "pve02")
	row, _ := c.Row(pve1.ID)
	if row.PVE == nil || row.PVE.Cluster != "pve-cluster" || row.PVE.Guests() != 6 || !slices.Equal(row.RepoIssues, []string{"enterprise-unauthorized"}) {
		t.Fatalf("pve01 row = %+v", row)
	}
	c.Tick()
	waitIdle(t, c)
	if got := kinds(t, c, pve2.ID); !slices.Equal(got, []string{"reboot:ok", "upgrade:ok", "scan:ok"}) {
		t.Errorf("pve02 = %v", got)
	}
	if got := kinds(t, c, pve1.ID); !slices.Equal(got, []string{"upgrade:ok", "scan:ok"}) {
		t.Errorf("pve01 (guests running) = %v", got)
	}
	d, _ := c.Detail(pve1.ID, nil)
	if !strings.Contains(d.RebootHold, "4 VMs und 2 Container") {
		t.Errorf("hold = %q", d.RebootHold)
	}
	// the guests are migrated away; pve02 has just restarted and has not reported back yet
	runner.SetPVE("pve01", "product=pve\nversion=8.3.0\ncluster=pve-cluster\nquorate=yes\nvms=0\ncts=0\n")
	_, _ = c.Enqueue(pve1.ID, model.JobScan, model.JobParams{}, "test")
	waitIdle(t, c)
	c.Tick()
	waitIdle(t, c)
	if got := kinds(t, c, pve1.ID); got[0] == "reboot:ok" {
		t.Errorf("pve01 restarted while pve02 was restarting: %v", got)
	}
	if d, _ := c.Detail(pve1.ID, nil); !strings.Contains(d.RebootHold, "pve02") {
		t.Errorf("hold = %q", d.RebootHold)
	}
	// 20 minutes later pve02 is back (its post-reboot scan ran): now pve01 restarts
	c.SetNow(func() time.Time { return now.Add(20 * time.Minute) })
	c.Tick() // pve02: scan after the reboot
	waitIdle(t, c)
	c.Tick()
	waitIdle(t, c)
	if got := kinds(t, c, pve1.ID); got[0] != "reboot:ok" {
		t.Errorf("pve01 after pve02 returned = %v", got)
	}
	// pbs01 (same policy) has a backup running: upgraded, not restarted
	pbs := hostByName(t, c, "pbs01")
	if got := kinds(t, c, pbs.ID); slices.Contains(got, "reboot:ok") || !slices.Contains(got, "upgrade:ok") {
		t.Errorf("pbs01 with a running task = %v", got)
	}
	if d, _ := c.Detail(pbs.ID, nil); !strings.Contains(d.RebootHold, "Backup-Server läuft 1 Aufgabe") {
		t.Errorf("pbs hold = %q", d.RebootHold)
	}
	// the state says idle, but on the host a task started meanwhile: the guard refuses
	runner.SetPVE("pbs01", "product=pbs\nversion=3.3.2-1\npbs=yes\ntasks=0\n")
	_, _ = c.Enqueue(pbs.ID, model.JobScan, model.JobParams{}, "test")
	waitIdle(t, c)
	runner.SetPVE("pbs01", "product=pbs\nversion=3.3.2-1\npbs=yes\ntasks=2\n")
	c.SetNow(func() time.Time { return now.Add(40 * time.Minute) })
	c.Tick()
	waitIdle(t, c)
	if got := kinds(t, c, pbs.ID); got[0] != "reboot:canceled" {
		t.Errorf("guarded reboot = %v", got)
	}
	// the backup finished: after the fresh scan the reboot happens
	runner.SetPVE("pbs01", "product=pbs\nversion=3.3.2-1\npbs=yes\ntasks=0\n")
	for range 3 {
		c.Tick()
		waitIdle(t, c)
	}
	if got := kinds(t, c, pbs.ID); got[0] != "reboot:ok" {
		t.Errorf("pbs01 after the backup = %v", got)
	}
}

const agentScan = `
@@os
ID=debian
VERSION_ID="12"
PRETTY_NAME="Debian GNU/Linux 12 (bookworm)"
@@kernel
6.1.0-28-amd64
x86_64
@@pkgmgr
apt
@@refresh
0
@@installed
openssl	3.0.11-1~deb12u2			amd64
libssl3	3.0.11-1~deb12u2	openssl		amd64
@@held
@@upgradable
libssl3	3.0.11-1~deb12u2	3.0.15-1~deb12u1	1	Debian-Security:12/stable-security
@@reboot
no
@@end
`

func TestAgentFlow(t *testing.T) {
	c := newCore(t, time.Now())
	if _, err := c.RegisterAgent(model.AgentRegister{Key: "wrong", AgentID: "m1"}); err != core.ErrBadKey {
		t.Fatalf("wrong key: %v", err)
	}
	reg, err := c.RegisterAgent(model.AgentRegister{Key: c.Settings().EnrollKey, AgentID: "m1", Hostname: "app01", Version: "1.0"})
	if err != nil {
		t.Fatal(err)
	}
	if id, err := c.St.AgentHost(reg.Token); err != nil || id != reg.HostID {
		t.Fatalf("token: %v %v", id, err)
	}
	// the registration queued a scan: the poll hands it out at once
	j, err := c.AgentPoll(context.Background(), reg.HostID, time.Second)
	if err != nil || j.Kind != model.JobScan || j.Timeout == 0 {
		t.Fatalf("poll = %+v %v", j, err)
	}
	if err := c.AgentResult("other-host", model.AgentResult{ID: j.ID}); err == nil {
		t.Error("result of a foreign job accepted")
	}
	if err := c.AgentResult(reg.HostID, model.AgentResult{ID: j.ID, Output: agentScan, Log: "Hit:1"}); err != nil {
		t.Fatal(err)
	}
	// a repeated delivery changes nothing
	if err := c.AgentResult(reg.HostID, model.AgentResult{ID: j.ID, Output: "", Exit: 9}); err != nil {
		t.Fatal(err)
	}
	// nothing else: the next poll waits and returns empty, unless a job arrives meanwhile
	go func() {
		time.Sleep(100 * time.Millisecond)
		_, _ = c.Enqueue(reg.HostID, model.JobUpgrade, model.JobParams{Mode: model.ModeSecurity}, "test")
	}()
	start := time.Now()
	j2, _ := c.AgentPoll(context.Background(), reg.HostID, 5*time.Second)
	if j2.Kind != model.JobUpgrade || time.Since(start) > 2*time.Second {
		t.Errorf("woken poll = %+v after %v", j2, time.Since(start))
	}
	// the answer of that poll never reached the agent: its next poll gets the job again
	j3, _ := c.AgentPoll(context.Background(), reg.HostID, time.Second)
	if j3.ID != j2.ID {
		t.Errorf("lost job not handed out again: %+v", j3)
	}
	_ = c.AgentResult(reg.HostID, model.AgentResult{ID: j3.ID, Output: agentScan})
	row, _ := c.Row(reg.HostID)
	if row.Name != "app01" || row.State != core.StateSecurity || row.Security != 1 || row.OS != "Debian GNU/Linux 12 (bookworm)" {
		t.Errorf("row = %+v", row)
	}
	done, _ := c.St.Job(j.ID)
	if done.State != model.JobOK || done.Summary != "1 Update, davon 1 Sicherheit" || done.Output != "Hit:1" {
		t.Errorf("job = %+v", done)
	}
	// re-registration of the same machine keeps the host – with its current token
	again := model.AgentRegister{Key: c.Settings().EnrollKey, AgentID: "m1", Hostname: "app01", Token: reg.Token}
	reg2, err := c.RegisterAgent(again)
	if err != nil || reg2.HostID != reg.HostID {
		t.Errorf("same machine got a new host (%v)", err)
	}
	if _, err := c.St.AgentHost(reg.Token); err == nil {
		t.Error("old token still valid")
	}
	// the enrollment key and the machine ID alone (or the token of another host) take over nothing
	other, _ := c.RegisterAgent(model.AgentRegister{Key: again.Key, AgentID: "m9", Hostname: "x"})
	for _, tok := range []string{"", reg.Token, other.Token} {
		again.Token = tok
		if _, err := c.RegisterAgent(again); !errors.Is(err, core.ErrKnownAgent) {
			t.Errorf("registered host taken over with token %q: %v", tok, err)
		}
	}
	if id, err := c.St.AgentHost(reg2.Token); err != nil || id != reg.HostID {
		t.Error("the agent lost its access")
	}
	evs, _ := c.St.Events(context.Background(), "", 0, 50)
	n := 0
	for _, e := range evs {
		if strings.HasPrefix(e.Title, "Anmeldung abgelehnt") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d events for the refused registrations, want 1", n)
	}
	// the user resets the access: the machine may register again and keeps its host
	if err := c.ResetAgent(reg.HostID); err != nil {
		t.Fatal(err)
	}
	again.Token = ""
	if reg3, err := c.RegisterAgent(again); err != nil || reg3.HostID != reg.HostID {
		t.Errorf("after the reset: %+v %v", reg3, err)
	}
}

func TestAgentReclaimAndDeadline(t *testing.T) {
	now := time.Now()
	c := newCore(t, now)
	reg, _ := c.RegisterAgent(model.AgentRegister{Key: c.Settings().EnrollKey, AgentID: "m3", Hostname: "db"})
	scan, _ := c.AgentPoll(context.Background(), reg.HostID, time.Second)
	_ = c.AgentResult(reg.HostID, model.AgentResult{ID: scan.ID, Output: agentScan})
	// a reboot is handed out, the machine restarts before the agent answers
	rb, _ := c.Enqueue(reg.HostID, model.JobReboot, model.JobParams{}, "test")
	if rb.Deadline == 0 {
		t.Error("reboot without deadline")
	}
	got, _ := c.AgentPoll(context.Background(), reg.HostID, time.Second)
	if got.ID != rb.ID {
		t.Fatalf("poll = %+v", got)
	}
	c.SetNow(func() time.Time { return now.Add(5 * time.Minute) })
	_, _ = c.AgentPoll(context.Background(), reg.HostID, 10*time.Millisecond)
	if j, _ := c.St.Job(rb.ID); j.State != model.JobOK {
		t.Errorf("reboot after the agent came back = %+v", j)
	}
	// a job whose deadline passed is not handed out and ends in the next tick
	late, _ := c.EnqueueUntil(reg.HostID, model.JobUpgrade, model.JobParams{Mode: model.ModeAll}, "test", now.Add(6*time.Minute).Unix())
	c.SetNow(func() time.Time { return now.Add(10 * time.Minute) })
	if j, _ := c.AgentPoll(context.Background(), reg.HostID, 10*time.Millisecond); j.ID != 0 {
		t.Errorf("expired job handed out: %+v", j)
	}
	c.Tick()
	if j, _ := c.St.Job(late.ID); j.State != model.JobFailed || !strings.Contains(j.Summary, "Frist") {
		t.Errorf("expired job = %+v", j)
	}
}

func TestAssessDistroAndVendor(t *testing.T) {
	now := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	c := newCore(t, now)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/debian.json":
			_, _ = w.Write([]byte(`[{"cycle":"12","eol":"2028-06-30","support":"2026-06-10"}]`))
		case "/api/openssl.json":
			_, _ = w.Write([]byte(`[{"cycle":"3.0","eol":"2026-09-07"}]`))
		case "/api/nginx.json":
			_, _ = w.Write([]byte(`[{"cycle":"1.24","eol":"2024-04-23"}]`))
		case "/v1/querybatch":
			var req struct {
				Queries []struct {
					Package struct{ Name string } `json:"package"`
				} `json:"queries"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			out := []map[string]any{}
			for _, q := range req.Queries {
				if q.Package.Name == "openssl" {
					out = append(out, map[string]any{"vulns": []map[string]string{{"id": "DEBIAN-CVE-2025-0001"}, {"id": "DEBIAN-CVE-2025-0002"}, {"id": "DEBIAN-CVE-2025-0003"}}})
				} else {
					out = append(out, map[string]any{})
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": out})
		case "/v1/vulns/DEBIAN-CVE-2025-0001":
			_, _ = w.Write([]byte(`{"id":"DEBIAN-CVE-2025-0001","severity":[{"type":"CVSS_V3","score":"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"}],
				"affected":[{"package":{"name":"openssl","ecosystem":"Debian:12"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"3.0.15-1~deb12u1"}]}]}]}`))
		case "/v1/vulns/DEBIAN-CVE-2025-0003": // high, no fix in Debian yet
			_, _ = w.Write([]byte(`{"id":"DEBIAN-CVE-2025-0003","severity":[{"type":"CVSS_V3","score":"CVSS:3.1/AV:N/AC:L/PR:N/UI:R/S:U/C:H/I:H/A:N"}],
				"affected":[{"package":{"name":"openssl","ecosystem":"Debian:12"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"}]}]}]}`))
		case "/v1/vulns/DEBIAN-CVE-2025-0002":
			_, _ = w.Write([]byte(`{"id":"DEBIAN-CVE-2025-0002","affected":[{"package":{"name":"openssl","ecosystem":"Debian:12"},"ecosystem_specific":{"urgency":"unimportant"}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c.OSV.Base, c.EOL.Base = srv.URL, srv.URL
	reg, _ := c.RegisterAgent(model.AgentRegister{Key: c.Settings().EnrollKey, AgentID: "m2", Hostname: "web"})
	j, _ := c.AgentPoll(context.Background(), reg.HostID, time.Second)
	out := strings.Replace(agentScan, "@@held", "nginx\t1.24.0-1~bookworm\t\t\tamd64\n@@held", 1) // nginx.org package
	_ = c.AgentResult(reg.HostID, model.AgentResult{ID: j.ID, Output: out})
	c.Assess(context.Background(), reg.HostID)
	rk := c.HostRisk(reg.HostID)
	if rk.OS == nil || rk.OS.State != vuln.EOLSecurity || rk.Ecosystem != "Debian:12" {
		t.Fatalf("os = %+v eco %q err %q", rk.OS, rk.Ecosystem, rk.Error)
	}
	byID := map[string]core.SoftwareRisk{}
	for _, s := range rk.Software {
		byID[s.ID] = s
	}
	ssl := byID["openssl"]
	// upstream 3.0 ended, but Debian 12 maintains its package until 2028
	if ssl.EOL == nil || ssl.EOL.State != vuln.EOLDistro || ssl.EOL.UpstreamState != vuln.EOLEnded || ssl.EOL.EOL != "2028-06-30" {
		t.Errorf("openssl eol = %+v", ssl.EOL)
	}
	if len(ssl.Vulns) != 2 || ssl.Vulns[0].ID != "CVE-2025-0001" || ssl.Vulns[0].Severity != vuln.SevCritical || ssl.Fixable != 1 ||
		ssl.FixCounts[vuln.SevCritical] != 1 || ssl.FixCounts[vuln.SevHigh] != 0 || ssl.Counts[vuln.SevHigh] != 1 {
		t.Errorf("openssl vulns = %+v", ssl.Vulns) // the unimportant one is dropped
	}
	ng := byID["nginx"]
	if !ng.Vendor || ng.EOL == nil || ng.EOL.State != vuln.EOLEnded || ng.EOL.Via != "upstream" {
		t.Errorf("nginx.org eol = %+v", ng.EOL)
	}
	row, _ := c.Row(reg.HostID)
	// the high finding without a fix is counted apart
	if row.Vulns.Critical != 1 || row.Vulns.High != 0 || row.Vulns.OpenHigh != 1 || row.Vulns.Open != 1 || row.Vulns.Fixable != 1 ||
		row.EOL != vuln.EOLEnded || !slices.Contains(row.EOLItems, "Nginx 1.24") {
		t.Errorf("row = %+v", row)
	}
}

func TestGroupValidation(t *testing.T) {
	c := newCore(t, time.Now())
	_, errs, err := c.SaveGroup(model.Group{Name: "", Mode: "x", Start: "25:00", Duration: 5, Exclude: []string{"ok-*", "bad;rm"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"name", "mode", "start", "duration", "exclude"} {
		if errs[f] == "" {
			t.Errorf("no error for %s: %v", f, errs)
		}
	}
	g, errs, _ := c.SaveGroup(model.Group{Name: "Web", Mode: model.ModeAll, Start: "02:30", Duration: 60, Days: []int{0, 1, 2, 3, 4, 5, 6, 6}, Exclude: []string{"a-*, b-*"}})
	if len(errs) > 0 || len(g.Days) != 0 || !slices.Equal(g.Exclude, []string{"a-*", "b-*"}) {
		t.Errorf("saved = %+v %v", g, errs)
	}
	if err := c.DeleteGroup(core.DefaultGroupID); err == nil {
		t.Error("default group deleted")
	}
}

func TestSSHHostValidation(t *testing.T) {
	c := newCore(t, time.Now())
	_, errs, _ := c.SaveHost(model.Host{Transport: model.TransportSSH, Address: "bad host;", Port: 70000, User: "Root!"})
	for _, f := range []string{"address", "port", "user"} {
		if errs[f] == "" {
			t.Errorf("no error for %s: %v", f, errs)
		}
	}
	_, errs, _ = c.SaveHost(model.Host{Transport: model.TransportAgent, Name: "x"})
	if errs["transport"] == "" {
		t.Error("agent host created by hand")
	}
	h, errs, _ := c.SaveHost(model.Host{Transport: model.TransportSSH, Address: "10.0.0.5", Port: 22, User: "admin", Sudo: true})
	if len(errs) > 0 || h.Port != 22 || h.Name != "10.0.0.5" || h.GroupID != core.DefaultGroupID {
		t.Errorf("host = %+v %v", h, errs)
	}
	// moving it to another address forgets the pinned host key
	h.HostKey = ""
	_ = c.St.Put("host", h.ID, model.Host{ID: h.ID, Name: h.Name, Transport: h.Transport, Address: h.Address, Port: 22, User: "admin", GroupID: h.GroupID, HostKey: "ssh-ed25519 AAAA"})
	h.Address = "10.0.0.6"
	h2, _, _ := c.SaveHost(h)
	if h2.HostKey != "" {
		t.Error("host key kept after the address changed")
	}
}

func TestNotifications(t *testing.T) {
	var mu sync.Mutex
	var got []map[string]any
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		got = append(got, m)
		mu.Unlock()
	}))
	defer hook.Close()
	c := newCore(t, time.Now())
	// validation: push without a URL
	errs, _ := c.SaveNotify(core.NotifySettings{Settings: notify.Settings{HookEnabled: true, HookKind: "json"}})
	if errs["hook_url"] == "" {
		t.Errorf("errs = %v", errs)
	}
	n := core.NotifySettings{Settings: notify.Settings{HookEnabled: true, HookKind: "json", HookURL: hook.URL, HookToken: "geheim", SMTPPort: 587},
		Kinds: map[string]bool{"upgrade_ok": true}, Digest: "daily", DigestHour: 7}
	if errs, err := c.SaveNotify(n); err != nil || len(errs) > 0 {
		t.Fatalf("save: %v %v", errs, err)
	}
	// saving again without the secret keeps it; the general settings form does not touch it
	n.HookToken = ""
	_, _ = c.SaveNotify(n)
	_, _ = c.SaveSettings(c.Settings())
	if c.Settings().Notify.HookToken != "geheim" {
		t.Error("secret lost")
	}
	// the stored secret never follows a new destination (audit 12/2026)
	other := n
	other.HookURL = "https://elsewhere.example/hook"
	if errs, _ := c.SaveNotify(other); errs["hook_token"] == "" || c.Settings().Notify.HookURL != hook.URL {
		t.Errorf("token followed a new URL: %v", errs)
	}
	if err := c.TestNotify(context.Background(), other.Settings); err == nil || strings.Contains(err.Error(), "geheim") {
		t.Errorf("test with a new URL: %v", err)
	}
	ns := c.Settings().Notify
	if !ns.Wants("upgrade_failed") || !ns.Wants("upgrade_ok") || ns.Wants("reboot_ok") {
		t.Errorf("kinds: defaults and choices wrong")
	}
	c.Alert("upgrade_ok", "info", "web01", "Updates installiert", "3 Pakete")
	c.Alert("upgrade_failed", "critical", "web02", "Update-Installation fehlgeschlagen", "Exit-Code 100")
	c.Alert("reboot_ok", "info", "web03", "Neustart ausgelöst", "") // not wanted
	c.FlushAlerts()
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 {
		t.Fatalf("messages = %d", len(got))
	}
	if title, _ := got[0]["title"].(string); !strings.Contains(title, "2 Meldungen von 2 Clients") || got[0]["severity"] != "critical" {
		t.Errorf("combined = %v", got[0])
	}
	// every event is in the log, notified or not
	evs, _ := c.St.Events(context.Background(), "", 0, 10)
	if len(evs) < 3 {
		t.Errorf("events = %d", len(evs))
	}
}

func TestDigest(t *testing.T) {
	fake.JobDelay = 0
	c := newCore(t, time.Now())
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	m := c.Digest(1)
	if !strings.HasPrefix(m.Title, "Tagesbericht: ") || m.Details == nil || len(m.Details.Rows) == 0 || len(m.Details.Facts) < 5 {
		t.Fatalf("digest = %+v", m)
	}
	found := false
	for _, r := range m.Details.Rows {
		if r.ID == "web01" && strings.Contains(r.Info, "11 Sicherheitsupdates") {
			found = true
		}
	}
	if !found {
		t.Errorf("rows = %+v", m.Details.Rows)
	}
	if html := notify.HTML(m); !strings.Contains(html, "web01") {
		t.Error("html without the host")
	}
}

// Services with replaced libraries: reported by scans, restarted by a restart job (protected
// ones refused) or by an upgrade with the policy option.
func TestRestartServices(t *testing.T) {
	fake.JobDelay = 0
	c := newCore(t, time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local))
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	db01 := hostByName(t, c, "db01")
	if r := c.State(db01.ID).Inv.Restart; len(r) != 3 || !r[0].Protected {
		t.Fatalf("restart = %+v", r)
	}
	j, err := c.Enqueue(db01.ID, model.JobRestart, model.JobParams{Units: []string{"redis.service", "sshd.service"}}, "test")
	if err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	j, _ = c.St.Job(j.ID)
	if j.State != model.JobOK || j.Summary != "2 Dienste neu gestartet" {
		t.Errorf("job = %s %q", j.State, j.Summary)
	}
	if r := c.State(db01.ID).Inv.Restart; len(r) != 1 || r[0].Unit != "dbus.service" {
		t.Errorf("after: %+v", r)
	}
	// the protected one is refused: the job fails
	j, _ = c.Enqueue(db01.ID, model.JobRestart, model.JobParams{Units: []string{"dbus.service"}}, "test")
	waitIdle(t, c)
	if j, _ = c.St.Job(j.ID); j.State != model.JobFailed || !strings.Contains(j.Summary, "dbus.service") {
		t.Errorf("protected: %s %q", j.State, j.Summary)
	}
	// upgrade with restart: the services of the updated libraries are restarted right away
	web01 := hostByName(t, c, "web01")
	j, _ = c.Enqueue(web01.ID, model.JobUpgrade, model.JobParams{Mode: model.ModePackages, Packages: []string{"libssl3", "openssl"}, Restart: true}, "test")
	waitIdle(t, c)
	if j, _ = c.St.Job(j.ID); j.State != model.JobOK || !strings.Contains(j.Summary, "3 Dienste neu gestartet") {
		t.Errorf("upgrade: %s %q", j.State, j.Summary)
	}
	if r := c.State(web01.ID).Inv; len(r.Restart) != 0 || len(r.Restarted) != 0 {
		t.Errorf("web01 state: restart %+v restarted %+v", r.Restart, r.Restarted)
	}
	// without the option the services stay listed
	j, _ = c.Enqueue(web01.ID, model.JobUpgrade, model.JobParams{Mode: model.ModePackages, Packages: []string{"nginx"}}, "test")
	waitIdle(t, c)
	if r := c.State(web01.ID).Inv.Restart; len(r) != 1 || r[0].Unit != "nginx.service" {
		t.Errorf("without option: %+v", r)
	}
}

// The patch report counts the jobs of the month and lists the changed packages per server.
func TestReport(t *testing.T) {
	fake.JobDelay = 0
	now := time.Date(2026, 11, 21, 3, 10, 0, 0, time.Local)
	c := newCore(t, now)
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	c.Tick() // policy run of "Webserver"
	waitIdle(t, c)
	from, to, title, err := c.MonthRange("")
	if err != nil || title != "Patch-Bericht November 2026" || from.Day() != 1 || !to.Equal(now.Add(time.Second)) {
		t.Fatalf("range %v %v %q %v", from, to, title, err)
	}
	r := c.ReportData(title, from, to)
	if r.Upgrades == 0 || r.Packages == 0 || r.Hosts != len(r.Servers) || len(r.Jobs) == 0 {
		t.Errorf("report: upgrades %d packages %d hosts %d/%d jobs %d", r.Upgrades, r.Packages, r.Hosts, len(r.Servers), len(r.Jobs))
	}
	var web01 *struct{ n int }
	for _, h := range r.Servers {
		if h.Name == "web01" {
			web01 = &struct{ n int }{len(h.Changes)}
			if h.Installed != len(h.Changes) || h.Installed == 0 {
				t.Errorf("web01: installed %d changes %d", h.Installed, len(h.Changes))
			}
		}
	}
	if web01 == nil {
		t.Error("web01 missing")
	}
	// the previous month has no jobs; a future month is refused
	if old, _, _, _ := c.MonthRange("2026-10"); old.Month() != time.October {
		t.Errorf("october = %v", old)
	}
	if _, _, _, err := c.MonthRange("2027-01"); err == nil {
		t.Error("future month accepted")
	}
	pdf, name, err := c.ReportPDF("2026-11", "")
	if err != nil || name != "pk95patch-bericht-2026-11.pdf" || !strings.HasPrefix(string(pdf), "%PDF-1.4") {
		t.Errorf("pdf %q %v", name, err)
	}
	m, err := c.ReportMessage("2026-10")
	if err != nil || len(m.Attachments) != 1 || m.Attachments[0].ContentType != "application/pdf" {
		t.Errorf("message: %v %+v", err, m.Attachments)
	}
}

// runPlan drives a plan until it stops (done, paused, canceled).
func runPlan(t *testing.T, c *core.Core, id string) core.Plan {
	t.Helper()
	for range 200 {
		c.AdvancePlans()
		waitIdle(t, c)
		p, err := c.GetPlan(id)
		if err != nil {
			t.Fatal(err)
		}
		if p.State != core.PlanRunning {
			return p
		}
	}
	p, _ := c.GetPlan(id)
	t.Fatalf("plan does not end: %+v", p.Nodes)
	return p
}

func guestsOn(c *core.Core, h model.Host) []int {
	var ids []int
	for _, g := range c.State(h.ID).Inv.PVE.GuestList {
		if g.Status == "running" {
			ids = append(ids, g.ID)
		}
	}
	return ids
}

func TestPVEPlan(t *testing.T) {
	fake.JobDelay = 0
	c := newCore(t, time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local))
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	targets := c.PlanTargets()
	kinds := map[string]string{}
	for _, tg := range targets {
		kinds[tg.Title] = tg.Kind
	}
	if kinds["Cluster „ceph-prod“"] != "cluster" || kinds["Cluster „pve-cluster“"] != "two" || kinds["Einzelknoten pvesolo"] != "standalone" {
		t.Fatalf("targets = %+v", targets)
	}

	// 3 nodes + Ceph, guests migrated away and back
	pv, err := c.PlanPreview("ceph-prod", core.PlanMigrate)
	if err != nil || len(pv.Blockers) > 0 || len(pv.Nodes) != 3 || !strings.Contains(pv.Topology, "Ceph") {
		t.Fatalf("preview: %v %+v", err, pv)
	}
	if m := pv.Nodes[0].Moves; len(m) != 3 || m[0].To == "ceph01" {
		t.Errorf("moves of ceph01 = %+v", m)
	}
	nodes := []model.Host{hostByName(t, c, "ceph01"), hostByName(t, c, "ceph02"), hostByName(t, c, "ceph03")}
	before := map[string][]int{}
	for _, h := range nodes {
		before[h.Name] = guestsOn(c, h)
	}
	p, err := c.StartPlan(core.PlanRequest{Key: "ceph-prod", Mode: core.PlanMigrate, Hosts: []string{nodes[0].ID, nodes[1].ID, nodes[2].ID}}, "test")
	if err != nil {
		t.Fatal(err)
	}
	// meanwhile a second plan for the cluster is refused and the policy leaves the nodes alone
	if _, err := c.StartPlan(core.PlanRequest{Key: "ceph-prod", Mode: core.PlanMigrate, Hosts: []string{nodes[0].ID}}, "test"); err == nil {
		t.Error("second plan started")
	}
	p = runPlan(t, c, p.ID)
	if p.State != core.PlanDone {
		t.Fatalf("plan %s: %s\n%+v", p.State, p.Message, p.Log)
	}
	for _, h := range nodes {
		if got := guestsOn(c, h); !slices.Equal(got, before[h.Name]) {
			t.Errorf("%s runs %v, before %v", h.Name, got, before[h.Name])
		}
		ks := kinds2(t, c, h.ID)
		for _, want := range []string{"upgrade:ok", "reboot:ok", "pve:ok"} {
			if !slices.Contains(ks, want) {
				t.Errorf("%s jobs %v without %s", h.Name, ks, want)
			}
		}
		if pp := c.State(h.ID).Inv.PVE; pp.CephHealth != "ok" || pp.Version != "8.3.0" {
			t.Errorf("%s after the plan: ceph %q version %q", h.Name, pp.CephHealth, pp.Version)
		}
	}
	for _, n := range p.Nodes {
		if n.State != "done" || !strings.Contains(n.Result, "weg- und zurückmigriert") {
			t.Errorf("node %s: %s %q", n.Name, n.State, n.Result)
		}
	}

	// a client that only claims to belong to the cluster cannot make the plan less careful
	// (audit 12/2026): its node list differs, and it is not in the list of the real members
	solo := hostByName(t, c, "pvesolo")
	saved := c.State(solo.ID)
	c.UpdateStateForTest(solo.ID, func(s *core.HostState) {
		pp := *s.Inv.PVE
		pp.Cluster, pp.Node, pp.QDevice = "ceph-prod", "0fake", true
		pp.Nodes = []hostscript.PVENode{{Name: "ceph01", Online: true}, {Name: "ceph02", Online: true}, {Name: "ceph03", Online: true}}
		s.Inv.PVE = &pp
	})
	if pv, _ := c.PlanPreview("ceph-prod", core.PlanMigrate); !slices.ContainsFunc(pv.Blockers, func(b string) bool { return strings.Contains(b, "verschiedene Cluster-Daten") }) {
		t.Errorf("fake member accepted: %v", pv.Blockers)
	}
	c.UpdateStateForTest(solo.ID, func(s *core.HostState) { *s = saved })

	// standalone: only in place
	if pv, _ := c.PlanPreview("host:"+solo.ID, core.PlanMigrate); len(pv.Blockers) == 0 {
		t.Error("migrate on a standalone node allowed")
	}
	p, err = c.StartPlan(core.PlanRequest{Key: "host:" + solo.ID, Mode: core.PlanInPlace, Hosts: []string{solo.ID}}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if p = runPlan(t, c, p.ID); p.State != core.PlanDone || slices.Contains(kinds2(t, c, solo.ID), "pve:ok") {
		t.Errorf("standalone: %s %s %v", p.State, p.Message, kinds2(t, c, solo.ID))
	}
	if got := guestsOn(c, solo); len(got) != 2 {
		t.Errorf("standalone guests = %v", got)
	}

	// 2 nodes with QDevice: pve01's guests go to pve02 and come back; the plan can be canceled
	pve1, pve2 := hostByName(t, c, "pve01"), hostByName(t, c, "pve02")
	p, err = c.StartPlan(core.PlanRequest{Key: "pve-cluster", Mode: core.PlanMigrate, Hosts: []string{pve1.ID, pve2.ID}}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if p = runPlan(t, c, p.ID); p.State != core.PlanDone {
		t.Fatalf("2 nodes: %s %s", p.State, p.Message)
	}
	if got := guestsOn(c, pve1); len(got) != 6 || len(guestsOn(c, pve2)) != 0 {
		t.Errorf("pve01 %v pve02 %v", got, guestsOn(c, pve2))
	}
	if !slices.ContainsFunc(p.Log, func(l core.PlanLog) bool { return strings.Contains(l.Text, "VM 102 (web-prod) → pve02") }) {
		t.Errorf("log: %+v", p.Log)
	}
	// a failing scan pauses the plan; resume repeats the step, cancel ends it
	runner := c.Demo.(*fake.Runner)
	runner.FailNextScan("ceph01")
	ceph1 := hostByName(t, c, "ceph01")
	p, err = c.StartPlan(core.PlanRequest{Key: "ceph-prod", Mode: core.PlanInPlace, Always: true, Hosts: []string{ceph1.ID}}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if p = runPlan(t, c, p.ID); p.State != core.PlanPaused || !strings.Contains(p.Message, "Prüfung fehlgeschlagen") {
		t.Fatalf("paused? %s %q", p.State, p.Message)
	}
	if !c.PlanHostForTest(ceph1.ID) {
		t.Error("paused plan does not hold the node")
	}
	if _, err := c.PlanAction(p.ID, "resume", "test"); err != nil {
		t.Fatal(err)
	}
	if p = runPlan(t, c, p.ID); p.State != core.PlanDone || !strings.Contains(p.Nodes[0].Result, "neu gestartet") {
		t.Errorf("after resume: %s %q %+v", p.State, p.Message, p.Nodes[0])
	}
	runner.FailNextScan("ceph01")
	p, _ = c.StartPlan(core.PlanRequest{Key: "ceph-prod", Mode: core.PlanInPlace, Hosts: []string{ceph1.ID}}, "test")
	p = runPlan(t, c, p.ID)
	if p, err = c.PlanAction(p.ID, "cancel", "test"); err != nil || p.State != core.PlanCanceled || c.PlanHostForTest(ceph1.ID) {
		t.Errorf("cancel: %v %s", err, p.State)
	}
}

func kinds2(t *testing.T, c *core.Core, hostID string) []string {
	t.Helper()
	jobs, _ := c.St.Jobs(store.JobFilter{HostID: hostID, Limit: 100})
	var out []string
	for _, j := range jobs {
		out = append(out, j.Kind+":"+j.State)
	}
	return out
}

// Policy full-upgrade: held-back packages are installed in the window when the removals fit.
func TestPolicyFullUpgrade(t *testing.T) {
	fake.JobDelay = 0
	now := time.Date(2026, 11, 21, 3, 10, 0, 0, time.Local) // window "Webserver" 03:00–05:00
	c := newCore(t, now)
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	web02 := hostByName(t, c, "web02")
	g, _ := c.Group(web02.GroupID)
	st := c.State(web02.ID)
	if len(st.Inv.KeptBack) != 2 || st.Inv.FullPlan == nil {
		t.Fatalf("web02: kept %v plan %+v", st.Inv.KeptBack, st.Inv.FullPlan)
	}
	// the software list says so instead of calling the package current; a hold is named as the reason
	st.Inv.Held = []string{"libnode72-compat", "unrelated"}
	if err := c.St.Put("state", web02.ID, st); err != nil {
		t.Fatal(err)
	}
	for _, e := range c.SoftwareList() {
		want := e.HostID == web02.ID && e.ID == "nodejs"
		if want != slices.Equal(e.Kept, []string{"nodejs"}) || want != slices.Equal(e.Holds, []string{"libnode72-compat"}) {
			t.Errorf("%s on %s: kept %v holds %v", e.ID, e.Host, e.Kept, e.Holds)
		}
	}
	st.Inv.Held = nil
	if err := c.St.Put("state", web02.ID, st); err != nil {
		t.Fatal(err)
	}
	// "safe" does not remove: the normal run (libnode72 would go)
	g.Mode, g.FullUpgrade = model.ModeAll, model.FullSafe
	if _, errs, err := c.SaveGroup(g); err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	if p, _ := core.PolicyParams(g, st, now); p.Mode != model.ModeAll {
		t.Errorf("safe: mode %s", p.Mode)
	}
	g.FullUpgrade = model.FullRemove
	if _, errs, err := c.SaveGroup(g); err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	if p, n := core.PolicyParams(g, st, now); p.Mode != model.ModeFull || !slices.Equal(p.Remove, []string{"libnode72"}) || !p.Fallback || n < 2 {
		t.Errorf("remove: %+v n=%d", p, n)
	}
	// a full-upgrade that installs nothing (a held dependency) is no reason for full mode
	stNone := st
	stNone.Inv.FullPlan = &hostscript.FullPlan{Install: []string{}, Remove: []string{}}
	if p, _ := core.PolicyParams(g, stNone, now); p.Mode != model.ModeAll {
		t.Errorf("empty full plan: mode %s", p.Mode)
	}
	// an excluded removal stays manual
	g2 := g
	g2.Exclude = append(slices.Clone(g.Exclude), "libnode*")
	if p, _ := core.PolicyParams(g2, st, now); p.Mode != model.ModeAll {
		t.Errorf("excluded removal: mode %s", p.Mode)
	}
	c.Tick()
	waitIdle(t, c)
	jobs, _ := c.St.Jobs(store.JobFilter{HostID: web02.ID, Kinds: []string{model.JobUpgrade}, Limit: 1})
	if len(jobs) == 0 || jobs[0].Params.Mode != model.ModeFull || jobs[0].State != model.JobOK {
		t.Fatalf("policy job = %+v", jobs)
	}
	if j, _ := c.St.Job(jobs[0].ID); !strings.Contains(j.Summary, "entfernt: libnode72") {
		t.Errorf("summary = %q", j.Summary)
	}
	if st := c.State(web02.ID); len(st.Inv.KeptBack) != 0 {
		t.Errorf("still kept back: %v", st.Inv.KeptBack)
	}
	if _, errs, _ := c.SaveGroup(model.Group{Name: "x", Mode: model.ModeAll, Start: "03:00", Duration: 60, FullUpgrade: "always"}); errs["full_upgrade"] == "" {
		t.Error("invalid option accepted")
	}
}

// Debian 12 → 13: check, upgrade only with a fresh check and the failing third-party source
// disabled; afterwards the host runs trixie and has no further offer.
func TestRelease(t *testing.T) {
	fake.JobDelay = 0
	c := newCore(t, time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local))
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	web01, web02, pve1 := hostByName(t, c, "web01"), hostByName(t, c, "db01"), hostByName(t, c, "pve01")
	for _, h := range []model.Host{web02, pve1} {
		if d, _ := c.Detail(h.ID, nil); d.Release != nil {
			t.Errorf("%s: offer %+v", h.Name, d.Release)
		}
	}
	d, _ := c.Detail(web01.ID, nil)
	if d.Release == nil || d.Release.To != "trixie" || d.Release.Check != nil {
		t.Fatalf("offer = %+v", d.Release)
	}
	if _, err := c.ReleaseParams(web01.ID, nil, true); err == nil {
		t.Error("upgrade without a check")
	}
	p, err := c.ReleaseCheckParams(web01.ID)
	if err != nil {
		t.Fatal(err)
	}
	j, _ := c.Enqueue(web01.ID, model.JobReleaseCheck, p, "test")
	waitIdle(t, c)
	if j, _ = c.St.Job(j.ID); j.State != model.JobOK || j.Summary != "Bereit für Debian 13 (trixie)" {
		t.Errorf("check job: %s %q", j.State, j.Summary)
	}
	d, _ = c.Detail(web01.ID, nil)
	if d.Release.Check == nil || !slices.Equal(d.Release.Disable, []string{"vendor-tools.list"}) || len(d.Release.Blockers) != 0 {
		t.Fatalf("after check: %+v", d.Release)
	}
	if _, err := c.ReleaseParams(web01.ID, nil, true); err == nil || !strings.Contains(err.Error(), "vendor-tools.list") {
		t.Errorf("without disabling: %v", err)
	}
	rp, err := c.ReleaseParams(web01.ID, []string{"vendor-tools.list"}, true)
	if err != nil {
		t.Fatal(err)
	}
	j, _ = c.Enqueue(web01.ID, model.JobRelease, rp, "test")
	waitIdle(t, c)
	if j, _ = c.St.Job(j.ID); j.State != model.JobOK || !strings.HasPrefix(j.Summary, "Jetzt Debian 13 (trixie)") || len(j.Changes) == 0 {
		t.Errorf("release job: %s %q %d", j.State, j.Summary, len(j.Changes))
	}
	if st := c.State(web01.ID); st.Inv.OS.Codename != "trixie" || st.ReleaseCheck != nil {
		t.Errorf("after: %q check %+v", st.Inv.OS.Codename, st.ReleaseCheck)
	}
	if d, _ := c.Detail(web01.ID, nil); d.Release != nil {
		t.Errorf("offer after the upgrade: %+v", d.Release)
	}
	// the reboot the job asked for; until the host reports back it counts as restarting
	if ks := kinds2(t, c, web01.ID); ks[0] != "reboot:ok" {
		t.Errorf("jobs = %v", ks)
	}
	if row, _ := c.Row(web01.ID); row.Rebooting == 0 {
		t.Error("not shown as restarting")
	}
	_, _ = c.Enqueue(web01.ID, model.JobScan, model.JobParams{}, "test")
	waitIdle(t, c)
	if row, _ := c.Row(web01.ID); row.Rebooting != 0 || row.Reboot {
		t.Errorf("after the scan: rebooting %d reboot %v", row.Rebooting, row.Reboot)
	}
}

func TestFetchFailure(t *testing.T) {
	log := "Get:1 http://deb.debian.org x\nE: Failed to fetch http://repository.netdata.cloud/repos/edge/x.deb  Hash Sum mismatch\nE: Unable to fetch some archives"
	if got := core.FetchFailureForTest(log); got != "repository.netdata.cloud" {
		t.Errorf("got %q", got)
	}
	if got := core.FetchFailureForTest("E: Sub-process /usr/bin/dpkg returned an error code (1)"); got != "" {
		t.Errorf("dpkg: %q", got)
	}
}

// An update block keeps the blocked version out of policy runs and manual selections.
func TestBlocks(t *testing.T) {
	fake.JobDelay = 0
	now := time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local)
	c := newCore(t, now)
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	web01 := hostByName(t, c, "web01")
	if _, errs, _ := c.SaveBlock(model.Block{Pattern: "x y", Scope: model.BlockAll}, "test"); errs["pattern"] == "" {
		t.Error("bad pattern accepted")
	}
	if _, errs, _ := c.SaveBlock(model.Block{Pattern: "php*", Scope: model.BlockAll, Until: now.Add(-time.Hour).Unix()}, "test"); errs["until"] == "" {
		t.Error("past date accepted")
	}
	b, errs, err := c.SaveBlock(model.Block{Pattern: "php8.2-*", Version: "8.2.26", Scope: model.BlockGroup, Target: web01.GroupID, Reason: "Regression"}, "test")
	if err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	g, _ := c.Group(web01.GroupID)
	st := c.State(web01.ID)
	p, n := core.PolicyParams(g, st, now, c.Blocks()...)
	if n != 7 || len(p.Block) != 1 || p.Block[0] != "php8.2-*@8.2.26" { // 11 security updates, 4 php8.2 blocked
		t.Errorf("policy: n=%d block=%v", n, p.Block)
	}
	d, _ := c.Detail(web01.ID, nil)
	if len(d.Blocked) != 4 || d.Blocked["php8.2-fpm"].ID != b.ID || !slices.Contains(d.Policy.Held, "php8.2-fpm") {
		t.Errorf("detail: blocked %v held %v", d.Blocked, d.Policy.Held)
	}
	pp := model.JobParams{Mode: model.ModePackages, Packages: []string{"php8.2-fpm"}}
	if err := c.BlockParams(web01.ID, &pp); err == nil || !strings.Contains(err.Error(), "gesperrt") {
		t.Errorf("explicit selection: %v", err)
	}
	if v := c.BlockViews(); len(v) != 1 || len(v[0].Holds) != 4 || v[0].ScopeName != "Richtlinie Webserver" {
		t.Errorf("views = %+v", v)
	}
	if err := c.ReleaseBlock(b.ID, "test"); err != nil || len(c.Blocks()) != 0 {
		t.Errorf("release: %v %d", err, len(c.Blocks()))
	}
	// a block with an end date expires by itself
	if _, _, err := c.SaveBlock(model.Block{Pattern: "nginx", Scope: model.BlockAll, Until: now.Add(time.Hour).Unix()}, "test"); err != nil {
		t.Fatal(err)
	}
	c.SetNow(func() time.Time { return now.Add(2 * time.Hour) })
	if len(c.Blocks()) != 0 {
		t.Error("expired block still active")
	}
}

// An update that is installed already can be blocked too: the history and the job show it, whatever
// the block covers, and removed packages are left alone.
func TestBlockInstalled(t *testing.T) {
	fake.JobDelay = 0
	now := time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local)
	c := newCore(t, now)
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	web01 := hostByName(t, c, "web01")
	j, err := c.Enqueue(web01.ID, model.JobUpgrade, model.JobParams{Mode: model.ModePackages, Packages: []string{"php8.2-fpm"}}, "test")
	if err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	v, err := c.JobView(j.ID)
	if err != nil || len(v.Changes) == 0 || len(v.Blocked) != 0 || v.Windows {
		t.Fatalf("job = %+v (%v)", v, err)
	}
	ch := v.Changes[0]
	save := func(b model.Block) {
		t.Helper()
		if _, errs, err := c.SaveBlock(b, "test"); err != nil || len(errs) > 0 {
			t.Fatal(err, errs)
		}
	}
	save(model.Block{Pattern: ch.Name, Version: ch.To, Scope: model.BlockHost, Target: web01.ID})
	save(model.Block{Pattern: ch.Name, Version: ch.To, Scope: model.BlockGroup, Target: web01.GroupID})
	v, _ = c.JobView(j.ID)
	if b := v.Blocked[ch.Name]; b.Scope != model.BlockGroup || !strings.Contains(b.ScopeName, "Richtlinie Webserver") || !strings.Contains(b.ScopeName, "web01") {
		t.Errorf("policy and client: %+v", b)
	}
	save(model.Block{Pattern: ch.Name, Version: ch.To, Scope: model.BlockAll})
	v, _ = c.JobView(j.ID)
	if b := v.Blocked[ch.Name]; b.Scope != model.BlockAll || b.ScopeName != "Alle Clients" {
		t.Errorf("all clients: %+v", b)
	}
	h, err := c.PkgHistory(store.PkgFilter{HostID: web01.ID, Query: ch.Name})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range h.Events {
		b, ok := h.Blocked[e.ID]
		if want := e.Name == ch.Name && e.To == ch.To && e.Action != "remove"; ok != want {
			t.Errorf("%s %s %s: blocked %v", e.Action, e.Name, e.To, b)
		} else if want {
			found = true
		}
	}
	if !found {
		t.Errorf("the installation is not in the history: %+v", h.Events)
	}
	// Windows: a KB has no version, a block without one covers it
	if c.InstalledBlock([]model.Block{{Pattern: "KB5048667", Scope: model.BlockAll}}, "KB5048667", "installiert") == nil ||
		c.InstalledBlock([]model.Block{{Pattern: "openssl", Version: "3.0.7-27.el9", Scope: model.BlockAll}}, "openssl", "1:3.0.7-27.el9_4") == nil {
		t.Error("KB or el9_4 not covered")
	}
}

// A job that waits for its client gets the blocks of the moment it is handed out.
func TestBlockWaitingJob(t *testing.T) {
	c := newCore(t, time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local))
	id := agentHost(t, c, "late", "", "")
	if _, err := c.Enqueue(id, model.JobUpgrade, model.JobParams{Mode: model.ModeAll, Block: []string{"curl@"}}, "test"); err != nil {
		t.Fatal(err)
	}
	if _, errs, err := c.SaveBlock(model.Block{Pattern: "openssl", Version: "3.0.15", Scope: model.BlockAll}, "test"); err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	j, err := c.AgentPoll(context.Background(), id, time.Second)
	if err != nil || j.Kind != model.JobUpgrade || !slices.Equal(j.Params.Block, []string{"openssl@3.0.15"}) {
		t.Errorf("job = %+v (%v)", j, err)
	}
}

// A freeze period stops policy installs (and moves the next window behind it).
func TestFreeze(t *testing.T) {
	fake.JobDelay = 0
	now := time.Date(2026, 12, 21, 3, 10, 0, 0, time.Local) // inside the "Webserver" window
	c := newCore(t, now)
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	web01 := hostByName(t, c, "web01")
	if _, errs, _ := c.SaveFreeze(model.Freeze{From: "2026-12-20", To: "2026-12-01", Scope: model.BlockAll}, "test"); errs["to"] == "" {
		t.Error("end before start accepted")
	}
	f, errs, err := c.SaveFreeze(model.Freeze{From: "2026-12-20", To: "2027-01-02", Scope: model.BlockGroup, Target: web01.GroupID, Reason: "Feiertage"}, "test")
	if err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	c.Tick()
	waitIdle(t, c)
	if ks := kinds2(t, c, web01.ID); slices.Contains(ks, "upgrade:ok") {
		t.Errorf("installed during the freeze: %v", ks)
	}
	row, _ := c.Row(web01.ID)
	if row.Frozen != "02.01.2027" || time.Unix(row.NextWindow, 0).Before(time.Date(2027, 1, 3, 0, 0, 0, 0, time.Local)) {
		t.Errorf("row: frozen %q next %v", row.Frozen, time.Unix(row.NextWindow, 0))
	}
	if v := c.FreezeViews(); len(v) != 1 || v[0].State != "active" || v[0].ScopeName != "Richtlinie Webserver" {
		t.Errorf("views = %+v", v)
	}
	if err := c.DeleteFreeze(f.ID, "test"); err != nil {
		t.Fatal(err)
	}
	c.Tick()
	waitIdle(t, c)
	if ks := kinds2(t, c, web01.ID); !slices.Contains(ks, "upgrade:ok") {
		t.Errorf("no install after the freeze was removed: %v", ks)
	}
}

// Rollout ring: the Ceph nodes come after "Hypervisoren" and install a version only two days
// after it ran there; a failure there would stop them.
func TestRolloutRing(t *testing.T) {
	fake.JobDelay = 0
	t0 := time.Date(2026, 11, 21, 2, 10, 0, 0, time.Local) // windows 02:00–05:00
	c := newCore(t, t0)
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	pve1, ceph1 := hostByName(t, c, "pve01"), hostByName(t, c, "ceph01")
	lead, _ := c.Group(pve1.GroupID)
	follow, _ := c.Group(ceph1.GroupID)
	follow.Mode, follow.Start, follow.Duration, follow.After, follow.AfterDays = model.ModeAll, "02:00", 180, lead.ID, 2
	if _, errs, err := c.SaveGroup(follow); err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	// a cycle is refused
	lead.After, lead.AfterDays = follow.ID, 1
	if _, errs, _ := c.SaveGroup(lead); errs["after"] == "" {
		t.Error("cycle accepted")
	}
	if err := c.DeleteGroup(lead.ID); err == nil {
		t.Error("deleted a policy another ring waits for")
	}
	c.Tick() // day 0: the first ring installs, the Ceph nodes wait
	waitIdle(t, c)
	if ks := kinds2(t, c, pve1.ID); !slices.Contains(ks, "upgrade:ok") {
		t.Fatalf("first ring: %v", ks)
	}
	if ks := kinds2(t, c, ceph1.ID); slices.Contains(ks, "upgrade:ok") {
		t.Errorf("second ring installed on day 0: %v", ks)
	}
	d, _ := c.Detail(ceph1.ID, nil)
	if r := d.Policy.Ring; r == nil || r.After != lead.Name || !slices.Contains(r.Waiting, "pve-manager") {
		t.Errorf("ring info = %+v", d.Policy.Ring)
	}
	// two days later: proven long enough
	c.SetNow(func() time.Time { return t0.Add(48*time.Hour + 5*time.Minute) })
	for range 3 {
		c.Tick()
		waitIdle(t, c)
	}
	j, _ := c.St.Jobs(store.JobFilter{HostID: ceph1.ID, Kinds: []string{model.JobUpgrade}, Limit: 1})
	if len(j) == 0 || j[0].State != model.JobOK || !slices.Contains(j[0].Params.Packages, "pve-manager") {
		t.Errorf("second ring after 2 days: %+v", j)
	}
}

// Docker: the registry check marks containers with a newer image; Compose services update.
func TestDocker(t *testing.T) {
	fake.JobDelay = 0
	c := newCore(t, time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local))
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	web02 := hostByName(t, c, "web02")
	c.Assess(context.Background(), web02.ID)
	d, _ := c.Detail(web02.ID, nil)
	state := map[string]string{}
	for _, v := range d.Containers {
		state[v.Name] = v.Update
	}
	want := map[string]string{"vaultwarden": core.CtUpdate, "proxy-nginx-1": core.CtCurrent, "inventory": core.CtPrivate, "builder": core.CtLocal,
		// Nextcloud AIO renews its containers itself: shown, never a Compose target
		"nextcloud-aio-nextcloud": core.CtUpdate, "nextcloud-aio-database": core.CtCurrent, "nextcloud-aio-mastercontainer": core.CtCurrent}
	if !maps.Equal(state, want) {
		t.Fatalf("containers = %+v", d.Containers)
	}
	for _, v := range d.Containers {
		if (v.Name == "vaultwarden") != (v.Target != "") && v.Name != "proxy-nginx-1" {
			t.Errorf("target of %s = %q", v.Name, v.Target)
		}
	}
	if row, _ := c.Row(web02.ID); row.DockerUpdates != 1 {
		t.Errorf("row docker updates = %d", row.DockerUpdates)
	}
	if all := c.Containers(); len(all) != 7 || all[0].Host != "web02" {
		t.Errorf("all = %+v", all)
	}
	// only Compose services of this host
	if _, err := c.DockerParams(web02.ID, []string{"other/app"}); err == nil {
		t.Error("unknown service accepted")
	}
	p, err := c.DockerParams(web02.ID, []string{"vaultwarden/vaultwarden"})
	if err != nil {
		t.Fatal(err)
	}
	j, _ := c.Enqueue(web02.ID, model.JobDocker, p, "test")
	waitIdle(t, c)
	if j, _ = c.St.Job(j.ID); j.State != model.JobOK || j.Summary != "1 Container aktualisiert" {
		t.Errorf("job: %s %q", j.State, j.Summary)
	}
	c.Assess(context.Background(), web02.ID)
	if row, _ := c.Row(web02.ID); row.DockerUpdates != 0 {
		t.Errorf("after the update: %d", row.DockerUpdates)
	}
}

// Windows: the policy installs the security updates; the restart warns signed-in users
// (PC: 15 minutes in the window, 5 by hand; server: 1 minute).
func TestWindowsHosts(t *testing.T) {
	fake.JobDelay = 0
	now := time.Date(2026, 11, 23, 12, 40, 0, 0, time.Local) // window "Windows" 12:30–13:30
	c := newCore(t, now)
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	pc, srv := hostByName(t, c, "win-pc01"), hostByName(t, c, "win-srv01")
	st := c.State(pc.ID)
	if st.Inv.OS.ID != "windows" || st.Inv.OS.Variant != "workstation" || st.Inv.OS.Name != "Windows 11 Pro 24H2" || len(st.Inv.Upgradable) != 7 {
		t.Fatalf("pc = %+v (%d updates)", st.Inv.OS, len(st.Inv.Upgradable))
	}
	if u := st.Inv.Upgradable[0]; u.Severity != "Critical" || u.Advisory != "KB5048667" || !strings.Contains(u.Title, "Kumulatives") {
		t.Errorf("update = %+v", u)
	}
	c.Tick()
	waitIdle(t, c)
	jobs, _ := c.St.Jobs(store.JobFilter{HostID: pc.ID, Limit: 10})
	var up, rb *model.Job
	for i := range jobs {
		switch jobs[i].Kind {
		case model.JobUpgrade:
			up = &jobs[i]
		case model.JobReboot:
			rb = &jobs[i]
		}
	}
	if up == nil || up.State != model.JobOK {
		t.Fatalf("upgrade: %+v", jobs)
	}
	if rb == nil || rb.Params.Countdown != 900 {
		t.Errorf("policy reboot of the PC: %+v", rb)
	}
	left := []string{}
	for _, u := range c.State(pc.ID).Inv.Upgradable {
		left = append(left, u.Name)
	}
	if slices.Contains(left, "KB5048667") || !slices.Contains(left, "upd-1a2b3c4d") || !slices.Contains(left, "KB5044284") || !slices.Contains(left, "winget:Google.Chrome") {
		t.Errorf("left after the security run: %v", left)
	}
	j, _ := c.Enqueue(srv.ID, model.JobReboot, model.JobParams{}, "admin")
	if j.Params.Countdown != 60 {
		t.Errorf("server reboot countdown = %d", j.Params.Countdown)
	}
	waitIdle(t, c)
	if row, _ := c.Row(srv.ID); row.Rebooting == 0 {
		t.Error("server not shown as restarting")
	}
}

// Windows policy options: drivers only with the option (and "Alle Updates"), winget per setting,
// feature upgrades never.
func TestWindowsPolicyOptions(t *testing.T) {
	st := core.HostState{}
	st.Inv.OS.ID = "windows"
	st.Inv.Upgradable = []hostscript.Upgrade{{Name: "KB1", Origin: "Windows Update", Security: true}, {Name: "upd-1", Origin: "Treiber"},
		{Name: "KB2", Origin: "Feature-Upgrade"}, {Name: "winget:A.B", Origin: "winget"}, {Name: "KB3", Origin: "Windows Update"}}
	now := time.Now()
	g := model.Group{Mode: model.ModeAll}
	if _, n := core.PolicyParams(g, st, now); n != 3 { // KB1, winget, KB3
		t.Errorf("all: %d", n)
	}
	g.Drivers, g.Winget = true, "never"
	if p, n := core.PolicyParams(g, st, now); n != 3 || !p.Drivers || p.Winget != "never" { // KB1, driver, KB3
		t.Errorf("all + drivers - winget: %d %+v", n, p)
	}
	g = model.Group{Mode: model.ModeSecurity, Drivers: true, Winget: "always"}
	if p, n := core.PolicyParams(g, st, now); n != 2 || p.Drivers { // KB1, winget; drivers only with "all"
		t.Errorf("security + winget: %d %+v", n, p)
	}
}

// Maintenance calendar: windows per day, counts only for the next run, freezes struck through.
func TestCalendar(t *testing.T) {
	fake.JobDelay = 0
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.Local) // Friday noon, before the night windows
	c := newCore(t, now)
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	web01 := hostByName(t, c, "web01")
	if _, errs, err := c.SaveFreeze(model.Freeze{From: "2026-12-20", To: "2026-12-21", Scope: model.BlockGroup, Target: web01.GroupID, Reason: "Feiertage"}, "test"); err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	days := c.Calendar(7)
	if len(days) != 7 || days[0].Day != "2026-12-18" {
		t.Fatalf("days = %d, first %q", len(days), days[0].Day)
	}
	var first, frozen *core.CalendarEntry
	later := 0
	for i := range days {
		for j := range days[i].Entries {
			e := &days[i].Entries[j]
			if e.GroupID != web01.GroupID {
				continue
			}
			switch {
			case e.Frozen != "":
				if frozen == nil {
					frozen = e
				}
			case first == nil:
				first = e
			default:
				later++
				for _, h := range e.Hosts {
					if h.Updates != -1 {
						t.Errorf("later window shows counts: %+v", h)
					}
				}
			}
		}
	}
	if first == nil || frozen == nil || later == 0 {
		t.Fatalf("first %v frozen %v later %d", first, frozen, later)
	}
	if !strings.Contains(frozen.Frozen, "Feiertage") || time.Unix(frozen.Start, 0).Format("2006-01-02") < "2026-12-20" {
		t.Errorf("frozen = %+v", frozen)
	}
	found := false
	for _, h := range first.Hosts {
		if h.ID == web01.ID {
			found = h.Updates > 0
		}
	}
	if !found {
		t.Errorf("next window without web01 updates: %+v", first.Hosts)
	}
	if len(days[2].Frozen) == 0 { // 2026-12-20
		t.Errorf("day freeze missing: %+v", days[2])
	}
}

// Sites: list, bulk set, report per site only with the clients there.
func TestSites(t *testing.T) {
	fake.JobDelay = 0
	c := newCore(t, time.Date(2026, 11, 20, 12, 0, 0, 0, time.Local))
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	if ss := c.Sites(); !slices.Contains(ss, "Rechenzentrum Köln") || !slices.Contains(ss, "Serverraum") {
		t.Fatalf("sites = %v", ss)
	}
	legacy := hostByName(t, c, "legacy01")
	if err := c.SetSite([]string{legacy.ID}, "  Halle   3 "); err != nil {
		t.Fatal(err)
	}
	if h, _ := c.Host(legacy.ID); h.Site != "Halle 3" {
		t.Errorf("site = %q", h.Site)
	}
	if err := c.SetSite([]string{legacy.ID}, strings.Repeat("x", 81)); err == nil {
		t.Error("81 chars accepted")
	}
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local)
	r := c.ReportData("Bericht", from, from.AddDate(0, 1, 0), "Rechenzentrum Köln")
	if !strings.HasSuffix(r.Title, "Rechenzentrum Köln") || r.Hosts == 0 {
		t.Fatalf("report = %q hosts %d", r.Title, r.Hosts)
	}
	for _, s := range r.Servers {
		if !strings.HasPrefix(s.Name, "web") && !strings.HasPrefix(s.Name, "mail") {
			t.Errorf("client of another site in the report: %s", s.Name)
		}
	}
	if _, _, err := c.ReportPDF("2026-11", "Gibt es nicht"); err == nil {
		t.Error("unknown site accepted")
	}
	if _, name, err := c.ReportPDF("2026-11", "Rechenzentrum Köln"); err != nil || name != "pk95patch-bericht-rechenzentrum-koeln-2026-11.pdf" {
		t.Errorf("pdf %q %v", name, err)
	}
	if _, name, err := c.ReportPDF("2026-11", "Halle 3"); err != nil || name != "pk95patch-bericht-halle-3-2026-11.pdf" {
		t.Errorf("pdf %q %v", name, err)
	}
}

// Docker by policy: after the package run of the window the Compose services with a newer image
// get updated – once per window, not when excluded.
func TestDockerPolicy(t *testing.T) {
	for _, excl := range []bool{false, true} {
		fake.JobDelay = 0
		c := newCore(t, time.Date(2026, 11, 21, 3, 10, 0, 0, time.Local)) // Webserver window 03:00–05:00
		if err := fake.Setup(c); err != nil {
			t.Fatal(err)
		}
		waitIdle(t, c)
		web02 := hostByName(t, c, "web02")
		c.Assess(context.Background(), web02.ID)
		g, _ := c.Group(web02.GroupID)
		g.Docker = "update"
		if excl {
			g.Exclude = append(g.Exclude, "docker:vaultwarden/*")
		}
		if _, errs, err := c.SaveGroup(g); err != nil || len(errs) > 0 {
			t.Fatal(err, errs)
		}
		if d, _ := c.Detail(web02.ID, nil); excl != (len(d.Policy.Docker) == 0) {
			t.Errorf("preview docker = %v", d.Policy.Docker)
		}
		for i := 0; i < 4; i++ {
			c.Tick()
			waitIdle(t, c)
		}
		jobs, _ := c.St.Jobs(store.JobFilter{HostID: web02.ID, Kinds: []string{model.JobDocker}, Limit: 10})
		if excl {
			if len(jobs) != 0 {
				t.Errorf("excluded service updated: %+v", jobs)
			}
			continue
		}
		if len(jobs) != 1 || jobs[0].State != model.JobOK || !strings.HasPrefix(jobs[0].Trigger, "Richtlinie") || !slices.Equal(jobs[0].Params.Targets, []string{"vaultwarden/vaultwarden"}) {
			t.Errorf("docker jobs = %+v", jobs)
		}
	}
}

// Windows feature upgrade: offered to PCs (not servers), check first, then the upgrade.
func TestWindowsRelease(t *testing.T) {
	fake.JobDelay = 0
	c := newCore(t, time.Date(2026, 11, 23, 9, 0, 0, 0, time.Local))
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	pc, srv := hostByName(t, c, "win-pc01"), hostByName(t, c, "win-srv01")
	if d, _ := c.Detail(srv.ID, nil); d.Release != nil {
		t.Errorf("server offered %+v", d.Release)
	}
	d, _ := c.Detail(pc.ID, nil)
	if d.Release == nil || d.Release.From != "win11-24h2" || d.Release.To != "win11-25h2" || d.Release.ToName != "Windows 11 25H2" {
		t.Fatalf("offer = %+v", d.Release)
	}
	if _, err := c.ReleaseParams(pc.ID, nil, true); err == nil {
		t.Error("upgrade without check accepted")
	}
	p, err := c.ReleaseCheckParams(pc.ID)
	if err != nil {
		t.Fatal(err)
	}
	j, _ := c.Enqueue(pc.ID, model.JobReleaseCheck, p, "test")
	waitIdle(t, c)
	if j, _ = c.St.Job(j.ID); j.State != model.JobOK {
		t.Fatalf("check: %s %q", j.State, j.Summary)
	}
	d, _ = c.Detail(pc.ID, nil)
	if d.Release.Check == nil || d.Release.Check.Info.TPM != "2.0" || len(d.Release.Blockers) != 0 {
		t.Fatalf("after check: %+v", d.Release)
	}
	p, err = c.ReleaseParams(pc.ID, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	j, _ = c.Enqueue(pc.ID, model.JobRelease, p, "test")
	waitIdle(t, c)
	if j, _ = c.St.Job(j.ID); j.State != model.JobOK || !strings.HasPrefix(j.Summary, "Windows 11 25H2 installiert") {
		t.Errorf("release: %s %q", j.State, j.Summary)
	}
	if st := c.State(pc.ID); st.Inv.OS.Codename != "25H2" {
		t.Errorf("codename = %q", st.Inv.OS.Codename)
	}
}

// Docker in its own window: independent of the package mode, only in that window.
func TestDockerOwnWindow(t *testing.T) {
	fake.JobDelay = 0
	now := time.Date(2026, 11, 21, 3, 10, 0, 0, time.Local) // package window 03:00–05:00
	c := newCore(t, now)
	c.SetNow(func() time.Time { return now })
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	web02 := hostByName(t, c, "web02")
	c.Assess(context.Background(), web02.ID)
	g, _ := c.Group(web02.GroupID)
	g.Mode, g.Docker = model.ModeOff, "update"
	if _, errs, _ := c.SaveGroup(g); errs["docker_own"] == "" {
		t.Errorf("docker in the package window of a report-only policy accepted: %v", errs)
	}
	g.DockerOwn, g.DockerStart, g.DockerDuration, g.DockerDays = true, "06:00", 60, []int{0, 1, 2, 3, 4, 5, 6}
	g, errs, err := c.SaveGroup(g)
	if err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	if len(g.DockerDays) != 0 {
		t.Errorf("all days not normalised: %v", g.DockerDays)
	}
	count := func() []model.Job {
		jobs, _ := c.St.Jobs(store.JobFilter{HostID: web02.ID, Kinds: []string{model.JobDocker}, Limit: 10})
		return jobs
	}
	for i := 0; i < 3; i++ {
		c.Tick()
		waitIdle(t, c)
	}
	if n := len(count()); n != 0 {
		t.Fatalf("%d docker jobs outside the Docker window", n)
	}
	d, _ := c.Detail(web02.ID, nil)
	if want := time.Date(2026, 11, 21, 6, 0, 0, 0, time.Local).Unix(); d.Policy.DockerNext != want || len(d.Policy.Docker) == 0 {
		t.Errorf("preview next = %d (want %d), docker = %v", d.Policy.DockerNext, want, d.Policy.Docker)
	}
	cal := c.Calendar(1)
	found := false
	for _, e := range cal[0].Entries {
		if e.Kind == "docker" && e.GroupID == g.ID && len(e.Hosts) > 0 {
			found = true
		}
	}
	if !found {
		t.Errorf("no docker entry in the calendar: %+v", cal[0].Entries)
	}
	now = time.Date(2026, 11, 21, 6, 5, 0, 0, time.Local)
	for i := 0; i < 4; i++ {
		c.Tick()
		waitIdle(t, c)
	}
	jobs := count()
	if len(jobs) != 1 || jobs[0].State != model.JobOK || !strings.Contains(jobs[0].Trigger, "(Container)") {
		t.Fatalf("docker jobs = %+v", jobs)
	}
	upg, _ := c.St.Jobs(store.JobFilter{HostID: web02.ID, Kinds: []string{model.JobUpgrade}, Limit: 10})
	if len(upg) != 0 {
		t.Errorf("report-only policy installed packages: %+v", upg)
	}
	for i := 0; i < 3; i++ { // once per window
		c.Tick()
		waitIdle(t, c)
	}
	if n := len(count()); n != 1 {
		t.Errorf("%d docker jobs after more ticks", n)
	}
}

// Web applications: WordPress, Nextcloud and Nextcloud AIO with their update state; the app job
// updates them; policies take them along with the containers.
// TestAppsOwnWindow: web applications run in their own window, separate from the packages and
// the containers of the package window.
func TestAppsOwnWindow(t *testing.T) {
	fake.JobDelay = 0
	now := time.Date(2026, 11, 21, 3, 10, 0, 0, time.Local) // package window 03:00–05:00
	c := newCore(t, now)
	c.SetNow(func() time.Time { return now })
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	web02 := hostByName(t, c, "web02")
	c.Assess(context.Background(), web02.ID)
	g, _ := c.Group(web02.GroupID)
	g.Mode, g.Docker, g.Apps = model.ModeAll, "update", model.AppCore
	g.AppsOwn, g.AppsStart, g.AppsDuration, g.AppsDays = true, "06:00", 60, []int{6}
	g, errs, err := c.SaveGroup(g)
	if err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	if g.DockerOwn || g.DockerStart != "" || !g.AppsOwn || !slices.Equal(g.AppsDays, []int{6}) {
		t.Fatalf("saved lanes: %+v", g)
	}
	jobs := func(kind string) []model.Job {
		list, _ := c.St.Jobs(store.JobFilter{HostID: web02.ID, Kinds: []string{kind}, Limit: 10})
		return list
	}
	for i := 0; i < 5; i++ {
		c.Tick()
		waitIdle(t, c)
	}
	if len(jobs(model.JobDocker)) != 1 || len(jobs(model.JobApp)) != 0 {
		t.Fatalf("package window: docker %d, apps %d", len(jobs(model.JobDocker)), len(jobs(model.JobApp)))
	}
	d, _ := c.Detail(web02.ID, nil)
	if want := time.Date(2026, 11, 21, 6, 0, 0, 0, time.Local).Unix(); d.Policy.AppsNext != want || d.Policy.DockerNext != 0 || len(d.Policy.Apps) != 1 {
		t.Errorf("preview apps next = %d (want %d), docker next %d, apps %v", d.Policy.AppsNext, want, d.Policy.DockerNext, d.Policy.Apps)
	}
	kinds := map[string]bool{}
	for _, e := range c.Calendar(1)[0].Entries {
		if e.GroupID == g.ID {
			kinds[e.Kind] = true
		}
	}
	if !kinds["apps"] || kinds["docker"] {
		t.Errorf("calendar kinds = %v", kinds)
	}
	now = time.Date(2026, 11, 21, 6, 5, 0, 0, time.Local)
	for i := 0; i < 4; i++ {
		c.Tick()
		waitIdle(t, c)
	}
	apps := jobs(model.JobApp)
	if len(apps) != 1 || apps[0].State != model.JobOK || !strings.Contains(apps[0].Trigger, "(Anwendungen)") {
		t.Fatalf("app jobs = %+v", apps)
	}
	if len(jobs(model.JobDocker)) != 1 {
		t.Errorf("containers updated again in the application window")
	}
	// report-only policy: applications need their own window, containers are independent
	g.Mode, g.Docker, g.AppsOwn = model.ModeOff, "", false
	if _, errs, _ := c.SaveGroup(g); errs["apps_own"] == "" || errs["docker_own"] != "" {
		t.Errorf("errors = %v", errs)
	}
}

func TestApps(t *testing.T) {
	fake.JobDelay = 0
	c := newCore(t, time.Date(2026, 12, 6, 12, 0, 0, 0, time.Local))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/wordpress.json":
			_, _ = w.Write([]byte(`[{"cycle":"7.1","eol":false,"latest":"7.1.5","support":true},{"cycle":"7.0","eol":false,"latest":"7.0.9","support":"2026-08-19"},{"cycle":"5.8","eol":true,"latest":"5.8.10"}]`))
		case "/api/nextcloud.json":
			_, _ = w.Write([]byte(`[{"cycle":"35","eol":"2027-09-30","latest":"35.0.3"},{"cycle":"34","eol":"2027-06-30","latest":"34.0.6"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c.OSV.Base, c.EOL.Base = srv.URL, srv.URL
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, c)
	web01, web02, legacy := hostByName(t, c, "web01"), hostByName(t, c, "web02"), hostByName(t, c, "legacy01")
	for _, h := range []model.Host{web01, web02, legacy} {
		c.Assess(context.Background(), h.ID)
	}
	d, _ := c.Detail(web01.ID, nil)
	byTarget := map[string]core.AppView{}
	for _, a := range d.Apps {
		byTarget[a.Target] = a
	}
	www, shop, nc := byTarget["wordpress:/var/www/www.example.de"], byTarget["wordpress:/var/www/shop.example.de"], byTarget["nextcloud:/var/www/nextcloud"]
	if len(d.Apps) != 3 || !www.Update || www.New != "7.1.5" || www.Plugins != 3 || www.Label != "WordPress" || www.EOL == nil || www.EOL.State != vuln.EOLSecurity {
		t.Fatalf("apps = %+v", d.Apps)
	}
	if shop.Update || !nc.Update || nc.New != "34.0.6" || nc.EOL == nil || nc.EOL.EOL != "2027-06-30" {
		t.Errorf("shop = %+v, nextcloud = %+v", shop, nc)
	}
	sw := 0
	for _, s := range c.HostRisk(web01.ID).Software {
		if s.Category == vuln.AppCategory {
			sw++
		}
	}
	if sw != 3 {
		t.Errorf("software entries of the apps = %d", sw)
	}
	// root-owned WordPress: shown, not updatable
	ld, _ := c.Detail(legacy.ID, nil)
	if len(ld.Apps) != 1 || ld.Apps[0].Blocked == "" || ld.Apps[0].Update {
		t.Errorf("legacy = %+v", ld.Apps)
	}
	if _, err := c.AppParams(legacy.ID, []string{"wordpress:/var/www/html"}, model.AppCore, false); err == nil {
		t.Error("root-owned installation accepted")
	}
	// Nextcloud AIO: a newer image of its containers; its containers are no Docker updates
	wd, _ := c.Detail(web02.ID, nil)
	if len(wd.Apps) != 1 || wd.Apps[0].Target != "aio" || wd.Apps[0].Images != 1 || !wd.Apps[0].Update || !wd.Apps[0].Backup {
		t.Errorf("aio = %+v", wd.Apps)
	}
	if row, _ := c.Row(web02.ID); row.DockerUpdates != 1 || row.AppUpdates != 1 {
		t.Errorf("web02 row: docker %d apps %d", row.DockerUpdates, row.AppUpdates)
	}
	// policy: core only, Nextcloud excluded
	g, _ := c.Group(web01.GroupID)
	g.Apps, g.Exclude = model.AppCore, append(g.Exclude, "app:nextcloud")
	if _, errs, err := c.SaveGroup(g); err != nil || len(errs) > 0 {
		t.Fatalf("save: %v %v", err, errs)
	}
	if d, _ = c.Detail(web01.ID, nil); !slices.Equal(d.Policy.Apps, []string{"wordpress:/var/www/www.example.de"}) {
		t.Errorf("policy apps = %v", d.Policy.Apps)
	}
	if _, errs, _ := c.SaveGroup(model.Group{Name: "x", Mode: model.ModeAll, Start: "02:00", Duration: 60, Apps: "plugins"}); errs["apps"] == "" {
		t.Errorf("bad apps value accepted: %v", errs)
	}
	if _, errs, _ := c.SaveGroup(model.Group{Name: "y", Mode: model.ModeOff, Start: "02:00", Duration: 60, Apps: model.AppAll}); errs["apps_own"] == "" || errs["docker_own"] != "" {
		t.Errorf("apps without a window accepted: %v", errs)
	}
	// manual update
	if _, err := c.AppParams(web01.ID, []string{"wordpress:/var/www/other"}, model.AppAll, false); err == nil {
		t.Error("unknown installation accepted")
	}
	p, err := c.AppParams(web01.ID, []string{www.Target, nc.Target}, model.AppAll, false)
	if err != nil {
		t.Fatal(err)
	}
	j, _ := c.Enqueue(web01.ID, model.JobApp, p, "test")
	waitIdle(t, c)
	if j, _ = c.St.Job(j.ID); j.State != model.JobOK || j.Summary != "2 Anwendungen aktualisiert" || len(j.Changes) != 2 || j.Changes[0].To != "7.1.5" {
		t.Errorf("job: %s %q %+v", j.State, j.Summary, j.Changes)
	}
	c.Assess(context.Background(), web01.ID)
	if row, _ := c.Row(web01.ID); row.AppUpdates != 0 {
		t.Errorf("after the update: %d", row.AppUpdates)
	}
	// AIO with its backup
	p, _ = c.AppParams(web02.ID, []string{"aio"}, model.AppCore, true)
	if !p.Backup {
		t.Error("aio backup not asked for")
	}
	j, _ = c.Enqueue(web02.ID, model.JobApp, p, "test")
	waitIdle(t, c)
	c.Assess(context.Background(), web02.ID)
	// the job reports the renewed containers too: nothing left to update
	if wd, _ = c.Detail(web02.ID, nil); len(wd.Apps) != 1 || wd.Apps[0].Images != 0 || wd.Apps[0].Version != "34.0.6" || wd.Apps[0].Update {
		t.Errorf("aio after the update = %+v", wd.Apps)
	}
}
