/*
 * cli_raw_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package main

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"testing"

	gscorefmt "github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/model"
)

// unpacked lays a .gscore out in a folder, file for file, which is what
// git does with one that keeps its versions when it is cloned.
func unpacked(t *testing.T, path string) string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	dir := t.TempDir()
	for _, f := range zr.File {
		to := filepath.Join(dir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// And what a clone has that is not the score's.
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestABareScoreIsReadWithWhatLiesBesideIt(t *testing.T) {
	dir := unpacked(t, scoreWithASymbol(t))
	scores, reg, err := gscorefmt.ReadRaw(filepath.Join(dir, "score.json"))
	if err != nil || len(scores) != 1 {
		t.Fatalf("the score.json of an unpacked file was not read: %v", err)
	}
	marks := 0
	for _, el := range scores[0].Parts[0].Measures[0].Voices[0].Elements {
		if _, ok := el.(*model.SymbolElement); ok {
			marks++
		}
	}
	if marks != 1 {
		t.Errorf("the score read has %d marks, and was written with one", marks)
	}
	if _, ok := reg.Lookup("device"); !ok {
		t.Errorf("the drawing beside it was not read: %v", reg.Names())
	}
}

func TestABareScoreUnderAnotherNameIsReadByItself(t *testing.T) {
	// As `git show REVISION:score.json > old.json` leaves it: in a folder
	// that is not the score's, whatever else happens to be in it.
	dir := unpacked(t, scoreWithASymbol(t))
	data, err := os.ReadFile(filepath.Join(dir, "score.json"))
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, "old.json")
	if err := os.WriteFile(old, data, 0o644); err != nil {
		t.Fatal(err)
	}
	scores, reg, err := gscorefmt.ReadRaw(old)
	if err != nil || len(scores) != 1 {
		t.Fatalf("a score.json under another name was not read: %v", err)
	}
	if names := reg.Names(); len(names) != 0 {
		t.Errorf("it took %v from the folder it happened to be in", names)
	}
}

func TestWhatIsNotAScoreIsRefusedByName(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "notes.json")
	if err := os.WriteFile(bad, []byte(`{"half": `), 0o644); err != nil {
		t.Fatal(err)
	}
	if scores, _, err := gscorefmt.ReadRaw(bad); err == nil || len(scores) != 0 {
		t.Errorf("half a JSON file was read as %d scores", len(scores))
	}
	if _, _, err := gscorefmt.ReadRaw(filepath.Join(t.TempDir(), "gone.json")); err == nil {
		t.Error("a file that is not there was read")
	}
}
