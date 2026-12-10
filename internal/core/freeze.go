package core

import (
	"sort"
	"strings"
	"time"

	"pk95patch/internal/model"
	"pk95patch/internal/store"
)

// Freeze periods: days (e.g. 20.12.–02.01.) on which policies neither install nor restart –
// for all servers or the servers of one policy. Scans continue, manual installs stay possible.

const kindFreeze = "freeze"

// freezeKeep: ended freezes are removed after that many days.
const freezeKeep = 60

func freezeDay(s string) (time.Time, bool) {
	t, err := time.ParseInLocation("2006-01-02", s, time.Local)
	return t, err == nil
}

// Freezes lists the freeze periods (current and coming first, then ended ones); cached.
func (c *Core) Freezes() []model.Freeze {
	c.mu.Lock()
	if c.freezes != nil {
		out := append([]model.Freeze(nil), c.freezes...)
		c.mu.Unlock()
		return out
	}
	c.mu.Unlock()
	list, _ := store.List[model.Freeze](c.St, kindFreeze)
	today := c.now().Format("2006-01-02")
	limit := c.now().AddDate(0, 0, -freezeKeep).Format("2006-01-02")
	out := []model.Freeze{}
	for _, f := range list {
		if f.To < limit {
			_ = c.St.Delete(kindFreeze, f.ID)
			continue
		}
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ei, ej := out[i].To < today, out[j].To < today
		if ei != ej {
			return !ei
		}
		return out[i].From < out[j].From
	})
	c.mu.Lock()
	c.freezes = out
	c.mu.Unlock()
	return append([]model.Freeze(nil), out...)
}

// frozenAt returns the freeze that covers the day of t for the group (nil when none).
func (c *Core) frozenAt(g model.Group, t time.Time) *model.Freeze {
	day := t.Format("2006-01-02")
	for _, f := range c.Freezes() {
		if day >= f.From && day <= f.To && (f.Scope == model.BlockAll || f.Target == g.ID) {
			ff := f
			return &ff
		}
	}
	return nil
}

// nextRunFree is NextRun without the windows that fall into a freeze.
func (c *Core) nextRunFree(g model.Group, st HostState, now time.Time) time.Time {
	t := NextRun(g, st, now)
	for i := 0; i < 400 && !t.IsZero() && c.frozenAt(g, t) != nil; i++ {
		t = NextWindow(g, t.Add(time.Duration(max(g.Duration, 1))*time.Minute))
	}
	return t
}

// SaveFreeze validates and stores a freeze period.
func (c *Core) SaveFreeze(f model.Freeze, by string) (model.Freeze, map[string]string, error) {
	errs := map[string]string{}
	f.Reason = strings.TrimSpace(f.Reason)
	from, okF := freezeDay(f.From)
	to, okT := freezeDay(f.To)
	switch {
	case !okF:
		errs["from"] = "Datum fehlt."
	case !okT:
		errs["to"] = "Datum fehlt."
	case to.Before(from):
		errs["to"] = "Das Ende liegt vor dem Anfang."
	case f.To < c.now().Format("2006-01-02"):
		errs["to"] = "Der Zeitraum ist schon vorbei."
	case to.Sub(from) > 366*24*time.Hour:
		errs["to"] = "Höchstens ein Jahr."
	}
	switch f.Scope {
	case model.BlockAll:
		f.Target = ""
	case model.BlockGroup:
		if _, err := c.Group(f.Target); err != nil {
			errs["where"] = "Unbekannte Richtlinie."
		}
	default:
		errs["where"] = "Bitte wählen, wofür die Sperrzeit gilt."
	}
	if len([]rune(f.Reason)) > 200 {
		errs["reason"] = "Höchstens 200 Zeichen."
	}
	if len(errs) > 0 {
		return f, errs, nil
	}
	f.ID, f.Created, f.By = NewID(), c.now().Unix(), by
	if err := c.St.Put(kindFreeze, f.ID, f); err != nil {
		return f, nil, err
	}
	c.resetFreezes()
	c.Event("info", freezeScopeName(c, f), "Sperrzeit eingetragen", freezeText(f)+" – von "+by)
	return f, nil, nil
}

// DeleteFreeze removes a freeze period.
func (c *Core) DeleteFreeze(id, by string) error {
	var f model.Freeze
	if err := c.St.Get(kindFreeze, id, &f); err != nil {
		return err
	}
	if err := c.St.Delete(kindFreeze, id); err != nil {
		return err
	}
	c.resetFreezes()
	c.Event("info", freezeScopeName(c, f), "Sperrzeit entfernt", freezeText(f)+" – von "+by)
	return nil
}

func (c *Core) resetFreezes() {
	c.mu.Lock()
	c.freezes = nil
	c.mu.Unlock()
}

func dayDE(s string) string {
	if t, ok := freezeDay(s); ok {
		return t.Format("02.01.2006")
	}
	return s
}

func freezeText(f model.Freeze) string {
	s := dayDE(f.From) + " – " + dayDE(f.To)
	if f.Reason != "" {
		s += " (" + f.Reason + ")"
	}
	return s
}

func freezeScopeName(c *Core, f model.Freeze) string {
	if f.Scope == model.BlockGroup {
		if g, err := c.Group(f.Target); err == nil {
			return "Richtlinie " + g.Name
		}
	}
	return "Alle Clients"
}

// FreezeView is a freeze period for the UI.
type FreezeView struct {
	model.Freeze
	ScopeName string `json:"scope_name"`
	State     string `json:"state"` // active, coming, ended
}

// FreezeViews lists the freeze periods with their state.
func (c *Core) FreezeViews() []FreezeView {
	today := c.now().Format("2006-01-02")
	out := []FreezeView{}
	for _, f := range c.Freezes() {
		st := "coming"
		switch {
		case f.To < today:
			st = "ended"
		case f.From <= today:
			st = "active"
		}
		out = append(out, FreezeView{Freeze: f, ScopeName: freezeScopeName(c, f), State: st})
	}
	return out
}
