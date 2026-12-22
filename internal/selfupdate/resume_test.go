//go:build !windows

package selfupdate

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestHelperChild is no test of its own: killed runs a helper in a process of its own with it.
func TestHelperChild(t *testing.T) {
	conf := os.Getenv("PK95_TEST_HELPER")
	if conf == "" {
		t.Skip("only as a child")
	}
	var h Helper
	if err := json.Unmarshal([]byte(conf), &h); err != nil {
		t.Fatal(err)
	}
	Base, Keys, StateDir, topDir = os.Getenv("T_BASE"), os.Getenv("T_KEYS"), os.Getenv("T_STATE"), os.Getenv("T_TOP")
	uid, _ := strconv.Atoi(os.Getenv("T_UID"))
	rootUID = uint32(uid)
	_ = h.Run(context.Background())
}

// killed runs the helper and kills it (SIGKILL) at its first "systemctl <at>".
func killed(t *testing.T, h *Helper, at string) {
	t.Helper()
	if err := os.WriteFile(topDir+"/kill-"+at, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	conf, _ := json.Marshal(Helper{Version: h.Version, Service: h.Service, Exe: h.Exe, DataDir: h.DataDir, AgentDir: h.AgentDir, StartTimeout: h.StartTimeout, StableFor: h.StableFor})
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperChild$")
	cmd.Env = append(os.Environ(), "PK95_TEST_HELPER="+string(conf), "T_BASE="+Base, "T_KEYS="+Keys, "T_STATE="+StateDir, "T_TOP="+topDir, "T_UID="+strconv.Itoa(int(rootUID)))
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(err.Error(), "killed") {
		t.Fatalf("not killed: %v %s", err, out)
	}
	if st, _ := LastStatus(); st.State != Running || st.Step != stepRestart || !st.Beats || st.Interrupted(time.Now()) || !st.Interrupted(time.Now().Add(2*time.Minute)) {
		t.Fatalf("status of the killed helper: %+v", st)
	}
	if _, err := os.Stat(filepath.Join(StateDir, unfinished)); err != nil {
		t.Fatal("nothing starts the helper again")
	}
}

// A helper killed in the middle of the swap: the next start ends the update.
func TestResume(t *testing.T) {
	for name, c := range map[string]struct {
		at, runs string // killed at; version the unit starts the helper with then
		broken   bool
		want     string
		state    string
	}{
		"before the swap":         {"stop", "1.0.0", false, "1.0.0", Failed},
		"after it, version runs":  {"start", "1.0.1", false, "1.0.1", Done},
		"after it, version fails": {"start", "1.0.1", true, "1.0.0", Failed},
	} {
		t.Run(name, func(t *testing.T) {
			s, h := newSite(t), newHelper(t)
			s.publish("1.0.1", program("1.0.1", c.broken, h.DataDir), nil)
			_ = Request(h.DataDir, "1.0.1", time.Now())
			killed(t, h, c.at)
			h.Version = c.runs
			_ = h.Run(context.Background())
			st, _ := LastStatus()
			if h.installed(t) != c.want || st.State != c.state || st.Restored != (c.state == Failed) || st.From != "1.0.0" || st.Version != "1.0.1" {
				t.Errorf("status %+v", st)
			}
			for _, left := range []string{unfinished, "staging"} {
				if _, err := os.Lstat(filepath.Join(StateDir, left)); err == nil {
					t.Errorf("%s is still there", left)
				}
			}
		})
	}
}

// Only some files were swapped (power loss between two renames).
func TestResumeHalfSwapped(t *testing.T) {
	s, h := newSite(t), newHelper(t)
	s.publish("1.0.1", program("1.0.1", false, h.DataDir), nil)
	_ = Request(h.DataDir, "1.0.1", time.Now())
	killed(t, h, "stop")
	for _, f := range h.files()[:2] {
		if err := os.Rename(f.fresh(), f.target); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Run(context.Background()); err == nil || h.installed(t) != "1.0.0" {
		t.Errorf("not taken back: %v", err)
	}
}

// Killed while downloading: nothing was changed, the server keeps running and a new request counts.
func TestResumeDownload(t *testing.T) {
	s, h := newSite(t), newHelper(t)
	s.publish("1.0.1", program("1.0.1", false, h.DataDir), nil)
	left := Status{State: Running, Step: "download", From: "1.0.0", Version: "1.0.1", Started: time.Now().Unix(), Beats: true}
	_ = writeJSON(filepath.Join(StateDir, statusFile), left)
	_ = os.WriteFile(filepath.Join(StateDir, unfinished), nil, 0o644)
	if err := h.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(topDir + "/calls")
	if st, _ := LastStatus(); h.installed(t) != "1.0.0" || st.State != Failed || st.Restored || strings.Contains(string(calls), "stop") {
		t.Errorf("status %+v, calls %s", st, calls)
	}
	_ = writeJSON(filepath.Join(StateDir, statusFile), left)
	_ = Request(h.DataDir, "1.0.1", time.Now())
	if err := h.Run(context.Background()); err != nil || h.installed(t) != "1.0.1" {
		t.Errorf("new request: %v", err)
	}
}

// Without the copies there is no way back: the installed program must stay.
func TestResumeWithoutCopies(t *testing.T) {
	newSite(t)
	h := newHelper(t)
	_ = writeJSON(filepath.Join(StateDir, statusFile), Status{State: Running, Step: stepRestart, From: "1.0.0", Version: "1.0.1", Beats: true})
	if err := h.Run(context.Background()); err == nil || h.installed(t) != "1.0.0" {
		t.Errorf("err = %v", err)
	}
}

// Somebody has installed another version by hand after the interruption: it is not replaced.
func TestResumeOtherVersion(t *testing.T) {
	newSite(t)
	h := newHelper(t)
	if err := os.MkdirAll(filepath.Join(StateDir, "previous"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(StateDir, "previous", "pk95patch"), program("0.8.0", false, h.DataDir), 0o755)
	_ = writeJSON(filepath.Join(StateDir, statusFile), Status{State: Running, Step: stepRestart, From: "0.8.0", Version: "0.9.0", Beats: true})
	if err := h.Run(context.Background()); err != nil || h.installed(t) != "1.0.0" {
		t.Errorf("err = %v", err)
	}
	if st, _ := LastStatus(); st.State != Failed {
		t.Errorf("status %+v", st)
	}
}

func TestOnlyRootParents(t *testing.T) {
	newSite(t)
	h := newHelper(t)
	deep := filepath.Join(topDir, "srv", "pk95", "agents")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(topDir, "opt")
	if err := os.Symlink("srv/pk95", link); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{h.Exe, deep, link + "/agents"} {
		if err := onlyRoot(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	_ = os.Chmod(filepath.Join(topDir, "srv"), 0o777) // its owner could swap the directory below
	for _, p := range []string{deep, link + "/agents"} {
		if err := onlyRoot(p); err == nil || !strings.Contains(err.Error(), "/srv muss root gehören") {
			t.Errorf("%s: %v", p, err)
		}
	}
}
