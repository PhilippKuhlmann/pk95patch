package registry

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cases := map[string]Ref{
		"nginx":                     {"registry-1.docker.io", "library/nginx", "latest"},
		"nginx:1.27":                {"registry-1.docker.io", "library/nginx", "1.27"},
		"vaultwarden/server:latest": {"registry-1.docker.io", "vaultwarden/server", "latest"},
		"ghcr.io/paperless-ngx/paperless-ngx:2.13": {"ghcr.io", "paperless-ngx/paperless-ngx", "2.13"},
		"localhost:5000/app":                       {"localhost:5000", "app", "latest"},
		"registry.example.de:8443/a/b:v2":          {"registry.example.de:8443", "a/b", "v2"},
	}
	for in, want := range cases {
		if got, err := Parse(in); err != nil || got != want {
			t.Errorf("%s = %+v %v", in, got, err)
		}
	}
	if _, err := Parse("nginx@sha256:abc"); !errors.Is(err, ErrPinned) {
		t.Errorf("pinned: %v", err)
	}
}

var newDigest = "sha256:" + strings.Repeat("2", 64)

// A registry that wants an anonymous token first (like Docker Hub) and one that is private.
func TestDigest(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			if r.URL.Query().Get("scope") != "repository:library/nginx:pull" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte(`{"token":"t0k"}`))
		case r.URL.Path == "/v2/library/nginx/manifests/1.27":
			if r.Header.Get("Authorization") != "Bearer t0k" {
				w.Header().Set("Www-Authenticate", `Bearer realm="`+srv.URL+`/token",service="registry.test",scope="repository:library/nginx:pull"`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if !strings.Contains(r.Header.Get("Accept"), "manifest.list.v2") {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Header().Set("Docker-Content-Digest", newDigest)
		case strings.HasPrefix(r.URL.Path, "/v2/private/"):
			w.Header().Set("Www-Authenticate", `Bearer realm="`+srv.URL+`/token",service="registry.test",scope="repository:private/app:pull"`)
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	c := &Client{HTTP: srv.Client(), Scheme: "http"}
	d, err := c.Digest(context.Background(), host+"/library/nginx:1.27")
	if err != nil || d != newDigest {
		t.Errorf("digest %q %v", d, err)
	}
	if _, err := c.Digest(context.Background(), host+"/private/app"); !errors.Is(err, ErrAuth) {
		t.Errorf("private: %v", err)
	}
	if _, err := c.Digest(context.Background(), host+"/library/nginx:nope"); err == nil || !strings.Contains(err.Error(), "nicht gefunden") {
		t.Errorf("missing tag: %v", err)
	}
}

// Behind a proxy the server still checks where a name leads (audit 12/2026).
func TestProxyNameCheck(t *testing.T) {
	g := &guard{lookup: func(_ context.Context, _, host string) ([]netip.Addr, error) {
		switch host {
		case "intern.example":
			return []netip.Addr{netip.MustParseAddr("10.1.2.3")}, nil
		case "mixed.example":
			return []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("192.168.1.1")}, nil
		case "unknown.example", "10.1", "127.1", "0x7f.1", "2130706433", "10.0.0.0x1", "10.1.", "１０.１":
			return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
		}
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	}}
	for host, want := range map[string]bool{"intern.example": false, "mixed.example": false, "registry-1.docker.io": true, "unknown.example": true,
		"10.1": false, "127.1": false, "0x7f.1": false, "2130706433": false, "10.0.0.0x1": false, "10.1.": false, "１０.１": false} {
		if err := g.checkName(context.Background(), host); (err == nil) != want {
			t.Errorf("%s: %v", host, err)
		}
	}
}
