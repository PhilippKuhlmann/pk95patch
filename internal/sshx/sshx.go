// Package sshx runs the host scripts over SSH. The server has one Ed25519 key pair (created on
// first start in the data directory); its public key goes into authorized_keys of the hosts.
// Host keys are trusted on first use and pinned afterwards.
package sshx

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// KeyFile is the private key in the data directory.
const KeyFile = "ssh_ed25519"

// Keys is the server's SSH identity.
type Keys struct {
	Signer ssh.Signer
	Public string // authorized_keys line
}

// LoadOrCreate reads the key from dir or creates it.
func LoadOrCreate(dir string) (*Keys, error) {
	path := filepath.Join(dir, KeyFile)
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		_, priv, gerr := ed25519.GenerateKey(rand.Reader)
		if gerr != nil {
			return nil, gerr
		}
		block, merr := ssh.MarshalPrivateKey(priv, "pk95patch")
		if merr != nil {
			return nil, merr
		}
		b = pem.EncodeToMemory(block)
		if werr := os.WriteFile(path, b, 0o600); werr != nil {
			return nil, werr
		}
	} else if err != nil {
		return nil, err
	}
	signer, err := ssh.ParsePrivateKey(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	pub := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))) + " pk95patch"
	return &Keys{Signer: signer, Public: pub}, nil
}

// Target is where to connect.
type Target struct {
	Address string
	Port    int
	User    string
	Sudo    bool
	HostKey string // pinned host key ("" = trust on first use)
	// Live (optional) also receives stderr while the script runs.
	Live io.Writer
}

// Result of a run.
type Result struct {
	Stdout  string
	Stderr  string
	Exit    int
	HostKey string // the host key the server presented (authorized_keys format)
}

// HostKeyError: the host presented a different key than the pinned one (Got "" = none of its kind).
type HostKeyError struct{ Want, Got string }

func (e *HostKeyError) Error() string {
	got := "erhalten " + Fingerprint(e.Got)
	if e.Got == "" {
		got = "der Client hat keinen Schlüssel dieser Art mehr"
	}
	return fmt.Sprintf("Host-Schlüssel hat sich geändert (erwartet %s, %s). Wenn der Client neu installiert wurde: in den Einstellungen des Clients den Schlüssel zurücksetzen.",
		Fingerprint(e.Want), got)
}

// hostKeyAlgos asks the host for the kind of key that is pinned: with several keys it may otherwise
// present another one than last time, which looks like a changed key. nil = the usual order (nothing
// pinned, or a host certificate).
func hostKeyAlgos(pinned string) []string {
	kind, _, _ := strings.Cut(strings.TrimSpace(pinned), " ")
	switch {
	case kind == "" || strings.Contains(kind, "-cert-"):
		return nil
	case kind == ssh.KeyAlgoRSA: // one key, several signatures; SHA-1 last, for old systems
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA}
	}
	return []string{kind}
}

// Fingerprint returns the SHA256 fingerprint of an authorized_keys line ("" on error).
func Fingerprint(line string) string {
	k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		return ""
	}
	return ssh.FingerprintSHA256(k)
}

func keyLine(k ssh.PublicKey) string { return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k))) }

// Limits of the captured output.
const (
	maxStdout = 32 << 20
	maxStderr = 2 << 20
)

// limited keeps at most n bytes and drops the rest.
type limited struct {
	buf bytes.Buffer
	n   int
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.n - l.buf.Len(); room > 0 {
		if len(p) > room {
			l.buf.Write(p[:room])
		} else {
			l.buf.Write(p)
		}
	}
	return len(p), nil
}

// Run executes script with "sh -s" (or "sudo -n sh -s") on the target.
func Run(ctx context.Context, keys *Keys, t Target, script string, timeout time.Duration) (Result, error) {
	var res Result
	if keys == nil {
		return res, errors.New("kein SSH-Schlüssel")
	}
	port := t.Port
	if port == 0 {
		port = 22
	}
	user := t.User
	if user == "" {
		user = "root"
	}
	addr := net.JoinHostPort(strings.Trim(t.Address, "[]"), strconv.Itoa(port))
	cfg := &ssh.ClientConfig{
		User:              user,
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(keys.Signer)},
		Timeout:           15 * time.Second,
		HostKeyAlgorithms: hostKeyAlgos(t.HostKey),
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			got := keyLine(key)
			res.HostKey = got
			if t.HostKey != "" && !sameKey(t.HostKey, got) {
				return &HostKeyError{Want: t.HostKey, Got: got}
			}
			return nil
		},
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	d := net.Dialer{Timeout: 15 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return res, fmt.Errorf("Verbindung zu %s fehlgeschlagen: %w", addr, err)
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second)) // handshake
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		conn.Close()
		var hk *HostKeyError
		if errors.As(err, &hk) {
			return res, hk
		}
		var neg *ssh.AlgorithmNegotiationError
		if t.HostKey != "" && errors.As(err, &neg) && neg.What == "host key" {
			return res, &HostKeyError{Want: t.HostKey}
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			return res, fmt.Errorf("Anmeldung als %s abgelehnt – ist der öffentliche Schlüssel von PK95 Patch in ~%s/.ssh/authorized_keys eingetragen?", user, user)
		}
		return res, fmt.Errorf("SSH-Verbindung zu %s: %w", addr, err)
	}
	_ = conn.SetDeadline(time.Time{})
	client := ssh.NewClient(c, chans, reqs)
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		return res, err
	}
	defer sess.Close()
	var out, errOut = &limited{n: maxStdout}, &limited{n: maxStderr}
	sess.Stdout, sess.Stderr = out, errOut
	if t.Live != nil {
		sess.Stderr = io.MultiWriter(errOut, t.Live)
	}
	sess.Stdin = strings.NewReader(script)
	cmd := "sh -s"
	if t.Sudo && user != "root" {
		cmd = "sudo -n sh -s"
	}
	err = sess.Run(cmd)
	res.Stdout, res.Stderr = out.buf.String(), errOut.buf.String()
	if ctx.Err() != nil {
		return res, fmt.Errorf("Zeitlimit überschritten (%s)", timeout)
	}
	var ee *ssh.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		res.Exit = ee.ExitStatus()
		if t.Sudo && res.Exit == 1 && strings.Contains(res.Stderr, "sudo:") {
			return res, fmt.Errorf("sudo verlangt ein Passwort – für %s „NOPASSWD“ in /etc/sudoers.d eintragen", user)
		}
	case errors.Is(err, io.EOF), strings.Contains(err.Error(), "exited without exit status"):
		res.Exit = -1 // e.g. the host went down for a reboot
	default:
		return res, err
	}
	return res, nil
}

func sameKey(a, b string) bool {
	fa, fb := strings.Fields(a), strings.Fields(b)
	return len(fa) >= 2 && len(fb) >= 2 && fa[0] == fb[0] && fa[1] == fb[1]
}

// ProbeScript checks access and root rights.
const ProbeScript = `id -un; id -u; uname -sr; . /etc/os-release 2>/dev/null && echo "$PRETTY_NAME"`
