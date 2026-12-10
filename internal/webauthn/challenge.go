package webauthn

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"sync"
	"time"
)

// ChallengeTTL is how long the user may take to confirm.
const ChallengeTTL = 5 * time.Minute

// Challenges issues challenges without storing them (anyone may ask for one on the login page):
// random bytes and the expiry, authenticated with a key of this process. Only used ones are
// remembered until they expire.
type Challenges struct {
	key  []byte
	mu   sync.Mutex
	used map[string]time.Time
}

// NewChallenges creates the issuer with a fresh key.
func NewChallenges() *Challenges {
	c := &Challenges{key: make([]byte, 32), used: map[string]time.Time{}}
	_, _ = rand.Read(c.key)
	return c
}

func (c *Challenges) mac(purpose string, head []byte) []byte {
	m := hmac.New(sha256.New, c.key)
	m.Write(head)
	m.Write([]byte(purpose))
	return m.Sum(nil)
}

// New returns a challenge (base64url) for a purpose, e.g. "login".
func (c *Challenges) New(purpose string, now time.Time) string {
	head := make([]byte, 24)
	_, _ = rand.Read(head[:16])
	binary.BigEndian.PutUint64(head[16:], uint64(now.Add(ChallengeTTL).Unix()))
	return base64.RawURLEncoding.EncodeToString(append(head, c.mac(purpose, head)...))
}

// Use reports whether the challenge is ours, for this purpose, not expired and not used yet,
// and marks it as used. Call it after the signature was checked.
func (c *Challenges) Use(purpose, challenge string, now time.Time) bool {
	b, err := base64.RawURLEncoding.Strict().DecodeString(challenge)
	if err != nil || len(b) != 24+sha256.Size || !hmac.Equal(b[24:], c.mac(purpose, b[:24])) {
		return false
	}
	exp := time.Unix(int64(binary.BigEndian.Uint64(b[16:24])), 0)
	if !now.Before(exp) {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, t := range c.used {
		if !now.Before(t) {
			delete(c.used, k)
		}
	}
	id := string(b[:24]) // the decoded bytes: one challenge has one form
	if _, dup := c.used[id]; dup {
		return false
	}
	c.used[id] = exp
	return true
}
