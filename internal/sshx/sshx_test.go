package sshx

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"os/exec"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// testServer runs an SSH server on 127.0.0.1 that executes "sh -s" requests locally.
// It accepts only the public key allowed.
func testServer(t *testing.T, allowed ssh.PublicKey) (addr string, port int, hostKey ssh.PublicKey) {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		if allowed != nil && string(k.Marshal()) == string(allowed.Marshal()) {
			return nil, nil
		}
		return nil, errors.New("denied")
	}}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go serveConn(c, cfg)
		}
	}()
	return "127.0.0.1", ln.Addr().(*net.TCPAddr).Port, signer.PublicKey()
}

func serveConn(c net.Conn, cfg *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(c, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		ch, creqs, err := nc.Accept()
		if err != nil {
			continue
		}
		go func() {
			defer ch.Close()
			for req := range creqs {
				if req.Type != "exec" {
					_ = req.Reply(false, nil)
					continue
				}
				_ = req.Reply(true, nil)
				n := binary.BigEndian.Uint32(req.Payload[:4])
				fields := strings.Fields(string(req.Payload[4 : 4+n]))
				cmd := exec.Command(fields[0], fields[1:]...)
				cmd.Stdin, cmd.Stdout, cmd.Stderr = ch, ch, ch.Stderr()
				code := 0
				if err := cmd.Run(); err != nil {
					var ee *exec.ExitError
					if errors.As(err, &ee) {
						code = ee.ExitCode()
					} else {
						code = 127
					}
				}
				status := make([]byte, 4)
				binary.BigEndian.PutUint32(status, uint32(code))
				_, _ = ch.SendRequest("exit-status", false, status)
				return
			}
		}()
	}
}

func TestRun(t *testing.T) {
	keys, err := LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(keys.Public, "ssh-ed25519 ") || !strings.HasSuffix(keys.Public, " pk95patch") {
		t.Errorf("public key line = %q", keys.Public)
	}
	addr, port, hk := testServer(t, keys.Signer.PublicKey())
	ctx := context.Background()
	target := Target{Address: addr, Port: port, User: "root"}

	// first contact: trust on first use, the key is reported
	res, err := Run(ctx, keys, target, "echo hello; echo oops >&2", 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(res.Stdout) != "hello" || strings.TrimSpace(res.Stderr) != "oops" || res.Exit != 0 {
		t.Errorf("res = %+v", res)
	}
	if !sameKey(res.HostKey, keyLine(hk)) || Fingerprint(res.HostKey) != ssh.FingerprintSHA256(hk) {
		t.Errorf("host key = %q", res.HostKey)
	}

	// pinned and matching; exit codes come through
	target.HostKey = res.HostKey
	res, err = Run(ctx, keys, target, "exit 7", 10*time.Second)
	if err != nil || res.Exit != 7 {
		t.Errorf("exit: %+v %v", res, err)
	}

	// pinned but different: refused
	_, _, other := testServer(t, nil)
	target.HostKey = keyLine(other)
	_, err = Run(ctx, keys, target, "echo no", 10*time.Second)
	var hke *HostKeyError
	if !errors.As(err, &hke) || !strings.Contains(err.Error(), "Host-Schlüssel hat sich geändert") {
		t.Errorf("changed key: %v", err)
	}

	// a key the server does not know
	otherKeys, _ := LoadOrCreate(t.TempDir())
	_, err = Run(ctx, otherKeys, Target{Address: addr, Port: port}, "true", 10*time.Second)
	if err == nil || !strings.Contains(err.Error(), "authorized_keys") {
		t.Errorf("unknown key: %v", err)
	}

	// timeout
	target.HostKey = ""
	start := time.Now()
	_, err = Run(ctx, keys, target, "sleep 5", time.Second)
	if err == nil || time.Since(start) > 4*time.Second {
		t.Errorf("timeout: %v after %v", err, time.Since(start))
	}

	// nothing listening
	_, err = Run(ctx, keys, Target{Address: "127.0.0.1", Port: freePort(t)}, "true", 5*time.Second)
	if err == nil || !strings.Contains(err.Error(), "Verbindung zu") {
		t.Errorf("refused: %v", err)
	}
}

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return p
}

func TestLoadKeepsKey(t *testing.T) {
	dir := t.TempDir()
	a, _ := LoadOrCreate(dir)
	b, err := LoadOrCreate(dir)
	if err != nil || a.Public != b.Public {
		t.Errorf("key changed: %v", err)
	}
}
