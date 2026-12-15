/*
 * chordplay_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The chord symbols, heard.
 */

package app

import (
	"math"
	"sort"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// chordBar is a bar of four quarters with chord symbols on the beats named;
// an empty name is no symbol. slash writes the quarters as slashes.
func chordBar(slash bool, names ...[2]string) *model.Measure {
	q := model.Duration{Num: 1, Den: 4}
	var els []model.Element
	for i := 0; i < 4; i++ {
		n := &model.Note{Pitch: model.Pitch{Step: model.StepB, Octave: 4}, Dur: q}
		if slash {
			n.Head = model.HeadSlash
		}
		if i < len(names) && names[i][0] != "" {
			n.Chord = &model.ChordSymbol{Root: names[i][0], Quality: names[i][1]}
		}
		els = append(els, n)
	}
	return &model.Measure{Voices: []*model.Voice{{Elements: els}}, RightBarline: model.BarSingle}
}

func chordScore(parts ...[]*model.Measure) *model.Score {
	s := &model.Score{Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}}}
	for _, ms := range parts {
		s.Parts = append(s.Parts, &model.Part{
			Clef: model.Treble, Time: model.TimeSignature{Beats: 4, BeatValue: 4},
			Measures: ms,
		})
	}
	s.ChordSound = model.ChordSound{Play: true}
	return s
}

// chordStrikes groups the chord events by when they start: each group is
// one sounding of a chord, its notes low to high.
func chordStrikes(t *testing.T, s *model.Score) ([]float64, map[float64][]Event) {
	t.Helper()
	at := map[float64][]Event{}
	for _, e := range buildPlayback(s).Events {
		if e.Part != len(s.Parts) {
			continue
		}
		k := math.Round(e.Start*1000) / 1000
		at[k] = append(at[k], e)
	}
	var times []float64
	for k, evs := range at {
		times = append(times, k)
		sort.Slice(evs, func(i, j int) bool { return evs[i].MIDI < evs[j].MIDI })
	}
	sort.Float64s(times)
	return times, at
}

func midis(evs []Event) []int {
	var out []int
	for _, e := range evs {
		out = append(out, e.MIDI)
	}
	return out
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// C on the first beat and G7 on the third, at a half note a second: C
// for a second from nought, G7 for a second from one, each its bass low and
// its own notes close together from G3 up, the way a pianist's hands keep
// one place on the keyboard rather than jumping to each root.
func TestChordSymbolsArePlayedFromBeatToBeat(t *testing.T) {
	s := chordScore([]*model.Measure{chordBar(false, [2]string{"C", ""}, [2]string{}, [2]string{"G", "7"})})
	times, at := chordStrikes(t, s)
	if len(times) != 2 || times[0] != 0 || times[1] != 1 {
		t.Fatalf("the chords were struck at %v, want 0 and 1", times)
	}
	if got := midis(at[0]); !sameInts(got, []int{36, 55, 60, 64}) {
		t.Errorf("C was played as %v, want C2 under G C E", got)
	}
	if got := midis(at[1]); !sameInts(got, []int{43, 55, 59, 62, 65}) {
		t.Errorf("G7 was played as %v, want G2 under G B D F", got)
	}
	for _, e := range at[0] {
		if math.Abs(e.Dur-1) > 1e-6 {
			t.Errorf("C held for %.3f s, want until G7 at one second", e.Dur)
		}
		if e.Ref != 0 {
			t.Errorf("a played chord lights up notehead %d; it has none", e.Ref)
		}
	}
}

// Silent unless the score asks for it.
func TestChordSymbolsAreSilentUnlessAsked(t *testing.T) {
	s := chordScore([]*model.Measure{chordBar(false, [2]string{"C", ""})})
	s.ChordSound.Play = false
	if times, _ := chordStrikes(t, s); len(times) != 0 {
		t.Errorf("chords were played at %v with playing them off", times)
	}
}

// A chord holds into the bars after it until another is named, struck again
// at each; "N.C." stops it.
func TestAChordCarriesIntoTheNextBar(t *testing.T) {
	s := chordScore([]*model.Measure{
		chordBar(false, [2]string{"F", "maj7"}),
		chordBar(false),
		chordBar(false),
	})
	s.Parts[0].Measures[1].Voices[0].Elements[2].(*model.Note).Chord =
		&model.ChordSymbol{Text: "N.C."}
	times, at := chordStrikes(t, s)
	// Bar one at nought, bar two at two seconds, and nothing after the
	// N.C. halfway through bar two.
	if len(times) != 2 || times[0] != 0 || times[1] != 2 {
		t.Fatalf("struck at %v, want 0 and 2", times)
	}
	for _, e := range at[2] {
		if math.Abs(e.Dur-1) > 1e-6 {
			t.Errorf("the carried chord held %.3f s, want until the N.C.", e.Dur)
		}
	}
}

// Slashes are the rhythm: a chord over four slashed quarters is struck four
// times, a rest among them is silence.
func TestSlashesAreTheRhythm(t *testing.T) {
	bar := chordBar(true, [2]string{"D", "m7"})
	bar.Voices[0].Elements[3] = &model.Rest{Dur: model.Duration{Num: 1, Den: 4}}
	s := chordScore([]*model.Measure{bar})
	times, _ := chordStrikes(t, s)
	if len(times) != 3 || times[0] != 0 || times[1] != 0.5 || times[2] != 1 {
		t.Errorf("struck at %v, want on the three slashes and not on the rest", times)
	}
}

// A chord named on two staves at once is heard once, and the chord staff's
// is the one heard.
func TestAChordOnTwoStavesIsHeardOnce(t *testing.T) {
	s := chordScore(
		[]*model.Measure{chordBar(false, [2]string{"C", ""})},
		[]*model.Measure{chordBar(false, [2]string{"A", "m"})},
	)
	s.Parts[1].ChordStaff = true
	_, at := chordStrikes(t, s)
	if got := midis(at[0]); !sameInts(got, []int{45, 57, 60, 64}) {
		t.Errorf("heard %v, want the chord staff's Am alone", got)
	}
}

// The bass after a slash is the one played low, and a quality this does not
// know is played as the longest part of it that it does.
func TestChordVoicing(t *testing.T) {
	if got := chordVoicing(&model.ChordSymbol{Root: "C", Quality: "maj7", Bass: "E"}); !sameInts(got, []int{40, 55, 59, 60, 64}) {
		t.Errorf("Cmaj7/E is %v, want E2 under G B C E", got)
	}
	if got := chordVoicing(&model.ChordSymbol{Root: "B♭", Quality: "7(b9,#11)"}); !sameInts(got, []int{46, 56, 58, 62, 65}) {
		t.Errorf("B♭7(b9,#11) is %v, want B♭2 under the B♭7 it begins with", got)
	}
	if got := chordVoicing(&model.ChordSymbol{Text: "N.C."}); got != nil {
		t.Errorf("N.C. plays %v", got)
	}
	if got := chordVoicing(&model.ChordSymbol{Root: "H"}); got != nil {
		t.Errorf("a root that is not a note plays %v", got)
	}
}

// The setting is the score's, and travels through the endpoint.
func TestChordSoundIsSetThroughTheEndpoint(t *testing.T) {
	h := newHarness(t)
	h.post("/api/chordsound?play=1&program=26&level=0.5")
	cs := h.app.score.ChordSound
	if !cs.Play || cs.Program != 26 || cs.Level != 0.5 {
		t.Errorf("the score says %+v", cs)
	}
}
