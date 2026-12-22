package vuln

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// EOLCycle is one release cycle of a product on endoflife.date. EOL and Support are dates
// ("2026-12-31"), "true"/"false" or empty.
type EOLCycle struct {
	Cycle    string `json:"cycle"`
	EOL      string `json:"eol"`
	Support  string `json:"support,omitempty"`
	Extended string `json:"extended,omitempty"`
	Latest   string `json:"latest,omitempty"`
	LTS      bool   `json:"lts,omitempty"`
}

// rawCycle accepts the mixed types of the API (string dates or booleans, cycle as number).
type rawCycle struct {
	Cycle           json.RawMessage `json:"cycle"`
	EOL             json.RawMessage `json:"eol"`
	Support         json.RawMessage `json:"support"`
	ExtendedSupport json.RawMessage `json:"extendedSupport"`
	Latest          json.RawMessage `json:"latest"`
	LTS             json.RawMessage `json:"lts"`
}

func rawString(r json.RawMessage) string {
	if len(r) == 0 || string(r) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(r, &s) == nil {
		return s
	}
	return strings.Trim(string(r), `"`) // numbers, booleans
}

// EOLClient reads endoflife.date.
type EOLClient struct {
	Base string // default https://endoflife.date
	HTTP *http.Client
	service
}

// Product loads all cycles of a product.
func (c *EOLClient) Product(ctx context.Context, product string) ([]EOLCycle, error) {
	base := c.Base
	if base == "" {
		base = "https://endoflife.date"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/api/"+product+".json", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.do(ctx, c.HTTP, req, "endoflife.date "+product)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return []EOLCycle{}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("endoflife.date %s: HTTP %d", product, resp.StatusCode)
	}
	var raw []rawCycle
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("endoflife.date %s: %w", product, err)
	}
	out := make([]EOLCycle, 0, len(raw))
	for _, r := range raw {
		out = append(out, EOLCycle{Cycle: rawString(r.Cycle), EOL: rawString(r.EOL), Support: rawString(r.Support),
			Extended: rawString(r.ExtendedSupport), Latest: rawString(r.Latest), LTS: rawString(r.LTS) == "true"})
	}
	return out, nil
}

// MatchCycle finds the cycle of a version: "8.2.20" tries 8.2.20, 8.2, 8; "22.04" exact.
func MatchCycle(cycles []EOLCycle, version string) (EOLCycle, bool) {
	// versions come from the clients: no real one is longer, and the loops below stay cheap
	if len(version) > 128 {
		version = version[:128]
	}
	// named cycles (Windows "11-24h2-w", "2012-r2"): exact, then without the last "-part"
	for cand := version; strings.Contains(version, "-") && cand != ""; {
		for _, c := range cycles {
			if strings.EqualFold(c.Cycle, cand) {
				return c, true
			}
		}
		i := strings.LastIndex(cand, "-")
		if i < 0 {
			break
		}
		cand = cand[:i]
	}
	v := upstreamRe.FindString(version)
	if v == "" {
		v = version
	}
	for cand := v; ; {
		for _, c := range cycles {
			if c.Cycle == cand {
				return c, true
			}
		}
		i := strings.LastIndex(cand, ".")
		if i < 0 {
			return EOLCycle{}, false
		}
		cand = cand[:i]
	}
}

// EOL states.
const (
	EOLSupported = "supported" // full support
	EOLSecurity  = "security"  // active support ended, security fixes only
	EOLSoon      = "soon"      // end of life within 180 days
	EOLEnded     = "eol"       // end of life
	EOLUnknown   = "unknown"
	EOLDistro    = "distro" // maintained by the (supported) distribution release
)

// EOLStatus is the judgement of one cycle at a time.
type EOLStatus struct {
	State   string `json:"state"`
	Cycle   string `json:"cycle"`
	EOL     string `json:"eol,omitempty"`     // date or ""
	Support string `json:"support,omitempty"` // end of active support (date) or ""
	Latest  string `json:"latest,omitempty"`
	Days    int    `json:"days,omitempty"` // days until (positive) or since (negative) the end of life
	// Via tells whose support counts: "upstream", "distro" (the distribution release) or
	// "os" (ended together with the distribution release).
	Via string `json:"via,omitempty"`
	// UpstreamEOL / UpstreamState: the upstream judgement when the distribution decides.
	UpstreamEOL   string `json:"upstream_eol,omitempty"`
	UpstreamState string `json:"upstream_state,omitempty"`
}

// ViaDistro judges a package the distribution maintains: its support ends with the
// distribution release (os). upstream may be nil (no endoflife.date product or cycle).
func ViaDistro(upstream *EOLStatus, os EOLStatus, cycle string) EOLStatus {
	s := EOLStatus{Cycle: cycle, EOL: os.EOL, Days: os.Days, Via: "distro"}
	if upstream != nil {
		s.Latest, s.UpstreamEOL, s.UpstreamState = upstream.Latest, upstream.EOL, upstream.State
		if upstream.State == EOLEnded && upstream.EOL == "" {
			s.UpstreamEOL = "true"
		}
	}
	switch os.State {
	case EOLEnded:
		s.State, s.Via = EOLEnded, "os"
	case EOLSoon:
		s.State = EOLSoon
	default:
		s.State = EOLDistro
	}
	return s
}

// Judge classifies a cycle at now.
func Judge(c EOLCycle, now time.Time) EOLStatus {
	st := EOLStatus{State: EOLSupported, Cycle: c.Cycle, Latest: c.Latest}
	day := func(s string) (time.Time, bool) {
		t, err := time.Parse("2006-01-02", s)
		return t, err == nil
	}
	switch c.EOL {
	case "true":
		st.State = EOLEnded
		return st
	case "false", "":
	default:
		if t, ok := day(c.EOL); ok {
			st.EOL = c.EOL
			st.Days = int(t.Sub(now).Hours() / 24)
			if !now.Before(t) {
				// extended (paid) support does not count: the distribution packages stop
				st.State = EOLEnded
				return st
			}
			if st.Days <= 180 {
				st.State = EOLSoon
			}
		}
	}
	if st.State == EOLSupported {
		switch c.Support {
		case "false":
			st.State = EOLSecurity
		default:
			if t, ok := day(c.Support); ok {
				st.Support = c.Support
				if !now.Before(t) {
					st.State = EOLSecurity
				}
			}
		}
	}
	return st
}
