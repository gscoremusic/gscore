/*
 * chordbracket_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A second chord in brackets after the first, "Gm7[Am7]", is set as a
 * chord: full-size root, its own quality, in brackets. A chart of Vasco
 * writes one over every bar, for the notes to add to the first chord.
 */

package engrave

import (
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

func TestASecondChordInBracketsIsSetAsAChord(t *testing.T) {
	c := &model.ChordSymbol{Root: "G", Quality: "m7[Eb7(#5)/Ab]"}
	pieces, width := chordPieces(c)
	var full []string
	for _, p := range pieces {
		if p.glyph == "" && p.size == chordSize {
			full = append(full, p.text)
		}
	}
	if got := strings.Join(full, " "); got != "G [ E /A ]" {
		t.Fatalf("the full-size pieces are %q, want G [ E /A ]", got)
	}
	// The first chord comes out as it would alone, and the brackets after it.
	alone, w := chordPieces(&model.ChordSymbol{Root: "G", Quality: "m7"})
	for i := range alone {
		if pieces[i] != alone[i] {
			t.Errorf("piece %d of the first chord is %+v, alone %+v", i, pieces[i], alone[i])
		}
	}
	for _, p := range pieces[len(alone):] {
		if p.x < w {
			t.Errorf("%q%s at %.2f is inside the first chord, which ends at %.2f", p.text, p.glyph, p.x, w)
		}
	}
	if last := pieces[len(pieces)-1]; last.text != "]" || width <= last.x {
		t.Errorf("the symbol ends with %+v and is %.2f wide", last, width)
	}
}

// A bracket that is not a chord's is left to the quality, where it was.
func TestABracketThatIsNoChordStaysInTheQuality(t *testing.T) {
	for _, q := range []string{"7[b9]", "m7(b5)", "7[b9"} {
		if h, _ := bracketedChord(&model.ChordSymbol{Root: "C", Quality: q}); h != nil {
			t.Errorf("C%s was read as two chords", q)
		}
	}
}
