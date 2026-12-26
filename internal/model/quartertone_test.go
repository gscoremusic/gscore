/*
 * quartertone_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The half sharp and the half flat.
 *
 * A quarter tone is an accidental like any other to somebody reading: it is
 * announced once, it holds to the barline, and a plain note of the same
 * letter after it is told it is plain again. Counted in semitones, a B a
 * quarter tone flat is a B, and its sign was rubbed out as saying nothing.
 */

package model

import "testing"

// quarterBar is one bar of B4s, each moved by the quarter tones given.
func quarterBar(key int, bars ...[]int) *Score {
	s := NewScore()
	p := s.Parts[0]
	p.Key = KeySignature{Fifths: key}
	p.Measures = nil
	for _, qs := range bars {
		m := NewMeasure()
		m.Voices = []*Voice{{}}
		for _, q := range qs {
			n := &Note{Pitch: Pitch{Step: StepB, Octave: 4}, Dur: Duration{Num: 1, Den: 4}}
			n.SetQuarterTones(q)
			m.Voices[0].Elements = append(m.Voices[0].Elements, n)
		}
		p.Measures = append(p.Measures, m)
	}
	return s
}

func TestAHalfFlatIsAnnouncedOnceAndHoldsToTheBarline(t *testing.T) {
	for _, c := range []struct {
		what string
		key  int
		bars [][]int
		want string
	}{
		{"a half flat, again, then a plain B, then the next bar",
			0, [][]int{{-1, -1, 0, 0}, {-1}},
			"quarter flat - natural - | quarter flat"},
		{"a half sharp and a half flat in one bar",
			0, [][]int{{1, -1, -1, 1}},
			"quarter sharp quarter flat - quarter sharp"},
		{"in F, a B half flat is not the key's B flat",
			-1, [][]int{{-1, -2, -2, -1}},
			"quarter flat flat - quarter flat"},
		{"three quarters, either way",
			0, [][]int{{3, -3}},
			"three-quarter sharp three-quarter flat"},
	} {
		s := quarterBar(c.key, c.bars...)
		s.SpellAccidentals()
		if got := signsOf(s.Parts[0]); got != c.want {
			t.Errorf("%s: signs %q, want %q", c.what, got, c.want)
		}
	}
}

// A B written after a B half flat in the same bar is a B half flat, as a B
// after a B flat is a B flat.
func TestAHalfFlatIsInForceToTheBarline(t *testing.T) {
	s := quarterBar(0, []int{-1, 0})
	p := s.Parts[0]
	b := Pitch{Step: StepB, Octave: 4}
	if got := p.QuarterTonesInForce(0, 0, 1, b); got != -1 {
		t.Errorf("after a B half flat, a B is %d quarter tones from B, want -1", got)
	}
	if got := p.AlterInForce(0, 0, 1, b); got != 0 {
		t.Errorf("in semitones the half flat is %d, want 0", got)
	}
	if got := p.QuarterTonesInForce(0, 0, 0, Pitch{Step: StepB, Octave: 5}); got != 0 {
		t.Errorf("an octave up nothing is in force, got %d", got)
	}
}

func TestQuarterTonesSplitTowardsNought(t *testing.T) {
	for q, want := range map[int][2]int{
		-3: {-1, -1}, -2: {-1, 0}, -1: {0, -1}, 0: {0, 0}, 1: {0, 1}, 2: {1, 0}, 3: {1, 1},
	} {
		a, qt := SplitQuarterTones(q)
		if [2]int{a, qt} != want {
			t.Errorf("SplitQuarterTones(%d) = %d, %d; want %v", q, a, qt, want)
		}
		if got := AccidentalForQuarterTones(q).QuarterTones(); got != q {
			t.Errorf("the sign for %d quarter tones moves a note %d", q, got)
		}
	}
}
