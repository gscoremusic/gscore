/*
 * guitarmarks_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

func guitarTab() *model.Tablature {
	return &model.Tablature{Frets: 19, Strings: []model.Pitch{
		{Step: model.StepE, Octave: 4}, {Step: model.StepB, Octave: 3}, {Step: model.StepG, Octave: 3},
		{Step: model.StepD, Octave: 3}, {Step: model.StepA, Octave: 2}, {Step: model.StepE, Octave: 2},
	}}
}

// On a tab the fret is the note: an F sharp is a 2 on the top string, with
// no sharp beside it.
func TestAFretHasNoAccidental(t *testing.T) {
	n := &model.Note{Pitch: model.Pitch{Step: model.StepF, Octave: 4, Alter: 1}, Dur: model.Duration{Num: 1, Den: 4}}
	n.Accidental = model.Sharp
	s := model.NewScore()
	p := s.Parts[0]
	p.Tab = guitarTab()
	p.Measures = []*model.Measure{{Voices: []*model.Voice{{Elements: []model.Element{n}}}}}
	lay := Engrave(s, DefaultOptions())
	for _, g := range lay.Glyphs {
		if strings.HasPrefix(g.Name, "accidental") {
			t.Fatalf("a %s was drawn beside a fret number", g.Name)
		}
	}
}

// A guitarist's right hand is written past the stem: over a note whose stem
// goes up, under one whose stem goes down.
func TestTheRightHandIsWrittenPastTheStem(t *testing.T) {
	q := model.Duration{Num: 1, Den: 4}
	low := &model.Note{Pitch: model.Pitch{Step: model.StepE, Octave: 4}, Dur: q}
	high := &model.Note{Pitch: model.Pitch{Step: model.StepA, Octave: 5}, Dur: q}
	low.Fingering, high.Fingering = []string{"p"}, []string{"a"}
	s := model.NewScore()
	s.Parts[0].Measures = []*model.Measure{{Voices: []*model.Voice{{Elements: []model.Element{low, high}}}}}
	lay := Engrave(s, DefaultOptions())
	at := map[string]float64{}
	for _, tx := range lay.Texts {
		if tx.S == "p" || tx.S == "a" {
			at[tx.S] = tx.Y
		}
	}
	heads := map[int]float64{}
	i := 0
	for _, g := range lay.Glyphs {
		if strings.HasPrefix(g.Name, "notehead") {
			heads[i] = g.Y
			i++
		}
	}
	if len(at) != 2 || len(heads) < 2 {
		t.Fatalf("fingers %v, heads %v", at, heads)
	}
	// The low E stems up: its p is above it, past the stem's end.
	if at["p"] > heads[0]-3 {
		t.Errorf("the p is at %.1f, the note at %.1f: want it over the stem", at["p"], heads[0])
	}
	// The high A stems down: its a is under it.
	if at["a"] < heads[1]+3 {
		t.Errorf("the a is at %.1f, the note at %.1f: want it under the stem", at["a"], heads[1])
	}
}
