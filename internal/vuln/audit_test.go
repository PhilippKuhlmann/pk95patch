package vuln

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestIsVendor(t *testing.T) {
	vendor := [][2]string{
		{"mariadb-server", "1:10.6.18+maria~deb12"}, {"mariadb-server", "1:11.4.2+maria~ubu2204"}, // mariadb.org
		{"redis-server", "6:7.2.4-1rl1~bookworm1"}, {"redis-server", "6:7.4.1-1rl1~jammy1"}, // redis.io
		{"nginx", "1:1.26.1-2.el9.ngx"}, {"nginx", "1.26.1-2~bookworm"}, // nginx.org
		{"php8.3-cli", "8.3.12-1+0~20240913.31+debian12~1.gbp"}, {"postgresql-16", "16.3-1.pgdg120+1"}, {"nodejs", "20.14.0-1nodesource1"},
		{"mysql-server", "8.0.36-1debian12"}, {"docker-ce", "5:24.0.7-1~debian.12~bookworm"},
	}
	for _, p := range vendor {
		if !IsVendor(p[0], p[1]) {
			t.Errorf("%s %s: not recognized as a vendor package", p[0], p[1])
		}
	}
	distro := [][2]string{
		{"mariadb-server", "1:10.11.6-0+deb12u1"}, {"redis-server", "5:7.0.15-1~deb12u1"}, {"haproxy", "2.9.5-1~bpo12+1"},
		{"mysql-server", "8.0.36-0ubuntu0.22.04.1"}, {"docker.io", "24.0.7-0ubuntu2~22.04.1"}, {"openssh-server", "1:8.9p1-3ubuntu0.10"},
		{"openjdk-17-jre-headless", "17.0.10+7-1~22.04.1"}, {"nginx", "1:1.20.1-14.el9_2.1"}, {"redis", "7.2.7-1.module+el9.5.0+30204+5d6debe1"},
		{"mariadb-server", "3:10.5.22-1.el9_2"}, {"systemd", "257.8-1~deb13u2"}, {"libc6", "2.36-9+deb12u6"},
	}
	for _, p := range distro {
		if IsVendor(p[0], p[1]) {
			t.Errorf("%s %s: taken for a vendor package", p[0], p[1])
		}
	}
}

func TestCovered(t *testing.T) {
	cases := []struct {
		eco, version string
		vendor, want bool
	}{
		{"Debian:12", "3.0.11-1~deb12u2", false, true},
		{"Debian:13", "3.5.1-1", false, true},
		{"Debian:13", "8.2.20-1~deb12u1", false, false}, // left from the release before
		{"Debian:12", "8.3.12-1+0~20240913.31+debian12~1.gbp", true, false},
		{"Ubuntu:22.04:LTS", "3.0.2-0ubuntu1.15", false, true},
	}
	for _, c := range cases {
		if got := Covered(c.eco, Found{SourceVersion: c.version, Vendor: c.vendor}); got != c.want {
			t.Errorf("%s %s = %v", c.eco, c.version, got)
		}
	}
}

func TestOtherStream(t *testing.T) {
	const mod = "7.2.16-1.module+el9.8.0+40315+e15874a8"
	cases := []struct {
		summary, fixed, pkg, installed string
		want                           bool
	}{
		{"Important: redis:7 security update", mod, "redis", "6.2.24", true},
		{"Important: redis:7 security update", mod, "redis", "7.0.12", false}, // same stream, newer minor version
		{"Important: redis security update", "6.2.25-1.el9_9", "redis", "6.2.24", false},
		{"Moderate: php:8.3 security update", "8.3.19-1.module+el9", "php-common", "8.2.20", true},
		{"Moderate: php:8.2 security update", "8.2.28-1.module+el9", "php-common", "8.2.20", false}, // installed without a module (Remi)
		{"Important: nodejs:20 security update", "20.18.2-1.module+el9", "nodejs", "18.20.4", true},
		{"Important: postgresql:15 security update", "15.12-1.module+el9", "postgresql-server", "15.4", false},
		{"Important: container-tools:rhel8 security update", "5.0.1-1.module+el8", "podman", "4.9.4", false}, // no numbered stream: stays
		{"Important: security update", mod, "redis", "6.2.24", false},
	}
	for _, c := range cases {
		if got := OtherStream(Record{Summary: c.summary}, Finding{Fixed: c.fixed}, c.pkg, c.installed); got != c.want {
			t.Errorf("%s, installed %s = %v", c.summary, c.installed, got)
		}
	}
}

// Advisories without a CVSS vector: the title names the severity, no score is made up.
func TestAssessSeverityFromTitle(t *testing.T) {
	for title, want := range map[string]string{"Critical: nginx security update": SevCritical, "Important: redis:7 security update": SevHigh,
		"Moderate: openssl security update": SevMedium, "Low: sudo update": SevLow, "openssl vulnerability": SevUnknown, "Buffer overflow: critical": SevUnknown} {
		if f := Assess(Record{ID: "RLSA-2026:1", Summary: title}, "Rocky Linux:9", ""); f.Severity != want || f.Score != 0 {
			t.Errorf("%q = %s %v", title, f.Severity, f.Score)
		}
	}
}

// A service that does not answer is left alone for a few minutes, until the user asks again.
func TestServicePause(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	c := &EOLClient{Base: srv.URL, HTTP: srv.Client()}
	for range 3 {
		if _, err := c.Product(context.Background(), "debian"); err == nil || !strings.Contains(err.Error(), "503") {
			t.Fatalf("err = %v", err)
		}
	}
	if calls.Load() != 1 {
		t.Errorf("%d requests to a service that is down", calls.Load())
	}
	c.AskAgain()
	_, _ = c.Product(context.Background(), "debian")
	if calls.Load() != 2 {
		t.Errorf("%d requests after asking again", calls.Load())
	}
	if d := c.MaxAge(time.Hour); d > time.Minute {
		t.Errorf("answers from before still count: %v", d)
	}
	// our own time running out says nothing about the service
	o := &OSVClient{Base: srv.URL, HTTP: srv.Client()}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = o.Get(ctx, "A")
	if err := o.down(); err != nil {
		t.Errorf("paused after a canceled request: %v", err)
	}
}

// Fewer answers than questions are an error, not "no vulnerabilities".
func TestOSVMissingAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{}`)) }))
	defer srv.Close()
	c := &OSVClient{Base: srv.URL, HTTP: srv.Client()}
	if res, err := c.QueryBatch(context.Background(), []Query{{"Debian:12", "openssh", "1"}}); err == nil {
		t.Errorf("res = %v", res)
	}
}
