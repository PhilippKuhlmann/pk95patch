package api

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"pk95patch/internal/agentdist"
	"pk95patch/web"
)

// webServer serves the real web UI.
func webServer(t *testing.T) *Server {
	t.Helper()
	_, c := newServer(t)
	return New(c, agentdist.NewCatalog(t.TempDir(), "test"), web.FS, Options{})
}

var html = map[string]string{"Accept": "text/html,*/*"}

// checkErrorPage: a German page in the design of the UI, with the CSP and with one way on.
func checkErrorPage(t *testing.T, w *httptest.ResponseRecorder, code int, title, button string) {
	t.Helper()
	body := w.Body.String()
	if w.Code != code || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("%d %q: %s", w.Code, w.Header().Get("Content-Type"), body)
	}
	for _, want := range []string{`data-error-page="` + strconv.Itoa(code) + `"`, "<h1>" + title + "</h1>", ">" + button + "</a>", `class="pk-sheet"`} {
		if !strings.Contains(body, want) {
			t.Errorf("%d: %q is missing in %s", code, want, body)
		}
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("%d: Cache-Control %q", code, w.Header().Get("Cache-Control"))
	}
}

func TestErrorPage404(t *testing.T) {
	s := webServer(t)
	for _, p := range []string{"/gibts-nicht", "/index.html", "/ui", "/ui/", "/style.css", "/embed.go", "/hosts/a/b", "/hosts/", "/settings/a/b"} {
		checkErrorPage(t, do(t, s, "GET", p, "", html), http.StatusNotFound, "Diese Seite gibt es nicht", "Zur Übersicht")
	}
	// the API keeps its JSON
	w := do(t, s, "GET", "/api/gibts-nicht", "", html)
	if w.Code != http.StatusNotFound || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Errorf("API: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
}

// The addresses and the API answer 403 and 429 themselves; the pages for them look the same.
func TestErrorPage403And429(t *testing.T) {
	for code, want := range map[int][2]string{
		http.StatusForbidden:       {"Kein Zugriff", "Zur Übersicht"},
		http.StatusTooManyRequests: {"Zu viele Anfragen", "Neu laden"},
	} {
		w := httptest.NewRecorder()
		errorPage(w, code, "abc")
		checkErrorPage(t, w, code, want[0], want[1])
	}
}

func TestErrorPage500(t *testing.T) {
	answer := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Accept", "text/html")
		w := httptest.NewRecorder()
		func() {
			defer recovered(w, r)
			panic("secret detail")
		}()
		if strings.Contains(w.Body.String(), "secret") {
			t.Errorf("%s: the answer names the reason: %s", path, w.Body)
		}
		return w
	}
	checkErrorPage(t, answer("/hosts"), http.StatusInternalServerError, "Da ist etwas schiefgelaufen", "Neu laden")
	if w := answer("/api/overview"); w.Code != http.StatusInternalServerError || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Errorf("API: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
}

// Every address of the UI answers with index.html, also when it is opened directly.
func TestPagesOfTheUI(t *testing.T) {
	s := webServer(t)
	for _, p := range []string{"/", "/hosts", "/hosts/abc", "/hosts/a%3Ab%20c", "/software", "/vulns", "/containers", "/packages", "/jobs", "/proxmox", "/calendar", "/events",
		"/policies", "/blocks", "/agents", "/notifications", "/notifications/events", "/notifications/reports", "/settings", "/settings/update", "/settings/account", "/settings/system"} {
		w := do(t, s, "GET", p, "", html)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "/app.js?v=") || w.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: %d, Cache-Control %q", p, w.Code, w.Header().Get("Cache-Control"))
		}
		if got := w.Header().Get("Content-Security-Policy"); got != csp {
			t.Errorf("%s: CSP %q", p, got)
		}
	}
}

// After an update the browser never shows old files: their address carries a hash of all files,
// only that address may be cached.
func TestFilesCarryTheVersion(t *testing.T) {
	s := webServer(t)
	index := do(t, s, "GET", "/", "", html).Body.String()
	files := regexp.MustCompile(`(?:src|href)="(/[^"]+\?v=[0-9a-f]{12})"`).FindAllStringSubmatch(index, -1)
	if len(files) < 10 || strings.Contains(index, "?v=0\"") {
		t.Fatalf("%d versioned files in %s", len(files), index)
	}
	for _, f := range files {
		if w := do(t, s, "GET", f[1], "", nil); w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("%s: %d, Cache-Control %q", f[1], w.Code, w.Header().Get("Cache-Control"))
		}
		plain, _, _ := strings.Cut(f[1], "?")
		for _, p := range []string{plain, plain + "?v=000000000000"} {
			if got := do(t, s, "GET", p, "", nil).Header().Get("Cache-Control"); got != "no-cache" {
				t.Errorf("%s: Cache-Control %q", p, got)
			}
		}
	}
}
