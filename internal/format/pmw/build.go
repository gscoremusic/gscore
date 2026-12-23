/*
 * build.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pmw

import (
	"fmt"
	"sort"

	"github.com/stricaud/gscore/internal/model"
)

// build makes the score from the movements read: one part for each stave
// number, the movements one after another.
func (r *reader) build() *model.Score {
	// PMW prints no speed of its own; miditempo is only what to play at.
	s := &model.Score{Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}, Silent: true}}
	if t := r.movs[0].tempo; t > 0 {
		s.Tempo.BPM = t
	}
	nums := map[int]bool{}
	for _, m := range r.movs {
		for n := range m.staves {
			if n > 0 {
				nums[n] = true
			}
		}
	}
	var order []int
	for n := range nums {
		order = append(order, n)
	}
	sort.Ints(order)
	if len(order) == 0 {
		r.log.add("the file has no staves")
		return model.NewScore()
	}
	index := map[int]int{}
	for i, n := range order {
		index[n] = i
		p := &model.Part{ID: fmt.Sprintf("P%d", i+1)}
		for _, m := range r.movs {
			if o := m.staves[n]; o != nil && o.name != "" && p.Name == "" {
				p.Name, p.Abbreviation = o.name, o.abbr
			}
		}
		s.Parts = append(s.Parts, p)
	}
	r.identity(s)

	for _, m := range r.movs {
		bars := 0
		for n, o := range m.staves {
			if n > 0 && len(o.bars) > bars {
				bars = len(o.bars)
			}
		}
		if bars == 0 {
			continue
		}
		first := len(s.Parts[0].Measures)
		for _, n := range order {
			p := s.Parts[index[n]]
			o := m.staves[n]
			r.addBars(p, m, o, bars, first == 0)
		}
		r.zeroStave(s, m, first)
		r.endings(s, m, order, first, bars)
		if first > 0 {
			if len(m.headings) > 0 {
				if t := headingTitle(m.headings[0]); t != "" {
					s.Parts[0].Measures[first].SectionTitle = t
				}
			}
			for _, p := range s.Parts {
				p.Measures[first-1].EndsSection = true
			}
		}
		if m.transpose != 0 {
			for _, n := range order {
				transpose(s.Parts[index[n]].Measures[first:], m.transpose)
			}
		}
	}
	r.groups(s, index)
	if len(r.movs) > 0 && r.movs[0].transpose != 0 {
		for _, p := range s.Parts {
			k := p.Key
			k.Fifths = transposedFifths(k.Fifths, r.movs[0].transpose)
			p.Key = k
		}
	}
	return s
}

func headingTitle(h heading) string {
	if h.centre != "" {
		return h.centre
	}
	return h.left
}

// identity takes the title, the composer and the poet from the first
// movement's headings: the title in the middle, the composer to the right
// and the poet to the left, as PMW's headings are laid out.
func (r *reader) identity(s *model.Score) {
	m := r.movs[0]
	for i, h := range m.headings {
		switch {
		case i == 0:
			s.Identity.Title = headingTitle(h)
		case h.centre != "" && s.Identity.Subtitle == "":
			s.Identity.Subtitle = h.centre
		}
		if h.right != "" && s.Identity.Composer == "" {
			s.Identity.Composer = h.right
		}
		if h.left != "" && i > 0 && s.Identity.Lyricist == "" {
			s.Identity.Lyricist = h.left
		}
	}
}

// addBars puts one movement's bars of a stave onto its part, padded with
// rests to the movement's length.
func (r *reader) addBars(p *model.Part, m *movement, o *staveOut, bars int, start bool) {
	time := m.adjustTime(m.time)
	sig := time.sig
	if m.notime {
		sig.Symbol = model.TimeHidden
	}
	fresh := len(p.Measures) == 0
	for i := 0; i < bars; i++ {
		var b *barOut
		if o != nil && i < len(o.bars) {
			b = o.bars[i]
		}
		meas := model.NewMeasure()
		if b == nil {
			if i == 0 && !fresh {
				k, t := m.key, sig
				meas.Key, meas.Time = &k, &t
			}
			meas.Voices[0].Elements = []model.Element{&model.Rest{Dur: time.length()}}
			if o == nil && fresh && i == 0 {
				p.Clef, p.Key, p.Time = model.Treble, m.key, sig
			}
			p.Measures = append(p.Measures, meas)
			continue
		}
		var voices []*model.Voice
		for j, v := range b.voices {
			if j > 0 && len(v) == 0 {
				continue
			}
			voices = append(voices, &model.Voice{Elements: v})
		}
		if len(voices) == 0 {
			voices = []*model.Voice{{}}
		}
		meas.Voices = voices
		meas.RightBarline = b.right
		meas.SystemBreak = b.newline
		if b.repeatSign {
			meas.Repeat = 1
			if len(meas.Voices[0].Elements) == 0 {
				meas.Voices[0].Elements = []model.Element{&model.Rest{Dur: time.length(), Hidden: true}}
			}
		}
		if b.time != nil && m.notime {
			t := *b.time
			t.Symbol = model.TimeHidden
			b.time = &t
		}
		if fresh && i == 0 {
			p.Clef = model.Treble
			if b.clef != nil {
				p.Clef = *b.clef
			}
			p.Key = m.key
			if b.key != nil {
				p.Key = *b.key
			}
			p.Time = sig
			if b.time != nil {
				p.Time = *b.time
			}
			if o.percussion {
				p.Clef = model.Percussion
			}
			if o.lines > 0 && o.lines < 5 {
				p.StaffLines = o.lines
			}
		} else {
			meas.Clef, meas.Key, meas.Time = b.clef, b.key, b.time
			if i == 0 {
				// A new movement states its key and meter again.
				if meas.Key == nil {
					k := m.key
					meas.Key = &k
				}
				if meas.Time == nil {
					t := sig
					meas.Time = &t
				}
			}
		}
		if b.repeatStart {
			if n := len(p.Measures); n > 0 {
				prev := p.Measures[n-1]
				switch prev.RightBarline {
				case model.BarRepeatEnd, model.BarRepeatBoth:
					prev.RightBarline = model.BarRepeatBoth
				case model.BarSingle, model.BarNone:
					prev.RightBarline = model.BarRepeatStart
				}
			}
		}
		if b.marker != "" {
			meas.Marker = b.marker
		}
		p.Measures = append(p.Measures, meas)
	}
}

// zeroStave puts what stave 0 holds over the whole score: rehearsal marks
// on every part, and its words and dynamics over the top stave.
func (r *reader) zeroStave(s *model.Score, m *movement, first int) {
	z := m.staves[0]
	if z == nil {
		return
	}
	top := s.Parts[0]
	for i, b := range z.bars {
		at := first + i
		if at >= len(top.Measures) {
			break
		}
		if b.marker != "" {
			for _, p := range s.Parts {
				if p.Measures[at].Marker == "" {
					p.Measures[at].Marker = b.marker
				}
			}
		}
		if b.newline {
			for _, p := range s.Parts {
				p.Measures[at].SystemBreak = true
			}
		}
		if b.repeatStart && at > 0 {
			for _, p := range s.Parts {
				prev := p.Measures[at-1]
				if prev.RightBarline == model.BarSingle {
					prev.RightBarline = model.BarRepeatStart
				}
			}
		}
		if b.rightSet && b.right == model.BarRepeatEnd {
			top.Measures[at].RightBarline = model.BarRepeatEnd
		}
		for _, v := range b.voices {
			pos := model.Duration{Num: 0, Den: 1}
			for _, el := range v {
				mk := marksOf(el)
				if len(mk.Texts) > 0 || mk.Dynamic != model.DynamicNone {
					if target := elementAt(top.Measures[at], pos); target != nil {
						tm := marksOf(target)
						tm.Texts = append(tm.Texts, mk.Texts...)
						if tm.Dynamic == model.DynamicNone {
							tm.Dynamic = mk.Dynamic
						}
					}
				}
				pos = pos.Add(el.Duration())
			}
		}
	}
}

// elementAt is the first element of a bar's first voice that starts at or
// after a point, or its last element.
func elementAt(m *model.Measure, at model.Duration) model.Element {
	if len(m.Voices) == 0 || len(m.Voices[0].Elements) == 0 {
		return nil
	}
	pos := model.Duration{Num: 0, Den: 1}
	els := m.Voices[0].Elements
	for _, el := range els {
		if pos.Cmp(at) >= 0 {
			return el
		}
		pos = pos.Add(el.Duration())
	}
	return els[len(els)-1]
}

// endings puts the first- and second-time bars on every part. They are
// taken from stave 0 where it has any, and otherwise from the first stave
// that does. A bracket runs from its mark to the next mark or to [all].
func (r *reader) endings(s *model.Score, m *movement, order []int, first, bars int) {
	src := m.staves[0]
	if !hasEndings(src) {
		src = nil
		for _, n := range order {
			if o := m.staves[n]; hasEndings(o) {
				src = o
				break
			}
		}
	}
	if src == nil {
		return
	}
	type span struct {
		nums       []int
		start, end int
		open       bool
	}
	var spans []span
	cur := -1
	for i, b := range src.bars {
		if len(b.ending) > 0 {
			if cur >= 0 {
				spans[cur].end = i - 1
			}
			spans = append(spans, span{nums: b.ending, start: i, end: -1})
			cur = len(spans) - 1
			continue
		}
		if b.endingAll && cur >= 0 {
			spans[cur].end = i - 1
			spans[cur].open = true
			cur = -1
		}
	}
	if cur >= 0 {
		spans[cur].end = len(src.bars) - 1
		spans[cur].open = true
	}
	for k, sp := range spans {
		if sp.end < sp.start {
			continue
		}
		// A bracket followed straight on by another is closed; the last of
		// them is left open when the music goes on.
		open := sp.open && sp.end < bars-1
		if k+1 < len(spans) && spans[k+1].start == sp.end+1 {
			open = false
		}
		for i := sp.start; i <= sp.end && i < bars; i++ {
			for _, p := range s.Parts {
				e := &model.Ending{Numbers: sp.nums, Start: i == sp.start, Stop: i == sp.end}
				if e.Stop {
					e.Open = open
				}
				p.Measures[first+i].Ending = e
			}
		}
	}
}

func hasEndings(o *staveOut) bool {
	if o == nil {
		return false
	}
	for _, b := range o.bars {
		if len(b.ending) > 0 {
			return true
		}
	}
	return false
}

// groups are the braces and brackets of the first movement.
func (r *reader) groups(s *model.Score, index map[int]int) {
	m := r.movs[0]
	add := func(ranges [][2]int, sym model.GroupSymbol) {
		for _, rg := range ranges {
			a, okA := index[rg[0]]
			b, okB := index[rg[1]]
			if !okA || !okB || b <= a {
				continue
			}
			s.Groups = append(s.Groups, model.StaffGroup{First: a, Last: b, Symbol: sym, Barlines: true})
		}
	}
	add(m.brackets, model.GroupBracket)
	add(m.braces, model.GroupBrace)
}

// transposedFifths is a key moved by some semitones, spelt with no more
// than six sharps or flats, sharps where it is six of either.
func transposedFifths(fifths, semitones int) int {
	f := fifths + 7*semitones
	f = ((f % 12) + 12) % 12
	if f > 6 {
		f -= 12
	}
	if f == -6 {
		f = 6
	}
	return f
}

// transpose moves the notes of some bars by semitones, spelt in the new
// key, and leaves their accidentals to be worked out again.
func transpose(ms []*model.Measure, semitones int) {
	steps := stepsFor(semitones)
	retune := func(n *model.Note) {
		n.Pitch = n.Pitch.Transpose(steps, semitones)
		n.Forced = false
		n.Accidental = model.NoAccidental
	}
	for _, m := range ms {
		if m.Key != nil {
			k := *m.Key
			k.Fifths = transposedFifths(k.Fifths, semitones)
			m.Key = &k
		}
		for _, v := range m.Voices {
			for _, el := range v.Elements {
				switch e := el.(type) {
				case *model.Note:
					retune(e)
					if e.Grace != nil {
						for _, g := range e.Grace.Notes {
							retune(g)
						}
					}
				case *model.Chord:
					for _, n := range e.Notes {
						retune(n)
					}
					if e.Grace != nil {
						for _, g := range e.Grace.Notes {
							retune(g)
						}
					}
				}
			}
		}
	}
}

// stepsFor is how many letter names a transposition by semitones moves.
func stepsFor(semitones int) int {
	per := [12]int{0, 1, 1, 2, 2, 3, 3, 4, 5, 5, 6, 6}
	o := semitones / 12
	r := semitones % 12
	if r < 0 {
		r += 12
		o--
	}
	return o*7 + per[r]
}
