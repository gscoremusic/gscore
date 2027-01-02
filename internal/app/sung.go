/*
 * sung.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

// A staff sung by a singing voice, in the performance.
//
// The performance is the one everything else plays: the notes, in seconds,
// with the repeats taken and the playing plan followed. A sung staff's
// notes are taken out of what the soundfonts play and given to the voice
// instead, a line at a time — a line being what is sung between two
// silences, which is how a voice is asked to sing and how a singer does.
// What comes back is sound, and it is added to the soundfonts' before the
// level is set.
//
// A line is sung once and kept. Singing is slower than playing — a few
// times faster than the music on a good machine, and the models take a
// moment to open — so a line the score has not changed since is not sung
// again, and while the piece plays the lines ahead are sung before they are
// reached.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/ort"
	"github.com/stricaud/gscore/internal/singing"
	"github.com/stricaud/gscore/internal/synth"
)

// What makes a line.
const (
	// lineBreath is the least silence that ends a line. Less than this is
	// not a breath but the space between two notes, and is sung through.
	lineBreath = 0.15
	// lineLongest is where a line with no silence in it is cut anyway: the
	// models are given the whole line at once.
	lineLongest = 30.0
	// lineEarly is how long before its first note a line's sound can
	// begin — the consonants that lead into it — and lineLate how long
	// after its last note it can still be heard.
	lineEarly = 1.0
	lineLate  = 0.5
)

// sungLevel is how loud a line is sung: the level its sounding stretches
// are brought to, as a root mean square against full scale.
//
// Voices do not come out alike. Of the two gscore lists, one sings eight
// decibels louder than the other given the same line, and neither level
// means anything: nothing tells the models how loud to sing. So each line is
// measured and set to one level, which on a song with a piano under it,
// through the soundfont gscore ships, is a few decibels in front of the
// piano — where a singer stands.
const sungLevel = 0.05

// levelOf is how much to multiply a line's sound by to bring it to
// sungLevel. Measured on the stretches that sound and not on the silences
// round them and the breaths between words, which would make a line with
// long rests in it come out louder than one without.
func levelOf(pcm []float32) float64 {
	const frame = 2048
	var squares []float64
	loudest := 0.0
	for at := 0; at+frame <= len(pcm); at += frame {
		sum := 0.0
		for _, v := range pcm[at : at+frame] {
			sum += float64(v) * float64(v)
		}
		squares = append(squares, sum/frame)
		loudest = math.Max(loudest, sum/frame)
	}
	if loudest == 0 {
		return 1
	}
	sum, n := 0.0, 0
	for _, sq := range squares {
		// Within twenty decibels of the loudest: what is sung.
		if sq >= loudest/100 {
			sum += sq
			n++
		}
	}
	gain := sungLevel / math.Sqrt(sum/float64(n))
	// A line that came out all but silent is not brought up to a roar.
	return math.Min(gain, 8)
}

// sungLine is one line of a sung staff.
type sungLine struct {
	// start and end are when its first note begins and its last ends, in
	// seconds from the beginning of the piece.
	start, end float64
	voice      *singing.Voice
	lang       string
	// notes are timed from the line's first note.
	notes []singing.Note

	once sync.Once
	got  *singing.Sung
	// gain brings what was sung to the level a line is heard at.
	gain float64
}

// key names what the line sounds like: the voice, the language, and every
// note and word of it. Two lines with one key are one sound.
func (l *sungLine) key() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%s\n", l.voice.Dir, l.lang)
	for _, n := range l.notes {
		fmt.Fprintf(&b, "%d %d %d %t %q\n", n.Key,
			int(math.Round(n.Start*1000)), int(math.Round(n.Dur*1000)), n.Joins, n.Text)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// kept is the lines that have been sung, so that a line is sung once.
var kept struct {
	sync.Mutex
	lines   map[string]*singing.Sung
	order   []string
	samples int
}

// keptSamples is how much sound is kept: about ten minutes of it, which is
// a hundred megabytes and more than one song's worth of voice.
const keptSamples = 600 * 44100

func keepSung(key string, got *singing.Sung) {
	kept.Lock()
	defer kept.Unlock()
	if kept.lines == nil {
		kept.lines = map[string]*singing.Sung{}
	}
	if _, ok := kept.lines[key]; ok {
		return
	}
	kept.lines[key] = got
	kept.order = append(kept.order, key)
	kept.samples += len(got.PCM)
	for kept.samples > keptSamples && len(kept.order) > 1 {
		old := kept.order[0]
		kept.order = kept.order[1:]
		kept.samples -= len(kept.lines[old].PCM)
		delete(kept.lines, old)
	}
}

// sung is the line's sound, sung now if it has not been. Nothing, where it
// could not be: the line is then silent, and the reason is said once on the
// terminal — a performance is not stopped for a line.
func (l *sungLine) sung() *singing.Sung {
	l.once.Do(func() {
		key := l.key()
		kept.Lock()
		got := kept.lines[key]
		kept.Unlock()
		if got != nil {
			l.got, l.gain = got, levelOf(got.PCM)
			return
		}
		engine, err := singEngine()
		if err == nil {
			singers.render.Lock()
			got, err = engine.Sing(l.voice, l.lang, l.notes)
			singers.render.Unlock()
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "gscore: a line could not be sung: %v\n", err)
			return
		}
		// A line sung before its language's pronunciation could be fetched
		// is words on a plain vowel, and not the line to keep.
		if name := singing.PronunciationOf(l.lang); name == "" || pronunciationDir(name) != "" {
			keepSung(key, got)
		}
		l.got, l.gain = got, levelOf(got.PCM)
	})
	return l.got
}

// singingOf is the sung staves of one performance.
type singingOf struct {
	lines   []*sungLine // in the order they are heard
	stopped atomic.Bool
}

// add mixes the singing into a stretch of the performance. It is what the
// synthesizer is given as synth.Also.
func (so *singingOf) add(left, right []float64, from float64, rate int) {
	to := from + float64(len(left))/float64(rate)
	for _, l := range so.lines {
		if l.start-lineEarly > to || l.end+lineLate < from {
			continue
		}
		got := l.sung()
		if got == nil || len(got.PCM) < 2 {
			continue
		}
		// When the first of its samples is heard, and so where in them
		// this stretch begins. Read between two samples, because the
		// voice's rate is its own and the performance's is the listener's.
		begin := l.start - got.Lead
		step := float64(got.Rate) / float64(rate)
		pos := (from - begin) * float64(got.Rate)
		for i := range left {
			if pos >= 0 {
				k := int(pos)
				if k+1 >= len(got.PCM) {
					break
				}
				frac := pos - float64(k)
				v := (float64(got.PCM[k])*(1-frac) + float64(got.PCM[k+1])*frac) * l.gain
				left[i] += v
				right[i] += v
			}
			pos += step
		}
	}
}

// ahead sings the lines that are still to come, in order, so that they are
// ready when the performance reaches them. Run beside a performance that is
// being listened to; stop ends it.
func (so *singingOf) ahead(from float64) {
	for _, l := range so.lines {
		if so.stopped.Load() {
			return
		}
		if l.end+lineLate < from {
			continue
		}
		l.sung()
	}
}

// soon is how far ahead of where a performance starts a line is sung
// before the performance is let begin.
//
// The first line sung after gscore is opened waits for the models to be
// opened as well, which is a few seconds. A line that near would be reached
// before it was ready, and the page would play a hole where it should be;
// waiting for it first is a start a moment late and nothing missing. Lines
// further off are sung while the music plays, which is several times
// faster than they are listened to.
const soon = 6.0

// begin sings the lines a performance starting at a moment reaches at once.
func (so *singingOf) begin(from float64) {
	for _, l := range so.lines {
		if l.end+lineLate >= from && l.start-lineEarly <= from+soon {
			l.sung()
		}
	}
}

func (so *singingOf) stop() {
	if so != nil {
		so.stopped.Store(true)
	}
}

// also is the singing as the synthesizer takes it, or nothing where no
// staff is sung.
func (so *singingOf) also() synth.Also {
	if so == nil {
		return nil
	}
	return so.add
}

// singingFor finds the staves of a score that are sung, on a machine that
// can sing them: the staff names a voice, the voice is here with what it
// needs, and the staff has notes. Those staves are marked in opt, so that
// the soundfonts leave them to the voice, and what is answered sings them.
//
// A staff whose voice is not here is not marked, and is played by its
// instrument as it always was: a score sent to somebody without the voice
// still plays.
func singingFor(s *model.Score, pb Playback, opt *synth.Options) *singingOf {
	if !ort.Available() {
		return nil
	}
	var so *singingOf
	for pi, p := range s.Parts {
		if p.Singer == "" {
			continue
		}
		v, err := singerVoice(p.Singer)
		if err != nil || voiceMissing(v) != "" {
			continue
		}
		lines := sungLines(s, pb, pi, v, singerLang(v, p.SingerLang))
		if len(lines) == 0 {
			continue
		}
		if so == nil {
			so = &singingOf{}
		}
		so.lines = append(so.lines, lines...)
		if opt.Sung == nil {
			opt.Sung = map[int]bool{}
		}
		opt.Sung[pi] = true
	}
	if so != nil {
		sort.SliceStable(so.lines, func(i, j int) bool { return so.lines[i].start < so.lines[j].start })
	}
	return so
}

// singerLang is the language a voice is given a staff's words in: the one
// the staff names where the voice has it, and else the voice's first. A
// voice of one language has none to name.
func singerLang(v *singing.Voice, lang string) string {
	langs := v.Languages()
	for _, l := range langs {
		if l == lang {
			return l
		}
	}
	if len(langs) > 0 {
		return langs[0]
	}
	return ""
}

// sungLines is one staff's notes as the lines a voice sings.
//
// One note at a time, which is what a voice has: of the notes that begin
// together the highest is sung, and a note still sounding when the next
// begins is cut to it. The words are the lyrics under the notes — the
// first verse the first time a bar is played, the second the second time,
// where there is one.
func sungLines(s *model.Score, pb Playback, part int, v *singing.Voice, lang string) []*sungLine {
	p := s.Parts[part]
	refs := baseRefs(s)[part]

	// Where each numbered element is, and what it is.
	type where struct {
		bar int
		el  model.Element
	}
	at := map[int]where{}
	for bi, m := range p.Measures {
		for i, vd := range m.Ordered() {
			at[refs[bi]+i] = where{bar: bi, el: vd.El}
		}
	}
	// Which time through a bar a moment is: the bar is played once for
	// each time it stands in the performance's order of bars.
	passAt := func(bar int, t float64) int {
		n := 0
		for _, m := range pb.Measures {
			if m.Index == bar && m.Start <= t+1e-6 {
				n++
			}
		}
		return n
	}

	type sungNote struct {
		singing.Note
		ref, pass int
	}
	var notes []sungNote
	for _, e := range pb.Events {
		if e.Part != part || e.Drum != 0 || e.Dur <= 0 {
			continue
		}
		n := sungNote{Note: singing.Note{Key: e.MIDI, Start: e.Start, Dur: e.Dur}, ref: e.Ref}
		if w, ok := at[e.Ref]; ok {
			n.pass = passAt(w.bar, e.Start)
		}
		notes = append(notes, n)
	}
	sort.SliceStable(notes, func(i, j int) bool {
		if math.Abs(notes[i].Start-notes[j].Start) > 0.001 {
			return notes[i].Start < notes[j].Start
		}
		return notes[i].Key > notes[j].Key
	})
	// One at a time.
	mono := notes[:0]
	for _, n := range notes {
		if len(mono) > 0 {
			last := &mono[len(mono)-1]
			if n.Start-last.Start <= 0.001 {
				continue // under the note already taken
			}
			if last.Start+last.Dur > n.Start {
				last.Dur = n.Start - last.Start
			}
		}
		mono = append(mono, n)
	}
	notes = mono

	// The words. An element sounded more than once in one pass — a trill,
	// a tremolo — says its syllable on the first of its notes.
	for i := range notes {
		n := &notes[i]
		if i > 0 && notes[i-1].ref == n.ref && notes[i-1].pass == n.pass {
			continue
		}
		w, ok := at[n.ref]
		if !ok {
			continue
		}
		if ly, ok := lyricFor(marksOf(w.el), n.pass); ok {
			n.Text = ly.Text
			n.Joins = ly.Syllabic == model.SyllableMiddle || ly.Syllabic == model.SyllableEnd
		}
	}

	var lines []*sungLine
	var line *sungLine
	for _, n := range notes {
		if line != nil {
			gap := n.Start - line.end
			if gap >= lineBreath || n.Start-line.start >= lineLongest {
				line = nil
			} else if gap > 0 {
				// Sung through: the note before is held up to this one.
				line.notes[len(line.notes)-1].Dur += gap
			}
		}
		if line == nil {
			line = &sungLine{start: n.Start, voice: v, lang: lang}
			lines = append(lines, line)
		}
		note := n.Note
		note.Start -= line.start
		line.notes = append(line.notes, note)
		line.end = n.Start + n.Dur
	}
	return lines
}

// lyricFor is the syllable under a note for one time through it: that
// verse's where the note has one, and else its first.
func lyricFor(m *model.Marks, pass int) (model.Lyric, bool) {
	if m == nil || len(m.Lyrics) == 0 {
		return model.Lyric{}, false
	}
	first := m.Lyrics[0]
	for _, ly := range m.Lyrics {
		if ly.Verse == pass {
			return ly, true
		}
		if ly.Verse < first.Verse {
			first = ly
		}
	}
	return first, true
}
