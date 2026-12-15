/*
 * build.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package kern

import (
	"sort"
	"strings"

	"github.com/stricaud/gscore/internal/model"
)

// placed is an element of a staff and when it starts.
type placed struct {
	at    model.Duration
	voice int
	el    model.Element
	bar   int
}

// build turns what was read into a score: the staves in order from the
// top, each cut into bars at the barlines, each bar a voice for each
// line of music the spine divided into.
func (r *reader) build() *model.Score {
	s := &model.Score{}
	s.Identity = r.identity()
	s.Tempo = model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}, Text: r.refs["OMD"]}

	// The bars: from the start, or from a first barline, to each barline,
	// and from the last to the end of the music.
	zero := model.Duration{Num: 0, Den: 1}
	bounds := []model.Duration{zero}
	var styles []string
	for _, b := range r.bars {
		if b.at.Cmp(bounds[len(bounds)-1]) > 0 {
			bounds = append(bounds, b.at)
			styles = append(styles, b.tok)
		} else if len(styles) > 0 {
			// A second barline at the same moment says more about the
			// same one.
			styles[len(styles)-1] = b.tok
		}
	}
	if r.clock.Cmp(bounds[len(bounds)-1]) > 0 {
		bounds = append(bounds, r.clock)
		styles = append(styles, "")
	}
	bars := len(bounds) - 1
	if bars == 0 {
		bounds = append(bounds, model.Duration{Num: 1, Den: 1})
		styles = append(styles, "")
		bars = 1
	}
	barOf := func(at model.Duration) int {
		i := sort.Search(bars, func(i int) bool { return bounds[i+1].Cmp(at) > 0 })
		if i >= bars {
			i = bars - 1
		}
		return i
	}

	// The staves from the top: by the number the file gives them, or else
	// as Humdrum writes a score, the top staff in the last spine.
	order := append([]int(nil), r.order...)
	sort.SliceStable(order, func(i, j int) bool {
		a, b := r.staves[order[i]], r.staves[order[j]]
		if a.number != 0 && b.number != 0 {
			return a.number < b.number
		}
		return i > j
	})
	piano := false
	byNumber := map[int]int{}
	places := make([][]placed, len(order))
	for pi, track := range order {
		st := r.staves[track]
		if st.number != 0 {
			byNumber[st.number] = pi
		}
		part, list := r.staff(st, bounds, styles, barOf)
		if st.piano {
			piano = true
			part.Instrument = model.AcousticGrandPiano
		}
		s.Parts = append(s.Parts, part)
		places[pi] = list
	}
	if piano && len(s.Parts) == 2 {
		s.Groups = append(s.Groups, model.StaffGroup{First: 0, Last: 1, Symbol: model.GroupBrace,
			Barlines: true, Name: "Piano"})
	}

	r.hangMarks(s, places, byNumber)
	r.hangTempos(s, bounds, barOf)
	return s
}

// identity reads who wrote what from the reference records.
func (r *reader) identity() model.Identity {
	id := model.Identity{Title: r.refs["OTL"]}
	if com := r.refs["COM"]; com != "" {
		// Humdrum writes the composer surname first.
		if last, first, ok := strings.Cut(com, ","); ok {
			com = strings.TrimSpace(first) + " " + strings.TrimSpace(last)
		}
		id.Composer = com
	}
	if op := r.refs["OPS"]; op != "" {
		id.Subtitle = "Op. " + op
		if n := r.refs["ONM"]; n != "" {
			id.Subtitle += ", No. " + n
		}
	}
	if lyr := r.refs["LYR"]; lyr != "" {
		id.Lyricist = lyr
	}
	if c := r.refs["YEC"]; c != "" {
		id.Copyright = c
	}
	return id
}

// staff cuts one spine's events into bars.
func (r *reader) staff(st *staffOf, bounds []model.Duration, styles []string,
	barOf func(model.Duration) int) (*model.Part, []placed) {
	bars := len(bounds) - 1
	part := &model.Part{Clef: model.Treble, Key: model.KeySignature{Mode: model.Major},
		Time: model.TimeSignature{Beats: 4, BeatValue: 4}}
	part.Measures = make([]*model.Measure, bars)
	for i := range part.Measures {
		part.Measures[i] = &model.Measure{RightBarline: barline(styles[i])}
	}

	// What changes, and from which bar: a change said at a barline or
	// before the first note of a bar is that bar's; one in the middle of a
	// bar is the next bar's.
	var pedals, octaves []change
	for _, c := range st.changes {
		if c.pedal != 0 {
			pedals = append(pedals, c)
			continue
		}
		if c.octave != 0 || c.octaveEnd {
			octaves = append(octaves, c)
			continue
		}
		bi := barOf(c.at)
		if c.at.Cmp(bounds[bi]) > 0 {
			bi++
		}
		if bi >= bars {
			continue
		}
		m := part.Measures[bi]
		switch {
		case bi == 0 && c.clef != nil:
			part.Clef = *c.clef
		case bi == 0 && c.key != nil:
			part.Key = *c.key
		case bi == 0 && c.time != nil:
			part.Time = *c.time
		case c.clef != nil:
			m.Clef = c.clef
		case c.key != nil:
			m.Key = c.key
		case c.time != nil:
			m.Time = c.time
		}
	}
	// A repeat starting is drawn at the end of the bar before.
	for i := 0; i+1 < bars; i++ {
		if strings.Contains(styles[i], "|:") && !strings.Contains(styles[i], ":|") {
			part.Measures[i].RightBarline = model.BarRepeatStart
		}
	}

	// The events, by bar and by voice.
	type key struct{ bar, voice int }
	byBar := map[key][]*event{}
	most := map[int]int{}
	for _, e := range st.events {
		bi := barOf(e.at)
		byBar[key{bi, e.voice}] = append(byBar[key{bi, e.voice}], e)
		most[bi] = max(most[bi], e.voice+1)
	}
	var list []placed
	for bi, m := range part.Measures {
		length := bounds[bi+1].Sub(bounds[bi]).Reduced()
		for v := 0; v < max(1, most[bi]); v++ {
			evs := byBar[key{bi, v}]
			if len(evs) == 0 && v > 0 {
				continue
			}
			voice, at := r.voice(evs, bounds[bi], length, v == 0)
			// Known by its place in the bar, as the engraver knows it: a
			// spine's second line with nothing in a bar is left out of it,
			// and the third is then the bar's second.
			for i, el := range voice.Elements {
				if at[i] != nil {
					list = append(list, placed{at: *at[i], voice: len(m.Voices), el: el, bar: bi})
				}
			}
			m.Voices = append(m.Voices, voice)
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].at.Cmp(list[j].at) < 0 })

	r.pedal(pedals, list)
	r.octaves(octaves, list)
	balanceSlurs(list)
	return part, list
}

// balanceSlurs makes every slur of a staff one gscore can draw: begun and
// ended in the same voice.
//
// Humdrum writes a slur where the music is and the voices come and go
// under it: a phrase begun in the lower line of a divided staff ends after
// the two have joined, in the one line left. gscore draws a slur within a
// voice, so the end is moved to that voice's last note before it — the
// same place, in the line the slur began in. A slur nothing ends is taken
// off rather than drawn to the end of the piece.
func balanceSlurs(list []placed) {
	open := map[int][]*model.Marks{}
	last := map[int]*model.Marks{}
	for _, p := range list {
		mk := marksOf(p.el)
		if mk == nil {
			continue
		}
		if mk.Grace != nil {
			for _, g := range mk.Grace.Notes {
				for k := 0; k < g.SlurStart; k++ {
					open[p.voice] = append(open[p.voice], &g.Marks)
				}
			}
		}
		for k := mk.SlurStop; k > 0; k-- {
			if n := len(open[p.voice]); n > 0 {
				open[p.voice] = open[p.voice][:n-1]
				continue
			}
			mk.SlurStop--
			// The lowest voice with one open, so the answer is the same
			// every time the file is read.
			for v := 0; v < 16; v++ {
				if starts := open[v]; len(starts) > 0 && last[v] != nil {
					begun := starts[len(starts)-1]
					open[v] = starts[:len(starts)-1]
					if begun == last[v] {
						// It would end on the note it begins on: a slur of
						// one note is nothing, and is taken off.
						begun.SlurStart--
					} else {
						last[v].SlurStop++
					}
					break
				}
			}
		}
		for k := 0; k < mk.SlurStart; k++ {
			open[p.voice] = append(open[p.voice], mk)
		}
		last[p.voice] = mk
	}
	for _, starts := range open {
		for _, mk := range starts {
			mk.SlurStart--
		}
	}
}

// octaves draws the octave lines of a staff, and writes the notes under
// them where they are read rather than where they sound.
//
// Humdrum keeps the pitch that sounds: a passage under 8va is written in
// the file an octave above where it stands on the staff. A score keeps
// what is written, and plays the line — so the notes are moved down the
// octave the line takes them up, and the line drawn over them.
func (r *reader) octaves(changes []change, list []placed) {
	for i := 0; i < len(changes); i++ {
		open := changes[i]
		if open.octave == 0 {
			continue
		}
		var until *model.Duration
		if i+1 < len(changes) && changes[i+1].octaveEnd {
			until = &changes[i+1].at
			i++
		}
		var under []*placed
		var first, last *placed
		for k := range list {
			p := &list[k]
			if p.at.Cmp(open.at) < 0 || (until != nil && p.at.Cmp(*until) >= 0) {
				continue
			}
			under = append(under, p)
			// The line itself on the first voice, which every bar has: it
			// is drawn within one voice, and needs both its ends in it.
			if p.voice == 0 {
				if first == nil {
					first = p
				}
				last = p
			}
		}
		if len(under) == 0 || first == nil {
			continue
		}
		for _, p := range under {
			shiftOctave(p.el, -open.octave)
		}
		if mk := marksOf(first.el); mk != nil {
			mk.Octave = &model.OctaveShift{Amount: open.octave, Start: true, Stop: first.el == last.el}
		}
		if last.el != first.el {
			if mk := marksOf(last.el); mk != nil {
				mk.Octave = &model.OctaveShift{Amount: open.octave, Stop: true}
			}
		}
	}
}

// shiftOctave moves the notes of an element, and its grace notes, so many
// octaves.
func shiftOctave(el model.Element, by int) {
	var notes []*model.Note
	switch e := el.(type) {
	case *model.Note:
		notes = append(notes, e)
	case *model.Chord:
		notes = append(notes, e.Notes...)
	}
	if mk := marksOf(el); mk != nil && mk.Grace != nil {
		notes = append(notes, mk.Grace.Notes...)
	}
	for _, n := range notes {
		n.Pitch.Octave += by
	}
}

// voice makes one line of music in a bar from its events: grace notes on
// the note after them, the gaps where the spine had not divided yet — or
// had joined again — filled with rests nobody sees, then the tuplets and
// the beams.
func (r *reader) voice(evs []*event, start, length model.Duration, first bool) (*model.Voice, []*model.Duration) {
	v := &model.Voice{}
	var at []*model.Duration
	now := start
	end := start.Add(length).Reduced()
	gap := func(to model.Duration) {
		if d := to.Sub(now).Reduced(); d.Num > 0 {
			v.Elements = append(v.Elements, &model.Rest{Dur: d, Hidden: true})
			at = append(at, nil)
			now = to
		}
	}
	var graces []*model.Note
	slashed := false
	// Slurs that end on a grace note: gscore ends a slur on a note of the
	// bar, so they end on the note the grace notes lean on.
	graceStops := 0
	var tupletFrom = -1
	var tupletSum model.Duration
	var tupletOf [2]int
	tupletBase := 0
	tupletPlain := false
	closeTuplet := func() {
		if tupletFrom >= 0 {
			r.tuplet(v.Elements[tupletFrom:], tupletOf, tupletPlain)
		}
		tupletFrom = -1
	}
	beamDepth, beamFrom := 0, -1

	for _, e := range evs {
		t := e.tok
		if t.grace {
			if t.rest {
				continue
			}
			for i, n := range t.notes {
				g := &model.Note{Pitch: n.pitch, Dur: model.Duration{Num: 1, Den: t.base}}
				// A slur written on a grace note starts there — the curve
				// from the small note into the one it leans on, or a phrase
				// that begins with it. Left off, its end was left to close
				// whatever other slur was open, which drew a line across
				// four bars of the 32nd sonata.
				if i == 0 {
					g.SlurStart = t.slurStart
				}
				graces = append(graces, g)
			}
			graceStops += t.slurStop
			slashed = slashed || t.slashed
			continue
		}
		if e.at.Cmp(now) > 0 {
			closeTuplet()
			gap(e.at)
		}
		el := r.element(t)
		mk := marksOf(el)
		if mk != nil {
			mk.Texts = append(mk.Texts, e.words...)
			if len(graces) > 0 {
				mk.Grace = &model.GraceGroup{Notes: graces, Slashed: slashed}
				graces, slashed = nil, false
			}
			mk.SlurStop += graceStops
			graceStops = 0
		}
		v.Elements = append(v.Elements, el)
		a := e.at
		at = append(at, &a)
		now = now.Add(t.dur).Reduced()

		// The tuplet it is in: run on while the same figure goes on, and
		// closed when as much time has gone by as the figure's plain notes
		// would have taken.
		if t.tuplet[0] > 0 {
			if tupletFrom >= 0 && tupletOf != t.tuplet {
				closeTuplet()
			}
			if tupletFrom < 0 {
				tupletFrom, tupletOf, tupletBase = len(v.Elements)-1, t.tuplet, t.base
				tupletSum = model.Duration{Num: 0, Den: 1}
				tupletPlain = e.plain
			}
			tupletSum = tupletSum.Add(t.dur).Reduced()
			// Three sixteenths in the time of two take two sixteenths' time.
			if tupletSum.Cmp(model.Duration{Num: tupletOf[1], Den: tupletBase}) >= 0 {
				closeTuplet()
			}
		} else {
			closeTuplet()
		}

		// The beams, as the file opens and closes them.
		if t.beamStart > 0 && beamDepth == 0 {
			beamFrom = len(v.Elements) - 1
		}
		beamDepth += t.beamStart - t.beamStop
		if beamDepth <= 0 {
			if beamFrom >= 0 && t.beamStop > 0 {
				beamElements(v.Elements[beamFrom:])
			}
			beamDepth, beamFrom = 0, -1
		}
	}
	closeTuplet()
	if len(graces) > 0 {
		r.miss("grace note at the end of a bar, with no note after it")
	}
	if len(v.Elements) == 0 && first {
		v.Elements = append(v.Elements, &model.Rest{Dur: length})
		a := start
		at = append(at, &a)
		now = end
	}
	gap(end)
	return v, at
}

// element makes a note, a chord or a rest of a token.
func (r *reader) element(t *token) model.Element {
	if t.rest || len(t.notes) == 0 {
		rest := &model.Rest{Dur: t.dur, Hidden: t.hidden}
		r.marksFrom(t, &rest.Marks)
		return rest
	}
	notes := make([]*model.Note, len(t.notes))
	for i, n := range t.notes {
		note := &model.Note{Pitch: n.pitch, Dur: t.dur, TieStart: n.tieStart, TieStop: n.tieEnd}
		if n.forced {
			note.Accidental = accidentalSign(n.pitch.Alter)
			note.Forced, note.Parens = true, n.parens
		}
		notes[i] = note
	}
	if len(notes) == 1 {
		r.marksFrom(t, &notes[0].Marks)
		return notes[0]
	}
	c := &model.Chord{Notes: notes, Dur: t.dur}
	r.marksFrom(t, &c.Marks)
	return c
}

// marksFrom puts what is written on the event onto it.
func (r *reader) marksFrom(t *token, mk *model.Marks) {
	mk.SlurStart += t.slurStart
	mk.SlurStop += t.slurStop
	mk.Stem = t.stem
	mk.Articulations = append(mk.Articulations, t.artics...)
	if t.trill {
		mk.Trill = &model.Trill{Start: true, Stop: true}
	}
	if t.arpeggio {
		mk.Arpeggio = &model.Arpeggio{}
	}
	if t.sforzando {
		mk.Dynamic = model.SForzato
	}
	if t.hidden {
		mk.Hidden = true
	}
}

// tuplet brackets a group of elements.
func (r *reader) tuplet(els []model.Element, ratio [2]int, plain bool) {
	var mks []*model.Marks
	for _, el := range els {
		if _, rest := el.(*model.Rest); rest && el.(*model.Rest).Hidden {
			continue
		}
		if mk := marksOf(el); mk != nil {
			mk.Tuplet = &model.Tuplet{Actual: ratio[0], Normal: ratio[1], Hidden: plain}
			mks = append(mks, mk)
		}
	}
	if len(mks) > 0 {
		mks[0].Tuplet.Start = true
		mks[len(mks)-1].Tuplet.Stop = true
	}
}

// beamElements joins a run of elements under one beam.
func beamElements(els []model.Element) {
	if len(els) < 2 {
		return
	}
	for i, el := range els {
		mk := marksOf(el)
		if mk == nil {
			continue
		}
		switch i {
		case 0:
			mk.Beam = model.BeamStart
		case len(els) - 1:
			mk.Beam = model.BeamStop
		default:
			mk.Beam = model.BeamContinue
		}
	}
}

// pedal puts the pedal marks of a staff on the notes they fall at, in the
// first voice: a pedal line is drawn within one voice, and only that one
// is in every bar to carry both its ends.
func (r *reader) pedal(changes []change, list []placed) {
	var first []placed
	for _, p := range list {
		if p.voice == 0 {
			first = append(first, p)
		}
	}
	for _, c := range changes {
		p := atOrAfter(first, c.at)
		if p == nil {
			continue
		}
		mk := marksOf(p.el)
		if mk == nil {
			continue
		}
		switch {
		case c.pedal > 0 && mk.Pedal != nil && mk.Pedal.Stop:
			mk.Pedal = &model.PedalMark{Change: true, Text: true}
		case c.pedal > 0:
			mk.Pedal = &model.PedalMark{Start: true, Text: true}
		case mk.Pedal != nil && mk.Pedal.Start:
			mk.Pedal = &model.PedalMark{Change: true, Text: true}
		default:
			mk.Pedal = &model.PedalMark{Stop: true, Text: true}
		}
	}
}

// atOrAfter is the first element of the first voice starting at a moment
// or after it, else of any voice, else the last element there is.
func atOrAfter(list []placed, at model.Duration) *placed {
	var any *placed
	for i := range list {
		p := &list[i]
		if p.at.Cmp(at) < 0 {
			continue
		}
		if p.voice == 0 {
			return p
		}
		if any == nil {
			any = p
		}
	}
	if any != nil {
		return any
	}
	if len(list) > 0 {
		return &list[len(list)-1]
	}
	return nil
}

// sounding is the element of a staff starting at a moment, in the first
// voice where it has one; else the one sounding then.
func sounding(list []placed, at model.Duration) *placed {
	var exact, before *placed
	for i := range list {
		p := &list[i]
		switch c := p.at.Cmp(at); {
		case c == 0:
			if exact == nil || p.voice < exact.voice {
				exact = p
			}
		case c < 0:
			if before == nil || p.voice == 0 || before.voice != 0 {
				before = p
			}
		}
	}
	if exact != nil {
		return exact
	}
	return before
}

// hangMarks puts the dynamics and the hairpins of the **dynam spines on
// the notes of the staff they are written for — between a piano's
// staves, the upper one's.
func (r *reader) hangMarks(s *model.Score, places [][]placed, byNumber map[int]int) {
	// A hairpin is drawn within one voice of one staff, so it ends where it
	// was begun: on the last note of that voice by the time the file
	// closes it. Ended on whatever note was there — another voice, the
	// other staff — it was never closed, and was drawn on to the end of the
	// piece.
	type open struct {
		kind model.HairpinKind
		at   *placed
		part int
	}
	var hairpin *open
	finish := func(until model.Duration) {
		if hairpin == nil {
			return
		}
		from := marksOf(hairpin.at.el)
		to := lastIn(places[hairpin.part], hairpin.at.voice, hairpin.at.at, until)
		if to == nil || to.el == hairpin.at.el {
			if from.Hairpin == nil {
				from.Hairpin = &model.Hairpin{Kind: hairpin.kind, Start: true, Stop: true, Alone: true}
			}
		} else {
			// Where another ended on the same note, the two meet there:
			// both ends on the one note, the kind the new one's.
			if from.Hairpin == nil {
				from.Hairpin = &model.Hairpin{}
			}
			from.Hairpin.Kind, from.Hairpin.Start = hairpin.kind, true
			if mk := marksOf(to.el); mk != nil {
				if mk.Hairpin == nil {
					mk.Hairpin = &model.Hairpin{Kind: hairpin.kind}
				}
				mk.Hairpin.Stop = true
			}
		}
		hairpin = nil
	}
	for _, m := range r.marks {
		pi := 0
		if len(m.staves) > 0 {
			best := m.staves[0]
			for _, n := range m.staves {
				best = min(best, n)
			}
			if i, ok := byNumber[best]; ok {
				pi = i
			}
		}
		if pi >= len(places) {
			continue
		}
		p := sounding(places[pi], m.at)
		if p == nil && len(places) > 1 {
			pi = 1 - pi
			p = sounding(places[pi], m.at)
		}
		if p == nil {
			continue
		}
		mk := marksOf(p.el)
		if mk == nil {
			continue
		}
		mk.Texts = append(mk.Texts, m.words...)
		for _, word := range strings.Fields(m.text) {
			// Hidden, with y after it: there in the file for what it
			// does, not to be drawn.
			if strings.HasSuffix(word, "y") {
				continue
			}
			// Letters are a marking, and what is around them hairpins:
			// pp< is a pianissimo with a crescendo starting from it.
			letters := ""
			flush := func() {
				if letters == "" {
					return
				}
				finish(m.at)
				d, text, ok := dynamicOf(letters)
				if !ok {
					r.miss("dynamic " + letters)
				} else if mk.Dynamic == model.DynamicNone {
					mk.Dynamic, mk.DynamicText = d, text
				}
				letters = ""
			}
			for _, c := range word {
				if c >= 'a' && c <= 'z' {
					letters += string(c)
					continue
				}
				flush()
				switch c {
				case '<', '>':
					kind := model.Crescendo
					if c == '>' {
						kind = model.Diminuendo
					}
					// The same hairpin said twice: a dynamics spine divided
					// in two, one for above the staff and one for below,
					// both opening it on the same note.
					if hairpin != nil && hairpin.kind == kind && hairpin.at.el == p.el {
						break
					}
					finish(m.at)
					hairpin = &open{kind: kind, at: p, part: pi}
				case '[', ']':
					finish(m.at)
				}
				// Brackets round a marking are an editor's; a fermata or
				// a dot in this spine says nothing of loudness.
			}
			flush()
		}
	}
	finish(model.Duration{Num: -1, Den: 1})
}

// lastIn is the last element of one voice from a moment to another, both
// included.
func lastIn(list []placed, voice int, from, until model.Duration) *placed {
	var out *placed
	for i := range list {
		p := &list[i]
		if p.voice != voice || p.at.Cmp(from) < 0 || p.at.Cmp(until) > 0 {
			continue
		}
		out = p
	}
	return out
}

// dynamicOf reads a marking: one gscore names, or one it does not that
// is written as itself and played as the nearest it does. A lone r is a
// rest in this spine and no marking at all.
func dynamicOf(s string) (model.Dynamic, string, bool) {
	if d, ok := model.DynamicFromName(s); ok {
		return d, "", true
	}
	as := map[string]string{
		"sfp": "fp", "ffp": "fp", "mfp": "fp", "fzp": "fp",
		"sff": "ff", "sfff": "fff", "sffz": "sfz", "fz": "sf", "ffz": "sf",
		"rf": "rfz", "rinf": "rfz", "fff": "fff", "pppp": "pppp",
	}[s]
	if as == "" {
		return model.DynamicNone, "", s == "r"
	}
	d, _ := model.DynamicFromName(as)
	return d, s, true
}

// hangTempos writes the changes of speed into the bars they fall in.
func (r *reader) hangTempos(s *model.Score, bounds []model.Duration, barOf func(model.Duration) int) {
	if len(s.Parts) == 0 {
		return
	}
	bpm := 0
	for _, t := range r.tempos {
		bi := barOf(t.at)
		if t.at.Cmp(bounds[bi]) > 0 && bi+1 < len(bounds)-1 {
			bi++
		}
		if t.bpm > 0 {
			bpm = t.bpm
		}
		if bi == 0 {
			if t.bpm > 0 {
				s.Tempo.BPM = t.bpm
			}
			if t.text != "" {
				s.Tempo.Text = t.text
			}
			continue
		}
		m := s.Parts[0].Measures[bi]
		if m.Tempo == nil {
			m.Tempo = &model.Tempo{BPM: bpm, Unit: model.Duration{Num: 1, Den: 4}}
		}
		if t.bpm > 0 {
			m.Tempo.BPM = t.bpm
		}
		if t.text != "" {
			m.Tempo.Text = t.text
		}
		if m.Tempo.BPM == 0 {
			m.Tempo.BPM = s.Tempo.BPM
		}
	}
	// The speed a Humdrum file gives is the one to play at, and is not in
	// the printed music: only the words are drawn.
	s.Tempo.Silent = true
	for _, p := range s.Parts {
		for _, m := range p.Measures {
			if m.Tempo != nil {
				m.Tempo.Silent = true
			}
		}
	}
}

// barline reads a barline: =, ==, =:|!, =!|:, =||.
func barline(s string) model.BarlineStyle {
	switch {
	case strings.Contains(s, ":|") && strings.Contains(s, "|:"), strings.Contains(s, ":!:"):
		return model.BarRepeatBoth
	case strings.Contains(s, ":|"), strings.Contains(s, ":!"):
		return model.BarRepeatEnd
	case strings.HasPrefix(s, "=="):
		return model.BarFinal
	case strings.Contains(s, "||"):
		return model.BarDouble
	}
	return model.BarSingle
}

func accidentalSign(alter int) model.Accidental {
	switch alter {
	case 1:
		return model.Sharp
	case -1:
		return model.Flat
	case 2:
		return model.DoubleSharp
	case -2:
		return model.DoubleFlat
	}
	return model.Natural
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
