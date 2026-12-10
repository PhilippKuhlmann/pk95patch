// Package webauthntest is a software authenticator for tests.
package webauthntest

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"math/big"
	"net/url"
)

// Authenticator holds one passkey. Change the fields to produce wrong answers.
type Authenticator struct {
	ID     []byte
	Key    crypto.Signer
	Origin string
	RPID   string // "" = host of Origin
	Flags  byte   // user present and verified by default
	Count  uint32
}

// New creates a passkey with the COSE algorithm alg (-7, -8 or -257).
func New(alg int, origin string) *Authenticator {
	a := &Authenticator{ID: make([]byte, 32), Origin: origin, Flags: 0x05}
	_, _ = rand.Read(a.ID)
	switch alg {
	case -7:
		a.Key, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case -8:
		_, a.Key, _ = ed25519.GenerateKey(rand.Reader)
	case -257:
		a.Key, _ = rsa.GenerateKey(rand.Reader, 2048)
	}
	return a
}

// Client returns the client data JSON a browser would build.
func (a *Authenticator) Client(typ, challenge string) []byte {
	b, _ := json.Marshal(map[string]any{"type": typ, "challenge": challenge, "origin": a.Origin, "crossOrigin": false})
	return b
}

func (a *Authenticator) authData(flags byte) []byte {
	id := a.RPID
	if id == "" {
		u, _ := url.Parse(a.Origin)
		id = u.Hostname()
	}
	h := sha256.Sum256([]byte(id))
	return binary.BigEndian.AppendUint32(append(h[:], flags), a.Count)
}

// Create answers navigator.credentials.create.
func (a *Authenticator) Create(challenge string) (client, attestation []byte) {
	data := append(a.authData(a.Flags|0x40), make([]byte, 16)...)
	data = binary.BigEndian.AppendUint16(data, uint16(len(a.ID)))
	data = append(append(data, a.ID...), a.cose()...)
	att := append([]byte{0xa3}, text("fmt")...)
	att = append(append(att, text("none")...), text("attStmt")...)
	att = append(append(att, 0xa0), text("authData")...)
	return a.Client("webauthn.create", challenge), append(att, byteString(data)...)
}

// Get answers navigator.credentials.get.
func (a *Authenticator) Get(challenge string) (client, data, sig []byte) {
	client, data = a.Client("webauthn.get", challenge), a.authData(a.Flags)
	h := sha256.Sum256(client)
	signed := append(append([]byte{}, data...), h[:]...)
	if _, ok := a.Key.(ed25519.PrivateKey); ok {
		sig, _ = a.Key.Sign(rand.Reader, signed, crypto.Hash(0))
		return client, data, sig
	}
	d := sha256.Sum256(signed)
	sig, _ = a.Key.Sign(rand.Reader, d[:], crypto.SHA256)
	return client, data, sig
}

func (a *Authenticator) cose() []byte {
	switch k := a.Key.Public().(type) {
	case *ecdsa.PublicKey:
		p, _ := k.Bytes() // 4, x, y
		out := []byte{0xa5, 0x01, 0x02, 0x03, 0x26, 0x20, 0x01, 0x21}
		out = append(append(out, byteString(p[1:33])...), 0x22)
		return append(out, byteString(p[33:])...)
	case ed25519.PublicKey:
		return append([]byte{0xa4, 0x01, 0x01, 0x03, 0x27, 0x20, 0x06, 0x21}, byteString(k)...)
	case *rsa.PublicKey:
		out := []byte{0xa4, 0x01, 0x03, 0x03, 0x39, 0x01, 0x00, 0x20}
		out = append(append(out, byteString(k.N.Bytes())...), 0x21)
		return append(out, byteString(big.NewInt(int64(k.E)).Bytes())...)
	}
	return nil
}

func text(s string) []byte { return append([]byte{0x60 | byte(len(s))}, s...) } // < 24 bytes

func byteString(b []byte) []byte {
	return append(binary.BigEndian.AppendUint16([]byte{0x59}, uint16(len(b))), b...)
}
