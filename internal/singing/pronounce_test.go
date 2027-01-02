/*
 * pronounce_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package singing

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/ort"
)

// listed is a pronunciation with a list of words and no model: what it
// knows is what is in the list.
func listed(t *testing.T, name, words, kinds string) *pronouncer {
	t.Helper()
	dir := t.TempDir()
	for file, text := range map[string]string{pronWords: words, pronKinds: kinds, pronModel: ""} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if !IsPronunciation(dir) || IsPronunciation(t.TempDir()) {
		t.Fatal("a folder with the three files, and one without, were not told apart")
	}
	p, err := openPronouncer(dir, name, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const frenchWords = `;;; a few words
lune  l uh n
le  l ee
la  l ah
ce  s ee
est  eh
que  k ee
il  ih l
chantent  sh en t
samedi  s ah m d ih
sa  s ah
me  m ee
di  d ih
musique  m uh z ih k
promenade  p r oo m n ah d
pro  p r oo
nade  n ah d
vie(1)  v ee
vie  v ih
`

const frenchKinds = "ah\tvowel\nee\tvowel\neh\tvowel\nen\tvowel\nih\tvowel\noo\tvowel\nuh\tvowel\n" +
	"l\tliquid\nn\tnasal\nm\tnasal\ns\tfricative\nsh\tfricative\nt\tstop\nd\tstop\nk\tstop\nz\tfricative\np\tstop\nr\tliquid\nv\tfricative\n"

// A voice's dictionary for French: no words, and its own name for some of
// the sounds the words are read in.
const frenchDict = `symbols:
- {symbol: fr/ah, type: vowel}
- {symbol: fr/ee, type: vowel}
- {symbol: fr/uh, type: vowel}
- {symbol: fr/l, type: liquid}
- {symbol: fr/n, type: nasal}
replacements:
- {from: uh, to: fr/uh}
- {from: ee, to: fr/ee}
- from: l
  to: fr/l
- from: n
  to: fr/n
`

func TestAPronunciationSaysTheWordsInItsList(t *testing.T) {
	p := listed(t, "fr-millefeuille", frenchWords, frenchKinds)
	for word, want := range map[string]string{
		"lune": "l uh n", "Lune": "l uh n",
		// Said more than one way: the first, which is the one not numbered.
		"vie": "v ih",
		// Cut short before a vowel: the word it is short for without its
		// e, and then the rest.
		"c'est": "s eh", "qu'il": "k ih l",
		// Not in the list, and no model to ask.
		"zèbre": "",
	} {
		if got := strings.Join(p.say(word), " "); got != want {
			t.Errorf("%q is said %q, want %q", word, got, want)
		}
	}
	if !p.vowel["uh"] || p.vowel["l"] {
		t.Error("the vowels were not told from the rest")
	}
	if PronunciationOf("fr") != "fr-millefeuille" || PronunciationOf("de") != "de" || PronunciationOf("en") != "" {
		t.Error("which language is said by which pronunciation")
	}
}

func TestAPronunciationsSoundsBecomeTheVoices(t *testing.T) {
	p := listed(t, "fr-millefeuille", frenchWords, frenchKinds)
	d := dictOf(t, frenchDict)
	// The voice writes French sounds "fr/…", and has no en.
	has := func(s string) bool { return strings.HasPrefix(s, "fr/") }
	d.adopt(p, "fr", has)
	// Named by the dictionary; or the voice's sound of the same name; or,
	// where it has neither, the sound as it came.
	if got := d.voiced([]string{"l", "uh", "n", "ah", "en"}); !reflect.DeepEqual(got,
		[]string{"fr/l", "fr/uh", "fr/n", "fr/ah", "fr/en"}) {
		t.Errorf("heard as %v", got)
	}
	// What the dictionary does not say the kind of, the pronunciation does.
	if !d.Vowel("fr/en") || d.Vowel("fr/sh") || !d.Vowel("fr/ah") {
		t.Error("a vowel the dictionary does not list was not taken for one")
	}
}

// One pronunciation behind another is asked for what the first's list does
// not have, and answers in the first's sounds.
func TestAWordTheListLacksIsAskedOfThePronunciationBehind(t *testing.T) {
	p := listed(t, "fr-millefeuille", frenchWords, frenchKinds)
	p.behind = listed(t, "fr", "montagne  mm on tt aa gn\nlune  ll uu nn\n", "on\tvowel\naa\tvowel\n")
	for word, want := range map[string]string{
		"montagne": "m on t ah n y", // and not in the first's list
		"lune":     "l uh n",        // in it
	} {
		if got := strings.Join(p.say(word), " "); got != want {
			t.Errorf("%q is said %q, want %q", word, got, want)
		}
	}
	// Every sound the one behind can answer has a sound here.
	for _, s := range spellings["fr"].sounds {
		if s != "" && len(spellings["fr-millefeuille"].heard[s]) == 0 {
			t.Errorf("the older French %q has no newer sound", s)
		}
	}
}

// French is sung in more syllables than it is said in.
func TestAMuteEIsSungWhereItHasANote(t *testing.T) {
	p := listed(t, "fr-millefeuille", frenchWords, frenchKinds)
	d := dictOf(t, "symbols:\n- {symbol: SP, type: vowel}\n")
	d.adopt(p, "fr", func(string) bool { return false })
	sp := speech{say: func(w string) []string { return d.voiced(p.say(w)) }, spelled: true, mute: []string{"ee"}}
	line := func(words string) []string {
		var notes []Note
		for i, w := range strings.Fields(words) {
			notes = append(notes, Note{Key: 60, Start: float64(i) * 0.5, Dur: 0.5,
				Text: strings.TrimPrefix(w, "-"), Joins: strings.HasPrefix(w, "-")})
		}
		groups, unknown := spell(notes, sp, d, all)
		if len(unknown) > 0 {
			t.Errorf("%q: %v were not said", words, unknown)
		}
		return soundsOf(groups)
	}
	for words, want := range map[string][]string{
		// The e of lune on its own note, and none where it has no note.
		"lu -ne":  {"SP l", "uh n", "ee"},
		"lune le": {"SP l", "uh n l", "ee"},
		// The verb's ending, as silent and as sung.
		"chan -tent": {"SP sh", "en t", "ee"},
		// The u of que is not a vowel that would make it another syllable.
		"mu -si -que": {"SP m", "uh z", "ih k", "ee"},
		// A vowel short, and not for an e at its end: a syllable at a time.
		"sa -me -di":    {"SP s", "ah m", "ee d", "ih"},
		"pro -me -nade": {"SP p r", "oo m", "ee n", "ah d"},
		// A word cut short, a word, and a word with its e sung.
		"c'est la lu -ne": {"SP s", "eh l", "ah l", "uh n", "ee"},
	} {
		if got := line(words); !reflect.DeepEqual(got, want) {
			t.Errorf("%q is laid out %q, want %q", words, got, want)
		}
	}
	for syllable, want := range map[string]bool{
		"ne": true, "e": true, "ses": true, "tent": true, "que": true, "gues": true,
		"nade": false, "té": false, "ment": true, "les": true, "rue": false, "oie": false, "n": false,
	} {
		if isMute(syllable) != want {
			t.Errorf("isMute(%q) is %v", syllable, !want)
		}
	}
}

// With the library and the pronunciations at hand — GSCORE_ORT_LIB, and
// GSCORE_PRONUNCIATIONS, the folder they are kept in — the models are asked
// words that are in no list.
func TestWordsInNoListAreReadFromTheirLetters(t *testing.T) {
	lib, root := os.Getenv("GSCORE_ORT_LIB"), os.Getenv("GSCORE_PRONUNCIATIONS")
	if lib == "" || root == "" {
		t.Skip("GSCORE_ORT_LIB and GSCORE_PRONUNCIATIONS are not set")
	}
	rt, err := ort.Load(lib)
	if err != nil {
		t.Fatal(err)
	}
	e := NewEngine(rt)
	e.Pronunciation = func(name string) string { return filepath.Join(root, name) }
	for _, c := range []struct{ lang, word, want string }{
		{"de", "Götterfunken", "g ohh t ex f uh ng k ax n"},
		{"de", "Schmetterling", "sh m eh t ex l ih ng"},
		{"de-marzipan", "Näglein", "n eh g l ei n"},
		// The older French model, in the newer's sounds: none of the
		// letters French writes and does not say.
		{"fr", "matines", "m ah t ih n"},
		{"fr", "dormez", "d oo r m eh"},
		{"fr", "cœur", "k oe r"},
		{"fr", "l'oiseau", "l w ah z oh"},
	} {
		p := e.pronouncer(c.lang)
		if p == nil {
			t.Fatalf("there is no pronunciation for %s in %s", c.lang, root)
		}
		if _, in := p.words[strings.ToLower(c.word)]; in {
			t.Errorf("%q is in the list, and was to be a word that is not", c.word)
		}
		if got := strings.Join(p.say(c.word), " "); got != c.want {
			t.Errorf("%s %q is read %q, want %q", c.lang, c.word, got, c.want)
		}
	}
}
