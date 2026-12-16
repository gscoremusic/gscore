/*
 * tremolostroke_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave_test

import (
	"math"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/smufl"
)

// The test suite's chord tremolos: a quarter chord with four strokes, two
// beamed eighth chords with two and one, a flagged eighth chord with three
// and an unmeasured roll. Each set of strokes was drawn into something —
// across the noteheads of the beamed chords, through the flag of the
// eighth, down onto the top note of the quarter.
const chordTremolos = "../format/musicxml/testdata/suite/21g-Chords-Tremolos.musicxml"

// inkBox is where a glyph's ink is on the page: the font's box, which is
// drawn upwards from the glyph's origin, put where the glyph was put.
type inkBox struct{ left, right, top, bottom float64 }

func inkOf(t *testing.T, g engrave.Glyph) inkBox {
	t.Helper()
	b, ok := smufl.BBox(g.Name)
	if !ok {
		t.Fatalf("no box for %s", g.Name)
	}
	return inkBox{left: g.X + b.Left, right: g.X + b.Right, top: g.Y - b.Top, bottom: g.Y - b.Bottom}
}

// overlap is how far two boxes run into each other, the lesser of the two
// directions; nothing where they do not meet.
func overlap(a, b inkBox) float64 {
	w := math.Min(a.right, b.right) - math.Max(a.left, b.left)
	h := math.Min(a.bottom, b.bottom) - math.Max(a.top, b.top)
	if w <= 0 || h <= 0 {
		return 0
	}
	return math.Min(w, h)
}

func TestTremoloStrokesStayOffNoteheadsAndFlags(t *testing.T) {
	s, err := load(chordTremolos)
	if s == nil {
		t.Fatal(err)
	}
	lay := engrave.Engrave(s, engrave.DefaultOptions())

	var strokes, others []engrave.Glyph
	for _, g := range lay.Glyphs {
		switch {
		case strings.HasPrefix(g.Name, "tremolo"):
			strokes = append(strokes, g)
		case strings.HasPrefix(g.Name, "notehead"), strings.HasPrefix(g.Name, "flag"):
			others = append(others, g)
		}
	}
	if len(strokes) != 4 {
		t.Fatalf("%d runs of strokes, want 4", len(strokes))
	}
	// Not touching either: strokes drawn against a notehead read as part of
	// it, which is how the four on the quarter chord looked, sitting on its
	// top note. So each run is given a little air above and below before it
	// is checked, and has to stay clear with that.
	const touch, air = 0.05, 0.25
	for _, st := range strokes {
		box := inkOf(t, st)
		box.top -= air
		box.bottom += air
		for _, o := range others {
			if d := overlap(box, inkOf(t, o)); d > touch {
				t.Errorf("%s at (%.2f, %.2f) is %.2f spaces from the %s at (%.2f, %.2f), want %.2f",
					st.Name, st.X, st.Y, air-d, o.Name, o.X, o.Y, air)
			}
		}
	}
	// And they are kept off the beam, which lies across the top of the
	// two beamed chords.
	for _, st := range strokes {
		box := inkOf(t, st)
		for _, q := range lay.Quads {
			beam := inkBox{left: q.X[0], right: q.X[1],
				top:    math.Min(math.Min(q.Y[0], q.Y[1]), math.Min(q.Y[2], q.Y[3])),
				bottom: math.Max(math.Max(q.Y[0], q.Y[1]), math.Max(q.Y[2], q.Y[3]))}
			if d := overlap(box, beam); d > touch {
				t.Errorf("%s at (%.2f, %.2f) runs %.2f spaces into the beam", st.Name, st.X, st.Y, d)
			}
		}
	}
}

// A beam reaches to the outside of the stems at its ends. Laid from the
// middle of one end stem to the middle of the other, each end stem stood
// half its width out past the beam, a notch at every corner.
func TestABeamEndsFlushWithItsOuterStems(t *testing.T) {
	s, err := load(chordTremolos)
	if s == nil {
		t.Fatal(err)
	}
	opt := engrave.DefaultOptions()
	lay := engrave.Engrave(s, opt)
	half := opt.Defaults.StemThickness / 2

	if len(lay.Quads) != 1 {
		t.Fatalf("%d beams, want the one over the two eighth chords", len(lay.Quads))
	}
	q := lay.Quads[0]
	var stems []float64
	for _, l := range lay.Lines {
		if l.X1 == l.X2 && math.Abs(l.Thickness-opt.Defaults.StemThickness) < 1e-9 {
			stems = append(stems, l.X1)
		}
	}
	near := func(x float64) bool {
		for _, s := range stems {
			if math.Abs(s-x) < 1e-6 {
				return true
			}
		}
		return false
	}
	if !near(q.X[0] + half) {
		t.Errorf("the beam starts at %.3f, which is the outer edge of no stem", q.X[0])
	}
	if !near(q.X[1] - half) {
		t.Errorf("the beam ends at %.3f, which is the outer edge of no stem", q.X[1])
	}
}
