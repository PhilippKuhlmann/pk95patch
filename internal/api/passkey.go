package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"pk95patch/internal/store"
	"pk95patch/internal/webauthn"
)

// Passkeys: sign in with fingerprint, face or PIN instead of the password (which stays valid).
// The browser finds the account itself (discoverable credentials), so the login page never asks
// for or reveals user names. Adding a passkey needs the password: a stolen session must not be
// able to create permanent access.

const maxPasskeys = 20

// b64 is binary data as base64url without padding (as in the WebAuthn JSON forms).
type b64 []byte

func (b *b64) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	v, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	*b = v
	return err
}

func (b b64) MarshalJSON() ([]byte, error) {
	return json.Marshal(base64.RawURLEncoding.EncodeToString(b))
}

// userHandle identifies the account inside the passkey (no personal data).
func userHandle(id int64) []byte { return []byte("pk95patch-" + strconv.FormatInt(id, 10)) }

func regPurpose(id int64) string { return "register:" + strconv.FormatInt(id, 10) }

const loginPurpose = "login"

func (s *Server) listPasskeys(w http.ResponseWriter, r *http.Request) {
	list, err := s.C.St.Passkeys(currentUser(r).ID)
	if err != nil {
		internalErr(w, "passkeys", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"passkeys": list})
}

func passkeyName(name string) (string, string) {
	name = strings.TrimSpace(name)
	if n := len([]rune(name)); n == 0 || n > 60 {
		return name, "1 bis 60 Zeichen."
	}
	return name, ""
}

// beginPasskey checks the password and returns the options for navigator.credentials.create.
func (s *Server) beginPasskey(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name, Password string }
	if !decode(w, r, &req) {
		return
	}
	u := currentUser(r)
	if _, m := passkeyName(req.Name); m != "" {
		fieldErrs(w, map[string]string{"name": m})
		return
	}
	done := s.attempt(s.clientIP(r), acctKey(u.Username))
	if done == nil {
		writeErr(w, http.StatusTooManyRequests, tooMany)
		return
	}
	if !checkPassword(u.Hash, req.Password) {
		fieldErrs(w, map[string]string{"password": "Passwort stimmt nicht."})
		return
	}
	done(true)
	list, err := s.C.St.Passkeys(u.ID)
	if err != nil {
		internalErr(w, "passkeys", err)
		return
	}
	if len(list) >= maxPasskeys {
		writeErr(w, http.StatusConflict, "Höchstens 20 Passkeys – bitte erst einen entfernen.")
		return
	}
	exclude := []b64{}
	for _, p := range list {
		exclude = append(exclude, p.CredID)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"challenge": s.challenges.New(regPurpose(u.ID), time.Now()), "timeout": webauthn.ChallengeTTL.Milliseconds(),
		"user_id": b64(userHandle(u.ID)), "user": u.Username, "algorithms": webauthn.Algorithms, "exclude": exclude,
	})
}

// addPasskey stores the passkey the browser made.
func (s *Server) addPasskey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		ClientData  b64    `json:"client_data"`
		Attestation b64    `json:"attestation"`
	}
	if !decode(w, r, &req) {
		return
	}
	name, m := passkeyName(req.Name)
	if m != "" {
		fieldErrs(w, map[string]string{"name": m})
		return
	}
	u := currentUser(r)
	cred, challenge, err := webauthn.Register(req.ClientData, req.Attestation)
	if err == nil && !sameOrigin(r, cred.Origin) {
		err = errors.New("origin does not match the request")
	}
	if err != nil {
		log.Printf("passkey registration: %v", err)
		writeErr(w, http.StatusBadRequest, "Der Passkey wurde nicht angenommen. Details stehen im Protokoll des Servers.")
		return
	}
	if !s.challenges.Use(regPurpose(u.ID), challenge, time.Now()) {
		writeErr(w, http.StatusBadRequest, "Die Anfrage ist abgelaufen – bitte noch einmal versuchen.")
		return
	}
	if _, err := s.C.St.PasskeyByCred(cred.ID); err == nil {
		writeErr(w, http.StatusConflict, "Dieser Passkey ist schon eingerichtet.")
		return
	}
	if err := s.C.St.AddPasskey(store.Passkey{UserID: u.ID, CredID: cred.ID, PublicKey: cred.PublicKey, SignCount: cred.SignCount, Origin: cred.Origin, Name: name}); err != nil {
		internalErr(w, "passkey", err)
		return
	}
	s.C.Event("info", "System", "Passkey hinzugefügt", "„"+name+"“ für das Konto „"+u.Username+"“ ("+cred.Origin+").")
	ok(w)
}

// deletePasskey also ends the other sessions: the device with the passkey may be lost.
func (s *Server) deletePasskey(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	p, err := s.C.St.DeletePasskey(u.ID, id)
	if err != nil {
		fail(w, err)
		return
	}
	c, _ := r.Cookie(cookieName)
	if err := s.C.St.EndOtherSessions(u.ID, c.Value); err != nil {
		internalErr(w, "passkey", err)
		return
	}
	s.C.Event("info", "System", "Passkey entfernt", "„"+p.Name+"“ vom Konto „"+u.Username+"“.")
	ok(w)
}

// beginPasskeyLogin returns a challenge for navigator.credentials.get.
func (s *Server) beginPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"challenge": s.challenges.New(loginPurpose, time.Now()), "timeout": webauthn.ChallengeTTL.Milliseconds()})
}

func (s *Server) passkeyLogin(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if s.limited(ip) {
		writeErr(w, http.StatusTooManyRequests, tooMany)
		return
	}
	var req struct {
		ID         b64 `json:"id"`
		ClientData b64 `json:"client_data"`
		AuthData   b64 `json:"auth_data"`
		Signature  b64 `json:"signature"`
		UserHandle b64 `json:"user_handle"`
	}
	if !decode(w, r, &req) {
		return
	}
	deny := func(reason, msg string) {
		log.Printf("passkey login from %s: %s", ip, reason)
		s.failed(ip)
		writeErr(w, http.StatusUnauthorized, msg)
	}
	const refused = "Anmeldung mit Passkey nicht möglich. Bitte mit Passwort anmelden."
	p, err := s.C.St.PasskeyByCred(req.ID)
	if errors.Is(err, store.ErrNotFound) {
		deny("unknown passkey", "Dieser Passkey ist hier nicht (mehr) eingerichtet. Bitte mit Passwort anmelden.")
		return
	}
	if err != nil {
		internalErr(w, "passkey login", err)
		return
	}
	if len(req.UserHandle) > 0 && string(req.UserHandle) != string(userHandle(p.UserID)) {
		deny("passkey of another account", refused)
		return
	}
	cred := webauthn.Credential{ID: p.CredID, PublicKey: p.PublicKey, SignCount: p.SignCount, Origin: p.Origin}
	challenge, count, err := cred.Verify(req.ClientData, req.AuthData, req.Signature)
	if errors.Is(err, webauthn.ErrCloned) {
		s.C.Event("warning", "System", "Passkey abgelehnt", "Der Zähler von „"+p.Name+"“ ist nicht gestiegen – der Schlüssel könnte kopiert worden sein. Im Zweifel entfernen und neu anlegen.")
	}
	if err == nil && !sameOrigin(r, p.Origin) {
		err = errors.New("origin does not match the request")
	}
	if err != nil {
		deny(err.Error(), refused)
		return
	}
	if !s.challenges.Use(loginPurpose, challenge, time.Now()) {
		deny("challenge expired or used", "Die Anfrage ist abgelaufen – bitte noch einmal versuchen.")
		return
	}
	u, err := s.C.St.UserByID(p.UserID)
	if err == nil {
		err = s.C.St.PasskeyUsed(p, count)
	}
	if errors.Is(err, store.ErrNotFound) {
		deny("passkey removed or used at the same time", refused)
		return
	}
	if err == nil {
		err = s.startSession(w, r, u.ID)
	}
	if err != nil {
		internalErr(w, "passkey login", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u.Username})
}

// sameOrigin: the Origin header, when the browser sent one, is the origin the passkey answer was
// made for.
func sameOrigin(r *http.Request, origin string) bool {
	h := r.Header.Get("Origin")
	if h == "" {
		return true
	}
	a, err1 := url.Parse(h)
	b, err2 := url.Parse(origin)
	return err1 == nil && err2 == nil && a.Scheme == b.Scheme && strings.EqualFold(a.Host, b.Host)
}
