/*
 * polymeter_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Staves in meters of their own: an alto in 5/4, a second saxophone in 7/4
 * and a bass in 4/4, on one quarter note. Each staff draws its own barlines
 * solid and the others' dashed, and a note held over another staff's
 * barline is tied across it.
 */

package app

import (
	"bytes"
	"os"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/model"
)

// threeMeters is three staves, set to 5/4, 7/4 and 4/4 one by one.
func threeMeters(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	h.post("/api/addstaff?sound=wind.reed.saxophone.alto")
	h.post("/api/addstaff?sound=strings.contrabass")
	if n := len(h.app.score.Parts); n != 3 {
		t.Fatalf("%d staves, want 3", n)
	}
	h.post("/api/staff?part=0&staff=1&time=5/4")
	h.post("/api/staff?part=1&staff=1&time=7/4")
	h.post("/api/staff?part=2&staff=1&time=4/4")
	return h
}

func TestAStaffCanBeGivenAMeterOfItsOwn(t *testing.T) {
	h := threeMeters(t)
	s := h.app.score
	if !s.Polymetric() {
		t.Fatal("the score is not polymetric")
	}
	for i, want := range []int{5, 7, 4} {
		if got := s.Parts[i].MeterOfBar(0).Beats; got != want {
			t.Errorf("staff %d is in %d/4, want %d/4", i+1, got, want)
		}
	}
	// The first bar ends where the first of them does, at the bass's.
	if got := s.Parts[0].TimeAt(0).BarDuration(); got.Cmp(model.Duration{Num: 1, Den: 1}) != 0 {
		t.Errorf("the first bar lasts %v, want a whole note", got)
	}
}

func TestTypingAcrossAnotherStaffsBarlineTiesTheNote(t *testing.T) {
	h := threeMeters(t)
	// Three quarters and a half on the alto: its whole first bar of 5/4,
	// over the bass's barline at the fourth beat.
	var last map[string]any
	for range 3 {
		last = h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=a4")
	}
	last = h.post("/api/insert?part=0&measure=0&at=-1&dur=half&kind=note&pitch=b4")
	p := h.app.score.Parts[0]
	if got := len(p.Measures[0].Voices[0].Elements); got != 4 {
		t.Fatalf("the first bar has %d notes, want 4", got)
	}
	held := p.Measures[0].Voices[0].Elements[3].(*model.Note)
	on := p.Measures[1].Voices[0].Elements[0].(*model.Note)
	if !held.TieStart || !on.Carried || held.Dur.Cmp(model.Duration{Num: 1, Den: 4}) != 0 {
		t.Errorf("the half note is %v tied %v, and goes on as %+v", held.Dur, held.TieStart, on)
	}
	// The cursor is after the whole of it, not between the two halves.
	if last["measure"].(float64) != 1 || last["at"].(float64) != 1 {
		t.Errorf("the cursor is at bar %v, place %v; want after the tied-on quarter", last["measure"], last["at"])
	}
	// So the next note goes after it: the bar from the fourth beat to the
	// fifth is full, and the C is the first of the 7/4's barline's bar.
	h.post("/api/insert?part=0&measure=1&at=1&dur=quarter&kind=note&pitch=c5")
	if got := line(p, 1) + " | " + line(p, 2); got != "B4 | C5" {
		t.Errorf("the alto's second and third bars read %q", got)
	}
}

// line is the pitches in one bar of a staff, for reading a test.
func line(p *model.Part, bar int) string {
	var b bytes.Buffer
	for i, el := range p.Measures[bar].Voices[0].Elements {
		if i > 0 {
			b.WriteByte(' ')
		}
		if n, ok := el.(*model.Note); ok {
			b.WriteString(n.Pitch.String())
		} else {
			b.WriteString("r")
		}
	}
	return b.String()
}

func TestEachStaffDrawsItsOwnBarlinesAndDashesTheOthers(t *testing.T) {
	h := threeMeters(t)
	for range 10 {
		h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=a4")
	}
	opt := engrave.DefaultOptions()
	opt.WriteAhead = false
	lay := engrave.Engrave(h.app.score, opt)
	solid, dashed := 0, 0
	for _, l := range lay.Lines {
		if l.X1 != l.X2 || l.Y2-l.Y1 < 3.5 || l.Y2-l.Y1 > 4.5 {
			continue // not a barline through one staff
		}
		if l.Dash > 0 {
			dashed++
		} else {
			solid++
		}
	}
	if solid == 0 || dashed == 0 {
		t.Errorf("%d solid and %d dashed barlines; want some of each", solid, dashed)
	}
	// Each staff writes its own meter.
	var meters []string
	for _, g := range lay.Glyphs {
		if len(g.Name) > 7 && g.Name[:7] == "timeSig" {
			meters = append(meters, g.Name)
		}
	}
	for _, want := range []string{"timeSig5", "timeSig7", "timeSig4"} {
		found := false
		for _, m := range meters {
			if m == want {
				found = true
			}
		}
		if !found {
			t.Errorf("no %s drawn; the meters are %v", want, meters)
		}
	}
}

func TestAPolymetricScoreIsSavedAndReadBack(t *testing.T) {
	h := threeMeters(t)
	for range 3 {
		h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=a4")
	}
	h.post("/api/insert?part=0&measure=0&at=-1&dur=half&kind=note&pitch=b4")
	var buf bytes.Buffer
	if err := gscore.Write(&buf, h.app.score, nil); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("GSCORE_POLY_OUT"); path != "" {
		_ = os.WriteFile(path, buf.Bytes(), 0o644)
	}
	back, _, err := gscore.Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if !back.Polymetric() || back.Parts[1].MeterOfBar(0).Beats != 7 {
		t.Fatalf("read back, the second staff is in %v", back.Parts[1].MeterOfBar(0))
	}
	on := back.Parts[0].Measures[1].Voices[0].Elements[0].(*model.Note)
	if !on.Carried {
		t.Error("read back, the tied-on quarter is not carried")
	}
	// And laid out again it is the same score.
	before := buf.String()
	back.Regrid()
	var again bytes.Buffer
	_ = gscore.Write(&again, back, nil)
	if again.String() != before {
		t.Error("read back and laid out again, the score changed")
	}
}

func TestANoteTiedOverAnotherStaffsBarlineIsPlayedOnce(t *testing.T) {
	h := threeMeters(t)
	for range 3 {
		h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=a4")
	}
	h.post("/api/insert?part=0&measure=0&at=-1&dur=half&kind=note&pitch=b4")
	// And the bass under it, a quarter a beat, for the clock.
	for range 5 {
		h.post("/api/insert?part=2&measure=0&at=-1&dur=quarter&kind=note&pitch=c3")
	}
	var alto, bass []Event
	for _, e := range buildPlayback(h.app.score).Events {
		switch e.Part {
		case 0:
			alto = append(alto, e)
		case 2:
			bass = append(bass, e)
		}
	}
	if len(alto) != 4 {
		t.Fatalf("the alto plays %d notes, want 4: %+v", len(alto), alto)
	}
	// The B begins on the fourth beat, as the bass's fourth quarter does,
	// and lasts twice as long.
	if len(bass) != 5 {
		t.Fatalf("the bass plays %d notes, want 5", len(bass))
	}
	if b := alto[3]; b.Start != bass[3].Start || b.Dur < 1.9*bass[3].Dur || b.Dur > 2.1*bass[3].Dur {
		t.Errorf("the held B plays from %v for %v; the bass's fourth beat is at %v for %v",
			b.Start, b.Dur, bass[3].Start, bass[3].Dur)
	}
}

func TestAStaffsOwnMeterIsUndone(t *testing.T) {
	h := threeMeters(t)
	h.post("/api/staff?part=2&staff=1&time=2/4&at=0")
	if got := h.app.score.Parts[2].MeterOfBar(0).Beats; got != 2 {
		t.Fatalf("the bass is in %d/4, want 2/4", got)
	}
	h.post("/api/undo")
	if got := h.app.score.Parts[2].MeterOfBar(0).Beats; got != 4 {
		t.Errorf("undone, the bass is in %d/4, want 4/4 again", got)
	}
}
