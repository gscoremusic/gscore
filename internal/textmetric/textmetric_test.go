/*
 * textmetric_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package textmetric

import "testing"

func TestEachFamilyHasItsOwnWidths(t *testing.T) {
	const s = "Allegro ma non troppo"
	times := Width(s, 1, Style{})
	sans := Width(s, 1, Style{Family: "sans"})
	bold := Width(s, 1, Style{Family: "sans", Bold: true})
	mono := Width(s, 1, Style{Family: "mono"})
	if !(times < sans && sans < bold) {
		t.Errorf("Times %.3f, Helvetica %.3f, Helvetica Bold %.3f: each should be wider", times, sans, bold)
	}
	// Courier is six tenths of its size for every character there is.
	if want := 0.6 * float64(len(s)); mono < want-1e-9 || mono > want+1e-9 {
		t.Errorf("Courier is %.3f wide, want %.3f", mono, want)
	}
	if got := Width(s, 1, Style{Family: "mono", Bold: true, Italic: true}); got != mono {
		t.Errorf("bold italic Courier is %.3f wide, want the %.3f plain Courier is", got, mono)
	}
	// A slanted Helvetica is the upright one leaning.
	if got := Width(s, 1, Style{Family: "sans", Italic: true}); got != sans {
		t.Errorf("oblique Helvetica is %.3f wide, want %.3f", got, sans)
	}
}

func TestTheStandardFacesAreAllNamed(t *testing.T) {
	for name, like := range map[string]string{
		"Helvetica-BoldOblique": "Helvetica-Bold",
		"Courier-Bold":          "Courier",
		"Courier-Oblique":       "Courier",
		"Courier-BoldOblique":   "Courier",
	} {
		for _, r := range "AWil. " {
			if got, want := StdWidth(name, r), StdWidth(like, r); got != want {
				t.Errorf("%s: %q is %d wide, want %d as in %s", name, r, got, want, like)
			}
		}
	}
}
