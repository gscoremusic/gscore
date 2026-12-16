/*
 * versions.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

// Versions: what a score was at each save, kept in its own file.
//
// A .gscore that keeps its history is a git bundle as well as a container
// — see gscorefmt.Save — and every save of it is a commit: the ones asked
// for, and the ones somebody put a note on. This is the editor's end of
// that: adding to the history when a score is written, listing it, drawing
// what a version looked like and going back to one.
//
// The file is written when somebody says Save and not otherwise. What is
// kept without being asked — a copy of a changed score, every half hour
// unless that is changed — is kept on this machine, in a folder of
// gscore's own beside the settings, and is listed with the versions as
// what it is. See timedcopies.go.
//
// The history is the file's. It is read from the file at each save and not
// carried about in memory from the moment of opening, because a work of
// several movements is open in several tabs and saved from any of them:
// each holding its own copy would be each writing the others' versions
// away. The copy that is kept in memory is for where there is no file to
// read — a page served to a browser, which is handed the document and has
// no disk — and for a file whose password has just been changed, which the
// new password does not open.
//
// Going back never rewrites anything. The version becomes the score in the
// editor, as an edit that can be undone, and saving that is one more
// version on top of the others.

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/stricaud/gscore/internal/engrave"
	gscorefmt "github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/gitstore"
	"github.com/stricaud/gscore/internal/model"
	gpdf "github.com/stricaud/gscore/internal/render/pdf"
	"github.com/stricaud/gscore/internal/render/svg"
	"github.com/stricaud/gscore/internal/smufl"
	"github.com/stricaud/gscore/internal/symbol"
)

// What a version is called where nobody named it.
const (
	savedMessage     = "Saved"
	autosavedMessage = "Autosaved"
)

// adoptVersions keeps the history of a .gscore being opened. The caller
// holds the lock, and has called setBook, which forgets the last file's.
func (a *App) adoptVersions(data []byte, password string) {
	repo, err := gscorefmt.ReadHistory(data, password)
	if err != nil {
		repo = nil
	}
	a.versions = repo
}

// historyOf is the versions of the score as they stand, and nil where
// there are none: the file's where there is a file that says, and what was
// read when the score was opened where there is not.
//
// Whoever gets it may read it and may not add to it. See historyFor.
func (a *App) historyOf() *gitstore.Repo {
	a.mu.RLock()
	from, password, held, local := a.filename, a.password, a.versions, a.local
	a.mu.RUnlock()
	if local && isGscoreName(from) {
		if data, err := os.ReadFile(from); err == nil {
			if repo, err := gscorefmt.ReadHistory(data, password); err == nil && repo != nil {
				return repo
			}
		}
	}
	return held
}

// historyFor is the history a save adds its version to, and nil where the
// file is to keep none.
//
// A history of the caller's own, to add to: what is held in memory is read
// by whoever lists the versions while this is written.
func (a *App) historyFor() *gitstore.Repo {
	if !SaveScoreHistory() {
		return nil
	}
	if repo := a.historyOf(); repo != nil {
		return repo.Clone()
	}
	return gitstore.New()
}

// saveNote is what a save is called in the history, and whether it is a
// version even where nothing changed: a note is somebody marking the
// place, which they may do twice.
func saveNote(r *http.Request) (message string, always bool) {
	if note := strings.TrimSpace(r.URL.Query().Get("note")); note != "" {
		return note, true
	}
	return savedMessage, false
}

// writeGscore writes a .gscore: the music and its drawings, the PDF of it
// where one was made, and one more version where versions are kept.
func (a *App) writeGscore(out interface{ Write([]byte) (int, error) },
	scores []*model.Score, symbols *symbol.Registry, password string,
	pdf []byte, message string, always bool) error {
	save := gscorefmt.Save{
		Scores: scores, Symbols: symbols, Password: password, PDF: pdf,
		History: a.historyFor(), Message: message, Always: always,
		When: time.Now(),
	}
	if err := save.Write(out); err != nil {
		return err
	}
	a.mu.Lock()
	a.versions = save.History
	a.mu.Unlock()
	return nil
}

// OpenedRaw says the score was read from a bare score.json — see
// gscorefmt.ReadRaw — and hands over the drawings found beside it.
//
// It is a score with no file of its own. A score.json is a revision
// somebody checked out to look at, not a file gscore writes, so there is
// nowhere for Save to put it back: the first save asks where, as it does
// for a score just started. But it is not the empty score gscore opens
// on, and opening another file does not quietly take its place.
func (a *App) OpenedRaw(symbols *symbol.Registry) {
	a.lock()
	defer a.mu.Unlock()
	a.filename = ""
	a.loaded = true
	for _, sym := range symbolsOf(symbols) {
		_ = a.symbols.Add(sym)
	}
}

// versionInfo is one line of the list of versions.
type versionInfo struct {
	ID string `json:"id"`
	// When it was saved, as the file says, and what it was called: Saved,
	// Autosaved, or the note somebody put on it.
	When    time.Time `json:"when"`
	Message string    `json:"message"`
	// Auto and Noted say which of those it is, so that the page can say
	// the first two in the reader's language and leave a note alone.
	Auto  bool `json:"auto"`
	Noted bool `json:"noted"`
	// Local says it is a copy kept on this machine and not a version in
	// the file: nobody the file is sent to has it.
	Local bool `json:"local"`
}

// handleVersions lists the versions of the score, newest first, and with
// restore=ID goes back to one.
func (a *App) handleVersions(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.restoreVersion(w, r)
		return
	}
	out := []versionInfo{}
	if repo := a.historyOf(); repo != nil {
		for _, v := range repo.Log() {
			out = append(out, versionInfo{
				ID: v.ID.String(), When: v.When, Message: v.Message,
				Auto:  v.Message == autosavedMessage,
				Noted: v.Message != autosavedMessage && v.Message != savedMessage,
			})
		}
	}
	// And the copies kept on this machine without being asked, each where
	// it falls among the saves.
	if repo := a.timedCopies(); repo != nil {
		for _, v := range repo.Log() {
			out = append(out, versionInfo{
				ID: v.ID.String(), When: v.When, Message: v.Message,
				Auto: true, Local: true,
			})
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].When.After(out[j].When) })
	}
	writeJSON(w, map[string]any{
		"versions": out,
		// Whether the next save adds one, so that an empty list can say
		// which of the two reasons it is empty for.
		"kept": SaveScoreHistory(),
	})
}

// versionScore is this score as a version had it, with the drawings the
// version carried: a version in the file, or a copy kept on this machine.
//
// This score and not the file: a file of several movements has each in a
// tab of its own, and going back in one of them is going back in that one.
func (a *App) versionScore(name string) (*model.Score, *symbol.Registry, error) {
	id, err := gitstore.ParseID(name)
	if err != nil {
		return nil, nil, err
	}
	a.mu.RLock()
	at, movement := a.current, a.movementAt
	a.mu.RUnlock()

	repo := a.historyOf()
	if _, ok := versionIn(repo, id); ok {
		// The file holds the whole work, and this is one movement of it.
		if movement > 0 {
			at = movement - 1
		}
	} else if repo = a.timedCopies(); repo == nil {
		return nil, nil, errors.New("this score has no such version")
	} else if _, ok := versionIn(repo, id); !ok {
		return nil, nil, errors.New("this score has no such version")
	}
	// A copy kept here is of what this tab held, and is counted as the
	// tab counts.

	scores, symbols, err := gscorefmt.ReadVersion(repo, id)
	if len(scores) == 0 {
		if err == nil {
			err = errors.New("that version holds no score")
		}
		return nil, nil, err
	}
	if at < 0 || at >= len(scores) {
		return nil, nil, fmt.Errorf("that version has %d movements, and this is number %d",
			len(scores), at+1)
	}
	return scores[at], symbols, nil
}

// versionIn finds a version in a history, which may be nil.
func versionIn(repo *gitstore.Repo, id gitstore.ID) (*gitstore.Object, bool) {
	if repo == nil {
		return nil, false
	}
	o, ok := repo.Get(id)
	return o, ok && o.Kind == gitstore.Commit
}

// timedCopiesDir is where the copies made without being asked are kept:
// beside the settings, as the copies of unsaved work are, and not in a
// cache folder, which a system is free to empty. The same on every
// system gscore runs on — os.UserConfigDir says where that is on each.
//
// Not in the folder of the copies of unsaved work: whatever is in that
// one when gscore starts is offered back as work nobody was asked about.
func timedCopiesDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Gscore", "Versions"), nil
}

// timedCopiesPath is the file this score's copies are kept in, and empty
// where it has none: a score with no file of its own to be the copies of,
// or one on somebody else's machine. The caller holds the lock.
//
// Named after where the score's file is, and which movement of it this is
// — two tabs of one work are two scores — and not after what it is
// called, so that two files of one name do not share their copies.
func (a *App) timedCopiesPath() string {
	if !a.local || a.filename == "" {
		return ""
	}
	dir, err := timedCopiesDir()
	if err != nil {
		return ""
	}
	path := a.filename
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	sum := sha1.Sum([]byte(fmt.Sprintf("%s\x00%d", filepath.Clean(path), a.movementAt)))
	return filepath.Join(dir, hex.EncodeToString(sum[:])+".gscore")
}

// timedCopies is the copies of this score kept on this machine, and nil
// where there are none.
func (a *App) timedCopies() *gitstore.Repo {
	a.mu.RLock()
	path, password := a.timedCopiesPath(), a.password
	a.mu.RUnlock()
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	repo, err := gscorefmt.ReadHistory(data, password)
	if err != nil {
		return nil
	}
	return repo
}

// restoreVersion makes a version the score in the editor. It is an edit
// like any other — the route is wrapped, see undoable — so undo brings
// back what was there.
func (a *App) restoreVersion(w http.ResponseWriter, r *http.Request) {
	score, symbols, err := a.versionScore(r.URL.Query().Get("restore"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	trimOverlongBarRests(score)
	a.lock()
	a.restore(snapshot{score: score, tune: a.current})
	// And the drawings it was written with, where they have gone since.
	for _, sym := range symbolsOf(symbols) {
		if _, ok := a.symbols.Lookup(sym.Name); !ok {
			_ = a.symbols.Add(sym)
		}
	}
	a.mu.Unlock()
	writeJSON(w, map[string]string{"status": "ok"})
}

// handleVersionPage draws the first page of a version, to be looked at
// before going back to it.
func (a *App) handleVersionPage(w http.ResponseWriter, r *http.Request) {
	score, symbols, err := a.versionScore(r.URL.Query().Get("id"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	page, err := FirstPage(score, symbols, "version")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(page)
}

// OwnFonts says whether a drawing is set in anything but the music font
// gscore serves, so has to carry its fonts with it.
func OwnFonts(lay *engrave.Layout) bool {
	return (lay.Font != nil && lay.Font.Family != smufl.FontFamily) ||
		lay.ChordFace != nil || len(lay.Faces) > 0
}

// FirstPage is the first page of a score as it is printed, on a sheet the
// shape of its paper: a div of class sheet with the drawing in it.
func FirstPage(s *model.Score, syms *symbol.Registry, scope string) ([]byte, error) {
	// Set as -o OUT.pdf sets it, so that the first page here is the first
	// page of the PDF.
	eopt := engrave.DefaultOptions()
	eopt.Mode = engrave.Paginated
	eopt.ShowMeasureNumbers = true
	eopt.ShowPartNames = len(s.Parts) > 1
	popt := PaperFor(s.Page)
	popt, eopt = gpdf.Fit(s, popt, eopt)
	lay := engrave.Engrave(s, eopt)

	top, bottom := 0.0, lay.Height
	marginTop := popt.MarginTop
	if bands := gpdf.PageBands(lay, popt); len(bands) > 0 {
		top, bottom = bands[0].Top, bands[0].Bottom
		marginTop = bands[0].MarginTop
	}
	ropt := svg.DefaultOptions()
	ropt.StaffSpace = popt.StaffSpace
	ropt.Symbols = syms
	ropt.Scope = scope
	ropt.EmbedFont = OwnFonts(lay)
	// Less the engraver's own border at the sides, as the PDF leaves it
	// off: the page margins are the margins. And as wide as the line the
	// paper holds, not as the ink: a score of one short system was cut to
	// that system and then stretched across the sheet, a bar of music the
	// width of a page.
	line := (popt.PageWidth - popt.MarginLeft - popt.MarginRight) / popt.StaffSpace
	ropt.Crop = &svg.Box{X0: lay.Inset, Y0: top, X1: lay.Inset + max(line, lay.Width-2*lay.Inset), Y1: bottom}

	// The margins as shares of the sheet's width, which is what a
	// percentage of padding is measured against on every side.
	share := func(v float64) float64 { return 100 * v / popt.PageWidth }
	var b bytes.Buffer
	fmt.Fprintf(&b, `<div class="sheet" style="aspect-ratio:%.1f/%.1f;padding:%.2f%% %.2f%% 0 %.2f%%">`,
		popt.PageWidth, popt.PageHeight, share(marginTop), share(popt.MarginRight), share(popt.MarginLeft))
	if err := svg.Render(&b, lay, ropt); err != nil {
		return nil, err
	}
	b.WriteString("</div>")
	return b.Bytes(), nil
}
