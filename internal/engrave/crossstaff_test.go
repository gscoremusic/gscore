/*
 * crossstaff_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Notes written on the staff next door.
 *
 * The thing that has to be exactly right is the height. A note written
 * across is read against the OTHER staff's clef and drawn at the OTHER
 * staff's position, and either of those got wrong puts the notehead on a
 * line that means a different pitch — which is not a misprint, it is a
 * wrong note, and nothing on the page says so.
 *
 * So these do not check that something was drawn somewhere plausible.
 * They check that a note written across lands on exactly the spot the
 * same pitch occupies when it is written on that staff to begin with.
 */

package engrave

import (
	"math"
	"sort"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// pianoWith builds a grand staff: a treble staff holding upper, a bass
// staff holding lower, joined so they are drawn as one instrument.
func pianoWith(upper, lower []model.Element) *model.Score {
	bar := func(els []model.Element) []*model.Measure {
		return []*model.Measure{{
			Voices:       []*model.Voice{{Elements: els}},
			RightBarline: model.BarSingle,
		}}
	}
	time := model.TimeSignature{Beats: 4, BeatValue: 4}
	return &model.Score{
		Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}},
		Parts: []*model.Part{
			{Name: "Piano", Clef: model.Treble, Time: time, Measures: bar(upper)},
			{Name: "Piano", Clef: model.Bass, Time: time, Measures: bar(lower)},
		},
		Groups: []model.StaffGroup{{First: 0, Last: 1,
			Symbol: model.GroupBrace, Barlines: true, Name: "Piano"}},
	}
}

func eighth(step model.Step, oct int) *model.Note {
	return &model.Note{
		Pitch: model.Pitch{Step: step, Octave: oct},
		Dur:   model.Duration{Num: 1, Den: 8},
	}
}

// headYOf is where the one notehead of a drawing sits.
func headYOf(t *testing.T, lay *Layout, which int) float64 {
	t.Helper()
	var heads []Glyph
	for _, g := range lay.Glyphs {
		if strings.HasPrefix(g.Name, "notehead") {
			heads = append(heads, g)
		}
	}
	if which >= len(heads) {
		t.Fatalf("only %d noteheads were drawn, wanted number %d",
			len(heads), which+1)
	}
	return heads[which].Y
}

// staffTopsOf is where each staff of a two-staff system begins, read off
// the ruled lines themselves.
//
// Measured inside the one drawing rather than by engraving the music twice
// and comparing. Two layouts do not have their staves in the same places:
// the gap between them is worked out from what is written around them, so
// a score with a note on the upper staff and one with the same note on the
// lower are spaced differently, and comparing the two measures that
// difference rather than anything about the note.
func staffTopsOf(t *testing.T, lay *Layout) (upper, lower float64) {
	t.Helper()
	// The long ones. A ledger line is level and runs left to right too,
	// and a note high above the lower staff draws several — taken for
	// staff lines they shuffle every index along, which is a test that
	// fails on exactly the notes it is there to check.
	widest := 0.0
	for _, l := range lay.Lines {
		if l.Y1 == l.Y2 && l.X2-l.X1 > widest {
			widest = l.X2 - l.X1
		}
	}
	seen := map[float64]bool{}
	var ys []float64
	for _, l := range lay.Lines {
		if l.Y1 != l.Y2 || l.X2-l.X1 < widest*0.5 {
			continue
		}
		y := math.Round(l.Y1*100) / 100
		if !seen[y] {
			seen[y] = true
			ys = append(ys, y)
		}
	}
	sort.Float64s(ys)
	if len(ys) != 10 {
		t.Fatalf("%d staff lines were ruled, want ten: %v", len(ys), ys)
	}
	return ys[0], ys[5]
}

// wantY is where a pitch sits on a staff whose top line is at top, read in
// a given clef.
func wantY(top float64, clef model.Clef, p model.Pitch) float64 {
	return top + stepY(float64(StaffStep(clef, p))) - stepY(float64(staffHeight*2))
}

// The whole of it: a note written across lands on exactly the line that
// pitch occupies on the staff it was written onto, read in that staff's
// clef.
func TestANoteWrittenAcrossLandsWhereThatStaffPutsIt(t *testing.T) {
	for _, tc := range []struct {
		step model.Step
		oct  int
	}{
		{model.StepC, 4}, {model.StepG, 3}, {model.StepE, 3},
		{model.StepA, 4}, {model.StepD, 3},
	} {
		n := eighth(tc.step, tc.oct)
		n.Cross = model.OnStaffBelow
		lay := Engrave(pianoWith([]model.Element{n}, nil), DefaultOptions())

		_, lower := staffTopsOf(t, lay)
		got := headYOf(t, lay, 0)
		want := wantY(lower, model.Bass, n.Pitch)
		if math.Abs(got-want) > 0.01 {
			t.Errorf("%v%d written across sits at %.3f; the bass staff "+
				"writes that pitch at %.3f — %.1f lines out",
				tc.step, tc.oct, got, want, (got-want)/0.5)
		}
	}
}

// Read against the other staff's clef, which is the half of this that
// looks right and is wrong: a C on a ledger line under the treble staff is
// the third space of the bass staff, and a note drawn at the right height
// against the wrong clef is a sixth out with nothing to say so.
func TestANoteWrittenAcrossIsReadAgainstThatStaffsClef(t *testing.T) {
	n := eighth(model.StepC, 4)
	n.Cross = model.OnStaffBelow
	lay := Engrave(pianoWith([]model.Element{n}, nil), DefaultOptions())
	_, lower := staffTopsOf(t, lay)
	got := headYOf(t, lay, 0)

	// Middle C is one ledger line below the treble staff and one ledger
	// line above the bass staff — the same pitch, five lines apart on the
	// page. Reading it in the treble clef and drawing it on the bass
	// staff would put it there.
	wrong := wantY(lower, model.Treble, n.Pitch)
	if math.Abs(got-wrong) < 0.01 {
		t.Errorf("it was drawn on the bass staff but read in the treble "+
			"clef: %.3f", got)
	}
	if want := wantY(lower, model.Bass, n.Pitch); math.Abs(got-want) > 0.01 {
		t.Errorf("it sits at %.3f, want %.3f", got, want)
	}
}

// And the other way: a left-hand note written up on the treble staff.
func TestANoteCanBeWrittenOnTheStaffAbove(t *testing.T) {
	n := eighth(model.StepE, 4)
	n.Cross = model.OnStaffAbove
	lay := Engrave(pianoWith(nil, []model.Element{n}), DefaultOptions())

	upper, _ := staffTopsOf(t, lay)
	got := headYOf(t, lay, 0)
	if want := wantY(upper, model.Treble, n.Pitch); math.Abs(got-want) > 0.01 {
		t.Errorf("written up it sits at %.3f, want %.3f", got, want)
	}
}

// A note with no staff to go to is written where it is, rather than off
// the top of the page.
func TestANoteWithNowhereToGoStaysPut(t *testing.T) {
	up := eighth(model.StepE, 4)
	up.Cross = model.OnStaffAbove // the top staff has nothing above it
	lay := Engrave(pianoWith([]model.Element{up}, nil), DefaultOptions())

	upper, _ := staffTopsOf(t, lay)
	got := headYOf(t, lay, 0)
	if want := wantY(upper, model.Treble, up.Pitch); math.Abs(got-want) > 0.01 {
		t.Errorf("it moved to %.3f from %.3f", got, want)
	}
}

// The beam of a group that crosses goes between the staves, and every stem
// reaches it. A beam left over the upper staff would have its stems running
// down through everything written in the gap.
func TestACrossingBeamGoesBetweenTheStaves(t *testing.T) {
	var els []model.Element
	for i, n := range []*model.Note{
		eighth(model.StepG, 4), eighth(model.StepE, 4),
		eighth(model.StepC, 4), eighth(model.StepG, 3),
	} {
		if i >= 2 {
			n.Cross = model.OnStaffBelow
		}
		els = append(els, n)
	}
	lay := Engrave(pianoWith(els, nil), DefaultOptions())

	upperTop, lowerTop := staffTopsOf(t, lay)
	upperBottom := upperTop + staffHeight

	// The beam is a quad. The one belonging to this group sits in the gap.
	if len(lay.Quads) == 0 {
		t.Fatal("no beam was drawn")
	}
	found := false
	for _, q := range lay.Quads {
		y := q.Y[0]
		if y > upperBottom && y < lowerTop {
			found = true
		}
	}
	if !found {
		var ys []float64
		for _, q := range lay.Quads {
			ys = append(ys, q.Y[0])
		}
		t.Errorf("no beam between %.2f and %.2f; the beams are at %v",
			upperBottom, lowerTop, ys)
	}
}

// Nothing about the music changes, which is the whole point of its being a
// mark rather than a move: the note is still in the voice and bar it was
// in, so what sounds is untouched.
func TestWritingANoteAcrossChangesNothingAboutTheMusic(t *testing.T) {
	n := eighth(model.StepC, 4)
	n.Cross = model.OnStaffBelow
	s := pianoWith([]model.Element{n}, nil)

	if got := len(s.Parts[0].Measures[0].Voices[0].Elements); got != 1 {
		t.Errorf("the upper staff holds %d things", got)
	}
	if len(s.Parts[1].Measures) > 0 &&
		len(s.Parts[1].Measures[0].Voices[0].Elements) != 0 {
		t.Error("something was moved onto the lower staff")
	}
	if n.Pitch.MIDI() != 60 {
		t.Errorf("the note now sounds %d", n.Pitch.MIDI())
	}
}

/*
 * Words for the whole system.
 *
 * A tempo marking is read by everybody, so it goes over the top staff of
 * the system whichever staff it was typed on.
 */

func withText(el model.Element, t model.TextMark) model.Element {
	switch e := el.(type) {
	case *model.Note:
		e.Texts = append(e.Texts, t)
	}
	return el
}

func TestWordsForEverybodyGoOverTheTopStaff(t *testing.T) {
	lower := eighth(model.StepG, 3)
	withText(lower, model.TextMark{Text: "Allegro", Style: model.TextTempo})
	lay := Engrave(pianoWith(
		[]model.Element{eighth(model.StepG, 4)},
		[]model.Element{lower}), DefaultOptions())

	upper, lowerTop := staffTopsOf(t, lay)
	var at float64
	found := false
	for _, tx := range lay.Texts {
		if tx.S == "Allegro" {
			at, found = tx.Y, true
		}
	}
	if !found {
		t.Fatal("the marking was not drawn")
	}
	if at >= upper {
		t.Errorf("it sits at %.2f, which is not above the top staff at %.2f",
			at, upper)
	}
	if at > lowerTop {
		t.Errorf("it sits at %.2f, below the staff it was typed on", at)
	}
}

// And words for one player stay with that player, however far up the page
// the system marking went.
//
// This is what went wrong first: the marking was drawn above the top staff
// during the lower staff's pass, and a staff's outline is whatever went on
// the page during its pass — so the lower staff looked as tall as the
// system, and everything else it had to place was pushed clear of that. A
// "pizz." two bars later came out above the top staff.
func TestWordsForOnePlayerStayWithThatPlayer(t *testing.T) {
	a := eighth(model.StepG, 3)
	withText(a, model.TextMark{Text: "Allegro", Style: model.TextTempo})
	b := eighth(model.StepE, 3)
	withText(b, model.TextMark{Text: "pizz.", Style: model.TextTechnique})
	lay := Engrave(pianoWith(
		[]model.Element{eighth(model.StepG, 4), eighth(model.StepG, 4)},
		[]model.Element{a, b}), DefaultOptions())

	upper, lowerTop := staffTopsOf(t, lay)
	for _, tx := range lay.Texts {
		if tx.S != "pizz." {
			continue
		}
		if tx.Y < upper {
			t.Errorf("pizz. was drawn at %.2f, above the top staff at %.2f — "+
				"it belongs to the lower staff at %.2f", tx.Y, upper, lowerTop)
		}
		// Just above its own staff, not far off somewhere.
		if tx.Y < lowerTop-6 {
			t.Errorf("pizz. is %.2f spaces above its own staff", lowerTop-tx.Y)
		}
		return
	}
	t.Fatal("pizz. was not drawn")
}

// Two of them over the same place are stacked rather than printed on top
// of each other.
func TestTwoSystemMarkingsDoNotCollide(t *testing.T) {
	a := eighth(model.StepG, 3)
	withText(a, model.TextMark{Text: "Allegro", Style: model.TextTempo})
	withText(a, model.TextMark{Text: "To Coda", Style: model.TextDirection})
	lay := Engrave(pianoWith(
		[]model.Element{eighth(model.StepG, 4)},
		[]model.Element{a}), DefaultOptions())

	ys := map[string]float64{}
	for _, tx := range lay.Texts {
		if tx.S == "Allegro" || tx.S == "To Coda" {
			ys[tx.S] = tx.Y
		}
	}
	if len(ys) != 2 {
		t.Fatalf("only %v were drawn", ys)
	}
	if math.Abs(ys["Allegro"]-ys["To Coda"]) < 1 {
		t.Errorf("they were written on top of each other, both at about %.2f",
			ys["Allegro"])
	}
}

// A left-hand note on its own, written on the treble staff, stems down: back
// towards the staff it belongs to and under the right hand's notes, not up
// through them. Bar 28 of Black and Tan Fantasy, where three of them had
// their flags drawn through the right hand's chords.
func TestALoneNoteWrittenAboveStemsDown(t *testing.T) {
	q := func(s model.Step, o int) *model.Note {
		return &model.Note{Pitch: model.Pitch{Step: s, Octave: o},
			Dur: model.Duration{Num: 1, Den: 4}}
	}
	up := q(model.StepE, 4) // low in the treble: it would stem up there
	up.Cross = model.OnStaffAbove
	rest := &model.Rest{Dur: model.Duration{Num: 3, Den: 4}}
	lay := Engrave(pianoWith(
		[]model.Element{&model.Rest{Dur: model.Duration{Num: 1, Den: 1}}},
		[]model.Element{up, rest}), DefaultOptions())
	head := headYOf(t, lay, 0)
	for _, l := range lay.Lines {
		if math.Abs(l.X1-l.X2) > 0.01 || l.Thickness > DefaultOptions().Defaults.StemThickness {
			continue
		}
		lo, hi := math.Min(l.Y1, l.Y2), math.Max(l.Y1, l.Y2)
		if lo > head-1 && lo < head+1 && hi > head+2 {
			return // a stem from the head downwards
		}
		if hi > head-1 && hi < head+1 && lo < head-2 {
			t.Fatalf("the stem goes up from the head, to %.2f", lo)
		}
	}
	t.Fatal("no stem found at the note")
}

// A note written on the other staff is clicked where it is drawn: the place
// the editor is told about is its notehead, not where it would have been on
// its own staff.
func TestANoteWrittenAboveIsClickedWhereItIsDrawn(t *testing.T) {
	n := &model.Note{Pitch: model.Pitch{Step: model.StepD, Octave: 4},
		Dur: model.Duration{Num: 1, Den: 4}}
	n.Cross = model.OnStaffAbove
	lay := Engrave(pianoWith(
		[]model.Element{&model.Rest{Dur: model.Duration{Num: 1, Den: 1}}},
		[]model.Element{n, &model.Rest{Dur: model.Duration{Num: 3, Den: 4}}}),
		DefaultOptions())
	head := headYOf(t, lay, 0)
	for _, h := range lay.Hits {
		if h.Part != 1 {
			continue
		}
		for _, el := range h.Elements {
			if el.Kind == "note" {
				if math.Abs(el.Y-head) > 0.01 {
					t.Errorf("the note answers clicks at %.2f; its head is at %.2f", el.Y, head)
				}
				return
			}
		}
	}
	t.Fatal("the bass staff's bar has no note")
}

// The beam of a left hand written up onto the treble staff hangs midway
// between the staves, with stems of a proper length on the notes over it.
// It was measured from the treble staff's top line rather than its bottom,
// so it ran along just under the staff and the notes hung off it on stubs.
func TestACrossStaffBeamHangsBetweenTheStaves(t *testing.T) {
	low := eighth(model.StepB, 2)
	var up []model.Element
	for _, s := range []model.Step{model.StepC, model.StepD, model.StepE} {
		n := eighth(s, 4)
		n.Cross = model.OnStaffAbove
		up = append(up, n)
	}
	lay := Engrave(pianoWith(
		[]model.Element{&model.Rest{Dur: model.Duration{Num: 1, Den: 1}}},
		append([]model.Element{low}, up...)), DefaultOptions())
	upper, lower := staffTopsOf(t, lay)
	if len(lay.Quads) == 0 {
		t.Fatal("no beam drawn")
	}
	top := math.Inf(1)
	for _, y := range lay.Quads[0].Y {
		top = math.Min(top, y)
	}
	mid := (upper + 4 + lower) / 2
	if math.Abs(top-mid) > 1.5 {
		t.Errorf("the beam is at %.2f; the middle between the staves is %.2f", top, mid)
	}
}

// The left hand's figure of the polyphony acid test: two notes on the bass
// staff, two written up on the treble, under one beam.
func climbingFigure() []model.Element {
	var els []model.Element
	for i, n := range []*model.Note{
		eighth(model.StepC, 3), eighth(model.StepG, 3),
		eighth(model.StepE, 4), eighth(model.StepG, 4),
	} {
		if i >= 2 {
			n.Cross = model.OnStaffAbove
		}
		els = append(els, n)
	}
	return els
}

// beamEnds is the height of the first beam drawn at its left end and at
// its right.
func beamEnds(t *testing.T, lay *Layout) (left, right float64) {
	t.Helper()
	if len(lay.Quads) == 0 {
		t.Fatal("no beam drawn")
	}
	q := lay.Quads[0]
	if q.X[0] > q.X[1] {
		return q.Y[1], q.Y[0]
	}
	return q.Y[0], q.Y[1]
}

// A figure crossing the staves does not push them apart. The beam and the
// stems reaching it are in the gap because that is where they go, and
// counted as reaching into it, they opened the gap until the two hands of
// a piano stood fourteen spaces apart around one bar of eighths.
func TestACrossingFigureLeavesTheStavesTheirGap(t *testing.T) {
	lay := Engrave(pianoWith(
		[]model.Element{&model.Rest{Dur: model.Duration{Num: 1, Den: 1}}},
		climbingFigure()), DefaultOptions())
	upper, lower := staffTopsOf(t, lay)
	gap := lower - upper - staffHeight
	if want := DefaultOptions().Spacings.StaffGap; gap > want+0.01 {
		t.Errorf("the staves are %.2f spaces apart, want the plain gap of %.2f", gap, want)
	}
}

// The beam of a figure climbing from one staff to the other climbs with
// it, as any beam over a rising figure does.
func TestACrossingBeamSlantsWithTheFigure(t *testing.T) {
	lay := Engrave(pianoWith(
		[]model.Element{&model.Rest{Dur: model.Duration{Num: 1, Den: 1}}},
		climbingFigure()), DefaultOptions())
	left, right := beamEnds(t, lay)
	if right >= left-0.25 {
		t.Errorf("the beam runs from %.2f to %.2f; a rising figure wants it rising", left, right)
	}
}

// And lies level where a slant would run into the notes. The left hand
// reaching up to an A under the treble staff and back to an E over its
// own falls on the page from one to the other, and a beam falling with it
// comes nearest both. The gap is opened for a level beam between them and
// no more, so tilted, it would cut one of the two stems short.
func TestACrossingBeamLiesLevelWhereASlantWouldCollide(t *testing.T) {
	var els []model.Element
	for _, n := range []struct {
		step  model.Step
		oct   int
		cross model.CrossStaff
	}{
		{model.StepA, 3, model.OnStaffAbove}, // two ledger lines under the treble
		{model.StepE, 4, model.OnOwnStaff},   // two ledger lines over the bass
	} {
		note := eighth(n.step, n.oct)
		note.Cross = n.cross
		els = append(els, note)
	}
	lay := Engrave(pianoWith(
		[]model.Element{&model.Rest{Dur: model.Duration{Num: 1, Den: 1}}},
		els), DefaultOptions())
	left, right := beamEnds(t, lay)
	if math.Abs(right-left) > 0.01 {
		t.Errorf("the beam runs from %.2f to %.2f; with no room to slant it lies level", left, right)
	}
}

// A chord written across and tied is tied where it is drawn: on the staff
// it was written onto, beside its own noteheads. Drawn at its home staff's
// height and read in its home staff's clef, the held chord of a piano's
// lower voice put its curves round the upper voice's note, under the
// treble staff, and left its own noteheads bare (the Altès solo, bar 22).
func TestATieWrittenAcrossIsDrawnOnThatStaff(t *testing.T) {
	held := func(start bool) *model.Chord {
		c := &model.Chord{
			Notes: []*model.Note{
				{Pitch: model.Pitch{Step: model.StepF, Octave: 3}},
				{Pitch: model.Pitch{Step: model.StepG, Octave: 3}},
			},
			Dur: model.Duration{Num: 1, Den: 2},
		}
		c.Cross = model.OnStaffBelow
		for i := range c.Notes {
			c.Notes[i].TieStart = start
			c.Notes[i].TieStop = !start
		}
		return c
	}
	lay := Engrave(pianoWith([]model.Element{held(true), held(false)}, nil), DefaultOptions())
	upper, lower := staffTopsOf(t, lay)
	if len(lay.Curves) != 2 {
		t.Fatalf("%d curves were drawn, want a tie for each of the two notes", len(lay.Curves))
	}
	for _, c := range lay.Curves {
		// F3 and G3 are in the bass staff's upper spaces; a tie beside
		// them is within a space or so of them, and nowhere near the
		// treble staff, which ends four spaces above the bass staff's top.
		f := wantY(lower, model.Bass, model.Pitch{Step: model.StepF, Octave: 3})
		g := wantY(lower, model.Bass, model.Pitch{Step: model.StepG, Octave: 3})
		if c.Y1 < g-1.5 || c.Y1 > f+1.5 || math.Abs(c.Y1-c.Y2) > 0.01 {
			t.Errorf("a tie runs from %.2f to %.2f; the notes are at %.2f and %.2f "+
				"on the bass staff (the treble staff is at %.2f)", c.Y1, c.Y2, g, f, upper)
		}
	}
}

// A voice brought down onto the staff below is a line of music there and
// not on its own staff: the Altès right hand, bar 51, whose second voice is
// a staccato triplet of chords written on the bass staff under a first
// voice of Gs on the treble.
//
// Its marks and its figure go with its notes, onto the staff below: the
// staccatos by the heads, the accents and the 3 over the beam. Its stems go
// up, as the upper line of that staff, away from the other hand's notes.
// And it does not count as a second voice on the staff it left, so the
// first voice there is stemmed as a voice alone.
func TestAVoiceBroughtDownIsDrawnOnTheStaffBelow(t *testing.T) {
	third := model.Duration{Num: 1, Den: 12}
	trip := func(start, stop bool) *model.Tuplet {
		return &model.Tuplet{Actual: 3, Normal: 2, Start: start, Stop: stop}
	}
	var home, down []model.Element
	for i := 0; i < 3; i++ {
		g := &model.Note{Pitch: model.Pitch{Step: model.StepG, Octave: 4}, Dur: third}
		g.Tuplet = trip(i == 0, i == 2)
		home = append(home, g)
		c := &model.Chord{Dur: third, Notes: []*model.Note{
			{Pitch: model.Pitch{Step: model.StepG, Octave: 3}},
			{Pitch: model.Pitch{Step: model.StepB, Octave: 3, Alter: -1}},
		}}
		c.Cross = model.OnStaffBelow
		c.Articulations = []model.Articulation{model.Staccato, model.Accent}
		c.Tuplet = trip(i == 0, i == 2)
		down = append(down, c)
	}
	rest := func() model.Element {
		return &model.Rest{Dur: model.Duration{Num: 3, Den: 4}}
	}
	s := pianoWith(nil, []model.Element{rest(), &model.Rest{Dur: model.Duration{Num: 1, Den: 4}}})
	s.Parts[0].Measures[0].Voices = []*model.Voice{
		{Elements: append(home, rest())},
		{Elements: append(down, rest())},
	}
	lay := Engrave(s, DefaultOptions())
	upper, lower := staffTopsOf(t, lay)
	gap := func(y float64) bool { return y > upper+4 && y < lower }

	dots, accents := 0, []ArticulationPos{}
	for _, a := range lay.Articulations {
		switch a.Mark {
		case "staccato":
			dots++
			// Under the heads of chords stemmed up, on the bass staff:
			// not up over the treble staff they left.
			if mid := a.Y + a.Height/2; a.Above || mid < lower || mid > lower+4 {
				t.Errorf("a staccato of the chords brought down is at %.2f, above=%v; "+
					"the bass staff runs from %.2f to %.2f", mid, a.Above, lower, lower+4)
			}
		case "accent":
			accents = append(accents, a)
			// Over the beam of chords stemmed up from the bass staff: in
			// the gap between the staves.
			if !a.Above || !gap(a.Y) {
				t.Errorf("an accent of the chords brought down is at %.2f, above=%v; "+
					"the staves are at %.2f and %.2f", a.Y, a.Above, upper, lower)
			}
		}
	}
	if dots != 3 || len(accents) != 3 {
		t.Errorf("%d staccatos and %d accents were drawn, want 3 of each", dots, len(accents))
	}
	var figures []float64
	for _, tp := range lay.Tuplets {
		figures = append(figures, tp.Y)
	}
	sort.Float64s(figures)
	if len(figures) != 2 {
		t.Fatalf("%d triplet figures were drawn, want 2", len(figures))
	}
	// The first voice's over the treble staff, its stems up; the chords'
	// in the gap, over their own beam.
	if figures[0] > upper {
		t.Errorf("the Gs' 3 is at %.2f, under the top of the treble staff at %.2f: "+
			"they were stemmed down as a lower voice", figures[0], upper)
	}
	if !gap(figures[1]) {
		t.Errorf("the chords' 3 is at %.2f, not between the staves at %.2f and %.2f",
			figures[1], upper+4, lower)
	}
	// And beyond the accents, which go by the beam: a staccato's dot on
	// that side was printed against the 3.
	for _, a := range accents {
		if tp := figures[1]; tp+1 > a.Y {
			t.Errorf("the chords' 3 (%.2f to %.2f) reaches the accent at %.2f",
				tp, tp+1, a.Y)
		}
	}
}

// A chord split between the staves: its heads each land where their own
// staff puts them, read in that staff's clef, and one stem runs through
// all of them. The heads written across were drawn on the home staff
// against its clef, out on ledger lines over the bass staff, a tenth or
// more from where they were written.
func TestAChordSplitBetweenTheStavesHasOneStem(t *testing.T) {
	q := model.Duration{Num: 1, Den: 4}
	note := func(step model.Step, oct int) *model.Note {
		return &model.Note{Pitch: model.Pitch{Step: step, Octave: oct}, Dur: q}
	}
	low, mid, high := note(model.StepC, 3), note(model.StepE, 3), note(model.StepC, 5)
	high.Cross = model.OnStaffAbove
	ch := &model.Chord{Notes: []*model.Note{low, mid, high}, Dur: q}
	lay := Engrave(pianoWith(nil, []model.Element{ch}), DefaultOptions())

	upper, lower := staffTopsOf(t, lay)
	want := []float64{
		wantY(lower, model.Bass, low.Pitch),
		wantY(lower, model.Bass, mid.Pitch),
		wantY(upper, model.Treble, high.Pitch),
	}
	var heads []Glyph
	for _, g := range lay.Glyphs {
		if strings.HasPrefix(g.Name, "notehead") {
			heads = append(heads, g)
		}
	}
	if len(heads) != 3 {
		t.Fatalf("%d heads drawn, want 3", len(heads))
	}
	for i, h := range heads {
		if math.Abs(h.Y-want[i]) > 0.01 {
			t.Errorf("head %d sits at %.3f, want %.3f", i, h.Y, want[i])
		}
	}
	// One stem, standing at the chord and reaching from its lowest head
	// to its highest at least.
	x := heads[0].X
	stems := 0
	for _, l := range lay.Lines {
		if l.X1 != l.X2 || l.X1 < x-0.5 || l.X1 > x+2 {
			continue
		}
		top, bottom := math.Min(l.Y1, l.Y2), math.Max(l.Y1, l.Y2)
		if bottom-top < 1 {
			continue
		}
		stems++
		if top > want[2]+0.01 || bottom < want[0]-0.01 {
			t.Errorf("the stem runs %.3f to %.3f, short of the heads at %.3f and %.3f",
				top, bottom, want[2], want[0])
		}
	}
	if stems != 1 {
		t.Errorf("%d stems drawn, want one through the whole chord", stems)
	}
}
