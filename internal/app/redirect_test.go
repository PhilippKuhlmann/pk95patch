package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The HTTP port only redirects, also when a request claims to come through a proxy (audit 12/2026).
func TestRedirectOnly(t *testing.T) {
	h := redirectHandler(":8445")
	for _, hdr := range []map[string]string{{}, {"X-Forwarded-Proto": "https"}, {"X-Forwarded-For": "10.0.0.1"}} {
		r := httptest.NewRequest(http.MethodPost, "http://patch.example:8080/api/login", nil)
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "https://patch.example:8445/api/login" {
			t.Errorf("%v: %d %q", hdr, w.Code, w.Header().Get("Location"))
		}
	}
}

// Without an idle timeout anybody could keep connections open for ever.
func TestRedirectTimeouts(t *testing.T) {
	s := redirectServer(Config{HTTPRedirect: ":8080", Listen: ":8445"})
	if s.Addr != ":8080" || s.ReadHeaderTimeout <= 0 || s.ReadTimeout <= 0 || s.WriteTimeout <= 0 || s.IdleTimeout <= 0 {
		t.Errorf("%+v", s)
	}
}
