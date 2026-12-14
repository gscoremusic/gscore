/*
 * face.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"strings"
	"sync"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/sfnt"
	"github.com/stricaud/gscore/internal/smufl"
	"github.com/stricaud/gscore/internal/textmetric"
)

// Words in a font of their own.
//
// Nearly every word on a score is in the score's own face, and a few are
// in Helvetica or Courier, which every reader of a PDF has. Those are
// measured from tables and drawn by name. Anything else is a font: a file,
// which has to be read to know how wide its letters are and has to be
// handed to whatever draws the page, because nothing else can be counted
// on to have it.
//
// It comes from one of two places. gscore brings a few faces itself — the
// hand that goes with Petaluma — and a score carries the ones its words
// were set in from the machine they were written on. A name that is in
// neither is a font this score has lost, and its words are set in the
// score's own face rather than left off the page.

// Face is a font words are set in, as the file it is.
type Face struct {
	Family       string
	Bold, Italic bool
	Data         []byte

	font *sfnt.Font
}

// parsed keeps each font file read once, however many times a score is
// laid out: a layout is made on every edit, and reading a font is reading
// a few hundred kilobytes of tables. The files are never written to, so
// the first byte of one is as good a name for it as any.
var parsed sync.Map // *byte → *sfnt.Font, or nil where it would not read

func parse(data []byte) *sfnt.Font {
	if len(data) == 0 {
		return nil
	}
	if f, ok := parsed.Load(&data[0]); ok {
		font, _ := f.(*sfnt.Font)
		return font
	}
	font, err := sfnt.Parse(data)
	if err != nil {
		font = nil
	}
	parsed.Store(&data[0], font)
	return font
}

// Width is how wide a run of text is in this face, in ems.
func (f *Face) Width(s string) float64 {
	if f == nil || f.font == nil {
		return 0.5 * float64(len([]rune(s)))
	}
	w := 0.0
	for _, r := range s {
		gid := f.font.GlyphIndex(r)
		if gid == 0 {
			w += 0.5
			continue
		}
		// Advance is in thousandths of an em whatever grid the font is on.
		w += float64(f.font.Advance(gid)) / 1000
	}
	return w
}

// Font is the face read, for a renderer that embeds it.
func (f *Face) Font() *sfnt.Font { return f.font }

// faceOf finds the font a family names for a score: one gscore brings, or
// one the score carries. Nil is one of the standard families, or a font
// that is nowhere to be had.
func faceOf(s *model.Score, family string, bold, italic bool) *Face {
	if model.StandardFont(family) {
		return nil
	}
	if tf := smufl.TextFaceNamed(family); tf != nil {
		if font := parse(tf.Data()); font != nil {
			return &Face{Family: tf.Family, Data: tf.Data(), font: font}
		}
		return nil
	}
	if s == nil {
		return nil
	}
	ff := s.FontFor(family, bold, italic)
	if ff == nil {
		return nil
	}
	font := parse(ff.Data)
	if font == nil {
		return nil
	}
	return &Face{Family: ff.Family, Bold: ff.Bold, Italic: ff.Italic, Data: ff.Data, font: font}
}

// face is faceOf for the score being engraved, remembering each font the
// page uses so that whatever draws the page can carry it.
func (e *engraver) face(family string, bold, italic bool) *Face {
	f := faceOf(e.score, family, bold, italic)
	if f == nil {
		return nil
	}
	for _, have := range e.lay.Faces {
		if have.Family == f.Family && have.Bold == f.Bold && have.Italic == f.Italic {
			return have
		}
	}
	e.lay.Faces = append(e.lay.Faces, f)
	return f
}

// family is the name a run's words are drawn under: the standard family
// or the font asked for, or nothing — the score's own face — where that
// font is not to be had.
func (e *engraver) family(name string, bold, italic bool) string {
	if model.StandardFont(name) {
		return name
	}
	if f := e.face(name, bold, italic); f != nil {
		return f.Family
	}
	return ""
}

// textWidth is how wide words are in the face they will be drawn in.
func (e *engraver) textWidth(s string, size float64, bold, italic bool, family string) float64 {
	if !model.StandardFont(family) {
		if f := e.face(family, bold, italic); f != nil {
			return f.Width(s) * size
		}
		family = ""
	}
	return textmetric.Width(s, size, textmetric.Style{Bold: bold, Italic: italic, Family: family})
}

// Face is the font on this page nearest to what a piece of text asks for:
// the family's bold where the text is bold and the family has one.
func (l *Layout) Face(family string, bold, italic bool) *Face {
	var best *Face
	score := -1
	for _, f := range l.Faces {
		if !strings.EqualFold(f.Family, family) {
			continue
		}
		n := 0
		if f.Italic == italic {
			n += 2
		}
		if f.Bold == bold {
			n++
		}
		if n > score {
			best, score = f, n
		}
	}
	return best
}
