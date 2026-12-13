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

// octaveEnds is where the lines on the first staff start and stop, as
// "bar.note" counted from one.
func octaveEnds(h *harness) (starts, stops []string) {
	h.app.mu.RLock()
	defer h.app.mu.RUnlock()
	for mi, m := range h.app.score.Parts[0].Measures {
		for i, el := range m.Voices[0].Elements {
			mk := marksOfElement(el)
			if mk == nil || mk.Octave == nil {
				continue
			}
			if mk.Octave.Start {
				starts = append(starts, fmt.Sprintf("%d.%d", mi+1, i+1))
			}
			if mk.Octave.Stop {
				stops = append(stops, fmt.Sprintf("%d.%d", mi+1, i+1))
			}
		}
	}
	return
}

// "I want to stop the 8va on the first whole chord here. It goes all the
// way to the end of the measure."
func TestAnOctaveLineCanBeMadeToEndEarlierOrLater(t *testing.T) {
	h := newHarness(t)
	eighthBars(h, 3)
	var sel []string
	for m := 0; m < 2; m++ {
		for i := 0; i < 8; i++ {
			sel = append(sel, fmt.Sprintf("0:%d:%d", m, i))
		}
	}
	h.post("/api/octave?part=0&measure=0&at=0&octave=8va&sel=" + strings.Join(sel, ","))

	h.post("/api/octave?octave=end&sel=0:0:0,0:1:0")
	starts, stops := octaveEnds(h)
	if strings.Join(starts, " ") != "1.1" || strings.Join(stops, " ") != "2.1" {
		t.Errorf("shortened, it starts at %v and stops at %v, want 1.1 and 2.1", starts, stops)
	}
	h.app.mu.RLock()
	after := marksOfElement(h.app.score.Parts[0].Measures[1].Voices[0].Elements[3]).Octave
	h.app.mu.RUnlock()
	if after != nil {
		t.Errorf("a note past the new end still has %+v", *after)
	}

	h.post("/api/octave?octave=end&sel=0:0:0,0:2:4")
	starts, stops = octaveEnds(h)
	if strings.Join(starts, " ") != "1.1" || strings.Join(stops, " ") != "3.5" {
		t.Errorf("lengthened, it starts at %v and stops at %v, want 1.1 and 3.5", starts, stops)
	}

	if msg := h.postFails("/api/octave?octave=end&sel=0:1:0,0:0:3"); msg == "" {
		t.Errorf("an end asked for on a note with no line starting there was taken")
	}
	if msg := h.postFails("/api/octave?octave=end&sel=0:0:0,0:1:1/0"); !strings.Contains(msg, "line of music") {
		t.Errorf("an end in another voice: %q", msg)
	}
}
