/*
 * playplan.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/stricaud/gscore/internal/model"
)

/*
 * The playing plan, as the editor reads and writes it.
 *
 * What a plan is and why it is data is in model/playplan.go. Here it is
 * read whole and written whole: the window that edits it shows every step
 * at once, and a plan half changed — a step moved and the staves it
 * silenced not yet — is not a state worth being able to reach. One write
 * is also one thing to undo.
 */

// planStepInfo is one step, bars and staves counted from nought as they
// are everywhere else the editor names them.
type planStepInfo struct {
	Name  string `json:"name"`
	First int    `json:"first"`
	Last  int    `json:"last"`
	Times int    `json:"times"`
	// Mark is the rehearsal mark the step plays from, where it plays
	// from one: first and last are then its section, as the marks stand.
	Mark string `json:"mark"`
	// Repeats is whether the repeat signs and endings written in those
	// bars are followed; without it they are played straight through.
	Repeats bool  `json:"repeats"`
	Silent  []int `json:"silent"`
}

// planInfo is a score's playing plan.
type planInfo struct {
	// Exists is whether the score has a plan at all, on or off.
	Exists bool           `json:"exists"`
	On     bool           `json:"on"`
	Steps  []planStepInfo `json:"steps"`
	OneOf  [][]int        `json:"oneOf"`
	// Bars and Staves are how much score there is to plan over.
	Bars   int `json:"bars"`
	Staves int `json:"staves"`
	// Varies says two playings can differ: some step leaves a player a
	// choice of staves.
	Varies bool `json:"varies"`
	// Played is how many bars the performance comes to, repeats and all,
	// and Seconds how long it lasts at the score's tempos.
	Played  int     `json:"played"`
	Seconds float64 `json:"seconds"`
	// HasRepeats says a repeat, an ending or a D.C. is written somewhere
	// in the score, so that whether a step follows them is a question.
	HasRepeats bool `json:"hasRepeats"`
	// Marks are the rehearsal marks and the bars each heads, for a plan
	// said the way a form is called: A, B, B, A, C.
	Marks []planMarkInfo `json:"marks"`
}

// planMarkInfo is a rehearsal mark and the bars from it to the next.
type planMarkInfo struct {
	Name  string `json:"name"`
	First int    `json:"first"`
	Last  int    `json:"last"`
}

func planAnswer(s *model.Score) planInfo {
	out := planInfo{
		Steps: []planStepInfo{}, OneOf: [][]int{},
		Bars: s.MeasureCount(), Staves: len(s.Parts),
		HasRepeats: s.HasRepeats(),
		Marks:      []planMarkInfo{},
	}
	for _, sec := range s.MarkSections() {
		out.Marks = append(out.Marks, planMarkInfo{Name: sec.Name, First: sec.First, Last: sec.Last})
	}
	// How long it comes to, from the bars alone: the same timeline the
	// playback lays its notes on, without writing out the notes.
	played := s.Performance()
	order := make([]int, len(played))
	for k, pb := range played {
		order[k] = pb.Bar
	}
	out.Played = len(order)
	_, out.Seconds = measureTimeline(s, s.Tempos(), order)
	out.Seconds = math.Round(out.Seconds*10) / 10
	p := s.Plan
	if p.Empty() {
		return out
	}
	out.Exists, out.On = true, p.On
	out.Varies = p.On && p.Varies()
	for _, st := range p.Steps {
		silent := append([]int{}, st.Silent...)
		// Where the step plays from a mark, the bars its section has now
		// and what the mark is called now.
		first, last, mark := s.StepBars(st)
		out.Steps = append(out.Steps, planStepInfo{
			Name: st.Name, First: first, Last: last, Times: st.Count(),
			Mark: mark, Repeats: st.Repeats, Silent: silent,
		})
	}
	for _, set := range p.OneOf {
		out.OneOf = append(out.OneOf, append([]int{}, set...))
	}
	return out
}

// planBrief is the little the rest of the window needs to know about the
// plan: enough to tick a menu entry and to know whether pressing Play
// should ask for a new reading of it.
type planBrief struct {
	On     bool `json:"on"`
	Steps  int  `json:"steps"`
	Varies bool `json:"varies,omitempty"`
}

func planBriefOf(s *model.Score) *planBrief {
	p := s.Plan
	if p.Empty() {
		return nil
	}
	return &planBrief{On: p.On, Steps: len(p.Steps), Varies: p.On && p.Varies()}
}

// handlePlan reads the playing plan, or replaces it.
//
//	GET  /api/plan                     the plan
//	POST /api/plan  {on, steps, oneOf} replaces it; no steps removes it
//	POST /api/plan?on=1|0              switches it on or off, and nothing else
func (a *App) handlePlan(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.mu.RLock()
		out := planAnswer(a.score)
		a.mu.RUnlock()
		writeJSON(w, out)
		return
	case http.MethodPost:
	default:
		http.Error(w, "GET or POST required", http.StatusMethodNotAllowed)
		return
	}

	// The switch on its own: what the menu's tick does.
	if v := r.URL.Query().Get("on"); v != "" {
		a.lock()
		defer a.mu.Unlock()
		if a.score.Plan.Empty() {
			http.Error(w, "this score has no playing plan to switch on — "+
				"make one first", http.StatusBadRequest)
			return
		}
		a.score.Plan.On = v == "1"
		writeJSON(w, planAnswer(a.score))
		return
	}

	var in struct {
		On    bool           `json:"on"`
		Steps []planStepInfo `json:"steps"`
		OneOf [][]int        `json:"oneOf"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "the plan could not be read: "+err.Error(), http.StatusBadRequest)
		return
	}

	a.lock()
	defer a.mu.Unlock()

	if len(in.Steps) == 0 {
		a.score.Plan = nil
		writeJSON(w, planAnswer(a.score))
		return
	}
	plan, err := readPlan(a.score, in.On, in.Steps, in.OneOf)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if old := a.score.Plan; old != nil {
		plan.Shuffle = old.Shuffle
	}
	a.score.Plan = plan
	writeJSON(w, planAnswer(a.score))
}

// readPlan makes a plan from what was sent, or says in words what is wrong
// with it. Steps are named by their number, counted from one, and so are
// bars, because the message is read by a person.
func readPlan(s *model.Score, on bool, steps []planStepInfo, oneOf [][]int) (*model.PlayPlan, error) {
	bars, staves := s.MeasureCount(), len(s.Parts)
	if len(steps) > model.PlaySteps {
		return nil, fmt.Errorf("a plan holds at most %d steps", model.PlaySteps)
	}
	staff := func(i int) error {
		if i < 0 || i >= staves {
			return fmt.Errorf("there is no staff %d — the score has %d", i+1, staves)
		}
		return nil
	}
	plan := &model.PlayPlan{On: on}
	sections := s.MarkSections()
	for i, st := range steps {
		n := i + 1
		// A step said by its rehearsal mark is that mark's bars.
		if mark := strings.TrimSpace(st.Mark); mark != "" {
			// Two movements may each have a B: the one on the bar the
			// step names is then the one meant.
			sec, ok := model.MarkNamed(sections, mark)
			for _, at := range sections {
				if at.First == st.First && strings.EqualFold(at.Name, mark) {
					sec, ok = at, true
				}
			}
			if !ok {
				return nil, fmt.Errorf("step %d plays from rehearsal mark %q, and %s",
					n, mark, marksSaid(sections))
			}
			st.Mark, st.First, st.Last = sec.Name, sec.First, sec.Last
		}
		if st.First < 0 || st.Last >= bars {
			return nil, fmt.Errorf("step %d plays bars %d to %d, and the score has bars 1 to %d",
				n, st.First+1, st.Last+1, bars)
		}
		if st.First > st.Last {
			return nil, fmt.Errorf("step %d ends at bar %d, before it begins at bar %d",
				n, st.Last+1, st.First+1)
		}
		if st.Times < 0 || st.Times > model.PlayStepTimes {
			return nil, fmt.Errorf("step %d is played %d times — 1 to %d is what a step can be",
				n, st.Times, model.PlayStepTimes)
		}
		for _, i := range st.Silent {
			if err := staff(i); err != nil {
				return nil, fmt.Errorf("step %d: %w", n, err)
			}
		}
		plan.Steps = append(plan.Steps, model.PlayStep{
			Name: strings.TrimSpace(st.Name), First: st.First, Last: st.Last,
			Times: st.Times, Mark: st.Mark, Repeats: st.Repeats,
			Silent: append([]int(nil), st.Silent...),
		})
	}
	taken := map[int]bool{}
	for _, set := range oneOf {
		for _, i := range set {
			if err := staff(i); err != nil {
				return nil, err
			}
			if taken[i] {
				return nil, fmt.Errorf("staff %d is in two sets of alternatives — "+
					"a staff belongs to one player", i+1)
			}
		}
		for _, i := range set {
			taken[i] = true
		}
		plan.OneOf = append(plan.OneOf, append([]int(nil), set...))
	}
	plan.Tidy(bars, staves)
	return plan, nil
}

// marksSaid is the rehearsal marks a score has, as the end of a sentence
// that began with one it has not.
func marksSaid(sections []model.MarkSection) string {
	if len(sections) == 0 {
		return "the score has no rehearsal marks"
	}
	var names []string
	for _, sec := range sections {
		names = append(names, sec.Name)
	}
	return "the score has " + strings.Join(names, ", ")
}

// handlePlanTry answers what a plan would come to without keeping it: how
// many bars, how long, and whether it is one that can be kept at all.
//
// The window that edits the plan asks as it is changed, so that "four
// steps, sixty bars, two minutes forty" is under the table while the table
// is still being filled in — a step typed as bars 1 to 21 instead of 1 to
// 12 is seen there, not heard ten minutes later. Nothing is changed, so it
// is a route of its own: one under /api/plan would be an edit to undo.
func (a *App) handlePlanTry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		On    bool           `json:"on"`
		Steps []planStepInfo `json:"steps"`
		OneOf [][]int        `json:"oneOf"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "the plan could not be read: "+err.Error(), http.StatusBadRequest)
		return
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	plan, err := readPlan(a.score, true, in.Steps, in.OneOf)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// The score with this plan in place of its own: a copy of the score's
	// own record and not of its music, which is only read.
	as := *a.score
	as.Plan = plan
	writeJSON(w, planAnswer(&as))
}

// handlePlanShuffle asks for another reading of the plan's free choices:
// which of a player's alternative staves is heard in which bar.
//
// Pressing Play asks for it, so that one playing is not the next. It is
// not an edit — nothing written changes, there is nothing to undo and the
// score is no more unsaved than it was — which is why it is a route of its
// own and not one more thing POST /api/plan does.
func (a *App) handlePlanShuffle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.score.Plan != nil {
		a.score.Plan.Shuffle++
	}
	writeJSON(w, map[string]any{"status": "ok"})
}
