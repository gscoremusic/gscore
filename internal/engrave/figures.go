/*
 * figures.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"strconv"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/smufl"
)

// Figured bass: the numbers under a continuo line.
//
// A stack of figures stands under the bass note it belongs to, its numbers
// centred on the notehead and any sign hung outside them, the way a chord
// symbol stands over one. What is different from every other mark under a
// staff is that the figures of a line are read across as one row: the top
// figure of every stack on the system sits at one height, however low one
// bass note happens to dive. So nothing is drawn as the notes are. The
// stacks are kept as the bars go by, and when the staff is finished and
// everything under it is known, the row is put under the lowest of it.
//
// The figures are the music font's own. A figured bass set in the text face
// is legible and wrong in the way a time signature in the text face is: the
// numerals of a figured bass are cut for it, small and upright, with the
// stroked 6 and the 5 with its tick among them, and the signs beside them
// are cut to their height.

const (
	// figureDrop is the least a row of figures stands under its staff, and
	// figureAir the least it stands under anything drawn there.
	figureDrop = 0.9
	figureAir  = 0.45
	// figureLine is from one row to the next, and figureHigh how tall a
	// numeral is: a staff space, which is what the font cuts them at.
	figureLine = 1.3
	figureHigh = 1.0
	// figureSignGap is between a sign and its number, and figureHoldGap
	// between a figure and the line that holds it.
	figureSignGap = 0.14
	figureHoldGap = 0.3
	// figureHoldWeight is how heavy a hold line is.
	figureHoldWeight = 0.1
	// figureBarGap is how far short of a barline a hold line stops, where
	// it stops there or goes on over it.
	figureBarGap = 0.5
)

// figStack is a stack of figures waiting for its row.
type figStack struct {
	// x is the middle of the notehead it stands under, or of the moment it
	// stands at where that is between two notes.
	x    float64
	rows []model.Figure
	// ends is, for each row, where the line holding it stops in this bar.
	// Nought for a row that is not held.
	ends []float64
}

// figLine is a stretch of a hold line begun in an earlier bar: the bar it
// is crossing, or the part of the bar it ends in.
type figLine struct {
	x0, x1 float64
	row    int
}

// figHold is a figure still being held past the bar it was written in.
type figHold struct {
	row int
	// left is how much longer, counted from the start of the next bar.
	left model.Duration
}

// figureGlyphs is one row as the glyphs it is drawn with, in order, and how
// wide they are together. before is how much of that width is in front of
// the number — a sign and its gap — which is what is hung outside when the
// number is centred.
func figureGlyphsIn(mf *smufl.Font, f model.Figure) (names []string, widths []float64, before, total float64) {
	sign := ""
	switch f.Accidental {
	case model.Sharp:
		sign = "figbassSharp"
	case model.Flat:
		sign = "figbassFlat"
	case model.Natural:
		sign = "figbassNatural"
	case model.DoubleSharp:
		sign = "figbassDoubleSharp"
	case model.DoubleFlat:
		sign = "figbassDoubleFlat"
	}
	// A stroke through the number says what the sign would have said,
	// where the font has the number cut with one. Where it has not, the
	// sign is what is left to say it with.
	stroke := f.Stroke
	if stroke != 0 && f.Number > 0 && stroked(f.Number, stroke) != "" {
		sign = ""
	} else {
		stroke = 0
	}
	add := func(name string, gap float64) {
		names = append(names, name)
		widths = append(widths, mf.Advance(name)+gap)
		total += mf.Advance(name) + gap
	}
	if f.Parens {
		add("figbassParensLeft", 0)
	}
	if sign != "" && !f.AccidentalAfter && f.Number > 0 {
		add(sign, figureSignGap)
	}
	before = total
	switch {
	case f.Number > 0:
		for _, name := range numberGlyphs(f.Number, stroke) {
			add(name, 0)
		}
	case sign != "":
		// A sign alone: the third, altered. It stands where a number
		// would.
		add(sign, 0)
	}
	if sign != "" && f.AccidentalAfter && f.Number > 0 {
		widths[len(widths)-1] += figureSignGap
		total += figureSignGap
		add(sign, 0)
	}
	if f.Parens {
		add("figbassParensRight", 0)
	}
	return names, widths, before, total
}

// figureGlyphs is figureGlyphsIn in Bravura, the font a score is in unless it names another.
func figureGlyphs(f model.Figure) (names []string, widths []float64, before, total float64) {
	return figureGlyphsIn(smufl.Default(), f)
}

// figureGlyphs is figureGlyphsIn in the font this score is drawn in.
func (e *engraver) figureGlyphs(f model.Figure) (names []string, widths []float64, before, total float64) {
	return figureGlyphsIn(e.font, f)
}

// strokedFigures are the numbers the font cuts with their stroke: raised,
// which is nearly every stroke there is, and the one lowered figure that
// has a shape of its own.
var strokedFigures = map[int]string{
	2: "figbass2Raised", 4: "figbass4Raised", 5: "figbass5Raised1",
	6: "figbass6Raised", 7: "figbass7Raised1", 9: "figbass9Raised",
}

// stroked is the figure the font cuts for a number with a stroke through
// it, and nothing where it cuts none.
func stroked(n, stroke int) string {
	if stroke > 0 {
		return strokedFigures[n]
	}
	if stroke < 0 && n == 7 {
		return "figbass7Diminished"
	}
	return ""
}

// numberGlyphs is a number as the figures it is set in.
func numberGlyphs(n, stroke int) []string {
	if name := stroked(n, stroke); name != "" {
		return []string{name}
	}
	var out []string
	for _, c := range strconv.Itoa(n) {
		out = append(out, "figbass"+string(c))
	}
	return out
}

// figureTime is where a moment of a bar falls across it: on the note that
// begins there, and between two notes in proportion where none does.
//
// A figure is not always under a note. The harmony changes on the second
// beat of a held bass note, and a hold line stops where the harmony does
// and not where a notehead happens to be.
func figureTimeIn(f *smufl.Font, items []*placed, at, bar model.Duration, end float64) float64 {
	t := at.Float()
	t0, x0, have := 0.0, 0.0, false
	t1, x1 := bar.Float(), end
	for _, p := range items {
		if p.symbol != nil {
			continue
		}
		s := p.start.Float()
		x := p.x + noteheadWidthIn(f, p.value)/2
		if s <= t+1e-9 {
			if !have || s >= t0 {
				t0, x0, have = s, x, true
			}
		} else if s < t1 {
			t1, x1 = s, x
		}
	}
	if !have {
		return x1
	}
	if t1-t0 < 1e-9 || t <= t0 {
		return x0
	}
	if t >= t1 {
		return x1
	}
	return x0 + (x1-x0)*(t-t0)/(t1-t0)
}

// figureTime is figureTimeIn in Bravura, the font a score is in unless it names another.
func figureTime(items []*placed, at, bar model.Duration, end float64) float64 {
	return figureTimeIn(smufl.Default(), items, at, bar, end)
}

// figureTime is figureTimeIn in the font this score is drawn in.
func (e *engraver) figureTime(items []*placed, at, bar model.Duration, end float64) float64 {
	return figureTimeIn(e.font, items, at, bar, end)
}

// figuresCarry draws through this bar the lines of figures held from before
// it: across the whole of it, or as far as they are held.
func (e *engraver) figuresCarry(b measureBox, items []*placed, left, end float64) {
	open := e.figOpen[e.partIndex]
	if len(open) == 0 {
		return
	}
	bar := e.score.MeasureDuration(b.index)
	var still []figHold
	for _, h := range open {
		if bar.IsZero() || h.left.Cmp(bar) > 0 {
			e.figLines = append(e.figLines, figLine{x0: left, x1: end - figureBarGap, row: h.row})
			if !bar.IsZero() {
				still = append(still, figHold{row: h.row, left: h.left.Sub(bar)})
			}
			continue
		}
		stop := e.figureTime(items, h.left, bar, end) - figureHoldGap
		if h.left.Cmp(bar) == 0 {
			stop = end - figureBarGap
		}
		if stop > left {
			e.figLines = append(e.figLines, figLine{x0: left, x1: stop, row: h.row})
		}
	}
	if e.figOpen == nil {
		e.figOpen = map[int][]figHold{}
	}
	e.figOpen[e.partIndex] = still
}

// later is a moment and a length after it.
//
// Not Add, which multiplies the two denominators: a length nobody set has
// none, and added that way it turns the moment into nothing as well.
func later(at, by model.Duration) model.Duration {
	switch {
	case by.IsZero():
		return at
	case at.IsZero():
		return by
	}
	return at.Add(by)
}

// figuresAt keeps the figures written under an element, to be drawn when
// the staff is finished and their row can be placed.
func (e *engraver) figuresAt(m *model.Marks, p *placed, items []*placed, b measureBox, end float64) {
	if len(m.Figures) == 0 {
		return
	}
	bar := e.score.MeasureDuration(b.index)
	for _, fb := range m.Figures {
		at := later(p.start, fb.After)
		x := p.x + e.noteheadWidth(p.value)/2
		if !fb.After.IsZero() {
			x = e.figureTime(items, at, bar, end)
		}
		st := figStack{x: x, rows: fb.Figures, ends: make([]float64, len(fb.Figures))}
		for i, f := range fb.Figures {
			if f.Hold.IsZero() {
				continue
			}
			stop := later(at, f.Hold)
			switch {
			case bar.IsZero() || stop.Cmp(bar) > 0:
				// Over the barline: to the end of this bar, and the rest
				// of it is the next bar's to draw.
				st.ends[i] = end - figureBarGap
				if !bar.IsZero() {
					if e.figOpen == nil {
						e.figOpen = map[int][]figHold{}
					}
					e.figOpen[e.partIndex] = append(e.figOpen[e.partIndex],
						figHold{row: i, left: stop.Sub(bar)})
				}
			case stop.Cmp(bar) == 0:
				st.ends[i] = end - figureBarGap
			default:
				st.ends[i] = e.figureTime(items, stop, bar, end) - figureHoldGap
			}
		}
		e.figStacks = append(e.figStacks, st)
	}
}

// drawFigures sets the figures of the staff just drawn, in one row under
// the lowest thing they stand under.
func (e *engraver) drawFigures() {
	stacks, lines := e.figStacks, e.figLines
	e.figStacks, e.figLines = nil, nil
	if len(stacks) == 0 && len(lines) == 0 {
		return
	}
	// Everything under the staff so far: the notes below it, their stems
	// and slurs, and any words.
	ink := newInkline(e.staffX0, e.staffX1)
	e.addSinceExcept(ink, e.staffMark, nil, nil, nil)
	top := e.y + e.staffH() + figureDrop

	type row struct {
		names         []string
		widths        []float64
		before, total float64
	}
	set := make([][]row, len(stacks))
	for i, st := range stacks {
		for _, f := range st.rows {
			names, widths, before, total := e.figureGlyphs(f)
			set[i] = append(set[i], row{names, widths, before, total})
		}
		// How wide the stack is, as far as clearing what is over it goes:
		// its widest row about its middle, and a hold line all along.
		x0, x1 := st.x-0.5, st.x+0.5
		for j, r := range set[i] {
			if left := st.x - e.figureLeft(r.before, r.total); left < x0 {
				x0 = left
			}
			if right := st.x - e.figureLeft(r.before, r.total) + r.total; right > x1 {
				x1 = right
			}
			if st.ends[j] > x1 {
				x1 = st.ends[j]
			}
		}
		if need := ink.reach(x0, x1, true) + figureAir; need > top {
			top = need
		}
	}
	for _, l := range lines {
		if need := ink.reach(l.x0, l.x1, true) + figureAir; need > top {
			top = need
		}
	}

	// A numeral sits on its baseline, which is its height under the top of
	// its row; a line holding one runs at half its height.
	base := func(r int) float64 { return top + figureHigh + float64(r)*figureLine }
	mid := func(r int) float64 { return base(r) - figureHigh/2 }
	hold := func(x0, x1 float64, r int) {
		if x1-x0 < 0.4 {
			return
		}
		e.lay.Lines = append(e.lay.Lines, Line{
			X1: x0, Y1: mid(r), X2: x1, Y2: mid(r), Thickness: figureHoldWeight,
		})
	}
	for i, st := range stacks {
		for j, r := range set[i] {
			x := st.x - e.figureLeft(r.before, r.total)
			for k, name := range r.names {
				e.lay.Glyphs = append(e.lay.Glyphs, Glyph{Name: name, X: x, Y: base(j)})
				x += r.widths[k]
			}
			if st.ends[j] > 0 {
				from := x + figureHoldGap
				if r.total == 0 {
					// Nothing written and a line all the same: the harmony
					// before goes on, from under this note.
					from = st.x - 0.5
				}
				hold(from, st.ends[j], j)
			}
		}
	}
	for _, l := range lines {
		hold(l.x0, l.x1, l.row)
	}
}

// figureLeft is how far to the left of the middle of its notehead a row
// begins: half the number, with whatever stands in front of the number hung
// outside it.
func (e *engraver) figureLeft(before, total float64) float64 {
	return before + (total-before)/2
}
