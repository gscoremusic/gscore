/*
 * smf_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The files these read are written here, a byte at a time.
 */

package smf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

type ev struct {
	tick int
	data []byte
}

func metaEv(tick int, kind byte, data ...byte) ev {
	return ev{tick, append([]byte{0xff, kind, byte(len(data))}, data...)}
}

// note is a key held from one tick to another, on a channel.
func notes(ch, key, from, to int) []ev {
	return []ev{
		{from, []byte{0x90 | byte(ch), byte(key), 80}},
		{to, []byte{0x80 | byte(ch), byte(key), 0}},
	}
}

func trk(evs ...ev) []byte {
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].tick < evs[j].tick })
	var body bytes.Buffer
	at := 0
	for _, e := range append(evs, metaEv(evs[len(evs)-1].tick, 0x2f)) {
		d := e.tick - at
		at = e.tick
		var v []byte
		v = append(v, byte(d&0x7f))
		for d >>= 7; d > 0; d >>= 7 {
			v = append([]byte{byte(d&0x7f | 0x80)}, v...)
		}
		body.Write(v)
		body.Write(e.data)
	}
	out := []byte("MTrk")
	out = binary.BigEndian.AppendUint32(out, uint32(body.Len()))
	return append(out, body.Bytes()...)
}

func smfFile(tpq int, tracks ...[]byte) []byte {
	out := []byte("MThd")
	out = binary.BigEndian.AppendUint32(out, 6)
	out = binary.BigEndian.AppendUint16(out, 1)
	out = binary.BigEndian.AppendUint16(out, uint16(len(tracks)))
	out = binary.BigEndian.AppendUint16(out, uint16(tpq))
	for _, t := range tracks {
		out = append(out, t...)
	}
	return out
}


// littlePiece is three bars of three-four in F for a piano in one track:
// a chord, a triplet, a note tied over a barline, a held bass under it all,
// and a press of the pedal.
func littlePiece() []byte {
	const q = 480
	conductor := trk(
		metaEv(0, 0x03, []byte("Little Piece")...),
		metaEv(0, 0x51, 0x07, 0xa1, 0x20), // 120 to the quarter
		metaEv(0, 0x58, 3, 2, 24, 8),
		metaEv(0, 0x59, 0xff, 0), // one flat, major
	)
	var piano []ev
	piano = append(piano, metaEv(0, 0x03, []byte("Piano")...), ev{0, []byte{0xc0, 0}})
	add := func(key, from, to int) { piano = append(piano, notes(0, key, from, to)...) }
	add(69, 0, q)               // A4
	add(72, q, 2*q)             // C5 and
	add(77, q, 2*q)             // F5 together
	add(70, 2*q, 2*q+q/3)       // a triplet: Bb4,
	add(72, 2*q+q/3, 2*q+2*q/3) // C5,
	add(74, 2*q+2*q/3, 3*q)     // D5
	add(77, 3*q, 4*q)           // F5
	add(76, 4*q, 7*q)           // E5, over the barline
	add(53, 0, 3*q)             // F3
	add(48, 3*q, 6*q)           // C3
	add(41, 6*q, 9*q)           // F2
	piano = append(piano, ev{0, []byte{0xb0, 64, 127}}, ev{q, []byte{0xb0, 64, 0}})
	return smfFile(q, conductor, trk(piano...))
}

// describe writes a bar as its keys and lengths: [69] 1/4, rest 1/2, and a
// ~ for a tie on, a 3 for a triplet.
func describe(m *model.Measure) string {
	var out []string
	for _, el := range m.Voices[0].Elements {
		var keys []int
		var mk *model.Marks
		tie := false
		switch e := el.(type) {
		case *model.Rest:
			out = append(out, "rest "+e.Dur.String())
			continue
		case *model.Note:
			keys, mk, tie = []int{e.Pitch.MIDI()}, &e.Marks, e.TieStart
		case *model.Chord:
			for _, n := range e.Notes {
				keys = append(keys, n.Pitch.MIDI())
			}
			mk, tie = &e.Marks, e.Notes[0].TieStart
		}
		s := fmt.Sprint(keys, " ", el.Duration())
		if tie {
			s += "~"
		}
		if mk.Tuplet != nil {
			s += " 3"
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

func TestAMIDIFileIsWrittenOut(t *testing.T) {
	s, err := Import(bytes.NewReader(littlePiece()))
	var p *Partial
	if !errors.As(err, &p) || len(p.Notes) != 1 || !strings.Contains(p.Notes[0], "sustaining pedal") {
		t.Fatalf("got %v, want the pedal said to be unread", err)
	}
	if s.Identity.Title != "Little Piece" || s.Tempo.BPM != 120 {
		t.Errorf("title %q, tempo %d", s.Identity.Title, s.Tempo.BPM)
	}
	if len(s.Parts) != 2 || len(s.Groups) != 1 || s.Groups[0].Symbol != model.GroupBrace {
		t.Fatalf("%d staves, groups %+v: want the piano's two in a brace", len(s.Parts), s.Groups)
	}
	rh, lh := s.Parts[0], s.Parts[1]
	if rh.Clef != model.Treble || lh.Clef != model.Bass || rh.Key.Fifths != -1 ||
		rh.Time.Beats != 3 || rh.Time.BeatValue != 4 {
		t.Errorf("clefs %v %v, key %+v, time %+v", rh.Clef, lh.Clef, rh.Key, rh.Time)
	}
	if len(rh.Measures) != 3 {
		t.Fatalf("%d bars, want 3", len(rh.Measures))
	}
	for i, want := range []string{
		"[69] 1/4, [72 77] 1/4, [70] 1/12 3, [72] 1/12 3, [74] 1/12 3",
		"[77] 1/4, [76] 1/2~",
		"[76] 1/4, rest 1/2",
	} {
		if got := describe(rh.Measures[i]); got != want {
			t.Errorf("right hand, bar %d: %s\n  want %s", i+1, got, want)
		}
	}
	for i, want := range []string{"[53] 3/4", "[48] 3/4", "[41] 3/4"} {
		if got := describe(lh.Measures[i]); got != want {
			t.Errorf("left hand, bar %d: %s, want %s", i+1, got, want)
		}
	}
	// In F, the B is flat by the key.
	bflat := rh.Measures[0].Voices[0].Elements[2].(*model.Note)
	if bflat.Pitch != (model.Pitch{Step: model.StepB, Octave: 4, Alter: -1}) {
		t.Errorf("key 70 in F is %+v, want B flat", bflat.Pitch)
	}
	tri := rh.Measures[0].Voices[0].Elements
	if !tri[2].(*model.Note).Tuplet.Start || !tri[4].(*model.Note).Tuplet.Stop {
		t.Error("the triplet is not bracketed from its first note to its last")
	}
	if e := rh.Measures[2].Voices[0].Elements[0].(*model.Note); !e.TieStop {
		t.Error("the tie over the barline does not arrive")
	}
}

// A note held while another moves is in a voice of its own.
func TestAHeldNoteIsAVoiceOfItsOwn(t *testing.T) {
	const q = 480
	var flute []ev
	flute = append(flute, ev{0, []byte{0xc0, 73}})
	flute = append(flute, notes(0, 72, 0, 4*q)...)   // C5, the whole bar
	flute = append(flute, notes(0, 79, 0, q)...)     // G5,
	flute = append(flute, notes(0, 77, q, 2*q)...)   // F5,
	flute = append(flute, notes(0, 76, 2*q, 4*q)...) // E5 above it
	s, err := Import(bytes.NewReader(smfFile(q, trk(flute...))))
	if err != nil {
		t.Fatal(err)
	}
	m := s.Parts[0].Measures[0]
	if len(m.Voices) != 2 {
		t.Fatalf("%d voices, want the moving line and the held note apart", len(m.Voices))
	}
	if got := describe(m); got != "[79] 1/4, [77] 1/4, [76] 1/2" {
		t.Errorf("the upper voice is %s", got)
	}
	if n, ok := m.Voices[1].Elements[0].(*model.Note); !ok || n.Pitch.MIDI() != 72 || n.Dur.Cmp(model.Duration{Num: 1, Den: 1}) != 0 {
		t.Errorf("the lower voice is %v", m.Voices[1].Elements)
	}
	if s.Parts[0].Name != "Flute" {
		t.Errorf("a track with no name, playing a flute, is called %q", s.Parts[0].Name)
	}
}

// A piece that opens on an upbeat has it as a short bar of its own.
func TestAPickupIsFound(t *testing.T) {
	const q = 480
	var tune []ev
	add := func(key, from, to int) { tune = append(tune, notes(0, key, from, to)...) }
	add(67, 0, q) // the upbeat
	for bar := 0; bar < 4; bar++ {
		at := q + bar*4*q
		add(72, at, at+2*q)
		add(76, at+2*q, at+4*q)
	}
	s, err := Import(bytes.NewReader(smfFile(q, trk(append(tune, metaEv(0, 0x58, 4, 2, 24, 8))...))))
	if err != nil {
		t.Fatal(err)
	}
	m := s.Parts[0].Measures
	if got := describe(m[0]); got != "[67] 1/4" {
		t.Errorf("the first bar is %s, want the upbeat alone", got)
	}
	if got := describe(m[1]); got != "[72] 1/2, [76] 1/2" {
		t.Errorf("the second bar is %s", got)
	}
}

func TestTheDrumsAreOnAStaffOfTheirOwn(t *testing.T) {
	const q = 480
	var kit []ev
	kit = append(kit, notes(9, 36, 0, 30)...)
	kit = append(kit, notes(9, 42, 0, 30)...)
	kit = append(kit, notes(9, 38, q, q+30)...)
	s, err := Import(bytes.NewReader(smfFile(q, trk(kit...))))
	if err != nil {
		t.Fatal(err)
	}
	p := s.Parts[0]
	if p.Clef != model.Percussion || p.Name != "Drums" {
		t.Fatalf("clef %v, name %q", p.Clef, p.Name)
	}
	c, ok := p.Measures[0].Voices[0].Elements[0].(*model.Chord)
	if !ok || len(c.Notes) != 2 || c.Dur.Cmp(model.Duration{Num: 1, Den: 4}) != 0 {
		t.Fatalf("the first stroke is %v, want kick and hi-hat together, lasting to the snare", p.Measures[0].Voices[0].Elements[0])
	}
	got := map[int]bool{}
	for _, n := range c.Notes {
		got[n.Percussion] = true
	}
	if !got[36] || !got[42] {
		t.Errorf("the drums struck are %v", got)
	}
}

func TestSpelling(t *testing.T) {
	for _, c := range []struct {
		midi, fifths int
		want         model.Pitch
	}{
		{73, -1, model.Pitch{Step: model.StepD, Octave: 5, Alter: -1}},
		{73, 2, model.Pitch{Step: model.StepC, Octave: 5, Alter: 1}},
		{66, -5, model.Pitch{Step: model.StepG, Octave: 4, Alter: -1}},
		{59, -6, model.Pitch{Step: model.StepC, Octave: 4, Alter: -1}},
		{65, 6, model.Pitch{Step: model.StepE, Octave: 4, Alter: 1}},
		{62, -5, model.Pitch{Step: model.StepD, Octave: 4}},
	} {
		if got := spell(c.midi, c.fifths); got != c.want {
			t.Errorf("%d in %d fifths is %+v, want %+v", c.midi, c.fifths, got, c.want)
		}
	}
}

func TestNotAMIDIFile(t *testing.T) {
	if _, err := Import(strings.NewReader("RIFF....WAVE")); err == nil {
		t.Error("a WAV file was read as MIDI")
	}
}
