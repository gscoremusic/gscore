/*
 * powertab.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Power Tab Editor 1.7 files (.ptb), read into a score.
 *
 * Power Tab lays a song out the way it is drawn. A score is a list of
 * systems, the lines of music on the page; a system holds staves, and a
 * staff holds two voices of positions — numbered columns, each a chord, a
 * note or a rest. Barlines stand between positions, and carry the key and
 * the meter of the bar after them. Everything above the staff — tempo marks,
 * dynamics, endings, the guitar playing on a staff — is kept in lists of its
 * own and placed by system and position.
 *
 * gscore has bars and parts instead, so this reads each system bar by bar
 * and gives each staff of a score a part of its own, with the rhythm slashes
 * on one more over them (see slashes.go) and the words placed freely on the
 * page put on the bars they stand over (see texts.go). A file holds two
 * scores, the guitars' and the bass's; the bass score's staves come after
 * the guitars' when it has any music in it.
 *
 * Nothing that is read is refused. What the file has that gscore cannot
 * hold is counted and said, and a file that stops short is read as far as
 * it goes.
 */

package powertab

import (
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

func (importer) Name() string { return "Power Tab" }

func (importer) Extensions() []string { return []string{".ptb"} }

func (importer) Import(r io.Reader) (*model.Score, error) { return Import(r) }

// Partial is returned beside a score some of which was not read.
type Partial struct {
	Notes []string
}

func (p *Partial) Error() string {
	if len(p.Notes) == 1 {
		return "powertab: " + p.Notes[0]
	}
	return fmt.Sprintf("powertab: %d things in the file were not read", len(p.Notes))
}

func (p *Partial) Partial()          {}
func (p *Partial) Details() []string { return p.Notes }

// Import reads a Power Tab file into a score.
func Import(r io.Reader) (*model.Score, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("powertab: %w", err)
	}
	d, perr := parse(b)
	if d == nil {
		return nil, fmt.Errorf("powertab: %w", perr)
	}
	bd := &builder{doc: d, missed: map[string]int{}}
	s := bd.build()
	notes := bd.report()
	if perr != nil {
		notes = append([]string{fmt.Sprintf("%v; the rest was not read", perr)}, notes...)
	}
	if len(notes) > 0 {
		return s, &Partial{Notes: notes}
	}
	return s, nil
}

type builder struct {
	doc    *document
	missed map[string]int
	// slashAt is the staff the rhythm slashes of the score being read are
	// on, or -1 where it has none.
	slashAt int
}

// miss counts something the model has no place for, named in the singular
// and the plural.
func (b *builder) miss(one, many string) { b.missed[one+"\x00"+many]++ }

func (b *builder) report() []string {
	var keys []string
	for k := range b.missed {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		one, many, _ := strings.Cut(k, "\x00")
		if n := b.missed[k]; n == 1 {
			out = append(out, "one "+one+" was not read")
		} else {
			out = append(out, fmt.Sprintf("%d %s were not read", n, many))
		}
	}
	return out
}

func (b *builder) build() *model.Score {
	h := b.doc.header
	s := &model.Score{Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}}}
	s.Identity.Title = strings.TrimSpace(h.title)
	s.Identity.Subtitle = strings.TrimSpace(h.subtitle)
	if s.Identity.Subtitle == "" {
		s.Identity.Subtitle = strings.TrimSpace(h.artist)
	}
	s.Identity.Composer = strings.TrimSpace(h.composer)
	s.Identity.Lyricist = strings.TrimSpace(h.lyricist)
	s.Identity.Arranger = strings.TrimSpace(h.arranger)
	s.Identity.Copyright = strings.TrimSpace(h.copyright)

	first := true
	for i := range b.doc.scores {
		sc := &b.doc.scores[i]
		if !hasMusic(sc) && !hasSlashes(sc) {
			continue
		}
		parts := b.score(sc, s, first)
		s.Parts = append(s.Parts, parts...)
		first = false
	}
	if len(s.Parts) == 0 {
		s.Parts = []*model.Part{{Clef: model.Treble8vb,
			Time:     model.TimeSignature{Beats: 4, BeatValue: 4},
			Measures: []*model.Measure{model.NewMeasure()}}}
	}
	// Two scores of a file need not have as many bars as each other: the
	// bass score is often shorter. The shorter is filled out with rests.
	most := 0
	for _, p := range s.Parts {
		most = max(most, len(p.Measures))
	}
	for _, p := range s.Parts {
		for len(p.Measures) < most {
			m := model.NewMeasure()
			t := p.TimeAt(len(p.Measures) - 1)
			m.Voices[0].Elements = []model.Element{&model.Rest{Dur: t.BarDuration()}}
			p.Measures = append(p.Measures, m)
		}
	}
	s.Normalise()
	return s
}

// hasMusic says a score plays a note anywhere. The bass score of most
// files is there and silent: empty, or a line of rests the length of the
// song.
func hasMusic(sc *score) bool {
	for _, sy := range sc.systems {
		for _, st := range sy.staves {
			for _, v := range st.voices {
				for _, p := range v {
					if len(p.notes) > 0 && p.data&posRest == 0 {
						return true
					}
				}
			}
		}
	}
	return false
}

// bar is one bar of a system: the positions after the barline that opens
// it and before the one that closes it.
type bar struct {
	sys      int
	from, to int // positions strictly between these belong to it; from is -1 for the first
	left     barline
	right    barline
	repeat   int // how many bars it stands for: more than one for a multibar rest
	measures []int
}

// staffState is what carries from bar to bar on one staff.
type staffState struct {
	part *model.Part
	// byChange says more than one set of guitars plays on the staff, so
	// that each is named where it comes in; slashes that it is the rhythm
	// slashes' staff.
	byChange, slashes bool
	// last is the note last struck on each string, for a tie to reach back
	// to; pending a note sliding into the next one on its string, waiting
	// to learn which way.
	last, pending map[int]*model.Note
	octave        int
	octaveMarks   *model.Marks
	tuning        []int
	capo          int
	capoSaid      bool
}

// score turns one of the file's two scores into parts, one for each staff.
// The first score that has music carries what belongs to the piece rather
// than to a staff: the tempo, the repeats, the endings and the signs.
func (b *builder) score(sc *score, s *model.Score, main bool) []*model.Part {
	staves := 0
	for _, sy := range sc.systems {
		staves = max(staves, len(sy.staves))
	}
	b.slashAt = b.addSlashStaff(sc, staves)
	bars := b.bars(sc)

	var parts []*model.Part
	var states []*staffState
	for i := 0; i < staves; i++ {
		st := b.staffPart(sc, i, false)
		parts = append(parts, st.part)
		states = append(states, st)
	}
	if b.slashAt >= 0 {
		st := b.staffPart(sc, b.slashAt, true)
		parts = append(parts, st.part)
		states = append(states, st)
	}

	key := model.KeySignature{Mode: model.Major}
	time := model.TimeSignature{Beats: 4, BeatValue: 4}
	if len(bars) > 0 {
		key, time = keyOf(bars[0].left.key), timeOf(bars[0].left.time)
	}
	for _, p := range parts {
		p.Key, p.Time = key, time
	}

	for bi := range bars {
		bb := &bars[bi]
		sy := &sc.systems[bb.sys]
		k, t := keyOf(bb.left.key), timeOf(bb.left.time)
		for r := 0; r < bb.repeat; r++ {
			for pi, st := range states {
				m := model.NewMeasure()
				if r == 0 {
					m = b.measure(st, sy, pi, bb, flats(k))
				} else {
					m.Voices[0].Elements = []model.Element{&model.Rest{Dur: t.BarDuration()}}
				}
				st.part.Measures = append(st.part.Measures, m)
			}
			bb.measures = append(bb.measures, len(parts[0].Measures)-1)
		}

		// The signs at the head of the bar, on every staff of the score.
		at := bb.measures[0]
		for _, p := range parts {
			m := p.Measures[at]
			if at > 0 && k != key {
				kk := k
				m.Key = &kk
			}
			if at > 0 && t != time {
				tt := t
				m.Time = &tt
			}
		}
		key, time = k, t
	}

	// The staff the piece's own marks and the chord names go on: the first
	// that has music in it.
	lead := 0
	for i := range parts {
		if hasNotes(parts[i]) {
			lead = i
			break
		}
	}
	b.barlines(sc, bars, parts)
	if main {
		b.pieceMarks(sc, s, bars, parts, lead)
	}
	b.chords(sc, bars, parts, lead)
	b.dynamics(sc, bars, parts)
	b.texts(sc, bars, parts, lead)
	b.guitarTexts(sc, bars, parts, states)
	for _, st := range states {
		closeOctave(st)
		if n := len(st.part.Measures); n > 0 && st.part.Measures[n-1].RightBarline == model.BarSingle {
			st.part.Measures[n-1].RightBarline = model.BarFinal
		}
	}
	// A staff that never plays a note is a second staff the transcriber
	// set up and did not use: printed, it was a line of whole rests under
	// the whole song.
	//
	// The slashes are drawn over the other staves, and come first.
	var kept []*model.Part
	if b.slashAt >= 0 {
		kept = append(kept, parts[b.slashAt])
	}
	for i, p := range parts {
		if i != b.slashAt && (i == lead || hasNotes(p)) {
			kept = append(kept, p)
		}
	}
	return kept
}

// hasNotes says a part plays anything.
func hasNotes(p *model.Part) bool {
	for _, m := range p.Measures {
		for _, v := range m.Voices {
			for _, el := range v.Elements {
				switch el.(type) {
				case *model.Note, *model.Chord:
					return true
				}
			}
		}
	}
	return false
}

// bars cuts the systems into bars.
func (b *builder) bars(sc *score) []bar {
	var out []bar
	for si := range sc.systems {
		sy := &sc.systems[si]
		lines := append([]barline{}, sy.bars...)
		sort.SliceStable(lines, func(i, j int) bool { return lines[i].position < lines[j].position })
		left := sy.start
		from := -1
		var here []bar
		for _, l := range lines {
			here = append(here, bar{sys: si, from: from, to: l.position, left: left, right: l, repeat: 1})
			left, from = l, l.position
		}
		here = append(here, bar{sys: si, from: from, to: 1 << 20, left: left, right: sy.end, repeat: 1})

		// A barline written after the last note of a system leaves an empty
		// bar behind it, closed by the system's own end: the line it stood
		// for is the end of the bar before.
		if n := len(here); n > 1 && empty(sy, here[n-1]) {
			last := here[n-1]
			here = here[:n-1]
			if last.right.kind != barSingle || last.right.repeats > 0 {
				here[n-2].right = last.right
			}
		}
		for i := range here {
			here[i].repeat = multibar(sy, here[i])
		}
		out = append(out, here...)
	}
	return out
}

func inBar(p int, bb bar) bool { return p > bb.from && p < bb.to }

func empty(sy *system, bb bar) bool {
	for _, st := range sy.staves {
		for _, v := range st.voices {
			for _, p := range v {
				if inBar(p.position, bb) {
					return false
				}
			}
		}
	}
	return true
}

// multibar is how many bars of rest a bar stands for.
func multibar(sy *system, bb bar) int {
	n := 1
	for _, st := range sy.staves {
		for _, v := range st.voices {
			for _, p := range v {
				if inBar(p.position, bb) && p.multibar > n && len(p.notes) == 0 {
					n = p.multibar
				}
			}
		}
	}
	return n
}

// staffPart is the part one staff of a score is read into: tuned for the
// guitar that first plays on it, and named for it where no other guitar
// ever does. A staff that different guitars take turns on is named for
// its place, and the guitars where each comes in.
func (b *builder) staffPart(sc *score, staff int, slashes bool) *staffState {
	g := b.guitarOn(sc, staff, slashes)
	p := &model.Part{Name: strings.TrimSpace(g.name)}
	// "Untitled" is the name Power Tab gives a guitar nobody named.
	if p.Name == "" || strings.EqualFold(p.Name, "Untitled") {
		p.Name = fmt.Sprintf("Guitar %d", g.number+1)
		if len(g.tuning) > 0 && g.tuning[len(g.tuning)-1] <= bassLimit {
			p.Name = "Bass"
		}
	}
	sets := map[int]bool{}
	for _, gi := range guitarChanges(sc, staff, slashes) {
		sets[guitarsOf(gi, slashes)] = true
	}
	byChange := len(sets) > 1
	if byChange {
		p.Name = fmt.Sprintf("Gtr. %d", staff+1)
	}
	if slashes && (byChange || len(sets) == 0) {
		p.Name = "Rhythm"
	}
	p.Instrument = model.Instrument(g.preset)
	p.Sound = soundOf(g.preset)
	tab := &model.Tablature{Frets: 24}
	bass := false
	for _, open := range g.tuning {
		// A capo is a new nut: every open string sounds that much higher,
		// and the frets are counted from it.
		tab.Strings = append(tab.Strings, pitchFromMIDI(open+g.capo, false))
		if open <= bassLimit {
			bass = true
		}
	}
	p.Tab = tab
	p.Clef = model.Treble8vb
	if bass {
		p.Clef = model.Bass
	}
	return &staffState{
		part: p, last: map[int]*model.Note{}, pending: map[int]*model.Note{},
		tuning: g.tuning, capo: g.capo, byChange: byChange, slashes: slashes,
	}
}

// bassLimit is the open string below which a staff is in the bass clef: a
// guitar's bottom E is 40, a bass's top G is 43.
const bassLimit = 34

// guitarOn is the guitar first set to play on a staff, or on the slashes.
// A guitar that comes in later on the same staff is played on the first
// one's strings, and said so. With no guitar set at all, the staff is the
// guitar of its number.
func (b *builder) guitarOn(sc *score, staff int, slashes bool) guitar {
	byNumber := func(n int) (guitar, bool) {
		for _, g := range sc.guitars {
			if g.number == n {
				return g, true
			}
		}
		return guitar{}, false
	}
	first := -1
	var g guitar
	for _, gi := range guitarChanges(sc, staff, slashes) {
		set := guitarsOf(gi, slashes)
		for n := 0; n < 8; n++ {
			if set&(1<<n) == 0 {
				continue
			}
			if first < 0 {
				first = n
				g, _ = byNumber(n)
			} else if other, ok := byNumber(n); ok && n != first && !sameStrings(g, other) {
				// Only where it matters: a guitar coming in on the same
				// strings as the one before plays the same frets.
				b.miss("change on a staff to a guitar tuned otherwise (the staff keeps the first guitar's tuning)",
					"changes on a staff to a guitar tuned otherwise (each staff keeps its first guitar's tuning)")
			}
			break
		}
	}
	if first < 0 && !slashes {
		first = staff
	}
	if found, ok := byNumber(first); ok {
		return found
	}
	if len(sc.guitars) > 0 {
		return sc.guitars[0]
	}
	return guitar{name: "Guitar", preset: 25, tuning: []int{64, 59, 55, 50, 45, 40}}
}

// sameStrings says two guitars sound the same frets the same: the same
// tuning and the same capo.
func sameStrings(a, b guitar) bool {
	if a.capo != b.capo || len(a.tuning) != len(b.tuning) {
		return false
	}
	for i := range a.tuning {
		if a.tuning[i] != b.tuning[i] {
			return false
		}
	}
	return true
}

// soundOf is the sound a General MIDI program is played with.
func soundOf(program int) string {
	if sound, ok := model.SoundForInstrument(model.Instrument(program)); ok {
		return sound
	}
	switch {
	case program == 24:
		return "pluck.guitar.nylon-string"
	case program == 25:
		return "pluck.guitar.steel-string"
	case program >= 26 && program <= 31:
		return "pluck.guitar.electric"
	case program == 32:
		return "pluck.bass.acoustic"
	case program == 35:
		return "pluck.bass.fretless"
	case program >= 33 && program <= 39:
		return "pluck.bass.electric"
	}
	return ""
}

// keyOf is a key signature as a barline stores it: the sharps one to seven,
// the flats eight to fourteen, and a bit for minor.
func keyOf(k int) model.KeySignature {
	n := k & 0x0f
	f := 0
	switch {
	case n >= 1 && n <= 7:
		f = n
	case n >= 8 && n <= 14:
		f = -(n - 7)
	}
	mode := model.Major
	if k&0x40 != 0 {
		mode = model.Minor
	}
	return model.KeySignature{Fifths: f, Mode: mode}
}

// timeOf is a meter as a barline stores it: the beats less one in the top
// five bits, the power of two that is the beat in the three under them.
func timeOf(t uint32) model.TimeSignature {
	beats := int((t>>27)&0x1f) + 1
	value := 1 << ((t >> 24) & 0x7)
	ts := model.TimeSignature{Beats: beats, BeatValue: value}
	switch {
	case t&0x400000 != 0 && beats == 4 && value == 4:
		ts.Symbol = model.TimeCommon
	case t&0x800000 != 0 && beats == 2 && value == 2:
		ts.Symbol = model.TimeCut
	}
	return ts
}

func flats(k model.KeySignature) bool { return k.Fifths < 0 }

// The position flags.
const (
	posDotted       = 0x01
	posDoubleDotted = 0x02
	posRest         = 0x04
	posVibrato      = 0x08
	posWideVibrato  = 0x10
	posArpeggioUp   = 0x20
	posArpeggioDown = 0x40
	posPickUp       = 0x80
	posPickDown     = 0x100
	posStaccato     = 0x200
	posAccent       = 0x400
	posHeavyAccent  = 0x800
	posTremolo      = 0x1000
	posPalmMute     = 0x2000
	posTap          = 0x4000
	posGrace        = 0x10000
	posLetRing      = 0x80000
	posFermata      = 0x100000
	posTupletStart  = 0x200000
	posTupletEnd    = 0x800000
)

// The note flags.
const (
	noteTied            = 0x01
	noteMuted           = 0x02
	noteHammerOn        = 0x08
	notePullOff         = 0x10
	noteNaturalHarmonic = 0x40
	noteGhost           = 0x80
	note8va             = 0x100
	note15ma            = 0x200
	note8vb             = 0x400
	note15mb            = 0x800
)

// written is a position's written length, and its tuplet where it is in
// one.
func written(p position) (dur model.Duration, actual, normal int) {
	v := int(p.data >> 24)
	if v <= 0 || v > 64 || v&(v-1) != 0 {
		return model.Duration{Num: 0, Den: 1}, 0, 0
	}
	dur = model.Duration{Num: 1, Den: v}
	switch {
	case p.data&posDotted != 0:
		dur = dur.Scale(3, 2)
	case p.data&posDoubleDotted != 0:
		dur = dur.Scale(7, 4)
	}
	played := ((p.beaming & 0x78) >> 3) + 1
	over := (p.beaming & 0x07) + 1
	if played > 1 && over > 1 && played != over {
		actual, normal = played, over
	}
	return dur.Reduced(), actual, normal
}

// measure reads one bar of one staff.
func (b *builder) measure(st *staffState, sy *system, staff int, bb *bar, flat bool) *model.Measure {
	m := model.NewMeasure()
	if staff >= len(sy.staves) {
		m.Voices[0].Elements = []model.Element{&model.Rest{Dur: timeOf(bb.left.time).BarDuration()}}
		return m
	}
	stf := &sy.staves[staff]
	m.Voices = nil
	for vi, positions := range stf.voices {
		v := &model.Voice{}
		b.voice(st, v, positions, bb, flat)
		if vi > 0 && len(v.Elements) == 0 {
			continue
		}
		m.Voices = append(m.Voices, v)
	}
	whole := timeOf(bb.left.time).BarDuration()
	if len(m.Voices[0].Elements) == 0 {
		// A bar the file left empty is a bar of rest.
		m.Voices[0].Elements = []model.Element{&model.Rest{Dur: whole}}
	}
	// A whole rest alone in a bar is the bar's rest, whatever its meter:
	// that is how it is written in three-four as much as in four-four.
	for _, v := range m.Voices {
		if len(v.Elements) != 1 {
			continue
		}
		if r, ok := v.Elements[0].(*model.Rest); ok && r.Dur.Cmp(model.Duration{Num: 1, Den: 1}) == 0 && r.Marks.Tuplet == nil {
			r.Dur = whole
		}
	}
	if st.capo > 0 && !st.capoSaid {
		if mk := firstMarks(m); mk != nil {
			mk.Texts = append(mk.Texts, model.TextMark{Text: fmt.Sprintf("Capo %d", st.capo), Style: model.TextTechnique})
			st.capoSaid = true
		}
	}
	return m
}

// firstMarks is the marks of the first element of a bar.
func firstMarks(m *model.Measure) *model.Marks {
	if len(m.Voices) == 0 || len(m.Voices[0].Elements) == 0 {
		return nil
	}
	return marksOf(m.Voices[0].Elements[0])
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

// placed is an element of a bar with the position it was read from, so
// that what is placed by position — a chord name, a dynamic — can find it.
type placed struct {
	position int
	el       model.Element
}

// voice reads one voice of one bar.
func (b *builder) voice(st *staffState, v *model.Voice, positions []position, bb *bar, flat bool) {
	var graces []*model.Note
	var run []*model.Marks
	figure := 0
	closeRun := func() {
		if len(run) > 0 {
			run[0].Tuplet.Start = true
			run[len(run)-1].Tuplet.Stop = true
		}
		run, figure = nil, 0
	}
	var runWritten, runShortest model.Duration

	for _, p := range positions {
		if !inBar(p.position, *bb) || p.multibar > 1 && len(p.notes) == 0 {
			continue
		}
		dur, actual, normal := written(p)
		if dur.IsZero() {
			b.miss("note with no length", "notes with no length")
			continue
		}
		sounding := dur
		if actual > 0 {
			sounding = dur.Scale(normal, actual)
		}

		if p.data&posGrace != 0 && len(p.notes) > 0 {
			for _, n := range p.notes {
				if g := b.note(st, p, n, model.Duration{Num: 1, Den: 16}, flat); g != nil {
					graces = append(graces, g)
				}
			}
			continue
		}

		var el model.Element
		var mk *model.Marks
		if p.slash && p.data&posRest == 0 {
			// A beat of a chord with no notes known for it: rhythm, on the
			// middle line, and not played.
			n := &model.Note{Dur: sounding, Pitch: middleLine(st.part.Clef), Head: model.HeadSlash}
			el, mk = n, &n.Marks
		} else if p.data&posRest != 0 || len(p.notes) == 0 {
			r := &model.Rest{Dur: sounding}
			el, mk = r, &r.Marks
		} else {
			var notes []*model.Note
			for _, n := range p.notes {
				if out := b.note(st, p, n, sounding, flat); out != nil {
					notes = append(notes, out)
				}
			}
			switch len(notes) {
			case 0:
				r := &model.Rest{Dur: sounding}
				el, mk = r, &r.Marks
			case 1:
				el, mk = notes[0], &notes[0].Marks
			default:
				sort.SliceStable(notes, func(i, j int) bool {
					return notes[i].Pitch.MIDI() < notes[j].Pitch.MIDI()
				})
				c := &model.Chord{Notes: notes, Dur: sounding}
				el, mk = c, &c.Marks
			}
			if len(graces) > 0 {
				mk.Grace = &model.GraceGroup{Notes: graces, Slashed: true}
				graces = nil
			}
		}
		b.positionMarks(p, el, mk)
		b.octave(st, p, mk)

		// The tuplet: by the file's own start and end where it gives them,
		// and otherwise closed when the written lengths add up to the
		// figure's worth of the shortest note in it.
		if actual > 0 {
			key := actual*100 + normal
			if figure != key || p.data&posTupletStart != 0 && len(run) > 0 {
				closeRun()
				figure = key
				runWritten, runShortest = model.Duration{Num: 0, Den: 1}, model.Duration{}
			}
			mk.Tuplet = &model.Tuplet{Actual: actual, Normal: normal}
			run = append(run, mk)
			runWritten = runWritten.Add(dur)
			if runShortest.IsZero() || dur.Cmp(runShortest) < 0 {
				runShortest = dur
			}
			if p.data&posTupletEnd != 0 || runWritten.Cmp(runShortest.Scale(actual, 1)) >= 0 {
				closeRun()
			}
		} else {
			closeRun()
		}
		v.Elements = append(v.Elements, el)
	}
	closeRun()
	if len(graces) > 0 {
		b.miss("grace note with no note after it in its bar", "grace notes with no note after them in their bar")
	}
}

// positionMarks writes what belongs to the whole column: articulations,
// the roll of a chord, the picking.
func (b *builder) positionMarks(p position, el model.Element, mk *model.Marks) {
	f := p.data
	if f&posFermata != 0 {
		mk.Articulations = append(mk.Articulations, model.Fermata)
	}
	if _, rest := el.(*model.Rest); rest {
		return
	}
	if f&posStaccato != 0 {
		mk.Articulations = append(mk.Articulations, model.Staccato)
	}
	switch {
	case f&posHeavyAccent != 0:
		mk.Articulations = append(mk.Articulations, model.Marcato)
	case f&posAccent != 0:
		mk.Articulations = append(mk.Articulations, model.Accent)
	}
	switch {
	case f&posPickUp != 0:
		mk.Articulations = append(mk.Articulations, model.UpBow)
	case f&posPickDown != 0:
		mk.Articulations = append(mk.Articulations, model.DownBow)
	}
	if _, chord := el.(*model.Chord); chord {
		switch {
		case f&posArpeggioUp != 0:
			mk.Arpeggio = &model.Arpeggio{}
		case f&posArpeggioDown != 0:
			mk.Arpeggio = &model.Arpeggio{Down: true}
		}
	}
	if f&posTremolo != 0 {
		mk.Tremolo = &model.Tremolo{Strokes: 3}
	}
	var heads []*model.Note
	switch e := el.(type) {
	case *model.Note:
		heads = []*model.Note{e}
	case *model.Chord:
		heads = e.Notes
	}
	for _, n := range heads {
		tech := func(t model.Technique) { n.Techniques = append(n.Techniques, t) }
		switch {
		case f&posWideVibrato != 0:
			tech(model.WideVibrato)
		case f&posVibrato != 0:
			tech(model.Vibrato)
		}
		if f&posPalmMute != 0 {
			tech(model.PalmMute)
		}
		if f&posLetRing != 0 {
			tech(model.LetRing)
		}
		if f&posTap != 0 {
			tech(model.Tap)
		}
	}
}

// octave keeps the 8va and 15ma lines: Power Tab marks each note, and a
// line runs over the notes that are marked the same way. The notes are at
// the pitch the frets give, so the line says where they are and moves
// nothing.
func (b *builder) octave(st *staffState, p position, mk *model.Marks) {
	amount := 0
	for _, n := range p.notes {
		switch {
		case n.flags&note8va != 0:
			amount = 1
		case n.flags&note15ma != 0:
			amount = 2
		case n.flags&note8vb != 0:
			amount = -1
		case n.flags&note15mb != 0:
			amount = -2
		}
	}
	if len(p.notes) == 0 && st.octave != 0 {
		amount = st.octave // a rest inside the line is under it
	}
	if amount != st.octave {
		closeOctave(st)
	}
	if amount != 0 {
		if st.octave == 0 {
			mk.Octave = &model.OctaveShift{Amount: amount, Start: true, SoundsAsWritten: true}
		} else {
			mk.Octave = &model.OctaveShift{Amount: amount, SoundsAsWritten: true}
		}
		st.octaveMarks = mk
	}
	st.octave = amount
}

func closeOctave(st *staffState) {
	if st.octave != 0 && st.octaveMarks != nil && st.octaveMarks.Octave != nil {
		st.octaveMarks.Octave.Stop = true
	}
	st.octave, st.octaveMarks = 0, nil
}

// note reads one fret on one string.
func (b *builder) note(st *staffState, p position, n note, dur model.Duration, flat bool) *model.Note {
	str := (n.stringFret >> 5) + 1
	fret := n.stringFret & 0x1f
	if str > len(st.tuning) {
		b.miss("note on a string the guitar does not have", "notes on strings the guitar does not have")
		return nil
	}
	out := &model.Note{Dur: dur, String: str, Fret: fret}
	if n.flags&noteTied != 0 {
		if prev := st.last[str]; prev != nil {
			prev.TieStart = true
			out.TieStop = true
			out.Fret = prev.Fret
		} else {
			b.miss("tie with nothing before it", "ties with nothing before them")
		}
	}
	out.Pitch = pitchFromMIDI(st.tuning[str-1]+st.capo+out.Fret, flat)

	// A slide waiting on this note learns which way it went.
	if from := st.pending[str]; from != nil {
		if out.Pitch.MIDI() < from.Pitch.MIDI() {
			for i, t := range from.Techniques {
				if t == model.SlideUp {
					from.Techniques[i] = model.SlideDown
				}
			}
		}
		delete(st.pending, str)
	}
	st.last[str] = out

	if n.flags&noteMuted != 0 {
		out.Head = model.HeadX
	}
	if n.flags&noteGhost != 0 {
		out.Small = true
	}
	tech := func(t model.Technique) { out.Techniques = append(out.Techniques, t) }
	switch {
	case n.flags&noteHammerOn != 0:
		tech(model.HammerOn)
	case n.flags&notePullOff != 0:
		tech(model.PullOff)
	}
	if n.flags&noteNaturalHarmonic != 0 {
		tech(model.NaturalHarmonic)
	}
	if n.harmonic {
		tech(model.ArtificialHarmonic)
	}
	if n.slide != 0 {
		into := (n.slide >> 16) & 0xff
		outOf := (n.slide >> 8) & 0xff
		switch outOf {
		case 1, 2: // a shift or legato slide to the next note: up until it says otherwise
			tech(model.SlideUp)
			st.pending[str] = out
		case 3:
			tech(model.SlideDown)
		case 4:
			tech(model.SlideUp)
		}
		if into != 0 && outOf == 0 {
			b.miss("slide into a note from nowhere", "slides into notes from nowhere")
		}
	}
	if n.bend != 0 {
		switch (n.bend >> 20) & 0xf {
		case 1, 6, 7:
			tech(model.BendRelease)
		case 3, 4, 5:
			tech(model.PreBend)
		default:
			// The bent pitch in quarter tones: four is a whole tone.
			if (n.bend>>4)&0xf >= 3 {
				tech(model.BendFull)
			} else {
				tech(model.BendHalf)
			}
		}
	}
	if n.trill {
		out.Trill = &model.Trill{Start: true, Stop: true}
	}
	return out
}

// barlines writes each bar's closing line: a repeat, a double bar, the end.
func (b *builder) barlines(sc *score, bars []bar, parts []*model.Part) {
	style := func(l barline) model.BarlineStyle {
		switch l.kind {
		case barDouble:
			return model.BarDouble
		case barRepeatEnd:
			return model.BarRepeatEnd
		case barFine:
			return model.BarFinal
		case barFree:
			b.miss("free-time barline (drawn as a plain one)", "free-time barlines (drawn as plain ones)")
		}
		return model.BarSingle
	}
	opens := func(l barline) bool { return l.kind == barRepeatStart }
	for i, bb := range bars {
		last := bb.measures[len(bb.measures)-1]
		right := style(bb.right)
		if bb.right.kind == barRepeatEnd && bb.right.repeats > 2 {
			b.miss("repeat played more than twice (played twice)", "repeats played more than twice (played twice)")
		}
		// The line that opens a repeat closes the bar before it: inside a
		// system that is this bar's own right line, and across systems it
		// is the next system's opening line.
		open := opens(bb.right)
		if i+1 < len(bars) && bars[i+1].sys != bb.sys && opens(bars[i+1].left) {
			open = true
		}
		if open {
			if right == model.BarRepeatEnd {
				right = model.BarRepeatBoth
			} else {
				right = model.BarRepeatStart
			}
		}
		for _, p := range parts {
			p.Measures[last].RightBarline = right
		}
	}
}

// barAt is the bar a position of a system falls in. A position exactly on
// a barline is the bar after it, or before it where after is false.
func barAt(bars []bar, sys, pos int, after bool) *bar {
	var found *bar
	for i := range bars {
		bb := &bars[i]
		if bb.sys != sys {
			continue
		}
		if found == nil {
			found = bb // anything before the first barline is in the first bar
		}
		if pos > bb.from && pos < bb.to || pos == bb.from && after || pos == bb.to && !after {
			return bb
		}
		if pos > bb.from {
			found = bb
		}
	}
	return found
}

// pieceMarks writes what belongs to the piece: tempo marks, rehearsal
// marks, endings, and the signs and directions.
func (b *builder) pieceMarks(sc *score, s *model.Score, bars []bar, parts []*model.Part, lead int) {
	first := parts[lead]

	for _, bb := range bars {
		if mark := markerOf(bb.left); mark != "" {
			first.Measures[bb.measures[0]].Marker = mark
		}
	}

	tempos := append([]tempoMarker{}, sc.tempos...)
	sort.SliceStable(tempos, func(i, j int) bool {
		if tempos[i].system != tempos[j].system {
			return tempos[i].system < tempos[j].system
		}
		return tempos[i].position < tempos[j].position
	})
	for i, t := range tempos {
		bb := barAt(bars, t.system, t.position, true)
		if bb == nil {
			continue
		}
		// A change of pace, and a swing with no speed to it, are words over
		// the staff: Power Tab keeps them as tempo marks without a speed.
		if words := paceOf(t); words != "" {
			on := b.over(&sc.systems[t.system], bb, lead)
			el := elementAt(&sc.systems[t.system], on, bb, parts[on].Measures[bb.measures[0]], t.position)
			if mk := marksOf(el); mk != nil {
				mk.Texts = append(mk.Texts, model.TextMark{Text: words, Style: model.TextTempo})
			}
			continue
		}
		tp := tempoOf(t)
		if tp == nil {
			b.miss("tempo mark", "tempo marks")
			continue
		}
		at := bb.measures[0]
		if i == 0 && at == 0 {
			// The speed the piece starts at is the score's own, and is
			// printed once, at the head of the page.
			s.Tempo = *tp
			continue
		}
		first.Measures[at].Tempo = tp
	}

	for _, e := range sc.endings {
		bb := barAt(bars, e.system, e.position, true)
		if bb == nil {
			continue
		}
		var nums []int
		for i := 0; i < 8; i++ {
			if e.numbers&(1<<i) != 0 {
				nums = append(nums, i+1)
			}
		}
		if e.numbers&0x700 != 0 {
			b.miss("D.C. or D.S. written as an ending", "D.C.s and D.S.s written as endings")
		}
		if len(nums) == 0 {
			continue
		}
		b.ending(sc, bars, bb, nums, parts)
	}

	for si := range sc.systems {
		for _, d := range sc.systems[si].directions {
			for _, sym := range d.symbols {
				b.direction(bars, si, d.position, sym>>8, first)
			}
		}
	}
}

// markerOf is the rehearsal mark a barline carries: its words, or its
// letter where it has none.
func markerOf(l barline) string {
	if t := strings.TrimSpace(l.mark); t != "" {
		return t
	}
	if l.letter >= 'A' && l.letter <= 'Z' {
		return string(rune(l.letter))
	}
	return ""
}

// paceOf is the words a tempo mark with no speed stands for: "accel." and
// "rit.", which Power Tab keeps as the beat of a mark of their own kind, or
// a swing.
func paceOf(t tempoMarker) string {
	if (t.data>>27)&0x3 == 3 {
		if text := strings.TrimSpace(t.text); text != "" {
			return text
		}
		if (t.data>>23)&0xf == 0 {
			return "accel."
		}
		return "rit."
	}
	if t.data&0xffff == 0 && strings.TrimSpace(t.text) == "" {
		switch (t.data >> 16) & 0x7 {
		case 1, 3:
			return "swing eighths"
		case 2, 4:
			return "swing sixteenths"
		}
	}
	return ""
}

// tempoOf is a tempo mark: the speed in its low sixteen bits, and above
// them the note it is counted in and whether it is shown.
func tempoOf(t tempoMarker) *model.Tempo {
	bpm := int(t.data & 0xffff)
	text := strings.TrimSpace(t.text)
	if bpm == 0 && text == "" {
		return nil
	}
	units := [...]model.Duration{
		{Num: 1, Den: 2}, {Num: 3, Den: 4}, {Num: 1, Den: 4}, {Num: 3, Den: 8},
		{Num: 1, Den: 8}, {Num: 3, Den: 16}, {Num: 1, Den: 16}, {Num: 3, Den: 32},
		{Num: 1, Den: 32}, {Num: 3, Den: 64},
	}
	unit := model.Duration{Num: 1, Den: 4}
	if k := int((t.data >> 23) & 0xf); k < len(units) {
		unit = units[k]
	}
	tp := &model.Tempo{BPM: bpm, Unit: unit, Text: text}
	switch (t.data >> 16) & 0x7 {
	case 1, 3:
		tp.Text = strings.TrimSpace(tp.Text + " (swing eighths)")
	case 2, 4:
		tp.Text = strings.TrimSpace(tp.Text + " (swing sixteenths)")
	}
	return tp
}

// ending puts a bracket over the bars an ending covers: from its own bar to
// the repeat that sends the player back, or to the bar before the next
// ending begins, and the one bar where neither comes.
func (b *builder) ending(sc *score, bars []bar, start *bar, nums []int, parts []*model.Part) {
	si := -1
	for i := range bars {
		if &bars[i] == start {
			si = i
		}
	}
	end := si
	for j := si; j < len(bars) && j < si+8; j++ {
		if bars[j].right.kind == barRepeatEnd {
			end = j
			break
		}
		if j > si && endingStartsAt(sc, bars, j) {
			end = j - 1
			break
		}
	}
	open := bars[end].right.kind != barRepeatEnd
	first, last := bars[si].measures[0], bars[end].measures[len(bars[end].measures)-1]
	for _, p := range parts {
		for mi := first; mi <= last; mi++ {
			p.Measures[mi].Ending = &model.Ending{
				Numbers: nums, Start: mi == first, Stop: mi == last, Open: open && mi == last,
			}
		}
	}
}

func endingStartsAt(sc *score, bars []bar, j int) bool {
	for _, e := range sc.endings {
		if bb := barAt(bars, e.system, e.position, true); bb == &bars[j] && e.numbers&0xff != 0 {
			return true
		}
	}
	return false
}

// direction writes a sign or a jump. A sign marks the bar it stands over; a
// jump is taken at the end of the bar it is written in.
func (b *builder) direction(bars []bar, sys, pos, kind int, p *model.Part) {
	sign := model.NoSign
	var jump *model.Jump
	double := false
	switch kind {
	case 0:
		sign = model.Coda
	case 1:
		sign, double = model.Coda, true
	case 2:
		sign = model.Segno
	case 3:
		sign, double = model.Segno, true
	case 4:
		sign = model.Fine
	case 5:
		jump = &model.Jump{From: model.FromStart}
	case 6:
		jump = &model.Jump{From: model.FromSegno}
	case 7:
		jump, double = &model.Jump{From: model.FromSegno}, true
	case 8:
		sign = model.ToCoda
	case 9:
		sign, double = model.ToCoda, true
	case 10, 11:
		jump, double = &model.Jump{From: model.FromStart, Until: model.UntilCoda}, kind == 11
	case 12, 13:
		jump, double = &model.Jump{From: model.FromSegno, Until: model.UntilCoda}, kind == 13
	case 14, 15:
		jump, double = &model.Jump{From: model.FromSegno, Until: model.UntilCoda}, true
	case 16:
		jump = &model.Jump{From: model.FromStart, Until: model.UntilFine}
	case 17:
		jump = &model.Jump{From: model.FromSegno, Until: model.UntilFine}
	case 18:
		jump, double = &model.Jump{From: model.FromSegno, Until: model.UntilFine}, true
	default:
		b.miss("direction of a kind not known", "directions of kinds not known")
		return
	}
	if double {
		b.miss("double coda or double segno (read as a single one)", "double codas and double segnos (read as single ones)")
	}
	bb := barAt(bars, sys, pos, jump == nil)
	if bb == nil {
		return
	}
	if jump != nil {
		m := p.Measures[bb.measures[len(bb.measures)-1]]
		if m.Jump != nil {
			b.miss("second direction in one bar", "second directions in one bar")
			return
		}
		m.Jump = jump
		return
	}
	m := p.Measures[bb.measures[0]]
	if m.Sign != model.NoSign {
		b.miss("second sign in one bar", "second signs in one bar")
		return
	}
	m.Sign = sign
	m.SignAtEnd = sign == model.ToCoda
}

// at is the element of a bar of a staff at a position or the first after
// it, with what is before the first barline in the first bar.
func elementAt(sy *system, staff int, bb *bar, m *model.Measure, pos int) model.Element {
	if staff >= len(sy.staves) || len(m.Voices) == 0 {
		return nil
	}
	// The elements of the first voice are in the order of their positions,
	// less any grace notes, which took no element.
	var order []int
	for _, p := range sy.staves[staff].voices[0] {
		if inBar(p.position, *bb) && !(p.data&posGrace != 0 && len(p.notes) > 0) && !(p.multibar > 1 && len(p.notes) == 0) {
			order = append(order, p.position)
		}
	}
	els := m.Voices[0].Elements
	for i, at := range order {
		if at >= pos && i < len(els) {
			return els[i]
		}
	}
	if len(els) > 0 {
		return els[len(els)-1]
	}
	return nil
}

// chords writes the chord names over the first staff of each system.
func (b *builder) chords(sc *score, bars []bar, parts []*model.Part, lead int) {
	for si := range sc.systems {
		sy := &sc.systems[si]
		for _, c := range sy.chords {
			bb := barAt(bars, si, c.position, true)
			if bb == nil {
				continue
			}
			on := b.over(sy, bb, lead)
			el := elementAt(sy, on, bb, parts[on].Measures[bb.measures[0]], c.position)
			mk := marksOf(el)
			if mk == nil {
				b.miss("chord name", "chord names")
				continue
			}
			mk.Chord = chordSymbol(c.name)
		}
	}
}

// dynamics writes the dynamics on the staves they were set on.
func (b *builder) dynamics(sc *score, bars []bar, parts []*model.Part) {
	levels := []struct {
		at  int
		dyn model.Dynamic
	}{{13, model.PPP}, {26, model.PP}, {39, model.Piano}, {52, model.MP},
		{65, model.MF}, {78, model.Forte}, {91, model.FF}, {104, model.FFF}}
	for _, d := range sc.dynamics {
		if d.volume == 0xff || d.staff >= len(parts) || d.system >= len(sc.systems) {
			continue
		}
		dyn := model.DynamicNone
		best := 1 << 20
		for _, l := range levels {
			if diff := abs(l.at - d.volume); diff < best {
				best, dyn = diff, l.dyn
			}
		}
		if d.volume == 0 {
			continue
		}
		bb := barAt(bars, d.system, d.position, true)
		if bb == nil {
			continue
		}
		el := elementAt(&sc.systems[d.system], d.staff, bb, parts[d.staff].Measures[bb.measures[0]], d.position)
		if mk := marksOf(el); mk != nil {
			mk.Dynamic = dyn
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// chordSymbol spells a chord name as Power Tab stores it: the root and the
// bass as one of twelve keys each, and the quality as a formula with
// additions.
func chordSymbol(c chordName) *model.ChordSymbol {
	if c.formula&0x10 != 0 {
		return &model.ChordSymbol{Text: "N.C."}
	}
	root := keyName((c.key>>8)&0xf, (c.key>>12)&0x3)
	bass := keyName(c.key&0xf, (c.key>>4)&0x3)
	sym := &model.ChordSymbol{Root: root, Quality: quality(c.formula&0x0f, c.mods)}
	if bass != root {
		sym.Bass = bass
	}
	return sym
}

// keyName names one of the twelve keys, spelled as the chord name asks: the
// usual way, or as the letter below sharpened, or the letter above
// flattened.
func keyName(k, variation int) string {
	if k > 11 {
		k = 0
	}
	plain := [...]string{"C", "C#", "D", "Eb", "E", "F", "F#", "G", "Ab", "A", "Bb", "B"}
	down := [...]string{"B#", "Bx", "Cx", "D#", "Dx", "E#", "Ex", "Fx", "G#", "Gx", "A#", "Ax"}
	up := [...]string{"Dbb", "Db", "Ebb", "Fbb", "Fb", "Gbb", "Gb", "Abb", "Ab", "Bbb", "Cbb", "Cb"}
	switch variation {
	case 0:
		return down[k]
	case 2:
		return up[k]
	}
	return plain[k]
}

// quality spells a chord's formula and what is added to it.
func quality(formula, mods int) string {
	base := [...]string{"", "m", "aug", "dim", "5", "6", "m6", "7", "maj7", "m7",
		"aug7", "dim7", "m(maj7)", "m7b5"}
	q := ""
	if formula < len(base) {
		q = base[formula]
	}
	// An extension replaces the seventh it stands on: a dominant ninth is
	// a 9, not a 7 with a 9 added.
	ext := ""
	switch {
	case mods&0x04 != 0:
		ext = "13"
	case mods&0x02 != 0:
		ext = "11"
	case mods&0x01 != 0:
		ext = "9"
	}
	if ext != "" {
		switch formula {
		case 7:
			q = ext
		case 8:
			q = "maj" + ext
		case 9:
			q = "m" + ext
		default:
			q += ext
		}
	}
	adds := []struct {
		bit  int
		text string
	}{{0x8, "add2"}, {0x10, "add4"}, {0x20, "add6"}, {0x40, "add9"}, {0x80, "add11"},
		{0x100, "b5"}, {0x200, "#5"}, {0x400, "b9"}, {0x800, "#9"}, {0x1000, "#11"},
		{0x2000, "b13"}, {0x4000, "sus2"}, {0x8000, "sus4"}}
	for _, a := range adds {
		if mods&a.bit != 0 {
			q += a.text
		}
	}
	return q
}

// pitchFromMIDI spells a MIDI note, with flats in a flat key and sharps
// otherwise.
func pitchFromMIDI(m int, flat bool) model.Pitch {
	steps := []model.Step{model.StepC, model.StepC, model.StepD, model.StepD, model.StepE,
		model.StepF, model.StepF, model.StepG, model.StepG, model.StepA, model.StepA, model.StepB}
	alters := []int{0, 1, 0, 1, 0, 0, 1, 0, 1, 0, 1, 0}
	if flat {
		steps = []model.Step{model.StepC, model.StepD, model.StepD, model.StepE, model.StepE,
			model.StepF, model.StepG, model.StepG, model.StepA, model.StepA, model.StepB, model.StepB}
		alters = []int{0, -1, 0, -1, 0, 0, -1, 0, -1, 0, -1, 0}
	}
	pc := ((m % 12) + 12) % 12
	oct := m / 12
	if m < 0 && m%12 != 0 {
		oct--
	}
	return model.Pitch{Step: steps[pc], Octave: oct - 1, Alter: alters[pc]}
}
