package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pk95patch/internal/model"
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
	check("wrong checksum", model.AgentUpdate{Version: "9.9.9", Path: "/agent/download/linux/good", SHA256: sum(broken)}, true, "old")
	check("foreign path", model.AgentUpdate{Version: "9.9.9", Path: "/../etc/passwd", SHA256: sum(good)}, true, "old")
	check("does not start", model.AgentUpdate{Version: "9.9.9", Path: "/agent/download/linux/broken", SHA256: sum(broken)}, true, "old")
	check("missing", model.AgentUpdate{Version: "9.9.9", Path: "/agent/download/linux/none", SHA256: sum(good)}, true, "old")
	// without a protected connection the agent installs nothing
	cfg := a.Cfg
	for _, c := range []Config{{Server: "http://patch.example.de"}, {Server: "https://patch.example.de", Insecure: true}, {Server: "http://127.0.0.1:8443"}, {Server: "http://localhost:8443"}} {
		a.Cfg = c
		check("unprotected", model.AgentUpdate{Version: "9.9.9", Path: "/agent/download/linux/good", SHA256: sum(good)}, true, "old")
	}
	a.Cfg = cfg
	check("good", model.AgentUpdate{Version: "9.9.9", Path: "/agent/download/linux/good", SHA256: sum(good)}, false, string(good))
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
