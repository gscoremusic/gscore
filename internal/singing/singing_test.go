/*
 * singing_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package singing

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/ort"
)

// A dictionary as the voices write them: the sounds and what kind each is,
// then the words.
const smallDict = `symbols:
- symbol: en/t
  type: stop
- symbol: en/w
  type: liquid
- symbol: en/ih
  type: vowel
- symbol: en/ng
  type: nasal
- symbol: en/k
  type: stop
- symbol: en/ax
  type: vowel
- symbol: en/l
  type: liquid
- symbol: en/aa
  type: vowel
- symbol: en/s
  type: fricative
- symbol: en/r
  type: liquid
entries:
- grapheme: twinkle
  phonemes:
  - en/t
  - en/w
  - en/ih
  - en/ng
  - en/k
  - en/ax
  - en/l
- grapheme: star
  phonemes: [en/s, en/t, en/aa, en/r]
- grapheme: la
  phonemes:
  - en/l
  - en/aa
- grapheme: 'don''t'
  phonemes:
  - en/t
- {symbol: en/uw, type: vowel}
- {grapheme: "you", phonemes: [en/y, en/uw]}
`

func dictOf(t *testing.T, text string) *Dict {
	t.Helper()
	path := filepath.Join(t.TempDir(), "dsdict.yaml")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := readDict(path)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func all(string) bool { return true }

func soundsOf(groups []group) []string {
	var out []string
	for _, g := range groups {
		out = append(out, strings.Join(g.sounds, " "))
	}
	return out
}

func TestADictionaryIsReadBothWaysItIsWritten(t *testing.T) {
	d := dictOf(t, smallDict)
	if got := d.Sounds("star"); !reflect.DeepEqual(got, []string{"en/s", "en/t", "en/aa", "en/r"}) {
		t.Errorf("star, written on one line: %v", got)
	}
	if got := d.Sounds("Twinkle"); len(got) != 7 {
		t.Errorf("Twinkle, with a capital: %v", got)
	}
	if got := d.Sounds("don't"); len(got) != 1 {
		t.Errorf("a word with an apostrophe: %v", got)
	}
	if got := d.Sounds("you"); !reflect.DeepEqual(got, []string{"en/y", "en/uw"}) || !d.Vowel("en/uw") {
		t.Errorf("an entry written on one line in braces: %v", got)
	}
	if !d.Vowel("en/ih") || d.Vowel("en/t") || !d.Vowel("SP") || !d.glide("en/w") {
		t.Error("the kinds of sound were not read")
	}
	if plain("“Star,”") != "Star" || plain("don’t!") != "don't" || plain(" - ") != "" {
		t.Errorf("punctuation clings: %q %q", plain("“Star,”"), plain("don’t!"))
	}
}

// The consonants before a vowel are sung before the note, so they belong
// with the note before; the w of "twin" leans on its vowel and begins the
// note with it.
func TestAWordIsLaidOnItsNotesByItsVowels(t *testing.T) {
	d := dictOf(t, smallDict)
	notes := []Note{
		{Key: 60, Start: 0, Dur: 0.5, Text: "twin"},
		{Key: 62, Start: 0.5, Dur: 0.5, Text: "kle", Joins: true},
		{Key: 64, Start: 1, Dur: 0.5, Text: "star,"},
		{Key: 65, Start: 1.5, Dur: 0.5}, // carried on
	}
	groups, unknown := spell(notes, speech{say: d.Sounds}, d, all)
	want := []string{"SP en/t", "en/w en/ih en/ng en/k", "en/ax en/l en/s en/t", "en/aa en/r"}
	if got := soundsOf(groups); !reflect.DeepEqual(got, want) {
		t.Fatalf("laid out as %q, want %q", got, want)
	}
	if len(unknown) != 0 {
		t.Errorf("words not found: %v", unknown)
	}
	if groups[0].posMs != -500 || groups[1].posMs != 0 || groups[2].posMs != 500 || groups[3].posMs != 1000 {
		t.Errorf("the groups begin at %v %v %v %v", groups[0].posMs, groups[1].posMs, groups[2].posMs, groups[3].posMs)
	}
	if groups[3].tone != 64 {
		t.Errorf("star is sung on %d", groups[3].tone)
	}
}

func TestWordsTheDictionaryLacksAreSungOnAVowelAndNamed(t *testing.T) {
	d := dictOf(t, smallDict)
	groups, unknown := spell([]Note{
		{Key: 60, Start: 0, Dur: 0.5, Text: "Zyx"},
		{Key: 62, Start: 0.5, Dur: 0.5, Text: "star"},
	}, speech{say: d.Sounds}, d, all)
	if got := soundsOf(groups); !reflect.DeepEqual(got, []string{"SP en/l", "en/aa en/s en/t", "en/aa en/r"}) {
		t.Errorf("laid out as %q", got)
	}
	if !reflect.DeepEqual(unknown, []string{"Zyx"}) {
		t.Errorf("named %v", unknown)
	}

	// A line with no words at all is sung on "la", a syllable to a note.
	groups, unknown = spell([]Note{{Key: 60, Dur: 0.5}, {Key: 62, Start: 0.5, Dur: 0.5}}, speech{say: d.Sounds}, d, all)
	if got := soundsOf(groups); !reflect.DeepEqual(got, []string{"SP en/l", "en/aa en/l", "en/aa"}) || len(unknown) != 0 {
		t.Errorf("a wordless line: %q, unknown %v", got, unknown)
	}

	// A sound the voice cannot make is left out of the word.
	groups, _ = spell([]Note{{Key: 60, Dur: 0.5, Text: "star"}}, speech{say: d.Sounds}, d, func(s string) bool { return s != "en/r" })
	if got := soundsOf(groups); !reflect.DeepEqual(got, []string{"SP en/s en/t", "en/aa"}) {
		t.Errorf("without the r: %q", got)
	}
}

func TestFramesAddUpToTheLine(t *testing.T) {
	frameMs := 512.0 / 44100 * 1000
	ms := []float64{93, 151.3, 77.7, 410, 12, 0, 300}
	sum, total := 0.0, int64(0)
	for _, f := range msToFrames(ms, frameMs) {
		total += f
	}
	for _, d := range ms {
		sum += d
	}
	if want := int64(math.RoundToEven(sum/frameMs + 0.5)); total != want {
		t.Errorf("%d frames, want %d", total, want)
	}
	if got := fitSum([]int64{4, 5, 6}, 12); !reflect.DeepEqual(got, []int64{4, 5, 3}) {
		t.Errorf("fitted down: %v", got)
	}
	if got := fitSum([]int64{4, 5, 2}, 5); !reflect.DeepEqual(got, []int64{4, 1, 0}) {
		t.Errorf("fitted past the last: %v", got)
	}
}

// Whatever lengths a model gives, every vowel lands on its note.
func TestSoundsAreFittedToTheNotes(t *testing.T) {
	d := dictOf(t, smallDict)
	notes := []Note{
		{Key: 60, Start: 1, Dur: 0.5, Text: "twin"},
		{Key: 62, Start: 1.5, Dur: 0.25, Text: "kle", Joins: true},
		{Key: 64, Start: 1.75, Dur: 1, Text: "star"},
	}
	groups, _ := spell(notes, speech{say: d.Sounds}, d, all)
	frameMs := 512.0 / 44100 * 1000
	lengths := guess(groups, d, frameMs)
	starts := align(lengths, groups, 2750, frameMs)
	// The sounds after the opening silence: t | w ih ng k | ax l s t | aa r.
	if len(starts) != 11 {
		t.Fatalf("%d sounds placed", len(starts))
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
	if !near(starts[1], 1000) || !near(starts[5], 1500) || !near(starts[9], 1750) {
		t.Errorf("the notes' sounds begin at %.1f %.1f %.1f", starts[1], starts[5], starts[9])
	}
	// The t before the first note keeps the length it was given.
	if !near(1000-starts[0], float64(lengths[1])*frameMs) {
		t.Errorf("the opening consonant lasts %.1f ms", 1000-starts[0])
	}
	for i := 1; i < len(starts); i++ {
		if starts[i] < starts[i-1] {
			t.Errorf("sound %d begins before the one before it", i)
		}
	}

	dur, midi, rest := timeline(notes, starts[0]-headFrames*frameMs, frameMs, 200)
	sum := int64(0)
	for _, f := range dur {
		sum += f
	}
	if sum != 200 || len(dur) != 5 || !rest[0] || rest[1] || !rest[4] || midi[0] != 60 || midi[4] != 64 {
		t.Errorf("the notes for the pitch: %v %v %v", dur, midi, rest)
	}

	div, wdur := wordsOf([]string{"SP", "en/t", "en/w", "en/ih", "en/s", "en/aa", "SP"}, []int64{8, 3, 2, 20, 4, 30, 8}, d)
	if !reflect.DeepEqual(div, []int64{3, 2, 1, 1}) || !reflect.DeepEqual(wdur, []int64{13, 24, 30, 8}) {
		t.Errorf("divided into words as %v lasting %v", div, wdur)
	}
}

func TestThePitchSlidesBetweenNotesWhenTheVoiceHasNoModelForIt(t *testing.T) {
	notes := []Note{{Key: 60, Start: 0, Dur: 0.5}, {Key: 67, Start: 0.5, Dur: 0.5}}
	curve := glide(notes, 0, 10, 100)
	if curve[20] != 60 || curve[80] != 67 {
		t.Errorf("in the notes: %.2f and %.2f", curve[20], curve[80])
	}
	if mid := curve[50]; mid < 62 || mid > 65 {
		t.Errorf("at the change: %.2f", mid)
	}
	for i := 1; i < len(curve); i++ {
		if curve[i] < curve[i-1] {
			t.Fatalf("the slide up goes down at frame %d", i)
		}
	}
}

func TestAVoicesSettingsAreRead(t *testing.T) {
	c := parseConfig(strings.Split("\ufeffphonemes: a.json\nuse_lang_id: true  # yes\nmax_depth: 0.6\n"+
		"speakers:\n- one\n- \"two\"\naugmentation_args:\n  random_pitch_shifting:\n    range:\n    - -5.0\n    - 5.0\n"+
		"vocoder: 'nsf'\nempty:\nlist: [a, b]\n", "\n"))
	if c.str("phonemes") != "a.json" || !c.flag("use_lang_id") || c.number("max_depth", 0) != 0.6 || c.str("vocoder") != "nsf" {
		t.Errorf("the plain values: %v", c)
	}
	if !reflect.DeepEqual(c.list("speakers"), []string{"one", "two"}) || !reflect.DeepEqual(c.list("list"), []string{"a", "b"}) {
		t.Errorf("the lists: %v %v", c.list("speakers"), c.list("list"))
	}
	if got := c.within("augmentation_args").within("random_pitch_shifting").list("range"); !reflect.DeepEqual(got, []string{"-5.0", "5.0"}) {
		t.Errorf("the nested list: %v", got)
	}
	if c.number("missing", 7) != 7 || c.str("empty") != "" {
		t.Error("what is not there")
	}
}

// A folder laid out as a voice is opened without its models being touched.
func TestAVoiceFolderIsOpened(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Open(dir); err == nil {
		t.Error("an empty folder was opened as a voice")
	}
	write("character.txt", "name=Test Voice\nauthor=nobody\n")
	write("dsconfig.yaml", "phonemes: ph.json\nlanguages: lang.json\nacoustic: a.onnx\nvocoder: some_vocoder\nsample_rate: 44100\nhop_size: 512\n")
	write("ph.json", `{"SP": 0, "en/l": 1, "en/aa": 2, "ja/a": 3}`)
	write("lang.json", `{"en": 1, "ja": 2}`)
	write("dsdur/dsconfig.yaml", "phonemes: phonemes.txt\ndur: d.onnx\nlinguistic: l.onnx\n")
	write("dsdur/phonemes.txt", "SP\nen/l\nen/aa\n")
	write("dsdur/dsdict-en.yaml", smallDict)
	write("dspitch/dsconfig.yaml", "phonemes: ../ph.json\n") // names no pitch model
	v, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if v.Name != "Test Voice" || v.VocoderName() != "some_vocoder" || v.SampleRate() != 44100 {
		t.Errorf("read as %q, vocoder %q, %d Hz", v.Name, v.VocoderName(), v.SampleRate())
	}
	// A dictionary of a few marks is not one to look words up in, and nor
	// is one that is hundreds of another language's syllables, which is
	// what a voice of many languages files under most of them.
	syllables := func(lang string) string {
		var b strings.Builder
		for i := 0; i < 250; i++ {
			fmt.Fprintf(&b, "- {grapheme: \"s%d\", phonemes: [cl, %s/a]}\n", i, lang)
		}
		return b.String()
	}
	write("dsdur/dsdict-it.yaml", "symbols:\n- {symbol: it/a, type: vowel}\nentries:\n- {grapheme: \"SP\", phonemes: [SP]}\n")
	write("dsdur/dsdict-es.yaml", syllables("ja"))
	write("dsdur/dsdict-ja.yaml", syllables("ja"))
	// German and French have no list of words in any voice, and are offered
	// all the same: their words are read from their letters. Once each,
	// where a voice brings two dictionaries for one of them.
	write("dsdur/dsdict-de.yaml", syllables("ja"))
	write("dsdur/dsdict-de-marzipan.yaml", syllables("ja"))
	write("dsdur/dsdict-fr-millefeuille.yaml", syllables("ja"))
	if got := v.Languages(); !reflect.DeepEqual(got, []string{"de", "fr-millefeuille", "ja"}) {
		t.Errorf("sings %v", got)
	}
	if v.dur == nil || v.pitch != nil || v.variance != nil {
		t.Error("the stages it has were not told from the ones it lacks")
	}
	if !v.knows("en/aa") || v.knows("ja/a") {
		t.Error("a sound one of its models lacks counts as known")
	}
	d, err := v.Dict("en")
	if err != nil || len(d.Sounds("star")) != 4 {
		t.Errorf("its dictionary: %v", err)
	}
	if tokens, langs, err := v.acoustic.number([]string{"SP", "en/aa", "ja/a"}); err != nil ||
		!reflect.DeepEqual(tokens, []int64{0, 2, 3}) || !reflect.DeepEqual(langs, []int64{0, 1, 2}) {
		t.Errorf("numbered as %v in languages %v: %v", tokens, langs, err)
	}
	if _, _, err := v.dur.number([]string{"ja/a"}); err == nil {
		t.Error("a sound the stage lacks was numbered")
	}
}

// With the library, a voice and its vocoder at hand — GSCORE_ORT_LIB,
// GSCORE_VOICE and GSCORE_VOCODER, the last two being folders — a line is
// sung and listened to: the pitch heard in each note is the note written.
func TestAVoiceSingsTheNotesItIsGiven(t *testing.T) {
	lib, dir, vocoder := os.Getenv("GSCORE_ORT_LIB"), os.Getenv("GSCORE_VOICE"), os.Getenv("GSCORE_VOCODER")
	if lib == "" || dir == "" || vocoder == "" {
		t.Skip("GSCORE_ORT_LIB, GSCORE_VOICE and GSCORE_VOCODER are not set")
	}
	rt, err := ort.Load(lib)
	if err != nil {
		t.Fatal(err)
	}
	v, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := NewEngine(rt)
	e.Vocoder = func(string) string { return vocoder }
	lang := ""
	if langs := v.Languages(); len(langs) > 0 {
		lang = langs[0]
	}
	var notes []Note
	words := []struct {
		text  string
		joins bool
		key   int
	}{{"twin", false, 60}, {"kle", true, 60}, {"twin", false, 67}, {"kle", true, 67},
		{"lit", false, 69}, {"tle", true, 69}, {"star", false, 67}, {"", false, 65}}
	for i, w := range words {
		notes = append(notes, Note{Key: w.key, Start: 2 + 0.5*float64(i), Dur: 0.5, Text: w.text, Joins: w.joins})
	}
	sung, err := e.Sing(v, lang, notes)
	if err != nil {
		t.Fatal(err)
	}
	if sung.Rate != 44100 || sung.Lead <= 0 || sung.Lead > 0.6 {
		t.Fatalf("%d Hz, %.3f s before the first note", sung.Rate, sung.Lead)
	}
	if secs := float64(len(sung.PCM)) / float64(sung.Rate); math.Abs(secs-(sung.Lead+4+tailFrames*512.0/44100)) > 0.05 {
		t.Errorf("%.2f s of sound for 4 s of notes", secs)
	}
	for i, n := range notes {
		at := int((sung.Lead + n.Start - notes[0].Start + n.Dur*0.45) * float64(sung.Rate))
		heard := heardPitch(sung.PCM[at:at+4096], sung.Rate)
		if math.Abs(heard-float64(n.Key)) > 0.6 {
			t.Errorf("note %d is written %d and heard %.2f", i+1, n.Key, heard)
		}
	}
	t.Logf("unknown words: %v", sung.Unknown)
}

// heardPitch is the pitch of a stretch of sound, as a MIDI number, found
// where the sound best matches itself shifted.
func heardPitch(pcm []float32, rate int) float64 {
	best, lag := 0.0, 0
	for l := rate / 1000; l < rate/100; l++ {
		sum := 0.0
		for i := 0; i+l < len(pcm); i += 2 {
			sum += float64(pcm[i]) * float64(pcm[i+l])
		}
		if sum > best*1.02 {
			best, lag = sum, l
		}
	}
	if lag == 0 {
		return 0
	}
	return 69 + 12*math.Log2(float64(rate)/float64(lag)/440)
}
