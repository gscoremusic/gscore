/*
 * corpus_test.go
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
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/format"
	_ "github.com/stricaud/gscore/internal/format/musicxml"
	"github.com/stricaud/gscore/internal/model"
)

// The corpus is PMW's own: the examples that come with its manual and the
// inputs of its test suite, read from a checkout of PMW. Where the pmw
// program is installed with MusicXML output, what it writes is the oracle:
// both readings of each file are taken down to the notes each bar sounds,
// and compared.
//
// PMW_SRC names the checkout; ~/git/MUSIC/pmw is looked in otherwise. With
// neither, the test is skipped.

func pmwSource(t *testing.T) string {
	dir := os.Getenv("PMW_SRC")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, "git", "MUSIC", "pmw")
	}
	if _, err := os.Stat(filepath.Join(dir, "doc", "examples")); err != nil {
		t.Skip("no PMW checkout; set PMW_SRC")
	}
	return dir
}

func corpusFiles(t *testing.T) []string {
	dir := pmwSource(t)
	files, _ := filepath.Glob(filepath.Join(dir, "doc", "examples", "*"))
	tests, _ := filepath.Glob(filepath.Join(dir, "testing", "*tests", "*"))
	for _, f := range tests {
		if strings.HasSuffix(f, ".opt") {
			continue
		}
		files = append(files, f)
	}
	var out []string
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && st.Mode().IsRegular() && !isXML(f) {
			out = append(out, f)
		}
	}
	return out
}

// isXML says whether a file is MusicXML, which PMW's test suite has as
// input to its converter the other way.
func isXML(path string) bool {
	data, _ := os.ReadFile(path)
	return bytes.HasPrefix(bytes.TrimSpace(data), []byte("<?xml"))
}

func readPMW(t *testing.T, path string) (*model.Score, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s *model.Score
	func() {
		defer func() {
			if p := recover(); p != nil {
				t.Errorf("%s: panic: %v", filepath.Base(path), p)
			}
		}()
		s, err = Import(bytes.NewReader(data))
	}()
	if s != nil {
		s.Normalise()
	}
	return s, err
}

func TestCorpusReads(t *testing.T) {
	for _, f := range corpusFiles(t) {
		s, err := readPMW(t, f)
		if err != nil {
			if _, partial := err.(*Partial); !partial {
				t.Errorf("%s: %v", f, err)
			}
		}
		if s == nil {
			t.Errorf("%s: no score", f)
		}
	}
}

// sound is what a bar holds: each note's start, pitch and length, sorted.
// Tied notes are counted as written, since the two readings do not always
// agree on whether an underscore between two notes was a tie or a slur.
func sound(m *model.Measure) []string {
	var out []string
	for _, v := range m.Voices {
		pos := model.Duration{Num: 0, Den: 1}
		for _, el := range v.Elements {
			d := el.Duration()
			add := func(n *model.Note) {
				out = append(out, fmt.Sprintf("%v:%d:%v", pos.Reduced(), n.Pitch.MIDI(), d.Reduced()))
			}
			switch e := el.(type) {
			case *model.Note:
				add(e)
			case *model.Chord:
				for _, n := range e.Notes {
					add(n)
				}
			}
			pos = pos.Add(d)
		}
	}
	sort.Strings(out)
	return out
}

// oracle is PMW's own reading, through its MusicXML.
func oracle(t *testing.T, path, dir string) *model.Score {
	xml := filepath.Join(dir, strings.ReplaceAll(strings.TrimPrefix(path, "/"), "/", "_")+".xml")
	if _, err := os.Stat(xml); err != nil {
		cmd := exec.Command("pmw", "-xml", xml, "-o", os.DevNull, path)
		cmd.Dir = filepath.Dir(path)
		if err := cmd.Run(); err != nil {
			return nil
		}
	}
	return musicXML(t, xml)
}

// musicXML is a MusicXML file as gscore reads it.
func musicXML(t *testing.T, xml string) *model.Score {
	data, err := os.ReadFile(xml)
	if err != nil {
		return nil
	}
	imp, err := format.ImporterFor("x.musicxml")
	if err != nil {
		t.Fatal(err)
	}
	scores, _ := format.ImportAll(imp, bytes.NewReader(data))
	if len(scores) == 0 {
		return nil
	}
	return scores[0]
}

func TestCorpusAgainstPMW(t *testing.T) {
	files := corpusFiles(t)
	if _, err := exec.LookPath("pmw"); err != nil {
		t.Skip("pmw is not installed")
	}
	dir := os.Getenv("PMW_ORACLE")
	if dir == "" {
		dir = t.TempDir()
	}
	only := os.Getenv("PMW_ONLY")
	// PMW's own converter from MusicXML wrote testing/outxml/*.pmw from the
	// files in testing/xmltests: for those the MusicXML they were made from
	// is the oracle, and nothing has to be run.
	src := pmwSource(t)
	made, _ := filepath.Glob(filepath.Join(src, "testing", "outxml", "*.pmw"))
	files = append(files, made...)
	var total, same, compared int
	var worst []string
	for _, f := range files {
		if only != "" && !strings.Contains(f, only) {
			continue
		}
		if strings.Contains(f, "/transtests/") {
			// PMW's MusicXML for these moves the letter of every note up a
			// fifth and keeps its octave: C, d, e in C major come out as
			// G5, A5, B5 with C' as G6. Not an oracle for them.
			continue
		}
		var want *model.Score
		if strings.HasSuffix(f, ".pmw") {
			want = musicXML(t, filepath.Join(src, "testing", "xmltests", strings.TrimSuffix(filepath.Base(f), ".pmw")))
		} else {
			want = oracle(t, f, dir)
		}
		if want == nil {
			continue
		}
		got, _ := readPMW(t, f)
		if got == nil {
			continue
		}
		compared++
		bars, ok := 0, 0
		var first string
		for pi, wp := range want.Parts {
			if pi >= len(got.Parts) {
				bars += len(wp.Measures)
				if first == "" {
					first = fmt.Sprintf("part %d missing", pi+1)
				}
				continue
			}
			gp := got.Parts[pi]
			for mi, wm := range wp.Measures {
				bars++
				if mi >= len(gp.Measures) {
					if first == "" {
						first = fmt.Sprintf("part %d bar %d missing", pi+1, mi+1)
					}
					continue
				}
				w, g := sound(wm), sound(gp.Measures[mi])
				if strings.Join(w, " ") == strings.Join(g, " ") {
					ok++
				} else if first == "" {
					first = fmt.Sprintf("part %d bar %d: want %v got %v", pi+1, mi+1, w, g)
				}
			}
		}
		total += bars
		same += ok
		if ok < bars {
			worst = append(worst, fmt.Sprintf("%s: %d/%d bars; %s", f, ok, bars, first))
		}
	}
	for _, w := range worst {
		t.Log(w)
	}
	t.Logf("%d files compared, %d of %d bars sound as PMW reads them", compared, same, total)
	// Most of what is left is PMW's own MusicXML going wrong: double sharps
	// without their alteration, letters moved by a fifth in some chords.
	if total > 0 && same*100 < total*95 {
		t.Errorf("only %d of %d bars agree; it was 96%% when this test was written", same, total)
	}
}

// TestCorpusWritesBack writes each file of the corpus out again as gscore
// read it, and reads what was written: with this package's reader, and,
// where pmw is installed, with PMW itself through its MusicXML. Each bar
// has to sound as it did when it was first read.
func TestCorpusWritesBack(t *testing.T) {
	files := corpusFiles(t)
	_, err := exec.LookPath("pmw")
	havePMW := err == nil
	only := os.Getenv("PMW_ONLY")
	dir := t.TempDir()
	var total, same, pmwTotal, pmwSame, written, refused int
	var worst []string
	for _, f := range files {
		if only != "" && !strings.Contains(f, only) {
			continue
		}
		orig, _ := readPMW(t, f)
		if orig == nil || len(orig.Parts) == 0 {
			continue
		}
		var buf bytes.Buffer
		if err := Export(&buf, orig); err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		written++
		back, _ := Import(bytes.NewReader(buf.Bytes()))
		if back == nil {
			t.Errorf("%s: what was written does not read", f)
			continue
		}
		back.Normalise()
		ok, bars, first := sameSound(orig, back)
		total += bars
		same += ok
		if ok < bars {
			worst = append(worst, fmt.Sprintf("%s: read back %d/%d; %s", f, ok, bars, first))
		}
		if !havePMW {
			continue
		}
		out := filepath.Join(dir, strings.ReplaceAll(strings.TrimPrefix(f, "/"), "/", "_")+".pmw")
		if err := os.WriteFile(out, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		xml := out + ".xml"
		cmd := exec.Command("pmw", "-xml", xml, "-o", os.DevNull, out)
		msg, err := cmd.CombinedOutput()
		if _, made := os.Stat(xml); err != nil && made != nil {
			// Not held against the writer where PMW cannot make MusicXML
			// of the file it was written from either.
			if oracle(t, f, dir) != nil {
				refused++
				worst = append(worst, fmt.Sprintf("%s: pmw refuses what was written: %s", f, firstLine(string(msg))))
			}
			continue
		}
		want := musicXML(t, xml)
		if want == nil {
			continue
		}
		ok, bars, first = sameSound(want, orig)
		pmwTotal += bars
		pmwSame += ok
		if ok < bars {
			worst = append(worst, fmt.Sprintf("%s: pmw reads %d/%d; %s", f, ok, bars, first))
		}
	}
	for _, w := range worst {
		t.Log(w)
	}
	t.Logf("%d files written; %d of %d bars read back the same", written, same, total)
	if havePMW {
		t.Logf("pmw reads %d of %d bars as gscore had them; it refuses %d files", pmwSame, pmwTotal, refused)
	}
	if total > 0 && same*100 < total*99 {
		t.Errorf("only %d of %d bars read back the same", same, total)
	}
}

// sameSound compares two scores bar by bar: how many of want's bars got
// has the same, how many there are, and the first that differs.
func sameSound(want, got *model.Score) (ok, bars int, first string) {
	for pi, wp := range want.Parts {
		if pi >= len(got.Parts) {
			bars += len(wp.Measures)
			if first == "" {
				first = fmt.Sprintf("part %d missing", pi+1)
			}
			continue
		}
		gp := got.Parts[pi]
		for mi, wm := range wp.Measures {
			bars++
			if mi >= len(gp.Measures) {
				if first == "" {
					first = fmt.Sprintf("part %d bar %d missing", pi+1, mi+1)
				}
				continue
			}
			w, g := heldSound(wm), heldSound(gp.Measures[mi])
			if strings.Join(w, " ") == strings.Join(g, " ") {
				ok++
			} else if first == "" {
				first = fmt.Sprintf("part %d bar %d: want %v got %v", pi+1, mi+1, w, g)
			}
		}
	}
	return ok, bars, first
}

// heldSound is sound with the notes tied together in a bar counted as one:
// a length no single note spells is written as notes tied, and comes back
// as them.
func heldSound(m *model.Measure) []string {
	type held struct {
		start model.Duration
		midi  int
		dur   model.Duration
	}
	var out []string
	for _, v := range m.Voices {
		var notes []*held
		open := map[int]*held{}
		pos := model.Duration{Num: 0, Den: 1}
		for _, el := range v.Elements {
			d := el.Duration()
			add := func(n *model.Note) {
				k := n.Pitch.MIDI()
				if h, ok := open[k]; ok && n.TieStop && h.start.Add(h.dur).Cmp(pos) == 0 {
					h.dur = h.dur.Add(d)
				} else {
					h = &held{start: pos, midi: k, dur: d}
					notes = append(notes, h)
					open[k] = h
				}
				if !n.TieStart {
					delete(open, k)
				}
			}
			switch e := el.(type) {
			case *model.Note:
				add(e)
			case *model.Chord:
				for _, n := range e.Notes {
					add(n)
				}
			}
			pos = pos.Add(d)
		}
		for _, h := range notes {
			out = append(out, fmt.Sprintf("%v:%d:%v", h.start.Reduced(), h.midi, h.dur.Reduced()))
		}
	}
	sort.Strings(out)
	return out
}

// firstLine is the first thing pmw says that is not its version.
func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "PMW version") {
			return l
		}
	}
	return ""
}

// TestOtherFormatsWrittenForPMW writes the MusicXML test suite that the
// MusicXML reader is held to as PMW, and reads it back: with this
// package's reader, and with PMW where it is installed. Scores that were
// never PMW are what the writer is mostly for.
func TestOtherFormatsWrittenForPMW(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "musicxml", "testdata", "suite", "*.musicxml"))
	acid, _ := filepath.Glob(filepath.Join("..", "musicxml", "testdata", "acid", "*.musicxml"))
	files = append(files, acid...)
	if len(files) == 0 {
		t.Skip("no MusicXML test suite")
	}
	_, err := exec.LookPath("pmw")
	havePMW := err == nil
	only := os.Getenv("PMW_ONLY")
	dir := t.TempDir()
	var total, same, pmwTotal, pmwSame, refused int
	var worst []string
	for _, f := range files {
		if only != "" && !strings.Contains(f, only) {
			continue
		}
		orig := musicXML(t, f)
		if orig == nil || len(orig.Parts) == 0 {
			continue
		}
		var buf bytes.Buffer
		if err := Export(&buf, orig); err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		back, _ := Import(bytes.NewReader(buf.Bytes()))
		if back == nil {
			t.Errorf("%s: what was written does not read", f)
			continue
		}
		back.Normalise()
		ok, bars, first := sameSound(orig, back)
		total += bars
		same += ok
		if ok < bars {
			worst = append(worst, fmt.Sprintf("%s: read back %d/%d; %s", filepath.Base(f), ok, bars, first))
		}
		if !havePMW {
			continue
		}
		out := filepath.Join(dir, filepath.Base(f)+".pmw")
		if err := os.WriteFile(out, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		xml := out + ".xml"
		msg, err := exec.Command("pmw", "-xml", xml, "-o", os.DevNull, out).CombinedOutput()
		if _, made := os.Stat(xml); err != nil && made != nil {
			refused++
			worst = append(worst, fmt.Sprintf("%s: pmw refuses what was written: %s", filepath.Base(f), firstLine(string(msg))))
			continue
		}
		want := musicXML(t, xml)
		if want == nil {
			continue
		}
		ok, bars, first = sameSound(want, orig)
		pmwTotal += bars
		pmwSame += ok
		if ok < bars {
			worst = append(worst, fmt.Sprintf("%s: pmw reads %d/%d; %s", filepath.Base(f), ok, bars, first))
		}
	}
	for _, w := range worst {
		t.Log(w)
	}
	t.Logf("%d of %d bars read back the same", same, total)
	if havePMW {
		t.Logf("pmw reads %d of %d bars as gscore had them; it refuses %d files", pmwSame, pmwTotal, refused)
	}
}
