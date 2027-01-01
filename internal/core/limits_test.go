package core_test

import (
	"testing"
	"time"

	"pk95patch/internal/core"
	"pk95patch/internal/model"
)

// A value out of range is refused at its field. It used to be replaced silently by the default,
// and the page said "Gespeichert.".
func TestSettingsRefuseOutOfRange(t *testing.T) {
	c := newCore(t, time.Now())
	for name, set := range map[string]func(*core.Settings, int){
		"scan_interval": func(s *core.Settings, v int) { s.ScanInterval = v },
		"keep_days":     func(s *core.Settings, v int) { s.KeepDays = v },
		"offline_after": func(s *core.Settings, v int) { s.OfflineAfter = v },
	} {
		limits := map[string][2]int{"scan_interval": {1, 48}, "keep_days": {7, 3650}, "offline_after": {10, 10080}}[name]
		for _, v := range []int{-1, 0, limits[0] - 1, limits[1] + 1, 99999} {
			before := c.Settings()
			s := before
			set(&s, v)
			if errs, err := c.SaveSettings(s); err != nil || errs[name] == "" {
				t.Errorf("%s = %d: errors %v %v", name, v, errs, err)
			}
			if now := c.Settings(); now.ScanInterval != before.ScanInterval || now.KeepDays != before.KeepDays {
				t.Fatalf("%s = %d changed the settings: %+v", name, v, now)
			}
		}
		for _, v := range limits {
			s := c.Settings()
			set(&s, v)
			if errs, err := c.SaveSettings(s); err != nil || len(errs) > 0 {
				t.Errorf("%s = %d refused: %v %v", name, v, errs, err)
			}
		}
	}
}

// Only a database that already holds such values is repaired when it is opened.
func TestSettingsRepairedOnLoad(t *testing.T) {
	c := newCore(t, time.Now())
	s := c.Settings()
	s.ScanInterval, s.KeepDays, s.Notify.SMTPPort = 9999, 0, 0
	if err := c.St.SetSetting("settings", s); err != nil {
		t.Fatal(err)
	}
	again, err := core.New(c.St, c.Opt)
	if err != nil {
		t.Fatal(err)
	}
	if s := again.Settings(); s.ScanInterval != 6 || s.KeepDays != 180 || s.Notify.SMTPPort != 587 {
		t.Errorf("loaded: scan %d, keep %d, port %d", s.ScanInterval, s.KeepDays, s.Notify.SMTPPort)
	}
}

func TestSMTPPortRefused(t *testing.T) {
	c := newCore(t, time.Now())
	for _, v := range []int{-1, 0, 65536} {
		n := c.Settings().Notify
		n.SMTPPort = v
		if errs, err := c.SaveNotify(n); err != nil || errs["smtp_port"] == "" || c.Settings().Notify.SMTPPort != 587 {
			t.Errorf("port %d: errors %v %v, stored %d", v, errs, err, c.Settings().Notify.SMTPPort)
		}
	}
}

func TestSSHPortRefused(t *testing.T) {
	c := newCore(t, time.Now())
	for _, v := range []int{-1, 0, 65536} {
		_, errs, err := c.SaveHost(model.Host{Transport: model.TransportSSH, Address: "192.0.2.10", Port: v, User: "root"})
		if err != nil || errs["port"] == "" {
			t.Errorf("port %d: errors %v %v", v, errs, err)
		}
	}
}

func TestPolicyRefusesOutOfRange(t *testing.T) {
	c := newCore(t, time.Now())
	for name, change := range map[string]func(*model.Group){
		"duration":        func(g *model.Group) { g.Duration = 721 },
		"delay":           func(g *model.Group) { g.Delay = 61 },
		"after_days":      func(g *model.Group) { g.After, g.AfterDays = core.DefaultGroupID, 0 },
		"docker_duration": func(g *model.Group) { g.DockerDuration = 0 },
		"apps_duration":   func(g *model.Group) { g.AppsDuration = 721 },
		// these were dropped, and no day left means daily
		"days":        func(g *model.Group) { g.Days = []int{7} },
		"docker_days": func(g *model.Group) { g.DockerDays = []int{-1} },
		"apps_days":   func(g *model.Group) { g.AppsDays = []int{1, 9} },
		// was replaced by "never"
		"reboot": func(g *model.Group) { g.Reboot = "always" },
	} {
		g := model.Group{Name: "Test", Mode: model.ModeAll, Start: "03:00", Duration: 60, Days: []int{1},
			Docker: "update", DockerOwn: true, DockerDays: []int{2}, DockerStart: "04:00", DockerDuration: 60,
			Apps: model.AppAll, AppsOwn: true, AppsDays: []int{3}, AppsStart: "05:00", AppsDuration: 60}
		change(&g)
		if _, errs, err := c.SaveGroup(g); err != nil || len(errs) != 1 || errs[name] == "" {
			t.Errorf("%s: errors %v %v", name, errs, err)
		}
	}
	if n := len(c.Groups()); n != 1 {
		t.Errorf("%d policies stored", n)
	}
}
