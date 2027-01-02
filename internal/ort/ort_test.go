/*
 * ort_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package ort

import (
	"os"
	"strings"
	"testing"
)

func TestATensorThatDoesNotFillItsShapeIsRefused(t *testing.T) {
	if err := Floats([]float32{1, 2, 3}).check("f0"); err != nil {
		t.Errorf("one row of three: %v", err)
	}
	if err := Int(5).check("steps"); err != nil {
		t.Errorf("a single number: %v", err)
	}
	err := Bools([]bool{true, false, true}, 1, 2, 2).check("retake")
	if err == nil || !strings.Contains(err.Error(), "retake holds 3 numbers") {
		t.Errorf("three numbers in a shape of four: %v", err)
	}
	if err := (&Tensor{Shape: []int64{1, 0}}).check("empty"); err == nil {
		t.Error("an empty tensor was let through")
	}
}

func TestALibraryThatIsNotThereIsAnErrorAndNotACrash(t *testing.T) {
	if _, err := Load("/nowhere/libonnxruntime.dylib"); err == nil {
		t.Error("a library that is not there was opened")
	}
}

// With the library and a model at hand — GSCORE_ORT_LIB and
// GSCORE_ORT_MODEL, the second being any DiffSinger vocoder — the real
// thing is run: a second of silence's worth of spectrogram in, sound out.
func TestTheLibraryRunsAModel(t *testing.T) {
	lib, model := os.Getenv("GSCORE_ORT_LIB"), os.Getenv("GSCORE_ORT_MODEL")
	if lib == "" || model == "" {
		t.Skip("GSCORE_ORT_LIB and GSCORE_ORT_MODEL are not set")
	}
	r, err := Load(lib)
	if err != nil {
		t.Fatal(err)
	}
	if r.Version() == "" {
		t.Error("the library did not say its version")
	}
	s, err := r.NewSession(model, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !s.Takes("mel") || !s.Takes("f0") || len(s.Outputs()) != 1 {
		t.Fatalf("the model takes %v and gives %v", s.Inputs(), s.Outputs())
	}
	if s.Rank("mel") != 3 || s.Rank("f0") != 2 || s.Rank("nothing") != -1 {
		t.Errorf("mel has %d dimensions and f0 %d", s.Rank("mel"), s.Rank("f0"))
	}
	const frames = 86
	f0 := make([]float32, frames)
	for i := range f0 {
		f0[i] = 220
	}
	if _, err := s.Run(map[string]*Tensor{"f0": Floats(f0)}); err == nil ||
		!strings.Contains(err.Error(), `wants "mel"`) {
		t.Errorf("a run with an input missing: %v", err)
	}
	out, err := s.Run(map[string]*Tensor{
		"mel": Floats(make([]float32, frames*128), 1, frames, 128),
		"f0":  Floats(f0),
	})
	if err != nil {
		t.Fatal(err)
	}
	wave := out[s.Outputs()[0]]
	if wave == nil || len(wave.F) != frames*512 || len(wave.Shape) != 2 {
		t.Fatalf("the sound came back as %+v", wave)
	}
	// A model that cannot be read says so in words.
	if _, err := r.NewSession(lib, 0); err == nil {
		t.Error("the library itself was loaded as a model")
	}
}
