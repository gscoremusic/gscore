/*
 * beamdir_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// A beamed group points away from its note furthest from the middle line,
// and where the furthest above and below are as far out as each other, the
// way its stems are shorter. The Altès solo, bars 91 and 96: six triplet
// eighths beamed together, most of them low and one high, were turned up
// because more of them were under the middle line, and the beam went over
// the high one, far above the staff, on five stems stretched to reach it.
func TestABeamedGroupPointsAwayFromItsFurthestNote(t *testing.T) {
	type p = model.Pitch
	g5, e4, ds4, g4, fs4 := p{Step: model.StepG, Octave: 5}, p{Step: model.StepE, Octave: 4},
		p{Step: model.StepD, Octave: 4, Alter: 1}, p{Step: model.StepG, Octave: 4},
		p{Step: model.StepF, Octave: 4, Alter: 1}
	for _, c := range []struct {
		name    string
		pitches []model.Pitch
		up      bool
	}{
		// G5 and D sharp 4 are both five steps out; down is the way the
		// stems are shorter, with the beam by the five low notes.
		{"bar 96", []model.Pitch{g5, e4, ds4, e4, g4, fs4}, false},
		// A5 is six steps out and D4 five: A5 decides, and the stems go
		// down from it, though four of the six notes are under the B.
		{"bar 91", []model.Pitch{
			{Step: model.StepA, Octave: 5}, {Step: model.StepF, Octave: 5},
			{Step: model.StepD, Octave: 5}, {Step: model.StepA, Octave: 4},
			{Step: model.StepF, Octave: 4}, {Step: model.StepD, Octave: 4},
		}, false},
		// All of it low: up, as ever.
		{"low", []model.Pitch{e4, g4, fs4, e4, g4, fs4}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var els []model.Element
			for i, pi := range c.pitches {
				els = append(els, &model.Note{
					Pitch: pi, Dur: model.Duration{Num: 1, Den: 12},
					Marks: model.Marks{Tuplet: &model.Tuplet{
						Actual: 3, Normal: 2, Start: i%3 == 0, Stop: i%3 == 2}},
				})
			}
			// A half rest fills the bar: in cut time, as the score is there,
			// triplet eighths are beamed by the half note, six to a beam.
			els = append(els, &model.Rest{Dur: model.Duration{Num: 1, Den: 2}})
			s := &model.Score{
				Tempo: model.Tempo{BPM: 114, Unit: model.Duration{Num: 1, Den: 4}},
				Parts: []*model.Part{{
					Clef: model.Treble,
					Time: model.TimeSignature{Beats: 2, BeatValue: 2},
					Measures: []*model.Measure{{
						Voices:       []*model.Voice{{Elements: els}},
						RightBarline: model.BarFinal,
					}},
				}},
			}
			s.SpellAccidentals()
			lay := Engrave(s, DefaultOptions())
			heads := 0
			for _, g := range lay.Glyphs {
				if g.Name != "noteheadBlack" {
					continue
				}
				heads++
				st, ok := stemOf(lay, g)
				if !ok {
					t.Fatalf("the head at %.2f has no stem", g.X)
				}
				if up := st.Y1+st.Y2 < 2*g.Y; up != c.up {
					t.Errorf("the head at %.2f, %.2f has its stem up %v, want %v",
						g.X, g.Y, up, c.up)
				}
			}
			if heads != len(c.pitches) {
				t.Fatalf("%d heads were drawn, want %d", heads, len(c.pitches))
			}
		})
	}
}
