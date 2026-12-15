/*
 * slashes_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Slash notation: a slash on every beat of a bar to comp in, and a rhythm
 * written as slashes, its voicing left to the player. See slashes.go.
 */

package app

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// oneBar puts a single bar of the given meter on the score's first staff,
// holding what is given.
func oneBar(h *harness, beats, value int, els ...model.Element) {
	p := h.app.score.Parts[0]
	p.Clef = model.Treble
	p.Time = model.TimeSignature{Beats: beats, BeatValue: value}
	p.Measures = []*model.Measure{{Voices: []*model.Voice{{Elements: els}}}}
}

func TestABarIsFilledWithASlashOnEveryBeat(t *testing.T) {
	h := newHarness(t)
	// A bar with a chord symbol over its rest, and a note it is to lose.
	rest := &model.Rest{Dur: model.Duration{Num: 1, Den: 2}}
	rest.Chord = &model.ChordSymbol{Root: "C"}
	g := &model.Note{Pitch: model.Pitch{Step: model.StepG, Octave: 4}, Dur: model.Duration{Num: 1, Den: 2}}
	oneBar(h, 4, 4, rest, g)

	h.post("/api/slashfill?part=0&measure=0")

	els := h.app.score.Parts[0].Measures[0].Voices[0].Elements
	if len(els) != 4 {
		t.Fatalf("the bar holds %d elements, want a slash for each of four beats", len(els))
	}
	for i, el := range els {
		n, ok := el.(*model.Note)
		if !ok {
			t.Fatalf("beat %d is %T", i+1, el)
		}
		if n.Head != model.HeadSlash || !n.Stemless ||
			n.Dur.Cmp(model.Duration{Num: 1, Den: 4}) != 0 {
			t.Errorf("beat %d: head %v, stemless %v, %v", i+1, n.Head, n.Stemless, n.Dur)
		}
		// On the middle line of the treble staff, should anybody turn
		// them back into notes.
		if n.Pitch.MIDI() != 71 {
			t.Errorf("beat %d is written at %v, not the middle line", i+1, n.Pitch)
		}
	}
	if c := els[0].(*model.Note).Chord; c == nil || c.Root != "C" {
		t.Errorf("the chord symbol was lost: %+v", c)
	}

	// And it is one step to take back.
	h.post("/api/undo")
	if got := len(h.app.score.Parts[0].Measures[0].Voices[0].Elements); got != 2 {
		t.Errorf("after undo the bar holds %d elements, want the rest and the note", got)
	}
}

func TestACompoundBarIsFilledByItsBeats(t *testing.T) {
	h := newHarness(t)
	oneBar(h, 6, 8, &model.Rest{Dur: model.Duration{Num: 3, Den: 4}})
	h.post("/api/slashfill?part=0&measure=0")
	els := h.app.score.Parts[0].Measures[0].Voices[0].Elements
	if len(els) != 2 || els[0].Duration().Cmp(model.Duration{Num: 3, Den: 8}) != 0 {
		t.Errorf("6/8 was filled with %d slashes of %v, want two dotted quarters",
			len(els), els[0].Duration())
	}
}

func TestRhythmicSlashesComeOffAgain(t *testing.T) {
	h := newHarness(t)
	fs := model.Pitch{Step: model.StepF, Octave: 4, Alter: 1}
	oneBar(h, 4, 4,
		&model.Note{Pitch: fs, Dur: model.Duration{Num: 1, Den: 1}})

	d := h.post("/api/notehead?part=0&measure=0&at=1&shape=slash&toggle=1")
	n := h.app.score.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Note)
	if n.Head != model.HeadSlash || d["shape"] != "slash" {
		t.Fatalf("the note is %v after the first toggle (%v)", n.Head, d["shape"])
	}
	d = h.post("/api/notehead?part=0&measure=0&at=1&shape=slash&toggle=1")
	if n.Head != model.HeadNormal || d["shape"] != "normal" {
		t.Errorf("the note is %v after the second toggle (%v)", n.Head, d["shape"])
	}
	if n.Pitch != fs {
		t.Errorf("the note came back as %v, want the F sharp it was", n.Pitch)
	}
}

func TestASlashIsNotPlayed(t *testing.T) {
	q := model.Duration{Num: 1, Den: 4}
	s := model.NewScore()
	s.Parts[0].Measures = []*model.Measure{{Voices: []*model.Voice{{Elements: []model.Element{
		&model.Note{Pitch: model.Pitch{Step: model.StepB, Octave: 4}, Dur: q, Head: model.HeadSlash},
		&model.Chord{Dur: q, Notes: []*model.Note{
			{Pitch: model.Pitch{Step: model.StepC, Octave: 4}, Dur: q, Head: model.HeadSlash},
			{Pitch: model.Pitch{Step: model.StepE, Octave: 4}, Dur: q, Head: model.HeadSlash},
		}},
		&model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 5}, Dur: q},
		&model.Rest{Dur: q},
	}}}}}
	pb := buildPlayback(s)
	if len(pb.Events) != 1 || pb.Events[0].MIDI != 72 {
		t.Errorf("%d sounds, want only the C written as a note: %+v", len(pb.Events), pb.Events)
	}
}

// Slash from the Notehead menu with bars picked up: the editor names every
// element of them, rests among the notes, and every note becomes a slash.
func TestEveryNoteOfABarPickedUpTakesTheSlash(t *testing.T) {
	h := newHarness(t)
	q := model.Duration{Num: 1, Den: 4}
	note := func(s model.Step) *model.Note {
		return &model.Note{Pitch: model.Pitch{Step: s, Octave: 4}, Dur: q}
	}
	oneBar(h, 4, 4, note(model.StepC), &model.Rest{Dur: q}, note(model.StepE), note(model.StepG))

	h.post("/api/notehead?part=0&measure=0&at=0&shape=slash&sel=0:0:0,0:0:1,0:0:2,0:0:3")

	for i, el := range h.app.score.Parts[0].Measures[0].Voices[0].Elements {
		if n, ok := el.(*model.Note); ok && n.Head != model.HeadSlash {
			t.Errorf("element %d is still a %v", i, n.Head)
		}
	}
}

// The / key: a slash written as a note is, of the palette's length, on the
// middle line wherever the cursor points; a quarter with no stem, an eighth
// with its stem for the beam.
func TestASlashIsTypedLikeANote(t *testing.T) {
	h := newHarness(t)
	oneBar(h, 4, 4)
	h.post("/api/insert?part=0&measure=0&at=0&kind=slash&dur=quarter&step=9")
	h.post("/api/insert?part=0&measure=0&at=1&kind=slash&dur=eighth&step=-3")
	els := h.app.score.Parts[0].Measures[0].Voices[0].Elements
	if len(els) != 2 {
		t.Fatalf("the bar holds %d elements, want two slashes", len(els))
	}
	for i, stemless := range []bool{true, false} {
		n, ok := els[i].(*model.Note)
		if !ok {
			t.Fatalf("element %d is %T", i, els[i])
		}
		if n.Head != model.HeadSlash || n.Pitch.MIDI() != 71 || n.Stemless != stemless {
			t.Errorf("slash %d: head %v at %v, stemless %v", i, n.Head, n.Pitch, n.Stemless)
		}
	}
}
