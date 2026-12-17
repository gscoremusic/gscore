//go:build !js

/*
 * scriptrun_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// written is a staff as a script reads it back, bar by bar.
type writtenNote struct {
	Pitch         string   `json:"pitch"`
	Length        int      `json:"length"`
	Rest          bool     `json:"rest"`
	Voice         int      `json:"voice"`
	Chord         []string `json:"chord"`
	Articulations []string `json:"articulations"`
	Dynamic       string   `json:"dynamic"`
	TieStart      bool     `json:"tieStart"`
	SlurStart     bool     `json:"slurStart"`
	SlurStop      bool     `json:"slurStop"`
}

func scriptStaves(t *testing.T, a *App) [][][]writtenNote {
	t.Helper()
	mux := http.NewServeMux()
	a.APIRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/contents", nil))
	var got struct {
		Staves []struct {
			Bars [][]writtenNote `json:"bars"`
		} `json:"staves"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	var out [][][]writtenNote
	for _, s := range got.Staves {
		out = append(out, s.Bars)
	}
	return out
}

func scriptBar(bar []writtenNote) string {
	var out []string
	for _, n := range bar {
		switch {
		case n.Rest:
			out = append(out, "r")
		case len(n.Chord) > 0:
			// The chord field is the notes above the first.
			out = append(out, "["+n.Pitch+" "+strings.Join(n.Chord, " ")+"]")
		default:
			out = append(out, n.Pitch)
		}
	}
	return strings.Join(out, " ")
}

func runOn(t *testing.T, a *App, src string, answers ...string) ScriptResult {
	t.Helper()
	res, err := a.RunScript(src, ScriptOptions{Answers: answers})
	if err != nil {
		t.Fatalf("the script stopped: %v (it said %q)", err, res.Said)
	}
	return res
}

func TestEveryScriptWordIsFoundInThePage(t *testing.T) {
	if _, err := buildScriptBundle(uiFiles); err != nil {
		t.Fatal(err)
	}
}

func TestAScriptWritesWithNoWindow(t *testing.T) {
	a := New(model.NewScore(), "")
	res := runOn(t, a, `
for (const p of ["c4", "d4", "e4", "f4"]) note(p, 4);
bar();
chord(["c4", "e4", "g4"], 2);
dynamic("mf");
write("4 tie g g");
say("done", 1 + 1);
`)
	// Eight steps: four notes, a bar, a chord, a dynamic and one typed line.
	if res.Wrote != 8 {
		t.Errorf("wrote %d things, not 8", res.Wrote)
	}
	if strings.Join(res.Said, "|") != "done 2" {
		t.Errorf("said %q", res.Said)
	}
	bars := scriptStaves(t, a)[0]
	if got := scriptBar(bars[0]); got != "C4 D4 E4 F4" {
		t.Errorf("bar 1 is %s", got)
	}
	if got := scriptBar(bars[1]); got != "[C4 E4 G4] G4 G4" {
		t.Errorf("bar 2 is %s", got)
	}
	if bars[1][0].Dynamic != "mf" {
		t.Errorf("the chord has no mf: %+v", bars[1][0])
	}
	if !bars[1][1].TieStart || bars[1][2].TieStart {
		t.Errorf("the typed tie is not from the first G to the second: %+v", bars[1][1:])
	}
}

func TestAQuestionNobodyAnswersTakesTheAnswerItOffers(t *testing.T) {
	a := New(model.NewScore(), "")
	src := `
const how = await ask("How many?", "3");
const which = await ask("Which?", ["e4", "g4"]);
for (let i = 0; i < Number(how); i++) note(which, 4);
`
	res := runOn(t, a, src)
	if got := scriptBar(scriptStaves(t, a)[0][0]); got != "E4 E4 E4" {
		t.Errorf("unanswered, it wrote %s", got)
	}
	if len(res.Asked) != 2 || !strings.Contains(res.Asked[0], "the answer it offered") {
		t.Errorf("it did not say it answered for itself: %q", res.Asked)
	}

	b := New(model.NewScore(), "")
	runOn(t, b, src, "2", "g4")
	if got := scriptBar(scriptStaves(t, b)[0][0]); got != "G4 G4" {
		t.Errorf("answered 2 and g4, it wrote %s", got)
	}
}

// The accent goes on the note the cursor stands after, in its own line:
// a script walking a bar of two voices marks the one it found.
func TestACommandRunByAScriptMarksTheNoteInItsVoice(t *testing.T) {
	a := New(model.NewScore(), "")
	runOn(t, a, `note("e5", 1);`)
	runOn(t, a, `at(1, 1, 0, 2); note("c4", 1);`)
	runOn(t, a, `
for (const n of notes(1, 1)) {
  at(1, 1, n.place, n.voice || 1);
  if (n.voice === 2) run("artic-accent");
  else run("staccato");
}`)
	for _, n := range scriptStaves(t, a)[0][0] {
		want := "staccato"
		if n.Voice == 2 {
			want = "accent"
		}
		if strings.Join(n.Articulations, ",") != want {
			t.Errorf("%s in voice %d carries %v, not %s", n.Pitch, n.Voice, n.Articulations, want)
		}
	}
}

func TestWhatTheCommandLineCannotDoIsSaid(t *testing.T) {
	cases := map[string]string{
		`note("c4", 4); run("select-all");`: "the command line does not have it",
		`run("save");`:                      "not a script's to run",
		`run("no such thing");`:             "no command called",
		`note("c4", 3);`:                    "not a note length",
		`note("c4", 4`:                      "",
		`write("4 c d [");`:                 "",
		`throw new Error("stop here");`:     "stop here",
	}
	for src, want := range cases {
		a := New(model.NewScore(), "")
		_, err := a.RunScript(src, ScriptOptions{})
		if err == nil {
			t.Errorf("%s ran without a word", src)
			continue
		}
		if want != "" && !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", src, err)
		}
	}
}

func TestAScriptReadsTheScoreItIsGiven(t *testing.T) {
	a := New(model.NewScore(), "")
	runOn(t, a, `write("4 c d e f | g a b c5");`)
	res := runOn(t, a, `
say(score.bars, staves()[0].clef, notes(2, 1).map(n => n.pitch).join(" "));
say(transpose("c4", 4), chordNotes("Am7").join(" "), latinSyllables("alleluia").join("-"));
`)
	want := "2 treble G4 A4 B4 C5|g4 an4 cn5 en5 gn5 al-le-lu-ia"
	if got := strings.Join(res.Said, "|"); got != want {
		t.Errorf("read\n%s\nnot\n%s", got, want)
	}
}

// The scripts in docs/scripting.md are there to be copied, so each of them
// is run: a page of examples that do not work is worse than none. The
// fragments of the walk-through are marked text rather than js, because
// they are pieces of the whole script and not scripts of their own.
func TestTheScriptsInTheGuideRun(t *testing.T) {
	guide, err := os.ReadFile("../../docs/scripting.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := strings.Split(string(guide), "```js\n")[1:]
	if len(blocks) < 6 {
		t.Fatalf("found %d scripts in the guide", len(blocks))
	}
	for _, b := range blocks {
		src := b[:strings.Index(b, "```")]
		name := strings.SplitN(src, "\n", 2)[0]
		a := New(model.NewScore(), "")
		runOn(t, a, `write("4 c d e f | g a b c5 | 8 c5 b a g f# e d c | 1 c");`)
		res, err := a.RunScript(src, ScriptOptions{})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(res.Said) == 0 && res.Wrote == 0 {
			t.Errorf("%s said nothing and wrote nothing", name)
		}
	}
}

func TestAScriptPicksUpNotesAndRunsCommandsOnThem(t *testing.T) {
	a := New(model.NewScore(), "")
	runOn(t, a, `write("4 c d e f | g a b c5 | c5 b a g")`)
	res := runOn(t, a, `
const first = notes(1);
say(first[2].staff, first[2].bar, first[2].place);
pickUp(first);
run("slur");
run("staccato");
pickUp(notes(2).filter((n) => n.pitch === "A4" || n.pitch === "B4"));
run("transpose-up");
pickUp(notes(3)[0]);
run("accent");
pickUp(notes(3).slice(2));
run("delete");
`)
	if strings.Join(res.Said, "|") != "1 1 3" {
		t.Errorf("a note says it is on %q, not staff 1, bar 1, place 3", res.Said)
	}
	bars := scriptStaves(t, a)[0]
	for i, n := range bars[0] {
		if strings.Join(n.Articulations, ",") != "staccato" {
			t.Errorf("note %d of bar 1 is marked %q, not staccato", i+1, n.Articulations)
		}
	}
	if !bars[0][0].SlurStart || !bars[0][3].SlurStop {
		t.Errorf("the slur is not over bar 1: %+v", bars[0])
	}
	if got := scriptBar(bars[1]); got != "G4 Bb4 C5 C5" {
		t.Errorf("bar 2, its A and B picked up and moved up, is %s", got)
	}
	if strings.Join(bars[2][0].Articulations, ",") != "accent" || len(bars[2][1].Articulations) > 0 {
		t.Errorf("the accent is not on the one note picked up: %+v", bars[2])
	}
	if got := scriptBar(bars[2]); strings.Contains(got, "A4") || strings.Contains(got, "G4") {
		t.Errorf("bar 3, its last two notes deleted, is %s", got)
	}
}

func TestAPickedNoteIsFoundInItsOwnVoice(t *testing.T) {
	a := New(model.NewScore(), "")
	runOn(t, a, `
note("c5", 2); note("c5", 2);
at(1, 1, 0, 2);
note("e4", 2); note("f4", 2);
`)
	runOn(t, a, `
pickUp(notes(1).find((n) => n.voice === 2 && n.pitch === "F4"));
run("accent");
`)
	for _, n := range scriptStaves(t, a)[0][0] {
		accented := strings.Join(n.Articulations, ",") == "accent"
		if accented != (n.Pitch == "F4") {
			t.Errorf("%s in voice %d is marked %q", n.Pitch, n.Voice, n.Articulations)
		}
	}
}

func TestWhatCannotBePickedUpIsSaid(t *testing.T) {
	a := New(model.NewScore(), "")
	runOn(t, a, `write("4 c d e f")`)
	for src, want := range map[string]string{
		`pickUp({ bar: 1, place: 9 })`:          "there is nothing at place 9 of bar 1",
		`pickUp(3)`:                             "pickUp takes notes",
		`pickUp(notes(1)[0]); run("slur")`:      "a slur covers a passage",
		`run("delete")`:                         "pickUp() it first",
		`pickUp(notes(1)[0]); run("hairpin-c")`: "covers a passage",
	} {
		_, err := a.RunScript(src, ScriptOptions{})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want something saying %q", src, err, want)
		}
	}
}

func TestAScriptIsGivenItsInput(t *testing.T) {
	a := New(model.NewScore(), "")
	res, err := a.RunScript(`
say(input === null ? "nothing" : "something");
`, ScriptOptions{})
	if err != nil || strings.Join(res.Said, "|") != "nothing" {
		t.Errorf("with no input it said %q (%v)", res.Said, err)
	}

	if _, err := a.RunScript(`for (const p of input.pitches) note(p, input.length);`,
		ScriptOptions{Input: `{"pitches": ["e4", "g4"], "length": 2}`}); err != nil {
		t.Fatal(err)
	}
	if got := scriptBar(scriptStaves(t, a)[0][0]); got != "E4 G4" {
		t.Errorf("given two pitches, it wrote %s", got)
	}

	if _, err := a.RunScript(`say(1)`, ScriptOptions{Input: `{"pitches": [`}); err == nil ||
		!strings.Contains(err.Error(), "not JSON") {
		t.Errorf("malformed input: %v", err)
	}
}
