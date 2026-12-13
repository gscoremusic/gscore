/*
 * noteheadbrackets_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A notehead in brackets, and the rarer shapes a note can be drawn with.
 */

package engrave

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/smufl"
)

func TestABracketedNoteheadStandsBetweenItsBrackets(t *testing.T) {
	dotted := model.Duration{Num: 3, Den: 4}
	n := &model.Note{Pitch: model.Pitch{Step: model.StepG, Octave: 4}, Dur: dotted,
		Accidental: model.Sharp, Bracketed: true}
	plain := &model.Note{Pitch: model.Pitch{Step: model.StepG, Octave: 4}, Dur: model.Duration{Num: 1, Den: 4}}
	lay := Engrave(twoVoices([]model.Element{n, plain}, nil), DefaultOptions())

	left, right := glyphsNamed(lay, "noteheadParenthesisLeft"), glyphsNamed(lay, "noteheadParenthesisRight")
	if len(left) != 1 || len(right) != 1 {
		t.Fatalf("%d left and %d right brackets, want one of each", len(left), len(right))
	}
	head := glyphsNamed(lay, "noteheadHalf")
	if len(head) != 1 {
		t.Fatalf("%d half noteheads", len(head))
	}
	h := head[0]
	if left[0].X+smufl.Advance("noteheadParenthesisLeft") > h.X+1e-9 {
		t.Errorf("the left bracket at %.2f runs into the notehead at %.2f", left[0].X, h.X)
	}
	if right[0].X < h.X+smufl.Advance("noteheadHalf")-1e-9 {
		t.Errorf("the right bracket at %.2f runs into the notehead", right[0].X)
	}
	// The sharp goes outside the brackets, and the dot after them.
	for _, g := range lay.Glyphs {
		switch g.Name {
		case "accidentalSharp":
			if g.X+smufl.Advance(g.Name) > left[0].X+1e-9 {
				t.Errorf("the sharp at %.2f is inside the bracket at %.2f", g.X, left[0].X)
			}
		case "augmentationDot":
			if g.X < right[0].X+smufl.Advance("noteheadParenthesisRight")-1e-9 {
				t.Errorf("the dot at %.2f is inside the bracket at %.2f", g.X, right[0].X)
			}
		}
	}
}

func TestEveryShapeHasAGlyph(t *testing.T) {
	for _, k := range model.NoteheadKinds() {
		for _, v := range []model.NoteValue{model.Quarter, model.Half, model.Whole} {
			name := smufl.NoteheadGlyphOf(v, k)
			if smufl.Advance(name) <= 0 {
				t.Errorf("%v at %v is drawn with %q, which the font has no width for", k, v, name)
			}
		}
	}
}
