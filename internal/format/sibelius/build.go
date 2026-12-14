/*
 * build.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * From the objects of a Sibelius score to gscore's parts and bars.
 *
 * Sibelius places everything by time: a note at so many ticks into its bar,
 * a slur lasting so many ticks from where it starts, whatever bars it
 * crosses. So each staff is read twice. The first pass collects the lines —
 * slurs, hairpins, pedals, octave lines — at their places on the staff's
 * own clock; the second makes the notes and hangs the lines on the notes
 * they start and stop on.
 *
 * Under an 8va Sibelius keeps the pitch that is written, as gscore does, and
 * leaves the octave to playback. Measured against the printed page — a
 * note a ledger line over the staff with 8va above it, stored as that note
 * and not the one an octave up — so the notes are taken as they stand.
 */

package sibelius

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/model"
)

// ticksPerWhole is how Sibelius divides time: 256 to the quarter note.
const ticksPerWhole = 1024

type builder struct {
	doc    *document
	missed map[string]int
	// labels are names written on a staff as text in the instrument
	// name's style, by staff: how a pair of unnamed staves is called
	// "Piano Reduction".
	labels map[int]string
}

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

// barInfo is what the system staff says about one bar.
type barInfo struct {
	time       model.TimeSignature
	key        model.KeySignature
	timeChange bool
	keyChange  bool
	tempo      *model.Tempo
	barline    model.BarlineStyle
	start      int // ticks from the top of the piece
	length     int
}

func (b *builder) build() *model.Score {
	s := &model.Score{Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}}}
	bars := b.system(s)
	// The details the score keeps of itself, where its pages did not
	// write them out: the title third in a file's list and so on.
	if info := b.doc.info; len(info) >= 7 {
		for _, f := range []struct {
			to   *string
			from string
		}{{&s.Identity.Title, info[0]}, {&s.Identity.Composer, info[2]}, {&s.Identity.Lyricist, info[6]}} {
			if *f.to == "" {
				*f.to = plainText(f.from)
			}
		}
	}
	for i, st := range b.doc.staves {
		p := b.staff(i, st, bars)
		// Sibelius keeps what sounds under the treble clef with an 8 under
		// it, and gscore what is written: a tenor's part, read as it is,
		// hangs an octave below its staff. See model.Part.WriteAnOctaveUp.
		if p.Clef == model.Treble8vb && p.WriteAnOctaveUp() {
			b.miss("change out of the treble clef with an 8 under it (the staff is written an octave up throughout)",
				"changes out of the treble clef with an 8 under it (the staff is written an octave up throughout)")
		}
		s.Parts = append(s.Parts, p)
	}
	b.group(s)
	return s
}

// system reads the system staff: the meter and key of every bar, and the
// words written over the whole score.
func (b *builder) system(s *model.Score) []barInfo {
	n := len(b.doc.system)
	for _, st := range b.doc.staves {
		n = max(n, len(st.bars))
	}
	time := model.TimeSignature{Beats: 4, BeatValue: 4}
	key := model.KeySignature{}
	for _, o := range b.doc.header {
		if t, ok := timeSigText(o.body); ok {
			time = t
			continue
		}
		if o.typ == tKey && len(o.body) > 0 {
			key = model.KeySignature{Fifths: int(int8(o.body[0]))}
		}
	}
	out := make([]barInfo, n)
	start := 0
	for i := range out {
		info := &out[i]
		if i < len(b.doc.system) {
			for _, o := range b.doc.system[i].objects {
				// A time signature is told by the figures printed beside
				// its numbers, since its opening is not always the
				// common one and its type cannot be read from it.
				if t, ok := timeSigText(o.body); ok {
					info.timeChange = i > 0 && t != time
					time = t
					continue
				}
				switch o.typ {
				case tKey:
					if len(o.body) > 0 {
						k := model.KeySignature{Fifths: int(int8(o.body[0]))}
						if k.Fifths < -7 || k.Fifths > 7 {
							b.miss("key signature", "key signatures")
							continue
						}
						info.keyChange = i > 0 && k != key
						key = k
					}
				case tBarline:
					info.barline = model.BarDouble
					if i == n-1 {
						info.barline = model.BarFinal
					}
				case tSystemText:
					b.systemText(s, info, i, o)
				}
			}
		}
		info.time, info.key = time, key
		info.start = start
		info.length = barTicks(time)
		start += info.length
	}
	return out
}

// timeSigText reads a time signature, checking it by the figures printed
// beside the numbers: "6\n\8", six over eight.
func timeSigText(body []byte) (model.TimeSignature, bool) {
	if len(body) < 10 {
		return model.TimeSignature{}, false
	}
	s, _, ok := readString(body, 6)
	if !ok {
		return model.TimeSignature{}, false
	}
	// Common time and cut time are printed as one sign and not as two
	// figures: a c or a C of the music font, which Sibelius keeps in the
	// private-use page. The numbers beside it are the usual ones. Unread,
	// a passage in common time was played in the meter before it — two
	// bars of "The Sailboat" came out a beat too long for their barlines.
	switch s {
	case "\uf063", "c":
		t, ok := timeSig(body)
		t.Symbol = model.TimeCommon
		return t, ok
	case "\uf043", "C":
		t, ok := timeSig(body)
		t.Symbol = model.TimeCut
		return t, ok
	}
	if !strings.Contains(s, `\n\`) {
		return model.TimeSignature{}, false
	}
	return timeSig(body)
}

func barTicks(t model.TimeSignature) int {
	if t.BeatValue <= 0 {
		return ticksPerWhole
	}
	return t.Beats * ticksPerWhole / t.BeatValue
}

// timeSig reads a time signature: the beats, then the beat's value as a
// note value (7 an eighth, 8 a quarter), checked against the figures
// printed, which are stored beside them.
func timeSig(body []byte) (model.TimeSignature, bool) {
	if len(body) < 2 {
		return model.TimeSignature{}, false
	}
	beats, code := int(body[0]), int(body[1])
	if beats < 1 || code < 4 || code > 10 {
		return model.TimeSignature{}, false
	}
	return model.TimeSignature{Beats: beats, BeatValue: 1 << (10 - code)}, true
}

// systemText reads words written over the whole score: the title and the
// credits, which are the score's, and the tempo, which is the bar's.
func (b *builder) systemText(s *model.Score, info *barInfo, i int, o object) {
	words, style, ok := b.text(o.body)
	if !ok {
		b.miss("piece of text", "pieces of text")
		return
	}
	plain := plainText(words)
	if strings.Contains(words, `\$`) {
		return // a field filled in from the score's own details
	}
	switch {
	case strings.HasSuffix(style, ".title"):
		s.Identity.Title = plain
	case strings.HasSuffix(style, ".subtitle"):
		s.Identity.Subtitle = plain
	case strings.HasSuffix(style, ".composer"):
		s.Identity.Composer = plain
	case strings.HasSuffix(style, ".lyricist"):
		s.Identity.Lyricist = plain
	case strings.HasSuffix(style, ".copyright"):
		s.Identity.Copyright = plain
	case strings.HasPrefix(style, "text.system.tempo"), strings.HasPrefix(style, "text.system.metronome"):
		t := tempoFrom(words)
		if i == 0 && info.tempo == nil {
			s.Tempo = t
		}
		info.tempo = &t
	default:
		// Anything else over the system — a rehearsal mark, a repeat
		// direction — is not read yet.
		b.miss("piece of text over the system", "pieces of text over the system")
	}
}

var metronome = regexp.MustCompile(`\\(?:ctext\.character\.musictext|fOpus[^\\]*)\\(?:\\[^\\]*\\)*([a-z])(?:\\[^\\]*\\)*(\.?)(?:\\[^\\]*\\)*\s*=\s*(?:c\.\s*)?(\d+)`)

// tempoFrom reads "Andantino (♩. = 58)", where the note is a letter in the
// music font — Opus Text, in Sibelius 3 — q a quarter, e an eighth, h a
// half, w a whole, and the dot may come after the font is changed back.
func tempoFrom(words string) model.Tempo {
	t := model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}}
	if m := metronome.FindStringSubmatchIndex(words); m != nil {
		unit := map[string]model.Duration{
			"w": {Num: 1, Den: 1}, "h": {Num: 1, Den: 2}, "q": {Num: 1, Den: 4},
			"e": {Num: 1, Den: 8}, "x": {Num: 1, Den: 16},
		}[words[m[2]:m[3]]]
		if unit.Num != 0 {
			if m[5] > m[4] {
				unit = unit.Scale(3, 2)
			}
			t.Unit = unit
		}
		t.BPM, _ = strconv.Atoi(words[m[6]:m[7]])
		before := words[:m[0]]
		if i := strings.LastIndex(before, "("); i >= 0 {
			t.Parens = true
			before = before[:i]
		}
		t.Text = strings.TrimSpace(plainText(before))
		return t
	}
	t.Text = strings.TrimSpace(plainText(words))
	t.BPM = tempoForWord(t.Text)
	return t
}

// tempoForWord is the speed a tempo word plays at where no metronome mark
// is given.
func tempoForWord(w string) int {
	w = strings.ToLower(w)
	for _, k := range []struct {
		word string
		bpm  int
	}{{"grave", 40}, {"largo", 50}, {"lento", 56}, {"adagio", 66}, {"andantino", 80},
		{"andante", 76}, {"moderato", 108}, {"allegretto", 116}, {"allegro", 132},
		{"vivace", 160}, {"presto", 180}} {
		if strings.Contains(w, k.word) {
			return k.bpm
		}
	}
	return 0
}

var markup = regexp.MustCompile(`\\[^\\]*\\`)

// plainText takes Sibelius's formatting codes out of a piece of text —
// \B\ for bold, \n\ for a new line, \ctext.character.musictext\ for the
// music font and the like.
func plainText(s string) string {
	s = strings.ReplaceAll(s, `\n\`, " ")
	s = markup.ReplaceAllString(s, "")
	return strings.Join(strings.Fields(s), " ")
}

// placed is one element of a staff with where it falls.
type placed struct {
	at    int // ticks from the top of the piece
	voice int
	el    model.Element
	marks *model.Marks
}

// line is a slur, a hairpin, a pedal or an octave line, on the staff's
// clock.
type line struct {
	typ        byte
	from, to   int
	voice      int
	octave     int // for an octave line, how many octaves
	pedalStyle string
}

func (b *builder) staff(idx int, st staffRec, bars []barInfo) *model.Part {
	p := &model.Part{ID: fmt.Sprintf("P%d", idx+1), Name: st.name}
	if len(bars) > 0 {
		p.Key, p.Time = bars[0].key, bars[0].time
	}
	for _, o := range st.header {
		if o.typ == tClef {
			if c, ok := b.clef(o.body); ok {
				p.Clef = c
			}
		}
	}

	// First pass: the lines, on the staff's clock.
	var lines []line
	for i, br := range st.bars {
		if i >= len(bars) {
			break
		}
		for _, o := range br.objects {
			switch o.typ {
			case tOctava, tSlur, tCresc, tDim, tPedal:
			default:
				continue
			}
			if o.pos == endOfBar {
				continue
			}
			from := bars[i].start + o.pos
			ln := line{typ: o.typ, from: from, to: from + span(o.body), voice: o.voice()}
			if o.typ == tOctava {
				name, _, _ := findString(o.body, "line.staff.octava.")
				switch {
				case b.doc.legacy != nil:
					if ln.octave = octave3(o.body); ln.octave == 0 {
						b.miss("octave line", "octave lines")
						continue
					}
				case strings.HasSuffix(name, "plus8"):
					ln.octave = 1
				case strings.HasSuffix(name, "minus8"):
					ln.octave = -1
				case strings.HasSuffix(name, "plus15"):
					ln.octave = 2
				case strings.HasSuffix(name, "minus15"):
					ln.octave = -2
				default:
					b.miss("octave line", "octave lines")
					continue
				}
			}
			lines = append(lines, ln)
		}
	}
	// Second pass: the bars.
	var all []placed
	var pendingClef *model.Clef
	var lyrics []lyricRec
	barLyrics := 0
	for i, br := range st.bars {
		if i >= len(bars) {
			break
		}
		info := bars[i]
		m := &model.Measure{RightBarline: info.barline}
		if info.timeChange {
			t := info.time
			m.Time = &t
		}
		if info.keyChange {
			k := info.key
			m.Key = &k
		}
		// The tempo at the very start is the score's own, set already.
		if info.tempo != nil && idx == 0 && i > 0 {
			t := *info.tempo
			m.Tempo = &t
		}
		if pendingClef != nil {
			m.Clef, pendingClef = pendingClef, nil
		}

		type entry struct {
			pos int
			nr  noteRest
		}
		type tuplet struct {
			from, to       int
			actual, normal int
			hidden         bool
		}
		var voices [4][]entry
		var tuplets [4][]tuplet
		var midClefs []object
		var marks []object
		for _, o := range br.objects {
			switch o.typ {
			case tNoteRest:
				nr, err := b.noteRest(o.body)
				if err != nil {
					b.miss("note that could not be made out", "notes that could not be made out")
					continue
				}
				v := o.voice()
				voices[v] = append(voices[v], entry{o.pos, nr})
			case tTuplet:
				a, n := b.tupletRatio(o.body)
				if a == 0 {
					b.miss("tuplet", "tuplets")
					continue
				}
				v := o.voice()
				tuplets[v] = append(tuplets[v], tuplet{o.pos, o.pos + span(o.body), a, n, o.hidden})
			case tClef:
				c, ok := b.clef(o.body)
				if !ok {
					continue
				}
				switch {
				case o.pos == endOfBar || o.pos >= info.length:
					pendingClef = &c
				case o.pos == 0:
					if i == 0 {
						p.Clef = c
					} else {
						m.Clef = &c
					}
				default:
					midClefs = append(midClefs, o)
				}
			case tStaffText, tArpeggio:
				marks = append(marks, o)
			case tLyric:
				if b.doc.legacy != nil {
					continue // Sibelius 3's is the line under a held syllable
				}
				text, verse, endsWord, notes, ok := readLyric(o.body)
				if !ok {
					b.miss("lyric", "lyrics")
					continue
				}
				lyrics = append(lyrics, lyricRec{at: info.start + o.pos, voice: o.voice(), verse: verse,
					text: text, endsWord: endsWord, notes: notes})
			case tOctava, tSlur, tCresc, tDim, tPedal, tBarRest, tInstrument, tPartText:
				// read above, or nothing to read
			case tKey, tTime, tBarline:
				// the system staff's copy is the one read
			default:
				if _, ok := timeSigText(o.body); ok {
					continue // the staff's copy of a time signature
				}
				b.miss("mark of a kind not read yet", "marks of kinds not read yet")
			}
		}

		var placedHere []placed
		for v := range voices {
			es := voices[v]
			if len(es) == 0 && v > 0 {
				continue
			}
			// A grace note stands at the place of the note it leads to,
			// and goes before it.
			sort.SliceStable(es, func(a, c int) bool {
				if es[a].pos != es[c].pos {
					return es[a].pos < es[c].pos
				}
				return es[a].nr.grace && !es[c].nr.grace
			})
			voice := &model.Voice{}
			cursor := 0
			if len(es) == 0 {
				r := &model.Rest{Dur: ticks(info.length)}
				voice.Elements = append(voice.Elements, r)
				placedHere = append(placedHere, placed{info.start, v, r, &r.Marks})
			}
			var graces []*model.Note
			for _, e := range es {
				if e.nr.grace {
					written, ok := noteValue(e.nr.code)
					if !ok {
						written = model.Duration{Num: 1, Den: 8}
					}
					el, _ := bare(e.nr, written)
					graces = append(graces, notesOf(el)...)
					continue
				}
				if e.pos > cursor+2 {
					voice.Elements = append(voice.Elements, &model.Rest{Dur: ticks(e.pos - cursor), Hidden: true})
				} else if e.pos < cursor-2 {
					b.miss("note that overlaps the one before it", "notes that overlap the ones before them")
					continue
				}
				written, ok := noteValue(e.nr.code)
				if !ok {
					b.miss("note of a length not read yet", "notes of lengths not read yet")
					continue
				}
				dur := written
				// Every tuplet the note stands in counts: a triplet of
				// sixteenths inside a triplet of eighths is nine in the time
				// of four.
				actual, normal := 1, 1
				// Hidden only if every tuplet it stands in is: the figure
				// drawn is the one somebody left showing.
				hidden := true
				for _, t := range tuplets[v] {
					if e.pos >= t.from && e.pos <= t.to {
						actual, normal = actual*t.actual, normal*t.normal
						hidden = hidden && t.hidden
					}
				}
				if actual > 1 {
					dur = written.Scale(normal, actual)
				}
				at := info.start + e.pos
				el, mk := b.element(e.nr, dur)
				if actual > 1 {
					mk.Tuplet = &model.Tuplet{Actual: actual, Normal: normal, Hidden: hidden}
				}
				if len(graces) > 0 {
					// Drawn with the stroke through the stem, as Sibelius's
					// own grace notes are unless somebody says otherwise.
					mk.Grace = &model.GraceGroup{Notes: graces, Slashed: true}
					graces = nil
				}
				voice.Elements = append(voice.Elements, el)
				placedHere = append(placedHere, placed{at, v, el, mk})
				cursor = e.pos + dur.Num*ticksPerWhole/dur.Den
			}
			if len(graces) > 0 {
				b.miss("grace note with no note after it in its bar", "grace notes with no note after them in their bar")
			}
			// Bracket each tuplet's first and last note.
			for _, t := range tuplets[v] {
				var first, last *model.Marks
				for _, pl := range placedHere {
					if pl.voice != v || pl.marks.Tuplet == nil {
						continue
					}
					pos := pl.at - info.start
					if pos >= t.from && pos <= t.to {
						if first == nil {
							first = pl.marks
						}
						last = pl.marks
					}
				}
				if first != nil {
					first.Tuplet.Start = true
					last.Tuplet.Stop = true
				}
			}
			for len(m.Voices) < v {
				m.Voices = append(m.Voices, &model.Voice{})
			}
			if len(m.Voices) == v {
				m.Voices = append(m.Voices, voice)
			} else {
				m.Voices[v] = voice
			}
		}
		for _, o := range midClefs {
			c, _ := b.clef(o.body)
			if pl := firstAt(placedHere, info.start+o.pos, -1); pl != nil {
				pl.marks.Clef = &c
			}
		}
		for _, o := range marks {
			pl := firstAt(placedHere, info.start+o.pos, o.voice())
			if pl == nil {
				// Written in a voice with nothing in it in this bar: it
				// stands on what the bar does have.
				pl = firstAt(placedHere, info.start+o.pos, -1)
			}
			if pl == nil {
				b.miss("mark with no note to stand on", "marks with no note to stand on")
				continue
			}
			switch o.typ {
			case tArpeggio:
				pl.marks.Arpeggio = &model.Arpeggio{}
			case tStaffText:
				// A name for the staff, written on it — or a change of
				// instrument at the very start, which is the same thing.
				if words, style, ok := b.text(o.body); ok && (strings.Contains(style, "instrumentname") ||
					strings.Contains(style, "instrumentchange") && i == 0 && o.pos == 0) {
					if b.labels == nil {
						b.labels = map[int]string{}
					}
					b.labels[idx] = plainText(words)
					continue
				}
				b.staffText(o, pl.marks)
			}
		}
		for k := range lyrics[barLyrics:] {
			l := &lyrics[barLyrics+k]
			if pl := firstAt(placedHere, l.at, l.voice); pl != nil {
				l.marks = pl.marks
			}
		}
		barLyrics = len(lyrics)
		all = append(all, placedHere...)
		p.Measures = append(p.Measures, m)
	}
	sort.SliceStable(all, func(a, c int) bool { return all[a].at < all[c].at })
	b.hang(all, lines)
	tieUp(all)
	b.sing(lyrics)
	if !hasNotes(p) {
		p.Hidden = true
	}
	return p
}

// lyricRec is one syllable, waiting to be put on its note.
type lyricRec struct {
	at, voice, verse int
	text             string
	endsWord         bool // and so no hyphen after it
	notes            int  // how many notes it is sung over
	marks            *model.Marks
}

// sing puts the syllables on their notes. Sibelius says of each only
// whether a word ends with it; whether it begins one is the syllable
// before it ending one, so they are read in order, verse by verse.
func (b *builder) sing(lyrics []lyricRec) {
	sort.SliceStable(lyrics, func(i, j int) bool { return lyrics[i].at < lyrics[j].at })
	inWord := map[[2]int]bool{}
	for _, l := range lyrics {
		if l.marks == nil {
			b.miss("lyric with no note to be sung on", "lyrics with no note to be sung on")
			continue
		}
		key := [2]int{l.voice, l.verse}
		ly := model.Lyric{Text: l.text, Verse: l.verse}
		switch {
		case !l.endsWord && inWord[key]:
			ly.Syllabic = model.SyllableMiddle
		case !l.endsWord:
			ly.Syllabic = model.SyllableBegin
		case inWord[key]:
			ly.Syllabic = model.SyllableEnd
		default:
			ly.Syllabic = model.SyllableSingle
		}
		ly.Extend = l.endsWord && l.notes > 1
		inWord[key] = !l.endsWord
		l.marks.Lyrics = append(l.marks.Lyrics, ly)
	}
}

// readLyric reads a syllable: its words and the style they are set in,
// which names the verse — then, a fixed way after the style, whether the
// word ends here and how many notes it is held over.
func readLyric(body []byte) (text string, verse int, endsWord bool, notes int, ok bool) {
	at := bytes.Index(body, lyricStyle)
	if at < 4 {
		return
	}
	style, end, ok := readString(body, at-4)
	if !ok {
		return
	}
	text, ok = stringBefore(body, at-4)
	if !ok {
		return
	}
	verse = 1
	if n := len(style); n > 0 && style[n-1] >= '1' && style[n-1] <= '9' {
		verse = int(style[n-1] - '0')
	}
	if end+31 < len(body) {
		endsWord = body[end+27] == 1
		notes = int(body[end+31])
	}
	return plainText(text), verse, endsWord, notes, true
}

// Sibelius's own name for its lyrics styles, spelling included.
var lyricStyle = utf16be("text.staff.space.hypen.lyrics")

// firstAt is the first element at or after a time, in the voice asked for
// or any voice for -1; failing that, the last one before it.
func firstAt(ps []placed, at, voice int) *placed {
	var before *placed
	for i := range ps {
		pl := &ps[i]
		if voice >= 0 && pl.voice != voice {
			continue
		}
		if pl.at >= at {
			return pl
		}
		before = pl
	}
	return before
}

// hang puts each line on the notes it starts and stops on.
func (b *builder) hang(all []placed, lines []line) {
	for _, ln := range lines {
		var first, last *placed
		for i := range all {
			pl := &all[i]
			if pl.voice != ln.voice || pl.at < ln.from || pl.at > ln.to {
				continue
			}
			if first == nil {
				first = pl
			}
			last = pl
		}
		if first == nil {
			b.miss("line with no notes under it", "lines with no notes under them")
			continue
		}
		switch ln.typ {
		case tSlur:
			if first == last {
				continue // a slur over one note is nothing to draw
			}
			first.marks.SlurStart++
			last.marks.SlurStop++
		case tCresc, tDim:
			kind := model.Crescendo
			if ln.typ == tDim {
				kind = model.Diminuendo
			}
			if first == last {
				first.marks.Hairpin = &model.Hairpin{Kind: kind, Alone: true}
				continue
			}
			first.marks.Hairpin = &model.Hairpin{Kind: kind, Start: true}
			last.marks.Hairpin = &model.Hairpin{Kind: kind, Stop: true}
		case tPedal:
			if first == last {
				first.marks.Pedal = &model.PedalMark{Start: true, Stop: true}
				continue
			}
			first.marks.Pedal = &model.PedalMark{Start: true}
			last.marks.Pedal = &model.PedalMark{Stop: true}
		case tOctava:
			first.marks.Octave = &model.OctaveShift{Amount: ln.octave, Start: true}
			if last != first {
				last.marks.Octave = &model.OctaveShift{Amount: ln.octave}
			}
			last.marks.Octave.Stop = true
		}
	}
}

// tieUp ends each tie on the next note of the same pitch in its voice.
func tieUp(all []placed) {
	for i, pl := range all {
		for _, n := range notesOf(pl.el) {
			if !n.TieStart {
				continue
			}
			for _, next := range all[i+1:] {
				if next.voice != pl.voice || next.at <= pl.at {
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

func notesOf(el model.Element) []*model.Note {
	switch e := el.(type) {
	case *model.Note:
		return []*model.Note{e}
	case *model.Chord:
		return e.Notes
	}
	return nil
}

func hasNotes(p *model.Part) bool {
	for _, m := range p.Measures {
		for _, v := range m.Voices {
			for _, e := range v.Elements {
				if len(notesOf(e)) > 0 {
					return true
				}
			}
		}
	}
	return false
}

// element makes a note, a chord or a rest, with its articulations.
func (b *builder) element(nr noteRest, dur model.Duration) (model.Element, *model.Marks) {
	el, mk := bare(nr, dur)
	for i := 0; i < 16; i++ {
		if nr.artic&(0x8000>>i) == 0 {
			continue
		}
		if a, ok := articulations[i]; ok {
			mk.Articulations = append(mk.Articulations, a)
		} else {
			b.miss("articulation of a kind not read yet", "articulations of kinds not read yet")
		}
	}
	return el, mk
}

// articulations are Sibelius's, by their number in its list: the word
// holding them has the first in its top bit.
var articulations = map[int]model.Articulation{
	1:  model.Fermata, // the short, triangular one
	2:  model.Fermata,
	3:  model.Fermata, // the long, square one
	5:  model.DownBow,
	6:  model.UpBow,
	9:  model.Marcato,
	10: model.Accent,
	11: model.Tenuto,
	12: model.Staccatissimo, // the wedge
	13: model.Staccatissimo,
	14: model.Staccato,
}

func bare(nr noteRest, dur model.Duration) (model.Element, *model.Marks) {
	if len(nr.notes) == 0 {
		r := &model.Rest{Dur: dur}
		return r, &r.Marks
	}
	var notes []*model.Note
	for _, n := range nr.notes {
		out := &model.Note{Dur: dur, Pitch: pitch(n.diatonic, n.midi)}
		out.TieStart = n.tied
		notes = append(notes, out)
	}
	// Two voices of a divided section singing the same note are written as
	// a chord of it twice; one notehead is what is printed.
	unique := notes[:0]
	for _, n := range notes {
		dup := false
		for _, u := range unique {
			if u.Pitch == n.Pitch {
				u.TieStart = u.TieStart || n.TieStart
				dup = true
			}
		}
		if !dup {
			unique = append(unique, n)
		}
	}
	notes = unique
	if len(notes) == 1 {
		return notes[0], &notes[0].Marks
	}
	sort.SliceStable(notes, func(i, j int) bool { return notes[i].Pitch.MIDI() < notes[j].Pitch.MIDI() })
	c := &model.Chord{Notes: notes, Dur: dur}
	return c, &c.Marks
}

// pitch spells a note from its staff step and its key.
func pitch(diatonic, midi int) model.Pitch {
	p := model.PitchFromDiatonicIndex(diatonic - 35)
	p.Alter = midi - p.MIDI()
	return p
}

// noteValue is the written length of a note value code: the low four bits
// say which note (10 a whole, 9 a half, 8 a quarter, down to a 128th) and
// the high four how many dots.
func noteValue(code byte) (model.Duration, bool) {
	v, dots := int(code&0x0f), int(code>>4)
	if v < 3 || v > 11 || dots > 3 {
		return model.Duration{}, false
	}
	d := model.Duration{Num: 1, Den: 1}
	if v <= 10 {
		d.Den = 1 << (10 - v)
	} else {
		d.Num = 2 // a breve
	}
	add := d
	for i := 0; i < dots; i++ {
		add = add.Scale(1, 2)
		d = d.Add(add)
	}
	return d.Reduced(), true
}

func ticks(n int) model.Duration {
	return model.Duration{Num: n, Den: ticksPerWhole}.Reduced()
}

// tupletRatio reads a tuplet's figure: three in the time of two. The two
// numbers stand a fixed way after the style the figure is set in.
func tupletRatio(body []byte) (actual, normal int) {
	style := bytes.Index(body, utf16be("text.staff.tuplet"))
	if style < 4 {
		return 0, 0
	}
	_, end, ok := readString(body, style-4)
	if ok && end+0x1e < len(body) {
		a, n := int(body[end+0x1d]), int(body[end+0x1e])
		if a >= 2 && a <= 32 && n >= 1 && n <= 32 {
			return a, n
		}
	}
	// Failing that, the number printed — the string just before the style
	// — in the time of the power of two below it, which is what a figure
	// written alone means.
	figure, ok := stringBefore(body, style-4)
	a, err := strconv.Atoi(strings.TrimSpace(plainText(figure)))
	if !ok || err != nil || a < 2 || a > 32 {
		return 0, 0
	}
	n := 1
	for n*2 < a {
		n *= 2
	}
	return a, n
}

// clef reads a clef object: its body is the clef's name.
func (b *builder) clef(body []byte) (model.Clef, bool) {
	name, _, ok := readString(body, 0)
	if b.doc.legacy != nil && len(body) > 0 {
		name, ok = clefs3[body[0]]
		if !ok {
			b.miss("clef of a kind not read yet", "clefs of kinds not read yet")
			return model.Treble, false
		}
	}
	if !ok || !strings.HasPrefix(name, "clef.") {
		return model.Treble, false
	}
	switch name {
	case "clef.treble":
		return model.Treble, true
	case "clef.bass":
		return model.Bass, true
	case "clef.alto":
		return model.Alto, true
	case "clef.tenor":
		return model.Tenor, true
	case "clef.treble.tenor", "clef.treble.8vb", "clef.treble.optional.8vb":
		return model.Treble8vb, true
	case "clef.percussion", "clef.percussion_2":
		return model.Percussion, true
	}
	if strings.HasPrefix(name, "clef.treble.down") {
		return model.Treble8vb, true // "clef.treble.down.8", the tenor's
	}
	b.miss("clef of a kind not read yet ("+name+")", "clefs of kinds not read yet")
	return model.Treble, false
}

// staffText reads words written on a staff: a dynamic, or anything else as
// a text mark.
func (b *builder) staffText(o object, mk *model.Marks) {
	words, style, ok := b.text(o.body)
	if !ok {
		b.miss("piece of text", "pieces of text")
		return
	}
	plain := plainText(words)
	if plain == "" {
		return
	}
	if strings.Contains(style, "expression") {
		if d, ok := model.DynamicFromName(plain); ok {
			mk.Dynamic = d
			return
		}
		if f := strings.Fields(plain); len(f) > 1 {
			if d, ok := model.DynamicFromName(f[0]); ok {
				mk.Dynamic, mk.DynamicText = d, plain
				return
			}
		}
	}
	if strings.Contains(style, "fingering") {
		mk.Fingering = append(mk.Fingering, plain)
		return
	}
	tm := model.TextMark{Text: plain}
	switch {
	case strings.Contains(style, "technique"):
		tm.Style = model.TextTechnique
	case strings.Contains(style, "plain"):
		tm.Style = model.TextPlain
	}
	mk.Texts = append(mk.Texts, tm)
}

// group braces the staves of one instrument — a piano's two hands.
//
// The staves of one instrument follow each other with its name and its
// kind: a keyboard or a harp, which are the instruments written on more
// than one staff. Two sopranos one after the other are two singers.
func (b *builder) group(s *model.Score) {
	staves := b.doc.staves
	together := func(i, j int) bool {
		if j >= len(s.Parts) || s.Parts[i].Hidden || s.Parts[j].Hidden || s.Parts[i].Name != s.Parts[j].Name {
			return false
		}
		kind := staves[i].instrument
		return kind != "" && kind == staves[j].instrument &&
			(strings.Contains(kind, "keyboard") || strings.Contains(kind, "harp"))
	}
	for i := 0; i < len(s.Parts); {
		j := i
		for together(i, j+1) {
			j++
		}
		if j > i {
			s.Groups = append(s.Groups, model.StaffGroup{
				First: i, Last: j, Symbol: model.GroupBrace, Barlines: true, Name: s.Parts[i].Name,
			})
		}
		i = j + 1
	}

	// A name written on the lower of two unnamed staves as words in the
	// instrument name's style is the pair's name, set between them where a
	// brace's is: a "Piano Reduction" made of a treble staff and a bass
	// staff that were never told they were a piano.
	grouped := func(i int) bool {
		for _, g := range s.Groups {
			if i >= g.First && i <= g.Last {
				return true
			}
		}
		return false
	}
	for j := range s.Parts {
		label, ok := b.labels[j]
		if !ok || label == "" {
			continue
		}
		if j > 0 && s.Parts[j].Name == "" && s.Parts[j-1].Name == "" && !grouped(j) && !grouped(j-1) {
			s.Groups = append(s.Groups, model.StaffGroup{
				First: j - 1, Last: j, Symbol: model.GroupBrace, Barlines: true, Name: label,
			})
			continue
		}
		if s.Parts[j].Name == "" {
			s.Parts[j].Name = label
		}
	}
	sort.SliceStable(s.Groups, func(a, c int) bool { return s.Groups[a].First < s.Groups[c].First })
}

// The readers below are the two layouts' differences, asked of the
// layout the file has: the newer files name their styles and clefs, and
// Sibelius 3 numbers them. See payload3.go.

func (b *builder) text(body []byte) (words, style string, ok bool) {
	if b.doc.legacy != nil {
		return text3(body, b.doc.legacy.styles)
	}
	return text(body)
}

func (b *builder) noteRest(body []byte) (noteRest, error) {
	if b.doc.legacy != nil {
		// Sibelius 3 keeps a note's articulations in the same word as the
		// newer files, by a numbering not yet worked out; they are said
		// and not guessed.
		if len(body) > 3 && body[0]&0x40 == 0 && (body[2] != 0 || body[3] != 0) {
			b.miss("articulation (Sibelius 3's are not read yet)", "articulations (Sibelius 3's are not read yet)")
		}
		return readNoteRest3(body)
	}
	if b.doc.short {
		return readNoteRestShort(body)
	}
	return readNoteRest(body)
}

func (b *builder) tupletRatio(body []byte) (actual, normal int) {
	if b.doc.legacy != nil {
		return tupletRatio3(body)
	}
	return tupletRatio(body)
}
