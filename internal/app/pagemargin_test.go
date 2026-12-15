/*
 * pagemargin_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A page, or a stretch of pages, with top and bottom margins of its own.
 */

package app

import (
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
	gpdf "github.com/stricaud/gscore/internal/render/pdf"
)

// The bands of the score as the PDF cuts them.
func scoreBands(s *model.Score) ([]gpdf.Band, gpdf.Options) {
	eopt := engrave.DefaultOptions()
	eopt.Mode = engrave.Paginated
	eopt.ShowMeasureNumbers = true
	eopt.ShowPartNames = true
	po, eo := gpdf.Fit(s, paperFor(s.Page), eopt)
	return gpdf.PageBands(engrave.Engrave(s, eo), po), po
}

// The first page given room over its music: it holds fewer systems, and
// the pages after it keep the paper's margins.
func TestTheFirstPageGetsATopMarginOfItsOwn(t *testing.T) {
	h := pagesHarness(t)
	before := h.app.pagesNow()
	h.post("/api/pages?from=1&to=1&systems=fit&full=100&marginTop=120")
	after := h.app.pagesNow()

	if after[0].Rule.MarginTop != 120 {
		t.Fatalf("page 1's rule is %+v", after[0].Rule)
	}
	if after[0].Systems >= before[0].Systems {
		t.Errorf("page 1 holds %d systems under a 120mm margin, %d without",
			after[0].Systems, before[0].Systems)
	}
	// The page after it has the paper's margins. How many systems it holds
	// may change: the type is chosen to waste the fewest pages, and the
	// first page holding less is a reason to choose it again.
	if after[1].Rule.MarginTop != 0 || after[1].Rule.MarginBottom != 0 {
		t.Errorf("page 2 was given margins: %+v", after[1].Rule)
	}

	bands, po := scoreBands(h.app.score)
	if got, want := bands[0].MarginTop, model.MMToPoints(120); got < want-0.01 || got > want+0.01 {
		t.Errorf("the first page's top margin is %.1fpt, want %.1fpt", got, want)
	}
	if bands[1].MarginTop != po.MarginTop || bands[0].MarginBottom != po.MarginBottom {
		t.Errorf("the margins not asked for moved: %+v, %+v", bands[0], bands[1])
	}
}

// Unsaid, the margins are the ones over the pages; nought is the paper's.
func TestMarginsUnsaidAreKept(t *testing.T) {
	h := pagesHarness(t)
	h.post("/api/pages?marginTop=30&marginBottom=25")
	h.post("/api/pages?systems=3")
	if r := h.app.score.Parts[0].Measures[0].Pages; r == nil || r.MarginTop != 30 || r.MarginBottom != 25 || r.Systems != 3 {
		t.Fatalf("the rule is %+v", r)
	}
	h.post("/api/pages?marginTop=0&marginBottom=0")
	if r := h.app.score.Parts[0].Measures[0].Pages; r == nil || r.MarginTop != 0 || r.MarginBottom != 0 {
		t.Errorf("the rule is %+v", r)
	}
	h.postFails("/api/pages?marginTop=900")
}

// Printed from the browser, a page with margins of its own is a named page
// of its own, so the browser leaves that room over it.
func TestPrintingGivesAPageItsOwnMargins(t *testing.T) {
	h := pagesHarness(t)
	h.post("/api/pages?from=1&to=1&marginTop=120")
	page := h.get("/print")
	if !strings.Contains(page, "@page paper0p0 {") || !strings.Contains(page, "page:paper0p0") {
		t.Fatalf("the first page is not a page of its own:\n%.2000s", page)
	}
	if strings.Contains(page, "page:paper0p1\"") {
		t.Errorf("the second page was given margins too")
	}
}
