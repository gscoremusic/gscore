/*
 * clef.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A clef written into the music.
 *
 * Not the staff's own clef, which says how the whole part is read and is set
 * in Score setup: this is the sign a player meets partway through — a cello
 * climbing into the tenor clef for a phrase and dropping back, a pianist's
 * left hand going up into the treble for a page — and it is written where
 * the change happens, which is as often in the middle of a bar as at the
 * start of one.
 *
 * The model has carried both for a long time: Measure.Clef for a change at a
 * barline and Marks.Clef for one inside a bar, and the engraver draws each
 * where it belongs. Nothing could write either, so a part that needed a
 * second clef could only be read into gscore, never typed.
 */

package app

import (
	"net/http"
	"strconv"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/render/svg"
)

// handleClef writes a change of clef at the cursor, or takes one away.
func (a *App) handleClef(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	want := q.Get("clef")
	clef, ok := clefByStringName(want)
	if !ok && want != "none" {
		http.Error(w, "unknown clef "+want, http.StatusBadRequest)
		return
	}

	// Where the cursor is. A selection names the element it is on; without
	// one the bar is enough, and the change goes at its head.
	part, measure, index, voice := 0, 0, 0, 0
	if sel := q.Get("sel"); sel != "" {
		targets, err := parseTargets(sel)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		t := targets[0]
		part, measure, index, voice = t.part, t.measure, t.index, t.voice
	} else {
		part, _ = strconv.Atoi(q.Get("part"))
		measure, _ = strconv.Atoi(q.Get("measure"))
		voice = voiceParam(q)
		// "at" counts the elements written so far, so the element the
		// cursor is on is the one before it.
		if at, err := strconv.Atoi(q.Get("at")); err == nil && at > 0 {
			index = at - 1
		}
	}

	a.lock()
	defer a.mu.Unlock()

	p, m, err := a.locate(part, measure)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Which staves: this one, or every staff of the player it belongs to —
	// both hands of a piano. The others take the change at the head of
	// the same bar, since a place inside a bar is a note of this staff's.
	staves, others := []*model.Part{p}, []int{}
	if q.Get("staves") == "instrument" {
		for _, i := range a.score.PlayerStaves(part) {
			if o := a.score.Parts[i]; o != p {
				staves, others = append(staves, o), append(others, i)
			}
		}
	}
	// What becomes of the notes already written: the same pitches, moved
	// on the staff, or the same lines and spaces, read anew. See
	// model.Part.Reclef.
	keepLines := q.Get("notes") == "lines"
	type before struct {
		clefs map[*model.Pitch]model.Clef
		staff model.Clef
	}
	was := make([]before, len(staves))
	for i, sp := range staves {
		was[i] = before{sp.ClefsOfNotes(), sp.Clef}
	}

	where, err := a.writeClef(p, m, measure, voice, index, want, clef,
		q.Get("head") == "1", q.Get("sel") != "")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	for k, i := range others {
		if _, om, err := a.locate(i, measure); err == nil {
			// A staff with nothing to change there is left as it is.
			a.writeClef(staves[k+1], om, measure, 0, 0, want, clef, false, false)
		}
	}
	for i, sp := range staves {
		sp.Reclef(was[i].clefs, was[i].staff, keepLines)
	}
	writeJSON(w, map[string]any{"changed": len(staves), "where": where})
}

// writeClef writes a clef on one staff at a spot, or takes one away when
// want is "none", and says where it went: "staff", "measure", "note" or
// "removed".
func (a *App) writeClef(p *model.Part, m *model.Measure, measure, voice, index int,
	want string, clef model.Clef, head, sel bool) (string, error) {
	if index < 0 {
		index = 0
	}
	// The line of music the cursor is on. A clef written mid-bar is written
	// on a note, and which note is a question about the line it is in.
	line := lineOf(m, voice)
	if len(line.Elements) == 0 {
		index = 0
	} else if index >= len(line.Elements) {
		index = len(line.Elements) - 1
	}

	if want == "none" {
		// One sign, where the one clicked is named: the change at the head
		// of the bar (head=1), or the one written on a note (sel). Two in
		// one bar are two signs, and taking one away left the other gone
		// as well.
		if head || sel {
			gone := false
			if head && m.Clef != nil {
				m.Clef, gone = nil, true
			}
			if sel && index < len(line.Elements) {
				if mk := marksOfElement(line.Elements[index]); mk != nil && mk.Clef != nil {
					mk.Clef, gone = nil, true
				}
			}
			if !gone {
				return "", editError("there is no clef change there")
			}
			return "removed", nil
		}
		gone := false
		if m.Clef != nil {
			m.Clef, gone = nil, true
		}
		// Every line of music in the bar: taking a clef away takes away
		// the one that is there, whichever line somebody wrote it on.
		for _, v := range m.Voices {
			if v == nil {
				continue
			}
			for _, el := range v.Elements {
				if mk := marksOfElement(el); mk != nil && mk.Clef != nil {
					mk.Clef, gone = nil, true
				}
			}
		}
		if !gone {
			return "", editError("there is no clef change in that bar")
		}
		return "removed", nil
	}

	// A clef that changes nothing is a sign nobody can act on, so it is not
	// written: asking for the clef the staff is already read in at that
	// point takes away whatever change was there instead.
	if index == 0 && measure == 0 {
		// The head of the piece is the staff's own clef. Written here as
		// well so that the one window can do both, rather than sending
		// somebody to another one for the first bar.
		p.Clef = clef
		return "staff", nil
	}

	where := "measure"
	if index == 0 {
		// At the head of a bar the sign is drawn at the barline, which is
		// where a reader looks for it.
		if a.clefInForce(p, measure, voice, 0) == clef {
			m.Clef = nil
		} else {
			c := clef
			m.Clef = &c
		}
	} else {
		el := line.Elements[index]
		mk := marksOfElement(el)
		if mk == nil {
			return "", editError("a clef cannot be written on that")
		}
		if a.clefInForce(p, measure, voice, index) == clef {
			mk.Clef = nil
		} else {
			c := clef
			mk.Clef = &c
		}
		where = "note"
	}
	return where, nil
}

// clefInForce is what the staff is read in just before this spot: its own
// clef, and then every change written before it.
func (a *App) clefInForce(p *model.Part, measure, voice, index int) model.Clef {
	c := p.Clef
	for i := 0; i <= measure && i < len(p.Measures); i++ {
		m := p.Measures[i]
		if m.Clef != nil {
			c = *m.Clef
		}
		if len(m.Voices) == 0 {
			continue
		}
		for j, el := range lineOf(m, voice).Elements {
			if i == measure && j >= index {
				break
			}
			if mk := marksOfElement(el); mk != nil && mk.Clef != nil {
				c = *mk.Clef
			}
		}
	}
	return c
}

// clefChoice is a clef as the picker offers it: the word it is asked for
// by, what it is called, and the row it is drawn in.
type clefChoice struct {
	Value string `json:"value"`
	Name  string `json:"name"`
	Group string `json:"group"`
}

// clefGroups are the picker's rows, by the sign the clefs are drawn with.
var clefGroups = map[model.ClefSign]string{
	model.SignG: "Treble clefs", model.SignC: "Alto clefs", model.SignF: "Bass clefs",
	model.SignPercussion: "Other clefs", model.SignPercussionBox: "Other clefs",
	model.SignNone: "Other clefs",
}

// handleClefs lists the clefs there are to pick, in the order they are
// offered, and how many staves the player reading staff part has: two for
// a piano, which the change can be made on together.
func (a *App) handleClefs(w http.ResponseWriter, r *http.Request) {
	var out []clefChoice
	for _, c := range model.Clefs() {
		out = append(out, clefChoice{Value: c.String(), Name: c.Name(), Group: clefGroups[c.Sign()]})
	}
	part, _ := strconv.Atoi(r.URL.Query().Get("part"))
	staves := 1
	a.mu.RLock()
	if part >= 0 && part < len(a.score.Parts) {
		staves = len(a.score.PlayerStaves(part))
	}
	a.mu.RUnlock()
	writeJSON(w, map[string]any{"clefs": out, "staves": staves})
}

// handleClefBarSVG draws the bar the cursor is in, alone, under a clef: the
// one asked for, or the one it is read in now. The picker shows the two
// side by side, so what a clef does to the music is seen before it is
// chosen: the notes keeping their pitches and moving on the staff, or
// keeping their lines and changing pitch (notes=lines).
func (a *App) handleClefBarSVG(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	partIdx, _ := strconv.Atoi(q.Get("part"))
	at, _ := strconv.Atoi(q.Get("measure"))

	a.mu.RLock()
	if partIdx < 0 || partIdx >= len(a.score.Parts) {
		a.mu.RUnlock()
		http.Error(w, "no such staff", http.StatusBadRequest)
		return
	}
	src := a.score.Parts[partIdx]
	clef := src.ClefAt(at)
	bar := &model.Measure{Voices: []*model.Voice{{}}}
	if at >= 0 && at < len(src.Measures) {
		bar = src.Measures[at].Clone()
	}
	part := &model.Part{
		Clef: clef, Key: src.KeyAt(at), Time: src.TimeAt(at),
		StaffLines: src.StaffLines, Measures: []*model.Measure{bar},
	}
	a.mu.RUnlock()

	// The bar's own signs are the staff's here: it is the first bar of
	// this little score, and a clef, key or meter written on it would be
	// drawn as a change from nothing.
	bar.Clef, bar.Key, bar.Time = nil, nil, nil
	// Under the clef asked for, with the notes moved the way they will be:
	// the same pitches, or the same lines.
	if c, ok := clefByStringName(q.Get("clef")); ok {
		before, was := part.ClefsOfNotes(), part.Clef
		part.Clef = c
		part.Reclef(before, was, q.Get("notes") == "lines")
	}
	bar.RightBarline = model.BarFinal
	s := &model.Score{Parts: []*model.Part{part}}

	opt := engrave.DefaultOptions()
	opt.Mode = engrave.Strip
	opt.ShowTitle = false
	opt.HideTimeSignature = true
	opt.Spacings.Margin = 0.6
	opt.Spacings.MarginY = 2.9
	lay := engrave.Engrave(s, opt)

	ropt := svg.DefaultOptions()
	ropt.StaffSpace = 9
	ropt.EmbedFont = false
	ropt.Scope = "clefbar"
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-store")
	if err := svg.Render(w, lay, ropt); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
