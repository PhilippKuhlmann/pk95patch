package report

import (
	"fmt"
	"strings"
	"time"

	"pk95patch/internal/model"
)

// Data is the content of a patch report (filled by core.ReportData).
type Data struct {
	Title    string // "Patch-Bericht November 2026"
	Instance string // name of the installation (may be empty)
	From, To time.Time
	Created  time.Time
	Version  string
	// Now: the state when the report was made.
	Hosts, HostsOK, SecHosts, SecPkgs, RebootHosts, EOLHosts, Critical, High int
	// Unassessed: clients whose vulnerabilities are not (completely) known.
	Unassessed int
	// In the period.
	Upgrades, Failed, Packages, Reboots, Restarts int
	Servers                                       []Host
	Jobs                                          []Job
	Attention                                     []Item
}

// Host is one row of the server table, with the packages changed in the period.
type Host struct {
	Name, OS, Policy, State string
	Installed               int // packages changed in the period
	Open, OpenSec           int
	Critical, High          int
	Unassessed              bool // vulnerabilities not looked up (completely)
	Reboot                  bool
	Support                 string // "", "endet bald", "abgelaufen"
	Changes                 []model.PkgChange
}

// Job is an installation, reboot or service restart in the period.
type Job struct {
	Time                         time.Time
	Host, Kind, Trigger, Summary string
	Failed                       bool
}

// Item is an open point ("Handlungsbedarf").
type Item struct{ Host, Text string }

var (
	cBrand  = hex("#1f3d6e")
	cAccent = hex("#1f73d6")
	cInk    = hex("#111827")
	cMuted  = hex("#6b7280")
	cLine   = hex("#e5e7eb")
	cZebra  = hex("#f9fafb")
	cHead   = hex("#eef7ff")
	cGreen  = hex("#166534")
	cAmber  = hex("#b45309")
	cRed    = hex("#b91c1c")
	cWhite  = rgb{1, 1, 1}
)

const (
	margin = 42.0
	bottom = pageH - 50
)

type doc struct {
	pdf
	y float64
}

func (d *doc) newPage() {
	d.addPage()
	d.y = margin
}

// need starts a new page unless h points fit; it reports whether it did.
func (d *doc) need(h float64) bool {
	if d.y+h > bottom {
		d.newPage()
		return true
	}
	return false
}

func (d *doc) heading(s string) {
	d.need(80)
	d.y += 14
	d.text(margin, d.y+12, 13, true, cBrand, s)
	d.y += 20
	d.line(margin, d.y, pageW-margin, d.y, 0.8, cAccent)
	d.y += 10
}

func (d *doc) para(s string, size float64, c rgb) {
	for _, l := range wrap(s, size, false, pageW-2*margin) {
		d.need(size * 1.45)
		d.text(margin, d.y+size, size, false, c, l)
		d.y += size * 1.45
	}
}

type col struct {
	title string
	w     float64 // share of the width
	right bool
}

type cell struct {
	text string
	bold bool
	c    *rgb
}

func plain(s string) cell { return cell{text: s} }

// table draws rows with a header that repeats on every page; cells wrap (at most three
// lines, the rest is cut with "…").
func (d *doc) table(cols []col, rows [][]cell) {
	const size, lh, pad = 8.0, 10.5, 4.0
	total := pageW - 2*margin
	ws := make([]float64, len(cols))
	sum := 0.0
	for _, c := range cols {
		sum += c.w
	}
	for i, c := range cols {
		ws[i] = c.w / sum * total
	}
	header := func() {
		d.rect(margin, d.y, total, lh+2*pad, cHead)
		x := margin
		for i, c := range cols {
			t := fit(c.title, size, true, ws[i]-2*pad)
			tx := x + pad
			if c.right {
				tx = x + ws[i] - pad - width(t, size, true)
			}
			d.text(tx, d.y+pad+size, size, true, cBrand, t)
			x += ws[i]
		}
		d.y += lh + 2*pad
	}
	d.need(3 * (lh + 2*pad))
	header()
	for ri, r := range rows {
		lines := make([][]string, len(cols))
		n := 1
		for i := range cols {
			if i >= len(r) {
				break
			}
			c := r[i]
			ls := wrap(c.text, size, c.bold, ws[i]-2*pad)
			if len(ls) > 3 {
				ls = append(ls[:2], fit(strings.Join(ls[2:], " "), size, c.bold, ws[i]-2*pad))
			}
			lines[i] = ls
			n = max(n, len(ls))
		}
		h := float64(n)*lh + 2*pad
		if d.need(h) {
			header()
		}
		if ri%2 == 1 {
			d.rect(margin, d.y, total, h, cZebra)
		}
		x := margin
		for i, ls := range lines {
			if i >= len(r) {
				break
			}
			c := r[i]
			color := cInk
			if c.c != nil {
				color = *c.c
			}
			for li, l := range ls {
				tx := x + pad
				if cols[i].right {
					tx = x + ws[i] - pad - width(l, size, c.bold)
				}
				d.text(tx, d.y+pad+size+float64(li)*lh, size, c.bold, color, l)
			}
			x += ws[i]
		}
		d.y += h
		d.line(margin, d.y, pageW-margin, d.y, 0.4, cLine)
	}
	d.y += 6
}

// tiles draws a row of key figures: value, label, hint.
func (d *doc) tiles(items [][3]string, colors []rgb) {
	const h, gap = 52.0, 8.0
	d.need(h + 10)
	w := (pageW - 2*margin - gap*float64(len(items)-1)) / float64(len(items))
	for i, it := range items {
		x := margin + float64(i)*(w+gap)
		d.rect(x, d.y, w, h, cZebra)
		d.rect(x, d.y, 3, h, colors[i])
		d.text(x+10, d.y+24, 18, true, colors[i], it[0])
		d.text(x+10, d.y+37, 8, true, cInk, fit(it[1], 8, true, w-14))
		d.text(x+10, d.y+47, 7, false, cMuted, fit(it[2], 7, false, w-14))
	}
	d.y += h + gap
}

func dateDE(t time.Time) string { return t.Format("02.01.2006") }

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Render returns the report as PDF.
func Render(r Data) []byte {
	d := &doc{}
	d.newPage()
	// header band
	d.rect(0, 0, pageW, 92, cBrand)
	d.text(margin, 34, 9, true, hex("#8ecdff"), "PK95 PATCH")
	d.text(margin, 60, 22, true, cWhite, r.Title)
	sub := "Zeitraum " + dateDE(r.From) + " – " + dateDE(r.To.Add(-time.Second))
	if r.Instance != "" {
		sub = r.Instance + " · " + sub
	}
	d.text(margin, 78, 9, false, hex("#d9edff"), sub)
	d.y = 112

	d.text(margin, d.y, 8, true, cMuted, "IM ZEITRAUM")
	d.y += 8
	failColor := cGreen
	if r.Failed > 0 {
		failColor = cRed
	}
	d.tiles([][3]string{
		{fmt.Sprint(r.Packages), "Pakete aktualisiert", plural(r.Upgrades, "Installation", "Installationen")},
		{fmt.Sprint(r.Failed), "Fehlgeschlagen", "Aufträge im Zeitraum"},
		{fmt.Sprint(r.Reboots), "Neustarts", plural(r.Restarts, "Dienst", "Dienste") + " neu gestartet"},
		{fmt.Sprint(r.Hosts), "Clients", "überwacht"},
	}, []rgb{cAccent, failColor, cAccent, cBrand})
	d.y += 6
	d.text(margin, d.y, 8, true, cMuted, "STAND "+r.Created.Format("02.01.2006 15:04"))
	d.y += 8
	pick := func(bad bool, c rgb) rgb {
		if bad {
			return c
		}
		return cGreen
	}
	vulnHint, vulnColor := "behebbar", pick(r.Critical+r.High > 0, cRed)
	if r.Unassessed > 0 {
		vulnHint = fmt.Sprintf("behebbar · %d nicht abgeglichen", r.Unassessed)
		if r.Critical+r.High == 0 {
			vulnColor = cMuted // no green for what nobody checked
		}
	}
	d.tiles([][3]string{
		{fmt.Sprintf("%d/%d", r.HostsOK, r.Hosts), "Aktuell", "ohne offene Updates und Fehler"},
		{fmt.Sprint(r.SecHosts), "Mit Sicherheitsupdates", plural(r.SecPkgs, "Paket", "Pakete") + " offen"},
		{fmt.Sprint(r.Critical + r.High), "Kritische/hohe Lücken", vulnHint},
		{fmt.Sprint(r.EOLHosts), "Ohne Support", "Betriebssystem oder Software"},
	}, []rgb{pick(r.HostsOK < r.Hosts, cAmber), pick(r.SecHosts > 0, cAmber), vulnColor, pick(r.EOLHosts > 0, cRed)})

	d.heading("Handlungsbedarf")
	if len(r.Attention) == 0 {
		d.para("Keine offenen Punkte – alle Clients sind aktuell.", 9, cGreen)
	} else {
		rows := make([][]cell, 0, len(r.Attention))
		for _, a := range r.Attention {
			rows = append(rows, []cell{{text: a.Host, bold: true}, plain(a.Text)})
		}
		d.table([]col{{title: "Client", w: 1.2}, {title: "Offen", w: 4}}, rows)
	}

	d.heading("Clients")
	var rows [][]cell
	for _, h := range r.Servers {
		open := "—"
		if h.Open > 0 {
			open = fmt.Sprint(h.Open)
			if h.OpenSec > 0 {
				open += fmt.Sprintf(" (%d Sich.)", h.OpenSec)
			}
		}
		vul := "—"
		if h.Critical+h.High > 0 {
			vul = fmt.Sprintf("%d / %d", h.Critical, h.High)
		} else if h.Unassessed {
			vul = "k. A."
		}
		state := cell{text: h.State}
		switch {
		case h.State == "Fehler" || h.State == "Ohne Kontakt" || h.Support == "abgelaufen":
			state.c = &cRed
		case h.OpenSec > 0 || h.Critical > 0:
			state.c = &cAmber
		case h.State == "Aktuell":
			state.c = &cGreen
		}
		var notes []string
		if h.Reboot {
			notes = append(notes, "Neustart nötig")
		}
		if h.Support != "" {
			notes = append(notes, "Support "+h.Support)
		}
		if len(notes) > 0 {
			state.text += " · " + strings.Join(notes, ", ")
		}
		inst := "—"
		if h.Installed > 0 {
			inst = fmt.Sprint(h.Installed)
		}
		rows = append(rows, []cell{{text: h.Name, bold: true}, plain(h.OS), plain(h.Policy), plain(inst), plain(open), plain(vul), state})
	}
	d.table([]col{{title: "Client", w: 1.3}, {title: "System", w: 1.9}, {title: "Richtlinie", w: 1.2}, {title: "Aktualisiert", w: 0.95, right: true},
		{title: "Offen", w: 1, right: true}, {title: "Lücken", w: 0.85, right: true}, {title: "Zustand", w: 1.8}}, rows)

	d.heading("Aufträge im Zeitraum")
	if len(r.Jobs) == 0 {
		d.para("Im Zeitraum wurde nichts installiert oder neu gestartet.", 9, cMuted)
	} else {
		rows = rows[:0]
		for _, j := range r.Jobs {
			res := cell{text: j.Summary}
			if j.Failed {
				res.c = &cRed
			}
			rows = append(rows, []cell{plain(j.Time.Format("02.01. 15:04")), {text: j.Host, bold: true}, plain(j.Kind), plain(j.Trigger), res})
		}
		d.table([]col{{title: "Zeit", w: 0.9}, {title: "Client", w: 1.1}, {title: "Auftrag", w: 1.1}, {title: "Auslöser", w: 1.4}, {title: "Ergebnis", w: 2.6}}, rows)
	}

	changed := false
	for _, h := range r.Servers {
		changed = changed || len(h.Changes) > 0
	}
	if changed {
		d.heading("Aktualisierte Pakete")
		for _, h := range r.Servers {
			if len(h.Changes) == 0 {
				continue
			}
			d.need(70)
			d.text(margin, d.y+10, 10, true, cInk, h.Name)
			d.text(margin+width(h.Name, 10, true)+6, d.y+10, 8, false, cMuted, plural(len(h.Changes), "Paket", "Pakete"))
			d.y += 16
			list, more := h.Changes, 0
			if len(list) > 300 {
				list, more = list[:300], len(list)-300
			}
			rows = rows[:0]
			for _, c := range list {
				from, to := c.From, c.To
				if from == "" {
					from = "neu"
				}
				if to == "" {
					to = "entfernt"
				}
				rows = append(rows, []cell{plain(c.Name), plain(from), plain(to)})
			}
			d.table([]col{{title: "Paket", w: 1.6}, {title: "Vorher", w: 1.5}, {title: "Nachher", w: 1.5}}, rows)
			if more > 0 {
				d.para(fmt.Sprintf("… und %d weitere Pakete.", more), 8, cMuted)
			}
		}
	}

	// footers: page x of n
	for i, pg := range d.pages {
		d.cur = pg
		d.line(margin, pageH-36, pageW-margin, pageH-36, 0.4, cLine)
		left := "PK95 Patch · " + r.Title + " · erstellt " + r.Created.Format("02.01.2006 15:04")
		if r.Version != "" {
			left += " · Version " + r.Version
		}
		d.text(margin, pageH-24, 7, false, cMuted, left)
		right := fmt.Sprintf("Seite %d von %d", i+1, len(d.pages))
		d.text(pageW-margin-width(right, 7, false), pageH-24, 7, false, cMuted, right)
	}
	return d.bytes(r.Title, r.Created)
}
