//go:build (darwin || linux) && (amd64 || arm64) && !nosing

/*
 * load_unix.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package ort

import "github.com/ebitengine/purego"

func openLibrary(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}

func findSymbol(lib uintptr, name string) (uintptr, error) {
	return purego.Dlsym(lib, name)
}

// modelPath is a file's path the way the library reads one here: bytes,
// ended with a nought. The second answer is what to keep alive meanwhile.
func modelPath(path string) (uintptr, any) {
	b := append([]byte(path), 0)
	return ptr(&b[0]), b
}
