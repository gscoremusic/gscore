/*
 * octaveclef_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The treble clef with an 8 under it.
 *
 * Every tenor line in every choral score is written in it, and so is every
 * guitar part. The notes on the page are a treble staff's notes — that is
 * the whole purpose of the sign — and the octave is in the sound, which is
 * where Transpose keeps it.
 *
 * Read as a plain treble clef the music is still drawn in the right places
 * and sung an octave too high; written at sounding pitch under the right
 * sign it is drawn an octave low, hanging off the bottom of the staff. Both
 * were wrong in different directions, which is why the positions and the
 * sign are tested together.
 */

package engrave

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/smufl"
)

func tenorLine(clef model.Clef) *model.Score {
	v := &model.Voice{Elements: []model.Element{
		&model.Note{
			Pitch: model.Pitch{Step: model.StepA, Octave: 4},
			Dur:   model.Duration{Num: 1, Den: 4},
		},
	}}
	return &model.Score{
		Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}},
		Parts: []*model.Part{{
			Name: "Tenor", Clef: clef,
			Time:     model.TimeSignature{Beats: 4, BeatValue: 4},
			Measures: []*model.Measure{{Voices: []*model.Voice{v}}},
		}},
	}
}

func TestTheOctaveClefIsDrawnWithItsEight(t *testing.T) {
	name, _ := smufl.ClefGlyph(model.Treble8vb)
	if name != "gClef8vb" {
		t.Errorf("the clef is drawn as %q", name)
	}
	lay := Engrave(tenorLine(model.Treble8vb), DefaultOptions())
	found := false
	for _, g := range lay.Glyphs {
		if g.Name == "gClef8vb" {
			found = true
		}
		if g.Name == "gClef" {
			t.Error("a plain treble clef was drawn beside it")
		}
	}
	if !found {
		t.Error("the clef was not drawn")
	}
}

func TestTheOctaveClefWritesWhereATrebleClefWrites(t *testing.T) {
	// The same note on the same line. Anything else would be a different
	// staff, and the sign would be saying something about the writing that
	// it does not say.
	for _, p := range []model.Pitch{
		{Step: model.StepE, Octave: 4}, {Step: model.StepA, Octave: 4},
		{Step: model.StepF, Octave: 5},
	} {
		if got, want := StaffStep(model.Treble8vb, p),
			StaffStep(model.Treble, p); got != want {
			t.Errorf("%v%d sits at step %d under the octave clef and %d "+
				"under the treble", p.Step, p.Octave, got, want)
		}
	}
}

func TestTheNotesAreInTheSamePlaceAsATrebleStaff(t *testing.T) {
	heads := func(c model.Clef) []float64 {
		var out []float64
		for _, g := range Engrave(tenorLine(c), DefaultOptions()).Glyphs {
			if g.Name == "noteheadBlack" {
				out = append(out, g.Y)
			}
		}
		return out
	}
	plain, octave := heads(model.Treble), heads(model.Treble8vb)
	if len(plain) != 1 || len(octave) != 1 {
		t.Fatalf("%d noteheads and %d", len(plain), len(octave))
	}
	if plain[0] != octave[0] {
		t.Errorf("the note is at y=%.2f under the octave clef and y=%.2f "+
			"under the treble", octave[0], plain[0])
	}
}

// The bass clef with an 8 under it, a bass guitar's: the sign with its 8,
// and the notes where a bass staff puts them.
func TestTheBassOctaveClefIsABassStaffWithAnEight(t *testing.T) {
	if name, line := smufl.ClefGlyph(model.Bass8vb); name != "fClef8vb" || line != 6 {
		t.Errorf("the clef is drawn as %q on step %v", name, line)
	}
	found := false
	for _, g := range Engrave(tenorLine(model.Bass8vb), DefaultOptions()).Glyphs {
		switch g.Name {
		case "fClef8vb":
			found = true
		case "fClef", "gClef":
			t.Errorf("a %s was drawn beside it", g.Name)
		}
	}
	if !found {
		t.Error("the clef was not drawn")
	}
	for _, p := range []model.Pitch{
		{Step: model.StepG, Octave: 2}, {Step: model.StepD, Octave: 3},
		{Step: model.StepE, Octave: 1},
	} {
		if got, want := StaffStep(model.Bass8vb, p), StaffStep(model.Bass, p); got != want {
			t.Errorf("%v%d sits at step %d under the octave clef and %d "+
				"under the bass", p.Step, p.Octave, got, want)
		}
	}
}

// Middle C under every clef there is a name for, and the line each sign is
// drawn on: the clef's own note is on its line, and the number on a clef
// moves nothing.
func TestEveryClefPutsMiddleCWhereItBelongs(t *testing.T) {
	c4 := model.Pitch{Step: model.StepC, Octave: 4}
	for _, tc := range []struct {
		clef      model.Clef
		middleC   int
		signStep  float64
		glyphName string
	}{
		{model.Treble, -2, 2, "gClef"},
		{model.Treble8va, -2, 2, "gClef8va"},
		{model.Treble15mb, -2, 2, "gClef15mb"},
		{model.Treble15ma, -2, 2, "gClef15ma"},
		{model.French, -4, 0, "gClef"},
		{model.Soprano, 0, 0, "cClef"},
		{model.Mezzo, 2, 2, "cClef"},
		{model.Alto, 4, 4, "cClef"},
		{model.Tenor, 6, 6, "cClef"},
		{model.BaritoneC, 8, 8, "cClef"},
		{model.Baritone, 8, 4, "fClef"},
		{model.Bass, 10, 6, "fClef"},
		{model.Bass8va, 10, 6, "fClef8va"},
		{model.Bass15mb, 10, 6, "fClef15mb"},
		{model.Bass15ma, 10, 6, "fClef15ma"},
		{model.SubBass, 12, 8, "fClef"},
		{model.Percussion, 4, 4, "unpitchedPercussionClef1"},
		{model.PercussionBox, 4, 4, "unpitchedPercussionClef2"},
		{model.NoClef, -2, 2, ""},
	} {
		if got := StaffStep(tc.clef, c4); got != tc.middleC {
			t.Errorf("%s: middle C at step %d, want %d", tc.clef.Name(), got, tc.middleC)
		}
		if got := PitchForStep(tc.clef, tc.middleC); got != c4 {
			t.Errorf("%s: step %d reads as %v", tc.clef.Name(), tc.middleC, got)
		}
		name, step := smufl.ClefGlyph(tc.clef)
		if name != tc.glyphName || step != tc.signStep {
			t.Errorf("%s: drawn as %s on step %v, want %s on %v",
				tc.clef.Name(), name, step, tc.glyphName, tc.signStep)
		}
	}
}
