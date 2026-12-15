/*
 * token.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package kern

import (
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/model"
)

// A **kern token is one event of one spine: a note, a rest, or a chord of
// notes written side by side with spaces between them. Each note is its
// length, its pitch and whatever is written on it, in characters:
//
//	(4.aa-z)   a dotted quarter A flat, the second above middle C's octave
//	           up one more, sforzando, under a slur that starts and ends on it
//	24ggLL     a sixteenth-note triplet G, opening two beams
//	4F 4A- 4c  a chord of three quarters
//
// Pitch is the letter, repeated for each octave away from middle C's:
// c is middle C, cc the C above it and C the C below. The length is the
// reciprocal of the fraction of a whole note it is, so 4 is a quarter, 8
// an eighth, and 24 — a twenty-fourth of a whole note — a sixteenth in a
// triplet.

// token is one event, read.
type token struct {
	rest   bool
	notes  []noteTok
	dur    model.Duration // what it takes of the bar; nothing for a grace
	base   int            // the plain note value it is written as: 4, 8, 16
	tuplet [2]int         // actual and normal, where it is in a tuplet
	grace  bool
	// slashed is an acciaccatura, the grace note with a stroke through it.
	slashed bool
	hidden  bool

	slurStart, slurStop int
	beamStart, beamStop int
	stem                model.Stem
	artics              []model.Articulation
	trill               bool
	arpeggio            bool
	sforzando           bool
}

// noteTok is one note of a token.
type noteTok struct {
	pitch            model.Pitch
	tieStart, tieEnd bool
	// forced shows the accidental whatever the key and the bar say, and
	// parens puts it in brackets: an editor's.
	forced, parens bool
}

// parseToken reads a token. ok is false for one that is not a note or a
// rest at all.
func parseToken(s string, miss func(string)) (*token, bool) {
	t := &token{}
	var durs []string
	for i, sub := range strings.Fields(s) {
		n, d, ok := t.parseNote(sub, i == 0)
		if !ok {
			continue
		}
		durs = append(durs, d)
		if !t.rest {
			t.notes = append(t.notes, n)
		}
	}
	if len(durs) == 0 {
		return nil, false
	}
	// Every note of a chord is usually the same length; where one is not,
	// the chord is as long as its first. A grace note is often written
	// with none, and is then drawn as an eighth.
	if t.grace && strings.Trim(durs[0], ".") == "" {
		durs[0] = "8"
	}
	dur, base, tup, ok := length(durs[0])
	if !ok {
		miss("note of the length " + durs[0])
	}
	t.base, t.tuplet = base, tup
	if t.grace {
		t.dur = model.Duration{Num: 0, Den: 1}
	} else {
		t.dur = dur
	}
	return t, true
}

// parseNote reads one note of a token, into the token for what is written
// on the event as a whole. It gives the note and its length as written.
func (t *token) parseNote(s string, first bool) (noteTok, string, bool) {
	var n noteTok
	var dur strings.Builder
	letter, count := byte(0), 0
	alter, hasAccidental := 0, false
	// last is what the character before was, for the ones that say
	// something about it: y hides it, X and i are about an accidental.
	last := byte(0)
	undo := func() {
		switch last {
		case 'z':
			t.sforzando = false
		case 'T', 't':
			t.trill = false
		case '\'', '`', '~', '^', ';', 'M', 'm', 'W', 'w', 'S', '$', 'u', 'v':
			if len(t.artics) > 0 {
				t.artics = t.artics[:len(t.artics)-1]
			}
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9', c == '%' && dur.Len() > 0:
			dur.WriteByte(c)
		case c == '.':
			// A dot, wherever it is in the token, belongs to the length.
			dur.WriteByte(c)
		case c >= 'a' && c <= 'g', c >= 'A' && c <= 'G':
			if letter == 0 || c == letter {
				letter = c
				count++
			}
		case c == 'r':
			t.rest = true
		case c == '#':
			alter++
			hasAccidental = true
		case c == '-':
			alter--
			hasAccidental = true
		case c == 'n':
			hasAccidental = true
		case c == 'X':
			if last == '#' || last == '-' || last == 'n' {
				n.forced = true
			}
		case c == 'i':
			if last == '#' || last == '-' || last == 'n' {
				n.forced, n.parens = true, true
			}
		case c == 'y':
			switch {
			case last == 'y':
				// yy: not drawn at all.
				t.hidden = true
			case last == 'r' || (last >= 'a' && last <= 'g') || (last >= 'A' && last <= 'G') ||
				(last >= '0' && last <= '9') || last == 0:
				t.hidden = true
			default:
				undo()
			}
		// A slur belongs to the event, and is written on whichever note of
		// a chord the encoder put it on — the last as often as the first.
		case c == '(':
			t.slurStart++
		case c == ')':
			t.slurStop++
		case c == '[':
			n.tieStart = true
		case c == ']':
			n.tieEnd = true
		case c == '_':
			n.tieStart, n.tieEnd = true, true
		case c == 'L':
			t.beamStart++
		case c == 'J':
			t.beamStop++
		case c == '/':
			t.stem = model.StemUp
		case c == '\\':
			t.stem = model.StemDown
		case c == '\'':
			if last == '\'' {
				break
			}
			t.addArtic(model.Staccato)
		case c == '`':
			t.addArtic(model.Staccatissimo)
		case c == '~':
			t.addArtic(model.Tenuto)
		case c == '^':
			if last == '^' {
				t.dropArtic(model.Accent)
				t.addArtic(model.Marcato)
				break
			}
			t.addArtic(model.Accent)
		case c == ';':
			t.addArtic(model.Fermata)
		case c == 'z':
			t.sforzando = true
		case c == 'T', c == 't':
			t.trill = true
		case c == 'M', c == 'm':
			t.addArtic(model.Mordent)
		case c == 'W', c == 'w':
			t.addArtic(model.ShortTrill)
		case c == 'S':
			t.addArtic(model.Turn)
		case c == '$':
			t.addArtic(model.TurnInverted)
		case c == 'u':
			t.addArtic(model.UpBow)
		case c == 'v':
			t.addArtic(model.DownBow)
		case c == ':':
			t.arpeggio = true
		case c == 'q':
			t.grace, t.slashed = true, true
		case c == 'Q':
			t.grace = true
		default:
			// Placement (> above, < below), partial beams, editorial
			// marks and layout links: about how a thing is drawn, which
			// gscore works out for itself.
		}
		last = c
	}
	if letter != 0 && !t.rest {
		n.pitch = pitchOf(letter, count, alter)
		if !hasAccidental {
			n.forced = false
		}
	}
	return n, dur.String(), dur.Len() > 0 || t.grace
}

func (t *token) addArtic(a model.Articulation) {
	for _, x := range t.artics {
		if x == a {
			return
		}
	}
	t.artics = append(t.artics, a)
}

func (t *token) dropArtic(a model.Articulation) {
	for i, x := range t.artics {
		if x == a {
			t.artics = append(t.artics[:i], t.artics[i+1:]...)
			return
		}
	}
}

// pitchOf is the pitch a letter written count times names: lower case from
// middle C's octave up, upper case from the octave below it down.
func pitchOf(letter byte, count, alter int) model.Pitch {
	steps := map[byte]model.Step{'c': model.StepC, 'd': model.StepD, 'e': model.StepE,
		'f': model.StepF, 'g': model.StepG, 'a': model.StepA, 'b': model.StepB}
	lower := letter >= 'a'
	if !lower {
		letter += 'a' - 'A'
	}
	octave := 3 + count
	if !lower {
		octave = 4 - count
	}
	return model.Pitch{Step: steps[letter], Octave: octave, Alter: alter}
}

// length reads a length: the reciprocal, its dots, and where the
// reciprocal is not a power of two, the tuplet it implies — 24 is a
// sixteenth, three in the time of two. A rational length, 3%2, is two
// thirds of a whole note.
func length(s string) (dur model.Duration, base int, tuplet [2]int, ok bool) {
	dots := strings.Count(s, ".")
	s = strings.ReplaceAll(s, ".", "")
	num, den := 1, 0
	switch {
	case s == "":
		return model.Duration{Num: 1, Den: 4}, 4, tuplet, false
	case strings.Trim(s, "0") == "":
		// 0 is a breve, 00 a long, 000 a maxima.
		dur = model.Duration{Num: 1 << len(s), Den: 1}
		base = 1
	default:
		d, n := s, "1"
		if a, b, found := strings.Cut(s, "%"); found {
			d, n = a, b
		}
		var err1, err2 error
		den, err1 = strconv.Atoi(d)
		num, err2 = strconv.Atoi(n)
		if err1 != nil || err2 != nil || den <= 0 || num <= 0 || den > 4096 {
			return model.Duration{Num: 1, Den: 4}, 4, tuplet, false
		}
		dur = model.Duration{Num: num, Den: den}.Reduced()
		// The plain value it is written as: the longest power of two that
		// is no longer than it.
		base = 1
		for (model.Duration{Num: 1, Den: base * 2}).Cmp(dur) >= 0 {
			base *= 2
		}
		if written := (model.Duration{Num: 1, Den: base}); written.Cmp(dur) != 0 {
			r := model.Duration{Num: dur.Den * 1, Den: dur.Num * base}.Reduced()
			// actual:normal is how many of these fill the time of how
			// many plain ones: dur = written × normal / actual.
			tuplet = [2]int{r.Num, r.Den}
		}
	}
	add := dur
	for i := 0; i < dots && i < 4; i++ {
		add = add.Scale(1, 2)
		dur = dur.Add(add)
	}
	return dur.Reduced(), base, tuplet, true
}
