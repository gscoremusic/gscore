/*
 * templates_test.go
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
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// templatesIn keeps the templates of a test in a folder of its own.
func templatesIn(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Templates")
	was := templatesDir
	templatesDir = func() string { return dir }
	t.Cleanup(func() { templatesDir = was })
	return dir
}

// Every built-in template makes a score: no instrument in one is a name
// gscore does not know.
func TestEveryBuiltInTemplateMakesAScore(t *testing.T) {
	for _, tp := range builtinTemplates {
		s, err := templateScore(tp)
		if err != nil {
			t.Errorf("%s: %v", tp.ID, err)
			continue
		}
		if len(s.Parts) == 0 {
			t.Errorf("%s has no staves", tp.ID)
		}
		if tp.Category != "" {
			found := false
			for _, c := range templateCategories {
				found = found || c == tp.Category
			}
			if !found {
				t.Errorf("%s is listed under %q, which is not shown", tp.ID, tp.Category)
			}
		}
	}
}

func TestAStringQuartetIsLaidOutAndNumbered(t *testing.T) {
	h := newHarness(t)
	h.app.local = true
	templatesIn(t)
	h.post("/api/newfrom?id=builtin:string-quartet")
	var names []string
	for _, p := range h.app.score.Parts {
		names = append(names, p.Name)
	}
	if got := strings.Join(names, ", "); got != "Violin 1, Violin 2, Viola, Cello" {
		t.Errorf("the staves are %s", got)
	}
	if len(h.app.score.Groups) == 0 {
		t.Errorf("the strings are not bracketed")
	}
	if h.app.filename != "" {
		t.Errorf("a new score from a template is called %q, want untitled", h.app.filename)
	}
}

func TestATemplateIsSavedListedAndUsed(t *testing.T) {
	h := newHarness(t)
	h.app.local = true
	dir := templatesIn(t)
	h.post("/api/newfrom?id=builtin:jazz-combo")
	staves := len(h.app.score.Parts)

	d := h.post("/api/savetemplate?name=" + "My%20Combo")
	path := filepath.Join(dir, "My Combo.gscore")
	if d["path"] != path {
		t.Errorf("saved at %v, want %s", d["path"], path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	// Saving again under the same name asks first.
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/savetemplate?name=My%20Combo", nil))
	if rec.Code != http.StatusConflict {
		t.Errorf("saving over a template answered %d, want a conflict", rec.Code)
	}
	h.post("/api/savetemplate?name=My%20Combo&replace=1")

	var list struct {
		Mine []userTemplate `json:"mine"`
	}
	if err := json.Unmarshal([]byte(h.get("/api/templates")), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Mine) != 1 || list.Mine[0].Name != "My Combo" || list.Mine[0].ID != "mine:My Combo.gscore" {
		t.Fatalf("my templates are %+v", list.Mine)
	}

	h.post("/api/new")
	h.post("/api/newfrom?id=" + "mine:My%20Combo.gscore")
	if len(h.app.score.Parts) != staves {
		t.Errorf("the score from my template has %d staves, want %d", len(h.app.score.Parts), staves)
	}
	if h.app.filename != "" {
		t.Errorf("the new score is %q: saving it would write over the template", h.app.filename)
	}
}

func TestATemplateNameCannotReachOutOfTheFolder(t *testing.T) {
	h := newHarness(t)
	h.app.local = true
	templatesIn(t)
	if msg := h.postFails("/api/newfrom?id=mine:../../etc/passwd.gscore"); !strings.Contains(msg, "no template") {
		t.Errorf("got %q", msg)
	}
	if got := cleanTemplateName("../a/b:c?.gscore"); strings.ContainsAny(got, "/\\:?") || strings.HasPrefix(got, ".") {
		t.Errorf("the name became %q", got)
	}
}

func TestATemplateHasAPicture(t *testing.T) {
	h := newHarness(t)
	got := h.get("/api/templatepreview?id=builtin:satb-piano")
	if !strings.HasPrefix(strings.TrimSpace(got), "<svg") {
		t.Errorf("the preview is not a picture: %.80q", got)
	}
}

// Over the network gscore keeps nothing on the computer it runs on.
func TestTemplatesAreNotSavedFromElsewhere(t *testing.T) {
	h := newHarness(t)
	h.app.local = false
	templatesIn(t)
	if msg := h.postFails("/api/savetemplate?name=x"); msg == "" {
		t.Errorf("a template was saved for a visitor")
	}
}

// A folder inside the templates folder is a section of its own.
func TestTemplatesAreSortedIntoSections(t *testing.T) {
	h := newHarness(t)
	h.app.local = true
	dir := templatesIn(t)
	h.post("/api/newfrom?id=builtin:piano")
	h.post("/api/savetemplate?name=Plain")
	h.post("/api/savetemplate?name=Quintet&section=Jazz")
	h.post("/api/savetemplate?name=Duo&section=Jazz%20/%20Small%20groups")
	for _, p := range []string{"Plain.gscore", "Jazz/Quintet.gscore", "Jazz/Small groups/Duo.gscore"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
			t.Errorf("%s was not saved: %v", p, err)
		}
	}
	// Too deep is not a section but somewhere else on the disk.
	os.MkdirAll(filepath.Join(dir, "a", "b", "c"), 0o755)
	os.WriteFile(filepath.Join(dir, "a", "b", "c", "Deep.gscore"), []byte("x"), 0o644)

	var list struct {
		Mine     []userTemplate `json:"mine"`
		Sections []string       `json:"sections"`
	}
	if err := json.Unmarshal([]byte(h.get("/api/templates")), &list); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range list.Mine {
		got = append(got, m.Section+"|"+m.Name+"|"+m.ID)
	}
	want := "|Plain|mine:Plain.gscore, Jazz|Quintet|mine:Jazz/Quintet.gscore, " +
		"Jazz / Small groups|Duo|mine:Jazz/Small groups/Duo.gscore"
	if strings.Join(got, ", ") != want {
		t.Errorf("my templates are\n%s\nwant\n%s", strings.Join(got, ", "), want)
	}
	if strings.Join(list.Sections, ",") != "Jazz,Jazz / Small groups" {
		t.Errorf("the sections are %v", list.Sections)
	}
	h.post("/api/newfrom?id=mine:Jazz/Small%20groups/Duo.gscore")
	if msg := h.postFails("/api/savetemplate?name=x&section=a/b/c"); !strings.Contains(msg, "deep") {
		t.Errorf("a section three folders deep: %q", msg)
	}
	for _, bad := range []string{"mine:../x.gscore", "mine:Jazz/../../x.gscore", "mine:/etc/x.gscore"} {
		if msg := h.postFails("/api/newfrom?id=" + bad); !strings.Contains(msg, "no template") {
			t.Errorf("%s: %q", bad, msg)
		}
	}
}

// Two guitars written as notes and tab are two pairs, each named as itself.
func TestTwoGuitarPairsAreNumbered(t *testing.T) {
	tp, _ := builtinByID("rock-band")
	s, err := templateScore(tp)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, g := range s.Groups {
		if strings.HasPrefix(g.Name, "Electric guitar") {
			names = append(names, g.Name)
		}
	}
	if strings.Join(names, ",") != "Electric guitar 1,Electric guitar 2" {
		t.Errorf("the guitar pairs are named %v", names)
	}
}

// In a duo, a piano trio and a choir with piano, the piano is at the foot.
func TestThePianoIsAtTheFootOfADuo(t *testing.T) {
	for _, id := range []string{"violin-piano", "voice-piano", "piano-trio", "satb-piano"} {
		tp, _ := builtinByID(id)
		s, err := templateScore(tp)
		if err != nil {
			t.Fatal(err)
		}
		if first := s.Parts[0].Name; strings.HasPrefix(first, "Piano") {
			t.Errorf("%s starts with the piano", id)
		}
		// Its two staves are the last two, and the lower has no name.
		n := len(s.Parts)
		if s.Parts[n-2].Name != "Piano" || s.Parts[n-1].Name != "" {
			t.Errorf("%s ends with %q and %q", id, s.Parts[n-2].Name, s.Parts[n-1].Name)
		}
	}
}

// A score started from a template is not the empty score gscore opens on,
// so the editor does not tell its writer to go and open a file.
func TestAScoreFromATemplateIsNotPristine(t *testing.T) {
	h := newHarness(t)
	h.app.mu.RLock()
	before := h.app.pristineLocked()
	h.app.mu.RUnlock()
	h.post("/api/newfrom?id=builtin:lead-sheet")
	h.app.mu.RLock()
	after := h.app.pristineLocked()
	h.app.mu.RUnlock()
	if !before || after {
		t.Errorf("pristine before %v, after a template %v", before, after)
	}
}

// A lead sheet is set four bars to a line, and says so as the score's own
// limit, which Page setup shows and can change.
func TestALeadSheetIsFourBarsToALine(t *testing.T) {
	h := newHarness(t)
	h.app.local = true
	templatesIn(t)
	h.post("/api/newfrom?id=builtin:lead-sheet")
	if got := h.app.score.Engraving["barsPerLine"]; got != 4 {
		t.Errorf("a lead sheet allows %v bars to a line, want 4", got)
	}
	if k := knobsNow(t, h)["barsPerLine"]; !k.Set || k.Value != 4 {
		t.Errorf("the layout reads %+v, want 4 and set by the score", k)
	}
}
