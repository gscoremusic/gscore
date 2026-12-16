/*
 * clefchoice_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The clef window's two questions: which staves the clef goes on, and what
 * becomes of the notes already written.
 */

package app

import (
	"encoding/json"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// pianoHarness is a piano, two staves under a brace, with a middle C
// written on the upper staff and a C below it on the lower.
func pianoHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	stavesFor(t, h, 2)
	h.app.mu.Lock()
	s := h.app.score
	s.Groups = []model.StaffGroup{{First: 0, Last: 1, Symbol: model.GroupBrace, Barlines: true, Name: "Piano"}}
	s.Parts[1].Clef = model.Bass
	for i, octave := range []int{4, 3} {
		s.Parts[i].Measures[0].Voices[0].Elements = []model.Element{&model.Note{
			Pitch: model.Pitch{Step: model.StepC, Octave: octave},
			Dur:   model.Duration{Num: 1, Den: 1},
		}}
	}
	h.app.mu.Unlock()
	return h
}

func firstPitch(h *harness, part int) model.Pitch {
	h.app.mu.RLock()
	defer h.app.mu.RUnlock()
	return h.app.score.Parts[part].Measures[0].Voices[0].Elements[0].(*model.Note).Pitch
}

func TestTheClefWindowKnowsThePianoHasTwoStaves(t *testing.T) {
	h := pianoHarness(t)
	var got struct {
		Staves int `json:"staves"`
		Clefs  []struct {
			Value, Name, Group string
		} `json:"clefs"`
	}
	if err := json.Unmarshal([]byte(h.get("/api/clefs?part=1")), &got); err != nil {
		t.Fatal(err)
	}
	if got.Staves != 2 {
		t.Errorf("the piano reads %d staves", got.Staves)
	}
	groups := map[string]int{}
	for _, c := range got.Clefs {
		groups[c.Group]++
	}
	if groups["Treble clefs"] != 6 || groups["Alto clefs"] != 5 ||
		groups["Bass clefs"] != 7 || groups["Other clefs"] != 3 {
		t.Errorf("the rows are %v", groups)
	}
}

func TestAClefGoesOnEveryStaffOfTheInstrumentWhenAsked(t *testing.T) {
	h := pianoHarness(t)
	h.post("/api/clef?part=0&measure=0&clef=alto&staves=instrument")
	h.app.mu.RLock()
	upper, lower := h.app.score.Parts[0].Clef, h.app.score.Parts[1].Clef
	h.app.mu.RUnlock()
	if upper != model.Alto || lower != model.Alto {
		t.Errorf("the staves are in %s and %s, want alto on both", upper, lower)
	}

	// And only this one, when that is what was asked.
	h = pianoHarness(t)
	h.post("/api/clef?part=0&measure=0&clef=alto")
	h.app.mu.RLock()
	lower = h.app.score.Parts[1].Clef
	h.app.mu.RUnlock()
	if lower != model.Bass {
		t.Errorf("the lower staff went into %s", lower)
	}
}

func TestTheNotesKeepTheirPitchesOrTheirLines(t *testing.T) {
	// The same pitch: middle C is still middle C under the bass clef, and
	// sits on its ledger line above the staff.
	h := pianoHarness(t)
	h.post("/api/clef?part=0&measure=0&clef=bass")
	if got := firstPitch(h, 0); got != (model.Pitch{Step: model.StepC, Octave: 4}) {
		t.Errorf("keeping pitches, middle C became %v", got)
	}

	// The same line: the C in the third space of a treble staff is read as
	// the E in the third space of a bass staff.
	h = pianoHarness(t)
	h.post("/api/clef?part=0&measure=0&clef=bass&notes=lines")
	if got := firstPitch(h, 0); got != (model.Pitch{Step: model.StepE, Octave: 2}) {
		t.Errorf("keeping lines, middle C became %v", got)
	}
}

// The one the window gives as its example: a part written in the treble
// clef that should have sounded an octave lower. Keeping the lines, the
// notes stay where they are and sound an octave down; keeping the pitches,
// they sound as they did and are written an octave up.
func TestAnOctaveOnTheClefIsHeardOrWritten(t *testing.T) {
	heard := func(h *harness) int {
		h.app.mu.RLock()
		defer h.app.mu.RUnlock()
		p := h.app.score.Parts[0]
		n := p.Measures[0].Voices[0].Elements[0].(*model.Note)
		return sounding(p, n.Pitch, 0).MIDI()
	}
	h := pianoHarness(t)
	h.post("/api/clef?part=0&measure=0&clef=treble8vb&notes=lines")
	if got := firstPitch(h, 0); got.Octave != 4 {
		t.Errorf("keeping lines, the note moved to octave %d", got.Octave)
	}
	if got := heard(h); got != 48 {
		t.Errorf("keeping lines, it sounds as MIDI %d, want 48", got)
	}

	h = pianoHarness(t)
	h.post("/api/clef?part=0&measure=0&clef=treble8vb")
	if got := firstPitch(h, 0); got.Octave != 5 {
		t.Errorf("keeping pitches, the note is written in octave %d, want 5", got.Octave)
	}
	if got := heard(h); got != 60 {
		t.Errorf("keeping pitches, it sounds as MIDI %d, want 60", got)
	}
}
