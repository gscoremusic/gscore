/*
 * keysig.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2001-2005 Sebastien Tricaud
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/render/svg"
)

// Key signatures are chosen by looking at them.
//
// gscore 0.0.9 did this already: 0.0.9's pixmaps holds treble_A_flat.xpm,
// treble_G_sharp.xpm and the rest — a hand-drawn staff per key, so the user
// picked the signature they could see rather than a name they had to decode.
// It was the right idea, taken from how Sibelius does it.
//
// The pictures no longer have to be drawn by hand. The engraver already knows
// where a key signature's accidentals belong on any clef, so each one is
// rendered on demand, at any size, for clefs the original never had pictures
// for.

// keyNames gives the major and minor key for each position on the circle of
// fifths, for the label beneath each picture.
var keyNames = map[int][2]string{
	-7: {"C♭", "A♭m"}, -6: {"G♭", "E♭m"}, -5: {"D♭", "B♭m"}, -4: {"A♭", "Fm"},
	-3: {"E♭", "Cm"}, -2: {"B♭", "Gm"}, -1: {"F", "Dm"}, 0: {"C", "Am"},
	1: {"G", "Em"}, 2: {"D", "Bm"}, 3: {"A", "F♯m"}, 4: {"E", "C♯m"},
	5: {"B", "G♯m"}, 6: {"F♯", "D♯m"}, 7: {"C♯", "A♯m"},
}

type keyOption struct {
	Fifths int    `json:"fifths"`
	Major  string `json:"major"`
	Minor  string `json:"minor"`
}

// handleKeySignatures lists the fifteen key signatures for the picker.
func (a *App) handleKeySignatures(w http.ResponseWriter, r *http.Request) {
	out := make([]keyOption, 0, 15)
	for f := -7; f <= 7; f++ {
		n := keyNames[f]
		out = append(out, keyOption{Fifths: f, Major: n[0], Minor: n[1]})
	}
	writeJSON(w, out)
}

// handleKeySigSVG draws one key signature on a short staff: the modern
// equivalent of treble_G_sharp.xpm, generated rather than drawn.
func (a *App) handleKeySigSVG(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	fifths, _ := strconv.Atoi(q.Get("fifths"))
	if fifths < -7 {
		fifths = -7
	}
	if fifths > 7 {
		fifths = 7
	}
	clef := model.Treble
	if c, ok := clefByStringName(q.Get("clef")); ok {
		clef = c
	}
	space := 7.0
	if v, err := strconv.ParseFloat(q.Get("space"), 64); err == nil && v >= 3 && v <= 30 {
		space = v
	}

	// A one-measure score with nothing in it draws the clef and the signature
	// and stops, which is exactly the picture wanted.
	part := &model.Part{
		Clef:     clef,
		Key:      model.KeySignature{Fifths: fifths, Mode: model.Major},
		Time:     model.TimeSignature{Beats: 4, BeatValue: 4, Symbol: model.TimeNumeric},
		Measures: nil,
	}

	// Coming from another key, the picture is of the change rather than of
	// the signature: the naturals that cancel what is no longer sharp or
	// flat, and then the accidentals of the new key. That is what will be
	// printed at that bar, and a picker that showed only the new signature
	// was not showing the naturals at all — which are the whole difference
	// between "the key is now F" and "the key changes to F here".
	change := false
	if v := q.Get("from"); v != "" {
		if from, err := strconv.Atoi(v); err == nil && from >= -7 && from <= 7 && from != fifths {
			part.Key = model.KeySignature{Fifths: from, Mode: model.Major}
			to := model.KeySignature{Fifths: fifths, Mode: model.Major}
			// The change goes in the second bar, because a signature on the
			// first one is the head of the system and is drawn there instead
			// — which is the one place a key change is never drawn as a
			// change. The bar in front of it is empty and squeezed to
			// nothing by the spacing below.
			part.Measures = []*model.Measure{
				{Voices: []*model.Voice{{}}, RightBarline: model.BarNone},
				{Voices: []*model.Voice{{}}, Key: &to, RightBarline: model.BarNone},
			}
			change = true
		}
	}
	s := &model.Score{Parts: []*model.Part{part}}

	opt := engrave.DefaultOptions()
	opt.Mode = engrave.Strip
	opt.ShowTitle = false
	opt.HideTimeSignature = true
	// The key the change comes from is not drawn again beside it; the bar
	// before it on the real page is where that belongs.
	opt.HideKeySignature = change
	if change {
		// An empty bar is given room for the note somebody might write in
		// it. There is nobody, and the room would be a gap between the clef
		// and the change it is illustrating.
		opt.Spacings.NoteBase = 0.1
		opt.Spacings.BetweenMeasures = 0.1
		opt.Spacings.AfterBarline = 0.1
	}
	// A clef is not confined to the staff: a treble clef curls about two and a
	// half spaces above the top line and the same below the bottom one. A
	// margin tight to the staff lines cuts both ends off, which is what the
	// picture is mostly made of. Sideways there is nothing to clear, so the
	// border stays narrow there and the picture does not swim in white.
	opt.Spacings.Margin = 0.6
	opt.Spacings.MarginY = 2.9
	opt.LineWidth = 0
	lay := engrave.Engrave(s, opt)

	ropt := svg.DefaultOptions()
	ropt.StaffSpace = space
	ropt.EmbedFont = false
	// Put straight into the page beside the score, so its stylesheet is
	// kept to itself: an inline <svg> hands its rules to the whole page,
	// and these are drawn at the picker's own size.
	ropt.Scope = "keysig"

	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "max-age=3600")
	if err := svg.Render(w, lay, ropt); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// handleSetKey changes a part's key signature from the picker.
func (a *App) handleSetKey(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	part, _ := strconv.Atoi(q.Get("part"))
	fifths, _ := strconv.Atoi(q.Get("fifths"))
	if fifths < -7 || fifths > 7 {
		http.Error(w, "fifths out of range", http.StatusBadRequest)
		return
	}

	a.lock()
	defer a.mu.Unlock()
	if part < 0 || part >= len(a.score.Parts) {
		http.Error(w, "no such part", http.StatusBadRequest)
		return
	}
	// The key belongs to the piece, so it is set on every staff — but not as
	// the same number of sharps on each. A part for an instrument in E-flat
	// is written a major sixth up, and its signature with it, so each staff
	// gets the signature its own player reads for the key that was asked for.
	// That is the whole point of knowing a part's transposition.
	//
	// What arrives is the signature as it is drawn on the staff it was asked
	// for, and not the key of the piece. That is the rule everything else
	// here follows — see concert.go: what is clicked is what is seen, and it
	// is turned into what is stored on the way in — and the picker is a
	// picture of one staff, drawn in that staff's clef, opened on what that
	// staff already reads. Taken for the key of the piece instead, asking an
	// alto saxophone for one sharp wrote four on it: the one that was asked
	// for, and the three the instrument adds.
	//
	// A staff showing concert pitch is already showing the key of the piece,
	// so there is nothing to undo there.
	asked := model.KeySignature{Fifths: fifths}
	if !a.concert {
		asked = a.score.Parts[part].Transpose.Sounding(asked)
	}

	// A key given for a measure past the first changes key there and leaves
	// what came before alone, which is how a piece modulates. Given for the
	// first measure, it is simply what the piece is in.
	at, atErr := strconv.Atoi(q.Get("at"))

	// Taking a change away again. A key written in the middle of a piece is
	// as easy to change your mind about as to write, and without this the
	// only way back was to set it to whatever was in force before it and
	// hope the reader noticed they cancelled out.
	if q.Get("remove") == "1" {
		if atErr != nil || at <= 0 {
			http.Error(w, "there is no key change at the start to remove",
				http.StatusBadRequest)
			return
		}
		removed := 0
		for _, p := range a.score.Parts {
			if at < len(p.Measures) && p.Measures[at].Key != nil {
				p.Measures[at].Key = nil
				removed++
			}
		}
		if removed == 0 {
			http.Error(w, "there is no key change at that bar",
				http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"status": "ok", "removed": removed})
		return
	}

	if atErr != nil || at <= 0 {
		for _, p := range a.score.Parts {
			// A drum staff is in no key: its lines name instruments, and a
			// signature in front of them says nothing anybody can read.
			if p.Unpitched() {
				continue
			}
			p.Key = model.KeySignature{Fifths: p.Transpose.Written(asked).Fifths, Mode: p.Key.Mode}
			// A change written at the very start would be drawn twice.
			if len(p.Measures) > 0 {
				p.Measures[0].Key = nil
			}
		}
		writeJSON(w, map[string]string{"status": "ok", "where": "staff"})
		return
	}
	// A staff that shows another's music holds no measures of its own, so
	// the bar is looked for on the staff that does. Everything else that
	// writes goes through MusicOf for this reason; this did not, and a key
	// asked for from the lower half of a notation-and-tablature pair —
	// which is the half somebody reading the tab is looking at — was
	// refused with "there is no such bar" about a bar plainly on the
	// page in front of them.
	part = a.score.MusicIndex(part)

	// The bar has to exist somewhere, and not necessarily on the staff the
	// picker was opened from.
	//
	// Staves of different lengths are ordinary: a part that stops early, a
	// staff added later, a voice that rests to the end and was never given
	// the bars. Asked against the one staff that happened to be clicked,
	// a key change at a bar plainly on the page was refused with "there is
	// no such measure" — which is true of that staff and false of the
	// music, and reads as the program simply not working. Reported exactly
	// that way.
	longest := 0
	for _, p := range a.score.Parts {
		if p.Unpitched() || p.Mirrors() {
			continue
		}
		if n := len(p.Measures); n > longest {
			longest = n
		}
	}
	if longest == 0 {
		http.Error(w, "there is no staff here that is written in a key",
			http.StatusBadRequest)
		return
	}
	// The blank bar the editor draws past the end is somewhere to click and
	// not yet a bar of the piece. Writing a key there makes it one, exactly
	// as writing a note there does — see openBarForWriting, which is the
	// one place that rule lives.
	if at == longest && a.openBarForWriting(at) {
		longest = at + 1
	}
	if at >= longest {
		http.Error(w, fmt.Sprintf(
			"there is no bar %d: the music is %d bars long",
			at+1, longest), http.StatusBadRequest)
		return
	}
	// What actually happened, which is not the same as what was asked.
	//
	// A key equal to the one already in force is how a change is taken
	// away — and where there was no change to take away it does nothing at
	// all. Reported as "ok" either way, the editor said "E major from
	// measure 9, on every staff" over a page that had not altered, which
	// is indistinguishable from the change being lost somewhere. Reported
	// exactly that way: "I change and I don't see it."
	written, removed, pitched := 0, 0, 0
	for _, p := range a.score.Parts {
		// A mirror is passed over rather than written to: the staff it
		// names holds the music and is in this loop as well.
		if at >= len(p.Measures) || p.Unpitched() || p.Mirrors() {
			continue
		}
		pitched++
		want := p.Transpose.Written(asked).Fifths
		if p.KeyAt(at-1).Fifths == want {
			if p.Measures[at].Key != nil {
				p.Measures[at].Key = nil
				removed++
			}
			continue
		}
		k := model.KeySignature{Fifths: want, Mode: p.KeyAt(at).Mode}
		p.Measures[at].Key = &k
		written++
	}
	if pitched == 0 {
		http.Error(w, "there is no staff here that is written in a key",
			http.StatusBadRequest)
		return
	}
	if written == 0 && removed == 0 {
		http.Error(w, fmt.Sprintf(
			"bar %d is in that key already, so there is nothing to change",
			at+1), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{
		"status": "ok", "where": "measure", "measure": at,
		"written": written, "removed": removed,
	})
}

// handleTimeSigSVG draws one time signature on a fragment of staff.
//
// A picker that shows the meters is better than a box to type one in, for the
// same reason the key signature picker is: you recognise the shape of 6/8
// faster than you decide what to type, and the two with glyphs of their own —
// common time and cut time — have no obvious spelling at all. Somebody typing
// "C" for common time and being told it does not look like 4/4 is the box
// being wrong, not them.
func (a *App) handleTimeSigSVG(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	t, err := parseMeter(q.Get("meter"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	space := 9.0
	if v, err := strconv.ParseFloat(q.Get("space"), 64); err == nil && v >= 3 && v <= 30 {
		space = v
	}

	s := &model.Score{Parts: []*model.Part{{
		Clef: model.Treble, Time: t, Measures: nil,
	}}}

	opt := engrave.DefaultOptions()
	opt.Mode = engrave.Strip
	opt.ShowTitle = false
	// No clef: the picture is about the meter, and a treble clef beside every
	// one of them would be the loudest thing in the picker.
	opt.Spacings.Margin = 0.5
	opt.Spacings.MarginY = 1.2
	opt.Spacings.ClefBefore = 0
	opt.Spacings.ClefAfter = 0
	opt.LineWidth = 0
	lay := engrave.Engrave(s, opt)
	// The clef is drawn by the layout, so it is lifted back out: there is no
	// option for a staff without one and inventing one would be a flag for a
	// picture nothing else asks for.
	lay.Glyphs = dropClefs(lay.Glyphs)

	ropt := svg.DefaultOptions()
	ropt.StaffSpace = space
	ropt.EmbedFont = false
	// Several of these go into the picker at once, and all of them into
	// the page the score is drawn in. Their rules stay on them.
	ropt.Scope = "timesig"

	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "max-age=3600")
	if err := svg.Render(w, lay, ropt); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// dropClefs removes the clef glyphs from a drawing, and shifts what is left
// back to where the clef would have been.
func dropClefs(in []engrave.Glyph) []engrave.Glyph {
	shift := 0.0
	out := in[:0]
	for _, g := range in {
		if strings.HasPrefix(g.Name, "gClef") || strings.HasPrefix(g.Name, "fClef") ||
			strings.HasPrefix(g.Name, "cClef") || strings.HasPrefix(g.Name, "unpitchedPercussionClef") {
			if shift == 0 {
				shift = g.X
			}
			continue
		}
		g.X -= shift
		out = append(out, g)
	}
	return out
}

// handleChordPreview draws one chord symbol as it will be engraved.
//
// The picker shows what you are about to write rather than describing it:
// the same engraver draws the preview and the page, so a symbol that looks
// right in the box looks right on the staff. Typing a name and seeing it
// appear is also the only way to find out what the program makes of "C7#9"
// without writing it into the music first.
func (a *App) handleChordPreview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	space := 10.0
	if v := q.Get("space"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 4 && f <= 30 {
			space = f
		}
	}

	var sym *model.ChordSymbol
	if text := strings.TrimSpace(q.Get("chord")); text != "" {
		sym = parseChordSymbol(text)
	} else {
		sym = &model.ChordSymbol{}
	}
	if q.Get("name") == "0" {
		// The diagram on its own: somebody who wants the fingering and not
		// the letters.
		sym.Root, sym.Quality, sym.Bass, sym.Text = "", "", "", ""
	}
	if f := q.Get("frame"); f != "" {
		sym.Frame = parseChordFrame(f, q.Get("firstfret"), q.Get("barre"))
	}

	// One bar with nothing in it but a rest to hang the symbol on, squeezed
	// as narrow as the symbol allows.
	rest := &model.Rest{Dur: model.Duration{Num: 1, Den: 1}, Hidden: true}
	rest.Chord = sym
	part := &model.Part{
		Clef: model.Treble,
		Time: model.TimeSignature{Beats: 4, BeatValue: 4},
		Measures: []*model.Measure{{
			Voices:       []*model.Voice{{Elements: []model.Element{rest}}},
			RightBarline: model.BarNone,
		}},
	}
	s := &model.Score{Parts: []*model.Part{part}}

	opt := engrave.DefaultOptions()
	opt.Mode = engrave.Strip
	opt.ShowTitle = false
	opt.ShowTempoMark = false
	opt.HideTimeSignature = true
	opt.HideKeySignature = true
	opt.HideClef = true
	opt.WriteAhead = false
	opt.LineWidth = 0
	opt.Spacings.Margin = 0.6
	opt.Spacings.MarginY = 1.2

	ropt := svg.DefaultOptions()
	ropt.StaffSpace = space
	ropt.EmbedFont = false
	// Inline in the page, like the other pictures.
	ropt.Scope = "chord"

	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-store")
	if err := svg.Render(w, engrave.Engrave(s, opt), ropt); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
