/*
 * sung_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Singing voices: the lines a staff is sung in, the folder voices are kept
 * in, and the route that says which staff is sung by which.
 */

package app

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/ort"
	"github.com/stricaud/gscore/internal/singing"
	"github.com/stricaud/gscore/internal/synth"
)

// sungScore is one staff in 4/4 at 120, a quarter lasting half a second,
// from bars written as words: a syllable for a quarter note, "-" before a
// syllable that carries a word on, "_" for a note with no syllable and "."
// for a quarter rest. A bar may give a second verse after a "|".
func sungScore(bars ...string) *model.Score {
	s := &model.Score{Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}}}
	part := &model.Part{Clef: model.Treble, Time: model.TimeSignature{Beats: 4, BeatValue: 4}}
	quarter := model.Duration{Num: 1, Den: 4}
	for _, bar := range bars {
		verses := strings.Split(bar, "|")
		first := strings.Fields(verses[0])
		var second []string
		if len(verses) > 1 {
			second = strings.Fields(verses[1])
		}
		var els []model.Element
		for i, w := range first {
			if w == "." {
				els = append(els, &model.Rest{Dur: quarter})
				continue
			}
			n := &model.Note{Pitch: model.Pitch{Step: model.Step(i % 7), Octave: 4}, Dur: quarter}
			for verse, words := range [][]string{first, second} {
				if i >= len(words) || words[i] == "_" {
					continue
				}
				ly := model.Lyric{Text: strings.TrimPrefix(words[i], "-"), Verse: verse + 1}
				if strings.HasPrefix(words[i], "-") {
					ly.Syllabic = model.SyllableEnd
				}
				n.Marks.Lyrics = append(n.Marks.Lyrics, ly)
			}
			els = append(els, n)
		}
		part.Measures = append(part.Measures, &model.Measure{
			Voices: []*model.Voice{{Elements: els}}, RightBarline: model.BarSingle,
		})
	}
	s.Parts = append(s.Parts, part)
	return s
}

// wordsOf is a line's syllables, a "-" before one that carries a word on
// and "_" for a note that has none.
func lineWords(l *sungLine) string {
	var out []string
	for _, n := range l.notes {
		switch {
		case n.Text == "":
			out = append(out, "_")
		case n.Joins:
			out = append(out, "-"+n.Text)
		default:
			out = append(out, n.Text)
		}
	}
	return strings.Join(out, " ")
}

// A staff is sung a line at a time, and a line ends at a silence: what is
// between two rests is what a singer sings in one breath, and what a voice
// is asked for at once.
func TestASungStaffIsCutIntoLinesAtItsSilences(t *testing.T) {
	s := sungScore("twin -kle twin -kle", "lit -tle star .", ". how I _")
	lines := sungLines(s, buildPlayback(s), 0, nil, "en")
	if len(lines) != 2 {
		t.Fatalf("%d lines, want the two the rests make", len(lines))
	}
	if got, want := lineWords(lines[0]), "twin -kle twin -kle lit -tle star"; got != want {
		t.Errorf("the first line is %q, want %q", got, want)
	}
	if got, want := lineWords(lines[1]), "how I _"; got != want {
		t.Errorf("the second line is %q, want %q", got, want)
	}
	// When each is heard, and its notes timed from its own beginning.
	if lines[0].start != 0 || lines[0].end != 3.5 || lines[1].start != 4.5 || lines[1].end != 6 {
		t.Errorf("the lines are at %.2f–%.2f and %.2f–%.2f, want 0–3.5 and 4.5–6",
			lines[0].start, lines[0].end, lines[1].start, lines[1].end)
	}
	if first := lines[1].notes[0]; first.Start != 0 || first.Dur != 0.5 {
		t.Errorf("the second line's first note is at %.2f for %.2f, want 0 for 0.5", first.Start, first.Dur)
	}
	// The sounding pitch: the C above middle C is 60.
	if lines[0].notes[0].Key != 60 {
		t.Errorf("the first note is sung at %d, want 60", lines[0].notes[0].Key)
	}
}

// A bar played twice is sung to its first verse and then to its second.
func TestARepeatIsSungToTheNextVerse(t *testing.T) {
	s := sungScore("one two three four | un deux trois quatre", "la la la .")
	s.Parts[0].Measures[0].RightBarline = model.BarRepeatEnd
	lines := sungLines(s, buildPlayback(s), 0, nil, "")
	var got []string
	for _, l := range lines {
		got = append(got, lineWords(l))
	}
	want := []string{"one two three four un deux trois quatre la la la"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sung as %q, want %q", got, want)
	}
}

// Of the notes that begin together the highest is sung: a voice has one
// note at a time.
func TestAChordIsSungByItsTopNote(t *testing.T) {
	s := sungScore("la . . .")
	m := s.Parts[0].Measures[0]
	quarter := model.Duration{Num: 1, Den: 4}
	m.Voices[0].Elements[0] = &model.Chord{Dur: quarter, Notes: []*model.Note{
		{Pitch: model.Pitch{Step: model.StepC, Octave: 4}, Dur: quarter},
		{Pitch: model.Pitch{Step: model.StepG, Octave: 4}, Dur: quarter},
	}}
	lines := sungLines(s, buildPlayback(s), 0, nil, "")
	if len(lines) != 1 || len(lines[0].notes) != 1 || lines[0].notes[0].Key != 67 {
		t.Fatalf("sung as %+v, want the one G", lines)
	}
}

// A line is heard at one level whatever level its voice sang it at, and
// the silence round it does not count: one voice comes out several times
// louder than another, and a line with a long rest in it is not a quiet
// line.
func TestASungLineIsSetToOneLevel(t *testing.T) {
	tone := func(amp float64, silence int) []float32 {
		pcm := make([]float32, silence)
		for i := 0; i < 44100; i++ {
			pcm = append(pcm, float32(amp*math.Sin(float64(i)*0.05)))
		}
		return pcm
	}
	heard := func(pcm []float32) float64 {
		sum := 0.0
		for _, v := range pcm[len(pcm)-44100:] {
			sum += float64(v) * float64(v)
		}
		return math.Sqrt(sum/44100) * levelOf(pcm)
	}
	for name, pcm := range map[string][]float32{
		"a quiet voice":      tone(0.02, 0),
		"a loud voice":       tone(0.6, 0),
		"after a long rest":  tone(0.3, 3*44100),
		"after a short rest": tone(0.3, 5000),
	} {
		if got := heard(pcm); math.Abs(got-sungLevel) > sungLevel*0.03 {
			t.Errorf("%s is heard at %.4f, want %.4f", name, got, sungLevel)
		}
	}
	if got := levelOf(make([]float32, 44100)); got != 1 {
		t.Errorf("silence is multiplied by %.2f, want left as it is", got)
	}
}

// fakeVoice writes the files that make a folder a voice: enough to be
// opened, with no model in it.
func fakeVoice(t *testing.T, z *zip.Writer, prefix string) {
	t.Helper()
	for name, text := range map[string]string{
		"dsconfig.yaml": "phonemes: ph.json\nacoustic: a.onnx\nvocoder: some_vocoder\n",
		"ph.json":       `{"SP": 0, "a": 1}`,
		"character.txt": "name=Test\n",
	} {
		w, err := z.Create(prefix + name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(text))
	}
}

func zipFile(t *testing.T, fill func(z *zip.Writer)) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "voice.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	fill(z)
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return path
}

// inVoices keeps the voices in a folder of the test's own.
func inVoices(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Voices")
	voicesRoot = dir
	t.Cleanup(func() { voicesRoot = "" })
	return dir
}

// A voice's archive is unpacked into the folder of voices under its name,
// the voice itself at the top of its folder whatever the archive wrapped it
// in, and is then one of the voices listed.
func TestAVoiceArchiveIsUnpackedIntoTheVoicesFolder(t *testing.T) {
	dir := inVoices(t)
	archive := zipFile(t, func(z *zip.Writer) { fakeVoice(t, z, "Some Voice v1/") })
	got, err := installVoice(archive, "Some Voice")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "Some Voice"); got != want {
		t.Fatalf("installed in %s, want %s", got, want)
	}
	if !fileExists(filepath.Join(got, "dsconfig.yaml")) {
		t.Error("the voice is not at the top of its folder")
	}
	left, _ := os.ReadDir(dir)
	if len(left) != 1 {
		t.Errorf("%d things in the folder of voices, want the voice alone", len(left))
	}
	list := listSingers()
	if len(list) != 1 || list[0].ID != "Some Voice" {
		t.Fatalf("listed as %+v", list)
	}
	// Its vocoder is not here, and that is said.
	if !strings.Contains(list[0].Missing, "some_vocoder") {
		t.Errorf("what it needs is told as %q", list[0].Missing)
	}
	// Installed again, it is left as it is.
	if again, err := installVoice(archive, "Some Voice"); err != nil || again != got {
		t.Errorf("installed again: %s, %v", again, err)
	}
}

// An archive is not trusted: one that is not a voice is refused, and so is
// one with a file that would be written outside the folder it is unpacked
// in. Neither leaves anything behind.
func TestAnArchiveThatIsNotAVoiceIsRefused(t *testing.T) {
	dir := inVoices(t)
	outside := filepath.Join(filepath.Dir(dir), "escaped.txt")
	for name, archive := range map[string]string{
		"not a voice": zipFile(t, func(z *zip.Writer) {
			w, _ := z.Create("readme.txt")
			w.Write([]byte("hello"))
		}),
		"writes outside": zipFile(t, func(z *zip.Writer) {
			fakeVoice(t, z, "v/")
			w, _ := z.Create("../escaped.txt")
			w.Write([]byte("out"))
		}),
	} {
		if _, err := installVoice(archive, "Bad"); err == nil {
			t.Errorf("%s: installed", name)
		}
		if fileExists(outside) {
			t.Errorf("%s: a file was written outside the folder", name)
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("%s: %d things left in the folder of voices", name, len(left))
		}
	}
}

// Which voice sings a staff is written on the staff, like anything else
// about it: it is told back, it is undone, and a staff can be given a
// voice this machine does not have.
// A pronunciation is fetched the first time it is wanted, checked to be the
// file that was expected, and kept.
func TestAPronunciationIsFetchedWhenItIsFirstWanted(t *testing.T) {
	root := inVoices(t)
	archive := zipFile(t, func(z *zip.Writer) {
		for _, name := range []string{"dict.txt", "phones.txt", "g2p.onnx"} {
			w, _ := z.Create(name)
			w.Write([]byte("abend  aa b ax n t\n"))
		}
	})
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.URL.Path != "/g2p-de.zip" {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	}))
	defer srv.Close()
	base, sources := pronunciationBase, pronunciations
	pronunciationBase = srv.URL + "/"
	pronunciations = map[string]pronunciationSource{
		"de":          {"g2p-de.zip", hex.EncodeToString(sum[:])},
		"de-marzipan": {"g2p-de.zip", strings.Repeat("0", 64)}, // not the file that comes
		"fr":          {"g2p-fr.zip", ""},                      // not there to be had
	}
	t.Cleanup(func() {
		pronunciationBase, pronunciations = base, sources
		pronunciation.failed = nil
	})

	dir := pronunciationDir("de")
	if dir != filepath.Join(root, pronunciationFolder, "de") || !singing.IsPronunciation(dir) {
		t.Fatalf("fetched to %q", dir)
	}
	if pronunciationDir("de") != dir || asked != 1 {
		t.Errorf("asked for %d times, and it was there after the first", asked)
	}
	// One that is not the file expected is not kept, and one that cannot be
	// had is not asked for again at the next line.
	for _, name := range []string{"de-marzipan", "fr", "fr"} {
		if got := pronunciationDir(name); got != "" {
			t.Errorf("%s was kept, in %s", name, got)
		}
	}
	if asked != 3 {
		t.Errorf("the server was asked %d times, want once for each", asked)
	}
	if pronunciationDir("en") != "" || pronunciationDir("../de") != "" {
		t.Error("a pronunciation there is none of was found")
	}
	left, _ := os.ReadDir(root)
	if len(left) != 1 || left[0].Name() != pronunciationFolder {
		t.Errorf("what is left in the folder of voices: %v", left)
	}
	// And the folder they are kept in is not a voice.
	if _, err := singerVoice(pronunciationFolder); err == nil {
		t.Error("the folder of pronunciations was opened as a voice")
	}
	if _, err := installVoice(archive, pronunciationFolder); err == nil {
		t.Error("a voice was installed over the folder of pronunciations")
	}
}

func TestAStaffIsGivenASingingVoice(t *testing.T) {
	inVoices(t)
	h := newHarness(t)
	h.app.score = sungScore("la la la la")
	h.postBody("/api/singer", `{"part": 0, "singer": "Somebody", "lang": "en"}`)
	p := h.app.score.Parts[0]
	if p.Singer != "Somebody" || p.SingerLang != "en" {
		t.Fatalf("the staff is sung by %q in %q", p.Singer, p.SingerLang)
	}
	// Not here, so the staff is played and not sung.
	opt := synth.DefaultOptions()
	if so := singingFor(h.app.score, buildPlayback(h.app.score), &opt); so != nil || len(opt.Sung) != 0 {
		t.Error("a staff whose voice is not on this machine was taken from its instrument")
	}
	h.post("/api/undo")
	if p := h.app.score.Parts[0]; p.Singer != "" || p.SingerLang != "" {
		t.Errorf("after undo the staff is sung by %q in %q", p.Singer, p.SingerLang)
	}
	h.post("/api/redo")
	h.postBody("/api/singer", `{"part": 0, "singer": "", "lang": "en"}`)
	if p := h.app.score.Parts[0]; p.Singer != "" || p.SingerLang != "" {
		t.Errorf("with no voice the staff is sung by %q in %q", p.Singer, p.SingerLang)
	}
	if msg := h.postBodyFails("/api/singer", `{"part": 4, "singer": "x"}`); !strings.Contains(msg, "staff 5") {
		t.Errorf("a staff that is not there is refused with %q", msg)
	}
}

// With a real voice on the disk, a staff is sung at the notes written, and
// where they are written in the performance. Asked for with GSCORE_VOICES,
// a folder of voices as gscore keeps it, and GSCORE_SINGER, one of them.
func TestASungStaffIsHeardAtTheNotesWritten(t *testing.T) {
	root, singer := os.Getenv("GSCORE_VOICES"), os.Getenv("GSCORE_SINGER")
	if root == "" || singer == "" || !ort.Available() {
		t.Skip("GSCORE_VOICES and GSCORE_SINGER are not set")
	}
	voicesRoot = root
	t.Cleanup(func() { voicesRoot = "" })

	// In the language GSCORE_SINGER_LANG names, where it names one: German
	// and French are said by a model that is fetched when first wanted, so
	// this is also that it comes, is the file expected, and says the words.
	lang := os.Getenv("GSCORE_SINGER_LANG")
	words := map[string][2]string{
		"de": {"gu -ten A -bend", "gu -te Nacht ."},
		"fr": {"frè -re Jac -ques", "dor -mez vous ."},
	}[lang]
	if words[0] == "" {
		words = [2]string{"twin -kle twin -kle", "lit -tle star ."}
	}
	s := sungScore(". . . .", words[0], words[1])
	s.Parts[0].Singer, s.Parts[0].SingerLang = singer, lang
	pb := buildPlayback(s)
	opt := synth.DefaultOptions()
	so := singingFor(s, pb, &opt)
	if so == nil || !opt.Sung[0] {
		t.Fatalf("the staff is not sung: %v", listSingers())
	}
	if lang != "" && so.lines[0].lang != lang {
		t.Fatalf("sung in %q, and the voice sings %v", so.lines[0].lang, so.lines[0].voice.Languages())
	}
	for _, l := range so.lines {
		if got := l.sung(); got == nil || len(got.Unknown) > 0 {
			t.Errorf("a line was not sung in its words: %+v", got)
		}
	}
	if name := singing.PronunciationOf(lang); name != "" &&
		!singing.IsPronunciation(filepath.Join(root, pronunciationFolder, name)) {
		t.Errorf("the pronunciation %q was not fetched", name)
	}
	// Six seconds at the rate a browser mixes at, which is not the voice's.
	const rate = 48000
	left, right := make([]float64, 6*rate), make([]float64, 6*rate)
	// A second at a time, as a performance is rendered.
	for at := 0; at < len(left); at += rate {
		so.add(left[at:at+rate], right[at:at+rate], float64(at)/rate, rate)
	}
	quiet, loud := 0.0, 0.0
	for i := 0; i < rate; i++ {
		quiet += left[i] * left[i]
	}
	for i := 2 * rate; i < 5*rate; i++ {
		loud += left[i] * left[i]
	}
	quiet, loud = math.Sqrt(quiet/rate), math.Sqrt(loud/(3*rate))
	t.Logf("level while singing %.1f dB, before %.1f dB", 20*math.Log10(loud), 20*math.Log10(quiet+1e-9))
	// Silent where nothing is written, and at the level a line is set to
	// whichever voice it is: some way under sungLevel, the three seconds
	// having the breaths between words in them.
	if quiet > 0.001 || loud < sungLevel/2 || loud > sungLevel*1.2 {
		t.Errorf("the bar of rests is at %.4f and the singing at %.4f", quiet, loud)
	}
	for _, e := range pb.Events {
		mid := int((e.Start + e.Dur*0.45) * rate)
		pcm := make([]float32, 4096)
		for i := range pcm {
			pcm[i] = float32(left[mid+i])
		}
		if heard := pitchHeard(pcm, rate); math.Abs(heard-float64(e.MIDI)) > 0.6 {
			t.Errorf("the note at %.1f s is written %d and heard %.2f", e.Start, e.MIDI, heard)
		}
	}
}

// pitchHeard is the pitch of a stretch of sound, as a MIDI number, found
// where the sound best matches itself shifted.
func pitchHeard(pcm []float32, rate int) float64 {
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
