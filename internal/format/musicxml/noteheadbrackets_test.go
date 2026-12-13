/*
 * noteheadbrackets_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package musicxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// Every shape, and the brackets, go out to MusicXML and come back.
func TestEveryNoteheadGoesOutAndComesBack(t *testing.T) {
	q := model.Duration{Num: 1, Den: 4}
	s := model.NewScore()
	var els []model.Element
	for _, k := range model.NoteheadKinds() {
		els = append(els, &model.Note{Pitch: model.Pitch{Step: model.StepB, Octave: 4},
			Dur: q, Head: k, Bracketed: k == model.HeadNormal || k == model.HeadSquare})
	}
	s.Parts[0].Measures[0].Voices[0].Elements = els
	var buf bytes.Buffer
	if err := Export(&buf, s); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `<notehead parentheses="yes">normal</notehead>`) {
		t.Errorf("a plain notehead in brackets was not written as one")
	}
	back, err := Import(&buf)
	if err != nil {
		t.Fatal(err)
	}
	var got []*model.Note
	for _, m := range back.Parts[0].Measures {
		for _, el := range m.Voices[0].Elements {
			if n, ok := el.(*model.Note); ok {
				got = append(got, n)
			}
		}
	}
	if len(got) != len(els) {
		t.Fatalf("%d notes came back, want %d", len(got), len(els))
	}
	for i, el := range els {
		want := el.(*model.Note)
		if got[i].Head != want.Head || got[i].Bracketed != want.Bracketed {
			t.Errorf("%v (brackets %v) came back as %v (brackets %v)",
				want.Head, want.Bracketed, got[i].Head, got[i].Bracketed)
		}
	}
}
