// Package core is the logic of PK95 Patch: hosts, update policies (groups), jobs over SSH or
// the agent, the scheduler with maintenance windows, and the vulnerability / end-of-life
// assessment of the important software.
package core

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
	"pk95patch/internal/notify"
	"pk95patch/internal/registry"
	"pk95patch/internal/sshx"
	"pk95patch/internal/store"
	"pk95patch/internal/vuln"
)

// Object kinds in the store.
const (
	kindHost  = "host"
	kindGroup = "group"
	kindState = "state" // HostState per host id
	kindRisk  = "risk"  // Risk per host id
	kindPkgs  = "pkgs"  // installed packages per host id ([]hostscript.Package)
)

// DefaultGroupID is the built-in group every new host starts in.
const DefaultGroupID = "default"

// Options configure the core.
type Options struct {
	Version   string
	DataDir   string
	PublicURL string // env, wins over the setting
	Instance  string // env, wins over the setting
	Demo      bool
	// Public (PK95_DEMO, implies Demo): a demo anybody can open. Reading only (the API locks the
	// rest), nothing leaves the server, policies install nothing.
	Public bool
	// Registries: internal container registries the server may ask (env)
	Registries []string
}

// Settings are the editable settings (setting "settings").
type Settings struct {
	Instance     string `json:"instance"`
	PublicURL    string `json:"public_url"`
	ScanInterval int    `json:"scan_interval"` // hours between scans (1–48)
	Online       bool   `json:"online"`        // look up vulnerabilities (OSV) and end-of-life dates
	KeepDays     int    `json:"keep_days"`     // job history and events
	// OfflineAfter: minutes an agent may be silent before it is reported and counts as a problem
	// (10 minutes to 7 days). Its state is "offline" after 10 minutes already (agentSilent).
	OfflineAfter int `json:"offline_after"`
	// NoAgentUpdate switches the self-update of the agents off (default: agents update themselves).
	NoAgentUpdate bool `json:"no_agent_update"`
	// Notify: channels, wanted alert kinds and the daily/weekly report.
	Notify    NotifySettings `json:"notify"`
	EnrollKey string         `json:"enroll_key"`
}

// HostState is what the server knows about a host from its last scan (object "state").
type HostState struct {
	Inv         hostscript.Inventory `json:"inv"`
	Scanned     int64                `json:"scanned"` // last successful scan / upgrade report
	LastError   string               `json:"last_error,omitempty"`
	LastErrorAt int64                `json:"last_error_at,omitempty"`
	LastTry     int64                `json:"last_try,omitempty"` // last scan attempt (scheduler)
	LastUpgrade int64                `json:"last_upgrade,omitempty"`
	// FirstSeen: "name=version" of an available update → when it was first seen (policy delay).
	FirstSeen map[string]int64 `json:"first_seen,omitempty"`
	// PolicyWindow is the start of the last maintenance window the policy handled.
	PolicyWindow int64 `json:"policy_window,omitempty"`
	// LostJob: a policy installation without a result (the client went away); its window LostWindow
	// is repeated once, after a scan newer than the job.
	LostJob    int64 `json:"lost_job,omitempty"`
	LostWindow int64 `json:"lost_window,omitempty"`
	// DockerWindow: the window whose container updates the policy queued (once per window).
	DockerWindow int64 `json:"docker_window,omitempty"`
	// AppsWindow: the same for the web application updates.
	AppsWindow int64 `json:"apps_window,omitempty"`
	// RebootTried / RebootHeld: window start of the last policy reboot and of the last
	// "reboot held back" event (once per window each).
	RebootTried int64 `json:"reboot_tried,omitempty"`
	RebootHeld  int64 `json:"reboot_held,omitempty"`
	// ScanAt: scan again at that time (after a reboot).
	ScanAt int64 `json:"scan_at,omitempty"`
	// OfflineAlerted: the "agent offline" notification went out (cleared when it is back).
	OfflineAlerted bool         `json:"offline_alerted,omitempty"`
	Software       []vuln.Found `json:"software"`
	// ReleaseCheck: the last check for a Debian major upgrade.
	ReleaseCheck *ReleaseCheck `json:"release_check,omitempty"`
	// RebootJob / RebootAt: the last restart that was triggered (until a later report arrives
	// the host counts as restarting).
	RebootJob int64 `json:"reboot_job,omitempty"`
	RebootAt  int64 `json:"reboot_at,omitempty"`
	// RebootCheck: a restart was triggered and no scan has looked at its effect yet; RebootStuck:
	// when we reported that a restart did not clear the need (0 = it is not so).
	RebootCheck bool  `json:"reboot_check,omitempty"`
	RebootStuck int64 `json:"reboot_stuck,omitempty"`
	// InvJob: the job whose report is the inventory (patch plans wait for it).
	InvJob int64 `json:"inv_job,omitempty"`
	// PVEJob / PVEMoved: the last Proxmox operation (patch plan) and its migration results.
	PVEJob   int64              `json:"pve_job,omitempty"`
	PVEMoved []hostscript.Moved `json:"pve_moved,omitempty"`
}

// DemoRunner runs a job on a simulated host (PK95PATCH_DEMO=1).
type DemoRunner interface {
	Run(hostID, kind string, p model.JobParams) (stdout, stderr string, exit int, err error)
}

// LiveRunner is a DemoRunner that also reports the log while a job runs.
type LiveRunner interface {
	RunLive(hostID, kind string, p model.JobParams, live io.Writer) (stdout, stderr string, exit int, err error)
}

// Core holds everything together.
type Core struct {
	St   *store.Store
	Opt  Options
	Keys *sshx.Keys
	OSV  *vuln.OSVClient
	EOL  *vuln.EOLClient
	Demo DemoRunner
	// Registry resolves image digests (Docker container updates).
	Registry Registry

	mu       sync.Mutex
	settings Settings
	waiters  map[string]chan struct{} // agent long polls per host: closed when a job arrives
	polls    map[string]chan struct{} // the newest poll per host: closed when a newer one starts
	risks    map[string]Risk          // cache of the risk objects (they are large)
	updErr   map[string]string        // last self-update error per agent host
	alerts   alerter
	seen     map[string]int64 // agent host → last poll (unix), persisted lazily
	// agent host → when the version last changed / an update error was last reported (unix): the
	// values come from the client, which must not fill the events with them
	verAt, updErrAt map[string]int64
	progAt          map[int64]time.Time // job → last stored progress of an agent
	overdue         map[int64]time.Time // job past its time limit → last report that it goes on
	started         time.Time           // first look at the running jobs (failStale)
	refused         map[string]int64    // agent host → last report of a refused registration (unix)
	localBusy       map[string]bool     // hosts with a server-side runner (SSH, demo)
	riskQ           chan string
	riskWant        map[string]bool
	// Lock order: planMu → rebootMu → jobMu → hostMu → mu (take only locks further right).
	planMu    sync.Mutex            // serializes the patch plans (advancePlans)
	rebootMu  sync.Mutex            // RebootHold and queuing the restart are one step (queueReboot)
	jobMu     sync.Mutex            // checks for a new job and adding it are one step (EnqueueUntil, SaveFreeze)
	hostMu    sync.Mutex            // serializes read-modify-write of host and state objects
	updMu     sync.Mutex            // serializes changes of the update state (update.go)
	freezes   []model.Freeze        // cache of the freeze periods (nil = load)
	freezeGen int                   // counts the changes of the freeze periods
	rings     map[string]*ringState // rollout rings: what an earlier policy proved (per policy id)

	clock atomic.Pointer[func() time.Time] // see now; replaced while jobs run (demo, tests)
}

// New opens the core.
func New(st *store.Store, opt Options) (*Core, error) {
	c := &Core{St: st, Opt: opt, waiters: map[string]chan struct{}{}, polls: map[string]chan struct{}{}, risks: map[string]Risk{}, seen: map[string]int64{}, refused: map[string]int64{},
		localBusy: map[string]bool{}, riskQ: make(chan string, 1024), riskWant: map[string]bool{}}
	c.SetNow(time.Now)
	hc := &http.Client{Timeout: 60 * time.Second}
	c.OSV = &vuln.OSVClient{HTTP: hc}
	c.EOL = &vuln.EOLClient{HTTP: hc}
	c.Registry = registry.New(opt.Registries)
	s := Settings{ScanInterval: 6, Online: true, KeepDays: 180, OfflineAfter: 60}
	if err := st.GetSetting("settings", &s); err != nil {
		return nil, err
	}
	if s.Notify.SMTPPort == 0 && s.Notify.HookKind == "" {
		s.Notify.Settings = notify.Defaults()
		s.Notify.MinSeverity, s.Notify.Digest, s.Notify.DigestHour = "info", "off", 7
	}
	if s.EnrollKey == "" {
		s.EnrollKey = newKey()
	}
	c.settings = normSettings(s)
	if err := st.SetSetting("settings", c.settings); err != nil {
		return nil, err
	}
	if err := c.ensureDefaultGroup(); err != nil {
		return nil, err
	}
	keys, err := sshx.LoadOrCreate(opt.DataDir)
	if err != nil {
		return nil, fmt.Errorf("SSH-Schlüssel: %w", err)
	}
	c.Keys = keys
	// SSH and demo jobs cannot survive a restart; agent jobs that were running are lost too
	// (the agent reports to a job id the server still knows, so give them their timeout).
	ended, err := st.FailStale(func(j model.Job) (string, string) {
		if h, err := c.Host(j.HostID); err == nil && h.Transport == model.TransportAgent {
			return "", ""
		}
		return model.JobFailed, "Abgebrochen: PK95 Patch wurde neu gestartet"
	})
	if err != nil {
		log.Printf("end jobs after restart: %v", err)
	}
	if len(ended) > 0 {
		log.Printf("%d unfinished jobs ended after restart", len(ended))
	}
	return c, nil
}

// SetNow replaces the clock (tests).
func (c *Core) SetNow(f func() time.Time) { c.clock.Store(&f) }

func (c *Core) now() time.Time { return (*c.clock.Load())() }

func newKey() string {
	b := make([]byte, 18)
	_, _ = rand.Read(b)
	return "pk95e_" + hex.EncodeToString(b)
}

// NewID returns a random object id.
func NewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// normSettings repairs what an old or damaged database holds. What somebody enters is never
// replaced silently: SaveSettings, SaveNotify, SaveGroup and SaveHost refuse it.
func normSettings(s Settings) Settings {
	if s.ScanInterval < 1 || s.ScanInterval > 48 {
		s.ScanInterval = 6
	}
	if s.KeepDays < 7 || s.KeepDays > 3650 {
		s.KeepDays = 180
	}
	if s.OfflineAfter < 10 || s.OfflineAfter > 7*24*60 {
		s.OfflineAfter = 60
	}
	if s.Notify.SMTPPort < 1 || s.Notify.SMTPPort > 65535 {
		s.Notify.SMTPPort = 587
	}
	return s
}

// Settings returns a copy of the settings.
func (c *Core) Settings() Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.settings
}

// SaveSettings validates and stores the settings (the enrollment key is kept).
func (c *Core) SaveSettings(s Settings) (map[string]string, error) {
	errs := map[string]string{}
	s.Instance = strings.TrimSpace(s.Instance)
	s.PublicURL = strings.TrimRight(strings.TrimSpace(s.PublicURL), "/")
	if len([]rune(s.Instance)) > 80 {
		errs["instance"] = "Höchstens 80 Zeichen."
	}
	if s.ScanInterval < 1 || s.ScanInterval > 48 {
		errs["scan_interval"] = "1 bis 48 Stunden."
	}
	if s.KeepDays < 7 || s.KeepDays > 3650 {
		errs["keep_days"] = "7 bis 3650 Tage."
	}
	if s.OfflineAfter < 10 || s.OfflineAfter > 7*24*60 {
		errs["offline_after"] = "10 bis 10080 Minuten (7 Tage)."
	}
	if s.PublicURL != "" && !regexp.MustCompile(`^https?://[A-Za-z0-9.\-\[\]:]+(:\d+)?(/[^\s]*)?$`).MatchString(s.PublicURL) {
		errs["public_url"] = "Bitte eine URL wie https://patch.example.de:8445 angeben."
	}
	if len(errs) > 0 {
		return errs, nil
	}
	c.mu.Lock()
	s.EnrollKey = c.settings.EnrollKey
	s.Notify = c.settings.Notify // changed only by SaveNotify (the general form has no secrets)
	c.settings = s
	c.mu.Unlock()
	return nil, c.St.SetSetting("settings", s)
}

// RotateEnrollKey creates a new enrollment key for agents.
func (c *Core) RotateEnrollKey() (string, error) {
	c.mu.Lock()
	c.settings.EnrollKey = newKey()
	s := c.settings
	c.mu.Unlock()
	return s.EnrollKey, c.St.SetSetting("settings", s)
}

// InstanceName is the name of this installation (env wins).
func (c *Core) InstanceName() string {
	if c.Opt.Instance != "" {
		return c.Opt.Instance
	}
	return c.Settings().Instance
}

// PublicURL is the address agents use (env wins; "" = from the request).
func (c *Core) PublicURL() string {
	if c.Opt.PublicURL != "" {
		return strings.TrimRight(c.Opt.PublicURL, "/")
	}
	return c.Settings().PublicURL
}

// Event writes to the event log.
func (c *Core) Event(severity, source, title, body string) {
	if _, err := c.St.AddEvent(store.Event{TS: c.now().Unix(), Severity: severity, Source: source, Title: title, Body: body}); err != nil {
		log.Printf("event: %v", err)
	}
}

// ---- groups ----

func (c *Core) ensureDefaultGroup() error {
	var g model.Group
	err := c.St.Get(kindGroup, DefaultGroupID, &g)
	if err == nil {
		if g.Notes == oldDefaultNotes { // 0.1.20 and older: "Server" before the rename
			g.Notes = defaultNotes
			return c.St.Put(kindGroup, g.ID, g)
		}
		return nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	g = model.Group{ID: DefaultGroupID, Name: "Standard", Mode: model.ModeOff, Days: []int{}, Start: "03:00", Duration: 120,
		Reboot: model.RebootNever, Exclude: []string{}, Builtin: true,
		Notes: defaultNotes}
	return c.St.Put(kindGroup, g.ID, g)
}

const (
	defaultNotes    = "Neue Clients landen hier. Solange der Modus „Nur melden“ ist, installiert PK95 Patch nichts automatisch."
	oldDefaultNotes = "Neue Server landen hier. Solange der Modus „Nur melden“ ist, installiert PK95 Patch nichts automatisch."
)

// Groups lists all groups (default first).
func (c *Core) Groups() []model.Group {
	list, err := store.List[model.Group](c.St, kindGroup)
	if err != nil {
		log.Printf("groups: %v", err)
		return nil
	}
	slices.SortStableFunc(list, func(a, b model.Group) int {
		if a.Builtin != b.Builtin {
			if a.Builtin {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return list
}

// Group loads one group.
func (c *Core) Group(id string) (model.Group, error) {
	var g model.Group
	err := c.St.Get(kindGroup, id, &g)
	return g, err
}

// policyOf is the policy that applies to a host (the default one when its own is gone).
func (c *Core) policyOf(h model.Host) model.Group {
	g, err := c.Group(h.GroupID)
	if err != nil {
		g, _ = c.Group(DefaultGroupID)
	}
	return g
}

var hhmm = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// SaveGroup validates and stores a group (new when ID is empty).
func (c *Core) SaveGroup(g model.Group) (model.Group, map[string]string, error) {
	errs := map[string]string{}
	g.Name = strings.TrimSpace(g.Name)
	if g.Name == "" || len([]rune(g.Name)) > 60 {
		errs["name"] = "1 bis 60 Zeichen."
	}
	switch g.Mode {
	case model.ModeOff, model.ModeSecurity, model.ModeAll:
	default:
		errs["mode"] = "Bitte einen Modus wählen."
	}
	if !hhmm.MatchString(g.Start) {
		errs["start"] = "Uhrzeit als HH:MM, z. B. 03:00."
	}
	if g.Duration < 15 || g.Duration > 720 {
		errs["duration"] = "15 bis 720 Minuten."
	}
	if !validDays(g.Days) {
		errs["days"] = "Ungültiger Wochentag."
	}
	g.Days = normDays(g.Days)
	switch g.Reboot {
	case model.RebootNever, model.RebootNeeded:
	case "":
		g.Reboot = model.RebootNever
	default:
		errs["reboot"] = "Ungültige Auswahl."
	}
	ex := []string{}
	for _, e := range g.Exclude {
		for _, f := range strings.FieldsFunc(e, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
			if f == "" {
				continue
			}
			if d, ok := strings.CutPrefix(f, "docker:"); ok {
				if !dockerExclRe.MatchString(d) {
					errs["exclude"] = fmt.Sprintf("Ungültiger Eintrag „%s“: docker:projekt/dienst oder docker:image (Muster mit *).", f)
				}
			} else if a, ok := strings.CutPrefix(f, "app:"); ok {
				if !appExclRe.MatchString(a) {
					errs["exclude"] = fmt.Sprintf("Ungültiger Eintrag „%s“: app:wordpress, app:nextcloud, app:aio oder app:wordpress:/pfad.", f)
				}
			} else if !hostscript.ValidName(f) {
				errs["exclude"] = fmt.Sprintf("Ungültiger Eintrag „%s“: nur Paketnamen und Muster mit *.", f)
				continue
			}
			if !slices.Contains(ex, f) {
				ex = append(ex, f)
			}
		}
	}
	if len(ex) > 200 {
		errs["exclude"] = "Höchstens 200 Einträge."
	}
	g.Exclude = ex
	if g.Delay < 0 || g.Delay > 60 {
		errs["delay"] = "0 bis 60 Tage."
	}
	if g.After == "" {
		g.AfterDays = 0
	} else {
		if msg := c.checkRing(g); msg != "" {
			errs["after"] = msg
		}
		if g.AfterDays < 1 || g.AfterDays > 60 {
			errs["after_days"] = "1 bis 60 Tage."
		}
	}
	switch g.Winget {
	case "", "always", "never":
	default:
		errs["winget"] = "Ungültige Auswahl."
	}
	switch g.Apps {
	case "", model.AppCore, model.AppAll:
	default:
		errs["apps"] = "Ungültige Auswahl."
	}
	if g.Docker != "" && g.Docker != "update" {
		errs["docker"] = "Ungültige Auswahl."
	}
	// own windows of the container and the application updates
	for _, l := range lanes {
		own, days, start, dur := &g.DockerOwn, &g.DockerDays, &g.DockerStart, &g.DockerDuration
		if l == laneApps {
			own, days, start, dur = &g.AppsOwn, &g.AppsDays, &g.AppsStart, &g.AppsDuration
		}
		if !l.own(g) {
			*own, *days, *start, *dur = false, nil, "", 0
			if l.on(g) && g.Mode == model.ModeOff {
				errs[l.kind+"_own"] = "Bei „Nur melden“ gibt es kein Paket-Fenster – bitte ein eigenes Zeitfenster für die " + l.label + " wählen."
			}
			continue
		}
		if !hhmm.MatchString(*start) {
			errs[l.kind+"_start"] = "Uhrzeit als HH:MM, z. B. 04:00."
		}
		if *dur < 15 || *dur > 720 {
			errs[l.kind+"_duration"] = "15 bis 720 Minuten."
		}
		if !validDays(*days) {
			errs[l.kind+"_days"] = "Ungültiger Wochentag."
		}
		*days = normDays(*days)
	}
	switch g.FullUpgrade {
	case "", model.FullSafe, model.FullRemove:
	default:
		errs["full_upgrade"] = "Ungültige Auswahl."
	}
	g.Notes = strings.TrimSpace(g.Notes)
	if len([]rune(g.Notes)) > 2000 {
		errs["notes"] = "Höchstens 2000 Zeichen."
	}
	if len(errs) > 0 {
		return g, errs, nil
	}
	if g.ID == "" {
		g.ID = NewID()
		g.Builtin = false
	} else {
		old, err := c.Group(g.ID)
		if err != nil {
			return g, nil, err
		}
		g.Builtin = old.Builtin
	}
	return g, nil, c.St.Put(kindGroup, g.ID, g)
}

// validDays: 0 (Sunday) to 6. Dropping another number could leave no day, and that means daily.
func validDays(days []int) bool {
	return !slices.ContainsFunc(days, func(d int) bool { return d < 0 || d > 6 })
}

// normDays: valid weekdays, sorted, without duplicates; all seven = empty (every day).
func normDays(in []int) []int {
	days := []int{}
	for _, d := range in {
		if d >= 0 && d <= 6 && !slices.Contains(days, d) {
			days = append(days, d)
		}
	}
	slices.Sort(days)
	if len(days) == 7 {
		days = []int{}
	}
	return days
}

// DeleteGroup removes a group; its hosts move to the default group.
func (c *Core) DeleteGroup(id string) error {
	g, err := c.Group(id)
	if err != nil {
		return err
	}
	if g.Builtin {
		return errors.New("Die Standardgruppe kann nicht gelöscht werden.")
	}
	if f := c.ringFollowers(id); len(f) > 0 {
		return fmt.Errorf("Die Richtlinie %s kommt im Rollout nach dieser – dort zuerst ändern.", strings.Join(f, ", "))
	}
	c.hostMu.Lock()
	defer c.hostMu.Unlock()
	for _, h := range c.Hosts() {
		if h.GroupID == id {
			h.GroupID = DefaultGroupID
			if err := c.St.Put(kindHost, h.ID, h); err != nil {
				return err
			}
		}
	}
	return c.St.Delete(kindGroup, id)
}

// ---- hosts ----

// Hosts lists all hosts.
func (c *Core) Hosts() []model.Host {
	list, err := store.List[model.Host](c.St, kindHost)
	if err != nil {
		log.Printf("hosts: %v", err)
		return nil
	}
	return list
}

// Host loads one host.
func (c *Core) Host(id string) (model.Host, error) {
	var h model.Host
	err := c.St.Get(kindHost, id, &h)
	return h, err
}

// State loads the state of a host (empty when never scanned).
func (c *Core) State(id string) HostState {
	var s HostState
	if err := c.St.Get(kindState, id, &s); err != nil && !errors.Is(err, store.ErrNotFound) {
		log.Printf("state %s: %v", id, err)
	}
	return s
}

func (c *Core) putState(id string, s HostState) {
	if err := c.St.Put(kindState, id, s); err != nil {
		log.Printf("state %s: %v", id, err)
	}
}

// updateState applies fn to the state of a host under the host lock.
func (c *Core) updateState(id string, fn func(*HostState)) HostState {
	c.hostMu.Lock()
	defer c.hostMu.Unlock()
	s := c.State(id)
	if _, err := c.Host(id); err != nil {
		return s // deleted meanwhile: do not bring its state back
	}
	fn(&s)
	c.putState(id, s)
	return s
}

var hostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.\-]*[A-Za-z0-9])?$|^\[?[0-9A-Fa-f:.]+\]?$`)
var userRe = regexp.MustCompile(`^[a-z_][a-z0-9_.-]{0,31}$`)

// SaveHost validates and stores a host. New SSH hosts are created here; agent hosts come from
// the registration, so only their name, group, notes and the disabled flag can change.
func (c *Core) SaveHost(h model.Host) (model.Host, map[string]string, error) {
	errs := map[string]string{}
	h.Name = strings.TrimSpace(h.Name)
	h.Address = strings.TrimSpace(h.Address)
	h.User = strings.TrimSpace(h.User)
	h.Notes = strings.TrimSpace(h.Notes)
	h.Site = strings.Join(strings.Fields(h.Site), " ")
	if len([]rune(h.Site)) > 80 {
		errs["site"] = "Höchstens 80 Zeichen."
	}
	if len([]rune(h.Name)) > 80 {
		errs["name"] = "Höchstens 80 Zeichen."
	}
	if h.GroupID == "" {
		h.GroupID = DefaultGroupID
	}
	if _, err := c.Group(h.GroupID); err != nil {
		errs["group_id"] = "Unbekannte Gruppe."
	}
	if len([]rune(h.Notes)) > 2000 {
		errs["notes"] = "Höchstens 2000 Zeichen."
	}
	c.hostMu.Lock()
	defer c.hostMu.Unlock()
	var old model.Host
	isNew := h.ID == ""
	if !isNew {
		var err error
		if old, err = c.Host(h.ID); err != nil {
			return h, nil, err
		}
		h.Transport, h.Created, h.AgentID, h.AgentVersion, h.LastSeen = old.Transport, old.Created, old.AgentID, old.AgentVersion, old.LastSeen
	}
	// the pinned host key never comes from a request: ResetHostKey or a new address clears it
	h.HostKey = old.HostKey
	if isNew && h.Transport != model.TransportSSH && !(c.Opt.Demo && h.Transport == model.TransportDemo) {
		errs["transport"] = "Agents melden sich selbst an – Befehl unter „Agents“."
	}
	if h.Transport == model.TransportSSH {
		if h.Address == "" || len(h.Address) > 253 || !hostRe.MatchString(h.Address) {
			errs["address"] = "Hostname oder IP-Adresse."
		}
		if h.Port < 1 || h.Port > 65535 {
			errs["port"] = "1 bis 65535."
		}
		if h.User == "" {
			h.User = "root"
		}
		if !userRe.MatchString(h.User) {
			errs["user"] = "Gültiger Linux-Benutzername, z. B. root."
		}
		if h.User == "root" {
			h.Sudo = false
		}
		if !isNew && (old.Address != h.Address || old.Port != h.Port) {
			h.HostKey = "" // another machine: trust its key on first contact again
		}
	} else {
		h.Address, h.Port, h.User, h.Sudo = old.Address, 0, "", false
	}
	if h.Name == "" {
		h.Name = firstNonEmpty(h.Address, old.Name, "Client")
	}
	if len(errs) > 0 {
		return h, errs, nil
	}
	if isNew {
		h.ID, h.Created = NewID(), c.now().Unix()
	}
	if err := c.St.Put(kindHost, h.ID, h); err != nil {
		return h, nil, err
	}
	if h.Disabled && !old.Disabled && !isNew {
		if n, err := c.St.CancelHostJobs(h.ID); err == nil && n > 0 {
			c.Event("info", h.Name, "Client deaktiviert", plural(n, "wartender Auftrag", "wartende Aufträge")+" abgebrochen.")
		}
	}
	return h, nil, nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// ResetHostKey forgets the pinned SSH host key (the next contact pins the new one).
func (c *Core) ResetHostKey(id string) error {
	c.hostMu.Lock()
	defer c.hostMu.Unlock()
	h, err := c.Host(id)
	if err != nil {
		return err
	}
	h.HostKey = ""
	return c.St.Put(kindHost, id, h)
}

// SetGroup moves hosts to a group.
func (c *Core) SetGroup(ids []string, groupID string) error {
	if _, err := c.Group(groupID); err != nil {
		return err
	}
	c.hostMu.Lock()
	defer c.hostMu.Unlock()
	for _, id := range ids {
		h, err := c.Host(id)
		if err != nil {
			return err
		}
		h.GroupID = groupID
		if err := c.St.Put(kindHost, id, h); err != nil {
			return err
		}
	}
	return nil
}

// SetSite sets the site of hosts ("" removes it).
func (c *Core) SetSite(ids []string, site string) error {
	site = strings.Join(strings.Fields(site), " ")
	if len([]rune(site)) > 80 {
		return errors.New("Höchstens 80 Zeichen.")
	}
	c.hostMu.Lock()
	defer c.hostMu.Unlock()
	for _, id := range ids {
		h, err := c.Host(id)
		if err != nil {
			return err
		}
		h.Site = site
		if err := c.St.Put(kindHost, id, h); err != nil {
			return err
		}
	}
	return nil
}

// DeleteHost removes a host with its state, jobs and agent token.
func (c *Core) DeleteHost(id string) error {
	h, err := c.Host(id)
	if err != nil {
		return err
	}
	c.hostMu.Lock()
	defer c.hostMu.Unlock()
	c.mu.Lock()
	delete(c.risks, id)
	c.mu.Unlock()
	for _, err := range []error{c.St.Delete(kindHost, id), c.St.Delete(kindState, id), c.St.Delete(kindRisk, id), c.St.Delete(kindPkgs, id),
		c.St.DeleteHostJobs(id), c.St.DeletePkgEvents(id), c.St.DeleteAgentToken(id)} {
		if err != nil {
			return err
		}
	}
	c.wake(id)
	c.Event("info", h.Name, "Client entfernt", "")
	return nil
}

// ---- agents ----

// ErrBadKey: the enrollment key is wrong.
var ErrBadKey = errors.New("Registrierungsschlüssel ungültig")

// ErrKnownAgent: the machine already has a host and the request does not prove to be its agent.
var ErrKnownAgent = errors.New("Dieser Client ist schon angemeldet. In PK95 Patch beim Client unter „Bearbeiten“ den Agent-Zugang zurücksetzen (oder den Client entfernen), dann erneut installieren.")

// RegisterAgent enrolls an agent. A machine that registered before keeps its host and gets a new
// token – with its current token, or after the user reset the access (ResetAgent). The
// enrollment key alone is not enough: everybody who installs agents has it.
func (c *Core) RegisterAgent(r model.AgentRegister) (model.AgentRegistered, error) {
	if r.Key == "" || subtle.ConstantTimeCompare([]byte(r.Key), []byte(c.Settings().EnrollKey)) != 1 {
		return model.AgentRegistered{}, ErrBadKey
	}
	r.AgentID = clipStr(strings.TrimSpace(r.AgentID), 128)
	r.Hostname = clipStr(strings.TrimSpace(r.Hostname), 120)
	r.Version = clipStr(strings.TrimSpace(r.Version), 40)
	if r.AgentID == "" {
		return model.AgentRegistered{}, errors.New("agent_id fehlt")
	}
	h, found, tok, err := c.enroll(r)
	if errors.Is(err, ErrKnownAgent) {
		c.enrollRefused(h)
	}
	if err != nil {
		return model.AgentRegistered{}, err
	}
	if found {
		c.Event("info", h.Name, "Agent neu registriert", "Der Agent hat sich erneut angemeldet und neue Zugangsdaten erhalten.")
	} else {
		c.Alert("agent", "info", h.Name, "Neuer Client über den Agent", "Er steht in der Gruppe „Standard“ (nur melden). Die erste Prüfung startet sofort.")
	}
	_, _ = c.Enqueue(h.ID, model.JobScan, model.JobParams{}, "Anmeldung")
	return model.AgentRegistered{HostID: h.ID, Token: tok}, nil
}

// enroll finds or creates the host of a registration and gives it a new token.
func (c *Core) enroll(r model.AgentRegister) (h model.Host, found bool, tok string, err error) {
	c.hostMu.Lock()
	defer c.hostMu.Unlock()
	for _, x := range c.Hosts() {
		if x.Transport == model.TransportAgent && x.AgentID == r.AgentID {
			h, found = x, true
			break
		}
	}
	now := c.now().Unix()
	if found {
		has, err := c.St.HasAgentToken(h.ID)
		if err != nil {
			return h, true, "", err
		}
		if id, err := c.St.AgentHost(r.Token); has && (err != nil || id != h.ID) {
			return h, true, "", ErrKnownAgent
		}
	} else {
		h = model.Host{ID: NewID(), Name: firstNonEmpty(r.Hostname, "Client"), Transport: model.TransportAgent,
			GroupID: DefaultGroupID, AgentID: r.AgentID, Created: now}
	}
	h.AgentVersion, h.LastSeen = r.Version, now
	if err := c.St.Put(kindHost, h.ID, h); err != nil {
		return h, found, "", err
	}
	tok = "pk95a_" + NewID() + NewID() + NewID()
	return h, found, tok, c.St.SetAgentToken(h.ID, tok)
}

// enrollRefused reports a refused registration (at most once an hour per host).
func (c *Core) enrollRefused(h model.Host) {
	now := c.now().Unix()
	c.mu.Lock()
	last := c.refused[h.ID]
	if now-last >= 3600 {
		c.refused[h.ID] = now
	}
	c.mu.Unlock()
	if now-last < 3600 {
		return
	}
	c.Alert("agent_refused", "warning", h.Name, "Anmeldung abgelehnt: Client schon vorhanden",
		"Ein Agent wollte sich mit dem Anmeldeschlüssel als dieser Client anmelden. Hast du den Agent neu installiert: beim Client unter „Bearbeiten“ den Agent-Zugang zurücksetzen. "+
			"Geklonte VMs brauchen eine eigene Maschinen-ID. Sonst den Anmeldeschlüssel unter „Agents & SSH“ neu erzeugen.")
}

// ResetAgent revokes the access of an agent: the machine may register again.
func (c *Core) ResetAgent(id string) error {
	h, err := c.Host(id)
	if err != nil {
		return err
	}
	if h.Transport != model.TransportAgent {
		return errors.New("Dieser Client hat keinen Agent.")
	}
	if err := c.St.DeleteAgentToken(id); err != nil {
		return err
	}
	c.mu.Lock()
	delete(c.refused, id)
	c.mu.Unlock()
	c.Event("info", h.Name, "Agent-Zugang zurückgesetzt", "Der Client kann sich mit dem Anmeldeschlüssel neu anmelden.")
	return nil
}

func clipStr(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// AgentSeen records a poll of an agent (persisted at most every 2 minutes).
func (c *Core) AgentSeen(hostID, version string) {
	now := c.now().Unix()
	c.mu.Lock()
	last := c.seen[hostID]
	c.seen[hostID] = now
	verAt := c.verAt[hostID]
	c.mu.Unlock()
	if now-last < 120 && (version == "" || now-verAt < 600) {
		return
	}
	c.hostMu.Lock()
	defer c.hostMu.Unlock()
	h, err := c.Host(hostID)
	if err != nil {
		return
	}
	if now-h.LastSeen < 120 && (version == "" || version == h.AgentVersion) {
		return
	}
	h.LastSeen = now
	old := h.AgentVersion
	if version != "" {
		h.AgentVersion = clipStr(version, 40)
	}
	_ = c.St.Put(kindHost, hostID, h)
	if old != h.AgentVersion {
		c.mu.Lock()
		if c.verAt == nil {
			c.verAt = map[string]int64{}
		}
		c.verAt[hostID] = now
		c.mu.Unlock()
	}
	if old != "" && version != "" && old != h.AgentVersion {
		c.Event("info", h.Name, "Agent aktualisiert", "Version "+old+" → "+h.AgentVersion)
		c.mu.Lock()
		delete(c.updErr, hostID)
		c.mu.Unlock()
	}
}

// AgentUpdateFailed records a failed self-update of an agent (one event per message).
func (c *Core) AgentUpdateFailed(hostID, msg string) {
	msg = clipStr(strings.TrimSpace(msg), 500)
	c.mu.Lock()
	if c.updErr == nil {
		c.updErr = map[string]string{}
	}
	if c.updErrAt == nil {
		c.updErrAt = map[string]int64{}
	}
	now := c.now().Unix()
	quiet := c.updErr[hostID] == msg || now-c.updErrAt[hostID] < 3600 // at most one per hour
	c.updErr[hostID] = msg
	if !quiet {
		c.updErrAt[hostID] = now
	}
	c.mu.Unlock()
	if quiet {
		return
	}
	if h, err := c.Host(hostID); err == nil {
		c.Alert("agent", "warning", h.Name, "Agent-Aktualisierung fehlgeschlagen", msg)
	}
}

// lastSeen of an agent host (memory first).
func (c *Core) lastSeen(h model.Host) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return max(c.seen[h.ID], h.LastSeen)
}
