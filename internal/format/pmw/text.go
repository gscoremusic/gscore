/*
 * text.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pmw

import (
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/model"
)

// Strings: their escapes, the words under the notes, and the words that
// are dynamics.

// letterEscapes are the escapes for accented letters and other characters
// of the text fonts: \e' for é and the like.
var letterEscapes = map[string]rune{
	"c)": '\u00A9', "?": '\u00BF', "A`": '\u00C0', "A'": '\u00C1',
	"A^": '\u00C2', "A~": '\u00C3', "A.": '\u00C4', "Ao": '\u00C5',
	"C,": '\u00C7', "E`": '\u00C8', "E'": '\u00C9', "E^": '\u00CA',
	"E.": '\u00CB', "I`": '\u00CC', "I'": '\u00CD', "I^": '\u00CE',
	"I.": '\u00CF', "N~": '\u00D1', "O`": '\u00D2', "O'": '\u00D3',
	"O^": '\u00D4', "O~": '\u00D5', "O.": '\u00D6', "O/": '\u00D8',
	"U`": '\u00D9', "U'": '\u00DA', "U^": '\u00DB', "U.": '\u00DC',
	"Y'": '\u00DD', "ss": '\u00DF', "a`": '\u00E0', "a'": '\u00E1',
	"a^": '\u00E2', "a~": '\u00E3', "a.": '\u00E4', "ao": '\u00E5',
	"c,": '\u00E7', "e`": '\u00E8', "e'": '\u00E9', "e^": '\u00EA',
	"e.": '\u00EB', "i`": '\u00EC', "i'": '\u00ED', "i^": '\u00EE',
	"i.": '\u00EF', "n~": '\u00F1', "o`": '\u00F2', "o'": '\u00F3',
	"o^": '\u00F4', "o~": '\u00F5', "o.": '\u00F6', "o/": '\u00F8',
	"u`": '\u00F9', "u'": '\u00FA', "u^": '\u00FB', "u.": '\u00FC',
	"y'": '\u00FD', "y.": '\u00FF', "A-": '\u0100', "a-": '\u0101',
	"Au": '\u0102', "au": '\u0103', "C'": '\u0106', "c'": '\u0107',
	"C^": '\u0108', "c^": '\u0109', "Cv": '\u010C', "cv": '\u010D',
	"Dv": '\u010E', "dv": '\u010F', "D-": '\u0110', "d-": '\u0111',
	"E-": '\u0112', "e-": '\u0113', "Eu": '\u0114', "eu": '\u0115',
	"Ev": '\u011A', "ev": '\u011B', "G^": '\u011C', "g^": '\u011D',
	"Gu": '\u011E', "gu": '\u011F', "H^": '\u0124', "h^": '\u0125',
	"I~": '\u0128', "i~": '\u0129', "I-": '\u012A', "i-": '\u012B',
	"Iu": '\u012C', "iu": '\u012D', "J^": '\u0134', "j^": '\u0135',
	"L'": '\u0139', "l'": '\u013A', "Lv": '\u013D', "lv": '\u013E',
	"L/": '\u0141', "l/": '\u0142', "N'": '\u0143', "n'": '\u0144',
	"Nv": '\u0147', "nv": '\u0148', "O-": '\u014C', "o-": '\u014D',
	"Ou": '\u014E', "ou": '\u014F', "O\"": '\u0150', "o\"": '\u0151',
	"R'": '\u0154', "Rv": '\u0158', "rv": '\u0159', "S'": '\u015A',
	"s'": '\u015B', "S^": '\u015C', "s^": '\u015D', "S,": '\u015E',
	"s,": '\u015F', "Sv": '\u0160', "sv": '\u0161', "T,": '\u0162',
	"t,": '\u0163', "Tv": '\u0164', "tv": '\u0165', "U~": '\u0168',
	"u~": '\u0169', "U-": '\u016A', "u-": '\u016B', "Uu": '\u016C',
	"uu": '\u016D', "Uo": '\u016E', "uo": '\u016F', "U\"": '\u0170',
	"u\"": '\u0171', "W^": '\u0174', "w^": '\u0175', "Y^": '\u0176',
	"y^": '\u0177', "Y.": '\u0178', "Z'": '\u0179', "z'": '\u017A',
	"Zv": '\u017D', "zv": '\u017E', "--": '\u2013', "---": '\u2014',
	"<<": '\u201C', ">>": '\u201D', "fi": '\uFB01', "fl": '\uFB02',
	"c]": '\u00A9',
}

// musicEscapes are the notes and accidentals a string can hold, \*c\ and
// the like, as the characters Unicode has for them.
var musicEscapes = map[string]string{
	"b": "\U0001D15C", "s": "\U0001D15D", "m": "\U0001D15E", "c": "\u2669",
	"Q": "\u266A", "q": "\U0001D161", "#": "\u266F", "$": "\u266D", "%": "\u266E",
	"b.": "\U0001D15C.", "s.": "\U0001D15D.", "m.": "\U0001D15E.", "c.": "\u2669.",
	"Q.": "\u266A.", "q.": "\U0001D161.",
}

// font is a string's typeface as an escape sets it.
type font int

const (
	fontRoman font = iota
	fontItalic
	fontBold
	fontBoldItalic
	fontOther
)

// textRun is a piece of a string in one typeface.
type textRun struct {
	text string
	font font
}

// decode turns a string's escapes into characters and font changes. It
// starts in the given font.
func decode(s string, start font) []textRun {
	var runs []textRun
	var b strings.Builder
	cur := start
	flush := func() {
		if b.Len() > 0 {
			runs = append(runs, textRun{b.String(), cur})
			b.Reset()
		}
	}
	for i := 0; i < len(s); {
		c := s[i]
		switch c {
		case '\'':
			b.WriteRune('\u2019')
			i++
			continue
		case '`':
			b.WriteRune('\u2018')
			i++
			continue
		case '\\':
		default:
			b.WriteByte(c)
			i++
			continue
		}
		rest := s[i+1:]
		// Escapes closed by a backslash: fonts, numbers, music, comments.
		if j := strings.IndexByte(rest, '\\'); j >= 0 {
			inner := rest[:j]
			if f, ok := map[string]font{"rm": fontRoman, "it": fontItalic,
				"bf": fontBold, "bi": fontBoldItalic, "sc": cur,
				"sy": fontOther, "mu": fontOther, "mf": fontOther}[inner]; ok {
				flush()
				cur = f
				i += j + 2
				continue
			}
			if strings.HasPrefix(inner, "xx") && isNumberish(inner[2:]) {
				flush()
				cur = fontOther
				i += j + 2
				continue
			}
			if strings.HasPrefix(inner, "@") {
				i += j + 2
				continue
			}
			if r, ok := charNumber(inner); ok {
				b.WriteRune(r)
				i += j + 2
				continue
			}
			if strings.HasPrefix(inner, "*") {
				m := strings.TrimLeft(inner, "*")
				if t, ok := musicEscapes[m]; ok {
					b.WriteString(t)
				} else if strings.IndexByte("udlr<>", firstByte(m)) >= 0 && len(m) == 1 {
					// A movement: nothing to show.
				} else if r, ok := musicChar(m); ok {
					b.WriteString(r)
				}
				i += j + 2
				continue
			}
			if strings.HasPrefix(inner, "s") && len(inner) > 1 {
				if r, ok := charNumber(inner[1:]); ok {
					b.WriteRune(r)
					i += j + 2
					continue
				}
			}
			switch inner {
			case "p", "po", "pe", "r", "r2", "t", "so", "se":
				i += j + 2
				continue
			}
		}
		if strings.HasPrefix(rest, "---") {
			b.WriteRune('\u2014')
			i += 4
			continue
		}
		if len(rest) >= 2 {
			if r, ok := letterEscapes[rest[:2]]; ok {
				b.WriteRune(r)
				i += 3
				continue
			}
		}
		if len(rest) >= 2 && rest[0] == 't' && rest[1] >= 'A' && rest[1] <= 'G' {
			// A chord name that transposes: \tB$.
			b.WriteByte(rest[1])
			i += 3
			if i < len(s) {
				switch s[i] {
				case '#':
					b.WriteRune('\u266F')
					i++
				case '$':
					b.WriteRune('\u266D')
					i++
				}
			}
			continue
		}
		if len(rest) >= 1 {
			// Any other character after a backslash is itself.
			b.WriteByte(rest[0])
			i += 2
			continue
		}
		i++
	}
	flush()
	return runs
}

func firstByte(s string) byte {
	if s == "" {
		return 0
	}
	return s[0]
}

// charNumber reads a character number, decimal or x and hexadecimal.
func charNumber(s string) (rune, bool) {
	if s == "" {
		return 0, false
	}
	base := 10
	if s[0] == 'x' {
		s, base = s[1:], 16
	}
	v, err := strconv.ParseUint(s, base, 32)
	if err != nil || v == 0 {
		return 0, false
	}
	return rune(v), true
}

// musicChar is a character of PMW's music font by number, where Unicode
// has one like it; the others are not shown.
func musicChar(s string) (string, bool) {
	r, ok := charNumber(s)
	if !ok {
		return "", false
	}
	if t, ok := musicFontChars[r]; ok {
		return t, true
	}
	return "", false
}

// musicFontChars are the music font's characters most often put in words.
var musicFontChars = map[rune]string{
	37: "\u266F", 39: "\u266D", 40: "\u266E", 121: "\U0001D10E", 122: "\U0001D10F",
	100: "\U0001D10B", 99: "\U0001D10C",
}

// plainText is a string with its escapes made characters and its font
// changes left out.
func plainText(s string) string {
	var b strings.Builder
	for _, r := range decode(s, fontRoman) {
		b.WriteString(r.text)
	}
	return b.String()
}

// textMark is the words of a string put among the notes. Such words are in
// italic unless the string says otherwise.
func textMark(s string) model.TextMark {
	runs := decode(s, fontItalic)
	var b strings.Builder
	t := model.TextMark{}
	first := true
	for _, r := range runs {
		if strings.TrimSpace(r.text) == "" && !first {
			b.WriteString(r.text)
			continue
		}
		if first {
			t.Italic = r.font == fontItalic || r.font == fontBoldItalic
			t.Bold = r.font == fontBold || r.font == fontBoldItalic
			first = false
		}
		b.WriteString(r.text)
	}
	t.Text = strings.TrimSpace(b.String())
	return t
}

// dynamicOf says whether words are a dynamic mark alone.
func dynamicOf(s string) (model.Dynamic, bool) {
	s = strings.TrimSpace(s)
	if s == "" || s == "niente" {
		return model.DynamicNone, false
	}
	return model.DynamicFromName(s)
}

// underlay divides the words to sing into the syllables for the notes
// after them.
func underlay(s string) []ulItem {
	var out []ulItem
	var cur strings.Builder
	has := false
	push := func(hyphen bool) {
		if has {
			out = append(out, ulItem{text: plainText(cur.String()), hyphen: hyphen})
		}
		cur.Reset()
		has = false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\\':
			// An escape stays whole, to be read with the syllable.
			cur.WriteByte(c)
			has = true
			if i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
				if j := strings.IndexByte(s[i:], '\\'); j > 0 && j < 8 && isEscapeBody(s[i:i+j]) {
					cur.WriteString(s[i+1 : i+j+1])
					i += j
				}
			}
		case ' ', '\t':
			push(false)
		case '-':
			push(true)
			for i+1 < len(s) && s[i+1] == '=' {
				i++
				out = append(out, ulItem{cont: true})
			}
		case '=':
			if has {
				push(false)
				out[len(out)-1].extend = true
			} else if n := len(out); n > 0 && !out[n-1].cont && !out[n-1].hyphen {
				out[n-1].extend = true
			}
			out = append(out, ulItem{cont: true})
		case '#':
			cur.WriteByte(' ')
			has = true
		case '^':
		default:
			cur.WriteByte(c)
			has = true
		}
	}
	push(false)
	return out
}

// isEscapeBody says whether text can be the inside of a \...\ escape.
func isEscapeBody(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !isAlnum(c) && c != '*' && c != '@' && c != '.' && c != '#' && c != '$' && c != '%' {
			return false
		}
	}
	return true
}

// addVerse puts underlay into the first verse with nothing waiting.
func (st *staveState) addVerse(items []ulItem) {
	for v := 1; ; v++ {
		if len(st.verses[v]) == 0 {
			st.verses[v] = items
			return
		}
	}
}

// underlayOn gives a note its syllables.
func (r *reader) underlayOn(st *staveState, m *model.Marks) {
	if st.voice != 0 || len(st.verses) == 0 {
		return
	}
	verses := make([]int, 0, len(st.verses))
	for v := range st.verses {
		verses = append(verses, v)
	}
	sort.Ints(verses)
	for _, v := range verses {
		q := st.verses[v]
		if len(q) == 0 {
			continue
		}
		it := q[0]
		st.verses[v] = q[1:]
		if it.cont {
			continue
		}
		l := model.Lyric{Text: strings.TrimSpace(it.text), Verse: v, Extend: it.extend}
		switch {
		case it.hyphen && st.inWord[v]:
			l.Syllabic = model.SyllableMiddle
		case it.hyphen:
			l.Syllabic = model.SyllableBegin
		case st.inWord[v]:
			l.Syllabic = model.SyllableEnd
		default:
			l.Syllabic = model.SyllableSingle
		}
		st.inWord[v] = it.hyphen
		if l.Text == "" {
			continue
		}
		m.Lyrics = append(m.Lyrics, l)
	}
}
