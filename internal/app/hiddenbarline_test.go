/*
 * hiddenbarline_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * An invisible barline is drawn in grey where the score is being written,
 * so that it can be found and clicked again, and nowhere else: not on the
 * printed page, and not in a drawing or a web page made from the score.
 */

package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
)

func TestAnInvisibleBarlineIsGreyOnlyWhereTheScoreIsWritten(t *testing.T) {
	const grey = "#b0b0b0"
	h := newHarness(t)
	h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=a4")
	// The grey lines in the editor's own drawing.
	lines := func() int {
		n := 0
		for _, ln := range engrave.Engrave(h.app.score, h.app.engraving()).Lines {
			if ln.Colour == "#b0b0b0" {
				n++
			}
		}
		return n
	}
	if n := lines(); n != 0 {
		t.Fatalf("%d grey lines before anything is hidden", n)
	}
	h.post("/api/barline?part=0&measure=0&style=none")
	if n := lines(); n != 1 {
		t.Fatalf("%d grey lines in the editor for one invisible barline, want 1", n)
	}

	// A drawing of the score, a web page of it, and the page as printed.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	var drawing, page bytes.Buffer
	if err := h.app.renderTo(&drawing, req); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(drawing.String(), grey) {
		t.Error("the invisible barline is in the drawing made from the score")
	}
	if err := h.app.renderPage(&page, req); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(page.String(), grey) {
		t.Error("the invisible barline is in the web page made from the score")
	}
}
