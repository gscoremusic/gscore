/*
 * stemsidemark_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"math"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// An accent asked for over two stem-up eighths beamed together goes over the
// beam, not in among the stems under it.
func TestAMarkOnTheStemSideClearsTheBeam(t *testing.T) {
	d := func(n, den int) model.Duration { return model.Duration{Num: n, Den: den} }
	a := &model.Note{Pitch: pitch(model.StepE, 4), Dur: d(1, 8)}
	a.AddArticulation(model.Accent)
	a.PlaceArticulation(model.Accent, model.PlacementAbove)
	b := &model.Note{Pitch: pitch(model.StepF, 4), Dur: d(1, 8)}
	sc := &model.Score{
		Tempo: model.Tempo{BPM: 60, Unit: d(1, 4)},
		Parts: []*model.Part{{
			Clef: model.Treble,
			Time: model.TimeSignature{Beats: 1, BeatValue: 4},
			Measures: []*model.Measure{{
				Voices:       []*model.Voice{{Elements: []model.Element{a, b}}},
				RightBarline: model.BarFinal,
			}},
		}},
	}
	lay := Engrave(sc, DefaultOptions())
	beamTop := math.Inf(1)
	for _, q := range lay.Quads {
		for _, y := range q.Y {
			beamTop = math.Min(beamTop, y)
		}
	}
	if math.IsInf(beamTop, 1) {
		t.Fatal("no beam drawn")
	}
	found := false
	for _, g := range lay.Glyphs {
		if !strings.HasPrefix(g.Name, "articAccent") {
			continue
		}
		found = true
		if _, down := glyphHeight(g); g.Y+down > beamTop {
			t.Errorf("accent reaches down to %.2f, into the beam at %.2f", g.Y+down, beamTop)
		}
	}
	if !found {
		t.Fatal("no accent drawn")
	}
}

// A slur over notes with an accent on the first goes round the accent, like
// a staccato or a tenuto: the accent belongs to the note and sits between it
// and the curve. And the slur starts just past it, not up in the air: bar
// 26 of Black and Tan Fantasy once had its slur's end pushed far out over
// the accent, and was then drawn with the accent outside instead.
func TestAnAccentStandsInsideTheSlur(t *testing.T) {
	d := func(n, den int) model.Duration { return model.Duration{Num: n, Den: den} }
	n := func(s model.Step, o int) *model.Note {
		return &model.Note{Pitch: pitch(s, o), Dur: d(1, 8)}
	}
	a, b, c := n(model.StepE, 5), n(model.StepG, 5), n(model.StepB, 5)
	a.AddArticulation(model.Accent)
	a.SlurStart = 1
	c.SlurStop = 1
	sc := &model.Score{
		Tempo: model.Tempo{BPM: 60, Unit: d(1, 4)},
		Parts: []*model.Part{{
			Clef: model.Treble,
			Time: model.TimeSignature{Beats: 3, BeatValue: 8},
			Measures: []*model.Measure{{
				Voices:       []*model.Voice{{Elements: []model.Element{a, b, c}}},
				RightBarline: model.BarFinal,
			}},
		}},
	}
	lay := Engrave(sc, DefaultOptions())
	if len(lay.Curves) != 1 {
		t.Fatalf("%d curves, want the slur", len(lay.Curves))
	}
	slur := lay.Curves[0]
	for _, g := range lay.Glyphs {
		if !strings.HasPrefix(g.Name, "articAccent") {
			continue
		}
		// Above the staff, so further out is a smaller y.
		up, _ := glyphHeight(g)
		if top := g.Y - up; top < slur.Y1 {
			t.Errorf("accent reaches up to %.2f, past the slur's start at %.2f", top, slur.Y1)
		} else if top-slur.Y1 > 1.5 {
			t.Errorf("the slur starts at %.2f, %.2f spaces out from the accent's top at %.2f",
				slur.Y1, top-slur.Y1, top)
		}
		return
	}
	t.Fatal("no accent drawn")
}

// A staccato goes by the notehead, on a staff two voices share as on any
// other. Bar 19 of Beethoven's Ninth, first violins: the second voice is a
// D held for the first beat, and the staccato sixteenths after it had
// their dots over the beam with nothing under them. The held D itself is
// the exception: the other voice sounds it too, so under it is the other
// voice's D, and its dot goes up the stem. See roomByTheHead.
func TestAMarkGoesOnTheNoteheadSideWhereTheOtherVoiceHasStopped(t *testing.T) {
	d := func(n, den int) model.Duration { return model.Duration{Num: n, Den: den} }
	n := func(s model.Step, o int, den int, stacc bool) *model.Note {
		x := &model.Note{Pitch: pitch(s, o), Dur: d(1, den)}
		if stacc {
			x.AddArticulation(model.Staccato)
		}
		return x
	}
	upper := []model.Element{
		n(model.StepD, 4, 4, true), // with the other voice: on the stem side
		n(model.StepF, 5, 16, true),
		n(model.StepE, 5, 16, true),
		n(model.StepD, 5, 16, true),
		n(model.StepD, 5, 16, false),
	}
	lower := []model.Element{n(model.StepD, 4, 4, false)}
	sc := &model.Score{
		Tempo: model.Tempo{BPM: 60, Unit: d(1, 4)},
		Parts: []*model.Part{{
			Clef: model.Treble,
			Time: model.TimeSignature{Beats: 2, BeatValue: 4},
			Measures: []*model.Measure{{
				Voices:       []*model.Voice{{Elements: upper}, {Elements: lower}},
				RightBarline: model.BarFinal,
			}},
		}},
	}
	lay := Engrave(sc, DefaultOptions())
	var marks []ArticulationPos
	for _, a := range lay.Articulations {
		if a.Mark == "staccato" {
			marks = append(marks, a)
		}
	}
	if len(marks) != 4 {
		t.Fatalf("%d staccato dots, want 4", len(marks))
	}
	// In the order of the music: the held D first.
	for i := 1; i < len(marks); i++ {
		for j := i; j > 0 && marks[j].X < marks[j-1].X; j-- {
			marks[j], marks[j-1] = marks[j-1], marks[j]
		}
	}
	if !marks[0].Above {
		t.Error("the dot on the D the other voice holds too went under it, into the other voice")
	}
	for i, m := range marks[1:] {
		if m.Above {
			t.Errorf("sixteenth %d, played alone, has its dot over the beam", i+1)
		}
	}
}
