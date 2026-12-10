package webauthn_test

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"pk95patch/internal/webauthn"
	"pk95patch/internal/webauthn/webauthntest"
)

const origin = "https://patch.example.de"

func TestRegisterAndVerify(t *testing.T) {
	for _, alg := range webauthn.Algorithms {
		a := webauthntest.New(alg, origin)
		cred, ch, err := webauthn.Register(a.Create("c1"))
		if err != nil || ch != "c1" || !bytes.Equal(cred.ID, a.ID) || cred.Origin != origin {
			t.Fatalf("alg %d: register %+v %q %v", alg, cred, ch, err)
		}
		if ch, _, err := cred.Verify(a.Get("c2")); err != nil || ch != "c2" {
			t.Errorf("alg %d: verify %q %v", alg, ch, err)
		}
		client, data, sig := a.Get("c3")
		sig[len(sig)-1] ^= 1
		if _, _, err := cred.Verify(client, data, sig); err == nil {
			t.Errorf("alg %d: changed signature accepted", alg)
		}
		client, _, sig = a.Get("c3")
		if _, _, err := cred.Verify(bytes.Replace(client, []byte("c3"), []byte("c4"), 1), data, sig); err == nil {
			t.Errorf("alg %d: changed challenge accepted", alg)
		}
		if _, _, err := cred.Verify(webauthntest.New(alg, origin).Get("c5")); err == nil {
			t.Errorf("alg %d: another key accepted", alg)
		}
	}
}

func TestRefused(t *testing.T) {
	cases := map[string]func(a *webauthntest.Authenticator){
		"another site": func(a *webauthntest.Authenticator) { a.Origin = "https://evil.example" },
		"subdomain, same rp id": func(a *webauthntest.Authenticator) {
			a.Origin, a.RPID = "https://x.patch.example.de", "patch.example.de"
		},
		"parent domain rp id":  func(a *webauthntest.Authenticator) { a.RPID = "example.de" },
		"another port":         func(a *webauthntest.Authenticator) { a.Origin = origin + ":8443" },
		"no user verification": func(a *webauthntest.Authenticator) { a.Flags = 0x01 },
		"user not present":     func(a *webauthntest.Authenticator) { a.Flags = 0x04 },
	}
	for name, change := range cases {
		a := webauthntest.New(-7, origin)
		cred, _, err := webauthn.Register(a.Create("c"))
		if err != nil {
			t.Fatal(err)
		}
		change(a)
		if _, _, err := cred.Verify(a.Get("c")); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for _, o := range []string{"http://patch.example.de", "https://10.0.0.1", "https://[::1]", "https://patch.example.de/x", "null", ""} {
		if _, _, err := webauthn.Register(webauthntest.New(-7, o).Create("c")); err == nil {
			t.Errorf("registration on %q accepted", o)
		}
	}
	if _, _, err := webauthn.Register(webauthntest.New(-7, "http://localhost:18098").Create("c")); err != nil {
		t.Errorf("localhost: %v", err)
	}
	// the answers of registration and sign-in are not interchangeable
	a := webauthntest.New(-7, origin)
	_, att := a.Create("c")
	if _, _, err := webauthn.Register(a.Client("webauthn.get", "c"), att); err == nil {
		t.Error("sign-in client data accepted for a registration")
	}
}

func TestSignCounter(t *testing.T) {
	a := webauthntest.New(-7, origin)
	a.Count = 5
	cred, _, _ := webauthn.Register(a.Create("c"))
	if _, _, err := cred.Verify(a.Get("c")); !errors.Is(err, webauthn.ErrCloned) {
		t.Errorf("same counter: %v", err)
	}
	a.Count = 6
	if _, n, err := cred.Verify(a.Get("c")); err != nil || n != 6 {
		t.Errorf("counter 6: %d %v", n, err)
	}
	a.Count = 0
	if _, _, err := cred.Verify(a.Get("c")); !errors.Is(err, webauthn.ErrCloned) {
		t.Errorf("counter reset: %v", err)
	}
}

func TestChallenges(t *testing.T) {
	c, now := webauthn.NewChallenges(), time.Now()
	ch := c.New("login", now)
	if c.Use("register:1", ch, now) {
		t.Error("accepted for another purpose")
	}
	if c.Use("login", ch, now.Add(webauthn.ChallengeTTL+time.Second)) {
		t.Error("expired challenge accepted")
	}
	if webauthn.NewChallenges().Use("login", ch, now) {
		t.Error("accepted with another key")
	}
	if !c.Use("login", ch, now) {
		t.Error("valid challenge refused")
	}
	if c.Use("login", ch, now) {
		t.Error("used twice")
	}
	if c.Use("login", "", now) || c.Use("login", "AAAA", now) {
		t.Error("garbage accepted")
	}
}

// Broken input must give an error, never a panic.
func FuzzRegister(f *testing.F) {
	for _, alg := range webauthn.Algorithms {
		_, att := webauthntest.New(alg, origin).Create("c")
		f.Add(att)
	}
	client := webauthntest.New(-7, origin).Client("webauthn.create", "c")
	f.Fuzz(func(t *testing.T, att []byte) { _, _, _ = webauthn.Register(client, att) })
}
