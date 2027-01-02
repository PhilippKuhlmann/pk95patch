package core

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"pk95patch/internal/hostscript"
	"pk95patch/internal/store"
	"pk95patch/internal/vuln"
)

// SoftwareRisk is one piece of important software with its vulnerabilities and support state.
type SoftwareRisk struct {
	vuln.Found
	EOL     *vuln.EOLStatus `json:"eol,omitempty"`
	Vulns   []vuln.Finding  `json:"vulns"`
	Counts  map[string]int  `json:"counts"`  // findings per severity (without "none")
	Fixable int             `json:"fixable"` // findings with a fixed version
	// FixCounts: findings with a fixed version per severity (what an update closes).
	FixCounts map[string]int `json:"fix_counts"`
	// Checked: no findings really means "none known" (OSV answered and covers the package).
	Checked bool `json:"checked"`
}

// Risk is the assessment of a host (object "risk").
type Risk struct {
	Updated   int64           `json:"updated"`
	Online    bool            `json:"online"` // lookups were enabled
	Ecosystem string          `json:"ecosystem,omitempty"`
	OSProduct string          `json:"os_product,omitempty"`
	OS        *vuln.EOLStatus `json:"os,omitempty"`
	Software  []SoftwareRisk  `json:"software"`
	Error     string          `json:"error,omitempty"`
	// Partial: something is missing – OSV did not answer for a version, or not every record could
	// be loaded yet. Zero findings then mean nothing.
	Partial bool `json:"partial,omitempty"`
	// KnownVulns (critical with a fix) and KnownEOL (support state per item) are what notifications
	// compare with. They come from complete assessments; nil: there was none yet.
	KnownVulns []string          `json:"known_vulns"`
	KnownEOL   map[string]string `json:"known_eol"`
	// Docker: what the registries said about the images of the host's containers.
	Docker []ImageCheck `json:"docker,omitempty"`
}

func detectSoftware(inv hostscript.Inventory) []vuln.Found { return vuln.Detect(inv) }

// HostRisk loads the risk of a host (cached in memory: the lists poll it every few seconds).
func (c *Core) HostRisk(id string) Risk {
	c.mu.Lock()
	r, ok := c.risks[id]
	c.mu.Unlock()
	if ok {
		return r
	}
	if err := c.St.Get(kindRisk, id, &r); err != nil && !errors.Is(err, store.ErrNotFound) {
		log.Printf("risk %s: %v", id, err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if cur, ok := c.risks[id]; ok {
		return cur // assessed while we were reading: what we read is older
	}
	c.risks[id] = r
	return r
}

func (c *Core) putRisk(id string, r Risk) {
	if _, err := c.Host(id); err != nil {
		return // deleted meanwhile
	}
	if err := c.St.Put(kindRisk, id, r); err != nil {
		log.Printf("risk %s: %v", id, err)
		return
	}
	c.mu.Lock()
	c.risks[id] = r
	c.mu.Unlock()
}

func (c *Core) queueRisk(hostID string) {
	c.mu.Lock()
	if c.riskWant[hostID] {
		c.mu.Unlock()
		return
	}
	c.riskWant[hostID] = true
	c.mu.Unlock()
	select {
	case c.riskQ <- hostID:
	default:
		c.mu.Lock()
		delete(c.riskWant, hostID)
		c.mu.Unlock()
	}
}

// RefreshRisk assesses all hosts again with new answers (button "Jetzt abgleichen").
func (c *Core) RefreshRisk() {
	c.OSV.AskAgain()
	c.EOL.AskAgain()
	c.queueRisks()
}

func (c *Core) queueRisks() {
	for _, h := range c.Hosts() {
		c.queueRisk(h.ID)
	}
}

func (c *Core) riskWorker(ctx context.Context) {
	every := time.NewTicker(6 * time.Hour)
	defer every.Stop()
	retry := time.NewTicker(15 * time.Minute)
	defer retry.Stop()
	// stored by a version before 12/2026: without Checked, so everything would look not looked up
	for _, h := range c.Hosts() {
		if rk := c.HostRisk(h.ID); rk.Updated > 0 && rk.Online && rk.KnownVulns == nil {
			c.queueRisk(h.ID)
		}
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-every.C:
			c.queueRisks()
		case <-retry.C:
			for _, h := range c.Hosts() {
				if rk := c.HostRisk(h.ID); rk.Partial || rk.Error != "" {
					c.queueRisk(h.ID)
				}
			}
		case id := <-c.riskQ:
			c.mu.Lock()
			delete(c.riskWant, id)
			c.mu.Unlock()
			actx, cancel := context.WithTimeout(ctx, 10*time.Minute)
			c.Assess(actx, id)
			cancel()
		}
	}
}

// Cache lifetimes.
const (
	ttlEOL    = 24 * time.Hour
	ttlQuery  = 12 * time.Hour
	ttlRecord = 7 * 24 * time.Hour
	// ttlStale: without a new answer an older one still counts as complete for this long.
	ttlStale = 3 * 24 * time.Hour
	// maxFetch bounds the OSV records loaded per assessment; the rest follows next time.
	maxFetch = 400
)

// Assess looks up vulnerabilities and end-of-life data for one host and stores the result.
func (c *Core) Assess(ctx context.Context, hostID string) {
	if _, err := c.Host(hostID); err != nil {
		return
	}
	st := c.State(hostID)
	if st.Scanned == 0 {
		return
	}
	r := Risk{Updated: c.now().Unix(), Online: c.Settings().Online, Software: []SoftwareRisk{}}
	for _, f := range st.Software {
		r.Software = append(r.Software, SoftwareRisk{Found: f, Vulns: []vuln.Finding{}, Counts: map[string]int{}})
	}
	if !r.Online {
		c.putRisk(hostID, r)
		return
	}
	var errs []string
	now := c.now()
	prev := c.HostRisk(hostID)
	eolOK, osOK := true, true // every support date could be looked up
	// end of life: the operating system and every software with a product
	if prod, cyc := vuln.OSProduct(st.Inv.OS); prod != "" {
		r.OSProduct = prod
		if cycles, err := c.eolCycles(ctx, prod); err != nil {
			errs = append(errs, err.Error())
			eolOK, osOK = false, false
		} else if cy, ok := vuln.MatchCycle(cycles, cyc); ok {
			s := vuln.Judge(cy, now)
			r.OS = &s
		}
	}
	for i := range r.Software {
		sw := &r.Software[i]
		var upstream *vuln.EOLStatus
		if sw.EOLProduct != "" {
			cycles, err := c.eolCycles(ctx, sw.EOLProduct)
			if err != nil {
				errs = append(errs, err.Error())
				eolOK = false
			} else if cy, ok := vuln.MatchCycle(cycles, sw.Upstream); ok {
				s := vuln.Judge(cy, now)
				s.Via = "upstream"
				upstream = &s
			}
		}
		switch {
		case !sw.Vendor && sw.NoSource:
			sw.EOL = upstream // the distribution has dropped it
		case !sw.Vendor && r.OS != nil:
			// from the distribution's archive: supported as long as the release is
			s := vuln.ViaDistro(upstream, *r.OS, sw.Cycle)
			sw.EOL = &s
		case !sw.Vendor && !osOK:
			// the distribution decides, and its date is missing: upstream's would be wrong
		default:
			sw.EOL = upstream
		}
	}
	// vulnerabilities (OSV) for the ecosystems OSV covers
	eco := vuln.Ecosystem(st.Inv.OS)
	r.Ecosystem = eco
	if eco != "" {
		inv := st.Inv
		inv.Installed = c.packages(hostID)
		partial, err := c.osvAssess(ctx, eco, inv, r.Software, prev.Software)
		if err != nil {
			errs = append(errs, err.Error())
		}
		for i := range r.Software {
			r.Software[i].offer()
		}
		r.Partial = partial
	}
	if len(st.Inv.Docker) > 0 && c.Registry != nil {
		r.Docker = c.checkImages(ctx, st.Inv.Docker)
	}
	if len(errs) > 0 {
		slices.Sort(errs)
		r.Error = strings.Join(slices.Compact(errs), "; ")
	}
	alerts := riskNews(prev, &r, eolOK)
	c.putRisk(hostID, r)
	if h, err := c.Host(hostID); err == nil {
		for _, a := range alerts {
			c.Alert(a.kind, a.severity, h.Name, a.title, a.body)
		}
	}
}

func (c *Core) eolCycles(ctx context.Context, product string) ([]vuln.EOLCycle, error) {
	var cycles []vuln.EOLCycle
	if ok, _ := c.St.CacheGet("eol:"+product, c.EOL.MaxAge(ttlEOL), &cycles); ok {
		return cycles, nil
	}
	cycles, err := c.EOL.Product(ctx, product)
	if err != nil {
		// a stale copy is better than nothing
		if ok, _ := c.St.CacheGet("eol:"+product, 0, &cycles); ok {
			return cycles, nil
		}
		return nil, err
	}
	_ = c.St.CachePut("eol:"+product, cycles)
	return cycles, nil
}

// queryOf returns the OSV query of a software entry (ok false: nothing to ask).
func queryOf(eco string, inv hostscript.Inventory, f vuln.Found) (vuln.Query, bool) {
	q := vuln.Query{Ecosystem: eco}
	src := vuln.UsesSourceNames(eco)
	if len(f.Packages) == 0 {
		return q, false // web applications: no package of the distribution
	}
	if f.ID == "kernel" {
		// OSV lists well over 1000 records per kernel version; the kernel is judged by its
		// security updates and support end instead.
		return q, false
	}
	if src {
		q.Name, q.Version = f.Source, f.SourceVersion
	} else {
		q.Name, q.Version = f.Packages[0], f.Version
		for _, p := range f.Packages { // the package the version belongs to
			for _, ip := range inv.Installed {
				if ip.Name == p && ip.Version == f.Version {
					q.Name = p
				}
			}
		}
	}
	return q, q.Name != "" && q.Version != ""
}

// osvAssess fills the vulnerabilities of the software entries. Where OSV does not answer, an entry
// keeps the findings of prev, the assessment before. It reports whether something is missing.
func (c *Core) osvAssess(ctx context.Context, eco string, inv hostscript.Inventory, sws, prev []SoftwareRisk) (bool, error) {
	type ref struct {
		q   vuln.Query
		idx []int
	}
	byKey := map[string]*ref{}
	var keys []string
	for i := range sws {
		q, ok := queryOf(eco, inv, sws[i].Found)
		if !ok {
			continue
		}
		k := q.Ecosystem + "|" + q.Name + "|" + q.Version
		if byKey[k] == nil {
			byKey[k] = &ref{q: q}
			keys = append(keys, k)
		}
		byKey[k].idx = append(byKey[k].idx, i)
	}
	// "osvq2:": the answers with the time each record changed ("osvq:" had only the IDs)
	hits := map[string][]vuln.Hit{}
	partial := false
	var ask []string
	for _, k := range keys {
		var list []vuln.Hit
		if ok, _ := c.St.CacheGet("osvq2:"+k, c.OSV.MaxAge(ttlQuery), &list); ok {
			hits[k] = list
		} else {
			ask = append(ask, k)
		}
	}
	var firstErr error
	if len(ask) > 0 {
		qs := make([]vuln.Query, len(ask))
		for i, k := range ask {
			qs[i] = byKey[k].q
		}
		res, err := c.OSV.QueryBatch(ctx, qs)
		if err != nil {
			firstErr = err
			for _, k := range ask { // stale answers are better than none
				var list []vuln.Hit
				if ok, _ := c.St.CacheGet("osvq2:"+k, ttlStale, &list); ok {
					hits[k] = list
				} else {
					partial = true
					if ok, _ := c.St.CacheGet("osvq2:"+k, 0, &list); ok {
						hits[k] = list
					}
				}
			}
		} else {
			for i, k := range ask {
				list := res[i]
				if list == nil {
					list = []vuln.Hit{}
				}
				hits[k] = list
				_ = c.St.CachePut("osvq2:"+k, list)
			}
		}
	}
	// records: cached or fetched (bounded, a few in parallel)
	var need []vuln.Hit
	seen := map[string]bool{}
	for _, k := range keys {
		for _, h := range hits[k] {
			if !seen[h.ID] {
				seen[h.ID] = true
				need = append(need, h)
			}
		}
	}
	recs, err := c.records(ctx, need)
	if err != nil && firstErr == nil {
		firstErr = err
	}
	for _, k := range keys {
		ref := byKey[k]
		if _, ok := hits[k]; !ok {
			for _, i := range ref.idx {
				keepFindings(&sws[i], prev)
			}
			continue
		}
		list, complete := make([]string, 0, len(hits[k])), true
		for _, h := range hits[k] {
			list = append(list, h.ID)
			if _, ok := recs[h.ID]; !ok {
				complete, partial = false, true
			}
		}
		// per-CVE records first, so advisories covering the same CVEs can be dropped
		slices.SortStableFunc(list, func(a, b string) int { return advisoryRank(a) - advisoryRank(b) })
		found := map[string]*vuln.Finding{}
		var order []string
		for _, id := range list {
			r, ok := recs[id]
			if !ok || r.Withdrawn != "" {
				continue
			}
			f := vuln.Assess(r, eco, ref.q.Name)
			if f.Severity == vuln.SevNone || vuln.OtherStream(r, f, ref.q.Name, sws[ref.idx[0]].Upstream) {
				continue
			}
			if advisoryRank(id) > 0 {
				covered := true
				for _, cve := range vuln.CVEsOf(r) {
					if found[cve] == nil {
						covered = false
					}
				}
				if covered && len(vuln.CVEsOf(r)) > 0 {
					// the advisory still tells the fixed version of its CVEs
					for _, cve := range vuln.CVEsOf(r) {
						if found[cve].Fixed == "" {
							found[cve].Fixed = f.Fixed
						}
					}
					continue
				}
			}
			if old := found[f.ID]; old != nil {
				old.IDs = append(old.IDs, f.IDs...)
				if vuln.SevRank(f.Severity) > vuln.SevRank(old.Severity) {
					old.Severity, old.Score = f.Severity, f.Score
				}
				if old.Fixed == "" {
					old.Fixed = f.Fixed
				}
				continue
			}
			ff := f
			found[f.ID] = &ff
			order = append(order, f.ID)
		}
		out := make([]vuln.Finding, 0, len(order))
		for _, id := range order {
			out = append(out, *found[id])
		}
		slices.SortStableFunc(out, func(a, b vuln.Finding) int {
			if (a.Fixed != "") != (b.Fixed != "") {
				if a.Fixed != "" {
					return -1
				}
				return 1
			}
			if d := vuln.SevRank(b.Severity) - vuln.SevRank(a.Severity); d != 0 {
				return d
			}
			if a.Score != b.Score {
				if a.Score > b.Score {
					return -1
				}
				return 1
			}
			return strings.Compare(b.ID, a.ID)
		})
		for _, i := range ref.idx {
			sw := &sws[i]
			sw.Vulns = out
			sw.Checked = len(out) > 0 || complete && vuln.Covered(eco, sw.Found)
			sw.Counts, sw.FixCounts = map[string]int{}, map[string]int{}
			sw.Fixable = 0
			for _, f := range out {
				sw.Counts[f.Severity]++
				if f.Fixed != "" {
					sw.Fixable++
					sw.FixCounts[f.Severity]++
				}
			}
		}
	}
	return partial, firstErr
}

// offer sorts the findings by what an update can close here: a package no source offers any more
// (NoSource) gets none, whatever the distribution has fixed. Kept findings (keepFindings) may come
// from a time when that was different.
func (sw *SoftwareRisk) offer() {
	moved := false
	vs := slices.Clone(sw.Vulns) // entries of the same source share the list
	for i := range vs {
		switch f := &vs[i]; {
		case sw.NoSource && f.Fixed != "":
			f.Fixed, f.Unoffered, moved = "", f.Fixed, true
		case !sw.NoSource && f.Unoffered != "":
			f.Fixed, f.Unoffered, moved = f.Unoffered, "", true
		}
	}
	if !moved {
		return
	}
	sw.Vulns, sw.Fixable, sw.FixCounts = vs, 0, map[string]int{}
	for _, f := range vs {
		if f.Fixed != "" {
			sw.Fixable++
			sw.FixCounts[f.Severity]++
		}
	}
}

// keepFindings copies the findings of the same installed version from the assessment before.
func keepFindings(sw *SoftwareRisk, prev []SoftwareRisk) {
	for _, p := range prev {
		if p.ID == sw.ID && p.Source == sw.Source && p.SourceVersion == sw.SourceVersion && p.Version == sw.Version && p.Vulns != nil {
			sw.Vulns, sw.Counts, sw.FixCounts, sw.Fixable, sw.Checked = p.Vulns, p.Counts, p.FixCounts, p.Fixable, p.Checked
			return
		}
	}
}

// advisoryRank orders per-CVE records (0) before advisories (1).
func advisoryRank(id string) int {
	for _, p := range []string{"CVE-", "DEBIAN-CVE-", "UBUNTU-CVE-"} {
		if strings.HasPrefix(id, p) {
			return 0
		}
	}
	return 1
}

// records returns the OSV records of hits from the cache or the API, as far as they can be loaded.
func (c *Core) records(ctx context.Context, hits []vuln.Hit) (map[string]vuln.Record, error) {
	out := map[string]vuln.Record{}
	var fetch []string
	for _, h := range hits {
		var r vuln.Record
		ok, _ := c.St.CacheGet("osv:"+h.ID, ttlRecord, &r)
		if ok && changedSince(h.Modified, r.Modified) {
			// changed since we loaded it (often: the fix is out). Loaded a moment ago the service
			// itself is behind: do not ask over and over.
			ok, _ = c.St.CacheGet("osv:"+h.ID, time.Hour, &r)
		}
		if ok {
			out[h.ID] = r
		} else {
			fetch = append(fetch, h.ID)
		}
	}
	if len(fetch) > maxFetch {
		// keep stale copies of the rest, fetch them next time
		for _, id := range fetch[maxFetch:] {
			var r vuln.Record
			if ok, _ := c.St.CacheGet("osv:"+id, 0, &r); ok {
				out[id] = r
			}
		}
		fetch = fetch[:maxFetch]
	}
	var mu sync.Mutex
	var firstErr error
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for _, id := range fetch {
		wg.Add(1)
		sem <- struct{}{}
		go func(id string) {
			defer wg.Done()
			defer func() { <-sem }()
			r, err := c.OSV.Get(ctx, id)
			mu.Lock()
			defer mu.Unlock()
			if errors.Is(err, vuln.ErrNoRecord) {
				// listed but gone: shown without details, not as a gap that never closes
				out[id] = vuln.Record{ID: id}
				return
			}
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				var old vuln.Record
				if ok, _ := c.St.CacheGet("osv:"+id, 0, &old); ok {
					out[id] = old
				}
				return
			}
			out[id] = r
			_ = c.St.CachePut("osv:"+id, r)
		}(id)
	}
	wg.Wait()
	return out, firstErr
}

// changedSince reports whether listed is a later time than loaded (RFC 3339; false when unknown).
func changedSince(listed, loaded string) bool {
	l, err := time.Parse(time.RFC3339, listed)
	if err != nil {
		return false
	}
	r, err := time.Parse(time.RFC3339, loaded)
	return err != nil || l.After(r)
}

type riskAlert struct{ kind, severity, title, body string }

// supportItem is something whose support ends: the operating system or a program.
type supportItem struct{ name, state, date string }

func supportItems(r Risk) map[string]supportItem {
	m := map[string]supportItem{}
	if r.OS != nil {
		m["os"] = supportItem{"Betriebssystem", r.OS.State, r.OS.EOL}
	}
	for _, sw := range r.Software {
		if sw.EOL != nil && sw.EOL.Via != "os" {
			m[sw.ID+" "+sw.Cycle] = supportItem{sw.Name + " " + sw.Cycle, sw.EOL.State, sw.EOL.EOL}
		}
	}
	return m
}

func urgent(f vuln.Finding) bool { return f.Fixed != "" && f.Severity == vuln.SevCritical }

// riskKnown returns what the assessment prev already knew (nil: nothing to compare with).
func riskKnown(prev Risk) ([]string, map[string]string) {
	if prev.KnownVulns != nil || prev.KnownEOL != nil || prev.Updated == 0 || !prev.Online || prev.Partial || prev.Error != "" {
		return prev.KnownVulns, prev.KnownEOL
	}
	// stored by a version before 12/2026: complete, but without the lists
	vulns, eol := []string{}, map[string]string{}
	for _, sw := range prev.Software {
		for _, f := range sw.Vulns {
			if urgent(f) {
				vulns = append(vulns, f.ID)
			}
		}
	}
	for k, it := range supportItems(prev) {
		eol[k] = it.state
	}
	return vulns, eol
}

// riskNews returns the notifications about critical findings that became fixable and support ends
// reached, and notes in cur what is known now. The first complete assessment only takes notes
// (it would flood a new host), and what a failed lookup leaves out is not forgotten: it would be
// "new" again afterwards.
func riskNews(prev Risk, cur *Risk, eolOK bool) []riskAlert {
	var out []riskAlert
	known, knownEOL := riskKnown(prev)
	now := []string{}
	var lines []string
	for _, sw := range cur.Software {
		for _, f := range sw.Vulns {
			if !urgent(f) || slices.Contains(now, f.ID) {
				continue
			}
			now = append(now, f.ID)
			if known != nil && !slices.Contains(known, f.ID) {
				lines = append(lines, fmt.Sprintf("%s in %s %s (behoben in %s)%s", f.ID, sw.Name, sw.Cycle, f.Fixed, prefix(" – ", f.Summary)))
			}
		}
	}
	switch {
	case !cur.Partial:
		cur.KnownVulns = now
	case known != nil:
		cur.KnownVulns = slices.Clone(known)
		for _, id := range now {
			if !slices.Contains(known, id) {
				cur.KnownVulns = append(cur.KnownVulns, id)
			}
		}
	}
	if len(lines) > 0 {
		title := "Neue kritische Sicherheitslücke"
		if len(lines) > 1 {
			title = fmt.Sprintf("%d neue kritische Sicherheitslücken", len(lines))
		}
		if len(lines) > 10 {
			lines = append(lines[:10], fmt.Sprintf("… und %d weitere", len(lines)-10))
		}
		out = append(out, riskAlert{"new_vuln", "critical", title, strings.Join(lines, "\n") + "\nEin Update schließt sie."})
	}
	// support end: the operating system and the software, once per state change
	items := supportItems(*cur)
	for _, k := range slices.Sorted(maps.Keys(items)) {
		it := items[k]
		if knownEOL == nil || it.state != vuln.EOLEnded && it.state != vuln.EOLSoon || knownEOL[k] == it.state {
			continue
		}
		if it.state == vuln.EOLEnded {
			out = append(out, riskAlert{"eol", "critical", "Support beendet: " + it.name, "Seit " + it.date + " gibt es keine Sicherheitsupdates mehr."})
		} else {
			out = append(out, riskAlert{"eol", "warning", "Support endet bald: " + it.name, "Support bis " + it.date + " – Upgrade einplanen."})
		}
	}
	if eolOK || knownEOL != nil {
		cur.KnownEOL = map[string]string{}
		if !eolOK {
			maps.Copy(cur.KnownEOL, knownEOL)
		}
		for k, it := range items {
			cur.KnownEOL[k] = it.state
		}
	}
	return out
}

func prefix(p, s string) string {
	if s == "" {
		return ""
	}
	return p + s
}
