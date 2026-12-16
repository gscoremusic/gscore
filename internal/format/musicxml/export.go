/*
 * export.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package musicxml

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/model"
)

const docType = `<!DOCTYPE score-partwise PUBLIC "-//Recordare//DTD MusicXML 4.0 Partwise//EN" "http://www.musicxml.org/dtds/partwise.dtd">`

// Export writes a score as MusicXML.
func Export(w io.Writer, s *model.Score) error {
	doc := build(s)

	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	if _, err := io.WriteString(w, docType+"\n"); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return fmt.Errorf("musicxml: %w", err)
	}
	_, err := io.WriteString(w, "\n")
	return err
}

// dynamicOf reports the dynamic written on an element, if any.
func dynamicOf(el model.Element) model.Dynamic {
	switch e := el.(type) {
	case *model.Note:
		return e.Dynamic
	case *model.Chord:
		return e.Dynamic
	case *model.Rest:
		return e.Dynamic
	}
	return model.DynamicNone
}

// textsOf reports the words written on an element, if any.
func textsOf(el model.Element) []model.TextMark {
	switch e := el.(type) {
	case *model.Note:
		return e.Texts
	case *model.Chord:
		return e.Texts
	case *model.Rest:
		return e.Texts
	}
	return nil
}

// buildWords writes a word over or under a note: "dolce", "pizz.", the
// "più" in front of a p.
//
// These were read and never written. A file opened in gscore and saved back
// out as MusicXML came out with every word on every note missing — which on
// a Dorico score is most of what is printed over the staves — and nothing
// said so.
//
// MusicXML has no names for the kinds of writing gscore keeps, so what goes
// across is what the words look like: which side of the staff they sit on,
// and whether they are slanted or heavy. That is also what comes back:
// convertWords reads the side off the direction and the face off the font,
// so a word keeps its place and its appearance through a round trip even
// where the kind it was has no way to be said.
func buildWords(t model.TextMark) (direction, bool) {
	if strings.TrimSpace(t.Text) == "" {
		return direction{}, false
	}
	look := t.Style.Look()
	// Where the mark itself asks for, and otherwise where its kind puts it.
	place := t.Placement
	if place == model.PlacementAuto {
		place = look.Place
	}
	side := "above"
	if place == model.PlacementBelow {
		side = "below"
	}
	w := wordsElem{Text: t.Text}
	// Written down rather than left to the kind, because the kind is not
	// going across: a word that was italic because it was an expression
	// has to say it is italic or it comes back upright.
	if t.Italic || look.Italic {
		w.Style = "italic"
	}
	if t.Bold || look.Bold {
		w.Weight = "bold"
	}
	return direction{
		Placement: side,
		Types:     []directionType{{Words: []wordsElem{w}}},
	}, true
}

// marksOf is what is written on an element, or nil for one that carries
// nothing.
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

// buildSpans writes the marks that reach over a stretch of music and are
// written as directions: the hairpin, the octave line and the pedal.
//
// All three were read and never written. A piano score opened in gscore and
// saved back out as MusicXML came out with no pedalling at all, every
// crescendo gone, and the 8va passages written where they sound instead of
// where they are read — which is a different piece on the page.
//
// An end before a beginning, where a note carries both: one hairpin closes
// on the note the next one opens on, and written the other way round the
// reader pairs them crosswise.
func buildSpans(m *model.Marks) []direction {
	if m == nil {
		return nil
	}
	var out []direction
	span := func(t directionType, below bool) {
		place := "above"
		if below {
			place = "below"
		}
		out = append(out, direction{Placement: place, Types: []directionType{t}})
	}
	if h := m.Hairpin; h != nil {
		if h.Stop || h.Alone {
			span(directionType{Wedge: &wedgeElem{Type: "stop"}}, true)
		}
		if h.Start || h.Alone {
			kind := "crescendo"
			if h.Kind == model.Diminuendo {
				kind = "diminuendo"
			}
			span(directionType{Wedge: &wedgeElem{Type: kind}}, true)
		}
	}
	if o := m.Octave; o != nil {
		if o.Stop {
			span(directionType{OctaveShift: &octaveShiftElem{Type: "stop",
				Size: octaveSize(o.Amount)}}, o.Amount < 0)
		}
		if o.Start {
			// "down" is the sign written above the staff: the notes are
			// written an octave lower than they sound. See convertOctave.
			kind := "down"
			if o.Amount < 0 {
				kind = "up"
			}
			span(directionType{OctaveShift: &octaveShiftElem{Type: kind,
				Size: octaveSize(o.Amount)}}, o.Amount < 0)
		}
	}
	if p := m.Pedal; p != nil {
		line := "yes"
		if p.Text {
			line = "no"
		}
		// Let up after the note rather than at it: written once the bar's
		// music is, at its end (see closingSpans).
		if p.Stop && !p.StopAfter {
			span(directionType{Pedal: &pedalElem{Type: "stop", Line: line}}, true)
		}
		if p.Change {
			span(directionType{Pedal: &pedalElem{Type: "change", Line: line}}, true)
		}
		if p.Start {
			span(directionType{Pedal: &pedalElem{Type: "start", Line: line}}, true)
		}
	}
	return out
}

// octaveSize is the number of notes an octave shift is written as: 8 for
// one octave, 15 for two, 22 for three.
func octaveSize(amount int) int {
	if amount < 0 {
		amount = -amount
	}
	switch amount {
	case 2:
		return 15
	case 3:
		return 22
	}
	return 8
}

// buildDynamic writes a dynamic as a direction. One written by hand goes
// out as the words it was written as, with the sound element saying how
// loud it is played — which is all another program can do with it either.
func buildDynamic(d model.Dynamic, text string) direction {
	dyn := &dynamics{}
	if text != "" {
		dyn.Other = text
	} else {
		dyn.set(d)
	}
	return direction{
		Placement: "below",
		Types:     []directionType{{Dynamics: dyn}},
		Sound:     &sound{Dynamics: float64(d.Velocity()) * 100 / 90},
	}
}

func buildTime(t model.TimeSignature) *time {
	out := &time{Beats: strconv.Itoa(t.Beats), Type: t.BeatValue}
	// A composite meter is written as its sum, which is what it is.
	if t.GroupSizes() != nil {
		out.Beats = t.Groups
	}
	switch t.Symbol {
	case model.TimeCommon:
		out.Symbol = "common"
	case model.TimeCut:
		out.Symbol = "cut"
	case model.TimeHidden:
		out.PrintObject = "no"
	}
	return out
}

// unwrittenTempo says the score's speed is the one it is played at when
// nobody gave one: hidden, a crotchet at 120, and no word. Nothing is
// written for it. Written, it was a mark on the page of every program that
// opened the file, in a score that never had one.
func unwrittenTempo(t model.Tempo) bool {
	return t.Hidden && t.BPM == 120 && t.Text == "" && t.From.IsZero() &&
		t.Unit.Cmp(model.Duration{Num: 1, Den: 4}) == 0
}

func buildTempo(t model.Tempo) direction {
	m := &metronome{}
	if t.Parens {
		m.Parentheses = "yes"
	}
	// One beat equalling another is the two beats and no number; see
	// model.Tempo.From. Otherwise the beat and the number.
	if !t.From.IsZero() {
		m.Items = append(m.Items, metroUnit(t.From)...)
		m.Items = append(m.Items, metroUnit(t.Unit)...)
	} else {
		m.Items = append(m.Items, metroUnit(t.Unit)...)
		m.Items = append(m.Items, metroItem{
			XMLName: xml.Name{Local: "per-minute"}, Text: strconv.Itoa(t.BPM),
		})
	}
	// A sound element carries the tempo in quarter notes per minute, which is
	// what a player reads; the metronome mark is what gets printed.
	qpm := float64(t.BPM) * t.Unit.Float() * 4
	dt := directionType{Metronome: m, Words: words(t.Text)}
	// A speed that is played and not printed: the word stands over the
	// bar and the number is only in the sound. Writing the metronome mark
	// anyway would put a crotchet and a number on a page that had none,
	// and the next read would believe it. See model.Tempo.Silent.
	if t.Silent || t.Hidden {
		dt.Metronome = nil
	}
	if t.Hidden {
		dt.Words = nil
	}
	// A direction has to put something on the page, and an empty one is
	// not a file a reader has to accept. A speed with nothing printed for
	// it is the mark, kept off the page: a player still reads the beat and
	// the number from it, and the next read here knows not to draw it.
	if dt.Metronome == nil && len(dt.Words) == 0 {
		m.PrintObject = "no"
		dt.Metronome = m
	}
	// The word and the mark each in a direction-type of their own, the
	// word first, as "Allegro ♩ = 132" is read. A direction-type holds one
	// kind of thing — several words, or one metronome — and with both in
	// one, a validating reader refused the file.
	types := []directionType{dt}
	if dt.Metronome != nil && len(dt.Words) > 0 {
		types = []directionType{{Words: dt.Words}, {Metronome: dt.Metronome}}
	}
	return direction{
		Placement: "above",
		Types:     types,
		Sound:     &sound{Tempo: qpm},
	}
}

// metroUnit spells one beat of a metronome mark: the note, and a dot for
// each it carries.
func metroUnit(d model.Duration) []metroItem {
	unit, dots, ok := d.Written()
	name := "quarter"
	if ok {
		if n, found := typeNames[unit]; found {
			name = n
		}
	}
	out := []metroItem{{XMLName: xml.Name{Local: "beat-unit"}, Text: name}}
	for i := 0; i < dots; i++ {
		out = append(out, metroItem{XMLName: xml.Name{Local: "beat-unit-dot"}})
	}
	return out
}

// chordFingering is the fingering of each notehead of a chord, in the
// chord's own order.
//
// A note that carries figures of its own keeps them: that is how a file
// says which finger takes which note, and reading one leaves them there.
// Otherwise the chord's list is shared out from the bottom note up, which
// is the order the model keeps it in and a pianist reads it in; any figures
// left over go on the top note rather than nowhere.
func chordFingering(c *model.Chord) [][]string {
	out := make([][]string, len(c.Notes))
	for _, n := range c.Notes {
		if len(n.Fingering) > 0 {
			for j, m := range c.Notes {
				out[j] = m.Fingering
			}
			return out
		}
	}
	if len(c.Fingering) == 0 || len(c.Notes) == 0 {
		return out
	}
	order := make([]int, len(c.Notes))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		pa, pb := c.Notes[order[a]].Pitch, c.Notes[order[b]].Pitch
		if da, db := pa.DiatonicIndex(), pb.DiatonicIndex(); da != db {
			return da < db
		}
		return pa.MIDI() < pb.MIDI()
	})
	for k, f := range c.Fingering {
		at := order[min(k, len(order)-1)]
		out[at] = append(out[at], f)
	}
	return out
}

// buildElement writes one element of a voice: a note, a rest, or a chord as
// its noteheads one after another.
func buildElement(el model.Element, c *staffCtx) []xmlNote {
	switch e := el.(type) {
	case *model.Note:
		note := buildNote(e, e.Dur, c, false)
		applyRhythm(&note, e.Dur, &e.Marks, c.divisions)
		applyLyrics(&note, e.Lyrics)
		return []xmlNote{note}
	case *model.Rest:
		return []xmlNote{buildRest(e, c.divisions)}
	case *model.Chord:
		out := make([]xmlNote, 0, len(e.Notes))
		// A slur from a chord is one curve, however many noteheads it
		// was written against, and it is written once, on the first.
		// Reading keeps it twice over — on the chord, and on the note it
		// was found on — and both were written, and the chord's on every
		// notehead besides: three slurs opened and one closed for a
		// two-note chord, which a reader pairs up as best it can.
		marks := e.Marks
		for _, n := range e.Notes {
			marks.SlurStart = model.MoreSlurs(marks.SlurStart, n.SlurStart)
			marks.SlurStop = model.MoreSlurs(marks.SlurStop, n.SlurStop)
		}
		// The fingering is per notehead too. The chord's own list is one
		// figure per note from the bottom up; written from the chord, every
		// notehead carried the whole list.
		fingers := chordFingering(e)
		marks.Fingering = nil
		for i, n := range e.Notes {
			own := *n
			own.SlurStart, own.SlurStop = 0, 0
			own.Fingering = fingers[i]
			// Every note of a chord after the first carries <chord/>, which
			// is how MusicXML says "sounds with the previous note".
			note := buildNote(&own, e.Dur, c, i > 0)
			// What is written on the chord is written on each of its
			// noteheads, which is how a reader expects to find a fermata
			// or an arpeggio: but the rhythm, the bracket over a tuplet,
			// the slurs and the words sung are the chord's once, on the
			// first.
			onThis := marks
			if i > 0 {
				onThis.SlurStart, onThis.SlurStop = 0, 0
			}
			applyMarks(&note, &onThis)
			if i == 0 {
				applyRhythm(&note, e.Dur, &e.Marks, c.divisions)
				applyLyrics(&note, e.Lyrics)
			} else {
				applyRhythm(&note, e.Dur, &model.Marks{Tuplet: e.Tuplet}, c.divisions)
				dropTupletEnds(&note)
			}
			out = append(out, note)
		}
		return out
	}
	return nil
}

// buildNote writes a notehead: its pitch or its drum, its sign, its stem and
// what is written on it. dur is how long it sounds, which for a note of a
// chord is the chord's.
func buildNote(n *model.Note, dur model.Duration, c *staffCtx, inChord bool) xmlNote {
	out := xmlNote{Duration: durationIn(dur, c.divisions), Voice: "1"}
	if n.Percussion > 0 {
		// A drum has no pitch, only a place on the staff to be drawn at,
		// and an instrument that says which drum it is.
		step, octave := drumPlace(n, c)
		out.Unpitched = &unpitched{Step: step, Octave: octave}
		out.Instrument = &instrumentRef{ID: drumID(c.partID, n.Percussion)}
	} else {
		out.Pitch = &pitch{
			Step: n.Pitch.Step.String(),
			// Where it sounds under the clef it is read in: MusicXML
			// keeps the octave a clef's number puts in the sound, and
			// gscore what is written. See model.Part.WriteForClef.
			Octave: n.Pitch.Octave + c.clef.Octave(),
		}
		if alter := n.Semitones(); alter != 0 {
			a := alter
			out.Pitch.Alter = &a
		}
	}
	if inChord {
		out.Chord = &empty{}
	}
	if v, dots, ok := n.WrittenDuration(dur).Written(); ok {
		out.Type = typeNames[v]
		out.Dots = make([]empty, dots)
	}
	if name, ok := accidentalNames[n.Accidental]; ok {
		out.Accidental = &accidentalElem{Value: name}
		// A sign in brackets is a reminder, and the file has a word for
		// both halves of that.
		if n.Parens {
			out.Accidental.Parentheses = "yes"
			out.Accidental.Cautionary = "yes"
		}
	}
	switch n.Stem {
	case model.StemUp:
		out.Stem = "up"
	case model.StemDown:
		out.Stem = "down"
	}
	if n.Stemless {
		out.Stem = "none"
	}
	if name := noteheadNames[n.Head]; name != "" || n.Bracketed {
		if name == "" {
			name = "normal"
		}
		out.Notehead = &noteheadElem{Value: name}
		if n.Bracketed {
			out.Notehead.Parentheses = "yes"
		}
	}
	applyMarks(&out, &n.Marks)
	return out
}

// drumPlace is where on the staff a drum is drawn, as the file says it: the
// step and octave a treble clef would read there. The reading turned that into
// gscore's own staff (see convertNote); this turns it back.
func drumPlace(n *model.Note, c *staffCtx) (string, int) {
	if !c.clef.IsPercussion() {
		return n.Pitch.Step.String(), n.Pitch.Octave
	}
	at := n.Pitch.DiatonicIndex() + percussionMiddle
	if lines := c.part.StaffLines; lines > 0 && lines < 5 {
		at -= 5 - lines
	}
	p := model.PitchFromDiatonicIndex(at + 2)
	return p.Step.String(), p.Octave
}

func buildRest(r *model.Rest, divisions int) xmlNote {
	out := xmlNote{
		Rest:     &restElem{},
		Duration: durationIn(r.Dur, divisions),
		Voice:    "1",
	}
	if r.Hidden {
		out.PrintObject = "no"
	}
	applyRhythm(&out, r.Dur, &r.Marks, divisions)
	applyMarks(&out, &r.Marks)
	applyLyrics(&out, r.Lyrics)
	return out
}

// applyRhythm writes how long an element is written as, and the tuplets it is
// in: the arithmetic on the note and the bracket over the group.
//
// The written value comes from the tuplet, not from how long the note
// sounds. A triplet eighth lasts a twelfth of a whole note, and no notehead
// spells a twelfth, so taken from the sounding length every note of every
// tuplet went out with no <type> at all.
func applyRhythm(out *xmlNote, dur model.Duration, m *model.Marks, divisions int) {
	if v, dots, ok := m.WrittenDuration(dur).Written(); ok {
		out.Type = typeNames[v]
		out.Dots = make([]empty, dots)
	}
	actual, normal, ok := m.Tuplet.Ratio()
	if !ok || actual == normal {
		return
	}
	out.TimeMod = &timeModElem{Actual: actual, Normal: normal}
	// The brackets: one for each group the element begins or ends,
	// numbered by how deep it stands — the outer group one, a group inside
	// it two. A group nobody is to see is arithmetic and nothing more: a
	// two-note tremolo is two halves in the time of one, and what is
	// printed is the strokes.
	//
	// Starts outermost first and stops innermost first, as the groups
	// open and close: a reader keeping the open groups in a stack finds
	// the inner one on top.
	depth := m.Tuplet.Depth()
	var starts []tupletElem
	defer func() {
		if len(starts) == 0 {
			return
		}
		if out.Notations == nil {
			out.Notations = &notationsTag{}
		}
		slices.Reverse(starts)
		out.Notations.Tuplets = append(starts, out.Notations.Tuplets...)
	}()
	for t, level := m.Tuplet, depth; t != nil; t, level = t.Outer, level-1 {
		if !t.Start && !t.Stop {
			continue
		}
		if t.Hidden && m.Tremolo.Paired() {
			continue
		}
		mk := func(kind string) tupletElem {
			e := tupletElem{Type: kind, Number: level}
			if t.Hidden {
				e.PrintObject = "no"
			}
			// The group's own ratio, where it is inside another and the
			// arithmetic on its notes is the two multiplied together.
			if kind == "start" && depth > 1 {
				e.Actual = &tupletPortion{Number: t.Actual}
				e.Normal = &tupletPortion{Number: t.Normal}
			}
			return e
		}
		if t.Start {
			starts = append(starts, mk("start"))
		}
		if t.Stop {
			if out.Notations == nil {
				out.Notations = &notationsTag{}
			}
			out.Notations.Tuplets = append(out.Notations.Tuplets, mk("stop"))
		}
	}
}

// dropTupletEnds takes the brackets off a note that is not the first of its
// chord: a group begins and ends once.
func dropTupletEnds(n *xmlNote) {
	if n.Notations != nil {
		n.Notations.Tuplets = nil
	}
}

// applyLyrics writes the syllables sung on a note, a verse at a time.
func applyLyrics(out *xmlNote, ls []model.Lyric) {
	for _, l := range ls {
		out.Lyrics = append(out.Lyrics, buildLyric(l))
	}
}

// buildLyric is one syllable as the file spells it.
//
// Two syllables on one note — "et‿il" — go out as the two, each with its
// syllabic, and the elision between them. Which of them is joined to the
// words around it decides the syllabic of the first and the last, so a
// syllable that ends a word and then elides into the next still has its
// hyphen before it.
func buildLyric(l model.Lyric) lyricElem {
	out := lyricElem{}
	if l.Verse > 0 {
		out.Number = strconv.Itoa(l.Verse)
	}
	if l.Extend {
		out.Extend = &extendElem{}
	}
	if l.Text == "" {
		if out.Extend != nil {
			out.Extend.Type = "stop"
		}
		return out
	}
	pieces := strings.Split(l.Text, "‿")
	before := l.Syllabic == model.SyllableMiddle || l.Syllabic == model.SyllableEnd
	after := l.Syllabic == model.SyllableBegin || l.Syllabic == model.SyllableMiddle
	for i, p := range pieces {
		syl := "single"
		first, last := i == 0, i == len(pieces)-1
		switch {
		case first && last:
			syl = syllabicNames[l.Syllabic]
		case first && before:
			syl = "end"
		case last && after:
			syl = "begin"
		}
		out.Syllabic = append(out.Syllabic, syl)
		out.Text = append(out.Text, p)
		if !last {
			out.Elision = append(out.Elision, "‿")
		}
	}
	return out
}

// syllabicNames is how the file says where in a word a syllable stands.
var syllabicNames = map[model.Syllabic]string{
	model.SyllableSingle: "single",
	model.SyllableBegin:  "begin",
	model.SyllableMiddle: "middle",
	model.SyllableEnd:    "end",
}

// noteheadNames is the MusicXML name of each shape gscore draws other than
// the ordinary one, which needs none. Without it a dead note, a cymbal on a
// staff of pitches and a bar of slashes all went out as ordinary notes.
var noteheadNames = map[model.NoteheadKind]string{
	model.HeadX:            "x",
	model.HeadCircleX:      "circle-x",
	model.HeadTriangle:     "triangle",
	model.HeadDiamond:      "diamond",
	model.HeadSlash:        "slash",
	model.HeadTriangleDown: "inverted triangle",
	model.HeadSquare:       "square",
	model.HeadPlus:         "cross",
	model.HeadCircled:      "circled",
	model.HeadSlashed:      "slashed",
	model.HeadBackSlashed:  "back slashed",
	model.HeadArrowUp:      "arrow up",
	model.HeadArrowDown:    "arrow down",
}

func applyMarks(out *xmlNote, m *model.Marks) {
	// Into whatever is already written on the note: a note of a chord has
	// its own ties and the chord's marks besides, and writing the second
	// over the first lost the ties of every chord that had a fermata.
	var notations notationsTag
	if out.Notations != nil {
		notations = *out.Notations
	}
	used := out.Notations != nil

	// A tie is both a sounding instruction and a printed curve, and MusicXML
	// keeps those separate: <tie> for the sound, <tied> for the notation.

	if m.TieStop {
		out.Tie = append(out.Tie, tieElem{Type: "stop"})
		notations.Tied = append(notations.Tied, tieElem{Type: "stop"})
		used = true
	}
	if m.TieStart {
		out.Tie = append(out.Tie, tieElem{Type: "start"})
		notations.Tied = append(notations.Tied, tieElem{Type: "start"})
		used = true
	}
	// One for each, not one at all: two phrases can close on the same
	// note — a long slur over a line and a short one over the figure that
	// ends it — and written as a single curve the shorter of the two is
	// gone.
	for i := 0; i < m.SlurStop; i++ {
		notations.Slurs = append(notations.Slurs,
			slurElem{Type: "stop", Number: i + 1})
		used = true
	}
	for i := 0; i < m.SlurStart; i++ {
		notations.Slurs = append(notations.Slurs,
			slurElem{Type: "start", Number: i + 1})
		used = true
	}

	var arts articulations
	if notations.Articulations != nil {
		arts = *notations.Articulations
	}
	anyArt := notations.Articulations != nil
	for _, a := range m.Articulations {
		switch a {
		case model.Staccato:
			arts.Staccato = &empty{}
			anyArt = true
		case model.Staccatissimo:
			arts.Staccatissimo = &empty{}
			anyArt = true
		case model.Accent:
			arts.Accent = &empty{}
			anyArt = true
		case model.Tenuto:
			arts.Tenuto = &empty{}
			anyArt = true
		case model.Marcato, model.MarcatoDown:
			arts.Marcato = &empty{}
			anyArt = true
		case model.Stress:
			arts.Stress = &empty{}
			anyArt = true
		case model.Unstress:
			arts.Unstress = &empty{}
			anyArt = true
		case model.Fermata:
			notations.Fermata = &empty{}
			used = true
		}
	}
	// Where the player breathes, which the specification keeps among the
	// articulations although it is not one: a breath mark is about the gap
	// after the note rather than about the note.
	//
	// These were read and never written. A wind part opened in gscore and
	// saved back out as MusicXML came out with nowhere to breathe, which on
	// a page of one long phrase is the difference between music somebody
	// can play and music they cannot.
	switch m.Break {
	case model.BreathComma:
		arts.Breath = &breathElem{}
		anyArt = true
	case model.BreathTick:
		arts.Breath = &breathElem{Value: "tick"}
		anyArt = true
	case model.Caesura, model.CaesuraCurved:
		// The specification has one caesura and gscore has two, the
		// straight pair of strokes and the curved. Both go across as the
		// caesura the format knows: the sign is the instruction, and the
		// shape of it is not.
		arts.Caesura = &empty{}
		anyArt = true
	}
	if anyArt {
		notations.Articulations = &arts
		used = true
	}
	// What the hand does: the fingers, and the bow. The bowings were
	// written among the articulations, where the specification has no
	// place for them and a validating reader stops; and the fingering,
	// read from every file that has it, was never written at all.
	var tech technical
	if notations.Technical != nil {
		tech = *notations.Technical
	}
	anyTech := notations.Technical != nil
	for _, a := range m.Articulations {
		switch a {
		case model.UpBow:
			tech.UpBow = &empty{}
			anyTech = true
		case model.DownBow:
			tech.DownBow = &empty{}
			anyTech = true
		}
	}
	for _, f := range m.Fingering {
		if f = strings.TrimSpace(f); f != "" {
			tech.Fingering = append(tech.Fingering, f)
			anyTech = true
		}
	}
	if anyTech {
		notations.Technical = &tech
		used = true
	}
	// The ornaments: the turn and the mordents, which gscore keeps among
	// the articulations because that is where they are placed, and the
	// trill, which can last and is a span of its own.
	var orn ornaments
	if notations.Ornaments != nil {
		orn = *notations.Ornaments
	}
	anyOrn := notations.Ornaments != nil
	for _, a := range m.Articulations {
		switch a {
		case model.Turn:
			orn.Turn = &empty{}
			anyOrn = true
		case model.TurnInverted:
			orn.TurnInv = &empty{}
			anyOrn = true
		case model.Mordent:
			orn.Mordent = &empty{}
			anyOrn = true
		case model.ShortTrill:
			// The upper mordent, the pralltriller: the specification
			// calls it the inverted mordent.
			orn.MordInv = &empty{}
			anyOrn = true
		}
	}
	// The strokes of a tremolo: through one stem, or between two.
	if t := m.Tremolo; t != nil {
		kind := "single"
		switch {
		case t.Buzz:
			kind = "unmeasured"
		case t.Start:
			kind = "start"
		case t.Stop:
			kind = "stop"
		}
		strokes := ""
		if !t.Buzz {
			strokes = strconv.Itoa(t.Beams())
		}
		orn.Tremolo = append(orn.Tremolo, tremElem{Type: kind, Strokes: strokes})
		anyOrn = true
	}
	if t := m.Trill; t != nil {
		if t.Start {
			orn.Trill = &empty{}
			anyOrn = true
			if name, ok := accidentalNames[t.Accidental]; ok {
				orn.AccMarks = []string{name}
			}
		}
		// The wavy line that carries it on, where it lasts past the note
		// it begins on.
		if t.Start && !t.Stop {
			orn.WavyLine = append(orn.WavyLine, spanElem{Type: "start"})
			anyOrn = true
		}
		if t.Stop && !t.Start {
			orn.WavyLine = append(orn.WavyLine, spanElem{Type: "stop"})
			anyOrn = true
		}
	}
	if anyOrn {
		notations.Ornaments = &orn
		used = true
	}
	// The wavy stroke up a chord that says to spread it.
	if a := m.Arpeggio; a != nil {
		dir := ""
		if a.Down {
			dir = "down"
		}
		notations.Arpeggiate = &arpeggiateElem{Direction: dir}
		used = true
	}
	// And the slide from this note to the next.
	if g := m.Glissando; g != nil {
		if g.Start {
			notations.Glissando = append(notations.Glissando,
				glissElem{Type: "start", Number: 1, Text: g.Text})
		}
		if g.Stop {
			notations.Glissando = append(notations.Glissando,
				glissElem{Type: "stop", Number: 1})
		}
		used = used || g.Start || g.Stop
	}
	if used {
		out.Notations = &notations
	}
}

// endingNumber spells the times through a bracket covers as the file does:
// "1", or "1, 2".
func endingNumber(e *model.Ending) string {
	parts := make([]string, 0, len(e.Numbers))
	for _, n := range e.Numbers {
		parts = append(parts, strconv.Itoa(n))
	}
	return strings.Join(parts, ", ")
}

// buildBarline is what closes the measure it is written on.
//
// A barline in MusicXML belongs to a measure and to one side of it, and the
// repeats are the awkward case: the one closing a passage is written on the
// right of the bar it ends, and the one opening a passage on the *left of the
// bar it opens*, which is the next measure along. So a style that opens a
// repeat produces nothing here and comes back from openingBarline instead, to
// be written at the head of the measure after this one.
func buildBarline(style model.BarlineStyle) *barline {
	switch style {
	case model.BarDouble:
		return &barline{Location: "right", BarStyle: "light-light"}
	case model.BarHeavyLight:
		return &barline{Location: "right", BarStyle: "heavy-light"}
	case model.BarFinal:
		return &barline{Location: "right", BarStyle: "light-heavy"}
	case model.BarNone:
		// An invisible barline is something a score says on purpose, and
		// MusicXML has a word for it. Left out, it came back as an ordinary
		// line and the music had a barline nobody had written.
		return &barline{Location: "right", BarStyle: "none"}
	case model.BarRepeatEnd, model.BarRepeatBoth:
		return &barline{Location: "right", BarStyle: "light-heavy",
			Repeat: &repeatTag{Direction: "backward"}}
	}
	return nil
}

// openingBarline is what a style puts at the head of the measure after it.
//
// Both styles that open a repeat belong here, and neither was exported
// properly. repeat-start was written as a left-hand barline on the measure it
// closes — the bar before the one it opens, and appended after that bar's
// notes, where a left-hand barline cannot be. And repeat-both was not written
// at all: a bar where one repeat ends and the next begins exported as the
// ending alone, so the Badinerie's turn at bar 16 came out as nothing.
func openingBarline(style model.BarlineStyle) *barline {
	switch style {
	case model.BarRepeatStart, model.BarRepeatBoth:
		return &barline{Location: "left", BarStyle: "heavy-light",
			Repeat: &repeatTag{Direction: "forward"}}
	}
	return nil
}

/*
 * The compressed form
 */

// ExportMXL writes a score as .mxl: MusicXML in the zip container the
// specification defines and every other program writes.
//
// The same XML, in a container that makes it a tenth the size — the Altès
// solo is 667 KB of MusicXML and 27 KB as an .mxl. That matters for a file
// somebody is sent, for a file kept in a repository, and for the one place
// size is the whole question: a score carried inside a link.
//
// The layout is fixed by the specification. mimetype comes first and is
// stored rather than deflated, the way ODF and EPUB do it, so that a reader
// can identify the file from its first bytes without unpacking it.
func ExportMXL(w io.Writer, s *model.Score) error {
	const scoreName = "score.musicxml"

	zw := zip.NewWriter(w)
	mt, err := zw.CreateHeader(&zip.FileHeader{
		Name:   "mimetype",
		Method: zip.Store,
	})
	if err != nil {
		return err
	}
	if _, err := io.WriteString(mt, "application/vnd.recordare.musicxml"); err != nil {
		return err
	}

	container, err := zw.Create("META-INF/container.xml")
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(container,
		`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+
			`<container><rootfiles><rootfile full-path="%s" `+
			`media-type="application/vnd.recordare.musicxml+xml"/>`+
			`</rootfiles></container>`+"\n", scoreName); err != nil {
		return err
	}

	score, err := zw.Create(scoreName)
	if err != nil {
		return err
	}
	if err := Export(score, s); err != nil {
		return err
	}
	return zw.Close()
}
