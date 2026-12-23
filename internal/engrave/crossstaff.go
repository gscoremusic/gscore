/*
 * crossstaff.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"math"
	"sort"

	"github.com/stricaud/gscore/internal/model"
)

// Notes written on the staff next door.
//
// Piano writing needs this constantly. A figure belongs to one hand's
// rhythm — one beam, one voice — and runs past what that hand can reach,
// so the notes that stray are written on the other staff and the beam
// crosses between them. Writing them in the other hand's voice instead
// would put them in a different rhythm from the figure they are part of,
// which is a different piece of music.
//
// Nothing about the note changes: the same pitch, the same duration, the
// same bar. Only where it is drawn. So the mark lives on the note, the
// playback never hears about it, and everything that reads the music gets
// the same answer it always did.
//
// Two things have to follow the note across. Its height, because a C
// written on the bass staff is on a different line from the same C on the
// treble staff — so it is read against the other staff's clef. And its
// stem, which still has to reach the beam its group is under, and the
// beam is now between the two staves rather than over one of them.

// crossContext is what a staff knows about its neighbours, for the notes
// that are written on them.
//
// Set per staff by whatever is walking the staves. Empty where there is
// nothing next door, and empty during the passes that only measure widths
// — a width does not depend on which staff a notehead is drawn on, and the
// clef it is read against is all those passes need.
type crossContext struct {
	// above and below are the neighbouring staves' clefs at this point in
	// the music, and ok says whether there is such a staff at all.
	above, below       model.Clef
	hasAbove, hasBelow bool
	// dyAbove and dyBelow are how far that staff's top line is from this
	// one's, in staff spaces: negative upwards.
	//
	// Known before the staff is drawn because the gap between staves is
	// worked out before any of them are — see gapAfter, which answers
	// from what a previous pass measured and what this system holds. It
	// is zero in the measuring passes, where nothing is being drawn.
	dyAbove, dyBelow float64
	// upper and lower are the neighbouring staves' music, for what they
	// write across onto this one: see crossedIn.
	upper, lower *model.Part
}

// clefFor is the clef a note written on the neighbouring staff is read
// against, and whether there is one.
func (c crossContext) clefFor(dir model.CrossStaff) (model.Clef, bool) {
	switch dir {
	case model.OnStaffAbove:
		return c.above, c.hasAbove
	case model.OnStaffBelow:
		return c.below, c.hasBelow
	}
	return 0, false
}

// shiftFor is how far down the note is drawn from where its step would put
// it on its own staff.
func (c crossContext) shiftFor(dir model.CrossStaff) float64 {
	switch dir {
	case model.OnStaffAbove:
		return c.dyAbove
	case model.OnStaffBelow:
		return c.dyBelow
	}
	return 0
}

// crossOf is the direction an element is written in, or OnOwnStaff.
//
// A note with nowhere to go is written where it is. A pianist's right hand
// is the top staff of the system and has nothing above it; a mark asking
// for the staff above would otherwise draw the note off the top of the
// page, which is worse than ignoring it.
func (e *engraver) crossOf(el model.Element) model.CrossStaff {
	// A chord is where its notes are. All on one staff, it is drawn there
	// as a whole; split between staves, it stands on its own and sends the
	// notes that stray across one by one. See splitSteps.
	if ch, ok := el.(*model.Chord); ok && len(ch.Notes) > 0 {
		if e.split(ch) {
			return model.OnOwnStaff
		}
		return e.noteCross(ch, ch.Notes[0])
	}
	m := marksOfElement(el)
	if m == nil || m.Cross == model.OnOwnStaff {
		return model.OnOwnStaff
	}
	if _, ok := e.cross.clefFor(m.Cross); !ok {
		return model.OnOwnStaff
	}
	return m.Cross
}

/*
 * A chord split between staves.
 *
 * One chord, one stem, its heads on two staves or on three: the notes too
 * far apart for one staff are each written on the staff they sit best on,
 * and the stem runs from the furthest head on one side through the others
 * to the far end. It is still one chord in one voice — one rhythm, one
 * beam — and drawn as anything else would make it several.
 *
 * Its notes are placed by what is called here a step on the chord's own
 * staff for every head, those written across included: the step at which
 * that head would be drawn if the chord's staff carried on up or down to
 * it. Everything that reads a chord as a run of steps — its stem, its
 * beam, which heads stand a second apart, where its accidentals go — then
 * works across the staves as it does on one, because the steps are where
 * the heads are. Only what is drawn on a staff line has to be drawn on the
 * staff it belongs to: the head, its ledger lines and its dots, each read
 * against that staff and its clef. See drawChordHeads.
 */

// noteCross is the staff a note of a chord is drawn on, as crossOf says for
// an element: its own, where there is no staff that way to send it to.
func (e *engraver) noteCross(ch *model.Chord, n *model.Note) model.CrossStaff {
	c := ch.CrossOf(n)
	if _, ok := e.cross.clefFor(c); !ok {
		return model.OnOwnStaff
	}
	return c
}

// split says a chord's notes are drawn on more than one staff.
func (e *engraver) split(ch *model.Chord) bool {
	if ch == nil || len(ch.Notes) < 2 {
		return false
	}
	first := e.noteCross(ch, ch.Notes[0])
	for _, n := range ch.Notes[1:] {
		if e.noteCross(ch, n) != first {
			return true
		}
	}
	return false
}

// splitReach is how far a staff next door is taken to be, in staff spaces,
// while the staves have not been set out yet: in the passes that measure
// widths, where nothing is drawn and no distance is known. Far enough that
// heads on two staves are never taken for a second, which is all those
// passes ask.
const splitReach = staffHeight + 6

// splitShift is how far down the staff dir is from the chord's own, in
// staff spaces.
func (e *engraver) splitShift(dir model.CrossStaff) float64 {
	if dir == model.OnOwnStaff {
		return 0
	}
	if dy := e.cross.shiftFor(dir); dy != 0 {
		return dy
	}
	return float64(dir) * splitReach
}

// splitHead is where one note of a split chord is drawn: the step it sits
// at on the staff it is drawn on, against that staff's clef, how far down
// that staff is, and which it is.
type splitHead struct {
	step  int
	dy    float64
	cross model.CrossStaff
}

// splitHeadOf reads one note of a chord split between staves.
func (e *engraver) splitHeadOf(clef model.Clef, ch *model.Chord, n *model.Note) splitHead {
	dir := e.noteCross(ch, n)
	if c, ok := e.cross.clefFor(dir); ok {
		clef = c
	}
	return splitHead{step: e.noteStep(clef, n), dy: e.splitShift(dir), cross: dir}
}

// chordSteps is the step of every note of a chord, on the staff the chord is
// drawn on: for a chord split between staves, the step each head stands at
// counted on from this staff, to the nearest step. See the note above.
func (e *engraver) chordSteps(clef model.Clef, ch *model.Chord) []int {
	steps := make([]int, len(ch.Notes))
	split := e.split(ch)
	for i, n := range ch.Notes {
		if !split {
			steps[i] = e.noteStep(clef, n)
			continue
		}
		h := e.splitHeadOf(clef, ch, n)
		steps[i] = h.step - int(math.Round(2*h.dy))
	}
	return steps
}

// splitInk records what has been drawn since from as standing between the
// staves, for a chord split between them: its stem runs from one staff to
// the next, and counted as this staff's ink it would push the staves apart
// by as much as it reaches, and its stem would grow with them.
func (e *engraver) splitInk(ps []*placed, from mark) {
	for _, p := range ps {
		if p.split {
			e.noteCrossInk(from, model.OnOwnStaff)
			return
		}
	}
}

// setCross tells a staff where its neighbours are and what they are
// written in.
//
// dyAbove and dyBelow are passed in rather than worked out, because only
// the caller knows them: the walk that draws the staves is the thing that
// decides how far apart they go.
func (e *engraver) setCross(parts []*model.Part, pi, at int, dyAbove, dyBelow float64) {
	e.cross = crossContext{}
	if pi > 0 {
		e.cross.above = e.clefAt(parts[pi-1], at)
		e.cross.hasAbove = true
		e.cross.dyAbove = dyAbove
		e.cross.upper = parts[pi-1]
	}
	if pi+1 < len(parts) {
		e.cross.below = e.clefAt(parts[pi+1], at)
		e.cross.hasBelow = true
		e.cross.dyBelow = dyBelow
		e.cross.lower = parts[pi+1]
	}
}

// crossIn is a stretch of a bar during which a neighbour has a note
// written across onto this staff, and which neighbour: OnStaffAbove for
// the staff above, OnStaffBelow for the one below.
type crossIn struct {
	from, to model.Duration
	dir      model.CrossStaff
}

// crossedIn is what the neighbouring staves write across onto this one in
// a bar, and when. Those notes are a line of music on this staff as much
// as its own are, while they sound: see setStemDirections.
func (e *engraver) crossedIn(measure int) []crossIn {
	var out []crossIn
	from := func(p *model.Part, sent, dir model.CrossStaff) {
		if p == nil || measure >= len(p.Measures) {
			return
		}
		for _, v := range p.Measures[measure].Voices {
			at := model.Duration{Num: 0, Den: 1}
			for _, el := range v.Elements {
				d := el.Duration()
				switch x := el.(type) {
				case *model.Note:
					if x.Marks.Cross == sent && !x.Marks.Hidden {
						out = append(out, crossIn{from: at, to: at.Add(d), dir: dir})
					}
				case *model.Chord:
					// Any of its notes: a chord split between the
					// staves puts that much of itself on this one.
					for _, n := range x.Notes {
						if x.CrossOf(n) == sent && !x.Marks.Hidden {
							out = append(out, crossIn{from: at, to: at.Add(d), dir: dir})
							break
						}
					}
				}
				at = at.Add(d)
			}
		}
	}
	from(e.cross.upper, model.OnStaffBelow, model.OnStaffAbove)
	from(e.cross.lower, model.OnStaffAbove, model.OnStaffBelow)
	return out
}

// crossedOver says which neighbour has a note written onto this staff
// while any of these sound, or OnOwnStaff for none. The staff above when
// both do, which is the commoner and is what the stems give way to.
func (e *engraver) crossedOver(ps ...*placed) model.CrossStaff {
	got := model.OnOwnStaff
	for _, p := range ps {
		if p.cross != model.OnOwnStaff {
			continue
		}
		var d model.Duration
		switch {
		case p.note != nil:
			d = p.note.Duration()
		case p.chord != nil:
			d = p.chord.Duration()
		default:
			continue
		}
		end := p.start.Add(d)
		for _, in := range e.crossIns {
			if in.from.Cmp(end) < 0 && p.start.Cmp(in.to) < 0 {
				if in.dir == model.OnStaffAbove {
					return in.dir
				}
				got = in.dir
			}
		}
	}
	return got
}

// crossStemLeast is the shortest stem a group crossing the staves is
// drawn with, from the nearest notehead on either side to the beam.
//
// Short of a stem's length from no notehead on either side, wherever the
// middle falls: staves set close together would otherwise give the notes
// stubs of stems, and a beam hugging the notes it joins reads as a line
// ruled under them rather than as their beam.
const crossStemLeast = 2.5

// crossBeamY is where the beam of a group that crosses the staves goes.
//
// Between them, which is where a reader expects it and where there is room
// for it: a beam over the upper staff with stems running down past the
// lower one's top line crosses everything written between the two, and a
// beam under the lower staff does the same upwards.
//
// Midway between the staff lines nearest each other — the bottom line of
// the upper staff and the top line of the lower — so the stems coming from
// each side are about as long as each other.
func (e *engraver) crossBeamY(g []*placed) (float64, bool) {
	// From the staves' near lines, not from their tops. Measured from the
	// upper staff's top line, the middle was two spaces up — the beam ran
	// along under the treble staff and the left hand's notes written up
	// there hung off it on stems a space long.
	near, far, dir := e.crossHeads(g)
	var y float64
	switch dir {
	case model.OnStaffBelow:
		// This staff and the one under it: between this staff's bottom
		// line and that staff's top line.
		y = e.y + (e.staffH()+e.cross.dyBelow)/2
	case model.OnStaffAbove:
		// The staff above and this one: between that staff's bottom line
		// and this one's top.
		y = e.y + (e.cross.dyAbove+e.staffH())/2
	default:
		return 0, false
	}
	// A stem's length from the heads on each side: the ones written
	// across, and the ones at home.
	if !math.IsInf(near, -1) {
		y = math.Max(y, near+crossStemLeast)
	}
	if !math.IsInf(far, 1) {
		y = math.Min(y, far-crossStemLeast)
	}
	return y, true
}

// crossSpan is a stretch of a staff's drawing that belongs to the notes it
// writes across: the heads drawn on a neighbour, which are that
// neighbour's ink, or the stems and beam of a group joining the two, which
// are neither staff's and stand in the gap because that is where they go.
type crossSpan struct {
	from, to mark
	// onto is where the ink stands: the staff above or below for heads
	// drawn there, OnOwnStaff for what is drawn in the gap.
	onto model.CrossStaff
}

// noteCrossInk records what has been drawn since from as written across.
func (e *engraver) noteCrossInk(from mark, onto model.CrossStaff) {
	e.crossInk = append(e.crossInk, crossSpan{from: from, to: e.marked(), onto: onto})
}

// gapOutline is the staff's outline as the gap to its neighbours is
// measured from: everything this staff drew except what it wrote across.
//
// The gap is set from what the last drawing reached into it, and a group
// crossing between two staves reaches into it by definition. Measured
// with it, the left hand's figure that climbs onto the treble staff had
// the bass staff reaching up past the treble staff's top line, the gap
// was opened by that much, and the stems, which run from each staff to a
// beam halfway between, grew with it: the two hands of a piano came out
// fourteen spaces apart around one bar of eighths. The heads still count,
// on the staff they are drawn on — see the second result, which the
// caller adds to that staff's outline once it has one.
//
// sky is returned as it is when nothing was written across.
func (e *engraver) gapOutline(sky *skyline) (*skyline, []crossSpan) {
	if len(e.crossInk) == 0 {
		return sky, nil
	}
	return e.outlineWithout(func(crossSpan) bool { return true })
}

// homeOutline is the staff's outline as the marks outside it are placed
// against: everything this staff drew except what it drew on a
// neighbour. What stands in the gap — a beam between the staves — is
// still in the way and stays in.
//
// A right hand's dynamics go under the right hand. Placed against all of
// its ink they went under its chords written on the bass staff, which is
// in among the left hand's notes: the Altès Andantino had its diminuendo
// ruled through the left hand's eighths and its pp printed on them.
//
// sky is returned as it is when nothing was drawn on a neighbour.
func (e *engraver) homeOutline(sky *skyline) *skyline {
	away := func(sp crossSpan) bool { return sp.onto != model.OnOwnStaff }
	for _, sp := range e.crossInk {
		if away(sp) {
			out, _ := e.outlineWithout(away)
			return out
		}
	}
	return sky
}

// outlineWithout is the staff's outline less the spans of crossInk that
// drop says to leave out, and those spans that were drawn on a neighbour.
func (e *engraver) outlineWithout(drop func(crossSpan) bool) (*skyline, []crossSpan) {
	// In drawing order, and with whatever was recorded inside a span
	// already recorded left out: a group's beam drawn round a head drawn
	// across would otherwise be walked twice.
	spans := make([]crossSpan, 0, len(e.crossInk))
	for _, sp := range e.crossInk {
		if !drop(sp) {
			continue
		}
		for len(spans) > 0 && within(spans[len(spans)-1], sp) {
			spans = spans[:len(spans)-1]
		}
		if len(spans) > 0 && within(sp, spans[len(spans)-1]) {
			continue
		}
		spans = append(spans, sp)
	}
	sort.SliceStable(spans, func(i, j int) bool { return spans[i].from.before(spans[j].from) })

	out := newSkyline(e.staffX0, e.staffX1, e.staffTop, e.staffH())
	at := e.staffMark
	var heads []crossSpan
	for _, sp := range spans {
		e.addRange(out, at, sp.from)
		at = sp.to
		if sp.onto != model.OnOwnStaff {
			heads = append(heads, sp)
		}
	}
	e.addRange(out, at, e.marked())
	return out, heads
}

// within says whether span a lies inside span b.
func within(a, b crossSpan) bool {
	return !a.from.before(b.from) && !b.to.before(a.to)
}

// before orders two marks, which only ever grow together.
func (m mark) before(o mark) bool {
	if m.glyphs != o.glyphs {
		return m.glyphs < o.glyphs
	}
	if m.lines != o.lines {
		return m.lines < o.lines
	}
	if m.quads != o.quads {
		return m.quads < o.quads
	}
	if m.curves != o.curves {
		return m.curves < o.curves
	}
	return m.texts < o.texts
}

// crossHeads is the nearest notehead above the beam of a group crossing
// the staves and the nearest below it, and which way the group crosses:
// OnOwnStaff for a group that does not, and for one spread over three
// staves, which is not a thing a pianist's hands can do and not a thing
// this draws — its beam stays where it would have been. A side with no
// heads on it is infinitely far away.
//
// Crossing up, the staff above is already drawn, and what it put under
// itself is over the beam as surely as its notes are: words under the
// right hand saying "l.h." at the very place the left hand's figure
// climbs up to meet it had the beam drawn through them. The heads are
// read as their centres and ink as its edge, half a head nearer.
func (e *engraver) crossHeads(g []*placed) (near, far float64, dir model.CrossStaff) {
	below, above, home, whole := false, false, false, false
	for _, p := range g {
		crosses := []model.CrossStaff{p.cross}
		if p.split {
			crosses = crosses[:0]
			for _, n := range p.chord.Notes {
				crosses = append(crosses, e.noteCross(p.chord, n))
			}
		} else {
			whole = whole || p.rest == nil
		}
		for _, c := range crosses {
			switch c {
			case model.OnStaffBelow:
				below = true
			case model.OnStaffAbove:
				above = true
			default:
				home = home || p.rest == nil
			}
		}
	}
	// Crossing is notes on both staves. A group wholly on the other one
	// is drawn there as an ordinary group: see drawGroup. So is a group of
	// nothing but chords split between the staves, which is a run of
	// chords and not a figure going from one hand to the other: its beam
	// goes outside, where it would go on one staff, rather than through
	// the middle of every stem.
	if below == above || !home || !whole {
		return 0, 0, model.OnOwnStaff
	}
	// Crossing up, the heads written across are the ones over the beam;
	// crossing down, the ones at home are. See beamSides.
	dir = model.OnStaffBelow
	if above {
		dir = model.OnStaffAbove
	}
	near, far = math.Inf(-1), math.Inf(1)
	x0, x1 := math.Inf(1), math.Inf(-1)
	for _, p := range g {
		over, under := e.beamSides(p, dir)
		near, far = math.Max(near, over), math.Min(far, under)
		x0, x1 = math.Min(x0, p.x), math.Max(x1, p.x+e.headW(p.value))
	}
	if above && e.aboveSky != nil {
		near = math.Max(near, e.aboveSky.reach(x0, x1, true)+0.5)
	}
	return near, far, dir
}

// noteCrossRoom records how much wider the gap a group crosses would have
// to be for its beam to fit, the stems on both sides at least
// crossStemLeast long. Negative where there is room to spare.
//
// The gap is measured without the group in it — see gapOutline — so this
// is what says the group needs the gap at all. It is a difference and not
// a height, which is what keeps it still from one drawing to the next:
// the heads over the beam are all on the upper staff and the ones under
// it on the lower, so the room between them grows with the gap one for
// one, and a gap opened by the shortfall is a gap with no shortfall left.
// Taken from the drawing rather than the count, because a chord that
// takes its notes from both staves is something only the drawing has
// worked out.
func (e *engraver) noteCrossRoom(g []*placed, stack float64) {
	near, far, dir := e.crossHeads(g)
	if math.IsInf(near, -1) || math.IsInf(far, 1) {
		return
	}
	short := 2*crossStemLeast + stack - (far - near)
	switch dir {
	case model.OnStaffBelow:
		e.crossShortBelow = math.Max(e.crossShortBelow, short)
	case model.OnStaffAbove:
		e.crossShortAbove = math.Max(e.crossShortAbove, short)
	}
}

// overCrossBeam says whether a note of a group crossing dir is one of the
// notes over the beam, which take their stems down to it. Never a chord
// split between the staves, which has heads on both sides of it.
func overCrossBeam(p *placed, dir model.CrossStaff) bool {
	if p.split {
		return false
	}
	return (p.cross != model.OnOwnStaff) == (dir == model.OnStaffAbove)
}

// beamSides is how near an element's heads come to a beam between the
// staves of a group crossing dir: the lowest of those over it and the
// highest of those under it, or infinitely far for a side it has none on.
//
// A chord split between the staves has heads on both, and its stem runs
// from the lowest of them to the highest, through the beam: one chord,
// one stem, and the beam fastened to it where it crosses the gap.
func (e *engraver) beamSides(p *placed, dir model.CrossStaff) (over, under float64) {
	over, under = math.Inf(-1), math.Inf(1)
	if !p.split {
		if overCrossBeam(p, dir) {
			return e.y + p.crossDY + stepY(float64(p.lo)), under
		}
		return over, e.y + p.crossDY + stepY(float64(p.hi))
	}
	for _, n := range p.chord.Notes {
		h := e.splitHeadOf(p.clef, p.chord, n)
		y := e.y + h.dy + stepY(float64(h.step))
		// On the upper of the two staves the beam runs between.
		if h.cross == model.OnStaffAbove || (dir == model.OnStaffBelow && h.cross == model.OnOwnStaff) {
			over = math.Max(over, y)
		} else {
			under = math.Min(under, y)
		}
	}
	return over, under
}

// splitEnds is where the top and bottom heads of a chord split between
// staves are drawn: exactly, which its steps are not. See chordSteps.
func (e *engraver) splitEnds(p *placed) (top, bottom float64) {
	top, bottom = math.Inf(1), math.Inf(-1)
	for _, n := range p.chord.Notes {
		h := e.splitHeadOf(p.clef, p.chord, n)
		y := e.y + h.dy + stepY(float64(h.step))
		top, bottom = math.Min(top, y), math.Max(bottom, y)
	}
	return top, bottom
}

// crossStemX is where the stem of a note in a group crossing dir stands:
// on the left of a note over the beam, its stem going down, and on the
// right of one under it, as it is for a chord split between the staves,
// whose stem comes up from its lowest head.
func (e *engraver) crossStemX(p *placed, dir model.CrossStaff) float64 {
	if overCrossBeam(p, dir) {
		return p.x + e.stemTh()/2
	}
	return p.x + e.headW(p.value) - e.stemTh()/2
}

// crossInkClear is how far a beam between the staves keeps from ink that
// is not its own group's.
const crossInkClear = 0.5

// crossBeamLine is the beam of a group crossing the staves, as the height
// it has at each stem: slanted the way the figure goes where it fits, and
// level at flat where it does not.
//
// A level beam over a figure climbing from the bass staff to the treble
// hides which way it goes, which is the one thing a beam shows. So it
// slants as any beam does, by the table in beamSlantFor read off the
// interval between its outer notes as they are drawn — steps on two
// staves under two clefs are no measure of anything — and then slides up
// or down until every stem is crossStemLeast long and the beam clears
// what else is in the gap: the staff above, finished before this one, and
// what this staff has drawn there itself. Where no height does all of
// that, something is in the way of the slant, and the beam lies level
// where it always did.
func (e *engraver) crossBeamLine(g []*placed, flat, stack float64) []float64 {
	level := func() []float64 {
		ys := make([]float64, len(g))
		for i := range ys {
			ys[i] = flat
		}
		return ys
	}
	_, _, dir := e.crossHeads(g)
	if dir == model.OnOwnStaff || len(g) < 2 {
		return level()
	}
	// Each note's head nearest the beam, and its stem.
	heads := make([]float64, len(g))
	xs := make([]float64, len(g))
	for i, p := range g {
		// A chord split between the staves by its heads under the beam,
		// where its stem comes up from, as a note under it would.
		over, under := e.beamSides(p, dir)
		heads[i] = under
		if overCrossBeam(p, dir) {
			heads[i] = over
		}
		xs[i] = e.crossStemX(p, dir)
	}
	xa, xb := xs[0], xs[len(xs)-1]
	if xb <= xa {
		return level()
	}
	first, last := heads[0], heads[len(heads)-1]
	// Level over a figure that goes nowhere: inner notes past both ends,
	// on both sides, is a figure turning back on itself.
	lo, hi := math.Min(first, last), math.Max(first, last)
	over, under := false, false
	for _, y := range heads[1 : len(heads)-1] {
		over = over || y < lo
		under = under || y > hi
	}
	if over && under {
		return level()
	}
	var fall float64
	switch steps := math.Round(2 * (hi - lo)); {
	case steps == 0:
		return level()
	case steps == 1:
		fall = 0.5
	case steps == 2:
		fall = 1
	case steps <= 6:
		fall = 1.5
	default:
		fall = 2
	}
	fall = math.Min(fall*e.opt.Spacings.BeamSlant, 0.3*(xb-xa))
	if last < first {
		fall = -fall
	}
	slope := fall / (xb - xa)
	xm := (xa + xb) / 2
	// The line is c + slope·(x − xm); each thing that must stay over the
	// beam puts a floor under c, and each that must stay under it a
	// ceiling.
	floor, ceil := math.Inf(-1), math.Inf(1)
	for i, p := range g {
		off := slope * (xs[i] - xm)
		over, under := e.beamSides(p, dir)
		if !math.IsInf(over, -1) {
			floor = math.Max(floor, over+crossStemLeast-off)
		}
		if !math.IsInf(under, 1) {
			ceil = math.Min(ceil, under-crossStemLeast-off)
		}
	}
	// The ink in the gap, sample by sample along the beam.
	var overInk, underInk *skyline // what lies over the beam, and under it
	own := e.ownGapInk()
	if dir == model.OnStaffAbove {
		overInk, underInk = e.aboveSky, own
	} else {
		overInk, underInk = own, nil
	}
	half := e.stemTh()
	for x := xa - half; x < xb+half; x += skylineStep {
		off := slope * (x - xm)
		if overInk != nil {
			if y := overInk.reach(x, x+skylineStep, true); !math.IsInf(y, 0) {
				floor = math.Max(floor, y+crossInkClear+stack-off)
			}
		}
		if underInk != nil {
			if y := underInk.reach(x, x+skylineStep, false); !math.IsInf(y, 0) {
				ceil = math.Min(ceil, y-crossInkClear-stack-off)
			}
		}
	}
	// And between the staves, both ends of it. The staff above is in its
	// outline when it has been drawn; the one below has not been, when
	// the group crosses down to it, and this staff's own ink is only ink.
	offA, offB := slope*(xa-xm), slope*(xb-xm)
	gapBottom := e.y // crossing up: this staff's top line
	if dir == model.OnStaffBelow {
		floor = math.Max(floor, e.y+e.staffH()+crossInkClear+stack-math.Min(offA, offB))
		gapBottom = e.y + e.cross.dyBelow
	}
	ceil = math.Min(ceil, gapBottom-crossInkClear-stack-math.Max(offA, offB))
	if floor > ceil {
		return level()
	}
	c := math.Min(math.Max(flat, floor), ceil)
	ys := make([]float64, len(g))
	for i := range g {
		ys[i] = c + slope*(xs[i]-xm)
	}
	return ys
}

// ownGapInk is what this staff has drawn so far, less what it wrote
// across: the outline a beam between the staves is kept clear of on its
// own side. Kept and extended like staffOutline, for the same reason.
func (e *engraver) ownGapInk() *skyline {
	if e.ownInk == nil {
		e.ownInk = newInkline(e.staffX0, e.staffX1)
		e.ownInkAt, e.ownInkSpan = e.staffMark, 0
	}
	for ; e.ownInkSpan < len(e.crossInk); e.ownInkSpan++ {
		sp := e.crossInk[e.ownInkSpan]
		if sp.from.before(e.ownInkAt) {
			// Inside or overlapping one already passed over.
			if e.ownInkAt.before(sp.to) {
				e.ownInkAt = sp.to
			}
			continue
		}
		e.addRange(e.ownInk, e.ownInkAt, sp.from)
		e.ownInkAt = sp.to
	}
	now := e.marked()
	e.addRange(e.ownInk, e.ownInkAt, now)
	e.ownInkAt = now
	return e.ownInk
}
