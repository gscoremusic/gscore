/*
 * kern_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package kern

import (
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

func row(tokens ...string) string { return strings.Join(tokens, "\t") }

// piece is a piano piece in a few bars with most of what a file says: an
// upbeat, a chord, a triplet, a hairpin, the right hand dividing into two
// voices and joining again, a grace note, the pedal, a repeat, a change of
// tempo and an octave line.
var piece = strings.Join([]string{
	"!!!COM: Composer, A.",
	"!!!OTL: Little Piece",
	"!!!OMD: Andante",
	row("**kern", "**kern", "**dynam"),
	row("*staff2", "*staff1", "*staff1/2"),
	row("*Ipiano", "*Ipiano", "*Ipiano"),
	row("*clefF4", "*clefG2", "*"),
	row("*k[b-]", "*k[b-]", "*"),
	row("*M3/4", "*M3/4", "*"),
	row("4C", "4c'", "p"),
	row("=1", "=1", "=1"),
	row("2.C 2.E 2.G", "(8dL", "<"),
	row(".", "8eJ", "."),
	row(".", "12fL", "."),
	row(".", "12g", "."),
	row(".", "12aJ)", "."),
	row(".", "[4b-", "["),
	row("=2", "=2", "=2"),
	row("*ped", "*^", "*"),
	row("!", "!", "!LO:TX:b:t=dolce", "!"),
	row("2D", "4b-]", "2dd", "f"),
	row(".", "8qcc", ".", "."),
	row(".", "4a", ".", "."),
	row("4F", "4g", "4ee", "."),
	row("*Xped", "*v", "*v", "*"),
	row("=3:|!", "=3:|!", "=3:|!"),
	"!!!OMD: Presto",
	row("*", "*8va", "*"),
	row("2.C", "2.ccc", "pp"),
	row("*", "*X8va", "*"),
	row("==", "==", "=="),
	row("*-", "*-", "*-"),
}, "\n")

func TestAKernScoreIsRead(t *testing.T) {
	s, err := Import(strings.NewReader(piece))
	if err != nil {
		t.Fatalf("read with %v", err)
	}
	if s.Identity.Title != "Little Piece" || s.Identity.Composer != "A. Composer" || s.Tempo.Text != "Andante" {
		t.Errorf("identity %+v, tempo %+v", s.Identity, s.Tempo)
	}
	if len(s.Parts) != 2 || len(s.Groups) != 1 || s.Groups[0].Symbol != model.GroupBrace {
		t.Fatalf("%d staves, groups %+v", len(s.Parts), s.Groups)
	}
	rh, lh := s.Parts[0], s.Parts[1]
	if rh.Clef != model.Treble || lh.Clef != model.Bass || rh.Key.Fifths != -1 || rh.Time.Beats != 3 {
		t.Errorf("clefs %v %v, key %+v, time %+v", rh.Clef, lh.Clef, rh.Key, rh.Time)
	}
	if len(rh.Measures) != 4 {
		t.Fatalf("%d bars, want the upbeat and three", len(rh.Measures))
	}

	// The upbeat: a quarter, staccato, piano.
	up := rh.Measures[0].Voices[0].Elements[0].(*model.Note)
	if rh.Measures[0].Voices[0].Duration().Cmp(model.Duration{Num: 1, Den: 4}) != 0 ||
		up.Pitch != (model.Pitch{Step: model.StepC, Octave: 4}) || len(up.Articulations) != 1 ||
		up.Articulations[0] != model.Staccato || up.Dynamic != model.Piano {
		t.Errorf("the upbeat is %+v", up)
	}

	// Bar one: beamed eighths under a slur, a triplet, a tied B flat, and a
	// crescendo from the first note to the last.
	one := rh.Measures[1].Voices[0].Elements
	if len(one) != 6 {
		t.Fatalf("%d elements in bar one, want 6", len(one))
	}
	d, e, f, a, b := one[0].(*model.Note), one[1].(*model.Note), one[2].(*model.Note), one[4].(*model.Note), one[5].(*model.Note)
	if d.SlurStart != 1 || a.SlurStop != 1 || d.Beam != model.BeamStart || e.Beam != model.BeamStop {
		t.Errorf("slur %d %d, beams %v %v", d.SlurStart, a.SlurStop, d.Beam, e.Beam)
	}
	if f.Tuplet == nil || !f.Tuplet.Start || f.Tuplet.Actual != 3 || f.Tuplet.Normal != 2 || a.Tuplet == nil || !a.Tuplet.Stop ||
		f.Dur.Cmp(model.Duration{Num: 1, Den: 12}) != 0 {
		t.Errorf("the triplet: %+v %+v, %v", f.Tuplet, a.Tuplet, f.Dur)
	}
	if !b.TieStart || b.Pitch.Alter != -1 {
		t.Errorf("the B flat: tie %v, alter %d", b.TieStart, b.Pitch.Alter)
	}
	if d.Hairpin == nil || !d.Hairpin.Start || d.Hairpin.Kind != model.Crescendo || b.Hairpin == nil || !b.Hairpin.Stop {
		t.Errorf("the crescendo: %+v to %+v", d.Hairpin, b.Hairpin)
	}
	if c, ok := lh.Measures[1].Voices[0].Elements[0].(*model.Chord); !ok || len(c.Notes) != 3 ||
		c.Dur.Cmp(model.Duration{Num: 3, Den: 4}) != 0 {
		t.Errorf("the left hand's chord is %+v", lh.Measures[1].Voices[0].Elements[0])
	}

	// Bar two: the right hand in two voices, the lower with words under
	// it; a grace note; the pedal down; a repeat at its end.
	two := rh.Measures[2]
	if len(two.Voices) != 2 {
		t.Fatalf("%d voices in bar two, want 2", len(two.Voices))
	}
	top := two.Voices[0].Elements
	if len(top) != 3 || !top[0].(*model.Note).TieStop || top[0].(*model.Note).Dynamic != model.Forte {
		t.Errorf("the upper voice is %v", top)
	}
	if g := top[1].(*model.Note).Grace; g == nil || len(g.Notes) != 1 || !g.Slashed || g.Notes[0].Pitch.Octave != 5 {
		t.Errorf("the grace note is %+v", g)
	}
	low := two.Voices[1].Elements[0].(*model.Note)
	if len(low.Texts) != 1 || low.Texts[0].Text != "dolce" || low.Texts[0].Placement != model.PlacementBelow {
		t.Errorf("the words are %+v", low.Texts)
	}
	if p := lh.Measures[2].Voices[0].Elements[0].(*model.Note).Pedal; p == nil || !p.Start {
		t.Errorf("the pedal is %+v", p)
	}
	if two.RightBarline != model.BarRepeatEnd {
		t.Errorf("bar two ends with %v", two.RightBarline)
	}

	// Bar three: faster, and under an 8va line, so written an octave down.
	three := rh.Measures[3]
	if three.Tempo == nil || three.Tempo.Text != "Presto" {
		t.Errorf("the tempo is %+v", three.Tempo)
	}
	hi := three.Voices[0].Elements[0].(*model.Note)
	if hi.Pitch.Octave != 5 || hi.Octave == nil || hi.Octave.Amount != 1 || !hi.Octave.Start || !hi.Octave.Stop {
		t.Errorf("under the 8va: octave %d, line %+v", hi.Pitch.Octave, hi.Octave)
	}
	if hi.Dynamic != model.PP || three.RightBarline != model.BarFinal {
		t.Errorf("bar three: %v, %v", hi.Dynamic, three.RightBarline)
	}
	if p := lh.Measures[3].Voices[0].Elements[0].(*model.Note).Pedal; p == nil || !p.Stop {
		t.Errorf("the pedal comes up at %+v", p)
	}
}

// The lengths a file can give, and the tuplets they mean.
func TestKernLengths(t *testing.T) {
	for _, c := range []struct {
		s      string
		dur    model.Duration
		base   int
		tuplet [2]int
	}{
		{"4", model.Duration{Num: 1, Den: 4}, 4, [2]int{}},
		{"4.", model.Duration{Num: 3, Den: 8}, 4, [2]int{}},
		{"24", model.Duration{Num: 1, Den: 24}, 16, [2]int{3, 2}},
		{"10", model.Duration{Num: 1, Den: 10}, 8, [2]int{5, 4}},
		{"0", model.Duration{Num: 2, Den: 1}, 1, [2]int{}},
		{"3%2", model.Duration{Num: 2, Den: 3}, 1, [2]int{3, 2}},
	} {
		dur, base, tup, ok := length(c.s)
		if !ok || dur.Cmp(c.dur) != 0 || base != c.base || tup != c.tuplet {
			t.Errorf("%s: %v %d %v, want %v %d %v", c.s, dur, base, tup, c.dur, c.base, c.tuplet)
		}
	}
}

// What is not Humdrum is said to be so.
func TestNotAKernFile(t *testing.T) {
	if _, err := Import(strings.NewReader("X:1\nT:tune\nK:C\nCDEF|\n")); err == nil {
		t.Error("ABC was read as Humdrum")
	}
}
