/*
 * abbreviate_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import "testing"

// A staff's name is shortened after the first system, and the number that
// tells it from the staff beside it is kept: two flutes are "Flu. 1" and
// "Flu. 2", not "Flu." twice.
func TestAShortenedNameKeepsItsNumber(t *testing.T) {
	for name, want := range map[string]string{
		"Flute 1":          "Flu. 1",
		"Flute 2":          "Flu. 2",
		"Clarinet in B♭ 1": "Cla. 1",
		"Violin II":        "Vio. II",
		"Trumpet 12":       "Tru. 12",
		"Sax 1":            "Sax 1",
		// As they were.
		"Flute":       "Flu.",
		"Violoncello": "Vio.",
		"Alto Sax":    "Alt.",
		"Oboe":        "Oboe",
		// A key is not a number, whatever letter it is.
		"Horn in F":     "Hor.",
		"Clarinet in C": "Cla.",
	} {
		if got := abbreviate(name); got != want {
			t.Errorf("%q is shortened to %q, want %q", name, got, want)
		}
	}
}
