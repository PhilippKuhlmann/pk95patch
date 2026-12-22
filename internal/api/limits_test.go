package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"pk95patch/internal/agentdist"
	"pk95patch/internal/core"
	"pk95patch/internal/fake"
	"pk95patch/internal/model"
	"pk95patch/internal/store"
)

const testPW = "0123456789ab"

// from sends a request of the web UI from an address.
func from(s *Server, ip, method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = ip + ":999"
	r.Header.Set("X-PK95", "1")
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func login(s *Server, ip, name, pw string) *httptest.ResponseRecorder {
	return from(s, ip, "POST", "/api/login", fmt.Sprintf(`{"username":%q,"password":%q}`, name, pw), nil)
}

// signIn creates the account "admin" and returns its session.
func signIn(t *testing.T, s *Server) map[string]string {
	t.Helper()
	h, _ := hashPassword(testPW)
	if _, err := s.C.St.CreateUser("admin", h); err != nil {
		t.Fatal(err)
	}
	w := login(s, "192.0.2.1", "admin", testPW)
	if w.Code != http.StatusOK {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	return map[string]string{"Cookie": cookieName + "=" + w.Result().Cookies()[0].Value}
}

func eventsOf(t *testing.T, c *core.Core, title string) (out []store.Event) {
	t.Helper()
	list, err := c.St.Events(t.Context(), "", 0, 5000)
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(list, func(e store.Event) bool { return e.Title != title })
}

// Somebody who knows the old password and signs in all the time keeps no session when the owner
// changes it.
func TestPasswordChangeEndsRacingLogins(t *testing.T) {
	old := hashIter
	hashIter = 300_000 // checking has to take a while, as in reality
	defer func() { hashIter = old }()
	s, _ := newServer(t)
	auth := signIn(t, s)
	stop := make(chan struct{})
	var mu sync.Mutex
	var wg sync.WaitGroup
	var tokens []string
	for i := range 3 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				if w := login(s, fmt.Sprintf("198.51.100.%d", i), "admin", testPW); w.Code == http.StatusOK {
					mu.Lock()
					tokens = append(tokens, w.Result().Cookies()[0].Value)
					mu.Unlock()
				}
			}
		})
	}
	time.Sleep(300 * time.Millisecond)
	w := from(s, "192.0.2.1", "POST", "/api/account/password", `{"old":"`+testPW+`","new":"abcdefghijkl"}`, auth)
	time.Sleep(700 * time.Millisecond)
	close(stop)
	wg.Wait()
	if w.Code != http.StatusOK || len(tokens) == 0 {
		t.Fatalf("change: %d %s, %d sign-ins before", w.Code, w.Body, len(tokens))
	}
	for _, tok := range tokens {
		if w := from(s, "198.51.100.1", "GET", "/api/hosts", "", map[string]string{"Cookie": cookieName + "=" + tok}); w.Code != http.StatusUnauthorized {
			t.Fatalf("a session of the old password is still valid: %d", w.Code)
		}
	}
	if w := from(s, "192.0.2.1", "GET", "/api/hosts", "", auth); w.Code != http.StatusOK {
		t.Errorf("own session: %d", w.Code)
	}
}

// Failed sign-ins of a stranger block the account at the login page, not the owner who is signed in.
func TestOwnLimiterKey(t *testing.T) {
	s, c := newServer(t)
	auth := signIn(t, s)
	block := func() {
		for range maxFails {
			s.failed(acctKey("admin"))
		}
	}
	block()
	if w := login(s, "192.0.2.1", "admin", testPW); w.Code != http.StatusTooManyRequests || strings.Contains(w.Body.String(), "Passkey") {
		t.Errorf("login of a blocked account: %d %s", w.Code, w.Body)
	}
	if w := from(s, "192.0.2.1", "POST", "/api/account/passkeys/begin", `{"name":"Mac","password":"`+testPW+`"}`, auth); w.Code != http.StatusOK {
		t.Errorf("adding a passkey: %d %s", w.Code, w.Body)
	}
	if err := c.St.AddPasskey(store.Passkey{UserID: 1, CredID: []byte("x"), PublicKey: []byte("x"), Origin: "https://a.example", Name: "Mac"}); err != nil {
		t.Fatal(err)
	}
	if w := login(s, "192.0.2.1", "admin", testPW); w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), "Passkey") {
		t.Errorf("the way in with the passkey is not named: %d %s", w.Code, w.Body)
	}
	if w := from(s, "192.0.2.1", "POST", "/api/account/password", `{"old":"`+testPW+`","new":"abcdefghijkl"}`, auth); w.Code != http.StatusOK {
		t.Errorf("password change: %d %s", w.Code, w.Body)
	}
	if ev := eventsOf(t, c, "Passwort geändert"); len(ev) != 1 || !strings.Contains(ev[0].Body, "192.0.2.1") || !strings.Contains(ev[0].Body, "Passkeys") || strings.Contains(ev[0].Body, "abcdefghijkl") {
		t.Errorf("events = %+v", ev)
	}
	// guessing with a session is limited all the same
	codes := map[int]int{}
	for range maxFails + 2 {
		codes[from(s, "192.0.2.1", "POST", "/api/account/password", `{"old":"wrong","new":"abcdefghijkl"}`, auth).Code]++
	}
	if codes[http.StatusUnprocessableEntity] != maxFails || codes[http.StatusTooManyRequests] != 2 {
		t.Errorf("guessing: %v", codes)
	}
}

// One event per address and hour, without what was typed.
func TestFailedLoginEvent(t *testing.T) {
	s, c := newServer(t)
	signIn(t, s)
	login(s, "198.51.100.7", "admin", "secret-typo")
	login(s, "198.51.100.7", "admin", "secret-typo")
	login(s, "198.51.100.8", "secret-as-name", "x")
	ev := eventsOf(t, c, "Anmeldung fehlgeschlagen")
	if len(ev) != 2 || !strings.Contains(ev[1].Body, "198.51.100.7") || !strings.Contains(ev[1].Body, "admin") || !strings.Contains(ev[0].Body, "198.51.100.8") {
		t.Errorf("events = %+v", ev)
	}
	for _, e := range ev {
		if strings.Contains(e.Body, "secret") {
			t.Errorf("the event shows what was typed: %s", e.Body)
		}
	}
	d, dc, _ := newDemo(t, Options{})
	login(d, "198.51.100.7", "demo", "wrong")
	if ev := eventsOf(t, dc, "Anmeldung fehlgeschlagen"); len(ev) != 0 {
		t.Errorf("the public demo shows addresses of visitors: %+v", ev)
	}
}

func TestRegisterLimit(t *testing.T) {
	s, c := newServer(t)
	reg := func(ip, agent, token string) (int, string) {
		w := from(s, ip, "POST", "/agent/v1/register", fmt.Sprintf(`{"key":%q,"agent_id":%q,"hostname":"h","token":%q}`, c.Settings().EnrollKey, agent, token), nil)
		var r model.AgentRegistered
		_ = json.Unmarshal(w.Body.Bytes(), &r)
		return w.Code, r.Token
	}
	// the same machine again and again
	_, tok := reg("192.0.2.1", "m", "")
	for i := 2; i <= regPerAgent; i++ {
		code, next := reg("192.0.2.1", "m", tok)
		if code != http.StatusOK {
			t.Fatalf("registration %d: %d", i, code)
		}
		tok = next
	}
	if code, _ := reg("192.0.2.2", "m", tok); code != http.StatusTooManyRequests {
		t.Errorf("same machine over the limit: %d", code)
	}
	if n := len(eventsOf(t, c, "Agent neu registriert")); n != regPerAgent-1 {
		t.Errorf("%d events", n)
	}
	// refused ones (known machine without its token) do not use up the limit
	for range 3 {
		if code, _ := reg("192.0.2.9", "m", ""); code == http.StatusOK {
			t.Fatal("known machine registered without its token")
		}
	}
	// a rollout of 200 clients behind one address fits in, a flood does not
	ok := 0
	for i := range regPerIP + 20 {
		if code, _ := reg("198.51.100.7", fmt.Sprintf("m%d", i), ""); code == http.StatusOK {
			ok++
		}
	}
	if ok != regPerIP || ok < 200 {
		t.Errorf("%d registrations from one address", ok)
	}
	if code, _ := reg("198.51.100.8", "other", ""); code != http.StatusOK {
		t.Errorf("another address: %d", code)
	}
}

func TestQuota(t *testing.T) {
	q := quota{window: time.Hour, total: 3}
	now := time.Now()
	take := func(at time.Time, key string) bool { _, ok := q.take(at, quotaKey{key, 2}); return ok }
	undo, ok := q.take(now, quotaKey{"a", 2})
	if !ok || !take(now, "a") || take(now, "a") {
		t.Fatal("limit per key")
	}
	undo()
	if !take(now, "a") || !take(now, "b") || take(now, "c") {
		t.Error("undo or total")
	}
	if !take(now.Add(time.Hour), "a") || len(q.used) != 1 {
		t.Error("window")
	}
}

// A database that does not answer is no wrong token: agents would drop their result, the page
// would sign out (or offer the setup).
func TestDatabaseErrorIsNo401(t *testing.T) {
	s, c := newServer(t)
	auth := signIn(t, s)
	var reg model.AgentRegistered
	w := from(s, "192.0.2.9", "POST", "/agent/v1/register", `{"key":"`+c.Settings().EnrollKey+`","agent_id":"m"}`, nil)
	_ = json.Unmarshal(w.Body.Bytes(), &reg)
	c.St.Close()
	for _, r := range []struct {
		method, path string
		hdr          map[string]string
	}{
		{"POST", "/agent/v1/result", map[string]string{"Authorization": "Bearer " + reg.Token}},
		{"GET", "/api/hosts", auth}, {"GET", "/api/session", auth}, {"POST", "/api/login", nil},
	} {
		if w := from(s, "192.0.2.9", r.method, r.path, "{}", r.hdr); w.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: %d %s", r.path, w.Code, w.Body)
		}
	}
}

// Everybody knows the password of the demo: signing in is cheap and limited per address.
func TestDemoLoginLimit(t *testing.T) {
	s, c, _ := newDemo(t, Options{})
	if u, _ := c.St.UserByName(DemoUser); !strings.HasPrefix(u.Hash, hashScheme+"$1000$") {
		t.Error("expensive hash for a public password")
	}
	for i := range demoLoginMax {
		if w := login(s, "198.51.100.7", DemoUser, DemoPassword); w.Code != http.StatusOK {
			t.Fatalf("login %d: %d", i+1, w.Code)
		}
	}
	if w := login(s, "198.51.100.7", DemoUser, DemoPassword); w.Code != http.StatusTooManyRequests {
		t.Errorf("over the limit: %d", w.Code)
	}
	if w := login(s, "198.51.100.8", DemoUser, DemoPassword); w.Code != http.StatusOK {
		t.Errorf("another visitor: %d", w.Code)
	}
}

// Restarting many clients at once keeps to the Proxmox rules; the host checks again.
func TestBulkRebootProxmox(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c, err := core.New(st, core.Options{Version: "test", DataDir: dir, Demo: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := fake.Setup(c); err != nil {
		t.Fatal(err)
	}
	s := New(c, agentdist.NewCatalog(t.TempDir(), "test"), fstest.MapFS{}, Options{})
	node, other := "", ""
	idle := func() {
		t.Helper()
		for range 400 {
			if l, _ := st.Jobs(store.JobFilter{States: []string{model.JobQueued, model.JobRunning}}); len(l) == 0 {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("jobs do not end")
	}
	for _, h := range c.Hosts() {
		if h.Name == "pve01" {
			node = h.ID
		}
		if h.Name == "web01" {
			other = h.ID
		}
	}
	if node == "" || other == "" {
		t.Fatal("sample hosts missing")
	}
	for _, id := range []string{node, other} {
		_, _ = c.Enqueue(id, model.JobScan, model.JobParams{}, "test")
	}
	idle()
	for range 400 { // a job ends before its inventory is stored
		if c.State(node).Inv.PVE != nil && c.State(other).Scanned > 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	w := httptest.NewRecorder()
	s.bulk(w, httptest.NewRequest("POST", "/api/hosts/bulk", strings.NewReader(fmt.Sprintf(`{"ids":[%q,%q],"action":"reboot"}`, node, other))))
	var r struct {
		Queued  int
		Skipped []string
	}
	_ = json.Unmarshal(w.Body.Bytes(), &r)
	if r.Queued != 1 || len(r.Skipped) != 1 || !strings.HasPrefix(r.Skipped[0], "pve01: Auf dem Knoten laufen") {
		t.Errorf("answer = %d %+v", w.Code, r)
	}
	idle()
	if l, _ := st.Jobs(store.JobFilter{HostID: node, Kinds: []string{model.JobReboot}}); len(l) != 0 {
		t.Error("the node with running guests got a reboot")
	}
	if l, _ := st.Jobs(store.JobFilter{HostID: other, Kinds: []string{model.JobReboot}}); len(l) != 1 || !l[0].Params.Guard {
		t.Errorf("reboot without the check on the host: %+v", l)
	}
	// a single reboot stays the user's decision
	if p, err := s.params(node, model.JobReboot, actionReq{}); err != nil || p.Guard {
		t.Errorf("single reboot: %+v %v", p, err)
	}
}
