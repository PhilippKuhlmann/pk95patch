package core

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strings"
	"time"

	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
	"pk95patch/internal/registry"
)

// Docker containers: scans report them; the risk worker asks the registries for the current
// digest of each image tag (cached 6 h) and compares it with the local image. Compose services
// can be updated (job "docker": pull + up -d); containers started with "docker run" are shown
// only – recreating them needs their original options.

// Registry resolves the current digest of an image tag (registry.Client; tests use a fake).
type Registry interface {
	Digest(ctx context.Context, image string) (string, error)
	// Facts: version and build time of the image with that digest.
	Facts(ctx context.Context, image, digest string) (registry.Facts, error)
}

// ImageCheck is what the registry said about an image (Risk.Docker).
type ImageCheck struct {
	Image  string `json:"image"`
	Remote string `json:"remote,omitempty"` // digest of the tag at the registry
	Error  string `json:"error,omitempty"`
	Pinned bool   `json:"pinned,omitempty"`
	Auth   bool   `json:"auth,omitempty"` // private registry
	// New: what the image at the registry says about itself (only asked when it is newer).
	New *registry.Facts `json:"new,omitempty"`
}

const (
	ttlRegistry = 6 * time.Hour
	// ttlRegistryDown: a registry that gave no answer is left alone for this time.
	ttlRegistryDown = 10 * time.Minute
	// ttlImageFacts: a digest always means the same image. Without an answer we ask again after ttlRegistry.
	ttlImageFacts = 90 * 24 * time.Hour
)

// registryBudget bounds the lookups for one host: one worker assesses all hosts, and the names of
// the registries come from the clients. What is left follows next time.
var registryBudget = 2 * time.Minute

// dockerExclRe: the part after "docker:" of a container exclusion (project/service or image).
var dockerExclRe = regexp.MustCompile(`^[A-Za-z0-9*][A-Za-z0-9._*/:@-]{0,199}$`)

// PkgExcludes: the exclusions of a policy that are package patterns (not "docker:…", "app:…").
func PkgExcludes(ex []string) []string {
	out := []string{}
	for _, e := range ex {
		if !strings.HasPrefix(e, "docker:") && !strings.HasPrefix(e, "app:") {
			out = append(out, e)
		}
	}
	return out
}

// checkImages asks the registries about the images of a host's containers.
func (c *Core) checkImages(ctx context.Context, cts []hostscript.Container) []ImageCheck {
	var out []ImageCheck
	seen := map[string]bool{}
	ctx, cancel := context.WithTimeout(ctx, registryBudget)
	defer cancel()
	for _, ct := range cts {
		if seen[ct.Image] || ct.Image == "" {
			continue
		}
		seen[ct.Image] = true
		ic := ImageCheck{Image: ct.Image}
		key := "reg:" + ct.Image
		var cached ImageCheck
		if ok, _ := c.St.CacheGet(key, ttlRegistry, &cached); ok {
			cached.New = c.imageFacts(ctx, cached, cts)
			out = append(out, cached)
			continue
		}
		var d string
		var err error
		downKey, down := "", ""
		if ref, perr := registry.Parse(ct.Image); perr == nil {
			downKey = "regdown:" + ref.Registry
		}
		if ctx.Err() != nil {
			err = errors.New("Zeit für die Abfrage der Registries abgelaufen – folgt beim nächsten Abgleich")
		} else if ok, _ := c.St.CacheGet(downKey, ttlRegistryDown, &down); ok {
			err = errors.New(down)
		} else if d, err = c.Registry.Digest(ctx, ct.Image); errors.Is(err, registry.ErrUnreachable) && ctx.Err() == nil {
			_ = c.St.CachePut(downKey, clipStr(err.Error(), maxMessage)) // not when our own time was up
		}
		switch {
		case err == nil:
			ic.Remote = d
		case errors.Is(err, registry.ErrPinned):
			ic.Pinned = true
		case errors.Is(err, registry.ErrAuth):
			ic.Auth = true
		default:
			ic.Error = clipStr(err.Error(), maxMessage) // may quote the registry
		}
		if ic.Error == "" {
			_ = c.St.CachePut(key, ic)
			ic.New = c.imageFacts(ctx, ic, cts)
		}
		out = append(out, ic)
	}
	return out
}

// imageFacts asks for the version of a newer image, when one of the containers runs an older one
// (Docker Hub counts it as a pull). nil = nothing known.
func (c *Core) imageFacts(ctx context.Context, ic ImageCheck, cts []hostscript.Container) *registry.Facts {
	if ic.Remote == "" || !slices.ContainsFunc(cts, func(ct hostscript.Container) bool { return ct.Image == ic.Image && outdated(ct, ic.Remote) }) {
		return nil
	}
	ref, err := registry.Parse(ic.Image)
	if err != nil {
		return nil
	}
	var got struct {
		registry.Facts
		Failed bool `json:"failed,omitempty"`
	}
	key := "regimg2:" + // "regimg:" may hold the version of ubuntu
		ref.Registry + "/" + ref.Repo + "@" + ic.Remote
	ok, _ := c.St.CacheGet(key, ttlImageFacts, &got)
	if ok && got.Failed {
		ok, _ = c.St.CacheGet(key, ttlRegistry, &got)
	}
	if !ok {
		if ctx.Err() != nil {
			return nil
		}
		f, err := c.Registry.Facts(ctx, ic.Image, ic.Remote)
		if err != nil && ctx.Err() != nil {
			return nil // our own time was up
		}
		got.Facts, got.Failed = f, err != nil
		_ = c.St.CachePut(key, got)
	}
	if got.Facts == (registry.Facts{}) {
		return nil
	}
	return &got.Facts
}

// outdated: the container's image came from a registry and is not the one the tag means now.
func outdated(ct hostscript.Container, remote string) bool {
	return len(ct.Digests) > 0 && !slices.ContainsFunc(ct.Digests, func(d string) bool { return strings.HasSuffix(d, "@"+remote) })
}

// Container states for the UI.
const (
	CtUpdate    = "update"    // a newer image exists
	CtCurrent   = "current"   // up to date
	CtPinned    = "pinned"    // fixed by digest
	CtPrivate   = "private"   // registry wants a login
	CtLocal     = "local"     // built locally, no registry digest
	CtUnknown   = "unknown"   // check failed
	CtUnchecked = "unchecked" // not checked (yet, or online lookups are off)
)

// ContainerView is a container with its update state.
type ContainerView struct {
	HostID  string `json:"host_id,omitempty"`
	Host    string `json:"host,omitempty"`
	Name    string `json:"name"`
	Image   string `json:"image"`
	State   string `json:"state"`
	Project string `json:"project,omitempty"`
	Service string `json:"service,omitempty"`
	// Target: "project/service" when the container can be updated (Compose).
	Target string `json:"target,omitempty"`
	Update string `json:"update"`
	Detail string `json:"detail,omitempty"`
	// Version and Built: the image in use; New…: the one an update brings. All by the image's own
	// account, each may be missing.
	Version    string `json:"version,omitempty"`
	Built      int64  `json:"built,omitempty"`
	NewVersion string `json:"new_version,omitempty"`
	NewBuilt   int64  `json:"new_built,omitempty"`
}

// containerViews combines the scan and the registry checks of a host.
func containerViews(inv hostscript.Inventory, checks []ImageCheck) []ContainerView {
	out := []ContainerView{}
	for _, ct := range inv.Docker {
		v := ContainerView{Name: ct.Name, Image: ct.Image, State: ct.State, Project: ct.Project, Service: ct.Service, Update: CtUnchecked}
		if t := ct.Project + "/" + ct.Service; ct.Project != "" && hostscript.ValidComposeTarget(t) && !aioContainer(ct.Name) {
			v.Target = t
		}
		f := registry.MakeFacts(ct.Image, ct.Facts, ct.Facts["created"])
		v.Version, v.Built = f.Version, f.Created
		i := slices.IndexFunc(checks, func(x ImageCheck) bool { return x.Image == ct.Image })
		switch {
		case i < 0:
		case checks[i].Pinned:
			v.Update = CtPinned
		case checks[i].Auth:
			v.Update, v.Detail = CtPrivate, "Registry verlangt eine Anmeldung – nicht prüfbar"
		case checks[i].Error != "":
			v.Update, v.Detail = CtUnknown, checks[i].Error
		case len(ct.Digests) == 0:
			v.Update, v.Detail = CtLocal, "lokal gebautes Image – kein Vergleich möglich"
		case !outdated(ct, checks[i].Remote):
			v.Update = CtCurrent
		default:
			v.Update = CtUpdate
			if n := checks[i].New; n != nil {
				v.NewVersion, v.NewBuilt = n.Version, n.Created
			}
		}
		if aioContainer(ct.Name) {
			// Nextcloud AIO renews its containers itself (application "Nextcloud AIO")
			v.Detail = "wird über Nextcloud AIO aktualisiert"
		}
		out = append(out, v)
	}
	slices.SortStableFunc(out, func(a, b ContainerView) int { return byUpdateThen(a, b, a.Name, b.Name) })
	return out
}

// byUpdateThen sorts containers with a newer image first, then by the keys.
func byUpdateThen(a, b ContainerView, ka, kb string) int {
	if (a.Update == CtUpdate) != (b.Update == CtUpdate) {
		if a.Update == CtUpdate {
			return -1
		}
		return 1
	}
	return strings.Compare(ka, kb)
}

// Containers lists the containers of all hosts (newer images first).
func (c *Core) Containers() []ContainerView {
	out := []ContainerView{}
	for _, h := range c.Hosts() {
		if h.Disabled {
			continue
		}
		for _, v := range containerViews(c.State(h.ID).Inv, c.HostRisk(h.ID).Docker) {
			v.HostID, v.Host = h.ID, h.Name
			out = append(out, v)
		}
	}
	slices.SortStableFunc(out, func(a, b ContainerView) int { return byUpdateThen(a, b, a.Host+"/"+a.Name, b.Host+"/"+b.Name) })
	return out
}

// dockerUpdates counts the containers with a newer image that PK95 Patch can install (HostRow): one
// started with "docker run" is listed, but would keep its client "not up to date" for ever.
func dockerUpdates(inv hostscript.Inventory, checks []ImageCheck) int {
	n := 0
	for _, v := range containerViews(inv, checks) {
		if v.Update == CtUpdate && v.Target != "" {
			n++
		}
	}
	return n
}

// DockerParams checks the requested Compose services against the last scan.
func (c *Core) DockerParams(hostID string, targets []string) (model.JobParams, error) {
	p := model.JobParams{Targets: targets}
	if err := hostscript.Validate(model.JobDocker, p); err != nil {
		return p, err
	}
	known := map[string]bool{}
	for _, v := range containerViews(c.State(hostID).Inv, nil) {
		if v.Target != "" {
			known[v.Target] = true
		}
	}
	for _, t := range targets {
		if !known[t] {
			return p, fmt.Errorf("%s ist kein Compose-Dienst dieses Clients (laut letzter Prüfung).", t)
		}
	}
	return p, nil
}

// policyTargets: the Compose services a policy updates (newer image, not excluded).
func policyTargets(g model.Group, views []ContainerView) []string {
	var out []string
	if g.Docker == "" {
		return out
	}
	for _, v := range views {
		if v.Update != CtUpdate || v.Target == "" || slices.Contains(out, v.Target) {
			continue
		}
		repo, _, _ := strings.Cut(v.Image, ":")
		if MatchAny("docker:"+v.Target, g.Exclude) || MatchAny("docker:"+v.Image, g.Exclude) || MatchAny("docker:"+repo, g.Exclude) {
			continue
		}
		out = append(out, v.Target)
	}
	return out
}

// Lanes: the container updates and the web application updates each run either in the package
// window after the package run, or in their own window (whatever Mode says) – once per window
// (HostState.DockerWindow / AppsWindow).
type lane struct {
	kind  string // "docker" or "apps" (calendar entry kind, field prefix)
	label string // German, for triggers and messages
}

var (
	laneDocker = lane{"docker", "Container"}
	laneApps   = lane{"apps", "Anwendungen"}
	lanes      = []lane{laneDocker, laneApps}
)

// on: the policy updates this lane automatically.
func (l lane) on(g model.Group) bool {
	if l == laneApps {
		return g.Apps != ""
	}
	return g.Docker != ""
}

// own: the lane runs in its own window.
func (l lane) own(g model.Group) bool {
	if l == laneApps {
		return g.Apps != "" && g.AppsOwn
	}
	return g.Docker != "" && g.DockerOwn
}

// window is the lane's own window as a group (for WindowAt and NextWindow).
func (l lane) window(g model.Group) model.Group {
	w := model.Group{ID: g.ID, Name: g.Name, Mode: model.ModeAll, Days: g.DockerDays, Start: g.DockerStart, Duration: g.DockerDuration}
	if l == laneApps {
		w.Days, w.Start, w.Duration = g.AppsDays, g.AppsStart, g.AppsDuration
	}
	return w
}

// OwnWindow is the own window of the container ("docker") or application ("apps") updates of a
// policy (ok: it has one).
func OwnWindow(g model.Group, kind string) (model.Group, bool) {
	for _, l := range lanes {
		if l.kind == kind && l.own(g) {
			return l.window(g), true
		}
	}
	return model.Group{}, false
}

// done is the start of the window the lane was last handled in.
func (l lane) done(st HostState) int64 {
	if l == laneApps {
		return st.AppsWindow
	}
	return st.DockerWindow
}

func (l lane) mark(s *HostState, start int64) {
	if l == laneApps {
		s.AppsWindow = start
	} else {
		s.DockerWindow = start
	}
}

// present: the host has something of this lane (containers, web applications).
func (l lane) present(inv hostscript.Inventory) bool {
	if l == laneApps {
		return len(inv.Apps) > 0
	}
	return len(inv.Docker) > 0
}

// count: how many updates the policy would queue now.
func (c *Core) laneCount(l lane, h model.Host, g model.Group, st HostState) int {
	if l == laneApps {
		return len(policyApps(g, appViews(st.Inv, c.HostRisk(h.ID))))
	}
	return len(policyTargets(g, containerViews(st.Inv, c.HostRisk(h.ID).Docker)))
}

// policyLane queues the updates of a lane once per window.
func (c *Core) policyLane(l lane, h model.Host, g model.Group, st HostState, start time.Time, end int64, trigger string) bool {
	if !l.on(g) || l.done(st) == start.Unix() {
		return false
	}
	c.updateState(h.ID, func(s *HostState) { l.mark(s, start.Unix()) })
	if l == laneApps {
		return c.queuePolicyApps(h, g, st, end, trigger)
	}
	targets := policyTargets(g, containerViews(st.Inv, c.HostRisk(h.ID).Docker))
	if len(targets) == 0 {
		return false
	}
	p, err := c.DockerParams(h.ID, targets)
	if err == nil {
		_, err = c.EnqueueUntil(h.ID, model.JobDocker, p, trigger, end)
	}
	if err != nil {
		log.Printf("policy docker %s: %v", h.Name, err)
		return false
	}
	return true
}

// afterPackages queues the lanes that run in the package window, after its package run.
func (c *Core) afterPackages(h model.Host, g model.Group, st HostState, start time.Time, end int64, trigger string) bool {
	queued := false
	for _, l := range lanes {
		if !l.own(g) && c.policyLane(l, h, g, st, start, end, trigger) {
			queued = true
		}
	}
	return queued
}

// ownWindows handles the policy's own container and application windows.
func (c *Core) ownWindows(h model.Host, g model.Group, st HostState, now time.Time) bool {
	for _, l := range lanes {
		if c.laneOwn(l, h, g, st, now) {
			return true
		}
	}
	return false
}

// laneOwn handles a lane's own window (independent of the package mode): a fresh scan first
// when the last one is older than 2 hours, then the updates once.
func (c *Core) laneOwn(l lane, h model.Host, g model.Group, st HostState, now time.Time) bool {
	if !l.own(g) || !l.present(st.Inv) || c.frozenAt(g, now) != nil {
		return false
	}
	lw := l.window(g)
	start, in := WindowAt(lw, now)
	if !in || l.done(st) == start.Unix() {
		return false
	}
	if c.agentSilent(h, now) {
		return false
	}
	end := start.Add(time.Duration(lw.Duration) * time.Minute).Unix()
	trigger := "Richtlinie „" + g.Name + "“ (" + l.label + ")"
	if st.Scanned == 0 || now.Sub(time.Unix(st.Scanned, 0)) > 2*time.Hour {
		if st.LastTry > 0 && now.Sub(time.Unix(st.LastTry, 0)) < 15*time.Minute {
			return false
		}
		c.updateState(h.ID, func(s *HostState) { s.LastTry = now.Unix() })
		_, err := c.EnqueueUntil(h.ID, model.JobScan, model.JobParams{}, trigger, end)
		return err == nil
	}
	return c.policyLane(l, h, g, st, start, end, trigger)
}

// laneNext is the start of the next own window of a lane (zero: none or not own); freeze
// periods move it.
func (c *Core) laneNext(l lane, g model.Group, st HostState, now time.Time) time.Time {
	if !l.own(g) {
		return time.Time{}
	}
	lw := l.window(g)
	t := NextWindow(lw, now)
	for i := 0; i < 400 && !t.IsZero() && (t.Unix() == l.done(st) || c.frozenAt(g, t) != nil); i++ {
		t = NextWindow(lw, t.Add(time.Duration(max(lw.Duration, 1))*time.Minute))
	}
	return t
}

// dockerSummary: "2 Container aktualisiert" and the failures.
func dockerSummary(list []hostscript.DockerUpdated) (string, []string) {
	ok := 0
	var bad []string
	for _, d := range list {
		if d.OK {
			ok++
		} else {
			bad = append(bad, d.Target+": "+firstNonEmpty(d.Detail, "fehlgeschlagen"))
		}
	}
	return plural(ok, "Container", "Container") + " aktualisiert", bad
}
