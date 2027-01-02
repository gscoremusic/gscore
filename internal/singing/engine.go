/*
 * engine.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package singing

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"sync"

	"github.com/stricaud/gscore/internal/ort"
)

// Engine sings. It holds the library the models are run by, and the models
// it has opened so far, which stay open: a voice is half a gigabyte of
// them, and a line is sung many times while a score is worked on.
type Engine struct {
	rt *ort.Runtime

	// Vocoder finds the folder of a vocoder by its name, among those that
	// have been fetched. A voice that brings its own is not asked.
	Vocoder func(name string) string

	// Pronunciation finds the folder of a pronunciation — how the words of
	// a language no voice brings a list of are said, see pronounce.go — by
	// its name. Empty where it is not to be had, and the words are then
	// sung on a plain vowel.
	Pronunciation func(name string) string

	// Steps is how many steps the models that work by refinement take. More
	// is a little finer and a good deal slower.
	Steps int

	mu       sync.Mutex
	sessions map[string]*ort.Session
	said     map[string]*pronouncer // by folder
}

// NewEngine is an engine on a library that has been opened.
func NewEngine(rt *ort.Runtime) *Engine {
	return &Engine{rt: rt, Steps: 10, sessions: map[string]*ort.Session{}, said: map[string]*pronouncer{}}
}

// Sung is a line, sung.
type Sung struct {
	// PCM is the sound, one channel, at Rate samples a second.
	PCM  []float32
	Rate int
	// Lead is how much of the sound comes before the first note begins:
	// the consonants that lead into it, and a breath of silence.
	Lead float64
	// Unknown is the words the voice's dictionary did not have, which were
	// sung on a plain vowel.
	Unknown []string
}

// session is a model, opened once.
func (e *Engine) session(path string) (*ort.Session, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if s := e.sessions[path]; s != nil {
		return s, nil
	}
	s, err := e.rt.NewSession(path, 0)
	if err != nil {
		return nil, err
	}
	e.sessions[path] = s
	return s, nil
}

// pronouncer is what says how a language's words are pronounced, opened
// once, or nothing where the language has none or it is not on the disk.
func (e *Engine) pronouncer(lang string) *pronouncer {
	if name := PronunciationOf(lang); name != "" {
		return e.pronunciation(name)
	}
	return nil
}

// pronunciation is one pronunciation, by its name, with the one it has
// behind it where it has one.
func (e *Engine) pronunciation(name string) *pronouncer {
	if e.Pronunciation == nil {
		return nil
	}
	dir := e.Pronunciation(name)
	if dir == "" {
		return nil
	}
	dir = filepath.Clean(dir)
	e.mu.Lock()
	p, tried := e.said[dir]
	e.mu.Unlock()
	if tried {
		return p
	}
	whole := true
	if model, err := e.session(filepath.Join(dir, pronModel)); err == nil {
		p, _ = openPronouncer(dir, name, model)
	}
	if behind := spellings[name].behind; p != nil && behind != "" {
		// Without the one behind it, it still says the words, less well:
		// it is used as it is, and opened again when that one has come.
		p.behind = e.pronunciation(behind)
		whole = p.behind != nil
	}
	if whole {
		// Kept, and one that cannot be read kept as nothing: it is not
		// tried again at every line.
		e.mu.Lock()
		e.said[dir] = p
		e.mu.Unlock()
	}
	return p
}

// Forget closes the models opened from a folder, so that the folder can be
// taken away.
func (e *Engine) Forget(dir string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	prefix := filepath.Clean(dir) + string(filepath.Separator)
	for path, s := range e.sessions {
		if strings.HasPrefix(path, prefix) {
			s.Close()
			delete(e.sessions, path)
		}
	}
	for folder := range e.said {
		if strings.HasPrefix(folder+string(filepath.Separator), prefix) {
			delete(e.said, folder)
		}
	}
}

// one is a single number for a model, in the shape the model takes it in:
// newer voices take it bare and older ones as a row of one.
func one(s *ort.Session, name string, t *ort.Tensor) *ort.Tensor {
	if s.Rank(name) == 1 {
		t.Shape = []int64{1}
	}
	return t
}

// sampling is how many steps a model is to take, said the way it wants it:
// as a count, or in older voices as how much faster than a thousand.
func (e *Engine) sampling(s *ort.Session, in map[string]*ort.Tensor) {
	steps := int64(e.Steps)
	if steps < 1 {
		steps = 10
	}
	if s.Takes("steps") {
		in["steps"] = one(s, "steps", ort.Int(steps))
	}
	if s.Takes("speedup") {
		speedup := int64(math.Max(1, float64(1000/steps)))
		for 1000%speedup != 0 && speedup > 1 {
			speedup--
		}
		in["speedup"] = one(s, "speedup", ort.Int(speedup))
	}
}

// spread is one speaker's numbers, repeated for every sound or every frame.
func spread(speaker []float32, n int) *ort.Tensor {
	out := make([]float32, 0, n*len(speaker))
	for i := 0; i < n; i++ {
		out = append(out, speaker...)
	}
	return ort.Floats(out, 1, int64(n), int64(len(speaker)))
}

func filled(n int, v float32) []float32 {
	out := make([]float32, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func trues(n int) []bool {
	out := make([]bool, n)
	for i := range out {
		out[i] = true
	}
	return out
}

// knows reports a sound every one of the voice's models can be given.
func (v *Voice) knows(sound string) bool {
	for _, st := range []*stage{v.acoustic, v.dur, v.pitch, v.variance} {
		if st == nil {
			continue
		}
		if _, ok := st.tokens[sound]; !ok {
			return false
		}
	}
	return true
}

// speech is how a voice says the words of a language: from its dictionary,
// and where the language's words are read from their letters, from that.
func (e *Engine) speech(v *Voice, lang string, dict *Dict) speech {
	sp := speech{say: dict.Sounds}
	p := e.pronouncer(lang)
	if p == nil {
		return sp
	}
	dict.adopt(p, langCode(lang), v.knows)
	sp.spelled = true
	// The voice's own list first: what is in it is said its way.
	sp.say = func(word string) []string {
		if s := dict.Sounds(word); len(s) > 0 {
			return s
		}
		return dict.voiced(p.say(word))
	}
	if mute := dict.voiced([]string{p.mute}); len(mute) == 1 && v.knows(mute[0]) {
		sp.mute = mute
	}
	return sp
}

// Sing sings a line: notes one after another with no silence between them,
// in the language named — one of the voice's, or empty for a voice of one.
func (e *Engine) Sing(v *Voice, lang string, notes []Note) (*Sung, error) {
	if len(notes) == 0 {
		return nil, errors.New("singing: there is nothing to sing")
	}
	dict, err := v.Dict(lang)
	if err != nil {
		return nil, err
	}
	frameMs := v.frameMs()
	last := notes[len(notes)-1]
	endMs := (last.Start + last.Dur) * 1000

	// ---- 1. The sounds, and how long each lasts.
	sp := e.speech(v, lang, dict)
	groups, unknown := spell(notes, sp, dict, v.knows)
	var sounds []string
	var wordDiv, midi []int64
	for _, g := range groups {
		sounds = append(sounds, g.sounds...)
		wordDiv = append(wordDiv, int64(len(g.sounds)))
		for range g.sounds {
			midi = append(midi, int64(g.tone))
		}
	}
	lengths := guess(groups, dict, frameMs)
	if v.dur != nil {
		if lengths, err = e.lengths(v, groups, sounds, wordDiv, midi, endMs, frameMs); err != nil {
			return nil, err
		}
	}
	starts := align(lengths, groups, endMs, frameMs)

	// The line as it is rendered: a little silence, the sounds, a little
	// silence.
	segs := []string{"SP"}
	segMs := []float64{headFrames * frameMs}
	for i, s := range sounds[1:] {
		end := endMs
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		segs = append(segs, s)
		segMs = append(segMs, end-starts[i])
	}
	segs = append(segs, "SP")
	segMs = append(segMs, tailFrames*frameMs)
	frames := msToFrames(segMs, frameMs)
	total := 0
	for _, f := range frames {
		total += int(f)
	}
	startMs := starts[0] - headFrames*frameMs

	// ---- 2. The pitch.
	pitch := glide(notes, startMs, frameMs, total)
	if v.pitch != nil {
		if pitch, err = e.pitch(v, dict, segs, frames, notes, startMs, frameMs, total); err != nil {
			return nil, err
		}
	}

	// ---- 3. Breathiness and the rest, where the voice is given them.
	curves := map[string]*ort.Tensor{}
	if v.variance != nil {
		if curves, err = e.curves(v, dict, segs, frames, pitch, total); err != nil {
			return nil, err
		}
	}

	// ---- 4. The spectrogram.
	acoustic, err := e.session(v.acoustic.model("acoustic"))
	if err != nil {
		return nil, err
	}
	tokens, langs, err := v.acoustic.number(segs)
	if err != nil {
		return nil, err
	}
	f0 := make([]float32, total)
	for i, p := range pitch {
		f0[i] = float32(440 * math.Pow(2, (float64(p)-69)/12))
	}
	in := map[string]*ort.Tensor{
		"tokens": ort.Ints(tokens), "languages": ort.Ints(langs),
		"durations": ort.Ints(frames), "f0": ort.Floats(f0),
		"gender": ort.Floats(make([]float32, total)), "velocity": ort.Floats(filled(total, 1)),
	}
	for _, name := range []string{"energy", "breathiness", "voicing", "tension"} {
		if !acoustic.Takes(name) {
			continue
		}
		c := curves[name+"_pred"]
		if c == nil {
			return nil, fmt.Errorf("singing: %s wants its %s given and has no model to work it out", v.Name, name)
		}
		in[name] = c
	}
	e.sampling(acoustic, in)
	if acoustic.Takes("depth") {
		depth := v.acoustic.cfg.number("max_depth", 0.6)
		if acoustic.Takes("steps") {
			// From nought to one.
			if depth > 1 {
				depth /= 1000
			}
			in["depth"] = one(acoustic, "depth", ort.Float(float32(math.Min(depth, 0.6))))
		} else {
			// Out of a thousand, and a multiple of the speed-up.
			if depth <= 1 {
				depth *= 1000
			}
			d := int64(math.Min(depth, 600))
			speedup := int64(math.Max(1, float64(d/int64(math.Max(1, float64(e.Steps))))))
			in["speedup"] = one(acoustic, "speedup", ort.Int(speedup))
			in["depth"] = one(acoustic, "depth", ort.Int(d/speedup*speedup))
		}
	}
	if acoustic.Takes("spk_embed") {
		speaker, err := v.acoustic.speaker()
		if err != nil || speaker == nil {
			return nil, fmt.Errorf("singing: %s wants a speaker and names none (%v)", v.Name, err)
		}
		in["spk_embed"] = spread(speaker, total)
	}
	out, err := acoustic.Run(in)
	if err != nil {
		return nil, err
	}
	mel := out["mel"]
	if mel == nil {
		return nil, fmt.Errorf("singing: %s gave no spectrogram", v.Name)
	}

	// ---- 5. The sound.
	dir := v.OwnVocoder()
	if dir == "" && e.Vocoder != nil {
		dir = e.Vocoder(v.VocoderName())
	}
	if dir == "" {
		return nil, fmt.Errorf("singing: the vocoder %q, which %s is made for, is not here", v.VocoderName(), v.Name)
	}
	vcfg := readConfig(filepath.Join(dir, "vocoder.yaml"))
	vocoder, err := e.session(filepath.Join(dir, filepath.FromSlash(vcfg.str("model"))))
	if err != nil {
		return nil, err
	}
	// A spectrogram in one base of logarithm for a vocoder that reads the
	// other is the same picture on another scale.
	if a, b := v.acoustic.cfg.str("mel_base"), vcfg.str("mel_base"); a != b && a != "" && b != "" {
		scale := float32(math.Ln10)
		if a == "e" {
			scale = 1 / scale
		}
		for i := range mel.F {
			mel.F[i] *= scale
		}
	}
	out, err = vocoder.Run(map[string]*ort.Tensor{"mel": mel, "f0": ort.Floats(f0)})
	if err != nil {
		return nil, err
	}
	wave := out[vocoder.Outputs()[0]]
	return &Sung{
		PCM:     wave.F,
		Rate:    v.SampleRate(),
		Lead:    (notes[0].Start*1000 - startMs) / 1000,
		Unknown: unknown,
	}, nil
}

// lengths asks the voice how long each sound lasts, in frames.
func (e *Engine) lengths(v *Voice, groups []group, sounds []string, wordDiv, midi []int64, endMs, frameMs float64) ([]float32, error) {
	tokens, langs, err := v.dur.number(sounds)
	if err != nil {
		return nil, err
	}
	wordDur := msToFrames(spans(groups, endMs), frameMs)
	linguistic, err := e.session(v.dur.model("linguistic"))
	if err != nil {
		return nil, err
	}
	enc, err := linguistic.Run(map[string]*ort.Tensor{
		"tokens": ort.Ints(tokens), "languages": ort.Ints(langs),
		"word_div": ort.Ints(wordDiv), "word_dur": ort.Ints(wordDur),
	})
	if err != nil {
		return nil, err
	}
	model, err := e.session(v.dur.model("dur"))
	if err != nil {
		return nil, err
	}
	in := map[string]*ort.Tensor{
		"encoder_out": enc["encoder_out"], "x_masks": enc["x_masks"],
		"ph_midi":  ort.Ints(midi),
		"word_div": ort.Ints(wordDiv), "word_dur": ort.Ints(wordDur),
	}
	if model.Takes("spk_embed") {
		speaker, err := v.dur.speaker()
		if err != nil || speaker == nil {
			return nil, fmt.Errorf("singing: %s wants a speaker and names none (%v)", v.Name, err)
		}
		in["spk_embed"] = spread(speaker, len(sounds))
	}
	out, err := model.Run(in)
	if err != nil {
		return nil, err
	}
	pred := out[model.Outputs()[0]]
	if pred == nil || len(pred.F) != len(sounds) {
		return nil, fmt.Errorf("singing: %s gave lengths for the wrong number of sounds", v.Name)
	}
	return pred.F, nil
}

// encode runs the first half of a stage, which reads the sounds, and
// answers what the second half is given from it.
func (e *Engine) encode(st *stage, dict *Dict, segs []string, frames []int64) (map[string]*ort.Tensor, error) {
	tokens, langs, err := st.number(segs)
	if err != nil {
		return nil, err
	}
	linguistic, err := e.session(st.model("linguistic"))
	if err != nil {
		return nil, err
	}
	in := map[string]*ort.Tensor{
		"tokens": ort.Ints(tokens), "languages": ort.Ints(langs), "ph_dur": ort.Ints(frames),
	}
	if linguistic.Takes("word_div") {
		div, dur := wordsOf(segs, frames, dict)
		in["word_div"], in["word_dur"] = ort.Ints(div), ort.Ints(dur)
	}
	return linguistic.Run(in)
}

// pitch asks the voice for the curve the pitch follows, a value to a frame,
// in semitones on the MIDI scale.
func (e *Engine) pitch(v *Voice, dict *Dict, segs []string, frames []int64, notes []Note, startMs, frameMs float64, total int) ([]float32, error) {
	enc, err := e.encode(v.pitch, dict, segs, frames)
	if err != nil {
		return nil, err
	}
	model, err := e.session(v.pitch.model("pitch"))
	if err != nil {
		return nil, err
	}
	noteDur, noteMidi, noteRest := timeline(notes, startMs, frameMs, int64(total))
	in := map[string]*ort.Tensor{
		"encoder_out": enc["encoder_out"], "ph_dur": ort.Ints(frames),
		"note_midi": ort.Floats(noteMidi), "note_dur": ort.Ints(noteDur), "note_rest": ort.Bools(noteRest),
		"pitch": ort.Floats(filled(total, 60)), "expr": ort.Floats(filled(total, 1)),
		"retake": ort.Bools(trues(total)),
	}
	e.sampling(model, in)
	if model.Takes("spk_embed") {
		speaker, err := v.pitch.speaker()
		if err != nil || speaker == nil {
			return nil, fmt.Errorf("singing: %s wants a speaker and names none (%v)", v.Name, err)
		}
		in["spk_embed"] = spread(speaker, total)
	}
	out, err := model.Run(in)
	if err != nil {
		return nil, err
	}
	pred := out[model.Outputs()[0]]
	if pred == nil || len(pred.F) != total {
		return nil, fmt.Errorf("singing: %s gave a pitch curve of the wrong length", v.Name)
	}
	return pred.F, nil
}

// curves asks the voice for the curves its sound is shaped by — how breathy,
// how voiced, how tense, how loud — whichever of them it works with.
func (e *Engine) curves(v *Voice, dict *Dict, segs []string, frames []int64, pitch []float32, total int) (map[string]*ort.Tensor, error) {
	enc, err := e.encode(v.variance, dict, segs, frames)
	if err != nil {
		return nil, err
	}
	model, err := e.session(v.variance.model("variance"))
	if err != nil {
		return nil, err
	}
	in := map[string]*ort.Tensor{
		"encoder_out": enc["encoder_out"], "ph_dur": ort.Ints(frames), "pitch": ort.Floats(pitch),
	}
	count := 0
	for _, name := range []string{"energy", "breathiness", "voicing", "tension"} {
		if model.Takes(name) {
			in[name] = ort.Floats(make([]float32, total))
			count++
		}
	}
	if count == 0 {
		return map[string]*ort.Tensor{}, nil
	}
	in["retake"] = ort.Bools(trues(total*count), 1, int64(total), int64(count))
	e.sampling(model, in)
	if model.Takes("spk_embed") {
		speaker, err := v.variance.speaker()
		if err != nil || speaker == nil {
			return nil, fmt.Errorf("singing: %s wants a speaker and names none (%v)", v.Name, err)
		}
		in["spk_embed"] = spread(speaker, total)
	}
	return model.Run(in)
}
