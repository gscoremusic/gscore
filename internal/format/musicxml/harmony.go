/*
 * harmony.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package musicxml

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/stricaud/gscore/internal/model"
)

/*
 * Chord symbols on the way out.
 *
 * gscore keeps a chord symbol as it is printed — "C", "Am7", "B♭maj7(♯11)" —
 * and MusicXML keeps it as what it is: a root, a kind of chord from a fixed
 * list, a bass, and the notes added to or altered in it. Written out as the
 * printed text alone, nothing reading the file could play the chord or
 * transpose it, and a "maj7" came back as whatever the other program prints
 * for a kind it was not told. So the text is read back into its parts, and
 * the way it was printed goes along as the kind's text.
 */

// buildHarmony writes a chord symbol, or nothing where there is no chord in
// it to write.
func buildHarmony(c *model.ChordSymbol) *harmonyElem {
	if c == nil {
		return nil
	}
	if c.Text != "" && c.Root == "" {
		// N.C., or words set like a chord: no chord at all.
		return &harmonyElem{Kind: kindElem{Value: "none", Text: c.Text}}
	}
	step, alter, ok := spellRoot(c.Root)
	if !ok {
		return nil
	}
	h := &harmonyElem{Root: &rootElem{Step: step, Alter: alter}}
	kind, shown, degrees := parseQuality(c.Quality)
	h.Kind = kindElem{Value: kind, Text: shown}
	h.Degrees = degrees
	if c.Bass != "" {
		if bs, ba, ok := spellRoot(c.Bass); ok {
			h.Bass = &rootElem{BassStep: bs, BassAlter: ba}
		}
	}
	return h
}

// spellRoot reads a note name — "Bb", "F#", "E♭" — as a step and an alter.
func spellRoot(s string) (string, float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", 0, false
	}
	step := strings.ToUpper(s[:1])
	if !strings.Contains("ABCDEFG", step) {
		return "", 0, false
	}
	alter := 0.0
	for _, r := range s[1:] {
		switch r {
		case '#', '♯':
			alter++
		case 'b', '♭':
			alter--
		case 'x', '𝄪':
			alter += 2
		case '𝄫':
			alter -= 2
		}
	}
	return step, alter, true
}

// qualityKinds is how each kind of chord is printed, the printed forms
// gscore reads (see chordKinds) and the ones charts use besides.
var qualityKinds = func() map[string]string {
	m := map[string]string{}
	for kind, shown := range chordKinds {
		if kind == "none" {
			continue
		}
		if _, taken := m[shown]; !taken {
			m[shown] = kind
		}
	}
	for shown, kind := range map[string]string{
		"maj": "major", "M": "major", "Δ": "major",
		"min": "minor", "-": "minor",
		"aug": "augmented", "°": "diminished", "o": "diminished",
		"Maj7": "major-seventh", "M7": "major-seventh", "Δ7": "major-seventh",
		"ma7":  "major-seventh",
		"min7": "minor-seventh", "-7": "minor-seventh", "mi7": "minor-seventh",
		"°7": "diminished-seventh", "o7": "diminished-seventh",
		"ø": "half-diminished", "ø7": "half-diminished", "m7(b5)": "half-diminished",
		"-7b5":  "half-diminished",
		"mMaj7": "major-minor", "m(maj7)": "major-minor", "-Δ7": "major-minor",
		"sus": "suspended-fourth",
	} {
		if _, taken := m[shown]; !taken {
			m[shown] = kind
		}
	}
	m[""] = "major"
	return m
}()

// kindNotes is the degrees each kind already holds, for telling an altered
// note from an added one: the ♭5 of a C7♭5 is the fifth altered, and the ♯11
// of a Cmaj7♯11 is an eleventh added.
func kindNotes(kind string) map[int]bool {
	notes := map[int]bool{1: true, 3: true, 5: true}
	switch {
	case strings.Contains(kind, "13th"):
		notes[7], notes[9], notes[11], notes[13] = true, true, true, true
	case strings.Contains(kind, "11th"):
		notes[7], notes[9], notes[11] = true, true, true
	case strings.Contains(kind, "ninth"):
		notes[7], notes[9] = true, true
	case strings.Contains(kind, "seventh"), kind == "dominant",
		kind == "half-diminished", kind == "major-minor":
		notes[7] = true
	case strings.Contains(kind, "sixth"):
		notes[6] = true
	}
	return notes
}

// parseQuality reads a printed quality back into its kind and the notes
// added to it or altered in it. shown is what to give as the kind's text,
// which is the quality as gscore prints it, degrees and all: the degrees are
// for a program that builds the chord, and the text is what was on the page.
func parseQuality(q string) (kind, shown string, degrees []degreeElem) {
	q = strings.TrimSpace(q)
	// The longest printed kind the quality starts with.
	base := ""
	for shownKind := range qualityKinds {
		if strings.HasPrefix(q, shownKind) && len(shownKind) > len(base) {
			base = shownKind
		}
	}
	kind = qualityKinds[base]
	rest := q[len(base):]
	ds, ok := parseDegrees(rest, kindNotes(kind))
	if !ok {
		// Something past the kind that is not a list of degrees. Kept as
		// the text, so it is printed as it was, and the kind still says
		// what the chord is.
		return kind, q, nil
	}
	return kind, q, ds
}

// parseDegrees reads what follows a chord's kind — "(#11)", "b9#11",
// "(add9)", "(no3)" — as the notes added, altered or taken away.
func parseDegrees(s string, has map[int]bool) ([]degreeElem, bool) {
	s = strings.NewReplacer("(", " ", ")", " ", ",", " ", "/", " ",
		"♯", "#", "♭", "b").Replace(s)
	var out []degreeElem
	for _, tok := range strings.Fields(s) {
		for tok != "" {
			kind := ""
			switch {
			case strings.HasPrefix(tok, "add"):
				kind, tok = "add", tok[3:]
			case strings.HasPrefix(tok, "no"):
				kind, tok = "subtract", tok[2:]
			case strings.HasPrefix(tok, "omit"):
				kind, tok = "subtract", tok[4:]
			}
			alter := 0.0
			for tok != "" && (tok[0] == '#' || tok[0] == 'b') {
				if tok[0] == '#' {
					alter++
				} else {
					alter--
				}
				tok = tok[1:]
			}
			i := 0
			for i < len(tok) && unicode.IsDigit(rune(tok[i])) {
				i++
			}
			if i == 0 {
				return nil, false
			}
			v, _ := strconv.Atoi(tok[:i])
			tok = tok[i:]
			if kind == "" {
				kind = "add"
				if has[v] && alter != 0 {
					kind = "alter"
				}
			}
			out = append(out, degreeElem{Value: v, Alter: alter, Type: kind})
		}
	}
	return out, true
}
