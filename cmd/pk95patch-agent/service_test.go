package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"pk95patch/internal/agent"
	"pk95patch/internal/agentdist"
	"pk95patch/internal/model"
	"pk95patch/internal/selfupdate"
)

// TestServiceUpdate installs the agent as a real service (systemd, Windows), offers it a version
// that crashes and then one that works. Only on a throwaway machine: PK95PATCH_E2E=throwaway, as
// root or administrator.
func TestServiceUpdate(t *testing.T) {
	if os.Getenv("PK95PATCH_E2E") != "throwaway" {
		t.Skip("only on a throwaway machine")
	}
	if _, err := os.Stat(agent.ConfigPath); err == nil {
		t.Fatal("an agent is installed here")
	}
	pub, key, _ := ed25519.GenerateKey(nil)
	dir := t.TempDir()
	// a version that answers "version" but crashes as a service
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	main, _ := filepath.Abs("main.go")
	broken := filepath.Join(dir, "broken.go")
	crash := strings.Replace(string(src), "{ return poll(ctx, log, polled) }", "{ os.Exit(3); return poll(ctx, log, polled) }", 1)
	if crash == string(src) {
		t.Fatal("nothing to break in runLoop")
	}
	_ = os.WriteFile(broken, []byte(crash), 0o644)
	overlay, _ := json.Marshal(map[string]map[string]string{"Replace": {main: broken}})
	_ = os.WriteFile(filepath.Join(dir, "broken.json"), overlay, 0o644)
	name := agentdist.FileName(runtime.GOOS, runtime.GOARCH)
	build := func(version string, args ...string) string {
		t.Helper()
		out := filepath.Join(dir, version+"-"+name)
		args = append([]string{"build", "-o", out, "-ldflags", "-X main.version=" + version + " -X pk95patch/internal/selfupdate.Keys=" + base64.StdEncoding.EncodeToString(pub)}, args...)
		if b, err := exec.Command("go", append(args, ".")...).CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v %s", version, err, b)
		}
		return out
	}
	files := map[string]string{"9.0.0": build("9.0.0"), "9.0.1": build("9.0.1", "-overlay", filepath.Join(dir, "broken.json")), "9.0.2": build("9.0.2")}
	offer := func(version string) *model.AgentUpdate {
		b, _ := os.ReadFile(files[version])
		sum := sha256.Sum256(b)
		m := selfupdate.Manifest{Product: "pk95patch", Version: version, Released: 1, Files: map[string]selfupdate.File{}}
		for _, n := range append(selfupdate.AgentFiles(), selfupdate.ServerFile("linux", "amd64")) {
			m.Files[n] = selfupdate.File{SHA256: strings.Repeat("0", 64), Size: 1}
		}
		m.Files[name] = selfupdate.File{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(b))}
		raw, _ := json.Marshal(m)
		return &model.AgentUpdate{Version: version, Path: "/agent/download/" + version, SHA256: m.Files[name].SHA256, Manifest: raw, Signature: []byte(selfupdate.Sign(key, raw))}
	}

	var mu sync.Mutex
	var last model.AgentPoll
	update := offer("9.0.1")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/agent/v1/register":
			_ = json.NewEncoder(w).Encode(model.AgentRegistered{Token: "token", HostID: "host"})
		case r.URL.Path == "/agent/v1/poll":
			var p model.AgentPoll
			_ = json.NewDecoder(r.Body).Decode(&p)
			mu.Lock()
			if p.Version != last.Version || p.UpdateError != last.UpdateError {
				t.Logf("%s polls: version %s %s", time.Now().Format("15:04:05"), p.Version, p.UpdateError)
			}
			last = p
			job := model.AgentJob{}
			if selfupdate.Newer(update.Version, p.Version) {
				job.Update = update
			}
			mu.Unlock()
			if job.Update == nil {
				time.Sleep(time.Second)
			}
			_ = json.NewEncoder(w).Encode(job)
		case strings.HasPrefix(r.URL.Path, "/agent/download/"):
			http.ServeFile(w, r, files[strings.TrimPrefix(r.URL.Path, "/agent/download/")])
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	wait := func(what string, limit time.Duration, ok func(p model.AgentPoll) bool) {
		t.Helper()
		for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
			mu.Lock()
			p := last
			mu.Unlock()
			if ok(p) {
				return
			}
		}
		var b []byte
		if runtime.GOOS == "windows" {
			b, _ = os.ReadFile(filepath.Join(filepath.Dir(agent.ConfigPath), "agent.log"))
		} else {
			b, _ = exec.Command("journalctl", "-u", agent.ServiceName, "--no-pager", "-n", "80").Output()
		}
		t.Fatalf("%s: not within %s, last poll %+v\n%s", what, limit, last, b)
	}

	pin := sha256.Sum256(srv.Certificate().Raw)
	cmd := exec.Command(files["9.0.0"], "install", "--server", srv.URL, "--fingerprint", hex.EncodeToString(pin[:]), "--keep-windows-update")
	cmd.Env = append(os.Environ(), "PK95PATCH_KEY=key")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("install: %v %s", err, b)
	}
	defer func() { // with the commands of the page "Agents & SSH"
		un, gone := exec.Command("sh", "-c", agentdist.UninstallCommand), agent.BinaryPath
		if runtime.GOOS == "windows" {
			un, gone = exec.Command("powershell.exe", "-NoProfile", "-Command", agentdist.UninstallCommandWindows), filepath.Dir(agent.BinaryPath)
		}
		b, err := un.CombinedOutput()
		if err != nil {
			t.Errorf("uninstall: %v %s", err, b)
		}
		for _, p := range []string{gone, agent.ConfigPath} {
			if _, err := os.Stat(p); !os.IsNotExist(err) {
				t.Errorf("%s is still there after uninstalling (%v): %s", p, err, b)
			}
		}
	}()
	if b, err := exec.Command(agent.BinaryPath, "check").CombinedOutput(); err != nil {
		t.Errorf("check: %v %s", err, b)
	}
	wait("back from the version that crashes", 4*time.Minute, func(p model.AgentPoll) bool {
		return p.Version == "9.0.0" && strings.Contains(p.UpdateError, "9.0.1") && strings.Contains(p.UpdateError, "abgestürzt")
	})
	mu.Lock()
	update = offer("9.0.2")
	mu.Unlock()
	wait("update to the version that works", 2*time.Minute, func(p model.AgentPoll) bool { return p.Version == "9.0.2" && p.UpdateError == "" })
	wait("end of the trial", 3*time.Minute, func(model.AgentPoll) bool {
		left, _ := filepath.Glob(filepath.Join(filepath.Dir(agent.BinaryPath), "pk95patch-agent*"))
		return len(left) == 1
	})
}
