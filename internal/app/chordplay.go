/*
 * chordplay.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"math"
	"sort"
	"strings"

	"github.com/stricaud/gscore/internal/analysis"
	"github.com/stricaud/gscore/internal/model"
)

/*
 * The chord symbols, heard.
 *
 * A lead sheet is a tune and the harmony under it, and played back with the
 * tune alone it is half of what was written. So where the score asks for it
 * (model.ChordSound) every chord symbol is played the way somebody reading
 * the chart would at the simplest: the chord, from its beat until the next
 * one, struck again at each bar it is still in force — and where the staff
 * it is written on has slashes, in their rhythm, which is what slashes ask
 * a player to do.
 *
 * Played, not written. Nothing here touches the score, and the notes heard
 * are not the score's: they have no notehead to light up and belong to no
 * staff, so they come after every staff the score has, which keeps them on
 * a channel of their own in a MIDI file.
 *
 * A chord named on two staves at the same moment — the guitar and the piano
 * of a combo, both given the changes — is heard once, and from the chord
 * staff where there is one: that is the staff whose chords are the piece's.
 */

// Where the chords are voiced: the bass note in the octave under the bass
// clef's middle, the rest close together from about middle C, which is where
// a pianist's left and right hands comp.
const (
	chordBassLow  = 36 // C2
	chordUpperLow = 55 // G3: the lowest an upper note is put
	// chordGateHeld is how much of a held chord sounds, and chordGateSlash
	// how much of a slash's: struck in rhythm, a chord is let go before the
	// next stroke or the strokes run together into one held chord.
	chordGateHeld  = 0.96
	chordGateSlash = 0.8
)

// heardChord is one chord symbol at its moment of the bar.
type heardChord struct {
	at   float64 // whole notes from the start of the bar
	c    *model.ChordSymbol
	from *model.Part
}

// addChordSymbols plays the score's chord symbols, where it asks for them,
// over the timeline the written music has already been laid on.
//
// unheard says whether a staff is left out of the step a bar of the
// performance belongs to, where the score has a playing plan, and is nil
// where it has none. A staff that is not played is not heard — neither its
// notes nor the chords written over it — so a step that is a drum solo is
// not accompanied by the changes of the tune.
func addChordSymbols(out *Playback, s *model.Score, order []int,
	starts []float64, tempos []model.Tempo, unheard func(step int, p *model.Part) bool) {

	cs := s.ChordSound
	if !cs.Play || len(order) == 0 {
		return
	}
	program := cs.Program
	velocity := int(math.Round(float64(velocityOf(nil, model.MF)) * cs.Loudness()))
	if velocity < 1 {
		velocity = 1
	}
	if velocity > 127 {
		velocity = 127
	}
	part := len(s.Parts)

	// The staves the chords are read from, the chord staves first. A staff
	// put away is not heard, unless it is a chord staff: its chords are
	// still printed, over the staff at the top, and are still the piece's.
	var staves []*model.Part
	for _, chordStaff := range []bool{true, false} {
		for _, p := range s.Parts {
			if p.ChordStaff != chordStaff || p.Mirrors() {
				continue
			}
			if p.Hidden && !p.ChordStaff {
				continue
			}
			staves = append(staves, p)
		}
	}

	var carry *heardChord
	for step, mi := range order {
		if step >= len(starts) {
			break
		}
		barStart := starts[step]
		perWhole := wholeNoteSeconds(tempos, mi)
		if perWhole <= 0 {
			continue
		}
		barEnd := out.Duration
		if step+1 < len(starts) {
			barEnd = starts[step+1]
		}
		barLen := (barEnd - barStart) / perWhole
		if barLen <= 0 {
			continue
		}

		chords := chordsInBar(staves, mi)
		// A bar with no symbol of its own is still in the chord before it,
		// and that chord is struck again where it begins.
		if (len(chords) == 0 || chords[0].at > 1e-9) && carry != nil {
			chords = append([]heardChord{{at: 0, c: carry.c, from: carry.from}}, chords...)
		}
		for i, h := range chords {
			end := barLen
			if i+1 < len(chords) {
				end = chords[i+1].at
			}
			if end <= h.at {
				continue
			}
			pitches := chordVoicing(h.c)
			if len(pitches) == 0 {
				continue // "N.C.", or a name that says no chord to play
			}
			// Still the chord in force for the bars after, and not
			// played here.
			if unheard != nil && unheard(step, h.from) {
				continue
			}
			for _, st := range strokes(h.from, mi, h.at, end) {
				gate := chordGateSlash
				if st.held {
					gate = chordGateHeld
				}
				for _, m := range pitches {
					out.Events = append(out.Events, Event{
						MIDI:     m,
						Start:    barStart + st.at*perWhole,
						Dur:      (st.end - st.at) * perWhole,
						Velocity: velocity,
						Part:     part,
						Program:  int(program),
						Family:   program.Family().String(),
						Gate:     gate,
					})
				}
			}
		}
		if len(chords) > 0 {
			last := chords[len(chords)-1]
			carry = &last
			if len(chordVoicing(last.c)) == 0 {
				carry = nil // no chord holds past "N.C."
			}
		}
	}
}

// chordsInBar is every chord symbol written in one bar, in order, each
// moment once: from the first of the staves to name a chord there.
func chordsInBar(staves []*model.Part, mi int) []heardChord {
	seen := map[int64]bool{}
	var out []heardChord
	for _, p := range staves {
		if mi >= len(p.Measures) {
			continue
		}
		for _, v := range p.Measures[mi].Voices {
			if v == nil {
				continue
			}
			at := 0.0
			for _, el := range v.Elements {
				if mk := marksOf(el); mk != nil && mk.Chord != nil {
					key := int64(math.Round(at * 1e6))
					if !seen[key] {
						seen[key] = true
						out = append(out, heardChord{at: at, c: mk.Chord, from: p})
					}
				}
				at += el.Duration().Float()
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at < out[j].at })
	return out
}

// stroke is one sounding of a chord, in whole notes from the bar's start.
type stroke struct {
	at, end float64
	held    bool
}

// strokes is when a chord sounds between two moments of a bar: once, held
// through, unless the staff it is written on has slashes there — the rhythm
// a chart asks the chords to be played in — and then once for each slash.
// A rest among the slashes is silence, as it would be for the player.
func strokes(p *model.Part, mi int, from, to float64) []stroke {
	var out []stroke
	slashed := false
	if p != nil && mi < len(p.Measures) {
		for _, v := range p.Measures[mi].Voices {
			if v == nil {
				continue
			}
			at := 0.0
			for _, el := range v.Elements {
				d := el.Duration().Float()
				if at >= from-1e-9 && at < to-1e-9 && slashElement(el) {
					slashed = true
					end := math.Min(at+d, to)
					out = append(out, stroke{at: at, end: end})
				}
				at += d
			}
			if slashed {
				break // one line of slashes is the rhythm
			}
		}
	}
	if !slashed {
		return []stroke{{at: from, end: to, held: true}}
	}
	return out
}

// slashElement says an element is written with slash noteheads: a beat or
// a rhythm to comp on.
func slashElement(el model.Element) bool {
	switch n := el.(type) {
	case *model.Note:
		return isSlash(n.Head, n.Percussion)
	case *model.Chord:
		if len(n.Notes) == 0 {
			return false
		}
		for _, cn := range n.Notes {
			if !isSlash(cn.Head, cn.Percussion) {
				return false
			}
		}
		return true
	}
	return false
}

// chordVoicing is the notes a chord symbol is played as: its bass — the
// root, or the note after the slash — low, and the chord's own notes close
// together above it. Nothing for a symbol that is not a chord, such as
// "N.C.", or one whose root cannot be read.
//
// A quality this program does not know is played as the longest beginning
// of it that it does: "7(b9,#11)" as a seventh. Played, that is the chord
// with its colour missing, which is a smaller mistake than silence in the
// middle of a tune; written into a score it would be a wrong note, which is
// why analysis.ChordTones itself guesses nothing.
func chordVoicing(c *model.ChordSymbol) []int {
	if c == nil || strings.TrimSpace(c.Text) != "" {
		return nil
	}
	root, ok := rootClass(c.Root)
	if !ok {
		return nil
	}
	tones := qualityTones(c.Quality)
	bass := root
	if b, ok := rootClass(c.Bass); ok && strings.TrimSpace(c.Bass) != "" {
		bass = b
	}
	out := []int{chordBassLow + bass}
	for _, t := range tones {
		m := chordUpperLow + ((root+t.Semitones-chordUpperLow)%12+12)%12
		out = append(out, m)
	}
	sort.Ints(out[1:])
	// The same note twice is one note.
	keep := out[:1]
	for _, m := range out[1:] {
		if m != keep[len(keep)-1] {
			keep = append(keep, m)
		}
	}
	return keep
}

// qualityTones is the notes of a quality, or of the longest beginning of
// it that is known; a triad where nothing of it is.
func qualityTones(q string) []analysis.Tone {
	// Δ7 before Δ: the triangle is the major seventh already, and read
	// sign by sign FΔ7 came out as maj77.
	q = strings.NewReplacer("♯", "#", "♭", "b", "Δ7", "maj7", "Δ", "maj7", "ø", "m7b5", "°", "dim").
		Replace(strings.TrimSpace(q))
	for n := len(q); n > 0; n-- {
		if t, ok := analysis.ChordTones(q[:n]); ok {
			return t
		}
	}
	if t, ok := analysis.ChordTones(""); ok {
		return t
	}
	return []analysis.Tone{{Degree: 0, Semitones: 0}, {Degree: 2, Semitones: 4}, {Degree: 4, Semitones: 7}}
}

// rootClass reads a chord's root or bass — "C", "Eb", "F♯" — as a pitch
// class, C being nought.
func rootClass(name string) (int, bool) {
	n := strings.NewReplacer("♯", "#", "♭", "b").Replace(strings.TrimSpace(name))
	pc, ok := pitchClass[n]
	return pc, ok
}
