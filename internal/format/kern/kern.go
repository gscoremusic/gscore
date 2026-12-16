/*
 * kern.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Humdrum **kern files (.krn), read into a score.
 *
 * Humdrum is how music is kept for study: the KernScores library holds
 * thousands of pieces in it, Bach's chorales and Beethoven's sonatas among
 * them, and the Humdrum tools count and search them. A file is text, read
 * down the page: each column a spine, one staff of music, and each line a
 * moment, where every spine says what happens in it then — a note, a rest,
 * or a dot for nothing new. The spines that are **kern are music; a
 * **dynam spine beside them holds the dynamics and the hairpins.
 *
 * A spine divides in two where its staff has two voices (*^) and the two
 * join again where it has one (*v), so how many columns a staff has goes
 * up and down through a piece. Lines starting * say what changes — a clef,
 * a key, a meter, the pedal — and lines starting = are barlines. Lines
 * starting ! are comments: !!! ones say who wrote what, and the layout
 * comments say where words are written.
 *
 * What a file has that is not read is counted and said.
 */

package kern

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
)

func init() {
	format.RegisterImporter(importer{})
}

type importer struct{}

func (importer) Name() string         { return "Humdrum" }
func (importer) Extensions() []string { return []string{".krn"} }

func (importer) Import(r io.Reader) (*model.Score, error) { return Import(r) }

// Partial is a score read with things in the file left out, and which.
type Partial struct {
	Notes []string
}

func (p *Partial) Error() string {
	if len(p.Notes) == 1 {
		return "kern: " + p.Notes[0]
	}
	return fmt.Sprintf("kern: %d things in the file were not read", len(p.Notes))
}

func (p *Partial) Partial()          {}
func (p *Partial) Details() []string { return p.Notes }

// column is one spine as it stands at a line.
type column struct {
	kind  string // "kern", "dynam", or another kind, which is not read
	track int    // the spine it divided from, counted from 1
	// What the note sounding in it still has to run, and whether one is.
	left   model.Duration
	active bool
	// Words a layout comment put on the next event of the spine.
	words []model.TextMark
	// Tuplets drawn without their figure, after *Xtuplet.
	plainTuplets bool
}

// event is one note, rest or chord of a staff.
type event struct {
	at     model.Duration
	voice  int
	tok    *token
	words  []model.TextMark
	plain  bool // its tuplet is not to be numbered
	placed model.Element
}

// change is something said at a moment in a staff: a clef, a key, a meter.
type change struct {
	at    model.Duration
	clef  *model.Clef
	key   *model.KeySignature
	time  *model.TimeSignature
	pedal int // 1 down, -1 up
	// octave opens an octave line, so many octaves up or (negative) down,
	// and closes one at nought — with octaveEnd set.
	octave    int
	octaveEnd bool
}

// staffOf is one **kern spine, which is one staff.
type staffOf struct {
	track   int
	number  int // from *staffN, nought where the file does not say
	piano   bool
	events  []*event
	changes []change
}

// mark is something written in a **dynam spine.
type mark struct {
	at     model.Duration
	staves []int
	text   string
	words  []model.TextMark
}

// barAt is a barline and when it falls.
type barAt struct {
	at  model.Duration
	tok string
}

// tempoAt is a change of speed, or of the words that say it.
type tempoAt struct {
	at   model.Duration
	bpm  int
	text string
}

type reader struct {
	missed  map[string]int
	refs    map[string]string
	staves  map[int]*staffOf
	order   []int
	marks   []mark
	bars    []barAt
	tempos  []tempoAt
	clock   model.Duration
	started bool
	// dynStaves is, for each **dynam spine, the staves it is written for.
	dynStaves map[int][]int
}

func (r *reader) miss(what string) { r.missed[what]++ }

// Import reads a .krn file.
func Import(src io.Reader) (*model.Score, error) {
	r := &reader{missed: map[string]int{}, refs: map[string]string{}, staves: map[int]*staffOf{},
		clock: model.Duration{Num: 0, Den: 1}}
	var cols []*column
	sc := bufio.NewScanner(src)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	lines := 0
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		lines++
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "!!!"):
			r.reference(line)
			continue
		case strings.HasPrefix(line, "!!"):
			continue
		}
		toks := strings.Split(line, "\t")
		if strings.HasPrefix(line, "**") {
			if cols != nil && len(cols) > 0 {
				// A second piece in the same file: the first is what is
				// read.
				r.miss("second piece in the same file")
				break
			}
			cols = nil
			for i, t := range toks {
				kind := strings.TrimPrefix(t, "**")
				cols = append(cols, &column{kind: kind, track: i + 1})
				if kind == "kern" {
					r.staves[i+1] = &staffOf{track: i + 1}
					r.order = append(r.order, i+1)
				} else if kind != "dynam" {
					r.miss("**" + kind + " spine")
				}
			}
			continue
		}
		if cols == nil {
			continue
		}
		if len(toks) != len(cols) {
			r.miss("line whose columns do not match its spines")
			continue
		}
		switch line[0] {
		case '!':
			r.comments(cols, toks)
		case '*':
			cols = r.interpretations(cols, toks)
		case '=':
			r.bars = append(r.bars, barAt{at: r.clock, tok: toks[0]})
		default:
			r.data(cols, toks)
		}
	}
	if err := sc.Err(); err != nil && len(r.staves) == 0 {
		return nil, fmt.Errorf("kern: %w", err)
	}
	if len(r.staves) == 0 {
		return nil, fmt.Errorf("kern: this is not a Humdrum file with music in it: no **kern spine")
	}
	s := r.build()
	s.Normalise()

	var notes []string
	var keys []string
	for k := range r.missed {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if n := r.missed[k]; n == 1 {
			notes = append(notes, "one "+k+" was not read")
		} else {
			notes = append(notes, fmt.Sprintf("%s was not read, %d times", k, n))
		}
	}
	if len(notes) > 0 {
		return s, &Partial{Notes: notes}
	}
	return s, nil
}

// reference reads a !!!KEY: value record.
func (r *reader) reference(line string) {
	key, value, ok := strings.Cut(strings.TrimPrefix(line, "!!!"), ":")
	if !ok {
		return
	}
	key, value = strings.TrimSpace(key), strings.TrimSpace(value)
	// A movement's tempo said again inside it is a change of tempo there.
	if key == "OMD" && r.started {
		r.tempos = append(r.tempos, tempoAt{at: r.clock, text: value})
		return
	}
	if _, seen := r.refs[key]; !seen {
		r.refs[key] = value
	}
}

// comments reads a line of local comments: the layout ones that put words
// on the next event of their spine.
func (r *reader) comments(cols []*column, toks []string) {
	for i, t := range toks {
		if !strings.HasPrefix(t, "!LO:TX") {
			continue
		}
		if w, ok := layoutWords(t); ok {
			cols[i].words = append(cols[i].words, w)
		}
	}
}

// layoutWords reads !LO:TX:a:i:t=dolce — words, above or below, in italic
// or not.
func layoutWords(t string) (model.TextMark, bool) {
	fields := strings.Split(strings.TrimPrefix(t, "!LO:TX:"), ":")
	w := model.TextMark{Style: model.TextExpression}
	for _, f := range fields {
		switch {
		case strings.HasPrefix(f, "t="):
			w.Text = strings.ReplaceAll(strings.TrimPrefix(f, "t="), `\n`, " ")
		case f == "a":
			w.Placement = model.PlacementAbove
		case f == "b":
			w.Placement = model.PlacementBelow
		}
	}
	if w.Text == "" {
		return w, false
	}
	low := strings.ToLower(w.Text)
	switch {
	case strings.HasPrefix(low, "a tempo"), strings.HasPrefix(low, "tempo"),
		strings.HasPrefix(low, "rit"), strings.HasPrefix(low, "poco rit"),
		strings.HasPrefix(low, "rall"), strings.HasPrefix(low, "accel"):
		w.Style = model.TextTempo
	case low == "m.d." || low == "m.g." || low == "m.s." || low == "d." || low == "g." || low == "s.":
		w.Style = model.TextTechnique
	}
	return w, true
}

// interpretations reads a line of *: what changes in each spine, and how
// the spines divide, join and end.
func (r *reader) interpretations(cols []*column, toks []string) []*column {
	for i, t := range toks {
		c := cols[i]
		switch c.kind {
		case "kern":
			r.kernInterpretation(c, t)
		case "dynam":
			if n, ok := strings.CutPrefix(t, "*staff"); ok {
				for _, part := range strings.Split(n, "/") {
					if v, err := strconv.Atoi(part); err == nil {
						r.dynamStaff(c.track, v)
					}
				}
			}
		}
	}

	// The spines' shapes: divided, joined, ended.
	var out []*column
	for i := 0; i < len(toks); i++ {
		c := cols[i]
		switch toks[i] {
		case "*^":
			// The note sounding goes on in the first of the two; the
			// second begins empty.
			second := *c
			second.left, second.active, second.words = model.Duration{Num: 0, Den: 1}, false, nil
			out = append(out, c, &second)
		case "*v":
			// Every *v beside each other joins into one.
			j := i
			for j+1 < len(toks) && toks[j+1] == "*v" && cols[j+1].track == c.track {
				j++
			}
			joined := c
			for k := i; k <= j; k++ {
				if cols[k].active && !joined.active {
					joined = cols[k]
				}
			}
			out = append(out, joined)
			i = j
		case "*-":
		case "*+":
			out = append(out, c, &column{kind: c.kind, track: c.track})
			r.miss("spine added in the middle of the piece")
		case "*x":
			r.miss("exchange of spines")
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}

func (r *reader) dynamStaff(track, staff int) {
	// Remembered per dynamics spine; the first number is the staff they
	// are hung on.
	if r.dynStaves == nil {
		r.dynStaves = map[int][]int{}
	}
	r.dynStaves[track] = append(r.dynStaves[track], staff)
}

func (r *reader) kernInterpretation(c *column, t string) {
	st := r.staves[c.track]
	at := r.clock
	switch {
	case t == "*" || t == "*^" || t == "*v" || t == "*-":
	case strings.HasPrefix(t, "*staff"):
		if v, err := strconv.Atoi(strings.TrimPrefix(t, "*staff")); err == nil {
			st.number = v
		}
	case strings.HasPrefix(t, "*clef"):
		// A clef with yy after it is not drawn; the notes are still read in
		// it.
		cl, ok := clefOf(strings.TrimRight(strings.TrimPrefix(t, "*clef"), "y"))
		if !ok {
			r.miss("clef " + t)
			return
		}
		st.changes = append(st.changes, change{at: at, clef: &cl})
	case strings.HasPrefix(t, "*k["):
		k := keyOf(t)
		st.changes = append(st.changes, change{at: at, key: &k})
	case strings.HasPrefix(t, "*met("):
		sym := model.TimeNumeric
		switch t {
		case "*met(c)":
			sym = model.TimeCommon
		case "*met(c|)":
			sym = model.TimeCut
		}
		// Said with the meter it draws, which has been read already.
		for i := len(st.changes) - 1; i >= 0; i-- {
			if st.changes[i].time != nil {
				st.changes[i].time.Symbol = sym
				break
			}
		}
	case strings.HasPrefix(t, "*MM"):
		if v, err := strconv.ParseFloat(strings.TrimPrefix(t, "*MM"), 64); err == nil && v > 0 &&
			c.track == r.order[0] {
			r.tempos = append(r.tempos, tempoAt{at: at, bpm: int(v + 0.5)})
		}
	case strings.HasPrefix(t, "*M"):
		ts, ok := meterOf(strings.TrimPrefix(t, "*M"))
		if !ok {
			r.miss("meter " + t)
			return
		}
		st.changes = append(st.changes, change{at: at, time: &ts})
	case t == "*8va", t == "*15ma", t == "*8ba", t == "*15ba":
		amount := map[string]int{"*8va": 1, "*15ma": 2, "*8ba": -1, "*15ba": -2}[t]
		st.changes = append(st.changes, change{at: at, octave: amount})
	case t == "*X8va", t == "*X15ma", t == "*X8ba", t == "*X15ba":
		st.changes = append(st.changes, change{at: at, octaveEnd: true})
	case t == "*ped":
		st.changes = append(st.changes, change{at: at, pedal: 1})
	case t == "*Xped":
		st.changes = append(st.changes, change{at: at, pedal: -1})
	case t == "*Xtuplet":
		c.plainTuplets = true
	case t == "*tuplet":
		c.plainTuplets = false
	case strings.HasPrefix(t, "*I"):
		if strings.Contains(strings.ToLower(t), "piano") {
			st.piano = true
		}
	case strings.HasSuffix(t, ":") && len(t) <= 5:
		// A key, by name: lower case is minor.
		if name := strings.TrimSuffix(strings.TrimPrefix(t, "*"), ":"); name != "" && name[0] >= 'a' && name[0] <= 'g' {
			for i := len(st.changes) - 1; i >= 0; i-- {
				if st.changes[i].key != nil {
					st.changes[i].key.Mode = model.Minor
					break
				}
			}
		}
	case strings.HasPrefix(t, "*>"), strings.HasPrefix(t, "*X"), strings.HasPrefix(t, "*brackettup"),
		strings.HasPrefix(t, "*tremolo"), strings.HasPrefix(t, "*Xtremolo"), strings.HasPrefix(t, "*kcancel"),
		strings.HasPrefix(t, "*stem"), strings.HasPrefix(t, "*beamtup"),
		t == "*cue", t == "*Xcue", t == "*flip", t == "*Xflip", strings.HasPrefix(t, "*rscale"),
		t == "*LH", t == "*RH", strings.HasPrefix(t, "*Xped"):
		// Sections for playing the repeats out, and how a few things are
		// drawn: the repeats are read from the barlines, and the rest is
		// gscore's to decide.
	default:
		r.miss("interpretation " + strings.SplitN(t, "[", 2)[0])
	}
}

// data reads a line of events.
func (r *reader) data(cols []*column, toks []string) {
	r.started = true
	at := r.clock
	voices := map[int]int{}
	for i, t := range toks {
		c := cols[i]
		voice := voices[c.track]
		voices[c.track]++
		if t == "." {
			continue
		}
		switch c.kind {
		case "kern":
			tok, ok := parseToken(t, r.miss)
			if !ok {
				r.miss("event " + t)
				continue
			}
			st := r.staves[c.track]
			st.events = append(st.events, &event{at: at, voice: voice, tok: tok, words: c.words,
				plain: c.plainTuplets})
			c.words = nil
			c.left, c.active = tok.dur, true
		case "dynam":
			r.marks = append(r.marks, mark{at: at, staves: r.dynStaves[c.track], text: t, words: c.words})
			c.words = nil
		}
	}
	// The line lasts until the first of what is sounding stops.
	var step *model.Duration
	for _, c := range cols {
		if c.kind == "kern" && c.active && (step == nil || c.left.Cmp(*step) < 0) {
			d := c.left
			step = &d
		}
	}
	if step == nil {
		return
	}
	r.clock = r.clock.Add(*step).Reduced()
	for _, c := range cols {
		if c.kind == "kern" && c.active {
			c.left = c.left.Sub(*step).Reduced()
			if c.left.Num <= 0 {
				c.active = false
			}
		}
	}
}

// clefOf reads a clef: a sign, a v under it or a ^ over it for each octave
// it is moved, and the line it stands on — G2, Fv4, C1, G^^2. X is the
// percussion clef.
func clefOf(s string) (model.Clef, bool) {
	if s == "X" {
		return model.Percussion, true
	}
	if len(s) < 2 {
		return model.Treble, false
	}
	sign := strings.IndexByte("GFC", s[0])
	if sign < 0 {
		return model.Treble, false
	}
	rest := s[1:]
	octave := 0
	for len(rest) > 0 && (rest[0] == 'v' || rest[0] == '^') {
		if rest[0] == 'v' {
			octave--
		} else {
			octave++
		}
		rest = rest[1:]
	}
	line, err := strconv.Atoi(rest)
	if err != nil || line < 1 || line > 5 || octave < -2 || octave > 2 {
		return model.Treble, false
	}
	return model.NewClef(model.ClefSign(sign), line, octave), true
}

// keyOf reads *k[f#c#]: the sharps or the flats written.
func keyOf(t string) model.KeySignature {
	inner := strings.TrimSuffix(strings.TrimPrefix(t, "*k["), "]")
	return model.KeySignature{Fifths: strings.Count(inner, "#") - strings.Count(inner, "-"), Mode: model.Major}
}

// meterOf reads 3/4.
func meterOf(s string) (model.TimeSignature, bool) {
	a, b, ok := strings.Cut(s, "/")
	beats, err1 := strconv.Atoi(a)
	unit, err2 := strconv.Atoi(b)
	if !ok || err1 != nil || err2 != nil || beats <= 0 || unit <= 0 {
		return model.TimeSignature{}, false
	}
	return model.TimeSignature{Beats: beats, BeatValue: unit, Symbol: model.TimeNumeric}, true
}
