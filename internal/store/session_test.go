package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestSessionLimits(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	uid, err := s.CreateUser("admin", "x")
	if err != nil {
		t.Fatal(err)
	}
	lim := SessionLimits{Idle: time.Hour, Max: 12 * time.Hour}
	age := func(tok string, created, seen time.Duration) {
		now := time.Now()
		if _, err := s.db.Exec("UPDATE sessions SET created_at = ?, last_seen = ? WHERE token_hash = ?", now.Add(-created).Unix(), now.Add(-seen).Unix(), hashToken(tok)); err != nil {
			t.Fatal(err)
		}
	}
	gone := func(tok string) {
		t.Helper()
		if _, err := s.Session(tok, lim); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s: session still valid (%v)", tok, err)
		}
		var n int
		_ = s.db.QueryRow("SELECT count(*) FROM sessions WHERE token_hash = ?", hashToken(tok)).Scan(&n)
		if n != 0 {
			t.Fatalf("%s: expired session not removed", tok)
		}
	}

	_ = s.CreateSession("fresh", uid, 7*24*time.Hour)
	ss, err := s.Session("fresh", lim)
	if err != nil || ss.User.ID != uid || ss.Left < 3590 || ss.Left > 3600 || ss.IdleLeft != ss.Left || ss.Max {
		t.Fatalf("fresh session: %+v %v", ss, err)
	}

	// Used 59 minutes ago: still valid, almost over; using it renews the idle time.
	_ = s.CreateSession("quiet", uid, 7*24*time.Hour)
	age("quiet", 2*time.Hour, 59*time.Minute)
	if ss, err := s.Session("quiet", lim); err != nil || ss.Left > 61 {
		t.Fatalf("quiet session: %+v %v", ss, err)
	}
	if err := s.TouchSession("quiet"); err != nil {
		t.Fatal(err)
	}
	if ss, _ := s.Session("quiet", lim); ss.Left < 3590 {
		t.Fatalf("touch did not renew: %+v", ss)
	}
	// Not used for over an hour: ended, and checking it removes it, so a later use finds nothing.
	age("quiet", 2*time.Hour, 61*time.Minute)
	gone("quiet")
	_ = s.TouchSession("quiet")
	gone("quiet")

	// In use all the time, but signed in 12 hours ago: ended.
	_ = s.CreateSession("long", uid, 7*24*time.Hour)
	age("long", 12*time.Hour+time.Minute, 0)
	gone("long")

	// Shortly before the maximum the maximum bounds what is left.
	_ = s.CreateSession("late", uid, 7*24*time.Hour)
	age("late", 12*time.Hour-30*time.Second, 0)
	if ss, err := s.Session("late", lim); err != nil || !ss.Max || ss.Left > 30 || ss.IdleLeft < 3590 {
		t.Fatalf("late session: %+v %v", ss, err)
	}

	// expires_at still bounds every session.
	_ = s.CreateSession("short", uid, time.Second)
	_, _ = s.db.Exec("UPDATE sessions SET expires_at = ? WHERE token_hash = ?", time.Now().Unix()-1, hashToken("short"))
	gone("short")
}

// A password that changed since it was checked neither opens a session nor changes the password.
func TestPasswordChecked(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	uid, _ := s.CreateUser("admin", "old")
	before, _ := s.UserByID(uid)
	for _, tok := range []string{"mine", "other"} {
		if err := s.CreatePasswordSession(tok, before, time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetPassword(uid, "old", "new", "mine"); err != nil {
		t.Fatal(err)
	}
	if err := s.CreatePasswordSession("late", before, time.Hour); !errors.Is(err, ErrNotFound) {
		t.Errorf("session with the old password: %v", err)
	}
	if err := s.SetPassword(uid, "old", "evil", "late"); !errors.Is(err, ErrNotFound) {
		t.Errorf("change with the old password: %v", err)
	}
	if u, _ := s.UserByID(uid); u.Hash != "new" {
		t.Errorf("hash = %q", u.Hash)
	}
	for tok, want := range map[string]bool{"mine": true, "other": false, "late": false} {
		if _, err := s.Session(tok, SessionLimits{}); (err == nil) != want {
			t.Errorf("%s: %v", tok, err)
		}
	}
}
