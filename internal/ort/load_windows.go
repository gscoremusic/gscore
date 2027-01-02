//go:build windows && (amd64 || arm64) && !nosing

/*
 * load_windows.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package ort

import "syscall"

func openLibrary(path string) (uintptr, error) {
	h, err := syscall.LoadLibrary(path)
	return uintptr(h), err
}

func findSymbol(lib uintptr, name string) (uintptr, error) {
	return syscall.GetProcAddress(syscall.Handle(lib), name)
}

// modelPath is a file's path the way the library reads one here: sixteen
// bits to a character. The second answer is what to keep alive meanwhile.
func modelPath(path string) (uintptr, any) {
	w, err := syscall.UTF16FromString(path)
	if err != nil {
		w = []uint16{0}
	}
	return ptr(&w[0]), w
}
