/*
 * beatmark.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/smufl"
)

// The beat marks: an arrow over every beat of the music.
//
// A score says how fast it goes once, at the top, and then never again. That
// is enough for a player who already hears the pulse and no help at all to
// somebody who does not: a tied-over downbeat, a bar of 7/8, a line of
// syncopation across a bar — the question is not how fast the beats are but
// where they are, and the page does not answer it. A row of marks over the
// staff does, and it is the same answer the metronome is ticking: both are
// counted in model.TimeSignature.BeatUnit, so what is seen and what is heard
// cannot drift apart.
//
// Not notation. It is drawn in a colour of its own and it is off unless asked
// for, because a reader who found these printed in black would look for what
// the composer meant by them.

// beatMarkGlyph is the arrow drawn over a beat.
//
// A filled arrow pointing down at the music, which is the shape a conductor's
// beat is drawn as and the one thing on the page that could not be mistaken
// for a mark of notation: nothing in SMuFL's musical repertoire points
// straight down at a note from above.
const beatMarkGlyph = "arrowBlackDown"

// beatMarkSize is the type size the arrow is drawn at, in staff spaces.
//
// Smaller than the four spaces a notehead is set at. The row is read out of
// the corner of the eye while the notes are read properly, and an arrow as
// big as the music competes with it.
const beatMarkSize = 2.6

// beatMarkColour is what the row is drawn in: a muted blue, dark enough to
// read on white and far enough from black that nobody takes it for ink.
const beatMarkColour = "#6f9fd8"

// beatMarkGap is the air between the top of the music and the foot of the
// arrows, in staff spaces.
const beatMarkGap = 0.6

// beatMarkHeight is how tall the arrow is, for the room the row books in the
// outline. The glyph is about four fifths of its type size.
const beatMarkHeight = beatMarkSize * 0.8

// beatMarkHalf is half the arrow's width, to centre it on its beat.
//
// A glyph is advanced from its left edge and the font measures that advance
// at SMuFL's standard four spaces to the em, so it has to be scaled to the
// size the arrow is actually drawn at before half of it means anything.
func beatMarkHalfIn(f *smufl.Font) float64 {
	return f.Advance(beatMarkGlyph) * (beatMarkSize / 4) / 2
}

// beatMarkHalf is beatMarkHalfIn in Bravura, the font a score is in unless it names another.
func beatMarkHalf() float64 { return beatMarkHalfIn(smufl.Default()) }

// beatMarkHalf is beatMarkHalfIn in the font this score is drawn in.
func (e *engraver) beatMarkHalf() float64 { return beatMarkHalfIn(e.font) }

// BeatStyle is how far the row of beat marks reaches into the music.
//
// An arrow over the top staff says where a beat is on the top staff. Read
// against a bass five staves further down, counting six against the
// others' seven, it says very little: the eye has to carry a point on the
// page straight down through a piano part to find what falls under it.
// So the beat can be drawn down the system as well — as a line, which is
// enough to lay a ruler along, or as bands of two colours turn about,
// which show at a glance which beat every note of every staff is in.
type BeatStyle int

const (
	// BeatArrows is the row of arrows and nothing else.
	BeatArrows BeatStyle = iota
	// BeatLines draws a line down from each arrow through every staff.
	BeatLines
	// BeatBands shades each beat, from its arrow to the next, down every
	// staff, in two colours turn about.
	BeatBands
)

var beatStyleNames = [...]string{"arrows", "lines", "bands"}

func (b BeatStyle) String() string {
	if b < 0 || int(b) >= len(beatStyleNames) {
		return beatStyleNames[0]
	}
	return beatStyleNames[b]
}

// BeatStyleNamed is the style a name stands for, and whether it is one.
func BeatStyleNamed(name string) (BeatStyle, bool) {
	for i, n := range beatStyleNames {
		if n == name {
			return BeatStyle(i), true
		}
	}
	return BeatArrows, false
}

// Next is the style after this one, round to the first again: what a
// click on an arrow changes it to.
func (b BeatStyle) Next() BeatStyle {
	return BeatStyle((int(b) + 1) % len(beatStyleNames))
}

// beatLineWeight is how heavy the line down from an arrow is, in staff
// spaces: a little more than a stem, so that it is found among them, in a
// colour no stem is drawn in.
const beatLineWeight = 0.16

// beatBandColours are the two the bands are shaded in, turn about: the
// arrows' blue and an amber, far enough apart to be told from each other
// at the edge of the eye.
var beatBandColours = [2]string{beatMarkColour, "#f0a030"}

// beatBandClear is how much shows through a band: most of it. Pale enough
// to read black notes on, and a wash rather than paint, so that what the
// editor shades behind the music — the staff being written on, the bars
// picked up — is still seen through it.
const beatBandClear = 0.72

// BeatPos is where one arrow of the row was drawn, so it can be clicked:
// the beat it is over, and the top and the foot of the arrow.
type BeatPos struct {
	X      float64 `json:"x"`
	Top    float64 `json:"top"`
	Bottom float64 `json:"bottom"`
}

// beatAnchor is a moment in a bar and the x the drawing put it at.
type beatAnchor struct {
	at model.Duration
	x  float64
}

// noteBeats works out where the beats of one bar fell and keeps them for the
// row drawn over the staff.
//
// anchors are the columns of the bar, in order, each with the moment it
// begins and the x its noteheads were drawn at; end is where the bar's music
// finished. A beat that is a column of its own lands exactly on it, which is
// the whole point — an arrow a little to the left of the note it is pointing
// at is an arrow pointing at the wrong note. A beat with nothing written on
// it falls between two columns and is placed proportionally between them,
// which is as good an answer as there is: there is no note there to be right
// about.
func (e *engraver) noteBeats(part *model.Part, b measureBox, anchors []beatAnchor, start, end float64) {
	if !e.collectBeats {
		return
	}
	unit := part.TimeAt(b.index).BeatUnit()
	// Where the staff's own beats fall from, counted back from the start
	// of this bar: nothing, except in a polymetric score, where this bar
	// can begin partway through one of the staff's own.
	into := model.Duration{Num: 0, Den: 1}
	if t, off, ok := e.staffBeat(part, b.index); ok {
		unit, into = t.BeatUnit(), off
	}
	if unit.IsZero() {
		return
	}
	// How much of the bar there is to beat through.
	//
	// What is written in it, not what the meter says should be: a pickup is
	// a bar of two beats however the signature reads, and a bar half typed
	// in the editor has beats as far as it has notes. Marking the beats of a
	// bar that is not there yet puts arrows over empty paper.
	filled := barFilled(b)
	if filled.IsZero() {
		return
	}

	// The columns, with the end of the music closing the last gap, so that a
	// beat after the final notehead has something to be placed between.
	points := make([]beatAnchor, 0, len(anchors)+2)
	if len(anchors) == 0 || anchors[0].at.Cmp(model.Duration{Num: 0, Den: 1}) > 0 {
		points = append(points, beatAnchor{at: model.Duration{Num: 0, Den: 1}, x: start})
	}
	points = append(points, anchors...)
	points = append(points, beatAnchor{at: filled, x: end})

	for n := 0; ; n++ {
		at := unit.Scale(n, 1).Sub(into)
		if at.Num < 0 {
			continue // a beat of the staff's bar before this one began
		}
		if at.Cmp(filled) >= 0 {
			break
		}
		e.beatMarks = append(e.beatMarks, beatX(points, at))
	}
}

// barFilled is how much music the bar actually holds, across its voices.
//
// The longest voice, as everywhere else: a bar is as long as the most that
// was written into it, and a second voice that stops early stops early.
func barFilled(b measureBox) model.Duration {
	longest := model.Duration{Num: 0, Den: 1}
	if b.m == nil {
		return longest
	}
	for i := range b.m.Voices {
		if d := b.m.Voices[i].Duration(); d.Cmp(longest) > 0 {
			longest = d
		}
	}
	return longest
}

// beatX places a moment along a bar that has been drawn.
//
// Between the two columns it falls between, in proportion to the time
// between them. Linear in time and not in the bar: the spacing of a bar is
// not proportional to its durations — a half note is nothing like twice the
// width of a quarter — so a beat placed at its fraction of the bar's width
// would miss every note it was supposed to be over.
func beatX(points []beatAnchor, at model.Duration) float64 {
	if len(points) == 0 {
		return 0
	}
	for i := 0; i < len(points); i++ {
		switch c := points[i].at.Cmp(at); {
		case c == 0:
			// The beat is a column of its own: the note is there, and the
			// arrow goes exactly over it.
			return points[i].x
		case c > 0:
			if i == 0 {
				return points[0].x
			}
			lo, hi := points[i-1], points[i]
			span := hi.at.Sub(lo.at).Float()
			if span <= 0 {
				return lo.x
			}
			return lo.x + (hi.x-lo.x)*(at.Sub(lo.at).Float()/span)
		}
	}
	return points[len(points)-1].x
}

// drawBeatMarks lays the collected beats out as one row over the staff.
//
// One row and not one mark each. Placed separately, every arrow would find
// its own height against the music under it, and a run climbing over the
// staff would leave the row stepping up and down the page after it — which
// reads as a mistake rather than as a rule. The pulse is the one steady thing
// in the music and it is drawn as the one steady thing on the page, so the
// whole row clears the whole system and the marks stay level with each other.
//
// Queued rather than drawn, because what it has to clear is not known until
// the staff is finished: it is booked across the system's full width so that
// the bar numbers and everything above them clear the row in turn.
func (e *engraver) drawBeatMarks(x0, x1 float64) {
	marks := e.beatMarks
	e.beatMarks = nil
	if !e.opt.ShowBeatMarks || len(marks) == 0 {
		return
	}
	// Kept for what is drawn down the system from them, once the system
	// has a foot to draw down to. See drawBeatGuides, which is also where
	// they are let go: this is asked of every staff, and the ones under
	// the top staff have no beats of their own to say.
	e.sysBeats, e.sysBeatEnd = marks, x1
	e.wait(waitingMark{
		x0: x0, x1: x1, height: beatMarkHeight, gap: beatMarkGap,
		rank: rankBeatMark,
		draw: func(y float64) {
			// Centred on the beat. The arrow is advanced from its left edge
			// like every other glyph, and a row of them hung from their left
			// edges points half an arrow to the right of everything it means.
			half := e.beatMarkHalf()
			e.sysBeatFoot = y
			for _, x := range marks {
				e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
					Name:   beatMarkGlyph,
					X:      x - half,
					Y:      y,
					Size:   beatMarkSize,
					Colour: beatMarkColour,
				})
				e.lay.Beats = append(e.lay.Beats, BeatPos{
					X: x, Top: y - beatMarkHeight, Bottom: y,
				})
			}
		},
	})
}

// drawBeatGuides carries the beats of a system down through its staves,
// to bottom, which is the last staff's bottom line: a line from each
// arrow, or a band from each to the next. See BeatStyle.
//
// Under the music, as a highlighter is. A line struck over the noteheads
// it passes through would be read as a stem, and a band laid over them
// would be read through with difficulty.
//
// Called once the whole system is drawn: the arrows are placed when the
// top staff is finished, and only the last staff says how far down there
// is to go.
func (e *engraver) drawBeatGuides(bottom float64) {
	marks := e.sysBeats
	e.sysBeats = nil
	if len(marks) == 0 || bottom <= e.sysBeatFoot {
		return
	}
	top := e.sysBeatFoot
	switch e.opt.BeatMarkStyle {
	case BeatLines:
		for _, x := range marks {
			e.lay.Shapes = append(e.lay.Shapes, Shape{
				X: []float64{x, x}, Y: []float64{top, bottom},
				Thickness: beatLineWeight, Colour: beatMarkColour, Beneath: true,
			})
		}
	case BeatBands:
		for i, x := range marks {
			// As far as the next beat, and the last of the line as far as
			// the line goes.
			to := e.sysBeatEnd
			if i+1 < len(marks) {
				to = marks[i+1]
			}
			if to <= x {
				continue
			}
			e.lay.Shapes = append(e.lay.Shapes, Shape{
				X: []float64{x, to, to, x}, Y: []float64{top, top, bottom, bottom},
				Closed: true, Fill: beatBandColours[i%2], Beneath: true,
				Transparency: beatBandClear,
			})
		}
	}
}
