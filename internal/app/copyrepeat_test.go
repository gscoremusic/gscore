/*
 * copyrepeat_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * "I cannot copy/paste the double-repeat sign nor select it." A bar drawn
 * as a repeat sign has no notes on the page, so a copy of it named nothing.
 */

package app

import (
	"encoding/json"
	"strings"
	"testing"
)

// repeatAt is the sign bar i of the first staff is drawn as.
func repeatAt(h *harness, i int) int {
	h.app.mu.RLock()
	defer h.app.mu.RUnlock()
	ms := h.app.score.Parts[0].Measures
	if i >= len(ms) {
		return -1
	}
	return ms[i].Repeat
}

// fourBars writes four bars of four quarters on the first staff.
func fourBars(h *harness) {
	for i := 0; i < 16; i++ {
		h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	}
}

func TestATwoBarRepeatIsCopiedAndPastedAsTheSign(t *testing.T) {
	h := newHarness(t)
	fourBars(h)
	h.post("/api/measurerepeat?part=0&measure=2&bars=2")

	d := h.post("/api/copy?bars=0:2")
	if d["repeats"] != float64(1) {
		t.Fatalf("the copy says %v, want one repeat sign", d)
	}
	d = h.post("/api/paste?part=0&measure=3&at=0")
	if d["repeats"] != float64(1) {
		t.Errorf("the paste says %v, want one repeat sign", d)
	}
	if got := repeatAt(h, 3); got != 2 {
		t.Errorf("bar 4 is drawn as %d, want the two-bar sign", got)
	}
	if got := repeatAt(h, 2); got != 2 {
		t.Errorf("the bar copied from lost its sign: %d", got)
	}
}

func TestABarOfMusicPastedWholeOverASignTakesItsPlace(t *testing.T) {
	h := newHarness(t)
	fourBars(h)
	h.post("/api/measurerepeat?part=0&measure=1&bars=1")
	h.post("/api/copy?sel=0:0:0,0:0:1,0:0:2,0:0:3&bars=0:0")
	h.post("/api/paste?part=0&measure=1&at=0")
	if got := repeatAt(h, 1); got != 0 {
		t.Errorf("bar 2 is still drawn as sign %d over the music pasted into it", got)
	}
}

func TestASignIsNotPastedWhereThereAreNoBarsBeforeIt(t *testing.T) {
	h := newHarness(t)
	fourBars(h)
	h.post("/api/measurerepeat?part=0&measure=2&bars=2")
	h.post("/api/copy?bars=0:2")
	if msg := h.postFails("/api/paste?part=0&measure=1&at=0"); !strings.Contains(msg, "nowhere") {
		t.Errorf("pasting a two-bar sign on bar 2 said %q", msg)
	}
	if got := repeatAt(h, 1); got != 0 {
		t.Errorf("bar 2 became sign %d", got)
	}
}

func TestBarsWithNothingInThemAreNotACopy(t *testing.T) {
	h := newHarness(t)
	fourBars(h)
	if msg := h.postFails("/api/copy?bars=0:6"); msg == "" {
		t.Errorf("a copy of nothing was taken")
	}
}

// The editor is told which bars are signs, so a click on one picks the
// bar up.
func TestTheEditorIsToldABarIsASign(t *testing.T) {
	h := newHarness(t)
	fourBars(h)
	h.post("/api/measurerepeat?part=0&measure=2&bars=2")
	var lay struct {
		Hits []struct {
			Part    int `json:"part"`
			Measure int `json:"measure"`
			Repeat  int `json:"repeat"`
		} `json:"hits"`
	}
	if err := json.Unmarshal([]byte(h.get("/api/hits")), &lay); err != nil {
		t.Fatal(err)
	}
	for _, hit := range lay.Hits {
		if hit.Part == 0 && hit.Measure == 2 {
			if hit.Repeat != 2 {
				t.Errorf("bar 3's hit says repeat %d, want 2", hit.Repeat)
			}
			return
		}
	}
	t.Fatalf("bar 3 has no hit region")
}
