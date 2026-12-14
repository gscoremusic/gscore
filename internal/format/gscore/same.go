/*
 * same.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package gscore

import (
	"bytes"
	"encoding/json"

	"github.com/stricaud/gscore/internal/model"
)

// SameMusic says two scores would be written into a file the same, where
// the cursor was left and how the score was being looked at aside.
//
// What is in them, then, and not where somebody was looking: a score with
// its cursor moved along an empty bar holds exactly what it held before.
// Compared as the file would hold them rather than field by field, so that
// what the file does not keep — the accidentals worked out for drawing, a
// layout cached on a part — cannot make two of the same music differ.
func SameMusic(a, b *model.Score) bool {
	if a == nil || b == nil {
		return a == b
	}
	ja, err := json.Marshal(encodeScore(musicOf(a)))
	if err != nil {
		return false
	}
	jb, err := json.Marshal(encodeScore(musicOf(b)))
	if err != nil {
		return false
	}
	return bytes.Equal(ja, jb)
}

// musicOf is the score without where it was being looked at. A copy of
// the top only: encodeScore reads and does not write.
func musicOf(s *model.Score) *model.Score {
	c := *s
	c.Cursor = nil
	c.View = nil
	return &c
}
