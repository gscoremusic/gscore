/*
 * gap.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The gaps of a polymetric score, shown where the score is being written.
 *
 * A staff of such a score is laid into bars that are as long as the
 * stretch between two barlines whatever is written in them, so a bar that
 * holds too little leaves a silence with no rest to say so, and everything
 * after it is that much late. On the page that looks like nothing at all:
 * the bar is drawn as wide as its notes need and the next one follows. A
 * staff came to run two and a half beats past the last barline of its
 * piece that way, with every note of it right and four silences nobody
 * could see.
 *
 * So the editor is shown them: a rest for each, in red, as long as the
 * silence is. Never on paper — it is not a rest anybody wrote — and never
 * something to pick up: it is not in the score.
 */

package engrave

import "github.com/stricaud/gscore/internal/model"

// gapColour is the red a gap's rest is drawn in: what is wrong with the
// bar, and plainly not something written in it.
const gapColour = "#d0312d"

// GapPos is where a gap is drawn: one of the red rests that stand for it.
type GapPos struct {
	Part    int     `json:"part"`
	Measure int     `json:"measure"`
	X       float64 `json:"x"`
	Top     float64 `json:"top"`
	Bottom  float64 `json:"bottom"`
}

// gapView is the score with a rest written into each of its gaps, for the
// engraver to lay out as it would any hidden rest and draw in red.
//
// A copy, as deep as the bars that change and no deeper: the score itself
// is not touched, and the notes are the same notes. The rests are listed,
// so that the engraver can keep them out of everything that says what the
// score holds — they take no number, answer no click and do not fill
// their bar.
type gapView struct {
	score *model.Score
	rests map[*model.Rest]bool
	// short is how much of each bar that was changed is gap.
	short map[*model.Measure]model.Duration
}

func viewOfGaps(s *model.Score) gapView {
	view := gapView{score: s}
	if !s.Polymetric() {
		return view
	}
	for pi, p := range s.Parts {
		gaps := s.Gaps(p)
		if len(gaps) == 0 {
			continue
		}
		if view.rests == nil {
			shown := *s
			shown.Parts = append([]*model.Part(nil), s.Parts...)
			view.score = &shown
			view.rests = map[*model.Rest]bool{}
			view.short = map[*model.Measure]model.Duration{}
		}
		part := *p
		part.Measures = append([]*model.Measure(nil), p.Measures...)
		for _, g := range gaps {
			bar := *p.Measures[g.Measure]
			bar.Voices = append([]*model.Voice(nil), bar.Voices...)
			voice := *bar.Voices[0]
			voice.Elements = append([]model.Element(nil), voice.Elements...)
			for _, d := range model.Spell(g.Dur) {
				r := &model.Rest{Dur: d, Hidden: true}
				view.rests[r] = true
				voice.Elements = append(voice.Elements, r)
			}
			bar.Voices[0] = &voice
			part.Measures[g.Measure] = &bar
			view.short[&bar] = g.Dur
		}
		view.score.Parts[pi] = &part
	}
	return view
}

// gapRest says an element is one of the rests standing for a gap.
func (e *engraver) gapRest(el model.Element) bool {
	r, ok := el.(*model.Rest)
	return ok && e.gaps.rests[r]
}
