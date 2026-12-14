/*
 * sibelius_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package sibelius

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
)

// scrambled builds a one-chunk file around a payload the way Sibelius
// writes one: deflated, then scrambled with the seed given.
func scrambled(t *testing.T, version, seed uint32, payload []byte) []byte {
	t.Helper()
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(payload)
	w.Close()
	var b bytes.Buffer
	word := func(v uint32) { binary.Write(&b, binary.BigEndian, v) }
	b.Write(magic)
	word(version)
	word(0) // saved at
	word(modeCompressed | modeScrambled)
	word(0)
	b.Write(make([]byte, 0x17))
	word(seed)
	b.Write(make([]byte, 0x23))
	if version > 0x210000 {
		word(0) // items: a count only the newer containers have
	}
	k := newKeystream(seed)
	for _, c := range z.Bytes() {
		b.WriteByte(c ^ k.next())
	}
	return b.Bytes()
}

func TestAChunkIsUnscrambledAndInflated(t *testing.T) {
	want := []byte("the music is in here, under the noise")
	for _, seed := range []uint32{0, 1, 0x6d8b68c7, 0xffffffff} {
		c, err := readChunk(scrambled(t, 0x3f0004, seed, want), 0)
		if err != nil {
			t.Fatalf("seed %#x: %v", seed, err)
		}
		if !bytes.Equal(c.payload, want) {
			t.Errorf("seed %#x: read %q", seed, c.payload)
		}
	}
}

func TestTheKeystreamIsSibelius(t *testing.T) {
	// The seed and the first two scrambled bytes of the score chunk of a
	// file Sibelius 2020 saved. Unscrambled they are a zlib header: 0x78,
	// and a second byte that makes the pair a multiple of 31.
	k := newKeystream(0x5c987357)
	a, b := 0x58^k.next(), 0x82^k.next()
	if a != 0x78 || (int(a)<<8|int(b))%31 != 0 {
		t.Fatalf("unscrambled to %#x %#x, which is not a zlib header", a, b)
	}
}

// One note of a chord as Sibelius 2019 writes it: 0x4b, flags, the staff
// step (middle C is 35), twice the key number, and its other fields.
func plainNote(dia, midi byte) []byte {
	return []byte{0x4b, 0, dia, 2 * midi, 0, 0x22, 0, 0, 0, 0xff, dia, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
}

func TestAChordIsReadNoteByNote(t *testing.T) {
	b := []byte{0x18, 0x01, 0x20, 0x00, 0, 0, 0, 2} // dotted quarter, fermata, two notes
	b = append(b, plainNote(42, 73)...)             // C#5
	b = append(b, plainNote(45, 78)...)             // F#5
	b = append(b, 0x1d, 0x02, 0, 0, 0)
	nr, err := readNoteRest(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(nr.notes) != 2 || nr.notes[0].midi != 73 || nr.notes[1].diatonic != 45 {
		t.Fatalf("read %+v", nr.notes)
	}
	if d, _ := noteValue(nr.code); d != (model.Duration{Num: 3, Den: 8}) {
		t.Errorf("a dotted quarter read as %v", d)
	}
	el, mk := (&builder{missed: map[string]int{}}).element(nr, model.Duration{Num: 3, Den: 8})
	if _, ok := el.(*model.Chord); !ok || len(mk.Articulations) != 1 || mk.Articulations[0] != model.Fermata {
		t.Errorf("made %T with %v", el, mk.Articulations)
	}
}

func TestATiedNoteHasItsTieAheadOfItsPitch(t *testing.T) {
	b := []byte{0x19, 0x01, 0, 0, 0, 0, 0, 1, 0x4b, 0x80, 0x4c}
	b = append(b, make([]byte, 40)...)
	for _, s := range []string{"line.staff.tie", "DEFAULT", "LINEAR"} {
		u := utf16be(s)
		b = binary.BigEndian.AppendUint32(b, uint32(len(u)))
		b = append(b, u...)
	}
	b = append(b, 0x02, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	b = append(b, 33, 114, 0, 0x22, 0, 0, 0, 0xff, 33) // A3
	b = append(b, make([]byte, 12)...)
	nr, err := readNoteRest(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(nr.notes) != 1 || !nr.notes[0].tied || nr.notes[0].midi != 57 {
		t.Fatalf("read %+v", nr.notes)
	}
}

func TestANewerNoteHasMoreFields(t *testing.T) {
	// Sibelius 2020.3 on writes more between a note's pitch and the second
	// copy of its step, and that second copy need not follow 0xff.
	b := []byte{0x47, 0x02, 0, 0, 0, 0, 0, 1, // a grace eighth
		0x4b, 0x00, 42, 146, 0x00, 0x99, 0x02, 0x10, 0, 0, 0, 0x02, 42}
	b = append(b, make([]byte, 30)...)
	nr, err := readNoteRest(b)
	if err != nil {
		t.Fatal(err)
	}
	if !nr.grace || len(nr.notes) != 1 || nr.notes[0].midi != 73 {
		t.Fatalf("read %+v", nr)
	}
	if d, ok := noteValue(nr.code); !ok || d != (model.Duration{Num: 1, Den: 8}) {
		t.Errorf("a grace eighth's value read as %v", d)
	}
}

func TestALyricSaysWhetherItEndsAWord(t *testing.T) {
	lyric := func(words string, ends byte) []byte {
		var b []byte
		b = append(b, 0, 0, 2, 0) // held for a half note
		b = append(b, make([]byte, 20)...)
		b = append(b, 0x20)
		u := utf16be(words)
		b = binary.BigEndian.AppendUint32(b, uint32(len(u)))
		b = append(b, u...)
		s := utf16be("text.staff.space.hypen.lyrics.verse2")
		b = binary.BigEndian.AppendUint32(b, uint32(len(s)))
		b = append(b, s...)
		tail := make([]byte, 34)
		tail[0], tail[9], tail[27], tail[31] = 0x34, 0x64, ends, 1
		return append(b, tail...)
	}
	text, verse, ends, _, ok := readLyric(lyric("ge", 0))
	if !ok || text != "ge" || verse != 2 || ends {
		t.Errorf("read %q verse %d ends %v", text, verse, ends)
	}
	if _, _, ends, _, _ := readLyric(lyric("ki,", 1)); !ends {
		t.Error("\"ki,\" ends its word")
	}

	// Na-ge-ki: begin, middle, end; then "na" alone, a word of its own.
	var marks [4]model.Marks
	recs := []lyricRec{
		{at: 0, text: "Na", marks: &marks[0]}, {at: 1, text: "ge", marks: &marks[1]},
		{at: 2, text: "ki,", endsWord: true, marks: &marks[2]}, {at: 3, text: "na", endsWord: true, marks: &marks[3]},
	}
	(&builder{missed: map[string]int{}}).sing(recs)
	want := []model.Syllabic{model.SyllableBegin, model.SyllableMiddle, model.SyllableEnd, model.SyllableSingle}
	for i, w := range want {
		if got := marks[i].Lyrics[0].Syllabic; got != w {
			t.Errorf("%s: syllabic %v, want %v", recs[i].text, got, w)
		}
	}
}

func TestTempoAndTextMarkup(t *testing.T) {
	tm := tempoFrom(`Largo\b\ \B\e tranquil  (\ctext.character.musictext\\s71\q\fTimes New Roman\ = 56\f_\)`)
	if tm.BPM != 56 || tm.Unit != (model.Duration{Num: 1, Den: 4}) || tm.Text != "Largo e tranquil" || !tm.Parens {
		t.Errorf("read %+v", tm)
	}
	tm = tempoFrom(`Andantino, with life (\ctext.character.musictext\q.\f_\=58)`)
	if tm.BPM != 58 || tm.Unit != (model.Duration{Num: 3, Den: 8}) {
		t.Errorf("a dotted quarter at 58 read as %+v", tm)
	}
	if got := plainText(`poco a poco\n\cresc.`); got != "poco a poco cresc." {
		t.Errorf("plainText: %q", got)
	}
}

func TestATimeSignatureIsKnownByItsFigures(t *testing.T) {
	b := []byte{6, 7, 0, 3, 0, 0}
	s := utf16be(`6\n\8`)
	b = binary.BigEndian.AppendUint32(b, uint32(len(s)))
	b = append(b, s...)
	ts, ok := timeSigText(b)
	if !ok || ts.Beats != 6 || ts.BeatValue != 8 {
		t.Errorf("read %v, %v", ts, ok)
	}
	if _, ok := timeSigText([]byte{6, 7, 0, 3, 0, 0, 0, 0, 0, 0}); ok {
		t.Error("a body with no figures was taken for a time signature")
	}
}

func TestAFileFromAnotherReleaseSaysWhich(t *testing.T) {
	_, err := Import(bytes.NewReader(scrambled(t, 0x390016, 7, []byte("x"))))
	if err == nil || !strings.Contains(err.Error(), "Sibelius 7,") {
		t.Fatalf("got %v", err)
	}
	var partial format.Partial
	if errors.As(err, &partial) {
		t.Error("a release that is not read is not a partial read")
	}
}

func TestNotAFile(t *testing.T) {
	if _, err := Import(strings.NewReader("Garbage")); err == nil {
		t.Fatal("read garbage")
	}
}

func TestNoteValues(t *testing.T) {
	for code, want := range map[byte]model.Duration{
		0x07: {Num: 1, Den: 8},
		0x08: {Num: 1, Den: 4},
		0x09: {Num: 1, Den: 2},
		0x0a: {Num: 1, Den: 1},
		0x18: {Num: 3, Den: 8},
		0x19: {Num: 3, Den: 4},
		0x28: {Num: 7, Den: 16},
		0x06: {Num: 1, Den: 16},
	} {
		got, ok := noteValue(code)
		if !ok || got != want {
			t.Errorf("%#x: got %v, want %v", code, got, want)
		}
	}
}

func TestPitchesAreSpelledFromTheStep(t *testing.T) {
	for _, c := range []struct {
		dia, midi int
		want      string
	}{
		{35, 60, "C4"}, {35, 61, "C#4"}, {36, 63, "D#4"}, {47, 80, "Ab5"}, {48, 83, "B5"}, {27, 47, "B2"},
	} {
		p := pitch(c.dia, c.midi)
		got := fmt.Sprintf("%v%d", p.Step, p.Octave)
		switch p.Alter {
		case 1:
			got = fmt.Sprintf("%v#%d", p.Step, p.Octave)
		case -1:
			got = fmt.Sprintf("%vb%d", p.Step, p.Octave)
		}
		if got != c.want {
			t.Errorf("%d/%d: got %s, want %s", c.dia, c.midi, got, c.want)
		}
	}
}

// TestFiles reads the .sib files in $SIB_DIR, which are not in the
// repository: Sibelius scores are other people's music.
//
//	SIB_DIR=~/scores go test ./internal/format/sibelius -run Files -v
func TestFiles(t *testing.T) {
	dir := os.Getenv("SIB_DIR")
	if dir == "" {
		t.Skip("SIB_DIR is not set")
	}
	var files []string
	filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(strings.ToLower(p), ".sib") {
			files = append(files, p)
		}
		return nil
	})
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s, err := Import(bytes.NewReader(b))
		if s == nil {
			t.Logf("%s: %v", filepath.Base(f), err)
			continue
		}
		t.Logf("%s: %q by %q, %d parts, %d bars; %v", filepath.Base(f), s.Identity.Title,
			s.Identity.Composer, len(s.Parts), len(s.Parts[0].Measures), err)
		var partial format.Partial
		if errors.As(err, &partial) {
			for _, d := range partial.Details() {
				t.Logf("    %s", d)
			}
		}
		if os.Getenv("SIB_DUMP") != "" {
			dump(t, s)
		}
	}
}

func dump(t *testing.T, s *model.Score) {
	for pi, p := range s.Parts {
		t.Logf("part %d %q clef %v key %d time %v hidden %v", pi, p.Name, p.Clef, p.Key.Fifths, p.Time, p.Hidden)
		for mi, m := range p.Measures {
			if mi >= 25 && os.Getenv("SIB_DUMP") != "all" {
				break
			}
			var line []string
			if m.Time != nil {
				line = append(line, fmt.Sprintf("[%v]", *m.Time))
			}
			if m.Key != nil {
				line = append(line, fmt.Sprintf("[key %d]", m.Key.Fifths))
			}
			if m.Clef != nil {
				line = append(line, fmt.Sprintf("[%v]", *m.Clef))
			}
			for vi, v := range m.Voices {
				line = append(line, fmt.Sprintf("v%d:", vi+1))
				for _, e := range v.Elements {
					line = append(line, describe(e))
				}
			}
			t.Logf("  %d: %s", mi+1, strings.Join(line, " "))
		}
	}
}

func describe(e model.Element) string {
	name := func(n *model.Note) string {
		p := n.Pitch
		acc := map[int]string{-2: "bb", -1: "b", 0: "", 1: "#", 2: "x"}[p.Alter]
		s := fmt.Sprintf("%v%s%d", p.Step, acc, p.Octave)
		if n.TieStart {
			s += "~"
		}
		return s
	}
	var s string
	var mk *model.Marks
	switch e := e.(type) {
	case *model.Note:
		s, mk = name(e)+"/"+e.Dur.String(), &e.Marks
	case *model.Chord:
		var ns []string
		for _, n := range e.Notes {
			ns = append(ns, name(n))
		}
		s, mk = "<"+strings.Join(ns, " ")+">/"+e.Dur.String(), &e.Marks
	case *model.Rest:
		s, mk = "r/"+e.Dur.String(), &e.Marks
		if e.Hidden {
			s = "(" + s + ")"
		}
	default:
		return fmt.Sprintf("%T", e)
	}
	if mk.Tuplet != nil {
		s += fmt.Sprintf("{%d:%d}", mk.Tuplet.Actual, mk.Tuplet.Normal)
	}
	if mk.Octave != nil {
		s += fmt.Sprintf("{8va%+d}", mk.Octave.Amount)
	}
	if mk.Dynamic != model.DynamicNone {
		s += "{" + mk.Dynamic.String() + "}"
	}
	for _, tx := range mk.Texts {
		s += "{\"" + tx.Text + "\"}"
	}
	if mk.Clef != nil {
		s += fmt.Sprintf("{clef %v}", *mk.Clef)
	}
	return s
}

func TestReleasesAreNamed(t *testing.T) {
	for v, want := range map[uint32]string{
		0x00080008: "Sibelius 2", 0x000a0019: "Sibelius 3", 0x00360002: "Sibelius 6",
		0x003f0004: "Sibelius 8.6 to 2020.1", 0x00440001: "Sibelius 2024 or later",
	} {
		if got := release(v); got != want {
			t.Errorf("%#x: %q, want %q", v, got, want)
		}
	}
}

func TestASibelius3NoteIsTenBytes(t *testing.T) {
	b := []byte{0x08, 0x01, 0, 0, 0, 0, 0, 0, 2, // a quarter, two notes
		0x4b, 0x00, 36, 124, 0, 8, 0, 0, 0, 0xff, // D4
		0x4b, 0x80, 0x4c, 0, 0, 0, 0, 2, 0, 43, 148, 0, 8, 0, 0, 0, 0xff, // A4, tied
		6, 0, 0, 0}
	nr, err := readNoteRest3(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(nr.notes) != 2 || nr.notes[0].midi != 62 || nr.notes[1].midi != 74 || !nr.notes[1].tied {
		t.Fatalf("read %+v", nr.notes)
	}
}

func TestSibelius3NumbersItsStyles(t *testing.T) {
	styles := []string{"Common symbols", "Special noteheads etc.", "Special symbols", "Title"}
	b := []byte{0x20}
	u := utf16be("White Christmas")
	b = binary.BigEndian.AppendUint32(b, uint32(len(u)))
	b = append(append(b, u...), 3, 0, 0)
	words, style, ok := text3(b, styles)
	if !ok || words != "White Christmas" || !strings.HasSuffix(style, ".title") {
		t.Errorf("read %q in %q", words, style)
	}

	// A tuplet: its figure, its style, three bytes, the ratio.
	tu := []byte{0, 0, 0, 0x66, 0, 0, 0, 0, 0x11, 0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0x20, 0, 0, 0, 2, 0, '5', 0x19, 0, 0, 0x20, 5, 4}
	if a, n := tupletRatio3(tu); a != 5 || n != 4 {
		t.Errorf("a quintuplet read as %d:%d", a, n)
	}

	if got := tempoFrom(`\fOpus Text\q\f_\. = 48`); got.BPM != 48 || got.Unit != (model.Duration{Num: 3, Den: 8}) {
		t.Errorf("a Sibelius 3 metronome mark read as %+v", got)
	}
}

// A whole Sibelius 3 score, as small as one can be: a system staff of one
// bar, one piano staff of one bar holding a whole-note G, and the list of
// instruments after the music.
func TestASibelius3ScoreIsRead(t *testing.T) {
	var p []byte
	object := func(typ byte, pos uint16, voices byte, body ...byte) {
		p = append(p, typ, byte(pos>>8), byte(pos), 0, 0, 0, 0, voices, 0x0c, 0, 0, 0, 0, 0, 0xff)
		p = append(p, body...)
	}
	str := func(s string) {
		u := utf16be(s)
		p = binary.BigEndian.AppendUint32(p, uint32(len(u)))
		p = append(p, u...)
	}
	bar := func(n byte) { p = append(p, 0, 5, 0, 0, 1, 0, 0, 0, 0, 0, n) }

	p = append(p, make([]byte, 64)...)
	object(tKey, endOfBar, 0x0f, 1, 3, 2, 0) // G major, for the score
	bar(0)                                   // the system staff's bar
	p = append(p, 6, 1, 0, 0x20, 0, 0, 0, 0)
	object(tClef, endOfBar, 0x0f, 0, 1, 0) // treble
	object(tKey, endOfBar, 0x0f, 1, 3, 2, 0)
	object(tInstrument, endOfBar, 0x0f, 0, 0, 0, 0, 0, 0)
	bar(1)
	object(tNoteRest, 0, 1, 0x0a, 1, 0, 0, 0, 0, 0, 0, 1,
		0x4b, 0, 39, 134, 0, 8, 0, 0, 0, 0xff, 6, 0, 0, 0) // G4, a whole note
	p = append(p, 6, 1, 0, 0x20)
	for _, s := range []string{"Piano", "Pno.", "KeyboardBracket", "WHITENOTES", "Piano"} {
		str(s)
	}
	p = binary.BigEndian.AppendUint32(p, 1)

	s, err := Import(bytes.NewReader(scrambled(t, 0x000a0019, 0x1234, p)))
	if s == nil {
		t.Fatal(err)
	}
	if len(s.Parts) != 1 || s.Parts[0].Name != "Piano" || s.Parts[0].Key.Fifths != 1 || s.Parts[0].Clef != model.Treble {
		t.Fatalf("parts: %+v", s.Parts)
	}
	m := s.Parts[0].Measures
	if len(m) != 1 || len(m[0].Voices) == 0 || len(m[0].Voices[0].Elements) != 1 {
		t.Fatalf("bars: %+v", m)
	}
	n, ok := m[0].Voices[0].Elements[0].(*model.Note)
	if !ok || n.Pitch.MIDI() != 67 || n.Dur != (model.Duration{Num: 1, Den: 1}) {
		t.Fatalf("the note is %#v", m[0].Voices[0].Elements[0])
	}
}
