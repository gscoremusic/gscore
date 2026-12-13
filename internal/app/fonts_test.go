/*
 * fonts_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/render/pdf"
	"github.com/stricaud/gscore/internal/render/svg"
)

func TestTheFontsAreChosenAndKept(t *testing.T) {
	h := newHarness(t)
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	d := h.post("/api/fonts?music=petaluma&chords=petaluma%20script")
	if d["music"] != "Petaluma" || d["chords"] != "Petaluma Script" {
		t.Fatalf("got %v", d)
	}
	// Saved with the score.
	var buf bytes.Buffer
	h.app.mu.RLock()
	err := gscore.Write(&buf, h.app.score, nil)
	h.app.mu.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
	back, _, err := gscore.Read(bytes.NewReader(buf.Bytes()))
	if err != nil || back.MusicFont != "Petaluma" || back.ChordFont != "Petaluma Script" {
		t.Fatalf("read back %q %q (%v)", back.MusicFont, back.ChordFont, err)
	}
	// Bravura is the default, and is not written down.
	if d := h.post("/api/fonts?music=Bravura"); d["music"] != "" {
		t.Errorf("Bravura was kept as %v", d["music"])
	}
	if msg := h.postFails("/api/fonts?music=Comic%20Sans"); !strings.Contains(msg, "Comic") {
		t.Errorf("an unknown font: %q", msg)
	}
	// Undone like anything else.
	h.post("/api/undo")
	h.app.mu.RLock()
	again := h.app.score.MusicFont
	h.app.mu.RUnlock()
	if again != "Petaluma" {
		t.Errorf("after undo the music font is %q", again)
	}
}

func TestALeadSheetIsSetByHand(t *testing.T) {
	h := newHarness(t)
	h.post("/api/newfrom?id=builtin:lead-sheet")
	h.app.mu.RLock()
	defer h.app.mu.RUnlock()
	if h.app.score.MusicFont != "Petaluma" || h.app.score.ChordFont != "Petaluma Script" {
		t.Errorf("the lead sheet is in %q and %q", h.app.score.MusicFont, h.app.score.ChordFont)
	}
}

// A picture and a PDF of a score in Petaluma are in Petaluma.
func TestPetalumaIsWhatIsDrawnAndPrinted(t *testing.T) {
	h := newHarness(t)
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	h.post("/api/fonts?music=Petaluma")
	if got := h.get("/score.svg"); !strings.Contains(got, `font-family:"Petaluma"`) {
		t.Errorf("the picture does not name Petaluma")
	}
	h.app.mu.RLock()
	lay := engrave.Engrave(h.app.score, engrave.DefaultOptions())
	h.app.mu.RUnlock()
	var svgOut bytes.Buffer
	if err := svg.Render(&svgOut, lay, svg.Options{StaffSpace: 8, EmbedFont: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(svgOut.String(), `@font-face{font-family:"Petaluma"`) {
		t.Errorf("the SVG file does not carry Petaluma")
	}
	var out bytes.Buffer
	if err := pdf.Render(&out, lay, pdf.Options{StaffSpace: 6}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out.Bytes(), []byte("Petaluma")) {
		t.Errorf("the PDF does not carry Petaluma")
	}
	if bytes.Contains(out.Bytes(), []byte("/BaseFont /Bravura")) {
		t.Errorf("the PDF carries Bravura as well")
	}
	if got := h.get("/petaluma.otf"); len(got) < 1000 {
		t.Errorf("the page cannot load Petaluma: %d bytes", len(got))
	}
}
