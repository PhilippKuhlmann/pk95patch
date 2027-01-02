// Package hostscript holds the shell scripts that run on the managed hosts (the same for SSH
// and the agent) and the parser of their output.
//
// A script is lib.sh plus one of scan.sh, upgrade.sh, reboot.sh, prefixed with its validated
// parameters as shell variables. It is fed to "sh -s" on stdin. stdout carries sections
// ("@@name" lines followed by the section's lines), stderr the human-readable log.
package hostscript

import (
	_ "embed"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"pk95patch/internal/model"
)

var (
	//go:embed lib.sh
	libSh string
	//go:embed scan.sh
	scanSh string
	//go:embed upgrade.sh
	upgradeSh string
	//go:embed reboot.sh
	rebootSh string
	//go:embed restart.sh
	restartSh string
	//go:embed pve.sh
	pveSh string
	//go:embed release.sh
	releaseSh string
	//go:embed hold.sh
	holdSh string
	//go:embed docker.sh
	dockerSh string
	//go:embed apps.sh
	appsSh string
)

// composeTarget: "project/service" (Compose project and service names).
var composeTarget = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}/[A-Za-z0-9][A-Za-z0-9_.-]{0,62}$`)

// ValidComposeTarget reports whether s is an acceptable "project/service".
func ValidComposeTarget(s string) bool { return composeTarget.MatchString(s) }

// appTarget: "wordpress:/path" or "nextcloud:/path" (an absolute path of plain characters, no
// "." or ".." part) or "aio" (Nextcloud All-in-One).
// A part may not start with a dot, so "." and ".." cannot occur.
var appTarget = regexp.MustCompile(`^(wordpress|nextcloud):(/[A-Za-z0-9_@+-][A-Za-z0-9._@+-]*)+$`)

// ValidAppTarget reports whether s is an acceptable web application target.
func ValidAppTarget(s string) bool {
	return s == "aio" || len(s) <= 300 && strings.Count(s, "/") <= 16 && appTarget.MatchString(s)
}

// MaxApps bounds the targets of an app job.
const MaxApps = 50

// ReleaseNext maps a Debian codename to the next release the upgrade supports.
var ReleaseNext = map[string]string{"bullseye": "bookworm", "bookworm": "trixie", "focal": "jammy", "jammy": "noble"}

// ReleaseName names a Debian release for the UI.
var ReleaseName = map[string]string{"bullseye": "Debian 11 (bullseye)", "bookworm": "Debian 12 (bookworm)", "trixie": "Debian 13 (trixie)",
	"focal": "Ubuntu 20.04 LTS (focal)", "jammy": "Ubuntu 22.04 LTS (jammy)", "noble": "Ubuntu 24.04 LTS (noble)"}

// Windows feature upgrades: From "win10-22h2" / "win11-23h2", To a newer Windows 11 version.
var (
	winReleaseRe = regexp.MustCompile(`^win1[01]-[0-9]{2}h[12]$`)
	winTargetRe  = regexp.MustCompile(`^win11-[0-9]{2}h[12]$`)
)

// WinReleaseOK: is From → To a Windows feature upgrade PK95 Patch runs?
func WinReleaseOK(from, to string) bool {
	if !winReleaseRe.MatchString(from) || !winTargetRe.MatchString(to) {
		return false
	}
	return strings.HasPrefix(from, "win10") || to[6:] > from[6:]
}

// ReleaseLabel names a release for the UI ("Debian 13 (trixie)", "Windows 11 25H2").
func ReleaseLabel(s string) string {
	if n := ReleaseName[s]; n != "" {
		return n
	}
	if winReleaseRe.MatchString(s) {
		return "Windows " + s[3:5] + " " + strings.ToUpper(s[6:])
	}
	return s
}

var sourceFilePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,100}\.(list|sources)$`)

// movePattern: "qemu:100:pve01:pve02" – guest type, id, source and target node.
var movePattern = regexp.MustCompile(`^(qemu|lxc):[1-9][0-9]{1,8}:[A-Za-z0-9][A-Za-z0-9.-]{0,62}:[A-Za-z0-9][A-Za-z0-9.-]{0,62}$`)

// ValidMove reports whether s is an acceptable migration "type:vmid:from:to".
func ValidMove(s string) bool { return movePattern.MatchString(s) }

// unitPattern: a systemd service name (systemd escapes like \x2d allowed; nothing a shell
// would expand inside single quotes or when splitting words).
var unitPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9@._:\\-]{0,200}\.service$`)

// ValidUnit reports whether s is an acceptable systemd service name.
func ValidUnit(s string) bool { return unitPattern.MatchString(s) }

// MaxUnits bounds the services of a restart job.
const MaxUnits = 100

// namePattern allows package names and shell patterns (*, ?) – nothing a shell would interpret
// inside single quotes, and no option-like leading dash.
var namePattern = regexp.MustCompile(`^[A-Za-z0-9*?][A-Za-z0-9.+_:~*?-]{0,127}$`)

var blockVersionPattern = regexp.MustCompile(`^([0-9A-Za-z][0-9A-Za-z.+~-]{0,63})?$`)

// pinVersionPattern: a complete package version (epoch allowed).
var pinVersionPattern = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+~:_-]{0,127}$`)

// ValidPin: "name@version" for JobParams.Pin.
func ValidPin(s string) bool {
	name, ver, ok := strings.Cut(s, "@")
	return ok && ValidName(name) && !strings.ContainsAny(name, "*?") && pinVersionPattern.MatchString(ver)
}

// ValidBlockVersion: a version (without epoch) a block may name; "" = every version.
func ValidBlockVersion(s string) bool { return blockVersionPattern.MatchString(s) }

// BlockMatches tells whether a block ("pattern" and version) covers an update to newVersion –
// the same rule as pk_blocked in lib.sh.
func BlockMatches(pattern, version, name, newVersion string) bool {
	if !matchPattern(name, pattern) {
		return false
	}
	if version == "" {
		return true
	}
	if i := strings.Index(newVersion, ":"); i >= 0 {
		newVersion = newVersion[i+1:]
	}
	if !strings.HasPrefix(newVersion, version) {
		return false
	}
	rest := newVersion[len(version):]
	return rest == "" || rest[0] < '0' || rest[0] > '9'
}

// matchPattern: shell-like pattern with * and ? (as pk_match).
func matchPattern(name, pattern string) bool {
	ok, err := path.Match(pattern, name)
	return err == nil && ok
}

// ValidName reports whether s is an acceptable package name or pattern.
func ValidName(s string) bool { return namePattern.MatchString(s) }

// MaxNames bounds the package and exclusion lists of a job.
const MaxNames = 500

// Timeout returns how long a job may run (seconds).
func Timeout(kind string) int {
	switch kind {
	case model.JobUpgrade:
		return 3600
	case model.JobReboot:
		return 900 // 5 minutes for a running package manager, 10 for the pre-reboot scripts
	case model.JobPVE:
		return 6 * 3600 // migrations of large guests
	case model.JobRelease:
		return 3 * 3600
	case model.JobDocker:
		return 3600
	case model.JobApp:
		return 3 * 3600 // Nextcloud AIO: backup, then image pulls of all containers
	}
	return 900
}

// Validate checks the job kind and its parameters. Agents call it before running anything the
// server sent, so a compromised server cannot smuggle shell code into a script.
func Validate(kind string, p model.JobParams) error {
	if p.Since < 0 {
		return errors.New("ungültiger Zeitpunkt")
	}
	// The builders put values into single-quoted shell and PowerShell strings. Whatever the job
	// kind checks below, no value may carry a quote or a control character.
	if err := plainParams(p); err != nil {
		return err
	}
	switch kind {
	case model.JobScan, model.JobReboot:
		return nil
	case model.JobDocker:
		if len(p.Targets) == 0 || len(p.Targets) > MaxUnits {
			return errors.New("keine oder zu viele Container")
		}
		for _, t := range p.Targets {
			if !ValidComposeTarget(t) {
				return fmt.Errorf("ungültiger Compose-Dienst %q", t)
			}
		}
		return nil
	case model.JobApp:
		if p.Action != model.AppCore && p.Action != model.AppAll {
			return fmt.Errorf("unbekannter Umfang %q", p.Action)
		}
		if len(p.Targets) == 0 || len(p.Targets) > MaxApps {
			return errors.New("keine oder zu viele Anwendungen")
		}
		for _, t := range p.Targets {
			if !ValidAppTarget(t) {
				return fmt.Errorf("ungültige Anwendung %q", t)
			}
		}
		return nil
	case model.JobHold:
		if p.Action != "hold" && p.Action != "unhold" {
			return fmt.Errorf("unbekannte Aktion %q", p.Action)
		}
		if len(p.Packages) == 0 || len(p.Packages) > 50 {
			return errors.New("keine oder zu viele Pakete")
		}
		for _, n := range p.Packages {
			if !ValidName(n) || strings.ContainsAny(n, "*?") {
				return fmt.Errorf("ungültiger Paketname %q", n)
			}
		}
		return nil
	case model.JobReleaseCheck, model.JobRelease:
		if WinReleaseOK(p.From, p.To) {
			if len(p.Disable) > 0 {
				return errors.New("Quellen gibt es bei Windows nicht")
			}
			return nil
		}
		if ReleaseNext[p.From] == "" || ReleaseNext[p.From] != p.To {
			return fmt.Errorf("kein unterstütztes Upgrade %q → %q", p.From, p.To)
		}
		if len(p.Disable) > 50 || (kind == model.JobReleaseCheck && len(p.Disable) > 0) {
			return errors.New("ungültige Liste der zu deaktivierenden Quellen")
		}
		for _, f := range p.Disable {
			if !sourceFilePattern.MatchString(f) || f == "sources.list" {
				return fmt.Errorf("ungültige Quelle %q", f)
			}
		}
		return nil
	case model.JobPVE:
		switch p.Action {
		case model.PVENooutSet, model.PVENooutUnset:
			return nil
		case model.PVEMigrate:
			if len(p.Moves) == 0 || len(p.Moves) > MaxUnits*5 {
				return errors.New("keine oder zu viele Migrationen")
			}
			for _, m := range p.Moves {
				if !ValidMove(m) {
					return fmt.Errorf("ungültige Migration %q", m)
				}
			}
			return nil
		}
		return fmt.Errorf("unbekannte Proxmox-Aktion %q", p.Action)
	case model.JobRestart:
		if len(p.Units) == 0 || len(p.Units) > MaxUnits {
			return errors.New("keine oder zu viele Dienste angegeben")
		}
		for _, u := range p.Units {
			if !ValidUnit(u) {
				return fmt.Errorf("ungültiger Dienstname %q", u)
			}
		}
		return nil
	case model.JobUpgrade:
	default:
		return fmt.Errorf("unbekannter Auftrag %q", kind)
	}
	switch p.Mode {
	case model.ModeSecurity, model.ModeAll, model.ModeFull:
	case model.ModePackages:
		if len(p.Packages) == 0 {
			return errors.New("keine Pakete angegeben")
		}
	default:
		return fmt.Errorf("unbekannter Modus %q", p.Mode)
	}
	if p.Winget != "" && p.Winget != "always" && p.Winget != "never" {
		return fmt.Errorf("unbekannte winget-Einstellung %q", p.Winget)
	}
	if len(p.Packages) > MaxNames || len(p.Exclude) > MaxNames || len(p.Remove) > MaxNames || len(p.Block) > MaxNames || len(p.Pin) > MaxNames {
		return errors.New("zu viele Pakete")
	}
	for _, b := range p.Pin {
		if !ValidPin(b) {
			return fmt.Errorf("ungültige Version %q", b)
		}
	}
	for _, b := range p.Block {
		pat, ver, ok := strings.Cut(b, "@")
		if !ok || !ValidName(pat) || !ValidBlockVersion(ver) {
			return fmt.Errorf("ungültige Sperre %q", b)
		}
	}
	for _, n := range append(append(append([]string{}, p.Packages...), p.Exclude...), p.Remove...) {
		if !ValidName(n) {
			return fmt.Errorf("ungültiger Paketname %q", n)
		}
	}
	return nil
}

// plainParams rejects quotes (also the typographic ones PowerShell treats as quotes) and control
// characters in every string of the parameters.
func plainParams(p model.JobParams) error {
	all := []string{p.Mode, p.Action, p.From, p.To, p.Winget}
	for _, l := range [][]string{p.Packages, p.Exclude, p.Remove, p.Units, p.Moves, p.Disable, p.Block, p.Pin, p.Targets} {
		all = append(all, l...)
	}
	for _, v := range all {
		if strings.ContainsFunc(v, func(r rune) bool {
			return r == '\'' || (r >= '\u2018' && r <= '\u201b') || r < 0x20 || r == 0x7f || unicode.IsControl(r)
		}) {
			return fmt.Errorf("ungültiges Zeichen in %q", v)
		}
	}
	return nil
}

// Build returns the complete script for a job.
func Build(kind string, p model.JobParams) (string, error) { return BuildFor("linux", kind, p) }

// BuildFor returns the script for a job on an operating system ("windows": PowerShell; else
// POSIX shell). The agent calls it with its own runtime.GOOS.
func BuildFor(goos, kind string, p model.JobParams) (string, error) {
	if err := Validate(kind, p); err != nil {
		return "", err
	}
	if goos == "windows" {
		return buildWindows(kind, p)
	}
	if (kind == model.JobReleaseCheck || kind == model.JobRelease) && WinReleaseOK(p.From, p.To) {
		return "", errors.New("Windows-Upgrade auf einem Linux-Client")
	}
	var b strings.Builder
	b.WriteString("#!/bin/sh\n# PK95 Patch – " + kind + "\n")
	if p.Since > 0 {
		fmt.Fprintf(&b, "PK95_SINCE='%d'\n", p.Since)
	}
	if kind == model.JobReboot && p.Guard {
		b.WriteString("PK95_GUARD='1'\n")
	}
	if kind == model.JobUpgrade {
		// validated above: the values contain no quotes, so single quotes are safe
		fmt.Fprintf(&b, "PK95_MODE='%s'\nPK95_PACKAGES='%s'\nPK95_EXCLUDE='%s'\nPK95_ALLOW='%s'\nPK95_BLOCK='%s'\nPK95_PIN='%s'\n", p.Mode,
			strings.Join(p.Packages, " "), strings.Join(p.Exclude, " "), strings.Join(p.Remove, " "), strings.Join(p.Block, " "), strings.Join(p.Pin, " "))
		if p.Restart {
			b.WriteString("PK95_RESTART='1'\n")
		}
		if p.Fallback {
			b.WriteString("PK95_FALLBACK='1'\n")
		}
	}
	if kind == model.JobRestart {
		fmt.Fprintf(&b, "PK95_UNITS='%s'\n", strings.Join(p.Units, " "))
	}
	if kind == model.JobReleaseCheck || kind == model.JobRelease {
		action := "check"
		if kind == model.JobRelease {
			action = "upgrade"
		}
		fmt.Fprintf(&b, "PK95_ACTION='%s'\nPK95_FROM='%s'\nPK95_TO='%s'\nPK95_DISABLE='%s'\n", action, p.From, p.To, strings.Join(p.Disable, " "))
	}
	if kind == model.JobHold {
		fmt.Fprintf(&b, "PK95_ACTION='%s'\nPK95_PACKAGES='%s'\n", p.Action, strings.Join(p.Packages, " "))
	}
	if kind == model.JobDocker {
		fmt.Fprintf(&b, "PK95_TARGETS='%s'\n", strings.Join(p.Targets, " "))
	}
	if kind == model.JobPVE {
		moves := ""
		if p.Action == model.PVEMigrate { // only migrations check and use the moves
			moves = strings.Join(p.Moves, " ")
		}
		fmt.Fprintf(&b, "PK95_ACTION='%s'\nPK95_MOVES='%s'\n", p.Action, moves)
	}
	if kind == model.JobApp {
		fmt.Fprintf(&b, "PK95_ACTION='%s'\nPK95_TARGETS='%s'\n", p.Action, strings.Join(p.Targets, " "))
		if p.Backup {
			b.WriteString("PK95_BACKUP='1'\n")
		}
	}
	// The body is one compound command reading from /dev/null: the shell parses all of it
	// before running anything, so a child reading stdin (a prompt, a maintainer script)
	// cannot swallow the rest of the script that arrives on stdin.
	b.WriteString("{\n")
	b.WriteString(libSh)
	b.WriteString("\n")
	switch kind {
	case model.JobScan:
		b.WriteString(scanSh)
	case model.JobUpgrade:
		b.WriteString(upgradeSh)
	case model.JobReboot:
		b.WriteString(rebootSh)
	case model.JobRestart:
		b.WriteString(restartSh)
	case model.JobPVE:
		b.WriteString(pveSh)
	case model.JobReleaseCheck, model.JobRelease:
		b.WriteString(releaseSh)
	case model.JobDocker:
		b.WriteString(dockerSh)
	case model.JobApp:
		b.WriteString(appsSh)
	case model.JobHold:
		b.WriteString(holdSh)
		b.WriteString("\n")
		b.WriteString(scanSh)
	}
	b.WriteString("\n} </dev/null\n")
	return b.String(), nil
}

// ---- output ----

// OSInfo is /etc/os-release.
type OSInfo struct {
	ID        string `json:"id"`                // debian, ubuntu, rocky, almalinux, rhel, fedora …
	IDLike    string `json:"id_like"`           // e.g. "rhel centos fedora"
	VersionID string `json:"version_id"`        // 12, 22.04, 9.4
	Codename  string `json:"codename"`          // bookworm, jammy
	Name      string `json:"name"`              // PRETTY_NAME
	Variant   string `json:"variant,omitempty"` // VARIANT_ID (Windows: workstation, server)
}

// Package is one installed package.
type Package struct {
	Name          string `json:"name"`
	Version       string `json:"version"`
	Source        string `json:"source,omitempty"`         // source package (deb) or SRPM name
	SourceVersion string `json:"source_version,omitempty"` // deb only, when it differs
	Arch          string `json:"arch,omitempty"`
}

// Upgrade is one package with a newer version available.
type Upgrade struct {
	Name     string `json:"name"`
	Current  string `json:"current,omitempty"` // empty = new package (dependency)
	New      string `json:"new"`
	Security bool   `json:"security"`
	Origin   string `json:"origin,omitempty"`   // repository / suite
	Advisory string `json:"advisory,omitempty"` // RHSA-… / RLSA-… (dnf)
	Severity string `json:"severity,omitempty"` // Critical, Important, Moderate, Low (dnf, Windows)
	Title    string `json:"title,omitempty"`    // Windows: the update's title
}

// PkgLog is the section @@pkglog: changes of packages whoever made them.
type PkgLog struct {
	Now     int64 // the host's clock when it was written
	Runs    []PkgRun
	Changes []PkgLogEntry
}

// PkgRun is one apt transaction (End 0 = not finished).
type PkgRun struct {
	Start, End    int64
	User, Command string
}

// PkgLogEntry is one changed package (Action install, upgrade, remove, set).
type PkgLogEntry struct {
	TS                           int64
	Action, Name, Arch, Old, New string
	Client, Title                string // Windows: the program that installed it, the update's title
}

// Limits of @@pkglog (the host script sends less).
const (
	maxLogChanges = 10000
	maxLogRuns    = 5000
)

// parsePkgLog reads @@pkglog (tab-separated, "-" = empty); values are clipped, odd lines ignored.
func parsePkgLog(lines []string) *PkgLog {
	l := &PkgLog{}
	for _, line := range lines {
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		get := func(i, limit int) string {
			if i >= len(f) || f[i] == "-" {
				return ""
			}
			if r := []rune(f[i]); len(r) > limit {
				return string(r[:limit])
			}
			return f[i]
		}
		if len(f) < 2 {
			continue
		}
		ts, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil || ts <= 0 {
			continue
		}
		switch f[0] {
		case "now":
			l.Now = ts
		case "run":
			if len(l.Runs) < maxLogRuns {
				end, _ := strconv.ParseInt(get(2, 20), 10, 64)
				l.Runs = append(l.Runs, PkgRun{Start: ts, End: end, User: get(3, 64), Command: get(4, 300)})
			}
		case "chg":
			e := PkgLogEntry{TS: ts, Action: get(2, 10), Name: get(3, 200), Arch: get(4, 20), Old: get(5, 120), New: get(6, 120), Client: get(7, 100), Title: get(8, 300)}
			if e.Name != "" && len(l.Changes) < maxLogChanges && slices.Contains([]string{"install", "upgrade", "remove", "set"}, e.Action) {
				l.Changes = append(l.Changes, e)
			}
		}
	}
	return l
}

// Inventory is the parsed result of a scan (or the report part of an upgrade).
type Inventory struct {
	OS        OSInfo    `json:"os"`
	Hostname  string    `json:"hostname"`
	Kernel    string    `json:"kernel"`
	Arch      string    `json:"arch"`
	Uptime    int64     `json:"uptime"` // seconds
	PkgMgr    string    `json:"pkgmgr"` // apt, dnf, yum
	Refresh   int       `json:"refresh"`
	Installed []Package `json:"installed"`
	Held      []string  `json:"held"`
	// KeptBack: updates apt holds back because they need a removal or dist-upgrade.
	KeptBack []string `json:"kept_back,omitempty"`
	// Removals: packages the (Proxmox) dist-upgrade would remove.
	Removals []string `json:"removals,omitempty"`
	// RepoIssues: known repository problems: "enterprise-unauthorized" (Proxmox enterprise
	// repository without subscription), "fetch-failed:<host or repository>" (not loaded: updates
	// from it are missing or old).
	RepoIssues []string `json:"repo_issues,omitempty"`
	// Orphans: installed packages no source offers any more (apt; not stored, see vuln.Found.NoSource).
	Orphans []string `json:"-"`
	// NoSecurity: no source for the security updates of the distribution is set up.
	NoSecurity bool `json:"no_security,omitempty"`
	// FullPlan: what "apt full-upgrade" would install and remove on top (only with KeptBack).
	FullPlan *FullPlan `json:"full_plan,omitempty"`
	PVE      *PVEInfo  `json:"pve,omitempty"`
	// Container: lxc, docker, podman … when the host is a container ("" = no container); it
	// has no kernel of its own. VM: kvm, vmware, microsoft … ("" = bare metal or unknown).
	Container  string    `json:"container,omitempty"`
	VM         string    `json:"vm,omitempty"`
	Upgradable []Upgrade `json:"upgradable"`
	// UpgradableKnown: false when the package manager could not work the updates out (Error says
	// why): the empty list then does not mean "no updates".
	UpgradableKnown bool `json:"-"`
	// Reboot: "no", "yes" (distribution marker) or "kernel" (newer kernel installed).
	Reboot     string   `json:"reboot"`
	RebootPkgs []string `json:"reboot_pkgs,omitempty"`
	Auto       []string `json:"auto,omitempty"` // other automatic update mechanisms that are enabled
	// Upgrade only: the packages it tried to install and the exit code of the package manager.
	Plan []string `json:"plan,omitempty"`
	// Skipped (upgrade): updates set aside because they need a removal (full-upgrade).
	Skipped []string `json:"skipped,omitempty"`
	Status  int      `json:"status"` // -1 = no status section
	Error   string   `json:"error,omitempty"`
	// Complete: the output reached "@@end" (and has the package sections).
	Complete bool `json:"complete"`
	// Scheduled: a reboot script confirmed the restart.
	Scheduled bool `json:"scheduled,omitempty"`
	// Restart: services that still run replaced libraries or programs (need a restart).
	Restart []Service `json:"restart,omitempty"`
	// RestartKnown: the output had the restart section (old agents and scripts lack it).
	RestartKnown bool `json:"-"`
	// Restarted (restart, upgrade with Restart): what happened to each service.
	Restarted []Restarted `json:"restarted,omitempty"`
	// Moved (pve migrate): the result of each migration; Ceph (pve noout-*): "ok" or "failed".
	Moved []Moved `json:"moved,omitempty"`
	Ceph  string  `json:"ceph,omitempty"`
	// PkgLog: the package changes from the host's own logs (nil = not reported); not kept in the state.
	PkgLog *PkgLog `json:"-"`
	// Release (release-check, release): the Debian major upgrade.
	Release *ReleaseInfo `json:"release,omitempty"`
	// Docker: the containers (nil = no Docker or not reported); DockerUpdated (docker job):
	// the result per Compose service.
	Docker        []Container     `json:"docker,omitempty"`
	DockerKnown   bool            `json:"-"`
	DockerUpdated []DockerUpdated `json:"docker_updated,omitempty"`
	// Hooks: the admin's scripts in /etc/pk95patch/hooks/<phase>.d (nil = not reported).
	Hooks      []Hook `json:"hooks,omitempty"`
	HooksKnown bool   `json:"-"`
	// Apps: web applications (WordPress, Nextcloud, Nextcloud AIO; nil = not reported);
	// AppUpdated (app job): the result per application.
	Apps       []App        `json:"apps,omitempty"`
	AppsKnown  bool         `json:"-"`
	AppUpdated []AppUpdated `json:"app_updated,omitempty"`
}

// App kinds.
const (
	AppWordPress = "wordpress"
	AppNextcloud = "nextcloud"
	AppAIO       = "aio" // Nextcloud All-in-One (Docker, managed by its mastercontainer)
)

// App is a web application on the host.
type App struct {
	Kind    string `json:"kind"`              // wordpress, nextcloud, aio
	Path    string `json:"path,omitempty"`    // installation directory (not for aio)
	Version string `json:"version,omitempty"` // WordPress / Nextcloud version
	Owner   string `json:"owner,omitempty"`   // owner of the files: updates run as this user
	// New: the newer version the application itself reports ("" = none or not known).
	New string `json:"new,omitempty"`
	// Plugins, Themes: updates of WordPress plugins and themes, Nextcloud apps (-1 = not known).
	Plugins int `json:"plugins"`
	Themes  int `json:"themes"`
	// Note: why it cannot be updated or checked: root (files owned by root), unsafe
	// (others can change the code, see pk_app_safe), nophp, nowpcli,
	// maintenance (Nextcloud in maintenance mode); aio: "backup" (a backup is configured).
	Note string `json:"note,omitempty"`
	Name string `json:"name,omitempty"` // address of the site (home / overwrite.cli.url / domain)
}

// Target is the job target of the application.
func (a App) Target() string {
	if a.Kind == AppAIO {
		return AppAIO
	}
	return a.Kind + ":" + a.Path
}

// AppUpdated is the result of updating one application.
type AppUpdated struct {
	Target string `json:"target"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
}

// Hook is a script of the host; State: "ready", "unsafe" (wrong owner or permissions) or the
// exit code of this job's run ("0" = ok).
type Hook struct {
	Phase string `json:"phase"`
	Name  string `json:"name"`
	State string `json:"state"`
}

// HookRan reports whether the hook ran in this job.
func (h Hook) HookRan() bool { return h.State != "ready" && h.State != "unsafe" }

// Container is a Docker container of the host.
type Container struct {
	Name    string   `json:"name"`
	Image   string   `json:"image"`    // as configured, e.g. "nginx:1.27" or "ghcr.io/x/y:latest"
	ImageID string   `json:"image_id"` // sha256:…
	State   string   `json:"state"`    // running, exited …
	Project string   `json:"project,omitempty"`
	Service string   `json:"service,omitempty"`
	Digests []string `json:"digests,omitempty"` // repo digests of the local image ("repo@sha256:…")
	// Facts: what the image says about itself: "created" and the keys registry.MakeFacts looks at.
	Facts map[string]string `json:"facts,omitempty"`
}

// DockerUpdated is the result of updating one Compose service.
type DockerUpdated struct {
	Target string `json:"target"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// ReleaseInfo is the result of a release check (or the facts of a release upgrade).
type ReleaseInfo struct {
	From    string         `json:"from"`
	To      string         `json:"to"`
	Free    map[string]int `json:"free,omitempty"` // mount point → free MB
	Held    int            `json:"held"`
	Audit   string         `json:"audit,omitempty"` // ok, fail
	Backup  string         `json:"backup,omitempty"`
	Sources []SourceCheck  `json:"sources"`
	// Ubuntu: Tool "do-release-upgrade", Offer yes / no / missing (whether Ubuntu offers it).
	// Windows: Tool "windows-update", Offer whether Windows Update lists the feature update.
	Tool  string `json:"tool,omitempty"`
	Offer string `json:"offer,omitempty"`
	// Windows: RAM in MB, TPM spec version ("2.0", "none"), Secure Boot (on, off, unsupported),
	// Compat: Windows' own verdict (Green, Yellow, Red) with Reason.
	RAM        int    `json:"ram,omitempty"`
	TPM        string `json:"tpm,omitempty"`
	SecureBoot string `json:"secureboot,omitempty"`
	Compat     string `json:"compat,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// SourceCheck: does a package source exist for the new release?
type SourceCheck struct {
	File     string `json:"file"`
	Official bool   `json:"official"` // Debian's own mirrors and security archive only
	OK       bool   `json:"ok"`
	Detail   string `json:"detail,omitempty"`
}

// Moved is the result of one guest migration.
type Moved struct {
	Type   string `json:"type"` // qemu, lxc
	ID     int    `json:"id"`
	To     string `json:"to"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// Guest is a VM or container of a Proxmox VE node.
type Guest struct {
	Type   string `json:"type"` // qemu, lxc
	ID     int    `json:"id"`
	Status string `json:"status"` // running, stopped, paused …
	Name   string `json:"name"`
	HA     bool   `json:"ha,omitempty"` // managed by the HA manager
}

// PVENode is a node of the cluster as this node sees it.
type PVENode struct {
	Name   string `json:"name"`
	Online bool   `json:"online"`
}

// Service is a systemd service that needs a restart.
type Service struct {
	Unit string `json:"unit"`
	// Protected: PK95 Patch never restarts it (session, network, containers, cluster, itself).
	Protected bool `json:"protected,omitempty"`
}

// Restarted is the result of one service restart: "ok", "failed" or "protected" (refused).
type Restarted struct {
	Unit   string `json:"unit"`
	Result string `json:"result"`
}

// PVEInfo describes a Proxmox VE or Proxmox Backup Server host.
type PVEInfo struct {
	Product string `json:"product"`           // pve, pbs
	Version string `json:"version,omitempty"` // pve-manager / proxmox-backup-server version
	Cluster string `json:"cluster,omitempty"` // corosync cluster name ("" = standalone)
	Quorate string `json:"quorate,omitempty"` // "yes", "no" ("" = unknown or standalone)
	VMs     int    `json:"vms"`               // running VMs on this node
	CTs     int    `json:"cts"`               // running containers on this node
	Ceph    bool   `json:"ceph,omitempty"`    // node is part of a Ceph cluster
	// PBS: Proxmox Backup Server is installed (product pbs, or on a PVE node as well).
	PBS bool `json:"pbs,omitempty"`
	// Tasks: running Proxmox tasks (backups, verify, sync, migrations …; consoles not counted).
	Tasks int `json:"tasks"`
	// Unknown: Proxmox did not answer completely – VMs, CTs and Tasks may be too low.
	Unknown bool `json:"unknown,omitempty"`
	// Proxmox VE only: the node name, QDevice, HA resources and replication jobs of the cluster,
	// Ceph health (ok, noout, warn, err, unknown), the cluster nodes and the guests of this node.
	Node        string    `json:"node,omitempty"`
	QDevice     bool      `json:"qdevice,omitempty"`
	HA          int       `json:"ha,omitempty"`
	Replication int       `json:"replication,omitempty"`
	CephHealth  string    `json:"ceph_health,omitempty"`
	Nodes       []PVENode `json:"nodes,omitempty"`
	GuestList   []Guest   `json:"guests,omitempty"`
}

// FullPlan is the preview of an apt full-upgrade.
type FullPlan struct {
	Install []string `json:"install"`
	Remove  []string `json:"remove"`
}

// Guests is the number of running guests.
func (p *PVEInfo) Guests() int { return p.VMs + p.CTs }

// RebootRequired reports whether the host needs a restart.
func (inv Inventory) RebootRequired() bool { return inv.Reboot == "yes" || inv.Reboot == "kernel" }

// Sections splits script output into its sections (name → lines without trailing empties).
func Sections(out string) map[string][]string {
	secs := map[string][]string{}
	cur := ""
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "@@") && !strings.ContainsAny(line, " \t") {
			cur = strings.TrimPrefix(line, "@@")
			if len(cur) > 32 {
				cur = "" // no section of ours: its lines are dropped
				continue
			}
			if _, ok := secs[cur]; !ok {
				secs[cur] = []string{}
			}
			continue
		}
		if cur == "" || len(secs[cur]) >= sectionCap(cur) {
			continue
		}
		if len(line) > maxLine {
			line = strings.ToValidUTF8(line[:maxLine], "")
		}
		secs[cur] = append(secs[cur], line)
	}
	for k, v := range secs {
		for len(v) > 0 && strings.TrimSpace(v[len(v)-1]) == "" {
			v = v[:len(v)-1]
		}
		secs[k] = v
	}
	return secs
}

// The output comes from the client, which is not trusted: no line and no list may grow without
// bound (the server keeps them in the host state and builds its views from them).
const maxLine = 2048

// sectionCap: the most lines of a section that are read.
func sectionCap(name string) int {
	switch name {
	case "installed", "pkglog":
		return 60000
	case "upgradable", "advisories", "fullplan", "plan", "skipped", "held", "keptback", "removals", "release", "orphans":
		return 20000
	case "guests", "sources":
		return 5000
	case "docker", "dockerupd":
		return 2000
	}
	return 500 // apps, hooks, restart, pvenodes, … and anything else
}

func nonEmpty(lines []string) []string {
	out := []string{}
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func first(lines []string) string {
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// Parse reads the output of a scan, upgrade or reboot script.
func Parse(out string) Inventory {
	s := Sections(out)
	inv := Inventory{Refresh: -1, Status: -1, Reboot: "no", Installed: []Package{}, Upgradable: []Upgrade{}, Held: []string{}}
	inv.OS = parseOSRelease(s["os"])
	inv.Hostname = first(s["host"])
	if k := nonEmpty(s["kernel"]); len(k) > 0 {
		inv.Kernel = k[0]
		if len(k) > 1 {
			inv.Arch = k[1]
		}
	}
	if v := strings.Fields(first(s["uptime"])); len(v) > 0 {
		if f, err := strconv.ParseFloat(v[0], 64); err == nil {
			inv.Uptime = int64(f)
		}
	}
	inv.PkgMgr = first(s["pkgmgr"])
	if v, err := strconv.Atoi(first(s["refresh"])); err == nil {
		inv.Refresh = v
	}
	for _, l := range s["installed"] {
		if p, ok := parseInstalled(l, inv.PkgMgr); ok {
			inv.Installed = append(inv.Installed, p)
		}
	}
	inv.Held = nonEmpty(s["held"])
	if lines, ok := s["pkglog"]; ok {
		inv.PkgLog = parsePkgLog(lines)
	}
	inv.KeptBack = nonEmpty(s["keptback"])
	inv.Removals = nonEmpty(s["removals"])
	inv.RepoIssues = nonEmpty(s["repoissues"])
	inv.Orphans = nonEmpty(s["orphans"])
	inv.NoSecurity = slices.Contains(nonEmpty(s["nosecsrc"]), "missing")
	if lines := nonEmpty(s["fullplan"]); len(lines) > 0 {
		fp := &FullPlan{Install: []string{}, Remove: []string{}}
		for _, l := range lines {
			switch k, name, _ := strings.Cut(l, "\t"); k {
			case "inst":
				fp.Install = append(fp.Install, name)
			case "remv":
				fp.Remove = append(fp.Remove, name)
			}
		}
		inv.FullPlan = fp
	}
	inv.PVE = parsePVE(s["pve"])
	if inv.PVE != nil {
		for _, l := range nonEmpty(s["pvenodes"]) {
			name, on, _ := strings.Cut(l, "\t")
			if name != "" {
				inv.PVE.Nodes = append(inv.PVE.Nodes, PVENode{Name: name, Online: on == "1"})
			}
		}
		for _, l := range nonEmpty(s["guests"]) {
			f := strings.Split(l, "\t")
			if len(f) < 5 || (f[0] != "qemu" && f[0] != "lxc") {
				continue
			}
			id, err := strconv.Atoi(f[1])
			if err != nil {
				continue
			}
			inv.PVE.GuestList = append(inv.PVE.GuestList, Guest{Type: f[0], ID: id, Status: f[2], Name: strings.TrimPrefix(f[3], "-"), HA: f[4] == "1"})
		}
	}
	for _, l := range nonEmpty(s["moved"]) {
		f := strings.Split(l, "\t")
		if len(f) < 4 {
			continue
		}
		id, _ := strconv.Atoi(f[1])
		m := Moved{Type: f[0], ID: id, To: f[2], OK: f[3] == "ok"}
		if len(f) > 4 && f[4] != "-" {
			m.Detail = f[4]
		}
		inv.Moved = append(inv.Moved, m)
	}
	inv.Ceph = first(s["ceph"])
	if lines, ok := s["hooks"]; ok {
		inv.HooksKnown = true
		inv.Hooks = []Hook{}
		for _, l := range nonEmpty(lines) {
			if f := strings.Split(l, "\t"); len(f) == 3 && f[0] != "" && f[1] != "" {
				inv.Hooks = append(inv.Hooks, Hook{Phase: f[0], Name: f[1], State: f[2]})
			}
		}
	}
	if lines, ok := s["docker"]; ok {
		inv.DockerKnown = true
		inv.Docker = []Container{}
		for _, l := range nonEmpty(lines) {
			f := strings.Split(l, "|")
			if len(f) < 7 || f[0] == "" {
				continue
			}
			ct := Container{Name: f[0], Image: f[1], ImageID: f[2], State: f[3]}
			if f[4] != "-" {
				ct.Project = f[4]
			}
			if f[5] != "-" {
				ct.Service = f[5]
			}
			if f[6] != "-" {
				ct.Digests = strings.Fields(f[6])
			}
			if len(f) > 7 { // older agents do not report it
				for _, x := range strings.Fields(f[7]) {
					if k, v, ok := strings.Cut(x, "="); ok && len(x) <= 160 && len(ct.Facts) < 20 {
						if ct.Facts == nil {
							ct.Facts = map[string]string{}
						}
						ct.Facts[k] = v
					}
				}
			}
			inv.Docker = append(inv.Docker, ct)
		}
	}
	for _, l := range nonEmpty(s["dockerupd"]) {
		f := strings.Split(l, "\t")
		if len(f) >= 2 && ValidComposeTarget(f[0]) {
			du := DockerUpdated{Target: f[0], OK: f[1] == "ok"}
			if len(f) > 2 {
				du.Detail = f[2]
			}
			inv.DockerUpdated = append(inv.DockerUpdated, du)
		}
	}
	if lines, ok := s["apps"]; ok {
		inv.AppsKnown = true
		inv.Apps = []App{}
		for _, l := range nonEmpty(lines) {
			if a, ok := parseApp(l); ok {
				inv.Apps = append(inv.Apps, a)
			}
		}
	}
	for _, l := range nonEmpty(s["appupd"]) {
		f := strings.Split(l, "\t")
		if len(f) < 2 || !ValidAppTarget(f[0]) {
			continue
		}
		u := AppUpdated{Target: f[0], OK: f[1] == "ok"}
		for i, dst := range []*string{&u.Detail, &u.From, &u.To} {
			if len(f) > i+2 && f[i+2] != "-" {
				*dst = f[i+2]
			}
		}
		inv.AppUpdated = append(inv.AppUpdated, u)
	}
	if lines, ok := s["release"]; ok {
		r := &ReleaseInfo{Free: map[string]int{}, Sources: []SourceCheck{}}
		for _, l := range nonEmpty(lines) {
			k, v, _ := strings.Cut(strings.TrimSpace(l), "=")
			switch {
			case k == "from":
				r.From = v
			case k == "to":
				r.To = v
			case k == "held":
				r.Held, _ = strconv.Atoi(v)
			case k == "audit":
				r.Audit = v
			case k == "backup":
				r.Backup = v
			case k == "tool":
				r.Tool = v
			case k == "offer":
				r.Offer = v
			case k == "ram":
				r.RAM, _ = strconv.Atoi(v)
			case k == "tpm":
				r.TPM = v
			case k == "secureboot":
				r.SecureBoot = v
			case k == "compat" && v != "-":
				r.Compat = v
			case k == "reason" && v != "-":
				r.Reason = v
			case strings.HasPrefix(k, "free:"):
				r.Free[strings.TrimPrefix(k, "free:")], _ = strconv.Atoi(v)
			}
		}
		for _, l := range nonEmpty(s["sources"]) {
			f := strings.Split(l, "\t")
			if len(f) < 3 || !sourceFilePattern.MatchString(f[0]) {
				continue
			}
			sc := SourceCheck{File: f[0], Official: f[1] == "1", OK: f[2] == "1"}
			if len(f) > 3 && f[3] != "-" {
				sc.Detail = f[3]
			}
			r.Sources = append(r.Sources, sc)
		}
		inv.Release = r
	}
	for _, l := range s["virt"] {
		k, v, _ := strings.Cut(strings.TrimSpace(l), "=")
		if v == "none" || v == "" {
			continue
		}
		switch k {
		case "container":
			inv.Container = clipVirt(v)
		case "vm":
			inv.VM = clipVirt(v)
		}
	}
	adv := parseAdvisories(s["advisories"])
	_, inv.UpgradableKnown = s["upgradable"]
	for _, l := range s["upgradable"] {
		f := strings.Split(l, "\t")
		if len(f) < 4 || f[0] == "" || f[2] == "" {
			continue
		}
		u := Upgrade{Name: f[0], Current: strings.TrimPrefix(f[1], "-"), New: f[2], Security: f[3] == "1"}
		if len(f) > 4 {
			u.Origin = f[4]
		}
		if len(f) > 7 { // Windows: KB, severity, title
			u.Advisory, u.Severity, u.Title = strings.TrimPrefix(f[5], "-"), strings.TrimPrefix(f[6], "-"), strings.TrimPrefix(f[7], "-")
		}
		if a, ok := adv[u.Name]; ok {
			u.Advisory, u.Severity = a.id, a.severity
			u.Security = true
		}
		inv.Upgradable = append(inv.Upgradable, u)
	}
	if r := nonEmpty(s["reboot"]); len(r) > 0 {
		switch r[0] {
		case "yes", "kernel", "no":
			inv.Reboot = r[0]
			inv.RebootPkgs = r[1:]
		case "scheduled":
			inv.Scheduled = true
		}
	}
	inv.Auto = nonEmpty(s["auto"])
	if lines, ok := s["restart"]; ok {
		inv.RestartKnown = true
		for _, l := range nonEmpty(lines) {
			unit, prot, _ := strings.Cut(l, "\t")
			if ValidUnit(unit) {
				inv.Restart = append(inv.Restart, Service{Unit: unit, Protected: prot == "1"})
			}
		}
	}
	for _, l := range nonEmpty(s["restarted"]) {
		unit, res, _ := strings.Cut(l, "\t")
		if ValidUnit(unit) {
			inv.Restarted = append(inv.Restarted, Restarted{Unit: unit, Result: res})
		}
	}
	if _, ok := s["plan"]; ok {
		inv.Plan = nonEmpty(s["plan"])
	}
	inv.Skipped = nonEmpty(s["skipped"])
	if v, err := strconv.Atoi(first(s["status"])); err == nil {
		inv.Status = v
	}
	inv.Error = strings.Join(nonEmpty(s["error"]), " ")
	_, hasEnd := s["end"]
	_, hasInst := s["installed"]
	inv.Complete = hasEnd && hasInst
	return inv
}

func clipVirt(v string) string {
	if len(v) > 32 {
		return v[:32]
	}
	return v
}

func parsePVE(lines []string) *PVEInfo {
	kv := map[string]string{}
	for _, l := range lines {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			kv[k] = strings.TrimSpace(v)
		}
	}
	if kv["product"] == "" {
		return nil
	}
	p := &PVEInfo{Product: kv["product"], Version: kv["version"], Cluster: kv["cluster"], Quorate: kv["quorate"], Ceph: kv["ceph"] == "yes",
		PBS: kv["pbs"] == "yes" || kv["product"] == "pbs"}
	p.Tasks, _ = strconv.Atoi(kv["tasks"])
	p.Unknown = kv["unknown"] == "yes"
	p.Node, p.QDevice, p.CephHealth = kv["node"], kv["qdevice"] == "yes", kv["ceph_health"]
	p.HA, _ = strconv.Atoi(kv["ha"])
	p.Replication, _ = strconv.Atoi(kv["replication"])
	p.VMs, _ = strconv.Atoi(kv["vms"])
	p.CTs, _ = strconv.Atoi(kv["cts"])
	return p
}

func parseOSRelease(lines []string) OSInfo {
	kv := map[string]string{}
	for _, l := range lines {
		k, v, ok := strings.Cut(strings.TrimSpace(l), "=")
		if !ok {
			continue
		}
		kv[k] = strings.Trim(v, `"'`)
	}
	o := OSInfo{ID: strings.ToLower(kv["ID"]), IDLike: strings.ToLower(kv["ID_LIKE"]), VersionID: kv["VERSION_ID"],
		Codename: kv["VERSION_CODENAME"], Name: kv["PRETTY_NAME"], Variant: kv["VARIANT_ID"]}
	if o.Name == "" {
		o.Name = strings.TrimSpace(kv["NAME"] + " " + kv["VERSION"])
	}
	return o
}

func parseInstalled(l, pm string) (Package, bool) {
	f := strings.Split(l, "\t")
	if len(f) < 2 || f[0] == "" || f[1] == "" {
		return Package{}, false
	}
	p := Package{Name: f[0], Version: f[1]}
	if len(f) > 2 {
		p.Source = f[2]
	}
	if len(f) > 3 {
		p.SourceVersion = f[3]
	}
	if len(f) > 4 {
		p.Arch = f[4]
	}
	if pm == "dnf" || pm == "yum" || strings.HasSuffix(p.Source, ".src.rpm") {
		p.Source = srpmName(p.Source)
	}
	if p.Source == p.Name {
		p.Source = ""
	}
	if p.SourceVersion == p.Version {
		p.SourceVersion = ""
	}
	return p, true
}

// srpmName turns "openssl-3.0.7-27.el9.src.rpm" into "openssl".
func srpmName(s string) string {
	s = strings.TrimSuffix(s, ".src.rpm")
	s = strings.TrimSuffix(s, ".nosrc.rpm")
	for range 2 {
		i := strings.LastIndex(s, "-")
		if i <= 0 {
			return s
		}
		s = s[:i]
	}
	return s
}

type advisory struct{ id, severity string }

var archSuffix = regexp.MustCompile(`\.(x86_64|noarch|aarch64|i686|ppc64le|s390x|armv7hl)$`)

// parseAdvisories reads "dnf updateinfo list --security" (dnf4 and dnf5 layouts) into
// package name → advisory.
func parseAdvisories(lines []string) map[string]advisory {
	out := map[string]advisory{}
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		a := advisory{id: f[0]}
		nevra := ""
		for _, t := range f[1:] {
			switch {
			case archSuffix.MatchString(t):
				nevra = t
			case a.severity == "":
				for _, s := range []string{"Critical", "Important", "Moderate", "Low"} {
					if strings.HasPrefix(t, s) {
						a.severity = s
					}
				}
			}
		}
		if nevra == "" {
			continue
		}
		name := srpmName(archSuffix.ReplaceAllString(nevra, ""))
		if old, ok := out[name]; ok && sevRank(old.severity) >= sevRank(a.severity) {
			continue
		}
		out[name] = a
	}
	return out
}

func sevRank(s string) int {
	switch s {
	case "Critical":
		return 4
	case "Important":
		return 3
	case "Moderate":
		return 2
	case "Low":
		return 1
	}
	return 0
}

var (
	//go:embed win/lib.ps1
	winLib string
	//go:embed win/scan.ps1
	winScan string
	//go:embed win/upgrade.ps1
	winUpgrade string
	//go:embed win/reboot.ps1
	winReboot string
	//go:embed win/release.ps1
	winRelease string
)

// buildWindows assembles the PowerShell script of a job (validated parameters as variables in
// single quotes; the body runs in try/catch so that an exception still ends with @@error).
func buildWindows(kind string, p model.JobParams) (string, error) {
	var body string
	switch kind {
	case model.JobScan:
		body = winScan
	case model.JobUpgrade:
		if p.Mode == model.ModeFull {
			return "", errors.New("Full-Upgrade gibt es nur für apt")
		}
		body = winUpgrade
	case model.JobReboot:
		body = winReboot
	case model.JobReleaseCheck, model.JobRelease:
		if !WinReleaseOK(p.From, p.To) {
			return "", fmt.Errorf("kein Windows-Upgrade %q → %q", p.From, p.To)
		}
		body = winRelease
	default:
		return "", fmt.Errorf("Auftrag %q gibt es für Windows nicht", kind)
	}
	if p.Countdown < 0 || p.Countdown > 3600 {
		return "", errors.New("ungültiger Countdown")
	}
	var b strings.Builder
	b.WriteString("# PK95 Patch – " + kind + " (Windows)\n")
	fmt.Fprintf(&b, "$PK95_SINCE = '%d'\n", p.Since)
	drivers := "0"
	if p.Drivers {
		drivers = "1"
	}
	if kind != model.JobUpgrade { // only upgrades use these; never pass on what another kind did not check
		p.Mode, p.Packages, p.Exclude, p.Block, p.Winget = "", nil, nil, nil, ""
	}
	fmt.Fprintf(&b, "$PK95_MODE = '%s'\n$PK95_PACKAGES = '%s'\n$PK95_EXCLUDE = '%s'\n$PK95_BLOCK = '%s'\n$PK95_COUNTDOWN = '%d'\n$PK95_DRIVERS = '%s'\n$PK95_WINGET = '%s'\n",
		p.Mode, strings.Join(p.Packages, " "), strings.Join(p.Exclude, " "), strings.Join(p.Block, " "), p.Countdown, drivers, p.Winget)
	if kind == model.JobReleaseCheck || kind == model.JobRelease {
		k := "check"
		if kind == model.JobRelease {
			k = "upgrade"
		}
		fmt.Fprintf(&b, "$PK95_FROM = '%s'\n$PK95_TO = '%s'\n$PK95_KIND = '%s'\n", p.From, p.To, k)
	}
	b.WriteString(winLib)
	b.WriteString("\ntry {\n")
	b.WriteString(body)
	b.WriteString("\n} catch {\n\tSec 'error'\n\tOut-Line ($_.Exception.Message -replace \"`r?`n\", ' ')\n\tSec 'end'\n\texit 3\n}\n")
	return b.String(), nil
}

// parseApp reads one line of @@apps: kind, path, version, owner, new, plugins, themes, note, name
// (tab-separated, "-" = empty).
func parseApp(l string) (App, bool) {
	f := strings.Split(l, "\t")
	if len(f) < 9 {
		return App{}, false
	}
	for i := range f {
		if f[i] == "-" {
			f[i] = ""
		}
	}
	a := App{Kind: f[0], Path: f[1], Version: f[2], Owner: f[3], New: f[4], Note: f[7], Name: f[8], Plugins: -1, Themes: -1}
	if n, err := strconv.Atoi(f[5]); err == nil {
		a.Plugins = n
	}
	if n, err := strconv.Atoi(f[6]); err == nil {
		a.Themes = n
	}
	switch a.Kind {
	case AppWordPress, AppNextcloud:
		if !ValidAppTarget(a.Target()) {
			return App{}, false
		}
	case AppAIO:
		a.Path = ""
	default:
		return App{}, false
	}
	return a, true
}
