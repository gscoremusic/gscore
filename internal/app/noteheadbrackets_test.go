/*
 * noteheadbrackets_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Edit ▸ Notehead: brackets round a notehead, and every shape there is.
 */

package app

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

func headOf(h *harness) *model.Note {
	h.app.mu.RLock()
	defer h.app.mu.RUnlock()
	n, _ := h.app.score.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Note)
	return n
}

func TestBracketsGoOnAndComeOffAndLeaveTheShape(t *testing.T) {
	h := newHarness(t)
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	h.post("/api/notehead?part=0&measure=0&at=1&sel=0:0:0&shape=diamond")

	d := h.post("/api/notehead?part=0&measure=0&at=1&sel=0:0:0&brackets=toggle")
	if n := headOf(h); !n.Bracketed || n.Head != model.HeadDiamond || d["brackets"] != true {
		t.Errorf("after the toggle the note is %v, bracketed %v (%v)", n.Head, n.Bracketed, d)
	}
	h.post("/api/notehead?part=0&measure=0&at=1&sel=0:0:0&brackets=toggle")
	if n := headOf(h); n.Bracketed || n.Head != model.HeadDiamond {
		t.Errorf("toggled again the note is %v, bracketed %v", n.Head, n.Bracketed)
	}
	if msg := h.postFails("/api/notehead?part=0&measure=0&at=1&sel=0:0:0"); msg == "" {
		t.Errorf("a request asking for nothing was taken")
	}
	if msg := h.postFails("/api/notehead?part=0&measure=0&at=1&sel=0:0:0&brackets=maybe"); msg == "" {
		t.Errorf("brackets=maybe was taken")
	}
}

func TestEveryShapeCanBeAskedFor(t *testing.T) {
	h := newHarness(t)
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	for _, k := range model.NoteheadKinds() {
		h.post("/api/notehead?part=0&measure=0&at=1&sel=0:0:0&shape=" + k.String())
		if got := headOf(h).Head; got != k {
			t.Errorf("asked for %v, got %v", k, got)
		}
	}
}
