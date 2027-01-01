/*
 * scale.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// What scale goes with a named chord.
//
// A chord symbol says which notes are the harmony and leaves the player to
// know which notes lie between them. Somebody improvising over "Gm7" plays
// a scale, and the scale is what they practise beforehand: this says which.
//
// Two readings, and the chart chooses between them.
//
// A symbol with a second chord in square brackets — "Gm7[Am7]" — is the
// way some composers write the scale out themselves: the notes of the
// second chord are added to the notes of the first, and the seven or so
// that makes are the ones to play. Nothing is chosen here; the chart said.
//
// A symbol on its own is read the way it is taught: the scale whose third
// and seventh are the chord's, with whatever the chord alters altered in
// it. A minor seventh takes the Dorian, a dominant the Mixolydian, a major
// seventh the major scale, a half-diminished the Locrian. Those are the
// first scales anybody learns for those chords and not the only ones that
// fit — a practice sheet has to put one scale on the page, and the plain
// one is the one to start from.

package analysis

import (
	"sort"
	"strings"
)

// Spelled is a note as it is written, without its octave: which letter it
// is on — 0 for C up to 6 for B — and how far it is altered from it, in
// semitones.
type Spelled struct {
	Letter int `json:"letter"`
	Alter  int `json:"alter"`
}

var naturalClass = [7]int{0, 2, 4, 5, 7, 9, 11}

// Class is the note as a pitch class, C being nought.
func (s Spelled) Class() int {
	return ((naturalClass[((s.Letter%7)+7)%7]+s.Alter)%12 + 12) % 12
}

// String names it: "B♭", "F♯".
func (s Spelled) String() string {
	out := string("CDEFGAB"[((s.Letter%7)+7)%7])
	for i := 0; i < s.Alter; i++ {
		out += "♯"
	}
	for i := 0; i > s.Alter; i-- {
		out += "♭"
	}
	return out
}

// SpellRoot reads a chord's root or bass — "C", "Eb", "F♯" — as a written
// note.
func SpellRoot(name string) (Spelled, bool) {
	n := strings.NewReplacer("♯", "#", "♭", "b", "♮", "", "=", "").Replace(strings.TrimSpace(name))
	if n == "" || n[0] < 'A' || n[0] > 'G' {
		return Spelled{}, false
	}
	s := Spelled{Letter: strings.IndexByte("CDEFGAB", n[0])}
	for _, c := range n[1:] {
		switch c {
		case '#':
			s.Alter++
		case 'b':
			s.Alter--
		default:
			return Spelled{}, false
		}
	}
	return s, true
}

// above spells the note so many letters and so many semitones above a root:
// the third of E flat is G, on the third letter up, and not F double sharp.
// A note that would need more than two sharps or flats is written as the
// plainer note that sounds the same.
func above(root Spelled, degree, semitones int) Spelled {
	s := Spelled{Letter: ((root.Letter+degree)%7 + 7) % 7}
	want := ((root.Class()+semitones)%12 + 12) % 12
	alter := want - naturalClass[s.Letter]
	for alter > 6 {
		alter -= 12
	}
	for alter < -6 {
		alter += 12
	}
	s.Alter = alter
	if alter > 2 || alter < -2 {
		return plainly(want, root.Alter < 0)
	}
	return s
}

// plainly spells a pitch class with one sharp or flat at most: with a flat
// where the music around it is in flats, and a sharp otherwise.
func plainly(class int, flats bool) Spelled {
	class = ((class % 12) + 12) % 12
	for l, c := range naturalClass {
		if c == class {
			return Spelled{Letter: l}
		}
	}
	for l, c := range naturalClass {
		if flats && (c+11)%12 == class {
			return Spelled{Letter: l, Alter: -1}
		}
		if !flats && (c+1)%12 == class {
			return Spelled{Letter: l, Alter: 1}
		}
	}
	return Spelled{}
}

// Plain is the note written with one sharp or flat at most, where it had
// more: a player reads B flat, not C double flat.
func (s Spelled) Plain() Spelled {
	if s.Alter >= -1 && s.Alter <= 1 {
		return s
	}
	return plainly(s.Class(), s.Alter < 0)
}

// scaleQuality makes a quality one the chord table knows: the signs typed
// as letters, the brackets round an alteration taken off, and the ways of
// writing a major seventh on a minor chord made one.
func scaleQuality(q string) string {
	q = strings.NewReplacer(
		"♯", "#", "♭", "b", "Δ7", "maj7", "Δ", "maj7", "ø7", "m7b5", "ø", "m7b5", "°", "dim",
		"(", "", ")", "", ",", "", " ", "",
	).Replace(strings.TrimSpace(q))
	// "mi7" is a minor seventh, and "m(ma7)" — by now "mma7" — a minor
	// chord with a major seventh.
	if strings.HasPrefix(q, "mi") && !strings.HasPrefix(q, "min") {
		q = "m" + q[2:]
	}
	if strings.HasPrefix(q, "mma7") || strings.HasPrefix(q, "mMa7") {
		q = "mmaj7" + q[4:]
	}
	return q
}

// The scales a chord on its own is given, by their semitones above the
// root, one to a letter.
var (
	sMajor      = [7]int{0, 2, 4, 5, 7, 9, 11}
	sMixolydian = [7]int{0, 2, 4, 5, 7, 9, 10}
	sDorian     = [7]int{0, 2, 3, 5, 7, 9, 10}
	sMelodic    = [7]int{0, 2, 3, 5, 7, 9, 11}
	sLocrian    = [7]int{0, 1, 3, 5, 6, 8, 10}
	sAltered    = [7]int{0, 1, 3, 4, 6, 8, 10}
)

// alterations reads what follows a quality the table knows — "#11" after
// "7b9" — as the degrees it changes: the letter above the root, and the
// semitones. False where something there cannot be read.
func alterations(rest string) ([]Tone, bool) {
	natural := map[string]Tone{"5": {4, 7}, "9": {1, 2}, "11": {3, 5}, "13": {5, 9}}
	var out []Tone
	for rest != "" {
		shift := 0
		switch rest[0] {
		case '#', '+':
			shift = 1
		case 'b', '-':
			shift = -1
		default:
			return nil, false
		}
		rest = rest[1:]
		n := 0
		for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
			n++
		}
		t, ok := natural[rest[:n]]
		if !ok {
			return nil, false
		}
		out = append(out, Tone{Degree: t.Degree, Semitones: t.Semitones + shift})
		rest = rest[n:]
	}
	return out, true
}

// chordNotes is the notes of a chord, spelled from its root: the quality's
// own and whatever is altered after it. False for a quality that cannot be
// read — nothing is guessed, as ChordTones guesses nothing.
func chordNotes(root Spelled, quality string) (tones []Tone, ok bool) {
	// "alt" names a scale and not a note: see chordScale.
	q := strings.Replace(scaleQuality(quality), "alt", "", 1)
	for n := len(q); n >= 0; n-- {
		base, known := ChordTones(q[:n])
		if !known {
			continue
		}
		more, readable := alterations(q[n:])
		if !readable {
			continue
		}
		tones = append([]Tone(nil), base...)
		for _, m := range more {
			replaced := false
			for i, t := range tones {
				if t.Degree%7 == m.Degree%7 && t.Degree != 0 {
					tones[i].Semitones, replaced = m.Semitones, true
				}
			}
			if !replaced {
				tones = append(tones, m)
			}
		}
		return tones, true
	}
	return nil, false
}

// splitBracket takes "m7[Am7]" apart: the quality of the chord itself and
// the chord written in brackets after it, if there is one.
func splitBracket(quality string) (own, second string) {
	i := strings.IndexByte(quality, '[')
	if i < 0 {
		return quality, ""
	}
	second = quality[i+1:]
	if j := strings.LastIndexByte(second, ']'); j >= 0 {
		second = second[:j]
	}
	return quality[:i], strings.TrimSpace(second)
}

// splitChord takes a chord's name apart — "E♭7(♯5)/A♭" — into its root,
// its quality and the bass after the slash.
func splitChord(name string) (root Spelled, quality, bass string, ok bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Spelled{}, "", "", false
	}
	n := 1
	for n < len(name) {
		if name[n] == '#' || name[n] == 'b' {
			n++
			continue
		}
		if strings.HasPrefix(name[n:], "♯") || strings.HasPrefix(name[n:], "♭") {
			n += len("♯")
			continue
		}
		break
	}
	root, ok = SpellRoot(name[:n])
	if !ok {
		return Spelled{}, "", "", false
	}
	quality = name[n:]
	if i := strings.LastIndexByte(quality, '/'); i >= 0 {
		// A slash with a note after it is a bass; "6/9" is a chord.
		if _, isNote := SpellRoot(quality[i+1:]); isNote {
			quality, bass = quality[:i], quality[i+1:]
		}
	}
	return root, quality, bass, true
}

// PracticeScale is the scale to play over a chord symbol, from its root
// upwards, each note once: see the top of this file for how it is chosen.
//
// root, quality and bass are the three parts a chord symbol is kept in. It
// is false where the symbol cannot be read — a root that is not a note, a
// quality nobody here has heard of — and the caller says so.
func PracticeScale(root, quality, bass string) ([]Spelled, bool) {
	r, ok := SpellRoot(root)
	if !ok {
		return nil, false
	}
	own, second := splitBracket(quality)
	tones, ok := chordNotes(r, own)
	if !ok {
		return nil, false
	}

	var notes []Spelled
	have := map[int]bool{}
	add := func(s Spelled) {
		if !have[s.Class()] {
			have[s.Class()] = true
			notes = append(notes, s)
		}
	}

	if second != "" {
		// The chart's own scale: both chords' notes, and their basses.
		for _, t := range tones {
			add(above(r, t.Degree, t.Semitones))
		}
		r2, q2, b2, ok := splitChord(second)
		if !ok {
			return nil, false
		}
		tones2, ok := chordNotes(r2, q2)
		if !ok {
			return nil, false
		}
		for _, t := range tones2 {
			add(above(r2, t.Degree, t.Semitones))
		}
		for _, b := range []string{b2, bass} {
			if s, ok := SpellRoot(b); ok {
				add(s)
			}
		}
	} else {
		for _, s := range chordScale(r, tones, strings.Contains(scaleQuality(own), "alt")) {
			add(s)
		}
		if s, ok := SpellRoot(bass); ok {
			add(s)
		}
	}

	// From the root upwards.
	sort.SliceStable(notes, func(i, j int) bool {
		return (notes[i].Class()-r.Class()+12)%12 < (notes[j].Class()-r.Class()+12)%12
	})
	return notes, true
}

// chordScale is the scale a chord on its own is given.
func chordScale(r Spelled, tones []Tone, altered bool) []Spelled {
	at := map[int]int{}
	for _, t := range tones {
		at[t.Degree%7] = ((t.Semitones % 12) + 12) % 12
	}
	third, hasThird := at[2]
	fifth := at[4]
	seventh, hasSeventh := at[6]

	// A diminished chord has a scale of its own, of eight notes: a tone
	// and a semitone by turns.
	if hasThird && third == 3 && fifth == 6 && (!hasSeventh || seventh == 9) {
		out := make([]Spelled, 0, 8)
		for _, semis := range []int{0, 2, 3, 5, 6, 8, 9, 11} {
			out = append(out, plainly(r.Class()+semis, true))
		}
		out[0] = r
		return out
	}

	base := sMajor
	switch {
	case altered:
		base = sAltered
	case hasThird && third == 3 && fifth == 6:
		base = sLocrian
	case hasThird && third == 3 && hasSeventh && seventh == 11:
		base = sMelodic
	case hasThird && third == 3:
		base = sDorian
	case hasSeventh && seventh == 10:
		base = sMixolydian
	}
	scale := base
	if !altered {
		// Whatever the chord says about a degree is what that degree is.
		for d, semis := range at {
			if d != 0 {
				scale[d] = semis
			}
		}
	}
	out := make([]Spelled, 0, 7)
	for d, semis := range scale {
		out = append(out, above(r, d, semis))
	}
	return out
}
