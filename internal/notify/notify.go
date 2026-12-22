// Package notify sends notifications by e-mail (SMTP), Telegram and to a webhook (ntfy, Gotify, generic JSON).
package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Settings configure the channels.
type Settings struct {
	MinSeverity string `json:"min_severity"` // info, warning, critical

	MailEnabled bool   `json:"mail_enabled"`
	SMTPHost    string `json:"smtp_host"`
	SMTPPort    int    `json:"smtp_port"`
	SMTPSec     string `json:"smtp_security"` // starttls, tls, none
	SMTPUser    string `json:"smtp_user"`
	SMTPPass    string `json:"smtp_password,omitempty"`
	MailFrom    string `json:"mail_from"`
	MailTo      string `json:"mail_to"`
	// MailLinks shows the "Details ansehen" button in mails – only useful when the
	// recipients can log in to the appliance (customers usually cannot).
	MailLinks bool `json:"mail_links"`

	HookEnabled bool   `json:"hook_enabled"`
	HookKind    string `json:"hook_kind"` // ntfy, gotify, json
	HookURL     string `json:"hook_url"`
	HookToken   string `json:"hook_token,omitempty"`

	TelegramEnabled bool   `json:"telegram_enabled"`
	TelegramToken   string `json:"telegram_token,omitempty"`
	TelegramChat    string `json:"telegram_chat"`
	TelegramFiles   bool   `json:"telegram_files"` // screenshots and reports as photos/files
}

// Defaults are the settings on first start.
func Defaults() Settings {
	return Settings{MinSeverity: "warning", SMTPPort: 587, SMTPSec: "starttls", HookKind: "ntfy", TelegramFiles: true}
}

// Message is one notification.
type Message struct {
	Severity string
	Source   string
	Title    string
	Body     string
	Details  *Details
	Host     string // name of the appliance
	URL      string // address of the web UI
	Version  string
	Time     time.Time
	// Attachments go along with the mail (Inline ones are shown in the HTML via cid:).
	Attachments []Attachment
}

// Attachment is a file sent with a mail.
type Attachment struct {
	Name        string
	ContentType string
	Data        []byte
	ContentID   string // set for inline images: <img src="cid:ContentID">
}

var rank = map[string]int{"info": 0, "warning": 1, "critical": 2}

// Wants reports whether a message of that severity should be sent.
func (s Settings) Wants(sev string) bool { return rank[sev] >= rank[s.MinSeverity] }

// client is the name of the client a message is about ("" = PK95 Patch itself, a report, several).
func (m Message) client() string {
	if m.Source == "PK95 Patch" {
		return ""
	}
	return m.Source
}

// headline is the title with the client: most titles alone do not tell which one is meant.
func (m Message) headline() string {
	if c := m.client(); c != "" {
		return m.Title + " – " + c
	}
	return m.Title
}

// Send delivers the message to all enabled channels and joins their errors.
func Send(ctx context.Context, s Settings, m Message) error {
	res := SendEach(ctx, s, m)
	return errors.Join(res["mail"], res["hook"], res["telegram"])
}

// SendEach is Send with the result of every enabled channel ("mail", "hook", "telegram"; nil =
// delivered), so that a retry can leave out the ones that worked (Only).
func SendEach(ctx context.Context, s Settings, m Message) map[string]error {
	res := map[string]error{}
	put := func(channel, label string, err error) {
		if err != nil {
			err = fmt.Errorf("%s: %w", label, err)
		}
		res[channel] = err
	}
	if s.MailEnabled {
		put("mail", "E-Mail", sendMail(s, m))
	}
	if s.HookEnabled {
		put("hook", "Webhook", sendHook(ctx, s, m))
	}
	if s.TelegramEnabled {
		put("telegram", "Telegram", sendTelegram(ctx, s, m))
	}
	return res
}

// Only returns the settings with no other channel than this one enabled.
func Only(s Settings, channel string) Settings {
	s.MailEnabled = s.MailEnabled && channel == "mail"
	s.HookEnabled = s.HookEnabled && channel == "hook"
	s.TelegramEnabled = s.TelegramEnabled && channel == "telegram"
	return s
}

func sendMail(s Settings, m Message) error {
	return SendMail(s, m, Recipients(s.MailTo))
}

// Recipients splits a comma separated list of addresses.
func Recipients(list string) []string {
	var to []string
	for _, t := range strings.Split(list, ",") {
		if t = strings.TrimSpace(t); t != "" {
			to = append(to, t)
		}
	}
	return to
}

// SendMail sends m by e-mail to the given addresses with the SMTP settings of s (whether or
// not mail notifications are switched on).
func SendMail(s Settings, m Message, to []string) error {
	if s.SMTPHost == "" || len(to) == 0 || s.MailFrom == "" {
		return errors.New("Server, Absender und Empfänger angeben")
	}
	addr := net.JoinHostPort(s.SMTPHost, strconv.Itoa(s.SMTPPort))
	msg := BuildMail(s, m, to)

	dialer := &net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	var err error
	tlsCfg := &tls.Config{ServerName: s.SMTPHost, MinVersion: tls.VersionTLS12}
	if s.SMTPSec == "tls" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(3 * time.Minute)) // attachments can be a few MB
	c, err := smtp.NewClient(conn, s.SMTPHost)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if s.SMTPSec == "starttls" {
		if err := c.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("STARTTLS: %w", err)
		}
	}
	if s.SMTPUser != "" {
		if err := c.Auth(smtp.PlainAuth("", s.SMTPUser, s.SMTPPass, s.SMTPHost)); err != nil {
			return fmt.Errorf("Anmeldung: %w", err)
		}
	}
	if err := c.Mail(s.MailFrom); err != nil {
		return err
	}
	for _, t := range to {
		if err := c.Rcpt(t); err != nil {
			return err
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func mimeHeader(s string) string {
	for _, r := range s {
		if r > 127 {
			return "=?utf-8?B?" + b64(s) + "?="
		}
	}
	return s
}

func sendHook(ctx context.Context, s Settings, m Message) error {
	if s.HookURL == "" {
		return errors.New("keine URL")
	}
	var req *http.Request
	var err error
	prio := map[string]string{"info": "3", "warning": "4", "critical": "5"}[m.Severity]
	switch s.HookKind {
	case "ntfy":
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, s.HookURL, strings.NewReader(hookText(m)))
		if err == nil {
			req.Header.Set("Title", mimeHeader("PK95 Patch: "+m.headline()))
			req.Header.Set("Priority", prio)
			req.Header.Set("Tags", map[string]string{"ok": "white_check_mark", "warning": "warning", "error": "x"}[m.Details.StatusOf(m.Severity)])
			if m.URL != "" {
				req.Header.Set("Click", m.URL+linkPath(m))
			}
			if s.HookToken != "" {
				req.Header.Set("Authorization", "Bearer "+s.HookToken)
			}
		}
	case "gotify":
		body, _ := json.Marshal(map[string]any{"title": "PK95 Patch: " + m.headline(), "message": hookText(m), "priority": map[string]int{"info": 2, "warning": 5, "critical": 8}[m.Severity]})
		// the token in a header, not in the URL: errors of the HTTP client name the URL
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, s.HookURL, bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			if s.HookToken != "" {
				req.Header.Set("X-Gotify-Key", s.HookToken)
			}
		}
	default:
		body, _ := json.Marshal(map[string]any{"source": "pk95patch", "severity": m.Severity, "status": m.Details.StatusOf(m.Severity),
			"title": m.Title, "body": m.Body, "details": m.Details, "host": m.Host, "client": m.client(), "ts": time.Now().Unix()})
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, s.HookURL, bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			if s.HookToken != "" {
				req.Header.Set("Authorization", "Bearer "+s.HookToken)
			}
		}
	}
	if err != nil {
		return err
	}
	// redirects are not followed: the client would turn the POST into a GET without the message, get
	// a 200 for it and carry the Gotify token to the other host
	hc := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := hc.Do(req)
	if err != nil {
		if s.HookToken != "" {
			return errors.New(strings.ReplaceAll(err.Error(), s.HookToken, "…"))
		}
		return err
	}
	defer resp.Body.Close()
	if to, err := resp.Location(); err == nil && resp.StatusCode >= 300 && resp.StatusCode < 400 {
		// only scheme and host: the path may be a secret
		return fmt.Errorf("die Adresse leitet weiter auf %s://%s (HTTP %d) – bitte die endgültige Adresse eintragen", to.Scheme, to.Host, resp.StatusCode)
	}
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("HTTP %d %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

// hookText is the push message: the text version without the title (it is the push title).
func hookText(m Message) string {
	t := Text(m)
	if i := strings.Index(t, "\n"); i >= 0 {
		t = t[i+1:]
	}
	if len(t) > 3500 {
		t = t[:3500] + "\n…"
	}
	return strings.TrimSpace(t)
}

// BuildMail renders the complete MIME message:
//
//	multipart/mixed
//	├─ multipart/related
//	│  ├─ multipart/alternative (text/plain, text/html)
//	│  └─ inline images (Content-ID)
//	└─ attachments
func BuildMail(s Settings, m Message, to []string) []byte {
	if !s.MailLinks {
		m.URL = "" // recipients cannot open the appliance: no button, no link
	}
	var inline, files []Attachment
	for _, a := range m.Attachments {
		if a.ContentID != "" {
			inline = append(inline, a)
		} else {
			files = append(files, a)
		}
	}
	id := fmt.Sprint(time.Now().UnixNano())
	bMixed, bRel, bAlt := "pk95-mix-"+id, "pk95-rel-"+id, "pk95-alt-"+id
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=%q\r\n\r\n",
		s.MailFrom, strings.Join(to, ", "), mimeHeader(Subject(m)), time.Now().Format(time.RFC1123Z), bMixed)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: multipart/related; boundary=%q\r\n\r\n", bMixed, bRel)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: multipart/alternative; boundary=%q\r\n\r\n", bRel, bAlt)
	for _, part := range []struct{ ctype, body string }{{"text/plain", Text(m)}, {"text/html", HTML(m)}} {
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n", bAlt, part.ctype)
		writeB64(&b, []byte(part.body))
	}
	fmt.Fprintf(&b, "--%s--\r\n", bAlt)
	for _, a := range inline {
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; name=%q\r\nContent-Transfer-Encoding: base64\r\nContent-ID: <%s>\r\nContent-Disposition: inline; filename=%q\r\n\r\n",
			bRel, a.ContentType, a.Name, a.ContentID, a.Name)
		writeB64(&b, a.Data)
	}
	fmt.Fprintf(&b, "--%s--\r\n", bRel)
	for _, a := range files {
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; name=%q\r\nContent-Transfer-Encoding: base64\r\nContent-Disposition: attachment; filename=%q\r\n\r\n",
			bMixed, a.ContentType, a.Name, a.Name)
		writeB64(&b, a.Data)
	}
	fmt.Fprintf(&b, "--%s--\r\n", bMixed)
	return b.Bytes()
}

func writeB64(b *bytes.Buffer, data []byte) {
	enc := base64.StdEncoding.EncodeToString(data)
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n")
}
