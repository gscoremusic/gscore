/*
 * textfonts.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"errors"
	"net/http"
	"strings"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/smufl"
	"github.com/stricaud/gscore/internal/sysfont"
)

// The fonts words can be set in.
//
// Three families cost nothing: the score's serif, a sans and a mono, which
// every reader of a PDF has. gscore brings a few faces of its own. And any
// font installed on the machine can be chosen — which is the one that has
// to be thought about, because the next machine may not have it.
//
// So a font chosen from the machine is copied into the score at the moment
// words are set in it, and stays there for as long as any are. The score
// then looks the same wherever it is opened, and only the scores that use
// such a font carry the weight of one. The three families and gscore's own
// faces are never copied: everybody who can open the file has them.

// handleTextFonts lists what there is to choose from.
func (a *App) handleTextFonts(w http.ResponseWriter, r *http.Request) {
	type face struct {
		Family string `json:"family"`
		Bold   bool   `json:"bold,omitempty"`
		Italic bool   `json:"italic,omitempty"`
	}
	var shipped []string
	for _, f := range smufl.TextFaces() {
		shipped = append(shipped, f.Family)
	}
	a.mu.RLock()
	carried := []face{}
	for _, f := range a.score.Fonts {
		carried = append(carried, face{f.Family, f.Bold, f.Italic})
	}
	a.mu.RUnlock()
	writeJSON(w, map[string]any{
		"standard": []string{"serif", model.FontSans, model.FontMono},
		"shipped":  shipped,
		"score":    carried,
		"system":   sysfont.Names(),
	})
}

// handleTextFont hands over one font as the file it is, for a page to draw
// words in: the score's copy where it carries one, gscore's own, or the
// machine's.
func (a *App) handleTextFont(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	family := strings.TrimSpace(q.Get("family"))
	bold, italic := q.Get("bold") == "1", q.Get("italic") == "1"
	var data []byte
	a.mu.RLock()
	if f := a.score.FontFor(family, bold, italic); f != nil {
		data = f.Data
	}
	a.mu.RUnlock()
	if data == nil {
		if tf := smufl.TextFaceNamed(family); tf != nil {
			data = tf.Data()
		}
	}
	if data == nil {
		if f, ok := sysfont.Find(family, bold, italic); ok {
			data, _ = sysfont.Load(f)
		}
	}
	if data == nil {
		http.Error(w, "there is no font called "+family, http.StatusNotFound)
		return
	}
	kind := "font/ttf"
	if len(data) >= 4 && string(data[:4]) == "OTTO" {
		kind = "font/otf"
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "max-age=3600")
	w.Write(data)
}

// carryFonts copies into the score the fonts these runs ask for that it
// does not carry yet. bold and italic are what the kind of writing adds to
// every run of it: a tempo marking is bold whatever its runs say.
//
// A font that is not on this machine either is left as a name: the words
// are set in the score's own face until the file is opened somewhere that
// has it, which is better than refusing words for want of their type. A
// font whose licence forbids copying it is refused, and said, because
// setting the words in it here and losing it on the next machine without
// a word would be the worse surprise.
func (a *App) carryFonts(runs []model.Span, bold, italic bool) error {
	for _, r := range runs {
		family := r.Family()
		if model.StandardFont(family) || smufl.TextFaceNamed(family) != nil {
			continue
		}
		b, i := bold || r.Bold, italic || r.Italic
		found, ok := sysfont.Find(family, b, i)
		if !ok {
			continue
		}
		a.mu.RLock()
		have := a.score.HasFont(found.Family, found.Bold, found.Italic)
		a.mu.RUnlock()
		if have {
			continue
		}
		data, err := sysfont.Load(found)
		if err != nil {
			return errors.New(found.Family + " cannot be used: " + err.Error())
		}
		a.lock()
		a.score.Fonts = append(a.score.Fonts, &model.FontFace{
			Family: found.Family, Bold: found.Bold, Italic: found.Italic, Data: data,
		})
		a.mu.Unlock()
	}
	return nil
}

// dropUnusedFonts lets go of the fonts no words are set in any more, so a
// score does not go on carrying a megabyte for a word somebody deleted.
func (a *App) dropUnusedFonts() {
	a.lock()
	defer a.mu.Unlock()
	if len(a.score.Fonts) == 0 {
		return
	}
	used := fontsInUse(a.score)
	kept := a.score.Fonts[:0:0]
	for _, f := range a.score.Fonts {
		if used[strings.ToLower(f.Family)] {
			kept = append(kept, f)
		}
	}
	a.score.Fonts = kept
}

// fontsInUse is the families any words of a score are set in, in lower
// case: the title and the credits, and every text written on a note.
func fontsInUse(s *model.Score) map[string]bool {
	used := map[string]bool{}
	note := func(runs []model.Span) {
		for _, r := range runs {
			if f := r.Family(); !model.StandardFont(f) {
				used[strings.ToLower(f)] = true
			}
		}
	}
	id := s.Identity
	for _, runs := range [][]model.Span{id.TitleRuns, id.SubtitleRuns, id.ComposerRuns,
		id.ArrangerRuns, id.LyricistRuns} {
		note(runs)
	}
	for _, p := range s.Parts {
		for _, m := range p.Measures {
			for _, v := range m.Voices {
				if v == nil {
					continue
				}
				for _, el := range v.Elements {
					if mk := marksOfElement(el); mk != nil {
						for _, t := range mk.Texts {
							note(t.Runs)
						}
					}
				}
			}
		}
	}
	return used
}
