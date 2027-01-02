/*
 * pairing.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package model

import "errors"

// Pairing a tab staff with a staff of pitches.
//
// A Guitar Pro file is tablature and nothing else: every track it holds
// becomes a staff of string-and-fret numbers, because that is what the file
// says and an importer that invented anything more would be guessing. But
// tablature says where to put a finger and not what the note is, so a player
// learning to read, or anyone else in the room reading from the same page,
// has nothing to go on.
//
// The notes are there already. A fret on a string is a pitch — the importer
// works it out as it reads, which is what makes the file play — so the staff
// of pitches is not new music and not a transcription. It is the same music
// written the other way, and that is exactly what Part.MirrorOf is for: one
// staff holds the music, the other shows it, and nothing can drift because
// there is only one copy.
//
// Which staff holds it matters. The music moves up to the new staff and the
// tab becomes the mirror, rather than the other way round, because that is
// the shape the editor already builds when somebody picks "guitar — notation
// and tablature" from the instrument list. One shape, understood everywhere,
// beats two that have to be told apart.

// PairWithNotation puts a staff of pitches above every staff written as
// tablature alone, and joins the two with a rule and run-through barlines —
// the way guitar music is printed, which says one player reading one line
// written twice rather than two players.
//
// A staff already paired with something is left as it is, and so is one that
// holds no tab. It reports how many staves it added, so a caller can say
// nothing when there was nothing to do.
func (s *Score) PairWithNotation() int {
	if s == nil {
		return 0
	}
	added := 0
	// Backwards, so that each insertion only disturbs indexes past the one
	// being looked at and the ones still to come keep their numbers.
	for i := len(s.Parts) - 1; i >= 0; i-- {
		p := s.Parts[i]
		if p == nil || p.Tab == nil || p.MirrorOf != nil {
			continue
		}
		if s.mirroredBy(i) >= 0 {
			continue // already shown a second way somewhere
		}

		// The staff of pitches is this staff over again, without the
		// tuning and with the music: a tab staff carries the clef the
		// importer chose for the instrument, which is the clef the notes
		// want too — Treble8vb for a guitar, bass for a bass.
		above := *p
		above.Tab = nil
		above.MirrorOf = nil

		// The tab keeps the tuning and gives up the music. Named once, over
		// the pair: a name beside both staves says there are two guitars.
		p.Measures = nil
		p.Name = ""

		s.Parts = append(s.Parts, nil)
		copy(s.Parts[i+1:], s.Parts[i:])
		s.Parts[i] = &above
		ShiftStaffIndexes(s, i, 1)

		at := i
		p.MirrorOf = &at
		s.Groups = append(s.Groups, StaffGroup{
			First: i, Last: i + 1, Symbol: GroupLine,
			Barlines: true, Name: above.Name,
		})
		added++
	}
	return added
}

// PairWithTab puts a tablature under staff i, showing that staff's music
// in the tuning given, and joins the two the way a guitar part is printed.
//
// The other way round from PairWithNotation and the same shape when it is
// done: the staff of pitches goes on holding the music and the tab under it
// holds none, so a note written on either is a note on both and there is
// nothing to keep in step. Nothing is transcribed — a pitch is a fret on a
// string in a given tuning, which the engraver reads off as it draws, and a
// note somebody later moves to another string says so on the note.
//
// Refused, in words, for a staff it makes no sense for: one that is a tab
// already, one that has one, a drum's, and one that is itself the second
// writing of another.
func (s *Score) PairWithTab(i int, tab *Tablature) error {
	switch {
	case s == nil || i < 0 || i >= len(s.Parts) || s.Parts[i] == nil:
		return errors.New("no such staff")
	case tab == nil:
		return errors.New("a tablature needs a tuning")
	}
	p := s.Parts[i]
	switch {
	case p.MirrorOf != nil:
		return errors.New("that staff is already the tablature of the one above it")
	case p.Tab != nil:
		return errors.New("that staff is written as tablature already")
	case p.Clef.IsPercussion():
		return errors.New("a drum staff has no pitches to write a tablature of")
	case s.mirroredBy(i) >= 0:
		return errors.New("that staff has its tablature already")
	}

	below := *p
	below.Name = "" // named once, over the pair
	below.Tab = tab
	below.Measures = nil
	below.Hidden = false
	at := i
	below.MirrorOf = &at

	s.Parts = append(s.Parts, nil)
	copy(s.Parts[i+2:], s.Parts[i+1:])
	s.Parts[i+1] = &below
	ShiftStaffIndexes(s, i+1, 1)
	// A family the staff was the last of takes the tab in with it: left
	// outside, the guitar's bracket ended between the guitar and its own
	// tablature.
	for g := range s.Groups {
		if s.Groups[g].Last == i && s.Groups[g].First < i {
			s.Groups[g].Last = i + 1
		}
	}
	s.Groups = append(s.Groups, StaffGroup{
		First: i, Last: i + 1, Symbol: GroupLine,
		Barlines: true, Name: p.Name,
	})
	return nil
}

// mirroredBy is the staff showing staff i's music a second way, or -1.
func (s *Score) mirroredBy(i int) int {
	for j, p := range s.Parts {
		if p != nil && p.MirrorOf != nil && *p.MirrorOf == i {
			return j
		}
	}
	return -1
}

// ShiftStaffIndexes renumbers everything that points at a staff by index,
// after delta staves have been put in at or taken out from `at`.
//
// A tablature says which staff it shows by that staff's number, and a staff
// added or taken away above it changes every number after it. Left alone, a
// guitar's tab ends up naming whatever staff has fallen into that place — or
// itself, after which it shows nothing at all, which is how a pair came out
// empty the first time a staff was removed above it.
//
// A mirror whose staff has gone stops being one. It keeps its tuning and its
// ruling and simply holds nothing, which is a staff somebody can see and
// delete, rather than a dangling reference nothing explains.
//
// Both the mirrors and the groups, always together: they are two kinds of
// reference to the same numbering, and renumbering one without the other
// leaves a brace drawn round the wrong pair of staves.
func ShiftStaffIndexes(s *Score, at, delta int) {
	if s == nil {
		return
	}
	for i, p := range s.Parts {
		if p == nil || p.MirrorOf == nil {
			continue
		}
		n := *p.MirrorOf
		if n >= at {
			n += delta
		}
		// A staff whose music has gone shows what it has, which is
		// nothing, rather than pointing off the end of the score.
		if n < 0 || n >= len(s.Parts) || n == i {
			p.MirrorOf = nil
			continue
		}
		p.MirrorOf = &n
	}
	var kept []StaffGroup
	for _, g := range s.Groups {
		if g.First >= at {
			g.First += delta
		}
		if g.Last >= at {
			g.Last += delta
		}
		if g.First < 0 || g.Last >= len(s.Parts) || g.Last <= g.First {
			continue
		}
		kept = append(kept, g)
	}
	s.Groups = kept
	s.Plan.shiftStaves(at, delta)
}
