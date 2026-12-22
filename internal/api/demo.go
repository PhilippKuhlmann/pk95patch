package api

import (
	"net/http"
	"strings"

	"pk95patch/internal/store"
)

// The public demo (PK95_DEMO=1): everybody signs in with the same account and looks at sample
// data. Everything that stores, starts or sends something is locked, for all routes at once, in
// front of the router (ServeHTTP): what is not listed in demoOpen answers 403. A new route is
// locked until somebody adds it here.

// DemoUser and DemoPassword stand on the login page of the public demo.
const (
	DemoUser     = "demo"
	DemoPassword = "pk95-demo-2026"
)

const (
	demoLocked = "In der Demo nicht möglich."
	demoHost   = "patch.muster.example" // instead of the name of the machine the demo runs on
)

// demoOpen: signing in and out, and reading. Not in it although they only read: the agent
// endpoints, passkeys, and whatever shows a secret.
var demoOpen = map[string]bool{
	"GET /api/session":             true,
	"POST /api/login":              true,
	"POST /api/logout":             true,
	"GET /api/overview":            true,
	"GET /api/hosts":               true,
	"GET /api/sites":               true,
	"GET /api/hosts/{id}":          true,
	"GET /api/hosts/{id}/packages": true,
	"GET /api/hosts/{id}/changes":  true,
	"GET /api/containers":          true,
	"GET /api/groups":              true,
	"GET /api/blocks":              true,
	"GET /api/calendar":            true,
	"GET /api/freezes":             true,
	"GET /api/jobs":                true,
	"GET /api/jobs/{id}":           true,
	"GET /api/software":            true,
	"GET /api/vulns":               true,
	"GET /api/packages":            true,
	"GET /api/events":              true,
	"GET /api/agents":              true, // without enrollment key and commands
	"GET /api/settings":            true, // with sample values for the machine
	"GET /api/update":              true,
	"GET /api/notify/digest":       true,
	"GET /api/report.pdf":          true,
	"GET /api/pveplans":            true,
	"GET /api/pveplans/preview":    true,
	"GET /api/pveplans/{id}":       true,
}

// openInDemo reports whether the public demo answers the request.
func (s *Server) openInDemo(r *http.Request) bool {
	_, pattern := s.mux.Handler(r)
	if pattern == "/" { // the web UI (and every path no route knows)
		return (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
			!strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/agent/")
	}
	return demoOpen[pattern]
}

// publicKey is the SSH key clients have to allow. The public demo shows none: somebody could
// follow the instructions on a real machine.
func (s *Server) publicKey() string {
	if s.C.Opt.Public {
		return ""
	}
	return s.C.Keys.Public
}

// CreateDemoUser adds the account of the public demo. Its password is public: an expensive hash
// would protect nothing and only let visitors keep the server busy.
func CreateDemoUser(st *store.Store) error {
	hash, err := hashWith(DemoPassword, 1000)
	if err != nil {
		return err
	}
	_, err = st.CreateUser(DemoUser, hash)
	return err
}
