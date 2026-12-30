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
	{"agent_offline", "Agent ohne Kontakt und wieder erreichbar", "Nach welcher Zeit, steht unter Einstellungen → Allgemein.", true},
	{"reboot_failed", "Neustart fehlgeschlagen oder zurückgestellt", "Zurückgestellt: z. B. Proxmox-Knoten mit laufenden Gästen.", true},
	{"new_vuln", "Neue kritische Sicherheitslücke, per Update behebbar", "Nach dem Abgleich mit der Schwachstellen-Datenbank.", true},
	{"eol", "Support-Ende erreicht oder in Sicht (180 Tage)", "Betriebssystem und wichtige Pakete.", true},
	{"hostkey", "SSH-Host-Schlüssel geändert", "", true},
	{"agent_refused", "Anmeldung als vorhandener Client abgelehnt", "Ein Agent wollte sich mit dem Anmeldeschlüssel als bereits angemeldeter Client anmelden.", true},
	{"job_expired", "Auftrag nicht ausgeführt (Frist verstrichen)", "Verpasst ein Client nur sein Wartungsfenster, kommt keine Meldung: Er ist im nächsten dran.", true},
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

// channels lists the channels that are on, by their names in notify.Only.
func channels(s notify.Settings) []string {
	var out []string
	for _, ch := range []struct {
		name string
		on   bool
	}{{"mail", s.MailEnabled}, {"telegram", s.TelegramEnabled}, {"hook", s.HookEnabled}} {
		if ch.on {
			out = append(out, ch.name)
		}
	}
	return out
}

var channelLabel = map[string]string{"mail": "E-Mail", "telegram": "Telegram", "hook": "Webhook"}

// alerter batches notifications: everything within flushEvery goes out as one message.
type alerter struct {
	mu    sync.Mutex
	queue []notify.Message
	out   map[string]*outbound // per channel
	// mailed: scheduled reports that went out ("name|key|channel"), also when the note in the
	// database failed – never send one every 30 seconds
	mailed  map[string]bool
	started int64 // first check for silent agents (unix), see justStarted
	wg      sync.WaitGroup
}

// outbound is one channel: what waits for it and when it may be tried again after a failure.
type outbound struct {
	wait  []notify.Message
	fails int
	next  time.Time
	busy  bool
}

const (
	flushEvery    = 30 * time.Second
	notifyTimeout = 60 * time.Second
	// notifications that cannot be delivered are given up after keepWaiting or beyond maxWaiting
	// per channel (the events stay in the log)
	keepWaiting = 24 * time.Hour
	maxWaiting  = 200
)

// retryAfter is the pause of a channel after its n-th failure in a row: 1, 5, 15, then 30
// minutes; after about a day without success 6 hours (a wrong password must not lock an account).
func retryAfter(n int) time.Duration {
	switch {
	case n <= 1:
		return time.Minute
	case n == 2:
		return 5 * time.Minute
	case n == 3:
		return 15 * time.Minute
	case n <= 50:
		return 30 * time.Minute
	}
	return 6 * time.Hour
}

// claim reserves a channel for one delivery (false: busy or pausing). alerts.mu is held.
func (a *alerter) claim(ch string, now time.Time) bool {
	o := a.channel(ch)
	if o.busy || now.Before(o.next) {
		return false
	}
	o.busy = true
	return true
}

func (a *alerter) channel(ch string) *outbound {
	if a.out == nil {
		a.out = map[string]*outbound{}
	}
	if a.out[ch] == nil {
		a.out[ch] = &outbound{}
	}
	return a.out[ch]
}

// settle ends a delivery on a claimed channel; after a failure msgs wait for the next try. The
// first failure becomes an event (not notified, it would fail too), further ones are only logged
// until a delivery succeeds again.
func (c *Core) settle(ch string, err error, msgs []notify.Message) {
	c.alerts.mu.Lock()
	o := c.alerts.channel(ch)
	o.busy = false
	if err == nil {
		o.fails, o.next = 0, time.Time{}
		c.alerts.mu.Unlock()
		return
	}
	o.fails++
	first := o.fails == 1
	o.next = c.now().Add(retryAfter(o.fails))
	o.wait = append(msgs, o.wait...)
	c.alerts.mu.Unlock()
	log.Printf("notify: %v", err)
	if first {
		c.Event("warning", "Benachrichtigung", "Benachrichtigung fehlgeschlagen", err.Error()+"\nPK95 Patch versucht es weiter.")
	}
}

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

// flushAlerts sends what is queued over every channel: one notification as it is, several combined
// into one. A channel that fails keeps its notifications and tries again later (retryAfter).
func (c *Core) flushAlerts() {
	ns, now := c.Settings().Notify.Settings, c.now()
	on := channels(ns)
	batches, dropped := map[string][]notify.Message{}, map[string]int{}
	c.alerts.mu.Lock()
	q := c.alerts.queue
	c.alerts.queue = nil
	for ch, o := range c.alerts.out {
		if !slices.Contains(on, ch) {
			o.wait = nil // switched off meanwhile
		}
	}
	for _, ch := range on {
		o := c.alerts.channel(ch)
		o.wait = append(o.wait, q...)
		n := len(o.wait)
		o.wait = slices.DeleteFunc(o.wait, func(m notify.Message) bool { return now.Sub(m.Time) > keepWaiting })
		if len(o.wait) > maxWaiting {
			o.wait = slices.Clone(o.wait[len(o.wait)-maxWaiting:])
		}
		if n -= len(o.wait); n > 0 {
			dropped[ch] = n
		}
		if len(o.wait) > 0 && c.alerts.claim(ch, now) {
			batches[ch], o.wait = o.wait, nil
		}
	}
	c.alerts.wg.Add(len(batches))
	c.alerts.mu.Unlock()
	for _, ch := range on {
		if n := dropped[ch]; n > 0 {
			c.Event("warning", "Benachrichtigung", plural(n, "Benachrichtigung", "Benachrichtigungen")+" nicht zugestellt",
				channelLabel[ch]+" war zu lange nicht erreichbar. Die Ereignisse stehen im Protokoll.")
		}
	}
	for ch, msgs := range batches {
		go func() {
			defer c.alerts.wg.Done()
			m := msgs[0]
			if len(msgs) > 1 {
				m = c.combine(msgs)
			}
			c.settle(ch, c.sendOn(ns, ch, m), msgs)
		}()
	}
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

// sendOn sends m over one channel.
func (c *Core) sendOn(ns notify.Settings, ch string, m notify.Message) error {
	ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
	defer cancel()
	return c.Send(ctx, notify.Only(ns, ch), m)
}

// deliver sends m once over all channels in the background (sent by hand: no second try).
func (c *Core) deliver(ns notify.Settings, m notify.Message) {
	c.alerts.wg.Add(1)
	go func() {
		defer c.alerts.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
		defer cancel()
		if err := c.Send(ctx, ns, m); err != nil {
			log.Printf("notify: %v", err)
			c.Event("warning", "Benachrichtigung", "Benachrichtigung fehlgeschlagen", err.Error())
		}
	}()
}

// ---- scheduled reports ----

// mailing notes which channels already have a scheduled report. It lives in the settings
// ("digest_sent", "report_sent"): a restart neither repeats a report nor loses it.
type mailing struct {
	Key   string   `json:"key"`   // day or month the report is about
	Since int64    `json:"since"` // start of the period (daily and weekly report)
	Sent  []string `json:"sent"`  // channels
	Done  bool     `json:"done"`
}

// reportsFrom tells since when the reports are switched on ("reports_from"): what was due before
// is not made up for.
type reportsFrom struct {
	Digest int64 `json:"digest"`
	Report int64 `json:"report"`
}

func (c *Core) reportsFrom(now time.Time) reportsFrom {
	var f reportsFrom
	_ = c.St.GetSetting("reports_from", &f)
	if f.Digest == 0 && f.Report == 0 { // set up by an older version
		f.Digest, f.Report = hourOf(now).Unix(), hourOf(now).Unix()
		if err := c.St.SetSetting("reports_from", f); err != nil {
			log.Printf("reports: %v", err)
		}
	}
	return f
}

func hourOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, t.Location())
}

// sendMailing sends a scheduled report over every channel that does not have it yet. sent runs once,
// after the first channel, finished after the last one.
func (c *Core) sendMailing(name string, ml mailing, ns notify.Settings, build func() (notify.Message, error), sent, finished func()) {
	var m *notify.Message
	on := channels(ns)
	if !slices.ContainsFunc(on, func(ch string) bool { return !slices.Contains(ml.Sent, ch) }) {
		finished() // the channel that was missing has been switched off
		return
	}
	for _, ch := range on {
		id := name + "|" + ml.Key + "|" + ch
		c.alerts.mu.Lock()
		ok := !slices.Contains(ml.Sent, ch) && !c.alerts.mailed[id] && c.alerts.claim(ch, c.now())
		if ok {
			c.alerts.wg.Add(1)
		}
		c.alerts.mu.Unlock()
		if !ok {
			continue
		}
		if m == nil {
			b, err := build()
			if err != nil {
				c.alerts.wg.Done()
				c.settle(ch, err, nil)
				return
			}
			m = &b
		}
		go func(m notify.Message) {
			defer c.alerts.wg.Done()
			err := c.sendOn(ns, ch, m)
			if err == nil {
				c.noteMailing(name, id, ch, ml, on, sent, finished)
			}
			c.settle(ch, err, nil)
		}(*m)
	}
}

func (c *Core) noteMailing(name, id, ch string, ml mailing, on []string, sent, finished func()) {
	c.alerts.mu.Lock()
	defer c.alerts.mu.Unlock()
	if c.alerts.mailed == nil {
		c.alerts.mailed = map[string]bool{}
	}
	c.alerts.mailed[id] = true
	var cur mailing
	_ = c.St.GetSetting(name, &cur)
	if cur.Key != ml.Key {
		cur = ml
	}
	cur.Sent = append(cur.Sent, ch)
	cur.Done = !slices.ContainsFunc(on, func(x string) bool { return !slices.Contains(cur.Sent, x) })
	if err := c.St.SetSetting(name, cur); err != nil {
		log.Printf("%s: %v", name, err)
	}
	if len(cur.Sent) == 1 {
		sent()
	}
	if cur.Done {
		finished()
	}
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
	// reports start with their next date: switching one on must not send the one before
	now := c.now()
	from, on := c.reportsFrom(now), channelsOn(old.Settings)
	if !on || old.Digest != n.Digest || old.DigestHour != n.DigestHour {
		from.Digest = hourOf(now).Unix()
	}
	if !on || !old.Report {
		from.Report = hourOf(now).Unix()
	}
	if err := c.St.SetSetting("reports_from", from); err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.settings.Notify = n
	s := c.settings
	c.mu.Unlock()
	c.alerts.mu.Lock()
	for _, o := range c.alerts.out {
		o.fails, o.next = 0, time.Time{} // perhaps repaired: try at once
	}
	c.alerts.mu.Unlock()
	return nil, c.St.SetSetting("settings", s)
}

func cleanNotify(n, old notify.Settings, errs map[string]string) notify.Settings {
	n.SMTPHost, n.SMTPUser = strings.TrimSpace(n.SMTPHost), strings.TrimSpace(n.SMTPUser)
	n.MailFrom, n.MailTo = strings.TrimSpace(n.MailFrom), strings.TrimSpace(n.MailTo)
	n.HookURL, n.TelegramChat = strings.TrimSpace(n.HookURL), strings.TrimSpace(n.TelegramChat)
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

// justStarted reports whether the server has been running for less than 10 minutes. Its own downtime
// is not the agents' silence: they get the same 10 minutes to come back.
func (c *Core) justStarted(now time.Time) bool {
	c.alerts.mu.Lock()
	defer c.alerts.mu.Unlock()
	return c.alerts.started > 0 && now.Unix()-c.alerts.started <= 600
}

// checkOffline notifies when an agent stops polling and when it is back (tick).
func (c *Core) checkOffline(h model.Host, st HostState, now time.Time) {
	if h.Transport != model.TransportAgent || h.Disabled {
		return
	}
	c.alerts.mu.Lock()
	if c.alerts.started == 0 { // the scheduler looks right after the start
		c.alerts.started = now.Unix()
	}
	c.alerts.mu.Unlock()
	seen := c.lastSeen(h)
	off := seen > 0 && now.Unix()-seen > int64(c.Settings().OfflineAfter)*60
	switch {
	case off && !st.OfflineAlerted && !c.justStarted(now):
		c.updateState(h.ID, func(s *HostState) { s.OfflineAlerted = true })
		c.Alert("agent_offline", "critical", h.Name, "Agent ohne Kontakt",
			"Letzter Kontakt "+time.Unix(seen, 0).Format("02.01.2006 15:04")+". Läuft der Client und der Dienst pk95patch-agent?")
	case !c.agentSilent(h, now) && st.OfflineAlerted: // not "!off": the time may have been raised meanwhile
		c.updateState(h.ID, func(s *HostState) { s.OfflineAlerted = false })
		c.Alert("agent_offline", "info", h.Name, "Agent wieder erreichbar", "")
	}
}

// ---- report ----

// maybeDigest sends the daily or weekly report at its hour, or later that day when the server or
// the channel was not available.
func (c *Core) maybeDigest() {
	n := c.Settings().Notify
	if n.Digest != "daily" && n.Digest != "weekly" || !channelsOn(n.Settings) {
		return
	}
	now := c.now()
	due := time.Date(now.Year(), now.Month(), now.Day(), n.DigestHour, 0, 0, 0, now.Location())
	if now.Before(due) || c.justStarted(now) || // the agents are not all back yet
		due.Unix() < c.reportsFrom(now).Digest || n.Digest == "weekly" && now.Weekday() != time.Monday {
		return
	}
	var ml mailing
	var last int64
	_ = c.St.GetSetting("digest_sent", &ml)
	_ = c.St.GetSetting("digest_last", &last)
	days := 1
	if n.Digest == "weekly" {
		days = 7
	}
	if key := now.Format("2006-01-02"); ml.Key != key {
		if time.Unix(last, 0).In(now.Location()).Format("2006-01-02") == key {
			return // sent by an older version
		}
		// go on where the last report ended, so that no job falls between two reports
		ml = mailing{Key: key, Since: now.AddDate(0, 0, -days).Unix()}
		if last > now.AddDate(0, 0, -2*days).Unix() {
			ml.Since = last
		}
	}
	if ml.Done {
		return
	}
	c.sendMailing("digest_sent", ml, n.Settings, func() (notify.Message, error) { return c.digest(days, ml.Since, now.Unix()), nil },
		func() {
			if err := c.St.SetSetting("digest_last", now.Unix()); err != nil {
				log.Printf("digest: %v", err)
			}
		}, func() {})
}

// Digest builds the report over the last days: what needs attention and what was done.
func (c *Core) Digest(days int) notify.Message {
	return c.digest(days, c.now().AddDate(0, 0, -days).Unix(), c.now().Unix()+1)
}

// digest counts the jobs that ended in [since, to).
func (c *Core) digest(days int, since, to int64) notify.Message {
	o := c.Overview()
	t := o.Totals
	jobs, err := c.St.JobsEnded(since, to, []string{model.JobUpgrade, model.JobReboot, model.JobRelease, model.JobDocker, model.JobApp})
	if err != nil {
		log.Printf("digest: %v", err)
	}
	var okN, failN, pkgs, reboots, others int
	for _, j := range jobs {
		switch {
		case j.State == model.JobFailed:
			failN++
		case j.State != model.JobOK:
		case j.Kind == model.JobUpgrade || j.Kind == model.JobRelease:
			okN++
			pkgs += len(j.Changes)
		case j.Kind == model.JobReboot:
			reboots++
		default:
			others++
		}
	}
	done := fmt.Sprintf("%d erfolgreich, %d fehlgeschlagen, %d Pakete, %d Neustarts", okN, failN, pkgs, reboots)
	if others > 0 {
		done += fmt.Sprintf(", %d× Container oder Web-Anwendungen", others)
	}
	vulns := fmt.Sprint(t.Vulns.Critical + t.Vulns.High)
	if t.Unassessed > 0 {
		vulns += fmt.Sprintf(" (%s nicht vollständig abgeglichen)", plural(t.Unassessed, "Client", "Clients"))
	}
	period := "24 Stunden"
	word := "Tagesbericht"
	if days > 1 {
		period, word = fmt.Sprintf("%d Tage", days), "Wochenbericht"
	}
	if from := time.Unix(since, 0).In(c.now().Location()); c.now().Sub(from) > time.Duration(days)*24*time.Hour+2*time.Hour {
		period = "seit " + from.Format("02.01. 15:04") // the report before did not go out
	}
	d := &notify.Details{RowsTitle: "Clients mit Handlungsbedarf", CountWords: [3]string{"in Ordnung", "Handlungsbedarf", "Fehler"},
		Facts: []notify.Fact{
			{Label: "Clients", Value: fmt.Sprint(t.Hosts)},
			{Label: "Mit Sicherheitsupdates", Value: fmt.Sprintf("%d (%d Pakete)", t.Security, t.SecPkgs)},
			{Label: "Neustart erforderlich", Value: fmt.Sprint(t.Reboot)},
			{Label: "Kritische/hohe Lücken, behebbar", Value: vulns},
			{Label: "Ohne Support", Value: fmt.Sprint(t.EOL)},
			{Label: "Fehler / offline", Value: fmt.Sprint(t.Errors)},
			{Label: "Installationen (" + period + ")", Value: done},
		}, Link: "/hosts"}
	status := "ok"
	for _, h := range o.Hosts {
		if h.Disabled {
			continue
		}
		var info []string
		st := "ok"
		switch {
		case h.failing():
			st = "error"
			info = append(info, firstNonEmpty(h.LastError, "nicht erreichbar"))
		case h.State == StateEOL:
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
	body := fmt.Sprintf("%d Clients, %d mit Sicherheitsupdates, %d Neustart nötig, %d Fehler/offline. Installationen (%s): %d erfolgreich, %d fehlgeschlagen.",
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
