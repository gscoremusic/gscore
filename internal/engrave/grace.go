/*
 * grace.go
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

// Grace notes: the small notes crushed in before the note they belong to.
//
// They are drawn to the left of that note, at two thirds size, with a stem
// that always points up however the note beside them is stemmed — which is
// the convention, and the reason a grace note is recognisable at a glance
// without reading its size against its neighbours.
//
// A stroke through the stem makes it an acciaccatura: played as fast as
// possible before the beat, rather than taking its written value out of the
// note it precedes. The stroke is the only thing that says so, so it is drawn
// rather than implied.

const (
	// graceScale is how big a grace note is against a full-size one. Three
	// fifths is the figure the engraving books give for cue size, and it is
	// small enough to read as small beside a full note without becoming a
	// speck of its own.
	graceScale = 0.6
	// graceGap is the space between two grace notes of one group.
	graceGap = 0.34
	// graceAccGap is the space between an accidental and the small note it
	// belongs to.
	graceAccGap = 0.16
	// graceToNote is the space between the group and the note it leans on.
	graceToNote = 0.55
	// graceStem is how long a grace note's stem is: a full stem at cue size,
	// so that it stays in proportion with the head if either is changed.
	graceStem = stemLength * graceScale
	// graceStemMin is the shortest a stem may be cut back to when the beam
	// above it slopes away. Below this the note stops reading as a stemmed
	// note at all.
	graceStemMin = 1.5
	// graceBeamSlope is the steepest a beam over a group may run, in staff
	// spaces per staff space of width. Engravers cap the slope rather than
	// following the pitches exactly, because a steep beam reads as an error.
	graceBeamSlope = 0.3
	// graceSlashReach is how far the stroke through the stem or beam extends
	// on each side of it.
	graceSlashReach = 0.6
	// graceSize is the type size a grace glyph is drawn at, in staff spaces.
	//
	// A SMuFL glyph's type size is four staff spaces — that is the convention
	// the whole standard rests on — so a cue-size glyph is four spaces times
	// the cue scale. Passing the scale on its own asks for a glyph a sixth of
	// the size intended, which is what the PDF drew while the SVG, through a
	// bug of its own, drew them full size: two renderers, two wrong answers,
	// neither of them the one asked for.
	graceSize = 4 * graceScale
)

// gracePlacement is where every piece of a grace group goes.
//
// It is worked out once and used both to budget the room and to draw into it.
// Two separate calculations of the same thing is how the group came to be
// drawn a whole accidental to the right of the space reserved for it.
type gracePlacement struct {
	// Each is measured from the left edge of the group.
	heads []float64
	// accs holds the accidental's x where there is one, and a negative
	// number where there is not.
	accs  []float64
	width float64
}

// graceLayout measures a group.
func graceLayoutIn(f *smufl.Font, g *model.GraceGroup) gracePlacement {
	out := gracePlacement{}
	if g == nil || len(g.Notes) == 0 {
		return out
	}
	x := 0.0
	for _, n := range g.Notes {
		acc := -1.0
		if a := smufl.AccidentalGlyph(n.Accidental); a != "" {
			acc = x
			x += f.Advance(a)*graceScale + graceAccGap
		}
		out.accs = append(out.accs, acc)
		out.heads = append(out.heads, x)
		x += f.Advance(graceHead(graceValue(n)))*graceScale + graceGap
	}
	x -= graceGap

	// A single grace note carries its flags, which hang off the right of
	// its stem and have to be inside the budget or they print on the note
	// the group belongs to. A group of two or more is beamed instead, and a
	// beam stops at the last stem.
	if len(g.Notes) == 1 {
		if fl := graceFlag(graceValue(g.Notes[0]).Flags()); fl != "" {
			x += f.Advance(fl) * graceScale
		}
	}
	out.width = x + graceToNote
	return out
}

// graceLayout is graceLayoutIn in Bravura, the font a score is in unless it names another.
func graceLayout(g *model.GraceGroup) gracePlacement { return graceLayoutIn(smufl.Default(), g) }

// graceLayout is graceLayoutIn in the font this score is drawn in.
func (e *engraver) graceLayout(g *model.GraceGroup) gracePlacement { return graceLayoutIn(e.font, g) }

// graceWidth is the room a grace group needs in front of its note.
func graceWidthIn(f *smufl.Font, g *model.GraceGroup) float64 {
	return graceLayoutIn(f, g).width
}

// graceWidth is graceWidthIn in Bravura, the font a score is in unless it names another.
func graceWidth(g *model.GraceGroup) float64 { return graceWidthIn(smufl.Default(), g) }

// graceWidth is graceWidthIn in the font this score is drawn in.
func (e *engraver) graceWidth(g *model.GraceGroup) float64 { return graceWidthIn(e.font, g) }

// graceLead is the room an element's grace notes need before its notehead.
func graceLeadIn(f *smufl.Font, el model.Element) float64 {
	if m := marksOf(el); m != nil {
		return graceWidthIn(f, m.Grace)
	}
	return 0
}

// graceLead is graceLeadIn in Bravura, the font a score is in unless it names another.
func graceLead(el model.Element) float64 { return graceLeadIn(smufl.Default(), el) }

// graceLead is graceLeadIn in the font this score is drawn in.
func (e *engraver) graceLead(el model.Element) float64 { return graceLeadIn(e.font, el) }

// drawGrace draws the small notes before a note.
//
// They are laid out from the left edge of the room reserved for them, which
// starts before the main note's own accidental: a sharp in front of the note
// and a grace group in front of that are two things in the same place
// otherwise, and the group was drawn over the sharp.
func (e *engraver) drawGrace(part *model.Part, p *placed, index int) {
	m := p.marks()
	if m == nil || m.Grace == nil || len(m.Grace.Notes) == 0 {
		return
	}
	g := m.Grace
	lay := e.graceLayout(g)

	var el model.Element
	switch {
	case p.note != nil:
		el = p.note
	case p.chord != nil:
		el = p.chord
	}
	left := p.x - e.accidentalLead(e.clef, el) - lay.width
	geo := e.graceGeometry(part, g, left, lay)
	t := e.opt.Defaults.StemThickness * graceScale

	// The heads first. The stems always point up, whatever the note beside
	// them does: that is the convention, and it is why a grace note is
	// recognisable at a glance without measuring its size against its
	// neighbours.
	for i, n := range g.Notes {
		x, y := left+lay.heads[i], geo.ys[i]
		if lay.accs[i] >= 0 {
			a := smufl.AccidentalGlyph(n.Accidental)
			e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
				Name: a, X: left + lay.accs[i], Y: y, Size: graceSize,
			})
		}
		e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
			Name: geo.heads[i], X: x, Y: y, Size: graceSize,
		})
		// Where it landed, so that it can be clicked and the caret can step
		// on to it. Recorded here because here is the only place that knows:
		// the group's layout is worked out from its own notes and their
		// accidentals, and nothing outside could find these x's again
		// without doing the same arithmetic a second time.
		e.lay.Graces = append(e.lay.Graces, GracePos{
			Part: e.partIndex, Measure: e.barIndex,
			Index: index, Ord: i, Ref: p.index,
			X: x, Y: y, Width: geo.widths[i], Step: geo.steps[i],
			Last: i == len(g.Notes)-1,
		})
		e.graceLedgerLines(x, geo.widths[i], geo.steps[i])
	}

	// The stems, each to its beam or to its own length.
	for i := range g.Notes {
		if geo.stemmed[i] {
			e.lay.Lines = append(e.lay.Lines, Line{
				X1: geo.xs[i], Y1: geo.ys[i], X2: geo.xs[i], Y2: geo.tops[i], Thickness: t,
			})
		}
	}

	if !geo.beamed {
		// One note on its own, or a group of notes too long to beam: each
		// carries the flags of its value.
		for i := range g.Notes {
			if fl := graceFlag(geo.flags[i]); fl != "" && geo.stemmed[i] {
				e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
					Name: fl, X: geo.xs[i], Y: geo.tops[i], Size: graceSize,
				})
			}
		}
		if g.Slashed && geo.stemmed[0] {
			e.graceSlash(geo.xs[0], (geo.ys[0]+geo.tops[0])/2, t)
		}
		return
	}

	// Two or more are beamed. They were flagged, one flag each, and a flag
	// hangs off the right of its stem far enough to print on the next small
	// notehead — which is what a group of grace notes looked like. Beaming
	// them is both what fixes that and what an engraver does.
	//
	// One beam for each flag the notes would carry, as on full-size notes:
	// a run of sixteenths has two, and was drawn with one, which is a run
	// of eighths. A level only some of the notes reach is drawn over the
	// runs that do, with a stub, a notehead long and pointing back into the
	// group, where a run is a single note. The beams stack down from the
	// line towards the noteheads.
	bt := e.opt.Defaults.BeamThickness * graceScale
	for level := 1; level <= geo.levels; level++ {
		off := float64(level-1) * e.graceBeamStep()
		for i := 0; i < len(g.Notes); {
			if geo.flags[i] < level {
				i++
				continue
			}
			j := i
			for j+1 < len(g.Notes) && geo.flags[j+1] >= level {
				j++
			}
			bx0, bx1 := geo.xs[i]-t/2, geo.xs[j]+t/2
			if i == j {
				stub := geo.widths[i]
				if i > 0 {
					bx0 = bx1 - stub
				} else {
					bx1 = bx0 + stub
				}
			}
			e.beamQuad(bx0, geo.beamAt(bx0)+off, bx1, geo.beamAt(bx1)+off, bt, 1)
			i = j + 1
		}
	}

	if g.Slashed {
		// Through the beam, in front of the first stem, which is where the
		// stroke goes on a beamed group: it says how the whole group is
		// played, and saying it once is how it is written.
		e.graceSlash(geo.xs[0]-geo.widths[0]*0.3, (geo.y0+geo.ys[0])/2, t)
	}
}

// graceValue is the value a grace note is written as. Its duration is how
// long it is written, not how long it sounds — a grace note takes no time
// out of the bar — so it reads straight off; one that spells no value is
// drawn as the eighth a grace note usually is.
func graceValue(n *model.Note) model.NoteValue {
	if v, _, ok := n.Dur.Written(); ok {
		return v
	}
	return model.Eighth
}

// graceHead is the notehead a grace note of a value is drawn with.
func graceHead(v model.NoteValue) string {
	switch {
	case v <= model.DoubleWhole:
		return "noteheadDoubleWhole"
	case v == model.Whole:
		return "noteheadWhole"
	case v == model.Half:
		return "noteheadHalf"
	}
	return "noteheadBlack"
}

// graceFlag is the flag a lone grace note with so many flags carries, or
// nothing for one that carries none.
func graceFlag(flags int) string {
	switch {
	case flags <= 0:
		return ""
	case flags == 1:
		return "flag8thUp"
	case flags == 2:
		return "flag16thUp"
	case flags == 3:
		return "flag32ndUp"
	case flags == 4:
		return "flag64thUp"
	}
	return "flag128thUp"
}

// graceBeamStep is how far apart the beams of a grace group are stacked.
func (e *engraver) graceBeamStep() float64 {
	return (e.opt.Defaults.BeamThickness + e.opt.Defaults.BeamSpacing) * graceScale
}

// graceGeom is where the heads, stems and beam of a grace group go.
//
// Worked out in one place for drawGrace and for the slur that leaves one
// of the notes, because the two have to agree: a curve that starts half a
// space from the notehead it belongs to is worse than no curve.
type graceGeom struct {
	heads   []string
	widths  []float64
	steps   []int
	flags   []int
	stemmed []bool
	// xs is where each stem stands and ys where its notehead sits; tops is
	// where the stem ends, which for a note under the beam is the beam.
	xs, ys, tops []float64
	// beamed is whether the group is drawn under a beam, which runs from
	// y0 over the first stem to y1 over the last, with levels beams in all.
	beamed bool
	y0, y1 float64
	levels int
}

func (g *graceGeom) beamAt(x float64) float64 {
	x0, x1 := g.xs[0], g.xs[len(g.xs)-1]
	if x1 == x0 {
		return g.y0
	}
	return g.y0 + (g.y1-g.y0)*(x-x0)/(x1-x0)
}

func (e *engraver) graceGeometry(part *model.Part, g *model.GraceGroup, left float64, lay gracePlacement) graceGeom {
	t := e.opt.Defaults.StemThickness * graceScale
	n := len(g.Notes)
	geo := graceGeom{
		heads: make([]string, n), widths: make([]float64, n), steps: make([]int, n),
		flags: make([]int, n), stemmed: make([]bool, n),
		xs: make([]float64, n), ys: make([]float64, n), tops: make([]float64, n),
	}
	for i, note := range g.Notes {
		v := graceValue(note)
		geo.heads[i] = graceHead(v)
		geo.widths[i] = e.font.Advance(geo.heads[i]) * graceScale
		geo.steps[i] = StaffStep(part.Clef, note.Pitch)
		geo.flags[i] = v.Flags()
		geo.stemmed[i] = v >= model.Half
		geo.xs[i] = left + lay.heads[i] + geo.widths[i] - t/2
		geo.ys[i] = e.y + stepY(float64(geo.steps[i]))
		// A stem long enough for its flags: past two they crowd the
		// notehead, as they do at full size.
		geo.tops[i] = geo.ys[i] - graceStem - float64(max(geo.flags[i]-2, 0))*e.graceBeamStep()
		if geo.flags[i] > geo.levels {
			geo.levels = geo.flags[i]
		}
	}
	// Beamed when there are two or more and something to beam.
	if n < 2 || geo.levels == 0 {
		return geo
	}
	geo.beamed = true
	geo.y0, geo.y1 = e.graceBeam(geo.xs, geo.ys, geo.levels)
	for i := range g.Notes {
		if geo.flags[i] > 0 {
			geo.tops[i] = geo.beamAt(geo.xs[i])
		}
	}
	return geo
}

// graceBeam decides where the beam over a group runs.
//
// It follows the pitches, because a beam that ignores them reads as wrong,
// but its slope is capped and it is lifted until the shortest stem under it
// is still long enough to read as a stem.
//
// levels is how many beams the group carries. They stack from the line
// towards the noteheads, so the shortest stem is measured to the last of
// them.
func (e *engraver) graceBeam(xs, ys []float64, levels int) (y0, y1 float64) {
	least := graceStemMin + float64(max(levels-1, 0))*e.graceBeamStep()
	// y grows downward, so the highest note has the smallest y.
	span := xs[len(xs)-1] - xs[0]
	y0, y1 = ys[0]-graceStem, ys[len(ys)-1]-graceStem
	if span > 0 {
		if max := span * graceBeamSlope; y1-y0 > max {
			y1 = y0 + max
		} else if y1-y0 < -max {
			y1 = y0 - max
		}
	}
	// Lift the whole beam until no stem is shorter than the minimum.
	lift := 0.0
	for i := range xs {
		at := y0
		if span > 0 {
			at = y0 + (y1-y0)*(xs[i]-xs[0])/span
		}
		if short := least - (ys[i] - at); short > lift {
			lift = short
		}
	}
	return y0 - lift, y1 - lift
}

// graceSlash draws the stroke that makes a group an acciaccatura.
//
// The stroke is the only thing that tells a player to crush the notes in
// before the beat rather than take their written value out of the note they
// precede, so it is drawn rather than implied.
func (e *engraver) graceSlash(x, y, t float64) {
	e.lay.Lines = append(e.lay.Lines, Line{
		X1: x - graceSlashReach, Y1: y + graceSlashReach*0.8,
		X2: x + graceSlashReach, Y2: y - graceSlashReach*0.8,
		Thickness: t * 1.5,
	})
}

// graceLedgerLines draws the short lines a grace note needs off the staff.
//
// They are as short as the head they carry: a full-width ledger line under a
// two-thirds-size notehead sticks out either side and reads as a mistake.
func (e *engraver) graceLedgerLines(x, headWidth float64, step int) {
	d := e.opt.Defaults
	ext := d.LegerLineExtension * graceScale
	draw := func(st int) {
		y := e.y + stepY(float64(st))
		// Recorded with the rest, so a grace note crowding the note it
		// leans on has its line pulled back too.
		e.ledgers = append(e.ledgers, ledgerRun{
			line: len(e.lay.Lines), y: y, headL: x, headR: x + headWidth,
		})
		e.lay.Lines = append(e.lay.Lines, Line{
			X1: x - ext, Y1: y, X2: x + headWidth + ext, Y2: y,
			Thickness: d.LegerLineThickness,
		})
	}
	for st := 10; st <= step; st += 2 {
		draw(st)
	}
	for st := -2; st >= step; st -= 2 {
		draw(st)
	}
}

// graceSlurAnchor is where a slur that begins on a grace note starts: the
// notehead it leaves from, and the end of that note's stem.
//
// MuseScore writes an appoggiatura as a grace note slurred into the note it
// leans on, and it is the commonest slur in keyboard music of the period.
// The curve has to begin at the small notehead rather than at the note it
// decorates, or it is drawn backwards — from the main note to itself.
//
// The stem comes back with it because a slur on the side the stems are on
// hangs off the stem's end and not off the notehead — see the slur's close
// in spanners.go. Left unsaid it was read as a stem ending at y zero, which
// is the top of the whole drawing: the oboes of the 1812 Overture were set a
// hundred spaces below the flutes to leave room for a curve that came down
// out of the title.
//
// The geometry is drawGrace's, worked out the same way from the same layout,
// because the two have to agree: a curve that starts half a space from the
// notehead it belongs to is worse than no curve.
func (e *engraver) graceSlurAnchor(part *model.Part, p *placed) (x float64, step int, stemY float64, ok bool) {
	m := p.marks()
	if m == nil || m.Grace == nil || len(m.Grace.Notes) == 0 {
		return 0, 0, 0, false
	}
	// Whichever of the group carries the mark: a group of three leaning into
	// one note is slurred from the first of them, but nothing says it must
	// be, and the file is the authority.
	i := -1
	for k, n := range m.Grace.Notes {
		if n.Marks.SlurStart > 0 {
			i = k
			break
		}
	}
	if i < 0 {
		return 0, 0, 0, false
	}

	var el model.Element
	switch {
	case p.note != nil:
		el = p.note
	case p.chord != nil:
		el = p.chord
	}
	lay := e.graceLayout(m.Grace)
	left := p.x - e.accidentalLead(e.clef, el) - lay.width
	geo := e.graceGeometry(part, m.Grace, left, lay)
	return left + lay.heads[i] + geo.widths[i]/2, geo.steps[i], geo.tops[i], true
}
