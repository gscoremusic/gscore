/*
 * fonts.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Score ▸ Fonts: what the music is drawn in and what the chord symbols are
 * set in. See smufl/font.go for the fonts, and model.Score.MusicFont for why
 * the choice belongs to the score.
 */

package app

import (
	"net/http"
	"strings"

	"github.com/stricaud/gscore/internal/smufl"
)

// handleFonts sets the score's music font and chord face. Each is a name
// the program carries, or empty for the default; a parameter left out is
// left as it was.
func (a *App) handleFonts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	music, setMusic := q.Get("music"), q.Has("music")
	chords, setChords := q.Get("chords"), q.Has("chords")
	if setMusic && music != "" {
		f := smufl.FontNamed(music)
		if !strings.EqualFold(f.Name, music) {
			http.Error(w, "there is no music font called "+music, http.StatusBadRequest)
			return
		}
		// Bravura is the default, and the default is not written down.
		music = f.Name
		if f.IsDefault() {
			music = ""
		}
	}
	if setChords && chords != "" {
		f := smufl.TextFaceNamed(chords)
		if f == nil {
			http.Error(w, "there is no face called "+chords, http.StatusBadRequest)
			return
		}
		chords = f.Name
	}

	a.lock()
	defer a.mu.Unlock()
	if setMusic {
		a.score.MusicFont = music
	}
	if setChords {
		a.score.ChordFont = chords
	}
	writeJSON(w, map[string]string{"music": a.score.MusicFont, "chords": a.score.ChordFont})
}
