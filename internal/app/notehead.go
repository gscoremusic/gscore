/*
 * notehead.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"net/http"

	"github.com/stricaud/gscore/internal/model"
)

// Changing the shape a note is drawn with.
//
// The shapes were already there — a drum staff tells a cymbal from a drum by
// giving the one an x and the other an oval, and the file format and the
// engraver have carried Head since. What was missing was any way to ask for
// one: the shape could only arrive from the drum map, so a note that was not
// on a kit could never be anything but an oval.
//
// A dead note is what wanted it. On a tab the x in place of a fret number is
// how a muted string is written, and it is the same note with the same Head
// that a drum staff would draw as a cross — so this is one endpoint and not
// a second, tab-only way of saying the same thing.

// handleNotehead sets the shape of the selected notes.
//
// The shape is called shape and not head, which would read better, because
// notesOf below already takes head: there it is the staff step of one
// notehead of a chord, which is how the editor says "this note of this
// chord and not the others". Two meanings for one word in one request is a
// bug waiting to be written, so the newer of them gives way.
func (a *App) handleNotehead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	// brackets is the other thing a notehead can be given: the brackets
	// round it, on or off, or toggled, whatever its shape. Asked for on its
	// own, the shape is left as it is.
	brackets := q.Get("brackets")
	if brackets != "" && brackets != "1" && brackets != "0" && brackets != "toggle" {
		http.Error(w, "brackets is 1, 0 or toggle", http.StatusBadRequest)
		return
	}
	// run is brackets round the notes picked up as one thing: one pair,
	// opening before the first of them and closing after the last. See
	// model.Note.BracketStart.
	run := q.Get("run")
	if run != "" && run != "1" && run != "0" && run != "toggle" {
		http.Error(w, "run is 1, 0 or toggle", http.StatusBadRequest)
		return
	}
	shape, ok := model.NoteheadKindFromName(q.Get("shape"))
	reshape := q.Get("shape") != ""
	if reshape && !ok || !reshape && brackets == "" && run == "" {
		http.Error(w, "unknown notehead "+q.Get("shape"), http.StatusBadRequest)
		return
	}

	notes, err := a.notesOf(q)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(notes) == 0 {
		http.Error(w, "there is no note there", http.StatusBadRequest)
		return
	}
	// toggle asks for the shape where it is not there, and takes it off
	// where every note picked up has it already: rhythmic slashes go on and
	// come off with the one command, and the notes come back as they were,
	// their pitches having been kept under the slashes all along.
	if reshape && q.Get("toggle") == "1" {
		all := true
		for _, n := range notes {
			if n.Head != shape {
				all = false
				break
			}
		}
		if all {
			shape = model.HeadNormal
		}
	}
	// The brackets toggle the same way: on everywhere unless every note
	// already has them.
	bracketed := brackets == "1"
	if brackets == "toggle" {
		bracketed = false
		for _, n := range notes {
			if !n.Bracketed {
				bracketed = true
				break
			}
		}
	}
	for _, n := range notes {
		if reshape {
			n.Head = shape
		}
		if brackets != "" {
			n.Bracketed = bracketed
		}
	}
	out := map[string]any{"changed": len(notes)}
	if run != "" {
		out["run"] = bracketRun(notes, run)
	}
	if reshape {
		out["shape"] = shape.String()
	}
	if brackets != "" {
		out["brackets"] = bracketed
	}
	writeJSON(w, out)
}

// bracketRun puts one pair of brackets round the notes picked up, or takes
// it off, and says which: how is 1, 0 or toggle.
//
// Round the whole of what is picked up, so the ends are the earliest note
// and the latest, whatever order they were clicked in — and every note of a
// chord that stands at an end, since a chord is one thing to be in brackets
// or out of them. Toggled, a run that is already bracketed end to end has
// its brackets taken off, and anything else is given them.
//
// An end left inside the run by an earlier one is cleared either way: a
// run made longer is one run, not two that share a bracket.
func bracketRun(notes []keyedNote, how string) bool {
	before := func(a, b keyedNote) bool {
		if a.measure != b.measure {
			return a.measure < b.measure
		}
		return a.index < b.index
	}
	first, last := notes[0], notes[0]
	for _, n := range notes[1:] {
		if before(n, first) {
			first = n
		}
		if before(last, n) {
			last = n
		}
	}
	at := func(n, end keyedNote) bool { return n.measure == end.measure && n.index == end.index }

	on := how == "1"
	if how == "toggle" {
		for _, n := range notes {
			if at(n, first) && !n.BracketStart || at(n, last) && !n.BracketStop {
				on = true
				break
			}
		}
	}
	for _, n := range notes {
		n.BracketStart = on && at(n, first)
		n.BracketStop = on && at(n, last)
	}
	return on
}
