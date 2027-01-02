/*
 * pronounce.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package singing

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/stricaud/gscore/internal/ort"
)

// Words into sounds, for a language whose voices bring no list of words.
//
// A voice that sings English brings a dictionary: every word, and the sounds
// it is said in. A voice that sings German brings the sounds and no words —
// German builds its words as it goes, and no list holds them — and leaves
// the spelling to a program. OpenUtau has one for each such language, and
// the voices are made to be fed by it: a list of common words, and for
// every other word a small model that reads the letters and answers the
// sounds. The voice's own dictionary then says which of its sounds each of
// the program's is.
//
// This is that program, reading OpenUtau's files (OpenUtau.Core/G2p, MIT):
// dict.txt, the words; phones.txt, which sounds are vowels; g2p.onnx, the
// model. They are not part of gscore and are fetched when a staff is first
// sung in the language; see pronunciation in internal/app/singers.go.

// spelling is what a pronunciation's model counts in: the number it knows
// each letter by, and the sound each number it answers stands for. The
// first four of each are marks of the model's own.
type spelling struct {
	letters []string
	sounds  []string
	// respell is letters the model does not know, and how to write them in
	// letters it does.
	respell []string
	// mute is the sound of an e that is written and not said, where the
	// language has one — which is said when it is sung: see sungOut.
	mute string
	// behind names another pronunciation, asked for the words this one's
	// list does not have in place of this one's model, and heard says which
	// of this one's sounds each of the other's is.
	behind string
	heard  map[string][]string
}

// pronunciations are the languages whose words a model says, by the name a
// voice files its dictionary for them under, each with the name of the
// pronunciation that says them. German has two, which differ in the sounds
// they answer in; a voice says which it was made for by the dictionary it
// brings. French has two as well, and the voices are all made for the
// newer, whatever they call their dictionary.
var pronunciations = map[string]string{
	"de":              "de",
	"de-marzipan":     "de-marzipan",
	"fr":              "fr-millefeuille",
	"fr-millefeuille": "fr-millefeuille",
}

// spellings are the pronunciations, by the names OpenUtau's files have. The
// tables are OpenUtau's, one to a model (GermanG2p.cs, GermanMarzipanG2p.cs,
// FrenchMillefeuilleG2p.cs, FrenchG2p.cs).
//
// The newer French one is not left to itself. Its list of words is good
// and short, and its model says the letters French writes and does not
// say: "dormez" with its z, "matines" with its s. The older one's model
// reads those as they are said, so a word the newer list lacks is asked of
// the older, and answered in the newer's sounds, which are the ones the
// voices have.
var spellings = map[string]spelling{
	"de": {
		letters: []string{
			"", "", "", "", "2", "3", "/", "a", "b", "c", "d", "e",
			"f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p",
			"q", "r", "s", "t", "u", "v", "w", "x", "y", "z",
			"ä", "ë", "ö", "ü", "ß", "ê", "î", "ô", "á", "é",
			"í", "ú", "à", "è", "ù", "ę",
		},
		sounds: []string{
			"", "", "", "", "aa", "ae", "ah", "ao", "aw", "ax", "ay",
			"b", "cc", "ch", "d", "dh", "ee", "eh", "er", "ex", "f",
			"g", "hh", "ih", "iy", "jh", "k", "l", "m", "n", "ng",
			"oe", "ohh", "ooh", "oy", "p", "pf", "q", "r", "rr", "s",
			"sh", "t", "th", "ts", "ue", "uh", "uw", "v", "w", "x",
			"y", "yy", "z", "zh",
		},
	},
	"de-marzipan": {
		letters: []string{
			"", "", "", "", "a", "b", "c", "d", "e", "f", "g", "h",
			"i", "j", "k", "l", "m", "n", "o", "p", "q", "r", "s",
			"t", "u", "v", "w", "x", "y", "z", "ä", "ö", "ü", "ß",
		},
		sounds: []string{
			"", "", "", "", "a", "er", "eh", "e", "ih", "i", "uh",
			"u", "oh", "o", "ueh", "ue", "oeh", "oe", "ex", "ei", "au",
			"eu", "w", "j", "p", "t", "k", "f", "s", "sh", "ch",
			"xh", "h", "pf", "ts", "tsh", "th", "m", "n", "ng", "b",
			"d", "g", "v", "z", "l", "r", "dsh", "zh", "rh", "rr",
			"rx", "dh", "q", "vf", "cl",
		},
	},
	"fr-millefeuille": {
		letters: []string{
			"", "", "", "", "'", "-", "a", "b", "c", "d", "e", "f",
			"g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q",
			"r", "s", "t", "u", "v", "w", "x", "y", "z", "é",
			"è", "ê", "à", "â", "î", "ô", "ù", "û", "ç", "œ",
			"ï", "(", ")", "0", "1", "2", "3", "4", "5", "6",
			"7", "8", "9",
		},
		sounds: []string{
			"", "", "", "", "ah", "eh", "ae", "ee", "oe", "ih", "oh", "oo", "ou",
			"uh", "en", "in", "on", "uy", "y", "w", "f", "k", "p", "s", "sh",
			"t", "h", "b", "d", "g", "l", "m", "n", "r", "v", "z", "j", "ng", "q",
		},
		mute:   "ee",
		behind: "fr",
		heard: map[string][]string{
			"aa": {"ah"}, "ai": {"ae"}, "an": {"en"}, "au": {"oh"}, "bb": {"b"},
			"ch": {"sh"}, "dd": {"d"}, "ee": {"ee"}, "ei": {"eh"}, "eu": {"ee"},
			"ff": {"f"}, "gg": {"g"}, "gn": {"n", "y"}, "ii": {"ih"}, "in": {"in"},
			"jj": {"j"}, "kk": {"k"}, "ll": {"l"}, "mm": {"m"}, "nn": {"n"},
			"oe": {"oe"}, "on": {"on"}, "oo": {"oo"}, "ou": {"ou"}, "pp": {"p"},
			"rr": {"r"}, "ss": {"s"}, "tt": {"t"}, "un": {"in"}, "uu": {"uh"},
			"uy": {"uy"}, "vv": {"v"}, "ww": {"w"}, "yy": {"y"}, "zz": {"z"},
		},
	},
	"fr": {
		letters: []string{
			"", "", "", "", "-", "a", "b", "c", "d", "e", "f", "g",
			"h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r",
			"s", "t", "u", "v", "w", "x", "y", "z", "à", "á", "â", "ä",
			"æ", "ç", "è", "é", "ê", "ë", "î", "ï", "ñ", "ô", "ö",
			"ù", "ú", "û", "ü", "ÿ",
		},
		sounds: []string{
			"", "", "", "", "aa", "ai", "an", "au", "bb", "ch", "dd",
			"ee", "ei", "eu", "ff", "gg", "gn", "ii", "in", "jj", "kk",
			"ll", "mm", "nn", "oe", "on", "oo", "ou", "pp", "rr", "ss",
			"tt", "un", "uu", "uy", "vv", "ww", "yy", "zz",
		},
		respell: []string{"œ", "oe"},
	},
}

// PronunciationOf is the name of the pronunciation that says a language's
// words, by the name a voice files its dictionary under — or nothing, for a
// language there is none for.
func PronunciationOf(lang string) string { return pronunciations[lang] }

// The three files of a pronunciation.
const (
	pronWords = "dict.txt"
	pronKinds = "phones.txt"
	pronModel = "g2p.onnx"
)

// IsPronunciation reports a folder that holds a pronunciation.
func IsPronunciation(dir string) bool {
	for _, name := range []string{pronWords, pronKinds, pronModel} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return false
		}
	}
	return true
}

// pronouncer says how the words of one language are pronounced, in the
// sounds of its model — which are not yet a voice's: see Dict.adopt.
type pronouncer struct {
	words   map[string][]string
	vowel   map[string]bool
	letters map[rune]int32
	sounds  []string
	respell *strings.Replacer
	mute    string
	model   *ort.Session
	// behind is asked for what the list does not have, where there is one,
	// and heard is its sounds as this one's.
	behind *pronouncer
	heard  map[string][]string

	mu   sync.Mutex
	said map[string][]string // what the model answered, kept
}

// openPronouncer reads a pronunciation's folder.
func openPronouncer(dir, name string, model *ort.Session) (*pronouncer, error) {
	sp, ok := spellings[name]
	if !ok {
		return nil, fmt.Errorf("singing: there is no pronunciation called %q", name)
	}
	p := &pronouncer{
		words: map[string][]string{}, vowel: map[string]bool{}, letters: map[rune]int32{},
		sounds: sp.sounds, mute: sp.mute, heard: sp.heard, model: model, said: map[string][]string{},
		respell: strings.NewReplacer(sp.respell...),
	}
	for i, l := range sp.letters {
		for _, r := range l { // one letter, or none
			p.letters[r] = int32(i)
		}
	}
	err := eachLine(filepath.Join(dir, pronKinds), func(line string) {
		if f := strings.Fields(line); len(f) == 2 {
			p.vowel[f[0]] = f[1] == "vowel"
		}
	})
	if err != nil {
		return nil, err
	}
	err = eachLine(filepath.Join(dir, pronWords), func(line string) {
		// A word, two spaces, its sounds. A word said more than one way is
		// there once for each, numbered: the first is the one sung.
		word, sounds, ok := strings.Cut(line, "  ")
		if !ok || strings.HasPrefix(line, ";;;") || strings.Contains(word, "(") {
			return
		}
		p.words[strings.ToLower(word)] = strings.Fields(sounds)
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

func eachLine(path string, do func(line string)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	for first := true; sc.Scan(); first = false {
		line := strings.TrimSpace(sc.Text())
		if first {
			line = strings.TrimPrefix(line, "\ufeff")
		}
		if line != "" {
			do(line)
		}
	}
	return sc.Err()
}

// The model is asked for one sound at a time, and a word it will not finish
// is cut off here: no word has this many.
const mostSounds = 48

// say is the sounds of a word: from the list where the word is in it, and
// else what the model makes of its letters — or what another pronunciation
// does, where this one has one behind it. Nothing, for a word with no
// letter the model knows.
func (p *pronouncer) say(word string) []string {
	word = strings.ToLower(word)
	if s, ok := p.words[word]; ok {
		return s
	}
	// A word cut short before a vowel — the c' of "c'est" — is the word it
	// is short for without its mute e, and the rest is a word of its own.
	// Read as one they are misread, the models having seen few of them.
	if head, rest, cut := strings.Cut(word, "'"); cut && p.mute != "" && head != "" && rest != "" {
		lead := p.say(head + "e")
		if n := len(lead); n > 0 && lead[n-1] == p.mute {
			lead = lead[:n-1]
		}
		return append(append([]string(nil), lead...), p.say(rest)...)
	}
	if p.behind != nil {
		var out []string
		for _, s := range p.behind.say(word) {
			out = append(out, p.heard[s]...)
		}
		return out
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if s, ok := p.said[word]; ok {
		return s
	}
	s := p.read(p.respell.Replace(word))
	p.said[word] = s
	return s
}

// read asks the model. It goes along the letters, and at each is asked
// again and again for the next sound until it answers that the letter has
// no more — which it says with the number 2.
func (p *pronouncer) read(word string) []string {
	const next = 2
	var src []int32
	for _, r := range word {
		if i, ok := p.letters[r]; ok {
			src = append(src, i)
		}
	}
	if len(src) == 0 || p.model == nil {
		return nil
	}
	tgt := []int32{next}
	for at := int32(0); int(at) < len(src) && len(tgt) < mostSounds; {
		out, err := p.model.Run(map[string]*ort.Tensor{
			"src": ort.Ints32(src),
			"tgt": ort.Ints32(append([]int32(nil), tgt...)),
			"t":   ort.Ints32([]int32{at}, 1),
		})
		if err != nil {
			return nil
		}
		answer := out[p.model.Outputs()[0]]
		var sound int32
		switch {
		case answer != nil && len(answer.I32) > 0:
			sound = answer.I32[0]
		case answer != nil && len(answer.I) > 0:
			sound = int32(answer.I[0])
		default:
			return nil
		}
		if sound == next {
			at++
		} else {
			tgt = append(tgt, sound)
		}
	}
	var out []string
	for _, i := range tgt[1:] {
		if i >= 0 && int(i) < len(p.sounds) && p.sounds[i] != "" {
			out = append(out, p.sounds[i])
		}
	}
	return out
}

// adopt works out, once, which of the voice's sounds each of a
// pronouncer's is: the one the voice's dictionary names for it, and else
// the sound of the same name in the voice's way of writing a language's
// sounds — "de/a" for the German a — where the voice has one.
//
// A sound the dictionary does not say the kind of is taken for what the
// pronouncer says it is, since where a syllable falls on its note depends
// on which of its sounds is the vowel.
func (d *Dict) adopt(p *pronouncer, code string, has func(string) bool) {
	d.adopting.Do(func() {
		d.theirs = map[string]string{}
		for _, s := range p.sounds {
			if s == "" {
				continue
			}
			to := d.replace[s]
			if to == "" {
				if to = s; has(code + "/" + s) {
					to = code + "/" + s
				}
			}
			d.theirs[s] = to
			if _, known := d.kind[to]; !known {
				d.kind[to] = "stop"
				if p.vowel[s] {
					d.kind[to] = "vowel"
				}
			}
		}
	})
}

// voiced is a pronouncer's sounds as the voice's.
func (d *Dict) voiced(sounds []string) []string {
	out := make([]string, 0, len(sounds))
	for _, s := range sounds {
		if to := d.theirs[s]; to != "" {
			out = append(out, to)
		}
	}
	return out
}

// langCode is the language of a dictionary's name: "de" for "de-marzipan".
func langCode(name string) string {
	code, _, _ := strings.Cut(name, "-")
	return code
}
