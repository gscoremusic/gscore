/*
 * clef_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package model

import "testing"

// The first seven clefs keep their numbers, which a copy on the clipboard
// names them by; every clef is one value however it is made; and its word
// reads back as itself.
func TestAClefIsItsSignLineAndOctave(t *testing.T) {
	for want, c := range map[Clef]Clef{
		0: Treble, 1: Bass, 2: Alto, 3: Tenor, 4: Percussion, 5: Treble8vb, 6: Bass8vb,
	} {
		if c != want {
			t.Errorf("%s is %d, was %d", c, int(c), int(want))
		}
	}
	if NewClef(SignG, 2, 0) != Treble || NewClef(SignF, 4, -1) != Bass8vb ||
		NewClef(SignC, 4, 0) != Tenor {
		t.Error("a clef made from its parts is not the clef of that name")
	}
	all := append(Clefs(), NewClef(SignC, 3, -1), NewClef(SignG, 3, 2), NewClef(SignF, 1, 0))
	for _, c := range all {
		back, ok := ClefNamed(c.String())
		if !ok || back != c {
			t.Errorf("%q reads back as %v (%v)", c.String(), back, ok)
		}
		if n := NewClef(c.Sign(), c.Line(), c.Octave()); n != c {
			t.Errorf("%s made again from its parts is %s", c, n)
		}
	}
	if !PercussionBox.IsPercussion() || !Percussion.IsPercussion() || Treble.IsPercussion() {
		t.Error("the two percussion clefs are not both percussion")
	}
	if Bass15ma.Classic() != Bass || Mezzo.Classic() != Alto || BaritoneC.Classic() != Tenor {
		t.Error("the nearest of the five is wrong")
	}
}

// A staff that arrived at sounding pitch under a clef with a 15 over it is
// written two octaves down, and still sounds where it did.
func TestAStaffIsWrittenWhereItsClefReadsIt(t *testing.T) {
	n := &Note{Pitch: Pitch{Step: StepC, Octave: 6}}
	p := &Part{Clef: Treble15ma, Measures: []*Measure{{Voices: []*Voice{{Elements: []Element{n}}}}}}
	p.WriteForClef()
	if n.Pitch.Octave != 4 || p.Transpose.OctaveChange != 2 {
		t.Errorf("written in octave %d, sounding %d octaves away", n.Pitch.Octave, p.Transpose.OctaveChange)
	}
	if got := p.Transpose.Apply(n.Pitch); got.Octave != 6 {
		t.Errorf("sounds in octave %d, want 6", got.Octave)
	}
}
