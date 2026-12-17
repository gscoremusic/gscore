/*
 * grace.go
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
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/engrave"

	"github.com/stricaud/gscore/internal/model"
)

/*
 * Grace notes, made in the editor.
 *
 * Everything else about them was already here: the model holds them on the
 * note they lean on, the engraver sets them at cue size with their own beams
 * and slur, playback steals the time for them, and the readers bring them in
 * from ABC and from Guitar Pro. The one thing missing was any way to make
 * one. They could be imported and they could be played; they could not be
 * written.
 *
 * The verb is "turn these notes into grace notes", not "add a grace note of
 * such a pitch". That is not a smaller way of doing it, it is the way that
 * fits what is already here. Pitches are entered by the note-entry that
 * exists — click or type a note, and every tool in the editor for choosing
 * accidentals, octaves and durations applies to it — and then the notes are
 * told to lean on the one after them. The alternative, a command carrying a
 * pitch of its own, would be a second way of saying a pitch, with a second
 * set of bugs about clefs and transposing instruments.
 *
 * A grace note takes no time out of the bar — that is what it is — so the
 * bar is one note shorter afterwards. That is not damage: a bar written with
 * an ornament in it was always a bar whose ornament is not counted, and the
 * editor shows the room left over as room to write in.
 */

// handleGrace makes the chosen notes into the grace notes of the note that
// follows them, or takes a group off again.
//
//	POST /api/grace?sel=0:3:1,0:3:2            make these two into grace notes
//	POST /api/grace?sel=0:3:3&grace=none       take the group off that note
//	POST /api/grace?sel=0:3:3&slashed=0        an appoggiatura, not a crush
//	POST /api/grace?sel=0:3:3&slur=1           slur the group to its note
//	POST /api/grace?sel=0:3:3&slur=none        and take that slur away
func (a *App) handleGrace(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()

	switch {
	case q.Get("add") == "1":
		n, err := a.addGrace(q)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]int{"changed": 1, "ord": n})
	case q.Get("grace") == "none":
		n, err := a.clearGrace(q)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]int{"changed": n})
	case q.Has("slur"):
		n, err := a.slurGrace(q, q.Get("slur") != "none")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]int{"changed": n})
	case q.Has("slashed") && !q.Has("make"):
		n, err := a.slashGrace(withoutGrace(q), q.Get("slashed") != "0")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]int{"changed": n})
	default:
		n, err := a.makeGrace(q)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]int{"changed": n})
	}
}

// graceTargets reads the selection and checks it is one run of notes in one
// bar of one staff.
//
// One bar, because a grace note leans on the note after it and "the note
// after it" stops meaning anything once the selection is scattered over the
// score. Saying so is better than taking the first few and leaving the rest
// where they are, which is the shape of edit nobody notices going wrong.
func (a *App) graceTargets(q url.Values) ([]target, error) {
	var targets []target
	if sel := q.Get("sel"); sel != "" {
		var err error
		if targets, err = parseTargets(sel); err != nil {
			return nil, err
		}
	} else {
		// One note, named the way markAt names one: "at" counts from one,
		// because it is a place in the bar as a person counts them.
		part, _ := strconv.Atoi(q.Get("part"))
		meas, _ := strconv.Atoi(q.Get("measure"))
		at, err := strconv.Atoi(q.Get("at"))
		if err != nil || at <= 0 {
			return nil, editError("say which notes, in sel or in at")
		}
		targets = []target{{part: part, measure: meas, index: at - 1}}
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].index < targets[j].index })
	for _, t := range targets[1:] {
		if t.part != targets[0].part || t.measure != targets[0].measure {
			return nil, editError("grace notes and the note they lean on " +
				"belong to one bar of one staff")
		}
	}
	return targets, nil
}

// makeGrace takes the chosen notes out of the voice and hangs them on the
// note written after them.
func (a *App) makeGrace(q url.Values) (int, error) {
	targets, err := a.graceTargets(q)
	if err != nil {
		return 0, err
	}
	a.lock()
	defer a.mu.Unlock()

	if name, ok := a.voicedHere(targets[0].part); ok {
		return 0, errVoicedElsewhere(name)
	}
	_, m, err := a.locate(targets[0].part, targets[0].measure)
	if err != nil {
		return 0, err
	}
	// The line of music the selection names: a grace note leans on the note
	// it was written against, which is a note of that line.
	v := lineOf(m, targets[0].voice)

	// The note they lean on: the one after the last of them. A grace note
	// is written before what it ornaments, so there has to be something
	// after it, and it cannot be a silence.
	last := targets[len(targets)-1].index
	if last+1 >= len(v.Elements) {
		return 0, editError("a grace note leans on the note after it, " +
			"and there is none after this one in the bar")
	}
	carrier := marksOfElement(v.Elements[last+1])
	if carrier == nil {
		return 0, editError("there is nothing after this to lean on")
	}
	if _, isRest := v.Elements[last+1].(*model.Rest); isRest {
		return 0, editError("a grace note cannot lean on a rest")
	}

	var taken []*model.Note
	for _, t := range targets {
		if t.index < 0 || t.index >= len(v.Elements) {
			return 0, editError("there is no note there")
		}
		n, ok := v.Elements[t.index].(*model.Note)
		if !ok {
			// A chord would be several small notes on one stem, which the
			// group has no way to hold: its notes are a sequence, not a
			// stack. Better to say so than to keep one note of the chord
			// and drop the rest without a word.
			return 0, editError("only single notes can be made into grace " +
				"notes, not chords")
		}
		taken = append(taken, n)
	}

	// Out of the voice, back to front, so the indexes of the ones still to
	// go are the indexes they were read at.
	for i := len(targets) - 1; i >= 0; i-- {
		at := targets[i].index
		v.Elements = append(v.Elements[:at], v.Elements[at+1:]...)
	}

	if carrier.Grace == nil {
		// Slashed unless told otherwise: the single small note crushed in
		// before the beat is what "grace note" means to most people asking
		// for one, and the unslashed appoggiatura is the deliberate choice.
		carrier.Grace = &model.GraceGroup{Slashed: q.Get("slashed") != "0"}
	}
	carrier.Grace.Notes = append(carrier.Grace.Notes, taken...)
	return len(taken), nil
}

// clearGrace takes the small notes off the note they lean on.
//
// They go altogether rather than back into the bar as ordinary notes. Put
// back, they would need a duration the bar has no room for, and the bar
// would have to grow or something else would have to give; undo is the way
// back from an edit, and it is already here.
func (a *App) clearGrace(q url.Values) (int, error) {
	marks, err := a.marksOf(q)
	if err != nil {
		return 0, err
	}
	a.lock()
	defer a.mu.Unlock()
	n := 0
	for _, mk := range marks {
		if mk.Grace == nil {
			continue
		}
		mk.Grace = nil
		n++
	}
	if n == 0 {
		return 0, editError("there are no grace notes on that note")
	}
	return n, nil
}

// slashGrace draws the stroke through the stems, or takes it away: the
// difference between a crush played before the beat and an appoggiatura that
// takes its time out of the note it leans on. A player does two different
// things with the two, so it is not a decision about how it looks.
func (a *App) slashGrace(q url.Values, slashed bool) (int, error) {
	marks, err := a.marksOf(q)
	if err != nil {
		return 0, err
	}
	a.lock()
	defer a.mu.Unlock()
	n := 0
	for _, mk := range marks {
		if mk.Grace == nil {
			continue
		}
		mk.Grace.Slashed = slashed
		n++
	}
	if n == 0 {
		return 0, editError("there are no grace notes on that note")
	}
	return n, nil
}

// slurGrace draws the slur from a group of grace notes to the note they
// lean on, or takes it away.
//
// A slur is written between two notes of the voice, and a grace note is not
// one: it hangs off the note after it. So the general slur command, which
// refuses a grace note rather than put the mark on the wrong one, could not
// say the commonest slur there is — the curve from a crushed note into the
// chord it is crushed into. It opens on the first small note and closes on
// the carrier, which is where the engraver looks for it.
//
// The carrier names the group whether it was the carrier or one of its small
// notes that was picked up.
func (a *App) slurGrace(q url.Values, on bool) (int, error) {
	marks, err := a.marksOf(withoutGrace(q))
	if err != nil {
		return 0, err
	}
	a.lock()
	defer a.mu.Unlock()
	n := 0
	for _, mk := range marks {
		if mk.Grace == nil || len(mk.Grace.Notes) == 0 {
			continue
		}
		if on {
			// The close as well as the open, even when the open is there
			// already: a slur read in from a file with its far end lost is
			// a grace note opening a slur that nothing closes, and it runs
			// on across the system. Closing it on its note is the repair.
			first := mk.Grace.Notes[0]
			if first.Marks.SlurStart == 0 {
				first.Marks.SlurStart = 1
			}
			if mk.SlurStop == 0 {
				mk.SlurStop = 1
			}
			n++
			continue
		}
		had := false
		for _, g := range mk.Grace.Notes {
			if g.Marks.SlurStart > 0 {
				g.Marks.SlurStart = 0
				had = true
			}
		}
		if had {
			if mk.SlurStop > 0 {
				mk.SlurStop--
			}
			n++
		}
	}
	if n == 0 {
		if on {
			return 0, editError("there are no grace notes on that note")
		}
		return 0, editError("there is no slur from a grace note there")
	}
	return n, nil
}

// withoutGrace names the notes a selection's grace notes lean on, in place of
// the grace notes themselves.
//
// For the commands that act on a whole group — its slash, its slur — a small
// note picked up is a way of pointing at the group, and the group is kept on
// the note it leans on.
func withoutGrace(q url.Values) url.Values {
	sel := q.Get("sel")
	if sel == "" {
		return q
	}
	items := strings.Split(sel, ",")
	for i, it := range items {
		if f := strings.Split(it, ":"); len(f) > 3 {
			items[i] = strings.Join(f[:3], ":")
		}
	}
	out := url.Values{}
	for k, v := range q {
		out[k] = v
	}
	out.Set("sel", strings.Join(items, ","))
	return out
}

// addGrace hangs one more small note on the note that is picked up.
//
// The other way round from makeGrace, and both are needed. Turning notes
// that are already written into ornaments is the natural gesture when there
// is room in the bar to write them first — but a bar that is already full
// has no room, and a bar that is already full is the usual case when
// somebody is ornamenting music they have just finished. Writing the notes
// there pushed them into the next bar, so the gesture could not even be
// started.
//
// This adds nothing to the voice and so cannot overflow anything. The pitch
// is a staff step, resolved by the part's own clef through the same
// arithmetic a written note goes through: it is not a second way of saying
// a pitch, it is the way the editor already says one. Left unsaid, the new
// note sits a step above the note it leans on, which is the commonest
// ornament there is and is a pitch somebody can then move with the arrows —
// a grace note can be picked up now, which is what makes that an answer.
func (a *App) addGrace(q url.Values) (int, error) {
	targets, err := a.graceTargets(q)
	if err != nil {
		return 0, err
	}
	t := targets[len(targets)-1]
	a.lock()
	defer a.mu.Unlock()

	p, m, err := a.locate(t.part, t.measure)
	if err != nil {
		return 0, err
	}
	v := lineOf(m, t.voice)
	if t.index < 0 || t.index >= len(v.Elements) {
		return 0, editError("there is no note there")
	}
	el := v.Elements[t.index]
	mk := marksOfElement(el)
	if mk == nil {
		return 0, editError("nothing there to lean on")
	}
	if _, isRest := el.(*model.Rest); isRest {
		return 0, editError("a grace note cannot lean on a rest")
	}

	clef := p.ClefAt(t.measure)
	step, hasStep := 0, false
	if val := q.Get("step"); val != "" {
		if step, err = strconv.Atoi(val); err != nil {
			return 0, editError("step is a staff step")
		}
		hasStep = true
	}
	var pitch model.Pitch
	switch {
	case q.Get("pitch") != "":
		got, _, ok := model.ParsePitch(q.Get("pitch"))
		if !ok {
			return 0, editError(q.Get("pitch") + " is not a pitch")
		}
		pitch = a.asWritten(p, got)
	case hasStep:
		pitch = a.asWritten(p, pitchForStep(clef, step))
	default:
		// A step above the note it leans on.
		pitch = a.asWritten(p, pitchForStep(clef, topStepOf(clef, el)+1))
	}

	if mk.Grace == nil {
		mk.Grace = &model.GraceGroup{Slashed: q.Get("slashed") != "0"}
	}
	// The length the pen is set to, where that is a grace note's: an eighth
	// or shorter, beamed by the engraver with as many beams as it has
	// flags, so a group built one note at a time comes out as a group and
	// not as a row of flagged notes. An eighth otherwise — which is how a
	// grace note is usually written — because the pen is a quarter until
	// somebody changes it, and a plain quarter is not what anybody adding
	// an ornament expects to get. A longer one is a length picked up
	// afterwards.
	dur := model.Duration{Num: 1, Den: 8}
	if d, ok := durationNames[q.Get("value")]; ok && d.Cmp(dur) <= 0 {
		dur = d
	}
	mk.Grace.Notes = append(mk.Grace.Notes, &model.Note{Pitch: pitch, Dur: dur})
	return len(mk.Grace.Notes) - 1, nil
}

// topStepOf is the staff step of the highest notehead of an element, which
// is what a grace note is placed above when nobody says where to put it.
func topStepOf(clef model.Clef, el model.Element) int {
	switch e := el.(type) {
	case *model.Note:
		return engrave.StaffStep(clef, e.Pitch)
	case *model.Chord:
		top := 0
		for i, n := range e.Notes {
			if s := engrave.StaffStep(clef, n.Pitch); i == 0 || s > top {
				top = s
			}
		}
		return top
	}
	return 0
}

// handlePairTab puts a tablature under a staff of pitches.
//
//	POST /api/pairtab?part=1&tuning=guitar
//
// What handlePairNotation does, the other way up: somebody who has written
// a guitar part on a staff and wants the tab under it had only "write as
// tablature", which turns the staff into a tab and takes the notation
// away. This adds the second writing and keeps the first, with the music
// held once: see model.PairWithTab.
//
// The tuning is the one asked for, or the instrument's own where the staff
// says what it is, or a guitar's — which is what most tablature is for.
func (a *App) handlePairTab(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	part, err := strconv.Atoi(q.Get("part"))
	if err != nil {
		http.Error(w, "say which staff, as part=", http.StatusBadRequest)
		return
	}
	a.lock()
	defer a.mu.Unlock()
	if part < 0 || part >= len(a.score.Parts) {
		http.Error(w, "no such staff", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(q.Get("tuning"))
	if name == "" {
		name = model.DefaultTuning(a.score.Parts[part].Sound)
	}
	if name == "" {
		name = "guitar"
	}
	tab, ok := model.TuningNamed(name)
	if !ok {
		http.Error(w, "no tuning called "+name+" — /api/tunings lists them",
			http.StatusBadRequest)
		return
	}
	if err := a.score.PairWithTab(part, tab); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{"status": "ok", "at": part + 1, "tuning": name})
}

// handlePairNotation puts a staff of pitches above every staff written as
// tablature alone.
//
// The same thing -notation does when a file is opened, offered from inside
// the editor as well: a Guitar Pro file is tablature and nothing else, and
// finding that out after opening it should not mean quitting and starting
// again with a flag. The work itself is the model's — see
// model.PairWithNotation, which is careful about the numbering that mirrors
// and staff groups are kept in.
func (a *App) handlePairNotation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	a.lock()
	defer a.mu.Unlock()

	n := a.score.PairWithNotation()
	if n == 0 {
		http.Error(w, "there is no tab staff here that is not already "+
			"paired with a staff of pitches", http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]int{"added": n})
}
