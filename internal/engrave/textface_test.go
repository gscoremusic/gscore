/*
 * textface_test.go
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

// worded is a one-note score with words on the note.
func worded(tm model.TextMark) *Layout {
	n := &model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 5}, Dur: model.Duration{Num: 1, Den: 1}}
	n.Marks.Texts = []model.TextMark{tm}
	s := &model.Score{Parts: []*model.Part{{
		Clef: model.Treble, Time: model.TimeSignature{Beats: 4, BeatValue: 4},
		Measures: []*model.Measure{{Voices: []*model.Voice{{Elements: []model.Element{n}}}}},
	}}}
	return Engrave(s, DefaultOptions())
}

// The space between a word in one colour and the next in another is at the
// end of the first, and belongs to the line. It was taken off the end of
// every run, so "molto dolce" with the second word in red was "moltodolce".
func TestTheSpaceBetweenTwoRunsIsKept(t *testing.T) {
	lay := worded(model.TextMark{Text: "molto dolce  ", Style: model.TextPlain, Runs: []model.Span{
		{Text: "molto "}, {Text: "dolce  ", Colour: "#ff0000"},
	}})
	text, ok := textSaying(lay, "molto dolce")
	if !ok {
		var has []string
		for _, x := range lay.Texts {
			has = append(has, x.S)
		}
		t.Fatalf("the words are not on the page as written; the page has %q", has)
	}
	if len(text.Runs) != 2 || text.Runs[0].S != "molto " || text.Runs[1].S != "dolce" {
		t.Errorf("the runs are %+v: want the space kept between them and dropped at the end", text.Runs)
	}
	if text.Runs[1].Colour != "#ff0000" {
		t.Errorf("the second word is in %q, want red", text.Runs[1].Colour)
	}
}

func TestARunIsMeasuredAndDrawnInItsFace(t *testing.T) {
	words := "wide words in a face"
	width := func(font string) (float64, string) {
		lay := worded(model.TextMark{Text: words, Style: model.TextPlain,
			Runs: []model.Span{{Text: words, Font: font}}})
		text, ok := textSaying(lay, words)
		if !ok {
			t.Fatalf("the words in %q are not on the page", font)
		}
		for _, tm := range lay.TextMarks {
			if tm.Text == words {
				return tm.Width, text.Face
			}
		}
		t.Fatalf("the words in %q have no place recorded", font)
		return 0, ""
	}
	serif, face := width("")
	if face != "" {
		t.Errorf("words in no face of their own are in %q", face)
	}
	sans, face := width(model.FontSans)
	if face != model.FontSans {
		t.Errorf("sans words are drawn in %q", face)
	}
	mono, face := width(model.FontMono)
	if face != model.FontMono {
		t.Errorf("mono words are drawn in %q", face)
	}
	// Helvetica is wider than Times and Courier wider than either: room
	// kept for the one is not room enough for the other.
	if !(serif < sans && sans < mono) {
		t.Errorf("the same words are %.2f, %.2f and %.2f wide in serif, sans and mono; "+
			"each should be wider than the last", serif, sans, mono)
	}
}
