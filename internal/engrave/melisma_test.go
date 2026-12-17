/*
 * melisma_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

/*
 * A syllable sung over several notes.
 *
 * "plui ____ e" in "La Mer": one syllable on four notes, and the line under
 * it runs to the word that follows. It used to stop at the second note,
 * because the first note's sound had ended there and nothing asked what
 * the second was sung on. A note with no word of its own is sung on the
 * syllable still running.
 */

func TestAMelismaRunsToTheNextWord(t *testing.T) {
	lay := Engrave(sung("plui_", "", "", "e"), DefaultOptions())
	lines := extenders(lay)
	if len(lines) != 1 {
		t.Fatalf("%d lines ruled under the words, want 1", len(lines))
	}
	line := lines[0]

	var heads []float64
	for _, g := range lay.Glyphs {
		if g.Name == "noteheadBlack" {
			heads = append(heads, g.X)
		}
	}
	if len(heads) != 4 {
		t.Fatalf("%d noteheads, want 4", len(heads))
	}
	var next Text
	for _, s := range syllables(lay) {
		if s.S == "e" {
			next = s
		}
	}
	if next.S == "" {
		t.Fatal("the word after the melisma is not on the page")
	}
	// Past the third note, which is sung on the syllable too…
	if line.X2 <= heads[2] {
		t.Errorf("the line stops at %.2f, before the third note at %.2f: "+
			"it ends where the first note's sound does", line.X2, heads[2])
	}
	// …and short of the word that follows.
	if right := (next.X - textWidth(next.S, lyricSize)/2) - line.X2; right <= 0 {
		t.Errorf("the line runs %.2f spaces into %q", -right, next.S)
	}
}

func TestAMelismaStopsAtARest(t *testing.T) {
	note := func(word string) *model.Note {
		n := &model.Note{
			Pitch: model.Pitch{Step: model.StepB, Octave: 4},
			Dur:   model.Duration{Num: 1, Den: 4},
		}
		if word != "" {
			n.Lyrics = []model.Lyric{{Text: word, Verse: 1, Extend: word == "ah"}}
		}
		return n
	}
	s := &model.Score{
		Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}},
		Parts: []*model.Part{{
			Clef: model.Treble,
			Time: model.TimeSignature{Beats: 4, BeatValue: 4},
			Measures: []*model.Measure{{
				Voices: []*model.Voice{{Elements: []model.Element{
					note("ah"), note(""),
					&model.Rest{Dur: model.Duration{Num: 1, Den: 4}},
					note("oh"),
				}}},
				RightBarline: model.BarFinal,
			}},
		}},
	}
	lay := Engrave(s, DefaultOptions())
	lines := extenders(lay)
	if len(lines) != 1 {
		t.Fatalf("%d lines ruled under the words, want 1", len(lines))
	}
	var rest float64
	for _, g := range lay.Glyphs {
		if g.Name == "restQuarter" {
			rest = g.X
		}
	}
	if rest == 0 {
		t.Fatal("the rest is not on the page")
	}
	if lines[0].X2 >= rest {
		t.Errorf("the line runs to %.2f, past the rest at %.2f: a rest is "+
			"the end of the syllable", lines[0].X2, rest)
	}
}

/*
 * A melisma the file says the end of.
 *
 * Verse 3 of text-001: "た" held from E5, and an empty held mark on the D5
 * after it, which is how MusicXML says the melisma ends there. The line ran
 * on under the C5 and the whole note of the next bar, which have no word in
 * that verse — they are not sung in it, and the mark said so.
 */

// markedEnd is four quarter notes: "ah" held from the first, the end of
// the melisma marked on the second, and nothing for the last two. tied
// ties the second note into the third.
func markedEnd(tied bool) *model.Score {
	s := model.NewScore()
	var els []model.Element
	for i := 0; i < 4; i++ {
		els = append(els, &model.Note{
			Pitch: PitchForStep(model.Treble, 4),
			Dur:   model.Duration{Num: 1, Den: 4},
		})
	}
	els[0].(*model.Note).Lyrics = []model.Lyric{{Text: "ah", Verse: 1, Extend: true}}
	els[1].(*model.Note).Lyrics = []model.Lyric{{Verse: 1, Extend: true}}
	if tied {
		els[1].(*model.Note).TieStart = true
		els[2].(*model.Note).TieStop = true
	}
	s.Parts[0].Measures[0].Voices[0].Elements = els
	return s
}

func TestAMelismaEndsWhereTheFileSaysItDoes(t *testing.T) {
	lay := Engrave(markedEnd(false), DefaultOptions())
	lines, heads := extenders(lay), noteheadXs(lay)
	if len(lines) != 1 || len(heads) != 4 {
		t.Fatalf("%d lines and %d noteheads, want 1 and 4", len(lines), len(heads))
	}
	if x := lines[0].X2; x <= heads[1] || x >= heads[2] {
		t.Errorf("the line ends at %.2f, want it past the second note at %.2f "+
			"and short of the third at %.2f", x, heads[1], heads[2])
	}
}

// Marked on a note tied onward, the end is the end of that sound.
func TestAMelismaMarkedOnATiedNoteRunsThroughTheTie(t *testing.T) {
	lay := Engrave(markedEnd(true), DefaultOptions())
	lines, heads := extenders(lay), noteheadXs(lay)
	if len(lines) != 1 || len(heads) != 4 {
		t.Fatalf("%d lines and %d noteheads, want 1 and 4", len(lines), len(heads))
	}
	if x := lines[0].X2; x <= heads[2] || x >= heads[3] {
		t.Errorf("the line ends at %.2f, want it past the tied note at %.2f "+
			"and short of the last at %.2f", x, heads[2], heads[3])
	}
}

// Words typed as "ah _ _" mark every note the syllable is held over, and
// the line ends at the last mark, not the first.
func TestAMelismaMarkedOnEveryNoteEndsAtTheLast(t *testing.T) {
	s := markedEnd(false)
	els := s.Parts[0].Measures[0].Voices[0].Elements
	els[2].(*model.Note).Lyrics = []model.Lyric{{Verse: 1, Extend: true}}
	lay := Engrave(s, DefaultOptions())
	lines, heads := extenders(lay), noteheadXs(lay)
	if len(lines) != 1 || len(heads) != 4 {
		t.Fatalf("%d lines and %d noteheads, want 1 and 4", len(lines), len(heads))
	}
	if x := lines[0].X2; x <= heads[2] || x >= heads[3] {
		t.Errorf("the line ends at %.2f, want it past the third note at %.2f "+
			"and short of the last at %.2f", x, heads[2], heads[3])
	}
}
