//go:build !((darwin || linux || windows) && (amd64 || arm64)) || nosing

/*
 * ort_other.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package ort

import "errors"

// Where the library cannot be opened there is no singing, and everything
// that asks is told so: the browser, above all, and a gscore built with the
// nosing tag.
//
// The tag is for the static Linux build. Opening a library takes the
// system's loader, so a gscore that can sing is linked against the C
// library, and does not start on a distribution built on another one —
// Alpine, on musl. Built with nosing, none of that is linked: the program
// is one static file that runs on any Linux, and does not sing. See
// linux-static in the Makefile.

var errNone = errors.New("ort: ONNX Runtime cannot be used in this build of gscore")

// Runtime is the library, which this build never has.
type Runtime struct{}

// Session is a model, which this build never loads.
type Session struct{}

// Available reports that this build can open the library at all.
func Available() bool { return false }

// Load always fails here.
func Load(string) (*Runtime, error) { return nil, errNone }

func (r *Runtime) Version() string                          { return "" }
func (r *Runtime) NewSession(string, int) (*Session, error) { return nil, errNone }
func (s *Session) Inputs() []string                         { return nil }
func (s *Session) Outputs() []string                        { return nil }
func (s *Session) Takes(string) bool                        { return false }
func (s *Session) Rank(string) int                          { return -1 }
func (s *Session) Close()                                   {}
func (s *Session) Run(map[string]*Tensor) (map[string]*Tensor, error) {
	return nil, errNone
}
