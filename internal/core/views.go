package core

import (
	"slices"
	"strings"
	"time"

	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
	"pk95patch/internal/store"
	"pk95patch/internal/vuln"
)

// Host states shown in the UI.
const (
	StateOK       = "ok"       // up to date
	StateUpdates  = "updates"  // updates without security relevance
	StateSecurity = "security" // security updates pending
	StateError    = "error"    // the last scan failed
	StateOffline  = "offline"  // agent silent for 10 minutes (HostRow.Away: not long enough to be a problem)
	StateNew      = "new"      // never scanned
	StateDisabled = "disabled"
	StateEOL      = "eol" // no pending updates, but the operating system has no support any more
)

// JobBrief is a running or queued job in lists.
type JobBrief struct {
	ID      int64  `json:"id"`
	Kind    string `json:"kind"`
	State   string `json:"state"`
	Started int64  `json:"started,omitempty"`
}

// VulnCounts summarizes findings.
//
// The severity counts are the actionable findings: a fixed version exists, an update closes
// them. Findings without a fix (the distribution has none yet or rates them unimportant to
// fix) are counted apart – they must not make a fully patched host look like an unpatched one.
type VulnCounts struct {
	Critical     int `json:"critical"`
	High         int `json:"high"`
	Medium       int `json:"medium"`
	Low          int `json:"low"`
	Unknown      int `json:"unknown"`
	Fixable      int `json:"fixable"`       // critical + high with a fix
	Open         int `json:"open"`          // all findings without a fix
	OpenCritical int `json:"open_critical"` // of those: critical
	OpenHigh     int `json:"open_high"`     // of those: high
}

func (v *VulnCounts) add(f vuln.Finding) {
	if f.Fixed == "" {
		v.Open++
		switch f.Severity {
		case vuln.SevCritical:
			v.OpenCritical++
		case vuln.SevHigh:
			v.OpenHigh++
		}
		return
	}
	switch f.Severity {
	case vuln.SevCritical:
		v.Critical++
	case vuln.SevHigh:
		v.High++
	case vuln.SevMedium:
		v.Medium++
	case vuln.SevLow:
		v.Low++
	default:
		v.Unknown++
	}
	if vuln.SevRank(f.Severity) >= vuln.SevRank(vuln.SevHigh) {
		v.Fixable++
	}
}

// HostRow is a host in lists.
type HostRow struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Transport string `json:"transport"`
	Address   string `json:"address,omitempty"`
	GroupID   string `json:"group_id"`
	GroupName string `json:"group_name"`
	GroupMode string `json:"group_mode"`
	Site      string `json:"site,omitempty"`
	State     string `json:"state"`
	OS        string `json:"os"`
	OSID      string `json:"os_id"`
	Kernel    string `json:"kernel"`
	Updates   int    `json:"updates"`
	Security  int    `json:"security"`
	Reboot    bool   `json:"reboot"`
	Restart   int    `json:"restart"` // services running replaced code (not protected)
	// Rebooting: when a restart was triggered that the host has not reported back from yet.
	Rebooting int64 `json:"rebooting,omitempty"`
	// DockerUpdates: containers with a newer image that can be updated here.
	DockerUpdates int `json:"docker_updates,omitempty"`
	// AppUpdates: web applications with something to install.
	AppUpdates  int        `json:"app_updates,omitempty"`
	Scanned     int64      `json:"scanned"`
	LastUpgrade int64      `json:"last_upgrade"`
	LastError   string     `json:"last_error,omitempty"`
	Job         *JobBrief  `json:"job,omitempty"`
	Vulns       VulnCounts `json:"vulns"`
	EOL         string     `json:"eol"`                  // worst EOL state of OS and software ("" = fine)
	EOLItems    []string   `json:"eol_items,omitempty"`  // without support
	SoonItems   []string   `json:"soon_items,omitempty"` // support ends within 180 days
	// Assessed: the vulnerability lookup ran for this host (counts of 0 then mean "none known").
	Assessed bool `json:"assessed"`
	// Incomplete: the lookup is still missing something (not run yet, or OSV did not answer).
	Incomplete bool                `json:"incomplete,omitempty"`
	PVE        *hostscript.PVEInfo `json:"pve,omitempty"`
	// RepoIssues: known repository problems from the last scan.
	RepoIssues   []string `json:"repo_issues,omitempty"`
	Container    string   `json:"container,omitempty"` // lxc, docker … (no kernel of its own)
	VM           string   `json:"vm,omitempty"`        // kvm, vmware …
	OSEOL        string   `json:"os_eol,omitempty"`
	AgentVersion string   `json:"agent_version,omitempty"`
	LastSeen     int64    `json:"last_seen,omitempty"`
	// Away: offline, but not yet as long as Settings.OfflineAfter – no problem so far.
	Away       bool     `json:"away,omitempty"`
	NextWindow int64    `json:"next_window,omitempty"`
	Frozen     string   `json:"frozen,omitempty"` // a freeze period is on: until (DD.MM.YYYY)
	Auto       []string `json:"auto,omitempty"`
	Disabled   bool     `json:"disabled,omitempty"`
	Software   []string `json:"software"` // "PHP 8.2" …
}

// eolRank: only an ended or ending support is worth a column in lists.
var eolRank = map[string]int{vuln.EOLEnded: 2, vuln.EOLSoon: 1}

func worseEOL(a, b string) string {
	if eolRank[b] > eolRank[a] {
		return b
	}
	return a
}

func (r *HostRow) addEOL(state, item string) {
	if state == vuln.EOLEnded {
		r.EOLItems = append(r.EOLItems, item)
	} else {
		r.SoonItems = append(r.SoonItems, item)
	}
}

// failing: the client has not answered for too long or its last check failed. Open security updates decide the
// state first, so the state alone does not tell.
func (r HostRow) failing() bool {
	return r.State == StateOffline && !r.Away || r.State == StateError || r.LastError != ""
}

// row builds the list entry of a host.
func (c *Core) row(h model.Host, groups map[string]model.Group, jobs map[string]JobBrief, now time.Time) HostRow {
	st := c.State(h.ID)
	rk := c.HostRisk(h.ID)
	g, ok := groups[h.GroupID]
	if !ok {
		g = groups[DefaultGroupID]
	}
	r := HostRow{ID: h.ID, Name: h.Name, Transport: h.Transport, Address: h.Address, GroupID: g.ID, GroupName: g.Name,
		GroupMode: g.Mode, OS: st.Inv.OS.Name, OSID: st.Inv.OS.ID, Kernel: st.Inv.Kernel, Scanned: st.Scanned,
		LastUpgrade: st.LastUpgrade, Reboot: st.Inv.RebootRequired(), AgentVersion: h.AgentVersion, Auto: st.Inv.Auto,
		Disabled: h.Disabled, Software: []string{}, Site: h.Site}
	if len(st.Inv.Docker) > 0 {
		r.DockerUpdates = dockerUpdates(st.Inv, rk.Docker)
	}
	if len(st.Inv.Apps) > 0 {
		r.AppUpdates = appUpdates(st.Inv, rk)
	}
	if st.RebootJob > st.InvJob && c.now().Unix()-st.RebootAt < 1800 {
		r.Rebooting = st.RebootAt
	}
	for _, s := range st.Inv.Restart {
		if !s.Protected {
			r.Restart++
		}
	}
	if h.Transport == model.TransportAgent {
		r.LastSeen = c.lastSeen(h)
	}
	r.Updates = len(st.Inv.Upgradable)
	r.Security = countSecurity(st.Inv)
	if st.LastErrorAt > st.Scanned {
		r.LastError = st.LastError
	} else {
		r.LastError = sourceError(st.Inv)
	}
	if j, ok := jobs[h.ID]; ok {
		jj := j
		r.Job = &jj
	}
	if t := c.nextRunFree(g, st, now); !t.IsZero() {
		r.NextWindow = t.Unix()
	}
	if g.Mode != model.ModeOff {
		if f := c.frozenAt(g, now); f != nil {
			r.Frozen = dayDE(f.To)
		}
	}
	if rk.OS != nil {
		r.OSEOL = rk.OS.State
		if eolRank[rk.OS.State] > 0 {
			r.EOL = worseEOL(r.EOL, rk.OS.State)
			r.addEOL(rk.OS.State, firstNonEmpty(st.Inv.OS.Name, "Betriebssystem"))
		}
	}
	for _, sw := range rk.Software {
		r.Software = append(r.Software, strings.TrimSpace(sw.Name+" "+sw.Cycle))
		for _, f := range sw.Vulns {
			r.Vulns.add(f)
		}
		if sw.EOL != nil && eolRank[sw.EOL.State] > 0 && sw.EOL.Via != "os" { // "os": the OS entry says it
			r.EOL = worseEOL(r.EOL, sw.EOL.State)
			r.addEOL(sw.EOL.State, sw.Name+" "+sw.Cycle)
		}
	}
	// findings that are there count, but an incomplete lookup without any proves nothing
	r.Assessed = rk.Updated > 0 && rk.Online && rk.Ecosystem != "" && (!rk.Partial || r.Vulns != VulnCounts{})
	r.Incomplete = st.Scanned > 0 && (rk.Updated == 0 || rk.Partial)
	r.PVE, r.RepoIssues, r.Container, r.VM = st.Inv.PVE, st.Inv.RepoIssues, st.Inv.Container, st.Inv.VM
	if len(rk.Software) == 0 {
		for _, f := range st.Software {
			r.Software = append(r.Software, strings.TrimSpace(f.Name+" "+f.Cycle))
		}
	}
	switch {
	case h.Disabled:
		r.State = StateDisabled
	case h.Transport == model.TransportAgent && now.Unix()-r.LastSeen > silentAfter:
		r.State, r.Away = StateOffline, now.Unix()-r.LastSeen <= int64(c.Settings().OfflineAfter)*60
	case st.Scanned == 0 && r.LastError == "":
		r.State = StateNew
	case r.LastError != "" && st.Scanned == 0:
		r.State = StateError
	case r.Security > 0:
		r.State = StateSecurity
	case r.LastError != "":
		r.State = StateError
	case r.OSEOL == vuln.EOLEnded:
		r.State = StateEOL
	case r.Updates > 0:
		r.State = StateUpdates
	default:
		r.State = StateOK
	}
	return r
}

func (c *Core) activeJobs() map[string]JobBrief {
	out := map[string]JobBrief{}
	list, _ := c.St.Jobs(store.JobFilter{States: []string{model.JobQueued, model.JobRunning}, Limit: 1000})
	for _, j := range list {
		cur, ok := out[j.HostID]
		// running beats queued; otherwise the oldest
		if !ok || (j.State == model.JobRunning && cur.State != model.JobRunning) || (j.State == cur.State && j.ID < cur.ID) {
			out[j.HostID] = JobBrief{ID: j.ID, Kind: j.Kind, State: j.State, Started: j.Started}
		}
	}
	return out
}

func (c *Core) groupMap() map[string]model.Group {
	m := map[string]model.Group{}
	for _, g := range c.Groups() {
		m[g.ID] = g
	}
	return m
}

// Rows lists all hosts.
func (c *Core) Rows() []HostRow {
	groups, jobs, now := c.groupMap(), c.activeJobs(), c.now()
	out := []HostRow{}
	for _, h := range c.Hosts() {
		out = append(out, c.row(h, groups, jobs, now))
	}
	slices.SortFunc(out, func(a, b HostRow) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

// Row returns the list entry of one host.
func (c *Core) Row(id string) (HostRow, error) {
	h, err := c.Host(id)
	if err != nil {
		return HostRow{}, err
	}
	return c.row(h, c.groupMap(), c.activeJobs(), c.now()), nil
}

// HostDetail is the host page.
type HostDetail struct {
	Host        model.Host           `json:"host"`
	Row         HostRow              `json:"row"`
	Group       model.Group          `json:"group"`
	Inv         hostscript.Inventory `json:"inv"`
	Risk        Risk                 `json:"risk"`
	Jobs        []model.Job          `json:"jobs"`
	Fingerprint string               `json:"fingerprint,omitempty"` // SSH host key
	Policy      PolicyPreview        `json:"policy"`
	// RebootHold: why a needed restart does not happen automatically (Proxmox rules).
	RebootHold string `json:"reboot_hold,omitempty"`
	// Release: a Debian major upgrade the host could get.
	Release *ReleaseOffer `json:"release,omitempty"`
	// Blocked: updates held back by update blocks (package name → block).
	Blocked map[string]BlockRef `json:"blocked"`
	// Containers: Docker containers with their update state; Apps: the web applications.
	Containers []ContainerView `json:"containers"`
	Apps       []AppView       `json:"apps"`
}

// PolicyPreview tells what the next window would install.
type PolicyPreview struct {
	Next     int64    `json:"next,omitempty"`
	Packages []string `json:"packages"`
	Held     []string `json:"held"` // excluded by the policy or held on the host
	// Full: the run is a full-upgrade (held-back packages too), Remove what it removes.
	Full   bool     `json:"full,omitempty"`
	Remove []string `json:"remove,omitempty"`
	// Ring: the rollout ring this policy waits for.
	Ring *RingInfo `json:"ring,omitempty"`
	// Docker: the Compose services the policy updates in its next Docker window (DockerNext:
	// the policy's own Docker window; empty when the containers go with the package window).
	Docker     []string `json:"docker,omitempty"`
	DockerNext int64    `json:"docker_next,omitempty"`
	// Apps: the web applications the policy updates in its next application window (AppsNext:
	// the own window; empty when they go with the package window).
	Apps     []string `json:"apps,omitempty"`
	AppsNext int64    `json:"apps_next,omitempty"`
}

// Detail returns the host page (the installed package list is left out: see Packages).
func (c *Core) Detail(id string, keyFP func(string) string) (HostDetail, error) {
	h, err := c.Host(id)
	if err != nil {
		return HostDetail{}, err
	}
	groups := c.groupMap()
	now := c.now()
	d := HostDetail{Host: h, Row: c.row(h, groups, c.activeJobs(), now), Risk: c.HostRisk(id)}
	d.Group = groups[d.Row.GroupID]
	st := c.State(id)
	d.Inv = st.Inv
	d.Inv.Installed = nil
	if d.Risk.Software == nil {
		d.Risk.Software = []SoftwareRisk{}
		for _, f := range st.Software {
			d.Risk.Software = append(d.Risk.Software, SoftwareRisk{Found: f, Vulns: []vuln.Finding{}, Counts: map[string]int{}})
		}
	}
	d.Jobs, _ = c.St.Jobs(store.JobFilter{HostID: id, Limit: 30})
	if st.Inv.RebootRequired() && st.Inv.PVE != nil {
		d.RebootHold = c.RebootHold(h, d.Group, d.Group.Mode == model.ModeOff || d.Group.Reboot != model.RebootNeeded)
	}
	d.Release = c.releaseOffer(st)
	d.Blocked = c.blockedUpdates(h, st)
	d.Containers = containerViews(st.Inv, c.HostRisk(h.ID).Docker)
	d.Apps = appViews(st.Inv, c.HostRisk(h.ID))
	if h.HostKey != "" && keyFP != nil {
		d.Fingerprint = keyFP(h.HostKey)
	}
	d.Policy.Docker = policyTargets(d.Group, d.Containers)
	d.Policy.Apps = policyApps(d.Group, d.Apps)
	if t := c.laneNext(laneDocker, d.Group, st, now); !t.IsZero() {
		d.Policy.DockerNext = t.Unix()
	}
	if t := c.laneNext(laneApps, d.Group, st, now); !t.IsZero() {
		d.Policy.AppsNext = t.Unix()
	}
	if d.Group.Mode != model.ModeOff {
		blocks := c.blocksFor(h)
		p, _, ring := c.policyRun(h, d.Group, st, now)
		d.Policy.Next, d.Policy.Ring = d.Row.NextWindow, ring
		names := map[string]bool{}
		for _, n := range p.Packages {
			names[n] = true
		}
		d.Policy.Packages, d.Policy.Held = []string{}, []string{}
		for _, u := range st.Inv.Upgradable {
			if !windowsWanted(d.Group, u) || d.Group.Mode == model.ModeSecurity && !u.Security && !(u.Origin == "winget" && d.Group.Winget == "always") {
				continue
			}
			if MatchAny(u.Name, d.Group.Exclude) || slices.Contains(st.Inv.Held, u.Name) || blockedBy(blocks, u.Name, u.New) != nil {
				d.Policy.Held = append(d.Policy.Held, u.Name)
				continue
			}
			if p.Mode == model.ModePackages && !names[u.Name] {
				continue // waiting for the delay
			}
			d.Policy.Packages = append(d.Policy.Packages, u.Name)
		}
		if p.Mode == model.ModeFull {
			d.Policy.Full, d.Policy.Remove = true, p.Remove
			for _, k := range st.Inv.KeptBack {
				if !MatchAny(k, d.Group.Exclude) && !slices.Contains(st.Inv.Held, k) && !slices.Contains(d.Policy.Packages, k) {
					d.Policy.Packages = append(d.Policy.Packages, k)
				}
			}
		}
	}
	return d, nil
}

// Installed returns the installed packages of a host.
func (c *Core) Installed(id string) []hostscript.Package {
	if list := c.packages(id); list != nil {
		return list
	}
	return []hostscript.Package{}
}

// Overview is the dashboard.
type Overview struct {
	Hosts    []HostRow     `json:"hosts"`
	Totals   Totals        `json:"totals"`
	Running  []model.Job   `json:"running"`
	Recent   []model.Job   `json:"recent"`
	Upcoming []Upcoming    `json:"upcoming"`
	Events   []store.Event `json:"events"`
}

// Totals are the counters of the dashboard.
type Totals struct {
	Hosts      int        `json:"hosts"`
	OK         int        `json:"ok"`
	Security   int        `json:"security"`   // hosts with security updates
	SecPkgs    int        `json:"sec_pkgs"`   // security updates over all hosts
	Updates    int        `json:"updates"`    // hosts with any update
	AllPkgs    int        `json:"all_pkgs"`   // updates over all hosts
	Reboot     int        `json:"reboot"`     // hosts needing a restart
	Errors     int        `json:"errors"`     // failed scans and offline agents
	EOL        int        `json:"eol"`        // hosts with software or OS without support
	EOLSoon    int        `json:"eol_soon"`   // hosts where support ends within 180 days
	Auto       int        `json:"auto"`       // hosts in a group with automatic installation
	Vulns      VulnCounts `json:"vulns"`      // unique findings over all hosts
	VulnHosts  int        `json:"vuln_hosts"` // hosts with critical or high findings
	LastScan   int64      `json:"last_scan"`
	Unassessed int        `json:"unassessed"` // hosts whose vulnerability lookup is missing or incomplete
}

// Upcoming is a maintenance window that will install something.
type Upcoming struct {
	HostID   string `json:"host_id"`
	Host     string `json:"host"`
	Group    string `json:"group"`
	Mode     string `json:"mode"`
	Start    int64  `json:"start"`
	Packages int    `json:"packages"`
	Reboot   bool   `json:"reboot"`
}

// Overview builds the dashboard.
func (c *Core) Overview() Overview { return c.overviewOf(c.Rows()) }

// overviewOf builds the dashboard of some hosts (the report of one site).
func (c *Core) overviewOf(rows []HostRow) Overview {
	o := Overview{Hosts: rows, Upcoming: []Upcoming{}}
	groups := c.groupMap()
	now := c.now()
	seen := map[string]vuln.Finding{}
	for _, r := range o.Hosts {
		if r.Disabled {
			continue
		}
		t := &o.Totals
		t.Hosts++
		switch {
		case r.failing():
			t.Errors++
		case r.State == StateOK:
			t.OK++
		}
		if r.Security > 0 {
			t.Security++
			t.SecPkgs += r.Security
		}
		if r.Updates > 0 {
			t.Updates++
			t.AllPkgs += r.Updates
		}
		if r.Reboot {
			t.Reboot++
		}
		switch r.EOL {
		case vuln.EOLEnded:
			t.EOL++
		case vuln.EOLSoon:
			t.EOLSoon++
		}
		if r.GroupMode != model.ModeOff {
			t.Auto++
		}
		t.LastScan = max(t.LastScan, r.Scanned)
		if r.Vulns.Critical+r.Vulns.High > 0 {
			t.VulnHosts++
		}
		rk := c.HostRisk(r.ID)
		if r.Incomplete {
			t.Unassessed++
		}
		for _, sw := range rk.Software {
			for _, f := range sw.Vulns {
				// one finding per CVE; it counts as fixable when a fix exists on any host
				if old, ok := seen[f.ID]; !ok || (old.Fixed == "" && f.Fixed != "") {
					seen[f.ID] = f
				}
			}
		}
		if r.NextWindow > 0 && r.State != StateOffline {
			g := groups[r.GroupID]
			hh, _ := c.Host(r.ID)
			p, n, _ := c.policyRun(hh, g, c.State(r.ID), now)
			if n > 0 {
				o.Upcoming = append(o.Upcoming, Upcoming{HostID: r.ID, Host: r.Name, Group: g.Name, Mode: g.Mode, Start: r.NextWindow, Packages: n, Reboot: p.Reboot})
			}
		}
	}
	for _, f := range seen {
		o.Totals.Vulns.add(f)
	}
	slices.SortFunc(o.Upcoming, func(a, b Upcoming) int { return int(a.Start - b.Start) })
	o.Running, _ = c.St.Jobs(store.JobFilter{States: []string{model.JobQueued, model.JobRunning}, Limit: 50})
	o.Recent, _ = c.St.Jobs(store.JobFilter{States: []string{model.JobOK, model.JobFailed}, Kinds: []string{model.JobUpgrade, model.JobReboot, model.JobRelease, model.JobDocker, model.JobApp}, Limit: 12})
	o.Events = []store.Event{}
	return o
}

// SoftwareEntry is one software version on one host (page "Wichtige Pakete").
type SoftwareEntry struct {
	SoftwareRisk
	HostID string `json:"host_id"`
	Host   string `json:"host"`
	HostOS string `json:"host_os"`
	// Assessed: no findings means "none known" (false also where OSV does not know the package).
	Assessed bool `json:"assessed"`
	// Kept: packages of this software whose update apt holds back; Holds: the packages on hold
	// (apt-mark hold) among everything held back on the host – usually the reason.
	Kept  []string `json:"kept,omitempty"`
	Holds []string `json:"holds,omitempty"`
}

// SoftwareList returns all important software on all hosts.
func (c *Core) SoftwareList() []SoftwareEntry {
	out := []SoftwareEntry{}
	for _, h := range c.Hosts() {
		if h.Disabled {
			continue
		}
		st := c.State(h.ID)
		rk := c.HostRisk(h.ID)
		list := rk.Software
		if rk.Updated == 0 || len(list) == 0 && len(st.Software) > 0 {
			list = nil
			for _, f := range st.Software {
				list = append(list, SoftwareRisk{Found: f, Vulns: []vuln.Finding{}, Counts: map[string]int{}})
			}
		}
		for _, sw := range list {
			e := SoftwareEntry{SoftwareRisk: sw, HostID: h.ID, Host: h.Name, HostOS: st.Inv.OS.Name, Assessed: rk.Updated > 0 && rk.Online && sw.Checked}
			for _, n := range sw.Packages {
				if slices.Contains(st.Inv.KeptBack, n) {
					e.Kept = append(e.Kept, n)
				}
			}
			if len(e.Kept) > 0 {
				for _, n := range st.Inv.KeptBack {
					if slices.Contains(st.Inv.Held, n) {
						e.Holds = append(e.Holds, n)
					}
				}
			}
			if len(e.Vulns) > 25 {
				e.Vulns = e.Vulns[:25] // the list shows counts; the host page has all
			}
			out = append(out, e)
		}
	}
	return out
}

// VulnEntry is one vulnerability over all hosts.
type VulnEntry struct {
	vuln.Finding
	Software string         `json:"software"`
	Hosts    []VulnHostItem `json:"hosts"`
}

// VulnHostItem is one affected host of a vulnerability.
type VulnHostItem struct {
	HostID  string `json:"host_id"`
	Host    string `json:"host"`
	Package string `json:"package"`
	Version string `json:"version"`
	Fixed   string `json:"fixed,omitempty"`
	Upgrade string `json:"upgrade,omitempty"` // update available on the host
	// Unoffered: fixed in this version, but the package there is left over and gets no updates.
	Unoffered string `json:"unoffered,omitempty"`
}

// Vulns lists all findings, worst first.
func (c *Core) Vulns() []VulnEntry {
	byID := map[string]*VulnEntry{}
	var order []string
	for _, h := range c.Hosts() {
		if h.Disabled {
			continue
		}
		for _, sw := range c.HostRisk(h.ID).Software {
			for _, f := range sw.Vulns {
				e := byID[f.ID]
				if e == nil {
					e = &VulnEntry{Finding: f, Software: strings.TrimSpace(sw.Name)}
					byID[f.ID] = e
					order = append(order, f.ID)
				} else if vuln.SevRank(f.Severity) > vuln.SevRank(e.Severity) {
					e.Severity, e.Score = f.Severity, f.Score
				}
				e.Hosts = append(e.Hosts, VulnHostItem{HostID: h.ID, Host: h.Name, Package: sw.Source, Version: sw.SourceVersion, Fixed: f.Fixed, Upgrade: sw.Upgrade, Unoffered: f.Unoffered})
				if e.Fixed == "" {
					e.Fixed = f.Fixed
				}
			}
		}
	}
	out := make([]VulnEntry, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	slices.SortStableFunc(out, func(a, b VulnEntry) int {
		if d := vuln.SevRank(b.Severity) - vuln.SevRank(a.Severity); d != 0 {
			return d
		}
		if (a.Fixed != "") != (b.Fixed != "") {
			if a.Fixed != "" {
				return -1
			}
			return 1
		}
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		if len(a.Hosts) != len(b.Hosts) {
			return len(b.Hosts) - len(a.Hosts)
		}
		return strings.Compare(b.ID, a.ID)
	})
	return out
}

// PackageHit is one installed package found by a search.
type PackageHit struct {
	HostID  string `json:"host_id"`
	Host    string `json:"host"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Upgrade string `json:"upgrade,omitempty"`
	Sec     bool   `json:"security,omitempty"`
}

// SearchPackages finds installed packages by name over all hosts (substring, case-insensitive).
func (c *Core) SearchPackages(q string, limit int) ([]PackageHit, bool) {
	q = strings.ToLower(strings.TrimSpace(q))
	out := []PackageHit{}
	if len(q) < 2 {
		return out, false
	}
	more := false
	for _, h := range c.Hosts() {
		st := c.State(h.ID)
		upg := map[string]hostscript.Upgrade{}
		for _, u := range st.Inv.Upgradable {
			upg[u.Name] = u
		}
		for _, p := range c.packages(h.ID) {
			if !strings.Contains(strings.ToLower(p.Name), q) {
				continue
			}
			if len(out) >= limit {
				more = true
				break
			}
			u := upg[p.Name]
			out = append(out, PackageHit{HostID: h.ID, Host: h.Name, Name: p.Name, Version: p.Version, Upgrade: u.New, Sec: u.Security})
		}
	}
	slices.SortStableFunc(out, func(a, b PackageHit) int {
		if a.Name != b.Name {
			return strings.Compare(a.Name, b.Name)
		}
		return strings.Compare(strings.ToLower(a.Host), strings.ToLower(b.Host))
	})
	return out, more
}
