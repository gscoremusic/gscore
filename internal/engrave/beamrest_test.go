/*
 * beamrest_test.go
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

/*
 * A rest under a beam.
 *
 * Reported from a score whose syncopated beats are written whole: a
 * sixteenth, a sixteenth rest and two more sixteenths under one pair of
 * beams, and a figure that ends on two rests with the beams drawn out over
 * them. A rest broke every beam, whatever had been asked.
 */

var sixteenth = model.Duration{Num: 1, Den: 16}

// beamedNote is a note with its place under a beam said by hand.
func beamedNote(s model.Step, oct int, d model.Duration, b model.Beam) *model.Note {
	n := &model.Note{Pitch: pitch(s, oct), Dur: d}
	n.Beam = b
	return n
}

// beamedRest is the same for a rest.
func beamedRest(d model.Duration, b model.Beam) *model.Rest {
	r := &model.Rest{Dur: d}
	r.Beam = b
	return r
}

// oneBar is a bar of four-four that opens with the figure and is silent for
// what is left of it.
func oneBar(figure ...model.Element) *model.Score {
	left := model.Duration{Num: 1, Den: 1}
	for _, el := range figure {
		left = left.Sub(el.Duration())
	}
	els := append([]model.Element{}, figure...)
	for _, d := range []model.Duration{{Num: 1, Den: 2}, {Num: 1, Den: 4}, {Num: 1, Den: 8}, sixteenth} {
		for left.Cmp(d) >= 0 {
			els = append(els, &model.Rest{Dur: d})
			left = left.Sub(d)
		}
	}
	return &model.Score{
		Tempo: model.Tempo{BPM: 60, Unit: model.Duration{Num: 1, Den: 4}},
		Parts: []*model.Part{{
			Clef: model.Treble,
			Time: model.TimeSignature{Beats: 4, BeatValue: 4},
			Measures: []*model.Measure{{
				Voices:       []*model.Voice{{Elements: els}},
				RightBarline: model.BarFinal,
			}},
		}},
	}
}

// beamSpan is how far a beam reaches, left to right and top to bottom.
func beamSpan(q Quad) (left, right, top, bottom float64) {
	left, right, top, bottom = q.X[0], q.X[0], q.Y[0], q.Y[0]
	for i := range q.X {
		left, right = math.Min(left, q.X[i]), math.Max(right, q.X[i])
		top, bottom = math.Min(top, q.Y[i]), math.Max(bottom, q.Y[i])
	}
	return left, right, top, bottom
}

// restInks is the rests of a named value as they were drawn, in order: the
// edges of each one's ink.
func restInks(t *testing.T, lay *Layout, v model.NoteValue) (out [][4]float64) {
	t.Helper()
	name := smufl.RestGlyph(v)
	box, ok := smufl.BBox(name)
	if !ok {
		t.Fatalf("the font has no box for %s", name)
	}
	for _, g := range lay.Glyphs {
		if g.Name == name {
			out = append(out, [4]float64{g.X, g.X + smufl.Advance(name), g.Y - box.Top, g.Y - box.Bottom})
		}
	}
	return out
}

func TestARestBeamedByHandIsUnderTheBeam(t *testing.T) {
	lay := Engrave(oneBar(
		beamedNote(model.StepG, 4, sixteenth, model.BeamStart),
		beamedRest(sixteenth, model.BeamContinue),
		beamedNote(model.StepG, 4, sixteenth, model.BeamContinue),
		beamedNote(model.StepG, 4, sixteenth, model.BeamStop),
	), DefaultOptions())

	if n := flagCount(lay); n != 0 {
		t.Errorf("%d flags, want none: the three sixteenths are on one beam", n)
	}
	rests := restInks(t, lay, model.Sixteenth)
	if len(rests) == 0 {
		t.Fatal("the rest is not drawn")
	}
	rest := rests[0]
	// Both beams, and both of them over the rest: it is a sixteenth, and
	// counts as the note it stands in for.
	if len(lay.Quads) != 2 {
		t.Fatalf("%d beams, want two", len(lay.Quads))
	}
	for i, q := range lay.Quads {
		left, right, _, bottom := beamSpan(q)
		if left > rest[0] || right < rest[1] {
			t.Errorf("beam %d runs %.2f to %.2f, and the rest is at %.2f to %.2f: not over it",
				i, left, right, rest[0], rest[1])
		}
		if bottom > rest[2] {
			t.Errorf("beam %d reaches down to %.2f, through the rest, whose top is %.2f", i, bottom, rest[2])
		}
	}
	// And a stem of its own, from the beam down towards the top of the
	// rest's stroke, which is at the right of it.
	var own []Line
	for _, l := range stems(lay) {
		if l.X1 > rest[0] && l.X1 <= rest[1] {
			own = append(own, l)
		}
	}
	if len(own) != 1 {
		t.Fatalf("%d stems over the rest, want one", len(own))
	}
	if own[0].X1 < rest[1]-0.2 {
		t.Errorf("the rest's stem is at %.2f, want it at the top of the stroke, by %.2f", own[0].X1, rest[1])
	}
	_, _, _, beam := beamSpan(lay.Quads[0])
	high, low := math.Min(own[0].Y1, own[0].Y2), math.Max(own[0].Y1, own[0].Y2)
	if high > beam {
		t.Errorf("the rest's stem begins at %.2f, below the beam at %.2f", high, beam)
	}
	// Stopped a little short of it: near, and not touching.
	if gap := rest[2] - low; gap < 0.1 || gap > 0.5 {
		t.Errorf("the rest's stem ends %.2f short of the rest, want a little air and no more", gap)
	}
}

// Nothing about a rest nobody beamed has changed: it breaks the group.
func TestARestLeftToTheEngraverStillBreaksTheBeam(t *testing.T) {
	lay := Engrave(oneBar(
		beamedNote(model.StepG, 4, sixteenth, model.BeamStart),
		&model.Rest{Dur: sixteenth},
		beamedNote(model.StepG, 4, sixteenth, model.BeamContinue),
		beamedNote(model.StepG, 4, sixteenth, model.BeamStop),
	), DefaultOptions())
	if n := flagCount(lay); n != 1 {
		t.Errorf("%d flags, want one: the note before the rest stands alone", n)
	}
}

// Nor has a rest too long to have a flag: there is no beam it could be under.
func TestAQuarterRestIsNotBeamed(t *testing.T) {
	eighth := model.Duration{Num: 1, Den: 8}
	lay := Engrave(oneBar(
		beamedNote(model.StepG, 4, eighth, model.BeamStart),
		beamedRest(model.Duration{Num: 1, Den: 4}, model.BeamContinue),
		beamedNote(model.StepG, 4, eighth, model.BeamStop),
	), DefaultOptions())
	if n := flagCount(lay); n != 2 {
		t.Errorf("%d flags, want two: a quarter rest is between the eighths", n)
	}
	if len(lay.Quads) != 0 {
		t.Errorf("%d beams, want none", len(lay.Quads))
	}
}

// A beam that ends on a rest ends on the rest's stem: under the rest, that is
// at the foot of its stroke.
func TestABeamIsDrawnOutOverTheRestsItEndsOn(t *testing.T) {
	lay := Engrave(oneBar(
		beamedNote(model.StepE, 5, sixteenth, model.BeamStart),
		beamedNote(model.StepE, 5, sixteenth, model.BeamContinue),
		beamedRest(sixteenth, model.BeamContinue),
		beamedRest(sixteenth, model.BeamStop),
	), DefaultOptions())
	rests := restInks(t, lay, model.Sixteenth)
	if len(rests) < 2 {
		t.Fatalf("%d sixteenth rests drawn, want the two under the beam", len(rests))
	}
	if len(lay.Quads) != 2 {
		t.Fatalf("%d beams, want two", len(lay.Quads))
	}
	for i, q := range lay.Quads {
		_, right, top, _ := beamSpan(q)
		if right < rests[1][0]+0.2 || right > rests[1][1] {
			t.Errorf("beam %d stops at %.2f, want it at the foot of the last rest, which is at %.2f to %.2f",
				i, right, rests[1][0], rests[1][1])
		}
		// Stems down from the top space: the beam is under the rests.
		if top < rests[1][3] {
			t.Errorf("beam %d reaches up to %.2f, through the rest, whose foot is %.2f", i, top, rests[1][3])
		}
	}
}

func TestABeamIsDrawnFromTheRestItBeginsOn(t *testing.T) {
	lay := Engrave(oneBar(
		beamedRest(sixteenth, model.BeamStart),
		beamedNote(model.StepG, 4, sixteenth, model.BeamContinue),
		beamedNote(model.StepG, 4, sixteenth, model.BeamContinue),
		beamedNote(model.StepG, 4, sixteenth, model.BeamStop),
	), DefaultOptions())
	rests := restInks(t, lay, model.Sixteenth)
	if len(rests) == 0 || len(lay.Quads) != 2 {
		t.Fatalf("%d rests and %d beams, want a rest and two beams", len(rests), len(lay.Quads))
	}
	for i, q := range lay.Quads {
		// Over the rest, at the top of its stroke.
		if left, _, _, _ := beamSpan(q); left < rests[0][1]-0.3 || left > rests[0][1] {
			t.Errorf("beam %d begins at %.2f, want it at the top of the rest's stroke, by %.2f", i, left, rests[0][1])
		}
	}
	if n := flagCount(lay); n != 0 {
		t.Errorf("%d flags, want none", n)
	}
}

// The stems are made longer where the beam would otherwise go through the
// rest: two low notes, whose beam would lie on the middle line, where the
// rest is.
func TestTheBeamStandsClearOfTheRestUnderIt(t *testing.T) {
	eighth := model.Duration{Num: 1, Den: 8}
	lay := Engrave(oneBar(
		beamedNote(model.StepC, 4, sixteenth, model.BeamStart),
		beamedRest(eighth, model.BeamContinue),
		beamedNote(model.StepC, 4, sixteenth, model.BeamStop),
	), DefaultOptions())
	rests := restInks(t, lay, model.Eighth)
	if len(rests) == 0 {
		t.Fatal("the rest is not drawn")
	}
	rest := rests[0]
	across := 0
	for _, q := range lay.Quads {
		left, right, _, bottom := beamSpan(q)
		if right < rest[0] || left > rest[1] {
			continue
		}
		// Whatever reaches over the rest at all, the stubs included.
		if bottom > rest[2]-0.1 {
			t.Errorf("a beam reaches down to %.2f over a rest whose top is %.2f", bottom, rest[2])
		}
		if left <= rest[0] && right >= rest[1] {
			across++
		}
	}
	// The first beam alone crosses an eighth rest. The second is a stub on
	// each sixteenth, pointing in at the rest.
	if across != 1 {
		t.Errorf("%d beams across the eighth rest, want one", across)
	}
	if len(lay.Quads) != 3 {
		t.Errorf("%d beams, want three: one over all of it and a stub on each sixteenth", len(lay.Quads))
	}
}

// A beam held over the barline can be taken up by a rest, as by a note, and
// let out from one: the last rest of a bar beamed to the notes that open the
// next.
func TestABeamOverTheBarlineCanPassOverARest(t *testing.T) {
	d := func(n, den int) model.Duration { return model.Duration{Num: n, Den: den} }
	for _, c := range []struct {
		what          string
		first, second []model.Element
	}{
		{"a rest at the head of the next bar",
			[]model.Element{
				&model.Note{Pitch: pitch(model.StepG, 4), Dur: d(3, 4)},
				&model.Rest{Dur: d(1, 8)},
				beamedNote(model.StepA, 4, d(1, 8), model.BeamStart),
			},
			[]model.Element{
				beamedRest(d(1, 8), model.BeamContinue),
				beamedNote(model.StepA, 4, d(1, 8), model.BeamStop),
				&model.Rest{Dur: d(3, 4)},
			}},
		{"a rest at the end of the bar before",
			[]model.Element{
				&model.Note{Pitch: pitch(model.StepG, 4), Dur: d(7, 8)},
				beamedRest(d(1, 8), model.BeamStart),
			},
			[]model.Element{
				beamedNote(model.StepD, 4, d(1, 8), model.BeamContinue),
				beamedNote(model.StepB, 3, d(1, 8), model.BeamStop),
				&model.Rest{Dur: d(3, 4)},
			}},
	} {
		score := &model.Score{
			Tempo: model.Tempo{BPM: 60, Unit: d(1, 4)},
			Parts: []*model.Part{{
				Clef: model.Treble,
				Time: model.TimeSignature{Beats: 4, BeatValue: 4},
				Measures: []*model.Measure{
					{Voices: []*model.Voice{{Elements: c.first}}, RightBarline: model.BarSingle},
					{Voices: []*model.Voice{{Elements: c.second}}, RightBarline: model.BarFinal},
				},
			}},
		}
		for _, mode := range []Mode{Paginated, Strip} {
			opt := DefaultOptions()
			opt.Mode = mode
			lay := Engrave(score, opt)
			if n := flagCount(lay); n != 0 {
				t.Errorf("%s, mode %v: %d flags, want none: it is all one beam", c.what, mode, n)
			}
			if len(lay.Quads) != 1 {
				t.Fatalf("%s, mode %v: %d beams, want one, over the barline and the rest", c.what, mode, len(lay.Quads))
			}
			bar := -1.0
			for _, b := range lay.Barlines {
				if b.Measure == 0 {
					bar = b.X
				}
			}
			if left, right, _, _ := beamSpan(lay.Quads[0]); left > bar || right < bar {
				t.Errorf("%s, mode %v: the beam runs %.2f to %.2f and the barline is at %.2f: not over it",
					c.what, mode, left, right, bar)
			}
		}
	}
}

// What the page shows is what a file is told: the rest is in the group.
func TestBeamGroupsNameTheRestUnderABeam(t *testing.T) {
	score := oneBar(
		beamedNote(model.StepG, 4, sixteenth, model.BeamStart),
		beamedRest(sixteenth, model.BeamContinue),
		beamedNote(model.StepG, 4, sixteenth, model.BeamContinue),
		beamedNote(model.StepG, 4, sixteenth, model.BeamStop),
	)
	part := score.Parts[0]
	got := BeamGroups(part.Measures[0].Voices[0], part.Time)
	if len(got) != 1 || len(got[0]) != 4 || got[0][1] != 1 {
		t.Errorf("groups %v, want one of the first four elements", got)
	}
}
