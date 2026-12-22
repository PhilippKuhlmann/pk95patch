package agent

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"pk95patch/internal/agentdist"
	"pk95patch/internal/model"
	"pk95patch/internal/selfupdate"
)

func TestHandle(t *testing.T) {
	var mu sync.Mutex
	var results []model.AgentResult
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var res model.AgentResult
		_ = json.NewDecoder(r.Body).Decode(&res)
		mu.Lock()
		results = append(results, res)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	a, err := New(Config{Server: srv.URL, Token: "tok"}, slog.New(slog.NewTextHandler(new(strings.Builder), nil)))
	if err != nil {
		t.Fatal(err)
	}
	var ran []string
	a.Exec = func(_ context.Context, script string, _ io.Writer) (string, string, int, error) {
		ran = append(ran, script)
		return "\n@@end\n", "log", 0, nil
	}
	// a manipulated job (shell code in a package name) is refused without running anything
	a.handle(context.Background(), model.AgentJob{ID: 1, Kind: model.JobUpgrade, Params: model.JobParams{Mode: model.ModePackages, Packages: []string{"x; rm -rf /"}}})
	a.handle(context.Background(), model.AgentJob{ID: 2, Kind: "shell", Params: model.JobParams{}})
	a.handle(context.Background(), model.AgentJob{ID: 3, Kind: model.JobScan, Timeout: 60})
	if len(ran) != 1 || !strings.Contains(ran[0], "pk_installed") {
		t.Fatalf("ran %d scripts", len(ran))
	}
	if len(results) != 3 || results[0].Exit != -1 || !strings.Contains(results[0].Error, "lehnt den Auftrag ab") ||
		results[1].Exit != -1 || results[2].Output != "\n@@end\n" || results[2].Log != "log" {
		t.Errorf("results = %+v", results)
	}
}

func TestRunScript(t *testing.T) {
	out, errOut, exit, err := RunScript(context.Background(), "echo out; echo err >&2; exit 3", nil)
	if err != nil || out != "out\n" || errOut != "err\n" || exit != 3 {
		t.Errorf("%q %q %d %v", out, errOut, exit, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200e6)
	defer cancel()
	if _, _, _, err := RunScript(ctx, "sleep 5", nil); err == nil {
		t.Error("timeout not reported")
	}
}

func TestFingerprint(t *testing.T) {
	fp, err := NormalizeFingerprint("AB:CD:" + strings.Repeat("00:", 29) + "EF")
	if err != nil || len(fp) != 64 || fp[:4] != "abcd" {
		t.Errorf("%q %v", fp, err)
	}
	if _, err := NormalizeFingerprint("zz"); err == nil {
		t.Error("invalid fingerprint accepted")
	}
}

func TestSelfUpdate(t *testing.T) {
	good := []byte("#!/bin/sh\necho pk95patch-agent 9.9.9\n")
	broken := []byte("#!/bin/sh\nexit 1\n")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/agent/download/linux/good":
			_, _ = w.Write(good)
		case "/agent/download/linux/broken":
			_, _ = w.Write(broken)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	sum := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	pub, key, _ := ed25519.GenerateKey(nil)
	_, foreign, _ := ed25519.GenerateKey(nil)
	oldKeys, oldVersion := selfupdate.Keys, Version
	defer func() { selfupdate.Keys, Version = oldKeys, oldVersion }()
	selfupdate.Keys, Version = base64.StdEncoding.EncodeToString(pub), "9.0.0"
	// release describes a signed release with the content b for this platform
	release := func(k ed25519.PrivateKey, version, path string, b []byte) model.AgentUpdate {
		m := selfupdate.Manifest{Product: "pk95patch", Version: version, Released: 1, Files: map[string]selfupdate.File{}}
		for _, n := range append(selfupdate.AgentFiles(), selfupdate.ServerFile("linux", "amd64")) {
			m.Files[n] = selfupdate.File{SHA256: sum([]byte("another platform")), Size: 1}
		}
		m.Files[agentdist.FileName(runtime.GOOS, runtime.GOARCH)] = selfupdate.File{SHA256: sum(b), Size: int64(len(b))}
		raw, _ := json.Marshal(m)
		return model.AgentUpdate{Version: version, Path: path, SHA256: sum(b), Manifest: raw, Signature: []byte(selfupdate.Sign(k, raw))}
	}
	exe := filepath.Join(t.TempDir(), "pk95patch-agent")
	_ = os.WriteFile(exe, []byte("old"), 0o755)
	pin := sha256.Sum256(srv.Certificate().Raw)
	a, err := New(Config{Server: srv.URL, Token: "tok", Fingerprint: hex.EncodeToString(pin[:])}, slog.New(slog.NewTextHandler(new(strings.Builder), nil)))
	if err != nil {
		t.Fatal(err)
	}
	a.Exe = exe
	ctx := context.Background()
	check := func(name string, u model.AgentUpdate, wantErr bool, wantContent string) {
		t.Helper()
		err := a.SelfUpdate(ctx, u)
		if (err != nil) != wantErr {
			t.Errorf("%s: err = %v", name, err)
		}
		if b, _ := os.ReadFile(exe); string(b) != wantContent {
			t.Errorf("%s: program file = %q", name, b)
		}
		if _, err := os.Stat(exe + ".new"); err == nil {
			t.Errorf("%s: temporary file left", name)
		}
	}
	const pathGood = "/agent/download/linux/good"
	check("unsigned", model.AgentUpdate{Version: "9.9.9", Path: pathGood, SHA256: sum(good)}, true, "old")
	check("foreign key", release(foreign, "9.9.9", pathGood, good), true, "old")
	check("another file than signed", release(key, "9.9.9", pathGood, broken), true, "old")
	u := release(key, "9.9.9", pathGood, broken)
	u.SHA256 = sum(good) // what the server says about the file does not count
	check("checksum of the server", u, true, "old")
	u = release(key, "9.9.9", pathGood, good)
	u.Manifest = append(u.Manifest, ' ')
	check("changed description", u, true, "old")
	check("older release", release(key, "8.9.9", pathGood, good), true, "old")
	check("same release", release(key, "9.0.0", pathGood, good), true, "old")
	u = release(key, "8.9.9", pathGood, good)
	u.Version = "9.9.9"
	check("older release under a new name", u, true, "old")
	check("foreign path", release(key, "9.9.9", "/../etc/passwd", good), true, "old")
	check("does not start", release(key, "9.9.9", "/agent/download/linux/broken", broken), true, "old")
	check("missing", release(key, "9.9.9", "/agent/download/linux/none", good), true, "old")
	check("another version than offered", release(key, "9.9.8", pathGood, good), true, "old")
	// without a protected connection the agent installs nothing
	cfg := a.Cfg
	for _, c := range []Config{{Server: "http://patch.example.de"}, {Server: "https://patch.example.de", Insecure: true}, {Server: "http://127.0.0.1:8443"}, {Server: "http://localhost:8443"}} {
		a.Cfg = c
		check("unprotected", release(key, "9.9.9", pathGood, good), true, "old")
	}
	a.Cfg = cfg
	check("good", release(key, "9.9.9", pathGood, good), false, string(good))
	// the previous version stays for the way back
	if b, _ := os.ReadFile(oldExeName(exe)); string(b) != "old" {
		t.Errorf("previous version = %q", b)
	}
	if tr := readTrial(exe); tr == nil || tr.Version != "9.9.9" || tr.From != "9.0.0" || tr.Back != 0 {
		t.Errorf("trial = %+v", tr)
	}
}

// While a job runs, its log goes to the server every few seconds.
func TestProgress(t *testing.T) {
	var mu sync.Mutex
	var logs []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/agent/v1/progress" {
			var p model.AgentProgress
			_ = json.NewDecoder(r.Body).Decode(&p)
			mu.Lock()
			logs = append(logs, p.Log)
			mu.Unlock()
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	a, err := New(Config{Server: srv.URL, Token: "tok"}, slog.New(slog.NewTextHandler(new(strings.Builder), nil)))
	if err != nil {
		t.Fatal(err)
	}
	old := progressEvery
	progressEvery = 50 * time.Millisecond
	defer func() { progressEvery = old }()
	a.Exec = func(_ context.Context, _ string, live io.Writer) (string, string, int, error) {
		_, _ = io.WriteString(live, "Installiere: openssl\n")
		time.Sleep(300 * time.Millisecond)
		return "\n@@end\n", "Installiere: openssl\n", 0, nil
	}
	a.handle(context.Background(), model.AgentJob{ID: 7, Kind: model.JobScan, Timeout: 60})
	mu.Lock()
	defer mu.Unlock()
	if len(logs) != 1 || logs[0] != "Installiere: openssl\n" { // sent once: nothing changed afterwards
		t.Errorf("progress = %q", logs)
	}
	// RunScript passes stderr on while the script runs
	var live strings.Builder
	if _, _, _, err := RunScript(context.Background(), "echo a >&2; echo b >&2", &live); err != nil || live.String() != "a\nb\n" {
		t.Errorf("live = %q %v", live.String(), err)
	}
}
