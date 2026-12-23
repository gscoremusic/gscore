/*
 * write.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pmw

/*
 * Writing PMW.
 *
 * What is written is the music, in the input language the manual sets out:
 * a header with the headings, key and meter, then each stave in turn, one
 * bar to a line. It is held to two readers: the one in this package, which
 * has to read back the score that was written, and PMW itself, which has to
 * typeset it and sound the same notes.
 *
 * Nothing is left to PMW to guess where the score knows the answer. An
 * accidental that the score prints is written; one that it does not print
 * but that the letter alone would get wrong is written with ?, which
 * changes the pitch and draws nothing. Beams are broken where the score
 * breaks them, because PMW beams every short note in a bar together unless
 * it is told not to.
 *
 * Some of a score PMW has no way to say, and it is left out: a tie on only
 * some notes of a chord (an underscore after a chord ties every pitch the
 * next one shares), chord symbols, fingering, pedalling, octave lines,
 * and the symbols placed by hand, drawings included. How the page is laid
 * out is PMW's to decide, as it is gscore's.
 */

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/stricaud/gscore/internal/model"
)

type exporter struct{}

func (exporter) Name() string         { return "Philip's Music Writer" }
func (exporter) Extensions() []string { return []string{".pmw"} }

func (exporter) Export(w io.Writer, s *model.Score) error { return Export(w, s) }

// Export writes a score as PMW input.
func Export(w io.Writer, s *model.Score) error {
	wr := &writer{s: s}
	wr.score()
	_, err := io.WriteString(w, wr.b.String())
	return err
}

// fitsAPage is how many staves PMW's default page holds at its own size.
const fitsAPage = 16

type writer struct {
	b strings.Builder
	s *model.Score
	// heard is how long each bar lasts by what its staves hold, leaving
	// out a stave that only rests through it.
	heard []model.Duration
}

// lengths works out how long each bar is by what is in it.
func (w *writer) lengths() {
	for _, p := range w.s.Parts {
		for i, m := range p.Measures {
			for len(w.heard) <= i {
				w.heard = append(w.heard, model.Duration{Num: 0, Den: 1})
			}
			for _, v := range m.Voices {
				if v == nil || len(v.Elements) == 0 {
					continue
				}
				if _, rest := v.Elements[0].(*model.Rest); rest && len(v.Elements) == 1 {
					continue
				}
				if d := v.Duration(); d.Cmp(w.heard[i]) > 0 {
					w.heard[i] = d
				}
			}
		}
	}
}

func (w *writer) line(format string, args ...any) {
	fmt.Fprintf(&w.b, format+"\n", args...)
}

// span is a run of bars the score keeps together: the bars up to one
// that ends a section, which PMW writes as a movement of its own.
type span struct{ start, end int }

func (w *writer) movements() []span {
	if len(w.s.Parts) == 0 || len(w.s.Parts[0].Measures) == 0 {
		return nil
	}
	top := w.s.Parts[0].Measures
	var out []span
	start := 0
	for i, m := range top {
		if m.EndsSection && i+1 < len(top) {
			out = append(out, span{start, i + 1})
			start = i + 1
		}
	}
	return append(out, span{start, len(top)})
}

func (w *writer) score() {
	w.line("@ Written by gscore")
	w.lengths()
	mvs := w.movements()
	if len(mvs) == 0 {
		w.headings()
		return
	}
	for k, mv := range mvs {
		if k == 0 {
			w.headings()
			w.groups()
			if n := len(w.s.Parts); n > fitsAPage {
				// PMW stops at a system deeper than its page, which at its
				// own size is seventeen staves: more are drawn smaller.
				w.line("magnification %.2f", math.Floor(100*float64(fitsAPage)/float64(n))/100)
			}
			if t := w.s.Tempo; t.BPM > 0 {
				w.line("miditempo %d", t.BPM)
			}
		} else {
			w.line("")
			w.line("[newmovement]")
			if t := w.s.Parts[0].Measures[mv.start].SectionTitle; t != "" {
				w.line("heading %s", quote("|"+escapeHeading(t)))
			}
		}
		// The key and meter where the movement starts, as the first stave
		// has them; a stave in another key says so itself.
		top := stateAt(w.s.Parts[0], mv.start)
		w.line("key %s", keyName(spelt(top.key)))
		w.line("time %s", timeName(top.time))
		// A bar may be short, a pickup or the half bar before a repeat,
		// which PMW would otherwise stop at.
		w.line("nocheck")
		if last := w.s.Parts[0].Measures[mv.end-1]; last.RightBarline == model.BarSingle {
			w.line("unfinished")
		}
		for pi, p := range w.s.Parts {
			w.line("")
			w.stave(pi, p, mv, k == 0, top)
		}
	}
}

// headings are the title and the people, the way the reader takes them
// back: the title in the middle and the composer on the right of the
// first, and the subtitle in the middle and the poet on the left of the
// second.
func (w *writer) headings() {
	id := w.s.Identity
	if id.Title != "" || id.Composer != "" {
		w.line("heading %s", quote("|"+escapeHeading(oneLine(id.Title))+"|"+escapeHeading(oneLine(id.Composer))))
	}
	if id.Subtitle != "" || id.Lyricist != "" {
		if id.Title == "" && id.Composer == "" {
			// The reader takes the first heading as the title's.
			w.line(`heading ""`)
		}
		w.line("heading %s", quote(escapeHeading(oneLine(id.Lyricist))+"|"+escapeHeading(oneLine(id.Subtitle))))
	}
}

// groups are the brackets and braces. With none, PMW would bracket every
// stave together, so an empty bracket says there are none.
func (w *writer) groups() {
	var brackets, braces []string
	for _, g := range w.s.Groups {
		if g.First < 0 || g.Last >= len(w.s.Parts) || g.Last <= g.First {
			continue
		}
		r := fmt.Sprintf("%d-%d", g.First+1, g.Last+1)
		if g.Symbol == model.GroupBrace {
			braces = append(braces, r)
		} else {
			brackets = append(brackets, r)
		}
	}
	if len(brackets) > 0 || len(w.s.Parts) > 1 {
		w.line("%s", strings.TrimSpace("bracket "+strings.Join(brackets, ",")))
	}
	if len(braces) > 0 {
		w.line("brace %s", strings.Join(braces, ","))
	}
}

/*
 * A stave
 */

// state is what a part has in force at the start of a bar: the changes of
// the bars before it, and the ones the bar itself starts with.
type state struct {
	key  model.KeySignature
	time model.TimeSignature
	clef model.Clef
}

func stateAt(p *model.Part, i int) state {
	st := state{key: p.Key, time: p.Time, clef: p.Clef}
	for k := 0; k <= i && k < len(p.Measures); k++ {
		m := p.Measures[k]
		if m.Key != nil {
			st.key = *m.Key
		}
		if m.Time != nil {
			st.time = *m.Time
		}
		if m.Clef != nil {
			st.clef = *m.Clef
		}
		if k == i {
			break
		}
		for _, v := range m.Voices {
			if v == nil {
				continue
			}
			for _, el := range v.Elements {
				if mk := marksOf(el); mk.Clef != nil {
					st.clef = *mk.Clef
				}
			}
		}
	}
	return st
}

// staveWriter is what a stave's bars are written with.
type staveWriter struct {
	w      *writer
	top    bool // the first stave, which carries what is the score's
	octave int  // PMW's current octave: c is C in octave 3 plus this
	key    model.KeySignature
	time   model.TimeSignature
	verses []int

	barAcc   map[int]int // what has been written about each line in the bar
	heard    model.Duration
	hidden   bool   // [notes off] is in force
	slurs    []byte // the tags of the slurs open, the last begun last
	sung     map[int]bool
	heldOver map[int]bool // a verse whose syllable is carried on by =
}

func (w *writer) stave(pi int, p *model.Part, mv span, first bool, topState state) {
	ps := stateAt(p, mv.start)
	sw := &staveWriter{w: w, top: pi == 0, octave: octaveFor(ps.clef),
		key: spelt(ps.key), time: ps.time, verses: versesOf(p),
		sung: map[int]bool{}, heldOver: map[int]bool{}}

	head := fmt.Sprintf("[stave %d", pi+1)
	if p.StaffLines > 0 && p.StaffLines != 5 {
		head += fmt.Sprintf("/%d", p.StaffLines)
	}
	if first {
		if p.Name != "" {
			head += " " + quote(escapeName(p.Name))
			if p.Abbreviation != "" {
				head += " " + quote(escapeName(p.Abbreviation))
			}
		}
	}
	head += " " + clefName(ps.clef) + " " + strconv.Itoa(sw.octave)
	if ps.key != topState.key {
		head += " key " + keyName(spelt(ps.key))
	}
	if ps.time != topState.time {
		head += " time " + timeName(ps.time)
	}
	w.line("%s]", head)

	for i := mv.start; i < mv.end && i < len(p.Measures); i++ {
		var prev *model.Measure
		if i > mv.start {
			prev = p.Measures[i-1]
		}
		var next *model.Measure
		if i+1 < mv.end && i+1 < len(p.Measures) {
			next = p.Measures[i+1]
		}
		sw.heard = w.heard[i]
		text := sw.bar(p.Measures[i], prev, next, i == mv.start, i == 0)
		if next == nil && len(sw.slurs) > 0 {
			// A slur the score never ends is ended with the stave, where
			// PMW would otherwise leave it open and draw it to nothing.
			end := strings.LastIndexByte(text, ' ')
			var close []string
			for k := len(sw.slurs) - 1; k >= 0; k-- {
				close = append(close, "[endslur/="+string(sw.slurs[k])+"]")
			}
			sw.slurs = nil
			if end < 0 {
				text = strings.Join(close, " ") + " " + text
			} else {
				text = text[:end] + " " + strings.Join(close, " ") + text[end:]
			}
		}
		w.line("%s", text)
	}
	w.line("[endstave]")
}

// versesOf is the verses a part's words are in, in order.
func versesOf(p *model.Part) []int {
	seen := map[int]bool{}
	for _, m := range p.Measures {
		if len(m.Voices) == 0 || m.Voices[0] == nil {
			continue
		}
		for _, el := range m.Voices[0].Elements {
			for _, l := range marksOf(el).Lyrics {
				seen[l.Verse] = true
			}
		}
	}
	var out []int
	for v := range seen {
		out = append(out, v)
	}
	sort.Ints(out)
	return out
}

// bar writes one bar: what changes at its start, its voices, and its bar
// line.
func (sw *staveWriter) bar(m, prev, next *model.Measure, first, opening bool) string {
	var b strings.Builder
	sw.barAcc = map[int]int{}
	put := func(s string) {
		if s == "" {
			return
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(s)
	}

	if prev != nil && (prev.RightBarline == model.BarRepeatStart || prev.RightBarline == model.BarRepeatBoth) {
		put("(:")
	}
	if m.Clef != nil && !first {
		put("[" + clefName(*m.Clef) + " " + strconv.Itoa(sw.octave) + "]")
	}
	if m.Key != nil {
		sw.key = spelt(*m.Key)
		if !first {
			put("[key " + keyName(sw.key) + "]")
		}
	}
	if m.Time != nil {
		sw.time = *m.Time
		if !first {
			put("[time " + timeName(*m.Time) + "]")
		}
	}
	if m.SystemBreak && !first {
		put("[newline]")
	}
	if sw.top {
		if m.Marker != "" {
			put("[" + quote(escapeText(m.Marker)) + "]")
		}
		if e := m.Ending; e != nil && e.Start && len(e.Numbers) > 0 {
			put("[" + ordinalOf(e.Numbers[0]) + "]")
		} else if e == nil && prev != nil && prev.Ending != nil && prev.Ending.Stop {
			put("[all]")
		}
		if t := m.Tempo; t != nil {
			put(tempoText(*t))
		} else if opening && sw.w.s.Tempo.BPM > 0 && !sw.w.s.Tempo.Silent {
			put(tempoText(sw.w.s.Tempo))
		}
	}
	if m.Repeat == 1 && barIsEmpty(m) {
		put("T!")
		put(barlineText(m.RightBarline, next == nil))
		return b.String()
	}

	var voices []*model.Voice
	for _, v := range m.Voices {
		if v != nil && len(v.Elements) > 0 {
			voices = append(voices, v)
		}
	}
	// A tie at the end of the bar goes to the next note PMW reads, which is
	// the first of the next bar's first voice. Only the voice that is
	// written last here, and goes on as that one, may have one.
	var continued *model.Voice
	if next != nil && len(next.Voices) > 0 && next.Voices[0] != nil && len(next.Voices[0].Elements) > 0 {
		for vi, v := range m.Voices {
			if vi == 0 && v != nil {
				continued = v
			}
		}
	}
	if len(voices) == 0 || len(m.Voices) == 0 || m.Voices[0] == nil || len(m.Voices[0].Elements) == 0 {
		// The words are sung to the first voice: one that is empty here
		// still comes first, as a bar of rest.
		if len(voices) == 0 {
			put("R!")
		} else {
			put("Q!")
			for vi, v := range voices {
				put("[reset]")
				sw.barAcc = map[int]int{}
				put(sw.voice(v, vi+1 == len(voices) && v == continued))
			}
		}
	} else {
		put(sw.underlay(m.Voices[0]))
		for vi, v := range voices {
			if vi > 0 {
				put("[reset]")
				sw.barAcc = map[int]int{}
			}
			put(sw.voice(v, vi+1 == len(voices) && v == continued))
		}
	}
	if sw.hidden {
		// What is hidden stays in the bar it is hidden in.
		put("[notes on]")
		sw.hidden = false
	}
	if m.RightBarline == model.BarRepeatEnd || m.RightBarline == model.BarRepeatBoth {
		put(":)")
	}
	put(barlineText(m.RightBarline, next == nil))
	return b.String()
}

func barIsEmpty(m *model.Measure) bool {
	for _, v := range m.Voices {
		if v == nil {
			continue
		}
		for _, el := range v.Elements {
			switch el.(type) {
			case *model.Note, *model.Chord:
				return false
			}
		}
	}
	return true
}

// barlineText is a bar line. The last bar of a movement is ended with a
// final bar line by PMW unless the header says the piece is unfinished,
// which it does when the score ends on a plain one.
func barlineText(s model.BarlineStyle, last bool) string {
	switch s {
	case model.BarDouble, model.BarHeavyLight:
		return "||"
	case model.BarFinal:
		return "|||"
	case model.BarNone:
		return "|?"
	}
	return "|"
}

/*
 * The words
 */

// underlay writes each verse's syllables for the bar, as one string a
// verse, a syllable or a continuation for every note it has. PMW gives a
// syllable to each note in turn, rests and grace notes left out, so the
// strings say something for every note: = where a syllable is held over,
// # where a verse has nothing.
func (sw *staveWriter) underlay(v *model.Voice) string {
	if len(sw.verses) == 0 {
		return ""
	}
	var sung []model.Element
	for _, el := range v.Elements {
		switch el.(type) {
		case *model.Note, *model.Chord:
			sung = append(sung, el)
		}
	}
	// Up to the last verse that has a syllable in this bar: a verse left out
	// would let the next one's string take its place.
	last := -1
	for k, verse := range sw.verses {
		for _, el := range sung {
			if lyricOf(el, verse) != nil {
				last = k
			}
		}
	}
	var out []string
	for k := 0; k <= last; k++ {
		verse := sw.verses[k]
		var toks []string
		for _, el := range sung {
			l := lyricOf(el, verse)
			if l == nil {
				if sw.heldOver[verse] {
					toks = append(toks, "=")
				} else {
					toks = append(toks, "#")
				}
				continue
			}
			t := escapeSyllable(l.Text)
			if t == "" {
				t = "#"
			}
			hyphen := l.NeedsHyphen()
			if hyphen {
				t += "-"
			}
			toks = append(toks, t)
			sw.heldOver[verse] = hyphen || l.Extend
		}
		out = append(out, quote(strings.Join(toks, " "))+"/ul")
	}
	return strings.Join(out, " ")
}

func lyricOf(el model.Element, verse int) *model.Lyric {
	m := marksOf(el)
	for i := range m.Lyrics {
		if m.Lyrics[i].Verse == verse && strings.TrimSpace(m.Lyrics[i].Text) != "" {
			return &m.Lyrics[i]
		}
	}
	return nil
}

/*
 * A voice
 */

// voice writes a voice's elements. tieOut says whether its last element
// may be tied on into the next bar.
func (sw *staveWriter) voice(v *model.Voice, tieOut bool) string {
	if len(v.Elements) == 1 {
		if r, ok := v.Elements[0].(*model.Rest); ok && r.Dur.Reduced() == barLength(sw.time) && r.Marks.Tuplet == nil {
			if h := sw.heard; !h.IsZero() && h.Cmp(r.Dur) < 0 {
				// A short bar, where every other stave has less: PMW will
				// not have a rest for the whole bar beside it, so the rest
				// is as long as the bar is.
				c := *r
				c.Dur = h
				return sw.restText(&c)
			}
			// A rest for the whole bar, centred as one.
			letter := "R!"
			if r.Hidden {
				letter = "Q!"
			}
			if o := restOptions(&r.Marks); o != "" {
				letter += `\` + o + `\`
			}
			return letter
		}
	}
	var b strings.Builder
	var tiedFrom []*model.Note
	pos := model.Duration{Num: 0, Den: 1}
	starts := make([]model.Duration, len(v.Elements))
	for i, el := range v.Elements {
		starts[i] = pos
		pos = pos.Add(el.Duration())
	}
	open := 0
	explicit := false
	for _, el := range v.Elements {
		if marksOf(el).Beam != model.BeamAuto {
			explicit = true
		}
	}
	for i, el := range v.Elements {
		switch el.(type) {
		case *model.Note, *model.Chord, *model.Rest:
		default:
			continue
		}
		lastInVoice := i == len(v.Elements)-1
		brk := i+1 < len(v.Elements) && sw.breakBeam(el, v.Elements[i+1], starts[i], starts[i+1], explicit)
		chain := tupletChain(marksOf(el).Tuplet)
		var opens, closes []string
		// Groups are opened and closed so that they balance in the voice,
		// whatever the score says of their ends: one it leaves open is
		// closed, and one that starts in another voice is opened here.
		for ; open > len(chain); open-- {
			closes = append(closes, "}")
		}
		if len(closes) > 0 {
			b.WriteString(" " + strings.Join(closes, ""))
			closes = nil
		}
		for k := open; k < len(chain); k++ {
			opens = append(opens, tupletOpen(chain[k]))
		}
		open = len(chain)
		for k := len(chain) - 1; k >= 0 && chain[k].Stop; k-- {
			closes = append(closes, "}")
			open--
		}
		text, tied := sw.element(el, tiedFrom, lastInVoice && !tieOut, brk,
			strings.Join(opens, " "), strings.Join(closes, ""))
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(text)
		tiedFrom = tied
	}
	// A group the score leaves open is closed with the voice: PMW will not
	// go back to the start of the bar from inside one.
	for ; open > 0; open-- {
		b.WriteString(" }")
	}
	return b.String()
}

func barLength(t model.TimeSignature) model.Duration {
	if t.Beats <= 0 || t.BeatValue <= 0 {
		return model.Duration{Num: 1, Den: 1}
	}
	return model.Duration{Num: t.Beats, Den: t.BeatValue}.Reduced()
}

// short says whether an element is one PMW would beam.
func short(el model.Element) bool {
	d := written(el)
	return !d.IsZero() && d.Cmp(model.Duration{Num: 1, Den: 4}) < 0
}

// breakBeam says whether a beam is broken between two elements: where the
// score breaks it, or, where the score leaves the beams to be worked out,
// at the beat and at a rest.
func (sw *staveWriter) breakBeam(a, b model.Element, at, bt model.Duration, explicit bool) bool {
	if !short(a) || !short(b) {
		return false
	}
	ma, mb := marksOf(a), marksOf(b)
	if explicit {
		switch {
		case ma.Beam == model.BeamStop, ma.Beam == model.BeamNone,
			mb.Beam == model.BeamStart, mb.Beam == model.BeamNone:
			return true
		case ma.Beam == model.BeamAuto || mb.Beam == model.BeamAuto:
		default:
			return false
		}
	}
	_, ra := a.(*model.Rest)
	_, rb := b.(*model.Rest)
	if ra || rb {
		return true
	}
	if ma.Tuplet != nil && mb.Tuplet != nil && !ma.Tuplet.Stop {
		return false
	}
	if sw.time.Beats <= 0 || sw.time.BeatValue <= 0 {
		return false
	}
	return sw.time.BeatAt(at) != sw.time.BeatAt(bt)
}

// written is the length an element shows, which in a tuplet is not the
// length it sounds.
func written(el model.Element) model.Duration {
	d := el.Duration()
	for _, t := range tupletChain(marksOf(el).Tuplet) {
		g, _ := groupOf(t)
		d = d.Scale(g.a, g.normal)
	}
	return d.Reduced()
}

// element writes one note, chord or rest with what goes before and after
// it. It returns the notes a tie leaves it to, for the next element's
// accidentals. A tie out of a voice that another voice follows in the
// bar is not written: PMW would take it to the other voice's first note.
//
// A beam broken after it is written straight after the note, and its tie,
// which is the only place PMW takes one.
func (sw *staveWriter) element(el model.Element, tiedFrom []*model.Note, noTieOut, beamBreak bool, opens, closes string) (string, []*model.Note) {
	m := marksOf(el)
	var b strings.Builder
	put := func(s string) {
		if s == "" {
			return
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(s)
	}

	if m.Clef != nil {
		put("[" + clefName(*m.Clef) + " " + strconv.Itoa(sw.octave) + "]")
	}
	_, isRest := el.(*model.Rest)
	if !isRest && m.Hidden != sw.hidden {
		if m.Hidden {
			put("[notes off]")
		} else {
			put("[notes on]")
		}
		sw.hidden = m.Hidden
	}
	for _, t := range m.Texts {
		if s := textString(t); s != "" {
			put(s)
		}
	}
	if m.Dynamic != model.DynamicNone {
		put(quote(`\bi\`+m.Dynamic.String()) + "/b")
	}
	if h := m.Hairpin; h != nil && h.Start {
		put(hairpinSign(h.Kind))
	}
	// Each slur is tagged, so that the one a note ends is not the one it
	// starts: [endslur] alone ends the slur begun last, which on a note
	// where one slur ends and the next begins is the new one.
	var opened []byte
	for k := 0; k < m.SlurStart; k++ {
		tag := sw.slurTag(opened)
		opened = append(opened, tag)
		put("[slur/=" + string(tag) + "]")
	}
	put(opens)
	if g := m.Grace; g != nil && len(g.Notes) > 0 {
		// A tie is taken up by the grace note after it, not the note.
		tiedFrom = nil
		for _, n := range g.Notes {
			d := n.Dur
			if d.IsZero() {
				d = model.Duration{Num: 1, Den: 8}
			}
			opt := "g"
			if g.Slashed {
				opt = "g/"
			}
			put(sw.noteText(n, d, nil, opt))
		}
	}

	var body string
	var out []*model.Note
	tieOut := false
	switch e := el.(type) {
	case *model.Note:
		body = sw.notesText([]*model.Note{e}, written(el), tiedFrom, m)
		if e.TieStart {
			tieOut = true
		}
		out = []*model.Note{e}
	case *model.Chord:
		body = sw.notesText(distinct(e.Notes), written(el), tiedFrom, m)
		if e.TieStart {
			tieOut = true
		}
		for _, n := range e.Notes {
			if n.TieStart {
				tieOut = true
			}
		}
		out = e.Notes
	case *model.Rest:
		body = sw.restText(e)
	}
	if tieOut && !noTieOut {
		body += "_"
		if m.Glissando != nil && m.Glissando.Start {
			body += "/g"
		}
	} else {
		out = nil
		if m.Glissando != nil && m.Glissando.Start && !noTieOut && !isRest {
			body += "_/g"
		}
	}
	if beamBreak {
		body += ";"
	}
	put(body)
	put(closes)
	for k := 0; k < m.SlurStop && len(sw.slurs) > 0; k++ {
		// Only a slur this stave has opened before: PMW will not end
		// another, nor one on the note it starts on.
		tag := sw.slurs[len(sw.slurs)-1]
		sw.slurs = sw.slurs[:len(sw.slurs)-1]
		put("[endslur/=" + string(tag) + "]")
	}
	sw.slurs = append(sw.slurs, opened...)
	if h := m.Hairpin; h != nil && h.Stop {
		put(hairpinSign(h.Kind))
	}
	switch m.Break {
	case model.BreathComma:
		put("[comma]")
	case model.BreathTick:
		put("[tick]")
	case model.Caesura, model.CaesuraCurved:
		put("//")
	}
	return b.String(), out
}

// slurTag is a tag no open slur has.
func (sw *staveWriter) slurTag(also []byte) byte {
	const tags = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	in := string(sw.slurs) + string(also)
	for i := 0; i < len(tags); i++ {
		if strings.IndexByte(in, tags[i]) < 0 {
			return tags[i]
		}
	}
	return 'Z'
}

func hairpinSign(k model.HairpinKind) string {
	if k == model.Diminuendo {
		return ">"
	}
	return "<"
}

// tupletChain is a tuplet and the ones it is inside, outermost first: the
// ones PMW can write. A group its rules cannot make — two notes in the time
// of one, which is how MusicXML writes a tremolo between two notes — is
// left out, and its notes are written at the lengths they sound.
func tupletChain(t *model.Tuplet) []*model.Tuplet {
	var out []*model.Tuplet
	for ; t != nil; t = t.Outer {
		if _, ok := groupOf(t); ok {
			out = append([]*model.Tuplet{t}, out...)
		}
	}
	return out
}

// group is a tuplet as {s/a} writes it: the rules scale its notes by
// normal/a, so they are written at what they sound times a/normal.
type group struct{ s, a, normal int }

// groupOf is how a group of a notes in the time of n is written. The
// manual's rules scale the notes by s/a where a is less than 2s, by 2s/a
// up to 4s, and by 4s/a beyond. Where none of them gives n/a exactly, the
// notes are written a value shorter, and shorter again, until the first
// does: which is what the manual, after Gardner Read, says a group of more
// than twice as many notes is written in. Where that leaves the notes as
// long as they sound — two in the time of one, which is how MusicXML
// writes a tremolo between two notes — there is no group to write.
func groupOf(t *model.Tuplet) (group, bool) {
	a, n := t.Actual, t.Normal
	switch {
	case a <= 0 || n <= 0:
		return group{}, false
	case a < 2*n:
		return group{s: n, a: a, normal: n}, true
	case n%4 == 0:
		return group{s: n / 4, a: a, normal: n}, true
	}
	s := n
	for a >= 2*s {
		s *= 2
	}
	if s == a {
		return group{}, false
	}
	return group{s: s, a: a, normal: s}, true
}

// tupletOpen writes the opening of an irregular group: {s/n, where n
// notes take the time the manual's rules give from s. Where those rules
// give the same group with s left out, it is left out.
func tupletOpen(t *model.Tuplet) string {
	g, _ := groupOf(t)
	a, s := g.a, g.s
	def := 2
	if a&(a-1) == 0 {
		def = 3
	}
	var out string
	switch {
	case s == def && a == 3:
		out = "{"
	case s == def:
		out = "{" + strconv.Itoa(a)
	default:
		out = "{" + strconv.Itoa(s) + "/" + strconv.Itoa(a)
	}
	if t.Hidden {
		out += "/x"
	}
	return out
}

/*
 * Notes
 */

// notesText writes a note or a chord: its notes, its length on each, and
// its marks on the first.
func (sw *staveWriter) notesText(notes []*model.Note, d model.Duration, tiedFrom []*model.Note, m *model.Marks) string {
	opts := optionsOf(m)
	pieces := splitLength(d)
	var b strings.Builder
	for k, piece := range pieces {
		if k > 0 {
			// A length no single note spells, written as notes tied.
			b.WriteString("_ ")
			tiedFrom = notes
		}
		if len(notes) > 1 {
			b.WriteByte('(')
		}
		for i, n := range notes {
			o := ""
			if i == 0 && k == 0 {
				o = opts
			}
			o = joinOpts(o, noteOptions(n))
			if k > 0 && n.Accidental != model.NoAccidental {
				// The tied half shows no accidental of its own.
				c := *n
				c.Accidental = model.NoAccidental
				n = &c
			}
			b.WriteString(sw.noteText(n, piece, tiedFrom, o))
		}
		if len(notes) > 1 {
			b.WriteByte(')')
		}
	}
	return b.String()
}

// distinct is a chord's notes with each pitch once. PMW will not set two
// noteheads of one pitch in a chord, and they sound as one.
func distinct(notes []*model.Note) []*model.Note {
	var out []*model.Note
	seen := map[model.Pitch]bool{}
	for _, n := range notes {
		if !seen[n.Pitch] {
			seen[n.Pitch] = true
			out = append(out, n)
		}
	}
	return out
}

func joinOpts(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + " " + b
}

// noteText writes one notehead: the accidental, the letter, the octave,
// the length, and the options.
func (sw *staveWriter) noteText(n *model.Note, d model.Duration, tiedFrom []*model.Note, opts string) string {
	var b strings.Builder
	b.WriteString(sw.accidentalText(n, tiedFrom))
	v, dots := spell(d)
	letter := strings.ToLower(n.Pitch.Step.String())
	if v <= model.Half {
		letter = strings.ToUpper(letter)
	}
	b.WriteString(letter)
	diff := n.Pitch.Octave - (3 + sw.octave)
	switch {
	case diff > 0:
		b.WriteString(strings.Repeat("'", diff))
	case diff < 0:
		b.WriteString(strings.Repeat("`", -diff))
	}
	b.WriteString(lengthMarks(v))
	b.WriteString(strings.Repeat(".", dots))
	if opts != "" {
		b.WriteString(`\` + opts + `\`)
	}
	return b.String()
}

// lengthMarks are what follow a letter to make its length: a capital is a
// minim and a small letter a crotchet, + doubles, - halves, = quarters.
func lengthMarks(v model.NoteValue) string {
	switch v {
	case model.DoubleWhole:
		return "++"
	case model.Whole:
		return "+"
	case model.Half, model.Quarter:
		return ""
	case model.Eighth:
		return "-"
	case model.Sixteenth:
		return "="
	case model.ThirtySecond:
		return "=-"
	case model.SixtyFourth:
		return "=="
	}
	return "==-"
}

// writable is how a length is written as one note, where PMW can: it has
// no dotted breve.
func writable(d model.Duration) (model.NoteValue, int, bool) {
	v, dots, ok := d.Written()
	if ok && (v == model.DoubleWhole && dots > 0 || v > model.SixtyFourth) {
		return 0, 0, false
	}
	return v, dots, ok
}

// shortest is the shortest note PMW has, the hemidemisemiquaver. A shorter
// one is written as one of those: the bar comes out a little long, where
// writing it as it is would have PMW refuse the whole file.
var shortest = model.Duration{Num: 1, Den: 64}

// spell is how a length is written as one note, when splitLength has made
// it one PMW can write or as near as it can come.
func spell(d model.Duration) (model.NoteValue, int) {
	if v, dots, ok := writable(d); ok {
		return v, dots
	}
	if d.Cmp(shortest) < 0 {
		return model.SixtyFourth, 0
	}
	return model.Quarter, 0
}

// splitLength is a length as the notes that spell it: one where one does,
// otherwise the longest that fit, one after another.
func splitLength(d model.Duration) []model.Duration {
	d = d.Reduced()
	if _, _, ok := writable(d); ok || d.Num <= 0 {
		return []model.Duration{d}
	}
	var out []model.Duration
	left := d
	for k := 0; k < 16 && left.Num > 0; k++ {
		piece := model.Duration{Num: 2, Den: 1}
		for piece.Cmp(left) > 0 && piece.Cmp(shortest) > 0 {
			piece = piece.Scale(1, 2)
		}
		if piece.Cmp(left) > 0 {
			// Less than the shortest note left over: the last note takes
			// it, or it is the one note.
			if len(out) == 0 {
				out = append(out, shortest)
			}
			break
		}
		out = append(out, piece)
		left = left.Sub(piece).Reduced()
	}
	if len(out) == 0 {
		return []model.Duration{d}
	}
	return out
}

// accidentalText is what is written in front of a note's letter.
//
// What the reader of the file will take the letter to mean is worked out
// as PMW works it out: an accidental lasts to the end of the bar on its
// own line, a tied note keeps the alteration of the note it is tied from,
// and the key signature does the rest. An accidental the score prints is
// written; one that it does not print, where that reading would be wrong,
// is written with ?, which alters the note and draws nothing.
func (sw *staveWriter) accidentalText(n *model.Note, tiedFrom []*model.Note) string {
	line := int(n.Pitch.Step) + 7*n.Pitch.Octave
	want := n.Pitch.Alter*2 + n.Quarter
	inferred, tied := 0, false
	for _, f := range tiedFrom {
		if f.Pitch.Step == n.Pitch.Step && f.Pitch.Octave == n.Pitch.Octave {
			inferred, tied = f.Pitch.Alter*2+f.Quarter, true
		}
	}
	if !tied {
		if v, ok := sw.barAcc[line]; ok {
			inferred = v
		} else {
			inferred = sw.key.AlterFor(n.Pitch.Step) * 2
		}
	}
	shown := n.Accidental != model.NoAccidental
	if !shown && want == inferred {
		return ""
	}
	sign := alterSign(n.Pitch.Alter, n.Quarter)
	sw.barAcc[line] = want
	if !shown {
		return sign + "?"
	}
	if n.Parens {
		return sign + ")"
	}
	return sign
}

func alterSign(alter, quarter int) string {
	switch {
	case alter >= 2:
		return "##"
	case alter <= -2:
		return "$$"
	case alter == 1:
		return "#"
	case alter == -1:
		return "$"
	case quarter > 0:
		return "#-"
	case quarter < 0:
		return "$-"
	}
	return "%"
}

// restText writes a rest: q where it is not to be seen, and a bar's rest
// as one that fills the bar.
func (sw *staveWriter) restText(r *model.Rest) string {
	letter := "r"
	if r.Hidden {
		letter = "q"
	}
	d := written(r)
	opts := restOptions(&r.Marks)
	if o := opts; o != "" {
		opts = `\` + o + `\`
	}
	var parts []string
	for k, piece := range splitLength(d) {
		v, dots := spell(piece)
		l := letter
		if v <= model.Half {
			l = strings.ToUpper(l)
		}
		s := l + lengthMarks(v) + strings.Repeat(".", dots)
		if k == 0 {
			s += opts
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}

/*
 * Options
 */

// articulationCodes are the note options for the marks, the inverse of
// what the reader takes them as.
var articulationCodes = map[model.Articulation]string{
	model.Staccato:      ".",
	model.Staccatissimo: "..",
	model.Tenuto:        "-",
	model.Accent:        ">",
	model.Stress:        "'",
	model.Unstress:      "a8",
	model.Marcato:       "V",
	model.DownBow:       "d",
	model.UpBow:         "u",
	model.ShortTrill:    "~",
	model.Mordent:       "~|",
	model.Turn:          "t",
	model.TurnInverted:  "rt",
}

// optionsOf is the options of a note, chord or rest, separated by spaces
// as the manual allows.
func optionsOf(m *model.Marks) string {
	var opts []string
	seen := map[string]bool{}
	for i, a := range m.Articulations {
		if a == model.Fermata {
			if i < len(m.ArticulationPlace) && m.ArticulationPlace[i] == model.PlacementBelow {
				opts = append(opts, "f!")
			} else {
				opts = append(opts, "f")
			}
			continue
		}
		c, ok := articulationCodes[a]
		if !ok || seen[c] {
			continue
		}
		if (a == model.Staccato && seen[".."]) || (a == model.Staccatissimo && seen["."]) {
			// PMW takes one or the other.
			continue
		}
		seen[c] = true
		opts = append(opts, c)
	}
	if t := m.Trill; t != nil && t.Start {
		switch t.Accidental {
		case model.Sharp:
			opts = append(opts, "tr#")
		case model.Flat:
			opts = append(opts, "tr$")
		case model.Natural:
			opts = append(opts, "tr%")
		default:
			opts = append(opts, "tr")
		}
	}
	if t := m.Tremolo; t != nil && !t.Start && !t.Stop && t.Strokes >= 1 && t.Strokes <= 3 {
		opts = append(opts, strings.Repeat("/", t.Strokes))
	}
	if a := m.Arpeggio; a != nil {
		if a.Down {
			opts = append(opts, "ard")
		} else {
			opts = append(opts, "ar")
		}
	}
	switch m.Stem {
	case model.StemUp:
		opts = append(opts, "su")
	case model.StemDown:
		opts = append(opts, "sd")
	}
	if m.Small {
		opts = append(opts, "sm")
	}
	if m.Stemless {
		opts = append(opts, "no")
	}
	return strings.Join(opts, " ")
}

// restOptions are the options a rest may have, which are its pauses: PMW
// takes no accent or stem on one.
func restOptions(m *model.Marks) string {
	for i, a := range m.Articulations {
		if a == model.Fermata {
			if i < len(m.ArticulationPlace) && m.ArticulationPlace[i] == model.PlacementBelow {
				return "f!"
			}
			return "f"
		}
	}
	return ""
}

// noteOptions are the options that belong to one notehead of a chord.
func noteOptions(n *model.Note) string {
	var opts []string
	switch n.Head {
	case model.HeadCircled:
		opts = append(opts, "nc")
	case model.HeadDiamond:
		opts = append(opts, "nh")
	case model.HeadX:
		opts = append(opts, "nx")
	}
	if n.Bracketed {
		opts = append(opts, ")")
	}
	return strings.Join(opts, " ")
}

/*
 * Words among the notes
 */

// textString writes words over or under the stave. PMW's words are in
// italic unless they say otherwise.
func textString(t model.TextMark) string {
	text := escapeText(oneLine(t.Text))
	if text == "" {
		return ""
	}
	switch {
	case t.Bold && t.Italic:
		text = `\bi\` + text
	case t.Bold:
		text = `\bf\` + text
	case !t.Italic:
		text = `\rm\` + text
	}
	where := "/b"
	if t.Placement == model.PlacementAbove {
		where = "/a"
	}
	return quote(text) + where
}

// tempoText is a tempo mark, as bold words over the stave.
func tempoText(t model.Tempo) string {
	var parts []string
	if t.Text != "" {
		parts = append(parts, escapeText(oneLine(t.Text)))
	}
	if t.BPM > 0 && !t.Silent {
		unit := map[model.Duration]string{
			{Num: 1, Den: 2}: `\*m\`, {Num: 1, Den: 4}: `\*c\`, {Num: 1, Den: 8}: `\*Q\`,
			{Num: 3, Den: 4}: `\*m.\`, {Num: 3, Den: 8}: `\*c.\`, {Num: 3, Den: 16}: `\*Q.\`,
		}[t.Unit.Reduced()]
		if unit == "" {
			unit = `\*c\`
		}
		parts = append(parts, unit+" = "+strconv.Itoa(t.BPM))
	}
	if len(parts) == 0 {
		return ""
	}
	return quote(`\bf\`+strings.Join(parts, " ")) + "/a"
}

/*
 * The small pieces
 */

func quote(s string) string { return `"` + s + `"` }

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// escapeText writes characters that would mean something else in a string
// as their numbers. The typographic quotes are what PMW makes of ' and `,
// so they are written as those.
func escapeText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '’':
			b.WriteByte('\'')
		case '‘':
			b.WriteByte('`')
		case '&':
			// A macro's name starts with one; two are the character.
			b.WriteString("&&")
		case '"', '\\', '\'', '`':
			fmt.Fprintf(&b, `\x%x\`, r)
		default:
			if r < 0x20 || r == utf8.RuneError {
				continue
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// escapeHeading also writes the vertical bar, which divides a heading.
func escapeHeading(s string) string {
	return strings.ReplaceAll(escapeText(s), "|", `\x7c\`)
}

// escapeName also writes the vertical bar, which breaks a stave's name.
func escapeName(s string) string { return escapeHeading(oneLine(s)) }

// escapeSyllable writes a syllable for underlay, where a space, a hyphen,
// an equals sign, # and ^ are how the syllables are divided and placed.
func escapeSyllable(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range escapeText(s) {
		switch r {
		case ' ':
			b.WriteByte('#')
		case '-', '=', '#', '^':
			fmt.Fprintf(&b, `\x%x\`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// spelt is a key as PMW can draw it, with no more than seven sharps or
// flats: one with more is written as the key it sounds the same as. The
// notes are written against the key written, so they keep their pitches.
func spelt(k model.KeySignature) model.KeySignature {
	for k.Fifths > 7 {
		k.Fifths -= 12
	}
	for k.Fifths < -7 {
		k.Fifths += 12
	}
	return k
}

// keyName is a key as PMW names it: the letter of the major key, or of the
// minor with m after it, and # or $ for sharp or flat.
func keyName(k model.KeySignature) string {
	names := map[int]string{
		-7: "C$", -6: "G$", -5: "D$", -4: "A$", -3: "E$", -2: "B$", -1: "F",
		0: "C", 1: "G", 2: "D", 3: "A", 4: "E", 5: "B", 6: "F#", 7: "C#",
		8: "G#", 9: "D#", 10: "A#",
	}
	if k.Mode == model.Minor {
		if n, ok := names[k.Fifths+3]; ok {
			return n + "m"
		}
	}
	if n, ok := names[k.Fifths]; ok {
		return n
	}
	return "C"
}

func timeName(t model.TimeSignature) string {
	switch t.Symbol {
	case model.TimeCommon:
		return "C"
	case model.TimeCut:
		return "A"
	}
	if t.Beats <= 0 || t.BeatValue <= 0 {
		return "4/4"
	}
	return fmt.Sprintf("%d/%d", t.Beats, t.BeatValue)
}

// clefNames are the reader's clefs the other way round, by the shortest
// name where two name the same clef.
var clefNames = func() map[model.Clef]string {
	out := map[model.Clef]string{}
	for name, c := range clefs {
		if cur, ok := out[c]; !ok || len(name) < len(cur) || len(name) == len(cur) && name < cur {
			out[c] = name
		}
	}
	return out
}()

func clefName(c model.Clef) string {
	if n, ok := clefNames[c]; ok {
		return n
	}
	if n, ok := clefNames[c.Classic()]; ok {
		return n
	}
	return "treble"
}

// octaveFor is the octave a stave is written in: the one its middle line
// is in, so that most notes need no quote marks.
func octaveFor(c model.Clef) int {
	idx := 4 - c.Offset() + 28 // the middle line's octave times 7 and its letter
	if idx < 0 {
		return 0
	}
	return idx/7 - 3
}

func ordinalOf(n int) string {
	suffix := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
	case n%10 == 1:
		suffix = "st"
	case n%10 == 2:
		suffix = "nd"
	case n%10 == 3:
		suffix = "rd"
	}
	return strconv.Itoa(n) + suffix
}
