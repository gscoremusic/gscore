/*
 * slashes.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Rhythm slashes.
 *
 * Power Tab draws them over the staves of a system: a beat each, played as
 * the chord named above it, or as the one note a slash names. They are read
 * into a staff of their own, over the others, and each slash is given the
 * notes of the chord diagram the file keeps for the chord it is under — so
 * that it sounds and is shown on the tab as what is played. Where the file
 * has no diagram for the chord, it stays a slash: the rhythm, with the
 * voicing left to the player, which is what it was written as.
 */

package powertab

import (
	"sort"
	"strings"
)

// The slash flags. A slash keeps its own, in other bits than a position's.
const (
	slashDotted       = 0x01
	slashDoubleDotted = 0x02
	slashRest         = 0x04
	slashTied         = 0x08
	slashMuted        = 0x10
	slashStaccato     = 0x20
	slashSingleNote   = 0x40
	slashPickUp       = 0x80
	slashPickDown     = 0x100
	slashArpeggioUp   = 0x200
	slashArpeggioDown = 0x400
	slashAccent       = 0x2000
	slashHeavyAccent  = 0x4000
	slashIntoAbove    = 0x8000
	slashIntoBelow    = 0x10000
	slashOutDown      = 0x20000
	slashOutUp        = 0x40000

	// In the beaming byte: a triplet's first, middle and last slash.
	slashTripletStart = 0x20
	slashTripletEnd   = 0x80
	slashTriplet      = 0xe0
)

// hasSlashes says a score has a slash anywhere that is not a rest.
func hasSlashes(sc *score) bool {
	for _, sy := range sc.systems {
		for _, sl := range sy.slashes {
			if sl.data&slashRest == 0 {
				return true
			}
		}
	}
	return false
}

// addSlashStaff gives every system of a score a staff more, after the most
// any of them has, holding its slashes as positions. It says which staff
// that is, or -1 for a score with no slashes to play.
func (b *builder) addSlashStaff(sc *score, staves int) int {
	if !hasSlashes(sc) {
		return -1
	}
	// The chord in force carries from system to system, as it is read.
	var current *chordName
	for si := range sc.systems {
		sy := &sc.systems[si]
		for len(sy.staves) < staves {
			sy.staves = append(sy.staves, staff{}) // a system with fewer staves than others
		}
		chords := append([]chordText{}, sy.chords...)
		sort.SliceStable(chords, func(i, j int) bool { return chords[i].position < chords[j].position })
		slashes := append([]slash{}, sy.slashes...)
		sort.SliceStable(slashes, func(i, j int) bool { return slashes[i].position < slashes[j].position })

		var st staff
		// A slash under the same chord as the one before it plays what
		// that one played, so a single note goes on sounding until the
		// chord changes. Counted afresh in each system.
		var prevChord *chordName
		var prevNotes []note
		ci := 0
		for _, sl := range slashes {
			for ci < len(chords) && chords[ci].position <= sl.position {
				current = &chords[ci].name
				ci++
			}
			p := position{position: sl.position, data: slashData(sl)}
			if sl.beaming&slashTriplet != 0 {
				p.beaming = 2<<3 | 1 // three in the time of two, as a position keeps it
			}
			if sl.data&slashRest == 0 {
				var notes []note
				switch {
				case sl.data&slashSingleNote != 0:
					str, fret := int(sl.data>>24)&0x7, int(sl.data>>27)
					notes = []note{{stringFret: str<<5 | fret}}
				case current != nil && current == prevChord:
					notes = append([]note{}, prevNotes...)
				case current != nil:
					notes = b.diagramNotes(sc, *current)
				}
				prevChord, prevNotes = current, notes
				p.notes = slashNotes(notes, sl.data)
				p.slash = len(p.notes) == 0
			}
			st.voices[0] = append(st.voices[0], p)
		}
		sy.staves = append(sy.staves, st)
	}
	return staves
}

// slashData is a slash's length and marks written as a position's.
func slashData(sl slash) uint32 {
	d := uint32(1) << ((sl.data >> 21) & 0x7) << 24
	for _, f := range []struct{ from, to uint32 }{
		{slashDotted, posDotted}, {slashDoubleDotted, posDoubleDotted}, {slashRest, posRest},
		{slashStaccato, posStaccato}, {slashPickUp, posPickUp}, {slashPickDown, posPickDown},
		{slashArpeggioUp, posArpeggioUp}, {slashArpeggioDown, posArpeggioDown},
		{slashAccent, posAccent}, {slashHeavyAccent, posHeavyAccent},
	} {
		if sl.data&f.from != 0 {
			d |= f.to
		}
	}
	if sl.beaming&slashTripletStart != 0 {
		d |= posTupletStart
	}
	if sl.beaming&slashTripletEnd != 0 {
		d |= posTupletEnd
	}
	return d
}

// slashNotes is the notes a slash plays, each marked with what the slash
// says of all of them: tied, damped, slid into or out of.
func slashNotes(from []note, data uint32) []note {
	out := make([]note, len(from))
	for i, n := range from {
		n.flags = 0
		n.slide = 0
		if data&slashTied != 0 {
			n.flags |= noteTied
		}
		if data&slashMuted != 0 {
			n.flags |= noteMuted
		}
		into, outOf := uint32(0), uint32(0)
		switch {
		case data&slashIntoBelow != 0:
			into = 1
		case data&slashIntoAbove != 0:
			into = 2
		}
		switch {
		case data&slashOutDown != 0:
			outOf = 3
		case data&slashOutUp != 0:
			outOf = 4
		}
		if into != 0 || outOf != 0 {
			n.slide = 'd'<<24 | into<<16 | outOf<<8
		}
		out[i] = n
	}
	return out
}

// diagramNotes is the notes of the chord diagram the file keeps for a chord
// name: the one named exactly so, or failing that one for the same chord
// written at another place on the neck.
func (b *builder) diagramNotes(sc *score, c chordName) []note {
	if c.formula&0x10 != 0 {
		return nil // no chord
	}
	same := func(d diagram) bool {
		return d.name.key == c.key && d.name.formula&0x1f == c.formula&0x1f && d.name.mods == c.mods
	}
	found := -1
	for i, d := range sc.diagrams {
		if d.name == c {
			found = i
			break
		}
		if found < 0 && same(d) {
			found = i
		}
	}
	if found < 0 {
		return nil
	}
	var notes []note
	for str, fret := range sc.diagrams[found].frets {
		if fret < 0x20 && str < 8 {
			notes = append(notes, note{stringFret: str<<5 | fret})
		}
	}
	return notes
}

// guitarsOf is the guitars a change sets on a staff, or on the slashes.
func guitarsOf(gi guitarIn, slashes bool) int {
	if slashes {
		return gi.slashes
	}
	return gi.guitars
}

// guitarChanges is where the guitars playing on a staff change, in the
// order they come — or on the slashes, for the staff the slashes are on.
// A change that sets none says nothing.
func guitarChanges(sc *score, staff int, slashes bool) []guitarIn {
	var out []guitarIn
	for _, gi := range sc.guitarIns {
		if guitarsOf(gi, slashes) == 0 || !slashes && gi.staff != staff {
			continue
		}
		out = append(out, gi)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].system != out[j].system {
			return out[i].system < out[j].system
		}
		return out[i].position < out[j].position
	})
	return out
}

// guitarNames is the names of the guitars a change sets, as they are
// written over the staff where they come in.
func guitarNames(sc *score, set int) string {
	var names []string
	for n := 0; n < 8; n++ {
		if set&(1<<n) == 0 {
			continue
		}
		name := ""
		for _, g := range sc.guitars {
			if g.number == n {
				name = strings.TrimSpace(g.name)
			}
		}
		if name == "" || strings.EqualFold(name, "Untitled") {
			name = "Guitar " + string(rune('1'+n))
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}
