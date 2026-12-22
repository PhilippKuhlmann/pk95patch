package fake

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"pk95patch/internal/core"
	"pk95patch/internal/model"
	"pk95patch/internal/notify"
	"pk95patch/internal/store"
)

// The public demo (PK95_DEMO): the simulated hosts as the company "Muster GmbH", with two months
// behind them – jobs, package history and events – and everything assessed before the first visitor
// comes. It starts from an empty database every time and asks nobody (offline.go).

const demoBy = "demo" // the account everybody uses

// SetupPublic fills an empty database. It returns when the hosts are scanned and assessed.
func SetupPublic(ctx context.Context, c *core.Core) error {
	l, err := newLookups()
	if err != nil {
		return err
	}
	c.OSV.HTTP = &http.Client{Transport: l}
	c.EOL.HTTP = &http.Client{Transport: l}
	r := NewRunner()
	r.Delay = 0
	for _, h := range r.hosts {
		h.muster()
	}
	now := time.Now()
	defer c.SetNow(time.Now)
	c.SetNow(func() time.Time { return now.AddDate(0, 0, -64) })
	hosts, err := install(c, r)
	if err != nil {
		return err
	}
	p := &past{c: c, r: r, now: now, ids: map[string]string{}, upgraded: map[string]int64{}}
	for _, h := range hosts {
		p.ids[h.Name] = h.ID
	}
	if err := p.write(); err != nil {
		return err
	}
	c.SetNow(time.Now)
	for _, h := range hosts {
		if _, err := c.Enqueue(h.ID, model.JobScan, model.JobParams{}, "Zeitplan"); err != nil {
			return err
		}
	}
	if err := idle(ctx, c); err != nil {
		return err
	}
	for _, h := range hosts {
		if ts := p.upgraded[h.ID]; ts > 0 {
			st := c.State(h.ID)
			st.LastUpgrade = ts
			if err := c.St.Put("state", h.ID, st); err != nil {
				return err
			}
		}
		// a host with many findings needs more than one round (the records load in portions)
		for range 10 {
			if c.Assess(ctx, h.ID); !c.HostRisk(h.ID).Partial {
				break
			}
		}
	}
	return ctx.Err()
}

// idle waits until no job is left and the last scan of every host is in its state: a job ends
// first, its report is stored a moment later.
func idle(ctx context.Context, c *core.Core) error {
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); {
		open, err := c.St.Jobs(store.JobFilter{States: []string{model.JobQueued, model.JobRunning}, Limit: 1})
		if err != nil {
			return err
		}
		if len(open) == 0 && stored(c) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	return fmt.Errorf("the scans of the sample hosts did not end")
}

func stored(c *core.Core) bool {
	for _, h := range c.Hosts() {
		last, err := c.St.Jobs(store.JobFilter{HostID: h.ID, Kinds: []string{model.JobScan}, States: []string{model.JobOK}, Limit: 1})
		if err != nil || len(last) > 0 && c.State(h.ID).InvJob < last[0].ID {
			return false
		}
	}
	return true
}

// muster moves a host to the sample company: muster.example instead of the names of the
// development demo, which belong to somebody.
func (h *simHost) muster() {
	m := func(s *string) { *s = strings.ReplaceAll(*s, "example.de", "muster.example") }
	m(&h.hostname)
	for i := range h.apps {
		m(&h.apps[i].path)
		m(&h.apps[i].name)
	}
	for i := range h.containers {
		m(&h.containers[i].image)
	}
}

// past collects what happened before the demo started; write stores it in the order of time.
type past struct {
	c     *core.Core
	r     *Runner
	now   time.Time
	ids   map[string]string // host name → id
	items []pastItem
	// host id → its last installation
	upgraded map[string]int64
}

type pastItem struct {
	at time.Time
	do func() error
}

func (p *past) host(name string) *simHost { return p.r.findByID(p.ids[name]) }

// on is a time of day some days ago.
func (p *past) on(days int, clock string) time.Time {
	t, err := time.Parse("15:04", clock)
	if err != nil {
		panic(err)
	}
	d := p.now.AddDate(0, 0, -days)
	return time.Date(d.Year(), d.Month(), d.Day(), t.Hour(), t.Minute(), 0, 0, d.Location())
}

// sunday is the number of days to the Sunday n weeks ago (the window of the databases).
func (p *past) sunday(n int) int { return int(p.now.Weekday()) + 7*n }

func (p *past) add(at time.Time, do func() error) { p.items = append(p.items, pastItem{at, do}) }

func (p *past) event(at time.Time, severity, source, title, body string) {
	p.add(at, func() error { p.c.Event(severity, source, title, body); return nil })
}

// job stores an ended job; a few seconds at least lie between its start and its end.
func (p *past) job(at time.Time, took time.Duration, j model.Job) {
	j.HostID = p.ids[j.HostName]
	j.Created, j.Started, j.Ended = at.Unix(), at.Unix()+2, at.Add(took).Unix()+2
	if j.State == "" {
		j.State = model.JobOK
	}
	p.add(at, func() error { _, err := p.c.St.ImportJob(j); return err })
}

// upgrade is an installation of the past: the job, its event and the entries of the host's log.
// Every change is "packages separated by spaces|from|to"; from "" = newly installed.
func (p *past) upgrade(host string, at time.Time, mode, trigger string, reboot bool, changes ...string) {
	h := p.host(host)
	if h.first == nil {
		h.first = map[string]string{}
	}
	start := at.Unix() + 2
	var list []model.PkgChange
	for _, c := range changes {
		f := strings.Split(c, "|")
		for _, n := range strings.Fields(f[0]) {
			list = append(list, model.PkgChange{Name: n, From: f[1], To: f[2]})
		}
	}
	var log strings.Builder
	var names []string
	for i, c := range list {
		names = append(names, c.Name)
		ts := start + 9 + int64(i)*2
		from, action := c.From, "upgrade"
		if from == "" {
			from, action = "-", "install"
			fmt.Fprintf(&log, "Neues Paket %s (%s) wird installiert …\n", c.Name, c.To)
		} else {
			fmt.Fprintf(&log, "Vorbereitung zum Entpacken von %s (%s) über (%s) …\n", c.Name, c.To, c.From)
		}
		switch h.pm {
		case "apt":
			h.changes = append(h.changes, fmt.Sprintf("chg\t%d\t%s\t%s\tamd64\t%s\t%s", ts, action, c.Name, from, c.To))
		case "dnf":
			h.changes = append(h.changes, fmt.Sprintf("chg\t%d\tset\t%s\tx86_64\t-\t%s", ts, c.Name, c.To))
		}
		if _, ok := h.first[c.Name]; !ok {
			h.first[c.Name] = c.From
		}
	}
	took := time.Duration(20+6*len(list)) * time.Second
	if h.pm == "apt" {
		h.runs = append(h.runs, fmt.Sprintf("run\t%d\t%d\t-\tapt-get -q -y --no-remove -o DPkg::Lock::Timeout=600 -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold install --only-upgrade", start+5, at.Add(took).Unix()))
	}
	p.upgraded[p.ids[host]] = max(p.upgraded[p.ids[host]], at.Add(took).Unix())
	n := "Pakete"
	if len(list) == 1 {
		n = "Paket"
	}
	summary := fmt.Sprintf("%d %s aktualisiert", len(list), n)
	if reboot {
		summary += " · Neustart erforderlich"
	}
	params := model.JobParams{Mode: mode, Reboot: reboot}
	if mode == model.ModePackages {
		params.Packages = names
	}
	p.job(at, took, model.Job{HostName: host, Kind: model.JobUpgrade, Params: params, Trigger: trigger, Summary: summary, Changes: list,
		Output: "Paketlisten werden aktualisiert …\nInstalliere: " + strings.Join(names, " ") + "\n" + log.String() + "Trigger für man-db werden verarbeitet …\n"})
	p.event(at.Add(took), "info", host, "Updates installiert", summary+" ("+trigger+")")
	if reboot {
		p.reboot(host, at.Add(took+5*time.Second), trigger)
	}
}

// reboot restarts a host; it runs since then.
func (p *past) reboot(host string, at time.Time, trigger string) {
	p.job(at, 4*time.Second, model.Job{HostName: host, Kind: model.JobReboot, Params: model.JobParams{Guard: true}, Trigger: trigger,
		Summary: "Neustart ausgelöst", Output: "Neustart in 5 Sekunden (systemctl reboot).\n"})
	p.event(at.Add(4*time.Second), "info", host, "Neustart ausgelöst", "Auslöser: "+trigger)
	p.host(host).uptime = int64(p.now.Sub(at.Add(50 * time.Second)).Seconds())
}

// scans: the regular checks of the last one and a half days. Where a policy installs every night,
// today's updates appeared with the latest check.
func (p *past) scans() {
	names := make([]string, 0, len(p.ids))
	for n := range p.ids {
		names = append(names, n)
	}
	slices.Sort(names)
	for i, n := range names {
		h := p.host(n)
		all, sec := len(h.upgradable), 0
		for _, u := range h.upgradable {
			if u.security {
				sec++
			}
		}
		before, beforeSec := all, sec
		switch h.group {
		case "Webserver", "Windows":
			before, beforeSec = all-sec, 0
		case "Hypervisoren":
			before, beforeSec = 0, 0
		}
		for k := 6; k >= 1; k-- {
			at := p.now.Add(-time.Duration(k)*6*time.Hour + time.Duration(i*4)*time.Second)
			a, s := before, beforeSec
			if k == 1 {
				a, s = all, sec
			}
			text := scanText(a, s)
			p.job(at, 3*time.Second, model.Job{HostName: n, Kind: model.JobScan, Trigger: "Zeitplan", Summary: text,
				Output: "Paketlisten werden gelesen… Fertig\n"})
			if k == 1 && sec > beforeSec {
				p.event(at.Add(3*time.Second), "warning", n, "Neue Sicherheitsupdates", text)
			}
		}
	}
}

// scanText is the summary of a scan (core.updatesSummary).
func scanText(n, sec int) string {
	s := fmt.Sprintf("%d Updates", n)
	switch {
	case n == 0:
		return "Aktuell – keine Updates"
	case n == 1:
		s = "1 Update"
	}
	if sec > 0 {
		s += fmt.Sprintf(", davon %d Sicherheit", sec)
	}
	return s
}

// write makes up the past and stores it.
func (p *past) write() error {
	const (
		web, db, hyp, win = "Richtlinie „Webserver“", "Richtlinie „Datenbanken“", "Richtlinie „Hypervisoren“", "Richtlinie „Windows“"
		security, all     = model.ModeSecurity, model.ModeAll
	)
	p.host("db01").age = 130
	p.host("legacy01").age = 380
	p.host("pbs01").age = 90

	p.upgrade("web01", p.on(52, "03:01"), security, web, false, "curl libcurl4|7.88.1-10+deb12u4|7.88.1-10+deb12u5")
	p.upgrade("web01", p.on(40, "03:02"), security, web, true, "linux-image-6.1.0-18-amd64||6.1.76-1", "linux-image-amd64|6.1.69-1|6.1.76-1", "libc6|2.36-9+deb12u3|2.36-9+deb12u4")
	p.upgrade("web01", p.on(26, "03:01"), security, web, false, "openssl libssl3|3.0.11-1~deb12u1|3.0.11-1~deb12u2")
	p.upgrade("web01", p.on(17, "03:01"), security, web, false, "openssh-server|1:9.2p1-2+deb12u1|1:9.2p1-2+deb12u2")
	p.upgrade("web01", p.on(8, "03:02"), security, web, false, "php8.2-fpm php8.2-common php8.2-cli php8.2-mysql|8.2.18-1~deb12u1|8.2.20-1~deb12u1")
	p.upgrade("web01", p.on(5, "16:20"), model.ModePackages, demoBy, false, "mariadb-server mariadb-server-core|1:10.11.4-1~deb12u1|1:10.11.6-0+deb12u1")

	p.upgrade("web02", p.on(47, "03:01"), security, web, false, "openssl libssl3|3.0.2-0ubuntu1.14|3.0.2-0ubuntu1.15", "sudo|1.9.9-1ubuntu2.3|1.9.9-1ubuntu2.4")
	p.upgrade("web02", p.on(33, "03:01"), security, web, false, "apache2 apache2-bin|2.4.52-1ubuntu4.8|2.4.52-1ubuntu4.9")
	p.upgrade("web02", p.on(20, "03:02"), security, web, false, "php8.1-common php8.1-cli libapache2-mod-php8.1|8.1.2-1ubuntu2.17|8.1.2-1ubuntu2.18", "python3.10|3.10.12-1~22.04.4|3.10.12-1~22.04.5")
	p.upgrade("web02", p.on(14, "15:40"), model.ModePackages, demoBy, false, "mysql-server-8.0 mysql-server|8.0.37-0ubuntu0.22.04.3|8.0.39-0ubuntu0.22.04.1")
	p.upgrade("web02", p.on(10, "03:02"), security, web, true, "linux-image-5.15.0-119-generic||5.15.0-119.129", "openssh-server|1:8.9p1-3ubuntu0.7|1:8.9p1-3ubuntu0.10")

	p.upgrade("db01", p.on(p.sunday(7), "04:01"), all, db, false, "sudo|1.9.5p2-9.el9|1.9.5p2-10.el9_3", "openssh-server|8.7p1-34.el9_3.3|8.7p1-38.el9")
	p.upgrade("db01", p.on(p.sunday(4), "04:01"), all, db, false, "postgresql-server postgresql|13.13-1.el9_3|13.14-1.el9_3")
	p.upgrade("db01", p.on(p.sunday(1), "04:01"), all, db, false, "python3|3.9.18-1.el9_3|3.9.18-3.el9_4.3", "openssl openssl-libs|1:3.0.7-25.el9_3|1:3.0.7-27.el9", "redis|6.2.7-1.el9_0|6.2.7-1.el9")

	p.upgrade("legacy01", p.on(44, "10:15"), model.ModePackages, demoBy, false, "openssh-server|1:7.9p1-10+deb10u3|1:7.9p1-10+deb10u4")

	p.upgrade("mail01", p.on(31, "03:01"), security, web, false, "openssh-server|1:9.6p1-3ubuntu13.4|1:9.6p1-3ubuntu13.5")
	broken := "Download fehlgeschlagen: mirror.muster.example ist nicht erreichbar"
	p.job(p.on(19, "03:01"), 4*time.Minute, model.Job{HostName: "mail01", Kind: model.JobUpgrade, Params: model.JobParams{Mode: security}, Trigger: web,
		State: model.JobFailed, Exit: 100, Summary: broken,
		Output: "Paketlisten werden aktualisiert …\nInstalliere: libssl3t64 python3.12\nE: Fehlschlag beim Holen von http://mirror.muster.example/ubuntu/pool/main/o/openssl/libssl3t64_3.0.13-0ubuntu3.4_amd64.deb  Verbindung nicht möglich\nNeuer Versuch in 2 Minuten (2 von 3) …\nNeuer Versuch in 2 Minuten (3 von 3) …\nE: Einige Archive konnten nicht heruntergeladen werden\n"})
	p.event(p.on(19, "03:05"), "critical", "mail01", "Update-Installation fehlgeschlagen", broken)
	p.upgrade("mail01", p.on(18, "03:01"), security, web, false, "libssl3t64|3.0.13-0ubuntu3.1|3.0.13-0ubuntu3.4", "python3.12|3.12.3-1ubuntu0.1|3.12.3-1ubuntu0.2")
	p.upgrade("mail01", p.on(7, "03:02"), security, web, true, "linux-image-6.8.0-48-generic||6.8.0-48.48", "libc6|2.39-0ubuntu8.2|2.39-0ubuntu8.3")

	proxmox := []string{"pve-manager|8.2.4|8.2.7", "proxmox-kernel-6.8.12-2-pve-signed||6.8.12-2", "libssl3|3.0.14-1~deb12u2|3.0.15-1~deb12u1"}
	p.upgrade("pve02", p.on(31, "02:01"), all, hyp, true, proxmox...)
	p.event(p.on(31, "02:04"), "warning", "pve01", "Neustart zurückgestellt", "Knoten pve02 des Clusters startet gerade neu.")
	p.upgrade("pve01", p.on(30, "02:01"), all, hyp, true, proxmox...)
	p.upgrade("pbs01", p.on(60, "02:01"), all, hyp, true, "proxmox-backup-server|3.2.6-1|3.2.7-1", "proxmox-kernel-6.8.12-2-pve-signed||6.8.12-2")
	p.upgrade("pvesolo", p.on(45, "19:10"), all, demoBy, true, proxmox...)
	p.plan(p.on(45, "20:00"), proxmox)

	for i, n := range []string{"win-pc01", "win-srv01"} {
		at := p.on(6, "12:31").Add(time.Duration(i) * time.Minute)
		p.upgrade(n, at, security, win, true, "KB5045934||installiert")
		h := p.host(n)
		h.changes = append(h.changes, fmt.Sprintf("chg\t%d\tinstall\tKB5045934\t-\t-\t-\tPK95 Patch\tKumulatives Update für .NET Framework 3.5 und 4.8.1 (KB5045934)", at.Unix()+30))
	}

	// applications, containers, services
	p.job(p.on(16, "11:05"), 41*time.Second, model.Job{HostName: "web01", Kind: model.JobApp, Trigger: demoBy, Summary: "1 Anwendung aktualisiert",
		Params:  model.JobParams{Action: model.AppAll, Targets: []string{"wordpress:/var/www/shop.muster.example"}},
		Changes: []model.PkgChange{{Name: "wordpress:/var/www/shop.muster.example", From: "7.1.4", To: "7.1.5"}},
		Output:  "wordpress:/var/www/shop.muster.example: WordPress aktualisieren …\n"})
	p.job(p.on(12, "09:30"), 25*time.Second, model.Job{HostName: "web02", Kind: model.JobDocker, Trigger: demoBy, Summary: "1 Container aktualisiert",
		Params: model.JobParams{Targets: []string{"proxy/nginx"}}, Output: "proxy/nginx: neues Image laden …\nproxy/nginx: Container neu erstellen …\n"})
	p.job(p.on(8, "08:15"), 3*time.Second, model.Job{HostName: "web01", Kind: model.JobRestart, Trigger: demoBy, Summary: "1 Dienst neu gestartet",
		Params: model.JobParams{Units: []string{"php8.2-fpm.service"}}, Output: "Neu gestartet: php8.2-fpm.service\n"})
	gone := "Verbindung zu mail01.muster.example:22 fehlgeschlagen: connection timed out"
	p.job(p.on(3, "22:10"), 30*time.Second, model.Job{HostName: "mail01", Kind: model.JobScan, Trigger: "Zeitplan", State: model.JobFailed, Summary: gone})
	p.event(p.on(3, "22:11"), "critical", "mail01", "Prüfung fehlgeschlagen", gone)
	p.event(p.on(63, "09:40"), "critical", "legacy01", "Support beendet: Betriebssystem", "Seit 2022-09-10 gibt es keine Sicherheitsupdates mehr.")
	p.scans()

	// what somebody set up: a blocked update, a freeze period, notifications
	p.add(p.on(13, "14:05"), func() error {
		return saved(p.c.SaveBlock(model.Block{Pattern: "postgresql*", Version: "13.16", Scope: model.BlockHost, Target: p.ids["db01"],
			Reason: "Die Warenwirtschaft ist für 13.16 noch nicht freigegeben."}, demoBy))
	})
	p.add(p.on(9, "11:20"), func() error {
		from := time.Date(p.now.Year(), 12, 23, 12, 0, 0, 0, p.now.Location())
		if p.now.After(from.AddDate(0, 0, -2)) {
			from = from.AddDate(1, 0, 0)
		}
		return saved(p.c.SaveFreeze(model.Freeze{From: from.Format("2006-01-02"), To: from.AddDate(0, 0, 11).Format("2006-01-02"), Scope: model.BlockAll,
			Reason: "Jahreswechsel"}, demoBy))
	})
	p.add(p.on(62, "10:00"), func() error {
		n := core.NotifySettings{Settings: notify.Defaults(), Digest: "weekly", DigestHour: 7, Report: true}
		n.MailEnabled, n.SMTPHost, n.MailFrom, n.MailTo = true, "mail.muster.example", "patch@muster.example", "it@muster.example"
		errs, err := p.c.SaveNotify(n)
		return saved(n, errs, err)
	})

	slices.SortStableFunc(p.items, func(a, b pastItem) int { return a.at.Compare(b.at) })
	for _, it := range p.items {
		p.c.SetNow(func() time.Time { return it.at })
		if err := it.do(); err != nil {
			return err
		}
	}
	return nil
}

func saved[T any](_ T, errs map[string]string, err error) error {
	if err == nil && len(errs) > 0 {
		err = fmt.Errorf("%v", errs)
	}
	return err
}

// plan is the finished patch plan of the Ceph cluster, with the jobs of its nodes.
func (p *past) plan(at time.Time, packages []string) {
	const title = "Cluster „ceph-prod“"
	pl := core.Plan{ID: core.NewID(), Key: "ceph-prod", Title: title, Mode: core.PlanInPlace, Ceph: true, State: core.PlanDone, Created: at.Unix(), By: demoBy}
	log := func(t time.Time, node, text string) {
		pl.Log = append(pl.Log, core.PlanLog{Time: t.Unix(), Node: node, Level: "info", Text: text})
	}
	names := []string{"ceph01", "ceph02", "ceph03"}
	log(at, "", "Patchplan gestartet von "+demoBy+" – ohne Verschieben: "+strings.Join(names, " → "))
	t := at
	for _, n := range names {
		log(t, n, "Installiere die Updates")
		p.upgrade(n, t.Add(20*time.Second), model.ModeAll, "Patchplan "+title, true, packages...)
		log(t.Add(time.Minute), n, fmt.Sprintf("%d Pakete aktualisiert · Neustart erforderlich", len(packages)))
		log(t.Add(70*time.Second), n, "Starte den Knoten neu")
		log(t.Add(4*time.Minute), n, "Wieder da nach 2m50s")
		log(t.Add(5*time.Minute), n, "Knoten fertig: 3 Pakete aktualisiert · neu gestartet")
		pl.Nodes = append(pl.Nodes, core.PlanNode{HostID: p.ids[n], Name: n, Node: n, Step: "done", State: "done", Result: "3 Pakete aktualisiert · neu gestartet"})
		t = t.Add(6 * time.Minute)
	}
	log(t, "", "Patchplan abgeschlossen")
	pl.Current, pl.Ended = len(names)-1, t.Unix()
	p.event(t, "info", title, "Patchplan abgeschlossen", strings.Join(names, " → "))
	p.add(t, func() error { return p.c.St.Put("pveplan", pl.ID, pl) })
}
