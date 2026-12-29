/*
 * onehead_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"math"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

/*
 * One notehead for two voices on the same note.
 *
 * Reported from a held B flat, a dotted eighth with its flag up, that is
 * also the first of three sixteenths beamed under it: printed as one
 * notehead with a stem each way, and drawn here as two, side by side.
 */

// firstHeads is where the noteheads of the first moment of the bar are: the
// two voices' first notes.
func firstHeads(t *testing.T, lay *Layout) []Glyph {
	t.Helper()
	var heads []Glyph
	for _, g := range lay.Glyphs {
		if has(g.Name, "notehead") {
			heads = append(heads, g)
		}
	}
	if len(heads) < 2 {
		t.Fatalf("%d noteheads drawn, want one for each voice at least", len(heads))
	}
	left := heads[0].X
	for _, g := range heads {
		left = math.Min(left, g.X)
	}
	var out []Glyph
	for _, g := range heads {
		if g.X < left+1.5 {
			out = append(out, g)
		}
	}
	return out
}

func TestTwoVoicesOnTheSameNoteShareOneNotehead(t *testing.T) {
	opt := DefaultOptions()
	opt.Mode = Strip
	flat := func(d model.Duration) *model.Note {
		n := noteAt(model.StepB, 5, d)
		n.Pitch.Alter = -1
		return n
	}
	// A dotted eighth held over three sixteenths that begin on it.
	lay := Engrave(twoVoices(
		[]model.Element{flat(model.Duration{Num: 3, Den: 16}), &model.Rest{Dur: model.Duration{Num: 13, Den: 16}}},
		[]model.Element{
			flat(sixteenth), noteAt(model.StepA, 5, sixteenth), noteAt(model.StepG, 5, sixteenth),
			&model.Rest{Dur: model.Duration{Num: 13, Den: 16}},
		},
	), opt)

	heads := firstHeads(t, lay)
	if len(heads) != 2 {
		t.Fatalf("%d noteheads at the first moment, want the two voices'", len(heads))
	}
	if math.Abs(heads[0].X-heads[1].X) > 0.01 {
		t.Errorf("the two voices' B flats are at %.2f and %.2f, want them in one place",
			heads[0].X, heads[1].X)
	}
	// A stem each way from it: the flag over it and the beam under.
	up, down := 0, 0
	for _, l := range stems(lay) {
		if l.X1 < heads[0].X-0.3 || l.X1 > heads[0].X+1.5 {
			continue
		}
		if math.Abs(l.Y1-heads[0].Y) > 0.6 {
			continue
		}
		if l.Y2 < l.Y1 {
			up++
		} else {
			down++
		}
	}
	if up != 1 || down != 1 {
		t.Errorf("%d stems up and %d down from the shared notehead, want one of each", up, down)
	}
}

// Where one head cannot stand for both, they are still set side by side.
func TestTwoVoicesAreStillSetApartWhereOneNoteheadCannotSayBoth(t *testing.T) {
	half := model.Duration{Num: 1, Den: 2}
	quarter := model.Duration{Num: 1, Den: 4}
	sharp := noteAt(model.StepB, 4, quarter)
	sharp.Pitch.Alter = 1
	for _, c := range []struct {
		what          string
		first, second []model.Element
	}{
		{"a half note and a quarter, which are drawn differently",
			[]model.Element{noteAt(model.StepB, 4, half), noteAt(model.StepB, 4, half)},
			[]model.Element{noteAt(model.StepB, 4, quarter), &model.Rest{Dur: quarter}, &model.Rest{Dur: half}}},
		{"a B and a B sharp, which are two notes on one line",
			[]model.Element{noteAt(model.StepB, 4, quarter), &model.Rest{Dur: quarter}, &model.Rest{Dur: half}},
			[]model.Element{sharp, &model.Rest{Dur: quarter}, &model.Rest{Dur: half}}},
		{"a note and a chord that meets it",
			[]model.Element{noteAt(model.StepB, 4, quarter), &model.Rest{Dur: quarter}, &model.Rest{Dur: half}},
			[]model.Element{stackAt(quarter, pitchAt(model.StepG, 4), pitchAt(model.StepB, 4)),
				&model.Rest{Dur: quarter}, &model.Rest{Dur: half}}},
	} {
		opt := DefaultOptions()
		opt.Mode = Strip
		lay := Engrave(twoVoices(c.first, c.second), opt)
		heads := firstHeads(t, lay)
		apart := false
		for _, g := range heads[1:] {
			if math.Abs(g.X-heads[0].X) > 0.5 {
				apart = true
			}
		}
		if !apart {
			t.Errorf("%s: every notehead is at %.2f, want the voices side by side", c.what, heads[0].X)
		}
	}
}

// The same where the second voice is the upper line and the stems are turned
// round for it: the unison is still one notehead, with the second voice's
// stem up and the first's down.
//
// Reported straight after the first case was built: "I am not seeing the
// shared notehead in this case." The bar was written with the held notes in
// the second voice, and the test for sharing took the first voice to be on
// top.
func TestTheSecondVoiceOnTopSharesANoteheadToo(t *testing.T) {
	opt := DefaultOptions()
	opt.Mode = Strip
	eighth := model.Duration{Num: 1, Den: 8}
	lay := Engrave(twoVoices(
		// The moving line, lower wherever the two sound together.
		[]model.Element{
			noteAt(model.StepA, 5, sixteenth), noteAt(model.StepG, 5, sixteenth),
			noteAt(model.StepF, 5, sixteenth), noteAt(model.StepE, 5, sixteenth),
			&model.Rest{Dur: model.Duration{Num: 3, Den: 4}},
		},
		// The held one, over it.
		[]model.Element{
			noteAt(model.StepA, 5, eighth), noteAt(model.StepA, 5, eighth),
			&model.Rest{Dur: model.Duration{Num: 3, Den: 4}},
		},
	), opt)

	heads := firstHeads(t, lay)
	if len(heads) != 2 {
		t.Fatalf("%d noteheads at the first moment, want the two voices'", len(heads))
	}
	if math.Abs(heads[0].X-heads[1].X) > 0.01 {
		t.Errorf("the two voices' As are at %.2f and %.2f, want them in one place",
			heads[0].X, heads[1].X)
	}
}
