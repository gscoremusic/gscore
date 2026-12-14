/*
 * sibelius.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Sibelius scores (.sib), read into a score.
 *
 * Avid publishes nothing about the format, and the file is scrambled so that
 * it cannot be read by accident. What this reads was found by taking files
 * apart and checking every guess against the pages they print — see
 * container.go for the outside and payload.go for the inside.
 *
 * Each release of Sibelius lays the inside out a little differently, so a
 * reader is for some releases and not others. This one is for the files of
 * Sibelius 3, of Sibelius 7.5 and 8, and of Sibelius 8.6 to 2022.5. A file
 * from any other release is opened as far as its chunks, and then said to
 * be one this cannot read yet — which is the truth, and better than a page
 * of notes in the wrong places.
 *
 * Nothing that is read is refused. What the file has that is not read is
 * counted and said.
 */

package sibelius

import (
	"bytes"
	"fmt"
	"io"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
)

func init() {
	format.RegisterImporter(importer{})
}

type importer struct{}

func (importer) Name() string { return "Sibelius" }

func (importer) Extensions() []string { return []string{".sib"} }

func (importer) Import(r io.Reader) (*model.Score, error) { return Import(r) }

// Partial is returned beside a score some of which was not read.
type Partial struct {
	Notes []string
}

func (p *Partial) Error() string {
	if len(p.Notes) == 1 {
		return "sibelius: " + p.Notes[0]
	}
	return fmt.Sprintf("sibelius: %d things in the file were not read", len(p.Notes))
}

func (p *Partial) Partial()          {}
func (p *Partial) Details() []string { return p.Notes }

// The format versions this reads: the high half of the version word.
const (
	sibelius75 = 0x3d // Sibelius 7.5 and 8: the notes are written shorter
	firstRead  = 0x3f // Sibelius 8.6
	lastRead   = 0x40 // Sibelius 2022.5
	sibelius3  = 0x0a // read by payload3.go
)

// reads says a format version is one whose layout is known. Each was
// worked out from files of that release and checked against what they
// print; a release between two that are read is not read for being
// between them — 8.1 to 8.5 has not been seen, and is not guessed at.
func reads(hi uint32) bool {
	return hi == sibelius3 || hi == sibelius75 || hi >= firstRead && hi <= lastRead
}

// release names the Sibelius that writes a format version, as near as it
// is known.
func release(v uint32) string {
	switch hi := v >> 16; {
	case hi >= 0x44:
		return "Sibelius 2024 or later"
	case hi == 0x43:
		return "Sibelius 2023.5 to 2023.8"
	case hi == 0x42:
		return "Sibelius 2022.12 to 2023.3"
	case hi == 0x41:
		return "Sibelius 2022.7 to 2022.11"
	case hi == 0x40:
		return "Sibelius 2020.3 to 2022.5"
	case hi == 0x3f:
		return "Sibelius 8.6 to 2020.1"
	case hi == 0x3e:
		return "Sibelius 8.1 to 8.5"
	case hi == 0x3d:
		return "Sibelius 7.5 or 8"
	case hi >= 0x39:
		return "Sibelius 7"
	case hi >= 0x36:
		return "Sibelius 6"
	case hi >= 0x2d:
		return "Sibelius 5"
	case hi >= 0x1b:
		return "Sibelius 4"
	case hi >= 0x0a:
		return "Sibelius 3"
	case hi >= 0x08:
		return "Sibelius 2"
	}
	return "Sibelius 1"
}

// Import reads a Sibelius file into a score.
func Import(r io.Reader) (*model.Score, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("sibelius: %w", err)
	}
	if !bytes.HasPrefix(b, magic) {
		return nil, fmt.Errorf("sibelius: this is not a Sibelius file")
	}
	c, err := scoreChunk(b)
	if err != nil {
		return nil, fmt.Errorf("sibelius: %w", err)
	}
	hi := c.version >> 16
	if !reads(hi) {
		return nil, fmt.Errorf("sibelius: this file was saved by %s, whose layout gscore cannot read yet. "+
			"Files from Sibelius 3, from Sibelius 7.5 and 8, and from Sibelius 8.6 to 2022.5, are read; from Sibelius, "+
			"File ▸ Export ▸ MusicXML opens in gscore whatever the version", release(c.version))
	}
	var d *document
	if hi == sibelius3 {
		d, err = parse3(c.payload)
	} else {
		d, err = parse(c.payload, c.version)
	}
	if err != nil {
		return nil, fmt.Errorf("sibelius: %w", err)
	}
	bd := &builder{doc: d, missed: map[string]int{}}
	s := bd.build()
	if notes := bd.report(); len(notes) > 0 {
		return s, &Partial{Notes: notes}
	}
	return s, nil
}
