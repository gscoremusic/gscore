/*
 * gap_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A bar of a polymetric score that holds less than it lasts leaves a
 * silence nobody wrote, and everything after it late. It is drawn as a
 * red rest where the score is being written, and Bar ▸ Close the gap
 * brings the music after it back.
 *
 * From a bass in 6/4 under six bars of 7/4 that ran two and a half beats
 * past the repeat sign: every note of it was right, and four bars each
 * held a little less than their length.
 */

package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
)

// gapped is three staves in 5/4, 7/4 and 4/4 — bars ending at 4, 5, 7, 8 —
// with an alto that is a beat short in its first bar and a beat short in
// its third.
func gapped(t *testing.T) *harness {
	t.Helper()
	h := threeMeters(t)
	a := func(d model.Duration) model.Element {
		return &model.Note{Pitch: model.Pitch{Step: model.StepA, Octave: 4}, Dur: d}
	}
	q := model.Duration{Num: 1, Den: 4}
	alto := h.app.score.Parts[0]
	for len(alto.Measures) < 4 {
		h.post("/api/addmeasure")
	}
	alto.Measures[0].Voices[0].Elements = []model.Element{a(q), a(q), a(q)}
	alto.Measures[1].Voices[0].Elements = []model.Element{a(q)}
	alto.Measures[2].Voices[0].Elements = []model.Element{a(q)}
	alto.Measures[3].Voices[0].Elements = []model.Element{a(q)}
	h.app.score.Regrid()
	if got, want := altoLine(h), "1/4 1/4 1/4 | 1/4 | 1/4 | 1/4"; !strings.HasPrefix(got, want) {
		t.Fatalf("the alto reads %q, want %q", got, want)
	}
	return h
}

func TestAGapIsDrawnInRedWhereTheScoreIsWritten(t *testing.T) {
	h := gapped(t)
	lay := engrave.Engrave(h.app.score, h.app.engraving())
	// One rest in the first bar, a quarter; a half in the third.
	if len(lay.Gaps) != 2 || lay.Gaps[0].Part != 0 || lay.Gaps[0].Measure != 0 ||
		lay.Gaps[1].Measure != 2 {
		t.Fatalf("the gaps drawn are %+v, want one in bar 1 and one in bar 3 of the alto", lay.Gaps)
	}
	red := 0
	for _, g := range lay.Glyphs {
		if g.Colour == "#d0312d" {
			red++
		}
	}
	if red != 2 {
		t.Errorf("%d red glyphs, want the two rests", red)
	}

	// It is not in the score: nothing to pick up, no number taken, and
	// the bar still has room in it.
	refs := map[int]bool{}
	for _, hit := range lay.Hits {
		if hit.Part == 0 && hit.Measure == 0 {
			if len(hit.Elements) != 3 {
				t.Errorf("the first bar answers for %d elements, want its 3 notes", len(hit.Elements))
			}
			if hit.Full {
				t.Error("the first bar says it is full")
			}
		}
		for _, el := range hit.Elements {
			if el.Ref == 0 || refs[el.Ref] {
				t.Errorf("element numbered %d, twice or not at all", el.Ref)
			}
			refs[el.Ref] = true
		}
	}
	plain := engrave.Engrave(h.app.score, engrave.DefaultOptions())
	if len(plain.Gaps) != 0 {
		t.Errorf("%d gaps drawn on the printed page, want none", len(plain.Gaps))
	}
	// And the numbers are the ones the page without them has.
	for _, hit := range plain.Hits {
		for _, el := range hit.Elements {
			if !refs[el.Ref] {
				t.Errorf("element %d of the printed page has another number in the editor", el.Ref)
			}
			delete(refs, el.Ref)
		}
	}
	if len(refs) != 0 {
		t.Errorf("the editor numbers %d elements the printed page does not have", len(refs))
	}
}

func TestClosingAGapBringsTheMusicBack(t *testing.T) {
	h := gapped(t)
	// From the first bar: its own gap. The two quarters after it come back
	// a beat, and the last one, after the second gap, stays. The silence
	// has gone to the third bar, which had one of its own and is now empty.
	got := h.post("/api/closegap?part=0&measure=0")
	if got["measure"].(float64) != 0 || got["left"].(float64) != 1 {
		t.Fatalf("closing the first gap answered %v", got)
	}
	if got, want := altoLine(h), "1/4 1/4 1/4 1/4 | 1/4 |  | 1/4"; !strings.HasPrefix(got, want) {
		t.Fatalf("with the first gap closed the alto reads %q, want %q", got, want)
	}
	// Undone, it is as it was.
	h.post("/api/undo")
	if got, want := altoLine(h), "1/4 1/4 1/4 | 1/4 | 1/4 | 1/4"; !strings.HasPrefix(got, want) {
		t.Errorf("undone, the alto reads %q, want %q", got, want)
	}

	// From the second bar, which is full: the next gap, in the third.
	got = h.post("/api/closegap?part=0&measure=1")
	if got["measure"].(float64) != 2 || got["left"].(float64) != 1 {
		t.Fatalf("closing from bar 2 answered %v", got)
	}
	if got, want := altoLine(h), "1/4 1/4 1/4 | 1/4 | 1/4 1/4 | "; !strings.HasPrefix(got, want) {
		t.Errorf("with the second gap closed the alto reads %q, want %q", got, want)
	}
}

// Asked again and again from the same bar, it goes on until the music has
// no silence left in it — through the bar the first closing emptied.
func TestClosingGapsOverAndOverClosesThemAll(t *testing.T) {
	h := gapped(t)
	for i := 0; i < 4; i++ {
		h.post("/api/closegap?part=0&measure=0")
		if h.app.score.OpenGaps(h.app.score.Parts[0]) == 0 {
			break
		}
	}
	if got, want := altoLine(h), "1/4 1/4 1/4 1/4 | 1/4 | 1/4 | "; !strings.HasPrefix(got, want) {
		t.Errorf("with every gap closed the alto reads %q, want %q", got, want)
	}
	// What is left is the bar the music stops in, a beat short, with
	// nothing after it to bring back.
	if said := h.postFails("/api/closegap?part=0&measure=0"); !strings.Contains(said, "nothing comes after it") {
		t.Errorf("with nothing left to close it said %q", said)
	}
}

func TestAGapThatIsNotThereIsNotClosed(t *testing.T) {
	// A score in one meter has none.
	h := newHarness(t)
	h.note(0, 0, 6, "quarter")
	if said := h.postFails("/api/closegap?part=0&measure=0"); !strings.Contains(said, "one meter") {
		t.Errorf("a score in one meter was refused with %q", said)
	}
	// Nor has a staff whose bars are full.
	h = gapped(t)
	if said := h.postFails("/api/closegap?part=2&measure=0"); !strings.Contains(said, "no gap") {
		t.Errorf("a staff without a gap was refused with %q", said)
	}
	// And a second voice after the gap is not left behind.
	alto := h.app.score.Parts[0]
	alto.Measures[1].Voices = append(alto.Measures[1].Voices, &model.Voice{Elements: []model.Element{
		&model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 4}, Dur: model.Duration{Num: 1, Den: 4}},
	}})
	if said := h.postFails("/api/closegap?part=0&measure=0"); !strings.Contains(said, "second voice") {
		t.Errorf("a staff of two voices was refused with %q", said)
	}
}

// The bar a staff's music stops in can be short with nothing after it. That
// is not something to close — there is no music to bring back — and the
// answer says so. It used to say the staff had no gap, to somebody looking
// at a last bar a beat short of its repeat sign.
func TestTheShortBarAtTheEndIsNotClosedAndSaysWhy(t *testing.T) {
	h := gapped(t)
	alto := h.app.score.Parts[0]
	last := h.app.score.MeasureCount() - 1
	alto.Measures[last].Voices[0].Elements = []model.Element{
		&model.Note{Pitch: model.Pitch{Step: model.StepA, Octave: 4}, Dur: model.Duration{Num: 1, Den: 16}},
	}
	h.app.score.Regrid()
	said := h.postFails(fmt.Sprintf("/api/closegap?part=0&measure=%d", last))
	if !strings.Contains(said, "nothing comes after it") {
		t.Errorf("a staff short in its last bar was refused with %q", said)
	}
	// And it is drawn: time is missing there, at the end of the piece.
	lay := engrave.Engrave(h.app.score, h.app.engraving())
	shown := false
	for _, g := range lay.Gaps {
		if g.Part == 0 && g.Measure == last {
			shown = true
		}
	}
	if !shown {
		t.Errorf("the short last bar has no red rest: %+v", lay.Gaps)
	}
}
