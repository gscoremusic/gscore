/*
 * layer.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The notes of an MEI measure: each staff's layers, read into voices.
 */

package mei

import (
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/model"
)

// measure reads one bar of every staff.
func (b *builder) measure(m *node) {
	mi := len(b.layers)
	at := map[[2]int][]*placed{}
	b.layers = append(b.layers, at)

	if b.timeChange != nil {
		b.time = *b.timeChange
	}
	b.times = append(b.times, b.time)
	// A new key is in force from this bar on: the notes in it are altered
	// by it.
	if b.keyChange != nil {
		b.key = *b.keyChange
		for _, st := range b.staves {
			st.key = b.key
		}
	}
	for si, k := range b.staffKey {
		b.staves[si].key = *k
	}

	seen := map[int]bool{}
	for k, sn := range m.all("staff") {
		sn = b.resolve(sn)
		st := b.byN[sn.attr("n")]
		if sn.attr("n") == "" && k < len(b.staves) {
			st = b.staves[k] // a staff with no number is the one in its place
		}
		if st == nil {
			b.miss("staff with no definition")
			continue
		}
		si := b.indexOf(st)
		seen[si] = true
		st.part.Measures = append(st.part.Measures, b.staffBar(sn, st, si, mi))
	}
	for si, st := range b.staves {
		if !seen[si] {
			st.part.Measures = append(st.part.Measures, &model.Measure{Voices: []*model.Voice{{
				Elements: []model.Element{&model.Rest{Dur: b.time.BarDuration()}}}}})
		}
	}

	// What a definition before this bar changed.
	for si, st := range b.staves {
		bar := st.part.Measures[mi]
		if b.timeChange != nil && mi > 0 {
			t := *b.timeChange
			bar.Time = &t
		}
		k := b.keyChange
		if sk := b.staffKey[si]; sk != nil {
			k = sk
		}
		if k != nil && mi > 0 {
			kk := *k
			bar.Key = &kk
		}
		if c := b.staffClef[si]; c != nil {
			if mi == 0 {
				st.part.Clef = *c
			} else {
				cc := *c
				bar.Clef = &cc
			}
		}
	}
	b.timeChange, b.keyChange = nil, nil
	b.staffKey, b.staffClef = map[int]*model.KeySignature{}, map[int]*model.Clef{}

	// The barlines.
	right := barline(m.attr("right"))
	if b.leftRepeat && mi > 0 {
		prev := b.staves[0].part.Measures[mi-1].RightBarline
		for _, st := range b.staves {
			if prev == model.BarRepeatEnd {
				st.part.Measures[mi-1].RightBarline = model.BarRepeatBoth
			} else {
				st.part.Measures[mi-1].RightBarline = model.BarRepeatStart
			}
		}
	}
	b.leftRepeat = false
	// The first bar's own open repeat, which has no bar before it to close
	// with one. See model.Measure.OpenRepeat.
	if m.attr("left") == "rptstart" && mi == 0 {
		for _, st := range b.staves {
			st.part.Measures[0].OpenRepeat = true
		}
	}
	if m.attr("left") == "rptstart" && mi > 0 {
		for _, st := range b.staves {
			prev := &st.part.Measures[mi-1].RightBarline
			if *prev == model.BarRepeatEnd {
				*prev = model.BarRepeatBoth
			} else {
				*prev = model.BarRepeatStart
			}
		}
	}
	if m.attr("right") == "rptstart" || m.attr("right") == "rptboth" {
		b.leftRepeat = m.attr("right") == "rptstart"
	}
	for _, st := range b.staves {
		st.part.Measures[mi].RightBarline = right
	}

	// The marks over the music, to be hung on it once all of it is read;
	// the tuplets that span notes are needed now, for where each note falls.
	var controls func([]*node)
	controls = func(cs []*node) {
		for _, c := range cs {
			switch c.name {
			case "staff":
			case "tupletSpan":
				b.tupletSpan(c)
			case "staffDef":
				b.changeStaff(c)
			case "scoreDef":
				b.changeDef(c)
			case "add", "supplied", "corr", "reg", "unclear", "restore":
				controls(c.children)
			case "sb", "pb", "beamSpan", "annot", "del", "gap":
				// The line breaks of another program's page, and beams it
				// drew across a barline: gscore lays out and beams its own
				// pages. What an editor struck out is not read.
			default:
				b.controls = append(b.controls, control{c, mi})
			}
		}
	}
	controls(m.children)

	// Where each element of each layer falls in the bar.
	for k, list := range at {
		onset := 0.0
		for _, p := range list {
			p.onset = onset
			onset += float(p.el.Duration())
		}
		at[k] = list
	}
}

func float(d model.Duration) float64 {
	if d.Den == 0 {
		return 0
	}
	return float64(d.Num) / float64(d.Den)
}

func barline(s string) model.BarlineStyle {
	switch s {
	case "dbl", "dbldashed", "dbldotted":
		return model.BarDouble
	case "end":
		return model.BarFinal
	case "rptend":
		return model.BarRepeatEnd
	case "rptboth":
		return model.BarRepeatBoth
	case "invis":
		return model.BarNone
	}
	return model.BarSingle
}

// layerCtx is what is carried down through the containers of a layer.
type layerCtx struct {
	b      *builder
	st     *staff
	si, mi int
	li     int
	voice  *model.Voice
	ratio  [2]int // the tuplets it is inside, multiplied: num, numbase
	grace  string
	graces []*model.Note
	// zeros is the spaces that gave no length, to be given the room left.
	zeros []*model.Rest
	// lastDur is the last length given in the layer, for an event that
	// gives none.
	lastDur string
	// graceSlashed says one of the grace notes waiting is slashed.
	graceSlashed bool
	clef         *model.Clef
	bar          *model.Measure
	altered      map[string]int // accidentals written earlier in the bar, by step and octave
}

// staffBar reads one staff's bar: a voice for each layer.
func (b *builder) staffBar(sn *node, st *staff, si, mi int) *model.Measure {
	bar := &model.Measure{}
	altered := map[string]int{}
	if st.pendingClef != nil {
		bar.Clef, st.pendingClef = st.pendingClef, nil
	}
	if sn.attr("visible") == "false" {
		// A staff hidden for the bar: rests, so the bar keeps its length.
		bar.Voices = []*model.Voice{{Elements: []model.Element{&model.Rest{Dur: b.time.BarDuration(), Hidden: true}}}}
		return bar
	}
	for li, ln := range sn.all("layer") {
		ln = b.resolve(ln)
		lc := &layerCtx{b: b, st: st, si: si, mi: mi, li: li, voice: &model.Voice{},
			ratio: [2]int{1, 1}, bar: bar, altered: altered}
		lc.walk(ln.children)
		lc.share()
		if len(lc.graces) > 0 {
			b.miss("grace note with no note after it")
		}
		if lc.clef != nil {
			// A clef after the last note is the next bar's.
			st.pendingClef = lc.clef
		}
		if len(lc.voice.Elements) == 0 {
			if li > 0 {
				continue
			}
			r := &model.Rest{Dur: b.time.BarDuration()}
			lc.voice.Elements = []model.Element{r}
			lc.add(r, nil, "")
		}
		bar.Voices = append(bar.Voices, lc.voice)
	}
	if len(bar.Voices) == 0 {
		bar.Voices = []*model.Voice{{Elements: []model.Element{&model.Rest{Dur: b.time.BarDuration()}}}}
	}
	return bar
}

// share gives the spaces that said nothing of their length the room the
// bar has left, in equal parts, or takes them out where there is none.
func (lc *layerCtx) share() {
	if len(lc.zeros) == 0 {
		return
	}
	left := lc.b.time.BarDuration().Sub(lc.voice.Duration())
	if left.Cmp(model.Duration{Num: 0, Den: 1}) > 0 {
		part := left.Scale(1, len(lc.zeros)).Reduced()
		for _, r := range lc.zeros {
			r.Dur = part
		}
		return
	}
	gone := map[model.Element]bool{}
	for _, r := range lc.zeros {
		gone[r] = true
	}
	keep := lc.voice.Elements[:0]
	for _, el := range lc.voice.Elements {
		if !gone[el] {
			keep = append(keep, el)
		}
	}
	lc.voice.Elements = keep
	k := [2]int{lc.si, lc.li}
	list := lc.b.layers[lc.mi][k][:0]
	for _, p := range lc.b.layers[lc.mi][k] {
		if !gone[p.el] {
			list = append(list, p)
		}
	}
	lc.b.layers[lc.mi][k] = list
}

// gestural is a length given only as it is played: in pulses ("16p"), or
// as a note value.
func (lc *layerCtx) gestural(n *node) (model.Duration, bool) {
	g := n.attr("dur.ges")
	if g == "" {
		return model.Duration{}, false
	}
	if p, ok := strings.CutSuffix(g, "p"); ok {
		v, err := strconv.Atoi(p)
		if err != nil || v <= 0 || lc.st.ppq <= 0 {
			return model.Duration{}, false
		}
		return model.Duration{Num: v, Den: 4 * lc.st.ppq}.Reduced(), true
	}
	if v, err := strconv.Atoi(g); err == nil && v > 0 && v&(v-1) == 0 {
		return model.Duration{Num: 1, Den: v}, true
	}
	return model.Duration{}, false
}

// add records an element of the layer, under its id and its notes' ids.
func (lc *layerCtx) add(el model.Element, notes map[string]*model.Note, id string) *placed {
	k := [2]int{lc.si, lc.li}
	p := &placed{el: el, measure: lc.mi, staff: lc.si, layer: lc.li}
	lc.b.layers[lc.mi][k] = append(lc.b.layers[lc.mi][k], p)
	// The first element of an id keeps it: a copy read from another
	// carries the original's ids, and the marks point at the original.
	if _, taken := lc.b.ids[id]; id != "" && !taken {
		lc.b.ids[id] = p
	}
	for nid, n := range notes {
		if _, taken := lc.b.ids[nid]; !taken {
			lc.b.ids[nid] = &placed{el: el, note: n, measure: lc.mi, staff: lc.si, layer: lc.li}
		}
	}
	return p
}

// walk reads a layer's events, and the containers they are in.
func (lc *layerCtx) walk(nodes []*node) {
	for _, n := range nodes {
		switch n.name {
		case "note", "chord":
			lc.noteOrChord(lc.b.resolve(n))
		case "rest", "space":
			n = lc.b.resolve(n)
			if n.attr("dur") == "" {
				if d, ok := lc.gestural(n); ok {
					r := &model.Rest{Dur: d, Hidden: n.name == "space"}
					lc.push(r, nil, n.id())
					continue
				}
				if n.name == "space" {
					// A space that says nothing of its length: it fills what
					// the bar has left, shared with any others like it.
					r := &model.Rest{Dur: model.Duration{Num: 0, Den: 1}, Hidden: true}
					lc.zeros = append(lc.zeros, r)
					lc.push(r, nil, n.id())
					continue
				}
			}
			r := &model.Rest{Dur: lc.duration(n), Hidden: n.name == "space" || n.attr("visible") == "false"}
			lc.marks(n, &r.Marks)
			lc.push(r, nil, n.id())
		case "mRest", "mSpace", "multiRest":
			r := &model.Rest{Dur: lc.b.time.BarDuration(), Hidden: n.name == "mSpace"}
			if n.attr("fermata") != "" {
				r.Articulations = append(r.Articulations, model.Fermata)
			}
			if n.name == "multiRest" {
				lc.b.miss("rest of several bars (read as one)")
			}
			lc.push(r, nil, n.id())
		case "beam":
			from := len(lc.voice.Elements)
			lc.walk(n.children)
			lc.beam(from)
		case "tuplet":
			num, base := tupletRatio(n.attr("num"), n.attr("numbase"))
			outer := lc.ratio
			lc.ratio = [2]int{outer[0] * num, outer[1] * base}
			from := len(lc.voice.Elements)
			lc.walk(n.children)
			lc.ratio = outer
			hidden := n.attr("num.visible") == "false" && n.attr("bracket.visible") != "true"
			lc.tuplet(from, num, base, hidden)
		case "graceGrp":
			outer, waiting := lc.grace, lc.graces
			lc.grace, lc.graces = n.attr("grace"), nil
			if lc.grace == "" {
				lc.grace = "acc"
			}
			lc.walk(n.children)
			got := lc.graces
			lc.grace, lc.graces = outer, waiting
			// Grace notes that end a note rather than lead into the next
			// are kept with the note they end, as the MuseScore reader
			// keeps them: gscore draws a note's grace notes before it.
			if n.attr("attach") == "pre" && len(lc.voice.Elements) > 0 {
				mk := marksOf(lc.voice.Elements[len(lc.voice.Elements)-1])
				if mk.Grace == nil {
					mk.Grace = &model.GraceGroup{}
				}
				mk.Grace.Notes = append(mk.Grace.Notes, got...)
				continue
			}
			lc.graces = append(lc.graces, got...)
		case "bTrem":
			from := len(lc.voice.Elements)
			lc.walk(n.children)
			if from < len(lc.voice.Elements) {
				marksOf(lc.voice.Elements[from]).Tremolo = &model.Tremolo{Strokes: strokes(n)}
			}
		case "fTrem":
			from := len(lc.voice.Elements)
			lc.walk(n.children)
			if len(lc.voice.Elements)-from == 2 {
				s := strokes(n)
				marksOf(lc.voice.Elements[from]).Tremolo = &model.Tremolo{Strokes: s, Start: true}
				marksOf(lc.voice.Elements[from+1]).Tremolo = &model.Tremolo{Strokes: s, Stop: true}
			}
		case "clef":
			if c, ok := lc.b.clefOf(n); ok {
				if len(lc.voice.Elements) == 0 && lc.li == 0 {
					if lc.mi == 0 {
						lc.st.part.Clef = c
					} else {
						lc.bar.Clef = &c
					}
					continue
				}
				lc.clef = &c
			}
		case "app", "choice", "subst":
			if pick := reading(n); pick != nil {
				lc.walk(pick.children)
			}
		case "supplied", "add", "unclear", "restore", "reg", "corr", "lem", "rdg", "orig", "sic", "expan", "damage":
			lc.walk(n.children)
		case "del", "gap", "annot", "barLine", "keySig", "meterSig", "custos", "pad":
			if n.name == "keySig" || n.name == "meterSig" {
				lc.b.miss("<" + n.name + "> inside a layer")
			}
		default:
			lc.b.miss("<" + n.name + "> in a layer")
		}
	}
}

// push puts an element in the voice, with the grace notes before it and
// the clef change waiting for it.
func (lc *layerCtx) push(el model.Element, notes map[string]*model.Note, id string) {
	mk := marksOf(el)
	if len(lc.graces) > 0 {
		mk.Grace = &model.GraceGroup{Notes: lc.graces, Slashed: lc.grace == "acc" || lc.graceSlashed}
		lc.graces, lc.graceSlashed = nil, false
	}
	if lc.clef != nil {
		mk.Clef, lc.clef = lc.clef, nil
	}
	lc.voice.Elements = append(lc.voice.Elements, el)
	lc.add(el, notes, id)
}

// noteOrChord reads a note or a chord, or a grace note to go before the
// next.
func (lc *layerCtx) noteOrChord(n *node) {
	grace := n.attr("grace")
	if grace == "" {
		grace = lc.grace
	}
	dur := lc.duration(n)
	written := dur
	if grace != "" {
		written = lc.written(n)
	}
	ids := map[string]*model.Note{}
	var notes []*model.Note
	members := []*node{n}
	if n.name == "chord" {
		members = n.all("note")
	}
	for _, nn := range members {
		nn = lc.b.resolve(nn)
		note := lc.note(nn, written)
		if note == nil {
			continue
		}
		if n.name == "chord" {
			// A chord's own marks are its notes' too: a tie on the chord
			// ties every note of it.
			tieOf(n.attr("tie"), note)
		}
		notes = append(notes, note)
		if id := nn.id(); id != "" {
			ids[id] = note
		}
	}
	if len(notes) == 0 {
		return
	}
	if grace != "" {
		if grace == "acc" || grace == "unknown" {
			lc.graceSlashed = true
		}
		lc.graces = append(lc.graces, notes...)
		for id, note := range ids {
			lc.b.ids[id] = &placed{el: note, note: note, measure: lc.mi, staff: lc.si, layer: lc.li}
		}
		return
	}
	var el model.Element
	if len(notes) == 1 && n.name == "note" {
		el = notes[0]
		delete(ids, n.id())
	} else {
		c := &model.Chord{Notes: notes, Dur: dur}
		lc.marks(n, &c.Marks)
		lc.lyrics(n, &c.Marks)
		el = c
	}
	lc.push(el, ids, n.id())
}

// note reads one note: its pitch, and what is written on it.
func (lc *layerCtx) note(n *node, dur model.Duration) *model.Note {
	steps := map[string]model.Step{"c": model.StepC, "d": model.StepD, "e": model.StepE,
		"f": model.StepF, "g": model.StepG, "a": model.StepA, "b": model.StepB}
	pname := strings.ToLower(n.attr("pname"))
	step, ok := steps[pname]
	oct, err := strconv.Atoi(n.attr("oct"))
	if !ok || err != nil {
		if n.attr("loc") != "" || lc.st.clef.IsPercussion() {
			// An unpitched note, placed on the staff by its line.
			loc, _ := strconv.Atoi(n.attr("loc"))
			out := &model.Note{Pitch: model.PitchFromDiatonicIndex(loc - 4), Dur: dur}
			lc.marks(n, &out.Marks)
			return out
		}
		lc.b.miss("note with no pitch")
		return nil
	}

	// How the note sounds: the accidental heard where the file gives it,
	// else the one written, else one written earlier in the bar on the
	// same line, else the key's.
	written, hasWritten, cautionary := accidOf(n, "accid")
	heard, hasHeard, _ := accidOf(n, "accid.ges")
	where := pname + strconv.Itoa(oct)
	alter := keyAlter(lc.st.key, step)
	if v, ok := lc.altered[where]; ok {
		alter = v
	}
	if hasWritten {
		alter = written
		lc.altered[where] = written
	}
	if hasHeard {
		alter = heard
	}
	out := &model.Note{Pitch: model.Pitch{Step: step, Octave: oct, Alter: alter}, Dur: dur}
	if hasWritten && cautionary {
		out.Accidental = accidentalSign(written)
		out.Forced, out.Parens = true, true
	}
	if n.attr("cue") == "true" || n.attr("size") == "cue" {
		out.Small = true
	}
	tieOf(n.attr("tie"), out)
	if n.name == "note" {
		lc.marks(n, &out.Marks)
		lc.lyrics(n, &out.Marks)
	}
	return out
}

func tieOf(s string, n *model.Note) {
	switch s {
	case "i":
		n.TieStart = true
	case "m":
		n.TieStart, n.TieStop = true, true
	case "t":
		n.TieStop = true
	}
}

// accidOf reads an accidental from an attribute of the note or from an
// accid element in it, and whether it is cautionary — in brackets, or said
// to be.
func accidOf(n *node, attr string) (int, bool, bool) {
	v := n.attr(attr)
	caution := false
	for _, a := range n.all("accid") {
		if s := a.attr(attr); s != "" {
			v = s
			caution = a.attr("func") == "caution" || a.attr("enclose") != ""
		}
	}
	alter, ok := map[string]int{
		"s": 1, "f": -1, "ss": 2, "x": 2, "ff": -2, "n": 0, "xs": 3, "sx": 3, "ts": 3, "tf": -3,
		"nf": -1, "ns": 1,
	}[v]
	return alter, ok, caution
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

// keyAlter is how a key alters a step.
func keyAlter(k model.KeySignature, s model.Step) int {
	sharps := []model.Step{model.StepF, model.StepC, model.StepG, model.StepD, model.StepA, model.StepE, model.StepB}
	for i := 0; i < k.Fifths && i < 7; i++ {
		if sharps[i] == s {
			return 1
		}
	}
	for i := 0; i < -k.Fifths && i < 7; i++ {
		if sharps[6-i] == s {
			return -1
		}
	}
	return 0
}

// written is an event's written length.
func (lc *layerCtx) written(n *node) model.Duration {
	d := n.attr("dur")
	if d == "" && n.name == "chord" {
		if first := n.child("note"); first != nil {
			d = first.attr("dur")
		}
	}
	if d == "" && lc.lastDur != "" {
		d = lc.lastDur // a length not given is the one before it
	}
	if d != "" {
		lc.lastDur = d
	}
	var out model.Duration
	switch d {
	case "breve":
		out = model.Duration{Num: 2, Den: 1}
	case "long":
		out = model.Duration{Num: 4, Den: 1}
	case "maxima":
		out = model.Duration{Num: 8, Den: 1}
	default:
		v, err := strconv.Atoi(d)
		if err != nil || v <= 0 || v&(v-1) != 0 || v > 2048 {
			if d != "" {
				lc.b.miss("note of the length " + d)
			}
			v = 4
		}
		out = model.Duration{Num: 1, Den: v}
	}
	dots, _ := strconv.Atoi(n.attr("dots"))
	add := out
	for i := 0; i < dots && i < 4; i++ {
		add = add.Scale(1, 2)
		out = out.Add(add)
	}
	return out.Reduced()
}

// duration is what an event takes of its bar: its written length, in the
// time of the tuplets it is in.
func (lc *layerCtx) duration(n *node) model.Duration {
	w := lc.written(n)
	if lc.ratio[0] != lc.ratio[1] {
		w = w.Scale(lc.ratio[1], lc.ratio[0])
	}
	return w.Reduced()
}

func tupletRatio(num, base string) (int, int) {
	a, _ := strconv.Atoi(num)
	n, _ := strconv.Atoi(base)
	if a <= 0 {
		a = 3
	}
	if n <= 0 {
		// What a figure written alone means: in the time of the power of
		// two below it.
		n = 1
		for n*2 < a {
			n *= 2
		}
	}
	return a, n
}

// tuplet brackets the elements read since from.
func (lc *layerCtx) tuplet(from, num, base int, hidden bool) {
	els := lc.voice.Elements[from:]
	var mks []*model.Marks
	for _, el := range els {
		if mk := marksOf(el); mk != nil && mk.Tuplet == nil {
			mk.Tuplet = &model.Tuplet{Actual: num, Normal: base, Hidden: hidden}
			mks = append(mks, mk)
		}
	}
	if len(mks) > 0 {
		mks[0].Tuplet.Start = true
		mks[len(mks)-1].Tuplet.Stop = true
	}
}

// beam joins the elements read since from, as the file beamed them.
func (lc *layerCtx) beam(from int) {
	els := lc.voice.Elements[from:]
	if len(els) < 2 {
		return
	}
	for i, el := range els {
		mk := marksOf(el)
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

func strokes(n *node) int {
	if u, err := strconv.Atoi(n.attr("unitdur")); err == nil && u >= 8 {
		s := 0
		for v := u; v > 4; v /= 2 {
			s++
		}
		return s
	}
	if b, err := strconv.Atoi(n.attr("beams")); err == nil && b > 0 {
		return b
	}
	for _, c := range n.children {
		if sm := c.attr("stem.mod"); strings.HasSuffix(sm, "slash") {
			if v, err := strconv.Atoi(strings.TrimSuffix(sm, "slash")); err == nil {
				return v
			}
		}
	}
	return 3
}

// tupletSpan brackets the notes from one id to another, in their layer,
// and gives them the time of the tuplet.
func (b *builder) tupletSpan(n *node) {
	from, to := b.ids[ref(n.attr("startid"))], b.ids[ref(n.attr("endid"))]
	if from == nil || to == nil {
		b.miss("tuplet given by the time of its notes")
		return
	}
	num, base := tupletRatio(n.attr("num"), n.attr("numbase"))
	list := b.layers[from.measure][[2]int{from.staff, from.layer}]
	in := false
	var mks []*model.Marks
	for _, p := range list {
		if p.el == from.el {
			in = true
		}
		if in {
			setDuration(p.el, p.el.Duration().Scale(base, num).Reduced())
			mk := marksOf(p.el)
			if mk.Tuplet == nil {
				mk.Tuplet = &model.Tuplet{Actual: num, Normal: base,
					Hidden: n.attr("num.visible") == "false" && n.attr("bracket.visible") != "true"}
				mks = append(mks, mk)
			}
		}
		if p.el == to.el {
			break
		}
	}
	if len(mks) > 0 {
		mks[0].Tuplet.Start = true
		mks[len(mks)-1].Tuplet.Stop = true
	}
}

func setDuration(el model.Element, d model.Duration) {
	switch e := el.(type) {
	case *model.Note:
		e.Dur = d
	case *model.Chord:
		e.Dur = d
		for _, n := range e.Notes {
			n.Dur = d
		}
	case *model.Rest:
		e.Dur = d
	}
}

// marks reads what is written on an event itself, as attributes and as
// elements inside it.
func (lc *layerCtx) marks(n *node, mk *model.Marks) {
	var artics []string
	artics = append(artics, strings.Fields(n.attr("artic"))...)
	for _, a := range n.all("artic") {
		artics = append(artics, strings.Fields(a.attr("artic"))...)
	}
	for _, a := range artics {
		for _, art := range articulations(a) {
			if !hasArtic(mk.Articulations, art) {
				mk.Articulations = append(mk.Articulations, art)
			}
		}
		if len(articulations(a)) == 0 {
			lc.b.miss("articulation " + a)
		}
	}
	if n.attr("fermata") != "" && !hasArtic(mk.Articulations, model.Fermata) {
		mk.Articulations = append(mk.Articulations, model.Fermata)
	}
	if n.attr("visible") == "false" {
		mk.Hidden = true
	}
	for _, s := range strings.Fields(n.attr("slur")) {
		switch s[0] {
		case 'i':
			mk.SlurStart++
		case 't':
			mk.SlurStop++
		}
	}
	switch n.attr("stem.dir") {
	case "up":
		mk.Stem = model.StemUp
	case "down":
		mk.Stem = model.StemDown
	}
}

func hasArtic(as []model.Articulation, a model.Articulation) bool {
	for _, x := range as {
		if x == a {
			return true
		}
	}
	return false
}

func articulations(a string) []model.Articulation {
	switch a {
	case "stacc":
		return []model.Articulation{model.Staccato}
	case "stacciss", "spicc":
		return []model.Articulation{model.Staccatissimo}
	case "acc", "acc-soft":
		return []model.Articulation{model.Accent}
	case "ten":
		return []model.Articulation{model.Tenuto}
	case "marc":
		return []model.Articulation{model.Marcato}
	case "marc-stacc":
		return []model.Articulation{model.Marcato, model.Staccato}
	case "ten-stacc":
		return []model.Articulation{model.Tenuto, model.Staccato}
	case "acc-stacc":
		return []model.Articulation{model.Accent, model.Staccato}
	case "upbow":
		return []model.Articulation{model.UpBow}
	case "dnbow":
		return []model.Articulation{model.DownBow}
	case "stress":
		return []model.Articulation{model.Stress}
	case "unstress":
		return []model.Articulation{model.Unstress}
	}
	return nil
}

// lyrics reads the syllables sung on a note.
func (lc *layerCtx) lyrics(n *node, mk *model.Marks) {
	read := func(verse int, syls []*node) {
		var parts []string
		wordpos, con := "", ""
		for _, s := range syls {
			parts = append(parts, textOf(s))
			if s.attr("wordpos") != "" {
				wordpos = s.attr("wordpos")
			}
			con = s.attr("con")
		}
		text := strings.Join(parts, "‿")
		if text == "" {
			return
		}
		l := model.Lyric{Text: text, Verse: verse, Extend: con == "u"}
		switch wordpos {
		case "i":
			l.Syllabic = model.SyllableBegin
		case "m":
			l.Syllabic = model.SyllableMiddle
		case "t":
			l.Syllabic = model.SyllableEnd
		}
		mk.Lyrics = append(mk.Lyrics, l)
	}
	for i, v := range n.all("verse") {
		num, err := strconv.Atoi(v.attr("n"))
		if err != nil || num <= 0 {
			num = i + 1
		}
		read(num, v.all("syl"))
	}
	if syls := n.all("syl"); len(syls) > 0 {
		read(1, syls)
	}
	if s := n.attr("syl"); s != "" {
		mk.Lyrics = append(mk.Lyrics, model.Lyric{Text: s, Verse: 1})
	}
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
