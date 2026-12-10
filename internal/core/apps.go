package core

import (
	"fmt"
	"log"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
	"pk95patch/internal/vuln"
)

// Web applications (WordPress, Nextcloud, Nextcloud AIO): scans report them (@@apps), job "app"
// updates them (hostscript apps.sh). What is new comes from the application itself (WP-CLI,
// occ update:check), else from the newest release of its cycle (endoflife.date); Nextcloud AIO
// from the images of its containers (registry check, like Docker). Policies update them after
// the package run or in their own window (Group.Apps, AppsOwn; lane laneApps in docker.go).

// AppView is a web application of a host with its update state.
type AppView struct {
	HostID  string `json:"host_id,omitempty"`
	Host    string `json:"host,omitempty"`
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	Path    string `json:"path,omitempty"`
	Name    string `json:"name,omitempty"` // address of the site
	Target  string `json:"target"`
	Version string `json:"version,omitempty"`
	New     string `json:"new,omitempty"` // newer version of the application itself
	Plugins int    `json:"plugins"`       // plugin / app updates (-1 = not known)
	Themes  int    `json:"themes"`
	Images  int    `json:"images,omitempty"` // aio: containers with a newer image
	Update  bool   `json:"update"`           // something to install
	// Blocked: why PK95 Patch cannot update it (German, "" = can); Hint: a note that does not block.
	Blocked string          `json:"blocked,omitempty"`
	Hint    string          `json:"hint,omitempty"`
	Backup  bool            `json:"backup,omitempty"` // aio: a backup is configured
	EOL     *vuln.EOLStatus `json:"eol,omitempty"`
}

// appExclRe: the part after "app:" of an exclusion (kind or target, patterns with *).
var appExclRe = regexp.MustCompile(`^(wordpress|nextcloud|aio)(:/[A-Za-z0-9._@+*/-]{0,299})?$`)

var appLabel = map[string]string{hostscript.AppWordPress: "WordPress", hostscript.AppNextcloud: "Nextcloud", hostscript.AppAIO: "Nextcloud AIO"}

// aioContainer: containers Nextcloud AIO manages itself (updated through its mastercontainer).
func aioContainer(name string) bool { return strings.HasPrefix(name, "nextcloud-aio-") }

// newerVersion: is a newer than b ("6.5.10" > "6.5.9")?
func newerVersion(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(pa), len(pb)); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// appViews combines the scan, the support data and the registry checks of a host.
func appViews(inv hostscript.Inventory, r Risk) []AppView {
	out := []AppView{}
	for _, a := range inv.Apps {
		v := AppView{Kind: a.Kind, Label: appLabel[a.Kind], Path: a.Path, Name: a.Name, Target: a.Target(), Version: a.Version,
			New: a.New, Plugins: a.Plugins, Themes: a.Themes}
		for _, s := range r.Software {
			if s.ID == a.Kind && s.Path == a.Path && s.EOL != nil {
				eol := *s.EOL
				v.EOL = &eol
				if v.New == "" && a.Kind != hostscript.AppAIO && eol.Latest != "" && newerVersion(eol.Latest, a.Version) {
					v.New = eol.Latest
				}
			}
		}
		switch a.Note {
		case "root":
			v.Blocked = "Die Dateien gehören root – PK95 Patch aktualisiert nur als Eigentümer der Dateien."
		case "unsafe":
			v.Blocked = "Auch andere Benutzer können das Verzeichnis oder wichtige Dateien ändern – aus Sicherheitsgründen startet PK95 Patch die Anwendung nicht. Verzeichnis und übergeordnete Ordner dürfen nur root und dem Eigentümer gehören."
		case "nophp":
			v.Blocked = "PHP für die Kommandozeile (php) fehlt."
		case "maintenance":
			v.Blocked = "Nextcloud steht im Wartungsmodus."
		case "nowpcli":
			v.Hint = "WP-CLI fehlt – es wird beim ersten Update von wp-cli.org geladen; Plugins und Themes sind bis dahin unbekannt."
		case "backup":
			v.Backup = true
		}
		if a.Kind == hostscript.AppAIO {
			v.Path = ""
			for _, ct := range containerViews(inv, r.Docker) {
				if aioContainer(ct.Name) && ct.Update == CtUpdate {
					v.Images++
				}
			}
		}
		v.Update = v.Blocked == "" && (v.New != "" || v.Plugins > 0 || v.Themes > 0 || v.Images > 0)
		out = append(out, v)
	}
	return out
}

// appUpdates counts the applications with something to install (HostRow).
func appUpdates(inv hostscript.Inventory, r Risk) int {
	n := 0
	for _, v := range appViews(inv, r) {
		if v.Update {
			n++
		}
	}
	return n
}

// Apps lists the web applications of all hosts (with updates first).
func (c *Core) Apps() []AppView {
	out := []AppView{}
	for _, h := range c.Hosts() {
		if h.Disabled {
			continue
		}
		for _, v := range appViews(c.State(h.ID).Inv, c.HostRisk(h.ID)) {
			v.HostID, v.Host = h.ID, h.Name
			out = append(out, v)
		}
	}
	slices.SortStableFunc(out, func(a, b AppView) int {
		if a.Update != b.Update {
			if a.Update {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Host+a.Target, b.Host+b.Target)
	})
	return out
}

// AppParams checks the requested applications against the last scan. Backup asks Nextcloud AIO
// for its backup first (only when one is configured).
func (c *Core) AppParams(hostID string, targets []string, action string, backup bool) (model.JobParams, error) {
	p := model.JobParams{Targets: targets, Action: action}
	if err := hostscript.Validate(model.JobApp, p); err != nil {
		return p, err
	}
	views := appViews(c.State(hostID).Inv, c.HostRisk(hostID))
	for _, t := range targets {
		i := slices.IndexFunc(views, func(v AppView) bool { return v.Target == t })
		switch {
		case i < 0:
			return p, fmt.Errorf("%s ist laut letzter Prüfung keine Anwendung dieses Clients.", t)
		case views[i].Blocked != "":
			return p, fmt.Errorf("%s: %s", views[i].Label, views[i].Blocked)
		case views[i].Kind == hostscript.AppAIO:
			p.Backup = backup && views[i].Backup
		}
	}
	return p, nil
}

// policyApps: the applications a policy updates (something new, not blocked, not excluded with
// "app:<kind>" or "app:<target>"). With AppCore only a new version of the application counts.
func policyApps(g model.Group, views []AppView) []string {
	var out []string
	if g.Apps == "" {
		return out
	}
	for _, v := range views {
		if !v.Update || (g.Apps == model.AppCore && v.New == "" && v.Images == 0) {
			continue
		}
		if MatchAny("app:"+v.Kind, g.Exclude) || MatchAny("app:"+v.Target, g.Exclude) {
			continue
		}
		out = append(out, v.Target)
	}
	return out
}

// queuePolicyApps queues the application updates of a policy window.
func (c *Core) queuePolicyApps(h model.Host, g model.Group, st HostState, end int64, trigger string) bool {
	targets := policyApps(g, appViews(st.Inv, c.HostRisk(h.ID)))
	if len(targets) == 0 {
		return false
	}
	// policies make the Nextcloud AIO backup whenever one is configured
	p, err := c.AppParams(h.ID, targets, g.Apps, true)
	if err == nil {
		_, err = c.EnqueueUntil(h.ID, model.JobApp, p, trigger, end)
	}
	if err != nil {
		log.Printf("policy apps %s: %v", h.Name, err)
		return false
	}
	return true
}

// appsSummary: "2 Anwendungen aktualisiert" and the failures.
func appsSummary(list []hostscript.AppUpdated) (string, []string) {
	ok := 0
	var bad []string
	for _, u := range list {
		if u.OK {
			ok++
			continue
		}
		kind, path, _ := strings.Cut(u.Target, ":")
		name := appLabel[kind]
		if path != "" {
			name += " " + path
		}
		bad = append(bad, name+": "+firstNonEmpty(u.Detail, "fehlgeschlagen"))
	}
	return plural(ok, "Anwendung", "Anwendungen") + " aktualisiert", bad
}
