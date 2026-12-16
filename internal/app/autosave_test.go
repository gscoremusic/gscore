//go:build !js

/*
 * autosave_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Unsaved work is kept, offered back after gscore stops without saving it,
 * and let go of once it is saved or thrown away.
 */

package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	gscorefmt "github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/model"
)

// keeping is a server on this machine that keeps copies in dir, with a
// clock the test moves.
func keeping(t *testing.T, dir string, now *time.Time) *Server {
	t.Helper()
	s := localServer(t)
	s.autosave = newAutosaver(dir)
	s.autosave.now = func() time.Time { return *now }
	return s
}

// edit changes a score the way every edit does: through recordEdit.
func edit(a *App, title string) {
	a.lock()
	before := a.take()
	a.score.Identity.Title = title
	a.recordEdit(before)
	a.mu.Unlock()
}

func copies(t *testing.T, dir string) []string {
	t.Helper()
	got, _ := filepath.Glob(filepath.Join(dir, "*.gscore"))
	return got
}

func TestUnsavedWorkIsKeptAndLetGoWhenSaved(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	s := keeping(t, dir, &now)
	a := s.Default()

	s.keepCopies()
	if n := len(copies(t, dir)); n != 0 {
		t.Fatalf("%d copies of a score nobody has touched", n)
	}

	edit(a, "Black and Tan Fantasy")
	s.keepCopies()
	kept := copies(t, dir)
	if len(kept) != 1 {
		t.Fatalf("%d copies after an edit, want 1", len(kept))
	}
	data, _ := os.ReadFile(kept[0])
	all, _, err := gscorefmt.ReadAllWithPassword(bytes.NewReader(data), "")
	if err != nil || len(all) != 1 || all[0].Identity.Title != "Black and Tan Fantasy" {
		t.Errorf("the copy holds %d scores (%v)", len(all), err)
	}

	// Nothing changed since: the copy is not written again.
	before, _ := os.Stat(kept[0])
	now = now.Add(time.Minute)
	s.keepCopies()
	after, _ := os.Stat(kept[0])
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("an unchanged score was copied again")
	}

	path := filepath.Join(t.TempDir(), "fantasy.gscore")
	mustPost(t, s, "/api/save?path="+url.QueryEscape(path))
	s.keepCopies()
	if n := len(copies(t, dir)); n != 0 {
		t.Errorf("%d copies left once the score was saved", n)
	}
}

// A new score nothing was written in is not kept, whatever was done to
// it that is not writing — the cursor walked along its empty bar — and an
// empty copy an older gscore kept is not offered back.
func TestAnEmptyScoreIsNotKept(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	s := keeping(t, dir, &now)
	a := s.Default()
	a.lock()
	before := a.take()
	a.score.Cursor = &model.Cursor{Part: 0, Measure: 0, At: 1}
	a.recordEdit(before)
	a.mu.Unlock()
	s.keepCopies()
	if n := len(copies(t, dir)); n != 0 {
		t.Fatalf("%d copies of an empty score", n)
	}

	// Something written in it is work, and kept.
	edit(a, "A title is a beginning")
	s.keepCopies()
	if n := len(copies(t, dir)); n != 1 {
		t.Fatalf("%d copies once it has a title, want 1", n)
	}

	// Taken back out, it is empty again and its copy goes.
	edit(a, "")
	s.keepCopies()
	if n := len(copies(t, dir)); n != 0 {
		t.Errorf("%d copies once it is empty again", n)
	}

	// A bar whose rest was deleted holds nothing at all, which is as empty
	// as a bar holding its rest.
	a.lock()
	before = a.take()
	a.score.Parts[0].Measures[0].Voices[0].Elements = nil
	a.recordEdit(before)
	a.mu.Unlock()
	s.keepCopies()
	if n := len(copies(t, dir)); n != 0 {
		t.Errorf("%d copies of a bar emptied of its rest", n)
	}

	// A copy of an empty score left by an older gscore is let go of, not
	// offered.
	var buf bytes.Buffer
	if err := gscorefmt.Write(&buf, a.score, nil); err != nil {
		t.Fatal(err)
	}
	note, _ := json.Marshal(autosaveNote{Saved: now, Alive: now.Add(-3 * autosaveAlive), PID: 2147483000})
	os.WriteFile(filepath.Join(dir, "0123456789abcdef.gscore"), buf.Bytes(), 0o600)
	os.WriteFile(filepath.Join(dir, "0123456789abcdef.json"), note, 0o600)
	other := keeping(t, dir, &now)
	if _, out := do(t, other, http.MethodGet, "/api/recovery"); len(out["scores"].([]any)) != 0 {
		t.Errorf("an empty score was offered back: %v", out)
	}
	if n := len(copies(t, dir)); n != 0 {
		t.Errorf("the empty copy was left in the folder")
	}
}

func TestAClosedTabTakesItsCopyWithIt(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	s := keeping(t, dir, &now)
	token := mustPost(t, s, "/api/session")["session"].(string)
	app, _ := s.use(token)
	edit(app, "Tried and thrown away")
	s.keepCopies()
	if len(copies(t, dir)) != 1 {
		t.Fatal("no copy of the edited score")
	}
	mustPost(t, s, "/api/session?close="+token)
	s.keepCopies()
	if n := len(copies(t, dir)); n != 0 {
		t.Errorf("%d copies of a score whose tab was closed", n)
	}
}

// The gscore that kept a copy stopped without saving it, and the next one
// offers it back: under the file's name, unsaved, in the empty score it
// started on.
func TestWorkLeftBehindIsOfferedBack(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	first := keeping(t, dir, &now)
	a := first.Default()
	a.lock()
	a.filename = "/scores/fantasy.gscore"
	a.mu.Unlock()
	edit(a, "Black and Tan Fantasy")
	first.keepCopies()

	// Another gscore, while the first is still running, leaves its work
	// alone.
	second := keeping(t, dir, &now)
	if _, out := do(t, second, http.MethodGet, "/api/recovery"); len(out["scores"].([]any)) != 0 {
		t.Fatalf("a running gscore's work was offered: %v", out)
	}

	// The first has stopped saying it is alive.
	now = now.Add(2 * autosaveAlive)
	_, out := do(t, second, http.MethodGet, "/api/recovery")
	list := out["scores"].([]any)
	if len(list) != 1 {
		t.Fatalf("offered %v, want the one copy", list)
	}
	one := list[0].(map[string]any)
	if one["title"] != "Black and Tan Fantasy" || one["filename"] != "/scores/fantasy.gscore" {
		t.Errorf("offered %v", one)
	}
	id := one["id"].(string)

	opened := mustPost(t, second, "/api/recovery?open="+id+"&into="+defaultSession)
	if opened["session"] != defaultSession {
		t.Errorf("opened in %v, want the empty score gscore started on", opened["session"])
	}
	got := second.Default()
	got.mu.RLock()
	title, file, unsaved := got.score.Identity.Title, got.filename, got.unsaved
	got.mu.RUnlock()
	if title != "Black and Tan Fantasy" || file != "/scores/fantasy.gscore" || !unsaved {
		t.Errorf("recovered %q from %q, unsaved %v", title, file, unsaved)
	}

	// Opened, it is not offered again, and it goes on being kept.
	if _, out := do(t, second, http.MethodGet, "/api/recovery"); len(out["scores"].([]any)) != 0 {
		t.Errorf("offered again once opened: %v", out)
	}
	second.keepCopies()
	if n := len(copies(t, dir)); n != 1 {
		t.Errorf("%d copies of the recovered work, want its own one", n)
	}
}

func TestWorkLeftBehindCanBeThrownAway(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	first := keeping(t, dir, &now)
	edit(first.Default(), "Not wanted")
	first.keepCopies()
	now = now.Add(2 * autosaveAlive)

	second := keeping(t, dir, &now)
	_, out := do(t, second, http.MethodGet, "/api/recovery")
	id := out["scores"].([]any)[0].(map[string]any)["id"].(string)
	mustPost(t, second, "/api/recovery?discard="+id)
	if n := len(copies(t, dir)); n != 0 {
		t.Errorf("%d copies left after throwing it away", n)
	}
	if code, _ := do(t, second, http.MethodPost, "/api/recovery?open=../settings"); code != http.StatusNotFound {
		t.Errorf("a path for an id answered %d", code)
	}
}

// A locked score's copy is locked too, and wants the password back.
func TestALockedScoresCopyIsLocked(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	first := keeping(t, dir, &now)
	a := first.Default()
	a.lock()
	a.password = "ellington"
	a.mu.Unlock()
	edit(a, "Black and Tan Fantasy")
	first.keepCopies()
	data, _ := os.ReadFile(copies(t, dir)[0])
	if bytes.Contains(data, []byte("Black and Tan")) {
		t.Error("the locked score's copy is readable without its password")
	}
	now = now.Add(2 * autosaveAlive)

	second := keeping(t, dir, &now)
	_, out := do(t, second, http.MethodGet, "/api/recovery")
	one := out["scores"].([]any)[0].(map[string]any)
	if one["locked"] != true {
		t.Errorf("not said to be locked: %v", one)
	}
	id := one["id"].(string)
	if code, _ := do(t, second, http.MethodPost, "/api/recovery?open="+id); code != http.StatusUnauthorized {
		t.Errorf("opened without its password: %d", code)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/recovery?open="+id, nil)
	req.Header.Set(passwordHeader, "ellington")
	rec := httptest.NewRecorder()
	second.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("with its password: %d %s", rec.Code, rec.Body)
	}
}

// Quit after being asked: nothing is left to offer back.
func TestCopiesAreForgottenOnAQuitThatAsked(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	s := keeping(t, dir, &now)
	edit(s.Default(), "Let go")
	s.keepCopies()
	s.forgetCopies()
	if n := len(copies(t, dir)); n != 0 {
		t.Errorf("%d copies after quitting", n)
	}
}

// A gscore that crashed and is started again at once finds its work at
// once: the process that kept the copy is gone, however recent its note.
func TestACrashedGscoresWorkIsOfferedAtOnce(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	first := keeping(t, dir, &now)
	edit(first.Default(), "Crashed mid-bar")
	first.keepCopies()

	notes, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	b, _ := os.ReadFile(notes[0])
	var note autosaveNote
	if err := json.Unmarshal(b, &note); err != nil {
		t.Fatal(err)
	}
	note.PID = 2147483000 // no such process
	b, _ = json.Marshal(note)
	os.WriteFile(notes[0], b, 0o600)

	second := keeping(t, dir, &now)
	if _, out := do(t, second, http.MethodGet, "/api/recovery"); len(out["scores"].([]any)) != 1 {
		t.Errorf("a crashed gscore's work was not offered: %v", out)
	}
}

// The question about unsaved work can be turned off, and it is the question
// that is turned off: what the settings report is what the editor reads.
func TestOfferingUnsavedWorkBackCanBeTurnedOff(t *testing.T) {
	withSettings(t, func() {
		a := &App{}
		if !OfferRecovery() {
			t.Error("unsaved work is not offered back by default")
		}
		set := func(v string) {
			rec := httptest.NewRecorder()
			a.handleSettings(rec, httptest.NewRequest(http.MethodPost,
				"/api/settings?offerRecovery="+v, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("offerRecovery=%s answered %d", v, rec.Code)
			}
		}
		set("0")
		if OfferRecovery() || !loadSettings().NoRecoveryOffer {
			t.Error("it was turned off and is still on")
		}
		rec := httptest.NewRecorder()
		a.handleSettings(rec, httptest.NewRequest(http.MethodGet, "/api/settings", nil))
		var got map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got["offerRecovery"] != false {
			t.Errorf("the settings report offerRecovery as %v", got["offerRecovery"])
		}
		set("1")
		if !OfferRecovery() {
			t.Error("it was turned back on and is still off")
		}
	})
}
