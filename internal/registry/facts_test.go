package registry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(h[:])
}

// Facts follows index → manifest → config with one token and trusts only what fits its digest.
func TestFacts(t *testing.T) {
	conf := `{"created":"2026-12-18T10:00:00.5Z","config":{"Env":["NODE_VERSION=20.1.0"],"Labels":{"org.label-schema.version":"5.0.12"}}}`
	man := `{"config":{"digest":"` + sum(conf) + `"}}`
	index := `{"manifests":[{"digest":"` + sum("arm") + `","platform":{"os":"linux","architecture":"arm64"}},{"digest":"` + sum(man) + `","platform":{"os":"linux","architecture":"amd64"}}]}`
	forged := sum("something else")
	objects := map[string]string{"manifests/" + sum(index): index, "manifests/" + sum(man): man, "blobs/" + sum(conf): conf, "manifests/" + forged: man}
	tokens := 0
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			tokens++
			_, _ = w.Write([]byte(`{"token":"t0k"}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer t0k" {
			w.Header().Set("Www-Authenticate", `Bearer realm="`+srv.URL+`/token"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, ok := objects[strings.TrimPrefix(r.URL.Path, "/v2/nodered/node-red/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), Scheme: "http"}
	image := strings.TrimPrefix(srv.URL, "http://") + "/nodered/node-red"
	f, err := c.Facts(context.Background(), image, sum(index))
	if err != nil || f.Version != "5.0.12" || f.Created != 1797588000 || tokens != 1 {
		t.Errorf("facts = %+v (%v), %d tokens", f, err, tokens)
	}
	for _, d := range []string{forged, sum("missing"), "latest", "../../token"} {
		if f, err := c.Facts(context.Background(), image, d); err == nil {
			t.Errorf("%s accepted: %+v", d, f)
		}
	}
}

func TestMakeFacts(t *testing.T) {
	for _, x := range []struct {
		image string
		kv    map[string]string
		want  string
	}{
		{"nginx:1.27", map[string]string{"NGINX_VERSION": "1.27.3", "NJS_VERSION": "0.8.7"}, "1.27.3"},
		{"postgres@sha256:abc", map[string]string{"PG_VERSION": "17.12-1.pgdg13+1"}, "17.12-1.pgdg13+1"},
		{"ghcr.io/x/my-app", map[string]string{"MY_APP_VERSION": "v2.1", LabelVersion: "9"}, "2.1"},
		{"ghcr.io/x/app", map[string]string{"NODE_VERSION": "20.1.0"}, ""}, // only its base
		{"ghcr.io/x/app", map[string]string{LabelVersion: "24.04", LabelRefName: "ubuntu"}, ""},
		{"ollama/ollama", map[string]string{LabelVersion: "24.04"}, ""},
		{"ghcr.io/x/app", map[string]string{LabelVersion: "24.04.5"}, "24.04.5"},
		{"ubuntu:24.04", map[string]string{LabelVersion: "24.04", LabelRefName: "ubuntu"}, "24.04"},
		{"grafana/grafana", map[string]string{LabelVersion: "main"}, ""},
		{"x", map[string]string{LabelVersion: "<b>1</b>"}, ""},
		{"Not An Image", map[string]string{LabelVersion: "1.0"}, ""},
	} {
		if f := MakeFacts(x.image, x.kv, ""); f.Version != x.want {
			t.Errorf("%s %v = %q, want %q", x.image, x.kv, f.Version, x.want)
		}
	}
	for _, c := range []string{"1970-01-01T00:00:00Z", "1980-01-01T00:00:01Z", "2099-01-01T00:00:00Z", "gestern"} {
		if f := MakeFacts("x", nil, c); f.Created != 0 {
			t.Errorf("%s = %d", c, f.Created)
		}
	}
}
