/*
 * staccato_rule_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A staccato is written by its notehead. Always: on a staff of one voice or
 * of two, whatever side the file says, on a note at home or written on the
 * staff next door. See staccatoByTheHead.
 */

package engrave_test

import (
	"math"
	"sort"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
)

// staccatoReach is how far a staccato's dot by the head may be from the
// nearest notehead of its own note, in staff spaces: a space, a space and a
// half where that is a line, and a little more where it has stepped past
// the other voice's head. Over the stem it is a stem's length and more.
const staccatoReach = 3.0

// Every staccato in every score the engraver is tested on is on the side of
// its note away from the stem that was drawn for it, and near the head;
// unless another voice's notes take that side, when the stem's side is
// the better place.
func TestEveryStaccatoIsByItsNotehead(t *testing.T) {
	files := corpus(t)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	checked, sided := 0, 0
	for _, name := range names {
		s, err := load(files[name])
		if err != nil && s == nil {
			continue
		}
		lay := engrave.Engrave(s, engrave.DefaultOptions())
		heads := map[int][]engrave.Glyph{}
		for _, g := range lay.Glyphs {
			if strings.HasPrefix(g.Name, "notehead") {
				heads[g.Ref] = append(heads[g.Ref], g)
			}
		}
		bad := 0
		complain := func(format string, args ...any) {
			if bad < 3 {
				t.Errorf(name+": "+format, args...)
			}
			bad++
		}
		for _, a := range lay.Articulations {
			if a.Mark != "staccato" {
				continue
			}
			hs, ok := heads[a.Ref]
			if !ok {
				continue // a note the engraver drew no head for
			}
			checked++
			up, stemmed := stemOf(lay, hs)
			if stemmed {
				sided++
			}
			// On the stem's side only where the other voice fills the
			// head's: see roomByTheHead.
			if stemmed && a.Above == up {
				if !crowded(lay, a.Ref, hs, !up) {
					complain("the staccato in bar %d is on the stem's side of its note, "+
						"with room by the head", a.Measure+1)
				}
				continue
			}
			dot := a.Y + a.Height/2
			near := math.Inf(1)
			for _, h := range hs {
				near = math.Min(near, math.Abs(dot-h.Y))
			}
			if near > staccatoReach {
				complain("the staccato in bar %d is %.1f spaces from its note", a.Measure+1, near)
			}
		}
		if bad > 3 {
			t.Errorf("%s: and %d more", name, bad-3)
		}
	}
	if checked < 400 || sided < 300 {
		t.Fatalf("only %d staccatos were looked at, %d by their stems: the corpus has more", checked, sided)
	}
}

// crowded says the side away from a note's stem is taken: another note's
// head within two spaces past its outermost head, or another note's dot in
// the space by it.
func crowded(lay *engrave.Layout, ref int, heads []engrave.Glyph, headAbove bool) bool {
	edge := heads[0]
	for _, h := range heads[1:] {
		if (headAbove && h.Y < edge.Y) || (!headAbove && h.Y > edge.Y) {
			edge = h
		}
	}
	out := 1.0
	if headAbove {
		out = -1
	}
	for _, g := range lay.Glyphs {
		if g.Ref == ref || !strings.HasPrefix(g.Name, "notehead") || math.Abs(g.X-edge.X) > 1.2 {
			continue
		}
		if d := (g.Y - edge.Y) * out; d > -0.01 && d < 2 {
			return true
		}
	}
	// Or another note's dot is there, in the space by the head.
	for _, a := range lay.Articulations {
		if a.Ref == ref || math.Abs(a.X-edge.X) > 1.2 {
			continue
		}
		if d := (a.Y + a.Height/2 - edge.Y) * out; d > 0 && d < 2.5 {
			return true
		}
	}
	return false
}

// stemOf is which way the stem drawn from a note's heads points: the
// upright line beside them with one end at a head. False where it has none,
// a whole note or a stem it shares with a beam it was not found against.
func stemOf(lay *engrave.Layout, heads []engrave.Glyph) (up, ok bool) {
	for _, l := range lay.Lines {
		if math.Abs(l.X1-l.X2) > 0.01 || l.Y1 == l.Y2 {
			continue
		}
		for _, h := range heads {
			if l.X1 < h.X-0.3 || l.X1 > h.X+1.6 {
				continue
			}
			for _, end := range [][2]float64{{l.Y1, l.Y2}, {l.Y2, l.Y1}} {
				if math.Abs(end[0]-h.Y) < 0.6 && math.Abs(end[1]-end[0]) > 2 {
					return end[1] < end[0], true
				}
			}
		}
	}
	return false, false
}

// Not where the file says, either. MuseScore names a staccato after the
// side it last drew it on and flips it with the stem, so "above" in a file
// says nothing about where it belongs: every staccato of the Altès came in
// above, and honoured, they sat on the beams of the notes stemmed up.
func TestAStaccatoGoesByTheHeadWhateverTheFileSays(t *testing.T) {
	for _, tc := range []struct {
		pitch model.Pitch
		place model.Placement
		want  bool // above
	}{
		{model.Pitch{Step: model.StepE, Octave: 4}, model.PlacementAbove, false}, // stem up
		{model.Pitch{Step: model.StepA, Octave: 5}, model.PlacementBelow, true},  // stem down
	} {
		n := &model.Note{Pitch: tc.pitch, Dur: model.Duration{Num: 1, Den: 4}}
		n.AddArticulation(model.Staccato)
		n.PlaceArticulation(model.Staccato, tc.place)
		s := &model.Score{
			Tempo: model.Tempo{BPM: 60, Unit: model.Duration{Num: 1, Den: 4}},
			Parts: []*model.Part{{
				Clef: model.Treble,
				Time: model.TimeSignature{Beats: 1, BeatValue: 4},
				Measures: []*model.Measure{{
					Voices:       []*model.Voice{{Elements: []model.Element{n}}},
					RightBarline: model.BarFinal,
				}},
			}},
		}
		lay := engrave.Engrave(s, engrave.DefaultOptions())
		if len(lay.Articulations) != 1 {
			t.Fatalf("%d marks drawn, want the one staccato", len(lay.Articulations))
		}
		if got := lay.Articulations[0].Above; got != tc.want {
			t.Errorf("%v%d, asked for %v: the staccato went above=%v, on the stem's side",
				tc.pitch.Step, tc.pitch.Octave, tc.place, got)
		}
	}
}
