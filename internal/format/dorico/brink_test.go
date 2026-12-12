/*
 * brink_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * What The Brink of the Valley had that was not read: tremolos, the stress
 * marks, crescendos written as words, a messa di voce, a diminuendo to
 * nothing, a dynamic struck subito, and the names Dorico gives instruments.
 */

package dorico

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// firstMarks is the marks of each element of the first bar, in order.
func barMarks(t *testing.T, raw []byte, bar int) []*model.Marks {
	t.Helper()
	var out []*model.Marks
	for _, el := range read(t, raw)[0].Parts[0].Measures[bar].Voices[0].Elements {
		out = append(out, marksOf(el))
	}
	return out
}

func fourQuarters() []played {
	return []played{
		{at: "0", dur: "1", pitch: 60}, {at: "1", dur: "1", pitch: 62},
		{at: "2", dur: "1", pitch: 64}, {at: "3", dur: "1", pitch: 65},
	}
}

func TestATremoloIsRead(t *testing.T) {
	raw := built(t, [2]string{"4", "4"}, "C", []played{
		{at: "0", dur: "2", pitch: 60, tremolo: 3},
		{at: "2", dur: "2", pitch: 62},
	})
	mk := barMarks(t, raw, 0)
	if mk[0].Tremolo == nil || mk[0].Tremolo.Strokes != 3 {
		t.Errorf("the first note's tremolo is %+v, want three strokes", mk[0].Tremolo)
	}
	if mk[1].Tremolo != nil {
		t.Errorf("the second note has a tremolo it was not given")
	}
}

func TestTheStressMarksAreRead(t *testing.T) {
	raw := built(t, [2]string{"4", "4"}, "C", []played{
		{at: "0", dur: "2", pitch: 60, arts: []string{"kStress"}},
		{at: "2", dur: "2", pitch: 62, arts: []string{"kUnstress"}},
	})
	mk := barMarks(t, raw, 0)
	if !hasArticulation(mk[0].Articulations, model.Stress) ||
		!hasArticulation(mk[1].Articulations, model.Unstress) {
		t.Errorf("the marks are %v and %v", mk[0].Articulations, mk[1].Articulations)
	}
}

func TestACrescendoWrittenAsAWordIsAWord(t *testing.T) {
	for _, c := range []struct {
		appearance string
		words      bool
		dashes     int
	}{
		{"", false, 0},
		{"kText", true, -1},
		{"kTextWithLine", true, 0},
	} {
		raw := built(t, [2]string{"4", "4"}, "C", fourQuarters(),
			dynamicAt("0", dynSub{kind: "gradual", at: "0", dur: "3", appearance: c.appearance}))
		h := barMarks(t, raw, 0)[0].Hairpin
		if h == nil || h.Words != c.words || h.Dashes != c.dashes {
			t.Errorf("%q: the crescendo is %+v, want words %v dashes %d",
				c.appearance, h, c.words, c.dashes)
		}
	}
}

func TestAMessaDiVoceSwellsAndDiesAway(t *testing.T) {
	raw := built(t, [2]string{"4", "4"}, "C", fourQuarters(),
		dynamicAt("0", dynSub{kind: "gradual", at: "0", dur: "4", messa: true}))
	mk := barMarks(t, raw, 0)
	if h := mk[0].Hairpin; h == nil || h.Kind != model.Crescendo || !h.Start {
		t.Errorf("it opens with %+v, want a crescendo", h)
	}
	// Halfway, the crescendo stops and the diminuendo starts, on one note.
	if h := mk[2].Hairpin; h == nil || h.Kind != model.Diminuendo || !h.Start || !h.Stop {
		t.Errorf("at the turn it is %+v, want the one ending and the other starting", h)
	}
}

func TestADiminuendoToNothingEndsOnNiente(t *testing.T) {
	raw := built(t, [2]string{"4", "4"}, "C", fourQuarters(),
		dynamicAt("0", dynSub{kind: "gradual", at: "0", dur: "3", down: true, niente: true}))
	if d := barMarks(t, raw, 0)[3].Dynamic; d != model.Niente {
		t.Errorf("the diminuendo ends on %v, want niente", d)
	}
}

func TestASubitoDynamicSaysSo(t *testing.T) {
	raw := built(t, [2]string{"4", "4"}, "C", fourQuarters(),
		dynamicAt("2", dynSub{kind: "immediate", at: "0", side: 1, letters: 1, subito: true}))
	mk := barMarks(t, raw, 0)[2]
	said := false
	for _, tx := range mk.Texts {
		if tx.Text == "sub." {
			said = true
		}
	}
	if mk.Dynamic != model.Piano || !said {
		t.Errorf("the dynamic is %v with %+v, want p and sub.", mk.Dynamic, mk.Texts)
	}
}

func TestAnInstrumentsKeyIsWrittenAsItIsPrinted(t *testing.T) {
	for in, want := range map[string]string{
		"Clarinet (B Flat)":    "Clarinet in B♭",
		"Valved Horn (D) 1":    "Valved Horn in D 1",
		"Alto Sax (E Flat) II": "Alto Sax in E♭ II",
		"Flute 1":              "Flute 1",
		"Violin (solo)":        "Violin (solo)",
	} {
		if got := keyedName(in); got != want {
			t.Errorf("%q is written %q, want %q", in, got, want)
		}
	}
}
