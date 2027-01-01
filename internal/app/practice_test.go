/*
 * practice_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// chart is a score of whole notes with these chord symbols over them, one
// to a bar.
func chart(names ...string) *model.Score {
	s := model.NewScore()
	s.Identity.Title = "Tune"
	p := s.Parts[0]
	p.Measures = nil
	for _, name := range names {
		m := model.NewMeasure()
		n := &model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 5}, Dur: model.Duration{Num: 1, Den: 1}}
		n.Chord = parseChordSymbol(name)
		m.Voices[0].Elements = []model.Element{n}
		p.Measures = append(p.Measures, m)
	}
	return s
}

func sheetNotes(m *model.Measure) string {
	var out []string
	for _, el := range m.Voices[0].Elements {
		out = append(out, el.(*model.Note).Pitch.String())
	}
	return strings.Join(out, " ")
}

// Each chord of the piece gets its scale once, up in one bar and down in
// the next, as the instrument asked for reads it.
func TestAPracticeSheetIsWrittenForTheInstrument(t *testing.T) {
	src := chart("Gm7[Am7]", "Gm7[Am7]", "C7", "N.C.", "Gm7[Am7]", "Cwobble")

	piano := practiceFor{name: "piano", sound: "keyboard.piano", clef: model.Treble}
	sheet, skipped := practiceSheet(src, piano)
	if sheet == nil || len(skipped) != 1 || skipped[0] != "Cwobble" {
		t.Fatalf("skipped %v", skipped)
	}
	bars := sheet.Parts[0].Measures
	if len(bars) != 4 {
		t.Fatalf("%d bars, want two for each of two chords", len(bars))
	}
	if got := sheetNotes(bars[0]); got != "G4 A4 Bb4 C5 D5 E5 F5 G5" {
		t.Errorf("up: %s", got)
	}
	if got := sheetNotes(bars[1]); got != "F5 E5 D5 C5 Bb4 A4 G4" {
		t.Errorf("down: %s", got)
	}
	first := bars[0].Voices[0].Elements[0].(*model.Note)
	if first.Chord == nil || first.Chord.String() != "Gm7[Am7]" {
		t.Errorf("over the first bar: %v", first.Chord)
	}
	last := bars[1].Voices[0].Elements[6].(*model.Note)
	if last.Dur != (model.Duration{Num: 1, Den: 4}) || sheet.Parts[0].Time.Beats != 4 || sheet.Parts[0].Time.BeatValue != 4 {
		t.Errorf("the last note is %v in %v", last.Dur, sheet.Parts[0].Time)
	}
	if got := sheetNotes(bars[2]); got != "C5 D5 E5 F5 G5 A5 Bb5 C6" && got != "C4 D4 E4 F4 G4 A4 Bb4 C5" {
		t.Errorf("C7: %s", got)
	}
	if bars[3].RightBarline != model.BarFinal || bars[1].RightBarline != model.BarDouble {
		t.Errorf("barlines %v and %v", bars[1].RightBarline, bars[3].RightBarline)
	}
	if !strings.Contains(sheet.Identity.Title, "Tune") || sheet.Identity.Subtitle != "For piano" {
		t.Errorf("headed %q, %q", sheet.Identity.Title, sheet.Identity.Subtitle)
	}

	// An alto saxophone reads a major sixth above what sounds, and the
	// same scale is written in its key, with its accidentals shown.
	alto := practiceFor{name: "alto sax", sound: "wind.reed.saxophone.alto", clef: model.Treble,
		transpose: model.Transposition{Diatonic: -5, Chromatic: -9}}
	sheet, _ = practiceSheet(src, alto)
	bars = sheet.Parts[0].Measures
	if got := sheetNotes(bars[0]); got != "E4 F#4 G4 A4 B4 C#5 D5 E5" {
		t.Errorf("for the alto: %s", got)
	}
	if n := bars[0].Voices[0].Elements[1].(*model.Note); n.Accidental != model.AccidentalFor(1) {
		t.Errorf("the F sharp is written with %v", n.Accidental)
	}
	if sheet.Parts[0].Transpose != alto.transpose || sheet.Parts[0].Sound != alto.sound {
		t.Errorf("the staff is %+v, %q", sheet.Parts[0].Transpose, sheet.Parts[0].Sound)
	}
	// What sounds is the chord's own scale.
	if got := alto.transpose.Apply(bars[0].Voices[0].Elements[0].(*model.Note).Pitch).MIDI() % 12; got != 7 {
		t.Errorf("the alto's first note sounds as pitch class %d, want G", got)
	}

	// A scale that is not seven notes has bars of its own length.
	dim, _ := practiceSheet(chart("Cdim7"), piano)
	if tm := dim.Parts[0].Time; tm.Beats != 9 || tm.BeatValue != 8 || len(dim.Parts[0].Measures[0].Voices[0].Elements) != 9 {
		t.Errorf("a diminished scale is in %v", tm)
	}

	if sheet, skipped := practiceSheet(chart("N.C.", "Cwobble"), piano); sheet != nil || len(skipped) != 1 {
		t.Errorf("a sheet was made of nothing: %v", skipped)
	}
}

// Asked for through the server, the sheet opens as a score of its own and
// the score it was made from is left as it was.
func TestAPracticeSheetOpensBesideTheScore(t *testing.T) {
	a := New(chart("Dm7", "G7", "Cmaj7"), "")
	a.setPasteboard = nil
	a.server = NewServer(a, a.newScoreApp())
	call := func(path string) (*httptest.ResponseRecorder, map[string]any) {
		rec := httptest.NewRecorder()
		a.server.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec, out
	}
	rec, got := call("/api/practice?sound=brass.trumpet.bflat")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	token, _ := got["session"].(string)
	if token == "" || got["chords"] != float64(3) {
		t.Fatalf("answered %v", got)
	}
	next, ok := a.server.use(token)
	if !ok || next == a {
		t.Fatal("the sheet is not in a session of its own")
	}
	p := next.score.Parts[0]
	if len(p.Measures) != 6 || p.Name != "trumpet" && !strings.Contains(p.Name, "trumpet") {
		t.Errorf("the sheet has %d bars for %q", len(p.Measures), p.Name)
	}
	// A B flat trumpet reads a tone above: D Dorian is written from E.
	if got := sheetNotes(p.Measures[0]); !strings.HasPrefix(got, "E") || !strings.Contains(got, "F#") {
		t.Errorf("D minor seventh for the trumpet: %s", got)
	}
	if len(a.score.Parts[0].Measures) != 3 || a.unsaved {
		t.Error("the score the sheet was made from was changed")
	}

	if rec, _ := call("/api/practice?part=0"); rec.Code != http.StatusOK {
		t.Errorf("for the score's own staff: %d %s", rec.Code, rec.Body.String())
	}
	for _, bad := range []string{"/api/practice", "/api/practice?part=7", "/api/practice?sound=kazoo.bass", "/api/practice?sound=drum.group.set"} {
		if rec, _ := call(bad); rec.Code == http.StatusOK {
			t.Errorf("%s was answered", bad)
		}
	}
	b := New(model.NewScore(), "")
	b.server = NewServer(b, b.newScoreApp())
	rec = httptest.NewRecorder()
	b.server.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/practice?part=0", nil))
	if rec.Code == http.StatusOK || !strings.Contains(rec.Body.String(), "no chord symbols") {
		t.Errorf("a score with no chords: %d %s", rec.Code, rec.Body.String())
	}
}
