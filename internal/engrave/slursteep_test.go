/*
 * slursteep_test.go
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

// A slur from a low note leaping an octave to the next climbs over that
// note's accidental, and does not go through it. The Altès solo, bar 31:
// a phrase starting on a low D sharp, then the D sharp above. The end could
// not rise far enough off its note to clear the sharp, and the curve as it
// was drawn ran through it; it is the climb that clears it. See
// clearAsDrawn.
//
// The bar is written twice on systems 46 spaces wide, so that the first
// system holds it alone and is filled out, which spreads it as it is in the
// score: two spaces from the D sharp to the next note's sharp. Packed any
// closer, the sharp is in the slur's own column and the end has to clear it
// (see slurShoulder), which it can only do so far.
const (
	bars31      = 2
	lineWidth31 = 46.0
)

func TestASlurClimbsOverTheNextNotesAccidental(t *testing.T) {
	third := model.Duration{Num: 1, Den: 12}
	triplet := func(i int) *model.Tuplet {
		return &model.Tuplet{Actual: 3, Normal: 2, Start: i%3 == 0, Stop: i%3 == 2}
	}
	// The bar as the file has it: a triplet of D sharp and the D sharp
	// above held over, then two triplets climbing to A.
	type n struct {
		step  model.Step
		oct   int
		alter int
		dur   model.Duration
	}
	bar := []n{
		{model.StepD, 5, 1, third}, {model.StepD, 6, 1, model.Duration{Num: 1, Den: 6}},
		{model.StepD, 6, 1, third}, {model.StepE, 6, 0, third}, {model.StepE, 6, 1, third},
		{model.StepF, 6, 1, third}, {model.StepG, 6, 0, third}, {model.StepA, 6, 0, third},
	}
	barOf := func() []model.Element {
		var els []model.Element
		pos := 0
		for _, b := range bar {
			note := &model.Note{Pitch: model.Pitch{Step: b.step, Octave: b.oct, Alter: b.alter}, Dur: b.dur}
			if b.dur.Den == 6 {
				pos++ // the triplet's quarter takes two of its places
			}
			note.Tuplet = triplet(pos)
			pos++
			els = append(els, note)
		}
		els[0].(*model.Note).SlurStart = 1
		els[1].(*model.Note).TieStart = true
		els[2].(*model.Note).TieStop = true
		els[7].(*model.Note).SlurStop = 1
		return els
	}
	var bars []*model.Measure
	for i := 0; i < bars31; i++ {
		bars = append(bars, &model.Measure{Voices: []*model.Voice{{Elements: barOf()}}})
	}
	bars[len(bars)-1].RightBarline = model.BarFinal
	s := &model.Score{
		Tempo: model.Tempo{BPM: 114, Unit: model.Duration{Num: 1, Den: 4}},
		Parts: []*model.Part{{
			Clef:     model.Treble,
			Key:      model.KeySignature{Fifths: -3},
			Time:     model.TimeSignature{Beats: 3, BeatValue: 4},
			Measures: bars,
		}},
	}
	s.SpellAccidentals()
	opt := DefaultOptions()
	opt.LineWidth = lineWidth31
	lay := Engrave(s, opt)
	// The first bar's slur: the first curve longer than a tie.
	var slur Curve
	for _, c := range lay.Curves {
		if c.X2-c.X1 > 8 {
			slur = c
			break
		}
	}
	if slur.X2 == 0 {
		t.Fatal("no slur was drawn")
	}
	checked := 0
	for _, g := range lay.Glyphs {
		if g.Name != "accidentalSharp" || g.X < slur.X1 || g.X > slur.X2 ||
			math.Abs(g.Y-slur.Y1) > 8 {
			continue
		}
		box, ok := smufl.BBox(g.Name)
		if !ok {
			t.Fatal("the font has no box for a sharp")
		}
		top := g.Y - box.Top
		x0, x1 := g.X, g.X+smufl.Advance(g.Name)
		// The curve's lowest over the sharp, sampled along it.
		low := math.Inf(-1)
		for i := 0; i <= 400; i++ {
			x, y := slur.At(float64(i) / 400)
			if x >= x0 && x <= x1 {
				low = math.Max(low, y)
			}
		}
		if math.IsInf(low, -1) {
			continue
		}
		checked++
		if low > top-0.2 {
			t.Errorf("the slur passes the sharp at x %.2f at %.2f; the sharp reaches up to %.2f",
				g.X, low, top)
		}
		break // the first sharp under the slur: the leap's
	}
	if checked == 0 {
		t.Fatal("no sharp was found under the slur")
	}
}
