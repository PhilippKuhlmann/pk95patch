// Package webauthn checks passkeys (WebAuthn Level 2): registrations without attestation and
// sign-ins, with ES256, EdDSA and RS256 keys. A passkey replaces the password, so user
// verification (fingerprint, face, PIN) is always required.
package webauthn

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/url"
)

// Algorithms are the accepted COSE algorithms, in order of preference.
var Algorithms = []int{algES256, algEdDSA, algRS256}

const (
	algES256 = -7
	algEdDSA = -8
	algRS256 = -257

	flagPresent  = 0x01
	flagVerified = 0x04
	flagAttested = 0x40

	typeCreate = "webauthn.create"
	typeGet    = "webauthn.get"
)

// Credential is a registered passkey. It only works on the origin it was made on.
type Credential struct {
	ID        []byte
	PublicKey []byte // PKIX, DER
	SignCount uint32
	Origin    string // https://host[:port]
}

type clientData struct {
	Type        string `json:"type"`
	Challenge   string `json:"challenge"`
	Origin      string `json:"origin"`
	CrossOrigin bool   `json:"crossOrigin"`
}

func parseClient(raw []byte, typ string) (clientData, error) {
	var c clientData
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, errors.New("client data is not JSON")
	}
	if c.Type != typ {
		return c, fmt.Errorf("client data type %q, want %q", c.Type, typ)
	}
	if c.CrossOrigin {
		return c, errors.New("cross-origin request")
	}
	return c, nil
}

// rpID is the relying party ID of an origin: its host name. Browsers only offer passkeys on
// HTTPS (or localhost) and never on IP addresses.
func rpID(origin string) (string, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.User != nil || u.Scheme+"://"+u.Host != origin {
		return "", fmt.Errorf("invalid origin %q", origin)
	}
	host := u.Hostname()
	if host == "" || net.ParseIP(host) != nil || u.Scheme != "https" && !(u.Scheme == "http" && host == "localhost") {
		return "", fmt.Errorf("origin %q cannot use passkeys", origin)
	}
	return host, nil
}

// checkAuthData checks the fixed part of the authenticator data for an origin.
func checkAuthData(data []byte, origin string) (flags byte, count uint32, err error) {
	id, err := rpID(origin)
	if err != nil {
		return 0, 0, err
	}
	if len(data) < 37 {
		return 0, 0, errors.New("authenticator data too short")
	}
	want := sha256.Sum256([]byte(id))
	if subtle.ConstantTimeCompare(data[:32], want[:]) != 1 {
		return 0, 0, errors.New("authenticator data is for another site")
	}
	flags = data[32]
	if flags&flagPresent == 0 || flags&flagVerified == 0 {
		return 0, 0, errors.New("user not verified")
	}
	return flags, binary.BigEndian.Uint32(data[33:37]), nil
}

// Register reads the answer of navigator.credentials.create. The caller must check the returned
// challenge. The attestation statement is ignored: which device made the key does not matter,
// the signed-in user vouches for it.
func Register(client, attestation []byte) (Credential, string, error) {
	var cred Credential
	c, err := parseClient(client, typeCreate)
	if err != nil {
		return cred, "", err
	}
	v, rest, err := decodeCBOR(attestation)
	if err != nil || len(rest) > 0 {
		return cred, "", errors.New("attestation object is not valid CBOR")
	}
	obj, _ := v.(map[any]any)
	data, _ := obj["authData"].([]byte)
	flags, count, err := checkAuthData(data, c.Origin)
	if err != nil {
		return cred, "", err
	}
	// 16 bytes AAGUID, 2 bytes length, the credential ID, the COSE key (then extensions)
	if flags&flagAttested == 0 || len(data) < 55 {
		return cred, "", errors.New("no credential in the authenticator data")
	}
	n := int(binary.BigEndian.Uint16(data[53:55]))
	if n == 0 || n > 1023 || len(data) < 55+n {
		return cred, "", errors.New("invalid credential ID")
	}
	k, _, err := decodeCBOR(data[55+n:])
	if err != nil {
		return cred, "", errors.New("credential key is not valid CBOR")
	}
	key, _ := k.(map[any]any)
	pub, err := coseKey(key)
	if err != nil {
		return cred, "", err
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return cred, "", err
	}
	return Credential{ID: bytes.Clone(data[55 : 55+n]), PublicKey: der, SignCount: count, Origin: c.Origin}, c.Challenge, nil
}

// Verify checks the answer of navigator.credentials.get for this passkey and returns the
// challenge (to be checked by the caller) and the new signature counter.
func (cred Credential) Verify(client, data, sig []byte) (string, uint32, error) {
	c, err := parseClient(client, typeGet)
	if err != nil {
		return "", 0, err
	}
	if c.Origin != cred.Origin {
		return "", 0, fmt.Errorf("origin %q, the passkey belongs to %q", c.Origin, cred.Origin)
	}
	_, count, err := checkAuthData(data, c.Origin)
	if err != nil {
		return "", 0, err
	}
	pub, err := x509.ParsePKIXPublicKey(cred.PublicKey)
	if err != nil {
		return "", 0, err
	}
	ch := sha256.Sum256(client)
	signed := append(bytes.Clone(data), ch[:]...)
	digest := sha256.Sum256(signed)
	valid := false
	switch k := pub.(type) {
	case *ecdsa.PublicKey:
		valid = ecdsa.VerifyASN1(k, digest[:], sig)
	case ed25519.PublicKey:
		valid = ed25519.Verify(k, signed, sig)
	case *rsa.PublicKey:
		valid = rsa.VerifyPKCS1v15(k, crypto.SHA256, digest[:], sig) == nil
	}
	if !valid {
		return "", 0, errors.New("signature does not match")
	}
	// Synced passkeys always report 0; a counter that does not grow means a copied key.
	if (count > 0 || cred.SignCount > 0) && count <= cred.SignCount {
		return "", 0, ErrCloned
	}
	return c.Challenge, count, nil
}

// ErrCloned: the signature is valid, but the counter went backwards.
var ErrCloned = errors.New("signature counter did not grow")

// coseKey converts a COSE key (RFC 9053) into a public key.
func coseKey(m map[any]any) (any, error) {
	num := func(k int64) int64 { v, _ := m[k].(int64); return v }
	raw := func(k int64) []byte { v, _ := m[k].([]byte); return v }
	switch kty, alg := num(1), num(3); {
	case kty == 2 && alg == algES256 && num(-1) == 1:
		x, y := raw(-2), raw(-3)
		if len(x) != 32 || len(y) != 32 {
			return nil, errors.New("invalid P-256 key")
		}
		return ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
	case kty == 1 && alg == algEdDSA && num(-1) == 6:
		if len(raw(-2)) != ed25519.PublicKeySize {
			return nil, errors.New("invalid Ed25519 key")
		}
		return ed25519.PublicKey(raw(-2)), nil
	case kty == 3 && alg == algRS256:
		n, e := new(big.Int).SetBytes(raw(-1)), new(big.Int).SetBytes(raw(-2))
		if n.BitLen() < 2048 || n.BitLen() > 8192 || e.BitLen() > 31 || e.Int64() < 3 || e.Bit(0) == 0 {
			return nil, errors.New("invalid RSA key")
		}
		return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil
	default:
		return nil, fmt.Errorf("unsupported key (type %d, algorithm %d)", kty, alg)
	}
}
