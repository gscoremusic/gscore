/*
 * opts.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pmw

import (
	"strings"

	"github.com/stricaud/gscore/internal/model"
)

// The options between backslashes after a note: its accents, ornaments,
// stem, notehead, and whether it is a grace note.

// accentNumbers are the accents \a1\ to \a10\ name.
var accentNumbers = map[string]model.Articulation{
	"1": model.Staccato, "2": model.Tenuto, "3": model.Accent,
	"4": model.Staccatissimo, "5": model.Marcato, "6": model.DownBow,
	"7": model.UpBow, "9": model.Stress, "10": model.Staccatissimo,
}

// optionCodes are the codes, longest first where one starts another.
var optionCodes = []string{
	"///", "//", "/",
	"~~|", "~~", "~|", "~",
	"..", ".", "::", ":", "-", ">", "'", ")", "!",
	"ard", "aru", "ar", "a",
	"f!", "f", "g/", "g",
	"nc", "nd", "nh", "nn", "no", "nx", "nz",
	"rt|", "rt", "sd", "sl", "sm", "sp", "su", "sw",
	"t|", "tr#", "tr$", "tr%", "tr", "t",
	"c", "C", "d", "h", "m", "M", "o", "u", "v", "V", "x",
}

// applyOpts does the options to a note, chord or rest, and says whether it
// is a grace note. notes is nil for a rest.
func (r *reader) applyOpts(st *staveState, s string, notes []*model.Note, m *model.Marks) bool {
	grace := false
	art := func(a model.Articulation) {
		for _, x := range m.Articulations {
			if x == a {
				return
			}
		}
		m.Articulations = append(m.Articulations, a)
	}
	head := func(h model.NoteheadKind) {
		if len(notes) > 0 {
			notes[0].Head = h
		}
	}
	for i := 0; i < len(s); {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' {
			i++
			continue
		}
		code := ""
		for _, k := range optionCodes {
			if strings.HasPrefix(s[i:], k) {
				code = k
				break
			}
		}
		if code == "" {
			r.log.add("the note option %q is not one gscore knows", string(c))
			i++
			continue
		}
		i += len(code)
		// A movement after an accent, /u4 and the like, or a bracket.
		skipMove := func() {
			for i+1 < len(s) && s[i] == '/' && strings.IndexByte("udlr", s[i+1]) >= 0 {
				i += 2
				for i < len(s) && (isDigit(s[i]) || s[i] == '.') {
					i++
				}
			}
		}
		switch code {
		case "/", "//", "///":
			if notes != nil {
				m.Tremolo = &model.Tremolo{Strokes: len(code)}
			}
		case "~", "~~":
			art(model.ShortTrill)
		case "~|", "~~|":
			art(model.Mordent)
		case ".":
			art(model.Staccato)
		case "..":
			art(model.Staccatissimo)
		case "-":
			art(model.Tenuto)
		case ">":
			art(model.Accent)
		case "'":
			art(model.Stress)
		case ")":
			if len(notes) > 0 {
				notes[0].Bracketed = true
			}
		case "a":
			j := i
			for j < len(s) && isDigit(s[j]) {
				j++
			}
			if a, ok := accentNumbers[s[i:j]]; ok {
				art(a)
			} else if s[i:j] == "8" {
				art(model.Unstress)
				r.log.add("the ring accent (\\a8\\) is read as an unstressed mark")
			}
			i = j
		case "ar", "aru":
			m.Arpeggio = &model.Arpeggio{}
		case "ard":
			m.Arpeggio = &model.Arpeggio{Down: true}
		case "sp":
			m.Arpeggio = &model.Arpeggio{}
		case "f", "f!":
			art(model.Fermata)
		case "g", "g/":
			if notes != nil {
				grace = true
				if code == "g/" {
					st.slashed = true
				}
			}
		case "nc":
			head(model.HeadCircled)
		case "nh":
			head(model.HeadDiamond)
		case "nx":
			head(model.HeadX)
		case "nn", "nd", "nz":
			if code == "nz" {
				if len(notes) > 0 {
					notes[0].Hidden = true
				}
			}
		case "no":
			m.Stemless = true
		case "o":
			r.log.add("the harmonic circle over a note (\\o\\) is not read")
		case "rt", "rt|", "t|":
			art(model.TurnInverted)
		case "t":
			art(model.Turn)
		case "tr", "tr#", "tr$", "tr%":
			t := &model.Trill{Start: true, Stop: true}
			switch code {
			case "tr#":
				t.Accidental = model.Sharp
			case "tr$":
				t.Accidental = model.Flat
			case "tr%":
				t.Accidental = model.Natural
			}
			m.Trill = t
		case "sd":
			m.Stem = model.StemDown
		case "su":
			m.Stem = model.StemUp
		case "sl":
			if i < len(s) && s[i] == '-' {
				i++
			}
			for i < len(s) && (isDigit(s[i]) || s[i] == '.') {
				i++
			}
		case "sm":
			m.Small = true
		case "d":
			art(model.DownBow)
		case "u":
			art(model.UpBow)
		case "v":
			art(model.Staccatissimo)
		case "V":
			art(model.Marcato)
		case "x":
			m.Articulations = nil
		case "m", "M":
			// A masquerade: the note shown as another. Its length marks
			// follow, and are passed over.
			for i < len(s) && strings.IndexByte("+-=.", s[i]) >= 0 {
				i++
			}
		}
		skipMove()
	}
	return grace
}
