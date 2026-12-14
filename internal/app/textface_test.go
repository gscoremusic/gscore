/*
 * textface_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"encoding/xml"
	"net/url"
	"strings"
	"testing"
)

/*
 * Words in a face, a colour and a size of their own.
 *
 * A text written in red was printed in black. Nothing between the window
 * and the page had lost the colour — it had never been sent, because the
 * window only coloured words that were picked out first and said so where
 * nobody could see. That half is the editor's and is tested there. This is
 * the other half: that what the window sends is what is drawn, for each of
 * the things it can now send.
 */

func writeText(h *harness, words, runs string) {
	h.t.Helper()
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=quarter&kind=note")
	q := url.Values{"part": {"0"}, "measure": {"0"}, "at": {"1"}, "style": {"plain"},
		"text": {words}, "runs": {runs}}
	h.post("/api/text?" + q.Encode())
}

func TestWordsAreDrawnInTheFaceColourAndSizeTheyWereGiven(t *testing.T) {
	h := newHarness(t)
	writeText(h, "molto dolce mono BIG", `[{"text":"molto "},`+
		`{"text":"dolce ","colour":"#ff0000","font":"sans","bold":true},`+
		`{"text":"mono ","font":"mono"},{"text":"BIG","size":1.6}]`)
	svg := h.get("/score.svg")
	for what, want := range map[string]string{
		"the red":                  `fill:#ff0000;`,
		"the sans":                 `font-family:Helvetica,Arial,'Liberation Sans',sans-serif;`,
		"the mono":                 `font-family:'Courier New',Courier,'Liberation Mono',monospace;`,
		"the space between pieces": `>molto </tspan>`,
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("%s is not in the picture: no %q", what, want)
		}
	}
	// A family of two words is quoted, inside an attribute that is quoted
	// already. Quoted the same way, the attribute ended at the family's
	// name and the picture was not XML any more.
	if err := xml.Unmarshal([]byte(svg), new(struct{})); err != nil {
		t.Errorf("the picture is not well-formed: %v", err)
	}
	pdf := h.get("/api/pdf")
	for _, face := range []string{"/Helvetica-Bold", "/Courier"} {
		if !strings.Contains(pdf, face) {
			t.Errorf("the PDF does not name %s", face)
		}
	}
}

func TestOneRunInAFaceIsStillInIt(t *testing.T) {
	// The whole of a text in one style is drawn as one piece and not as
	// runs, which is a different path through the engraver.
	h := newHarness(t)
	writeText(h, "all sans", `[{"text":"all sans","font":"sans","colour":"#008800"}]`)
	svg := h.get("/score.svg")
	if !strings.Contains(svg, `fill:#008800;font-family:Helvetica,Arial,'Liberation Sans',sans-serif;">all sans</text>`) {
		t.Error("words all in one face and colour were not drawn in them")
	}
}

func TestAFaceNobodyHasIsTheScoresOwn(t *testing.T) {
	h := newHarness(t)
	writeText(h, "odd", `[{"text":"odd","font":"Comic Sans MS","colour":"#123456"}]`)
	svg := h.get("/score.svg")
	if strings.Contains(svg, "Comic") {
		t.Error("a face that is not one of the families was written into the picture")
	}
	if !strings.Contains(svg, `fill:#123456;">odd</text>`) {
		t.Error("the words lost their colour with their face")
	}
}

func TestTheTitleTakesAFace(t *testing.T) {
	h := newHarness(t)
	q := url.Values{"title": {"Titre"}, "titleRuns": {`[{"text":"Titre","font":"mono","colour":"#aa00aa"}]`}}
	h.post("/api/header?" + q.Encode())
	if svg := h.get("/score.svg"); !strings.Contains(svg, `monospace;">Titre</text>`) {
		t.Error("a title set in the mono face was not drawn in it")
	}
}
