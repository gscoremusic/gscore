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
	"sort"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// splitChord writes a chord's notes from the top down, each with the staff
// it is written on: ^ for the one above, _ for the one below.
func splitChord(c *model.Chord) string {
	notes := append([]*model.Note{}, c.Notes...)
	sort.SliceStable(notes, func(i, j int) bool {
		return notes[i].Pitch.MIDI() > notes[j].Pitch.MIDI()
	})
	var ps []string
	for _, n := range notes {
		s := n.Pitch.String()
		switch c.CrossOf(n) {
		case model.OnStaffAbove:
			s += "^"
		case model.OnStaffBelow:
			s += "_"
		}
		ps = append(ps, s)
	}
	return strings.Join(ps, " ") + "/" + c.Dur.String()
}

// barChords is what a voice of a bar holds, chord by chord.
func barChords(m *model.Measure) []string {
	var got []string
	for _, v := range m.Voices {
		for _, el := range v.Elements {
			switch e := el.(type) {
			case *model.Chord:
				got = append(got, splitChord(e))
			case *model.Rest:
			default:
				got = append(got, "not a chord")
			}
		}
	}
	return got
}

// TestAChordAcrossStavesIsOneChord reads the suite's chords written across
// three staves of one part, their notes listed top to bottom in the first
// bar and in other orders in the next two. Each is one chord with one stem
// through all six notes, and comes in as one: on the middle staff, with the
// notes over it and under it written across. It was three chords, one on
// each staff, each with a stem of its own; and before that, whenever the
// first note listed was on another staff, one chord of a whole bar's notes.
func TestAChordAcrossStavesIsOneChord(t *testing.T) {
	s, _ := read(t, filepath.Join(suiteDir, "43h-MultiStaff-Chords.musicxml"))
	if len(s.Parts) != 3 {
		t.Fatalf("%d staves, want 3", len(s.Parts))
	}
	const chord = "C5^ G4^ E4 C4 G3_ C3_/1/8"
	for bar := 0; bar < 3; bar++ {
		want := chord + "," + chord + "," + chord
		if got := strings.Join(barChords(s.Parts[1].Measures[bar]), ","); got != want {
			t.Errorf("bar %d, middle staff: %s, want %s", bar+1, got, want)
		}
		for _, pi := range []int{0, 2} {
			if got := barChords(s.Parts[pi].Measures[bar]); len(got) > 0 {
				t.Errorf("bar %d, staff %d: %v, want its notes on the middle staff", bar+1, pi+1, got)
			}
		}
	}
	// The fourth bar's voice runs across them, a chord on two staves at a
	// time: the middle staff has all four, each half on it.
	want := "C5^ G4^ E4 C4/1/8,C4 G3 E3_ C3_/1/8,C5^ G4^ E4 C4/1/8,C4 G3 E3_ C3_/1/8"
	if got := strings.Join(barChords(s.Parts[1].Measures[3]), ","); got != want {
		t.Errorf("bar 4, middle staff: %s, want %s", got, want)
	}
}

// TestAChordOnOneStaffSaysSoOnce reads the suite's staff changes, where a
// chord wholly on the staff above is written across as a whole and the
// chords split between the staves say it note by note. The chord took its
// first note's staff and gave it to all of them: a chord whose top note
// alone was on the staff above came in with every note sent up there.
func TestAChordOnOneStaffSaysSoOnce(t *testing.T) {
	s, _ := read(t, filepath.Join(suiteDir, "43d-MultiStaff-StaffChange.musicxml"))
	var got []string
	var whole []model.CrossStaff
	for _, v := range s.Parts[1].Measures[1].Voices {
		for _, el := range v.Elements {
			if c, ok := el.(*model.Chord); ok {
				got = append(got, splitChord(c))
				whole = append(whole, c.Marks.Cross)
			}
		}
	}
	want := "C4 G3 E3 C3/1/8,G4^ E4^ C4^/1/8,C4^ G3 E3 C3/1/8,G4^ E4^ C4^ G3/1/8"
	if strings.Join(got, ",") != want {
		t.Fatalf("bar 2: %s, want %s", strings.Join(got, ","), want)
	}
	if whole[1] != model.OnStaffAbove || whole[2] != model.OnOwnStaff || whole[3] != model.OnOwnStaff {
		t.Errorf("the chords are written across as %v, want own, above, own, own", whole)
	}
}
