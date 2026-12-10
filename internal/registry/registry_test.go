package registry

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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
			w.Header().Set("Docker-Content-Digest", "sha256:new")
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
	if err != nil || d != "sha256:new" {
		t.Errorf("digest %q %v", d, err)
	}
	if _, err := c.Digest(context.Background(), host+"/private/app"); !errors.Is(err, ErrAuth) {
		t.Errorf("private: %v", err)
	}
	if _, err := c.Digest(context.Background(), host+"/library/nginx:nope"); err == nil || !strings.Contains(err.Error(), "nicht gefunden") {
		t.Errorf("missing tag: %v", err)
	}
}
