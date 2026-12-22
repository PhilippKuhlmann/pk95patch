package sshx

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// A host with several keys (one was added later) must present the kind that is pinned.
func TestPinnedKeyKind(t *testing.T) {
	keys, err := LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	signer := func(k any, err error) ssh.Signer {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		s, err := ssh.NewSignerFromKey(k)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	_, edKey, _ := ed25519.GenerateKey(rand.Reader)
	ed, ec, rs := signer(edKey, nil), signer(ecdsa.GenerateKey(elliptic.P256(), rand.Reader)), signer(rsa.GenerateKey(rand.Reader, 2048))
	run := func(pinned string, host ...ssh.Signer) (Result, error) {
		t.Helper()
		cfg := &ssh.ServerConfig{PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) { return nil, nil }}
		for _, s := range host {
			cfg.AddHostKey(s)
		}
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		go func() {
			if c, err := ln.Accept(); err == nil {
				serveConn(c, cfg)
			}
		}()
		return Run(context.Background(), keys, Target{Address: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, User: "root", HostKey: pinned}, "true", 10*time.Second)
	}
	for _, s := range []ssh.Signer{ed, ec, rs} {
		pin := keyLine(s.PublicKey())
		if res, err := run(pin, rs, ec, ed); err != nil || res.HostKey != pin {
			t.Errorf("%s: %v", s.PublicKey().Type(), err)
		}
	}
	// the pinned kind is gone: still a changed key, not some connection error
	var hke *HostKeyError
	if _, err := run(keyLine(ed.PublicKey()), ec); !errors.As(err, &hke) || !strings.HasPrefix(err.Error(), "Host-Schlüssel hat sich geändert") {
		t.Errorf("kind gone: %v", err)
	}
}
