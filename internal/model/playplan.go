/*
 * playplan.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package model

import (
	"sort"
	"strings"
)

// How a piece is performed, where that is more than reading it through.
//
// A chart is not always played as it lies. The melody is read through, then
// the band drops out for a drum solo, then the same bars come round with a
// staff that was silent until now and without the horns; two staves are
// written for one bass player, who moves between them as they please. None
// of that is in the notes. It is written over the first system in words, and
// a program that plays every staff of every bar once has not played the
// piece.
//
// A playing plan says it in a form the playback can follow: steps, each a
// stretch of bars, how many times it is played and which staves are silent
// through it; and the sets of staves that are one player's alternatives.
// It is data and not a program, so a score somebody sends can do nothing
// but play, and so a bar put in or a staff taken out can move what the plan
// points at along with the music.

// PlayPlan is how a score is performed.
type PlayPlan struct {
	// On is whether playback follows the plan. Kept apart from whether
	// there is one, so that the piece can be heard as written without the
	// plan having to be thrown away and made again.
	On bool

	// Steps are played in order, one after another.
	Steps []PlayStep

	// OneOf are the sets of staves one player moves freely between. Where
	// more than one staff of a set plays in a step, one of them sounds at a
	// time, chosen afresh at every bar. A staff is in at most one set.
	OneOf [][]int

	// Shuffle is which reading of the free choices this is. Not in the
	// file: it is changed when somebody presses Play, so that one playing
	// is not the next, and it is the same for everything made from the
	// score in between — the notes heard and the cursor that follows them
	// are worked out separately and have to agree.
	Shuffle uint64 `json:"-"`
}

// PlayStep is one stretch of a performance.
type PlayStep struct {
	// Name is what the step is called — "Melody", "Drum solo" — and is for
	// the person reading the plan.
	Name string

	// First and Last are the bars it plays, as indices into the score,
	// inclusive.
	First, Last int

	// Mark is the rehearsal mark the step plays from, where it is said
	// that way: "B" is the bars from letter B to the bar before the next
	// mark, which is how a form is called — A, B, B, A, C. First is then
	// the bar the mark stands on and Last where its section ended when the
	// marks were last touched; what is played is worked out again each
	// time from where the marks are now. See Score.StepBars.
	Mark string

	// Repeats is whether the repeat signs, endings and D.C.s written inside
	// those bars are followed. Without it the bars are played straight
	// through, one after another, which is what a plan usually wants: the
	// plan is the road map, and a chart whose whole form stands between
	// repeat signs could otherwise never be asked for just once.
	Repeats bool

	// Times is how many times the stretch is played. Nought is once.
	Times int

	// Silent are the staves that do not play in this step. The ones that
	// are silent and not the ones that sound, so that a staff added to the
	// score later is heard until somebody says otherwise.
	Silent []int
}

// The most times one step is played, and the most steps a plan holds.
// Neither is a musical limit; both stop a plan typed wrongly from asking
// for an hour of music.
const (
	PlayStepTimes = 99
	PlaySteps     = 200
)

// Clone returns a copy that shares nothing with the original.
func (p *PlayPlan) Clone() *PlayPlan {
	if p == nil {
		return nil
	}
	out := *p
	out.Steps = nil
	for _, st := range p.Steps {
		st.Silent = append([]int(nil), st.Silent...)
		out.Steps = append(out.Steps, st)
	}
	out.OneOf = nil
	for _, set := range p.OneOf {
		out.OneOf = append(out.OneOf, append([]int(nil), set...))
	}
	return &out
}

// Plays reports whether a staff is played in this step.
func (st PlayStep) Plays(staff int) bool {
	for _, s := range st.Silent {
		if s == staff {
			return false
		}
	}
	return true
}

// Count is how many times the step is played.
func (st PlayStep) Count() int {
	if st.Times < 1 {
		return 1
	}
	return st.Times
}

// Tidy makes a plan fit the score it belongs to: bars that exist, staves
// that exist, each named once.
//
// A step with no bars left is dropped. So is a set with fewer than two
// staves, because one staff is not a choice. What is left is what the
// playback can follow without looking over its shoulder.
func (p *PlayPlan) Tidy(bars, staves int) {
	if p == nil {
		return
	}
	var steps []PlayStep
	for _, st := range p.Steps {
		if st.First > st.Last {
			st.First, st.Last = st.Last, st.First
		}
		if st.First < 0 {
			st.First = 0
		}
		if st.Last > bars-1 {
			st.Last = bars - 1
		}
		if st.First > st.Last {
			continue
		}
		if st.Times < 1 {
			st.Times = 1
		}
		if st.Times > PlayStepTimes {
			st.Times = PlayStepTimes
		}
		st.Silent = staffSet(st.Silent, staves, nil)
		steps = append(steps, st)
		if len(steps) == PlaySteps {
			break
		}
	}
	p.Steps = steps

	taken := map[int]bool{}
	var sets [][]int
	for _, set := range p.OneOf {
		set = staffSet(set, staves, taken)
		if len(set) < 2 {
			continue
		}
		for _, s := range set {
			taken[s] = true
		}
		sets = append(sets, set)
	}
	p.OneOf = sets
}

// staffSet is a list of staves in order, each once, none that the score
// does not have and none already taken.
func staffSet(in []int, staves int, taken map[int]bool) []int {
	seen := map[int]bool{}
	var out []int
	for _, s := range in {
		if s < 0 || s >= staves || seen[s] || taken[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Ints(out)
	return out
}

// Empty reports whether there is nothing in the plan to follow.
func (p *PlayPlan) Empty() bool {
	return p == nil || len(p.Steps) == 0
}

// Varies reports whether two playings of the plan can differ: whether any
// step leaves a player a choice of staves.
func (p *PlayPlan) Varies() bool {
	if p.Empty() {
		return false
	}
	for _, st := range p.Steps {
		for _, set := range p.OneOf {
			n := 0
			for _, s := range set {
				if st.Plays(s) {
					n++
				}
			}
			if n > 1 {
				return true
			}
		}
	}
	return false
}

// Sounds reports whether a staff sounds in a step, at the at-th bar of the
// performance.
//
// A staff the step silences does not. A staff that is one of a player's
// alternatives sounds when it is the one chosen for this bar, from those
// of its set the step plays; the choice is the same however often it is
// asked, for one value of Shuffle.
func (p *PlayPlan) Sounds(step, staff, at int) bool {
	if p == nil || step < 0 || step >= len(p.Steps) {
		return true
	}
	st := p.Steps[step]
	if !st.Plays(staff) {
		return false
	}
	for g, set := range p.OneOf {
		in := false
		var offered []int
		for _, s := range set {
			if s == staff {
				in = true
			}
			if st.Plays(s) {
				offered = append(offered, s)
			}
		}
		if !in {
			continue
		}
		if len(offered) < 2 {
			return true
		}
		return offered[p.pick(at, g, len(offered))] == staff
	}
	return true
}

// pick chooses one of n for a bar of the performance and a set.
//
// A mixing of the three numbers rather than a generator that is stepped,
// because the question is asked staff by staff and in no particular order,
// and every asking has to get the same answer.
func (p *PlayPlan) pick(at, set, n int) int {
	x := p.Shuffle*0x9E3779B97F4A7C15 + uint64(at+1)*0xBF58476D1CE4E5B9 +
		uint64(set+1)*0x94D049BB133111EB
	x ^= x >> 30
	x *= 0xBF58476D1CE4E5B9
	x ^= x >> 27
	x *= 0x94D049BB133111EB
	x ^= x >> 31
	return int(x % uint64(n))
}

// HasRepeats reports whether the score is read in any order but straight
// through: whether a repeat, an ending or a D.C. is written anywhere in
// it. A plan over a score with none has nothing to ask about them.
func (s *Score) HasRepeats() bool {
	order := s.PlayOrder()
	if len(order) != s.MeasureCount() {
		return true
	}
	for i, b := range order {
		if b != i {
			return true
		}
	}
	return false
}

// PlanInForce is the plan the playback follows, or nil where the score is
// played as written: where it has no plan, or the plan is switched off.
func (s *Score) PlanInForce() *PlayPlan {
	if s == nil || s.Plan == nil || !s.Plan.On || s.Plan.Empty() {
		return nil
	}
	return s.Plan
}

// MarkSection is the music a rehearsal mark heads: from the bar it stands
// on to the bar before the next mark, or to the end of its movement.
type MarkSection struct {
	Name        string
	First, Last int
}

// MarkSections is the sections the rehearsal marks divide the score into,
// in the order they are written. The bars before the first mark belong to
// none of them.
func (s *Score) MarkSections() []MarkSection {
	marks := s.RehearsalMarks(nil)
	if len(marks) == 0 {
		return nil
	}
	bars := make([]int, 0, len(marks))
	for at := range marks {
		bars = append(bars, at)
	}
	sort.Ints(bars)
	movements := s.Sections()
	var out []MarkSection
	for i, at := range bars {
		last := s.MeasureCount() - 1
		// A mark does not reach into the next movement.
		for _, mv := range movements {
			if at >= mv.First && at <= mv.Last {
				last = mv.Last
				break
			}
		}
		if i+1 < len(bars) && bars[i+1]-1 < last {
			last = bars[i+1] - 1
		}
		out = append(out, MarkSection{Name: marks[at], First: at, Last: last})
	}
	return out
}

// StepBars is the bars a step plays, and the mark it plays from where it
// plays from one.
//
// A step that names a mark follows the music and not the letter. The mark
// standing on the bar the step is kept at is the one meant, whatever it is
// called now: putting a new mark in earlier in the piece turns every later
// B into a C, and the plan should go on playing what it played. Where no
// mark stands there any more, the bars the section had when it did.
func (s *Score) StepBars(st PlayStep) (first, last int, mark string) {
	if st.Mark != "" {
		return stepBarsIn(s.MarkSections(), st)
	}
	return st.First, st.Last, ""
}

func stepBarsIn(sections []MarkSection, st PlayStep) (first, last int, mark string) {
	if st.Mark != "" {
		if sec, ok := sectionAt(sections, st.First); ok {
			return sec.First, sec.Last, sec.Name
		}
	}
	return st.First, st.Last, ""
}

func sectionAt(sections []MarkSection, bar int) (MarkSection, bool) {
	for _, sec := range sections {
		if sec.First == bar {
			return sec, true
		}
	}
	return MarkSection{}, false
}

// followMarks keeps the steps that play from a rehearsal mark on their
// marks, after one was put on a bar or taken off it.
//
// A step whose mark still stands takes its section as it is now, and its
// name. One whose mark is gone keeps the bars it had — unless the mark
// just put down goes by its name, which is its own mark, moved: taking a
// mark off one bar and putting it on the next is how a mark is moved.
func (p *PlayPlan) followMarks(sections []MarkSection, at int) {
	if p == nil {
		return
	}
	for i := range p.Steps {
		st := &p.Steps[i]
		if st.Mark == "" {
			continue
		}
		sec, ok := sectionAt(sections, st.First)
		if !ok {
			sec, ok = sectionAt(sections, at)
			if !ok || !strings.EqualFold(sec.Name, st.Mark) {
				continue
			}
		}
		st.First, st.Last, st.Mark = sec.First, sec.Last, sec.Name
	}
}

// FindMarks puts the steps that name a rehearsal mark on the bar that mark
// stands on, where they are not on one: a plan written by hand, or read
// from a file, may say "B" and nothing of where B is.
func (p *PlayPlan) FindMarks(sections []MarkSection) {
	if p == nil {
		return
	}
	for i := range p.Steps {
		st := &p.Steps[i]
		if st.Mark == "" {
			continue
		}
		if _, ok := sectionAt(sections, st.First); ok {
			continue
		}
		if sec, ok := MarkNamed(sections, st.Mark); ok {
			st.First, st.Last, st.Mark = sec.First, sec.Last, sec.Name
		}
	}
}

// MarkNamed finds a section by what its mark is called: exactly, or else
// whatever the case, since "a-b-b-a" typed in a hurry means A, B, B, A.
func MarkNamed(sections []MarkSection, name string) (MarkSection, bool) {
	name = strings.TrimSpace(name)
	for _, sec := range sections {
		if sec.Name == name {
			return sec, true
		}
	}
	for _, sec := range sections {
		if strings.EqualFold(sec.Name, name) {
			return sec, true
		}
	}
	return MarkSection{}, false
}

// PlayedBar is one bar of a performance.
type PlayedBar struct {
	// Bar is the bar played, as an index into the score.
	Bar int
	// Step is the step of the plan it is played in, or -1 where the score
	// is played as written.
	Step int
}

// Performance is the bars in the order they are played, with the step of
// the plan each belongs to.
//
// With no plan in force it is PlayOrder. With one, each step is its own
// stretch, played as many times as the step asks: straight through, or,
// where the step says so, read the way a whole piece is — its repeats
// taken, its first ending skipped the second time.
func (s *Score) Performance() []PlayedBar {
	var out []PlayedBar
	if plan := s.PlanInForce(); plan != nil {
		n := s.MeasureCount()
		d := s.directions(n)
		sections := s.MarkSections()
		for si, st := range plan.Steps {
			first, last, _ := stepBarsIn(sections, st)
			if first < 0 {
				first = 0
			}
			if last > n-1 {
				last = n - 1
			}
			if first > last {
				continue
			}
			for t := 0; t < st.Count() && len(out) < maxPlayedBars; t++ {
				var bars []int
				if st.Repeats {
					bars = d.play(first, last+1, maxPlayedBars-len(out))
				} else {
					for b := first; b <= last && len(bars) < maxPlayedBars-len(out); b++ {
						bars = append(bars, b)
					}
				}
				for _, b := range s.withTwoBarSigns(bars) {
					out = append(out, PlayedBar{Bar: b, Step: si})
				}
			}
		}
	}
	if len(out) > 0 {
		return out
	}
	// Played as written — which is also what a plan that names no bar the
	// score still has comes to, rather than to silence.
	for _, b := range s.PlayOrder() {
		out = append(out, PlayedBar{Bar: b, Step: -1})
	}
	return out
}

/*
 * Keeping the plan pointing at the same music.
 *
 * A step names bars by number and staves by position, and both change
 * under it: a bar is put in before the solo, a staff is added above the
 * bass. Each of these moves what the plan says along with what it meant,
 * so that the plan made on Monday still describes the piece on Tuesday.
 */

// insertBars makes room for count new bars at index at. A step they land
// inside grows to hold them; a step after them moves along.
func (p *PlayPlan) insertBars(at, count int) {
	if p == nil {
		return
	}
	for i := range p.Steps {
		st := &p.Steps[i]
		if st.First >= at {
			st.First += count
		}
		if st.Last >= at {
			st.Last += count
		}
	}
}

// removeBars takes count bars out from index at. A step that lay wholly
// inside them is dropped, since it has nothing left to play.
func (p *PlayPlan) removeBars(at, count int) {
	if p == nil {
		return
	}
	end := at + count
	kept := p.Steps[:0]
	for _, st := range p.Steps {
		switch {
		case st.First >= end:
			st.First -= count
		case st.First >= at:
			st.First = at
		}
		switch {
		case st.Last >= end:
			st.Last -= count
		case st.Last >= at:
			st.Last = at - 1
		}
		if st.First > st.Last {
			continue
		}
		kept = append(kept, st)
	}
	p.Steps = kept
}

// SplitBar follows a bar being cut in two: the step that held it holds
// both halves.
func (p *PlayPlan) SplitBar(bar int) {
	if p == nil {
		return
	}
	for i := range p.Steps {
		st := &p.Steps[i]
		if st.First > bar {
			st.First++
		}
		if st.Last >= bar {
			st.Last++
		}
	}
}

// JoinBars follows a bar being joined to the one after it.
func (p *PlayPlan) JoinBars(bar int) {
	if p == nil {
		return
	}
	for i := range p.Steps {
		st := &p.Steps[i]
		if st.First > bar {
			st.First--
		}
		if st.Last > bar {
			st.Last--
		}
	}
}

// shiftStaves renumbers the staves after one is put in at `at` (delta 1)
// or taken out from it (delta -1). A staff taken out is forgotten.
func (p *PlayPlan) shiftStaves(at, delta int) {
	if p == nil {
		return
	}
	move := func(in []int) []int {
		out := in[:0]
		for _, s := range in {
			switch {
			case delta < 0 && s == at:
				continue
			case delta < 0 && s > at, delta > 0 && s >= at:
				s += delta
			}
			out = append(out, s)
		}
		return out
	}
	for i := range p.Steps {
		p.Steps[i].Silent = move(p.Steps[i].Silent)
	}
	p.eachSet(move)
}

// MoveStaff follows a staff being moved from one place in the score to
// another.
func (p *PlayPlan) MoveStaff(from, to int) {
	if p == nil || from == to {
		return
	}
	move := func(in []int) []int {
		for i, s := range in {
			switch {
			case s == from:
				s = to
			case from < to && s > from && s <= to:
				s--
			case from > to && s >= to && s < from:
				s++
			}
			in[i] = s
		}
		sort.Ints(in)
		return in
	}
	for i := range p.Steps {
		p.Steps[i].Silent = move(p.Steps[i].Silent)
	}
	p.eachSet(move)
}

// ForgetStaves is for a score whose staves have all been replaced: what
// the plan said about the old ones means nothing about the new.
func (p *PlayPlan) ForgetStaves() {
	if p == nil {
		return
	}
	for i := range p.Steps {
		p.Steps[i].Silent = nil
	}
	p.OneOf = nil
}

// eachSet passes every set of alternatives through a renumbering, and
// drops a set it leaves with no choice in it.
func (p *PlayPlan) eachSet(move func([]int) []int) {
	kept := p.OneOf[:0]
	for _, set := range p.OneOf {
		set = move(set)
		if len(set) < 2 {
			continue
		}
		kept = append(kept, set)
	}
	p.OneOf = kept
}
