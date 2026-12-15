/*
 * outlined.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pdf

import (
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/stricaud/gscore/internal/sfnt"
)

// Characters drawn from their outlines.
//
// The standard fonts have the characters of Western Europe and no others,
// and a score's words are not always in a Western European language: a song
// has a Japanese verse, a title its original script, an elision the little
// tie that joins two syllables under one note. Those were printed as
// question marks.
//
// The fonts that have them are large — the ones with ideographs run to ten
// megabytes — and embedding one whole for the sake of four characters makes
// a one-page score the size of a photograph. So the characters are drawn
// instead: each one the document uses becomes a small drawing of its outline
// in a Type 3 font, which a reader draws like any other text. The page stays
// small, the characters are the font's own shapes, and a ToUnicode map lets
// the words be selected and copied out like the rest.
//
// A Type 3 font holds at most 256 characters, so a document that uses more
// is given another, and a line is written across them a run at a time.

// outCode is where a character is drawn from: which Type 3 font, and its
// code in it.
type outCode struct {
	sub  *Font
	code byte
}

// perType3 is how many characters one Type 3 font holds; code 0 is left
// unused.
const perType3 = 255

// Outlined adds a font whose characters are drawn from their outlines, or
// returns the one already added under that name.
func (d *Doc) Outlined(name string, f *sfnt.Font) *Font {
	key := "F" + sanitise(name) + "O"
	if font, ok := d.fonts[key]; ok {
		return font
	}
	font := &Font{key: key, f: f, outlined: true, codes: map[rune]outCode{}}
	d.fonts[key] = font
	return font
}

// code is where a character is drawn from, given a place the first time it
// is asked for.
func (d *Doc) code(f *Font, r rune) outCode {
	if c, ok := f.codes[r]; ok {
		return c
	}
	var sub *Font
	if n := len(f.subs); n > 0 && len(f.subs[n-1].runes) < perType3 {
		sub = f.subs[n-1]
	} else {
		sub = &Font{key: fmt.Sprintf("%s%d", f.key, len(f.subs)), parent: f}
		sub.obj = d.add("<< >>")
		d.fonts[sub.key] = sub
		d.fontKeys = append(d.fontKeys, sub.key)
		d.outlined = append(d.outlined, sub)
		f.subs = append(f.subs, sub)
	}
	sub.runes = append(sub.runes, r)
	c := outCode{sub: sub, code: byte(len(sub.runes))}
	f.codes[r] = c
	return c
}

// outlinedText writes a line in an outlined font: a run of text for each
// stretch of it that is in one Type 3 font.
func (p *Page) outlinedText(f *Font, size Point, x, y Point, s string) {
	var sub *Font
	var hex strings.Builder
	var width float64
	flush := func() {
		if sub == nil || hex.Len() == 0 {
			return
		}
		p.usedFonts[sub.key] = true
		fmt.Fprintf(&p.buf, "BT /%s %.2f Tf %.2f %.2f Td <%s> Tj ET\n",
			sub.key, size, x, y, hex.String())
		x += Point(float64(size) * width / 1000)
		hex.Reset()
		width = 0
	}
	for _, r := range s {
		c := p.doc.code(f, r)
		if c.sub != sub {
			flush()
			sub = c.sub
		}
		fmt.Fprintf(&hex, "%02X", c.code)
		width += float64(f.outlineAdvance(r))
	}
	flush()
}

// finishType3 writes one Type 3 font: a drawing for each character in it,
// in thousandths of the type size, and what each character is.
func (d *Doc) finishType3(sub *Font) {
	src := sub.parent.f
	scale := 1000 / float64(src.UnitsPerEm)
	procs := make([]string, len(sub.runes))
	widths := make([]string, len(sub.runes))
	bx0, by0, bx1, by1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)

	for i, r := range sub.runes {
		g := src.GlyphIndex(r)
		adv := sub.parent.outlineAdvance(r)
		widths[i] = fmt.Sprint(adv)
		segs, _ := src.Outline(g)
		shift := outlineShift(src, r)

		x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		var path strings.Builder
		pt := func(q [2]float64) string {
			x, y := q[0]*scale+shift, q[1]*scale
			x0, y0 = math.Min(x0, x), math.Min(y0, y)
			x1, y1 = math.Max(x1, x), math.Max(y1, y)
			return fmt.Sprintf("%.1f %.1f", x, y)
		}
		for _, sg := range segs {
			switch sg.Op {
			case 'm':
				fmt.Fprintf(&path, "%s m\n", pt(sg.P[0]))
			case 'l':
				fmt.Fprintf(&path, "%s l\n", pt(sg.P[0]))
			case 'c':
				fmt.Fprintf(&path, "%s %s %s c\n", pt(sg.P[0]), pt(sg.P[1]), pt(sg.P[2]))
			case 'z':
				path.WriteString("h\n")
			}
		}
		var proc string
		if path.Len() == 0 {
			// A space, or a character whose outline could not be read:
			// its width and nothing drawn.
			proc = fmt.Sprintf("%d 0 0 0 0 0 d1\n", adv)
		} else {
			proc = fmt.Sprintf("%d 0 %.0f %.0f %.0f %.0f d1\n%sf\n",
				adv, math.Floor(x0), math.Floor(y0), math.Ceil(x1), math.Ceil(y1), path.String())
			bx0, by0 = math.Min(bx0, x0), math.Min(by0, y0)
			bx1, by1 = math.Max(bx1, x1), math.Max(by1, y1)
		}
		procs[i] = fmt.Sprintf("/g%d %d 0 R", i+1, d.addStream("", []byte(proc)))
	}
	if math.IsInf(bx0, 1) {
		bx0, by0, bx1, by1 = 0, 0, 0, 0
	}

	names := make([]string, len(sub.runes))
	for i := range names {
		names[i] = fmt.Sprintf("/g%d", i+1)
	}
	toUni := d.addStream("", []byte(type3ToUnicode(sub.runes)))
	d.objects[sub.obj].data = []byte(fmt.Sprintf(
		"<< /Type /Font /Subtype /Type3 /FontBBox [%.0f %.0f %.0f %.0f] "+
			"/FontMatrix [0.001 0 0 0.001 0 0] /CharProcs << %s >> "+
			"/Encoding << /Type /Encoding /Differences [1 %s] >> "+
			"/FirstChar 1 /LastChar %d /Widths [%s] /Resources << >> /ToUnicode %d 0 R >>",
		math.Floor(bx0), math.Floor(by0), math.Ceil(bx1), math.Ceil(by1),
		strings.Join(procs, " "), strings.Join(names, " "),
		len(sub.runes), strings.Join(widths, " "), toUni))
}

// outlineAdvance is how far a character in an outlined font moves the
// next one on, in thousandths of the type size.
//
// Some fonts draw a joining mark as if it were an accent: with no width,
// centred on where it is set. Hiragino's undertie is one, and the elision in
// "et‿il" was drawn under the t with the i set on top of it. A character
// that is not an accent is given the width of what is drawn of it, and
// drawn from there (see outlineShift).
func (f *Font) outlineAdvance(r rune) int {
	g := f.f.GlyphIndex(r)
	if adv := f.f.Advance(g); adv != 0 || isMark(r) {
		return adv
	}
	x0, x1, ok := inkSpan(f.f, g)
	if !ok {
		return 0
	}
	return int(math.Ceil(x1 - x0))
}

// outlineShift is how far right a character's outline is moved so that
// what is drawn of a mark with no width starts where it is set.
func outlineShift(f *sfnt.Font, r rune) float64 {
	g := f.GlyphIndex(r)
	if f.Advance(g) != 0 || isMark(r) {
		return 0
	}
	x0, _, ok := inkSpan(f, g)
	if !ok {
		return 0
	}
	return -x0
}

// isMark says a character is an accent, set over or under the one before.
func isMark(r rune) bool { return unicode.In(r, unicode.Mn, unicode.Me) }

// inkSpan is how far left and right a glyph's outline reaches, in thousandths
// of the type size, counting the control points of its curves, which hold
// them in.
func inkSpan(f *sfnt.Font, g uint16) (x0, x1 float64, ok bool) {
	segs, err := f.Outline(g)
	if err != nil || len(segs) == 0 {
		return 0, 0, false
	}
	x0, x1 = math.Inf(1), math.Inf(-1)
	for _, s := range segs {
		n := map[byte]int{'m': 1, 'l': 1, 'c': 3}[s.Op]
		for _, p := range s.P[:n] {
			x0, x1 = math.Min(x0, p[0]), math.Max(x1, p[0])
		}
	}
	if math.IsInf(x0, 1) {
		return 0, 0, false
	}
	scale := 1000 / float64(f.UnitsPerEm)
	return x0 * scale, x1 * scale, true
}

// type3ToUnicode is the map from a Type 3 font's one-byte codes back to the
// characters they draw, so the words can be copied out of the page.
func type3ToUnicode(runes []rune) string {
	var b strings.Builder
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n")
	b.WriteString("/CMapName /gscore-outlined def\n/CMapType 2 def\n")
	b.WriteString("/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n")
	b.WriteString("1 begincodespacerange\n<00> <FF>\nendcodespacerange\n")
	for i := 0; i < len(runes); i += 100 {
		end := min(i+100, len(runes))
		fmt.Fprintf(&b, "%d beginbfchar\n", end-i)
		for k := i; k < end; k++ {
			r := runes[k]
			if r > 0xFFFF {
				v := r - 0x10000
				fmt.Fprintf(&b, "<%02X> <%04X%04X>\n", k+1, 0xD800+(v>>10), 0xDC00+(v&0x3FF))
				continue
			}
			fmt.Fprintf(&b, "<%02X> <%04X>\n", k+1, r)
		}
		b.WriteString("endbfchar\n")
	}
	b.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return b.String()
}

// winAnsi is the byte a character is written as in the standard fonts, and
// whether they have it at all.
//
// WinAnsi is Latin-1 with the gap at 0x80 to 0x9F filled: the dashes, the
// curly quotes, the ellipsis, the euro. Written as Latin-1, a character there
// came out as a question mark, and one of the C1 controls that Latin-1 keeps
// in that gap was printed as whatever WinAnsi has in its place.
func winAnsi(r rune) (byte, bool) {
	switch {
	case r >= 0x20 && r < 0x7F, r >= 0xA0 && r <= 0xFF:
		return byte(r), true
	case r == '\t' || r == '\n':
		return ' ', true
	}
	if c, ok := winAnsiHigh[r]; ok {
		return c, true
	}
	return 0, false
}

var winAnsiHigh = map[rune]byte{
	'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86, '‡': 0x87,
	'ˆ': 0x88, '‰': 0x89, 'Š': 0x8A, '‹': 0x8B, 'Œ': 0x8C, 'Ž': 0x8E,
	'‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '•': 0x95, '–': 0x96, '—': 0x97,
	'˜': 0x98, '™': 0x99, 'š': 0x9A, '›': 0x9B, 'œ': 0x9C, 'ž': 0x9E, 'Ÿ': 0x9F,
}
