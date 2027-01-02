/*
 * phrase.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package singing

import (
	"math"
	"sort"
	"strings"
)

// Note is one note of a line to be sung.
type Note struct {
	// Key is the pitch as it sounds, a MIDI number.
	Key int
	// Start and Dur are when it begins and how long it lasts, in seconds.
	Start, Dur float64
	// Text is the syllable under the note. A note with none carries the
	// syllable before it on: a melisma.
	Text string
	// Joins says the syllable belongs to the word the syllable before it
	// began — the "kle" of "twin-kle".
	Joins bool
}

// Syllable is what a note with no words is sung on.
const Syllable = "la"

// The models want a little silence before the first sound and after the
// last, counted in their frames.
const (
	headFrames = 8
	tailFrames = 8
)

// group is the sounds that begin together at one moment: a note's vowel and
// what follows it, up to the consonants that lead into the next note —
// which belong to the group before, because a consonant is sung before the
// beat and the vowel on it.
type group struct {
	posMs  float64
	tone   int
	sounds []string
}

// speech is how the words of a line are said.
type speech struct {
	// say is the sounds of a word, or nothing where it is not known: a
	// dictionary's Sounds, or that with a pronouncer behind it.
	say func(word string) []string
	// spelled says the words are read from their letters, and so that a
	// part of one can be read as well as the whole.
	spelled bool
	// mute is the sound of an e that is written and not said, in a language
	// that has one, as the voice's sounds.
	mute []string
}

// spell turns a line of notes into the sounds to sing and when each group
// of them begins. The first group is the silence before the line, with the
// consonants that lead into its first note.
//
// has reports a sound the voice can make. Words nothing knows how to say
// are sung on a plain vowel, and named in the second answer.
func spell(notes []Note, sp speech, d *Dict, has func(string) bool) ([]group, []string) {
	// The syllables, each with the note it begins on.
	type syllable struct {
		text  string
		joins bool
		note  int
	}
	var syllables []syllable
	for i, n := range notes {
		switch {
		case plain(n.Text) != "":
			syllables = append(syllables, syllable{text: plain(n.Text), joins: n.Joins && len(syllables) > 0, note: i})
		case len(syllables) == 0:
			// Nothing to carry on: a line with no words is sung on "la".
			syllables = append(syllables, syllable{text: Syllable, note: i})
		}
	}
	wordless := true
	for _, n := range notes {
		if plain(n.Text) != "" {
			wordless = false
		}
	}
	if wordless {
		syllables = syllables[:0]
		for i := range notes {
			syllables = append(syllables, syllable{text: Syllable, note: i})
		}
	}

	sounds := func(text string) []string {
		var out []string
		for _, s := range sp.say(text) {
			if has(s) {
				out = append(out, s)
			}
		}
		return out
	}
	vowel := plainVowel(sp.say, d, has)

	groups := []group{{posMs: notes[0].Start*1000 - 500, tone: notes[0].Key, sounds: []string{"SP"}}}
	var unknown []string
	// place puts a word's sounds on the notes its syllables begin on: each
	// vowel on the next of them, the consonants before a vowel into the
	// group before.
	place := func(said []string, on []int) {
		start := make([]bool, len(said))
		any := false
		for i, s := range said {
			if !d.Vowel(s) {
				continue
			}
			any = true
			// In "twin" the w leans on the vowel and begins the note with it.
			if i >= 2 && d.glide(said[i-1]) && !d.Vowel(said[i-2]) {
				start[i-1] = true
			} else {
				start[i] = true
			}
		}
		if !any {
			start[0] = true
		}
		next := 0
		for i, s := range said {
			if start[i] && next < len(on) {
				n := notes[on[next]]
				groups = append(groups, group{posMs: n.Start * 1000, tone: n.Key})
				next++
			}
			groups[len(groups)-1].sounds = append(groups[len(groups)-1].sounds, s)
		}
	}
	for i := 0; i < len(syllables); {
		j := i + 1
		for j < len(syllables) && syllables[j].joins {
			j++
		}
		word := syllables[i:j]
		text := ""
		var on []int
		for _, s := range word {
			text += s.text
			on = append(on, s.note)
		}
		said := sounds(text)
		if sp.spelled && len(said) > 0 {
			said = sungOut(said, word[len(word)-1].text, len(word), sp.mute, d)
		}
		if len(said) > 0 {
			place(said, on)
		} else {
			// Not a word the dictionary has. Its syllables may be: a name,
			// or a language written a syllable to a note.
			missed := false
			for _, s := range word {
				said := sounds(s.text)
				if len(said) == 0 {
					said, missed = vowel, true
				}
				place(said, []int{s.note})
			}
			if missed {
				unknown = append(unknown, text)
			}
		}
		i = j
	}
	return groups, unknown
}

// sungOut is a word read from its letters, made to fill the notes it is
// written under: said is its sounds, last its last syllable as written, and
// notes how many syllables it is written in.
//
// Speech has fewer syllables than song. "Lune" is said in one and sung in
// two, lu-ne, the e that speech drops being given a note of its own; so a
// word in a language with such an e, a vowel short of its notes and ending
// in a syllable that is nothing but one, is given it back. A word still
// short of its notes is answered with nothing, and is then read a syllable
// at a time, each as it is written under its note: the sa-me-di that is
// said "sam-di".
func sungOut(said []string, last string, notes int, mute []string, d *Dict) []string {
	vowels := 0
	for _, s := range said {
		if d.Vowel(s) {
			vowels++
		}
	}
	if vowels >= notes {
		return said
	}
	if vowels == notes-1 && len(mute) > 0 && isMute(last) {
		return append(append([]string(nil), said...), mute...)
	}
	return nil
}

// isMute reports a syllable with no vowel but an e speech leaves out: the
// ne of lune, and as silent the ses of roses and the tent of chantent. The
// u of que and gue is no vowel, only how the consonant is written.
func isMute(syllable string) bool {
	s := strings.ToLower(syllable)
	for _, end := range []string{"ent", "es", "e"} {
		if !strings.HasSuffix(s, end) {
			continue
		}
		before := strings.NewReplacer("qu", "q", "gu", "g").Replace(strings.TrimSuffix(s, end))
		return !strings.ContainsAny(before, "aeiouyàâäæéèêëîïôöœùûüÿ")
	}
	return false
}

// plainVowel is what a word the dictionary does not have is sung on: "la"
// where the voice can say it, and else an open vowel.
func plainVowel(say func(string) []string, d *Dict, has func(string) bool) []string {
	for _, word := range []string{Syllable, "a", "ah"} {
		var out []string
		for _, s := range say(word) {
			if has(s) {
				out = append(out, s)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	var vowels []string
	for s, kind := range d.kind {
		if kind == "vowel" && s != "SP" && s != "AP" && has(s) {
			vowels = append(vowels, s)
		}
	}
	sort.Slice(vowels, func(i, j int) bool {
		// An "a" before the rest, whatever the language it is filed under.
		ai, aj := strings.HasSuffix(vowels[i], "a"), strings.HasSuffix(vowels[j], "a")
		if ai != aj {
			return ai
		}
		return vowels[i] < vowels[j]
	})
	if len(vowels) > 0 {
		return vowels[:1]
	}
	return []string{"SP"}
}

// msToFrames counts durations in frames the way the models were trained to
// be given them: rounding the running total, so that the frames of a line
// add up to the line.
func msToFrames(ms []float64, frameMs float64) []int64 {
	out := make([]int64, len(ms))
	total, before := 0.0, int64(0)
	for i, d := range ms {
		total += math.Max(0, d)
		frame := int64(math.RoundToEven(total/frameMs + 0.5))
		out[i] = frame - before
		before = frame
	}
	return out
}

// fitSum makes a row of frame counts add up to a total, taking the
// difference from its end.
func fitSum(frames []int64, total int64) []int64 {
	out := append([]int64(nil), frames...)
	if len(out) == 0 {
		return out
	}
	sum := int64(0)
	for _, f := range out {
		sum += f
	}
	out[len(out)-1] += total - sum
	for i := len(out) - 1; i > 0 && out[i] < 0; i-- {
		out[i-1] += out[i]
		out[i] = 0
	}
	if out[0] < 0 {
		out[0] = 0
	}
	return out
}

// spans is how long each group lasts: to the next one, and the last to the
// end of the line.
func spans(groups []group, endMs float64) []float64 {
	out := make([]float64, len(groups))
	for i, g := range groups {
		next := endMs
		if i+1 < len(groups) {
			next = groups[i+1].posMs
		}
		out[i] = next - g.posMs
	}
	return out
}

// guess is how long each sound lasts, in frames, when the voice has no
// model to say: a consonant is short and a vowel takes what is left. Only
// the proportions matter, since align fits them to the notes.
func guess(groups []group, d *Dict, frameMs float64) []float32 {
	var out []float32
	for _, g := range groups {
		for _, s := range g.sounds {
			if d.Vowel(s) {
				out = append(out, float32(240/frameMs))
			} else {
				out = append(out, float32(70/frameMs))
			}
		}
	}
	return out
}

// align fits the lengths a model gave the sounds to the notes: each group
// is stretched or squeezed to begin where its note begins, except the
// consonants before the first note, which keep the length they were given
// and end where that note begins. The answer is when each sound after the
// opening silence begins, in milliseconds.
func align(lengths []float32, groups []group, endMs, frameMs float64) []float64 {
	stretch := func(of []float32, ratio, end float64) []float64 {
		sum := 0.0
		for _, v := range of {
			sum += float64(v)
		}
		at := end - sum*ratio
		out := make([]float64, 0, len(of))
		for _, v := range of {
			out = append(out, at)
			at += float64(v) * ratio
		}
		return out
	}
	// Where each group's sounds end in the row, and the moment they end.
	type point struct {
		index int
		ms    float64
	}
	var points []point
	n := 0
	for i, g := range groups {
		n += len(g.sounds)
		next := endMs
		if i+1 < len(groups) {
			next = groups[i+1].posMs
		}
		points = append(points, point{n, next})
	}
	positions := stretch(lengths[1:points[0].index], frameMs, points[0].ms)
	for i := 0; i+1 < len(points); i++ {
		of := lengths[points[i].index:points[i+1].index]
		sum := 0.0
		for _, v := range of {
			sum += math.Max(float64(v), 1e-3)
		}
		positions = append(positions, stretch(of, (points[i+1].ms-points[i].ms)/sum, points[i+1].ms)...)
	}
	// A model can give a sound no length at all, or the arithmetic a hair
	// less than none: time does not run backwards.
	for i := 1; i < len(positions); i++ {
		if positions[i] < positions[i-1] {
			positions[i] = positions[i-1]
		}
	}
	return positions
}

// timeline is the notes as the pitch model wants them: a rest before the
// first, the notes, a rest after the last, each with its length in frames.
// A rest takes the pitch of the note beside it.
func timeline(notes []Note, startMs, frameMs float64, total int64) (dur []int64, midi []float32, rest []bool) {
	ms := []float64{notes[0].Start*1000 - startMs}
	midi = []float32{float32(notes[0].Key)}
	rest = []bool{true}
	for _, n := range notes {
		ms = append(ms, n.Dur*1000)
		midi = append(midi, float32(n.Key))
		rest = append(rest, false)
	}
	ms = append(ms, tailFrames*frameMs)
	midi = append(midi, float32(notes[len(notes)-1].Key))
	rest = append(rest, true)
	return fitSum(msToFrames(ms, frameMs), total), midi, rest
}

// wordsOf divides a rendered line's sounds into words the way the models
// that take words want: a word begins at each vowel, the opening silence
// and the closing one are words of their own.
func wordsOf(sounds []string, frames []int64, d *Dict) (div, dur []int64) {
	var vowels []int
	for i := 1; i < len(sounds)-1; i++ {
		if d.Vowel(sounds[i]) {
			vowels = append(vowels, i)
		}
	}
	if len(vowels) == 0 {
		vowels = []int{len(sounds) - 2}
	}
	div = append(div, int64(vowels[0]))
	for i := 1; i < len(vowels); i++ {
		div = append(div, int64(vowels[i]-vowels[i-1]))
	}
	div = append(div, int64(len(sounds)-1-vowels[len(vowels)-1]), 1)
	at := 0
	for _, n := range div {
		sum := int64(0)
		for j := 0; j < int(n); j++ {
			sum += frames[at+j]
		}
		dur = append(dur, sum)
		at += int(n)
	}
	return div, dur
}

// glide is the pitch of each frame when the voice has no model for it: the
// written notes, sliding from one to the next over a short moment so that
// a leap is sung and not switched.
func glide(notes []Note, startMs, frameMs float64, total int) []float32 {
	const slideMs = 70
	out := make([]float32, total)
	for f := range out {
		t := startMs + float64(f)*frameMs
		i := sort.Search(len(notes), func(i int) bool { return notes[i].Start*1000 > t }) - 1
		if i < 0 {
			i = 0
		}
		p := float64(notes[i].Key)
		if i+1 < len(notes) {
			// Begin sliding just before the next note, arrive just after.
			if into := t - (notes[i+1].Start*1000 - slideMs/2); into > 0 {
				p += (float64(notes[i+1].Key) - p) * 0.5 * (1 - math.Cos(math.Pi*math.Min(1, into/slideMs)))
			}
		}
		if i > 0 {
			if into := t - (notes[i].Start*1000 - slideMs/2); into < slideMs {
				from := float64(notes[i-1].Key)
				p = from + (float64(notes[i].Key)-from)*0.5*(1-math.Cos(math.Pi*math.Max(0, math.Min(1, into/slideMs))))
			}
		}
		out[f] = float32(p)
	}
	return out
}
