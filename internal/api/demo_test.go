package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"pk95patch/internal/agentdist"
	"pk95patch/internal/core"
	"pk95patch/internal/fake"
	"pk95patch/internal/store"
)

// newDemo is the public demo as app.Run builds it.
func newDemo(t *testing.T, opt Options) (*Server, *core.Core, string) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "demo.db")
	st, err := store.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c, err := core.New(st, core.Options{Version: "test", DataDir: dir, Demo: true, Public: true, Instance: "Muster GmbH", PublicURL: "https://patch.muster.example"})
	if err != nil {
		t.Fatal(err)
	}
	if err := fake.SetupPublic(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if err := CreateDemoUser(st); err != nil {
		t.Fatal(err)
	}
	web := fstest.MapFS{"index.html": {Data: []byte("<!doctype html>index")}, "app.js": {Data: []byte("//js")}}
	return New(c, agentdist.NewCatalog(t.TempDir(), "test"), web, opt), c, file
}

func demoLogin(t *testing.T, s *Server) map[string]string {
	t.Helper()
	w := do(t, s, "POST", "/api/login", `{"username":"demo","password":"pk95-demo-2026"}`, page)
	if w.Code != http.StatusOK {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	ck := w.Result().Cookies()[0]
	return map[string]string{"Cookie": ck.Name + "=" + ck.Value, "X-PK95": "1"}
}

// dump reads every table but the sessions.
func dump(t *testing.T, file string) string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+file+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type = 'table' AND name <> 'sessions' ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, n)
	}
	rows.Close()
	if len(tables) < 8 {
		t.Fatalf("tables %v", tables)
	}
	var b strings.Builder
	for _, n := range tables {
		rows, err := db.Query(`SELECT * FROM "` + n + `"`)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		v, p := make([]any, len(cols)), make([]any, len(cols))
		for i := range v {
			p[i] = &v[i]
		}
		for rows.Next() {
			if err := rows.Scan(p...); err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&b, "%s %v\n", n, v)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
	}
	return b.String()
}

// demoPath fills a route pattern with ids that exist.
func demoPath(c *core.Core, pattern string) (method, path string) {
	method, path, _ = strings.Cut(pattern, " ")
	id := c.Hosts()[0].ID
	switch {
	case strings.Contains(path, "/groups/"):
		id = c.Groups()[1].ID
	case strings.Contains(path, "/blocks/"):
		id = c.Blocks()[0].ID
	case strings.Contains(path, "/freezes/"):
		id = c.Freezes()[0].ID
	case strings.Contains(path, "/pveplans/"):
		id = c.Plans()[0].ID
	case strings.Contains(path, "/jobs/"), strings.Contains(path, "/passkeys/"):
		id = "1"
	}
	return method, strings.NewReplacer("{id}", id, "{os}", "linux", "{arch}", "amd64", "{action}", "cancel").Replace(path)
}

// Every route that is not open refuses, with a session and all headers, and nothing changes.
func TestDemoLocksWrites(t *testing.T) {
	s, c, file := newDemo(t, Options{})
	auth := demoLogin(t, s)
	before := dump(t, file)
	refuse := func(method, path, body string) {
		t.Helper()
		w := do(t, s, method, path, body, auth)
		var e struct{ Error string }
		_ = json.Unmarshal(w.Body.Bytes(), &e)
		if w.Code != http.StatusForbidden || e.Error != "In der Demo nicht möglich." {
			t.Errorf("%s %s = %d %.200s", method, path, w.Code, w.Body)
		}
	}
	locked, seen := 0, map[string]bool{}
	for _, r := range s.routeList {
		seen[r.pattern] = true
		method, path := demoPath(c, r.pattern)
		if !demoOpen[r.pattern] {
			locked++
			refuse(method, path, `{"username":"x","name":"x","old":"pk95-demo-2026","new":"0123456789abc","password":"pk95-demo-2026"}`)
		}
		// no other method gets through on the same path
		for _, m := range []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
			if !demoOpen[m+" "+strings.SplitN(r.pattern, " ", 2)[1]] {
				refuse(m, path, "{}")
			}
		}
	}
	if locked < 50 {
		t.Errorf("only %d routes locked", locked)
	}
	for _, p := range []string{"/", "/hosts", "/api/new", "/agent/new"} {
		refuse("POST", p, "{}")
	}
	refuse("GET", "/api/new", "")
	// the list itself: nothing but signing in and out writes, nothing about agents or passkeys
	for p := range demoOpen {
		if !seen[p] {
			t.Errorf("%s is open but no route", p)
		}
		if m, _, _ := strings.Cut(p, " "); m != "GET" && p != "POST /api/login" && p != "POST /api/logout" {
			t.Errorf("%s writes and is open", p)
		}
		if strings.Contains(p, " /agent/") || strings.Contains(p, "passkey") {
			t.Errorf("%s is open", p)
		}
	}
	if after := dump(t, file); after != before {
		t.Error("the data changed")
	}
}

// Everything open can be read, reading changes nothing, and nothing about the installation shows.
func TestDemoReads(t *testing.T) {
	s, c, file := newDemo(t, Options{})
	auth := demoLogin(t, s)
	before := dump(t, file)
	host, _ := os.Hostname()
	secrets := map[string]string{"enrollment key": c.Settings().EnrollKey, "SSH key": strings.Fields(c.Keys.Public)[1], "data directory": c.Opt.DataDir, "real names": "example.de"}
	if len(host) > 3 {
		secrets["host name"] = host
	}
	for p := range demoOpen {
		method, path := demoPath(c, p)
		if method != "GET" {
			continue
		}
		switch path {
		case "/api/pveplans/preview":
			path += "?key=pve-cluster&mode=migrate"
		case "/api/packages":
			path += "?q=openssl"
		}
		w := do(t, s, method, path, "", auth)
		if w.Code != http.StatusOK {
			t.Errorf("%s = %d %.200s", path, w.Code, w.Body)
		}
		for what, v := range secrets {
			if strings.Contains(w.Body.String(), v) {
				t.Errorf("%s shows the %s", path, what)
			}
		}
		if p == "GET /api/report.pdf" && !strings.HasPrefix(w.Body.String(), "%PDF-") {
			t.Error("report is no PDF")
		}
	}
	if w := do(t, s, "GET", "/hosts", "", nil); w.Code != http.StatusOK {
		t.Errorf("page: %d", w.Code)
	}
	if w := do(t, s, "GET", "/api/hosts", "", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("hosts without a session: %d", w.Code)
	}
	if after := dump(t, file); after != before {
		t.Error("reading changed the data")
	}
	if w := do(t, s, "GET", "/api/session", "", nil); !strings.Contains(w.Body.String(), DemoPassword) {
		t.Errorf("the login page does not learn the password: %s", w.Body)
	}
	if w := do(t, s, "POST", "/api/logout", "", auth); w.Code != http.StatusOK {
		t.Errorf("logout: %d", w.Code)
	}
}

// Outside the public demo nothing is locked and nobody is told a password.
func TestNoDemoNoLock(t *testing.T) {
	s, _ := newServer(t)
	if w := do(t, s, "GET", "/api/session", "", nil); strings.Contains(w.Body.String(), "public_demo") || strings.Contains(w.Body.String(), DemoPassword) {
		t.Errorf("session: %s", w.Body)
	}
	if w := do(t, s, "POST", "/api/groups", "{}", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("groups: %d", w.Code)
	}
}

func behind(t *testing.T, s *Server, peer, xff, password string) int {
	t.Helper()
	r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"username":"demo","password":"`+password+`"}`))
	r.RemoteAddr = peer + ":4711"
	r.Header.Set("X-PK95", "1")
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w.Code
}

// Two visitors behind the proxy: the failures of one do not lock the other out, and the one cannot
// escape the limit with made-up entries.
func TestDemoLimiterPerVisitor(t *testing.T) {
	prox, err := ParseProxies("10.0.0.5")
	if err != nil {
		t.Fatal(err)
	}
	s, _, _ := newDemo(t, Options{TrustedProxies: prox})
	const a, b = "198.51.100.7", "203.0.113.9"
	for i := range maxFails {
		// stored directly: every refused login waits 400 ms
		s.failed(s.clientIP(&http.Request{RemoteAddr: "10.0.0.5:1", Header: http.Header{"X-Forwarded-For": {fmt.Sprintf("192.0.2.%d, %s", i, a)}}}))
	}
	if code := behind(t, s, "10.0.0.5", "192.0.2.200, "+a, DemoPassword); code != http.StatusTooManyRequests {
		t.Errorf("visitor a after %d failures: %d", maxFails, code)
	}
	if code := behind(t, s, "10.0.0.5", b, "wrong"); code != http.StatusUnauthorized {
		t.Errorf("visitor b, wrong password: %d", code)
	}
	if code := behind(t, s, "10.0.0.5", b, DemoPassword); code != http.StatusOK {
		t.Errorf("visitor b: %d", code)
	}
	if s.limited(acctKey(DemoUser)) || len(s.fails[acctKey(DemoUser)]) > 0 {
		t.Error("the demo counts failures per account")
	}
}
