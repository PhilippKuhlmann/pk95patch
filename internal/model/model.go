// Package model holds the types shared by server, agent and web UI (JSON contract).
// Read this file first: it is the contract of PK95 Patch.
package model

import (
	"net"
	"net/url"
)

// Transports: how the server reaches a host.
const (
	TransportAgent = "agent" // pk95patch-agent polls the server over HTTPS
	TransportSSH   = "ssh"   // the server connects over SSH with its own key
	TransportDemo  = "demo"  // simulated host (PK95PATCH_DEMO=1)
)

// Job kinds.
const (
	JobScan    = "scan"    // refresh package lists, read installed and upgradable packages
	JobUpgrade = "upgrade" // install updates
	JobReboot  = "reboot"  // restart the host
	JobRestart = "restart" // restart services that still run replaced code
	JobPVE     = "pve"     // Proxmox VE operation of a patch plan (migrate guests, Ceph noout)
	// Debian major upgrade: the read-only check and the upgrade itself (From → To codenames).
	JobReleaseCheck = "release-check"
	JobRelease      = "release"
	// JobHold locks or unlocks packages (Action hold/unhold, Packages), then scans.
	JobHold = "hold"
	// JobDocker updates Docker Compose services (Targets "project/service").
	JobDocker = "docker"
	// JobApp updates web applications (Targets "wordpress:/path", "nextcloud:/path", "aio";
	// Action core or all, Backup for the Nextcloud AIO backup).
	JobApp = "app"
)

// Actions of a JobApp (and values of Group.Apps).
const (
	AppCore = "core" // the application itself (WordPress core, Nextcloud server, Nextcloud AIO)
	AppAll  = "all"  // plus plugins, themes, translations (WordPress) and apps (Nextcloud)
)

// Actions of a JobPVE.
const (
	PVEMigrate    = "migrate"
	PVENooutSet   = "noout-set"
	PVENooutUnset = "noout-unset"
)

// Block keeps an update from being installed (stored as object "block") until it is released.
type Block struct {
	ID string `json:"id"`
	// Pattern: package name or pattern with * (e.g. "php8.4-*").
	Pattern string `json:"pattern"`
	// Version: only this version ("8.4.24" covers 8.4.24-1+deb12u1); empty = every version.
	Version string `json:"version,omitempty"`
	// Scope: all, group or host (Target is the group or host id).
	Scope  string `json:"scope"`
	Target string `json:"target,omitempty"`
	Reason string `json:"reason,omitempty"`
	// Until: released automatically then (unix, 0 = until released by hand).
	Until   int64  `json:"until,omitempty"`
	Created int64  `json:"created"`
	By      string `json:"by"`
}

// Freeze is a period without automatic updates and restarts (stored as object "freeze").
type Freeze struct {
	ID string `json:"id"`
	// From, To: days in the server's time zone, "2006-01-02", both included.
	From string `json:"from"`
	To   string `json:"to"`
	// Scope: all or group (Target is the group id).
	Scope   string `json:"scope"`
	Target  string `json:"target,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Created int64  `json:"created"`
	By      string `json:"by"`
}

// Block scopes.
const (
	BlockAll   = "all"
	BlockGroup = "group"
	BlockHost  = "host"
)

// Spec is the block as the host script takes it: "pattern@version".
func (b Block) Spec() string { return b.Pattern + "@" + b.Version }

// Job states.
const (
	JobQueued   = "queued"
	JobRunning  = "running"
	JobOK       = "ok"
	JobFailed   = "failed"
	JobCanceled = "canceled"
)

// Upgrade modes (policy and manual upgrade).
const (
	ModeOff      = "off"      // only report (policy), never install automatically
	ModeSecurity = "security" // security updates only
	ModeAll      = "all"      // all updates
	ModePackages = "packages" // the listed packages only (manual)
	ModeFull     = "full"     // apt full-upgrade incl. held-back packages (removals in Remove)

	FullSafe      = "safe"   // Group.FullUpgrade: only without removals
	FullRemove    = "remove" // Group.FullUpgrade: with the previewed removals
	MaxAutoRemove = 10
)

// Reboot policies.
const (
	RebootNever  = "never"  // never reboot automatically
	RebootNeeded = "needed" // reboot inside the window when the host requires it
)

// Host is a managed Linux server (stored as object "host").
type Host struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Transport string `json:"transport"`
	GroupID   string `json:"group_id"`
	Notes     string `json:"notes,omitempty"`
	Disabled  bool   `json:"disabled,omitempty"`
	// Site: free-text location (lists, filters, report per site). One installation serves one
	// customer – there is no customer field.
	Site string `json:"site,omitempty"`

	// SSH
	Address string `json:"address,omitempty"` // host name or IP
	Port    int    `json:"port,omitempty"`    // default 22
	User    string `json:"user,omitempty"`    // default root
	Sudo    bool   `json:"sudo,omitempty"`    // run the scripts with "sudo -n" (user is not root)
	// HostKey is the SSH host key seen on first contact (trust on first use), as
	// "ssh-ed25519 AAAA…". A different key later is refused until the user resets it.
	HostKey string `json:"host_key,omitempty"`

	// Agent
	AgentID      string `json:"agent_id,omitempty"` // machine ID reported at registration
	AgentVersion string `json:"agent_version,omitempty"`
	LastSeen     int64  `json:"last_seen,omitempty"` // unix seconds of the last agent poll

	Created int64 `json:"created"`
}

// Group is an update policy for a set of hosts (stored as object "group").
type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Mode of automatic installation: off, security, all.
	Mode string `json:"mode"`
	// Days of the maintenance window (0 = Sunday … 6 = Saturday); empty = every day.
	Days []int `json:"days"`
	// Start of the window "HH:MM" (server time zone) and its length in minutes.
	Start    string `json:"start"`
	Duration int    `json:"duration"`
	// Reboot policy: never, needed.
	Reboot string `json:"reboot"`
	// Exclude lists package names or patterns with * that are never installed automatically
	// (e.g. "mysql-*", "linux-image-*").
	Exclude []string `json:"exclude"`
	// Delay holds back updates until they have been known for that many days (0 = off).
	Delay int `json:"delay"`
	// RebootPVE allows automatic restarts of Proxmox VE nodes (only without running guests,
	// with quorum and one node per cluster at a time; see core.RebootHold).
	RebootPVE bool `json:"reboot_pve,omitempty"`
	// RestartServices: after installing, restart the services that still run replaced code
	// (protected services excepted; see hostscript pk_protected).
	RestartServices bool `json:"restart_services,omitempty"`
	// FullUpgrade: also install packages apt holds back (full-upgrade) in policy runs of mode
	// "all" without delay: "" never, "safe" only when nothing is removed, "remove" also with
	// the removals the last scan's preview showed (at most MaxAutoRemove, none excluded).
	FullUpgrade string `json:"full_upgrade,omitempty"`
	// After (rollout ring): install an update only when it ran successfully for AfterDays days
	// on the servers of this earlier policy ("" = no ring).
	After     string `json:"after,omitempty"`
	AfterDays int    `json:"after_days,omitempty"`
	// Windows: Drivers – install driver updates too (mode all); Winget – "" with "Alle Updates",
	// "always" also with "Sicherheitsupdates", "never".
	Drivers bool   `json:"drivers,omitempty"`
	Winget  string `json:"winget,omitempty"`
	// Docker: "update" – update the Compose services with a newer image automatically
	// (exclusions match "docker:project/service" or the image); "" off. Without DockerOwn it
	// runs in the package window after the package run; with DockerOwn in its own window
	// (DockerDays/DockerStart/DockerDuration, like Days/Start/Duration), whatever Mode says.
	Docker         string `json:"docker,omitempty"`
	DockerOwn      bool   `json:"docker_own,omitempty"`
	DockerDays     []int  `json:"docker_days,omitempty"`
	DockerStart    string `json:"docker_start,omitempty"`
	DockerDuration int    `json:"docker_duration,omitempty"`
	// Apps: update web applications (WordPress, Nextcloud, Nextcloud AIO) automatically –
	// "" off, AppCore or AppAll. Like Docker: without AppsOwn in the package window after the
	// package run, with AppsOwn in their own window (AppsDays/AppsStart/AppsDuration).
	Apps         string `json:"apps,omitempty"`
	AppsOwn      bool   `json:"apps_own,omitempty"`
	AppsDays     []int  `json:"apps_days,omitempty"`
	AppsStart    string `json:"apps_start,omitempty"`
	AppsDuration int    `json:"apps_duration,omitempty"`
	Notes        string `json:"notes,omitempty"`
	// Builtin marks the default group (cannot be deleted).
	Builtin bool `json:"builtin,omitempty"`
}

// JobParams are the parameters of a job. Agents validate them before running a script.
type JobParams struct {
	Mode     string   `json:"mode,omitempty"`     // upgrade: security, all, packages
	Packages []string `json:"packages,omitempty"` // upgrade mode packages
	Exclude  []string `json:"exclude,omitempty"`  // upgrade: never touch these (patterns)
	// Remove (mode full): the packages the user allowed full-upgrade to remove (from the preview).
	Remove []string `json:"remove,omitempty"`
	Reboot bool     `json:"reboot,omitempty"` // upgrade: reboot afterwards when required
	// Guard (reboot): on Proxmox hosts restart only when no guests and tasks run right now
	// (checked on the host); set for automatic reboots.
	Guard bool `json:"guard,omitempty"`
	// Restart (upgrade): afterwards restart the services that still use replaced files.
	Restart bool `json:"restart,omitempty"`
	// Fallback (upgrade mode full, policy runs): when apt wants other removals than allowed,
	// install the rest without removals instead of failing.
	Fallback bool `json:"fallback,omitempty"`
	// Units (restart): the systemd services to restart.
	Units []string `json:"units,omitempty"`
	// Action (pve): migrate, noout-set, noout-unset; (hold): hold, unhold; (app): core, all.
	Action string `json:"action,omitempty"`
	// Moves (pve migrate): "type:vmid:from:to" (type qemu or lxc, from/to Proxmox node names).
	Moves []string `json:"moves,omitempty"`
	// From, To (release, release-check): Debian codenames, e.g. bookworm → trixie.
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	// Disable (release): source files (base names) to disable instead of switching them.
	Disable []string `json:"disable,omitempty"`
	// Block (upgrade): updates PK95 Patch blocks, "pattern@version" (version empty = all).
	Block []string `json:"block,omitempty"`
	// Pin (upgrade, policy runs with delay or rollout ring): "name@version" – the package is
	// installed only when this is still its new version (a newer one was not approved yet).
	Pin []string `json:"pin,omitempty"`
	// Drivers, Winget (upgrade, Windows): see Group.
	Drivers bool   `json:"drivers,omitempty"`
	Winget  string `json:"winget,omitempty"`
	// Countdown (reboot, Windows): seconds signed-in users get before the restart.
	Countdown int `json:"countdown,omitempty"`
	// Targets (docker): Compose services "project/service"; (app): "wordpress:/path",
	// "nextcloud:/path" or "aio".
	Targets []string `json:"targets,omitempty"`
	// Backup (app): Nextcloud AIO creates its backup first (WordPress always exports the
	// database before).
	Backup bool `json:"backup,omitempty"`
	// Since (scan, upgrade, release, hold): the newest package change the server knows from the
	// host's own logs (unix, host clock); the script reports the changes from there on.
	Since int64 `json:"since,omitempty"`
}

// Job is one scan, upgrade or reboot of a host.
type Job struct {
	ID       int64     `json:"id"`
	HostID   string    `json:"host_id"`
	HostName string    `json:"host_name"`
	Kind     string    `json:"kind"`
	Params   JobParams `json:"params"`
	Trigger  string    `json:"trigger"` // user name, "Zeitplan" or "Richtlinie"
	State    string    `json:"state"`
	Created  int64     `json:"created"`
	Started  int64     `json:"started,omitempty"`
	Ended    int64     `json:"ended,omitempty"`
	Exit     int       `json:"exit"`
	Summary  string    `json:"summary,omitempty"` // one line for lists
	Output   string    `json:"output,omitempty"`  // log (clipped), only in the detail view
	// Changes are the packages an upgrade installed (name, from, to).
	Changes []PkgChange `json:"changes,omitempty"`
	// Deadline (unix): a queued job is not started any more after it (0 = 24 hours after
	// creation). Policy jobs end with their maintenance window, reboots after 15 minutes.
	Deadline int64 `json:"deadline,omitempty"`
}

// PkgChange is one package an upgrade changed.
type PkgChange struct {
	Name string `json:"name"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// PkgEvent is one package change on a host, made by PK95 Patch (JobID set) or by anyone else.
type PkgEvent struct {
	ID int64 `json:"id"`
	TS int64 `json:"ts"` // unix, from the host's log
	// Since > 0: the host has no log of it; a comparison of two scans shows that it happened
	// between Since and TS.
	Since  int64  `json:"since,omitempty"`
	Action string `json:"action"` // install, upgrade, remove, set (installed, version before unknown)
	Name   string `json:"name"`
	Arch   string `json:"arch,omitempty"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Title  string `json:"title,omitempty"` // Windows: the update's title
	// Group: the start of the transaction (or of the cluster of changes) it belongs to.
	Group   int64  `json:"group"`
	JobID   int64  `json:"job_id,omitempty"`  // the PK95 Patch job that made it
	Trigger string `json:"trigger,omitempty"` // who started that job
	Source  string `json:"source"`            // apt, dpkg, rpm, windows, scan (comparison)
	User    string `json:"user,omitempty"`    // apt: who called it with sudo
	Command string `json:"command,omitempty"` // apt: command line; windows: the calling program
}

// ---- agent protocol ----

// AgentRegister is POST /agent/v1/register.
type AgentRegister struct {
	Key      string `json:"key"`
	AgentID  string `json:"agent_id"`
	Hostname string `json:"hostname"`
	Version  string `json:"version"`
	// Token: the current token of a machine that is registered already (proof for a new one).
	Token string `json:"token,omitempty"`
}

// SecureServer reports whether agents may use this server address: HTTPS, or HTTP on the same
// machine (tests). Over plain HTTP anybody on the network could hand the agent a program file.
func SecureServer(addr string) bool {
	u, err := url.Parse(addr)
	if err != nil || u.Host == "" {
		return false
	}
	if u.Scheme == "http" {
		ip := net.ParseIP(u.Hostname())
		return u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
	}
	return u.Scheme == "https"
}

// AgentRegistered is the answer of the registration.
type AgentRegistered struct {
	HostID string `json:"host_id"`
	Token  string `json:"token"`
}

// AgentPoll is POST /agent/v1/poll: the agent asks for work (long poll, ≤ 25 s).
type AgentPoll struct {
	Version  string `json:"version"`
	Hostname string `json:"hostname"`
	OS       string `json:"os,omitempty"`   // runtime.GOOS (agents ≥ 0.1.2)
	Arch     string `json:"arch,omitempty"` // runtime.GOARCH
	// UpdateError: the last self-update failed (version and reason).
	UpdateError string `json:"update_error,omitempty"`
}

// AgentUpdate offers the agent a new version of itself.
type AgentUpdate struct {
	Version string `json:"version"`
	Path    string `json:"path"`   // download path on the server, /agent/download/<os>/<arch>
	SHA256  string `json:"sha256"` // the agent refuses a file with another checksum
	// Manifest is the signed description of the release (release.json, its exact bytes) and
	// Signature its signature. Agents before the check ignore both.
	Manifest  []byte `json:"manifest,omitempty"`
	Signature []byte `json:"signature,omitempty"`
}

// AgentJob is the answer of a poll: a job to run, or ID 0 for none.
type AgentJob struct {
	ID     int64     `json:"id"`
	Kind   string    `json:"kind,omitempty"`
	Params JobParams `json:"params"`
	// Timeout in seconds after which the agent kills the script.
	Timeout int `json:"timeout,omitempty"`
	// Update: a newer agent is available; the agent installs it when it is idle.
	Update *AgentUpdate `json:"update,omitempty"`
}

// AgentProgress is POST /agent/v1/progress: the log of a running job so far.
type AgentProgress struct {
	ID  int64  `json:"id"`
	Log string `json:"log"`
	// Overdue: the time limit is over, but the job goes on – a package manager is still at work
	// and must not be cut off. Sent at least once a minute until the job ends.
	Overdue bool `json:"overdue,omitempty"`
}

// AgentResult is POST /agent/v1/result.
type AgentResult struct {
	ID     int64  `json:"id"`
	Exit   int    `json:"exit"`
	Output string `json:"output"` // stdout of the script (sectioned, see hostscript)
	Log    string `json:"log"`    // stderr (human-readable log)
	Error  string `json:"error,omitempty"`
}
