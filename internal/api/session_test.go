package api

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Background polling must not keep a sign-in alive, and nothing may bring an ended one back
// (a laptop left signed in overnight, a browser opened again the next morning).
func TestSessionIdle(t *testing.T) {
	s, c := newServer(t)
	_ = os.WriteFile(SetupCodePath(c.Opt.DataDir), []byte("ABCD-EFGH\n"), 0o600)
	w := do(t, s, "POST", "/api/setup", `{"code":"abcd-efgh","username":"admin","password":"0123456789ab"}`, page)
	if w.Code != 200 {
		t.Fatalf("setup: %d %s", w.Code, w.Body)
	}
	ck := w.Result().Cookies()[0]
	bg := map[string]string{"Cookie": ck.Name + "=" + ck.Value}
	active := map[string]string{"Cookie": ck.Name + "=" + ck.Value, "X-PK95-Active": "1"}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(c.Opt.DataDir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	seen := func(ago time.Duration) {
		t.Helper()
		if _, err := db.Exec("UPDATE sessions SET last_seen = ?, created_at = ?", time.Now().Add(-ago).Unix(), time.Now().Add(-2*time.Hour).Unix()); err != nil {
			t.Fatal(err)
		}
	}
	lastSeen := func() (v int64) {
		_ = db.QueryRow("SELECT last_seen FROM sessions").Scan(&v)
		return
	}
	session := func(h map[string]string) (left int64, user string) {
		t.Helper()
		var r struct {
			User    string `json:"user"`
			Session struct {
				Left int64 `json:"left"`
			} `json:"session"`
		}
		w := do(t, s, "GET", "/api/session", "", h)
		_ = json.Unmarshal(w.Body.Bytes(), &r)
		return r.Session.Left, r.User
	}

	// Polling 50 minutes after the last use keeps the old time.
	seen(50 * time.Minute)
	before := lastSeen()
	if w := do(t, s, "GET", "/api/hosts", "", bg); w.Code != 200 {
		t.Fatalf("poll: %d", w.Code)
	}
	if left, _ := session(bg); lastSeen() != before || left > 10*60+5 {
		t.Fatalf("background poll renewed the session (left %d)", left)
	}
	// A click renews it.
	if w := do(t, s, "GET", "/api/hosts", "", active); w.Code != 200 || lastSeen() <= before {
		t.Fatalf("active request did not renew: %d", w.Code)
	}
	if left, user := session(bg); user != "admin" || left < 59*60 {
		t.Fatalf("after use: %d %q", left, user)
	}

	// Idle for longer than an hour: the next morning's first request – even an active one – finds it ended.
	seen(61 * time.Minute)
	if left, user := session(active); user != "" || left != 0 {
		t.Fatalf("ended session came back: %q %d", user, left)
	}
	if w := do(t, s, "GET", "/api/hosts", "", active); w.Code != 401 {
		t.Fatalf("hosts after the end: %d", w.Code)
	}

	// The policy can be changed, but only to offered values with idle < maximum.
	ck2 := do(t, s, "POST", "/api/login", `{"username":"admin","password":"0123456789ab"}`, page).Result().Cookies()[0]
	h := map[string]string{"Cookie": ck2.Name + "=" + ck2.Value, "X-PK95": "1"}
	for body, want := range map[string]int{`{"idle_minutes":480,"max_hours":8}`: 422, `{"idle_minutes":5,"max_hours":12}`: 422, `{"idle_minutes":30,"max_hours":8}`: 200} {
		if w := do(t, s, "PUT", "/api/settings/sessions", body, h); w.Code != want {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	if p := c.Sessions(); p.IdleMinutes != 30 || p.MaxHours != 8 {
		t.Errorf("policy: %+v", p)
	}
}
