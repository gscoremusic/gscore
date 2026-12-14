/*
 * payload3.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The inside of the score chunk as Sibelius 3 writes it.
 *
 * It is the same music in the same order as the newer files — a system
 * staff, then each staff, a record per bar and the objects of the bar after
 * it, with the same object types — written more tightly. What differs:
 *
 *   - An object opens with its type, its place in the bar (u16), two
 *     offsets (2×i16), its voices, then 0c, a byte of flags, four zeros and
 *     a byte that is 0xff for most; its own fields follow.
 *   - A bar record is eleven bytes: 00 05, its width, 01 or 00, 00, a byte
 *     for its barline, three zeros and a count.
 *   - A note is ten bytes: 4b, flags, the step, twice the key number, its
 *     nudge, 08 00 00 00 ff; a tied one has a seven-byte tie after the flags.
 *   - Styles are named by number: a text's style is the byte after the
 *     words, counted in the list of text styles near the top of the file,
 *     and a line's is its ninth byte, counted in the list of line styles.
 *   - The staves' names are not with them but in a list of instruments
 *     after the music: the name, the short name, the kind of bracket, and
 *     how many staves the instrument has.
 *
 * Found, like the rest, by reading files against what they must say — the
 * opening of "Amazing Grace" is a half rest and a D, then G, B, G.
 */

package sibelius

import (
	"bytes"
	"encoding/binary"
	"errors"
	"sort"
	"strings"
)

// legacy is what a Sibelius 3 file keeps apart from its objects.
type legacy struct {
	styles []string // text styles, by number
}

// objectStarts3 finds where the objects of a Sibelius 3 payload start: 8
// bytes before a 0c that follows a voice mask and is followed by a byte of
// flags and a zero, where the type is one Sibelius 3 has and the place in
// the bar is one a bar can have. What comes after varies — offsets, a
// colour — and is not relied on.
func objectStarts3(p []byte) []int {
	var out []int
	for i := 9; i+6 <= len(p); i++ {
		if p[i] == 0x0c && p[i-1] >= 1 && p[i-1] <= 0x0f && p[i+2] == 0 && p[i-8] <= tPartText && plausiblePos(p[i-7:i-5]) {
			out = append(out, i-8)
		}
	}
	return out
}

// plausiblePos says two bytes can be where an object stands: in a bar of
// up to 16 whole notes, against its barline, or nowhere in particular.
func plausiblePos(b []byte) bool {
	v := binary.BigEndian.Uint16(b)
	return v < 0x4000 || v == endOfBar || v == 0xffff
}

func isBar3(p []byte, r int) bool {
	return r >= 0 && r+11 <= len(p) && p[r] == 0 && p[r+1] == 5 && p[r+4] <= 1 && p[r+5] == 0 &&
		(p[r+6] <= 4 || p[r+6] == 0xff) && p[r+7] == 0 && p[r+8] == 0 && p[r+9] == 0
}

func parse3(p []byte) (*document, error) {
	starts := objectStarts3(p)
	isStart := make(map[int]bool, len(starts))
	for _, s := range starts {
		isStart[s] = true
	}
	// A bar record is known by its shape and by what follows it: an
	// object, another bar, or — after a staff's last bar — the next
	// staff's header, which opens 06 01 00 20. The count it gives is not
	// trusted further: a bar has been seen to hold two more objects than
	// it says.
	var bars []int
	for i := 0; i+15 <= len(p); i++ {
		if !isBar3(p, i) {
			continue
		}
		next := i + 11
		if isStart[next] || p[i+10] == 0 && (isBar3(p, next) || bytes.Equal(p[next:next+4], []byte{6, 1, 0, 0x20})) {
			bars = append(bars, i)
		}
	}
	// A staff opens with its instrument, an object of its own standing
	// against the barline, after its clef and key.
	var instruments []int
	for _, s := range starts {
		if p[s] == tInstrument && binary.BigEndian.Uint16(p[s+1:]) == endOfBar {
			instruments = append(instruments, s)
		}
	}
	if len(bars) == 0 || len(instruments) == 0 {
		return nil, errors.New("no staves were found")
	}
	first := make([]int, len(instruments)) // index into bars of each staff's first bar
	for k, s := range instruments {
		first[k] = sort.SearchInts(bars, s)
	}
	nbars := len(bars) - first[len(first)-1]
	if len(first) > 1 {
		nbars = first[1] - first[0]
	}
	if first[0] < nbars {
		return nil, errors.New("the system staff was not found")
	}

	objectAt3 := func(o, hi int) object {
		stop := hi
		if k := sort.SearchInts(starts, o+1); k < len(starts) && starts[k] < stop {
			stop = starts[k]
		}
		if k := sort.SearchInts(bars, o+1); k < len(bars) && bars[k] < stop {
			stop = bars[k]
		}
		body := p[min(o+15, stop):stop]
		return object{typ: p[o], pos: int(binary.BigEndian.Uint16(p[o+1:])), mask: p[o+7], body: body, where: o}
	}
	objectsIn := func(lo, hi int) []object {
		var out []object
		for k := sort.SearchInts(starts, lo); k < len(starts) && starts[k] < hi; k++ {
			out = append(out, objectAt3(starts[k], hi))
		}
		return out
	}
	barEnd := func(i, limit int) int {
		if i+1 < len(bars) && bars[i+1] < limit {
			return bars[i+1]
		}
		return limit
	}

	d := &document{legacy: &legacy{styles: styles3(p)}}
	sysFirst := first[0] - nbars
	// The system staff's opening key and time stand before its first bar.
	d.header = objectsIn(max(0, bars[sysFirst]-0x2000), bars[sysFirst])
	for i := sysFirst; i < first[0]; i++ {
		d.system = append(d.system, bar{objects: objectsIn(bars[i], barEnd(i, instruments[0]))})
	}
	// A staff's header is the run of objects standing against the barline
	// that ends with its instrument: its clef, its key and the like.
	headerStart := func(inst int) int {
		k := sort.SearchInts(starts, inst)
		for k > 0 {
			prev := starts[k-1]
			if p[prev+7] != 0x0f || binary.BigEndian.Uint16(p[prev+1:]) != endOfBar || inst-prev > 0x200 {
				break
			}
			k--
		}
		return starts[k]
	}
	names := instruments3(p, bars[len(bars)-1])
	for k, s := range instruments {
		st := staffRec{header: objectsIn(headerStart(s), s+1)}
		limit := len(p)
		if k+1 < len(instruments) {
			limit = headerStart(instruments[k+1])
		}
		end := len(bars)
		if k+1 < len(first) {
			end = first[k+1]
		}
		for i := first[k]; i < end; i++ {
			// The last bar of a staff runs to the next staff's header.
			hi := barEnd(i, limit)
			if i+1 == end {
				hi = min(hi, bars[i]+0x40000)
			}
			st.bars = append(st.bars, bar{objects: objectsIn(bars[i], hi)})
		}
		if k < len(names) {
			st.name, st.short, st.instrument = names[k].name, names[k].short, names[k].bracket
		}
		d.staves = append(d.staves, st)
	}
	return d, nil
}

type staffName struct{ name, short, bracket string }

// instruments3 reads the list of instruments after the music, giving each
// of its staves the instrument's names. An instrument's entry is its name,
// its short name, the bracket its staves take ("KeyboardBracket" for a
// brace), two more names, and then how many staves it has.
func instruments3(p []byte, from int) []staffName {
	toks := tokens(p, from, len(p))
	var out []staffName
	for k, t := range toks {
		if !strings.HasSuffix(t.s, "Bracket") || k < 2 || k+2 >= len(toks) {
			continue
		}
		after := toks[k+2].end
		if after+4 > len(p) {
			continue
		}
		n := int(binary.BigEndian.Uint32(p[after:]))
		if n < 1 || n > 8 {
			n = 1
		}
		bracket := "instrument." + strings.TrimSuffix(strings.ToLower(t.s), "bracket")
		for i := 0; i < n; i++ {
			out = append(out, staffName{name: toks[k-2].s, short: toks[k-1].s, bracket: bracket})
		}
	}
	return out
}

type token struct {
	at, end int
	s       string
}

// tokens reads the strings between lo and hi, skipping what is not one.
func tokens(p []byte, lo, hi int) []token {
	var out []token
	for i := lo; i+4 <= hi; {
		n := int(binary.BigEndian.Uint32(p[i:]))
		if n >= 2 && n <= 400 && n%2 == 0 && i+4+n <= hi {
			s := decodeUTF16(p[i+4 : i+4+n])
			if printable(s) {
				out = append(out, token{i, i + 4 + n, s})
				i += 4 + n
				continue
			}
		}
		i++
	}
	return out
}

func printable(s string) bool {
	letters := 0
	for _, r := range s {
		if r < 0x20 || r >= 0xfffe {
			return false
		}
		if r >= 0x2000 {
			return false
		}
		if 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' {
			letters++
		}
	}
	return letters >= 2 || len(s) >= 1 && strings.TrimSpace(s) != "" && letters >= 1
}

// fonts are the faces a text style is set in, which is how the list of
// styles is told from the other strings near it: each style's name is
// followed by its font's.
var fonts = map[string]bool{
	"Times New Roman": true, "Opus": true, "Opus Special": true, "Opus Text": true, "Arial": true,
	"Symbols": true, "Opus Chords": true, "Opus Figured Bass": true, "Opus Ornaments": true,
	"Opus Percussion": true, "Opus Metronome": true, "Opus Special Extra": true,
	"Opus Big Time Signatures": true, "Helvetica": true, "Inkpen2": true, "Inkpen2 Text": true,
	"Reprise": true, "Reprise Text": true, "Opus Std": true, "Opus Text Std": true,
}

// styles3 reads the list of text styles: Title is the fourth, Composer
// the seventh, and so on, though a house style can add its own.
func styles3(p []byte) []string {
	toks := tokens(p, 0, min(len(p), 0x14000))
	var out []string
	for k := 0; k+1 < len(toks); k++ {
		s, next := toks[k], toks[k+1]
		if !fonts[s.s] && fonts[next.s] && next.at-s.end < 40 && len([]rune(s.s)) >= 2 {
			out = append(out, s.s)
		}
	}
	return out
}

// readNoteRest3 reads a note, chord or rest as Sibelius 3 writes it.
func readNoteRest3(b []byte) (noteRest, error) {
	if len(b) < 10 {
		return noteRest{}, errors.New("a note record is cut short")
	}
	nr := noteRest{code: b[0] &^ 0x40, grace: b[0]&0x40 != 0}
	n := int(b[8])
	q := 9
	for i := 0; i < n; i++ {
		if q+10 > len(b) || b[q] != 0x4b {
			return nr, errors.New("a note of a chord is not where it should be")
		}
		tied := b[q+1]&0x80 != 0
		j := q + 2
		if tied {
			j += 7
		}
		if j+8 > len(b) || b[j+1]%2 != 0 || !fits(int(b[j]), int(b[j+1])/2) || b[j+7] != 0xff {
			return nr, errors.New("a note's pitch is not where it should be")
		}
		nr.notes = append(nr.notes, note{diatonic: int(b[j]), midi: int(b[j+1]) / 2, tied: tied})
		q = j + 8
	}
	return nr, nil
}

// text3 reads a text object: 0x20, the words, and the number of the style
// they are set in, given back as the name the newer files would use so the
// rest of the reader need not know the difference.
func text3(b []byte, styles []string) (words, style string, ok bool) {
	if len(b) < 6 || b[0] != 0x20 {
		return "", "", false
	}
	words, end, ok := readString(b, 1)
	if !ok || end >= len(b) {
		return "", "", false
	}
	n := int(b[end])
	name := ""
	if n < len(styles) {
		name = styles[n]
	}
	return words, styleID[name], true
}

// styleID is the newer files' name for each of Sibelius 3's text styles
// that is read.
var styleID = map[string]string{
	"Title":                      "text.system.page_aligned.title",
	"Subtitle":                   "text.system.page_aligned.subtitle",
	"Composer":                   "text.system.page_aligned.composer",
	"Lyricist":                   "text.system.page_aligned.lyricist",
	"Copyright":                  "text.system.page_aligned.copyright",
	"Tempo":                      "text.system.tempo",
	"Metronome mark":             "text.system.metronome",
	"Expression":                 "text.staff.expression",
	"Technique":                  "text.staff.technique",
	"Plain text":                 "text.staff.plain",
	"Instrument names":           "text.staff.instrumentname",
	"Small text":                 "text.staff.plain",
	"Boxed text":                 "text.staff.plain",
	"Fingering":                  "text.staff.fingering",
	"Chord symbol":               "text.staff.chordsymbol",
	"Rehearsal marks":            "text.system.rehearsalmark",
	"Repeat (D.C./D.S./To Coda)": "text.system.repeat",
}

// tupletRatio3 reads a Sibelius 3 tuplet: its figure as text, the style's
// number, three bytes, then the ratio.
func tupletRatio3(b []byte) (actual, normal int) {
	for i := 8; i+6 < len(b); i++ {
		if b[i] != 0x20 {
			continue
		}
		_, end, ok := readString(b, i+1)
		if !ok || end+5 >= len(b) || end-i > 20 {
			continue
		}
		a, n := int(b[end+4]), int(b[end+5])
		if a >= 2 && a <= 32 && n >= 1 && n <= 32 {
			return a, n
		}
	}
	return 0, 0
}

// octave3 reads how many octaves a Sibelius 3 octave line moves by, from
// the number of its style: the first four styles are 8va, 8vb, 15ma, 15mb.
func octave3(b []byte) int {
	if len(b) < 9 {
		return 0
	}
	switch b[8] {
	case 0:
		return 1
	case 1:
		return -1
	case 2:
		return 2
	case 3:
		return -2
	}
	return 0
}

// clefs3 are Sibelius 3's clefs by number.
var clefs3 = map[byte]string{0: "clef.treble", 1: "clef.alto", 2: "clef.tenor", 3: "clef.bass", 4: "clef.percussion"}
