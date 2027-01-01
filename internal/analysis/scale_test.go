/*
 * scale_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package analysis

import (
	"strings"
	"testing"
)

func scaleOf(t *testing.T, root, quality, bass string) string {
	t.Helper()
	notes, ok := PracticeScale(root, quality, bass)
	if !ok {
		return "?"
	}
	names := make([]string, len(notes))
	for i, n := range notes {
		names[i] = n.String()
	}
	return strings.Join(names, " ")
}

// A chord with a second one in brackets is played with the notes of both:
// the chart has written its scale out.
func TestABracketedChordGivesTheNotesOfBoth(t *testing.T) {
	for _, c := range []struct{ root, quality, want string }{
		{"G", "m7[Am7]", "G A B♭ C D E F"},
		{"G", "m7[A7]", "G A B♭ C♯ D E F"},
		{"G", "m7[A7(♭5)]", "G A B♭ C♯ D E♭ F"},
		{"G", "m7[E♭7/A♭]", "G A♭ B♭ D♭ D E♭ F"},
		{"G", "m(ma7)[E♭7/A♭]", "G A♭ B♭ D♭ D E♭ F♯"},
		{"G", "ma7[E♭7(♯5)/A♭]", "G A♭ B D♭ D E♭ F♯"},
	} {
		if got := scaleOf(t, c.root, c.quality, ""); got != c.want {
			t.Errorf("%s%s: %s, want %s", c.root, c.quality, got, c.want)
		}
	}
}

// A chord on its own takes the scale it is taught with, spelled a letter
// to a note from its root.
func TestAChordOnItsOwnTakesItsUsualScale(t *testing.T) {
	for _, c := range []struct{ root, quality, bass, want string }{
		{"C", "", "", "C D E F G A B"},
		{"C", "maj7", "", "C D E F G A B"},
		{"D", "m7", "", "D E F G A B C"},
		{"G", "7", "", "G A B C D E F"},
		{"E♭", "7", "", "E♭ F G A♭ B♭ C D♭"},
		{"F#", "m7", "", "F♯ G♯ A B C♯ D♯ E"},
		{"B", "m7b5", "", "B C D E F G A"},
		{"B", "ø", "", "B C D E F G A"},
		{"C", "m(ma7)", "", "C D E♭ F G A B"},
		{"G", "7b9", "", "G A♭ B C D E F"},
		{"G", "7(#11)", "", "G A B C♯ D E F"},
		{"C", "7#5", "", "C D E F G♯ A B♭"},
		{"C", "dim7", "", "C D E♭ F G♭ A♭ A B"},
		{"G", "7alt", "", "G A♭ B♭ C♭ D♭ E♭ F"},
		{"C", "6/9", "", "C D E F G A B"},
		{"C", "sus4", "", "C D E F G A B"},
		{"C", "7sus4", "", "C D E F G A B♭"},
		{"D", "m7", "G", "D E F G A B C"},
	} {
		if got := scaleOf(t, c.root, c.quality, c.bass); got != c.want {
			t.Errorf("%s%s: %s, want %s", c.root, c.quality, got, c.want)
		}
	}
}

// What cannot be read is said to be unreadable, and no scale is made up
// for it.
func TestAChordThatCannotBeReadHasNoScale(t *testing.T) {
	for _, c := range [][2]string{
		{"H", "m7"}, {"", "7"}, {"C", "wobble"}, {"C", "m7[Zm7]"}, {"C", "m7[Dfoo]"}, {"C", "7#4"},
	} {
		if notes, ok := PracticeScale(c[0], c[1], ""); ok {
			t.Errorf("%s%s was given %v", c[0], c[1], notes)
		}
	}
}
