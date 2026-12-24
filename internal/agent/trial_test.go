package agent

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// newTrial: version 2.0.0 was just installed over 1.0.0 and is the running one.
func newTrial(t *testing.T, previous string) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "pk95patch-agent.exe")
	tmp := newExeName(exe)
	_ = os.WriteFile(exe, []byte(previous), 0o755)
	_ = os.WriteFile(tmp, []byte("new"), 0o755)
	if err := (&trial{Version: "2.0.0", From: "1.0.0"}).save(exe); err != nil {
		t.Fatal(err)
	}
	if err := replaceExe(tmp, exe); err != nil {
		t.Fatal(err)
	}
	oldVersion, tick, alive, patience := Version, trialTick, trialAlive, trialPatience
	Version, trialTick, trialAlive, trialPatience = "2.0.0", 5*time.Millisecond, 50*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { Version, trialTick, trialAlive, trialPatience = oldVersion, tick, alive, patience })
	return exe
}

func program(exe string) string { b, _ := os.ReadFile(exe); return string(b) }

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// A version that crashes after each start is taken back, reported and not installed again at once.
func TestTrialCrash(t *testing.T) {
	exe := newTrial(t, "old")
	for i := range trialStarts {
		if tr, back := beginTrial(exe, quiet); tr == nil || back { // and then it crashes
			t.Fatalf("start %d: %+v back %v", i+1, tr, back)
		}
	}
	started := false
	err := RunOnTrial(context.Background(), exe, quiet, func(context.Context, func()) error { started = true; return nil })
	if !errors.Is(err, ErrRestart) || started || program(exe) != "old" {
		t.Fatalf("err %v, started %v, program %q", err, started, program(exe))
	}
	// the previous version runs again
	Version = "1.0.0"
	if tr, back := beginTrial(exe, quiet); tr != nil || back {
		t.Errorf("the previous version is on trial: %+v %v", tr, back)
	}
	a := &Agent{Exe: exe}
	a.takenBack()
	if !strings.Contains(a.updateErr, "2.0.0") || !strings.Contains(a.updateErr, "abgestürzt") || !strings.Contains(a.updateErr, "wieder auf Version 1.0.0") {
		t.Errorf("report = %q", a.updateErr)
	}
	if a.mayUpdate("2.0.0") || !a.mayUpdate("2.0.1") {
		t.Error("the broken version must rest, a newer one must not")
	}
	tr := readTrial(exe)
	tr.Back = time.Now().Add(-trialAgain - time.Minute).Unix()
	_ = tr.save(exe)
	b := &Agent{Exe: exe}
	if b.takenBack(); !b.mayUpdate("2.0.0") || b.updateErr != "" {
		t.Error("no second try after a day")
	}
}

// A version that reaches the server and keeps running stays; until then it installs no other one.
func TestTrialWorks(t *testing.T) {
	exe := newTrial(t, "old")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := RunOnTrial(ctx, exe, quiet, func(ctx context.Context, polled func()) error {
		if (&Agent{Exe: exe}).mayUpdate("3.0.0") {
			t.Error("another update during the trial")
		}
		polled()
		// exists, not onTrial: Windows does not delete a file while somebody reads it
		for end := time.Now().Add(5 * time.Second); exists(trialPath(exe)) && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		}
		return nil
	})
	if err != nil || program(exe) != "new" || exists(trialPath(exe)) || exists(oldExeName(exe)) {
		t.Errorf("err %v, program %q, trial left %v, previous left %v", err, program(exe), exists(trialPath(exe)), exists(oldExeName(exe)))
	}
	if !(&Agent{Exe: exe}).mayUpdate("3.0.0") {
		t.Error("no update after the trial")
	}
}

// Stopped properly (restart of the computer, of the service) again and again: that is no crash.
func TestTrialStopped(t *testing.T) {
	exe := newTrial(t, "old")
	trialPatience = time.Hour
	for range 3 * trialStarts {
		ctx, cancel := context.WithCancel(context.Background())
		err := RunOnTrial(ctx, exe, quiet, func(ctx context.Context, _ func()) error { cancel(); <-ctx.Done(); return nil })
		if err != nil || program(exe) != "new" || !onTrial(exe) {
			t.Fatalf("err %v, program %q", err, program(exe))
		}
	}
}

// No contact with the server: only when the previous version has one, the new one is to blame.
func TestTrialNoContact(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the previous version is a shell script here")
	}
	for script, back := range map[string]bool{"#!/bin/sh\n[ \"$1\" = check ]\n": true, "#!/bin/sh\nexit 1\n": false} {
		exe := newTrial(t, script)
		ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
		err := RunOnTrial(ctx, exe, quiet, func(ctx context.Context, _ func()) error { <-ctx.Done(); return nil })
		cancel()
		if errors.Is(err, ErrRestart) != back || (program(exe) == script) != back {
			t.Errorf("previous version %q: err %v, program %q", script, err, program(exe))
		}
	}
}

// Ended in the middle: the next start finishes the way back, and an update that never happened
// leaves nothing.
func TestTrialInterrupted(t *testing.T) {
	exe := newTrial(t, "old")
	tr := readTrial(exe)
	tr.Back, tr.Reason = time.Now().Unix(), "r"
	_ = tr.save(exe)
	if _, back := beginTrial(exe, quiet); !back || program(exe) != "old" {
		t.Errorf("way back not finished: %v %q", back, program(exe))
	}
	exe = newTrial(t, "old")
	Version = "1.0.0" // the note was written, the program not replaced
	if tr, back := beginTrial(exe, quiet); tr != nil || back || exists(trialPath(exe)) {
		t.Errorf("trial of a version that is not there: %+v %v", tr, back)
	}
	exe = newTrial(t, "old")
	EndTrial(exe) // installed by hand
	if tr, back := beginTrial(exe, quiet); tr != nil || back || program(exe) != "new" {
		t.Errorf("after an installation by hand: %+v %v", tr, back)
	}
}

func TestReach(t *testing.T) {
	code := 404
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
	defer srv.Close()
	a, _ := New(Config{Server: srv.URL, Token: "tok"}, quiet)
	for c, want := range map[int]bool{404: true, 200: true, 401: false, 500: false, 503: false} {
		if code = c; (a.Reach(context.Background()) == nil) != want {
			t.Errorf("HTTP %d counts as contact: %v", c, !want)
		}
	}
}
