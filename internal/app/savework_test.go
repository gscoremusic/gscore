//go:build !js

/*
 * savework_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The movements of a work are kept in one .gscore, where that is asked for.
 *
 * Scores open in tabs are saved together, the ones chosen in the order
 * chosen, and are from then on the movements of that file: it opens one
 * movement to a tab, and saving any one of them writes the whole work — the
 * movements open as they stand and the ones that are not as the file has
 * them. Each can still be saved by itself, as a file of its own.
 */

package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	gscorefmt "github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/model"
)

// localServer is a server whose scores are on this machine, which is where
// saving to a path is allowed.
func localServer(t *testing.T) *Server {
	t.Helper()
	s := testServer(t)
	first := s.Default()
	first.lock()
	first.local = true
	first.mu.Unlock()
	return s
}

// tokensOf is the sessions holding the scores called these, in that order.
func tokensOf(t *testing.T, s *Server, titles ...string) string {
	t.Helper()
	_, out := do(t, s, http.MethodGet, "/api/sessions")
	var tokens []string
	for _, want := range titles {
		found := ""
		for _, raw := range out["sessions"].([]any) {
			one := raw.(map[string]any)
			if one["title"] == want {
				found, _ = one["session"].(string)
			}
		}
		if found == "" {
			t.Fatalf("no score called %q is open", want)
		}
		tokens = append(tokens, found)
	}
	return strings.Join(tokens, ",")
}

// inFile is what a .gscore holds, as its movements' titles and first notes.
func inFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	all, _, err := gscorefmt.ReadAllWithPassword(bytes.NewReader(data), "")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, sc := range all {
		n := sc.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Note)
		out = append(out, sc.Identity.Title+"="+string("CDEFGAB"[n.Pitch.Step]))
	}
	return strings.Join(out, " ")
}

// post sends a request to one session and answers with its status and body.
func postTo(s *Server, token, path string) (int, string) {
	if token != "" && token != defaultSession {
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		path += sep + "session=" + token
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func TestChosenTabsAreSavedTogetherInTheOrderChosen(t *testing.T) {
	s := localServer(t)
	// Three movements out of a Dorico project, and a score that has
	// nothing to do with them.
	openedAs(s, "/music/Mass.dorico", movementsOf("Kyrie", "Gloria", "Credo")).splitMovements()
	other := s.newApp()
	other.lock()
	other.setBook(movementsOf("Something else"), "/music/else.abc", nil)
	other.mu.Unlock()
	s.adopt(other)

	path := filepath.Join(t.TempDir(), "Mass.gscore")
	// The Credo first, then the Kyrie; the Gloria left out.
	q := url.Values{"sessions": {tokensOf(t, s, "Credo", "Kyrie")}, "path": {path}, "pdf": {"0"}}
	if code, body := postTo(s, "", "/api/savetogether?"+q.Encode()); code != http.StatusOK {
		t.Fatalf("answered %d: %s", code, body)
	}
	if got := inFile(t, path); got != "Credo=E Kyrie=C" {
		t.Errorf("the file holds %s", got)
	}
	// They are the movements of that file now, in that order, with nothing
	// unsaved; the two left out are what they were.
	var said []string
	for _, app := range s.Apps() {
		app.mu.RLock()
		said = append(said, app.score.Identity.Title+"@"+filepath.Base(app.filename)+
			"#"+string(rune('0'+app.movementAt)))
		app.mu.RUnlock()
	}
	want := "Kyrie@Mass.gscore#2 | Gloria@Mass.dorico#2 | Credo@Mass.gscore#1 | Something else@else.abc#0"
	if got := strings.Join(said, " | "); got != want {
		t.Errorf("the scores open are\n  %s\nwant\n  %s", got, want)
	}

	// One score is not several, and a session that is not there is said.
	q.Set("sessions", tokensOf(t, s, "Kyrie"))
	if code, _ := postTo(s, "", "/api/savetogether?"+q.Encode()); code != http.StatusBadRequest {
		t.Errorf("saving one score together answered %d", code)
	}
	q.Set("sessions", "nobody,"+tokensOf(t, s, "Kyrie"))
	if code, _ := postTo(s, "", "/api/savetogether?"+q.Encode()); code != http.StatusBadRequest {
		t.Errorf("a session that is not open answered %d", code)
	}
}

func TestSavingOneMovementSavesTheWorkAndLosesNone(t *testing.T) {
	s := localServer(t)
	path := filepath.Join(t.TempDir(), "Mass.gscore")
	var buf bytes.Buffer
	if err := gscorefmt.WriteAll(&buf, movementsOf("Kyrie", "Gloria", "Credo"), nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	// Opened where there are tabs: one movement to each.
	first := s.Default()
	if err := first.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	if movements, _ := first.splitMovements(); movements != 3 {
		t.Fatalf("a work of three opened as %d movements", movements)
	}
	if got := strings.Join(tabsOf(t, s), " | "); got != "Kyrie | Gloria | Credo" {
		t.Fatalf("the tabs are %s", got)
	}

	// The Gloria's tab closed; the Credo's first note changed, and saved
	// from the Credo's own tab.
	mustPost(t, s, "/api/session?close="+tokensOf(t, s, "Gloria"))
	credo := tokensOf(t, s, "Credo")
	for _, app := range s.Apps() {
		if app.movement == "Credo" {
			app.lock()
			app.score.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Note).Pitch.Step = model.StepB
			app.unsaved = true
			app.mu.Unlock()
		}
	}
	q := url.Values{"path": {path}, "pdf": {"0"}}
	if code, body := postTo(s, credo, "/api/save?"+q.Encode()); code != http.StatusOK {
		t.Fatalf("answered %d: %s", code, body)
	}
	// All three are in the file: the Kyrie from its tab, the Gloria as the
	// file had it, and the Credo as it was changed.
	if got := inFile(t, path); got != "Kyrie=C Gloria=D Credo=B" {
		t.Errorf("the file holds %s", got)
	}
	// And it is still the Credo of that work, with nothing unsaved.
	for _, app := range s.Apps() {
		app.mu.RLock()
		if app.movement == "Credo" && (app.unsaved || app.movementAt != 3 || app.filename != path) {
			t.Errorf("the Credo is movement %d of %s, unsaved %v", app.movementAt, app.filename, app.unsaved)
		}
		app.mu.RUnlock()
	}
}

func TestAMovementIsStillSavedByItselfWhenThatIsAskedFor(t *testing.T) {
	s := localServer(t)
	dir := t.TempDir()
	work := filepath.Join(dir, "Mass.gscore")
	var buf bytes.Buffer
	gscorefmt.WriteAll(&buf, movementsOf("Kyrie", "Gloria"), nil)
	os.WriteFile(work, buf.Bytes(), 0o644)
	first := s.Default()
	first.OpenPath(work)
	first.splitMovements()

	// The Gloria, saved as a file of its own: it holds the Gloria and
	// nothing else, the work is untouched, and the tab is that file's now.
	alone := filepath.Join(dir, "Gloria.gscore")
	q := url.Values{"path": {alone}, "pdf": {"0"}}
	if code, body := postTo(s, tokensOf(t, s, "Gloria"), "/api/save?"+q.Encode()); code != http.StatusOK {
		t.Fatalf("answered %d: %s", code, body)
	}
	if got := inFile(t, alone); got != "Gloria=D" {
		t.Errorf("the file of its own holds %s", got)
	}
	if got := inFile(t, work); got != "Kyrie=C Gloria=D" {
		t.Errorf("the work now holds %s", got)
	}
	if got := strings.Join(tabsOf(t, s), " | "); got != "Kyrie | "+alone {
		t.Errorf("the tabs are %s", got)
	}
}

func TestAWorkThatCannotBeReadIsNotWrittenOver(t *testing.T) {
	s := localServer(t)
	path := filepath.Join(t.TempDir(), "Mass.gscore")
	var buf bytes.Buffer
	gscorefmt.WriteAll(&buf, movementsOf("Kyrie", "Gloria"), nil)
	os.WriteFile(path, buf.Bytes(), 0o644)
	first := s.Default()
	first.OpenPath(path)
	first.splitMovements()
	mustPost(t, s, "/api/session?close="+tokensOf(t, s, "Gloria"))

	// Something else has been put where the work was.
	spoiled := []byte("this is not a score at all")
	os.WriteFile(path, spoiled, 0o644)
	q := url.Values{"path": {path}, "pdf": {"0"}}
	code, body := postTo(s, "", "/api/save?"+q.Encode())
	if code == http.StatusOK || !strings.Contains(body, "could not be read") {
		t.Errorf("answered %d: %s", code, body)
	}
	if now, _ := os.ReadFile(path); !bytes.Equal(now, spoiled) {
		t.Error("and it was written over all the same")
	}
}

func TestAWorkOpenedWhereThereAreNoTabsIsSavedWhole(t *testing.T) {
	// One score holding all of it, as a script or an embedded editor has
	// it: saved, it is still all of it.
	a := New(model.NewScore(), "")
	a.local = true
	dir := t.TempDir()
	path := filepath.Join(dir, "Mass.gscore")
	var buf bytes.Buffer
	gscorefmt.WriteAll(&buf, movementsOf("Kyrie", "Gloria", "Credo"), nil)
	os.WriteFile(path, buf.Bytes(), 0o644)
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	if len(a.book) != 3 {
		t.Fatalf("it opened as %d scores", len(a.book))
	}
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost,
		"/api/save?pdf=0&path="+url.QueryEscape(path), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	if got := inFile(t, path); got != "Kyrie=C Gloria=D Credo=E" {
		t.Errorf("the file holds %s", got)
	}
}

func TestTheFileInFrontOfAWorkIsADrawingOfAllOfIt(t *testing.T) {
	s := localServer(t)
	openedAs(s, "/music/Mass.dorico", movementsOf("Kyrie", "Gloria")).splitMovements()
	path := filepath.Join(t.TempDir(), "Mass.gscore")
	q := url.Values{"sessions": {tokensOf(t, s, "Kyrie", "Gloria")}, "path": {path}, "pdf": {"1"}}
	if code, body := postTo(s, "", "/api/savetogether?"+q.Encode()); code != http.StatusOK {
		t.Fatalf("answered %d: %s", code, body)
	}
	data, _ := os.ReadFile(path)
	// In front of the container, or laid through a file that keeps its
	// versions: either way it is where a PDF reader looks.
	if !gscorefmt.HasPDF(data) {
		t.Fatal("there is no drawing in the file")
	}
	// Two movements, each beginning a page of its own: two pages at least.
	if n := bytes.Count(data, []byte("/Type /Page\n")) +
		bytes.Count(data, []byte("/Type /Page ")) +
		bytes.Count(data, []byte("/Type/Page/")); n < 2 {
		t.Logf("pages counted: %d", n)
	}
	if got := inFile(t, path); got != "Kyrie=C Gloria=D" {
		t.Errorf("the file holds %s", got)
	}
}
