/*
 * font_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package smufl

import (
	"math"
	"testing"
)

// Bravura answers as it always did, whichever way it is asked.
func TestBravuraIsTheDefaultAndUnchanged(t *testing.T) {
	f := FontNamed("")
	if !f.IsDefault() || FontNamed("no such font") != f {
		t.Fatalf("the default is %v", f.Name)
	}
	for _, g := range []string{"noteheadBlack", "accidentalSharp", "gClef", "segno"} {
		if f.Advance(g) != Advance(g) {
			t.Errorf("%s: %v against %v", g, f.Advance(g), Advance(g))
		}
	}
}

// Petaluma is measured by its own font, not Bravura's: its noteheads and
// its sharp are wider, and set by Bravura's numbers the sharp ran into
// the note.
func TestPetalumaIsMeasuredByItself(t *testing.T) {
	p := FontNamed("petaluma")
	if p.Name != "Petaluma" {
		t.Fatalf("got %s", p.Name)
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.02 }
	if w := p.Advance("noteheadBlack"); !near(w, 1.336) {
		t.Errorf("Petaluma's black notehead is %.3f wide, want 1.336", w)
	}
	if b, ok := p.BBox("accidentalSharp"); !ok || !near(b.Width(), 1.648) {
		t.Errorf("Petaluma's sharp box is %+v", b)
	}
	if !p.Has("gClef") || len(p.Data()) == 0 {
		t.Errorf("Petaluma has no treble clef")
	}
}

func TestPetalumaScriptMeasuresWords(t *testing.T) {
	f := TextFaceNamed("Petaluma Script")
	if f == nil {
		t.Fatal("no Petaluma Script")
	}
	if w := f.Width("Cmaj7"); w <= 1 || w > 6 {
		t.Errorf("Cmaj7 is %.2f ems", w)
	}
	if TextFaceNamed("") != nil {
		t.Errorf("no name is the score's own face")
	}
}
