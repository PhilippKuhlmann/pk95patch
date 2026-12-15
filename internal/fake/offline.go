package fake

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// lookups answers the requests to OSV.dev and endoflife.date from a file in the program, so the
// public demo shows real findings and support dates without any connection. samples/gen.go makes
// the file.
type lookups struct {
	EOL     map[string]json.RawMessage `json:"eol"`
	Queries map[string][]string        `json:"queries"` // "ecosystem|package|version" → record ids
	Records map[string]json.RawMessage `json:"records"`
}

//go:embed samples/lookups.json.gz
var lookupFile []byte

func newLookups() (*lookups, error) {
	z, err := gzip.NewReader(bytes.NewReader(lookupFile))
	if err != nil {
		return nil, err
	}
	l := &lookups{}
	return l, json.NewDecoder(z).Decode(l)
}

// RoundTrip implements http.RoundTripper. There is no way from here to the network: what is not in
// the file fails.
func (l *lookups) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	switch path := r.URL.Path; {
	case r.URL.Host == "endoflife.date":
		if c, ok := l.EOL[strings.TrimSuffix(strings.TrimPrefix(path, "/api/"), ".json")]; ok {
			return answer(r, http.StatusOK, c), nil
		}
		return answer(r, http.StatusNotFound, nil), nil
	case r.URL.Host == "api.osv.dev" && path == "/v1/querybatch":
		var req struct {
			Queries []struct {
				Package struct{ Name, Ecosystem string }
				Version string
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		type id struct {
			ID string `json:"id"`
		}
		type result struct {
			Vulns []id `json:"vulns,omitempty"`
		}
		res := make([]result, len(req.Queries))
		for i, q := range req.Queries {
			for _, v := range l.Queries[q.Package.Ecosystem+"|"+q.Package.Name+"|"+q.Version] {
				res[i].Vulns = append(res[i].Vulns, id{v})
			}
		}
		b, err := json.Marshal(map[string]any{"results": res})
		return answer(r, http.StatusOK, b), err
	case r.URL.Host == "api.osv.dev" && strings.HasPrefix(path, "/v1/vulns/"):
		name, _ := url.PathUnescape(strings.TrimPrefix(path, "/v1/vulns/"))
		if rec, ok := l.Records[name]; ok {
			return answer(r, http.StatusOK, rec), nil
		}
		return answer(r, http.StatusNotFound, nil), nil
	}
	return nil, fmt.Errorf("demo: no connection to %s", r.URL.Host)
}

func answer(r *http.Request, status int, body []byte) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)), Request: r}
}
