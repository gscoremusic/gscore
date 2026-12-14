/*
 * carriedface_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pdf

import (
	"bytes"
	"strconv"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/sfnt"
	"github.com/stricaud/gscore/internal/smufl"
	"github.com/stricaud/gscore/internal/sysfont"
)

// printed is a one-note score with words on it in a font it carries, as
// the PDF of it.
func printed(t *testing.T, family string, data []byte, words string) (string, *engrave.Layout) {
	t.Helper()
	n := &model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 5}, Dur: model.Duration{Num: 1, Den: 1}}
	n.Marks.Texts = []model.TextMark{{Text: words, Style: model.TextPlain,
		Runs: []model.Span{{Text: words, Font: family}}}}
	s := &model.Score{
		Fonts: []*model.FontFace{{Family: family, Data: data}},
		Parts: []*model.Part{{
			Clef: model.Treble, Time: model.TimeSignature{Beats: 4, BeatValue: 4},
			Measures: []*model.Measure{{Voices: []*model.Voice{{Elements: []model.Element{n}}}}},
		}},
	}
	lay := engrave.Engrave(s, engrave.DefaultOptions())
	var b bytes.Buffer
	if err := Render(&b, lay, DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	return b.String(), lay
}

// A font with PostScript outlines goes into a PDF the way the music font
// does.
func TestAPDFCarriesAFontTheScoreDoes(t *testing.T) {
	out, _ := printed(t, "Borrowed", smufl.TextFaceNamed("Petaluma Script").Data(), "in a hand")
	for _, want := range []string{"/BaseFont /PetalumaScript", "/CIDFontType0", "/FontFile3"} {
		if !strings.Contains(out, want) {
			t.Errorf("the PDF has no %s", want)
		}
	}
	if strings.Contains(out, "/FontFile2") {
		t.Error("a font with PostScript outlines was put in as a TrueType file")
	}
}

// aTrueType is some font on this machine with TrueType outlines, which is
// most of what anybody has installed and none of what gscore brings.
func aTrueType(t *testing.T) (string, []byte, *sfnt.Font) {
	t.Helper()
	for _, name := range []string{"Arial", "Georgia", "Verdana", "DejaVu Sans", "Liberation Sans", "Segoe UI"} {
		face, ok := sysfont.Find(name, false, false)
		if !ok {
			continue
		}
		data, err := sysfont.Load(face)
		if err != nil {
			continue
		}
		if font, err := sfnt.Parse(data); err == nil && !font.IsCFF {
			return face.Family, data, font
		}
	}
	t.Skip("this machine has none of the TrueType fonts the test knows to look for")
	return "", nil, nil
}

// A TrueType font is a different kind of thing inside a PDF, and is on a
// grid of its own: two thousand and forty-eight to the em where the music
// font has a thousand. Its widths were scaled for that twice, and words in
// Arial were printed with their letters on top of one another.
func TestAPDFCarriesATrueTypeFontAtItsOwnWidths(t *testing.T) {
	family, data, font := aTrueType(t)
	out, lay := printed(t, family, data, "MMMM")
	for _, want := range []string{"/CIDFontType2", "/FontFile2", "/CIDToGIDMap /Identity", "/Length1"} {
		if !strings.Contains(out, want) {
			t.Errorf("the PDF of words in %s has no %s", family, want)
		}
	}
	// An M is most of an em wide in any face for reading, whatever grid
	// its font is drawn on, and the PDF says so for the glyph it draws.
	gid := font.GlyphIndex('M')
	wide := font.Advance(gid)
	if wide < 600 || wide > 1100 {
		t.Fatalf("an M in %s is %d thousandths of its size", family, wide)
	}
	if want := "/W [ " + strconv.Itoa(int(gid)) + " [ " + strconv.Itoa(wide) + " ] ]"; !strings.Contains(out, want) {
		t.Errorf("the PDF does not give the M its width: no %q", want)
	}
	// And the page was laid out on the same measure.
	f := lay.Face(family, false, false)
	if f == nil {
		t.Fatal("the page lost the font")
	}
	if got := f.Width("MMMM") * 1000; got < float64(4*wide)-1 || got > float64(4*wide)+1 {
		t.Errorf("four of them were measured as %.0f for the page and are %d in the PDF", got, 4*wide)
	}
}
