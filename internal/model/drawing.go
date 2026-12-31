/*
 * drawing.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package model

import "strings"

// Drawing is something somebody drew over the music by hand: a circle
// round a passage that keeps going wrong, an arrow to where the eye has to
// go next, a line under the bars that belong together.
//
// Pencil on a part is how rehearsal works. None of it is notation, and none
// of it can be worked out from the notes — it is a decision somebody made
// in front of the music and wants to find again tomorrow, which is why it
// is kept with the score rather than left to a picture on top of one.
//
// A drawing belongs to the bar it was started in, on one staff, and every
// point of it is measured from that bar: across in bars, so that a line
// drawn from the second beat of one bar to the downbeat of the next still
// joins those two places after the bars are spaced differently, and down
// in staff spaces from the top line, so that it stays the same distance
// from the staff whatever size the staff is printed.
type Drawing struct {
	Shape DrawShape `json:"shape"`
	// Points are the drawing's corners, in the order the shape needs them:
	// every point of a freehand stroke or a polyline, the two ends of a
	// line, two opposite corners of a rectangle or of the box round an
	// ellipse, the ends and the middle of an arc, the point and the mouth
	// of a wedge.
	Points []DrawPoint `json:"points"`

	// Stroke is how the line is drawn: whole, dashed, dotted or waved, or
	// not at all — a filled shape with no outline round it.
	Stroke DrawStroke `json:"stroke,omitempty"`
	// Taper is how the line changes along its length: growing from a point,
	// fading to one, or swelling in the middle. A whole line is drawn as a
	// pen stroke is, wider and narrower; a wavy one swings wider and
	// narrower — the vibrato that opens out, the trill that dies away.
	Taper DrawTaper `json:"taper,omitempty"`
	// Thick is the heavier of the two pens.
	Thick bool `json:"thick,omitempty"`
	// ArrowStart and ArrowEnd put a head on the first or the last point.
	ArrowStart bool `json:"arrowStart,omitempty"`
	ArrowEnd   bool `json:"arrowEnd,omitempty"`
	// Fill is what the inside of a closed shape is filled with: nothing,
	// colour all over, lines, crossed lines or dots.
	Fill DrawFill `json:"fill,omitempty"`
	// FillColour is the colour of the fill, empty for the outline's own.
	// A circle in red pencil shaded in yellow is two colours.
	FillColour string `json:"fillColour,omitempty"`
	// Transparency is how much of the music shows through the fill, from
	// nothing at 0 to all of it at 1. A fill is drawn under the notes, but
	// an opaque one still hides the staff lines it covers; a highlighter
	// is a fill most of the way to transparent.
	Transparency float64 `json:"transparency,omitempty"`
	// Colour is a CSS colour, empty for the ink of the page. A red circle
	// is half of what a rehearsal mark in pencil is for.
	Colour string `json:"colour,omitempty"`

	// Margin says the drawing is in the room to the left of its staff,
	// where the staff's name is: a box round a word to the player, an
	// arrow from it to the staff it is about.
	//
	// Its points are then measured across in staff spaces from where the
	// staff's lines begin, on the system its bar is on — negative to the
	// left of them — and not in bars. There is no bar out there to be so
	// far along, and measured by the width of the first bar of the line a
	// box drawn there grew and shrank every time a note was written in
	// that bar.
	Margin bool `json:"margin,omitempty"`

	// Text is the words of a drawing that is words — DrawText — and Size
	// the size they are set at, in staff spaces, or zero for the usual.
	// A line break in Text is a new line on the page. Thick sets them
	// bold and Colour is the colour they are in; nothing else above
	// applies to words.
	//
	// Its one point is the top left corner of the words, however their
	// lines are ranged.
	Text string  `json:"text,omitempty"`
	Size float64 `json:"size,omitempty"`
	// Face is the family the words are set in: empty for the score's own
	// serif, FontSans or FontMono. Italic slants them.
	Face   string `json:"face,omitempty"`
	Italic bool   `json:"italic,omitempty"`
	// Align is how lines of different lengths are ranged within the width
	// of the longest: from the left where it is empty, or DrawCentred or
	// DrawRangedRight.
	Align DrawAlign `json:"align,omitempty"`
}

// DrawAlign is how the lines of words in a drawing are ranged.
type DrawAlign string

const (
	DrawRangedLeft  DrawAlign = ""
	DrawCentred     DrawAlign = "centre"
	DrawRangedRight DrawAlign = "right"
)

// DrawPoint is one point of a drawing.
//
// X is in bars from the start of the bar the drawing belongs to: 0 is that
// bar's start, 0.5 halfway along it and 1.25 a quarter of the way into the
// next one. Y is in staff spaces down from the staff's top line, negative
// above it.
type DrawPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// DrawShape is what a drawing is.
type DrawShape string

const (
	DrawFreehand DrawShape = "freehand"
	DrawLine     DrawShape = "line"
	DrawPolyline DrawShape = "polyline"
	// DrawArc is a curve through three points: its two ends and the point
	// in the middle that it bends through.
	DrawArc     DrawShape = "arc"
	DrawRect    DrawShape = "rect"
	DrawEllipse DrawShape = "ellipse"
	// DrawWedge is two lines opening from a point, the way a hairpin does:
	// its first point is where they meet and its second the middle of the
	// mouth.
	DrawWedge DrawShape = "wedge"
	// DrawText is words: a note to the players, written where it is meant.
	// See Drawing.Text.
	DrawText DrawShape = "text"
)

// What words in a drawing may be: so long, and set so small or so large,
// in staff spaces. DrawTextSize is the size they are set at untold.
const (
	DrawTextLimit    = 2000
	DrawTextSize     = 1.8
	DrawTextSmallest = 0.5
	DrawTextLargest  = 12
)

// DrawStroke is how a drawing's line is drawn.
type DrawStroke string

const (
	StrokeSolid  DrawStroke = ""
	StrokeDashed DrawStroke = "dashed"
	StrokeDotted DrawStroke = "dotted"
	StrokeWavy   DrawStroke = "wavy"
	// StrokeNone draws no line at all: what is left is the fill.
	StrokeNone DrawStroke = "none"
)

// DrawTaper is how a drawing's line changes from one end to the other.
type DrawTaper string

const (
	TaperEven  DrawTaper = ""
	TaperGrow  DrawTaper = "grow"
	TaperFade  DrawTaper = "fade"
	TaperSwell DrawTaper = "swell"
)

// DrawFill is what a closed drawing is filled with.
type DrawFill string

const (
	FillNone DrawFill = ""
	// FillSolid is colour all over.
	FillSolid DrawFill = "solid"
	// FillHatched is lines rising to the right, FillCrossed those and the
	// lines falling across them.
	FillHatched DrawFill = "hatched"
	FillCrossed DrawFill = "crossed"
	// FillDotted is dots in staggered rows.
	FillDotted DrawFill = "dotted"
)

// Valid says the drawing is one this version knows how to draw. A file from
// a later one may hold a shape this one has never heard of; that drawing is
// left out rather than drawn as something it is not.
func (d Drawing) Valid() bool {
	need := 2
	switch d.Shape {
	case DrawArc:
		need = 3
	case DrawText:
		// One point, where the words begin, and words to put there.
		need = 1
		if strings.TrimSpace(d.Text) == "" || len(d.Text) > DrawTextLimit {
			return false
		}
		if d.Size != 0 && (d.Size < DrawTextSmallest || d.Size > DrawTextLargest) {
			return false
		}
		switch d.Face {
		case "", FontSans, FontMono:
		default:
			return false
		}
		switch d.Align {
		case DrawRangedLeft, DrawCentred, DrawRangedRight:
		default:
			return false
		}
	case DrawFreehand, DrawLine, DrawPolyline, DrawRect, DrawEllipse, DrawWedge:
	default:
		return false
	}
	if len(d.Points) < need {
		return false
	}
	switch d.Stroke {
	case StrokeSolid, StrokeDashed, StrokeDotted, StrokeWavy, StrokeNone:
	default:
		return false
	}
	switch d.Taper {
	case TaperEven, TaperGrow, TaperFade, TaperSwell:
	default:
		return false
	}
	switch d.Fill {
	case FillNone, FillSolid, FillHatched, FillCrossed, FillDotted:
	default:
		return false
	}
	return d.Transparency >= 0 && d.Transparency <= 1
}

// Closed says the shape has an inside, which is what a fill needs. A
// wedge is two lines from a point until it is filled, and then it is the
// triangle between them.
func (d Drawing) Closed() bool {
	return d.Shape == DrawRect || d.Shape == DrawEllipse ||
		(d.Shape == DrawWedge && d.Fill != FillNone)
}

// Clone returns a copy that shares nothing with the original.
func (d Drawing) Clone() Drawing {
	d.Points = append([]DrawPoint(nil), d.Points...)
	return d
}
