/*
 * carriedface_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package svg

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/smufl"
)

// A picture that stands on its own takes the fonts of its words with it,
// and one going into the editor's page names them and leaves the page to
// have them.
func TestAPictureCarriesTheFontsOfItsWords(t *testing.T) {
	n := &model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 5}, Dur: model.Duration{Num: 1, Den: 1}}
	n.Marks.Texts = []model.TextMark{{Text: "a hand", Style: model.TextPlain,
		Runs: []model.Span{{Text: "a ", Font: "Borrowed & Co"}, {Text: "hand", Font: "Borrowed & Co", Bold: true}}}}
	s := &model.Score{
		Fonts: []*model.FontFace{{Family: "Borrowed & Co", Data: smufl.TextFaceNamed("Petaluma Script").Data()}},
		Parts: []*model.Part{{
			Clef: model.Treble, Time: model.TimeSignature{Beats: 4, BeatValue: 4},
			Measures: []*model.Measure{{Voices: []*model.Voice{{Elements: []model.Element{n}}}}},
		}},
	}
	lay := engrave.Engrave(s, engrave.DefaultOptions())

	inPage := render(t, lay)
	if !strings.Contains(inPage, `font-family:'Borrowed &amp; Co',serif;`) {
		t.Error("the words do not say which font they are in")
	}
	if strings.Contains(inPage, "@font-face") {
		t.Error("a picture for the editor's page carries fonts the page has")
	}

	var b strings.Builder
	if err := Render(&b, lay, DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	alone := b.String()
	if !strings.Contains(alone, `@font-face{font-family:"Borrowed &amp; Co";font-weight:normal;font-style:normal;src:url("data:font/otf;base64,`) {
		t.Error("a picture on its own does not carry the font its words are in")
	}
	for name, svg := range map[string]string{"in the page": inPage, "on its own": alone} {
		if err := xml.Unmarshal([]byte(svg), new(struct{})); err != nil {
			t.Errorf("the picture %s is not well-formed: %v", name, err)
		}
	}
}
