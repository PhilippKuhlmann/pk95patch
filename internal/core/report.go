package core

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"pk95patch/internal/model"
	"pk95patch/internal/notify"
	"pk95patch/internal/report"
	"pk95patch/internal/vuln"
)

var monthsDE = [...]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}

// MonthRange returns the month "2026-11" (empty = the current one) as [from, to) in the
// server's time zone; for the running month "to" is now.
func (c *Core) MonthRange(month string) (time.Time, time.Time, string, error) {
	now := c.now()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	if month != "" {
		t, err := time.ParseInLocation("2006-01", month, now.Location())
		if err != nil || t.After(now) || t.Year() < 2000 {
			return time.Time{}, time.Time{}, "", fmt.Errorf("ungültiger Monat %q", month)
		}
		from = t
	}
	to := from.AddDate(0, 1, 0)
	if to.After(now) {
		to = now.Add(time.Second) // the running month: up to now, inclusive
	}
	return from, to, fmt.Sprintf("Patch-Bericht %s %d", monthsDE[from.Month()-1], from.Year()), nil
}

// ReportData collects the patch report: the state now and what happened in [from, to); with a
// site only of the clients there.
func (c *Core) ReportData(title string, from, to time.Time, site ...string) report.Data {
	rows := c.Rows()
	only := map[string]bool{}
	if len(site) > 0 && site[0] != "" {
		rows = slices.DeleteFunc(rows, func(r HostRow) bool { return !strings.EqualFold(r.Site, site[0]) })
		for _, r := range rows {
			only[r.ID] = true
		}
		title += " – " + site[0]
	}
	o := c.overviewOf(rows)
	t := o.Totals
	r := report.Data{Title: title, Instance: c.InstanceName(), From: from, To: to, Created: c.now(), Version: c.Opt.Version,
		Hosts: t.Hosts, HostsOK: t.OK, SecHosts: t.Security, SecPkgs: t.SecPkgs, RebootHosts: t.Reboot, EOLHosts: t.EOL,
		Critical: t.Vulns.Critical, High: t.Vulns.High}
	jobs, err := c.St.JobsEnded(from.Unix(), to.Unix(), []string{model.JobUpgrade, model.JobReboot, model.JobRestart, model.JobRelease, model.JobDocker, model.JobApp})
	if err != nil {
		log.Printf("report: %v", err)
	}
	changes := map[string][]model.PkgChange{} // host id → changes (first "from", last "to")
	for _, j := range jobs {
		if j.State != model.JobOK && j.State != model.JobFailed || len(site) > 0 && site[0] != "" && !only[j.HostID] {
			continue
		}
		failed := j.State == model.JobFailed
		if failed {
			r.Failed++
		}
		kind := map[string]string{model.JobUpgrade: "Installation", model.JobReboot: "Neustart", model.JobRestart: "Dienste",
			model.JobRelease: "System-Upgrade", model.JobDocker: "Container", model.JobApp: "Web-Anwendung"}[j.Kind]
		switch j.Kind {
		case model.JobUpgrade, model.JobRelease:
			if !failed {
				r.Upgrades++
				r.Restarts += restartedIn(j.Summary)
			}
			r.Packages += len(j.Changes)
			list := changes[j.HostID]
			for _, ch := range j.Changes {
				if i := slices.IndexFunc(list, func(x model.PkgChange) bool { return x.Name == ch.Name }); i >= 0 {
					list[i].To = ch.To
				} else {
					list = append(list, ch)
				}
			}
			changes[j.HostID] = list
			if j.Params.Mode == model.ModeFull {
				kind = "Full-Upgrade"
			}
		case model.JobReboot:
			if !failed {
				r.Reboots++
			}
		case model.JobRestart:
			r.Restarts += restartedIn(j.Summary)
		}
		r.Jobs = append(r.Jobs, report.Job{Time: time.Unix(j.Ended, 0).In(from.Location()), Host: j.HostName, Kind: kind, Trigger: j.Trigger,
			Summary: j.Summary, Failed: failed})
	}
	stateText := map[string]string{StateOK: "Aktuell", StateUpdates: "Updates offen", StateSecurity: "Sicherheitsupdates", StateError: "Fehler",
		StateOffline: "Ohne Kontakt", StateNew: "Noch nicht geprüft", StateEOL: "Ohne Support"}
	for _, h := range o.Hosts {
		if h.Disabled {
			continue
		}
		list := changes[h.ID]
		slices.SortFunc(list, func(a, b model.PkgChange) int { return strings.Compare(a.Name, b.Name) })
		row := report.Host{Name: h.Name, OS: firstNonEmpty(h.OS, "—"), Policy: h.GroupName, State: firstNonEmpty(stateText[h.State], h.State),
			Installed: len(list), Open: h.Updates, OpenSec: h.Security, Critical: h.Vulns.Critical, High: h.Vulns.High, Unassessed: !h.Assessed, Reboot: h.Reboot, Changes: list}
		if !h.Assessed {
			r.Unassessed++
		}
		if h.LastError != "" && h.State == StateSecurity {
			row.State = stateText[StateError] // the open updates have their own column
		}
		switch h.EOL {
		case vuln.EOLEnded:
			row.Support = "abgelaufen"
		case vuln.EOLSoon:
			row.Support = "endet bald"
		}
		r.Servers = append(r.Servers, row)
		var info []string
		if h.failing() {
			info = append(info, firstNonEmpty(h.LastError, "nicht erreichbar"))
		}
		if h.Security > 0 {
			info = append(info, plural(h.Security, "Sicherheitsupdate", "Sicherheitsupdates")+" offen")
		}
		if h.Reboot {
			info = append(info, "Neustart nötig")
		} else if h.Restart > 0 {
			info = append(info, plural(h.Restart, "Dienst", "Dienste")+" neu starten")
		}
		if n := h.Vulns.Critical + h.Vulns.High; n > 0 {
			info = append(info, plural(n, "kritische/hohe Lücke", "kritische/hohe Lücken")+" behebbar")
		}
		if h.Incomplete {
			info = append(info, "Sicherheitslücken nicht vollständig abgeglichen")
		}
		if len(h.EOLItems) > 0 {
			info = append(info, "ohne Support: "+strings.Join(h.EOLItems, ", "))
		}
		if len(h.SoonItems) > 0 {
			info = append(info, "Support endet bald: "+strings.Join(h.SoonItems, ", "))
		}
		if len(info) > 0 {
			r.Attention = append(r.Attention, report.Item{Host: h.Name, Text: strings.Join(info, " · ")})
		}
	}
	slices.SortFunc(r.Servers, func(a, b report.Host) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return r
}

// restartedIn reads "3 Dienste neu gestartet" from a job summary (restartedSummary).
func restartedIn(summary string) int {
	for _, part := range strings.Split(summary, " · ") {
		var n int
		if strings.HasSuffix(part, " neu gestartet") {
			if _, err := fmt.Sscanf(part, "%d", &n); err == nil {
				return n
			}
		}
	}
	return 0
}

func reportFile(from time.Time, site string) string {
	if site != "" {
		slug := strings.Map(func(r rune) rune {
			switch {
			case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
				return r
			case r >= 'A' && r <= 'Z':
				return r + 32
			}
			return '-'
		}, strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "Ä", "ae", "Ö", "oe", "Ü", "ue", "ß", "ss").Replace(site))
		for strings.Contains(slug, "--") {
			slug = strings.ReplaceAll(slug, "--", "-")
		}
		return fmt.Sprintf("pk95patch-bericht-%s-%s.pdf", strings.Trim(slug, "-"), from.Format("2006-01"))
	}
	return fmt.Sprintf("pk95patch-bericht-%s.pdf", from.Format("2006-01"))
}

// ReportPDF renders the report of a month ("" = the current one) and its file name; with a
// site only of the clients there.
func (c *Core) ReportPDF(month, site string) ([]byte, string, error) {
	from, to, title, err := c.MonthRange(month)
	if err != nil {
		return nil, "", err
	}
	if site != "" && !slices.Contains(c.Sites(), site) {
		return nil, "", fmt.Errorf("Unbekannter Standort.")
	}
	return report.Render(c.ReportData(title, from, to, site)), reportFile(from, site), nil
}

// Sites lists the sites of the hosts (sorted, case-insensitive unique).
func (c *Core) Sites() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, h := range c.Hosts() {
		if k := strings.ToLower(h.Site); h.Site != "" && !seen[k] {
			seen[k] = true
			out = append(out, h.Site)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return out
}

// ReportMessage is the notification carrying the report of a month as PDF.
func (c *Core) ReportMessage(month string) (notify.Message, error) {
	from, to, title, err := c.MonthRange(month)
	if err != nil {
		return notify.Message{}, err
	}
	r := c.ReportData(title, from, to)
	body := fmt.Sprintf("%s aktualisiert (%s, %d fehlgeschlagen), %s. Stand jetzt: %d von %d Clients aktuell, %d mit Sicherheitsupdates. Der vollständige Bericht liegt als PDF bei.",
		plural(r.Packages, "Paket", "Pakete"), plural(r.Upgrades, "Installation", "Installationen"), r.Failed,
		plural(r.Reboots, "Neustart", "Neustarts"), r.HostsOK, r.Hosts, r.SecHosts)
	d := &notify.Details{Facts: []notify.Fact{
		{Label: "Zeitraum", Value: from.Format("02.01.2006") + " – " + to.Add(-time.Second).Format("02.01.2006")},
		{Label: "Pakete aktualisiert", Value: fmt.Sprint(r.Packages)},
		{Label: "Fehlgeschlagen", Value: fmt.Sprint(r.Failed)},
		{Label: "Offene Punkte", Value: fmt.Sprint(len(r.Attention))},
	}}
	sev := "info"
	if len(r.Attention) > 0 || r.Failed > 0 {
		sev = "warning"
	}
	m := c.message(sev, "PK95 Patch", title, body, d)
	m.Attachments = []notify.Attachment{{Name: reportFile(from, ""), ContentType: "application/pdf", Data: report.Render(r)}}
	return m, nil
}

// SendReport sends the report of a month now (all channels, whatever the minimum severity).
func (c *Core) SendReport(month string) error {
	n := c.Settings().Notify
	if !channelsOn(n.Settings) {
		return fmt.Errorf("Kein Benachrichtigungsweg eingeschaltet.")
	}
	m, err := c.ReportMessage(month)
	if err != nil {
		return err
	}
	ns := n.Settings
	ns.MinSeverity = "info"
	c.deliver(ns, m)
	return nil
}

// maybeReport sends the report of the previous month on the 1st at the digest hour, or later in the
// month when the server or the channel was not available.
func (c *Core) maybeReport() {
	n := c.Settings().Notify
	if !n.Report || !channelsOn(n.Settings) {
		return
	}
	now := c.now()
	due := time.Date(now.Year(), now.Month(), 1, n.DigestHour, 0, 0, 0, now.Location())
	if now.Before(due) || c.justStarted(now) || due.Unix() < c.reportsFrom(now).Report {
		return
	}
	month := due.AddDate(0, 0, -1).Format("2006-01")
	var last string
	var ml mailing
	_ = c.St.GetSetting("report_last", &last)
	_ = c.St.GetSetting("report_sent", &ml)
	if ml.Key != month {
		ml = mailing{Key: month}
	}
	if last == month || ml.Done {
		return
	}
	c.sendMailing("report_sent", ml, n.Settings, func() (notify.Message, error) { return c.ReportMessage(month) }, func() {}, func() {
		if err := c.St.SetSetting("report_last", month); err != nil {
			log.Printf("report: %v", err)
		}
	})
}
