package core

import (
	"sort"
	"time"

	"pk95patch/internal/model"
)

// The maintenance calendar: the windows of the coming days per policy with their servers – what
// the next run would install (as of the last scan), reboots, freeze periods and rollout rings.

// CalendarHost is a server in a window.
type CalendarHost struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Updates int    `json:"updates"` // the next run (-1: later window, not known yet)
	Waiting int    `json:"waiting"` // updates waiting for the rollout ring
	Docker  int    `json:"docker"`  // Compose services the policy updates
	Apps    int    `json:"apps"`    // web applications the policy updates
	Reboot  bool   `json:"reboot"`  // a restart is pending already
	Done    bool   `json:"done"`    // this window ran already
	Offline bool   `json:"offline"` // agent without contact
}

// CalendarEntry is one maintenance window.
type CalendarEntry struct {
	Start   int64          `json:"start"`
	End     int64          `json:"end"`
	Kind    string         `json:"kind,omitempty"` // "docker" / "apps": the policy's own container / application window
	GroupID string         `json:"group_id"`
	Group   string         `json:"group"`
	Mode    string         `json:"mode"`
	Reboot  bool           `json:"reboot"` // the policy restarts when needed
	Frozen  string         `json:"frozen,omitempty"`
	Ring    string         `json:"ring,omitempty"`
	Hosts   []CalendarHost `json:"hosts"`
}

// CalendarDay groups the windows of a day.
type CalendarDay struct {
	Day     string          `json:"day"` // 2006-01-02
	Entries []CalendarEntry `json:"entries"`
	Frozen  []string        `json:"frozen"` // freeze periods covering the day
}

// Calendar lists the windows of the next days (today included).
func (c *Core) Calendar(days int) []CalendarDay {
	if days < 1 || days > 62 {
		days = 14
	}
	now := c.now()
	groups := c.Groups()
	members := map[string][]model.Host{}
	for _, h := range c.Hosts() {
		if !h.Disabled {
			members[h.GroupID] = append(members[h.GroupID], h)
		}
	}
	freezes := c.Freezes()
	states := map[string]HostState{} // each is large: load them once, not per day
	for _, hs := range members {
		for _, h := range hs {
			states[h.ID] = c.State(h.ID)
		}
	}
	counted := map[string]bool{} // only the next run of a group shows update counts
	out := []CalendarDay{}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for d := 0; d < days; d++ {
		day := today.AddDate(0, 0, d)
		cd := CalendarDay{Day: day.Format("2006-01-02"), Entries: []CalendarEntry{}, Frozen: []string{}}
		for _, f := range freezes {
			if cd.Day >= f.From && cd.Day <= f.To {
				cd.Frozen = append(cd.Frozen, freezeScopeName(c, f)+": "+freezeText(f))
			}
		}
		if d == 0 { // a window that began yesterday may still be open after midnight
			cd.Entries = c.dayEntries(today.AddDate(0, 0, -1), now, groups, members, states, counted)
		}
		cd.Entries = append(cd.Entries, c.dayEntries(day, now, groups, members, states, counted)...)
		sort.Slice(cd.Entries, func(i, j int) bool { return cd.Entries[i].Start < cd.Entries[j].Start })
		out = append(out, cd)
	}
	return out
}

// dayEntries: the windows that begin on a day and are not over yet.
func (c *Core) dayEntries(day, now time.Time, groups []model.Group, members map[string][]model.Host, states map[string]HostState, counted map[string]bool) []CalendarEntry {
	out := []CalendarEntry{}
	names := map[string]string{}
	for _, g := range groups {
		names[g.ID] = g.Name
	}
	for _, g := range groups {
		if g.Mode == model.ModeOff || g.Duration <= 0 || !dayAllowed(g, day.Weekday()) || len(members[g.ID]) == 0 {
			continue
		}
		sm := startMinutes(g)
		start := time.Date(day.Year(), day.Month(), day.Day(), sm/60, sm%60, 0, 0, now.Location())
		end := start.Add(time.Duration(g.Duration) * time.Minute)
		if end.Before(now) {
			continue
		}
		e := CalendarEntry{Start: start.Unix(), End: end.Unix(), GroupID: g.ID, Group: g.Name, Mode: g.Mode,
			Reboot: g.Reboot == model.RebootNeeded, Hosts: []CalendarHost{}}
		if f := c.frozenAt(g, start); f != nil {
			e.Frozen = freezeText(*f)
		}
		if g.After != "" {
			e.Ring = names[g.After] + " (" + plural(g.AfterDays, "Tag", "Tage") + " Vorlauf)"
		}
		show := e.Frozen == "" && !counted[g.ID]
		for _, h := range members[g.ID] {
			st := states[h.ID]
			ch := CalendarHost{ID: h.ID, Name: h.Name, Updates: -1, Reboot: st.Inv.RebootRequired(), Done: st.PolicyWindow == start.Unix()}
			ch.Offline = h.Transport == model.TransportAgent && now.Unix()-c.lastSeen(h) > 600
			if show && !ch.Done {
				_, n, ring := c.policyRun(h, g, st, now)
				ch.Updates = n
				if ring != nil {
					ch.Waiting = len(ring.Waiting)
				}
				if !laneDocker.own(g) && st.DockerWindow != start.Unix() {
					ch.Docker = c.laneCount(laneDocker, h, g, st)
				}
				if !laneApps.own(g) && st.AppsWindow != start.Unix() {
					ch.Apps = c.laneCount(laneApps, h, g, st)
				}
			}
			e.Hosts = append(e.Hosts, ch)
		}
		sort.Slice(e.Hosts, func(i, j int) bool { return e.Hosts[i].Name < e.Hosts[j].Name })
		if show {
			counted[g.ID] = true
		}
		out = append(out, e)
	}
	for _, g := range groups {
		for _, l := range lanes {
			if e, ok := c.laneEntry(l, g, members[g.ID], states, day, now, counted); ok {
				out = append(out, e)
			}
		}
	}
	return out
}

// laneEntry is the policy's own container or application window on a day (only members that
// have containers or applications).
func (c *Core) laneEntry(l lane, g model.Group, members []model.Host, states map[string]HostState, day, now time.Time, counted map[string]bool) (CalendarEntry, bool) {
	lw := l.window(g)
	if !l.own(g) || lw.Duration <= 0 || !dayAllowed(lw, day.Weekday()) {
		return CalendarEntry{}, false
	}
	sm := startMinutes(lw)
	start := time.Date(day.Year(), day.Month(), day.Day(), sm/60, sm%60, 0, 0, now.Location())
	end := start.Add(time.Duration(lw.Duration) * time.Minute)
	if end.Before(now) {
		return CalendarEntry{}, false
	}
	e := CalendarEntry{Kind: l.kind, Start: start.Unix(), End: end.Unix(), GroupID: g.ID, Group: g.Name, Mode: g.Mode, Hosts: []CalendarHost{}}
	if f := c.frozenAt(g, start); f != nil {
		e.Frozen = freezeText(*f)
	}
	key := l.kind + ":" + g.ID
	show := e.Frozen == "" && !counted[key]
	for _, h := range members {
		st := states[h.ID]
		if !l.present(st.Inv) {
			continue
		}
		ch := CalendarHost{ID: h.ID, Name: h.Name, Updates: -1, Done: l.done(st) == start.Unix()}
		ch.Offline = h.Transport == model.TransportAgent && now.Unix()-c.lastSeen(h) > 600
		if show && !ch.Done {
			n := c.laneCount(l, h, g, st)
			if l == laneApps {
				ch.Apps = n
			} else {
				ch.Docker = n
			}
		}
		e.Hosts = append(e.Hosts, ch)
	}
	if len(e.Hosts) == 0 {
		return CalendarEntry{}, false
	}
	sort.Slice(e.Hosts, func(i, j int) bool { return e.Hosts[i].Name < e.Hosts[j].Name })
	if show {
		counted[key] = true
	}
	return e, true
}
