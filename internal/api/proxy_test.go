package api

import (
	"net/http"
	"testing"
)

func TestParseProxies(t *testing.T) {
	p, err := ParseProxies(" 10.0.0.5, 172.16.3.4/12 ,2001:db8::/32,::ffff:192.0.2.1,")
	if err != nil || len(p) != 4 || p[0].String() != "10.0.0.5/32" || p[1].String() != "172.16.0.0/12" || p[3].String() != "192.0.2.1/32" {
		t.Errorf("%v %v", p, err)
	}
	if p, err := ParseProxies(""); err != nil || p != nil {
		t.Errorf("empty: %v %v", p, err)
	}
	for _, bad := range []string{"proxy", "10.0.0.0/33", "10.0.0.5;10.0.0.6"} {
		if _, err := ParseProxies(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestClientIP(t *testing.T) {
	set, _ := ParseProxies("10.0.0.5,172.16.0.0/12,2001:db8:1::/48")
	for _, c := range []struct {
		name   string
		list   bool // PK95_TRUSTED_PROXIES set
		secure bool
		peer   string
		xff    []string
		want   string
	}{
		{"one proxy", true, false, "10.0.0.5", []string{"198.51.100.7"}, "198.51.100.7"},
		{"also over HTTPS", true, true, "10.0.0.5", []string{"198.51.100.7"}, "198.51.100.7"},
		{"two proxies", true, false, "10.0.0.5", []string{"198.51.100.7, 172.17.0.1"}, "198.51.100.7"},
		{"made-up entry", true, false, "10.0.0.5", []string{"203.0.113.9, 198.51.100.7"}, "198.51.100.7"},
		{"two header lines", true, false, "10.0.0.5", []string{"203.0.113.9", "198.51.100.7"}, "198.51.100.7"},
		{"mapped sender", true, false, "::ffff:10.0.0.5", []string{"198.51.100.7"}, "198.51.100.7"},
		{"IPv6", true, false, "2001:db8:1::1", []string{"2001:db8:2::9"}, "2001:db8:2::9"},
		{"no header", true, false, "10.0.0.5", nil, "10.0.0.5"},
		{"garbage", true, false, "10.0.0.5", []string{"198.51.100.7, unknown"}, "10.0.0.5"},
		{"only proxies", true, false, "10.0.0.5", []string{"172.17.0.1"}, "10.0.0.5"},
		{"unknown sender", true, false, "10.0.0.6", []string{"198.51.100.7"}, "10.0.0.6"},
		{"public sender", true, false, "203.0.113.50", []string{"198.51.100.7"}, "203.0.113.50"},
		// without the variable as before
		{"default", false, false, "10.0.0.6", []string{"203.0.113.9, 198.51.100.7"}, "198.51.100.7"},
		{"default, public sender", false, false, "203.0.113.50", []string{"198.51.100.7"}, "203.0.113.50"},
		{"default, HTTPS", false, true, "10.0.0.6", []string{"198.51.100.7"}, "10.0.0.6"},
	} {
		s := &Server{Opt: Options{Secure: c.secure}}
		if c.list {
			s.Opt.TrustedProxies = set
		}
		addr := c.peer + ":4711"
		if c.peer[0] == ':' || c.peer[0] == '2' && c.peer[4] == ':' {
			addr = "[" + c.peer + "]:4711"
		}
		if got := s.clientIP(&http.Request{RemoteAddr: addr, Header: http.Header{"X-Forwarded-For": c.xff}}); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	// X-Forwarded-Proto counts from the same senders only
	s := &Server{Opt: Options{TrustedProxies: set}}
	h := http.Header{"X-Forwarded-Proto": {"https"}}
	if !s.secureCookie(&http.Request{RemoteAddr: "10.0.0.5:1", Header: h}) || s.secureCookie(&http.Request{RemoteAddr: "10.0.0.6:1", Header: h}) {
		t.Error("X-Forwarded-Proto")
	}
}
