/*
 * playplan_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The playing plan, heard: what the playback makes of it, and the route
 * the editor reads and writes it by.
 */

package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// planScore is staves of whole notes, one to a bar, at 120: a bar lasts two
// seconds. Staff n plays the C of octave n+2, so a note says whose it is.
func planScore(staves, bars int) *model.Score {
	s := &model.Score{Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}}}
	for p := 0; p < staves; p++ {
		part := &model.Part{Clef: model.Treble, Time: model.TimeSignature{Beats: 4, BeatValue: 4}}
		for b := 0; b < bars; b++ {
			part.Measures = append(part.Measures, &model.Measure{
				Voices: []*model.Voice{{Elements: []model.Element{
					&model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: p + 2},
						Dur: model.Duration{Num: 1, Den: 1}},
				}}},
				RightBarline: model.BarSingle,
			})
		}
		s.Parts = append(s.Parts, part)
	}
	return s
}

// whoPlays is the staves heard in each bar of the performance, by when the
// bar starts.
func whoPlays(pb Playback) [][]int {
	out := make([][]int, len(pb.Measures))
	for _, e := range pb.Events {
		for k, m := range pb.Measures {
			if math.Abs(e.Start-m.Start) < 1e-6 {
				out[k] = append(out[k], e.Part)
			}
		}
	}
	for _, staves := range out {
		sort.Ints(staves)
	}
	return out
}

func TestPlaybackFollowsThePlan(t *testing.T) {
	s := planScore(3, 2)
	s.Plan = &model.PlayPlan{On: true, Steps: []model.PlayStep{
		{Name: "Melody", First: 0, Last: 1, Silent: []int{2}},
		{Name: "Solo", First: 0, Last: 0, Times: 2, Silent: []int{0, 1, 2}},
		{Name: "After", First: 1, Last: 1, Silent: []int{0}},
	}}
	pb := buildPlayback(s)

	var bars []int
	for _, m := range pb.Measures {
		bars = append(bars, m.Index)
	}
	if want := []int{0, 1, 0, 0, 1}; !reflect.DeepEqual(bars, want) {
		t.Fatalf("the bars played are %v, want %v", bars, want)
	}
	want := [][]int{{0, 1}, {0, 1}, nil, nil, {1, 2}}
	if got := whoPlays(pb); !reflect.DeepEqual(got, want) {
		t.Errorf("heard %v, want %v", got, want)
	}
	if pb.Duration != 10 {
		t.Errorf("it lasts %v seconds, want 10: the silent bars are still counted", pb.Duration)
	}
	// Which step each bar belongs to, and which of them nobody plays in:
	// what is playing says so, so that a silence is not taken for a fault.
	var steps []int
	for _, m := range pb.Measures {
		steps = append(steps, m.Step)
	}
	if want := []int{1, 1, 2, 2, 3}; !reflect.DeepEqual(steps, want) {
		t.Errorf("the bars are in steps %v, want %v", steps, want)
	}
	if len(pb.Steps) != 3 || pb.Steps[0].Tacet || !pb.Steps[1].Tacet || pb.Steps[2].Tacet ||
		pb.Steps[1].Name != "Solo" || !reflect.DeepEqual(pb.Steps[2].Silent, []int{0}) {
		t.Errorf("the steps are told as %+v", pb.Steps)
	}

	// Switched off, the plan is kept and the score is played as written.
	s.Plan.On = false
	pb = buildPlayback(s)
	if got := whoPlays(pb); !reflect.DeepEqual(got, [][]int{{0, 1, 2}, {0, 1, 2}}) {
		t.Errorf("with the plan off, heard %v", got)
	}
	if len(pb.Steps) != 0 || pb.Measures[0].Step != 0 {
		t.Error("a plan switched off is still reported as followed")
	}

	// And the music as it is written is what the harmony is read from,
	// whatever the plan says.
	s.Plan.On = true
	if got := whoPlays(writtenPlayback(s)); !reflect.DeepEqual(got, [][]int{{0, 1, 2}, {0, 1, 2}}) {
		t.Errorf("the written reading followed the plan: %v", got)
	}
}

// Two staves written for one player: one of them in every bar, never both.
func TestOnePlayersStavesAreHeardOneAtATime(t *testing.T) {
	s := planScore(3, 16)
	s.Plan = &model.PlayPlan{On: true,
		Steps: []model.PlayStep{{First: 0, Last: 15}},
		OneOf: [][]int{{1, 2}}}
	read := func() []int {
		var which []int
		for k, staves := range whoPlays(buildPlayback(s)) {
			if len(staves) != 2 || staves[0] != 0 {
				t.Fatalf("bar %d: heard staves %v, want the first and one of the other two", k, staves)
			}
			which = append(which, staves[1])
		}
		return which
	}
	first := read()
	seen := map[int]bool{}
	for _, w := range first {
		seen[w] = true
	}
	if !seen[1] || !seen[2] {
		t.Errorf("the player never moved: %v", first)
	}
	// The same reading until another is asked for: the sound and the
	// cursor are worked out separately and have to agree.
	if again := read(); !reflect.DeepEqual(first, again) {
		t.Errorf("two performances of one reading differ:\n%v\n%v", first, again)
	}
	s.Plan.Shuffle++
	if other := read(); reflect.DeepEqual(first, other) {
		t.Error("another reading made the same choices")
	}
}

// A note tied over from a bar its staff did not play is struck where the
// playing begins; one held into a bar its staff is silent in rings on.
func TestATieAcrossTheEdgeOfAStep(t *testing.T) {
	s := planScore(1, 2)
	whole := model.Duration{Num: 1, Den: 1}
	s.Parts[0].Measures[0].Voices[0].Elements = []model.Element{
		&model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 4}, Dur: whole, TieStart: true},
	}
	s.Parts[0].Measures[1].Voices[0].Elements = []model.Element{
		&model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 4}, Dur: whole, TieStop: true},
	}
	if evs := buildPlayback(s).Events; len(evs) != 1 || evs[0].Dur != 4 {
		t.Fatalf("the tie is not one note of two bars: %+v", evs)
	}

	s.Plan = &model.PlayPlan{On: true, Steps: []model.PlayStep{
		{First: 0, Last: 0, Silent: []int{0}},
		{First: 1, Last: 1},
	}}
	evs := buildPlayback(s).Events
	if len(evs) != 1 || evs[0].Start != 2 || evs[0].Dur != 2 {
		t.Errorf("coming in on the tied note: %+v, want one note from 2 for 2", evs)
	}

	s.Plan.Steps[0].Silent, s.Plan.Steps[1].Silent = nil, []int{0}
	evs = buildPlayback(s).Events
	if len(evs) != 1 || evs[0].Start != 0 || evs[0].Dur != 4 {
		t.Errorf("leaving on a held note: %+v, want it to ring for 4", evs)
	}
}

// A staff that is not played is not heard: neither its notes nor the chord
// symbols written over it.
func TestTheChordsOfASilentStaffAreNotPlayed(t *testing.T) {
	s := chordScore(
		[]*model.Measure{chordBar(false, [2]string{"C", ""}), chordBar(false)},
		[]*model.Measure{chordBar(false), chordBar(false)},
	)
	chordsAt := func() []float64 {
		times, _ := chordStrikes(t, s)
		return times
	}
	if got := chordsAt(); !reflect.DeepEqual(got, []float64{0, 2}) {
		t.Fatalf("with no plan the chord is struck at %v, want at each bar", got)
	}
	s.Plan = &model.PlayPlan{On: true, Steps: []model.PlayStep{
		{First: 0, Last: 1},
		{First: 0, Last: 1, Silent: []int{0}},
		{First: 1, Last: 1},
	}}
	// Heard in the first step, not in the second where its staff is
	// silent, and still the chord in force when the staff comes back.
	if got := chordsAt(); !reflect.DeepEqual(got, []float64{0, 2, 8}) {
		t.Errorf("the chord is struck at %v, want 0, 2 and 8", got)
	}
}

// The MIDI file is the performance, so it follows the plan too.
func TestTheMIDIFileFollowsThePlan(t *testing.T) {
	s := planScore(2, 2)
	plain := Song(s)
	s.Plan = &model.PlayPlan{On: true, Steps: []model.PlayStep{
		{First: 0, Last: 1, Times: 2, Silent: []int{1}},
	}}
	song := Song(s)
	if len(plain.Notes) != 4 || len(song.Notes) != 4 || len(song.Bars) != 4 {
		t.Fatalf("written: %d notes; planned: %d notes in %d bars",
			len(plain.Notes), len(song.Notes), len(song.Bars))
	}
	for _, n := range song.Notes {
		if n.Part != 0 {
			t.Errorf("the silent staff is in the file: %+v", n)
		}
	}
	var buf bytes.Buffer
	if err := MIDIFile(&buf, s); err != nil || buf.Len() == 0 {
		t.Errorf("the file was not written: %v", err)
	}
}

func planOf(t *testing.T, h *harness) planInfo {
	t.Helper()
	var out planInfo
	if err := json.Unmarshal([]byte(h.get("/api/plan")), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestThePlanIsReadAndWrittenWhole(t *testing.T) {
	h := newHarness(t)
	h.app.score = planScore(3, 4)

	if got := planOf(t, h); got.Exists || len(got.Steps) != 0 || got.Bars != 4 || got.Staves != 3 {
		t.Fatalf("a score with no plan answers %+v", got)
	}
	if strings.Contains(h.get("/api/info"), `"plan"`) {
		t.Error("the score's details name a plan it does not have")
	}

	h.postBody("/api/plan", `{"on": true,
		"steps": [
			{"name": " Melody ", "first": 0, "last": 3, "times": 1, "silent": [2]},
			{"name": "Vamp", "first": 2, "last": 3, "times": 3, "silent": []}
		],
		"oneOf": [[1, 2]]}`)
	got := planOf(t, h)
	if !got.Exists || !got.On || !got.Varies || got.Played != 4+6 {
		t.Errorf("after writing it: %+v", got)
	}
	want := []planStepInfo{
		{Name: "Melody", First: 0, Last: 3, Times: 1, Silent: []int{2}},
		{Name: "Vamp", First: 2, Last: 3, Times: 3, Silent: []int{}},
	}
	if !reflect.DeepEqual(got.Steps, want) || !reflect.DeepEqual(got.OneOf, [][]int{{1, 2}}) {
		t.Errorf("came back as %+v, sets %v", got.Steps, got.OneOf)
	}
	if !h.app.unsaved {
		t.Error("making a plan did not leave the score with something to save")
	}
	if !strings.Contains(h.get("/api/info"), `"plan":{"on":true,"steps":2,"varies":true}`) {
		t.Errorf("the score's details do not say so: %s", h.get("/api/info"))
	}

	// The switch on its own, which is the tick in the menu.
	h.post("/api/plan?on=0")
	if got := planOf(t, h); !got.Exists || got.On || len(got.Steps) != 2 {
		t.Errorf("switched off: %+v", got)
	}
	if n := len(buildPlayback(h.app.score).Measures); n != 4 {
		t.Errorf("switched off, %d bars are played", n)
	}
	h.post("/api/plan?on=1")
	if n := len(buildPlayback(h.app.score).Measures); n != 10 {
		t.Errorf("switched on, %d bars are played", n)
	}

	// Another reading is not an edit: nothing to undo, nothing to save.
	h.app.unsaved = false
	was := h.app.score.Plan.Shuffle
	h.post("/api/plan/shuffle")
	if h.app.score.Plan.Shuffle == was || h.app.unsaved {
		t.Errorf("shuffle %d → %d, unsaved %v", was, h.app.score.Plan.Shuffle, h.app.unsaved)
	}

	// Taking it back is one step, and so is removing it.
	h.post("/api/undo")
	if got := planOf(t, h); got.On {
		t.Errorf("undo did not switch it back off: %+v", got)
	}
	h.postBody("/api/plan", `{"steps": []}`)
	if got := planOf(t, h); got.Exists || h.app.score.Plan != nil {
		t.Errorf("removed: %+v", got)
	}
	h.post("/api/undo")
	if got := planOf(t, h); !got.Exists || len(got.Steps) != 2 {
		t.Errorf("undo did not bring the plan back: %+v", got)
	}
}

func TestAPlanThatCannotBeFollowedIsRefusedInWords(t *testing.T) {
	h := newHarness(t)
	h.app.score = planScore(2, 4)
	for body, want := range map[string]string{
		`{"steps": [{"first": 0, "last": 4}]}`:                            "step 1 plays bars 1 to 5, and the score has bars 1 to 4",
		`{"steps": [{"first": 0, "last": 1}, {"first": 3, "last": 2}]}`:   "step 2 ends at bar 3, before it begins at bar 4",
		`{"steps": [{"first": 0, "last": 1, "times": 300}]}`:              "step 1 is played 300 times",
		`{"steps": [{"first": 0, "last": 1, "silent": [5]}]}`:             "step 1: there is no staff 6",
		`{"steps": [{"first": 0, "last": 1}], "oneOf": [[0, 1], [1, 0]]}`: "staff 2 is in two sets",
		`not a plan`: "could not be read",
	} {
		if got := h.postBodyFails("/api/plan", body); !strings.Contains(got, want) {
			t.Errorf("%s\n  refused with %q, want it to say %q", body, got, want)
		}
	}
	if h.app.score.Plan != nil {
		t.Error("a refused plan was kept")
	}
	if got := h.postFails("/api/plan?on=1"); !strings.Contains(got, "no playing plan") {
		t.Errorf("switching on a plan that is not there: %q", got)
	}
}

// Editing the score moves the plan with it, through the editor's own
// routes.
func TestThePlanFollowsTheEditing(t *testing.T) {
	h := newHarness(t)
	h.app.score = planScore(3, 4)
	h.postBody("/api/plan", `{"on": true,
		"steps": [{"first": 0, "last": 1, "silent": [2]}, {"first": 2, "last": 3, "silent": [0]}],
		"oneOf": [[1, 2]]}`)

	h.post("/api/insertmeasure?measure=1&count=1")
	h.post("/api/movestaff?part=2&to=0")
	got := planOf(t, h)
	want := []planStepInfo{
		{First: 0, Last: 1, Times: 1, Silent: []int{0}},
		{First: 3, Last: 4, Times: 1, Silent: []int{1}},
	}
	if !reflect.DeepEqual(got.Steps, want) || !reflect.DeepEqual(got.OneOf, [][]int{{0, 2}}) {
		t.Errorf("after a bar went in and a staff moved: %+v, sets %v", got.Steps, got.OneOf)
	}

	h.post("/api/removestaff?part=0")
	got = planOf(t, h)
	if len(got.OneOf) != 0 || len(got.Steps[0].Silent) != 0 ||
		!reflect.DeepEqual(got.Steps[1].Silent, []int{0}) {
		t.Errorf("after the staff went: %+v, sets %v", got.Steps, got.OneOf)
	}
}

// A form called by its rehearsal marks: A, B, B, A, C.
func TestAPlanIsSaidByRehearsalMarks(t *testing.T) {
	h := newHarness(t)
	h.app.score = planScore(2, 10)
	for _, bar := range []int{2, 4, 8} {
		h.post(fmt.Sprintf("/api/marker?measure=%d&auto=1", bar))
	}
	if got := planOf(t, h).Marks; !reflect.DeepEqual(got, []planMarkInfo{
		{Name: "A", First: 2, Last: 3}, {Name: "B", First: 4, Last: 7}, {Name: "C", First: 8, Last: 9},
	}) {
		t.Fatalf("the marks are told as %+v", got)
	}

	// The marks are enough: the bars are worked out, whatever is sent,
	// and a letter typed small is the letter.
	h.postBody("/api/plan", `{"on": true, "steps": [
		{"mark": "A"}, {"mark": "b", "silent": [1]}, {"mark": "B", "first": 0, "last": 9},
		{"mark": "A"}, {"mark": "C"}]}`)
	got := planOf(t, h)
	want := []planStepInfo{
		{Mark: "A", First: 2, Last: 3, Times: 1, Silent: []int{}},
		{Mark: "B", First: 4, Last: 7, Times: 1, Silent: []int{1}},
		{Mark: "B", First: 4, Last: 7, Times: 1, Silent: []int{}},
		{Mark: "A", First: 2, Last: 3, Times: 1, Silent: []int{}},
		{Mark: "C", First: 8, Last: 9, Times: 1, Silent: []int{}},
	}
	if !reflect.DeepEqual(got.Steps, want) {
		t.Fatalf("the plan is told as %+v, want %+v", got.Steps, want)
	}
	if got.Played != 14 {
		t.Errorf("A B B A C is %d bars, want 14", got.Played)
	}
	pb := buildPlayback(h.app.score)
	var bars []int
	for _, m := range pb.Measures {
		bars = append(bars, m.Index)
	}
	if form := []int{2, 3, 4, 5, 6, 7, 4, 5, 6, 7, 2, 3, 8, 9}; !reflect.DeepEqual(bars, form) {
		t.Errorf("played bars %v, want %v", bars, form)
	}
	// A step with no name of its own goes by its mark.
	if len(pb.Steps) != 5 || pb.Steps[1].Name != "B" || pb.Steps[4].Name != "C" {
		t.Errorf("the steps are called %+v", pb.Steps)
	}

	// The third mark goes a bar later, through the editor: B is a bar
	// longer and C a bar shorter, with the plan untouched.
	h.post("/api/marker?measure=8")
	h.post("/api/marker?measure=9&auto=1")
	if got := planOf(t, h); got.Played != 15 || got.Steps[4].First != 9 || got.Steps[4].Mark != "C" ||
		got.Steps[1].Last != 8 {
		t.Errorf("after the mark moved: %d bars, %+v", got.Played, got.Steps)
	}

	// A mark the score does not have is refused, with the ones it has.
	msg := h.postBodyFails("/api/plan", `{"steps": [{"mark": "A"}, {"mark": "Z"}]}`)
	if !strings.Contains(msg, `step 2 plays from rehearsal mark "Z"`) || !strings.Contains(msg, "A, B") {
		t.Errorf("a mark that is not there was refused with %q", msg)
	}
}
