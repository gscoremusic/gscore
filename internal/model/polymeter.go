/*
 * polymeter.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package model

import "sort"

// StaffMeter is a meter one staff of a polymetric score counts in, from one
// of its own bars on. Bar counts from zero.
type StaffMeter struct {
	Bar  int
	Time TimeSignature
}

// Polymetric says some staff of the score counts its bars in a meter of
// its own. See Part.Meters.
//
// The bars of a score are otherwise everybody's: bar nine of the flute is
// bar nine of the cello, and it is drawn as one column down the system and
// played as one stretch of time. A polymetric score keeps that — every
// tool that works by bars goes on working — and changes what a bar is. The
// score's bars are the stretches between one barline and the next on any
// staff: the 5/4 alto over a 4/4 bass is cut at the fourth beat, where the
// bass's bar ends, and again at the fifth, where the alto's does. Each
// staff draws its own barlines solid and the others' dashed, which is how
// such a score is written by hand.
func (s *Score) Polymetric() bool {
	if s == nil {
		return false
	}
	for _, p := range s.Parts {
		if len(p.Meters) > 0 {
			return true
		}
	}
	return false
}

// maxStaffBars stops the counting of a staff's bars somewhere, for a meter
// that has somehow come to last nothing.
const maxStaffBars = 1 << 16

// MeterOfBar is the meter one of the staff's own bars is in.
func (p *Part) MeterOfBar(bar int) TimeSignature {
	if len(p.Meters) == 0 {
		return p.Time
	}
	t := p.Meters[0].Time
	for _, m := range p.Meters {
		if m.Bar > bar {
			break
		}
		t = m.Time
	}
	return t
}

// staffEdges is where the staff's own bars begin, from the start of the
// piece until one reaches or passes limit.
func (p *Part) staffEdges(limit Duration) []Duration {
	zero := Duration{Num: 0, Den: 1}
	out := []Duration{zero}
	at := zero
	for b := 0; at.Cmp(limit) < 0 && b < maxStaffBars; b++ {
		d := p.MeterOfBar(b).BarDuration()
		if d.Num <= 0 {
			break
		}
		at = at.Add(d)
		out = append(out, at)
	}
	return out
}

// durKey is a duration as a map key: reduced, so two spellings of one
// length are one key.
type durKey [2]int

func keyOf(d Duration) durKey {
	r := d.Reduced()
	if r.Num == 0 {
		return durKey{0, 1}
	}
	return durKey{r.Num, r.Den}
}

// ColumnEdges is where each of the score's first n bars begins, and where
// the last of them ends: n+1 moments, counted in whole notes from the
// start.
//
// A bar is as long as the meter it is counted in. In a polymetric score
// that meter is the hidden one Regrid gave it, which is the length of the
// stretch between two barlines; what is written in the bar is not asked,
// because until the music has been settled it may be too long or too short.
func (s *Score) ColumnEdges(n int) []Duration {
	zero := Duration{Num: 0, Den: 1}
	out := make([]Duration, n+1)
	out[0] = zero
	// The longest staff, read with the meter carried along, rather than
	// TimeAt for every bar, which counts from the start each time.
	var longest *Part
	for _, p := range s.Parts {
		if longest == nil || len(p.Measures) > len(longest.Measures) {
			longest = p
		}
	}
	t := TimeSignature{}
	if longest != nil {
		t = longest.Time
	}
	for i := 0; i < n; i++ {
		if longest != nil && i < len(longest.Measures) && longest.Measures[i].Time != nil {
			t = *longest.Measures[i].Time
		}
		d := t.BarDuration()
		if d.IsZero() {
			d = s.MeasureDuration(i)
		}
		if d.IsZero() {
			d = Duration{Num: 1, Den: 4}
		}
		out[i+1] = out[i].Add(d)
	}
	return out
}

// gridEdges is where the bars of a polymetric score fall: everywhere any
// staff has a barline, from the start until the first barline at or past
// limit.
func (s *Score) gridEdges(limit Duration) []Duration {
	seen := map[durKey]bool{}
	var out []Duration
	var past *Duration
	for _, p := range s.Parts {
		for _, e := range p.staffEdges(limit) {
			if e.Cmp(limit) >= 0 {
				if past == nil || e.Cmp(*past) < 0 {
					e := e
					past = &e
				}
				continue
			}
			if !seen[keyOf(e)] {
				seen[keyOf(e)] = true
				out = append(out, e.Reduced())
			}
		}
	}
	if past != nil && past.Num > 0 && !seen[keyOf(*past)] {
		out = append(out, past.Reduced())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Cmp(out[j]) < 0 })
	return out
}

// hiddenMeter is the meter a bar of the given length is counted in, drawn
// nowhere: see TimeHidden. Over the beat the staves count in, so a bar of
// three quarters is 3/4 and one of three eighths among staves in eighths
// is 3/8.
func hiddenMeter(d Duration, beat int) TimeSignature {
	r := d.Reduced()
	if beat <= 0 {
		beat = 4
	}
	if beat%r.Den != 0 {
		beat = beat / gcd(beat, r.Den) * r.Den
	}
	return TimeSignature{Beats: r.Num * beat / r.Den, BeatValue: beat, Symbol: TimeHidden}
}

// StaffBar is what one of the score's bars is to one staff of a
// polymetric score.
type StaffBar struct {
	// Number is the staff's own number for the bar that begins here,
	// counted from one, and nothing where the staff is in the middle of
	// a bar.
	Number int
	// Time is the meter of that bar, and Meter says it is to be written
	// here: the staff's first bar, or a change.
	Time  TimeSignature
	Meter bool
	// Ends says the staff's own bar ends where this one does, and so
	// its barline here is its own and not another staff's.
	Ends bool
}

// StaffBars is what each bar of the score is to one staff of it: where
// its own bars begin and end, and the meter it writes.
func (s *Score) StaffBars(p *Part) []StaffBar {
	n := s.MeasureCount()
	edges := s.ColumnEdges(n)
	own := p.staffEdges(edges[n])
	bar := make(map[durKey]int, len(own))
	for i, e := range own {
		bar[keyOf(e)] = i
	}
	out := make([]StaffBar, n)
	for k := 0; k < n; k++ {
		if b, ok := bar[keyOf(edges[k])]; ok {
			t := p.MeterOfBar(b)
			out[k].Number = b + 1
			out[k].Time = t
			out[k].Meter = b == 0 || t != p.MeterOfBar(b-1)
		}
		if _, ok := bar[keyOf(edges[k+1])]; ok {
			out[k].Ends = true
		}
	}
	return out
}

// StaffBarAt is which of the staff's own bars the score's bar at lies in,
// counted from zero.
func (s *Score) StaffBarAt(p *Part, at int) int {
	if at <= 0 {
		return 0
	}
	edges := s.ColumnEdges(at)
	own := p.staffEdges(edges[at].Add(Duration{Num: 1, Den: 1024}))
	b := 0
	for i, e := range own {
		if e.Cmp(edges[at]) <= 0 {
			b = i
		}
	}
	return b
}

// StartPolymeter gives every staff a meter of its own, the one it is in
// now, bar for bar. A score that is polymetric already keeps what it has,
// and a staff added to it since is given the meter it was made in.
func (s *Score) StartPolymeter() {
	for _, p := range s.Parts {
		if len(p.Meters) > 0 {
			continue
		}
		t := p.Time
		var ms []StaffMeter
		for i, m := range p.Measures {
			if m.Time != nil {
				t = *m.Time
			}
			if i == 0 || ms[len(ms)-1].Time != t {
				ms = append(ms, StaffMeter{Bar: i, Time: t})
			}
		}
		if len(ms) == 0 {
			ms = []StaffMeter{{Bar: 0, Time: p.Time}}
		}
		// A meter nobody sees is not one a staff can be read in. A score
		// that already counted its bars in one (see TimeHidden) reads in
		// whatever its first staff draws, or in four.
		for i := range ms {
			if ms[i].Time.Symbol == TimeHidden || ms[i].Time.BarDuration().IsZero() {
				ms[i].Time = TimeSignature{Beats: 4, BeatValue: 4}
			}
		}
		p.Meters = ms
	}
}

// SetStaffMeter puts one staff into a meter from one of its own bars on,
// counted from zero, and cuts the score's bars again to suit. The other
// staves keep theirs: that is the point.
func (s *Score) SetStaffMeter(p *Part, bar int, t TimeSignature) {
	s.StartPolymeter()
	if bar < 0 {
		bar = 0
	}
	put := false
	for i := range p.Meters {
		if p.Meters[i].Bar == bar {
			p.Meters[i].Time = t
			put = true
		}
	}
	if !put {
		p.Meters = append(p.Meters, StaffMeter{Bar: bar, Time: t})
		sort.SliceStable(p.Meters, func(i, j int) bool { return p.Meters[i].Bar < p.Meters[j].Bar })
	}
	// A change to the meter the staff is in already says nothing.
	out := p.Meters[:0]
	for i, m := range p.Meters {
		if i > 0 && m.Time == out[len(out)-1].Time {
			continue
		}
		out = append(out, m)
	}
	p.Meters = out
	s.Regrid()
}

// ClearStaffMeter takes away the change of meter a staff makes at one of
// its own bars, and says whether there was one. The staff's first meter is
// not a change and stays.
func (s *Score) ClearStaffMeter(p *Part, bar int) bool {
	for i, m := range p.Meters {
		if m.Bar == bar && bar > 0 {
			p.Meters = append(p.Meters[:i], p.Meters[i+1:]...)
			s.Regrid()
			return true
		}
	}
	return false
}

// unit is a stretch of one line of music: an element, or a tuplet, which
// is never cut, laid at the moment it begins.
type unit struct {
	at, dur Duration
	els     []Element
}

func (u unit) single() bool {
	return len(u.els) == 1 && !u.dur.IsZero() && marksOf(u.els[0]) != nil &&
		marksOf(u.els[0]).Tuplet == nil
}

// Regrid cuts the bars of a polymetric score where its staves' barlines
// are, and lays every staff's music out again in them.
//
// It is the one place a polymetric score is kept in order, and it runs
// after every edit. Each line of each staff is read as one run of music
// from the start of the piece — a bar that was written too full pushes
// what comes after it along, one written short leaves a silence — and then
// cut at the score's bars. Wherever a note runs over a barline that is not
// its staff's own it is cut there and tied, the piece after the cut
// marked Carried; and every piece so marked is joined back to the note it
// was cut from before anything is cut again, so moving the barlines moves
// the cuts with them. Run on a score whose music is already in place it
// changes nothing.
func (s *Score) Regrid() {
	if !s.Polymetric() {
		return
	}
	s.StartPolymeter()
	zero := Duration{Num: 0, Den: 1}
	n := s.MeasureCount()
	old := s.ColumnEdges(n)

	// The beat everything is counted in.
	beat := 1
	for _, p := range s.Parts {
		for _, m := range p.Meters {
			if v := m.Time.BeatValue; v > 0 {
				beat = beat / gcd(beat, v) * v
			}
		}
	}

	// Every line of every staff as one run.
	type line = []unit
	lines := make([][]line, len(s.Parts))
	limit := old[n]
	for pi, p := range s.Parts {
		voices := 0
		for _, m := range p.Measures {
			if len(m.Voices) > voices {
				voices = len(m.Voices)
			}
		}
		lines[pi] = make([]line, voices)
		for vi := 0; vi < voices; vi++ {
			var units line
			t := zero
			for i, m := range p.Measures {
				if i < len(old) && t.Cmp(old[i]) < 0 {
					t = old[i]
				}
				if vi >= len(m.Voices) || m.Voices[vi] == nil {
					continue
				}
				els := m.Voices[vi].Elements
				for j := 0; j < len(els); {
					k := j + 1
					if mk := marksOf(els[j]); mk != nil && mk.Tuplet != nil {
						for k = j; k < len(els); {
							mk := marksOf(els[k])
							if mk == nil || mk.Tuplet == nil {
								break
							}
							k++
							if mk.Tuplet.Stop && mk.Tuplet.Outer == nil {
								break
							}
						}
						if k == j {
							k = j + 1
						}
					}
					u := unit{at: t, dur: zero, els: els[j:k:k]}
					for _, el := range u.els {
						u.dur = u.dur.Add(el.Duration())
					}
					units = append(units, u)
					t = t.Add(u.dur)
					j = k
				}
			}
			if t.Cmp(limit) > 0 {
				limit = t
			}
			lines[pi][vi] = joinCarried(units)
		}
	}

	edges := s.gridEdges(limit)
	if len(edges) < 2 {
		return
	}
	cols := len(edges) - 1
	colOf := func(t Duration) int {
		k := sort.Search(cols, func(i int) bool { return edges[i+1].Cmp(t) > 0 })
		if k >= cols {
			k = cols - 1
		}
		return k
	}
	startAt := make(map[durKey]int, cols)
	for k := 0; k < cols; k++ {
		startAt[keyOf(edges[k])] = k
	}

	for pi, p := range s.Parts {
		// Where the music goes.
		type cell struct {
			els  []Element
			fill Duration
		}
		cells := make([][]cell, cols)
		for k := range cells {
			cells[k] = make([]cell, len(lines[pi]))
			for vi := range cells[k] {
				cells[k][vi].fill = zero
			}
		}
		put := func(k, vi int, at Duration, el Element) {
			c := &cells[k][vi]
			off := at.Sub(edges[k])
			if gap := off.Sub(c.fill); gap.Num > 0 {
				for _, d := range writable(gap) {
					c.els = append(c.els, &Rest{Dur: d})
				}
			}
			c.els = append(c.els, el)
			c.fill = off.Add(el.Duration())
		}
		for vi, units := range lines[pi] {
			for _, u := range units {
				switch {
				case u.dur.IsZero() || !u.single():
					// Laid whole where it begins: a tuplet is not cut. One
					// that runs past the barline leaves the bar after it
					// that much already filled.
					k := colOf(u.at)
					t := u.at
					for _, el := range u.els {
						put(k, vi, t, el)
						t = t.Add(el.Duration())
					}
					for j := k + 1; j < cols && t.Cmp(edges[j]) > 0; j++ {
						over := t.Sub(edges[j])
						if room := edges[j+1].Sub(edges[j]); over.Cmp(room) > 0 {
							over = room
						}
						if over.Cmp(cells[j][vi].fill) > 0 {
							cells[j][vi].fill = over
						}
					}
				default:
					for _, pc := range cut(u.els[0], u.at, u.dur, edges, colOf) {
						put(pc.col, vi, pc.at, pc.el)
					}
				}
			}
		}

		// The bars themselves: the ones that are where they were are kept,
		// with everything written on them; a new one takes what was at its
		// start and what was at its end.
		measures := make([]*Measure, cols)
		var stale []int
		oldAt := make(map[durKey]int, n)
		endAt := make(map[durKey]int, n)
		for j := 0; j < n && j < len(p.Measures); j++ {
			oldAt[keyOf(old[j])] = j
			endAt[keyOf(old[j+1])] = j
			if _, ok := startAt[keyOf(old[j])]; !ok {
				stale = append(stale, j)
			}
		}
		for k := 0; k < cols; k++ {
			var m *Measure
			j, began := oldAt[keyOf(edges[k])]
			switch {
			case began && old[j+1].Cmp(edges[k+1]) == 0:
				m = p.Measures[j]
			case began:
				c := *p.Measures[j]
				m = &c
				m.RightBarline, m.EndsSection = BarSingle, false
			default:
				m = NewMeasure()
			}
			if !(began && old[j+1].Cmp(edges[k+1]) == 0) {
				if e, ok := endAt[keyOf(edges[k+1])]; ok {
					m.RightBarline = p.Measures[e].RightBarline
					m.EndsSection = p.Measures[e].EndsSection
				}
			}
			voices := len(lines[pi])
			if voices == 0 {
				voices = 1
			}
			m.Voices = make([]*Voice, voices)
			for vi := range m.Voices {
				m.Voices[vi] = &Voice{}
				if vi < len(cells[k]) {
					m.Voices[vi].Elements = cells[k][vi].els
				}
			}
			measures[k] = m
		}
		// What was written at the head of a bar that is no longer one is
		// kept on the bar it now falls in, where that one has none of its
		// own.
		for _, j := range stale {
			om, nm := p.Measures[j], measures[colOf(old[j])]
			if nm.Key == nil {
				nm.Key = om.Key
			}
			if nm.Clef == nil {
				nm.Clef = om.Clef
			}
			if nm.Tempo == nil {
				nm.Tempo = om.Tempo
			}
			if nm.Marker == "" {
				nm.Marker, nm.MarkerAuto = om.Marker, om.MarkerAuto
			}
			if nm.Jump == nil {
				nm.Jump = om.Jump
			}
		}
		// And each counted in its own length, which nobody sees.
		var was TimeSignature
		for k, m := range measures {
			t := hiddenMeter(edges[k+1].Sub(edges[k]), beat)
			switch {
			case k == 0:
				p.Time = t
				m.Time = nil
			case t != was:
				t := t
				m.Time = &t
			default:
				m.Time = nil
			}
			was = t
		}
		p.Measures = measures
	}
}

// joinCarried puts back together what an earlier cutting divided: every
// element marked Carried joined to the one before it, where that one is
// still what it was cut from. One that no longer is — the note before it
// was deleted, or the tie between them taken away — stops being carried
// and is a note like any other.
func joinCarried(units []unit) []unit {
	out := units[:0]
	for _, u := range units {
		if u.single() && marksOf(u.els[0]).Carried {
			if len(out) > 0 {
				prev := &out[len(out)-1]
				if prev.single() && prev.at.Add(prev.dur).Cmp(u.at) == 0 &&
					joins(prev.els[0], u.els[0]) {
					prev.dur = prev.dur.Add(u.dur)
					join(prev.els[0], u.els[0], prev.dur)
					continue
				}
			}
			marksOf(u.els[0]).Carried = false
		}
		out = append(out, u)
	}
	return out
}

// Rejoin puts a piece marked Carried back on the element it was cut from,
// and says whether it did: a is then as long as both and b is no longer
// wanted. It is what Regrid does before it cuts again, for a command that
// changes the length of a note and has to see the whole of it first — the
// note as it was written, and not the piece of it that lies in one bar.
func Rejoin(a, b Element) bool {
	mk := marksOf(b)
	if mk == nil || !mk.Carried || !joins(a, b) {
		return false
	}
	join(a, b, a.Duration().Add(b.Duration()))
	return true
}

// joins says b is the rest of a: the same pitches, tied over, or both rests.
func joins(a, b Element) bool {
	switch x := a.(type) {
	case *Note:
		y, ok := b.(*Note)
		return ok && x.TieStart && sameSound(x, y)
	case *Chord:
		y, ok := b.(*Chord)
		if !ok || len(x.Notes) != len(y.Notes) {
			return false
		}
		for i := range x.Notes {
			if !x.Notes[i].TieStart || !sameSound(x.Notes[i], y.Notes[i]) {
				return false
			}
		}
		return true
	case *Rest:
		y, ok := b.(*Rest)
		return ok && x.Hidden == y.Hidden
	}
	return false
}

func sameSound(a, b *Note) bool {
	return a.Pitch == b.Pitch && a.Quarter == b.Quarter && a.Percussion == b.Percussion
}

// join makes a as long as both, tied on wherever b was.
func join(a, b Element, d Duration) {
	switch x := a.(type) {
	case *Note:
		y := b.(*Note)
		x.Dur, x.TieStart = d, y.TieStart
	case *Chord:
		y := b.(*Chord)
		x.Dur, x.TieStart = d, y.TieStart
		for i := range x.Notes {
			x.Notes[i].Dur = d
			x.Notes[i].TieStart = y.Notes[i].TieStart
		}
	case *Rest:
		x.Dur = d
	}
}

// piece is one part of an element after cutting: which bar it goes in and
// when it begins.
type piece struct {
	col int
	at  Duration
	el  Element
}

// cut divides an element at the score's barlines, and wherever what is left
// between two of them is no single note value.
//
// The first piece is the element itself, made shorter: whoever wrote it
// still has it, and the marks on it — the accent, the chord symbol, the
// words — stay on the note that is struck. The pieces after it are tied on
// and carry nothing but the tie.
func cut(el Element, at, dur Duration, edges []Duration, colOf func(Duration) int) []piece {
	type span struct {
		col     int
		at, dur Duration
	}
	var spans []span
	end := at.Add(dur)
	_, isRest := el.(*Rest)
	for t := at; t.Cmp(end) < 0; {
		k := colOf(t)
		stop := end
		if k+1 < len(edges) && edges[k+1].Cmp(end) < 0 && k+1 < len(edges)-1 {
			stop = edges[k+1]
		}
		// A rest that is the whole of a bar is that bar's rest, however
		// long the bar: see the engraver's semibreve rest.
		if isRest && t.Cmp(edges[k]) == 0 && k+1 < len(edges) && stop.Cmp(edges[k+1]) == 0 {
			spans = append(spans, span{k, t, stop.Sub(t)})
			t = stop
			continue
		}
		// A note that lies inside one bar and is one written value stays
		// that value, with every dot it was given. Spelling it again as
		// the pieces below — which carry one dot at most — turned a
		// double-dotted quarter into a dotted quarter tied to a
		// sixteenth, on the staves of a polymetric score and nowhere
		// else, and nobody had asked for the tie.
		if t.Cmp(at) == 0 && stop.Cmp(end) == 0 {
			if _, _, ok := dur.Written(); ok {
				spans = append(spans, span{k, t, dur})
				t = stop
				continue
			}
		}
		for _, d := range writable(stop.Sub(t)) {
			spans = append(spans, span{k, t, d})
			t = t.Add(d)
		}
	}
	if len(spans) == 1 && spans[0].dur.Cmp(el.Duration()) == 0 {
		return []piece{{spans[0].col, spans[0].at, el}}
	}
	out := make([]piece, len(spans))
	switch x := el.(type) {
	case *Note:
		tie := x.TieStart
		for i, sp := range spans {
			n := x
			if i > 0 {
				c := *x
				c.Marks = Marks{TieStop: true, Carried: true}
				c.Accidental, c.Forced, c.Parens = NoAccidental, false, false
				n = &c
			}
			n.Dur = sp.dur
			n.TieStart = i < len(spans)-1 || tie
			out[i] = piece{sp.col, sp.at, n}
		}
		x.TieStart = len(spans) > 1 || tie
	case *Chord:
		ties := make([]bool, len(x.Notes))
		for i, n := range x.Notes {
			ties[i] = n.TieStart
		}
		whole := x.TieStart
		for i, sp := range spans {
			ch := x
			if i > 0 {
				ch = &Chord{Marks: Marks{Carried: true}}
				for _, n := range x.Notes {
					c := *n
					c.Marks = Marks{TieStop: true}
					c.Accidental, c.Forced, c.Parens = NoAccidental, false, false
					ch.Notes = append(ch.Notes, &c)
				}
			}
			ch.Dur = sp.dur
			last := i == len(spans)-1
			ch.TieStart = last && whole
			for j, n := range ch.Notes {
				n.Dur = sp.dur
				n.TieStart = !last || ties[j]
			}
			out[i] = piece{sp.col, sp.at, ch}
		}
		x.TieStart = false
	case *Rest:
		for i, sp := range spans {
			r := x
			if i > 0 {
				r = &Rest{Hidden: x.Hidden, Marks: Marks{Carried: true}}
			}
			r.Dur = sp.dur
			out[i] = piece{sp.col, sp.at, r}
		}
	default:
		return []piece{{spans[0].col, spans[0].at, el}}
	}
	return out
}

// Gap is a silence on a staff of a polymetric score that nobody wrote: a
// bar that holds less than it lasts, with more music after it.
//
// The bars of such a score are the stretches between barlines, each as
// long as it is whatever is written in it, and a staff's music is laid
// into them from each barline on. So a bar written short leaves the end of
// it silent, with no rest to say so, and everything after it that much
// later than it was meant — which is how a staff comes to run past the
// end of the piece with every note of it right. The end of the music is
// not a gap: the bar somebody is still writing is short because it is not
// finished.
type Gap struct {
	// Measure is the bar that holds too little.
	Measure int
	// Dur is how much it is short by.
	Dur Duration
}

// Gaps finds the gaps in a staff's first voice, in order, for showing.
//
// And with them the last bar of the piece, where the staff's music stops
// short of the final barline. Nothing comes after that to be late, and
// CloseGap has nothing to bring back; but it is time missing all the same,
// and at the end of the piece nobody is still on their way to writing it
// in a later bar.
func (s *Score) Gaps(p *Part) []Gap {
	if !s.Polymetric() {
		return nil
	}
	last := -1
	for i, m := range p.Measures {
		if len(firstVoice(m)) > 0 {
			last = i
		}
	}
	if last < 0 {
		return nil
	}
	edges := s.ColumnEdges(last + 1)
	var out []Gap
	for i := 0; i <= last; i++ {
		if i == last && last != s.MeasureCount()-1 {
			break
		}
		els := firstVoice(p.Measures[i])
		if len(els) == 0 {
			continue
		}
		short := edges[i+1].Sub(edges[i])
		for _, el := range els {
			short = short.Sub(el.Duration())
		}
		if short.Num > 0 {
			out = append(out, Gap{Measure: i, Dur: short})
		}
	}
	return out
}

// ShortAtEnd is the bar a staff's music stops in, where that bar holds
// less than it lasts: the gap with nothing after it.
func (s *Score) ShortAtEnd(p *Part) (Gap, bool) {
	if !s.Polymetric() {
		return Gap{}, false
	}
	last := -1
	for i, m := range p.Measures {
		if len(firstVoice(m)) > 0 {
			last = i
		}
	}
	if last < 0 {
		return Gap{}, false
	}
	edges := s.ColumnEdges(last + 1)
	short := edges[last+1].Sub(edges[last])
	for _, el := range firstVoice(p.Measures[last]) {
		short = short.Sub(el.Duration())
	}
	return Gap{Measure: last, Dur: short}, short.Num > 0
}

func firstVoice(m *Measure) []Element {
	if m == nil || len(m.Voices) == 0 || m.Voices[0] == nil {
		return nil
	}
	return m.Voices[0].Elements
}

// GapFrom is the silence CloseGap would close, asked from a bar: where it
// begins and how long it is, and false where there is none.
//
// The first silence at or after that bar with music after it: a gap, or
// bars with nothing in them. From an empty bar it is the silence that bar
// is part of — the empty bars around it, and what the bar before them was
// short by. An empty bar is not shown as a gap, since a bar of rest is as
// often meant as not; but it is closed like one when it is what is asked
// about, because a gap that is closed can leave one behind, where the
// silence it was added to has grown to fill a bar, and asking again has
// to go on from there.
func (s *Score) GapFrom(p *Part, from int) (Gap, bool) {
	g, _, ok := s.gapFrom(p, from)
	return g, ok
}

// gapFrom is GapFrom, and the bar the music after the silence starts in.
func (s *Score) gapFrom(p *Part, from int) (gap Gap, next int, ok bool) {
	if !s.Polymetric() || from < 0 {
		return Gap{}, 0, false
	}
	last := -1
	for i, m := range p.Measures {
		if len(firstVoice(m)) > 0 {
			last = i
		}
	}
	edges := s.ColumnEdges(len(p.Measures))
	short := func(i int) Duration {
		d := edges[i+1].Sub(edges[i])
		for _, el := range firstVoice(p.Measures[i]) {
			d = d.Sub(el.Duration())
		}
		return d
	}
	empty := func(i int) bool { return len(firstVoice(p.Measures[i])) == 0 }

	at := -1
	switch {
	case from >= last:
	case empty(from):
		// The first of the empty bars this is one of, or the bar before
		// them where that one stops short.
		at = from
		for at > 0 && empty(at-1) {
			at--
		}
		if at > 0 && short(at-1).Num > 0 {
			at--
		}
	default:
		for i := from; i < last; i++ {
			if empty(i) || short(i).Num > 0 {
				at = i
				break
			}
		}
	}
	if at < 0 {
		return Gap{}, 0, false
	}
	gap = Gap{Measure: at, Dur: Duration{Num: 0, Den: 1}}
	next = at
	if !empty(at) {
		gap.Dur = short(at)
		next++
	}
	for next <= last && empty(next) {
		gap.Dur = gap.Dur.Add(edges[next+1].Sub(edges[next]))
		next++
	}
	return gap, next, true
}

// OpenGaps counts the silences a staff has for CloseGap to close.
func (s *Score) OpenGaps(p *Part) int {
	n := 0
	for from := 0; ; n++ {
		_, next, ok := s.gapFrom(p, from)
		if !ok {
			return n
		}
		from = next
	}
}

// CloseGap closes a silence on a staff, the one GapFrom finds from a bar:
// the music that follows it moves back to begin where the silence did. It
// hands back what it closed, and false where there was nothing to close.
//
// The music that moves is what follows without a break — as far as the
// next gap, or an empty bar, or the end. What comes after that stays where
// it is, so the silence is not lost: it is added to the one the music
// stopped at. Closing the gaps of a staff one after another walks the
// silence down to the end of it, and nothing that was in place before a
// gap is ever disturbed by closing it.
//
// Only the first voice moves. A second one has silences of its own that
// are meant, and whoever calls this is expected to have looked for one.
func (s *Score) CloseGap(p *Part, from int) (Gap, bool) {
	gap, next, ok := s.gapFrom(p, from)
	if !ok {
		return Gap{}, false
	}
	m := p.Measures[gap.Measure]
	if len(m.Voices) == 0 {
		m.Voices = []*Voice{{}}
	}
	if m.Voices[0] == nil {
		m.Voices[0] = &Voice{}
	}
	into := m.Voices[0]
	edges := s.ColumnEdges(len(p.Measures))
	for j := next; j < len(p.Measures); j++ {
		els := firstVoice(p.Measures[j])
		if len(els) == 0 {
			break
		}
		short := edges[j+1].Sub(edges[j])
		for _, el := range els {
			short = short.Sub(el.Duration())
		}
		into.Elements = append(into.Elements, els...)
		p.Measures[j].Voices[0].Elements = nil
		if short.Num > 0 {
			break
		}
	}
	s.Regrid()
	return gap, true
}

// Spell is a length as the note values that write it: see writable.
func Spell(d Duration) []Duration { return writable(d) }

// writable spells a length as the fewest note values, each with at most one
// dot, longest first. What no note value spells — a tuplet's fraction — is
// left as it is at the end.
func writable(d Duration) []Duration {
	var out []Duration
	left := d.Reduced()
	for left.Num > 0 && len(out) < 16 {
		best := Duration{Num: 0, Den: 1}
		for v := DoubleWhole; v <= HundredTwentyEighth; v++ {
			for dots := 0; dots <= 1; dots++ {
				c := v.Duration().Scale(1<<(dots+1)-1, 1<<dots)
				if c.Cmp(left) <= 0 && c.Cmp(best) > 0 {
					best = c
				}
			}
		}
		if best.Num == 0 {
			out = append(out, left)
			break
		}
		out = append(out, best)
		left = left.Sub(best)
	}
	return out
}
