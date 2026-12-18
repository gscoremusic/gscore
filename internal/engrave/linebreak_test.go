/*
 * linebreak_test.go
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

// How many bars go on a line.
//
// A system is filled to the margin whatever goes on it, so the question is
// not what fits but what leaves the line closest to the width it has. Taking
// bars while they fit and stopping answers the other question and produces
// lines three-quarters full pulled out by a third, with the bar that would
// have filled them at the head of the next one.

// breaker is an engraver that knows nothing but how long a line is, which
// is all breakAt asks it.
func breaker(width float64) *engraver {
	o := DefaultOptions()
	o.Mode = Paginated
	o.LineWidth = width
	return &engraver{opt: o}
}

// same is a run of bars all of one width, with room to be pressed in.
func same(n int, ideal, least float64) (widths, floors []float64) {
	for i := 0; i < n; i++ {
		widths = append(widths, ideal)
		floors = append(floors, least)
	}
	return widths, floors
}

// A bar that would overflow the line by a hair goes on it, because the line
// is going to be stretched to the margin either way and stretching it by a
// third to avoid a four per cent squeeze is the worse page.
func TestALineTakesTheBarThatAlmostFits(t *testing.T) {
	// Four bars come to 104 on a line of 100; three come to 78.
	widths, floors := same(8, 26, 20)
	if got := breaker(100).breakAt(widths, floors, 0); got != 4 {
		t.Errorf("the line took %d bars, want 4: three of them would be "+
			"stretched by a quarter to save a squeeze of four per cent", got)
	}
}

// But not where the bar would have to go under its own minimum. Past that
// the noteheads are closer together than they are wide, and the line stops
// being readable rather than becoming tighter.
func TestNoBarIsPressedPastItsMinimum(t *testing.T) {
	// The same four bars, but they cannot give anything up: 104 of floor
	// on a line of 100.
	widths, floors := same(8, 26, 26)
	if got := breaker(100).breakAt(widths, floors, 0); got != 3 {
		t.Errorf("the line took %d bars, want 3: the fourth has nothing to "+
			"give and would be drawn over the margin", got)
	}
}

// A line that fits outright is not being squeezed, so the minimum has
// nothing to say about it. Asking too early threw away lines that fitted:
// a bar thick with accidentals has a minimum as wide as its ideal, and
// every such line came back one bar short.
func TestAFittingLineIsNotRefusedForItsMinimum(t *testing.T) {
	// Four bars come to 100 exactly, and none of them can be pressed at
	// all. They still fit.
	widths, floors := same(8, 25, 25)
	if got := breaker(100).breakAt(widths, floors, 0); got != 4 {
		t.Errorf("the line took %d bars, want 4 — they fit as they are", got)
	}
}

// A bar too wide for any line still has to be drawn somewhere.
func TestABarWiderThanTheLineStillGoesOnIt(t *testing.T) {
	widths, floors := same(3, 500, 400)
	if got := breaker(100).breakAt(widths, floors, 0); got != 1 {
		t.Errorf("the line took %d bars, want 1", got)
	}
}

// The head of the system — the names, the bracket, the clef and the key —
// is room the music does not get.
func TestThePrefixComesOffTheLine(t *testing.T) {
	widths, floors := same(8, 25, 20)
	if got := breaker(100).breakAt(widths, floors, 50); got != 2 {
		t.Errorf("the line took %d bars, want 2 of the 50 left to it", got)
	}
}

// Stretching and squeezing are counted the same way, which the ratio on its
// own does not do: pulled out by a third is 1.33 and pressed in by a third
// is 0.75, and those two numbers do not compare. Their logarithms do.
func TestStretchingAndSqueezingWeighTheSame(t *testing.T) {
	out := lineBadness(100, 75) // pressed in to three quarters
	in := lineBadness(100, 133) // pulled out by a third
	if math.Abs(out-in) > 0.01 {
		t.Errorf("a quarter in is %.3f and a third out is %.3f, want them "+
			"as bad as each other", out, in)
	}
	if lineBadness(100, 100) != 0 {
		t.Error("a line that needs no scaling at all is not perfect")
	}
}

// No more bars to a line than the score allows, however many more would
// fit; fewer where fewer fit; and the bars a multi-measure rest swallowed
// are not counted, since they draw nothing.
func TestMostBarsToALine(t *testing.T) {
	widths, floors := same(16, 10, 8)
	e := breaker(100)
	e.opt.MaxBarsPerLine = 4
	if got := e.breakAt(widths, floors, 0); got != 4 {
		t.Errorf("ten bars fit and the limit is four; the line took %d", got)
	}

	wide, wideFloors := same(8, 40, 40)
	if got := e.breakAt(wide, wideFloors, 0); got != 2 {
		t.Errorf("two bars fit under a limit of four; the line took %d", got)
	}

	// A rest over three bars: its sign, then two bars it swallowed.
	rest := []float64{10, 0, 0, 10, 10, 10, 10, 10}
	if got := e.breakAt(rest, rest, 0); got != 6 {
		t.Errorf("the rest counts once, so the line holds six bars of the "+
			"score; it took %d", got)
	}

	e.opt.MaxBarsPerLine = 0
	if got := e.breakAt(widths, floors, 0); got != 10 {
		t.Errorf("with no limit the line took %d bars, want the ten that fit", got)
	}
}

// A line break the bars before it cannot be pressed into.
//
// A break ends a line, and may put more bars on it than would go there by
// themselves — as far as they can be pressed together. A file out of
// MuseScore with a break every twenty or thirty bars had every bar up to
// each one drawn as a single line, run off the edge of the paper.
func TestALineBreakFarAwayIsALimitAndNotOneLine(t *testing.T) {
	quarter := model.Duration{Num: 1, Den: 4}
	s := scoreOf(t, model.TimeSignature{Beats: 4, BeatValue: 4})
	p := s.Parts[0]
	p.Measures = nil
	for i := 0; i < 40; i++ {
		m := &model.Measure{Voices: []*model.Voice{{}}, RightBarline: model.BarSingle}
		for j := 0; j < 4; j++ {
			m.Voices[0].Elements = append(m.Voices[0].Elements,
				&model.Note{Pitch: pitch(model.StepB, 4), Dur: quarter})
		}
		p.Measures = append(p.Measures, m)
	}
	const at = 30
	p.Measures[at].SystemBreak = true

	opt := DefaultOptions()
	opt.Mode = Paginated
	lay := Engrave(s, opt)

	if lay.Width > opt.LineWidth+2*opt.Spacings.Margin+1 {
		t.Errorf("the layout is %.1f wide, past the %.1f line width: the %d bars "+
			"before the break were set as one line", lay.Width, opt.LineWidth, at)
	}
	before := 0
	for _, sys := range lay.Systems {
		if sys.First < at && sys.Last >= at {
			t.Errorf("a system runs from bar %d to %d, across the break before bar %d",
				sys.First+1, sys.Last+1, at+1)
		}
		if sys.Last < at {
			before++
		}
	}
	if before < 2 {
		t.Errorf("the %d bars before the break are on %d system(s)", at, before)
	}
}

// The title is centred on the page, not on a bar too wide for it: a phone
// is narrower than some bars, and the title of a score wrapped to one stood
// over the right half of the screen with its arranger off the edge.
func TestTheTitleIsCentredOnThePageNotOnABarPastIt(t *testing.T) {
	s := scoreOf(t, model.TimeSignature{Beats: 4, BeatValue: 4})
	s.Identity.Title = "A title"
	m := s.Parts[0].Measures[0]
	m.Voices[0].Elements = nil
	for i := 0; i < 32; i++ {
		m.Voices[0].Elements = append(m.Voices[0].Elements,
			&model.Note{Pitch: pitch(model.StepB, 4), Dur: model.Duration{Num: 1, Den: 32}})
	}
	opt := DefaultOptions()
	opt.Mode = Paginated
	opt.LineWidth = 20
	lay := Engrave(s, opt)
	page := opt.LineWidth + 2*opt.Spacings.Margin
	if lay.Width <= page {
		t.Fatalf("the bar fits the line (%.1f in %.1f), so this tests nothing", lay.Width, page)
	}
	for _, tx := range lay.Texts {
		if tx.S == "A title" && tx.X != page/2 {
			t.Errorf("the title is centred at %.1f, not on the page's middle at %.1f", tx.X, page/2)
		}
	}
}
