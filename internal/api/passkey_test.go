package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pk95patch/internal/webauthn/webauthntest"
)

func body(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func answer(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	m := map[string]any{}
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	return m
}

func TestPasskeys(t *testing.T) {
	s, c := newServer(t)
	const pw, origin = "0123456789ab", "https://patch.example.de"
	hash, _ := hashPassword(pw)
	if _, err := c.St.CreateUser("admin", hash); err != nil {
		t.Fatal(err)
	}
	session := func(w *httptest.ResponseRecorder) map[string]string {
		t.Helper()
		if w.Code != http.StatusOK || len(w.Result().Cookies()) == 0 {
			t.Fatalf("no session: %d %s", w.Code, w.Body)
		}
		ck := w.Result().Cookies()[0]
		return map[string]string{"Cookie": ck.Name + "=" + ck.Value, "X-PK95": "1", "Origin": origin}
	}
	auth := session(do(t, s, "POST", "/api/login", `{"username":"admin","password":"`+pw+`"}`, page))
	if answer(t, do(t, s, "GET", "/api/session", "", nil))["passkeys"] != false {
		t.Error("passkeys offered although there are none")
	}

	// registration: needs the password, the challenge works once
	if w := do(t, s, "POST", "/api/account/passkeys/begin", `{"name":"Mac","password":"wrong"}`, auth); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("wrong password: %d", w.Code)
	}
	begin := func() string {
		t.Helper()
		return answer(t, do(t, s, "POST", "/api/account/passkeys/begin", `{"name":"Mac","password":"`+pw+`"}`, auth))["challenge"].(string)
	}
	add := func(a *webauthntest.Authenticator, challenge string, hdr map[string]string) int {
		client, att := a.Create(challenge)
		return do(t, s, "POST", "/api/account/passkeys", body(t, map[string]any{"name": "Mac", "client_data": b64(client), "attestation": b64(att)}), hdr).Code
	}
	key := webauthntest.New(-7, origin)
	ch := begin()
	if code := add(webauthntest.New(-7, "https://evil.example"), ch, auth); code != http.StatusBadRequest {
		t.Errorf("registration for another site: %d", code)
	}
	if code := add(key, ch, auth); code != http.StatusOK {
		t.Fatalf("registration: %d", code)
	}
	if code := add(webauthntest.New(-7, origin), ch, auth); code != http.StatusBadRequest {
		t.Errorf("challenge used twice: %d", code)
	}
	loginChallenge := func() string {
		return answer(t, do(t, s, "POST", "/api/login/passkey/begin", "{}", page))["challenge"].(string)
	}
	if code := add(webauthntest.New(-7, origin), loginChallenge(), auth); code != http.StatusBadRequest {
		t.Errorf("registration with a login challenge (no password): %d", code)
	}
	if code := add(key, begin(), auth); code != http.StatusConflict {
		t.Errorf("same passkey twice: %d", code)
	}
	if answer(t, do(t, s, "GET", "/api/session", "", nil))["passkeys"] != true {
		t.Error("passkeys not offered")
	}

	// sign-in
	login := func(a *webauthntest.Authenticator, challenge, handle string) *httptest.ResponseRecorder {
		client, data, sig := a.Get(challenge)
		return do(t, s, "POST", "/api/login/passkey", body(t, map[string]any{"id": b64(a.ID), "client_data": b64(client), "auth_data": b64(data),
			"signature": b64(sig), "user_handle": b64(handle)}), map[string]string{"Origin": origin, "X-PK95": "1"})
	}
	ch = loginChallenge()
	other := session(login(key, ch, "pk95patch-1"))
	if w := do(t, s, "GET", "/api/hosts", "", other); w.Code != http.StatusOK {
		t.Errorf("session of the passkey: %d", w.Code)
	}
	denied := map[string]*httptest.ResponseRecorder{
		"replay":            login(key, ch, "pk95patch-1"),
		"made-up challenge": login(key, base64.RawURLEncoding.EncodeToString(make([]byte, 56)), ""),
		"other account":     login(key, loginChallenge(), "pk95patch-2"),
		"unknown passkey":   login(webauthntest.New(-7, origin), loginChallenge(), ""),
	}
	forged := webauthntest.New(-7, origin)
	forged.ID = key.ID
	denied["forged key"] = login(forged, loginChallenge(), "")
	for name, w := range denied {
		if w.Code != http.StatusUnauthorized || len(w.Result().Cookies()) > 0 {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}

	// list and remove; removing signs other devices out
	w := do(t, s, "GET", "/api/account/passkeys", "", auth)
	if !strings.Contains(w.Body.String(), `"name":"Mac"`) || !strings.Contains(w.Body.String(), `"last_used"`) || strings.Contains(w.Body.String(), "ublic") {
		t.Errorf("list: %s", w.Body)
	}
	if w := do(t, s, "DELETE", "/api/account/passkeys/1", "", auth); w.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if w := do(t, s, "GET", "/api/hosts", "", other); w.Code != http.StatusUnauthorized {
		t.Errorf("other session still valid: %d", w.Code)
	}
	if w := do(t, s, "GET", "/api/hosts", "", auth); w.Code != http.StatusOK {
		t.Errorf("own session ended: %d", w.Code)
	}
	if w := login(key, loginChallenge(), ""); w.Code != http.StatusUnauthorized {
		t.Errorf("removed passkey: %d", w.Code)
	}
}
