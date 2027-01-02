/*
 * playback.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"io/fs"
	"math"
	"net/http"
	"sort"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/midi"
	"github.com/stricaud/gscore/internal/model"
	ghtml "github.com/stricaud/gscore/internal/render/html"
	"github.com/stricaud/gscore/internal/smufl"
)

// Event is one sounding note, with its timing already resolved to seconds.
//
// The score is flattened here rather than in the browser so that tempo, ties
// and voices are interpreted once, by the same code that engraves them. The
// browser only has to make a noise at the right moment.
type Event struct {
	MIDI  int     `json:"midi"`
	Start float64 `json:"start"`
	Dur   float64 `json:"dur"`
	// Velocity is how loud, 0 to 127, from the dynamic in force.
	Velocity int `json:"velocity"`
	Part     int `json:"part"`
	// Program is the staff's General MIDI instrument, and Family is how it is
	// sounded. The browser needs the second to pick a voice; the first is
	// there so it can be more specific later.
	Program int    `json:"program"`
	Family  string `json:"family"`
	// Drum is the General MIDI percussion key when this event is a drum
	// rather than a pitch, and 0 otherwise. A drum staff's positions name
	// instruments, so what sounds cannot be worked out from the pitch.
	Drum int `json:"drum,omitempty"`
	// DrumName is what that instrument is called, for anything that wants to
	// say what is playing.
	DrumName string `json:"drumName,omitempty"`
	// Ref is the element this note came from, numbered exactly as the
	// engraver numbers its glyphs. That shared numbering is what lets the
	// editor light up the notehead that is sounding.
	Ref int `json:"ref"`
	// Cents moves the note off MIDI by a quarter tone, 50 up or 50 down,
	// for a note written with a quarter-tone sign: see model.Note.Quarter.
	// MIDI counts in semitones and has no key for a B a quarter tone flat,
	// so the note is the B and this is how far below it to play.
	Cents int `json:"cents,omitempty"`

	// Gate is how much of Dur the note actually sounds, as a fraction.
	//
	// Dur is how long the note *occupies*: the written length, which the
	// cursor and the highlight follow. How long it is *heard* is a
	// different question, and the answer is what tells a staccato quaver
	// from an ordinary one — a staccato note still takes its whole beat, it
	// is simply short, and the silence after it is the point.
	//
	// An ordinary note stops a little before the next begins, the way a
	// player tongues or bows one. A slurred note does not stop at all: it
	// runs a hair into the one after it, which is what a synthesiser and a
	// reader both take for a phrase rather than a row of separate notes.
	Gate float64 `json:"gate,omitempty"`
}

// How long a note is held, as a fraction of its written length.
//
// These are the figures a sequencer uses and a player would recognise.
// Ordinary notes are detached a little: run end to end they sound like one
// held note with the pitch changing, which is the one thing nobody plays.
const (
	gatePlain         = 0.88
	gateStaccato      = 0.50
	gateStaccatissimo = 0.35
	gateTenuto        = 1.00
	// Slurred notes overlap, so that what follows is heard as the same
	// breath or bow rather than as the next note.
	gateSlurred = 1.02
)

// maxDetach is the longest silence left before the next note, in seconds.
//
// The gap between ordinary notes is a breath or the turn of a bow, and
// those take about as long whatever is being played. Taken as a fraction
// the gap grows with the note, so a tied semibreve at a slow tempo would be
// let go a quarter of a second early and the music would start to limp. A
// staccato mark is the other thing and stays a fraction: a staccato minim
// really is short.
const maxDetach = 0.06

// How much louder an accent is, as a factor on the velocity in force.
const (
	accentLouder  = 1.2
	marcatoLouder = 1.3
)

// gateOf is how much of its length a note is held for, from what is written
// on it and whether it is inside a slur.
//
// A slur wins over the plain gate and loses to a staccato dot: a dot under a
// slur is a portato, which is played detached inside the phrase, and that is
// what the two marks together mean.
func gateOf(m *model.Marks, slurred bool) float64 {
	if m != nil {
		for _, a := range m.Articulations {
			switch a {
			case model.Staccato:
				return gateStaccato
			case model.Staccatissimo:
				return gateStaccatissimo
			case model.Tenuto:
				return gateTenuto
			}
		}
	}
	if slurred {
		return gateSlurred
	}
	return gatePlain
}

// breath caps the gap an ordinary note leaves before the next one.
//
// Only the ordinary gap: a staccato note is meant to be a fraction of its
// length and a slurred one is meant to overlap, and neither is a breath.
func breath(gate, dur float64) float64 {
	if gate != gatePlain || dur <= 0 {
		return gate
	}
	if gap := dur * (1 - gate); gap > maxDetach {
		return 1 - maxDetach/dur
	}
	return gate
}

// velocityOf is how hard the note is struck: the dynamic in force, and the
// accents written on this note alone.
func velocityOf(m *model.Marks, loud model.Dynamic) int {
	v := float64(loud.Velocity())
	if m != nil && m.Velocity > 0 {
		// Struck harder or softer than the dynamic, this note alone.
		v = float64(m.Velocity)
	}
	if m != nil {
		for _, a := range m.Articulations {
			switch a {
			case model.Accent:
				v *= accentLouder
			case model.Marcato, model.MarcatoDown:
				v *= marcatoLouder
			}
		}
	}
	if v > 127 {
		v = 127
	}
	if v < 1 {
		v = 1
	}
	return int(v + 0.5)
}

// MeasureTime is when a measure begins and how long it lasts.
//
// The playback cursor follows this rather than the notes. A score has one
// timeline but many staves, and each has its notes in different places, so a
// cursor built from note positions lurches between parts. Time is the thing
// every staff agrees on.
type MeasureTime struct {
	Index int     `json:"index"`
	Start float64 `json:"start"`
	Dur   float64 `json:"dur"`
	// Beats is how many beats this bar is counted in, for the metronome.
	//
	// Counted, not worked out from the signature: a pickup of one quarter
	// in 4/4 is one beat and not four, and a metronome that ticks four
	// through it is three ticks of silence before the music starts. The
	// beat itself is the meter's, so what is heard falls where the marks
	// over the staff are drawn — see model.TimeSignature.BeatUnit.
	//
	// The bar is divided evenly by it rather than each tick being timed on
	// its own: the bar's length already has that bar's speed in it, so the
	// division is exact wherever the speed holds across the bar.
	Beats int `json:"beats,omitempty"`
	// Step is which step of the score's playing plan this bar is played
	// in, counted from one, and nought where there is no plan in force.
	// What is playing can then say which step it has reached — a step in
	// which nobody plays is otherwise half a minute of a cursor moving in
	// silence, and looks exactly like the sound having failed.
	Step int `json:"step,omitempty"`
}

// beatsInBar is how many beats the metronome ticks through one bar.
//
// From what is written in the bar rather than from the signature over it.
// They are the same in nearly every bar of nearly every piece and they are
// not the same in the two that matter: a pickup, which is a bar of one or two
// beats whatever the meter says, and the last bar of a piece that finishes
// short. Ticking a full bar through either is a metronome counting beats that
// are not there, which is exactly when somebody using one loses their place.
func beatsInBar(s *model.Score, i int) int {
	unit := meterAt(s, i).BeatUnit()
	if unit.IsZero() {
		return 0
	}
	bar := s.MeasureDuration(i)
	if bar.IsZero() {
		return 0
	}
	n := int(bar.Float()/unit.Float() + 0.5)
	if n < 1 {
		return 1
	}
	return n
}

// meterAt is the meter in force at a bar, from the first staff that has one.
//
// Every staff of a score is in the same meter — that is what a barline down a
// system means — so the first that reaches this bar can answer for all of
// them.
func meterAt(s *model.Score, i int) model.TimeSignature {
	for _, p := range s.Parts {
		if i < len(p.Measures) {
			return p.TimeAt(i)
		}
	}
	return model.TimeSignature{Beats: 4, BeatValue: 4}
}

// Playback is a whole score's worth of events.
type Playback struct {
	Events   []Event       `json:"events"`
	Measures []MeasureTime `json:"measures"`
	Duration float64       `json:"duration"`
	Tempo    int           `json:"tempo"`
	// Steps are the steps of the score's playing plan this follows, and
	// absent where the score is played as written. See model.PlayPlan.
	Steps []StepHeard `json:"steps,omitempty"`
}

// StepHeard is one step of a playing plan, as much as whatever is playing
// it needs in order to say where it is.
type StepHeard struct {
	Name string `json:"name"`
	// Silent are the staves that do not play in it.
	Silent []int `json:"silent,omitempty"`
	// Tacet says nobody plays in it at all: a silence that is counted.
	Tacet bool `json:"tacet,omitempty"`
}

// buildPlayback walks the score and resolves every note to a time in seconds.
//
// gscore 0.0.9 declared score_midi_play() in src/include/score.h and a
// midi_instrument field on every staff, but never implemented either; this is
// that feature, twenty years later and without a MIDI device in the way.
func buildPlayback(s *model.Score) Playback {
	return playbackOf(s, true)
}

// writtenPlayback is the score read through as it lies, whatever its
// playing plan says. For a question about the written music — what sounds
// against this note — which a plan that silences a staff, or leaves the
// choice of one to chance, would answer differently each time.
func writtenPlayback(s *model.Score) Playback {
	return playbackOf(s, false)
}

func playbackOf(s *model.Score, planned bool) Playback {
	bpm := s.Tempo.BPM
	if bpm <= 0 {
		bpm = 120
	}

	out := Playback{Tempo: bpm}
	// The order the bars are actually played in: a repeat sends you back, a
	// first-time bar is skipped the second time through. Both the notes and
	// the cursor walk this, so the line down the page goes round when the
	// music does.
	//
	// Where the score has a playing plan, the order is the plan's: its
	// steps one after another, each a stretch of bars read the same way.
	// The plan also says which staves are heard in each, which is applied
	// once every staff has been walked; see followPlan.
	var plan *model.PlayPlan
	var played []model.PlayedBar
	if planned {
		plan = s.PlanInForce()
		played = s.Performance()
	} else {
		for _, b := range s.PlayOrder() {
			played = append(played, model.PlayedBar{Bar: b, Step: -1})
		}
	}
	order := make([]int, len(played))
	for k, pb := range played {
		order[k] = pb.Bar
	}
	if plan != nil {
		for _, st := range plan.Steps {
			heard := StepHeard{Name: st.Name, Silent: append([]int(nil), st.Silent...), Tacet: true}
			// A step nobody named goes by the mark it plays from.
			if heard.Name == "" {
				_, _, heard.Name = s.StepBars(st)
			}
			for i, p := range s.Parts {
				// The staves that would be heard at all: not one put
				// away, nor one that only mirrors another's music.
				if !p.Hidden && !p.Mirrors() && st.Plays(i) {
					heard.Tacet = false
					break
				}
			}
			out.Steps = append(out.Steps, heard)
		}
	}
	// Which bar of the performance each note was written out in, kept only
	// where there is a plan to ask it of.
	var owner []int
	stamp := func(step int) {
		if plan == nil {
			return
		}
		for len(owner) < len(out.Events) {
			owner = append(owner, step)
		}
	}

	// Which number the engraver gave the first element of each bar of each
	// staff. A bar played twice sounds the same notes both times, so the
	// numbering is worked out once from the written score and reused —
	// counting along as we play would give a bar's notes new numbers on the
	// second time through and the highlight would stop finding them.
	refBase := baseRefs(s)

	// When each bar begins, worked out before any note is placed.
	//
	// There is one timeline in a score and every part is on it. Letting each
	// part keep its own clock — advancing it by whatever that part happens to
	// have in the bar — means a part with a short bar falls behind the
	// barline and stays behind: in Mozart's Offertorium the soloists' clock
	// ran forty-nine seconds behind the measure timeline by the last bar, so
	// the cursor and the note it was supposed to be pointing at were most of
	// a page apart. Deciding the bar lines first and hanging every part off
	// them makes that unrepresentable.
	// The speed in every bar, worked out once. A piece is not one speed, so
	// this is wanted for every note; asked of the score each time it walks
	// the score from its first bar across every staff, and the performance
	// of a symphony took half a minute to build.
	tempos := s.Tempos()
	starts, total := measureTimeline(s, tempos, order)
	for k, start := range starts {
		d := total - start
		if k+1 < len(starts) {
			d = starts[k+1] - start
		}
		out.Measures = append(out.Measures, MeasureTime{
			Index: order[k], Start: start, Dur: d,
			Beats: beatsInBar(s, order[k]),
			Step:  played[k].Step + 1,
		})
	}
	out.Duration = total

	for pi, p := range s.Parts {
		// A staff that is not on the page is not in the performance.
		//
		// Hiding one is how you get the rest of the orchestra out of the
		// way while you work on the strings, and hearing the parts you
		// have just put away is no help at all. The bars keep their
		// length — the timeline is worked out from every staff, hidden or
		// not — so the music does not shift under you when a staff goes
		// out of sight and come back when it returns.
		//
		// pi stays the staff's own number, so the cursor and the
		// highlighting still land on the right notehead.
		if p.Hidden {
			continue
		}
		// A tie means the two notes sound as one, so a tied-to note extends
		// the event already running rather than starting another.
		open := &held{}
		// A dynamic holds until another replaces it.
		loud := model.MF
		// An octave line shifts everything under it; it opens at one note and
		// closes at another, possibly bars later.
		shift := 0
		// The clef each note is read in, for the octave on it.
		clefOf := p.ClefsOfNotes()
		// A trill is held across the notes it covers, like an octave line.
		trilling := false
		// So is a slur. Inside one the notes are not re-articulated: each
		// runs into the next, which is what a player does with a bow or a
		// breath and what the mark is asking for.
		slurring := false
		// A hairpin is a change of volume over a stretch of music, so what it
		// does cannot be known at the note it starts on. The notes it covers
		// are collected and scaled once it closes.
		var swell *swelling
		for step, mi := range order {
			// Whatever the bar before wrote out belongs to that bar.
			if step > 0 {
				stamp(step - 1)
			}
			if mi >= len(p.Measures) {
				continue // this staff is shorter than the score
			}
			m := p.Measures[mi]
			// Voices within a measure sound together, so each starts at the
			// measure's time and the measure lasts as long as the longest.
			if len(m.Voices) == 0 {
				continue
			}
			// Every dynamic written anywhere in this bar, from every voice
			// of it, read before any of them is walked. A dynamic belongs
			// to the staff rather than to the line it happens to be
			// written on — see staffDynamics — and the voices are walked
			// one after another, so a mark on the second could not reach
			// the first without being gathered first.
			marks := staffDynamics(m)
			var leaving model.Dynamic
			if len(marks) > 0 {
				leaving = marks[len(marks)-1].loud
			}

			// Every voice of the staff. Two lines of music written on one
			// staff sound together, so each begins where the bar begins —
			// and a second voice that is drawn and not heard is half an
			// editor. Most music has one, and then this runs once.
			// A bar marked as a repeat sounds as the bar it stands for, every
			// voice of it. The sign is an instruction to the player, so it
			// has to be one to the playback too — a chart with eight repeat
			// signs in it is otherwise eight bars of silence.
			voices := m.Voices
			if m.Repeat > 0 {
				back := m.Repeat
				// A two-bar sign written in one bar comes round twice in the
				// play order: the bar two back, then the bar before. Which
				// time this is, counted along the run of it, so that a sign
				// inside a repeat of its own bar still alternates.
				if back == 2 && s.LoneTwoBarSign(mi) {
					run := 0
					for k := step; k > 0 && order[k-1] == mi; k-- {
						run++
					}
					if run%2 == 1 {
						back = 1
					}
				}
				if src := p.RepeatedMeasure(mi, back); src != nil && len(src.Voices) > 0 {
					voices = src.Voices
				}
			}
			for vi := range voices {
				v := voices[vi]
				open.voice = vi
				// Each voice of the bar begins at the volume the bar
				// began at, not at whatever the voice before it ended on.
				loud := loud
				// Every part starts this bar where the bar starts, not where its
				// own last bar happened to end.
				vt := 0.0
				if step < len(starts) {
					vt = starts[step]
				}
				// How long a whole note lasts in this bar. A piece is not one
				// speed, so this is asked bar by bar rather than once for the
				// score: a tempo change partway through has to reach the notes
				// as well as the barlines, or the two drift apart from the bar
				// it is written at onwards.
				secondsPerWhole := wholeNoteSeconds(tempos, mi)

				ref := refBase[pi][mi]
				if m.Repeat > 0 {
					// A bar showing a repeat sign has no noteheads of its own —
					// the sign is all that is drawn. Its notes are borrowed from
					// the bar it stands for, so numbering them after that bar's
					// noteheads would light up a bar somewhere else on the page.
					// Zero means "nothing to highlight", which is the truth.
					ref = 0
				}
				// A two-note tremolo is two written notes and one sound, so the
				// first of the pair plays both and the second plays nothing.
				// The second still takes its own time: the bar is the same
				// length either way.
				// Which number the engraver gave each of this voice's elements.
				// It numbers a bar by when things start, across all its voices,
				// so a voice's third element is not necessarily the third
				// number — and a highlight on the wrong number lights up
				// somebody else's notehead.
				var voiceRefs []int
				if ref != 0 {
					voiceRefs = make([]int, len(v.Elements))
					for k, vd := range m.Ordered() {
						if vd.Voice == vi && vd.Index < len(voiceRefs) {
							voiceRefs[vd.Index] = ref + k
						}
					}
				}

				// Which dynamic becomes current at each of this voice's
				// elements, read from the whole staff's marks.
				along := dynamicsAlong(marks, v)

				paired := map[int]bool{}
				for ei, el := range v.Elements {
					if ei < len(voiceRefs) {
						ref = voiceRefs[ei]
					}
					if ei < len(along) && along[ei] != model.DynamicNone {
						loud = along[ei]
						swell = nil // a written dynamic settles the question
					}
					d := el.Duration().Float() * secondsPerWhole
					mk := marksOf(el)
					if mk != nil && mk.Octave != nil && mk.Octave.Start {
						// A bracket over notes that are at pitch already
						// says where the music is, not where to move it.
						shift = mk.Octave.Amount
						if mk.Octave.SoundsAsWritten {
							shift = 0
						}
					}
					// And the octave of a clef the staff has changed into
					// that is not its own: a passage marked with the treble
					// clef and an 8 on a staff otherwise in the plain
					// treble. See model.Part.OctavesHeard.
					heard := shift
					if pts := model.PitchesOf(el); len(pts) > 0 {
						if c, ok := clefOf[pts[0]]; ok {
							heard += p.OctavesHeard(c)
						}
					}
					if mk != nil && mk.Trill != nil && mk.Trill.Start {
						trilling = true
					}
					// The note a slur begins on is inside it, so this is read
					// before the note is sounded and closed after.
					if mk != nil && mk.SlurStart > 0 {
						slurring = true
					}

					// A cue is not yours to play.
					//
					// It is a few bars of somebody else's line, printed
					// small in a part during a long rest so the player can
					// hear their entry coming — and the other player is
					// the one making that sound. Played here it is the
					// passage twice over, once from the staff it belongs
					// to and once from the part that is only looking at
					// it. The time it takes is still counted, because the
					// bar is the bar: what is skipped is the sounding.
					if mk != nil && mk.Small {
						vt += d
						continue
					}

					// Nor is a note taken off the page a note to play.
					//
					// It is there for the arithmetic — to hold a second
					// voice in place, to make a bar add up the way the
					// printed copy leaves it — and what is not on the page
					// is not in the music. It was played, on the reasoning
					// that hiding is about the drawing, and a half note put
					// in to carry a voice across a bar sounded over
					// everything written there: "No invisible note should
					// be ever played." It takes its time as a rest does,
					// and like a rest it ends whatever was held into it.
					silent := mk != nil && mk.Hidden

					first := len(out.Events)
					switch n := el.(type) {
					case *model.Note:
						if silent {
							break
						}
						gd := addGrace(&out, n.Grace, p, heard, vt, d, secondsPerWhole, pi, loud)
						if paired[ei] {
							break // sounded with the note it is paired to
						}
						if n.Tremolo.Paired() {
							if alt, at, ok := tremoloPartner(v.Elements, ei); ok {
								paired[at] = true
								addTwoNoteTremolo(&out, n.Tremolo,
									[]model.Pitch{sounding(p, n.Pitch, heard)},
									pitchesOf(alt, p, heard),
									vt+gd, d-gd+partnerSeconds(alt, secondsPerWhole),
									secondsPerWhole, pi, ref, p.Instrument, loud)
								break
							}
							// A mark with no partner is half a mark. It sounds
							// as the note it is written on rather than as
							// nothing at all.
							addNote(&out, open, &n.Marks, tieOf(nil, n), sounding(p, n.Pitch, heard),
								n.Quarter, vt+gd, d-gd, pi, ref, p.Instrument, loud, n.Percussion,
								slurring && n.SlurStop == 0)
						} else if n.Tremolo != nil {
							addTremolo(&out, n.Tremolo,
								[]model.Pitch{sounding(p, n.Pitch, heard)},
								[]int{n.Percussion}, vt+gd, d-gd, secondsPerWhole,
								pi, ref, p.Instrument, loud)
						} else if isSlash(n.Head, n.Percussion) {
							// Rhythm to comp on, not a note to play.
						} else if isDead(n.Head, n.Percussion) {
							addDead(&out, &n.Marks, sounding(p, n.Pitch, heard),
								vt+gd, d-gd, pi, ref, p.Instrument, loud)
						} else if trilling && n.Percussion == 0 {
							addTrill(&out, sounding(p, n.Pitch, heard), p.KeyAt(mi),
								vt+gd, d-gd, pi, ref, p.Instrument, loud)
						} else if orn, ok := ornamentOf(&n.Marks); ok && n.Percussion == 0 {
							addOrnament(&out, orn, sounding(p, n.Pitch, heard),
								p.KeyAt(mi), vt+gd, d-gd, pi, ref, p.Instrument, loud)
						} else {
							addNote(&out, open, &n.Marks, tieOf(nil, n), sounding(p, n.Pitch, heard),
								n.Quarter, vt+gd, d-gd, pi, ref, p.Instrument, loud, n.Percussion,
								slurring && n.SlurStop == 0)
						}
					case *model.Chord:
						if silent {
							break
						}
						gd := addGrace(&out, n.Grace, p, heard, vt, d, secondsPerWhole, pi, loud)
						if paired[ei] {
							break // sounded with the chord it is paired to
						}
						if n.Tremolo.Paired() {
							if alt, at, ok := tremoloPartner(v.Elements, ei); ok {
								paired[at] = true
								ps := make([]model.Pitch, 0, len(n.Notes))
								for _, cn := range n.Notes {
									ps = append(ps, sounding(p, cn.Pitch, heard))
								}
								addTwoNoteTremolo(&out, n.Tremolo, ps,
									pitchesOf(alt, p, heard),
									vt+gd, d-gd+partnerSeconds(alt, secondsPerWhole),
									secondsPerWhole, pi, ref, p.Instrument, loud)
								break
							}
						}
						if n.Tremolo != nil && !n.Tremolo.Paired() {
							// The whole chord is struck again and again, not
							// each notehead in turn: that would be an arpeggio.
							ps := make([]model.Pitch, 0, len(n.Notes))
							ds := make([]int, 0, len(n.Notes))
							for _, cn := range n.Notes {
								ps = append(ps, sounding(p, cn.Pitch, heard))
								ds = append(ds, cn.Percussion)
							}
							addTremolo(&out, n.Tremolo, ps, ds, vt+gd, d-gd,
								secondsPerWhole, pi, ref, p.Instrument, loud)
							break
						}
						for _, cn := range n.Notes {
							if isSlash(cn.Head, cn.Percussion) {
								continue
							}
							// A strum across damped strings: the ones the
							// hand is fretting ring, the rest click.
							if isDead(cn.Head, cn.Percussion) {
								addDead(&out, &n.Marks, sounding(p, cn.Pitch, heard),
									vt+gd, d-gd, pi, ref, p.Instrument, loud)
								continue
							}
							addNote(&out, open, &n.Marks, tieOf(n, cn), sounding(p, cn.Pitch, heard),
								cn.Quarter, vt+gd, d-gd, pi, ref, p.Instrument, loud, cn.Percussion,
								slurring && n.SlurStop == 0)
						}
					}
					if silent {
						open.passed(&model.Rest{})
					} else {
						open.passed(el)
					}
					if mk != nil {
						if h := mk.Hairpin; h != nil {
							if h.Start && swell == nil {
								swell = &swelling{kind: h.Kind, from: first}
							}
							if h.Stop && swell != nil {
								swell.apply(&out, len(out.Events), loud)
								swell = nil
							}
						}

						if mk.Octave != nil && mk.Octave.Stop {
							shift = 0
						}
						if mk.Trill != nil && mk.Trill.Stop {
							trilling = false
						}
						if mk.SlurStop > 0 {
							slurring = false
						}
					}
					vt += d
				}
				// A note may ring past the last barline; the piece is not over
				// until it has stopped.
				if vt > out.Duration {
					out.Duration = vt
				}
			}
			// What the bar leaves behind, for the bar after it. Each voice
			// began at the volume the bar began at, so the carry cannot be
			// whatever the last voice walked happened to end on: it is the
			// last mark written anywhere in the bar.
			if leaving != model.DynamicNone {
				loud = leaving
			}
		}
		stamp(len(order) - 1)
	}
	if plan != nil {
		out.Events = followPlan(out.Events, owner, starts, func(step, staff int) bool {
			return played[step].Step < 0 || plan.Sounds(played[step].Step, staff, step)
		})
	}
	// The chord symbols, where the score asks to hear them, over the same
	// bars. See chordplay.go.
	var unheard func(step int, p *model.Part) bool
	if plan != nil {
		staffOf := map[*model.Part]int{}
		for i, p := range s.Parts {
			staffOf[p] = i
		}
		unheard = func(step int, p *model.Part) bool {
			at := played[step].Step
			return at >= 0 && at < len(plan.Steps) && !plan.Steps[at].Plays(staffOf[p])
		}
	}
	addChordSymbols(&out, s, order, starts, tempos, unheard)
	trimTimes(out.Events)
	return out
}

// followPlan keeps the notes of the staves a playing plan has sounding, bar
// by bar, and drops the rest.
//
// Every staff is walked in full first and the plan applied afterwards,
// rather than the walk skipping the bars a staff is silent in. What a staff
// carries from bar to bar — the dynamic in force, an octave line, a slur, a
// tie — is carried through a bar nobody hears as well, and a walk that
// skipped the bar would come back in at the wrong volume an octave out.
//
// owner says which bar of the performance each note was written out in,
// starts when each of those bars begins, and sounds whether a staff is
// heard in one.
//
// A note belongs to the bar it starts in: one held over the barline into a
// bar where its staff is silent rings on, as a player leaving a line would
// let it. The other way round, a note tied over from a bar that was not
// played is struck where the playing begins — somebody coming in on a tied
// note plays the note, they do not wait for the next one.
func followPlan(events []Event, owner []int, starts []float64,
	sounds func(step, staff int) bool) []Event {

	// Shorter than anything written: what is left of a note has to be
	// more than a rounding of the barline to be worth striking.
	const sliver = 1e-6
	kept := events[:0]
	for i, ev := range events {
		step := 0
		if i < len(owner) {
			step = owner[i]
		}
		if step < 0 || step >= len(starts) || sounds(step, ev.Part) {
			kept = append(kept, ev)
			continue
		}
		end := ev.Start + ev.Dur
		for k := step + 1; k < len(starts) && starts[k] < end-sliver; k++ {
			if starts[k] <= ev.Start+sliver || !sounds(k, ev.Part) {
				continue
			}
			ev.Dur = end - starts[k]
			ev.Start = starts[k]
			// It is struck, so it is no longer the tail of anything
			// the notehead it came from should light up for.
			kept = append(kept, ev)
			break
		}
	}
	return kept
}

// trimTimes rounds every time in a performance to the microsecond.
//
// Not for the sound — a microsecond is a thousandth of the shortest thing
// anybody can hear as separate — but for the writing of it. A time worked
// out by adding thirds of a beat together comes out as 2645.209921115705
// and 0.9090909090909092, and every one of those digits is a byte handed
// over and a byte read back. A symphony is a hundred and thirty-two
// thousand notes, and the times alone were a third of the eighteen
// megabytes it took to say how to play it — which in the page, where the
// core writing them out is WebAssembly, is most of the wait between
// pressing Play and hearing anything.
func trimTimes(events []Event) {
	const grain = 1e6 // a microsecond
	for i := range events {
		events[i].Start = math.Round(events[i].Start*grain) / grain
		events[i].Dur = math.Round(events[i].Dur*grain) / grain
		events[i].Gate = math.Round(events[i].Gate*grain) / grain
	}
}

// measureTimeline decides when each bar begins.
//
// How long a bar lasts is model.Score.MeasureDuration, and it is asked there
// rather than worked out again here: the engraver asks the same question to
// place a note within its bar, and two answers to it is exactly how the
// cursor and the note it pointed at came to be a bar apart.
//
// Returns the start of every bar and the time the last one ends.
func measureTimeline(s *model.Score, tempos []model.Tempo, order []int) ([]float64, float64) {
	starts := make([]float64, len(order))
	at := 0.0
	for k, i := range order {
		starts[k] = at
		at += s.MeasureDuration(i).Float() * wholeNoteSeconds(tempos, i)
	}
	return starts, at
}

// wholeNoteSeconds is how long a whole note lasts in the bar at this index.
//
// One beat lasts 60/bpm seconds, and a whole note is however many beats fit
// in it — which is why the beat the number counts has to be carried beside
// the number. A tempo of 120 means nothing on its own.
//
// It takes the score's tempos rather than the score: asking the score bar by
// bar walks it from the beginning each time, and this is asked for every
// note in the piece.
func wholeNoteSeconds(tempos []model.Tempo, bar int) float64 {
	var t model.Tempo
	if bar >= 0 && bar < len(tempos) {
		t = tempos[bar]
	}
	bpm := t.BPM
	if bpm <= 0 {
		bpm = 120
	}
	unit := t.Unit
	if unit.Den == 0 || unit.Num == 0 {
		unit = model.Duration{Num: 1, Den: 4}
	}
	return (60.0 / float64(bpm)) / unit.Float()
}

// baseRefs gives the number the engraver assigned to the first element of
// each bar of each staff.
//
// The engraver numbers elements walking staves, then bars, then the bar's
// own order — by when each starts, across every voice, which is what
// Measure.Ordered gives. Playback has to agree exactly, because that number
// is the only thing tying a sounding note to the notehead drawn for it — and
// once a bar can be played more than once, counting along as we go no longer
// agrees.
func baseRefs(s *model.Score) [][]int {
	out := make([][]int, len(s.Parts))
	ref := 1
	for pi, p := range s.Parts {
		out[pi] = make([]int, len(p.Measures))
		for mi, m := range p.Measures {
			out[pi][mi] = ref
			// Every element of the bar, not the first voice's alone: the
			// engraver gives a number to each notehead it draws, and it
			// draws them all.
			ref += len(m.Ordered())
		}
	}
	return out
}

// addGrace sounds the small notes in front of a note and returns how much of
// that note's time they took.
//
// They take it from the note they lean on rather than from the note before,
// so that the bar still lasts exactly as long as it says it does. Stealing
// from the note before would be truer to how an acciaccatura is actually
// played and would put every bar after it out of step with the cursor, which
// follows the written durations — a trade the other way round is not worth
// making for an ornament a few milliseconds long.
func addGrace(out *Playback, g *model.GraceGroup, part *model.Part, shift int,
	start, dur, secondsPerWhole float64, pi int, loud model.Dynamic) float64 {

	if g == nil || len(g.Notes) == 0 {
		return 0
	}
	n := float64(len(g.Notes))
	// A sixteenth each, or a third of the note they precede shared between
	// them, whichever is less: grace notes in front of a short note have to
	// be shorter still, or they swallow it.
	each := secondsPerWhole / 16
	if each*n > dur/3 {
		each = dur / 3 / n
	}
	at := start
	for _, gn := range g.Notes {
		// Ref 0: a grace note is drawn but not numbered, so there is no
		// notehead for the editor to light up. Zero says so.
		// Slurred to what follows: a grace note is played into the note it
		// leans on, never detached from it.
		addNote(out, &held{}, &model.Marks{}, tie{}, sounding(part, gn.Pitch, shift),
			gn.Quarter, at, each, pi, 0, part.Instrument, loud, gn.Percussion, true)
		at += each
	}
	return each * n
}

// held is the notes of one staff that ties are holding.
//
// A tie is read here the way the engraver draws it, because a curve on the
// page over a note struck twice is the page saying one thing and the sound
// another. And the engraver needs only one end marked: a tie that leaves a
// note runs to the note after it in the same line, whether that note says a
// tie arrives or not — which is all that most files say, and all that is
// left when the note a tie ran to is written over. Asked for both marks, a
// sixteenth tied to a quarter of which only the sixteenth was marked played
// as two notes under one curve.
type held struct {
	// notes is each note being held, by its pitch: see addNote.
	notes map[int]*holding
	// voice is the line of music being walked.
	voice int
	// turn counts the elements walked, so that a tie can tell the note it
	// left from the one after.
	turn int
}

// holding is one note a tie has left.
type holding struct {
	// event is the sound it is, in Playback.Events.
	event int
	// voice and turn are the line it was written in and the element there.
	voice, turn int
	// gate is how it is let go, before the breath is measured: see breath,
	// which is of the whole held note and not of its first written piece.
	gate float64
	// line is the line or space it is written on. See tie.
	line [2]int
	// next says no note has followed it in its own line yet, so the one
	// that does is the one it runs to. Once one has, only a note marked as
	// the end of a tie takes it up: a note held into the other voice is
	// written that way, and is walked after the rest of this one's bar.
	next bool
	// struck says a note of its own line has been played since it was
	// left, so nothing but rests does not lie between it and now.
	struck bool
}

// passed says the line being walked has got past el: whatever was held into
// it and is not held out of it again has had the note after it, and a rest
// is the end of anything held, since nothing is held through a silence.
func (h *held) passed(el model.Element) {
	defer func() { h.turn++ }()
	switch el.(type) {
	case *model.Note, *model.Chord, *model.Rest:
	default:
		return
	}
	_, rest := el.(*model.Rest)
	for _, n := range h.notes {
		if n.voice == h.voice && n.turn != h.turn {
			n.next = false
			n.struck = n.struck || !rest
		}
	}
}

// tie is what is written about holding one notehead: on into the note after
// it, and from the note before.
type tie struct {
	on, from bool
	// line is the line or space the notehead is written on, its letter and
	// its octave, and plain says nothing is printed in front of it: no
	// sharp, no flat, no natural.
	//
	// A tie arriving at a plain notehead on the line it left holds the note
	// it left, whatever the notehead would be on its own. That is how it is
	// read: a B flat tied over the barline to a B with no sign on it is a B
	// flat still sounding, and the flat is not printed again because the
	// tie says it. Written that way and matched by pitch alone, the B after
	// the barline was struck, and struck natural.
	line  [2]int
	plain bool
}

// onLine is the note held on a line or space, with what it is kept under.
// The lowest of them if there are two, so that the answer is the same every
// time.
func (h *held) onLine(line [2]int) (int, *holding, bool) {
	at, found := 0, false
	for pitch, n := range h.notes {
		if n.line == line && (!found || pitch < at) {
			at, found = pitch, true
		}
	}
	if !found {
		return 0, nil, false
	}
	return at, h.notes[at], true
}

// tieOf reads the ties of a note, or of one notehead of a chord. A mark on
// the chord is every notehead of it, and a notehead's own is that one alone,
// which is how the top of a chord is held while the rest of it moves.
func tieOf(ch *model.Chord, n *model.Note) tie {
	t := tie{
		on: n.TieStart, from: n.TieStop,
		line:  [2]int{int(n.Pitch.Step), n.Pitch.Octave},
		plain: n.Accidental == model.NoAccidental,
	}
	if ch != nil {
		t.on, t.from = t.on || ch.TieStart, t.from || ch.TieStop
	}
	return t
}

// quarter is the quarter tone the note is moved by beyond p: see
// model.Note.Quarter.
func addNote(out *Playback, open *held, m *model.Marks, tied tie, p model.Pitch,
	quarter int, start, dur float64, part, ref int, inst model.Instrument,
	loud model.Dynamic, drum int, slurred bool) {
	midi := p.MIDI()
	cents := 50 * quarter
	// What a tie is matched by: the pitch to the quarter tone, so that a
	// B tied to a B a quarter tone flat is two sounds and not one.
	pitch := 2*midi + quarter

	// A drum is a hit, not a note: it does not sustain, it is not tied, and
	// what sounds is named by the staff position rather than by the pitch.
	if drum > 0 {
		name := ""
		if pn, ok := model.PercussionByKey(drum); ok {
			name = pn.Name
		}
		out.Events = append(out.Events, Event{
			MIDI: drum, Start: start, Dur: dur, Part: part, Ref: ref,
			Family: "percussion", Drum: drum, DrumName: name,
			Velocity: velocityOf(m, loud),
			// A drum is struck and then rings as long as it rings: holding
			// the stick down does not lengthen it.
			Gate: gateStaccato,
		})
		return
	}

	// Held from the note before: said on this note, or said on that one
	// alone and this the next in its line.
	n, ok := open.notes[pitch]
	// Or held on this line at another pitch, and nothing printed here to
	// say the pitch has changed. See tie.
	if !ok && tied.plain {
		pitch, n, ok = open.onLine(tied.line)
	}
	if ok && (tied.from || n.next && n.voice == open.voice && n.turn != open.turn) {
		// A tie is one sound, not two, so extend what is already running.
		e := &out.Events[n.event]
		// Through the rests written between the two, where there are
		// any: a tie over a rest is a note held, and the rest — most
		// often one that is not printed, keeping a second voice in its
		// place — is room on the page and not a silence. Added up as
		// the two notes alone, it was let go a rest early.
		if gap := start - (e.Start + e.Dur); gap > 1e-9 && !n.struck {
			e.Dur += gap
		}
		e.Dur += dur
		// The breath after it is a breath, however long it was held. Left
		// as the fraction its first piece was given, a sixteenth tied to a
		// whole note was let go an eighth of the whole early.
		e.Gate = breath(n.gate, e.Dur)
		if tied.on {
			n.voice, n.turn, n.next, n.struck = open.voice, open.turn, true, false
		} else {
			delete(open.notes, pitch)
		}
		return
	}
	// Not held: struck, at its own pitch.
	pitch = 2*midi + quarter
	gate := gateOf(m, slurred)
	out.Events = append(out.Events, Event{
		MIDI: midi, Cents: cents, Start: start, Dur: dur, Part: part, Ref: ref,
		Program: int(inst), Family: inst.Family().String(),
		Velocity: velocityOf(m, loud), Gate: breath(gate, dur),
	})
	if tied.on {
		if open.notes == nil {
			open.notes = map[int]*holding{}
		}
		open.notes[pitch] = &holding{
			event: len(out.Events) - 1, voice: open.voice, turn: open.turn,
			gate: gate, next: true, line: tied.line,
		}
	}
}

// A dead note is a string damped by the fretting hand and struck anyway: the
// x a guitar or bass part writes on the string, which sounds as a short
// muffled click and not as the note under it.
const (
	// deadRing is how long the click lasts, in seconds.
	deadRing = 0.04
	// deadSofter is how much of the dynamic in force it is struck at.
	deadSofter = 0.6
)

// isSlash says whether a notehead is slash notation: a beat or a rhythm to
// comp on, written with no pitch, which a player fills with chords of their
// own. Nothing is sounded for it — the note it was entered as is not what
// anybody plays. On a drum staff the shape is the instrument's, and plays.
func isSlash(head model.NoteheadKind, drum int) bool {
	return head == model.HeadSlash && drum == 0
}

// isDead says whether a notehead is a dead note: an x on a staff of pitches.
// On a drum staff the x is a cymbal, and is a drum like any other.
func isDead(head model.NoteheadKind, drum int) bool {
	return head == model.HeadX && drum == 0
}

// addDead sounds a dead note.
//
// Played as the note it is written on, for as long as it is written, it is
// not a click but a pitch: Can't Stop strums all five strings on every
// sixteenth with four of them damped on the first fret, and those four held
// out at F, C, G sharp and D sharp under the one real note were a semitone
// cluster sixteen times a bar. A General MIDI muted guitar would be the
// sound, but a part plays one program throughout, so it is the part's own
// instrument, cut to a click and struck softer.
func addDead(out *Playback, m *model.Marks, p model.Pitch, start, dur float64,
	part, ref int, inst model.Instrument, loud model.Dynamic) {

	gate := 1.0
	if dur > deadRing {
		gate = deadRing / dur
	}
	v := int(float64(velocityOf(m, loud))*deadSofter + 0.5)
	if v < 1 {
		v = 1
	}
	out.Events = append(out.Events, Event{
		MIDI: p.MIDI(), Start: start, Dur: dur, Part: part, Ref: ref,
		Program: int(inst), Family: inst.Family().String(),
		Velocity: v, Gate: gate,
	})
}

// buzzRate is how fast an unmeasured roll is taken, in strokes a second.
//
// A press roll has no division to count: the player is asked for as fast as
// the instrument will answer, and the written note only says how long to
// keep going. Twenty a second is a snare drum and is fast enough to read as
// a buzz rather than as thirty-second notes.
const buzzRate = 20.0

// addTremolo sounds a tremolo as the repeated note it stands for.
//
// A tremolo is not an ornament on a note, it is a shorthand for a bar of
// them: three slashes through a half note mean sixteen thirty-second notes
// and should be heard as sixteen. Played as one long note — which is what
// happened before, the mark being drawn and then ignored — the shorthand
// silently means something different from what it is written to mean.
func addTremolo(out *Playback, tr *model.Tremolo, pitches []model.Pitch,
	drums []int, start, dur, secondsPerWhole float64,
	part, ref int, inst model.Instrument, loud model.Dynamic) {

	if dur <= 0 || len(pitches) == 0 {
		return
	}
	step := tr.Repeat().Float() * secondsPerWhole
	if tr.Buzz {
		step = 1 / buzzRate
	}
	n := 1
	if step > 0 {
		n = int(dur/step + 0.5)
	}
	if n < 2 {
		// Too short to repeat is too short to be a tremolo: it sounds as
		// the note it is written on.
		n = 1
	}
	each := dur / float64(n)
	for i := 0; i < n; i++ {
		at := start + float64(i)*each
		for j, pt := range pitches {
			drum := 0
			if j < len(drums) {
				drum = drums[j]
			}
			if drum > 0 {
				name := ""
				if pn, ok := model.PercussionByKey(drum); ok {
					name = pn.Name
				}
				out.Events = append(out.Events, Event{
					MIDI: drum, Start: at, Dur: each, Part: part, Ref: ref,
					Family: "percussion", Drum: drum, DrumName: name,
					Velocity: loud.Velocity(),
				})
				continue
			}
			out.Events = append(out.Events, Event{
				MIDI: pt.MIDI(), Start: at, Dur: each, Part: part, Ref: ref,
				Program: int(inst), Family: inst.Family().String(),
				Velocity: loud.Velocity(),
			})
		}
	}
}

// tremoloPartner finds the note a two-note tremolo is paired with: the very
// next one, which is where it is written and the only place it can be.
func tremoloPartner(els []model.Element, at int) (model.Element, int, bool) {
	if at+1 >= len(els) {
		return nil, 0, false
	}
	next := els[at+1]
	mk := marksOf(next)
	if mk == nil || !mk.Tremolo.Paired() || !mk.Tremolo.Stop {
		return nil, 0, false
	}
	return next, at + 1, true
}

// pitchesOf is what an element sounds as, one pitch or a chord's worth.
func pitchesOf(el model.Element, p *model.Part, shift int) []model.Pitch {
	switch n := el.(type) {
	case *model.Note:
		return []model.Pitch{sounding(p, n.Pitch, shift)}
	case *model.Chord:
		out := make([]model.Pitch, 0, len(n.Notes))
		for _, cn := range n.Notes {
			out = append(out, sounding(p, cn.Pitch, shift))
		}
		return out
	}
	return nil
}

func partnerSeconds(el model.Element, secondsPerWhole float64) float64 {
	return el.Duration().Float() * secondsPerWhole
}

// addTwoNoteTremolo sounds a pair as the two notes alternating.
//
// Not as two notes: two half notes with three beams between them are not a
// pair of half notes, they are sixteen thirty-second notes going back and
// forth between the two pitches, and the bar lasts exactly as long either
// way. Played as written the mark would be drawn and then ignored, which is
// the one thing a shorthand must not be.
func addTwoNoteTremolo(out *Playback, tr *model.Tremolo, first, second []model.Pitch,
	start, dur, secondsPerWhole float64,
	part, ref int, inst model.Instrument, loud model.Dynamic) {

	if dur <= 0 || len(first) == 0 {
		return
	}
	if len(second) == 0 {
		second = first
	}
	step := tr.Repeat().Float() * secondsPerWhole
	if tr.Buzz {
		step = 1 / buzzRate
	}
	n := 2
	if step > 0 {
		n = int(dur/step + 0.5)
	}
	if n < 2 {
		n = 2 // a pair alternates at least once, or it is not a pair
	}
	if n%2 == 1 {
		n++ // and ends on the second note, having been to it as often
	}
	each := dur / float64(n)
	for i := 0; i < n; i++ {
		pitches := first
		if i%2 == 1 {
			pitches = second
		}
		at := start + float64(i)*each
		for _, pt := range pitches {
			out.Events = append(out.Events, Event{
				MIDI: pt.MIDI(), Start: at, Dur: each, Part: part, Ref: ref,
				Program: int(inst), Family: inst.Family().String(),
				Velocity: loud.Velocity(),
			})
		}
	}
}

// PageSound is the score resolved into sounds, in the shape a shared web
// page's player reads.
//
// The page is handed the answer rather than the score: working out when
// every note sounds is this program's job, and a page that had to do it
// would have to carry the program.
func PageSound(s *model.Score, lay *engrave.Layout, scale float64) *ghtml.Sound {
	pb := buildPlayback(s)
	out := &ghtml.Sound{
		Duration: pb.Duration, Tempo: pb.Tempo,
		Notes: make([]ghtml.Note, 0, len(pb.Events)),
		Bars:  make([]ghtml.Bar, 0, len(pb.Measures)),
	}
	for _, e := range pb.Events {
		out.Notes = append(out.Notes, ghtml.Note{
			Start: e.Start, Dur: e.Dur, MIDI: e.MIDI, Cents: e.Cents, Gate: e.Gate,
			Velocity: e.Velocity, Family: e.Family, Ref: e.Ref,
		})
	}
	for _, m := range pb.Measures {
		out.Bars = append(out.Bars, ghtml.Bar{Index: m.Index, Start: m.Start, Dur: m.Dur})
	}
	out.Boxes = ghtml.Boxes(lay, scale)
	return out
}

func (a *App) handlePlayback(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	pb := buildPlayback(a.score)
	a.mu.RUnlock()
	writeJSON(w, pb)
}

/*
 * Small helpers the server needs.
 */

func fontData() []byte { return smufl.FontData() }

// pngEncode writes an image, used for the symbol palette.
func pngEncode(w io.Writer, img image.Image) error { return png.Encode(w, img) }

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }

// fs strips the embedded directory prefix so the UI is served from the root.
func fsSub(f fs.FS, dir string) (fs.FS, error) { return fs.Sub(f, dir) }

// sounding turns a written pitch into the one that is heard: the staff's
// transposition, and any octave line over it.
//
// An alto saxophone's part is written a major sixth above what comes out of
// the instrument, and an 8va line means "play this an octave higher than it is
// written" precisely so that the notes can stay on the staff. Both are
// differences between the page and the sound, and both belong here rather than
// in the model, which holds what is printed.
func sounding(p *model.Part, pitch model.Pitch, octaves int) model.Pitch {
	out := p.Transpose.Apply(pitch)
	out.Octave += octaves
	return out
}

// marksOf gets an element's marks, or nil for one that carries none.
func marksOf(el model.Element) *model.Marks {
	switch e := el.(type) {
	case *model.Note:
		return &e.Marks
	case *model.Chord:
		return &e.Marks
	case *model.Rest:
		return &e.Marks
	}
	return nil
}

// swelling is a hairpin being collected: the events it covers, and which way
// it goes.
type swelling struct {
	kind model.HairpinKind
	from int
}

// apply ramps the velocity of everything under the hairpin.
//
// A crescendo is not a volume, it is a journey between two: it starts where
// the music already is and arrives one step louder, unless a written dynamic
// says otherwise, in which case the dynamic has already replaced this.
func (s *swelling) apply(out *Playback, end int, loud model.Dynamic) {
	// Everything from the note it opens on to the note it closes on, that
	// last one included: a crescendo arrives somewhere, and where it
	// arrives is the note the sign stops under. Ramping up to it and
	// leaving it at the volume the music started from is the one note that
	// must not be left behind.
	n := end - s.from
	if n <= 0 {
		return
	}
	to := end
	base := out.Events[s.from].Velocity
	span := 28
	if s.kind == model.Diminuendo {
		span = -28
	}
	// Clamp so a crescendo from fff does not run off the top.
	if base+span > 124 {
		span = 124 - base
	}
	if base+span < 16 {
		span = 16 - base
	}
	for i := s.from; i < to; i++ {
		f := float64(i-s.from) / float64(n-1)
		if n == 1 {
			f = 1
		}
		out.Events[i].Velocity = base + int(float64(span)*f)
	}
	_ = loud
}

// trillRate is how many notes a second a trill is played at.
//
// A trill is not measured: it is as fast as the player can make it sound
// even, and a written-out rhythm would be a different ornament. Twelve a
// second is about what a wind player does and is fast enough to read as a
// trill rather than as a run.
const trillRate = 12.0

// addTrill sounds a trilled note as the alternation it is.
//
// Between the note written and the one above it in the key — a trill is a
// scale step, not a fixed interval, so in a flat key it is a semitone where
// the scale has one. It starts on the written note, which is what the
// ornament means today; in the eighteenth century it began on the note above
// and a score that wants that writes it out.
func addTrill(out *Playback, p model.Pitch, key model.KeySignature,
	start, dur float64, part, ref int, inst model.Instrument, loud model.Dynamic) {

	if dur <= 0 {
		return
	}
	upper := p
	upper.Step = (p.Step + 1) % 7
	if upper.Step == model.StepC {
		upper.Octave++
	}
	upper.Alter = key.AlterFor(upper.Step)

	n := int(dur*trillRate + 0.5)
	if n < 2 {
		// Too short to alternate is too short to be a trill; it sounds as
		// the note it is written on.
		n = 1
	}
	step := dur / float64(n)
	for i := 0; i < n; i++ {
		at := p
		if i%2 == 1 {
			at = upper
		}
		out.Events = append(out.Events, Event{
			MIDI: at.MIDI(), Start: start + float64(i)*step, Dur: step,
			Part: part, Ref: ref,
			Program: int(inst), Family: inst.Family().String(),
			Velocity: loud.Velocity(),
		})
	}
}

// ornamentOf is the ornament written on a note, or false where there is
// none. Only one is played: two ornaments on one note is not a thing anybody
// writes, and the first is the one that was meant.
func ornamentOf(m *model.Marks) (model.Articulation, bool) {
	if m == nil {
		return 0, false
	}
	for _, a := range m.Articulations {
		if a.Ornament() {
			return a, true
		}
	}
	return 0, false
}

// ornamentRate is how fast the little notes of an ornament go, in notes a
// second.
//
// Faster than a trill, because an ornament is not a texture but a flick:
// three notes at the front of the written one, over and done with before the
// ear has decided they were separate.
const ornamentRate = 14

// addOrnament sounds a mordent, a short trill or a turn.
//
// The ornament is played at the front of the note and the rest of the note
// is what is left. A mordent drops to the note below and comes back, a short
// trill goes up and comes back, a turn goes round the note above, the note
// itself, the note below and back — which is what the signs say, and what a
// player does with them.
//
// The neighbours come from the key, like a trill's: a mordent in E flat drops
// a semitone where the key says so and a whole tone where it does not.
func addOrnament(out *Playback, a model.Articulation, p model.Pitch,
	key model.KeySignature, start, dur float64,
	part, ref int, inst model.Instrument, loud model.Dynamic) {

	if dur <= 0 {
		return
	}
	step := func(by int) model.Pitch {
		n := p
		n.Step = model.Step((int(p.Step) + by + 7) % 7)
		if by > 0 && n.Step < p.Step {
			n.Octave++
		}
		if by < 0 && n.Step > p.Step {
			n.Octave--
		}
		n.Alter = key.AlterFor(n.Step)
		return n
	}

	var notes []model.Pitch
	switch a {
	case model.Mordent:
		notes = []model.Pitch{p, step(-1), p}
	case model.ShortTrill:
		notes = []model.Pitch{p, step(1), p}
	case model.Turn:
		notes = []model.Pitch{step(1), p, step(-1), p}
	case model.TurnInverted:
		notes = []model.Pitch{step(-1), p, step(1), p}
	default:
		return
	}

	// The flick, then the note. A note too short to hold both is all flick:
	// squeezing an ornament into a demisemiquaver is what the player would
	// do too.
	quick := 1 / float64(ornamentRate)
	if n := float64(len(notes) - 1); quick*n > dur/2 {
		quick = dur / 2 / n
	}
	at := start
	for i, pt := range notes {
		d := quick
		if i == len(notes)-1 {
			d = start + dur - at // the written note, for what is left of it
		}
		if d <= 0 {
			break
		}
		out.Events = append(out.Events, Event{
			MIDI: pt.MIDI(), Start: at, Dur: d, Part: part, Ref: ref,
			Program: int(inst), Family: inst.Family().String(),
			Velocity: loud.Velocity(), Gate: breath(gatePlain, d),
		})
		at += d
	}
}

// MIDIFile writes the score as a standard MIDI file.
//
// It is the same performance the editor plays — the one place that works out
// what the music sounds like — handed to something that writes it down for
// other programs. Ties, repeats, trills, tremolos, grace notes, the dynamics
// and the swells between them, every transposition: all of it is already
// resolved by the time this sees it.
func MIDIFile(w io.Writer, s *model.Score) error {
	return midi.Write(w, Song(s))
}

// Song is the performance in the terms anything outside the editor reads it
// in: notes in seconds, and the bars they fall in.
//
// Both the MIDI file and the recording are made from this, so the two cannot
// drift apart — a recording that phrased differently from the MIDI of the
// same score would mean one of them was wrong about the music.
func Song(s *model.Score) midi.Song {
	return songOf(s, buildPlayback(s))
}

// songOf is a performance already worked out, as a song.
func songOf(s *model.Score, pb Playback) midi.Song {
	song := midi.Song{Name: s.Identity.Title}
	for _, e := range pb.Events {
		song.Notes = append(song.Notes, midi.Note{
			Start: e.Start, Dur: e.Dur, Gate: e.Gate, MIDI: e.MIDI,
			Cents: e.Cents, Velocity: e.Velocity, Part: e.Part, Program: e.Program,
			Drum: e.Drum,
		})
	}
	// Each bar as the performance played it, in seconds and in quarter
	// notes: the first says where the notes are and the second says what
	// the tempo was, and a MIDI file needs both.
	for _, m := range pb.Measures {
		song.Bars = append(song.Bars, midi.Bar{
			Start: m.Start, Dur: m.Dur,
			Quarters: s.MeasureDuration(m.Index).Float() * 4,
		})
	}
	return song
}

/*
 * A dynamic belongs to the staff, not to one line of it.
 *
 * "f" under a piano's right hand is an instruction to the hand: everything
 * it plays from there is forte, both the line that moves and the note it
 * holds underneath. It is written once, on one note, because writing it on
 * every voice would print it twice on the page.
 *
 * The playback read it off whichever element it happened to be walking, and
 * walked the voices one after another — so a dynamic written on the second
 * voice reached the second voice and left the first at whatever it had been.
 * On a bar of four quarters over a held semibreve, marking the held note
 * forte gave 96 to the held note and 80 to the four above it, sounding at
 * the same instant. Reported as "setting forte on one note in one voice must
 * apply to both without having me type f to both".
 */

// dynamicMark is a change of volume written somewhere in a bar, with how far
// into the bar it is written.
type dynamicMark struct {
	at   model.Duration
	loud model.Dynamic
}

// staffDynamics is every dynamic written in a bar, from all its voices, in
// the order they take effect.
func staffDynamics(m *model.Measure) []dynamicMark {
	var out []dynamicMark
	for _, v := range m.Voices {
		if v == nil {
			continue
		}
		at := model.Duration{Num: 0, Den: 1}
		for _, el := range v.Elements {
			if d := loudnessOf(el); d != model.DynamicNone {
				out = append(out, dynamicMark{at: at, loud: d})
			}
			at = at.Add(el.Duration())
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].at.Cmp(out[j].at) < 0
	})
	return out
}

// dynamicsAlong says, for each element of one voice, which dynamic becomes
// current there — reading the whole staff's marks rather than that voice's.
//
// From where it is written and no earlier: a note already sounding when the
// mark arrives keeps the volume it began at, which is what a player does.
// So each element takes every mark at or before its own moment that no
// earlier element of this voice has taken.
func dynamicsAlong(marks []dynamicMark, v *model.Voice) []model.Dynamic {
	if len(marks) == 0 || v == nil {
		return nil
	}
	out := make([]model.Dynamic, len(v.Elements))
	at := model.Duration{Num: 0, Den: 1}
	next := 0
	for i, el := range v.Elements {
		for next < len(marks) && marks[next].at.Cmp(at) <= 0 {
			out[i] = marks[next].loud
			next++
		}
		at = at.Add(el.Duration())
	}
	return out
}

// loudnessOf is the dynamic written on an element, if any.
func loudnessOf(el model.Element) model.Dynamic {
	switch e := el.(type) {
	case *model.Note:
		return e.Dynamic
	case *model.Chord:
		return e.Dynamic
	case *model.Rest:
		return e.Dynamic
	}
	return model.DynamicNone
}
