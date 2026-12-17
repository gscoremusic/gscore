/*
 * share.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

/*
 * Sharing a score as a link.
 *
 * File > Share link… asks for /api/share and gets the score back as the text
 * that goes after #s= in an address of the web editor. Whoever opens the
 * address has the score: the page reads it out of its own URL, hands it to
 * /api/open as a .gslink, and it is turned back into a .gscore here. Nothing
 * is uploaded and nothing is kept anywhere: the link is the score.
 *
 * The packing is gscore's own: see internal/format/gscore/link.go, which
 * says why it is the score.json of a .gscore rather than MusicXML (the
 * instruments) and why it is deflated against a dictionary (the length).
 *
 * How long a link may be is gscorefmt.LinkMaxURL, which the page checks
 * before it offers one.
 */

import (
	"net/http"
	"path/filepath"
	"strings"

	gscorefmt "github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/model"
)

// isLinkName is a score that came in by a link: see handleOpen.
func isLinkName(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".gslink")
}

// handleShare answers with the score as the text of a link.
func (a *App) handleShare(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	book := a.book
	if len(book) == 0 {
		book = []*model.Score{a.score}
	}
	locked := a.password != ""
	var packed []byte
	var err error
	if !locked {
		packed, err = gscorefmt.WriteLink(book, a.symbols)
	}
	a.mu.RUnlock()
	if locked {
		http.Error(w, "the score is locked with a password, and a link would hand it to anybody unlocked",
			http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{
		"s":         gscorefmt.LinkText(packed),
		"bytes":     len(packed),
		"movements": len(book),
		// Where to ask for a short link, if anywhere. See web/shortener.
		"shortener": gscorefmt.LinkShortener,
		"short":     gscorefmt.ShortLinkBase,
		"long":      gscorefmt.LinkBase,
		"max":       gscorefmt.LinkMaxURL,
		"longish":   gscorefmt.LinkLongURL,
	})
}

// linkName is what a score that came in by a link is called from then on:
// its title, as a .gscore. "shared.gslink" is not what anybody would call
// it, and it is the name Save offers.
func linkName(s *model.Score) string {
	if t := strings.TrimSpace(s.Identity.Title); t != "" {
		return safeFileName(t) + ".gscore"
	}
	return "shared.gscore"
}

// unpackLink is the .gscore a link carries.
func unpackLink(body []byte) ([]byte, error) {
	return gscorefmt.LinkContainer(body)
}
