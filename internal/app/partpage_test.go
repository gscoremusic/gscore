/*
 * partpage_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A part's own paper: it follows the score's, stood upright, until it is
 * given its own, and then it is printed on that.
 */

package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// partHarness is the long tune with one part made of its staff, on the
// screen.
func partHarness(t *testing.T) *harness {
	h := pagesHarness(t)
	h.app.score.Sheets = []model.Sheet{{Name: "Flute", Staves: []int{0}}}
	h.app.sheet = 0
	return h
}

func TestAPartFollowsTheScoresPaperStoodUpright(t *testing.T) {
	h := partHarness(t)
	h.app.score.Page = model.Page{Paper: "a3", Landscape: true}
	var got map[string]any
	if err := json.Unmarshal([]byte(h.get("/api/pagesetup")), &got); err != nil {
		t.Fatal(err)
	}
	if got["of"] != "Flute" || got["own"] != false {
		t.Fatalf("the part's paper is said to be of %v, own %v", got["of"], got["own"])
	}
	w, hgt := got["width"].(float64), got["height"].(float64)
	if w != 297 || hgt != 420 {
		t.Errorf("the part follows the score on %v × %v mm, want A3 upright", w, hgt)
	}
}

func TestAPartIsGivenPaperOfItsOwn(t *testing.T) {
	h := partHarness(t)
	h.post("/api/pagesetup?paper=a3&landscape=1&marginLeft=25")
	sh := h.app.score.Sheets[0]
	if sh.Page == nil || sh.Page.Paper != "a3" || !sh.Page.Landscape || sh.Page.MarginLeft != 25 {
		t.Fatalf("the part's own paper is %+v", sh.Page)
	}
	if !h.app.score.Page.IsZero() {
		t.Errorf("the score's paper was changed by the part's: %+v", h.app.score.Page)
	}
	// And back to following the score.
	h.post("/api/pagesetup?reset=1")
	if p := h.app.score.Sheets[0].Page; p != nil {
		t.Errorf("after reset the part still has %+v", p)
	}
}

// The score on the screen is set up as it always was, whatever its parts
// have.
func TestTheScoresPaperIsTheScoresOwn(t *testing.T) {
	h := partHarness(t)
	h.app.sheet = -1
	h.post("/api/pagesetup?paper=letter")
	if h.app.score.Page.Paper != "letter" || h.app.score.Sheets[0].Page != nil {
		t.Errorf("score %+v, part %+v", h.app.score.Page, h.app.score.Sheets[0].Page)
	}
}

// The PDF of the parts prints the parts that were made, each on its paper.
func TestThePDFPrintsAPartOnItsOwnPaper(t *testing.T) {
	h := partHarness(t)
	h.post("/api/pagesetup?paper=a3&landscape=1")
	pdf := h.get("/api/pdf?what=parts&score=0")
	box := fmt.Sprintf("/MediaBox [0 0 %.2f %.2f]", model.MMToPoints(420), model.MMToPoints(297))
	if !strings.Contains(pdf, box) {
		t.Errorf("no page of the part is A3 on its side (%s)", box)
	}
}

// The printed pages the editor lists for a part are cut on the part's
// paper: a bigger sheet holds more of the tune.
func TestAPartsPagesAreCutOnItsPaper(t *testing.T) {
	h := partHarness(t)
	before := len(h.app.pagesNow())
	h.post("/api/pagesetup?paper=a3")
	after := len(h.app.pagesNow())
	if after >= before {
		t.Errorf("the part takes %d pages on A3 and %d on A4", after, before)
	}
}

// Printing puts each document on its own named page, so the browser prints
// a part on the sheet it was cut for.
func TestPrintingNamesEachDocumentsPaper(t *testing.T) {
	h := partHarness(t)
	h.post("/api/pagesetup?paper=a3&landscape=1")
	page := h.get("/print?what=parts")
	want := fmt.Sprintf("@page paper1 { size: %.1fpt %.1fpt;", model.MMToPoints(420), model.MMToPoints(297))
	if !strings.Contains(page, want) || !strings.Contains(page, `page:paper1`) {
		t.Errorf("the part's page is not named for its paper (%s)", want)
	}
}
