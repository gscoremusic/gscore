/*
 * drawing.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
)

// handleDrawing puts a drawing made by hand on a bar, or takes drawings
// away. See model.Drawing.
//
//	op=get     part, measure and index: the drawing, as JSON (GET)
//	op=add     part, measure, and the drawing as JSON in the body
//	op=style   part, measure and index, and in the body the look to give
//	           it: any of the fields below that say how it is drawn
//	op=move    part, measure and index, dx in bars and dy in staff spaces:
//	           the drawing moved that far, every point of it
//	op=remove  part, measure and index: the one drawing
//	op=clear   bars=part:measure,...: every drawing on those bars
func (a *App) handleDrawing(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("op") == "get" {
		a.readDrawing(w, r)
		return
	}
	a.changeDrawing(w, r)
}

// readDrawing answers op=get: one drawing, as the score keeps it, which is
// how the panel learns what the drawing picked up looks like.
func (a *App) readDrawing(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	part, _ := strconv.Atoi(q.Get("part"))
	measure, _ := strconv.Atoi(q.Get("measure"))
	a.mu.RLock()
	defer a.mu.RUnlock()
	d, err := a.drawingAt(part, measure, q.Get("index"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, d)
}

// changeDrawing is every other op, each of which changes the score.
func (a *App) changeDrawing(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	part, _ := strconv.Atoi(q.Get("part"))
	measure, _ := strconv.Atoi(q.Get("measure"))
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	switch q.Get("op") {
	case "move":
		dx, err1 := strconv.ParseFloat(q.Get("dx"), 64)
		dy, err2 := strconv.ParseFloat(q.Get("dy"), 64)
		if err1 != nil || err2 != nil || math.IsNaN(dx) || math.IsNaN(dy) ||
			math.Abs(dx) > 1000 || math.Abs(dy) > 1000 {
			http.Error(w, "how far, across in bars and down in spaces?", http.StatusBadRequest)
			return
		}
		a.lock()
		defer a.mu.Unlock()
		d, err := a.drawingAt(part, measure, q.Get("index"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// One in the margin is measured across in staff spaces, not in
		// bars, and is moved by so many of those.
		if d.Margin {
			across, err := strconv.ParseFloat(q.Get("spaces"), 64)
			if err != nil || math.IsNaN(across) || math.Abs(across) > 1000 {
				http.Error(w, "how far across, in spaces? This drawing is in the margin",
					http.StatusBadRequest)
				return
			}
			dx = across
		}
		for i := range d.Points {
			d.Points[i].X += dx
			d.Points[i].Y += dy
		}
		writeJSON(w, d)
	case "style":
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var look map[string]json.RawMessage
		if err := json.Unmarshal(body, &look); err != nil {
			http.Error(w, "the look could not be read: "+err.Error(), http.StatusBadRequest)
			return
		}
		a.lock()
		defer a.mu.Unlock()
		d, err := a.drawingAt(part, measure, q.Get("index"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		restyled, err := restyle(*d, look)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		*d = restyled
		writeJSON(w, restyled)
	case "add":
		body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var d model.Drawing
		if err := json.Unmarshal(body, &d); err != nil {
			http.Error(w, "the drawing could not be read: "+err.Error(), http.StatusBadRequest)
			return
		}
		if !d.Valid() || !drawingColour(d.Colour) || !drawingColour(d.FillColour) {
			http.Error(w, "not a drawing this version can draw", http.StatusBadRequest)
			return
		}
		a.lock()
		defer a.mu.Unlock()
		_, m, err := a.locate(part, measure)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		m.Drawings = append(m.Drawings, d)
		writeJSON(w, map[string]int{"index": len(m.Drawings) - 1})
	case "remove":
		i, err := strconv.Atoi(q.Get("index"))
		if err != nil {
			http.Error(w, "which drawing?", http.StatusBadRequest)
			return
		}
		a.lock()
		defer a.mu.Unlock()
		_, m, err := a.locate(part, measure)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if i < 0 || i >= len(m.Drawings) {
			http.Error(w, "no such drawing there", http.StatusBadRequest)
			return
		}
		m.Drawings = append(m.Drawings[:i:i], m.Drawings[i+1:]...)
		if len(m.Drawings) == 0 {
			m.Drawings = nil
		}
		writeJSON(w, map[string]int{"removed": 1})
	case "clear":
		a.lock()
		defer a.mu.Unlock()
		n := 0
		for _, it := range strings.Split(q.Get("bars"), ",") {
			f := strings.Split(it, ":")
			if len(f) != 2 {
				continue
			}
			p, err1 := strconv.Atoi(f[0])
			mi, err2 := strconv.Atoi(f[1])
			if err1 != nil || err2 != nil {
				continue
			}
			if _, m, err := a.locate(p, mi); err == nil {
				n += len(m.Drawings)
				m.Drawings = nil
			}
		}
		writeJSON(w, map[string]int{"removed": n})
	default:
		http.Error(w, "add, remove or clear", http.StatusBadRequest)
	}
}

// drawingAt finds one drawing by its bar and its place in the bar's list.
// The caller holds the lock.
func (a *App) drawingAt(part, measure int, index string) (*model.Drawing, error) {
	i, err := strconv.Atoi(index)
	if err != nil {
		return nil, editError("which drawing?")
	}
	_, m, err := a.locate(part, measure)
	if err != nil {
		return nil, err
	}
	if i < 0 || i >= len(m.Drawings) {
		return nil, editError("no such drawing there")
	}
	return &m.Drawings[i], nil
}

// drawingLook is what may be changed about a drawing after it is drawn:
// how it is drawn, and never what or where — that is drawing it again.
var drawingLook = map[string]bool{
	"stroke": true, "taper": true, "thick": true, "arrowStart": true, "arrowEnd": true,
	"fill": true, "fillColour": true, "transparency": true, "colour": true,
	// And of words, what they say and how large: they are still the same
	// words in the same place.
	"text": true, "size": true, "face": true, "italic": true, "align": true,
}

// drawingWords is the part of that look only words have.
var drawingWords = map[string]bool{
	"text": true, "size": true, "face": true, "italic": true, "align": true,
}

// restyle gives a drawing the look asked for, field by field, and says
// why not where the result is not a drawing this version can draw.
func restyle(d model.Drawing, look map[string]json.RawMessage) (model.Drawing, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return d, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return d, err
	}
	for k, v := range look {
		if !drawingLook[k] {
			return d, editError("a drawing's " + k + " is not something to restyle")
		}
		if drawingWords[k] && d.Shape != model.DrawText {
			return d, editError("only words have a " + k)
		}
		fields[k] = v
	}
	raw, err = json.Marshal(fields)
	if err != nil {
		return d, err
	}
	var out model.Drawing
	if err := json.Unmarshal(raw, &out); err != nil {
		return d, editError("not a look a drawing can have: " + err.Error())
	}
	if !out.Valid() || !drawingColour(out.Colour) || !drawingColour(out.FillColour) {
		return d, editError("not a look a drawing can have")
	}
	return out.Clone(), nil
}

// drawingColour says a colour is one a drawing may be: none, or one the
// printed page can print as well as the screen can show.
func drawingColour(c string) bool {
	if c == "" {
		return true
	}
	_, _, _, ok := engrave.RGB(c)
	return ok && strings.HasPrefix(c, "#")
}
