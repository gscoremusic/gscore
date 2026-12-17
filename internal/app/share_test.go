/*
 * share_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gscorefmt "github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/model"
)

// A score shared as a link opens somewhere else with every staff on its own
// instrument: the flute a flute, the clarinet in B flat still written a tone
// up, and the drums drums.
func TestASharedLinkOpensWithTheSameInstruments(t *testing.T) {
	s := model.NewScore()
	s.Identity.Title = "Trio for a link"
	s.Parts[0].Name, s.Parts[0].Instrument = "Flute", model.Flute
	clarinet := &model.Part{
		Name: "Clarinet in B♭", Instrument: model.Clarinet,
		Transpose: model.Transposition{Diatonic: -1, Chromatic: -2},
		Clef:      model.Treble, Key: s.Parts[0].Key, Time: s.Parts[0].Time,
		Measures: []*model.Measure{model.NewMeasure()},
	}
	perc, _ := model.ClefNamed("percussion")
	drums := &model.Part{
		Name: "Drums", Clef: perc, Sound: "drum.group.set",
		Key: s.Parts[0].Key, Time: s.Parts[0].Time,
		Measures: []*model.Measure{{Voices: []*model.Voice{{Elements: []model.Element{
			&model.Note{Pitch: model.Pitch{Step: model.StepA, Octave: 3},
				Dur: model.Duration{Num: 1, Den: 1}, Percussion: 36},
		}}}}},
	}
	s.Parts = append(s.Parts, clarinet, drums)
	var file bytes.Buffer
	if err := gscorefmt.Write(&file, s, nil); err != nil {
		t.Fatal(err)
	}

	from := newHarness(t)
	from.postBody("/api/open?name=trio.gscore", file.String())
	var shared struct {
		S     string `json:"s"`
		Bytes int    `json:"bytes"`
	}
	if err := json.Unmarshal([]byte(from.get("/api/share")), &shared); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(shared.S, "ul") {
		t.Fatalf("the link text %.20q… does not start ul", shared.S)
	}
	// What share.js does with it: base64url back to bytes, and in by the
	// same door as a file.
	packed, err := base64.RawURLEncoding.DecodeString(shared.S[2:])
	if err != nil {
		t.Fatal(err)
	}
	if len(packed) != shared.Bytes {
		t.Errorf("the answer says %d bytes and carries %d", shared.Bytes, len(packed))
	}

	to := newHarness(t)
	opened := to.postBody("/api/open?name=shared.gslink", string(packed))
	if got := opened["filename"]; got != "Trio for a link.gscore" {
		t.Errorf("the shared score is called %v", got)
	}
	got := to.app.score.Parts
	if len(got) != 3 {
		t.Fatalf("%d staves came through the link, want 3", len(got))
	}
	if got[0].Instrument != model.Flute || got[1].Instrument != model.Clarinet {
		t.Errorf("the instruments came back as %v and %v", got[0].Instrument, got[1].Instrument)
	}
	if got[1].Transpose != clarinet.Transpose {
		t.Errorf("the clarinet came back transposed %+v", got[1].Transpose)
	}
	if n := got[2].Measures[0].Voices[0].Elements[0].(*model.Note); n.Percussion != 36 {
		t.Errorf("the bass drum came back as drum %d", n.Percussion)
	}
}

// A password is a promise that the music is not in the clear. A link is.
func TestALockedScoreIsNotShared(t *testing.T) {
	h := newHarness(t)
	h.app.password = "secret"
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/share", nil))
	if rec.Code != http.StatusConflict {
		t.Fatalf("a locked score was shared: %d %s", rec.Code, rec.Body)
	}
}

// A link somebody mangled in a message says so rather than opening an empty
// score.
func TestADamagedLinkIsRefused(t *testing.T) {
	h := newHarness(t)
	if msg := h.postBodyFails("/api/open?name=shared.gslink", "\x01not deflate at all"); msg == "" {
		t.Error("a damaged link opened")
	}
}
