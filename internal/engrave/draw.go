/*
 * draw.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2001-2005 Sebastien Tricaud
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/smufl"
)

// placed is one element with its position worked out, held until the whole
// measure is known.
//
// Drawing cannot happen element by element, because a beam belongs to a group
// of notes and its slope depends on where the first and last of them sit. The
// C engine drew straight to the screen inside realize_object() and so could
// never beam across anything.
type placed struct {
	x float64
	// beatX is where its beat falls: the x of its column, which x starts
	// as and leaves when the element is moved — a voice stepping aside, a
	// bar of rest centred. What is read on the beat, a chord symbol, stays
	// here.
	beatX float64
	index int
	// voice is which line of music on this staff it belongs to. Zero for
	// the only one, which is nearly always. It decides which way the stem
	// goes and what may be beamed to what.
	voice int
	// order is where it stands in its own voice, which together with
	// voice is how an edit names it. See ElementPos.Index.
	order int

	note  *model.Note
	chord *model.Chord
	rest  *model.Rest
	// symbol is a mark standing in the bar on its own rather than
	// attached to a note: a sign somebody drew and put where they wanted
	// it. It has no duration and takes no slot of its own.
	symbol *model.SymbolElement

	step   int // staff step of a note, or the outer note of a chord
	lo, hi int // a chord's range; equal to step for a single note
	// clef is the one this element was placed against, which is the one in
	// force where it stands rather than the one the bar happens to end in.
	//
	// The columns of a bar are placed as the walk reaches them, so a clef
	// written partway through moves everything after it and nothing
	// before. The noteheads were drawn in a second pass afterwards, from
	// whatever clef that bar had finished in — so in a bar that changes
	// clef, every note before the change was drawn against the clef that
	// comes after it, while its own stem was drawn against the right one.
	// Bar 149 of Danse Macabre came out as four noteheads on one staff
	// with a stem hanging in the air a sixth above them.
	clef  model.Clef
	value model.NoteValue
	dots  int
	// dotsEnd is where the last of its dots finishes, once they are drawn:
	// the right edge a tie leaving this note has to clear. Zero until the
	// dots are drawn, and for a note with none.
	dotsEnd float64
	start   model.Duration // position from the start of the measure
	width   float64

	// fullBar says this rest is the whole of its bar's silence.
	//
	// A bar nobody plays is written as a semibreve rest hung under the
	// fourth line, whatever the meter is — that is the sign for "this bar
	// is silent" and not a note value, which is why it is the same mark
	// in 3/4 as in 4/4 and why no dot is written after it. Drawn from the
	// length instead, a silent bar of 3/4 came out as a dotted minim rest
	// and one of 6/8 as a dotted crotchet: the right arithmetic and a
	// sign no edition prints.
	fullBar bool

	// stemDir is the direction this note's stem is really drawn in: 1 up,
	// -1 down, 0 before it has been settled.
	//
	// It is not the same question as "which way would this note point on its
	// own". A beam serves a whole group and can only point one way, so a low
	// note inside a group of high ones has its stem turned down against its
	// own inclination — and everything placed on the other side from the
	// stem has to follow the stem that is there, not the one the note would
	// have had alone. That was how a slur over a rising run came to be drawn
	// underneath it, through the beam.
	stemDir int

	// restShift is how far this rest is moved to keep out of the other
	// voice's way, in staff steps: upward for the voice that stems up,
	// downward for the one that stems down, and zero on a staff with a
	// single line of music, where a rest stays in the middle where it
	// belongs. See restClear.
	//
	// Not stemDir, which a rest has no use for and which other things read
	// as "this note has a stem pointing that way".
	restShift int

	// cross says this element is written on the staff above or below the
	// one it belongs to, and crossDY how far that is. See crossstaff.go.
	// Its step has already been read against that staff's clef, so
	// everything that works in steps goes on working; only the y it is
	// drawn at has to move.
	cross   model.CrossStaff
	crossDY float64
	// split says this is a chord whose notes are drawn on more than one
	// staff, each sent across on its own: see chordSteps. Its own cross is
	// then OnOwnStaff, and its lo and hi reach onto the staves it spans.
	split bool
}

// placedOf describes one element: what it is, how it is written, and where it
// sits on the staff. Not where it sits along the bar — that is the one thing
// about an element the spacing decides rather than reads, and the spacing has
// to be able to ask these same questions before it can decide it.
func (e *engraver) placedOf(clef model.Clef, el model.Element, at model.Duration) *placed {
	// Written on the staff next door, where it says so and there is one.
	// The clef is swapped before anything is read off it, because which
	// line a pitch sits on is the clef's answer and this note is being
	// read on another staff: a C that is a ledger line under the treble
	// staff is the third space of the bass staff.
	cross := e.crossOf(el)
	if cross != model.OnOwnStaff {
		if c, ok := e.cross.clefFor(cross); ok {
			clef = c
		}
	}
	p := &placed{start: at, clef: clef, cross: cross,
		crossDY: e.cross.shiftFor(cross)}
	switch el := el.(type) {
	case *model.Note:
		p.note = el
		p.step = e.noteStep(clef, el)
		p.lo, p.hi = p.step, p.step
		p.value, p.dots = written(el.WrittenDuration(el.Dur))
	case *model.Chord:
		p.chord = el
		p.split = e.split(el)
		p.lo, p.hi = e.chordRange(clef, el)
		p.step = p.hi
		p.value, p.dots = written(el.WrittenDuration(el.Dur))
	case *model.SymbolElement:
		// It sits where a note would, so that it is placed against the
		// staff and not against the bottom line, and so that a bar of
		// nothing but a symbol still gives it somewhere to stand.
		p.symbol = el
		p.value = model.Quarter
		p.step, p.lo, p.hi = middleStep, middleStep, middleStep
	case *model.Rest:
		p.rest = el
		p.value, p.dots = written(el.WrittenDuration(el.Dur))
		// A rest is drawn on the middle line, and anything placed against
		// it — a fermata over it, a hairpin closing on it — is placed from
		// the same position rather than from the bottom line, which is
		// where a step of zero would have put it.
		p.step, p.lo, p.hi = middleStep, middleStep, middleStep
	default:
		p.value = model.Quarter
	}
	return p
}

// marks are what this element carries: its articulations, its dynamic, and
// the ends of anything reaching across it.
//
// A rest has them too, and saying it had none lost every one. A crescendo
// that closes on a rest is ordinary writing — a player holds the swell to the
// end of the phrase and the phrase ends in silence — and the engraver never
// saw the mark that closed it, so the hairpin stayed open and was drawn to
// the right margin of that system and of every system after it, for the rest
// of the piece. The same went for a fermata over a rest, a dynamic written at
// one, and a chord symbol over a bar's rest in a chart.
func (p *placed) marks() *model.Marks {
	switch {
	case p.note != nil:
		return &p.note.Marks
	case p.chord != nil:
		return &p.chord.Marks
	case p.rest != nil:
		return &p.rest.Marks
	}
	return nil
}

// beamable reports whether the element can carry a beam: a note or chord of an
// eighth or shorter, and a rest of an eighth or shorter that was put under a
// beam by hand. Any other rest and anything longer break a group.
func (p *placed) beamable() bool {
	// A beam joins stems, so a symbol standing in the bar on its own, which
	// has none, breaks the group.
	if p.symbol != nil {
		return false
	}
	// So does a rest, left to the engraver. A beam over a rest is written
	// often enough — the silent sixteenth inside a syncopated beat, kept
	// under the beam so the beat still reads as one — and it is never what
	// the beat alone asks for: it is said by hand, the way any beam is.
	if p.rest != nil && !beamedByHand(p.rest.Beam) {
		return false
	}
	if m := p.marks(); m != nil && m.Stemless {
		return false
	}
	// A note in a two-note tremolo carries beams of its own, drawn between
	// its stem and its partner's. Beaming it to its neighbours as well
	// would put two sets of beams on one stem.
	if m := p.marks(); m != nil && m.Tremolo.Paired() {
		return false
	}
	return p.value >= model.Eighth
}

func (p *placed) flags() int { return p.value.Flags() }

// beamedByHand says a beam mark puts its element under a beam.
func beamedByHand(b model.Beam) bool {
	return b == model.BeamStart || b == model.BeamContinue || b == model.BeamStop
}

// sounded is the notes and chords of a group: what has a stem. The rests
// under its beam are left out.
func sounded(g []*placed) []*placed {
	for i, p := range g {
		if p.rest == nil {
			continue
		}
		out := append([]*placed{}, g[:i]...)
		for _, q := range g[i+1:] {
			if q.rest == nil {
				out = append(out, q)
			}
		}
		return out
	}
	return g
}

// barlineAt is where a measure's closing barline goes: at the column the next
// bar starts in, less the air that belongs after the line.
//
// Not where this staff's own music happened to reach. Every staff of a system
// shares the columns, and barlines lining up is the whole point of a score —
// it is how the eye reads down a system and finds the same beat on every
// staff. Each staff drew its own line at the end of its own notes, so a
// system came out with a ragged edge rather than a column: over a staff space
// of disagreement in a band score, and worst at the end of the piece, where
// nine staves finished the last bar at nine different places.
// It is measured with the system's stretch and not the staff's own. Each
// staff fills its column at whatever rate its content needs — a bar of four
// eighths and a bar of one half note are stretched differently to end in the
// same place — and scaling the gap after the barline by that rate is the same
// mistake one step further on.
func (e *engraver) barlineAt(end, right float64) float64 {
	return end - (e.opt.Spacings.AfterBarline+right)*e.stretch
}

// drawMeasure lays out and draws one measure between two columns, returning
// the x it ends at.
//
// x is where the bar's own music starts and end is where the next bar starts;
// the barline goes between them, at the place every staff agrees on.
func (e *engraver) drawMeasure(part *model.Part, b measureBox, x, end float64, stretch float64) float64 {
	e.barIndex = b.index
	sp := e.opt.Spacings
	start := x

	// The clef this bar is read against. A staff is not one clef: a hand
	// drops into the bass for a phrase and comes back, and every notehead
	// after the sign is placed by it.
	if b.m.Clef != nil {
		e.clef = *b.m.Clef
	}
	// And the key this bar is read against, for the same reason: a bar can
	// turn the key partway through, and what is drawn then depends on what
	// was in force before it.
	e.key = e.keyAt(part, b.index)

	// A clef, key or meter change is written at the head of the bar it takes
	// effect in, before any of its music.
	if b.prefix > 0 {
		x = e.drawSignatureChange(part, b, x)
	}
	// An open repeat the bar carries in front of its music, after the
	// clef, key and meter: the first bar's, which has no bar before it to
	// close with one.
	if b.m.OpenRepeat {
		x = e.drawOpenRepeat(x)
	}
	// And the one the line above left for the head of this one: the bar
	// before closes with an opening repeat, and the line ended between
	// them. See repeathead.go.
	e.drawHeadRepeat(part, b.index)

	// Where the bar's own music begins, after any key or meter change written
	// at its head: the first beat belongs over the first note, not over the
	// new key signature in front of it.
	music := x
	// Kept for the words set against the bar's edges rather than its notes.
	// See drawTexts.
	_, barRight := e.barlineRoom(e.closing(b.m, b.index))
	e.barLeft, e.barRight = music, e.barlineAt(end, barRight)
	// The columns, for the row of beat marks over the staff. Collected here
	// because this is the only place that knows where a column ended up.
	var anchors []beatAnchor

	// How much of each column's slack a pressed line keeps. One, unless
	// the line is pressed below the width the music asked for.
	k := squeezeOf(b.slots, stretch)
	items := make([]*placed, 0, len(b.slots))
	// The columns as well, for setting the voices apart once the stems
	// are known.
	var cols [][]*placed
	for i := range b.slots {
		s := &b.slots[i]
		// The column's drawn width. Pulled out, it stretches with the
		// line; pressed in, it keeps its floor and gives up only what is
		// above it. See squeezeOf.
		width := s.width * stretch
		if stretch < 1 {
			width = s.least + (s.width-s.least)*k
		}
		// What stands in front of the column — a clef, an accidental, the
		// voice that steps aside — is ink as well, and is pressed no more
		// than a floor is.
		lead := s.lead * stretch
		if stretch < 1 {
			lead = s.lead
		}
		x += lead
		if e.collectBeats {
			anchors = append(anchors, beatAnchor{at: s.at, x: x})
		}

		// Everything that starts at this moment, whatever voice it is in,
		// at the same x. That is what makes two lines of music on one staff
		// read as two lines rather than as one long one.
		// A clef written in the middle of a bar: the sign goes in front of
		// the note it belongs to, and everything from there on is read
		// against it. The room for it was booked by clefLead.
		for _, v := range s.elems {
			m := marksOf(v.el)
			if m == nil || m.Clef == nil || e.opt.HideClef {
				continue
			}
			if *m.Clef == e.clef {
				// A change to the clef that is already here changes
				// nothing, and the sign for it says nothing. MuseScore
				// writes the clef again at the head of each movement of a
				// sonata, where the staff is in that clef already — so the
				// Presto of the Moonlight opened with a bass clef at the
				// head of the system and a second bass clef printed
				// against the first note, one behind the other, as though
				// something had changed between them.
				break
			}
			e.clef = *m.Clef
			name, _ := smufl.ClefGlyph(e.clef)
			w := e.font.Advance(name) * clefChangeScale
			// In front of the accidental as well as the note. A sharp
			// stands to the left of the notehead it belongs to, in the
			// same place the clef was being drawn, and the two were
			// printed on top of each other — which is what the left hand
			// of Danse Macabre at bar 149 looked like. clefLead books the
			// room for both, so there is somewhere to put it.
			cx := x - e.accidentalLead(e.clef, v.el) - w - e.opt.Spacings.ClefAfter
			e.putClef(Glyph{
				Name: name,
				X:    cx,
				Y:    e.y + stepY(clefRefStep(e.clef)),
				Size: clefChangeSize,
			})
			at := v.order
			e.lay.Headers = append(e.lay.Headers, HeaderPos{
				Part: e.partIndex, Measure: b.index, Kind: "clef", Change: true,
				At: &at, Voice: v.voice,
				X0: cx, X1: cx + w, Top: e.y - 1, Bottom: e.y + e.staffH() + 1,
			})
			break
		}

		// And a key written in the middle of a bar: the double bar in the
		// middle of a measure that opera and film music are full of. The
		// naturals that cancel the old signature come first, as they do
		// at the head of a bar, and then the new one's own accidentals.
		// The room was booked by keyLead.
		for _, v := range s.elems {
			m := marksOf(v.el)
			if m == nil || m.Key == nil || e.opt.HideKeySignature {
				continue
			}
			if *m.Key == e.key {
				break // a turn to the key already in force says nothing
			}
			from := e.key
			naturals, accidentals := keyChangeSteps(e.clef, from, *m.Key)
			lead := e.keyLead(e.clef, from, *m.Key)
			e.key = *m.Key
			sp := e.opt.Spacings
			at := x - e.accidentalLead(e.clef, v.el) - lead + sp.ClefAfter
			for _, step := range naturals {
				e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
					Name: "accidentalNatural", X: at,
					Y: e.y + stepY(float64(step)),
				})
				at += e.font.Advance("accidentalNatural") + sp.BetweenKeyAccidentals
			}
			if len(naturals) > 0 && len(accidentals) > 0 {
				at += sp.AfterKeyCancel
			}
			glyph := "accidentalSharp"
			if m.Key.Fifths < 0 {
				glyph = "accidentalFlat"
			}
			for _, step := range accidentals {
				e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
					Name: glyph, X: at, Y: e.y + stepY(float64(step)),
				})
				at += e.font.Advance(glyph) + sp.BetweenKeyAccidentals
			}
			break
		}

		col := make([]*placed, 0, len(s.elems))
		for _, v := range s.elems {
			p := e.placedOf(e.clef, v.el, s.at)
			p.x, p.index, p.width = x, v.index, width
			p.beatX = x
			p.voice, p.order = v.voice, v.order
			items = append(items, p)
			col = append(col, p)
		}
		cols = append(cols, col)

		x += width
	}
	if len(b.slots) == 0 {
		x += sp.NoteBase * 2 * stretch
	}
	// Now that the bar has been laid out, where its beats fell can be read
	// off it. Before the whole-bar rest is centred below, so that the first
	// beat is where the bar begins rather than where the rest was moved to:
	// a semibreve rest sits in the middle of the bar and beat one does not.
	e.noteBeats(part, b, anchors, music, x)

	// A rest that is the whole bar is centred in it.
	//
	// It was placed where the first note of the bar would have gone, hard
	// against the clef, with the four beats it lasts as white space to the
	// right of it. That is not how a bar of rest is engraved, and in the
	// editor it also put the sign where nobody clicks: the middle of the
	// bar — which is where you look for it — was the empty part, and a
	// click there wrote a note instead of picking the rest up. So "I cannot
	// select a pause" was true of the only place it was natural to try.
	//
	// Only p.x moves. The bar is as wide as it was and the music still ends
	// where it ended, so nothing the skyline or the next bar depends on
	// changes.
	if p := soleRest(items); p != nil && !b.ahead && barIsFull(part, b) {
		// The same test says which sign to draw as says where to draw it:
		// a bar whose whole content is one rest is a silent bar, and a
		// silent bar is a semibreve rest in the middle of it. See
		// placed.fullBar.
		p.fullBar = true
		_, right := e.barlineRoom(e.closing(b.m, b.index))
		mid := (p.x + e.barlineAt(end, right)) / 2
		if w := e.font.Advance(smufl.RestGlyph(model.Whole)); mid-w/2 > p.x {
			p.x = mid - w/2
		}
	}

	// A bar marked as a repeat of the one before it is drawn as the sign and
	// nothing else. Whatever is in it is not printed, because the sign is
	// what is read; keeping the notes means they can be put back by taking
	// the sign away, which is why they are not thrown out instead.
	if b.m.Repeat > 0 {
		e.drawMeasureRepeat(b, start, x)
		_, right := e.barlineRoom(e.closing(b.m, b.index))
		x = e.barlineAt(end, right)
		e.drawBarline(e.barStyle(part, b.index, b.m), x)
		e.drawHiddenBarline(e.closing(b.m, b.index), x, e.anothersBarline(part, b.index))
		e.lay.Barlines = append(e.lay.Barlines, BarlinePos{
			Part: e.partIndex, Measure: b.index, X: x,
			Top: e.y, Bottom: e.y + e.staffH(),
			Style:    b.m.RightBarline.String(),
			Anothers: e.anothersBarline(part, b.index),
		})
		e.lay.Hits = append(e.lay.Hits, Hit{
			Part: e.partIndex, Measure: b.index,
			XMin: start, XMax: x, StaffTop: e.y, StaffHeight: e.staffH(),
			StaffLeft: e.staffLeft,
			Clef:      e.clef.String(),
			Fifths:    part.KeyAt(b.index).Fifths,
			Beats:     part.TimeAt(b.index).Beats,
			Full:      barIsFull(part, b),
			Repeat:    b.m.Repeat,
		})
		return end
	}

	// The meter in force in this bar, which is what its beams are grouped
	// by. Not the one the part opened in: after a change from 4/4 to 12/8
	// the bar was beamed by quarter notes, so an eighth that ends a dotted-
	// quarter beat came off its beam and was drawn with a flag — while the
	// spacing, which asked the bar, had booked no room for one, and the flag
	// was drawn through the next notehead. See flagRoom, which asks the same
	// question the same way.
	time := part.TimeAt(b.index)

	// Which way the stems point is settled before anything is drawn: the
	// dots, the articulations and the slurs all sit on the side away from
	// the stem, and all of them used to work it out again from the note
	// alone — which gave a different answer from the beam.
	e.setStemDirections(items, time, b.index)
	// Then the voices that would be written on top of each other are set
	// apart — after the stems, because a stem through the other voice's
	// notehead is one of the ways that happens. See separateColumn.
	for _, col := range cols {
		e.separateColumn(col)
	}
	// And where every accidental in the bar goes, column by column, before
	// any of them is drawn. See planAccidentals.
	e.planAccidentals(items)

	// Noteheads first, then stems and beams, which need the whole group.
	for i, p := range items {
		// The arpeggio goes in before the noteheads it rolls, because the
		// room for it was booked in front of the column and the line is
		// read before them.
		if m := p.marks(); m != nil {
			e.drawArpeggio(p, m.Arpeggio)
		}
		e.drawHeads(part, p)
		e.drawGrace(part, p, i)
		e.drawLoneSymbol(p)
	}
	e.drawStemsAndBeams(part, items, time)
	e.barItems = items
	_, closing := e.barlineRoom(e.closing(b.m, b.index))
	e.barLine = e.barlineAt(end, closing)
	e.figuresCarry(b, items, music, end)
	// Which beam each note is under, so that a group's marks go on one
	// side together. See articAbove.
	beamOf := map[*placed][]*placed{}
	for _, g := range beamGroups(items, time) {
		for _, q := range g {
			beamOf[q] = g
		}
	}
	for i, p := range items {
		if m := p.marks(); m != nil {
			e.articMeasure = b.index
			// On the side its curves go: away from the stem, except on a
			// staff two voices share, where each voice keeps to its own
			// side — the upper voice's accent over it, not down among the
			// lower voice's notes and through their stems. Unless the
			// other voice has nothing there: see articAbove.
			//
			// On the staff the note is drawn on, as its notehead and its
			// stem are: a staccato written across and left at home was a
			// dot over an empty staff, a long way from its note.
			e.onCrossStaff(p, func() {
				e.drawArticulations(m, p.x+e.noteheadWidth(p.value)/2, p.lo, p.hi, !e.articAbove(p, beamOf[p]), !e.stemUp(p), p.index)
			})
			// A dynamic is said once, under the staff of notes: the tab
			// drawn from the same music is the same line, not a second
			// one to say it to.
			if !e.staffMirrors {
				e.drawDynamic(m, p, b.index)
			}
			e.spanAt(m, p, b.index)
			e.slurAt(part, m, p, b.index)
			// Before the words: the line a syllable before this one is
			// still being held on ends where this element's own word
			// begins, so it has to be settled first.
			e.extendAt(part, m, p, b.index)
			e.drawLyrics(m, p, items[i+1:])
			e.figuresAt(m, p, items, b, end)
			e.drawTexts(m, p, b.index)
			// How the note is played: a bend, a mute, a harmonic. The
			// hammer-ons and the slides are not here — they need the
			// note after this one, so spanAt carries them.
			e.drawTechniques(m, p)
			// The fingers belong with the notes they are written for; on
			// the tab drawn from them they land on the fret numbers.
			if !e.staffMirrors {
				e.drawFingering(p, m.Fingering)
			}
			// After the beams and the articulations, so a breath taken over
			// a high run is set clear of them rather than through them.
			e.breathAt(p, m.Break, x, beamOf[p])
			// A chord over a bar of rest is written where the bar begins,
			// not over the rest: the rest was moved to the middle of the
			// bar to look like a bar of rest, and the chord is read on the
			// first beat, which is still where it was. Hung on the rest it
			// started halfway along the bar and ran out through the barline
			// — the room the bar had booked for it was at the front.
			cx := p.x
			if p.fullBar {
				cx = p.beatX
			}
			e.waitChord(m.Chord, cx, b.index, p.index)
		}
	}
	e.borrowChords(part, b, items, end)

	e.drawWholeNoteTremolos(items)
	e.drawTuplets(items, time)

	// How far the bar can be clicked in: to the end of its music, or to the
	// barline where the bar is not full yet.
	//
	// The gap between the last note of a half-written bar and its barline
	// is where the rest of the bar goes, and it was not part of the bar at
	// all: a click in it found no bar under the pointer and did nothing.
	// The caret could only be put after the last note by clicking the note
	// itself, which means aiming at a notehead to say "after this". A bar
	// that is full has no such gap — the white space after a whole-bar rest
	// is the four beats it lasts — and there the reach stops at the music,
	// as it always did.
	reach := x
	if !barIsFull(part, b) && !b.ahead {
		_, room := e.barlineRoom(e.closing(b.m, b.index))
		if at := e.barlineAt(end, room); at > reach {
			reach = at
		}
	}
	// In a polymetric score the bar's own meter is nobody's, and the change
	// somebody can take away is the staff's: see staffMeter.
	timeChange := b.m.Time != nil
	if e.score.Polymetric() {
		_, timeChange = e.staffMeter(part, b.index)
		timeChange = timeChange && b.index > 0
	}
	hit := Hit{
		Part: e.partIndex, Measure: b.index,
		XMin: start, XMax: reach, StaffTop: e.y,
		StaffLeft:   e.staffLeft,
		StaffHeight: e.staffH(),
		Clef:        e.clef.String(),
		KeyChange:   b.m.Key != nil,
		TimeChange:  timeChange,
		Fifths:      part.KeyAt(b.index).Fifths,
		Beats:       part.TimeAt(b.index).Beats,
		Full:        barIsFull(part, b),
		FullVoices:  fullVoicesOf(part, b),
		Ahead:       b.ahead,
	}
	for _, p := range items {
		// The red rest of a gap is there to be seen. It is not in the
		// score, so there is nothing a click on it could pick up.
		if p.rest != nil && e.gapRest(p.rest) {
			e.lay.Gaps = append(e.lay.Gaps, GapPos{
				Part: e.partIndex, Measure: b.index, X: p.x,
				Top: e.y, Bottom: e.y + e.staffH(),
			})
			continue
		}
		kind := "rest"
		y := e.y + stepY(middleStep)
		y2 := y
		var steps []int
		var alters []int
		switch {
		case p.note != nil:
			kind = "note"
			y = e.y + stepY(float64(p.step))
			y2 = y
			steps = []int{p.step}
			alters = []int{p.note.Pitch.Alter}
		case p.chord != nil:
			// A chord reaches from its lowest notehead to its highest, and a
			// click anywhere between them means the chord.
			kind = "chord"
			y = e.y + stepY(float64(p.hi))
			y2 = e.y + stepY(float64(p.lo))
			steps = e.chordSteps(p.clef, p.chord)
			for _, n := range p.chord.Notes {
				alters = append(alters, n.Pitch.Alter)
			}
		case p.rest != nil:
			// Where the rest actually is. It used to be recorded at the
			// middle of the staff whatever was drawn, which was the same
			// place until rests began moving out of each other's way — and
			// then a rest the engraver had put above the staff could not be
			// clicked at all, the place that answered for it being four
			// spaces below the ink. See restClear.
			y = e.y + stepY(restBaseStep(p)+float64(p.restShift+p.rest.Lift))
			y2 = y
		default:
			kind = "symbol"
		}
		// Where it is drawn, which for a note written on the other staff is
		// that staff. Recorded at its own staff's height, it answered a
		// click on empty paper there and none on the notehead.
		if p.rest == nil {
			y += p.crossDY
			y2 += p.crossDY
		}
		if m := p.marks(); m != nil && m.StaffLine != nil && !p.hidden() {
			w := e.noteheadWidth(p.value)
			if p.rest != nil {
				w = 1
			}
			end := lineEnd{
				start: m.StaffLine.Start, stop: m.StaffLine.Stop,
				measure: b.index, at: p.start.Float(), staff: e.partIndex,
				x0: p.x, x1: p.x + w,
				top: math.Min(y, y2), bottom: math.Max(y, y2), rest: p.rest != nil,
				ref: p.index,
			}
			if p.rest == nil {
				end.tipX, end.tipY, end.tip = e.stemReach(p, math.Min(y, y2), math.Max(y, y2))
			}
			e.lineEnds = append(e.lineEnds, end)
		}
		// Against the bar's real length, which is the model's one answer to
		// that question — the same one playback uses to decide when the bar
		// begins. Measuring against the meter instead left the cursor and
		// the note it points at drifting apart inside the bar.
		at := 0.0
		if bar := e.score.MeasureDuration(b.index); !bar.IsZero() {
			at = p.start.Float() / bar.Float()
			if at > 1 {
				at = 1
			}
		}
		chord, frets := "", ""
		if m := p.marks(); m != nil && m.Chord != nil {
			chord = m.Chord.String()
			frets = m.Chord.Frame.Spell()
		}
		// Only where something is bent. A bar of plain letters would
		// otherwise carry a row of zeroes in every answer.
		plain := true
		for _, a := range alters {
			if a != 0 {
				plain = false
			}
		}
		if plain {
			alters = nil
		}
		hit.Elements = append(hit.Elements, ElementPos{
			Ref: p.index, Voice: p.voice, Index: p.order,
			X: p.x, Y: y, Y2: y2, At: at,
			Width: e.noteheadWidth(p.value), Kind: kind,
			Steps: steps, Alters: alters,
			Chord: chord, ChordFrets: frets,
		})
	}
	e.lay.Hits = append(e.lay.Hits, hit)

	// A barline takes as much room as it actually draws: a repeat is a thick
	// stroke, a thin one and two dots, and the dots want a space of their
	// own on the side the music is. That room was budgeted into the column
	// when its width was worked out, which is why the line can be placed
	// from the column rather than from the music.
	_, right := e.barlineRoom(e.closing(b.m, b.index))
	x = e.barlineAt(end, right)
	// The bar drawn past the end of the music has no barline: it is not a
	// bar of the piece until something is written in it.
	if !b.ahead {
		e.drawBarline(e.barStyle(part, b.index, b.m), x)
		e.drawHiddenBarline(e.closing(b.m, b.index), x, e.anothersBarline(part, b.index))
		e.lay.Barlines = append(e.lay.Barlines, BarlinePos{
			Part: e.partIndex, Measure: b.index, X: x,
			Top: e.y, Bottom: e.y + e.staffH(),
			Style:    b.m.RightBarline.String(),
			Anothers: e.anothersBarline(part, b.index),
		})
	}
	return end
}

// soleRest is the rest that is the whole of a bar's silence, if there is one.
//
// "The whole of it" counts what lasts. A bar may hold marks that take no
// time as well — a sign standing in the voice on its own, put where somebody
// wanted it rather than onto a note — and a sign is not music: a bar with a
// rest and a drawing in it is still a silent bar.
//
// Counted as content, the drawing made the bar look occupied, and the rest
// then missed both halves of what a whole-bar rest gets: it was not centred,
// and it was not written as a semibreve but at whatever length it literally
// held. In a score whose bars of silence had gone stale at a dotted whole,
// the one bar carrying a symbol was the one bar that printed the dot —
// hard against the clef — while every other bar of the same silence came out
// right. Reported as "why do I have a dot on my rest".
func soleRest(items []*placed) *placed {
	var only *placed
	for _, p := range items {
		if p.symbol != nil {
			continue
		}
		if only != nil {
			return nil // two things that last: not a silent bar
		}
		only = p
	}
	if only == nil || only.rest == nil || only.rest.Hidden {
		return nil
	}
	return only
}

// barIsFull reports whether a bar already holds as much time as its meter
// allows, which is a different question from whether it looks busy: a bar of
// rest is drawn as one small glyph and is as full as a bar can be.
func barIsFull(part *model.Part, b measureBox) bool {
	return len(fullVoicesOf(part, b)) > 0
}

// fullVoicesOf lists the lines of music in a bar that are as long as the
// meter allows, in voice order.
//
// Every line and not only the first. A file can write a staff's music in its
// second voice and leave the first empty, and Bumpty Bump does from bar 26
// on: asked for the first voice alone, a bar filled to the brim reported
// itself as having room, so the writing point never moved over the barline
// and a fifth quarter went into a bar of four. Reported as "entering the
// last note should have moved to the next bar. Why it didn't?"
//
// One line being full says the bar is full, which is what a click in the
// white space after it has to know. Which lines they are is a different
// question, and the one that decides where the next note goes — see the
// editor's carryCaretOn.
func fullVoicesOf(part *model.Part, b measureBox) []int {
	if b.ahead || len(b.m.Voices) == 0 {
		return nil
	}
	bar := part.TimeAt(b.index).BarDuration()
	if bar.IsZero() {
		return nil
	}
	var out []int
	for i, v := range b.m.Voices {
		if v == nil {
			continue
		}
		// Less the red rest shown in a gap, which is nothing written:
		// the bar has that much room in it still.
		d := v.Duration()
		if i == 0 && b.gap.Num > 0 {
			d = d.Sub(b.gap)
		}
		if d.Cmp(bar) >= 0 {
			out = append(out, i)
		}
	}
	return out
}

// drawSignatureChange writes a new key or meter in the middle of the music.
func (e *engraver) drawSignatureChange(part *model.Part, b measureBox, x float64) float64 {
	sp := e.opt.Spacings
	x += sp.ClefBefore

	// The clef first: it says what everything after it is read against, so
	// it is written before the key that follows it.
	if b.change.hasClef {
		name, _ := smufl.ClefGlyph(*b.change.clef)
		e.putClef(Glyph{
			Name: name, X: x,
			Y:    e.y + stepY(clefRefStep(*b.change.clef)),
			Size: clefChangeSize,
		})
		w := e.font.Advance(name) * clefChangeScale
		e.lay.Headers = append(e.lay.Headers, HeaderPos{
			Part: e.partIndex, Measure: b.index, Kind: "clef", Change: true,
			X0: x, X1: x + w, Top: e.y - 1, Bottom: e.y + e.staffH() + 1,
		})
		x += w + sp.ClefAfter
	}

	if b.change.hasKey {
		keyFrom := x
		naturals, accidentals := keyChangeSteps(e.clefAt(part, b.index), b.change.from, *b.change.key)
		for _, step := range naturals {
			e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
				Name: "accidentalNatural", X: x, Y: e.y + stepY(float64(step)),
			})
			x += e.font.Advance("accidentalNatural") + sp.BetweenKeyAccidentals
		}
		if len(naturals) > 0 && len(accidentals) > 0 {
			x += sp.AfterKeyCancel
		}
		glyph := "accidentalSharp"
		if b.change.key.Fifths < 0 {
			glyph = "accidentalFlat"
		}
		for _, step := range accidentals {
			e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
				Name: glyph, X: x, Y: e.y + stepY(float64(step)),
			})
			x += e.font.Advance(glyph) + sp.BetweenKeyAccidentals
		}
		if len(naturals)+len(accidentals) > 0 {
			// Where it is, so a click on it can pick it up.
			e.recordChange(b.index, "key", keyFrom, x)
			x += sp.AfterKeySignature
		}
	}

	if b.change.hasTime {
		timeFrom := x
		x = e.placeTimeSignature(*b.change.time, x)
		e.recordChange(b.index, "time", timeFrom, x)
	}
	return x
}

// recordChange says where a change of key or meter written at the head of
// a bar was drawn. Only the signatures a system opens with could be
// clicked: a change in the middle of a line answered nothing, and the way
// to take one away was to find the bar some other way and open the menu.
func (e *engraver) recordChange(measure int, kind string, x0, x1 float64) {
	if x1 <= x0 {
		return
	}
	e.lay.Headers = append(e.lay.Headers, HeaderPos{
		Part: e.partIndex, Measure: measure, Kind: kind, Change: true,
		X0: x0, X1: x1, Top: e.y - 1, Bottom: e.y + e.staffH() + 1,
	})
}

// squeezeOf says how much of its slack each column of a bar keeps when the
// line it is on is pressed in: 1 for all of it, 0 for none.
//
// A line pressed below the width its music asked for used to press every
// column by the same factor, and a column's floor went down with the rest.
// The floor is not air: it is the ink of a flag, or the words under the
// note, and it does not get any narrower when the line does. So the eighth
// note's flag, given its room when the line was measured, was drawn across
// the next notehead once the line was pressed — the collision the room was
// booked against, back again on any full line. Reported as "the F as
// eighth note still has its flag colliding, this is back".
//
// What the bar comes to is the same as it was: the columns together still
// take stretch times what they asked for, so the barline stays where the
// system put it. Only the share-out changes — the floors are kept whole and
// what is left is divided among the columns in proportion to the slack each
// has above its floor. Where there is not even room for the floors, every
// column stands at its floor and the bar runs a little long, which is what
// breakAt's own minimum is meant to prevent.
//
// The room in front of a column is kept whole the same way. It is there for
// a clef, an accidental or the voice that steps aside to the left, and it
// was pressed with the line: on a line pressed by a tenth, the second
// voice's note at the head of a bar stood a tenth of its room to the left
// of the bar it belongs to. The minimum a line is broken on has always
// counted that room whole, so keeping it asks for nothing the line was not
// already given.
func squeezeOf(slots []slot, stretch float64) float64 {
	if stretch >= 1 {
		return 1
	}
	asked, floors, leads := 0.0, 0.0, 0.0
	for _, s := range slots {
		asked += s.width
		floors += s.least
		leads += s.lead
	}
	slack := asked - floors
	if slack <= 0 {
		return 0
	}
	k := ((asked+leads)*stretch - leads - floors) / slack
	return math.Max(0, math.Min(1, k))
}

// drawMeasureRepeat draws the sign that stands for the bar before.
func (e *engraver) drawMeasureRepeat(b measureBox, left, right float64) {
	name := "repeat1Bar"
	switch {
	case b.m.Repeat >= 4:
		name = "repeat4Bars"
	case b.m.Repeat >= 2:
		name = "repeat2Bars"
	}
	// Centred on the bar and on the middle line, which is where it is read
	// from and why it is as legible at a glance as it is.
	w := e.font.Advance(name)
	e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
		Name: name, X: (left+right)/2 - w/2, Y: e.y + stepY(4),
	})
	if b.m.Repeat >= 2 {
		// The two- and four-bar signs carry the count under them, because
		// the sign alone does not say how far back to go.
		e.lay.Texts = append(e.lay.Texts, Text{
			S: itoa(b.m.Repeat), X: (left + right) / 2, Y: e.y - 0.8,
			Size: 1.6, Anchor: "middle", Bold: true,
		})
	}
}

// written picks the notehead for a duration. Callers pass the duration the
// note is *written* with, which inside a tuplet is not the one it sounds for.
// How a tuplet is written over its notes.
const (
	tupletNumberSize = 1.5
	// How far the bracket's ends turn in towards the notes.
	tupletHookDepth = 0.6
	// The gap left in the bracket for the number to sit in, either side of
	// it. A line drawn through the figure is a line drawn through it.
	tupletNumberGap = 0.5
	// The air between a beam and the figure written outside it.
	tupletFigureGap = 0.4
)

// drawTuplets writes the ratio over each tuplet group, and brackets it where
// the beam does not already say where the group begins and ends.
//
// Without the number a triplet is indistinguishable from three ordinary
// notes that do not add up. Without the bracket, a group of notes too long to
// beam — three quarter notes in the time of two — has a figure floating over
// it saying three of what, from where to where.
//
// A group that is beamed together needs no bracket and conventionally does
// not get one: the beam already draws the line and marks both ends, and a
// bracket over it is a second statement of the same thing. This is the rule
// in Gould and in every published score.
func (e *engraver) drawTuplets(items []*placed, t model.TimeSignature) {
	// Which notes the beamer joined, so a beamed group can be told from one
	// that only looks like it. Each note names the first of its group,
	// which is also the note the beam was recorded under: a tuplet that
	// begins partway along a beam — an eighth and then four thirty-seconds
	// in the time of three, beamed as one beat — has to find that beam by
	// the group's head and not by its own first note.
	beam := map[*placed]*placed{}
	for _, g := range beamGroups(items, t) {
		for _, p := range g {
			beam[p] = g[0]
		}
	}

	// One voice at a time. The bar's items come in time order with the
	// voices interleaved, and a tuplet's start and stop belong to the voice
	// that wrote them: read straight through, two voices playing triplets
	// together — a melody under a run of chords, as homr reads a piano
	// piece — made a group out of one voice's start and the other's stop,
	// bracketed it, and then drew what was left of the second as a group
	// of its own. Two figures over the chords and none under the melody.
	most := 0
	for _, p := range items {
		if p.voice > most {
			most = p.voice
		}
	}
	for v := 0; v <= most; v++ {
		var mine []*placed
		for _, p := range items {
			if p.voice == v {
				mine = append(mine, p)
			}
		}
		e.drawVoiceTuplets(mine, beam)
	}
}

// drawVoiceTuplets draws the tuplets of one voice's items, in order.
//
// A level at a time, the innermost first: a quintuplet inside a triplet is
// drawn before the triplet, so the triplet's bracket can be put clear of the
// 5 and run over it rather than through it. Most groups are inside nothing,
// and for them there is one level and this is one pass.
func (e *engraver) drawVoiceTuplets(items []*placed, beam map[*placed]*placed) {
	// The tuplet an item is in at a level, the outermost being nought.
	at := func(p *placed, level int) *model.Tuplet {
		m := p.marks()
		if m == nil || m.Tuplet == nil {
			return nil
		}
		chain := []*model.Tuplet{}
		for t := m.Tuplet; t != nil; t = t.Outer {
			chain = append([]*model.Tuplet{t}, chain...)
		}
		if level >= len(chain) {
			return nil
		}
		return chain[level]
	}
	depth := 0
	for _, p := range items {
		if m := p.marks(); m != nil && m.Tuplet.Depth() > depth {
			depth = m.Tuplet.Depth()
		}
	}
	// How far out the figures already drawn reach over each item, and on
	// which side, for the groups round them to clear.
	reach := map[*placed]tupletReach{}
	for level := depth - 1; level >= 0; level-- {
		start := -1
		for i, p := range items {
			tp := at(p, level)
			if tp == nil {
				start = -1
				continue
			}
			if tp.Start || start < 0 {
				start = i
			}
			if !tp.Stop {
				continue
			}
			group := items[start : i+1]
			// Over the notes where they are drawn: a triplet written
			// wholly on the staff next door has its figure there, and
			// not over the empty stretch of its home staff. A group
			// split between the staves keeps it by the beam between.
			var (
				y      float64
				up, ok bool
			)
			e.onCrossStaff(allAcross(group), func() {
				y, up, ok = e.drawTuplet(group, tp, beam, reach)
			})
			if ok {
				for _, q := range group {
					reach[q] = tupletReach{y: y, up: up}
				}
			}
			start = -1
		}
	}
}

// acrossDir is which way the stems of a group written wholly on the staff
// next door point: up for one brought down onto the staff below, down for
// one taken up onto the staff above. Zero where the group is not wholly
// across, or the score asked for a direction.
//
// Brought down from the right hand, the notes are the upper line of the
// left hand's staff, whatever voice they were in at home, and stem as the
// upper line does: up, out of the way of the left hand's own notes. Stemmed
// by their home voice's number, the Altès right hand's staccato chords on
// the bass staff went down into the left hand's half note, beam and all.
func acrossDir(g []*placed) int {
	c := g[0].cross
	if c == model.OnOwnStaff {
		return 0
	}
	for _, q := range g {
		if q.cross != c {
			return 0
		}
		if m := q.marks(); m != nil && m.Stem != model.StemAuto {
			return 0
		}
	}
	if c == model.OnStaffBelow {
		return 1
	}
	return -1
}

// staccatoByTheHead says a mark is a staccato, which is written by the
// notehead, on the side away from the stem, wherever there is room for it
// there (see roomByTheHead).
//
// Whatever else says otherwise. Not the other voice on the staff, which
// sends an accent to the stem side to keep it out of the other line: a dot
// on the beam is read as belonging to the beam, and the Altès right hand's
// staccato triplet had its dots there. Not the file either, which says
// above or below for a dot only because the program that wrote it last
// drew it there: MuseScore names the mark after the side it was on, and
// every staccato of the Altès came in "above", over beams and stems.
func staccatoByTheHead(a model.Articulation) bool {
	return a == model.Staccato
}

// staccatoCrowded is how near another voice's notehead may stand past a
// note's outer head, on the side away from its stem, in staff spaces,
// before that side has no room for the note's staccato: the dot is a space
// out from its own head and needs a space more clear of the other one.
const staccatoCrowded = 2.0

// staccatoTaken is how far past a note's outer head another note's dot
// already drawn takes the side away from its stem: the space by the head
// and the half spaces round it. Two voices facing each other across one
// space, the G of the upper and the chord of the lower, both put their dot
// in it, a third of a space apart.
const staccatoTaken = 2.5

// roomByTheHead says whether a staccato fits by the notehead on the side
// headAbove gives, the note's heads running from step lo to step hi and
// the note being ref.
//
// Not where another voice's notes are there: a unison both voices hold,
// two chords struck together in one column, a second between the lines.
// The dot then goes under the other voice's head as surely as under its
// own, and is read as theirs. The stem's side is the unusual place for a
// staccato, and the right one only then.
func (e *engraver) roomByTheHead(x float64, lo, hi int, headAbove bool, ref int) bool {
	const reach = 1.1 // as clearOfNoteheadsBy
	edge, out := lo, 1.0
	if headAbove {
		edge, out = hi, -1
	}
	head := e.y + stepY(float64(edge))
	from := min(e.staffGlyphs, len(e.lay.Glyphs))
	for _, g := range e.lay.Glyphs[from:] {
		if g.Ref == ref || !strings.HasPrefix(g.Name, "notehead") {
			continue
		}
		if g.X > x+reach || g.X+e.font.Advance(g.Name) < x-reach {
			continue
		}
		if d := (g.Y - head) * out; d > -0.01 && d < staccatoCrowded {
			return false
		}
	}
	// Nor where another note's dot is there already, drawn first. That one
	// keeps the space; this one goes to its stem's side.
	for _, a := range e.lay.Articulations {
		if a.Part != e.partIndex || a.Measure != e.articMeasure || a.Ref == ref ||
			a.X > x+reach || a.X+a.Width < x-reach {
			continue
		}
		if d := (a.Y + a.Height/2 - head) * out; d > 0 && d < staccatoTaken {
			return false
		}
	}
	return true
}

// allAcross is the first of a group whose notes are all written on the same
// staff next door, or nil where any of them is on its own staff or on the
// other side. See onCrossStaff.
func allAcross(group []*placed) *placed {
	if len(group) == 0 || group[0].crossDY == 0 {
		return nil
	}
	for _, q := range group[1:] {
		if q.cross != group[0].cross || q.crossDY != group[0].crossDY {
			return nil
		}
	}
	return group[0]
}

// tupletReach is how far a figure drawn over an item stands from the staff.
type tupletReach struct {
	y  float64
	up bool
}

// tupletNestGap is the room between a group's figure and the bracket of the
// group round it, in staff spaces.
const tupletNestGap = 1.8

// drawTuplet writes one group's figure and, where it is wanted, its bracket.
// It reports where the figure went and on which side, or nothing for a group
// that draws nothing. inner is where the figures of groups inside this one
// were put, which it stands clear of.
func (e *engraver) drawTuplet(group []*placed, tp *model.Tuplet, beam map[*placed]*placed,
	inner map[*placed]tupletReach) (float64, bool, bool) {
	if tp.Hidden {
		// Counted, not written: the notes keep their tuplet time and
		// nothing is drawn over them. See model.Tuplet.
		return 0, false, false
	}
	first, last := group[0], group[len(group)-1]

	// The figure goes on the side the stems point, clear of the beam.
	up := e.stemUp(first)
	// A group that opens on a rest under a beam has the beam to go by: the
	// rest has no stem, and is taken to point up.
	if b, ok := e.beamed[beam[first]]; ok && first.rest != nil {
		up = b.up
	}
	hi, lo := first.hi, first.lo
	for _, q := range group {
		if q.hi > hi {
			hi = q.hi
		}
		if q.lo < lo {
			lo = q.lo
		}
	}
	y := e.y + stepY(float64(hi)) - stemLength - 0.9
	if !up {
		y = e.y + stepY(float64(lo)) + stemLength + 1.4
	}

	// Clear of the stems as they were drawn, which is not always a stem's
	// length from the notehead: a note out on ledger lines has its stem
	// carried on to the middle line of the staff (see stemEnd). Measured
	// from the heads, the 3 over two high notes on the flute, an eighth
	// and a quarter stemmed down from above the staff, came out halfway
	// along their stems, through the eighth's flag, with the bracket
	// drawn across both stems.
	//
	// Outwards only, and only the stems on the figure's side: a note
	// stemmed the other way reaches away from it.
	for _, q := range group {
		if q.rest != nil || q.value <= model.Whole || e.stemUp(q) != up {
			continue
		}
		tip := e.stemTip(q, up)
		if up && tip-0.9 < y {
			y = tip - 0.9
		}
		if !up && tip+1.4 > y {
			y = tip + 1.4
		}
	}

	x0 := first.x
	x1 := last.x + e.noteheadWidth(last.value)
	cx := (x0 + x1) / 2

	// Clear of the beam, where the group has one.
	//
	// The height above was worked out from the highest notehead and a
	// stem's length, which is where the beam is for an ordinary group and
	// nowhere near it for a wide one: a beam is drawn through the ends of
	// the outermost stems, so a run climbing two octaves has it a long way
	// from the notes at one end. The 17 over the Rhapsody's opening run
	// came out on top of its own beam, unreadable.
	//
	// Outwards only. A group whose beam sits where a stem's length would
	// put it keeps the figure exactly where it had it, so this moves
	// nothing that was not already wrong.
	//
	// By the head of the beam group, which is where the beam was recorded
	// — the tuplet's own first note only where the two are the same. Looked
	// up by the tuplet's note, a quadruplet of thirty-seconds that
	// followed an eighth under one beam never found its beam, and the 4
	// was written where a plain stem would have put it: inside the three
	// beams, where it could be clicked on and not seen.
	if b, ok := e.beamed[beam[first]]; ok {
		half := textWidth(strconv.Itoa(tp.Actual), tupletNumberSize)/2 + tupletNumberGap
		edge := math.Min(b.at(cx-half), b.at(cx+half))
		if !up {
			edge = math.Max(b.at(cx-half), b.at(cx+half))
		}
		th := e.beamTh()
		if up {
			if clear := edge - th/2 - tupletFigureGap; clear < y {
				y = clear
			}
		} else if clear := edge + th/2 + tupletNumberSize; clear > y {
			y = clear
		}
	}

	// Outside the marks on its notes, which are nearer the music than the
	// figure is: the staccato goes by the beam and the 3 beyond it. They
	// are on the page already, drawn before any figure. Through them, the
	// middle note's dot of a staccato triplet was printed against its 3.
	figure := textWidth(strconv.Itoa(tp.Actual), tupletNumberSize)/2 + tupletNumberGap
	for _, a := range e.lay.Articulations {
		if a.Part != e.partIndex || a.Measure != e.articMeasure || a.Above != up ||
			a.X+a.Width < cx-figure || a.X > cx+figure {
			continue
		}
		// The box is a space square, which a dot is well inside; a
		// fermata's arc reaches most of a space past it, and a 2 set on
		// the box was set on the arc.
		reach := 0.0
		if strings.HasPrefix(a.Name, "fermata") {
			reach = 0.9
		}
		if up && a.Y-reach-tupletFigureGap < y {
			y = a.Y - reach - tupletFigureGap
		}
		if !up && a.Y+a.Height+reach+tupletNumberSize > y {
			y = a.Y + a.Height + reach + tupletNumberSize
		}
	}

	// Clear of the figures of any group inside this one, further out on
	// the same side.
	for _, q := range group {
		r, ok := inner[q]
		if !ok || r.up != up {
			continue
		}
		if up && r.y-tupletNestGap < y {
			y = r.y - tupletNestGap
		}
		if !up && r.y+tupletNestGap > y {
			y = r.y + tupletNestGap
		}
	}

	e.lay.Texts = append(e.lay.Texts, Text{
		S: strconv.Itoa(tp.Actual), X: cx, Y: y,
		Size: tupletNumberSize, Anchor: "middle", Italic: true, Bold: true,
	})

	// Where it was drawn, so it can be pointed at. The figure's own box
	// first; a bracketed group widens it below, since then the bracket is
	// part of the mark and is drawn in clear air over the whole run.
	fw := textWidth(strconv.Itoa(tp.Actual), tupletNumberSize)
	box := TupletPos{
		Part: e.partIndex, Measure: e.barIndex,
		From: group[0].index, To: group[len(group)-1].index,
		X: cx - fw/2, Y: y - tupletNumberSize,
		Width: fw, Height: tupletNumberSize * 1.25,
		Figure: tp.Actual,
	}

	if oneBeam(group, beam) {
		e.lay.Tuplets = append(e.lay.Tuplets, box)
		return y, up, true // the beam says it already
	}
	box.X, box.Width, box.Bracketed = x0, x1-x0, true
	e.lay.Tuplets = append(e.lay.Tuplets, box)

	// The bracket sits on the figure's own line, with a gap cut in it for
	// the figure, and a hook at each end turning in towards the notes.
	ly := y - tupletNumberSize*0.35 // the middle of the figure, not its baseline
	half := textWidth(strconv.Itoa(tp.Actual), tupletNumberSize)/2 + tupletNumberGap
	hook := tupletHookDepth
	if !up {
		hook = -hook
	}
	th := e.opt.Defaults.StemThickness
	add := func(xa, ya, xb, yb float64) {
		e.lay.Lines = append(e.lay.Lines, Line{
			X1: xa, Y1: ya, X2: xb, Y2: yb, Thickness: th,
		})
	}
	add(x0, ly+hook, x0, ly) // the hook at the near end
	add(x0, ly, cx-half, ly) // up to the figure
	add(cx+half, ly, x1, ly) // and on from it
	add(x1, ly, x1, ly+hook) // the hook at the far end
	return y, up, true
}

// beamRun is where a beam was drawn: the centreline of its outermost beam,
// from end to end, and which side of the notes it is on.
type beamRun struct {
	x0, y0, x1, y1 float64
	up             bool
}

// at is the centreline of the beam at an x along it.
func (b beamRun) at(x float64) float64 {
	if b.x1 == b.x0 {
		return b.y0
	}
	return b.y0 + (b.y1-b.y0)*(x-b.x0)/(b.x1-b.x0)
}

// oneBeam says whether the whole group is joined by a single beam, which is
// what makes a bracket unnecessary.
func oneBeam(group []*placed, beam map[*placed]*placed) bool {
	g := beam[group[0]]
	if g == nil {
		return false
	}
	for _, p := range group[1:] {
		if beam[p] != g {
			return false
		}
	}
	return true
}

func written(d model.Duration) (model.NoteValue, int) {
	v, dots, ok := d.Written()
	if !ok {
		// An odd fraction that no notehead spells still has to be drawn.
		return model.Quarter, 0
	}
	return v, dots
}

func (e *engraver) chordRange(c model.Clef, ch *model.Chord) (lo, hi int) {
	if len(ch.Notes) == 0 {
		return 0, 0
	}
	steps := e.chordSteps(c, ch)
	lo, hi = steps[0], steps[0]
	for _, s := range steps {
		if s < lo {
			lo = s
		}
		if s > hi {
			hi = s
		}
	}
	return lo, hi
}

func noteheadWidthIn(f *smufl.Font, v model.NoteValue) float64 {
	return f.Advance(smufl.NoteheadGlyph(v))
}

// noteheadWidth is noteheadWidthIn in Bravura, the font a score is in unless it names another.
func noteheadWidth(v model.NoteValue) float64 { return noteheadWidthIn(smufl.Default(), v) }

// noteheadWidth is noteheadWidthIn in the font this score is drawn in.
func (e *engraver) noteheadWidth(v model.NoteValue) float64 { return noteheadWidthIn(e.font, v) }

// stemUp decides which way a stem points.
//
// An explicit direction on the note wins, exactly as it did in the C engine:
// realize_area.c works out a direction from the middle line and then lets
// O_STEMUP or O_STEMDOWN override it. Without the override two voices on one
// staff cannot be written at all.
func (e *engraver) stemUp(p *placed) bool {
	if p.rest != nil {
		return true
	}
	// Settled already, by the beam group this note belongs to.
	if p.stemDir != 0 {
		return p.stemDir > 0
	}
	if m := p.marks(); m != nil {
		switch m.Stem {
		case model.StemUp:
			return true
		case model.StemDown:
			return false
		}
	}
	// Away from notes the staff next door writes in over it while this
	// one sounds, as a beamed group's are: see setStemDirections. A held
	// note in the Altès left hand stemmed up through the right hand's
	// chord above it.
	if !e.sharedStaff {
		switch e.crossedOver(p) {
		case model.OnStaffAbove:
			return false
		case model.OnStaffBelow:
			return true
		}
	}
	// Otherwise the middle line is the pivot, generalised to a chord by
	// taking whichever outer note is furthest from it.
	//
	// Strictly furthest, so that a tie goes down: a note sitting on the
	// middle line stems down, and so does a chord whose outer notes are the
	// same distance either side of it. That is the rule every book states —
	// "for notes on the middle line and above, the stem is down" — and it
	// was ">=" here, which stemmed the middle line up. One character, and
	// it was wrong on the commonest note on a treble staff.
	return (middleStep - p.lo) > (p.hi - middleStep)
}

// curveAbove is which side of the music a tie or a slur belonging to this
// element falls on.
//
// Away from the stems where the staff has one line of music on it: a curve
// on the stem side would have to clear the whole stem and ends up somewhere
// no reader expects.
//
// Where two voices share a staff it is the other way round, because the
// stems are no longer saying anything about the note. They are saying which
// line of music it belongs to — up for the upper voice, down for the lower,
// however high or low either happens to sit — so a curve placed away from
// them is a curve placed into the other voice. The first voice's whole note
// had its tie drawn underneath it, through the chords the second voice plays
// there: reported as "voice 1 has the whole note, and voice 2 the other
// elements, but there are too many collisions". Printed music gives each
// voice its own outer side, which is the side its stems point.
func (e *engraver) curveAbove(p *placed) bool {
	if e.sharedStaff || e.crossedOver(p) != model.OnOwnStaff {
		return e.stemUp(p)
	}
	return !e.stemUp(p)
}

// articAbove is the side a note's staccato, accent and the like go on: the
// side curveAbove gives, except on a shared staff where nothing of any other
// voice is written while the note sounds. There the note is a line of music
// alone for that moment, and its marks go on the notehead side as they do on
// a staff of one voice. The second voice of bar 19 of Beethoven's Ninth,
// first violins, is one tied D that stops after the first beat; the three
// staccato sixteenths after it had their dots put over the beam, on the
// stem side, with an empty staff under them.
//
// Asked of the whole beamed group the note is in, which is one gesture and
// has its marks on one side: asked note by note, a triplet whose last two
// notes had the other voice's rest under them came out with one dot under
// its notehead and two over the beam (the Altès solo, bar 51).
func (e *engraver) articAbove(p *placed, group []*placed) bool {
	// Written across, a note is one line of the music on another hand's
	// staff, and its marks go on its stem side as that line's do: the
	// other hand's notes are on the far side. See acrossDir.
	if p.cross != model.OnOwnStaff {
		return e.stemUp(p)
	}
	alone := e.sharedStaff
	if len(group) == 0 {
		group = []*placed{p}
	}
	for _, q := range group {
		alone = alone && e.soundsAlone(q)
	}
	// Not alone where the staff next door writes notes in over it: they
	// are not in this staff's bar to be asked about.
	if e.crossedOver(group...) != model.OnOwnStaff {
		return e.curveAbove(p)
	}
	if alone {
		return !e.stemUp(p)
	}
	return e.curveAbove(p)
}

// soundsAlone says whether nothing printed in another voice of the bar is
// written while p sounds: no note, no chord, no rest. A hidden element
// holds a voice's time without putting anything on the page, so it does not
// count.
func (e *engraver) soundsAlone(p *placed) bool {
	dur := func(q *placed) (model.Duration, bool) {
		switch {
		case q.note != nil:
			return q.note.Dur, true
		case q.chord != nil:
			return q.chord.Dur, true
		case q.rest != nil:
			return q.rest.Dur, true
		}
		return model.Duration{}, false
	}
	d, ok := dur(p)
	if !ok {
		return false
	}
	end := p.start.Add(d)
	for _, q := range e.barItems {
		// Only what is drawn on the same staff: a note written across is
		// beside the notes of the staff it is written on, not this one's.
		if q.voice == p.voice || q.hidden() || q.cross != p.cross {
			continue
		}
		qd, ok := dur(q)
		if !ok {
			continue
		}
		if q.start.Cmp(end) < 0 && p.start.Cmp(q.start.Add(qd)) < 0 {
			return false
		}
	}
	return true
}

// hidden says the element is kept off the printed page. See
// model.Marks.Hidden and model.Rest.Hidden.
func (p *placed) hidden() bool {
	switch {
	case p.rest != nil:
		return p.rest.Hidden || p.rest.Marks.Hidden
	case p.note != nil:
		return p.note.Marks.Hidden
	case p.chord != nil:
		return p.chord.Marks.Hidden
	}
	return false
}

// hiddenColour is the grey the editor draws a hidden element in: there,
// and plainly not ink.
const hiddenColour = "#b0b0b0"

// greyFrom colours everything drawn since the given counts as hidden.
func (e *engraver) greyFrom(glyphs, lines int) {
	for i := glyphs; i < len(e.lay.Glyphs); i++ {
		e.lay.Glyphs[i].Colour = hiddenColour
	}
	for i := lines; i < len(e.lay.Lines); i++ {
		e.lay.Lines[i].Colour = hiddenColour
	}
}

// drawHeads draws an element's noteheads, at whatever size that element is
// written at: full size for the music, smaller for a cue. See cue.go.
//
// A hidden element keeps its room and prints nothing. The editor asks to
// see it all the same, in grey, so it can be found and picked up.
func (e *engraver) drawHeads(part *model.Part, p *placed) {
	if p.hidden() && !e.opt.ShowHidden {
		return
	}
	glyphs, lines := len(e.lay.Glyphs), len(e.lay.Lines)
	defer func() {
		if p.hidden() {
			e.greyFrom(glyphs, lines)
			// The rest of a gap in red, and not the grey of what somebody
			// hid: it says something is missing, and is not a thing put
			// there. See gap.go.
			if p.rest != nil && e.gapRest(p.rest) {
				for i := glyphs; i < len(e.lay.Glyphs); i++ {
					e.lay.Glyphs[i].Colour = gapColour
				}
			}
		}
	}()
	// The notehead, its accidental, its dots and its ledger lines all go
	// on the other staff together. Moving the whole drawing rather than
	// each of them is what keeps them from coming apart: a ledger line
	// left behind on the home staff is a line through the middle of the
	// music with no note on it.
	e.onCrossStaff(p, func() {
		e.drawingAt(p.scaleOf(), func() {
			switch {
			case p.rest != nil:
				e.drawRestAt(p)
			case p.note != nil:
				e.drawNoteHead(p)
			case p.chord != nil:
				e.drawChordHeads(p)
			}
		})
	})
}

// onCrossStaff draws something at the neighbouring staff's height.
//
// By moving the staff rather than the thing: everything here measures
// from e.y, and sixty places that each add an offset of their own is
// sixty places for one of them to be forgotten.
func (e *engraver) onCrossStaff(p *placed, fn func()) {
	if p == nil {
		fn()
		return
	}
	e.onShiftedStaff(p.crossDY, p.cross, fn)
}

// onShiftedStaff draws something on the staff dy below this one, which is
// the staff onto, and records it as drawn there.
func (e *engraver) onShiftedStaff(dy float64, onto model.CrossStaff, fn func()) {
	if dy == 0 {
		fn()
		return
	}
	was := e.y
	e.y += dy
	from := e.marked()
	defer func() {
		e.y = was
		e.noteCrossInk(from, onto)
	}()
	fn()
}

func (e *engraver) drawRestAt(p *placed) {
	value, dots := p.value, p.dots
	if p.fullBar {
		// A silent bar, whatever its length. See placed.fullBar.
		value, dots = model.Whole, 0
	}
	name := smufl.RestGlyph(value)
	// Out of the other voice's way on a staff that is shared, and then
	// wherever the writer has put it. See restShift and model.Rest.Lift.
	step := restBaseStep(p) + float64(p.restShift+p.rest.Lift)
	e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
		Name: name, X: p.x, Y: e.y + stepY(step), Ref: p.index,
		Size: e.glyphSize(),
	})
	e.lay.Refs[p.index] = RefPos{X: p.x, Y: e.y + stepY(step), Staff: e.y}
	// A rest has no stem for the dots to clear.
	e.drawDots(p.x+e.adv(name)+e.opt.Spacings.DotToNote, step, dots)
}

// restBaseStep is where a rest is drawn on a staff nothing else shares: the
// middle line, and the line above it for a whole rest, which hangs.
func restBaseStep(p *placed) float64 {
	if p.fullBar || p.value == model.Whole {
		return 6
	}
	return 4
}

// restClear is how far a rest moves to keep out of the other voice's way, in
// staff steps, in the direction its own voice's stems point.
//
// Two spaces to begin with, which is where a rest in two-voice writing
// belongs and is far enough nearly always. Where the other voice is playing
// something up there too it goes further: past the note that voice sounds in
// the same column, with two spaces to spare. A fixed shift lands on the
// other voice as readily as it started on it — the Altes has two that did,
// an eighth rest and a quarter rest each printed exactly over a notehead.
//
// Only what sounds at the same moment is in the way, which on the page is
// what stands in the same column: notes of the other voice elsewhere in the
// bar are somewhere else along it and cannot be collided with.
func restClear(p *placed, items []*placed, dir int) int {
	// Half a notehead either side: two voices sounding together are placed
	// in one column, and a second in a chord pushes a head across the stem
	// without leaving that column.
	const sameColumn = 1.2

	want := float64(dir * restVoiceStep)
	base := restBaseStep(p)
	for _, q := range items {
		if q == p || q.voice == p.voice || q.rest != nil {
			continue
		}
		if math.Abs(q.x-p.x) > sameColumn {
			continue
		}
		switch {
		case dir > 0:
			if over := float64(q.hi) + restVoiceStep - base; over > want {
				want = over
			}
		case dir < 0:
			if under := float64(q.lo) - restVoiceStep - base; under < want {
				want = under
			}
		}
	}
	return int(want)
}

/*
 * Where a chord's accidentals go.
 *
 * To the left of the chord, in files: the first nearest the noteheads and
 * each one after it further out. Two signs a second or a third apart cannot
 * stand one above the other — a sharp is nearly three spaces tall — so set
 * in one file they overlap and come out as a single black mark. Reported
 * from a chord of a natural over a sharp: "in this situation I have a
 * collision", with a page of printed music showing the two staggered.
 */

const (
	// accidentalAir is the room left above and below a sign, so that two in
	// the same file are seen to be two.
	accidentalAir = 0.15
	// accidentalFileGap is the room between one file of accidentals and the
	// next.
	accidentalFileGap = 0.16
)

// accidentalFiles says which file each of a chord's accidentals stands in,
// counting from nought at the file nearest the noteheads. A note with no
// sign of its own gets -1.
//
// From the top note down, each sign taking the nearest file it fits in.
// That is the order Gould gives and the order the eye reads a chord in, and
// it keeps the topmost sign — the one over the note a reader is following —
// closest to the music.
func accidentalFilesIn(f *smufl.Font, notes []*model.Note, steps []int) []int {
	out := make([]int, len(notes))
	for i := range out {
		out[i] = -1
	}
	var order []int
	for i, n := range notes {
		if smufl.AccidentalGlyph(n.Accidental) != "" {
			order = append(order, i)
		}
	}
	if len(order) < 2 {
		for _, i := range order {
			out[i] = 0
		}
		return out
	}
	// Highest first, so that the top accidental takes the file next to
	// the chord and the others step out from it. Two on the same step —
	// the natural and the sharp of an altered unison — cannot share a
	// file; the higher-pitched note's goes first, because its head is the
	// one on the right, and the signs then read in the same order as the
	// heads: natural, sharp, F, F sharp. See displacedHeads.
	sort.SliceStable(order, func(a, b int) bool {
		sa, sb := steps[order[a]], steps[order[b]]
		if sa != sb {
			return sa > sb
		}
		return notes[order[a]].Pitch.MIDI() > notes[order[b]].Pitch.MIDI()
	})

	type span struct{ top, bottom float64 }
	var files [][]span
	for _, i := range order {
		up, down := glyphReachIn(f, smufl.AccidentalGlyph(notes[i].Accidental))
		y := stepY(float64(steps[i]))
		mine := span{top: y - up - accidentalAir, bottom: y + down + accidentalAir}
		k := 0
		for ; k < len(files); k++ {
			room := true
			for _, other := range files[k] {
				if mine.top < other.bottom && other.top < mine.bottom {
					room = false
					break
				}
			}
			if room {
				break
			}
		}
		if k == len(files) {
			files = append(files, nil)
		}
		files[k] = append(files[k], mine)
		out[i] = k
	}
	return out
}

// accidentalFiles is accidentalFilesIn in Bravura, the font a score is in unless it names another.
func accidentalFiles(notes []*model.Note, steps []int) []int {
	return accidentalFilesIn(smufl.Default(), notes, steps)
}

// accidentalFiles is accidentalFilesIn in the font this score is drawn in.
func (e *engraver) accidentalFiles(notes []*model.Note, steps []int) []int {
	return accidentalFilesIn(e.font, notes, steps)
}

// accidentalShifts is how far left each file of accidentals is drawn from
// the one nearest the chord, given how wide each sign is.
func accidentalShifts(files []int, width func(int) float64) []float64 {
	most := -1
	for _, k := range files {
		if k > most {
			most = k
		}
	}
	if most < 0 {
		return nil
	}
	widest := make([]float64, most+1)
	for i, k := range files {
		if k < 0 {
			continue
		}
		if w := width(i); w > widest[k] {
			widest[k] = w
		}
	}
	out := make([]float64, most+1)
	for k := 1; k <= most; k++ {
		out[k] = out[k-1] + widest[k-1] + accidentalFileGap
	}
	return out
}

// accidentalAt is where one note's sign is drawn: the x its file is measured
// from, and how far left of that its own file stands.
type accidentalAt struct{ left, shift float64 }

// planAccidentals works out where every sign in a bar goes, before any of
// them is drawn.
//
// By the column and not by the chord. What a reader sees as a chord is every
// note struck at once, however many lines of music they are written on — two
// voices of a piano part share one set of files, as they share one stem
// column — and a sign placed knowing only its own chord is a sign placed
// against half of what is there. Reported from a staff whose two voices each
// carried an accidental at the same moment: "in this situation I have a
// collision".
func (e *engraver) planAccidentals(items []*placed) {
	e.accSpots = nil

	type group struct {
		at    model.Duration
		left  float64
		notes []*model.Note
		steps []int
	}
	var groups []*group
	for _, p := range items {
		notes, steps := e.signedNotes(p)
		if len(notes) == 0 {
			continue
		}
		// By the moment they sound at, not by where they are drawn. Two
		// voices a second apart are placed a notehead apart across the
		// stem — that is how a reader sees there are two — so grouping by
		// the column's x put each of them in a file of its own and left
		// them exactly where they had collided.
		var g *group
		for _, c := range groups {
			if c.at.Cmp(p.start) == 0 {
				g = c
				break
			}
		}
		if g == nil {
			g = &group{at: p.start, left: math.Inf(1)}
			groups = append(groups, g)
		}
		if l := e.headsLeft(p); l < g.left {
			g.left = l
		}
		g.notes = append(g.notes, notes...)
		g.steps = append(g.steps, steps...)
	}
	// Clear of every notehead sounding at that moment, not only of those
	// that carry a sign. Two voices crossing at a second put the lower one
	// a notehead to the left, and where only the upper one had a sign, its
	// file was measured from the upper voice alone and drawn on the head
	// of the other: a flat on an A♭ over the B♭ beside it, which needs
	// none in two flats.
	for _, p := range items {
		if p.rest != nil || (p.note == nil && p.chord == nil) ||
			(p.hidden() && !e.opt.ShowHidden) {
			continue
		}
		for _, g := range groups {
			if g.at.Cmp(p.start) != 0 {
				continue
			}
			if l := e.headsLeft(p); l < g.left {
				g.left = l
			}
			break
		}
	}

	for _, g := range groups {
		files := e.accidentalFiles(g.notes, g.steps)
		shifts := accidentalShifts(files, func(i int) float64 {
			return e.accidentalWidth(g.notes[i])
		})
		for i, n := range g.notes {
			k := files[i]
			if k < 0 {
				continue
			}
			shift := 0.0
			if k > 0 {
				shift = shifts[k]
			}
			if e.accSpots == nil {
				e.accSpots = map[*model.Note]accidentalAt{}
			}
			e.accSpots[n] = accidentalAt{left: g.left, shift: shift}
		}
	}
}

// signedNotes is the notes of an element that carry an accidental, with the
// staff step each one sits at.
func (e *engraver) signedNotes(p *placed) ([]*model.Note, []int) {
	// A hidden note's accidental goes with it.
	if p.hidden() && !e.opt.ShowHidden {
		return nil, nil
	}
	var notes []*model.Note
	switch {
	case p.note != nil:
		notes = []*model.Note{p.note}
	case p.chord != nil:
		notes = p.chord.Notes
	default:
		return nil, nil
	}
	at := []int{p.step}
	if p.chord != nil {
		at = e.chordSteps(p.clef, p.chord)
	}
	var out []*model.Note
	var steps []int
	for i, n := range notes {
		if smufl.AccidentalGlyph(n.Accidental) == "" || n.Head == model.HeadSlash {
			continue
		}
		out = append(out, n)
		steps = append(steps, at[i])
	}
	return out, steps
}

// headsLeft is the left edge of an element's noteheads, which for a chord
// takes in the head that stepped across the stem.
func (e *engraver) headsLeft(p *placed) float64 {
	if p.chord == nil {
		return p.x
	}
	head := smufl.NoteheadGlyph(p.value)
	if len(p.chord.Notes) > 0 {
		head = smufl.NoteheadGlyphOf(p.value, p.chord.Notes[0].Head)
	}
	if e.stemUp(p) {
		return p.x
	}
	steps := e.chordSteps(p.clef, p.chord)
	for _, sh := range displacedHeads(steps, chordPitches(p.chord), false) {
		if sh {
			return p.x - e.adv(head)
		}
	}
	return p.x
}

// accidentalWidth is how wide a note's sign is drawn, brackets and all.
func (e *engraver) accidentalWidth(n *model.Note) float64 {
	g := smufl.AccidentalGlyph(n.Accidental)
	if g == "" || n.Head == model.HeadSlash {
		return 0
	}
	w := e.adv(g)
	if n.Parens {
		w += e.adv("accidentalParensLeft") + e.adv("accidentalParensRight")
	}
	return w
}

// drawAccidental writes a note's sign in front of it, in brackets where the
// note asks for them.
//
// at is the left edge of the notehead the sign belongs to: the sign is
// written to the left of it, and a bracketed one reaches further left still,
// which is why the room is booked before the music is drawn rather than
// taken from whatever happens to be beside it.
//
// It answers with the left edge of what stands in front of the notehead —
// the sign, the brackets round it, the bracket round the head — which is
// where a bracket opening a run of notes goes. See openRunBracket.
func (e *engraver) drawAccidental(n *model.Note, at, y float64) float64 {
	g := smufl.AccidentalGlyph(n.Accidental)
	// A slash has no pitch, so nothing to raise or lower.
	if g == "" || n.Head == model.HeadSlash {
		if n.Bracketed {
			at -= e.bracketRoom()
		}
		return at
	}
	// Where the column settled it, where the column was asked. See
	// planAccidentals; a grace note's signs are not in it and keep the
	// place the caller worked out.
	if spot, ok := e.accSpots[n]; ok {
		at = spot.left - spot.shift
	}
	// Outside the bracket round the notehead, not inside it.
	if n.Bracketed {
		at -= e.bracketRoom()
	}
	size := e.glyphSize()
	x := at - e.opt.Spacings.AccidentalToNote - e.adv(g)
	if !n.Parens {
		e.lay.Glyphs = append(e.lay.Glyphs, Glyph{Name: g, X: x, Y: y, Size: size})
		return x
	}
	left, right := "accidentalParensLeft", "accidentalParensRight"
	lw, rw := e.adv(left), e.adv(right)
	x -= lw + rw
	e.lay.Glyphs = append(e.lay.Glyphs,
		Glyph{Name: left, X: x, Y: y, Size: size},
		Glyph{Name: g, X: x + lw, Y: y, Size: size},
		Glyph{Name: right, X: x + lw + e.adv(g), Y: y, Size: size})
	return x
}

/*
 * One pair of brackets round a run of notes.
 *
 * The opening bracket stands in front of the first note and everything
 * written before its head, the accidental included; the closing one after
 * the last note and its dots. "(♮A A)": a passage that may be left out, or
 * one an editor supplied. Brackets round each notehead say something else
 * and look it — "♮(A) (A)" — which was all there was to ask for. Reported
 * from the last bar of Vasco, against the printed copy.
 *
 * In the brackets an accidental is put in, which are tall enough to stand
 * beside a sign: the ones made for a notehead are no taller than the head.
 */

// runBracketGap is the air between a run's bracket and what it encloses.
const runBracketGap = 0.12

// runBracketAfter is the air after a run's closing bracket, before whatever
// is written next.
const runBracketAfter = 0.15

const runBracketLeft, runBracketRight = "accidentalParensLeft", "accidentalParensRight"

// openRunBracket writes the bracket a run of notes opens with. left is the
// left edge of what stands in front of the notehead.
func (e *engraver) openRunBracket(left, y float64, ref int) {
	e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
		Name: runBracketLeft, X: left - runBracketGap - e.adv(runBracketLeft),
		Y: y, Ref: ref, Size: e.glyphSize(),
	})
}

// closeRunBracket writes the bracket a run of notes closes with. right is
// the right edge of the notehead and its dots.
func (e *engraver) closeRunBracket(right, y float64, ref int) {
	e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
		Name: runBracketRight, X: right + runBracketGap, Y: y, Ref: ref, Size: e.glyphSize(),
	})
}

// runBracketLead is the room a run's opening bracket needs in front of
// whatever stands before the noteheads.
func (e *engraver) runBracketLead(notes []*model.Note) float64 {
	for _, n := range notes {
		if n.BracketStart {
			return e.font.Advance(runBracketLeft) + runBracketGap
		}
	}
	return 0
}

// runBracketRoom is how far right of its column an element's ink reaches
// for the bracket closing a run, measured from the notehead as a flag's
// room is, and zero where it closes none. See slot.flag.
func (e *engraver) runBracketRoom(el model.Element) float64 {
	var notes []*model.Note
	switch n := el.(type) {
	case *model.Note:
		notes = []*model.Note{n}
	case *model.Chord:
		notes = n.Notes
	}
	closes := false
	for _, n := range notes {
		closes = closes || n.BracketStop
	}
	if !closes {
		return 0
	}
	sp := e.opt.Spacings
	w := noteheadInkIn(e.font, notes[0].Head, el.Duration()) + e.chordStepOut(el)
	if _, dots, ok := el.Duration().Written(); ok && dots > 0 {
		w += sp.DotToNote + float64(dots)*e.dotStep(sp)
	}
	return w + runBracketGap + e.font.Advance(runBracketRight) + runBracketAfter
}

func (e *engraver) drawNoteHead(p *placed) {
	n := p.note
	// On a tab the fret is the note: no sharp or flat beside it, as a
	// chord's frets have none. Drawn regardless, a single F sharp on a
	// guitar's tab carried a sharp sign beside its 2.
	left := p.x
	if _, _, fretted := tabPosition(e.tab, n, e.tabShift); e.tab == nil || !fretted || n.Head == model.HeadSlash {
		left = e.drawAccidental(n, p.x, e.y+stepY(float64(p.step)))
	}
	head := smufl.NoteheadGlyphOf(p.value, n.Head)
	y := e.y + stepY(float64(p.step))
	if e.tab != nil && e.fretNumber(n, p.x+e.headW(p.value)/2, y, p.index) {
		e.lay.Refs[p.index] = RefPos{X: p.x, Y: y, Staff: e.y}
		p.dotsEnd = e.drawDots(p.x+e.adv(head)+e.dotGap(e.stemUp(p)),
			float64(p.step), p.dots)
		return
	}
	e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
		Name: head, X: p.x, Y: y, Ref: p.index, Size: e.glyphSize(),
		Colour: e.noteColour(n),
	})
	e.lay.Refs[p.index] = RefPos{X: p.x, Y: y, Staff: e.y}
	e.ledgerLines(p.x, e.adv(head), p.step)
	right := e.drawBrackets(n, p.x, e.adv(head), y, p.index)
	p.dotsEnd = e.drawDots(p.x+e.adv(head)+right+e.dotGap(e.stemUp(p)), float64(p.step), p.dots)
	if n.BracketStart {
		e.openRunBracket(left, y, p.index)
	}
	if n.BracketStop {
		e.closeRunBracket(math.Max(p.x+e.adv(head)+right, p.dotsEnd), y, p.index)
	}
}

// drawBrackets puts a notehead in brackets, where the note asks for them,
// and says how far the right one reaches past the head: the dots go after
// it rather than through it.
func (e *engraver) drawBrackets(n *model.Note, x, width, y float64, ref int) float64 {
	if !n.Bracketed {
		return 0
	}
	size := e.glyphSize()
	e.lay.Glyphs = append(e.lay.Glyphs,
		Glyph{Name: "noteheadParenthesisLeft", X: x - e.bracketRoom(), Y: y, Ref: ref, Size: size},
		Glyph{Name: "noteheadParenthesisRight", X: x + width + bracketGap, Y: y, Ref: ref, Size: size})
	return e.bracketRoom()
}

func (e *engraver) drawChordHeads(p *placed) {
	ch := p.chord
	// A chord of slashes is one slash. Its notes are kept — the voicing to
	// go back to when the slashes are taken off — but on the page they are
	// all one rhythm on the middle line, and drawn one over the other they
	// were a slash shouldered aside by its own twin.
	if allSlashed(p.clef, ch) {
		head := smufl.NoteheadGlyphOf(p.value, model.HeadSlash)
		y := e.y + stepY(float64(middleStep))
		e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
			Name: head, X: p.x, Y: y, Ref: p.index, Size: e.glyphSize(),
		})
		e.lay.Refs[p.index] = RefPos{X: p.x, Y: y, Staff: e.y}
		p.dotsEnd = e.drawDots(p.x+e.adv(head)+e.dotGap(e.stemUp(p)), float64(middleStep), p.dots)
		return
	}
	head := smufl.NoteheadGlyph(p.value)
	if len(ch.Notes) > 0 {
		head = smufl.NoteheadGlyphOf(p.value, ch.Notes[0].Head)
	}
	up := e.stemUp(p)

	steps := e.chordSteps(p.clef, ch)
	shifted := displacedHeads(steps, chordPitches(ch), up)

	// Which side a displaced notehead steps to: across the stem, and the
	// stem is on the far side of the chord from where it points.
	//
	// A chord is read from its stem end — upwards from the bottom note of a
	// stem-up chord, downwards from the top note of a stem-down one — and
	// the note that gives way is the second one of the pair as it is read.
	// It steps across the stem, so with the stem up it goes right of a stem
	// standing at the right of the column, and with the stem down it goes
	// left of a stem standing at the left. Moving it right either way put a
	// stem-down chord's lower note out on the wrong side, hanging off the
	// chord with the stem running down between them: reported as "the A
	// should be on the left, otherwise the chord looks weird".
	step := e.adv(head)
	if !up {
		step = -step
	}
	leftmost := p.x
	if step < 0 {
		for _, sh := range shifted {
			if sh {
				leftmost = p.x + step
				break
			}
		}
	}

	for i, n := range ch.Notes {
		at := steps[i]
		// Noteheads a second apart cannot sit on the same side of the stem.
		offset := 0.0
		if shifted[i] {
			offset = step
		}
		if p.split {
			// On the staff it is written on, at that staff's height and
			// read against its clef, with its own ledger lines: the step
			// it was placed by is only ever near where it is. See
			// chordSteps.
			h := e.splitHeadOf(p.clef, ch, n)
			e.onShiftedStaff(h.dy, h.cross, func() {
				e.drawChordHead(p, n, i, h.step, offset, leftmost, head)
			})
			continue
		}
		if e.tab != nil {
			y := e.y + stepY(float64(at))
			if e.fretNumber(n, p.x+e.headW(p.value)/2, y, p.index) {
				if i == 0 {
					e.lay.Refs[p.index] = RefPos{X: p.x, Y: y, Staff: e.y}
				}
				continue
			}
		}
		e.drawChordHead(p, n, i, at, offset, leftmost, head)
	}
	if p.split {
		// Found by the staff the chord belongs to, whichever of its heads
		// came first.
		r := e.lay.Refs[p.index]
		r.Staff = e.y
		e.lay.Refs[p.index] = r
	}
	e.drawChordDots(p, steps, shifted, head, up)

	// The bracket closing a run of notes, after the chord and its dots.
	if e.tab != nil {
		return
	}
	right := p.x + e.adv(head)
	if up {
		for _, sh := range shifted {
			if sh {
				right += e.adv(head)
				break
			}
		}
	}
	right = math.Max(right, p.dotsEnd)
	for i, n := range ch.Notes {
		if !n.BracketStop {
			continue
		}
		if p.split {
			h := e.splitHeadOf(p.clef, ch, n)
			e.onShiftedStaff(h.dy, h.cross, func() {
				e.closeRunBracket(right, e.y+stepY(float64(h.step)), p.index)
			})
			continue
		}
		e.closeRunBracket(right, e.y+stepY(float64(steps[i])), p.index)
	}
}

// drawChordHead draws one notehead of a chord at step on the staff at e.y,
// with its accidental, its brackets and its ledger lines.
func (e *engraver) drawChordHead(p *placed, n *model.Note, i, at int, offset, leftmost float64, head string) {
	// Clear of the whole chord, the stepped-out head included. The
	// accidentals of a chord stand in files of their own, worked out
	// for the whole column before anything is drawn, so they all move
	// together or the lowest of them is printed on the notehead that
	// stepped left. See planAccidentals.
	left := e.drawAccidental(n, leftmost, e.y+stepY(float64(at)))
	// The bracket opening a run, in front of that. The one closing a run
	// waits for the chord's dots: see drawChordHeads.
	if n.BracketStart {
		e.openRunBracket(left, e.y+stepY(float64(at)), p.index)
	}
	// Every notehead carries the chord's own ref, not just the first.
	// A chord is one element: selecting it must light all of it up, and
	// clicking any of its heads must find it.
	e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
		Name: smufl.NoteheadGlyphOf(p.value, n.Head),
		X:    p.x + offset,
		Y:    e.y + stepY(float64(at)),
		Ref:  p.index,
		Size: e.glyphSize(),
		// Each head of a chord by its own letter: a C major triad is
		// three different notes and comes out in three colours, which
		// is exactly what somebody learning to read one needs to see.
		Colour: e.noteColour(n),
	})
	if i == 0 {
		e.lay.Refs[p.index] = RefPos{X: p.x, Y: e.y + stepY(float64(at)), Staff: e.y}
	}
	e.drawBrackets(n, p.x+offset, e.adv(head), e.y+stepY(float64(at)), p.index)
	// Under the notehead it carries, which for a stepped-out head is
	// not the column: a ledger line drawn at the column left that head
	// floating beside it with a line under thin air.
	e.ledgerLines(p.x+offset, e.adv(head), at)
}

// drawChordDots puts a dot beside every notehead of a dotted chord.
//
// The dot is part of how long a note is, and every note of the chord is that
// long: a dot drawn beside the top notehead alone says the chord is dotted
// without saying which of its notes are, and leaves the other heads reading
// as the plain value.
//
// They line up in one column clear of the whole chord, a notehead pushed
// across the stem included, and no two of them share a space — a dot cannot
// sit on a staff line, so a notehead on a line takes the space above it
// unless the note a second higher has already taken that space, and then it
// takes the space below. Two noteheads at the same pitch share one dot.
func (e *engraver) drawChordDots(p *placed, steps []int, shifted []bool, head string, up bool) {
	if p.dots <= 0 || len(steps) == 0 {
		return
	}
	// Past the furthest-right notehead, not merely past the column: a dot
	// placed off the unshifted heads is drawn on top of a shifted one. Only
	// a stem-up chord's heads step right; a stem-down chord's step left,
	// out of the dots' way.
	right := p.x + e.adv(head)
	if up {
		for _, s := range shifted {
			if s {
				right += e.adv(head)
				break
			}
		}
	}
	x := right + e.dotGap(up)
	if p.split {
		// Each staff's heads dotted in the spaces of that staff.
		byStaff := map[model.CrossStaff][]int{}
		var order []model.CrossStaff
		for _, n := range p.chord.Notes {
			h := e.splitHeadOf(p.clef, p.chord, n)
			if _, ok := byStaff[h.cross]; !ok {
				order = append(order, h.cross)
			}
			byStaff[h.cross] = append(byStaff[h.cross], h.step)
		}
		for _, c := range order {
			e.onShiftedStaff(e.splitShift(c), c, func() {
				for _, ds := range chordDotSteps(byStaff[c]) {
					p.dotsEnd = math.Max(p.dotsEnd, e.dotsAt(x, float64(ds), p.dots))
				}
			})
		}
		return
	}
	for _, ds := range chordDotSteps(steps) {
		p.dotsEnd = math.Max(p.dotsEnd, e.dotsAt(x, float64(ds), p.dots))
	}
}

// chordDotSteps gives the step each of a chord's dots sits at, one per
// distinct notehead, from the bottom of the chord up.
func chordDotSteps(steps []int) []int {
	seen := map[int]bool{}
	var heads []int
	for _, s := range steps {
		if seen[s] {
			continue
		}
		seen[s] = true
		heads = append(heads, s)
	}
	sort.Ints(heads)

	// A notehead in a space has only one place to put its dot, so those are
	// claimed first and the ones on lines fit around them.
	taken := map[int]bool{}
	for _, s := range heads {
		if s%2 != 0 {
			taken[s] = true
		}
	}
	out := make([]int, 0, len(heads))
	for _, s := range heads {
		if s%2 != 0 {
			out = append(out, s)
			continue
		}
		at := s + 1
		if taken[at] && !taken[s-1] {
			at = s - 1
		}
		taken[at] = true
		out = append(out, at)
	}
	return out
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

/*
 * Stems, flags and beams
 */

// beatDuration returns the span that notes are grouped within. Compound
// meters beat in threes, so 6/8 groups by a dotted quarter rather than an
// eighth, which is what makes its beaming look right.
//
// The rule itself lives on the meter, because the beaming is not the only
// thing that asks what a beat is: so do the marks drawn over the beats and
// the metronome that ticks on them. See model.TimeSignature.BeatUnit.
func beatDuration(t model.TimeSignature) model.Duration {
	return t.BeatUnit()
}

// beamGroups splits a measure into runs of notes that share beams.
//
// One voice at a time. Two lines of music on a staff are beamed separately
// however close together they run: a beam joining a note of the upper voice
// to a note of the lower says they are one line of music, which is the one
// thing the notation is there to deny.
func beamGroups(items []*placed, t model.TimeSignature) [][]*placed {
	most := 0
	for _, p := range items {
		if p.voice > most {
			most = p.voice
		}
	}
	if most > 0 {
		var out [][]*placed
		for v := 0; v <= most; v++ {
			var mine []*placed
			for _, p := range items {
				if p.voice == v {
					mine = append(mine, p)
				}
			}
			out = append(out, beamGroupsOfOne(mine, t)...)
		}
		return out
	}
	return beamGroupsOfOne(items, t)
}

func beamGroupsOfOne(items []*placed, t model.TimeSignature) [][]*placed {
	beat := beatDuration(t)
	var out [][]*placed
	var cur []*placed

	// Whether the group being built is inside a tuplet. A tuplet is read
	// as one thing — the figure over it says so — and the beat does not
	// break it: twenty-two notes in the time of a 6/4 bar are one beam in
	// every printed edition, and broken at the beat they came out as two
	// beams with a bracket slung under both to carry the 22.
	//
	// Only within one group: two triplets in a row are two tuplets, each
	// starting and stopping, so they still break between themselves.
	inTuplet := false
	flush := func() {
		// Two or more, and a note among them: a beam is hung from stems,
		// and rests alone have none to hang it from.
		if len(cur) > 1 && len(sounded(cur)) > 0 {
			out = append(out, cur)
		}
		cur = nil
		inTuplet = false
	}
	// Which beat a moment is in, which for a composite meter is which of
	// its groups: 3+2+2/8 is beamed three, two, two.
	beatOf := func(d model.Duration) int {
		if beat.Float() == 0 {
			return 0
		}
		return t.BeatAt(d)
	}

	for _, p := range items {
		if !p.beamable() {
			flush()
			continue
		}
		// A beam written by hand overrides the grouping by beat. Music is
		// phrased against the beat often enough that the engraver's guess has
		// to be arguable with.
		beam := model.BeamAuto
		if m := p.marks(); m != nil {
			beam = m.Beam
		}
		switch beam {
		case model.BeamNone:
			flush()
			continue
		case model.BeamStart:
			flush()
			cur = append(cur, p)
			continue
		case model.BeamContinue:
			cur = append(cur, p)
			continue
		case model.BeamStop:
			cur = append(cur, p)
			flush()
			continue
		}
		if len(cur) > 0 && beatOf(p.start) != beatOf(cur[0].start) && !inTuplet {
			// A group opened by hand is not broken by the beat.
			if m := cur[0].marks(); m == nil || m.Beam != model.BeamStart {
				flush()
			}
		}
		cur = append(cur, p)
		if m := p.marks(); m != nil && m.Tuplet != nil {
			if m.Tuplet.Start {
				inTuplet = true
			}
			if m.Tuplet.Stop {
				inTuplet = false
			}
		}
	}
	flush()
	return mergeBeamUnits(out, t)
}

/*
 * Beats joined into the unit the metre is read in.
 *
 * Breaking a beam at every beat is readable and is not what printed music
 * does. The handbooks are specific about it: simple quadruple metre is read
 * as two units of duple — beats one and two, then three and four — and
 * "these two units must always be clearly distinguished", which means eight
 * eighths in four four are beamed four and four, never eight ones and twos.
 * Simple duple is one unit of the whole bar. Simple triple keeps its three
 * beats and must not be beamed as compound duple, which is why three four is
 * left alone. Compound metre is already grouped by its pulse, because
 * beatDuration gives a dotted beat there.
 *
 * The exception, and it is the reason this is a second pass rather than a
 * wider beat: a beat that is uneven is not joined to its neighbour. A unit
 * of a dotted eighth, a sixteenth and two eighths beamed as one says the bar
 * is in something other than what it is in — and a unit of all the same
 * value says exactly what it is. So the test is that every note across the
 * two beats is written the same, which is what the examples in the books all
 * have in common.
 */

// beamUnitBeats is how many beats are read as one unit in this metre.
func beamUnitBeats(t model.TimeSignature) int {
	// A composite meter has said how it is grouped, and its groups are
	// not joined: that is what writing 3+2+2 rather than 7 is for.
	if t.GroupSizes() != nil {
		return 1
	}
	// Compound is grouped by pulse already: beatDuration returns the dotted
	// beat, so one of those beats is the three the handbooks join.
	if t.Beats%3 == 0 && t.Beats > 3 {
		return 1
	}
	switch t.Beats {
	case 2, 4:
		return 2
	}
	return 1
}

// mergeBeamUnits joins the beat-runs that belong to one metrical unit.
func mergeBeamUnits(groups [][]*placed, t model.TimeSignature) [][]*placed {
	per := beamUnitBeats(t)
	if per < 2 || len(groups) < 2 {
		return groups
	}
	beat := beatDuration(t)
	if beat.Float() == 0 {
		return groups
	}
	unitOf := func(p *placed) int {
		return int(math.Floor(p.start.Float()/(beat.Float()*float64(per)) + 1e-9))
	}

	out := make([][]*placed, 0, len(groups))
	for _, g := range groups {
		if len(out) == 0 {
			out = append(out, g)
			continue
		}
		last := out[len(out)-1]
		if joinableBeamUnit(last, g, unitOf) {
			out[len(out)-1] = append(last, g...)
			continue
		}
		out = append(out, g)
	}
	return out
}

// writtenLength is how long an element is as it is written: its value, and
// half as much again for each dot.
func writtenLength(p *placed) model.Duration {
	d := p.value.Duration()
	for i := 0; i < p.dots; i++ {
		d = model.Duration{Num: d.Num * 3, Den: d.Den * 2}.Reduced()
	}
	return d
}

// joinableBeamUnit says whether one beat's beam carries on into the next.
func joinableBeamUnit(a, b []*placed, unitOf func(*placed) int) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	// The same unit of the metre, or there is nothing to join.
	if unitOf(a[0]) != unitOf(b[0]) {
		return false
	}
	// Touching in time: anything between them — a rest, a longer note — is
	// a break somebody can see, and beaming over it would deny it.
	if a[len(a)-1].start.Add(writtenLength(a[len(a)-1])).Cmp(b[0].start) != 0 {
		return false
	}
	// All of one value. An uneven beat joined to its neighbour reads as a
	// bar in some other metre.
	v, d := a[0].value, a[0].dots
	// And that value an eighth. Four eighths under one beam is the half bar
	// the books ask for; eight sixteenths or sixteen thirty-seconds under
	// one is a run nobody can count, and those are beamed a beat at a time
	// however even they are. They were joined like the eighths, because
	// "all of one value" was the whole of the test.
	if v != model.Eighth {
		return false
	}
	for _, p := range append(append([]*placed{}, a...), b...) {
		if p.value != v || p.dots != d {
			return false
		}
		// A beam somebody wrote by hand is theirs, and the metre does not
		// get to extend it.
		if m := p.marks(); m != nil && m.Beam != model.BeamAuto {
			return false
		}
		// And a tuplet is one thing already.
		if m := p.marks(); m != nil && m.Tuplet != nil {
			return false
		}
	}
	return true
}

// setStemDirections settles which way every stem in a measure points.
//
// It runs before anything is drawn, because the answer is needed by more than
// the stems: the dots after a notehead, the articulations, and the slurs and
// ties all sit on the side away from the stem. Asking each of them to work it
// out again from the note alone is how they came to disagree with the stem
// actually on the page.
func (e *engraver) setStemDirections(items []*placed, t model.TimeSignature, measure int) {
	// More than one line of music on the staff settles the question before
	// the notes get a say: the upper voice takes its stems up and the lower
	// takes them down, however high or low either happens to sit. That is
	// what tells a reader which note belongs to which line, and it is the
	// whole reason two voices can share a staff at all.
	// More than one line of music, which is the question — not whether
	// something is numbered as a second voice. A bar whose music is all in
	// the second voice with nothing in the first is one line of music
	// however it is numbered, and treating it as two turned every stem in
	// it down by number and sent its ties to the stem side with them. Bumpty
	// Bump is written that way from bar 26 on, and its bar 27 has a tie
	// drawn under four notes that all stem down.
	//
	// On this staff, too. A voice written wholly on the staff next door is
	// not a second line of music here, however it is numbered: the Altès
	// right hand puts its chords on the bass staff as a second voice, and
	// counted here they turned the first voice's stems down, alone on its
	// staff, with its staccatos under the beam.
	seen := map[int]bool{}
	for _, p := range items {
		if p.cross == model.OnOwnStaff {
			seen[p.voice] = true
		}
	}
	multi := len(seen) > 1
	// And the other way about: a voice the staff next door writes onto
	// this one is a line of music here while it sounds. One line of this
	// staff's own with the right hand's chords written in over it is two
	// lines, and this staff's is the lower — its stems go down, away from
	// the chords. Left to its notes alone, the Altès left hand's E flats
	// under the staff stemmed up and were beamed through the chords the
	// right hand holds there, with the beam squeezed down onto their
	// noteheads. Only while they sound: the eighths after the right hand's
	// chord has stopped are a line on their own again, and beam as one.
	e.crossIns = nil
	if !multi {
		e.crossIns = e.crossedIn(measure)
	}
	// Kept for the bar, because the stems are not the only thing this
	// settles: which side a tie or a slur falls on turns on it too, and
	// where a rest goes. See curveAbove and restClear.
	e.sharedStaff = multi

	// Which voice is actually the upper one.
	//
	// Normally the first, which is what the numbering means and what the
	// rule above assumes. Not always: a part may write the held note as the
	// second voice and the moving line as the first, and then the first
	// voice is the lower one. Altes ends that way — the left hand holds an
	// E and a G in its second voice while its first plays a triplet on the
	// C below — and stems forced up by number sent the triplet's beam over
	// the top of the chord it is written under, where the original prints
	// it below the notes, as anyone would.
	//
	// Only where the inversion is plain: the first voice never rises above
	// the second. Voices that cross are not a case of the numbering being
	// the wrong way round, and the numbering is what tells the reader which
	// line is which.
	//
	// Touching is not crossing. This asked for every note of the one voice
	// strictly below every note of the other, so the two lines sharing a
	// single pitch — at different moments, in different bars of the same
	// phrase — read as a crossing and turned every stem in the bar round.
	// Writing a B into the upper line of a right hand whose lower line had
	// already touched that B flipped the whole bar: the upper voice's stems
	// turned down into the chord beneath them and the lower voice's turned
	// up through it. One note typed, and the bar it was typed into was
	// engraved inside out.
	//
	// Two voices that are the same one note are not an inversion either,
	// which is what the second half of the test says.
	//
	// And it is asked of the notes that sound together, where there are
	// any. See voicesInverted.
	inverted := multi && voicesInverted(items)

	byVoice := func(p *placed) int {
		// Unless the score itself asked for a direction, which still wins.
		if m := p.marks(); m != nil && m.Stem == model.StemUp {
			return 1
		} else if m != nil && m.Stem == model.StemDown {
			return -1
		}
		up := p.voice%2 == 0
		if inverted {
			up = !up
		}
		if up {
			return 1
		}
		return -1
	}

	for _, g := range beamGroups(items, t) {
		dir := -1
		if d := acrossDir(g); d != 0 {
			dir = d
		} else if multi {
			dir = byVoice(g[0])
		} else if in := e.crossedOver(g...); in != model.OnOwnStaff {
			// Away from the notes written in, unless the score asked.
			dir = 1
			if in == model.OnStaffAbove {
				dir = -1
			}
			if m := g[0].marks(); m != nil && m.Stem == model.StemUp {
				dir = 1
			} else if m != nil && m.Stem == model.StemDown {
				dir = -1
			}
		} else if beamGroupUp(g) {
			dir = 1
		}
		for _, p := range g {
			p.stemDir = dir
		}
	}
	// A group finishing a beam begun in the bar before points the way that
	// beam already does: one beam, one direction.
	for _, p := range items {
		if open, ok := e.continuing(p, items); ok {
			// The way its notes point. Held over from rests alone it has
			// no direction yet, and what finishes it here keeps its own.
			dir := 0
			for _, q := range sounded(open.g) {
				dir = q.stemDir
				break
			}
			if dir == 0 {
				continue
			}
			for _, g := range beamGroups(items, t) {
				if g[0] == p {
					for _, q := range g {
						q.stemDir = dir
					}
				}
			}
			p.stemDir = dir
		}
	}
	// A rest on a shared staff keeps out of the other voice's way, on the
	// same side as its own voice's stems. Two voices write a rest in the
	// same place as readily as they write a note there, and the middle of
	// the staff is where both of them land: a quarter rest in the second
	// voice was printed over the first voice's held note.
	if multi {
		for _, p := range items {
			if p.rest != nil {
				p.restShift = restClear(p, items, byVoice(p))
			}
		}
	}
	// Whatever is left stands alone and keeps its own inclination. Setting
	// it here as well means nothing downstream has to know the difference.
	for _, p := range items {
		if p.stemDir == 0 && p.rest == nil {
			switch {
			// A note written on the other staff points back at its own: a
			// left-hand note drawn on the treble staff stems down, under
			// the right hand's notes there, and not up through them. It is
			// the same way its stem goes when it is beamed to the notes it
			// left behind.
			case p.cross == model.OnStaffAbove && !stemForced(p):
				p.stemDir = -1
			case p.cross == model.OnStaffBelow && !stemForced(p):
				p.stemDir = 1
			case multi:
				p.stemDir = byVoice(p)
			case e.stemUp(p):
				p.stemDir = 1
			default:
				p.stemDir = -1
			}
		}
	}
}

// stemForced says the score asks for a stem direction on this element.
func stemForced(p *placed) bool {
	m := p.marks()
	return m != nil && m.Stem != model.StemAuto
}

// widenReach takes a note's steps into the lowest and highest its voice
// reaches in the bar.
func widenReach(reach map[int][2]int, voice, lo, hi int) {
	r, ok := reach[voice]
	if !ok {
		reach[voice] = [2]int{lo, hi}
		return
	}
	if lo < r[0] {
		r[0] = lo
	}
	if hi > r[1] {
		r[1] = hi
	}
	reach[voice] = r
}

// voicesInverted says whether the first voice of a bar lies under the
// second: the plain inversion that turns the stems round. See
// setStemDirections, which spells out why touching is not crossing and two
// voices on one note are not an inversion.
//
// Asked of the notes the two voices sound together, because that is the
// only place one line is over the other. It was asked of how far each voice
// reaches in the whole bar, and a bar is long enough for the two to pass
// through the same height at different moments without ever crossing: an
// upper line that ends on a G, over a lower line that had touched the A
// flat above it three beats earlier, was read as a crossing. One note
// typed at the end of the upper voice turned every stem and every beam in
// the bar over.
//
// A note one voice sounds while the other is silent has nothing to be
// compared with at its own moment, and is held to how far the other voice
// reaches in the bar. So two voices that never sound together are judged
// as they were, by reach alone; and a first voice that lies under the
// second for most of a bar, then goes on by itself up among the notes the
// second has played, is not plainly the lower line and keeps its number.
func voicesInverted(items []*placed) bool {
	type sound struct {
		from, to model.Duration
		lo, hi   int
	}
	var first, second []sound
	reach := map[int][2]int{} // voice -> lowest, highest step
	for _, p := range items {
		// Not a note written across, whose steps are counted against
		// the other staff's clef: a G on the bass staff's top space
		// has a higher number than a G in the treble, an octave above
		// it, and read as the upper voice.
		if p.rest != nil || p.cross != model.OnOwnStaff {
			continue
		}
		widenReach(reach, p.voice, p.lo, p.hi)
		var d model.Duration
		switch {
		case p.note != nil:
			d = p.note.Dur
		case p.chord != nil:
			d = p.chord.Dur
		default:
			continue // a symbol standing in the bar: placed, and not sounded
		}
		s := sound{from: p.start, to: p.start.Add(d), lo: p.lo, hi: p.hi}
		switch p.voice {
		case 0:
			first = append(first, s)
		case 1:
			second = append(second, s)
		}
	}
	a, ok := reach[0]
	if !ok {
		return false
	}
	b, ok := reach[1]
	if !ok || a[0] >= b[1] {
		return false
	}
	overlap := func(x, y sound) bool {
		return x.from.Cmp(y.to) < 0 && y.from.Cmp(x.to) < 0
	}
	for _, x := range first {
		alone := true
		for _, y := range second {
			if !overlap(x, y) {
				continue
			}
			alone = false
			// The first voice over the second, here: they cross, or the
			// numbering is right.
			if x.hi > y.lo {
				return false
			}
		}
		// Sounding by itself it has nothing to be under, and is held to
		// the whole of the other voice.
		if alone && x.hi > b[0] {
			return false
		}
	}
	for _, y := range second {
		alone := true
		for _, x := range first {
			if overlap(x, y) {
				alone = false
				break
			}
		}
		if alone && y.lo < a[1] {
			return false
		}
	}
	return true
}

// beamGroupUp is the one rule for which way a beamed group points.
//
// A beam cannot point two ways, so an explicit direction anywhere in the
// group settles it. Otherwise the note furthest from the middle line
// decides, as it does for a chord: the stems go away from it, so that the
// beam is on the side the music stays close to. Counting the notes either
// side instead turned a group of five low notes and one high G up, and the
// beam had to go over the G, a long way above the staff, on five stems
// stretched to reach it (the Altès solo, bars 91 and 96).
//
// Where the furthest notes above and below are as far out as each other,
// the group goes the way its stems are shorter in all, which puts the beam
// by most of its notes; and failing that, by how many notes there are
// either side.
func beamGroupUp(g []*placed) bool {
	above, below := 0, 0
	forced, forcedUp := false, false
	top, bottom := math.MinInt, math.MaxInt
	for _, p := range g {
		if m := p.marks(); m != nil && m.Stem != model.StemAuto && !forced {
			forced, forcedUp = true, m.Stem == model.StemUp
		}
		if p.rest != nil {
			continue
		}
		if p.hi > middleStep {
			above++
		}
		if p.lo < middleStep {
			below++
		}
		// A note written across is read against the other staff's clef,
		// and how far it is from this staff's middle line is no measure
		// of anything.
		if p.cross == model.OnOwnStaff {
			top, bottom = max(top, p.hi), min(bottom, p.lo)
		}
	}
	if forced {
		return forcedUp
	}
	if top == math.MinInt {
		return below >= above
	}
	if over, under := top-middleStep, middleStep-bottom; over != under {
		return under > over
	}
	// Stems up reach from each note's lowest head to a beam over the top
	// note; stems down from each highest head to one under the bottom.
	up, down := 0, 0
	for _, p := range g {
		if p.rest != nil || p.cross != model.OnOwnStaff {
			continue
		}
		up += top - p.lo
		down += p.hi - bottom
	}
	if up != down {
		return up < down
	}
	return below >= above
}

func (e *engraver) drawStemsAndBeams(part *model.Part, items []*placed, t model.TimeSignature) {
	groups := beamGroups(items, t)
	// A two-note tremolo is a group of its own. Its beams are drawn
	// between the two stems, which means the two stems have to arrive at
	// one line — and arriving at one line is the whole of what a beam
	// group does to a stem. So it is one, and the stems come out right for
	// the same reason a beamed pair's do.
	groups, held := e.carryBeams(part, items, groups)
	groups = append(groups, tremoloPairs(items)...)
	inGroup := map[*placed]bool{}
	for _, g := range groups {
		for _, p := range g {
			inGroup[p] = true
		}
	}
	for _, p := range held {
		inGroup[p] = true
	}

	for _, p := range items {
		// Nothing without a notehead has a stem. A rest plainly has none,
		// and neither has a symbol standing in the bar on its own: it is a
		// sign somebody drew, not a note. It is placed like one, so that it
		// has somewhere to stand against the staff — and being placed like
		// one it was given a quarter note's stem as well, drawn from the
		// middle line down past the bottom of the staff with nothing on the
		// end of it. A stroke through the bar, growing out of thin air.
		if p.rest != nil || p.symbol != nil || inGroup[p] {
			continue
		}
		e.drawLoneStem(p)
	}
	for _, g := range groups {
		e.drawGroup(g)
	}
}

// drawLoneStem is the stem of a note on no beam, with its flag.
func (e *engraver) drawLoneStem(p *placed) {
	// A hidden note has no stem on the page, and a grey one in the
	// editor, like its head. See drawHeads.
	if p.hidden() && !e.opt.ShowHidden {
		return
	}
	// Nor has a note written without one: the slash for each beat of a
	// bar to comp in.
	if m := p.marks(); m != nil && m.Stemless {
		return
	}
	glyphs, lines := len(e.lay.Glyphs), len(e.lay.Lines)
	from := e.marked()
	// On the staff it is drawn on, which for a note written across
	// is the one next door: a stem left behind on the home staff is
	// a stem joined to nothing.
	e.onCrossStaff(p, func() {
		e.drawingAt(p.scaleOf(), func() { e.drawSingleStem(p) })
	})
	e.splitInk([]*placed{p}, from)
	if p.hidden() {
		e.greyFrom(glyphs, lines)
	}
}

// drawGroup draws a beamed group, or the stem of a note left on its own.
func (e *engraver) drawGroup(g []*placed) {
	// Whatever was waiting for this beam goes on once it is drawn.
	defer e.heldBreaths(g)
	// What is left of a group held over the barline and never taken up can
	// be one note, or a rest with no note to beam it to.
	switch notes := sounded(g); {
	case len(notes) == 0:
		return
	case len(g) == 1:
		e.drawLoneStem(g[0])
		return
	}
	// A group is beamed together, so it is drawn at one size: the
	// first note's. A cue is whole bars of somebody else's line, so a
	// group with one small note in it is a group of small notes.
	draw := func() {
		from := e.marked()
		e.drawingAt(g[0].scaleOf(), func() { e.drawBeamGroup(g) })
		e.splitInk(g, from)
	}
	// A group written wholly on the staff next door is an ordinary group
	// there, beamed on its own side of its own notes, and is drawn as one
	// with the staff moved under it. Taken for a group crossing the
	// staves, its beam was laid in the gap above it whichever way its
	// stems were meant to go: the Altès right hand's staccato chords on
	// the bass staff had the beam over them, their dots on the beam and
	// their triplet's 3 under the staff below.
	//
	// The notes' own shift is put by while it is drawn, because the beam
	// adds it where a group does cross; added to a staff already moved,
	// the stems would start a staff away from their notes.
	if lead := allAcross(g); lead != nil {
		e.onCrossStaff(lead, func() {
			dy := lead.crossDY
			for _, p := range g {
				p.crossDY = 0
			}
			defer func() {
				for _, p := range g {
					p.crossDY = dy
				}
			}()
			draw()
		})
		return
	}
	draw()
}

/*
 * A beam across the barline.
 *
 * Not something the engraver does on its own: a beam stops at the barline,
 * because the bar is how the beat is counted. But a run phrased over the
 * bar is written with one beam often enough — the last eighths of a bar
 * swept into the downbeat of the next — and that is a decision whoever is
 * writing it has made. It is said the way any beam is said by hand: the
 * note that opens it is marked start, the notes inside continue, the one
 * that closes it stop, and those can sit in two bars.
 *
 * The bars are drawn one at a time, so the part of the group in the first
 * bar is held back until the second is drawn and the two are drawn as one.
 * A group that the next bar does not take up — the line ends, or the next
 * bar does not begin with a continuation — is drawn as it stands.
 */

// beamLine names a line of music for a beam held over the barline: the
// staff and the voice.
type beamLine struct{ staff, voice int }

// openBeam is the part of a group drawn in the bar before.
type openBeam struct {
	g       []*placed
	measure int
}

// beamOf is how a note is beamed by hand.
func beamOf(p *placed) model.Beam {
	if m := p.marks(); m != nil {
		return m.Beam
	}
	return model.BeamAuto
}

// voiceEnds is the first and the last element of each voice in a bar. A
// symbol standing on its own is not in the line of music.
func voiceEnds(items []*placed) (first, last map[int]*placed) {
	first, last = map[int]*placed{}, map[int]*placed{}
	for _, p := range items {
		if p.symbol != nil {
			continue
		}
		if first[p.voice] == nil {
			first[p.voice] = p
		}
		last[p.voice] = p
	}
	return first, last
}

// opensOnBeam reports whether a voice of a bar begins by carrying on a beam
// from the bar before.
func opensOnBeam(part *model.Part, measure, voice int) bool {
	if part == nil || measure >= len(part.Measures) || part.Measures[measure] == nil {
		return false
	}
	m := part.Measures[measure]
	if voice >= len(m.Voices) || m.Voices[voice] == nil {
		return false
	}
	for _, el := range m.Voices[voice].Elements {
		var mk *model.Marks
		switch x := el.(type) {
		case *model.SymbolElement:
			continue
		case *model.Note:
			mk = &x.Marks
		case *model.Chord:
			mk = &x.Marks
		case *model.Rest:
			// Under the beam as a note is, if it is short enough to be.
			if v, _ := written(x.WrittenDuration(x.Dur)); v >= model.Eighth {
				mk = &x.Marks
			}
		}
		return mk != nil && (mk.Beam == model.BeamContinue || mk.Beam == model.BeamStop)
	}
	return false
}

// voicesOf is the voices of a bar in order.
func voicesOf(ends map[int]*placed) []int {
	var out []int
	for v := range ends {
		out = append(out, v)
	}
	sort.Ints(out)
	return out
}

// continuing reports whether p opens its bar by finishing a beam held over
// from the bar before, and which.
func (e *engraver) continuing(p *placed, items []*placed) (openBeam, bool) {
	open, ok := e.openBeams[beamLine{e.partIndex, p.voice}]
	if !ok || open.measure != e.barIndex-1 || !p.beamable() {
		return openBeam{}, false
	}
	if b := beamOf(p); b != model.BeamContinue && b != model.BeamStop {
		return openBeam{}, false
	}
	first, _ := voiceEnds(items)
	if first[p.voice] != p {
		return openBeam{}, false
	}
	return open, true
}

// carryBeams joins the group held over from the bar before to the one that
// finishes it here, and holds back a group this bar leaves open. It hands
// back what is to be drawn now and what is held.
func (e *engraver) carryBeams(part *model.Part, items []*placed, groups [][]*placed) ([][]*placed, []*placed) {
	first, last := voiceEnds(items)
	groupOf := func(p *placed) int {
		for i, g := range groups {
			for _, q := range g {
				if q == p {
					return i
				}
			}
		}
		return -1
	}
	// What was held for a line this bar does not take up is drawn as it
	// stands.
	for _, line := range e.openLines() {
		open := e.openBeams[line]
		if line.staff != e.partIndex {
			continue
		}
		if f := first[line.voice]; f != nil {
			if _, ok := e.continuing(f, items); ok {
				continue
			}
		}
		e.drawGroup(open.g)
		delete(e.openBeams, line)
	}
	// Joined to what was held.
	for _, v := range voicesOf(first) {
		f := first[v]
		line := beamLine{e.partIndex, v}
		open, ok := e.continuing(f, items)
		if !ok {
			continue
		}
		delete(e.openBeams, line)
		if i := groupOf(f); i >= 0 {
			groups[i] = append(append([]*placed{}, open.g...), groups[i]...)
		} else {
			groups = append(groups, append(append([]*placed{}, open.g...), f))
		}
	}
	// And held for the next bar.
	var held []*placed
	for _, v := range voicesOf(last) {
		l := last[v]
		if !l.beamable() {
			continue
		}
		if b := beamOf(l); b != model.BeamStart && b != model.BeamContinue {
			continue
		}
		// Only where the next bar takes it up. A note marked to open a
		// group that has nothing after it in its own bar is a note on
		// its own, and is drawn now like one.
		if !opensOnBeam(part, e.barIndex+1, v) {
			continue
		}
		var g []*placed
		if i := groupOf(l); i >= 0 {
			g = groups[i]
			groups = append(groups[:i], groups[i+1:]...)
		} else {
			g = []*placed{l}
		}
		if e.openBeams == nil {
			e.openBeams = map[beamLine]openBeam{}
		}
		e.openBeams[beamLine{e.partIndex, v}] = openBeam{g: g, measure: e.barIndex}
		held = append(held, g...)
	}
	return groups, held
}

// flushBeams draws whatever is still held at the end of a line: a beam is
// not carried from one system to the next.
func (e *engraver) flushBeams() {
	for _, line := range e.openLines() {
		e.drawGroup(e.openBeams[line].g)
		delete(e.openBeams, line)
	}
}

// openLines is the lines with a beam held open, in order, so that what is
// drawn comes out the same every time.
func (e *engraver) openLines() []beamLine {
	var out []beamLine
	for line := range e.openBeams {
		out = append(out, line)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].staff != out[j].staff {
			return out[i].staff < out[j].staff
		}
		return out[i].voice < out[j].voice
	})
	return out
}

// stemEnd is where a stem finishes, given the notehead at the far end of it
// — the top of a chord for a stem up, the bottom for a stem down.
//
// A stem is stemLength past that head, so a chord's stem is the chord's own
// spread plus a full stem. That is deliberate, and it is what the engraved
// editions do: the left hand of this Ellington holds octaves under the tune
// and the stems stand a good two spaces clear of the staff above them.
//
// Measuring from the head the stem grows out of instead gives an octave a
// stem that stops dead at its own top notehead, which reads as a line ruled
// between two notes rather than as a chord. It was tried, on the theory
// that the long stems were what made a bar of two voices unreadable; they
// were not — that was the stems of the two voices pointing into each other,
// which is setStemDirections' business and is fixed there.
//
// Except that it always reaches the middle line of the staff. A note out on
// ledger lines with a stem of the standard length has a stem that stops in
// mid air — for anything from the third ledger line out it never arrives at
// the staff at all, and the note reads as something floating above the
// music rather than as a high note on it. Reaching back to the middle line
// ties it to the staff, which is why every engraver does it; it is Gould's
// rule in Behind Bars and LilyPond's in stem.cc.
//
// This only ever lengthens a stem. A note inside the staff is already past
// the middle line at the standard length, so nothing it does is undone.
func (e *engraver) stemEnd(base float64, up bool) float64 {
	mid := e.y + stepY(middleStep)
	if up {
		return math.Min(base-e.stemLen(), mid)
	}
	return math.Max(base+e.stemLen(), mid)
}

// roomForFlag lengthens the stem of a chord whose flag would come down on
// one of its own noteheads.
//
// A flag on a stem up hangs to the right of the stem, and a chord with a
// second in it has a notehead on that side too: the upper note of the pair,
// stepped across the stem. With the standard stem the flag's curl reaches
// down to about the top note of the chord, and E, F and G together had the
// eighth's flag drawn into the F. The stem goes up until the flag clears the
// highest of the heads on its side. A stem down has its flag on the right
// and its stepped heads on the left, and never meets this.
func (e *engraver) roomForFlag(p *placed, flag string, tip float64) float64 {
	ch := p.chord
	if ch == nil || len(ch.Notes) < 2 || e.font == nil {
		return tip
	}
	box, ok := e.font.BBox(flag)
	if !ok {
		return tip
	}
	steps := e.chordSteps(p.clef, ch)
	top, found := 0, false
	for i, sh := range displacedHeads(steps, chordPitches(ch), true) {
		if sh && (!found || steps[i] > top) {
			top, found = steps[i], true
		}
	}
	if !found {
		return tip
	}
	// The top of that notehead, and the flag's lowest point under the tip
	// it hangs from — its box's bottom is below the origin, so negative.
	headTop := e.y + stepY(float64(top)) - 0.5*e.sc()
	if most := headTop - flagHeadGap*e.sc() + box.Bottom*e.sc(); most < tip {
		return most
	}
	return tip
}

// flagHeadGap is the least room between a flag and a notehead under it, in
// staff spaces.
const flagHeadGap = 0.25

// stemTip is where one note's stem finishes, whichever way it points.
//
// The three places that need it — the stem itself, the beam drawn through
// the stem ends, and the slur hung off them — have to agree about where a
// stem stops, or the beam is drawn where no stem reaches and the slur is
// anchored in the air beside one.
func (e *engraver) stemTip(p *placed, up bool) float64 {
	base := e.y + stepY(float64(p.hi))
	if !up {
		base = e.y + stepY(float64(p.lo))
	}
	return e.stemEnd(base, up)
}

func (e *engraver) drawSingleStem(p *placed) {
	if p.value <= model.Whole {
		// No stem. A tremolo on one still has to go somewhere, and over the
		// notehead is where it goes.
		e.drawTremolo(p, 0, 0, 0, 0)
		return
	}
	up := e.stemUp(p)
	head := e.headW(p.value)
	th := e.stemTh()

	loY := e.y + stepY(float64(p.lo))
	hiY := e.y + stepY(float64(p.hi))
	if p.split {
		// Where its outer heads are drawn, on the staves they are on.
		hiY, loY = e.splitEnds(p)
	}

	sx := p.x + head - th/2
	y1, y2 := loY, e.stemTip(p, up)
	if !up {
		sx = p.x + th/2
		y1 = hiY
	}
	// Which notehead the slashes have to clear: the far one.
	//
	// A stem grows out of the nearest notehead of the chord and runs past
	// the rest of them, so for a stem up it is the topmost head that stands
	// between the slashes and the room above. Measured from the one the
	// stem starts at, a chord a fifth wide put its slashes a space and a
	// bit above the bottom note — which is on top of the top note. The
	// cellos of Beethoven's ninth are octave chords throughout.
	clear := hiY
	if !up {
		clear = loY
	}
	// Before the stem is drawn and before the flag is hung on the end of
	// it, because both go where the end goes.
	flag := smufl.FlagGlyph(p.value, up)
	if up && flag != "" {
		y2 = e.roomForFlag(p, flag, y2)
	}
	fromEnd := e.tremoloClear(flag, up, 0)
	y2 = e.roomForTremolo(p, clear, y2, up, fromEnd)
	e.lay.Lines = append(e.lay.Lines, Line{X1: sx, Y1: y1, X2: sx, Y2: y2, Thickness: th})

	if g := flag; g != "" {
		e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
			Name: g, X: sx, Y: y2, Size: e.glyphSize(),
		})
	}
	e.drawTremolo(p, sx, clear, y2, fromEnd)
}

// tremoloClear is how far a stem's slashes are kept from its end.
//
// A bare stem's end is a point, and tremoloFromEnd keeps them off it. A
// flag is not: it hangs from the end three spaces and more down the stem,
// and the slashes, measured from the tip, were drawn into its curl — the
// eighth of F, A, B and C in the test suite's chord tremolos had its three
// strokes through its flag. A beamed stem has its beams stacked inwards
// from the end, beams deep of them.
func (e *engraver) tremoloClear(flag string, up bool, beams float64) float64 {
	clear := tremoloFromEnd + beams
	if flag == "" {
		return clear
	}
	box, ok := e.font.BBox(flag)
	if !ok {
		return clear
	}
	reach := box.Top // a stem down: the flag rises from the end
	if up {
		reach = -box.Bottom // a stem up: it hangs from it
	}
	return math.Max(clear, reach*e.sc()+tremoloFlagGap)
}

// tremoloFlagGap is the air between a flag's curl and the slashes above or
// below it, in staff spaces.
const tremoloFlagGap = 0.35

// drawWholeNoteTremolos draws the pairs that have no stems.
//
// Two whole notes alternating: the beams go in the space between the two
// heads, level with the music and centred on it, because there is nowhere
// else for them and nothing to hang them from.
func (e *engraver) drawWholeNoteTremolos(items []*placed) {
	d := e.opt.Defaults
	for i := 0; i+1 < len(items); i++ {
		a, b := items[i], items[i+1]
		ma, mb := a.marks(), b.marks()
		if ma == nil || mb == nil || !ma.Tremolo.Paired() || !mb.Tremolo.Paired() {
			continue
		}
		if !ma.Tremolo.Start || !mb.Tremolo.Stop {
			continue
		}
		if a.value > model.Whole && b.value > model.Whole {
			continue // it has stems, and was drawn with them
		}
		levels := ma.Tremolo.Beams()
		if levels < 1 {
			continue
		}
		// Between the heads, with a little air at each end so the beams do
		// not grow out of the noteheads — and out of the dots of the first,
		// where it has them. Measured from the head alone, the strokes of a
		// pair of dotted whole notes ran into the dots: a 12/8 bar shaken
		// between a chord and a note is exactly that, and its strokes
		// covered the dot of the bass note under them.
		x0 := a.x + e.noteheadWidth(a.value)
		if a.dots > 0 {
			x0 += e.dotGap(false) + float64(a.dots)*e.drawnDotStep()
		}
		x0 += 0.5
		// And short of the second note's accidental, which stands in front
		// of its head: measured to the head, the strokes were drawn
		// straight through the flat of a D flat shaken against a chord.
		var bel model.Element = b.chord
		if b.note != nil {
			bel = b.note
		}
		x1 := b.x - e.accidentalLead(b.clef, bel) - 0.5
		if x1-x0 < 1 {
			continue // nothing readable would fit
		}
		// Leaning from the one note towards the other, the way a beam
		// follows its notes: level, it says nothing about where the hand
		// goes, and the movement between the two is the whole of the
		// mark. From the middle of each — a chord is shaken as a whole —
		// and held back the way a beam's slant is, so a wide leap tilts
		// it and does not stand it on end.
		ya := e.y + stepY(float64(a.lo+a.hi)/2)
		yb := e.y + stepY(float64(b.lo+b.hi)/2)
		mid := (ya + yb) / 2
		// No steeper than a beam is let be: a third of its length.
		most := math.Min(tremoloPairSlant, (x1-x0)/3)
		rise := math.Max(-most, math.Min(most, yb-ya))
		y0, y1 := mid-rise/2, mid+rise/2
		top, bottom := math.Inf(1), math.Inf(-1)
		for level := 1; level <= levels; level++ {
			// Centred on that line: the stack grows evenly either side
			// rather than hanging off it.
			off := (float64(level) - float64(levels+1)/2) *
				(d.BeamThickness + d.BeamSpacing)
			e.beamQuad(x0, y0+off, x1, y1+off, d.BeamThickness, 1)
			top = math.Min(top, math.Min(y0, y1)+off)
			bottom = math.Max(bottom, math.Max(y0, y1)+off+d.BeamThickness)
		}
		e.markTremolo([]*placed{a, b}, ma.Tremolo, x0, top, x1-x0, bottom-top)
		i++
	}
}

// How the slashes of a tremolo are drawn.
const (
	// How far from the notehead the slashes start, along the stem. Drawn
	// against the head they read as part of it.
	tremoloFromHead = 1.1
	// And how far they are kept from the end of the stem, so they do not
	// run into a flag or a beam.
	tremoloFromEnd = 0.9

	// A two-note tremolo's beams run between the two stems rather than
	// across them, and are kept off both: air at each end, and more air
	// between the innermost beam and the noteheads.
	//
	// Drawn stem to stem and stacked down to the heads, the pair reads as
	// one beamed group whose beams happen to be doubled — which is what
	// bar 23 of the Presto looked like, where what a pianist has to see at
	// a glance is that those two half notes are an alternation and not a
	// pair of beamed notes. Standing clear of both stems is what says the
	// beams belong to neither note but to the movement between them.
	tremoloPairGap = 0.45
	// Never more than this share of the gap between the stems, so a close
	// pair keeps a beam long enough to read as one.
	tremoloPairShare = 0.2
	// How far the strokes between two stemless notes may fall or rise
	// from one end to the other, in spaces: enough to say which way the
	// hand goes.
	tremoloPairSlant = 1.25
	// The room the strokes between two stemless notes are given, past the
	// first one's head: the strokes and the air either side of them, and
	// the second note's accidental.
	tremoloPairRoom = 4.5
)

// tremoloPairOpens says a column opens a two-note tremolo between stemless
// notes, which draws its strokes in the gap after it.
// tieOpens says whether a note or a notehead in this column is tied to the
// one after it, and how many dots the most dotted of those carries: the
// tie runs past them.
func tieOpens(elems []voiced) (dots int, ok bool) {
	for _, v := range elems {
		tied := false
		switch x := v.el.(type) {
		case *model.Note:
			tied = x.Marks.TieStart
		case *model.Chord:
			tied = x.Marks.TieStart
			for _, n := range x.Notes {
				tied = tied || n.TieStart
			}
		}
		if !tied {
			continue
		}
		ok = true
		if _, d, written := v.el.Duration().Written(); written && d > dots {
			dots = d
		}
	}
	return dots, ok
}

func tremoloPairOpens(elems []voiced) bool {
	for _, v := range elems {
		var m *model.Marks
		var dur model.Duration
		switch x := v.el.(type) {
		case *model.Note:
			m, dur = &x.Marks, x.Dur
		case *model.Chord:
			m, dur = &x.Marks, x.Dur
		default:
			continue
		}
		if m.Tremolo == nil || !m.Tremolo.Paired() || !m.Tremolo.Start {
			continue
		}
		// By the head it shows, which for one end of a pair is twice the
		// time it takes: two whole notes shaken through a bar of four each
		// take a half of it.
		if val, _, ok := m.WrittenDuration(dur).Written(); ok && val <= model.Whole {
			return true
		}
	}
	return false
}

// roomForTremolo lengthens a stem until the slashes on it have somewhere to
// go.
//
// They sit along the stem, clear of the notehead at one end and of the flag
// or beam at the other, and a stem of the ordinary length leaves about a
// space and a half between those two. Three strokes are nearly two spaces
// tall. So they were pushed up against the notehead and read as part of it
// rather than as a mark on the stem — which is what the cellos of
// Beethoven's ninth look like for most of the first movement, since every
// one of their notes carries a measured tremolo.
//
// Lengthening the stem is what every engraver does about it: Gould gives
// the rule in Behind Bars and LilyPond does the same in stem-tremolo.cc.
// Only ever lengthens, so a stem that already reaches the middle line of
// the staff keeps whatever it had.
//
// fromEnd is how far the slashes have to stay from the end of the stem: the
// flag's reach where it carries one, the stack of beams on a beamed stem.
// See tremoloClear.
func (e *engraver) roomForTremolo(p *placed, head, end float64, up bool, fromEnd float64) float64 {
	m := p.marks()
	if m == nil || m.Tremolo == nil || m.Tremolo.Paired() {
		return end
	}
	want := tremoloFromHead + e.tremoloRun(m.Tremolo) + fromEnd
	if up {
		if to := head - want; to < end {
			return to
		}
		return end
	}
	if to := head + want; to > end {
		return to
	}
	return end
}

// tremoloNear is the notehead of a beamed element nearest its beam, where
// it carries slashes of its own.
func (e *engraver) tremoloNear(p *placed, up bool) (float64, bool) {
	m := p.marks()
	if m == nil || m.Tremolo == nil || m.Tremolo.Paired() {
		return 0, false
	}
	if up {
		return e.y + p.crossDY + stepY(float64(p.hi)), true
	}
	return e.y + p.crossDY + stepY(float64(p.lo)), true
}

// beamStack is how deep the beams over a note reach in from the line they
// are laid on: the first beam's thickness and every one after it with its
// gap.
func (e *engraver) beamStack(p *placed) float64 {
	n := p.flags()
	if n < 1 {
		return 0
	}
	return e.beamTh() + float64(n-1)*(e.beamTh()+e.beamGap())
}

// tremoloRun is how much of the stem a run of slashes takes up, in staff
// spaces: the height of the glyph that is drawn.
//
// From the font, not reckoned. Reckoned at half a space a stroke and a
// little over, four strokes came to 2.35 spaces where Bravura's are 2.98 —
// slanted strokes stand taller than their spacing — so the stem was
// lengthened too little and the run was drawn down onto the notehead.
func (e *engraver) tremoloRun(t *model.Tremolo) float64 {
	if box, ok := e.font.BBox(tremoloGlyph(t)); ok && box.Top > box.Bottom {
		return (box.Top - box.Bottom) * e.sc()
	}
	n := t.Beams()
	if n < 1 {
		n = 1
	}
	return 0.75 * float64(n)
}

// drawTremolo draws the slashes that stand for a repeated note.
//
// They sit on the stem, between the notehead and whatever is at the other
// end of it, and they are one glyph rather than a drawn stack: the font
// carries tremolo1 to tremolo5 with the slant, the thickness and the spacing
// already decided, and a hand-drawn set of parallelograms would be a second
// opinion about all three.
//
// A note with no stem to put them on — a whole note — has them centred over
// the notehead instead, which is where every published score puts them.
func (e *engraver) drawTremolo(p *placed, sx, headY, endY, fromEnd float64) {
	m := p.marks()
	if m == nil || m.Tremolo == nil || m.Tremolo.Paired() {
		return // a two-note tremolo is drawn between the stems, not through one
	}
	name := tremoloGlyph(m.Tremolo)
	if name == "" {
		return
	}
	if p.value <= model.Whole {
		// No stem: over the notehead, clear of it.
		e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
			Name: name, X: p.x + e.noteheadWidth(p.value)/2,
			Y: e.y + stepY(float64(p.hi)) - 2.2,
		})
		return
	}

	// Along the stem, kept off both ends. A short stem gets them in the
	// middle, which is the best that can be done with the room there is.
	lo, hi := headY, endY
	if lo > hi {
		lo, hi = hi, lo
	}
	//
	// Measured to the edges of the run and not to its middle, which is
	// where the glyph is placed: kept off the flag by its middle, the
	// lower half of three strokes still went into the curl.
	half := e.tremoloRun(m.Tremolo) / 2
	y := (lo + hi) / 2
	if headY < endY { // stem down: the head is at the top
		if to := headY + tremoloFromHead + half; y < to {
			y = to
		}
		if to := endY - fromEnd - half; y > to {
			y = to
		}
	} else {
		if to := headY - tremoloFromHead - half; y > to {
			y = to
		}
		if to := endY + fromEnd + half; y < to {
			y = to
		}
	}
	// Drawn from the stem itself, not from half a glyph's width to the left
	// of it: the tremolo glyphs are registered on their own centre, so that
	// is where the stem goes through them. Taking half the advance off — the
	// way a glyph with its origin at its left edge would need — hung the
	// slashes off the side of the stem instead of across it.
	e.lay.Glyphs = append(e.lay.Glyphs, Glyph{Name: name, X: sx, Y: y})
}

// tremoloGlyph names the mark: the slashes, or the z of a buzz roll.
func tremoloGlyph(t *model.Tremolo) string {
	if t == nil {
		return ""
	}
	if t.Buzz {
		return "buzzRoll"
	}
	return "tremolo" + strconv.Itoa(t.Beams())
}

// drawBeamGroup draws the stems of a beamed run and the beams across them.
func (e *engraver) drawBeamGroup(all []*placed) {
	// The stems are the notes', and so is the line the beam is laid along:
	// a rest under the beam has no stem to end on it. The beam is set by
	// the notes, as it would be without the rests, and then carried over
	// them. See restInk.
	g := sounded(all)
	if len(g) == 0 {
		return
	}
	// One direction serves the whole group, and it was decided in the one
	// place that decides it — setStemDirections — so that what is drawn
	// here and what the slurs and dots were placed against cannot come
	// apart. This used to ask beamGroupUp again instead of reading the
	// answer. That gave the same result for as long as there was only ever
	// one rule; once a staff could carry two voices there were two, and the
	// beam went one way while the stems went the other. The stems came out
	// drawn from a notehead to a beam that was not there, which on the page
	// looks like a chord with no stem at all.
	up := e.stemUp(g[0])

	type end struct {
		x, y float64
		p    *placed
	}
	// How many beams the group carries, which the stems have to be long
	// enough for.
	//
	// Beams stack inwards, towards the noteheads, so a third and a fourth
	// crowd the very notes they belong to: a run of 32nds came out with its
	// lowest beam sitting on the noteheads. The stems grow by the height of
	// the stack past two, which is about the staff space the handbooks say
	// to add.
	deepest := 0
	for _, p := range g {
		if f := p.flags(); f > deepest {
			deepest = f
		}
	}
	extra := 0.0
	if deepest > 2 {
		extra = float64(deepest-2) * (e.beamTh() + e.beamGap())
	}

	// A group written across two staves: the beam goes between them and
	// every stem reaches it, each from its own side.
	//
	// Which way a stem points is then not a decision at all — it is
	// wherever the beam is from the notehead — so the one direction that
	// serves an ordinary group does not serve this one.
	betweenY, crossed := e.crossBeamY(g)
	if crossed {
		// Stems and beams in the gap between the staves, which is where
		// they are meant to be. See gapOutline.
	}
	// And where along it each stem meets it: slanted with the figure where
	// nothing is in the way. See crossBeamLine.
	var crossYs []float64
	if crossed {
		from := e.marked()
		defer e.noteCrossInk(from, model.OnOwnStaff)
		stack := e.beamTh() + float64(max(deepest-1, 0))*(e.beamTh()+e.beamGap())
		e.noteCrossRoom(g, stack)
		crossYs = e.crossBeamLine(g, betweenY, stack)
	}

	ends := make([]end, 0, len(g))
	for i, p := range g {
		head := e.headW(p.value)
		if crossed {
			// Down from a note above the beam and up from one below it,
			// and through it for a chord split between the staves.
			stemUp := p.split || e.y+p.crossDY+stepY(float64(p.lo)) > crossYs[i]
			sx := p.x + e.stemTh()/2
			if stemUp {
				sx = p.x + head - e.stemTh()/2
			}
			ends = append(ends, end{x: sx, y: crossYs[i], p: p})
			continue
		}
		sx := p.x + head - e.stemTh()/2
		if !up {
			sx = p.x + e.stemTh()/2
		}
		// Past the middle line the stem already reaches, rather than
		// instead of it: stemEnd lengthens a stem to touch that line and
		// this lengthens it again for the beams beyond the second.
		y := e.stemTip(p, up)
		if up {
			y -= extra
		} else {
			y += extra
		}
		// Room for slashes between the chord and the beams, which the
		// line is then laid through. Left at the ordinary length, the
		// strokes had nowhere to go but across the noteheads.
		if near, ok := e.tremoloNear(p, up); ok {
			y = e.roomForTremolo(p, near, y, up, e.tremoloClear("", up, e.beamStack(p)))
		}
		ends = append(ends, end{x: sx, y: y, p: p})
	}

	// The beam is a straight line through the outermost stem ends, with its
	// slope held back so that a wide leap does not tilt it absurdly.
	x0, x1 := ends[0].x, ends[len(ends)-1].x
	y0, y1 := ends[0].y, ends[len(ends)-1].y
	// A crossed group's line is already set, slant and all: the caps here
	// read steps, and steps on two staves under two clefs say nothing
	// about how far apart the notes are drawn.
	if x1 != x0 && !crossed {
		maxSlope := 0.3
		slope := (y1 - y0) / (x1 - x0)
		if slope > maxSlope {
			slope = maxSlope
		}
		if slope < -maxSlope {
			slope = -maxSlope
		}
		y1 = y0 + slope*(x1-x0)
		// And then held to what the interval between the two ends allows.
		//
		// The slope cap alone bounds how steep a beam is and not how far it
		// falls, which on a wide group is not a bound at all: a run across
		// a bar of the Altes came out slanting 3.8 staff spaces, where the
		// books say half a space to two and very seldom more. See
		// beamSlantFor, which is the table they give.
		if most := e.beamSlantFor(g, up) * e.opt.Spacings.BeamSlant; math.Abs(y1-y0) > most {
			if y1 > y0 {
				y1 = y0 + most
			} else {
				y1 = y0 - most
			}
		}
		// And level where the notes do not go one way. A beam shows where
		// a figure is heading, and a figure that turns back on itself is
		// heading nowhere: slanted from its first note to its last, the
		// beam over C c C c climbs as though the figure did.
		if beamTurnsBack(g, up) {
			y1 = y0
		}
	}
	beamY := func(x float64) float64 {
		if x1 == x0 {
			return y0
		}
		return y0 + (y1-y0)*(x-x0)/(x1-x0)
	}

	// Every stem has to reach the beam, so the line is pushed out to clear the
	// furthest notehead rather than cutting through it.
	//
	// Not for a beam between two staves: it is already clear of both of
	// them by being in the gap, and "out" has no meaning when there are
	// noteheads on each side of it. Pushed, it would run into one staff
	// to get away from the other.
	shift := 0.0
	for _, en := range ends {
		if crossed {
			break
		}
		want := beamY(en.x)
		if up && want > en.y-0 {
			if delta := want - en.y; delta > shift {
				shift = delta
			}
		}
		if !up && want < en.y {
			if delta := en.y - want; delta > shift {
				shift = delta
			}
		}
	}
	// Where each of the group stands under the beam: a note at its stem,
	// and a rest at the stem it is given. See restStemX.
	at := make([]float64, len(all))
	for i, k := 0, 0; i < len(all); i++ {
		if all[i].rest != nil {
			at[i] = e.restStemX(all[i], up)
			continue
		}
		at[i] = ends[k].x
		k++
	}
	strokes := e.beamStrokes(all, at)

	// And clear of the rests under it, which stay where rests are written:
	// it is the stems that are made longer, not the rest that is moved.
	// Clear by every stroke that passes over the rest, which stack in
	// towards it — the stub on the sixteenth beside an eighth rest reaches
	// over the rest too — and by the least there may be of the rest's own
	// stem. See drawRestStem.
	for i, r := range all {
		if crossed || r.rest == nil || (r.hidden() && !e.opt.ShowHidden) {
			continue
		}
		left, right, top, bottom := e.restInk(r)
		clear := func(x, room float64) {
			need := beamY(x) + room - top
			if !up {
				need = bottom - (beamY(x) - room)
			}
			if need > shift {
				shift = need
			}
		}
		clear(at[i], e.restStack(all, i)+(restStemLeast+restStemGap)*e.sc())
		for _, st := range strokes {
			if st.x1 <= left || st.x0 >= right {
				continue
			}
			room := float64(st.level-1)*(e.beamTh()+e.beamGap()) + restStrokeGap*e.sc()
			clear(math.Max(left, st.x0), room)
			clear(math.Min(right, st.x1), room)
		}
	}
	// A two-note tremolo stacks its beams inwards from the line, towards
	// the noteheads, so the line is pushed further out to leave room for
	// them. Without this a pair of half notes a third apart has three
	// beams drawn through its own noteheads.
	if tr := pairTremolo(g); tr != nil {
		stack := float64(tr.Beams()) * (e.beamTh() + e.beamGap())
		if room := stack - e.beamTh() + tremoloPairGap; room > 0 {
			shift += room
		}
	}
	if up {
		y0 -= shift
		y1 -= shift
	} else {
		y0 += shift
		y1 += shift
	}

	// Where the beam ended up, for the figure a tuplet writes over it.
	// Only here is it known: the line is drawn through the outermost stem
	// ends and then pushed out to clear the furthest notehead, which on a
	// wide run is a long way from where a stem's length would put it.
	if e.beamed == nil {
		e.beamed = map[*placed]beamRun{}
	}
	e.beamed[all[0]] = beamRun{x0: x0, y0: y0, x1: x1, y1: y1, up: up}

	// Stems, now that the beam line is fixed.
	//
	// A stem runs the whole height of its chord: it starts at the notehead
	// furthest from the beam and finishes on it, passing the rest on the
	// way. The end nearest the beam is what decides how long the stem is —
	// that is the one ends[] measured from — but it is the far one the line
	// has to start at. Taking the near one at both ends drew a stem that
	// began at the top of the chord and went up, leaving every note beneath
	// it hanging in the air with nothing joining it to anything: a chord
	// that looks unstemmed, which is what the opening of the Altes does with
	// its C-E flat-C triplets.
	for _, en := range ends {
		// On its own staff, which for a note written across is the one
		// next door — and the stem runs from the far side of the chord,
		// which is the side away from the beam and so depends on which
		// side of the beam the note is.
		staffY := e.y + en.p.crossDY
		base := staffY + stepY(float64(en.p.lo))
		if (crossed && staffY+stepY(float64(en.p.lo)) < beamY(en.x)) || (!crossed && !up) {
			base = staffY + stepY(float64(en.p.hi))
		}
		tip := beamY(en.x)
		if en.p.split {
			// From the head furthest from the beam, where it is drawn
			// and not the step nearest it; and between the staves, from
			// the lowest head to the highest, the beam crossing it.
			top, bottom := e.splitEnds(en.p)
			switch {
			case crossed:
				base, tip = bottom, math.Min(top, tip)
			case up:
				base = bottom
			default:
				base = top
			}
		}
		e.lay.Lines = append(e.lay.Lines, Line{
			X1: en.x, Y1: base, X2: en.x, Y2: tip, Thickness: e.stemTh(),
		})
		// A beamed note can carry a tremolo too, and then the slashes go
		// between the beams and the notehead nearest them — not the one
		// the stem starts from, which on a chord is at the far side of
		// it and put the slashes across every head between.
		if near, ok := e.tremoloNear(en.p, up); ok && !crossed {
			e.drawTremolo(en.p, en.x, near, beamY(en.x), e.tremoloClear("", up, e.beamStack(en.p)))
		} else {
			e.drawTremolo(en.p, en.x, base, beamY(en.x), tremoloFromEnd)
		}
	}

	// The rests' own stems, from the beam to each. See drawRestStem.
	for i, r := range all {
		if r.rest != nil && !crossed {
			e.drawRestStem(r, at[i], beamY(at[i]), up)
		}
	}

	// And the beams. See beamStrokes.
	maxFlags := 0
	for _, p := range g {
		if f := p.flags(); f > maxFlags {
			maxFlags = f
		}
	}
	dir := 1.0
	if up {
		dir = -1
	}
	for _, st := range strokes {
		offset := float64(st.level-1) * (e.beamTh() + e.beamGap()) * -dir
		e.beamQuad(st.x0, beamY(st.x0)+offset, st.x1, beamY(st.x1)+offset, e.beamTh(), dir)
	}

	// And the tremolo's own beams, continuing the stack inwards: they are
	// the beams the written-out notes would have carried, drawn once
	// between the two the player alternates between.
	if tr := pairTremolo(g); tr != nil {
		x0, x1 := ends[0].x, ends[len(ends)-1].x
		if inset := math.Min(tremoloPairGap, (x1-x0)*tremoloPairShare); inset > 0 {
			x0, x1 = x0+inset, x1-inset
		}
		top, bottom := math.Inf(1), math.Inf(-1)
		for level := maxFlags + 1; level <= maxFlags+tr.Beams(); level++ {
			offset := float64(level-1) * (e.beamTh() + e.beamGap()) * -dir
			y0, y1 := beamY(x0)+offset, beamY(x1)+offset
			e.beamQuad(x0, y0, x1, y1, e.beamTh(), dir)
			top = math.Min(top, math.Min(y0, y1)+math.Min(0, dir*e.beamTh()))
			bottom = math.Max(bottom, math.Max(y0, y1)+math.Max(0, dir*e.beamTh()))
		}
		e.markTremolo(g, tr, x0, top, x1-x0, bottom-top)
	}
}

// beamStroke is one stroke of a group's beams: which level it is, counting
// from the one the stems end on, and where it runs from and to.
type beamStroke struct {
	level  int
	x0, x1 float64
}

// beamStrokes is the beams of a group, given where each of it stands under
// them.
//
// One line per flag the notes would otherwise carry. A level that only some
// notes reach is drawn over the runs that do, with a stub where a run is a
// single note.
//
// A rest under the beam counts as the note it stands in for: a sixteenth
// rest between two sixteenths has both beams over it, an eighth rest only
// the first. It has a stem of its own to say so, and a beam that begins or
// ends on a rest begins or ends on that. See drawRestStem.
func (e *engraver) beamStrokes(g []*placed, at []float64) []beamStroke {
	maxFlags := 0
	for _, p := range g {
		if f := p.flags(); f > maxFlags && p.rest == nil {
			maxFlags = f
		}
	}
	var out []beamStroke
	for level := 1; level <= maxFlags; level++ {
		i := 0
		for i < len(g) {
			if g[i].flags() < level {
				i++
				continue
			}
			j := i
			for j+1 < len(g) && g[j+1].flags() >= level {
				j++
			}
			// Rests and nothing else: there is no stem for it to join.
			if len(sounded(g[i:j+1])) == 0 {
				i = j + 1
				continue
			}
			// Out to the far edges of the stems at its ends, not to their
			// middles. A beam is laid along the stem ends and the stems are
			// a line thick, so stopped at their middles each end stem stood
			// half its width proud of the beam: a notch at the corner of
			// every beam, reported as an ugly shift between beam and stem.
			half := e.stemTh() / 2
			bx0, bx1 := at[i]-half, at[j]+half
			if i == j {
				// A lone note at this level gets a stub, pointing back toward
				// the group it belongs to.
				//
				// As long as a notehead is wide, which is what the handbooks
				// give: it was a flat one space, which is a little short of a
				// notehead and read as a clipped beam rather than a
				// deliberate fractional one.
				// Measured from the stem's far edge, where the stub now
				// starts, so that it is still a notehead long.
				stub := e.headW(g[i].value)
				if i > 0 {
					bx0 = bx1 - stub
				} else {
					bx1 = bx0 + stub
				}
			}
			out = append(out, beamStroke{level: level, x0: bx0, x1: bx1})
			i = j + 1
		}
	}
	return out
}

/*
 * A beam over a rest.
 *
 * Written where a silence falls inside a figure that is still one figure:
 * the sixteenth rest in a syncopated beat, the rest a group of three opens
 * or closes on. The beam says the beat is whole; broken at the rest, the
 * beat reads as two fragments and has to be counted.
 *
 * The rest is drawn as it is anywhere and the beam passes over it, with a
 * stem of its own let down from the beam towards the rest: it is aimed at
 * the end of the rest's slanted stroke, the top of it under a beam and the
 * foot of it over one, and stops a little short, since a rest has no head
 * for a stem to end on. That is what shows which strokes of the beam the
 * rest is counted under, and a beam that begins or ends on a rest begins or
 * ends on that stem. Nothing else
 * about the group changes: the notes' stems, the way they point and the
 * slant of the beam are the notes' alone.
 */

const (
	// restStemLeast is the shortest a rest's stem is drawn, in from the
	// beams over it, in staff spaces: the beam is moved out rather than
	// leave less.
	restStemLeast = 0.5
	// restStemGap is the air between the end of that stem and the rest.
	restStemGap = 0.25
	// restStrokeGap is the air between a rest and a stroke of the beam
	// that passes over it without being its own: the stub on a sixteenth
	// beside an eighth rest.
	restStrokeGap = 0.25
	// restFoot is how far in from the left of a rest the foot of its
	// stroke is, which is the same for all of them: each shorter rest adds
	// a hook to the top of the stroke and leaves the foot where it was.
	restFoot = 0.45
)

// restStack is how deep the beams over the i'th of a group, a rest, reach
// in from the line they are laid on.
func (e *engraver) restStack(g []*placed, i int) float64 {
	return float64(beamsOver(g, i)-1) * (e.beamTh() + e.beamGap())
}

// restStemX is where a rest's stem stands under or over a beam: at the end
// of its stroke nearest the beam. The stroke leans to the right, so that is
// its top at the right of the rest and its foot towards the left.
func (e *engraver) restStemX(p *placed, up bool) float64 {
	left, right, _, _ := e.restInk(p)
	if up {
		return right - e.stemTh()/2
	}
	return math.Min(left+restFoot*e.sc(), right-e.stemTh()/2)
}

// drawRestStem draws the stem of a rest under a beam: from the beam, at x
// where the beam is at y, to just short of the rest.
func (e *engraver) drawRestStem(r *placed, x, y float64, up bool) {
	if r.hidden() && !e.opt.ShowHidden {
		return
	}
	_, _, top, bottom := e.restInk(r)
	tip := top - restStemGap*e.sc()
	if !up {
		tip = bottom + restStemGap*e.sc()
	}
	e.lay.Lines = append(e.lay.Lines, Line{
		X1: x, Y1: y, X2: x, Y2: tip, Thickness: e.stemTh(),
	})
}

// restInk is where a rest's glyph is on the page: its left and right edges,
// its top and its bottom.
func (e *engraver) restInk(p *placed) (left, right, top, bottom float64) {
	name := smufl.RestGlyph(p.value)
	y := e.y + stepY(restBaseStep(p)+float64(p.restShift+p.rest.Lift))
	left, right = p.x, p.x+e.adv(name)
	top, bottom = y, y
	if box, ok := e.font.BBox(name); ok {
		top, bottom = y-box.Top*e.sc(), y-box.Bottom*e.sc()
	}
	return left, right, top, bottom
}

// beamsOver is how many beams are drawn over the i'th of a group: every
// level it reaches that some note beside it reaches too.
func beamsOver(g []*placed, i int) int {
	for level := g[i].flags(); level > 1; level-- {
		a, b := i, i
		for a > 0 && g[a-1].flags() >= level {
			a--
		}
		for b+1 < len(g) && g[b+1].flags() >= level {
			b++
		}
		if len(sounded(g[a:b+1])) > 0 {
			return level
		}
	}
	return 1
}

/*
 * How far a beam may fall across its group.
 *
 * Plate engravers set this from the interval between the notes at the two
 * ends, not from the geometry: a beam that followed the notes exactly would
 * stand on end over a wide leap and lie flat over a narrow one spread across
 * a bar. The table below is the one printed in the notation handbooks —
 * roughly half a space for a second, one for a third, up to two for an
 * octave or more — and it is a ceiling rather than a target, because the
 * same books say the slant decreases as the notes are given more room.
 *
 * So this only ever reduces a slant. A group whose stems already sit nearly
 * level is left alone; one that was about to fall four staff spaces is held
 * to what its interval allows.
 */

// beamTurnsBack says whether a group is one a beam lies level over: a
// figure whose inner notes do not lie along the way from its first note to
// its last.
//
// Three cases, which are the ones the handbooks draw and the test LilyPond
// applies: notes inside the group lie outside its two ends on both sides;
// every inner note is nearer the beam than both ends; or the figure steps
// against its own direction at a note that is as near the beam as the
// nearer end — which is the alternating figure, C c C c, where the first
// and last notes differ and the figure still goes nowhere.
//
// By the note at the beam's side of each chord, as the slant is.
func beamTurnsBack(g []*placed, up bool) bool {
	if len(g) < 3 {
		return false
	}
	dir := 1
	if !up {
		dir = -1
	}
	at := make([]int, len(g))
	for i, p := range g {
		if up {
			at[i] = p.hi
		} else {
			at[i] = p.lo
		}
	}
	first, last := at[0], at[len(at)-1]
	lo, hi := min(first, last), max(first, last)
	above, below := false, false
	for _, v := range at[1 : len(at)-1] {
		above = above || v > hi
		below = below || v < lo
	}
	if above && below {
		return true
	}
	sign := func(n int) int {
		switch {
		case n > 0:
			return 1
		case n < 0:
			return -1
		}
		return 0
	}
	nearest := max(dir*first, dir*last)
	way := sign(last - first)
	for i := 2; i+1 < len(at); i++ {
		if sign(at[i]-at[i-1]) != way && (dir*at[i] >= nearest || dir*at[i-1] >= nearest) {
			return true
		}
	}
	for _, v := range at[1 : len(at)-1] {
		if dir*v <= nearest {
			return false
		}
	}
	return true
}

// beamSlantFor is the most a beam may fall across this group, in staff
// spaces.
func (e *engraver) beamSlantFor(g []*placed, up bool) float64 {
	if len(g) < 2 {
		return 0
	}
	// The note at each end that the beam is drawn from: the top one of a
	// chord for a beam above, the bottom one for a beam below. A chord's
	// other notes do not decide where the beam goes.
	side := func(p *placed) int {
		if up {
			return p.hi
		}
		return p.lo
	}
	first, last := side(g[0]), side(g[len(g)-1])

	// Notes out on ledger lines slant half a space, whatever the interval:
	// the stems there are long and a steep beam over them reads as a wedge.
	for _, p := range g {
		if p.lo < 0 || p.hi > 8 {
			return 0.5
		}
	}

	// Diatonic steps between the two ends, which is the interval: one step
	// is a second, two a third, seven an octave.
	d := last - first
	if d < 0 {
		d = -d
	}
	switch {
	case d == 0:
		// The same pitch at both ends is a horizontal beam, which every
		// book states outright.
		return 0
	case d == 1: // a second
		return 0.5
	case d == 2: // a third
		return 1
	case d <= 6: // a fourth through a seventh
		return 1.5
	default: // an octave or more
		return 2
	}
}

// markTremolo records where a two-note tremolo's beams ended up, so that the
// mark can be clicked and shown as picked up. It is the only thing on the
// page that stands for it.
func (e *engraver) markTremolo(g []*placed, tr *model.Tremolo, x, y, w, h float64) {
	e.lay.Tremolos = append(e.lay.Tremolos, TremoloPos{
		Part: e.partIndex, Measure: e.barIndex,
		From: g[0].index, To: g[len(g)-1].index,
		X: x, Y: y, Width: w, Height: h, Beams: tr.Beams(),
	})
}

// tremoloPairs finds the two-note tremolos in a bar: a note marked as the
// start with its partner written next to it.
//
// Anything else — a start with nothing after it, a stop beginning a bar — is
// half a mark. It is left alone rather than guessed at, and then nothing is
// drawn between stems that were never a pair.
func tremoloPairs(items []*placed) [][]*placed {
	var out [][]*placed
	for i := 0; i+1 < len(items); i++ {
		a, b := items[i], items[i+1]
		ma, mb := a.marks(), b.marks()
		if ma == nil || mb == nil {
			continue
		}
		if !ma.Tremolo.Paired() || !mb.Tremolo.Paired() ||
			!ma.Tremolo.Start || !mb.Tremolo.Stop {
			continue
		}
		if a.value <= model.Whole || b.value <= model.Whole {
			// A whole note has no stem for a beam to arrive at. That pair
			// is drawn between the noteheads instead, and making a group
			// of it here would give both of them stems they do not have.
			continue
		}
		out = append(out, []*placed{a, b})
		i++
	}
	return out
}

// pairTremolo is the mark a group carries where it is a two-note tremolo,
// and nil where it is an ordinary beam group.
func pairTremolo(g []*placed) *model.Tremolo {
	if len(g) != 2 {
		return nil
	}
	m := g[0].marks()
	if m == nil || !m.Tremolo.Paired() || !m.Tremolo.Start {
		return nil
	}
	return m.Tremolo
}

// beamQuad draws a beam as a filled parallelogram, which is what gives it an
// even thickness along a slope.
func (e *engraver) beamQuad(x0, y0, x1, y1, thickness, dir float64) {
	// Vertical ends, flush with the stems. This was a thick stroked line,
	// on the grounds that the difference did not show at these sizes — and
	// it does: a line's caps are square to the line, so a beam sloping by a
	// third of a space per space came out with a point at each end hanging
	// past the outer stem. dir says which side of the join the beam's body
	// lies on, so the near edge runs exactly where the stems stop.
	e.lay.Quads = append(e.lay.Quads, Quad{
		X: [4]float64{x0, x1, x1, x0},
		Y: [4]float64{y0, y1, y1 + dir*thickness, y0 + dir*thickness},
	})
}

// ledgerRun is one ledger line as it was drawn: where it ended up in the
// layout, and the notehead it carries, which it can never be shorter than.
type ledgerRun struct {
	line         int
	y            float64
	headL, headR float64
}

// ledgerGap is the air left between the ledger lines of neighbouring notes.
//
// A ledger line runs four tenths of a space past the notehead at each end,
// and two notes may be set as close as two spaces apart — which leaves two
// hundredths of a space between one line and the next. That is nothing at
// reading size, so a run of notes above the staff came out with an unbroken
// rule through the whole of it and read as a staff line that is not there.
//
// Three tenths is about twice the thickness of the line, which is what makes
// it read as a gap rather than as a join.
const ledgerGap = 0.3

func (e *engraver) ledgerLines(x, headWidth float64, step int) {
	d := e.opt.Defaults
	// A cue's ledger lines are as much smaller as its noteheads are: a
	// full-size rule under a small head reads as a staff line.
	ext := d.LegerLineExtension * e.sc()
	draw := func(s int) {
		y := e.y + stepY(float64(s))
		e.ledgers = append(e.ledgers, ledgerRun{
			line: len(e.lay.Lines), y: y, headL: x, headR: x + headWidth,
		})
		e.lay.Lines = append(e.lay.Lines, Line{
			X1: x - ext, Y1: y, X2: x + headWidth + ext, Y2: y,
			Thickness: d.LegerLineThickness * e.sc(),
		})
	}
	for s := 10; s <= step; s += 2 {
		draw(s)
	}
	for s := -2; s >= step; s -= 2 {
		draw(s)
	}
}

// separateLedgers pulls the ledger lines of neighbouring notes apart.
//
// Each is drawn on its own, from a little before its notehead to a little
// after, and at close spacing the little after of one note reaches the
// little before of the next. The lines then join, and a run climbing above
// the staff is read as a grid rather than as a note on four ledger lines
// followed by a note on five — which is the whole of what those lines are
// for.
//
// Widening the spacing would fix it and cost the music: the closest two
// notes may be set is what makes a run of thirty-seconds fit a bar at all.
// So the lines give way instead, which is what an engraver does by hand, and
// neither the notes nor the bar move.
//
// A line is never pulled back inside the notehead it carries. Where two
// noteheads are themselves nearly touching there is no gap to be had, and
// ending both lines at their noteheads is the best there is.
func (e *engraver) separateLedgers() {
	byRow := map[int][]int{}
	for i, l := range e.ledgers {
		// Rounded, because two lines meant for the same row are computed
		// from the same arithmetic and land on the same value — but only
		// to within what floating point gives back.
		byRow[int(math.Round(l.y*1000))] = append(byRow[int(math.Round(l.y*1000))], i)
	}
	for _, row := range byRow {
		sort.Slice(row, func(i, j int) bool {
			return e.ledgers[row[i]].headL < e.ledgers[row[j]].headL
		})
		for k := 1; k < len(row); k++ {
			a, b := e.ledgers[row[k-1]], e.ledgers[row[k]]
			// The same column: a chord's noteheads, or two voices meeting.
			// They share the row rather than crowding it, and pulling them
			// apart would be pulling one note's own line off it.
			if b.headL < a.headR {
				continue
			}
			la, lb := &e.lay.Lines[a.line], &e.lay.Lines[b.line]
			if lb.X1-la.X2 >= ledgerGap {
				continue
			}
			mid := (a.headR + b.headL) / 2
			if end := mid - ledgerGap/2; end < la.X2 {
				la.X2 = math.Max(end, a.headR)
			}
			if start := mid + ledgerGap/2; start > lb.X1 {
				lb.X1 = math.Min(start, b.headL)
			}
		}
	}
}

func (e *engraver) drawDots(x, step float64, dots int) float64 {
	// A dot never sits on a line, so one that would moves up into the space.
	ds := step
	if int(ds)%2 == 0 {
		ds++
	}
	return e.dotsAt(x, ds, dots)
}

// dotsAt draws a note's dots at the step given, without asking whether that
// step is a line: a chord works out where each of its dots goes before any
// of them is drawn, because they have to keep out of each other's way.
//
// It answers with where the last dot finishes, so that a tie leaving the
// note can set out from there rather than through the dots.
func (e *engraver) dotsAt(x, ds float64, dots int) float64 {
	if dots <= 0 {
		return 0
	}
	end := 0.0
	for i := 0; i < dots; i++ {
		e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
			Name: "augmentationDot", X: x, Y: e.y + stepY(ds),
			Size: e.glyphSize(),
		})
		end = x + e.adv("augmentationDot")
		// Past the dot just drawn, then the gap. Advancing by the gap alone
		// left each dot after the first sitting on top of the one before it,
		// by the width of a dot less the gap — which a double-dotted note
		// showed as a single fat blot.
		x += e.drawnDotStep()
	}
	return end
}

// dotStep is the distance from one dot to the next: the dot itself, then the
// air after it.
//
// The bare one is what the room for a bar is booked from, before anything is
// drawn and before the size it will be drawn at is known; drawnDotStep is
// what the drawing walks by, which is smaller in a cue.
func dotStepIn(f *smufl.Font, sp Spacings) float64 {
	return f.Advance("augmentationDot") + sp.BetweenDots
}

// dotStep is dotStepIn in Bravura, the font a score is in unless it names another.
func dotStep(sp Spacings) float64 { return dotStepIn(smufl.Default(), sp) }

// dotStep is dotStepIn in the font this score is drawn in.
func (e *engraver) dotStep(sp Spacings) float64 { return dotStepIn(e.font, sp) }

func (e *engraver) drawnDotStep() float64 {
	return e.adv("augmentationDot") + e.opt.Spacings.BetweenDots
}

// dotGap is how far after a notehead its dots begin.
//
// Measured from whatever is furthest right, which for a note whose stem goes
// up is the stem rather than the notehead: the stem rises from the notehead's
// right edge, so a dot placed off the notehead alone is crowded against it.
func (e *engraver) dotGap(stemUp bool) float64 {
	gap := e.opt.Spacings.DotToNote
	if stemUp {
		gap += e.stemTh() + 0.12
	}
	return gap
}

// drawDynamic writes a volume marking under the staff.
//
// Dynamics belong below the staff for most instruments and are aligned on
// their own line rather than hung off each note, so that a row of them reads
// as one. The glyph is centred on the note it belongs to.
func (e *engraver) drawDynamic(m *model.Marks, p *placed, measure int) {
	if m.Dynamic == model.DynamicNone {
		return
	}
	// What is drawn: the one glyph of a standard marking, or the pieces of
	// one written by hand.
	var pieces []dynamicPiece
	shown, plays := m.Dynamic.String(), ""
	if m.DynamicText != "" {
		pieces = e.dynamicPieces(m.DynamicText)
		shown, plays = m.DynamicText, m.Dynamic.String()
	} else {
		name := smufl.DynamicGlyph(m.Dynamic)
		if name == "" {
			return
		}
		pieces = []dynamicPiece{{glyph: name, width: e.font.Advance(name)}}
	}
	w := 0.0
	for _, pc := range pieces {
		w += pc.width
	}
	// Below the staff, clear of whatever is under this stretch of it: the
	// stems that point down, the ledger lines, the words. Where that is
	// cannot be known yet, so the dynamic waits for the staff to finish.
	x := p.x + e.noteheadWidth(p.value)/2 - w/2
	// For a hairpin beginning or ending on this note. See dynamicAtHairpin.
	// Measured by the ink rather than the advance: the italic letters lean
	// out past their own origin, the tail of an f by more than half a space,
	// and a hairpin stopped short of the origin ran into it.
	ink0, ink1 := e.dynamicInk(pieces, x)
	e.lastDynamic.p, e.lastDynamic.at = p, len(e.waiting)
	e.lastDynamic.x0, e.lastDynamic.x1 = ink0, ink1
	e.wait(waitingMark{
		x0: x, x1: x + w, height: 1.4, gap: 1.2, below: true, rank: rankDynamic,
		draw: func(y float64) {
			// place gives the top of the band; a dynamic is drawn from its
			// baseline, which sits near the bottom of its own letters.
			at := x
			for _, pc := range pieces {
				switch {
				case pc.glyph != "":
					e.lay.Glyphs = append(e.lay.Glyphs, Glyph{Name: pc.glyph, X: at, Y: y + 1.0})
				case pc.text != "":
					e.lay.Texts = append(e.lay.Texts, Text{
						S: pc.text, X: at, Y: y + 1.0, Size: dynamicTextSize,
						Anchor: "start", Italic: true, Bold: true,
					})
				}
				at += pc.width
			}
			// Where it ended up, so the editor can let it be clicked. Only
			// now is that known: until the staff is finished there is no
			// saying how far down this stretch of music pushed it.
			e.lay.Dynamics = append(e.lay.Dynamics, DynamicPos{
				Part: e.partIndex, Measure: measure, Ref: p.index,
				X: x, Y: y, Width: w, Height: 1.4,
				Name: shown, Plays: plays,
			})
		},
	})
}

// dynamicInk is how far left and right the ink of a dynamic set from x
// reaches. A glyph's box comes from the font's metadata and may start left
// of its origin or end past its advance; a word or a space fills its width.
func (e *engraver) dynamicInk(pieces []dynamicPiece, x float64) (x0, x1 float64) {
	x0, x1 = x, x
	at := x
	for _, pc := range pieces {
		l, r := at, at+pc.width
		if pc.glyph != "" {
			if b, ok := e.font.BBox(pc.glyph); ok {
				l, r = at+b.Left, at+math.Max(b.Right, pc.width)
			}
		}
		x0, x1 = math.Min(x0, l), math.Max(x1, r)
		at += pc.width
	}
	return x0, x1
}

// dynamicTextSize is the size a word in a dynamic written by hand is set
// at: "più" and "subito" beside the letters, matched by eye to the height
// of the dynamic glyphs.
const dynamicTextSize = 1.5

// dynamicPiece is one piece of a dynamic written by hand: a glyph, a word
// set in type, or the gap of a space.
type dynamicPiece struct {
	glyph, text string
	width       float64
}

// dynamicLetters is the glyph for each letter the dynamics font has.
var dynamicLetters = map[rune]string{
	'p': "dynamicPiano", 'm': "dynamicMezzo", 'f': "dynamicForte",
	'r': "dynamicRinforzando", 's': "dynamicSforzando", 'z': "dynamicZ",
	'n': "dynamicNiente",
}

// dynamicPieces sets a dynamic written by hand in the same font as the
// standard ones, so that "mp-f" reads as a dynamic and not as a word in
// italics beside the others.
//
// Word by word: a word made only of the letters the dynamics font has — p,
// m, f, r, s, z, n — is set as those glyphs, one each, which is how
// SMuFL means them to be combined; any other word, "più" or "subito", is a
// word and is set in type. A hyphen is the font's own separator and a
// space is a gap.
func dynamicPiecesIn(f *smufl.Font, s string) []dynamicPiece {
	var out []dynamicPiece
	word := func(w string) {
		if w == "" {
			return
		}
		all := true
		for _, r := range w {
			if _, ok := dynamicLetters[r]; !ok {
				all = false
				break
			}
		}
		if !all {
			out = append(out, dynamicPiece{text: w, width: textWidth(w, dynamicTextSize)})
			return
		}
		for _, r := range w {
			name := dynamicLetters[r]
			out = append(out, dynamicPiece{glyph: name, width: f.Advance(name)})
		}
	}
	start := 0
	for i, r := range s {
		if r != ' ' && r != '-' {
			continue
		}
		word(s[start:i])
		if r == '-' {
			name := "dynamicCombinedSeparatorHyphen"
			out = append(out, dynamicPiece{glyph: name, width: f.Advance(name)})
		} else {
			out = append(out, dynamicPiece{width: 0.5})
		}
		start = i + 1
	}
	word(s[start:])
	return out
}

// dynamicPieces is dynamicPiecesIn in Bravura, the font a score is in unless it names another.
func dynamicPieces(s string) []dynamicPiece { return dynamicPiecesIn(smufl.Default(), s) }

// dynamicPieces is dynamicPiecesIn in the font this score is drawn in.
func (e *engraver) dynamicPieces(s string) []dynamicPiece { return dynamicPiecesIn(e.font, s) }

// textWasDrawn says where a block of words ended up, so that the editor can
// let them be clicked.
//
// Only the engraver knows: a text is written as far above or below the staff
// as that stretch of music pushed it, and until the staff is finished there
// is no saying how far that is. The same reason the dynamics are recorded
// and the same complaint without it — words written and then unreachable.
func (e *engraver) textWasDrawn(t model.TextMark, p *placed, measure, index int,
	x, top, width, height float64) {

	place := ""
	switch t.Placement {
	case model.PlacementAbove:
		place = "above"
	case model.PlacementBelow:
		place = "below"
	}
	e.lay.TextMarks = append(e.lay.TextMarks, TextPos{
		Part: e.partIndex, Measure: measure, Ref: p.index, Index: index,
		X: x, Y: top, Width: width, Height: height,
		Text: t.Text, Style: t.Style.String(), Place: place, Runs: t.Runs,
		Align: t.Align.String(), Dashes: t.Dashes,
	})
}

// markLines is a text mark's words as the lines they are written on, each
// line being the runs it is set in.
//
// Empty lines are kept, unlike a credit's: a blank line in a note to the
// player is air somebody asked for.
func markLines(t model.TextMark) [][]model.Span {
	var out [][]model.Span
	line := []model.Span{}
	for _, r := range t.Spans() {
		parts := strings.Split(r.Text, "\n")
		for i, part := range parts {
			if i > 0 {
				out = append(out, line)
				line = []model.Span{}
			}
			if part == "" {
				continue
			}
			piece := r
			piece.Text = strings.TrimRight(part, "\r")
			line = append(line, piece)
		}
	}
	out = append(out, line)
	// The space at the end of a line is not drawn. Only at the end of the
	// line: taken off the end of every run, it took the space between a
	// word in one colour and the next word in another, and "molto dolce"
	// with the second word in red was printed as one word.
	for _, l := range out {
		for len(l) > 0 {
			last := &l[len(l)-1]
			last.Text = strings.TrimRight(last.Text, " \t")
			if last.Text != "" {
				break
			}
			l = l[:len(l)-1]
		}
	}
	return out
}

// spanLineWidth is how wide one line of runs comes to.
func (e *engraver) spanLineWidth(line []model.Span, size float64, look model.TextLook) float64 {
	w := 0.0
	for _, r := range line {
		w += e.textWidth(r.Text, size*r.Scale(),
			look.Bold || r.Bold, look.Italic || r.Italic, r.Family())
	}
	return w
}

// writeSpanLine puts one line of a text mark down, as one piece of text
// where it is set in one style and as its runs where it is not. The
// renderer lays the runs out, because the renderer is what knows the font.
func (e *engraver) writeSpanLine(line []model.Span, x, y, size float64, look model.TextLook) {
	if len(line) == 0 {
		return
	}
	out := Text{
		X: x, Y: y, Size: size, Anchor: "start",
		Italic: look.Italic, Bold: look.Bold,
	}
	if len(line) == 1 {
		r := line[0]
		out.S = r.Text
		out.Size = size * r.Scale()
		out.Italic = look.Italic || r.Italic
		out.Bold = look.Bold || r.Bold
		out.Colour = r.Colour
		out.Face = e.family(r.Family(), out.Bold, out.Italic)
	} else {
		for _, r := range line {
			out.S += r.Text
			out.Runs = append(out.Runs, TextRun{
				S: r.Text, Size: size * r.Scale(),
				Italic: look.Italic || r.Italic,
				Bold:   look.Bold || r.Bold,
				Colour: r.Colour,
				Face:   e.family(r.Family(), look.Bold || r.Bold, look.Italic || r.Italic),
			})
		}
	}
	if out.S == "" {
		return
	}
	e.lay.Texts = append(e.lay.Texts, out)
}

// drawTexts writes the words attached to a note: "rit.", "solo", a reminder to
// the player.
//
// Above the staff unless told otherwise, because that is where a direction to
// the player goes and below is where the dynamics and the words already are.
func (e *engraver) drawTexts(m *model.Marks, p *placed, measure int) {
	for ti, t := range m.Texts {
		if t.Text == "" {
			continue
		}
		// How this kind of writing is set, and where it goes. Everything
		// below reads the style rather than a constant, so that words of
		// one kind come out alike wherever they are on the page: see
		// model.TextStyle.
		look := t.Look()
		textSize := look.Size
		// Far enough apart that the lines of one block do not touch at
		// whatever size the style is set in.
		textLine := textSize * 1.16
		// A direction can be several lines — a dedication, a note to the
		// player — and the newlines in it are real. Drawn as one string
		// they vanish, because nothing in SVG or PDF breaks a line for
		// you: "Allein Gott in der Höhe\nund Dank" came out as
		// "Allein Gott in der Höheund Dank", run together, in one line
		// across the page.
		//
		// A line is kept as the runs it is set in, because a marking is
		// set as well as typed: "cresc." is italic, a word somebody wants
		// noticed is bold, and a note to the player may be in a colour.
		// The words themselves are still t.Text and nothing that reads a
		// score rather than drawing it needs to know about any of this.
		lines := markLines(t)

		widest := 0.0
		for _, line := range lines {
			if w := e.spanLineWidth(line, textSize, look); w > widest {
				widest = w
			}
		}
		// Beside the note, or against the bar: at its head, over its
		// middle, or ending at its barline. A "Fine" belongs at the end
		// of its bar whichever note it was typed on, and a section's
		// name over the middle of the bar it opens.
		x := p.x
		switch t.Align {
		case model.AlignLeft:
			x = e.barLeft
		case model.AlignCentre:
			x = (e.barLeft+e.barRight)/2 - widest/2
		case model.AlignRight:
			x = e.barRight - widest
		}
		x += t.OffsetX

		if look.Place == model.PlacementBelow {
			// Below the staff it joins the queue, for the same reason the
			// words above it do: what is under a stretch of staff is not
			// known until the staff is finished. It used to be written at
			// a fixed distance under the bottom line — three and a bit
			// spaces — which is clear of nothing. The Rhapsody's opening
			// is a clarinet low in its register, so "Solo" and "gliss"
			// came out written through the ledger lines and the noteheads
			// they belong to.
			e.wait(waitingMark{
				x0: x, x1: x + widest + textDashReach(t),
				height: textSize + float64(len(lines)-1)*textLine,
				gap:    0.6, below: true, rank: rankText,
				draw: func(y float64) {
					// place gives the top of the band, and words are drawn
					// from their baselines, so the first line sits a
					// line's height into it.
					for i, line := range lines {
						e.writeSpanLine(line, x,
							y+textSize+t.OffsetY+float64(i)*textLine,
							textSize, look)
					}
					e.drawTextDashes(t, lines, x, look,
						y+textSize+t.OffsetY+float64(len(lines)-1)*textLine)
					e.textWasDrawn(t, p, measure, ti, x, y+t.OffsetY, widest,
						textSize+float64(len(lines)-1)*textLine)
				},
			})
			continue
		}
		// Words for everybody go over the top staff of the system rather
		// than over the staff they are attached to. A tempo marking is
		// read by the whole orchestra and is written once, at the top,
		// whichever staff somebody happened to type it on — and a "rit."
		// printed over the third horn is a "rit." most of the players
		// will not see.
		//
		// Once, from the staff that holds the music: a tab drawn from the
		// staff above it reads the same marks, and queued from both the
		// words came out twice, one line over the other, at the top of
		// the system. The chord names skip the mirror for the same reason.
		if look.System && e.staffMirrors {
			continue
		}
		if look.System && e.systemTop < e.y {
			// Kept back rather than drawn here. It goes above the top
			// staff, which is not the staff being drawn — and anything
			// put on the page during a staff's pass counts as that
			// staff's own ink. A tempo marking drawn from the second
			// violin's pass made the second violins look thirty spaces
			// tall, and everything the staff had queued was then placed
			// clear of that: the "pizz." written two bars later came out
			// above the flutes.
			e.systemTexts = append(e.systemTexts, pendingSystemText{
				t: t, lines: lines, look: look, x: x, line: textLine,
				part: e.partIndex, measure: measure, ref: p.index, index: ti,
			})
			continue
		}

		// Above the staff it joins the queue, so that it clears the music,
		// the chord symbols over it and anything else already there rather
		// than being written at a distance decided in advance. "rit." over
		// a bar that also carries a chord symbol used to be printed through
		// it whenever the fixed distances happened to coincide.
		// The whole block claims its room at once, so that the lines stay
		// together and whatever is placed next clears all of them.
		e.wait(waitingMark{
			x0: x, x1: x + widest + textDashReach(t),
			height: textSize + float64(len(lines)-1)*textLine,
			gap:    textAir(look), rank: rankText,
			draw: func(y float64) {
				// Upwards from the bottom line: the block hangs from where
				// the queue put it, which is just above the music.
				top := y - float64(len(lines)-1)*textLine
				for i, line := range lines {
					e.writeSpanLine(line, x,
						top+t.OffsetY+float64(i)*textLine, textSize, look)
				}
				e.drawTextDashes(t, lines, x, look, y+t.OffsetY)
				// Words are drawn from their baselines, so the block's own
				// top is a line's height above the first of them.
				e.textWasDrawn(t, p, measure, ti, x,
					top+t.OffsetY-textSize, widest,
					textSize+float64(len(lines)-1)*textLine)
			},
		})
	}
}

// drawLyrics writes the words under the staff, one line per verse.
//
// The syllable is centred on the notehead it is sung on, and a word broken
// across notes carries a hyphen to the next one — without it "Glo-ri-a" reads
// as three words. The line that says to keep singing a held syllable is not
// here: it runs for as long as the sound does, which is over the barline and
// off the end of a system as readily as not, so it is a spanner. See
// extendAt.
//
// after is the rest of the bar, so a hyphen can be put in the gap between two
// words rather than at a guess from the column's width. See hyphenAt.
func (e *engraver) drawLyrics(m *model.Marks, p *placed, after []*placed) {
	if len(m.Lyrics) == 0 {
		return
	}
	x := p.x + e.noteheadWidth(p.value)/2
	for _, ly := range m.Lyrics {
		verse := ly.Verse
		if verse < 1 {
			verse = 1
		}
		y := e.lyricY(verse)
		if ly.Text != "" {
			e.noteWordText(len(e.lay.Texts))
			e.lay.Texts = append(e.lay.Texts, Text{
				S: ly.Text, X: x, Y: y, Size: lyricSize, Anchor: "middle",
			})
		}
		// A hyphen between the halves of a word, in the gap between them.
		if ly.NeedsHyphen() {
			e.noteWordText(len(e.lay.Texts))
			e.lay.Texts = append(e.lay.Texts, Text{
				S: "-", X: e.hyphenAt(x, ly.Text, p, after, verse), Y: y,
				Size: lyricSize, Anchor: "middle",
			})
		}
	}
}

// lowerLyrics moves the words of the staff just drawn down, all of them
// together, until they clear the music over them.
//
// The verses are written at a set distance under the staff, which is right
// for music that keeps to the staff and wrong for music that does not: a
// second voice stemming down from under the staff, and the slur hung off the
// end of that stem, came down through the words. A line of words is read
// across as one line, so it is moved as one, and only as far as the deepest
// thing over it needs.
func (e *engraver) lowerLyrics() {
	const air = 0.4
	from := e.staffMark
	if len(e.wordText) == 0 || from.texts >= len(e.lay.Texts) {
		return
	}
	// The music, slurs and all, without the words themselves.
	ink := newInkline(e.staffX0, e.staffX1)
	e.addSinceExcept(ink, from, nil, e.wordText, e.wordLine)
	staffBottom := e.y + e.staffH()
	shift := 0.0
	for i := from.texts; i < len(e.lay.Texts); i++ {
		if !e.wordText[i] {
			continue
		}
		t := e.lay.Texts[i]
		if t.Y < staffBottom {
			continue // words over the staff are not this line
		}
		w := textWidth(t.S, t.Size)
		x := t.X
		switch t.Anchor {
		case "middle":
			x -= w / 2
		case "end":
			x -= w
		}
		top := t.Y - t.Size*0.8
		if need := ink.reach(x, x+w, true) + air - top; need > shift {
			shift = need
		}
	}
	if shift <= 0 {
		return
	}
	for i := from.texts; i < len(e.lay.Texts); i++ {
		if e.wordText[i] && e.lay.Texts[i].Y >= staffBottom {
			e.lay.Texts[i].Y += shift
		}
	}
	for i := from.lines; i < len(e.lay.Lines); i++ {
		if e.wordLine[i] && e.lay.Lines[i].Y1 >= staffBottom {
			e.lay.Lines[i].Y1 += shift
			e.lay.Lines[i].Y2 += shift
		}
	}
	// The outlines kept for this staff hold the words where they were.
	e.staffSky, e.staffInk, e.staffMusic = nil, nil, nil
}

// lyricY is the baseline a verse is written on.
func (e *engraver) lyricY(verse int) float64 {
	return e.y + e.staffH() + lyricDrop + float64(verse-1)*lyricLine
}

/*
 * The line that carries a held syllable.
 *
 * It says keep singing this one, and it runs for exactly as long as the
 * singer is on it: to the end of the sound, over a tie and over the barline
 * the tie crosses, stopping where the note stops. "days; ______" in the
 * Altes runs from the word across the whole bar the note is tied into and
 * ends before the rest.
 *
 * And on through every note after it that has no word of its own, which
 * is what a melisma is: "plui ____ e" in "La Mer" sings the one syllable
 * over four notes and the line runs under all of them, up to the word that
 * follows. The line used to stop at the second note — the sound of the
 * first had ended, and nothing asked what the second was sung on — so a
 * melisma got a line the length of one note and the rest of it carried
 * nothing.
 *
 * Which is why it is a spanner and not something drawn with the word. It was
 * drawn with the word, inside its own column and no further, so a syllable
 * held over a tied whole note got a line as long as a whole note's column
 * and the rest of the sound carried nothing. Nothing about a column knows
 * how long a note is held.
 */

// extendAt carries the line that holds a syllable: it closes the ones that
// have run out and opens one for every syllable written as held.
//
// Called on every element with marks, rests included, because what ends the
// line is the next thing sung on another syllable or not sung at all — a
// word, or a rest. A note with no word of its own is sung on the syllable
// still running, and the line goes on under it.
func (e *engraver) extendAt(part *model.Part, m *model.Marks, p *placed, measure int) {
	// Held for the staff and not for one of its lines of music — see
	// allVoices, which ties are kept this way for the same reason. A note
	// held across a barline can arrive written in a different voice from
	// the one it left: Bumpty Bump sings "craze:" on a whole note in the
	// first voice and ties it into a bar whose music is in the second. Kept
	// per voice, the line holding that syllable found nothing to close it
	// and was drawn to the margin of every system after it — which is what
	// "why the pdf export makes the lyrics underlined" looks like.
	open := e.staffSpans(e.partIndex, allVoices)
	x := p.x + e.noteheadWidth(p.value)/2
	// The far edge of this column, which is where the sound in it ends.
	right := p.x + p.width

	// What is already running either goes on through this element or stops
	// at it. It goes on when this is the rest of the same sound: a note tied
	// back to the one the syllable was sung on. Anything else — another
	// note, a rest, the end of the music — is the sound finishing.
	for _, verse := range sortedVerses(open.extends) {
		ex := open.extends[verse]
		if ex.holding && m.TieStop {
			ex.holding = m.TieStart
			ex.melisma = !ex.ended && e.melismaGoesOn(part, measure, p, verse)
			ex.limit = right
			// And the line follows the sound into whatever voice it is
			// written in now, so that what ends it is the next thing in
			// that voice.
			ex.voice = p.voice
			continue
		}
		// Only the line of music the syllable is being held on. The staff's
		// other voices are a different line played at the same time, and a
		// note of theirs is no more the end of this syllable than the staff
		// below is.
		if ex.voice != p.voice {
			continue
		}
		// A note with nothing of its own to sing is sung on the syllable
		// still running: the line goes on under it, to the end of its
		// sound.
		if (p.note != nil || p.chord != nil) && !sings(m, verse) && !ex.ended {
			ex.holding = m.TieStart
			ex.melisma = e.melismaGoesOn(part, measure, p, verse)
			ex.limit = right
			continue
		}
		e.drawExtender(ex, math.Min(ex.limit, e.lyricLeft(m, x, p.x, verse)-extendAir))
		delete(open.extends, verse)
	}

	for _, ly := range m.Lyrics {
		if !ly.Extend {
			continue
		}
		verse := ly.Verse
		if verse < 1 {
			verse = 1
		}
		if open.extends == nil {
			open.extends = map[int]*openSpan{}
		}
		// A held mark with no word under it is how some files say where
		// a melisma ends: it is the running line's own last note, not the
		// start of another line. The line ends with this note's sound —
		// the notes after it with no word of their own are not sung on
		// the syllable, the file said so. Left running, the line under
		// "た" ran on past the note marked as its end, under the rest of
		// the bar and the whole note after it.
		//
		// Unless the next sound is marked held as well: words typed as
		// "a _ _ b" put a mark on every note the syllable is held over,
		// and the line ends at the last of them.
		if ex, running := open.extends[verse]; running && ly.Text == "" {
			if e.heldOnNext(part, measure, p, verse) {
				continue
			}
			if m.TieStart {
				ex.ended, ex.melisma = true, false
				continue
			}
			// Short of what follows by the air a rest or the next word
			// would have left it.
			e.drawExtender(ex, ex.limit-extendAir)
			delete(open.extends, verse)
			continue
		}
		y := e.lyricY(verse) + extendDrop
		open.extends[verse] = &openSpan{
			x:       x + textWidth(ly.Text, lyricSize)/2 + extendAir,
			y:       y,
			rel:     y - e.y,
			holding: m.TieStart,
			melisma: e.melismaGoesOn(part, measure, p, verse),
			limit:   right,
			voice:   p.voice,
		}
	}
}

// sings says whether an element carries a word of its own in a verse.
func sings(m *model.Marks, verse int) bool {
	for _, ly := range m.Lyrics {
		at := ly.Verse
		if at < 1 {
			at = 1
		}
		if at == verse && ly.Text != "" {
			return true
		}
	}
	return false
}

// melismaGoesOn says whether the syllable sung on an element is sung on the
// next note of its voice too: there is one, and it has no word of its own
// in the verse. A rest, a word, or the end of the music is the end of the
// syllable.
//
// Looked up ahead of time rather than found out when that note is placed,
// because the one place it matters before then is a line break: a line
// that is to go on under the next system is drawn to the margin and picked
// up again, and one that is not stops where its sound did.
func (e *engraver) melismaGoesOn(part *model.Part, measure int, p *placed, verse int) bool {
	at := p.order + 1
	for mi := measure; mi < len(part.Measures); mi++ {
		m := part.Measures[mi]
		if p.voice < len(m.Voices) {
			for _, el := range m.Voices[p.voice].Elements[min(at, len(m.Voices[p.voice].Elements)):] {
				switch el := el.(type) {
				case *model.Note:
					return !sings(&el.Marks, verse)
				case *model.Chord:
					return !sings(&el.Marks, verse)
				case *model.Rest:
					return false
				}
			}
		}
		at = 0
	}
	return false
}

// heldOnNext says whether the next sound in an element's voice, past the
// notes tied back into this one, carries a held mark with no word: the
// syllable running now is still being sung on it.
func (e *engraver) heldOnNext(part *model.Part, measure int, p *placed, verse int) bool {
	at := p.order + 1
	for mi := measure; mi < len(part.Measures); mi++ {
		m := part.Measures[mi]
		if p.voice < len(m.Voices) {
			for _, el := range m.Voices[p.voice].Elements[min(at, len(m.Voices[p.voice].Elements)):] {
				var marks *model.Marks
				switch el := el.(type) {
				case *model.Note:
					marks = &el.Marks
				case *model.Chord:
					marks = &el.Marks
				case *model.Rest:
					return false
				default:
					continue
				}
				if marks.TieStop {
					continue
				}
				for _, ly := range marks.Lyrics {
					if max(ly.Verse, 1) == verse && ly.Text == "" && ly.Extend {
						return true
					}
				}
				return false
			}
		}
		at = 0
	}
	return false
}

// lyricLeft is the left edge of what an element has written under it in a
// verse, which is where a line running towards it has to stop. An element
// with no word of its own — a rest, which is the end of the syllable —
// stops the line at its own left edge, which is left.
func (e *engraver) lyricLeft(m *model.Marks, x, left float64, verse int) float64 {
	for _, ly := range m.Lyrics {
		at := ly.Verse
		if at < 1 {
			at = 1
		}
		if at == verse && ly.Text != "" {
			return x - textWidth(ly.Text, lyricSize)/2
		}
	}
	return left
}

// drawExtender rules the line, if there is a line's worth of room for it.
func (e *engraver) drawExtender(ex *openSpan, to float64) {
	if to-ex.x < extendLeast {
		return
	}
	e.noteWordLine(len(e.lay.Lines))
	e.lay.Lines = append(e.lay.Lines, Line{
		X1: ex.x, Y1: ex.y, X2: to, Y2: ex.y,
		Thickness: e.opt.Defaults.StaffLineThickness,
	})
}

// hyphenAt is where the hyphen between two halves of a word goes: the middle
// of the gap between the word's two halves.
//
// It used to be put at a fixed fraction of the column's width, which knows
// how far away the next note is and nothing at all about the words. A
// syllable is centred on its notehead, so a long one reaches further out
// than a short one from the same place — and "dusk-" reached past the
// fraction and had its hyphen printed over the k. Reported as "the - is
// overlapping the char before".
//
// Both edges are wanted, not just the one that was wrong: pushed clear of
// the syllable behind it with nothing watching the other side, the hyphen
// would land on the syllable in front instead, which is the same fault
// facing the other way.
//
// The syllable that follows is looked for in the rest of the bar. Where the
// word is broken over a barline there is nothing to find, and the old guess
// is as good as anything: nothing is drawn between here and the barline, so
// there is room for it.
func hyphenAtIn(f *smufl.Font, x float64, text string, p *placed, after []*placed, verse int) float64 {
	right := x + textWidth(text, lyricSize)/2
	at := x + p.width*0.55
	if left, ok := nextSyllableLeftIn(f, after, verse); ok && left > right {
		at = (right + left) / 2
	}
	// Never over the syllable it belongs to, whatever the gap works out at:
	// a hyphen crowding the word in front of it is untidy, and one printed
	// through the word behind it is unreadable.
	if least := right + hyphenAir + textWidth("-", lyricSize)/2; at < least {
		at = least
	}
	return at
}

// hyphenAt is hyphenAtIn in Bravura, the font a score is in unless it names another.
func hyphenAt(x float64, text string, p *placed, after []*placed, verse int) float64 {
	return hyphenAtIn(smufl.Default(), x, text, p, after, verse)
}

// hyphenAt is hyphenAtIn in the font this score is drawn in.
func (e *engraver) hyphenAt(x float64, text string, p *placed, after []*placed, verse int) float64 {
	return hyphenAtIn(e.font, x, text, p, after, verse)
}

// nextSyllableLeft is the left-hand edge of the next word of a verse, and
// whether there is one in what it was given.
func nextSyllableLeftIn(f *smufl.Font, after []*placed, verse int) (float64, bool) {
	for _, q := range after {
		m := q.marks()
		if m == nil {
			continue
		}
		for _, ly := range m.Lyrics {
			at := ly.Verse
			if at < 1 {
				at = 1
			}
			if at != verse || ly.Text == "" {
				continue
			}
			mid := q.x + noteheadWidthIn(f, q.value)/2
			return mid - textWidth(ly.Text, lyricSize)/2, true
		}
	}
	return 0, false
}

// nextSyllableLeft is nextSyllableLeftIn in Bravura, the font a score is in unless it names another.
func nextSyllableLeft(after []*placed, verse int) (float64, bool) {
	return nextSyllableLeftIn(smufl.Default(), after, verse)
}

// nextSyllableLeft is nextSyllableLeftIn in the font this score is drawn in.
func (e *engraver) nextSyllableLeft(after []*placed, verse int) (float64, bool) {
	return nextSyllableLeftIn(e.font, after, verse)
}

// headAbove is which side of the note its head is on, away from the stem,
// which is where a staccato goes whatever the other marks do. See
// staccatoByTheHead.
func (e *engraver) drawArticulations(m *model.Marks, x float64, lo, hi int, stemUp, headAbove bool, ref int) {
	if len(m.Articulations) == 0 && len(m.Symbols) == 0 {
		return
	}
	// Articulations sit on the side away from the stem, clear of both the
	// note and the staff.
	//
	// Clear of *both*: whichever of the two is further out wins. A note
	// inside the staff needs its mark pushed out past the lines, and a note
	// above them needs it further out still. Forcing the mark to the staff's
	// edge did the first and undid the second — for anything above the top
	// line the edge of the staff is below the notehead, so the mark was
	// dragged down onto the note it belonged to.
	above := !stemUp
	// From the edge of the chord the mark is on, not from the chord's top.
	// A chord is a range of noteheads, and a mark written under one has to
	// clear its lowest note, not its highest: placed from the top, a marcato
	// under a chord sitting below the staff came out level with the chord's
	// own noteheads, printed through them. The Entertainer does it at bar
	// 29, where the left hand's chords are on ledger lines under the staff.
	step := hi
	if !above {
		step = lo
	}
	noteY := e.y + stepY(float64(step))
	gap := 1.3
	var y float64
	if above {
		// y grows downward, so further out is smaller.
		y = math.Min(noteY-gap, e.y-1.2)
	} else {
		y = math.Max(noteY+gap, e.y+e.staffH()+1.2)
	}
	// And clear of the other line of music. Two voices on one staff sound
	// at the same moment and are drawn at the same x, so a mark under the
	// upper voice has the lower voice's noteheads beneath it — and was
	// drawn straight through them. The noteheads are already on the page by
	// now, so the question can be asked of the drawing rather than guessed
	// at from the model.
	y = e.clearOfNoteheads(x, y, above)
	// Which on a shared staff can be the stem's side. See clearOfStems.
	y = e.clearOfStems(x, y, e.y+stepY(float64(hi)), e.y+stepY(float64(lo)), above)

	// The other side of the note, for a mark that was asked to go there
	// and for the ones that always do. Found the same way as the side the
	// stem decides, so that a fermata over a stem-up note clears the note
	// rather than being written on it.
	otherStep := lo
	if !above {
		otherStep = hi
	}
	otherY := e.y + stepY(float64(otherStep))
	if above {
		otherY = math.Max(otherY+gap, e.y+e.staffH()+1.2)
	} else {
		otherY = math.Min(otherY-gap, e.y-1.2)
	}
	otherY = e.clearOfNoteheads(x, otherY, !above)
	// That side is the stem's, and a mark there goes past the end of it —
	// past the beam, where there is one. Set by the notehead alone, an
	// accent asked over a stem-up note was written in among the stem and
	// the beam above it, where it reads as part of neither.
	otherY = e.clearOfStems(x, otherY, e.y+stepY(float64(hi)), e.y+stepY(float64(lo)), !above)

	// Where the notehead's side starts, to tell whether anything has been
	// put there yet.
	yStart := y
	// How far out the marks on the notehead's side reach so far, the next
	// one going past it; nothing until there is one.
	reached, hasReached := 0.0, false
	emit := func(a model.Articulation, name string, over bool) {
		if name == "" {
			return
		}
		// A name the font does not know is one of the user's own symbols; the
		// renderer resolves it from the symbol registry.
		origin, _, _ := e.centred(name, x)
		at := y
		box, hasBox := e.font.BBox(name)
		if over != above && nearHead(a) {
			// A staccato sent to the notehead's side when the other marks
			// went to the stem's: by the head all the same, in the space
			// next to it, and not out past the staff with the marks that
			// belong there. See staccatoByTheHead.
			edge := lo
			if over {
				edge = hi
			}
			at = e.nearMarkY(x, e.y+stepY(float64(edge)), over,
				e.y+stepY(float64(hi)), e.y+stepY(float64(lo)))
			if hasBox {
				at += (box.Top + box.Bottom) / 2
			}
		} else if over != above {
			at = otherY
		} else if !nearHead(a) && hasBox {
			// Outside the staff, by the mark's own edge: half a space past
			// the staff's outer line or past the notehead, whichever is
			// further out, and past what is already on that side. Placed
			// by its baseline, from a fixed distance meant for the middle
			// of a mark, a marcato stood a space and a half over the staff
			// and an accent the same: the glyphs stand on their baselines,
			// away from the note.
			at = e.outsideMarkY(x, noteY, above, box, reached, hasReached,
				e.y+stepY(float64(hi)), e.y+stepY(float64(lo)))
			y = at
		} else if nearHead(a) && y == yStart {
			// The first mark on the notehead's side, and one that sits
			// close to it: see nearMarkY. What goes after it stacks out
			// from it, and anything that belongs outside the staff still
			// goes outside it.
			at = e.nearMarkY(x, noteY, above, e.y+stepY(float64(hi)), e.y+stepY(float64(lo)))
			if above {
				y = math.Min(y, at)
			} else {
				y = math.Max(y, at)
			}
			// Centred in that space. The glyph is drawn from its
			// baseline, and a staccato dot over the note stands above
			// its baseline: placed by it, the dot sat a quarter of a
			// space high, on the line over the space it was put in.
			// The font's own box, which says where in it the mark is:
			// the outline's rule for these is a flat reach either way.
			if hasBox {
				at += (box.Top + box.Bottom) / 2
			}
		}
		// And past the notes the staff above wrote onto this one, which
		// were drawn with that staff and are not among this one's: the
		// fermata over the Altès left hand's E flat had the right hand's
		// note on the same beat standing on this staff, and its stem ran
		// up through the arc.
		if hasBox {
			if c := e.clearOfCrossedIn(x, at, over, box); c != at {
				at = c
				if over == above {
					if above {
						y = math.Min(y, at)
					} else {
						y = math.Max(y, at)
					}
				}
			}
		}
		if over == above && hasBox {
			// The outer edge of this one, for the next to clear.
			if above {
				reached = at - box.Top
			} else {
				reached = at - box.Bottom
			}
			hasReached = true
		}
		// A mark past the end of a stem stands over a slur, which is hung
		// off the stem. On the notehead side every mark goes inside, the
		// accent with the staccato and the tenuto: it belongs to the note
		// and the slur to the phrase, and the slur's end is moved out past
		// it (see slurEndClear). An accent used to go outside as well,
		// where it read as belonging to the slur's end rather than to the
		// note under it.
		if over != above {
			if e.outsideSlur == nil {
				e.outsideSlur = map[int]int{}
			}
			e.outsideSlur[len(e.lay.Glyphs)] = len(e.lay.Articulations)
		}
		e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
			Name: name, X: origin, Y: at, Ref: ref,
		})
		// Where it ended up, so the editor can point at it: an
		// articulation belongs to a note and is drawn clear of it, and
		// until the music is on the page nothing knows how far clear.
		e.lay.Articulations = append(e.lay.Articulations, ArticulationPos{
			Part: e.partIndex, Measure: e.articMeasure, Ref: ref,
			Name: name, Mark: a.String(), Above: over,
			X: origin, Y: at - 0.5, Width: 1, Height: 1,
		})
		step := gap
		if !over {
			step = -gap
		}
		if over != above {
			otherY -= step
		} else {
			y -= step
		}
	}
	// The bow and pick strokes go over the staff whichever way the stems
	// point.
	//
	// Always above: a down-bow written under a stem-up note would be read
	// as belonging to a lower line of music, and the two strokes are the
	// same symbols a guitarist reads as down-stroke and up-stroke, which
	// the handbooks put above the staff without exception. Everything else
	// — the staccato dot, the accent, the tenuto — belongs to the notehead
	// and sits on the side away from the stem.
	//
	// And outermost: a stroke is about the bow, not the note, and goes
	// past the note's own marks and past a slur. Stacked on a count of
	// their own, the two started at the same height and a marcato under a
	// down-bow was printed through it; and a slur starting on an up-bow
	// note was drawn through the V.
	var bows []model.Articulation
	// Where the two sides' stacks begin, to tell afterwards whether
	// anything was put over the note before the strokes.
	yFrom, otherFrom := y, otherY
	// The ones that sit close to the notehead first, wherever they are in
	// the list, so that they are the ones nearest it.
	order := make([]int, 0, len(m.Articulations))
	for pass := 0; pass < 2; pass++ {
		for ai, a := range m.Articulations {
			if nearHead(a) == (pass == 0) {
				order = append(order, ai)
			}
		}
	}
	for _, ai := range order {
		a := m.Articulations[ai]
		if a.Ornament() {
			e.ornament(a, x)
			continue
		}
		if a == model.UpBow || a == model.DownBow {
			bows = append(bows, a)
			continue
		}
		// Which side this one is written on. The stem decides unless
		// somebody has said otherwise, or unless the mark is one that goes
		// over the staff whatever the stem does.
		over := above
		switch m.ArticulationPlacement(ai) {
		case model.PlacementAbove:
			over = true
		case model.PlacementBelow:
			over = false
		default:
			if a.AlwaysAbove() {
				over = true
			}
		}
		if staccatoByTheHead(a) && e.roomByTheHead(x, lo, hi, headAbove, ref) {
			over = headAbove
		}
		emit(a, smufl.ArticulationGlyph(a, over), over)
	}
	if len(bows) > 0 {
		// Past whatever is already over the note: the next free place on
		// that side is y where the stem points down, otherY where it
		// points up. Only where something is there: a row of strokes with
		// nothing under them stays level along the staff rather than
		// following each stem's tip.
		overY := math.Min(e.y-1.2, e.y+stepY(float64(hi))-gap)
		overY = e.clearOfNoteheads(x, overY, true)
		if above && y != yFrom {
			overY = math.Min(overY, y)
		} else if !above && otherY != otherFrom {
			overY = math.Min(overY, otherY)
		}
		for _, a := range bows {
			name := smufl.ArticulationGlyph(a, true)
			if name == "" {
				continue
			}
			origin, _, _ := e.centred(name, x)
			if e.outsideSlur == nil {
				e.outsideSlur = map[int]int{}
			}
			e.outsideSlur[len(e.lay.Glyphs)] = len(e.lay.Articulations)
			e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
				Name: name, X: origin, Y: overY, Ref: ref,
			})
			e.lay.Articulations = append(e.lay.Articulations, ArticulationPos{
				Part: e.partIndex, Measure: e.articMeasure, Ref: ref,
				Name: name, Mark: a.String(), Above: true,
				X: origin, Y: overY - 0.5, Width: 1, Height: 1,
			})
			overY -= gap
		}
	}
	for _, sm := range m.Symbols {
		if sm.Pinned {
			// Measured from the note and the bottom line, and left out
			// of the stack: a drawing made for this note. See
			// model.SymbolMark.
			e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
				Name: sm.Name, X: x + sm.OffsetX, Y: e.y + e.staffH() + sm.OffsetY, Ref: ref,
				Scale: sm.ScaleOr1(),
			})
			continue
		}
		// A nudge moves the symbol from where it would otherwise land. It
		// carries the ref of the note it belongs to so that it can be
		// selected, highlighted and dragged like anything else drawn.
		e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
			Name: sm.Name, X: x + sm.OffsetX, Y: y + sm.OffsetY, Ref: ref,
			Scale: sm.ScaleOr1(),
		})
		if above {
			y -= gap
		} else {
			y += gap
		}
	}
}

// drawLoneSymbol draws a symbol that stands in the bar on its own.
//
// One that is attached to a note is drawn with that note's marks, and this
// is the other case: a sign put into the music where somebody wanted it
// rather than onto a particular note. It was in the model, saved to the
// file and carried through every copy, and never drawn — so inserting one
// anywhere but onto a note put a mark into the score that could not be
// seen and therefore could not be moved or taken away either.
//
// Over the staff by default, because that is where a mark goes unless it
// says otherwise, and carrying its own ref so the editor can point at it.
func (e *engraver) drawLoneSymbol(p *placed) {
	if p.symbol == nil {
		return
	}
	sm := p.symbol.Symbol
	y := e.y - symbolRise
	if sm.Placement == model.PlacementBelow {
		y = e.y + e.staffH() + symbolRise
	}
	e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
		Name:  sm.Name,
		X:     p.x + sm.OffsetX,
		Y:     y + sm.OffsetY,
		Ref:   p.index,
		Scale: sm.ScaleOr1(),
	})
}

// symbolRise is how far above the staff a symbol standing on its own is
// put before anybody moves it: clear of the lines, and near enough that it
// reads as belonging to the bar it is in.
const symbolRise = 2.0

// clearOfNoteheads moves a mark out past any notehead already drawn at this
// point of this staff, in whichever direction it is travelling.
// markPad is the air between a mark outside the staff and the staff, the
// notehead or the mark inside it.
const markPad = 0.5

// outsideMarkY is where a mark that stands outside the staff goes on the
// notehead's side, given the font's box for it: its near edge half a space
// past the staff and past the notehead, and past reached, the outer edge of
// the marks already on that side where there are any. Then clear of another
// voice's noteheads and of the stem, as the marks always were.
func (e *engraver) outsideMarkY(x, headY float64, above bool, box smufl.Box, reached float64, hasReached bool, headTop, headBot float64) float64 {
	var at float64
	if above {
		edge := math.Min(e.y-markPad, headY-0.5-markPad)
		if hasReached {
			edge = math.Min(edge, reached-markPad*0.6)
		}
		// The glyph's bottom is box.Bottom above its baseline.
		at = edge + box.Bottom
		at = e.clearOfNoteheadsBy(x, at, true, 0.5+markPad-box.Bottom)
	} else {
		edge := math.Max(e.y+e.staffH()+markPad, headY+0.5+markPad)
		if hasReached {
			edge = math.Max(edge, reached+markPad*0.6)
		}
		at = edge + box.Top
		at = e.clearOfNoteheadsBy(x, at, false, 0.5+markPad+box.Top)
	}
	return e.clearOfStems(x, at, headTop, headBot, above)
}

// clearOfCrossedIn moves a mark drawn from y, centred at x and on the side
// above says, out past what the staves above wrote onto this staff there.
func (e *engraver) clearOfCrossedIn(x, y float64, above bool, box smufl.Box) float64 {
	if len(e.inkIn) == 0 {
		return y
	}
	const air = 0.5
	half := (box.Right - box.Left) / 2
	ink := newInkline(x-half-1, x+half+1)
	for _, sp := range e.inkIn {
		e.addRange(ink, sp.from, sp.to)
	}
	// The glyph stands on its baseline: its top is y-box.Top and its
	// bottom y-box.Bottom, y growing down the page.
	if above {
		if top := ink.reach(x-half, x+half, false); !math.IsInf(top, 1) && y-box.Bottom > top-air {
			y = top - air + box.Bottom
		}
	} else if bot := ink.reach(x-half, x+half, true); !math.IsInf(bot, -1) && y-box.Top < bot+air {
		y = bot + air + box.Top
	}
	return y
}

// nearHead says whether a mark sits close to the notehead: the staccato
// dot and the tenuto, which are small enough to go in the nearest space,
// inside the staff where that is. The rest — the accent, the marcato, the
// wedge — stand outside it.
func nearHead(a model.Articulation) bool {
	return a == model.Staccato || a == model.Tenuto
}

// nearMarkY is where a staccato or a tenuto goes on the notehead's side of
// a note whose outermost head on that side is at headY: in the nearest
// space, a space from the head, or a space and a half where that lands on
// a staff line. They were put outside the staff with the accents, a dot
// three and a half spaces from the note it belongs to.
//
// Still clear of another voice's heads, at a space rather than the larger
// air the outside marks keep, and of this note's own stem where it has
// been asked to go on that side.
func (e *engraver) nearMarkY(x, headY float64, above bool, headTop, headBot float64) float64 {
	dir := 1.0
	if above {
		dir = -1
	}
	y := e.offLines(headY+dir, dir)
	y = e.clearOfTouchingHeads(x, y, above, 1)
	y = e.clearOfStems(x, y, headTop, headBot, above)
	return e.offLines(y, dir)
}

// clearOfTouchingHeads moves a dot by its note past the noteheads it would
// touch, and only those: one with room between it and the dot is left
// where it is, and the dot with it. Stepped past every head on its side, a
// chord's staccato under the other voice's G went up past the G, four
// spaces from its own chord, with two spaces of room it could have had.
func (e *engraver) clearOfTouchingHeads(x, y float64, above bool, air float64) float64 {
	const reach = 1.1 // as clearOfNoteheadsBy
	top, bot := e.y-8, e.y+e.staffH()+8
	from := min(e.staffGlyphs, len(e.lay.Glyphs))
	// Again after each step, for a head the step has brought it to.
	for pass := 0; pass < 4; pass++ {
		moved := false
		for _, g := range e.lay.Glyphs[from:] {
			if g.Y < top || g.Y > bot || !strings.HasPrefix(g.Name, "notehead") {
				continue
			}
			if g.X > x+reach || g.X+e.font.Advance(g.Name) < x-reach {
				continue
			}
			if math.Abs(g.Y-y) >= air-1e-9 {
				continue
			}
			if above {
				y = g.Y - air
			} else {
				y = g.Y + air
			}
			moved = true
		}
		if !moved {
			break
		}
	}
	return y
}

// offLines moves a mark inside the staff off a line and into the space
// beyond it, dir being the way out: up for -1, down for 1. Outside the
// staff there are no lines to miss.
func (e *engraver) offLines(y, dir float64) float64 {
	const near = 0.25
	if y < e.y-near || y > e.y+e.staffH()+near {
		return y
	}
	if off := y - e.y; math.Abs(off-math.Round(off)) < near {
		return e.y + math.Round(off) + dir*0.5
	}
	return y
}

func (e *engraver) clearOfNoteheads(x, y float64, above bool) float64 {
	return e.clearOfNoteheadsBy(x, y, above, 1.3)
}

// clearOfNoteheadsBy is clearOfNoteheads leaving air between the
// noteheads and the mark.
func (e *engraver) clearOfNoteheadsBy(x, y float64, above bool, air float64) float64 {
	const (
		reach = 1.1 // how near along the bar counts as "under this mark"
	)
	top, bot := e.y-8, e.y+e.staffH()+8
	// From where this staff began, not from the start of the drawing.
	//
	// The question is about the noteheads on this staff, and everything
	// drawn before it began is on another staff or another system. Asked
	// of the whole page, it is a walk down every glyph placed so far for
	// every mark placed after them: Beethoven's ninth is two hundred
	// thousand glyphs and spent a fifth of its layout here.
	from := e.staffGlyphs
	if from > len(e.lay.Glyphs) {
		from = len(e.lay.Glyphs)
	}
	for _, g := range e.lay.Glyphs[from:] {
		// The cheap tests first: a coordinate compares in an instruction
		// and a name does not.
		if g.Y < top || g.Y > bot || !strings.HasPrefix(g.Name, "notehead") {
			continue
		}
		if g.X > x+reach || g.X+e.font.Advance(g.Name) < x-reach {
			continue
		}
		if above {
			if want := g.Y - air; want < y {
				y = want
			}
		} else if want := g.Y + air; want > y {
			y = want
		}
	}
	return y
}

// clearOfStems moves y out past the note's own stem and the beam on the end
// of it: up past them when above, down past them otherwise. The note is the
// one at x whose heads run from headTop to headBot. Only its own: another
// voice's stem at the same x is that voice's business, and the marks over
// two voices are already kept apart by clearOfNoteheads.
func (e *engraver) clearOfStems(x, y, headTop, headBot float64, above bool) float64 {
	const (
		reach = 0.9 // a notehead's half width and a little
		touch = 0.6 // how near a stem's root is to the head it grows from
		air   = 0.8 // between the end of the stem or beam and the mark
	)
	if e.staffStrokes > len(e.lay.Lines) || e.staffQuads > len(e.lay.Quads) {
		return y
	}
	tip, found := 0.0, false
	for _, l := range e.lay.Lines[e.staffStrokes:] {
		if math.Abs(l.X1-l.X2) > 0.01 || math.Abs(l.X1-x) > reach {
			continue
		}
		lo, hi := math.Min(l.Y1, l.Y2), math.Max(l.Y1, l.Y2)
		// A stem up has its root at the lowest head and its tip above;
		// a stem down the other way round.
		if above && hi > headBot-touch && hi < headBot+touch && lo < headTop {
			if !found || lo < tip {
				tip, found = lo, true
			}
		}
		if !above && lo > headTop-touch && lo < headTop+touch && hi > headBot {
			if !found || hi > tip {
				tip, found = hi, true
			}
		}
	}
	if !found {
		return y
	}
	out := tip
	// The beam on the end of it, where there is one.
	for _, q := range e.lay.Quads[e.staffQuads:] {
		x0, x1 := q.X[0], q.X[0]
		lo, hi := q.Y[0], q.Y[0]
		for i := range q.X {
			x0, x1 = math.Min(x0, q.X[i]), math.Max(x1, q.X[i])
			lo, hi = math.Min(lo, q.Y[i]), math.Max(hi, q.Y[i])
		}
		if x < x0-reach || x > x1+reach || tip < lo-touch || tip > hi+touch {
			continue
		}
		if above {
			out = math.Min(out, lo)
		} else {
			out = math.Max(out, hi)
		}
	}
	if above {
		return math.Min(y, out-air)
	}
	return math.Max(y, out+air)
}

// ornament writes a mordent, a turn or the like above the staff.
//
// Above, always, whichever way the stem points. An ornament is not an
// articulation and does not follow the stem the way a staccato dot does:
// it is a direction to play notes that are not written, it is read along
// the top of the line with the trills and the rehearsal letters, and it is
// written above the staff in every printed score there is.
//
// Which is why it cannot be placed beside the notehead. A note with its
// stem up has the stem in exactly the place the ornament has to go, and a
// mordent drawn there comes out with the stem through the middle of it. So
// it waits for the staff to be finished and is then placed clear of
// everything on it — the stem, the beam over it, the ledger lines, the slur
// — the same way the dynamics and the octave lines are.
// centred is where to put a glyph's origin so that its ink sits centred on
// x, and how far its ink then reaches either side.
//
// A glyph is drawn from its origin, which is its left-hand edge and not its
// middle, so a mark meant to sit over a note has to be moved back by half of
// itself. Put at the note's centre instead, a tenuto landed 0.674 spaces to
// the right of it — more than half a notehead, which is what it looks like
// on the page: a row of dashes that do not line up with the notes under
// them.
//
// Centred on the *ink* rather than on the advance width, because the ink is
// what a reader sees and the two are not the same for every glyph. Where the
// font declares no box the advance is the best there is.
func centredIn(f *smufl.Font, name string, x float64) (origin, left, right float64) {
	if b, ok := f.BBox(name); ok {
		origin = x - (b.Left+b.Right)/2
		return origin, origin + b.Left, origin + b.Right
	}
	w := f.Advance(name)
	return x - w/2, x - w/2, x + w/2
}

// centred is centredIn in Bravura, the font a score is in unless it names another.
func centred(name string, x float64) (origin, left, right float64) {
	return centredIn(smufl.Default(), name, x)
}

// centred is centredIn in the font this score is drawn in.
func (e *engraver) centred(name string, x float64) (origin, left, right float64) {
	return centredIn(e.font, name, x)
}

func (e *engraver) ornament(a model.Articulation, x float64) {
	name := smufl.ArticulationGlyph(a, true)
	if name == "" {
		return
	}
	// Centred on the note rather than starting at it: an ornament is a wide
	// sign and sits over the middle of what it ornaments.
	origin, x0, x1 := e.centred(name, x)
	e.wait(waitingMark{
		x0: x0, x1: x1,
		height: ornamentHeight, gap: 0.5, rank: rankOrnament,
		draw: func(y float64) {
			e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
				Name: name, X: origin, Y: y,
			})
		},
	})
}

// ornamentHeight is how tall the ornament signs are, in staff spaces: a
// zigzag with a stroke through it is about one space of ink.
const ornamentHeight = 1.1

// displacedHeads says which noteheads of a chord are pushed to the other
// side of the stem.
//
// Two noteheads a second apart cannot share a column — they would be drawn
// one through the other — so one of each pair moves across. Which one is not
// a free choice: the chord is read from the stem outwards, the note nearest
// the stem stays where it is, and from there they alternate.
//
// Alternate, which is the part that was missing. The old rule was "move me
// if anything is a second away from me", and in a cluster of three that
// moved the middle note and the top one both — so the top two ended up in
// the same column a second apart, which is the one thing the rule exists to
// prevent. A cluster of a third note has to come back to the first column.
//
// pitches, where given, tell two heads on the same step apart: an F and an
// F sharp written in one chord stand on one line and are two notes, and
// they are set the way a second is — the lower-pitched note on the left,
// the other across the stem, so that both can be seen and each accidental
// can stand before its own head. (The 1966 MPA guide draws these on two
// diagonal stems meeting in one; nobody has for decades, and Gould sets
// them side by side like this.) Two heads of the same pitch stay one on top
// of the other, as they always did: that is a unison doubled, not two notes.
func displacedHeads(steps []int, pitches []int, up bool) []bool {
	out := make([]bool, len(steps))
	if len(steps) < 2 {
		return out
	}
	pitchOf := func(i int) int {
		if pitches == nil {
			return 0
		}
		return pitches[i]
	}
	// Read from the stem outwards: up the chord for a stem that points up,
	// down it for one that points down.
	order := make([]int, len(steps))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		sa, sb := steps[order[a]], steps[order[b]]
		pa, pb := pitchOf(order[a]), pitchOf(order[b])
		if up {
			return sa < sb || (sa == sb && pa < pb)
		}
		return sa > sb || (sa == sb && pa > pb)
	})

	prev := steps[order[0]]
	prevPitch := pitchOf(order[0])
	prevShifted := false
	for _, i := range order[1:] {
		// A second from the note before it, and only if that one stayed:
		// two moved notes in a row would land in the same column again.
		apart := abs(steps[i] - prev)
		touching := apart == 1 || (apart == 0 && pitchOf(i) != prevPitch)
		shift := touching && !prevShifted
		out[i] = shift
		prev, prevPitch, prevShifted = steps[i], pitchOf(i), shift
	}
	return out
}

// chordPitches is each note of a chord as a number that orders them by
// pitch, for telling two heads on one step apart. See displacedHeads.
func chordPitches(ch *model.Chord) []int {
	out := make([]int, len(ch.Notes))
	for i, n := range ch.Notes {
		out[i] = n.Pitch.MIDI()
	}
	return out
}

// separateColumn moves a voice aside where it would be written on top of the
// one above it.
//
// Two voices sounding together at a second — or at the same note — cannot
// both sit on the same side of their stems: the noteheads would be drawn
// over each other and the reader could not tell there were two of them. The
// lower one steps to the left, which is where an engraver puts it, and takes
// its stem with it.
//
// A third apart or more they clear each other and nothing is done, which is
// the common case and why most two-voice music looks untouched by this.
//
// Unless the stems are the wrong way about for where the voices sit. The
// upper voice's stems go up and the lower's go down, by number, so where
// the first voice dips under the second — the held E of a right hand under
// the tune above it — its stem goes up through the other voice's notehead,
// and the other's comes down through its own. A third apart or a sixth, it
// makes no difference: the stem is three and a half spaces long and reaches
// whatever is above. So those two are set apart too, the lower to the left
// of the upper, which puts the two stems in one line with a head on either
// side of it — how every printed copy writes a crossing. Reported from the
// bar the right hand's tune came in on, a sixteenth over the held note:
// "when I entered the 16th note in 2nd voice over the half that is in 1st
// voice, I got a collision", and the stems had to be turned by hand.
func (e *engraver) separateColumn(col []*placed) {
	if len(col) < 2 {
		return
	}
	// How high and how low each voice reaches at this moment, and which way
	// its stems go. Rests have no notehead to clash with, and are spaced by
	// drawRest instead.
	type reach struct {
		lo, hi   int
		up, down bool // a stem pointing that way
		ps       []*placed
	}
	byVoice := map[int]*reach{}
	var voices []int
	for _, p := range col {
		if p.rest != nil {
			continue
		}
		// Nor a note written on the staff next door, which is not on
		// this one to clash with — and whose steps, counted against
		// that staff's clef, would compare as nonsense with these. The
		// Altès right hand's chord written on the bass staff was taken
		// for a voice over its own D flat, and the D flat was pushed a
		// notehead to the left, onto the barline.
		if p.cross != model.OnOwnStaff {
			continue
		}
		r, ok := byVoice[p.voice]
		if !ok {
			r = &reach{lo: p.lo, hi: p.hi}
			byVoice[p.voice] = r
			voices = append(voices, p.voice)
		}
		if p.lo < r.lo {
			r.lo = p.lo
		}
		if p.hi > r.hi {
			r.hi = p.hi
		}
		if p.value > model.Whole {
			r.up = r.up || p.stemDir > 0
			r.down = r.down || p.stemDir < 0
		}
		r.ps = append(r.ps, p)
	}
	if len(voices) < 2 {
		return
	}
	// Down the stack by where the voices actually sit, highest first, with
	// their numbering only to break a tie.
	//
	// Not by the numbering itself, which is what this did. The first voice
	// is usually the upper one and then the two orders agree — but a part
	// may write the held note as its second voice and the moving line as
	// its first, and Altes ends that way: the left hand holds an E and a G
	// while the voice numbered before them plays a triplet on the C below.
	// Read in number order, the C was taken for the upper note and the held
	// chord for the lower, the two were found to clash when a third apart
	// clears perfectly well, and the chord was pushed a notehead to the
	// left of the note it sounds with.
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

	// Down the stack, each voice against the one above it. A larger step is
	// higher on the staff.
	for i := 1; i < len(voices); i++ {
		above, below := byVoice[voices[i-1]], byVoice[voices[i]]
		if voicesClear(above.lo-below.hi, below.up, above.down) {
			continue
		}
		// The same note in both, which one notehead can say. See oneHead.
		if e.oneHead(above.ps, below.ps, above.up, below.up) {
			continue
		}
		// Stems the same way, which one line can say. See oneStem.
		if e.oneStem(above.lo-below.hi, above.ps, below.ps,
			stemWay(above.up, above.down), stemWay(below.up, below.down)) {
			continue
		}
		for _, p := range below.ps {
			p.x -= e.noteheadWidth(p.value)
		}
	}
}

/*
 * One notehead for two voices.
 *
 * Where two voices have the same note at the same moment it is written
 * once, with a stem from each: up for the upper voice and down for the
 * lower. A held note that is also the first note of the figure under it —
 * a dotted eighth over three sixteenths that start on it — is one head
 * with a flag above and the beam below, and that is how it is read: one
 * sound, belonging to both lines.
 *
 * Only where one head can stand for both. The two have to be the same
 * pitch, not merely on the same line; drawn the same, so a half note and a
 * quarter are still set side by side, as are two whole notes, which have
 * no stems to show there are two of them; and stemmed opposite ways, or
 * the two stems would be one line drawn twice.
 */

// oneHead says whether two voices' notes at one moment are one notehead.
// aUp and bUp are whether each voice's stem points up.
//
// One stem up and the other down, whichever voice has which: on a unison
// neither voice is the upper one, and in a bar whose second voice is the
// upper line it is the second whose stems go up.
//
// A note in each and nothing else. A chord that meets the other voice at
// one of its notes is still set beside it: its other heads, and the marks
// that are placed by them, were laid out for a column of their own.
func (e *engraver) oneHead(as, bs []*placed, aUp, bUp bool) bool {
	if aUp == bUp || len(as) != 1 || len(bs) != 1 {
		return false
	}
	a, b := as[0], bs[0]
	if a.note == nil || b.note == nil {
		return false
	}
	if a.value <= model.Whole || b.value <= model.Whole || a.scaleOf() != b.scaleOf() {
		return false
	}
	return a.note.Pitch == b.note.Pitch && a.note.QuarterTones() == b.note.QuarterTones() &&
		smufl.NoteheadGlyphOf(a.value, a.note.Head) == smufl.NoteheadGlyphOf(b.value, b.note.Head)
}

/*
 * One stem for two voices.
 *
 * A stem that points at the other voice is only in its way where the other
 * voice's stem points back. Where both go the same way — the second voice
 * beamed up over a first voice that is beamed up too — the lower stem runs
 * up the side of the upper notehead that the upper voice's own stem leaves
 * from, and the two are one line: the column reads as a chord, which is
 * what the two notes sounding together are. Stepped apart instead, the
 * lower voice's stem stood against the upper voice's notehead with a second
 * stem a notehead further on. Reported from the last bar of Vasco, an A flat
 * in the second voice over an F sharp in the first: "I would rather have
 * the second voice over the first like a chord than a collision like this".
 *
 * A third apart or more, as a chord's notes on one side of its stem are; a
 * second still steps aside. And only where the stems do fall in one line:
 * every note stemmed, and noteheads of one width, since a stem going up
 * leaves from the right of its own.
 */

// stemWay is the one way a voice's stems point at a moment: 1 for up, -1
// for down, and 0 where it has none or has both.
func stemWay(up, down bool) int {
	switch {
	case up && !down:
		return 1
	case down && !up:
		return -1
	}
	return 0
}

// oneStem says whether two voices' notes at one moment share a stem line.
// apart is the steps between the upper voice's lowest note and the lower
// voice's highest; aWay and bWay are which way each voice's stems point,
// from stemWay.
func (e *engraver) oneStem(apart int, as, bs []*placed, aWay, bWay int) bool {
	if apart < 2 || aWay == 0 || aWay != bWay || len(as) == 0 || len(bs) == 0 {
		return false
	}
	w := e.noteheadWidth(as[0].value) * as[0].scaleOf()
	for _, p := range append(append([]*placed{}, as...), bs...) {
		if p.value <= model.Whole {
			return false
		}
		if math.Abs(e.noteheadWidth(p.value)*p.scaleOf()-w) > 0.001 {
			return false
		}
	}
	return true
}

// stemSteps is how far a stem reaches from its notehead, in staff steps:
// three and a half spaces, which is the length drawStem gives one.
const stemSteps = 7

// voicesClear says whether two voices sounding together can be written in
// one column: apart is how many steps lie between the upper voice's lowest
// note and the lower voice's highest, lowerUp whether the lower voice has a
// stem pointing up into that gap, and upperDown whether the upper has one
// pointing down into it.
//
// A third apart with the stems pointing away from each other is clear. A
// second or a unison never is. And a stem that points into the gap crosses
// the other voice's notehead unless the gap is longer than the stem.
func voicesClear(apart int, lowerUp, upperDown bool) bool {
	if apart <= 1 {
		return false
	}
	if (lowerUp || upperDown) && apart <= stemSteps {
		return false
	}
	return true
}

// pendingSystemText is a text for the whole system, waiting for the system
// to be finished so it can be put above the top staff of it.
type pendingSystemText struct {
	t     model.TextMark
	lines [][]model.Span
	look  model.TextLook
	x     float64
	line  float64
	// Where it came from, so that a click on it reaches the note it was
	// written on — which may be on a staff far below the one it is
	// printed over.
	part, measure, ref, index int
}

// placeSystemTexts writes the words that belong to the whole system over
// the top staff of it.
//
// After every staff has been drawn, for two reasons. A staff's outline is
// whatever went onto the page during its pass, so words put above the top
// staff from a lower staff's pass would make that lower staff appear to
// reach the top of the system — and everything it had queued would then be
// placed clear of a staff thirty spaces tall. And the top staff's own
// reach is not known until it has been drawn.
//
// Stacked where they would otherwise collide: two of them over the same
// bar — "Allegro" and "To Coda" at a double bar — were written at the same
// height and came out on top of each other.
func (e *engraver) placeSystemTexts() {
	if len(e.systemTexts) == 0 {
		return
	}
	// Nearest the staff first, so the stacking runs outwards from it.
	rows := []float64{} // the top of each row, and how far right it reaches
	right := []float64{}
	for _, p := range e.systemTexts {
		widest := 0.0
		for _, line := range p.lines {
			if w := e.spanLineWidth(line, p.look.Size, p.look); w > widest {
				widest = w
			}
		}
		widest += textDashReach(p.t)
		height := p.look.Size + float64(len(p.lines)-1)*p.line
		// The room under the block, which has to hold the tail of a
		// letter as well: these are placed by their baselines. See
		// textAir.
		air := textAir(p.look)

		// The first row that is free where this text goes.
		row := 0
		for row < len(rows) && p.x < right[row]+textGap {
			row++
		}
		if row == len(rows) {
			top := e.systemTopReach - air
			for i := 0; i < row; i++ {
				top -= rows[i]
			}
			rows = append(rows, height+air)
			right = append(right, p.x+widest)
			e.writeSystemText(p, top, height)
			continue
		}
		top := e.systemTopReach - air
		for i := 0; i < row; i++ {
			top -= rows[i]
		}
		if p.x+widest > right[row] {
			right[row] = p.x + widest
		}
		e.writeSystemText(p, top, height)
	}
	e.systemTexts = e.systemTexts[:0]
}

// writeSystemText puts one of them down, its bottom line at y.
func (e *engraver) writeSystemText(p pendingSystemText, y, height float64) {
	top := y - height + p.look.Size
	widest := 0.0
	for _, line := range p.lines {
		if w := e.spanLineWidth(line, p.look.Size, p.look); w > widest {
			widest = w
		}
	}
	place := ""
	switch p.t.Placement {
	case model.PlacementAbove:
		place = "above"
	case model.PlacementBelow:
		place = "below"
	}
	e.lay.TextMarks = append(e.lay.TextMarks, TextPos{
		Part: p.part, Measure: p.measure, Ref: p.ref, Index: p.index,
		X: p.x, Y: top + p.t.OffsetY - p.look.Size, Width: widest, Height: height,
		Text: p.t.Text, Style: p.t.Style.String(), Place: place,
		Runs: p.t.Runs, Dashes: p.t.Dashes,
	})
	for i, line := range p.lines {
		e.writeSpanLine(line, p.x, top+p.t.OffsetY+float64(i)*p.line,
			p.look.Size, p.look)
	}
	e.drawTextDashes(p.t, p.lines, p.x, p.look,
		top+p.t.OffsetY+float64(len(p.lines)-1)*p.line)
}

// textDashReach is how far past the words their broken line reaches, the
// gap before it included: see model.TextMark.Dashes. The renderers draw a
// dash and then eight tenths of one of air, as after "cresc.", so n dashes
// are n dashes and n-1 gaps long.
func textDashReach(t model.TextMark) float64 {
	if t.Dashes <= 0 {
		return 0
	}
	return 0.6 + hairpinDash*(1.8*float64(t.Dashes)-0.8)
}

// drawTextDashes draws the broken line after a text mark's last line of
// words, whose baseline is at y, at the height of the middle of the letters.
func (e *engraver) drawTextDashes(t model.TextMark, lines [][]model.Span,
	x float64, look model.TextLook, y float64) {

	if t.Dashes <= 0 || len(lines) == 0 {
		return
	}
	x0 := x + e.spanLineWidth(lines[len(lines)-1], look.Size, look) + 0.6
	x1 := x + e.spanLineWidth(lines[len(lines)-1], look.Size, look) + textDashReach(t)
	mid := y - look.Size*0.3
	e.lay.Lines = append(e.lay.Lines, Line{
		X1: x0, Y1: mid, X2: x1, Y2: mid,
		Thickness: e.opt.Defaults.StaffLineThickness * 1.2, Dash: hairpinDash,
	})
}

const (
	// systemTextGap is the air between the music and the words written
	// over the whole system — the tempo and the directions — and between
	// one row of them and the next.
	//
	// More than a marking belonging to one staff is given. They are set
	// larger, because they are read from across a desk and from the back
	// of a section; and the row above them carries the metronome mark and
	// the rehearsal letters, which are read along with them. Stood as
	// close in as a "pizz.", "Allegro" came out with the noteheads under
	// it and the speed over it and no air on either side.
	systemTextGap = 1.4
	// staffTextGap is the same for the words that belong to one staff —
	// "pizz.", a note to the player — which sit close in, by the music
	// they are about.
	staffTextGap = 0.6
	// textDescent is how far below its baseline a line of words reaches:
	// the tail of a g or a p, as a fraction of the type size.
	//
	// Words are placed by their baselines, so without it the room left
	// under a block of them is room above the letters that hang out of
	// it. "Allegro" was placed clear of the music and its g was not, and
	// "pizz." was placed clear of a notehead that its p was written
	// through.
	textDescent = 0.22
	// textGap is how far apart two of them have to be along the line
	// before they count as not colliding.
	textGap = 1.0
)

// textAir is the room left between a block of words and the music it is
// written over, with the tail of a letter counted in.
func textAir(look model.TextLook) float64 {
	gap := staffTextGap
	if look.System {
		gap = systemTextGap
	}
	return gap + look.Size*textDescent
}

// allSlashed says every note of a chord is a slash. See slashed.
func allSlashed(c model.Clef, ch *model.Chord) bool {
	if len(ch.Notes) == 0 {
		return false
	}
	for _, n := range ch.Notes {
		if !slashed(c, n) {
			return false
		}
	}
	return true
}
