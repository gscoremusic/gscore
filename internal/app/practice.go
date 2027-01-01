/*
 * practice.go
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
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/analysis"
	"github.com/stricaud/gscore/internal/model"
)

// A sheet of scales to practise: one for each chord symbol in a score,
// written out for one instrument.
//
// A chart says "Gm7" and the player has to know what to play over it. The
// sheet answers that where it can be read and played: each chord of the
// piece once, in the order they first come, with its scale under it — up
// to the octave in one bar and back down in the next — written as the
// instrument chosen reads it, so an alto saxophone's sheet is a sixth
// higher than the piano's and in its own accidentals.
//
// Which scale goes with which chord is analysis.PracticeScale's business.
// The sheet is a score of its own, opened beside the one it was made from:
// it can be played, looped, printed and changed like any other, and the
// piece it came from is not touched.

// practiceFor is who a practice sheet is written for: what the staff is
// called, what the instrument is called where that is known, what it
// sounds as, the clef it reads and the interval between what it reads and
// what is heard.
type practiceFor struct {
	name      string
	player    string
	sound     string
	program   model.Instrument
	clef      model.Clef
	transpose model.Transposition
}

// practiceChords is every chord symbol of a score once, in the order they
// first come: bar by bar, and down the staves within a bar.
func practiceChords(s *model.Score) []*model.ChordSymbol {
	var out []*model.ChordSymbol
	seen := map[string]bool{}
	bars := 0
	for _, p := range s.Parts {
		if len(p.Measures) > bars {
			bars = len(p.Measures)
		}
	}
	for mi := 0; mi < bars; mi++ {
		for _, p := range s.Parts {
			if mi >= len(p.Measures) || p.Measures[mi] == nil {
				continue
			}
			for _, v := range p.Measures[mi].Voices {
				if v == nil {
					continue
				}
				for _, el := range v.Elements {
					m := marksOf(el)
					if m == nil || m.Chord == nil || strings.TrimSpace(m.Chord.Text) != "" {
						continue
					}
					name := m.Chord.String()
					if name == "" || seen[name] {
						continue
					}
					seen[name] = true
					out = append(out, m.Chord)
				}
			}
		}
	}
	return out
}

// practiceCentre is the written note a scale is best set round on a clef:
// the middle of the staff, where nothing needs a ledger line.
func practiceCentre(c model.Clef) int {
	centre := 71 // the B on the middle line of the treble staff
	switch c.Sign() {
	case model.SignF:
		centre = 50
	case model.SignC:
		centre = 60
	}
	return centre + 12*c.Octave()
}

// practiceRoot is the sounding note a scale starts on: the root in the
// octave that puts the scale nearest the middle of the staff, and inside
// what the instrument plays — in its easy stretch where that can be had.
func practiceRoot(class int, who practiceFor) int {
	centre := practiceCentre(who.clef) + who.transpose.Semitones()
	reach, known := model.SoundReach(who.sound)
	best, bestCost := -1, 0
	for root := class; root+12 <= 127; root += 12 {
		top := root + 12
		cost := abs(root + 6 - centre)
		if known {
			switch {
			case root < reach.Low || top > reach.High:
				cost += 1000
			case root < reach.EasyLow || top > reach.EasyHigh:
				cost += 100
			}
		}
		if best < 0 || cost < bestCost {
			best, bestCost = root, cost
		}
	}
	return best
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// practicePitches is a scale as the instrument reads it, from the root up
// to the root above.
func practicePitches(scale []analysis.Spelled, who practiceFor) []model.Pitch {
	if len(scale) == 0 {
		return nil
	}
	root := practiceRoot(scale[0].Class(), who)
	at := func(s analysis.Spelled, midi int) model.Pitch {
		p := model.Pitch{Step: model.Step(s.Letter), Alter: s.Alter}
		// The octave that puts this spelling on that note: a C flat is
		// in the octave above the B it sounds as.
		p.Octave = (midi - p.MIDI()) / 12
		written := who.transpose.Unapply(p)
		if written.Alter > 1 || written.Alter < -1 {
			// Read as the plainer note: an alto reads A sharp, and nobody
			// reads G triple sharp.
			plain := analysis.Spelled{Letter: int(written.Step), Alter: written.Alter}.Plain()
			q := model.Pitch{Step: model.Step(plain.Letter), Alter: plain.Alter}
			q.Octave = (written.MIDI() - q.MIDI()) / 12
			written = q
		}
		return written
	}
	out := make([]model.Pitch, 0, len(scale)+1)
	for _, s := range scale {
		out = append(out, at(s, root+(s.Class()-scale[0].Class()+12)%12))
	}
	return append(out, at(scale[0], root+12))
}

// practiceSheet makes the sheet: the scales of a score's chords, for one
// instrument. skipped names the chords no scale could be read from. The
// sheet is nil where the score has no chord that could be.
func practiceSheet(src *model.Score, who practiceFor) (sheet *model.Score, skipped []string) {
	eighth := model.Duration{Num: 1, Den: 8}
	quarter := model.Duration{Num: 1, Den: 4}

	sheet = model.NewScore()
	sheet.Identity.Title = "Scales to practise"
	if t := strings.TrimSpace(src.Identity.Title); t != "" {
		sheet.Identity.Title = t + " — scales to practise"
	}
	// Headed by the instrument, which is what the sheet is in the key of:
	// a staff called "Solo" says nothing about that.
	sheet.Identity.Subtitle = "For " + who.name
	if who.player != "" {
		sheet.Identity.Subtitle = "For " + who.player
	}
	sheet.Tempo = model.Tempo{BPM: 90, Unit: quarter}

	part := sheet.Parts[0]
	part.Name = who.name
	part.Sound, part.Instrument = who.sound, who.program
	part.Clef, part.Transpose = who.clef, who.transpose
	part.Measures = nil

	meter := model.TimeSignature{}
	for _, c := range practiceChords(src) {
		scale, ok := analysis.PracticeScale(c.Root, c.Quality, c.Bass)
		if !ok {
			skipped = append(skipped, c.String())
			continue
		}
		up := practicePitches(scale, who)

		// Up to the octave in one bar, in eighths, and back down in the
		// next to a last note twice as long: two bars of the same length,
		// which for a scale of seven notes are two bars of four-four.
		count := len(up)
		time := model.TimeSignature{Beats: count, BeatValue: 8, Symbol: model.TimeNumeric}
		if count%2 == 0 {
			time.Beats, time.BeatValue = count/2, 4
		}
		rising, falling := model.NewMeasure(), model.NewMeasure()
		if time != meter {
			if len(part.Measures) == 0 {
				part.Time = time
			} else {
				t := time
				rising.Time = &t
			}
			meter = time
		}
		for i, p := range up {
			n := &model.Note{Pitch: p, Dur: eighth}
			if i == 0 {
				// The chord as the chart writes it, over where its scale
				// begins.
				n.Chord = &model.ChordSymbol{Root: c.Root, Quality: c.Quality, Bass: c.Bass}
			}
			rising.Voices[0].Elements = append(rising.Voices[0].Elements, n)
		}
		for i := len(up) - 2; i >= 0; i-- {
			n := &model.Note{Pitch: up[i], Dur: eighth}
			if i == 0 {
				n.Dur = quarter
			}
			falling.Voices[0].Elements = append(falling.Voices[0].Elements, n)
		}
		falling.RightBarline = model.BarDouble
		part.Measures = append(part.Measures, rising, falling)
	}
	if len(part.Measures) == 0 {
		return nil, skipped
	}
	part.Measures[len(part.Measures)-1].RightBarline = model.BarFinal
	sheet.SpellAccidentals()
	return sheet, skipped
}

// practiceWho reads who a sheet is asked for: a staff of this score, by
// its number, or an instrument out of the catalogue, by its sound.
func (a *App) practiceWho(part, sound string) (practiceFor, error) {
	if part != "" {
		i, err := strconv.Atoi(part)
		if err != nil || i < 0 || i >= len(a.score.Parts) {
			return practiceFor{}, editError("no such staff")
		}
		p := a.score.Parts[i]
		if p.Clef.IsPercussion() || p.Tab != nil {
			return practiceFor{}, editError("a scale is written on a staff of pitches, and this one is not")
		}
		name := strings.TrimSpace(p.Name)
		if name == "" {
			name = "staff " + strconv.Itoa(i+1)
		}
		player, _ := model.SoundName(p.Sound)
		return practiceFor{name: name, player: player, sound: p.Sound, program: p.Instrument,
			clef: p.Clef, transpose: p.Transpose}, nil
	}
	sound = strings.ToLower(strings.TrimSpace(sound))
	if !model.SoundKnown(sound) || model.SoundIsPercussion(sound) {
		return practiceFor{}, editError("which instrument? Name a staff of the score, or an instrument that plays pitches")
	}
	who := practiceFor{sound: sound, clef: clefForSound(sound)}
	who.name, _ = model.SoundName(sound)
	who.program, _ = model.SoundProgram(sound)
	who.transpose, _ = model.SoundTransposition(sound)
	return who, nil
}

// handlePractice makes a sheet of scales for the chords of this score and
// opens it as a score of its own.
//
//	POST /api/practice?part=0                     for that staff's instrument
//	POST /api/practice?sound=brass.trumpet.bflat  for an instrument by name
//
// It answers with the session the sheet is open in, how many chords it has
// a scale for, and the chords it could not read.
func (a *App) handlePractice(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()

	a.mu.RLock()
	who, err := a.practiceWho(q.Get("part"), q.Get("sound"))
	var sheet *model.Score
	var skipped []string
	chords := 0
	if err == nil {
		chords = len(practiceChords(a.score))
		sheet, skipped = practiceSheet(a.score, who)
	}
	server := a.server
	a.mu.RUnlock()

	switch {
	case err != nil:
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	case chords == 0:
		http.Error(w, "this score has no chord symbols to take scales from", http.StatusBadRequest)
		return
	case sheet == nil:
		http.Error(w, "none of this score's chord symbols could be read as a chord: "+
			strings.Join(skipped, ", "), http.StatusBadRequest)
		return
	case server == nil || server.newApp == nil:
		http.Error(w, "this server cannot open another score", http.StatusBadRequest)
		return
	}

	next := server.newApp()
	next.lock()
	next.setBook([]*model.Score{sheet}, "", nil)
	next.mu.Unlock()
	token, err := server.adopt(next)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if skipped == nil {
		skipped = []string{}
	}
	writeJSON(w, map[string]any{
		"status": "ok", "session": token,
		"chords": chords - len(skipped), "skipped": skipped,
	})
}
