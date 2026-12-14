/*
 * control.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The marks over an MEI score — slurs, ties, dynamics, hairpins, words,
 * tempo, ornaments, pedalling, octave lines, chord symbols — hung on the
 * notes they point at, once all the notes are read.
 *
 * A mark says where it starts in one of two ways: the id of the note
 * (startid="#n12"), or a time stamp, the beat of its bar counted from one
 * in the meter's unit (tstamp="2.5"), with the staff it is on. Where it
 * stops is said the same way, the time stamp then counting bars ahead as
 * well: tstamp2="1m+3" is the third beat of the next bar.
 */

package mei

import (
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/stricaud/gscore/internal/model"
)

func (b *builder) hang() {
	for _, c := range b.controls {
		b.control(c.n, c.measure)
	}
}

// staffOf is the staff a mark is on, by its number: the first where it
// names several.
func (b *builder) staffOf(n *node) int {
	f := strings.Fields(n.attr("staff"))
	if len(f) == 0 {
		return 0
	}
	if st := b.byN[f[0]]; st != nil {
		return b.indexOf(st)
	}
	return 0
}

func (b *builder) layerOf(n *node) int {
	f := strings.Fields(n.attr("layer"))
	if len(f) == 0 {
		return -1
	}
	v, _ := strconv.Atoi(f[0])
	return v - 1
}

// start is the element a mark begins on.
func (b *builder) start(n *node, mi int) *placed {
	if id := ref(n.attr("startid")); id != "" {
		if p := b.ids[id]; p != nil {
			return p
		}
		return nil
	}
	if ts := n.attr("tstamp"); ts != "" {
		beat, err := strconv.ParseFloat(ts, 64)
		if err != nil {
			return nil
		}
		return b.atBeat(mi, b.staffOf(n), b.layerOf(n), beat, false)
	}
	return nil
}

// end is the element a mark stops on, or nil where it says none.
func (b *builder) end(n *node, mi int) *placed {
	if id := ref(n.attr("endid")); id != "" {
		return b.ids[id]
	}
	ts := n.attr("tstamp2")
	if ts == "" {
		return nil
	}
	bars := 0
	if i := strings.Index(ts, "m+"); i >= 0 {
		bars, _ = strconv.Atoi(ts[:i])
		ts = ts[i+2:]
	}
	beat, err := strconv.ParseFloat(ts, 64)
	if err != nil {
		return nil
	}
	return b.atBeat(mi+bars, b.staffOf(n), b.layerOf(n), beat, true)
}

// atBeat is the element at a beat of a bar: the first that starts there or
// after it — or, for the end of a mark, the last that starts at or before
// it, which is the one sounding then.
func (b *builder) atBeat(mi, si, li int, beat float64, sounding bool) *placed {
	if mi < 0 || mi >= len(b.layers) {
		return nil
	}
	t := b.times[mi]
	at := (beat - 1) / float64(t.BeatValue) // whole notes into the bar
	const eps = 1e-6
	try := func(li int) *placed {
		list := b.layers[mi][[2]int{si, li}]
		if len(list) == 0 {
			return nil
		}
		if sounding {
			var best *placed
			for _, p := range list {
				if p.onset <= at+eps {
					best = p
				}
			}
			if best == nil {
				best = list[0]
			}
			return best
		}
		for _, p := range list {
			if p.onset >= at-eps {
				return p
			}
		}
		return list[len(list)-1]
	}
	if li >= 0 {
		if p := try(li); p != nil {
			return p
		}
	}
	for l := 0; l < 8; l++ {
		if p := try(l); p != nil {
			return p
		}
	}
	return nil
}

func (b *builder) control(n *node, mi int) {
	switch n.name {
	case "app", "choice":
		if pick := reading(n); pick != nil {
			for _, c := range pick.children {
				b.control(c, mi)
			}
		}
		return
	case "annot", "anchoredText", "curve", "line", "bracketSpan", "gliss", "bend", "lv", "sp", "stageDir":
		if n.name != "annot" {
			b.miss("<" + n.name + ">")
		}
		return
	}

	from := b.start(n, mi)
	if from == nil {
		b.miss("<" + n.name + "> whose place could not be found")
		return
	}
	mk := marksOf(from.el)
	to := b.end(n, mi)

	switch n.name {
	case "slur", "phrase":
		if to == nil {
			b.miss("slur with no end")
			return
		}
		mk.SlurStart++
		marksOf(to.el).SlurStop++
	case "tie":
		for _, note := range notesAt(from) {
			note.TieStart = true
		}
		if to != nil {
			for _, note := range notesAt(to) {
				note.TieStop = true
			}
		}
	case "dynam":
		text := textOf(n)
		if d, ok := model.DynamicFromName(strings.TrimSpace(text)); ok && mk.Dynamic == model.DynamicNone {
			mk.Dynamic = d
		} else if text != "" {
			mk.Texts = append(mk.Texts, model.TextMark{Text: text, Style: model.TextExpression, Placement: place(n)})
		}
	case "dir":
		if text := textOf(n); text != "" {
			style := model.TextTechnique
			if italic(n) {
				style = model.TextExpression
			}
			mk.Texts = append(mk.Texts, model.TextMark{Text: text, Style: style, Placement: place(n)})
		}
	case "hairpin":
		kind := model.Crescendo
		if strings.HasPrefix(n.attr("form"), "dim") {
			kind = model.Diminuendo
		}
		if to == nil || to.el == from.el {
			mk.Hairpin = &model.Hairpin{Kind: kind, Start: true, Stop: true, Alone: true}
			return
		}
		mk.Hairpin = &model.Hairpin{Kind: kind, Start: true}
		marksOf(to.el).Hairpin = &model.Hairpin{Kind: kind, Stop: true}
	case "tempo":
		b.tempo(n, from, mi)
	case "fermata":
		if !hasArtic(mk.Articulations, model.Fermata) {
			mk.Articulations = append(mk.Articulations, model.Fermata)
		}
	case "trill":
		if to == nil || to.el == from.el {
			mk.Trill = &model.Trill{Start: true, Stop: true}
			return
		}
		mk.Trill = &model.Trill{Start: true}
		marksOf(to.el).Trill = &model.Trill{Stop: true}
	case "mordent":
		a := model.Mordent
		if f := n.attr("form"); f == "upper" || f == "inv" {
			a = model.ShortTrill
		}
		mk.Articulations = append(mk.Articulations, a)
	case "turn":
		a := model.Turn
		if f := n.attr("form"); f == "lower" || f == "inv" {
			a = model.TurnInverted
		}
		mk.Articulations = append(mk.Articulations, a)
	case "arpeg":
		el := from.el
		if pl := strings.Fields(n.attr("plist")); len(pl) > 0 {
			if p := b.ids[ref(pl[0])]; p != nil {
				el = p.el
			}
		}
		marksOf(el).Arpeggio = &model.Arpeggio{Down: n.attr("order") == "down"}
	case "octave":
		amount := 1
		if d, _ := strconv.Atoi(n.attr("dis")); d >= 15 {
			amount = 2
		}
		if n.attr("dis.place") == "below" {
			amount = -amount
		}
		if to == nil || to.el == from.el {
			mk.Octave = &model.OctaveShift{Amount: amount, Start: true, Stop: true}
			return
		}
		mk.Octave = &model.OctaveShift{Amount: amount, Start: true}
		marksOf(to.el).Octave = &model.OctaveShift{Amount: amount, Stop: true}
	case "pedal":
		words := n.attr("form") != "line"
		switch n.attr("dir") {
		case "down":
			if mk.Pedal != nil && mk.Pedal.Stop {
				mk.Pedal = &model.PedalMark{Change: true, Text: words}
			} else {
				mk.Pedal = &model.PedalMark{Start: true, Text: words}
			}
		case "up":
			if mk.Pedal != nil && mk.Pedal.Start {
				mk.Pedal = &model.PedalMark{Change: true, Text: words}
			} else {
				mk.Pedal = &model.PedalMark{Stop: true, Text: words}
			}
		case "bounce":
			mk.Pedal = &model.PedalMark{Change: true, Text: words}
		default:
			b.miss("pedal of the kind " + n.attr("dir"))
		}
	case "fing":
		if text := textOf(n); text != "" {
			mk.Fingering = append(mk.Fingering, text)
		}
	case "harm":
		if text := textOf(n); text != "" {
			mk.Chord = chordName(text)
		}
	case "reh":
		if text := textOf(n); text != "" && from.measure < len(b.staves[0].part.Measures) {
			b.staves[0].part.Measures[from.measure].Marker = text
		}
	case "breath":
		mk.Break = model.BreathComma
	case "caesura":
		mk.Break = model.Caesura
	default:
		b.miss("<" + n.name + ">")
	}
}

// notesAt is the notes a mark points at: the one note where it named a
// note, every note of a chord where it named the chord.
func notesAt(p *placed) []*model.Note {
	if p.note != nil {
		return []*model.Note{p.note}
	}
	switch e := p.el.(type) {
	case *model.Note:
		return []*model.Note{e}
	case *model.Chord:
		return e.Notes
	}
	return nil
}

func place(n *node) model.Placement {
	switch n.attr("place") {
	case "above":
		return model.PlacementAbove
	case "below":
		return model.PlacementBelow
	}
	return model.PlacementAuto
}

// italic says words are set in italics, as an expression is.
func italic(n *node) bool {
	for _, c := range n.children {
		if c.name == "rend" && (c.attr("fontstyle") == "italic" || italic(c)) {
			return true
		}
	}
	return false
}

// tempo reads a tempo mark: its words and its speed.
func (b *builder) tempo(n *node, at *placed, mi int) {
	text := textOf(n)
	bpm := 0
	unit := model.Duration{Num: 1, Den: 4}
	if mm := n.attr("mm"); mm != "" {
		v, _ := strconv.ParseFloat(mm, 64)
		bpm = int(math.Round(v))
		if u, err := strconv.Atoi(n.attr("mm.unit")); err == nil && u > 0 {
			unit = model.Duration{Num: 1, Den: u}
		}
		if d, _ := strconv.Atoi(n.attr("mm.dots")); d > 0 {
			unit = unit.Scale(3, 2)
		}
	} else if v, err := strconv.ParseFloat(n.attr("midi.bpm"), 64); err == nil {
		bpm = int(math.Round(v))
	}
	// The words, without the metronome mark written after them: the
	// note drawn in a music font and "= 120", which are the speed again.
	if i := strings.Index(text, "="); i >= 0 && bpm > 0 {
		text = text[:i]
	}
	text = strings.TrimFunc(strings.Map(func(r rune) rune {
		if r >= 0xe000 && r <= 0xf8ff {
			return -1 // a music font's private characters: the note of the mark
		}
		return r
	}, text), func(r rune) bool { return unicode.IsSpace(r) || r == '(' || r == '♩' || r == '♪' })
	text = strings.TrimSuffix(strings.TrimSpace(text), "(")
	text = strings.TrimSpace(text)

	first := mi == 0 && at.onset < 1e-6
	if first {
		if bpm > 0 {
			b.score.Tempo.BPM, b.score.Tempo.Unit = bpm, unit
		} else {
			b.score.Tempo.Silent = true
		}
		b.score.Tempo.Text = text
		return
	}
	tp := b.score.TempoAt(mi)
	tp.Text, tp.Silent = text, bpm == 0
	if bpm > 0 {
		tp.BPM, tp.Unit = bpm, unit
	}
	m := b.staves[0].part.Measures[mi]
	if m.Tempo == nil {
		m.Tempo = &tp
	}
}

// chordName splits a chord symbol into the pieces it is set in: the root,
// the quality, the bass after a slash. What does not begin like a chord is
// kept as words set like one.
func chordName(s string) *model.ChordSymbol {
	s = strings.TrimSpace(strings.NewReplacer("♭", "b", "♯", "#").Replace(s))
	if s == "" || s[0] < 'A' || s[0] > 'G' {
		return &model.ChordSymbol{Text: s}
	}
	i := 1
	for i < len(s) && (s[i] == '#' || s[i] == 'b') {
		i++
	}
	c := &model.ChordSymbol{Root: s[:i]}
	rest := s[i:]
	if j := strings.IndexByte(rest, '/'); j >= 0 {
		c.Quality, c.Bass = rest[:j], rest[j+1:]
	} else {
		c.Quality = rest
	}
	return c
}
