/*
 * pdf.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Package pdf renders an engraved layout to a PDF file.
//
// This is the counterpart of render/svg and works the same way: the layout
// holds lines, curves, glyphs and text in staff spaces, and this turns them
// into a file. Nothing is decided here that the engraver has not already
// decided — a renderer that made spacing decisions would be a second engraver
// with different opinions, and a score would print differently from how it
// looks on screen.
//
// Two things the SVG renderer does not have to think about:
//
// PDF's origin is the bottom left corner and y grows upwards; a score is laid
// out from the top down. Every y is flipped once, here, rather than the
// layout being expressed twice.
//
// A PDF has pages. The layout is one tall drawing, so it is cut into pages
// between systems — never through one, which is what Layout.Systems is for.
package pdf

import (
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/brand"
	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/pdf"
	"github.com/stricaud/gscore/internal/smufl"
	"github.com/stricaud/gscore/internal/symbol"
)

// Options control one rendering.
type Options struct {
	// StaffSpace is how big one staff space is, in points. Engravers measure
	// type size by the distance between two staff lines; 7 points is about
	// what a printed part uses and 5 is a pocket score.
	StaffSpace float64

	// Page size and margins, in points.
	PageWidth, PageHeight   float64
	MarginLeft, MarginRight float64
	MarginTop, MarginBottom float64

	// Symbols resolves the names the music font does not carry.
	Symbols *symbol.Registry

	// Cover is a picture printed as the first page of the document, and
	// Stamp one printed along the foot of its last page. Both are nil in
	// nearly every score. See artwork.go.
	//
	// Options and not the layout, because neither is music: the engraver
	// does not know they exist, nothing on the screen shows them, and a
	// score exported as SVG or opened in the editor is the music alone.
	Cover *model.Artwork
	Stamp *model.Artwork

	// OmitCover leaves the cover out of this one export, for a score that
	// has one.
	//
	// A cover is wanted when the PDF is the thing somebody is handed, and
	// unwanted when it is a working copy — read at a stand, marked up, sent
	// to be looked over — and which of the two an export is is not
	// something the score can know. The alternative is taking the cover out
	// of the score to get a PDF without one and putting it back afterwards,
	// which is editing the piece to change how one copy of it prints.
	//
	// Only the cover, because only the cover is a page of its own. The
	// stamp sits in the bottom margin, out of the way of the music.
	OmitCover bool

	// Title, Author and Subject go in the document's own properties, which is
	// what a library or a file manager shows.
	Title, Author, Subject string

	// Label names this piece in the top margin of its first page, beside
	// the maker's mark.
	//
	// For a part. A score is read whole and says whose it is on its title
	// page, but a part is pulled out of the document and handed to one
	// player — printed on its own, photographed on its own, mailed on its
	// own — and a sheet of music with no instrument on it is a sheet
	// somebody has to play a bar of to identify. Setting it where the eye
	// lands first, rather than only under the title, is what a publisher
	// does for the same reason.
	//
	// It also says this piece is shared by itself, so its first page
	// carries the maker's mark whether or not it is the first page of the
	// document.
	Label string

	// Copyright is the line the first page of the piece carries at its foot:
	// "© Brinsley Morrison 2022". Set by Fit, from the score.
	Copyright string

	// PageNumbers writes "2/5" along the foot of each page.
	//
	// Counted within this piece and not across the document: a part is
	// four pages, and the player holding it needs to know they have all
	// four of theirs, not that they are holding sheets 23 to 26 of
	// something. A single-page piece is not numbered at all — "1/1" tells
	// nobody anything.
	PageNumbers bool
}

// DefaultOptions is A4 with the margins a part is usually printed with.
func DefaultOptions() Options {
	return Options{
		StaffSpace:   6.2,
		PageWidth:    float64(pdf.A4Width),
		PageHeight:   float64(pdf.A4Height),
		MarginLeft:   48,
		MarginRight:  40,
		MarginTop:    46,
		MarginBottom: 46,
		Title:        "",
	}
}

// Letter returns the same thing on US paper.
func Letter() Options {
	o := DefaultOptions()
	o.PageWidth = float64(pdf.LetterWidth)
	o.PageHeight = float64(pdf.LetterHeight)
	return o
}

// Landscape turns the paper on its side.
//
// A conductor's score is what it is for. Twelve staves to a system want a
// page that is wide rather than tall: upright, a full score either runs at a
// type size nobody can read across a pit or spills two systems onto three
// pages. The same is true of a single long line of music, which on an upright
// page spends half the sheet on margins.
//
// Turning the paper is all this does. How wide a system may be then follows
// from the paper, because LineWidth is asked rather than assumed.
func (o Options) Landscape() Options {
	if o.PageWidth < o.PageHeight {
		o.PageWidth, o.PageHeight = o.PageHeight, o.PageWidth
	}
	return o
}

// LineWidth is how much room a system has on this paper, in staff spaces,
// which is what the engraver needs telling before it lays anything out.
//
// Only the page setup knows it. The same score is engraved differently on A4
// upright, on A4 turned on its side and at a pocket score's type size, and a
// constant could only ever be right for one of the three — asked for a staff
// space of twelve, the engraver drew a system wider than the sheet and the
// music ran off the edge.
//
// The whole width between the page margins. The engraver keeps a blank
// border of its own at each side of the music, but on paper that border is
// left off (see Layout.Inset): the margins somebody set for the page are
// where the music starts and stops, not where a second margin starts.
func (o Options) LineWidth(sp engrave.Spacings) float64 {
	space := o.StaffSpace
	if space <= 0 {
		space = DefaultOptions().StaffSpace
	}
	w := (o.PageWidth - o.MarginLeft - o.MarginRight) / space
	// A system narrower than this is not a system. Rather than engrave
	// something impossible, print it too wide and let the page say so.
	if w < 12 {
		w = 12
	}
	return w
}

// Render writes one layout as a PDF.
func Render(w io.Writer, lay *engrave.Layout, opt Options) error {
	doc := pdf.New()
	doc.Title = opt.Title
	doc.Author = opt.Author
	doc.Subject = opt.Subject
	doc.Creator = brand.Name

	r := &renderer{doc: doc, lay: lay, opt: opt, s: pdf.Point(opt.StaffSpace),
		first: true, last: true}

	if err := r.fonts(); err != nil {
		return err
	}
	r.text = doc.Standard(pdf.Times)
	r.textBold = doc.Standard(pdf.TimesBold)
	r.textItalic = doc.Standard(pdf.TimesItalic)
	r.textBoldItalic = doc.Standard(pdf.TimesBoldItalic)

	// Before the music, because it is the first page.
	coverPage(doc, opt)
	r.run()
	return doc.Write(w)
}

// Section is one piece of a document: a drawing and the paper it goes on.
//
// The paper belongs to the piece and not to the document, because the pieces
// are not the same kind of thing. A conductor's score of seventeen staves is
// set small, and on its side if that is what holds it; the flute part behind
// it is one staff and belongs upright at a size somebody can read from a
// stand. Printing both at the score's settings is how a part comes out at
// three and a half points, which is what used to happen.
type Section struct {
	Layout *engrave.Layout
	Opt    Options
}

// RenderAll writes several layouts into one PDF, each starting a new page,
// all on the same paper.
//
// This is what a tune book is: forty exercises are forty layouts and one
// document, not forty files.
func RenderAll(w io.Writer, layouts []*engrave.Layout, opt Options) error {
	secs := make([]Section, 0, len(layouts))
	for _, lay := range layouts {
		secs = append(secs, Section{Layout: lay, Opt: opt})
	}
	return RenderSections(w, secs)
}

// RenderSections writes several pieces into one PDF, each on its own paper.
//
// This is how a score and its parts are printed together: the conductor's
// copy, then one part per player, each set the way that piece wants to be.
func RenderSections(w io.Writer, secs []Section) error {
	if len(secs) == 0 {
		return nil
	}
	doc := pdf.New()
	doc.Title = secs[0].Opt.Title
	doc.Author = secs[0].Opt.Author
	doc.Subject = secs[0].Opt.Subject
	doc.Creator = brand.Name

	// One cover for the document, taken from the first section: a score and
	// its parts are one PDF, and a cover before each part is a cover in the
	// middle of the music.
	coverPage(doc, secs[0].Opt)
	for i, sec := range secs {
		r := &renderer{doc: doc, lay: sec.Layout, opt: sec.Opt,
			s:     pdf.Point(sec.Opt.StaffSpace),
			first: i == 0, last: i == len(secs)-1}
		if err := r.fonts(); err != nil {
			return err
		}
		r.text = doc.Standard(pdf.Times)
		r.textBold = doc.Standard(pdf.TimesBold)
		r.textItalic = doc.Standard(pdf.TimesItalic)
		r.textBoldItalic = doc.Standard(pdf.TimesBoldItalic)
		r.run()
	}
	return doc.Write(w)
}

type renderer struct {
	doc *pdf.Doc
	lay *engrave.Layout
	opt Options
	s   pdf.Point // points per staff space

	music *pdf.Font
	// chord is the face chord symbols are set in, where it is one of
	// their own: Petaluma Script. Nil for Times.
	chord          *pdf.Font
	text           *pdf.Font
	textBold       *pdf.Font
	textItalic     *pdf.Font
	textBoldItalic *pdf.Font

	page *pdf.Page
	// offset is how far down the layout this page starts, in staff spaces.
	offset float64
	// shifts are how far each system on this page is moved down to spread
	// them to its foot, from the height in the drawing it begins at. Empty
	// on a page that is not spread. See spreadShifts.
	shifts []shift
	// first says this renderer draws the first page of the document, which
	// is the one that carries the maker's mark. A book of tunes is many
	// layouts and one document, so it is the document's first page that
	// counts, not each layout's.
	first bool
	// baseTop and baseBottom are the document's own top and bottom
	// margins, in points. A page whose rule gives it margins of its own is
	// drawn with those in r.opt, and these are what the other pages have.
	// See marginsAt. Only where based says they were set: a renderer that
	// only cuts pages, as Fit's does, leaves r.opt as it is and its
	// margins are the document's.
	baseTop, baseBottom float64
	based               bool
	// flat says the options are a stand-in in staff spaces — see Bands —
	// which have no millimetres to set a page's own margins in.
	flat bool
	// last says this renderer draws the last of the document's sections,
	// so that its last page is the document's last and is the one the
	// stamp goes on. A score and its parts are one document, and a stamp
	// after every part is not a stamp at the end.
	last bool
}

// run cuts the layout into pages and draws each one.
func (r *renderer) run() {
	// The mark goes on the first page of the document, and on the first
	// page of anything that will be shared on its own.
	first := r.first || r.opt.Label != ""
	r.baseTop, r.baseBottom, r.based = r.opt.MarginTop, r.opt.MarginBottom, true
	defer func() { r.opt.MarginTop, r.opt.MarginBottom = r.baseTop, r.baseBottom }()
	bands := r.pages()
	for n, band := range bands {
		r.offset = band.top
		r.shifts = r.spreadShifts(band)
		// The page's own top and bottom, where its rule says: everything
		// drawn on it — the music, the number at its foot, the mark at its
		// head — is placed against them.
		r.opt.MarginTop, r.opt.MarginBottom = r.marginsAt(band.top)
		r.page = r.doc.NewPage(pdf.Point(r.opt.PageWidth), pdf.Point(r.opt.PageHeight))
		r.page.SetGray(0)
		if first {
			r.stamp()
			r.label()
			first = false
		}

		// Nothing from the next page's systems may bleed into this one. The
		// clip is the band, not the page: a stem or a slur is allowed to
		// reach a little past what it belongs to, and without this the
		// system that starts the next page is drawn across the bottom of
		// this one.
		r.page.Save()
		// Tight at the bottom. The band already ends where the next system's
		// own territory begins, so any slack there is room for that system's
		// rehearsal marks to print along the foot of this page.
		top := r.y(band.top) + r.s*0.5
		bottom := r.y(band.bottom) - r.s*0.25
		r.page.Clip(0, bottom, pdf.Point(r.opt.PageWidth), top-bottom)
		r.draw(band.top, band.bottom)
		r.page.Restore()
		r.pageNumber(n+1, len(bands))
		if n == 0 {
			r.copyright(len(bands))
		}
		// The foot of the document's last page, which is where a printer
		// puts a block of their own.
		if r.last && n == len(bands)-1 {
			r.footStamp()
		}
		r.page.Close()
	}
}

// How the mascot is stamped on a page.
const (
	// stampSize is the box he is drawn in, in points: a square, with the
	// drawing fitted inside it and its proportions kept.
	//
	// Eleven millimetres. Big enough to be recognised across a desk, small
	// enough to stay a maker's mark in the margin rather than something
	// printed on somebody else's music — and small enough that the music
	// keeps nearly all the page it had.
	stampSize = 32
	// stampGap is the air around him: between the stamp and the paper's
	// edge above, and between the stamp and the music below. Twice this and
	// the stamp itself have to fit the top margin, or he is drawn smaller.
	stampGap = 6
)

// numberSize is the type a page number is set in, in points.
const numberSize = 10

// pageNumber writes which sheet this is, along the foot of the page.
//
// Centred, because that is where a reader's eye goes for it and because a
// part is as often photocopied two-up as printed: a number in a corner ends
// up in the gutter or trimmed off, and one in the middle does not.
func (r *renderer) pageNumber(n, total int) {
	if !r.opt.PageNumbers || total < 2 {
		return
	}
	s := strconv.Itoa(n) + "/" + strconv.Itoa(total)
	w := float64(r.page.TextWidth(r.text, pdf.Point(numberSize), s))
	// Halfway down the bottom margin, under the music and clear of it.
	baseline := r.opt.MarginBottom/2 - numberSize*0.36
	r.page.Text(r.text, pdf.Point(numberSize),
		pdf.Point((r.opt.PageWidth-w)/2), pdf.Point(baseline), s)
}

// copyright writes the score's copyright along the foot of its first page,
// centred, over where the page number goes: the place a published score
// prints it, and the one place it is looked for.
//
// Within the page margins, wrapped onto as many lines as it takes and set
// smaller where the margin has not the room for them at full size. Drawn as
// one line, a long notice — an edition, its sources and its licence — ran
// off both edges of the paper.
func (r *renderer) copyright(total int) {
	c := strings.Join(strings.Fields(r.opt.Copyright), " ")
	if c == "" {
		return
	}
	width := r.opt.PageWidth - r.opt.MarginLeft - r.opt.MarginRight
	if width <= 0 {
		width = r.opt.PageWidth
	}
	// The room it has: from just under the music down to just over the
	// page number, or to near the edge of the paper where there is none.
	top := r.opt.MarginBottom - 2
	bottom := 6.0
	if r.opt.PageNumbers && total >= 2 {
		bottom = r.opt.MarginBottom/2 - numberSize*0.36 + numberSize*0.75 + 2
	}
	room := top - bottom

	size, lines := copyrightSmallest, []string(nil)
	for s := float64(numberSize); s >= copyrightSmallest; s -= 0.5 {
		lines = r.wrap(c, s, width)
		if float64(len(lines))*s*copyrightLeading <= room {
			size = s
			break
		}
		size = s
	}
	baseline := top - size*0.75
	for _, line := range lines {
		w := float64(r.page.TextWidth(r.text, pdf.Point(size), line))
		r.page.Text(r.text, pdf.Point(size),
			pdf.Point((r.opt.PageWidth-w)/2), pdf.Point(baseline), line)
		baseline -= size * copyrightLeading
	}
}

// copyrightSmallest is as small as a copyright notice is set, in points,
// and copyrightLeading is its line spacing, as a share of the type size.
const (
	copyrightSmallest = 5.0
	copyrightLeading  = 1.15
)

// wrap breaks words into lines no wider than width at this size. A word
// wider than the line on its own has a line to itself.
func (r *renderer) wrap(text string, size, width float64) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		try := word
		if line != "" {
			try = line + " " + word
		}
		if line != "" && float64(r.page.TextWidth(r.text, pdf.Point(size), try)) > width {
			lines = append(lines, line)
			line = word
			continue
		}
		line = try
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// labelSize is the type an instrument's name is set in, in points.
//
// Large enough to read across a music stand without looking for it, small
// enough to stay a label in the margin: it is not a title, and the title is
// already on the page under it.
const labelSize = 13

// label writes whose part this is, in the top margin to the right of the
// mark.
func (r *renderer) label() {
	if r.opt.Label == "" {
		return
	}
	left, top, box := r.stampRect()
	// To the right of the mark, on its own middle line, so the two read as
	// one line rather than as a drawing with something written over it.
	x := left
	middle := r.opt.PageHeight - r.opt.MarginTop/2
	if box > 0 {
		x += box + stampGap*2
		middle = top - box/2
	}
	// Text is drawn from its baseline, which sits about a third of the type
	// size below the middle of a capital.
	r.page.Text(r.textBold, pdf.Point(labelSize),
		pdf.Point(x), pdf.Point(middle-labelSize*0.36), r.opt.Label)
}

// stampRect is where the mark is drawn and how big: its left edge, its top
// edge, and the side of the square it is fitted into. A box of zero means
// the margin has no room for it.
//
// Shared with label, which has to stand to the right of it and on its line.
func (r *renderer) stampRect() (left, top, box float64) {
	box = float64(stampSize)
	if room := r.opt.MarginTop - 2*stampGap; box > room {
		box = room
	}
	if box < 6 {
		return r.opt.MarginLeft, 0, 0
	}
	// Centred in the margin: the air left over shared above and below. The
	// box was once taken off a second time, which set his top edge where
	// his bottom edge belonged and hung him a whole box lower, half of him
	// below the margin, where a tempo mark over the first bar ran into
	// him.
	return r.opt.MarginLeft, r.opt.PageHeight - (r.opt.MarginTop-box)/2, box
}

// stamp prints Gilbert in the top left of the first page.
//
// The first page only. It says who made the thing, which is said once: on
// every sheet it stops being a maker's mark and becomes something printed
// over somebody else's music, and a score is mostly not its first page.
//
// He is drawn, not placed: the outlines go onto the paper at whatever
// resolution prints them, where a bitmap would be fixed at its own and go
// soft the moment it is printed larger than it was drawn.
//
// He goes in the margin, and never into the music: on paper with a margin
// too narrow to hold him he is drawn smaller rather than over the top
// staff.
func (r *renderer) stamp() {
	d, err := brand.GilbertDrawing()
	if err != nil || d == nil || len(d.Shapes) == 0 {
		return // a logo that will not read is not worth failing a score for
	}
	side := math.Max(d.Width, d.Height)
	if side <= 0 {
		return
	}
	left, top, box := r.stampRect()
	if box == 0 {
		return // a margin with no room in it gets no mark
	}
	s := box / side

	// SVG measures down the page and PDF measures up it, so y is turned
	// over here — once, in the one place that knows both.
	x := func(v float64) pdf.Point { return pdf.Point(left + v*s) }
	y := func(v float64) pdf.Point { return pdf.Point(top - v*s) }

	r.page.Save()
	for _, sh := range d.Shapes {
		if sh.Fill != nil {
			r.page.SetFillRGB(sh.Fill.R, sh.Fill.G, sh.Fill.B)
		}
		if sh.Stroke != nil {
			r.page.SetStrokeRGB(sh.Stroke.R, sh.Stroke.G, sh.Stroke.B)
			r.page.SetLineWidth(sh.StrokeWidth * s)
		}
		for _, op := range sh.Ops {
			switch op.Kind {
			case 'm':
				r.page.Begin(x(op.P[0]), y(op.P[1]))
			case 'l':
				r.page.LineTo(x(op.P[0]), y(op.P[1]))
			case 'c':
				r.page.CurveTo(x(op.P[0]), y(op.P[1]), x(op.P[2]), y(op.P[3]),
					x(op.P[4]), y(op.P[5]))
			case 'z':
				r.page.ClosePath()
			}
		}
		r.page.Paint(sh.Fill != nil, sh.Stroke != nil)
	}
	r.page.Restore()
	// The music is drawn in black, and the drawing was not.
	r.page.SetGray(0)
}

// band is one page's worth of the layout, in staff spaces.
type band struct{ top, bottom float64 }

// Band is a stretch of a drawing that goes on one page, in staff spaces.
//
// Systems are where each system on it begins, top first, and Gap how much
// further apart they are set than drawn: nothing on a page packed at the
// top, and on a page spread to its foot the room that leaves shared out
// between them. See spreadShifts.
//
// MarginTop and MarginBottom are the page's margins, in points: the
// document's, or the ones its page rule gives it. See model.PageRule.
type Band struct {
	Top, Bottom             float64
	Systems                 []float64
	Gap                     float64
	MarginTop, MarginBottom float64
}

// Bands cuts a layout into the pieces that each go on one page, where a
// page holds `usable` staff spaces of height.
//
// Exported because the printed page needs the same cuts. A browser handed
// the whole drawing breaks it wherever the paper runs out, which is through
// the middle of a staff — so the print page asks for these and puts each
// one on a sheet of its own, and what comes out of the printer is what
// comes out of the PDF.
//
// Every page the same height: the margins a page rule gives one page are
// not seen. See PageBands, which has the paper to see them on.
func Bands(lay *engrave.Layout, usable float64) []Band {
	r := &renderer{lay: lay, flat: true, opt: Options{
		PageHeight: usable, StaffSpace: 1,
	}}
	return r.bands()
}

// PageBands is Bands on the paper itself: the options the layout is
// printed with, so that a page with margins of its own is cut to them.
func PageBands(lay *engrave.Layout, opt Options) []Band {
	return (&renderer{lay: lay, opt: opt}).bands()
}

func (r *renderer) bands() []Band {
	var out []Band
	for _, b := range r.pages() {
		bd := Band{Top: b.top, Bottom: b.bottom}
		bd.MarginTop, bd.MarginBottom = r.marginsAt(b.top)
		for _, sys := range r.systemsIn(b) {
			bd.Systems = append(bd.Systems, sys.Top)
		}
		if sh := r.spreadShifts(b); len(sh) > 0 {
			bd.Gap = sh[0].by
		}
		out = append(out, bd)
	}
	return out
}

// shift is how far the systems from one height of the drawing down are
// moved on the page.
type shift struct{ at, by float64 }

// shiftAt is how far a height of the drawing is moved on the page: by the
// last system beginning at or above it.
func shiftAt(shifts []shift, v float64) float64 {
	by := 0.0
	for _, s := range shifts {
		if v+1e-6 < s.at {
			break
		}
		by = s.by
	}
	return by
}

// firstFrom is the first system that begins at a height of the drawing or
// below it, which is the one a page beginning there begins with.
func (r *renderer) firstFrom(top float64) (engrave.SystemPos, bool) {
	for _, sys := range r.lay.Systems {
		if sys.Top >= top-0.6 {
			return sys, true
		}
	}
	return engrave.SystemPos{}, false
}

// marginsAt is the top and bottom margins, in points, of the page that
// begins at a height of the drawing: its rule's where it gives them, the
// document's where not.
func (r *renderer) marginsAt(top float64) (float64, float64) {
	t, b := r.opt.MarginTop, r.opt.MarginBottom
	if r.based {
		t, b = r.baseTop, r.baseBottom
	}
	if r.flat {
		return t, b
	}
	if sys, ok := r.firstFrom(top); ok {
		if m := sys.Pages.MarginTop; m > 0 {
			t = model.MMToPoints(m)
		}
		if m := sys.Pages.MarginBottom; m > 0 {
			b = model.MMToPoints(m)
		}
	}
	return t, b
}

// usableAt is how much of the page beginning at a height of the drawing
// the music may fill, in staff spaces.
func (r *renderer) usableAt(top float64) float64 {
	t, b := r.marginsAt(top)
	u := (r.opt.PageHeight - t - b) / r.opt.StaffSpace
	if u <= 0 {
		u = 1
	}
	return u
}

// systemsIn are the systems that begin on a page.
func (r *renderer) systemsIn(b band) []engrave.SystemPos {
	var out []engrave.SystemPos
	for _, sys := range r.lay.Systems {
		if sys.Top >= b.top-0.6 && sys.Top < b.bottom {
			out = append(out, sys)
		}
	}
	return out
}

// spreadShifts spreads a page's systems down to its foot, where the page
// rule over it says to and its music fills enough of it: the room left
// under the last of them shared out evenly between them all, the first
// staying where it is. See model.PageRule.
//
// Only a page with two systems or more, since one system has nothing to be
// spread from; and never further than the page, so a page that is already
// full is left as it is.
func (r *renderer) spreadShifts(b band) []shift {
	systems := r.systemsIn(b)
	if len(systems) < 2 || !systems[0].Pages.Spread {
		return nil
	}
	usable := r.usableAt(b.top)
	used := systems[len(systems)-1].Bottom - b.top
	room := usable - used
	if room <= 0 || used < systems[0].Pages.Full*usable {
		return nil
	}
	gap := room / float64(len(systems)-1)
	var out []shift
	for i, sys := range systems[1:] {
		out = append(out, shift{at: sys.Top, by: gap * float64(i+1)})
	}
	return out
}

// pages cuts the layout between systems so that none is split in two.
//
// A system that will not fit a page on its own goes on a page of its own and
// overflows, which is better than dropping it: a score with one enormous
// system is a score somebody meant to print on a larger sheet, and saying so
// by printing it is clearer than silently losing a line of music.
func (r *renderer) pages() []band {
	usable := (r.opt.PageHeight - r.opt.MarginTop - r.opt.MarginBottom) / r.opt.StaffSpace
	if usable <= 0 {
		usable = 1
	}

	systems := r.lay.Systems
	if len(systems) == 0 {
		return []band{{r.lay.InsetTop, r.lay.Height}}
	}

	// Where the page may be cut, in order down the drawing.
	//
	// Between systems, always. And inside a system that will not fit a page
	// at any readable size, between its staves: seventeen staves on A4 on
	// its side is not a thing that can be set, and the choice is between
	// printing part of the band and printing a band with its bottom sliced
	// off by the paper's edge.
	// Some cuts are not a choice. A section break is where one movement
	// ends and another begins, and a movement begins on a page of its own:
	// run on, the Presto of the Moonlight sonata started halfway along a
	// system that ends the Allegretto, in another key and another meter.
	//
	// And so is the one a page rule makes: a page begins where one is
	// written, and turns once it holds as many systems as the rule says.
	// See model.PageRule.
	type cut struct {
		at     float64
		forced bool
		system int // the system beginning here, or -1 between staves
	}
	cuts := []cut{}
	for i, sys := range systems {
		if i > 0 {
			cuts = append(cuts, cut{sys.Top, sys.StartsSection || sys.StartsPage, i})
		}
		if sys.Bottom-sys.Top > usable {
			for _, at := range r.staffCuts(sys, usable) {
				cuts = append(cuts, cut{at, false, -1})
			}
		}
	}
	// full says the page from top already holds as many systems as the
	// rule over its first one allows, before system i.
	full := func(top float64, i int) bool {
		first, held := -1, 0
		for j := 0; j < i; j++ {
			if systems[j].Top >= top-0.6 {
				if first < 0 {
					first = j
				}
				held++
			}
		}
		return first >= 0 && systems[first].Pages.Systems > 0 && held >= systems[first].Pages.Systems
	}
	// The drawing ends where the music does, not where its canvas does.
	// The white under the last system is the drawing's own margin and the
	// sheet has one already; counted here it is a page's worth of nothing
	// that a system then has to be turned over for. A part whose last
	// line finished two spaces inside the paper went onto a second page
	// to make room for blank paper.
	end := r.lay.Content
	if end <= 0 || end > r.lay.Height {
		end = r.lay.Height
	}
	cuts = append(cuts, cut{end, false, -1})
	sort.Slice(cuts, func(a, b int) bool { return cuts[a].at < cuts[b].at })

	var out []band
	// The first page starts at the top of the drawing, because the title
	// block sits above the first system and belongs with it — less the
	// engraver's own border, which the page margin stands in for.
	top := r.lay.InsetTop
	if top >= end {
		top = 0
	}
	prev := top
	for _, c := range cuts {
		at := c.at
		// A movement begins a page whether or not the one before it is
		// full.
		if (c.forced || c.system > 0 && full(top, c.system)) && at > top {
			out = append(out, band{top, at - 0.5})
			top, prev = at, at
			continue
		}
		if at-top > r.usableAt(top) {
			if prev <= top {
				// One piece too tall for a page even on its own, and
				// nowhere to cut it. Print it and let it say so.
				prev = at
			}
			// The page ends where the next piece's own territory begins,
			// not where the last one's staff lines stopped: the chord
			// symbols of the system overleaf sit above its staff and would
			// otherwise print along the bottom of this page.
			out = append(out, band{top, prev - 0.5})
			top = prev
		}
		if at-top <= r.usableAt(top) {
			prev = at
		}
	}
	if top < r.lay.Height {
		out = append(out, band{top, r.lay.Height})
	}
	if len(out) == 0 {
		out = append(out, band{r.lay.InsetTop, r.lay.Height})
	}
	return out
}

// staffCuts picks where to divide a system that will not fit one page,
// splitting it between staves and as evenly as it can.
//
// Evenly, because the pages are being printed either way. Ten staves that
// have to go on two pages read better as five and five than as eight and
// two: the reader is turning the page in the middle of a bar whatever
// happens, and two half-empty pages are easier to follow than one crammed
// one and one nearly blank.
//
// Between staves and never through one. A cut through a staff is what the
// paper's edge does on its own, and it is the thing being fixed here.
func (r *renderer) staffCuts(sys engrave.SystemPos, usable float64) []float64 {
	type staff struct{ top, bottom float64 }
	var staves []staff
	seen := map[float64]bool{}
	for _, h := range r.lay.Hits {
		if h.Measure < sys.First || h.Measure > sys.Last || seen[h.StaffTop] {
			continue
		}
		seen[h.StaffTop] = true
		height := h.StaffHeight
		if height <= 0 {
			height = 4
		}
		staves = append(staves, staff{h.StaffTop, h.StaffTop + height})
	}
	if len(staves) < 2 {
		return nil // one staff cannot be divided between two pages
	}
	sort.Slice(staves, func(i, j int) bool { return staves[i].top < staves[j].top })

	// The gaps, which are the only places a cut may fall: midway between
	// what one staff reaches down to and what the next starts at.
	gaps := make([]float64, 0, len(staves)-1)
	for i := 0; i+1 < len(staves); i++ {
		gaps = append(gaps, (staves[i].bottom+staves[i+1].top)/2)
	}

	height := sys.Bottom - sys.Top
	// As many pages as it takes, and then more only if the staves do not
	// divide evenly enough to keep every piece on its page.
	for n := int(math.Ceil(height / usable)); n <= len(gaps)+1; n++ {
		if n < 2 {
			return nil
		}
		cuts := evenCuts(gaps, sys.Top, height, n)
		if fits(cuts, sys.Top, sys.Bottom, usable) {
			return cuts
		}
	}
	// No division of this system fits. Cut at every gap, which is the most
	// that can be done, and the clipping says the rest.
	return gaps
}

// evenCuts chooses n-1 of the available gaps, as near as they come to
// dividing the system into n equal pieces.
func evenCuts(gaps []float64, top, height float64, n int) []float64 {
	used := make(map[int]bool, n)
	cuts := make([]float64, 0, n-1)
	for k := 1; k < n; k++ {
		want := top + height*float64(k)/float64(n)
		best := -1
		for i, at := range gaps {
			if used[i] {
				continue
			}
			if best < 0 || math.Abs(at-want) < math.Abs(gaps[best]-want) {
				best = i
			}
		}
		if best < 0 {
			break
		}
		used[best] = true
		cuts = append(cuts, gaps[best])
	}
	sort.Float64s(cuts)
	return cuts
}

// fits says every piece a set of cuts makes is short enough for a page.
func fits(cuts []float64, top, bottom, usable float64) bool {
	at := top
	for _, c := range cuts {
		if c-at > usable {
			return false
		}
		at = c
	}
	return bottom-at <= usable
}

// x and y convert a point in the layout to one on the page. The flip happens
// here and nowhere else.
//
// The engraver's own border is taken off at the left and above the first
// page, so that the page margins are the margins: see Layout.Inset.
func (r *renderer) x(v float64) pdf.Point {
	return pdf.Point(r.opt.MarginLeft) + pdf.Point(v-r.lay.Inset)*r.s
}

func (r *renderer) y(v float64) pdf.Point {
	return pdf.Point(r.opt.PageHeight-r.opt.MarginTop) - pdf.Point(v-r.offset+shiftAt(r.shifts, v))*r.s
}

// visible says whether something at this height belongs on this page.
func visible(v, top, bottom float64) bool {
	// Generous at both ends: a stem or a slur reaches past the note it
	// belongs to, and clipping decides the rest.
	return v >= top-12 && v <= bottom+12
}

func (r *renderer) draw(top, bottom float64) {
	// What is only filled goes under the music and outlines over it, as
	// on the screen. See svg.writeShapes.
	r.drawShapes(top, bottom, true)
	r.drawLines(top, bottom)
	r.drawQuads(top, bottom)
	r.drawCircles(top, bottom)
	r.drawCurves(top, bottom)
	r.drawShapes(top, bottom, false)
	r.drawGlyphs(top, bottom)
	r.drawTexts(top, bottom)
}

func (r *renderer) drawLines(top, bottom float64) {
	for _, ln := range r.lay.Lines {
		if !visible(ln.Y1, top, bottom) && !visible(ln.Y2, top, bottom) {
			continue
		}
		if ln.Dash > 0 {
			r.page.Dash(pdf.Point(ln.Dash)*r.s, pdf.Point(ln.Dash)*r.s*0.8)
			r.page.SetLineWidth(float64(pdf.Point(ln.Thickness) * r.s))
			r.page.Line(r.x(ln.X1), r.y(ln.Y1), r.x(ln.X2), r.y(ln.Y2))
			r.page.Dash(0, 0)
			continue
		}
		// A horizontal rule — a staff line, a beam, a bracket of a repeat —
		// is drawn as a filled rectangle rather than a stroke. A stroke is
		// centred on its path and rounds to the device grid from the middle;
		// a rectangle lands exactly where it was put, which is what keeps
		// five staff lines evenly spaced at small sizes.
		if ln.Y1 == ln.Y2 {
			h := pdf.Point(ln.Thickness) * r.s
			x1, x2 := r.x(ln.X1), r.x(ln.X2)
			if x2 < x1 {
				x1, x2 = x2, x1
			}
			r.page.Rect(x1, r.y(ln.Y1)-h/2, x2-x1, h)
			continue
		}
		if ln.X1 == ln.X2 {
			w := pdf.Point(ln.Thickness) * r.s
			y1, y2 := r.y(ln.Y1), r.y(ln.Y2)
			if y2 < y1 {
				y1, y2 = y2, y1
			}
			r.page.Rect(r.x(ln.X1)-w/2, y1, w, y2-y1)
			continue
		}
		r.page.SetLineWidth(float64(pdf.Point(ln.Thickness) * r.s))
		r.page.Line(r.x(ln.X1), r.y(ln.Y1), r.x(ln.X2), r.y(ln.Y2))
	}
}

// drawQuads fills the beams.
//
// A beam is a parallelogram with vertical ends, so that it finishes flush
// with the stems it joins. It used to be a thick stroked line, whose caps are
// square to the line rather than vertical — which left a point sticking out
// past the outer stem of every beam that was not level.
func (r *renderer) drawQuads(top, bottom float64) {
	for _, q := range r.lay.Quads {
		shown := false
		for _, y := range q.Y {
			shown = shown || visible(y, top, bottom)
		}
		if !shown {
			continue
		}
		pts := make([]pdf.Point, 0, 8)
		for i := range q.X {
			pts = append(pts, r.x(q.X[i]), r.y(q.Y[i]))
		}
		r.page.Polygon(pts...)
	}
}

// drawShapes draws the drawings made by hand: the fills, which go under the
// music, when fills is set, and everything else otherwise.
func (r *renderer) drawShapes(top, bottom float64, fills bool) {
	for _, sh := range r.lay.Shapes {
		// An area is the editor's, to point at words by: never printed.
		if sh.Beneath != fills || len(sh.X) < 2 || sh.Area {
			continue
		}
		shown := false
		for _, y := range sh.Y {
			shown = shown || visible(y, top, bottom)
		}
		if !shown {
			continue
		}
		r.page.Save()
		r.page.RoundJoins()
		if sh.Transparency > 0 {
			r.page.Alpha(1 - sh.Transparency)
		}
		fill := sh.Fill != ""
		if fill {
			cr, cg, cb, _ := engrave.RGB(sh.Fill)
			r.page.SetFillRGB(cr, cg, cb)
		}
		stroke := sh.Thickness > 0
		if stroke {
			cr, cg, cb, _ := engrave.RGB(sh.Colour)
			r.page.SetStrokeRGB(cr, cg, cb)
			r.page.SetLineWidth(float64(pdf.Point(sh.Thickness) * r.s))
			switch {
			case sh.Dotted:
				r.page.Dots(pdf.Point(sh.Thickness*2.6) * r.s)
			case sh.Dash > 0:
				r.page.Dash(pdf.Point(sh.Dash)*r.s, pdf.Point(sh.Dash*0.7)*r.s)
			default:
				r.page.RoundCaps()
			}
		}
		r.page.Begin(r.x(sh.X[0]), r.y(sh.Y[0]))
		for i := 1; i < len(sh.X); i++ {
			r.page.LineTo(r.x(sh.X[i]), r.y(sh.Y[i]))
		}
		if sh.Closed {
			r.page.ClosePath()
		}
		r.page.Paint(fill, stroke)
		r.page.Restore()
	}
}

func (r *renderer) drawCircles(top, bottom float64) {
	for _, c := range r.lay.Circles {
		if !visible(c.Y, top, bottom) {
			continue
		}
		r.page.Circle(r.x(c.X), r.y(c.Y), pdf.Point(c.Radius)*r.s,
			c.Filled, pdf.Point(c.Thickness)*r.s)
	}
}

func (r *renderer) drawCurves(top, bottom float64) {
	for _, c := range r.lay.Curves {
		if !visible(c.Y1, top, bottom) && !visible(c.Y2, top, bottom) {
			continue
		}
		// A slur or a tie is the shape between two curves, filled, with
		// the outline's own weight for its tips; see engrave.Curve.Blade.
		if outer, inner, line, ok := c.Blade(); ok {
			r.page.Save()
			r.page.RoundJoins()
			r.page.SetLineWidth(float64(pdf.Point(line) * r.s))
			r.page.Begin(r.x(outer[0][0]), r.y(outer[0][1]))
			r.page.CurveTo(r.x(outer[1][0]), r.y(outer[1][1]),
				r.x(outer[2][0]), r.y(outer[2][1]), r.x(outer[3][0]), r.y(outer[3][1]))
			r.page.CurveTo(r.x(inner[2][0]), r.y(inner[2][1]),
				r.x(inner[1][0]), r.y(inner[1][1]), r.x(inner[0][0]), r.y(inner[0][1]))
			r.page.ClosePath()
			r.page.Paint(true, true)
			r.page.Restore()
			continue
		}
		r.page.Quad(r.x(c.X1), r.y(c.Y1), r.x(c.CX), r.y(c.CY),
			r.x(c.X2), r.y(c.Y2), pdf.Point(c.Thickness)*r.s)
	}
}

func (r *renderer) drawGlyphs(top, bottom float64) {
	for _, g := range r.lay.Glyphs {
		if !visible(g.Y, top, bottom) {
			continue
		}
		run, ok := smufl.Glyph(g.Name)
		if !ok {
			r.drawSymbol(g)
			continue
		}
		// A SMuFL glyph is drawn at a type size of four staff spaces: that is
		// the convention the whole standard rests on, and why the same
		// numbers work for every font that follows it.
		size := r.s * 4
		if g.Size > 0 {
			size = pdf.Point(g.Size) * r.s
		}
		// A glyph with a colour of its own — a note coloured by its pitch,
		// a beat mark — is printed in it. Wrapped in a save and a restore so
		// the colour lasts exactly as long as the glyph: set and left, it
		// would run on through every note after it, and a page printed in
		// the colour of whichever glyph happened to be coloured last is a
		// sheet of paper and a cartridge wasted.
		if cr, cg, cb, ok := engrave.RGB(g.Colour); ok {
			r.page.Save()
			r.page.SetFillRGB(cr, cg, cb)
			r.page.Text(r.music, size, r.x(g.X), r.y(g.Y), string(run))
			r.page.Restore()
			continue
		}
		r.page.Text(r.music, size, r.x(g.X), r.y(g.Y), string(run))
	}
}

// drawSymbol places one hand-drawn symbol, which is a grid of pixels rather
// than a glyph.
func (r *renderer) drawSymbol(g engrave.Glyph) {
	if r.opt.Symbols == nil {
		return
	}
	sym, ok := r.opt.Symbols.Lookup(g.Name)
	if !ok {
		return
	}
	if sym.Kind == symbol.FromVector {
		r.drawVectorSymbol(g, sym)
		return
	}
	if sym.Kind != symbol.FromPixels || sym.Pixels == nil {
		return
	}
	px := sym.Pixels
	img := r.doc.Image(g.Name, px.Image())
	if img == nil {
		return
	}
	// How large this one is drawn. A drawing is used in many places and
	// each of them says its own size, so the scale is on the placement
	// and multiplies everything measured from the grid — the size and the
	// origin alike, or a symbol made larger would grow away from the
	// point it was pinned to.
	k := g.ScaleOr1()
	w := pdf.Point(px.WidthInSpaces()*k) * r.s
	h := pdf.Point(px.HeightInSpaces()*k) * r.s
	// The origin is the point in the grid that lands where the symbol was
	// placed. Across, that is a simple shift left; down, the layout measures
	// from the top of the picture and a PDF places images by their bottom
	// corner, so the rest of the height has to be taken off as well.
	x := r.x(g.X) - pdf.Point(px.OriginX*px.PixelSize*k)*r.s
	y := r.y(g.Y) + pdf.Point(px.OriginY*px.PixelSize*k)*r.s - h
	r.page.Image(img, x, y, w, h)
}

// drawVectorSymbol draws a symbol that is an outline.
//
// Printed as an outline rather than as a picture of one, which is the
// whole point of having it as one: it comes out at the printer's own
// resolution instead of at whatever grid it was drawn on.
//
// The path is in staff spaces measured from the symbol's own origin, and
// y increases downward in it as it does everywhere else in the layout —
// so each point goes through the same two functions every other
// coordinate does, and the page's upside-down y is dealt with once, there.
func (r *renderer) drawVectorSymbol(g engrave.Glyph, sym *symbol.Symbol) {
	path, err := symbol.ParsePath(sym.Path)
	if err != nil || len(path) == 0 {
		return
	}
	// The path is measured from the symbol's own origin, so scaling it is
	// scaling the offsets: the point it is pinned to stays where it is and
	// the drawing grows about it.
	k := g.ScaleOr1()
	at := func(p symbol.Point) (pdf.Point, pdf.Point) {
		return r.x(g.X + p.X*k), r.y(g.Y + p.Y*k)
	}
	open := false
	for _, seg := range path {
		switch seg.Kind {
		case symbol.SegMove:
			if open {
				r.page.Paint(true, false)
			}
			x, y := at(seg.P[0])
			r.page.Begin(x, y)
			open = true
		case symbol.SegLine:
			if !open {
				continue
			}
			x, y := at(seg.P[0])
			r.page.LineTo(x, y)
		case symbol.SegCubic:
			if !open {
				continue
			}
			c1x, c1y := at(seg.P[0])
			c2x, c2y := at(seg.P[1])
			x, y := at(seg.P[2])
			r.page.CurveTo(c1x, c1y, c2x, c2y, x, y)
		case symbol.SegClose:
			if open {
				r.page.ClosePath()
			}
		}
	}
	if open {
		r.page.Paint(true, false)
	}
}

// fonts embeds the music font the layout was measured in, and the chord
// symbols' face where they have one. The document holds each once, however
// many sections use it.
func (r *renderer) fonts() error {
	font := smufl.Default()
	if r.lay != nil && r.lay.Font != nil {
		font = r.lay.Font
	}
	music, err := r.doc.Embed(font.Family, font.Data())
	if err != nil {
		return err
	}
	r.music = music
	if r.lay != nil && r.lay.ChordFace != nil {
		chord, err := r.doc.Embed(r.lay.ChordFace.Family, r.lay.ChordFace.Data())
		if err != nil {
			return err
		}
		r.chord = chord
	}
	return nil
}

// face is the one of the four text faces a piece of writing is set in.
func (r *renderer) face(bold, italic bool) *pdf.Font {
	switch {
	case bold && italic:
		return r.textBoldItalic
	case bold:
		return r.textBold
	case italic:
		return r.textItalic
	}
	return r.text
}

// faceIn is the face for a family: the score's own four, or Helvetica's or
// Courier's where a run asks for one. All twelve are faces every reader
// has, so none of them is carried in the file — each is a line in it, and
// only the ones a page uses are written at all.
func (r *renderer) faceIn(family string, bold, italic bool) *pdf.Font {
	var name pdf.StandardFont
	switch family {
	case model.FontSans:
		name = pdf.Helvetica
		switch {
		case bold && italic:
			name = pdf.HelveticaBoldOblique
		case bold:
			name = pdf.HelveticaBold
		case italic:
			name = pdf.HelveticaOblique
		}
	case model.FontMono:
		name = pdf.Courier
		switch {
		case bold && italic:
			name = pdf.CourierBoldOblique
		case bold:
			name = pdf.CourierBold
		case italic:
			name = pdf.CourierOblique
		}
	case "":
		return r.face(bold, italic)
	default:
		// A font the page carries: one a score brought with it, or one
		// gscore brings. Embedded once, however many words are set in it.
		if f := r.lay.Face(family, bold, italic); f != nil {
			key := f.Family
			if f.Bold {
				key += " Bold"
			}
			if f.Italic {
				key += " Italic"
			}
			if font, err := r.doc.Embed(key, f.Data); err == nil {
				return font
			}
		}
		// The chord symbols' face is carried by the layout on its own.
		if r.chord != nil && r.lay.ChordFace != nil && strings.EqualFold(r.lay.ChordFace.Family, family) {
			return r.chord
		}
		return r.face(bold, italic)
	}
	return r.doc.Standard(name)
}

func (r *renderer) drawTexts(top, bottom float64) {
	for _, t := range r.lay.Texts {
		if !visible(t.Y, top, bottom) {
			continue
		}
		// Words measured in a face of their own are printed in it.
		f := r.faceIn(t.Face, t.Bold, t.Italic)
		size := pdf.Point(t.Size) * r.s
		// A line set in more than one style is laid out here rather than
		// by the engraver, because this is where the real widths are: the
		// pieces follow one another exactly, and the line is centred or
		// ranged right by what it actually comes to.
		if len(t.Runs) > 0 {
			var rs []run
			for _, piece := range t.Runs {
				ps := size
				if piece.Size > 0 {
					ps = pdf.Point(piece.Size) * r.s
				}
				face := piece.Face
				if face == "" {
					face = t.Face
				}
				for _, one := range r.split(piece.S, r.faceIn(face, piece.Bold, piece.Italic), ps) {
					one.colour = piece.Colour
					rs = append(rs, one)
				}
			}
			lx := r.x(t.X)
			switch t.Anchor {
			case "middle":
				lx -= r.width(rs) / 2
			case "end":
				lx -= r.width(rs)
			}
			r.drawRuns(rs, lx, r.y(t.Y))
			continue
		}
		// Words with a colour of their own are printed in it, saved and
		// restored around the drawing for the reason the glyphs are: a
		// colour set and left runs on through the rest of the page.
		cr, cg, cb, coloured := engrave.RGB(t.Colour)
		if coloured {
			r.page.Save()
			r.page.SetFillRGB(cr, cg, cb)
		}
		// A line break in a text block — a composer credit over three lines —
		// is drawn as the lines it is.
		for i, line := range strings.Split(t.S, "\n") {
			// Set in runs, so that a flat sign in a staff name is printed as
			// one rather than as the question mark WinAnsi has instead.
			rs := r.split(line, f, size)
			lx := r.x(t.X)
			// PDF has no text-anchor: a string is drawn from where it
			// starts, so centring and right-aligning are done by measuring
			// it first.
			switch t.Anchor {
			case "middle":
				lx -= r.width(rs) / 2
			case "end":
				lx -= r.width(rs)
			}
			r.drawRuns(rs, lx, r.y(t.Y)-pdf.Point(i)*size*1.2)
		}
		if coloured {
			r.page.Restore()
		}
	}
}
