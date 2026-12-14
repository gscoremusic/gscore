/*
 * carriedface_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"math"
	"testing"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/smufl"
)

// wordedIn is worded for a score that carries fonts.
func wordedIn(fonts []*model.FontFace, tm model.TextMark) *Layout {
	n := &model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 5}, Dur: model.Duration{Num: 1, Den: 1}}
	n.Marks.Texts = []model.TextMark{tm}
	s := &model.Score{Fonts: fonts, Parts: []*model.Part{{
		Clef: model.Treble, Time: model.TimeSignature{Beats: 4, BeatValue: 4},
		Measures: []*model.Measure{{Voices: []*model.Voice{{Elements: []model.Element{n}}}}},
	}}}
	return Engrave(s, DefaultOptions())
}

// Words in a font the score carries are measured in that font and say
// which it is, and the page lists it for whatever draws it to take along.
func TestWordsAreSetInAFontTheScoreCarries(t *testing.T) {
	data := smufl.TextFaceNamed("Petaluma Script").Data()
	fonts := []*model.FontFace{{Family: "Borrowed", Data: data}}
	words := "Wide words, in a HAND"
	// set is the words as they were put on a page: the font they are
	// drawn in and how wide they were measured.
	type set struct {
		Face  string
		Width float64
	}
	in := func(fonts []*model.FontFace, font string) (set, *Layout) {
		lay := wordedIn(fonts, model.TextMark{Text: words, Style: model.TextPlain,
			Runs: []model.Span{{Text: words, Font: font}}})
		text, ok := textSaying(lay, words)
		if !ok {
			t.Fatalf("the words in %q are not on the page", font)
		}
		out := set{Face: text.Face}
		if len(text.Runs) > 0 {
			out.Face = text.Runs[0].Face
		}
		for _, tm := range lay.TextMarks {
			if tm.Text == words {
				out.Width = tm.Width
			}
		}
		return out, lay
	}
	face := func(x set) string { return x.Face }

	carried, lay := in(fonts, "Borrowed")
	if face(carried) != "Borrowed" {
		t.Errorf("the words are drawn in %q, want the font they were set in", face(carried))
	}
	if len(lay.Faces) != 1 || lay.Faces[0].Family != "Borrowed" || len(lay.Faces[0].Data) == 0 {
		t.Fatalf("the page lists %d fonts to take along, want the one", len(lay.Faces))
	}
	if f := lay.Face("borrowed", false, false); f == nil || f.Font() == nil {
		t.Error("the page cannot hand over the font by its name")
	}

	// The same file under gscore's own name for it is as wide, and the
	// score's serif is not: it was measured in the font and not guessed.
	own, _ := in(nil, "Petaluma Script")
	plain, plainLay := in(nil, "")
	if math.Abs(carried.Width-own.Width) > 1e-6 {
		t.Errorf("the same font measures %.3f carried and %.3f as gscore's own", carried.Width, own.Width)
	}
	if math.Abs(carried.Width-plain.Width) < 0.01 {
		t.Errorf("a script hand measures the same as the serif: %.3f and %.3f", carried.Width, plain.Width)
	}
	if carried.Width < 5 || carried.Width > 20 {
		t.Errorf("twenty letters measure %.2f spaces", carried.Width)
	}
	if len(plainLay.Faces) != 0 {
		t.Errorf("a page all in the score's own face lists %d fonts", len(plainLay.Faces))
	}

	// A font that is nowhere: the words are still there, in the score's
	// own face, and nothing is listed.
	lost, lostLay := in(nil, "A Font Left Behind")
	if face(lost) != "" || len(lostLay.Faces) != 0 {
		t.Errorf("words in a font nobody has are drawn in %q with %d fonts listed", face(lost), len(lostLay.Faces))
	}
	if math.Abs(lost.Width-plain.Width) > 1e-6 {
		t.Errorf("and measure %.3f, where the serif they are drawn in measures %.3f", lost.Width, plain.Width)
	}
}

// Bold words take the family's bold where the score carries one.
func TestBoldWordsTakeTheFamilysBold(t *testing.T) {
	regular := smufl.TextFaceNamed("Petaluma Script").Data()
	bold := smufl.FontData()
	fonts := []*model.FontFace{
		{Family: "Borrowed", Data: regular},
		{Family: "Borrowed", Bold: true, Data: bold},
	}
	lay := wordedIn(fonts, model.TextMark{Text: "a b", Style: model.TextPlain, Runs: []model.Span{
		{Text: "a ", Font: "Borrowed"}, {Text: "b", Font: "Borrowed", Bold: true},
	}})
	if len(lay.Faces) != 2 {
		t.Fatalf("the page lists %d fonts, want the regular and the bold", len(lay.Faces))
	}
	if f := lay.Face("Borrowed", true, false); f == nil || !f.Bold || &f.Data[0] != &bold[0] {
		t.Error("the bold asked for is not the family's bold")
	}
}
