/*
 * font.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package smufl

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"

	"github.com/stricaud/gscore/internal/sfnt"
)

// Music fonts.
//
// A score is drawn in Bravura unless it asks for another. Petaluma is the
// other one gscore carries: Steinberg's handwritten face, made to look like
// a jazz chart copied out by hand, and the one a lead sheet is usually set in.
// Both follow SMuFL, so a glyph has the same name and codepoint in each and
// only its shape and its size differ — and the size is what the engraver
// cannot guess: Petaluma's noteheads are an eighth wider than Bravura's and
// its sharp two thirds wider, and spaced by Bravura's numbers its sharps ran
// into their notes.
//
// So a font is everything about it the engraver measures with, not only the
// file a renderer draws from: its advance widths, read from the font, and
// the boxes of its glyphs, from the metadata its maker publishes.
//
// Petaluma Script is the handwritten text face that goes with it, for chord
// symbols and the like.

//go:embed data/Petaluma.otf
var petalumaOTF []byte

//go:embed data/petaluma-bboxes.json
var petalumaBoxesJSON []byte

//go:embed data/PetalumaScript.otf
var petalumaScriptOTF []byte

// Font is one music font: what it is called, its file, and its measurements.
type Font struct {
	// Name is what a score names it by, and Family what it is registered
	// under where it is drawn.
	Name, Family string
	// About says what it looks like, for whoever is choosing.
	About string

	data     []byte
	boxJSON  []byte
	widths   map[string]float64 // read once each, out of the font
	widthsMu sync.Mutex
	parsed   *sfnt.Font
	parseOne sync.Once
	boxes    map[string]Box
	boxOne   sync.Once
}

var (
	bravuraFont = &Font{
		Name: "Bravura", Family: FontFamily, About: "engraved, the classical look",
		data: bravuraOTF, boxJSON: bravuraBoxesJSON,
	}
	petalumaFont = &Font{
		Name: "Petaluma", Family: "Petaluma", About: "handwritten, the jazz look",
		data: petalumaOTF, boxJSON: petalumaBoxesJSON,
	}
	musicFonts = []*Font{bravuraFont, petalumaFont}
)

// Default is the font a score is drawn in when it names none: Bravura.
func Default() *Font { return bravuraFont }

// FontNamed is the music font of that name, and Bravura for no name or a
// name gscore does not carry: a score asking for a font this build lacks is
// still drawn.
func FontNamed(name string) *Font {
	for _, f := range musicFonts {
		if strings.EqualFold(f.Name, strings.TrimSpace(name)) {
			return f
		}
	}
	return bravuraFont
}

// MusicFonts lists the fonts a score can be drawn in, the default first.
func MusicFonts() []*Font { return append([]*Font(nil), musicFonts...) }

// IsDefault says this is the font a score with no font of its own is in.
func (f *Font) IsDefault() bool { return f == nil || f == bravuraFont }

// Data is the font file, for a renderer that carries the font with it.
func (f *Font) Data() []byte {
	if f == nil {
		return bravuraOTF
	}
	return f.data
}

// Advance is how wide a glyph is, in staff spaces. Bravura's most used
// widths are in a table; anything else is read out of the font, and a glyph
// the font does not have is a space wide.
func (f *Font) Advance(name string) float64 {
	if name == "" {
		return 0 // nothing drawn, such as a staff with no clef
	}
	if f.IsDefault() {
		return Advance(name)
	}
	if w, ok := f.measured(name); ok {
		return w
	}
	return 1.0
}

func (f *Font) measured(name string) (float64, bool) {
	r, ok := glyphs[name]
	if !ok {
		return 0, false
	}
	f.widthsMu.Lock()
	defer f.widthsMu.Unlock()
	if w, ok := f.widths[name]; ok {
		return w, true
	}
	f.parseOne.Do(func() {
		if p, err := sfnt.Parse(f.data); err == nil {
			f.parsed = p
		}
	})
	if f.parsed == nil {
		return 0, false
	}
	gid := f.parsed.GlyphIndex(r)
	if gid == 0 {
		return 0, false
	}
	// A SMuFL font's em is four staff spaces, whichever font it is.
	w := float64(f.parsed.Advance(gid)) / float64(f.parsed.UnitsPerEm) * 4
	if f.widths == nil {
		f.widths = map[string]float64{}
	}
	f.widths[name] = w
	return w, true
}

// BBox is the box a glyph's ink fills, from the metadata the font's maker
// publishes.
func (f *Font) BBox(name string) (Box, bool) {
	if f.IsDefault() {
		return BBox(name)
	}
	f.boxOne.Do(func() {
		var meta struct {
			GlyphBBoxes map[string]struct {
				NE [2]float64 `json:"bBoxNE"`
				SW [2]float64 `json:"bBoxSW"`
			} `json:"glyphBBoxes"`
		}
		f.boxes = map[string]Box{}
		if err := json.Unmarshal(f.boxJSON, &meta); err != nil {
			return
		}
		for name, b := range meta.GlyphBBoxes {
			f.boxes[name] = Box{Left: b.SW[0], Right: b.NE[0], Bottom: b.SW[1], Top: b.NE[1]}
		}
	})
	b, ok := f.boxes[name]
	return b, ok
}

// Has says the font draws that glyph. A glyph it lacks is drawn by the
// renderer in whatever the system falls back to, which is never the font.
func (f *Font) Has(name string) bool {
	if f.IsDefault() {
		_, ok := glyphs[name]
		return ok
	}
	_, ok := f.measured(name)
	return ok
}

// Text faces.
//
// The words on a score are set in Times, which the engraver has a table of
// widths for and a PDF carries without embedding. A chord symbol may be set
// in Petaluma Script instead, the hand that goes with Petaluma; and set in
// it, it is measured by it.

// TextFace is a face words can be set in.
type TextFace struct {
	Name, Family string
	About        string
	data         []byte
	parsed       *sfnt.Font
	parseOne     sync.Once
}

var (
	petalumaScript = &TextFace{
		Name: "Petaluma Script", Family: "Petaluma Script", About: "handwritten, to go with Petaluma",
		data: petalumaScriptOTF,
	}
	textFaces = []*TextFace{petalumaScript}
)

// TextFaceNamed is the face of that name, or nil for the score's own text
// face: Times.
func TextFaceNamed(name string) *TextFace {
	for _, f := range textFaces {
		if strings.EqualFold(f.Name, strings.TrimSpace(name)) {
			return f
		}
	}
	return nil
}

// TextFaces lists the faces words can be set in besides the score's own.
func TextFaces() []*TextFace { return append([]*TextFace(nil), textFaces...) }

// Data is the face's file, for a renderer to carry.
func (f *TextFace) Data() []byte { return f.data }

// Width is how wide a run of text is in this face, in ems.
func (f *TextFace) Width(s string) float64 {
	f.parseOne.Do(func() {
		if p, err := sfnt.Parse(f.data); err == nil {
			f.parsed = p
		}
	})
	if f.parsed == nil {
		return 0.5 * float64(len([]rune(s)))
	}
	w := 0.0
	for _, r := range s {
		gid := f.parsed.GlyphIndex(r)
		if gid == 0 {
			w += 0.5
			continue
		}
		w += float64(f.parsed.Advance(gid)) / float64(f.parsed.UnitsPerEm)
	}
	return w
}
