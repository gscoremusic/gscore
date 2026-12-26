/*
 * openrepeat_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * An open repeat in front of the first bar.
 *
 * Every other open repeat is the closing barline of the bar before it, and
 * the first bar has no bar before it: asked for one, gscore said a repeat
 * goes back to the beginning anyway and drew nothing, and the only open
 * repeat anybody could get was in front of bar two. A reader wants it where
 * the music says it is.
 */

package app

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/model"
)

// repeatedFromTheTop is two bars of quarters with a close repeat after the
// second, and the open repeat asked for in front of the first.
func repeatedFromTheTop(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	for range 8 {
		h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=c5")
	}
	if n := len(h.app.score.Parts[0].Measures); n < 2 {
		t.Fatalf("%d bars, want 2", n)
	}
	h.post("/api/barline?part=0&measure=1&style=repeat-end")
	h.post("/api/barline?part=0&measure=0&style=repeat-start&before=1")
	return h
}

// firstNoteX is where the first notehead of the first bar is drawn.
func firstNoteX(lay *engrave.Layout) float64 {
	best := -1.0
	for _, g := range lay.Glyphs {
		if strings.HasPrefix(g.Name, "notehead") && (best < 0 || g.X < best) {
			best = g.X
		}
	}
	return best
}

func TestAnOpenRepeatCanStandInFrontOfTheFirstBar(t *testing.T) {
	h := repeatedFromTheTop(t)
	m := h.app.score.Parts[0].Measures
	if !m[0].OpenRepeat {
		t.Fatal("bar one does not open a repeat")
	}
	if m[0].RightBarline != model.BarSingle {
		t.Errorf("bar one closes with %v: the open repeat went on the wrong line", m[0].RightBarline)
	}

	// Drawn: a line that says it stands before bar one, with the dots
	// after it and the first note pushed clear of both.
	opt := engrave.DefaultOptions()
	opt.WriteAhead = false
	lay := engrave.Engrave(h.app.score, opt)
	var before *engrave.BarlinePos
	for i, b := range lay.Barlines {
		if b.Before {
			before = &lay.Barlines[i]
		}
	}
	if before == nil || before.Measure != 0 || before.Style != "repeat-start" {
		t.Fatalf("no open repeat drawn in front of bar one: %+v", lay.Barlines)
	}
	dots := 0
	for _, g := range lay.Glyphs {
		if g.Name == "augmentationDot" && g.X > before.X && g.X < before.X+3 {
			dots++
		}
	}
	if dots != 2 {
		t.Errorf("%d repeat dots after the line, want 2", dots)
	}
	if x := firstNoteX(lay); x <= before.X+1.5 {
		t.Errorf("the first note is at %.2f, on top of the repeat at %.2f", x, before.X)
	}

	// Played as it always was: twice through from the top.
	if got := fmt.Sprint(h.app.score.PlayOrder()); !strings.HasPrefix(got, "[0 1 0 1") {
		t.Errorf("played in the order %s, want the two bars twice", got)
	}

	// Taken away again by asking for no line there.
	h.post("/api/barline?part=0&measure=0&style=single&before=1")
	if h.app.score.Parts[0].Measures[0].OpenRepeat {
		t.Error("the open repeat is still there after it was taken away")
	}
	for _, b := range engrave.Engrave(h.app.score, opt).Barlines {
		if b.Before {
			t.Error("the open repeat is still drawn after it was taken away")
		}
	}
}

// In front of any other bar, "before" is the closing line of the bar before.
func TestTheLineInFrontOfALaterBarIsTheOneBeforeIt(t *testing.T) {
	h := repeatedFromTheTop(t)
	h.post("/api/barline?part=0&measure=1&style=repeat-start&before=1")
	m := h.app.score.Parts[0].Measures
	if m[0].RightBarline != model.BarRepeatStart || m[1].OpenRepeat {
		t.Errorf("bar one closes with %v and bar two opens %v; want the repeat on bar one's closing line",
			m[0].RightBarline, m[1].OpenRepeat)
	}
	if !strings.Contains(h.postFails("/api/barline?part=0&measure=0&style=final&before=1"), "open repeat") {
		t.Error("a final barline in front of bar one was not refused")
	}
}

// Kept by every file it can be written in, and read back from them.
func TestAnOpenRepeatOnTheFirstBarSurvivesTheFiles(t *testing.T) {
	h := repeatedFromTheTop(t)

	var native bytes.Buffer
	if err := gscore.Write(&native, h.app.score, nil); err != nil {
		t.Fatal(err)
	}
	back, _, err := gscore.Read(&native)
	if err != nil {
		t.Fatal(err)
	}
	if !back.Parts[0].Measures[0].OpenRepeat {
		t.Error("lost in the .gscore file")
	}

	for _, name := range []string{"x.musicxml", "x.abc"} {
		exp, err := format.ExporterFor(name)
		if err != nil {
			t.Fatal(err)
		}
		var file bytes.Buffer
		if err := exp.Export(&file, h.app.score); err != nil {
			t.Fatal(err)
		}
		imp, err := format.ImporterFor(name)
		if err != nil {
			t.Fatal(err)
		}
		got, err := imp.Import(bytes.NewReader(file.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		m := got.Parts[0].Measures
		if !m[0].OpenRepeat {
			t.Errorf("%s: lost on the way out and back:\n%s", name, file.String())
		}
		if m[1].RightBarline != model.BarRepeatEnd {
			t.Errorf("%s: the close repeat came back as %v", name, m[1].RightBarline)
		}
	}
}

// An ABC tune that opens with |: opens with a repeat, and one where the |:
// comes later does not open with one too.
func TestAnABCTuneThatOpensWithARepeatSaysSo(t *testing.T) {
	imp, err := format.ImporterFor("x.abc")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		tune string
		open bool
	}{
		{"X:1\nM:4/4\nL:1/4\nK:C\n|: CDEF | GABc :|\n", true},
		{"X:1\nM:4/4\nL:1/4\nK:C\nCDEF |: GABc :|\n", false},
	} {
		s, err := imp.Import(strings.NewReader(c.tune))
		if err != nil {
			t.Fatal(err)
		}
		m := s.Parts[0].Measures
		if m[0].OpenRepeat != c.open {
			t.Errorf("%q: bar one opens a repeat %v, want %v", c.tune, m[0].OpenRepeat, c.open)
		}
		if !c.open && m[0].RightBarline != model.BarRepeatStart {
			t.Errorf("%q: the later |: closes bar one as %v", c.tune, m[0].RightBarline)
		}
	}
}
