package registry

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestPublicAddr(t *testing.T) {
	for ip, want := range map[string]bool{"1.1.1.1": true, "2606:4700::1111": true, "64:ff9b::101:101": true,
		"127.0.0.1": false, "10.0.0.1": false, "172.16.3.4": false, "192.168.1.1": false, "169.254.169.254": false, "100.64.0.1": false,
		"0.0.0.0": false, "224.0.0.1": false, "::1": false, "fe80::1": false, "fd00::1": false, "::ffff:10.0.0.1": false,
		"64:ff9b::a00:1": false, "2002:a00:1::": false} {
		if got := publicAddr(netip.MustParseAddr(ip)); got != want {
			t.Errorf("%s public = %v", ip, got)
		}
	}
}

var innerDigest = "sha256:" + strings.Repeat("1", 64)

// Client-supplied image names and token addresses must not lead into the internal network.
func TestGuard(t *testing.T) {
	hits := 0
	inner := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Docker-Content-Digest", innerDigest)
	}))
	defer inner.Close()
	host := strings.TrimPrefix(inner.URL, "https://")
	_, port, _ := strings.Cut(host, ":")
	for _, image := range []string{host + "/app:1", "localhost:" + port + "/app:1"} {
		if _, err := New(nil).Digest(context.Background(), image); !errors.Is(err, ErrInternal) {
			t.Errorf("%s: %v", image, err)
		}
	}
	// listed: allowed (with the test server's certificate)
	c := New([]string{" " + host + " "})
	g := c.HTTP.Transport.(*guard)
	g.open = inner.Client().Transport
	if d, err := c.Digest(context.Background(), host+"/app:1"); err != nil || d != innerDigest || hits != 1 {
		t.Errorf("listed registry: %q %v (%d requests)", d, err, hits)
	}
	// a foreign registry names the listed one (or plain HTTP) as its token service
	for _, realm := range []string{inner.URL + "/token", "http://" + host + "/token"} {
		if _, err := c.token(context.Background(), `Bearer realm="`+realm+`"`); err == nil || hits != 1 {
			t.Errorf("realm %s: %v (%d requests)", realm, err, hits)
		}
	}
	for _, bad := range []string{"evil.example/../../admin:1", "evil.example/a?x=1:1", "evil.example/a:..%2f", "user:pw/x/y", "evil.example#/a"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
