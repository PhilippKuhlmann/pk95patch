package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"pk95patch/internal/agentdist"
	"pk95patch/internal/core"
	"pk95patch/internal/model"
	"pk95patch/internal/store"
	"pk95patch/web"
)

func init() { hashIter = 1000 } // fast password hashing in tests

func newServer(t *testing.T) (*Server, *core.Core) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c, err := core.New(st, core.Options{Version: "test", DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	web := fstest.MapFS{"index.html": {Data: []byte("<!doctype html>index")}, "app.js": {Data: []byte("//js")}}
	return New(c, agentdist.NewCatalog(t.TempDir(), "test"), web, Options{}), c
}

// page is the header the web UI sends with every request (CSRF guard).
var page = map[string]string{"X-PK95": "1"}

func do(t *testing.T, s *Server, method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	return w
}

// Every route that is not public must refuse requests without a session or token.
func TestRoutesNeedAuth(t *testing.T) {
	s, _ := newServer(t)
	for _, r := range s.routeList {
		if r.access == "public" {
			continue
		}
		method, path, _ := strings.Cut(r.pattern, " ")
		path = strings.NewReplacer("{id}", "x", "{os}", "linux", "{arch}", "amd64").Replace(path)
		w := do(t, s, method, path, "{}", map[string]string{"X-PK95": "1"})
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s (%s) = %d without auth", method, path, r.access, w.Code)
		}
	}
}

func TestSetupLoginCSRF(t *testing.T) {
	s, c := newServer(t)
	_ = os.WriteFile(SetupCodePath(c.Opt.DataDir), []byte("ABCD-EFGH\n"), 0o600)
	// the public routes that change something need the header too
	for _, p := range []string{"/api/setup", "/api/login", "/api/login/passkey/begin", "/api/login/passkey", "/api/logout"} {
		if w := do(t, s, "POST", p, `{}`, nil); w.Code != http.StatusForbidden || w.Header().Get("Set-Cookie") != "" {
			t.Errorf("%s without the header: %d", p, w.Code)
		}
	}
	w := do(t, s, "POST", "/api/setup", `{"code":"wrong","username":"admin","password":"0123456789ab"}`, page)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("wrong code: %d %s", w.Code, w.Body)
	}
	w = do(t, s, "POST", "/api/setup", `{"code":"abcd-efgh","username":"admin","password":"0123456789ab"}`, page)
	if w.Code != http.StatusOK {
		t.Fatalf("setup: %d %s", w.Code, w.Body)
	}
	cookie := w.Result().Cookies()[0]
	auth := map[string]string{"Cookie": cookie.Name + "=" + cookie.Value}
	if w := do(t, s, "GET", "/api/hosts", "", auth); w.Code != http.StatusOK {
		t.Errorf("hosts: %d", w.Code)
	}
	// mutating without the X-PK95 header (CSRF guard)
	if w := do(t, s, "POST", "/api/groups", `{"name":"x"}`, auth); w.Code != http.StatusForbidden {
		t.Errorf("csrf: %d", w.Code)
	}
	auth["X-PK95"] = "1"
	w = do(t, s, "POST", "/api/groups", `{"name":"Nachts","mode":"security","start":"03:00","duration":60,"reboot":"never"}`, auth)
	if w.Code != http.StatusOK {
		t.Errorf("group: %d %s", w.Code, w.Body)
	}
	// a second setup is refused
	if w := do(t, s, "POST", "/api/setup", `{"code":"abcd-efgh","username":"x","password":"0123456789ab"}`, page); w.Code != http.StatusConflict {
		t.Errorf("second setup: %d", w.Code)
	}
	if w := do(t, s, "POST", "/api/login", `{"username":"admin","password":"wrong-password"}`, page); w.Code != http.StatusUnauthorized {
		t.Errorf("wrong password: %d", w.Code)
	}
}

func TestAgentEndpoints(t *testing.T) {
	s, c := newServer(t)
	w := do(t, s, "POST", "/agent/v1/register", `{"key":"nope","agent_id":"m"}`, nil)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("bad key: %d", w.Code)
	}
	w = do(t, s, "POST", "/agent/v1/register", `{"key":"`+c.Settings().EnrollKey+`","agent_id":"m","hostname":"h1"}`, nil)
	var reg model.AgentRegistered
	if err := json.Unmarshal(w.Body.Bytes(), &reg); err != nil || reg.Token == "" {
		t.Fatalf("register: %d %s", w.Code, w.Body)
	}
	bearer := map[string]string{"Authorization": "Bearer " + reg.Token}
	w = do(t, s, "POST", "/agent/v1/poll", `{"version":"1"}`, bearer)
	var job model.AgentJob
	_ = json.Unmarshal(w.Body.Bytes(), &job)
	if w.Code != http.StatusOK || job.Kind != model.JobScan {
		t.Fatalf("poll: %d %s", w.Code, w.Body)
	}
	if w := do(t, s, "POST", "/agent/v1/poll", `{}`, map[string]string{"Authorization": "Bearer pk95a_wrong"}); w.Code != http.StatusUnauthorized {
		t.Errorf("wrong token: %d", w.Code)
	}
	// the log of the running job is visible before it ends
	if w := do(t, s, "POST", "/agent/v1/progress", `{"id":`+itoa(job.ID)+`,"log":"Hole:1 http://deb.debian.org"}`, bearer); w.Code != http.StatusOK {
		t.Errorf("progress: %d %s", w.Code, w.Body)
	}
	if j, _ := c.St.Job(job.ID); j.Output != "Hole:1 http://deb.debian.org" {
		t.Errorf("running output = %q", j.Output)
	}
	// agents ask this way whether they reach the server (agent.Reach): 404 means yes
	if w := do(t, s, "POST", "/agent/v1/progress", `{"id":0}`, bearer); w.Code != http.StatusNotFound {
		t.Errorf("progress of job 0: %d", w.Code)
	}
	if w := do(t, s, "POST", "/agent/v1/progress", `{"id":999999,"log":"x"}`, bearer); w.Code != http.StatusNotFound {
		t.Errorf("progress of an unknown job: %d", w.Code)
	}
	w = do(t, s, "POST", "/agent/v1/result", `{"id":`+itoa(job.ID)+`,"exit":0,"output":"\n@@pkgmgr\napt\n@@installed\n@@upgradable\n@@end\n"}`, bearer)
	if w.Code != http.StatusOK {
		t.Errorf("result: %d %s", w.Code, w.Body)
	}
	if row, _ := c.Row(reg.HostID); row.State != core.StateOK {
		t.Errorf("state = %s", row.State)
	}
	// no installer for a plain HTTP address
	if w := do(t, s, "GET", "/agent/install.sh", "", nil); w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "download") {
		t.Errorf("install.sh over http: %d %s", w.Code, w.Body)
	}
	set := c.Settings()
	set.PublicURL = "https://patch.example.de"
	if errs, err := c.SaveSettings(set); len(errs) > 0 || err != nil {
		t.Fatal(errs, err)
	}
	if w := do(t, s, "GET", "/agent/install.sh", "", nil); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "pk95patch-agent") {
		t.Errorf("install.sh: %d", w.Code)
	}
}

// Parallel wrong passwords must not get past the limit; a right one does not count.
func TestLoginBurst(t *testing.T) {
	s, c := newServer(t)
	hash, _ := hashPassword("0123456789ab")
	_, _ = c.St.CreateUser("admin", hash)
	for range 2 * maxFails {
		if w := do(t, s, "POST", "/api/login", `{"username":"admin","password":"0123456789ab"}`, page); w.Code != http.StatusOK {
			t.Fatalf("login: %d", w.Code)
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	codes := map[int]int{}
	for range 100 {
		wg.Go(func() {
			w := do(t, s, "POST", "/api/login", `{"username":"Admin","password":"wrong"}`, page)
			mu.Lock()
			codes[w.Code]++
			mu.Unlock()
		})
	}
	wg.Wait()
	if codes[http.StatusUnauthorized] != maxFails || codes[http.StatusTooManyRequests] != 100-maxFails {
		t.Errorf("answers = %v", codes)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

// The dashboard shows the events of the last 24 hours only.
func TestOverviewEvents(t *testing.T) {
	s, c := newServer(t)
	now := time.Now().Unix()
	for title, ts := range map[string]int64{"old": now - 25*3600, "recent": now - 23*3600} {
		if _, err := c.St.AddEvent(store.Event{TS: ts, Severity: "info", Source: "x", Title: title}); err != nil {
			t.Fatal(err)
		}
	}
	w := httptest.NewRecorder()
	s.overview(w, httptest.NewRequest("GET", "/api/overview", nil))
	var o struct{ Events []store.Event }
	if err := json.Unmarshal(w.Body.Bytes(), &o); err != nil || len(o.Events) != 1 || o.Events[0].Title != "recent" {
		t.Errorf("events: %+v (%v)", o.Events, err)
	}
}

func TestStatic(t *testing.T) {
	s, _ := newServer(t)
	if w := do(t, s, "GET", "/hosts/abc", "", nil); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "index") {
		t.Errorf("page path: %d %s", w.Code, w.Body)
	}
	if w := do(t, s, "GET", "/api/nope", "", nil); w.Code != http.StatusNotFound {
		t.Errorf("unknown api: %d", w.Code)
	}
	w := do(t, s, "GET", "/", "", nil)
	if w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("X-Frame-Options") != "DENY" {
		t.Error("security headers missing")
	}
}

// The login page shows its drawings before anybody has signed in, in the public demo too.
func TestLoginDrawings(t *testing.T) {
	_, plain := newServer(t)
	_, demo, _ := newDemo(t, Options{})
	for name, c := range map[string]*core.Core{"normal": plain, "demo": demo} {
		s := New(c, agentdist.NewCatalog(t.TempDir(), "test"), web.FS, Options{})
		for _, p := range []string{"/ui/plans/patch.svg", "/ui/plans/patch-dark.svg"} {
			w := do(t, s, "GET", p, "", nil)
			if ct := w.Header().Get("Content-Type"); w.Code != http.StatusOK || ct != "image/svg+xml" || !strings.HasPrefix(w.Body.String(), "<svg ") {
				t.Errorf("%s: %s = %d %q", name, p, w.Code, ct)
			}
			if w.Header().Get("Content-Security-Policy") != csp {
				t.Errorf("%s: %s has another content security policy", name, p)
			}
		}
	}
}

// PUT /api/update changes only what is sent.
func TestPutUpdate(t *testing.T) {
	s, c := newServer(t)
	put := func(body string, code int) {
		t.Helper()
		w := httptest.NewRecorder()
		s.putUpdate(w, httptest.NewRequest("PUT", "/api/update", strings.NewReader(body)))
		if w.Code != code {
			t.Errorf("%s = %d %s", body, w.Code, w.Body)
		}
	}
	put(`{"auto_install":true,"auto_start":"04:30"}`, http.StatusOK)
	put(`{"auto_check":false}`, http.StatusOK)
	put(`{"auto_install":false,"auto_start":"25:00"}`, http.StatusBadRequest)
	if u := c.Update(); !u.AutoInstall || u.AutoStart != "04:30" || u.AutoCheck {
		t.Errorf("%+v", u)
	}
	put(`{"auto_check":true}`, http.StatusOK)
	if u := c.Update(); !u.AutoInstall || !u.AutoCheck {
		t.Errorf("%+v", u)
	}
	if w := do(t, s, "PUT", "/api/update", `{"auto_install":true,"auto_start":"04:30"}`, nil); w.Code != http.StatusUnauthorized {
		t.Errorf("without a session: %d", w.Code)
	}
}

// Numbers out of range come back with an error at the field; a port that is not sent is 22.
func TestOutOfRange(t *testing.T) {
	s, c := newServer(t)
	for _, x := range []struct {
		h    http.HandlerFunc
		body string
		want []string
	}{
		{s.putSettings, `{"scan_interval":9999,"keep_days":1,"offline_after":5}`, []string{"1 bis 48 Stunden.", "7 bis 3650 Tage.", `"offline_after":"10 bis 10080`}},
		{s.putNotify, `{"smtp_port":0}`, []string{`"smtp_port":"Port zwischen 1 und 65535."`}},
		{s.saveHost, `{"transport":"ssh","address":"192.0.2.10","port":0}`, []string{`"port":"1 bis 65535."`}},
		{s.testSSH, `{"address":"192.0.2.10","port":70000}`, []string{`"port":"1 bis 65535."`}},
	} {
		w := httptest.NewRecorder()
		x.h(w, httptest.NewRequest("PUT", "/", strings.NewReader(x.body)))
		for _, want := range x.want {
			if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), want) {
				t.Errorf("%s = %d %s", x.body, w.Code, w.Body)
			}
		}
	}
	if set := c.Settings(); set.ScanInterval != 6 || set.KeepDays != 180 {
		t.Errorf("settings changed: %+v", set)
	}
	w := httptest.NewRecorder()
	s.saveHost(w, httptest.NewRequest("PUT", "/", strings.NewReader(`{"transport":"ssh","address":"bad host;"}`)))
	if strings.Contains(w.Body.String(), `"port"`) {
		t.Errorf("without a port: %s", w.Body)
	}
}

func TestAgentUpdateOffer(t *testing.T) {
	dir := t.TempDir()
	st, _ := store.Open(filepath.Join(dir, "t.db"))
	defer st.Close()
	c, _ := core.New(st, core.Options{Version: "0.2.0", DataDir: dir})
	agents := t.TempDir()
	_ = os.WriteFile(filepath.Join(agents, agentdist.FileName("linux", "amd64")), []byte("binary"), 0o755)
	s := New(c, agentdist.NewCatalog(agents, "0.2.0"), fstest.MapFS{}, Options{})
	cases := []struct {
		req  model.AgentPoll
		want bool
	}{
		{model.AgentPoll{Version: "0.1.2", OS: "linux", Arch: "amd64"}, true},
		{model.AgentPoll{Version: "0.2.0", OS: "linux", Arch: "amd64"}, false}, // current
		{model.AgentPoll{Version: "0.3.0", OS: "linux", Arch: "amd64"}, false}, // newer: agents refuse to go back
		{model.AgentPoll{Version: "0.1.1"}, false},                             // old agent without arch: cannot update itself
		{model.AgentPoll{Version: "dev", OS: "linux", Arch: "amd64"}, false},   // development build
		{model.AgentPoll{Version: "0.1.2", OS: "linux", Arch: "arm64"}, false}, // no build for arm64 here
	}
	for _, tc := range cases {
		u := s.agentUpdate(tc.req)
		if (u != nil) != tc.want {
			t.Errorf("%+v: update = %+v", tc.req, u)
		}
		if u != nil && (u.Version != "0.2.0" || u.Path != "/agent/download/linux/amd64" || len(u.SHA256) != 64) {
			t.Errorf("offer = %+v", u)
		}
	}
	// the signed description of the release goes along unchanged; without it the update is offered
	// all the same (agents that do not check yet)
	old := model.AgentPoll{Version: "0.1.2", OS: "linux", Arch: "amd64"}
	if u := s.agentUpdate(old); u.Manifest != nil || u.Signature != nil {
		t.Errorf("signature out of nowhere: %+v", u)
	}
	_ = os.WriteFile(filepath.Join(agents, agentdist.ManifestFile), []byte("{ }\n"), 0o644)
	_ = os.WriteFile(filepath.Join(agents, agentdist.SigFile), []byte("sig\n"), 0o644)
	if u := s.agentUpdate(old); string(u.Manifest) != "{ }\n" || string(u.Signature) != "sig\n" {
		t.Errorf("signature missing: %+v", u)
	}
	set := c.Settings()
	set.NoAgentUpdate = true
	_, _ = c.SaveSettings(set)
	if u := s.agentUpdate(model.AgentPoll{Version: "0.1.2", OS: "linux", Arch: "amd64"}); u != nil {
		t.Error("update offered although switched off")
	}
}
