/*
 * repeathead_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * An opening repeat where a line ends: the sign is at the head of the next
 * line, where the reader comes back to, and not hanging off the end of the
 * one above.
 */

package engrave

import (
	"math"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// repeatDotsBySystem is how many repeat dots each system carries, and the
// x of the leftmost and rightmost on it.
func repeatDotsBySystem(lay *Layout) (count []int, first, last []float64) {
	count = make([]int, len(lay.Systems))
	first = make([]float64, len(lay.Systems))
	last = make([]float64, len(lay.Systems))
	for _, g := range lay.Glyphs {
		if g.Name != "augmentationDot" {
			continue
		}
		for i, sys := range lay.Systems {
			if g.Y < sys.Top || g.Y > sys.Bottom {
				continue
			}
			if count[i] == 0 || g.X < first[i] {
				first[i] = g.X
			}
			if count[i] == 0 || g.X > last[i] {
				last[i] = g.X
			}
			count[i]++
		}
	}
	return count, first, last
}

// firstHitOf is where a bar's music begins.
func firstHitOf(lay *Layout, bar int) Hit {
	for _, h := range lay.Hits {
		if h.Measure == bar {
			return h
		}
	}
	return Hit{}
}

func TestAnOpeningRepeatAtALineEndIsDrawnAtTheHeadOfTheNext(t *testing.T) {
	s := movements(4)
	s.Parts[0].Measures[1].RightBarline = model.BarRepeatStart
	s.Parts[0].Measures[2].SystemBreak = true

	lay := Engrave(s, DefaultOptions())
	if len(lay.Systems) != 2 {
		t.Fatalf("%d systems, want the two the break asks for", len(lay.Systems))
	}
	count, first, _ := repeatDotsBySystem(lay)
	if count[0] != 0 || count[1] != 2 {
		t.Fatalf("the repeat's dots: %d on the first line and %d on the second, want none and two",
			count[0], count[1])
	}
	// After the clef and before the music of the bar it opens.
	bar := firstHitOf(lay, 2)
	if first[1] >= bar.XMin || first[1] <= bar.StaffLeft {
		t.Errorf("the dots are at %.2f: want between the head of the staff at %.2f and the bar's music at %.2f",
			first[1], bar.StaffLeft, bar.XMin)
	}
	// The line above ends on its barline, with nothing past it.
	end := lay.Systems[0]
	staffEnd := 0.0
	for _, ln := range lay.Lines {
		if ln.Y1 == ln.Y2 && ln.Y1 >= end.Top && ln.Y1 <= end.Bottom && ln.X2 > staffEnd {
			staffEnd = ln.X2
		}
	}
	for _, b := range lay.Barlines {
		if b.Measure == 1 && b.Top < end.Bottom && math.Abs(b.X-staffEnd) > 0.2 {
			t.Errorf("the barline closing the first line is at %.2f, and the staff ends at %.2f", b.X, staffEnd)
		}
	}
	// And the sign is still the barline of the bar before: both the line
	// at the end and the sign at the head are that barline, to be clicked.
	at := 0
	for _, b := range lay.Barlines {
		if b.Measure == 1 && b.Style == model.BarRepeatStart.String() {
			at++
		}
	}
	if at != 2 {
		t.Errorf("the barline of the second bar is recorded %d times, want at the line end and at the head", at)
	}

	// The music of the line the sign heads begins where it would have, plus
	// the room the sign takes: the sign is not printed over the first note.
	plain := movements(4)
	plain.Parts[0].Measures[2].SystemBreak = true
	was := firstHitOf(Engrave(plain, DefaultOptions()), 2)
	if bar.XMin <= was.XMin+1 {
		t.Errorf("the bar after the sign begins at %.2f, and at %.2f with no sign: no room was made", bar.XMin, was.XMin)
	}
}

// One repeat ending where the next begins: the closing half ends the line
// and the opening half heads the next.
func TestAClosingAndOpeningRepeatIsDividedAtALineEnd(t *testing.T) {
	s := movements(4)
	s.Parts[0].Measures[1].RightBarline = model.BarRepeatBoth
	s.Parts[0].Measures[2].SystemBreak = true

	lay := Engrave(s, DefaultOptions())
	count, first, last := repeatDotsBySystem(lay)
	if len(count) != 2 || count[0] != 2 || count[1] != 2 {
		t.Fatalf("the dots are %v to a line, want two and two", count)
	}
	if bar := firstHitOf(lay, 1); last[0] <= bar.XMin {
		t.Errorf("the closing dots at %.2f are not after the music of the bar they close", last[0])
	}
	if bar := firstHitOf(lay, 2); first[1] >= bar.XMin {
		t.Errorf("the opening dots at %.2f are not in front of the bar they open at %.2f", first[1], bar.XMin)
	}
}

// Where no line ends there, the sign is where it always was; and in the
// strip, which is one line, nothing is divided.
func TestAnOpeningRepeatInsideALineIsLeftAlone(t *testing.T) {
	s := movements(4)
	s.Parts[0].Measures[1].RightBarline = model.BarRepeatStart

	lay := Engrave(s, DefaultOptions())
	count, first, _ := repeatDotsBySystem(lay)
	if len(count) != 1 || count[0] != 2 {
		t.Fatalf("the dots are %v to a line, want the two on the one line", count)
	}
	if a, b := firstHitOf(lay, 1), firstHitOf(lay, 2); first[0] <= a.XMin || first[0] >= b.XMin {
		t.Errorf("the dots at %.2f are not between the second bar and the third", first[0])
	}

	s.Parts[0].Measures[2].SystemBreak = true
	opt := DefaultOptions()
	opt.Mode = Strip
	strip := Engrave(s, opt)
	count, _, _ = repeatDotsBySystem(strip)
	if len(count) != 1 || count[0] != 2 {
		t.Errorf("in the strip the dots are %v to a line, want two on the one", count)
	}
}

// An opening repeat closing the last bar of the piece has no next line to
// go to, and stays.
func TestAnOpeningRepeatOnTheLastBarStays(t *testing.T) {
	s := movements(2)
	s.Parts[0].Measures[1].RightBarline = model.BarRepeatStart
	count, _, _ := repeatDotsBySystem(Engrave(s, DefaultOptions()))
	if len(count) != 1 || count[0] != 2 {
		t.Errorf("the dots are %v to a line, want the two left where they were", count)
	}
}
