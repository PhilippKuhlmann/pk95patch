//go:build ignore

// gen writes lookups.json.gz, the answers of OSV.dev and endoflife.date for the simulated hosts, as
// the public demo (PK95_DEMO) uses them instead of asking. They come from the cache of a development
// demo (make demo) that has assessed all its hosts; change the versions in demo.go, then run
//
//	go run internal/fake/samples/gen.go data/demo/pk95patch.db
//
// Only what the assessment reads is kept (vuln.Assess): one line of text per record and the
// affected packages that were asked for.
package main

import (
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"log"
	"os"
	"strings"

	_ "modernc.org/sqlite"
)

type event map[string]string

type record struct {
	ID        string   `json:"id"`
	Summary   string   `json:"summary,omitempty"`
	Details   string   `json:"details,omitempty"`
	Aliases   []string `json:"aliases,omitempty"`
	Upstream  []string `json:"upstream,omitempty"`
	Published string   `json:"published,omitempty"`
	Modified  string   `json:"modified,omitempty"`
	Withdrawn string   `json:"withdrawn,omitempty"`
	Severity  []any    `json:"severity,omitempty"`
	Affected  []struct {
		Package struct {
			Name      string `json:"name"`
			Ecosystem string `json:"ecosystem"`
		} `json:"package"`
		Ranges []struct {
			Type   string  `json:"type,omitempty"`
			Events []event `json:"events"`
		} `json:"ranges,omitempty"`
		EcosystemSpecific map[string]any `json:"ecosystem_specific,omitempty"`
	} `json:"affected,omitempty"`
	DatabaseSpecific map[string]any `json:"database_specific,omitempty"`
}

func keep(m map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	for _, k := range keys {
		if s, ok := m[k].(string); ok {
			out[k] = s
		}
	}
	return out
}

func line(s string, n int) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + " …"
	}
	return s
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: go run internal/fake/samples/gen.go DATABASE")
	}
	db, err := sql.Open("sqlite", "file:"+os.Args[1]+"?mode=ro")
	if err != nil {
		log.Fatal(err)
	}
	rows, err := db.Query("SELECT key, value FROM cache WHERE key LIKE 'eol:%' OR key LIKE 'osv:%' OR key LIKE 'osvq2:%' ORDER BY key")
	if err != nil {
		log.Fatal(err)
	}
	out := struct {
		EOL     map[string][]map[string]any `json:"eol"`
		Queries map[string][]string         `json:"queries"` // "ecosystem|package|version" → ids
		Records map[string]record           `json:"records"`
	}{map[string][]map[string]any{}, map[string][]string{}, map[string]record{}}
	raw := map[string]record{}
	asked := map[string]bool{} // "ecosystem|package"
	for rows.Next() {
		var key, val string
		if err := rows.Scan(&key, &val); err != nil {
			log.Fatal(err)
		}
		kind, name, _ := strings.Cut(key, ":")
		var err error
		switch kind {
		case "eol":
			var l []map[string]any
			err = json.Unmarshal([]byte(val), &l)
			for _, c := range l { // the name the service uses (vuln.rawCycle)
				if v, ok := c["extended"]; ok {
					c["extendedSupport"] = v
					delete(c, "extended")
				}
			}
			out.EOL[name] = l
		case "osvq2":
			var l []struct {
				ID string `json:"id"`
			}
			err = json.Unmarshal([]byte(val), &l)
			out.Queries[name] = []string{}
			for _, h := range l {
				out.Queries[name] = append(out.Queries[name], h.ID)
			}
			f := strings.Split(name, "|")
			asked[f[0]+"|"+f[1]] = true
		case "osv":
			var r record
			err = json.Unmarshal([]byte(val), &r)
			raw[name] = r
		}
		if err != nil {
			log.Fatalf("%s: %v", key, err)
		}
	}
	if err := rows.Err(); err != nil {
		log.Fatal(err)
	}
	for q, ids := range out.Queries {
		for _, id := range ids {
			r, ok := raw[id]
			if !ok {
				log.Fatalf("%s: record %s is missing – let the demo finish its assessment", q, id)
			}
			r.Summary, r.Details = line(r.Summary, 160), line(r.Details, 160)
			if r.Summary != "" {
				r.Details = ""
			}
			r.DatabaseSpecific = keep(r.DatabaseSpecific, "severity")
			aff := r.Affected
			r.Affected = nil
			for _, a := range aff {
				if asked[a.Package.Ecosystem+"|"+a.Package.Name] {
					a.EcosystemSpecific = keep(a.EcosystemSpecific, "urgency", "priority")
					r.Affected = append(r.Affected, a)
				}
			}
			out.Records[id] = r
		}
	}
	f, err := os.Create("internal/fake/samples/lookups.json.gz")
	if err != nil {
		log.Fatal(err)
	}
	z, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	if err := json.NewEncoder(z).Encode(out); err != nil {
		log.Fatal(err)
	}
	if err := z.Close(); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	log.Printf("%d products, %d queries, %d records", len(out.EOL), len(out.Queries), len(out.Records))
}
