/*
 * clefchange_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * "If I click on the clef here I want to be able to select it." A change of
 * clef inside the music is told to the editor, and can be taken away alone.
 */

package app

import (
	"encoding/json"
	"testing"
)

type clefHeader struct {
	Part    int    `json:"part"`
	Measure int    `json:"measure"`
	Kind    string `json:"kind"`
	Change  bool   `json:"change"`
	At      *int   `json:"at"`
}

func clefChanges(t *testing.T, h *harness) []clefHeader {
	t.Helper()
	var hits struct {
		Headers []clefHeader `json:"headers"`
	}
	if err := json.Unmarshal([]byte(h.get("/api/hits")), &hits); err != nil {
		t.Fatal(err)
	}
	var out []clefHeader
	for _, c := range hits.Headers {
		if c.Change {
			out = append(out, c)
		}
	}
	return out
}

func TestAClefChangeCanBeFoundAndTakenAwayAlone(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 12; i++ {
		h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	}
	// Bass from the head of bar 2, and treble again on its third note.
	h.post("/api/clef?part=0&measure=1&at=0&clef=bass")
	h.post("/api/clef?part=0&measure=1&sel=0:1:2&clef=treble")

	got := clefChanges(t, h)
	if len(got) != 2 {
		t.Fatalf("the editor is told of %d clef changes, want 2: %+v", len(got), got)
	}
	var head, mid *clefHeader
	for i := range got {
		if got[i].At == nil {
			head = &got[i]
		} else {
			mid = &got[i]
		}
	}
	if head == nil || head.Measure != 1 || mid == nil || *mid.At != 2 {
		t.Fatalf("the changes are %+v", got)
	}

	// The one at the head of the bar goes, and the one on the note stays.
	h.post("/api/clef?part=0&measure=1&clef=none&head=1")
	h.app.mu.RLock()
	m := h.app.score.Parts[0].Measures[1]
	headGone := m.Clef == nil
	midKept := marksOfElement(m.Voices[0].Elements[2]).Clef != nil
	h.app.mu.RUnlock()
	if !headGone || !midKept {
		t.Errorf("head gone %v, the one on the note kept %v", headGone, midKept)
	}
}

// A change of key in the middle of a line is told to the editor, so the
// naturals and the sharps of it can be clicked.
func TestAKeyChangeIsToldToTheEditor(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 12; i++ {
		h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	}
	h.post("/api/setkey?part=0&fifths=-1")
	h.post("/api/setkey?part=0&fifths=1&at=2")
	var hits struct {
		Headers []clefHeader `json:"headers"`
	}
	if err := json.Unmarshal([]byte(h.get("/api/hits")), &hits); err != nil {
		t.Fatal(err)
	}
	for _, c := range hits.Headers {
		if c.Change && c.Kind == "key" && c.Measure == 2 {
			return
		}
	}
	t.Errorf("the key change at bar 3 is not among %+v", hits.Headers)
}
