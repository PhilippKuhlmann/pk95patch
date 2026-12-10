package core

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"pk95patch/internal/model"
	"pk95patch/internal/selfupdate"
	"pk95patch/internal/store"
)

// Updates of PK95 Patch itself (Einstellungen → Aktualisierung): the server looks for signed
// releases and asks the helper (internal/selfupdate) to install one.

const (
	keyUpdate        = "update"
	updateCheckEvery = 12 * time.Hour
	// helperWait: the path unit reacts at once; after this time the helper does not run.
	helperWait = 2 * time.Minute
)

// ErrUpdating: no new jobs while the server is about to restart.
var ErrUpdating = errors.New("PK95 Patch wird gerade aktualisiert – bitte in ein paar Minuten noch einmal")

// UpdateInfo is what the settings page shows.
type UpdateInfo struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	Notes     string `json:"notes"`
	Released  int64  `json:"released"`
	Checked   int64  `json:"checked"`
	Error     string `json:"error,omitempty"`
	AutoCheck bool   `json:"auto_check"`
	// Source: this build knows where updates come from. Helper: it can be installed with a click.
	Source    bool `json:"source"`
	Helper    bool `json:"helper"`
	Container bool `json:"container"`
	// Phase: requested, running, done, failed (the last update).
	Phase        string `json:"phase,omitempty"`
	Step         string `json:"step,omitempty"`
	PhaseVersion string `json:"phase_version,omitempty"`
	PhaseError   string `json:"phase_error,omitempty"`
	Restored     bool   `json:"restored,omitempty"`
	Finished     int64  `json:"finished,omitempty"`
	CanInstall   bool   `json:"can_install"`
	Reason       string `json:"reason,omitempty"`
}

type updateState struct {
	Latest   string `json:"latest"`
	Notes    string `json:"notes"`
	Released int64  `json:"released"`
	Checked  int64  `json:"checked"`
	Error    string `json:"error,omitempty"`
	AutoOff  bool   `json:"auto_off,omitempty"`
	Notified string `json:"notified,omitempty"` // newest version that was announced
	Reported string `json:"reported,omitempty"` // "<version>/<started>" of the last reported result
}

func (c *Core) selfUpdate() updateState {
	var st updateState
	if err := c.St.GetSetting(keyUpdate, &st); err != nil {
		log.Printf("update state: %v", err)
	}
	return st
}

// changeUpdate changes the stored state (checks, the switch and the scheduler write it).
func (c *Core) changeUpdate(f func(*updateState)) error {
	c.updMu.Lock()
	defer c.updMu.Unlock()
	st := c.selfUpdate()
	f(&st)
	return c.St.SetSetting(keyUpdate, st)
}

// sentence turns an error text into a sentence for the page.
func sentence(s string) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	s = strings.ToUpper(string(r[:1])) + string(r[1:])
	if !strings.ContainsAny(s[len(s)-1:], ".!?") {
		s += "."
	}
	return s
}

// updatePhase returns the phase of the last update and, while one is under way, that it is.
func (c *Core) updatePhase() (selfupdate.Status, string, bool) {
	now := time.Now() // the helper stamps with the real clock
	s, ok := selfupdate.LastStatus()
	s.Error = sentence(s.Error)
	if v, at, asked := selfupdate.Requested(c.Opt.DataDir); asked {
		if now.Sub(at) < helperWait {
			return selfupdate.Status{Version: v}, "requested", true
		}
		return selfupdate.Status{Version: v, Finished: at.Unix(), Error: "Der Update-Helfer reagiert nicht (systemctl status pk95patch-update.path)."}, selfupdate.Failed, false
	}
	if !ok {
		return s, "", false
	}
	if s.State == selfupdate.Running && now.Sub(time.Unix(s.Started, 0)) > selfupdate.MaxRun {
		s.State, s.Error = selfupdate.Failed, "Der Update-Helfer wurde unterbrochen (journalctl -u pk95patch-update)."
	}
	return s, s.State, s.State == selfupdate.Running
}

func (c *Core) updating() bool {
	if c.Opt.Demo {
		return false
	}
	_, _, busy := c.updatePhase()
	return busy
}

func inContainer() bool {
	for _, f := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(f); err == nil {
			return true
		}
	}
	return false
}

// Update returns the known state of updates.
func (c *Core) Update() UpdateInfo {
	st := c.selfUpdate()
	info := UpdateInfo{Current: c.Opt.Version, Latest: st.Latest, Available: selfupdate.Newer(st.Latest, c.Opt.Version), Notes: st.Notes,
		Released: st.Released, Checked: st.Checked, Error: st.Error, AutoCheck: !st.AutoOff, Source: selfupdate.Enabled(), Helper: selfupdate.HelperReady(), Container: inContainer()}
	busy := false
	if !c.Opt.Demo {
		var s selfupdate.Status
		s, info.Phase, busy = c.updatePhase()
		info.Step, info.PhaseVersion, info.PhaseError, info.Restored, info.Finished = s.Step, s.Version, s.Error, s.Restored, s.Finished
	}
	running, err := c.St.Jobs(store.JobFilter{States: []string{model.JobRunning}, Limit: 100})
	switch {
	case c.Opt.Demo:
		info.Reason = "In der Demo nicht möglich."
	case !info.Source:
		info.Reason = "In dieser Fassung ist keine Update-Quelle hinterlegt."
	case busy:
		info.Reason = "Das Update läuft bereits."
	case !info.Available:
		info.Reason = "Es ist keine neuere Version bekannt."
	case !info.Helper:
		info.Reason = "Der Update-Helfer ist nicht eingerichtet."
	case err != nil:
		info.Reason = "Die laufenden Aufträge sind nicht lesbar."
	case len(running) == 1:
		info.Reason = "Es läuft noch ein Auftrag (" + running[0].HostName + ")."
	case len(running) > 1:
		info.Reason = fmt.Sprintf("Es laufen noch %d Aufträge.", len(running))
	default:
		info.CanInstall = true
	}
	return info
}

// SetUpdateAutoCheck turns the regular look for new versions on or off.
func (c *Core) SetUpdateAutoCheck(on bool) error {
	return c.changeUpdate(func(st *updateState) { st.AutoOff = !on })
}

// CheckUpdate looks for the newest release.
func (c *Core) CheckUpdate(ctx context.Context) (UpdateInfo, error) {
	if c.Opt.Demo {
		return c.Update(), errors.New("In der Demo nicht möglich.")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	m, err := selfupdate.Client{Version: c.Opt.Version}.Release(ctx, "")
	announce := false
	serr := c.changeUpdate(func(st *updateState) {
		st.Checked, st.Error = c.now().Unix(), ""
		if err != nil {
			st.Error = sentence(err.Error())
			return
		}
		st.Latest, st.Notes, st.Released = m.Version, clipStr(strings.TrimSpace(m.Notes), 4000), m.Released
		if announce = selfupdate.Newer(m.Version, c.Opt.Version) && st.Notified != m.Version; announce {
			st.Notified = m.Version
		}
	})
	if announce {
		c.Alert("server_update", "info", "PK95 Patch", "PK95 Patch "+m.Version+" ist verfügbar",
			"Installiert ist "+c.Opt.Version+". Die neue Version lässt sich unter Einstellungen → Aktualisierung installieren.")
	}
	return c.Update(), errors.Join(err, serr)
}

// InstallUpdate asks the helper to install the newest known release.
func (c *Core) InstallUpdate(by string) error {
	c.updMu.Lock()
	defer c.updMu.Unlock()
	info := c.Update()
	if !info.CanInstall {
		return errors.New(info.Reason)
	}
	if err := os.MkdirAll(filepath.Join(c.Opt.DataDir, "update"), 0o700); err != nil {
		return err
	}
	// The database as it was: a new version may change it.
	if err := c.St.CopyTo(filepath.Join(c.Opt.DataDir, "update", "before-update.db")); err != nil {
		return fmt.Errorf("Datenbank sichern: %w", err)
	}
	if err := selfupdate.Request(c.Opt.DataDir, info.Latest, time.Now()); err != nil {
		return fmt.Errorf("Update anfordern: %w", err)
	}
	c.Event("info", "PK95 Patch", "Update auf "+info.Latest+" gestartet", "Ausgelöst von "+by+". Der Server startet dabei neu.")
	return nil
}

// updateLoop has its own clock: a slow answer from outside must not hold up the scheduler.
func (c *Core) updateLoop(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		c.UpdateTick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// UpdateTick looks for new versions and reports the result of an update once.
func (c *Core) UpdateTick(ctx context.Context) {
	if c.Opt.Demo {
		return
	}
	st := c.selfUpdate()
	// "online" off: the installation asks nobody outside by itself
	if selfupdate.Enabled() && !st.AutoOff && c.Settings().Online && c.now().Unix()-st.Checked >= int64(updateCheckEvery.Seconds()) {
		if _, err := c.CheckUpdate(ctx); err != nil {
			log.Printf("update check: %v", err)
		}
	}
	s, phase, _ := c.updatePhase()
	key := s.Version + "/" + strconv.FormatInt(max(s.Started, s.Finished), 10)
	if phase != selfupdate.Done && phase != selfupdate.Failed || st.Reported == key {
		return
	}
	if err := c.changeUpdate(func(st *updateState) { st.Reported = key }); err != nil {
		log.Printf("update state: %v", err)
		return
	}
	if phase == selfupdate.Done {
		c.Event("info", "PK95 Patch", "PK95 Patch auf "+s.Version+" aktualisiert", "Vorher lief "+s.From+". Die Agents aktualisieren sich bei ihrer nächsten Meldung selbst.")
		return
	}
	body := s.Error
	if s.Restored {
		body += " Die Version " + s.From + " wurde zurückgeholt und läuft wieder."
	}
	c.Alert("server_update", "warning", "PK95 Patch", "Update auf "+s.Version+" fehlgeschlagen", body)
}
