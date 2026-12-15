package app

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The public demo speaks plain HTTP, needs no setup code, never touches the data directory and
// leaves nothing behind.
func TestPublicDemoRun(t *testing.T) {
	tmp, data := t.TempDir(), filepath.Join(t.TempDir(), "data")
	t.Setenv("TMPDIR", tmp)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, Config{Version: "test", Listen: addr, DataDir: data, PublicDemo: true, Instance: "Echter Kunde", HTTPRedirect: ":80"})
	}()
	var body string
	for range 200 {
		resp, err := http.Get("http://" + addr + "/api/session")
		if err == nil {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			body = string(b)
			break
		}
		select {
		case err := <-done:
			t.Fatal(err)
		case <-time.After(50 * time.Millisecond):
		}
	}
	for _, want := range []string{`"setup":false`, `"instance":"Muster GmbH"`, `"public_demo":{`} {
		if !strings.Contains(body, want) {
			t.Errorf("session without %s: %s", want, body)
		}
	}
	if _, err := os.Stat(data); !os.IsNotExist(err) {
		t.Errorf("the data directory was used: %v", err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
	if left, _ := os.ReadDir(tmp); len(left) > 0 {
		t.Errorf("left in the temporary directory: %v", left)
	}
}
