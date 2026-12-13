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
	shape, ok := model.NoteheadKindFromName(q.Get("shape"))
	reshape := q.Get("shape") != ""
	if reshape && !ok || !reshape && brackets == "" {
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
	if reshape {
		out["shape"] = shape.String()
	}
	if brackets != "" {
		out["brackets"] = bracketed
	}
	writeJSON(w, out)
}
