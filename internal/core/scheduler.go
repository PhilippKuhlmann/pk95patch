package core

import (
	"context"
	"errors"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
	"pk95patch/internal/store"
)

// Run drives the scheduler and the risk worker until ctx is done.
func (c *Core) Run(ctx context.Context) {
	go c.riskWorker(ctx)
	go c.alertLoop(ctx)
	go c.updateLoop(ctx)
	// assess every host once after the start (cached lookups are cheap)
	for _, h := range c.Hosts() {
		c.queueRisk(h.ID)
	}
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	c.tick()
	lastPrune := time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			c.tick()
			if time.Since(lastPrune) > 6*time.Hour {
				lastPrune = time.Now()
				c.prune()
			}
		}
	}
}

// Tick runs one round of the scheduler (exported for tests and the demo).
func (c *Core) Tick() { c.tick() }

func (c *Core) tick() {
	if c.updating() { // the server is about to restart: start nothing
		return
	}
	defer c.AdvancePlans()
	now := c.now()
	set := c.Settings()
	c.failStale(now)
	groups := map[string]model.Group{}
	for _, g := range c.Groups() {
		groups[g.ID] = g
	}
	for _, h := range c.Hosts() {
		if h.Disabled {
			continue
		}
		st := c.State(h.ID)
		c.checkOffline(h, st, now)
		pending, err := c.St.Jobs(store.JobFilter{HostID: h.ID, States: []string{model.JobQueued, model.JobRunning}, Limit: 5})
		if err != nil {
			log.Printf("tick %s: %v", h.Name, err)
			continue
		}
		if len(pending) > 0 {
			if h.Transport != model.TransportAgent {
				c.dispatch(h) // a lost runner start must not leave SSH jobs waiting
			}
			continue
		}
		if c.planHost(h.ID) {
			continue // a Proxmox patch plan handles the node
		}
		g, ok := groups[h.GroupID]
		if !ok {
			g = groups[DefaultGroupID]
		}
		// the public demo keeps its state: nothing is installed while somebody looks at it
		if !c.Opt.Public && !restarting(st, now) && (c.policy(h, g, st, now) || c.ownWindows(h, g, st, now)) {
			continue
		}
		interval := time.Duration(set.ScanInterval) * time.Hour
		due := st.Scanned == 0 || now.Sub(time.Unix(st.Scanned, 0)) >= interval
		if st.ScanAt > 0 && now.Unix() >= st.ScanAt {
			due = true
		}
		// after a failure try again in 15 minutes, not on every tick
		if due && st.LastTry > 0 && now.Sub(time.Unix(st.LastTry, 0)) < 15*time.Minute && st.ScanAt == 0 {
			due = false
		}
		if c.agentSilent(h, now) {
			due = false // offline agent: do not pile up jobs
		}
		if due {
			c.updateState(h.ID, func(s *HostState) { s.LastTry, s.ScanAt = now.Unix(), 0 })
			if _, err := c.Enqueue(h.ID, model.JobScan, model.JobParams{}, "Zeitplan"); err != nil {
				log.Printf("schedule scan %s: %v", h.Name, err)
			}
		}
	}
}

// rebootWait: a host that does not report back after a restart holds its policy up that long.
const rebootWait = 30 * time.Minute

// restarting: a restart was triggered and the host has not reported since. Its policy waits:
// anything started now would hit a machine that is going down or not up yet.
func restarting(st HostState, now time.Time) bool {
	return st.RebootJob > st.InvJob && now.Sub(time.Unix(st.RebootAt, 0)) < rebootWait
}

// policyTrigger: the job was queued by a policy (policy, laneOwn, pendingReboot).
func policyTrigger(trigger string) bool { return strings.HasPrefix(trigger, "Richtlinie „") }

var (
	// ErrWindowOver, ErrFrozen: a policy job may not start (any more).
	ErrWindowOver = errors.New("Das Wartungsfenster ist vorbei – weiter geht es im nächsten.")
	ErrFrozen     = errors.New("Es gilt eine Sperrzeit – weiter geht es im nächsten Wartungsfenster danach.")
)

// policyDeadline checks that a policy job of the group may still start and moves its deadline
// to the start of a freeze that begins before the window ends.
func (c *Core) policyDeadline(g model.Group, deadline int64) (int64, error) {
	now := c.now()
	if deadline > 0 && deadline <= now.Unix() {
		return 0, ErrWindowOver
	}
	if c.frozenAt(g, now) != nil {
		return 0, ErrFrozen
	}
	for d := 1; ; d++ {
		day := time.Date(now.Year(), now.Month(), now.Day()+d, 0, 0, 0, 0, now.Location())
		if day.Unix() >= deadline {
			return deadline, nil
		}
		if c.frozenAt(g, day) != nil {
			return day.Unix(), nil
		}
	}
}

// failStale ends agent jobs that ran into their timeout or were never picked up.
func (c *Core) failStale(now time.Time) {
	c.mu.Lock()
	if c.started.IsZero() {
		c.started = now
	}
	c.mu.Unlock()
	ended, err := c.St.FailStale(func(j model.Job) (string, string) {
		switch {
		case j.State == model.JobRunning && j.Started > 0 && now.Unix()-j.Started > int64(hostscript.Timeout(j.Kind))+300:
			if c.overdueAlive(j, now) {
				return "", ""
			}
			return model.JobFailed, "Zeitlimit überschritten – keine Antwort vom Client"
		case j.State == model.JobQueued && j.Deadline > 0 && now.Unix() >= j.Deadline && c.missedWindow(j, now):
			return model.JobCanceled, "Nicht ausgeführt: Der Client war im Wartungsfenster nicht erreichbar, er ist im nächsten wieder dran"
		case j.State == model.JobQueued && j.Deadline > 0 && now.Unix() >= j.Deadline:
			return model.JobFailed, "Nicht ausgeführt: Frist verstrichen (Wartungsfenster vorbei, Sperrzeit begonnen oder Client nicht erreichbar)"
		case j.State == model.JobQueued && now.Sub(time.Unix(j.Created, 0)) > queuedLimit:
			return model.JobFailed, "Nicht ausgeführt: Client war 24 Stunden nicht erreichbar"
		}
		return "", ""
	})
	if err != nil {
		log.Printf("stale jobs: %v", err)
	}
	for _, j := range ended {
		if j.State == model.JobCanceled {
			c.Event("info", j.HostName, "Wartungsfenster verpasst", j.Summary+" ("+j.Trigger+")")
			continue
		}
		if j.Started > 0 && c.retryLost(j, now) {
			c.updateState(j.HostID, func(s *HostState) { s.ScanAt = now.Unix() })
			c.Event("warning", j.HostName, kindLabel(j.Kind)+" ohne Ergebnis", j.Summary+". "+retryText)
			continue
		}
		c.Alert("job_expired", "warning", j.HostName, kindLabel(j.Kind)+" nicht ausgeführt", j.Summary+" ("+kindLabel(j.Kind)+" vom "+time.Unix(j.Created, 0).Format("02.01.2006 15:04")+")")
	}
}

// agentSilent: the agent has not polled for 10 minutes. It gets no new jobs then; whether that is
// worth a message decides Settings.OfflineAfter.
func (c *Core) agentSilent(h model.Host, now time.Time) bool {
	return h.Transport == model.TransportAgent && now.Unix()-c.lastSeen(h) > silentAfter
}

const silentAfter = 600 // seconds

// missedWindow: a policy job its client never fetched because it was off. Nothing is lost, the
// next window does the same again.
func (c *Core) missedWindow(j model.Job, now time.Time) bool {
	h, err := c.Host(j.HostID)
	return err == nil && policyTrigger(j.Trigger) && c.agentSilent(h, now)
}

const retryText = "Das Wartungsfenster läuft noch: Nach einer Prüfung wird die Installation einmal wiederholt, sobald der Client erreichbar ist."

// retryLost: a policy installation ended without a result because the client went away. While its
// window is open the policy repeats it, once (policy); false = not (again).
func (c *Core) retryLost(j model.Job, now time.Time) bool {
	st := c.State(j.HostID)
	if j.Kind != model.JobUpgrade || !policyTrigger(j.Trigger) || j.Deadline <= now.Unix() || st.PolicyWindow == 0 || st.LostWindow == st.PolicyWindow {
		return false
	}
	c.updateState(j.HostID, func(s *HostState) { s.LostJob, s.LostWindow = j.ID, s.PolicyWindow })
	return true
}

func kindLabel(k string) string {
	switch k {
	case model.JobScan:
		return "Prüfung"
	case model.JobUpgrade:
		return "Update-Installation"
	case model.JobReboot:
		return "Neustart"
	case model.JobRestart:
		return "Neustart von Diensten"
	case model.JobReleaseCheck:
		return "Prüfung vor dem System-Upgrade"
	case model.JobRelease:
		return "System-Upgrade"
	case model.JobPVE:
		return "Proxmox-Auftrag"
	case model.JobHold:
		return "Paketsperre"
	case model.JobDocker:
		return "Container-Update"
	case model.JobApp:
		return "Update von Web-Anwendungen"
	}
	return k
}

// policy handles the maintenance window of the host's group. It returns true when it queued
// a job (or the host is busy with the window).
func (c *Core) policy(h model.Host, g model.Group, st HostState, now time.Time) bool {
	if g.Mode == model.ModeOff || c.frozenAt(g, now) != nil {
		return false // freeze period: no installs, no restarts (scans go on)
	}
	start, in := WindowAt(g, now)
	if !in {
		return false
	}
	// jobs of this window must not start after it
	end := start.Add(time.Duration(g.Duration) * time.Minute).Unix()
	trigger := "Richtlinie „" + g.Name + "“"
	if c.agentSilent(h, now) {
		return false
	}
	if st.LostJob > 0 {
		if st.PolicyWindow == start.Unix() {
			if st.InvJob < st.LostJob {
				return false // first see what the lost installation did (ScanAt)
			}
			st.PolicyWindow = 0
		}
		c.updateState(h.ID, func(s *HostState) { s.LostJob, s.PolicyWindow = 0, st.PolicyWindow })
	}
	if st.PolicyWindow == start.Unix() {
		if c.afterPackages(h, g, st, start, end, trigger) {
			return true
		}
		return c.pendingReboot(h, g, st, now, start, end)
	}
	// fresh package lists first: scan when the last one is older than 2 hours
	if st.Scanned == 0 || now.Sub(time.Unix(st.Scanned, 0)) > 2*time.Hour {
		if st.LastTry > 0 && now.Sub(time.Unix(st.LastTry, 0)) < 15*time.Minute {
			return false
		}
		c.updateState(h.ID, func(s *HostState) { s.LastTry = now.Unix() })
		_, err := c.EnqueueUntil(h.ID, model.JobScan, model.JobParams{}, trigger, end)
		return err == nil
	}
	handled := func() { c.updateState(h.ID, func(s *HostState) { s.PolicyWindow = start.Unix() }) }
	p, n, _ := c.policyRun(h, g, st, now)
	if n == 0 {
		handled()
		if c.afterPackages(h, g, st, start, end, trigger) {
			return true
		}
		// nothing to install; reboot when a previous run left that open
		return c.pendingReboot(h, g, st, now, start, end)
	}
	if _, err := c.EnqueueUntil(h.ID, model.JobUpgrade, p, trigger, end); err != nil {
		log.Printf("policy upgrade %s: %v", h.Name, err)
		return false // the window is not used up: the next tick tries again
	}
	handled()
	return true
}

// NextRun is the start of the next window that still has to run for a host: the current
// window when it is not handled yet, else the following one.
func NextRun(g model.Group, st HostState, now time.Time) time.Time {
	t := NextWindow(g, now)
	if !t.IsZero() && t.Unix() == st.PolicyWindow {
		t = NextWindow(g, t.Add(time.Duration(g.Duration)*time.Minute))
	}
	return t
}

// PolicyParams are the upgrade parameters for a policy run and the number of updates it
// covers according to the last scan; blocks (the host's update blocks) are left out.
func PolicyParams(g model.Group, st HostState, now time.Time, blocks ...model.Block) (model.JobParams, int) {
	p, names := policyParams(g, st, now, blocks, nil)
	return p, len(names)
}

// policyParams: the parameters and the updates of a policy run; allow (rollout ring, may be
// nil) further restricts the updates – then exactly those are installed.
func policyParams(g model.Group, st HostState, now time.Time, blocks []model.Block, allow func(hostscript.Upgrade) bool) (model.JobParams, []string) {
	p := model.JobParams{Mode: g.Mode, Exclude: PkgExcludes(g.Exclude), Reboot: g.Reboot == model.RebootNeeded, Restart: g.RestartServices,
		Block: blockSpecs(blocks)}
	if st.Inv.OS.ID == "windows" {
		p.Drivers, p.Winget = g.Drivers && g.Mode == model.ModeAll, g.Winget
	}
	var names, pins []string
	for _, u := range st.Inv.Upgradable {
		if !windowsWanted(g, u) {
			continue
		}
		if g.Mode == model.ModeSecurity && !u.Security && !(u.Origin == "winget" && g.Winget == "always") {
			continue
		}
		if MatchAny(u.Name, g.Exclude) || slices.Contains(st.Inv.Held, u.Name) || blockedBy(blocks, u.Name, u.New) != nil {
			continue
		}
		if g.Delay > 0 {
			first := st.FirstSeen[u.Name+"="+u.New]
			if first == 0 || now.Sub(time.Unix(first, 0)) < time.Duration(g.Delay)*24*time.Hour {
				continue
			}
		}
		if allow != nil && !allow(u) {
			continue
		}
		names = append(names, u.Name)
		if pin := u.Name + "@" + u.New; hostscript.ValidPin(pin) && len(names) <= hostscript.MaxNames {
			pins = append(pins, pin) // a version the script cannot name stays unpinned
		}
	}
	// held-back packages too (full-upgrade), when the policy allows it and the preview fits
	if fp := st.Inv.FullPlan; allow == nil && g.Mode == model.ModeAll && g.Delay == 0 && g.FullUpgrade != "" && fp != nil && len(fp.Install) > 0 &&
		len(st.Inv.KeptBack) > 0 && st.Inv.PkgMgr == "apt" && st.Inv.PVE == nil && autoRemoveOK(g, fp.Remove) {
		var kept []string
		for _, k := range st.Inv.KeptBack {
			// the version a kept-back package would get is unknown: a block of the name counts
			if !MatchAny(k, g.Exclude) && !slices.Contains(st.Inv.Held, k) && !slices.ContainsFunc(blocks, func(b model.Block) bool { return matchName(k, b.Pattern) }) {
				kept = append(kept, k)
			}
		}
		if len(kept) > 0 {
			p.Mode, p.Remove, p.Fallback = model.ModeFull, slices.Clone(fp.Remove), true
			return p, append(names, kept...)
		}
	}
	if g.Delay > 0 || allow != nil {
		// only what waited long enough: install exactly these packages
		p.Mode, p.Packages = model.ModePackages, names
		if len(names) > hostscript.MaxNames {
			p.Packages = names[:hostscript.MaxNames]
		}
		// exactly the approved versions: the package lists are refreshed before the run, and a
		// version published since the scan must wait its turn
		if st.Inv.PkgMgr != "winupdate" {
			p.Pin = pins
		}
	}
	return p, names
}

// autoRemoveOK: may a policy run remove these packages (the full-upgrade preview)?
func autoRemoveOK(g model.Group, remove []string) bool {
	if len(remove) == 0 {
		return true
	}
	if g.FullUpgrade != model.FullRemove || len(remove) > model.MaxAutoRemove {
		return false
	}
	for _, r := range remove {
		if MatchAny(r, g.Exclude) {
			return false
		}
	}
	return true
}

// windowsWanted: Windows updates a policy run may install at all – feature upgrades never,
// drivers only when the policy says so, winget not when switched off.
func windowsWanted(g model.Group, u hostscript.Upgrade) bool {
	switch u.Origin {
	case "Feature-Upgrade":
		return false
	case "Treiber":
		return g.Drivers && g.Mode == model.ModeAll
	case "winget":
		return g.Winget != "never"
	}
	return true
}

// matchName: one shell-like pattern.
func matchName(name, pattern string) bool { return MatchAny(name, []string{pattern}) }

// MatchAny reports whether name matches one of the shell-like patterns (only * and ?).
func MatchAny(name string, patterns []string) bool {
	for _, p := range patterns {
		if globMatch(p, name) {
			return true
		}
	}
	return false
}

func globMatch(p, s string) bool {
	// iterative wildcard matching with backtracking on the last *
	pi, si, star, mark := 0, 0, -1, 0
	for si < len(s) {
		switch {
		case pi < len(p) && (p[pi] == '?' || p[pi] == s[si]):
			pi++
			si++
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, si
			pi++
		case star >= 0:
			pi = star + 1
			mark++
			si = mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

func startMinutes(g model.Group) int {
	h, m, _ := strings.Cut(g.Start, ":")
	hh, _ := strconv.Atoi(h)
	mm, _ := strconv.Atoi(m)
	return hh*60 + mm
}

func dayAllowed(g model.Group, wd time.Weekday) bool {
	return len(g.Days) == 0 || slices.Contains(g.Days, int(wd))
}

// WindowAt reports whether now lies in a maintenance window of g and when it started.
// A window may cross midnight; its start day decides.
func WindowAt(g model.Group, now time.Time) (time.Time, bool) {
	if g.Duration <= 0 {
		return time.Time{}, false
	}
	sm := startMinutes(g)
	for d := 0; d >= -1; d-- {
		day := now.AddDate(0, 0, d)
		start := time.Date(day.Year(), day.Month(), day.Day(), sm/60, sm%60, 0, 0, now.Location())
		if !dayAllowed(g, start.Weekday()) {
			continue
		}
		if !now.Before(start) && now.Before(start.Add(time.Duration(g.Duration)*time.Minute)) {
			return start, true
		}
	}
	return time.Time{}, false
}

// NextWindow returns the start of the next window after now (zero when the mode is off).
func NextWindow(g model.Group, now time.Time) time.Time {
	if g.Mode == model.ModeOff {
		return time.Time{}
	}
	if start, in := WindowAt(g, now); in {
		return start
	}
	sm := startMinutes(g)
	for d := 0; d <= 7; d++ {
		day := now.AddDate(0, 0, d)
		start := time.Date(day.Year(), day.Month(), day.Day(), sm/60, sm%60, 0, 0, now.Location())
		if start.After(now) && dayAllowed(g, start.Weekday()) {
			return start
		}
	}
	return time.Time{}
}

func (c *Core) prune() {
	keep := time.Duration(c.Settings().KeepDays) * 24 * time.Hour
	if err := c.St.PruneEvents(keep); err != nil {
		log.Printf("prune events: %v", err)
	}
	if err := c.St.PruneJobs(keep, 50, ringLookback); err != nil {
		log.Printf("prune jobs: %v", err)
	}
	if err := c.St.PrunePkgEvents(pkgLogKeep); err != nil {
		log.Printf("prune package log: %v", err)
	}
	if err := c.St.PruneCache(30 * 24 * time.Hour); err != nil {
		log.Printf("prune cache: %v", err)
	}
	if err := c.St.PruneSessions(); err != nil {
		log.Printf("prune sessions: %v", err)
	}
}
