// Package fake provides the demo mode (PK95PATCH_DEMO=1): simulated hosts whose scans,
// upgrades and reboots produce the same script output as real hosts, so the whole parsing
// and assessment path runs. The package versions are real ones, so the online lookups
// (OSV, endoflife.date) find real vulnerabilities.
package fake

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"pk95patch/internal/core"
	"pk95patch/internal/model"
	"pk95patch/internal/registry"
)

type pkg struct{ name, version, source, srcVersion, arch string }

type upg struct {
	name, new, origin string
	security          bool
	advisory, sev     string // dnf, Windows (KB, severity)
	title             string // Windows
}

// demoSite: the site of a demo host.
func demoSite(name string) string {
	switch {
	case strings.HasPrefix(name, "web"), strings.HasPrefix(name, "mail"):
		return "Rechenzentrum Köln"
	case strings.HasPrefix(name, "db"):
		return "Filiale Bonn"
	case strings.HasPrefix(name, "win-"):
		return "Büro Düsseldorf"
	case strings.HasPrefix(name, "legacy"):
		return ""
	}
	return "Serverraum"
}

type simHost struct {
	id, name, group string
	osRelease       string
	hostname        string
	kernel          string
	pm              string
	uptime          int64
	installed       []pkg
	upgradable      []upg
	reboot          bool
	newKernel       string
	auto            []string
	failNext        bool
	pve             string              // lines of the @@pve section (Proxmox VE nodes)
	repoIssues      []string            // @@repoissues
	keptBack        []upg               // held back by apt: need new packages or removals (full-upgrade)
	fullRemove      []string            // packages a full-upgrade removes
	restart         []string            // services still running replaced code
	services        map[string][]string // package → services using it (restart simulation)
	// Proxmox VE simulation (node set): the @@pve, @@pvenodes and @@guests sections are computed.
	node, cluster, pveVersion string
	ceph, qdevice             bool
	replication               int
	guests                    []simGuest
	r                         *Runner
	containers                []simContainer
	hooks                     []string // "phase\tname" of the admin's scripts
	apps                      []simApp
	runs, changes             []string // @@pkglog of this run of the demo
	// the sample past of the public demo (public.go)
	first map[string]string // package → version it was installed with ("" = came with an update)
	age   int               // days since the installation (0 = 64)
}

// simApp is a web application of a simulated host (WordPress, Nextcloud, Nextcloud AIO).
type simApp struct {
	kind, path, version, owner, newV string
	plugins, themes                  int // -1 = not known
	note, name                       string
}

func (h *simHost) appLines() string {
	var b strings.Builder
	d := func(s string) string { return map[bool]string{true: "-", false: s}[s == ""] }
	n := func(i int) string { return map[bool]string{true: "-", false: strconv.Itoa(i)}[i < 0] }
	for _, a := range h.apps {
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", a.kind, d(a.path), d(a.version), d(a.owner), d(a.newV), n(a.plugins), n(a.themes), d(a.note), d(a.name))
	}
	return b.String()
}

// appJob simulates job "app": the applications get their new version (all: plugins and themes too).
func (h *simHost) appJob(p model.JobParams, reg map[string]string) (string, string) {
	var b, log strings.Builder
	b.WriteString("\n@@appupd\n")
	for _, t := range p.Targets {
		i := slices.IndexFunc(h.apps, func(a simApp) bool { return t == a.kind || t == a.kind+":"+a.path })
		if i < 0 {
			fmt.Fprintf(&b, "%s\tfailed\tKeine Installation gefunden\t-\t-\n", t)
			continue
		}
		a := &h.apps[i]
		from := a.version
		switch a.kind {
		case "aio":
			fmt.Fprintf(&log, "Nextcloud AIO: Aktualisierung über den Mastercontainer%s …\n", map[bool]string{true: " (vorher Sicherung)"}[p.Backup])
			for j := range h.containers {
				if d, ok := reg[h.containers[j].image]; ok && strings.HasPrefix(h.containers[j].name, "nextcloud-aio-") {
					h.containers[j].digest = d
				}
			}
			if v, ok := map[string]string{"34.0.5": "34.0.6"}[a.version]; ok {
				a.version = v // the new aio-nextcloud image brings the next Nextcloud release
			}
			fmt.Fprintf(&b, "aio\tok\tContainer erneuert\t%s\t%s\n", from, a.version)
		default:
			fmt.Fprintf(&log, "%s: %s aktualisieren …\n", t, map[string]string{"wordpress": "WordPress", "nextcloud": "Nextcloud"}[a.kind])
			if a.newV != "" {
				a.version = a.newV
			}
			detail := map[string]string{"wordpress": "WordPress-Kern", "nextcloud": "Nextcloud-Server"}[a.kind]
			if p.Action == model.AppAll {
				a.plugins, a.themes = max(0, min(a.plugins, 0)), max(-1, min(a.themes, 0))
				detail = map[string]string{"wordpress": "mit Plugins und Themes", "nextcloud": "mit Apps"}[a.kind]
			}
			fmt.Fprintf(&b, "%s\tok\t%s\t%s\t%s\n", t, detail, from, a.version)
		}
		a.newV = ""
	}
	b.WriteString("\n@@apps\n" + h.appLines() + "\n@@docker\n" + h.dockerLines() + "\n@@end\n")
	return b.String(), log.String()
}

// simContainer is a Docker container of a simulated host.
type simContainer struct {
	name, image, project, service, digest string // digest "" = built locally
}

// Digest implements core.Registry for the demo: the "current" digest of an image tag.
func (r *Runner) Digest(_ context.Context, image string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case strings.Contains(image, "@"):
		return "", registry.ErrPinned
	case strings.HasPrefix(image, "registry."): // a registry of the company itself
		return "", registry.ErrAuth
	}
	if d, ok := r.registry[image]; ok {
		return d, nil
	}
	return "sha256:demo-" + image, nil
}

// Facts implements core.Registry for the demo: the digests carry the version ("sha256:vw-1.32.5").
func (r *Runner) Facts(_ context.Context, image, digest string) (registry.Facts, error) {
	v, built := simImage(digest)
	return registry.MakeFacts(image, map[string]string{registry.LabelVersion: v}, built), nil
}

// simImage: version and build time of a simulated image.
func simImage(digest string) (version, built string) {
	version = digest[strings.LastIndex(digest, "-")+1:]
	days := 30
	for _, c := range digest {
		days = (days*7 + int(c)) % 60
	}
	return version, time.Date(2026, 10, 1+days, 6, 0, 0, 0, time.UTC).Format(time.RFC3339)
}

func (h *simHost) dockerLines() string {
	var b strings.Builder
	for _, ct := range h.containers {
		dg := "-"
		if ct.digest != "" {
			repo, _, _ := strings.Cut(ct.image, ":")
			dg = repo + "@" + ct.digest
		}
		pr, sv := "-", "-"
		if ct.project != "" {
			pr, sv = ct.project, ct.service
		}
		facts := "created=2026-09-12T08:00:00Z"
		if ct.digest != "" {
			v, built := simImage(ct.digest)
			facts = "created=" + built + " " + registry.LabelVersion + "=" + v
		}
		fmt.Fprintf(&b, "%s|%s|sha256:img-%s|running|%s|%s|%s|%s\n", ct.name, ct.image, ct.name, pr, sv, dg, facts)
	}
	return b.String()
}

type simGuest struct {
	typ    string // qemu, lxc
	id     int
	status string
	name   string
	ha     bool
}

// pveLines renders the Proxmox sections (raw h.pve without node simulation).
func (h *simHost) pveLines() string {
	if h.node == "" {
		return h.pve
	}
	var b strings.Builder
	vms, cts, ha := 0, 0, 0
	for _, g := range h.guests {
		if g.status == "running" {
			if g.typ == "qemu" {
				vms++
			} else {
				cts++
			}
		}
		if g.ha {
			ha++
		}
	}
	fmt.Fprintf(&b, "product=pve\nversion=%s\nnode=%s\n", h.pveVersion, h.node)
	if h.cluster != "" {
		fmt.Fprintf(&b, "cluster=%s\nquorate=yes\n", h.cluster)
		if h.qdevice {
			b.WriteString("qdevice=yes\n")
		}
	}
	fmt.Fprintf(&b, "vms=%d\ncts=%d\nha=%d\nreplication=%d\n", vms, cts, ha, h.replication)
	if h.ceph {
		health := "ok"
		if h.r != nil && h.r.noout[h.cluster] {
			health = "noout"
		}
		fmt.Fprintf(&b, "ceph=yes\nceph_health=%s\n", health)
	}
	b.WriteString("tasks=0\n\n@@pvenodes\n")
	for _, peer := range h.peers() {
		fmt.Fprintf(&b, "%s\t1\n", peer.node)
	}
	b.WriteString("\n@@guests\n")
	for _, g := range h.guests {
		ha := 0
		if g.ha {
			ha = 1
		}
		fmt.Fprintf(&b, "%s\t%d\t%s\t%s\t%d\n", g.typ, g.id, g.status, g.name, ha)
	}
	return b.String()
}

// peers: the simulated nodes of the cluster (itself for a standalone node), sorted by name.
func (h *simHost) peers() []*simHost {
	if h.cluster == "" || h.r == nil {
		return []*simHost{h}
	}
	seen := map[*simHost]bool{}
	var out []*simHost
	for _, o := range h.r.hosts {
		if o.node != "" && o.cluster == h.cluster && !seen[o] {
			seen[o] = true
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].node < out[j].node })
	return out
}

// pveJob simulates the patch plan operations: migrations between the nodes and Ceph noout.
func (h *simHost) pveJob(p model.JobParams) (string, string) {
	var b, log strings.Builder
	switch p.Action {
	case model.PVEMigrate:
		b.WriteString("\n@@moved\n")
		for _, m := range p.Moves {
			f := strings.Split(m, ":")
			id, _ := strconv.Atoi(f[1])
			var src, dst *simHost
			for _, o := range h.peers() {
				if o.node == f[2] {
					src = o
				}
				if o.node == f[3] {
					dst = o
				}
			}
			i := -1
			if src != nil {
				i = slices.IndexFunc(src.guests, func(g simGuest) bool { return g.typ == f[0] && g.id == id })
			}
			if i < 0 || dst == nil {
				fmt.Fprintf(&b, "%s\t%d\t%s\tfailed\tGast oder Knoten nicht gefunden\n", f[0], id, f[3])
				continue
			}
			g := src.guests[i]
			src.guests = slices.Delete(src.guests, i, i+1)
			dst.guests = append(dst.guests, g)
			sort.Slice(dst.guests, func(a, c int) bool { return dst.guests[a].id < dst.guests[c].id })
			fmt.Fprintf(&b, "%s\t%d\t%s\tok\t-\n", f[0], id, f[3])
			fmt.Fprintf(&log, "Migriere %s %d von %s nach %s … OK\n", f[0], id, f[2], f[3])
		}
	case model.PVENooutSet, model.PVENooutUnset:
		h.r.noout[h.cluster] = p.Action == model.PVENooutSet
		b.WriteString("\n@@ceph\nok\n")
		fmt.Fprintf(&log, "ceph osd %s noout\n", strings.TrimPrefix(p.Action, "noout-"))
	}
	b.WriteString("\n@@pve\n" + h.pveLines() + "\n@@end\n")
	return b.String(), log.String()
}

// demoProtected mirrors a part of pk_protected in lib.sh.
func demoProtected(u string) bool {
	return u == "dbus.service" || u == "systemd-logind.service" || u == "pk95patch-agent.service"
}

// restartUnits restarts the services (protected ones refused) and renders @@restarted.
func (h *simHost) restartUnits(units []string, b *strings.Builder) {
	b.WriteString("\n@@restarted\n")
	for _, u := range units {
		res := "ok"
		if demoProtected(u) {
			res = "protected"
		} else {
			h.restart = slices.DeleteFunc(h.restart, func(x string) bool { return x == u })
		}
		fmt.Fprintf(b, "%s\t%s\n", u, res)
	}
}

// Runner simulates the hosts.
type Runner struct {
	mu       sync.Mutex
	hosts    map[string]*simHost
	Delay    time.Duration     // per job (scan); upgrades take three times as long
	noout    map[string]bool   // Ceph flag per cluster
	registry map[string]string // image → digest the demo registry serves
}

// JobDelay is how long a simulated scan takes (tests set it to 0).
var JobDelay = 1500 * time.Millisecond

// NewRunner returns a runner with the demo hosts.
func NewRunner() *Runner {
	r := &Runner{hosts: map[string]*simHost{}, Delay: JobDelay, noout: map[string]bool{},
		registry: map[string]string{"vaultwarden/server:latest": "sha256:vw-1.32.5", "nginx:1.27": "sha256:nginx-1.27.3",
			"nextcloud/all-in-one:latest": "sha256:aio-master-1", "ghcr.io/nextcloud-releases/aio-nextcloud:latest": "sha256:aio-nc-34.0.6",
			"ghcr.io/nextcloud-releases/aio-postgresql:latest": "sha256:aio-db-1"}}
	for _, h := range demoHosts() {
		h.r = r
		r.hosts[h.id] = h
	}
	return r
}

// Setup creates the demo groups and hosts (first start only) and installs the runner.
func Setup(c *core.Core) error {
	added, err := install(c, NewRunner())
	if err != nil {
		return err
	}
	for _, h := range added {
		if _, err := c.Enqueue(h.ID, model.JobScan, model.JobParams{}, "Demo"); err != nil {
			return err
		}
	}
	return nil
}

// install creates what is missing and returns the new hosts.
func install(c *core.Core, r *Runner) (added []model.Host, err error) {
	c.Demo = r
	c.Registry = r // no registry requests from the demo
	groups := []model.Group{
		{Name: "Webserver", Mode: model.ModeSecurity, Days: []int{}, Start: "03:00", Duration: 120, Reboot: model.RebootNeeded,
			Exclude: []string{"mariadb-*", "mysql-*"}, Notes: "Sicherheitsupdates jede Nacht, Neustart wenn nötig. Datenbanken nur von Hand."},
		{Name: "Datenbanken", Mode: model.ModeAll, Days: []int{0}, Start: "04:00", Duration: 180, Reboot: model.RebootNeeded, Delay: 3,
			Exclude: []string{}, Notes: "Sonntags alle Updates, die mindestens 3 Tage alt sind."},
		{Name: "Hypervisoren", Mode: model.ModeAll, Days: []int{}, Start: "02:00", Duration: 180, Reboot: model.RebootNeeded, RebootPVE: true, Exclude: []string{},
			Notes: "Proxmox-Cluster: full-upgrade jede Nacht. Neu gestartet wird nur ein leerer Knoten, einer nach dem anderen."},
		{Name: "Windows", Mode: model.ModeSecurity, Days: []int{}, Start: "12:30", Duration: 60, Reboot: model.RebootNeeded, Exclude: []string{},
			Notes: "Windows-PCs und -Server: Sicherheitsupdates mittags, Neustart mit 15 Minuten Vorwarnung."},
		{Name: "Proxmox (Patchplan)", Mode: model.ModeOff, Days: []int{}, Start: "02:00", Duration: 120, Reboot: model.RebootNever, Exclude: []string{},
			Notes: "Nur melden – aktualisiert wird über den Patchplan (Proxmox)."},
	}
	gid := map[string]string{"": core.DefaultGroupID}
	for _, g := range c.Groups() {
		gid[g.Name] = g.ID
	}
	have := map[string]bool{}
	for _, h := range c.Hosts() {
		if h.Transport == model.TransportDemo && r.SetHostByName(h.ID, h.Name) {
			have[h.Name] = true
		}
	}
	// first start: everything; later starts: what newer versions added
	for _, g := range groups {
		if _, ok := gid[g.Name]; ok {
			continue
		}
		saved, errs, err := c.SaveGroup(g)
		if err != nil || len(errs) > 0 {
			return nil, fmt.Errorf("group %s: %v %v", g.Name, err, errs)
		}
		gid[g.Name] = saved.ID
	}
	for _, h := range demoHosts() {
		if have[h.name] {
			continue
		}
		saved, errs, err := c.SaveHost(model.Host{Name: h.name, Transport: model.TransportDemo, GroupID: gid[h.group], Site: demoSite(h.name)})
		if err != nil || len(errs) > 0 {
			return nil, fmt.Errorf("host %s: %v %v", h.name, err, errs)
		}
		r.alias(saved.ID, h.id)
		added = append(added, saved)
	}
	return added, nil
}

// alias maps the stored host id to a simulated host.
func (r *Runner) alias(id, simID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h, ok := r.hosts[simID]; ok {
		r.hosts[id] = h
	}
}

func (r *Runner) host(id, name string) *simHost {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h, ok := r.hosts[id]; ok {
		return h
	}
	// after a restart the stored ids are unknown: match by name
	for _, h := range r.hosts {
		if h.name == name {
			r.hosts[id] = h
			return h
		}
	}
	return nil
}

// Run implements core.DemoRunner.
func (r *Runner) Run(hostID, kind string, p model.JobParams) (string, string, int, error) {
	return r.RunLive(hostID, kind, p, nil)
}

// RunLive is Run that writes the log of an upgrade step by step to live (core.LiveRunner).
func (r *Runner) RunLive(hostID, kind string, p model.JobParams, live io.Writer) (string, string, int, error) {
	h := r.findByID(hostID)
	if h == nil {
		return "", "", 0, errors.New("unbekannter Demo-Client")
	}
	switch kind {
	case model.JobScan:
		time.Sleep(r.Delay)
		r.mu.Lock()
		defer r.mu.Unlock()
		if h.failNext {
			h.failNext = false
			return "", "", 255, errors.New("Verbindung zu " + h.hostname + ":22 fehlgeschlagen: connection timed out")
		}
		return h.withLog(h.report(true, nil, -1), p.Since), "Hole:1 http://deb.debian.org/debian bookworm InRelease\nPaketlisten werden gelesen… Fertig\n", 0, nil
	case model.JobUpgrade:
		if live == nil {
			time.Sleep(3 * r.Delay)
		} else {
			r.mu.Lock()
			plan := h.plan(p)
			r.mu.Unlock()
			fmt.Fprintf(live, "Paketlisten werden aktualisiert …\nInstalliere: %s\n", names(plan))
			for _, u := range plan {
				time.Sleep(3 * r.Delay / time.Duration(len(plan)+1))
				fmt.Fprintf(live, "Vorbereitung zum Entpacken von %s (%s) …\nEntpacken von %s …\n%s (%s) wird eingerichtet …\n", u.name, u.new, u.name, u.name, u.new)
			}
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		plan := h.plan(p)
		old := h.versions()
		log := h.apply(plan)
		h.logUpgrade(plan, old)
		var extra strings.Builder
		if p.Restart && len(plan) > 0 {
			var units []string
			for _, u := range h.restart {
				if !demoProtected(u) {
					units = append(units, u)
				}
			}
			if len(units) > 0 {
				h.restartUnits(units, &extra)
				log += "Neu gestartet: " + strings.Join(units, " ") + "\n"
			}
		}
		return h.withLog(extra.String()+h.report(true, plan, 0), p.Since), log, 0, nil
	case model.JobReleaseCheck, model.JobRelease:
		if !strings.HasPrefix(p.From, "win") {
			break
		}
		time.Sleep(r.Delay)
		r.mu.Lock()
		defer r.mu.Unlock()
		ver := strings.ToUpper(p.To[6:])
		offer := "no"
		if slices.ContainsFunc(h.upgradable, func(u upg) bool { return strings.Contains(u.title, ver) }) {
			offer = "yes"
		}
		facts := "\n@@release\nfrom=" + p.From + "\nto=" + p.To + "\ntool=windows-update\noffer=" + offer +
			"\nfree:C:=48200\nram=16384\ntpm=2.0\nsecureboot=on\ncompat=Green\nreason=-\n"
		if kind == model.JobReleaseCheck {
			return facts + h.report(false, nil, -1), "Prüfe Speicher, TPM, Secure Boot und Windows Update …\n", 0, nil
		}
		cur := strings.ToUpper(p.From[6:])
		h.osRelease = strings.ReplaceAll(h.osRelease, cur, ver)
		h.upgradable = slices.DeleteFunc(h.upgradable, func(u upg) bool { return u.origin == "Feature-Upgrade" })
		h.reboot = true
		log := "Setze die Zielversion: Windows 11 " + ver + " (TargetReleaseVersion)\nLade Updates herunter …\nInstalliere …\nInstalliert: KB5044284 – der Neustart schließt das Upgrade ab.\n"
		return facts + h.report(false, []upg{{name: "KB5044284"}}, 0), log, 0, nil
	}
	switch kind {
	case model.JobReleaseCheck:
		time.Sleep(r.Delay)
		r.mu.Lock()
		defer r.mu.Unlock()
		if !strings.Contains(h.osRelease, "VERSION_CODENAME="+p.From) {
			return "\n@@error\nDer Client läuft nicht mit „" + p.From + "“.\n@@end\n", "", 3, nil
		}
		if strings.Contains(h.osRelease, "ID=ubuntu") {
			return "\n@@release\nfrom=" + p.From + "\nto=" + p.To + "\ntool=do-release-upgrade\noffer=yes\nfree:/=9800\nfree:/boot=420\nheld=0\naudit=ok\n@@sources\n@@end\n", "", 0, nil
		}
		return "\n@@release\nfrom=" + p.From + "\nto=" + p.To + "\nfree:/=8123\nfree:/boot=310\nheld=0\naudit=ok\n@@sources\n" +
				"sources.list\t1\t1\t-\nnginx.list\t0\t1\t-\nvendor-tools.list\t0\t0\tE: The repository 'https://repo.vendor.example/debian " + p.To + " Release' does not have a Release file.\n@@end\n",
			"Prüfe die Paketquellen für " + p.To + " …\n", 0, nil
	case model.JobRelease:
		steps := []string{"Paketquellen gesichert: /var/backups/pk95patch-release-demo", "1/4 Aktuellen Stand von " + p.From + " installieren …",
			"2/4 Paketquellen auf " + p.To + " umstellen …", "Deaktiviert (gibt es für " + p.To + " nicht): " + strings.Join(p.Disable, ", "),
			"3/4 Minimales Upgrade (apt upgrade --without-new-pkgs) …", "4/4 Vollständiges Upgrade (apt full-upgrade) …",
			"Entpacken von libc6 (2.41-12) …", "Entpacken von systemd (257.8-1~deb13u2) …", "libc6 (2.41-12) wird eingerichtet …", "Trigger für initramfs-tools werden verarbeitet …"}
		var all strings.Builder
		for _, l := range steps {
			time.Sleep(r.Delay / 2)
			all.WriteString(l + "\n")
			if live != nil {
				_, _ = io.WriteString(live, l+"\n")
			}
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if p.To == "noble" {
			h.osRelease = strings.NewReplacer("22.04.4 LTS (Jammy Jellyfish)", "24.04.1 LTS (Noble Numbat)", "Ubuntu 22.04.4 LTS", "Ubuntu 24.04.1 LTS", `VERSION_ID="22.04"`, `VERSION_ID="24.04"`, "VERSION_CODENAME=jammy", "VERSION_CODENAME=noble").Replace(h.osRelease)
		}
		if p.To == "trixie" {
			h.osRelease = strings.NewReplacer("12 (bookworm)", "13 (trixie)", `VERSION_ID="12"`, `VERSION_ID="13"`, "VERSION_CODENAME=bookworm", "VERSION_CODENAME=trixie").Replace(h.osRelease)
		}
		bump := map[string]string{"libc6": "2.41-12", "systemd": "257.8-1~deb13u2", "openssh-server": "1:10.0p1-7", "openssl": "3.5.1-1", "libssl3": "3.5.1-1", "python3.11": "3.13.5-2"}
		for i := range h.installed {
			if v, ok := bump[h.installed[i].name]; ok {
				h.installed[i].version = v
			}
		}
		h.upgradable, h.keptBack, h.reboot = nil, nil, true
		return "\n@@release\nfrom=" + p.From + "\nto=" + p.To + "\nbackup=/var/backups/pk95patch-release-demo\n" + h.report(false, []upg{}, 0), all.String(), 0, nil
	case model.JobDocker:
		time.Sleep(r.Delay)
		r.mu.Lock()
		defer r.mu.Unlock()
		var b, log strings.Builder
		b.WriteString("\n@@dockerupd\n")
		for _, t := range p.Targets {
			pr, sv, _ := strings.Cut(t, "/")
			i := slices.IndexFunc(h.containers, func(c simContainer) bool { return c.project == pr && c.service == sv })
			if i < 0 {
				fmt.Fprintf(&b, "%s\tfailed\tContainer nicht gefunden\n", t)
				continue
			}
			if d, ok := r.registry[h.containers[i].image]; ok {
				h.containers[i].digest = d
			}
			fmt.Fprintf(&b, "%s\tok\trunning\n", t)
			fmt.Fprintf(&log, "%s: neues Image laden …\n%s: Container neu erstellen …\n", t, t)
		}
		b.WriteString("\n@@docker\n" + h.dockerLines() + "\n@@end\n")
		return b.String(), log.String(), 0, nil
	case model.JobApp:
		time.Sleep(r.Delay)
		r.mu.Lock()
		defer r.mu.Unlock()
		out, log := h.appJob(p, r.registry)
		return out, log, 0, nil
	case model.JobPVE:
		time.Sleep(r.Delay)
		r.mu.Lock()
		defer r.mu.Unlock()
		if h.node == "" {
			return "\n@@error\nKein Proxmox VE auf dem Client.\n@@end\n", "", 3, nil
		}
		out, log := h.pveJob(p)
		return out, log, 0, nil
	case model.JobRestart:
		time.Sleep(r.Delay)
		r.mu.Lock()
		defer r.mu.Unlock()
		var b strings.Builder
		h.restartUnits(p.Units, &b)
		b.WriteString("\n@@restart\n")
		for _, u := range h.restart {
			fmt.Fprintf(&b, "%s\t%d\n", u, map[bool]int{false: 0, true: 1}[demoProtected(u)])
		}
		b.WriteString("\n@@end\n")
		return b.String(), "Neu gestartet: " + strings.Join(p.Units, " ") + "\n", 0, nil
	case model.JobReboot:
		time.Sleep(r.Delay / 2)
		r.mu.Lock()
		defer r.mu.Unlock()
		if p.Guard && pveBusy(h.pveLines()) {
			return "\n@@error\nNeustart zurückgestellt: auf dem Client laufen gerade Gäste oder Proxmox-Aufgaben.\n@@pve\n" + h.pveLines() + "@@end\n", "", 5, nil
		}
		h.reboot = false
		if h.newKernel != "" {
			h.kernel, h.newKernel = h.newKernel, ""
		}
		h.uptime = 40
		return "\n@@reboot\nscheduled\n@@end\n", "Neustart in 5 Sekunden (systemctl reboot).\n", 0, nil
	}
	return "", "", 0, fmt.Errorf("unbekannter Auftrag %s", kind)
}

func (r *Runner) findByID(id string) *simHost {
	r.mu.Lock()
	h := r.hosts[id]
	r.mu.Unlock()
	return h
}

// pveBusy: guests or tasks in the @@pve lines.
func pveBusy(lines string) bool {
	for _, l := range strings.Split(lines, "\n") {
		k, v, _ := strings.Cut(l, "=")
		if (k == "vms" || k == "cts" || k == "tasks") && v != "" && v != "0" {
			return true
		}
	}
	return false
}

// SetPVE replaces the Proxmox facts of a simulated node (tests: guests migrated away).
func (r *Runner) SetPVE(name, lines string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, h := range r.hosts {
		if h.name == name {
			h.pve, h.node = lines, "" // raw facts from now on
		}
	}
}

// FailNextScan lets the next scan of the named host fail (tests).
func (r *Runner) FailNextScan(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, h := range r.hosts {
		if h.name == name {
			h.failNext = true
		}
	}
}

// SetHostByName lets tests and Setup after a restart bind ids.
func (r *Runner) SetHostByName(id, name string) bool { return r.host(id, name) != nil }

func matchAny(name string, pats []string) bool {
	for _, p := range pats {
		if p == name {
			return true
		}
		if strings.HasSuffix(p, "*") && strings.HasPrefix(name, strings.TrimSuffix(p, "*")) {
			return true
		}
	}
	return false
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func (h *simHost) plan(p model.JobParams) []upg {
	var out []upg
	all := h.upgradable
	if p.Mode == model.ModeFull {
		all = append(slices.Clone(all), h.keptBack...)
	}
	for _, u := range all {
		switch p.Mode {
		case model.ModeSecurity:
			if !u.security {
				continue
			}
		case model.ModePackages:
			if !matchAny(u.name, p.Packages) {
				continue
			}
		}
		if matchAny(u.name, p.Exclude) {
			continue
		}
		// Windows: drivers and feature upgrades only when chosen, winget not with "security"
		if h.pm == "winupdate" && p.Mode != model.ModePackages && (u.origin == "Treiber" || u.origin == "Feature-Upgrade") {
			continue
		}
		out = append(out, u)
	}
	return out
}

func (h *simHost) apply(plan []upg) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Installiere: %s\n", names(plan))
	done := map[string]bool{}
	for _, u := range plan {
		done[u.name] = true
		found := false
		for i := range h.installed {
			if h.installed[i].name == u.name {
				fmt.Fprintf(&b, "Vorbereitung zum Entpacken von %s (%s) über (%s) …\n", u.name, u.new, h.installed[i].version)
				h.installed[i].version = u.new
				if h.installed[i].srcVersion != "" {
					h.installed[i].srcVersion = u.new
				}
				found = true
			}
		}
		if !found {
			fmt.Fprintf(&b, "Neues Paket %s (%s) wird installiert …\n", u.name, u.new)
			h.installed = append(h.installed, pkg{name: u.name, version: u.new, arch: "amd64"})
		}
		if u.name == "pve-manager" && h.pveVersion != "" {
			h.pveVersion = u.new
		}
		if h.pm == "winupdate" && strings.HasPrefix(u.name, "KB") && u.origin == "Windows Update" {
			h.reboot = true
		}
		if strings.HasPrefix(u.name, "linux-image") || u.name == "kernel-core" || u.name == "libc6" || u.name == "glibc" || strings.HasPrefix(u.name, "proxmox-kernel") {
			h.reboot = true
		}
		for _, svc := range h.services[u.name] {
			if !slices.Contains(h.restart, svc) {
				h.restart = append(h.restart, svc)
			}
		}
		slices.Sort(h.restart)
	}
	var rest []upg
	for _, u := range h.upgradable {
		if !done[u.name] {
			rest = append(rest, u)
		}
	}
	h.upgradable = rest
	var kept []upg
	for _, u := range h.keptBack {
		if !done[u.name] {
			kept = append(kept, u)
		}
	}
	if len(kept) < len(h.keptBack) && len(h.fullRemove) > 0 {
		gone := map[string]bool{}
		for _, n := range h.fullRemove {
			gone[n] = true
			fmt.Fprintf(&b, "Entfernen von %s …\n", n)
		}
		h.installed = slices.DeleteFunc(h.installed, func(p pkg) bool { return gone[p.name] })
		h.fullRemove = nil
	}
	h.keptBack = kept
	b.WriteString("Trigger für man-db werden verarbeitet …\n")
	return b.String()
}

func names(list []upg) string {
	var out []string
	for _, u := range list {
		out = append(out, u.name)
	}
	return strings.Join(out, " ")
}

// report renders the sections of a scan (and of an upgrade with plan and status).
func (h *simHost) report(refresh bool, plan []upg, status int) string {
	var b strings.Builder
	sec := func(n string) { fmt.Fprintf(&b, "\n@@%s\n", n) }
	sec("os")
	b.WriteString(h.osRelease)
	sec("host")
	b.WriteString(h.hostname + "\n")
	sec("kernel")
	b.WriteString(h.kernel + "\nx86_64\n")
	sec("uptime")
	fmt.Fprintf(&b, "%d.42\n", h.uptime)
	sec("pkgmgr")
	b.WriteString(h.pm + "\n")
	if refresh {
		sec("refresh")
		b.WriteString("0\n")
	}
	if plan != nil || status >= 0 {
		sec("plan")
		for _, u := range plan {
			b.WriteString(u.name + "\n")
		}
		sec("status")
		fmt.Fprintf(&b, "%d\n", status)
	}
	sec("installed")
	list := append([]pkg(nil), h.installed...)
	sort.Slice(list, func(i, j int) bool { return list[i].name < list[j].name })
	for _, p := range list {
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\n", p.name, p.version, p.source, p.srcVersion, p.arch)
	}
	sec("held")
	sec("upgradable")
	cur := map[string]string{}
	for _, p := range h.installed {
		cur[p.name] = p.version
	}
	for _, u := range h.upgradable {
		s := "0"
		if u.security {
			s = "1"
		}
		if h.pm == "winupdate" {
			c := cur[u.name]
			if c == "" {
				c = "-"
			}
			fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", u.name, c, u.new, s, u.origin, dash(u.advisory), dash(u.sev), dash(u.title))
			continue
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\n", u.name, cur[u.name], u.new, s, u.origin)
	}
	if h.pm == "dnf" {
		sec("advisories")
		for _, u := range h.upgradable {
			if u.advisory != "" {
				fmt.Fprintf(&b, "%s %s/Sec. %s-%s.x86_64\n", u.advisory, u.sev, u.name, strings.TrimPrefix(u.new, "1:"))
			}
		}
	}
	sec("reboot")
	if h.reboot {
		b.WriteString("yes\n")
	} else {
		b.WriteString("no\n")
	}
	sec("restart")
	for _, u := range h.restart {
		p := "0"
		if demoProtected(u) {
			p = "1"
		}
		fmt.Fprintf(&b, "%s\t%s\n", u, p)
	}
	sec("auto")
	for _, a := range h.auto {
		b.WriteString(a + "\n")
	}
	if h.pm == "apt" {
		sec("keptback")
		for _, u := range h.keptBack {
			b.WriteString(u.name + "\n")
		}
		sec("fullplan")
		if len(h.keptBack) > 0 {
			for _, u := range append(slices.Clone(h.upgradable), h.keptBack...) {
				b.WriteString("inst\t" + u.name + "\n")
			}
			for _, n := range h.fullRemove {
				b.WriteString("remv\t" + n + "\n")
			}
		}
	}
	if len(h.containers) > 0 {
		sec("docker")
		b.WriteString(h.dockerLines())
	}
	if refresh && plan == nil && h.pm != "winupdate" {
		sec("apps")
		b.WriteString(h.appLines())
	}
	if h.pve != "" || h.node != "" {
		sec("pve")
		b.WriteString(h.pveLines())
	}
	if len(h.hooks) > 0 {
		sec("hooks")
		for _, hk := range h.hooks {
			st := "ready"
			if len(plan) > 0 && status == 0 && !strings.HasPrefix(hk, "pre-reboot") {
				st = "0" // they ran with this installation
			}
			b.WriteString(hk + "\t" + st + "\n")
		}
	}
	if refresh {
		sec("repoissues")
		for _, r := range h.repoIssues {
			b.WriteString(r + "\n")
		}
	}
	sec("end")
	return b.String()
}

// versions maps the installed packages to their version.
func (h *simHost) versions() map[string]string {
	m := map[string]string{}
	for _, p := range h.installed {
		m[p.name] = p.version
	}
	return m
}

// logUpgrade notes an upgrade by PK95 Patch like the logs of the host would.
func (h *simHost) logUpgrade(plan []upg, old map[string]string) {
	if len(plan) == 0 {
		return
	}
	now := time.Now().Unix()
	if h.pm == "apt" {
		h.runs = append(h.runs, fmt.Sprintf("run\t%d\t%d\t-\tapt-get -q -y --no-remove -o DPkg::Lock::Timeout=600 -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold install --only-upgrade", now, now))
	}
	cur := h.versions()
	for _, u := range plan {
		switch {
		case h.pm == "winupdate" && (strings.HasPrefix(u.name, "winget:") || u.name == "KB2267602"): // not in the real log either
		case h.pm == "winupdate":
			title := u.title
			if title == "" {
				title = u.name
			}
			h.changes = append(h.changes, fmt.Sprintf("chg\t%d\tinstall\t%s\t-\t-\t-\tPK95 Patch\t%s", now, u.name, title))
		case h.pm == "dnf":
			h.changes = append(h.changes, fmt.Sprintf("chg\t%d\tset\t%s\tx86_64\t-\t%s", now, u.name, u.new))
		case old[u.name] == "":
			h.changes = append(h.changes, fmt.Sprintf("chg\t%d\tinstall\t%s\tamd64\t-\t%s", now, u.name, u.new))
		default:
			h.changes = append(h.changes, fmt.Sprintf("chg\t%d\tupgrade\t%s\tamd64\t%s\t%s", now, u.name, old[u.name], u.new))
		}
	}
	for n, v := range old {
		if h.pm == "apt" && cur[n] == "" {
			h.changes = append(h.changes, fmt.Sprintf("chg\t%d\tremove\t%s\tamd64\t%s\t-", now, n, v))
		}
	}
}

// withLog adds @@pkglog to a report; the first one (since 0) also tells what happened before PK95
// Patch: the installation of the system, updates by hand and by unattended-upgrades.
func (h *simHost) withLog(out string, since int64) string {
	now := time.Now()
	lines := []string{fmt.Sprintf("now\t%d", now.Unix())}
	if since == 0 {
		at := func(days, hour, min, sec int) int64 {
			d := now.AddDate(0, 0, -days)
			return time.Date(d.Year(), d.Month(), d.Day(), hour, min, sec, 0, d.Location()).Unix()
		}
		first := at(64, 9, 12, 5)
		if h.age > 0 {
			first = at(h.age, 9, 12, 5)
		}
		for i, p := range h.installed {
			if v, ok := h.first[p.name]; ok {
				if v == "" {
					continue
				}
				p.version = v
			}
			switch h.pm {
			case "apt":
				lines = append(lines, fmt.Sprintf("chg\t%d\tinstall\t%s\t%s\t-\t%s", first+int64(i/4), p.name, p.arch, p.version))
			case "dnf":
				lines = append(lines, fmt.Sprintf("chg\t%d\tset\t%s\t%s\t-\t%s", first+int64(i/4), p.name, p.arch, p.version))
			}
		}
		switch h.pm {
		case "apt":
			hand, auto := at(12, 14, 26, 11), at(4, 6, 41, 52)
			lines = append(lines, fmt.Sprintf("run\t%d\t%d\tsabine\tapt install htop", hand, hand+9),
				fmt.Sprintf("chg\t%d\tupgrade\tlibncursesw6\tamd64\t6.4-3\t6.4-4", hand+3),
				fmt.Sprintf("chg\t%d\tinstall\thtop\tamd64\t-\t3.2.2-2", hand+6))
			if len(h.auto) > 0 {
				lines = append(lines, fmt.Sprintf("run\t%d\t%d\t-\t/usr/bin/unattended-upgrade", auto, auto+6),
					fmt.Sprintf("chg\t%d\tupgrade\ttzdata\tall\t2023d-0+deb12u1\t2024a-0+deb12u1", auto+2))
			}
		case "winupdate":
			lines = append(lines, fmt.Sprintf("chg\t%d\tinstall\tKB5046617\t-\t-\t-\tUpdateOrchestrator\t2024-11 Kumulatives Update für Windows (KB5046617)", at(26, 12, 48, 30)))
		}
	}
	for _, l := range slices.Concat(h.runs, h.changes) {
		if ts, _ := strconv.ParseInt(strings.Split(l, "\t")[1], 10, 64); ts >= since {
			lines = append(lines, l)
		}
	}
	return strings.TrimSuffix(out, "\n@@end\n") + "\n@@pkglog\n" + strings.Join(lines, "\n") + "\n\n@@end\n"
}

func deb(name, version, source, srcVersion string) pkg {
	return pkg{name: name, version: version, source: source, srcVersion: srcVersion, arch: "amd64"}
}

func rpm(name, version, source string) pkg {
	return pkg{name: name, version: version, source: source, arch: "x86_64"}
}

const (
	debSec = "Debian-Security:12/stable-security"
	debUpd = "Debian:12.8/stable"
	ubSec  = "Ubuntu:22.04/jammy-security, Ubuntu:22.04/jammy-updates"
	ubUpd  = "Ubuntu:22.04/jammy-updates"
)

func basePkgs(extra ...pkg) []pkg {
	return append([]pkg{
		deb("base-files", "12.4+deb12u5", "", ""), deb("bash", "5.2.15-2+b2", "", ""), deb("coreutils", "9.1-1", "", ""),
		deb("tzdata", "2024a-0+deb12u1", "", ""), deb("curl", "7.88.1-10+deb12u5", "", ""), deb("libcurl4", "7.88.1-10+deb12u5", "curl", ""),
	}, extra...)
}

func demoHosts() []*simHost {
	web01 := &simHost{id: "demo-web01", name: "web01", apps: []simApp{
		{kind: "wordpress", path: "/var/www/www.example.de", version: "7.0.7", owner: "www-data", newV: "7.1.5", plugins: 3, themes: 1, name: "https://www.example.de"},
		{kind: "wordpress", path: "/var/www/shop.example.de", version: "7.1.5", owner: "shop", plugins: 0, themes: 0, name: "https://shop.example.de"},
		{kind: "nextcloud", path: "/var/www/nextcloud", version: "34.0.4", owner: "www-data", newV: "34.0.6", plugins: 2, themes: -1, name: "https://cloud.example.de"},
	}, hooks: []string{"pre-upgrade\t10-wartungsmodus.sh", "post-upgrade\t90-wartungsmodus-aus.sh"}, group: "Webserver", hostname: "web01.example.de", pm: "apt", uptime: 3456000,
		kernel: "6.1.0-18-amd64",
		osRelease: `PRETTY_NAME="Debian GNU/Linux 12 (bookworm)"
NAME="Debian GNU/Linux"
VERSION_ID="12"
VERSION="12 (bookworm)"
VERSION_CODENAME=bookworm
ID=debian
`,
		installed: basePkgs(
			deb("nginx", "1.22.1-9", "", ""), deb("nginx-common", "1.22.1-9", "nginx", ""),
			deb("php8.2-fpm", "8.2.20-1~deb12u1", "php8.2", ""), deb("php8.2-common", "8.2.20-1~deb12u1", "php8.2", ""),
			deb("php8.2-cli", "8.2.20-1~deb12u1", "php8.2", ""), deb("php8.2-mysql", "8.2.20-1~deb12u1", "php8.2", ""),
			deb("php-common", "2:93", "php-defaults", ""),
			deb("mariadb-server", "1:10.11.6-0+deb12u1", "mariadb", ""), deb("mariadb-server-core", "1:10.11.6-0+deb12u1", "mariadb", ""),
			deb("openssl", "3.0.11-1~deb12u2", "", ""), deb("libssl3", "3.0.11-1~deb12u2", "openssl", ""),
			deb("openssh-server", "1:9.2p1-2+deb12u2", "openssh", ""), deb("sudo", "1.9.13p3-1+deb12u1", "", ""),
			deb("libc6", "2.36-9+deb12u4", "glibc", ""), deb("systemd", "252.22-1~deb12u1", "", ""),
			deb("python3.11", "3.11.2-6", "", ""), deb("linux-image-6.1.0-18-amd64", "6.1.76-1", "linux-signed-amd64", "6.1.76+1"),
			deb("linux-image-amd64", "6.1.76-1", "linux-signed-amd64", "6.1.76+1"), deb("unattended-upgrades", "2.9.1+nmu3", "", ""),
		),
		upgradable: []upg{
			{name: "openssh-server", new: "1:9.2p1-2+deb12u3", origin: debSec, security: true},
			{name: "openssl", new: "3.0.15-1~deb12u1", origin: debSec, security: true},
			{name: "libssl3", new: "3.0.15-1~deb12u1", origin: debSec, security: true},
			{name: "php8.2-fpm", new: "8.2.26-1~deb12u1", origin: debSec, security: true},
			{name: "php8.2-common", new: "8.2.26-1~deb12u1", origin: debSec, security: true},
			{name: "php8.2-cli", new: "8.2.26-1~deb12u1", origin: debSec, security: true},
			{name: "php8.2-mysql", new: "8.2.26-1~deb12u1", origin: debSec, security: true},
			{name: "nginx", new: "1.22.1-9+deb12u1", origin: debSec, security: true},
			{name: "nginx-common", new: "1.22.1-9+deb12u1", origin: debSec, security: true},
			{name: "mariadb-server", new: "1:10.11.9-0+deb12u1", origin: debUpd},
			{name: "mariadb-server-core", new: "1:10.11.9-0+deb12u1", origin: debUpd},
			{name: "linux-image-6.1.0-28-amd64", new: "6.1.119-1", origin: debSec, security: true},
			{name: "linux-image-amd64", new: "6.1.119-1", origin: debSec, security: true},
			{name: "tzdata", new: "2025b-0+deb12u1", origin: debUpd},
			{name: "base-files", new: "12.4+deb12u8", origin: debUpd},
		},
		newKernel: "6.1.0-28-amd64",
		services: map[string][]string{
			"libssl3": {"nginx.service", "php8.2-fpm.service", "ssh.service"}, "openssh-server": {"ssh.service"},
			"php8.2-fpm": {"php8.2-fpm.service"}, "php8.2-common": {"php8.2-fpm.service"}, "nginx": {"nginx.service"},
			"mariadb-server": {"mariadb.service"}, "libc6": {"cron.service", "dbus.service"},
		},
	}
	web02 := &simHost{id: "demo-web02", name: "web02", group: "Webserver", hostname: "web02.example.de", pm: "apt", uptime: 864000,
		kernel: "5.15.0-119-generic",
		osRelease: `PRETTY_NAME="Ubuntu 22.04.4 LTS"
NAME="Ubuntu"
VERSION_ID="22.04"
VERSION="22.04.4 LTS (Jammy Jellyfish)"
VERSION_CODENAME=jammy
ID=ubuntu
ID_LIKE=debian
`,
		installed: []pkg{
			deb("apache2", "2.4.52-1ubuntu4.9", "", ""), deb("apache2-bin", "2.4.52-1ubuntu4.9", "apache2", ""),
			deb("php8.1-common", "8.1.2-1ubuntu2.18", "php8.1", ""), deb("php8.1-cli", "8.1.2-1ubuntu2.18", "php8.1", ""),
			deb("libapache2-mod-php8.1", "8.1.2-1ubuntu2.18", "php8.1", ""),
			deb("mysql-server-8.0", "8.0.39-0ubuntu0.22.04.1", "mysql-8.0", ""), deb("mysql-server", "8.0.39-0ubuntu0.22.04.1", "mysql-8.0", ""),
			deb("openssl", "3.0.2-0ubuntu1.15", "", ""), deb("libssl3", "3.0.2-0ubuntu1.15", "openssl", ""),
			deb("openssh-server", "1:8.9p1-3ubuntu0.10", "openssh", ""), deb("sudo", "1.9.9-1ubuntu2.4", "", ""),
			deb("libc6", "2.35-0ubuntu3.8", "glibc", ""), deb("nodejs", "12.22.9~dfsg-1ubuntu3.6", "", ""), deb("libnode72", "12.22.9~dfsg-1ubuntu3.6", "nodejs", ""),
			deb("python3.10", "3.10.12-1~22.04.5", "", ""), deb("docker.io", "24.0.7-0ubuntu2~22.04.1", "", ""),
			deb("linux-image-5.15.0-119-generic", "5.15.0-119.129", "linux-signed", "5.15.0-119.129"),
		},
		upgradable: []upg{
			{name: "apache2", new: "2.4.52-1ubuntu4.12", origin: ubSec, security: true},
			{name: "apache2-bin", new: "2.4.52-1ubuntu4.12", origin: ubSec, security: true},
			{name: "php8.1-common", new: "8.1.2-1ubuntu2.20", origin: ubSec, security: true},
			{name: "php8.1-cli", new: "8.1.2-1ubuntu2.20", origin: ubSec, security: true},
			{name: "libapache2-mod-php8.1", new: "8.1.2-1ubuntu2.20", origin: ubSec, security: true},
			{name: "mysql-server-8.0", new: "8.0.40-0ubuntu0.22.04.1", origin: ubSec, security: true},
			{name: "mysql-server", new: "8.0.40-0ubuntu0.22.04.1", origin: ubSec, security: true},
			{name: "python3.10", new: "3.10.12-1~22.04.7", origin: ubUpd},
		},
		keptBack: []upg{
			{name: "nodejs", new: "12.22.9~dfsg-1ubuntu3.7", origin: ubSec, security: true},
			{name: "libnode72-compat", new: "12.22.9~dfsg-1ubuntu3.7", origin: ubSec, security: true},
		},
		fullRemove: []string{"libnode72"},
		auto:       []string{"apt-daily-upgrade.timer"},
		containers: []simContainer{
			{"vaultwarden", "vaultwarden/server:latest", "vaultwarden", "vaultwarden", "sha256:vw-1.32.4"},
			{"proxy-nginx-1", "nginx:1.27", "proxy", "nginx", "sha256:nginx-1.27.3"},
			{"inventory", "registry.example.de/tools/inventory:2", "", "", "sha256:inv-2"},
			{"builder", "myapp:dev", "", "", ""},
			{"nextcloud-aio-mastercontainer", "nextcloud/all-in-one:latest", "", "", "sha256:aio-master-1"},
			{"nextcloud-aio-nextcloud", "ghcr.io/nextcloud-releases/aio-nextcloud:latest", "", "", "sha256:aio-nc-34.0.5"},
			{"nextcloud-aio-database", "ghcr.io/nextcloud-releases/aio-postgresql:latest", "", "", "sha256:aio-db-1"},
		},
		apps: []simApp{{kind: "aio", version: "34.0.5", plugins: -1, themes: -1, note: "backup", name: "cloud.example.de"}},
	}
	db01 := &simHost{id: "demo-db01", name: "db01", group: "Datenbanken", hostname: "db01.example.de", pm: "dnf", uptime: 7776000,
		restart: []string{"dbus.service", "redis.service", "sshd.service"},
		kernel:  "5.14.0-427.13.1.el9_4.x86_64",
		osRelease: `NAME="Rocky Linux"
VERSION="9.4 (Blue Onyx)"
ID="rocky"
ID_LIKE="rhel centos fedora"
VERSION_ID="9.4"
PRETTY_NAME="Rocky Linux 9.4 (Blue Onyx)"
`,
		installed: []pkg{
			rpm("postgresql-server", "13.14-1.el9_3", "postgresql"), rpm("postgresql", "13.14-1.el9_3", "postgresql"),
			rpm("redis", "6.2.7-1.el9", ""), rpm("openssl-libs", "1:3.0.7-27.el9", "openssl"), rpm("openssl", "1:3.0.7-27.el9", ""),
			rpm("openssh-server", "8.7p1-38.el9", "openssh"), rpm("sudo", "1.9.5p2-10.el9_3", ""), rpm("glibc", "2.34-100.el9_4.2", ""),
			rpm("kernel-core", "5.14.0-427.13.1.el9_4", "kernel"), rpm("systemd", "252-32.el9_4", ""), rpm("python3", "3.9.18-3.el9_4.3", "python3.9"),
		},
		upgradable: []upg{
			{name: "openssl-libs", new: "1:3.0.7-28.el9_4", origin: "baseos", security: true, advisory: "RLSA-2024:6783", sev: "Low"},
			{name: "openssl", new: "1:3.0.7-28.el9_4", origin: "baseos", security: true, advisory: "RLSA-2024:6783", sev: "Low"},
			{name: "postgresql-server", new: "13.16-1.el9_4", origin: "appstream", security: true, advisory: "RLSA-2024:5927", sev: "Important"},
			{name: "postgresql", new: "13.16-1.el9_4", origin: "appstream", security: true, advisory: "RLSA-2024:5927", sev: "Important"},
			{name: "kernel-core", new: "5.14.0-427.42.1.el9_4", origin: "baseos", security: true, advisory: "RLSA-2024:8856", sev: "Moderate"},
			{name: "systemd", new: "252-32.el9_4.7", origin: "baseos"},
		},
		newKernel: "5.14.0-427.42.1.el9_4.x86_64",
	}
	legacy := &simHost{id: "demo-legacy01", name: "legacy01", apps: []simApp{
		{kind: "wordpress", path: "/var/www/html", version: "5.8.3", owner: "root", plugins: -1, themes: -1, note: "root", name: "http://intranet.example.de"},
	}, group: "", hostname: "legacy01.example.de", pm: "apt", uptime: 31536000,
		kernel: "4.19.0-26-amd64",
		osRelease: `PRETTY_NAME="Debian GNU/Linux 10 (buster)"
NAME="Debian GNU/Linux"
VERSION_ID="10"
VERSION="10 (buster)"
VERSION_CODENAME=buster
ID=debian
`,
		installed: []pkg{
			deb("apache2", "2.4.38-3+deb10u10", "", ""), deb("php7.3-common", "7.3.31-1~deb10u5", "php7.3", ""),
			deb("libapache2-mod-php7.3", "7.3.31-1~deb10u5", "php7.3", ""),
			deb("mariadb-server-10.3", "1:10.3.39-0+deb10u2", "mariadb-10.3", ""), deb("libssl1.1", "1.1.1n-0+deb10u6", "openssl", ""),
			deb("openssh-server", "1:7.9p1-10+deb10u4", "openssh", ""), deb("libc6", "2.28-10+deb10u3", "glibc", ""),
			deb("linux-image-4.19.0-26-amd64", "4.19.304-1", "linux-signed-amd64", "4.19.304+1"),
		},
	}
	pve := &simHost{id: "demo-pve01", name: "pve01", group: "Hypervisoren", hostname: "pve01.example.de", pm: "apt", uptime: 2592000,
		kernel: "6.8.12-2-pve",
		osRelease: `PRETTY_NAME="Debian GNU/Linux 12 (bookworm)"
NAME="Debian GNU/Linux"
VERSION_ID="12"
VERSION="12 (bookworm)"
VERSION_CODENAME=bookworm
ID=debian
`,
		installed: basePkgs(
			deb("pve-manager", "8.2.7", "", ""), deb("proxmox-kernel-6.8.12-2-pve-signed", "6.8.12-2", "proxmox-kernel", ""),
			deb("openssh-server", "1:9.2p1-2+deb12u3", "openssh", ""), deb("libssl3", "3.0.15-1~deb12u1", "openssl", ""),
			deb("libc6", "2.36-9+deb12u9", "glibc", ""),
		),
		upgradable: []upg{
			{name: "pve-manager", new: "8.3.0", origin: "Proxmox:bookworm/pve-no-subscription"},
			{name: "proxmox-kernel-6.8", new: "6.8.12-4", origin: "Proxmox:bookworm/pve-no-subscription"},
		},
		newKernel: "6.8.12-4-pve",
		node:      "pve01", cluster: "pve-cluster", pveVersion: "8.2.7", qdevice: true, replication: 3,
		guests: []simGuest{{"qemu", 100, "running", "dc01", false}, {"qemu", 101, "running", "fileserver", false},
			{"qemu", 102, "running", "web-prod", true}, {"qemu", 103, "stopped", "test", false}, {"qemu", 110, "running", "rds01", false},
			{"lxc", 200, "running", "dns", false}, {"lxc", 201, "running", "proxy", false}},
		repoIssues: []string{"enterprise-unauthorized"},
	}
	pve2 := &simHost{id: "demo-pve02", name: "pve02", group: "Hypervisoren", hostname: "pve02.example.de", pm: "apt", uptime: 2592000,
		kernel: "6.8.12-2-pve", osRelease: pve.osRelease,
		installed: basePkgs(
			deb("pve-manager", "8.2.7", "", ""), deb("proxmox-kernel-6.8.12-2-pve-signed", "6.8.12-2", "proxmox-kernel", ""),
			deb("openssh-server", "1:9.2p1-2+deb12u3", "openssh", ""), deb("libssl3", "3.0.15-1~deb12u1", "openssl", ""),
			deb("libc6", "2.36-9+deb12u9", "glibc", ""),
		),
		upgradable: []upg{
			{name: "pve-manager", new: "8.3.0", origin: "Proxmox:bookworm/pve-no-subscription"},
			{name: "proxmox-kernel-6.8", new: "6.8.12-4", origin: "Proxmox:bookworm/pve-no-subscription"},
		},
		newKernel: "6.8.12-4-pve",
		node:      "pve02", cluster: "pve-cluster", pveVersion: "8.2.7", qdevice: true, replication: 3,
		guests: []simGuest{{"qemu", 120, "stopped", "restore-test", false}},
	}
	mail := &simHost{id: "demo-mail01", name: "mail01", group: "Webserver", hostname: "mail01.example.de", pm: "apt", uptime: 604800,
		kernel: "6.8.0-48-generic",
		osRelease: `PRETTY_NAME="Ubuntu 24.04.1 LTS"
NAME="Ubuntu"
VERSION_ID="24.04"
VERSION="24.04.1 LTS (Noble Numbat)"
VERSION_CODENAME=noble
ID=ubuntu
ID_LIKE=debian
`,
		installed: []pkg{
			deb("postfix", "3.8.6-1build2", "", ""), deb("dovecot-core", "1:2.3.21+dfsg1-2ubuntu6", "dovecot", ""),
			deb("libssl3t64", "3.0.13-0ubuntu3.4", "openssl", ""), deb("openssh-server", "1:9.6p1-3ubuntu13.5", "openssh", ""),
			deb("libc6", "2.39-0ubuntu8.3", "glibc", ""), deb("python3.12", "3.12.3-1ubuntu0.2", "", ""),
			deb("linux-image-6.8.0-48-generic", "6.8.0-48.48", "linux-signed", "6.8.0-48.48"),
		},
		auto: []string{"unattended-upgrades.service", "apt:unattended-upgrade"},
	}
	pbs := &simHost{id: "demo-pbs01", name: "pbs01", group: "Hypervisoren", hostname: "pbs01.example.de", pm: "apt", uptime: 5184000,
		kernel: "6.8.12-2-pve", osRelease: pve.osRelease,
		installed: basePkgs(
			deb("proxmox-backup-server", "3.2.7-1", "", ""), deb("proxmox-kernel-6.8.12-2-pve-signed", "6.8.12-2", "proxmox-kernel", ""),
			deb("openssh-server", "1:9.2p1-2+deb12u3", "openssh", ""), deb("libssl3", "3.0.15-1~deb12u1", "openssl", ""),
		),
		upgradable: []upg{
			{name: "proxmox-backup-server", new: "3.3.2-1", origin: "Proxmox:bookworm/pbs-no-subscription"},
			{name: "proxmox-kernel-6.8", new: "6.8.12-4", origin: "Proxmox:bookworm/pbs-no-subscription"},
		},
		newKernel: "6.8.12-4-pve",
		pve:       "product=pbs\nversion=3.2.7-1\npbs=yes\ntasks=1\n",
	}
	hosts := []*simHost{web01, web02, db01, legacy, pve, pve2, pbs, mail}
	// a Ceph cluster with three nodes and a standalone node, patched by plan only
	for i, guests := range [][]simGuest{
		{{"qemu", 300, "running", "erp", true}, {"qemu", 301, "running", "sql01", true}, {"lxc", 400, "running", "monitor", false}},
		{{"qemu", 302, "running", "exchange", true}, {"qemu", 303, "running", "app01", false}},
		{{"qemu", 304, "running", "app02", false}, {"lxc", 401, "running", "log", false}, {"qemu", 305, "stopped", "template", false}},
	} {
		name := fmt.Sprintf("ceph0%d", i+1)
		hosts = append(hosts, pveNode(pve, name, "ceph-prod", true, guests))
	}
	hosts = append(hosts, winHost("win-pc01", "PC-BUERO01", "Windows 11 Pro", "10.0.26100", "24H2", "workstation", "26100.2605"),
		winHost("win-srv01", "SRV-DC01", "Windows Server 2022 Standard", "10.0.20348", "21H2", "server", "20348.2849"))
	hosts = append(hosts, pveNode(pve, "pvesolo", "", false, []simGuest{{"qemu", 500, "running", "nas", false}, {"lxc", 600, "running", "homeassistant", false}}))
	return hosts
}

// winHost is a simulated Windows PC or server.
func winHost(name, hostname, caption, version, display, variant, build string) *simHost {
	h := &simHost{id: "demo-" + name, name: name, group: "Windows", hostname: hostname, pm: "winupdate", uptime: 518400, kernel: build,
		osRelease: fmt.Sprintf("ID=windows\nVERSION_ID=%s\nVERSION_CODENAME=%s\nPRETTY_NAME=\"%s %s\"\nVARIANT_ID=%s\n", version, display, caption, display, variant),
		installed: []pkg{{name: "KB5046617", version: "installiert", arch: "x86_64"}, {name: "Google Chrome", version: "131.0.6778.86", arch: "x86_64"},
			{name: "7-Zip 24.08 (x64)", version: "24.08", arch: "x86_64"}, {name: "Mozilla Firefox (x64 de)", version: "133.0", arch: "x86_64"}},
		upgradable: []upg{
			{name: "KB5048667", new: "verfügbar", origin: "Windows Update", security: true, advisory: "KB5048667", sev: "Critical",
				title: "2024-12 Kumulatives Update für " + caption + " (KB5048667)"},
			{name: "KB2267602", new: "verfügbar", origin: "Defender-Signaturen", security: true, advisory: "KB2267602",
				title: "Security Intelligence-Update für Microsoft Defender Antivirus - KB2267602"},
			{name: "KB5049613", new: "verfügbar", origin: "Windows Update", advisory: "KB5049613", title: "Kumulatives Update für .NET Framework 3.5 und 4.8.1"},
			{name: "upd-1a2b3c4d", new: "verfügbar", origin: "Treiber", title: "Intel Corporation - Display - 31.0.101.5590"},
			{name: "winget:Google.Chrome", new: "131.0.6778.140", origin: "winget", title: "winget:Google.Chrome"},
			{name: "winget:7zip.7zip", new: "24.09", origin: "winget", title: "winget:7zip.7zip"},
		},
	}
	if variant == "workstation" {
		h.upgradable = append(h.upgradable, upg{name: "KB5044284", new: "verfügbar", origin: "Feature-Upgrade", advisory: "KB5044284", title: "Windows 11, Version 25H2"})
	}
	return h
}

// pveNode is another Proxmox VE node like the template (packages, updates).
func pveNode(tpl *simHost, name, cluster string, ceph bool, guests []simGuest) *simHost {
	return &simHost{id: "demo-" + name, name: name, group: "Proxmox (Patchplan)", hostname: name + ".example.de", pm: "apt", uptime: 3888000,
		kernel: tpl.kernel, osRelease: tpl.osRelease, installed: slices.Clone(tpl.installed), upgradable: slices.Clone(tpl.upgradable),
		newKernel: tpl.newKernel, node: name, cluster: cluster, pveVersion: "8.2.7", ceph: ceph, guests: guests}
}
