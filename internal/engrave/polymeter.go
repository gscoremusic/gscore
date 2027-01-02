/*
 * polymeter.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Drawing a polymetric score: staves counting in meters of their own.
 *
 * Its bars are the stretches between one barline and the next on any staff
 * (see model.Score.Regrid), so the columns are laid out exactly as any
 * score's are. What is different is what each staff writes at them: its
 * own barline solid, where its own bar ends, and everybody else's dashed;
 * its own meter where its own bar begins; and its own bar numbers, over
 * itself, since no one number is right for all of them.
 */

package engrave

import "github.com/stricaud/gscore/internal/model"

// polyDash is how long the dashes of another staff's barline are, in
// staff spaces.
const polyDash = 0.6

// staffBars is what each of the score's bars is to one of its staves, in a
// polymetric score, and nil in any other. Worked out once a drawing.
func (e *engraver) staffBars(p *model.Part) []model.StaffBar {
	if !e.score.Polymetric() {
		return nil
	}
	if e.polyBars == nil {
		e.polyBars = map[*model.Part][]model.StaffBar{}
	}
	bars, ok := e.polyBars[p]
	if !ok {
		bars = e.score.StaffBars(p)
		e.polyBars[p] = bars
	}
	return bars
}

// staffBeat is what a staff of a polymetric score beats in through one of
// the score's bars: the meter of its own bar there, and how far into that
// bar of its own the score's bar begins. ok is false in any other score.
//
// The score's bar is the stretch between any two staves' barlines, and its
// meter is a hidden one made to that length; the pulse is the staff's own.
// Beaten in the hidden one, a bar of 7/4 cut at the sixth beat by a bass
// in 6/4 was marked in two dotted halves and then one quarter.
func (e *engraver) staffBeat(p *model.Part, index int) (t model.TimeSignature, into model.Duration, ok bool) {
	bars := e.staffBars(p)
	if index < 0 || index >= len(bars) {
		return t, into, false
	}
	if e.polyEdges == nil {
		e.polyEdges = e.score.ColumnEdges(len(bars))
	}
	start := index
	for start > 0 && bars[start].Number == 0 {
		start--
	}
	return p.MeterOfBar(bars[start].Number - 1),
		e.polyEdges[index].Sub(e.polyEdges[start]), true
}

// barStyle is the barline a staff draws at the end of a bar: the one the
// bar says, unless the staff is in the middle of a bar of its own there,
// when it is another staff's barline and drawn dashed.
//
// Only a plain barline becomes a dashed one. A repeat or a double bar is
// something somebody put there, and is drawn as it was put.
func (e *engraver) barStyle(p *model.Part, index int, m *model.Measure) model.BarlineStyle {
	style := e.closing(m, index)
	if style != model.BarSingle {
		return style
	}
	if e.anothersBarline(p, index) {
		return model.BarDashed
	}
	return style
}

// anothersBarline says the line at the end of a bar is another staff's on
// this one: the staff is in the middle of a bar of its own there, in a
// polymetric score, and a plain barline is drawn dashed.
func (e *engraver) anothersBarline(p *model.Part, index int) bool {
	bars := e.staffBars(p)
	return index >= 0 && index < len(bars) && !bars[index].Ends
}

// staffMeter is the meter a staff of a polymetric score writes at the head
// of a bar, if it writes one there: where a bar of its own begins in a
// meter different from the one before.
func (e *engraver) staffMeter(p *model.Part, index int) (model.TimeSignature, bool) {
	bars := e.staffBars(p)
	if index < 0 || index >= len(bars) || !bars[index].Meter ||
		e.opt.HideTimeSignature || p.Tab != nil {
		return model.TimeSignature{}, false
	}
	return bars[index].Time, true
}

// polyGapBarlines draws the barlines of a polymetric score through the
// gaps between its staves.
//
// Dashed, from every staff to the next, at every barline any of them has:
// the line through the gap is what lets a player in the middle of a bar of
// 7/4 see where the bass's bar ends. Solid only between two staves that are
// barred together and both end a bar of their own there, which is the
// ordinary barline of a group.
//
// And none to or from a staff that has hidden the line. Hiding it there is
// one staff's choice (see the barline handler): it says the player on that
// staff is not to be shown where the bass's bar ends, and a dashed line
// still hanging from the staff's bottom line down to the piano showed them
// anyway. The line goes on between the staves that do draw it.
func (e *engraver) polyGapBarlines(parts []*model.Part, x float64, tops []float64, at int) {
	barred := func(i int) bool {
		for _, g := range e.score.Groups {
			if !g.Barlines {
				continue
			}
			if fi, li, ok := e.groupAt(g); ok && fi <= i && i+1 <= li {
				return true
			}
		}
		return false
	}
	t := e.opt.Defaults.ThinBarlineThickness
	// What a staff draws there, and a plain line where it has no such bar.
	drawn := func(p *model.Part) model.BarlineStyle {
		if at < 0 || at >= len(p.Measures) {
			return model.BarSingle
		}
		return e.barStyle(p, at, p.Measures[at])
	}
	for i := 0; i+1 < len(parts) && i+1 < len(tops); i++ {
		over, under := drawn(parts[i]), drawn(parts[i+1])
		if over == model.BarNone || under == model.BarNone {
			continue // hidden on one of them
		}
		if at < len(parts[i].Measures) && at < len(parts[i+1].Measures) &&
			barred(i) && over != model.BarDashed && under != model.BarDashed {
			continue // the group draws its own, solid
		}
		e.lay.Lines = append(e.lay.Lines, Line{
			X1: x, Y1: tops[i] + partH(parts[i]), X2: x, Y2: tops[i+1],
			Thickness: t, Dash: polyDash,
		})
	}
}

// drawStaffBarNumbers queues the numbers of a staff's own bars, over it,
// for the bars that begin in this system.
//
// Every one of them, unless the score asks for every so many: in a score
// whose staves change bar at different moments there is no one number to
// put at the head of a line, and a player counting five against seven
// needs the count in front of them.
func (e *engraver) drawStaffBarNumbers(p *model.Part, columns []float64, start, end int) {
	if !e.opt.ShowMeasureNumbers {
		return
	}
	bars := e.staffBars(p)
	every := e.numberEvery()
	for mi := start; mi < end && mi < len(bars) && mi-start < len(columns); mi++ {
		n := bars[mi].Number
		if n == 0 || (every > 0 && n%every != 0) {
			continue
		}
		x := columns[mi-start]
		s := itoa(n)
		w := textWidth(s, measureNumberSize)
		e.wait(waitingMark{
			x0: x, x1: x + w, height: measureNumberSize, gap: 0.5,
			rank: rankBarNumber,
			draw: func(y float64) {
				e.lay.Texts = append(e.lay.Texts, Text{
					S: s, X: x, Y: y, Size: measureNumberSize, Anchor: "start",
				})
			},
		})
	}
}
