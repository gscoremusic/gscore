/*
 * pagespace_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Spacing the systems of a printed page evenly.
 */

package app

import (
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
	gpdf "github.com/stricaud/gscore/internal/render/pdf"
)

// longTune is a staff of eighty bars of busy eighths: several pages.
func longTune() *model.Score {
	e := model.Duration{Num: 1, Den: 8}
	steps := []model.Step{model.StepC, model.StepE, model.StepG, model.StepB,
		model.StepD, model.StepF, model.StepA, model.StepC}
	p := &model.Part{Clef: model.Treble, Time: model.TimeSignature{Beats: 4, BeatValue: 4}}
	for i := 0; i < 80; i++ {
		var els []model.Element
		for k := 0; k < 8; k++ {
			els = append(els, &model.Note{Pitch: model.Pitch{Step: steps[(i+k)%8], Octave: 4 + k%2}, Dur: e})
		}
		p.Measures = append(p.Measures, &model.Measure{
			Voices: []*model.Voice{{Elements: els}}, RightBarline: model.BarSingle,
		})
	}
	return &model.Score{Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}},
		Parts: []*model.Part{p}}
}

func pagesHarness(t *testing.T) *harness {
	h := newHarness(t)
	h.app.score = longTune()
	return h
}

func TestThePrintedPagesAreListed(t *testing.T) {
	h := pagesHarness(t)
	pages := h.app.pagesNow()
	if len(pages) < 2 {
		t.Fatalf("eighty bars came to %d pages", len(pages))
	}
	if pages[0].First != 0 || pages[len(pages)-1].Last != 79 {
		t.Errorf("the pages run from bar %d to bar %d, want 0 to 79",
			pages[0].First, pages[len(pages)-1].Last)
	}
	for i, pg := range pages {
		if pg.Number != i+1 || pg.Systems == 0 {
			t.Errorf("page %d: %+v", i+1, pg)
		}
	}
}

// Three systems on each page: every page but the last holds three, and the
// full ones are spread to the foot.
func TestSystemsArePlacedSoManyToAPage(t *testing.T) {
	h := pagesHarness(t)
	h.post("/api/pages?systems=3&full=0")
	pages := h.app.pagesNow()
	for i, pg := range pages {
		if i < len(pages)-1 && pg.Systems != 3 {
			t.Errorf("page %d holds %d systems, want 3", pg.Number, pg.Systems)
		}
		if pg.Systems > 1 && !pg.Spread {
			t.Errorf("page %d is not spread", pg.Number)
		}
	}
	// And the rule is in the first bar, once, so it is saved with it and
	// holds however the bars move.
	for i, m := range h.app.score.Parts[0].Measures {
		if (i == 0) != (m.Pages != nil) {
			t.Errorf("bar %d has the page rule %v", i, m.Pages)
		}
	}
	if r := h.app.score.Parts[0].Measures[0].Pages; r == nil || r.Systems != 3 {
		t.Errorf("the rule written is %+v", r)
	}
}

// A page spread to its foot: its last system ends at the bottom margin, and
// the first stays where it was.
func TestASpreadPageReachesItsFoot(t *testing.T) {
	s := longTune()
	h := newHarness(t)
	h.app.score = s
	h.post("/api/pages?systems=3&full=0")

	paper := paperFor(s.Page)
	eopt := engrave.DefaultOptions()
	eopt.Mode = engrave.Paginated
	eopt.ShowMeasureNumbers = true
	eopt.ShowPartNames = true
	po, eo := gpdf.Fit(s, paper, eopt)
	lay := engrave.Engrave(s, eo)
	usable := (po.PageHeight - po.MarginTop - po.MarginBottom) / po.StaffSpace
	bands := gpdf.Bands(lay, usable)
	if len(bands) < 2 {
		t.Fatalf("%d pages", len(bands))
	}
	b := bands[0]
	if b.Gap <= 0 || len(b.Systems) != 3 {
		t.Fatalf("the first page has %d systems and a gap of %.2f", len(b.Systems), b.Gap)
	}
	var last engrave.SystemPos
	for _, sys := range lay.Systems {
		if sys.Top == b.Systems[2] {
			last = sys
		}
	}
	foot := last.Bottom - b.Top + 2*b.Gap
	if d := foot - usable; d > 0.01 || d < -0.01 {
		t.Errorf("the last system ends %.2f spaces down a page of %.2f", foot, usable)
	}
}

// Only the pages full enough are spread: an emptier page stays at the top.
func TestOnlyFullEnoughPagesAreSpread(t *testing.T) {
	h := pagesHarness(t)
	h.post("/api/pages?systems=2&full=95")
	for _, pg := range h.app.pagesNow() {
		if pg.Spread && pg.Full < 0.95 {
			t.Errorf("page %d is %.0f%% full and spread", pg.Number, pg.Full*100)
		}
	}
}

// One page alone: the pages before and after it are left as they fall.
func TestOnePageAlone(t *testing.T) {
	h := pagesHarness(t)
	h.post("/api/pages?from=2&to=2&systems=2&full=0")
	pages := h.app.pagesNow()
	if pages[0].Spread || pages[0].Fixed {
		t.Errorf("page 1 was changed: %+v", pages[0])
	}
	if !pages[1].Spread || !pages[1].Fixed || pages[1].Systems != 2 {
		t.Errorf("page 2 is not two systems spread: %+v", pages[1])
	}
	if pages[2].Spread || !pages[2].Rule.IsZero() {
		t.Errorf("page 3 was changed: %+v", pages[2])
	}
}

// Back to as they fall takes every page rule away.
func TestBackToAsTheyFall(t *testing.T) {
	h := pagesHarness(t)
	h.post("/api/pages?systems=2&full=0")
	h.post("/api/pages?clear=1")
	for i, m := range h.app.score.Parts[0].Measures {
		if m.Pages != nil {
			t.Errorf("bar %d still has the page rule %+v", i, m.Pages)
		}
	}
}

// A part keeps its own pages, and the score's are not changed by them.
func TestAPartSpacesItsOwnPages(t *testing.T) {
	h := pagesHarness(t)
	h.app.score.Sheets = []model.Sheet{{Name: "Flute", Staves: []int{0}}}
	h.app.sheet = 0
	h.post("/api/pages?systems=3&full=0")
	sh := h.app.score.Sheets[0]
	if len(sh.Pages) != 1 || sh.Pages[0].Systems != 3 {
		t.Errorf("the part has the page rules %+v", sh.Pages)
	}
	for i, m := range h.app.score.Parts[0].Measures {
		if m.Pages != nil {
			t.Errorf("the score's bar %d was changed by the part's pages", i)
		}
	}
}
