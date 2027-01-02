/*
 * divisi_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A divided section's own staff is on the systems where it plays and on no
 * others. The Nachtlied's first violins divide for three bars of two hundred
 * and twenty-seven, and drawn on every system the second half of them was a
 * staff of rests under the violins on every page; Dorico's page has it for
 * the one system the division is on.
 */

package engrave

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// dividedSection is a section on one staff, the staff it divides onto for
// one bar, and a staff under them both, for long enough to take several
// systems. The section and its division are braced together, as one
// instrument's staves are.
func dividedSection(bars, divided int) *model.Score {
	quarter := model.Duration{Num: 1, Den: 4}
	played := func() *model.Measure {
		var els []model.Element
		for i := 0; i < 4; i++ {
			els = append(els, &model.Note{
				Pitch: model.Pitch{Step: model.StepC, Octave: 5}, Dur: quarter})
		}
		return &model.Measure{Voices: []*model.Voice{{Elements: els}}}
	}
	silent := func() *model.Measure {
		return &model.Measure{Voices: []*model.Voice{{Elements: []model.Element{
			&model.Rest{Dur: model.Duration{Num: 1, Den: 1}}}}}}
	}
	staff := func(name string) *model.Part {
		return &model.Part{Name: name, Clef: model.Treble,
			Time: model.TimeSignature{Beats: 4, BeatValue: 4}}
	}
	section, division, under := staff("Violin I"), staff("Violin I"), staff("Cello")
	division.Divisi = true
	for i := 0; i < bars; i++ {
		section.Measures = append(section.Measures, played())
		under.Measures = append(under.Measures, played())
		if i == divided {
			division.Measures = append(division.Measures, played())
		} else {
			division.Measures = append(division.Measures, silent())
		}
	}
	s := model.NewScore()
	s.Parts = []*model.Part{section, division, under}
	s.Groups = []model.StaffGroup{{First: 0, Last: 1, Symbol: model.GroupBrace,
		Barlines: true, Name: "Violin I"}}
	return s
}

func TestADivisionIsDrawnOnlyWhereItPlays(t *testing.T) {
	const divided = 13
	lay := Engrave(dividedSection(40, divided), DefaultOptions())
	if len(lay.Systems) < 3 {
		t.Fatalf("the music took %d systems; the test wants several", len(lay.Systems))
	}
	for _, sys := range lay.Systems {
		staves := map[int]bool{}
		for _, h := range lay.Hits {
			if h.Measure >= sys.First && h.Measure <= sys.Last {
				staves[h.Part] = true
			}
		}
		here := divided >= sys.First && divided <= sys.Last
		if staves[1] != here {
			t.Errorf("bars %d-%d: the division drawn %v, want %v",
				sys.First+1, sys.Last+1, staves[1], here)
		}
		// The staves round it are on every system, under their own
		// numbers in the score whichever are drawn.
		if !staves[0] || !staves[2] {
			t.Errorf("bars %d-%d: staves drawn %v, want the section and the cellos",
				sys.First+1, sys.Last+1, staves)
		}
	}
}

func TestTheBraceOfADivisionIsOnlyWhereItIsDivided(t *testing.T) {
	const divided = 13
	opt := DefaultOptions()
	opt.ShowPartNames = true
	lay := Engrave(dividedSection(40, divided), opt)
	braces := 0
	for _, g := range lay.Glyphs {
		if g.Name == "brace" {
			braces++
		}
	}
	if braces != 1 {
		t.Errorf("%d braces drawn, want the one on the system the section divides on", braces)
	}
	// And where it is not divided, the section's staff is named on its
	// own, its brace and the brace's name being gone.
	for _, sys := range lay.Systems[1:] {
		if divided >= sys.First && divided <= sys.Last {
			continue
		}
		named := 0
		for _, tx := range lay.Texts {
			if tx.S == "Vio. I" && tx.Y > sys.Top && tx.Y < sys.Bottom {
				named++
			}
		}
		if named != 1 {
			t.Errorf("bars %d-%d: the section is named %d times, want once",
				sys.First+1, sys.Last+1, named)
		}
	}
}
