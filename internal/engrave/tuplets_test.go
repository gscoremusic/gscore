/*
 * tuplets_test.go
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

// A tuplet is written as a figure, and bracketed where the beam does not
// already say where the group begins and ends.
//
// Without the figure a triplet is three notes that do not add up. Without the
// bracket, a group too long to beam — three quarter notes in the time of two
// — has a figure floating over it saying three of what, from where to where.
// A group that is beamed needs no bracket and conventionally does not get
// one: the beam draws the line and marks both ends already.

// tupletBar is one bar holding a group of n notes of a value, marked as a
// tuplet, with the rest of the bar left empty.
func tupletBar(n int, dur model.Duration, actual, normal int) *model.Score {
	var els []model.Element
	for i := 0; i < n; i++ {
		note := &model.Note{
			Pitch: model.Pitch{Step: model.StepG, Octave: 4}, Dur: dur,
		}
		note.Tuplet = &model.Tuplet{
			Actual: actual, Normal: normal,
			Start: i == 0, Stop: i == n-1,
		}
		els = append(els, note)
	}
	return &model.Score{
		Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}},
		Parts: []*model.Part{{
			Clef: model.Treble,
			Time: model.TimeSignature{Beats: 4, BeatValue: 4},
			Measures: []*model.Measure{{
				Voices:       []*model.Voice{{Elements: els}},
				RightBarline: model.BarSingle,
			}},
		}},
	}
}

// horizontals are the level lines drawn, which is where a bracket shows up.
func horizontals(lay *Layout) []Line {
	var out []Line
	for _, l := range lay.Lines {
		if math.Abs(l.Y1-l.Y2) < 0.01 && math.Abs(l.X1-l.X2) > 0.01 {
			out = append(out, l)
		}
	}
	return out
}

// bracketLines are the horizontals that sit outside the staff, which the
// staff's own lines and a beam never are.
func bracketLines(lay *Layout, numberY float64) []Line {
	var out []Line
	for _, l := range horizontals(lay) {
		if math.Abs(l.Y1-numberY) < 1.2 {
			out = append(out, l)
		}
	}
	return out
}

func TestAnUnbeamedTupletIsBracketed(t *testing.T) {
	// Three quarter notes in the time of two: too long to beam, so the
	// bracket is the only thing that says where the group is.
	lay := Engrave(tupletBar(3, model.Duration{Num: 1, Den: 6}, 3, 2), DefaultOptions())

	nums := textsAt(lay, "3")
	if len(nums) != 1 {
		t.Fatalf("the figure was drawn %d times, want once", len(nums))
	}
	lines := bracketLines(lay, nums[0].Y)
	if len(lines) < 2 {
		t.Fatalf("the group is not bracketed: %d lines on the figure's own "+
			"level", len(lines))
	}
	// The bracket leaves a gap for the figure rather than being drawn
	// through it.
	for _, l := range lines {
		x0, x1 := math.Min(l.X1, l.X2), math.Max(l.X1, l.X2)
		if x0 < nums[0].X-0.1 && x1 > nums[0].X+0.1 {
			t.Errorf("a bracket line runs from %.2f to %.2f, straight through "+
				"the figure at %.2f", x0, x1, nums[0].X)
		}
	}
	// And it has a hook at each end, turning in towards the notes: two
	// verticals at the group's ends, on the figure's level.
	hooks := 0
	for _, l := range lay.Lines {
		if math.Abs(l.X1-l.X2) < 0.01 && math.Abs(l.Y1-nums[0].Y) < 1.5 {
			hooks++
		}
	}
	if hooks < 2 {
		t.Errorf("the bracket has %d hooks, want one at each end", hooks)
	}
}

// A beamed group is left alone: the beam says it, and a bracket over it is
// the same statement twice.
func TestABeamedTupletIsNotBracketed(t *testing.T) {
	// Three eighths in the time of two, which the engraver beams.
	lay := Engrave(tupletBar(3, model.Duration{Num: 1, Den: 12}, 3, 2), DefaultOptions())

	nums := textsAt(lay, "3")
	if len(nums) != 1 {
		t.Fatalf("the figure was drawn %d times", len(nums))
	}
	if lines := bracketLines(lay, nums[0].Y); len(lines) != 0 {
		t.Errorf("a beamed triplet was bracketed as well: %d lines on the "+
			"figure's level", len(lines))
	}
}

// The figure says how many, for any size of group.
func TestTheFigureIsTheNumberOfNotes(t *testing.T) {
	for _, c := range []struct {
		n, actual, normal int
		dur               model.Duration
		want              string
	}{
		{5, 5, 4, model.Duration{Num: 1, Den: 20}, "5"},
		{6, 6, 4, model.Duration{Num: 1, Den: 24}, "6"},
		{7, 7, 4, model.Duration{Num: 1, Den: 28}, "7"},
	} {
		lay := Engrave(tupletBar(c.n, c.dur, c.actual, c.normal), DefaultOptions())
		if n := len(textsAt(lay, c.want)); n != 1 {
			t.Errorf("a group of %d is written %q %d times, want once",
				c.n, c.want, n)
		}
	}
}

/* ---------- the figure is something to point at ---------- */

// The figure belongs to the whole run and to no one note of it, so nothing
// in the music can be clicked to reach it. The engraver is the only thing
// that knows where it went, so it says.
func TestTheTupletFigureIsReportedAsSomethingToClick(t *testing.T) {
	score := model.NewScore()
	v := score.Parts[0].Measures[0].Voices[0]
	for i := 0; i < 3; i++ {
		n := &model.Note{
			Pitch: model.Pitch{Step: model.StepG, Octave: 4},
			Dur:   model.Duration{Num: 1, Den: 12},
		}
		n.Marks.Tuplet = &model.Tuplet{
			Actual: 3, Normal: 2, Start: i == 0, Stop: i == 2,
		}
		v.Elements = append(v.Elements, n)
	}

	lay := Engrave(score, DefaultOptions())
	if len(lay.Tuplets) != 1 {
		t.Fatalf("the layout reports %d figures, want 1", len(lay.Tuplets))
	}
	box := lay.Tuplets[0]
	if box.Figure != 3 {
		t.Errorf("the figure is %d, want 3", box.Figure)
	}
	if box.Width <= 0 || box.Height <= 0 {
		t.Errorf("the box is %v by %v", box.Width, box.Height)
	}
	// The numbers the engraver gives elements, which the editor uses to
	// find them again — counted from one, as every other Ref here is.
	if box.From != 1 || box.To != 3 {
		t.Errorf("it names notes %d to %d, want 1 to 3", box.From, box.To)
	}
}

// Over a beamed group the figure is all that is drawn, and the notes are
// directly under it: a box as wide as the group would swallow every click
// meant for one of them.
func TestTheFigureOverABeamedGroupIsNotAsWideAsTheGroup(t *testing.T) {
	score := model.NewScore()
	v := score.Parts[0].Measures[0].Voices[0]
	for i := 0; i < 3; i++ {
		n := &model.Note{
			Pitch: model.Pitch{Step: model.StepG, Octave: 4},
			Dur:   model.Duration{Num: 1, Den: 12},
		}
		n.Marks.Tuplet = &model.Tuplet{
			Actual: 3, Normal: 2, Start: i == 0, Stop: i == 2,
		}
		v.Elements = append(v.Elements, n)
	}

	lay := Engrave(score, DefaultOptions())
	box := lay.Tuplets[0]
	if box.Bracketed {
		t.Fatal("a beamed group of three eighths was given a bracket")
	}
	// The run of three eighths is several staff spaces wide; the figure is
	// one character.
	if box.Width > 3 {
		t.Errorf("the figure's box is %v spaces wide, which is the group "+
			"rather than the number", box.Width)
	}
}

// The figure goes outside the beam, not on it.
//
// Its height was worked out from the highest notehead and a stem's length,
// which is where the beam is for an ordinary group and nowhere near it for
// a wide one: a beam is drawn through the ends of the outermost stems, so a
// run climbing two octaves has it a long way from the notes at one end. The
// 17 over the opening run of the Rhapsody came out on top of its own beam.
func TestTheFigureClearsTheBeamOfAWideRun(t *testing.T) {
	score := model.NewScore()
	v := score.Parts[0].Measures[0].Voices[0]
	// Seventeen thirty-seconds climbing two octaves, beamed as one group:
	// seventeen in the time of eight, so each sounds for an eight-
	// seventeenth of a thirty-second. (Written as 1/48 — a thirty-second
	// of a triplet, not of a 17:8 — the notes had no written value, were
	// never beamed, and the test passed over an unbeamed run.)
	for i := 0; i < 17; i++ {
		n := &model.Note{
			Pitch: model.PitchFromDiatonicIndex(-7 + i),
			Dur:   model.Duration{Num: 1, Den: 68},
		}
		n.Marks.Tuplet = &model.Tuplet{
			Actual: 17, Normal: 8, Start: i == 0, Stop: i == 16,
		}
		v.Elements = append(v.Elements, n)
	}

	lay := Engrave(score, DefaultOptions())
	figureClearsBeams(t, lay, "17")
}

// figureClearsBeams fails the test unless the figure written over a group
// of stems-up notes sits above every beam that passes under it.
//
// The beams are the parallelograms in the layout — a beam is a quad, not a
// line, so that its ends finish flush with the stems. An earlier version of
// this looked for thick lines and, finding none, passed whatever was drawn.
func figureClearsBeams(t *testing.T, lay *Layout, s string) {
	t.Helper()
	var figure *Text
	for i := range lay.Texts {
		if lay.Texts[i].S == s {
			figure = &lay.Texts[i]
		}
	}
	if figure == nil {
		t.Fatal("no figure was written over the group")
	}
	if len(lay.Quads) == 0 {
		t.Fatal("the group was not beamed, so this tests nothing")
	}
	for _, q := range lay.Quads {
		top, ok := beamTopAt(q, figure.X)
		if !ok {
			continue // not under the figure
		}
		if figure.Y > top {
			t.Errorf("the figure's baseline is at %.2f, which is %.2f into "+
				"a beam whose top edge is %.2f", figure.Y, figure.Y-top, top)
			return
		}
	}
}

// beamTopAt is the top edge of a beam at an x along it, read off its
// corners: the upper corner at each end, and a straight line between.
func beamTopAt(q Quad, x float64) (float64, bool) {
	x0, x1 := math.Inf(1), math.Inf(-1)
	for _, v := range q.X {
		x0, x1 = math.Min(x0, v), math.Max(x1, v)
	}
	if x < x0 || x > x1 || x1 == x0 {
		return 0, false
	}
	left, right := math.Inf(1), math.Inf(1)
	for i := range q.X {
		if q.X[i] == x0 {
			left = math.Min(left, q.Y[i])
		}
		if q.X[i] == x1 {
			right = math.Min(right, q.Y[i])
		}
	}
	return left + (right-left)*(x-x0)/(x1-x0), true
}

// And of the beam of a group it does not begin.
//
// A beat of an eighth and then four thirty-seconds in the time of three is
// beamed as one group, and the quadruplet starts at its second note. The
// beam was recorded by the group's first note and looked up by the
// tuplet's, so the figure never found it and was written where a plain
// stem's length would put it — which, under three beams, is inside them.
// Reported as "I cannot see the number (I can select it)".
func TestTheFigureClearsTheBeamOfAGroupItDoesNotBegin(t *testing.T) {
	score := model.NewScore()
	v := score.Parts[0].Measures[0].Voices[0]
	v.Elements = append(v.Elements, &model.Note{
		Pitch: model.Pitch{Step: model.StepA, Octave: 4},
		Dur:   model.Duration{Num: 1, Den: 8},
	})
	steps := []model.Step{model.StepF, model.StepC, model.StepE, model.StepC}
	for i, st := range steps {
		n := &model.Note{
			Pitch: model.Pitch{Step: st, Octave: 4},
			Dur:   model.Duration{Num: 3, Den: 128}, // a 32nd, four to three
		}
		n.Marks.Tuplet = &model.Tuplet{
			Actual: 4, Normal: 3, Start: i == 0, Stop: i == 3,
		}
		v.Elements = append(v.Elements, n)
	}

	lay := Engrave(score, DefaultOptions())
	figureClearsBeams(t, lay, "4")
}

// Two voices playing triplets together each get their own figure, on their
// own side: the upper voice's over its beam, the lower voice's under.
//
// Read as one run of items, a start from one voice and a stop from the
// other were taken for a group: homr's reading of Ellington's Black Beauty
// opens with a chord triplet over a melody triplet, and came out with two
// figures over the chords, one bracketed, and nothing under the melody.
func TestTwoVoicesTripletsTogetherKeepTheirOwnFigures(t *testing.T) {
	triplet := func(step model.Step, octave int, stem model.Stem) []model.Element {
		var els []model.Element
		for i := 0; i < 3; i++ {
			n := &model.Note{
				Pitch: model.Pitch{Step: step, Octave: octave},
				Dur:   model.Duration{Num: 1, Den: 12},
			}
			n.Tuplet = &model.Tuplet{Actual: 3, Normal: 2, Start: i == 0, Stop: i == 2}
			n.Marks.Stem = stem
			els = append(els, n)
		}
		return els
	}
	rest := func() model.Element {
		return &model.Rest{Dur: model.Duration{Num: 3, Den: 4}}
	}
	s := &model.Score{
		Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}},
		Parts: []*model.Part{{
			Clef: model.Treble,
			Time: model.TimeSignature{Beats: 4, BeatValue: 4},
			Measures: []*model.Measure{{
				Voices: []*model.Voice{
					{Elements: append(triplet(model.StepD, 5, model.StemUp), rest())},
					{Elements: append(triplet(model.StepF, 4, model.StemDown), rest())},
				},
				RightBarline: model.BarSingle,
			}},
		}},
	}
	lay := Engrave(s, DefaultOptions())
	nums := textsAt(lay, "3")
	if len(nums) != 2 {
		t.Fatalf("the figure was drawn %d times, want once a voice", len(nums))
	}
	// Both groups are beamed, so neither is bracketed.
	for _, tp := range lay.Tuplets {
		if tp.Bracketed {
			t.Errorf("a beamed triplet was bracketed: %+v", tp)
		}
	}
	// One figure above the staff, one below it.
	top, bottom := math.Min(nums[0].Y, nums[1].Y), math.Max(nums[0].Y, nums[1].Y)
	staffTop := lay.Systems[0].Staff
	staffBottom := staffTop + 4
	if top >= staffTop || bottom <= staffBottom {
		t.Errorf("the figures are at %.2f and %.2f; the staff runs %.2f to %.2f, and one "+
			"should be on each side", top, bottom, staffTop, staffBottom)
	}
}

// The figure clears the stems as they are drawn, not as long as a stem would
// be: a note on ledger lines has its stem carried on to the middle line.
//
// Bar 36 of Altès's tenth solo opens with a triplet of two high notes on the
// flute, an F and an E flat over the staff, an eighth and then a quarter,
// stemmed down and so not beamed. The 3 was put a stem's length under the
// noteheads, which for those two is halfway down their stems: it came out
// through the eighth's flag, with the bracket ruled across both stems.
func TestTheFigureClearsTheStemsOfHighNotes(t *testing.T) {
	score := model.NewScore()
	v := score.Parts[0].Measures[0].Voices[0]
	for i, n := range []*model.Note{
		{Pitch: model.Pitch{Step: model.StepF, Octave: 6}, Dur: model.Duration{Num: 1, Den: 12}},
		{Pitch: model.Pitch{Step: model.StepE, Octave: 6, Alter: -1}, Dur: model.Duration{Num: 1, Den: 6}},
	} {
		n.Marks.Tuplet = &model.Tuplet{Actual: 3, Normal: 2, Start: i == 0, Stop: i == 1}
		v.Elements = append(v.Elements, n)
	}

	lay := Engrave(score, DefaultOptions())
	nums := textsAt(lay, "3")
	if len(nums) != 1 {
		t.Fatalf("the figure was drawn %d times, want once", len(nums))
	}
	// The stems reach the middle line, so the bracket — on the middle of
	// the figure — and the top of the figure are under it.
	middle := lay.Systems[0].Staff + 2
	if top := nums[0].Y - tupletNumberSize*0.7; top <= middle {
		t.Errorf("the top of the figure is at %.2f, above the middle line at %.2f "+
			"where the stems end", top, middle)
	}
	if len(lay.Tuplets) != 1 || !lay.Tuplets[0].Bracketed {
		t.Fatalf("the group is not reported as bracketed: %+v", lay.Tuplets)
	}
	// The bracket's own lines, on the figure's middle: a staff line can be
	// within a space of it and is not one of them.
	ly, found := nums[0].Y-tupletNumberSize*0.35, 0
	for _, l := range horizontals(lay) {
		if math.Abs(l.Y1-ly) < 0.01 {
			found++
		}
	}
	if found < 2 {
		t.Errorf("found %d bracket lines on the figure's middle, want two", found)
	}
	if ly <= middle {
		t.Errorf("the bracket is ruled at %.2f, across the stems that end at %.2f", ly, middle)
	}
}
