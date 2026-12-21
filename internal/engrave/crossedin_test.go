/*
 * crossedin_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Notes written onto a staff from the one above it.
 *
 * The Altès Andantino holds a chord in the right hand's second voice,
 * written on the bass staff, while the left hand plays eighths on an E flat
 * under it. Each staff knew its own notes and not the other's: the left
 * hand beamed up through the chord, the right hand's dynamics went under
 * the chord, among the left hand's eighths, a note of the right hand was
 * pushed onto the barline to keep clear of the chord, and a fermata of the
 * left hand had the chord's stem through it.
 */

package engrave

import (
	"math"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// handed is a grand staff in 4/4 whose treble staff has its own line in
// the first voice and a second written onto the bass staff.
func handed(own, across, lower []model.Element) *model.Score {
	s := pianoWith(own, lower)
	s.Parts[0].Measures[0].Voices = append(s.Parts[0].Measures[0].Voices,
		&model.Voice{Elements: across})
	return s
}

// heldThird is a chord of E flat and G, a half note, written on the staff
// below, tied on or tied back as asked.
func heldThird(start, stop bool) *model.Chord {
	c := &model.Chord{Dur: model.Duration{Num: 1, Den: 2}, Notes: []*model.Note{
		{Pitch: model.Pitch{Step: model.StepE, Octave: 3, Alter: -1}},
		{Pitch: model.Pitch{Step: model.StepG, Octave: 3}},
	}}
	c.Cross = model.OnStaffBelow
	for _, n := range c.Notes {
		n.TieStart, n.TieStop = start, stop
	}
	return c
}

func lowEighths(n int) []model.Element {
	var out []model.Element
	for i := 0; i < n; i++ {
		out = append(out, eighth(model.StepE, 2))
	}
	return out
}

// beamSides is, for each beam drawn on the bass staff, whether it is over
// the noteheads it joins.
func beamSides(lay *Layout, lowerTop float64) []bool {
	var heads []Glyph
	for _, g := range lay.Glyphs {
		if strings.HasPrefix(g.Name, "notehead") && g.Y > lowerTop+4 {
			heads = append(heads, g)
		}
	}
	var out []bool
	for _, q := range lay.Quads {
		x := (q.X[0] + q.X[1]) / 2
		y := (q.Y[0] + q.Y[1] + q.Y[2] + q.Y[3]) / 4
		for _, h := range heads {
			if math.Abs(h.X-x) < 3 {
				out = append(out, y < h.Y)
				break
			}
		}
	}
	return out
}

func TestTheStaffBelowGivesWayToNotesWrittenOntoIt(t *testing.T) {
	lay := Engrave(handed(nil,
		[]model.Element{heldThird(false, false), &model.Rest{Dur: model.Duration{Num: 1, Den: 2}, Hidden: true}},
		lowEighths(8)), DefaultOptions())
	_, lower := staffTopsOf(t, lay)
	sides := beamSides(lay, lower)
	// Two, the eighths beamed by the half bar.
	if len(sides) != 2 {
		t.Fatalf("%d beams on the bass staff, want 2", len(sides))
	}
	// Under the eighths while the chord sounds over them, which is the
	// first half of the bar…
	if sides[0] {
		t.Error("the first beam is over its notes, up through the chord written onto the staff")
	}
	// …and over them again once it has stopped, as low notes beam alone.
	if !sides[1] {
		t.Error("the second beam is under its notes, with nothing written over them")
	}
}

func TestAStaffsDynamicsStayUnderItsOwnNotes(t *testing.T) {
	d := &model.Note{Pitch: model.Pitch{Step: model.StepD, Octave: 4, Alter: -1},
		Dur: model.Duration{Num: 1, Den: 2}}
	d.Dynamic = model.Piano
	d.TieStart = true
	d2 := &model.Note{Pitch: model.Pitch{Step: model.StepD, Octave: 4, Alter: -1},
		Dur: model.Duration{Num: 1, Den: 2}}
	d2.TieStop = true
	lay := Engrave(handed([]model.Element{d, d2},
		[]model.Element{heldThird(true, false), heldThird(false, true)},
		lowEighths(8)), DefaultOptions())
	upper, lower := staffTopsOf(t, lay)
	if len(lay.Dynamics) != 1 {
		t.Fatalf("%d dynamics, want 1", len(lay.Dynamics))
	}
	p := lay.Dynamics[0]
	if p.Y < upper+4 || p.Y+p.Height > lower {
		t.Errorf("the p is from %.2f to %.2f: want it between the treble staff, "+
			"which ends at %.2f, and the bass staff at %.2f, where the chord written "+
			"onto it is", p.Y, p.Y+p.Height, upper+4, lower)
	}
}

func TestANoteIsNotMovedAsideForOneOnAnotherStaff(t *testing.T) {
	quarter := model.Duration{Num: 1, Den: 4}
	d := &model.Note{Pitch: model.Pitch{Step: model.StepD, Octave: 4, Alter: -1}, Dur: quarter}
	d.Stem = model.StemUp
	c := heldThird(false, false)
	c.Dur = quarter
	c.Stem = model.StemUp
	rest := func() model.Element {
		return &model.Rest{Dur: model.Duration{Num: 3, Den: 4}, Hidden: true}
	}
	lay := Engrave(handed([]model.Element{d, rest()}, []model.Element{c, rest()}, nil), DefaultOptions())
	upper, _ := staffTopsOf(t, lay)
	var own, across float64
	for _, g := range lay.Glyphs {
		if !strings.HasPrefix(g.Name, "notehead") {
			continue
		}
		if g.Y < upper+6 {
			own = g.X
		} else {
			across = g.X
		}
	}
	if math.Abs(own-across) > 0.01 {
		t.Errorf("the D flat is at %.2f and the chord sounding with it at %.2f: "+
			"moved aside for a note on the other staff", own, across)
	}
}

func TestAMarkClearsANoteWrittenOntoItsStaff(t *testing.T) {
	half := model.Duration{Num: 1, Den: 2}
	e3 := &model.Note{Pitch: model.Pitch{Step: model.StepE, Octave: 3, Alter: -1}, Dur: half}
	e3.Cross = model.OnStaffBelow
	e3.Stem = model.StemUp
	e2 := &model.Note{Pitch: model.Pitch{Step: model.StepE, Octave: 2, Alter: -1}, Dur: half}
	e2.Stem = model.StemDown
	e2.AddArticulation(model.Fermata)
	rest := func() model.Element { return &model.Rest{Dur: half, Hidden: true} }
	lay := Engrave(handed(nil, []model.Element{e3, rest()}, []model.Element{e2, rest()}), DefaultOptions())
	_, lower := staffTopsOf(t, lay)
	var fermata *Glyph
	for i, g := range lay.Glyphs {
		if strings.HasPrefix(g.Name, "fermata") {
			fermata = &lay.Glyphs[i]
		}
	}
	if fermata == nil {
		t.Fatal("no fermata was drawn")
	}
	// The top of the stem going up from the E flat written onto the staff.
	tip := math.Inf(1)
	for _, l := range lay.Lines {
		if math.Abs(l.X1-l.X2) < 0.01 && math.Abs(l.X1-fermata.X-0.8) < 1.5 &&
			math.Max(l.Y1, l.Y2) > lower && math.Max(l.Y1, l.Y2) < lower+4 {
			tip = math.Min(tip, math.Min(l.Y1, l.Y2))
		}
	}
	if math.IsInf(tip, 1) {
		t.Fatal("no stem was found going up from the note written onto the bass staff")
	}
	if fermata.Y > tip {
		t.Errorf("the fermata stands on %.2f, below the top of the stem at %.2f "+
			"that runs up through it", fermata.Y, tip)
	}
}
