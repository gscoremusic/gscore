/*
 * articulations_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package gscore

import (
	"bytes"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// Every articulation survives a save and a load. Seven had a name in the
// file and the rest were written as nothing: a staccatissimo, a downward
// marcato, the ornaments and the stress marks came back gone.
func TestEveryArticulationSurvivesTheFile(t *testing.T) {
	s := model.NewScore()
	n := &model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 5}, Dur: model.Duration{Num: 1, Den: 1}}
	n.Articulations = model.Articulations()
	s.Parts[0].Measures = []*model.Measure{{Voices: []*model.Voice{{Elements: []model.Element{n}}}}}
	var buf bytes.Buffer
	if err := Write(&buf, s, nil); err != nil {
		t.Fatal(err)
	}
	back, _, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	got := back.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Note).Articulations
	if len(got) != len(model.Articulations()) {
		t.Fatalf("came back with %v, want all %d", got, len(model.Articulations()))
	}
	for i, a := range model.Articulations() {
		if got[i] != a {
			t.Errorf("the %s came back as %s", a, got[i])
		}
	}
}
