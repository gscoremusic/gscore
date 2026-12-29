/*
 * breathbeam_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"sort"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// A breath taken under a beam is set over the beam, between the two notes
// the beam joins there — and over a beam written across the barline as well,
// which is drawn a bar later than the note the breath is on.

// breathUnderABeam is beamOverTheBar with every stem up, so the beam is over
// the notes, and a breath after the eighth at index at of the three.
func breathUnderABeam(carry model.Beam, at int) *model.Score {
	s := beamOverTheBar(carry)
	var eighths []*model.Note
	for _, m := range s.Parts[0].Measures {
		for _, el := range m.Voices[0].Elements {
			if n, ok := el.(*model.Note); ok && n.Dur.Den == 8 {
				n.Stem = model.StemUp
				eighths = append(eighths, n)
			}
		}
	}
	eighths[at].Break = model.BreathComma
	return s
}

// breathAndBeam is where the breath mark was drawn, the three eighths' heads
// from left to right, and the top of the beam the mark stands at.
func breathAndBeam(t *testing.T, lay *Layout) (mark Glyph, heads []float64, top float64) {
	t.Helper()
	found := false
	for _, g := range lay.Glyphs {
		switch g.Name {
		case "breathMarkComma":
			mark, found = g, true
		case "noteheadBlack":
			heads = append(heads, g.X)
		}
	}
	if !found {
		t.Fatal("no breath mark was drawn")
	}
	sort.Float64s(heads)
	if len(heads) != 3 {
		t.Fatalf("%d black noteheads, want the three eighths", len(heads))
	}
	// The beam is the quad the first two stems are joined by.
	top, found = 0, false
	for _, q := range lay.Quads {
		lo, hi, up := q.X[0], q.X[0], q.Y[0]
		for i := range q.X {
			lo, hi, up = min(lo, q.X[i]), max(hi, q.X[i]), min(up, q.Y[i])
		}
		if lo < heads[1] && hi > heads[1] && (!found || up < top) {
			top, found = up, true
		}
	}
	if !found {
		t.Fatal("no beam was drawn over the first two eighths")
	}
	return mark, heads, top
}

func TestABreathUnderABeamOverTheBarlineIsSetOverTheBeam(t *testing.T) {
	for _, mode := range []Mode{Paginated, Strip} {
		opt := DefaultOptions()
		opt.Mode = mode
		// After the last eighth of the bar, beamed on into the next.
		lay := Engrave(breathUnderABeam(model.BeamStop, 1), opt)
		mark, heads, top := breathAndBeam(t, lay)
		if mark.Y >= top {
			t.Errorf("mode %v: the breath is at %.2f and the top of the beam at %.2f: "+
				"it is under the beam", mode, mark.Y, top)
		}
		// Between the two notes, which here is either side of the barline.
		if mark.X <= heads[1]+1 || mark.X >= heads[2] {
			t.Errorf("mode %v: the breath is at x=%.2f, not between the notes at %.2f and %.2f",
				mode, mark.X, heads[1], heads[2])
		}
		mid := (heads[1] + 1.2 + heads[2]) / 2
		if d := mark.X + 0.25 - mid; d < -0.6 || d > 0.6 {
			t.Errorf("mode %v: the breath is at x=%.2f; midway between the notes is %.2f",
				mode, mark.X, mid)
		}
	}
}

func TestABreathOnAnEarlierNoteOfABeamHeldOverTheBarline(t *testing.T) {
	// After the first eighth: its beam is the same one, and as late.
	lay := Engrave(breathUnderABeam(model.BeamStop, 0), DefaultOptions())
	mark, heads, top := breathAndBeam(t, lay)
	if mark.Y >= top {
		t.Errorf("the breath is at %.2f and the top of the beam at %.2f: it is "+
			"under the beam", mark.Y, top)
	}
	if mark.X <= heads[0]+1 || mark.X >= heads[1] {
		t.Errorf("the breath is at x=%.2f, not between the notes at %.2f and %.2f",
			mark.X, heads[0], heads[1])
	}
}

func TestABreathAtTheEndOfABeamTheNextBarLeavesIsBeforeTheBarline(t *testing.T) {
	// The next bar does not take the beam up, so it ends on this note and
	// the breath is where a breath is: after it, before the line.
	lay := Engrave(breathUnderABeam(model.BeamAuto, 1), DefaultOptions())
	mark, heads, _ := breathAndBeam(t, lay)
	bar := -1.0
	for _, b := range lay.Barlines {
		if b.Measure == 0 {
			bar = b.X
		}
	}
	if mark.X <= heads[1] || mark.X >= bar {
		t.Errorf("the breath is at x=%.2f, not between its note at %.2f and "+
			"the barline at %.2f", mark.X, heads[1], bar)
	}
}
