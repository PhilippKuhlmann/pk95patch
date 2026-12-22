package core_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pk95patch/internal/core"
	"pk95patch/internal/model"
	"pk95patch/internal/store"
	"pk95patch/internal/vuln"
)

// lookup is an OSV and endoflife.date server whose answers a test can change.
type lookup struct {
	mu   sync.Mutex
	down bool
	hits map[string][]vuln.Hit // package → answer
	recs map[string]string     // id → record
	eol  map[string]string     // product → cycles
	gets int                   // records asked for
}

func (l *lookup) set(f func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f()
}

func (l *lookup) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	id, record := strings.CutPrefix(r.URL.Path, "/v1/vulns/")
	switch {
	case l.down:
		http.Error(w, "", http.StatusServiceUnavailable)
	case r.URL.Path == "/v1/querybatch":
		var req struct {
			Queries []struct{ Package struct{ Name string } }
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		out := []map[string]any{}
		for _, q := range req.Queries {
			out = append(out, map[string]any{"vulns": l.hits[q.Package.Name]})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": out})
	case record:
		l.gets++
		if l.recs[id] == "" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, l.recs[id])
	default:
		p := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/"), ".json")
		if l.eol[p] == "" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, l.eol[p])
	}
}

// osvRecord is a critical vulnerability of a package.
func osvRecord(id, eco, pkg, fixed, modified string) string {
	ev := `{"introduced":"0"}`
	if fixed != "" {
		ev += `,{"fixed":"` + fixed + `"}`
	}
	return fmt.Sprintf(`{"id":%q,"modified":%q,"severity":[{"type":"CVSS_V3","score":"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"}],
		"affected":[{"package":{"name":%q,"ecosystem":%q},"ranges":[{"type":"ECOSYSTEM","events":[%s]}]}]}`, id, modified, pkg, eco, ev)
}

// riskCore is a core with a lookup server and one agent client that reported scan. age makes
// everything in the lookup cache older.
func riskCore(t *testing.T, scan string) (c *core.Core, l *lookup, host string, age func(time.Duration)) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c, err = core.New(st, core.Options{Version: "test", DataDir: dir, Demo: true})
	if err != nil {
		t.Fatal(err)
	}
	l = &lookup{hits: map[string][]vuln.Hit{}, recs: map[string]string{}, eol: map[string]string{}}
	srv := httptest.NewServer(l)
	t.Cleanup(srv.Close)
	c.OSV.Base, c.EOL.Base = srv.URL, srv.URL
	host = agentClient(t, c, "web", scan)
	db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "test.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return c, l, host, func(d time.Duration) {
		if _, err := db.Exec("UPDATE cache SET fetched = fetched - ?", int64(d.Seconds())); err != nil {
			t.Fatal(err)
		}
	}
}

func agentClient(t *testing.T, c *core.Core, name, scan string) string {
	t.Helper()
	reg, err := c.RegisterAgent(model.AgentRegister{Key: c.Settings().EnrollKey, AgentID: "id-" + name, Hostname: name})
	if err != nil {
		t.Fatal(err)
	}
	report(t, c, reg.HostID, scan)
	return reg.HostID
}

// report answers the waiting scan of a client.
func report(t *testing.T, c *core.Core, host, scan string) {
	t.Helper()
	j, err := c.AgentPoll(context.Background(), host, time.Second)
	if err != nil || j.ID == 0 {
		t.Fatalf("no scan: %v", err)
	}
	if err := c.AgentResult(host, model.AgentResult{ID: j.ID, Output: scan}); err != nil {
		t.Fatal(err)
	}
}

// titles lists the events whose title contains part, oldest first.
func titles(t *testing.T, c *core.Core, part string) []string {
	t.Helper()
	evs, err := c.St.Events(context.Background(), "", 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, e := range evs {
		if strings.Contains(e.Title, part) {
			out = append([]string{e.Title}, out...)
		}
	}
	return out
}

func softwareOf(c *core.Core, host, id string) core.SoftwareRisk {
	for _, s := range c.HostRisk(host).Software {
		if s.ID == id {
			return s
		}
	}
	return core.SoftwareRisk{}
}

// A fix published after the record was loaded shows with the next answer of OSV, not when the
// cached record is a week old.
func TestRiskRecordChanged(t *testing.T) {
	c, l, host, age := riskCore(t, agentScan)
	const id = "DEBIAN-CVE-2026-0001"
	l.hits["openssl"] = []vuln.Hit{{ID: id, Modified: "2026-12-01T00:00:00Z"}}
	l.recs[id] = osvRecord(id, "Debian:12", "openssl", "", "2026-12-01T00:00:00Z")
	c.Assess(context.Background(), host)
	if row, _ := c.Row(host); row.Vulns.Critical != 0 || row.Vulns.OpenCritical != 1 {
		t.Fatalf("before the fix: %+v", row.Vulns)
	}
	l.set(func() {
		l.hits["openssl"][0].Modified = "2026-12-02T10:00:00.123Z"
		l.recs[id] = osvRecord(id, "Debian:12", "openssl", "3.0.15-1~deb12u1", "2026-12-02T10:00:00.123Z")
	})
	age(13 * time.Hour)
	c.Assess(context.Background(), host)
	if row, _ := c.Row(host); row.Vulns.Critical != 1 {
		t.Errorf("after the fix: %+v", row.Vulns)
	}
	if got := titles(t, c, "Sicherheitslücke"); len(got) != 1 {
		t.Errorf("alerts = %v", got)
	}
	// unchanged: the record is not loaded again
	n := l.gets
	age(13 * time.Hour)
	c.Assess(context.Background(), host)
	if l.gets != n {
		t.Errorf("unchanged record loaded %d times", l.gets-n)
	}
}

// "Jetzt abgleichen" asks again although the cached answer is new.
func TestRiskRefreshAsksAgain(t *testing.T) {
	c, l, host, age := riskCore(t, agentScan)
	c.Assess(context.Background(), host)
	const id = "DEBIAN-CVE-2026-0001"
	l.set(func() {
		l.hits["openssl"] = []vuln.Hit{{ID: id}}
		l.recs[id] = osvRecord(id, "Debian:12", "openssl", "3.0.15-1~deb12u1", "")
	})
	age(time.Minute)
	c.Assess(context.Background(), host)
	if row, _ := c.Row(host); row.Vulns.Critical != 0 {
		t.Fatalf("the cache was not used: %+v", row.Vulns)
	}
	c.RefreshRisk()
	c.Assess(context.Background(), host)
	if row, _ := c.Row(host); row.Vulns.Critical != 1 {
		t.Errorf("after the button: %+v", row.Vulns)
	}
}

// A lookup that fails is not "no vulnerabilities", and what shows up afterwards is not new.
func TestRiskFailedLookup(t *testing.T) {
	c, l, host, age := riskCore(t, agentScan)
	const id = "DEBIAN-CVE-2026-0001"
	l.hits["openssl"] = []vuln.Hit{{ID: id}}
	l.recs[id] = osvRecord(id, "Debian:12", "openssl", "3.0.15-1~deb12u1", "")
	l.eol["debian"] = `[{"cycle":"12","eol":"2020-01-01"}]`
	l.eol["openssl"] = `[{"cycle":"3.0","eol":"2020-01-01"}]`
	l.down = true
	c.Assess(context.Background(), host)
	row, _ := c.Row(host)
	if row.Assessed || !row.Incomplete || softwareOf(c, host, "openssl").Checked || c.Overview().Totals.Unassessed != 1 {
		t.Errorf("without an answer: assessed %v incomplete %v totals %+v", row.Assessed, row.Incomplete, c.Overview().Totals)
	}
	if r := c.ReportData("", time.Now().Add(-time.Hour), time.Now()); r.Unassessed != 1 || !r.Servers[0].Unassessed {
		t.Errorf("report: %d not assessed", r.Unassessed)
	}
	l.set(func() { l.down = false })
	c.RefreshRisk() // ends the pause after the failure
	c.Assess(context.Background(), host)
	if row, _ = c.Row(host); !row.Assessed || row.Incomplete || row.Vulns.Critical != 1 {
		t.Errorf("after the recovery: assessed %v %+v", row.Assessed, row.Vulns)
	}
	if got := append(titles(t, c, "Sicherheitslücke"), titles(t, c, "Support")...); len(got) != 0 {
		t.Errorf("first complete assessment alerts: %v", got)
	}

	// OSV is away for so long that the cache is empty: the findings of this version stay
	age(1000 * time.Hour)
	if err := c.St.PruneCache(30 * 24 * time.Hour); err != nil {
		t.Fatal(err)
	}
	l.set(func() { l.down = true })
	c.Assess(context.Background(), host)
	if row, _ = c.Row(host); row.Vulns.Critical != 1 || !row.Incomplete || !row.Assessed {
		t.Errorf("kept findings: assessed %v incomplete %v %+v", row.Assessed, row.Incomplete, row.Vulns)
	}
	// another version: nothing is known about it, and later only the really new one is reported
	if _, err := c.Enqueue(host, model.JobScan, model.JobParams{}, "test"); err != nil {
		t.Fatal(err)
	}
	report(t, c, host, strings.ReplaceAll(agentScan, "3.0.11-1~deb12u2", "3.0.13-1~deb12u1"))
	c.Assess(context.Background(), host)
	if row, _ = c.Row(host); row.Vulns.Critical != 0 || row.Assessed {
		t.Errorf("new version: assessed %v %+v", row.Assessed, row.Vulns)
	}
	const id2 = "DEBIAN-CVE-2026-0002"
	l.set(func() {
		l.down = false
		l.hits["openssl"] = append(l.hits["openssl"], vuln.Hit{ID: id2})
		l.recs[id2] = osvRecord(id2, "Debian:12", "openssl", "3.0.15-1~deb12u1", "")
	})
	c.RefreshRisk()
	c.Assess(context.Background(), host)
	if got := titles(t, c, "Sicherheitslücke"); len(got) != 1 || got[0] != "Neue kritische Sicherheitslücke" {
		t.Errorf("alerts = %v", got)
	}
	if got := titles(t, c, "Support"); len(got) != 0 {
		t.Errorf("support alerts = %v", got)
	}
}

// Without the support date of the distribution its packages are not judged by upstream's.
func TestRiskDistroDateMissing(t *testing.T) {
	c, l, host, _ := riskCore(t, agentScan)
	l.eol["openssl"] = `[{"cycle":"3.0","eol":"2020-01-01"}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/debian.json" {
			http.Error(w, "", http.StatusInternalServerError)
			return
		}
		l.ServeHTTP(w, r)
	}))
	defer srv.Close()
	c.EOL.Base = srv.URL
	c.Assess(context.Background(), host)
	if s := softwareOf(c, host, "openssl"); s.ID == "" || s.EOL != nil {
		t.Errorf("openssl = %+v", s.EOL)
	}
}

// A record OSV lists but does not have is shown, not a gap that never closes.
func TestRiskMissingRecord(t *testing.T) {
	c, l, host, _ := riskCore(t, agentScan)
	l.hits["openssl"] = []vuln.Hit{{ID: "DEBIAN-CVE-2026-0009"}}
	c.Assess(context.Background(), host)
	if row, _ := c.Row(host); row.Incomplete || row.Vulns.Open != 1 {
		t.Errorf("incomplete %v %+v", row.Incomplete, row.Vulns)
	}
}

const rockyScan = `
@@os
ID=rocky
VERSION_ID="9.9"
PRETTY_NAME="Rocky Linux 9.9 (Blue Onyx)"
@@kernel
5.14.0
x86_64
@@pkgmgr
dnf
@@refresh
0
@@installed
redis	6.2.24-2.el9_9	redis-6.2.24-2.el9_9.src.rpm		x86_64
@@held
@@upgradable
@@reboot
no
@@end
`

// The advisory of another module stream does not apply to the installed one.
func TestRiskModuleStream(t *testing.T) {
	c, l, host, _ := riskCore(t, rockyScan)
	for id, title := range map[string]string{"RLSA-2026:1": "Important: redis:7 security update", "RLSA-2026:2": "Important: redis security update"} {
		fixed := "0:7.2.16-1.module+el9.8.0+40315+e15874a8"
		if id == "RLSA-2026:2" {
			fixed = "0:6.2.25-1.el9_9"
		}
		l.hits["redis"] = append(l.hits["redis"], vuln.Hit{ID: id})
		l.recs[id] = strings.Replace(osvRecord(id, "Rocky Linux:9", "redis", fixed, ""), "{", `{"summary":"`+title+`",`, 1)
	}
	c.Assess(context.Background(), host)
	if v := softwareOf(c, host, "redis").Vulns; len(v) != 1 || v[0].ID != "RLSA-2026:2" {
		t.Errorf("findings = %+v", v)
	}
}

// Software OSV cannot judge is not shown as clean.
func TestSoftwareAssessed(t *testing.T) {
	check := func(scan string, want map[string]bool) {
		t.Helper()
		c, _, host, _ := riskCore(t, scan)
		c.Assess(context.Background(), host)
		got := map[string]bool{}
		for _, e := range c.SoftwareList() {
			got[e.ID] = e.Assessed
		}
		for id, w := range want {
			if g, ok := got[id]; !ok || g != w {
				t.Errorf("%s assessed = %v (%v), want %v", id, g, ok, w)
			}
		}
	}
	add := func(s string) string { return strings.Replace(agentScan, "@@held", s+"\n@@held", 1) }
	check(agentScan, map[string]bool{"openssl": true})
	check(add("docker-ce\t5:24.0.7-1~debian.12~bookworm\t\t\tamd64\nphp8.2-fpm\t8.2.20-1~deb11u1\tphp8.2\t8.2.20-1~deb11u1\tamd64"),
		map[string]bool{"openssl": true, "docker": false, "php": false})
	check(strings.Replace(rockyScan, "ID=rocky", "ID=rhel", 1), map[string]bool{"redis": false})
}

// Open security updates decide the state; the failed check shows all the same.
func TestFailedScanWithSecurityUpdates(t *testing.T) {
	c, _, host, _ := riskCore(t, agentScan)
	c.UpdateStateForTest(host, func(s *core.HostState) { s.LastError, s.LastErrorAt = "dpkg ist gesperrt", s.Scanned+60 })
	row, _ := c.Row(host)
	if row.State != core.StateSecurity || row.LastError != "dpkg ist gesperrt" {
		t.Errorf("row: %s %q", row.State, row.LastError)
	}
	if n := c.Overview().Totals.Errors; n != 1 {
		t.Errorf("errors = %d", n)
	}
	r := c.ReportData("", time.Now().Add(-time.Hour), time.Now())
	if r.Servers[0].State != "Fehler" || !strings.Contains(r.Attention[0].Text, "dpkg ist gesperrt") {
		t.Errorf("report: %+v %+v", r.Servers[0], r.Attention)
	}
	if d := c.Digest(1); d.Details.Rows[0].Status != "error" || !strings.Contains(d.Details.Rows[0].Info, "dpkg ist gesperrt") {
		t.Errorf("digest: %+v", d.Details.Rows)
	}
}
