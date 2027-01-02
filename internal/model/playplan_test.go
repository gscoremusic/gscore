/*
 * playplan_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The playing plan: what is played, in what order, by whom.
 */

package model

import (
	"reflect"
	"testing"
)

// planned is a score of so many staves and bars, each bar one whole note.
func planned(staves, bars int) *Score {
	s := &Score{Tempo: Tempo{BPM: 120, Unit: Duration{Num: 1, Den: 4}}}
	for p := 0; p < staves; p++ {
		part := &Part{Clef: Treble, Time: TimeSignature{Beats: 4, BeatValue: 4}}
		for b := 0; b < bars; b++ {
			part.Measures = append(part.Measures, &Measure{
				Voices: []*Voice{{Elements: []Element{
					&Note{Pitch: Pitch{Step: StepC, Octave: 4}, Dur: Duration{Num: 1, Den: 1}},
				}}},
				RightBarline: BarSingle,
			})
		}
		s.Parts = append(s.Parts, part)
	}
	return s
}

func barsOf(played []PlayedBar) []int {
	var out []int
	for _, p := range played {
		out = append(out, p.Bar)
	}
	return out
}

func stepsOf(played []PlayedBar) []int {
	var out []int
	for _, p := range played {
		out = append(out, p.Step)
	}
	return out
}

func TestAScoreWithNoPlanIsPlayedAsWritten(t *testing.T) {
	s := planned(2, 3)
	if got := barsOf(s.Performance()); !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Errorf("played %v", got)
	}
	// A plan that is switched off is kept and not followed.
	s.Plan = &PlayPlan{Steps: []PlayStep{{First: 2, Last: 2}}}
	if got := barsOf(s.Performance()); !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Errorf("a plan switched off was followed: %v", got)
	}
	if s.PlanInForce() != nil {
		t.Error("a plan switched off is in force")
	}
}

func TestThePlansStepsArePlayedOneAfterAnother(t *testing.T) {
	s := planned(2, 4)
	s.Plan = &PlayPlan{On: true, Steps: []PlayStep{
		{Name: "Melody", First: 0, Last: 3},
		{Name: "Vamp", First: 2, Last: 3, Times: 2},
		{Name: "Out", First: 0, Last: 0},
	}}
	got := s.Performance()
	if want := []int{0, 1, 2, 3, 2, 3, 2, 3, 0}; !reflect.DeepEqual(barsOf(got), want) {
		t.Errorf("played %v, want %v", barsOf(got), want)
	}
	if want := []int{0, 0, 0, 0, 1, 1, 1, 1, 2}; !reflect.DeepEqual(stepsOf(got), want) {
		t.Errorf("in steps %v, want %v", stepsOf(got), want)
	}
}

// A repeat written inside a step's bars is taken where the step asks for
// them, each time the step is played.
func TestAStepFollowsTheRepeatsWrittenInIt(t *testing.T) {
	s := planned(1, 4)
	s.Parts[0].Measures[1].RightBarline = BarRepeatEnd
	if !s.HasRepeats() || planned(1, 4).HasRepeats() {
		t.Error("which of the two scores has a repeat in it is the wrong way round")
	}
	s.Plan = &PlayPlan{On: true, Steps: []PlayStep{{First: 0, Last: 2, Repeats: true}}}
	if got, want := barsOf(s.Performance()), []int{0, 1, 0, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("played %v, want %v", got, want)
	}
	// Unless it says so a step is played straight through: the plan is the
	// road map, and a form that stands between repeat signs can be asked
	// for once.
	s.Plan.Steps[0].Repeats = false
	if got, want := barsOf(s.Performance()), []int{0, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("played straight through %v, want %v", got, want)
	}
}

// A plan left naming bars the score no longer has plays the score rather
// than nothing.
func TestAPlanWithNoBarsLeftPlaysTheScore(t *testing.T) {
	s := planned(1, 2)
	s.Plan = &PlayPlan{On: true, Steps: []PlayStep{{First: 7, Last: 9}}}
	if got := barsOf(s.Performance()); !reflect.DeepEqual(got, []int{0, 1}) {
		t.Errorf("played %v", got)
	}
}

func TestASilentStaffDoesNotSound(t *testing.T) {
	p := &PlayPlan{On: true, Steps: []PlayStep{
		{First: 0, Last: 1, Silent: []int{1}},
		{First: 0, Last: 1},
	}}
	if !p.Sounds(0, 0, 0) || p.Sounds(0, 1, 0) {
		t.Error("the first step should play staff 1 and not staff 2")
	}
	if !p.Sounds(1, 1, 2) {
		t.Error("the second step should play staff 2")
	}
}

// Of the staves one player moves between, exactly one sounds in any bar,
// the same one however often it is asked; over enough bars each gets its
// turn; and another reading of the plan is another choice.
func TestOnePlayersStavesSoundOneAtATime(t *testing.T) {
	p := &PlayPlan{On: true, OneOf: [][]int{{1, 2}},
		Steps: []PlayStep{{First: 0, Last: 63}, {First: 0, Last: 63, Silent: []int{1}}}}
	turns := map[int]int{}
	var reading []int
	for at := 0; at < 64; at++ {
		one, two := p.Sounds(0, 1, at), p.Sounds(0, 2, at)
		if one == two {
			t.Fatalf("bar %d: staves 2 and 3 both %v", at, one)
		}
		if one != p.Sounds(0, 1, at) {
			t.Fatalf("bar %d: asked twice, answered differently", at)
		}
		if !p.Sounds(0, 0, at) {
			t.Fatalf("bar %d: a staff in no set fell silent", at)
		}
		which := 2
		if one {
			which = 1
		}
		turns[which]++
		reading = append(reading, which)
	}
	if turns[1] < 12 || turns[2] < 12 {
		t.Errorf("the player hardly moved: %v", turns)
	}
	// Where the step plays only one of them, that one is always heard.
	for at := 0; at < 64; at++ {
		if p.Sounds(1, 1, at) || !p.Sounds(1, 2, at) {
			t.Fatalf("bar %d: the one staff left to the player should sound", at)
		}
	}
	if !p.Varies() {
		t.Error("a plan with a choice in it does not say it varies")
	}
	p.Shuffle++
	var again []int
	for at := 0; at < 64; at++ {
		which := 2
		if p.Sounds(0, 1, at) {
			which = 1
		}
		again = append(again, which)
	}
	if reflect.DeepEqual(reading, again) {
		t.Error("another reading of the plan made the same choices")
	}
}

func TestTidyingAPlanFitsItToTheScore(t *testing.T) {
	p := &PlayPlan{
		Steps: []PlayStep{
			{First: 3, Last: 1, Times: 500, Silent: []int{2, 2, 9, 0}},
			{First: 20, Last: 30},
		},
		OneOf: [][]int{{1, 2, 2}, {2, 3}, {0}},
	}
	p.Tidy(8, 4)
	want := []PlayStep{{First: 1, Last: 3, Times: PlayStepTimes, Silent: []int{0, 2}}}
	if !reflect.DeepEqual(p.Steps, want) {
		t.Errorf("steps %+v, want %+v", p.Steps, want)
	}
	// Staff 3 was taken by the first set, so the second has one staff left
	// and is no choice; neither is a set of one.
	if !reflect.DeepEqual(p.OneOf, [][]int{{1, 2}}) {
		t.Errorf("sets %v", p.OneOf)
	}
}

// Bars put in and taken out move what the plan points at with them.
func TestThePlanFollowsBarsPutInAndTakenOut(t *testing.T) {
	s := planned(2, 8)
	s.Plan = &PlayPlan{On: true, Steps: []PlayStep{
		{Name: "A", First: 0, Last: 3},
		{Name: "B", First: 4, Last: 5},
		{Name: "C", First: 6, Last: 7},
	}}
	ranges := func() [][2]int {
		var out [][2]int
		for _, st := range s.Plan.Steps {
			out = append(out, [2]int{st.First, st.Last})
		}
		return out
	}

	// Two bars after the second: inside A, which grows; B and C move.
	s.InsertMeasures(1, 2, -1)
	if got, want := ranges(), [][2]int{{0, 5}, {6, 7}, {8, 9}}; !reflect.DeepEqual(got, want) {
		t.Errorf("after putting bars in: %v, want %v", got, want)
	}
	// Bars into one staff only leave the score's own bars where they were.
	s.InsertMeasures(0, 1, 1)
	if got, want := ranges(), [][2]int{{0, 5}, {6, 7}, {8, 9}}; !reflect.DeepEqual(got, want) {
		t.Errorf("after bars into one staff: %v, want %v", got, want)
	}
	// The whole of B and the first bar of C go: B is dropped, C shrinks.
	s.RemoveMeasures(6, 3)
	if got, want := ranges(), [][2]int{{0, 5}, {6, 6}}; !reflect.DeepEqual(got, want) {
		t.Errorf("after taking bars out: %v, want %v", got, want)
	}
	if s.Plan.Steps[1].Name != "C" {
		t.Errorf("the step left is %q, want C", s.Plan.Steps[1].Name)
	}

	s.Plan.SplitBar(5)
	if got, want := ranges(), [][2]int{{0, 6}, {7, 7}}; !reflect.DeepEqual(got, want) {
		t.Errorf("after a bar was cut in two: %v, want %v", got, want)
	}
	s.Plan.JoinBars(5)
	if got, want := ranges(), [][2]int{{0, 5}, {6, 6}}; !reflect.DeepEqual(got, want) {
		t.Errorf("after two bars were joined: %v, want %v", got, want)
	}
}

// And staves put in, taken out and moved.
func TestThePlanFollowsStavesPutInTakenOutAndMoved(t *testing.T) {
	s := planned(4, 2)
	s.Plan = &PlayPlan{On: true,
		Steps: []PlayStep{{First: 0, Last: 1, Silent: []int{1}}},
		OneOf: [][]int{{2, 3}}}

	// A staff put in at the top.
	s.Parts = append([]*Part{{Clef: Treble}}, s.Parts...)
	ShiftStaffIndexes(s, 0, 1)
	if got := s.Plan.Steps[0].Silent; !reflect.DeepEqual(got, []int{2}) {
		t.Errorf("silent %v after a staff went in", got)
	}
	if got := s.Plan.OneOf; !reflect.DeepEqual(got, [][]int{{3, 4}}) {
		t.Errorf("sets %v after a staff went in", got)
	}

	// The last staff moved to the top: everything else moves down one.
	s.Plan.MoveStaff(4, 0)
	if got := s.Plan.Steps[0].Silent; !reflect.DeepEqual(got, []int{3}) {
		t.Errorf("silent %v after a staff moved", got)
	}
	if got := s.Plan.OneOf; !reflect.DeepEqual(got, [][]int{{0, 4}}) {
		t.Errorf("sets %v after a staff moved", got)
	}

	// The silent staff taken out: nothing is silent, and the set holds.
	s.Parts = append(s.Parts[:3], s.Parts[4:]...)
	ShiftStaffIndexes(s, 3, -1)
	if got := s.Plan.Steps[0].Silent; len(got) != 0 {
		t.Errorf("silent %v after the silent staff went", got)
	}
	if got := s.Plan.OneOf; !reflect.DeepEqual(got, [][]int{{0, 3}}) {
		t.Errorf("sets %v after a staff went", got)
	}
	// One of the player's two staves taken out: no choice is left.
	s.Parts = s.Parts[1:]
	ShiftStaffIndexes(s, 0, -1)
	if got := s.Plan.OneOf; len(got) != 0 {
		t.Errorf("sets %v after one of the two went", got)
	}
}

// A form called by its rehearsal marks: each mark heads the bars from it to
// the next, and a step that names one plays those.
func TestAStepPlaysFromARehearsalMark(t *testing.T) {
	s := planned(1, 10)
	s.SetMarker(2, "", true) // A: bars 3 and 4
	s.SetMarker(4, "", true) // B: bars 5 to 8
	s.SetMarker(8, "", true) // C: bars 9 and 10

	want := []MarkSection{{"A", 2, 3}, {"B", 4, 7}, {"C", 8, 9}}
	if got := s.MarkSections(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the marks head %+v, want %+v", got, want)
	}
	if _, ok := MarkNamed(s.MarkSections(), "b"); !ok {
		t.Error("a mark typed in the wrong case is not found")
	}

	// A, B, B, A, C.
	step := func(name string) PlayStep {
		sec, _ := MarkNamed(s.MarkSections(), name)
		return PlayStep{Mark: sec.Name, First: sec.First, Last: sec.Last}
	}
	s.Plan = &PlayPlan{On: true, Steps: []PlayStep{
		step("A"), step("B"), step("B"), step("A"), step("C")}}
	form := []int{2, 3, 4, 5, 6, 7, 4, 5, 6, 7, 2, 3, 8, 9}
	if got := barsOf(s.Performance()); !reflect.DeepEqual(got, form) {
		t.Fatalf("played %v, want %v", got, form)
	}

	// The next mark moved a bar later: B is a bar longer, and the step
	// that plays from it is too, with nobody having touched the plan.
	s.SetMarker(8, "", false)
	s.SetMarker(9, "", true)
	longer := []int{2, 3, 4, 5, 6, 7, 8, 4, 5, 6, 7, 8, 2, 3, 9}
	if got := barsOf(s.Performance()); !reflect.DeepEqual(got, longer) {
		t.Errorf("after the third mark moved, played %v, want %v", got, longer)
	}

	// A new mark put in at the very beginning renames every one after it:
	// what was A is B now. The plan goes on playing the music it played.
	s.SetMarker(0, "", true)
	if got := s.MarkSections()[1]; got.Name != "B" || got.First != 2 {
		t.Fatalf("the second mark is %+v, want B on the third bar", got)
	}
	if got := barsOf(s.Performance()); !reflect.DeepEqual(got, longer) {
		t.Errorf("after a mark went in before them, played %v, want %v", got, longer)
	}
	if _, _, name := s.StepBars(s.Plan.Steps[0]); name != "B" {
		t.Errorf("the first step's mark is now called %q, want B", name)
	}

	// Bars put in before it all: the marks move with their bars, and so
	// does what the steps play.
	s.InsertMeasures(-1, 2, -1)
	if first, last, _ := s.StepBars(s.Plan.Steps[0]); first != 4 || last != 5 {
		t.Errorf("after two bars went in at the front, the first step plays %d to %d, want 4 to 5", first, last)
	}

	// The marks taken away altogether: the bars the sections had.
	for i := 0; i < s.MeasureCount(); i++ {
		s.SetMarker(i, "", false)
	}
	if first, last, name := s.StepBars(s.Plan.Steps[1]); first != 6 || last != 10 || name != "" {
		t.Errorf("with no marks left, the second step plays %d to %d from %q", first, last, name)
	}
}

// A mark taken away for good leaves its steps the bars they had, and a
// plan that only names its marks is put on them.
func TestAStepWhoseMarkIsGoneKeepsItsBars(t *testing.T) {
	s := planned(1, 10)
	s.SetMarker(2, "", true) // A
	s.SetMarker(4, "", true) // B
	s.SetMarker(8, "", true) // C
	s.Plan = &PlayPlan{On: true, Steps: []PlayStep{{Mark: "A"}, {Mark: "b"}, {Mark: "C"}}}
	s.Plan.FindMarks(s.MarkSections())
	if got, want := barsOf(s.Performance()), []int{2, 3, 4, 5, 6, 7, 8, 9}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a plan of mark names played %v, want %v", got, want)
	}

	// A is taken off: what was B is called A now, and the step that played
	// from the old A does not start playing that instead.
	s.SetMarker(2, "", false)
	if got, want := barsOf(s.Performance()), []int{2, 3, 4, 5, 6, 7, 8, 9}; !reflect.DeepEqual(got, want) {
		t.Errorf("with the first mark gone, played %v, want %v", got, want)
	}
	if _, _, name := s.StepBars(s.Plan.Steps[0]); name != "" {
		t.Errorf("the first step still says it plays from %q", name)
	}
	if _, _, name := s.StepBars(s.Plan.Steps[1]); name != "A" {
		t.Errorf("the second step plays from %q, want A", name)
	}
}
