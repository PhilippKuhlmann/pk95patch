package registry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The server that answers may belong to whoever named the image: its header must not fill the
// database (audit 12/2026).
func TestDigestForm(t *testing.T) {
	header, manifest := "", []byte(`{"schemaVersion":2}`)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Docker-Content-Digest", header)
		if r.Method == http.MethodGet {
			_, _ = w.Write(manifest)
		}
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "https://")
	c := New([]string{host})
	open := c.HTTP.Transport.(*guard).open.(*http.Transport)
	open.TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig
	sum := sha256.Sum256(manifest)
	want := "sha256:" + hex.EncodeToString(sum[:])
	for _, header = range []string{"", "sha256:abc", strings.Repeat("A", 20<<10), newDigest + "x"} {
		if d, err := c.Digest(context.Background(), host+"/app:1"); err != nil || d != want {
			t.Errorf("header of %d bytes: %.80q %v", len(header), d, err)
		}
	}
	header = strings.Repeat("A", 1<<20)
	if d, err := c.Digest(context.Background(), host+"/app:1"); !errors.Is(err, ErrUnreachable) || d != "" {
		t.Errorf("header of 1 MB: %.80q %v", d, err)
	}
}
