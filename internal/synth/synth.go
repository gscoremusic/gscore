/*
 * synth.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Package synth turns a performance into sound, using recordings of real
// instruments.
//
// The editor's own player is built from oscillators, because it has to start
// making a noise the instant somebody presses play and it has nothing to load
// first. That is the right trade for playing along while you write and the
// wrong one for a recording somebody else will listen to, where what is
// wanted is a flute that sounds like a flute.
//
// A SoundFont is how that is done: a file of recorded notes with the rules
// for stretching them across the keyboard, which is what every hardware
// sampler has done since the 1990s and what the General MIDI programs the
// score already carries were written to index.
//
// Playing one is not this program's expertise, so it is not this program's
// code: MeltySynth does it, and does it the same way FluidSynth does. What
// is here is everything either side of that — which part plays through which
// soundfont, when every note starts and stops, and how the result is mixed.
package synth

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"sort"

	"github.com/sinshu/go-meltysynth/meltysynth"

	"github.com/stricaud/gscore/internal/midi"
)

// drumBank is the bank number a soundfont files its drum kits under. A kit
// is not a program among the others: the same patch number means a snare in
// one bank and a harpsichord in the other.
const drumBank = 128

// Font is a soundfont, read once and played by as many parts as point at it.
type Font struct {
	Path string
	Name string
	sf   *meltysynth.SoundFont
}

// Preset is one sound a font can make.
type Preset struct {
	Name    string `json:"name"`
	Bank    int    `json:"bank"`
	Program int    `json:"program"`
}

// LoadFont reads a soundfont from disk.
func LoadFont(path string) (*Font, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return LoadFontFrom(f, path)
}

// LoadFontFrom reads a soundfont from anywhere.
//
// where is what to call it if the file does not name itself, and what to say
// in an error. It need not be a path: the browser build has no disk and
// hands over the bytes it fetched.
func LoadFontFrom(r io.Reader, where string) (*Font, error) {
	sf, err := meltysynth.NewSoundFont(r)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", where, err)
	}
	name := sf.Info.BankName
	if name == "" {
		name = where
	}
	return &Font{Path: where, Name: name, sf: sf}, nil
}

// Recording is one of the recordings a font is made of, as it was put in.
type Recording struct {
	Name string
	// Rate is the samples per second it was recorded at, Root the key it
	// sounds at and Cents how far off that key it is.
	Rate, Root, Cents int
	Data              []int16
	// LoopStart and LoopEnd are the stretch a held key repeats, in frames
	// of Data. Both zero where it does not loop.
	LoopStart, LoopEnd int
}

// FontInstrument is one of the instruments in a font: what selects it and
// the recordings it is made of.
type FontInstrument struct {
	Name          string
	Bank, Program int
	Recordings    []Recording
}

// Instruments takes the font apart again: its instruments in the order the
// file has them, each with the recordings it plays.
//
// For a soundfont somebody recorded themselves, a note at a time, and now
// wants to hear a note of, play one again, or put beside another: the notes
// are in the file and nowhere else.
func (f *Font) Instruments() []FontInstrument {
	var out []FontInstrument
	for _, p := range f.sf.Presets {
		in := FontInstrument{
			Name: p.Name, Bank: int(p.BankNumber), Program: int(p.PatchNumber),
		}
		seen := map[*meltysynth.SampleHeader]bool{}
		for _, pr := range p.Regions {
			if pr == nil || pr.Instrument == nil {
				continue
			}
			for _, ir := range pr.Instrument.Regions {
				if ir == nil || ir.Sample == nil || seen[ir.Sample] {
					continue
				}
				seen[ir.Sample] = true
				if rec, ok := f.recording(ir.Sample); ok {
					in.Recordings = append(in.Recordings, rec)
				}
			}
		}
		out = append(out, in)
	}
	return out
}

// recording is one sample of the font as it was put in.
func (f *Font) recording(h *meltysynth.SampleHeader) (Recording, bool) {
	start, end := int(h.Start), int(h.End)
	if start < 0 || end <= start || end > len(f.sf.WaveData) {
		return Recording{}, false
	}
	rec := Recording{
		Name: h.Name, Rate: int(h.SampleRate),
		Root: int(h.OriginalPitch), Cents: int(h.PitchCorrection),
		Data: append([]int16(nil), f.sf.WaveData[start:end]...),
	}
	// A recording that does not loop says it loops the whole of itself,
	// which is how one is written: see package sf2.
	ls, le := int(h.StartLoop)-start, int(h.EndLoop)-start
	if ls >= 0 && le > ls && le <= end-start && !(ls == 0 && le == end-start) {
		rec.LoopStart, rec.LoopEnd = ls, le
	}
	return rec, true
}

// Presets lists what the font can play, in bank and program order.
func (f *Font) Presets() []Preset {
	out := make([]Preset, 0, len(f.sf.Presets))
	for _, p := range f.sf.Presets {
		out = append(out, Preset{
			Name: p.Name, Bank: int(p.BankNumber), Program: int(p.PatchNumber),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Bank != out[j].Bank {
			return out[i].Bank < out[j].Bank
		}
		return out[i].Program < out[j].Program
	})
	return out
}

// Lookup finds the sound a part will actually be played with, and says
// whether it is the one that was asked for.
//
// A font is not obliged to carry all 128 programs and most are nowhere near
// it: half the soundfonts in the world are one instrument, recorded by one
// person, filed at whichever program number they felt like. A violin
// soundfont whose single preset sits at program 0 is not a soundfont without
// a violin in it — but asking it for program 40, which is what General MIDI
// calls a violin, finds nothing.
//
// So an exact match wins, and failing that the font's first preset is used:
// if somebody points a staff at "Dark Violins.sf2" they mean to hear dark
// violins, whatever number is written inside the file. What they do not mean
// is silence, which is what a strict reading gives them. The second return
// says which of the two happened, so that the dialog can show a substitution
// as a substitution rather than quietly making one.
func (f *Font) Lookup(program int, drum bool) (Preset, bool) {
	bank := 0
	if drum {
		bank, program = drumBank, 0
	}
	for _, p := range f.sf.Presets {
		if int(p.BankNumber) == bank && int(p.PatchNumber) == program {
			return Preset{Name: p.Name, Bank: bank, Program: program}, true
		}
	}
	if presets := f.Presets(); len(presets) > 0 {
		return presets[0], false
	}
	return Preset{}, false
}

/*
 * Rendering
 */

// Options are the knobs on the recording itself.
type Options struct {
	// SampleRate in hertz. 44100 unless there is a reason.
	SampleRate int
	// Gain multiplies the mix before it is written, 1 for as it came out.
	Gain float64
	// Tail is how many seconds of room to leave after the last note ends,
	// so that a hall's reverb and a piano's decay are recorded rather than
	// cut off mid-ring.
	Tail float64
	// Reverb turns on the reverb and chorus the soundfont asks for. It is
	// what a soundfont is voiced to be heard through, so it is on unless
	// somebody wants the dry samples.
	Reverb bool
	// Normalize brings the loudest moment of the recording up to just under
	// full scale.
	//
	// A score for one instrument played at an ordinary dynamic comes out
	// around a tenth of full scale, which is correct and sounds like a
	// mistake: beside anything else on a phone or in a playlist it is
	// inaudible, and turning it up is the listener's problem rather than
	// ours. One number multiplies the whole recording, so every dynamic in
	// the piece stays exactly as far from every other.
	Normalize bool
	// Sung is the staves that are sung and not played: their notes count
	// towards how long the piece lasts, and none of them is sounded. What
	// they sing is mixed in through Stream.Add, or the last argument of
	// RenderWith.
	Sung map[int]bool
}

// DefaultOptions is a CD-quality recording with the room left on the end.
func DefaultOptions() Options {
	return Options{SampleRate: 44100, Gain: 1, Tail: 2.5, Reverb: true, Normalize: true}
}

// Render plays a performance and returns it as interleaved stereo samples.
//
// fonts says which part is played through which soundfont, by part index;
// anything not named there is played through fallback. Parts assigned to
// different fonts are rendered separately and mixed, which is the only way
// to have a piano from one library and strings from another in one recording.
func Render(song midi.Song, fonts map[int]*Font, fallback *Font, opt Options) ([]int16, error) {
	return RenderWith(song, fonts, fallback, opt, nil)
}

// RenderWith is Render with sound from outside the soundfonts mixed in: the
// staves in opt.Sung, sung.
func RenderWith(song midi.Song, fonts map[int]*Font, fallback *Font, opt Options, also Also) ([]int16, error) {
	if len(song.Notes) == 0 {
		return nil, errors.New("synth: there is nothing to play")
	}
	st, err := NewStream(song, fonts, fallback, opt, 0)
	if err != nil {
		return nil, err
	}
	st.Add(also)
	// Rendered whole, because a recording is weighed before it is written:
	// how loud the loudest moment turned out is not known until the last
	// one has been played.
	frames := int(st.Left()*float64(st.SampleRate())) + 1
	left := make([]float64, frames)
	right := make([]float64, frames)
	at := 0
	for at < frames {
		n := st.read(left[at:], right[at:])
		if n == 0 {
			break
		}
		at += n
	}
	return mixdown(left[:at], right[:at], opt.Gain, opt.Normalize), nil
}

// channelsFor gives every part a MIDI channel of its own.
//
// Sixteen is all there are, and the tenth is the drum channel whether anybody
// wants it or not, so a score with more parts than that has some of them
// sharing. Sharing is survivable — the parts have the same program far more
// often than not — and running out is not.
func channelsFor(notes []midi.Note) map[int]int {
	parts := map[int]bool{}
	var order []int
	drums := map[int]bool{}
	for _, n := range notes {
		if !parts[n.Part] {
			parts[n.Part] = true
			order = append(order, n.Part)
		}
		if n.Drum > 0 {
			drums[n.Part] = true
		}
	}
	sort.Ints(order)

	out := make(map[int]int, len(order))
	next := 0
	for _, p := range order {
		if drums[p] {
			out[p] = 9
			continue
		}
		if next == 9 {
			next++
		}
		out[p] = next % 16
		next++
	}
	return out
}

// bendsOf is the quarter tones each staff plays, as the cents they are
// bent by, in order: [-50 50] for a staff with notes a quarter tone either
// side of the keys, nothing for one that keeps to the keys. A drum is not
// bent.
func bendsOf(notes []midi.Note) map[int][]int {
	seen := map[[2]int]bool{}
	out := map[int][]int{}
	for _, n := range notes {
		if n.Cents == 0 || n.Drum > 0 || seen[[2]int{n.Part, n.Cents}] {
			continue
		}
		seen[[2]int{n.Part, n.Cents}] = true
		out[n.Part] = append(out[n.Part], n.Cents)
	}
	for _, c := range out {
		sort.Ints(c)
	}
	return out
}

// bentChannels gives every staff that plays quarter tones a channel for each
// way it bends, beside the one channels gave it: by part and cents.
//
// A bend is the whole channel's and not one note's. Bending the staff's own
// channel for a quarter-flat B would drag every note sounding with it a
// quarter tone down too — the rest of the chord, the held note in the other
// voice — and straightening it again cuts the B's own tail. So a channel is
// kept bent for each, with the staff's instrument on it, and the notes that
// want it are played there. Channels the staves have left over are used;
// where there are none, a quarter tone is played on the staff's own channel,
// unbent, as the nearest key, which is how it sounded before any of this.
func bentChannels(notes []midi.Note, channels map[int]int) map[[2]int]int {
	bends := bendsOf(notes)
	if len(bends) == 0 {
		return nil
	}
	used := map[int]bool{9: true}
	for _, ch := range channels {
		used[ch] = true
	}
	var parts []int
	for p := range bends {
		parts = append(parts, p)
	}
	sort.Ints(parts)
	out := map[[2]int]int{}
	next := 0
	for _, p := range parts {
		for _, c := range bends[p] {
			for next < 16 && used[next] {
				next++
			}
			if next >= 16 {
				return out
			}
			out[[2]int{p, c}] = next
			used[next] = true
		}
	}
	return out
}

// bendBy is the pitch wheel's two bytes for a bend of cents, at the range a
// channel starts with, two semitones either way: 8192 is the middle, and
// 8192 more is two hundred cents.
func bendBy(cents int) (lsb, msb int32) {
	v := 8192 + cents*8192/200
	v = max(0, min(16383, v))
	return int32(v & 0x7F), int32(v >> 7)
}

// fullScale is where the loudest moment of a recording is put: a hair under
// the top, which is where anything else you would play after it sits.
const fullScale = 0.89

// mixdown turns the mix into samples, at a sensible level and without
// clipping.
//
// Several parts summed can pass full scale even where none of them did, and
// a sample that passes full scale wraps round to the opposite extreme and
// cracks. Rather than clamp — which distorts the loudest moment, the one
// most likely to be listened to — the whole recording is scaled, which is
// what a mastering engineer would do with the fader.
func mixdown(left, right []float64, gain float64, normalize bool) []int16 {
	peak := 0.0
	for i := range left {
		peak = math.Max(peak, math.Abs(left[i]*gain))
		peak = math.Max(peak, math.Abs(right[i]*gain))
	}
	scale := gain
	switch {
	case peak == 0:
	case normalize:
		scale = gain * fullScale / peak
	case peak > 0.99:
		scale = gain * 0.99 / peak
	}

	out := make([]int16, 2*len(left))
	for i := range left {
		out[2*i] = sample(left[i] * scale)
		out[2*i+1] = sample(right[i] * scale)
	}
	return out
}

func sample(v float64) int16 {
	n := math.Round(v * 32767)
	if n > 32767 {
		n = 32767
	}
	if n < -32768 {
		n = -32768
	}
	return int16(n)
}
