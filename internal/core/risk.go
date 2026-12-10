package core

import (
	"context"
	"errors"
	"fmt"
	"log"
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
	Partial   bool            `json:"partial,omitempty"` // not every record could be loaded yet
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
	c.risks[id] = r
	c.mu.Unlock()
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

// RefreshRisk assesses all hosts again (button "Jetzt abgleichen").
func (c *Core) RefreshRisk() {
	for _, h := range c.Hosts() {
		c.queueRisk(h.ID)
	}
}

func (c *Core) riskWorker(ctx context.Context) {
	every := time.NewTicker(6 * time.Hour)
	defer every.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-every.C:
			c.RefreshRisk()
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
	// end of life: the operating system and every software with a product
	if prod, cyc := vuln.OSProduct(st.Inv.OS); prod != "" {
		r.OSProduct = prod
		if cycles, err := c.eolCycles(ctx, prod); err != nil {
			errs = append(errs, err.Error())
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
			} else if cy, ok := vuln.MatchCycle(cycles, sw.Upstream); ok {
				s := vuln.Judge(cy, now)
				s.Via = "upstream"
				upstream = &s
			}
		}
		switch {
		case !sw.Vendor && r.OS != nil:
			// from the distribution's archive: supported as long as the release is
			s := vuln.ViaDistro(upstream, *r.OS, sw.Cycle)
			sw.EOL = &s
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
		partial, err := c.osvAssess(ctx, eco, inv, r.Software)
		if err != nil {
			errs = append(errs, err.Error())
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
	prev := c.HostRisk(hostID)
	c.putRisk(hostID, r)
	if prev.Updated > 0 && prev.Online {
		c.riskAlerts(hostID, prev, r)
	}
}

func (c *Core) eolCycles(ctx context.Context, product string) ([]vuln.EOLCycle, error) {
	var cycles []vuln.EOLCycle
	if ok, _ := c.St.CacheGet("eol:"+product, ttlEOL, &cycles); ok {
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

// osvAssess fills the vulnerabilities of the software entries.
func (c *Core) osvAssess(ctx context.Context, eco string, inv hostscript.Inventory, sws []SoftwareRisk) (bool, error) {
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
	ids := map[string][]string{}
	var ask []string
	for _, k := range keys {
		var list []string
		if ok, _ := c.St.CacheGet("osvq:"+k, ttlQuery, &list); ok {
			ids[k] = list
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
				var list []string
				if ok, _ := c.St.CacheGet("osvq:"+k, 0, &list); ok {
					ids[k] = list
				}
			}
		} else {
			for i, k := range ask {
				list := res[i]
				if list == nil {
					list = []string{}
				}
				ids[k] = list
				_ = c.St.CachePut("osvq:"+k, list)
			}
		}
	}
	// records: cached or fetched (bounded, a few in parallel)
	var need []string
	seen := map[string]bool{}
	for _, k := range keys {
		for _, id := range ids[k] {
			if !seen[id] {
				seen[id] = true
				need = append(need, id)
			}
		}
	}
	recs, partial, err := c.records(ctx, need)
	if err != nil && firstErr == nil {
		firstErr = err
	}
	for _, k := range keys {
		ref := byKey[k]
		list := slices.Clone(ids[k])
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
			if f.Severity == vuln.SevNone {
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

// advisoryRank orders per-CVE records (0) before advisories (1).
func advisoryRank(id string) int {
	for _, p := range []string{"CVE-", "DEBIAN-CVE-", "UBUNTU-CVE-"} {
		if strings.HasPrefix(id, p) {
			return 0
		}
	}
	return 1
}

// records returns the OSV records for ids from the cache or the API.
func (c *Core) records(ctx context.Context, ids []string) (map[string]vuln.Record, bool, error) {
	out := map[string]vuln.Record{}
	var fetch []string
	for _, id := range ids {
		var r vuln.Record
		if ok, _ := c.St.CacheGet("osv:"+id, ttlRecord, &r); ok {
			out[id] = r
		} else {
			fetch = append(fetch, id)
		}
	}
	partial := false
	if len(fetch) > maxFetch {
		// keep stale copies of the rest, fetch them next time
		for _, id := range fetch[maxFetch:] {
			var r vuln.Record
			if ok, _ := c.St.CacheGet("osv:"+id, 0, &r); ok {
				out[id] = r
			}
		}
		fetch, partial = fetch[:maxFetch], true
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
	if firstErr != nil {
		partial = true
	}
	return out, partial, firstErr
}

// riskAlerts notifies about critical findings that became fixable and support ends reached
// since the previous assessment (never on the first one: that would flood a new host).
func (c *Core) riskAlerts(hostID string, prev, cur Risk) {
	h, err := c.Host(hostID)
	if err != nil {
		return
	}
	known := map[string]bool{}
	for _, sw := range prev.Software {
		for _, f := range sw.Vulns {
			if f.Fixed != "" && f.Severity == vuln.SevCritical {
				known[f.ID] = true
			}
		}
	}
	var lines []string
	for _, sw := range cur.Software {
		for _, f := range sw.Vulns {
			if f.Fixed == "" || f.Severity != vuln.SevCritical || known[f.ID] {
				continue
			}
			known[f.ID] = true
			lines = append(lines, fmt.Sprintf("%s in %s %s (behoben in %s)%s", f.ID, sw.Name, sw.Cycle, f.Fixed, prefix(" – ", f.Summary)))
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
		c.Alert("new_vuln", "critical", h.Name, title, strings.Join(lines, "\n")+"\nEin Update schließt sie.")
	}
	// support end: the operating system and the software, once per state change
	type eolItem struct{ name, state, date string }
	items := func(r Risk) map[string]eolItem {
		m := map[string]eolItem{}
		if r.OS != nil {
			m["os"] = eolItem{"Betriebssystem", r.OS.State, r.OS.EOL}
		}
		for _, sw := range r.Software {
			if sw.EOL != nil && sw.EOL.Via != "os" {
				m[sw.ID+" "+sw.Cycle] = eolItem{sw.Name + " " + sw.Cycle, sw.EOL.State, sw.EOL.EOL}
			}
		}
		return m
	}
	before, after := items(prev), items(cur)
	for k, it := range after {
		if it.state != vuln.EOLEnded && it.state != vuln.EOLSoon || before[k].state == it.state {
			continue
		}
		if it.state == vuln.EOLEnded {
			c.Alert("eol", "critical", h.Name, "Support beendet: "+it.name, "Seit "+it.date+" gibt es keine Sicherheitsupdates mehr.")
		} else {
			c.Alert("eol", "warning", h.Name, "Support endet bald: "+it.name, "Support bis "+it.date+" – Upgrade einplanen.")
		}
	}
}

func prefix(p, s string) string {
	if s == "" {
		return ""
	}
	return p + s
}
