/*
 * sysfont_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package sysfont

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sync"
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

// lookIn points the package at a folder of the test's own, and puts it
// back afterwards.
func lookIn(t *testing.T, dir string) {
	t.Helper()
	was := dirs
	dirs = func() []string { return []string{dir, filepath.Join(dir, "nowhere")} }
	once = sync.Once{}
	t.Cleanup(func() {
		dirs = was
		once = sync.Once{}
	})
}

func TestTheFontsInAFolderAreFoundByFamily(t *testing.T) {
	dir := t.TempDir()
	script := smufl.TextFaceNamed("Petaluma Script").Data()
	// One font in a collection, the same one again as a file of its own
	// further down, and something with a font's name that is not one.
	os.WriteFile(filepath.Join(dir, "both.ttc"), collection(smufl.FontData(), script), 0o644)
	os.MkdirAll(filepath.Join(dir, "more"), 0o755)
	os.WriteFile(filepath.Join(dir, "more", "script.otf"), script, 0o644)
	os.WriteFile(filepath.Join(dir, "broken.ttf"), []byte("this is not a font"), 0o644)
	os.WriteFile(filepath.Join(dir, "notes.txt"), script, 0o644)
	lookIn(t, dir)

	names := Names()
	if len(names) != 2 || names[0] != "Bravura" || names[1] != "Petaluma Script" {
		t.Fatalf("the folder's fonts are %q", names)
	}
	if fams := Families(); len(fams[1].Faces) != 1 {
		t.Errorf("the same face in two files is listed %d times", len(fams[1].Faces))
	}
	// Asked for in any letters, and for a face the family has not got:
	// the nearest it has.
	face, ok := Find(" petaluma script ", true, true)
	if !ok || face.Family != "Petaluma Script" || face.Bold || face.Italic {
		t.Fatalf("the bold italic of a family with one face is %+v, %v", face, ok)
	}
	if _, ok := Find("Nothing Of The Kind", false, false); ok {
		t.Error("a font nobody has was found")
	}
	data, err := Load(face)
	if err != nil {
		t.Fatal(err)
	}
	font, err := sfnt.Parse(data)
	if err != nil || font.PostScriptName == "" {
		t.Fatalf("what was loaded does not read as a font: %v", err)
	}
	if string(data[:4]) == "ttcf" {
		t.Error("the whole collection was loaded for one font of it")
	}
}

// A font says in itself whether it may be carried inside a document.
func TestAFontThatMayNotBeCarriedIsNeitherOfferedNorLoaded(t *testing.T) {
	dir := t.TempDir()
	script := smufl.TextFaceNamed("Petaluma Script").Data()
	path := filepath.Join(dir, "script.otf")
	os.WriteFile(path, script, 0o644)
	lookIn(t, dir)
	if names := Names(); len(names) != 1 {
		t.Fatalf("the folder's fonts are %q", names)
	}
	fam := byName["petaluma script"]
	fam.Faces[0].Restricted = true
	if names := Names(); len(names) != 0 {
		t.Errorf("a font that may not be carried is offered: %q", names)
	}
	if _, err := Load(fam.Faces[0]); !errors.Is(err, ErrRestricted) {
		t.Errorf("loading it gave %v", err)
	}
}

func TestWhichFaceOfAFamilyIsNearest(t *testing.T) {
	lookIn(t, t.TempDir())
	Families()
	face := func(style string, weight int, italic bool) Face {
		return Face{Face: sfnt.Face{Family: "Many", Style: style, Weight: weight,
			Bold: weight >= 600, Italic: italic}}
	}
	byName["many"] = &Family{Name: "Many", Faces: []Face{
		face("Light", 300, false), face("Regular", 400, false), face("Italic", 400, true),
		face("Demi", 600, false), face("Heavy", 900, false), face("Heavy Italic", 900, true),
	}}
	for _, c := range []struct {
		bold, italic bool
		want         string
	}{
		{false, false, "Regular"}, {true, false, "Demi"},
		{false, true, "Italic"}, {true, true, "Heavy Italic"},
	} {
		got, _ := Find("Many", c.bold, c.italic)
		if got.Style != c.want {
			t.Errorf("bold %v italic %v is %q, want %q", c.bold, c.italic, got.Style, c.want)
		}
	}
}
