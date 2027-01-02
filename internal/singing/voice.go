/*
 * voice.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Package singing sings a line of notes and words with a DiffSinger voice.
//
// A DiffSinger voice is a folder of models that somebody trained on a
// singer and gave away: the community makes them for OpenUtau, and the
// folder is laid out the way OpenUtau reads it. Singing a phrase with one
// is five steps, each a model — how long every sound lasts, the curve the
// pitch follows, how breathy and how voiced it is, the spectrogram, and the
// sound — and this package is those five steps, fed from notes and
// syllables. The models are run by ONNX Runtime, through package ort.
//
// The steps, and what each model is given, follow OpenUtau's own reading of
// these voices (OpenUtau.Core/DiffSinger, MIT), since a voice is made to
// sound right there.
package singing

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// stage is one of a voice's models with what belongs to it: its settings,
// the number it knows each sound by, and the number of each language.
type stage struct {
	dir    string
	cfg    config
	tokens map[string]int64
	langs  map[string]int64
}

// Voice is a singing voice, as a folder on the disk.
type Voice struct {
	// Dir is the folder, and Name what the voice is called.
	Dir  string
	Name string

	acoustic *stage
	dur      *stage // how long each sound lasts; nil where the voice leaves it to us
	pitch    *stage // the pitch curve; nil likewise
	variance *stage // breathiness and the rest; nil likewise

	mu     sync.Mutex
	dicts  map[string]*Dict
	langs  []string // what Languages answers, once it has been worked out
	listed bool
}

// IsVoice reports that a folder holds a voice: its settings are there.
func IsVoice(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "dsconfig.yaml"))
	return err == nil
}

// Open reads a voice's folder. Nothing heavy is loaded: the models are
// opened when the voice first sings.
func Open(dir string) (*Voice, error) {
	if !IsVoice(dir) {
		return nil, fmt.Errorf("singing: %s is not a DiffSinger voice (it has no dsconfig.yaml)", dir)
	}
	v := &Voice{Dir: dir, Name: voiceName(dir), dicts: map[string]*Dict{}}
	var err error
	if v.acoustic, err = openStage(dir); err != nil {
		return nil, err
	}
	if v.acoustic.cfg.str("acoustic") == "" {
		return nil, fmt.Errorf("singing: %s names no acoustic model", dir)
	}
	for _, sub := range []struct {
		name string
		into **stage
		key  string
	}{{"dsdur", &v.dur, "dur"}, {"dspitch", &v.pitch, "pitch"}, {"dsvariance", &v.variance, "variance"}} {
		folder := filepath.Join(dir, sub.name)
		if !IsVoice(folder) {
			continue
		}
		st, err := openStage(folder)
		if err != nil {
			return nil, err
		}
		if st.cfg.str(sub.key) != "" {
			*sub.into = st
		}
	}
	return v, nil
}

func openStage(dir string) (*stage, error) {
	st := &stage{dir: dir, cfg: readConfig(filepath.Join(dir, "dsconfig.yaml"))}
	name := st.cfg.str("phonemes")
	if name == "" {
		name = "phonemes.txt"
	}
	var err error
	if st.tokens, err = readNumbers(filepath.Join(dir, name)); err != nil {
		return nil, fmt.Errorf("singing: the list of sounds of %s: %w", dir, err)
	}
	if name := st.cfg.str("languages"); name != "" {
		// A voice of one language may have no such list.
		st.langs, _ = readNumbers(filepath.Join(dir, name))
	}
	return st, nil
}

// readNumbers reads the number of each sound, or of each language: a JSON
// object, or in older voices a plain list, a name to a line, numbered from
// nought.
func readNumbers(path string) (map[string]int64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, err
		}
		return out, nil
	}
	sc := bufio.NewScanner(strings.NewReader(strings.TrimPrefix(string(data), "\ufeff")))
	for i := int64(0); sc.Scan(); i++ {
		if name := strings.TrimSpace(sc.Text()); name != "" {
			out[name] = i
		}
	}
	return out, nil
}

// voiceName is what a voice calls itself, which character.txt says in a
// line "name=…". One that does not say is called by its folder.
func voiceName(dir string) string {
	if data, err := os.ReadFile(filepath.Join(dir, "character.txt")); err == nil {
		for _, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
			if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && strings.EqualFold(strings.TrimSpace(key), "name") {
				if value = strings.TrimSpace(value); value != "" {
					return value
				}
			}
		}
	}
	if name := readConfig(filepath.Join(dir, "character.yaml")).str("name"); name != "" {
		return name
	}
	return filepath.Base(dir)
}

// model is the path of one of a stage's models, by the key its settings
// name it under.
func (st *stage) model(key string) string {
	return filepath.Join(st.dir, filepath.FromSlash(st.cfg.str(key)))
}

// number is the numbers a stage knows sounds by, and the language of each.
func (st *stage) number(sounds []string) (tokens, langs []int64, err error) {
	tokens = make([]int64, len(sounds))
	langs = make([]int64, len(sounds))
	for i, s := range sounds {
		t, ok := st.tokens[s]
		if !ok {
			return nil, nil, fmt.Errorf("singing: the voice has no sound %q (%s)", s, filepath.Base(st.dir))
		}
		tokens[i] = t
		if lang, _, ok := strings.Cut(s, "/"); ok {
			langs[i] = st.langs[lang]
		}
	}
	return tokens, langs, nil
}

// Languages is the languages the voice can be given words in, by the names
// the voice files its dictionaries under — "en", "ja", and sometimes a name
// with the dictionary's maker in it. They are those it brings a dictionary
// of words for, and those it brings only the sounds of where there is a
// program to turn words into them: see pronounce.go.
//
// A voice lists more languages than that. For the rest it brings the sounds
// and no words, and nothing here can say the words: a line in such a
// language would be sung on "la", and the language is not offered.
func (v *Voice) Languages() []string {
	v.mu.Lock()
	known, out := v.listed, v.langs
	v.mu.Unlock()
	if known {
		return out
	}
	for _, dir := range v.dictDirs() {
		found, _ := filepath.Glob(filepath.Join(dir, "dsdict-*.yaml"))
		// A language whose words a program says, by the dictionary the
		// voice is given them through. Where it brings more than one for a
		// language, the plainly named one: its program has the longer list
		// of words, and reads the rest of them better.
		said := map[string]string{}
		for _, f := range found {
			name := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "dsdict-"), ".yaml")
			code := langCode(name)
			switch {
			case hasWords(f, code):
				out = append(out, name)
			case PronunciationOf(name) != "":
				if other, ok := said[code]; !ok || len(name) < len(other) {
					said[code] = name
				}
			}
		}
		for _, name := range said {
			out = append(out, name)
		}
		if len(out) > 0 {
			break
		}
	}
	sort.Strings(out)
	v.mu.Lock()
	v.listed, v.langs = true, out
	v.mu.Unlock()
	return out
}

// hasWords reports a dictionary that is one: hundreds of words or syllables
// of its language. See Dict.words for what the others are.
func hasWords(path, code string) bool {
	d, err := readDict(path)
	return err == nil && d.words(code) >= 200
}

// VocoderName is the vocoder the voice was made for: the model that turns
// its spectrograms into sound, which is shared between voices and fetched
// apart from them.
func (v *Voice) VocoderName() string { return v.acoustic.cfg.str("vocoder") }

// OwnVocoder is the folder of a vocoder the voice brings with it, or empty.
func (v *Voice) OwnVocoder() string {
	dir := filepath.Join(v.Dir, "dsvocoder")
	if _, err := os.Stat(filepath.Join(dir, "vocoder.yaml")); err == nil {
		return dir
	}
	return ""
}

// SampleRate is the rate of the sound the voice makes.
func (v *Voice) SampleRate() int { return int(v.acoustic.cfg.number("sample_rate", 44100)) }

// frameMs is how long one frame of the voice's models lasts.
func (v *Voice) frameMs() float64 {
	return v.acoustic.cfg.number("hop_size", 512) / float64(v.SampleRate()) * 1000
}

func (v *Voice) dictDirs() []string {
	dirs := []string{v.Dir}
	if v.dur != nil {
		dirs = []string{v.dur.dir, v.Dir}
	}
	return dirs
}

// Dict is the voice's dictionary for a language, read the first time it is
// asked for. A language the voice has no dictionary of its own for is read
// from the one it has for all.
func (v *Voice) Dict(lang string) (*Dict, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if d := v.dicts[lang]; d != nil {
		return d, nil
	}
	var names []string
	if lang != "" {
		names = append(names, "dsdict-"+lang+".yaml")
	}
	names = append(names, "dsdict.yaml")
	for _, dir := range v.dictDirs() {
		for _, name := range names {
			path := filepath.Join(dir, name)
			if _, err := os.Stat(path); err != nil {
				continue
			}
			d, err := readDict(path)
			if err != nil {
				return nil, fmt.Errorf("singing: the dictionary %s: %w", path, err)
			}
			v.dicts[lang] = d
			return d, nil
		}
	}
	return nil, fmt.Errorf("singing: %s has no dictionary", v.Name)
}

// speaker is the first of the voices a multi-voice model holds, as the
// numbers the model knows it by — or nothing for a model of one voice.
func (st *stage) speaker() ([]float32, error) {
	names := st.cfg.list("speakers")
	if len(names) == 0 {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(st.dir, filepath.FromSlash(names[0])+".emb"))
	if err != nil {
		return nil, fmt.Errorf("singing: the voice's speaker: %w", err)
	}
	out := make([]float32, len(data)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:]))
	}
	return out, nil
}
