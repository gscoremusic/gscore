/*
 * nwc.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Package nwc reads NoteWorthy Composer scores.
//
// NoteWorthy has two formats. The .nwctxt one is text, documented, and what
// this package reads. The .nwc one is a compressed binary format that is not
// published; a file in it is detected and reported rather than guessed at,
// because a half-understood binary parser produces plausible wrong music,
// which is worse than refusing.
//
// NoteWorthy Composer itself exports .nwctxt, so anything in the binary form
// can be converted by the program that wrote it.
package nwc

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
)

func init() {
	format.RegisterImporter(importer{})
}

type importer struct{}

func (importer) Name() string         { return "NoteWorthy" }
func (importer) Extensions() []string { return []string{".nwctxt", ".nwc"} }

func (importer) Import(r io.Reader) (*model.Score, error) { return Import(r) }

// Import reads a NoteWorthy score, text or binary.
func Import(r io.Reader) (*model.Score, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("nwc: %w", err)
	}

	// A binary container is unwrapped first. From version 2.75 what comes out
	// is the same NWCTXT the text files hold; before that it is the 1.7x
	// object stream, which has its own reader.
	if isBinary(data) {
		raw, major, minor, uerr := inflate(data)
		if uerr != nil {
			return nil, uerr
		}
		if text, ok := findNWCTXT(raw); ok {
			data = text
		} else {
			// Both halves of the version, as one number to compare.
			//
			// The reader used to be handed the minor number alone, so a 2.0
			// file — major 2, minor 0 — looked older than a 1.75 one and
			// was read with the layout of a version from before 1995. It
			// parsed its header and then lost its way in the first staff.
			return parseNWC1(raw, major*100+minor)
		}
	}

	p := &parser{score: &model.Score{
		Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}},
	}}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		p.line++
		if err := p.read(strings.TrimSpace(sc.Text())); err != nil {
			return nil, err
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("nwc: %w", err)
	}
	return p.finish()
}

// isBinary tells a container or an inflated score from plain NWCTXT.
func isBinary(data []byte) bool {
	return bytes.HasPrefix(data, []byte(nwzMagic)) ||
		bytes.HasPrefix(data, []byte(vendorMarker))
}

type parser struct {
	score *model.Score
	cur   *model.Part
	meas  *model.Measure
	line  int

	// Carried from the staff header until the first note arrives.
	pendingClef model.Clef
	pendingKey  model.KeySignature
	pendingTime model.TimeSignature
	tempoSet    bool
}

func (p *parser) errf(f string, args ...any) error {
	return fmt.Errorf("nwc: line %d: %s", p.line, fmt.Sprintf(f, args...))
}

// read handles one line, which is either a marker or a |Item|Key:Value| row.
func (p *parser) read(line string) error {
	if line == "" || strings.HasPrefix(line, "!") || strings.HasPrefix(line, ";") {
		return nil
	}
	if !strings.HasPrefix(line, "|") {
		return nil
	}

	fields := splitFields(line)
	if len(fields) == 0 {
		return nil
	}
	item := fields[0]
	attrs := map[string]string{}
	for _, f := range fields[1:] {
		if i := strings.IndexByte(f, ':'); i > 0 {
			attrs[f[:i]] = strings.Trim(f[i+1:], `"`)
		} else if f != "" {
			attrs[f] = ""
		}
	}

	switch item {
	case "SongInfo":
		p.score.Identity.Title = attrs["Title"]
		if a := attrs["Author"]; a != "" {
			p.score.Identity.Composer = a
		}
		p.score.Identity.Copyright = attrs["Copyright1"]
	case "AddStaff":
		p.newStaff(attrs["Name"])
	case "StaffInstrument":
		if v, err := strconv.Atoi(attrs["Patch"]); err == nil && v >= 0 && v < 128 {
			p.ensureStaff()
			p.cur.Instrument = model.Instrument(v)
		}
	case "Clef":
		p.setClef(attrs["Type"])
	case "Key":
		p.setKey(attrs["Signature"], attrs["Tonic"])
	case "TimeSig":
		p.setTime(attrs["Signature"])
	case "Tempo":
		p.setTempo(attrs)
	case "Note":
		return p.addNote(attrs)
	case "Rest":
		return p.addRest(attrs)
	case "Chord":
		return p.addChord(attrs)
	case "Bar":
		p.closeMeasure(barStyles[attrs["Style"]])
	}
	return nil
}

// splitFields cuts a line on | while leaving quoted text alone, since a title
// may well contain one.
func splitFields(line string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	for i := 1; i < len(line); i++ { // skip the leading |
		c := line[i]
		switch {
		case c == '"':
			inQuote = !inQuote
			cur.WriteByte(c)
		case c == '|' && !inQuote:
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

var clefTypes = map[string]model.Clef{
	"Treble": model.Treble, "Bass": model.Bass,
	"Alto": model.Alto, "Tenor": model.Tenor,
	"Percussion": model.Percussion,
}

var barStyles = map[string]model.BarlineStyle{
	"":                  model.BarSingle,
	"Single":            model.BarSingle,
	"Double":            model.BarDouble,
	"SectionOpen":       model.BarHeavyLight,
	"SectionClose":      model.BarFinal,
	"MasterRepeatOpen":  model.BarRepeatStart,
	"MasterRepeatClose": model.BarRepeatEnd,
	"LocalRepeatOpen":   model.BarRepeatStart,
	"LocalRepeatClose":  model.BarRepeatEnd,
}

func (p *parser) newStaff(name string) {
	p.closeMeasure(model.BarNone)
	p.cur = &model.Part{
		Name: name,
		Clef: model.Treble,
		Key:  model.KeySignature{Fifths: 0, Mode: model.Major},
		Time: model.TimeSignature{Beats: 4, BeatValue: 4, Symbol: model.TimeNumeric},
	}
	p.score.Parts = append(p.score.Parts, p.cur)
}

func (p *parser) ensureStaff() {
	if p.cur == nil {
		p.newStaff("")
	}
}

func (p *parser) setClef(t string) {
	p.ensureStaff()
	if c, ok := clefTypes[t]; ok {
		p.cur.Clef = c
	}
}

// setKey reads the signature, which NoteWorthy writes as the altered notes
// themselves rather than a count: "F#,C#" is two sharps.
func (p *parser) setKey(sig, tonic string) {
	p.ensureStaff()
	if sig == "" {
		return
	}
	sharps, flats := 0, 0
	for _, part := range strings.Split(sig, ",") {
		part = strings.TrimSpace(part)
		switch {
		case strings.HasSuffix(part, "#"):
			sharps++
		case strings.HasSuffix(part, "b"):
			flats++
		}
	}
	fifths := sharps
	if flats > 0 {
		fifths = -flats
	}
	mode := model.Major
	if strings.HasSuffix(tonic, "m") {
		mode = model.Minor
	}
	p.cur.Key = model.KeySignature{Fifths: fifths, Mode: mode}
}

func (p *parser) setTime(sig string) {
	p.ensureStaff()
	switch sig {
	case "Common":
		p.cur.Time = model.TimeSignature{Beats: 4, BeatValue: 4, Symbol: model.TimeCommon}
		return
	case "AllaBreve":
		p.cur.Time = model.TimeSignature{Beats: 2, BeatValue: 2, Symbol: model.TimeCut}
		return
	}
	n, d, ok := strings.Cut(sig, "/")
	if !ok {
		return
	}
	beats, err1 := strconv.Atoi(strings.TrimSpace(n))
	value, err2 := strconv.Atoi(strings.TrimSpace(d))
	if err1 != nil || err2 != nil || value == 0 {
		return
	}
	p.cur.Time = model.TimeSignature{Beats: beats, BeatValue: value, Symbol: model.TimeNumeric}
}

var tempoBases = map[string]model.Duration{
	"Whole": {Num: 1, Den: 1}, "Half": {Num: 1, Den: 2},
	"Quarter": {Num: 1, Den: 4}, "Eighth": {Num: 1, Den: 8},
	"Sixteenth": {Num: 1, Den: 16},
}

func (p *parser) setTempo(attrs map[string]string) {
	if p.tempoSet {
		return
	}
	bpm, err := strconv.Atoi(attrs["Tempo"])
	if err != nil || bpm <= 0 {
		return
	}
	unit := model.Duration{Num: 1, Den: 4}
	if u, ok := tempoBases[attrs["Base"]]; ok {
		unit = u
	}
	if strings.Contains(attrs["Base"], "Dotted") {
		unit = unit.Scale(3, 2)
	}
	p.score.Tempo = model.Tempo{BPM: bpm, Unit: unit, Text: attrs["Text"]}
	p.tempoSet = true
}

/*
 * Notes
 */

var durNames = map[string]model.Duration{
	"Whole": {Num: 1, Den: 1}, "Half": {Num: 1, Den: 2},
	"4th": {Num: 1, Den: 4}, "8th": {Num: 1, Den: 8},
	"16th": {Num: 1, Den: 16}, "32nd": {Num: 1, Den: 32},
	"64th": {Num: 1, Den: 64},
}

// parseDur reads a Dur field: a value plus comma-separated modifiers.
func parseDur(s string) (dur model.Duration, triplet int, ok bool) {
	parts := strings.Split(s, ",")
	d, ok := durNames[strings.TrimSpace(parts[0])]
	if !ok {
		return model.Duration{}, 0, false
	}
	for _, m := range parts[1:] {
		switch strings.TrimSpace(m) {
		case "Dotted":
			d = d.Scale(3, 2)
		case "DblDotted":
			d = d.Scale(7, 4)
		case "Triplet", "Triplet=First", "Triplet=End":
			// Three in the time of two, so each one sounds two thirds as long.
			//
			// Which of the three it is matters as well as that it is one:
			// the figure is written over the group, and a group with no
			// end never closes, so nothing is written at all.
			d = d.Scale(2, 3)
			switch strings.TrimSpace(m) {
			case "Triplet=First":
				triplet = tripletFirst
			case "Triplet=End":
				triplet = tripletLast
			default:
				triplet = tripletMiddle
			}
		}
	}
	return d, triplet, true
}

// parsePos reads one entry of a Pos field.
//
// NoteWorthy counts staff positions from the middle line, so 0 is the middle
// line and positive is upward. An accidental may be written in front of the
// number, and a tie marked after it.
func parsePos(s string) (step int, acc model.Accidental, tie bool, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, 0, false, fmt.Errorf("empty position")
	}
	switch s[0] {
	case '#':
		acc, s = model.Sharp, s[1:]
	case 'b':
		acc, s = model.Flat, s[1:]
	case 'n':
		acc, s = model.Natural, s[1:]
	case 'x':
		acc, s = model.DoubleSharp, s[1:]
	case 'v':
		acc, s = model.DoubleFlat, s[1:]
	}

	i := 0
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		i++
	}
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, 0, false, fmt.Errorf("no position in %q", s)
	}
	n, convErr := strconv.Atoi(strings.TrimPrefix(s[:i], "+"))
	if convErr != nil {
		return 0, 0, false, convErr
	}
	// Anything after the number is a tie marker or a notehead option.
	tie = strings.Contains(s[i:], "^")

	// Middle line is 0 in NoteWorthy and 4 in gscore, where 0 is the bottom.
	return n + 4, acc, tie, nil
}

func clefOffset(c model.Clef) int { return c.Offset() }

func (p *parser) pitchAt(step int, acc model.Accidental) model.Pitch {
	pitch := model.PitchFromDiatonicIndex(step - clefOffset(p.cur.Clef))
	if acc != model.NoAccidental {
		pitch.Alter = acc.Semitones()
	} else {
		pitch.Alter = p.cur.Key.AlterFor(pitch.Step)
	}
	return pitch
}

func (p *parser) ensureMeasure() {
	p.ensureStaff()
	if p.meas == nil {
		p.meas = &model.Measure{Voices: []*model.Voice{{}}}
	}
}

func (p *parser) add(el model.Element) {
	p.ensureMeasure()
	p.meas.Voices[0].Elements = append(p.meas.Voices[0].Elements, el)
}

func (p *parser) closeMeasure(style model.BarlineStyle) {
	if p.meas == nil {
		return
	}
	p.meas.RightBarline = style
	p.cur.Measures = append(p.cur.Measures, p.meas)
	p.meas = nil
}

// beamMark turns the file's two beam bits into what the engraver draws.
//
// NoteWorthy spells its beamed groups out note by note rather than leaving
// them to be worked out from the meter, which is the only way a group like
// the three quavers in bar 119 of Danse Macabre can be written down at all:
// nothing about 2/4 says to beam three of them together.
func beamMark(b byte) model.Beam {
	switch b {
	case 1:
		return model.BeamStart
	case 2:
		return model.BeamContinue
	case 3:
		return model.BeamStop
	}
	// Nothing written means no beam, not "work it out": NoteWorthy spells
	// every group it draws, so a note it says nothing about is a note with
	// a flag. Vocal music is mostly these — a syllable to a note, and no
	// beams over the words.
	return model.BeamNone
}

// Where a note stands in its triplet. NoteWorthy counts them the way it
// counts beams — nothing, first, middle, last — in both the text format and
// the binary one, and both mean the same thing by the numbers.
const (
	tripletNone = iota
	tripletFirst
	tripletMiddle
	tripletLast
)

// tupletMark turns that place into the group the engraver draws.
//
// Start and Stop are what bound the group, and without them the "3" over a
// triplet is never written: the run opens at the first note that carries the
// mark and waits for a Stop that never comes. Moonlight Sonata is triplets
// from end to end and came out as plain beamed eighths, beamed in twos
// because nothing said they belonged in threes.
// What the brace byte says about a staff. Anything else — 3 is the one the
// corpus has, on the eleven staves of a Mozart score and on the four of the
// Appassionata — says nothing this reader acts on.
const (
	braceNone  = 0
	braceUpper = 1
	braceLower = 2
)

func tupletMark(triplet int) *model.Tuplet {
	if triplet == tripletNone {
		return nil
	}
	return &model.Tuplet{
		Actual: 3, Normal: 2,
		Start: triplet == tripletFirst,
		Stop:  triplet == tripletLast,
	}
}

func (p *parser) addNote(attrs map[string]string) error {
	p.ensureStaff()
	dur, triplet, ok := parseDur(attrs["Dur"])
	if !ok {
		return p.errf("unknown duration %q", attrs["Dur"])
	}
	step, acc, tie, err := parsePos(attrs["Pos"])
	if err != nil {
		return p.errf("%v", err)
	}
	n := &model.Note{Pitch: p.pitchAt(step, acc), Dur: dur, Accidental: acc}
	n.TieStart = tie
	n.Tuplet = tupletMark(triplet)
	p.add(n)
	return nil
}

func (p *parser) addRest(attrs map[string]string) error {
	p.ensureStaff()
	dur, triplet, ok := parseDur(attrs["Dur"])
	if !ok {
		return p.errf("unknown duration %q", attrs["Dur"])
	}
	r := &model.Rest{Dur: dur}
	r.Tuplet = tupletMark(triplet)
	p.add(r)
	return nil
}

func (p *parser) addChord(attrs map[string]string) error {
	p.ensureStaff()
	dur, triplet, ok := parseDur(attrs["Dur"])
	if !ok {
		return p.errf("unknown duration %q", attrs["Dur"])
	}
	c := &model.Chord{Dur: dur}
	c.Tuplet = tupletMark(triplet)
	for _, entry := range strings.Split(attrs["Pos"], ",") {
		step, acc, tie, err := parsePos(entry)
		if err != nil {
			return p.errf("%v", err)
		}
		n := &model.Note{Pitch: p.pitchAt(step, acc), Dur: dur, Accidental: acc}
		n.TieStart = tie
		c.Notes = append(c.Notes, n)
	}
	if len(c.Notes) == 0 {
		return p.errf("a chord with no notes")
	}
	p.add(c)
	return nil
}

func (p *parser) finish() (*model.Score, error) {
	p.closeMeasure(model.BarFinal)
	if len(p.score.Parts) == 0 {
		return nil, fmt.Errorf("nwc: no staves found")
	}
	// A tie needs its other end marked, which NoteWorthy leaves implicit.
	for _, part := range p.score.Parts {
		linkTies(part)
	}
	// A staff with a bar off writes one whole rest whatever the meter, in
	// this format as in the binary one, and a whole note of silence in a
	// three-four bar would hold the bar open for three bars' worth of time.
	fitBarRests(p.score)
	return p.score, nil
}

// linkTies walks a part and marks the note each tie lands on.
func linkTies(part *model.Part) {
	open := map[int]bool{}
	for _, m := range part.Measures {
		for _, v := range m.Voices {
			for _, el := range v.Elements {
				switch e := el.(type) {
				case *model.Note:
					if open[e.Pitch.MIDI()] {
						e.TieStop = true
						delete(open, e.Pitch.MIDI())
					}
					if e.TieStart {
						open[e.Pitch.MIDI()] = true
					}
				case *model.Chord:
					for _, n := range e.Notes {
						if open[n.Pitch.MIDI()] {
							n.TieStop = true
							delete(open, n.Pitch.MIDI())
						}
						if n.TieStart {
							open[n.Pitch.MIDI()] = true
						}
					}
				}
			}
		}
	}
}

// The pieces a NoteWorthy octave bracket is drawn from: a dash, repeated in
// a music font, and the hook that turns down towards the staff at the end.
const (
	octaveDash = '\xF2'
	octaveHook = 'w'
)

// octaveAmount reads an octave line's opening word, in octaves.
//
// NoteWorthy has no ottava of its own. A staff author writes "8va" over the
// music and draws the bracket after it with dashes, so the word is the only
// thing that says a line has begun and what it means.
func octaveAmount(text string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "8va":
		return 1, true
	case "8vb", "8ba":
		return -1, true
	case "15ma":
		return 2, true
	case "15mb":
		return -2, true
	}
	return 0, false
}

// octaveDashes reports whether a run of symbols is a stretch of the bracket,
// and whether it is the stretch that finishes it.
func octaveDashes(text string) (dashes, ends bool) {
	n := 0
	for _, c := range text {
		if c == octaveDash {
			n++
		}
	}
	if n < 3 {
		return false, false
	}
	return true, strings.HasSuffix(text, string(octaveHook))
}

// nwc1Hairpins is which way a dynamic variance points, for the two styles
// that are drawn as a wedge. The rest are written as words.
var nwc1Hairpins = map[byte]model.HairpinKind{
	0: model.Crescendo,
	1: model.Diminuendo,
}

// dialect is how one version of the binary format differs from the others.
//
// The versions are not one format with options. A note's staff position is
// counted downwards from the middle line in 1.70, upwards in 1.75 and 2.0,
// and downwards again in 2.5. A note's value block is ten bytes in 1.70 and
// eight after it. A slur is two bits in 1.70 and one from 1.75. A staff
// header carries two names in 1.75, four in 2.0 and five in 2.5. Each of
// those was found separately, and each used to sit as its own version test
// in the middle of the code that depended on it — two dozen of them, spread
// through the reader, which is how a change made for one version quietly
// broke another.
//
// Gathered here, the four dialects can be read side by side, and what is
// known about each is in one place rather than wherever it was first needed.
// Anything still unknown for a version is a field this table cannot fill in.
type dialect struct {
	// positionsCountDown says a note's staff position is counted downwards
	// from the middle line rather than upwards.
	positionsCountDown bool
	// slurHasBothEnds says the slur byte marks a note as joined to the one
	// before it as well as the one after, so both ends are written down.
	// Otherwise only "joined onward" is, and the far end is worked out.
	slurHasBothEnds bool
	// durationHasFlags says the top half of the duration byte carries flags
	// of its own, so only the bottom four bits say how long a note is.
	durationHasFlags bool
	// wideRecords says a bit in an object's third byte makes its record
	// three bytes longer.
	wideRecords bool
	// shortFlagRecord says a record marked 5 in its flags byte is four
	// bytes long whatever its type says.
	shortFlagRecord bool
	// chordNotesFollow says a chord does not carry its noteheads: it says
	// how many it has and lets them follow as ordinary note records.
	chordNotesFollow bool
	// notePad is the bytes a note record carries past its value block.
	notePad int
	// headerNames is how many strings a staff header opens with.
	headerNames int
	// staffLinesByte says the staff settings carry the line count.
	staffLinesByte bool
	// extraSettings is the bytes of staff settings past the older layout.
	extraSettings int
	// printedFlag says the second byte of the staff settings can be trusted
	// to say whether the staff is one of the ones on the page.
	//
	// 1.70 writes something there too, and what it means is not settled:
	// the Op. 27 Presto sets it on the two staves it prints and clears it
	// on the two it files under a group called "Hidden", which fits, but
	// the Allegretto of the same sonata sets it on the right hand alone
	// and clears it on the left, and a piano piece with no left hand is
	// not what that file is. So 1.70 is left to its group names.
	printedFlag bool
	// braceByte is where in the staff settings the byte sits that says the
	// staff is the upper or the lower half of a grand staff, or zero in a
	// version whose settings have not been measured. It is the word just
	// past the staff's instrument, so it moves with the eight bytes 2.0
	// inserts, the same as layerByte does.
	braceByte int
	// layerByte is where in the staff settings the flag sits that says this
	// staff is printed on the same staff as the one after it, or zero in a
	// version whose settings have not been measured.
	//
	// It is the byte after the staff's line count, which is the byte after
	// the lower vertical size. The whole block before it is the same in
	// every version but for two things: 1.70 writes no line count, and 2.0
	// inserts eight bytes of dynamic velocities before the vertical sizes.
	// So the offset is 20 in 1.75 and 28 from 2.0, and both were read off
	// the corpus rather than derived: what lies between the names and the
	// vertical sizes is not all understood.
	layerByte int
	// lyricOptionsAlways says the word after the lyric line count is
	// written even when the staff has no lyrics.
	lyricOptionsAlways bool
	// pagedLyrics says lyrics are stored as the 2.0 block rather than as
	// the fixed pages 1.7x uses.
	pagedLyrics bool
	// endingPad is what a volta bracket carries past its number.
	//
	// The record is five bytes in 1.7x — type, two flags, the number, one
	// more — and eight from 2.0, the three extra being the same trailing
	// block the wide records carry. Read as five, the three that were left
	// behind were taken for the start of another object: a pair of clef
	// changes, which is what put nine staves of a concerto for orchestra
	// an octave out and walked one of them off the end of its music.
	endingPad int
	// keyPad is the bytes a key signature carries past its accidentals.
	keyPad int
	// patchHasWords says the instrument patch carries a string in the
	// middle of it, so its length is not fixed.
	patchHasWords bool
	// restChordHoldsTime says a rest kept as a chord holds its own length,
	// which is checked from 2.0 and still unknown in 1.75.
	restChordHoldsTime bool
}

// dialectOf is the layout a version is written in.
//
// A version is its major number in hundreds plus its minor, so 2.5 counts as
// two hundred and five. Zero is a file whose version is not known, which is
// read as the middle of the range: the 1.75 layout, which is what most of
// the corpus is.
func dialectOf(version int) dialect {
	old := version > 0 && version < 175
	d := dialect{
		positionsCountDown: old || version >= 205,
		slurHasBothEnds:    old,
		shortFlagRecord:    old,
		chordNotesFollow:   old,
		durationHasFlags:   version >= 200,
		wideRecords:        version >= 205,
		staffLinesByte:     version >= 175,
		lyricOptionsAlways: version < 200,
		pagedLyrics:        version >= 200,
		patchHasWords:      version >= 205,
		restChordHoldsTime: version >= 200,
		headerNames:        2,
		keyPad:             7,
		braceByte:          13,
		printedFlag:        version >= 175,
	}
	if old {
		d.notePad = 2
	}
	if version >= 175 {
		d.layerByte = 20
	}
	if version >= 200 {
		d.headerNames, d.extraSettings = 4, 10
		d.layerByte, d.braceByte = 28, 21
	}
	if version >= 205 {
		d.endingPad = 3
		d.headerNames, d.keyPad = 5, 9
	}
	return d
}
