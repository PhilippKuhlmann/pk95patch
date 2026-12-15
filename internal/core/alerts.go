package core

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"pk95patch/internal/model"
	"pk95patch/internal/notify"
)

// AlertKind is something PK95 Patch can notify about.
type AlertKind struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Hint    string `json:"hint,omitempty"`
	Default bool   `json:"default"`
}

// AlertKinds in display order.
var AlertKinds = []AlertKind{
	{"upgrade_failed", "Update-Installation fehlgeschlagen", "Auch Aufträge ohne Ergebnis.", true},
	{"scan_failed", "Client nicht erreichbar / Prüfung fehlgeschlagen", "Beim ersten Fehler nach einer erfolgreichen Prüfung.", true},
	{"agent_offline", "Agent ohne Kontakt (10 Minuten) und wieder erreichbar", "", true},
	{"reboot_failed", "Neustart fehlgeschlagen oder zurückgestellt", "Zurückgestellt: z. B. Proxmox-Knoten mit laufenden Gästen.", true},
	{"new_vuln", "Neue kritische Sicherheitslücke, per Update behebbar", "Nach dem Abgleich mit der Schwachstellen-Datenbank.", true},
	{"eol", "Support-Ende erreicht oder in Sicht (180 Tage)", "Betriebssystem und wichtige Pakete.", true},
	{"hostkey", "SSH-Host-Schlüssel geändert", "", true},
	{"agent_refused", "Anmeldung als vorhandener Client abgelehnt", "Ein Agent wollte sich mit dem Anmeldeschlüssel als bereits angemeldeter Client anmelden.", true},
	{"job_expired", "Auftrag nicht ausgeführt (Frist verstrichen)", "Z. B. Agent im Wartungsfenster offline.", true},
	{"server_update", "Neue Version von PK95 Patch", "Auch wenn das Update von PK95 Patch fehlschlägt.", true},
	{"upgrade_ok", "Updates installiert", "Jede erfolgreiche Installation – bei vielen Clients lieber den Bericht nutzen.", false},
	{"reboot_ok", "Neustart ausgeführt", "", false},
	{"new_security", "Neue Sicherheitsupdates verfügbar", "", false},
	{"agent", "Neuer Client, Agent-Aktualisierung fehlgeschlagen", "", false},
}

// NotifySettings are the channels (notify.Settings), the wanted kinds and the report.
type NotifySettings struct {
	notify.Settings
	Kinds      map[string]bool `json:"kinds"`       // missing keys: the kind's default
	Digest     string          `json:"digest"`      // off, daily, weekly (Mondays)
	DigestHour int             `json:"digest_hour"` // 0–23, time zone of the server
	// Report: the patch report of the previous month as PDF, on the 1st at DigestHour.
	Report bool `json:"report"`
}

// Wants reports whether a kind is switched on.
func (n NotifySettings) Wants(kind string) bool {
	if v, ok := n.Kinds[kind]; ok {
		return v
	}
	for _, k := range AlertKinds {
		if k.Key == kind {
			return k.Default
		}
	}
	return false
}

func channelsOn(s notify.Settings) bool { return s.MailEnabled || s.HookEnabled || s.TelegramEnabled }

// alerter batches notifications: everything within flushEvery goes out as one message.
type alerter struct {
	mu     sync.Mutex
	queue  []notify.Message
	failed atomic.Bool
	wg     sync.WaitGroup
}

const (
	flushEvery    = 30 * time.Second
	notifyTimeout = 60 * time.Second
)

// Alert writes an event and, when its kind is wanted and a channel is on, queues a
// notification.
func (c *Core) Alert(kind, severity, source, title, body string) {
	c.Event(severity, source, title, body)
	n := c.Settings().Notify
	if !channelsOn(n.Settings) || !n.Wants(kind) {
		return
	}
	m := c.message(severity, source, title, body, nil)
	c.alerts.mu.Lock()
	c.alerts.queue = append(c.alerts.queue, m)
	c.alerts.mu.Unlock()
}

func (c *Core) message(severity, source, title, body string, d *notify.Details) notify.Message {
	host := c.InstanceName()
	if host == "" {
		host, _ = os.Hostname()
	}
	return notify.Message{Severity: severity, Source: source, Title: title, Body: body, Details: d,
		Host: host, URL: c.PublicURL(), Version: c.Opt.Version, Time: c.now()}
}

var sevRank = map[string]int{"info": 0, "warning": 1, "critical": 2}

// flushAlerts sends the queued notifications: one as it is, several combined into one.
func (c *Core) flushAlerts() {
	c.alerts.mu.Lock()
	q := c.alerts.queue
	c.alerts.queue = nil
	c.alerts.mu.Unlock()
	if len(q) == 0 {
		return
	}
	m := q[0]
	if len(q) > 1 {
		m = c.combine(q)
	}
	c.deliver(c.Settings().Notify.Settings, m)
}

// combine turns several notifications into one with a table of them.
func (c *Core) combine(q []notify.Message) notify.Message {
	worst := "info"
	d := &notify.Details{RowsTitle: "Meldungen", CountWords: [3]string{"Info", "Warnung", "kritisch"}}
	hosts := map[string]bool{}
	for _, m := range q {
		if sevRank[m.Severity] > sevRank[worst] {
			worst = m.Severity
		}
		hosts[m.Source] = true
		d.Rows = append(d.Rows, notify.Row{ID: m.Source, Name: m.Title, Status: (&notify.Details{}).StatusOf(m.Severity),
			Time: m.Time.Unix(), Info: clipStr(m.Body, 300)})
	}
	title := fmt.Sprintf("%d Meldungen", len(q))
	if len(hosts) > 1 {
		title += fmt.Sprintf(" von %d Clients", len(hosts))
	} else {
		title += " – " + q[0].Source
	}
	var lines []string
	for _, m := range q {
		lines = append(lines, "• "+m.Source+": "+m.Title)
	}
	return c.message(worst, "PK95 Patch", title, strings.Join(lines, "\n"), d)
}

// Send delivers m over the channels of ns. Every notification goes this way: the public demo
// sends none.
func (c *Core) Send(ctx context.Context, ns notify.Settings, m notify.Message) error {
	if c.Opt.Public {
		return nil
	}
	return notify.Send(ctx, ns, m)
}

// deliver sends m in the background. The first failure becomes an event (not notified, it
// would fail too); further ones are only logged until a delivery succeeds again.
func (c *Core) deliver(ns notify.Settings, m notify.Message) {
	c.alerts.wg.Add(1)
	go func() {
		defer c.alerts.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
		defer cancel()
		err := c.Send(ctx, ns, m)
		if err == nil {
			c.alerts.failed.Store(false)
			return
		}
		log.Printf("notify: %v", err)
		if c.alerts.failed.CompareAndSwap(false, true) {
			c.Event("warning", "Benachrichtigung", "Benachrichtigung fehlgeschlagen", err.Error())
		}
	}()
}

// alertLoop flushes the queue and sends the report until ctx is done.
func (c *Core) alertLoop(ctx context.Context) {
	t := time.NewTicker(flushEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			c.flushAlerts()
			c.alerts.wg.Wait()
			return
		case <-t.C:
			c.flushAlerts()
			c.maybeDigest()
			c.maybeReport()
		}
	}
}

// ---- settings ----

// SaveNotify validates and stores the notification settings. Empty secrets keep the stored ones.
func (c *Core) SaveNotify(n NotifySettings) (map[string]string, error) {
	errs := map[string]string{}
	old := c.Settings().Notify
	n.Settings = cleanNotify(n.Settings, old.Settings, errs)
	switch n.Digest {
	case "", "off":
		n.Digest = "off"
	case "daily", "weekly":
	default:
		errs["digest"] = "Ungültige Auswahl."
	}
	if n.DigestHour < 0 || n.DigestHour > 23 {
		errs["digest_hour"] = "Stunde zwischen 0 und 23."
	}
	kinds := map[string]bool{}
	for _, k := range AlertKinds {
		if v, ok := n.Kinds[k.Key]; ok {
			kinds[k.Key] = v
		}
	}
	n.Kinds = kinds
	if len(errs) > 0 {
		return errs, nil
	}
	n.MinSeverity = "info" // the kinds decide
	c.mu.Lock()
	c.settings.Notify = n
	s := c.settings
	c.mu.Unlock()
	return nil, c.St.SetSetting("settings", s)
}

func cleanNotify(n, old notify.Settings, errs map[string]string) notify.Settings {
	n.SMTPHost, n.SMTPUser = strings.TrimSpace(n.SMTPHost), strings.TrimSpace(n.SMTPUser)
	n.MailFrom, n.MailTo = strings.TrimSpace(n.MailFrom), strings.TrimSpace(n.MailTo)
	n.HookURL, n.TelegramChat = strings.TrimSpace(n.HookURL), strings.TrimSpace(n.TelegramChat)
	if n.SMTPPort == 0 {
		n.SMTPPort = 587
	}
	if n.SMTPPort < 1 || n.SMTPPort > 65535 {
		errs["smtp_port"] = "Port zwischen 1 und 65535."
	}
	if n.SMTPSec == "" {
		n.SMTPSec = "starttls"
	}
	if !slices.Contains([]string{"starttls", "tls", "none"}, n.SMTPSec) {
		errs["smtp_security"] = "Ungültige Verschlüsselung."
	}
	if n.MailEnabled {
		if n.SMTPHost == "" {
			errs["smtp_host"] = "SMTP-Server angeben."
		}
		if n.MailFrom == "" {
			errs["mail_from"] = "Absender angeben."
		}
		if len(notify.Recipients(n.MailTo)) == 0 {
			errs["mail_to"] = "Mindestens einen Empfänger angeben."
		}
	}
	if n.HookKind == "" {
		n.HookKind = "ntfy"
	}
	if !slices.Contains([]string{"ntfy", "gotify", "json"}, n.HookKind) {
		errs["hook_kind"] = "Ungültige Art."
	}
	if n.HookEnabled {
		if u, err := url.Parse(n.HookURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs["hook_url"] = "Adresse mit http:// oder https:// angeben."
		}
	}
	// an empty secret means "unchanged" – but only for the same destination: the stored password
	// or token must never go to a server the request names anew
	if n.SMTPPass == "" && old.SMTPPass != "" {
		if strings.EqualFold(strings.TrimSpace(n.SMTPHost), strings.TrimSpace(old.SMTPHost)) && n.SMTPPort == old.SMTPPort &&
			n.SMTPSec == old.SMTPSec && n.SMTPUser == old.SMTPUser {
			n.SMTPPass = old.SMTPPass
		} else if n.SMTPUser != "" {
			errs["smtp_password"] = "Server oder Benutzer geändert – Passwort neu eingeben."
		}
	}
	if n.HookToken == "" && old.HookToken != "" {
		if strings.TrimSpace(n.HookURL) == strings.TrimSpace(old.HookURL) && n.HookKind == old.HookKind {
			n.HookToken = old.HookToken
		} else if n.HookEnabled {
			errs["hook_token"] = "Adresse oder Art geändert – Token neu eingeben."
		}
	}
	if n.TelegramToken == "" {
		n.TelegramToken = old.TelegramToken
	}
	if n.TelegramEnabled {
		if !notify.ValidTelegramToken(n.TelegramToken) {
			errs["telegram_token"] = "Bot-Token im Format 123456:ABC… angeben."
		}
		if !notify.ValidTelegramChat(n.TelegramChat) {
			errs["telegram_chat"] = "Chat-ID (Zahl) oder @Kanal angeben."
		}
	}
	return n
}

// TestNotify sends a test message with unsaved channel settings (empty secrets: the stored ones).
func (c *Core) TestNotify(ctx context.Context, s notify.Settings) error {
	errs := map[string]string{}
	s = cleanNotify(s, c.Settings().Notify.Settings, errs)
	if len(errs) > 0 {
		for _, v := range errs {
			return errors.New(v)
		}
	}
	if !channelsOn(s) {
		return errors.New("Kein Benachrichtigungsweg eingeschaltet.")
	}
	return c.Send(ctx, s, c.message("info", "PK95 Patch", "Testnachricht",
		"Diese Testnachricht bestätigt, dass die Benachrichtigungen von PK95 Patch ankommen.", nil))
}

// ---- agents offline ----

// checkOffline notifies when an agent stops polling and when it is back (tick).
func (c *Core) checkOffline(h model.Host, st HostState, now time.Time) {
	if h.Transport != model.TransportAgent || h.Disabled {
		return
	}
	seen := c.lastSeen(h)
	off := seen > 0 && now.Unix()-seen > 600
	switch {
	case off && !st.OfflineAlerted:
		c.updateState(h.ID, func(s *HostState) { s.OfflineAlerted = true })
		c.Alert("agent_offline", "critical", h.Name, "Agent ohne Kontakt",
			"Letzter Kontakt "+time.Unix(seen, 0).Format("02.01.2006 15:04")+". Läuft der Client und der Dienst pk95patch-agent?")
	case !off && st.OfflineAlerted:
		c.updateState(h.ID, func(s *HostState) { s.OfflineAlerted = false })
		c.Alert("agent_offline", "info", h.Name, "Agent wieder erreichbar", "")
	}
}

// ---- report ----

// maybeDigest sends the daily or weekly report once at its hour.
func (c *Core) maybeDigest() {
	n := c.Settings().Notify
	if n.Digest != "daily" && n.Digest != "weekly" || !channelsOn(n.Settings) {
		return
	}
	now := c.now()
	if now.Hour() != n.DigestHour || (n.Digest == "weekly" && now.Weekday() != time.Monday) {
		return
	}
	var last int64
	_ = c.St.GetSetting("digest_last", &last)
	if last > 0 && now.Sub(time.Unix(last, 0)) < 20*time.Hour {
		return
	}
	if err := c.St.SetSetting("digest_last", now.Unix()); err != nil {
		log.Printf("digest: %v", err)
		return
	}
	days := 1
	if n.Digest == "weekly" {
		days = 7
	}
	c.deliver(n.Settings, c.Digest(days))
}

// Digest builds the report over the last days: what needs attention and what was done.
func (c *Core) Digest(days int) notify.Message {
	o := c.Overview()
	t := o.Totals
	since := c.now().Add(-time.Duration(days) * 24 * time.Hour).Unix()
	jobs, _ := c.St.JobsCreated(since, c.now().Unix()+1, []string{model.JobUpgrade, model.JobReboot})
	var okN, failN, pkgs, reboots int
	for _, j := range jobs {
		switch {
		case j.State == model.JobFailed:
			failN++
		case j.State == model.JobOK && j.Kind == model.JobUpgrade:
			okN++
			pkgs += len(j.Changes)
		case j.State == model.JobOK && j.Kind == model.JobReboot:
			reboots++
		}
	}
	period := "24 Stunden"
	word := "Tagesbericht"
	if days > 1 {
		period, word = fmt.Sprintf("%d Tage", days), "Wochenbericht"
	}
	d := &notify.Details{RowsTitle: "Clients mit Handlungsbedarf", CountWords: [3]string{"in Ordnung", "Handlungsbedarf", "Fehler"},
		Facts: []notify.Fact{
			{Label: "Clients", Value: fmt.Sprint(t.Hosts)},
			{Label: "Mit Sicherheitsupdates", Value: fmt.Sprintf("%d (%d Pakete)", t.Security, t.SecPkgs)},
			{Label: "Neustart erforderlich", Value: fmt.Sprint(t.Reboot)},
			{Label: "Kritische/hohe Lücken, behebbar", Value: fmt.Sprint(t.Vulns.Critical + t.Vulns.High)},
			{Label: "Ohne Support", Value: fmt.Sprint(t.EOL)},
			{Label: "Fehler / offline", Value: fmt.Sprint(t.Errors)},
			{Label: "Installationen (" + period + ")", Value: fmt.Sprintf("%d erfolgreich, %d fehlgeschlagen, %d Pakete, %d Neustarts", okN, failN, pkgs, reboots)},
		}, Link: "/hosts"}
	status := "ok"
	for _, h := range o.Hosts {
		if h.Disabled {
			continue
		}
		var info []string
		st := "ok"
		switch h.State {
		case StateError, StateOffline:
			st = "error"
			info = append(info, firstNonEmpty(h.LastError, "nicht erreichbar"))
		case StateEOL:
			st = "error"
			info = append(info, "Betriebssystem ohne Support")
		}
		if h.Security > 0 {
			st = worse(st, "warning")
			info = append(info, fmt.Sprintf("%d Sicherheitsupdates", h.Security))
		}
		if h.Reboot {
			st = worse(st, "warning")
			info = append(info, "Neustart nötig")
		}
		if n := h.Vulns.Critical + h.Vulns.High; n > 0 {
			st = worse(st, "warning")
			info = append(info, fmt.Sprintf("%d krit./hohe Lücken behebbar", n))
		}
		if len(info) == 0 {
			continue
		}
		status = worse(status, st)
		d.Rows = append(d.Rows, notify.Row{ID: h.Name, Name: h.OS, Status: st, Info: strings.Join(info, " · ")})
	}
	d.Status = status
	title := word + ": alles aktuell"
	if len(d.Rows) > 0 {
		title = fmt.Sprintf("%s: %s mit Handlungsbedarf", word, plural(len(d.Rows), "Client", "Clients"))
	}
	body := fmt.Sprintf("%d Clients, %d mit Sicherheitsupdates, %d Neustart nötig, %d Fehler/offline. Letzte %s: %d Installationen erfolgreich, %d fehlgeschlagen.",
		t.Hosts, t.Security, t.Reboot, t.Errors, period, okN, failN)
	sev := map[string]string{"ok": "info", "warning": "warning", "error": "critical"}[status]
	return c.message(sev, "PK95 Patch", title, body, d)
}

func worse(a, b string) string {
	r := map[string]int{"ok": 0, "warning": 1, "error": 2}
	if r[b] > r[a] {
		return b
	}
	return a
}

// FlushAlerts sends the queued notifications now and waits for the delivery (tests, shutdown).
func (c *Core) FlushAlerts() {
	c.flushAlerts()
	c.alerts.wg.Wait()
}
