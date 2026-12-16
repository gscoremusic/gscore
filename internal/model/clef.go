/*
 * clef.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package model

import (
	"fmt"
	"strconv"
	"strings"
)

// Clef fixes which pitch each staff line carries.
//
// A clef is three things: a sign — G, F or C — the line it is drawn on,
// and the octave written over or under it. The treble clef is the G on the
// second line, the baritone the F on the third, the tenor the C on the
// fourth; a guitar's is the treble with an 8 under it.
//
// The octave is printed and not heard. The notes on the page are where the
// clef without its number would put them — that is the whole purpose of
// the sign — and the octave they sound in is the staff's, which is where
// Transpose keeps it. See Part.WriteForClef.
//
// The seven clefs gscore had first keep the numbers they always had, since
// a copy on the clipboard names its clefs by number; every other clef is a
// number of its own made from its sign, line and octave.
type Clef int

const (
	Treble Clef = iota
	Bass
	Alto
	Tenor
	Percussion
	// Treble8vb is the treble clef with an 8 under it: what tenors read in
	// every choral score there is, and what a guitar is written in.
	Treble8vb
	// Bass8vb is the bass clef with an 8 under it, a bass guitar's.
	Bass8vb
)

// ClefSign is the sign a clef is drawn with.
type ClefSign int

const (
	SignG ClefSign = iota
	SignF
	SignC
	SignPercussion
	// SignPercussionBox is the other drummer's clef: an open rectangle
	// rather than two thick strokes. The same staff in every other way.
	SignPercussionBox
	// SignNone is a staff with no clef drawn at all. Its notes are read
	// where the treble clef puts them, which is where a staff with no
	// clef is taken to be.
	SignNone
)

// The clefs past the first seven, which do not need a name of their own in
// Go but do on the page.
var (
	Treble8va  = NewClef(SignG, 2, 1)
	Treble15mb = NewClef(SignG, 2, -2)
	Treble15ma = NewClef(SignG, 2, 2)
	French     = NewClef(SignG, 1, 0)
	Soprano    = NewClef(SignC, 1, 0)
	Mezzo      = NewClef(SignC, 2, 0)
	BaritoneC  = NewClef(SignC, 5, 0)
	Bass8va    = NewClef(SignF, 4, 1)
	Bass15mb   = NewClef(SignF, 4, -2)
	Bass15ma   = NewClef(SignF, 4, 2)
	Baritone   = NewClef(SignF, 3, 0)
	SubBass    = NewClef(SignF, 5, 0)
	// PercussionBox is the percussion clef drawn as a rectangle.
	PercussionBox = NewClef(SignPercussionBox, 3, 0)
	// NoClef is a staff with no clef drawn.
	NoClef = NewClef(SignNone, 2, 0)
)

type clefParts struct {
	sign         ClefSign
	line, octave int
}

var firstClefs = [...]clefParts{
	Treble:     {SignG, 2, 0},
	Bass:       {SignF, 4, 0},
	Alto:       {SignC, 3, 0},
	Tenor:      {SignC, 4, 0},
	Percussion: {SignPercussion, 3, 0},
	Treble8vb:  {SignG, 2, -1},
	Bass8vb:    {SignF, 4, -1},
}

// A clef past the first seven: this bit, then the sign, the line and the
// octave, offset so that none of them is negative.
const clefMade = 1 << 12

// NewClef is the clef drawn with sign on line, counted from the bottom
// line as one, with octave written over it (above zero) or under it.
//
// The line is kept between one and five and the octave between two down
// and two up, which is as far as any clef goes: a 15 is the most there is.
// A percussion clef has neither.
func NewClef(sign ClefSign, line, octave int) Clef {
	if sign < SignG || sign > SignNone {
		sign = SignG
	}
	line = min(max(line, 1), 5)
	octave = min(max(octave, -2), 2)
	switch sign {
	case SignPercussion, SignPercussionBox:
		line, octave = 3, 0
	case SignNone:
		line, octave = 2, 0
	}
	want := clefParts{sign, line, octave}
	for c, p := range firstClefs {
		if p == want {
			return Clef(c)
		}
	}
	return Clef(clefMade | int(sign) | line<<4 | (octave+8)<<8)
}

func (c Clef) parts() clefParts {
	if c >= 0 && int(c) < len(firstClefs) {
		return firstClefs[c]
	}
	if c&clefMade != 0 {
		return clefParts{ClefSign(c & 0xf), int(c>>4) & 0xf, int(c>>8)&0xf - 8}
	}
	return firstClefs[Treble]
}

// Sign is what the clef is drawn with.
func (c Clef) Sign() ClefSign { return c.parts().sign }

// Line is the staff line the clef stands on, from one at the bottom: the
// line its G, F or middle C is.
func (c Clef) Line() int { return c.parts().line }

// Octave is the number written with the clef, in octaves: -1 for an 8
// under it, 2 for a 15 over it.
func (c Clef) Octave() int { return c.parts().octave }

// IsPercussion says the staff is a drummer's, whichever of the two signs
// it is drawn with: its lines stand for instruments and not for pitches.
func (c Clef) IsPercussion() bool {
	s := c.Sign()
	return s == SignPercussion || s == SignPercussionBox
}

// Plain is the clef without its number, which reads the same: where a note
// sits on the staff.
func (c Clef) Plain() Clef {
	p := c.parts()
	return NewClef(p.sign, p.line, 0)
}

// Classic is the nearest of the five clefs every format can write — treble,
// bass, alto, tenor, percussion — for a format that has no other.
func (c Clef) Classic() Clef {
	p := c.parts()
	switch {
	case p.sign == SignF:
		return Bass
	case p.sign == SignC && p.line >= 4:
		return Tenor
	case p.sign == SignC:
		return Alto
	case c.IsPercussion():
		return Percussion
	}
	return Treble
}

// Offset turns a pitch's diatonic index into a staff step, where step 0 is
// the bottom line and each step is half a staff space: a pitch is written
// at its DiatonicIndex plus this.
//
// From where the clef's own note falls. The G clef's line is G4, the F
// clef's F3 and the C clef's middle C; the line is step 2(line-1). A
// percussion staff reads as an alto, with the middle line its C.
func (c Clef) Offset() int {
	p := c.parts()
	switch {
	case c.IsPercussion():
		return 4
	case p.sign == SignNone:
		return Treble.Offset()
	}
	return c.Step() - clefNote[p.sign]
}

// Step is the staff step the clef's own line is: 0 the bottom line, 8 the
// top. The sign is drawn there.
func (c Clef) Step() int {
	p := c.parts()
	if c.IsPercussion() {
		return 4
	}
	return 2 * (p.line - 1)
}

// clefNote is the diatonic index of the note each sign names.
var clefNote = map[ClefSign]int{
	SignG: Pitch{Step: StepG, Octave: 4}.DiatonicIndex(),
	SignF: Pitch{Step: StepF, Octave: 3}.DiatonicIndex(),
	SignC: Pitch{Step: StepC, Octave: 4}.DiatonicIndex(),
}

// clefNamed are the clefs by name: a word, and what it is called on the
// page. The word is what a .gscore file and the editor's requests say.
var clefNamed = []struct {
	clef       Clef
	word, name string
}{
	{Treble, "treble", "Treble clef"},
	{Treble8vb, "treble8vb", "Treble clef 8 below"},
	{Treble8va, "treble8va", "Treble clef 8 above"},
	{Treble15mb, "treble15mb", "Treble clef 15 below"},
	{Treble15ma, "treble15ma", "Treble clef 15 above"},
	{French, "french", "French violin clef"},
	{Soprano, "soprano", "Soprano clef"},
	{Mezzo, "mezzo", "Mezzo-soprano clef"},
	{Alto, "alto", "Alto clef"},
	{Tenor, "tenor", "Tenor clef"},
	{BaritoneC, "baritonec", "Baritone C clef"},
	{Bass, "bass", "Bass clef"},
	{Bass8vb, "bass8vb", "Bass clef 8 below"},
	{Bass8va, "bass8va", "Bass clef 8 above"},
	{Bass15mb, "bass15mb", "Bass clef 15 below"},
	{Bass15ma, "bass15ma", "Bass clef 15 above"},
	{Baritone, "baritone", "Baritone clef"},
	{SubBass, "subbass", "Sub-bass clef"},
	{Percussion, "percussion", "Percussion clef"},
	{PercussionBox, "percussionbox", "Percussion clef (rectangle)"},
	// Not "none", which is what the editor says to take a change of clef
	// away.
	{NoClef, "noclef", "No clef"},
}

// Clefs are the clefs that have names, in the order they are offered:
// the G clefs, the C clefs, the F clefs, the two percussion clefs, and no
// clef at all.
func Clefs() []Clef {
	out := make([]Clef, len(clefNamed))
	for i, n := range clefNamed {
		out[i] = n.clef
	}
	return out
}

// Name is what the clef is called on the page: "Treble clef 8 below".
func (c Clef) Name() string {
	for _, n := range clefNamed {
		if n.clef == c {
			return n.name
		}
	}
	p := c.parts()
	name := strings.ToUpper(c.String()[:1]) + " clef on line " + strconv.Itoa(p.line)
	switch p.octave {
	case -2:
		name += ", 15 below"
	case -1:
		name += ", 8 below"
	case 1:
		name += ", 8 above"
	case 2:
		name += ", 15 above"
	}
	return name
}

// String is the clef's word: "treble", "bass8vb", "baritone". One with no
// word is its sign and line, and its octave the way LilyPond writes one —
// "c3_8" is the alto clef with an 8 under it.
func (c Clef) String() string {
	for _, n := range clefNamed {
		if n.clef == c {
			return n.word
		}
	}
	p := c.parts()
	if c.IsPercussion() {
		return "percussion"
	}
	if p.sign == SignNone {
		return "noclef"
	}
	s := fmt.Sprintf("%c%d", "gfc"[p.sign], p.line)
	switch p.octave {
	case -2:
		s += "_15"
	case -1:
		s += "_8"
	case 1:
		s += "^8"
	case 2:
		s += "^15"
	}
	return s
}

// ClefNamed reads a clef's word, as String writes it.
func ClefNamed(word string) (Clef, bool) {
	word = strings.ToLower(strings.TrimSpace(word))
	for _, n := range clefNamed {
		if n.word == word {
			return n.clef, true
		}
	}
	if len(word) < 2 {
		return Treble, false
	}
	sign := strings.IndexByte("gfc", word[0])
	line := int(word[1] - '0')
	if sign < 0 || line < 1 || line > 5 {
		return Treble, false
	}
	octave := 0
	switch word[2:] {
	case "":
	case "_8":
		octave = -1
	case "^8":
		octave = 1
	case "_15":
		octave = -2
	case "^15":
		octave = 2
	default:
		return Treble, false
	}
	return NewClef(ClefSign(sign), line, octave), true
}

// ClefsOfNotes is the clef every written pitch on the staff is read in:
// the notes', the chords', and the grace notes'.
//
// By time, as the engraver reads them. A change written on a note in one
// line of music holds from that moment for every line on the staff, since
// it is the staff that changes clef and not the line.
func (p *Part) ClefsOfNotes() map[*Pitch]Clef {
	out := map[*Pitch]Clef{}
	c := p.Clef
	type change struct {
		at   Duration
		clef Clef
	}
	for _, m := range p.Measures {
		if m == nil {
			continue
		}
		if m.Clef != nil {
			c = *m.Clef
		}
		var changes []change
		for _, v := range m.Voices {
			now := Duration{0, 1}
			for _, e := range v.Elements {
				if mk := marksOf(e); mk != nil && mk.Clef != nil {
					changes = append(changes, change{now, *mk.Clef})
				}
				now = now.Add(e.Duration())
			}
		}
		at := func(now Duration) Clef {
			in, when := c, Duration{-1, 1}
			for _, ch := range changes {
				if ch.at.Cmp(now) <= 0 && ch.at.Cmp(when) >= 0 {
					in, when = ch.clef, ch.at
				}
			}
			return in
		}
		for _, v := range m.Voices {
			now := Duration{0, 1}
			for _, e := range v.Elements {
				in := at(now)
				for _, pt := range PitchesOf(e) {
					out[pt] = in
				}
				now = now.Add(e.Duration())
			}
		}
		if last, ok := lastClefIn(m); ok {
			c = last
		}
	}
	return out
}

// PitchesOf are the written pitches an element carries, grace notes
// included, to be moved where they are.
func PitchesOf(e Element) []*Pitch {
	var out []*Pitch
	switch x := e.(type) {
	case *Note:
		out = append(out, &x.Pitch)
	case *Chord:
		for _, n := range x.Notes {
			out = append(out, &n.Pitch)
		}
	}
	if mk := marksOf(e); mk != nil && mk.Grace != nil {
		for _, n := range mk.Grace.Notes {
			out = append(out, &n.Pitch)
		}
	}
	return out
}

// OctavesHeard is how many octaves a note sounds from where its staff's
// transposition puts it, for being read in clef: none under the staff's
// own clef, whose octave is in Transpose already, and the difference under
// a change to a clef with another number on it — a passage marked with the
// treble clef and an 8 on a staff that is otherwise plain treble.
func (p *Part) OctavesHeard(clef Clef) int { return clef.Octave() - p.Clef.Octave() }

// Reclef moves the written pitches of the staff for a change of its clefs,
// given the clef every pitch was read in before it (from ClefsOfNotes).
//
// Keeping the pitches, a note sounds as it did and moves on the staff where
// the octave on the clef changed. Keeping the lines, every note stays on
// the line or space it was on and is read anew under the clef it is now
// in — which is how a part written in the wrong clef is put right.
//
// Either way the staff's transposition follows its own clef's octave, so
// that what a clef's number says about the sound stays true.
func (p *Part) Reclef(before map[*Pitch]Clef, wasStaff Clef, keepLines bool) {
	p.Transpose.OctaveChange += p.Clef.Octave() - wasStaff.Octave()
	for pt, now := range p.ClefsOfNotes() {
		was, ok := before[pt]
		if !ok || was == now {
			continue
		}
		if keepLines {
			i := pt.DiatonicIndex() + was.Offset() - now.Offset()
			moved := PitchFromDiatonicIndex(i)
			pt.Step, pt.Octave = moved.Step, moved.Octave
			continue
		}
		pt.Octave -= now.Octave() - was.Octave()
	}
}
