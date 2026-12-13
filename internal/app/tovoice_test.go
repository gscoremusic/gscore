/*
 * tovoice_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * "If I select this and it shows voice 2, fine. However if I click on 1 I
 * expect it to change to voice 1."
 */

package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// spellLine is a line of music as a test reads it: n for a note, c for a chord,
// r for a rest, with the value after it.
func spellLine(v *model.Voice) string {
	if v == nil {
		return ""
	}
	var parts []string
	for _, el := range v.Elements {
		k := "?"
		switch el.(type) {
		case *model.Note:
			k = "n"
		case *model.Chord:
			k = "c"
		case *model.Rest:
			k = "r"
		}
		parts = append(parts, fmt.Sprintf("%s%d/%d", k, el.Duration().Num, el.Duration().Den))
	}
	return strings.Join(parts, " ")
}

func lineIn(h *harness, bar, v int) string {
	h.app.mu.RLock()
	defer h.app.mu.RUnlock()
	m := h.app.score.Parts[0].Measures[bar]
	if v >= len(m.Voices) {
		return ""
	}
	return spellLine(m.Voices[v])
}

func voicesIn(h *harness, bar int) int {
	h.app.mu.RLock()
	defer h.app.mu.RUnlock()
	return len(h.app.score.Parts[0].Measures[bar].Voices)
}

// The case in the screenshot: the first line stops partway through the bar
// and the notes after it were written in the second. Moved, they carry the
// first line on, and the second is gone.
func TestNotesAfterTheEndOfTheFirstLineCarryItOn(t *testing.T) {
	h := newHarness(t)
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=rest")
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	// The second line: a half rest, then two eighths.
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=half&kind=rest&voice=1")
	h.post("/api/insert?part=0&measure=0&at=-1&step=6&dur=eighth&kind=note&voice=1")
	h.post("/api/insert?part=0&measure=0&at=-1&step=7&dur=eighth&kind=note&voice=1")

	d := h.post("/api/tovoice?to=0&sel=0:0:1/1,0:0:1/2")
	if d["moved"] != float64(2) {
		t.Fatalf("moved %v", d)
	}
	if got, want := lineIn(h, 0, 0), "r1/4 n1/4 n1/8 n1/8"; got != want {
		t.Errorf("the first line is %q, want %q", got, want)
	}
	if n := voicesIn(h, 0); n != 1 {
		t.Errorf("the bar still has %d lines", n)
	}
}

func TestANoteMovedOverRestsTakesTheirPlace(t *testing.T) {
	h := newHarness(t)
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=half&kind=rest")
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	h.post("/api/insert?part=0&measure=0&at=-1&step=0&dur=quarter&kind=rest&voice=1")
	h.post("/api/insert?part=0&measure=0&at=-1&step=0&dur=quarter&kind=note&voice=1")
	h.post("/api/tovoice?to=0&sel=0:0:1/1")
	if got, want := lineIn(h, 0, 0), "n1/4 n1/4 r1/4 n1/4"; got != want {
		t.Errorf("the first line is %q, want %q", got, want)
	}
}

func TestANoteMovedOntoANoteOfItsLengthMakesAChord(t *testing.T) {
	h := newHarness(t)
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=half&kind=note")
	h.post("/api/insert?part=0&measure=0&at=-1&step=0&dur=half&kind=note&voice=1")
	h.post("/api/tovoice?to=0&sel=0:0:1/0")
	if got, want := lineIn(h, 0, 0), "c1/2"; got != want {
		t.Errorf("the first line is %q, want %q", got, want)
	}
	if n := voicesIn(h, 0); n != 1 {
		t.Errorf("the bar still has %d lines", n)
	}
}

func TestANoteIsNotMovedOntoNotesThatDoNotLineUp(t *testing.T) {
	h := newHarness(t)
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	h.post("/api/insert?part=0&measure=0&at=-1&step=0&dur=half&kind=note&voice=1")
	if msg := h.postFails("/api/tovoice?to=0&sel=0:0:1/0"); !strings.Contains(msg, "notes there") {
		t.Errorf("refused with %q", msg)
	}
	if got := lineIn(h, 0, 1); got != "n1/2" {
		t.Errorf("the second line became %q", got)
	}
}

// And the other way: a note of the first line given to a second, which is
// how a second line is begun under music already written.
func TestANoteOfTheFirstLineMovesToTheSecond(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 4; i++ {
		h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	}
	h.post("/api/tovoice?to=1&sel=0:0:2")
	if got, want := lineIn(h, 0, 0), "n1/4 n1/4 r1/4 n1/4"; got != want {
		t.Errorf("the first line is %q, want %q", got, want)
	}
	if got, want := lineIn(h, 0, 1), "r1/2 n1/4"; got != want {
		t.Errorf("the second line is %q, want %q", got, want)
	}
}
