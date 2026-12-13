/*
 * endingtimes_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * An ending for any times through: 1. 3. 5. over one bracket and 2. 4. over
 * the next, over the bars picked up.
 */

package app

import (
	"slices"
	"testing"
)

func TestAnEndingForTheOddTimesThrough(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 16; i++ {
		h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	}
	h.post("/api/ending?measure=1&to=2&numbers=5,1,3,3,0")
	h.app.mu.RLock()
	defer h.app.mu.RUnlock()
	ms := h.app.score.Parts[0].Measures
	e1, e2 := ms[1].Ending, ms[2].Ending
	if e1 == nil || e2 == nil {
		t.Fatalf("the bracket is not over bars 2 and 3: %+v %+v", e1, e2)
	}
	if !slices.Equal(e1.Numbers, []int{1, 3, 5}) || !e1.Start || e1.Stop || !e2.Stop {
		t.Errorf("the bracket is %+v then %+v, want 1. 3. 5. from bar 2 to bar 3", e1, e2)
	}
	if got := e1.Label(); got != "1. 3. 5." {
		t.Errorf("it reads %q", got)
	}
}

// An ending taken off the first bar of a bracket takes the whole bracket:
// the end of one left on its own was heard and not seen.
func TestTakingAwayPartOfABracketTakesItAll(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 20; i++ {
		h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	}
	h.post("/api/ending?measure=1&to=3&numbers=2")
	h.post("/api/ending?measure=1&ending=none")
	h.post("/api/ending?measure=4&numbers=1")
	h.app.mu.RLock()
	defer h.app.mu.RUnlock()
	for i, m := range h.app.score.Parts[0].Measures[:4] {
		if m.Ending != nil {
			t.Errorf("bar %d still has %+v", i+1, *m.Ending)
		}
	}
	if e := h.app.score.Parts[0].Measures[4].Ending; e == nil || !e.Start || !e.Stop {
		t.Errorf("bar 5's bracket is %+v", e)
	}
}

// |: 1 [1. 2 :][2. 3 D.C.] — the second time through takes the second
// ending, and its D.C. goes back to the beginning.
func TestAnEndingThatGoesBackToTheStart(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 16; i++ {
		h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	}
	h.post("/api/ending?measure=1&numbers=1")
	h.post("/api/barline?part=0&measure=1&style=repeat-end")
	h.post("/api/ending?measure=2&numbers=2")
	h.post("/api/jump?measure=2&jump=dc")
	h.app.mu.RLock()
	got := h.app.score.PlayOrder()
	h.app.mu.RUnlock()
	// 1 2, 1 3 and back: 1, then on past the endings to 4.
	want := []int{0, 1, 0, 2, 0, 2, 3}
	if !slices.Equal(got, want) {
		t.Errorf("played %v, want %v", got, want)
	}
}
