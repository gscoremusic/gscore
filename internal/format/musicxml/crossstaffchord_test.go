/*
 * crossstaffchord_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package musicxml_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// TestAChordAcrossStavesStaysThreeChords reads the suite's chords written
// across three staves of one part, their notes listed top to bottom in the
// first bar and in other orders in the next two. Each staff has its own
// notes of each chord, a chord to an eighth: they were joined to the chord
// before whenever the first note listed was on another staff, and a bar of
// three chords came out as one chord of all their notes.
func TestAChordAcrossStavesStaysThreeChords(t *testing.T) {
	s, _ := read(t, filepath.Join(suiteDir, "43h-MultiStaff-Chords.musicxml"))
	want := []string{"C5 G4", "E4 C4", "G3 C3"}
	if len(s.Parts) != 3 {
		t.Fatalf("%d staves, want 3", len(s.Parts))
	}
	for pi, p := range s.Parts {
		for bar := 0; bar < 3; bar++ {
			var got []string
			for _, el := range p.Measures[bar].Voices[0].Elements {
				switch e := el.(type) {
				case *model.Chord:
					var ps []string
					for _, n := range e.Notes {
						ps = append(ps, n.Pitch.String())
					}
					got = append(got, strings.Join(ps, " ")+"/"+e.Dur.String())
				default:
					got = append(got, "not a chord")
				}
			}
			w := strings.TrimSuffix(strings.Repeat(want[pi]+"/1/8,", 3), ",")
			if strings.Join(got, ",") != w {
				t.Errorf("staff %d bar %d holds %v, want %s", pi+1, bar+1, got, w)
			}
		}
	}
	// The fourth bar's voice runs across them, a chord on two staves at a
	// time: the middle staff has all four.
	var mid []string
	for _, el := range s.Parts[1].Measures[3].Voices[0].Elements {
		if c, ok := el.(*model.Chord); ok {
			mid = append(mid, c.Notes[0].Pitch.String()+" "+c.Notes[1].Pitch.String())
		}
	}
	if got := strings.Join(mid, ","); got != "E4 C4,C4 G3,E4 C4,C4 G3" {
		t.Errorf("the middle staff of bar 4 holds %s", got)
	}
}
