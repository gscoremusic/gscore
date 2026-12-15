/*
 * blank.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	gscorefmt "github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/model"
)

// blankBook says a document holds nothing anybody wrote: one score, and
// that score what a new one is — one staff of empty bars — wherever its
// cursor was moved to and whatever bar was picked up.
//
// Such a score is not work. Keeping a copy of it and offering it back
// after gscore stopped is asking somebody whether they want to recover
// nothing, which is what "Unsaved work" over an empty bar was.
func blankBook(book []*model.Score) bool {
	if len(book) != 1 {
		return false
	}
	s := book[0]
	// The cheap tests first, so that a score with music in it is not
	// written out twice to find that out.
	if s == nil || len(s.Parts) != 1 || len(s.Parts[0].Measures) > 64 {
		return false
	}
	for _, m := range s.Parts[0].Measures {
		if m == nil || len(m.Drawings) > 0 {
			return false
		}
		for _, v := range m.Voices {
			if v == nil {
				continue
			}
			for _, el := range v.Elements {
				if _, rest := el.(*model.Rest); !rest {
					return false
				}
			}
		}
	}
	// A new score of as many bars, rested the way gscore rests a new one,
	// against this one rested the same way: a bar whose rest was deleted
	// holds nothing, and is as empty as one that holds the rest.
	fresh := model.NewScore()
	for len(fresh.Parts[0].Measures) < len(s.Parts[0].Measures) {
		fresh.Parts[0].AppendMeasure()
	}
	restEmptyMeasures(fresh)
	rested := s.Clone()
	for _, m := range rested.Parts[0].Measures {
		keep := m.Voices[:0]
		for _, v := range m.Voices {
			if v != nil {
				keep = append(keep, v)
			}
		}
		m.Voices = keep
		if len(m.Voices) == 0 {
			m.Voices = []*model.Voice{{}}
		}
	}
	restEmptyMeasures(rested)
	return gscorefmt.SameMusic(rested, fresh)
}
