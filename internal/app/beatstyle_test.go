/*
 * beatstyle_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The beat marks, carried down the system.
 *
 * The arrows stand over the top staff, and a bass at the foot of a system
 * counting six against the others' seven could not be read against them.
 * A click on an arrow draws a line from each down every staff; a second
 * shades each beat in a band of colour; a third is the arrows alone again.
 */

package app

import (
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
)

func TestAClickOnABeatMarkGoesRoundTheThreeWaysOfDrawingThem(t *testing.T) {
	h := newHarness(t)
	h.post("/api/addstaff?sound=strings.contrabass")
	for range 4 {
		h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=a4")
	}
	if got := h.post("/api/view?beatmarks=1")["beatstyle"]; got != "arrows" {
		t.Fatalf("the beats are first marked with %v, want arrows", got)
	}
	// There is an arrow to click, and where it is is said.
	if beats, _ := h.post("/api/hits")["beats"].([]any); len(beats) != 4 {
		t.Fatalf("%d arrows to click, want 4", len(beats))
	}
	for _, want := range []string{"lines", "bands", "arrows", "lines"} {
		if got := h.post("/api/view?beatstyle=next")["beatstyle"]; got != want {
			t.Fatalf("a click made it %v, want %s", got, want)
		}
	}
	// It is how the score is being looked at, and is kept with it.
	if got := h.app.score.View.BeatStyle; got != "lines" {
		t.Errorf("the score remembers %q, want lines", got)
	}
	h.post("/api/view?beatstyle=arrows")
	if got := h.app.score.View.BeatStyle; got != "" {
		t.Errorf("the arrows alone are remembered as %q, want nothing said", got)
	}
	if why := h.postFails("/api/view?beatstyle=stripes"); !strings.Contains(why, "arrows, lines or bands") {
		t.Errorf("an unknown way was refused with %q", why)
	}
	// Printed as it is seen, as the arrows are: the bands are on the page.
	plain := len(h.get("/api/pdf"))
	h.post("/api/view?beatstyle=bands")
	if got := len(h.get("/api/pdf")); got <= plain {
		t.Errorf("the page with bands is %d bytes and the one without %d", got, plain)
	}
	// And a score opened again is drawn the way it was left.
	h.post("/api/view?beatstyle=bands")
	h.app.engraveOpt.BeatMarkStyle = engrave.BeatArrows
	h.app.applyView()
	if got := h.app.engraveOpt.BeatMarkStyle; got != engrave.BeatBands {
		t.Errorf("opened again the beats are drawn as %v, want bands", got)
	}
}
