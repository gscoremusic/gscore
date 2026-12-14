/*
 * maestro_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package maestro

import (
	"errors"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// Two bars of a piano: a triplet run, a slur, a tie over the barline, a
// pedal, a bar the right hand rests in, and two bars under an 8va line
// whose notes Maestro keeps where they sound.
const piano = `{
  "title": "Consolation", "composer": "Franz Liszt", "tempo": 66,
  "hidesStartMetronome": true,
  "key": {"fifths": -5}, "time": {"beats": 4, "beatType": 4},
  "systemTexts": [{"kind": "tempo", "measure": 0, "tick": 0, "text": "Lento placido"}],
  "textStyles": [{"id": "S", "italic": true, "name": "Corsivo"}],
  "slurs": [{"start": "a", "end": "c"}],
  "staves": [
    {"name": "Pianoforte", "clef": "treble", "bracedWithNext": true, "midiProgram": 0, "id": "1",
     "measures": [
       {"layers": [[
          {"id": "a", "duration": {"value": 4, "dots": 0}, "pitches": [{"step": 3, "octave": 4, "alter": 0}],
           "tuplet": {"actual": 3, "normal": 2, "isStart": true}, "tiedToNext": false},
          {"id": "b", "duration": {"value": 4, "dots": 0}, "pitches": [{"step": 5, "octave": 4, "alter": -1}],
           "tuplet": {"actual": 3, "normal": 2, "isStart": false}, "tiedToNext": false},
          {"id": "c", "duration": {"value": 4, "dots": 0}, "pitches": [{"step": 1, "octave": 5, "alter": -1}],
           "tuplet": {"actual": 3, "normal": 2, "isStart": false}, "tiedToNext": false},
          {"id": "d", "duration": {"value": 2, "dots": 1}, "articulations": ["tenuto"],
           "pitches": [{"step": 3, "octave": 5, "alter": 0, "fingering": {"finger": "5"}}], "tiedToNext": true}
        ]],
        "texts": [{"above": true, "styleID": "S", "text": "cantando", "tick": 0}]},
       {"layers": [[
          {"id": "e", "duration": {"value": 3, "dots": 0}, "pitches": [{"step": 3, "octave": 5, "alter": 0}], "tiedToNext": false},
          {"id": "f", "duration": {"value": 2, "dots": 1}, "pitches": [{"step": 0, "octave": 7, "alter": 0}], "tiedToNext": false}
        ]],
        "octaves": [{"kind": "octaveUp", "tick": 960, "ticks": 2880}]}
     ]},
    {"name": "Pianoforte", "clef": "bass", "midiProgram": 0, "id": "2",
     "measures": [
       {"layers": [[{"id": "g", "duration": {"value": 1, "dots": 0}, "pitches": [{"step": 1, "octave": 2, "alter": -1}], "tiedToNext": false}]],
        "pedals": [{"style": "text", "tick": 0, "ticks": 7000}], "dynamics": [{"above": false, "marking": "ppp", "tick": 0}]},
       {"layers": [[]], "sparkle": 1}
     ]}
  ]
}`

func TestAMaestroPianoScoreIsRead(t *testing.T) {
	s, err := Import(strings.NewReader(piano))
	// What the file has that is not known here is said, not passed over.
	var p *Partial
	if !errors.As(err, &p) || len(p.Notes) != 1 || !strings.Contains(p.Notes[0], `"sparkle"`) {
		t.Fatalf("got %v, want the one unknown key reported", err)
	}
	if s.Identity.Title != "Consolation" || s.Identity.Composer != "Franz Liszt" {
		t.Errorf("identity %+v", s.Identity)
	}
	if s.Tempo.BPM != 66 || s.Tempo.Text != "Lento placido" || !s.Tempo.Silent {
		t.Errorf("tempo %+v", s.Tempo)
	}
	if len(s.Parts) != 2 || len(s.Groups) != 1 || s.Groups[0].Symbol != model.GroupBrace {
		t.Fatalf("%d parts, groups %+v", len(s.Parts), s.Groups)
	}
	rh, lh := s.Parts[0], s.Parts[1]
	if rh.Key.Fifths != -5 || rh.Clef != model.Treble || lh.Clef != model.Bass {
		t.Errorf("key %+v, clefs %v %v", rh.Key, rh.Clef, lh.Clef)
	}

	one := rh.Measures[0].Voices[0].Elements
	if len(one) != 4 {
		t.Fatalf("%d elements in bar 1, want 4", len(one))
	}
	a, d := one[0].(*model.Note), one[3].(*model.Note)
	if a.Pitch != (model.Pitch{Step: model.StepF, Octave: 4}) || a.Dur.Cmp(model.Duration{Num: 1, Den: 12}) != 0 { // a triplet eighth takes a twelfth
		t.Errorf("the first note is %+v for %v", a.Pitch, a.Dur)
	}
	if a.Tuplet == nil || !a.Tuplet.Start || a.Tuplet.Actual != 3 || !one[2].(*model.Note).Tuplet.Stop {
		t.Errorf("the triplet is %+v … %+v", a.Tuplet, one[2].(*model.Note).Tuplet)
	}
	if a.SlurStart != 1 || one[2].(*model.Note).SlurStop != 1 {
		t.Error("the slur from a to c was not read")
	}
	if d.Dur.Cmp(model.Duration{Num: 3, Den: 4}) != 0 || len(d.Articulations) != 1 || d.Articulations[0] != model.Tenuto ||
		len(d.Fingering) != 1 || d.Fingering[0] != "5" || !d.TieStart {
		t.Errorf("the dotted half is %v, %v, fingering %v, tied %v", d.Dur, d.Articulations, d.Fingering, d.TieStart)
	}
	if len(a.Texts) != 1 || a.Texts[0].Text != "cantando" || a.Texts[0].Placement != model.PlacementAbove {
		t.Errorf("the words are %+v", a.Texts)
	}

	// Under the 8va from the second beat, the C7 Maestro keeps is a C6
	// written, played an octave up; the F before the line is as it was,
	// and the tie into it from bar 1 is closed.
	two := rh.Measures[1].Voices[0].Elements
	e, f := two[0].(*model.Note), two[1].(*model.Note)
	if e.Pitch.Octave != 5 || !e.TieStop || e.Octave != nil {
		t.Errorf("the tied F is %+v, tie stop %v, octave %+v", e.Pitch, e.TieStop, e.Octave)
	}
	if f.Pitch != (model.Pitch{Step: model.StepC, Octave: 6}) {
		t.Errorf("the note under the 8va is written %+v, want C6", f.Pitch)
	}
	if f.Octave == nil || f.Octave.Amount != 1 || !f.Octave.Start || !f.Octave.Stop {
		t.Errorf("the octave line is %+v", f.Octave)
	}

	g := lh.Measures[0].Voices[0].Elements[0].(*model.Note)
	if g.Pedal == nil || !g.Pedal.Start || !g.Pedal.Text || g.Dynamic != model.PPP {
		t.Errorf("the bass note's pedal is %+v, dynamic %v", g.Pedal, g.Dynamic)
	}
	rest, ok := lh.Measures[1].Voices[0].Elements[0].(*model.Rest)
	if !ok || rest.Dur.Cmp(model.Duration{Num: 1, Den: 1}) != 0 {
		t.Fatalf("an empty layer is %+v, want a bar of rest", lh.Measures[1].Voices[0].Elements)
	}
	if rest.Pedal == nil || !rest.Pedal.Stop {
		t.Errorf("the pedal does not come up in bar 2: %+v", rest.Pedal)
	}
}

func TestNotAMaestroFile(t *testing.T) {
	if _, err := Import(strings.NewReader(`{"hello": 1}`)); err == nil {
		t.Error("JSON with no staves was read as a score")
	}
	if _, err := Import(strings.NewReader("<score/>")); err == nil {
		t.Error("XML was read as a score")
	}
}
