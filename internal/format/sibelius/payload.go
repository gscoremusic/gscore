/*
 * payload.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The inside of the score chunk, as Sibelius 7.5, 8, and 8.6 to 2022.5
 * write it.
 *
 * Nothing in it is named and nothing says how long it is. What is known was
 * worked out by reading files against the pages they print, and it is this.
 *
 * The music is a run of staves: first the system staff, which carries what
 * belongs to every staff at once — time and key signatures, tempo, the
 * title — and then each staff of the score in turn. A staff is a header and
 * then one record per bar, and the number of bars is the same in all of
 * them. A bar record is a fixed run of bytes beginning 0x18 and twelve
 * zeros, then the objects written in that bar.
 *
 * Every object in a bar opens the same way, and that opening is what is
 * searched for:
 *
 *	type      u8      0x29 a note, chord or rest; 0x07 a clef; and so on
 *	position  u16     where in the bar, in 256ths of a quarter note
 *	offsets   4×i32   how far it was dragged on the page
 *	voices    u8      a bit for each voice it is in
 *	48 ff 00 00 00 00 00 00 00 ff
 *	hidden    u8      1 for an object hidden from the page
 *	…  ff ff ff ff 00 00 00 00
 *
 * after which comes what is particular to the type. A few types slip eight
 * bytes in after the first offset; they are told by what those bytes are.
 *
 * Everything is big-endian, and a string is a byte count and UTF-16.
 */

package sibelius

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"unicode/utf16"
)

// Object types, in this layout.
const (
	tClef       = 0x07
	tBarline    = 0x08
	tTime       = 0x09
	tKey        = 0x0a
	tArpeggio   = 0x0d
	tCresc      = 0x0e
	tDim        = 0x0f
	tOctava     = 0x11
	tPedal      = 0x12
	tSlur       = 0x14
	tTuplet     = 0x18
	tLyric      = 0x19
	tSystemText = 0x21
	tStaffText  = 0x22
	tInstrument = 0x27
	tBarRest    = 0x28
	tNoteRest   = 0x29
	tPartText   = 0x2a // the part's name, on the page of a part
)

// endOfBar is the position Sibelius gives an object standing against the
// barline at the end of its bar: a clef for the next bar, mostly.
const endOfBar = 0x7f00

var (
	anchor    = []byte{0x48, 0xff, 0, 0, 0, 0, 0, 0, 0, 0xff}
	bodyMark  = []byte{0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0}
	wideMark  = []byte{0, 0, 0, 2, 0, 0, 0, 1}
	nameStyle = utf16be("text.instrumentname")
)

// findBars finds the bar records of a payload.
//
// A bar record opens with its type and twelve zeros. In the files of
// Sibelius 8.6 to 2020.1 the type is 0x18 and a 5 follows at once; from
// 2020.3 the type is 0x22, and a byte of flags and four zeros stand
// between.
func findBars(p []byte, version uint32) []int {
	twelve := make([]byte, 12)
	if version>>16 <= 0x3f {
		return indexAll(p, append(append([]byte{0x18}, twelve...), 0x05))
	}
	var out []int
	for _, i := range indexAll(p, append([]byte{0x22}, twelve...)) {
		if i+19 <= len(p) && p[i+13] <= 1 && bytes.Equal(p[i+14:i+18], []byte{0, 0, 0, 0}) && p[i+18] == 5 {
			out = append(out, i)
		}
	}
	return out
}

// object is one thing written in a bar.
type object struct {
	typ  byte
	pos  int
	mask byte // voices
	// hidden says the object is there and is not printed: Edit ▸ Hide.
	hidden bool
	body   []byte
	where  int // offset of the anchor, for reports
}

type bar struct {
	objects []object
}

type staffRec struct {
	name, short string
	instrument  string // Sibelius's name for it: "instrument.keyboard.piano"
	header      []object
	bars        []bar
}

type document struct {
	info   []string // the score's details: see scoreInfo
	legacy *legacy  // set for a Sibelius 3 file; see payload3.go
	short  bool     // notes are written the shorter way of Sibelius 7.5 and 8
	header []object // before the first bar of the system staff
	system []bar
	staves []staffRec
}

// parse finds the staves and bars of a score payload.
func parse(p []byte, version uint32) (*document, error) {
	bars := findBars(p, version)
	if len(bars) == 0 {
		return nil, errors.New("no bars were found")
	}
	// A staff starts where its name is written: the first bar after a name
	// is the first bar of a staff. The bars before the first name are the
	// system staff's.
	names := indexAll(p, nameStyle)
	var starts []int // indices into bars
	ni := 0
	for i, b := range bars {
		found := false
		lo := 0
		if i > 0 {
			lo = bars[i-1]
		}
		for ni < len(names) && names[ni] < b {
			if names[ni] > lo {
				found = true
			}
			ni++
		}
		if found && i > 0 {
			starts = append(starts, i)
		}
	}
	if len(starts) == 0 {
		return nil, errors.New("no staves were found")
	}
	anchors := indexAll(p, anchor)
	objectsIn := func(lo, hi int) []object {
		var out []object
		for i := sort.SearchInts(anchors, lo+1); i < len(anchors) && anchors[i] < hi; i++ {
			o, ok := objectAt(p, anchors[i], hi)
			if !ok {
				continue
			}
			// What is hidden is left out, as it is left off the page —
			// but for a tuplet, which is hidden for the eye and still
			// there for the count. A piece in triplets throughout prints
			// the 3 over its first bars and hides the rest; read without
			// them, every note after was a third too long and ran into
			// the next.
			if o.hidden && o.typ != tTuplet {
				continue
			}
			out = append(out, o)
		}
		return out
	}
	d := &document{info: scoreInfo(p), short: version>>16 < firstLong}
	// The system staff's header: what stands before its first bar, which
	// is the score's opening key and time.
	d.header = objectsIn(max(0, bars[0]-0x2000), bars[0])

	// Each staff runs from its first bar to the next staff's first bar,
	// and the next staff's header — its clef, key and name — is written
	// after the last bar, before that first bar. So the objects after a
	// staff's last bar record are split between the two.
	var headers [][]object // headers[k] is the header of staff k
	ends := append(append([]int(nil), starts...), len(bars))
	from := 0
	for si, end := range ends {
		var rec []bar
		for i := from; i < end; i++ {
			hi := len(p)
			if i+1 < len(bars) {
				hi = bars[i+1]
			} else {
				// The last bar of all runs into whatever the file keeps
				// after the music.
				hi = min(hi, bars[i]+0x40000)
			}
			objs := objectsIn(bars[i], hi)
			if i == end-1 && end < len(bars) {
				var next []object
				objs, next = splitHeader(objs)
				headers = append(headers, next)
			}
			rec = append(rec, bar{objects: objs})
		}
		if si == 0 {
			d.system = rec
		} else {
			first := starts[si-1]
			st := staffRec{bars: rec}
			if si-1 < len(headers) {
				st.header = headers[si-1]
			}
			st.name, st.short = staffNames(p[bars[first-1]:bars[first]])
			st.instrument, _, _ = findString(p[bars[first-1]:bars[first]], "instrument.")
			d.staves = append(d.staves, st)
		}
		from = end
	}
	return d, nil
}

// scoreInfo reads the score's own details, as File ▸ Score Info shows
// them: the title first, the composer third, the lyricist seventh.
//
// They stand near the top of the payload, a fixed way after two strings
// that are always there: the name a PDF of the score is saved under —
// "%f - %p.pdf" until somebody changes it — and the paper size.
func scoreInfo(p []byte) []string {
	head := p[:min(len(p), 0x4000)]
	pdf := bytes.Index(head, utf16be(".pdf"))
	if pdf < 0 {
		return nil
	}
	// The end of that string, and the paper size a fixed way after it.
	end := pdf + len(utf16be(".pdf"))
	_, paperEnd, ok := readString(p, end+0x4d)
	if !ok {
		return nil
	}
	var out []string
	at := paperEnd + 0x27
	for i := 0; i < 9; i++ {
		s, next, ok := readString(p, at)
		if !ok {
			return nil
		}
		out = append(out, s)
		at = next
	}
	return out
}

// splitHeader divides the objects found after a staff's last bar record
// between that bar and the header of the staff that follows: the header
// is the instrument's name and the clef and key standing against the
// barline just before it.
func splitHeader(objs []object) (bar, header []object) {
	k := -1
	for i, o := range objs {
		if o.typ == tInstrument {
			k = i
			break
		}
	}
	if k < 0 {
		return objs, nil
	}
	for k > 0 {
		o := objs[k-1]
		if o.pos != endOfBar || (o.typ != tClef && o.typ != tKey) {
			break
		}
		k--
	}
	return objs[:k], objs[k:]
}

// objectAt reads the object whose anchor is at a, with its body running no
// further than hi.
func objectAt(p []byte, a, hi int) (object, bool) {
	if a < 0x1c || a+len(anchor)+1 > len(p) {
		return object{}, false
	}
	o := object{mask: p[a-1], where: a, hidden: p[a+len(anchor)] != 0}
	if wide(p, a) {
		o.typ = p[a-0x1c]
		o.pos = int(binary.BigEndian.Uint16(p[a-0x1b:]))
	} else {
		o.typ = p[a-0x14]
		o.pos = int(binary.BigEndian.Uint16(p[a-0x13:]))
	}
	end := bytes.Index(p[a:min(hi, a+0x100)], bodyMark)
	if end < 0 {
		return object{}, false
	}
	start := a + end + len(bodyMark)
	stop := hi
	// The body runs up to the next object's opening, which begins with its
	// type 0x14 bytes before its anchor — or 0x1c, for the wider kind.
	if next := bytes.Index(p[start:hi], anchor); next >= 0 {
		n := start + next
		back := 0x14
		if n >= 0x1c && wide(p, n) {
			back = 0x1c
		}
		stop = max(start, n-back)
	}
	o.body = p[start:stop]
	return o, true
}

// wide says the object whose anchor is at a is of the kind that slips eight
// bytes in after its first offset: a 2 and then a 1 — or, in the files of
// Sibelius 7.5 and 8, a 2 and a 2, which is how every time signature and
// key change after the first is written there. Read as the narrow kind,
// the type was taken from the middle of an offset and the change of meter
// at bar 64 of "The Sailboat" was not seen at all.
func wide(p []byte, a int) bool {
	return bytes.Equal(p[a-0x15:a-0xe], wideMark[:7]) && (p[a-0xe] == 1 || p[a-0xe] == 2)
}

// voice is the first voice the object is in, from 0.
func (o object) voice() int {
	for v := 0; v < 4; v++ {
		if o.mask&(1<<v) != 0 {
			return v
		}
	}
	return 0
}

// staffNames reads the names a staff is labelled with, full and short.
func staffNames(hdr []byte) (string, string) {
	var got []string
	for _, at := range indexAll(hdr, nameStyle) {
		if s, ok := stringBefore(hdr, at-4); ok {
			got = append(got, s)
		}
	}
	switch len(got) {
	case 0:
		return "", ""
	case 1:
		return got[0], ""
	}
	return got[0], got[1]
}

// stringBefore reads the string whose last byte is just before end: a
// count and UTF-16, found by trying each length that fits.
func stringBefore(b []byte, end int) (string, bool) {
	for n := 0; n <= 400 && end-n-4 >= 0; n += 2 {
		if int(binary.BigEndian.Uint32(b[end-n-4:])) == n {
			return decodeUTF16(b[end-n : end]), true
		}
	}
	return "", false
}

// readString reads a count and UTF-16 at off, returning the string and the
// offset after it.
func readString(b []byte, off int) (string, int, bool) {
	if off+4 > len(b) {
		return "", off, false
	}
	n := int(binary.BigEndian.Uint32(b[off:]))
	if n < 0 || n%2 != 0 || off+4+n > len(b) || n > 0x10000 {
		return "", off, false
	}
	return decodeUTF16(b[off+4 : off+4+n]), off + 4 + n, true
}

// findString finds the first string in b that starts with prefix, and
// returns it with the offset just after it.
func findString(b []byte, prefix string) (string, int, bool) {
	at := bytes.Index(b, utf16be(prefix))
	if at < 4 {
		return "", 0, false
	}
	s, end, ok := readString(b, at-4)
	return s, end, ok
}

func decodeUTF16(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.BigEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}

func utf16be(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, 2*len(u))
	for i, c := range u {
		binary.BigEndian.PutUint16(out[2*i:], c)
	}
	return out
}

func indexAll(b, sep []byte) []int {
	var out []int
	for i := 0; ; {
		j := bytes.Index(b[i:], sep)
		if j < 0 {
			return out
		}
		out = append(out, i+j)
		i += j + 1
	}
}

// note is one notehead of a chord.
type note struct {
	diatonic int // steps from the C below the bass staff: middle C is 35
	midi     int
	tied     bool // tied to the next note of the same pitch
}

// noteRest is a note, a chord or a rest.
type noteRest struct {
	code  byte   // the written value: 7 an eighth, 8 a quarter; 0x10 a dot
	grace bool   // a grace note, which takes no time of its own
	artic uint16 // articulations, the first of Sibelius's list in the top bit
	notes []note
}

// readNoteRest reads the body of a note, chord or rest.
func readNoteRest(b []byte) (noteRest, error) {
	if len(b) < 8 {
		return noteRest{}, errors.New("a note record is cut short")
	}
	nr := noteRest{code: b[0] &^ 0x40, grace: b[0]&0x40 != 0, artic: binary.BigEndian.Uint16(b[2:])}
	n := int(b[7])
	q := 8
	for i := 0; i < n; i++ {
		if i > 0 {
			// The next note is where the last one's trailing fields end —
			// twelve bytes on in the older layout; further, and by as much
			// as the tie written into it, in the newer — so it is found by
			// its shape.
			q = nextNote(b, q)
		}
		if q < 0 || q+2 > len(b) || b[q] != 0x4b {
			return nr, fmt.Errorf("note %d of a chord of %d is not where it should be", i+1, n)
		}
		tied := b[q+1]&0x80 != 0
		j := q + 2
		if tied {
			j = afterTie(b, q+2)
		}
		end := pitchEnd(b, j)
		if end < 0 {
			return nr, errors.New("a note's pitch is not where it should be")
		}
		nr.notes = append(nr.notes, note{diatonic: int(b[j]), midi: int(b[j+1]) / 2, tied: tied})
		q = end + 2
	}
	return nr, nil
}

// firstLong is the first format version whose notes repeat their staff step
// after the pitch, which is how readNoteRest finds where each one ends.
const firstLong = 0x3f

// shortTie is what a tied note of Sibelius 7.5 and 8 carries between its
// flags and its step.
const shortTie = 63

// recordTail is what follows the last note of a record, and a rest's value
// where it has no notes at all.
var recordTail = []byte{0x1d, 0x02}

// readNoteRestShort reads the body of a note, chord or rest as Sibelius 7.5
// and 8 write it.
//
// The record opens as the later one does — the value, the articulations,
// how many notes — and each note is the same 0x4b, flags, staff step and
// doubled key number, then the notehead's nudge and a byte of flags. What
// differs is how a note ends. The later files write the step a second time
// and a note is found by it; these close a note with 0xff and write
// nothing after, so the next note, or the tail of the record, begins
// there. How many bytes stand before that 0xff goes by the flags — three
// or six, in every file seen — so the end is looked for rather than
// counted. A tied note carries its tie between the flags and the step, as
// later, but as sixty-three bytes of numbers where the later files spell
// out the tie's style.
func readNoteRestShort(b []byte) (noteRest, error) {
	if len(b) < 8 {
		return noteRest{}, errors.New("a note record is cut short")
	}
	nr := noteRest{code: b[0] &^ 0x40, grace: b[0]&0x40 != 0, artic: binary.BigEndian.Uint16(b[2:])}
	n := int(b[7])
	q := 8
	for i := 0; i < n; i++ {
		if q+2 > len(b) || b[q] != 0x4b {
			return nr, fmt.Errorf("note %d of a chord of %d is not where it should be", i+1, n)
		}
		tied := b[q+1]&0x80 != 0
		j := q + 2
		if tied {
			j += shortTie
		}
		if j+4 > len(b) || b[j+1]%2 != 0 || !fits(int(b[j]), int(b[j+1])/2) {
			return nr, errors.New("a note's pitch is not where it should be")
		}
		end := shortNoteEnd(b, j+4, i == n-1)
		if end < 0 {
			return nr, errors.New("a note does not end where it should")
		}
		nr.notes = append(nr.notes, note{diatonic: int(b[j]), midi: int(b[j+1]) / 2, tied: tied})
		q = end + 1
	}
	return nr, nil
}

// shortNoteEnd finds the 0xff a note closes with, from from: the one
// followed by the next note of the chord, or by the record's tail after
// the last.
func shortNoteEnd(b []byte, from int, last bool) int {
	for k := from; k < from+16 && k+1 < len(b); k++ {
		if b[k] != 0xff {
			continue
		}
		if last && bytes.HasPrefix(b[k+1:], recordTail) || !last && b[k+1] == 0x4b {
			return k
		}
	}
	return -1
}

// nextNote finds the next note of a chord from from: the 0x4b a note opens
// with, followed by a pitch or by a tie and then a pitch.
func nextNote(b []byte, from int) int {
	for k := from; k+4 <= len(b) && k < from+0x400; k++ {
		if b[k] != 0x4b {
			continue
		}
		switch {
		case b[k+1] == 0 && pitchEnd(b, k+2) >= 0:
			return k
		case b[k+1]&0x80 != 0 && afterTie(b, k+2) >= 0:
			return k
		}
	}
	return -1
}

// pitchEnd checks that the bytes at j are a pitch — the staff step, twice
// the key number, the notehead's nudge sideways, a byte of flags and as
// many bytes as they call for, then the step again — and returns where the
// byte before that second step is, or -1.
func pitchEnd(b []byte, j int) int {
	if j < 0 || j+4 > len(b) {
		return -1
	}
	dia, m2 := int(b[j]), int(b[j+1])
	if m2%2 != 0 || !fits(dia, m2/2) {
		return -1
	}
	for k := j + 4; k <= j+14 && k+1 < len(b); k++ {
		if int(b[k+1]) == dia && (b[k] == 0xff || b[k] < 0x20) {
			return k
		}
	}
	return -1
}

// afterTie finds a tied note's pitch. The tie is written inside the note,
// ahead of the pitch — its style, "DEFAULT" and "LINEAR", and a few bytes
// of its own — so the pitch is looked for after the last of those strings.
func afterTie(b []byte, from int) int {
	at := bytes.Index(b[from:min(len(b), from+0x100)], tieStyle)
	if at >= 4 {
		p := from + at - 4
		for k := 0; k < 3; k++ {
			_, next, ok := readString(b, p)
			if !ok {
				break
			}
			p = next
		}
		from = p
	}
	for j := from; j+4 <= len(b) && j < from+0x80; j++ {
		if pitchEnd(b, j) >= 0 {
			return j
		}
	}
	return -1
}

var tieStyle = utf16be("line.staff.tie")

// fits says a key number is the step's natural or within two semitones of
// it, which every spelled pitch is.
func fits(dia, midi int) bool {
	if dia < 7 || dia > 127 || midi < 12 || midi > 127 {
		return false
	}
	nat := naturalMIDI(dia)
	return midi-nat >= -2 && midi-nat <= 2
}

var naturalSemis = [7]int{0, 2, 4, 5, 7, 9, 11}

func naturalMIDI(dia int) int {
	o, s := floorDiv(dia-35, 7)
	return 60 + 12*o + naturalSemis[s]
}

func floorDiv(a, b int) (int, int) {
	q, r := a/b, a%b
	if r < 0 {
		q--
		r += b
	}
	return q, r
}

// span is the length a line object covers, in ticks from where it starts.
func span(b []byte) int {
	if len(b) < 4 {
		return 0
	}
	return int(binary.BigEndian.Uint32(b))
}

// text reads a text object: the words and the style they are set in.
func text(b []byte) (words, style string, ok bool) {
	if len(b) < 5 {
		return "", "", false
	}
	words, end, ok := readString(b, 1)
	if !ok {
		return "", "", false
	}
	style, _, ok = readString(b, end)
	return words, style, ok
}
