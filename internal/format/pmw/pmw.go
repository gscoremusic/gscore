/*
 * pmw.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Package pmw reads and writes Philip's Music Writer files.
//
// PMW is a typesetter driven by plain text, in the way LilyPond and ABC are:
// a header of directives saying what the piece is and how it is laid out,
// then each stave's music in turn, written as letters for notes with the
// case of the letter saying how long they are. It has been in use since
// 1987, and it is where a good deal of choral and early music was set by
// the people who set it themselves.
//
// What is read is the music: the notes, rests and chords and their lengths,
// the ties, slurs, beams and tuplets, the clefs, keys and meters, the bar
// lines, repeats and first and second time bars, the words sung under the
// notes, and the marks and text written over and under them. What is not
// read is how PMW was told to lay it out — the margins, the spacing, the
// drawings and the hand-made positions — and anything the file holds that
// gscore has nowhere to put is said in the import log, not refused.
//
// The format is PMW's own manual, the specification that comes with it.
// PMW's reader is not where this comes from, and nothing of it is here.
package pmw

import (
	"fmt"
	"io"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/symbol"
)

func init() {
	format.RegisterImporter(importer{})
	format.RegisterExporter(exporter{})
}

type importer struct{}

func (importer) Name() string         { return "Philip's Music Writer" }
func (importer) Extensions() []string { return []string{".pmw"} }

func (importer) Import(r io.Reader) (*model.Score, error) { return Import(r) }

// ReadSymbols is the drawings the file defines, as symbols: the ones its
// staves use, worked out as they are used, and the others besides.
func (importer) ReadSymbols(r io.Reader) (*symbol.Registry, error) {
	_, reg, err := read(r)
	if _, partial := err.(*Partial); partial {
		err = nil
	}
	return reg, err
}

// Partial is a score read with things in the file left out, and which.
type Partial struct {
	Notes []string
}

func (p *Partial) Error() string {
	if len(p.Notes) == 1 {
		return "pmw: " + p.Notes[0]
	}
	return fmt.Sprintf("pmw: %d things in the file were not read", len(p.Notes))
}

func (p *Partial) Partial()          {}
func (p *Partial) Details() []string { return p.Notes }

// Import reads a PMW file.
func Import(r io.Reader) (*model.Score, error) {
	s, _, err := read(r)
	return s, err
}

// read reads a PMW file into its score and the symbols its drawings make.
func read(r io.Reader) (*model.Score, *symbol.Registry, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, fmt.Errorf("pmw: %w", err)
	}
	log := newLog()
	text := preprocess(string(data), log)
	rd := newReader(text, log)
	rd.parse()
	s := rd.build()
	rd.listDrawings()
	if notes := log.lines(); len(notes) > 0 {
		return s, rd.symbols, &Partial{Notes: notes}
	}
	return s, rd.symbols, nil
}

// notes is what was not read, each thing once with how often it came up:
// a file with three hundred hairpins nudged by hand wants one line about
// it, not three hundred.
type notes struct {
	count map[string]int
	order []string
}

func newLog() *notes { return &notes{count: map[string]int{}} }

func (n *notes) add(format string, args ...any) {
	s := fmt.Sprintf(format, args...)
	if n.count[s] == 0 {
		n.order = append(n.order, s)
	}
	n.count[s]++
}

func (n *notes) lines() []string {
	out := make([]string, 0, len(n.order))
	for _, s := range n.order {
		if c := n.count[s]; c > 1 {
			s = fmt.Sprintf("%s (%d times)", s, c)
		}
		out = append(out, s)
	}
	return out
}
