/*
 * chordsound.go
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

// handleChordSound reads or changes whether the chord symbols are played,
// on what and how loud. See model.ChordSound and chordplay.go.
//
//	play=1|0      heard or not
//	program=N     the General MIDI instrument, 0 to 127
//	level=F       how loud against the written music, 0.1 to 1.5
func (a *App) handleChordSound(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.mu.RLock()
		cs := a.score.ChordSound
		a.mu.RUnlock()
		writeJSON(w, chordSoundAnswer(cs))
		return
	case http.MethodPost:
	default:
		http.Error(w, "GET or POST required", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	a.lock()
	defer a.mu.Unlock()
	cs := a.score.ChordSound

	if v := q.Get("play"); v != "" {
		cs.Play = v == "1"
	}
	if v := q.Get("program"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 127 {
			http.Error(w, "program is a General MIDI instrument, 0 to 127",
				http.StatusBadRequest)
			return
		}
		cs.Program = model.Instrument(n)
	}
	if v := q.Get("level"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < 0.1 || f > 1.5 {
			http.Error(w, "level is how loud against the music, 0.1 to 1.5",
				http.StatusBadRequest)
			return
		}
		cs.Level = f
	}

	a.score.ChordSound = cs
	writeJSON(w, chordSoundAnswer(cs))
}

func chordSoundAnswer(cs model.ChordSound) map[string]any {
	return map[string]any{
		"play":    cs.Play,
		"program": int(cs.Program),
		"level":   cs.Loudness(),
	}
}
