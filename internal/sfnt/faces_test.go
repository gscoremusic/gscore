/*
 * faces_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package sfnt_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/stricaud/gscore/internal/sfnt"
	"github.com/stricaud/gscore/internal/smufl"
)

// collection puts fonts in one file the way a .ttc does: a header saying
// where each font's directory is, and each font after it with the places
// of its tables moved along by how far in it now starts.
func collection(fonts ...[]byte) []byte {
	head := 12 + 4*len(fonts)
	out := make([]byte, head)
	copy(out, "ttcf")
	binary.BigEndian.PutUint32(out[4:], 0x00010000)
	binary.BigEndian.PutUint32(out[8:], uint32(len(fonts)))
	for i, f := range fonts {
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		base := len(out)
		binary.BigEndian.PutUint32(out[12+4*i:], uint32(base))
		out = append(out, f...)
		tables := int(binary.BigEndian.Uint16(f[4:]))
		for t := 0; t < tables; t++ {
			at := base + 12 + 16*t + 8
			binary.BigEndian.PutUint32(out[at:], binary.BigEndian.Uint32(out[at:])+uint32(base))
		}
	}
	return out
}

func script(t *testing.T) []byte {
	t.Helper()
	f := smufl.TextFaceNamed("Petaluma Script")
	if f == nil {
		t.Fatal("gscore has lost the face these tests borrow")
	}
	return f.Data()
}

// A font is chosen by its family, and the file says which that is.
func TestAFileSaysWhatFontItIs(t *testing.T) {
	faces, err := sfnt.Faces(bytes.NewReader(script(t)))
	if err != nil {
		t.Fatal(err)
	}
	if len(faces) != 1 {
		t.Fatalf("a file that is one font has %d in it", len(faces))
	}
	f := faces[0]
	if f.Family != "Petaluma Script" || f.Offset != 0 {
		t.Errorf("the font says it is %q at %d", f.Family, f.Offset)
	}
	if f.Bold || f.Italic || f.Restricted {
		t.Errorf("an upright face anybody may carry came back as %+v", f)
	}
	if _, err := sfnt.Faces(bytes.NewReader([]byte("not a font at all"))); err == nil {
		t.Error("a file that is not a font was read as one")
	}
}

// Most of the fonts on a Mac are in collections, and a PDF and a page
// each want one font in one file.
func TestOneFontComesOutOfACollection(t *testing.T) {
	ttc := collection(smufl.FontData(), script(t))
	faces, err := sfnt.Faces(bytes.NewReader(ttc))
	if err != nil {
		t.Fatal(err)
	}
	if len(faces) != 2 || faces[0].Family != "Bravura" || faces[1].Family != "Petaluma Script" {
		t.Fatalf("the collection holds %+v", faces)
	}
	one, err := sfnt.Extract(ttc, faces[1].Offset)
	if err != nil {
		t.Fatal(err)
	}
	if len(one) >= len(ttc) || string(one[:4]) == "ttcf" {
		t.Fatalf("what came out is %d bytes of a %d byte collection, and begins %q", len(one), len(ttc), one[:4])
	}
	got, err := sfnt.Parse(one)
	if err != nil {
		t.Fatalf("the font taken out does not read: %v", err)
	}
	want, err := sfnt.Parse(script(t))
	if err != nil {
		t.Fatal(err)
	}
	if got.PostScriptName != want.PostScriptName || got.UnitsPerEm != want.UnitsPerEm {
		t.Errorf("it is %q on %d, want %q on %d", got.PostScriptName, got.UnitsPerEm,
			want.PostScriptName, want.UnitsPerEm)
	}
	for _, r := range "dolce Mf" {
		if g, w := got.Advance(got.GlyphIndex(r)), want.Advance(want.GlyphIndex(r)); g != w || g == 0 {
			t.Errorf("%q is %d wide, want %d", r, g, w)
		}
	}
	// A font file sums to one number whatever is in it, which is how a
	// reader that checks knows the file is whole.
	var sum uint32
	for i := 0; i+4 <= len(one); i += 4 {
		sum += binary.BigEndian.Uint32(one[i:])
	}
	if len(one)%4 != 0 {
		t.Errorf("the font is %d bytes, not a whole number of words", len(one))
	}
	if sum != 0xB1B0AFBA {
		t.Errorf("the file sums to %#x, want 0xB1B0AFBA", sum)
	}
}

func TestAFileThatIsOneFontIsHandedBackAsItIs(t *testing.T) {
	data := script(t)
	one, err := sfnt.Extract(data, 0)
	if err != nil || !bytes.Equal(one, data) {
		t.Errorf("one font came back changed, or not at all: %v", err)
	}
	if _, err := sfnt.Extract(data, 64); err == nil {
		t.Error("a second font was taken out of a file that holds one")
	}
}
