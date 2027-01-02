/*
 * engrave.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2001-2005 Sebastien Tricaud
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Package engrave turns music into geometry.
//
// Engrave is a pure function: a score and a spacing table go in, a Layout of
// glyphs and lines comes out, and nothing is stored back on the model. That
// separation is the point of the rewrite. In gscore 0.0.9 the two were fused —
// every Object_t carried six screen coordinates, with a comment on them
// reading "BTW: and YES, I don't like that!" — which meant the layout could
// not be tested, reused for printing, or recomputed at a different size.
//
// Every coordinate here is in staff spaces, with y increasing downward and the
// top line of a staff at its own y. A renderer multiplies by whatever size it
// wants.
package engrave

import (
	"math"
	"sort"
	"strings"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/smufl"
)

// Glyph is one character of the music font, placed.
type Glyph struct {
	Name string
	X, Y float64
	// Size overrides the staff-space size the glyph is drawn at. A brace has
	// to stretch to however many staves it joins, which no fixed size can do.
	Size float64
	// Ref identifies the model element this came from, numbered in the order
	// the score is read. Playback numbers its events the same way, which is
	// what lets the editor highlight the note that is sounding.
	Ref int
	// Colour is a CSS colour the glyph is drawn in, where it is not the ink
	// of the score. Empty is the ordinary black that everything else on the
	// page is.
	//
	// It exists for the marks that are an aid to reading rather than part of
	// the notation — the row of beat marks over a staff is the first of them.
	// Drawn in black they read as something the composer wrote, which is the
	// one thing they are not; a player seeing them in print would look for
	// what they mean.
	Colour string `json:"colour,omitempty"`

	// Scale multiplies the size a hand-drawn symbol is drawn at, 0 and 1
	// both meaning "as it was made".
	//
	// Beside Size rather than folded into it because they are different
	// questions. Size is the type size of a glyph out of the music font,
	// and a user's symbol has none — it is a picture or an outline with a
	// size of its own, in staff spaces, and what this says is how much of
	// that to draw. The renderers read it; nothing else does.
	Scale float64 `json:"scale,omitempty"`
}

// ScaleOr1 is the multiplier to draw this glyph at, with zero read as 1.
func (g Glyph) ScaleOr1() float64 {
	if g.Scale <= 0 {
		return 1
	}
	return g.Scale
}

// Beams returns the beams of a drawing.
//
// Every quad in a layout is a beam; the type is named for its shape and this
// is named for what it is, so that anything asking "where are the beams" does
// not have to know they are quads.
func (l *Layout) Beams() []Quad { return l.Quads }

// Left and Right are the beam's ends: its near edge, the one the stems stop
// at, from the first stem to the last.
func (q Quad) Left() (x, y float64)  { return q.X[0], q.Y[0] }
func (q Quad) Right() (x, y float64) { return q.X[1], q.Y[1] }

// Thickness is how deep the beam is, measured at its ends, which are vertical.
func (q Quad) Thickness() float64 {
	t := q.Y[3] - q.Y[0]
	if t < 0 {
		return -t
	}
	return t
}

// Quad is a filled four-sided shape, its corners given in order round it.
//
// It exists for beams. A beam is a parallelogram whose ends are vertical, so
// that they finish flush with the stems they join; drawn as a thick stroked
// line it gets caps square to its own direction instead, which on anything
// but a level beam shows as a point sticking out past the outer stems.
type Quad struct {
	X, Y [4]float64
}

// Line is a straight stroke: staff lines, stems, ledger lines, barlines, beams.
type Line struct {
	X1, Y1, X2, Y2 float64
	Thickness      float64
	// Dash is the length of the dashes, in staff spaces, for the broken lines
	// that octave signs are drawn with. Zero is a solid line.
	Dash float64
	// Colour is a CSS colour the line is drawn in, where it is not the ink
	// of the score: the stem of a hidden note the editor shows in grey.
	// Empty is the ordinary black. See Glyph.Colour.
	Colour string `json:"colour,omitempty"`
}

// Text is a word on the page, sized in staff spaces.
type Text struct {
	S      string
	X, Y   float64
	Size   float64
	Anchor string // "start", "middle" or "end"
	Italic bool
	Bold   bool
	// Colour is a CSS colour the words are drawn in, where it is not the
	// ink of the page. Empty is the ink, which is nearly every word on a
	// score: this is here for the ones somebody has coloured by hand.
	Colour string `json:"colour,omitempty"`
	// Runs is the line set in more than one style — "Music by" plain and
	// the name bold after it — as the pieces it is set in.
	//
	// It is the renderer that lays these out and not the engraver, because
	// it is the renderer that knows the font: the pieces have to sit one
	// after another with no gap and no overlap, and where the line is
	// centred its width has to be the width it is really drawn at. The
	// engraver measures text from a table of Times widths, which is close
	// enough to reserve room by and not close enough to set type with.
	//
	// S is the same words with the formatting dropped, so anything that
	// reads the words rather than drawing them needs to know none of this.
	Runs []TextRun `json:"runs,omitempty"`
	// Ref is the element this belongs to, where it is one: a fret number on
	// a tab staff is the note, the way a notehead is on a staff of pitches,
	// and the editor and the player have to be able to find it.
	Ref int `json:"ref,omitempty"`
	// Face is the face the words are set in, by family, where it is not
	// the score's own: a chord symbol in Petaluma Script. It was measured
	// in that face, so it has to be drawn in it.
	Face string `json:"face,omitempty"`
	// Drawing names the drawing these words are, where they are one made
	// by hand — see model.DrawText — as Shape.ID names a drawn shape's, so
	// the editor can pick them up.
	Drawing string `json:"drawing,omitempty"`
}

// TextRun is one piece of a line of text, in one style. Size is the type
// size this piece is set at, in staff spaces, and zero is the line's own.
type TextRun struct {
	S      string
	Size   float64 `json:"size,omitempty"`
	Italic bool    `json:"italic,omitempty"`
	Bold   bool    `json:"bold,omitempty"`
	Colour string  `json:"colour,omitempty"`
	// Face is the family this piece is set in, where it is not the
	// score's own: model.FontSans or model.FontMono.
	Face string `json:"face,omitempty"`
}

// Circle is a round mark: the dot on a chord diagram, the ring over a string
// played open.
//
// It exists because these are the one thing on a score that is neither a
// glyph, a line nor a word. Drawing the ring as the character "○" seemed
// easier and was wrong: it is not in the standard PDF text encodings, so it
// printed as a question mark over every open string.
type Circle struct {
	X, Y   float64
	Radius float64
	// Filled is a dot; otherwise it is a ring of Thickness.
	Filled    bool
	Thickness float64
}

// Shape is a run of points joined by straight strokes: what a drawing made
// by hand over the music comes out as, every curve of it already broken
// into short lines. See drawings.go.
type Shape struct {
	X, Y []float64
	// Closed joins the last point back to the first.
	Closed bool
	// Thickness is the weight of the outline, nothing for a shape that is
	// only filled.
	Thickness float64
	// Dash is the length of the dashes, nothing for a whole line. Dotted
	// draws the line as round dots a little apart instead.
	Dash   float64
	Dotted bool
	// Fill is the CSS colour of the inside, empty for nothing; Colour the
	// outline's, empty for the ink.
	Fill   string
	Colour string
	// Transparency is how much shows through it, 0 for none of it.
	Transparency float64
	// Beneath draws it under the music rather than over: a fill, and the
	// lines and dots a fill is made of.
	Beneath bool
	// ID names the drawing this is part of — "part:measure:index" — so the
	// editor can point at it.
	ID string
	// Area is a shape that draws nothing: the box round words drawn by
	// hand, there for the editor to point at them by — a word is hit only
	// on the ink of its letters otherwise. Never printed.
	Area bool `json:"area,omitempty"`
}

// Curve is a slur or a tie, drawn as a quadratic arc.
type Curve struct {
	X1, Y1, CX, CY, X2, Y2 float64
	// Thickness is how heavy the curve is: all along it where End is
	// nothing, and at its middle where End says how light its ends are.
	Thickness float64
	// End is the weight a slur or a tie tapers to at each end. A curve an
	// engraver cuts is a blade, full in the middle and fine at the tips;
	// drawn at one weight all along it is a bent wire.
	End float64
	// Flat is how far the curve's shoulders are pushed out towards its
	// ends, from nothing — the parabola the three points above describe —
	// up to nearly one. A long slur is level over most of the phrase and
	// turns down to its notes only at the ends; a parabola of the same
	// height is a shallow smear with points.
	//
	// The ends and the height stay what the three points say, so
	// everything worked out from them — what the curve clears, how far it
	// rises — still holds: pushed out, it only stands further from the
	// line between its ends, never nearer.
	Flat float64
}

// Controls is the curve as the cubic it is drawn as: the two points between
// its ends that it is pulled towards. With Flat at nothing they are the
// parabola's own, exactly.
func (c Curve) Controls() (ax, ay, bx, by float64) {
	return cubicControls(c.X1, c.Y1, c.CX, c.CY, c.X2, c.Y2, c.Flat)
}

func cubicControls(x1, y1, cx, cy, x2, y2, flat float64) (ax, ay, bx, by float64) {
	in := (1 - flat) / 3
	ox, oy := (cx-(x1+x2)/2)*2/3, (cy-(y1+y2)/2)*2/3
	return x1 + in*(x2-x1) + ox, y1 + in*(y2-y1) + oy,
		x2 - in*(x2-x1) + ox, y2 - in*(y2-y1) + oy
}

// At is the point a fraction t of the way along the curve.
func (c Curve) At(t float64) (x, y float64) {
	ax, ay, bx, by := c.Controls()
	u := 1 - t
	return u*u*u*c.X1 + 3*u*u*t*ax + 3*u*t*t*bx + t*t*t*c.X2,
		u*u*u*c.Y1 + 3*u*u*t*ay + 3*u*t*t*by + t*t*t*c.Y2
}

// Blade is the outline of a curve that tapers: the two cubics its ink lies
// between, both running from one end to the other, and the weight of the
// line the outline is drawn with, which is what the tips come to. ok is
// false for a curve of one weight, which is a line and has no outline.
func (c Curve) Blade() (outer, inner [4][2]float64, line float64, ok bool) {
	if c.End <= 0 || c.Thickness <= c.End {
		return outer, inner, 0, false
	}
	ax, ay, bx, by := c.Controls()
	dx, dy := c.X2-c.X1, c.Y2-c.Y1
	n := math.Hypot(dx, dy)
	if n == 0 {
		return outer, inner, 0, false
	}
	// A cubic moves at its middle by three quarters of what its two inner
	// points move by, and the outline's own line adds its weight all round.
	off := (c.Thickness - c.End) / 1.5
	px, py := -dy/n*off, dx/n*off
	outer = [4][2]float64{{c.X1, c.Y1}, {ax + px, ay + py}, {bx + px, by + py}, {c.X2, c.Y2}}
	inner = [4][2]float64{{c.X1, c.Y1}, {ax - px, ay - py}, {bx - px, by - py}, {c.X2, c.Y2}}
	return outer, inner, c.End, true
}

// Layout is a complete drawing, in staff spaces.
type Layout struct {
	Width, Height float64
	// Content is how far down the drawing the music reaches, before the
	// margin under it. Height is the whole canvas; this is the part of it
	// that has anything on it. See run.
	Content float64
	// Inset and InsetTop are the engraver's own blank border at the sides
	// and above the first thing drawn. Paper has margins of its own, and
	// whatever prints this on a sheet leaves the border off, so that the
	// margin set for the page is where the music starts.
	Inset, InsetTop float64

	Glyphs  []Glyph
	Lines   []Line
	Texts   []Text
	Curves  []Curve
	Circles []Circle
	// Quads are filled four-sided shapes. Beams are what need them: a beam's
	// ends are cut vertically, flush with its stems, and a stroked line
	// cannot do that — its caps are square to the line, so a sloping beam
	// came out pointed at both ends and overhanging the first and last stem.
	Quads []Quad
	// Shapes are the drawings made over the music by hand.
	Shapes []Shape `json:"-"`
	// Refs maps an element's Ref to where its notehead landed, so the editor
	// can put a playback cursor on it without re-deriving the layout.
	Refs map[int]RefPos

	// defaults is what the layout was drawn with.
	defaults smufl.EngravingDefaults

	// Font is the music font the layout was measured with, and so the one
	// it has to be drawn in: drawn in another, every glyph is a different
	// width from the room it was given. ChordFace is the face the chord
	// symbols were measured in, nil for the score's own text face.
	Font      *smufl.Font     `json:"-"`
	ChordFace *smufl.TextFace `json:"-"`
	// Faces is the fonts words on the page are set in that no reader can
	// be counted on to have, each as the file it is, for whatever draws
	// the page to carry. See Face.
	Faces []*Face `json:"-"`

	// gaps is, for each system by its first bar, how far apart that
	// system's staves turned out to need to be — measured from what was
	// drawn around them rather than counted from the model. See room.go.
	gaps map[int][]float64

	// Systems are where each system begins and ends vertically, in staff
	// spaces. Breaking a drawing into pages has to happen between systems and
	// never through one, and nothing but the engraver knows where they are.
	Systems []SystemPos `json:"systems"`

	// Headers are the clef, key signature and meter at the head of a system,
	// as clickable boxes. They are drawn by the engraver and nothing else
	// knows where they ended up, so the editor cannot turn a click on one
	// into "change the key" without being told.
	Headers []HeaderPos `json:"headers"`

	// Strips are the band above each bar of a system: the place a bar is
	// picked up by, rather than a note in it.
	//
	// Selecting a bar is a thing you need to do — "key change from here" is
	// said about a bar — and until this there was nowhere to click for it. A
	// bar full of notes has no empty space in it, so clicking inside one
	// always found a note instead.
	Strips []StripPos `json:"strips"`

	// Beats are where the arrows of the beat marks were drawn, so one can
	// be clicked: that is how the marks are changed from arrows to lines
	// down the system to bands. See BeatStyle.
	Beats []BeatPos `json:"beats,omitempty"`

	// Gaps are the red rests drawn where a staff of a polymetric score
	// holds less than its bar lasts: see gap.go.
	Gaps []GapPos `json:"gaps,omitempty"`

	// Barlines are where each measure ends, so one can be clicked and
	// changed. A barline is drawn between two bars and belongs to neither as
	// far as the eye is concerned, which is why it needs saying where it is
	// rather than being worked out from a measure's extent.
	Barlines []BarlinePos `json:"barlines"`

	// Hits are the clickable regions, one per drawn measure. The editor needs
	// to turn a point back into a place in the music, and the engraver is the
	// only thing that knows where anything went.
	Hits []Hit

	// Hairpins are where the swells ended up, so one can be clicked.
	Hairpins []HairpinPos `json:"hairpins"`
	// Spans are the other lines drawn between two notes — a pedal mark, a
	// slide — recorded so each can be pointed at and taken away. A spanner
	// belongs to no single note on the page, which is why nothing in the
	// music could be clicked to reach one.
	Spans []SpanPos `json:"spans,omitempty"`

	// Tremolos are where the beams of a two-note tremolo ended up.
	//
	// The mark is not a glyph on a note and there is nothing else on the
	// page that stands for it: the beams between the two stems are the
	// whole of it. Without a region of their own a click on them fell
	// through to the bar underneath, and there was no way to pick up a
	// tremolo — or to see that one had been picked up.
	Tremolos []TremoloPos `json:"tremolos"`

	// Tuplets are where each group's figure and bracket ended up, so one
	// can be clicked and taken off.
	//
	// The figure is the whole of what a tuplet looks like. It belongs to a
	// run of notes and to no one of them, so nothing in the music could be
	// pointed at to reach it: the way to say "this is not a triplet after
	// all" was to find the menu entry, and the menu entry collapses the
	// group back into the single note it would have been made from, which
	// is not what somebody looking at twelve notes under a 12 wants.
	Tuplets []TupletPos `json:"tuplets"`

	// Graces are where the small notes landed, so one can be clicked.
	//
	// They are not elements of a voice — they hang off the note they lean
	// on, because they take no time out of the bar — and everything in the
	// editor reaches a note by its place in a voice. So there was nothing
	// to click and nothing for the caret to step on to: a grace note could
	// be written and then never touched again, which is the complaint that
	// put this here. Each one names the element it leans on and which of
	// that element's small notes it is, and the two together name it.
	Graces []GracePos `json:"graces,omitempty"`

	// Tempos are where the tempo markings ended up, so one can be clicked.
	//
	// A change of speed is written above the staff, between the bars rather
	// than on a note, so nothing in the music points at it and there was no
	// way to pick one up: the only way to take one away was to find the bar
	// it was in and ask the dialog to remove it. Recorded here for the same
	// reason the dynamics are — the engraver is the only thing that knows
	// where it went.
	Tempos []TempoPos `json:"tempos"`

	// Dynamics are where the dynamics ended up, so one can be clicked.
	//
	// A dynamic is not where its note is. It is written under the staff, as
	// far down as that stretch of music needs it to be, and the engraver is
	// the only thing that knows how far that turned out to be. Without this
	// the editor could write an ff and then had no way to point at it: a
	// click under the staff found nothing, because everything it knew how to
	// find was on the staff.
	Dynamics []DynamicPos `json:"dynamics"`

	// Articulations are where the staccato dots, the accents and the
	// fermatas ended up, so one can be clicked.
	//
	// A mark on a note is not where the note is: it is drawn clear of the
	// notehead, the stem, the staff and whatever else is in the way, and
	// how far clear is not known until the music is on the page. Without
	// this a fermata could be written and never pointed at again.
	Articulations []ArticulationPos `json:"articulations"`

	// Markers are where the rehearsal marks ended up, so one can be
	// clicked.
	//
	// A rehearsal mark belongs to a bar rather than to any note in it, and
	// is written in a row above the music as far up as that bar needed —
	// so nothing on the page could be pointed at to reach one. Taking a
	// letter away meant finding the bar it was on, selecting a note in it
	// and asking the window to remove it.
	Markers []MarkerPos `json:"markers"`

	// Signs are where the segno, the coda, Fine and To Coda were drawn, and
	// the D.C. and D.S. directions at the end of their bars: everything
	// that sends the player somewhere. Boxed for the reason the letters
	// are — a click is how somebody says "this one", and a direction that
	// cannot be pointed at cannot be taken away.
	Signs []SignPos `json:"signs"`

	// Endings are the volta brackets, one box per bracket drawn, so the
	// bracket can be picked up and taken away by clicking it.
	Endings []EndingPos `json:"endings"`

	// TextMarks are where the words written on a note ended up, so a click
	// on them reaches them.
	//
	// The same reason as the dynamics, and the same shape of complaint:
	// words can be written beside a note and then there is no way back to
	// them, because they are not where the note is — they are as far above
	// or below the staff as that stretch of music pushed them, and only
	// the engraver knows how far that was. Written and then unreachable is
	// worse than not written.
	TextMarks []TextPos `json:"textMarks"`

	// Arcs are where the ties and the slurs were drawn.
	//
	// A curve belongs to the two notes at its ends and to neither of the
	// notes it arcs over, so nothing on the page could be clicked to reach
	// one: the only way to take a slur off was to select the notes under it
	// again and ask for the slur to go. The engraver is the only thing that
	// knows where the curve went — where a slur sits depends on the stems
	// of everything beneath it and on how high it had to climb to clear
	// them — so it says.
	Arcs []ArcPos `json:"arcs"`
	// StaffLines are the lines from one staff to another, so the editor
	// can let one be clicked. See drawStaffLines.
	StaffLines []StaffLinePos `json:"staffLines"`
	// Arpeggios are the rolled-chord signs' boxes, so one can be clicked.
	Arpeggios []ArpeggioPos `json:"arpeggios"`
	// Chords are the chord symbols' boxes, for the same reason: a symbol is
	// written on a line of its own above the staff, as far up as that
	// stretch of music pushed it, and the editor cannot point at one it
	// cannot find. Without this a click on "C7" found the empty air above
	// the notes, and the only way to change a chord was to select the bar
	// under it and know that was how.
	Chords []ChordPos `json:"chords"`
}

// ChordPos is one chord symbol's box on the page, in staff spaces.
type ChordPos struct {
	Part    int `json:"part"`
	Measure int `json:"measure"`
	// Ref is the element it is written on, the same number the editor uses
	// to reach that element for anything else.
	Ref int `json:"ref"`
	// The box it occupies: x and y are its top left corner.
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	// Name is the symbol as it is written, and Frets its fingering where it
	// has one, so the editor can offer what is there when it is changed.
	Name  string `json:"name"`
	Frets string `json:"frets,omitempty"`
	// Lent says it was written on a chord staff not drawn here and is
	// printed over this staff for reading: it is changed where it was
	// written, so the editor does not offer to change it here.
	Lent bool `json:"lent,omitempty"`
}

// HairpinPos is one swell's box on the page, in staff spaces.
//
// Both ends are named, because taking a hairpin away means taking away both:
// a wedge with its start cleared and its end left behind is a hairpin that
// opens and never closes, and the engraver draws one of those to the end of
// the system.
type HairpinPos struct {
	Part    int     `json:"part"`
	Measure int     `json:"measure"`
	From    int     `json:"from"`
	To      int     `json:"to"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
	Kind    string  `json:"kind"`
	// Words says it is written as the word and a broken line, and Dashes
	// how long that line is — see model.Hairpin — so that the dialog that
	// changes the line can show what it is.
	Words  bool `json:"words,omitempty"`
	Dashes int  `json:"dashes,omitempty"`
}

// SpanPos is one line drawn between two notes, in staff spaces: where it
// is, and which elements it runs between.
type SpanPos struct {
	// Kind is what it is: "pedal", "glissando" or "octave". An octave line
	// gives only where it starts, From: it runs on from there to its end,
	// which may be systems away.
	Kind    string  `json:"kind"`
	Part    int     `json:"part"`
	Measure int     `json:"measure"`
	From    int     `json:"from"`
	To      int     `json:"to"`
	X1      float64 `json:"x1"`
	Y1      float64 `json:"y1"`
	X2      float64 `json:"x2"`
	Y2      float64 `json:"y2"`
}

// ArcPos is one tie or slur on the page, in staff spaces.
//
// The curve itself, not a box round it. A slur arcs over the music it covers,
// and a box enclosing it encloses all of that music too: a click anywhere
// near the notes under a slur would have found the slur. So the quadratic is
// given as it was drawn and a click is measured against the curve.
// StaffLinePos is a line from one staff to another where it was drawn:
// the elements at its two ends, by ref, and the line itself.
type StaffLinePos struct {
	From int     `json:"from"`
	To   int     `json:"to"`
	X1   float64 `json:"x1"`
	Y1   float64 `json:"y1"`
	X2   float64 `json:"x2"`
	Y2   float64 `json:"y2"`
}

type ArcPos struct {
	Part    int `json:"part"`
	Measure int `json:"measure"`
	// From and To are the notes at its two ends. To is 0 on the stub left
	// at a line break until the curve closes on a later system, at which
	// point the stub is told what it ran to.
	From int `json:"from"`
	To   int `json:"to"`
	// Step is which notehead of a chord a tie joins; a chord is tied
	// notehead by notehead, so the curve is not the chord's but one note's.
	// Only a tie has one, which is why Kind has to be read first.
	Step int `json:"step"`
	// Kind is "tie" or "slur".
	Kind string `json:"kind"`
	// The quadratic: both ends and the control point between them.
	X1 float64 `json:"x1"`
	Y1 float64 `json:"y1"`
	CX float64 `json:"cx"`
	CY float64 `json:"cy"`
	X2 float64 `json:"x2"`
	Y2 float64 `json:"y2"`
	// Flat is how far its shoulders are pushed out: see Curve.Flat. With
	// nothing here it is the parabola through the three points.
	Flat float64 `json:"flat,omitempty"`
}

// TremoloPos is one two-note tremolo's beams on the page, in staff spaces.
// ArpeggioPos is a rolled-chord sign as a box on the page, with the chord
// it rolls.
type ArpeggioPos struct {
	Part    int     `json:"part"`
	Measure int     `json:"measure"`
	Ref     int     `json:"ref"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
	Down    bool    `json:"down"`
}

type TremoloPos struct {
	Part    int `json:"part"`
	Measure int `json:"measure"`
	// From and To are the two notes it alternates between.
	From   int     `json:"from"`
	To     int     `json:"to"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Beams  int     `json:"beams"`
}

// TupletPos is one group's figure, and its bracket where it has one, as a
// box on the page in staff spaces.
//
// The box is only as wide as what is drawn. Over a beamed group that is
// the figure alone, a couple of spaces over the beam — not the width of
// the group, which would swallow every click on the notes under it.
type TupletPos struct {
	Part    int `json:"part"`
	Measure int `json:"measure"`
	// From and To are the first and last members of the group, so the
	// editor can name it the way it names any other run of notes.
	From   int     `json:"from"`
	To     int     `json:"to"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	// Figure is the number written over it, and Bracketed says the group
	// is drawn with one rather than relying on its beam.
	Figure    int  `json:"figure"`
	Bracketed bool `json:"bracketed,omitempty"`
}

// TempoPos is one tempo marking's box on the page, in staff spaces.
type TempoPos struct {
	// Measure is the bar it is written over. A marking at bar zero is the
	// score's own tempo, which belongs to the piece and is not a change.
	Measure int     `json:"measure"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
	Label   string  `json:"label"`
}

// DynamicPos is one dynamic's box on the page, in staff spaces.
type DynamicPos struct {
	Part    int `json:"part"`
	Measure int `json:"measure"`
	// Ref is the element the dynamic is written on, the same number the
	// editor uses to reach that element for anything else.
	Ref int `json:"ref"`
	// The box the letters occupy: x and y are its top left corner.
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	// Name is the dynamic as the editor spells it, "ff" and the like — or
	// as it was written by hand, "mp-f".
	Name string `json:"name"`
	// Plays is how loud a marking written by hand sounds, as the editor
	// spells the dynamics. Empty for a standard marking, which sounds as
	// it reads.
	Plays string `json:"plays,omitempty"`
}

// ArticulationPos is one articulation's box on the page.
type ArticulationPos struct {
	Part    int `json:"part"`
	Measure int `json:"measure"`
	// Ref is the element it is written on.
	Ref int `json:"ref"`
	// Name is the glyph it is drawn with, and Mark what the mark is
	// called — "staccato", "fermata" — which is what the editor says in
	// the status line and sends back to take it off.
	Name   string  `json:"name"`
	Mark   string  `json:"mark"`
	Above  bool    `json:"above,omitempty"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// MarkerPos is one rehearsal mark's box on the page.
type MarkerPos struct {
	Measure int `json:"measure"`
	// Repeat says this is the same letter written again further down a
	// large score, which is a copy of the mark and not another one.
	Repeat bool    `json:"repeat,omitempty"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Text   string  `json:"text"`
}

// SignPos is where a sign or a direction was drawn, and which it is.
type SignPos struct {
	Measure int `json:"measure"`
	// Kind is "sign" for the segno, the coda, Fine and To Coda, which are
	// written at the head of their bar, and "jump" for D.C. and D.S. and
	// their al Fine and al Coda forms, written at its end.
	Kind   string  `json:"kind"`
	Text   string  `json:"text"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	// AtEnd is true for a sign written at the end of its bar rather than
	// its head, so that the dialog that moves it can show where it is.
	AtEnd bool `json:"atEnd,omitempty"`
}

// EndingPos is where one volta bracket was drawn: the bars it covers and
// the number in it.
type EndingPos struct {
	Measure int     `json:"measure"`
	To      int     `json:"to"`
	Text    string  `json:"text"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
}

// TextPos is where one text mark was drawn, and what it says.
//
// It carries the mark itself as well as its box, so that the window that
// edits it can open on what is there rather than on an empty field: the
// words, what kind of writing they are, and which side of the staff they
// were asked for.
type TextPos struct {
	Part    int `json:"part"`
	Measure int `json:"measure"`
	// Ref is the element the words are written on, and Index which of that
	// element's texts this is — a note may carry more than one.
	Ref   int `json:"ref"`
	Index int `json:"index"`
	// The box the words occupy: x and y are its top left corner.
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`

	Text  string `json:"text"`
	Style string `json:"style"`
	// Runs is how the words are set, where they are set in anything, so
	// the window that edits them opens on what is there.
	Runs []model.Span `json:"runs,omitempty"`
	// Place is "above", "below", or empty where the kind of writing
	// decides.
	Place string `json:"place,omitempty"`
	// Align is "left", "centre" or "right" along the bar, or empty for
	// beside the note. See model.TextAlign.
	Align string `json:"align,omitempty"`
	// Dashes is the broken line after the words. See model.TextMark.Dashes.
	Dashes int `json:"dashes,omitempty"`
}

// Hit is one measure's region on the page, in staff spaces.
type Hit struct {
	Part    int     `json:"part"`
	Measure int     `json:"measure"`
	X0, X1  float64 `json:"-"`
	XMin    float64 `json:"x0"`
	XMax    float64 `json:"x1"`
	// StaffTop is the y of the staff's top line; a click's distance below it
	// gives the staff step, and the clef turns that into a pitch.
	StaffTop float64 `json:"staffTop"`
	// StaffLeft is the x where this staff's lines begin on the system the
	// bar is on, after the names and the bracket: what a drawing in the
	// margin is measured from. See model.Drawing.Margin.
	StaffLeft float64 `json:"staffLeft"`
	// StaffHeight is from that line to the bottom one. A staff of pitches
	// is four spaces; a tablature is as many as its strings need, set
	// further apart. Anything drawing a box round a staff has to be told
	// rather than assuming.
	StaffHeight float64 `json:"staffHeight"`
	Clef        string  `json:"clef"`
	// KeyChange and TimeChange say this bar carries a change of key or meter.
	// The editor offers to take one away only where there is one, rather
	// than offering always and failing when there is not.
	KeyChange  bool `json:"keyChange,omitempty"`
	TimeChange bool `json:"timeChange,omitempty"`
	// Fifths is the signature in force on this staff at this bar, counting
	// sharps positive and flats negative. It is this staff's written
	// signature and not the concert key, which on a transposing part is a
	// different number — and the written one is what the player in front of
	// you is reading, so it is what a picker should open showing.
	Fifths int `json:"fifths"`
	// Beats is how many beats the meter in force gives the bar, which is
	// what the grid laid over a bar to draw on is ruled by.
	Beats int `json:"beats,omitempty"`
	// Full says the bar already holds as much time as its meter allows.
	//
	// A click in the empty part of a full bar is not a click at the end of
	// the music — it is a click over something that is already sounding
	// there, because the drawn width of a whole-bar rest says nothing about
	// the four beats it lasts. Writing there appended, found the bar full
	// and sent the note into the next bar, which is how clicking one bar
	// wrote in the one beside it.
	Full bool `json:"full,omitempty"`
	// Repeat is the repeat sign the bar is drawn as, 1 or 2, and nought
	// for a bar of music. The bar has no notes on the page, so a click on
	// it picks the bar up: the sign is the thing there to copy or take away.
	Repeat int `json:"repeat,omitempty"`
	// FullVoices lists the lines of music on this staff that are themselves
	// as long as the meter allows.
	//
	// Full is about the bar, and on a staff two voices share that is not the
	// same question: one line can be full while the other has three beats
	// left in it. What decides where the next note goes is the line it is
	// being written on, not the bar around it.
	FullVoices []int `json:"fullVoices,omitempty"`
	// Ahead says this is the blank bar drawn past the end of the music,
	// which is somewhere to click and not a bar of the piece. Counting it
	// as one makes the score a bar longer than it is, and whoever is
	// counting then writes into a bar that only exists on their own staff.
	Ahead bool `json:"ahead,omitempty"`
	// Elements is what the measure already holds, with where each one landed.
	// A click needs this to tell "select that note" from "put a note here",
	// which is the difference between reading a score and writing one.
	Elements []ElementPos `json:"elements"`
}

// GracePos is where one small note landed, and which one it is.
//
// Index and Ord together are its address: the element it leans on, by its
// place in the bar, and its own place in that element's group. A grace note
// has no place of its own in a voice to be named by, which is the whole
// reason this type exists.
type GracePos struct {
	Part    int `json:"part"`
	Measure int `json:"measure"`
	Index   int `json:"index"`
	Ord     int `json:"ord"`
	// Ref is the element it leans on, for anything that works in refs.
	Ref   int     `json:"ref"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Width float64 `json:"width"`
	Step  int     `json:"step"`
	Last  bool    `json:"last,omitempty"`
}

// ElementPos is one element's place on the page.
// StripPos is the clickable band over one bar of one system.
type StripPos struct {
	Measure int     `json:"measure"`
	X0      float64 `json:"x0"`
	X1      float64 `json:"x1"`
	Top     float64 `json:"top"`
	Bottom  float64 `json:"bottom"`
}

// SystemPos is one system's vertical extent and which measures it holds.
type SystemPos struct {
	Top    float64 `json:"top"`
	Bottom float64 `json:"bottom"`
	// Staff is the top line of this system's first staff: where the music
	// begins, as against Top, which is where the room reserved for what is
	// written over it begins. The difference between them is what the next
	// pass measures.
	Staff float64 `json:"staff,omitempty"`
	// Left is where this system's staves begin across the drawing. What
	// stands in front of it is the staff names and the braces and brackets
	// that join the staves — the part of a strip a film holds still while
	// the music goes past.
	Left  float64 `json:"left,omitempty"`
	First int     `json:"first"`
	Last  int     `json:"last"`
	// StartsSection says a new movement begins with this system, so the
	// page it is on begins with it too.
	//
	// A section break is where the music starts afresh. Run on from the bar
	// before, the Presto of the Moonlight sonata began halfway along a
	// system that ends the Allegretto, in another key and another meter,
	// with nothing but a double barline to say so.
	StartsSection bool `json:"startsSection,omitempty"`
	// StartsPage says a page rule begins with this system, so a page
	// does, and Pages is the rule in force over it: how many systems go
	// on a page, and whether a page beginning with it is spread to its
	// foot. See model.PageRule.
	StartsPage bool           `json:"startsPage,omitempty"`
	Pages      model.PageRule `json:"pages,omitempty"`
}

// HeaderPos is a clef, key signature or meter at the head of a system.
type HeaderPos struct {
	Part int `json:"part"`
	// Measure is the bar this system starts at, which is where a change
	// clicked here takes effect.
	Measure int     `json:"measure"`
	Kind    string  `json:"kind"` // "clef", "key" or "time"
	X0      float64 `json:"x0"`
	X1      float64 `json:"x1"`
	Top     float64 `json:"top"`
	Bottom  float64 `json:"bottom"`
	// Change says this is a change written in the music, not the clef, key
	// or meter a system opens with: at the head of bar Measure, or, for a
	// clef, where At is set, in front of the note at that place in line
	// Voice of the bar. Clicking one picks it up, to change or take away.
	Change bool `json:"change,omitempty"`
	At     *int `json:"at,omitempty"`
	Voice  int  `json:"voice,omitempty"`
}

// BarlinePos is one drawn barline: which measure it closes, and where.
type BarlinePos struct {
	Part    int     `json:"part"`
	Measure int     `json:"measure"`
	X       float64 `json:"x"`
	Top     float64 `json:"top"`
	Bottom  float64 `json:"bottom"`
	Style   string  `json:"style"`
	// Anothers says the line is another staff's barline on this one, in a
	// score whose staves count in meters of their own: plain, it is drawn
	// dashed. It is what lets whoever clicks a line hidden on one staff be
	// offered the dashed line back by name, where "Single" was the only
	// way to ask and said nothing of the kind.
	Anothers bool `json:"anothers,omitempty"`
	// Before says the line stands in front of Measure rather than closing
	// it: the open repeat at the head of the first bar. See
	// model.Measure.OpenRepeat.
	Before bool `json:"before,omitempty"`
}

type ElementPos struct {
	// Ref is the element's number, shared with the drawn glyph and with
	// playback, so selecting, highlighting and sounding all agree.
	Ref int `json:"ref"`
	// Voice is which line of music on this staff it belongs to, counted
	// from zero. Zero for the only one, which is nearly always.
	Voice int `json:"voice"`
	// Index is the element's position within its own voice.
	//
	// Within its own voice, because that is the only index the model has
	// and so the only one an edit can be addressed by. It used to be the
	// position in the bar's drawing order — every voice flattened into one
	// list, column by column — and with a single voice the two are the
	// same number, which is why nothing ever showed it. With two they come
	// apart at the first note: a bar of four quarters over a held
	// semibreve draws as five, so the editor called the second quarter
	// "2", the server wrote at Voices[0][2], and that is the third. Every
	// click in a two-voice bar edited a different note, in silence.
	Index int     `json:"index"`
	X     float64 `json:"x"`
	// Y is the topmost notehead and Y2 the lowest; they differ only for a
	// chord, which a click may land anywhere within.
	Y  float64 `json:"y"`
	Y2 float64 `json:"y2"`
	// Width is how much room the element occupies, for hit testing.
	Width float64 `json:"width"`
	// At is where in its measure the element begins, as a fraction: 0 at the
	// opening barline and 1 at the closing one.
	//
	// Time, not distance. Notes are spaced proportionally — a whole note is
	// wider than a quarter but nowhere near four times as wide — so a
	// playback cursor that slides across a bar at a constant speed drifts
	// away from the notes it is supposed to be pointing at. Giving each
	// element the moment it sounds lets the cursor be drawn between them
	// instead, which is the only way it lands on the notes.
	At float64 `json:"at"`

	// Steps are the staff steps of the element's noteheads, lowest first. A
	// click at a step already here means that notehead; a click at any other
	// step in the same column means a note is being added to the chord, and
	// the editor cannot tell the two apart without knowing which are taken.
	Steps []int `json:"steps,omitempty"`
	// Alters are how far each of those noteheads is bent from the plain
	// letter, in semitones, in the same order — what the signature and the
	// written sign between them come to. Sent only where one of them is
	// bent at all, because most notes are not: without it an F sharp and an
	// F are the same note to anything reading this, and a fingering chart
	// asked for one hands back the other.
	Alters []int `json:"alters,omitempty"`
	// Kind is "note", "chord", "rest" or "symbol".
	Kind string `json:"kind"`
	// Chord is the chord symbol written over this element, where there is
	// one, and ChordFrets its fingering. The editor needs both to offer
	// what is already there when one is being changed — otherwise changing
	// C7 to C7♯9 means typing the whole thing again.
	Chord      string `json:"chord,omitempty"`
	ChordFrets string `json:"chordFrets,omitempty"`
}

// Defaults returns the engraving measurements a layout was drawn with, so a
// reader can tell a stem from a beam from a staff line by thickness.
func (l *Layout) Defaults() smufl.EngravingDefaults { return l.defaults }

// RefPos is where an element ended up.
type RefPos struct {
	X, Y  float64
	Staff float64 // y of the staff's top line
}

// Mode selects how the music is broken into lines.
type Mode int

const (
	// Paginated breaks the music into systems that fit a width and stretches
	// each to reach the margin. This is what printing needs.
	Paginated Mode = iota
	// Strip is the behaviour of gscore 0.0.9: one unbroken horizontal run of
	// music, never wrapped. It remains the better mode for editing, which is
	// why the program called itself non-page-oriented.
	Strip
)

// Options control one engraving run.
type Options struct {
	// MusicFont and ChordFont are the font the music is drawn in and the
	// face its chord symbols are set in, by name. Empty takes the score's;
	// see model.Score.MusicFont.
	MusicFont, ChordFont string

	Spacings Spacings
	Defaults smufl.EngravingDefaults
	Mode     Mode
	// LineWidth is how much room a system has, in staff spaces, between the
	// margins. Ignored in Strip mode.
	LineWidth float64
	// MaxBarsPerLine is the most bars a system holds, however many more
	// would fit; zero is as many as fit. Fewer still go on a line that
	// cannot hold this many, and a line break the writer put in wins.
	// Bars swallowed by a multi-measure rest are not counted: they draw
	// nothing, and the rest that stands for them is one thing to read.
	MaxBarsPerLine float64
	// ShowTitle draws the score's title block above the first system.
	ShowTitle bool
	// HideKeySignature leaves the signature off the head of the system,
	// for a picture of a key *change*: the naturals that cancel the old key
	// and the accidentals of the new one, without the old one printed again
	// beside them. The key picker is what wants it — it is showing what will
	// be written at that bar, not what the bar before it looks like.
	HideKeySignature bool

	// HideTimeSignature leaves the meter off, for a picture that is only
	// meant to show a clef and a key signature.
	HideTimeSignature bool

	// HideClef leaves the clef off as well, for a picture of something that
	// is not on the staff at all — a chord symbol being typed, where a
	// treble clef is most of the width and says nothing.
	HideClef bool
	// ShowPartNames writes each staff's name at the head of the system: the
	// full name on the first, an abbreviation on the rest, which is how a
	// conductor's score is laid out. On a single-staff piece it is noise, so
	// it is off unless asked for.
	ShowPartNames bool
	// ShowMeasureNumbers writes the bar number over the first measure of each
	// system. Rehearsing without them means counting from the beginning, so
	// they are on by default and the View menu takes them away. The editor
	// keeps its own idea of this in app.js, which has to agree with what
	// DefaultOptions sets here or the tick in the menu starts out lying.
	ShowMeasureNumbers bool
	// ShowTempoMark writes the metronome mark and the word that goes with it
	// above the first staff.
	ShowTempoMark bool

	// ShowBeatMarks draws an arrow over every beat of the music, on the top
	// staff of each system.
	//
	// What a metronome would be ticking on, shown. The speed is written once
	// at the head of the score and says nothing about where the beats fall in
	// any particular bar, which is exactly what somebody learning a syncopated
	// line or counting an odd meter needs to see: the second beat of a bar of
	// 7/8 is not where the eye guesses it is.
	//
	// A reading aid and not notation, so it is off by default and drawn in a
	// colour of its own. See beatmark.go.
	ShowBeatMarks bool
	// BeatMarkStyle is how far those marks reach: the arrows alone, or a
	// line or a band down every staff of the system as well. Nothing
	// without ShowBeatMarks. See BeatStyle.
	BeatMarkStyle BeatStyle

	// ColourNotes draws each notehead in a colour that says which note it
	// is, so that a reader who cannot yet name a line by looking at it can
	// read the music anyway. Off by default. See notecolour.go.
	ColourNotes bool
	// NoteColours is the colour per diatonic step, where ColourNotes is on.
	// Empty falls back to DefaultNoteColours, so turning the option on is
	// enough on its own.
	NoteColours NoteColours

	// RepeatMarkers writes the rehearsal letter again further down a large
	// score, over the top staff of each bracketed family.
	//
	// Because a cellist at the foot of a twenty-stave page cannot read a
	// letter eighteen staves up. Printed scores repeat the mark above each
	// choir for exactly that reason, and a conductor calling "from letter
	// M" is talking to the whole room.
	//
	// Nothing happens on a score with no groups, or where the only group
	// starts at the top staff — so a song, a lead sheet and a piano piece
	// are drawn as they always were, and the letter appears again only
	// where there is a page deep enough to need it.
	RepeatMarkers bool

	// MultiRests draws a run of bars in which every staff rests as one bar
	// with the count over it, instead of as that many empty bars.
	//
	// Off by default, and off in the editor: a bar that is not drawn cannot
	// be clicked in or written in, and the editor is where bars are written
	// in. It is the printed page that wants them — a player counting
	// fourteen empty bars is a player who loses count — so the print and
	// export dialogs ask for it there.
	MultiRests bool

	// RoomToWrite keeps the room the rest of a bar would take at the end of
	// a bar that is not full yet, instead of closing the barline up against
	// the last note written.
	//
	// For writing, not for printing. Two beats written into a bar of four
	// are two beats and a gap while they are being written — the gap is
	// where the next two go, and it is where the caret has to be put to
	// write them. Spaced by what is there, that gap is a sliver between the
	// last notehead and the barline, and putting the caret in it is aiming
	// at something a space wide. A printed score has no caret and no notes
	// to come, so a short bar there is short on purpose — a pickup, or the
	// last bar of a piece — and is printed as what it is.
	RoomToWrite bool

	// ShowHidden draws the notes and rests that are hidden, in grey, so
	// that the editor can show what is there to be picked up. A printed
	// page leaves them out, which is what hiding one means. And a barline
	// made invisible, likewise: see drawHiddenBarline.
	ShowHidden bool

	// WriteAhead draws one empty bar past the end of the music, so there is
	// somewhere to click to carry on writing.
	//
	// Without it the only way to add a bar is to fill the last one and let
	// the overflow make a new one, which means the place to click is a place
	// that is not there yet. The bar is drawn, not stored: it becomes real
	// when something is written in it, so a score does not pick up an empty
	// bar at the end just for having been looked at.
	//
	// Not after a final barline. The piece is over.
	WriteAhead bool
}

// DefaultOptions returns a sensible engraving setup.
func DefaultOptions() Options {
	return Options{
		Spacings:           DefaultSpacings(),
		Defaults:           smufl.DefaultEngraving(),
		Mode:               Paginated,
		LineWidth:          120,
		ShowTitle:          true,
		ShowTempoMark:      true,
		RepeatMarkers:      true,
		ShowMeasureNumbers: true,
		WriteAhead:         true,
	}
}

const (
	// staffLines is the usual five.
	staffLines = 5
	// staffHeight is the distance from the top line to the bottom, in spaces.
	staffHeight = staffLines - 1
	// middleStep is the staff step of the middle line, the pivot for stem
	// direction, from realize_area.c:605.
	middleStep = 4
	// restVoiceStep is how far a rest is moved off the middle of the staff
	// to keep out of the other voice's way where a staff is shared, in staff
	// steps. Two spaces, which puts a quarter rest of the upper voice on the
	// top line of the staff and the lower voice's on the bottom one — far
	// enough to read as belonging to its own line of music, and still inside
	// the staff.
	restVoiceStep = 4
	// stemLength is the standard stem, in staff spaces.
	stemLength = 3.5
	// dynamicDrop is how far below the bottom staff line a dynamic sits.
	dynamicDrop = 3.2

	// lyricDrop is how far below the bottom staff line the first verse is
	// written, and lyricLine the distance from one verse to the next.
	lyricDrop = 6.2
	lyricLine = 2.2
	// lyricGap is the room left between one syllable and the next, which is
	// also where the hyphen of a split word goes.
	lyricGap = 0.7
	// hyphenAir is the room left on each side of that hyphen, so that it
	// reads as standing between the two halves of the word rather than as
	// part of either of them.
	hyphenAir = 0.3
	// lyricSize is the type size words are set at, in staff spaces.
	lyricSize = 1.75
	// extendDrop is how far under a verse's baseline the line of a held
	// syllable is ruled, extendAir the room left between that line and the
	// words at either end of it, and extendLeast the shortest one worth
	// drawing — under that it reads as a mark on the word rather than as a
	// line running away from it.
	extendDrop  = 0.25
	extendAir   = 0.4
	extendLeast = 1.0
	// extendRoom is what a column asks for in the spacing when the syllable
	// in it is held there and nowhere else. A little more than extendLeast,
	// so that a system squeezed for width still has a line somebody can see
	// rather than one that falls under the length worth drawing and is lost.
	//
	// Asked for only where the note is not tied onward: a syllable held over
	// a tie has the whole of the sound to run through and wants nothing of
	// its own column.
	extendRoom = 1.4
)

// clefPitchOffset converts a pitch's diatonic index into a staff step, where
// step 0 is the bottom line and each step is half a staff space. For the
// treble clef, E4 sits on the bottom line: its diatonic index is 2, so the
// offset is -2. See model.Clef.Offset; a clef with a number on it puts its
// notes where the clef without one does, since the number says where they
// sound and not where they are written.
func clefPitchOffset(c model.Clef) int { return c.Offset() }

// clefChangeScale is how large a clef written inside a line is drawn, against
// the one at the head of a system, and clefChangeSize is the type size that
// comes to — in staff spaces, which is what a glyph's Size is measured in.
//
// Smaller, as every printed score draws it: the clef at the head of a staff
// tells you what the staff is, and one in the middle of a bar reminds you
// that it has changed. Drawn full size it reads as the start of something.
//
// Both, and not one used for both, because they are different quantities. A
// scale multiplies a width; a size is a height in spaces. Passing the scale
// where the size belonged asked for a clef four fifths of a staff space
// tall, which is a fifth of its proper height — on the page, a speck beside
// the rest it follows, which is why the clef changes at bars 70 to 73 could
// not be seen even though every one of them was drawn.
const (
	clefChangeScale = 0.8
	clefChangeSize  = 4 * clefChangeScale
)

// clefRefStep is the staff step the clef glyph's own origin sits on: the
// line it names.
func clefRefStep(c model.Clef) float64 { return float64(c.Step()) }

// StaffStep returns which line or space a pitch occupies: 0 is the bottom
// line, 8 the top. An accidental never moves it, which is why this reads
// DiatonicIndex and not MIDI.
func StaffStep(c model.Clef, p model.Pitch) int {
	return p.DiatonicIndex() + clefPitchOffset(c)
}

// stepY converts a staff step into a y offset from the staff's top line.
// staffNumber turns a drawn staff's position into its number in the score.
func (e *engraver) staffNumber(drawn int) int {
	if drawn >= 0 && drawn < len(e.origin) {
		return e.origin[drawn]
	}
	return drawn
}

func stepY(step float64) float64 { return staffHeight - step/2 }

/*
 * Staves that are not five lines of pitches
 */

// tabLineGap is how far apart the lines of a tablature staff are: a space,
// the same as any other staff's. A tab is an ordinary staff with a line for
// each string and numbers where the noteheads would be.
const tabLineGap = 1

// partLines is how many lines a part's staff has: five, or one per string
// where the part is written as tablature, or whatever the staff itself asks
// for — one line for a drum that has no pitch.
func partLines(p *model.Part) int {
	if n := p.Tab.Lines(); n > 1 {
		return n
	}
	if p.StaffLines > 0 && p.StaffLines < staffLines {
		return p.StaffLines
	}
	return staffLines
}

// partGap is the distance between those lines.
func partGap(p *model.Part) float64 {
	if p.Tab.Lines() > 1 {
		return tabLineGap
	}
	return 1
}

// partH is how tall a part's staff is, from its top line to its bottom one.
//
// A tablature staff is taller than a staff of pitches — six lines a space
// and a half apart rather than five a space apart — so the height is a
// property of the part and not a constant. Everything that places one staff
// under another, or measures how far a mark is outside one, asks for it.
func partH(p *model.Part) float64 {
	// A staff of fewer than five lines keeps the room a five-line staff
	// takes: the notes of a one-line drum staff sit around their line the
	// way any others do, and a staff given no height would have the next
	// one drawn through it.
	if n := partLines(p); n < staffLines && p.Tab.Lines() < 2 {
		return staffHeight
	}
	return float64(partLines(p)-1) * partGap(p)
}

// staffH is the height of the staff being drawn now.
//
// A staff ruled with fewer than five lines still takes the room of five —
// see partH — so what is measured from the staff is measured from the same
// place however many lines are drawn on it.
func (e *engraver) staffH() float64 {
	if e.lines < staffLines && e.lineGap == 1 {
		return staffHeight
	}
	return float64(e.lines-1) * e.lineGap
}

// PitchForStep is the inverse of StaffStep: which pitch is written at a staff
// position under a clef.
//
// It lives here, beside StaffStep, because the two have to agree exactly and
// the surest way to make them agree is for there to be one table. The editor
// used to keep a copy with a comment admitting as much.
func PitchForStep(c model.Clef, step int) model.Pitch {
	return model.PitchFromDiatonicIndex(step - clefPitchOffset(c))
}

// Engrave lays out a score.
func Engrave(s *model.Score, opt Options) *Layout {
	// Whatever this score asks to be engraved differently, applied here
	// rather than by each of the dozen callers that build Options. See
	// withScoreSettings.
	opt = withScoreSettings(s, opt)
	// Where the score is being written, the silences nobody wrote are
	// shown: see gap.go.
	gaps := gapView{score: s}
	if opt.ShowHidden {
		gaps = viewOfGaps(s)
	}
	lay := engraveView(gaps, opt, nil)
	// Again, knowing where the ink went. The room over each system was
	// reserved from a count of what might be written there; this is what
	// was. See room.go — it is worth a page or two on a song.
	if room := roomAbove(lay); len(room) > 0 {
		lay = engraveView(gaps, opt, room)
	}
	return lay
}

func engraveWith(s *model.Score, opt Options, room map[int]need) *Layout {
	return engraveView(gapView{score: s}, opt, room)
}

// engraveView engraves the score as the editor is shown it: see gapView.
func engraveView(gaps gapView, opt Options, room map[int]need) *Layout {
	s := gaps.score
	font := smufl.FontNamed(opt.MusicFont)
	face := smufl.TextFaceNamed(opt.ChordFont)
	e := &engraver{opt: opt, score: s, gaps: gaps, room: room, font: font, chordFace: face,
		pickup:   opensWithPickup(s),
		spans:    map[[2]int]*openSpans{},
		clefs:    map[*model.Part][]model.Clef{},
		versesOf: map[*model.Part]int{},
		lay: &Layout{Refs: map[int]RefPos{}, defaults: opt.Defaults,
			Font: font, ChordFace: face}}
	e.run()
	return e.lay
}

// clefAt is Part.ClefAt, answered from the run worked out once per part.
func (e *engraver) clefAt(p *model.Part, i int) model.Clef {
	run, ok := e.clefs[p]
	if !ok {
		run = p.Clefs()
		e.clefs[p] = run
	}
	if i < 0 || i >= len(run) {
		return p.ClefAt(i)
	}
	return run[i]
}

// keyAt is Part.KeyAt, which the engraver asks of every bar.
//
// Not cached the way the clefs are: KeyAt walks from the head of the part,
// which is cheap beside what the clefs cost because a key change is rare
// and a bar carries at most one.
func (e *engraver) keyAt(p *model.Part, i int) model.KeySignature {
	return p.KeyAt(i)
}

type engraver struct {
	opt   Options
	score *model.Score
	// font is the music font every glyph is measured in and drawn in.
	font *smufl.Font
	// chordFace is the face chord symbols are set in, nil for Times.
	chordFace *smufl.TextFace
	// barItems is everything on the staff in the bar being drawn, so that
	// a mark settled on one element can ask what sounds beside it in the
	// other voices. See slurAt, where a tie looks for its note.
	barItems []*placed
	// barLine is where the bar being drawn closes, for a mark that lasts
	// to the end of its last note: the pedal let up as the bar ends.
	barLine float64
	// openBeams is a beam written by hand that runs on past the barline,
	// waiting for the bar after to finish it. See carryBeams.
	openBeams map[beamLine]openBeam
	// breathsHeld is the breath marks waiting with such a beam, and the
	// barline each of their notes is before. See breathAt.
	breathsHeld map[*placed]float64
	// key is the signature in force as a bar is drawn, which a change
	// written inside that bar moves on. See drawMeasure.
	key model.KeySignature
	// pickup says the piece opens with an anacrusis, so that the bar after
	// it is bar one — see barNumber.
	pickup bool
	lay    *Layout
	// titleFrom and titleTo bracket the title block's own entries in
	// lay.Texts, so they can be put back on the canvas once its width is
	// known. See centreTitleBlock.
	titleFrom, titleTo int
	// hairpinRows hands out the lines hairpins are drawn on, so that two
	// that meet share one and two that do not are placed apart.
	hairpinRows int
	// lastDynamic is the dynamic the note being drawn has just queued, for
	// a hairpin beginning or ending on the same note. See dynamicAtHairpin.
	lastDynamic struct {
		p      *placed
		at     int // its index in waiting
		x0, x1 float64
	}
	// articMeasure is the bar whose marks are being drawn, so that an
	// articulation can say where it belongs.
	articMeasure int
	// accSpots is where each note's accidental goes in the bar being drawn,
	// worked out for every column of it at once. See planAccidentals.
	accSpots map[*model.Note]accidentalAt
	// barLeft and barRight are where the bar being drawn begins, after any
	// clef or key written at its head, and where its barline stands: the
	// edges a text mark is set against when it is aligned to the bar
	// rather than to its note.
	barLeft, barRight float64

	// sharedStaff says the bar being drawn has more than one line of music
	// on it, which changes what a stem is saying and so which side a tie or
	// a slur falls on. Set by setStemDirections, which is where the question
	// is already asked. See curveAbove.
	sharedStaff bool
	// inkIn is what the staves above drew on the staff being drawn: their
	// notes written across onto it. See clearOfCrossedIn.
	inkIn []crossSpan
	// crossIns is what the neighbouring staves write onto this one in the
	// bar being drawn, and when: see setStemDirections and crossedOver.
	crossIns []crossIn
	// room is how much space each system's ink actually took above its
	// staff, measured on a previous pass and keyed by the system's first
	// bar. Empty on the first pass, when there is nothing to go on but the
	// count.
	room map[int]need
	y    float64 // top line of the staff being drawn
	clef model.Clef
	// clefs is each part's clef bar by bar, worked out once. Asking the
	// part itself costs a walk from its first bar, and asking it for every
	// bar in turn makes laying out a long score quadratic: more than half
	// the time spent on Beethoven's ninth went there. A layout pass does
	// not change the score, so one pass down each part holds good for the
	// whole of it.
	clefs map[*model.Part][]model.Clef
	// multi is the run of silent bars that begins at a bar, where one does,
	// and multiHidden the bars those runs swallow: drawn as nothing at all,
	// because the bar before them is standing for them. Both are empty
	// unless the option asked for them. See multirest.go.
	multi       map[int]multiRest
	multiHidden map[int]bool
	// verses is how many lines of words go under each part, counted once.
	// Counting walks the whole part, and it was counted again for every
	// system on it.
	versesOf map[*model.Part]int
	// staffGlyphs is where in lay.Glyphs the staff being drawn begins, so
	// that a mark looking for the noteheads under it need not walk the
	// whole drawing to find them.
	staffGlyphs int
	// staffStrokes and staffQuads are the same for the strokes and the
	// beams. See clearOfStems.
	staffStrokes, staffQuads int
	// outsideSlur is the articulations a slur goes inside of rather than
	// round, by glyph, with where each is in lay.Articulations: an accent,
	// and any mark written past the end of its note's stem. See liftOutside.
	outsideSlur map[int]int
	// lineEnds is where each end of a line to another staff stands, on
	// the system being drawn. See drawStaffLines.
	lineEnds []lineEnd
	// lines and lineGap describe the staff being drawn: five lines a space
	// apart for ordinary music, one per string and wider for tablature.
	lines   int
	lineGap float64
	// tab is the tuning of the part being drawn, where it is written as
	// tablature, and nil where it is not.
	tab *model.Tablature
	// unpitched says the staff being drawn is read by position on a kit
	// rather than by pitch, so that nothing treats its noteheads as notes
	// with letters. See notecolour.go, which is the first thing that had
	// to care.
	unpitched bool
	// tabGaps are the pieces of this staff's lines that are not drawn,
	// because a fret number is sitting on them. They are collected as the
	// bars are drawn and used when the lines are ruled, which happens after.
	tabGaps []tabGap

	// cross is where this staff's neighbours are, for the notes written
	// on them. See crossstaff.go.
	cross crossContext

	// systemTop is where the top staff of the system being drawn begins,
	// and systemTopReach how far above it that staff's own ink and marks
	// went. Words written for the whole system go above that: a tempo
	// marking is read by everybody and is written once, at the top,
	// whatever staff it was typed on.
	systemTop, systemTopReach float64
	// systemTexts are the words for the whole system, kept back until
	// every staff of it has been drawn. See placeSystemTexts.
	systemTexts []pendingSystemText
	// beamed is where each beam ended up, by the first note of its group.
	//
	// The figure over a tuplet has to go clear of the beam, and only the
	// beaming knows where the beam went: it is drawn through the ends of
	// the outermost stems, which on a run spanning two octaves is nowhere
	// near a stem's length from the notes. Guessing from the highest
	// notehead put the 17 of the Rhapsody's opening run on top of its own
	// beam. See drawTuplet.
	beamed map[*placed]beamRun
	// scale is the size the engraver is drawing notes at, where one is full
	// size. Anything but one is a cue: see cue.go, which has the reasoning
	// and every measurement that reads this.
	scale float64

	// nextRef numbers elements in reading order. It starts at 1 so that zero
	// can mean "belongs to no element".
	nextRef int
	// gaps is the score as it is drawn where it is being written, with a
	// red rest in each of its gaps, and which rests those are. See gap.go.
	gaps gapView
	// partIndex is whose staff is being drawn, for the hit regions.
	partIndex int
	// staffLeft is where the staves of the system being drawn begin.
	staffLeft float64
	// staffMirrors says the staff being drawn shows another staff's music
	// rather than holding its own, so that what belongs over the pair and
	// not over each half of it is written once. See waitChord.
	staffMirrors bool
	// barIndex is which bar of it, for the same reason.
	barIndex int

	// origin maps a drawn staff back to its number in the score, which
	// differs from its position as soon as a staff is hidden.
	origin []int

	// chordRow is this staff's chord symbols, waiting for it to be finished
	// so that they can be written above whatever turned out to be on it.
	chordRow []pendingChord
	// lenders are the chord staves not drawn here, whose chord symbols the
	// top staff of each system prints instead; borrower is that staff on
	// the system being drawn. See borrowChords.
	lenders      []*model.Part
	lendersKnown bool
	borrower     *model.Part

	// sysFirst and sysLast are the first and last bars of the system being
	// drawn, and sysFinal says it is the last system of the piece.
	// headRepeat is the room at its head for an opening repeat the line
	// above ended on, and headRepeatX where that sign stands. See
	// repeathead.go.
	sysFirst, sysLast int
	sysFinal          bool
	headRepeat        float64
	headRepeatX       float64

	// stretch is how far the system being drawn is pulled out to reach the
	// margin. It belongs to the system rather than to any staff on it, which
	// is exactly why the barlines are placed from it.
	stretch float64

	// staffMark and staffTop are where the staff being drawn began, so that
	// its outline can be read at any point while it is being drawn — which
	// is what a slur needs: by the time one closes, everything it arcs over
	// has been drawn, and it has to clear all of it.
	staffMark mark
	staffTop  float64
	staffX0   float64
	staffX1   float64
	// staffSky is that staff's outline so far, and staffSkyAt how much of
	// the drawing has gone into it. See staffOutline.
	staffSky   *skyline
	staffInk   *skyline
	staffSkyAt mark
	// staffMusic is the ink without the slurs in it, for placing slurs
	// against.
	//
	// A slur is placed clear of what is under the phrase it covers, and a
	// slur already drawn was part of that — so in a bar of four voices,
	// each with a slur of its own, every slur cleared the one before it
	// and the fourth hung ten spaces below the staff. It dragged the two
	// hands of the piano apart for the whole system with it, leaving a gap
	// nothing appeared to be in. Bar 75 of the Rhapsody.
	//
	// Slurs crossing each other is ordinary in music of several voices;
	// slurs queueing underneath each other is not.
	staffMusic *skyline
	// crossInk is what this staff drew for its notes written across to a
	// neighbour, which the gap between the two is measured without. See
	// gapOutline.
	crossInk []crossSpan
	// crossShortAbove and crossShortBelow are how far short of room for
	// their beams the groups this staff writes across fell, towards each
	// neighbour. See noteCrossRoom.
	crossShortAbove, crossShortBelow float64
	// aboveSky is the finished outline of the staff above the one being
	// drawn, for the beams that climb up to it. See crossHeads.
	aboveSky *skyline
	// ownInk is this staff's ink without what it wrote across, so far,
	// and ownInkAt and ownInkSpan how much of the drawing and of crossInk
	// have gone into it. See ownGapInk.
	ownInk     *skyline
	ownInkAt   mark
	ownInkSpan int
	// slurCurve is which of lay.Curves are slurs, so they can be left out
	// of that outline.
	slurCurve map[int]bool
	// wordText and wordLine are which of lay.Texts and lay.Lines are the
	// words under the staff — the syllables, their hyphens and the lines
	// that hold a syllable on — so slurs can be placed without them.
	//
	// A slur under the notes was fitted against everything in its column,
	// and the syllable under its own first note is in that column: the
	// curve set off from the lyric line and climbed back up to the
	// notehead it ended on, while every other end — on a note with no
	// word of its own — stayed where it belonged. "La Mer", every slur of
	// it, each one beginning under the words and ending at a note. The
	// words are not in the slur's way: they are set below the staff at a
	// fixed drop, and nothing a slur does moves them.
	wordText map[int]bool
	wordLine map[int]bool

	// figStacks and figLines are the figured bass of the staff being drawn,
	// kept until it is finished, and figOpen the figures of each staff
	// still held past the bar they were written in. See figures.go.
	figStacks []figStack
	figLines  []figLine
	figOpen   map[int][]figHold
	// headingTop is where the heading of the movement about to be drawn
	// began, so that the system records its territory as starting there and
	// the page is cut above the heading rather than below it.
	headingTop float64
	// sections is, for each bar, the first bar of the movement it belongs
	// to. Worked out once. See sectionFrom.
	sections []int

	// numbers is the printed number of every bar, worked out once. See
	// BarNumbers, which is the one place the rule lives.
	numbers []int

	// polyBars is what the score's bars are to each staff of a
	// polymetric score, worked out once. See staffBars.
	polyBars map[*model.Part][]model.StaffBar
	// polyEdges is where each of those bars begins. See staffBeat.
	polyEdges []model.Duration

	// columns is how far left of the usual place each staff group's
	// symbol stands, so that a brace inside a bracket sits inside it
	// rather than across it. Worked out once. See groupColumns.
	columns []float64

	// tabShift is the transposition of the tab staff being drawn, so a
	// fret can be worked out from a printed pitch: a tuning says what
	// the strings sound and the note says what is printed.
	tabShift model.Transposition

	// marks is what is printed over each marked bar, worked out once.
	//
	// A rehearsal mark is stored as a place in a sequence rather than as
	// the letter, so what it is called depends on every mark before it —
	// which makes it a question about the whole score and not about the
	// bar. See Score.RehearsalMarks.
	marks map[int]string

	// waiting are the marks that go outside the staff and cannot be placed
	// where they are met.
	//
	// A dynamic, a hairpin, an octave line: each has to clear whatever else
	// is under or over that stretch of music, and what that is depends on
	// notes that may not be drawn yet — a hairpin is not even drawn until
	// the bar it closes in, which can be four bars later. So they are
	// collected as the staff is drawn and placed once it is finished, from
	// the staff outwards.
	waiting []waitingMark

	// collectBeats says the staff being drawn is the one the row of beat
	// marks goes over, and beatMarks is where those beats turned out to be.
	//
	// Collected as the bars are drawn, because only the drawing knows where
	// a beat landed: a bar is spaced by what is in it, so the third beat of
	// one bar and the third of the next are nowhere near the same fraction
	// of the way across them. Drawn once the staff is finished, which is
	// when there is an outline for the row to clear. See beatmark.go.
	collectBeats bool
	beatMarks    []float64
	// sysBeats is the beats of the system being drawn, for what is drawn
	// down its staves from them: where they are, where the foot of the
	// row of arrows is, and where the line ends. See drawBeatGuides.
	sysBeats                []float64
	sysBeatFoot, sysBeatEnd float64

	// ledgers are the ledger lines as they were drawn, so that one can be
	// pulled back off its neighbour once everything is placed. See
	// separateLedgers.
	ledgers []ledgerRun

	// spans holds the hairpins and octave lines that are open on each staff.
	// A spanner reaches from one note to another, which may be in a later
	// measure or on a later line, so it cannot be drawn where it starts: what
	// is open is carried along and drawn when it closes, or broken at the end
	// of the system and resumed on the next.
	// Keyed by staff and voice. A staff can carry two lines of music, and
	// each keeps its own slurs: a slur opened in the upper voice must not
	// be closed by the lower one reaching the end of its own phrase.
	spans map[[2]int]*openSpans
}

// openSpans are the spanners in progress on one staff.
type openSpans struct {
	hairpin *openSpan
	// Where the last hairpin on this staff ended, and the line it was
	// drawn on. A hairpin that begins exactly there is the other half of
	// one marking — a diminuendo running into a crescendo — and is drawn
	// on that same line rather than on one of its own.
	lastHairpinX   float64
	lastHairpinRow int
	hadHairpin     bool
	octave         *openSpan
	// slurs are the phrases open here, innermost last.
	//
	// A stack and not one curve, because more than one can be open at a
	// time: a long phrase with shorter ones inside it, which is how a wind
	// line is marked under a string legato, and a grace note slurred into
	// the note a phrase ends on. Held as a stack because slurs nest and do
	// not cross — a close takes the one opened most recently, which is the
	// innermost, and that is what a reader's eye does too.
	slurs []*openSpan
	trill *openSpan
	// gliss is the slide in progress, and pedal the sustaining pedal held
	// down. The pedal keeps the places it was changed at along the way, so
	// that the notch is drawn where the player is told to change it.
	gliss   *openSpan
	pedal   *openSpan
	notches []float64
	// tech is a hammer-on, a pull-off or a slide waiting for the note it
	// reaches. Unlike the others it is never written closed: it opens on
	// one note and closes on whichever note comes next, which is what
	// "5h7" means and is why there is nothing to mark on the 7.
	tech *techLink
	// ties are kept per notehead, keyed by the staff step they left. A
	// chord is tied notehead by notehead — every voice in it carries on
	// sounding — so one curve for the chord would be one curve short for
	// every note but the first.
	ties map[int]*openSpan
	// extends are the lines running out from a held syllable, keyed by the
	// verse each one belongs to. One per verse, because the verses are
	// separate lines of words and the same note can hold a syllable of one
	// while another is still handing them out.
	extends map[int]*openSpan
}

// openSpan is a spanner that has started and not yet finished.
type openSpan struct {
	x    float64 // where it began on this system
	kind model.HairpinKind
	// ref and part are the element it opened on and the staff it is on, so
	// that a hairpin drawn between two notes can be pointed at and taken
	// away again. A spanner belongs to no single note on the page, which is
	// why nothing in the music could be clicked to reach it.
	ref     int
	toRef   int
	part    int
	measure int
	amount  int    // octaves, for an octave line
	label   string // what is written over an octave line
	hidden  bool   // a pedal that plays and is not drawn
	// accidental is written small before the "tr" of a trill.
	accidental model.Accidental
	// row is the line this hairpin shares with whatever it meets, where it
	// meets anything. Zero is a hairpin standing on its own.
	row int
	// trimmedFrom is where a hairpin cut back to clear the dynamic it
	// begins on would have begun, trimmedAt where it begins instead — so
	// that one carried on to another system, which begins at the margin,
	// can be told apart — and startDyn that dynamic's place in the
	// waiting marks plus one, nothing where it was not cut back: undone if
	// what is left of it is too short. See dynamicAtHairpin.
	trimmedFrom, trimmedAt float64
	startDyn               int
	// words is a hairpin written as "cresc." or "dim." and a broken line,
	// and carried says this piece of it continues from an earlier system,
	// where the word was already written: the line goes on alone.
	words   bool
	carried bool
	dashes  int

	// y and above are where a slur or a tie left the note it started on,
	// and which side of the music it arcs over.
	y     float64
	above bool
	// sideFixed says the side above was asked for rather than worked out,
	// so nothing later turns the curve over. See slurAt.
	sideFixed bool
	// grace is a slur leaving a grace note for the note it leans on, which
	// is drawn as the short curve under the two and not as a phrase. See
	// slurAt.
	grace bool

	// step is which notehead of a chord a tie left from, so that taking the
	// curve away takes it off that note and leaves the chord's others tied.
	step int

	// stubs are the pieces of this curve already drawn and recorded on
	// earlier systems, by their place in the layout's arcs. A curve cut at
	// a line break does not yet know the note it runs to, and every piece
	// of it has to be clickable — so each is recorded as it is drawn and
	// told where it was going once the curve finally closes.
	stubs []int

	// voice is the line of music it belongs to. Ties are kept for the staff
	// rather than for the voice — see allVoices — so a tie waiting to be
	// closed has to know which voice's next note is the one that closes it.
	voice int

	// up and down count the stems of the notes a slur covers, including the
	// ones it starts and ends on.
	//
	// A slur goes on the side away from the stems, and which side that is
	// is a fact about the whole phrase and not about its first note. Taking
	// it from the first note put a slur on the stem side of every note but
	// one wherever a phrase began in a group beamed the other way, and then
	// it had to dive under the beam to clear it.
	//
	// Below only where every stem points up. Where they point both ways
	// there is no side away from them, and the answer every engraver gives
	// is above — Gould's rule in Behind Bars. Counted as a majority
	// instead, a phrase of mostly-up stems with a few down ones went below
	// and had to climb over the ones pointing the other way.
	up, down int

	// fromHi and fromLo are the top and bottom noteheads of the note the
	// slur began on, so that once the side is settled it can leave from the
	// right edge of that note.
	//
	// Of that note, and not of the whole phrase. A slur used to begin at
	// the outermost notehead anywhere under it, which is right for a flat
	// phrase and wrong for any other: the Presto of the Moonlight sonata
	// arpeggiates two octaves upward in a bar, so a slur drawn below it
	// started a tenth under its own first note and swept diagonally up
	// through the staff to the last one. The ends belong to their notes.
	// What is between them is the arch's business — see clearArch.
	fromHi, fromLo int

	// fromStemUp is which way the first note's stem went, and fromStemY
	// where it ended. A slur on the side the stems are on is drawn from
	// the stem rather than from the notehead — see slurAt — and by the
	// time the slur closes the note it began on is long gone.
	fromStemUp bool
	fromStemY  float64

	// rel is that same height measured from the top of its staff rather than
	// from the top of the whole drawing. A curve cut at a line break is
	// picked up on the next system, whose staff is somewhere else entirely;
	// without this the continuation was drawn from the height the curve left
	// the previous system at, which is one stroke down the length of the page.
	rel float64

	// holding says the sound a held syllable is sung on has not finished:
	// the note it was sung on is tied onward, so the line keeps running.
	// Cleared when the chain of ties ends, and then the line stops at the
	// end of the sound rather than at whatever comes next.
	holding bool
	// melisma says the syllable goes on past this sound into the next: the
	// note after this one in the same voice has no word of its own, so it
	// is sung on this syllable too and the line runs on under it. Known
	// ahead of time, because a line break has to decide whether to carry
	// the line to the margin before that note is placed.
	melisma bool
	// limit is where that sound ends, which is the right-hand edge of the
	// last column it occupies. The line never runs past it — a syllable is
	// held for as long as it is sung and not until the next one begins.
	limit float64
	// cross is the staff a tie's note is drawn on, where that is the one
	// next door: see tieInk.
	cross model.CrossStaff
	// ended says the file marked where the melisma ends, on a note still
	// tied onward: the line follows that sound to its end and no further,
	// whatever is sung after it.
	ended bool
}

// slot is one element's horizontal allocation within a measure.
// voiced is one element and which of the staff's voices it belongs to.
type voiced struct {
	el    model.Element
	voice int
	index int // the element's Ref
	// order is where it stands in its own voice.
	//
	// Not where it stands in the bar's drawing order, which is every
	// voice flattened into one column-by-column list and is what the
	// layout used to report. An edit names an element by the voice it is
	// in and its place in that voice, because that is how the model holds
	// it; the drawing order is an arrangement of the page and addresses
	// nothing. See ElementPos.Index.
	order int
}

// slot is one column of a measure: everything that starts at the same moment.
//
// A staff can carry more than one line of music — a held bass note under a
// moving part, two singers on one stave — and they are written across each
// other, not after each other. So a measure is laid out as a row of columns
// at the moments something starts, and every voice puts whatever it has at
// that moment into the same column. With one voice there is one element per
// column and this is the sequence it always was.
type slot struct {
	at    model.Duration // when in the bar, counted from its start
	elems []voiced
	lead  float64 // room before the noteheads that has to be added
	// tuck is room the noteheads want before them which may be found in
	// the gap that is already there rather than added to it: the
	// accidentals.
	//
	// An accidental belongs to its note and is read as part of it, so it
	// has to fit inside the note's own allocation rather than be given
	// room at the note's expense. Added, it pushes its note to the right
	// and the note reads late: four quarter notes with a sharp on the
	// third came out spaced 2.80, 4.45, 2.80, so a bar of four equal notes
	// said on the page that the third was longer than the others.
	//
	// What goes in is only what the gap before cannot already hold. The
	// gap is the duration's own space, which for anything but the shortest
	// values is mostly air: a quarter note gets 2.8 spaces and its
	// notehead is 1.18 of them, so a sharp fits in what is left and costs
	// nothing.
	tuck float64
	// flag is how far right of the column the ink reaches for a flag,
	// measured from the notehead like everything else here. A flag is as
	// much a part of its note as a dot is, and the gap it stands in is
	// not air for the next note's accidental to tuck into. See columnInk.
	flag  float64
	width float64 // how wide the column is
	// least is the width the column cannot go below: the flag's ink, the
	// words under it, the narrowest a note is ever set. A system pressed
	// into a line is pressed only in what is above this. See squeezeOf.
	least float64
}

// measureBox is a measure with its computed widths.
type measureBox struct {
	m     *model.Measure
	index int
	// gap is how much of the first voice is the red rest of a gap, which
	// is drawn in the bar and is not in it: see gap.go.
	gap     model.Duration
	slots   []slot
	ideal   float64
	minimum float64

	// ahead marks the empty bar drawn past the end of the music: somewhere
	// to click to carry on writing. It has no barline of its own and is not
	// numbered, because it is not a bar of the piece yet.
	ahead bool

	// aligned says the columns were set against the other staves' by
	// alignMoments, so that a key or clef written at its head is room the
	// other staves leave too. See drawSystem.
	aligned bool

	// change is the key or meter change written at the head of this measure,
	// and prefix how much room it takes. Music changes key in the middle of a
	// piece far more often than it starts in one, so this is not an edge
	// case to bolt on afterwards.
	change signatureChange
	prefix float64
}

// signatureChange is a new key or meter taking effect at a measure.
type signatureChange struct {
	key     *model.KeySignature
	from    model.KeySignature
	time    *model.TimeSignature
	clef    *model.Clef
	hasKey  bool
	hasTime bool
	hasClef bool
}

func (e *engraver) run() {
	sp := e.opt.Spacings
	e.y = sp.marginY()
	e.nextRef = 1
	e.scale = 1

	if e.opt.ShowTitle {
		e.titleBlock()
		// Leave room for whatever reaches above the first staff. A title set
		// at a fixed distance lands on the ledger lines of a high passage,
		// and these scales climb well above the staff.
		e.y += e.overhang()
	}
	e.layout()
	// After every bar is placed, because a drawing is measured from the
	// bars it crosses and not only the one it belongs to.
	e.drawDrawings()

	e.lay.Height = e.y + sp.marginY()
	// Whatever hangs below the last staff belongs on the page too. The
	// cursor moves down by staves and gaps, which does not know about a
	// dynamic three spaces under the bottom line or a hairpin under that —
	// so the drawing was taller than the layout said and the last staff's
	// dynamics were cut off by the edge.
	if low := e.lowestInk(); low+sp.marginY() > e.lay.Height {
		e.lay.Height = low + sp.marginY()
	}
	// Where the music itself stops, with the margin under it left out.
	//
	// The difference matters to whatever cuts the drawing into pages. The
	// margin at the foot of the drawing is not something to be printed: a
	// sheet has a margin of its own and the room is already set aside, so
	// counting this one against the page as well asks a sheet to hold two
	// of them. A part whose last system ended two spaces inside the paper
	// was pushed onto a second page by the white under it.
	e.lay.Content = e.lay.Height - sp.marginY()
	e.lay.Inset, e.lay.InsetTop = sp.Margin, sp.marginY()
	if e.lay.Width == 0 {
		e.lay.Width = e.opt.LineWidth + 2*sp.Margin
	}
	// Last, because it needs every ledger line on the page: which of them
	// crowd each other is not known until they have all been drawn.
	e.separateLedgers()
	e.centreTitleBlock()
}

// centreTitleBlock puts the title and the credit on the canvas that was
// actually drawn.
//
// The block is laid out first, before a note is placed, so it has nothing to
// go on but Options.LineWidth. In Strip mode that is not the width of
// anything: the music runs as far as it runs and the canvas is trimmed to
// it. A short piece came out with its title off to the right of centre and
// its composer hanging past the edge, cut off mid-name.
//
// In a paginated score the canvas is LineWidth plus the margins, so every
// sum below gives back exactly where the text already was.
func (e *engraver) centreTitleBlock() {
	sp := e.opt.Spacings
	// Nothing to centre in a strip: the header was set against the left
	// margin, which is a place that was known before the music was laid
	// out and does not move when more of it arrives.
	if e.opt.Mode == Strip {
		return
	}
	// The page, not the music. A piece of one short system is not drawn
	// across the whole line — the last system of a piece never is — and
	// the canvas ends where it does: centred on that, the title stood over
	// the first few bars and ran off the left of the paper, and the
	// composer was set at the end of the music instead of the margin.
	//
	// Nor a system that ran wider than the line: a bar that cannot be
	// pressed into it still has to go somewhere, and goes past the edge.
	// Centred on that, the title of an Altès solo wrapped to a phone
	// stood over the right half of the screen and its arranger was off
	// the edge of it.
	width := e.opt.LineWidth + 2*sp.Margin
	reach := 0.0
	for i := e.titleFrom; i < e.titleTo && i < len(e.lay.Texts); i++ {
		t := &e.lay.Texts[i]
		switch t.Anchor {
		case "middle":
			t.X = width / 2
			reach = math.Max(reach, t.X+e.drawnWidth(*t)/2)
		case "end":
			t.X = width - sp.Margin
			reach = math.Max(reach, t.X)
		}
	}
	// And the canvas reaches as far as they do, so that what is drawn on
	// screen from it has the composer on it and not past its right-hand
	// edge. No further: the width of a drawing is also how wide its music
	// came out, and a score with no header keeps the width it had.
	if reach > 0 && reach+sp.Margin > e.lay.Width {
		e.lay.Width = math.Min(width, reach+sp.Margin)
	}
}

// lowestInk is how far down the drawing actually reaches.
//
// Measured from what was drawn rather than worked out from what might have
// been: a renderer that has to know in advance about every kind of mark that
// can sit below a staff is a renderer that will be wrong the next time one is
// added.
func (e *engraver) lowestInk() float64 {
	low := 0.0
	at := func(v float64) {
		if v > low {
			low = v
		}
	}
	for _, g := range e.lay.Glyphs {
		// A glyph is drawn from its baseline, so its ink reaches below it.
		at(g.Y + 1)
	}
	for _, t := range e.lay.Texts {
		at(t.Y + t.Size*0.3)
	}
	for _, l := range e.lay.Lines {
		at(l.Y1 + l.Thickness)
		at(l.Y2 + l.Thickness)
	}
	for _, c := range e.lay.Curves {
		at(c.Y1 + c.Thickness)
		at(c.Y2 + c.Thickness)
		at(c.CY)
	}
	for _, c := range e.lay.Circles {
		at(c.Y + c.Radius + c.Thickness)
	}
	for _, q := range e.lay.Quads {
		for _, y := range q.Y {
			at(y)
		}
	}
	for _, sh := range e.lay.Shapes {
		for _, y := range sh.Y {
			at(y + sh.Thickness)
		}
	}
	return low
}

// layout lays every part out together, so that one system holds one staff per
// part and the same measure begins at the same x on all of them.
//
// This is what makes a score readable as lanes, the way NoteWorthy Composer
// shows it: the eye runs down a column and finds the same moment in every
// part. Engraving each part on its own, as the first version did, left the
// barlines at different places on every staff and the columns meaningless.
// headroom is how much space the marks written above the staff need.
//
// It is measured rather than reserved always: a score with no repeats and no
// octave signs should not be pushed down the page for marks it does not have.
// verses is how many lines of words are written under the staves, which is
// what the gap between systems has to clear.
func (e *engraver) verses() int {
	most := 0
	for _, p := range e.score.Parts {
		for _, m := range p.Measures {
			for _, v := range m.Voices {
				for _, el := range v.Elements {
					mk := marksOf(el)
					if mk == nil {
						continue
					}
					for _, ly := range mk.Lyrics {
						if ly.Verse > most {
							most = ly.Verse
						}
					}
				}
			}
		}
	}
	return most
}

// systemMarkRoom is how much room to leave over a system for everything
// written there.
//
// It adds the rows up rather than taking the largest of them, because they
// are stacked: a bar number over a letter over an octave line over a note on
// three ledger lines needs all four, and reserving the largest reserved one
// row for four things. The marks then spilled into the gap above, which is
// where the system before it is.
//
// The skyline places each one exactly, within the room reserved here; this
// only has to be enough. It is counted from the music rather than measured
// from it, because nothing has been drawn yet when the system's height is
// decided.
func (e *engraver) systemMarkRoom(parts []*model.Part, start, end int) float64 {
	var hasVolta, hasMark, hasOctave, hasText bool
	for _, p := range parts {
		for mi := start; mi < end && mi < len(p.Measures); mi++ {
			m := p.Measures[mi]
			hasVolta = hasVolta || m.Ending != nil
			hasMark = hasMark || m.Marker != "" || m.Sign != model.NoSign ||
				m.Jump != nil || m.Tempo != nil
			for _, v := range m.Voices {
				for _, el := range v.Elements {
					mk := marksOf(el)
					if mk == nil {
						continue
					}
					if mk.Octave != nil && mk.Octave.Amount > 0 {
						hasOctave = true
					}
					hasText = hasText || len(mk.Texts) > 0
				}
			}
		}
	}

	// What the music itself reaches above the top staff, which everything
	// else is stacked on.
	need := e.musicAbove(parts, start, end)
	if hasOctave {
		need += octaveRise - staffHeight + 2.0
	}
	if hasText {
		need += 2.4
	}
	if hasVolta {
		need += e.voltaHook() + 1.2
	}
	if e.opt.ShowMeasureNumbers && (start > 0 || e.opt.Mode == Strip) {
		need += measureNumberSize + 0.8
	}
	if hasMark {
		need += markRowHeight + 0.8
	}
	// Enough for the chord symbols and the rest even where none of the above
	// is present, which is what the fixed allowance used to give everybody.
	if need < 2.2 {
		need = 2.2
	}
	return need
}

// musicAbove is how far the notes of the top staff reach above it, in staff
// spaces: the ledger lines, and the stems and beams over them.
func (e *engraver) musicAbove(parts []*model.Part, start, end int) float64 {
	if len(parts) == 0 {
		return 0
	}
	p := parts[0]
	highest := staffHeight * 2 // the top line, in staff steps
	for mi := start; mi < end && mi < len(p.Measures); mi++ {
		clef := e.clefAt(p, mi)
		for _, v := range p.Measures[mi].Voices {
			for _, el := range v.Elements {
				switch n := el.(type) {
				case *model.Note:
					if st := headStep(clef, n); st > highest {
						highest = st
					}
				case *model.Chord:
					for _, cn := range n.Notes {
						// Not a note written on the staff below.
						if n.CrossOf(cn) != model.OnOwnStaff {
							continue
						}
						if st := headStep(clef, cn); st > highest {
							highest = st
						}
					}
				}
			}
		}
	}
	// Half a space per step above the top line, and room over the highest
	// note for a stem and whatever is written on its end.
	return float64(highest-staffHeight*2)/2 + 2.6
}

// What the marks under a staff need, each the height of the mark and the air
// over it. They are the figures from the places that draw them.
const (
	dynamicBand = 1.4 + 0.7
	hairpinBand = hairpinMouth + 0.6
	octaveBelow = octaveBand + 0.5
)

// marksBelow is the room a staff needs under it for the marks that go there.
//
// Counted from the model rather than measured, because a system's height is
// settled before anything in it is drawn. Over-reserving a little costs a
// little air; under-reserving puts a dynamic through the staff below.
//
// Only the kinds that are written under a staff: the dynamics, the hairpins
// that run between them, and an octave line below. The trill's wave, the
// volta and the rehearsal letters go above and are counted there.
//
// Bar by bar, and the worst bar wins. The three bands stack: a hairpin runs
// under the dynamics line and an octave line under that, so where all three
// are written at once the staff needs room for all three. Where they are not,
// it does not — and asking the question once over the whole stretch answered
// "a dynamic somewhere, a hairpin somewhere, an octave line somewhere", which
// over a long stretch is always yes to everything. The continuous strip is
// one system however long the piece is, so a single hairpin in bar 90 pushed
// the staves apart for all 131 bars of the Altes and left a hand's width of
// nothing under the opening.
func marksBelow(p *model.Part, start, end int) float64 {
	worst := 0.0
	for mi := start; mi < end && mi < len(p.Measures); mi++ {
		var dyn, hair, oct bool
		for _, v := range p.Measures[mi].Voices {
			for _, el := range v.Elements {
				m := marksOf(el)
				if m == nil {
					continue
				}
				if m.Dynamic != model.DynamicNone {
					dyn = true
				}
				if m.Hairpin != nil {
					hair = true
				}
				if m.Octave != nil && m.Octave.Amount < 0 {
					oct = true
				}
			}
		}
		room := 0.0
		if dyn {
			room += dynamicBand
		}
		if hair {
			room += hairpinBand
		}
		if oct {
			room += octaveBelow
		}
		if room > worst {
			worst = room
		}
	}
	return worst
}

// staffClearance is the air left between what one staff's music reaches down
// to and what the next one's reaches up to.
//
// Two spaces, which is a notehead and a little: enough that the two runs
// read as two, and that a stem or a slur on either has somewhere to go.
const staffClearance = 2.0

// staffReach is how far one staff's own notes climb above its top line and
// hang below its bottom one, in staff spaces.
//
// Ledger lines only: the stem of a note high above a staff points down,
// towards the staff it belongs to, and the stem of one below it points up,
// so neither reaches further into the gap than the notehead does.
func (e *engraver) staffReach(p *model.Part, start, end int) (above, below float64) {
	return e.staffReachIn([]*model.Part{p}, 0, start, end)
}

// staffReachIn is staffReach for one staff of a system, with the notes
// written across from one staff to the next counted where they are drawn.
//
// A note of the left hand's figure written up on the treble staff is a
// note on the treble staff. Read against its own staff's clef it was an E
// five spaces over the bass staff, and the gap was opened to make room for
// ledger lines nothing draws. So a note leaves the reach of the staff it
// belongs to when there is a staff for it to go to, and joins the reach of
// that staff, read against that staff's clef.
func (e *engraver) staffReachIn(parts []*model.Part, pi, start, end int) (above, below float64) {
	const topLine = staffHeight * 2 // the top line, in staff steps
	highest, lowest := topLine, 0
	// Where a staff carries more than one line of music the stems are
	// forced apart — the upper voice up, the lower down — so the outermost
	// notes carry their stems away from the staff rather than back into it.
	// With one voice a low note takes its stem upward and nothing hangs
	// below the notehead, which is why measuring noteheads alone was enough
	// until now and is not any more: a fugue's lower voice reached down to
	// the staff beneath it with a stem nothing had made room for.
	stemOut := 0.0
	p := parts[pi]
	// Where a note of staff from is drawn: on its own staff, on one of its
	// neighbours, or — for a staff with nothing on that side — at home.
	drawnOn := func(from int, m *model.Marks) int {
		if m == nil {
			return from
		}
		switch to := from; m.Cross {
		case model.OnStaffAbove:
			to--
			if to >= 0 {
				return to
			}
		case model.OnStaffBelow:
			to++
			if to < len(parts) {
				return to
			}
		}
		return from
	}
	// The notes of staff from that are drawn on this one, read against this
	// one's clef.
	walk := func(from, mi int, clef model.Clef) {
		if from < 0 || from >= len(parts) || mi >= len(parts[from].Measures) {
			return
		}
		for _, v := range parts[from].Measures[mi].Voices {
			for _, el := range v.Elements {
				var steps []int
				switch n := el.(type) {
				case *model.Note:
					if drawnOn(from, &n.Marks) == pi {
						steps = []int{headStep(clef, n)}
					}
				case *model.Chord:
					// Note by note: a chord split between staves
					// reaches each of them with the notes it writes
					// there.
					for _, cn := range n.Notes {
						m := model.Marks{Cross: n.CrossOf(cn)}
						if drawnOn(from, &m) == pi {
							steps = append(steps, headStep(clef, cn))
						}
					}
				}
				for _, st := range steps {
					if st > highest {
						highest = st
					}
					if st < lowest {
						lowest = st
					}
				}
			}
		}
	}
	for mi := start; mi < end && mi < len(p.Measures); mi++ {
		if len(p.Measures[mi].Voices) > 1 {
			stemOut = stemLength
		}
		clef := e.clefAt(p, mi)
		walk(pi-1, mi, clef)
		walk(pi, mi, clef)
		walk(pi+1, mi, clef)
	}
	return float64(highest-topLine)/2 + stemOut, float64(-lowest)/2 + stemOut
}

// marksOf gets an element's marks, or nil for one that carries none.
func marksOf(el model.Element) *model.Marks {
	switch e := el.(type) {
	case *model.Note:
		return &e.Marks
	case *model.Chord:
		return &e.Marks
	case *model.Rest:
		return &e.Marks
	}
	return nil
}

// writesAhead reports whether to draw the extra bar.
//
// Only while editing, which is what the continuous strip is for, and only
// while the music is unfinished: a final barline says the piece is over, and
// offering somewhere to write past it invites a bar nobody wants.
func (e *engraver) writesAhead(parts []*model.Part, count int) bool {
	if !e.opt.WriteAhead || e.opt.Mode != Strip || count == 0 {
		return false
	}
	for _, p := range parts {
		if count-1 < len(p.Measures) {
			switch p.Measures[count-1].RightBarline {
			case model.BarFinal, model.BarRepeatEnd, model.BarRepeatBoth:
				return false
			}
		}
	}
	return true
}

func (e *engraver) layout() {
	if len(e.score.Parts) == 0 {
		return
	}
	// A staff that mirrors another holds no music of its own: a guitar's
	// tablature is the staff above it written a second way, not a second
	// copy of it. It is drawn from the music it names, with everything
	// else — its own ruling, its own clef, its own tuning — its own.
	//
	// Substituted here, once, so that nothing downstream has to know:
	// every pass after this sees an ordinary staff with measures on it.
	all := make([]*model.Part, len(e.score.Parts))
	mirrors := make([]*model.Part, len(e.score.Parts))
	for i, p := range e.score.Parts {
		all[i] = p
		src := e.score.MusicOf(i)
		if src == p {
			continue
		}
		shown := *p
		shown.Measures = src.Measures
		all[i] = &shown
		mirrors[i] = src
	}

	// A hidden staff is left out of the drawing but not out of the score, so
	// it still claims its element numbers below. Skipping it entirely would
	// renumber everything after it, and playback numbers the same way — the
	// highlight would land on the wrong note on every staff under a hidden
	// one.
	var parts []*model.Part
	// Which staff of the score each drawn one is. The editor addresses a note
	// by the staff it is on, so a drawn staff has to carry its real number
	// and not its position among the ones that happen to be shown.
	var origin []int
	for i, p := range all {
		if !p.Hidden {
			parts = append(parts, p)
			origin = append(origin, i)
		}
	}
	if len(parts) == 0 {
		// Everything hidden is still a page, and showing nothing at all
		// would look like a program that had crashed.
		parts, origin = all[:1], []int{0}
	}
	e.origin = origin

	// Refs are claimed here, walking parts then measures, which is the order
	// playback walks in too.
	// Refs are claimed over every part in score order, hidden ones included,
	// so the numbering matches what playback walks.
	byPart := make(map[*model.Part][]measureBox, len(all))
	// Where each staff's elements were numbered from, so that a staff
	// mirroring it can claim the same numbers again rather than new ones.
	//
	// The numbering has to match the walk playback makes, and playback
	// walks the score — where a mirror holds nothing. Letting the mirror
	// take fresh numbers would push every staff below it out of step, so
	// the highlight would land on the wrong note. Claiming the same ones
	// is also what somebody would want anyway: the fret and the notehead
	// above it are one note, and clicking either picks up that note.
	refFrom := make(map[*model.Part]int, len(all))
	// Which staff each part is on the page, for the notes written on the
	// staff next door: "next door" means the staff drawn beside it, and a
	// hidden staff is not drawn. Measured against the same neighbours the
	// drawing will use, or the room reserved for a note is the room it
	// needed on a different staff.
	visible := make(map[*model.Part]int, len(parts))
	for vi, vp := range parts {
		visible[vp] = vi
	}
	for i, p := range all {
		var rows []measureBox
		clef := p.Clef
		was := e.nextRef
		if src := mirrors[i]; src != nil {
			if at, ok := refFrom[src]; ok {
				e.nextRef = at
			}
		} else {
			refFrom[p] = was
		}
		for mi, m := range p.Measures {
			if m.Clef != nil {
				clef = *m.Clef
			}
			e.clef = clef
			// Which staff a note is written on changes which line it
			// sits on, and that changes how much room its ledger lines
			// and its accidental need — so the measuring pass has to
			// know about it too. Only the clefs: nothing is drawn here,
			// so how far apart the staves are does not come into it.
			if vi, ok := visible[p]; ok {
				e.setCross(parts, vi, mi, 0, 0)
			} else {
				e.cross = crossContext{}
			}
			ch, w := e.signatureAt(p, mi)
			b := e.measureBox(p, m, mi)
			b.index = mi
			b.change, b.prefix = ch, w
			b.ideal += w
			b.minimum += w
			rows = append(rows, b)
		}
		byPart[p] = rows
		if mirrors[i] != nil {
			// Back to where the score's own numbering had reached: the
			// mirror consumed none of it.
			e.nextRef = was
		}
	}

	boxes := make([][]measureBox, len(parts))
	maxMeasures := 0
	for pi, p := range parts {
		boxes[pi] = byPart[p]
		if n := len(boxes[pi]); n > maxMeasures {
			maxMeasures = n
		}
	}

	// The bars of rest that are to be counted rather than drawn, worked out
	// before the bar past the end of the music is added: that one is not a
	// bar of the piece and has nothing to do with the counting.
	realBars := maxMeasures

	// Room to carry on writing, when the piece has not been declared over.
	if e.writesAhead(parts, maxMeasures) {
		for pi, p := range parts {
			b := e.measureBox(p, &model.Measure{Voices: []*model.Voice{{}}}, maxMeasures)
			b.index = maxMeasures
			b.ahead = true
			boxes[pi] = append(boxes[pi], b)
		}
		maxMeasures++
	}

	// The same moment at the same x on every staff. See alignMoments.
	for mi := 0; mi < maxMeasures; mi++ {
		e.alignMoments(boxes, mi)
	}

	// A measure is as wide as the part that needs the most room for it, and
	// that is two numbers rather than one: what the music would like, and
	// what it can be pressed into before the notes of one bar start
	// crowding the next. The first decides the spacing; the second decides
	// what a system may be asked to hold. See breakAt.
	widths := make([]float64, maxMeasures)
	least := make([]float64, maxMeasures)
	for mi := 0; mi < maxMeasures; mi++ {
		for pi := range parts {
			if mi >= len(boxes[pi]) {
				continue
			}
			if boxes[pi][mi].ideal > widths[mi] {
				widths[mi] = boxes[pi][mi].ideal
			}
			if boxes[pi][mi].minimum > least[mi] {
				least[mi] = boxes[pi][mi].minimum
			}
		}
		// The chords a chord staff not drawn here lends the top staff
		// need their room as much as its own do: a horn holding a whole
		// note under four changes is a bar spaced for one note and read
		// for four. See lentChordRoom.
		if len(parts) > 0 && mi < len(boxes[0]) {
			if need := boxes[0][mi].prefix + e.lentChordRoom(parts[0], mi); need > widths[mi] {
				widths[mi] = need
				if need > least[mi] {
					least[mi] = need
				}
			}
		}
	}

	// A run of silent bars takes the room of one sign, and the bars it
	// swallows take none: their columns collapse onto the end of the run,
	// so everything that places itself by a column — the barlines, the
	// brackets, the numbers — goes on working without knowing about any of
	// this.
	if e.opt.MultiRests {
		e.multi, e.multiHidden = planMultiRests(parts, realBars)
		for at, run := range e.multi {
			head := 0.0
			for pi := range parts {
				if at < len(boxes[pi]) && boxes[pi][at].prefix > head {
					head = boxes[pi][at].prefix
				}
			}
			widths[at] = multiRestWidth(run.count) + head
			// A sign of a fixed width is its own minimum: there is
			// nothing in it to press together.
			least[at] = widths[at]
			for i := at + 1; i < at+run.count; i++ {
				widths[i], least[i] = 0, 0
			}
		}
	}

	// One prefix width for all parts, so the music starts in the same column
	// however wide each part's own clef and key signature happen to be. It is
	// measured where the system begins, because a key change earlier in the
	// piece is restated at the head of every system after it.
	leadAt := func(at int) float64 { return e.leadWidth(parts, at == 0) }
	// prefixAt is all of it: the names, the bracket, and the widest staff's
	// clef, key and meter — so the music starts in the same column on every
	// staff of the system.
	prefixAt := func(at int) float64 {
		w := 0.0
		for _, p := range parts {
			if v := e.prefixWidth(p, at); v > w {
				w = v
			}
		}
		return w + leadAt(at)
	}
	prefix := prefixAt(0)

	if maxMeasures == 0 {
		// A part with no measures still has a clef and a key signature, and
		// drawing just those is what the key signature picker asks for.
		e.drawSystem(parts, boxes, widths, least, 0, 0, prefix, 0, 0, true, false)
		// There is no next system, so the gap that separates them is just
		// empty space under the staff.
		e.y -= e.opt.Spacings.SystemGap
		return
	}
	for start := 0; start < maxMeasures; {
		// A movement begins here: air, a rule across the page and its name,
		// so that what follows reads as another piece of music rather than
		// as more staves of the one above it.
		//
		// The first movement is headed too, where the file names it, but
		// without the air and the rule: it opens under the score's own
		// title block, which is separation enough and the only thing above
		// it.
		if e.opensSection(parts, start) || (start == 0 && sectionTitleAt(parts, 0) != "") {
			e.sectionHead(parts, start)
		}
		prefix = prefixAt(start)
		// A tie or a slur carried over from the system above has to come in
		// from somewhere, and the only room at the head of a system is room
		// that was asked for.
		carried := 0.0
		if e.carriedCurves() {
			carried = resumeRoom
		}
		// A coda begins a line of its own, set in from the margin: see
		// codaIndentAt. The room it is set in by is room the line has not
		// got for music.
		indent := e.codaIndentAt(parts, start)
		// An opening repeat the line above ended on is drawn at the head
		// of this one, after the meter and before anything carried in:
		// room the line has not got for music either. See repeathead.go.
		e.headRepeat = e.headRepeatRoom(parts, start)
		prefix += e.headRepeat
		n := e.breakAt(widths[start:], least[start:], prefix+carried+indent)
		// And never past the end of a movement: whatever follows a section
		// break begins a system of its own, in the strip as on the page.
		if to := e.sectionEnd(parts, start, maxMeasures); to-start < n {
			n = to - start
		}
		// And never past a coda, which begins a line of its own on the
		// page. See codaBefore.
		if to := e.codaBefore(parts, start, maxMeasures); to-start < n {
			n = to - start
		}
		// Nor past a page somebody asked to begin: a limit, like the coda,
		// and not a line break. The bars before it still fall into lines as
		// they fit; only the line that would run on over it is cut short.
		if to := pageBefore(parts, start, maxMeasures); to-start < n {
			n = to - start
		}
		// A line break the writer asked for. It may take bars off this
		// system or put more on it than would fit by themselves, which is
		// the whole point of asking: "four bars to this line" is said
		// about a line that would otherwise hold five.
		//
		// Not in the strip, which has no lines to end: a break there cut
		// the one run of music into a short system per line of the page,
		// each sitting under the last with nothing to its right.
		//
		// As far as the bars can be pressed together, and no further. Past
		// that the break is a limit, like the coda: the bars before it
		// fall into lines as they fit and the last of those ends at it.
		// MuseScore's line breaks are breaks and nothing more, and a file
		// out of it with one every twenty or thirty bars — an Altès solo
		// with seven in a hundred and thirty — had all twenty-two bars up
		// to its first drawn as one line, off the edge of the paper and
		// far off the edge of a phone.
		forced := false
		if to := e.breakBefore(parts, start, maxMeasures); to > start && e.opt.Mode != Strip {
			if e.squeezes(least[start:to], prefix+carried+indent) {
				forced = true
				n = to - start
			} else if to-start < n {
				n = to - start
			}
		}
		end := start + n
		last := end >= maxMeasures
		// The staves this system draws, which are all of them less a
		// divided section's own where it is not divided here — and the
		// score's numbering of them for just this system, since that is
		// what everything drawing them asks.
		drawn, drawnBoxes, numbers := systemStaves(parts, boxes, origin, start, end)
		e.origin = numbers
		e.drawSystem(drawn, drawnBoxes, widths, least, start, end, prefix+carried, carried, indent, last, forced)
		e.origin = origin
		if last {
			// The gap belongs between systems, not after the final one.
			// Leaving it there pads every score with empty space, which is
			// glaring when several are shown one under another.
			e.y -= e.opt.Spacings.SystemGap
		}
		start = end
	}
}

// systemStaves picks out the staves one system draws, with their measured
// bars and their numbers in the score.
//
// Every staff drawn anywhere is drawn on every system, except a divided
// section's own (see model.Part.Divisi): that one is on the systems where
// it has something to play, and left off the others. The Nachtlied's first
// violins divide for three bars in a piece of two hundred and twenty-seven;
// drawn everywhere, the second half of them was a staff of rests on every
// page. A system is never left with no staff at all.
func systemStaves(parts []*model.Part, boxes [][]measureBox, origin []int,
	start, end int) ([]*model.Part, [][]measureBox, []int) {

	keep := func(p *model.Part) bool {
		return !p.Divisi || playsIn(p, start, end)
	}
	all := true
	for _, p := range parts {
		if !keep(p) {
			all = false
			break
		}
	}
	if all {
		return parts, boxes, origin
	}
	var drawn []*model.Part
	var drawnBoxes [][]measureBox
	var numbers []int
	for i, p := range parts {
		if keep(p) {
			drawn = append(drawn, p)
			drawnBoxes = append(drawnBoxes, boxes[i])
			numbers = append(numbers, origin[i])
		}
	}
	if len(drawn) == 0 {
		return parts, boxes, origin
	}
	return drawn, drawnBoxes, numbers
}

// playsIn says whether a staff has anything but rests in bars [start, end).
func playsIn(p *model.Part, start, end int) bool {
	for mi := start; mi < end && mi < len(p.Measures); mi++ {
		for _, v := range p.Measures[mi].Voices {
			for _, el := range v.Elements {
				if _, rest := el.(*model.Rest); !rest {
					return true
				}
			}
		}
	}
	return false
}

// squeezes says whether bars at their narrowest go on one line, after
// prefix: how far a line break may press a system together.
func (e *engraver) squeezes(least []float64, prefix float64) bool {
	floor := prefix
	for _, w := range least {
		floor += w
	}
	return floor <= e.opt.LineWidth
}

// breakAt returns how many measures fit on one system.
// sectionHead writes the heading a new movement begins with.
//
// A rule and a name, with air either side of them. Without it the Presto of
// the Moonlight sonata began on the system under the Allegretto's last one
// and read as another staff of it — a line of music playing at the same
// time as the one above, which is what a system of staves means everywhere
// else in a score.
//
// The top of it is remembered, because the page is cut there: a heading
// printed at the foot of the page before its own movement is worse than no
// heading.
func (e *engraver) sectionHead(parts []*model.Part, at int) {
	sp := e.opt.Spacings
	if at > 0 {
		e.headingTop = e.y
		e.y += sectionAir

		// A rule in the editor's strip, where one movement follows another
		// down the same scroll and the eye has nothing else to go on. Not
		// on paper: a movement begins a page there, and the page is the
		// separation — a line ruled across the top of an otherwise empty
		// page says nothing the empty page did not.
		if e.opt.Mode == Strip {
			e.lay.Lines = append(e.lay.Lines, Line{
				X1: sp.Margin, Y1: e.y, X2: sp.Margin + e.opt.LineWidth, Y2: e.y,
				Thickness: e.opt.Defaults.StaffLineThickness,
			})
			e.y += sectionAir
		}
	}

	if name := sectionTitleAt(parts, at); name != "" {
		// Centred over the page where there is a page to centre it over; in
		// the editor's strip, which runs as wide as the music, at the
		// margin where the movement starts.
		x, anchor := sp.Margin+e.opt.LineWidth/2, "middle"
		if e.opt.Mode == Strip {
			x, anchor = sp.Margin, "start"
		}
		e.y += sectionTitleSize
		e.lay.Texts = append(e.lay.Texts, Text{
			S: name, X: x, Y: e.y,
			Size: sectionTitleSize, Anchor: anchor, Bold: true,
		})
		e.y += sectionAir
	}
}

// sectionTitleAt is what the movement beginning at a bar is called, from
// whichever staff carries it.
func sectionTitleAt(parts []*model.Part, at int) string {
	for _, p := range parts {
		if at < len(p.Measures) && p.Measures[at].SectionTitle != "" {
			return p.Measures[at].SectionTitle
		}
	}
	return ""
}

// How a movement's heading is set.
const (
	// sectionAir is the space above and below the rule, in staff spaces.
	sectionAir = 2.0
	// sectionTitleSize is the movement's name, smaller than the score's own
	// title: it names a part of the piece, not the piece.
	sectionTitleSize = 2.0
)

// sectionEnd is the first bar after start at which a movement ends, counting
// the bar itself — so a system beginning at start may run up to there and no
// further.
func (e *engraver) sectionEnd(parts []*model.Part, start, n int) int {
	for mi := start; mi < n; mi++ {
		for _, p := range parts {
			if mi < len(p.Measures) && p.Measures[mi].EndsSection {
				return mi + 1
			}
		}
	}
	return n
}

// breakBefore is where the writer asked this system to end, or start
// where they asked for nothing.
//
// The break is written on the bar that begins the new line, so what is
// looked for is the next one after this system's first — a break on the
// first bar of a system has already been obeyed by the system beginning
// there, and reading it again would make a line of no bars at all and
// then do it forever.
//
// Read from whichever staff carries it, the way a rehearsal mark is: a
// line of music is a line on every staff at once.
func (e *engraver) breakBefore(parts []*model.Part, start, n int) int {
	for mi := start + 1; mi < n; mi++ {
		for _, p := range parts {
			if mi < len(p.Measures) && p.Measures[mi].SystemBreak {
				return mi
			}
		}
	}
	return start
}

// codaIndent is how far a line that begins at the coda is set in from the
// margin, in staff spaces.
const codaIndent = 8

// codaBefore is the first bar after start that carries the coda sign, or n
// where none does: a system beginning at start runs up to there and no
// further, on the page.
//
// A coda is the tail of the piece, played after a jump from somewhere in
// the middle, and the page says so by setting it apart: it begins a line
// of its own, and the line is set in from the margin — see codaIndentAt.
// Every printed copy does both; a coda that started partway along a line,
// after the bar the player leaves from, was easy to miss and read as one
// more bar. Reported as "when we have a coda, I want a clean break from the
// previous bar to a new line and some left margin".
//
// A limit and not a break the writer asked for: the bars before it still
// break into lines as they fit, and only the last of those lines is cut
// short at the coda. Read as a forced break it dragged every bar from the
// head of the piece onto one line, twenty of them, to end at the coda.
//
// On the page only. The strip is one unbroken line of music, which is the
// point of it, and a coda does not break it.
func (e *engraver) codaBefore(parts []*model.Part, start, n int) int {
	if e.opt.Mode != Paginated {
		return n
	}
	for mi := start + 1; mi < n; mi++ {
		for _, p := range parts {
			if mi < len(p.Measures) && p.Measures[mi].Sign == model.Coda {
				return mi
			}
		}
	}
	return n
}

// codaIndentAt is the indent of the system beginning at a bar: the coda's,
// where the bar carries the coda sign and the music is on pages, and
// nothing otherwise. See codaBefore.
func (e *engraver) codaIndentAt(parts []*model.Part, at int) float64 {
	if at == 0 || e.opt.Mode != Paginated {
		return 0
	}
	for _, p := range parts {
		if at < len(p.Measures) && p.Measures[at].Sign == model.Coda {
			return codaIndent
		}
	}
	return 0
}

// opensSection says a bar is the first of a movement — the bar after one
// that ends a section — which is where a new page begins.
func (e *engraver) opensSection(parts []*model.Part, at int) bool {
	if at == 0 {
		return false // the first page is already a first page
	}
	for _, p := range parts {
		if at-1 < len(p.Measures) && p.Measures[at-1].EndsSection {
			return true
		}
	}
	return false
}

func (e *engraver) breakAt(widths, least []float64, prefix float64) int {
	if e.opt.Mode == Strip {
		return len(widths)
	}
	avail := e.opt.LineWidth - prefix
	if avail <= 0 || len(widths) == 0 {
		return 1
	}

	best, bestBad := 0, math.Inf(1)
	ideal, floor := 0.0, 0.0
	most := int(e.opt.MaxBarsPerLine)
	counted := 0
	for i := range widths {
		// No more bars to a line than the score allows. A bar that takes
		// no room is one a multi-measure rest swallowed and is not counted;
		// it joins the line below, after the loop.
		if widths[i] > 0 {
			if counted++; most > 0 && counted > most {
				break
			}
		}
		ideal += widths[i]
		floor += least[i]
		// Taking a bar the line would not hold at the width the music
		// asked for means pressing the whole system in, and that is on
		// offer only while every bar still clears its own minimum. The
		// question is asked here and not sooner because a line that fits
		// outright is not being squeezed and the minimum has nothing to
		// say about it — a bar whose minimum is its ideal, which is what
		// a bar thick with accidentals comes to, would otherwise be
		// refused a place it fitted in.
		if i > 0 && ideal > avail && floor > avail {
			break
		}
		// A bar that takes no room at all is one a multi-measure rest has
		// swallowed: its column collapsed onto the end of the run and it
		// draws nothing. It cannot make a line worse, and it must never
		// start one — so it goes wherever the bar before it went.
		//
		// Left to the badness alone it never did. The run's sign is the
		// best line this far, the bars after it score exactly the same,
		// and an equal score does not beat the best — so the system ended
		// at the sign and each swallowed bar was handed a system of its
		// own, with nothing on it. The alto flute's part came out as one
		// page of music and four of empty staves: fifty-three systems
		// holding one invisible bar each.
		if bad := lineBadness(avail, ideal); bad < bestBad || widths[i] == 0 {
			best, bestBad = i+1, bad
		}
		// Once the line is over-full, every further bar only makes it
		// worse, so there is nothing after this worth looking at.
		if ideal >= avail {
			break
		}
	}
	if best == 0 {
		best = 1 // a measure too wide for any line still has to go somewhere
	}
	// And the bars that take no room join the line before them however the
	// loop above ended. The usual case ends it early: a multi-measure rest
	// fills the line with its own sign, so the loop breaks out there and
	// never reaches the bars that sign swallowed.
	for best < len(widths) && widths[best] == 0 {
		best++
	}
	return best
}

// lineBadness is how far a system of this width is from the line it has to
// fill, as a number that counts stretching and squeezing the same way.
//
// The ratio on its own will not do, because it is not symmetrical: a line
// pulled out by a third is 1.33 and the same line pressed in by a third is
// 0.75, and comparing those two numbers directly says the second is further
// off. Their logarithms are 0.285 and 0.288, which is the answer anybody
// looking at the page would give — the two are as bad as each other.
func lineBadness(avail, width float64) float64 {
	if width <= 0 {
		return math.Inf(1)
	}
	return math.Abs(math.Log(avail / width))
}

// overhang is how far the music rises above the top staff line, in staff
// spaces, counting ledger lines and anything stemmed or marked upward.
func (e *engraver) overhang() float64 {
	highest := staffLines * 2 // the top line, in staff steps
	stemUp := false

	for _, p := range e.score.Parts {
		for mi, m := range p.Measures {
			clef := e.clefAt(p, mi)
			for _, v := range m.Voices {
				for _, el := range v.Elements {
					step, up, ok := topOf(clef, el)
					if !ok {
						continue
					}
					if step > highest {
						highest = step
						stemUp = up
					} else if step == highest && up {
						stemUp = true
					}
				}
			}
		}
	}

	// Steps are half a space each, measured from the bottom line.
	above := float64(highest-staffHeight*2) / 2
	if above <= 0 {
		return 0
	}
	// A ledger line and an articulation need room of their own, and a stem
	// pointing up needs its whole length.
	clearance := 1.0
	if stemUp {
		clearance += stemLength
	}
	return above + clearance
}

// topOf returns the highest staff step an element reaches and whether its stem
// points that way.
func topOf(c model.Clef, el model.Element) (step int, stemUp bool, ok bool) {
	switch n := el.(type) {
	case *model.Note:
		s := headStep(c, n)
		return s, n.Stem == model.StemUp || (n.Stem == model.StemAuto && s < middleStep), true
	case *model.Chord:
		if len(n.Notes) == 0 {
			return 0, false, false
		}
		// Its notes on this staff: those of a chord split between
		// staves that are written on another are that staff's to make
		// room for.
		var own []*model.Note
		for _, x := range n.Notes {
			if n.CrossOf(x) == model.OnOwnStaff {
				own = append(own, x)
			}
		}
		if len(own) == 0 {
			return 0, false, false
		}
		hi, lo := headStep(c, own[0]), headStep(c, own[0])
		for _, x := range own {
			v := headStep(c, x)
			if v > hi {
				hi = v
			}
			if v < lo {
				lo = v
			}
		}
		up := n.Stem == model.StemUp ||
			(n.Stem == model.StemAuto && (middleStep-lo) >= (hi-middleStep))
		return hi, up, true
	}
	return 0, false, false
}

func (e *engraver) titleBlock() {
	sp := e.opt.Spacings
	centre := sp.Margin + e.opt.LineWidth/2
	// A continuous strip has no page to centre on.
	//
	// The music runs as far as it runs, so the middle of it is wherever the
	// piece happens to end — half a mile to the right on a symphony — and
	// the title was drawn there, under a centring pass that cannot run
	// until the last bar is laid out. What that came to on the screen is a
	// score whose name appears when the engraving finishes, in a place
	// nobody is looking at.
	//
	// So in a strip everything in the header is set against the left
	// margin, where the music starts and where the eye already is, and it
	// is in its final place from the first line drawn.
	left := e.opt.Mode == Strip
	anchor, at := "middle", centre
	if left {
		anchor, at = "start", sp.Margin
	}
	e.titleFrom = len(e.lay.Texts)
	defer func() { e.titleTo = len(e.lay.Texts) }()
	id := e.score.Identity
	// A title runs to several lines as often as a credit does — a work, a
	// movement and a catalogue number, which is how a file written by hand
	// in another program arrives. They were drawn as one string and the
	// cursor moved by one line, so every line after the first was drawn on
	// top of the line beneath it and the subtitle landed in the middle of
	// the title.
	// No wider than the line the music is set on. A strip has no such
	// edge to keep to.
	room := e.opt.LineWidth
	if left {
		room = 0
	}
	e.creditLines(model.Spans(id.Title, id.TitleRuns), creditStyle{
		X: at, Anchor: anchor, Size: 2.6, Bold: true,
		Before: 3, After: 1.6, MaxWidth: room,
	})
	e.creditLines(model.Spans(id.Subtitle, id.SubtitleRuns), creditStyle{
		X: at, Anchor: anchor, Size: 1.5, Italic: true, After: 1.6,
		MaxWidth: room,
	})
	// A credit runs to several lines as often as not — words by one person,
	// music by another, arranged by a third — and they stack at the right
	// rather than running off the edge as one long line.
	right := creditStyle{
		X: sp.Margin + e.opt.LineWidth, Anchor: "end",
		Size: 1.5, Italic: true, After: 1.7,
	}
	if left {
		// Under the title rather than away at the other end of the roll:
		// the whole header reads as one block at the head of the strip.
		right.X, right.Anchor = sp.Margin, "start"
	}
	// The words on the left and the music on the right, level with each
	// other, which is how a song has been credited since songs were
	// printed: "Words by OTTO HARBACH and OSCAR HAMMERSTEIN IInd" against
	// "Music by RUDOLF FRIML". Two columns and not two lines — set one
	// under the other they read as a list of people rather than as the
	// two halves of a song.
	lyric := creditStyle{
		X: sp.Margin, Anchor: "start",
		Size: right.Size, Italic: right.Italic, After: right.After,
	}
	had := e.y
	if left {
		// A strip has one column and everything in it is set against the
		// left margin, so the three stack: the words, then the music, then
		// what was done to it.
		e.creditLines(model.Spans(id.Lyricist, id.LyricistRuns), right)
		e.creditLines(model.Spans(id.Composer, id.ComposerRuns), right)
		e.creditLines(model.Spans(id.Arranger, id.ArrangerRuns), right)
	} else {
		// The lyricist's column first, then back up to where it began so
		// that the composer starts level with it rather than under it.
		e.creditLines(model.Spans(id.Lyricist, id.LyricistRuns), lyric)
		words := e.y
		e.y = had
		e.creditLines(model.Spans(id.Composer, id.ComposerRuns), right)
		// The arranger goes under the composer, which is where a score
		// prints them: two people, two lines, the music before what was
		// done to it.
		e.creditLines(model.Spans(id.Arranger, id.ArrangerRuns), right)
		// Whichever column ran deeper decides where the music begins: a
		// lyricist named on three lines must not be written through by
		// the first system.
		if words > e.y {
			e.y = words
		}
	}
	if e.y != had {
		e.y += 0.3
	}
	e.drawTempoMark(sp.Margin)
	e.y += 2
}

// creditStyle is how one of the header's fields is set: where it sits, what
// it is anchored by, and the face and size a run of it takes when it asks
// for nothing of its own.
type creditStyle struct {
	X      float64
	Anchor string // "middle" for a title, "end" for a credit
	Size   float64
	Bold   bool
	Italic bool
	// Before is the air left above each line and After the air below it.
	Before, After float64
	// MaxWidth is the most a line may measure, in staff spaces; zero for no
	// limit. A line wider than that is set smaller to fit, and one that
	// would come out much smaller is broken in two first. See fitCredit.
	MaxWidth float64
}

// creditLines draws one header field, line by line and run by run.
//
// A line is drawn as several pieces where it is set in several styles —
// "Music by " and then a name in bold — and the pieces have to be placed
// one after another rather than each anchored where the line is, or they
// are drawn on top of each other. So the line is measured first: every run
// at its own size and face, added up, which gives the width and therefore
// where the left-hand edge of a centred or right-aligned line falls. After
// that each run is laid down at that point and the point moves on.
//
// The measurement is the same one the staff names and the rehearsal marks
// use, which is an average rather than the font's own metrics. A credit
// that comes out a little off centre is the cost; the alternative is
// carrying the text font's tables into the engraver for the four lines at
// the top of the page.
func (e *engraver) creditLines(runs []model.Span, st creditStyle) {
	for _, line := range e.fitCredit(creditSplit(runs), st) {
		if len(line) == 0 {
			continue
		}
		// Set smaller where the line is wider than the room for it.
		fit := 1.0
		if st.MaxWidth > 0 {
			if w := e.creditWidth(line, st); w > st.MaxWidth {
				fit = st.MaxWidth / w
			}
		}
		// The room a line of larger type needs, which is its own size and
		// not the size the field is usually set at.
		tallest := st.Size * fit
		for _, r := range line {
			if size := st.Size * r.Scale() * fit; size > tallest {
				tallest = size
			}
		}
		e.y += st.Before + (tallest - st.Size)

		text := Text{
			X: st.X, Y: e.y, Size: st.Size * fit, Anchor: st.Anchor,
			Bold: st.Bold, Italic: st.Italic,
		}
		// A line in one style is one piece of text, which is every line of
		// every score nobody has formatted by hand. Only a line that is
		// set in several carries its runs, and then the renderer puts them
		// one after another.
		if len(line) == 1 {
			r := line[0]
			text.S = r.Text
			text.Size = st.Size * r.Scale() * fit
			text.Bold = st.Bold || r.Bold
			text.Italic = st.Italic || r.Italic
			text.Colour = r.Colour
			text.Face = e.family(r.Family(), text.Bold, text.Italic)
		} else {
			for _, r := range line {
				text.S += r.Text
				text.Runs = append(text.Runs, TextRun{
					S:      r.Text,
					Size:   st.Size * r.Scale() * fit,
					Bold:   st.Bold || r.Bold,
					Italic: st.Italic || r.Italic,
					Colour: r.Colour,
					Face:   e.family(r.Family(), st.Bold || r.Bold, st.Italic || r.Italic),
				})
			}
		}
		e.lay.Texts = append(e.lay.Texts, text)
		e.y += st.After
	}
}

// creditWidth is how wide a line of a header field is drawn: every run at
// its own size and in its own face.
func (e *engraver) creditWidth(line []model.Span, st creditStyle) float64 {
	w := 0.0
	for _, r := range line {
		w += e.textWidth(r.Text, st.Size*r.Scale(), st.Bold || r.Bold,
			st.Italic || r.Italic, r.Family())
	}
	return w
}

// drawnWidth is how wide a piece of text is set: each run at its own size
// and face where it has runs, otherwise the whole of it in one.
func (e *engraver) drawnWidth(t Text) float64 {
	if len(t.Runs) == 0 {
		return e.textWidth(t.S, t.Size, t.Bold, t.Italic, t.Face)
	}
	w := 0.0
	for _, r := range t.Runs {
		w += e.textWidth(r.S, r.Size, r.Bold, r.Italic, r.Face)
	}
	return w
}

// minCreditFit is the smallest a header line is set at, as a share of its
// own size, before it is broken in two instead.
const minCreditFit = 0.75

// fitCredit breaks the lines of a header field that are too long for the
// room they have.
//
// A long title was set at its full size wherever it fell: centred over a
// short piece it ran off the edge of the paper, and the start of it was not
// printed. Most of the time setting it a little smaller is enough, and
// creditLines does that. Where it would have to shrink by more than a
// quarter it reads better as two lines, so a line of one style is broken at
// the space nearest its middle, and each half is then fitted on its own.
// A line set in several styles is left whole and only shrunk: breaking it
// would mean breaking a run, and a title formatted by hand is one somebody
// has already decided how to set.
func (e *engraver) fitCredit(lines [][]model.Span, st creditStyle) [][]model.Span {
	if st.MaxWidth <= 0 {
		return lines
	}
	var out [][]model.Span
	for _, line := range lines {
		if len(line) != 1 || e.creditWidth(line, st)*minCreditFit <= st.MaxWidth {
			out = append(out, line)
			continue
		}
		r := line[0]
		mid, cut := len(r.Text)/2, -1
		for i, c := range r.Text {
			if c == ' ' && (cut < 0 || abs(i-mid) < abs(cut-mid)) {
				cut = i
			}
		}
		if cut <= 0 {
			out = append(out, line)
			continue
		}
		a, b := r, r
		a.Text, b.Text = strings.TrimSpace(r.Text[:cut]), strings.TrimSpace(r.Text[cut+1:])
		out = append(out, []model.Span{a}, []model.Span{b})
	}
	return out
}

// creditSplit breaks a field's runs into lines, a line break inside a run
// splitting it in two, and drops the blank lines and the space around each
// line the way the header has always done.
func creditSplit(runs []model.Span) [][]model.Span {
	var out [][]model.Span
	var line []model.Span
	flush := func() {
		if len(line) > 0 {
			out = append(out, line)
			line = nil
		}
	}
	for _, r := range runs {
		parts := strings.Split(r.Text, "\n")
		for i, p := range parts {
			if i > 0 {
				flush()
			}
			if p == "" {
				continue
			}
			piece := r
			piece.Text = p
			line = append(line, piece)
		}
	}
	flush()
	// The space at the ends of a line is not drawn, and a line that is
	// nothing but space is not a line.
	for i, l := range out {
		if len(l) > 0 {
			l[0].Text = strings.TrimLeft(l[0].Text, " \t")
			l[len(l)-1].Text = strings.TrimRight(l[len(l)-1].Text, " \t")
		}
		out[i] = l
	}
	kept := out[:0]
	for _, l := range out {
		if strings.TrimSpace(model.PlainSpans(l)) != "" {
			kept = append(kept, l)
		}
	}
	return kept
}

// drawTempoMark writes the metronome mark and whatever word goes with it.
//
// "Moderately" and a quarter note equal to 140 are two different things and a
// chart often has both: the word says how it should feel and the number says
// how fast, and a player uses the first and a drummer with a click uses the
// second. They are written together at the left, above the first staff, which
// is where every printed score puts them.
func (e *engraver) drawTempoMark(x float64) {
	if !e.opt.ShowTempoMark {
		return
	}
	if strings.TrimSpace(e.score.Tempo.Text) == "" && e.score.Tempo.BPM <= 0 {
		return
	}
	e.y += 1.4
	if w := e.drawTempoAt(e.score.Tempo, x, e.y); w > 0 {
		e.noteTempoBox(0, e.score.Tempo, x, e.y, w)
	}
	e.y += 1.2
}

// drawTempoAt writes one tempo marking at a place on the page and says how
// wide it came out.
//
// Separated from the mark at the head of the score because the same marking
// is written twice over: once above the first bar, where it is part of the
// title block, and again over whichever bar changes speed. Drawing it in two
// places from one piece of code is what keeps "a tempo" at the last chorus
// looking like the mark at the top rather than like a different program.
func (e *engraver) drawTempoAt(t model.Tempo, x, y float64) float64 {
	// A marking kept off the page is not drawn at all, except in the
	// editor, which shows it in grey so it can be clicked and shown again.
	if t.Hidden {
		if !e.opt.ShowHidden {
			return 0
		}
		texts, glyphs, lines := len(e.lay.Texts), len(e.lay.Glyphs), len(e.lay.Lines)
		defer func() {
			for i := texts; i < len(e.lay.Texts); i++ {
				e.lay.Texts[i].Colour = hiddenColour
			}
			e.greyFrom(glyphs, lines)
		}()
	}
	text := strings.TrimSpace(t.Text)
	bpm := t.BPM
	// A speed that is played and not printed. See model.Tempo.Silent.
	if t.Silent {
		bpm = 0
	}
	if text == "" && bpm <= 0 {
		return 0
	}

	at := x
	if text != "" {
		e.lay.Texts = append(e.lay.Texts, Text{
			S: text, X: at, Y: y, Size: 2.0, Anchor: "start", Bold: true,
		})
		// Room between the word and the note that follows it. A metronome
		// mark set hard against the end of "Allegro moderato" reads as one
		// long word with a crotchet in the middle of it.
		//
		// Measured bold, because it is set bold. Measured roman, the word
		// was reckoned narrower than it is drawn and the note was put
		// nearly a space inside the room it needed: "Molto moderato" came
		// out with the crotchet over its last letter.
		at += boldWidth(text, 2.0) + tempoTextGap
	}
	if bpm > 0 && t.Parens {
		e.lay.Texts = append(e.lay.Texts, Text{
			S: "(", X: at, Y: y, Size: 2.0, Anchor: "start",
		})
		at += textWidth("(", 2.0) + 0.2
	}
	if bpm > 0 {
		// The note is the real glyph, not the letter it looks like: a
		// metronome mark written as "J = 140" is a program that gave up.
		//
		// One beat equalling another is drawn as two notes with the equals
		// sign between them and no number: the number is the same on both
		// sides, which is what the mark says. See model.Tempo.From.
		if !t.From.IsZero() {
			at += e.drawMetronomeNote(t.From, at, y)
			e.lay.Texts = append(e.lay.Texts, Text{
				S: "=", X: at + 0.45, Y: y, Size: 2.0, Anchor: "start",
			})
			at += 0.45 + textWidth("=", 2.0) + 0.45
		}
		at += e.drawMetronomeNote(t.Unit, at, y)
		if t.From.IsZero() {
			label := "= " + itoa(bpm)
			if t.Circa {
				label = "= c. " + itoa(bpm)
			}
			e.lay.Texts = append(e.lay.Texts, Text{
				S: label, X: at + 0.45, Y: y, Size: 2.0, Anchor: "start",
			})
			at += 0.45 + textWidth(label, 2.0)
		}
		if t.Parens {
			at += 0.2
			e.lay.Texts = append(e.lay.Texts, Text{
				S: ")", X: at, Y: y, Size: 2.0, Anchor: "start",
			})
			at += textWidth(")", 2.0)
		}
	}
	return at - x
}

// drawMetronomeNote draws the note of a metronome mark, dots and all, and
// says how wide it came out.
func (e *engraver) drawMetronomeNote(d model.Duration, x, y float64) float64 {
	at := x
	glyph, dots := metronomeGlyph(d)
	e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
		Name: glyph, X: at, Y: y, Size: 4,
	})
	at += e.font.Advance(glyph)
	// The dot is the one a note carries, not the metronome dot of the
	// font, which is drawn for a small mark and came out as a speck hard
	// against the notehead at this size: "♩ = ♩." read as "♩ = ♩". A gap
	// before it, as after a notehead on the staff.
	for i := 0; i < dots; i++ {
		at += metronomeDotGap
		e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
			Name: "augmentationDot", X: at, Y: y, Size: 4,
		})
		at += e.font.Advance("augmentationDot")
	}
	return at - x
}

// noteTempoBox records where a tempo marking was drawn.
//
// The y given is the baseline the words sit on, so the box starts above it:
// a click lands on the letters, not under them.
func (e *engraver) noteTempoBox(measure int, t model.Tempo, x, y, w float64) {
	label := strings.TrimSpace(t.Text)
	if t.BPM > 0 {
		if label != "" {
			label += " "
		}
		if !t.From.IsZero() {
			label += t.From.String() + " = " + t.Unit.String()
		} else {
			label += "= " + itoa(t.BPM)
		}
	}
	e.lay.Tempos = append(e.lay.Tempos, TempoPos{
		Measure: measure, X: x, Y: y - 1.6, Width: w, Height: 2.2,
		Label: label,
	})
}

// metronomeDotGap is the air between a metronome mark's note and its dot,
// in staff spaces.
const metronomeDotGap = 0.3

// tempoTextGap is the air between the words of a tempo marking and the note
// of the metronome mark after them, in staff spaces.
const tempoTextGap = 2.0

// metronomeGlyph picks the note a metronome mark is counted in.
func metronomeGlyph(d model.Duration) (string, int) {
	v, dots, ok := d.Written()
	if !ok {
		return "metNoteQuarterUp", 0
	}
	switch v {
	case model.DoubleWhole:
		return "metNoteDoubleWhole", dots
	case model.Whole:
		return "metNoteWhole", dots
	case model.Half:
		return "metNoteHalfUp", dots
	case model.Eighth:
		return "metNote8thUp", dots
	case model.Sixteenth:
		return "metNote16thUp", dots
	case model.ThirtySecond:
		return "metNote32ndUp", dots
	case model.SixtyFourth:
		return "metNote64thUp", dots
	}
	return "metNoteQuarterUp", dots
}

// leadWidth is the room in front of the clefs: the staff names, and the
// braces and brackets that join the staves.
//
// One function and not two. There were two — one working out where the
// music starts and one working out where the symbols go — and they agreed
// until the day they did not: nesting widened the second, the staves moved
// right and the clefs stayed where they were, printed through the brace.
// Anything that takes room in front of the staves belongs here, once.
func (e *engraver) leadWidth(parts []*model.Part, first bool) float64 {
	// The room a score keeps clear to the left of its staves comes first,
	// outside the names: see Spacings.LeftRoom.
	w := e.opt.Spacings.LeftRoom + e.labelWidth(parts, first)
	if len(e.score.Groups) > 0 {
		// The one column a score without nesting takes, and then the
		// extra the nesting needs: a brace inside a bracket stands in
		// its own column, and both have to fit in front of the staves.
		w += groupGap + bracketThickness + e.groupRoom()
	}
	return w
}

func (e *engraver) prefixWidth(p *model.Part, at int) float64 {
	sp := e.opt.Spacings
	w := 0.0
	switch {
	case e.opt.HideClef:
		// Nothing at the head but what the key and the meter add below.
		w += e.keyWidth(p, at)
	case p.Tab != nil:
		// The word TAB, and no key signature to follow it.
		w = e.tabClefWidth(p, sp)
	default:
		clef, _ := smufl.ClefGlyph(e.clefAt(p, at))
		w = sp.ClefBefore + e.font.Advance(clef) + sp.ClefAfter
		w += e.keyWidth(p, at)
	}
	shown := p.TimeAt(at)
	if e.score.Polymetric() {
		// The staff's own meter, where its own bar begins in one.
		t, ok := e.staffMeter(p, at)
		if !ok {
			return w
		}
		shown = t
	} else if e.opt.HideTimeSignature || !meterAt(p, at) ||
		!meterShown(p.TimeAt(at)) {
		return w
	}
	num, den, sym := smufl.TimeSignatureGlyphs(shown)
	if sym != "" {
		w += e.font.Advance(sym)
	} else {
		w += e.figuresWidth(shown, num, den)
	}
	return w + sp.AfterTimeSignature
}

// meterWidth is how far drawing a meter advances: the figures or the symbol,
// and the air after them. Nothing for one that is not drawn.
func (e *engraver) meterWidth(t model.TimeSignature) float64 {
	if !meterShown(t) {
		return 0
	}
	sp := e.opt.Spacings
	num, den, sym := smufl.TimeSignatureGlyphs(t)
	if sym != "" {
		return e.font.Advance(sym) + sp.AfterTimeSignature
	}
	return e.figuresWidth(t, num, den) + sp.AfterTimeSignature
}

// meterShown says whether a meter is drawn where it takes effect.
//
// A hidden one is not: it is in force, the bars are counted in it, and
// nothing about it reaches the page. See model.TimeHidden.
func meterShown(t model.TimeSignature) bool {
	return t.Symbol != model.TimeHidden
}

// meterAt says whether a system beginning at this bar writes the meter at
// its head.
//
// The clef and the key signature are repeated at the head of every system,
// because a player landing anywhere in the piece has to know them. The meter
// is not: it is written where the piece begins and wherever it changes, and
// nowhere else. Repeating it says "the meter changes here" to anybody
// reading, and it costs three staff spaces of every line it is printed on —
// which in a part is a bar every few systems.
// meterAt says whether the meter is printed at the head of a system.
//
// Never on a tablature. A tab says which fret to stop a string at, and a
// meter is not among the things it is answering: where a tab is printed
// under a staff of pitches — which is how a guitar part is nearly always
// printed — the meter is on the staff above and saying it twice over one
// line of music is saying it twice. A tab standing on its own leaves the
// count to the stems, which it keeps for exactly that reason.
//
// The one gate for both the room reserved and the drawing, so the two
// cannot disagree and leave a gap at the head of the staff where a meter
// was measured and never written.
func meterAt(p *model.Part, at int) bool {
	if p != nil && p.Tab != nil {
		return false
	}
	if at <= 0 {
		return true
	}
	return p.TimeAt(at) != p.TimeAt(at-1)
}

func glyphRunWidthIn(f *smufl.Font, names []string) float64 {
	w := 0.0
	for _, n := range names {
		w += f.Advance(n)
	}
	return w
}

// glyphRunWidth is glyphRunWidthIn in Bravura, the font a score is in unless it names another.
func glyphRunWidth(names []string) float64 { return glyphRunWidthIn(smufl.Default(), names) }

// glyphRunWidth is glyphRunWidthIn in the font this score is drawn in.
func (e *engraver) glyphRunWidth(names []string) float64 { return glyphRunWidthIn(e.font, names) }

// keyWidth is the room this part's key signature needs where the system
// begins, and none at all in a percussion clef: see keyAccidentalSteps.
func (e *engraver) keyWidth(p *model.Part, at int) float64 {
	if e.clefAt(p, at).IsPercussion() {
		return 0
	}
	return e.keySignatureWidth(p.KeyAt(at))
}

func (e *engraver) keySignatureWidth(k model.KeySignature) float64 {
	sp := e.opt.Spacings
	n := k.Fifths
	if n < 0 {
		n = -n
	}
	if n == 0 {
		return 0
	}
	glyph := "accidentalSharp"
	if k.Fifths < 0 {
		glyph = "accidentalFlat"
	}
	return float64(n)*(e.font.Advance(glyph)+sp.BetweenKeyAccidentals) + sp.AfterKeySignature
}

// measureBox computes an ideal and a minimum width for a measure, and claims
// clefLead is the room a change of clef needs in front of the note it is
// written before, and zero where there is none.
func (e *engraver) clefLead(c model.Clef) float64 {
	glyph, _ := smufl.ClefGlyph(c)
	return e.font.Advance(glyph)*clefChangeScale + e.opt.Spacings.ClefAfter
}

// keyLead is the room a change of key needs in front of the note it is
// written before, naturals to cancel the old one included.
func (e *engraver) keyLead(c model.Clef, from, to model.KeySignature) float64 {
	if e.opt.HideKeySignature {
		return 0
	}
	sp := e.opt.Spacings
	naturals, accidentals := keyChangeSteps(c, from, to)
	w := 0.0
	for range naturals {
		w += e.font.Advance("accidentalNatural") + sp.BetweenKeyAccidentals
	}
	if len(naturals) > 0 && len(accidentals) > 0 {
		w += sp.AfterKeyCancel
	}
	glyph := "accidentalSharp"
	if to.Fifths < 0 {
		glyph = "accidentalFlat"
	}
	for range accidentals {
		w += e.font.Advance(glyph) + sp.BetweenKeyAccidentals
	}
	if w > 0 {
		w += sp.ClefAfter
	}
	return w
}

// voiceShift is the room a column needs for a notehead that has to step
// aside, and zero where none does.
//
// The rule is separateColumn's, asked at the one moment when the answer can
// still be acted on: a third apart or more and two voices clear each other,
// closer than that and one of them moves — and so does one whose stem
// would run through the other. The stems are the ones flagRoom settled for
// the bar, which is how the drawing will settle them. They were guessed
// here from the voice's number and the note's own mark, and a note beamed
// to one that says which way to go follows it without saying so itself:
// room was booked for a step aside that the drawing, knowing better, did
// not take.
func (e *engraver) voiceShift(clef model.Clef, col slot, stems map[flagAt]int) float64 {
	type reach struct {
		lo, hi   int
		up, down bool
		ps       []*placed
	}
	byVoice := map[int]*reach{}
	var voices []int
	widest := 0.0
	for _, v := range col.elems {
		pl := e.placedOf(clef, v.el, col.at)
		if pl.rest != nil {
			continue
		}
		pl.voice = v.voice
		if w := e.noteheadWidth(pl.value); w > widest {
			widest = w
		}
		r, ok := byVoice[v.voice]
		if !ok {
			r = &reach{lo: pl.lo, hi: pl.hi}
			byVoice[v.voice] = r
			voices = append(voices, v.voice)
		}
		if pl.lo < r.lo {
			r.lo = pl.lo
		}
		if pl.hi > r.hi {
			r.hi = pl.hi
		}
		r.ps = append(r.ps, pl)
		if pl.value > model.Whole {
			up := stems[flagAt{voice: v.voice, order: v.order}] > 0
			r.up = r.up || up
			r.down = r.down || !up
		}
	}
	if len(voices) < 2 {
		return 0
	}
	// Highest first, by where the voices sit rather than by their numbering:
	// separateColumn moves them by that order, and the room booked here has
	// to be booked for the same thing it does.
	sort.SliceStable(voices, func(a, b int) bool {
		ra, rb := byVoice[voices[a]], byVoice[voices[b]]
		if ra.hi != rb.hi {
			return ra.hi > rb.hi
		}
		if ra.lo != rb.lo {
			return ra.lo > rb.lo
		}
		return voices[a] < voices[b]
	})
	for i := 1; i < len(voices); i++ {
		above, below := byVoice[voices[i-1]], byVoice[voices[i]]
		if !voicesClear(above.lo-below.hi, below.up, above.down) &&
			!e.oneHead(above.ps, below.ps, above.up, below.up) &&
			!e.oneStem(above.lo-below.hi, above.ps, below.ps,
				stemWay(above.up, above.down), stemWay(below.up, below.down)) {
			return widest
		}
	}
	return 0
}

// a Ref for each of its elements.
func (e *engraver) measureBox(p *model.Part, m *model.Measure, index int) measureBox {
	sp := e.opt.Spacings
	box := measureBox{m: m, gap: e.gaps.short[m]}

	// Everything every voice holds, with the moment it starts at.
	type entry struct {
		at   model.Duration
		v    voiced
		lead float64
		// tuck is room the note wants before it that may already be
		// there: see slot.tuck.
		tuck float64
		room float64 // what a flag needs, if this one has one
		// clef is the one in force where this element stands, which a bar
		// that changes clef partway through makes a question worth asking.
		// The accidentals of a column are measured against it.
		clef model.Clef
	}
	var entries []entry
	empty := true
	// Once for the bar, because which way a stem points — and so whether a
	// flag hangs over what comes next — is settled by every line on the
	// staff together.
	flags, stems := e.flagRoom(p, m, index)
	for vi, voice := range m.Voices {
		if voice == nil || len(voice.Elements) == 0 {
			continue
		}
		empty = false
		at := model.Duration{Num: 0, Den: 1}
		for i, el := range voice.Elements {
			entries = append(entries, entry{
				at: at,
				v:  voiced{el: el, voice: vi, order: i},
				// chordStepOut on this side too: a notehead that steps
				// left needs the room, and so does the accidental column,
				// which is drawn clear of the whole chord and moves left
				// with it.
				lead: e.graceLead(el) + e.chordStepOut(el) + e.arpeggioLead(el),
				// And the bracket closing a run of notes, which hangs
				// off the right of its note as a flag does.
				room: math.Max(flags[flagAt{voice: vi, order: i}], e.runBracketRoom(el)),
			})
			at = at.Add(el.Duration())
		}
	}
	// Into columns, earliest first. Stable, so that within a column the
	// voices stay in the order the score lists them — voice one above
	// voice two, which is what decides their stems.
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].at.Cmp(entries[j].at) < 0
	})
	// Room for the clefs written inside the bar, booked in the order they
	// are read rather than voice by voice, because that is the order they
	// are drawn in and one clef serves the whole staff.
	//
	// A change to the clef already in force draws nothing, so it needs no
	// room. Booking it anyway left a clef's width of white space in front
	// of the note it was written on.
	clef := e.clefAt(p, index)
	key := e.keyAt(p, index)
	for k := range entries {
		mk := marksOf(entries[k].v.el)
		if mk == nil {
			continue
		}
		if mk.Clef != nil && !e.opt.HideClef && *mk.Clef != clef {
			entries[k].lead += e.clefLead(*mk.Clef)
			clef = *mk.Clef
		}
		entries[k].clef = clef
		// And the same for a key turning partway through the bar, which
		// needs room for its naturals as well as its own accidentals.
		if mk.Key != nil && *mk.Key != key {
			entries[k].lead += e.keyLead(clef, key, *mk.Key)
			key = *mk.Key
		}
	}

	for i := 0; i < len(entries); {
		j := i
		col := slot{at: entries[i].at}
		colClef := entries[i].clef
		for ; j < len(entries) && entries[j].at.Cmp(col.at) == 0; j++ {
			en := entries[j]
			// A rest standing for a gap is not in the score and takes no
			// number: the numbers are the ones playback and the editor
			// count for themselves, from the score.
			if !e.gapRest(en.v.el) {
				en.v.index = e.nextRef
				e.nextRef++
			}
			col.elems = append(col.elems, en.v)
			col.lead = math.Max(col.lead, en.lead)
			col.tuck = math.Max(col.tuck, en.tuck)
			colClef = en.clef
			col.flag = math.Max(col.flag, en.room)
			col.width = math.Max(col.width, en.room)
		}
		// Two lines of music close enough to clash need room for the one
		// that steps aside. Booked here, before the column is placed,
		// because the step itself is taken when the noteheads are drawn and
		// by then there is nowhere to take it from: the lower voice stepped
		// left into whatever stood there, and at the start of a bar what
		// stands there is the barline. The Altes prints its bar 10 that way
		// — a chord of half notes written on top of the barline.
		col.lead += e.voiceShift(p.Clef, col, stems)
		// And room for the accidentals of everything sounding here, which
		// are set out in files together. Booked per note, the outer files
		// of a column whose signs step out were printed over whatever
		// stood before it. See planAccidentals.
		col.tuck = math.Max(col.tuck, e.columnAccidentalLead(colClef, col))
		box.slots = append(box.slots, col)
		i = j
	}
	// How wide each column is: the time from it to the next one, which for
	// one voice is simply the note's own length and lays out exactly as it
	// always did. A half note over two quarters spans two columns and is
	// given the room of both.
	// The words, before the columns are measured: a syllable is centred
	// under its notehead, so what two of them need is half of each and a
	// gap between — which is a wider thing than any note.
	words := make([]float64, len(box.slots))
	for i := range box.slots {
		words[i] = lyricRoom(box.slots[i])
	}
	// And the dynamics, which are centred under their notes the same way.
	dyns := make([]float64, len(box.slots))
	for i := range box.slots {
		dyns[i] = e.dynamicRoom(box.slots[i])
	}
	// And the chord symbols, measured here and spaced after the columns are,
	// because what a symbol needs depends on where the next symbol falls.
	names := make([]float64, len(box.slots))
	for i := range box.slots {
		names[i] = e.chordRoom(box.slots[i])
	}
	for i := range box.slots {
		col := &box.slots[i]
		span := model.Duration{Num: 0, Den: 1}
		if i+1 < len(box.slots) {
			span = box.slots[i+1].at.Sub(col.at)
		} else {
			// Nothing follows, so the longest thing starting here decides.
			for _, v := range col.elems {
				if d := v.el.Duration(); d.Cmp(span) > 0 {
					span = d
				}
			}
		}
		least := sp.MinNote
		if col.width > 0 { // a flag already claimed more than the minimum
			least = math.Max(least, col.width)
		}
		// And a stepped notehead, which is a notehead more than the least
		// whatever the line is squeezed to.
		if o := e.columnStepOut(col.elems); o > 0 {
			least = math.Max(least, sp.MinNote+o)
		}
		col.width = math.Max(e.spanWidth(span, col.elems), col.width)
		// The first of two stemless notes shaken against each other has
		// the strokes after it, between the two heads, and they need room
		// to read as an alternation rather than as a smudge between two
		// notes set side by side.
		if tremoloPairOpens(col.elems) {
			need := e.noteheadWidth(model.Whole) + tremoloPairRoom
			col.width = math.Max(col.width, need)
			least = math.Max(least, need)
		}
		// A note tied to the next has the tie between the two heads, and a
		// tie needs some length to read as one. Left to the note's own
		// width, a tie out of a short note was a tick a space long: three
		// of them stacked on a chord read as a smudge between two chords.
		if dots, ok := tieOpens(col.elems); ok {
			need := e.noteheadWidth(model.Quarter) + 2*tieGap + sp.TieRoom
			if dots > 0 {
				need += sp.DotToNote + float64(dots)*e.dotStep(sp)
			}
			col.width = math.Max(col.width, need)
			least = math.Max(least, need)
		}
		// A sung bar is spaced by its words where they are wider than its
		// notes. Spaced by the notes alone, "Our lit-tle dream cas-tle"
		// came out as one black word: eight syllables over eight eighth
		// notes, each syllable three times the width of the note under it.
		//
		// In the minimum as well as the ideal, because the minimum is what
		// a system squeezed for room comes down to, and syllables that
		// overlap are not a tighter setting of the music but an unreadable
		// one.
		if next := 0.0; words[i] > 0 || (i+1 < len(words) && words[i+1] > 0) {
			if i+1 < len(words) {
				next = words[i+1]
			}
			// A word broken across two notes has a hyphen between its
			// halves, and the hyphen needs somewhere to be. Spaced by the
			// plain gap, which is barely wider than the hyphen itself,
			// there was nowhere to put it that was not on top of one
			// syllable or the other — so it was drawn hard against the
			// second one. See hyphenAt.
			gap := lyricGap
			if hyphenAfter(*col) {
				gap = math.Max(gap, textWidth("-", lyricSize)+2*hyphenAir)
			}
			// And a syllable held on a note of its own has a line to run,
			// which needs somewhere to run in. Without the room the line
			// came out shorter than it was worth drawing and the hold
			// vanished off the page.
			if heldHere(*col) {
				gap = math.Max(gap, extendRoom+2*extendAir)
			}
			need := (words[i]+next)/2 + gap
			col.width = math.Max(col.width, need)
			least = math.Max(least, need)
		}
		// Two dynamics in one bar need room for both, and for the hairpin
		// running from one to the other where there is one. Spaced by the
		// notes alone, an fp on one beat and a pp two beats on left the
		// diminuendo between them a wedge a space and a half long, which
		// is an accent, not a diminuendo. The shortfall is taken here, in
		// the column before the second.
		if need, from, ok := e.dynamicsNeed(box.slots, dyns, i); ok {
			have, haveLeast := 0.0, 0.0
			for c := from; c < i; c++ {
				have += box.slots[c].width + box.slots[c+1].lead
				haveLeast += box.slots[c].least + box.slots[c+1].lead
			}
			col.width = math.Max(col.width, need-have)
			least = math.Max(least, need-haveLeast)
		}
		// What the accidentals need, less what the gap before them already
		// holds. See slot.tuck: an accidental is read as part of its note,
		// so it belongs inside the note's own allocation, and only what
		// will not fit there is added to the page.
		tuck := col.tuck
		if i > 0 {
			if air := box.slots[i-1].width - e.columnInk(box.slots[i-1]); air > 0 {
				tuck = math.Max(0, tuck-air)
			}
		}
		// Added to the lead rather than kept beside it, so that the one
		// number decides both how wide the measure is and where the
		// drawing puts the column. Two numbers for that is two numbers
		// that can disagree, and when they did the measure grew by the
		// room for the sharp while the notehead stayed where it was — so
		// the sharp, which is drawn backwards from its own notehead, was
		// printed through the notehead before it.
		col.lead += tuck
		col.least = least
		box.ideal += col.lead + col.width
		// The minimum keeps the whole of what the accidentals asked for.
		// A system squeezed for room has to open the gap rather than
		// print the sharp through the notehead before it.
		box.minimum += col.lead - tuck + col.tuck + least
	}
	// The chord symbols, now that the columns have their widths.
	//
	// A symbol is written from its own column's x and runs rightwards, so
	// what it needs is not room in its own column but room before the next
	// symbol — which may be several columns along. Hanging over the columns
	// between is right and is what every chart does; hanging over the next
	// name is not. So each symbol is measured against the distance to the
	// one after it, and whatever is missing is given to the last column it
	// reaches over, where it opens the gap in front of the next name
	// instead of pushing this one's own note off its beat.
	//
	// In the minimum as well as the ideal, for the lyrics' reason: two
	// chord names printed through each other are not a tighter setting of
	// the music, they are an unreadable one.
	for i := 0; i < len(names); i++ {
		if names[i] == 0 {
			continue
		}
		j := i + 1
		for j < len(names) && names[j] == 0 {
			j++
		}
		if j >= len(names) {
			break // nothing after it in this bar; the barline sees to it
		}
		have := 0.0
		for k := i; k < j; k++ {
			have += box.slots[k].width
			if k > i {
				have += box.slots[k].lead
			}
		}
		if short := names[i] + chordSymbolGap - have; short > 0 {
			box.slots[j-1].width += short
			box.slots[j-1].least += short
			box.ideal += short
			box.minimum += short
		}
	}
	// The last syllable of a bar needs its own half before the barline.
	if n := len(words); n > 0 && words[n-1] > 0 {
		box.ideal += words[n-1]/2 + lyricGap
		box.minimum += words[n-1]/2 + lyricGap
	}
	if empty {
		// An empty measure still needs room to be clicked into.
		box.ideal = sp.NoteBase * 2
		box.minimum = sp.NoteBase
	}
	// And a bar that is partly written keeps the room the rest of it would
	// take, so there is somewhere to put the caret for the notes to come.
	// Only in the ideal: it is room to write in, and a system short of
	// space should give it up before it crowds the music that is there.
	if e.opt.RoomToWrite && !empty {
		if bar := p.TimeAt(index).BarDuration(); !bar.IsZero() {
			if have := heldInBar(m); have.Cmp(bar) < 0 {
				box.ideal += e.spanWidth(bar.Sub(have), nil)
			}
		}
	}
	// The gap and the barline are part of what a measure occupies, so they
	// belong in its width. Leaving them out was the other half of the
	// overflow bug.
	left, right := e.barlineRoom(m.RightBarline)
	box.ideal += sp.BetweenMeasures + sp.AfterBarline + left + right
	box.minimum += sp.BetweenMeasures + sp.AfterBarline + left + right
	// And an open repeat in front of the music, where the bar has one of
	// its own: see openRepeatRoom.
	if m.OpenRepeat {
		box.ideal += e.openRepeatRoom()
		box.minimum += e.openRepeatRoom()
	}

	// The bar's last chord symbol ends inside its bar. The symbols before
	// it were measured against the next name; the last is measured against
	// the barline, and whatever it lacks the bar is given, at its last
	// column, so that the barline moves out past the name rather than the
	// name running over the barline. It used to be let over, and held off
	// only the next bar's first chord: "G#7#5(b9) G#7b5(b9) C#7" over a bar
	// of rests ran on across the barline into a bar that had no chord to
	// stop it. A chart keeps a bar's chords in the bar, and the bar is as
	// wide as that takes. In the minimum as well as the ideal, for the
	// reason given above: a name through a barline is not a tighter
	// setting, it is a wrong one.
	for i := len(box.slots) - 1; i >= 0; i-- {
		if names[i] == 0 {
			continue
		}
		rest := box.slots[i].width
		for k := i + 1; k < len(box.slots); k++ {
			rest += box.slots[k].lead + box.slots[k].width
		}
		rest += sp.BetweenMeasures + sp.AfterBarline + left + right
		if over := names[i] + chordSymbolGap - rest; over > 0 {
			last := &box.slots[len(box.slots)-1]
			last.width += over
			last.least += over
			box.ideal += over
			box.minimum += over
		}
		break
	}
	return box
}

// signatureAt works out what, if anything, is written at the head of a
// measure, and how wide it is.
//
// A key change is not only the new signature: the accidentals the old one had
// and the new one does not are cancelled with naturals first, which is why
// what came before has to be known here.
func (e *engraver) signatureAt(p *model.Part, index int) (signatureChange, float64) {
	var ch signatureChange
	if index < 0 || index >= len(p.Measures) {
		return ch, 0
	}
	m := p.Measures[index]
	// The first measure's signature is drawn in the system prefix, not here.
	if index == 0 {
		return ch, 0
	}
	sp := e.opt.Spacings
	w := 0.0

	// The clef comes first, because everything after it is read against it.
	if m.Clef != nil && !e.opt.HideClef && p.Tab == nil {
		ch.clef, ch.hasClef = m.Clef, true
		glyph, _ := smufl.ClefGlyph(*m.Clef)
		// Smaller than the one at the head of a system, the way a change of
		// clef inside a line is always printed: it is a reminder of what to
		// read by, not the start of a staff.
		w += e.font.Advance(glyph)*clefChangeScale + sp.ClefAfter
	}
	if m.Key != nil {
		ch.key, ch.hasKey = m.Key, true
		ch.from = p.KeyAt(index - 1)
		naturals, accidentals := keyChangeSteps(e.clefAt(p, index), ch.from, *m.Key)
		for range naturals {
			w += e.font.Advance("accidentalNatural") + sp.BetweenKeyAccidentals
		}
		if len(naturals) > 0 && len(accidentals) > 0 {
			w += sp.AfterKeyCancel
		}
		glyph := "accidentalSharp"
		if m.Key.Fifths < 0 {
			glyph = "accidentalFlat"
		}
		for range accidentals {
			w += e.font.Advance(glyph) + sp.BetweenKeyAccidentals
		}
		if w > 0 {
			w += sp.AfterKeySignature
		}
	}
	// A change of meter partway through, and not on a tab for the reason
	// meterAt gives.
	changeTo := m.Time
	if e.score.Polymetric() {
		changeTo = nil
		if t, ok := e.staffMeter(p, index); ok {
			changeTo = &t
		}
	}
	if changeTo != nil && !e.opt.HideTimeSignature && p.Tab == nil &&
		meterShown(*changeTo) {
		ch.time, ch.hasTime = changeTo, true
		num, den, sym := smufl.TimeSignatureGlyphs(*changeTo)
		if sym != "" {
			w += e.font.Advance(sym) + sp.AfterTimeSignature
		} else {
			w += e.figuresWidth(*changeTo, num, den) + sp.AfterTimeSignature
		}
	}
	if w > 0 {
		// A signature change is announced, not squeezed in: a little air in
		// front of it separates it from the bar it follows.
		w += sp.ClefBefore
	}
	return ch, w
}

// keyChangeSteps gives the staff steps of the naturals that cancel the old key
// and of the accidentals of the new one.
//
// Cancelling is not a matter of taste: going from three sharps to one flat,
// the two sharps that go away are written out as naturals, or a player reads
// them as still in force. Going from one sharp to three, nothing is cancelled
// because nothing was taken away.
func keyChangeSteps(c model.Clef, from, to model.KeySignature) (naturals, accidentals []int) {
	accidentals = keyAccidentalSteps(c, to.Fifths)

	// Same side of the circle and growing: nothing is lost, nothing cancels.
	old := keyAccidentalSteps(c, from.Fifths)
	sameSide := (from.Fifths >= 0) == (to.Fifths >= 0)
	keep := 0
	if sameSide {
		keep = len(accidentals)
	}
	if keep > len(old) {
		keep = len(old)
	}
	for _, step := range old[keep:] {
		naturals = append(naturals, step)
	}
	return naturals, accidentals
}

// accidentalLead is how much room an element needs to the left of its
// noteheads for the accidentals written on them.
//
// A chord needs this as much as a single note does, and for longer: three
// noteheads a second apart carry their accidentals in a column, not one on top
// of another. Taking the widest is enough for them not to collide with the
// music in front.
// columnAccidentalLead is the room a column's accidentals need in front of
// it: as wide as the files they are actually set out in.
func (e *engraver) columnAccidentalLead(clef model.Clef, col slot) float64 {
	var notes []*model.Note
	var steps []int
	for _, v := range col.elems {
		ns, ss := e.stepsOf(clef, v.el)
		notes, steps = append(notes, ns...), append(steps, ss...)
	}
	return e.accidentalLeadOf(notes, steps)
}

func (e *engraver) accidentalLead(clef model.Clef, el model.Element) float64 {
	return e.accidentalLeadOf(e.stepsOf(clef, el))
}

// stepsOf is the notes of an element, with the step each sits at read
// against clef: see chordSteps for a chord split between staves.
func (e *engraver) stepsOf(clef model.Clef, el model.Element) ([]*model.Note, []int) {
	switch n := el.(type) {
	case *model.Note:
		return []*model.Note{n}, []int{e.noteStep(clef, n)}
	case *model.Chord:
		return n.Notes, e.chordSteps(clef, n)
	}
	return nil, nil
}

// accidentalLeadOf is that room for a given set of notes.
func (e *engraver) accidentalLeadOf(notes []*model.Note, steps []int) float64 {
	sp := e.opt.Spacings
	width := func(n *model.Note) float64 {
		if n.Accidental == model.NoAccidental {
			return 0
		}
		w := e.font.Advance(smufl.AccidentalGlyph(n.Accidental))
		// Brackets round it reach further left again, and the room has to
		// be booked or they are printed over whatever stands there.
		if n.Parens {
			w += e.font.Advance("accidentalParensLeft") +
				e.font.Advance("accidentalParensRight")
		}
		return w
	}
	if len(notes) == 0 {
		return 0
	}
	// As wide as the signs are actually set out, which is as many files as
	// it took to keep them apart. Booked as the widest single sign, a
	// column whose accidentals step out into two or three files had the
	// outer ones printed over whatever stood before it. See
	// accidentalFiles.
	files := e.accidentalFiles(notes, steps)
	shifts := accidentalShifts(files, func(i int) float64 { return width(notes[i]) })

	widest := 0.0
	for i, n := range notes {
		k := files[i]
		if k < 0 {
			continue
		}
		reach := width(n)
		if k > 0 {
			reach += shifts[k]
		}
		if reach > widest {
			widest = reach
		}
	}
	// A notehead in brackets has its left bracket in front of it, and the
	// sign goes in front of that.
	bracket := 0.0
	for _, n := range notes {
		if n.Bracketed {
			bracket = e.bracketRoom()
			break
		}
	}
	// And a bracket opening a run of notes goes in front of all of it.
	bracket += e.runBracketLead(notes)
	if widest == 0 {
		if bracket == 0 {
			return 0
		}
		return sp.BeforeAccidental + bracket
	}
	return sp.BeforeAccidental + widest + sp.AccidentalToNote + bracket
}

// bracketGap is the air between a notehead and the bracket round it.
const bracketGap = 0.1

// bracketRoom is how far a notehead's left bracket reaches in front of it,
// and the right one past it.
func bracketRoomIn(f *smufl.Font) float64 {
	return f.Advance("noteheadParenthesisLeft") + bracketGap
}

// bracketRoom is bracketRoomIn in Bravura, the font a score is in unless it names another.
func bracketRoom() float64 { return bracketRoomIn(smufl.Default()) }

// bracketRoom is bracketRoomIn in the font this score is drawn in.
func (e *engraver) bracketRoom() float64 { return bracketRoomIn(e.font) }

// afterFlag is the air left between a flag and whatever is written next.
//
// Little, because a flag is a thin curl and not a block: it has to be seen to
// clear the next note, not to stand apart from it.
const afterFlag = 0.2

// flagClear is the further air left after a flag when the next notehead
// stands at the flag's own height.
//
// A flag is a curl hanging from the top of the stem, and most of what
// follows it is nowhere near: the next head is higher than the curl, or well
// below it, and afterFlag is all the room its tail needs. A head at the
// height of the tail is the other case — an eighth on the bottom line of
// the treble staff followed by the note a step above it, whose head sits
// exactly where the curl comes down — and there the thin end of the flag
// read as touching the head. Reported as "the first eighth note's flag
// collides with the second note".
const flagClear = 0.4

// flagAt names one element of a measure: which line of the staff it is
// written in, and where it stands in that line.
type flagAt struct{ voice, order int }

// flagRoom is how wide each element of a measure has to be for its flag.
// Zero for anything that carries no flag, which is most of a bar.
//
// A flag hangs off the right of the stem, and on an up-stem note the stem
// stands at the right edge of the head — so the note's ink reaches further
// right than its duration says, and a rule that only knows about durations
// sets the next notehead underneath the curl. Which notes those are is not
// known from one element either: an eighth in a run is beamed and has no
// flag at all, and a low one in a group of high ones has its stem turned
// down, where the flag hangs over the head it belongs to and asks for
// nothing. So the question is asked of the bar, the way the drawing asks it.
//
// The whole bar, every voice at once. It used to be asked one voice at a
// time, and which way a stem points is not a question one voice can answer:
// a staff carrying two lines stems the upper one up and the lower one down
// whatever either line would have done alone. A melody written as the
// second voice of a piano right hand, read by itself, is a run of high
// notes and stems down — so no room was booked — and then drawn as the
// upper line of the staff, stemming up, with its flag over the note after
// it. Reported as "there is a collision between the 8th and the quarter".
//
// And with the room, which way each element's stem was found to point: 1
// for up and -1 for down. See voiceShift, which needs the same answer.
func (e *engraver) flagRoom(p *model.Part, m *model.Measure, index int) (map[flagAt]float64, map[flagAt]int) {
	var items []*placed
	var where []flagAt
	var ends []model.Duration
	for vi, voice := range m.Voices {
		if voice == nil {
			continue
		}
		at := model.Duration{Num: 0, Den: 1}
		for i, el := range voice.Elements {
			pl := e.placedOf(p.Clef, el, at)
			pl.voice = vi
			items = append(items, pl)
			where = append(where, flagAt{voice: vi, order: i})
			at = at.Add(el.Duration())
			ends = append(ends, at)
		}
	}
	if len(items) == 0 {
		return nil, nil
	}
	time := p.TimeAt(index)
	beamed := make(map[*placed]bool, len(items))
	for _, g := range beamGroups(items, time) {
		for _, q := range g {
			beamed[q] = true
		}
	}
	e.setStemDirections(items, time, index)

	stems := make(map[flagAt]int, len(items))
	var out map[flagAt]float64
	for i, it := range items {
		stems[where[i]] = it.stemDir
		if beamed[it] || it.stemDir < 0 {
			continue
		}
		g := smufl.FlagGlyph(it.value, true)
		if g == "" {
			continue
		}
		if out == nil {
			out = make(map[flagAt]float64, 4)
		}
		// Measured from where drawSingleStem puts the flag, so that the
		// room reserved and the ink drawn are the same measurement.
		room := e.noteheadWidth(it.value) - e.opt.Defaults.StemThickness/2 +
			e.font.Advance(g) + afterFlag
		if e.flagMeetsNextHead(items, ends, i, g) {
			room += flagClear
		}
		out[where[i]] = room
	}
	return out, stems
}

// flagMeetsNextHead says whether the flag of an up-stemmed note comes down
// to the height of a notehead in the column after it, on any voice.
//
// The flag hangs from the stem's tip — a stem's length above the top of
// the note, or the middle line if that is further — down by as much as the
// glyph reaches below its origin. A head in the next column whose span
// overlaps that reach is a head the tail of the flag is drawn beside, and
// it wants more air than a head the flag passes above. See flagClear.
func (e *engraver) flagMeetsNextHead(items []*placed, ends []model.Duration, i int, flag string) bool {
	it := items[i]
	box, ok := e.font.BBox(flag)
	if !ok {
		return false
	}
	// In staff steps, half a space each: the tip, and how far down the
	// curl reaches from it.
	tip := math.Max(float64(it.hi)+stemLength*2, middleStep)
	low := tip + box.Bottom*2 // Bottom is below the origin, so negative
	for j, other := range items {
		if j == i || other.start.Cmp(ends[i]) != 0 {
			continue
		}
		if other.note == nil && other.chord == nil {
			continue
		}
		// A head is a space tall: a step either side of its centre.
		if float64(other.hi)+1 >= low && float64(other.lo)-1 <= tip {
			return true
		}
	}
	return false
}

// elementWidth is the proportional spacing rule that replaces the fixed
// per-duration table of the C program.
// spanWidth is how wide a column is: a power of the time it covers, plus
// the room the dots in it actually take.
//
// The time, not the note. With one voice they are the same thing — the gap
// to the next note is the length of this one — which is why a single-voice
// score lays out to the staff space exactly as it did before columns. With
// two, a half note spans the columns of the two quarters played against it
// and is given the room of both.
// heldInBar is how much time the bar actually holds: the longest of its
// voices, because two lines of music in one bar are played at the same time
// and not one after the other.
func heldInBar(m *model.Measure) model.Duration {
	most := model.Duration{Num: 0, Den: 1}
	for _, v := range m.Voices {
		if v == nil {
			continue
		}
		if d := v.Duration(); d.Cmp(most) > 0 {
			most = d
		}
	}
	return most
}

// columnInk is how wide the ink in a column is, as against how wide the
// column is: the space from the leftmost of its noteheads to the rightmost
// edge of anything attached to them.
//
// The difference between the two is the air in the gap that follows, and
// that air is what an accidental on the next note can be tucked into. Taken
// from the font's own bounding boxes rather than from advance widths, since
// the question is where the ink ends and an advance is where the next thing
// would start.
func (e *engraver) columnInk(col slot) float64 {
	widest := 0.0
	for _, v := range col.elems {
		w := 0.0
		switch el := v.el.(type) {
		case *model.Note:
			w = e.noteheadInk(el.Head, el.Dur)
		case *model.Chord:
			for _, n := range el.Notes {
				if x := e.noteheadInk(n.Head, el.Dur); x > w {
					w = x
				}
			}
		case *model.Rest:
			v, _, ok := el.Dur.Written()
			if !ok {
				v = model.Quarter
			}
			if b, ok := e.font.BBox(smufl.RestGlyph(v)); ok {
				w = b.Right
			}
		}
		// Whatever hangs off the right of it: a dot, and a notehead that
		// stepped across the stem.
		if _, dots, ok := v.el.Duration().Written(); ok && dots > 0 {
			sp := e.opt.Spacings
			w += sp.DotToNote + float64(dots)*e.dotStep(sp)
		}
		if o := e.chordStepOut(v.el); o > 0 {
			w += o
		}
		if w > widest {
			widest = w
		}
	}
	// And the flag, which hangs off the right of an up stem exactly as a
	// dot does and reaches further than either.
	//
	// Left out, the room booked for the flag read as air, and air is
	// where the next note's accidental is tucked to keep it inside its
	// own note's allocation. So the flag was given its room and the flat
	// after it was put straight back inside that room: bar 18 of the
	// flute in this Ellington printed the third flat across the eighth
	// note's flag.
	return math.Max(widest, col.flag)
}

// noteheadInk is how wide a notehead's ink is.
func noteheadInkIn(f *smufl.Font, kind model.NoteheadKind, d model.Duration) float64 {
	v, _, ok := d.Written()
	if !ok {
		v = model.Quarter
	}
	if b, ok := f.BBox(smufl.NoteheadGlyphOf(v, kind)); ok {
		return b.Right
	}
	return f.Advance(smufl.NoteheadGlyphOf(v, kind))
}

// noteheadInk is noteheadInkIn in Bravura, the font a score is in unless it names another.
func noteheadInk(kind model.NoteheadKind, d model.Duration) float64 {
	return noteheadInkIn(smufl.Default(), kind, d)
}

// noteheadInk is noteheadInkIn in the font this score is drawn in.
func (e *engraver) noteheadInk(kind model.NoteheadKind, d model.Duration) float64 {
	return noteheadInkIn(e.font, kind, d)
}

func (e *engraver) spanWidth(span model.Duration, els []voiced) float64 {
	sp := e.opt.Spacings
	if span.IsZero() {
		return sp.MinNote
	}
	quarter := model.Duration{Num: 1, Den: 4}
	w := sp.NoteBase * math.Pow(span.Float()/quarter.Float(), sp.NoteExponent)
	dots := 0
	for _, v := range els {
		if _, d, ok := v.el.Duration().Written(); ok && d > dots {
			dots = d
		}
	}
	if dots > 0 {
		// The room the dots actually take: each one is as wide as the glyph,
		// not as wide as the gap after it. Budgeting the gap alone left the
		// dots crowding whatever came next.
		w += sp.DotToNote + float64(dots)*e.dotStep(sp)
	}
	// The notehead stepped across the stem on top of everything else, the
	// least width included. Added before the least was applied, it was
	// swallowed by it: a sixteenth is narrower than the least by about a
	// notehead, so a sixteenth chord with a second in it came out no wider
	// than a plain one and the stepped head was drawn against whatever
	// followed — the rest after an F and G, touching the G.
	return math.Max(w, sp.MinNote) + e.columnStepOut(els)
}

// columnStepOut is the furthest any chord of a column reaches past it. See
// chordStepOut.
func (e *engraver) columnStepOut(els []voiced) float64 {
	over := 0.0
	for _, v := range els {
		if o := e.chordStepOut(v.el); o > over {
			over = o
		}
	}
	return over
}

// chordStepOut is how far past its own column a chord reaches.
//
// Two noteheads a second apart cannot be drawn through each other, so one of
// each pair steps across the stem: right of it where the stem points up,
// left of it where it points down. Either way the chord is a notehead wider
// than the column booked for it, and whatever stands beside it is printed on
// the stepped-out head — in the opening of the Altes, an eighth rest over
// the C of an A flat-C-D chord, and at the head of a bar a chord written on
// top of the barline.
//
// Which heads move, and which way, depends on the stem, and the stem is not
// decided until the music is drawn: a beam settles it for every note under
// it. Whether any move at all does not — it happens exactly when two of the
// notes are a diatonic second apart, and that is the same question whichever
// way the stem ends up pointing. So the room is booked here, before any of
// that is settled, and on both sides of the column, because at this point
// either of them could be the side that is used.
func chordStepOutIn(f *smufl.Font, el model.Element) float64 {
	ch, ok := el.(*model.Chord)
	if !ok || len(ch.Notes) < 2 {
		return 0
	}
	type head struct{ step, pitch int }
	heads := make([]head, len(ch.Notes))
	for i, n := range ch.Notes {
		heads[i] = head{n.Pitch.Octave*7 + int(n.Pitch.Step), n.Pitch.MIDI()}
	}
	sort.Slice(heads, func(a, b int) bool {
		if heads[a].step != heads[b].step {
			return heads[a].step < heads[b].step
		}
		return heads[a].pitch < heads[b].pitch
	})
	for i := 1; i < len(heads); i++ {
		// A second, or two notes on one step told apart by their
		// accidentals, which is set like a second. See displacedHeads.
		apart := heads[i].step - heads[i-1].step
		if apart != 1 && !(apart == 0 && heads[i].pitch != heads[i-1].pitch) {
			continue
		}
		v, _, ok := ch.Duration().Written()
		if !ok {
			v = model.Quarter
		}
		return noteheadWidthIn(f, v)
	}
	return 0
}

// chordStepOut is chordStepOutIn in Bravura, the font a score is in unless it names another.
func chordStepOut(el model.Element) float64 { return chordStepOutIn(smufl.Default(), el) }

// chordStepOut is chordStepOutIn in the font this score is drawn in.
func (e *engraver) chordStepOut(el model.Element) float64 { return chordStepOutIn(e.font, el) }

func (e *engraver) elementWidth(el model.Element) float64 {
	sp := e.opt.Spacings
	d := el.Duration()
	if d.IsZero() {
		return sp.MinNote
	}
	quarter := model.Duration{Num: 1, Den: 4}
	w := sp.NoteBase * math.Pow(d.Float()/quarter.Float(), sp.NoteExponent)
	if _, dots, ok := d.Written(); ok && dots > 0 {
		// The room the dots actually take: each one is as wide as the glyph,
		// not as wide as the gap after it. Budgeting the gap alone left the
		// dots crowding whatever came next.
		w += sp.DotToNote + float64(dots)*e.dotStep(sp)
	}
	return math.Max(w, sp.MinNote)
}

// drawSystem draws one system: one staff per part, with measure start-x shared
// between them so the barlines line up into columns.
//
// carried is how much of prefix is blank held back for the ties and slurs
// coming in from the system above: it sits after the meter, before the music.
func (e *engraver) drawSystem(parts []*model.Part, boxes [][]measureBox,
	widths, least []float64, start, end int, prefix, carried, indent float64,
	last, forced bool) {

	sp := e.opt.Spacings
	// The staff the chord staves not drawn here lend their chords to: the
	// top one of this system. Set before the room above it is measured.
	e.borrower = nil
	if len(parts) > 0 && len(e.chordLenders()) > 0 {
		e.borrower = parts[0]
	}
	// Where this system begins: the margin, or further in for a line set
	// in from it — the coda's. Everything that starts at the margin starts
	// here instead; the margin itself is still where the page ends.
	left := sp.Margin + indent
	// Which bars this system holds, for the barline at its end and the
	// repeat at its head: see repeathead.go.
	e.sysFirst, e.sysLast, e.sysFinal = start, end-1, last
	e.headRepeatX = left + prefix - carried - e.headRepeat

	ideal, floor := 0.0, 0.0
	for mi := start; mi < end; mi++ {
		ideal += widths[mi]
		floor += least[mi]
	}

	// The gap after a barline is there to keep the next bar's music off it,
	// and the last bar of a system has no next bar. Counted as part of what
	// the line covers, it was drawn anyway: the staff lines ran a space past
	// the barline that closes the system, and at the end of a piece past the
	// one that ends it — ruling that carries on after the music has stopped,
	// which reads as a stave somebody forgot to finish.
	//
	// So it is taken off both ends of the sum. The system is stretched to
	// put the *barline* on the margin rather than the empty space behind it,
	// and the staff lines stop where that barline does.
	tail := 0.0
	if end > start {
		tail = sp.AfterBarline
	}
	ink := ideal - tail

	// Stretch to the margin, except on the last system, which would look wrong
	// pulled out to full width.
	stretch := 1.0
	if e.opt.Mode == Paginated && ink > 0 {
		avail := e.opt.LineWidth - prefix - indent
		switch {
		case !last && avail > ink:
			stretch = avail / ink
		case avail < ink:
			// More on the line than it would hold at the width the music
			// asked for. Either the writer said so — "four bars to this
			// line" is said about a line that would otherwise hold three
			// — or breakAt judged a line pressed in a little to be
			// better than one pulled out a lot, which is the usual case
			// and the reason a bar carries a minimum width at all.
			//
			// Down to that minimum and no further. Past it the noteheads
			// are closer together than they are wide and the line stops
			// being readable, so what the reader gets is a line a little
			// over the margin, which they can see and undo, rather than a
			// line they cannot read and no clue why.
			limit := minSqueeze
			if floor > tail {
				limit = (floor - tail) / ink
			}
			stretch = math.Max(avail/ink, limit)
		}
	}
	// Kept on the engraver so that a measure can place its barline against
	// the column it closes, which is a decision about the system and not
	// about the staff drawing it.
	e.stretch = stretch

	// The column each measure starts in, shared by every staff.
	columns := make([]float64, end-start+1)
	x := left + prefix
	for mi := start; mi < end; mi++ {
		columns[mi-start] = x
		x += widths[mi] * stretch
	}
	columns[end-start] = x
	// Where the system stops being drawn, which is the far edge of the
	// barline that closes it and not the empty space allowed behind that
	// barline for a bar that does not follow.
	right := x - tail*stretch

	// Room is reserved before the system is drawn, not claimed back over the
	// one above it. Recording a system as reaching up into its predecessor
	// made the two overlap, and a page cut between them then sliced the
	// bottom staff off the page above.
	chords := e.systemChordRoom(parts, start, end)
	marks := e.systemMarkRoom(parts, start, end)
	reserved := chords + marks
	// The measurement wins outright, in both directions. It is usually less
	// — the count reserves a chord row for a system with one chord in it —
	// but not always: a slur arching over the first note of a line reaches
	// a little above what "there are notes here" allows for, and a system
	// whose recorded top cuts through its own slur is one the page break
	// slices.
	if measured, ok := e.room[start]; ok {
		reserved = measured.above
	}
	e.y += reserved
	top := e.y

	// Everything written over the system stacks above the chord symbols,
	// which are themselves above the staff. Drawing them all at the same
	// height is what put a rehearsal mark through a tempo direction.
	above := top - chords

	// The volta brackets belong to the system, not to a staff: they are drawn
	// once above the top one before the staves move the cursor down.
	// What is written over a system — the brackets of a repeat, the bar
	// numbers, the letters and the directions — belongs to the top staff and
	// has to clear its music, so it is held back with everything else that
	// goes outside a staff and placed when that staff is finished. They are
	// queued here, before any of it is drawn, because the order they are
	// placed in is their rank and not the order they were met in.
	if !e.score.Polymetric() {
		// A polymetric score numbers each staff's bars over that staff:
		// see drawStaffBarNumbers.
		e.drawMeasureNumbers(columns, start, end)
	}
	e.drawVoltas(parts, columns, start, end)
	e.drawMarkers(parts, columns, start, end)
	_ = above

	// The band the bar numbers sit in is also where a bar is picked up. One
	// band per bar, reaching to where the next begins, so there is no dead
	// gap over a barline.
	//
	// Placed against the staff here and lifted clear of the music once the
	// staff has been drawn and its outline is known, which is where the bar
	// numbers themselves end up.
	firstStrip := len(e.lay.Strips)
	for mi := start; mi < end && mi-start+1 < len(columns); mi++ {
		// Not the empty bar drawn past the end of the music: it is not a bar
		// of the piece yet, so there is nothing there to select.
		real := false
		for _, p := range parts {
			if mi < len(p.Measures) {
				real = true
				break
			}
		}
		if !real {
			continue
		}
		// A bar swallowed by a multi-measure rest has no band of its own:
		// its column has no width, so a band over it would be a line with
		// nothing in it standing where the run's own band already is.
		if e.multiHidden[mi] {
			continue
		}
		e.lay.Strips = append(e.lay.Strips, StripPos{
			Measure: mi,
			X0:      columns[mi-start],
			X1:      columns[mi-start+1],
			// Stopping at the top staff line, not over it: a band that
			// reached onto the staff would take clicks meant for the notes
			// on its top line.
			Top:    above - stripHeight,
			Bottom: above,
		})
	}
	// Words written under a staff need the staff below to move out of the way.
	// How much room each staff needs for what is written around it.
	//
	// Per staff, not one figure for the whole system. A chart has the chords
	// over the piano, the words under the voice and nothing around the drums;
	// widening every gap by the worst case pushes a pianist's two staves half
	// a page apart for the sake of a guitar diagram three staves away.
	gapAfter := func(i int) float64 {
		// What a previous pass saw. The count below is an estimate of what
		// goes into the gap, and it knows about the marks it has names for
		// — a dynamic, a hairpin, an octave line — and not about the rest:
		// a row of accents under one staff and a slur arching over the next
		// are both drawn into the gap and neither is counted. Bar 55 of the
		// Rossini is where that showed: a diminuendo, pushed down past the
		// marcato marks and the slur it had to clear, came out lying across
		// the saxophone's first note on the staff below.
		//
		// It only ever widens. The measurement is of one drawing and the
		// count stands for every bar of the system, so where they disagree
		// the wider is the one that holds.
		measured := 0.0
		if m, ok := e.room[start]; ok && i < len(m.gaps) {
			measured = m.gaps[i]
		}
		gap := e.staffGap(len(parts)) + e.roomBelow(parts[i])
		if i+1 < len(parts) {
			if above := e.partChordRoom(parts[i+1], start, end); above > 0 {
				gap += above
			}
			// And the music itself, with whatever is written under it. The
			// gap is a constant until something goes into it: a run on
			// ledger lines over the lower staff and a dynamic under the
			// upper one meet in the middle, and then nothing on the page
			// says which staff either belongs to.
			//
			// Bar by bar, and the worst bar sets the gap. Two staves are
			// straight lines, so they have to be far enough apart for the
			// worst place along them — but the worst place is one place.
			// Asking for the whole stretch at once took the deepest thing
			// under the upper staff, the highest thing over the lower one
			// and the room for the marks between them, each found wherever
			// in the piece it happened to be, and added them up as though
			// all three were at the same moment. In the continuous strip,
			// where the whole piece is one system, that is a hundred and
			// thirty bars of worst cases summed: the Altes opened with the
			// pianist's two staves a hand's width apart and nothing at all
			// in between. The deepest note under the right hand is at bar
			// 62 and the highest under the left at bar 83.
			for mi := start; mi < end && mi < len(parts[i].Measures); mi++ {
				_, below := e.staffReachIn(parts, i, mi, mi+1)
				below += marksBelow(parts[i], mi, mi+1)
				above, _ := e.staffReachIn(parts, i+1, mi, mi+1)
				if need := below + above + staffClearance; gap < need {
					gap = need
				}
			}
		}
		if measured > gap {
			gap = measured
		}
		return gap
	}

	// Where each staff of this system was put, for the things drawn across
	// all of them: the brace, the bracket and the names.
	staffTops := make([]float64, 0, len(parts))

	// And each staff's finished outline, which is the measurement the next
	// pass sets the gaps from. A staff's outline is drawn entirely from its
	// own ink and placed against its own lines, so it says the same thing
	// whatever the gaps around it are — which is what makes it worth
	// measuring on one pass and using on the next.
	outlines := make([]*skyline, 0, len(parts))
	// The heads each staff drew on its neighbours, which go into the
	// outline of the staff they stand on once every staff has one. See
	// gapOutline.
	type crossHead struct {
		span crossSpan
		on   int
	}
	var crossHeads []crossHead
	skies := make([]*skyline, 0, len(parts))
	// And how far each fell short of room for the beams it drew across.
	shortAbove := make([]float64, 0, len(parts))
	shortBelow := make([]float64, 0, len(parts))
	bottoms := make([]float64, 0, len(parts))

	// The lowest point anything in this system reached, filled in as each
	// staff is finished.
	lowest := 0.0

	// How much of the prefix belongs to the names and the bracket rather
	// than to the clefs.
	lead := e.leadWidth(parts, start == 0)

	// Which staves say the rehearsal letter again, besides the top one.
	repeatOn := e.markRepeatStaves()

	// Where every staff of this system begins, for the bars to say: a
	// drawing in the margin is measured from it.
	e.staffLeft = left + lead

	for pi, p := range parts {
		// The letter again, over the top staff of this family. Queued
		// here rather than with the row over the top staff, because what
		// it has to clear is this staff's music and the waiting marks
		// are placed against the staff being drawn.
		if repeatOn[pi] {
			e.repeatMarkers(parts, columns, start, end)
		}
		// Where this staff's own ink begins. See clearOfNoteheads.
		e.staffGlyphs = len(e.lay.Glyphs)
		e.staffStrokes, e.staffQuads = len(e.lay.Lines), len(e.lay.Quads)
		e.outsideSlur = nil
		e.clef = e.clefAt(p, start)
		// How this staff is ruled: five lines of pitches, or one line per
		// string with the frets written on them.
		e.lines, e.lineGap = partLines(p), partGap(p)
		e.tab, e.tabShift = p.Tab, p.Transpose
		e.tabGaps = e.tabGaps[:0]
		// A hairpin or an octave line cut off at the end of the last system
		// starts again here, at this system's left edge.
		e.resumeSpans(e.staffNumber(pi), left+prefix-carried)

		// Where this staff's neighbours are, for the notes written on
		// them. Known before anything is drawn because the gaps are
		// settled before the staves are walked, which is what lets a
		// note be drawn on a staff that has not been reached yet.
		up, down := 0.0, 0.0
		if pi > 0 {
			up = -(partH(parts[pi-1]) + gapAfter(pi-1))
		}
		if pi+1 < len(parts) {
			down = partH(p) + gapAfter(pi)
		}
		e.setCross(parts, pi, start, up, down)
		e.aboveSky = nil
		if pi > 0 {
			e.aboveSky = outlines[pi-1]
		}

		if pi == 0 {
			// The top of the system, for the words that belong to all of
			// it. Its reach starts at the staff itself and is measured
			// properly once that staff has been drawn.
			e.systemTop, e.systemTopReach = e.y, e.y
		}

		// A kit is read by where a head sits and not by what it is called,
		// so nothing on it has a letter to be coloured by.
		e.unpitched = p.Unpitched()

		// The beats are marked over the top staff only. The pulse belongs to
		// the whole system — every staff of a score is beating the same bar
		// — so a row over each of twenty staves is the same statement made
		// twenty times, and makes a page of a band score unreadable.
		e.collectBeats = e.opt.ShowBeatMarks && pi == 0
		e.beatMarks = nil

		staffTop := e.y
		staffMark := e.marked()
		e.staffMark, e.staffTop = staffMark, staffTop
		e.staffX0, e.staffX1 = left, right
		e.figStacks, e.figLines = nil, nil
		// A new staff, so the outline kept for the last one is of no use.
		e.staffSky, e.staffInk, e.staffMusic = nil, nil, nil
		e.crossInk = e.crossInk[:0]
		e.ownInk = nil
		e.crossShortAbove, e.crossShortBelow = math.Inf(-1), math.Inf(-1)
		staffTops = append(staffTops, e.y)
		// Every clef stands at the same left edge, its key after it, and
		// the meter against the right edge of the column the music starts
		// in. The widest head among the staves sets that column, and the
		// room a staff in C major does not need for sharps is left between
		// its key and its meter — not in front of its clef, which is where
		// it was: each staff began far enough right for its own key and
		// meter to end in the column, so beside a bassoon in three sharps
		// the horn's clef floated a key signature's width in from the
		// margin. A reader's eye goes down the clefs, and they are a
		// column too.
		//
		// prefix already counts the names and the bracket. Adding lead here
		// as well pushed every staff's clef, key and meter one name-width too
		// far right — past the column the music starts in, so the first note
		// was printed over them.
		widest := 0.0
		for _, q := range parts {
			if w := e.prefixWidth(q, start); w > widest {
				widest = w
			}
		}
		column := left + prefix - carried - e.headRepeat
		px := column - widest + sp.ClefBefore
		// Each of the three is recorded as it is drawn, so that clicking one
		// changes the thing it is: the clef, the key or the meter.
		header := func(kind string, x0, x1 float64) {
			if x1 <= x0 {
				return
			}
			e.lay.Headers = append(e.lay.Headers, HeaderPos{
				Part: pi, Measure: start, Kind: kind,
				X0: x0, X1: x1, Top: e.y - 1, Bottom: e.y + e.staffH() + 1,
			})
		}
		was := px
		if e.opt.HideClef {
			// Nothing drawn at the head: the picture is of what is above
			// the staff, not of the staff.
		} else if p.Tab != nil {
			// A tab staff has no clef and no key signature: a fret number
			// says where to put a finger and needs neither. What stands at
			// the head of it is the word TAB.
			px = e.tabClef(p, px)
			header("clef", was-sp.ClefBefore/2, px-sp.ClefAfter/2)
		} else {
			px = e.drawClef(p, px)
			header("clef", was-sp.ClefBefore/2, px-sp.ClefAfter/2)
			was = px
			px = e.drawKeySignature(p, p.KeyAt(start), px)
			header("key", was, px-sp.AfterKeySignature/2)
		}
		headMeter, writes := p.TimeAt(start), meterAt(p, start)
		if e.score.Polymetric() {
			headMeter, writes = e.staffMeter(p, start)
		}
		if writes {
			// Against the right edge of the column, whatever the clef and
			// key in front of it took.
			if !e.opt.HideTimeSignature {
				if at := column - e.meterWidth(headMeter); at > px {
					px = at
				}
			}
			was = px
			px = e.drawTimeSignature(p, headMeter, px)
			header("time", was, px-sp.AfterTimeSignature/2)
		}

		// What the staves above wrote onto this one, for its marks to
		// clear: see clearOfCrossedIn.
		e.inkIn = e.inkIn[:0]
		for _, h := range crossHeads {
			if h.on == pi {
				e.inkIn = append(e.inkIn, h.span)
			}
		}
		for mi := start; mi < end; mi++ {
			if mi >= len(boxes[pi]) {
				continue // this part has run out of music before the others
			}
			if e.multiHidden[mi] {
				continue // the run before it is standing for this bar
			}
			b := boxes[pi][mi]
			e.partIndex = e.staffNumber(pi)
			e.staffMirrors = p.Mirrors()
			if run, ok := e.multi[mi]; ok {
				if mi == start && b.prefix > 0 {
					// Already written in the system's head.
					b.prefix = 0
				}
				e.drawMultiRest(p, b, columns[mi-start], columns[mi-start+1], run)
				continue
			}
			// A change in the measure that opens a system is already written
			// in the system's head: a new key is announced once, not twice.
			ideal := b.ideal
			if mi == start && b.prefix > 0 {
				if b.aligned {
					// Only what every staff gave up comes out: a clef
					// change on one staff alone was room the others left
					// too, and the first beat still lines up with theirs.
					drop := startPrefix(boxes, mi)
					b.slots = append([]slot(nil), b.slots...)
					b.slots[0].lead += b.prefix - drop
					ideal -= drop
				} else {
					ideal -= b.prefix
				}
				b.prefix = 0
			}
			slotWidth := widths[mi] * stretch
			// Each part fills its column at whatever rate its own content
			// needs, so the columns stay aligned even when one staff is busier.
			s := 1.0
			if ideal > 0 {
				s = slotWidth / ideal
			}
			e.drawMeasure(p, b, columns[mi-start], columns[mi-start+1], s)
		}
		// A beam left open at the end of the line ends there.
		e.flushBeams()

		// The staff lines are drawn last, reaching exactly as far as the
		// music. Nothing can hang off the end of them. They start after the
		// names and the bracket: a staff ruled through its own name is how
		// a name looks crossed out.
		e.staffLines(left+lead, right-left-lead)
		// To the end of the staff, which is where right is. staffLines takes
		// a width and this takes a place, and passing it the width left every
		// hairpin, octave line and tie stopping four spaces short of the end
		// of the line it was supposed to run to.
		e.breakSpans(e.staffNumber(pi), right)
		// Now that everything under the staff is drawn, the words go under
		// it. See lowerLyrics.
		e.lowerLyrics()
		// And the figures of a figured bass, in their one row under all of
		// it. See drawFigures.
		e.drawFigures()

		// The staff is finished, so the marks that go outside it now know
		// what they have to clear. They are placed outwards from the staff
		// in the order notation puts them in, each clearing the last.
		sky := e.staffOutline()
		// The band over a bar goes above that bar's music, now that there
		// is an outline to put it above.
		//
		// It was placed against the top staff line, which is right only
		// where nothing is written over the staff. A note above the staff
		// is drawn in the band's own 2.4 spaces, and the band is tested
		// before the notes are — so everything from the top line up to
		// about the second ledger line was picked up as the whole bar
		// instead of as the note under the pointer. In treble that is the
		// C above the staff, which is not an unusual note to want.
		//
		// Measured against the music, not against a guess at it: the bar
		// whose run climbs an octave over the staff has its band up there
		// with it, where its bar number is.
		if pi == 0 {
			for i := firstStrip; i < len(e.lay.Strips); i++ {
				st := &e.lay.Strips[i]
				if b := sky.reach(st.X0, st.X1, false) - stripGap; b < st.Bottom {
					st.Bottom = b
					st.Top = b - stripHeight
				}
			}
		}
		// The chord symbols first, because they are a row above the music
		// and everything else is a row above them.
		//
		// Against this staff's own music: not the notes it writes on the
		// staff next door, which are under that staff's marks. See
		// homeOutline.
		home := e.homeOutline(sky)
		e.placeChords(home, left, right)
		// The row of beat marks joins the queue now rather than when the
		// beats were met, because it is one row across the whole system and
		// only the finished staff says how high that row has to be.
		e.drawBeatMarks(left, right)
		if e.score.Polymetric() {
			e.drawStaffBarNumbers(p, columns, start, end)
		}
		e.placeWaiting(home)
		if home != sky {
			// And the marks just placed into the whole outline, which is
			// what the staff's reach is measured from below.
			sky = e.staffOutline()
		}
		// How far down this staff's music and marks actually went. The room
		// reserved for them was counted from the model before anything was
		// drawn, and a count is an estimate: a dynamic under a slur that
		// dips low ends up lower than any estimate of "there is a dynamic
		// here" can know. This is the measurement, and the system's own
		// bottom is taken from it.
		if low := sky.reach(left, right, true); low > lowest {
			lowest = low
		}
		if pi == 0 {
			// How far above the top staff its own music and marks went,
			// which is what the words for the whole system have to clear.
			// Taken after this staff is finished and before the next is
			// begun, which is the only moment it is both measured and
			// still the top staff's.
			e.systemTopReach = sky.reach(left, right, false)
		}
		gapSky, across := e.gapOutline(sky)
		outlines = append(outlines, gapSky)
		skies = append(skies, sky)
		shortAbove = append(shortAbove, e.crossShortAbove)
		shortBelow = append(shortBelow, e.crossShortBelow)
		for _, sp := range across {
			to := pi - 1
			if sp.onto == model.OnStaffBelow {
				to = pi + 1
			}
			crossHeads = append(crossHeads, crossHead{sp, to})
		}
		bottoms = append(bottoms, e.y+partH(p))

		if pi < len(parts)-1 {
			e.y += partH(p) + gapAfter(pi)
		}
	}

	// What the gaps between these staves turned out to want, for the pass
	// after this one. Taken before the brace and the joining barlines are
	// drawn: those run from one staff to the next by definition, and an
	// outline that had them in it would say each staff reaches down to the
	// one below and ask for a gap wider again every time it was measured.
	if len(outlines) > 1 {
		if e.lay.gaps == nil {
			e.lay.gaps = map[int][]float64{}
		}
		own := make([]bool, len(outlines))
		for i, o := range outlines {
			own[i] = o != skies[i]
		}
		for _, h := range crossHeads {
			if h.on >= 0 && h.on < len(outlines) {
				if !own[h.on] {
					// Where nothing was written across from it, a
					// staff's outline is the one its marks were placed
					// against, and that one is left as it was drawn.
					outlines[h.on] = outlines[h.on].clone()
					own[h.on] = true
				}
				e.addRange(outlines[h.on], h.span.from, h.span.to)
			}
		}
		want := make([]float64, len(outlines)-1)
		for i := range want {
			want[i] = gapNeeded(outlines[i], outlines[i+1], bottoms[i], staffTops[i+1])
			// And the beams between them, which the outlines leave out.
			if short := math.Max(shortBelow[i], shortAbove[i+1]); !math.IsInf(short, -1) {
				drawn := staffTops[i+1] - bottoms[i]
				want[i] = math.Max(want[i], drawn+short)
			}
		}
		e.lay.gaps[start] = want
	}

	// The words for the whole system, now that the top staff's own reach
	// is known and nothing else will be added to any staff's outline.
	e.placeSystemTexts()

	// The beats, down through every staff, now there is a last one.
	if n := len(parts); n > 0 && n <= len(staffTops) {
		e.drawBeatGuides(staffTops[n-1] + partH(parts[n-1]))
	}

	// The names and the brace reach across every staff of the system, so they
	// are drawn once the staves' positions are all known.
	e.drawGroups(parts, left+lead, staffTops, start == 0)
	// The lines from one staff to another, now that every staff of the
	// system has been drawn and both ends of each are on the page.
	e.drawStaffLines()
	// Down the gaps between the staves, at exactly the x the staves put
	// their own barlines at. A column is where the next bar begins; the
	// barline stands a little before it, by the room its style needs. The
	// joining line was drawn on the column itself, so every grand staff in
	// every score had a step in its barlines — the line between the staves
	// standing to the right of the lines on them.
	for i := range columns {
		x := columns[i]
		style := model.BarSingle
		if i == 0 {
			// The first column is where the music starts, which is after
			// the clef and the meter — there is no barline there, and a
			// line joining the staves in the middle of a bar's opening is
			// simply wrong. What belongs at the head of a system is the
			// line down its left edge, beside the brace, which is where
			// the staves actually begin.
			x = left + lead
		} else {
			if mi := start + i - 1; mi >= 0 && mi < len(parts[0].Measures) {
				style = e.closing(parts[0].Measures[mi], mi)
				_, right := e.barlineRoom(style)
				x = e.barlineAt(columns[i], right)
			}
		}
		if e.score.Polymetric() && i > 0 {
			e.polyGapBarlines(parts, x, staffTops, start+i-1)
			continue
		}
		e.drawGroupBarlines(parts, x, staffTops, style, i == 0)
	}
	// An open repeat at the head of the line's first bar, joined through
	// the gaps like any other barline: see drawOpenRepeat, which put it a
	// thick line's half-weight into the bar's own column on every staff.
	if start < len(parts[0].Measures) && parts[0].Measures[start].OpenRepeat {
		e.drawGroupBarlines(parts, columns[0]+e.opt.Defaults.ThickBarlineThickness/2,
			staffTops, model.BarRepeatStart, false)
	}
	// And the one left for the head of this line by the line above.
	if e.headRepeat > 0 {
		e.drawGroupBarlines(parts, e.headRepeatX+e.opt.Defaults.ThickBarlineThickness/2,
			staffTops, model.BarRepeatStart, false)
	}

	// Back to the top of the system, then down past all of it.
	e.y = top
	for i := 0; i < len(parts)-1; i++ {
		e.y += partH(parts[i]) + gapAfter(i)
	}
	// Past the last staff, and past whatever is written under it. The marks
	// below a staff are placed against what is already there, so they end up
	// as far down as they have to go — and if nothing has reserved that room
	// they go on down into the system underneath, where a crescendo that
	// began four bars ago arrives over somebody else's first bar.
	foot := parts[len(parts)-1]
	_, footLow := e.staffReach(foot, start, end)
	e.y += partH(foot) + math.Max(e.roomBelow(foot),
		footLow+marksBelow(foot, start, end))
	// And no higher than what was drawn, whatever the estimate said.
	if lowest > e.y {
		e.y = lowest + 0.3
	}
	// Nor above where the ink turned out to go. The outline a mark reserves
	// is the box it asked for, and a slur drawn through that box dips below
	// it: measured, the system ends where the last stroke of it does.
	if measured, ok := e.room[start]; ok {
		if want := top + measured.below + 0.3; want > e.y {
			e.y = want
		}
	}
	e.lay.Systems = append(e.lay.Systems, SystemPos{
		// The top reaches above the staff for everything written there: the
		// chord symbols and their diagrams, and above those the brackets of
		// a repeat, the octave signs and the rehearsal marks. A system whose
		// recorded top stopped at the staff had its chord diagrams drawn on
		// the page before it.
		Top:    top - reserved,
		Staff:  top,
		Left:   left + lead,
		Bottom: e.y, First: start, Last: end - 1,
		StartsSection: e.opensSection(parts, start),
		StartsPage:    pageRuleAt(parts, start) != nil,
		Pages:         pageRuleInForce(parts, start),
	})
	// A movement's heading belongs to the system it heads.
	if e.headingTop > 0 {
		e.lay.Systems[len(e.lay.Systems)-1].Top = e.headingTop
		e.headingTop = 0
	}
	e.y += sp.SystemGap

	if r := right + sp.Margin; r > e.lay.Width {
		e.lay.Width = r
	}
}

func (e *engraver) staffLines(x, width float64) {
	t := e.opt.Defaults.StaffLineThickness
	n, gap := e.lines, e.lineGap
	// Where the staff is ruled with fewer lines than five, the lines are
	// the middle of the usual five rather than the top of them: a drum on
	// one line has that line where the middle line would be, which is
	// where its notes already sit. A part that says nothing is five.
	first := 0.0
	switch {
	case n < 1:
		n, gap = staffLines, 1
	case n < staffLines && gap == 1:
		first = (staffHeight - float64(n-1)*gap) / 2
	}
	for i := 0; i < n; i++ {
		y := e.y + first + float64(i)*gap
		// A line with fret numbers on it is ruled in pieces, around them: a
		// line through a figure is a line through it, and tab is read as
		// numbers before it is read as lines.
		at := x
		for _, g := range e.tabGaps {
			if math.Abs(g.y-y) > 0.01 || g.x1 <= at || g.x0 >= x+width {
				continue
			}
			if g.x0 > at {
				e.lay.Lines = append(e.lay.Lines, Line{
					X1: at, Y1: y, X2: g.x0, Y2: y, Thickness: t,
				})
			}
			if g.x1 > at {
				at = g.x1
			}
		}
		if at < x+width {
			e.lay.Lines = append(e.lay.Lines, Line{
				X1: at, Y1: y, X2: x + width, Y2: y, Thickness: t,
			})
		}
	}
}

func (e *engraver) drawClef(p *model.Part, x float64) float64 {
	// The clef in force at this system, not the one the staff opened the
	// piece with.
	//
	// A hand that goes up into the treble at bar five and stays there is
	// read in the treble on every system after it, and the sign at the head
	// of each of those systems says so. Drawn from the part's own clef, the
	// left hand of Danse Macabre had a bass clef at the head of every
	// system while its notes were placed in the treble — the sign saying
	// one thing and the notes another, which is worse than either.
	c := e.clef
	name, _ := smufl.ClefGlyph(c)
	e.putClef(Glyph{
		Name: name, X: x, Y: e.y + stepY(clefRefStep(c)),
	})
	return x + e.font.Advance(name) + e.opt.Spacings.ClefAfter
}

// putClef puts a clef on the page, unless the staff has none: a staff
// with no clef has no sign to draw, and takes no room for one.
func (e *engraver) putClef(g Glyph) {
	if g.Name != "" {
		e.lay.Glyphs = append(e.lay.Glyphs, g)
	}
}

// keyAccidentalSteps returns where each accidental of a key signature sits.
//
// The accidentals do not simply climb: each one is written a fourth below the
// one before it, and when that would drop off the bottom of the usual band it
// goes up a fifth instead. That zigzag is what produces the familiar shapes,
// and following the rule rather than hardcoding the treble pattern makes the
// other clefs come out right too.
func keyAccidentalSteps(c model.Clef, fifths int) []int {
	// A staff in a percussion clef is in no key. Its lines stand for
	// instruments rather than for pitches, so there is nothing for a
	// signature to alter, and the books write none — where a file has one
	// anyway, as a NoteWorthy score with its drums written on ordinary
	// staves does, a flat over the bongos is what comes out.
	if c.IsPercussion() {
		return nil
	}
	n := fifths
	sharps := fifths > 0
	if !sharps {
		n = -fifths
	}
	if n == 0 {
		return nil
	}
	if n > 7 {
		n = 7
	}

	start := keySignatureStart(c, sharps)
	out := make([]int, 0, n)
	cur := start
	for i := 0; i < n; i++ {
		out = append(out, cur)
		if sharps {
			// Down a fourth, or up a fifth when that leaves the band.
			if cur-3 < start-5 {
				cur += 4
			} else {
				cur -= 3
			}
		} else {
			// Flats mirror it: up a fourth, or down a fifth.
			if cur+3 > start+3 {
				cur -= 4
			} else {
				cur += 3
			}
		}
	}
	return out
}

// keySignatureStart is where the first accidental goes: F sharp or B flat,
// placed for the clef in hand. The treble positions are the known ones, and
// every other clef is that shifted by how far its pitches sit.
func keySignatureStart(c model.Clef, sharps bool) int {
	const trebleSharp, trebleFlat = 8, 4
	base := trebleFlat
	lo, hi := 1, 7
	if sharps {
		base = trebleSharp
		lo, hi = 3, 9
	}
	step := base + (clefPitchOffset(c) - clefPitchOffset(model.Treble))
	for step > hi {
		step -= 7
	}
	for step < lo {
		step += 7
	}
	return step
}

func (e *engraver) drawKeySignature(p *model.Part, k model.KeySignature, x float64) float64 {
	if k.Fifths == 0 || e.opt.HideKeySignature {
		return x
	}
	sp := e.opt.Spacings
	glyph := "accidentalSharp"
	if k.Fifths < 0 {
		glyph = "accidentalFlat"
	}
	for _, step := range keyAccidentalSteps(p.Clef, k.Fifths) {
		e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
			Name: glyph, X: x, Y: e.y + stepY(float64(step)),
		})
		x += e.font.Advance(glyph) + sp.BetweenKeyAccidentals
	}
	return x + sp.AfterKeySignature
}

func (e *engraver) drawTimeSignature(p *model.Part, t model.TimeSignature, x float64) float64 {
	if e.opt.HideTimeSignature || !meterShown(t) {
		return x
	}
	return e.placeTimeSignature(t, x)
}

// placeTimeSignature draws one meter at x, wherever it is called for: at the
// head of a system or in the middle of a line where the meter changes.
// figuresWidth is how wide a meter's two rows of figures are drawn, as
// placeTimeSignature draws them: centred on each other, or for a meter with
// a part of a beat over, the beat value under the whole beats and the
// fraction standing out beside them.
func (e *engraver) figuresWidth(t model.TimeSignature, num, den []string) float64 {
	if t.Fractional() && len(num) > 0 {
		return e.fractionalFigures(t, num, den, 0, 0, false)
	}
	return math.Max(e.glyphRunWidth(num), e.glyphRunWidth(den))
}

// The fraction of a fractional meter, built from the font's own figures
// drawn small and its fraction slash: the numerator up and to the left,
// the denominator down and to the right, each clear of the slash. The
// font's single-glyph halves and quarters set the lower figure hard
// against the slash, which at the size a meter is printed reads as one
// blot.
const (
	fractionFigureScale = 0.58 // of a meter's own figures
	fractionSlashScale  = 0.72
	fractionRise        = 0.48 // how far above the row's middle the numerator sits
	fractionDrop        = 0.46 // and below it, the denominator
	fractionTuck        = 0.48 // how far each figure reaches under the slash's box
	fractionGap         = -0.1 // between the whole beats and the fraction
)

// fractionalFigures lays out a meter with a part of a beat over: the whole
// beats, the fraction beside them, and the beat value under the whole
// beats. It says how wide that is, and draws it when told to.
func (e *engraver) fractionalFigures(t model.TimeSignature, num, den []string,
	x, y float64, draw bool) float64 {
	digits := num[:len(num)-1]
	dw := e.glyphRunWidth(digits)
	bw := e.glyphRunWidth(den)
	// The whole beats over the beat value, centred on each other; with no
	// whole beats, the beat value under the fraction.
	at := x + math.Max(0, (bw-dw)/2)
	put := func(name string, gx, gy, scale float64) float64 {
		if draw {
			g := Glyph{Name: name, X: gx, Y: gy}
			if scale != 1 {
				g.Size = 4 * scale
			}
			e.lay.Glyphs = append(e.lay.Glyphs, g)
		}
		return e.font.Advance(name) * scale
	}
	top := y + stepY(6)
	for _, n := range digits {
		at += put(n, at, top, 1)
	}
	if len(digits) > 0 {
		at += fractionGap
	}
	from := at
	for _, n := range smufl.DigitGlyphs(t.FracNum) {
		at += put(n, at, top-fractionRise, fractionFigureScale)
	}
	at -= fractionTuck
	at += put("timeSigFractionalSlash", at, top, fractionSlashScale)
	at -= fractionTuck
	for _, n := range smufl.DigitGlyphs(t.FracDen) {
		at += put(n, at, top+fractionDrop, fractionFigureScale)
	}
	end := at
	under := x + math.Max(0, (dw-bw)/2)
	if len(digits) == 0 {
		under = from + math.Max(0, (end-from-bw)/2)
	}
	if draw {
		bx := under
		for _, n := range den {
			bx += put(n, bx, y+stepY(2), 1)
		}
	}
	return math.Max(end, under+bw) - x
}

func (e *engraver) placeTimeSignature(t model.TimeSignature, x float64) float64 {
	if !meterShown(t) {
		return x
	}
	sp := e.opt.Spacings
	num, den, sym := smufl.TimeSignatureGlyphs(t)
	if sym != "" {
		e.lay.Glyphs = append(e.lay.Glyphs, Glyph{Name: sym, X: x, Y: e.y + stepY(4)})
		return x + e.font.Advance(sym) + sp.AfterTimeSignature
	}
	if t.Fractional() && len(num) > 0 {
		return x + e.fractionalFigures(t, num, den, x, e.y, true) + sp.AfterTimeSignature
	}

	nw, dw := e.glyphRunWidth(num), e.glyphRunWidth(den)
	w := math.Max(nw, dw)
	// The two halves are centred on each other, over and under the middle line.
	place := func(names []string, runWidth, step float64) {
		gx := x + (w-runWidth)/2
		for _, n := range names {
			e.lay.Glyphs = append(e.lay.Glyphs, Glyph{Name: n, X: gx, Y: e.y + stepY(step)})
			gx += e.font.Advance(n)
		}
	}
	place(num, nw, 6)
	place(den, dw, 2)
	return x + w + sp.AfterTimeSignature
}

func (e *engraver) drawBarline(style model.BarlineStyle, x float64) {
	if style == model.BarNone {
		return
	}
	d := e.opt.Defaults
	top, bottom := e.y, e.y+e.staffH()
	if style == model.BarDashed {
		e.lay.Lines = append(e.lay.Lines, Line{
			X1: x, Y1: top, X2: x, Y2: bottom,
			Thickness: d.ThinBarlineThickness, Dash: polyDash,
		})
		return
	}

	for _, s := range barlineStrokes(d, style) {
		e.lay.Lines = append(e.lay.Lines, Line{
			X1: x + s.dx, Y1: top, X2: x + s.dx, Y2: bottom, Thickness: s.thick,
		})
	}

	// And the dots, which go on the staff rather than beside it.
	//
	// Where they go was settled before there was anything to put there:
	// barlineRoom has reserved 0.7 and a dot to the left and 1.1 and a dot
	// to the right of a repeat all along, which is the room for exactly
	// these two groups around the line.
	if style == model.BarRepeatEnd || style == model.BarRepeatBoth {
		e.repeatDots(x - 0.7)
	}
	if style == model.BarRepeatStart {
		e.repeatDots(x + 1.1)
	}
	if style == model.BarRepeatBoth {
		// As far past its last line as an opening repeat's are past its
		// own, which is one stroke further along here.
		e.repeatDots(x + 1.1 + d.BarlineSeparation + d.ThickBarlineThickness/2)
	}
}

// drawHiddenBarline draws a barline somebody made invisible, in grey, for
// the editor: see Options.ShowHidden. Broken where it is another staff's
// barline in a polymetric score, as it would be drawn if it were shown.
//
// An invisible barline is still a barline — it ends a bar, and it is
// clicked to be shown again — and with nothing drawn there was no telling
// where on the staff to click for it, or that the bars either side were
// two bars at all. Grey, as a hidden note is, and for the same reason:
// there, and plainly not ink. The printed page leaves it out, which is
// what making it invisible means.
func (e *engraver) drawHiddenBarline(style model.BarlineStyle, x float64, anothers bool) {
	if style != model.BarNone || !e.opt.ShowHidden {
		return
	}
	ln := Line{
		X1: x, Y1: e.y, X2: x, Y2: e.y + e.staffH(),
		Thickness: e.opt.Defaults.ThinBarlineThickness, Colour: hiddenColour,
	}
	if anothers {
		ln.Dash = polyDash
	}
	e.lay.Lines = append(e.lay.Lines, ln)
}

// barStroke is one of the vertical lines a barline is drawn with: how far it
// stands from the point the barline is at, and how heavy it is.
type barStroke struct{ dx, thick float64 }

// barlineStrokes is what a barline is made of, lines only.
//
// Asked in two places and so written in one. A barline is drawn down each
// staff, and where a group's staves are barred together it is drawn again
// through the gaps between them — and the two have to be the same marks in
// the same places. Told only "a line goes here", the gap-filling drew a
// plain thin stroke whatever the staves had drawn, so the final barline of a
// bracketed score came out as a thin line through the gaps and a thin-thick
// pair on the staves: the heavy half of the sign stopping at every staff and
// starting again at the next.
//
// The dots of a repeat are not here. They sit between the lines of a staff
// and a gap between two staves has nowhere to put them, which is right —
// printed scores dot the staves and not the air between them.
func barlineStrokes(d smufl.EngravingDefaults, style model.BarlineStyle) []barStroke {
	thin, thick := d.ThinBarlineThickness, d.ThickBarlineThickness
	// A thick stroke is measured from its middle, so the gap before it is
	// the separation plus half of its own weight.
	after := d.BarlineSeparation + d.ThickBarlineThickness/2
	switch style {
	case model.BarNone:
		return nil
	case model.BarDouble:
		return []barStroke{{0, thin}, {d.BarlineSeparation, thin}}
	case model.BarFinal, model.BarRepeatEnd:
		return []barStroke{{0, thin}, {after, thick}}
	case model.BarRepeatStart, model.BarHeavyLight:
		return []barStroke{{0, thick}, {after, thin}}
	case model.BarRepeatBoth:
		// One repeat closing where the next opens: the end of the one
		// and the start of the other sharing their heavy line, so thin,
		// thick, thin, with the dots outside.
		//
		// It was the heavy line alone, with the dots hard against it:
		// neither repeat sign, and the dots of the opening one sitting
		// where its thin line should be.
		return []barStroke{{0, thin}, {after, thick}, {2 * after, thin}}
	}
	return []barStroke{{0, thin}}
}

// barlineRoom is how much space a barline needs on each side of the point it
// is drawn at.
//
// A barline is not always a line. A repeat opens with a thick stroke, a thin
// one and two dots, and the dots sit over a space of their own — so leaving
// the same gap after every barline puts the dots of an opening repeat on top
// of the first note of the bar it opens, which is what it did.
func (e *engraver) barlineRoom(style model.BarlineStyle) (left, right float64) {
	d := e.opt.Defaults
	heavy := d.BarlineSeparation + d.ThickBarlineThickness
	dots := 1.1 + e.font.Advance("augmentationDot")

	switch style {
	case model.BarDouble:
		return 0, d.BarlineSeparation
	case model.BarFinal, model.BarHeavyLight:
		return 0, heavy
	case model.BarRepeatEnd:
		// The dots come before the line, so the room is on the left.
		return 0.7 + e.font.Advance("augmentationDot"), heavy
	case model.BarRepeatStart:
		return 0, dots
	case model.BarRepeatBoth:
		// The opening half starts a stroke later than it does on its own.
		return 0.7 + e.font.Advance("augmentationDot"),
			d.BarlineSeparation + d.ThickBarlineThickness/2 + dots
	}
	return 0, 0
}

// openRepeatRoom is how far an open repeat standing in front of a bar's
// music pushes the music along: the thick line, the thin one, the dots, and
// the air after them that any barline is given before the first note.
func (e *engraver) openRepeatRoom() float64 {
	d := e.opt.Defaults
	_, dots := e.barlineRoom(model.BarRepeatStart)
	return d.ThickBarlineThickness/2 + dots + e.opt.Spacings.AfterBarline
}

// drawOpenRepeat draws the open repeat a bar carries in front of its music
// (see model.Measure.OpenRepeat) at x, where the music would otherwise have
// begun, and says where the music begins now.
//
// The thick line is measured from its middle, so it is drawn half its
// weight in, to stand clear of the meter in front of it.
func (e *engraver) drawOpenRepeat(x float64) float64 {
	at := x + e.opt.Defaults.ThickBarlineThickness/2
	e.drawBarline(model.BarRepeatStart, at)
	e.lay.Barlines = append(e.lay.Barlines, BarlinePos{
		Part: e.partIndex, Measure: e.barIndex, X: at,
		Top: e.y, Bottom: e.y + e.staffH(),
		Style: model.BarRepeatStart.String(), Before: true,
	})
	return x + e.openRepeatRoom()
}

func (e *engraver) repeatDots(x float64) {
	for _, step := range []float64{3, 5} {
		e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
			Name: "augmentationDot", X: x, Y: e.y + stepY(step),
		})
	}
}

// dynamicRoom is how wide the widest dynamic written in a column is.
func (e *engraver) dynamicRoom(col slot) float64 {
	out := 0.0
	for _, v := range col.elems {
		mk := marksOfElement(v.el)
		if mk == nil || mk.Dynamic == model.DynamicNone {
			continue
		}
		w := 0.0
		if mk.DynamicText != "" {
			for _, pc := range e.dynamicPieces(mk.DynamicText) {
				w += pc.width
			}
		} else if name := smufl.DynamicGlyph(mk.Dynamic); name != "" {
			w = e.font.Advance(name)
		}
		out = math.Max(out, w)
	}
	return out
}

// dynamicGap is the least air between two dynamics on one line, and
// hairpinRoom the least length a hairpin between two of them is given.
const (
	dynamicGap  = 0.6
	hairpinRoom = 4
)

// dynamicsNeed is how far apart the noteheads of column i+1 and of the
// last column before it with a dynamic have to be, when column i+1 has a
// dynamic too, and which column that earlier one is.
func (e *engraver) dynamicsNeed(slots []slot, dyns []float64, i int) (need float64, from int, ok bool) {
	if i+1 >= len(slots) || dyns[i+1] == 0 {
		return 0, 0, false
	}
	from = -1
	for c := i; c >= 0; c-- {
		if dyns[c] > 0 {
			from = c
			break
		}
	}
	if from < 0 {
		return 0, 0, false
	}
	need = dyns[from]/2 + dyns[i+1]/2 + dynamicGap
	// A hairpin opening between the two and closing on the second.
	opens := false
	for c := from; c <= i; c++ {
		opens = opens || hairpinAt(slots[c], func(h *model.Hairpin) bool { return h.Start })
	}
	if opens && hairpinAt(slots[i+1], func(h *model.Hairpin) bool { return h.Stop }) {
		need += hairpinRoom + 2*hairpinToDynamic - dynamicGap
		// The hairpin is measured from the ink, which may reach past the
		// advance: the tail of an f closing it hangs back under the wedge.
		_, right := e.dynamicOverhang(slots[from])
		left, _ := e.dynamicOverhang(slots[i+1])
		need += right + left
	}
	return need, from, true
}

// dynamicOverhang is how far the ink of the dynamics in a column reaches
// left of where they are set and right past their advance. See dynamicInk.
func (e *engraver) dynamicOverhang(col slot) (left, right float64) {
	for _, v := range col.elems {
		mk := marksOfElement(v.el)
		if mk == nil || mk.Dynamic == model.DynamicNone {
			continue
		}
		var pieces []dynamicPiece
		if mk.DynamicText != "" {
			pieces = e.dynamicPieces(mk.DynamicText)
		} else if name := smufl.DynamicGlyph(mk.Dynamic); name != "" {
			pieces = []dynamicPiece{{glyph: name, width: e.font.Advance(name)}}
		}
		w := 0.0
		for _, pc := range pieces {
			w += pc.width
		}
		x0, x1 := e.dynamicInk(pieces, 0)
		left, right = math.Max(left, -x0), math.Max(right, x1-w)
	}
	return left, right
}

// hairpinAt says whether anything in a column carries a hairpin that test
// holds for.
func hairpinAt(col slot, test func(*model.Hairpin) bool) bool {
	for _, v := range col.elems {
		if mk := marksOfElement(v.el); mk != nil && mk.Hairpin != nil && test(mk.Hairpin) {
			return true
		}
	}
	return false
}

// lyricRoom is how wide the words under one column are.
//
// The widest syllable of the widest verse, since they are drawn one above
// another and all centred on the same notehead. A hyphen goes between two
// halves of a word and is drawn in the gap, which is what lyricGap leaves.
func lyricRoom(col slot) float64 {
	out := 0.0
	for _, v := range col.elems {
		mk := marksOfElement(v.el)
		if mk == nil {
			continue
		}
		for _, ly := range mk.Lyrics {
			if w := textWidth(ly.Text, lyricSize); w > out {
				out = w
			}
		}
	}
	return out
}

// hyphenAfter says whether anything sung in this column is half of a word,
// and so has a hyphen to put between it and the syllable that follows.
func hyphenAfter(col slot) bool {
	for _, v := range col.elems {
		mk := marksOfElement(v.el)
		if mk == nil {
			continue
		}
		for _, ly := range mk.Lyrics {
			if ly.NeedsHyphen() {
				return true
			}
		}
	}
	return false
}

// heldHere says a column holds a syllable whose line has only this column to
// run in: it is held, and the note is not tied onward into the next one.
func heldHere(col slot) bool {
	for _, v := range col.elems {
		mk := marksOfElement(v.el)
		if mk == nil || mk.TieStart {
			continue
		}
		for _, ly := range mk.Lyrics {
			if ly.Extend {
				return true
			}
		}
	}
	return false
}

// marksOfElement is what a note, a chord or a rest carries.
func marksOfElement(el model.Element) *model.Marks {
	switch e := el.(type) {
	case *model.Note:
		return &e.Marks
	case *model.Chord:
		return &e.Marks
	case *model.Rest:
		return &e.Marks
	}
	return nil
}

// pageRuleAt is the page rule written at a bar, on any staff, or nil.
func pageRuleAt(parts []*model.Part, at int) *model.PageRule {
	for _, p := range parts {
		if at < len(p.Measures) && p.Measures[at] != nil && p.Measures[at].Pages != nil {
			return p.Measures[at].Pages
		}
	}
	return nil
}

// pageRuleInForce is the page rule over a bar: the last written at it or
// before it, or the program's own where none is.
func pageRuleInForce(parts []*model.Part, at int) model.PageRule {
	for mi := at; mi >= 0; mi-- {
		if r := pageRuleAt(parts, mi); r != nil {
			return *r
		}
	}
	return model.PageRule{}
}

// pageBefore is the first bar after start that carries a page rule, and
// so begins a page, or n where none does. See model.PageRule.
func pageBefore(parts []*model.Part, start, n int) int {
	for mi := start + 1; mi < n; mi++ {
		if pageRuleAt(parts, mi) != nil {
			return mi
		}
	}
	return n
}
