package app

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Files the user put there are never replaced, also when only one of them has the right name.
func TestCertKeepsUserFiles(t *testing.T) {
	for _, name := range []string{"key.pem", "cert.pem"} {
		d := t.TempDir()
		p := filepath.Join(d, name)
		if err := os.WriteFile(p, []byte("my own"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadOrCreateCert(d, ""); err == nil {
			t.Errorf("lone %s: no error", name)
		}
		if b, _ := os.ReadFile(p); string(b) != "my own" {
			t.Errorf("%s was overwritten", name)
		}
	}
}

// Only a certificate of the user's own that this system does not trust is worth a warning.
func TestCertInfoOwn(t *testing.T) {
	d := t.TempDir()
	for range 2 { // created, then loaded
		c, err := loadOrCreateCert(d, "patch.example")
		if err != nil {
			t.Fatal(err)
		}
		if i := certInfo(c); !i.own || i.trusted {
			t.Errorf("self-signed: %+v", i)
		}
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "patch.example", Organization: []string{"Muster GmbH"}}, NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	if i := certInfo(tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}); i.own || i.trusted {
		t.Errorf("custom: %+v", i)
	}
}
