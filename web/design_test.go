package web

import (
	"io/fs"
	"path"
	"regexp"
	"strings"
	"testing"
)

// ours returns the files of the web UI that are not part of the PK95 Design copy.
func ours(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	entries, err := fs.ReadDir(FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			if e.Name() != "ui" {
				t.Errorf("folder %q: fonts, logos and drawings come from ui/", e.Name())
			}
			continue
		}
		if e.Name() == "OFL.txt" { // the licence of the font
			continue
		}
		b, err := fs.ReadFile(FS, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = string(b)
	}
	return files
}

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(FS, name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var (
	reHex     = regexp.MustCompile(`#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b`)
	reEntity  = regexp.MustCompile(`&#x?[0-9a-fA-F]+;`)
	reColour  = regexp.MustCompile(`\b(?:rgba?|hsla?|oklch)\(`)
	reVar     = regexp.MustCompile(`var\((--[\w-]+)`)
	reVarDef  = regexp.MustCompile(`(--[\w-]+)["']?\s*[:,]`)
	reClass   = regexp.MustCompile(`class="([^"$]*)`)
	rePkClass = regexp.MustCompile(`\bpk-[a-z][\w-]*`)
)

// The look comes from PK95 Design: colours only as its variables, no classes and no files of
// the kit used before.
func TestOnlyPK95Design(t *testing.T) {
	files := ours(t)
	ui := read(t, "ui/tokens.css") + read(t, "ui/components.css")
	defined := map[string]bool{}
	for _, m := range reVarDef.FindAllStringSubmatch(ui+files["patch.css"], -1) {
		defined[m[1]] = true
	}
	for name, text := range files {
		if x := reHex.FindString(reEntity.ReplaceAllString(text, "")); x != "" {
			t.Errorf("%s: colour %s, use var(--pk-…)", name, x)
		}
		if x := reColour.FindString(text); x != "" {
			t.Errorf("%s: colour %s…), use var(--pk-…)", name, x)
		}
		if path.Ext(name) == ".css" {
			for _, m := range reVar.FindAllStringSubmatch(text, -1) {
				if strings.HasPrefix(m[1], "--pk-") && !defined[m[1]] {
					t.Errorf("%s: %s does not exist", name, m[1])
				}
			}
			continue
		}
		for _, m := range reClass.FindAllStringSubmatch(text, -1) {
			for _, c := range strings.Fields(m[1]) {
				if c != "pk" && c != "red" && !strings.HasPrefix(c, "pk-") && !strings.HasPrefix(c, "pa-") && !strings.HasPrefix(c, "mo-") {
					t.Errorf("%s: class %q is neither from PK95 Design (pk-) nor ours (pa-, mo-)", name, c)
				}
			}
		}
	}
	for _, old := range []string{"style.css", "theme.js", "logo.svg"} {
		if _, ok := files[old]; ok {
			t.Errorf("%s belongs to the old kit", old)
		}
	}
}

// Every class of the package that we write exists there: a typo or a class dropped by an update
// would go unnoticed.
func TestClassesExist(t *testing.T) {
	known := map[string]bool{}
	for _, c := range rePkClass.FindAllString(read(t, "ui/components.css")+read(t, "ui/pk95-ui.js"), -1) {
		known[c] = true
	}
	for name, text := range ours(t) {
		if path.Ext(name) == ".css" {
			continue
		}
		for _, m := range reClass.FindAllStringSubmatchIndex(text, -1) {
			words := strings.Fields(text[m[2]:m[3]])
			cut := m[3] < len(text) && text[m[3]] == '$' && !strings.HasSuffix(text[m[2]:m[3]], " ")
			for i, c := range words {
				if strings.HasPrefix(c, "pk-") && !known[c] && !(cut && i == len(words)-1) {
					t.Errorf("%s: %q is not in PK95 Design", name, c)
				}
			}
		}
	}
}

// Every class of our own that is written has a rule in patch.css, and no rule is left over.
func TestOwnClassesHaveRules(t *testing.T) {
	re := regexp.MustCompile(`\b(?:pa|mo)-[a-z][\w-]*`)
	used, css := map[string]bool{}, map[string]bool{}
	for name, text := range ours(t) {
		for _, c := range re.FindAllString(text, -1) {
			if path.Ext(name) == ".css" {
				css[c] = true
			} else {
				used[c] = true
			}
		}
	}
	for c := range used {
		if !css[c] {
			t.Errorf("%s has no rule in patch.css", c)
		}
	}
	for c := range css {
		if !used[c] {
			t.Errorf("%s in patch.css is not used", c)
		}
	}
}

// index.html loads every script and style sheet, each with ?v= (replaced by the hash of all files).
// TestHostFilters: every filter of the client list has a rule, and every link to one names a filter that exists.
func TestHostFilters(t *testing.T) {
	read := func(name string) string {
		b, err := FS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	hosts := read("hosts.js")
	_, list, _ := strings.Cut(hosts, "const HFILTERS = [")
	list, _, _ = strings.Cut(list, "\n")
	_, rules, _ := strings.Cut(hosts, "const HMATCH = {")
	rules, _, _ = strings.Cut(rules, "\n};")
	known := map[string]bool{}
	for _, m := range regexp.MustCompile(`\["([a-z]+)", "`).FindAllStringSubmatch(list, -1) {
		known[m[1]] = true
		if m[1] != "all" && !strings.Contains(rules, "\n  "+m[1]+": ") {
			t.Errorf("filter %q has no rule in HMATCH", m[1])
		}
	}
	links := 0
	for _, name := range []string{"app.js", "overview.js", "host.js", "software.js", "policies.js", "activity.js"} {
		for _, m := range regexp.MustCompile(`/hosts\?filter=([a-z]+)`).FindAllStringSubmatch(read(name), -1) {
			links++
			if !known[m[1]] {
				t.Errorf("%s links to the unknown filter %q", name, m[1])
			}
		}
	}
	if len(known) < 5 || links < 5 {
		t.Fatalf("found only %d filters and %d links", len(known), links)
	}
}

func TestIndexLoadsEverything(t *testing.T) {
	index := read(t, "index.html")
	for name := range ours(t) {
		if name != "index.html" && !strings.Contains(index, `"/`+name+`?v=0"`) {
			t.Errorf("index.html does not load %s?v=0", name)
		}
	}
	for _, m := range regexp.MustCompile(`(?:src|href)="(/[^"]+\.(?:js|css)[^"]*)"`).FindAllStringSubmatch(index, -1) {
		file, ok := strings.CutSuffix(m[1], "?v=0")
		if _, err := fs.Stat(FS, strings.TrimPrefix(file, "/")); err != nil || !ok {
			t.Errorf("%s: missing, or without ?v=0", m[1])
		}
	}
}
