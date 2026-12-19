package core

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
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
	// The daily time for automatic updates: after the window of the default policy (03:00–05:00).
	autoStart  = "05:00"
	autoWindow = 120 // minutes
	// autoFresh: before an automatic update the newest release is looked up again when older.
	autoFresh = time.Hour
)

// ErrUpdating: no new jobs while the server is about to restart.
var ErrUpdating = errors.New("PK95 Patch wird gerade aktualisiert – bitte in ein paar Minuten noch einmal")

// ErrUpdateTime: the start time of automatic updates is none.
var ErrUpdateTime = errors.New("Bitte eine Uhrzeit wie 05:00 angeben.")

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
	// AutoInstall: newer versions are installed by themselves, daily from AutoStart on. AutoHeld:
	// not the newest one, an attempt has failed before.
	AutoInstall bool   `json:"auto_install"`
	AutoStart   string `json:"auto_start"`
	AutoHeld    bool   `json:"auto_held,omitempty"`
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
	Auto     bool   `json:"auto,omitempty"`       // install by itself
	Start    string `json:"auto_start,omitempty"` // "HH:MM", empty = autoStart
	Tried    string `json:"tried,omitempty"`      // newest version installed by itself, never tried twice
	Notified string `json:"notified,omitempty"`   // newest version that was announced
	Reported string `json:"reported,omitempty"`   // "<version>/<started>" of the last reported result
}

func (st updateState) start() string {
	if st.Start == "" {
		return autoStart
	}
	return st.Start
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
	info.AutoInstall, info.AutoStart = st.Auto, st.start()
	busy := false
	if !c.Opt.Demo {
		var s selfupdate.Status
		s, info.Phase, busy = c.updatePhase()
		info.Step, info.PhaseVersion, info.PhaseError, info.Restored, info.Finished = s.Step, s.Version, s.Error, s.Restored, s.Finished
	}
	info.AutoHeld = st.Auto && info.Available && !busy &&
		(st.Tried == st.Latest || info.Phase == selfupdate.Failed && info.PhaseVersion == st.Latest)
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

// SetUpdateAuto turns automatic updates on or off and sets the time they start at ("HH:MM").
func (c *Core) SetUpdateAuto(on bool, start string) error {
	if !hhmm.MatchString(start) {
		return ErrUpdateTime
	}
	return c.changeUpdate(func(st *updateState) { st.Auto, st.Start = on, start })
}

// CheckUpdate looks for the newest release.
func (c *Core) CheckUpdate(ctx context.Context) (UpdateInfo, error) {
	if c.Opt.Demo {
		return c.Update(), errors.New("In der Demo nicht möglich.")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	m, err := selfupdate.Client{Version: c.Opt.Version}.Release(ctx, "")
	announce, how := false, ""
	serr := c.changeUpdate(func(st *updateState) {
		st.Checked, st.Error = c.now().Unix(), ""
		if err != nil {
			st.Error = sentence(err.Error())
			return
		}
		st.Latest, st.Notes, st.Released = m.Version, clipStr(strings.TrimSpace(m.Notes), 4000), m.Released
		if announce = selfupdate.Newer(m.Version, c.Opt.Version) && st.Notified != m.Version; announce {
			st.Notified = m.Version
			how = "Die neue Version lässt sich unter Einstellungen → Aktualisierung installieren."
			if st.Auto && !st.AutoOff && selfupdate.HelperReady() {
				how = "Sie wird automatisch installiert, ab " + st.start() + " Uhr, sobald kein Auftrag läuft."
			}
		}
	})
	if announce {
		c.Alert("server_update", "info", "PK95 Patch", "PK95 Patch "+m.Version+" ist verfügbar",
			"Installiert ist "+c.Opt.Version+". "+how)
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

// UpdateTick looks for new versions, reports the result of an update once and installs a newer
// version by itself when that is wanted.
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
	c.reportUpdate()
	c.autoUpdate(ctx)
}

// autoUpdate installs the newest release in the daily time for it: not while jobs or a patch plan
// run, not in a freeze period for all policies, and every version only once – one that failed
// waits for a click or for the next release.
func (c *Core) autoUpdate(ctx context.Context) {
	st, now := c.selfUpdate(), c.now()
	if !st.Auto || st.AutoOff || !selfupdate.Enabled() || !selfupdate.HelperReady() || !c.Settings().Online {
		return
	}
	if _, in := WindowAt(model.Group{Start: st.start(), Duration: autoWindow}, now); !in || c.frozenAt(model.Group{}, now) != nil {
		return
	}
	info := c.Update()
	if now.Unix()-info.Checked >= int64(autoFresh.Seconds()) {
		info, _ = c.CheckUpdate(ctx)
	}
	if info.Error != "" || info.AutoHeld || !info.CanInstall ||
		slices.ContainsFunc(c.Plans(), func(p Plan) bool { return p.State == PlanRunning }) {
		return
	}
	err := c.InstallUpdate("der automatischen Aktualisierung")
	if err != nil && !c.Update().CanInstall {
		return // a job has started in between
	}
	if e := c.changeUpdate(func(st *updateState) { st.Tried = info.Latest }); e != nil {
		log.Printf("update state: %v", e)
	}
	if err != nil {
		c.Alert("server_update", "warning", "PK95 Patch", "Update auf "+info.Latest+" fehlgeschlagen", sentence(err.Error()))
	}
}

// reportUpdate writes the result of the last update to the events, once.
func (c *Core) reportUpdate() {
	st := c.selfUpdate()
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
