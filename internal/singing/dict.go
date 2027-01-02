/*
 * dict.go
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
	"os"
	"strings"
	"sync"
)

// Dict is a voice's dictionary for one language: how each word, or each
// syllable, is said — and which of its sounds are vowels, which is what
// decides where in a note a sound falls.
type Dict struct {
	kind    map[string]string   // sound → vowel, liquid, stop, …
	entries map[string][]string // word → its sounds
	// replace is the voice's name for a sound of the program that pronounces
	// the language's words, where the voice leaves the words to one: see
	// pronounce.go.
	replace map[string]string

	adopting sync.Once
	theirs   map[string]string // that program's every sound → the voice's
}

// The dictionary of a language with a big vocabulary runs to millions of
// lines, so it is read a line at a time and not as a document: a symbol and
// its type, a word and its sounds, a sound and the voice's name for it, and
// nothing else is in it.
func readDict(path string) (*Dict, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	d := &Dict{
		kind:    map[string]string{"SP": "vowel", "AP": "vowel"},
		entries: map[string][]string{},
		replace: map[string]string{},
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<16), 1<<22)
	var symbol, word, from string
	inWord := false
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), " \t\r")
		body := strings.TrimLeft(line, " ")
		// Some voices write an item on one line, in braces:
		// - {grapheme: "star", phonemes: [s, t, aa, r]}
		if strings.HasPrefix(body, "- {") && strings.HasSuffix(body, "}") {
			item := flowMap(body[3 : len(body)-1])
			if s := item["symbol"]; s != "" {
				d.kind[s] = item["type"]
			} else if g := item["grapheme"]; g != "" {
				d.entries[g] = inlineList(item["phonemes"])
			} else if f := item["from"]; f != "" {
				d.replace[f] = item["to"]
			}
			inWord, from = false, ""
			continue
		}
		switch {
		case strings.HasPrefix(body, "- from:"):
			from, inWord = unquote(strings.TrimSpace(body[len("- from:"):])), false
		case strings.HasPrefix(body, "to:") && from != "":
			d.replace[from] = unquote(strings.TrimSpace(body[len("to:"):]))
			from = ""
		case strings.HasPrefix(body, "- symbol:"):
			symbol, inWord = unquote(strings.TrimSpace(body[len("- symbol:"):])), false
		case strings.HasPrefix(body, "type:") && !inWord:
			if symbol != "" {
				d.kind[symbol] = unquote(strings.TrimSpace(body[len("type:"):]))
			}
		case strings.HasPrefix(body, "- grapheme:"):
			word, inWord = unquote(strings.TrimSpace(body[len("- grapheme:"):])), true
			d.entries[word] = nil
		case strings.HasPrefix(body, "phonemes:") && inWord:
			if rest := strings.TrimSpace(body[len("phonemes:"):]); strings.HasPrefix(rest, "[") {
				d.entries[word] = inlineList(rest)
			}
		case strings.HasPrefix(body, "- ") && inWord:
			d.entries[word] = append(d.entries[word], unquote(strings.TrimSpace(body[2:])))
		}
	}
	return d, sc.Err()
}

// flowMap reads the inside of a one-line item: keys and values parted by
// commas, a value in square brackets keeping its own commas.
func flowMap(s string) map[string]string {
	out := map[string]string{}
	depth, from := 0, 0
	add := func(part string) {
		if key, value, ok := strings.Cut(part, ":"); ok {
			out[unquote(strings.TrimSpace(key))] = unquote(strings.TrimSpace(value))
		}
	}
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '[':
			depth++
		case c == ']':
			depth--
		case c == ',' && depth == 0:
			add(s[from:i])
			from = i + 1
		}
	}
	add(s[from:])
	return out
}

// Vowel reports that a sound is a vowel: the part of a syllable that falls
// on the note, with the consonants before it falling before the note.
func (d *Dict) Vowel(sound string) bool { return d.kind[sound] == "vowel" }

// glide reports a sound that leans on the vowel after it — the w of "twin"
// — and begins the note with it when a consonant comes before.
func (d *Dict) glide(sound string) bool {
	k := d.kind[sound]
	return k == "liquid" || k == "semivowel"
}

// Known reports that the dictionary has a sound at all.
func (d *Dict) Known(sound string) bool {
	_, ok := d.kind[sound]
	return ok
}

// Sounds is how a word is said, or nothing where the dictionary has not
// got it. A word is looked up as written, then in small letters.
func (d *Dict) Sounds(word string) []string {
	if s := d.entries[word]; len(s) > 0 {
		return s
	}
	return d.entries[strings.ToLower(word)]
}

// words is how many words or syllables of a language the dictionary has:
// its entries, less those said in the sounds of another language.
//
// A voice of many languages files a dictionary under each, and most of them
// hold no words: only the marks every one of its dictionaries begins with —
// a breath, a stop, and a few hundred syllables of whichever language the
// voice was first made in.
func (d *Dict) words(code string) int {
	n := 0
entries:
	for _, sounds := range d.entries {
		for _, s := range sounds {
			if lang, _, ok := strings.Cut(s, "/"); ok && lang != code {
				continue entries
			}
		}
		n++
	}
	return n
}

// plain is a word as a dictionary has it: without the punctuation that
// clings to it in a line of lyrics, and with a typewriter's apostrophe.
func plain(word string) string {
	word = strings.NewReplacer("’", "'", "‘", "'", "\u00a0", " ").Replace(word)
	return strings.Trim(strings.TrimSpace(word), ".,;:!?\"()[]{}…“”«»—–-_ ")
}
