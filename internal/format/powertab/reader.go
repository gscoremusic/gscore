/*
 * reader.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Reading a Power Tab Editor 1.7 file.
 *
 * A .ptb is a Windows MFC archive: little-endian numbers, strings with
 * their length in front, and every list of objects written as a count and
 * then each object behind a class tag. What is read here is the file's own
 * shape — a song header, then a guitar score and a bass score, each a list
 * of systems holding staves of numbered positions — and nothing is made of
 * it yet. powertab.go turns that into music.
 *
 * The layout is the one Power Tab Editor 1.7 writes, as TuxGuitar's reader
 * (app.tuxguitar.io.ptb) and Power Tab Editor 2's reader of the old format
 * (source/formats/powertab_old) both read it. Neither is copied: this is
 * written from the layout they agree on.
 */

package powertab

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// The magic and the one version read: Power Tab Editor 1.7. Versions 1.0
// to 1.5 lay a system out differently and are not read.
const (
	magic      = "ptab"
	version1_7 = 4
)

// errShort is the file ending before what it said was in it.
var errShort = errors.New("the file ends early")

// stream reads the archive. Once anything goes wrong every read after it
// returns nothing, so a damaged file is read as far as it goes and the
// error says where it stopped.
type stream struct {
	b   []byte
	off int
	err error
	// where names what was being read, for the error.
	where string
}

func (s *stream) fail(err error) {
	if s.err == nil {
		s.err = fmt.Errorf("%w (at byte %d, reading %s)", err, s.off, s.where)
	}
}

func (s *stream) take(n int) []byte {
	if s.err != nil {
		return nil
	}
	if n < 0 || s.off+n > len(s.b) {
		s.fail(errShort)
		return nil
	}
	out := s.b[s.off : s.off+n]
	s.off += n
	return out
}

func (s *stream) u8() int {
	b := s.take(1)
	if b == nil {
		return 0
	}
	return int(b[0])
}

func (s *stream) u16() int {
	b := s.take(2)
	if b == nil {
		return 0
	}
	return int(binary.LittleEndian.Uint16(b))
}

func (s *stream) u32() uint32 {
	b := s.take(4)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}

func (s *stream) i32() int { return int(int32(s.u32())) }

func (s *stream) skip(n int) { s.take(n) }

// str is an MFC string: a byte of length, or 0xff and a word, or 0xffff
// and a double word. The text is Latin-1, which is what Windows wrote.
func (s *stream) str() string {
	n := s.u8()
	if n == 0xff {
		n = s.u16()
		if n == 0xffff {
			n = int(s.u32())
		}
	}
	b := s.take(n)
	if b == nil {
		return ""
	}
	var sb strings.Builder
	for _, c := range b {
		sb.WriteRune(rune(c))
	}
	return sb.String()
}

// count is how many objects a list holds: a word, or 0xffff and a double
// word. A count no file could hold is the archive gone wrong, not a list.
func (s *stream) count() int {
	n := s.u16()
	if n == 0xffff {
		n = int(s.u32())
	}
	if n > len(s.b)-s.off {
		s.fail(fmt.Errorf("a list of %d things where the file has room for fewer", n))
		return 0
	}
	return n
}

// tag is the class tag in front of each object of a list: a new class with
// its name, a class already seen, or a large object number. Only how much
// of the file it takes matters here; the order of the lists says what the
// objects are.
func (s *stream) tag() {
	t := s.u16()
	switch t {
	case 0xffff:
		s.skip(2) // schema
		s.skip(s.u16())
	case 0x7fff:
		s.skip(4)
	}
}

// list reads a list of objects, each with the function given.
func (s *stream) list(read func()) {
	n := s.count()
	for i := 0; i < n && s.err == nil; i++ {
		s.tag()
		read()
	}
}

// The file's own shape.

type header struct {
	lesson                         bool
	title, artist, album, subtitle string
	composer, lyricist, arranger   string
	transcriber, copyright         string
	lyrics, notes                  string
	year                           int
}

type document struct {
	header header
	scores [2]score // the guitar score, then the bass score
	// trailing is what was left after the two scores and the document's
	// font settings: the tab's line spacing and the fades, twelve bytes in
	// a file read right.
	trailing int
}

type guitar struct {
	number      int
	name        string
	preset      int
	volume, pan int
	capo        int
	// tuning is the open strings, as MIDI notes, highest string first.
	tuning []int
}

type chordName struct {
	key, formula, mods, extra int
}

type guitarIn struct {
	system, staff, position int
	// guitars is the guitars that play on the staff from here, a bit for
	// each guitar's number; slashes the ones that play the system's rhythm
	// slashes.
	guitars, slashes int
}

// diagram is a chord diagram: the chord's name and the fret each string is
// stopped at, highest string first, with fretMuted for a string not played.
type diagram struct {
	name  chordName
	frets []int
}

const (
	fretMuted  = 0xfe
	fretUnused = 0xff
)

// rect is a rectangle on the page, in Power Tab's drawing units.
type rect struct{ left, top, right, bottom int }

// floating is words placed freely on the page, by where they are drawn.
type floating struct {
	text string
	at   rect
}

type tempoMarker struct {
	system, position int
	data             uint32
	text             string
}

type dynamic struct {
	system, staff, position int
	volume                  int
}

type ending struct {
	system, position int
	numbers          int
}

type score struct {
	texts     []floating
	guitars   []guitar
	diagrams  []diagram
	guitarIns []guitarIn
	tempos    []tempoMarker
	dynamics  []dynamic
	endings   []ending
	systems   []system
}

type barline struct {
	position int
	kind     int // see barTypes
	repeats  int
	key      int
	time     uint32
	letter   int
	mark     string
}

// The barline types.
const (
	barSingle = iota
	barDouble
	barFree
	barRepeatStart
	barRepeatEnd
	barFine
)

type direction struct {
	position int
	symbols  []int // each: the symbol in the high byte, the repeat in the low bits
}

type chordText struct {
	position int
	name     chordName
}

type system struct {
	at rect
	// spacing is the distance between two positions, in drawing units.
	spacing    int
	start, end barline
	directions []direction
	chords     []chordText
	slashes    []slash
	staves     []staff
	bars       []barline
}

// slash is a rhythm slash: a beat of the chord named above it, drawn over
// the staves, or a single note where its data says so.
type slash struct {
	position int
	beaming  int    // the triplet in the top three bits
	data     uint32 // the flags, the duration's power of two in bits 21-23, a single note's string and fret on top
}

type staff struct {
	data   int // the clef in the top bits, the strings below
	voices [2][]position
}

type position struct {
	position int
	beaming  int
	data     uint32 // the flags in the low 24 bits, the duration on top
	multibar int    // bars of rest, where this is a multibar rest
	notes    []note
	// slash is a rhythm slash with no notes known for it: a beat to play
	// the chord on, written as a slash. See slashes.go.
	slash bool
}

type note struct {
	stringFret int // the string in the top three bits, the fret below
	flags      int
	slide      uint32 // 0 where there is none
	bend       uint32
	harmonic   bool // artificial or tapped
	trill      bool
}

// parse reads a whole file.
func parse(b []byte) (*document, error) {
	s := &stream{b: b, where: "the header"}
	if len(b) >= 4 && string(b[:4]) != magic {
		zero := true
		for _, c := range b {
			if c != 0 {
				zero = false
				break
			}
		}
		if zero {
			return nil, errors.New("every byte of the file is zero: it holds nothing to read")
		}
		return nil, errors.New("this is not a Power Tab file")
	}
	s.skip(4)
	if v := s.u16(); v != version1_7 {
		if s.err != nil {
			return nil, s.err
		}
		return nil, fmt.Errorf("this is a Power Tab file of an older version (%d) than 1.7, which is the one read", v)
	}
	d := &document{}
	d.header = readHeader(s)
	for i := range d.scores {
		if i == 0 {
			s.where = "the guitar score"
		} else {
			s.where = "the bass score"
		}
		d.scores[i] = readScore(s)
	}
	s.where = "the font settings"
	for i := 0; i < 3; i++ {
		readFont(s)
	}
	d.trailing = len(b) - s.off
	return d, s.err
}

func readHeader(s *stream) header {
	var h header
	if s.u8() == 1 {
		h.lesson = true
		h.title = s.str()
		h.subtitle = s.str()
		s.skip(2) // the style
		s.skip(1) // the level
		h.composer = s.str()
		h.notes = s.str()
		h.copyright = s.str()
		return h
	}
	s.skip(1) // the content type
	h.title = s.str()
	h.artist = s.str()
	switch s.u8() {
	case 0: // a public audio release
		s.skip(1)
		h.album = s.str()
		h.year = s.u16()
		s.skip(1)
	case 1: // a video
		h.album = s.str()
		s.skip(1)
	case 2: // a bootleg
		h.album = s.str()
		s.skip(4)
		h.year = s.u16()
	}
	if s.u8() == 0 { // the author is known
		h.composer = s.str()
		h.lyricist = s.str()
	}
	h.arranger = s.str()
	h.transcriber = s.str()
	if bass := s.str(); h.transcriber == "" {
		h.transcriber = bass
	}
	h.copyright = s.str()
	h.lyrics = s.str()
	h.notes = s.str()
	s.str() // the bass score's notes
	return h
}

func readChordName(s *stream) chordName {
	return chordName{key: s.u16(), formula: s.u8(), mods: s.u16(), extra: s.u8()}
}

func readScore(s *stream) score {
	var sc score
	s.list(func() {
		g := guitar{number: s.u8(), name: s.str(), preset: s.u8(), volume: s.u8(), pan: s.u8()}
		s.skip(4) // reverb, chorus, tremolo, phaser
		g.capo = s.u8()
		s.str()   // the tuning's name
		s.skip(1) // how the notation is offset, and sharps or flats
		n := s.u8()
		for i := 0; i < n; i++ {
			g.tuning = append(g.tuning, s.u8())
		}
		sc.guitars = append(sc.guitars, g)
	})
	s.list(func() {
		d := diagram{name: readChordName(s)}
		s.skip(1) // the top fret, which only says where the drawing starts
		n := s.u8()
		for i := 0; i < n; i++ {
			d.frets = append(d.frets, s.u8())
		}
		sc.diagrams = append(sc.diagrams, d)
	})
	s.list(func() {
		f := floating{text: s.str(), at: readRect(s)}
		s.skip(1) // the alignment and the border
		readFont(s)
		sc.texts = append(sc.texts, f)
	})
	s.list(func() {
		gi := guitarIn{system: s.u16(), staff: s.u8(), position: s.u8()}
		gi.slashes = s.u8()
		gi.guitars = s.u8()
		sc.guitarIns = append(sc.guitarIns, gi)
	})
	s.list(func() {
		t := tempoMarker{system: s.u16(), position: s.u8(), data: s.u32()}
		t.text = s.str()
		sc.tempos = append(sc.tempos, t)
	})
	s.list(func() {
		d := dynamic{system: s.u16(), staff: s.u8(), position: s.u8()}
		d.volume = s.u16() >> 8 // the staff's; the low byte is the slashes'
		sc.dynamics = append(sc.dynamics, d)
	})
	s.list(func() {
		e := ending{system: s.u16(), position: s.u8()}
		e.numbers = int(s.u32() >> 16)
		sc.endings = append(sc.endings, e)
	})
	s.list(func() { sc.systems = append(sc.systems, readSystem(s)) })
	return sc
}

func readFont(s *stream) {
	s.str()
	s.skip(8) // size, weight
	s.skip(3) // italic, underline, strike-out
	s.skip(4) // colour
}

func readBarline(s *stream) barline {
	b := barline{position: s.u8()}
	t := s.u8()
	b.kind, b.repeats = t>>5, t&0x1f
	b.key = s.u8()
	b.time = s.u32()
	s.skip(1) // pulses
	b.letter = s.u8()
	b.mark = s.str()
	return b
}

func readRect(s *stream) rect {
	return rect{left: s.i32(), top: s.i32(), right: s.i32(), bottom: s.i32()}
}

func readSystem(s *stream) system {
	var sy system
	sy.at = readRect(s)
	end := s.u8()
	sy.spacing = s.u8()
	s.skip(3) // the room above and below the slashes, and any more asked for
	sy.end = barline{kind: end >> 5, repeats: end & 0x1f}
	sy.start = readBarline(s)
	s.list(func() {
		d := direction{position: s.u8()}
		n := s.u8()
		for i := 0; i < n; i++ {
			d.symbols = append(d.symbols, s.u16())
		}
		sy.directions = append(sy.directions, d)
	})
	s.list(func() {
		c := chordText{position: s.u8()}
		c.name = readChordName(s)
		sy.chords = append(sy.chords, c)
	})
	s.list(func() {
		sy.slashes = append(sy.slashes, slash{position: s.u8(), beaming: s.u8(), data: s.u32()})
	})
	s.list(func() {
		st := staff{data: s.u8()}
		s.skip(4) // spacing
		for v := range st.voices {
			s.list(func() { st.voices[v] = append(st.voices[v], readPosition(s)) })
		}
		sy.staves = append(sy.staves, st)
	})
	s.list(func() { sy.bars = append(sy.bars, readBarline(s)) })
	return sy
}

func readPosition(s *stream) position {
	p := position{position: s.u8(), beaming: s.u16(), data: s.u32()}
	n := s.u8()
	for i := 0; i < n; i++ {
		v := s.u32()
		if v>>24 == 'j' {
			p.multibar = int(v & 0xffff)
		}
	}
	s.list(func() { p.notes = append(p.notes, readNote(s)) })
	return p
}

func readNote(s *stream) note {
	n := note{stringFret: s.u8(), flags: s.u16()}
	k := s.u8()
	for i := 0; i < k; i++ {
		v := s.u32()
		switch v >> 24 {
		case 'd':
			n.slide = v
		case 'e':
			n.bend = v
		case 'f', 'h':
			n.harmonic = true
		case 'g':
			n.trill = true
		}
	}
	return n
}
