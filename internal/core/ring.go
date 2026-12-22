package core

import (
	"fmt"
	"log"
	"maps"
	"regexp"
	"slices"
	"time"

	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
)

// Rollout rings: a policy may come after another one (Group.After): it installs an update –
// exactly that version – only when it ran successfully on the servers of the earlier policy for
// at least Group.AfterDays days. Packages the earlier ring does not have wait that long after
// they first appeared. A failed installation in the earlier ring stops the later one until a
// later installation there succeeds.

// ringLookback: installations of the earlier ring count that long (they are kept in the job
// history accordingly, whatever the retention setting says).
const ringLookback = 120 * 24 * time.Hour

// RingInfo explains the ring for the UI (HostDetail.Policy.Ring).
type RingInfo struct {
	After   string   `json:"after"` // name of the earlier policy
	Days    int      `json:"days"`
	Paused  string   `json:"paused,omitempty"`
	Waiting []string `json:"waiting"` // updates still waiting for the earlier ring
}

// kbRe: a Windows update. Its number names one certain update, so the number alone is compared:
// as an open update its version is "verfügbar", installed "installiert".
var kbRe = regexp.MustCompile(`^KB[0-9]+$`)

func ringKey(name, version string) string {
	if kbRe.MatchString(name) {
		return name
	}
	return name + "=" + version
}

type ringState struct {
	at        time.Time
	name      string
	proven    map[string]int64 // ringKey → first successful install in the earlier ring
	installed map[string]bool  // package names present in the earlier ring
	paused    string
}

// ringOf computes (cached for a minute) what the earlier ring of g has proven.
func (c *Core) ringOf(g model.Group, now time.Time) *ringState {
	c.mu.Lock()
	if rs, ok := c.rings[g.After]; ok && now.Sub(rs.at) < time.Minute && now.Sub(rs.at) >= 0 {
		c.mu.Unlock()
		return rs
	}
	c.mu.Unlock()
	rs := &ringState{at: now, proven: map[string]int64{}, installed: map[string]bool{}}
	if pg, err := c.Group(g.After); err == nil {
		rs.name = pg.Name
	}
	hosts := map[string]model.Host{}
	for _, h := range c.Hosts() {
		if h.GroupID == g.After && !h.Disabled {
			hosts[h.ID] = h
			for _, p := range c.packages(h.ID) {
				rs.installed[p.Name] = true
			}
		}
	}
	from := now.Add(-ringLookback).Unix()
	jobs, _ := c.St.JobsCreated(from, now.Unix()+1, []string{model.JobUpgrade, model.JobRelease})
	last := map[string]model.Job{} // newest finished installation per host
	for _, j := range jobs {
		if _, ok := hosts[j.HostID]; !ok {
			continue
		}
		switch j.State {
		case model.JobOK:
			for _, ch := range j.Changes {
				k := ringKey(ch.Name, ch.To)
				if t, ok := rs.proven[k]; !ok || j.Ended < t {
					rs.proven[k] = j.Ended
				}
			}
			last[j.HostID] = j
		case model.JobFailed:
			if j.Started > 0 { // a job that never ran (client offline) says nothing about the update
				last[j.HostID] = j
			}
		}
	}
	// Windows lists an update as installed only after the restart, so the job seldom has it; the
	// history of the client does, with the time.
	ids := slices.Collect(maps.Keys(hosts))
	kbs, err := c.St.WindowsInstalls(ids, from)
	if err != nil {
		log.Printf("ring %s: %v", rs.name, err)
	}
	for name, at := range kbs {
		if t, ok := rs.proven[name]; kbRe.MatchString(name) && (!ok || at < t) {
			rs.proven[name] = at
		}
	}
	for id, j := range last {
		if j.State == model.JobFailed {
			rs.paused = fmt.Sprintf("Installation auf %s (Richtlinie %s) am %s fehlgeschlagen – der Ring wartet, bis sie dort klappt.",
				hosts[id].Name, rs.name, time.Unix(j.Ended, 0).Format("02.01. 15:04"))
			break
		}
	}
	c.mu.Lock()
	if c.rings == nil {
		c.rings = map[string]*ringState{}
	}
	c.rings[g.After] = rs
	c.mu.Unlock()
	return rs
}

// ringAllows: may the later ring install this update now?
func ringAllows(rs *ringState, g model.Group, st HostState, u hostscript.Upgrade, now time.Time) bool {
	wait := time.Duration(g.AfterDays) * 24 * time.Hour
	if t, ok := rs.proven[ringKey(u.Name, u.New)]; ok {
		return now.Sub(time.Unix(t, 0)) >= wait
	}
	if rs.installed[u.Name] && !kbRe.MatchString(u.Name) {
		return false // the earlier ring has the package but not this version yet
	}
	first := st.FirstSeen[u.Name+"="+u.New]
	return first > 0 && now.Sub(time.Unix(first, 0)) >= wait
}

// policyRun is PolicyParams with the host's update blocks and its rollout ring.
func (c *Core) policyRun(h model.Host, g model.Group, st HostState, now time.Time) (model.JobParams, int, *RingInfo) {
	blocks := c.blocksFor(h)
	if g.After == "" {
		p, n := PolicyParams(g, st, now, blocks...)
		return p, n, nil
	}
	rs := c.ringOf(g, now)
	info := &RingInfo{After: rs.name, Days: g.AfterDays, Paused: rs.paused, Waiting: []string{}}
	p, names := policyParams(g, st, now, blocks, func(u hostscript.Upgrade) bool {
		if rs.paused == "" && ringAllows(rs, g, st, u, now) {
			return true
		}
		info.Waiting = append(info.Waiting, u.Name)
		return false
	})
	return p, len(names), info
}

// checkRing validates Group.After: an existing other policy, no cycle.
func (c *Core) checkRing(g model.Group) string {
	if g.After == "" {
		return ""
	}
	seen := map[string]bool{g.ID: true}
	id := g.After
	for i := 0; i < 20 && id != ""; i++ {
		if seen[id] {
			return "Die Ringe würden aufeinander warten (Kreis)."
		}
		seen[id] = true
		pg, err := c.Group(id)
		if err != nil {
			return "Unbekannte Richtlinie."
		}
		id = pg.After
	}
	return ""
}

// ringFollowers: policies that come after the policy id (they block deleting it).
func (c *Core) ringFollowers(id string) []string {
	var out []string
	for _, g := range c.Groups() {
		if g.After == id {
			out = append(out, g.Name)
		}
	}
	slices.Sort(out)
	return out
}
