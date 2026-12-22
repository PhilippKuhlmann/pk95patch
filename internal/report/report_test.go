package report

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"pk95patch/internal/model"
)

func sample(n int) Data {
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local)
	d := Data{Title: "Patch-Bericht November 2026", Instance: "Beispiel GmbH", From: from, To: from.AddDate(0, 1, 0),
		Created: from.AddDate(0, 1, 0).Add(6 * time.Hour), Version: "0.1.6",
		Hosts: n, HostsOK: n - 2, SecHosts: 1, SecPkgs: 4, EOLHosts: 1, Critical: 1, High: 2,
		Upgrades: 12, Failed: 1, Packages: 87, Reboots: 3, Restarts: 5,
		Attention: []Item{{"legacy01", "ohne Support: Ubuntu 18.04 · 4 Sicherheitsupdates offen (größer, Größe ÄÖÜ äöü ß „Zitat“ – Strich)"}}}
	for i := range n {
		h := Host{Name: fmt.Sprintf("web%02d", i), OS: "Debian GNU/Linux 12 (bookworm)", Policy: "Webserver", State: "Aktuell", Installed: 3}
		for k := range 40 {
			h.Changes = append(h.Changes, model.PkgChange{Name: fmt.Sprintf("libpaket%d-sehr-langer-name-der-umbricht-%d", k, i), From: "1.0-1", To: "1.0-2+deb12u1"})
		}
		d.Servers = append(d.Servers, h)
		d.Jobs = append(d.Jobs, Job{Time: from.Add(time.Duration(i) * time.Hour), Host: h.Name, Kind: "Installation", Trigger: "Richtlinie „Webserver“", Summary: "3 Pakete aktualisiert · 2 Dienste neu gestartet"})
	}
	return d
}

// checkPDF verifies the cross-reference table and returns the page count and the text.
func checkPDF(t *testing.T, b []byte) (int, string) {
	t.Helper()
	if !bytes.HasPrefix(b, []byte("%PDF-1.4")) || !bytes.HasSuffix(b, []byte("%%EOF\n")) {
		t.Fatal("not a PDF")
	}
	m := regexp.MustCompile(`startxref\n(\d+)\n`).FindSubmatch(b)
	if m == nil {
		t.Fatal("no startxref")
	}
	xref, _ := strconv.Atoi(string(m[1]))
	if !bytes.HasPrefix(b[xref:], []byte("xref\n")) {
		t.Fatalf("startxref %d does not point to xref", xref)
	}
	lines := strings.Split(string(b[xref:]), "\n")
	var count int
	fmt.Sscanf(lines[1], "0 %d", &count)
	for i := 1; i < count; i++ {
		off, _ := strconv.Atoi(lines[2+i][:10])
		if want := fmt.Sprintf("%d 0 obj", i); !bytes.HasPrefix(b[off:], []byte(want)) {
			t.Fatalf("object %d: offset %d points to %q", i, off, b[off:off+12])
		}
	}
	var text strings.Builder
	for _, s := range regexp.MustCompile(`(?s)stream\n(.*?)\nendstream`).FindAllSubmatch(b, -1) {
		r, err := zlib.NewReader(bytes.NewReader(s[1]))
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(r)
		text.Write(raw)
	}
	pages := len(regexp.MustCompile(`/Type /Page /Parent`).FindAll(b, -1))
	return pages, text.String()
}

func TestRender(t *testing.T) {
	b := Render(sample(8))
	if os.Getenv("REPORT_OUT2") != "" {
		_ = os.WriteFile(os.Getenv("REPORT_OUT2"), Render(sample(1)), 0o644)
	}
	pages, text := checkPDF(t, b)
	if pages < 3 {
		t.Errorf("pages = %d", pages)
	}
	for _, want := range []string{"Patch-Bericht November 2026", "Handlungsbedarf", fmt.Sprintf("Seite %d von %d", pages, pages), "Aktualisierte Pakete", "web07"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q", want)
		}
	}
	// umlauts in WinAnsi: "größer" → gr\366\337er
	if !strings.Contains(text, `gr\366\337er`) {
		t.Error("umlauts not encoded")
	}
	if os.Getenv("REPORT_OUT") != "" {
		_ = os.WriteFile(os.Getenv("REPORT_OUT"), b, 0o644)
	}
	// an empty installation renders too
	if p, _ := checkPDF(t, Render(Data{Title: "Patch-Bericht", From: time.Now(), To: time.Now(), Created: time.Now()})); p != 1 {
		t.Errorf("empty: %d pages", p)
	}
}

func TestTextHelpers(t *testing.T) {
	if w := width("Hallo", 10, false); w < 22 || w > 24 { // H722 a556 l222 l222 o556 = 2278
		t.Errorf("width = %v", w)
	}
	if s := fit("ein sehr langer Text", 10, false, 40); !strings.HasSuffix(s, "…") || width(s, 10, false) > 40 {
		t.Errorf("fit = %q", s)
	}
	for _, l := range wrap("Ein Satz mit einigen Wörtern und einemextremlangenwortdasnichtpasst", 10, false, 60) {
		if width(l, 10, false) > 60 {
			t.Errorf("line too wide: %q", l)
		}
	}
	// long texts from clients stay linear (audit 12/2026): 200 000 characters in well under a second
	long := strings.Repeat("x", 200000)
	start := time.Now()
	lines := wrap(long, 10, false, 60)
	if f := fit(long, 10, false, 60); time.Since(start) > 2*time.Second || len(lines) < 1000 || width(f, 10, false) > 60 || strings.Join(lines, "") != long {
		t.Errorf("long text: %d lines in %v", len(lines), time.Since(start))
	}
	if got := string(winAnsi("a→b €")); got != "a->b \x80" {
		t.Errorf("winAnsi = %q", got)
	}
	if got := pdfString([]byte("(a)\\")); got != `\(a\)\\` {
		t.Errorf("escape = %q", got)
	}
}

// Clients whose vulnerabilities nobody looked up are not reported as free of them.
func TestRenderUnassessed(t *testing.T) {
	d := sample(3)
	d.Critical, d.High, d.Unassessed, d.Servers[0].Unassessed = 0, 0, 1, true
	_, text := checkPDF(t, Render(d))
	if !strings.Contains(text, "k. A.") || !strings.Contains(text, "1 nicht abgeglichen") {
		t.Error("clients without a lookup are not marked")
	}
}
