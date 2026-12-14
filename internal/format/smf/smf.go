/*
 * smf.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * MIDI files (.mid), read into a score.
 *
 * A MIDI file is not written music. It says that a key went down at one
 * moment and came up at another, on which of sixteen channels, and how hard
 * — what a performance did, not what a player reads. Everything a page has
 * and a performance does not has to be decided: which notes are a chord and
 * which are two voices, whether a run is in sixteenths or in triplets, which
 * of the two hands a piano's note is for, whether the black key is a sharp
 * or a flat. Each is decided here the way an engraver taking it down would
 * decide it, and none of it is hidden: what the file had that is not read is
 * said.
 *
 * The decisions, in order:
 *
 *   - A part for each track, or for each channel where a track plays on
 *     several, as the file was arranged. Channel 10 is the drums.
 *   - A piano that plays in both clefs is written on two staves, the
 *     hands split at middle C, in a brace.
 *   - Time is set on a grid beat by beat: sixteenths; thirty-seconds where
 *     the notes of that beat fall on them and not on sixteenths; triplet
 *     eighths where they fall on those and on neither of the others.
 *   - Notes struck and let go together are a chord; a note held while
 *     others move is in a voice of its own, up to four.
 *   - A length is written as the notes that spell it in its place in the
 *     bar, tied where one will not do; a note over a barline is tied over.
 *   - Pitches are spelled in the key the file gives: the notes of the key
 *     by its own letters, the others as sharps in a sharp key and flats in
 *     a flat one.
 */

package smf

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strings"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
)

func init() {
	format.RegisterImporter(importer{})
}

type importer struct{}

func (importer) Name() string { return "MIDI" }

func (importer) Extensions() []string { return []string{".mid", ".midi", ".kar"} }

func (importer) Import(r io.Reader) (*model.Score, error) { return Import(r) }

// Partial is returned beside a score some of which was not read.
type Partial struct {
	Notes []string
}

func (p *Partial) Error() string {
	if len(p.Notes) == 1 {
		return "midi: " + p.Notes[0]
	}
	return fmt.Sprintf("midi: %d things in the file were not read", len(p.Notes))
}

func (p *Partial) Partial()          {}
func (p *Partial) Details() []string { return p.Notes }

// Import reads a MIDI file into a score.
func Import(r io.Reader) (*model.Score, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("midi: %w", err)
	}
	sg, err := read(data)
	if err != nil {
		return nil, fmt.Errorf("midi: %w", err)
	}
	b := &builder{song: sg}
	s := b.build()
	if notes := b.report(); len(notes) > 0 {
		return s, &Partial{Notes: notes}
	}
	return s, nil
}

// unit is the grid everything is set on once read: 48 to a quarter note,
// which sixteenths (12), triplet eighths (16) and thirty-seconds (6) all
// divide.
const unit = 48

const (
	duple   = 12 // a sixteenth
	fine    = 6  // a thirty-second
	triplet = 16 // a triplet eighth
)

type builder struct {
	song *song
	said []string
	// keyboards is how many groups play each program.
	keyboards map[int]int
}

func (b *builder) say(format string, args ...any) {
	b.said = append(b.said, fmt.Sprintf(format, args...))
}

func (b *builder) report() []string { return b.said }

// count says how many of something were not read, in words that read.
func (b *builder) count(n int, one, many string) {
	switch {
	case n == 1:
		b.say("one %s was not read", one)
	case n > 1:
		b.say("%d %s were not read", n, many)
	}
}

// units turns ticks into the grid's units, not yet rounded.
func (b *builder) units(tick int) float64 {
	return float64(tick) * unit / float64(b.song.ticksPerQuart)
}

// bar is one bar of the piece: where it starts, how long it is, its meter
// and its key.
type bar struct {
	start, length int // units
	time          model.TimeSignature
	key           model.KeySignature
}

func (b *builder) build() *model.Score {
	sg := b.song
	s := &model.Score{Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}}}
	s.Identity.Copyright = strings.TrimSpace(sg.copyright)

	groups := b.groups()
	bars := b.bars(b.pickup(groups))

	// The first track names the piece where it plays nothing: a format 1
	// file's conductor track, which holds the tempo and the meter.
	playing := map[int]bool{}
	for _, g := range groups {
		playing[g.track] = true
	}
	if name := strings.TrimSpace(sg.names[0]); name != "" && (!playing[0] || sg.format == 0) {
		s.Identity.Title = name
	}

	// A keyboard is split between two staves only where it is the only
	// track playing that instrument: a file with two piano tracks has its
	// hands apart already.
	b.keyboards = map[int]int{}
	for _, g := range groups {
		if g.channel != 9 {
			b.keyboards[b.song.programs[[2]int{g.track, g.channel}]]++
		}
	}
	for _, g := range groups {
		for _, p := range b.parts(g, bars) {
			s.Parts = append(s.Parts, p)
		}
	}
	// A piano's two staves, joined.
	for i := 0; i+1 < len(s.Parts); i++ {
		if s.Parts[i].Name != "" && s.Parts[i].Name == s.Parts[i+1].Name && s.Parts[i].Clef == model.Treble && s.Parts[i+1].Clef == model.Bass {
			s.Groups = append(s.Groups, model.StaffGroup{
				First: i, Last: i + 1, Symbol: model.GroupBrace, Barlines: true, Name: s.Parts[i].Name,
			})
		}
	}
	if len(s.Parts) == 0 {
		p := &model.Part{Name: "Piano", Clef: model.Treble, Key: bars[0].key, Time: bars[0].time}
		for range bars {
			m := model.NewMeasure()
			m.Voices[0].Elements = []model.Element{&model.Rest{Dur: model.Duration{Num: 1, Den: 1}}}
			p.Measures = append(p.Measures, m)
		}
		s.Parts = []*model.Part{p}
		b.say("the file plays no notes")
	}
	b.tempos(s, bars)
	b.signs(s, bars)

	b.count(sg.pedal, "press of the sustaining pedal", "presses of the sustaining pedal")
	b.count(sg.lyrics, "syllable of lyrics", "syllables of lyrics")
	b.count(sg.programChanges,
		"change of instrument partway through a track (the part keeps its first)",
		"changes of instrument partway through a track (each part keeps its first)")
	s.Normalise()
	return s
}

// pickup is how long the bar the music opens with is, where it opens with
// less than a bar, and nought where it does not.
//
// A MIDI file cannot say: its time starts when the first sound does, and an
// upbeat is the first sound. So each length the opening bar could have is
// tried, and the one that writes the first bars with the fewest notes is
// kept — a barline in the wrong place splits every long note across it
// into two tied ones, and the right one splits nothing. The full bar is
// kept unless another is plainly better.
func (b *builder) pickup(groups []*group) int {
	meters := b.song.meters
	beats, value := 4, 4
	if len(meters) > 0 && meters[0].tick == 0 {
		beats, value = meters[0].beats, meters[0].value
	}
	whole := beats * 4 * unit / value
	if whole <= fine {
		return 0
	}
	cost := func(pick int) int {
		bars := b.bars(pick)
		limit := min(len(bars), 17)
		edge := bars[limit-1].start + bars[limit-1].length
		total := 0
		for _, g := range groups {
			if g.channel == 9 {
				continue
			}
			var early []sounded
			for _, n := range g.notes {
				if b.units(n.start) < float64(edge) {
					early = append(early, n)
				}
			}
			notes, grids := b.quantize(early, bars)
			for _, v := range b.voices(notes) {
				for bi := 0; bi < limit; bi++ {
					total += len(b.measure(v, bars[bi], grids[bi], true, false))
				}
			}
		}
		return total
	}
	full := cost(0)
	best, bestCost := 0, full
	for pick := fine; pick < whole; pick += fine {
		if c := cost(pick); c < bestCost && float64(c) < float64(full)*0.85 {
			best, bestCost = pick, c
		}
	}
	return best
}

// bars cuts the piece into bars by its meters, to the last note: the first
// of them pick long where the music opens with a pickup.
func (b *builder) bars(pick int) []bar {
	sg := b.song
	end := 0
	for _, n := range sg.notes {
		end = max(end, int(math.Round(b.units(n.end))))
	}
	meters := sg.meters
	if len(meters) == 0 || meters[0].tick > 0 {
		meters = append([]meterChange{{0, 4, 4}}, meters...)
	}
	var out []bar
	at, mi := 0, 0
	for len(out) == 0 || at < end {
		for mi+1 < len(meters) && int(math.Round(b.units(meters[mi+1].tick))) <= at {
			mi++
		}
		m := meters[mi]
		length := m.beats * 4 * unit / m.value
		// A meter changed partway through a bar cuts that bar short.
		if mi+1 < len(meters) {
			next := int(math.Round(b.units(meters[mi+1].tick)))
			if next > at && next < at+length {
				length = next - at
			}
		}
		if length <= 0 {
			length = 4 * unit
		}
		if len(out) == 0 && pick > 0 && pick < length {
			length = pick
		}
		out = append(out, bar{start: at, length: length,
			time: model.TimeSignature{Beats: m.beats, BeatValue: m.value}})
		at += length
	}
	for i := range out {
		out[i].key = b.keyAt(out[i].start)
	}
	return out
}

func (b *builder) keyAt(at int) model.KeySignature {
	k := model.KeySignature{Mode: model.Major}
	for _, c := range b.song.keys {
		if int(math.Round(b.units(c.tick))) > at {
			break
		}
		fifths := max(-7, min(7, c.fifths))
		k = model.KeySignature{Fifths: fifths, Mode: model.Major}
		if c.minor {
			k.Mode = model.Minor
		}
	}
	return k
}

func barAt(bars []bar, at int) int {
	i := sort.Search(len(bars), func(i int) bool { return bars[i].start > at }) - 1
	return max(0, i)
}

// group is the notes of one track on one channel.
type group struct {
	track, channel int
	notes          []sounded
}

func (b *builder) groups() []*group {
	by := map[[2]int]*group{}
	var out []*group
	for _, n := range b.song.notes {
		k := [2]int{n.track, n.channel}
		g := by[k]
		if g == nil {
			g = &group{track: n.track, channel: n.channel}
			by[k] = g
			out = append(out, g)
		}
		g.notes = append(g.notes, n)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].track != out[j].track {
			return out[i].track < out[j].track
		}
		return out[i].channel < out[j].channel
	})
	return out
}

// note is a note on the grid.
type note struct {
	start, end int // units
	key        int
}

// parts writes one group as its part, or its two staves.
func (b *builder) parts(g *group, bars []bar) []*model.Part {
	drums := g.channel == 9
	program := b.song.programs[[2]int{g.track, g.channel}]
	name := strings.TrimSpace(b.song.names[g.track])
	if name == "" || b.song.format == 0 {
		name = instrumentName(program, drums)
	}

	// Both hands in one track: a fifth of its notes or more on each side
	// of middle C, and no other track playing the instrument. A track that
	// is one hand already — the file was written a staff to a track, as
	// most notation programs write one — is left on its staff.
	below := 0
	for _, n := range g.notes {
		if n.key < 60 {
			below++
		}
	}
	keyboard := program <= 7 || strings.Contains(strings.ToLower(name), "piano")
	if !drums && keyboard && b.keyboards[program] == 1 && below*5 >= len(g.notes) && (len(g.notes)-below)*5 >= len(g.notes) {
		var upper, lower []sounded
		for _, n := range g.notes {
			if n.key >= 60 {
				upper = append(upper, n)
			} else {
				lower = append(lower, n)
			}
		}
		return []*model.Part{
			b.staff(name, upper, bars, program, model.Treble, false),
			b.staff(name, lower, bars, program, model.Bass, false),
		}
	}

	clef := model.Treble
	switch {
	case drums:
		clef = model.Percussion
	case program >= 32 && program <= 39:
		clef = model.Bass
	case program >= 24 && program <= 31:
		clef = model.Treble8vb
	default:
		sum := 0
		for _, n := range g.notes {
			sum += n.key
		}
		if len(g.notes) > 0 && sum/len(g.notes) < 55 {
			clef = model.Bass
		}
	}
	return []*model.Part{b.staff(name, g.notes, bars, program, clef, drums)}
}

// instrumentName is what a part is called where its track has no name.
func instrumentName(program int, drums bool) string {
	if drums {
		return "Drums"
	}
	n := model.Instrument(program).String()
	if strings.HasPrefix(n, "program ") || n == "unknown" {
		return fmt.Sprintf("Instrument %d", program+1)
	}
	return strings.ToUpper(n[:1]) + n[1:]
}

// staff writes notes as one staff.
func (b *builder) staff(name string, played []sounded, bars []bar, program int, clef model.Clef, drums bool) *model.Part {
	p := &model.Part{Name: name, Clef: clef, Key: bars[0].key, Time: bars[0].time}
	if drums {
		p.Sound = "drum.group.set"
		p.Key = model.KeySignature{Mode: model.Major}
	} else {
		p.Instrument = model.Instrument(program)
		if sound, ok := model.SoundForInstrument(p.Instrument); ok {
			p.Sound = sound
		}
	}

	raw := make([]sounded, len(played))
	copy(raw, played)
	if drums {
		// A drum is struck, not held: what a file gives as its length is
		// how long the sample was let ring. Written, it lasts until the
		// next stroke, and no longer than a beat.
		starts := map[int]bool{}
		for _, n := range raw {
			starts[n.start] = true
		}
		var at []int
		for t := range starts {
			at = append(at, t)
		}
		sort.Ints(at)
		beat := b.song.ticksPerQuart
		for i, n := range raw {
			k := sort.SearchInts(at, n.start)
			end := n.start + beat
			if k+1 < len(at) && at[k+1] < end {
				end = at[k+1]
			}
			raw[i].end = end
		}
	}
	notes, grids := b.quantize(raw, bars)
	voices := b.voices(notes)

	for bi, br := range bars {
		m := model.NewMeasure()
		m.Voices = nil
		for vi, v := range voices {
			els := b.measure(v, br, grids[bi], vi == 0, drums)
			if els == nil {
				continue
			}
			m.Voices = append(m.Voices, &model.Voice{Elements: els})
		}
		if len(m.Voices) == 0 {
			m.Voices = []*model.Voice{{Elements: []model.Element{&model.Rest{Dur: barDuration(br)}}}}
		}
		p.Measures = append(p.Measures, m)
	}
	return p
}

func barDuration(br bar) model.Duration {
	return model.Duration{Num: br.length, Den: 4 * unit}.Reduced()
}

// quantize sets every note on the grid, beat by beat: on sixteenths, or on
// triplet eighths where the starts and ends in that beat fall on them so
// much better that a reader would hear triplets. It answers the notes and,
// for each bar, which of its beats are in triplets.
func (b *builder) quantize(played []sounded, bars []bar) ([]note, [][]int) {
	grids := make([][]int, len(bars))
	points := make([][]float64, len(bars))
	for _, n := range played {
		for _, x := range []float64{b.units(n.start), b.units(n.end)} {
			bi := barAt(bars, int(math.Floor(x)))
			points[bi] = append(points[bi], x)
		}
	}
	for bi, br := range bars {
		beats := (br.length + unit - 1) / unit
		grids[bi] = make([]int, beats)
		for k := range grids[bi] {
			grids[bi][k] = duple
			w0 := br.start + k*unit
			if w0+unit > br.start+br.length {
				continue // a part beat, which has no room for three
			}
			var errD, errF, errT float64
			n := 0
			for _, x := range points[bi] {
				if x < float64(w0)-0.5 || x >= float64(w0+unit)-0.5 {
					continue
				}
				n++
				errD += math.Abs(x - snap(x, w0, duple))
				errF += math.Abs(x - snap(x, w0, fine))
				errT += math.Abs(x - snap(x, w0, triplet))
			}
			if n == 0 {
				continue
			}
			// The coarser grid unless the finer one is plainly what was
			// played: a performance is never exactly on any of them.
			best, err := duple, errD
			if errD > 1 && errF < errD*0.5 {
				best, err = fine, errF
			}
			if err > 1 && errT < err*0.5 {
				best = triplet
			}
			grids[bi][k] = best
		}
	}
	gridAt := func(x float64) (int, int) {
		bi := barAt(bars, int(math.Floor(x+0.5)))
		br := bars[bi]
		k := int(math.Floor((x + 0.5 - float64(br.start)) / unit))
		k = max(0, min(k, len(grids[bi])-1))
		return br.start + k*unit, grids[bi][k]
	}
	var out []note
	for _, n := range played {
		xs, xe := b.units(n.start), b.units(n.end)
		w, g := gridAt(xs)
		s := int(snap(xs, w, g))
		we, ge := gridAt(xe)
		e := int(snap(xe, we, ge))
		if e <= s {
			e = s + g
		}
		out = append(out, note{start: s, end: e, key: n.key})
	}
	return out, grids
}

// snap is the point of a grid nearest x, the grid starting at w.
func snap(x float64, w, step int) float64 {
	return float64(w) + math.Round((x-float64(w))/float64(step))*float64(step)
}

// event is what a voice plays at once: a chord, or one note.
type event struct {
	start, end int
	keys       []int
}

// voices shares the notes out: notes struck and let go together are one
// chord, and a chord that starts while another is still sounding goes in
// a voice of its own. The highest goes in the first voice, which is the
// one drawn with its stems up.
func (b *builder) voices(notes []note) [][]event {
	byStart := map[int][]note{}
	var starts []int
	for _, n := range notes {
		if _, ok := byStart[n.start]; !ok {
			starts = append(starts, n.start)
		}
		byStart[n.start] = append(byStart[n.start], n)
	}
	sort.Ints(starts)

	var voices [][]event
	busy := []int{}
	const most = 4
	for _, at := range starts {
		ns := byStart[at]
		// Struck together and let go within half a beat of each other is
		// one chord, held as long as its shortest note: a performance
		// lifts the fingers of a chord one at a time.
		sort.Slice(ns, func(i, j int) bool { return ns[i].end < ns[j].end })
		var chords []event
		for _, n := range ns {
			if len(chords) > 0 && n.end-chords[len(chords)-1].start >= 0 &&
				n.end-chords[len(chords)-1].end <= unit/2 {
				c := &chords[len(chords)-1]
				c.keys = append(c.keys, n.key)
				continue
			}
			chords = append(chords, event{start: at, end: n.end, keys: []int{n.key}})
		}
		// The highest chord first, for the first voice.
		sort.Slice(chords, func(i, j int) bool { return top(chords[i]) > top(chords[j]) })
		for _, c := range chords {
			placed := false
			for v := range voices {
				if busy[v] <= c.start {
					voices[v] = append(voices[v], c)
					busy[v] = c.end
					placed = true
					break
				}
			}
			if placed {
				continue
			}
			if len(voices) < most {
				voices = append(voices, []event{c})
				busy = append(busy, c.end)
				continue
			}
			// Nowhere free: the voice that comes free soonest has its last
			// note cut short to make room.
			v := 0
			for i := range busy {
				if busy[i] < busy[v] {
					v = i
				}
			}
			last := &voices[v][len(voices[v])-1]
			if last.start >= c.start {
				last.keys = append(last.keys, c.keys...)
				last.end = min(last.end, c.end)
				busy[v] = last.end
				continue
			}
			last.end = c.start
			voices[v] = append(voices[v], c)
			busy[v] = c.end
		}
	}
	for _, v := range voices {
		for i := range v {
			sort.Ints(v[i].keys)
			v[i].keys = unique(v[i].keys)
		}
	}
	return voices
}

func top(e event) int {
	t := 0
	for _, k := range e.keys {
		t = max(t, k)
	}
	return t
}

func unique(ks []int) []int {
	out := ks[:0]
	for i, k := range ks {
		if i == 0 || k != ks[i-1] {
			out = append(out, k)
		}
	}
	return out
}

// piece is a stretch of a bar written as one note value.
type piece struct {
	start, length int
	// window is the beat it is a triplet of, from 0, or -1.
	window int
}

// measure writes one voice's bar. The first voice always has a bar to show;
// another voice with nothing in a bar is left out of it.
func (b *builder) measure(v []event, br bar, grid []int, first, drums bool) []model.Element {
	b0, b1 := br.start, br.start+br.length
	var els []model.Element
	var windows []int
	pos := b0
	any := false

	add := func(a, z int, keys []int, tieIn, tieOut bool) {
		ps := pieces(a, z, br, grid, len(keys) == 0)
		for i, pc := range ps {
			el := b.element(pc, keys, br.key, drums,
				len(keys) > 0 && (tieIn || i > 0), len(keys) > 0 && (tieOut || i < len(ps)-1))
			els = append(els, el)
			windows = append(windows, pc.window)
		}
	}
	for _, e := range v {
		if e.end <= b0 || e.start >= b1 {
			continue
		}
		a, z := max(e.start, b0), min(e.end, b1)
		if a > pos {
			add(pos, a, nil, false, false)
		}
		add(a, z, e.keys, e.start < b0, e.end > b1)
		any = true
		pos = z
	}
	if !any {
		if !first {
			return nil
		}
		return []model.Element{&model.Rest{Dur: barDuration(br)}}
	}
	if pos < b1 {
		add(pos, b1, nil, false, false)
	}

	// The triplets: each beat of them is a group, bracketed from its first
	// note to its last.
	for i := range els {
		if windows[i] < 0 {
			continue
		}
		mk := marksOf(els[i])
		mk.Tuplet = &model.Tuplet{Actual: 3, Normal: 2,
			Start: i == 0 || windows[i-1] != windows[i],
			Stop:  i == len(els)-1 || windows[i+1] != windows[i]}
	}
	return els
}

// pieces cuts a stretch of a bar into note values: in a beat of triplets,
// triplet eighths and quarters; elsewhere the longest value that starts
// where a value of its length can, the beat or itself. A rest is not
// dotted but in a compound meter, where the beat itself is.
func pieces(a, z int, br bar, grid []int, rest bool) []piece {
	beat := unit
	compound := br.time.BeatValue == 8 && br.time.Beats%3 == 0 && br.time.Beats > 3
	if compound {
		beat = unit * 3 / 2 // a compound meter's beat is the dotted quarter
	}
	dots := !rest || compound
	// Cut at the edges of every beat of triplets the stretch touches.
	cuts := []int{a}
	for k, g := range grid {
		if g != triplet {
			continue
		}
		for _, c := range []int{br.start + k*unit, br.start + (k+1)*unit} {
			if c > a && c < z {
				cuts = append(cuts, c)
			}
		}
	}
	cuts = append(cuts, z)
	sort.Ints(cuts)

	var out []piece
	for i := 0; i+1 < len(cuts); i++ {
		x, y := cuts[i], cuts[i+1]
		if y <= x {
			continue
		}
		k := (x - br.start) / unit
		if k < len(grid) && grid[k] == triplet && y <= br.start+(k+1)*unit {
			if y-x == unit {
				out = append(out, piece{x, unit, -1})
				continue
			}
			for x < y {
				l := min(y-x, 2*triplet)
				if l != triplet && l != 2*triplet {
					l = triplet
				}
				out = append(out, piece{x, l, k})
				x += l
			}
			continue
		}
		for x < y {
			l := longest(x-br.start, y-x, beat, dots)
			out = append(out, piece{x, l, -1})
			x += l
		}
	}
	return out
}

// values are the note values in units, longest first, dotted ones beside
// the plain.
var values = []int{192, 168, 144, 96, 84, 72, 48, 42, 36, 24, 18, 12, 9, 6, 3}

// longest is the longest value that fits in room and may start at p.
func longest(p, room, beat int, dots bool) int {
	for _, v := range values {
		if v > room || !dots && dotted(v) {
			continue
		}
		if p%min(v, beat) == 0 {
			return v
		}
	}
	for _, v := range values {
		if v <= room {
			return v
		}
	}
	return room
}

// dotted says a value is a dotted one: three halves of a plain value, or
// seven quarters of one with two dots.
func dotted(v int) bool {
	switch v {
	case 168, 144, 84, 72, 42, 36, 18, 9:
		return true
	}
	return false
}

// element writes a piece as a rest, a note or a chord.
func (b *builder) element(pc piece, keys []int, key model.KeySignature, drums, tieIn, tieOut bool) model.Element {
	dur := model.Duration{Num: pc.length, Den: 4 * unit}.Reduced()
	if len(keys) == 0 {
		return &model.Rest{Dur: dur}
	}
	var notes []*model.Note
	for _, k := range keys {
		n := &model.Note{Dur: dur}
		if drums {
			pn, known := model.PercussionByKey(k)
			if !known {
				pn, known = model.DrumKitByID("large").ByKey(k)
			}
			if known {
				n.Pitch = model.PitchFromDiatonicIndex(pn.Step - 4)
				n.Head = pn.Head
			} else {
				n.Pitch = model.PitchFromDiatonicIndex(0)
			}
			n.Percussion = k
		} else {
			n.Pitch = spell(k, key.Fifths)
			n.TieStart, n.TieStop = tieOut, tieIn
		}
		notes = append(notes, n)
	}
	if len(notes) == 1 {
		return notes[0]
	}
	sort.SliceStable(notes, func(i, j int) bool { return notes[i].Pitch.MIDI() < notes[j].Pitch.MIDI() })
	return &model.Chord{Notes: notes, Dur: dur}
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

// spell names a key number in a key: by the key's own letter where the
// note is one of its seven, as a natural where it is a white key, and as a
// sharp in a sharp key or a flat in a flat one otherwise.
func spell(midi, fifths int) model.Pitch {
	pc := ((midi % 12) + 12) % 12
	natural := [7]int{0, 2, 4, 5, 7, 9, 11}
	major := [7]int{0, 2, 4, 5, 7, 9, 11}
	tonicPC := ((7*fifths)%12 + 12) % 12
	tonicLetter := ((4*fifths)%7 + 7) % 7
	letter, alter := -1, 0
	for i := 0; i < 7; i++ {
		if (tonicPC+major[i])%12 == pc {
			letter = (tonicLetter + i) % 7
			alter = pc - natural[letter]
			if alter > 6 {
				alter -= 12
			} else if alter < -6 {
				alter += 12
			}
			break
		}
	}
	if letter < 0 {
		for l, n := range natural {
			if n == pc {
				letter = l
			}
		}
	}
	if letter < 0 {
		for l, n := range natural {
			if fifths >= 0 && (n+1)%12 == pc {
				letter, alter = l, 1
			}
			if fifths < 0 && (n+11)%12 == pc {
				letter, alter = l, -1
			}
		}
	}
	octave := (midi-alter-natural[letter])/12 - 1
	return model.Pitch{Step: model.Step(letter), Octave: octave, Alter: alter}
}

// tempos writes the speed: the first is the score's own, and each change
// after it goes on the bar it falls in.
func (b *builder) tempos(s *model.Score, bars []bar) {
	sg := b.song
	if len(sg.tempos) == 0 {
		return
	}
	bpm := func(us int) int { return int(math.Round(60e6 / float64(us))) }
	dropped := 0
	set := map[int]bool{}
	for i, t := range sg.tempos {
		bi := barAt(bars, int(math.Round(b.units(t.tick))))
		if i == 0 || bi == 0 && !set[0] {
			s.Tempo.BPM = bpm(t.usPerQuarter)
			set[0] = true
			continue
		}
		if set[bi] {
			dropped++
			continue
		}
		set[bi] = true
		tp := model.Tempo{BPM: bpm(t.usPerQuarter), Unit: model.Duration{Num: 1, Den: 4}}
		s.Parts[0].Measures[bi].Tempo = &tp
	}
	b.count(dropped, "change of tempo within a bar (the bar keeps its first)",
		"changes of tempo within a bar (each bar keeps its first)")
}

// signs writes the changes of meter and key at the bars they fall on, and
// the markers as rehearsal marks.
func (b *builder) signs(s *model.Score, bars []bar) {
	for bi := 1; bi < len(bars); bi++ {
		for _, p := range s.Parts {
			m := p.Measures[bi]
			if bars[bi].time != bars[bi-1].time {
				t := bars[bi].time
				m.Time = &t
			}
			if bars[bi].key != bars[bi-1].key && p.Clef != model.Percussion {
				k := bars[bi].key
				m.Key = &k
			}
		}
	}
	for _, mk := range b.song.markers {
		bi := barAt(bars, int(math.Round(b.units(mk.tick))))
		m := s.Parts[0].Measures[bi]
		if m.Marker == "" {
			m.Marker = strings.TrimSpace(mk.text)
		}
	}
}
