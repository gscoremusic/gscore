/*
 * tierest_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A tie written over a rest.
 *
 * A second voice is often kept in its place in the bar by rests that are
 * not printed, and a note of it held into the next one is then tied across
 * a rest. The editor ties a note to the next note of its line, rests or no
 * rests, and marks both; the curve has to go where the marks say.
 */

package engrave

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// tiesOf is the ties drawn in a layout.
func tiesOf(lay *Layout) []ArcPos {
	var out []ArcPos
	for _, a := range lay.Arcs {
		if a.Kind == "tie" {
			out = append(out, a)
		}
	}
	return out
}

// elementX is where the element at an index of the first bar is drawn.
func elementX(t *testing.T, lay *Layout, index int) float64 {
	t.Helper()
	for _, h := range lay.Hits {
		for _, el := range h.Elements {
			if h.Measure == 0 && el.Index == index && el.Voice == 0 {
				return el.X
			}
		}
	}
	t.Fatalf("nothing drawn at index %d", index)
	return 0
}

func TestATieRunsOverARestToTheNoteItIsWrittenTo(t *testing.T) {
	quarter := model.Duration{Num: 1, Den: 4}
	for _, hidden := range []bool{true, false} {
		from := noteAt(model.StepA, 4, quarter)
		from.Marks.TieStart = true
		to := noteAt(model.StepA, 4, quarter)
		to.Marks.TieStop = true
		lay := Engrave(oneBar(from, &model.Rest{Dur: quarter, Hidden: hidden}, to),
			DefaultOptions())

		ties := tiesOf(lay)
		if len(ties) != 1 {
			t.Fatalf("hidden %v: %d ties drawn, want the one", hidden, len(ties))
		}
		rest, note := elementX(t, lay, 1), elementX(t, lay, 2)
		if ties[0].X2 <= rest+1 || ties[0].X2 > note {
			t.Errorf("hidden %v: the tie ends at %.2f; the rest is at %.2f and "+
				"the note it is tied to at %.2f", hidden, ties[0].X2, rest, note)
		}
	}
}

// A tie nobody ends is still ended by whatever comes next, a rest included:
// left open it is drawn on over the rest of the piece.
func TestATieWithNoNoteToArriveOnStillEndsAtTheRest(t *testing.T) {
	quarter := model.Duration{Num: 1, Den: 4}
	for name, to := range map[string]*model.Note{
		"no tie arriving":  noteAt(model.StepA, 4, quarter),
		"another notehead": noteAt(model.StepB, 4, quarter),
	} {
		from := noteAt(model.StepA, 4, quarter)
		from.Marks.TieStart = true
		if name == "another notehead" {
			to.Marks.TieStop = true
		}
		lay := Engrave(oneBar(from, &model.Rest{Dur: quarter}, to), DefaultOptions())

		ties := tiesOf(lay)
		if len(ties) != 1 {
			t.Fatalf("%s: %d ties drawn, want the one", name, len(ties))
		}
		if rest := elementX(t, lay, 1); ties[0].X2 > rest {
			t.Errorf("%s: the tie runs on to %.2f, past the rest at %.2f",
				name, ties[0].X2, rest)
		}
	}
}
