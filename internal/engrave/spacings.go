/*
 * spacings.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2001-2005 Sebastien Tricaud
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

// Spacings is the tunable engraving table, carried over from the Spacings_t
// tree in the C engine's spacing header.
//
// gscore had this in 2004, before SMuFL existed: named, user-editable
// engraving measurements reachable from a settings dialog, rather than
// constants buried in the drawing code. The idea was right and is kept. Two
// things change.
//
// First, the values are staff spaces rather than pixels, which is what lets
// one table serve the screen at any zoom and a printed page at any size.
//
// Second, the per-duration "space after" fields are now minima rather than
// answers. The original gave each note value a fixed width, which meant
// nothing could ever be stretched to fill a line or squeezed to fit one — see
// docs/engraving.md. Width is now proportional to duration, and these values
// only stop things colliding.
type Spacings struct {
	// NoteBase is the ideal width of a quarter note's slot. Other durations
	// scale from it, which is what makes justification possible.
	//
	// It decides how much music goes on a line, and through that how many
	// pages a score runs to: at 3.2 a part came out a third longer than it
	// needed to be, with lines two thirds full of air. A bar of four
	// quarters is about 28mm at the size a part is printed, which is what a
	// printed part looks like.
	NoteBase float64
	// NoteExponent shapes that scaling. At 1 the spacing is strictly
	// proportional to duration, which engravers find too wide for long notes
	// and too tight for short ones; the traditional range is 0.5 to 0.75.
	NoteExponent float64
	// MinNote is the floor under any element's width.
	MinNote float64

	// BeforeAccidental is the air left in front of an accidental, separating
	// it from whatever was written before. Without it the accidental is
	// pushed up against the previous notehead or its stem and reads as
	// belonging to that note instead of this one.
	BeforeAccidental   float64
	AccidentalToNote   float64 // Accidentals.sbaan
	BetweenAccidentals float64 // Accidentals.sbaon
	DotToNote          float64 // AugmentationDots.sbdan
	BetweenDots        float64 // AugmentationDots.sbd

	ClefBefore float64 // Clefs.sb
	ClefAfter  float64 // Clefs.sa

	BetweenKeyAccidentals float64 // KeySignatures.sbksa
	AfterKeySignature     float64 // KeySignatures.saks

	// AfterKeyCancel is the air between the naturals that cancel the old key
	// and the accidentals of the new one.
	//
	// More than the air inside either group, which is almost none: the
	// accidentals of a key signature are set close enough to read as one
	// block, and two blocks set that close read as one block of mixed signs.
	// A player glancing at a key change has to see where the cancelling
	// stops and the new key starts.
	AfterKeyCancel     float64
	AfterTimeSignature float64 // TimeSignatures.sats

	AfterBarline    float64 // Barlines.sab
	BetweenMeasures float64 // Measures.slbm

	// StaffGap and SystemGap are vertical, measured between the staves of one
	// system and between systems. A system's own extent already holds the
	// room its marks need above and below it, so SystemGap is the air on top
	// of that and does not need to be much. The original had no equivalent: it drew one
	// unbroken strip and never had to lay out a second line.
	StaffGap  float64
	SystemGap float64

	// LeftRoom is blank room kept to the left of every system, outside the
	// staves' names and their bracket: the staves begin that much further
	// in, on every line. None unless a score asks for it. It is where a box
	// of words to the players goes, with arrows to the staves it is about
	// — see model.Drawing.Margin — and such a box wants more room than the
	// names leave.
	LeftRoom float64

	// VoltaHook is how far the ends of a repeat's bracket turn down, and
	// VoltaGap the air between the bracket and whatever is under it.
	//
	// The hook is also what the number inside the bracket is sized by: a
	// 1. has to fit within it, or it hangs out of the bracket it belongs
	// to. They are settable because how far a volta stands off the music
	// is exactly the sort of thing an engraver has a house style about.
	VoltaHook float64
	VoltaGap  float64

	// How a slur and a tie are shaped.
	//
	// SlurRise is the most the middle of a slur stands off the line between
	// its ends, however long it is, and SlurRatio how quickly it gets there:
	// the share of its own length a short slur rises by. A slur's height
	// grows with its length and then stops growing — a phrase of four bars
	// is not arched four times as high as a phrase of one. TieRise and
	// TieRatio are the same two for a tie, which is lower and flatter:
	// it joins two noteheads and has nothing to go over.
	//
	// SlurShoulder is how level the middle of a long slur is kept: nothing
	// for the plain arc, one for the shape an engraver cuts, which runs
	// level over the phrase and turns down to its notes at the ends.
	//
	// TieLift is how far above or below the middle of its notehead a tie's
	// end stands, and TieRoom the least length a tie is given: the room
	// kept between a note and the one it is tied to.
	SlurRise     float64
	SlurRatio    float64
	SlurShoulder float64
	TieRise      float64
	TieRatio     float64
	TieLift      float64
	TieRoom      float64

	// BeamSlant scales how far a beam may fall across its group: one is
	// what the handbooks' table allows, less is a flatter page, nothing is
	// every beam level.
	BeamSlant float64

	// Margin is the blank border around the music.
	Margin float64

	// MarginY is the border above and below, when it should differ from the
	// one at the sides. Zero means use Margin for both.
	//
	// The two are not the same thing. A clef is drawn well outside the staff
	// it names — a treble clef reaches about two and a half spaces past the
	// lines at each end — so a picture of one needs room vertically that the
	// music never needs horizontally.
	MarginY float64
}

// minSqueeze is how far a line the writer asked for may be compressed to
// hold the bars they asked it to hold.
//
// Three quarters, which is about where a run of eighths stops having air
// between the noteheads. A line asked to hold twice what it can is a
// line that cannot be drawn, and the honest answer there is a line over
// the margin the writer can see and take back — not an unreadable one.
const minSqueeze = 0.75

// marginY is the vertical border actually in force.
func (s Spacings) marginY() float64 {
	if s.MarginY > 0 {
		return s.MarginY
	}
	return s.Margin
}

// DefaultSpacings returns the starting table, in staff spaces.
func DefaultSpacings() Spacings {
	return Spacings{
		NoteBase:     2.8,
		NoteExponent: 0.6,
		// Two is not a round number chosen for looking right: it is what a
		// ledger line measures. A notehead is 1.18 spaces wide and a ledger
		// line runs 0.4 past it at each end, which is 1.98 — so two notes
		// closer together than that have ledger lines that touch, and a run
		// of sixteenths above the staff is drawn with one unbroken line
		// through all of it instead of a line under each note. The floor
		// has to clear a ledger line; the test beside this says so.
		MinNote: 2.0,

		BeforeAccidental:   0.4,
		AccidentalToNote:   0.25,
		BetweenAccidentals: 0.15,
		DotToNote:          0.35,
		BetweenDots:        0.3,

		ClefBefore: 0.6,
		ClefAfter:  0.9,

		BetweenKeyAccidentals: 0.1,
		AfterKeyCancel:        0.7,
		AfterKeySignature:     0.9,
		AfterTimeSignature:    1.2,

		AfterBarline:    0.8,
		BetweenMeasures: 0.6,

		// Seven, which is what MuseScore sets a grand staff to and close to
		// what Gould gives for one. Ten was a guess, and it put a pianist's
		// two staves half as far apart again as any printed edition: the
		// brace stretched, the barlines joining the staves ran on and on,
		// and a page held less music than it should. This is a floor, not
		// the answer — the gap below opens as far as the music between the
		// staves actually needs.
		VoltaHook: 1.6,
		VoltaGap:  0.8,

		// Measured against LilyPond's setting of the same pages, which is
		// the nearest thing to hand to an engraver's eye: a slur of ten
		// spaces stands a little over one space off its ends there and one
		// of thirty not a space and a half. These stood at two and at
		// three, as parabolas, and read as domes over the staff.
		SlurRise:     1.8,
		SlurRatio:    0.19,
		SlurShoulder: 1,
		TieRise:      0.75,
		TieRatio:     0.25,
		TieLift:      0.45,
		TieRoom:      1.6,

		BeamSlant: 1,
		StaffGap:  7,
		SystemGap: 5,

		Margin: 4,
	}
}

// minStaffGap is as close as two staves of one system are ever set.
//
// It still leaves room for a dynamic under one staff and a slur over the next
// without their meeting, which is what the gap is for.
const minStaffGap = 6

// staffGap is the air between the staves of a system, which gets less as
// there are more of them.
//
// Spacings.StaffGap is the air a small score can afford. A big one cannot:
// the gap is most of a system's height, and a system taller than the page is
// either printed at a type size nobody can read across a pit or — worse —
// cut in half, with the horns on one sheet and the strings on the next.
// Seventeen staves at the roomy gap came to twice the height of A4, so the
// first page of a song printed four staves of it and dropped the rest.
//
// A printed conductor's score is set tight for exactly this reason: the air
// goes, so the notes can stay big enough to read. Half a space goes for each
// staff past the fourth, which leaves a song or a piano piece exactly as it
// was.
func (e *engraver) staffGap(staves int) float64 {
	gap := e.opt.Spacings.StaffGap
	if staves <= 4 {
		return gap
	}
	if gap -= 0.5 * float64(staves-4); gap < minStaffGap {
		gap = minStaffGap
	}
	return gap
}
