/*
 * fonts_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package gscore

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/smufl"
)

// entries are the names of what a written score holds.
func entries(t *testing.T, data []byte) []string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	return names
}

// A score carries the fonts its words are set in, so that it looks the
// same on a machine that has not got them.
func TestTheFontsAScoreCarriesSurviveTheFile(t *testing.T) {
	face := smufl.TextFaceNamed("Petaluma Script").Data()
	other := smufl.FontData()
	s := model.NewScore()
	s.Identity.Title = "Carried"
	s.Identity.TitleRuns = []model.Span{{Text: "Carried", Font: "Borrowed"}}
	s.Fonts = []*model.FontFace{
		{Family: "Borrowed", Data: face},
		// A family with one face stands in for its own bold: the same file
		// under both, which is one file in the score and not two.
		{Family: "Borrowed", Bold: true, Data: face},
		{Family: "Another One", Italic: true, Data: other},
	}
	var buf bytes.Buffer
	if err := Write(&buf, s, nil); err != nil {
		t.Fatal(err)
	}
	var fonts []string
	for _, n := range entries(t, buf.Bytes()) {
		if strings.HasPrefix(n, "fonts/") {
			fonts = append(fonts, n)
		}
	}
	if len(fonts) != 2 {
		t.Errorf("three faces in two files were written as %q", fonts)
	}
	for _, n := range fonts {
		if !strings.HasSuffix(n, ".otf") {
			t.Errorf("a font with PostScript outlines was written as %s", n)
		}
	}

	got, _, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Fonts) != 3 {
		t.Fatalf("the score came back with %d fonts, want 3", len(got.Fonts))
	}
	for i, f := range got.Fonts {
		w := s.Fonts[i]
		if f.Family != w.Family || f.Bold != w.Bold || f.Italic != w.Italic || !bytes.Equal(f.Data, w.Data) {
			t.Errorf("font %d came back as %s bold %v italic %v, %d bytes", i, f.Family, f.Bold, f.Italic, len(f.Data))
		}
	}
	if f := got.FontFor("borrowed", true, false); f == nil || !f.Bold {
		t.Error("the bold of a carried family is not found by its name")
	}
	if got.Identity.TitleRuns[0].Font != "Borrowed" {
		t.Errorf("the title came back in %q", got.Identity.TitleRuns[0].Font)
	}
	// A copy has them too, or an undo would lose a score its fonts.
	if c := got.Clone(); len(c.Fonts) != 3 {
		t.Errorf("a copy of the score has %d fonts", len(c.Fonts))
	}
}

// Most scores carry none, and are no bigger for the possibility.
func TestAScoreThatCarriesNoFontWritesNone(t *testing.T) {
	s := model.NewScore()
	s.Identity.TitleRuns = []model.Span{{Text: "x", Font: model.FontSans}}
	var buf bytes.Buffer
	if err := Write(&buf, s, nil); err != nil {
		t.Fatal(err)
	}
	for _, n := range entries(t, buf.Bytes()) {
		if strings.HasPrefix(n, "fonts/") {
			t.Errorf("a score with no font of its own wrote %s", n)
		}
	}
	doc := encodeScore(s)
	if len(doc.Fonts) != 0 {
		t.Errorf("score.json lists %d fonts", len(doc.Fonts))
	}
}
