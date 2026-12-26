/*
 * fractionalmeter_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A meter with a part of a beat over its whole ones: 4½ over 4, a bar of
 * four quarters and an eighth, printed with the ½ beside the 4.
 */

package app

import (
	"bytes"
	"net/url"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/model"
)

func TestAMeterCanHaveAHalfBeatOver(t *testing.T) {
	for _, typed := range []string{"4^1/2/4", "4½/4", "4.5/4", "4 ^ 1/2 / 4", "4^2/4/4"} {
		m, err := parseMeter(typed)
		if err != nil {
			t.Errorf("%q: %v", typed, err)
			continue
		}
		if m.Beats != 4 || m.BeatValue != 4 || m.FracNum != 1 || m.FracDen != 2 {
			t.Errorf("%q read as %+v, want four and a half over four", typed, m)
		}
		if got := m.BarDuration(); got.Cmp(model.Duration{Num: 9, Den: 8}) != 0 {
			t.Errorf("%q lasts %v, want nine eighths", typed, got)
		}
		if got := m.BeatUnit(); got.Cmp(model.Duration{Num: 1, Den: 4}) != 0 {
			t.Errorf("%q is counted in %v, want quarters", typed, got)
		}
	}
	// What the fonts draw, and nothing else.
	for _, typed := range []string{"4^1/5/4", "4.3/4", "4^3/2/4"} {
		if _, err := parseMeter(typed); err == nil {
			t.Errorf("%q was taken; there is no glyph for it", typed)
		}
	}
	// A plus is still a composite meter's, not a fraction's.
	if m, err := parseMeter("7/8"); err != nil || m.Fractional() {
		t.Errorf("7/8 read as %+v, %v", m, err)
	}
	if got := (model.TimeSignature{Beats: 4, BeatValue: 4, FracNum: 1, FracDen: 2}).String(); got != "4^1/2/4" {
		t.Errorf("written back as %q, want 4^1/2/4", got)
	}
}

func TestAFourAndAHalfBarIsDrawnSavedAndFilled(t *testing.T) {
	h := newHarness(t)
	h.post("/api/staff?part=0&time=" + url.QueryEscape("4^1/2/4"))
	// Nine eighths fill it; the tenth starts the next bar.
	for range 10 {
		h.post("/api/insert?part=0&measure=0&at=-1&dur=eighth&kind=note&pitch=c5")
	}
	p := h.app.score.Parts[0]
	if len(p.Measures) < 2 || len(p.Measures[0].Voices[0].Elements) != 9 {
		t.Fatalf("the first bar holds %d eighths, want 9", len(p.Measures[0].Voices[0].Elements))
	}

	opt := engrave.DefaultOptions()
	opt.WriteAhead = false
	lay := engrave.Engrave(h.app.score, opt)
	// The 4 twice, full size, one over the other; and the half beside the
	// upper one, as a small 1, the fraction slash and a small 2.
	var four []engrave.Glyph
	var one, slash, two *engrave.Glyph
	for i, g := range lay.Glyphs {
		switch {
		case g.Name == "timeSig4" && g.Size == 0:
			four = append(four, g)
		case g.Name == "timeSig1" && g.Size > 0:
			one = &lay.Glyphs[i]
		case g.Name == "timeSigFractionalSlash":
			slash = &lay.Glyphs[i]
		case g.Name == "timeSig2" && g.Size > 0:
			two = &lay.Glyphs[i]
		}
	}
	if len(four) != 2 || one == nil || slash == nil || two == nil {
		t.Fatalf("drawn with %d fours, 1 %v, slash %v, 2 %v", len(four), one != nil, slash != nil, two != nil)
	}
	if four[0].X != four[1].X {
		t.Errorf("the fours stand at %v and %v, want one over the other", four[0].X, four[1].X)
	}
	if !(four[0].X < one.X && one.X < slash.X && slash.X < two.X) {
		t.Errorf("the half is not beside the four, left to right: 4 at %v, 1 at %v, slash at %v, 2 at %v",
			four[0].X, one.X, slash.X, two.X)
	}
	if !(one.Y < slash.Y && slash.Y < two.Y) {
		t.Errorf("the 1 is not over the 2: %v, %v, %v", one.Y, slash.Y, two.Y)
	}

	var buf bytes.Buffer
	if err := gscore.Write(&buf, h.app.score, nil); err != nil {
		t.Fatal(err)
	}
	back, _, err := gscore.Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if got := back.Parts[0].Time; got != p.Time {
		t.Errorf("read back the meter is %+v, want %+v", got, p.Time)
	}
}
