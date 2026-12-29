/*
 * halftie_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"math"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
)

// A tie marked only on the note it leaves is still a tie: the engraver draws
// it to the note after, and what is drawn held is heard held.

// written writes notes into the first bar, a letter and a length each.
func written(t *testing.T, notes ...string) *harness {
	t.Helper()
	h := newHarness(t)
	for i := 0; i+1 < len(notes); i += 2 {
		kind, pitch := "note", "&pitch="+notes[i]
		if notes[i] == "r" {
			kind, pitch = "rest", ""
		}
		h.post("/api/insert?part=0&measure=0&at=-1&dur=" + notes[i+1] +
			"&kind=" + kind + pitch)
	}
	return h
}

func TestATieWithNoEndMarkedIsHeardAsItIsDrawn(t *testing.T) {
	// A sixteenth held into a quarter held into a sixteenth, with the end
	// of the first tie never marked on the quarter.
	h := written(t, "d5", "sixteenth", "e5", "sixteenth", "e5", "quarter",
		"e5", "sixteenth", "g5", "sixteenth")
	els := h.app.score.Parts[0].Measures[0].Voices[0].Elements
	els[1].(*model.Note).TieStart = true
	els[2].(*model.Note).TieStart = true
	els[3].(*model.Note).TieStop = true

	// Two curves on the page.
	lay := engrave.Engrave(h.app.score, engrave.DefaultOptions())
	if len(lay.Curves) != 2 {
		t.Fatalf("got %d curves, want 2", len(lay.Curves))
	}
	// And one E under them, as long as the three written.
	ev := buildPlayback(h.app.score).Events
	if len(ev) != 3 {
		t.Fatalf("%d notes sounded, want 3: the three Es are one: %+v", len(ev), ev)
	}
	want := ev[0].Dur * 6 // a sixteenth, a quarter and a sixteenth
	if math.Abs(ev[1].Dur-want) > 1e-6 {
		t.Errorf("the held E lasts %v, want %v", ev[1].Dur, want)
	}
	// Let go a breath before the G, and no more than one: the gap is the
	// held note's, not three quarters of a second's worth of a sixteenth's.
	if gap := ev[1].Dur * (1 - ev[1].Gate); gap > maxDetach+1e-6 {
		t.Errorf("the held E is let go %vs before the G, want at most %v",
			gap, maxDetach)
	}
	if math.Abs(ev[2].Start-(ev[1].Start+ev[1].Dur)) > 1e-6 {
		t.Errorf("the G is at %v; the E under the ties ends at %v",
			ev[2].Start, ev[1].Start+ev[1].Dur)
	}
}

func TestAHalfMarkedTieHoldsOnlyTheNoteAfterIt(t *testing.T) {
	for _, c := range []struct {
		name  string
		notes []string
		want  int
	}{
		{"into another pitch", []string{"e5", "quarter", "f5", "quarter"}, 2},
		{"past another pitch", []string{"e5", "quarter", "f5", "quarter", "e5", "quarter"}, 3},
		{"through a rest", []string{"e5", "quarter", "r", "quarter", "e5", "quarter"}, 2},
	} {
		h := written(t, c.notes...)
		h.app.score.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Note).TieStart = true
		if n := len(buildPlayback(h.app.score).Events); n != c.want {
			t.Errorf("%s: %d notes sounded, want %d", c.name, n, c.want)
		}
	}
}

func TestAHalfMarkedTieIsHeldOverTheBarline(t *testing.T) {
	h := written(t, "e5", "whole")
	h.post("/api/addmeasure")
	h.post("/api/insert?part=0&measure=1&at=-1&dur=whole&kind=note&pitch=e5")
	h.app.score.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Note).TieStart = true
	if n := len(buildPlayback(h.app.score).Events); n != 1 {
		t.Errorf("%d notes sounded, want 1", n)
	}
}

// One notehead of a chord held while the other is struck again.
func TestOneTiedNoteheadOfAChordIsHeld(t *testing.T) {
	h := newHarness(t)
	for bar := 0; bar < 2; bar++ {
		if bar > 0 {
			h.post("/api/addmeasure")
		}
		h.note(0, bar, 2, "whole")
		h.post("/api/addpitch?part=0&measure=" + itoa(bar) + "&index=0&step=6")
	}
	h.post("/api/tie?part=0&measure=0&at=1&step=6")
	ev := buildPlayback(h.app.score).Events
	if len(ev) != 3 {
		t.Fatalf("%d notes sounded, want 3: one held and one struck twice: %+v",
			len(ev), ev)
	}
}

// A tie arriving at a notehead with no sign on it holds the note it left.
//
// Reported from a chord of G and B flat tied over the barline to a G and a
// B: the B after the barline was written plain, as a tied note is read, and
// it was struck, natural, under the curve that said the B flat was still
// sounding.
func TestATieIntoAPlainNoteheadHoldsTheNoteItLeft(t *testing.T) {
	h := written(t, "b4", "whole")
	h.post("/api/addmeasure")
	h.post("/api/insert?part=0&measure=1&at=-1&dur=whole&kind=note&pitch=b4")
	flat := h.app.score.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Note)
	flat.Pitch.Alter = -1
	flat.TieStart = true
	h.app.score.SpellAccidentals()

	after := h.app.score.Parts[0].Measures[1].Voices[0].Elements[0].(*model.Note)
	if after.Accidental != model.NoAccidental {
		t.Fatalf("the B after the barline is printed with a %v: this is not the page reported", after.Accidental)
	}
	ev := buildPlayback(h.app.score).Events
	if len(ev) != 1 {
		t.Fatalf("%d notes sounded, want 1, the B flat held: %+v", len(ev), ev)
	}
	if ev[0].MIDI != 70 {
		t.Errorf("the held note is MIDI %d, want 70, the B flat", ev[0].MIDI)
	}
	if bar := buildPlayback(h.app.score).Duration / 2; math.Abs(ev[0].Dur-2*bar) > 1e-6 {
		t.Errorf("the B flat lasts %v, want both bars, %v", ev[0].Dur, 2*bar)
	}
}

// Where the page does say the note has changed, it has: a B flat and then a
// B with a natural in front of it are two notes, whatever curve joins them.
func TestATieIntoANoteheadWithItsOwnSignIsStruck(t *testing.T) {
	h := written(t, "b4", "half", "b4", "half")
	els := h.app.score.Parts[0].Measures[0].Voices[0].Elements
	flat := els[0].(*model.Note)
	flat.Pitch.Alter = -1
	flat.TieStart = true
	h.app.score.SpellAccidentals()

	if got := els[1].(*model.Note).Accidental; got == model.NoAccidental {
		t.Fatal("the B after the B flat has no natural in front of it")
	}
	ev := buildPlayback(h.app.score).Events
	if len(ev) != 2 {
		t.Fatalf("%d notes sounded, want 2: %+v", len(ev), ev)
	}
	if ev[0].MIDI != 70 || ev[1].MIDI != 71 {
		t.Errorf("sounded MIDI %d and %d, want 70 and 71", ev[0].MIDI, ev[1].MIDI)
	}
}

// And in a chord, each notehead by its own line: the G held as a G and the
// B flat as a B flat.
func TestATiedChordHoldsItsFlatOverTheBarline(t *testing.T) {
	h := newHarness(t)
	for bar := 0; bar < 2; bar++ {
		if bar > 0 {
			h.post("/api/addmeasure")
		}
		h.post("/api/insert?part=0&measure=" + itoa(bar) + "&at=-1&dur=whole&kind=note&pitch=g5")
		h.post("/api/addpitch?part=0&measure=" + itoa(bar) + "&index=0&step=11")
	}
	first := h.app.score.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Chord)
	for _, n := range first.Notes {
		if n.Pitch.Step == model.StepB {
			n.Pitch.Alter = -1
		}
		n.TieStart = true
	}
	h.app.score.SpellAccidentals()

	ev := buildPlayback(h.app.score).Events
	if len(ev) != 2 {
		t.Fatalf("%d notes sounded, want 2, both held: %+v", len(ev), ev)
	}
	for _, e := range ev {
		if e.MIDI != 79 && e.MIDI != 82 {
			t.Errorf("MIDI %d sounded, want the G, 79, and the B flat, 82", e.MIDI)
		}
	}
}
