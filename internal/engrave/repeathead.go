/*
 * repeathead.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import "github.com/stricaud/gscore/internal/model"

/*
 * An opening repeat where a line ends.
 *
 * A repeat opens in front of the bar it goes back to, and is kept as the
 * closing barline of the bar before (see model.Measure.RightBarline). In
 * the middle of a line those are the same place. Where a line ends between
 * the two bars they are not: the closing barline is at the right-hand end
 * of one system and the bar that is gone back to starts the next.
 *
 * Drawn where it is kept, the sign stood at the end of the line — a heavy
 * stroke and two dots hanging off the right of the staff, facing music that
 * is not there, and nothing at the head of the next line to say where the
 * repeat goes back to. That is what a reader looks for: the eye comes back
 * to the start of a line to find the sign, not to the end of the one above.
 *
 * So the sign is divided at the line end, the way it is printed. The bar
 * that ends the line is closed with a plain barline — or with the closing
 * repeat alone, where one repeat ended as the next began — and the opening
 * repeat is drawn at the head of the next system, after the clef, the key
 * and the meter, in room the system is given for it.
 *
 * Nothing in the score changes. On one long line, in the strip the editor
 * writes in, the sign is where it always was.
 */

// opensRepeat says a barline opens a repeat, whatever else it does.
func opensRepeat(style model.BarlineStyle) bool {
	return style == model.BarRepeatStart || style == model.BarRepeatBoth
}

// closing is the barline a bar is closed with where it is drawn: its own,
// less the opening repeat where the bar is the last of a line that is not
// the last.
func (e *engraver) closing(m *model.Measure, index int) model.BarlineStyle {
	style := m.RightBarline
	if index != e.sysLast || e.sysFinal {
		return style
	}
	switch style {
	case model.BarRepeatStart:
		return model.BarSingle
	case model.BarRepeatBoth:
		return model.BarRepeatEnd
	}
	return style
}

// headRepeatRoom is the room the system beginning at a bar needs at its
// head for an opening repeat left there by the line above, or nought.
//
// Not where the bar carries an open repeat of its own in front of its
// music, which is the same sign in the same place.
func (e *engraver) headRepeatRoom(parts []*model.Part, at int) float64 {
	if at <= 0 || e.opt.Mode == Strip {
		return 0
	}
	for _, p := range parts {
		if at >= len(p.Measures) || p.Mirrors() {
			continue
		}
		if p.Measures[at].OpenRepeat {
			return 0
		}
		if opensRepeat(p.Measures[at-1].RightBarline) {
			return e.openRepeatRoom()
		}
	}
	return 0
}

// drawHeadRepeat draws the opening repeat at the head of a system on the
// staff being drawn, where the system has one.
//
// It is the closing barline of the bar before, so that is the barline it
// is recorded as: clicked, it is that barline which is changed.
func (e *engraver) drawHeadRepeat(part *model.Part, index int) {
	if e.headRepeat <= 0 || index != e.sysFirst || index <= 0 || index > len(part.Measures) {
		return
	}
	prev := part.Measures[index-1]
	if !opensRepeat(prev.RightBarline) {
		return
	}
	at := e.headRepeatX + e.opt.Defaults.ThickBarlineThickness/2
	e.drawBarline(model.BarRepeatStart, at)
	e.lay.Barlines = append(e.lay.Barlines, BarlinePos{
		Part: e.partIndex, Measure: index - 1, X: at,
		Top: e.y, Bottom: e.y + e.staffH(),
		Style: prev.RightBarline.String(),
	})
}
