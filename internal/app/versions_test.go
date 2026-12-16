/*
 * versions_test.go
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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gscorefmt "github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/gitstore"
)

// versionsOf is what the editor lists.
func (h *harness) versionsOf() (list []versionInfo, kept bool) {
	h.t.Helper()
	var got struct {
		Versions []versionInfo `json:"versions"`
		Kept     bool          `json:"kept"`
	}
	if err := json.Unmarshal([]byte(h.get("/api/versions")), &got); err != nil {
		h.t.Fatal(err)
	}
	return got.Versions, got.Kept
}

// saver is a harness that may write to this machine, and the file it
// writes to.
func saver(t *testing.T) (*harness, string, func(query string)) {
	t.Helper()
	h := newHarness(t)
	h.app.local = true
	path := filepath.Join(t.TempDir(), "piece.gscore")
	return h, path, func(query string) {
		t.Helper()
		h.post("/api/save?pdf=0&path=" + url.QueryEscape(path) + query)
	}
}

func TestEverySaveOfAScoreIsAVersionOfIt(t *testing.T) {
	withSettings(t, func() {
		h, path, save := saver(t)
		if list, kept := h.versionsOf(); len(list) != 0 || !kept {
			t.Fatalf("a score never saved lists %d versions, kept=%v", len(list), kept)
		}

		h.note(0, 0, 2, "quarter")
		save("")
		h.note(0, 0, 4, "quarter")
		save("&auto=1")
		h.note(0, 0, 6, "quarter")
		save("&note=" + url.QueryEscape("Before the key change"))

		list, _ := h.versionsOf()
		if len(list) != 3 {
			t.Fatalf("three saves made %d versions", len(list))
		}
		// Newest first, each called what it was.
		if !list[0].Noted || list[0].Message != "Before the key change" {
			t.Errorf("the save with a note is listed as %+v", list[0])
		}
		if !list[1].Auto || list[1].Noted {
			t.Errorf("the autosave is listed as %+v", list[1])
		}
		if list[2].Auto || list[2].Noted || list[2].Message != savedMessage {
			t.Errorf("the plain save is listed as %+v", list[2])
		}

		// And they are in the file, which is what is cloned and sent.
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !gitstore.IsBundle(data) {
			t.Fatal("the file saved is not a git bundle")
		}
		repo, err := gscorefmt.ReadHistory(data, "")
		if err != nil || repo == nil || len(repo.Log()) != 3 {
			t.Fatalf("the file holds another history than the editor lists: %v", err)
		}
	})
}

func TestSavingWhatIsAlreadySavedAddsNoVersion(t *testing.T) {
	withSettings(t, func() {
		h, _, save := saver(t)
		h.note(0, 0, 2, "quarter")
		save("")
		save("")
		save("&auto=1")
		if list, _ := h.versionsOf(); len(list) != 1 {
			t.Errorf("saving one state three times made %d versions", len(list))
		}
		// A note is somebody marking the place, which is a version of its
		// own though the music is the same.
		save("&note=Here")
		if list, _ := h.versionsOf(); len(list) != 2 {
			t.Errorf("a note on an unchanged score made %d versions", len(list))
		}
	})
}

func TestGoingBackToAVersionIsAnEditThatCanBeUndone(t *testing.T) {
	withSettings(t, func() {
		h, _, save := saver(t)
		h.note(0, 0, 2, "quarter")
		save("")
		h.note(0, 0, 4, "quarter")
		h.note(0, 0, 6, "quarter")
		save("")

		list, _ := h.versionsOf()
		if len(list) != 2 {
			t.Fatalf("%d versions", len(list))
		}
		first := list[1].ID

		// What it looked like, before anything is changed.
		page := h.get("/api/versions/page?id=" + first)
		if !strings.Contains(page, `class="sheet"`) || !strings.Contains(page, "<svg") {
			t.Error("the page of a version is not a drawing on a sheet")
		}
		if n := countNotes(h.app.score); n != 3 {
			t.Fatalf("looking at a version changed the score: %d notes", n)
		}

		h.post("/api/versions?restore=" + first)
		if n := countNotes(h.app.score); n != 1 {
			t.Errorf("back at the first version the score has %d notes", n)
		}
		if !h.app.unsaved {
			t.Error("going back to a version left the score marked as saved")
		}
		h.post("/api/undo")
		if n := countNotes(h.app.score); n != 3 {
			t.Errorf("undoing that left %d notes", n)
		}

		// Going back loses nothing: saved, it is one more version.
		h.post("/api/versions?restore=" + first)
		save("")
		if list, _ := h.versionsOf(); len(list) != 3 {
			t.Errorf("saving after going back left %d versions", len(list))
		}

		if why := h.postFails("/api/versions?restore=" + strings.Repeat("0", 40)); why == "" {
			t.Error("a version that does not exist was refused without a reason")
		}
	})
}

func TestAFileKeepsNoVersionsWhereThatIsTurnedOff(t *testing.T) {
	withSettings(t, func() {
		h, path, save := saver(t)
		h.note(0, 0, 2, "quarter")
		save("")
		h.post("/api/settings?scoreHistory=0&autosave=5")
		if SaveScoreHistory() {
			t.Fatal("the history was turned off and is still on")
		}
		// Nothing is saved behind anybody's back where it cannot be had
		// back.
		if AutosaveMinutes() != 0 {
			t.Error("autosave is still on with no history to save into")
		}
		h.note(0, 0, 4, "quarter")
		save("")

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if gitstore.IsBundle(data) {
			t.Error("the file still carries a history")
		}
		if scores, _, err := gscorefmt.Read(bytes.NewReader(data)); err != nil || scores == nil {
			t.Errorf("the file without a history does not open: %v", err)
		}
		if list, kept := h.versionsOf(); kept {
			t.Errorf("the editor says versions are kept (%d listed)", len(list))
		}

		h.post("/api/settings?scoreHistory=1")
		if AutosaveMinutes() != 5 {
			t.Errorf("autosave came back as %d minutes", AutosaveMinutes())
		}
	})
}

func TestTheVersionsComeBackWithTheFile(t *testing.T) {
	withSettings(t, func() {
		h, path, save := saver(t)
		h.note(0, 0, 2, "quarter")
		save("")
		h.note(0, 0, 4, "quarter")
		save("")

		// Opened again, and saved under another name: the history is the
		// score's, and goes where the score goes.
		again := newHarness(t)
		again.app.local = true
		if err := again.app.OpenPath(path); err != nil {
			t.Fatal(err)
		}
		if list, _ := again.versionsOf(); len(list) != 2 {
			t.Fatalf("opened again, the file lists %d versions", len(list))
		}
		again.note(0, 0, 6, "quarter")
		copyPath := filepath.Join(t.TempDir(), "copy.gscore")
		again.post("/api/save?pdf=0&path=" + url.QueryEscape(copyPath))
		if list, _ := again.versionsOf(); len(list) != 3 {
			t.Errorf("saved under another name, it lists %d versions", len(list))
		}
		// The first file is as it was.
		data, _ := os.ReadFile(path)
		if repo, _ := gscorefmt.ReadHistory(data, ""); repo == nil || len(repo.Log()) != 2 {
			t.Error("saving a copy changed the history of the file it came from")
		}
	})
}

func TestALockedScoreKeepsItsVersionsUnderTheLock(t *testing.T) {
	withSettings(t, func() {
		h, path, _ := saver(t)
		save := func(query, password string) {
			t.Helper()
			req := httptest.NewRequest(http.MethodPost,
				"/api/save?path="+url.QueryEscape(path)+query, nil)
			if password != "" {
				req.Header.Set(passwordHeader, password)
			}
			rec := httptest.NewRecorder()
			h.mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("save %q: %d %s", query, rec.Code, rec.Body.String())
			}
		}
		h.note(0, 0, 2, "quarter")
		save("", "")
		h.note(0, 0, 4, "quarter")
		// Locked on the way: the versions it had go under the lock too.
		save("&lock=1", "hunter2")

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if gitstore.IsBundle(data) {
			t.Error("a locked file shows its history to anybody")
		}
		if _, err := gscorefmt.ReadHistory(data, ""); err == nil {
			t.Error("the history of a locked file was read without its password")
		}
		repo, err := gscorefmt.ReadHistory(data, "hunter2")
		if err != nil || repo == nil || len(repo.Log()) != 2 {
			t.Fatalf("the locked file does not hold both versions: %v", err)
		}
		if list, _ := h.versionsOf(); len(list) != 2 {
			t.Errorf("the editor lists %d versions of the locked score", len(list))
		}
	})
}

func TestAPageIsHandedItsVersionsToo(t *testing.T) {
	withSettings(t, func() {
		h := served(t)
		h.note(0, 0, 2, "quarter")
		first := h.save("?pdf=0")
		if first.Code != http.StatusOK || !gitstore.IsBundle(first.Body.Bytes()) {
			t.Fatalf("the document handed back keeps no history (%d)", first.Code)
		}
		h.note(0, 0, 4, "quarter")
		second := h.save("?pdf=0")
		repo, err := gscorefmt.ReadHistory(second.Body.Bytes(), "")
		if err != nil || repo == nil || len(repo.Log()) != 2 {
			t.Fatalf("the second document does not hold both versions: %v", err)
		}

		// And handed to another page, it brings them along.
		other := served(t)
		rec := httptest.NewRecorder()
		other.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost,
			"/api/open?name=piece.gscore", bytes.NewReader(second.Body.Bytes())))
		if rec.Code != http.StatusOK {
			t.Fatalf("open: %d %s", rec.Code, rec.Body.String())
		}
		if list, _ := other.versionsOf(); len(list) != 2 {
			t.Errorf("opened in a page, the file lists %d versions", len(list))
		}
	})
}

func TestAChangedScoreIsSavedWithoutBeingAskedWhenThatIsOn(t *testing.T) {
	withSettings(t, func() {
		h, path, save := saver(t)
		ask := func() bool {
			t.Helper()
			return h.post("/api/autosave")["saved"] == true
		}
		// Left long enough for any setting.
		wait := func() { h.app.unsavedAt = time.Now().Add(-2 * time.Hour) }

		h.note(0, 0, 2, "quarter")
		wait()
		if ask() {
			t.Fatal("it is off unless turned on, and the score was saved")
		}
		h.post("/api/settings?autosave=5")
		// Never saved: there is no file of its own to save into.
		h.app.filename = path
		if ask() {
			t.Fatal("a score with no file yet was written to one")
		}
		save("")

		h.note(0, 0, 4, "quarter")
		if ask() {
			t.Error("a change made this moment was saved at once")
		}
		wait()
		if !ask() {
			t.Fatal("a change five minutes old and more was not saved")
		}
		if h.app.unsaved {
			t.Error("the score was saved and still says it is not")
		}
		list, _ := h.versionsOf()
		if len(list) != 2 || !list[0].Auto {
			t.Fatalf("the autosave is not a version of its own: %+v", list)
		}
		if ask() {
			t.Error("a score with nothing new was saved again")
		}

		// A file of another kind is not written over as a .gscore.
		h.note(0, 0, 6, "quarter")
		wait()
		h.app.filename = filepath.Join(t.TempDir(), "piece.musicxml")
		if ask() {
			t.Error("a score from another format was autosaved")
		}
		h.app.filename = path

		// And with no history to save into, nothing is saved behind
		// anybody's back.
		h.post("/api/settings?scoreHistory=0")
		if ask() {
			t.Error("it autosaved over a file that keeps no versions")
		}
	})
}
