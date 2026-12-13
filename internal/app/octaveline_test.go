/*
 * octaveline_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * "I cannot select the 8va here to remove it and I am not seeing the dots."
 */

package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
)

func eighthBars(h *harness, bars int) {
	for i := 0; i < 8*bars; i++ {
		h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=eighth&kind=note")
	}
}

// An 8va over one note still has its broken line and its hook after the
// sign: the sign alone over a note does not say it is a line.
func TestAnOctaveLineOverOneNoteHasItsDashes(t *testing.T) {
	h := newHarness(t)
	eighthBars(h, 1)
	h.post("/api/octave?part=0&measure=0&at=8&octave=8va&sel=0:0:7")
	h.app.mu.Lock()
	lay := engrave.Engrave(h.app.score, engrave.DefaultOptions())
	h.app.mu.Unlock()
	dashes := 0
	for _, l := range lay.Lines {
		if l.Dash > 0 {
			dashes++
		}
	}
	if dashes == 0 {
		t.Errorf("the 8va over one note has no broken line")
	}
}

// The line is sent to the editor, so a click can find it, and Backspace on
// it takes the whole of it away.
func TestAnOctaveLineCanBePickedUpAndTakenAway(t *testing.T) {
	h := newHarness(t)
	eighthBars(h, 3)
	var sel []string
	for m := 0; m < 2; m++ {
		for i := 0; i < 8; i++ {
			sel = append(sel, fmt.Sprintf("0:%d:%d", m, i))
		}
	}
	h.post("/api/octave?part=0&measure=0&at=0&octave=8va&sel=" + strings.Join(sel, ","))

	var hits struct {
		Spans []struct {
			Kind    string `json:"kind"`
			Part    int    `json:"part"`
			Measure int    `json:"measure"`
			From    int    `json:"from"`
		} `json:"spans"`
	}
	if err := json.Unmarshal([]byte(h.get("/api/hits")), &hits); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range hits.Spans {
		if s.Kind == "octave" && s.Part == 0 && s.Measure == 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("the editor is not told where the 8va is: %+v", hits.Spans)
	}

	h.post("/api/octave?octave=none&whole=1&sel=0:0:0")
	h.app.mu.RLock()
	defer h.app.mu.RUnlock()
	for mi, m := range h.app.score.Parts[0].Measures {
		for i, el := range m.Voices[0].Elements {
			if mk := el.(*model.Note).Marks; mk.Octave != nil {
				t.Errorf("bar %d note %d still has %+v", mi+1, i+1, *mk.Octave)
			}
		}
	}
}
