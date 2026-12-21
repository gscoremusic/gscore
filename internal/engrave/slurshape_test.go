/*
 * slurshape_test.go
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

/*
 * How a slur and a tie are shaped.
 *
 * Set beside LilyPond's engraving of the same sonata, three things stood
 * out. The curves were lines of one weight where an engraver cuts a blade,
 * full in the middle and fine at the tips — and the weight asked for in the
 * Engraving window was never read. A slur rose in proportion to its length
 * without limit, as a parabola, so a phrase of any size wore a dome. And a
 * tie out of a short note was a tick a space long.
 */

// A slur's height grows with its length and then stops growing.
func TestASlurRisesWithItsLengthAndThenLevelsOff(t *testing.T) {
	sp := DefaultSpacings()
	short := riseFor(2, sp.SlurRise, sp.SlurRatio)
	if math.Abs(short-2*sp.SlurRatio) > 0.05 {
		t.Errorf("a slur two spaces long rises %.2f, want about its ratio of that, %.2f", short, 2*sp.SlurRatio)
	}
	last := 0.0
	for _, span := range []float64{2, 4, 8, 16, 32, 64, 200} {
		rise := riseFor(span, sp.SlurRise, sp.SlurRatio)
		if rise <= last {
			t.Errorf("a slur of %.0f rises %.2f, no more than a shorter one's %.2f", span, rise, last)
		}
		if rise > sp.SlurRise {
			t.Errorf("a slur of %.0f rises %.2f, over the most it may: %.2f", span, rise, sp.SlurRise)
		}
		last = rise
	}
	// What was measured on LilyPond's page: ten spaces rise a little over
	// one, thirty not a space and a half.
	if r := riseFor(10, sp.SlurRise, sp.SlurRatio); r < 0.9 || r > 1.4 {
		t.Errorf("a slur of ten spaces rises %.2f", r)
	}
	if r := riseFor(30, sp.SlurRise, sp.SlurRatio); r < 1.2 || r > 1.8 {
		t.Errorf("a slur of thirty spaces rises %.2f", r)
	}
	// A tie is lower than a slur of its length, whatever the length.
	for _, span := range []float64{1.5, 3, 6, 20} {
		if tie, slur := riseFor(span, sp.TieRise, sp.TieRatio), riseFor(span, sp.SlurRise, sp.SlurRatio); span > 4 && tie >= slur {
			t.Errorf("at %.1f spaces a tie rises %.2f and a slur %.2f", span, tie, slur)
		}
	}
	if riseFor(0, 2, 0.2) != 0 || riseFor(5, 0, 0.2) != 0 {
		t.Error("a curve of no length, or one that may not rise, rises")
	}
}

// A short curve is an arc and a long one runs level between its shoulders.
func TestALongSlurRunsLevel(t *testing.T) {
	if f := flatFor(2, 1.8); f > 0.05 {
		t.Errorf("a slur two spaces long has its shoulders pushed out by %.2f", f)
	}
	last := -1.0
	for _, span := range []float64{3, 6, 12, 24, 48, 400} {
		f := flatFor(span, 1.8)
		if f < last || f < 0 || f > 0.85 {
			t.Errorf("at %.0f spaces the shoulders are pushed out by %.2f (before it %.2f)", span, f, last)
		}
		last = f
	}
	if flatFor(30, 1.8) < 0.4 {
		t.Errorf("a slur of thirty spaces is still nearly a parabola: %.2f", flatFor(30, 1.8))
	}
}

// Pushed out or not, a curve keeps its ends and its height, and with
// nothing pushed it is exactly the parabola its three points describe.
func TestACurveKeepsItsEndsAndItsHeight(t *testing.T) {
	c := Curve{X1: 10, Y1: 20, CX: 20, CY: 12, X2: 30, Y2: 22}
	quad := func(t float64) (float64, float64) {
		u := 1 - t
		return u*u*c.X1 + 2*u*t*c.CX + t*t*c.X2, u*u*c.Y1 + 2*u*t*c.CY + t*t*c.Y2
	}
	for _, at := range []float64{0, 0.1, 0.35, 0.5, 0.8, 1} {
		x, y := c.At(at)
		qx, qy := quad(at)
		if math.Abs(x-qx) > 1e-9 || math.Abs(y-qy) > 1e-9 {
			t.Errorf("at %.2f the plain curve is at %.3f,%.3f and the parabola at %.3f,%.3f", at, x, y, qx, qy)
		}
	}
	level := c
	level.Flat = 0.7
	for _, end := range []float64{0, 1} {
		x, y := level.At(end)
		qx, qy := quad(end)
		if x != qx || y != qy {
			t.Errorf("pushed out, the curve no longer ends where it did: %.3f,%.3f", x, y)
		}
	}
	_, mid := level.At(0.5)
	_, was := quad(0.5)
	if math.Abs(mid-was) > 1e-9 {
		t.Errorf("pushed out, the middle moved from %.3f to %.3f", was, mid)
	}
	// And everywhere else it stands further from the line between its
	// ends, never nearer: what the parabola cleared, this clears.
	for _, at := range []float64{0.1, 0.25, 0.4} {
		x, y := level.At(at)
		// The parabola at the same place across the page.
		s := (x - c.X1) / (c.X2 - c.X1)
		_, py := quad(s)
		if y > py+1e-6 { // above the staff is the smaller number
			t.Errorf("a quarter of the way along, the level curve is lower than the arc: %.3f against %.3f", y, py)
		}
	}
}

// A slur is a blade: as heavy in the middle as it is asked to be, and as
// fine at the tips. A line of one weight has no outline.
func TestASlurTapers(t *testing.T) {
	c := Curve{X1: 0, Y1: 0, CX: 6, CY: -3, X2: 12, Y2: 0, Thickness: 0.22, End: 0.1}
	outer, inner, line, ok := c.Blade()
	if !ok || line != 0.1 {
		t.Fatalf("a slur has no outline: %v, line %.2f", ok, line)
	}
	if outer[0] != inner[0] || outer[3] != inner[3] {
		t.Errorf("the two sides of the blade do not meet at its tips: %v %v", outer, inner)
	}
	// The ink at the middle: between the two curves, and the outline's own
	// weight round it.
	mid := func(p [4][2]float64) float64 { return (p[0][1] + 3*p[1][1] + 3*p[2][1] + p[3][1]) / 8 }
	if got := math.Abs(mid(outer)-mid(inner)) + line; math.Abs(got-0.22) > 1e-9 {
		t.Errorf("the slur is %.3f heavy at its middle, want 0.22", got)
	}
	if _, _, _, ok := (Curve{X1: 0, X2: 4, CX: 2, CY: -1, Thickness: 0.16}).Blade(); ok {
		t.Error("a line of one weight was given an outline")
	}
}

// The weight asked for is the weight drawn: it was asked for in the
// Engraving window and read by nothing.
func TestTheSlurWeightAskedForIsDrawn(t *testing.T) {
	s := model.NewScore()
	q := model.Duration{Num: 1, Den: 4}
	a := &model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 5}, Dur: q}
	a.SlurStart = 1
	b := &model.Note{Pitch: model.Pitch{Step: model.StepE, Octave: 5}, Dur: q}
	c := &model.Note{Pitch: model.Pitch{Step: model.StepG, Octave: 5}, Dur: q}
	c.SlurStop = 1
	c.TieStart = true
	d := &model.Note{Pitch: model.Pitch{Step: model.StepG, Octave: 5}, Dur: q}
	d.TieStop = true
	s.Parts[0].Measures[0].Voices[0].Elements = []model.Element{a, b, c, d}
	s.Engraving = map[string]float64{"slurMidpointThickness": 0.4, "tieMidpointThickness": 0.3}

	lay := Engrave(s, DefaultOptions())
	if len(lay.Curves) != 2 {
		t.Fatalf("%d curves for a slur and a tie", len(lay.Curves))
	}
	weights := map[float64]bool{}
	for _, cv := range lay.Curves {
		weights[cv.Thickness] = true
		if cv.End <= 0 || cv.End >= cv.Thickness {
			t.Errorf("a curve %.2f heavy with tips of %.2f does not taper", cv.Thickness, cv.End)
		}
	}
	if !weights[0.4] || !weights[0.3] {
		t.Errorf("the slur and the tie are drawn at %v, and were asked for at 0.4 and 0.3", weights)
	}
	// And the arcs the editor is told about are the curves that were drawn.
	for i, arc := range lay.Arcs {
		if arc.Flat != lay.Curves[i].Flat {
			t.Errorf("the editor is told arc %d is pushed out by %.2f and it is drawn at %.2f", i, arc.Flat, lay.Curves[i].Flat)
		}
	}
}

// A tie has room to be a tie, however short the note it leaves.
func TestATieIsGivenRoom(t *testing.T) {
	width := func(tied bool, room float64) float64 {
		s := model.NewScore()
		sixteenth := model.Duration{Num: 1, Den: 16}
		var els []model.Element
		for i := 0; i < 16; i++ {
			n := &model.Note{Pitch: model.Pitch{Step: model.StepG, Octave: 4}, Dur: sixteenth}
			n.TieStart, n.TieStop = tied && i == 4, tied && i == 5
			els = append(els, n)
		}
		s.Parts[0].Measures[0].Voices[0].Elements = els
		opt := DefaultOptions()
		opt.Mode = Strip
		opt.Spacings.TieRoom = room
		lay := Engrave(s, opt)
		if !tied {
			return 0
		}
		if len(lay.Curves) != 1 {
			t.Fatalf("%d curves for one tie", len(lay.Curves))
		}
		return lay.Curves[0].X2 - lay.Curves[0].X1
	}
	room := DefaultSpacings().TieRoom
	if got := width(true, room); got < room-0.01 {
		t.Errorf("a tie between two sixteenths is %.2f long, want at least %.2f", got, room)
	}
	if long, short := width(true, 3), width(true, room); long <= short {
		t.Errorf("asked for three spaces the tie is %.2f, and %.2f before", long, short)
	}
}

// A rolled-chord sign left on a rest is not drawn, and is not the end of
// the drawing either: the engraver measured the rest as a chord and fell
// over, and the score could not be shown again.
func TestAnArpeggioOnARestDrawsNothing(t *testing.T) {
	s := model.NewScore()
	rest := &model.Rest{Dur: model.Duration{Num: 1, Den: 2}}
	rest.Arpeggio = &model.Arpeggio{}
	one := &model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 5}, Dur: model.Duration{Num: 1, Den: 2}}
	one.Arpeggio = &model.Arpeggio{}
	s.Parts[0].Measures[0].Voices[0].Elements = []model.Element{rest, one}
	if lay := Engrave(s, DefaultOptions()); lay == nil || len(lay.Hits) == 0 {
		t.Fatal("nothing was drawn")
	}
}

// A slur that falls steeply is as round as a level one.
//
// Reported from the Allegro of Altès's tenth solo: accented triplets
// falling from the A above the staff to the E at its foot wore slurs that
// read as strokes drawn down through the figure, hooked at the top. The
// curve was raised straight up by what a level slur of its width would
// rise, and across the line between its ends — the way a reader sees a
// slur bow — that was hardly anything; LilyPond's is an even arc.
func TestASteepSlurBowsLikeALevelOne(t *testing.T) {
	// bow is how far a slur over three accented notes bows from the line
	// between its ends, for its length.
	bow := func(pitches []model.Pitch, den int) float64 {
		s := model.NewScore()
		m := s.Parts[0].Measures[0]
		for _, p := range pitches {
			n := &model.Note{Pitch: p, Dur: model.Duration{Num: 1, Den: den}}
			n.Marks.Articulations = []model.Articulation{model.Accent}
			m.Voices[0].Elements = append(m.Voices[0].Elements, n)
		}
		els := m.Voices[0].Elements
		els[0].(*model.Note).Marks.SlurStart = 1
		els[len(els)-1].(*model.Note).Marks.SlurStop = 1
		c := theSlur(t, Engrave(s, DefaultOptions()))
		dx, dy := c.X2-c.X1, c.Y2-c.Y1
		length := math.Hypot(dx, dy)
		// The control point's distance from the chord; the curve bows
		// half of it.
		across := math.Abs((c.CX-c.X1)*dy-(c.CY-c.Y1)*dx) / length
		return across / 2 / length
	}
	a5 := model.Pitch{Step: model.StepA, Octave: 5}
	falling := bow([]model.Pitch{a5, {Step: model.StepG, Octave: 4}, {Step: model.StepE, Octave: 4}}, 8)
	// Quarters, so the level slur is a little longer than the falling one
	// and, rising less than in proportion, a little flatter for its length.
	level := bow([]model.Pitch{a5, a5, a5}, 4)
	if falling < 0.9*level {
		t.Errorf("a slur falling an octave and a half bows %.3f of its length "+
			"from the line between its ends, a level one %.3f", falling, level)
	}
}
