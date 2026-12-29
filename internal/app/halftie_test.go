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

// A tie written over a rest: the note after the rest is the one it runs to.
// The rest keeps a line of music in its place in the bar — in a second
// voice it is usually not even printed — and the note is held across it.
// "How can I add a tie between the A and the next A that comes after the
// 16th rest?"
func TestATieOverARestHoldsTheNoteThroughIt(t *testing.T) {
	h := written(t, "a5", "eighth", "r", "sixteenth", "a5", "eighth",
		"g5", "sixteenth")
	// The first A picked up, and T.
	h.post("/api/tie?tie=on&sel=0:0:0")
	els := h.app.score.Parts[0].Measures[0].Voices[0].Elements
	if !els[0].(*model.Note).TieStart || !els[2].(*model.Note).TieStop {
		t.Fatal("the tie is not written from the A to the A after the rest")
	}

	// One curve, to the second A and not to the rest.
	lay := engrave.Engrave(h.app.score, engrave.DefaultOptions())
	if len(lay.Curves) != 1 {
		t.Fatalf("got %d curves, want 1", len(lay.Curves))
	}
	var rest, second float64
	for _, hit := range lay.Hits {
		for _, el := range hit.Elements {
			switch {
			case hit.Measure == 0 && el.Index == 1:
				rest = el.X
			case hit.Measure == 0 && el.Index == 2:
				second = el.X
			}
		}
	}
	if end := lay.Curves[0].X2; end <= rest+1 || end > second {
		t.Errorf("the tie ends at %.2f; the rest is at %.2f and the A it is "+
			"tied to at %.2f", end, rest, second)
	}

	// And one A, from where the first is struck to where the second ends.
	ev := buildPlayback(h.app.score).Events
	if len(ev) != 2 {
		t.Fatalf("%d notes sounded, want 2: the A and the G: %+v", len(ev), ev)
	}
	sixteenth := ev[1].Dur
	if want := 5 * sixteenth; math.Abs(ev[0].Dur-want) > 1e-6 {
		t.Errorf("the held A lasts %v, want %v: an eighth, the rest and an "+
			"eighth", ev[0].Dur, want)
	}
	if math.Abs(ev[1].Start-(ev[0].Start+ev[0].Dur)) > 1e-6 {
		t.Errorf("the G is at %v; the A under the tie ends at %v",
			ev[1].Start, ev[0].Start+ev[0].Dur)
	}
}

// Only rests are held through. A tie left open, other notes played, and
// the same pitch later saying a tie arrives is a file's loose end and not a
// note held under everything between.
func TestATieIsNotHeldThroughOtherNotes(t *testing.T) {
	h := written(t, "a5", "eighth", "g5", "eighth", "a5", "eighth")
	els := h.app.score.Parts[0].Measures[0].Voices[0].Elements
	els[0].(*model.Note).TieStart = true
	els[2].(*model.Note).TieStop = true

	ev := buildPlayback(h.app.score).Events
	eighth := ev[1].Dur
	if ev[0].Dur > 2*eighth+1e-6 {
		t.Errorf("the first A lasts %v, through the G after it (an eighth "+
			"is %v)", ev[0].Dur, eighth)
	}
}
