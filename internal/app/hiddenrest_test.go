/*
 * hiddenrest_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// Anything picked up can be taken off the page and put back. It keeps its
// room and its time either way; only the printing changes. See
// model.Marks.Hidden.
func TestWhatIsPickedUpCanBeMadeInvisibleAndBack(t *testing.T) {
	h := newHarness(t)
	h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=rest")
	h.note(0, 0, 4, "quarter")

	rest := func() *model.Rest {
		r, ok := h.elements(0, 0)[0].(*model.Rest)
		if !ok {
			t.Fatalf("the first element is a %T, want the rest", h.elements(0, 0)[0])
		}
		return r
	}
	note := func() *model.Note {
		n, ok := h.elements(0, 0)[1].(*model.Note)
		if !ok {
			t.Fatalf("the second element is a %T, want the note", h.elements(0, 0)[1])
		}
		return n
	}

	// The one command turns the thing over.
	d := h.post("/api/hidden?part=0&measure=0&at=1")
	if d["hidden"] != true || !rest().Hidden {
		t.Errorf("the rest is still printed: %v", d)
	}
	if want := (model.Duration{Num: 1, Den: 4}); rest().Dur.Cmp(want) != 0 {
		t.Errorf("hiding the rest changed its length to %s", rest().Dur)
	}
	d = h.post("/api/hidden?part=0&measure=0&at=1")
	if d["hidden"] != false || rest().Hidden {
		t.Errorf("the rest did not come back: %v", d)
	}

	// A note as much as a rest.
	d = h.post("/api/hidden?part=0&measure=0&at=2")
	if d["hidden"] != true || !note().Marks.Hidden {
		t.Errorf("the note is still printed: %v", d)
	}

	// A selection with some of it hidden is hidden as a whole, and only a
	// selection hidden throughout comes back.
	d = h.post("/api/hidden?part=0&measure=0&at=1&sel=0:0:0,0:0:1")
	if d["hidden"] != true || !rest().Hidden || !note().Marks.Hidden {
		t.Errorf("a half-hidden selection was not hidden as a whole: %v", d)
	}
	d = h.post("/api/hidden?part=0&measure=0&at=1&sel=0:0:0,0:0:1")
	if d["hidden"] != false || rest().Hidden || note().Marks.Hidden {
		t.Errorf("a hidden selection did not come back as a whole: %v", d)
	}

	// Said outright, it is what was said.
	h.post("/api/hidden?part=0&measure=0&at=2&hidden=1")
	h.post("/api/hidden?part=0&measure=0&at=2&hidden=1")
	if !note().Marks.Hidden {
		t.Error("hidden=1 twice over showed the note")
	}
	h.post("/api/hidden?part=0&measure=0&at=2&hidden=0")
	if note().Marks.Hidden {
		t.Error("hidden=0 left the note hidden")
	}

	// With nothing there, nothing to hide.
	if msg := h.postFails("/api/hidden?part=0&measure=3&at=1"); msg == "" {
		t.Error("hiding an element of a bar that is not there was taken")
	}
}

// An invisible note is not played. It takes its time — the note after it
// starts where it would have — and makes no sound, alone or in a chord, and
// a note tied into it is let go where the invisible one begins.
func TestAnInvisibleNoteIsNotPlayed(t *testing.T) {
	q := model.Duration{Num: 1, Den: 4}
	at := func(s model.Step) model.Pitch { return model.Pitch{Step: s, Octave: 4} }
	held := &model.Note{Pitch: at(model.StepC), Dur: q}
	held.TieStart = true
	silent := &model.Note{Pitch: at(model.StepC), Dur: q}
	silent.TieStop, silent.Marks.Hidden = true, true
	chord := &model.Chord{Dur: q, Notes: []*model.Note{
		{Pitch: at(model.StepE), Dur: q}, {Pitch: at(model.StepG), Dur: q},
	}}
	chord.Marks.Hidden = true
	after := &model.Note{Pitch: at(model.StepB), Dur: q}

	s := model.NewScore()
	s.Parts[0].Measures[0].Voices[0].Elements = []model.Element{held, silent, chord, after}
	events := buildPlayback(s).Events
	if len(events) != 2 {
		t.Fatalf("%d notes played, want the C and the B: %+v", len(events), events)
	}
	c, b := events[0], events[1]
	if c.MIDI != at(model.StepC).MIDI() || b.MIDI != at(model.StepB).MIDI() {
		t.Fatalf("played %d and %d, want the C and the B", c.MIDI, b.MIDI)
	}
	beat := b.Start / 3
	if c.Start != 0 || c.Dur > beat+1e-9 {
		t.Errorf("the C sounds for %.3f from %.3f, want no longer than its own beat of %.3f",
			c.Dur, c.Start, beat)
	}
	if b.Start <= 0 {
		t.Errorf("the B starts at %.3f, want after the three beats before it", b.Start)
	}
}
