/*
 * noteheadbrackets_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package gscore

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// Every shape, and the brackets, on a note and on a notehead of a chord.
func TestEveryNoteheadIsSavedWithItsBrackets(t *testing.T) {
	q := model.Duration{Num: 1, Den: 4}
	s := model.NewScore()
	var els []model.Element
	for _, k := range model.NoteheadKinds() {
		els = append(els, &model.Note{Pitch: model.Pitch{Step: model.StepB, Octave: 4},
			Dur: q, Head: k, Bracketed: k%2 == 0})
	}
	els = append(els, &model.Chord{Dur: q, Notes: []*model.Note{
		{Pitch: model.Pitch{Step: model.StepC, Octave: 4}, Dur: q},
		{Pitch: model.Pitch{Step: model.StepE, Octave: 4}, Dur: q, Head: model.HeadSquare, Bracketed: true},
	}})
	s.Parts[0].Measures[0].Voices[0].Elements = els
	got := roundTrip(t, s).Parts[0].Measures[0].Voices[0].Elements
	if len(got) != len(els) {
		t.Fatalf("%d elements came back, want %d", len(got), len(els))
	}
	for i, el := range els[:len(els)-1] {
		want, n := el.(*model.Note), got[i].(*model.Note)
		if n.Head != want.Head || n.Bracketed != want.Bracketed {
			t.Errorf("%v (brackets %v) came back as %v (brackets %v)",
				want.Head, want.Bracketed, n.Head, n.Bracketed)
		}
	}
	top := got[len(got)-1].(*model.Chord).Notes[1]
	if top.Head != model.HeadSquare || !top.Bracketed {
		t.Errorf("the chord's E came back %v, brackets %v", top.Head, top.Bracketed)
	}
}

// The two ends of one pair of brackets round a run of notes, on a note and
// on a notehead of a chord, each by itself.
func TestTheEndsOfARunInBracketsAreSaved(t *testing.T) {
	q := model.Duration{Num: 1, Den: 4}
	b := model.Pitch{Step: model.StepB, Octave: 4}
	s := model.NewScore()
	s.Parts[0].Measures[0].Voices[0].Elements = []model.Element{
		&model.Note{Pitch: b, Dur: q, BracketStart: true},
		&model.Note{Pitch: b, Dur: q},
		&model.Chord{Dur: q, Notes: []*model.Note{
			{Pitch: model.Pitch{Step: model.StepC, Octave: 4}, Dur: q},
			{Pitch: b, Dur: q, BracketStop: true},
		}},
	}
	got := roundTrip(t, s).Parts[0].Measures[0].Voices[0].Elements
	if n := got[0].(*model.Note); !n.BracketStart || n.BracketStop {
		t.Errorf("the first note came back opening %v, closing %v", n.BracketStart, n.BracketStop)
	}
	if n := got[1].(*model.Note); n.BracketStart || n.BracketStop {
		t.Errorf("the note between came back opening %v, closing %v", n.BracketStart, n.BracketStop)
	}
	ch := got[2].(*model.Chord)
	if ch.Notes[0].BracketStop || !ch.Notes[1].BracketStop || ch.Notes[1].BracketStart {
		t.Errorf("the chord came back closing on %v and %v", ch.Notes[0].BracketStop, ch.Notes[1].BracketStop)
	}
}
