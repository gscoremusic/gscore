/*
 * maestro.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Maestro scores (.maestro), read into a score.
 *
 * Maestro keeps a score as JSON, and says what things are: a title, a key
 * in fifths, staves of measures, each measure layers of notes and rests —
 * voices — with their pitches spelled as a step, an alteration and an
 * octave, and the marks of the measure listed beside them by where they
 * fall. Times are in ticks, 960 to a quarter note. Slurs are kept apart,
 * joining two notes by their ids.
 *
 * Nobody has published the format. What is read here was worked out from
 * files against the pages Maestro prints of them, and it is checked as it
 * is read: anything in a file that is not one of the things known here is
 * counted and said, rather than passed over as if it were not there.
 *
 * Two things a reader has to know. A note value is counted from the whole
 * note: 1 a whole, 2 a half, 3 a quarter, 4 an eighth. And notes under an
 * octave line are kept at the pitch they sound, where gscore keeps the
 * pitch written and plays it an octave away — so they are moved down
 * (or up) by the line as they are read.
 */

package maestro

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
)

func init() {
	format.RegisterImporter(importer{})
}

type importer struct{}

func (importer) Name() string { return "Maestro" }

func (importer) Extensions() []string { return []string{".maestro"} }

func (importer) Import(r io.Reader) (*model.Score, error) { return Import(r) }

// Partial is returned beside a score some of which was not read.
type Partial struct {
	Notes []string
}

func (p *Partial) Error() string {
	if len(p.Notes) == 1 {
		return "maestro: " + p.Notes[0]
	}
	return fmt.Sprintf("maestro: %d things in the file were not read", len(p.Notes))
}

func (p *Partial) Partial()          {}
func (p *Partial) Details() []string { return p.Notes }

// ticksPerQuarter is Maestro's grid.
const ticksPerQuarter = 960

// obj is a JSON object as read; every access says what it expected.
type obj map[string]any

func (o obj) str(k string) string  { s, _ := o[k].(string); return s }
func (o obj) num(k string) float64 { f, _ := o[k].(float64); return f }
func (o obj) int(k string) int     { return int(o.num(k)) }
func (o obj) flag(k string) bool   { b, _ := o[k].(bool); return b }
func (o obj) has(k string) bool    { _, ok := o[k]; return ok }
func (o obj) child(k string) obj   { m, _ := o[k].(map[string]any); return m }
func (o obj) list(k string) []any  { l, _ := o[k].([]any); return l }
func (o obj) objs(k string) []obj  { return objs(o.list(k)) }
func objs(l []any) []obj {
	var out []obj
	for _, v := range l {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

type builder struct {
	missed map[string]int
	// upright is the text styles that are not italic, by id: words set in
	// one are plain words rather than an expression.
	upright map[string]bool
}

func (b *builder) miss(what string) { b.missed[what]++ }

// unknown says what an object holds besides the keys known for it.
func (b *builder) unknown(o obj, where string, known ...string) {
	k := map[string]bool{}
	for _, s := range known {
		k[s] = true
	}
	for key := range o {
		if !k[key] {
			b.miss(fmt.Sprintf("%q in %s", key, where))
		}
	}
}

func (b *builder) report() []string {
	var keys []string
	for k := range b.missed {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		if n := b.missed[k]; n == 1 {
			out = append(out, "one "+k+" was not read")
		} else {
			out = append(out, fmt.Sprintf("%s was not read, %d times", k, n))
		}
	}
	return out
}

// Import reads a Maestro file into a score.
func Import(r io.Reader) (*model.Score, error) {
	var root obj
	if err := json.NewDecoder(r).Decode(&root); err != nil {
		return nil, fmt.Errorf("maestro: this is not a Maestro score: %w", err)
	}
	if root == nil || root.list("staves") == nil {
		return nil, fmt.Errorf("maestro: this is not a Maestro score: it has no staves")
	}
	b := &builder{missed: map[string]int{}}
	s := b.build(root)
	if notes := b.report(); len(notes) > 0 {
		return s, &Partial{Notes: notes}
	}
	return s, nil
}

// placed is an element with where it starts, for the marks of a measure
// to be hung on by time and the slurs by id.
type placed struct {
	at    int // ticks from the start of the piece
	layer int
	el    model.Element
}

func (b *builder) build(root obj) *model.Score {
	// The page's own settings, the playback style and the text styles are
	// how Maestro sets things out; gscore sets them out its own way.
	b.unknown(root, "the score", "title", "subtitle", "composer", "lyricist", "arranger", "copyright",
		"key", "time", "tempo", "hidesStartMetronome", "systemTexts", "slurs", "staves",
		"pageFormat", "playbackStyle", "textStyles")

	b.upright = map[string]bool{}
	for _, ts := range root.objs("textStyles") {
		b.unknown(ts, "a text style", "id", "name", "italic")
		if !ts.flag("italic") {
			b.upright[ts.str("id")] = true
		}
	}

	s := &model.Score{}
	s.Identity.Title = root.str("title")
	s.Identity.Subtitle = root.str("subtitle")
	s.Identity.Composer = root.str("composer")
	s.Identity.Lyricist = root.str("lyricist")
	s.Identity.Arranger = root.str("arranger")
	s.Identity.Copyright = root.str("copyright")

	key := model.KeySignature{Fifths: root.child("key").int("fifths"), Mode: model.Major}
	time := model.TimeSignature{Beats: 4, BeatValue: 4}
	if t := root.child("time"); t != nil && t.int("beats") > 0 && t.int("beatType") > 0 {
		time = model.TimeSignature{Beats: t.int("beats"), BeatValue: t.int("beatType")}
	}
	bpm := int(root.num("tempo") + 0.5)
	if bpm <= 0 {
		bpm = 120
	}
	s.Tempo = model.Tempo{BPM: bpm, Unit: model.Duration{Num: 1, Den: 4}, Silent: root.flag("hidesStartMetronome")}
	barTicks := time.Beats * 4 * ticksPerQuarter / time.BeatValue

	byID := map[string]*model.Marks{}
	staves := root.objs("staves")
	for i, st := range staves {
		p, ids := b.staff(st, key, time, barTicks)
		for id, mk := range ids {
			byID[id] = mk
		}
		s.Parts = append(s.Parts, p)
		if st.flag("bracedWithNext") && i+1 < len(staves) {
			s.Groups = append(s.Groups, model.StaffGroup{
				First: i, Last: i + 1, Symbol: model.GroupBrace, Barlines: true, Name: p.Name,
			})
		}
	}

	for _, sl := range root.objs("slurs") {
		b.unknown(sl, "a slur", "start", "end")
		from, to := byID[sl.str("start")], byID[sl.str("end")]
		if from == nil || to == nil {
			b.miss("slur whose notes are not in the score")
			continue
		}
		from.SlurStart++
		to.SlurStop++
	}

	for _, t := range root.objs("systemTexts") {
		b.systemText(s, t)
	}
	if len(s.Parts) == 0 {
		s.Parts = []*model.Part{{Key: key, Time: time, Measures: []*model.Measure{model.NewMeasure()}}}
	}
	s.Normalise()
	return s
}

// systemText is words over the whole score: a tempo, mostly.
func (b *builder) systemText(s *model.Score, t obj) {
	b.unknown(t, "a text over the system", "kind", "measure", "tick", "text")
	text := strings.TrimSpace(t.str("text"))
	if text == "" {
		return
	}
	at := t.int("measure")
	if len(s.Parts) == 0 || at < 0 || at >= len(s.Parts[0].Measures) {
		b.miss("text over the system past the end of the score")
		return
	}
	if t.str("kind") == "tempo" {
		if at == 0 && t.int("tick") == 0 {
			s.Tempo.Text = text
			return
		}
		tp := s.TempoAt(at)
		tp.Text, tp.Silent = text, true
		s.Parts[0].Measures[at].Tempo = &tp
		return
	}
	m := s.Parts[0].Measures[at]
	if mk := marksAt(m, t.int("tick")); mk != nil {
		mk.Texts = append(mk.Texts, model.TextMark{Text: text, Style: model.TextDirection})
	}
}

// staff reads one staff into a part, and hands back the marks of every
// element by its id, for the slurs.
func (b *builder) staff(st obj, key model.KeySignature, time model.TimeSignature, barTicks int) (*model.Part, map[string]*model.Marks) {
	b.unknown(st, "a staff", "name", "clef", "family", "id", "measures", "midiProgram", "bracedWithNext")
	p := &model.Part{Name: st.str("name"), Key: key, Time: time}
	p.Clef = b.clef(st.str("clef"))
	program := st.int("midiProgram")
	p.Instrument = model.Instrument(program)
	if sound, ok := model.SoundForInstrument(p.Instrument); ok {
		p.Sound = sound
	}

	ids := map[string]*model.Marks{}
	var all []placed
	type spanner struct {
		kind     string
		from, to int
		data     obj
	}
	var spans []spanner
	type atTick struct {
		at   int
		data obj
		kind string
	}
	var points []atTick

	for mi, m := range st.objs("measures") {
		b.unknown(m, "a measure", "layers", "clef", "midClefs", "dynamics", "texts",
			"hairpins", "octaves", "pedals")
		start := mi * barTicks
		meas := &model.Measure{}
		if c := m.str("clef"); c != "" {
			cl := b.clef(c)
			if mi == 0 {
				p.Clef = cl
			} else {
				meas.Clef = &cl
			}
		}
		for li, layer := range m.list("layers") {
			elems, _ := layer.([]any)
			v := &model.Voice{}
			at := start
			var tupletRun []*model.Marks
			closeTuplet := func() {
				if len(tupletRun) > 0 {
					tupletRun[len(tupletRun)-1].Tuplet.Stop = true
				}
				tupletRun = nil
			}
			for _, e := range objs(elems) {
				el, mk, dur, id := b.element(e)
				if el == nil {
					continue
				}
				if tu := e.child("tuplet"); tu != nil {
					if tu.flag("isStart") {
						closeTuplet()
					}
					mk.Tuplet = &model.Tuplet{
						Actual: tu.int("actual"), Normal: tu.int("normal"),
						Start: tu.flag("isStart"), Hidden: tu.flag("hidesNumber"),
					}
					tupletRun = append(tupletRun, mk)
				} else {
					closeTuplet()
				}
				if id != "" {
					ids[id] = mk
				}
				v.Elements = append(v.Elements, el)
				all = append(all, placed{at: at, layer: li, el: el})
				at += ticksOf(dur)
			}
			closeTuplet()
			if len(v.Elements) == 0 {
				if li > 0 {
					continue
				}
				// A layer with nothing in it is a bar of rest.
				r := &model.Rest{Dur: time.BarDuration()}
				v.Elements = []model.Element{r}
				all = append(all, placed{at: start, layer: li, el: r})
			}
			meas.Voices = append(meas.Voices, v)
		}
		if len(meas.Voices) == 0 {
			r := &model.Rest{Dur: time.BarDuration()}
			meas.Voices = []*model.Voice{{Elements: []model.Element{r}}}
			all = append(all, placed{at: start, el: r})
		}
		p.Measures = append(p.Measures, meas)

		for _, kind := range []string{"hairpins", "octaves", "pedals"} {
			for _, d := range m.objs(kind) {
				spans = append(spans, spanner{kind: kind, from: start + d.int("tick"),
					to: start + d.int("tick") + d.int("ticks"), data: d})
			}
		}
		for _, kind := range []string{"midClefs", "dynamics", "texts"} {
			for _, d := range m.objs(kind) {
				points = append(points, atTick{at: start + d.int("tick"), data: d, kind: kind})
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].layer != all[j].layer {
			return all[i].layer < all[j].layer
		}
		return all[i].at < all[j].at
	})

	// The octave lines first: they move the notes under them to where
	// they are written.
	for _, sp := range spans {
		if sp.kind != "octaves" {
			continue
		}
		b.unknown(sp.data, "an octave line", "kind", "tick", "ticks")
		amount := 0
		switch sp.data.str("kind") {
		case "octaveUp":
			amount = 1
		case "octaveDown":
			amount = -1
		case "twoOctavesUp":
			amount = 2
		case "twoOctavesDown":
			amount = -2
		default:
			b.miss("octave line of the kind " + sp.data.str("kind"))
			continue
		}
		var under []placed
		for _, pl := range all {
			if pl.at >= sp.from && pl.at < sp.to {
				under = append(under, pl)
				for _, n := range notesOf(pl.el) {
					n.Pitch.Octave -= amount
				}
			}
		}
		first, last := firstAndLast(under)
		if first == nil {
			continue
		}
		first.Octave = &model.OctaveShift{Amount: amount, Start: true}
		if last != first {
			last.Octave = &model.OctaveShift{Amount: amount}
		}
		last.Octave.Stop = true
	}

	for _, sp := range spans {
		switch sp.kind {
		case "hairpins":
			b.unknown(sp.data, "a hairpin", "kind", "tick", "ticks")
			kind := model.Crescendo
			switch sp.data.str("kind") {
			case "crescendo":
			case "diminuendo", "decrescendo":
				kind = model.Diminuendo
			default:
				b.miss("hairpin of the kind " + sp.data.str("kind"))
				continue
			}
			first, last := firstAndLast(between(all, sp.from, sp.to))
			if first == nil {
				continue
			}
			if first == last {
				first.Hairpin = &model.Hairpin{Kind: kind, Start: true, Stop: true, Alone: true}
				continue
			}
			first.Hairpin = &model.Hairpin{Kind: kind, Start: true}
			last.Hairpin = &model.Hairpin{Kind: kind, Stop: true}
		case "pedals":
			b.unknown(sp.data, "a pedal", "style", "tick", "ticks")
			words := sp.data.str("style") == "text"
			first, last := firstAndLast(between(all, sp.from, sp.to))
			if first == nil {
				continue
			}
			if first == last {
				first.Pedal = &model.PedalMark{Start: true, Stop: true, Text: words}
				continue
			}
			first.Pedal = &model.PedalMark{Start: true, Text: words}
			last.Pedal = &model.PedalMark{Stop: true, Text: words}
		}
	}

	for _, pt := range points {
		mk := marksOf(at(all, pt.at))
		if mk == nil {
			continue
		}
		place := model.PlacementBelow
		if pt.data.flag("above") {
			place = model.PlacementAbove
		}
		switch pt.kind {
		case "midClefs":
			b.unknown(pt.data, "a clef in a measure", "clef", "tick")
			c := b.clef(pt.data.str("clef"))
			mk.Clef = &c
		case "dynamics":
			b.unknown(pt.data, "a dynamic", "marking", "tick", "above")
			d, ok := model.DynamicFromName(pt.data.str("marking"))
			if !ok {
				b.miss("dynamic " + pt.data.str("marking"))
				continue
			}
			mk.Dynamic = d
		case "texts":
			b.unknown(pt.data, "a text", "text", "tick", "above", "styleID")
			// Maestro's words under a staff are italic unless their style
			// says otherwise, as an expression is.
			style := model.TextExpression
			if b.upright[pt.data.str("styleID")] {
				style = model.TextPlain
			}
			if t := strings.TrimSpace(pt.data.str("text")); t != "" {
				mk.Texts = append(mk.Texts, model.TextMark{Text: t, Style: style, Placement: place})
			}
		}
	}
	tieUp(all)
	return p, ids
}

// element reads one note, chord or rest, and says how long it lasts.
func (b *builder) element(e obj) (model.Element, *model.Marks, model.Duration, string) {
	b.unknown(e, "a note", "duration", "id", "pitches", "tiedToNext", "tuplet", "beam",
		"articulations", "hidden", "arpeggio", "crossStaff")
	written, ok := value(e.child("duration"))
	if !ok {
		b.miss("note of a length not known")
		return nil, nil, model.Duration{}, ""
	}
	dur := written
	if tu := e.child("tuplet"); tu != nil && tu.int("actual") > 0 && tu.int("normal") > 0 {
		dur = written.Scale(tu.int("normal"), tu.int("actual"))
	}

	var notes []*model.Note
	var fingers []string
	for _, p := range e.objs("pitches") {
		b.unknown(p, "a pitch", "step", "octave", "alter", "fingering")
		step := p.int("step")
		if step < 0 || step > 6 {
			b.miss("pitch on a step not known")
			continue
		}
		n := &model.Note{
			Pitch: model.Pitch{Step: model.Step(step), Octave: p.int("octave"), Alter: p.int("alter")},
			Dur:   dur,
		}
		n.TieStart = e.flag("tiedToNext")
		notes = append(notes, n)
		fingers = append(fingers, p.child("fingering").str("finger"))
	}
	// Lowest first, the fingerings with them.
	order := make([]int, len(notes))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return notes[order[i]].Pitch.MIDI() < notes[order[j]].Pitch.MIDI() })
	sorted, fingered := make([]*model.Note, len(notes)), false
	sortedFingers := make([]string, len(notes))
	for i, k := range order {
		sorted[i], sortedFingers[i] = notes[k], fingers[k]
		fingered = fingered || fingers[k] != ""
	}

	var el model.Element
	var mk *model.Marks
	switch len(sorted) {
	case 0:
		r := &model.Rest{Dur: dur, Hidden: e.flag("hidden")}
		el, mk = r, &r.Marks
	case 1:
		el, mk = sorted[0], &sorted[0].Marks
	default:
		c := &model.Chord{Notes: sorted, Dur: dur}
		el, mk = c, &c.Marks
		if e.flag("arpeggio") {
			c.Arpeggio = &model.Arpeggio{}
		}
	}
	if fingered {
		mk.Fingering = sortedFingers
	}
	if len(sorted) > 0 && e.flag("hidden") {
		mk.Hidden = true
	}
	switch e.int("crossStaff") {
	case -1:
		mk.Cross = model.OnStaffAbove
	case 1:
		mk.Cross = model.OnStaffBelow
	}
	for _, a := range e.list("articulations") {
		name, _ := a.(string)
		if art, ok := articulations[name]; ok {
			mk.Articulations = append(mk.Articulations, art)
		} else {
			b.miss("articulation " + name)
		}
	}
	// Beams are left to the engraver, which groups by the beat as Maestro
	// does; "join" is Maestro carrying one across a beat, and is the one
	// thing it says about beams.
	if bm := e.str("beam"); bm != "" && bm != "join" {
		b.miss("beam " + bm)
	}
	return el, mk, dur, e.str("id")
}

var articulations = map[string]model.Articulation{
	"staccato": model.Staccato, "accent": model.Accent, "tenuto": model.Tenuto, "marcato": model.Marcato,
	"staccatissimo": model.Staccatissimo, "fermata": model.Fermata,
}

// value is a written length: the note counted from the whole, and its
// dots.
func value(d obj) (model.Duration, bool) {
	v, dots := d.int("value"), d.int("dots")
	if v < 1 || v > 8 || dots < 0 || dots > 3 {
		return model.Duration{}, false
	}
	out := model.Duration{Num: 1, Den: 1 << (v - 1)}
	add := out
	for i := 0; i < dots; i++ {
		add = add.Scale(1, 2)
		out = out.Add(add)
	}
	return out.Reduced(), true
}

func ticksOf(d model.Duration) int {
	if d.Den == 0 {
		return 0
	}
	return d.Num * 4 * ticksPerQuarter / d.Den
}

func (b *builder) clef(name string) model.Clef {
	switch name {
	case "treble", "":
		return model.Treble
	case "bass":
		return model.Bass
	case "alto":
		return model.Alto
	case "tenor":
		return model.Tenor
	case "percussion":
		return model.Percussion
	}
	b.miss("clef " + name)
	return model.Treble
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

func notesOf(el model.Element) []*model.Note {
	switch e := el.(type) {
	case *model.Note:
		return []*model.Note{e}
	case *model.Chord:
		return e.Notes
	}
	return nil
}

// between is the first layer's elements starting in [from, to), or the
// element sounding at from where none starts there.
func between(all []placed, from, to int) []placed {
	var out []placed
	for _, pl := range all {
		if pl.layer == 0 && pl.at >= from && pl.at < to {
			out = append(out, pl)
		}
	}
	if len(out) == 0 {
		if pl := at(all, from); pl != nil {
			out = append(out, placed{el: pl})
		}
	}
	return out
}

func firstAndLast(ps []placed) (*model.Marks, *model.Marks) {
	if len(ps) == 0 {
		return nil, nil
	}
	return marksOf(ps[0].el), marksOf(ps[len(ps)-1].el)
}

// at is the first layer's element at a tick: the one starting there, or
// failing that the one sounding then.
func at(all []placed, tick int) model.Element {
	var best model.Element
	for _, pl := range all {
		if pl.layer != 0 {
			continue
		}
		if pl.at == tick {
			return pl.el
		}
		if pl.at < tick {
			best = pl.el
		}
	}
	return best
}

// marksAt is the marks of the element of a measure's first voice at a tick
// from the start of the measure.
func marksAt(m *model.Measure, tick int) *model.Marks {
	if len(m.Voices) == 0 {
		return nil
	}
	at := 0
	var best model.Element
	for _, el := range m.Voices[0].Elements {
		if at > tick {
			break
		}
		best = el
		at += ticksOf(el.Duration())
	}
	return marksOf(best)
}

// tieUp closes each tie on the next note of the same pitch in its layer.
func tieUp(all []placed) {
	for i, pl := range all {
		for _, n := range notesOf(pl.el) {
			if !n.TieStart {
				continue
			}
			for _, next := range all[i+1:] {
				if next.layer != pl.layer || next.at <= pl.at {
					continue
				}
				for _, m := range notesOf(next.el) {
					if m.Pitch.MIDI() == n.Pitch.MIDI() {
						m.TieStop = true
					}
				}
				break
			}
		}
	}
}
