/*
 * quartertone_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The half sharp and the half flat, written from the palette, heard as they
 * are written, and kept in the file.
 */

package app

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/midi"
	"github.com/stricaud/gscore/internal/model"
	takes "github.com/stricaud/gscore/internal/recording"
	"github.com/stricaud/gscore/internal/synth"
)

// firstBarNotes is the first bar's notes, in order.
func firstBarNotes(h *harness) []*model.Note {
	var out []*model.Note
	for _, el := range h.app.score.Parts[0].Measures[0].Voices[0].Elements {
		out = append(out, notesIn(el)...)
	}
	return out
}

func TestAHalfFlatIsWrittenHeardAndKept(t *testing.T) {
	h := newHarness(t)
	// A B half flat from the palette, then a bare B, which the bar has
	// made half flat too, then a B half sharp written as a B and given
	// its sign afterwards.
	h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=b4&accidental=quarter%20flat")
	h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&step=4")
	h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=b4")
	h.post("/api/accidental?part=0&measure=0&at=3&accidental=quarter%20sharp")

	notes := firstBarNotes(h)
	if len(notes) != 3 {
		t.Fatalf("%d notes, want 3", len(notes))
	}
	for i, want := range []struct {
		q    int
		sign model.Accidental
	}{
		{-1, model.QuarterFlat},
		{-1, model.NoAccidental}, // the bar has said it
		{1, model.QuarterSharp},
	} {
		n := notes[i]
		if n.Pitch.Step != model.StepB {
			t.Errorf("note %d is a %v, want a B", i, n.Pitch)
		}
		if got := n.QuarterTones(); got != want.q {
			t.Errorf("note %d is %d quarter tones from B, want %d", i, got, want.q)
		}
		if n.Accidental != want.sign {
			t.Errorf("note %d is drawn with %v, want %v", i, n.Accidental, want.sign)
		}
	}

	// Heard a quarter tone either side of the B, which MIDI calls 71.
	var cents []int
	for _, e := range buildPlayback(h.app.score).Events {
		if e.MIDI != 71 {
			t.Errorf("a note was played on key %d, want 71 bent", e.MIDI)
		}
		cents = append(cents, e.Cents)
	}
	if len(cents) != 3 || cents[0] != -50 || cents[1] != -50 || cents[2] != 50 {
		t.Errorf("played %v cents off the key, want [-50 -50 50]", cents)
	}
	// And as the soundfont player and the MIDI file are handed it.
	for i, n := range Song(h.app.score).Notes {
		if n.Cents != cents[i] {
			t.Errorf("note %d goes to the synthesizer %d cents off, want %d", i, n.Cents, cents[i])
		}
	}

	// Saved and opened again as it was.
	var file bytes.Buffer
	if err := gscore.Write(&file, h.app.score, nil); err != nil {
		t.Fatal(err)
	}
	back, _, err := gscore.Read(&file)
	if err != nil {
		t.Fatal(err)
	}
	var again []*model.Note
	for _, el := range back.Parts[0].Measures[0].Voices[0].Elements {
		again = append(again, notesIn(el)...)
	}
	for i, n := range again {
		if n.QuarterTones() != notes[i].QuarterTones() || n.Accidental != notes[i].Accidental {
			t.Errorf("note %d came back as %d quarter tones with %v, was %d with %v",
				i, n.QuarterTones(), n.Accidental, notes[i].QuarterTones(), notes[i].Accidental)
		}
	}
}

// Taking the sign off a half flat hands the note back to the bar.
func TestTakingAHalfFlatOffMakesItPlain(t *testing.T) {
	h := newHarness(t)
	h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=b4&accidental=quarter%20flat")
	h.post("/api/accidental?part=0&measure=0&at=0&accidental=quarter%20flat")
	n := firstBarNotes(h)[0]
	if n.QuarterTones() != 0 || n.Accidental != model.NoAccidental {
		t.Errorf("asked twice, the B is %d quarter tones off with %v; want plain",
			n.QuarterTones(), n.Accidental)
	}
}

// A half flat tied over is one sound, and the note it lands on is held at it.
func TestAHalfFlatIsHeldThroughATie(t *testing.T) {
	h := newHarness(t)
	h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=b4")
	h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=b4")
	notes := firstBarNotes(h)
	notes[0].TieStart, notes[1].TieStop = true, true
	h.post("/api/accidental?part=0&measure=0&at=1&accidental=quarter%20flat")
	if got := firstBarNotes(h)[1].QuarterTones(); got != -1 {
		t.Errorf("the tied B is %d quarter tones off, want -1", got)
	}
	if n := len(buildPlayback(h.app.score).Events); n != 1 {
		t.Errorf("the tie sounds as %d notes, want 1", n)
	}
}

// Heard through a soundfont as well as written down: an A half flat, played
// through a font made of one A at 440, comes out a quarter tone under it,
// and a plain A at 440. That a bend stays off the notes beside it is the
// channels' business: see TestAQuarterToneIsPlayedOnABentChannelOfItsOwn.
func TestAHalfFlatSoundsAQuarterToneFlatThroughASoundfont(t *testing.T) {
	inFolder(t)
	h := newHarness(t)
	rec := makeFont(t, h, "Pipe", sent(44100, blown(440, 44100, 2.5)))
	if rec.Code != http.StatusOK {
		t.Fatalf("the font was not made: %d %s", rec.Code, rec.Body.String())
	}
	var made struct {
		Font installed `json:"font"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil {
		t.Fatal(err)
	}
	font, err := synth.LoadFont(made.Font.Path)
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		what    string
		quarter int
		hz      float64
	}{
		{"a plain A", 0, 440},
		{"an A half flat", -1, 440 * math.Pow(2, -1.0/24)},
		{"an A half sharp", 1, 440 * math.Pow(2, 1.0/24)},
	} {
		song := midi.Song{
			Notes: []midi.Note{{Start: 0, Dur: 1.5, Gate: 1, MIDI: 69,
				Cents: 50 * c.quarter, Velocity: 100}},
			Bars: []midi.Bar{{Start: 0, Dur: 2, Quarters: 4}},
		}
		opt := synth.DefaultOptions()
		opt.Reverb, opt.Tail = false, 0.5
		pcm, err := synth.Render(song, nil, font, opt)
		if err != nil {
			t.Fatal(err)
		}
		// The left channel, from the middle of the note, past its attack.
		var left []int16
		for i := 0; i+1 < len(pcm); i += 2 {
			left = append(left, pcm[i])
		}
		mid := left[opt.SampleRate/2 : opt.SampleRate/2+8192]
		hz, ok := takes.Pitch(mid, opt.SampleRate)
		if !ok {
			t.Errorf("%s: no pitch heard", c.what)
			continue
		}
		// A quarter tone at A is thirteen hertz: two is well inside it.
		if math.Abs(hz-c.hz) > 2 {
			t.Errorf("%s sounds at %.1f Hz, want %.1f", c.what, hz, c.hz)
		}
	}
}

// Drawn in Stein's signs, the ones on the page this was asked from: the
// flat turned round, and the sharp with one stroke.
func TestHalfSharpsAndFlatsAreDrawnInSteinsSigns(t *testing.T) {
	h := newHarness(t)
	h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=b4&accidental=quarter%20flat")
	h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=c5&accidental=quarter%20sharp")
	opt := engrave.DefaultOptions()
	opt.WriteAhead = false
	var drawn []string
	for _, g := range engrave.Engrave(h.app.score, opt).Glyphs {
		if strings.HasPrefix(g.Name, "accidental") {
			drawn = append(drawn, g.Name)
		}
	}
	want := "accidentalNarrowReversedFlat accidentalQuarterToneSharpStein"
	if got := strings.Join(drawn, " "); got != want {
		t.Errorf("drawn %q, want %q", got, want)
	}
}
