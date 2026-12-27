/*
 * chords.go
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
	"strings"

	"github.com/stricaud/gscore/internal/smufl"

	"github.com/stricaud/gscore/internal/model"
)

// Chord symbols and the fingering diagrams above them.
//
// A chord symbol is not one piece of text. The root is full size, the quality
// is smaller and sits raised, and a bass note after a slash is full size
// again: "Cmaj7" set in one size at one height is how you tell at a glance
// that a program's author never looked at a lead sheet. The sizes here are the
// ones every printed fake book uses.
//
// The diagram above it is six vertical lines and a handful of horizontal ones,
// with a dot where a finger goes, an o over a string played open and an x over
// one not played at all. It is the single most useful thing on a page of music
// for somebody who is still learning the instrument, and it costs about thirty
// lines to draw.

const (
	// chordSize is the type the root of a chord symbol is set in.
	chordSize = 2.3
	// chordQualitySize is the smaller type the quality is set in.
	chordQualitySize = 1.75
	// chordRise is how far above the top staff line a chord symbol sits
	// when nothing is in the way.
	chordRise = 2.6
	// chordGap is the air between the music and the chord symbols over it,
	// where the music reaches up past the staff.
	chordGap = 0.8
	// chordSymbolGap is the air between one chord symbol and the next along
	// the row.
	//
	// A symbol is set from its own note's x and runs to the right of it, so
	// two symbols on neighbouring beats stand only as far apart as the beats
	// do. Nothing booked that room: a bar of Stairway with G/B on one beat
	// and Am on the next printed the two through each other, which reads as
	// "GABm", and A7sus4 ran into the D after it on one guitar while the
	// same two chords over the other guitar happened to clear — the beats
	// there fell further apart, which is luck, not engraving. Lyrics have
	// claimed their width since they were written; chord symbols never did.
	//
	// Nearly a whole space, because the eye has to cut a row of chords into
	// separate names at a glance, and names set as close as the letters
	// inside them do not come apart.
	chordSymbolGap = 0.9
	// chordCapHeight is how tall a capital stands above the baseline, as a
	// fraction of the type size. Times Bold's own, which is the face a PDF
	// with nothing embedded in it sets this text in.
	chordCapHeight = 0.662
	// chordAccidentalHeight is how tall the sharp or flat of a root is
	// drawn, against the capital it follows.
	//
	// Larger than the letters around it, not smaller. A staff accidental is
	// a thin glyph with a small bowl, and set at the size of the type it
	// sits between it reads as a speck: the flat of "A♭-6" came out no
	// bigger than the hyphen after it.
	chordAccidentalHeight = 1.05

	// frameWidth and frameHeight are the fingering diagram's size.
	frameWidth  = 4.0
	frameHeight = 4.4
	// frameRise is how far above the chord symbol the diagram sits.
	frameRise = 1.3
	// frameFrets is how many frets a diagram shows.
	frameFrets = 4
	// frameDot is the radius of the dot marking a stopped string.
	frameDot = 0.38
)

// systemChordRoom is how much room the chord symbols of one system need above
// the top staff line.
//
// Everything written over a staff has to be stacked rather than piled in the
// same place: a rehearsal mark, a direction to the player and a chord symbol
// all want to be just above the music, and all three in one spot is what made
// "Moderately" print through the letter A.
func (e *engraver) systemChordRoom(parts []*model.Part, start, end int) float64 {
	room := 0.0
	for _, p := range parts {
		if r := e.partChordRoom(p, start, end); r > room {
			room = r
		}
	}
	return room
}

// partChordRoom is how much room one staff's chord symbols need above it.
//
// Per staff, not per system. A chart has the chords over the piano and
// nothing over the drums, and widening every gap in the score by the height
// of a guitar diagram pushes a pianist's two staves half a page apart.
func (e *engraver) partChordRoom(p *model.Part, start, end int) float64 {
	// A mirror does not write the chords again, so it does not need the
	// room for them either — see waitChord. Asked for it anyway, the gap
	// above a tab staff opened by the height of a fingering diagram that
	// was never drawn in it.
	if p.Mirrors() {
		return 0
	}
	room := 0.0
	// The top staff of a system prints the chord staves' chords where they
	// are not drawn, and needs their room as well as its own.
	if p == e.borrower {
		for _, l := range e.chordLenders() {
			if l == p {
				continue
			}
			if r := e.ownChordRoom(l, start, end); r > room {
				room = r
			}
		}
	}
	if r := e.ownChordRoom(p, start, end); r > room {
		room = r
	}
	return room
}

// ownChordRoom is how much room the chord symbols written on one staff
// need above it.
func (e *engraver) ownChordRoom(p *model.Part, start, end int) float64 {
	room := 0.0
	{
		for mi := start; mi < end && mi < len(p.Measures); mi++ {
			for _, v := range p.Measures[mi].Voices {
				for _, el := range v.Elements {
					mk := marksOf(el)
					if mk == nil {
						continue
					}
					if h := chordHeight(mk.Chord); h > room {
						room = h
					}
				}
			}
		}
	}
	return room
}

// partVerses is how many lines of words are written under one staff, counted
// once per part: counting walks every element of it, and the answer is wanted
// again for every system the part appears on.
func (e *engraver) partVerses(p *model.Part) int {
	if n, ok := e.versesOf[p]; ok {
		return n
	}
	n := partVerses(p)
	e.versesOf[p] = n
	return n
}

// partVerses is how many lines of words are written under one staff.
func partVerses(p *model.Part) int {
	most := 0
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
	return most
}

// roomBelow is the space one staff needs under it for its own words.
func (e *engraver) roomBelow(p *model.Part) float64 {
	if n := e.partVerses(p); n > 0 {
		return lyricDrop + float64(n-1)*lyricLine
	}
	return 0
}

// chordHeight is how much room a chord symbol and its diagram need above the
// staff, so the system above can be moved out of the way.
func chordHeight(c *model.ChordSymbol) float64 {
	if c == nil {
		return 0
	}
	h := chordRise + chordSize
	if c.Frame != nil {
		h += frameRise + frameHeight + 1.2 // the row of o and x marks on top
	}
	return h
}

// pendingChord is a chord symbol waiting for the staff under it to be
// finished, so that it can be written clear of it.
type pendingChord struct {
	c *model.ChordSymbol
	x float64
	// Which element it belongs to, so that what is drawn can be pointed at
	// afterwards.
	part, measure, ref int
	// borrowed says it was written on a chord staff that is not drawn
	// here: it is printed for reading and is not this staff's to edit.
	borrowed bool
}

// waitChord holds a chord symbol back until the staff is drawn.
//
// Where it goes is not a question about the note it names. A chord symbol
// sits above the music, and how high "above the music" is depends on the
// music: a staff whose notes stay between the lines has room at two and a
// half spaces, and one with a run of notes three ledger lines up has not —
// which is how "Am7" came to be printed across its own notehead.
func (e *engraver) waitChord(c *model.ChordSymbol, x float64, measure, ref int) {
	if c == nil {
		return
	}
	// Once over a pair, not once over each half of it.
	//
	// A guitar printed as notation above and tablature below is one player
	// reading one line written down twice, and the chords belong to the
	// line, not to either writing of it. Drawn from both staves they came
	// out twice — two rows of names and two rows of fingering diagrams, the
	// lower row sitting between the staves — which is not how any chart is
	// printed and is half a page of air for nothing.
	//
	// The upper staff of the pair is the one that holds the music, so
	// skipping the mirror puts the row where a chart puts it: at the top,
	// over both.
	if e.staffMirrors {
		return
	}
	e.chordRow = append(e.chordRow, pendingChord{
		c: c, x: x, part: e.partIndex, measure: measure, ref: ref,
	})
}

// placeChords writes the staff's chord symbols, all on one line, above
// everything already drawn on it.
//
// One line, and not each symbol placed over its own bar: a row of chords
// stepping up and down the page as the tune does is unreadable, and every
// published chart sets them on a rule. So the whole staff is measured and
// they are written at the one height that clears all of it.
//
// They become part of the outline afterwards, so that the bar numbers and
// everything else placed above the staff clears them in turn.
func (e *engraver) placeChords(sky *skyline, x0, x1 float64) {
	row := e.chordRow
	e.chordRow = nil
	if len(row) == 0 {
		return
	}
	// The top of everything on this staff, and the chord row above that.
	y := sky.reach(x0, x1, false) - chordGap
	// Never lower than the old fixed height: a staff with nothing above it
	// still has its chords where they have always been.
	if plain := e.y - chordRise; y > plain {
		y = plain
	}
	// Left to right, so a symbol lent by a chord staff can be kept clear of
	// the one before it. A staff's own symbols booked their room when the
	// bar was spaced; a lent one lands wherever its moment falls over
	// music it was not spaced with, and is moved along rather than
	// printed through its neighbour.
	sort.SliceStable(row, func(i, j int) bool { return row[i].x < row[j].x })
	clear := math.Inf(-1)
	for _, p := range row {
		if p.borrowed && p.x < clear {
			p.x = clear
		}
		e.drawChordSymbol(p.c, p.x, y)
		w := e.chordWidth(p.c)
		clear = p.x + w + chordSymbolGap
		top := y - chordSize
		if p.c.Frame != nil {
			top -= frameRise + frameHeight
		}
		bottom := y + chordSize*0.25
		sky.add(p.x, p.x+w, top, bottom)
		// Where it landed, so the editor can point at it. The same box the
		// outline uses, since that is the room the symbol occupies.
		e.lay.Chords = append(e.lay.Chords, ChordPos{
			Part: p.part, Measure: p.measure, Ref: p.ref, Lent: p.borrowed,
			X: p.x, Y: top, Width: w, Height: bottom - top,
			Name: p.c.String(), Frets: p.c.Frame.Spell(),
		})
	}
}

// chordRoom is how wide the widest chord symbol written over one column is.
//
// The counterpart of lyricRoom, and wanted for the same reason: a column has
// to be wide enough for what is written about it, not only for the notes in
// it.
func chordRoomIn(f *smufl.Font, face *smufl.TextFace, col slot) float64 {
	out := 0.0
	for _, v := range col.elems {
		mk := marksOfElement(v.el)
		if mk == nil || mk.Chord == nil {
			continue
		}
		if w := chordWidthIn(f, face, mk.Chord); w > out {
			out = w
		}
	}
	return out
}

// chordRoom is chordRoomIn in Bravura, the font a score is in unless it names another.
func chordRoom(col slot) float64 { return chordRoomIn(smufl.Default(), nil, col) }

// chordRoom is chordRoomIn in the font this score is drawn in.
func (e *engraver) chordRoom(col slot) float64 { return chordRoomIn(e.font, e.chordFace, col) }

// chordWidth is how wide a written chord symbol is, for the outline.
func chordWidthIn(f *smufl.Font, face *smufl.TextFace, c *model.ChordSymbol) float64 {
	if c == nil {
		return 0
	}
	_, w := chordPiecesIn(f, face, c)
	if c.Frame != nil && frameWidth > 0 {
		return math.Max(frameWidth, w)
	}
	return w
}

// chordWidth is chordWidthIn in Bravura, the font a score is in unless it names another.
func chordWidth(c *model.ChordSymbol) float64 { return chordWidthIn(smufl.Default(), nil, c) }

// chordWidth is chordWidthIn in the font this score is drawn in.
func (e *engraver) chordWidth(c *model.ChordSymbol) float64 {
	return chordWidthIn(e.font, e.chordFace, c)
}

/*
 * Setting a chord symbol
 *
 * One place works out where every piece of it goes, because the drawing and
 * the measuring have to agree: a symbol measured narrower than it is drawn
 * is a symbol the next one is allowed to sit on top of.
 *
 * The widths are real ones. textWidth averages over ordinary words — mostly
 * lowercase, where a letter is about half the type size — and a chord symbol
 * is nothing like ordinary words: it is a bold capital, which is half as
 * wide again, followed by digits and little else. Advanced by the average,
 * the quality was set across the root it belongs to: "G7" came out with the
 * seven sitting on the G's shoulder, which is what was reported.
 */

// chordCharWidth is how wide each character of a chord symbol is, as a
// fraction of the type size.
//
// Times Bold's own widths, which is the face a PDF with nothing embedded in
// it uses and close enough to what a browser puts up for the same text.
var chordCharWidth = map[rune]float64{
	'A': 0.722, 'B': 0.667, 'C': 0.722, 'D': 0.722, 'E': 0.667,
	'F': 0.611, 'G': 0.778, 'N': 0.722, 'C' + 32: 0.444,
	'b': 0.556, '#': 0.500, '/': 0.278, '+': 0.570, '-': 0.333,
	'0': 0.500, '1': 0.500, '2': 0.500, '3': 0.500, '4': 0.500,
	'5': 0.500, '6': 0.500, '7': 0.500, '8': 0.500, '9': 0.500,
	'm': 0.889, 'a': 0.500, 'j': 0.333, 's': 0.389, 'u': 0.556,
	'o': 0.500, 'd': 0.556, 'i': 0.278, 'n': 0.556, '(': 0.333,
	')': 0.333, '°': 0.400, 'ø': 0.500, 'Δ': 0.612, ' ': 0.250,
}

// chordTextWidth is how far a stretch of a chord symbol moves the pen.
// chordTextWidthIn is how wide words are set in a face: measured by it,
// where a chord is set in one of its own, and by the Times table otherwise.
func chordTextWidthIn(face *smufl.TextFace, s string, size float64) float64 {
	if face != nil {
		return face.Width(s) * size
	}
	return chordTextWidth(s, size)
}

func chordTextWidth(s string, size float64) float64 {
	w := 0.0
	for _, r := range s {
		if v, ok := chordCharWidth[r]; ok {
			w += v
		} else {
			w += 0.5
		}
	}
	return w * size
}

/*
 * Setting the sharps and flats of a chord name
 *
 * An accidental is not type and does not behave like it. It is a staff glyph
 * drawn about the note it alters, so where its ink falls is a fact about the
 * shape: a flat hangs its bowl below that point and throws its ascender well
 * above, while a sharp is symmetric about it. Given one size and one height,
 * they land in different places and stand to different heights — and a row
 * of chord symbols set that way has a ragged top edge, which is most of what
 * makes it hard to read at a glance.
 *
 * So each is sized by how tall its own ink is and placed by where its own
 * ink ends, and they all finish level with the capital they follow. Nothing
 * in a chord symbol rises above its root.
 */

// accidentalInk is how far each accidental's ink reaches above and below the
// point it is drawn about, in staff spaces at its natural size — a SMuFL em
// of four spaces. Bravura's own bounding boxes.
var accidentalInk = map[string][2]float64{
	"accidentalFlat":        {1.868, -0.672},
	"accidentalDoubleFlat":  {1.868, -0.672},
	"accidentalSharp":       {1.400, -1.400},
	"accidentalNatural":     {1.400, -1.400},
	"accidentalDoubleSharp": {0.400, -0.400},
}

// accidentalSize is the size one is drawn at, chosen so that every kind of
// accidental stands the same height: a sharp's ink is taller than a flat's,
// so set at one size the sharp of "F♯7" would tower over the flat of "B♭7"
// in the bar beside it.
func accidentalSize(glyph string) float64 {
	return accidentalSizeAt(glyph, chordSize)
}

// accidentalSizeAt is the same beside type of another size: the smaller
// signs of a quality, where the flat of "7♭9" stands as tall as the 7.
func accidentalSizeAt(glyph string, typeSize float64) float64 {
	ink, ok := accidentalInk[glyph]
	if !ok {
		return chordAccidentalHeight * chordCapHeight * typeSize
	}
	height := ink[0] - ink[1] // the ink, in spaces at natural size
	return chordAccidentalHeight * chordCapHeight * typeSize / height * 4
}

// accidentalRise is how far above the baseline it is drawn about, so that
// its ink finishes level with the top of the capital before it.
func accidentalRise(glyph string) float64 {
	return accidentalRiseAt(glyph, chordSize, 0)
}

// accidentalRiseAt is the same for type of another size whose own baseline
// sits `baseline` above the symbol's: the sign's ink finishes level with the
// top of that type.
func accidentalRiseAt(glyph string, typeSize, baseline float64) float64 {
	top := baseline + chordCapHeight*typeSize
	ink, ok := accidentalInk[glyph]
	if !ok {
		return baseline + typeSize*0.28
	}
	return top - ink[0]*accidentalSizeAt(glyph, typeSize)/4
}

// accidentalAdvance is how far it moves the pen along: the font's own width
// for it, at the size it is set in.
//
// A glyph drawn at size 4 is drawn at its natural size, so its advance
// scales from there — the same arithmetic a clef change uses. Guessed at
// instead, as seven tenths of the type size, the sign stood too far from the
// letter it belongs to and the quality after it further still.
func accidentalAdvanceIn(f *smufl.Font, glyph string) float64 {
	return glyphAdvanceIn(f, glyph, accidentalSize(glyph))
}

// accidentalAdvance is accidentalAdvanceIn in Bravura, the font a score is in unless it names another.
func accidentalAdvance(glyph string) float64 { return accidentalAdvanceIn(smufl.Default(), glyph) }

// accidentalAdvance is accidentalAdvanceIn in the font this score is drawn in.
func (e *engraver) accidentalAdvance(glyph string) float64 { return accidentalAdvanceIn(e.font, glyph) }

// glyphAdvance is how far a glyph set at a size moves the pen along.
func glyphAdvanceIn(f *smufl.Font, glyph string, size float64) float64 {
	return f.Advance(glyph) * size / 4
}

// glyphAdvance is glyphAdvanceIn in Bravura, the font a score is in unless it names another.
func glyphAdvance(glyph string, size float64) float64 {
	return glyphAdvanceIn(smufl.Default(), glyph, size)
}

// glyphAdvance is glyphAdvanceIn in the font this score is drawn in.
func (e *engraver) glyphAdvance(glyph string, size float64) float64 {
	return glyphAdvanceIn(e.font, glyph, size)
}

// chordPieceGap is the air between one piece of a symbol and the next, as a
// fraction of the root's type size.
//
// Every join needs it, the one between a letter and its accidental most of
// all: a SMuFL glyph is drawn from its own left edge, so a flat set at the
// end of the letter's width begins exactly where the letter stops and the
// two touch. "B♭7" printed with the flat against the B's bowl.
const chordPieceGap = 0.12

// chordPiece is one part of a symbol: a stretch of text, or the glyph of an
// accidental, placed from the symbol's left edge.
type chordPiece struct {
	text  string
	glyph string
	x     float64
	dy    float64 // above the baseline
	size  float64
}

// chordRunGap is the air between two chords written in one symbol, in
// staff spaces: wide enough to read as two names and not as one long one.
const chordRunGap = 1.4

// chordRun is the chords a symbol holds when it holds more than one, each
// as a symbol of its own, or nil when it is the one chord it looks like.
//
// A bar of rests gives nowhere to hang a second chord, so somebody writes
// the bar's chords into one symbol with spaces between — "G#7#5(b9)
// G#7b5(b9) C#7" over a whole-bar rest — and the lot was set as the quality
// of the first: one big G and then a line of small type, with the other two
// roots lost in it. Reported as "with gscore this is confusing". A quality
// is one word, so a space followed by a chord letter is where the next
// chord starts.
func chordRun(c *model.ChordSymbol) []*model.ChordSymbol {
	if c.Text != "" || c.Frame != nil {
		return nil
	}
	whole := c.Root + c.Quality
	if c.Bass != "" {
		whole += "/" + c.Bass
	}
	fields := strings.Fields(whole)
	if len(fields) < 2 {
		return nil
	}
	out := make([]*model.ChordSymbol, 0, len(fields))
	for _, f := range fields {
		root, quality, bass := splitChordName(f)
		if root == "" {
			// Not a chord: a word of the quality before it, "7 alt".
			if len(out) == 0 {
				return nil
			}
			last := out[len(out)-1]
			if last.Bass != "" {
				last.Bass += " " + f
			} else {
				last.Quality += " " + f
			}
			continue
		}
		out = append(out, &model.ChordSymbol{Root: root, Quality: quality, Bass: bass})
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// bracketedChord reads a symbol written as a chord and a second one in
// brackets after it, "Gm7[Am7]" or "Gm7[Eb7/Ab]", and gives the two; or nil
// when the symbol is not written that way.
//
// A chart writes the second chord in brackets to say something about the
// first — the notes to add to it, the chord it may be swapped for — and
// sets it full size, root and all. Read as the first chord's quality it
// came out as small raised type, the second root lost in it.
func bracketedChord(c *model.ChordSymbol) (head, inner *model.ChordSymbol) {
	if c.Text != "" || c.Frame != nil {
		return nil, nil
	}
	whole := c.Root + c.Quality
	if c.Bass != "" {
		whole += "/" + c.Bass
	}
	whole = strings.TrimSpace(whole)
	open := strings.IndexByte(whole, '[')
	if open <= 0 || !strings.HasSuffix(whole, "]") || strings.Count(whole, "[") != 1 {
		return nil, nil
	}
	r, q, b := splitChordName(strings.TrimSpace(whole[:open]))
	ir, iq, ib := splitChordName(strings.TrimSpace(whole[open+1 : len(whole)-1]))
	if r == "" || ir == "" {
		return nil, nil
	}
	return &model.ChordSymbol{Root: r, Quality: q, Bass: b},
		&model.ChordSymbol{Root: ir, Quality: iq, Bass: ib}
}

// chordBracketGap is the air before the opening bracket of a second chord,
// as a fraction of the root's type size.
const chordBracketGap = 0.25

// bracketedPieces sets a chord, then a second one in brackets after it.
func bracketedPieces(f *smufl.Font, face *smufl.TextFace, head, inner *model.ChordSymbol) ([]chordPiece, float64) {
	out, x := chordPiecesIn(f, face, head)
	x += chordBracketGap * chordSize
	out = append(out, chordPiece{text: "[", x: x, size: chordSize})
	x += chordTextWidthIn(face, "[", chordSize) + chordPieceGap*chordSize
	pieces, w := chordPiecesIn(f, face, inner)
	for _, p := range pieces {
		p.x += x
		out = append(out, p)
	}
	x += w + chordPieceGap*chordSize
	out = append(out, chordPiece{text: "]", x: x, size: chordSize})
	x += chordTextWidthIn(face, "]", chordSize)
	return out, x
}

// splitChordName reads one chord as it is typed: the root with its sign,
// the quality, and the bass after a slash. The root is empty where the
// name does not start with a chord letter.
func splitChordName(s string) (root, quality, bass string) {
	if s == "" || s[0] < 'A' || s[0] > 'G' {
		return "", s, ""
	}
	root, rest := s[:1], s[1:]
	for len(rest) > 0 && (rest[0] == '#' || rest[0] == 'b') {
		root, rest = root+rest[:1], rest[1:]
	}
	for _, sign := range []string{"♯", "♭"} {
		for strings.HasPrefix(rest, sign) {
			root, rest = root+sign, rest[len(sign):]
		}
	}
	quality = rest
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		quality, bass = rest[:i], rest[i+1:]
	}
	return root, quality, bass
}

// chordPieces lays a symbol out left to right, and says how wide it came to.
func chordPiecesIn(f *smufl.Font, face *smufl.TextFace, c *model.ChordSymbol) ([]chordPiece, float64) {
	if c == nil {
		return nil, 0
	}
	if c.Text != "" {
		w := chordTextWidthIn(face, c.Text, chordSize)
		return []chordPiece{{text: c.Text, size: chordSize}}, w
	}
	if head, inner := bracketedChord(c); head != nil {
		return bracketedPieces(f, face, head, inner)
	}
	// Several chords in one symbol: each is set as the chord it is, one
	// after another along the row.
	if run := chordRun(c); run != nil {
		var out []chordPiece
		x := 0.0
		for i, one := range run {
			if i > 0 {
				x += chordRunGap
			}
			pieces, w := chordPiecesIn(f, face, one)
			for _, p := range pieces {
				p.x += x
				out = append(out, p)
			}
			x += w
		}
		return out, x
	}

	var out []chordPiece
	x := 0.0
	root, acc := splitRoot(c.Root)
	if root != "" {
		out = append(out, chordPiece{text: root, x: x, size: chordSize})
		x += chordTextWidthIn(face, root, chordSize)
	}
	if acc != "" {
		// A flat or a sharp in a chord name is the musical sign — not the
		// letter b, which is what a program that uses plain text ends up
		// printing.
		if len(out) > 0 {
			x += chordPieceGap * chordSize
		}
		glyph := accidentalGlyphFor(acc)
		out = append(out, chordPiece{
			glyph: glyph, x: x,
			dy: accidentalRise(glyph), size: accidentalSize(glyph),
		})
		x += accidentalAdvanceIn(f, glyph)
	}
	if c.Quality != "" {
		if len(out) > 0 {
			x += chordPieceGap * chordSize
		}
		// Raised so that its top is the root's top: set higher, the
		// smaller type floated above the letter it belongs to and the
		// eye had three different heights to follow along a line of
		// chords.
		baseline := chordCapHeight * (chordSize - chordQualitySize)
		// The altered notes are signs too. "7b5(b9)" is typed with the
		// letter b because that is what a keyboard has, and printed with
		// the letter b it reads as two words; the flat before the 5 and
		// the 9 is the same sign as the one after the root, set at the
		// quality's size.
		for i, part := range qualityParts(c.Quality) {
			if part.glyph == "" {
				out = append(out, chordPiece{
					text: part.text, x: x, dy: baseline, size: chordQualitySize,
				})
				x += chordTextWidthIn(face, part.text, chordQualitySize)
				continue
			}
			if i > 0 {
				x += chordPieceGap * chordSize
			}
			size := accidentalSizeAt(part.glyph, chordQualitySize)
			out = append(out, chordPiece{
				glyph: part.glyph, x: x,
				dy:   accidentalRiseAt(part.glyph, chordQualitySize, baseline),
				size: size,
			})
			x += glyphAdvanceIn(f, part.glyph, size)
			x += chordPieceGap * chordSize
		}
	}
	if c.Bass != "" {
		bass, bacc := splitRoot(c.Bass)
		x += chordPieceGap * chordSize
		out = append(out, chordPiece{text: "/" + bass, x: x, size: chordSize})
		x += chordTextWidthIn(face, "/"+bass, chordSize)
		if bacc != "" {
			x += chordPieceGap * chordSize
			glyph := accidentalGlyphFor(bacc)
			out = append(out, chordPiece{
				glyph: glyph, x: x,
				dy: accidentalRise(glyph), size: accidentalSize(glyph),
			})
			x += accidentalAdvanceIn(f, glyph)
		}
	}
	return out, x
}

// chordPieces is chordPiecesIn in Bravura, the font a score is in unless it names another.
func chordPieces(c *model.ChordSymbol) ([]chordPiece, float64) {
	return chordPiecesIn(smufl.Default(), nil, c)
}

// chordPieces is chordPiecesIn in the font this score is drawn in.
func (e *engraver) chordPieces(c *model.ChordSymbol) ([]chordPiece, float64) {
	return chordPiecesIn(e.font, e.chordFace, c)
}

// drawChordSymbol writes the chord over a note, at the height it was given.
func (e *engraver) drawChordSymbol(c *model.ChordSymbol, x, y float64) {
	if c == nil {
		return
	}
	pieces, _ := e.chordPieces(c)
	for _, p := range pieces {
		switch {
		case p.glyph != "":
			e.lay.Glyphs = append(e.lay.Glyphs, Glyph{
				Name: p.glyph, X: x + p.x, Y: y - p.dy, Size: p.size,
			})
		default:
			t := Text{
				S: p.text, X: x + p.x, Y: y - p.dy, Size: p.size,
				Anchor: "start", Bold: true,
			}
			// In its own face, which is a hand and not bold.
			if e.chordFace != nil {
				t.Face, t.Bold = e.chordFace.Family, false
			}
			e.lay.Texts = append(e.lay.Texts, t)
		}
	}
	if c.Frame != nil {
		e.drawChordFrame(c.Frame, x, y-chordSize-frameRise)
	}
}

// qualityPart is a stretch of a quality: text, or the sign of an altered
// note.
type qualityPart struct {
	text  string
	glyph string
}

// qualityParts divides a quality into its text and its signs.
//
// A sign is a b, #, ♭ or ♯ written immediately before a number — the ♭5 of
// "m7b5", the ♯11 of "maj7#11", the ♭9 inside the brackets of "13(b9)".
// Nothing else is one: the b of "sub" or an "add" has no number after it,
// and the root's own accidental was taken off before the quality began.
func qualityParts(q string) []qualityPart {
	var out []qualityPart
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			out = append(out, qualityPart{text: text.String()})
			text.Reset()
		}
	}
	r := []rune(q)
	for i := 0; i < len(r); i++ {
		glyph := ""
		switch r[i] {
		case 'b', '♭':
			glyph = "accidentalFlat"
		case '#', '♯':
			glyph = "accidentalSharp"
		}
		if glyph != "" && i+1 < len(r) && r[i+1] >= '1' && r[i+1] <= '9' {
			flush()
			out = append(out, qualityPart{glyph: glyph})
			continue
		}
		text.WriteRune(r[i])
	}
	flush()
	return out
}

// splitRoot separates a root's letter from its accidental, so the accidental
// can be set as the sign it is.
func splitRoot(s string) (letter, accidental string) {
	if s == "" {
		return "", ""
	}
	r := []rune(s)
	letter = string(r[0])
	if len(r) > 1 {
		accidental = string(r[1:])
	}
	return letter, accidental
}

func accidentalGlyphFor(s string) string {
	switch s {
	case "b", "♭":
		return "accidentalFlat"
	case "#", "♯":
		return "accidentalSharp"
	case "bb", "♭♭":
		return "accidentalDoubleFlat"
	case "##", "x", "♯♯":
		return "accidentalDoubleSharp"
	case "=", "♮":
		return "accidentalNatural"
	}
	return "accidentalNatural"
}

// drawChordFrame draws the fingering diagram, with its bottom at y.
func (e *engraver) drawChordFrame(f *model.ChordFrame, x, bottom float64) {
	strings := len(f.Frets)
	if strings == 0 {
		strings = 6
	}
	t := e.opt.Defaults.StaffLineThickness
	top := bottom - frameHeight
	stepX := frameWidth / float64(strings-1)
	stepY := frameHeight / frameFrets

	// The nut is drawn heavy when the diagram starts at the first fret, which
	// is what says "this is the top of the neck" without a number beside it.
	nut := t
	if f.FirstFret <= 1 {
		nut = t * 4
	}
	e.lay.Lines = append(e.lay.Lines,
		Line{X1: x, Y1: top, X2: x + frameWidth, Y2: top, Thickness: nut})
	for i := 1; i <= frameFrets; i++ {
		y := top + float64(i)*stepY
		e.lay.Lines = append(e.lay.Lines,
			Line{X1: x, Y1: y, X2: x + frameWidth, Y2: y, Thickness: t})
	}
	for i := 0; i < strings; i++ {
		sx := x + float64(i)*stepX
		e.lay.Lines = append(e.lay.Lines,
			Line{X1: sx, Y1: top, X2: sx, Y2: bottom, Thickness: t})
	}

	// A chord up the neck says which fret it starts at, rather than being
	// drawn with eleven empty frets above it.
	if f.FirstFret > 1 {
		e.lay.Texts = append(e.lay.Texts, Text{
			S: itoa(f.FirstFret) + "fr", X: x + frameWidth + 0.35,
			Y: top + stepY*0.8, Size: 1.3, Anchor: "start",
		})
	}

	// A barre: one finger across several strings, drawn as the bar it is.
	if f.Barre > 0 {
		row := f.Barre - maxInt(f.FirstFret, 1)
		if row >= 0 && row < frameFrets {
			y := top + (float64(row)+0.5)*stepY
			from, to := f.BarreFrom, f.BarreTo
			if to <= from {
				from, to = 0, strings-1
			}
			e.lay.Lines = append(e.lay.Lines, Line{
				X1: x + float64(from)*stepX, Y1: y,
				X2: x + float64(to)*stepX, Y2: y,
				Thickness: frameDot * 1.8,
			})
		}
	}

	for i, fret := range f.Frets {
		sx := x + float64(i)*stepX
		switch {
		case fret < 0:
			// Not played: a cross above the nut, drawn rather than typed.
			// The character for it is not in the encodings a PDF's built-in
			// fonts use, so a typed one prints as a question mark over the
			// string — which is what it did.
			const d = 0.3
			cy := top - 0.62
			e.lay.Lines = append(e.lay.Lines,
				Line{X1: sx - d, Y1: cy - d, X2: sx + d, Y2: cy + d, Thickness: t * 1.6},
				Line{X1: sx - d, Y1: cy + d, X2: sx + d, Y2: cy - d, Thickness: t * 1.6})
		case fret == 0:
			// Open: a ring above the nut.
			e.lay.Circles = append(e.lay.Circles, Circle{
				X: sx, Y: top - 0.62, Radius: 0.3, Thickness: t * 1.6,
			})
		default:
			row := fret - maxInt(f.FirstFret, 1)
			if row < 0 || row >= frameFrets {
				continue
			}
			if f.Barre == fret {
				continue // already drawn as part of the barre
			}
			y := top + (float64(row)+0.5)*stepY
			e.lay.Circles = append(e.lay.Circles, Circle{
				X: sx, Y: y, Radius: frameDot, Filled: true,
			})
		}
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// chordLenders are the chord staves of the score that are not drawn in this
// engraving: a part leaves out every staff that is not its own, and a
// chord staff can be hidden in the score. Their chord symbols are printed
// over the top staff of each system instead. See model.Part.ChordStaff.
func (e *engraver) chordLenders() []*model.Part {
	if e.lendersKnown {
		return e.lenders
	}
	e.lendersKnown = true
	for _, p := range e.score.Parts {
		if p.ChordStaff && p.Hidden && !p.Mirrors() {
			e.lenders = append(e.lenders, p)
		}
	}
	return e.lenders
}

// borrowChords queues, over the top staff of a system, the chord symbols
// the chord staves not drawn here have in this bar.
//
// Each goes at its own moment of the bar: over the note of this staff
// that starts there, and between two notes in proportion where none does
// — a horn holding a whole note under two changes still reads both, each
// over the beat it falls on. Where this staff already has a chord symbol
// of its own at that moment, its own is the one printed.
func (e *engraver) borrowChords(part *model.Part, b measureBox, items []*placed, end float64) {
	if part != e.borrower || e.staffMirrors {
		return
	}
	lenders := e.chordLenders()
	if len(lenders) == 0 {
		return
	}
	key := func(d model.Duration) int64 { return int64(math.Round(d.Float() * 1e6)) }
	taken := map[int64]bool{}
	for _, p := range items {
		if m := p.marks(); m != nil && m.Chord != nil {
			taken[key(p.start)] = true
		}
	}
	bar := e.score.MeasureDuration(b.index)
	for _, l := range lenders {
		if l == part || b.index >= len(l.Measures) {
			continue
		}
		for _, v := range l.Measures[b.index].Voices {
			if v == nil {
				continue
			}
			at := model.Duration{Num: 0, Den: 1}
			for _, el := range v.Elements {
				if mk := marksOf(el); mk != nil && mk.Chord != nil && !taken[key(at)] {
					taken[key(at)] = true
					e.chordRow = append(e.chordRow, pendingChord{
						c: mk.Chord, x: e.chordTimeX(items, at, bar, end),
						part: e.partIndex, measure: b.index, ref: -1,
						borrowed: true,
					})
				}
				at = at.Add(el.Duration())
			}
		}
	}
}

// chordTimeX is where a chord symbol falling at a moment of the bar starts:
// where the note that begins there starts, as a staff's own symbol does,
// and in proportion between two notes where none begins there.
func (e *engraver) chordTimeX(items []*placed, at, bar model.Duration, end float64) float64 {
	for _, p := range items {
		if p.symbol == nil && p.start.Cmp(at) == 0 {
			if p.fullBar {
				return p.beatX
			}
			return p.x
		}
	}
	return e.figureTime(items, at, bar, end) - e.noteheadWidth(model.Quarter)/2
}

// lentChordRoom is how wide a bar of the top staff has to be to print the
// chords lent to it by the chord staves not drawn here, each at its own
// moment of the bar and clear of the next.
//
// A lent chord is placed by when it falls, so the bar is wide enough when
// the stretch of it from one chord's moment to the next holds that chord:
// the bar is the widest of those stretches, scaled up to the whole bar.
// Nothing where nothing is lent.
func (e *engraver) lentChordRoom(top *model.Part, mi int) float64 {
	lenders := e.chordLenders()
	if len(lenders) == 0 || top.Mirrors() {
		return 0
	}
	bar := e.score.MeasureDuration(mi).Float()
	if bar <= 0 {
		return 0
	}
	type lent struct{ at, width float64 }
	var row []lent
	seen := map[int64]bool{}
	for _, l := range lenders {
		if l == top || mi >= len(l.Measures) {
			continue
		}
		for _, v := range l.Measures[mi].Voices {
			if v == nil {
				continue
			}
			at := 0.0
			for _, el := range v.Elements {
				if mk := marksOf(el); mk != nil && mk.Chord != nil {
					key := int64(math.Round(at * 1e6))
					if !seen[key] {
						seen[key] = true
						row = append(row, lent{at, e.chordWidth(mk.Chord)})
					}
				}
				at += el.Duration().Float()
			}
		}
	}
	if len(row) == 0 {
		return 0
	}
	sort.Slice(row, func(i, j int) bool { return row[i].at < row[j].at })
	need := 0.0
	for i, c := range row {
		next := bar
		if i+1 < len(row) {
			next = row[i+1].at
		}
		span := next - c.at
		if span <= 1e-9 {
			continue
		}
		if w := (c.width + chordSymbolGap) * bar / span; w > need {
			need = w
		}
	}
	// And the air at the head of the bar before its first note, which the
	// bar's own spacing leaves and the chord at its first beat starts from.
	return need + e.opt.Spacings.AfterBarline
}
