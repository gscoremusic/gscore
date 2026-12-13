/*
 * tovoice.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Moving notes from one line of music to another.
 *
 * The voice buttons chose the line the next note is written on, and nothing
 * else: with a note of the second voice picked up, pressing 1 lit the button
 * and left the note where it was — "I expect it to change to voice 1". A
 * note written in the wrong voice could only be deleted and written again.
 */

package app

import (
	"net/http"
	"sort"
	"strconv"

	"github.com/stricaud/gscore/internal/model"
)

// handleToVoice moves the notes picked up to another line of the same staff,
// at the same place in the bar.
//
// Where it goes in the other line:
//
//   - over rests, it takes their place, and what is left of them stays;
//   - on a note or chord of the same length that starts with it, its
//     pitches join that chord;
//   - past the end of that line, it is written there, with rests to reach
//     it.
//
// Anything else — notes there already that do not line up with it — is
// refused for that note, which is left where it was. Where it came from a
// rest of its length is left behind, so nothing after it moves; a second,
// third or fourth line left with nothing but rests is taken away, as
// deleting its last note would.
func (a *App) handleToVoice(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	to, err := strconv.Atoi(q.Get("to"))
	if err != nil || to < 0 || to >= maxVoices {
		http.Error(w, "to is the voice, 0 to 3", http.StatusBadRequest)
		return
	}
	targets, err := parseTargets(q.Get("sel"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	a.lock()
	defer a.mu.Unlock()

	// Last first within each line, so that taking one note out of a line
	// leaves the places of the ones before it as they were. A note leaves a
	// rest behind it and so never renumbers its own line anyway; but the
	// line it lands in is renumbered, and that may be the line another note
	// is still waiting in.
	sort.SliceStable(targets, func(i, j int) bool {
		a, b := targets[i], targets[j]
		if a.part != b.part {
			return a.part < b.part
		}
		if a.measure != b.measure {
			return a.measure < b.measure
		}
		if a.voice != b.voice {
			return a.voice < b.voice
		}
		return a.index > b.index
	})

	moved, refused := 0, ""
	type barOf struct{ part, measure int }
	touched := map[barOf]bool{}
	where := map[string]int{}
	for _, t := range targets {
		if t.isGrace() || t.voice == to {
			continue
		}
		_, m, err := a.locate(t.part, t.measure)
		if err != nil {
			continue
		}
		if t.voice >= len(m.Voices) || m.Voices[t.voice] == nil {
			continue
		}
		from := m.Voices[t.voice]
		if t.index < 0 || t.index >= len(from.Elements) {
			continue
		}
		el := from.Elements[t.index]
		if _, isRest := el.(*model.Rest); isRest {
			continue // a rest is the absence of a note, and there is one in every line
		}
		if mk := marksOfElement(el); mk != nil && mk.Tuplet != nil {
			refused = "a note of a tuplet moves with its group, not on its own"
			continue
		}
		at := onsetIn(from, t.index)
		into, err := voiceForWriting(m, to)
		if err != nil {
			continue
		}
		idx, err := placeInVoice(into, at, el)
		if err != nil {
			refused = err.Error()
			continue
		}
		from.Elements[t.index] = &model.Rest{Dur: el.Duration()}
		moved++
		touched[barOf{t.part, t.measure}] = true
		where["part"], where["measure"], where["index"] = t.part, t.measure, idx
	}
	for b := range touched {
		_, m, err := a.locate(b.part, b.measure)
		if err != nil {
			continue
		}
		// A line other than the first left with nothing but rests in it is
		// not a line any more.
		for v := 1; v < len(m.Voices); v++ {
			if m.Voices[v] != nil && onlyRests(m.Voices[v]) {
				m.Voices[v].Elements = nil
			}
		}
		tidyVoices(m)
	}
	if moved == 0 {
		if refused == "" {
			refused = "there is no note there to move"
		}
		http.Error(w, refused, http.StatusBadRequest)
		return
	}
	out := map[string]any{"moved": moved, "voice": to}
	if len(where) > 0 {
		out["part"], out["measure"], out["index"] = where["part"], where["measure"], where["index"]
	}
	if refused != "" {
		out["refused"] = refused
	}
	writeJSON(w, out)
}

// onsetIn is where in its bar the element at index i of a line begins.
func onsetIn(v *model.Voice, i int) model.Duration {
	at := model.Duration{Num: 0, Den: 1}
	for _, el := range v.Elements[:i] {
		at = at.Add(timeOf(el)).Reduced()
	}
	return at
}

// timeOf is how long an element sounds: its value, or its share of a tuplet.
func timeOf(el model.Element) model.Duration {
	d := el.Duration()
	if mk := marksOfElement(el); mk != nil && mk.Tuplet != nil && mk.Tuplet.Actual > 0 {
		d = d.Scale(mk.Tuplet.Normal, mk.Tuplet.Actual)
	}
	return d.Reduced()
}

// onlyRests says a line holds no note.
func onlyRests(v *model.Voice) bool {
	for _, el := range v.Elements {
		if _, ok := el.(*model.Rest); !ok {
			return false
		}
	}
	return true
}

// placeInVoice writes el into the line at the time given, and says at which
// index it now stands.
func placeInVoice(v *model.Voice, at model.Duration, el model.Element) (int, error) {
	d := timeOf(el)
	end := onsetIn(v, len(v.Elements))

	// Past the end of the line: rests up to it, then the note.
	if end.Cmp(at) <= 0 {
		gap, left := restsFor(at.Sub(end))
		if !left.IsZero() {
			return 0, editError("the time before it cannot be written as rests")
		}
		v.Elements = append(v.Elements, gap...)
		v.Elements = append(v.Elements, el)
		return len(v.Elements) - 1, nil
	}

	// A rest the note starts partway through is cut in two there, so that
	// something starts where the note does.
	k := 0
	for o := (model.Duration{Num: 0, Den: 1}); k < len(v.Elements); k++ {
		next := o.Add(timeOf(v.Elements[k])).Reduced()
		if o.Cmp(at) == 0 {
			break
		}
		if o.Cmp(at) < 0 && next.Cmp(at) > 0 {
			rest, ok := v.Elements[k].(*model.Rest)
			if !ok || rest.Marks.Tuplet != nil {
				return 0, editError("that line has a note sounding there already")
			}
			before, l1 := restsFor(at.Sub(o))
			after, l2 := restsFor(next.Sub(at))
			if !l1.IsZero() || !l2.IsZero() {
				return 0, editError("the rest there cannot be split")
			}
			k += len(before)
			v.Elements = splice(v.Elements, k-len(before), 1, append(before, after...))
			break
		}
		o = next
	}

	// On a note or chord of the same length: one chord.
	if host := v.Elements[k]; timeOf(host).Cmp(d) == 0 {
		if merged, ok := joinChord(host, el); ok {
			v.Elements[k] = merged
			return k, nil
		}
	}

	// Over rests: take their place, and keep what is left of the last.
	covered := model.Duration{Num: 0, Den: 1}
	n := 0
	for k+n < len(v.Elements) && covered.Cmp(d) < 0 {
		rest, ok := v.Elements[k+n].(*model.Rest)
		if !ok || rest.Marks.Tuplet != nil {
			return 0, editError("that line has notes there already")
		}
		covered = covered.Add(timeOf(rest)).Reduced()
		n++
	}
	var tail []model.Element
	if covered.Cmp(d) > 0 {
		var left model.Duration
		tail, left = restsFor(covered.Sub(d))
		if !left.IsZero() {
			return 0, editError("the rest there cannot be split")
		}
	}
	// The line ran out before the note did: it now ends with it.
	v.Elements = splice(v.Elements, k, n, append([]model.Element{el}, tail...))
	return k, nil
}

// splice replaces n elements from i with the ones given.
func splice(els []model.Element, i, n int, with []model.Element) []model.Element {
	out := append([]model.Element{}, els[:i]...)
	out = append(out, with...)
	return append(out, els[i+n:]...)
}

// joinChord puts the pitches of el into host, a note or chord of the same
// length, and keeps host's marks: the line it lands in already says how the
// chord is played.
func joinChord(host, el model.Element) (model.Element, bool) {
	heads := func(e model.Element) []*model.Note {
		switch x := e.(type) {
		case *model.Note:
			n := *x
			n.Marks = model.Marks{}
			return []*model.Note{&n}
		case *model.Chord:
			return x.Notes
		}
		return nil
	}
	var c *model.Chord
	switch h := host.(type) {
	case *model.Note:
		c = &model.Chord{Dur: h.Dur, Marks: h.Marks, Notes: heads(h)}
	case *model.Chord:
		c = h
	default:
		return nil, false
	}
	for _, n := range heads(el) {
		dup := false
		for _, have := range c.Notes {
			if have.Pitch == n.Pitch {
				dup = true
				break
			}
		}
		if !dup {
			c.Notes = append(c.Notes, n)
		}
	}
	sort.SliceStable(c.Notes, func(i, j int) bool {
		return c.Notes[i].Pitch.MIDI() < c.Notes[j].Pitch.MIDI()
	})
	return c, true
}
