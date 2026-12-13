/*
 * musicfont_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A score drawn in Petaluma is measured in Petaluma.
 */

package engrave

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

func sharpBeforeNote() *model.Score {
	q := model.Duration{Num: 1, Den: 4}
	notes := []model.Element{
		&model.Note{Pitch: model.Pitch{Step: model.StepF, Octave: 4, Alter: 1}, Dur: q, Accidental: model.Sharp},
		&model.Note{Pitch: model.Pitch{Step: model.StepG, Octave: 4}, Dur: q},
		&model.Note{Pitch: model.Pitch{Step: model.StepA, Octave: 4}, Dur: q},
		&model.Note{Pitch: model.Pitch{Step: model.StepB, Octave: 4}, Dur: q},
	}
	s := model.NewScore()
	s.Parts[0].Measures[0].Voices[0].Elements = notes
	return s
}

func firstGlyph(lay *Layout, name string) (Glyph, bool) {
	for _, g := range lay.Glyphs {
		if g.Name == name {
			return g, true
		}
	}
	return Glyph{}, false
}

// Petaluma's sharp is two thirds wider than Bravura's: spaced by Bravura's
// numbers it ran into its note.
func TestASharpInPetalumaClearsItsNote(t *testing.T) {
	s := sharpBeforeNote()
	s.MusicFont = "Petaluma"
	lay := Engrave(s, DefaultOptions())
	if lay.Font == nil || lay.Font.Name != "Petaluma" {
		t.Fatalf("the layout is in %v", lay.Font)
	}
	sharp, ok1 := firstGlyph(lay, "accidentalSharp")
	head, ok2 := firstGlyph(lay, "noteheadBlack")
	if !ok1 || !ok2 {
		t.Fatal("no sharp or no notehead")
	}
	if right := sharp.X + lay.Font.Advance("accidentalSharp"); right > head.X+1e-9 {
		t.Errorf("the sharp reaches %.3f, past the notehead at %.3f", right, head.X)
	}
	// And the same score in Bravura is laid out as it always was.
	plain := Engrave(sharpBeforeNote(), DefaultOptions())
	if !plain.Font.IsDefault() {
		t.Errorf("a score naming no font is in %s", plain.Font.Name)
	}
}

func TestChordSymbolsAreSetInTheirFace(t *testing.T) {
	s := sharpBeforeNote()
	s.ChordFont = "Petaluma Script"
	n := s.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Note)
	n.Chord = &model.ChordSymbol{Root: "F#", Quality: "m7"}
	lay := Engrave(s, DefaultOptions())
	found := false
	for _, tx := range lay.Texts {
		if tx.S == "F" || tx.S == "m7" {
			found = true
			if tx.Face != "Petaluma Script" {
				t.Errorf("%q is set in %q", tx.S, tx.Face)
			}
		}
	}
	if !found {
		t.Fatalf("the chord symbol was not drawn: %+v", lay.Texts)
	}
}
