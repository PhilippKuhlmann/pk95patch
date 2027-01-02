package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strings"
	"time"

	"pk95patch/internal/hostscript"
	"pk95patch/internal/livelog"
	"pk95patch/internal/model"
	"pk95patch/internal/sshx"
	"pk95patch/internal/store"
	"pk95patch/internal/vuln"
)

// Limits of what a job result may store.
const (
	maxOutput     = 256 << 10 // log of a job
	maxMessage    = 2000      // error texts
	maxSummary    = 300       // one-line summary
	maxPackages   = 50000     // installed packages of a host
	maxUpgradable = 20000
	// rebootWindow: a reboot that could not start within this time is dropped (never later
	// in the day by surprise).
	rebootWindow = 15 * time.Minute
	// bootSlack: tolerance (seconds) when an uptime is compared with the time of a restart.
	bootSlack = 120
	// rebootMissed: a client that is still up that long after its restart was ordered did not
	// restart (seconds; the longest countdown is 15 minutes, windowsCountdown).
	rebootMissed = 25 * 60
	// rebootRefused: how the message of reboot.sh starts when its guard saw guests or tasks.
	rebootRefused = "Neustart zurückgestellt"
	// queuedLimit: a job without deadline is dropped when it waited that long.
	queuedLimit = 24 * time.Hour
)

// ErrDisabled: the host is switched off.
var ErrDisabled = errors.New("Der Client ist deaktiviert.")

// Enqueue creates a job with the default deadline (reboots 15 minutes, others 24 hours).
func (c *Core) Enqueue(hostID, kind string, p model.JobParams, trigger string) (model.Job, error) {
	return c.EnqueueUntil(hostID, kind, p, trigger, 0)
}

// EnqueueUntil creates a job that must start before deadline (unix, 0 = default). A queued scan
// or reboot is returned instead of a second one, other kinds (except upgrades and restarts of
// services) only when the newest queued one asks for exactly the same. Policy jobs are refused
// outside their window and in a freeze (scans go on). SSH and demo jobs start right away, agent
// jobs when the agent polls.
func (c *Core) EnqueueUntil(hostID, kind string, p model.JobParams, trigger string, deadline int64) (model.Job, error) {
	h, err := c.Host(hostID)
	if err != nil {
		return model.Job{}, err
	}
	if h.Disabled {
		return model.Job{}, ErrDisabled
	}
	if c.updating() {
		return model.Job{}, ErrUpdating
	}
	if err := hostscript.Validate(kind, p); err != nil {
		return model.Job{}, err
	}
	if kind == model.JobReboot && p.Countdown == 0 {
		if inv := c.State(hostID).Inv; inv.OS.ID == "windows" {
			p.Countdown = windowsCountdown(inv.OS.Variant, policyTrigger(trigger))
		}
	}
	p.Since = c.pkgSince(hostID, kind)
	c.jobMu.Lock()
	defer c.jobMu.Unlock()
	if policyTrigger(trigger) && kind != model.JobScan {
		if deadline, err = c.policyDeadline(c.policyOf(h), deadline); err != nil {
			return model.Job{}, err
		}
	}
	if deadline == 0 && kind == model.JobReboot {
		deadline = c.now().Add(rebootWindow).Unix()
	}
	pending, err := c.St.Jobs(store.JobFilter{HostID: hostID, States: []string{model.JobQueued}, Limit: 20})
	if err != nil {
		return model.Job{}, err
	}
	for _, j := range pending { // newest first
		if j.Kind != kind || kind == model.JobUpgrade || kind == model.JobRestart || !c.claimable(j) {
			continue
		}
		if kind == model.JobScan || kind == model.JobReboot || sameParams(j.Params, p) {
			c.dispatch(h)
			return j, nil
		}
		break // hold, unhold, hold: only the newest one tells how it ends
	}
	j, err := c.St.AddJob(model.Job{HostID: hostID, HostName: h.Name, Kind: kind, Params: p, Trigger: clipStr(trigger, 120),
		Created: c.now().Unix(), Deadline: deadline})
	if err != nil {
		return j, err
	}
	c.dispatch(h)
	return j, nil
}

// sameParams: the same order (Since only says where the package log goes on).
func sameParams(a, b model.JobParams) bool {
	a.Since, b.Since = 0, 0
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// dispatch hands queued jobs to their runner: wakes the agent or starts the server-side runner.
func (c *Core) dispatch(h model.Host) {
	if h.Transport == model.TransportAgent {
		c.wake(h.ID)
	} else {
		go c.runLocal(h.ID)
	}
}

// runLocal runs the queued jobs of an SSH or demo host one after another. Only one runner per
// host; the check "nothing left" and leaving happen under c.mu, so a job queued meanwhile is
// either seen by this runner or starts a new one.
func (c *Core) runLocal(hostID string) {
	c.mu.Lock()
	if c.localBusy[hostID] {
		c.mu.Unlock()
		return
	}
	c.localBusy[hostID] = true
	c.mu.Unlock()
	for {
		j, ok, err := c.St.ClaimJob(hostID, c.now().Unix())
		if err != nil {
			log.Printf("claim %s: %v", hostID, err)
		}
		if err != nil || !ok {
			c.mu.Lock()
			// re-check under the lock: Enqueue's dispatch saw localBusy and returned
			if err == nil {
				if again, _ := c.St.Jobs(store.JobFilter{HostID: hostID, States: []string{model.JobQueued}, Limit: 1}); len(again) > 0 && c.claimable(again[0]) {
					c.mu.Unlock()
					continue
				}
			}
			delete(c.localBusy, hostID)
			c.mu.Unlock()
			return
		}
		h, err := c.Host(hostID)
		if err != nil {
			c.mu.Lock()
			delete(c.localBusy, hostID)
			c.mu.Unlock()
			return
		}
		c.currentBlocks(h, &j)
		c.execLocal(h, j)
	}
}

// claimable: a queued job ClaimJob would hand out (deadline not passed).
func (c *Core) claimable(j model.Job) bool {
	return j.Deadline == 0 || j.Deadline > c.now().Unix()
}

func (c *Core) execLocal(h model.Host, j model.Job) {
	var stdout, stderr string
	exit := 0
	var runErr error
	switch h.Transport {
	case model.TransportDemo:
		if c.Demo == nil {
			runErr = errors.New("Demo nicht verfügbar")
			break
		}
		if lr, ok := c.Demo.(LiveRunner); ok {
			live := &livelog.Buf{}
			stop := c.storeProgress(j.ID, live)
			stdout, stderr, exit, runErr = lr.RunLive(h.ID, j.Kind, j.Params, live)
			stop()
		} else {
			stdout, stderr, exit, runErr = c.Demo.Run(h.ID, j.Kind, j.Params)
		}
	case model.TransportSSH:
		script, err := hostscript.Build(j.Kind, j.Params)
		if err != nil {
			runErr = err
			break
		}
		live := &livelog.Buf{}
		t := sshx.Target{Address: h.Address, Port: h.Port, User: h.User, Sudo: h.Sudo, HostKey: h.HostKey, Live: live}
		stop := c.storeProgress(j.ID, live)
		res, err := sshx.Run(context.Background(), c.Keys, t, script, time.Duration(hostscript.Timeout(j.Kind))*time.Second)
		stop()
		stdout, stderr, exit, runErr = res.Stdout, res.Stderr, res.Exit, err
		if res.HostKey != "" && h.HostKey == "" && err == nil {
			c.pinHostKey(h.ID, res.HostKey)
		}
	default:
		runErr = fmt.Errorf("Transport %q kann nicht vom Server ausgeführt werden", h.Transport)
	}
	errMsg := ""
	if runErr != nil {
		errMsg = runErr.Error()
	}
	_ = c.Complete(j, stdout, stderr, exit, errMsg)
}

// storeProgress writes the log of a running server-side job every few seconds; the returned
// function stops it.
func (c *Core) storeProgress(id int64, live *livelog.Buf) func() {
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(3 * time.Second)
		defer t.Stop()
		var seen int64
		for {
			select {
			case <-stop:
				return
			case <-t.C:
			}
			if out, total := live.Tail(64 << 10); total != seen {
				seen = total
				if err := c.St.SetJobOutput(id, out); err != nil {
					log.Printf("job %d progress: %v", id, err)
				}
			}
		}
	}()
	return func() { close(stop); <-done }
}

// overdueQuiet: an overdue job ends as failed when its agent has not reported it for that long.
// overdueMax ends it in any case: a client must not keep a job (and with it updates of the server)
// open for ever.
const (
	overdueQuiet = 15 * time.Minute
	overdueMax   = 24 * time.Hour
)

// jobOverdue notes that a job goes on after its time limit (failStale leaves it alone) and says so
// once.
func (c *Core) jobOverdue(j model.Job) {
	c.mu.Lock()
	if c.overdue == nil {
		c.overdue = map[int64]time.Time{}
	}
	_, known := c.overdue[j.ID]
	c.overdue[j.ID] = c.now()
	c.mu.Unlock()
	if known || j.Summary != "" { // said before the server restarted
		return
	}
	msg := fmt.Sprintf("Dauert länger als %d Minuten – der Paketmanager arbeitet noch und wird nicht abgebrochen.", hostscript.Timeout(j.Kind)/60)
	if err := c.St.SetJobSummary(j.ID, msg); err != nil {
		log.Printf("job %d: %v", j.ID, err)
	}
	c.Alert("job_expired", "warning", j.HostName, kindLabel(j.Kind)+" dauert länger", msg+" ("+j.Trigger+")")
}

// overdueAlive: does the agent still report the job as running?
func (c *Core) overdueAlive(j model.Job, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	last, ok := c.overdue[j.ID]
	if !ok {
		last = c.started // after a restart of the server give the agents time to report
	}
	if now.Sub(last) < overdueQuiet && now.Sub(time.Unix(j.Started, 0)) < overdueMax {
		return true
	}
	delete(c.overdue, j.ID)
	return false
}

const noSecurityText = "Keine Paketquelle für Sicherheitsupdates eingerichtet – der Client bekommt keine, auch wenn hier keine Updates offen sind."

// sourceError: which package sources the last check could not load ("" = none). The client is
// not up to date then, whatever the list of updates says. The Proxmox enterprise repository
// without a subscription is no error (it has its own hint).
func sourceError(inv hostscript.Inventory) string {
	var failed []string
	for _, i := range inv.RepoIssues {
		if n, ok := strings.CutPrefix(i, "fetch-failed:"); ok {
			failed = append(failed, n)
		}
	}
	switch {
	case len(failed) == 1:
		return "Paketquelle nicht abrufbar: " + failed[0] + " – Updates daraus können fehlen."
	case len(failed) > 1:
		return "Paketquellen nicht abrufbar: " + strings.Join(failed, ", ") + " – Updates daraus können fehlen."
	case inv.NoSecurity:
		return noSecurityText
	case inv.Refresh > 0 && !slices.Contains(inv.RepoIssues, "enterprise-unauthorized"):
		return fmt.Sprintf("Paketquellen nicht vollständig aktualisiert (%s, Exit-Code %d) – Updates können fehlen.", firstNonEmpty(inv.PkgMgr, "Paketmanager"), inv.Refresh)
	}
	return ""
}

// JobProgress stores the log of a running agent job (POST /agent/v1/progress).
func (c *Core) JobProgress(hostID string, p model.AgentProgress) error {
	j, err := c.St.Job(p.ID)
	if err != nil {
		return err
	}
	if j.HostID != hostID {
		return store.ErrNotFound
	}
	if j.State != model.JobRunning {
		return nil
	}
	if p.Overdue && c.now().Unix()-j.Started >= int64(hostscript.Timeout(j.Kind)) {
		c.jobOverdue(j)
	}
	// agents send every 4 s: more often only keeps the database busy
	c.mu.Lock()
	if c.progAt == nil {
		c.progAt = map[int64]time.Time{}
	}
	now := time.Now()
	early := now.Sub(c.progAt[p.ID]) < 2*time.Second
	if !early {
		if len(c.progAt) > 1000 {
			clear(c.progAt)
		}
		c.progAt[p.ID] = now
	}
	c.mu.Unlock()
	if early {
		return nil
	}
	return c.St.SetJobOutput(p.ID, clipOutput(p.Log))
}

func (c *Core) pinHostKey(id, key string) {
	c.hostMu.Lock()
	defer c.hostMu.Unlock()
	h, err := c.Host(id)
	if err != nil || h.HostKey != "" {
		return
	}
	h.HostKey = key
	if err := c.St.Put(kindHost, id, h); err != nil {
		log.Printf("pin host key %s: %v", h.Name, err)
		return
	}
	c.Event("info", h.Name, "SSH-Host-Schlüssel gespeichert", "Fingerabdruck "+sshx.Fingerprint(key)+". Ändert er sich, verweigert PK95 Patch die Verbindung.")
}

// ---- agent side ----

// wake ends the long poll of an agent so it picks up a new job at once.
func (c *Core) wake(hostID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ch, ok := c.waiters[hostID]; ok {
		close(ch)
		delete(c.waiters, hostID)
	}
}

// AgentPoll waits up to wait for a job of the agent host and claims it.
//
// The agent works serially: when it polls, it is not running anything. Jobs still marked
// running were handed to an earlier poll that never reached the agent (restart, a proxy
// keeping a dead connection) or the agent died during them; reclaim decides. Only the newest
// poll of a host waits; an older one is ended.
func (c *Core) AgentPoll(ctx context.Context, hostID string, wait time.Duration) (model.AgentJob, error) {
	c.mu.Lock()
	if old, ok := c.polls[hostID]; ok {
		close(old)
	}
	mine := make(chan struct{})
	c.polls[hostID] = mine
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		if c.polls[hostID] == mine {
			delete(c.polls, hostID)
		}
		c.mu.Unlock()
	}()
	c.reclaim(hostID)
	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	for {
		c.mu.Lock()
		ch, ok := c.waiters[hostID]
		if !ok {
			ch = make(chan struct{})
			c.waiters[hostID] = ch
		}
		c.mu.Unlock()
		h, err := c.Host(hostID)
		if err != nil {
			return model.AgentJob{}, err
		}
		if !h.Disabled && ctx.Err() == nil {
			j, ok, err := c.St.ClaimJob(hostID, c.now().Unix())
			if err != nil {
				return model.AgentJob{}, err
			}
			if ok {
				if ctx.Err() != nil { // the agent is gone: give the job back
					_ = c.St.RequeueJob(j.ID)
					return model.AgentJob{}, nil
				}
				c.currentBlocks(h, &j)
				return model.AgentJob{ID: j.ID, Kind: j.Kind, Params: j.Params, Timeout: hostscript.Timeout(j.Kind)}, nil
			}
		}
		select {
		case <-ch:
		case <-mine:
			return model.AgentJob{}, nil // a newer poll of the same agent took over
		case <-deadline.C:
			return model.AgentJob{}, nil
		case <-ctx.Done():
			return model.AgentJob{}, nil
		}
	}
}

// reclaim handles the jobs still running when the agent polls (see AgentPoll).
func (c *Core) reclaim(hostID string) {
	running, err := c.St.Jobs(store.JobFilter{HostID: hostID, States: []string{model.JobRunning}, Limit: 10})
	if err != nil {
		log.Printf("reclaim %s: %v", hostID, err)
		return
	}
	now := c.now().Unix()
	for _, j := range running {
		age := now - j.Started
		switch {
		case age <= 60 && j.Kind == model.JobReboot:
			// it may have run: a small VM is back within seconds. Never restart twice on a guess –
			// the scan tells whether a restart is still needed (a policy then tries again).
			j.State, j.Exit, j.Ended = model.JobFailed, -1, now
			j.Summary = "Neustart ohne Rückmeldung – die nächste Prüfung zeigt, ob er stattgefunden hat"
			if c.St.FinishJob(j) == nil {
				c.updateState(hostID, func(s *HostState) { s.ScanAt, s.RebootTried = now, 0 })
				c.Alert("reboot_failed", "warning", j.HostName, "Neustart ohne Rückmeldung", "Auslöser: "+j.Trigger)
			}
		case age <= 60:
			// handed out moments ago and never arrived: run it again
			if err := c.St.RequeueJob(j.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
				log.Printf("requeue %d: %v", j.ID, err)
			}
		case j.Kind == model.JobReboot:
			// the agent restarted with the machine before it could answer
			j.State, j.Summary, j.Ended = model.JobOK, "Neustart ausgeführt – Agent hat sich danach zurückgemeldet", now
			if c.St.FinishJob(j) == nil {
				c.updateState(hostID, func(s *HostState) {
					s.ScanAt, s.RebootJob, s.RebootAt, s.RebootCheck = now, j.ID, j.Started, true
				})
				c.Alert("reboot_ok", "info", j.HostName, "Neustart ausgeführt", "Auslöser: "+j.Trigger)
			}
		default:
			j.State, j.Exit, j.Ended = model.JobFailed, -1, now
			j.Summary = "Ergebnis unbekannt: der Agent wurde während des Auftrags neu gestartet"
			if c.St.FinishJob(j) == nil {
				if j.Kind == model.JobUpgrade || j.Kind == model.JobRelease {
					// the package manager may still be at work (it outlives the agent); the scan then
					// shows what it did and releases holds the script could not
					c.updateState(hostID, func(s *HostState) { s.ScanAt = c.now().Add(10 * time.Minute).Unix() })
				}
				if c.retryLost(j, c.now()) {
					c.Event("warning", j.HostName, kindLabel(j.Kind)+" ohne Ergebnis", j.Summary+". "+retryText)
					continue
				}
				c.Alert("upgrade_failed", "warning", j.HostName, kindLabel(j.Kind)+" ohne Ergebnis", j.Summary)
			}
		}
	}
}

// AgentResult takes the result of a job from its agent.
func (c *Core) AgentResult(hostID string, r model.AgentResult) error {
	j, err := c.St.Job(r.ID)
	if err != nil {
		return err
	}
	if j.HostID != hostID {
		return store.ErrNotFound
	}
	if j.State != model.JobRunning && j.State != model.JobQueued {
		return nil // already ended (timeout, repeated delivery); ignore the late answer
	}
	return c.Complete(j, r.Output, r.Log, r.Exit, r.Error)
}

// ---- results ----

func clipOutput(s string) string {
	if len(s) <= maxOutput {
		return s
	}
	return "… (gekürzt)\n" + s[len(s)-maxOutput:]
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Complete stores the result of a job and updates the host state. The job is ended first;
// only the call that actually ended it applies the side effects (inventory, events, reboot),
// so a repeated or late delivery changes nothing.
//
// It returns an error only when the database could not store the end: then the agent should
// deliver again (its result is not lost to a busy database).
func (c *Core) Complete(j model.Job, stdout, stderr string, exit int, errMsg string) error {
	inv := hostscript.Parse(stdout)
	if len(inv.Installed) > maxPackages {
		inv.Installed = inv.Installed[:maxPackages]
	}
	if len(inv.Upgradable) > maxUpgradable {
		inv.Upgradable = inv.Upgradable[:maxUpgradable]
	}
	errMsg = clipStr(strings.TrimSpace(errMsg), maxMessage)
	inv.Error = clipStr(inv.Error, maxMessage)
	h, herr := c.Host(j.HostID)
	if herr != nil {
		h = model.Host{ID: j.HostID, Name: j.HostName}
	}
	j.Exit = exit
	j.Output = clipOutput(strings.TrimRight(stderr, "\n"))
	if errMsg != "" {
		j.Output = strings.TrimSpace(j.Output + "\n" + errMsg)
	}
	var after []func()
	failed := ""
	old := c.State(j.HostID)
	switch j.Kind {
	case model.JobScan, model.JobHold:
		switch {
		case errMsg != "":
			failed = errMsg
		case inv.Error != "":
			failed = inv.Error
		case !inv.Complete:
			failed = fmt.Sprintf("Prüfung abgebrochen (Exit-Code %d)", exit)
		default:
			j.State = model.JobOK
			sec, broken := countSecurity(inv), sourceError(inv)
			j.Summary = updatesSummary(len(inv.Upgradable), sec)
			if broken != "" && len(inv.Upgradable) == 0 {
				j.Summary = broken // "no updates" would be a guess
			} else if broken != "" {
				j.Summary += " · " + broken
			}
			if j.Kind == model.JobHold {
				j.Summary = map[string]string{"hold": "Gesperrt: ", "unhold": "Sperre aufgehoben: "}[j.Params.Action] + strings.Join(j.Params.Packages, ", ") + " · " + j.Summary
			}
			summary := j.Summary
			after = append(after, func() {
				c.saveInventory(j.HostID, j.ID, inv, false)
				if broken != "" && old.Scanned > 0 && sourceError(old.Inv) == "" {
					// often a mirror that is busy: look again soon, like after a failed scan
					c.updateState(j.HostID, func(s *HostState) { s.ScanAt = c.now().Add(15 * time.Minute).Unix() })
					c.Alert("scan_failed", "warning", h.Name, "Paketquellen nicht vollständig geprüft", broken)
				}
				if sec > 0 && countSecurity(old.Inv) < sec && old.Scanned > 0 {
					c.Alert("new_security", "warning", h.Name, "Neue Sicherheitsupdates", summary)
				}
			})
		}
	case model.JobReleaseCheck:
		switch {
		case inv.Error != "":
			failed = inv.Error
		case inv.Release == nil:
			failed = firstNonEmpty(errMsg, fmt.Sprintf("Prüfung ohne Ergebnis (Exit-Code %d)", exit))
		default:
			rc := &ReleaseCheck{Job: j.ID, At: c.now().Unix(), Info: *inv.Release}
			bl, _ := releaseFindings(old, rc, nil)
			j.State, j.Summary = model.JobOK, "Bereit für "+hostscript.ReleaseLabel(rc.Info.To)
			if len(bl) > 0 {
				j.Summary = plural(len(bl), "Hindernis", "Hindernisse") + ": " + bl[0]
			}
			after = append(after, func() { c.updateState(j.HostID, func(s *HostState) { s.ReleaseCheck = rc }) })
		}
	case model.JobUpgrade, model.JobRelease:
		if j.Kind == model.JobRelease {
			after = append(after, func() { c.updateState(j.HostID, func(s *HostState) { s.ReleaseCheck = nil }) })
		}
		if inv.Complete {
			j.Changes = ownChanges(j, inv.PkgLog, diffInstalled(c.packages(j.HostID), inv.Installed), time.Now().Unix())
			after = append(after, func() { c.saveInventory(j.HostID, j.ID, inv, true) })
		}
		switch {
		case errMsg != "" && !inv.Complete:
			failed = errMsg
		case inv.Error != "":
			failed = inv.Error
		case inv.Status != 0 || exit != 0:
			st := inv.Status
			if st <= 0 {
				st = exit
			}
			failed = fmt.Sprintf("Installation fehlgeschlagen (Exit-Code %d)", st)
			if src := fetchFailure(stderr); src != "" && len(j.Changes) == 0 {
				failed = "Download von " + src + " fehlgeschlagen (auch nach 2 neuen Versuchen) – nichts installiert"
			}
			if len(j.Changes) > 0 {
				failed += " · " + plural(len(j.Changes), "Paket", "Pakete") + " geändert"
			}
		default:
			j.State = model.JobOK
			if j.Kind == model.JobRelease {
				j.Summary = "Jetzt " + hostscript.ReleaseLabel(j.Params.To) + " · " + plural(len(j.Changes), "Paket", "Pakete") + " geändert"
				if strings.HasPrefix(j.Params.To, "win") {
					j.Summary = hostscript.ReleaseLabel(j.Params.To) + " installiert – der Neustart schließt das Upgrade ab"
				} else if inv.RebootRequired() {
					j.Summary += " · Neustart erforderlich"
				}
			} else if len(inv.Plan) == 0 {
				j.Summary = "Nichts zu installieren"
				if len(inv.Skipped) > 0 {
					j.Summary = "Nichts installiert · " + skippedSummary(inv.Skipped)
				}
			} else {
				j.Summary = plural(len(j.Changes), "Paket", "Pakete") + " aktualisiert"
				if s := restartedSummary(inv.Restarted); s != "" {
					j.Summary += " · " + s
				}
				if j.Params.Mode == model.ModeFull && len(inv.Skipped) == 0 && len(j.Params.Remove) > 0 {
					j.Summary += " · entfernt: " + strings.Join(j.Params.Remove, ", ")
				}
				if len(inv.Skipped) > 0 {
					j.Summary += " · " + skippedSummary(inv.Skipped)
				}
				if inv.RebootRequired() {
					j.Summary += " · Neustart erforderlich"
				}
			}
			if s := hooksSummary(inv.Hooks); s != "" {
				j.Summary += " · " + s
			}
			summary := j.Summary
			after = append(after, func() {
				if len(j.Changes) > 0 {
					c.Alert("upgrade_ok", "info", h.Name, "Updates installiert", summary+" ("+j.Trigger+")")
				}
				if strings.Contains(summary, "Skript fehlgeschlagen") {
					c.Alert("upgrade_failed", "warning", h.Name, "Nachher-Skript fehlgeschlagen", summary)
				}
				if j.Params.Reboot && inv.RebootRequired() {
					g, policy := c.policyOf(h), policyTrigger(j.Trigger)
					// a policy reboot stays inside the window of its upgrade
					hold, err := c.queueReboot(h, g, j.Trigger, j.Deadline, !policy)
					if errors.Is(err, ErrWindowOver) || errors.Is(err, ErrFrozen) {
						hold = err.Error()
					}
					if hold != "" {
						// a policy run tries again later in its window or in the next one (pendingReboot)
						c.Alert("reboot_failed", "warning", h.Name, "Neustart zurückgestellt", hold)
					} else if err != nil {
						log.Printf("reboot after upgrade %s: %v", h.Name, err)
					} else if policy {
						if start, in := WindowAt(g, c.now()); in {
							c.updateState(j.HostID, func(s *HostState) { s.RebootTried = start.Unix() })
						}
					}
				}
			})
		}
	case model.JobReboot:
		if strings.HasPrefix(inv.Error, rebootRefused) {
			// the guard on the host refused: not an error of the host; look again first
			j.State, j.Summary = model.JobCanceled, inv.Error
			msg := inv.Error
			after = append(after, func() {
				// a policy tries again within its window: one notification per window is enough
				again := false
				start, in := WindowAt(c.policyOf(h), c.now())
				c.updateState(j.HostID, func(s *HostState) {
					s.ScanAt, s.RebootTried = c.now().Unix(), 0
					if in && policyTrigger(j.Trigger) {
						again = s.RebootHeld == start.Unix()
						s.RebootHeld = start.Unix()
					}
				})
				if !again && !c.planHost(j.HostID) { // a patch plan looks again itself and reports when it gives up
					c.Alert("reboot_failed", "warning", h.Name, "Neustart zurückgestellt", msg)
				}
			})
			break
		}
		if inv.Scheduled || (errMsg == "" && exit == -1) {
			j.State, j.Summary = model.JobOK, "Neustart ausgelöst"
			after = append(after, func() {
				// look again soon: an agent's scan waits in the queue until the host is back
				// (Windows: after the countdown the signed-in users got)
				wait := time.Minute + time.Duration(j.Params.Countdown)*time.Second
				c.updateState(j.HostID, func(s *HostState) {
					s.ScanAt, s.RebootJob, s.RebootAt, s.RebootCheck = c.now().Add(wait).Unix(), j.ID, c.now().Unix(), true
				})
				c.Alert("reboot_ok", "info", h.Name, "Neustart ausgelöst", "Auslöser: "+j.Trigger)
			})
		} else {
			failed = firstNonEmpty(errMsg, inv.Error, fmt.Sprintf("Neustart nicht bestätigt (Exit-Code %d)", exit))
		}
	case model.JobPVE:
		okN, bad := 0, []string{}
		for _, m := range inv.Moved {
			if m.OK {
				okN++
			} else {
				bad = append(bad, guestLabel(m.Type, m.ID, "")+": "+firstNonEmpty(m.Detail, "fehlgeschlagen"))
			}
		}
		switch {
		case inv.Error != "":
			failed = inv.Error
		case j.Params.Action == model.PVEMigrate && len(inv.Moved) == 0:
			failed = firstNonEmpty(errMsg, fmt.Sprintf("Keine Migration ausgeführt (Exit-Code %d)", exit))
		case j.Params.Action == model.PVEMigrate:
			s := plural(okN, "Gast", "Gäste") + " migriert"
			if len(bad) > 0 || okN < len(j.Params.Moves) {
				if okN < len(j.Params.Moves) && len(bad) == 0 {
					bad = append(bad, "abgebrochen")
				}
				failed = s + " · " + strings.Join(bad, " · ")
			} else {
				j.State, j.Summary = model.JobOK, s
			}
		case inv.Ceph == "ok":
			j.State, j.Summary = model.JobOK, map[string]string{model.PVENooutSet: "Ceph: noout gesetzt", model.PVENooutUnset: "Ceph: noout aufgehoben"}[j.Params.Action]
		default:
			failed = firstNonEmpty(errMsg, "Ceph-Flag noout nicht geändert")
		}
		moved := inv.Moved
		after = append(after, func() {
			c.updateState(j.HostID, func(s *HostState) {
				if inv.PVE != nil {
					s.Inv.PVE = inv.PVE
				}
				s.PVEJob, s.PVEMoved = j.ID, moved
			})
		})
	case model.JobDocker:
		sum, bad := dockerSummary(inv.DockerUpdated)
		switch {
		case inv.Error != "":
			failed = inv.Error
		case len(inv.DockerUpdated) == 0:
			failed = firstNonEmpty(errMsg, fmt.Sprintf("Kein Ergebnis (Exit-Code %d)", exit))
		case len(bad) > 0 || len(inv.DockerUpdated) < len(j.Params.Targets):
			failed = sum + " · " + strings.Join(append(bad, ""), " · ")
			failed = strings.TrimSuffix(failed, " · ")
		default:
			j.State, j.Summary = model.JobOK, sum
		}
		if inv.DockerKnown {
			after = append(after, func() {
				c.updateState(j.HostID, func(s *HostState) { s.Inv.Docker = inv.Docker })
				c.queueRisk(j.HostID)
			})
		}
	case model.JobApp:
		sum, bad := appsSummary(inv.AppUpdated)
		switch {
		case inv.Error != "":
			failed = inv.Error
		case len(inv.AppUpdated) == 0:
			failed = firstNonEmpty(errMsg, fmt.Sprintf("Kein Ergebnis (Exit-Code %d)", exit))
		case len(bad) > 0 || len(inv.AppUpdated) < len(j.Params.Targets):
			failed = strings.Join(append([]string{sum}, bad...), " · ")
		default:
			j.State, j.Summary = model.JobOK, sum
		}
		for _, u := range inv.AppUpdated {
			if u.From != "" && u.To != "" && u.From != u.To {
				j.Changes = append(j.Changes, model.PkgChange{Name: u.Target, From: u.From, To: u.To})
			}
		}
		if inv.AppsKnown {
			after = append(after, func() {
				c.updateState(j.HostID, func(s *HostState) {
					s.Inv.Apps = inv.Apps
					if inv.DockerKnown {
						s.Inv.Docker = inv.Docker
					}
					s.Software = append(slices.DeleteFunc(slices.Clone(s.Software), func(f vuln.Found) bool { return f.Category == vuln.AppCategory }),
						vuln.DetectApps(inv)...)
				})
				c.queueRisk(j.HostID)
			})
		}
	case model.JobRestart:
		switch {
		case errMsg != "" && len(inv.Restarted) == 0:
			failed = errMsg
		case inv.Error != "":
			failed = inv.Error
		case len(inv.Restarted) == 0:
			failed = fmt.Sprintf("Kein Ergebnis (Exit-Code %d)", exit)
		default:
			var bad []string
			for _, r := range inv.Restarted {
				if r.Result != "ok" {
					bad = append(bad, r.Unit)
				}
			}
			if len(bad) > 0 {
				failed = restartedSummary(inv.Restarted) + " · nicht neu gestartet: " + strings.Join(bad, ", ")
			} else {
				j.State, j.Summary = model.JobOK, restartedSummary(inv.Restarted)
			}
		}
		if inv.RestartKnown {
			after = append(after, func() {
				c.updateState(j.HostID, func(s *HostState) { s.Inv.Restart = inv.Restart })
			})
		}
	}
	if failed != "" {
		j.State, j.Summary = model.JobFailed, clipStr(failed, maxSummary)
		summary := j.Summary
		after = append(after, func() {
			first := false
			c.updateState(j.HostID, func(s *HostState) {
				// the first failure after a good scan is retried in 15 minutes, later ones follow the interval
				if j.Kind == model.JobScan && s.LastErrorAt <= s.Scanned {
					s.ScanAt = c.now().Add(15 * time.Minute).Unix()
					first = s.Scanned > 0
				}
				s.LastError, s.LastErrorAt = summary, c.now().Unix()
			})
			if first && !strings.HasPrefix(errMsg, "Host-Schlüssel hat sich geändert") {
				c.Alert("scan_failed", "critical", h.Name, "Prüfung fehlgeschlagen", summary)
			}
			switch {
			case strings.HasPrefix(errMsg, "Host-Schlüssel hat sich geändert"):
				c.Alert("hostkey", "critical", h.Name, "SSH-Host-Schlüssel geändert", errMsg)
			case j.Kind == model.JobRelease:
				c.Alert("upgrade_failed", "critical", h.Name, "Distributions-Upgrade fehlgeschlagen", summary)
			case j.Kind == model.JobUpgrade:
				c.Alert("upgrade_failed", "critical", h.Name, "Update-Installation fehlgeschlagen", summary)
			case j.Kind == model.JobReboot:
				c.Alert("reboot_failed", "critical", h.Name, "Neustart fehlgeschlagen", summary)
			case j.Kind == model.JobRestart:
				c.Alert("upgrade_failed", "warning", h.Name, "Dienste nicht neu gestartet", summary)
			}
		})
	}
	j.Summary = clipStr(j.Summary, maxSummary)
	j.Ended = c.now().Unix()
	if err := c.St.FinishJob(j); err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			log.Printf("finish job %d: %v", j.ID, err)
			return err
		}
		return nil // ended elsewhere (timeout, repeated delivery): no side effects
	}
	for _, f := range after {
		f()
	}
	if c.planHost(j.HostID) {
		go c.AdvancePlans()
	}
	return nil
}

func countSecurity(inv hostscript.Inventory) int {
	n := 0
	for _, u := range inv.Upgradable {
		if u.Security {
			n++
		}
	}
	return n
}

func updatesSummary(n, sec int) string {
	if n == 0 {
		return "Aktuell – keine Updates"
	}
	s := plural(n, "Update", "Updates")
	if sec > 0 {
		s += fmt.Sprintf(", davon %d Sicherheit", sec)
	}
	return s
}

// saveInventory stores a complete inventory: the installed packages as their own object (they
// are large and only needed by a few views), the rest in the host state.
func (c *Core) saveInventory(hostID string, jobID int64, inv hostscript.Inventory, upgrade bool) {
	if _, err := c.Host(hostID); err != nil {
		return // deleted meanwhile
	}
	now := c.now().Unix()
	c.savePkgLog(hostID, jobID, c.packages(hostID), c.State(hostID).Scanned, inv)
	inv.PkgLog = nil
	if err := c.St.Put(kindPkgs, hostID, inv.Installed); err != nil {
		log.Printf("packages %s: %v", hostID, err)
	}
	if inv.NoSecurity || slices.ContainsFunc(inv.RepoIssues, func(i string) bool { return strings.HasPrefix(i, "fetch-failed:") }) {
		inv.Orphans = nil // a source is missing, not the package's fault
	}
	software := detectSoftware(inv)
	version := map[string]string{}
	if !inv.UpgradableKnown {
		for _, p := range inv.Installed {
			version[p.Name] = p.Version
		}
	}
	inv.Installed = nil
	stuck, missed := false, false
	c.updateState(hostID, func(s *HostState) {
		if !inv.UpgradableKnown {
			// the updates could not be worked out after an installation: what was open stays open,
			// except for what is installed now ("none" would hide it until the next scan)
			inv.Upgradable = slices.DeleteFunc(slices.Clone(s.Inv.Upgradable), func(u hostscript.Upgrade) bool {
				return version[u.Name] == u.New
			})
			inv.KeptBack, inv.Removals, inv.FullPlan = s.Inv.KeptBack, s.Inv.Removals, s.Inv.FullPlan
		}
		seen := map[string]int64{}
		for _, u := range inv.Upgradable {
			k := u.Name + "=" + u.New
			if t, ok := s.FirstSeen[k]; ok {
				seen[k] = t
			} else {
				seen[k] = now
			}
		}
		s.FirstSeen = seen
		inv.Plan, inv.Status, inv.Restarted = nil, -1, nil
		// scripts that do not report a part keep the last known one
		if !inv.DockerKnown {
			inv.Docker = s.Inv.Docker
		}
		if !inv.HooksKnown {
			inv.Hooks = s.Inv.Hooks
		}
		if !inv.AppsKnown {
			inv.Apps = s.Inv.Apps
			software = append(software, vuln.DetectApps(inv)...)
		}
		for i := range inv.Hooks {
			if inv.Hooks[i].HookRan() {
				inv.Hooks[i].State = "ready"
			}
		}
		s.Inv, s.Scanned, s.InvJob = inv, now, jobID
		s.LastError, s.LastErrorAt = "", 0
		if upgrade {
			s.LastUpgrade = now
		}
		s.Software = software
		// did the last restart clear the need? Only the first report after it can tell (an upgrade
		// may bring a new need), and only one from a machine that has restarted since.
		if !inv.RebootRequired() {
			s.RebootStuck = 0
		}
		switch {
		case !s.RebootCheck:
		case upgrade || inv.Uptime > 0 && inv.Uptime <= now-s.RebootAt+bootSlack:
			s.RebootCheck = false
			if !upgrade && inv.RebootRequired() && s.RebootStuck == 0 {
				s.RebootStuck, stuck = now, true
			}
		case inv.Uptime <= 0 || inv.Container != "": // may be the uptime of its host
		case now-s.RebootAt < rebootMissed:
			s.ScanAt = s.RebootAt + rebootMissed // a countdown runs, or it is still going down
		default:
			s.RebootCheck, missed = false, true
		}
	})
	if h, err := c.Host(hostID); err == nil && missed && !c.planHost(hostID) { // a patch plan reports it itself
		c.Alert("reboot_failed", "warning", h.Name, "Neustart hat nicht stattgefunden",
			"Der Neustart war ausgelöst, der Client läuft aber seitdem durch. Vielleicht hat ihn jemand abgebrochen, oder ein Programm hält das Herunterfahren auf.")
	}
	if h, err := c.Host(hostID); err == nil && stuck {
		c.Alert("reboot_failed", "warning", h.Name, "Neustart hat nicht gereicht",
			"Der Client hat neu gestartet und meldet weiter, dass ein Neustart nötig ist – z. B. weil er mit einem älteren Kernel startet (Boot-Einstellungen prüfen). Erlaubt die Richtlinie Neustarts, startet sie ihn sonst in jedem Wartungsfenster neu.")
	}
	c.queueRisk(hostID)
}

// hooksSummary: "2 Skripte ausgeführt" or the failed ones (post-upgrade failures do not fail the job).
func hooksSummary(hooks []hostscript.Hook) string {
	n := 0
	var bad []string
	for _, h := range hooks {
		if !h.HookRan() {
			continue
		}
		n++
		if h.State != "0" {
			bad = append(bad, h.Phase+"/"+h.Name+" Exit-Code "+h.State)
		}
	}
	switch {
	case len(bad) > 0:
		return "Skript fehlgeschlagen: " + strings.Join(bad, ", ")
	case n > 0:
		return plural(n, "Skript", "Skripte") + " ausgeführt"
	}
	return ""
}

// packages returns the installed packages of a host (older data kept them in the state).
func (c *Core) packages(hostID string) []hostscript.Package {
	var list []hostscript.Package
	err := c.St.Get(kindPkgs, hostID, &list)
	if errors.Is(err, store.ErrNotFound) {
		return c.State(hostID).Inv.Installed
	}
	if err != nil {
		log.Printf("packages %s: %v", hostID, err)
	}
	return list
}

// diffInstalled lists packages whose version changed or that are new.
func diffInstalled(before, after []hostscript.Package) []model.PkgChange {
	old := map[string]string{}
	for _, p := range before {
		old[p.Name+"/"+p.Arch] = p.Version
	}
	out := []model.PkgChange{}
	for _, p := range after {
		v, ok := old[p.Name+"/"+p.Arch]
		if !ok && len(before) == 0 {
			continue // no earlier inventory: nothing to compare
		}
		if !ok || v != p.Version {
			out = append(out, model.PkgChange{Name: p.Name, From: v, To: p.Version})
		}
	}
	return out
}

// CancelJob cancels a queued job.
func (c *Core) CancelJob(id int64) error {
	return c.St.CancelJob(id, "Abgebrochen")
}

// restartedSummary: "3 Dienste neu gestartet" ("" for none).
func restartedSummary(list []hostscript.Restarted) string {
	n := 0
	for _, r := range list {
		if r.Result == "ok" {
			n++
		}
	}
	if n == 0 {
		return ""
	}
	return plural(n, "Dienst", "Dienste") + " neu gestartet"
}

// skippedSummary: "3 Updates zurückgestellt (brauchen full-upgrade oder ein gesperrtes Paket)".
func skippedSummary(list []string) string {
	return plural(len(list), "Update", "Updates") + " zurückgestellt (brauchen full-upgrade oder ein gesperrtes Paket)"
}

var fetchFailRe = regexp.MustCompile(`(?m)^E: Failed to fetch (?:https?|ftp)://([^/\s]+)`)

// fetchFailure: the host of the first package download apt gave up on ("" = none).
func fetchFailure(log string) string {
	if m := fetchFailRe.FindStringSubmatch(log); m != nil {
		return m[1]
	}
	return ""
}

// windowsCountdown: how long signed-in users are warned before a restart – PCs 15 minutes in a
// maintenance window and 5 minutes on a click, servers 1 minute.
func windowsCountdown(variant string, policy bool) int {
	switch {
	case variant != "workstation":
		return 60
	case policy:
		return 900
	}
	return 300
}
