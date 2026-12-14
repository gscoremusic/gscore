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
	"encoding/json"
	"encoding/xml"
	"net/url"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/sysfont"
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
	writeText(h, "odd", `[{"text":"odd","font":"A Font Left Behind","colour":"#123456"}]`)
	svg := h.get("/score.svg")
	if strings.Contains(svg, "Left Behind") {
		t.Error("a face that is nowhere to be had was written into the picture")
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

// The three families and gscore's own faces are on every machine that can
// open the file, so a score is never made to carry them.
func TestGscoresOwnFacesAreNeverCarried(t *testing.T) {
	h := newHarness(t)
	writeText(h, "sans and script", `[{"text":"sans and ","font":"sans"},{"text":"script","font":"Petaluma Script"}]`)
	if n := len(h.app.score.Fonts); n != 0 {
		t.Errorf("the score carries %d fonts for words in faces gscore has", n)
	}
	if svg := h.get("/score.svg"); !strings.Contains(svg, `font-family:'Petaluma Script',serif;`) {
		t.Error("words in gscore's own script hand are not drawn in it")
	}
	if pdf := h.get("/api/pdf"); !strings.Contains(pdf, "/BaseFont /PetalumaScript") {
		t.Error("the PDF does not carry gscore's own face for the words in it")
	}
	var list struct {
		Standard, Shipped []string
	}
	json.Unmarshal([]byte(h.get("/api/textfonts")), &list)
	if strings.Join(list.Standard, " ") != "serif sans mono" {
		t.Errorf("the three families are listed as %q", list.Standard)
	}
	if !strings.Contains(strings.Join(list.Shipped, "|"), "Petaluma Script") {
		t.Errorf("gscore's own faces are listed as %q", list.Shipped)
	}
}

// A font from the machine is copied into the score when words are set in
// it and let go when the last of them are gone.
func TestAFontFromTheMachineIsCarriedWhileWordsAreInIt(t *testing.T) {
	var family string
	for _, name := range sysfont.Names() {
		if face, ok := sysfont.Find(name, false, false); ok {
			if _, err := sysfont.Load(face); err == nil {
				family = name
				break
			}
		}
	}
	if family == "" {
		t.Skip("this machine has no font installed that a score could carry")
	}
	h := newHarness(t)
	runs, _ := json.Marshal([]map[string]any{{"text": "borrowed", "font": strings.ToUpper(family)}})
	writeText(h, "borrowed", string(runs))
	if n := len(h.app.score.Fonts); n != 1 {
		t.Fatalf("words in %s left the score carrying %d fonts", family, n)
	}
	carried := h.app.score.Fonts[0]
	if carried.Family != family || len(carried.Data) == 0 {
		t.Errorf("it carries %q, %d bytes", carried.Family, len(carried.Data))
	}
	var list struct {
		Score []struct{ Family string }
	}
	json.Unmarshal([]byte(h.get("/api/textfonts")), &list)
	if len(list.Score) != 1 || list.Score[0].Family != family {
		t.Errorf("the list of what the score carries is %+v", list.Score)
	}
	var info struct{ TextFonts []string }
	json.Unmarshal([]byte(h.get("/api/info")), &info)
	if len(info.TextFonts) != 1 || info.TextFonts[0] != family {
		t.Errorf("the page is told the score's fonts are %q", info.TextFonts)
	}
	q := url.Values{"family": {family}}
	if got := h.get("/api/textfont?" + q.Encode()); got != string(carried.Data) {
		t.Errorf("the page is handed %d bytes for the font, and the score carries %d", len(got), len(carried.Data))
	}
	// More words in it: still one copy.
	q = url.Values{"part": {"0"}, "measure": {"0"}, "at": {"1"}, "style": {"plain"},
		"text": {"again"}, "runs": {strings.Replace(string(runs), "borrowed", "again", 1)}}
	h.post("/api/text?" + q.Encode())
	if n := len(h.app.score.Fonts); n != 1 {
		t.Errorf("a second text in the same font made it %d copies", n)
	}
	// Both taken off: nothing is set in it, and it goes.
	for i := 0; i < 2; i++ {
		h.post("/api/text?part=0&measure=0&at=1&style=plain&text=&index=0")
	}
	if n := len(h.app.score.Fonts); n != 0 {
		t.Errorf("with its words gone the score still carries %d fonts", n)
	}
	// And undoing that brings the words back with the font they need.
	h.post("/api/undo")
	if n := len(h.app.score.Fonts); n != 1 {
		t.Errorf("the words came back and %d fonts came with them", n)
	}
}
