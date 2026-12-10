package core

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
	"pk95patch/internal/vuln"
)

// A Debian major upgrade (e.g. 12 → 13) is started by hand: first a read-only check, then the
// upgrade, which the server accepts only after a fresh check without blockers and with every
// third-party source that lacks the new release disabled.

// releaseCheckValid: how long a check counts.
const releaseCheckValid = 24 * time.Hour

// ReleaseCheck is the stored result of a release check.
type ReleaseCheck struct {
	Job  int64                  `json:"job"`
	At   int64                  `json:"at"`
	Info hostscript.ReleaseInfo `json:"info"`
}

// ReleaseOffer is the upgrade a host could get (HostDetail.Release).
type ReleaseOffer struct {
	From     string        `json:"from"`
	To       string        `json:"to"`
	FromName string        `json:"from_name"`
	ToName   string        `json:"to_name"`
	Check    *ReleaseCheck `json:"check,omitempty"` // fresh check of this release, if any
	Blockers []string      `json:"blockers"`
	Warnings []string      `json:"warnings"`
	// Disable: third-party sources without the new release – the upgrade must disable them.
	Disable []string `json:"disable"`
}

// releaseOffer returns the major upgrade of a host (nil: none – not Debian, newest release,
// Proxmox).
func (c *Core) releaseOffer(st HostState) *ReleaseOffer {
	inv := st.Inv
	from := inv.OS.Codename
	to := hostscript.ReleaseNext[from]
	if inv.OS.ID == "windows" {
		from, to = c.winRelease(inv)
	} else if (inv.OS.ID != "debian" && inv.OS.ID != "ubuntu") || inv.PkgMgr != "apt" || inv.PVE != nil {
		return nil
	}
	if to == "" {
		return nil
	}
	o := &ReleaseOffer{From: from, To: to, FromName: hostscript.ReleaseLabel(from), ToName: hostscript.ReleaseLabel(to), Blockers: []string{}, Warnings: []string{}, Disable: []string{}}
	if rc := st.ReleaseCheck; rc != nil && rc.Info.From == from && rc.Info.To == to && c.now().Sub(time.Unix(rc.At, 0)) < releaseCheckValid {
		o.Check = rc
		o.Blockers, o.Warnings = releaseFindings(st, rc, &o.Disable)
	}
	return o
}

var winMajorRe = regexp.MustCompile(`Windows (10|11)\b`)
var winCycleRe = regexp.MustCompile(`^11-([0-9]{2}h2)-w$`)

// winRelease: the feature upgrade of a Windows PC ("win11-24h2" → the newest Windows 11 version
// endoflife.date knows, else 25H2); servers get none.
func (c *Core) winRelease(inv hostscript.Inventory) (string, string) {
	m := winMajorRe.FindStringSubmatch(inv.OS.Name)
	if inv.OS.Variant != "workstation" || m == nil || inv.OS.Codename == "" {
		return "", ""
	}
	from := "win" + m[1] + "-" + strings.ToLower(inv.OS.Codename)
	to := "win11-25h2"
	var cycles []vuln.EOLCycle
	if ok, _ := c.St.CacheGet("eol:windows", 0, &cycles); ok {
		today := c.now().Format("2006-01-02")
		for _, cy := range cycles {
			if v := winCycleRe.FindStringSubmatch(cy.Cycle); v != nil && "win11-"+v[1] > to && (cy.EOL == "" || cy.EOL > today) {
				to = "win11-" + v[1]
			}
		}
	}
	if !hostscript.WinReleaseOK(from, to) {
		return "", ""
	}
	return from, to
}

// winFindings: blockers and warnings of a Windows feature upgrade check.
func winFindings(st HostState, r hostscript.ReleaseInfo) (blockers, warnings []string) {
	blockers, warnings = []string{}, []string{}
	to11 := strings.HasPrefix(r.From, "win10")
	for drive, free := range r.Free {
		switch {
		case free < 0:
		case free < 20000:
			blockers = append(blockers, fmt.Sprintf("Zu wenig Platz auf %s: %d GB frei, nötig sind mindestens 20 GB.", drive, free/1024))
		case free < 30000:
			warnings = append(warnings, fmt.Sprintf("Wenig Platz auf %s: %d GB frei – empfohlen sind 30 GB.", drive, free/1024))
		}
	}
	if r.RAM > 0 && r.RAM < 3900 {
		blockers = append(blockers, fmt.Sprintf("Nur %d MB Arbeitsspeicher – Windows 11 braucht mindestens 4 GB.", r.RAM))
	}
	if to11 {
		if !strings.HasPrefix(r.TPM, "2") {
			blockers = append(blockers, "Kein TPM 2.0 gefunden – Voraussetzung für Windows 11 (im BIOS/UEFI oft als fTPM oder PTT abschaltbar).")
		}
		switch r.SecureBoot {
		case "unsupported", "":
			blockers = append(blockers, "Der PC startet nicht per UEFI mit Secure-Boot-Unterstützung – Voraussetzung für Windows 11.")
		case "off":
			warnings = append(warnings, "Secure Boot ist ausgeschaltet – Windows 11 läuft, empfohlen ist es eingeschaltet.")
		}
	}
	switch r.Compat {
	case "Red":
		blockers = append(blockers, "Windows selbst meldet den PC als nicht kompatibel"+reasonText(r.Reason)+".")
	case "Yellow":
		warnings = append(warnings, "Windows meldet Einschränkungen für das Upgrade"+reasonText(r.Reason)+".")
	}
	if st.Inv.RebootRequired() {
		blockers = append(blockers, "Ein Neustart steht aus – erst neu starten, dann prüfen.")
	}
	if r.Offer != "yes" {
		warnings = append(warnings, "Windows Update zeigt die Version noch nicht an. Das Upgrade stellt die Zielversion ein (Richtlinie „TargetReleaseVersion“) und sucht dann erneut; bietet Windows sie trotzdem nicht an, wird nichts installiert.")
	}
	if strings.Contains(st.Inv.OS.Name, "Home") {
		warnings = append(warnings, "Windows Home beachtet die Zielversion nicht immer zuverlässig.")
	}
	if len(st.Inv.Upgradable) > 0 {
		warnings = append(warnings, fmt.Sprintf("%s stehen aus – besser vorher installieren.", plural(len(st.Inv.Upgradable), "Update", "Updates")))
	}
	warnings = append(warnings, "Danach bleibt die Zielversion eingestellt: Windows wechselt nicht von selbst auf eine neuere Version. Der Neustart (mit Countdown für angemeldete Benutzer) dauert länger als sonst.")
	return blockers, warnings
}

func reasonText(r string) string {
	if r == "" || strings.EqualFold(r, "none") {
		return ""
	}
	return " (" + r + ")"
}

// releaseFindings: what blocks the upgrade and what to keep in mind; disable (optional) gets the
// third-party sources that must be disabled.
func releaseFindings(st HostState, rc *ReleaseCheck, disable *[]string) (blockers, warnings []string) {
	r := rc.Info
	if r.Tool == "windows-update" {
		return winFindings(st, r)
	}
	blockers, warnings = []string{}, []string{}
	if r.Audit == "fail" {
		blockers = append(blockers, "dpkg meldet halb installierte oder kaputte Pakete („dpkg --audit“) – erst reparieren.")
	}
	for _, mp := range []string{"/", "/var"} {
		free, ok := r.Free[mp]
		switch {
		case !ok:
		case free < 1500:
			blockers = append(blockers, fmt.Sprintf("Zu wenig Platz auf %s: %d MB frei, nötig sind mindestens 1,5 GB (besser 5 GB).", mp, free))
		case free < 4000:
			warnings = append(warnings, fmt.Sprintf("Wenig Platz auf %s: %d MB frei – empfohlen sind 5 GB.", mp, free))
		}
	}
	if free, ok := r.Free["/boot"]; ok && free < 150 {
		warnings = append(warnings, fmt.Sprintf("Auf /boot sind nur %d MB frei – alte Kernel vorher entfernen.", free))
	}
	if r.Held > 0 {
		warnings = append(warnings, fmt.Sprintf("%s mit „apt-mark hold“ gesperrt – gesperrte Pakete können das Upgrade aufhalten.", plural(r.Held, "Paket ist", "Pakete sind")))
	}
	switch {
	case r.Tool == "do-release-upgrade" && r.Offer == "missing":
		blockers = append(blockers, "do-release-upgrade fehlt – Paket ubuntu-release-upgrader-core installieren.")
	case r.Tool == "do-release-upgrade" && r.Offer != "yes":
		blockers = append(blockers, "Ubuntu bietet das Upgrade noch nicht an (LTS-Upgrades erst ab dem ersten Punkt-Release, z. B. 24.04.1; Einstellung Prompt=lts in /etc/update-manager/release-upgrades).")
	case r.Tool == "" && len(r.Sources) == 0:
		blockers = append(blockers, "Keine Paketquelle nennt „"+r.From+"“ – die Quellen bitte von Hand prüfen.")
	}
	if r.Tool == "do-release-upgrade" {
		warnings = append(warnings, "Ubuntu deaktiviert Fremdquellen (PPAs, Docker, …) beim Upgrade selbst; danach von Hand wieder aktivieren.")
	}
	for _, s := range r.Sources {
		switch {
		case s.OK:
		case s.Official:
			blockers = append(blockers, fmt.Sprintf("Die Debian-Quelle %s ist für %s nicht erreichbar (%s).", s.File, r.To, s.Detail))
		case disable != nil:
			*disable = append(*disable, s.File)
		}
	}
	if st.Inv.Container == "lxc" && r.To == "trixie" {
		warnings = append(warnings, "LXC-Container: Der Proxmox-Host muss Debian 13 als Container-System kennen (Proxmox VE 8.4 oder 9).")
	}
	if len(st.Inv.Upgradable) > 0 {
		warnings = append(warnings, fmt.Sprintf("%s für %s stehen aus – sie werden zuerst installiert.", plural(len(st.Inv.Upgradable), "Update", "Updates"), hostscript.ReleaseLabel(r.From)))
	}
	return blockers, warnings
}

// ReleaseParams checks a requested upgrade against the last check and returns the job
// parameters (the server, not the browser, decides what may happen).
func (c *Core) ReleaseParams(hostID string, disable []string, reboot bool) (model.JobParams, error) {
	o := c.releaseOffer(c.State(hostID))
	switch {
	case o == nil:
		return model.JobParams{}, errors.New("Für diesen Client gibt es kein Distributions-Upgrade.")
	case o.Check == nil:
		return model.JobParams{}, errors.New("Erst prüfen (die Prüfung gilt 24 Stunden).")
	case len(o.Blockers) > 0:
		return model.JobParams{}, errors.New(o.Blockers[0])
	}
	for _, f := range o.Disable {
		if !slices.Contains(disable, f) {
			return model.JobParams{}, fmt.Errorf("Die Quelle %s gibt es für %s nicht – sie muss für das Upgrade deaktiviert werden.", f, o.ToName)
		}
	}
	return model.JobParams{From: o.From, To: o.To, Disable: disable, Reboot: reboot}, nil
}

// ReleaseCheckParams are the parameters of a check of the host's next release.
func (c *Core) ReleaseCheckParams(hostID string) (model.JobParams, error) {
	o := c.releaseOffer(c.State(hostID))
	if o == nil {
		return model.JobParams{}, errors.New("Für diesen Client gibt es kein Distributions-Upgrade.")
	}
	return model.JobParams{From: o.From, To: o.To}, nil
}
