package core_test

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pk95patch/internal/core"
	"pk95patch/internal/model"
	"pk95patch/internal/notify"
	"pk95patch/internal/store"
)

// inbox is a webhook that can be out of order.
type inbox struct {
	mu   sync.Mutex
	down bool
	got  []string // titles
	body []string
}

func (b *inbox) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	raw, _ := io.ReadAll(r.Body)
	if b.down {
		http.Error(w, "", http.StatusServiceUnavailable)
		return
	}
	var m struct{ Title, Body string }
	_ = json.Unmarshal(raw, &m)
	b.got, b.body = append(b.got, m.Title), append(b.body, m.Body)
}

func (b *inbox) set(down bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.down = down
}

// alertCore opens a core on the database in dir; clock is its time.
func alertCore(t *testing.T, dir string, clock *time.Time) *core.Core {
	t.Helper()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c, err := core.New(st, core.Options{Version: "test", DataDir: dir, Demo: true})
	if err != nil {
		t.Fatal(err)
	}
	c.SetNow(func() time.Time { return *clock })
	return c
}

func hookTo(t *testing.T, c *core.Core, url string, f func(*core.NotifySettings)) {
	t.Helper()
	n := core.NotifySettings{Settings: notify.Settings{HookEnabled: true, HookKind: "json", HookURL: url, SMTPPort: 587}}
	f(&n)
	if errs, err := c.SaveNotify(n); err != nil || len(errs) > 0 {
		t.Fatalf("save: %v %v", errs, err)
	}
}

// A notification that cannot be delivered waits for the channel, only there, and not forever.
func TestAlertRetry(t *testing.T) {
	hook := &inbox{down: true}
	srv := httptest.NewServer(hook)
	defer srv.Close()
	mail, err := net.Listen("tcp", "127.0.0.1:0") // a mail server that hangs up at once
	if err != nil {
		t.Fatal(err)
	}
	defer mail.Close()
	go func() {
		for {
			conn, err := mail.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.Local)
	c := alertCore(t, t.TempDir(), &now)
	hookTo(t, c, srv.URL, func(n *core.NotifySettings) {
		n.MailEnabled, n.SMTPHost, n.SMTPPort, n.SMTPSec = true, "127.0.0.1", mail.Addr().(*net.TCPAddr).Port, "none"
		n.MailFrom, n.MailTo = "a@example.org", "b@example.org"
	})
	c.Alert("upgrade_failed", "critical", "db01", "Update-Installation fehlgeschlagen", "")
	c.AlertTickForTest()
	hook.set(false)
	c.AlertTickForTest()
	if len(hook.got) != 0 {
		t.Fatalf("no pause after the failure: %v", hook.got)
	}
	now = now.Add(time.Minute)
	c.AlertTickForTest()
	now = now.Add(time.Hour)
	c.AlertTickForTest() // the mail channel is still broken: the webhook must not get it twice
	if len(hook.got) != 1 || hook.got[0] != "Update-Installation fehlgeschlagen" {
		t.Errorf("delivered = %v", hook.got)
	}
	if got := titles(t, c, "Benachrichtigung fehlgeschlagen"); len(got) != 2 { // one per channel
		t.Errorf("events = %v", got)
	}
	now = now.Add(24 * time.Hour)
	c.AlertTickForTest()
	if got := titles(t, c, "nicht zugestellt"); len(got) != 1 || got[0] != "1 Benachrichtigung nicht zugestellt" {
		t.Errorf("given up = %v", got)
	}
}

// After a longer downtime of the server its agents are not "offline"; one that stays away is.
func TestOfflineAfterServerStart(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	before := alertCore(t, dir, &now)
	set := before.Settings()
	set.OfflineAfter = 10
	if errs, err := before.SaveSettings(set); err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	agentClient(t, before, "web", agentScan)
	now = now.Add(20 * time.Minute)
	c := alertCore(t, dir, &now) // the server was off for 20 minutes
	c.Tick()
	now = now.Add(9 * time.Minute)
	c.Tick()
	if got := titles(t, c, "Agent ohne Kontakt"); len(got) != 0 {
		t.Fatalf("right after the start: %v", got)
	}
	now = now.Add(2 * time.Minute)
	c.Tick()
	if got := titles(t, c, "Agent ohne Kontakt"); len(got) != 1 {
		t.Errorf("agent that stays away: %v", got)
	}
	// reported already: the next start neither repeats it nor calls the agent back
	c = alertCore(t, dir, &now)
	c.Tick()
	if got := append(titles(t, c, "Agent ohne Kontakt"), titles(t, c, "wieder erreichbar")...); len(got) != 1 {
		t.Errorf("after another start: %v", got)
	}
}

// A client may be off for the time set: it is offline, but no problem and no message.
func TestOfflineAfter(t *testing.T) {
	now := time.Now()
	c := alertCore(t, t.TempDir(), &now)
	id := agentClient(t, c, "pc", agentScan)
	c.Tick()
	look := func(after time.Duration, away bool, errors, alerts, back int) {
		t.Helper()
		now = now.Add(after)
		c.Tick()
		r, _ := c.Row(id)
		if r.State != core.StateOffline || r.Away != away || c.Overview().Totals.Errors != errors {
			t.Errorf("state %s away %v errors %d", r.State, r.Away, c.Overview().Totals.Errors)
		}
		if a, b := len(titles(t, c, "Agent ohne Kontakt")), len(titles(t, c, "wieder erreichbar")); a != alerts || b != back {
			t.Errorf("messages: %d offline, %d back", a, b)
		}
	}
	look(30*time.Minute, true, 0, 0, 0)
	look(31*time.Minute, false, 1, 1, 0)
	// raising the time does not make a silent client reachable
	set := c.Settings()
	set.OfflineAfter = 120
	if errs, err := c.SaveSettings(set); err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	look(time.Minute, true, 0, 1, 0)
	c.AgentSeen(id, "1")
	c.Tick()
	if r, _ := c.Row(id); r.State == core.StateOffline || r.Away || len(titles(t, c, "wieder erreichbar")) != 1 {
		t.Errorf("back: %s %v", r.State, r.Away)
	}
}

// The daily report is made up for later that day, once, and covers every job exactly once.
func TestDigestSchedule(t *testing.T) {
	hook := &inbox{}
	srv := httptest.NewServer(hook)
	defer srv.Close()
	dir := t.TempDir()
	now := time.Date(2026, 12, 1, 15, 0, 0, 0, time.Local)
	c := alertCore(t, dir, &now)
	daily := func(n *core.NotifySettings) { n.Digest, n.DigestHour = "daily", 7 }
	hookTo(t, c, srv.URL, daily)
	c.AlertTickForTest()
	if len(hook.got) != 0 {
		t.Fatalf("switched on after the hour, sent at once: %v", hook.got)
	}
	job := func(created, ended time.Time) {
		t.Helper()
		if _, err := c.St.ImportJob(model.Job{HostID: "x", HostName: "db01", Kind: model.JobRelease, State: model.JobFailed, Created: created.Unix(),
			Started: created.Unix(), Ended: ended.Unix()}); err != nil {
			t.Fatal(err)
		}
	}
	now = time.Date(2026, 12, 2, 7, 0, 10, 0, time.Local)
	c.AlertTickForTest()
	c.AlertTickForTest()
	if len(hook.got) != 1 || !strings.Contains(hook.body[0], " 0 fehlgeschlagen") {
		t.Fatalf("2 December: %v", hook.body)
	}
	job(now.Add(-10*time.Minute), now.Add(10*time.Minute)) // was running while the report was made
	hook.set(true)
	now = time.Date(2026, 12, 3, 7, 0, 0, 0, time.Local)
	c.AlertTickForTest()
	hook.set(false)
	now = time.Date(2026, 12, 3, 9, 30, 0, 0, time.Local)
	c = alertCore(t, dir, &now) // restarted meanwhile
	c.AlertTickForTest()
	c.AlertTickForTest()
	c = alertCore(t, dir, &now)
	c.AlertTickForTest()
	if len(hook.got) != 2 || !strings.Contains(hook.body[1], " 1 fehlgeschlagen") {
		t.Errorf("3 December: %v", hook.body)
	}
	now = time.Date(2026, 12, 4, 7, 0, 0, 0, time.Local)
	c.AlertTickForTest()
	if len(hook.got) != 3 || !strings.Contains(hook.body[2], " 0 fehlgeschlagen") {
		t.Errorf("4 December: %v", hook.body)
	}
}

// The monthly report: later in the month when the server was off on the 1st, never twice.
func TestReportSchedule(t *testing.T) {
	hook := &inbox{}
	srv := httptest.NewServer(hook)
	defer srv.Close()
	dir := t.TempDir()
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.Local)
	c := alertCore(t, dir, &now)
	hookTo(t, c, srv.URL, func(n *core.NotifySettings) { n.Report, n.DigestHour = true, 7 })
	c.AlertTickForTest()
	if len(hook.got) != 0 {
		t.Fatalf("October when switched on: %v", hook.got)
	}
	hook.set(true)
	now = time.Date(2026, 12, 3, 5, 0, 0, 0, time.Local)
	c = alertCore(t, dir, &now)
	c.AlertTickForTest()
	hook.set(false)
	for range 3 {
		now = now.Add(time.Hour)
		c = alertCore(t, dir, &now)
		c.AlertTickForTest()
		c.AlertTickForTest()
	}
	if len(hook.got) != 1 || hook.got[0] != "Patch-Bericht November 2026" {
		t.Errorf("sent = %v", hook.got)
	}
}

// Every job is in the report of the month it ended in, whatever its kind.
func TestReportCountsByEnd(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	c := alertCore(t, t.TempDir(), &now)
	border := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	for i, k := range []string{model.JobUpgrade, model.JobRelease, model.JobDocker, model.JobApp} {
		at := border.Add(time.Duration(i) * time.Minute)
		if _, err := c.St.ImportJob(model.Job{HostID: "x", HostName: "db01", Kind: k, State: model.JobFailed,
			Created: at.Add(-time.Hour).Unix(), Started: at.Add(-time.Hour).Unix(), Ended: at.Unix()}); err != nil {
			t.Fatal(err)
		}
	}
	nov := c.ReportData("", border.AddDate(0, -1, 0), border)
	dec := c.ReportData("", border, now)
	if nov.Failed != 0 || dec.Failed != 4 || len(dec.Jobs) != 4 {
		t.Errorf("november %d, december %d %+v", nov.Failed, dec.Failed, dec.Jobs)
	}
	for _, j := range dec.Jobs {
		if j.Kind == "" {
			t.Errorf("job without a name: %+v", j)
		}
	}
}
