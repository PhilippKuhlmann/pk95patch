// Package report renders the patch report as PDF.
//
// pdf.go is a minimal PDF 1.4 writer: A4 pages, the standard fonts Helvetica and
// Helvetica-Bold (WinAnsiEncoding, not embedded – every PDF viewer has them), filled
// rectangles and lines. Coordinates are points from the top left corner.
package report

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
	"time"
)

const (
	pageW = 595.28
	pageH = 841.89
)

type rgb struct{ r, g, b float64 }

func hex(s string) rgb {
	var r, g, b int
	_, _ = fmt.Sscanf(strings.TrimPrefix(s, "#"), "%02x%02x%02x", &r, &g, &b)
	return rgb{float64(r) / 255, float64(g) / 255, float64(b) / 255}
}

type pdf struct {
	pages []*bytes.Buffer
	cur   *bytes.Buffer
}

func (p *pdf) addPage() {
	p.cur = &bytes.Buffer{}
	p.pages = append(p.pages, p.cur)
}

func num(f float64) string {
	s := fmt.Sprintf("%.2f", f)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

// text draws s with its baseline at y.
func (p *pdf) text(x, y, size float64, bold bool, c rgb, s string) {
	font := "F1"
	if bold {
		font = "F2"
	}
	fmt.Fprintf(p.cur, "BT /%s %s Tf %s %s %s rg %s %s Td (%s) Tj ET\n", font, num(size), num(c.r), num(c.g), num(c.b),
		num(x), num(pageH-y), pdfString(winAnsi(s)))
}

func (p *pdf) rect(x, y, w, h float64, c rgb) {
	fmt.Fprintf(p.cur, "%s %s %s rg %s %s %s %s re f\n", num(c.r), num(c.g), num(c.b), num(x), num(pageH-y-h), num(w), num(h))
}

func (p *pdf) line(x1, y1, x2, y2, width float64, c rgb) {
	fmt.Fprintf(p.cur, "%s %s %s RG %s w %s %s m %s %s l S\n", num(c.r), num(c.g), num(c.b), num(width),
		num(x1), num(pageH-y1), num(x2), num(pageH-y2))
}

// bytes assembles the document.
func (p *pdf) bytes(title string, created time.Time) []byte {
	var b bytes.Buffer
	var offsets []int
	obj := func(body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	b.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	n := len(p.pages)
	// 1 catalog, 2 pages, 3+4 fonts, 5 info, then page i: 6+2i, its content 7+2i
	kids := make([]string, n)
	for i := range p.pages {
		kids[i] = fmt.Sprintf("%d 0 R", 6+2*i)
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj(fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", n, strings.Join(kids, " ")))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	obj(fmt.Sprintf("<< /Title (%s) /Producer (PK95 Patch) /CreationDate (D:%s) >>", pdfString(winAnsi(title)), created.Format("20060102150405")))
	for i, c := range p.pages {
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>",
			num(pageW), num(pageH), 7+2*i))
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		_, _ = w.Write(c.Bytes())
		_ = w.Close()
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n<< /Length %d /Filter /FlateDecode >>\nstream\n", len(offsets), z.Len())
		b.Write(z.Bytes())
		b.WriteString("\nendstream\nendobj\n")
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R /Info 5 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return b.Bytes()
}

// pdfString escapes a WinAnsi byte string for a literal string "( … )".
func pdfString(s []byte) string {
	var b strings.Builder
	for _, c := range s {
		switch {
		case c == '(' || c == ')' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 32 || c > 126:
			fmt.Fprintf(&b, "\\%03o", c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// winSpecial maps the characters of WinAnsiEncoding 0x80–0x9f.
var winSpecial = map[rune]byte{
	'€': 0x80, '‚': 0x82, '„': 0x84, '…': 0x85, '‹': 0x8b, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94,
	'•': 0x95, '–': 0x96, '—': 0x97, '™': 0x99, '›': 0x9b,
}

// winAnsi converts UTF-8 to WinAnsiEncoding; other characters become "?" ("→" becomes "->").
func winAnsi(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			out = append(out, ' ')
		case r < 32:
		case r < 127:
			out = append(out, byte(r))
		case r >= 0xa0 && r <= 0xff:
			out = append(out, byte(r))
		case r == '→':
			out = append(out, '-', '>')
		default:
			if c, ok := winSpecial[r]; ok {
				out = append(out, c)
			} else {
				out = append(out, '?')
			}
		}
	}
	return out
}

// Glyph widths (1/1000 em) of Helvetica and Helvetica-Bold for 32–126 (Adobe AFM).
var helvW = [95]int{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, // space … /
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556, // 0 … ?
	1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778, // @ … O
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556, // P … _
	333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556, // ` … o
	556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584, // p … ~
}

var helvBW = [95]int{
	278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 333, 333, 584, 584, 584, 611,
	975, 722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, 722, 778,
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 333, 278, 333, 584, 556,
	333, 556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, 611, 611,
	611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500, 389, 280, 389, 584,
}

// latinBase: accented letters are as wide as their base letter.
var latinBase = map[byte]byte{}

func init() {
	for base, list := range map[byte]string{
		'A': "ÀÁÂÃÄÅ", 'C': "Ç", 'E': "ÈÉÊË", 'I': "ÌÍÎÏ", 'N': "Ñ", 'O': "ÒÓÔÕÖØ", 'U': "ÙÚÛÜ", 'Y': "Ý",
		'a': "àáâãäå", 'c': "ç", 'e': "èéêë", 'i': "ìíîï", 'n': "ñ", 'o': "òóôõöø", 'u': "ùúûü", 'y': "ýÿ",
	} {
		for _, r := range list {
			latinBase[byte(r)] = base
		}
	}
}

func glyphW(c byte, bold bool) int {
	if b, ok := latinBase[c]; ok {
		c = b
	}
	if c >= 32 && c <= 126 {
		if bold {
			return helvBW[c-32]
		}
		return helvW[c-32]
	}
	switch c {
	case 0xdf: // ß
		return 611
	case 0x95: // •
		return 350
	case 0x96, 0x80, 0xab, 0xbb: // – € « »
		return 556
	case 0x97, 0x85, 0x99: // — … ™
		return 1000
	case 0x84, 0x93, 0x94: // „ “ ”
		if bold {
			return 500
		}
		return 333
	case 0x82, 0x91, 0x92: // ‚ ‘ ’
		if bold {
			return 278
		}
		return 222
	case 0x8b, 0x9b, 0xb0: // ‹ › °
		return 333
	case 0xa0, 0xb7: // nbsp ·
		return 278
	case 0xd7: // ×
		return 584
	}
	return 556
}

// width of s in points.
func width(s string, size float64, bold bool) float64 {
	w := 0
	for _, c := range winAnsi(s) {
		w += glyphW(c, bold)
	}
	return float64(w) * size / 1000
}

// runeW: the width of one character in thousandths of the font size.
func runeW(r rune, bold bool) int {
	w := 0
	for _, c := range winAnsi(string(r)) {
		w += glyphW(c, bold)
	}
	return w
}

// fit shortens s with "…" to at most w points (one pass: client texts can be long).
func fit(s string, size float64, bold bool, w float64) string {
	if width(s, size, bold) <= w {
		return s
	}
	limit := w*1000/size - float64(runeW('…', bold))
	sum := 0
	for i, r := range s {
		sum += runeW(r, bold)
		if float64(sum) > limit {
			return s[:i] + "…"
		}
	}
	return s + "…"
}

// cut splits word after the most characters that fit into w points (at least one).
func cut(word string, size float64, bold bool, w float64) (string, string) {
	limit := w * 1000 / size
	sum := 0
	for i, r := range word {
		sum += runeW(r, bold)
		if float64(sum) > limit && i > 0 {
			return word[:i], word[i:]
		}
	}
	return word, ""
}

// wrap breaks s into lines of at most w points (at spaces; overlong words are cut).
func wrap(s string, size float64, bold bool, w float64) []string {
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		cur := ""
		for _, word := range strings.Fields(para) {
			try := word
			if cur != "" {
				try = cur + " " + word
			}
			if width(try, size, bold) <= w {
				cur = try
				continue
			}
			if cur != "" {
				lines = append(lines, cur)
			}
			for {
				head, rest := cut(word, size, bold, w)
				if rest == "" {
					break
				}
				lines = append(lines, head)
				word = rest
			}
			cur = word
		}
		lines = append(lines, cur)
	}
	return lines
}
