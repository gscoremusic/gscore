/*
 * polymeter_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Staves counting in meters of their own: an alto in 5/4 over a second
 * saxophone in 7/4 and a bass in 4/4, on one quarter note.
 */

package model

import (
	"fmt"
	"strings"
	"testing"
)

var quarter = Duration{Num: 1, Den: 4}

// threeStaves is a score of three empty staves in 4/4, bars bars long.
func threeStaves(bars int) *Score {
	s := NewScore()
	s.Parts = nil
	for i := 0; i < 3; i++ {
		p := &Part{Time: TimeSignature{Beats: 4, BeatValue: 4}}
		for j := 0; j < bars; j++ {
			p.AppendMeasure()
		}
		s.Parts = append(s.Parts, p)
	}
	return s
}

// beats is where each of the score's bars ends, in quarters.
func beats(s *Score) string {
	edges := s.ColumnEdges(s.MeasureCount())
	var out []string
	for _, e := range edges[1:] {
		out = append(out, quarters(e))
	}
	return strings.Join(out, " ")
}

// line is one staff's music bar by bar: a note value in quarters, "~" for
// a note tied over, "+" for a carried piece, "r" for a rest.
func line(p *Part) string {
	var bars []string
	for _, m := range p.Measures {
		var els []string
		for _, el := range m.Voices[0].Elements {
			w := ""
			mk := marksOf(el)
			if _, ok := el.(*Rest); ok {
				w = "r"
			}
			if mk != nil && mk.Carried {
				w += "+"
			}
			w += quarters(el.Duration())
			if mk != nil && mk.TieStart {
				w += "~"
			}
			if n, ok := el.(*Note); ok && n.TieStart {
				w = strings.TrimSuffix(w, "~") + "~"
			}
			els = append(els, w)
		}
		bars = append(bars, strings.Join(els, " "))
	}
	return strings.Join(bars, " | ")
}

// quarters is a length counted in quarter notes.
func quarters(d Duration) string {
	q := d.Scale(4, 1)
	if q.Den == 1 {
		return fmt.Sprint(q.Num)
	}
	return q.String()
}

func TestTheBarsAreCutWhereverAnyStaffHasABarline(t *testing.T) {
	s := threeStaves(5) // twenty quarters
	s.SetStaffMeter(s.Parts[0], 0, TimeSignature{Beats: 5, BeatValue: 4})
	s.SetStaffMeter(s.Parts[1], 0, TimeSignature{Beats: 7, BeatValue: 4})
	// 5/4 ends at 5 10 15 20, 7/4 at 7 14, 4/4 at 4 8 12 16 20.
	if got, want := beats(s), "4 5 7 8 10 12 14 15 16 20"; got != want {
		t.Errorf("the bars end at %s quarters, want %s", got, want)
	}
	if s.Parts[0].Measures[1].Time == nil || s.Parts[0].Measures[1].Time.Symbol != TimeHidden {
		t.Errorf("the bars are counted in a meter that is drawn: %+v", s.Parts[0].Measures[1].Time)
	}
	// Each staff knows its own.
	alto := s.StaffBars(s.Parts[0])
	var got []string
	for _, b := range alto {
		got = append(got, fmt.Sprintf("%d%v", b.Number, b.Ends))
	}
	if want := "1false 0true 2false 0false 0true 3false 0false 0true 4false 0true"; strings.Join(got, " ") != want {
		t.Errorf("the alto's bars: %s, want %s", strings.Join(got, " "), want)
	}
	if !alto[0].Meter || alto[0].Time.Beats != 5 || alto[1].Meter {
		t.Errorf("the alto writes 5/4 once, at its start: %+v", alto[:2])
	}
	if got := s.StaffBarAt(s.Parts[1], 6); got != 1 {
		t.Errorf("the score's bar at 14 quarters is the 7/4's bar %d, want 1", got)
	}
}

func TestANoteOverAnotherStaffsBarlineIsCutAndTied(t *testing.T) {
	s := threeStaves(2)
	alto := s.Parts[0]
	// Three quarters and a half: five beats, one bar of 5/4 — written
	// while everybody was still in 4/4, so it is too long for its bar.
	v := alto.Measures[0].Voices[0]
	for i := 0; i < 3; i++ {
		v.Elements = append(v.Elements, &Note{Pitch: Pitch{Step: StepC, Octave: 5}, Dur: quarter})
	}
	v.Elements = append(v.Elements, &Note{Pitch: Pitch{Step: StepD, Octave: 5}, Dur: Duration{Num: 1, Den: 2}})
	s.SetStaffMeter(alto, 0, TimeSignature{Beats: 5, BeatValue: 4})

	if got, want := beats(s), "4 5 8"; got != want {
		t.Fatalf("the bars end at %s, want %s", got, want)
	}
	if got, want := line(alto), "1 1 1 1~ | +1 | "; got != want {
		t.Errorf("the alto reads %q, want %q", got, want)
	}

	// Laid out again with nothing moved, it is the same.
	s.Regrid()
	if got, want := line(alto), "1 1 1 1~ | +1 | "; got != want {
		t.Errorf("a second time the alto reads %q, want %q", got, want)
	}

	// The bass goes into 5/4 too: its barline at four is gone, and the
	// half note is whole again.
	s.SetStaffMeter(s.Parts[2], 0, TimeSignature{Beats: 5, BeatValue: 4})
	s.SetStaffMeter(s.Parts[1], 0, TimeSignature{Beats: 5, BeatValue: 4})
	if got, want := beats(s), "5 10"; got != want {
		t.Fatalf("all in 5/4 the bars end at %s, want %s", got, want)
	}
	if got, want := line(alto), "1 1 1 2 | "; got != want {
		t.Errorf("all in 5/4 the alto reads %q, want %q", got, want)
	}
	if n := alto.Measures[0].Voices[0].Elements[3].(*Note); n.TieStart || n.Carried {
		t.Errorf("the half note joined up is still tied on: %+v", n.Marks)
	}
}

func TestATieSomebodyWroteIsLeftAlone(t *testing.T) {
	s := threeStaves(2)
	alto := s.Parts[0]
	a := &Note{Pitch: Pitch{Step: StepC, Octave: 5}, Dur: Duration{Num: 1, Den: 2}}
	a.TieStart = true
	b := &Note{Pitch: Pitch{Step: StepC, Octave: 5}, Dur: Duration{Num: 1, Den: 2}}
	b.TieStop = true
	alto.Measures[0].Voices[0].Elements = []Element{a, b}
	for _, p := range s.Parts {
		s.SetStaffMeter(p, 0, TimeSignature{Beats: 5, BeatValue: 4})
	}
	if got, want := line(alto), "2~ 2 | "; got != want {
		t.Errorf("two tied halves came out %q, want %q", got, want)
	}
}

func TestARestOverAWholeBarStaysOneRest(t *testing.T) {
	s := threeStaves(2)
	alto := s.Parts[0]
	alto.Measures[0].Voices[0].Elements = []Element{&Rest{Dur: Duration{Num: 5, Den: 4}}}
	s.SetStaffMeter(alto, 0, TimeSignature{Beats: 5, BeatValue: 4})
	s.SetStaffMeter(s.Parts[1], 0, TimeSignature{Beats: 5, BeatValue: 4})
	s.SetStaffMeter(s.Parts[2], 0, TimeSignature{Beats: 5, BeatValue: 4})
	if got, want := line(alto), "r5 | "; got != want {
		t.Errorf("a bar's rest of 5/4 came out %q, want %q", got, want)
	}
}

func TestAMeterChangeOnOneStaffMovesOnlyItsOwnBarlines(t *testing.T) {
	s := threeStaves(4)
	bass := s.Parts[2]
	s.SetStaffMeter(bass, 0, TimeSignature{Beats: 4, BeatValue: 4})
	// Its third bar in 2/4, and back to 4/4 after.
	s.SetStaffMeter(bass, 2, TimeSignature{Beats: 2, BeatValue: 4})
	s.SetStaffMeter(bass, 3, TimeSignature{Beats: 4, BeatValue: 4})
	// The bass: 4 8 10 14. The others, still in 4/4: 4 8 12 16.
	if got, want := beats(s), "4 8 10 12 14 16"; got != want {
		t.Errorf("the bars end at %s, want %s", got, want)
	}
	if got := len(bass.Meters); got != 3 {
		t.Errorf("the bass has %d meters, want 3: %+v", got, bass.Meters)
	}
	bars := s.StaffBars(bass)
	if !bars[2].Meter || bars[2].Time.Beats != 2 || bars[2].Number != 3 {
		t.Errorf("the 2/4 is written at the bass's third bar: %+v", bars[2])
	}
	if !bars[3].Meter || bars[3].Time.Beats != 4 || bars[3].Number != 4 {
		t.Errorf("the 4/4 is written again at the bass's fourth: %+v", bars[3])
	}
	if bars[4].Number != 0 || !bars[4].Ends {
		t.Errorf("from twelve the bass is finishing its fourth bar, which ends at fourteen: %+v", bars[4])
	}
}

// gapsOf is a staff's gaps: the bar each is in, counted from one, and its
// length in quarters.
func gapsOf(s *Score, p *Part) string {
	var out []string
	for _, g := range s.Gaps(p) {
		out = append(out, fmt.Sprintf("%d:%s", g.Measure+1, quarters(g.Dur)))
	}
	return strings.Join(out, " ")
}

// A bar that holds less than it lasts leaves a silence nobody wrote, and
// closing it brings back the music after it — as far as the next silence,
// which grows by as much, and no further.
func TestAGapIsFoundAndClosed(t *testing.T) {
	s := threeStaves(4)
	alto := s.Parts[0]
	s.SetStaffMeter(alto, 0, TimeSignature{Beats: 5, BeatValue: 4})
	// The bars end at 4, 5, 8 and 10: the bass's barlines and the alto's.
	if got, want := beats(s), "4 5 8 10"; !strings.HasPrefix(got, want) {
		t.Fatalf("the bars end at %s, want %s", got, want)
	}
	c := func(d Duration) Element { return &Note{Pitch: Pitch{Step: StepC, Octave: 5}, Dur: d} }
	half := Duration{Num: 1, Den: 2}
	alto.Measures[0].Voices[0].Elements = []Element{c(quarter), c(quarter), c(quarter)}
	alto.Measures[1].Voices[0].Elements = []Element{c(quarter)}
	alto.Measures[2].Voices[0].Elements = []Element{c(half)}
	alto.Measures[3].Voices[0].Elements = []Element{c(quarter), c(quarter)}
	s.Regrid()
	if got, want := line(alto), "1 1 1 | 1 | 2 | 1 1"; !strings.HasPrefix(got, want) {
		t.Fatalf("written short the alto reads %q, want %q", got, want)
	}
	// A beat missing from the first bar and one from the third. The last
	// bar is where the music ends, and that is not a gap.
	if got, want := gapsOf(s, alto), "1:1 3:1"; got != want {
		t.Fatalf("the gaps are %q, want %q", got, want)
	}

	// The first one closed: the quarter and the half move back a beat,
	// the half now over the barline at five, and the two quarters after
	// the second gap stay where they were.
	if g, ok := s.CloseGap(alto, 0); !ok || g.Measure != 0 {
		t.Fatalf("closing the first gap closed %+v, %v", g, ok)
	}
	if got, want := line(alto), "1 1 1 1 | 1~ | +1 | 1 1"; !strings.HasPrefix(got, want) {
		t.Errorf("with the first gap closed the alto reads %q, want %q", got, want)
	}
	if got, want := gapsOf(s, alto), "3:2"; got != want {
		t.Errorf("the gaps are then %q, want %q", got, want)
	}

	// Asked from the first bar again, it is the next one that closes.
	if g, ok := s.CloseGap(alto, 0); !ok || g.Measure != 2 {
		t.Fatalf("closing the next gap closed %+v, %v", g, ok)
	}
	if got, want := line(alto), "1 1 1 1 | 1~ | +1 1 1 | "; !strings.HasPrefix(got, want) {
		t.Errorf("with both closed the alto reads %q, want %q", got, want)
	}
	if _, ok := s.CloseGap(alto, 0); ok || gapsOf(s, alto) != "" {
		t.Errorf("there is still a gap: %q", gapsOf(s, alto))
	}
}

// The bar a staff's music stops in is not a gap while there are bars after
// it still to write, and is one in the last bar of the piece — shown, since
// time is missing there, though there is nothing after it to bring back.
func TestTheEndOfTheMusicIsAGapOnlyInTheLastBar(t *testing.T) {
	s := threeStaves(2)
	alto := s.Parts[0]
	s.SetStaffMeter(alto, 0, TimeSignature{Beats: 5, BeatValue: 4})
	c := func() Element { return &Note{Pitch: Pitch{Step: StepC, Octave: 5}, Dur: quarter} }
	alto.Measures[0].Voices[0].Elements = []Element{c(), c()}
	s.Regrid()
	if got := gapsOf(s, alto); got != "" {
		t.Errorf("a staff still being written has gaps %q", got)
	}
	if g, ok := s.ShortAtEnd(alto); !ok || g.Measure != 0 || g.Dur.Cmp(Duration{Num: 1, Den: 2}) != 0 {
		t.Errorf("where its music stops it is short by %+v, %v", g, ok)
	}
	n := s.MeasureCount()
	alto.Measures[n-1].Voices[0].Elements = []Element{c()}
	s.Regrid()
	t.Logf("%d bars ending at %s; the alto reads %q", n, beats(s), line(alto))
	if got, want := gapsOf(s, alto), "1:2 3:2"; got != want {
		t.Errorf("with a note in the last bar the gaps are %q, want %q", got, want)
	}
	if _, ok := s.CloseGap(alto, n-1); ok {
		t.Error("the end of the music was closed, with nothing after it to bring back")
	}
}

// A score in one meter has bars that are as long as what is written in
// them, and no gaps.
func TestAnOrdinaryScoreHasNoGaps(t *testing.T) {
	s := threeStaves(3)
	p := s.Parts[0]
	p.Measures[0].Voices[0].Elements = []Element{&Note{Pitch: Pitch{Step: StepC, Octave: 5}, Dur: quarter}}
	p.Measures[1].Voices[0].Elements = []Element{&Note{Pitch: Pitch{Step: StepC, Octave: 5}, Dur: quarter}}
	if got := s.Gaps(p); got != nil {
		t.Errorf("gaps in a score of one meter: %+v", got)
	}
}
