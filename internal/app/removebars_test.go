/*
 * removebars_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * "If I click on Remove this bar but selected multiple bars, I expect to
 * remove them all."
 */

package app

import (
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

func TestTheBarsPickedUpAreRemovedTogether(t *testing.T) {
	h := newHarness(t)
	// Eight bars, the nth holding n quarter notes so each can be told apart.
	h.app.mu.Lock()
	p := h.app.score.Parts[0]
	p.Measures = nil
	for i := 1; i <= 8; i++ {
		m := model.NewMeasure()
		for k := 0; k < i%4+1; k++ {
			m.Voices[0].Elements = append(m.Voices[0].Elements,
				&model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 4}, Dur: model.Duration{Num: 1, Den: 4}})
		}
		p.Measures = append(p.Measures, m)
	}
	h.app.mu.Unlock()
	lengths := func() string {
		h.app.mu.RLock()
		defer h.app.mu.RUnlock()
		var out []string
		for _, m := range h.app.score.Parts[0].Measures {
			out = append(out, string(rune('0'+len(m.Voices[0].Elements))))
		}
		return strings.Join(out, "")
	}
	before := lengths()
	d := h.post("/api/removemeasure?measures=5,2,3,5")
	if d["removed"] != float64(3) {
		t.Errorf("removed %v, want 3", d["removed"])
	}
	// Bars 3, 4 and 6 (counted from one) go; the rest close up in order.
	want := string([]byte{before[0], before[1], before[4], before[6], before[7]})
	if got := lengths(); got != want {
		t.Errorf("left %s, want %s", got, want)
	}
	// One step: one undo puts all three back.
	h.post("/api/undo")
	if got := lengths(); got != before {
		t.Errorf("after one undo %s, want %s", got, before)
	}
	if msg := h.postFails("/api/removemeasure?measures=2,40"); !strings.Contains(msg, "40") {
		t.Errorf("a bar that is not there: %q", msg)
	}
}
