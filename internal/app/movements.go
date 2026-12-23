/*
 * movements.go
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
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	gscorefmt "github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/symbol"
)

// A work in several movements, each in a tab of its own.
//
// A file can hold more than one score, and there are two reasons it might.
// A tune book holds two hundred jigs, which are read down the page one
// after another and are one document: see setBook. A Dorico project holds a
// Requiem in fourteen flows, and those are not a list to scroll through.
// Each is a score in its own right, with its own bars numbered from one and
// its own tempo, and somebody working on the Lacrimosa wants the Lacrimosa
// in front of them and the Kyrie a click away, not six thousand bars above.
//
// So where the page has tabs to put them in, the movements of such a file
// are opened one to a tab: the first in the tab that opened the file, and
// each of the others as a score of its own on the server, which the tab
// strip then finds and gives a tab. Where there are no tabs — a script
// talking to the server, the editor embedded in a page — nothing is split,
// because a movement nobody can reach is a movement lost.

// isMovementsName says a file of several scores is one work in several
// movements, and not a book of tunes: a Dorico project, whose flows are
// that, and a .gscore, which holds more than one score only where somebody
// saved the movements of a work together.
func isMovementsName(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".dorico" || ext == ".gscore"
}

// movementTitle is what a movement is called in its tab: its own title, or
// its number where it has none.
func movementTitle(s *model.Score, nth int) string {
	if t := strings.TrimSpace(s.Identity.Title); t != "" {
		return t
	}
	return fmt.Sprintf("Movement %d", nth)
}

// takeMovements keeps the first movement of the file just opened in this
// score and hands back the others, to be opened in tabs of their own. Nil
// where the file is not one of movements. The caller holds the lock.
func (a *App) takeMovements() []*model.Score {
	if len(a.book) < 2 || !isMovementsName(a.filename) || a.server == nil {
		return nil
	}
	rest := a.book[1:]
	a.book = a.book[:1:1]
	a.current = 0
	a.movement, a.movementAt = movementTitle(a.book[0], 1), 1
	return rest
}

// openMovements gives each of a file's other movements a score of its own
// on the server, in order, and says how many it could not.
//
// The caller does not hold the lock: the server's is taken here, and it is
// always taken before a score's.
func (a *App) openMovements(rest []*model.Score, filename string) (unopened int) {
	if len(rest) == 0 || a.server == nil {
		return 0
	}
	// What the file brought with the music goes with every movement of
	// it: the drawings, and the password it was opened with.
	a.mu.RLock()
	drawn, password := symbolsOf(a.symbols), a.password
	a.mu.RUnlock()
	_, unopened = a.server.openMovements(filename, rest, 2, func(next *App) {
		for _, sym := range drawn {
			_ = next.symbols.Add(sym)
		}
		next.password = password
	})
	return unopened
}

// symbolsOf is every drawing in a registry.
func symbolsOf(reg *symbol.Registry) []*symbol.Symbol {
	if reg == nil {
		return nil
	}
	var out []*symbol.Symbol
	for _, name := range reg.Names() {
		if sym, ok := reg.Lookup(name); ok {
			out = append(out, sym)
		}
	}
	return out
}

// openMovements opens movements of a file as scores of their own, the
// first of those given being the nth of the file. It says how many it
// opened and how many it could not: the server has a limit on how many
// scores it holds, and stops at it.
//
// One that is open already — the same file, the same movement — is left as
// it is. Opening a file a second time does not give anybody a second copy
// of what they are working on.
//
// with is given each new score before it is anybody's, to hand it what the
// file brought beside the music. It may be nil.
func (s *Server) openMovements(filename string, scores []*model.Score, nth int, with func(*App)) (opened, unopened int) {
	if s.newApp == nil {
		return 0, len(scores)
	}
	for i, sc := range scores {
		at := nth + i
		if s.hasMovement(filename, at) {
			continue
		}
		next := s.newApp()
		next.lock()
		next.setBook([]*model.Score{sc}, filename, nil)
		next.movement, next.movementAt = movementTitle(sc, at), at
		if with != nil {
			with(next)
		}
		next.mu.Unlock()
		if _, err := s.adopt(next); err != nil {
			return opened, len(scores) - i
		}
		opened++
	}
	return opened, 0
}

// reopenMovements opens the movements of a file that are not open, for a
// file some of whose movements are: the tabs that were closed, back, and
// the ones still open left exactly as they are, edits and all.
func (s *Server) reopenMovements(path string) (int, error) {
	first := s.Default()
	if !isMovementsName(path) {
		return 0, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	scores, err := first.readScores(path, data, "")
	if len(scores) == 0 {
		return 0, err
	}
	opened, _ := s.openMovements(path, scores, 1, func(next *App) {
		next.adoptSymbols(path, bytes.NewReader(data), "")
	})
	return opened, nil
}

// splitMovements is the two together, for a score that has just been
// opened. The caller does not hold the lock.
func (a *App) splitMovements() (movements, unopened int) {
	a.lock()
	rest := a.takeMovements()
	filename := a.filename
	a.mu.Unlock()
	if len(rest) == 0 {
		return 0, 0
	}
	return 1 + len(rest), a.openMovements(rest, filename)
}

// splittableLocked is how many movements this score holds one under
// another that could be opened one to a tab, where nobody has yet said how
// they want them. The caller holds the lock.
func (a *App) splittableLocked() int {
	if len(a.book) < 2 || a.movementsSettled || a.server == nil || !isMovementsName(a.filename) {
		return 0
	}
	return len(a.book)
}

// openedMovements is what an opening does about the movements of the file
// it has just read, for a page that has tabs to put them in: opens them
// one to a tab where that is the setting, and otherwise says how many
// there are, for the page to ask about — or nothing where they are wanted
// one under another, which is how they already are.
func (a *App) openedMovements(r *http.Request) (movements, unopened, splittable int) {
	if r.URL.Query().Get("tabs") != "1" {
		return 0, 0, 0
	}
	switch MovementsOpen() {
	case "tabs":
		movements, unopened = a.splitMovements()
		return movements, unopened, 0
	case "together":
		a.lock()
		a.movementsSettled = true
		a.mu.Unlock()
		return 0, 0, 0
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return 0, 0, a.splittableLocked()
}

// handleMovements answers how the movements of the file in this score are
// to be shown.
//
//	POST /api/movements?how=tabs      each in a tab of its own
//	POST /api/movements?how=together  one under another here, as they are
//
// It is the answer to a question the page puts, once for each file, where
// the setting is to ask.
func (a *App) handleMovements(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	switch r.URL.Query().Get("how") {
	case "tabs":
		movements, unopened := a.splitMovements()
		writeJSON(w, map[string]any{
			"status": "ok", "movements": movements, "unopened": unopened,
		})
	case "together":
		a.lock()
		a.movementsSettled = true
		a.mu.Unlock()
		writeJSON(w, map[string]any{"status": "ok", "movements": 0})
	default:
		http.Error(w, "movements are shown in \"tabs\" or \"together\"",
			http.StatusBadRequest)
	}
}

// movementSuffix is what tells one movement's file from another's when
// they are saved: " - 02 Kyrie" after the name of the file they came out
// of. Empty for a score that is not a movement. The caller holds the lock.
func (a *App) movementSuffix() string {
	if a.movement == "" {
		return ""
	}
	return fmt.Sprintf(" - %02d %s", a.movementAt, madeFileName(a.movement))
}

// hasMovement says whether a movement of a file is open already.
func (s *Server) hasMovement(filename string, nth int) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, got := range s.sessions {
		got.app.mu.RLock()
		same := got.app.filename == filename && got.app.movementAt == nth
		got.app.mu.RUnlock()
		if same {
			return true
		}
	}
	return false
}

// adopt takes in a score made somewhere else as one of the server's own,
// under a name of its own. It is not filed under its file: several
// movements come out of one, and the file is found by the first of them.
func (s *Server) adopt(app *App) (string, error) {
	token, err := newToken()
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.most > 0 && len(s.sessions) >= s.most {
		if !s.evictOneLocked() {
			return "", fmt.Errorf(
				"there are already %d scores open, and every one of them has "+
					"unsaved changes", len(s.sessions))
		}
	}
	now := time.Now()
	s.sessions[token] = &session{app: app, token: token, used: now, opened: now}
	return token, nil
}

/*
 * Saving a work
 */

// saveWork is a save that writes more than the score it was asked of: the
// movements of a work, in order, into the one file.
type saveWork struct {
	scores []*model.Score
	// symbols is every drawing any of them might use.
	symbols *symbol.Registry
	// apps are the scores that are open, each at the place its music has
	// in scores, and nil at the place of a movement that is not open and
	// was taken from the file as it stands.
	apps []*App
}

type saveWorkKey struct{}

// withWork says a request is the saving of a work, and workOf asks.
func withWork(r *http.Request, w *saveWork) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), saveWorkKey{}, w))
}

func workOf(r *http.Request) *saveWork {
	w, _ := r.Context().Value(saveWorkKey{}).(*saveWork)
	return w
}

// saved says the work is on the disk: nothing in any of its open movements
// is unsaved, and each is the movement its place in the file makes it.
func (w *saveWork) saved() {
	for i, app := range w.apps {
		if app == nil {
			continue
		}
		app.lock()
		app.unsaved = false
		app.movementAt = i + 1
		app.mu.Unlock()
	}
}

// workFor is the work a save to this path has to write, where the score
// being saved is one movement of the .gscore at that path. Nil for every
// other save, which writes the score and nothing else.
//
// The file is the whole work, so saving one movement into it writes them
// all: the ones open in tabs as they stand, edits and all, and the ones
// whose tabs are closed as the file has them. Writing the one movement
// alone would be saving the Kyrie over the Requiem.
//
// The caller does not hold the lock.
func (a *App) workFor(path string) (*saveWork, error) {
	a.mu.RLock()
	mine, at, password := a.filename, a.movementAt, a.password
	a.mu.RUnlock()
	if a.server == nil || at == 0 || !isGscoreName(path) || !sameFile(mine, path) {
		return nil, nil
	}
	return a.server.gatherWork(path, password)
}

// sameFile says two paths name one file.
func sameFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// gatherWork is the movements of the work kept at a path as they are now:
// each from the tab it is open in, and from the file where it is not.
//
// A file that is there and cannot be read is a reason to stop. Its
// movements that are not open are in it and nowhere else, and going on
// without them would write a shorter work over the whole one.
func (s *Server) gatherWork(path, password string) (*saveWork, error) {
	byNth := map[int]*model.Score{}
	symbols := symbol.NewRegistry()
	if data, err := os.ReadFile(path); err == nil {
		disk, reg, err := gscorefmt.ReadAllWithPassword(bytes.NewReader(data), password)
		if len(disk) == 0 {
			return nil, fmt.Errorf("the movements already in %s could not be "+
				"read, so nothing was written over them: %w", filepath.Base(path), err)
		}
		for i, sc := range disk {
			byNth[i+1] = sc
		}
		for _, sym := range symbolsOf(reg) {
			_ = symbols.Add(sym)
		}
	}
	open := map[int]*App{}
	s.mu.RLock()
	for _, got := range s.sessions {
		app := got.app
		app.mu.RLock()
		if sameFile(app.filename, path) && app.movementAt > 0 {
			byNth[app.movementAt] = app.score
			open[app.movementAt] = app
			for _, sym := range symbolsOf(app.symbols) {
				_ = symbols.Add(sym)
			}
		}
		app.mu.RUnlock()
	}
	s.mu.RUnlock()

	places := make([]int, 0, len(byNth))
	for nth := range byNth {
		places = append(places, nth)
	}
	sort.Ints(places)
	work := &saveWork{symbols: symbols}
	for _, nth := range places {
		work.scores = append(work.scores, byNth[nth])
		work.apps = append(work.apps, open[nth])
	}
	if len(work.scores) == 0 {
		return nil, errors.New("there is no movement to save")
	}
	return work, nil
}

// appsOf is the scores these sessions name, in the order given.
func (s *Server) appsOf(tokens []string) ([]*App, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []*App
	seen := map[string]bool{}
	for _, token := range tokens {
		got, ok := s.sessions[token]
		if !ok {
			return nil, fmt.Errorf("no session %s: it was closed", token)
		}
		if seen[token] {
			continue
		}
		seen[token] = true
		out = append(out, got.app)
	}
	return out, nil
}

// handleSaveTogether saves several open scores as the movements of one
// work, in one .gscore, in the order they are named.
//
//	POST /api/savetogether?sessions=a,b,c            asks where
//	POST /api/savetogether?sessions=a,b,c&path=...   writes there
//
// It is a thing chosen and not what saving does: each of them can still be
// saved by itself, as a file of its own, with Save as. Once saved together
// they are the movements of that file, and saving any one of them saves
// the work.
//
// A score that was a movement of the file being written and is not among
// the ones named is no longer in it. It is left open, as a score with no
// file, so that what is in it is not thrown away by being left out.
func (a *App) handleSaveTogether(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	if a.server == nil || !a.local {
		http.Error(w, "saving several scores together is only for gscore "+
			"on this machine", http.StatusForbidden)
		return
	}
	q := r.URL.Query()
	apps, err := a.server.appsOf(splitTokens(q.Get("sessions")))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(apps) < 2 {
		http.Error(w, "saving together takes two scores or more",
			http.StatusBadRequest)
		return
	}
	work := &saveWork{symbols: symbol.NewRegistry(), apps: apps}
	for _, app := range apps {
		app.mu.RLock()
		work.scores = append(work.scores, app.score)
		for _, sym := range symbolsOf(app.symbols) {
			_ = work.symbols.Add(sym)
		}
		app.mu.RUnlock()
	}

	path := q.Get("path")
	if path == "" {
		// Named for the file the first of them came out of, or for what
		// it is called.
		first := apps[0]
		first.mu.RLock()
		suggested := "untitled"
		if first.filename != "" {
			base := filepath.Base(first.filename)
			suggested = strings.TrimSuffix(base, filepath.Ext(base))
		} else if t := strings.TrimSpace(first.score.Identity.Title); t != "" {
			suggested = madeFileName(t)
		}
		first.mu.RUnlock()
		var ok bool
		if path, ok = a.askSavePath(w, suggested+".gscore"); !ok {
			return
		}
	}
	path = asGscore(path)

	if err := a.writeFile(path, withWork(r, work)); err != nil {
		http.Error(w, err.Error(), statusFor(err))
		return
	}

	a.mu.RLock()
	password := a.password
	a.mu.RUnlock()
	among := map[*App]bool{}
	for i, app := range apps {
		among[app] = true
		app.lock()
		app.filename = path
		app.movement, app.movementAt = movementTitle(app.score, i+1), i+1
		app.unsaved = false
		app.password = password
		app.mu.Unlock()
	}
	// Whatever else was a movement of that file is not one now.
	for _, other := range a.server.Apps() {
		if among[other] {
			continue
		}
		other.lock()
		if sameFile(other.filename, path) {
			other.filename = ""
			other.movement, other.movementAt = "", 0
			other.unsaved = true
		}
		other.mu.Unlock()
	}
	a.remember(path)
	writeJSON(w, map[string]any{"status": "ok", "path": path, "movements": len(apps)})
}

// splitTokens is a list of sessions as it is written in a request.
func splitTokens(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' })
}
