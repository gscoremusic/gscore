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
	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/symbol"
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
		save("")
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
		for _, v := range list[1:] {
			if v.Auto || v.Noted || v.Local || v.Message != savedMessage {
				t.Errorf("a plain save is listed as %+v", v)
			}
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
		save("")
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
		// The copies kept on this machine are another thing, and go on.
		if AutosaveMinutes() != 5 {
			t.Errorf("with no history in the file, autosave is every %d minutes", AutosaveMinutes())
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

func TestAChangedScoreIsCopiedWithoutBeingAskedAndItsFileLeftAlone(t *testing.T) {
	withSettings(t, func() {
		h, path, save := saver(t)
		now := time.Now()
		keep := func() bool {
			t.Helper()
			kept, err := h.app.keepTimedCopy(now)
			if err != nil {
				t.Fatal(err)
			}
			return kept
		}
		later := func(d time.Duration) { now = now.Add(d) }

		// Every half hour, until somebody says otherwise.
		if AutosaveMinutes() != defaultAutosave || defaultAutosave != 30 {
			t.Fatalf("nothing chosen, autosave is every %d minutes", AutosaveMinutes())
		}

		// A score never saved has no file to be the copies of.
		h.note(0, 0, 2, "quarter")
		later(2 * time.Hour)
		if keep() {
			t.Fatal("a score with no file was copied")
		}
		save("")
		onDisk, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		// Saved, there is nothing to copy; changed this moment, not yet.
		later(2 * time.Hour)
		if keep() {
			t.Error("a score with nothing unsaved was copied")
		}
		h.note(0, 0, 4, "quarter")
		h.app.unsavedAt = now
		later(29 * time.Minute)
		if keep() {
			t.Error("a change twenty-nine minutes old was copied")
		}
		later(time.Minute)
		if !keep() {
			t.Fatal("a change half an hour old was not copied")
		}

		// The file is as the save left it, and the score still has its
		// changes to save.
		after, _ := os.ReadFile(path)
		if !bytes.Equal(onDisk, after) {
			t.Error("keeping a copy wrote to the score's own file")
		}
		if !h.app.unsaved {
			t.Error("keeping a copy marked the score as saved")
		}
		// The copy is in gscore's own folder, beside the settings.
		dir, err := timedCopiesDir()
		if err != nil {
			t.Fatal(err)
		}
		base, _ := os.UserConfigDir()
		if !strings.HasPrefix(dir, base) || strings.Contains(dir, "Autosave") {
			t.Errorf("the copies are kept in %s", dir)
		}
		if files, _ := os.ReadDir(dir); len(files) != 1 {
			t.Fatalf("%d files in the folder of copies", len(files))
		}

		// Listed with the versions, as what it is: the newest, and local.
		list, _ := h.versionsOf()
		if len(list) != 2 || !list[0].Auto || !list[0].Local || list[1].Local {
			t.Fatalf("the versions are listed as %+v", list)
		}

		// Nothing new, nothing more, however long it is left.
		later(2 * time.Hour)
		if keep() {
			t.Error("a score not changed since its copy was copied again")
		}
		// Changed again, it is copied when it is half an hour since the
		// last copy: at once here, and not again ten minutes on.
		h.note(0, 0, 6, "quarter")
		if !keep() {
			t.Error("a change made hours after the last copy was not copied")
		}
		h.note(0, 0, 5, "quarter")
		later(10 * time.Minute)
		if keep() {
			t.Error("a second copy was kept ten minutes after the first")
		}
		later(25 * time.Minute)
		if !keep() {
			t.Error("the next change was never copied")
		}
		if list, _ := h.versionsOf(); len(list) != 4 {
			t.Fatalf("three copies and a save are listed as %d versions", len(list))
		}

		// Going back to a copy is going back to a version.
		list, _ = h.versionsOf()
		first := list[2]
		if !first.Local {
			t.Fatalf("the third of the list is %+v", first)
		}
		if page := h.get("/api/versions/page?id=" + first.ID); !strings.Contains(page, "<svg") {
			t.Error("a copy has no page to look at")
		}
		h.post("/api/versions?restore=" + first.ID)
		if n := countNotes(h.app.score); n != 2 {
			t.Errorf("back at the first copy the score has %d notes", n)
		}

		// With the history in the file turned off they are still kept:
		// they are not in the file.
		h.post("/api/settings?scoreHistory=0")
		h.note(0, 0, 8, "quarter")
		later(31 * time.Minute)
		if !keep() {
			t.Error("no copy was kept while the file keeps no versions")
		}

		// And never is never.
		h.post("/api/settings?autosave=0")
		if AutosaveMinutes() != 0 {
			t.Fatalf("turned off, autosave is every %d minutes", AutosaveMinutes())
		}
		var told map[string]any
		if err := json.Unmarshal([]byte(h.get("/api/settings")), &told); err != nil || told["autosave"] != float64(0) {
			t.Fatalf("the settings report autosave as %v", told["autosave"])
		}
		h.note(0, 0, 3, "quarter")
		later(5 * time.Hour)
		if keep() {
			t.Error("it was turned off, and a copy was kept")
		}
	})
}

func TestOnlySoManyCopiesOfAScoreAreKept(t *testing.T) {
	withSettings(t, func() {
		h, _, save := saver(t)
		h.note(0, 0, 2, "quarter")
		save("")
		now := time.Now()
		// A history already as long as is kept, written where the copies go.
		repo := gitstore.New()
		for i := 0; i < timedCopiesKept; i++ {
			h.app.score.Identity.Title = "Take " + itoa(i)
			var b bytes.Buffer
			err := gscorefmt.Save{
				Scores: h.app.book, Symbols: h.app.symbols, History: repo,
				Message: autosavedMessage, When: now.Add(time.Duration(i) * time.Minute),
			}.Write(&b)
			if err != nil {
				t.Fatal(err)
			}
			if i == timedCopiesKept-1 {
				if err := writeTimedCopies(h.app.timedCopiesPath(), b.Bytes()); err != nil {
					t.Fatal(err)
				}
			}
		}
		if n := len(h.app.timedCopies().Log()); n != timedCopiesKept {
			t.Fatalf("%d copies to begin with", n)
		}
		h.note(0, 0, 4, "quarter")
		now = now.Add(48 * time.Hour)
		if kept, err := h.app.keepTimedCopy(now); !kept || err != nil {
			t.Fatalf("no copy was kept: %v", err)
		}
		log := h.app.timedCopies().Log()
		if len(log) != timedCopiesKept {
			t.Errorf("one more copy made %d of them", len(log))
		}
		// The oldest went, and the newest is this one.
		if !log[0].When.Equal(now.Truncate(time.Second)) {
			t.Errorf("the newest copy is dated %v", log[0].When)
		}
		if oldest := log[len(log)-1].When; !oldest.After(time.Now().Add(-time.Hour)) || oldest.Before(time.Now().Add(30*time.Second)) {
			t.Errorf("the oldest copy kept is dated %v", oldest)
		}
	})
}

func TestTwoMovementsOfAFileDoNotShareTheirCopies(t *testing.T) {
	withSettings(t, func() {
		h := newHarness(t)
		h.app.local = true
		h.app.filename = filepath.Join(t.TempDir(), "Mass.gscore")
		h.app.movementAt = 1
		first := h.app.timedCopiesPath()
		h.app.movementAt = 2
		if second := h.app.timedCopiesPath(); first == "" || second == first {
			t.Errorf("the two movements keep their copies in %q and %q", first, second)
		}
		// Nor a score on somebody else's machine, which keeps none.
		h.app.local = false
		if got := h.app.timedCopiesPath(); got != "" {
			t.Errorf("a score served to somebody else keeps copies in %s", got)
		}
	})
}

func TestAScoreReadFromItsBareJSONHasNoFileToSaveOver(t *testing.T) {
	s := model.NewScore()
	s.Identity.Title = "An earlier version"
	reg := symbol.NewRegistry()
	if err := reg.Add(&symbol.Symbol{Name: "device", Kind: symbol.FromVector, Path: "M0 0L1 1"}); err != nil {
		t.Fatal(err)
	}
	a := NewBook([]*model.Score{s}, "/clone/score.json")
	a.OpenedRaw(reg)

	a.mu.RLock()
	defer a.mu.RUnlock()
	// Save has nowhere to write it back to, and asks.
	if a.filename != "" {
		t.Errorf("it is still the file %q, which gscore cannot write", a.filename)
	}
	// But it is a score somebody opened, not the empty one gscore starts on.
	if a.pristineLocked() {
		t.Error("it would be replaced by the next file opened, without a word")
	}
	if _, ok := a.symbols.Lookup("device"); !ok {
		t.Error("the drawings found beside it were not taken")
	}
}
