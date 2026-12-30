/*
 * hiddenbarline_test.go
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
)

// A barline made invisible is drawn in grey for the editor, so that it can
// be found and clicked again, and never on the printed page.
//
// Asked for after a bass lost four of its barlines to an "Invisible" that
// reached every staff: with nothing drawn where they had been, there was
// no telling where on the staff to click to bring one back.

// barlinesAtFirst is the lines drawn down a staff at its first barline.
func barlinesAtFirst(t *testing.T, lay *Layout, part int) []Line {
	t.Helper()
	for _, b := range lay.Barlines {
		if b.Part != part || b.Measure != 0 || b.Before {
			continue
		}
		var out []Line
		for _, ln := range lay.Lines {
			if ln.X1 == ln.X2 && math.Abs(ln.X1-b.X) < 0.01 &&
				ln.Y1 <= b.Top+0.01 && ln.Y2 >= b.Bottom-0.01 {
				out = append(out, ln)
			}
		}
		return out
	}
	t.Fatalf("staff %d has no first barline to click", part+1)
	return nil
}

func TestAnInvisibleBarlineIsGreyInTheEditorAndNotPrinted(t *testing.T) {
	s := beatBars(model.TimeSignature{Beats: 4, BeatValue: 4}, 2,
		func(int) []model.Element { return quarters(4) })
	s.Parts[0].Measures[0].RightBarline = model.BarNone

	opt := DefaultOptions()
	opt.WriteAhead = false
	if got := barlinesAtFirst(t, Engrave(s, opt), 0); len(got) != 0 {
		t.Fatalf("%d lines printed at an invisible barline, want none", len(got))
	}

	opt.ShowHidden = true
	got := barlinesAtFirst(t, Engrave(s, opt), 0)
	if len(got) != 1 {
		t.Fatalf("%d lines drawn for the editor at an invisible barline, want 1", len(got))
	}
	if got[0].Colour != hiddenColour || got[0].Dash != 0 {
		t.Errorf("it is drawn in %q, dashes %.2f; want the grey %q, whole", got[0].Colour, got[0].Dash, hiddenColour)
	}
	// And a barline that is not hidden is not touched.
	s.Parts[0].Measures[0].RightBarline = model.BarSingle
	if got := barlinesAtFirst(t, Engrave(s, opt), 0); len(got) != 1 || got[0].Colour != "" {
		t.Errorf("a plain barline is drawn as %+v", got)
	}
}

// Another staff's barline, hidden on this one, is grey and broken: what it
// would be if it were shown.
func TestAnInvisibleBarlineOfAnotherStaffIsGreyAndDashed(t *testing.T) {
	q := model.Duration{Num: 1, Den: 4}
	staff := func(beats, bars int) *model.Part {
		ts := model.TimeSignature{Beats: beats, BeatValue: 4}
		var els []model.Element
		for i := 0; i < beats*bars; i++ {
			els = append(els, &model.Note{Pitch: model.Pitch{Step: model.StepG, Octave: 4}, Dur: q})
		}
		return &model.Part{Clef: model.Treble, Time: ts,
			Meters:   []model.StaffMeter{{Bar: 0, Time: ts}},
			Measures: []*model.Measure{{Voices: []*model.Voice{{Elements: els}}}}}
	}
	s := &model.Score{
		Tempo: model.Tempo{BPM: 120, Unit: q},
		Parts: []*model.Part{staff(7, 6), staff(6, 7)},
	}
	s.Regrid()
	// The first barline is the second staff's, at the sixth beat: hidden
	// on both.
	s.Parts[0].Measures[0].RightBarline = model.BarNone
	s.Parts[1].Measures[0].RightBarline = model.BarNone

	opt := DefaultOptions()
	opt.WriteAhead = false
	opt.ShowHidden = true
	lay := Engrave(s, opt)
	top, own := barlinesAtFirst(t, lay, 0), barlinesAtFirst(t, lay, 1)
	if len(top) != 1 || len(own) != 1 {
		t.Fatalf("%d and %d lines at the hidden barline, want one on each staff", len(top), len(own))
	}
	if top[0].Colour != hiddenColour || top[0].Dash == 0 {
		t.Errorf("on the staff it is not the barline of: colour %q, dashes %.2f; want grey and broken", top[0].Colour, top[0].Dash)
	}
	if own[0].Colour != hiddenColour || own[0].Dash != 0 {
		t.Errorf("on its own staff: colour %q, dashes %.2f; want grey and whole", own[0].Colour, own[0].Dash)
	}
}
