/*
 * musicxml.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Package musicxml reads and writes MusicXML, the interchange format for
// notation.
//
// This is the bridge to MuseScore 4, and to Dorico, Finale and Sibelius with
// it. MuseScore's own .mscz is an internal serialisation that changes between
// releases, so writing it would be a treadmill; MusicXML is a published
// standard that all of them read and write well.
//
// Both the uncompressed .musicxml/.xml form and the zipped .mxl container are
// supported for reading; writing produces the uncompressed form.
package musicxml

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
)

func init() {
	format.RegisterImporter(importer{})
	format.RegisterExporter(exporter{})
	format.RegisterExporter(compressedExporter{})
}

type importer struct{}

func (importer) Name() string         { return "MusicXML" }
func (importer) Extensions() []string { return []string{".musicxml", ".xml", ".mxl"} }

func (importer) Import(r io.Reader) (*model.Score, error) { return Import(r) }

type exporter struct{}

func (exporter) Name() string         { return "MusicXML" }
func (exporter) Extensions() []string { return []string{".musicxml", ".xml"} }

func (exporter) Export(w io.Writer, s *model.Score) error { return Export(w, s) }

// compressedExporter writes the same document in the zip container the
// specification defines. It is a second exporter rather than a flag on the
// first because an exporter is chosen by the name of the file asked for,
// and is handed a writer without being told what that name was.
type compressedExporter struct{}

func (compressedExporter) Name() string         { return "MusicXML (compressed)" }
func (compressedExporter) Extensions() []string { return []string{".mxl"} }

func (compressedExporter) Export(w io.Writer, s *model.Score) error {
	return ExportMXL(w, s)
}

/*
 * The document, as far as gscore models it.
 */

type scorePartwise struct {
	XMLName xml.Name `xml:"score-partwise"`
	Version string   `xml:"version,attr"`
	Work    *work    `xml:"work"`
	// Which movement of the work this file is, and what that movement is
	// called: "Rondeau" in a suite whose work-title is the suite's name.
	MovementNumber string    `xml:"movement-number,omitempty"`
	MovementTitle  string    `xml:"movement-title,omitempty"`
	Ident          *identity `xml:"identification"`
	// What is printed on the first page, as opposed to what the piece is
	// called. A file often says the subtitle and the arranger only here —
	// the specification has nowhere else for either — so a reader that
	// skips credits loses them both.
	Credits  []creditElem `xml:"credit"`
	PartList partList     `xml:"part-list"`
	Parts    []xmlPart    `xml:"part"`
}

type work struct {
	Number string `xml:"work-number,omitempty"`
	Title  string `xml:"work-title,omitempty"`
}

// creditElem is one block of text on the title page, with the type the
// file gives it ("title", "subtitle", "composer", "arranger", "rights").
type creditElem struct {
	Type  []string `xml:"credit-type"`
	Words []string `xml:"credit-words"`
}

// lines is the credit as it is set on the page.
//
// Each <credit-words> is its own line, and a line may carry more of them
// inside it: a credit block naming the composer and the arranger is one
// <credit>, written as two <credit-words> or as one with a newline in it,
// and both mean two lines on the page.
func (c *creditElem) lines() []string {
	var out []string
	for _, w := range c.Words {
		for _, line := range strings.Split(w, "\n") {
			if s := strings.TrimSpace(line); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// text is the whole of a credit on one line, for the parts of it that are
// one thing however they were set — a title, a subtitle.
func (c *creditElem) text() string {
	return strings.Join(c.lines(), " ")
}

type identity struct {
	Creators []creator `xml:"creator"`
	Rights   string    `xml:"rights,omitempty"`
	Encoding *encoding `xml:"encoding,omitempty"`
	// What the music was taken from: the edition, the manuscript.
	Source string `xml:"source,omitempty"`
	// Where an encoder puts what the format has no element for. MuseScore
	// writes the subtitle here.
	Misc []miscField `xml:"miscellaneous>miscellaneous-field,omitempty"`
}

// miscField is one named scrap under <miscellaneous>.
type miscField struct {
	Name  string `xml:"name,attr"`
	Value string `xml:",chardata"`
}

type creator struct {
	Type string `xml:"type,attr"`
	Name string `xml:",chardata"`
}

type encoding struct {
	Software string `xml:"software,omitempty"`
}

// partList is the parts in score order, with the groups that join them.
//
// A group is not an element around the parts it holds: it is a start and a
// stop written between them, and which parts it holds is which of them stand
// between the two. So the list is read and written as one stream, and each
// end of a group remembers how many parts came before it.
type partList struct {
	ScoreParts []scorePart
	Groups     []partGroupAt
}

// partGroupAt is one end of a group, and where in the list it stands: before
// the part with that index.
type partGroupAt struct {
	Before int
	Group  partGroup
}

// partGroup is <part-group>: a bracket or a brace down the left of some
// staves, a name for them, and whether the barlines run through the gaps.
type partGroup struct {
	Number  string `xml:"number,attr,omitempty"`
	Type    string `xml:"type,attr"`
	Name    string `xml:"group-name,omitempty"`
	Symbol  string `xml:"group-symbol,omitempty"`
	Barline string `xml:"group-barline,omitempty"`
}

// MarshalXML writes the parts with the ends of the groups between them.
func (l partList) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	if err := e.EncodeToken(start); err != nil {
		return err
	}
	groups := func(before int) error {
		for _, g := range l.Groups {
			if g.Before != before {
				continue
			}
			if err := e.EncodeElement(g.Group, xml.StartElement{
				Name: xml.Name{Local: "part-group"}}); err != nil {
				return err
			}
		}
		return nil
	}
	for i, sp := range l.ScoreParts {
		if err := groups(i); err != nil {
			return err
		}
		if err := e.EncodeElement(sp, xml.StartElement{
			Name: xml.Name{Local: "score-part"}}); err != nil {
			return err
		}
	}
	if err := groups(len(l.ScoreParts)); err != nil {
		return err
	}
	return e.EncodeToken(start.End())
}

// UnmarshalXML reads the stream back, noting where each group end stood.
func (l *partList) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	for {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "score-part":
				var sp scorePart
				if err := d.DecodeElement(&sp, &t); err != nil {
					return err
				}
				l.ScoreParts = append(l.ScoreParts, sp)
			case "part-group":
				var g partGroup
				if err := d.DecodeElement(&g, &t); err != nil {
					return err
				}
				l.Groups = append(l.Groups, partGroupAt{Before: len(l.ScoreParts), Group: g})
			default:
				if err := d.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			return nil
		}
	}
}

type scorePart struct {
	ID   string `xml:"id,attr"`
	Name string `xml:"part-name"`
	// The short name printed beside the staff on every system after the
	// first: "Cl." for the clarinet.
	Abbreviation string `xml:"part-abbreviation,omitempty"`
	// The instruments the part is played on, which the midi-instrument
	// elements and every <instrument> on a note refer to by id. A drum kit
	// lists one per drum.
	ScoreInsts []scoreInstrument `xml:"score-instrument,omitempty"`
	// A slice, because a drum kit is one part and many instruments: the
	// file lists the bass drum, the snare and each cymbal separately, and
	// every note says which of them it is. Read as one, only the last of
	// them was kept and none of the notes knew what they were.
	MidiInsts []midiInstrument `xml:"midi-instrument,omitempty"`
}

// scoreInstrument is one instrument a part is played on.
type scoreInstrument struct {
	ID   string `xml:"id,attr"`
	Name string `xml:"instrument-name"`
}

// midiInstrument is how MusicXML says what a staff sounds as. The program is
// a General MIDI number, counted from one in the file and from zero
// everywhere else, which is a classic way to be a semitone's worth of wrong.
type midiInstrument struct {
	ID      string `xml:"id,attr"`
	Channel int    `xml:"midi-channel,omitempty"`
	Program int    `xml:"midi-program,omitempty"`
	// Unpitched is the drum this instrument is: a General MIDI percussion
	// key, counted from one like the program, so the bass drum on key 36
	// is written 37.
	Unpitched int `xml:"midi-unpitched,omitempty"`
}

type xmlPart struct {
	ID       string       `xml:"id,attr"`
	Measures []xmlMeasure `xml:"measure"`
}

type attributes struct {
	Divisions int `xml:"divisions,omitempty"`
	// Slices, not one of each: a part writes one signature per staff where
	// its staves differ, and reading only the first gave both hands of a
	// two-key exercise whichever key happened to be written first.
	Keys  []key  `xml:"key,omitempty"`
	Times []time `xml:"time,omitempty"`
	// How many staves this part is written on. A piano part is one part on
	// two staves, not two parts: both hands are one instrument, and the
	// file says so here.
	Staves int `xml:"staves,omitempty"`
	// One per staff, each numbered. A part on a single staff writes one
	// clef with no number at all, which reads as staff one.
	Clefs []clef `xml:"clef,omitempty"`
	// How the staff itself is ruled. The only part of it gscore has
	// anything to do with is the line count: a drum with no pitch is
	// written on one line, and five would be a different instrument.
	Details []staffDetails `xml:"staff-details,omitempty"`
	// What the staff sounds as against what it reads. One per staff where
	// a part's staves differ, numbered like the clefs.
	Transposes []transpose `xml:"transpose,omitempty"`
}

// transpose is the interval from what is written to what is heard: an alto
// saxophone's is five steps and nine semitones down. The notes of such a
// part are in the file as the player reads them, which is how gscore keeps
// them too, so this is all that has to be carried across.
type transpose struct {
	// Which staff of the part. No number means all of them.
	Number   int `xml:"number,attr,omitempty"`
	Diatonic int `xml:"diatonic"`
	// A decimal in the specification, for the instruments tuned between
	// the keys. Read as a whole number it ended the import of the whole
	// file at the first one that was not.
	Chromatic    float64 `xml:"chromatic"`
	OctaveChange int     `xml:"octave-change"`
}

type staffDetails struct {
	Number int  `xml:"number,attr,omitempty"`
	Lines  *int `xml:"staff-lines,omitempty"`
}

type key struct {
	// Which staff of the part it belongs to. A part may carry a different
	// signature on each staff — a harp writing the pedal setting on one
	// hand, an exercise in two keys at once — and the specification says
	// so by numbering them. No number means the whole part.
	Number int    `xml:"number,attr,omitempty"`
	Fifths int    `xml:"fifths"`
	Mode   string `xml:"mode,omitempty"`
}

type time struct {
	// As for a key: which staff, where a part gives its staves different
	// meters. No number means the whole part.
	Number int    `xml:"number,attr,omitempty"`
	Symbol string `xml:"symbol,attr,omitempty"`
	// PrintObject is "no" for a meter that is in force and not drawn: the
	// bars are counted in it and nothing about it reaches the page. It is
	// how a score whose staves are in different meters keeps its barlines
	// where they belong.
	PrintObject string `xml:"print-object,attr,omitempty"`
	// A string, not a number, because the specification says so and because
	// files use it: a composite meter is written "3+2", three beats and two
	// in a bar of five. Read as an int it ended the import of the whole
	// file at the first one.
	Beats string `xml:"beats"`
	Type  int    `xml:"beat-type"`
}

type clef struct {
	Number int    `xml:"number,attr,omitempty"`
	Sign   string `xml:"sign"`
	Line   int    `xml:"line"`
	// OctaveChange is the little 8 over or under the sign: -1 is the
	// treble clef every tenor and every guitarist reads, sounding an
	// octave below what is written.
	OctaveChange int `xml:"clef-octave-change,omitempty"`
}

// staffOf is which staff something belongs to, counted from one. Anything
// that does not say belongs to the first, which is what a part on a single
// staff leaves out everywhere.
func staffOf(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

type direction struct {
	Placement string `xml:"placement,attr,omitempty"`
	// A slice: one <direction> may hold several <direction-type> children
	// and often does. "cresc." and the dashed line that carries it across
	// four bars are two of them under one direction, and a reader that
	// took only the first lost the line — or, where the file wrote the
	// line first, lost the word.
	Types []directionType `xml:"direction-type"`
	// Which staff of the part it is written against: a piano's left hand
	// has its own dynamics.
	Staff int    `xml:"staff,omitempty"`
	Sound *sound `xml:"sound,omitempty"`
}

// A direction's children are searched rather than indexed.
//
// One <direction> may hold several <direction-type>, and which one holds
// what is the file's business: "cresc." and the dashed line under it, a
// metronome mark and the word beside it, a dynamic and the wedge it opens.
// Reaching for a particular one by position is how a reader loses the
// others — and reading the element as a single struct, which is what Go's
// decoder does with repeated elements, keeps only the last of them.

// dynamic is the marking written under this direction, if any.
func (d *direction) dynamic() model.Dynamic {
	for i := range d.Types {
		if dy := d.Types[i].Dynamics; dy != nil {
			if v := dy.get(); v != model.DynamicNone {
				return v
			}
		}
	}
	return model.DynamicNone
}

// metronome is the printed speed, if one is written here.
func (d *direction) metronome() *metronome {
	for i := range d.Types {
		if m := d.Types[i].Metronome; m != nil {
			return m
		}
	}
	return nil
}

// rehearsal is the letter this direction names the bar by.
func (d *direction) rehearsal() string {
	for i := range d.Types {
		if s := strings.TrimSpace(d.Types[i].Rehearsal); s != "" {
			return s
		}
	}
	return ""
}

// wedge is the hairpin this direction opens or closes.
func (d *direction) wedge() *wedgeElem {
	for i := range d.Types {
		if w := d.Types[i].Wedge; w != nil {
			return w
		}
	}
	return nil
}

// octave is the 8va this direction opens or closes.
func (d *direction) octave() *octaveShiftElem {
	for i := range d.Types {
		if o := d.Types[i].OctaveShift; o != nil {
			return o
		}
	}
	return nil
}

// pedal is the pedalling written here.
func (d *direction) pedal() *pedalElem {
	for i := range d.Types {
		if p := d.Types[i].Pedal; p != nil {
			return p
		}
	}
	return nil
}

// dashed says whether a word written here is carried on by a dashed line,
// which is how "cresc." is told from a word said once.
func (d *direction) dashed() bool {
	for i := range d.Types {
		if s := d.Types[i].Dashes; s != nil && strings.EqualFold(s.Type, "start") {
			return true
		}
	}
	return false
}

// words is every word written under one direction, joined. A multi-line
// marking is several <words> in a row — the specification's own
// 31f-Direction-Multiline-Compounds does exactly that — and they are one
// thing to a reader.
func (d *direction) words() string {
	var parts []string
	for _, t := range d.Types {
		for _, w := range t.Words {
			if s := strings.TrimSpace(w.Text); s != "" {
				parts = append(parts, s)
			}
		}
	}
	return strings.Join(parts, " ")
}

type directionType struct {
	Metronome *metronome `xml:"metronome,omitempty"`
	// Several, because a multi-line marking is written as several of
	// them, and because the font of each is its own.
	Words    []wordsElem `xml:"words,omitempty"`
	Dynamics *dynamics   `xml:"dynamics,omitempty"`
	// The hairpin: where a crescendo opens and where it closes.
	Wedge *wedgeElem `xml:"wedge,omitempty"`
	// The dashed line that carries a word on — "cresc. - - - -". It is
	// kept so that the word it continues can be marked as lasting rather
	// than said once.
	Dashes *spanElem `xml:"dashes,omitempty"`
	// 8va and 8vb: the sign that moves a passage an octave and the line
	// under or over it saying how far it reaches.
	OctaveShift *octaveShiftElem `xml:"octave-shift,omitempty"`
	// The sustaining pedal.
	Pedal *pedalElem `xml:"pedal,omitempty"`
	// Rehearsal is the letter a conductor calls a bar by.
	//
	// Its own element and not words, which is the distinction the format
	// is making: a rehearsal mark names a place and a word over the music
	// says something about it, and a reader that treated them alike would
	// put "poco rit." in the list of places to start from. The spec gives
	// it a square enclosure unless it says otherwise, which is what
	// gscore draws, so nothing needs to be written for the box.
	Rehearsal string `xml:"rehearsal,omitempty"`
	// The sign and the tail a D.S. and a To Coda refer to.
	Segno *empty `xml:"segno,omitempty"`
	Coda  *empty `xml:"coda,omitempty"`
}

// wordsElem is a line of text written over or under the staff, with
// enough of its appearance to put it back the way it was read.
type wordsElem struct {
	Text   string `xml:",chardata"`
	Style  string `xml:"font-style,attr,omitempty"`
	Weight string `xml:"font-weight,attr,omitempty"`
}

// words is one line of text as a direction-type holds it, or nothing at
// all where there is no text: an empty <words/> is a mark with no mark in
// it, and every reader draws it as a blank.
func words(s string) []wordsElem {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return []wordsElem{{Text: s}}
}

// wedgeElem is a hairpin. "crescendo" and "diminuendo" open one and "stop"
// closes it; the number pairs the two ends where more than one is open.
type wedgeElem struct {
	Type   string `xml:"type,attr"`
	Number int    `xml:"number,attr,omitempty"`
}

// spanElem is anything whose only content is a start, a stop and a number
// to pair them by: dashes, and the wavy line of a trill.
type spanElem struct {
	Type   string `xml:"type,attr"`
	Number int    `xml:"number,attr,omitempty"`
}

// octaveShiftElem is 8va, 8vb, 15ma and the rest.
//
// The size is in notes, not octaves: 8 is one octave, 15 two, 22 three.
// "down" on the element means the notes are written an octave higher than
// they sound, which is what 8va over a passage asks for — so the sign a
// reader calls "up an octave" is type="down" in the file.
type octaveShiftElem struct {
	Type   string `xml:"type,attr"`
	Size   int    `xml:"size,attr,omitempty"`
	Number int    `xml:"number,attr,omitempty"`
}

// pedalElem is the sustaining pedal: down at "start", up at "stop", and
// "change" for the flick that clears the harmony without letting go.
type pedalElem struct {
	Type string `xml:"type,attr"`
	// "no" means the bracketed line rather than the word "Ped.".
	Line string `xml:"line,attr,omitempty"`
	Sign string `xml:"sign,attr,omitempty"`
}

// dynamics is a choice of empty elements, one per marking, which is how
// MusicXML spells p, mf and the rest.
type dynamics struct {
	P    *empty `xml:"p,omitempty"`
	PP   *empty `xml:"pp,omitempty"`
	PPP  *empty `xml:"ppp,omitempty"`
	PPPP *empty `xml:"pppp,omitempty"`
	MP   *empty `xml:"mp,omitempty"`
	MF   *empty `xml:"mf,omitempty"`
	F    *empty `xml:"f,omitempty"`
	FF   *empty `xml:"ff,omitempty"`
	FFF  *empty `xml:"fff,omitempty"`
	FFFF *empty `xml:"ffff,omitempty"`
	SF   *empty `xml:"sf,omitempty"`
	SFZ  *empty `xml:"sfz,omitempty"`
	FP   *empty `xml:"fp,omitempty"`
	RFZ  *empty `xml:"rfz,omitempty"`
	N    *empty `xml:"n,omitempty"`
	// Other is a dynamic written by hand, which the standard has a place
	// for by that name.
	Other string `xml:"other-dynamics,omitempty"`
}

// set marks the one element a dynamic corresponds to.
func (d *dynamics) set(v model.Dynamic) bool {
	e := &empty{}
	switch v {
	case model.Piano:
		d.P = e
	case model.PP:
		d.PP = e
	case model.PPP:
		d.PPP = e
	case model.PPPP:
		d.PPPP = e
	case model.MP:
		d.MP = e
	case model.MF:
		d.MF = e
	case model.Forte:
		d.F = e
	case model.FF:
		d.FF = e
	case model.FFF:
		d.FFF = e
	case model.FFFF:
		d.FFFF = e
	case model.SForzato:
		d.SF = e
	case model.SForzando:
		d.SFZ = e
	case model.FortePiano:
		d.FP = e
	case model.Rinforzando:
		d.RFZ = e
	case model.Niente:
		d.N = e
	default:
		return false
	}
	return true
}

// get reads back whichever element is present.
func (d *dynamics) get() model.Dynamic {
	switch {
	case d.PPPP != nil:
		return model.PPPP
	case d.PPP != nil:
		return model.PPP
	case d.PP != nil:
		return model.PP
	case d.P != nil:
		return model.Piano
	case d.MP != nil:
		return model.MP
	case d.MF != nil:
		return model.MF
	case d.FFFF != nil:
		return model.FFFF
	case d.FFF != nil:
		return model.FFF
	case d.FF != nil:
		return model.FF
	case d.F != nil:
		return model.Forte
	case d.SFZ != nil:
		return model.SForzando
	case d.SF != nil:
		return model.SForzato
	case d.FP != nil:
		return model.FortePiano
	case d.RFZ != nil:
		return model.Rinforzando
	case d.N != nil:
		return model.Niente
	}
	return model.DynamicNone
}

// metronome is read and written as its children in order, because the
// order is the meaning: a beat-unit followed by per-minute is "♩ = 120",
// and a beat-unit followed by another is "♩ = ♩.", one beat equalling the
// next, with the dots belonging to whichever unit they come after. Named
// fields could not tell which of two beat-units a dot was on.
type metronome struct {
	// Parentheses puts the whole mark in brackets: "(♩ = 116)", which
	// is how a mark after a word is nearly always printed.
	Parentheses string `xml:"parentheses,attr,omitempty"`
	// PrintObject "no" is a speed that is played and not printed: the
	// beat and the number are there for a player to read, and nothing is
	// drawn. See model.Tempo.Hidden.
	PrintObject string      `xml:"print-object,attr,omitempty"`
	Items       []metroItem `xml:",any"`
}

type metroItem struct {
	XMLName xml.Name
	Text    string `xml:",chardata"`
}

// units is the one or two beats the mark names, each with its dots.
func (m *metronome) units() []model.Duration {
	var out []model.Duration
	var base []model.Duration
	var dots []int
	for _, it := range m.Items {
		switch it.XMLName.Local {
		case "beat-unit":
			v, ok := typeValues[strings.TrimSpace(it.Text)]
			if !ok {
				v = model.Quarter
			}
			base = append(base, v.Duration())
			dots = append(dots, 0)
		case "beat-unit-dot":
			if n := len(dots); n > 0 {
				dots[n-1]++
			}
		}
	}
	for i, b := range base {
		// Each dot adds half of what the one before it added: two dots
		// are seven quarters of the note, not nine.
		d := b
		add := b
		for j := 0; j < dots[i]; j++ {
			add = add.Scale(1, 2)
			d = d.Add(add)
		}
		out = append(out, d.Reduced())
	}
	return out
}

// perMinute is the number, as text.
//
// Text, not a number, because the standard says so: per-minute is a text
// element exactly so that a score can be marked "ca. 76", "c. 120" or
// "92-96" the way an engraver would write it. Read as an int it is a
// parse error and the whole score is refused over a tempo marking that
// could perfectly well have been rounded — which is how a Satie with
// "ca. 76" over the first bar became a file gscore would not open.
func (m *metronome) perMinute() string {
	for _, it := range m.Items {
		if it.XMLName.Local == "per-minute" {
			return it.Text
		}
	}
	return ""
}

// bpm is the number in a per-minute marking, or 0 if there is not one.
//
// The first run of digits and nothing cleverer. "ca. 76" is 76; a range like
// "92-96" is 92, the slow end, which is the one to practise at. A marking
// with no figure in it at all — "Allegro", or an empty element — is 0, and
// the caller reads that as no metronome mark, which is what it is.
func (m *metronome) bpm() int {
	n := 0
	perMin := m.perMinute()
	for i := 0; i < len(perMin); i++ {
		c := perMin[i]
		if c < '0' || c > '9' {
			if n > 0 {
				break
			}
			continue
		}
		n = n*10 + int(c-'0')
		if n > 9999 {
			break
		}
	}
	return n
}

type sound struct {
	Tempo    float64 `xml:"tempo,attr,omitempty"`
	Dynamics float64 `xml:"dynamics,attr,omitempty"`
	// The playback side of the jumps: "yes" where the music goes back to
	// the start or to the sign, and the places it goes to or leaves from.
	// The words printed with them are only words; these are what a player
	// follows.
	DaCapo   string `xml:"dacapo,attr,omitempty"`
	DalSegno string `xml:"dalsegno,attr,omitempty"`
	Segno    string `xml:"segno,attr,omitempty"`
	Coda     string `xml:"coda,attr,omitempty"`
	ToCoda   string `xml:"tocoda,attr,omitempty"`
	Fine     string `xml:"fine,attr,omitempty"`
}

type empty struct{}

// The fields are in the order the specification gives the elements, which is
// the order they are written in: a reader may be strict about it.
type xmlNote struct {
	// "no" means the note is there and is not drawn: a tie's far end
	// written out for playback, an editor's suggestion left invisible.
	PrintObject string `xml:"print-object,attr,omitempty"`
	// A grace note: written small before the note it leans on, and taking
	// no time out of the bar, which is why it has no <duration>.
	Grace *graceElem `xml:"grace,omitempty"`
	// A cue note is drawn small and is not played. gscore keeps the size
	// and plays it anyway, which is the lesser of the two wrongs.
	Cue   *empty `xml:"cue,omitempty"`
	Chord *empty `xml:"chord,omitempty"`
	Pitch *pitch `xml:"pitch,omitempty"`
	// A drum, which has no pitch but still has a line to sit on: the
	// display step and octave say where on the staff to draw it.
	Unpitched *unpitched `xml:"unpitched,omitempty"`
	Rest      *restElem  `xml:"rest,omitempty"`
	// Absent on a grace note, which takes no time.
	Duration int       `xml:"duration,omitempty"`
	Tie      []tieElem `xml:"tie,omitempty"`
	// Which of the part's instruments plays this note. On a drum staff it
	// is the only thing that says what is struck: the position is where
	// the note is drawn, and two programs do not agree on where a hi-hat
	// goes.
	Instrument *instrumentRef `xml:"instrument,omitempty"`
	// Text, by the specification — a voice is named, not numbered, and a
	// file in this suite names one of them "X".
	Voice      string          `xml:"voice,omitempty"`
	Type       string          `xml:"type,omitempty"`
	Dots       []empty         `xml:"dot,omitempty"`
	Accidental *accidentalElem `xml:"accidental,omitempty"`
	// How many of this note are played in the time of how many written
	// ones: three in the time of two, eleven in the time of six. The
	// <duration> above is already the sounding length, so this is not
	// needed to get the timing right — it is needed to know that the
	// group is a tuplet at all, and so to write the figure over it.
	TimeMod *timeModElem `xml:"time-modification,omitempty"`
	Stem    string       `xml:"stem,omitempty"`
	// The shape of the notehead, where it is not the ordinary one: the
	// cross a cymbal is written with. And whether it is in brackets.
	Notehead *noteheadElem `xml:"notehead,omitempty"`
	// Which staff of the part it is written on.
	Staff     int           `xml:"staff,omitempty"`
	Beams     []beamElem    `xml:"beam,omitempty"`
	Notations *notationsTag `xml:"notations,omitempty"`
	// The words sung on this note, one entry per verse.
	Lyrics []lyricElem `xml:"lyric,omitempty"`

	// drumKey is the drum the part's own instrument list gives this note,
	// worked out before the bar is converted (see convert). Not in the
	// file.
	drumKey int
	// onDrumStaff says the note is written under the percussion clef,
	// which decides how its place on the staff is read. Not in the file
	// either.
	onDrumStaff bool
	// cross is where the note is written when its voice lives on the
	// other staff (see crossStaffVoices).
	cross model.CrossStaff
	// staffLines is how many lines that staff is ruled with, or nothing
	// for the usual five.
	staffLines int
}

// instrumentRef is <instrument id="…"/>, naming one of the instruments the
// part declared.
type instrumentRef struct {
	ID string `xml:"id,attr"`
}

type timeModElem struct {
	Actual int `xml:"actual-notes"`
	Normal int `xml:"normal-notes"`
}

type unpitched struct {
	Step   string `xml:"display-step"`
	Octave int    `xml:"display-octave"`
}

// accidentalElem is the sign printed before a note, with whether it is a
// reminder and whether it is in brackets. Which sign it is says nothing
// about the pitch, which <alter> holds.
type accidentalElem struct {
	Value       string `xml:",chardata"`
	Cautionary  string `xml:"cautionary,attr,omitempty"`
	Editorial   string `xml:"editorial,attr,omitempty"`
	Parentheses string `xml:"parentheses,attr,omitempty"`
}

// name is the sign, or nothing where there is none.
func (a *accidentalElem) name() string {
	if a == nil {
		return ""
	}
	return strings.TrimSpace(a.Value)
}

// restElem is <rest>. measure="yes" is the rest that fills a bar nobody
// plays, whatever the bar's length: the semibreve rest under the fourth
// line that means "this bar is silent" rather than any note value.
type restElem struct {
	Measure string `xml:"measure,attr,omitempty"`
}

// graceElem is <grace>, whose slash attribute is the stroke through the stem
// that tells a player to crush the note rather than dwell on it.
type graceElem struct {
	Slash string `xml:"slash,attr,omitempty"`
}

type tieElem struct {
	Type string `xml:"type,attr"`
}

type beamElem struct {
	Number int    `xml:"number,attr"`
	Value  string `xml:",chardata"`
}

type notationsTag struct {
	Tied          []tieElem      `xml:"tied,omitempty"`
	Slurs         []slurElem     `xml:"slur,omitempty"`
	Articulations *articulations `xml:"articulations,omitempty"`
	Fermata       *empty         `xml:"fermata,omitempty"`
	// The ornaments: a trill and the wavy line that carries it, a turn, a
	// mordent, and the strokes of a tremolo.
	Ornaments *ornaments `xml:"ornaments,omitempty"`
	// What the hand does: fingering above all, which is half the point of
	// an exercise book.
	Technical *technical `xml:"technical,omitempty"`
	// The wavy stroke up a chord that says to spread it.
	Arpeggiate *arpeggiateElem `xml:"arpeggiate,omitempty"`
	// Also a spread chord, written the other way up.
	NonArpeggiate *empty `xml:"non-arpeggiate,omitempty"`
	// A slide between two notes: <glissando> draws a wavy line and
	// <slide> a straight one, and they are the same thing to a player.
	Glissando []glissElem `xml:"glissando,omitempty"`
	Slide     []glissElem `xml:"slide,omitempty"`
	// Where the figure over a tuplet begins and ends. A file may leave
	// these out and give only the time-modification, which is why the
	// ends are inferred where they are missing — see convertNotes.
	Tuplets []tupletElem `xml:"tuplet,omitempty"`
}

// tupletElem is the bracket and figure over a tuplet, as against the
// arithmetic of it, which is time-modification.
type tupletElem struct {
	Type string `xml:"type,attr"`
	// Which tuplet this end belongs to, where one is inside another: the
	// outer group is one, a group inside it two.
	Number int `xml:"number,attr,omitempty"`
	// "no" leaves the whole thing off the page: the notes keep their
	// tuplet time and nothing is written over them. A measured tremolo is
	// the usual case — six sixteenths in the time of four, written as
	// strokes through a stem and not as a 6.
	PrintObject string `xml:"print-object,attr,omitempty"`
	// "none" leaves the figure off while keeping the bracket. Anything
	// else, including nothing at all, means the figure is written.
	ShowNumber string `xml:"show-number,attr,omitempty"`
	// The ratio of this group alone, as against the time-modification on
	// its notes, which is every group they are in multiplied together.
	// It is the only thing that says how a group inside another divides.
	Actual *tupletPortion `xml:"tuplet-actual,omitempty"`
	Normal *tupletPortion `xml:"tuplet-normal,omitempty"`
}

// tupletPortion is one side of a tuplet's ratio as the bracket states it.
type tupletPortion struct {
	Number int    `xml:"tuplet-number,omitempty"`
	Type   string `xml:"tuplet-type,omitempty"`
}

type slurElem struct {
	Type   string `xml:"type,attr"`
	Number int    `xml:"number,attr,omitempty"`
}

type articulations struct {
	Staccato      *empty `xml:"staccato,omitempty"`
	Staccatissimo *empty `xml:"staccatissimo,omitempty"`
	Accent        *empty `xml:"accent,omitempty"`
	Tenuto        *empty `xml:"tenuto,omitempty"`
	Marcato       *empty `xml:"strong-accent,omitempty"`
	// How much weight a note is given in its phrase.
	Stress   *empty `xml:"stress,omitempty"`
	Unstress *empty `xml:"unstress,omitempty"`
	// The bowing marks live under <technical> in the specification and
	// not here; they are kept for the files that put them here anyway.
	UpBow   *empty `xml:"up-bow,omitempty"`
	DownBow *empty `xml:"down-bow,omitempty"`
	// Where a player breathes, and the two strokes that cut a phrase off
	// altogether.
	Breath  *breathElem `xml:"breath-mark,omitempty"`
	Caesura *empty      `xml:"caesura,omitempty"`
}

// breathElem is <breath-mark>, whose text says which sign to draw: a comma
// by default, sometimes a tick.
type breathElem struct {
	Value string `xml:",chardata"`
}

// ornaments is what is written over a note rather than done to it.
type ornaments struct {
	Trill *empty `xml:"trill-mark,omitempty"`
	// AccMarks are the accidentals written over the ornaments before them:
	// the flat of a trill with the upper note flattened.
	AccMarks []string   `xml:"accidental-mark,omitempty"`
	WavyLine []spanElem `xml:"wavy-line,omitempty"`
	Turn     *empty     `xml:"turn,omitempty"`
	TurnInv  *empty     `xml:"inverted-turn,omitempty"`
	Mordent  *empty     `xml:"mordent,omitempty"`
	MordInv  *empty     `xml:"inverted-mordent,omitempty"`
	Tremolo  []tremElem `xml:"tremolo,omitempty"`
}

// tremElem is the strokes through a stem. Its text is how many; "single"
// shakes one note, and "start"/"stop" shake between two.
type tremElem struct {
	Type    string `xml:"type,attr,omitempty"`
	Strokes string `xml:",chardata"`
}

// technical is what the hand does. Only fingering is read: the rest —
// frets, bends, harmonics — has nowhere to go in gscore's model, and
// leaving them out of the struct would be the same as reading them badly.
type technical struct {
	Fingering []string `xml:"fingering,omitempty"`
	UpBow     *empty   `xml:"up-bow,omitempty"`
	DownBow   *empty   `xml:"down-bow,omitempty"`
}

// arpeggiateElem is the stroke up a chord. "down" draws the arrow the
// other way, for a chord spread from the top.
type arpeggiateElem struct {
	Direction string `xml:"direction,attr,omitempty"`
}

// glissElem is a slide from one note to another, start and stop, with
// whatever word is written along it ("gliss.", "port.").
type glissElem struct {
	Type   string `xml:"type,attr"`
	Number int    `xml:"number,attr,omitempty"`
	Text   string `xml:",chardata"`
}

// lyricElem is a syllable under a note.
type lyricElem struct {
	// Which line of words it belongs to. Verse two of a hymn is written
	// under verse one, not instead of it.
	Number string `xml:"number,attr,omitempty"`
	Name   string `xml:"name,attr,omitempty"`
	// Whether the syllable begins a word, ends one, or stands alone —
	// which is what decides the hyphen drawn after it.
	//
	// One more of each than there are elisions: "et‿il" is two syllables
	// sung on one note, each with its own syllabic and text, and the
	// elision between them. The three are interleaved in the file, which
	// is why the element is written by hand (see MarshalXML).
	Syllabic []string `xml:"syllabic,omitempty"`
	Text     []string `xml:"text,omitempty"`
	Elision  []string `xml:"elision,omitempty"`
	// The line drawn under a syllable held over several notes.
	Extend *extendElem `xml:"extend,omitempty"`
}

// extendElem is the line after a held syllable. The type says which end of
// it this is, where the file bothers to say.
type extendElem struct {
	Type string `xml:"type,attr,omitempty"`
}

// MarshalXML writes a syllable with its parts in the order the
// specification interleaves them: syllabic and text, then for each elision
// the elision and the next syllabic and text, then the line.
func (l lyricElem) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	start.Attr = nil
	if l.Number != "" {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "number"}, Value: l.Number})
	}
	if l.Name != "" {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "name"}, Value: l.Name})
	}
	if err := e.EncodeToken(start); err != nil {
		return err
	}
	el := func(name, text string) error {
		return e.EncodeElement(text, xml.StartElement{Name: xml.Name{Local: name}})
	}
	for i, text := range l.Text {
		if i > 0 {
			elision := "‿"
			if i-1 < len(l.Elision) && l.Elision[i-1] != "" {
				elision = l.Elision[i-1]
			}
			if err := el("elision", elision); err != nil {
				return err
			}
		}
		if i < len(l.Syllabic) && l.Syllabic[i] != "" {
			if err := el("syllabic", l.Syllabic[i]); err != nil {
				return err
			}
		}
		if err := el("text", text); err != nil {
			return err
		}
	}
	if l.Extend != nil {
		if err := e.EncodeElement(l.Extend, xml.StartElement{
			Name: xml.Name{Local: "extend"}}); err != nil {
			return err
		}
	}
	return e.EncodeToken(start.End())
}

// harmonyElem is a chord symbol: the letter written over the staff for a
// player reading from chords rather than from notes.
type harmonyElem struct {
	Root *rootElem `xml:"root,omitempty"`
	Kind kindElem  `xml:"kind"`
	Bass *rootElem `xml:"bass,omitempty"`
	// What is added to the chord its kind names, taken out of it, or
	// altered in it: the ♯11 of B♭maj7(♯11).
	Degrees []degreeElem `xml:"degree,omitempty"`
}

// degreeElem is one note added to, removed from or altered in a chord.
type degreeElem struct {
	Value int     `xml:"degree-value"`
	Alter float64 `xml:"degree-alter"`
	// "add", "alter" or "subtract".
	Type string `xml:"degree-type"`
}

// rootElem is the letter of a chord symbol, and the bass note under a
// slash chord, which the format spells the same way.
type rootElem struct {
	Step  string  `xml:"root-step,omitempty"`
	Alter float64 `xml:"root-alter,omitempty"`
	// A bass is written with its own element names and otherwise reads
	// identically.
	BassStep  string  `xml:"bass-step,omitempty"`
	BassAlter float64 `xml:"bass-alter,omitempty"`
}

// name is the letter, with its sharp or flat.
func (r *rootElem) name() string {
	step, alter := r.Step, r.Alter
	if step == "" {
		step, alter = r.BassStep, r.BassAlter
	}
	if step == "" {
		return ""
	}
	switch {
	case alter >= 1:
		return step + strings.Repeat("#", int(alter))
	case alter <= -1:
		return step + strings.Repeat("b", int(-alter))
	}
	return step
}

// kindElem is what sort of chord: "major", "dominant", "half-diminished".
// The text attribute is how the file wants it printed — "maj7" rather than
// "major-seventh" — and is preferred wherever it is given.
type kindElem struct {
	Text  string `xml:"text,attr,omitempty"`
	Value string `xml:",chardata"`
}

type pitch struct {
	Step string `xml:"step"`
	// Semitones, and a decimal one: the specification defines alter as a
	// decimal so that microtones can be written, and -1.5 is a sesquiflat.
	// gscore writes pitches in whole semitones, so a fraction is rounded
	// and said so in the log rather than throwing the file out.
	Alter  *float64 `xml:"alter,omitempty"`
	Octave int      `xml:"octave"`
}

type barline struct {
	Location string     `xml:"location,attr,omitempty"`
	BarStyle string     `xml:"bar-style,omitempty"`
	Ending   *endingTag `xml:"ending,omitempty"`
	Repeat   *repeatTag `xml:"repeat,omitempty"`
}

// endingTag is one end of a volta bracket: "start" on the left of the bar
// it opens, "stop" or "discontinue" on the right of the bar it closes, the
// latter for a last ending drawn without its hook. Number is the times
// through it covers, "1" or "1, 2".
type endingTag struct {
	Number string `xml:"number,attr"`
	Type   string `xml:"type,attr"`
}

type repeatTag struct {
	Direction string `xml:"direction,attr"`
}

/*
 * Durations
 *
 * MusicXML counts time in divisions per quarter note. gscore holds exact
 * fractions, so a divisions value is chosen that can express every duration in
 * the score without rounding, rather than a fixed one that silently cannot.
 */

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	if a < 0 {
		return -a
	}
	return a
}

func lcm(a, b int) int {
	if a == 0 || b == 0 {
		return 1
	}
	return a / gcd(a, b) * b
}

// chooseDivisions finds divisions per quarter note that make every duration in
// the score a whole number.
func chooseDivisions(s *model.Score) int {
	div := 1
	for _, p := range s.Parts {
		for _, m := range p.Measures {
			for _, v := range m.Voices {
				for _, el := range v.Elements {
					d := el.Duration().Reduced()
					if d.Num == 0 {
						continue
					}
					// A duration of Num/Den whole notes is Num*4/Den quarters,
					// so the denominator has to divide evenly.
					div = lcm(div, d.Den)
				}
			}
		}
	}
	// Four divisions to the quarter at minimum keeps common music readable to
	// anything that opens the file.
	if div < 4 {
		div = 4
	}
	return div
}

func durationIn(d model.Duration, divisions int) int {
	// divisions are per quarter note; a whole note is four quarters.
	return d.Num * 4 * divisions / d.Den
}

var typeNames = map[model.NoteValue]string{
	model.DoubleWhole: "breve", model.Whole: "whole", model.Half: "half",
	model.Quarter: "quarter", model.Eighth: "eighth", model.Sixteenth: "16th",
	model.ThirtySecond: "32nd", model.SixtyFourth: "64th",
	model.HundredTwentyEighth: "128th",
}

var typeValues = func() map[string]model.NoteValue {
	m := map[string]model.NoteValue{}
	for k, v := range typeNames {
		m[v] = k
	}
	m["long"] = model.DoubleWhole
	return m
}()

var accidentalNames = map[model.Accidental]string{
	model.Sharp: "sharp", model.Flat: "flat", model.Natural: "natural",
	model.DoubleSharp: "double-sharp", model.DoubleFlat: "flat-flat",
	model.QuarterSharp: "quarter-sharp", model.QuarterFlat: "quarter-flat",
	model.ThreeQuarterSharp: "three-quarters-sharp",
	model.ThreeQuarterFlat:  "three-quarters-flat",
}

var accidentalValues = func() map[string]model.Accidental {
	m := map[string]model.Accidental{}
	for k, v := range accidentalNames {
		m[v] = k
	}
	m["sharp-sharp"] = model.DoubleSharp
	return m
}()

// clefSign is a clef as MusicXML writes it: its sign, its line, and the
// octave over or under it.
func clefSign(c model.Clef) clef {
	if c.IsPercussion() {
		return clef{Sign: "percussion", Line: 3}
	}
	if c.Sign() == model.SignNone {
		return clef{Sign: "none", Line: 2}
	}
	return clef{Sign: string("GFC"[c.Sign()]), Line: c.Line(), OctaveChange: c.Octave()}
}

var modeNames = map[model.Mode]string{
	model.Major: "major", model.Minor: "minor", model.Dorian: "dorian",
	model.Phrygian: "phrygian", model.Lydian: "lydian",
	model.Mixolydian: "mixolydian", model.Locrian: "locrian",
}

var modeValues = func() map[string]model.Mode {
	m := map[string]model.Mode{}
	for k, v := range modeNames {
		m[v] = k
	}
	// The two modes with two names. Ionian is the major scale and aeolian
	// the minor one, and a file that uses the older names was read as
	// having no mode at all — so a piece in A aeolian came out in A major
	// and the change into it was not drawn, both signatures being two
	// sharps.
	m["ionian"] = model.Major
	m["aeolian"] = model.Minor
	return m
}()

// PartialError says a file was read but not all of it came through.
//
// The same shape the other importers use: what was read is worth keeping, and
// what was not is listed so the person who wrote the file can see exactly
// which of it gscore did not understand. The interface shows it as a warning.
type PartialError struct {
	Skipped []string
}

func (e *PartialError) Error() string {
	if len(e.Skipped) == 1 {
		return "musicxml: " + e.Skipped[0]
	}
	return fmt.Sprintf("musicxml: %d things could not be read exactly, "+
		"the first being: %s", len(e.Skipped), e.Skipped[0])
}

// Partial implements format.Partial: what was read is worth keeping.
func (e *PartialError) Partial() {}

// Details lists everything that did not come through.
func (e *PartialError) Details() []string { return e.Skipped }

// noteheadElem is <notehead>: the shape, and parentheses="yes" for a
// notehead in brackets.
type noteheadElem struct {
	Value       string `xml:",chardata"`
	Parentheses string `xml:"parentheses,attr,omitempty"`
}

// name is the shape a <notehead> names, or nothing where there is none.
func (n *noteheadElem) name() string {
	if n == nil {
		return ""
	}
	return n.Value
}

// bracketed says the notehead is in brackets.
func (n *noteheadElem) bracketed() bool {
	return n != nil && n.Parentheses == "yes"
}
