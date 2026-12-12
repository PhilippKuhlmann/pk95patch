package core

import (
	"slices"
	"time"

	"pk95patch/internal/store"
)

// SessionPolicy says when a sign-in ends: after IdleMinutes without use, at the latest
// MaxHours after signing in.
type SessionPolicy struct {
	IdleMinutes int `json:"idle_minutes"`
	MaxHours    int `json:"max_hours"`
}

// Choices offered in the settings; the first entries are the defaults.
var (
	SessionIdleChoices = []int{60, 15, 30, 120, 240, 480}
	SessionMaxChoices  = []int{12, 8, 24, 72, 168}
)

// ValidSessionPolicy reports whether p uses offered values and ends idle sessions before
// the maximum duration.
func ValidSessionPolicy(p SessionPolicy) bool {
	return slices.Contains(SessionIdleChoices, p.IdleMinutes) && slices.Contains(SessionMaxChoices, p.MaxHours) &&
		p.IdleMinutes < p.MaxHours*60
}

// Sessions returns the sign-in policy (defaults when not set or not valid).
func (c *Core) Sessions() SessionPolicy {
	var p SessionPolicy
	_ = c.St.GetSetting("sessions", &p)
	if !slices.Contains(SessionMaxChoices, p.MaxHours) {
		p.MaxHours = SessionMaxChoices[0]
	}
	if !slices.Contains(SessionIdleChoices, p.IdleMinutes) || p.IdleMinutes >= p.MaxHours*60 {
		p.IdleMinutes = SessionIdleChoices[0]
	}
	return p
}

// SessionLimits are the limits of the policy for the store.
func (c *Core) SessionLimits() store.SessionLimits {
	p := c.Sessions()
	return store.SessionLimits{Idle: time.Duration(p.IdleMinutes) * time.Minute, Max: time.Duration(p.MaxHours) * time.Hour}
}
