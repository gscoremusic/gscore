//go:build !js

/*
 * timedcopies.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

// Autosave: a copy of a changed score, kept every half hour unless that is
// changed, to go back to.
//
// On this machine and not in the score's file. The file is written when
// somebody says Save and not otherwise, and what it holds of its own
// history is the saves they made: a file that also held every half hour of
// every afternoon would be a file that grew whether or not anything in it
// was worth keeping, and would carry all of it to whoever it was sent to.
// So these are kept in a folder of gscore's own beside the settings — see
// timedCopiesDir — one file to a score, and are listed with the versions
// of the score as what they are. See versions.go.
//
// That file is a .gscore like any other: the last copy, with the ones
// before it as its history, written by the writer that writes a score's
// own. A locked score's copies are locked with the same password, for the
// reason its copy of unsaved work is.
//
// Not the copies of unsaved work, which are made every few seconds so
// that nothing is lost and are thrown away once the work is saved. See
// autosave.go.

import (
	"bytes"
	"os"
	"path/filepath"
	"time"

	gscorefmt "github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/gitstore"
	"github.com/stricaud/gscore/internal/model"
)

// timedCopiesKept is how many copies of one score are kept. A history in a
// file is a record and is never shortened; this is a convenience, and one
// that was added to twice an hour for ever would be a folder nobody asked
// for growing without end. A hundred is a working fortnight of them.
const timedCopiesKept = 100

// keepTimedCopies keeps a copy of every score that is due one.
func (s *Server) keepTimedCopies(now time.Time) {
	for _, a := range s.Apps() {
		_, _ = a.keepTimedCopy(now)
	}
}

// keepTimedCopy keeps a copy of the score if it is time, and says whether
// it did.
//
// It is time when the score has changes that are not saved, has had them
// for as long as the setting says, and it is as long since the last copy:
// a score left alone is not copied again, and neither is one that has
// just been saved, which is a version in its own file already. Only a
// score with a file of its own, on this machine. One never saved has
// nothing to be the copies of, and its work is kept by autosave.go.
func (a *App) keepTimedCopy(now time.Time) (bool, error) {
	wait := time.Duration(AutosaveMinutes()) * time.Minute

	a.mu.Lock()
	path, password := a.timedCopiesPath(), a.password
	due := wait > 0 && path != "" && a.unsaved && !blankBook(a.book)
	if due && a.unsavedAt.IsZero() {
		// Unsaved without having been edited here: work offered back
		// after a crash. The wait starts now.
		a.unsavedAt = now
	}
	since := a.unsavedAt
	if a.timedAt.After(since) {
		since = a.timedAt
	}
	due = due && now.Sub(since) >= wait && a.gen.Load() != a.timedGen
	a.mu.Unlock()
	if !due {
		return false, nil
	}

	// The copies there are, to which this is one more; the oldest goes
	// where there are as many as are kept.
	repo := gitstore.New()
	if data, err := os.ReadFile(path); err == nil {
		if had, err := gscorefmt.ReadHistory(data, password); err == nil && had != nil {
			repo = had
		}
	}
	if len(repo.Log()) >= timedCopiesKept {
		if short, err := repo.Last(timedCopiesKept - 1); err == nil {
			repo = short
		}
	}

	a.mu.RLock()
	book := a.book
	if len(book) == 0 {
		book = []*model.Score{a.score}
	}
	gen := a.gen.Load()
	var buf bytes.Buffer
	err := gscorefmt.Save{
		Scores: book, Symbols: a.symbols, Password: password,
		History: repo, Message: autosavedMessage, When: now,
	}.Write(&buf)
	a.mu.RUnlock()
	if err != nil {
		return false, err
	}
	if err := writeTimedCopies(path, buf.Bytes()); err != nil {
		return false, err
	}

	a.mu.Lock()
	a.timedAt, a.timedGen = now, gen
	a.mu.Unlock()
	return true, nil
}

// writeTimedCopies puts the file of a score's copies in its folder, whole
// or not at all, and for nobody else on the machine to read.
func writeTimedCopies(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".copy-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once the rename has happened
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
