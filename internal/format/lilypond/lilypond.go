/*
 * lilypond.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Package lilypond writes a score as LilyPond source.
//
// LilyPond engraves better than this program does and will for a long time:
// it is decades of work by people who read Gould and Ross, and a score that
// matters is a score worth putting through it. So this is not a fallback
// format, it is the way out to the best engraving there is — and what comes
// out has to be source somebody can read and go on editing, because that is
// what LilyPond source is for.
//
// Three things follow from that.
//
// It is written to be *read*. One staff per variable with the player's name
// on it, the bars one to a line with their numbers in a comment, the
// structure at the bottom where a LilyPond user looks for it. A single line
// of ten thousand notes would compile and would be useless.
//
// It carries everything the model has that LilyPond can say: ties and slurs,
// articulations and ornaments, dynamics and hairpins, tuplets, tremolos of
// both kinds, grace notes, octave lines, repeats and their endings, chord
// symbols over the staff, lyrics under it, rehearsal marks, transposing
// instruments, tablature. What it cannot say it says in a comment rather
// than dropping, so that nothing disappears without a word.
//
// It is checked by compiling it. The tests run the real LilyPond over the
// output where it is installed, because "it looks like LilyPond" is not the
// same claim as "LilyPond reads it".
package lilypond

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/version"
)

func init() {
	format.RegisterExporter(exporter{})
}

type exporter struct{}

func (exporter) Name() string         { return "LilyPond" }
func (exporter) Extensions() []string { return []string{".ly"} }

func (exporter) Export(w io.Writer, s *model.Score) error { return Write(w, s) }

// lilypondVersion is the release the output declares itself for.
//
// Stated rather than left out: LilyPond is told what it is reading rather
// than left to guess, and `convert-ly` can bring the file forward from here
// when the syntax moves again. 2.26 is the current stable release; the one
// thing written here that an older LilyPond would refuse is the plain
// rational an irregular bar's length is given as, which was a moment until
// 2.25 — and convert-ly knows that rule.
const lilypondVersion = "2.26.0"

// Write renders a score as LilyPond source.
func Write(w io.Writer, s *model.Score) error {
	if s == nil {
		return fmt.Errorf("lilypond: there is no score to write")
	}
	e := &writer{s: s}
	e.run()
	_, err := io.WriteString(w, e.b.String())
	return err
}

type writer struct {
	s *model.Score
	b strings.Builder

	// names are the variable each part is written to, in part order.
	names []string
	// used keeps the names apart: two staves called "Flute" would
	// otherwise be one variable written twice.
	used map[string]bool
	// marks is what is printed over each marked bar, with the rehearsal
	// sequence worked out. A mark in the sequence is kept as a place and
	// not as the letter — what it is called depends on every mark before
	// it — so the letter has to be derived, and derived against the whole
	// score. Written down once here because it is asked for by every bar
	// of every staff.
	//
	// Counted by position, with no bar numbers handed in: that is what the
	// bar numbers written down the side of this file are too, so a score
	// whose marks are named after their bars comes out agreeing with its
	// own comments. Where the numbering belongs to the page — an upbeat, a
	// number a file stated for itself — it is the engraver's business, and
	// this is a file rather than a page.
	marks map[int]string
	// lengths is how long each bar is: as long as the staff that makes it
	// longest. See barLengths.
	lengths []model.Duration
}

func (e *writer) run() {
	e.used = map[string]bool{}
	e.marks = e.s.RehearsalMarks(nil)
	e.lengths = barLengths(e.s)

	e.line(`\version "%s"`, lilypondVersion)
	e.line(`%% Written by gscore %s. https://github.com/gscoremusic/gscore`,
		version.Version)
	e.blank()
	e.header()

	for i, p := range e.s.Parts {
		e.blank()
		e.part(i, p)
	}

	e.blank()
	e.book()
}

/*
 * The pieces of the file
 */

func (e *writer) header() {
	id := e.s.Identity
	if id.Title == "" && id.Composer == "" && id.Subtitle == "" &&
		id.Arranger == "" && id.Lyricist == "" && id.Copyright == "" {
		return
	}
	e.line(`\header {`)
	if id.Title != "" {
		e.line("  title = %s", quote(id.Title))
	}
	if id.Subtitle != "" {
		e.line("  subtitle = %s", quote(id.Subtitle))
	}
	if id.Composer != "" {
		e.line("  composer = %s", quote(id.Composer))
	}
	if id.Arranger != "" {
		e.line("  arranger = %s", quote(id.Arranger))
	}
	if id.Lyricist != "" {
		e.line("  poet = %s", quote(id.Lyricist))
	}
	if id.Copyright != "" {
		e.line("  copyright = %s", quote(id.Copyright))
	}
	e.line(`  tagline = ##f`)
	e.line(`}`)
}

// part writes one staff's music as a variable, with its words and its chords
// beside it.
func (e *writer) part(i int, p *model.Part) {
	name := e.variable(p, i)
	e.names = append(e.names, name)

	if p.Name != "" {
		e.line("%% %s", p.Name)
	}
	e.line("%s = {", name)
	e.music(p)
	e.line("}")

	if verses := lyricVerses(p); len(verses) > 0 {
		for _, v := range verses {
			e.blank()
			e.line("%sLyricsVerse%s = \\lyricmode {", name, spellNumber(v.number))
			e.line("  %s", strings.Join(v.words, " "))
			e.line("}")
		}
	}
	if chords := chordLine(p); chords != "" {
		e.blank()
		e.line("%sChords = \\chordmode {", name)
		e.line("  %s", chords)
		e.line("}")
	}
}

// music writes the bars of one staff.
func (e *writer) music(p *model.Part) {
	st := &state{part: p, key: p.KeyAt(0), time: p.TimeAt(0), clef: p.Clef}
	st.length = st.time.BarDuration()

	e.line("  \\clef %s", clefName(p.Clef))
	e.line("  %s", keyCommand(st.key))
	e.line("  \\time %d/%d", st.time.Beats, st.time.BeatValue)
	if t := e.s.Tempo; t.BPM > 0 {
		e.line("  \\tempo %s = %d", lilyDuration(t.Unit), t.BPM)
	}
	// A transposing instrument sounds somewhere other than it is written,
	// and LilyPond is told so rather than left to print a part in the wrong
	// key: everything in here is written pitch, which is what a player
	// reads.
	if c := transposition(p); c != "" {
		e.line("  \\transposition %s", c)
	}
	if p.Hidden {
		e.line("  %% this staff is hidden in gscore")
	}
	// A piece that begins mid-bar has to say so, or every bar line after it
	// is in the wrong place and LilyPond says so once per bar.
	if d, ok := e.pickup(st.time); ok {
		e.line("  \\partial %s", partialLength(d))
	}

	for mi, m := range p.Measures {
		e.measure(st, p, m, mi)
	}
	if st.volta {
		e.line(`  \set Score.repeatCommands = #'((volta #f))`)
		st.volta, st.endVolta = false, false
	}
	e.line("  \\bar %s", quote(barStyle(lastBarline(p))))
}

// measure writes one bar, on one line, with its number beside it.
func (e *writer) measure(st *state, p *model.Part, m *model.Measure, mi int) {
	var pre []string
	if m.Key != nil && *m.Key != st.key {
		st.key = *m.Key
		pre = append(pre, keyCommand(st.key))
	}
	if m.Time != nil && *m.Time != st.time {
		st.time = *m.Time
		pre = append(pre, fmt.Sprintf("\\time %d/%d", st.time.Beats, st.time.BeatValue))
	}
	// The clef this bar opens in, where it is not the one the staff was
	// being read in. A staff is not one clef — a hand drops into the bass
	// for a phrase and comes back — and a file that wrote only the first
	// had every note of those passages on the wrong lines.
	if m.Clef != nil && *m.Clef != st.clef {
		st.clef = *m.Clef
		pre = append(pre, "\\clef "+clefName(st.clef))
	}
	// A line of music that starts here because somebody said so.
	if m.SystemBreak && mi > 0 {
		pre = append(pre, "\\break")
	}
	if m.Tempo != nil && m.Tempo.BPM > 0 {
		pre = append(pre, fmt.Sprintf("\\tempo %s = %d",
			lilyDuration(m.Tempo.Unit), m.Tempo.BPM))
	}
	// The letter, not what the bar says: a mark made as "the next one in
	// the sequence" holds no text at all, and writing the text wrote
	// nothing. The marks are on every staff, as they are in the score, and
	// LilyPond draws one of them over the top staff — a mark belongs to
	// the system and not to a line of it.
	if mark := e.marks[mi]; mark != "" {
		pre = append(pre, fmt.Sprintf(`\mark \markup { \box "%s" }`, escape(mark)))
	}
	if sign := signCommand(m.Sign); sign != "" {
		pre = append(pre, sign)
	}
	// A bracket that ended on the bar before is cleared here, at the head
	// of the bar after it, and not at the foot of its own: LilyPond reads
	// the command where it stands, and one standing after the last note of
	// the ending still belongs to that bar.
	if st.endVolta {
		st.endVolta = false
		if m.Ending == nil || !m.Ending.Start {
			pre = append(pre, `\set Score.repeatCommands = #'((volta #f))`)
			st.volta = false
		}
	}
	if m.Ending != nil && m.Ending.Start {
		pre = append(pre, voltaCommand(m.Ending, st.volta))
		st.volta = true
	}
	if m.Repeat > 0 {
		pre = append(pre, fmt.Sprintf("%% bar repeated %d time(s) in gscore", m.Repeat))
	}
	// How long this bar actually is — on every staff, not on this one: see
	// barLengths. The first bar's shortfall is the pickup and was declared
	// with \\partial, so it is left alone.
	full := st.time.BarDuration()
	have := e.length(mi)
	want := full
	upbeat := mi == 0 && have.Cmp(full) < 0
	if have.Num > 0 && have.Cmp(full) != 0 && !upbeat {
		want = have
	}
	if want.Cmp(st.length) != 0 {
		st.length = want
		pre = append(pre, fmt.Sprintf(
			"\\set Timing.measureLength = #%d/%d", want.Num, want.Den))
	}
	// What this staff has to fill: the bar, or the upbeat where it is one.
	fill := want
	if upbeat && have.Num > 0 {
		fill = have
	}

	body := e.bar(st, p, m, mi, fill)

	var post []string
	if m.Ending != nil && m.Ending.Stop && st.volta {
		st.endVolta = true
	}
	if j := jumpCommand(m.Jump); j != "" {
		post = append(post, j)
	}
	// The closing line, where it is not the ordinary one. The last bar's is
	// written after the loop, so that a final barline is not doubled.
	if mi+1 < len(p.Measures) && m.RightBarline != model.BarSingle {
		post = append(post, fmt.Sprintf(`\bar %s`, quote(barStyle(m.RightBarline))))
	}

	line := strings.TrimSpace(strings.Join(append(append(pre, body), post...), " "))
	e.line("  %s |  %% %d", line, mi+1)
}

/*
 * One bar of music
 */

// state is what has been said so far and does not need saying again.
type state struct {
	part *model.Part
	key  model.KeySignature
	time model.TimeSignature
	// volta says a repeat ending's bracket is open, so that the next one
	// closes it before it opens its own: LilyPond draws one bracket at a
	// time and ends an unfinished one with a complaint.
	volta bool
	// endVolta says the bracket ended with the bar just written and is to
	// be cleared at the head of the next one.
	endVolta bool
	// clef is the clef the staff is being read in as the file stands, so
	// that a change is written where it is one and nowhere else.
	clef model.Clef
	// pedal says the sustaining pedal is down: one that is lifted without
	// having been pressed is not written, as a slur that ends without
	// having begun is not.
	pedal bool
	// beamOpens and beamCloses say the note being written is the first or
	// the last of a group somebody beamed by hand. See manualBeams.
	beamOpens, beamCloses bool
	// open is what has been begun and not ended, in each of the voices
	// LilyPond keeps apart, and cur is the voice being written. last says
	// the note being written is the last that voice will hold before it
	// stops, which is where everything still open in it has to end. See
	// spans.
	open map[string]*spans
	cur  *spans
	last bool
	// length is how long LilyPond currently believes a bar is. A bar that
	// does not fill the meter — the half bar either side of a repeat, an
	// irregular bar somebody wrote on purpose — has to say so, or the bar
	// line lands by arithmetic somewhere else and every bar after it is
	// reported as wrong.
	length model.Duration
}

// spans is what is open in one voice: slurs, a hairpin, a trill's line.
//
// LilyPond draws each of these inside the voice it began in, and a bar of
// two voices is not the voice the bars of one are written in: a slur begun
// in a single-voice bar cannot end in the upper voice of the next, nor one
// begun in a second voice end after that voice has stopped. Written as the
// score has them, such a slur is "unterminated" where it starts and
// "cannot end" where it stops, and a trill's wavy line runs on to the end
// of the piece. So they are counted voice by voice: what a voice still has
// open at its last note is ended there, and an end that arrives in a voice
// with nothing open is not written.
type spans struct {
	slurs   int
	hairpin bool
	trill   bool
}

// voiceKey names the voice a bar's i-th voice is written in: the staff's
// own for a bar of one, and "1", "2" and so on for a bar of several, which
// is what LilyPond calls the voices either side of a \\\\ and what makes
// them the same voices in the next bar written that way.
func voiceKey(several bool, i int) string {
	if !several {
		return ""
	}
	return strconv.Itoa(i + 1)
}

// goesOn says whether the voice bar mi's i-th voice is written in holds
// another note after this bar, before it stops: in the bars that follow
// for as long as they are written the same way and have that voice.
func goesOn(p *model.Part, mi, i int) bool {
	several := len(p.Measures[mi].Voices) > 1
	for next := mi + 1; next < len(p.Measures); next++ {
		m := p.Measures[next]
		if (len(m.Voices) > 1) != several {
			return false
		}
		if i >= len(m.Voices) {
			// A bar of rest keeps the staff's own voice going; a bar of
			// several voices without this one ends it.
			if several {
				return false
			}
			continue
		}
		if hasNote(m.Voices[i]) {
			return true
		}
		if several && len(m.Voices[i].Elements) == 0 {
			return false
		}
	}
	return false
}

func hasNote(v *model.Voice) bool {
	return lastNote(v) >= 0
}

// lastNote is where a voice's last note or chord is, or -1.
func lastNote(v *model.Voice) int {
	for i := len(v.Elements) - 1; i >= 0; i-- {
		switch v.Elements[i].(type) {
		case *model.Note, *model.Chord:
			return i
		}
	}
	return -1
}

// bar writes one bar of one staff, filled out to fill: how long the bar is
// on every staff. A staff whose own music stops short of that — one
// sixteenth where the staff below has sixteen — is carried to the end of
// the bar with rests that are not drawn, or it would be that much ahead of
// the others from there to the end of the piece.
func (e *writer) bar(st *state, p *model.Part, m *model.Measure, mi int, fill model.Duration) string {
	if barLength(m).Num == 0 {
		return fullBarRest(fill)
	}
	pad := ""
	if short := fill.Sub(barLength(m)).Reduced(); short.Num > 0 {
		var skips []string
		for _, d := range spell(short) {
			skips = append(skips, "s"+lilyDuration(d))
		}
		pad = strings.Join(skips, " ")
	}
	several := len(m.Voices) > 1
	var parts []string
	for i, v := range m.Voices {
		key := voiceKey(several, i)
		if st.open == nil {
			st.open = map[string]*spans{}
		}
		if st.open[key] == nil {
			st.open[key] = &spans{}
		}
		st.cur = st.open[key]
		text := e.voice(st, p, v, mi, !goesOn(p, mi, i))
		if i == 0 && pad != "" {
			text = strings.TrimSpace(text + " " + pad)
		}
		parts = append(parts, text)
	}
	if several {
		// Two voices on one staff: LilyPond writes them in parallel.
		return "<< { " + strings.Join(parts, " } \\\\ { ") + " } >>"
	}
	return parts[0]
}

// voice writes one voice of a bar. ends says the voice it is written in
// holds no note after this bar, so what is open in it ends at its last
// note here.
func (e *writer) voice(st *state, p *model.Part, v *model.Voice, mi int, ends bool) string {
	var out []string
	var open *model.Tuplet
	final := -1
	if ends {
		final = lastNote(v)
	}
	opens, closes := manualBeams(v)
	for i := 0; i < len(v.Elements); i++ {
		el := v.Elements[i]
		mk := marksOf(el)
		st.last = i == final
		st.beamOpens, st.beamCloses = opens[i], closes[i]

		// A tuplet is a group in LilyPond, not a mark on each note, so it
		// is opened at the first note that carries it and closed after the
		// last.
		if mk != nil && mk.Tuplet != nil && open == nil {
			open = mk.Tuplet
			out = append(out, fmt.Sprintf("\\tuplet %d/%d {",
				open.Actual, open.Normal))
		}

		// A two-note tremolo is a repeat in LilyPond, which is the honest
		// way to put it: the pair is written once and played as many times
		// as the beams say.
		if mk != nil && mk.Tremolo.Paired() && mk.Tremolo.Start && i+1 < len(v.Elements) {
			if next := marksOf(v.Elements[i+1]); next != nil &&
				next.Tremolo.Paired() && next.Tremolo.Stop {
				out = append(out, e.tremoloPair(st, p, el, v.Elements[i+1], mk.Tremolo))
				i++
				if open != nil {
					open = nil
					out = append(out, "}")
				}
				continue
			}
		}

		out = append(out, e.element(st, p, el, mi))

		// Closed after the note marked as the end of it, or after the last
		// note of the bar that carries one — a tuplet whose end was never
		// marked is still a group, and leaving it open would swallow the
		// rest of the staff.
		if open != nil {
			done := mk == nil || mk.Tuplet == nil || mk.Tuplet.Stop
			if i+1 >= len(v.Elements) || !carriesTuplet(v.Elements[i+1], open) {
				done = true
			}
			if done {
				open = nil
				out = append(out, "}")
			}
		}
	}
	st.last = false
	st.beamOpens, st.beamCloses = false, false
	return strings.Join(out, " ")
}

// manualBeams finds the groups somebody beamed by hand in one voice of a
// bar, and says which notes open one and which close one.
//
// Left to itself LilyPond beams by the metre, which is right for a note
// that says nothing and wrong for one that does: four eighths joined
// across the middle of a bar, a sixteenth kept apart from its neighbours.
// A group is the notes from one that starts a beam, or carries one on with
// none open, to the one that stops it or the last that carries it on. Only
// what can be beamed is: a run of notes shorter than a quarter with nothing
// between them, two of them at least. Anything else the marks say — a beam
// over a rest, one that runs on into the next bar — is left to the metre,
// because half a beam is a file LilyPond stops at.
func manualBeams(v *model.Voice) (opens, closes map[int]bool) {
	opens, closes = map[int]bool{}, map[int]bool{}
	quarter := model.Duration{Num: 1, Den: 4}
	beamable := func(el model.Element) bool {
		switch el.(type) {
		case *model.Note, *model.Chord:
		default:
			return false
		}
		if el.Duration().Cmp(quarter) >= 0 {
			return false
		}
		mk := marksOf(el)
		return mk != nil && !mk.Tremolo.Paired()
	}
	start := -1
	end := func(last int) {
		if start >= 0 && last > start {
			opens[start], closes[last] = true, true
		}
		start = -1
	}
	for i, el := range v.Elements {
		if !beamable(el) {
			end(i - 1)
			continue
		}
		switch marksOf(el).Beam {
		case model.BeamStart:
			end(i - 1)
			start = i
		case model.BeamContinue:
			if start < 0 {
				start = i
			}
		case model.BeamStop:
			if start < 0 {
				continue
			}
			end(i)
		default:
			end(i - 1)
		}
	}
	end(len(v.Elements) - 1)
	return opens, closes
}

// tremoloPair writes two notes alternating: \repeat tremolo n { a b }.
func (e *writer) tremoloPair(st *state, p *model.Part, a, b model.Element,
	tr *model.Tremolo) string {

	// How many times the pair is heard: the whole length divided by the
	// length of the two notes the beams stand for.
	total := a.Duration().Add(b.Duration())
	each := tr.Repeat()
	n := 2
	if each.Float() > 0 {
		n = int(total.Float()/each.Float()/2 + 0.5)
	}
	if n < 1 {
		n = 1
	}
	// Inside the repeat each note is written at the length the beams say,
	// which is what makes the arithmetic come out: n times two of them is
	// the pair's whole length.
	wrote := lilyDuration(each)
	return fmt.Sprintf("\\repeat tremolo %d { %s%s %s%s }", n,
		e.pitchOf(st, p, a), wrote, e.pitchOf(st, p, b), wrote)
}

// element writes one note, chord or rest with everything attached to it.
func (e *writer) element(st *state, p *model.Part, el model.Element, mi int) string {
	mk := marksOf(el)
	var b strings.Builder

	if mk != nil && mk.Grace != nil && len(mk.Grace.Notes) > 0 {
		b.WriteString(e.grace(st, p, mk.Grace))
		b.WriteByte(' ')
	}
	if mk != nil && mk.Octave != nil && mk.Octave.Start && mk.Octave.Amount != 0 {
		b.WriteString(fmt.Sprintf("\\ottava #%d ", mk.Octave.Amount))
	}
	// A clef or a key that changes at this note, in the middle of its bar.
	if mk != nil && mk.Clef != nil && *mk.Clef != st.clef {
		st.clef = *mk.Clef
		b.WriteString("\\clef " + clefName(st.clef) + " ")
	}
	if mk != nil && mk.Key != nil && *mk.Key != st.key {
		st.key = *mk.Key
		b.WriteString(keyCommand(st.key) + " ")
	}
	// A rolled chord that rolls downwards says so before it is written.
	if mk != nil && mk.Arpeggio != nil && mk.Arpeggio.Down {
		b.WriteString("\\arpeggioArrowDown ")
	}

	b.WriteString(e.pitchOf(st, p, el))
	// Inside a tuplet a note is written as the value it stands in for, not
	// as the length it sounds: three quarters in the time of two are
	// written as quarters and LilyPond does the arithmetic. Writing the
	// sounding length instead gave an eighth, and the bar came out short.
	d := el.Duration()
	if mk != nil && mk.Tuplet != nil && mk.Tuplet.Normal > 0 {
		d = d.Scale(mk.Tuplet.Actual, mk.Tuplet.Normal)
	}
	b.WriteString(lilyDuration(d))

	if mk != nil {
		b.WriteString(e.after(st, el, mk))
	}
	if mk != nil && mk.Arpeggio != nil && mk.Arpeggio.Down {
		b.WriteString(" \\arpeggioNormal")
	}
	if mk != nil && mk.Octave != nil && mk.Octave.Stop {
		b.WriteString(" \\ottava #0")
	}
	// A breath is taken after the note it is written on.
	if mk != nil {
		switch mk.Break {
		case model.BreathComma, model.BreathTick:
			b.WriteString(" \\breathe")
		case model.Caesura, model.CaesuraCurved:
			b.WriteString(" \\caesura")
		}
	}
	return b.String()
}

// pitchOf is the note, the chord or the rest itself, without its length.
func (e *writer) pitchOf(st *state, p *model.Part, el model.Element) string {
	switch n := el.(type) {
	case *model.Note:
		if n.Percussion > 0 {
			// A drum is not a pitch. LilyPond has a mode of its own for
			// them; written here as the pitch it was given, which is what
			// the staff shows.
			return pitchName(n.Pitch)
		}
		return pitchName(n.Pitch)
	case *model.Chord:
		var names []string
		for _, cn := range n.Notes {
			names = append(names, pitchName(cn.Pitch))
		}
		return "<" + strings.Join(names, " ") + ">"
	case *model.Rest:
		return "r"
	}
	return "r"
}

// after is everything written behind a note: its ties and slurs, the marks
// on it, the words under it.
func (e *writer) after(st *state, el model.Element, m *model.Marks) string {
	var b strings.Builder

	// A one-note tremolo is a colon and the length of the repeated note.
	if m.Tremolo != nil && !m.Tremolo.Paired() {
		if m.Tremolo.Buzz {
			b.WriteString(":32") // the fastest measured thing, with a note
		} else {
			b.WriteString(":" + strconv.Itoa(1<<(m.Tremolo.Beams()+2)))
		}
	}
	if m.TieStart {
		b.WriteString("~")
	}
	// A beam written by hand: opened on its first note and closed on its
	// last. And a note kept off every beam says so.
	if st.beamOpens {
		b.WriteString("[")
	}
	if st.beamCloses {
		b.WriteString("]")
	}
	if m.Beam == model.BeamNone && el.Duration().Cmp(model.Duration{Num: 1, Den: 4}) < 0 {
		b.WriteString("\\noBeam")
	}
	for _, a := range m.Articulations {
		b.WriteString(articulation(a))
	}
	// A fingering for each notehead, from the bottom up. A figure is
	// written as one; anything else — "1-2", a substitution — as the words
	// it is.
	for _, f := range m.Fingering {
		f = strings.TrimSpace(f)
		switch {
		case f == "":
		case len(f) == 1 && f[0] >= '0' && f[0] <= '9':
			b.WriteString("-" + f)
		default:
			b.WriteString("-\\finger " + quote(f))
		}
	}
	if m.Arpeggio != nil {
		b.WriteString("\\arpeggio")
	}
	if m.Glissando != nil && m.Glissando.Start && !st.last {
		b.WriteString("\\glissando")
	}
	// The sustaining pedal: down, up, or up and down again at a change.
	if p := m.Pedal; p != nil && !p.Hidden {
		switch {
		case p.Change && st.pedal:
			b.WriteString("\\sustainOff\\sustainOn")
		case p.Stop && st.pedal:
			b.WriteString("\\sustainOff")
			st.pedal = false
		case (p.Start || p.Change) && !st.pedal:
			b.WriteString("\\sustainOn")
			st.pedal = true
		}
	}
	cur := st.cur
	if cur == nil {
		cur = &spans{}
		st.cur = cur
	}
	// A trill's line runs to where it is stopped, in the voice it began
	// in. One that could not be stopped there — its voice has no note
	// after this one — is the sign alone.
	startTrill := m.Trill != nil && m.Trill.Start && !m.Trill.Stop
	stopTrill := m.Trill != nil && m.Trill.Stop && !m.Trill.Start
	switch {
	case m.Trill != nil && m.Trill.Start && m.Trill.Stop:
		b.WriteString("\\trill")
	case startTrill && st.last:
		b.WriteString("\\trill")
		startTrill = false
	case startTrill:
		b.WriteString("\\startTrillSpan")
	}
	d := dynamic(m.Dynamic)
	// A marking written in words of its own — "più f", "p subito" — is
	// those words under the note, which no sign of LilyPond's says.
	if m.DynamicText != "" && d != "" {
		d = fmt.Sprintf(`_\markup { \italic %s }`, quote(m.DynamicText))
	}
	if d != "" {
		b.WriteString(d)
		// A dynamic is where a hairpin before it arrives.
		cur.hairpin = false
	}
	if m.Hairpin != nil {
		// One begun on the last note its voice holds has nowhere to go.
		if m.Hairpin.Start && (!st.last || m.Hairpin.Stop) {
			switch m.Hairpin.Kind {
			case model.Crescendo:
				b.WriteString("\\<")
				cur.hairpin = true
			case model.Diminuendo:
				b.WriteString("\\>")
				cur.hairpin = true
			}
		}
		if m.Hairpin.Stop {
			b.WriteString("\\!")
			cur.hairpin = false
		}
	}
	if st.last && cur.hairpin {
		b.WriteString("\\!")
		cur.hairpin = false
	}
	// The one that ends closes before the one that begins opens: a note
	// that does both is ")(", and "()" is a slur with nothing in it, which
	// LilyPond rightly refuses.
	//
	// Counted, because a score read from somewhere else can hold a slur
	// that ends without having begun — overlapping slurs in the file it
	// came from, a passage copied out of the middle of one. LilyPond stops
	// and complains at a stray close; gscore knows there is nothing open
	// and simply does not write it. And counted in the voice being
	// written: see spans.
	if m.SlurStop > 0 && cur.slurs > 0 {
		b.WriteString(")")
		cur.slurs--
	}
	if m.SlurStart > 0 && !st.last {
		b.WriteString("(")
		cur.slurs++
	}
	if st.last && cur.slurs > 0 {
		b.WriteString(strings.Repeat(")", cur.slurs))
		cur.slurs = 0
	}
	if stopTrill && cur.trill {
		b.WriteString("\\stopTrillSpan")
		cur.trill = false
	}
	if startTrill {
		cur.trill = true
	}
	if st.last && cur.trill && !startTrill {
		b.WriteString("\\stopTrillSpan")
		cur.trill = false
	}
	for _, t := range m.Texts {
		side := "^"
		if t.Placement == model.PlacementBelow {
			side = "_"
		}
		b.WriteString(fmt.Sprintf(`%s\markup { \italic "%s" }`, side, escape(t.Text)))
	}
	for _, sm := range m.Symbols {
		// A symbol the user drew is a picture, and LilyPond has no idea
		// what it was. Saying so is better than losing it silently.
		b.WriteString(fmt.Sprintf(" %% hand-drawn symbol %q", sm.Name))
	}
	return b.String()
}

// grace writes the little notes in front of one.
func (e *writer) grace(st *state, p *model.Part, g *model.GraceGroup) string {
	var notes []string
	for _, n := range g.Notes {
		notes = append(notes, pitchName(n.Pitch)+lilyDuration(n.Dur))
	}
	word := "\\grace"
	if g.Slashed && len(g.Notes) == 1 {
		word = "\\acciaccatura"
	}
	return word + " { " + strings.Join(notes, " ") + " }"
}

/*
 * Lyrics and chord symbols, which are their own voices in LilyPond
 */

type verse struct {
	number int
	words  []string
}

// lyricVerses collects the words of a staff, one list per verse.
func lyricVerses(p *model.Part) []verse {
	byVerse := map[int][]string{}
	for _, m := range p.Measures {
		for _, v := range m.Voices {
			for _, el := range v.Elements {
				mk := marksOf(el)
				if mk == nil {
					continue
				}
				for _, ly := range mk.Lyrics {
					n := ly.Verse
					if n < 1 {
						n = 1
					}
					word := escape(ly.Text)
					// A syllable in the middle of a word is joined to the
					// next with a hyphen, which is LilyPond's "--", and a
					// held one with "__".
					switch ly.Syllabic {
					case model.SyllableBegin, model.SyllableMiddle:
						word += " --"
					}
					if ly.Extend {
						word += " __"
					}
					byVerse[n] = append(byVerse[n], word)
				}
			}
		}
	}
	var out []verse
	for n, words := range byVerse {
		out = append(out, verse{number: n, words: words})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].number < out[j].number })
	return out
}

// chordLine is the chord symbols of a staff as a chordmode line, each with
// the length it is in force for.
//
// Written as a voice of its own because that is how LilyPond puts chords
// over a staff: the symbols have durations and line up with the music by
// having the same total length, not by being attached to notes.
//
// Empty where the staff has no chords at all. A line of nothing but spaces
// would still bring a ChordNames context into being, and an empty
// ChordNames prints "N.C." over every bar — which is how a score for
// seventeen players came out with "no chord" written over all of them.
func chordLine(p *model.Part) string {
	var out []string
	pending := model.Duration{Num: 0, Den: 1}
	var current *model.ChordSymbol
	any := false

	flush := func() {
		if pending.Num == 0 {
			return
		}
		for i, d := range spell(pending) {
			name := "s" // silence: before the first chord, and holding one
			if current != nil && i == 0 {
				name = chordName(current)
			}
			out = append(out, name+lilyDuration(d))
		}
		pending = model.Duration{Num: 0, Den: 1}
	}

	for _, m := range p.Measures {
		for _, v := range m.Voices {
			for _, el := range v.Elements {
				mk := marksOf(el)
				if mk != nil && mk.Chord != nil {
					flush()
					current = mk.Chord
					any = true
				}
				pending = pending.Add(el.Duration())
			}
			break // the chords belong to the staff, not to each voice
		}
	}
	flush()
	if !any || len(out) == 0 {
		return ""
	}
	return strings.Join(out, " ")
}

/*
 * The score block
 */

func (e *writer) book() {
	e.line(`\score {`)
	if len(e.names) == 1 {
		e.staff(e.s.Parts[0], e.names[0], "  ", true)
	} else {
		e.line(`  <<`)
		e.staves(0, len(e.s.Parts)-1, "    ", e.s.Groups)
		e.line(`  >>`)
	}
	e.line(`  \layout { }`)
	e.line(`  \midi { }`)
	e.line(`}`)
}

// staves writes the staves from one to another, with the groups that join
// them: a brace is one instrument on several staves, a bracket a family of
// them, and LilyPond has a context for each.
//
// Without them a piano came out as two staves that happened to be next to
// each other — no brace, no barlines through the gap, and its name written
// against the upper staff alone. A group is written where it holds its
// staves whole; one that only half overlaps another cannot be said in a
// language of nested brackets and its staves are written plainly.
func (e *writer) staves(from, to int, indent string, groups []model.StaffGroup) {
	for i := from; i <= to; {
		// The widest group that opens here and fits, which is the outer
		// one where two are nested.
		at := -1
		for gi, g := range groups {
			if g.First != i || g.Last > to || g.Last <= g.First {
				continue
			}
			if at < 0 || g.Last > groups[at].Last {
				at = gi
			}
		}
		if at < 0 {
			e.staff(e.s.Parts[i], e.names[i], indent, true)
			i++
			continue
		}
		g := groups[at]
		rest := append(append([]model.StaffGroup{}, groups[:at]...), groups[at+1:]...)
		kind := "StaffGroup"
		switch {
		case g.Symbol == model.GroupBrace:
			kind = "PianoStaff"
		case g.Symbol == model.GroupLine:
			kind = `StaffGroup \with { systemStartDelimiter = #'SystemStartBar }`
		case !g.Barlines:
			// A bracket whose barlines stop at each staff: a choir.
			kind = "ChoirStaff"
		}
		// One instrument is named once, beside its brace.
		named := g.Symbol == model.GroupBrace && g.Name != ""
		if named {
			kind += fmt.Sprintf(` \with { instrumentName = %s shortInstrumentName = %s }`,
				quote(g.Name), quote(shortName(g.Name)))
		}
		e.line(`%s\new %s <<`, indent, kind)
		if named {
			for n := g.First; n <= g.Last; n++ {
				e.staff(e.s.Parts[n], e.names[n], indent+"  ", false)
			}
		} else {
			e.staves(g.First, g.Last, indent+"  ", rest)
		}
		e.line(`%s>>`, indent)
		i = g.Last + 1
	}
}

// staff writes one staff. named says it carries its own name: the staves of
// an instrument named beside its brace do not.
func (e *writer) staff(p *model.Part, name, indent string, named bool) {
	kind := "Staff"
	if p.Tab != nil {
		kind = "TabStaff"
	}
	with := ""
	if p.Name != "" && named {
		with = fmt.Sprintf(` \with { instrumentName = %s shortInstrumentName = %s }`,
			quote(p.Name), quote(shortName(p.Name)))
	}

	verses := lyricVerses(p)
	chords := chordLine(p) != ""

	if len(verses) == 0 && !chords {
		e.line(`%s\new %s%s { \%s }`, indent, kind, with, name)
		return
	}
	// The chord names go above the staff and the words below it, both
	// beside it rather than inside it: a Lyrics context nested in a Staff
	// is one LilyPond cannot place, and it says so.
	e.line(`%s<<`, indent)
	if chords {
		e.line(`%s  \new ChordNames { \%sChords }`, indent, name)
	}
	e.line(`%s  \new %s%s { \new Voice = "%s" { \%s } }`,
		indent, kind, with, name, name)
	for _, v := range verses {
		e.line(`%s  \new Lyrics \lyricsto "%s" { \%sLyricsVerse%s }`,
			indent, name, name, spellNumber(v.number))
	}
	e.line(`%s>>`, indent)
}

/*
 * Spelling the pieces
 */

// pitchName is a pitch in LilyPond's absolute notation: the letter, its
// accidental, and a mark for each octave away from the one below middle C.
func pitchName(p model.Pitch) string {
	letter := strings.ToLower(p.Step.String())
	if letter == "" {
		letter = "c"
	}
	letter = letter[:1]

	switch p.Alter {
	case 2:
		letter += "isis"
	case 1:
		letter += "is"
	case -1:
		letter += "es"
	case -2:
		letter += "eses"
	}
	// c' is middle C, which gscore calls octave 4.
	switch n := p.Octave - 3; {
	case n > 0:
		letter += strings.Repeat("'", n)
	case n < 0:
		letter += strings.Repeat(",", -n)
	}
	return letter
}

// lilyDuration is a length written the way LilyPond writes one: the number
// the note is a fraction of, and a dot for each half added.
//
// A length that is not a note value — which the model allows, a tuplet's
// members being thirds of things — is written as the nearest value it is
// built from, because inside a \tuplet that is exactly what it is.
func lilyDuration(d model.Duration) string {
	if v, dots, ok := d.Written(); ok {
		return valueName(v) + strings.Repeat(".", dots)
	}
	// Not a written value: the members of a tuplet are thirds and fifths
	// of things and have no name of their own. Inside a \\tuplet what is
	// written is the value they stand in for, so the nearest plain value
	// not longer than this one is the right answer and keeps the bar from
	// over-running.
	den := 1
	for den < 128 {
		v := model.Duration{Num: 1, Den: den}
		if v.Float() <= d.Float()+1e-9 {
			break
		}
		den *= 2
	}
	return strconv.Itoa(den)
}

func valueName(v model.NoteValue) string {
	switch v {
	case model.DoubleWhole:
		return "\\breve"
	case model.Whole:
		return "1"
	case model.Half:
		return "2"
	case model.Quarter:
		return "4"
	case model.Eighth:
		return "8"
	case model.Sixteenth:
		return "16"
	case model.ThirtySecond:
		return "32"
	case model.SixtyFourth:
		return "64"
	}
	return "4"
}

// spell breaks a length into the note values it is written with.
func spell(d model.Duration) []model.Duration {
	var out []model.Duration
	left := d
	for left.Num > 0 && len(out) < 8 {
		den := 1
		for den <= 128 {
			v := model.Duration{Num: 1, Den: den}
			if v.Float() <= left.Float()+1e-9 {
				break
			}
			den *= 2
		}
		v := model.Duration{Num: 1, Den: den}
		if v.Float() > left.Float()+1e-9 {
			break
		}
		out = append(out, v)
		left = left.Sub(v).Reduced()
	}
	if len(out) == 0 {
		out = append(out, d)
	}
	return out
}

// fullBarRest is a whole bar of silence, of the length the bar is: the
// meter's, or an irregular bar's own, which is written as a fraction of a
// whole note where no one note value says it.
func fullBarRest(d model.Duration) string {
	d = d.Reduced()
	if len(spell(d)) == 1 || dotted(d) {
		return "R" + lilyDuration(d)
	}
	return fmt.Sprintf("R1*%d/%d", d.Num, d.Den)
}

// dotted says a length is one note value with a dot or two: three or
// seven of the next values down.
func dotted(d model.Duration) bool {
	d = d.Reduced()
	return (d.Num == 3 || d.Num == 7) && d.Den > 1 && d.Den&(d.Den-1) == 0
}

// partialLength is an upbeat's length as \\partial takes it: a note value,
// or so many of a small one where no one value says it.
func partialLength(d model.Duration) string {
	d = d.Reduced()
	if len(spell(d)) == 1 || dotted(d) {
		return lilyDuration(d)
	}
	return fmt.Sprintf("%d*%d", d.Den, d.Num)
}

// pickup is the length of an opening bar that is shorter than the meter
// says, which is what an anacrusis is.
//
// Only the first bar, and only when it is short: a short bar in the middle
// of a piece is somebody's mistake or a deliberate irregular bar, and
// neither is a pickup. Measured on every staff, as every bar is.
func (e *writer) pickup(t model.TimeSignature) (model.Duration, bool) {
	have := e.length(0)
	if have.Num == 0 || have.Cmp(t.BarDuration()) >= 0 {
		return model.Duration{}, false
	}
	return have, true
}

// length is how long bar mi is, or nothing where no staff has it.
func (e *writer) length(mi int) model.Duration {
	if mi < 0 || mi >= len(e.lengths) {
		return model.Duration{Num: 0, Den: 1}
	}
	return e.lengths[mi]
}

// barLengths is how long each bar of the score is: as long as the staff
// that makes it longest.
//
// The bars of a score are one above the other, so a bar has one length
// whatever each staff holds of it. Measured staff by staff, a bar the
// right hand had one sixteenth of and the left hand sixteen was written
// as a sixteenth on one staff and a whole bar on the other: the right
// hand was fifteen sixteenths ahead from there to the end, no bar line of
// one staff stood over a bar line of the other, and LilyPond — which
// breaks a line only where they do — ran the music off the page.
func barLengths(s *model.Score) []model.Duration {
	var out []model.Duration
	for _, p := range s.Parts {
		for mi, m := range p.Measures {
			if mi >= len(out) {
				out = append(out, model.Duration{Num: 0, Den: 1})
			}
			if d := barLength(m); d.Cmp(out[mi]) > 0 {
				out[mi] = d
			}
		}
	}
	return out
}

// barLength is how much music a bar actually holds, which is not always
// what the meter says.
func barLength(m *model.Measure) model.Duration {
	out := model.Duration{Num: 0, Den: 1}
	for _, v := range m.Voices {
		d := model.Duration{Num: 0, Den: 1}
		for _, el := range v.Elements {
			d = d.Add(el.Duration())
		}
		if d.Cmp(out) > 0 {
			out = d
		}
	}
	return out.Reduced()
}

func clefName(c model.Clef) string {
	if c.IsPercussion() {
		return "percussion"
	}
	if c.Sign() == model.SignNone {
		return "treble" // read where the treble reads; LilyPond draws a clef
	}
	name := map[model.ClefSign][6]string{
		model.SignG: {"", "french", "treble", "treble", "treble", "treble"},
		model.SignC: {"", "soprano", "mezzosoprano", "alto", "tenor", "baritone"},
		model.SignF: {"", "bass", "bass", "varbaritone", "bass", "subbass"},
	}[c.Sign()][c.Line()]
	// LilyPond's own spelling for the octave, which draws the number over
	// or under the sign.
	switch c.Octave() {
	case -2:
		name += "_15"
	case -1:
		name += "_8"
	case 1:
		name += "^8"
	case 2:
		name += "^15"
	}
	// Quoted where there is a number, which LilyPond would otherwise read
	// as an articulation on the clef.
	if c.Octave() != 0 {
		name = `"` + name + `"`
	}
	return name
}

// keyCommand is the key signature as LilyPond names it: a tonic and a mode.
func keyCommand(k model.KeySignature) string {
	major := [...]string{"c", "g", "d", "a", "e", "b", "fis", "cis"}
	flat := [...]string{"c", "f", "bes", "ees", "aes", "des", "ges", "ces"}
	n := k.Fifths
	switch {
	case n >= 0 && n < len(major):
		return "\\key " + major[n] + " \\major"
	case n < 0 && -n < len(flat):
		return "\\key " + flat[-n] + " \\major"
	}
	return "\\key c \\major"
}

func articulation(a model.Articulation) string {
	switch a {
	case model.Staccato:
		return "-."
	case model.Staccatissimo:
		return "-!"
	case model.Accent:
		return "->"
	case model.Tenuto:
		return "--"
	case model.Marcato, model.MarcatoDown:
		return "-^"
	case model.Fermata:
		return "\\fermata"
	case model.UpBow:
		return "\\upbow"
	case model.DownBow:
		return "\\downbow"
	case model.Mordent:
		return "\\mordent"
	case model.ShortTrill:
		return "\\prall"
	case model.Turn:
		return "\\turn"
	case model.TurnInverted:
		return "\\reverseturn"
	}
	return ""
}

func dynamic(d model.Dynamic) string {
	switch d {
	case model.DynamicNone:
		return ""
	case model.SForzando:
		return "\\sf"
	case model.Rinforzando:
		return "\\rfz"
	case model.FortePiano:
		return "\\fp"
	}
	if s := d.String(); s != "" {
		return "\\" + s
	}
	return ""
}

func barStyle(b model.BarlineStyle) string {
	switch b {
	case model.BarDouble:
		return "||"
	case model.BarFinal:
		return "|."
	case model.BarHeavyLight:
		return ".|"
	case model.BarRepeatStart:
		return ".|:"
	case model.BarRepeatEnd:
		return ":|."
	case model.BarRepeatBoth:
		return ":|.|:"
	case model.BarNone:
		return ""
	}
	return "|"
}

func signCommand(s model.Sign) string {
	switch s {
	case model.Segno:
		return `\mark \markup { \musicglyph "scripts.segno" }`
	case model.Coda:
		return `\mark \markup { \musicglyph "scripts.coda" }`
	}
	return ""
}

func jumpCommand(j *model.Jump) string {
	if j == nil {
		return ""
	}
	if t := strings.TrimSpace(j.Label()); t != "" {
		return fmt.Sprintf(`\mark \markup { \italic "%s" }`, escape(t))
	}
	return ""
}

// voltaCommand opens a repeat ending. LilyPond's own \repeat volta wraps the
// music it applies to, which a bar-at-a-time writer cannot do, so the
// brackets are set by hand — which is what LilyPond offers for exactly this.
func voltaCommand(en *model.Ending, open bool) string {
	var nums []string
	for _, n := range en.Numbers {
		nums = append(nums, strconv.Itoa(n))
	}
	label := strings.Join(nums, ", ")
	if label == "" {
		label = "1"
	}
	if open {
		return fmt.Sprintf(
			`\set Score.repeatCommands = #'((volta #f) (volta "%s"))`, label)
	}
	return fmt.Sprintf(`\set Score.repeatCommands = #'((volta "%s"))`, label)
}

// transposition is the pitch a transposing instrument sounds when it reads a
// written C, which is how LilyPond is told what kind of instrument it is.
//
// Spelled from the interval rather than from a semitone count, so that a
// clarinet in B flat says b flat and not a sharp: the letter comes from the
// diatonic step and the accidental from what is left over.
func transposition(p *model.Part) string {
	if p.Transpose.IsZero() {
		return ""
	}
	c := model.Pitch{Step: model.StepC, Octave: 4}
	steps := p.Transpose.Steps()
	semis := p.Transpose.Semitones()

	out := model.Pitch{
		Step:   model.Step(((int(c.Step)+steps)%7 + 7) % 7),
		Octave: c.Octave + floorDiv(int(c.Step)+steps, 7),
	}
	// Whatever the letter does not account for is the accidental.
	out.Alter = c.MIDI() + semis - model.Pitch{Step: out.Step, Octave: out.Octave}.MIDI()
	if out.Alter < -2 || out.Alter > 2 {
		return "" // not a spelling anybody writes; better said not at all
	}
	return pitchName(out)
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

func chordName(c *model.ChordSymbol) string {
	if c == nil {
		return "s"
	}
	if c.Root == "" {
		// Text that is not a chord — "N.C.", a direction — cannot be said
		// in chordmode, so the space keeps the line's length right.
		return "s"
	}
	root := strings.ToLower(c.Root[:1])
	for _, r := range c.Root[1:] {
		switch r {
		case '#':
			root += "is"
		case 'b':
			root += "es"
		}
	}
	root += "'"
	q := strings.ToLower(strings.TrimSpace(c.Quality))
	switch {
	case q == "", q == "maj":
		// nothing: a bare root is major
	case q == "m", q == "min", q == "-":
		root += ":m"
	case q == "7":
		root += ":7"
	case q == "m7", q == "min7":
		root += ":m7"
	case q == "maj7", q == "M7":
		root += ":maj7"
	case q == "dim":
		root += ":dim"
	case q == "aug", q == "+":
		root += ":aug"
	default:
		root += ":" + q
	}
	if c.Bass != "" {
		root += "/" + strings.ToLower(c.Bass[:1])
	}
	return root
}

/*
 * Odds and ends
 */

func (e *writer) variable(p *model.Part, i int) string {
	base := identifier(p.Name)
	if base == "" {
		base = "part"
	}
	name := base
	for n := 2; e.used[name]; n++ {
		name = base + spellNumber(n)
	}
	e.used[name] = true
	return name
}

// identifier makes a LilyPond variable name: letters only, which is all a
// variable may be made of.
func identifier(s string) string {
	var b strings.Builder
	up := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			if up {
				b.WriteString(strings.ToUpper(string(r)))
				up = false
			} else {
				b.WriteRune(r)
			}
		default:
			up = b.Len() > 0
		}
	}
	out := b.String()
	if out == "" {
		return ""
	}
	return strings.ToLower(out[:1]) + out[1:]
}

// spellNumber writes a number in letters. A LilyPond variable is made of
// letters and nothing else, so "verse 1" cannot be called verse1.
func spellNumber(n int) string {
	names := [...]string{"Zero", "One", "Two", "Three", "Four", "Five",
		"Six", "Seven", "Eight", "Nine", "Ten"}
	if n >= 0 && n < len(names) {
		return names[n]
	}
	var b strings.Builder
	for _, r := range strconv.Itoa(n) {
		b.WriteString(names[r-'0'])
	}
	return b.String()
}

// shortName is the name in the margin of every system after the first.
//
// Counted in letters, not in bytes. "Flöte" cut after three bytes is "Fl"
// and half of an o-umlaut, which is not text at all: LilyPond stopped on
// it with "input locale conversion error" and the file would not typeset.
// Any name with an accent in it does that, which is most of them outside
// English.
func shortName(s string) string {
	r := []rune(s)
	if len(r) <= 4 {
		return s
	}
	f := strings.Fields(s)
	if len(f) > 1 {
		first := []rune(f[0])
		second := []rune(f[1])
		return strings.ToUpper(string(first[:1])) + strings.ToLower(string(second[:1]))
	}
	return string(r[:3]) + "."
}

func lastBarline(p *model.Part) model.BarlineStyle {
	if len(p.Measures) == 0 {
		return model.BarFinal
	}
	b := p.Measures[len(p.Measures)-1].RightBarline
	if b == model.BarSingle {
		return model.BarFinal
	}
	return b
}

// carriesTuplet says the next note belongs to the group that is open: the
// same ratio, whatever its own brackets say.
func carriesTuplet(el model.Element, t *model.Tuplet) bool {
	m := marksOf(el)
	return m != nil && m.Tuplet != nil &&
		m.Tuplet.Actual == t.Actual && m.Tuplet.Normal == t.Normal &&
		!m.Tuplet.Start
}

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

func quote(s string) string { return `"` + escape(s) + `"` }

func escape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

func (e *writer) line(format string, args ...any) {
	fmt.Fprintf(&e.b, format, args...)
	e.b.WriteByte('\n')
}

func (e *writer) blank() { e.b.WriteByte('\n') }
