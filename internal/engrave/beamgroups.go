/*
 * beamgroups.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import "github.com/stricaud/gscore/internal/model"

// BeamGroups is how one voice of a bar is beamed on the page: runs of the
// voice's element indices, each run joined by a beam.
//
// The same grouping the engraver draws with, for anything that has to say
// what the page shows — a MusicXML file writes the beam on every note, and a
// file that beamed differently from the score it was written from would be
// a second opinion about the music nobody asked for. A beam written by hand
// on a note is honoured here as it is on the page.
//
// Within the bar: a beam the engraver carries over a barline is drawn as one,
// and is two groups here.
func BeamGroups(v *model.Voice, t model.TimeSignature) [][]int {
	if v == nil {
		return nil
	}
	var items []*placed
	at := model.Duration{Num: 0, Den: 1}
	for i, el := range v.Elements {
		p := &placed{start: at, index: i, order: i}
		switch e := el.(type) {
		case *model.Note:
			p.note = e
			p.value, p.dots = written(e.WrittenDuration(e.Dur))
		case *model.Chord:
			p.chord = e
			p.value, p.dots = written(e.WrittenDuration(e.Dur))
		case *model.Rest:
			p.rest = e
			p.value, p.dots = written(e.WrittenDuration(e.Dur))
		case *model.SymbolElement:
			p.symbol = e
			p.value = model.Quarter
		default:
			p.value = model.Quarter
		}
		items = append(items, p)
		at = at.Add(el.Duration())
	}
	var out [][]int
	for _, g := range beamGroupsOfOne(items, t) {
		run := make([]int, len(g))
		for i, p := range g {
			run[i] = p.index
		}
		out = append(out, run)
	}
	return out
}
