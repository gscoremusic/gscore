/*
 * fallback.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pdf

import (
	"sync"

	"github.com/stricaud/gscore/internal/pdf"
	"github.com/stricaud/gscore/internal/sfnt"
	"github.com/stricaud/gscore/internal/sysfont"
)

// Characters the text face has not got.
//
// A word in a script the standard faces do not cover — a Japanese title, a
// Russian verse, the little tie that joins two syllables sung on one note —
// is looked for in the fonts installed on the machine, and drawn from the
// first that has it. The page carries only the outlines of the characters it
// uses (see pdf.Doc.Outlined), not the font, which for ideographs is several
// megabytes.
//
// Serif faces are asked first, to sit beside the Times the words are set in.

// fallbackFamilies are the families asked, in order, before every other one
// installed.
var fallbackFamilies = []string{
	"Hiragino Mincho ProN", "Hiragino Mincho Pro",
	"Noto Serif CJK JP", "Noto Serif JP", "Source Han Serif",
	"Yu Mincho", "MS Mincho",
	"Hiragino Kaku Gothic ProN", "Hiragino Sans",
	"Noto Sans CJK JP", "Noto Sans JP", "Source Han Sans",
	"Times New Roman", "DejaVu Serif", "Noto Serif", "Liberation Serif",
	"Apple Symbols", "Arial Unicode MS", "DejaVu Sans", "Noto Sans", "Segoe UI Symbol",
}

// A fallback font, found and read once for the whole program.
type fallbackFont struct {
	family string
	f      *sfnt.Font
}

var fallback struct {
	sync.Mutex
	loaded map[string]*sfnt.Font // nil where the family could not be read
	byRune map[rune]*fallbackFont
	all    []string // every family to ask, in order; nil until first needed
}

// loadFallback reads a family's upright face, once.
func loadFallback(family string) *sfnt.Font {
	if f, ok := fallback.loaded[family]; ok {
		return f
	}
	var font *sfnt.Font
	if face, ok := sysfont.Find(family, false, false); ok {
		if data, err := sysfont.Load(face); err == nil {
			font, _ = sfnt.Parse(data)
		}
	}
	fallback.loaded[family] = font
	return font
}

// fallbackFor is the installed font a character is drawn from, or nil when
// no font on the machine has it.
func fallbackFor(c rune) *fallbackFont {
	fallback.Lock()
	defer fallback.Unlock()
	if fallback.byRune == nil {
		fallback.byRune = map[rune]*fallbackFont{}
		fallback.loaded = map[string]*sfnt.Font{}
	}
	if f, ok := fallback.byRune[c]; ok {
		return f
	}
	if fallback.all == nil {
		seen := map[string]bool{}
		for _, name := range fallbackFamilies {
			fallback.all = append(fallback.all, name)
			seen[name] = true
		}
		for _, name := range sysfont.Names() {
			if !seen[name] {
				fallback.all = append(fallback.all, name)
			}
		}
	}
	var found *fallbackFont
	for _, family := range fallback.all {
		if f := loadFallback(family); f != nil && f.GlyphIndex(c) != 0 {
			found = &fallbackFont{family: family, f: f}
			break
		}
	}
	fallback.byRune[c] = found
	return found
}

// fallbackFont is the font in this document a character the text face has
// not got is drawn in, or nil.
func (r *renderer) fallbackFont(c rune) *pdf.Font {
	ff := fallbackFor(c)
	if ff == nil {
		return nil
	}
	return r.doc.Outlined(ff.family, ff.f)
}
