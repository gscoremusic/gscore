/*
 * flagclear_test.go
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
	"github.com/stricaud/gscore/internal/smufl"
)

// An eighth of E, G and A with its stem up: the A steps across the stem,
// to the side the flag hangs on, and the flag has to stay above it. With the
// stem a standard length past the A the curl came down into it.
func TestAFlagClearsTheNoteheadSteppedUnderIt(t *testing.T) {
	d := func(n, den int) model.Duration { return model.Duration{Num: n, Den: den} }
	for _, v := range []struct {
		name string
		dur  model.Duration
	}{{"eighth", d(1, 8)}, {"sixteenth", d(1, 16)}} {
		chord := &model.Chord{Dur: v.dur, Notes: []*model.Note{
			{Pitch: pitch(model.StepE, 4), Dur: v.dur},
			{Pitch: pitch(model.StepG, 4), Dur: v.dur},
			{Pitch: pitch(model.StepA, 4), Dur: v.dur},
		}}
		rest := model.Duration{Num: 1, Den: 1}.Sub(v.dur)
		s := &model.Score{
			Tempo: model.Tempo{BPM: 60, Unit: d(1, 4)},
			Parts: []*model.Part{{
				Clef: model.Treble,
				Time: model.TimeSignature{Beats: 4, BeatValue: 4},
				Measures: []*model.Measure{{
					Voices: []*model.Voice{{Elements: []model.Element{
						chord, &model.Rest{Dur: rest},
					}}},
					RightBarline: model.BarFinal,
				}},
			}},
		}
		lay := Engrave(s, DefaultOptions())

		var flag *Glyph
		var heads []Glyph
		for i, g := range lay.Glyphs {
			switch {
			case strings.HasPrefix(g.Name, "flag"):
				flag = &lay.Glyphs[i]
			case strings.HasPrefix(g.Name, "notehead"):
				heads = append(heads, g)
			}
		}
		if flag == nil || len(heads) != 3 {
			t.Fatalf("%s: flag %v and %d noteheads, want a flag and three", v.name, flag, len(heads))
		}
		if !strings.HasSuffix(flag.Name, "Up") {
			t.Fatalf("%s: %s, want the stem up", v.name, flag.Name)
		}
		// The A: the one head out to the right.
		right := heads[0]
		for _, h := range heads[1:] {
			if h.X > right.X {
				right = h
			}
		}
		box, _ := smufl.BBox(flag.Name)
		bottom := flag.Y - box.Bottom
		if top := right.Y - 0.5; bottom > top {
			t.Errorf("%s: the flag reaches down to %.2f, into the notehead whose top is at %.2f",
				v.name, bottom, top)
		}
	}
}
