/*
 * sibelius75_test.go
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
	"encoding/binary"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

/*
 * Sibelius 7.5 and 8.
 *
 * The files of the Ukrainian Art Song Project are all of this release, and
 * none of them opened: the chunks and the bars were found, and then not a
 * note was. What is tested here is what was different about them — the
 * shorter note, the second form of the wider header, the sign for common
 * time, and the tuplets that are hidden and still count.
 *
 * Each of those songs is published in several keys, and a reading of one
 * was checked against a reading of the others: the same rhythm in every
 * staff and every pitch moved by the same interval, in forty-nine files of
 * fourteen songs.
 */

// shortNote is a note as Sibelius 7.5 writes it: closed by 0xff, with
// three bytes or six before that according to its flags.
func shortNote(dia, midi byte, flags byte) []byte {
	b := []byte{0x4b, 0x00, dia, 2 * midi, 0x00, flags}
	switch flags {
	case 0x0e:
		b = append(b, 0x30, 0, 0, 0, 0, 0)
	default:
		b = append(b, 0, 0, 0)
	}
	return append(b, 0xff)
}

// tail is how every note record ends after its last note.
func tail() []byte { return append([]byte{0x1d, 0x02}, make([]byte, 40)...) }

func TestAShortNoteEndsWhereItIsClosed(t *testing.T) {
	// The two lengths side by side in one chord, since a reader that
	// counted thirteen bytes to a note read the first file it was tried on
	// and lost a hundred and nineteen notes of the second.
	b := []byte{0x07, 0x01, 0x00, 0x20, 0, 0, 0, 3} // an eighth, accented, three notes
	b = append(b, shortNote(40, 69, 0x0e)...)       // A4
	b = append(b, shortNote(42, 72, 0x08)...)       // C5
	b = append(b, shortNote(44, 76, 0x0e)...)       // E5
	b = append(b, tail()...)
	nr, err := readNoteRestShort(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(nr.notes) != 3 || nr.notes[0].midi != 69 || nr.notes[1].midi != 72 || nr.notes[2].diatonic != 44 {
		t.Fatalf("read %+v", nr.notes)
	}
	if d, _ := noteValue(nr.code); d != (model.Duration{Num: 1, Den: 8}) {
		t.Errorf("an eighth read as %v", d)
	}
	// The later reader finds a note by its step written a second time,
	// which these do not have: it must not be the one used.
	if _, err := readNoteRest(b); err == nil {
		t.Error("the later layout read a note that is not written that way")
	}
}

func TestAShortTiedNoteCarriesItsTieAsNumbers(t *testing.T) {
	b := []byte{0x18, 0x01, 0, 0, 0, 0, 0, 2, 0x4b, 0x80} // a dotted quarter, two notes, the first tied
	tie := make([]byte, shortTie)
	tie[0] = 0x4c
	b = append(b, tie...)
	b = append(b, 44, 152, 0x00, 0x0e, 0x30, 0, 0, 0, 0, 0, 0xff) // E5
	b = append(b, shortNote(40, 69, 0x0e)...)
	b = append(b, tail()...)
	nr, err := readNoteRestShort(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(nr.notes) != 2 || !nr.notes[0].tied || nr.notes[0].midi != 76 || nr.notes[1].tied || nr.notes[1].midi != 69 {
		t.Fatalf("read %+v", nr.notes)
	}
}

func TestAShortRestHasNoNotes(t *testing.T) {
	nr, err := readNoteRestShort(append([]byte{0x08, 0, 0, 0, 0, 0, 0, 0}, tail()...))
	if err != nil || len(nr.notes) != 0 {
		t.Fatalf("read %+v, %v", nr, err)
	}
}

// header builds what stands before an object's body: its type and place,
// its offsets, its voices, and the run of bytes it is found by.
func header(typ byte, pos uint16, wideWith byte, hidden bool) []byte {
	b := []byte{typ}
	b = binary.BigEndian.AppendUint16(b, pos)
	b = append(b, 0xff, 0xff, 0xff, 0xe8) // the first offset
	if wideWith != 0 {
		b = append(b, 0, 0, 0, 2, 0, 0, 0, wideWith, 0xff, 0xff, 0xff, 0xe8)
		b = append(b, make([]byte, 8)...)
	} else {
		b = append(b, make([]byte, 12)...)
	}
	b = append(b, 0x01) // the first voice
	b = append(b, anchor...)
	if hidden {
		b = append(b, 1)
	} else {
		b = append(b, 0)
	}
	b = append(b, make([]byte, 20)...)
	return append(b, bodyMark...)
}

func TestTheWiderHeaderIsWrittenTwoWays(t *testing.T) {
	// A time signature after the first: 2 and 1 in the later files, 2 and
	// 2 in these. Taken for the narrow kind, its type was read out of the
	// middle of an offset and the change of meter was never seen.
	for _, with := range []byte{1, 2} {
		p := append(make([]byte, 0x20), header(tTime, 0xffff, with, false)...)
		p = append(p, 4, 8, 0, 0)
		a := bytes.Index(p, anchor)
		o, ok := objectAt(p, a, len(p))
		if !ok || o.typ != tTime {
			t.Errorf("a wider header ending in %d read as type %#x, %v; want a time signature", with, o.typ, ok)
		}
	}
	p := append(make([]byte, 0x20), header(tNoteRest, 256, 0, false)...)
	p = append(p, 7, 0, 0, 0)
	o, ok := objectAt(p, bytes.Index(p, anchor), len(p))
	if !ok || o.typ != tNoteRest || o.pos != 256 || o.hidden {
		t.Errorf("a narrow header read as %+v, %v", o, ok)
	}
}

func TestAHiddenObjectSaysSo(t *testing.T) {
	p := append(make([]byte, 0x20), header(tTuplet, 256, 0, true)...)
	p = append(p, 0, 0, 0, 0xaa)
	o, ok := objectAt(p, bytes.Index(p, anchor), len(p))
	if !ok || o.typ != tTuplet || !o.hidden {
		t.Fatalf("read %+v, %v; want a hidden tuplet", o, ok)
	}
	if span(o.body) != 0xaa {
		t.Errorf("the tuplet covers %d ticks, want 170", span(o.body))
	}
}

func TestCommonTimeIsKnownByItsSign(t *testing.T) {
	for sign, want := range map[string]model.TimeSymbol{"\uf063": model.TimeCommon, "\uf043": model.TimeCut} {
		b := []byte{4, 8, 0, 0, 0, 0x1c}
		if want == model.TimeCut {
			b[0], b[1] = 2, 9
		}
		s := utf16be(sign)
		b = binary.BigEndian.AppendUint32(b, uint32(len(s)))
		b = append(b, s...)
		b = append(b, 0x01, 0xbb, 0x02)
		ts, ok := timeSigText(b)
		if !ok || ts.Symbol != want || ts.Beats*4/ts.BeatValue != 4 {
			t.Errorf("the sign %q read as %+v, %v", sign, ts, ok)
		}
	}
}

func TestWhichReleasesAreRead(t *testing.T) {
	for hi, want := range map[uint32]bool{
		0x0a: true, 0x36: false, 0x39: false, 0x3d: true,
		// Between two that are read, and not read for it: no file of 8.1
		// to 8.5 has been seen.
		0x3e: false,
		0x3f: true, 0x40: true, 0x41: false,
	} {
		if got := reads(hi); got != want {
			t.Errorf("format %#x: read %v, want %v", hi, got, want)
		}
	}
	_, err := Import(bytes.NewReader(scrambled(t, 0x3e0001, 7, []byte("x"))))
	if err == nil || !strings.Contains(err.Error(), "Sibelius 8.1 to 8.5") {
		t.Fatalf("a file of 8.1 to 8.5 gave %v", err)
	}
}
