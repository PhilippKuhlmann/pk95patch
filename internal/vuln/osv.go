// Package vuln looks up known vulnerabilities (OSV.dev) and end-of-life dates
// (endoflife.date) for the important software found on the hosts.
package vuln

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Query asks for the vulnerabilities of one package version in an ecosystem.
type Query struct {
	Ecosystem string
	Name      string
	Version   string
}

// OSVClient talks to the OSV API.
type OSVClient struct {
	Base string // default https://api.osv.dev
	HTTP *http.Client
	service
}

// Hit is a vulnerability OSV lists for a version. Modified tells when its record last changed: a
// cached record from before (e.g. without the fix published since) is out of date.
type Hit struct {
	ID       string `json:"id"`
	Modified string `json:"modified,omitempty"`
}

// ErrNoRecord: OSV has no record with this ID.
var ErrNoRecord = errors.New("kein Eintrag")

func (c *OSVClient) base() string {
	if c.Base == "" {
		return "https://api.osv.dev"
	}
	return strings.TrimRight(c.Base, "/")
}

// QueryBatch returns the vulnerabilities per query (same order). At most 1000 queries.
func (c *OSVClient) QueryBatch(ctx context.Context, qs []Query) ([][]Hit, error) {
	type pkg struct {
		Name      string `json:"name"`
		Ecosystem string `json:"ecosystem"`
	}
	type q struct {
		Package pkg    `json:"package"`
		Version string `json:"version"`
	}
	body := struct {
		Queries []q `json:"queries"`
	}{}
	for _, x := range qs {
		body.Queries = append(body.Queries, q{Package: pkg{Name: x.Name, Ecosystem: x.Ecosystem}, Version: x.Version})
	}
	b, _ := json.Marshal(body)
	out := make([][]Hit, len(qs))
	// pages: a result with next_page_token is asked again for that query only
	var res struct {
		Results []struct {
			Vulns         []Hit  `json:"vulns"`
			NextPageToken string `json:"next_page_token"`
		} `json:"results"`
	}
	if err := c.post(ctx, "/v1/querybatch", b, &res); err != nil {
		return nil, err
	}
	if len(res.Results) != len(qs) { // a missing answer must not look like "no vulnerabilities"
		return nil, fmt.Errorf("OSV: %d Antworten auf %d Anfragen", len(res.Results), len(qs))
	}
	for i, r := range res.Results {
		out[i] = r.Vulns
		token := r.NextPageToken
		for page := 0; token != "" && page < 20; page++ {
			more, next, err := c.queryPage(ctx, qs[i], token)
			if err != nil {
				return nil, err
			}
			out[i] = append(out[i], more...)
			token = next
		}
	}
	return out, nil
}

func (c *OSVClient) queryPage(ctx context.Context, x Query, token string) ([]Hit, string, error) {
	b, _ := json.Marshal(map[string]any{"package": map[string]string{"name": x.Name, "ecosystem": x.Ecosystem},
		"version": x.Version, "page_token": token})
	var res struct {
		Vulns         []Hit  `json:"vulns"`
		NextPageToken string `json:"next_page_token"`
	}
	if err := c.post(ctx, "/v1/query", b, &res); err != nil {
		return nil, "", err
	}
	return res.Vulns, res.NextPageToken, nil
}

func (c *OSVClient) post(ctx context.Context, path string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.do(ctx, c.HTTP, req, "OSV "+path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("OSV %s: HTTP %d", path, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(out)
}

// Record is the part of an OSV vulnerability PK95 Patch uses.
type Record struct {
	ID        string   `json:"id"`
	Summary   string   `json:"summary"`
	Details   string   `json:"details"`
	Aliases   []string `json:"aliases"`
	Upstream  []string `json:"upstream"`
	Published string   `json:"published"`
	Modified  string   `json:"modified"`
	Withdrawn string   `json:"withdrawn"`
	Severity  []struct {
		Type  string `json:"type"`
		Score string `json:"score"`
	} `json:"severity"`
	Affected []struct {
		Package struct {
			Name      string `json:"name"`
			Ecosystem string `json:"ecosystem"`
		} `json:"package"`
		Ranges []struct {
			Type   string              `json:"type"`
			Events []map[string]string `json:"events"`
		} `json:"ranges"`
		EcosystemSpecific map[string]any `json:"ecosystem_specific"`
		DatabaseSpecific  map[string]any `json:"database_specific"`
	} `json:"affected"`
	DatabaseSpecific map[string]any `json:"database_specific"`
}

// Get loads one vulnerability record.
func (c *OSVClient) Get(ctx context.Context, id string) (Record, error) {
	var r Record
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base()+"/v1/vulns/"+url.PathEscape(id), nil)
	if err != nil {
		return r, err
	}
	resp, err := c.do(ctx, c.HTTP, req, "OSV "+id)
	if err != nil {
		return r, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return r, fmt.Errorf("OSV %s: %w", id, ErrNoRecord)
	}
	if resp.StatusCode != http.StatusOK {
		return r, fmt.Errorf("OSV %s: HTTP %d", id, resp.StatusCode)
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&r)
	r.Details = clip(r.Details, 600)
	return r, err
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + " …"
	}
	return s
}

// Severity levels, highest first.
const (
	SevCritical = "critical"
	SevHigh     = "high"
	SevMedium   = "medium"
	SevLow      = "low"
	SevUnknown  = "unknown"
	SevNone     = "none" // e.g. Debian "unimportant", Ubuntu "negligible"
)

// SevRank orders severities (higher = worse).
func SevRank(s string) int {
	switch s {
	case SevCritical:
		return 5
	case SevHigh:
		return 4
	case SevMedium:
		return 3
	case SevLow:
		return 2
	case SevUnknown:
		return 1
	}
	return 0
}

// Finding is a vulnerability of one package as shown in the UI.
type Finding struct {
	ID       string   `json:"id"`  // CVE ID when known, else the OSV ID
	IDs      []string `json:"ids"` // OSV records merged into this finding
	Summary  string   `json:"summary"`
	Severity string   `json:"severity"`
	Score    float64  `json:"score,omitempty"`
	Fixed    string   `json:"fixed,omitempty"` // fixed version in the host's ecosystem ("" = no fix yet)
	// Unoffered: the fixed version when the client cannot get it (Found.NoSource); Fixed is empty then.
	Unoffered string `json:"unoffered,omitempty"`
	Published int64  `json:"published,omitempty"`
	Urgency   string `json:"urgency,omitempty"` // Debian urgency / Ubuntu priority
	URL       string `json:"url"`
}

// cveOf returns the CVE id a record is about ("" when it covers several or none).
func cveOf(r Record) string {
	for _, p := range []string{"DEBIAN-", "UBUNTU-"} {
		if strings.HasPrefix(r.ID, p+"CVE-") {
			return strings.TrimPrefix(r.ID, p)
		}
	}
	if strings.HasPrefix(r.ID, "CVE-") {
		return r.ID
	}
	var cves []string
	for _, a := range append(append([]string{}, r.Aliases...), r.Upstream...) {
		if strings.HasPrefix(a, "CVE-") {
			cves = append(cves, a)
		}
	}
	if len(cves) == 1 {
		return cves[0]
	}
	return ""
}

// CVEsOf lists all CVE ids a record names.
func CVEsOf(r Record) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if strings.HasPrefix(s, "CVE-") && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if c := cveOf(r); c != "" {
		add(c)
	}
	for _, a := range append(append([]string{}, r.Aliases...), r.Upstream...) {
		add(a)
	}
	return out
}

// Assess turns a record into a finding for package pkg in ecosystem eco.
func Assess(r Record, eco, pkg string) Finding {
	f := Finding{ID: r.ID, IDs: []string{r.ID}, Summary: r.Summary, Severity: SevUnknown}
	if c := cveOf(r); c != "" {
		f.ID = c
	}
	if f.Summary == "" {
		f.Summary = firstLine(r.Details)
	}
	if t, err := time.Parse(time.RFC3339, r.Published); err == nil {
		f.Published = t.Unix()
	}
	for _, a := range r.Affected {
		if a.Package.Ecosystem != eco || (pkg != "" && a.Package.Name != pkg) {
			continue
		}
		for _, rg := range a.Ranges {
			for _, ev := range rg.Events {
				if v := ev["fixed"]; v != "" {
					f.Fixed = v
				}
			}
		}
		if u, ok := a.EcosystemSpecific["urgency"].(string); ok {
			f.Urgency = u
		}
		if p, ok := a.EcosystemSpecific["priority"].(string); ok {
			f.Urgency = p
		}
	}
	best, best4 := -1.0, -1.0
	for _, s := range r.Severity {
		switch s.Type {
		case "CVSS_V3":
			if sc, ok := CVSS3(s.Score); ok && sc > best {
				best = sc
			}
		case "CVSS_V4":
			if sc, ok := CVSS4(s.Score); ok && sc > best4 {
				best4 = sc
			}
		case "Ubuntu":
			if f.Severity == SevUnknown {
				f.Severity = normSev(s.Score)
			}
		}
	}
	if best < 0 {
		best = best4 // v3 first: most records have it, so the scores stay comparable
	}
	if best >= 0 {
		f.Score = best
		f.Severity = scoreSev(best)
	}
	if f.Severity == SevUnknown && r.DatabaseSpecific != nil {
		if s, ok := r.DatabaseSpecific["severity"].(string); ok {
			f.Severity = normSev(s)
		}
	}
	if f.Severity == SevUnknown {
		// advisories of Rocky and Alma without a CVSS vector name it in the title: "Important: redis …"
		switch p, _, _ := strings.Cut(r.Summary, ": "); p {
		case "Critical", "Important", "Moderate", "Low":
			f.Severity = normSev(p)
		}
	}
	switch strings.ToLower(f.Urgency) {
	case "unimportant", "negligible":
		f.Severity = SevNone
	}
	f.URL = "https://osv.dev/vulnerability/" + url.PathEscape(r.ID)
	if strings.HasPrefix(f.ID, "CVE-") {
		f.URL = "https://www.cve.org/CVERecord?id=" + url.QueryEscape(f.ID)
	}
	return f
}

var streamRe = regexp.MustCompile(`\b([a-z][a-z0-9_-]*):(\d+(?:\.\d+)*)\b`)

// OtherStream reports whether an advisory is about another module stream than the installed one:
// "redis:7 security update" compares as newer than any redis 6, but no update leads there. Only
// a stream the title names for this package counts; in doubt the advisory stays.
func OtherStream(r Record, f Finding, pkg, upstream string) bool {
	if !strings.Contains(f.Fixed, ".module") {
		return false
	}
	other := false
	for _, m := range streamRe.FindAllStringSubmatch(r.Summary, -1) {
		if !strings.HasPrefix(pkg, m[1]) {
			continue
		}
		if upstream == m[2] || strings.HasPrefix(upstream, m[2]+".") {
			return false
		}
		other = true
	}
	return other
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\n"); i > 0 {
		s = s[:i]
	}
	return clip(s, 160)
}

func normSev(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "critical":
		return SevCritical
	case "high", "important":
		return SevHigh
	case "medium", "moderate":
		return SevMedium
	case "low":
		return SevLow
	case "negligible", "unimportant":
		return SevNone
	}
	return SevUnknown
}

func scoreSev(s float64) string {
	switch {
	case s >= 9:
		return SevCritical
	case s >= 7:
		return SevHigh
	case s >= 4:
		return SevMedium
	case s > 0:
		return SevLow
	}
	return SevNone
}

// CVSS3 computes the base score of a CVSS v3.0/3.1 vector.
func CVSS3(vector string) (float64, bool) {
	parts := strings.Split(vector, "/")
	if len(parts) < 2 || !strings.HasPrefix(parts[0], "CVSS:3") {
		return 0, false
	}
	m := map[string]string{}
	for _, p := range parts[1:] {
		k, v, ok := strings.Cut(p, ":")
		if ok {
			m[k] = v
		}
	}
	pick := func(key string, vals map[string]float64) (float64, bool) {
		v, ok := vals[m[key]]
		return v, ok
	}
	av, ok1 := pick("AV", map[string]float64{"N": 0.85, "A": 0.62, "L": 0.55, "P": 0.2})
	ac, ok2 := pick("AC", map[string]float64{"L": 0.77, "H": 0.44})
	ui, ok3 := pick("UI", map[string]float64{"N": 0.85, "R": 0.62})
	cia := map[string]float64{"H": 0.56, "L": 0.22, "N": 0}
	c, ok4 := pick("C", cia)
	i, ok5 := pick("I", cia)
	a, ok6 := pick("A", cia)
	scope := m["S"]
	prVals := map[string]float64{"N": 0.85, "L": 0.62, "H": 0.27}
	if scope == "C" {
		prVals = map[string]float64{"N": 0.85, "L": 0.68, "H": 0.5}
	}
	pr, ok7 := pick("PR", prVals)
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7) || (scope != "U" && scope != "C") {
		return 0, false
	}
	iss := 1 - (1-c)*(1-i)*(1-a)
	var impact float64
	if scope == "U" {
		impact = 6.42 * iss
	} else {
		impact = 7.52*(iss-0.029) - 3.25*math.Pow(iss-0.02, 15)
	}
	expl := 8.22 * av * ac * pr * ui
	if impact <= 0 {
		return 0, true
	}
	if scope == "U" {
		return roundUp(math.Min(impact+expl, 10)), true
	}
	return roundUp(math.Min(1.08*(impact+expl), 10)), true
}

// roundUp is the CVSS v3.1 "Roundup" (smallest number with one decimal ≥ x).
func roundUp(x float64) float64 {
	n := int64(math.Round(x * 100000))
	if n%10000 == 0 {
		return float64(n) / 100000
	}
	return float64(n/10000+1) / 10
}

// ParseFloat is strconv.ParseFloat without the error (0 on failure).
func ParseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}
