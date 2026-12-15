/*
 * chordsound.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package model

// ChordSound is how a score's chord symbols are played back.
//
// A chord symbol is an instruction to a player to make something up, and a
// lead sheet played back without one is a tune with no harmony under it.
// So the symbols can be heard: each held from its beat until the next, in
// the rhythm of the slashes where the staff it is written on has them. It is
// a way of hearing the score, not part of it — nothing is written into the
// music, and the notes somebody has written out are not played twice.
type ChordSound struct {
	// Play says the chord symbols are heard at all.
	Play bool `json:",omitempty"`
	// Program is the General MIDI instrument they are played on. Zero is
	// the piano, which is what comps a lead sheet when nothing else does.
	Program Instrument `json:",omitempty"`
	// Level is how loud, against the music written out: one is as loud,
	// and zero means the default, which sits under the tune.
	Level float64 `json:",omitempty"`
}

// DefaultChordLevel is how loud chords are played where nothing is said:
// under the tune, as an accompaniment is.
const DefaultChordLevel = 0.7

// Loudness is the level in force.
func (c ChordSound) Loudness() float64 {
	if c.Level <= 0 {
		return DefaultChordLevel
	}
	if c.Level > 1.5 {
		return 1.5
	}
	return c.Level
}
