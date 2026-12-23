/*
 * pmw_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pmw

import (
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/symbol"
)

func readSrc(t *testing.T, src string) *model.Score {
	t.Helper()
	s, err := Import(strings.NewReader(src))
	if err != nil {
		if _, partial := err.(*Partial); !partial {
			t.Fatal(err)
		}
	}
	return s
}

// notesOf is the notes of a bar's first voice, as pitch names, with each
// chord's notes joined by +.
func notesOf(m *model.Measure) []string {
	var out []string
	for _, el := range m.Voices[0].Elements {
		switch e := el.(type) {
		case *model.Note:
			out = append(out, e.Pitch.String())
		case *model.Chord:
			var p []string
			for _, n := range e.Notes {
				p = append(p, n.Pitch.String())
			}
			out = append(out, strings.Join(p, "+"))
		case *model.Rest:
			out = append(out, "r")
		}
	}
	return out
}

func same(a, b []string) bool { return strings.Join(a, " ") == strings.Join(b, " ") }

func TestRegistered(t *testing.T) {
	imp, err := format.ImporterFor("song.pmw")
	if err != nil {
		t.Fatal(err)
	}
	if imp.Name() != "Philip's Music Writer" {
		t.Errorf("the importer for .pmw is %q", imp.Name())
	}
}

func TestPitchOctavesAndLengths(t *testing.T) {
	// Octave 0 starts at the C below middle C; a clef can set another.
	s := readSrc(t, "[stave 1 treble 1] c c' C` d-e=f=g | [octave 0] c | [endstave]")
	m := s.Parts[0].Measures
	if got := notesOf(m[0]); !same(got, []string{"C4", "C5", "C3", "D4", "E4", "F4", "G4"}) {
		t.Errorf("pitches %v", got)
	}
	d := func(n, m int) model.Duration { return model.Duration{Num: n, Den: m} }
	want := []model.Duration{d(1, 4), d(1, 4), d(1, 2), d(1, 8), d(1, 16), d(1, 16), d(1, 4)}
	for i, el := range m[0].Voices[0].Elements {
		if el.Duration().Cmp(want[i]) != 0 {
			t.Errorf("note %d lasts %v, want %v", i, el.Duration(), want[i])
		}
	}
	if got := notesOf(m[1]); !same(got, []string{"C3"}) {
		t.Errorf("after [octave 0]: %v", got)
	}
}

func TestAccidentalsLastTheBar(t *testing.T) {
	s := readSrc(t, "key G\n[stave 1 treble 1] #c c %f f | c f | [endstave]")
	m := s.Parts[0].Measures
	if got := notesOf(m[0]); !same(got, []string{"C#4", "C#4", "F4", "F4"}) {
		t.Errorf("bar 1: %v", got)
	}
	if got := notesOf(m[1]); !same(got, []string{"C4", "F#4"}) {
		t.Errorf("bar 2, the key again: %v", got)
	}
	n := m[0].Voices[0].Elements[1].(*model.Note)
	if !n.Forced || n.Accidental != model.NoAccidental {
		t.Errorf("the second C# shows %v, forced %v: PMW writes it without", n.Accidental, n.Forced)
	}
}

func TestChordsTupletsAndCopies(t *testing.T) {
	s := readSrc(t, "time 2/4\n[stave 1 treble 1] (c'-eg) x {d-e-f-} | p g [endstave]")
	m := s.Parts[0].Measures
	if got := notesOf(m[0]); !same(got, []string{"C5+E4+G4", "C5+E4+G4", "D4", "E4", "F4"}) {
		t.Errorf("bar 1: %v", got)
	}
	tri := m[0].Voices[0].Elements[2].(*model.Note)
	if tri.Dur.Cmp(model.Duration{Num: 1, Den: 12}) != 0 || tri.Tuplet == nil ||
		tri.Tuplet.Actual != 3 || tri.Tuplet.Normal != 2 || !tri.Tuplet.Start {
		t.Errorf("a triplet quaver: %v %+v", tri.Dur, tri.Tuplet)
	}
	if got := notesOf(m[1]); !same(got, []string{"F4", "G4"}) {
		t.Errorf("p copies the pitch before: %v", got)
	}
}

func TestTiesAndShortSlurs(t *testing.T) {
	s := readSrc(t, "[stave 1 treble 1] a_a b_c' R | [endstave]")
	els := s.Parts[0].Measures[0].Voices[0].Elements
	a1, a2 := els[0].(*model.Note), els[1].(*model.Note)
	if !a1.TieStart || !a2.TieStop {
		t.Error("an underscore between the same pitch is a tie")
	}
	b, c := els[2].(*model.Note), els[3].(*model.Note)
	if b.TieStart || b.SlurStart != 1 || c.SlurStop != 1 {
		t.Error("an underscore between different pitches is a short slur")
	}
}

func TestUnderlay(t *testing.T) {
	s := readSrc(t, "[stave 1 treble 1 text underlay] \"Hap-py birth-day= to\" c c d d d c | [endstave]")
	var got []string
	for _, el := range s.Parts[0].Measures[0].Voices[0].Elements {
		n := el.(*model.Note)
		if len(n.Lyrics) == 0 {
			got = append(got, "_")
			continue
		}
		l := n.Lyrics[0]
		got = append(got, l.Text+map[model.Syllabic]string{
			model.SyllableBegin: "-", model.SyllableMiddle: "-", model.SyllableEnd: "", model.SyllableSingle: ""}[l.Syllabic])
	}
	if !same(got, []string{"Hap-", "py", "birth-", "day", "_", "to"}) {
		t.Errorf("syllables %v", got)
	}
}

func TestRepeatsAndEndings(t *testing.T) {
	s := readSrc(t, "[stave 1 treble 1] a a a a | (: b b b b | [1st] c c c c :) | [2nd] d d d d | [endstave]")
	m := s.Parts[0].Measures
	if m[0].RightBarline != model.BarRepeatStart {
		t.Errorf("the repeat starts after bar 1: %v", m[0].RightBarline)
	}
	if m[2].RightBarline != model.BarRepeatEnd {
		t.Errorf("and ends at bar 3: %v", m[2].RightBarline)
	}
	if e := m[2].Ending; e == nil || e.Numbers[0] != 1 || !e.Start || !e.Stop {
		t.Errorf("the first-time bar: %+v", e)
	}
	if e := m[3].Ending; e == nil || e.Numbers[0] != 2 {
		t.Errorf("the second-time bar: %+v", e)
	}
	if m[3].RightBarline != model.BarFinal {
		t.Errorf("the piece ends with a final bar line: %v", m[3].RightBarline)
	}
}

func TestMacrosAndRepeatedBars(t *testing.T) {
	src := "*define tri() {&&1-&&2-&&3-}\n" +
		"[stave 1 treble 1] &tri(c,d,e) &tri(f,g,a) | [3] g g | [endstave]"
	m := readSrc(t, src).Parts[0].Measures
	if got := notesOf(m[0]); !same(got, []string{"C4", "D4", "E4", "F4", "G4", "A4"}) {
		t.Errorf("the macro: %v", got)
	}
	if len(m) != 4 {
		t.Fatalf("[3] writes the bar three times: %d bars", len(m))
	}
	for i := 1; i < 4; i++ {
		if got := notesOf(m[i]); !same(got, []string{"G4", "G4"}) {
			t.Errorf("bar %d: %v", i+1, got)
		}
	}
}

func TestHeadingsNamesAndGroups(t *testing.T) {
	src := `heading "|Sonata|"
heading "Words||Music by Somebody"
brace 1-2
[stave 1 "Right" treble 1] c | [endstave]
[stave 2 "Left" bass 0] C | [endstave]`
	s := readSrc(t, src)
	if s.Identity.Title != "Sonata" || s.Identity.Composer != "Music by Somebody" || s.Identity.Lyricist != "Words" {
		t.Errorf("identity %+v", s.Identity)
	}
	if s.Parts[0].Name != "Right" || s.Parts[1].Clef != model.Bass {
		t.Errorf("staves %q %v", s.Parts[0].Name, s.Parts[1].Clef)
	}
	if len(s.Groups) != 1 || s.Groups[0].Symbol != model.GroupBrace {
		t.Errorf("groups %+v", s.Groups)
	}
	if !s.Tempo.Silent {
		t.Error("PMW prints no speed of its own")
	}
}

func TestCustomKey(t *testing.T) {
	s := readSrc(t, "makekey X1 $4 #1\nkey X1\n[stave 1 treble 1] b f f | [endstave]")
	p := s.Parts[0]
	if p.Key.Fifths != -1 {
		t.Errorf("drawn as one flat: %d", p.Key.Fifths)
	}
	els := p.Measures[0].Voices[0].Elements
	if got := notesOf(p.Measures[0]); !same(got, []string{"Bb4", "F#4", "F#4"}) {
		t.Errorf("pitches %v", got)
	}
	if els[1].(*model.Note).Accidental != model.Sharp || els[2].(*model.Note).Accidental != model.NoAccidental {
		t.Error("the sharp the signature does not draw is on the first F of the bar")
	}
}

func TestReportsWhatItLeavesOut(t *testing.T) {
	_, err := Import(strings.NewReader("[stave 1 treble 1] [footnote \"see below\"] c | [endstave]"))
	p, ok := err.(*Partial)
	if !ok || len(p.Details()) == 0 || !strings.Contains(p.Details()[0], "footnote") {
		t.Errorf("the footnote is reported: %v", err)
	}
}

const boxed = `draw box
  -2 headleft sub accleft sub stembottom 1.3 sub moveto
  stemtop stembottom sub 2.6 add dup 0 exch rlineto
  headleft headright add 4 add accleft add dup 0 rlineto exch
  0 exch neg rlineto
  neg 0 rlineto
  stroke
enddraw
draw tick
  0 20 moveto 3 4 rlineto 2 setlinewidth stroke
enddraw
draw spare
  0 0 moveto 4 0 rlineto 0 4 rlineto fill
enddraw
[stave 1 treble 1] [draw box] c [draw tick] e [draw box] c'' | [endstave]
`

func TestDrawingsAreTheScoresSymbols(t *testing.T) {
	s, reg, err := read(strings.NewReader(boxed))
	if err != nil {
		t.Fatal(err)
	}
	els := s.Parts[0].Measures[0].Voices[0].Elements
	mark := func(i int) model.SymbolMark {
		m := els[i].(*model.Note).Symbols
		if len(m) != 1 {
			t.Fatalf("note %d has %d symbols", i+1, len(m))
		}
		return m[0]
	}
	low, tick, high := mark(0), mark(1), mark(2)
	if !low.Pinned || !tick.Pinned {
		t.Error("a drawing is measured from its note, not stacked with the marks")
	}
	// The tick does not look at its note: one symbol, under its own name.
	if tick.Name != "tick" {
		t.Errorf("the tick is %q", tick.Name)
	}
	// The box does: one for each shape of note it goes round.
	if low.Name == high.Name || !strings.HasPrefix(low.Name, "box for C4") {
		t.Errorf("boxes %q and %q", low.Name, high.Name)
	}
	// Round its note: from below the head to above the stem, which for
	// C4 is a ledger line under the stave and for C6 is above it.
	for _, m := range []model.SymbolMark{low, high} {
		sym, ok := reg.Lookup(m.Name)
		if !ok || sym.Kind != symbol.FromVector {
			t.Fatalf("%s is not among the symbols", m.Name)
		}
		p, err := symbol.ParsePath(sym.Path)
		if err != nil {
			t.Fatal(err)
		}
		_, y0, _, y1 := p.Bounds()
		top, bottom := y0+m.OffsetY, y1+m.OffsetY // from the bottom line, down
		var head float64
		if m.Name == low.Name {
			head = 1 // C4, a space under the bottom line
		} else {
			head = -6 // C6, three spaces over the top line
		}
		if !(top < head && bottom > head) {
			t.Errorf("%s runs %.2f to %.2f, which is not round a head at %.2f", m.Name, top, bottom, head)
		}
	}
	// And what the file defines without using is there to be used.
	if _, ok := reg.Lookup("spare"); !ok {
		t.Error("a drawing the staves never use is in the symbols too")
	}
	if got := format.SymbolsFor("x.pmw", strings.NewReader(boxed)); got == nil || got.Len() != reg.Len() {
		t.Error("the format hands its drawings over by name")
	}
}
