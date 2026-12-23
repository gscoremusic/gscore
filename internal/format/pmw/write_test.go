/*
 * write_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pmw

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
)

func writeScore(t *testing.T, s *model.Score) string {
	t.Helper()
	var b bytes.Buffer
	if err := Export(&b, s); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// again writes a score and reads it back.
func again(t *testing.T, s *model.Score) (*model.Score, string) {
	t.Helper()
	text := writeScore(t, s)
	back := readSrc(t, text)
	back.Normalise()
	return back, text
}

func TestExporterRegistered(t *testing.T) {
	e, err := format.ExporterFor("song.pmw")
	if err != nil {
		t.Fatal(err)
	}
	if e.Name() != "Philip's Music Writer" {
		t.Errorf("the exporter for .pmw is %q", e.Name())
	}
}

const everything = `
heading "|A \"Song\" && Dance|J. Smith"
heading "Words by Anon|for two"
key G
time 3/4
bracket 1-2
brace 3-4

[stave 1 "Voice" "V." treble 1 text underlay]
"Sing a-loud= to me-"
["A"] (: g a b | "\bi\ff"/b [slur] c'- d'- e'-; f'- [endslur] g' | {a b c'} d' | [1st] < B > :) |
[2nd] [key d] G. | "dolce"/a #f #f f |
"lo"
#f'_ f' %f' | [time 2/4] g\.\ g\>\ |
[endstave]

[stave 2 "Alto" bass 0]
G. | G. | (g b d') g g | G. | G. | G. | G. | g g |
[endstave]

[stave 3 treble 1]
g a b | c'-\g\ d' e' f' | g [reset] e f g | G. | G. | G. | G. | g g |
[endstave]

[stave 4 bass 0]
G. | [treble 1] g a b | G. | [bass 0] G. | G. | G. | G. | g g |
[endstave]
`

// TestWritesWhatItReads writes a score read from PMW and reads it again:
// it has to come back the score it was.
func TestWritesWhatItReads(t *testing.T) {
	orig := readSrc(t, everything)
	orig.Normalise()
	back, text := again(t, orig)

	bi, oi := back.Identity, orig.Identity
	if bi.Title != oi.Title || bi.Subtitle != oi.Subtitle || bi.Composer != oi.Composer || bi.Lyricist != oi.Lyricist {
		t.Errorf("identity %q %q %q %q, want %q %q %q %q", bi.Title, bi.Subtitle, bi.Composer, bi.Lyricist,
			oi.Title, oi.Subtitle, oi.Composer, oi.Lyricist)
	}
	if len(back.Parts) != len(orig.Parts) {
		t.Fatalf("%d parts, want %d\n%s", len(back.Parts), len(orig.Parts), text)
	}
	if len(back.Groups) != len(orig.Groups) {
		t.Errorf("groups %+v, want %+v", back.Groups, orig.Groups)
	}
	for pi, op := range orig.Parts {
		bp := back.Parts[pi]
		if bp.Name != op.Name || bp.Abbreviation != op.Abbreviation || bp.Clef != op.Clef ||
			bp.Key != op.Key || bp.Time != op.Time {
			t.Errorf("part %d is %q %q %v %v %v, want %q %q %v %v %v", pi+1,
				bp.Name, bp.Abbreviation, bp.Clef, bp.Key, bp.Time,
				op.Name, op.Abbreviation, op.Clef, op.Key, op.Time)
		}
		if len(bp.Measures) != len(op.Measures) {
			t.Fatalf("part %d has %d bars, want %d", pi+1, len(bp.Measures), len(op.Measures))
		}
		for mi, om := range op.Measures {
			bm := bp.Measures[mi]
			if a, b := heldSound(om), heldSound(bm); !same(a, b) {
				t.Errorf("part %d bar %d sounds %v, want %v", pi+1, mi+1, b, a)
			}
			if !sameMeasure(om, bm) {
				t.Errorf("part %d bar %d: %+v, want %+v", pi+1, mi+1, describe(bm), describe(om))
			}
			for vi, ov := range om.Voices {
				if vi >= len(bm.Voices) {
					t.Errorf("part %d bar %d has no voice %d", pi+1, mi+1, vi+1)
					continue
				}
				for ei, oe := range ov.Elements {
					if ei >= len(bm.Voices[vi].Elements) {
						break
					}
					om, bmk := marksOf(oe), marksOf(bm.Voices[vi].Elements[ei])
					if d := diffMarks(om, bmk); d != "" {
						t.Errorf("part %d bar %d voice %d element %d: %s", pi+1, mi+1, vi+1, ei+1, d)
					}
				}
			}
		}
	}
	if t.Failed() {
		t.Log(text)
	}
}

func sameMeasure(a, b *model.Measure) bool { return describe(a) == describe(b) }

func describe(m *model.Measure) string {
	var s []string
	s = append(s, m.RightBarline.String(), m.Marker)
	if m.Key != nil {
		s = append(s, "key", fmt.Sprint(*m.Key))
	}
	if m.Time != nil {
		s = append(s, "time", m.Time.String())
	}
	if m.Clef != nil {
		s = append(s, "clef", m.Clef.String())
	}
	if e := m.Ending; e != nil {
		s = append(s, "ending", e.Label())
	}
	return strings.Join(s, " ")
}

// diffMarks says what of a note's marks did not come back.
func diffMarks(a, b *model.Marks) string {
	var out []string
	if a.SlurStart != b.SlurStart || a.SlurStop != b.SlurStop {
		out = append(out, "slurs")
	}
	if a.Dynamic != b.Dynamic {
		out = append(out, "dynamic "+b.Dynamic.String()+" want "+a.Dynamic.String())
	}
	if (a.Hairpin == nil) != (b.Hairpin == nil) || a.Hairpin != nil && *a.Hairpin != *b.Hairpin {
		out = append(out, "hairpin")
	}
	if (a.Tuplet == nil) != (b.Tuplet == nil) || a.Tuplet != nil && *a.Tuplet != *b.Tuplet {
		out = append(out, "tuplet")
	}
	if (a.Grace == nil) != (b.Grace == nil) {
		out = append(out, "grace")
	}
	if len(a.Articulations) != len(b.Articulations) {
		out = append(out, "articulations")
	}
	ta, tb := "", ""
	for _, t := range a.Texts {
		ta += t.Text + "|"
	}
	for _, t := range b.Texts {
		tb += t.Text + "|"
	}
	if ta != tb {
		out = append(out, "texts "+tb+" want "+ta)
	}
	la, lb := "", ""
	for _, l := range a.Lyrics {
		la += l.Text + "/" + string(rune('0'+l.Syllabic)) + "|"
	}
	for _, l := range b.Lyrics {
		lb += l.Text + "/" + string(rune('0'+l.Syllabic)) + "|"
	}
	if la != lb {
		out = append(out, "lyrics "+lb+" want "+la)
	}
	return strings.Join(out, "; ")
}

func note(step model.Step, octave, alter int, d model.Duration) *model.Note {
	return &model.Note{Pitch: model.Pitch{Step: step, Octave: octave, Alter: alter}, Dur: d}
}

func oneBar(key model.KeySignature, time model.TimeSignature, els ...model.Element) *model.Score {
	s := model.NewScore()
	p := &model.Part{ID: "P1", Clef: model.Treble, Key: key, Time: time}
	m := model.NewMeasure()
	m.Voices[0].Elements = els
	m.RightBarline = model.BarFinal
	p.Measures = []*model.Measure{m}
	s.Parts = []*model.Part{p}
	s.Tempo.Silent = true // the speed is not printed, so no words for it
	return s
}

// barLine is the line of the first stave that holds its first bar.
func barLine(t *testing.T, text string) string {
	t.Helper()
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "[stave 1") && i+1 < len(lines) {
			return lines[i+1]
		}
	}
	t.Fatalf("no stave in\n%s", text)
	return ""
}

func TestAccidentalsWrittenWhereTheLetterIsNotEnough(t *testing.T) {
	q := model.Duration{Num: 1, Den: 4}
	g := model.KeySignature{Fifths: 1}
	shown := note(model.StepF, 4, 0, q)
	shown.Accidental = model.Natural
	carried := note(model.StepF, 4, 0, q) // natural, carried from the first
	unsaid := note(model.StepF, 5, 0, q)  // natural, though nothing says so
	sharp := note(model.StepF, 4, 1, q)   // sharp again, back to the key
	sharp.Accidental = model.Sharp
	s := oneBar(g, model.TimeSignature{Beats: 4, BeatValue: 4}, shown, carried, unsaid, sharp)
	text := writeScore(t, s)
	if got, want := barLine(t, text), "%f f %?f' #f |||"; got != want {
		t.Errorf("bar written %q, want %q", got, want)
	}
	back := readSrc(t, text)
	for i, el := range back.Parts[0].Measures[0].Voices[0].Elements {
		want := s.Parts[0].Measures[0].Voices[0].Elements[i].(*model.Note).Pitch
		if got := el.(*model.Note).Pitch; got != want {
			t.Errorf("note %d reads back %v, want %v", i+1, got, want)
		}
	}
}

func TestBeamsBreakAtTheBeat(t *testing.T) {
	e := model.Duration{Num: 1, Den: 8}
	var els []model.Element
	for i := 0; i < 6; i++ {
		els = append(els, note(model.StepG, 4, 0, e))
	}
	els = append(els, note(model.StepG, 4, 0, model.Duration{Num: 1, Den: 4}))
	s := oneBar(model.KeySignature{}, model.TimeSignature{Beats: 4, BeatValue: 4}, els...)
	if got, want := barLine(t, writeScore(t, s)), "g- g-; g- g-; g- g- g |||"; got != want {
		t.Errorf("bar written %q, want %q", got, want)
	}
}

func TestLongNotesAreTied(t *testing.T) {
	// Five quavers: a minim tied to a quaver, which is what PMW can write.
	s := oneBar(model.KeySignature{}, model.TimeSignature{Beats: 5, BeatValue: 8},
		note(model.StepA, 4, 0, model.Duration{Num: 5, Den: 8}))
	text := writeScore(t, s)
	if got, want := barLine(t, text), "A_ a- |||"; got != want {
		t.Errorf("bar written %q, want %q", got, want)
	}
	back := readSrc(t, text)
	if a, b := heldSound(s.Parts[0].Measures[0]), heldSound(back.Parts[0].Measures[0]); !same(a, b) {
		t.Errorf("reads back %v, want %v", b, a)
	}
}

// TestWordsFromElsewhere writes words that came from another format: a
// word over two notes, a syllable held over a note, a second verse that
// starts late, and characters that mean something in PMW's underlay.
func TestWordsFromElsewhere(t *testing.T) {
	q := model.Duration{Num: 1, Den: 4}
	sing := func(n *model.Note, verse int, text string, syl model.Syllabic, extend bool) *model.Note {
		n.Lyrics = append(n.Lyrics, model.Lyric{Text: text, Verse: verse, Syllabic: syl, Extend: extend})
		return n
	}
	n1 := sing(note(model.StepC, 5, 0, q), 1, "Hel", model.SyllableBegin, false)
	n2 := sing(note(model.StepD, 5, 0, q), 1, "lo", model.SyllableEnd, true)
	n3 := note(model.StepE, 5, 0, q)
	n4 := sing(note(model.StepF, 5, 0, q), 1, "don't", model.SyllableSingle, false)
	sing(n3, 2, "a-b", model.SyllableSingle, false)
	sing(n4, 2, "x=y", model.SyllableSingle, false)
	s := oneBar(model.KeySignature{}, model.TimeSignature{Beats: 4, BeatValue: 4}, n1, n2, n3, n4)
	text := writeScore(t, s)
	back := readSrc(t, text)
	for i, el := range back.Parts[0].Measures[0].Voices[0].Elements {
		want := marksOf(s.Parts[0].Measures[0].Voices[0].Elements[i]).Lyrics
		got := marksOf(el).Lyrics
		if len(got) != len(want) {
			t.Errorf("note %d sings %+v, want %+v\n%s", i+1, got, want, text)
			continue
		}
		for k := range want {
			if got[k].Text != want[k].Text || got[k].Verse != want[k].Verse || got[k].Syllabic != want[k].Syllabic {
				t.Errorf("note %d sings %+v, want %+v\n%s", i+1, got[k], want[k], text)
			}
		}
	}
}

// TestMovementsAreWrittenAsMovements writes a score in two sections, each
// as a movement of its own, with its title.
func TestMovementsAreWrittenAsMovements(t *testing.T) {
	src := `heading "|One"
key F
time 2/4
[stave 1 treble 1] f g | a b | [endstave]
[newmovement]
heading "|Two"
key D
time 3/4
[stave 1 bass 0] d e f | [endstave]
`
	orig := readSrc(t, src)
	orig.Normalise()
	back, text := again(t, orig)
	if !strings.Contains(text, "[newmovement]") {
		t.Fatalf("no second movement:\n%s", text)
	}
	om, bm := orig.Parts[0].Measures, back.Parts[0].Measures
	if len(bm) != len(om) {
		t.Fatalf("%d bars, want %d\n%s", len(bm), len(om), text)
	}
	if bm[2].SectionTitle != "Two" || !bm[1].EndsSection {
		t.Errorf("the second movement is %q, the first ends %v", bm[2].SectionTitle, bm[1].EndsSection)
	}
	for i := range om {
		if describe(om[i]) != describe(bm[i]) || !same(heldSound(om[i]), heldSound(bm[i])) {
			t.Errorf("bar %d is %s %v, want %s %v", i+1, describe(bm[i]), heldSound(bm[i]), describe(om[i]), heldSound(om[i]))
		}
	}
}

// TestSlursThatMeetAreKeptApart writes a slur that ends on the note the
// next one starts on: tagged, so that the end is the first slur's.
func TestSlursThatMeetAreKeptApart(t *testing.T) {
	q := model.Duration{Num: 1, Den: 4}
	a, b, c := note(model.StepG, 4, 0, q), note(model.StepA, 4, 0, q), note(model.StepB, 4, 0, q)
	a.SlurStart, b.SlurStop, b.SlurStart, c.SlurStop = 1, 1, 1, 1
	s := oneBar(model.KeySignature{}, model.TimeSignature{Beats: 3, BeatValue: 4}, a, b, c)
	text := writeScore(t, s)
	if got, want := barLine(t, text), "[slur/=A] g [slur/=B] a [endslur/=A] b [endslur/=B] |||"; got != want {
		t.Errorf("bar written %q, want %q", got, want)
	}
	back := readSrc(t, text)
	for i, el := range back.Parts[0].Measures[0].Voices[0].Elements {
		w, g := marksOf(s.Parts[0].Measures[0].Voices[0].Elements[i]), marksOf(el)
		if w.SlurStart != g.SlurStart || w.SlurStop != g.SlurStop {
			t.Errorf("note %d slurs %d/%d, want %d/%d", i+1, g.SlurStart, g.SlurStop, w.SlurStart, w.SlurStop)
		}
	}
}
