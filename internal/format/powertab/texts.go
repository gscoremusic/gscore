/*
 * texts.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The words of a Power Tab score that are not attached to a note: the text
 * placed freely on the page, and the names of the guitars where they come
 * in on a staff.
 */

package powertab

import (
	"strings"

	"github.com/stricaud/gscore/internal/model"
)

// over is the staff a mark over a bar goes on: the slashes, where the bar
// has any, since they are drawn over the other staves; the lead staff
// otherwise.
func (b *builder) over(sy *system, bb *bar, lead int) int {
	if b.slashAt >= 0 && b.slashAt < len(sy.staves) {
		for _, p := range sy.staves[b.slashAt].voices[0] {
			if inBar(p.position, *bb) {
				return b.slashAt
			}
		}
	}
	return lead
}

// middleLine is the note on the middle line of a staff in a clef, where a
// slash is written.
func middleLine(c model.Clef) model.Pitch {
	if c == model.Bass {
		return model.Pitch{Step: model.StepD, Octave: 3}
	}
	return model.Pitch{Step: model.StepB, Octave: 3} // the guitar's clef sounds an octave down
}

// texts writes the words placed freely on the page. Power Tab keeps them
// where they are drawn and not where they belong, so each is put on the
// system it stands over, at the position under its left edge — the
// section names ("Verse:", "Chorus:") at a system's head, mostly, and the
// odd word to the player.
func (b *builder) texts(sc *score, bars []bar, parts []*model.Part, lead int) {
	for _, f := range sc.texts {
		text := strings.TrimSpace(strings.ReplaceAll(f.text, "\r\n", "\n"))
		if text == "" {
			continue
		}
		si := systemAt(sc, f.at)
		if si < 0 {
			b.miss("text placed freely on the page", "texts placed freely on the page")
			continue
		}
		sy := &sc.systems[si]
		pos := positionAt(sy, f.at.left-sy.at.left, f.at.right-sy.at.left)
		bb := barAt(bars, si, pos, true)
		if bb == nil {
			b.miss("text placed freely on the page", "texts placed freely on the page")
			continue
		}
		on := b.over(sy, bb, lead)
		mk := marksOf(elementAt(sy, on, bb, parts[on].Measures[bb.measures[0]], pos))
		if mk == nil {
			b.miss("text placed freely on the page", "texts placed freely on the page")
			continue
		}
		mk.Texts = append(mk.Texts, model.TextMark{Text: text, Style: model.TextDirection})
	}
}

// systemAt is the system a rectangle on the page is drawn over: the first
// that ends below its top. Past the last, it is the last.
func systemAt(sc *score, r rect) int {
	for i, sy := range sc.systems {
		if sy.at.bottom > r.top {
			return i
		}
	}
	return len(sc.systems) - 1
}

// positionAt is the position words drawn from left to right across a
// system are about, as Power Tab lays a system out — the clef, the opening
// key and time signatures, and then the positions at an even spacing.
//
// Words that run across a barline are the name of the bar it opens:
// "Verse:" and "Chorus:" are drawn starting a little before the line they
// stand over, and are no less about the bar after it. Otherwise it is the
// last position at or before their left edge.
func positionAt(sy *system, left, right int) int {
	if sy.spacing <= 0 {
		return 0
	}
	at := func(i int) int { return firstX(sy) + (i+1)*sy.spacing }
	for _, l := range sy.bars {
		if x := at(l.position); x >= left && x <= right {
			return l.position
		}
	}
	i := 0
	for at(i) < left {
		i++
	}
	if i == 0 {
		return 0
	}
	return i - 1
}

// firstX is how far into a system its first position is drawn: past the
// clef and the key and time signatures it opens with.
func firstX(sy *system) int {
	first := 22 // the clef, with room on either side
	key, time := 0, 0
	if sy.start.key&0x10 != 0 {
		n := sy.start.key & 0x0f
		if n > 7 {
			n -= 7
		}
		key = 6 * n
	}
	if sy.start.time&0x100000 != 0 {
		time = 18
	}
	first += key + time
	if key > 0 && time > 0 {
		first += 3
	}
	if sy.start.kind == barSingle {
		first++
	} else {
		first += sy.spacing
	}
	return first
}

// guitarTexts names the guitars over a staff where they come in, on every
// staff different guitars take turns on. A staff only one guitar ever
// plays is named for it, and needs nothing more.
func (b *builder) guitarTexts(sc *score, bars []bar, parts []*model.Part, states []*staffState) {
	for i, st := range states {
		if !st.byChange {
			continue
		}
		for _, gi := range guitarChanges(sc, i, st.slashes) {
			if gi.system >= len(sc.systems) {
				continue
			}
			bb := barAt(bars, gi.system, gi.position, true)
			if bb == nil {
				continue
			}
			sy := &sc.systems[gi.system]
			mk := marksOf(elementAt(sy, i, bb, parts[i].Measures[bb.measures[0]], gi.position))
			if mk == nil {
				continue
			}
			mk.Texts = append(mk.Texts, model.TextMark{
				Text: guitarNames(sc, guitarsOf(gi, st.slashes)), Style: model.TextTechnique,
			})
		}
	}
}
