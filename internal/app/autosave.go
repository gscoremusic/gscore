//go:build !js

/*
 * autosave.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

// Autosave: a copy of every score with unsaved changes, kept beside the
// settings, so that work is not lost to a crash, a power cut or an
// application quit without asking.
//
// It is a copy, never the file. What is written here is written every few
// seconds, of work that may never have been saved anywhere, and none of
// that belongs in somebody's file. So the copy lives in a folder of
// gscore's own, and is offered back the next time gscore starts — opened
// as the unsaved work it was, under the file's name, for them to save or
// throw away.
//
// These copies are for work that would otherwise be lost, and go when it
// is saved. The copies kept every half hour, to go back to, are another
// thing and are kept in another folder: see timedcopies.go.
//
// A copy is made when a score has changed since the last one, every few
// seconds and not on every keystroke. It goes when the score is saved, when
// its tab is closed (closing is somebody saying they are done with it), and
// when gscore is quit after being asked about it. Whatever is left in the
// folder when gscore starts is work it was not asked about.
//
// Two copies of gscore can be running at once, and neither may offer the
// other's work back while it is still being done. Each says it is alive by
// rewriting the note beside its copies as it goes, with its process number:
// a copy belongs to a gscore still running when its note is recent and that
// process is there. Both, because a process number is used again once its
// process has gone — and a gscore that has just crashed and been started
// again, which is when the copy is wanted most, finds its old copies at once
// rather than a minute later.
//
// A locked score's copy is locked with the same password: a file kept in the
// clear beside one somebody locked would be the music they locked, readable
// by anybody who looked in the folder.

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	gscorefmt "github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/model"
)

// autosaveEvery is how often scores are looked at for changes to keep.
//
// Often enough that what can be lost is a few notes, and seldom enough that
// a large score being written is not rewritten on every keystroke.
const autosaveEvery = 15 * time.Second

// autosaveAlive is how recent another gscore's note has to be for its
// copies to be its own work in progress rather than work left behind.
const autosaveAlive = 4 * autosaveEvery

// autosaver keeps the copies of one server's scores.
type autosaver struct {
	dir string

	mu   sync.Mutex
	docs map[*App]*autosaved
	// now is the clock, a field so a test can move it.
	now func() time.Time
}

// autosaved is what is known of one score's copy.
type autosaved struct {
	id string
	// gen is the score's count of writes when its copy was made: the copy
	// is current while the count has not moved.
	gen uint64
	// wrote says there is a copy on disk now.
	wrote bool
}

// autosaveNote is what is kept beside a copy, to offer it back by.
type autosaveNote struct {
	// Filename is the file the score was opened from or last saved to,
	// and empty for one never saved: Save writes the recovered work back
	// there.
	Filename string `json:"filename,omitempty"`
	Title    string `json:"title,omitempty"`
	// Saved is when the copy was made.
	Saved time.Time `json:"saved"`
	// Alive is when the gscore that made it last said it was running.
	Alive time.Time `json:"alive"`
	// PID is the process of the gscore that made it.
	PID    int  `json:"pid,omitempty"`
	Locked bool `json:"locked,omitempty"`
}

// autosaveDir is where the copies are kept: beside the settings, and not in
// a cache folder, which a system is free to empty.
func autosaveDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Gscore", "Autosave"), nil
}

func newAutosaver(dir string) *autosaver {
	return &autosaver{dir: dir, docs: map[*App]*autosaved{}, now: time.Now}
}

// startAutosave keeps copies of this server's scores from now on. Only for
// a gscore on this machine: one serving other people keeps nothing of
// theirs on its own disk.
func (s *Server) startAutosave() {
	dir, err := autosaveDir()
	if err != nil {
		return
	}
	s.mu.Lock()
	if s.autosave != nil {
		s.mu.Unlock()
		return
	}
	s.autosave = newAutosaver(dir)
	s.mu.Unlock()
	go func() {
		for range time.Tick(autosaveEvery) {
			s.keepCopies()
			s.keepTimedCopies(time.Now())
		}
	}()
}

func (s *Server) autosaver() *autosaver {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.autosave
}

// keepCopies makes a copy of every score that has changed since its last
// one, and drops the copies of scores that are saved or gone.
func (s *Server) keepCopies() {
	as := s.autosaver()
	if as == nil {
		return
	}
	apps := s.Apps()
	as.mu.Lock()
	defer as.mu.Unlock()
	now := as.now()

	open := map[*App]bool{}
	for _, a := range apps {
		open[a] = true
		got := as.docs[a]
		a.mu.RLock()
		if !a.local {
			a.mu.RUnlock()
			continue
		}
		// Saved, or never changed: nothing here is not on disk. Or changed
		// and still holding nothing — the cursor walked along an empty
		// bar — which is nothing to lose either. See blankBook.
		if !a.unsaved || blankBook(a.book) {
			a.mu.RUnlock()
			if got != nil && got.wrote {
				as.remove(got.id)
				got.wrote = false
			}
			continue
		}
		gen := a.gen.Load()
		if got != nil && got.wrote && got.gen == gen {
			a.mu.RUnlock()
			as.stillAlive(got.id, now)
			continue
		}
		var buf bytes.Buffer
		err := a.writeCopy(&buf)
		note := autosaveNote{
			Filename: a.filename, Title: a.score.Identity.Title,
			Saved: now, Alive: now, PID: os.Getpid(), Locked: a.password != "",
		}
		a.mu.RUnlock()
		if err != nil {
			continue // tried again next time; the last copy, if any, stands
		}
		if got == nil {
			id, err := newCopyID()
			if err != nil {
				continue
			}
			got = &autosaved{id: id}
			as.docs[a] = got
		}
		if as.write(got.id, buf.Bytes(), note) == nil {
			got.gen, got.wrote = gen, true
		}
	}
	// A tab closed is a score somebody is done with.
	for a, got := range as.docs {
		if !open[a] {
			if got.wrote {
				as.remove(got.id)
			}
			delete(as.docs, a)
		}
	}
}

// writeCopy writes the score as a .gscore, every movement of it and its
// drawings, locked if it is. The caller holds the read lock.
func (a *App) writeCopy(w *bytes.Buffer) error {
	book := a.book
	if len(book) == 0 {
		book = []*model.Score{a.score}
	}
	if a.password != "" {
		return gscorefmt.WriteAllEncrypted(w, book, a.symbols, a.password)
	}
	return gscorefmt.WriteAll(w, book, a.symbols)
}

// forgetCopies drops every copy this server is keeping: everything open has
// been asked about, and what was not saved was let go on purpose.
func (s *Server) forgetCopies() {
	as := s.autosaver()
	if as == nil {
		return
	}
	as.mu.Lock()
	defer as.mu.Unlock()
	for a, got := range as.docs {
		if got.wrote {
			as.remove(got.id)
		}
		delete(as.docs, a)
	}
}

func newCopyID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (as *autosaver) path(id, ext string) string {
	return filepath.Join(as.dir, id+ext)
}

// write puts a copy and its note in the folder, each whole or not at all.
// The folder is the person's alone: it holds work they have not saved.
func (as *autosaver) write(id string, data []byte, note autosaveNote) error {
	if err := os.MkdirAll(as.dir, 0o700); err != nil {
		return err
	}
	if err := writeWhole(as.path(id, ".gscore"), data); err != nil {
		return err
	}
	b, err := json.Marshal(note)
	if err != nil {
		return err
	}
	return writeWhole(as.path(id, ".json"), b)
}

// stillAlive says again that the gscore keeping a copy is running.
func (as *autosaver) stillAlive(id string, now time.Time) {
	note, err := as.note(id)
	if err != nil {
		return
	}
	note.Alive, note.PID = now, os.Getpid()
	if b, err := json.Marshal(note); err == nil {
		_ = writeWhole(as.path(id, ".json"), b)
	}
}

func (as *autosaver) remove(id string) {
	os.Remove(as.path(id, ".gscore"))
	os.Remove(as.path(id, ".json"))
}

func (as *autosaver) note(id string) (autosaveNote, error) {
	var note autosaveNote
	b, err := os.ReadFile(as.path(id, ".json"))
	if err != nil {
		return note, err
	}
	err = json.Unmarshal(b, &note)
	return note, err
}

// writeWhole writes a file by way of a temporary one beside it, so that a
// copy cut off half-written leaves the one before it in place.
func writeWhole(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// leftBehind is a copy no running gscore is keeping: work to offer back.
type leftBehind struct {
	ID       string    `json:"id"`
	Filename string    `json:"filename,omitempty"`
	Title    string    `json:"title,omitempty"`
	Saved    time.Time `json:"saved"`
	Locked   bool      `json:"locked,omitempty"`
}

// leftBehind lists the copies in the folder that this gscore is not keeping
// and no other running one is either, the newest first.
func (as *autosaver) leftBehind() []leftBehind {
	entries, err := os.ReadDir(as.dir)
	if err != nil {
		return nil
	}
	mine := map[string]bool{}
	for _, got := range as.docs {
		mine[got.id] = true
	}
	now := as.now()
	var out []leftBehind
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || strings.HasPrefix(id, ".") || mine[id] {
			continue
		}
		note, err := as.note(id)
		if err != nil || now.Sub(note.Alive) < autosaveAlive && processRunning(note.PID) {
			continue
		}
		if _, err := os.Stat(as.path(id, ".gscore")); err != nil {
			continue
		}
		// A copy of an empty score — kept by a gscore from before this
		// knew better — is not work to be offered back. It is let go of
		// instead, so it is not asked about again. A locked copy cannot be
		// looked into, and is offered as it always was.
		if !note.Locked && as.blankCopy(id) {
			as.remove(id)
			continue
		}
		out = append(out, leftBehind{
			ID: id, Filename: note.Filename, Title: note.Title, Saved: note.Saved, Locked: note.Locked,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Saved.After(out[j].Saved) })
	return out
}

// blankCopy says the copy holds an empty score. See blankBook.
func (as *autosaver) blankCopy(id string) bool {
	f, err := os.Open(as.path(id, ".gscore"))
	if err != nil {
		return false
	}
	defer f.Close()
	book, _, err := gscorefmt.ReadAllWithPassword(f, "")
	return err == nil && blankBook(book)
}

// handleRecovery offers back work an earlier gscore left unsaved.
//
//	GET  /api/recovery                      what there is
//	POST /api/recovery?open=<id>            open it, in a score of its own
//	POST /api/recovery?open=<id>&into=<s>   open it in session s, where that
//	                                        is the empty score gscore opened on
//	POST /api/recovery?discard=<id>         throw it away
//
// A locked copy wants its password, in the same header a locked file does.
func (s *Server) handleRecovery(w http.ResponseWriter, r *http.Request) {
	as := s.autosaver()
	if as == nil {
		writeJSON(w, map[string]any{"scores": []leftBehind{}})
		return
	}
	if r.Method == http.MethodGet {
		as.mu.Lock()
		list := as.leftBehind()
		as.mu.Unlock()
		if list == nil {
			list = []leftBehind{}
		}
		writeJSON(w, map[string]any{"scores": list})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "GET or POST", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	id := q.Get("open")
	if id == "" {
		id = q.Get("discard")
	}
	// Ids are made here, sixteen hex digits; anything else is not one of
	// them and must not be allowed to name a path.
	if !isCopyID(id) {
		http.Error(w, "no such copy", http.StatusNotFound)
		return
	}
	as.mu.Lock()
	offered := false
	for _, lb := range as.leftBehind() {
		if lb.ID == id {
			offered = true
		}
	}
	as.mu.Unlock()
	if !offered {
		http.Error(w, "no such copy: it was opened or thrown away already, or another gscore is keeping it",
			http.StatusNotFound)
		return
	}
	if q.Get("discard") != "" {
		as.remove(id)
		writeJSON(w, map[string]any{"status": "ok"})
		return
	}
	token, err := s.recover(id, q.Get("into"), passwordOf(r))
	if err != nil {
		if passwordTrouble(w, err) {
			return
		}
		http.Error(w, err.Error(), statusFor(err))
		return
	}
	writeJSON(w, map[string]any{"status": "ok", "session": token})
}

func isCopyID(id string) bool {
	if len(id) != 16 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

// recover opens a copy as the unsaved work it was, and keeps it as that
// score's copy until it is saved. It answers the session it is in.
func (s *Server) recover(id, into, password string) (string, error) {
	as := s.autosaver()
	note, err := as.note(id)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(as.path(id, ".gscore"))
	if err != nil {
		return "", err
	}

	var app *App
	token := ""
	if into != "" {
		if got, ok := s.use(into); ok {
			got.mu.RLock()
			empty := got.pristineLocked()
			got.mu.RUnlock()
			if empty {
				app, token = got, into
			}
		}
	}
	if app == nil {
		app, token, err = s.open("")
		if err != nil {
			return "", err
		}
	}
	scores, err := app.readScores("copy.gscore", data, password)
	if len(scores) == 0 {
		if token != into {
			s.close(token)
		}
		if err == nil {
			err = errors.New("the copy holds no score")
		}
		return "", err
	}

	app.lock()
	app.forgetPDF()
	app.setBook(scores, note.Filename, err)
	app.password = password
	app.adoptSymbols("copy.gscore", bytes.NewReader(data), password)
	// What is on screen is not what is in the file: that is the whole
	// reason it was kept.
	app.unsaved = true
	gen := app.gen.Load()
	app.mu.Unlock()

	// Found by its file again, so that opening that file goes to this tab
	// rather than to a second copy beside it.
	if key := documentKey(note.Filename); key != "" {
		s.mu.Lock()
		if _, open := s.byDoc[key]; !open {
			s.byDoc[key] = token
			if got := s.sessions[token]; got != nil {
				got.doc = key
			}
		}
		s.mu.Unlock()
	}

	// The copy goes on being this score's, as it stands, until it is saved.
	as.mu.Lock()
	as.docs[app] = &autosaved{id: id, gen: gen, wrote: true}
	as.mu.Unlock()
	as.stillAlive(id, as.now())
	return token, nil
}
