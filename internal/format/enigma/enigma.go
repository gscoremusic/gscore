/*
 * enigma.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Package enigma reads Finale's scores.
//
// Enigma is Finale's own document model, and the package is named after it
// rather than after any of the files it opens because that is the thing they
// have in common: one document model arrives in three different wrappers, and
// the wrapper is all that differs.
//
//	.musx          2014 onward. A zip, a fixed stream cipher over the
//	               music, and the document inside written out as XML.
//	               container.go and musx.go.
//	.mus           until 2005. Four PKWARE DCL streams whose records are
//	               16-byte rows carrying ETF's two-character tags.
//	.mus           2011 and 2012. A chain of zlib streams whose records
//	               are variable-length and carry their own tag and length.
//	               Both eras are in mus.go, muspool.go, musentries.go and
//	               musdoc.go.
//
// Each wrapper's job is to produce a document. build(), below, turns a
// document into a score and is the one place all three meet — which is the
// only reason reading the two older containers is a few hundred lines each
// rather than a second program.
//
// Everywhere else they are kept apart on purpose: separate importers,
// separate errors, separate reports. A .mus is not a .musx with a shorter
// name, and a message about one must never be a message about the other.
//
// Finale was discontinued in 2024 and its files did not go anywhere: people
// have decades of them, and the program that opened them is no longer sold.
// Neither format is anybody's secret now. The .musx is documented
// unofficially by Project Attacca; what is known of the .mus, and how it was
// found out, is in docs/finale-mus.md.
//
// What is read is the music: the staves of the score in score order, their
// bars, meters, keys, clefs and barlines, and in each bar the notes, chords
// and rests with their pitches and lengths. What is not read is everything
// Finale writes around the music, and every one of those is named in the log
// the editor shows rather than dropped in silence — a score that opens
// missing its slurs should say so. A .mus loses more than a .musx does, and
// says so in its own words.
package enigma

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/model"
)

/*
 * EnigmaXML, which is Finale's document model written out as XML.
 *
 * It is not a description of a score the way MusicXML is. It is a dump of the
 * program's own tables, and reading it means walking the same indirections
 * Finale walks:
 *
 *     others/instUsed cmper=0   the staves of the score, in score order
 *     others/staffSpec          what each staff is
 *     others/measSpec           what each bar is: its meter, its barline
 *     details/gfhold            staff × bar → the clef, and up to four frames
 *     others/frameSpec          a frame → the first and last entry in it
 *     entries/entry             the notes, in a doubly-linked list
 *
 * So the music of one bar of one staff is four lookups away from the bar, and
 * the notes themselves are a linked list that has to be walked rather than a
 * range that can be sliced: the documentation is explicit that entry numbers
 * carry no arithmetic meaning.
 *
 * What is read here is the music: staves, bars, meters, clefs, notes, chords
 * and rests, with their pitches and their lengths. What is not read is
 * everything Finale writes around the music — slurs, articulations, text,
 * lyrics, repeats, tuplets, page layout — and each of those is reported
 * rather than dropped quietly, so a reader can see what did not come through.
 *
 * The structure is documented, unofficially, at
 * github.com/Project-Attacca/enigmaxml-documentation.
 */

// Finale measures time in EDUs, of which a quarter note is 1024 — so a whole
// note is 4096, and a duration is that fraction of a whole note.
const eduWhole = 4096

type document struct {
	Others struct {
		Staves     []staffSpec        `xml:"staffSpec"`
		Bars       []measSpec         `xml:"measSpec"`
		Frames     []frameSpec        `xml:"frameSpec"`
		Used       []instUsed         `xml:"instUsed"`
		Blocks     []textBlock        `xml:"textBlock"`
		Artics     []articDef         `xml:"articDef"`
		Shapes     []smartShape       `xml:"smartShape"`
		Suffixes   []chordSuffixPart  `xml:"chordSuffix"`
		Styles     []staffStyle       `xml:"staffStyle"`
		StyleUsed  []staffStyleAssign `xml:"staffStyleAssign"`
		PercNotes  []percussionNote   `xml:"percussionNoteInfo"`
		PageTexts  []pageTextAssign   `xml:"pageTextAssign"`
		Exprs      []textExprDef      `xml:"textExprDef"`
		ExprPlaces []measExprAssign   `xml:"measExprAssign"`
		Categories []markingsCategory `xml:"markingsCategory"`
		Endings    []repeatEnding     `xml:"repeatEndingStart"`
		Passes     []repeatPasses     `xml:"repeatPassList"`
		FretInsts  []fretInst         `xml:"fretInst"`
		Fonts      []fontName         `xml:"fontName"`
	} `xml:"others"`
	Details struct {
		Holds  []gfhold         `xml:"gfhold"`
		Artics []articAssign    `xml:"articAssign"`
		Chords []chordAssign    `xml:"chordAssign"`
		Perc   []percussionCode `xml:"percussionNoteCode"`
		// A group is kept with the other records that name two things at
		// once rather than with the staves themselves.
		Groups []staffGroup `xml:"staffGroup"`
	} `xml:"details"`
	Entries struct {
		Entries []entry `xml:"entry"`
	} `xml:"entries"`
	Texts struct {
		Blocks []blockText `xml:"blockText"`
		// The words of the marks written on the music, which Finale keeps
		// apart from the words laid on the page. A text block says which
		// of the two pools it draws from, and a reader that knows only
		// about one of them finds every tempo word and direction empty.
		Exprs []blockText `xml:"expression"`
	} `xml:"texts"`

	// DrumsAreKeys says a note on a drum staff is the instrument's own MIDI
	// key rather than a place on the staff. The two formats under this
	// package disagree about that and nothing in either of them says which
	// way round it is, so the reader of each says so: see musDocument.
	DrumsAreKeys bool `xml:"-"`
}

// A staff's name is three lookups away from the staff: staffSpec names a
// textBlock, the textBlock names a line of raw text, and the raw text is
// Finale's own markup with the words somewhere inside it.
type textBlock struct {
	Cmper  int    `xml:"cmper,attr"`
	Part   string `xml:"part,attr"`
	TextID int    `xml:"textID"`
	// Tag is which pool the words are in: "expression" for a mark on the
	// music, "block" for something laid on the page.
	Tag string `xml:"textTag"`
}

type blockText struct {
	Number int    `xml:"number,attr"`
	Text   string `xml:",chardata"`
}

// articDef is one kind of articulation mark, identified by the character it
// is drawn with in Finale's music font.
type articDef struct {
	Cmper    int    `xml:"cmper,attr"`
	Part     string `xml:"part,attr"`
	CharMain int    `xml:"charMain"`
	// FontMain is the font the mark is drawn in. Most are in the music
	// font, where a character is a sign; one in a text font is the letter
	// it is — the p, i, m and a of a guitarist's right hand.
	FontMain int `xml:"fontMain"`
}

// fretInst is a fretted instrument: its strings, highest first, as MIDI
// notes, and how many frets it has.
type fretInst struct {
	Cmper   int    `xml:"cmper,attr"`
	Name    string `xml:"name"`
	Frets   int    `xml:"numFrets"`
	Strings []int  `xml:"string>pitch"`
}

// fontName is one of the document's fonts, by its number.
type fontName struct {
	Cmper int    `xml:"cmper,attr"`
	Name  string `xml:"name"`
}

// articAssign puts one of those on one entry.
type articAssign struct {
	Entry    int    `xml:"entnum,attr"`
	Part     string `xml:"part,attr"`
	ArticDef int    `xml:"articDef"`
}

// smartShape is a line drawn over the music: a slur, a hairpin, an ottava.
//
// Finale keeps them away from the notes, in a list of their own with each
// end naming where it lands. A slur is entry-based and names the entry; a
// hairpin is attached to a beat and names a position in the bar, in EDUs.
// Both name the staff and the measure.
type smartShape struct {
	Cmper      int       `xml:"cmper,attr"`
	Part       string    `xml:"part,attr"`
	ShapeType  string    `xml:"shapeType"`
	EntryBased *struct{} `xml:"entryBased"`
	Hidden     *struct{} `xml:"hidden"`
	Start      endPoint  `xml:"startTermSeg>endPt"`
	End        endPoint  `xml:"endTermSeg>endPt"`
}

// endPoint is where one end of a shape lands: inst is the staff, meas the
// measure, and then either the entry it hangs on or a position in the bar.
type endPoint struct {
	Inst  int `xml:"inst"`
	Meas  int `xml:"meas"`
	Edu   int `xml:"edu"`
	Entry int `xml:"entryNum"`
}

// chordAssign is a chord symbol written over one bar of one staff.
//
// The root is a scale degree rather than a letter — 0 is the tonic, which is
// the same counting harmLev uses — so the symbol only means anything once
// the key is known. The quality is a number naming a row of chordSuffix
// records, which spell it out one character at a time.
type chordAssign struct {
	Staff int    `xml:"cmper1,attr"`
	Meas  int    `xml:"cmper2,attr"`
	Part  string `xml:"part,attr"`

	RootScaleNum int       `xml:"rootScaleNum"`
	RootAlter    int       `xml:"rootAlter"`
	RootLower    *struct{} `xml:"rootLowerCase"`
	Suffix       int       `xml:"suffix"`
	BassScaleNum int       `xml:"bassScaleNum"`
	BassAlter    int       `xml:"bassAlter"`
	BassLower    *struct{} `xml:"bassLowerCase"`
	ShowAltBass  *struct{} `xml:"showAltBass"`
	HideRoot     *struct{} `xml:"hideRoot"`
	// HorzEdu is how far into the bar it is written, which is how two
	// chords in one bar are told apart.
	HorzEdu int `xml:"horzEdu"`
}

// chordSuffixPart is one character of a chord's quality.
//
// Finale keeps the suffix as a row of these — "m" then "7", or a 6 raised
// above a 9 — each with the font it is drawn in. A number is held as the
// number; anything else is the code of a character.
type chordSuffixPart struct {
	Cmper    int       `xml:"cmper,attr"`
	Inci     int       `xml:"inci,attr"`
	Part     string    `xml:"part,attr"`
	Value    int       `xml:"suffix"`
	IsNumber *struct{} `xml:"isNumber"`
}

// staffStyle is a way of writing a staff that is not notes: slashes for a
// rhythm part, a bar repeat sign, a staff left blank.
type staffStyle struct {
	Cmper int    `xml:"cmper,attr"`
	Part  string `xml:"part,attr"`
	Alt   string `xml:"altNotation"`
}

// staffStyleAssign puts one of those over a run of bars of one staff.
type staffStyleAssign struct {
	Staff     int    `xml:"cmper,attr"`
	Part      string `xml:"part,attr"`
	Style     int    `xml:"style"`
	StartMeas int    `xml:"startMeas"`
	EndMeas   int    `xml:"endMeas"`
}

// percussionNote is one row of a percussion layout: an instrument, the line
// it is written on, and the notehead it is drawn with.
type percussionNote struct {
	Cmper    int    `xml:"cmper,attr"`
	Part     string `xml:"part,attr"`
	NoteType int    `xml:"percNoteType"`
	HarmLev  int    `xml:"harmLev"`
	// Closed is the filled notehead, as a character of the music font —
	// which is SMuFL, so the number says what the shape is.
	Closed int `xml:"closedNotehead"`
}

// percussionCode says which instrument a note on a drum staff is.
type percussionCode struct {
	Entry int    `xml:"entnum,attr"`
	Part  string `xml:"part,attr"`
	Note  int    `xml:"noteID"`
	Code  int    `xml:"noteCode"`
}

// staffGroup joins staves that belong together: the two hands of a piano,
// the woodwind of a band.
type staffGroup struct {
	Part      string `xml:"part,attr"`
	StartInst int    `xml:"startInst"`
	EndInst   int    `xml:"endInst"`
	FullName  int    `xml:"fullID"`
	Bracket   struct {
		ID int `xml:"id"`
	} `xml:"bracket"`
	BarlineStyle string `xml:"groupBarlineStyle"`
}

// textExprDef is one expression as the document defines it — the dynamic
// "ff" itself rather than any of the places it is written.
//
// The mark is drawn as a character of Finale's music font, which is of no
// use to anybody else: "ë" is fortississimo only if you have Maestro and
// know its layout. What the definition also carries is what the mark does,
// and that reads the same everywhere — playType "amplitude" with a velocity
// in value, which is the dynamic said in numbers.
type textExprDef struct {
	Cmper    int    `xml:"cmper,attr"`
	Part     string `xml:"part,attr"`
	Category int    `xml:"categoryID"`
	PlayType string `xml:"playType"`
	Value    int    `xml:"value"`
	Desc     string `xml:"descStr"`
	// Block is the text block holding the words the mark is printed with.
	// Desc beside it is the library's description of the mark — "Allegro
	// (no playback effect)" — which is written for whoever is choosing one
	// out of a list and never appears on a page.
	Block int `xml:"textIDKey"`
	// Words is the mark itself, where the file gives it outright rather
	// than through a block. Only a .mus does, its definitions carrying
	// their own words; an empty one there means a mark Finale writes out
	// itself when it draws the page.
	Words string `xml:"-"`
	// Numbered says the mark Finale writes out for itself is the number of
	// the bar it stands on, which is a thing a reader can work out, rather
	// than a letter in a sequence, which is not.
	Numbered bool `xml:"-"`
	// Beat is the note the speed is counted in, in Finale's own divisions:
	// 1024 of them to a quarter. Only a mark that sets the speed has one.
	Beat int `xml:"auxdata1"`
	// Vert says which side of the staff the mark is written on.
	Vert string `xml:"vertMeasExprAlign"`
}

// measExprAssign is one expression written at one place in the music: which
// bar, which staff, and how far into the bar.
type measExprAssign struct {
	Meas   int    `xml:"cmper,attr"`
	Part   string `xml:"part,attr"`
	Expr   int    `xml:"textExprID"`
	Staff  int    `xml:"staffAssign"`
	EduOff int    `xml:"horzEduOff"`
	// Inci orders the marks written on one bar, which is the order they
	// were put there and the only thing that tells two of them apart.
	Inci int `xml:"inci,attr"`
}

// pageTextAssign is a block of words laid on a page rather than on the
// music: a header, a footer, a title, a page number.
type pageTextAssign struct {
	Part  string `xml:"part,attr"`
	Block int    `xml:"block"`
	Page  int    `xml:"startPage"`
}

// markingsCategory says what a group of expressions is for, which is how a
// dynamic is told from a tempo mark or a rehearsal direction.
type markingsCategory struct {
	Cmper int    `xml:"cmper,attr"`
	Part  string `xml:"part,attr"`
	Type  string `xml:"categoryType"`
}

// Part and Shared mark the copies Finale keeps for each extracted part. The
// score's own copy carries neither, and taking the lot would give every bar
// several times over.
type staffSpec struct {
	Cmper      int    `xml:"cmper,attr"`
	Part       string `xml:"part,attr"`
	StaffLines int    `xml:"staffLines"`
	// CustomLines are the lines of a staff ruled by hand, in Finale's
	// numbering of the places a line can go: 0 to 26, with an ordinary
	// staff on 11 to 15. A one-line drum staff is the one line 13, the
	// middle of an ordinary staff, and has no staffLines at all.
	CustomLines []int `xml:"customStaff>staffLine"`
	// Notation says a staff is not written as pitches: a drum staff says
	// "percussion", and what its notes mean is a position on the staff
	// rather than a note of the scale.
	Notation    string `xml:"notationStyle"`
	DefaultClef int    `xml:"defaultClef"`
	// InstUUID names the instrument from Finale's library, which is not in
	// the file; what it is good for is saying which staves are the same
	// instrument — a guitar's notation staff and its tablature share one.
	InstUUID string `xml:"instUuid"`
	// FretInst is the fretted instrument a tablature staff is tuned as.
	FretInst int `xml:"fretInstID"`
	// The clef the staff is read from when it is read transposed, which is
	// not always the one it sounds in. Left out of the file when it is the
	// treble, which is what most of the staves that change clef are read
	// from, so an absent field is a treble clef and not a missing answer.
	TransposedClef int `xml:"transposedClef"`
	FullName       int `xml:"fullName"`
	AbbrvName      int `xml:"abbrvName"`
	// How far the staff is written from where it sounds, as a diatonic
	// interval and a number of sharps added to the key signature — which is
	// how a player's part is described rather than how a tuner describes
	// it. A B flat clarinet is one step up and two sharps.
	Transposition struct {
		Interval int `xml:"keysig>interval"`
		Adjust   int `xml:"keysig>adjust"`
		// Present when the staff changes clef along with its pitches.
		// An empty element: there to be there, with nothing in it.
		SetToClef *struct{} `xml:"setToClef"`
	} `xml:"transposition"`

	// OctaveLost says the interval above was worked out from the key
	// signature rather than read from the file, so it is right within the
	// octave and says nothing about how many octaves there are. Only a .mus
	// sets it; a .musx stores the whole interval and has nothing to recover.
	OctaveLost bool `xml:"-"`
}

type measSpec struct {
	Cmper   int    `xml:"cmper,attr"`
	Part    string `xml:"part,attr"`
	Beats   int    `xml:"beats"`
	DivBeat int    `xml:"divbeat"`
	Barline string `xml:"barline"`
	Key     *int   `xml:"keySig>key"`

	// Mode is which mode the signature is in. Both containers carry the
	// same word, the accidentals in its low byte and the mode in its high
	// one: see splitKeys, and the .mus reader, which found it first.
	// Zero is Major.
	Mode int `xml:"-"`

	// RepeatForward opens a repeated section at this bar's left-hand edge
	// and RepeatBack closes one at its right. A .mus has them as bits of the
	// bar's flags; a .musx as the two empty elements below, which settle
	// copies across.
	RepeatForward bool `xml:"-"`
	RepeatBack    bool `xml:"-"`

	ForRepBar *struct{} `xml:"forRepBar"`
	BacRepBar *struct{} `xml:"bacRepBar"`
}

// repeatEnding is a first or second ending's bracket, opening at the bar
// it is numbered by; repeatPasses, by the same number, says which times
// through it is played.
type repeatEnding struct {
	Cmper int `xml:"cmper,attr"`
}

type repeatPasses struct {
	Cmper int    `xml:"cmper,attr"`
	Part  string `xml:"part,attr"`
	Acts  []int  `xml:"act"`
}

type frameSpec struct {
	Cmper      int    `xml:"cmper,attr"`
	Part       string `xml:"part,attr"`
	StartEntry int    `xml:"startEntry"`
	EndEntry   int    `xml:"endEntry"`
}

type instUsed struct {
	Cmper int    `xml:"cmper,attr"`
	Inci  int    `xml:"inci,attr"`
	Part  string `xml:"part,attr"`
	Inst  int    `xml:"inst"`
}

type gfhold struct {
	Staff  int    `xml:"cmper1,attr"`
	Meas   int    `xml:"cmper2,attr"`
	Part   string `xml:"part,attr"`
	ClefID *int   `xml:"clefID"`
	Frame1 int    `xml:"frame1"`
	Frame2 int    `xml:"frame2"`
	Frame3 int    `xml:"frame3"`
	Frame4 int    `xml:"frame4"`
}

type entry struct {
	Num    int        `xml:"entnum,attr"`
	Next   int        `xml:"next,attr"`
	Dura   int        `xml:"dura"`
	IsNote *struct{}  `xml:"isNote"`
	Notes  []enigNote `xml:"note"`
}

type enigNote struct {
	// HarmLev is the note's place on the scale, counted in steps from the
	// tonic of the key: 0 is the tonic in the octave that starts at middle
	// C, 7 the octave above it, -1 the step below. In C major that is
	// middle C itself, which is why reading it as middle C always was
	// right until a piece in another key came along — see tonicStep.
	HarmLev int `xml:"harmLev"`
	// HarmAlt is what is done to it by hand, in semitones, on top of
	// whatever the key signature already says about that step.
	//
	// Both describe the note as it sounds. A transposing staff shows
	// another note, which asWritten works out.
	HarmAlt int `xml:"harmAlt"`
	// A tie is a property of the notehead, not of the entry, so a chord may
	// hold one note while the others move.
	TieStart *struct{} `xml:"tieStart"`
	TieEnd   *struct{} `xml:"tieEnd"`
	// ID names the notehead within its entry, which is how a drum's code
	// finds it: each note of a chord on a drum staff is its own
	// instrument.
	ID int `xml:"id,attr"`
}

// reader turns one EnigmaXML document into a score, and remembers what it
// had to leave behind.
type reader struct {
	doc     document
	skipped map[string]int
	// examples is a few of what each kind of skipped thing actually was,
	// in the file's own words: "Solo" at bar 12 says more to whoever opens
	// the score than "one direction was not read" ever can.
	examples map[string][]string
	// The articulations on each entry, and what each kind of articulation
	// is drawn with.
	artics    map[int][]int
	articChar map[int]int
	// articText says an articulation is drawn in a text font: its
	// character is a letter, not a sign.
	articText map[int]bool

	// Where every element landed, so that the marks Finale keeps apart
	// from the music can be put back onto it afterwards. places is keyed
	// by staff and bar and holds the elements in the order they are
	// played, with how far into the bar each one starts; byEntry finds one
	// by the entry it came from, which is how a slur names its ends.
	places  map[[2]int][]place
	byEntry map[int]*model.Marks
	// barAt turns Finale's number for a bar into its place in the score,
	// and partAt turns a staff's number into the part built from it. The
	// marks that govern a bar rather than a note — a change of speed, a
	// rehearsal letter — are written against those numbers and have to be
	// put back onto the right measure of the right part.
	barAt  map[int]int
	partAt map[int]int
	// Which staff and bar are being read, since an element does not know,
	// and how that staff transposes — what Finale stores is the note that
	// sounds, and a transposing staff shows another one.
	atStaff, atBar int
	transpose      model.Transposition
	// percussion says the staff being read is a drum staff, where a note
	// is a place on the staff rather than a pitch.
	percussion bool
	// perc is the instrument each note is, by the entry it belongs to and
	// its own id within it: a kick and a cymbal struck together are one
	// entry and two instruments.
	perc map[[2]int]int
}

// place is one element of one bar: how far into the bar it starts, in EDUs,
// and what can be written on it.
type place struct {
	edu   int
	marks *model.Marks
}

// marksOf is what a note, a chord or a rest can carry.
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

func (r *reader) skip(what string) { r.skipped[what]++ }

// skipExamples is how many of a kind of skipped thing are named in the
// report before it settles for counting the rest.
//
// Enough to recognise what was lost and few enough to read: a score with
// forty directions in it should say what three of them were and then say
// there are thirty-seven more, not list the lot.
const skipExamples = 3

// skipped records one thing not read, in the file's own words.
//
// The words matter more than the count. "Directions: not read (2 found)"
// sends somebody back to Finale to work out which two; "Andante at bar 1,
// Andantino mosso at bar 10" tells them what to type back in, and tells
// them at a glance whether what was lost was worth anything.
func (r *reader) skipWhat(what, detail string) {
	r.skipped[what]++
	if detail == "" || len(r.examples[what]) >= skipExamples {
		return
	}
	if r.examples == nil {
		r.examples = map[string][]string{}
	}
	r.examples[what] = append(r.examples[what], detail)
}

// atBarOf names where something is, for the report. Finale counts its bars
// from one, as a reader does.
func atBar(bar int) string { return fmt.Sprintf("at bar %d", bar) }

// read parses the XML and builds the score.
func read(data []byte, meta metadata) (*model.Score, []string, error) {
	var doc document
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, nil, fmt.Errorf("musx: the score inside is not readable: %w", err)
	}
	settle(&doc)
	return build(doc, meta, surveyXML(data))
}

// settle puts what the XML says into the shape the .mus reader leaves it
// in, so that build reads both alike: the key words split, and the repeat
// signs moved from their elements onto the bars' own fields.
func settle(doc *document) {
	splitKeys(doc)
	for i := range doc.Others.Bars {
		b := &doc.Others.Bars[i]
		b.RepeatForward = b.ForRepBar != nil
		b.RepeatBack = b.BacRepBar != nil
	}
}

// splitKeys takes the XML's key words apart the way the .mus reader takes
// the binary's: the low byte counts the accidentals as a signed byte,
// sharps up and flats down, and the high byte is the mode.
//
// Read whole, the word is right for every sharp key and wrong for every
// flat one: one flat is 0xFF, which as a number is 255. Last Christmas, in
// F, came through in C with 3321 "nonstandard key signatures" reported, and
// since Finale writes a note as a step of the key rather than as a pitch,
// every note of it a fourth too low.
func splitKeys(doc *document) {
	for i := range doc.Others.Bars {
		b := &doc.Others.Bars[i]
		if b.Key == nil {
			continue
		}
		word := *b.Key
		fifths := int(int8(uint8(word)))
		b.Key = &fifths
		b.Mode = word >> 8 & 0xff
	}
}

// build turns one Enigma document into a score, and says what it left out.
//
// This is where every musical decision in the package is made, and it is
// kept apart from the XML on purpose: a Finale file from 2012 or earlier is
// the same document written as binary, and mus.go assembles one of these
// from it. The pitch spelling, the transposing staves, the percussion
// mapping, the skip-and-report log — none of it knows or cares which
// container it came out of, which is the only reason reading the older
// format is a small job rather than a second program.
//
// census is what the file holds that this reader never looks at, counted by
// the container rather than here, since the two containers have to count it
// differently: one has element names to scan for and the other has record
// tags. It may be nil, which claims the file holds nothing unread — true of
// a file built by a test and of nothing else.
func build(doc document, meta metadata, census map[string]int) (*model.Score, []string, error) {
	rd := &reader{
		doc:      doc,
		skipped:  map[string]int{},
		examples: map[string][]string{},
		barAt:    map[int]int{},
		partAt:   map[int]int{},
		places:   map[[2]int][]place{},
		byEntry:  map[int]*model.Marks{},
		perc:     map[[2]int]int{},
	}

	score := model.NewScore()
	score.Parts = nil
	score.Identity = model.Identity{
		Title:     meta.Title,
		Subtitle:  meta.Subtitle,
		Composer:  meta.Composer,
		Copyright: meta.Copyright,
	}

	bars := rd.bars()
	endings := endingsOf(bars, &rd.doc)
	if len(bars) == 0 {
		return nil, nil, fmt.Errorf("musx: the file holds no bars of music")
	}
	staves := rd.staffOrder()
	if len(staves) == 0 {
		return nil, nil, fmt.Errorf("musx: the file holds no staves")
	}
	// Finale's numbers for the bars and the staves, against the places
	// they end up in here. Both are needed by the marks that are written
	// against a bar rather than hung on a note.
	for i, b := range bars {
		rd.barAt[b.Cmper] = i
	}
	for i, id := range staves {
		rd.partAt[id] = i
	}

	entries := map[int]*entry{}
	for i := range rd.doc.Entries.Entries {
		e := &rd.doc.Entries.Entries[i]
		entries[e.Num] = e
	}
	frames := map[int]frameSpec{}
	for _, f := range rd.doc.Others.Frames {
		if f.Part == "" {
			frames[f.Cmper] = f
		}
	}
	holds := map[[2]int]gfhold{}
	for _, h := range rd.doc.Details.Holds {
		if h.Part == "" {
			holds[[2]int{h.Staff, h.Meas}] = h
		}
	}
	specs := map[int]staffSpec{}
	for _, s := range rd.doc.Others.Staves {
		if s.Part == "" {
			specs[s.Cmper] = s
		}
	}

	// The articulations, by the entry they are attached to.
	artics := map[int][]int{}
	for _, a := range rd.doc.Details.Artics {
		if a.Part == "" {
			artics[a.Entry] = append(artics[a.Entry], a.ArticDef)
		}
	}
	rd.artics = artics
	for _, p := range rd.doc.Details.Perc {
		if p.Part == "" {
			rd.perc[[2]int{p.Entry, p.Note}] = p.Code
		}
	}
	rd.articChar = map[int]int{}
	rd.articText = map[int]bool{}
	fonts := map[int]string{}
	for _, f := range rd.doc.Others.Fonts {
		fonts[f.Cmper] = f.Name
	}
	for _, d := range rd.doc.Others.Artics {
		if d.Part == "" {
			rd.articChar[d.Cmper] = d.CharMain
			rd.articText[d.Cmper] = textFont(fonts[d.FontMain])
		}
	}
	// The tablature staves, by the instrument they are written for: the
	// notation staff of the same instrument is the guitar they are.
	tabbed := map[string]bool{}
	for _, staffID := range staves {
		if sp := specs[staffID]; sp.Notation == "tab" && sp.InstUUID != "" {
			tabbed[sp.InstUUID] = true
		}
	}

	var tabs []tabStaff
	for _, staffID := range staves {
		spec := specs[staffID]
		rd.percussion = spec.Notation == "percussion"
		// The name is also the best guess at what the staff is: Finale
		// identifies its instruments by a code of its own, and the word
		// over the staff is what a reader has to go on anyway.
		name := rd.text(spec.FullName)
		inst, known := instrumentNamed(name)
		if !known && (spec.Notation == "tab" || tabbed[spec.InstUUID]) {
			// Written in tablature, or the same instrument as a staff that
			// is: fretted, and the tuning says which.
			inst, known = rd.fretted(spec.FretInst), true
		}
		if !known {
			inst = model.AcousticGrandPiano
		}
		rd.transpose = transpositionOf(spec)
		if spec.OctaveLost && known {
			rd.transpose = withOctavesOf(rd.transpose, model.TranspositionFor(inst))
		}
		part := &model.Part{
			Name:       name,
			Instrument: inst,
			Sound:      soundFor(inst),
			Clef:       model.Treble,
			Key:        writtenKey(keyOf(bars[0], rd), spec),
			Time:       meterOf(bars[0], rd),
			Transpose:  rd.transpose,
		}
		switch {
		case spec.Notation == "tab":
			// Tablature: a line for each string, said by its tuning below.
		case len(spec.CustomLines) > 0:
			part.StaffLines = customLines(spec.CustomLines, rd)
		case spec.StaffLines != 0 && spec.StaffLines != 5:
			rd.skip("staves ruled with something other than five lines")
		}
		// The clef of the first bar is the staff's clef; a change partway
		// through is a thing gscore writes into the bar, and reading those
		// is for a later pass.
		var first *int
		if h, ok := holds[[2]int{staffID, bars[0].Cmper}]; ok {
			first = h.ClefID
		}
		if spec.Notation == "tab" {
			part.Clef = model.Treble8vb
		} else {
			part.Clef = writtenClef(spec, first, rd)
		}

		// A .mus does not say which staves are drum staves. What it says is
		// which are read from the percussion clef, and they are the same
		// staves: of the hundred and forty-four in the collection to hand,
		// every note of every one is a percussion key and no staff of any
		// other clef holds one.
		if part.Clef.IsPercussion() && rd.doc.DrumsAreKeys {
			rd.percussion = true
		}

		for at, bar := range bars {
			m := &model.Measure{
				Voices:       []*model.Voice{{}},
				RightBarline: barlineBetween(bars, at, rd),
			}
			if e := endings[at]; e != nil {
				c := *e
				c.Numbers = append([]int(nil), e.Numbers...)
				m.Ending = &c
			}
			rd.atStaff, rd.atBar = staffID, bar.Cmper
			if h, ok := holds[[2]int{staffID, bar.Cmper}]; ok {
				if h.Frame2 != 0 || h.Frame3 != 0 || h.Frame4 != 0 {
					rd.skip("second, third and fourth voices on a staff")
				}
				if h.Frame1 != 0 {
					m.Voices[0].Elements = rd.frame(frames[h.Frame1], entries, bar)
				}
			}
			// A bar with nothing in it is a bar of rest. Finale writes no
			// entries for one and draws the rest itself — and the
			// documentation says as much: completely empty measures may
			// omit their hold. Left empty here they came out as blank bars
			// in the middle of the music, which is not what the part says.
			if len(m.Voices[0].Elements) == 0 {
				rest := &model.Rest{Dur: barDuration(bar)}
				m.Voices[0].Elements = []model.Element{rest}
				// A bar of rest can still carry a dynamic for what comes
				// after it, so it is remembered like anything else.
				rd.put(0, 0, rest)
			}
			part.Measures = append(part.Measures, m)
		}
		rd.pairTies(part)
		// Under a clef with an 8 below it, what Finale keeps is what
		// sounds and what gscore keeps is what is written.
		if spec.Notation != "tab" {
			part.WriteForClef()
		}
		score.Parts = append(score.Parts, part)
		tabs = append(tabs, tabStaff{spec: spec, tab: spec.Notation == "tab"})
	}

	// The marks Finale keeps away from the music, put back on it.
	rd.expressions(score)
	openingTempo(score)
	rd.pageTexts()
	rd.shapes()
	rd.chordSymbols(score)
	rd.staffGroups(score, staves)
	// Last, because it replaces what is in the bars it covers and keeps
	// the chord symbol that was put there a moment ago.
	rd.slashStaves(score, staves)
	// Last of all, since everything before it finds a staff's bars by the
	// staff: the tablature, which may be the staff above written again.
	rd.tablature(score, tabs)

	// And everything in the file this reader never looks at, which is most
	// of what Finale writes. Counted from the document rather than from
	// what was attempted, because a thing that is never read is never
	// skipped either, and a log that stays silent about the slurs in a
	// score full of slurs is worse than no log at all.
	for what, n := range census {
		rd.skipped[what] += n
	}

	// What was left behind, said once each rather than once per note, and
	// with a few of them named: a list of kinds says what sort of thing is
	// missing and a list of examples says whether it mattered.
	var notes []string
	for _, what := range sortedKeys(rd.skipped) {
		n := rd.skipped[what]
		line := fmt.Sprintf("%s: not read (%d found)", what, n)
		if eg := rd.examples[what]; len(eg) > 0 {
			line += ": " + strings.Join(eg, ", ")
			if rest := n - len(eg); rest > 0 {
				line += fmt.Sprintf(", and %d more", rest)
			}
		}
		notes = append(notes, line)
	}
	return score, notes, nil
}

// unread names the records this importer walks past, in words rather than in
// Finale's own vocabulary: somebody reading the log wants to know that their
// slurs are gone, not that a smartShape was not handled.
//
// Several names can mean one thing to a reader — an expression is a
// textExprDef, a measExprAssign and a textBlock between them — so they share
// a phrase and are counted together.
var unread = map[string]string{
	// What is placed in the music. Finale also carries libraries of every
	// articulation, chord shape and drum map it knows whether or not the
	// piece uses one, and counting those would report two thousand chord
	// diagrams in a mass that has none — so only the records that put
	// something into this score are counted.
	// Articulations, ties, slurs, hairpins and dynamics are read, so they
	// are not in this list. What is left of those — a tempo word, an
	// ottava — is counted where it is passed over, which says how many
	// were left rather than how many the file holds.

	"tupletDef": "tuplets",

	// Repeats and their endings are read: see settle and endingsOf.
	"verse":   "lyrics",
	"chorus":  "lyrics",
	"section": "lyrics",
}

// surveyXML counts what is in a .musx that this reader does not read.
//
// A token scan rather than another unmarshal: the records are only being
// counted by name, and naming each one in a struct would mean this list
// growing a field for every kind of thing gscore cannot yet do.
func surveyXML(data []byte) map[string]int {
	dec := xml.NewDecoder(bytes.NewReader(data))
	found := map[string]int{}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if el, ok := tok.(xml.StartElement); ok {
			if what, ok := unread[el.Name.Local]; ok {
				// The score's own copy, not the one kept for each
				// extracted part, or a slur is counted once per part.
				shared := false
				for _, a := range el.Attr {
					if a.Name.Local == "part" {
						shared = true
					}
				}
				if !shared {
					found[what]++
				}
			}
		}
	}
	return found
}

// bars is the score's own measures, in order.
func (r *reader) bars() []measSpec {
	var out []measSpec
	for _, m := range r.doc.Others.Bars {
		if m.Part == "" {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Cmper < out[b].Cmper })
	return out
}

// staffOrder is which staves the score shows, top to bottom.
//
// Not the order the staffSpecs are in: those follow the order the staves were
// added to the document, which is the order somebody built the score in and
// not the order it is read in. instUsed for the score view is the answer, and
// its incis are the rows of the page.
func (r *reader) staffOrder() []int {
	var used []instUsed
	for _, u := range r.doc.Others.Used {
		if u.Cmper == 0 && u.Part == "" {
			used = append(used, u)
		}
	}
	sort.Slice(used, func(a, b int) bool { return used[a].Inci < used[b].Inci })
	var out []int
	for _, u := range used {
		out = append(out, u.Inst)
	}
	if len(out) > 0 {
		return out
	}
	// A file with no score view: fall back to the staves themselves, which
	// is at least every staff once.
	for _, s := range r.doc.Others.Staves {
		if s.Part == "" && s.Cmper < 32767 {
			out = append(out, s.Cmper)
		}
	}
	sort.Ints(out)
	return out
}

// frame walks one bar of one staff: a linked list from the frame's first
// entry to its last.
//
// Followed rather than sliced. The entry numbers are a pool, not an order —
// the documentation says in as many words that arithmetic on them means
// nothing — so the only way through is next, and the only way to stop is to
// recognise the end.
func (r *reader) frame(f frameSpec, entries map[int]*entry, bar measSpec) []model.Element {
	var out []model.Element
	seen := map[int]bool{}
	// How far into the bar the next entry starts. Finale measures it in
	// EDUs, which is what a smart shape and an expression are placed by.
	at := 0
	for num := f.StartEntry; num != 0; {
		e, ok := entries[num]
		if !ok || seen[num] {
			break // a frame pointing at nothing, or a list that loops
		}
		seen[num] = true
		if el := r.element(e, bar); el != nil {
			out = append(out, el)
			r.put(at, e.Num, el)
		}
		at += e.Dura
		if num == f.EndEntry {
			break
		}
		num = e.Next
	}
	return out
}

// put remembers where an element landed.
func (r *reader) put(edu, entryNum int, el model.Element) {
	mk := marksOf(el)
	if mk == nil {
		return
	}
	key := [2]int{r.atStaff, r.atBar}
	r.places[key] = append(r.places[key], place{edu: edu, marks: mk})
	if entryNum != 0 {
		r.byEntry[entryNum] = mk
	}
}

// element turns one entry into a note, a chord or a rest.
func (r *reader) element(e *entry, bar measSpec) model.Element {
	dur, ok := duration(e.Dura)
	if !ok {
		r.skip("notes whose length has no written form, such as a tuplet member")
		return nil
	}
	if e.IsNote == nil || len(e.Notes) == 0 {
		rest := &model.Rest{Dur: dur}
		r.articulate(&rest.Marks, e.Num)
		return rest
	}
	if len(e.Notes) > 15 {
		r.skip("entries with more noteheads than Finale allows")
	}

	key := keyOf(bar, r)
	notes := make([]*model.Note, 0, len(e.Notes))
	for _, n := range e.Notes {
		if r.percussion && !r.doc.DrumsAreKeys {
			n.HarmLev = r.percPlace(r.perc[[2]int{e.Num, n.ID}], n.HarmLev)
		}
		note := r.note(n, dur, key)
		if r.percussion && !r.doc.DrumsAreKeys {
			// Which instrument it is decides how it is drawn: a cross for
			// a cymbal, a plain head for a drum. Where the note is the
			// instrument's own key the head came with it, and there is no
			// layout here to ask anyway.
			note.Head = r.headFor(r.perc[[2]int{e.Num, n.ID}], n.HarmLev)
		}
		notes = append(notes, note)
	}
	if len(notes) == 1 {
		r.articulate(&notes[0].Marks, e.Num)
		return notes[0]
	}
	// Lowest first, which is the order everything downstream expects.
	sort.Slice(notes, func(a, b int) bool {
		return notes[a].Pitch.MIDI() < notes[b].Pitch.MIDI()
	})
	chord := &model.Chord{Notes: notes, Dur: dur}
	// A tie belongs to the notehead and is already on it; an articulation
	// belongs to the entry, so on a chord it belongs to the chord.
	r.articulate(&chord.Marks, e.Num)
	return chord
}

// note turns one notehead into a pitch.
//
// harmLev counts scale steps from middle C, so it gives the step and the
// octave on its own; harmAlt is what was done to the note by hand, over and
// above the key signature, so it gives both how the note sounds and whether
// an accidental is printed in front of it.
func (r *reader) note(n enigNote, dur model.Duration, key model.KeySignature) *model.Note {
	// harmLev counts from the tonic of the key, and the tonic is not always
	// middle C.
	//
	// Read from middle C whatever the key, every note of every piece that
	// is not in C came out wrong by the distance from C to its tonic — a
	// fourth in G, a fifth in F — with the music itself intact, since every
	// note moved together. Jingle Bells in G arrived with its guitar
	// playing F under a chord symbol saying C.
	//
	// It is also why this was not noticed: the Rossini that went through
	// this reader before is in C major, where the tonic is middle C and the
	// old reading is the right one.
	if r.percussion && !r.doc.DrumsAreKeys {
		// A drum staff has no key and no transposition: what the number
		// says is which line the note is written on. Read as a pitch it
		// came out a sixth above the staff, where Finale draws it on the
		// top line.
		idx := n.HarmLev - percussionOctave
		return &model.Note{
			Pitch: model.Pitch{
				Step:   model.Step(mod(idx, 7)),
				Octave: 4 + floorDiv(idx, 7),
			},
			Dur: dur,
		}
	}

	idx := n.HarmLev + tonicStep(key)
	sounds := model.Pitch{
		Step:   model.Step(mod(idx, 7)),
		Octave: 4 + floorDiv(idx, 7),
	}
	sounds.Alter = key.AlterFor(sounds.Step) + n.HarmAlt

	if r.percussion {
		return r.drum(sounds, dur)
	}

	out := &model.Note{
		// What Finale keeps is the note as it sounds. A clarinet's staff
		// holds the note the player reads, which is another note entirely,
		// and everything downstream — the page, the transposition, the
		// playback — is built on the written one.
		Pitch: asWritten(sounds, r.transpose),
		Dur:   dur,
	}
	if n.HarmAlt != 0 {
		out.Accidental = accidentalFor(n.HarmAlt, r)
	}
	// A tie is written on the notehead it leaves and on the one it arrives
	// at, which is how gscore holds it too.
	out.TieStart = n.TieStart != nil
	out.TieStop = n.TieEnd != nil
	return out
}

// drum turns a drum's own pitch into a note on a drum staff.
//
// On a staff of this kind the pitch is not a pitch. It is the General MIDI
// key of the instrument — 38 is the snare, 51 the ride, 44 the hi-hat played
// with the foot — and where it is written is a matter of convention, which
// Finale keeps in a percussion layout beside the staff and gscore keeps in
// model.DrumSet. So the key is looked up and the note is written where
// drummers write that instrument, which is also what makes it sound right:
// the key goes on the note and playback uses it rather than the pitch.
//
// This is not a reading of one file. Across the hundred and forty-four drum
// staves of the one collection that has any, every note of every one of them
// lands on a General MIDI percussion key and none lands anywhere else, in the
// proportions a drum part has: the ride three hundred and eighty-five times,
// the closed hi-hat a hundred and ninety-six, the snare a hundred and
// thirty-one.
//
// Read as pitches — which is what they are, in the file — the same notes draw
// a drum part two ledger lines below the staff with a flat on every cymbal.
func (r *reader) drum(sounds model.Pitch, dur model.Duration) *model.Note {
	key := sounds.MIDI()
	pn, known := model.PercussionByKey(key)
	if !known {
		// An instrument the standard kit has no place for: a tambourine, a
		// wood block, the castanets of an orchestral percussion part, each
		// of which Finale gives a staff of its own with one line. Written on
		// the middle line, which is where a staff of one instrument writes
		// everything, and said rather than drawn where its key would fall.
		r.skip("drums the standard layout has no place on the staff for")
		return &model.Note{
			Pitch:      middleLine[model.Percussion],
			Dur:        dur,
			Percussion: key,
		}
	}
	return &model.Note{
		Pitch:      model.PitchFromDiatonicIndex(pn.Step - percussionMiddle),
		Dur:        dur,
		Head:       pn.Head,
		Percussion: pn.Key,
	}
}

// customLines is how many lines gscore rules a staff Finale ruled by hand
// with: one where it is the one middle line, as a tambourine's or a snare's
// staff is, and five where it is the five lines of an ordinary staff. Any
// other set of lines is drawn as five, and said.
func customLines(lines []int, r *reader) int {
	switch {
	case len(lines) == 1 && lines[0] == 13:
		return 1
	case len(lines) == 5:
		sorted := append([]int(nil), lines...)
		sort.Ints(sorted)
		if sorted[0] == 11 && sorted[4] == 15 {
			return 0
		}
	}
	r.skip("staves ruled with something other than five lines")
	return 0
}

// percussionMiddle is the staff step the middle line is, counting half spaces
// from the bottom line — where C4 sits on a percussion staff, which is what
// model.DrumSet's own positions are measured against.
const percussionMiddle = 4

// articulate puts an entry's articulation marks on what was made of it.
//
// Finale names each kind of mark by the character it is drawn with in its
// own music font, so a staccato is a full stop and a marcato is a caret —
// the glyph is the identity. These are the characters of the font Finale has
// shipped with since the beginning; a document whose articulations have been
// redrawn by hand would need its own reading, and says so.
func (r *reader) articulate(m *model.Marks, entry int) {
	for _, def := range r.artics[entry] {
		char, ok := r.articChar[def]
		if !ok {
			r.skip("articulation marks of a kind this file defines itself")
			continue
		}
		if r.articText[def] {
			// A letter in a text font is the letter: the fingering of a
			// guitarist's right hand — p, i, m, a — or a finger's number.
			if strings.ContainsRune("pimacPIMAC012345", rune(char)) {
				m.Fingering = append(m.Fingering, string(rune(char)))
			} else {
				r.skip("articulation marks written as words")
			}
			continue
		}
		if char >= 0xE000 {
			// A SMuFL music font, which names its signs by these: the
			// font Maestro and gscore draw with.
			r.smuflArticulation(m, char)
			continue
		}
		switch char {
		case '.':
			m.AddArticulation(model.Staccato)
		case '>':
			m.AddArticulation(model.Accent)
		case '^':
			m.AddArticulation(model.Marcato)
		case 'v':
			m.AddArticulation(model.MarcatoDown)
		case '-':
			m.AddArticulation(model.Tenuto)
		case 'U', 'u':
			// The fermata, over the note and under it. Not a down-bow:
			// Last Christmas ends every part on a 'U', and every part
			// Finale printed from it ends on a fermata.
			m.AddArticulation(model.Fermata)
		case 'V':
			m.AddArticulation(model.UpBow)
		case 0xD9:
			// "tr", on one note: the timpani's roll at the end of Last
			// Christmas, printed as a trill.
			m.Trill = &model.Trill{Start: true, Stop: true}
		default:
			r.skip("articulation marks gscore has no name for")
		}
	}
}

// smuflArticulation reads an articulation drawn in a SMuFL font, by the
// code point the standard gives it; above and below the note are the same
// mark.
func (r *reader) smuflArticulation(m *model.Marks, char int) {
	switch char {
	case 0xE4A0, 0xE4A1:
		m.AddArticulation(model.Accent)
	case 0xE4A2, 0xE4A3:
		m.AddArticulation(model.Staccato)
	case 0xE4A4, 0xE4A5:
		m.AddArticulation(model.Tenuto)
	case 0xE4A6, 0xE4A7, 0xE4A8, 0xE4A9, 0xE4AA, 0xE4AB:
		m.AddArticulation(model.Staccatissimo)
	case 0xE4AC, 0xE4AD:
		m.AddArticulation(model.Marcato)
	case 0xE4B0, 0xE4B1:
		m.AddArticulation(model.Accent)
		m.AddArticulation(model.Staccato)
	case 0xE4B2, 0xE4B3:
		m.AddArticulation(model.Tenuto)
		m.AddArticulation(model.Staccato)
	case 0xE4B4, 0xE4B5:
		m.AddArticulation(model.Accent)
		m.AddArticulation(model.Staccato)
	case 0xE4B6, 0xE4B7:
		m.AddArticulation(model.Tenuto)
		m.AddArticulation(model.Accent)
	case 0xE4B8, 0xE4B9:
		m.AddArticulation(model.Marcato)
		m.AddArticulation(model.Staccato)
	case 0xE4C0, 0xE4C1, 0xE4C2, 0xE4C3, 0xE4C4, 0xE4C5, 0xE4C6, 0xE4C7, 0xE4C8, 0xE4C9:
		m.AddArticulation(model.Fermata)
	case 0xE610:
		m.AddArticulation(model.DownBow)
	case 0xE612:
		m.AddArticulation(model.UpBow)
	case 0xE566:
		m.Trill = &model.Trill{Start: true, Stop: true}
	case 0xE56C:
		m.AddArticulation(model.Mordent)
	case 0xE56D:
		m.AddArticulation(model.ShortTrill)
	case 0xE567:
		m.AddArticulation(model.Turn)
	default:
		r.skip("articulation marks gscore has no name for")
	}
}

// textFont says a font is one whose letters are letters: anything but the
// music fonts, which draw signs in their place. Their text companions —
// Finale Maestro Text, Bravura Text — are text.
func textFont(name string) bool {
	if name == "" {
		return false
	}
	if strings.Contains(name, "Text") {
		return true
	}
	for _, music := range []string{"Maestro", "Petrucci", "Engraver", "Jazz", "Broadway",
		"Bravura", "Leland", "Petaluma", "Finale", "Sebastian", "Leipzig", "Opus", "Inkpen"} {
		if strings.Contains(name, music) {
			return false
		}
	}
	return true
}

// fretted is the instrument a fretted staff is, from its tuning: a bass
// where the tuning says so or its strings are low, a guitar otherwise.
func (r *reader) fretted(id int) model.Instrument {
	for _, f := range r.doc.Others.FretInsts {
		if f.Cmper != id {
			continue
		}
		if strings.Contains(strings.ToLower(f.Name), "bass") ||
			len(f.Strings) > 0 && len(f.Strings) <= 5 && f.Strings[0] < 50 {
			return model.Instrument(33) // electric bass, fingered
		}
	}
	return model.AcousticGuitar
}

// soundFor is the sound an instrument is played with, where the catalogue
// has one for it.
func soundFor(inst model.Instrument) string {
	if s, ok := model.SoundForInstrument(inst); ok {
		return s
	}
	return ""
}

// tabStaff is what the tablature pass needs to know of each staff.
type tabStaff struct {
	spec staffSpec
	tab  bool
}

// tablature tunes the tablature staves. One that writes the staff above it
// again — the same instrument, the same notes — is that staff shown as
// tablature, holding no music of its own, which is how gscore keeps a
// guitar's notation and tab: two copies would be two things to keep in
// step. One that stands alone keeps its notes.
func (r *reader) tablature(score *model.Score, staves []tabStaff) {
	for i, st := range staves {
		if !st.tab || i >= len(score.Parts) {
			continue
		}
		p := score.Parts[i]
		tab := &model.Tablature{Frets: 24}
		for _, f := range r.doc.Others.FretInsts {
			if f.Cmper == st.spec.FretInst && len(f.Strings) > 0 {
				if f.Frets > 0 {
					tab.Frets = f.Frets
				}
				for _, s := range f.Strings {
					tab.Strings = append(tab.Strings, pitchFromMIDI(s))
				}
			}
		}
		if len(tab.Strings) == 0 {
			for _, s := range []int{64, 59, 55, 50, 45, 40} {
				tab.Strings = append(tab.Strings, pitchFromMIDI(s))
			}
		}
		p.Tab = tab
		if len(tab.Strings) > 0 && tab.Strings[len(tab.Strings)-1].MIDI() < 36 {
			p.Clef = model.Bass
		}
		if i > 0 && !staves[i-1].tab && staves[i-1].spec.InstUUID == st.spec.InstUUID &&
			sameNotes(score.Parts[i-1], p) {
			above := i - 1
			p.MirrorOf = &above
			p.Measures = nil
			p.Name = ""
			p.Transpose = score.Parts[above].Transpose
			p.Clef = score.Parts[above].Clef
		}
	}
}

// sameNotes says two staves play the same notes, bar by bar: as many of
// them, at the same pitches an octave apart or not at all.
func sameNotes(a, b *model.Part) bool {
	if len(a.Measures) != len(b.Measures) {
		return false
	}
	keys := func(m *model.Measure) []int {
		var out []int
		for _, v := range m.Voices {
			for _, el := range v.Elements {
				switch e := el.(type) {
				case *model.Note:
					out = append(out, e.Pitch.MIDI()%12)
				case *model.Chord:
					for _, n := range e.Notes {
						out = append(out, n.Pitch.MIDI()%12)
					}
				}
			}
		}
		return out
	}
	for i := range a.Measures {
		x, y := keys(a.Measures[i]), keys(b.Measures[i])
		if len(x) != len(y) {
			return false
		}
		for k := range x {
			if x[k] != y[k] {
				return false
			}
		}
	}
	return true
}

// pitchFromMIDI spells a string's open note with sharps.
func pitchFromMIDI(m int) model.Pitch {
	steps := []model.Step{model.StepC, model.StepC, model.StepD, model.StepD, model.StepE,
		model.StepF, model.StepF, model.StepG, model.StepG, model.StepA, model.StepA, model.StepB}
	alters := []int{0, 1, 0, 1, 0, 0, 1, 0, 1, 0, 1, 0}
	pc := ((m % 12) + 12) % 12
	return model.Pitch{Step: steps[pc], Octave: m/12 - 1, Alter: alters[pc]}
}

func accidentalFor(alt int, r *reader) model.Accidental {
	switch alt {
	case 1:
		return model.Sharp
	case -1:
		return model.Flat
	case 2:
		return model.DoubleSharp
	case -2:
		return model.DoubleFlat
	}
	r.skip("accidentals of more than two semitones")
	return model.NoAccidental
}

// duration turns Finale's EDUs into a written note value.
//
// A quarter note is 1024 of them, so the duration is simply that fraction of
// a whole note — but only some fractions have a written form. A value that
// cannot be spelled as a note with up to three dots belongs to a tuplet,
// whose members are stored with their real sounding length rather than the
// length they are written at, and that needs the tuplet records to undo.
func duration(edu int) (model.Duration, bool) {
	if edu <= 0 {
		return model.Duration{}, false
	}
	d := model.Duration{Num: edu, Den: eduWhole}.Reduced()
	if _, _, ok := d.Written(); !ok {
		return model.Duration{}, false
	}
	return d, true
}

// meterOf reads a bar's time signature.
//
// Finale stores how many beats the bar has and how long a beat is, which is
// not a time signature until it is asked what kind of beat it is. A beat of
// three parts — a dotted value — is a compound meter, and six eighths in two
// beats is written 6/8 rather than 2/1536.
func meterOf(bar measSpec, r *reader) model.TimeSignature {
	beats, div := bar.Beats, bar.DivBeat
	if beats <= 0 || div <= 0 {
		r.skip("bars with no time signature")
		return model.TimeSignature{Beats: 4, BeatValue: 4}
	}
	if div%3 == 0 {
		if unit := div / 3; isNoteValue(unit) {
			return model.TimeSignature{Beats: beats * 3, BeatValue: eduWhole / unit}
		}
	}
	if isNoteValue(div) {
		return model.TimeSignature{Beats: beats, BeatValue: eduWhole / div}
	}
	r.skip("time signatures whose beat is not a note value")
	return model.TimeSignature{Beats: 4, BeatValue: 4}
}

// isNoteValue says whether an EDU count is a plain note value — a power of
// two that divides a whole note.
func isNoteValue(edu int) bool {
	return edu > 0 && edu <= eduWhole && eduWhole%edu == 0 && edu&(edu-1) == 0
}

// keyOf reads a bar's key signature.
//
// Finale counts sharps up and flats down, as everything does. What it also
// allows is a signature that is not a count of either — a scale with its own
// pattern of accidentals — and that is still left for a later pass rather
// than guessed at, because there is nowhere in a gscore key signature to put
// one.
//
// The mode arrives separately and only from a .mus, which is why it is read
// here and not derived: the same seven accidentals are G minor or B flat
// major depending on it, the staff looks identical either way, and the
// difference shows up in how a chord over that bar is named.
func keyOf(bar measSpec, r *reader) model.KeySignature {
	if bar.Key == nil {
		return model.KeySignature{}
	}
	k := *bar.Key
	if k < -7 || k > 7 {
		r.skip("nonstandard key signatures")
		return model.KeySignature{}
	}
	key := model.KeySignature{Fifths: k}
	if bar.Mode >= int(model.Major) && bar.Mode <= int(model.Locrian) {
		key.Mode = model.Mode(bar.Mode)
	} else if bar.Mode != 0 {
		r.skip("modes gscore has no name for")
	}
	return key
}

// clefOf maps Finale's clef numbers onto the clefs gscore draws.
//
// The numbers are positions in Finale's own clef table, which can be changed
// per document; these are the defaults, which is what all but a hand-altered
// file uses.
func clefOf(id int, r *reader) model.Clef {
	switch id {
	case 0:
		return model.Treble
	case 1:
		return model.Alto
	case 2:
		return model.Tenor
	case 3:
		return model.Bass
	case 4, 12:
		return model.Percussion
	case 5:
		// Treble with an 8 under it, a guitar's and a tenor's: what is
		// written sounds an octave down. Finale keeps what sounds, so the
		// staff is moved up to where it is written once it is read — see
		// the staff loop.
		return model.Treble8vb
	case 6:
		// Bass with an 8 under it, a bass guitar's, the same way round.
		return model.Bass8vb
	}
	r.skip("clefs gscore has no name for")
	return model.Treble
}

func barlineOf(style string, r *reader) model.BarlineStyle {
	switch style {
	case "", "normal", "default":
		return model.BarSingle
	case "double", "thin":
		return model.BarDouble
	case "final", "heavy":
		return model.BarFinal
	case "none", "invisible":
		return model.BarNone
	}
	r.skip("barlines of a kind gscore does not draw")
	return model.BarSingle
}

// endingsOf lays the first and second endings' brackets over the bars, by
// their place in bars.
//
// Finale stores where a bracket opens and which times through it is for,
// and not where it closes; it draws one to the end of the repeat it is
// part of. So a bracket runs from its bar to the first bar after it that
// sends the music back, and is closed there with a hook. One that nothing
// sends back from — the last ending, which the music goes on from — covers
// its own bar and is left open, which is how it is printed.
func endingsOf(bars []measSpec, doc *document) []*model.Ending {
	out := make([]*model.Ending, len(bars))
	place := map[int]int{}
	for i, b := range bars {
		place[b.Cmper] = i
	}
	passes := map[int][]int{}
	for _, p := range doc.Others.Passes {
		if p.Part == "" {
			passes[p.Cmper] = p.Acts
		}
	}
	opens := map[int]bool{}
	for _, e := range doc.Others.Endings {
		if at, ok := place[e.Cmper]; ok {
			opens[at] = true
		}
	}
	for _, e := range doc.Others.Endings {
		at, ok := place[e.Cmper]
		if !ok || out[at] != nil {
			continue
		}
		var numbers []int
		for _, n := range passes[e.Cmper] {
			if n > 0 {
				numbers = append(numbers, n)
			}
		}
		if len(numbers) == 0 {
			continue
		}
		last, open := at, true
		for j := at; j < len(bars); j++ {
			if j > at && (opens[j] || bars[j].RepeatForward) {
				break
			}
			if bars[j].RepeatBack {
				last, open = j, false
				break
			}
		}
		for j := at; j <= last; j++ {
			out[j] = &model.Ending{Numbers: numbers, Start: j == at, Stop: j == last, Open: open && j == last}
		}
	}
	return out
}

// barlineBetween is the one mark drawn between a bar and the next.
//
// A score shows a single sign there and gscore stores a single style, on the
// bar it stands after. Finale says it from both sides: the bar that closes a
// repeated section carries the backward sign, and the bar that opens the
// next one carries the forward sign on its own left-hand edge. So a forward
// sign is read off the bar after the one it is stored on, and a section that
// ends where another begins — dots, heavy line, dots — comes out as the one
// mark it is printed as.
func barlineBetween(bars []measSpec, at int, r *reader) model.BarlineStyle {
	closing := barlineOf(bars[at].Barline, r)
	end := bars[at].RepeatBack
	start := at+1 < len(bars) && bars[at+1].RepeatForward
	// Finale does not store the sign at the end of a piece. The style it
	// keeps for the last bar is the ordinary one — a final barline would be
	// the third style and that style does not occur once in the files
	// anybody has counted — so the thin-thick line at the end is drawn
	// because the music has stopped, and that is why it is drawn here. A
	// last bar that says something else of its own keeps it: a piece can
	// end on a repeat, and one that ends on a double bar meant the double
	// bar.
	if at == len(bars)-1 && closing == model.BarSingle && !end {
		return model.BarFinal
	}
	switch {
	case start && end:
		return model.BarRepeatBoth
	case end:
		return model.BarRepeatEnd
	case start:
		// A repeat opening after a double bar is the repeat sign: Finale
		// prints it in place of the double bar, whose job — a new section
		// starts here — the sign's own heavy line does. Last Christmas
		// marks the bar before its chorus double and the chorus repeated,
		// and every part prints the chorus's repeat sign. After a final
		// bar it is not something one mark can say, and the bar already
		// written is the more important of the two.
		if closing == model.BarSingle || closing == model.BarNone || closing == model.BarDouble {
			return model.BarRepeatStart
		}
	}
	return closing
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func mod(a, b int) int {
	m := a % b
	if m < 0 {
		m += b
	}
	return m
}

func sortedKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// text resolves a staff's name: a textBlock cmper, which names a line of raw
// text, which is Finale's markup with the words somewhere inside it.
//
//	^fontid(2)^size(14)^nfx(0)Clarinette en Sib
//
// The tags say what it is set in, which gscore decides for itself, so what
// is wanted is everything that is not a tag.
func (r *reader) text(block int) string {
	if block == 0 {
		return ""
	}
	id, tag := 0, ""
	for _, b := range r.doc.Others.Blocks {
		if b.Part == "" && b.Cmper == block {
			id, tag = b.TextID, b.Tag
			break
		}
	}
	if id == 0 {
		return ""
	}
	pool := r.doc.Texts.Blocks
	if tag == "expression" {
		pool = r.doc.Texts.Exprs
	}
	for _, t := range pool {
		if t.Number == id {
			return enigmaText(t.Text)
		}
	}
	return ""
}

// enigmaText is one piece of Finale's tagged text with the tags taken out.
func enigmaText(s string) string {
	return strings.TrimSpace(enigmaTags.ReplaceAllString(smuflSigns.Replace(musicRuns(enigmaSymbols.Replace(s))), ""))
}

// smuflSigns are the notes of a metronome mark as a SMuFL font draws them,
// by their code points. They are private characters and never letters, in
// whatever font a run says it is in: a mark typed in Maestro reads
// "Moderato", the metronome's quarter note U+ECA5, and "= 120".
var smuflSigns = strings.NewReplacer(
	// The notes as notes (U+E1D2 on) and as a metronome mark draws them,
	// a little larger (U+ECA2 on); Maestro writes the second.
	"\ue1d2", "𝅝", "\ue1d3", "𝅗𝅥", "\ue1d5", "♩", "\ue1d7", "♪", "\ue1d9", "𝅘𝅥𝅯",
	"\ue1e7", ".",
	"\ueca2", "𝅝", "\ueca3", "𝅗𝅥", "\ueca5", "♩", "\ueca7", "♪", "\ueca9", "𝅘𝅥𝅯",
	"\uecb7", ".",
)

// musicRuns turns the stretches of a text set in one of Finale's music-text
// fonts into the signs they print as.
//
// A metronome mark in a tempo is typed as letters in a font whose letters
// are notes: "Moderato (♩ = c. 108)" is stored as "Moderato" and then, in
// EngraverTextT, "{q = c 108}" — the brace drawn as a bracket, q as a
// crotchet and c as "c.". Taken out of its font it reads as the letters,
// which is what Last Christmas printed before this.
//
// A run is in a music font where the tag says so — ^fontMus — or where it
// names one of the music fonts themselves. The fonts that keep ordinary
// letters, as MaestroTimes and JazzText do, are not among them.
func musicRuns(s string) string {
	if !strings.Contains(s, "^font") {
		return s
	}
	var b strings.Builder
	music := false
	for len(s) > 0 {
		loc := enigmaFont.FindStringSubmatchIndex(s)
		if loc == nil {
			b.WriteString(musicLetters(s, music))
			break
		}
		b.WriteString(musicLetters(s[:loc[0]], music))
		b.WriteString(s[loc[0]:loc[1]])
		kind, name := s[loc[2]:loc[3]], strings.TrimSpace(s[loc[4]:loc[5]])
		music = kind == "fontMus" || musicTextFonts[name]
		s = s[loc[1]:]
	}
	return b.String()
}

// typedMetronome is a metronome mark at the end of a tempo's words: the
// words, a bracket, the note, a dot, the equals sign, "c." and the number.
var typedMetronome = regexp.MustCompile(`^(.*?)\s*(\()?\s*(♩|♪|𝅗𝅥|𝅝|𝅘𝅥𝅯)(\.)?\s*=\s*(c\.\s*)?(\d+)\s*\)?\s*$`)

var metronomeUnits = map[string]model.Duration{
	"𝅝": {Num: 1, Den: 1}, "𝅗𝅥": {Num: 1, Den: 2}, "♩": {Num: 1, Den: 4},
	"♪": {Num: 1, Den: 8}, "𝅘𝅥𝅯": {Num: 1, Den: 16},
}

// enigmaFont is a font tag: its kind and the name it is given.
var enigmaFont = regexp.MustCompile(`\^(fontMus|fontTxt|fontNum|font)\(([^,)]*)[^)]*\)`)

// musicTextFonts are the music fonts, whose letters are all drawn as
// music, for a run that names one without the ^fontMus that says so. Not
// their text companions — JazzText, Broadway Copyist Text — whose letters
// are letters: a trumpet's staff is called "Trumpet in B♭" in JazzText, and
// read as music it was a "Trump♪t".
var musicTextFonts = map[string]bool{
	"Maestro": true, "EngraverFontSet": true, "Engraver Font Set": true,
	"Petrucci": true, "Jazz": true, "Broadway Copyist": true,
}

// musicLetters is one run of text: as it is, or read as the signs a
// music-text font draws in place of its letters. Only the signs a
// metronome mark is made of are read; a letter with no sign here is left
// as the letter.
func musicLetters(s string, music bool) string {
	if !music {
		return s
	}
	// The letters between the tags, and not the tags: "^size(12)" stays
	// what it is.
	var b strings.Builder
	at := 0
	for _, loc := range enigmaTags.FindAllStringIndex(s, -1) {
		b.WriteString(musicTextSigns.Replace(s[at:loc[0]]))
		b.WriteString(s[loc[0]:loc[1]])
		at = loc[1]
	}
	b.WriteString(musicTextSigns.Replace(s[at:]))
	return b.String()
}

var musicTextSigns = strings.NewReplacer(
	"w", "𝅝", "h", "𝅗𝅥", "q", "♩", "e", "♪", "x", "𝅘𝅥𝅯",
	"{", "(", "}", ")", "c", "c.",
)

// enigmaTags matches Finale's inline markup: a caret, a word, and what it
// takes in brackets.
var enigmaTags = regexp.MustCompile(`\^[A-Za-z]+\([^)]*\)|\^[A-Za-z]+`)

// enigmaSymbols are the marks Finale writes into text as an instruction
// instead of as a letter, and which have to become letters again here rather
// than be stripped with the formatting around them.
//
// A trumpet's staff is called "Trumpet in B^flat() 1", and the flat is a sign
// in the name, not a note about how to draw it: taken out with the font tags
// the staff is called "Trumpet in B", which is an instrument in a different
// key. The flat is the only one of these the files to hand use — five hundred
// and seven times across the two collections — and the sharp and the natural
// are the same insert from the same menu, written the same way. The copyright
// sign is here for the same reason and is the one that turns up in a
// copyright line rather than a name.
var enigmaSymbols = strings.NewReplacer(
	"^flat()", "♭",
	"^sharp()", "♯",
	"^natural()", "♮",
	"^cprsym()", "©",
)

// transpositionOf reads how far a staff is written from where it sounds.
//
// Finale says it the way a player's part is described rather than the way a
// tuner would: so many scale steps up, and so many sharps added to the key
// signature. A B flat clarinet is one step up and two sharps; a baritone
// saxophone is twelve steps — an octave and a sixth — and three sharps.
//
// The semitones come from the sharps: each sharp is a fifth, and seven
// fifths wrap round to the same note a semitone at a time, so the interval
// within the octave is the number of sharps times seven. The octaves come
// from the steps.
func transpositionOf(s staffSpec) model.Transposition {
	interval, adjust := s.Transposition.Interval, s.Transposition.Adjust
	if interval == 0 && adjust == 0 {
		return model.Transposition{}
	}
	// Written above sounding, so the staff sounds below what is written and
	// every part of this is negative.
	return model.Transposition{
		Diatonic:     -mod(interval, 7),
		Chromatic:    -mod(adjust*7, 12),
		OctaveChange: -floorDiv(interval, 7),
	}
}

// withOctavesOf puts back the octaves a .mus leaves out.
//
// What the file gives is the interval folded into one octave, which is the
// right note and can be the wrong one by an octave or two: a tenor
// saxophone and a soprano are both written a second above where they sound,
// and the tenor is an octave lower again. Where the staff carries a name
// gscore knows, the instrument says which — a tenor saxophone is a tenor
// saxophone wherever it is written down — and that is a better answer than
// leaving every large instrument in the register of a small one.
//
// It is only taken when the two agree on the interval within the octave, so
// the name is trusted to settle a question the file does not answer and
// never to overrule one it does. A staff named for one instrument and
// transposed like another keeps what the file says, because at that point
// the name is the thing that is wrong.
func withOctavesOf(read, usual model.Transposition) model.Transposition {
	if usual.Diatonic != read.Diatonic || usual.Chromatic != read.Chromatic {
		return read
	}
	read.OctaveChange = usual.OctaveChange
	return read
}

// barDuration is how much time a bar holds, for the rest that fills an empty
// one.
func barDuration(bar measSpec) model.Duration {
	if bar.Beats > 0 && bar.DivBeat > 0 {
		return model.Duration{Num: bar.Beats * bar.DivBeat, Den: eduWhole}.Reduced()
	}
	return model.Duration{Num: 1, Den: 1}
}

// instrumentNamed guesses the instrument from the word written over the
// staff.
//
// Finale identifies its instruments by a code of its own — a UUID per entry
// in its library — and the library is not in the file. The name is what is
// left, and it is what a reader has to go on anyway.
//
// The list itself is shared with every other reader that has to guess, in
// model.InstrumentNamed. What is added here is the one answer only this
// reader is entitled to: "alto" on its own. These scores are instrumental and
// French, where that word is the viola; in a song it is a singer, which is
// why the shared guesser will not call it either way.
func instrumentNamed(name string) (model.Instrument, bool) {
	if inst, ok := model.InstrumentNamed(name); ok {
		return inst, true
	}
	if strings.Contains(strings.ToLower(name), "alto") {
		return model.Viola, true
	}
	return 0, false
}

// pairTies joins each tied note to the note it is held into, and takes away
// the ties that go nowhere.
//
// Finale marks the note a tie leaves, and only sometimes the note it arrives
// at: in the score this was written against, ninety notes start a tie and
// thirty-five end one. The rest rely on the reader to find the note of the
// same pitch that follows — and following it means leaving the bar, because
// a bar's notes are their own linked list and a tie over a barline points
// out of it.
//
// Left to itself the engraver ties a note to the next note of that pitch
// wherever it is, so an unpaired tie came out as a curve sweeping across
// whole systems — which is what the flute part looked like before this: a
// line of music with slurs drawn over five bars at a time.
//
// A tie onto the very next note at another pitch is a slur. Finale draws
// it, as a short curve from the one note to the other: Last Christmas has
// forty-four of them, an E into the F after it and the like, printed on
// every part. A tie is the wrong name for a curve between two pitches and
// a slur is the right one, and dropping them lost marks the parts show.
func (r *reader) pairTies(p *model.Part) {
	// Every note and chord of the staff in reading order, bars and all;
	// and for each, whether a rest comes before the next one.
	var line []model.Element
	var restAfter []bool
	for _, m := range p.Measures {
		if len(m.Voices) == 0 {
			continue
		}
		for _, el := range m.Voices[0].Elements {
			switch el.(type) {
			case *model.Note, *model.Chord:
				line = append(line, el)
				restAfter = append(restAfter, false)
			case *model.Rest:
				if len(restAfter) > 0 {
					restAfter[len(restAfter)-1] = true
				}
			}
		}
	}

	heads := func(el model.Element) []*model.Note {
		switch e := el.(type) {
		case *model.Note:
			return []*model.Note{e}
		case *model.Chord:
			return e.Notes
		}
		return nil
	}

	for i, el := range line {
		var next []*model.Note
		if i+1 < len(line) {
			next = heads(line[i+1])
		}
		for _, n := range heads(el) {
			if !n.TieStart {
				continue
			}
			tied := false
			for _, m := range next {
				if m.Pitch == n.Pitch {
					m.TieStop = true
					tied = true
					break
				}
			}
			if !tied && len(next) > 0 && !restAfter[i] {
				// Onto the next note at another pitch: a slur, as drawn.
				n.TieStart = false
				if marksOf(el).SlurStart == 0 {
					marksOf(el).SlurStart = 1
					marksOf(line[i+1]).SlurStop++
				}
				tied = true
			}
			if !tied {
				// A tie into nothing is not a tie. Saying so beats drawing
				// one across the page.
				n.TieStart = false
				r.skip("ties Finale left on a note that is not held into " +
					"the next one")
			}
		}
	}
}

/*
 * The marks Finale keeps apart from the notes
 *
 * A dynamic, a slur and a hairpin are not written on the note in a Finale
 * file. They are rows in lists of their own, and each one says where it
 * lands: a staff, a bar, and either an entry or a position in the bar
 * measured in EDUs. Nothing in the music points back at them, so they are
 * read last, once every note is in place and can be found again.
 */

// at finds what is written on the music at a point in a bar.
//
// The element starting exactly there, or else the last one starting before
// it — which is what "under this beat" means when the mark is placed
// between two notes.
func (r *reader) at(staff, bar, edu int) *model.Marks {
	ps := r.places[[2]int{staff, bar}]
	if len(ps) == 0 {
		return nil
	}
	best := ps[0]
	for _, p := range ps {
		if p.edu > edu {
			break
		}
		best = p
	}
	return best.marks
}

// finaleDynamics is Finale's own ladder of velocities, which is how a
// dynamic is written down in a way that can be read without its font.
//
// The mark itself is a character of Maestro — "ë" for fortississimo — and
// reading that would mean carrying a table of one font's layout and being
// wrong for every document that uses another. The velocity says the same
// thing in a number: Finale's defaults climb in thirteens, and a document
// that has been edited still lands nearest the rung it means.
var finaleDynamics = []struct {
	velocity int
	dynamic  model.Dynamic
}{
	{10, model.PPPP}, {23, model.PPP}, {36, model.PP}, {49, model.Piano},
	{62, model.MP}, {75, model.MF}, {88, model.Forte}, {101, model.FF},
	{114, model.FFF}, {127, model.FFFF},
}

// dynamicFor turns a velocity into the dynamic nearest it.
func dynamicFor(velocity int) model.Dynamic {
	best, by := model.DynamicNone, 0
	for _, d := range finaleDynamics {
		gap := velocity - d.velocity
		if gap < 0 {
			gap = -gap
		}
		if best == model.DynamicNone || gap < by {
			best, by = d.dynamic, gap
		}
	}
	return best
}

// pageTexts reports the words laid on a page rather than on the music.
//
// Most of them are not words at all. Finale builds its headers and footers
// out of inserts — a title block is the single token ^title(), a footer is
// ^page(0) — and fills them in from what the file says it is called. gscore
// has those from the same place and writes its own, so a page made of
// inserts has lost nothing and saying "seven text blocks were not read"
// about it sends somebody looking for seven things that are already there.
//
// What is worth reporting is a page carrying words somebody typed: a
// dedication, a note to the player, an instruction at the front. Those have
// nowhere to go in a score that keeps its text with the music, so they are
// named — in their own words, which is the only way to judge whether they
// mattered.
func (r *reader) pageTexts() {
	for _, t := range r.doc.Others.PageTexts {
		if t.Part != "" {
			continue
		}
		words := r.text(t.Block)
		if words == "" {
			continue
		}
		where := "on the page"
		if t.Page > 0 {
			where = fmt.Sprintf("on page %d", t.Page)
		}
		r.skipWhat("words laid on the page rather than on the music",
			fmt.Sprintf("%q %s", words, where))
	}
}

// expressions writes the marks Finale keeps away from the music back onto
// it: the dynamics, the tempo words, the rehearsal letters and the
// directions to the player.
//
// Finale says such a mark in three records. A markingsCategory says what
// kind of thing it is, a textExprDef is the mark itself — its words, and
// what it does to playback — and a measExprAssign is one place it is
// written. Which kind it is decides where it belongs in a score: a tempo
// word governs a bar, a rehearsal letter names one, and a direction hangs
// on the note it stands over.
func (r *reader) expressions(score *model.Score) {
	cats := map[int]string{}
	for _, c := range r.doc.Others.Categories {
		if c.Part == "" {
			cats[c.Cmper] = c.Type
		}
	}
	defs := map[int]textExprDef{}
	for _, d := range r.doc.Others.Exprs {
		if d.Part == "" {
			defs[d.Cmper] = d
		}
	}
	for _, a := range r.doc.Others.ExprPlaces {
		if a.Part != "" {
			continue
		}
		def, ok := defs[a.Expr]
		if !ok {
			r.skip("expressions whose definition is missing from the file")
			continue
		}
		words := def.Words
		if words == "" {
			words = r.text(def.Block)
		}
		switch cats[def.Category] {
		case "dynamics":
			r.dynamicMark(a, def, words)
		case "tempoMarks", "tempoAlts":
			r.tempoMark(score, a, def, words)
		case "rehearsalMarks":
			r.rehearsalMark(score, a, def, words)
		default:
			// Expressive text, technique text, and whatever a document has
			// made its own categories for: all of them are words written
			// on a note, which is what a direction is.
			r.direction(a, def, words)
		}
	}
}

// dynamicMark writes a dynamic onto the note it stands over.
//
// The mark is drawn as a character of Finale's music font, which is of no
// use to anybody else: "ë" is fortississimo only if you have Maestro and
// know its layout. What the definition also carries is what the mark does,
// and that reads the same everywhere — a velocity, which is the dynamic
// said in numbers.
func (r *reader) dynamicMark(a measExprAssign, def textExprDef, words string) {
	d := dynamicFor(def.Value)
	if def.PlayType != "amplitude" || d == model.DynamicNone {
		// A word filed under dynamics that does not sound like one: "sfz"
		// spelled out, "sempre p". It is a direction, and reads as one.
		r.direction(a, def, words)
		return
	}
	if a.Staff <= 0 {
		r.skipWhat("dynamics written across a group of staves at once",
			detailOf(words, a.Meas))
		return
	}
	mk := r.at(a.Staff, a.Meas, a.EduOff)
	if mk == nil {
		r.skipWhat("dynamics on a bar this reader found nothing in",
			detailOf(words, a.Meas))
		return
	}
	mk.Dynamic = d
}

// tempoMark writes a change of speed over its bar.
//
// A tempo word and a metronome mark are one thing in Finale and one thing
// here: "Andantino mosso" with no speed behind it is a mark with words and
// no number, and the score goes on at the speed it was already going.
func (r *reader) tempoMark(score *model.Score, a measExprAssign, def textExprDef, words string) {
	t := model.Tempo{Text: words}
	// Only a mark that drives playback carries a speed. The rest are words
	// — which is most of them, and is why a tempo with no number has to be
	// a thing this score can hold.
	if def.PlayType == "time" && def.Value > 0 {
		if unit, ok := duration(def.Beat); ok {
			t.BPM, t.Unit = def.Value, unit
		}
	}
	// A metronome mark typed into the words — "Moderato (♩ = c. 108)" —
	// is the mark itself, and is drawn as one: the words, then the note
	// and the number. Left in the words, a speed that plays is printed a
	// second time after them.
	if m := typedMetronome.FindStringSubmatch(words); m != nil {
		unit, ok := metronomeUnits[m[3]]
		if ok && m[4] != "" {
			unit = unit.Scale(3, 2)
		}
		n, _ := strconv.Atoi(m[6])
		if ok && n > 0 {
			t.Text = strings.TrimSpace(m[1])
			t.Parens = m[2] != ""
			t.Circa = m[5] != ""
			if t.BPM == 0 {
				t.BPM, t.Unit = n, unit
			} else if t.Unit.Cmp(unit) != 0 {
				// Played in another beat than it is printed in: the
				// speed in the printed one, which is the same speed.
				t.BPM = int(float64(t.BPM)*t.Unit.Float()/unit.Float() + 0.5)
				t.Unit = unit
			}
		}
	}
	if t.Text == "" && t.BPM == 0 {
		r.skipWhat("tempo marks with no words and no speed in them", atBar(a.Meas))
		return
	}
	m := r.measureFor(score, a.Staff, a.Meas)
	if m == nil {
		r.skipWhat("tempo marks on a bar this reader did not build",
			detailOf(words, a.Meas))
		return
	}
	if m.Tempo != nil {
		// The same mark written over every staff of the system, which is
		// how Finale spells one direction to the whole band.
		return
	}
	m.Tempo = &t
}

// openingTempo makes the tempo written over the first bar the speed the
// score starts in, which is where the score keeps it; left on the bar as
// well, it is printed twice. A score with nothing written there starts at
// the speed it always has, and prints none: Finale draws no tempo nobody
// wrote.
func openingTempo(score *model.Score) {
	var first *model.Tempo
	for _, p := range score.Parts {
		if len(p.Measures) > 0 && p.Measures[0].Tempo != nil {
			if first == nil {
				first = p.Measures[0].Tempo
			}
			p.Measures[0].Tempo = nil
		}
	}
	switch {
	case first == nil:
		score.Tempo.Hidden = true
	case first.BPM == 0:
		// Words and no speed: the speed it has, unprinted.
		t := *first
		t.BPM, t.Unit, t.Silent = score.Tempo.BPM, score.Tempo.Unit, true
		score.Tempo = t
	default:
		score.Tempo = *first
	}
}

// rehearsalMark names a bar with the letter a conductor calls it by.
func (r *reader) rehearsalMark(score *model.Score, a measExprAssign,
	def textExprDef, words string) {

	m := r.measureFor(score, a.Staff, a.Meas)
	if words == "" && def.Numbered && m != nil {
		// A mark Finale numbers rather than letters: what it prints is the
		// bar, and the bar is a thing this knows. Which is the difference
		// between the two kinds — a letter depends on how many marks came
		// before it and has to be refused, a number does not.
		words = strconv.Itoa(r.barAt[a.Meas] + 1)
	}
	if words == "" {
		// Finale can letter a score as it goes, in which case the mark
		// carries a style and no letter and the letters are whatever the
		// sequence makes them. Working that out means following every
		// marker in the piece, and a letter guessed wrong is worse than a
		// letter missing: a rehearsal mark is an address.
		r.skipWhat("rehearsal marks Finale letters by itself", atBar(a.Meas))
		return
	}
	if m == nil {
		r.skipWhat("rehearsal marks on a bar this reader did not build",
			detailOf(words, a.Meas))
		return
	}
	if m.Marker == "" {
		m.Marker = words
	}
}

// direction writes words on the note they stand over: "solo", "pizz.",
// "dolce", "rit." — anything said to the player that is not a dynamic.
func (r *reader) direction(a measExprAssign, def textExprDef, words string) {
	if words == "" {
		// A mark drawn as a character of Finale's own music font rather
		// than as words: the sign for a breath, a pedal, a bowing. Reading
		// it would mean carrying a table of one font's layout and being
		// wrong for every document set in another.
		r.skipWhat("marks drawn as characters of Finale's music font", atBar(a.Meas))
		return
	}
	if a.Staff <= 0 {
		r.skipWhat("directions written across a group of staves at once",
			detailOf(words, a.Meas))
		return
	}
	mk := r.at(a.Staff, a.Meas, a.EduOff)
	if mk == nil {
		r.skipWhat("directions on a bar this reader found nothing in",
			detailOf(words, a.Meas))
		return
	}
	where := model.PlacementAuto
	switch def.Vert {
	case "aboveStaffOrEntry":
		where = model.PlacementAbove
	case "belowStaffOrEntry":
		where = model.PlacementBelow
	}
	mk.Texts = append(mk.Texts, model.TextMark{Text: words, Placement: where})
}

// measureFor is the bar a mark written over a staff belongs to.
//
// A mark written against a list of staves rather than one of them — which
// is how Finale says "this is for the whole band" — belongs to the top
// staff, because that is where a score prints it.
func (r *reader) measureFor(score *model.Score, staff, bar int) *model.Measure {
	i, ok := r.barAt[bar]
	if !ok {
		return nil
	}
	pi := 0
	if staff > 0 {
		p, ok := r.partAt[staff]
		if !ok {
			return nil
		}
		pi = p
	}
	if pi >= len(score.Parts) || i >= len(score.Parts[pi].Measures) {
		return nil
	}
	return score.Parts[pi].Measures[i]
}

// detailOf is one line of the report: what the mark said and where it was.
func detailOf(words string, bar int) string {
	if words == "" {
		return atBar(bar)
	}
	return fmt.Sprintf("%q %s", words, atBar(bar))
}

// shapes draws the slurs and hairpins back over the music.
func (r *reader) shapes() {
	for _, sh := range r.doc.Others.Shapes {
		if sh.Part != "" || sh.Hidden != nil {
			continue
		}
		switch {
		case strings.Contains(strings.ToLower(sh.ShapeType), "slur"):
			// A slur hangs on its two entries, which is the one kind of
			// shape that says exactly which notes it joins.
			from, to := r.byEntry[sh.Start.Entry], r.byEntry[sh.End.Entry]
			if from == nil || to == nil {
				r.skip("slurs whose notes are not in the part this reader built")
				continue
			}
			if from == to {
				// A slur from a note to itself is nothing to draw, and
				// both ends on one note would be a curve over no music.
				continue
			}
			from.SlurStart = 1
			to.SlurStop = 1
		case sh.ShapeType == "cresc", sh.ShapeType == "decresc":
			kind := model.Crescendo
			if sh.ShapeType == "decresc" {
				kind = model.Diminuendo
			}
			from := r.at(sh.Start.Inst, sh.Start.Meas, sh.Start.Edu)
			to := r.at(sh.End.Inst, sh.End.Meas, sh.End.Edu)
			if from == nil || to == nil {
				r.skip("hairpins over a bar this reader found nothing in")
				continue
			}
			if from == to {
				from.Hairpin = &model.Hairpin{Kind: kind, Start: true, Stop: true}
				continue
			}
			from.Hairpin = &model.Hairpin{Kind: kind, Start: true}
			to.Hairpin = &model.Hairpin{Kind: kind, Stop: true}
		default:
			// Ottavas, trills, glissandi, bracketed lines: each needs its
			// own reading and none of them is a guess worth making.
			r.skip("lines over the music other than slurs and hairpins")
		}
	}
}

/*
 * Where harmLev counts from, and what it counts
 *
 * Two things about a Finale note are not what they look like. It is written
 * down as a displacement from the tonic of the key rather than from middle
 * C, and the note it describes is the one that sounds rather than the one on
 * the staff. Both are invisible in a piece in C major played by instruments
 * that do not transpose, which is exactly the kind of file this reader was
 * built against.
 */

// tonicStep is how far the key's tonic is above middle C, in diatonic steps.
//
// A fifth up the circle is four steps up the scale, which is all this is: C
// is 0, G is 4, D is 1, F is 3. A minor key counts from its own tonic, five
// steps above the major one that shares its signature.
func tonicStep(key model.KeySignature) int {
	step := mod(4*key.Fifths, 7)
	if key.Mode == model.Minor {
		step = mod(step+5, 7)
	}
	return step
}

// asWritten turns the note that sounds into the note on the staff.
//
// A transposition says what a staff sounds against what it shows — sounding
// is written plus the interval — so the written note is the sounding one
// with that interval taken back off. The diatonic part decides which line
// the note sits on and the chromatic part decides its accidental, and they
// are not the same number: a B flat clarinet reads a step up and sounds two
// semitones down.
func asWritten(sounds model.Pitch, t model.Transposition) model.Pitch {
	if t == (model.Transposition{}) {
		return sounds
	}
	idx := sounds.DiatonicIndex() - (t.Diatonic + 7*t.OctaveChange)
	out := model.Pitch{
		Step:   model.Step(mod(idx, 7)),
		Octave: 4 + floorDiv(idx, 7),
	}
	// Whatever accidental makes the written note sound like the one Finale
	// wrote down, which is the one thing that must not be guessed at.
	plain := model.Pitch{Step: out.Step, Octave: out.Octave}
	out.Alter = sounds.MIDI() - (t.Chromatic + 12*t.OctaveChange) - plain.MIDI()
	return out
}

// writtenClef is the clef a staff reads from.
//
// gscore keeps a transposing staff's music as the player reads it, so the
// clef has to be the written one as well, and for some instruments that is
// not the clef the music sounds in. Finale keeps the two apart on exactly
// the staves that need it: where the staff says its clef moves along with
// its pitches, the staff carries the clef it is read from and the bars carry
// the one it sounds in.
//
// A baritone saxophone is the case that showed it. It sounds where the bass
// clef is and is read in the treble, and given the bar's clef its part came
// out with every note three ledger lines above the staff. Of the ninety
// staves in one collection whose clef moves with the transposition, every
// one is written in the treble and eighteen have the bass clef in their
// first bar.
//
// Every other staff is read from its first bar where that says anything,
// because a clef written into bar one is the clef the music is in, and from
// the staff where it does not.
func writtenClef(s staffSpec, bar *int, r *reader) model.Clef {
	if s.Transposition.SetToClef != nil {
		return clefOf(s.TransposedClef, r)
	}
	if bar != nil {
		return clefOf(*bar, r)
	}
	// A staff whose first bar says nothing about its clef still has one.
	return clefOf(s.DefaultClef, r)
}

// writtenKey is the key signature a transposing staff reads from.
//
// Finale keeps the number of fifths the written key is away from the one the
// piece sounds in: a B flat clarinet in a piece in C major reads in D, two
// sharps. Left as the concert key, the staff printed the right notes against
// the wrong signature and every one of them wanted an accidental.
func writtenKey(key model.KeySignature, s staffSpec) model.KeySignature {
	key.Fifths += s.Transposition.Adjust
	return key
}

/*
 * The chord symbols
 *
 * A chart's chords are not notes and are not text. Finale keeps the root as
 * a scale degree — 0 is the tonic, the same counting harmLev uses — and the
 * quality as a row of characters in a library, so a symbol only means
 * anything once the key is known and the row is spelled out.
 */

// chordSymbols writes the chords over the staves they belong to.
func (r *reader) chordSymbols(score *model.Score) {
	// The quality of each chord, spelled once rather than per bar.
	quality := map[int]string{}
	parts := map[int][]chordSuffixPart{}
	for _, p := range r.doc.Others.Suffixes {
		if p.Part == "" {
			parts[p.Cmper] = append(parts[p.Cmper], p)
		}
	}
	for cmper, ps := range parts {
		sort.Slice(ps, func(a, b int) bool { return ps[a].Inci < ps[b].Inci })
		quality[cmper] = suffixText(ps)
	}

	for _, c := range r.doc.Details.Chords {
		if c.Part != "" {
			continue
		}
		mk := r.at(c.Staff, c.Meas, c.HorzEdu)
		if mk == nil {
			r.skip("chord symbols over a bar this reader found nothing in")
			continue
		}
		key := r.keyAt(c.Meas)
		sym := &model.ChordSymbol{
			Root:    degreeName(key, c.RootScaleNum, c.RootAlter, c.RootLower != nil),
			Quality: quality[c.Suffix],
		}
		if c.ShowAltBass != nil {
			sym.Bass = degreeName(key, c.BassScaleNum, c.BassAlter, c.BassLower != nil)
		}
		if c.HideRoot != nil {
			sym.Root = ""
		}
		if sym.Root == "" && sym.Quality == "" && sym.Bass == "" {
			continue
		}
		mk.Chord = sym
	}
}

// degreeName spells a scale degree as a chord root: the letter the key gives
// it, and whatever the symbol does to it on top.
func degreeName(key model.KeySignature, degree, alter int, lower bool) string {
	step := model.Step(mod(degree+tonicStep(key), 7))
	name := step.String()
	if lower {
		name = strings.ToLower(name)
	}
	switch n := key.AlterFor(step) + alter; {
	case n > 0:
		name += strings.Repeat("#", n)
	case n < 0:
		name += strings.Repeat("b", -n)
	}
	return name
}

// suffixText spells a chord's quality out of the characters Finale draws it
// with.
//
// A number is the number. Anything else is a character code, and the ones
// worth knowing are the four that are not letters: the symbols Finale's
// chord font puts where another program would write "maj", "dim", "m" and
// "+". A code that means nothing here is left out rather than printed as
// whatever letter happens to share its number, which would turn a triangle
// into a capital D.
func suffixText(parts []chordSuffixPart) string {
	var b strings.Builder
	for _, p := range parts {
		switch {
		case p.IsNumber != nil:
			b.WriteString(itoa(p.Value))
		case p.Value >= ' ' && p.Value <= '~':
			b.WriteByte(byte(p.Value))
		default:
			if s, ok := chordFontSymbols[p.Value]; ok {
				b.WriteString(s)
			}
		}
	}
	return b.String()
}

// chordFontSymbols are the characters of Finale's chord font that stand for
// something rather than spelling it.
var chordFontSymbols = map[int]string{
	0xE870: "°", // diminished
	0xE871: "ø", // half-diminished
	0xE872: "Δ", // major seventh
	0xE873: "-", // minor
	0xE874: "+", // augmented
	0x2206: "Δ", // the same triangle, where the font uses the increment sign
	0x00B0: "°",
	0x00F8: "ø",
	0x2205: "ø",
}

// itoa is strconv without the import, which this package does not otherwise
// need.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// keyAt is the key a bar is in, by the bar's own number.
func (r *reader) keyAt(meas int) model.KeySignature {
	for _, b := range r.doc.Others.Bars {
		if b.Part == "" && b.Cmper == meas {
			return keyOf(b, r)
		}
	}
	return model.KeySignature{}
}

/*
 * The staves that belong together
 *
 * A score is not a stack of unrelated lines. The two hands of a piano are
 * one instrument and are drawn with a brace and their barlines joined; the
 * woodwind of a band are several and are drawn with a bracket. Finale keeps
 * that as a group over a range of staves, with the name on the group rather
 * than on either staff — which is why the piano's two staves in Jingle Bells
 * came out with no names at all.
 */

// staffGroups joins the staves that Finale says belong together.
//
// order is the staves as they were read, since a group names the staves by
// their own numbers and the score knows them by their place on the page.
func (r *reader) staffGroups(score *model.Score, order []int) {
	place := map[int]int{}
	for i, staffID := range order {
		place[staffID] = i
	}
	for _, g := range r.doc.Details.Groups {
		if g.Part != "" {
			continue
		}
		first, ok := place[g.StartInst]
		last, ok2 := place[g.EndInst]
		if !ok || !ok2 || last < first {
			r.skip("groups over staves this reader did not read")
			continue
		}
		name := r.text(g.FullName)
		group := model.StaffGroup{
			First:  first,
			Last:   last,
			Symbol: groupSymbol(g.Bracket.ID),
			// "group" is Finale's name for barlines drawn through the gap,
			// which is what says "play these together".
			Barlines: g.BarlineStyle == "group",
			Name:     name,
		}
		score.Groups = append(score.Groups, group)
		// The name belongs to the group, and the staves under it have
		// none: Finale writes "Pianoforte" once, against the brace, and
		// leaves both of its staves unlabelled. gscore draws the brace but
		// not the group's name, so the name goes on the first staff of the
		// group — once, where the brace begins — rather than on every
		// staff, which would say it twice down the side of one instrument.
		if name != "" && first < len(score.Parts) && score.Parts[first].Name == "" {
			score.Parts[first].Name = name
		}
	}
}

// groupSymbol turns Finale's bracket number into what is drawn down the left
// of the staves.
//
// Finale numbers its bracket shapes and a brace is one of them. The ones
// that matter are the curly brace an instrument of two staves gets and the
// straight bracket a family of instruments gets; everything else is drawn as
// a plain line, which says they belong together without saying how.
func groupSymbol(id int) model.GroupSymbol {
	switch id {
	case 3: // the piano brace
		return model.GroupBrace
	case 0:
		return model.GroupLine
	}
	return model.GroupBracket
}

/*
 * Drum staves and rhythm staves
 *
 * Neither is written in pitches. A drum staff puts an instrument on a line
 * and draws it with a notehead that says which instrument it is; a rhythm
 * staff draws a slash a beat and keeps the chord symbols above. Finale holds
 * both as something other than the notes — a percussion layout, a staff
 * style — and read as notes they are nonsense on the page: a wall of chords
 * where the guitar should have slashes, and drum beats a sixth above the
 * staff they belong on.
 */

// percussionOctave is how far a drum staff's numbers sit from the lines
// gscore draws them on.
//
// Finale and gscore both put a percussion staff's notes by diatonic step,
// and they disagree by an octave about where middle C is on one. Fixed
// against the file: Jingle Bells writes its cymbal as 11, and Finale prints
// it on the top line, which is where 4 lands here.
const percussionOctave = 7

// headFor is the notehead a drum note is drawn with.
//
// The layout rows say it as a character of the music font, and the font is
// SMuFL, so the number is the shape: a plain black head, a cross for a
// cymbal, a diamond for a bell.
// percPlace is where a note on a drum staff is drawn: the place its own
// number says, where the layouts put its instrument there, and otherwise
// the place the layouts give the instrument.
//
// Finale draws a drum where the staff's layout puts the instrument and not
// where the note's own number says. The two agree in a file as it is
// written, and part ways when the staff's instrument or layout is changed
// afterwards, which leaves every note keeping the place it had: the
// tambourine of Last Christmas holds its notes at -4, six steps under the
// staff, and is printed with all of them on its one line, which is where
// its layout puts a tambourine.
//
// Which layout a staff uses is said through the instrument library and not
// in the file, so the place is the one the layouts that know the
// instrument agree on — the most of them, and the first of them where as
// many say one place as another.
func (r *reader) percPlace(code, harmLev int) int {
	votes := map[int]int{}
	best, most := harmLev, 0
	for _, p := range r.doc.Others.PercNotes {
		if p.Part != "" || p.NoteType != code || code == 0 {
			continue
		}
		if p.HarmLev == harmLev {
			return harmLev
		}
		votes[p.HarmLev]++
		if votes[p.HarmLev] > most {
			best, most = p.HarmLev, votes[p.HarmLev]
		}
	}
	return best
}

func (r *reader) headFor(code, harmLev int) model.NoteheadKind {
	for _, p := range r.doc.Others.PercNotes {
		if p.Part != "" || p.NoteType != code || p.HarmLev != harmLev {
			continue
		}
		if head, ok := smuflHeads[p.Closed]; ok {
			return head
		}
	}
	return model.HeadNormal
}

// smuflHeads are the noteheads a percussion layout names, by their place in
// the music font.
var smuflHeads = map[int]model.NoteheadKind{
	0xE0A4: model.HeadNormal,   // noteheadBlack
	0xE0A3: model.HeadNormal,   // noteheadHalf
	0xE0A9: model.HeadX,        // noteheadXBlack
	0xE0A8: model.HeadX,        // noteheadXHalf
	0xE0B3: model.HeadCircleX,  // noteheadCircleX
	0xE0DB: model.HeadDiamond,  // noteheadDiamondBlack
	0xE0DA: model.HeadDiamond,  // noteheadDiamondHalf
	0xE0BE: model.HeadTriangle, // noteheadTriangleUpBlack
	0xE0BD: model.HeadTriangle, // noteheadTriangleUpHalf
}

// middleLine is the pitch that sits on a staff's middle line, which is where
// a rhythm slash is drawn whatever the music under it was.
var middleLine = map[model.Clef]model.Pitch{
	model.Treble:     {Step: model.StepB, Octave: 4},
	model.Bass:       {Step: model.StepD, Octave: 3},
	model.Alto:       {Step: model.StepC, Octave: 4},
	model.Tenor:      {Step: model.StepA, Octave: 3},
	model.Percussion: {Step: model.StepC, Octave: 4},
	// Where they are written, which is where gscore keeps their notes.
	model.Treble8vb: {Step: model.StepB, Octave: 4},
	model.Bass8vb:   {Step: model.StepD, Octave: 3},
}

// slashStaves replaces the notes of a rhythm staff with the slashes Finale
// draws instead of them.
//
// A guitar part written this way holds a chord voicing that is never printed
// — Finale hides it and draws a slash a beat, with the chord symbol above —
// and reading those notes put a stack of five noteheads on every beat of
// Jingle Bells, dragging the staff's whole range down with it.
//
// The voicing is not kept. A slash is one note and a chord is five, and the
// bar cannot hold both; what is printed is what Finale prints, and the log
// says the harmony behind it was let go.
func (r *reader) slashStaves(score *model.Score, order []int) {
	slashes := map[int]bool{}
	for _, st := range r.doc.Others.Styles {
		if st.Part == "" && st.Alt == "slashBeats" {
			slashes[st.Cmper] = true
		}
	}
	place := map[int]int{}
	for i, staffID := range order {
		place[staffID] = i
	}

	for _, a := range r.doc.Others.StyleUsed {
		if a.Part != "" || !slashes[a.Style] {
			continue
		}
		at, ok := place[a.Staff]
		if !ok || at >= len(score.Parts) {
			continue
		}
		part := score.Parts[at]
		for i := a.StartMeas - 1; i < a.EndMeas && i < len(part.Measures); i++ {
			if i < 0 {
				continue
			}
			m := part.Measures[i]
			if len(m.Voices) == 0 {
				continue
			}
			beats := part.TimeAt(i)
			if beats.Beats <= 0 || beats.BeatValue <= 0 {
				continue
			}
			var out []model.Element
			for b := 0; b < beats.Beats; b++ {
				out = append(out, &model.Note{
					Pitch: middleLine[part.ClefAt(i)],
					Dur:   model.Duration{Num: 1, Den: beats.BeatValue},
					Head:  model.HeadSlash,
				})
			}
			// What stood above the bar belongs to the bar, not to the
			// notes that were in it: the chord symbol goes on the first
			// slash so it is still printed.
			if first := firstMarks(m); first != nil {
				if mk := marksOf(out[0]); mk != nil {
					mk.Chord = first.Chord
					mk.Dynamic = first.Dynamic
				}
			}
			m.Voices[0].Elements = out
			for _, v := range m.Voices[1:] {
				v.Elements = nil
			}
			r.skip("bars written as slashes, whose chord voicing is not kept")
		}
	}
}

// firstMarks is what is written on the first thing in a bar.
func firstMarks(m *model.Measure) *model.Marks {
	for _, v := range m.Voices {
		for _, el := range v.Elements {
			if mk := marksOf(el); mk != nil {
				return mk
			}
		}
	}
	return nil
}
