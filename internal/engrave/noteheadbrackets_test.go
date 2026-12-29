/*
 * noteheadbrackets_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A notehead in brackets, a run of notes in one pair of them, and the rarer
 * shapes a note can be drawn with.
 */

package engrave

import (
	"sort"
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

// One pair of brackets round a run of notes: the opening one in front of
// the first note's accidental, the closing one after the last note and
// clear of the sign on the note that follows, with nothing round the
// noteheads themselves. From the last bar of Vasco: "(♮A ♭A) ♭B" in
// sixteenths, where there is no air between the notes to borrow.
func TestARunOfNotesStandsBetweenOnePairOfBrackets(t *testing.T) {
	sixteenth := model.Duration{Num: 1, Den: 16}
	note := func(s model.Step, acc model.Accidental) *model.Note {
		return &model.Note{Pitch: model.Pitch{Step: s, Octave: 4}, Dur: sixteenth, Accidental: acc}
	}
	first, last := note(model.StepA, model.Natural), note(model.StepA, model.Flat)
	first.BracketStart, last.BracketStop = true, true
	lay := Engrave(twoVoices([]model.Element{
		note(model.StepF, model.Sharp), first, last, note(model.StepB, model.Flat),
		&model.Rest{Dur: model.Duration{Num: 3, Den: 4}},
	}, nil), DefaultOptions())

	open, shut := glyphsNamed(lay, "accidentalParensLeft"), glyphsNamed(lay, "accidentalParensRight")
	if len(open) != 1 || len(shut) != 1 {
		t.Fatalf("%d opening and %d closing brackets, want one of each", len(open), len(shut))
	}
	if n := len(glyphsNamed(lay, "noteheadParenthesisLeft")) + len(glyphsNamed(lay, "noteheadParenthesisRight")); n != 0 {
		t.Errorf("%d brackets round single noteheads, want none", n)
	}
	heads := glyphsNamed(lay, "noteheadBlack")
	natural, flats := glyphsNamed(lay, "accidentalNatural"), glyphsNamed(lay, "accidentalFlat")
	if len(heads) != 4 || len(natural) != 1 || len(flats) != 2 {
		t.Fatalf("%d heads, %d naturals, %d flats", len(heads), len(natural), len(flats))
	}
	sort.Slice(heads, func(i, j int) bool { return heads[i].X < heads[j].X })
	sort.Slice(flats, func(i, j int) bool { return flats[i].X < flats[j].X })

	w := smufl.Advance("accidentalParensLeft")
	// The opening bracket: after the note before, and before the natural.
	if open[0].X < heads[0].X+smufl.Advance("noteheadBlack")-1e-9 {
		t.Errorf("the opening bracket at %.2f runs into the note before it", open[0].X)
	}
	if open[0].X+w > natural[0].X+1e-9 {
		t.Errorf("the opening bracket at %.2f runs into the natural at %.2f", open[0].X, natural[0].X)
	}
	// The closing one: after the last note of the run, and before the flat
	// of the note after it.
	if shut[0].X < heads[2].X+smufl.Advance("noteheadBlack")-1e-9 {
		t.Errorf("the closing bracket at %.2f runs into its notehead", shut[0].X)
	}
	if shut[0].X+w > flats[1].X+1e-9 {
		t.Errorf("the closing bracket at %.2f runs into the flat at %.2f", shut[0].X, flats[1].X)
	}
	// Each at the height of its own note.
	if open[0].Y != heads[1].Y || shut[0].Y != heads[2].Y {
		t.Errorf("the brackets are at %.2f and %.2f, their notes at %.2f and %.2f",
			open[0].Y, shut[0].Y, heads[1].Y, heads[2].Y)
	}
}

// The closing bracket goes after the dot of a dotted note, which is part of
// the note in the brackets.
func TestARunsClosingBracketGoesAfterTheDot(t *testing.T) {
	n := &model.Note{Pitch: model.Pitch{Step: model.StepG, Octave: 4},
		Dur: model.Duration{Num: 3, Den: 4}, BracketStart: true, BracketStop: true}
	plain := &model.Note{Pitch: model.Pitch{Step: model.StepG, Octave: 4}, Dur: model.Duration{Num: 1, Den: 4}}
	lay := Engrave(twoVoices([]model.Element{n, plain}, nil), DefaultOptions())

	shut, dot := glyphsNamed(lay, "accidentalParensRight"), glyphsNamed(lay, "augmentationDot")
	if len(shut) != 1 || len(dot) != 1 {
		t.Fatalf("%d closing brackets and %d dots, want one of each", len(shut), len(dot))
	}
	if shut[0].X < dot[0].X+smufl.Advance("augmentationDot")-1e-9 {
		t.Errorf("the closing bracket at %.2f is before the end of the dot at %.2f", shut[0].X, dot[0].X)
	}
}
