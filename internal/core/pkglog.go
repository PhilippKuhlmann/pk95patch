package core

import (
	"log"
	"slices"
	"strings"
	"time"

	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
	"pk95patch/internal/store"
)

// Package history: every scan and upgrade reports the package changes from the host's own logs
// (hostscript pk_pkglog), whoever made them. Whether PK95 Patch made one is decided here, from the
// server's own jobs; what the logs miss shows the comparison with the inventory before.

const (
	pkgLogKeep = 2 * 365 * 24 * time.Hour
	winClient  = "PK95 Patch" // ClientApplicationID of the Windows scripts
)

// pkgSince sets where the host script continues (see model.JobParams.Since).
func (c *Core) pkgSince(hostID, kind string) int64 {
	switch kind {
	case model.JobScan, model.JobUpgrade, model.JobRelease, model.JobHold:
		ts, err := c.St.LastPkgEvent(hostID, c.now().Add(24*time.Hour).Unix())
		if err != nil {
			log.Printf("package log %s: %v", hostID, err)
		}
		return ts
	}
	return 0
}

// ourApt: the options of the apt calls in upgrade.sh and release.sh.
func ourApt(cmd string) bool {
	return strings.Contains(cmd, "apt-get -q -y") && strings.Contains(cmd, "DPkg::Lock::Timeout=600") && strings.Contains(cmd, "Dpkg::Options::=--force-confold")
}

// runAt returns the apt transaction a change belongs to (runs sorted by start).
func runAt(runs []hostscript.PkgRun, ts int64) *hostscript.PkgRun {
	for i := len(runs) - 1; i >= 0; i-- {
		if r := &runs[i]; r.Start <= ts {
			end := r.End
			if end == 0 {
				end = r.Start + 2*3600 // interrupted: no end in the log
			}
			if ts <= end+2 {
				return r
			}
			return nil
		}
	}
	return nil
}

// madeBy finds the job that made a change (nil = somebody else did). jobs: upgrades and releases of
// the host; now: the clock that stamps them (time.Now, see store.ClaimJob). When the host's own time
// fits no job, the difference of the clocks is taken into account.
func madeBy(jobs []model.Job, l *hostscript.PkgLog, e hostscript.PkgLogEntry, run *hostscript.PkgRun, now int64) *model.Job {
	if e.Title != "" && e.Client != winClient {
		return nil // Windows: the history names the program
	}
	fits := func(j *model.Job) bool {
		// during a package job somebody else's apt can run too (ours waits for the lock)
		return j.Kind == model.JobRelease || e.Client == winClient || run != nil && ourApt(run.Command) || run == nil && len(l.Runs) == 0
	}
	times := []int64{e.TS}
	if skew := now - l.Now; l.Now > 0 && (skew > 300 || skew < -300) {
		times = append(times, e.TS+skew)
	}
	for _, t := range times {
		for i := range jobs {
			j := &jobs[i]
			end := j.Ended
			if end == 0 {
				end = now
			}
			if j.Started > 0 && t >= j.Started-60 && t <= end+60 && fits(j) {
				return j
			}
		}
	}
	if e.Client == winClient {
		// Windows may date an update when the restart completed it: the last job before
		var last *model.Job
		for i := range jobs {
			if j := &jobs[i]; j.Started > 0 && j.Started <= e.TS && e.TS-j.Started < 7*86400 && (last == nil || j.Started > last.Started) {
				last = j
			}
		}
		return last
	}
	return nil
}

func sortedRuns(l *hostscript.PkgLog) {
	slices.SortStableFunc(l.Runs, func(a, b hostscript.PkgRun) int { return int(a.Start - b.Start) })
}

// ownChanges leaves out the changes of an upgrade that the host's log attributes to somebody else
// (installed by hand between the last scan and the job).
func ownChanges(j model.Job, l *hostscript.PkgLog, list []model.PkgChange, now int64) []model.PkgChange {
	if l == nil {
		return list
	}
	sortedRuns(l)
	own := map[string]bool{}
	for _, e := range l.Changes {
		if e.New != "" {
			k := e.Name + "\t" + e.New
			own[k] = own[k] || madeBy([]model.Job{j}, l, e, runAt(l.Runs, e.TS), now) != nil
		}
	}
	return slices.DeleteFunc(list, func(ch model.PkgChange) bool {
		mine, known := own[ch.Name+"\t"+ch.To]
		return known && !mine
	})
}

// invChange is a difference between two inventories.
type invChange struct {
	name, arch, from, to string
	covered              bool
}

// compareInventories lists installed, changed and removed packages (a package can be installed in
// several versions: kernels on RHEL).
func compareInventories(before, after []hostscript.Package) []*invChange {
	type key struct{ name, arch string }
	index := func(list []hostscript.Package) map[key][]string {
		m := map[key][]string{}
		for _, p := range list {
			k := key{p.Name, p.Arch}
			m[k] = append(m[k], p.Version)
		}
		return m
	}
	old, cur := index(before), index(after)
	out := []*invChange{}
	for _, p := range after {
		k := key{p.Name, p.Arch}
		if slices.Contains(old[k], p.Version) {
			continue
		}
		ch := &invChange{name: p.Name, arch: p.Arch, to: p.Version}
		if v := old[k]; len(v) == 1 && !slices.Contains(cur[k], v[0]) {
			ch.from = v[0]
		}
		out = append(out, ch)
	}
	for _, p := range before {
		if k := (key{p.Name, p.Arch}); len(cur[k]) == 0 {
			out = append(out, &invChange{name: p.Name, arch: p.Arch, from: p.Version})
		}
	}
	return out
}

// savePkgLog stores the package changes a job reported. before: the packages of the last scan (at
// scanned); it runs after the job ended.
func (c *Core) savePkgLog(hostID string, jobID int64, before []hostscript.Package, scanned int64, inv hostscript.Inventory) {
	l := inv.PkgLog
	if l == nil {
		return // an older agent: its next version brings the log, with everything since
	}
	now := c.now().Unix()
	jobs, err := c.St.Jobs(store.JobFilter{HostID: hostID, Kinds: []string{model.JobUpgrade, model.JobRelease}, Limit: 5000})
	if err != nil {
		log.Printf("package log %s: %v", hostID, err)
		return
	}
	sortedRuns(l)
	slices.SortStableFunc(l.Changes, func(a, b hostscript.PkgLogEntry) int { return int(a.TS - b.TS) })
	var diff []*invChange
	if len(before) > 0 {
		diff = compareInventories(before, inv.Installed)
	}
	byName := map[string][]*invChange{}
	for _, d := range diff {
		byName[d.name] = append(byName[d.name], d)
	}
	kb := func(n string) bool { return inv.PkgMgr == "winupdate" && strings.HasPrefix(n, "KB") }
	out := make([]model.PkgEvent, 0, len(l.Changes))
	group, last := int64(0), int64(0)
	for _, e := range l.Changes {
		if e.TS > max(now, l.Now)+86400 {
			continue
		}
		run := runAt(l.Runs, e.TS)
		ev := model.PkgEvent{TS: e.TS, Action: e.Action, Name: e.Name, Arch: e.Arch, From: e.Old, To: e.New, Title: e.Title, Source: "dpkg", Command: e.Client}
		switch {
		case run != nil:
			ev.Source, ev.User, ev.Command, ev.Group = "apt", run.User, run.Command, run.Start
		case inv.PkgMgr == "winupdate":
			ev.Source = "windows"
		case inv.PkgMgr != "apt":
			ev.Source = "rpm"
		}
		if run == nil { // no transaction: changes close to each other belong together
			if group == 0 || e.TS-last > 120 {
				group = e.TS
			}
			last, ev.Group = e.TS, group
		}
		if j := madeBy(jobs, l, e, run, time.Now().Unix()); j != nil {
			ev.JobID, ev.Trigger = j.ID, j.Trigger
		}
		if e.Action == "install" {
			ev.From = "" // dpkg names the version whose configuration was left
		}
		for _, d := range byName[e.Name] {
			if !kb(d.name) && d.to != e.New {
				continue
			}
			d.covered = true
			if e.Action == "set" && d.arch == e.Arch { // rpm: the version before
				ev.Action, ev.From = "install", d.from
				if d.from != "" {
					ev.Action = "upgrade"
				}
			}
		}
		out = append(out, ev)
	}
	// what no log tells (programs on Windows, removed rpm packages, hosts without logs)
	cur := slices.IndexFunc(jobs, func(j model.Job) bool { return j.ID == jobID })
	for _, d := range diff {
		if d.covered || kb(d.name) && d.to == "" { // a newer cumulative update replaces the KB in the list
			continue
		}
		from, to := scanned-3600, d.to
		if kb(d.name) {
			from, to = now-60*86400, ""
		}
		if known, err := c.St.HasPkgEvent(hostID, d.name, to, from); err != nil || known {
			continue
		}
		ev := model.PkgEvent{TS: now, Since: max(scanned, 1), Action: "install", Name: d.name, Arch: d.arch, From: d.from, To: d.to, Group: now, Source: "scan"}
		switch {
		case d.to == "":
			ev.Action = "remove"
		case d.from != "":
			ev.Action = "upgrade"
		}
		if cur >= 0 {
			j := &jobs[cur]
			winget := slices.ContainsFunc(inv.Plan, func(n string) bool { return strings.HasPrefix(n, "winget:") })
			if j.Kind == model.JobRelease || slices.Contains(inv.Plan, d.name) || slices.Contains(j.Params.Remove, d.name) || winget && !kb(d.name) {
				ev.JobID, ev.Trigger, ev.Since = j.ID, j.Trigger, max(j.Started, 1)
			}
		}
		out = append(out, ev)
	}
	if err := c.St.AddPkgEvents(hostID, out); err != nil {
		log.Printf("package log %s: %v", hostID, err)
	}
}

// PkgHistory is a page of the package changes of a host.
type PkgHistory struct {
	Events []model.PkgEvent `json:"events"`
	More   bool             `json:"more"`
	Own    int              `json:"own"`   // changes PK95 Patch made (with the search, without the page)
	Other  int              `json:"other"` // changes of others
	// Blocked: the installed versions an update block keeps from (other) clients, by event id.
	Blocked map[int64]BlockRef `json:"blocked,omitempty"`
}

// PkgHistory lists the package changes of a host, newest first.
func (c *Core) PkgHistory(f store.PkgFilter) (PkgHistory, error) {
	var h PkgHistory
	if _, err := c.Host(f.HostID); err != nil {
		return h, err
	}
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 500
	}
	limit := f.Limit
	f.Limit++
	var err error
	if h.Events, err = c.St.PkgEvents(f); err != nil {
		return h, err
	}
	if len(h.Events) > limit {
		h.Events, h.More = h.Events[:limit], true
	}
	if blocks := c.Blocks(); len(blocks) > 0 {
		h.Blocked = map[int64]BlockRef{}
		for _, e := range h.Events {
			if e.Action == "remove" {
				continue
			}
			if b := c.InstalledBlock(blocks, e.Name, e.To); b != nil {
				h.Blocked[e.ID] = *b
			}
		}
	}
	h.Own, h.Other, err = c.St.CountPkgEvents(f)
	return h, err
}
