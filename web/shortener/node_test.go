/*
 * node_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Package shortener holds the short link service, which is JavaScript: see
// worker.js. This file is here so that its tests, and those of the site's
// share.js that reads the links it makes, run with go test like everything
// else rather than needing a second command nobody remembers.
package shortener

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Node is not a dependency of gscore, so a machine without it skips rather
// than fails. The files are named one by one: see
// internal/app/ui_behaviour_test.go for why not the directory.
func TestTheShortLinksRunInNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed, so the short link tests are skipped")
	}
	var files []string
	for _, pattern := range []string{"*_test.mjs", filepath.Join("..", "site", "*_test.mjs")} {
		found, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	if len(files) < 2 {
		t.Fatalf("expected the worker's tests and share.js's, found %v", files)
	}
	out, err := exec.Command(node, append([]string{"--test"}, files...)...).CombinedOutput()
	if err != nil {
		t.Errorf("the short link tests failed:\n%s", out)
		return
	}
	if !strings.Contains(string(out), "pass ") {
		t.Errorf("no short link tests ran:\n%s", out)
	}
}
