package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
)

// pagePath matches the addresses of the web UI (route in web/app.js): they all get index.html.
// The ID of a client may hold any character.
var pagePath = regexp.MustCompile(`^/(hosts(/[^/]+)?|software|vulns|containers|packages|jobs|proxmox|calendar|events|policies|blocks|agents|notifications(/[a-z]+)?|settings(/[a-z]+)?)?$`)

// static serves the web UI. index.html names its files with ?v=, a hash of all of them: they are
// cached for a year, and after an update the browser never shows old ones. Everything else is
// revalidated.
func (s *Server) static() http.Handler {
	files := http.FileServerFS(s.Web)
	version := filesHash(s.Web)
	index, err := fs.ReadFile(s.Web, "index.html")
	if err != nil {
		log.Printf("web: %v", err)
	}
	index = bytes.ReplaceAll(index, []byte("?v=0"), []byte("?v="+version))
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
		w.Header().Set("Cache-Control", "no-cache")
		if pagePath.MatchString(r.URL.Path) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(index)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if st, err := fs.Stat(s.Web, name); err != nil || st.IsDir() || name == "index.html" {
			errorPage(w, http.StatusNotFound, version)
			return
		}
		if r.URL.Query().Get("v") == version || strings.HasPrefix(name, "ui/fonts/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

// filesHash changes with every change of a file of the web UI.
func filesHash(web fs.FS) string {
	h := sha256.New()
	err := fs.WalkDir(web, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(web, p)
		h.Write([]byte(p + "\x00" + strconv.Itoa(len(b)) + "\x00"))
		h.Write(b)
		return err
	})
	if err != nil {
		log.Printf("web: %v", err)
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// errorTexts says what happened and the one way on. Errors inside the running web UI are shown
// there (ERRORS in web/app.js); these pages are for what the server answers itself.
var errorTexts = map[int][4]string{ // title, text, link, button
	http.StatusForbidden:           {"Kein Zugriff", "Diese Seite ist für dich gesperrt.", "/", "Zur Übersicht"},
	http.StatusNotFound:            {"Diese Seite gibt es nicht", "Vielleicht wurde der Eintrag gelöscht oder die Adresse ist falsch geschrieben.", "/", "Zur Übersicht"},
	http.StatusTooManyRequests:     {"Zu viele Anfragen", "Bitte warte einen Moment und versuch es dann noch einmal.", "", "Neu laden"},
	http.StatusInternalServerError: {"Da ist etwas schiefgelaufen", "Der Fehler liegt an PK95 Patch, nicht an dir. Kommt er wieder, steht der Grund im Protokoll.", "", "Neu laden"},
}

var errorTmpl = template.Must(template.New("error").Parse(`<!doctype html>
<html lang="de">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>PK95 Patch - {{index .Text 0}}</title>
  <link rel="icon" href="/ui/logos/patch.svg" type="image/svg+xml">
  <script src="/ui/theme.js?v={{.V}}"></script>
  <link rel="stylesheet" href="/ui/fonts.css?v={{.V}}">
  <link rel="stylesheet" href="/ui/tokens.css?v={{.V}}">
  <link rel="stylesheet" href="/ui/components.css?v={{.V}}">
</head>
<body class="pk">
<div class="pk-sheetpage">
  <main class="pk-sheet" data-error-page="{{.Code}}">
    <div class="pk-sheet__strip"><span>Fehler</span><span>{{.Code}}</span></div>
    <div class="pk-sheet__body">
      <div class="pk-sheet__brand"><img src="/ui/logos/patch.svg" alt=""><span>PK95 Patch</span></div>
      <div class="pk-pagehead"><div><h1>{{index .Text 0}}</h1><p>{{index .Text 1}}</p></div></div>
      <div><a class="pk-btn" href="{{index .Text 2}}">{{index .Text 3}}</a></div>
    </div>
  </main>
</div>
</body>
</html>
`))

func errorPage(w http.ResponseWriter, code int, version string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = errorTmpl.Execute(w, struct {
		Code int
		Text [4]string
		V    string
	}{code, errorTexts[code], version})
}

// wantsPage: a browser opens an address of the web UI, not the API or the agents.
func wantsPage(r *http.Request) bool {
	return !strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/agent/") && strings.Contains(r.Header.Get("Accept"), "text/html")
}

// recovered answers a request whose handler panicked; net/http would only cut the connection.
func recovered(w http.ResponseWriter, r *http.Request) {
	v := recover()
	if v == nil {
		return
	}
	if v == http.ErrAbortHandler {
		panic(v)
	}
	log.Printf("panic: %s %s: %v\n%s", r.Method, r.URL.Path, v, debug.Stack())
	if wantsPage(r) {
		errorPage(w, http.StatusInternalServerError, "")
		return
	}
	writeErr(w, http.StatusInternalServerError, "Interner Fehler. Der Grund steht im Protokoll.")
}
