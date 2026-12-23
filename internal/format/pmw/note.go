/*
 * note.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pmw

import (
	"strings"

	"github.com/stricaud/gscore/internal/model"
)

// noteSpec is one note or rest as written, before it is placed.
type noteSpec struct {
	letter     byte // the letter as written: a pitch, a rest, x or p
	acc        model.Accidental
	quarter    int
	hasAcc     bool
	accHidden  bool // #?: it changes the pitch but is not shown
	accOver    bool // #o, #u: shown over or under, for this note only
	accParens  bool
	ups, downs int
	length     model.Duration // written, before halving and tuplets
	bare       bool           // a lone lower-case letter, in a chord
	fill       bool           // !: the whole bar
	copies     int            // x3
	opts       string
}

var accidentals = []struct {
	text    string
	acc     model.Accidental
	alter   int
	quarter int
}{
	{"##", model.DoubleSharp, 2, 0},
	{"$$", model.DoubleFlat, -2, 0},
	{"#-", model.QuarterSharp, 0, 1},
	{"$-", model.QuarterFlat, 0, -1},
	{"#", model.Sharp, 1, 0},
	{"$", model.Flat, -1, 0},
	{"%", model.Natural, 0, 0},
}

func alterOf(a model.Accidental) (int, int) {
	for _, x := range accidentals {
		if x.acc == a {
			return x.alter, x.quarter
		}
	}
	return 0, 0
}

// noteSpec reads one note, rest, or copy.
func (r *reader) noteSpec() (noteSpec, bool) {
	var n noteSpec
	for _, a := range accidentals {
		if strings.HasPrefix(r.s[r.i:], a.text) {
			n.acc, n.quarter, n.hasAcc = a.acc, a.quarter, true
			r.i += len(a.text)
			break
		}
	}
	if n.hasAcc {
		// What may follow an accidental: ?, o or u with a movement,
		// a transposition choice, a movement left, a bracket.
		for {
			c := r.peek()
			switch {
			case c == '?':
				n.accHidden = true
				r.i++
				continue
			case (c == 'o' || c == 'u') && r.at(1) != 0 && (isPitch(r.at(1)) || strings.IndexByte("/)]^<#$%", r.at(1)) >= 0):
				n.accOver = true
				r.i++
				r.shortOptions()
				continue
			case c == '^':
				r.i++
				for strings.IndexByte("#$%+-", r.peek()) >= 0 && r.peek() != 0 {
					r.i++
				}
				continue
			case c == '<':
				r.i++
				r.number()
				continue
			case c == ')' || c == ']':
				n.accParens = true
				r.i++
				continue
			}
			break
		}
	}
	c := r.peek()
	lower := c >= 'a' && c <= 'z'
	l := c | 0x20
	switch {
	case l >= 'a' && l <= 'g', l == 'r', l == 'q', l == 's', l == 't', l == 'p':
	case c == 'x':
	default:
		if n.hasAcc {
			r.log.add("an accidental with no note after it")
		}
		return n, false
	}
	n.letter = c
	r.i++
	if c == 'x' {
		n.copies = 1
		if v, ok := r.integer(); ok {
			n.copies = v
		}
		return n, true
	}
	for {
		switch r.peek() {
		case '\'':
			n.ups++
		case '`':
			n.downs++
		default:
			goto length
		}
		r.i++
	}
length:
	n.length = model.Duration{Num: 1, Den: 4}
	if !lower {
		n.length = model.Duration{Num: 1, Den: 2}
	}
	plain := true
	for {
		switch r.peek() {
		case '+':
			n.length = n.length.Scale(2, 1)
		case '-':
			n.length = n.length.Scale(1, 2)
		case '=':
			n.length = n.length.Scale(1, 4)
		default:
			goto rest
		}
		plain = false
		r.i++
	}
rest:
	if r.peek() == '!' {
		n.fill = true
		r.i++
	}
	// A dot moved right: >, or a distance and >.
	save := r.i
	if _, ok := r.number(); ok && r.peek() == '>' {
		r.i++
	} else {
		r.i = save
		if r.peek() == '>' && r.at(1) == '.' {
			r.i++
		}
	}
	dots := 0
	for r.peek() == '.' {
		dots++
		r.i++
	}
	if dots == 1 && r.peek() == '+' {
		// Ghent's plus: a quarter more, not a half.
		r.i++
		n.length = n.length.Add(n.length.Scale(1, 4))
		dots = 0
	}
	add := n.length
	for ; dots > 0; dots-- {
		add = add.Scale(1, 2)
		n.length = n.length.Add(add)
	}
	if r.peek() == '\\' {
		r.i++
		j := strings.IndexByte(r.s[r.i:], '\\')
		if j < 0 {
			j = len(r.s) - r.i
		}
		n.opts = r.s[r.i : r.i+j]
		r.i += j
		if r.i < len(r.s) {
			r.i++
		}
		plain = false
	}
	n.bare = lower && plain && !n.hasAcc && n.ups == 0 && n.downs == 0 && !n.fill && dots == 0 && add == n.length
	return n, true
}

func isPitch(c byte) bool {
	l := c | 0x20
	return l >= 'a' && l <= 'g'
}

// sounding is a written length with the stave's halving and the open
// irregular groups applied.
func (st *staveState) soundLen(d model.Duration) model.Duration {
	for h := st.halve; h > 0; h-- {
		d = d.Scale(1, 2)
	}
	for h := st.halve; h < 0; h++ {
		d = d.Scale(2, 1)
	}
	return st.tupletScale(d)
}

// written is the length a note shows: halved, but not in a tuplet.
func (st *staveState) written(d model.Duration) model.Duration {
	for h := st.halve; h > 0; h-- {
		d = d.Scale(1, 2)
	}
	for h := st.halve; h < 0; h++ {
		d = d.Scale(2, 1)
	}
	return d
}

// pitchOf works out a note's pitch, and keeps the bar's accidentals.
func (st *staveState) pitchOf(n noteSpec, tiedFrom *model.Note) (model.Pitch, int) {
	step, _ := model.StepFromLetter(n.letter)
	p := model.Pitch{Step: step, Octave: 3 + st.octave + n.ups - n.downs}
	line := int(step) + 7*p.Octave
	switch {
	case n.hasAcc:
		alter, quarter := alterOf(n.acc)
		p.Alter = alter
		if !n.accOver {
			st.barAcc[line] = alter*2 + quarter
		}
		return p, quarter
	case tiedFrom != nil && tiedFrom.Pitch.Step == step && tiedFrom.Pitch.Octave == p.Octave:
		p.Alter = tiedFrom.Pitch.Alter
		return p, tiedFrom.Quarter
	}
	if v, ok := st.barAcc[line]; ok {
		q := v % 2
		p.Alter = (v - q) / 2
		return p, q
	}
	if e, ok := st.extra[step]; ok {
		// A custom key's accidental that the signature drawn does not
		// show: shown on the note, once in the bar.
		p.Alter = e.alter
		st.barAcc[line] = e.alter*2 + e.quarter
		st.showAcc = e.acc
		return p, e.quarter
	}
	if !st.keyN {
		p.Alter = st.key.AlterFor(step)
	}
	return p, 0
}

// item reads a note, a rest, or a copy of the note before, and puts it in
// the stave.
func (r *reader) item(st *staveState) {
	start := r.i
	n, ok := r.noteSpec()
	if !ok {
		r.log.add("%q in a stave is not something gscore reads", string(r.s[start]))
		r.i = start + 1
		return
	}
	switch n.letter | 0x20 {
	case 'x':
		r.copyLast(st, n.copies)
		return
	case 'r', 'q', 's', 't':
		r.rest(st, n)
		return
	}
	var notes []*model.Note
	if n.letter|0x20 == 'p' {
		notes = r.pitchCopy(st)
		if notes == nil {
			return
		}
	} else {
		notes = []*model.Note{r.makeNote(st, n)}
	}
	r.place(st, notes, n)
}

// makeNote is one note of a note or chord, without its length.
func (r *reader) makeNote(st *staveState, n noteSpec) *model.Note {
	var tied *model.Note
	if st.tie != nil {
		switch f := st.tie.from.(type) {
		case *model.Note:
			tied = f
		case *model.Chord:
			step, _ := model.StepFromLetter(n.letter)
			for _, c := range f.Notes {
				if c.Pitch.Step == step && c.Pitch.Octave == 3+st.octave+n.ups-n.downs {
					tied = c
				}
			}
		}
	}
	st.showAcc = model.NoAccidental
	p, quarter := st.pitchOf(n, tied)
	note := &model.Note{Pitch: p, Quarter: quarter, Forced: true, Accidental: st.showAcc}
	if n.hasAcc && !n.accHidden {
		note.Accidental = n.acc
		note.Parens = n.accParens
	}
	return note
}

// pitchCopy is the pitches of the last note or chord, for p.
func (r *reader) pitchCopy(st *staveState) []*model.Note {
	var src []*model.Note
	switch e := st.sounding.(type) {
	case *model.Note:
		src = []*model.Note{e}
	case *model.Chord:
		src = e.Notes
	default:
		r.log.add("a p with no note before it to copy")
		return nil
	}
	out := make([]*model.Note, len(src))
	for i, s := range src {
		out[i] = &model.Note{Pitch: s.Pitch, Quarter: s.Quarter, Forced: true}
	}
	return out
}

// place gives a note or chord its length and marks and puts it in the
// stave. The options come from the first note.
func (r *reader) place(st *staveState, notes []*model.Note, n noteSpec) {
	written := st.written(n.length)
	dur := st.soundLen(n.length)
	if n.fill {
		dur = st.time.length()
		written = dur
	}
	var el model.Element
	var m *model.Marks
	if len(notes) == 1 {
		notes[0].Dur = dur
		el, m = notes[0], &notes[0].Marks
	} else {
		for _, x := range notes {
			x.Dur = dur
		}
		c := &model.Chord{Notes: notes, Dur: dur}
		el, m = c, &c.Marks
	}
	grace := r.applyOpts(st, n.opts, notes, m)
	if st.marks != "" {
		r.applyOpts(st, st.marks, notes, m)
	}
	if !st.notesOn {
		// [notes off]: there, keeping its time and its marks, but not drawn.
		m.Hidden = true
	}
	if st.cue {
		m.Small = true
	}
	if m.Stem == model.StemAuto {
		m.Stem = st.stems
	}
	if grace {
		r.graceNote(st, notes)
		return
	}
	r.tieInto(st, el, notes)
	if len(st.graces) > 0 {
		m.Grace = &model.GraceGroup{Notes: st.graces, Slashed: st.slashed}
		st.graces, st.slashed = nil, false
	}
	if st.slurs > 0 {
		m.SlurStart += st.slurs
		st.slurs = 0
	}
	r.hairpinOn(st, el)
	r.underlayOn(st, m)
	r.add(st, el, n.length)
	r.beamOn(st, el, written)
}

// graceNote keeps a grace note for the next note.
func (r *reader) graceNote(st *staveState, notes []*model.Note) {
	if len(notes) > 1 {
		r.log.add("a chord of grace notes is read as its first note")
	}
	g := notes[0]
	if st.tie != nil {
		if f, ok := st.tie.from.(*model.Note); ok && f.Pitch == g.Pitch {
			f.TieStart, g.TieStop = true, true
		}
		st.tie = nil
	}
	st.graces = append(st.graces, g)
}

// tieInto finishes an underscore before this note: a tie where the pitch
// is the same, a short slur where it is not.
func (r *reader) tieInto(st *staveState, el model.Element, notes []*model.Note) {
	t := st.tie
	if t == nil {
		return
	}
	st.tie = nil
	from := marksOf(t.from)
	if t.glide {
		from.Glissando = &model.Glissando{Start: true}
		marksOf(el).Glissando = &model.Glissando{Stop: true}
		if !t.slur {
			return
		}
	}
	var fromNotes []*model.Note
	switch f := t.from.(type) {
	case *model.Note:
		fromNotes = []*model.Note{f}
	case *model.Chord:
		fromNotes = f.Notes
	}
	tied := false
	for _, a := range fromNotes {
		for _, b := range notes {
			if a.Pitch == b.Pitch {
				a.TieStart, b.TieStop = true, true
				tied = true
			}
		}
	}
	if _, chord := t.from.(*model.Chord); tied || chord {
		if c, ok := t.from.(*model.Chord); ok && tied {
			c.TieStart = true
			if ch, ok := el.(*model.Chord); ok {
				ch.TieStop = true
			}
		}
		return
	}
	from.SlurStart++
	marksOf(el).SlurStop++
}

// hairpinOn puts the open hairpin's start on the first note after it.
func (r *reader) hairpinOn(st *staveState, el model.Element) {
	if st.openPin == nil {
		return
	}
	if st.hairpin != nil {
		h := *st.hairpin
		marksOf(el).Hairpin = &h
		st.hairpin = nil
	}
	st.pinLast = el
}

// beamOn gathers short notes into beams.
func (r *reader) beamOn(st *staveState, el model.Element, written model.Duration) {
	if written.Cmp(model.Duration{Num: 1, Den: 4}) >= 0 {
		r.flushBeam(st)
		return
	}
	st.beam = append(st.beam, el)
}

// rest reads a rest.
func (r *reader) rest(st *staveState, n noteSpec) {
	l := n.letter | 0x20
	dur := st.soundLen(n.length)
	written := st.written(n.length)
	if n.fill {
		dur = st.time.length()
		written = dur
		if l == 't' {
			st.bar.repeatSign = true
			st.pos = st.pos.Add(dur)
			r.flushBeam(st)
			return
		}
	}
	rest := &model.Rest{Dur: dur, Hidden: l == 'q'}
	if l == 't' && !n.fill {
		r.log.add("a beat slash (t) is read as a rest")
	}
	if st.tie != nil {
		st.tie = nil
	}
	r.applyOpts(st, n.opts, nil, &rest.Marks)
	r.hairpinOn(st, rest)
	r.add(st, rest, n.length)
	if written.Cmp(model.Duration{Num: 1, Den: 4}) >= 0 || len(st.beam) == 0 {
		r.flushBeam(st)
		return
	}
	st.beam = append(st.beam, rest)
}

// copyLast does x: the last note or chord again, marks and all.
func (r *reader) copyLast(st *staveState, times int) {
	if st.sounding == nil {
		r.log.add("an x with no note before it to copy")
		return
	}
	for k := 0; k < times; k++ {
		var el model.Element
		var notes []*model.Note
		switch e := st.sounding.(type) {
		case *model.Note:
			c := copyNote(e)
			el, notes = c, []*model.Note{c}
		case *model.Chord:
			c := &model.Chord{Dur: st.soundLen(st.soundRaw), Marks: copyMarks(e.Marks)}
			for _, x := range e.Notes {
				nn := copyNote(x)
				nn.Dur = c.Dur
				c.Notes = append(c.Notes, nn)
			}
			el, notes = c, c.Notes
		default:
			return
		}
		if n, ok := el.(*model.Note); ok {
			n.Dur = st.soundLen(st.soundRaw)
		}
		raw := st.soundRaw
		r.tieInto(st, el, notes)
		r.hairpinOn(st, el)
		r.underlayOn(st, marksOf(el))
		r.add(st, el, raw)
		r.beamOn(st, el, st.written(raw))
	}
}

func copyNote(n *model.Note) *model.Note {
	c := &model.Note{Pitch: n.Pitch, Quarter: n.Quarter, Dur: n.Dur, Forced: true,
		Head: n.Head, Bracketed: n.Bracketed}
	c.Marks = copyMarks(n.Marks)
	return c
}

// copyMarks is what x repeats of a note's marks: its accents and ornaments.
func copyMarks(m model.Marks) model.Marks {
	return model.Marks{
		Articulations: append([]model.Articulation(nil), m.Articulations...),
		Stem:          m.Stem,
		Tremolo:       m.Tremolo,
		Small:         m.Small,
		Stemless:      m.Stemless,
	}
}

// chord reads a chord, whose opening bracket has been read.
func (r *reader) chord(st *staveState) {
	var first noteSpec
	var notes []*model.Note
	for {
		r.skipSpace()
		if r.eof() {
			break
		}
		c := r.peek()
		if c == ')' {
			r.i++
			break
		}
		if c == '"' {
			r.text(st)
			continue
		}
		if c == '[' {
			// A directive inside a chord.
			r.i++
			r.bracket(st)
			continue
		}
		start := r.i
		n, ok := r.noteSpec()
		if !ok {
			r.log.add("%q in a chord is not something gscore reads", string(r.s[start]))
			r.i = start + 1
			continue
		}
		l := n.letter | 0x20
		if l == 'r' || l == 'q' || l == 's' || l == 't' || l == 'x' {
			r.log.add("a rest or copy inside a chord is left out")
			continue
		}
		if l == 'p' {
			if len(notes) == 0 {
				first = n
			}
			notes = append(notes, r.pitchCopy(st)...)
			continue
		}
		note := r.makeNote(st, n)
		if len(notes) == 0 {
			first = n
		} else {
			// Options on later notes: their noteheads and the like.
			r.applyOpts(st, n.opts, []*model.Note{note}, &note.Marks)
			note.Marks = model.Marks{}
		}
		notes = append(notes, note)
	}
	if len(notes) == 0 {
		return
	}
	r.place(st, notes, first)
}
