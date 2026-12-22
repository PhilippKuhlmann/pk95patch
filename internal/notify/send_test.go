package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A redirect would turn the POST into a GET without the message and count as delivered.
func TestHookRedirect(t *testing.T) {
	hits := 0
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer target.Close()
	code := http.StatusMovedPermanently
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/geheimer-pfad", code)
	}))
	defer hook.Close()
	for _, kind := range []string{"ntfy", "gotify", "json"} {
		for _, code = range []int{301, 302, 307, 308} {
			err := Send(context.Background(), Settings{HookEnabled: true, HookKind: kind, HookURL: hook.URL, HookToken: "t0k"}, Message{Title: "x"})
			if err == nil || !strings.Contains(err.Error(), "leitet weiter auf "+target.URL+" ") || strings.Contains(err.Error(), "geheim") || hits != 0 {
				t.Errorf("%s %d: %v (%d requests at the target)", kind, code, err, hits)
			}
		}
	}
	created := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "/message/1")
		w.WriteHeader(http.StatusCreated)
	}))
	defer created.Close()
	if err := Send(context.Background(), Settings{HookEnabled: true, HookKind: "json", HookURL: created.URL}, Message{Title: "x"}); err != nil {
		t.Errorf("201 with an address: %v", err)
	}
}

// Every channel names the client; reports and combined messages come from PK95 Patch itself.
func TestClientName(t *testing.T) {
	var title, body string
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		title, body = r.Header.Get("Title"), string(b)
	}))
	defer hook.Close()
	send := func(kind string, m Message) {
		t.Helper()
		if err := Send(context.Background(), Settings{HookEnabled: true, HookKind: kind, HookURL: hook.URL}, m); err != nil {
			t.Fatal(err)
		}
	}
	m := Message{Severity: "critical", Source: "web01", Title: "Agent ohne Kontakt", Body: "Letzter Kontakt 15:04.", Host: "Muster GmbH"}
	const want = "Agent ohne Kontakt – web01"
	if s := Subject(m); !strings.HasSuffix(s, want) {
		t.Errorf("subject %q", s)
	}
	if s := Text(m); !strings.HasPrefix(s, want+"\n") {
		t.Errorf("text %q", s)
	}
	if s := telegramText(m); !strings.Contains(s, "<b>"+want+"</b>") {
		t.Errorf("telegram %q", s)
	}
	send("ntfy", m)
	if title != mimeHeader("PK95 Patch: "+want) {
		t.Errorf("ntfy %q", title)
	}
	send("gotify", m)
	if !strings.Contains(body, `"title":"PK95 Patch: `+want+`"`) {
		t.Errorf("gotify %s", body)
	}
	send("json", m)
	var got map[string]any
	_ = json.Unmarshal([]byte(body), &got)
	if got["client"] != "web01" || got["title"] != "Agent ohne Kontakt" || got["source"] != "pk95patch" || got["host"] != "Muster GmbH" {
		t.Errorf("json %v", got)
	}
	own := Message{Source: "PK95 Patch", Title: "3 Meldungen – web01"}
	if Subject(own) != "[PK95 Patch] ✅ 3 Meldungen – web01" || !strings.HasPrefix(Text(own), "3 Meldungen – web01\n") {
		t.Errorf("own message: %q %q", Subject(own), Text(own))
	}
}

func TestSendEach(t *testing.T) {
	hook := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer hook.Close()
	s := Settings{MailEnabled: true, HookEnabled: true, HookKind: "json", HookURL: hook.URL, TelegramChat: "1"} // mail without a server
	res := SendEach(context.Background(), s, Message{Title: "x"})
	if err, ok := res["hook"]; len(res) != 2 || !ok || err != nil || res["mail"] == nil {
		t.Errorf("results %v", res)
	}
	if err := Send(context.Background(), s, Message{Title: "x"}); err == nil || !strings.HasPrefix(err.Error(), "E-Mail: ") {
		t.Errorf("send: %v", err)
	}
	if o := Only(s, "mail"); !o.MailEnabled || o.HookEnabled || o.TelegramEnabled || o.HookURL != s.HookURL {
		t.Errorf("only mail: %+v", o)
	}
	if o := Only(s, "telegram"); o.MailEnabled || o.HookEnabled || o.TelegramEnabled { // was off
		t.Errorf("only telegram: %+v", o)
	}
}
