/*
 * hairpindynamic_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A hairpin runs from one dynamic to another, on their line.
 *
 * The p, the wedge opening out of it and the f it arrives at are read as
 * one marking. Drawn from notehead to notehead the wedge ran under both
 * letters, and placed clear of them it went below them — with the f it
 * ended at pushed down past its mouth onto a line of its own.
 */

package engrave

import (
	"math"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// swell is a bar of four quarter notes, with the dynamic from on the
// first, to on the note at last, and a hairpin of kind between them.
func swell(kind model.HairpinKind, from, to model.Dynamic, last int) *model.Score {
	s := model.NewScore()
	var els []model.Element
	for i := 0; i < 4; i++ {
		els = append(els, &model.Note{
			Pitch: PitchForStep(model.Treble, 4),
			Dur:   model.Duration{Num: 1, Den: 4},
		})
	}
	first, end := els[0].(*model.Note), els[last].(*model.Note)
	first.Dynamic, end.Dynamic = from, to
	first.Hairpin = &model.Hairpin{Kind: kind, Start: true}
	end.Hairpin = &model.Hairpin{Kind: kind, Stop: true}
	s.Parts[0].Measures[0].Voices[0].Elements = els
	return s
}

func TestAHairpinRunsBetweenItsDynamicsOnTheirLine(t *testing.T) {
	lay := Engrave(swell(model.Crescendo, model.Piano, model.Forte, 3), DefaultOptions())
	if len(lay.Dynamics) != 2 || len(lay.Hairpins) != 1 {
		t.Fatalf("%d dynamics and %d hairpins, want 2 and 1", len(lay.Dynamics), len(lay.Hairpins))
	}
	p, f, h := lay.Dynamics[0], lay.Dynamics[1], lay.Hairpins[0]
	if p.X > f.X {
		p, f = f, p
	}
	if h.X < p.X+p.Width {
		t.Errorf("the hairpin begins at %.2f, under the p, which ends at %.2f", h.X, p.X+p.Width)
	}
	if end := h.X + h.Width; end > f.X {
		t.Errorf("the hairpin ends at %.2f, under the f, which begins at %.2f", end, f.X)
	}
	// One line: the wedge's middle level with the middle of the letters.
	mid := h.Y + h.Height/2
	for _, d := range []DynamicPos{p, f} {
		if dm := d.Y + d.Height/2; math.Abs(dm-mid) > 0.3 {
			t.Errorf("the %s is centred at %.2f and the hairpin at %.2f: not one line", d.Name, dm, mid)
		}
	}
}

// Two dynamics two beats apart with a diminuendo between them: the notes
// are spaced so that there is a wedge to read, and not an accent sign.
func TestAHairpinBetweenTwoDynamicsHasRoomToBeOne(t *testing.T) {
	lay := Engrave(swell(model.Diminuendo, model.FortePiano, model.PP, 2), DefaultOptions())
	if len(lay.Hairpins) != 1 {
		t.Fatalf("%d hairpins, want 1", len(lay.Hairpins))
	}
	if w := lay.Hairpins[0].Width; w < hairpinRoom-0.01 {
		t.Errorf("the diminuendo is %.2f long, want at least %d", w, hairpinRoom)
	}
}
