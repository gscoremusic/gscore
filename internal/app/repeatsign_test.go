/*
 * repeatsign_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * "When I have a double repeat I cannot hear it when I run playback."
 */

package app

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// Two bars, the first with a melody note in one voice and chords in the
// other, then a two-bar sign written in one bar.
func TestATwoBarSignSoundsBothBarsAndEveryVoice(t *testing.T) {
	q := model.Duration{Num: 1, Den: 4}
	note := func(step model.Step, oct int) *model.Note {
		return &model.Note{Pitch: model.Pitch{Step: step, Octave: oct}, Dur: q}
	}
	chord := func() *model.Chord {
		return &model.Chord{Dur: q, Notes: []*model.Note{note(model.StepC, 4), note(model.StepE, 4)}}
	}
	one := &model.Measure{RightBarline: model.BarSingle, Voices: []*model.Voice{
		{Elements: []model.Element{note(model.StepF, 5)}},
		{Elements: []model.Element{&model.Rest{Dur: q}, chord(), chord(), chord()}},
	}}
	two := &model.Measure{RightBarline: model.BarSingle, Voices: []*model.Voice{
		{Elements: []model.Element{note(model.StepG, 4), note(model.StepG, 4), note(model.StepG, 4), note(model.StepG, 4)}},
	}}
	sign := &model.Measure{Repeat: 2, RightBarline: model.BarFinal, Voices: []*model.Voice{
		{Elements: []model.Element{&model.Rest{Dur: model.Duration{Num: 1, Den: 1}}}},
	}}
	s := model.NewScore()
	s.Parts[0].Measures = []*model.Measure{one, two, sign}

	pb := buildPlayback(s)
	whole := pb.Measures[1].Start // one bar of time
	in := func(from, to float64) map[int]int {
		got := map[int]int{}
		for _, e := range pb.Events {
			if e.Start >= from-1e-9 && e.Start < to-1e-9 {
				got[e.MIDI]++
			}
		}
		return got
	}
	first := in(2*whole, 3*whole)
	if first[77] != 1 || first[60] != 3 {
		t.Errorf("the sign's first bar sounds %v, want bar 1's F and its three chords", first)
	}
	second := in(3*whole, 4*whole)
	if second[67] != 4 {
		t.Errorf("the sign's second bar sounds %v, want bar 2's four Gs", second)
	}
	if pb.Duration < 4*whole-1e-9 {
		t.Errorf("the piece lasts %.2fs, want four bars of %.2fs", pb.Duration, whole)
	}
}
