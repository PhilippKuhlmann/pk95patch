// Package api serves the JSON API of the web UI, the agent endpoints and the embedded web UI.
// Session handling, setup, password hashing and the security headers are taken from
// PK95 Monitoring – keep them in sync.
package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"pk95patch/internal/agentdist"
	"pk95patch/internal/core"
	"pk95patch/internal/store"
	"pk95patch/internal/webauthn"
)

const (
	cookieName = "pk95patch_session"
	sessionTTL = 7 * 24 * time.Hour
	csp        = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'"
)

// Options describe how the server is reached.
type Options struct {
	Secure      bool   // HTTPS (session cookie with Secure)
	Fingerprint string // SHA-256 of the server certificate as AA:BB:… ("" without TLS)
	PubKeyPin   string // base64 SHA-256 of the certificate's public key
	Pinned      bool   // self-signed: the agent command pins it
	// CustomPinned: a certificate of the user's own, but this system does not trust it, so agents
	// pin it – and lose contact when it is renewed.
	CustomPinned bool
	// TrustedProxies (PK95_TRUSTED_PROXIES): only these senders may say who the client is. Empty:
	// any private or loopback sender, its last entry (proxy.go).
	TrustedProxies []netip.Prefix
}

// Server is the HTTP handler.
type Server struct {
	C      *core.Core
	Agents *agentdist.Catalog
	Web    fs.FS
	Opt    Options

	mux     *http.ServeMux
	limMu   sync.Mutex
	fails   map[string][]time.Time
	setupMu sync.Mutex

	challenges *webauthn.Challenges // passkeys (passkey.go)

	agentMu  sync.Mutex
	agentLim map[string]*agentRate // per agent host: requests (agentAuth)

	regs       quota // registrations of agents (register)
	demoLogins quota // sign-ins of the public demo (login)
	failEvents quota // events about failed sign-ins (loginFailed)

	routeList []route
}

type route struct{ pattern, access string }

// New builds the handler.
func New(c *core.Core, agents *agentdist.Catalog, web fs.FS, opt Options) *Server {
	s := &Server{C: c, Agents: agents, Web: web, Opt: opt, mux: http.NewServeMux(), fails: map[string][]time.Time{}, challenges: webauthn.NewChallenges(), agentLim: map[string]*agentRate{},
		regs: quota{window: time.Hour, total: 1000}, demoLogins: quota{window: 15 * time.Minute, total: 2000}, failEvents: quota{window: time.Hour, total: 20}}
	s.routes()
	return s
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "same-origin")
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		h.Set("Content-Security-Policy", csp)
	}
	if s.C.Opt.Public && !s.openInDemo(r) {
		writeErr(w, http.StatusForbidden, demoLocked)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	m := s.mux
	pub := func(p string, h http.HandlerFunc) {
		s.routeList = append(s.routeList, route{p, "public"})
		if strings.HasPrefix(p, "POST /api/") {
			h = csrfGuard(h) // other sites must not sign anybody out (or in)
		}
		m.HandleFunc(p, h)
	}
	a := func(p string, h http.HandlerFunc) {
		s.routeList = append(s.routeList, route{p, "session"})
		m.Handle(p, s.auth(h))
	}
	pub("GET /api/session", s.getSession)
	pub("POST /api/login", s.login)
	pub("POST /api/login/passkey/begin", s.beginPasskeyLogin)
	pub("POST /api/login/passkey", s.passkeyLogin)
	pub("POST /api/logout", s.logout)
	pub("POST /api/setup", s.setup)

	a("GET /api/overview", s.overview)
	a("GET /api/hosts", s.listHosts)
	a("POST /api/hosts", s.saveHost)
	a("POST /api/hosts/group", s.setGroup)
	a("POST /api/hosts/site", s.setSite)
	a("GET /api/sites", s.sites)
	a("POST /api/hosts/bulk", s.bulk)
	a("GET /api/hosts/{id}", s.getHost)
	a("PUT /api/hosts/{id}", s.saveHost)
	a("DELETE /api/hosts/{id}", s.deleteHost)
	a("GET /api/hosts/{id}/packages", s.hostPackages)
	a("GET /api/hosts/{id}/changes", s.hostChanges)
	a("POST /api/hosts/{id}/scan", s.action("scan"))
	a("POST /api/hosts/{id}/upgrade", s.action("upgrade"))
	a("POST /api/hosts/{id}/reboot", s.action("reboot"))
	a("POST /api/hosts/{id}/restart", s.action("restart"))
	a("POST /api/hosts/{id}/release-check", s.action("release-check"))
	a("POST /api/hosts/{id}/release", s.action("release"))
	a("POST /api/hosts/{id}/hold", s.action("hold"))
	a("POST /api/hosts/{id}/docker", s.action("docker"))
	a("POST /api/hosts/{id}/app", s.action("app"))
	a("GET /api/containers", s.containers)
	a("POST /api/hosts/{id}/hostkey/reset", s.resetHostKey)
	a("POST /api/hosts/{id}/agent/reset", s.resetAgent)
	a("POST /api/test/ssh", s.testSSH)
	a("GET /api/groups", s.listGroups)
	a("POST /api/groups", s.saveGroup)
	a("PUT /api/groups/{id}", s.saveGroup)
	a("DELETE /api/groups/{id}", s.deleteGroup)
	a("GET /api/blocks", s.blocks)
	a("POST /api/blocks", s.saveBlock)
	a("DELETE /api/blocks/{id}", s.releaseBlock)
	a("GET /api/calendar", s.calendar)
	a("GET /api/freezes", s.freezes)
	a("POST /api/freezes", s.saveFreeze)
	a("DELETE /api/freezes/{id}", s.deleteFreeze)
	a("GET /api/jobs", s.listJobs)
	a("GET /api/jobs/{id}", s.getJob)
	a("POST /api/jobs/{id}/cancel", s.cancelJob)
	a("GET /api/software", s.software)
	a("GET /api/vulns", s.vulns)
	a("POST /api/risk/refresh", s.refreshRisk)
	a("GET /api/packages", s.searchPackages)
	a("GET /api/events", s.events)
	a("GET /api/agents", s.agents)
	a("POST /api/agents/key", s.rotateKey)
	a("GET /api/settings", s.getSettings)
	a("PUT /api/settings", s.putSettings)
	a("GET /api/update", s.getUpdate)
	a("PUT /api/update", s.putUpdate)
	a("POST /api/update/check", s.checkUpdate)
	a("POST /api/update/install", s.installUpdate)
	a("POST /api/account/password", s.changePassword)
	a("GET /api/account/passkeys", s.listPasskeys)
	a("POST /api/account/passkeys/begin", s.beginPasskey)
	a("POST /api/account/passkeys", s.addPasskey)
	a("DELETE /api/account/passkeys/{id}", s.deletePasskey)
	a("PUT /api/settings/notify", s.putNotify)
	a("PUT /api/settings/sessions", s.putSessions)
	a("POST /api/settings/notify/test", s.testNotify)
	a("POST /api/settings/telegram/chats", s.telegramChats)
	a("GET /api/notify/digest", s.digestPreview)
	a("POST /api/notify/digest", s.digestSend)
	a("GET /api/report.pdf", s.reportPDF)
	a("GET /api/pveplans", s.pvePlans)
	a("GET /api/pveplans/preview", s.pvePreview)
	a("POST /api/pveplans", s.pveStart)
	a("GET /api/pveplans/{id}", s.pvePlan)
	a("POST /api/pveplans/{id}/{action}", s.pveAction)
	a("POST /api/report/send", s.reportSend)

	pub("GET /agent/install.sh", s.installScript)
	pub("GET /agent/install.ps1", s.installScriptPS)
	pub("GET /agent/download/{os}/{arch}", s.download)
	pub("POST /agent/v1/register", s.register)
	s.routeList = append(s.routeList, route{"POST /agent/v1/poll", "agent"}, route{"POST /agent/v1/result", "agent"}, route{"POST /agent/v1/progress", "agent"})
	m.HandleFunc("POST /agent/v1/poll", s.agentAuth(s.poll))
	m.HandleFunc("POST /agent/v1/result", s.agentAuth(s.result))
	m.HandleFunc("POST /agent/v1/progress", s.agentAuth(s.progress))

	m.Handle("/", s.static())
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func fieldErrs(w http.ResponseWriter, errs map[string]string) bool {
	if len(errs) == 0 {
		return false
	}
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "Bitte die markierten Felder prüfen.", "fields": errs})
	return true
}

func fail(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "Nicht gefunden.")
		return
	}
	writeErr(w, http.StatusBadRequest, err.Error())
}

func internalErr(w http.ResponseWriter, what string, err error) {
	log.Printf("%s: %v", what, err)
	writeErr(w, http.StatusInternalServerError, "Interner Fehler. Details stehen im Protokoll des Servers.")
}

const maxBody = 1 << 20

func decode(w http.ResponseWriter, r *http.Request, v any) bool { return decodeLimit(w, r, v, maxBody) }

func decodeLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, http.StatusRequestEntityTooLarge, "Anfrage zu groß.")
			return false
		}
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) && te.Field != "" {
			writeErr(w, http.StatusBadRequest, "Ungültige Anfrage: Feld „"+te.Field+"“ hat den falschen Typ.")
			return false
		}
		writeErr(w, http.StatusBadRequest, "Ungültige Anfrage.")
		return false
	}
	return true
}

// unavailable answers when the database could not be asked. Not 401: agents would throw their
// result away and the page would sign the user out.
func unavailable(w http.ResponseWriter, what string, err error) {
	log.Printf("%s: %v", what, err)
	w.Header().Set("Retry-After", "10")
	writeErr(w, http.StatusServiceUnavailable, "Die Datenbank ist gerade nicht erreichbar. Details stehen im Protokoll des Servers.")
}

func ok(w http.ResponseWriter) { writeJSON(w, http.StatusOK, map[string]any{"ok": true}) }

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func remoteIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// fromProxy: the sender may be a reverse proxy (only then are X-Forwarded-* headers trusted): one
// of the configured ones, without any configured a loopback or private address.
func (s *Server) fromProxy(r *http.Request) bool {
	if len(s.Opt.TrustedProxies) > 0 {
		a, ok := parseAddr(remoteIP(r))
		return ok && s.trustedProxy(a)
	}
	p := net.ParseIP(remoteIP(r))
	return p != nil && (p.IsLoopback() || p.IsPrivate())
}

func firstValue(h string) string {
	v, _, _ := strings.Cut(h, ",")
	return strings.TrimSpace(v)
}

func (s *Server) clientIP(r *http.Request) string {
	ip := remoteIP(r)
	if len(s.Opt.TrustedProxies) > 0 {
		return s.forwardedIP(r, ip)
	}
	xff := r.Header.Get("X-Forwarded-For")
	if s.Opt.Secure || xff == "" || !s.fromProxy(r) {
		return ip
	}
	parts := strings.Split(xff, ",")
	if last := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(last) != nil {
		return last
	}
	return ip
}

// ---- auth ----

type ctxKey struct{}

// fromPage: the request reads, or has the header X-PK95: 1, which other sites cannot send.
func fromPage(r *http.Request) bool {
	return r.Method == http.MethodGet || r.Method == http.MethodHead || r.Header.Get("X-PK95") == "1"
}

func csrfGuard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !fromPage(r) {
			writeErr(w, http.StatusForbidden, "Anfrage abgelehnt.")
			return
		}
		next(w, r)
	}
}

// auth requires a session; mutating requests also need the header X-PK95: 1 (CSRF guard).
func (s *Server) auth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "Bitte anmelden.")
			return
		}
		u, err := s.C.St.SessionUser(c.Value, s.C.SessionLimits())
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusUnauthorized, "Sitzung abgelaufen, bitte neu anmelden.")
			return
		}
		if err != nil {
			unavailable(w, "session", err)
			return
		}
		if !fromPage(r) {
			writeErr(w, http.StatusForbidden, "Anfrage abgelehnt.")
			return
		}
		if userActive(r) {
			_ = s.C.St.TouchSession(c.Value)
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

func currentUser(r *http.Request) store.User {
	u, _ := r.Context().Value(ctxKey{}).(store.User)
	return u
}

// SetupCodePath is the file holding the one-time setup code.
func SetupCodePath(dataDir string) string { return filepath.Join(dataDir, "setup-code") }

func (s *Server) getSession(w http.ResponseWriter, r *http.Request) {
	n, err := s.C.St.UserCount()
	if err != nil {
		unavailable(w, "session", err)
		return
	}
	resp := map[string]any{"setup": n == 0, "version": s.C.Opt.Version, "instance": s.C.InstanceName(), "demo": s.C.Opt.Demo}
	resp["passkeys"], _ = s.C.St.HasPasskeys() // offer them on the login page
	if s.C.Opt.Public {
		resp["public_demo"] = map[string]string{"user": DemoUser, "password": DemoPassword}
	}
	if c, err := r.Cookie(cookieName); err == nil {
		// checked first: a use must not bring a session back that has already ended
		ss, err := s.C.St.Session(c.Value, s.C.SessionLimits())
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			unavailable(w, "session", err) // "no user" would end the session in the page
			return
		}
		if err == nil {
			if userActive(r) {
				_ = s.C.St.TouchSession(c.Value)
				ss, _ = s.C.St.Session(c.Value, s.C.SessionLimits())
			}
			resp["user"] = ss.User.Username
			resp["session"] = map[string]any{"left": ss.Left, "idle_left": ss.IdleLeft, "max": ss.Max, "idle_minutes": s.C.Sessions().IdleMinutes}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// userActive reports a request the person caused (a change, or a read while they were using
// the page), as opposed to the page polling in the background. Only these keep a session
// from ending for inactivity.
func userActive(r *http.Request) bool {
	return r.Method != http.MethodGet || r.Header.Get("X-PK95-Active") == "1"
}

// putSessions stores when sign-ins end.
func (s *Server) putSessions(w http.ResponseWriter, r *http.Request) {
	var req core.SessionPolicy
	if !decode(w, r, &req) {
		return
	}
	if !core.ValidSessionPolicy(req) {
		fieldErrs(w, map[string]string{"idle_minutes": "Die Abmeldung bei Inaktivität muss vor der Höchstdauer liegen."})
		return
	}
	if err := s.C.St.SetSetting("sessions", req); err != nil {
		internalErr(w, "sessions", err)
		return
	}
	ok(w)
}

// maxFails failures within 15 minutes block an address or account.
const maxFails = 10

// limKey: IPv6 addresses count per /64 – one host easily has a whole network of addresses.
func limKey(k string) string {
	if ip := net.ParseIP(k); ip != nil && ip.To4() == nil {
		return ip.Mask(net.CIDRMask(64, 128)).String() + "/64"
	}
	return k
}

// maxLimKeys bounds the failure table; beyond it the stale and then arbitrary entries go.
const maxLimKeys = 10000

func (s *Server) limited(ip string) bool {
	ip = limKey(ip)
	s.limMu.Lock()
	defer s.limMu.Unlock()
	var keep []time.Time
	for _, t := range s.fails[ip] {
		if time.Since(t) < 15*time.Minute {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		delete(s.fails, ip)
	} else {
		s.fails[ip] = keep
	}
	return len(keep) >= maxFails
}

func (s *Server) failed(ip string) {
	s.limMu.Lock()
	defer s.limMu.Unlock()
	s.addFail(ip, time.Now())
}

// addFail records a failure (limMu held).
func (s *Server) addFail(ip string, now time.Time) {
	ip = limKey(ip)
	if _, known := s.fails[ip]; !known && len(s.fails) >= maxLimKeys {
		for k, list := range s.fails {
			if len(list) == 0 || time.Since(list[len(list)-1]) >= 15*time.Minute {
				delete(s.fails, k)
			}
		}
		// still full of fresh entries: drop a tenth (in map order, i.e. arbitrary), so the next
		// thousand new keys need no scan
		if len(s.fails) >= maxLimKeys*9/10 {
			n := maxLimKeys / 10
			for k := range s.fails {
				if n == 0 {
					break
				}
				delete(s.fails, k)
				n--
			}
		}
	}
	list := append(s.fails[ip], now)
	if len(list) > 20 {
		list = list[len(list)-20:]
	}
	s.fails[ip] = list
}

// attempt counts a try for every key before the password is checked, so that parallel requests
// cannot get past the limit. It returns nil when a key is at its limit; otherwise the caller
// calls the result with true when the try was no failure.
func (s *Server) attempt(keys ...string) func(ok bool) {
	keys = slices.Clone(keys)
	for i, k := range keys {
		keys[i] = limKey(k)
	}
	for _, k := range keys {
		if s.limited(k) {
			return nil
		}
	}
	s.limMu.Lock()
	defer s.limMu.Unlock()
	for _, k := range keys {
		if len(s.fails[k]) >= maxFails {
			return nil
		}
	}
	now := time.Now()
	for _, k := range keys {
		s.addFail(k, now)
	}
	return func(ok bool) {
		if !ok {
			return
		}
		s.limMu.Lock()
		defer s.limMu.Unlock()
		for _, k := range keys {
			if i := slices.Index(s.fails[k], now); i >= 0 {
				s.fails[k] = slices.Delete(s.fails[k], i, i+1)
			}
			if len(s.fails[k]) == 0 {
				delete(s.fails, k)
			}
		}
	}
}

// acctKey is the limiter key of an account (names have at most 64 characters).
func acctKey(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if len(name) > 64 {
		name = name[:64]
	}
	return "user:" + name
}

// ownKey is the limiter key for passwords asked of somebody already signed in. It counts per
// session: failed sign-ins of strangers must not keep the owner from changing the password, nor
// one stolen session from another.
func ownKey(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return "session:"
	}
	h := sha256.Sum256([]byte(c.Value))
	return "session:" + hex.EncodeToString(h[:])
}

const (
	tooMany        = "Zu viele Fehlversuche. Bitte 15 Minuten warten."
	tooManyPasskey = "Zu viele Fehlversuche für dieses Konto. Bitte 15 Minuten warten oder mit einem Passkey anmelden."
	tooManyLogins  = "Zu viele Anmeldungen von dieser Adresse. Bitte 15 Minuten warten."
	// demoLoginMax: sign-ins to the public demo per address and 15 minutes (each stores a session)
	demoLoginMax = 30
)

// loginFailed notes a failed sign-in in the log (every one, e.g. for fail2ban) and in the events (one
// per address and hour: the log of events is for people). Never pass what was typed as the name of an
// unknown account: sometimes it is the password.
func (s *Server) loginFailed(ip, reason, who string) {
	log.Printf("login failed from %s: %s", ip, reason)
	if s.C.Opt.Public { // visitors would see each other's addresses
		return
	}
	if _, ok := s.failEvents.take(time.Now(), quotaKey{limKey(ip), 1}); ok {
		s.C.Event("info", "System", "Anmeldung fehlgeschlagen", "Von "+ip+", "+who+". Weitere Fehlversuche dieser Adresse stehen eine Stunde lang nur im Protokoll des Servers.")
	}
}

func (s *Server) secureCookie(r *http.Request) bool {
	return s.Opt.Secure || (s.fromProxy(r) && strings.EqualFold(firstValue(r.Header.Get("X-Forwarded-Proto")), "https"))
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, userID int64) error {
	tok := randomToken(32)
	if err := s.C.St.CreateSession(tok, userID, sessionTTL); err != nil {
		return err
	}
	s.setCookie(w, r, tok)
	return nil
}

func (s *Server) setCookie(w http.ResponseWriter, r *http.Request, tok string) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: "/", HttpOnly: true, Secure: s.secureCookie(r),
		SameSite: http.SameSiteStrictMode, MaxAge: int(sessionTTL.Seconds())})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req struct{ Username, Password string }
	if !decode(w, r, &req) {
		return
	}
	// also per account: behind a proxy the client address may not be trustworthy
	ip := s.clientIP(r)
	keys := []string{ip, acctKey(req.Username)}
	if s.C.Opt.Public {
		keys = keys[:1] // everybody uses the same account: nobody may lock it for the others
		if _, ok := s.demoLogins.take(time.Now(), quotaKey{limKey(ip), demoLoginMax}); !ok {
			writeErr(w, http.StatusTooManyRequests, tooManyLogins)
			return
		}
	}
	done := s.attempt(keys...)
	if done == nil {
		msg := tooMany
		if has, _ := s.C.St.HasPasskeys(); has && !s.limited(ip) { // only the account is blocked
			msg = tooManyPasskey
		}
		writeErr(w, http.StatusTooManyRequests, msg)
		return
	}
	u, err := s.C.St.UserByName(strings.TrimSpace(req.Username))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		done(true)
		unavailable(w, "login", err)
		return
	}
	hash := u.Hash
	if err != nil {
		hash = dummyHash()
	}
	valid := checkPassword(hash, req.Password) && err == nil
	tok := randomToken(32)
	if valid {
		err = s.C.St.CreatePasswordSession(tok, u, sessionTTL)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			done(true)
			internalErr(w, "login", err)
			return
		}
		valid = err == nil // not found: the password was changed while it was checked
	}
	if !valid {
		reason, who := "unknown user name", "unbekannter Benutzername"
		if u.ID != 0 {
			reason, who = "wrong password for "+strconv.Quote(u.Username), "Konto „"+u.Username+"“"
		}
		s.loginFailed(ip, reason, who)
		time.Sleep(400 * time.Millisecond)
		writeErr(w, http.StatusUnauthorized, "Benutzername oder Passwort falsch.")
		return
	}
	done(true)
	s.setCookie(w, r, tok)
	writeJSON(w, http.StatusOK, map[string]any{"user": u.Username})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		_ = s.C.St.DeleteSession(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: s.secureCookie(r), SameSite: http.SameSiteStrictMode})
	ok(w)
}

func validPassword(pw string) string {
	if len([]rune(pw)) < 10 {
		return "Mindestens 10 Zeichen."
	}
	if len(pw) > 256 {
		return "Höchstens 256 Zeichen."
	}
	return ""
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var req struct{ Code, Username, Password string }
	if !decode(w, r, &req) {
		return
	}
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	n, err := s.C.St.UserCount()
	if err != nil {
		internalErr(w, "setup", err)
		return
	}
	if n > 0 {
		writeErr(w, http.StatusConflict, "Die Einrichtung ist bereits abgeschlossen.")
		return
	}
	done := s.attempt(s.clientIP(r))
	if done == nil {
		writeErr(w, http.StatusTooManyRequests, tooMany)
		return
	}
	b, _ := os.ReadFile(SetupCodePath(s.C.Opt.DataDir))
	code := strings.TrimSpace(string(b))
	if code == "" || subtle.ConstantTimeCompare([]byte(strings.ToUpper(strings.TrimSpace(req.Code))), []byte(code)) != 1 {
		fieldErrs(w, map[string]string{"code": "Einrichtungscode stimmt nicht. Er steht im Protokoll (docker logs) und in der Datei setup-code im Datenverzeichnis."})
		return
	}
	done(true)
	errs := map[string]string{}
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) < 3 || len(req.Username) > 64 || strings.ContainsAny(req.Username, " \t") {
		errs["username"] = "3 bis 64 Zeichen, ohne Leerzeichen."
	}
	if m := validPassword(req.Password); m != "" {
		errs["password"] = m
	}
	if fieldErrs(w, errs) {
		return
	}
	hash, err := hashPassword(req.Password)
	if err != nil {
		internalErr(w, "setup", err)
		return
	}
	id, err := s.C.St.CreateUser(req.Username, hash)
	if err != nil {
		internalErr(w, "setup", err)
		return
	}
	_ = os.Remove(SetupCodePath(s.C.Opt.DataDir))
	_ = s.startSession(w, r, id)
	s.C.Event("info", "System", "Einrichtung abgeschlossen", "Konto „"+req.Username+"“ angelegt.")
	writeJSON(w, http.StatusOK, map[string]any{"user": req.Username})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Old string `json:"old"`
		New string `json:"new"`
	}
	if !decode(w, r, &req) {
		return
	}
	u := currentUser(r)
	done := s.attempt(ownKey(r))
	if done == nil {
		writeErr(w, http.StatusTooManyRequests, tooMany)
		return
	}
	if !checkPassword(u.Hash, req.Old) {
		fieldErrs(w, map[string]string{"old": "Aktuelles Passwort stimmt nicht."})
		return
	}
	done(true)
	if m := validPassword(req.New); m != "" {
		fieldErrs(w, map[string]string{"new": m})
		return
	}
	hash, err := hashPassword(req.New)
	if err != nil {
		internalErr(w, "password", err)
		return
	}
	c, _ := r.Cookie(cookieName)
	err = s.C.St.SetPassword(u.ID, u.Hash, hash, c.Value)
	if errors.Is(err, store.ErrNotFound) {
		fieldErrs(w, map[string]string{"old": "Das Passwort wurde gerade an anderer Stelle geändert."})
		return
	}
	if err != nil {
		internalErr(w, "password", err)
		return
	}
	ip := s.clientIP(r)
	log.Printf("password changed from %s", ip)
	body := "Konto „" + u.Username + "“, von " + ip + ". Alle anderen Anmeldungen wurden beendet."
	if list, err := s.C.St.Passkeys(u.ID); err == nil && len(list) > 0 {
		body += " Eingerichtete Passkeys bleiben gültig – unbekannte bitte entfernen."
	}
	s.C.Event("info", "System", "Passwort geändert", body)
	ok(w)
}

// ---- static ----

// static serves the web UI; page paths (no dot) get index.html.
func (s *Server) static() http.Handler {
	files := http.FileServerFS(s.Web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/agent/") {
			writeErr(w, http.StatusNotFound, "Unbekannter Pfad.")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeErr(w, http.StatusMethodNotAllowed, "Methode nicht erlaubt.")
			return
		}
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" || !strings.Contains(p, ".") || strings.HasPrefix(p, "hosts/") || strings.HasPrefix(p, "jobs/") {
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			w.Header().Set("Cache-Control", "no-cache")
			files.ServeHTTP(w, r2)
			return
		}
		if strings.HasPrefix(p, "fonts/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}
