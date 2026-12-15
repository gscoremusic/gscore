/*
 * chordstaff_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The chords written once, on a chord staff, and printed in every part.
 */

package engrave

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// chordStaffScore is a horn holding a whole note over a chord staff of four
// quarters with C on the first beat and F on the third.
func chordStaffScore() *model.Score {
	q := model.Duration{Num: 1, Den: 4}
	quarter := func() *model.Note {
		return &model.Note{Pitch: model.Pitch{Step: model.StepB, Octave: 4}, Dur: q}
	}
	chords := []model.Element{
		chordAt(quarter(), "C", ""), quarter(), chordAt(quarter(), "F", ""), quarter(),
	}
	horn := []model.Element{&model.Note{
		Pitch: model.Pitch{Step: model.StepG, Octave: 4}, Dur: model.Duration{Num: 1, Den: 1},
	}}
	staff := func(els []model.Element) *model.Part {
		return &model.Part{
			Clef: model.Treble,
			Time: model.TimeSignature{Beats: 4, BeatValue: 4},
			Measures: []*model.Measure{{
				Voices:       []*model.Voice{{Elements: els}},
				RightBarline: model.BarSingle,
			}},
		}
	}
	s := &model.Score{
		Tempo: model.Tempo{BPM: 120, Unit: q},
		Parts: []*model.Part{staff(horn), staff(chords)},
	}
	s.Parts[1].ChordStaff = true
	return s
}

func engraveIt(s *model.Score) *Layout {
	o := DefaultOptions()
	o.Mode = Paginated
	o.LineWidth = 60
	return Engrave(s, o)
}

// In the score the chords are over the chord staff, and only there.
func TestAChordStaffKeepsItsChordsInTheScore(t *testing.T) {
	lay := engraveIt(chordStaffScore())
	if len(lay.Chords) != 2 {
		t.Fatalf("%d chord symbols in the score, want the two written", len(lay.Chords))
	}
	for _, c := range lay.Chords {
		if c.Lent {
			t.Errorf("%s is lent in the score, where its staff is drawn", c.Name)
		}
		if c.Part != 1 {
			t.Errorf("%s is over staff %d, want the chord staff", c.Name, c.Part)
		}
	}
}

// In the horn's part — the chord staff put away — the horn's staff prints
// them, each at its own beat over the held note: F halfway along.
func TestAPartPrintsTheChordStaffsChords(t *testing.T) {
	s := chordStaffScore()
	s.Parts[1].Hidden = true
	lay := engraveIt(s)
	if len(lay.Chords) != 2 {
		t.Fatalf("%d chord symbols in the part, want the chord staff's two", len(lay.Chords))
	}
	var c, f ChordPos
	for _, ch := range lay.Chords {
		if !ch.Lent || ch.Part != 0 {
			t.Errorf("%s: lent %v over staff %d, want lent over the horn", ch.Name, ch.Lent, ch.Part)
		}
		switch ch.Name {
		case "C":
			c = ch
		case "F":
			f = ch
		}
	}
	if f.X <= c.X+c.Width {
		t.Errorf("F stands at %.2f, not after C at %.2f", f.X, c.X)
	}

	// And a staff that is not a chord staff lends nothing.
	s.Parts[1].ChordStaff = false
	if n := len(engraveIt(s).Chords); n != 0 {
		t.Errorf("a hidden ordinary staff printed %d chords over the horn", n)
	}
}

// Where the part has its own symbol at that moment, its own is printed and
// the lent one is not printed over it.
func TestAPartsOwnChordWins(t *testing.T) {
	s := chordStaffScore()
	s.Parts[1].Hidden = true
	chordAt(s.Parts[0].Measures[0].Voices[0].Elements[0], "C", "7")
	lay := engraveIt(s)
	if len(lay.Chords) != 2 {
		t.Fatalf("%d chord symbols, want the horn's C7 and the lent F", len(lay.Chords))
	}
	for _, ch := range lay.Chords {
		if ch.Name == "C" {
			t.Errorf("the lent C is printed over the horn's own C7")
		}
	}
}
