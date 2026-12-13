/*
 * powertab_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The files these read are written here, byte by byte, in the layout Power
 * Tab Editor 1.7 writes: real .ptb files belong to the people who made
 * them, and the corpus test reads those (see corpus_test.go).
 */

package powertab

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// ptw writes a Power Tab archive.
type ptw struct{ bytes.Buffer }

func (w *ptw) u8(v int)     { w.WriteByte(byte(v)) }
func (w *ptw) u16(v int)    { binary.Write(&w.Buffer, binary.LittleEndian, uint16(v)) }
func (w *ptw) u32(v uint32) { binary.Write(&w.Buffer, binary.LittleEndian, v) }
func (w *ptw) str(s string) {
	w.u8(len(s))
	w.WriteString(s)
}

// list writes a count and each object behind a class tag: the first a new
// class with its name, the rest the class already seen.
func (w *ptw) list(name string, items ...func()) {
	w.u16(len(items))
	for i, item := range items {
		if i == 0 {
			w.u16(0xffff)
			w.u16(1)
			w.u16(len(name))
			w.WriteString(name)
		} else {
			w.u16(0x8001)
		}
		item()
	}
}

func (w *ptw) barline(pos, kind, repeats, key int, time uint32, letter int, mark string) {
	w.u8(pos)
	w.u8(kind<<5 | repeats)
	w.u8(key)
	w.u32(time)
	w.u8(0)
	w.u8(letter)
	w.str(mark)
}

func meter(beats, value int) uint32 {
	log := 0
	for 1<<log < value {
		log++
	}
	return uint32(beats-1)<<27 | uint32(log)<<24 | 0x100000
}

// pos is one position: its place, its length (4 for a quarter), its flags,
// and its notes as string (counted from 0, the top) and fret with flags.
type ptNote struct{ str, fret, flags int }

func (w *ptw) position(at, dur int, flags uint32, notes ...ptNote) {
	w.u8(at)
	w.u16(0)
	w.u32(uint32(dur)<<24 | flags)
	w.u8(0)
	var items []func()
	for _, n := range notes {
		n := n
		items = append(items, func() {
			w.u8(n.str<<5 | n.fret)
			w.u16(n.flags)
			w.u8(0)
		})
	}
	w.list("CNote", items...)
}

func (w *ptw) font() {
	w.str("Arial")
	w.u32(0)
	w.u32(0)
	w.u8(0)
	w.u8(0)
	w.u8(0)
	w.u32(0)
}

func (w *ptw) emptyScore() {
	for i := 0; i < 8; i++ {
		w.u16(0)
	}
}

// song is a file of two bars on one guitar, with a little of everything:
// a key and a meter, a rehearsal mark, a tempo, a chord name, a dynamic, a
// hammer-on, a tie, a rest, a chord, a closing repeat and a D.C. al Fine.
func song() []byte {
	w := &ptw{}
	w.WriteString("ptab")
	w.u16(4)
	w.u8(0) // a song
	w.u8(0)
	w.str("Test Song")
	w.str("The Band")
	w.u8(3) // not released
	w.u8(0) // the author is known
	w.str("A Composer")
	w.str("A Lyricist")
	w.str("")              // arranger
	w.str("A Transcriber") // guitar
	w.str("")              // bass
	w.str("(c) Nobody")
	w.str("")
	w.str("")
	w.str("")

	// The guitar score.
	w.list("CGuitar", func() {
		w.u8(0)
		w.str("Untitled")
		w.u8(29)
		w.u8(104)
		w.u8(64)
		w.u32(0)
		w.u8(0) // no capo
		w.str("Standard")
		w.u8(0)
		w.u8(6)
		for _, n := range []int{64, 59, 55, 50, 45, 40} {
			w.u8(n)
		}
	})
	w.u16(0) // chord diagrams
	w.u16(0) // floating text
	w.list("CGuitarIn", func() {
		w.u16(0)
		w.u8(0)
		w.u8(0)
		w.u8(0)
		w.u8(1) // guitar 0
	})
	w.list("CTempoMarker", func() {
		w.u16(0)
		w.u8(0)
		w.u32(100 | 2<<23 | 1<<27) // 100 to the quarter, shown
		w.str("Moderate Rock")
	})
	w.list("CDynamic", func() {
		w.u16(0)
		w.u8(0)
		w.u8(2)
		w.u16(78 << 8) // f on the staff
	})
	w.u16(0) // endings
	w.list("CSystem", func() {
		w.Write(make([]byte, 16))
		w.u8(barRepeatEnd<<5 | 2)
		w.u32(0)
		w.barline(0, barRepeatStart, 0, 0x11, meter(4, 4), 'A', "Intro")
		w.list("CDirection", func() {
			w.u8(9)
			w.u8(1)
			w.u16(16 << 8) // D.C. al Fine
		})
		w.list("CChordText", func() {
			w.u8(1)
			w.u16(1<<12 | 9<<8 | 1<<4 | 9) // A, over A
			w.u8(1)                        // minor
			w.u16(0)
			w.u8(0)
		})
		w.u16(0) // rhythm slashes
		w.list("CStaff", func() {
			w.u8(0x06)
			w.u32(0)
			w.list("CPosition",
				func() { w.position(1, 4, 0, ptNote{0, 3, 0}) },
				func() { w.position(2, 4, 0, ptNote{1, 1, 0}) },
				func() { w.position(3, 4, 0, ptNote{2, 0, 0}) },
				func() { w.position(4, 4, 0, ptNote{3, 2, 0}) },
				func() { w.position(6, 4, 0, ptNote{4, 2, noteHammerOn}) },
				func() { w.position(7, 4, 0, ptNote{4, 0, noteTied}) },
				func() { w.position(8, 4, posRest) },
				func() { w.position(9, 4, 0, ptNote{5, 3, 0}, ptNote{0, 3, 0}) },
			)
			w.u16(0) // the second voice
		})
		w.list("CMusicBar", func() { w.barline(5, barSingle, 0, 0x11, meter(4, 4), 0x7f, "") })
	})

	w.emptyScore() // the bass score
	for i := 0; i < 3; i++ {
		w.font()
	}
	w.Write(make([]byte, 12))
	return w.Bytes()
}

func TestTheFileIsReadToItsLastByte(t *testing.T) {
	d, err := parse(song())
	if err != nil {
		t.Fatal(err)
	}
	if d.trailing != 12 {
		t.Errorf("%d bytes left after the scores, want the twelve of the trailer", d.trailing)
	}
	if d.header.title != "Test Song" || d.header.composer != "A Composer" {
		t.Errorf("the header is %+v", d.header)
	}
}

func noteAt(t *testing.T, m *model.Measure, i int) *model.Note {
	t.Helper()
	n, ok := m.Voices[0].Elements[i].(*model.Note)
	if !ok {
		t.Fatalf("element %d is %T, want a note", i, m.Voices[0].Elements[i])
	}
	return n
}

func TestASongIsReadIntoAScore(t *testing.T) {
	s, err := Import(bytes.NewReader(song()))
	if err != nil {
		t.Fatal(err)
	}
	if s.Identity.Title != "Test Song" || s.Identity.Subtitle != "The Band" ||
		s.Identity.Composer != "A Composer" || s.Identity.Lyricist != "A Lyricist" {
		t.Errorf("the identity is %+v", s.Identity)
	}
	if s.Tempo.BPM != 100 || s.Tempo.Text != "Moderate Rock" {
		t.Errorf("the tempo is %+v", s.Tempo)
	}
	if len(s.Parts) != 1 {
		t.Fatalf("%d parts, want the one guitar: the bass score is empty", len(s.Parts))
	}
	p := s.Parts[0]
	if p.Name != "Guitar 1" {
		t.Errorf("the guitar nobody named is called %q", p.Name)
	}
	if p.Tab == nil || len(p.Tab.Strings) != 6 || p.Tab.Strings[0].MIDI() != 64 {
		t.Errorf("the tab is %+v", p.Tab)
	}
	if p.Key.Fifths != 1 || p.Time.Beats != 4 || p.Time.BeatValue != 4 {
		t.Errorf("key %+v, time %+v", p.Key, p.Time)
	}
	if len(p.Measures) != 2 {
		t.Fatalf("%d bars, want 2", len(p.Measures))
	}
	one, two := p.Measures[0], p.Measures[1]
	if one.Marker != "Intro" {
		t.Errorf("the rehearsal mark is %q", one.Marker)
	}

	// The first bar: G on the top string, then down the strings.
	if n := noteAt(t, one, 0); n.Pitch.MIDI() != 67 || n.String != 1 || n.Fret != 3 {
		t.Errorf("the first note is %v on string %d fret %d", n.Pitch, n.String, n.Fret)
	}
	if c := noteAt(t, one, 0).Chord; c == nil || c.Root != "A" || c.Quality != "m" || c.Bass != "" {
		t.Errorf("the chord name is %+v", c)
	}
	if d := noteAt(t, one, 1).Dynamic; d != model.Forte {
		t.Errorf("the dynamic is %v, want f on the second note", d)
	}

	// The second bar: a hammer-on, a note tied to it, a rest and a chord.
	ham := noteAt(t, two, 0)
	if len(ham.Techniques) != 1 || ham.Techniques[0] != model.HammerOn || !ham.TieStart {
		t.Errorf("the hammer-on is %+v", ham)
	}
	if tied := noteAt(t, two, 1); !tied.TieStop || tied.Fret != 2 {
		t.Errorf("the tied note is %+v", tied)
	}
	if _, ok := two.Voices[0].Elements[2].(*model.Rest); !ok {
		t.Errorf("the third is %T, want a rest", two.Voices[0].Elements[2])
	}
	if c, ok := two.Voices[0].Elements[3].(*model.Chord); !ok || len(c.Notes) != 2 {
		t.Errorf("the fourth is %+v, want a chord of two", two.Voices[0].Elements[3])
	}
	if two.RightBarline != model.BarRepeatEnd {
		t.Errorf("the last bar ends with %v, want the closing repeat", two.RightBarline)
	}
	if j := two.Jump; j == nil || j.From != model.FromStart || j.Until != model.UntilFine {
		t.Errorf("the direction is %+v, want D.C. al Fine", j)
	}
}

func TestADamagedFileIsReadAsFarAsItGoes(t *testing.T) {
	b := song()
	s, err := Import(bytes.NewReader(b[:len(b)-200]))
	var p *Partial
	if s == nil || !errors.As(err, &p) {
		t.Fatalf("got %v, %v", s, err)
	}
	if !strings.Contains(p.Notes[0], "ends early") {
		t.Errorf("it says %q", p.Notes[0])
	}
	if s.Identity.Title != "Test Song" {
		t.Errorf("what was read before the damage was lost")
	}
}

func TestAFileOfZerosSaysSo(t *testing.T) {
	_, err := Import(bytes.NewReader(make([]byte, 4000)))
	if err == nil || !strings.Contains(err.Error(), "zero") {
		t.Errorf("got %v", err)
	}
	_, err = Import(bytes.NewReader([]byte("ptab\x02\x00rest")))
	if err == nil || !strings.Contains(err.Error(), "older version") {
		t.Errorf("an old version: %v", err)
	}
}

func TestChordNames(t *testing.T) {
	for _, c := range []struct {
		name chordName
		want string
	}{
		{chordName{key: 1<<12 | 0<<8 | 1<<4 | 0}, "C"},
		{chordName{key: 1<<12 | 9<<8 | 1<<4 | 9, formula: 9}, "Am7"},
		{chordName{key: 1<<12 | 7<<8 | 1<<4 | 2, formula: 0}, "G/D"},
		{chordName{key: 1<<12 | 2<<8 | 1<<4 | 2, formula: 7, mods: 0x01}, "D9"},
		{chordName{key: 1<<12 | 4<<8 | 1<<4 | 4, formula: 4}, "E5"},
		{chordName{key: 1<<12 | 0<<8 | 1<<4 | 0, mods: 0x40}, "Cadd9"},
		{chordName{key: 1<<12 | 9<<8 | 1<<4 | 9, formula: 0, mods: 0x8000}, "Asus4"},
		{chordName{key: 2<<12 | 6<<8 | 2<<4 | 6}, "Gb"},
		{chordName{formula: 0x10}, "N.C."},
	} {
		if got := chordSymbol(c.name).String(); got != c.want {
			t.Errorf("%+v is %q, want %q", c.name, got, c.want)
		}
	}
}

func TestKeysAndMeters(t *testing.T) {
	if k := keyOf(0x10 | 3); k.Fifths != 3 || k.Mode != model.Major {
		t.Errorf("three sharps: %+v", k)
	}
	if k := keyOf(0x10 | 0x40 | 9); k.Fifths != -2 || k.Mode != model.Minor {
		t.Errorf("two flats, minor: %+v", k)
	}
	if m := timeOf(meter(6, 8)); m.Beats != 6 || m.BeatValue != 8 {
		t.Errorf("6/8: %+v", m)
	}
	if m := timeOf(meter(4, 4) | 0x400000); m.Symbol != model.TimeCommon {
		t.Errorf("common time: %+v", m)
	}
}

func TestATupletIsRead(t *testing.T) {
	p := position{data: 8 << 24, beaming: (3-1)<<3 | (2 - 1)}
	d, actual, normal := written(p)
	if d.Cmp(model.Duration{Num: 1, Den: 8}) != 0 || actual != 3 || normal != 2 {
		t.Errorf("a triplet eighth is %v %d:%d", d, actual, normal)
	}
}

// A slowing down is words over the staff, not a tempo with no speed.
func TestRitardandoIsWords(t *testing.T) {
	if got := paceOf(tempoMarker{data: 3<<27 | 1<<23}); got != "rit." {
		t.Errorf("got %q", got)
	}
	if got := paceOf(tempoMarker{data: 3 << 27}); got != "accel." {
		t.Errorf("got %q", got)
	}
	if got := paceOf(tempoMarker{data: 120 | 1<<27}); got != "" {
		t.Errorf("a plain tempo said %q", got)
	}
}
