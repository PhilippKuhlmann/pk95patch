package store

import (
	"database/sql"
	"errors"
	"time"
)

// Passkey is a WebAuthn credential of an account. It works on the origin it was made on.
type Passkey struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"-"`
	CredID    []byte `json:"-"`
	PublicKey []byte `json:"-"`
	SignCount uint32 `json:"-"`
	Origin    string `json:"origin"`
	Name      string `json:"name"`
	Created   int64  `json:"created"`
	LastUsed  int64  `json:"last_used,omitempty"`
}

const passkeyCols = "id, user_id, cred_id, public_key, sign_count, origin, name, created, last_used"

func scanPasskey(scan func(...any) error) (Passkey, error) {
	var p Passkey
	err := scan(&p.ID, &p.UserID, &p.CredID, &p.PublicKey, &p.SignCount, &p.Origin, &p.Name, &p.Created, &p.LastUsed)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return p, err
}

// AddPasskey stores a new passkey.
func (s *Store) AddPasskey(p Passkey) error {
	_, err := s.db.Exec("INSERT INTO passkeys (user_id, cred_id, public_key, sign_count, origin, name, created) VALUES (?, ?, ?, ?, ?, ?, ?)",
		p.UserID, p.CredID, p.PublicKey, p.SignCount, p.Origin, p.Name, time.Now().Unix())
	return err
}

// Passkeys lists the passkeys of an account, oldest first.
func (s *Store) Passkeys(userID int64) ([]Passkey, error) {
	rows, err := s.db.Query("SELECT "+passkeyCols+" FROM passkeys WHERE user_id = ? ORDER BY id", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Passkey{}
	for rows.Next() {
		p, err := scanPasskey(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// HasPasskeys reports whether any account has a passkey.
func (s *Store) HasPasskeys() (bool, error) {
	var n int
	err := s.db.QueryRow("SELECT EXISTS (SELECT 1 FROM passkeys)").Scan(&n)
	return n == 1, err
}

// PasskeyByCred finds a passkey by its credential ID.
func (s *Store) PasskeyByCred(credID []byte) (Passkey, error) {
	return scanPasskey(s.db.QueryRow("SELECT "+passkeyCols+" FROM passkeys WHERE cred_id = ?", credID).Scan)
}

// PasskeyUsed stores the new signature counter after a sign-in. It fails with ErrNotFound when
// the passkey was removed or used at the same time (the counter is not the one read before).
func (s *Store) PasskeyUsed(p Passkey, count uint32) error {
	res, err := s.db.Exec("UPDATE passkeys SET sign_count = ?, last_used = ? WHERE id = ? AND sign_count = ?", count, time.Now().Unix(), p.ID, p.SignCount)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeletePasskey removes a passkey of an account and returns it.
func (s *Store) DeletePasskey(userID, id int64) (Passkey, error) {
	return scanPasskey(s.db.QueryRow("DELETE FROM passkeys WHERE id = ? AND user_id = ? RETURNING "+passkeyCols, id, userID).Scan)
}
