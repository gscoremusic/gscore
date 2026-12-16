/*
 * drumentry.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"net/http"
	"strconv"

	"github.com/stricaud/gscore/internal/model"
)

// Writing drums: which instrument a key names, and changing the instrument
// of a drum already written.
//
// A drum staff's notehead is the instrument's — an x for a cymbal, a circle
// for the open hi-hat, a triangle for the cowbell — so it is not chosen on
// its own. Choosing the instrument chooses it: a pad writes a drum, Shift
// with a pad's letter adds one to the beat, and + and − step a drum written
// through the others that share its line.

// drumByKey is the instrument a General MIDI key names: the standard kit's,
// or the large kit's hand percussion, which the pads offer too. Looked up in
// the standard kit alone, a tambourine pad was refused with "no drum has
// that key".
func drumByKey(key int) (model.PercussionNote, bool) {
	if pn, ok := model.PercussionByKey(key); ok {
		return pn, true
	}
	return model.DrumKitByID("large").ByKey(key)
}

// handleDrumCycle changes the drums picked up to the next instrument on the
// same line, or the one before: the closed hi-hat to the open one, the snare
// to the side stick, the ride to its bell. Each takes the notehead its new
// instrument is written with. A drum alone on its line stays as it is.
func (a *App) handleDrumCycle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	delta := 1
	if d, err := strconv.Atoi(q.Get("delta")); err == nil && d < 0 {
		delta = -1
	}
	notes, err := a.notesOf(q)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	a.lock()
	defer a.mu.Unlock()
	changed, name := 0, ""
	for _, n := range notes {
		if n.Percussion == 0 || n.part == nil || !n.part.Clef.IsPercussion() {
			continue
		}
		was, ok := drumByKey(n.Percussion)
		if !ok {
			continue
		}
		next, ok := model.NextPercussion(was.Step, was.Key, delta)
		if !ok || next.Key == was.Key {
			continue
		}
		n.Percussion, n.Head = next.Key, next.Head
		n.Pitch = pitchForStep(model.Percussion, next.Step)
		changed++
		name = next.Name
	}
	if changed == 0 {
		http.Error(w, "no other drum shares that line", http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{"changed": changed, "name": name})
}
