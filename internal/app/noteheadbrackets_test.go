/*
 * noteheadbrackets_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Edit ▸ Notehead: brackets round a notehead, brackets round a run of
 * notes, and every shape there is.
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

// One pair of brackets round a run of notes: opening on the first, closing
// on the last, nothing on the notes between, whatever order they were
// picked up in. Asked again it comes off.
func TestBracketsRoundARunOfNotes(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 3; i++ {
		h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	}
	ends := func() (out [3][2]bool) {
		h.app.mu.RLock()
		defer h.app.mu.RUnlock()
		for i, el := range h.app.score.Parts[0].Measures[0].Voices[0].Elements[:3] {
			n := el.(*model.Note)
			out[i] = [2]bool{n.BracketStart, n.BracketStop}
		}
		return out
	}

	d := h.post("/api/notehead?part=0&measure=0&at=0&sel=0:0:2,0:0:0,0:0:1&run=toggle")
	want := [3][2]bool{{true, false}, {false, false}, {false, true}}
	if got := ends(); got != want || d["run"] != true {
		t.Errorf("the run's ends are %v, want %v (%v)", got, want, d)
	}
	// Taken off by its two ends alone.
	h.post("/api/notehead?part=0&measure=0&at=0&sel=0:0:0,0:0:2&run=0")
	if got := ends(); got != ([3][2]bool{}) {
		t.Errorf("taken off, the ends are still %v", got)
	}
	// One note alone is that note in brackets.
	h.post("/api/notehead?part=0&measure=0&at=0&sel=0:0:1&run=toggle")
	if got := ends(); got != ([3][2]bool{{}, {true, true}, {}}) {
		t.Errorf("one note picked up: %v", got)
	}
	// Made longer, it is one run: the end left inside is cleared.
	h.post("/api/notehead?part=0&measure=0&at=0&sel=0:0:0,0:0:1,0:0:2&run=toggle")
	if got := ends(); got != want {
		t.Errorf("made longer the ends are %v, want %v", got, want)
	}
	d = h.post("/api/notehead?part=0&measure=0&at=0&sel=0:0:0,0:0:1,0:0:2&run=toggle")
	if got := ends(); got != ([3][2]bool{}) || d["run"] != false {
		t.Errorf("toggled again the ends are %v (%v)", got, d)
	}
	if msg := h.postFails("/api/notehead?part=0&measure=0&at=0&sel=0:0:0&run=maybe"); msg == "" {
		t.Errorf("run=maybe was taken")
	}
}
