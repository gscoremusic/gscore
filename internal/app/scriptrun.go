//go:build !js

/*
 * scriptrun.go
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
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/dop251/goja"

	"github.com/stricaud/gscore/internal/model"
)

/*
 * Running a script with no window: gscore -run SCRIPT.js FILE.
 *
 * A script is the JavaScript the console runs, and what its words mean is
 * written once, in the page: consoleVerbs turns a script into a queue of
 * things to write, parseTyping reads the typing language that write()
 * takes, and commandNamed says which command a name is. Here those same
 * functions are lifted out of the page's own files and run in a JavaScript
 * engine inside the program, so a script means the same thing typed in the
 * console and named on the command line. A second copy of them, in Go,
 * would mean the same thing until the day one of them was changed.
 *
 * What the page does with the queue — send each step to the server, move
 * its cursor — is done here against the same handlers, called directly
 * rather than over a socket. So a note written by a script on the command
 * line goes through the code a note written in the editor does.
 *
 * What is not here is the window. A script has nobody picking notes up, so
 * selection() is nothing and the cursor starts at the first bar of the
 * first staff; ask() is answered from the command line or with the answer
 * the question offers; draw() and progress() show nothing. And of the
 * commands a script may run, the ones that work on the note before the
 * cursor are carried out; the rest are about a selection, a dialog or the
 * window, and a script naming one is told so rather than quietly skipped.
 */

// ScriptOptions is what a script is run with.
type ScriptOptions struct {
	// Answers are the answers to its questions, in the order it asks them.
	// A question with none left is given the answer it offers itself: the
	// text in the box, or the first of the choices.
	Answers []string
	// Input is what the script is given to work from, as JSON: the script
	// reads it as input. Empty is no input, which the script reads as null.
	Input string
}

// ScriptResult is what a script said and did.
type ScriptResult struct {
	Said []string
	// Asked is each question with the answer it was given, so that a run
	// that answered by itself can say what it chose.
	Asked []string
	// Drawings are the pictures it drew, as SVG, with their captions.
	Drawings []ScriptDrawing
	// Wrote is how many of the things it asked for were written.
	Wrote int
}

// ScriptDrawing is one picture a script drew.
type ScriptDrawing struct {
	SVG, Caption string
}

// RunScript runs a script on the score and writes what it asks for.
//
// An error is a script that could not run or stopped part way; the result
// still holds what it said, and what it wrote before it stopped stays
// written, as it does in the editor until it is undone.
func (a *App) RunScript(source string, opt ScriptOptions) (ScriptResult, error) {
	var res ScriptResult
	input := "null"
	if strings.TrimSpace(opt.Input) != "" {
		var v any
		if err := json.Unmarshal([]byte(opt.Input), &v); err != nil {
			return res, fmt.Errorf("the input is not JSON: %w", err)
		}
		input = opt.Input
	}
	bundle, err := scriptBundle()
	if err != nil {
		return res, err
	}
	r := &scriptRunner{app: a, mux: http.NewServeMux(), answers: opt.Answers,
		res: &res, tool: "quarter"}
	a.APIRoutes(r.mux)

	var read, chords any
	if err := r.getJSON("/api/contents", &read); err != nil {
		return res, fmt.Errorf("could not read the score: %w", err)
	}
	var cq struct {
		Qualities any `json:"qualities"`
	}
	if r.getJSON("/api/chordqualities", &cq) == nil {
		chords = cq.Qualities
	}

	vm := goja.New()
	r.vm = vm
	if _, err := vm.RunScript("gscore-page.js", bundle); err != nil {
		return res, fmt.Errorf("the script words could not be loaded: %w", err)
	}
	start, ok := goja.AssertFunction(vm.Get("runScriptForCLI"))
	if !ok {
		return res, errors.New("the script words could not be loaded")
	}
	out, err := start(goja.Undefined(), vm.ToValue(source), vm.ToValue(read),
		vm.ToValue(chords), vm.ToValue(r.question), vm.ToValue(r.measureCount()),
		vm.ToValue(input))
	if err != nil {
		return res, err
	}
	// The script is run as an async function, and goja runs what is
	// waiting on a promise before the call above returns: a question is
	// answered at once, so by now the script has finished.
	var got struct {
		Done     bool              `json:"done"`
		Error    string            `json:"error"`
		Said     []string          `json:"said"`
		Queue    []json.RawMessage `json:"queue"`
		Drawings []struct {
			SVG     string `json:"svg"`
			Caption string `json:"caption"`
		} `json:"drawings"`
	}
	text, err := json.Marshal(out.Export())
	if err != nil {
		return res, err
	}
	if err := json.Unmarshal(text, &got); err != nil {
		return res, err
	}
	res.Said = got.Said
	for _, d := range got.Drawings {
		res.Drawings = append(res.Drawings, ScriptDrawing{SVG: d.SVG, Caption: d.Caption})
	}
	if got.Error != "" {
		return res, errors.New(got.Error)
	}
	if !got.Done {
		return res, errors.New("the script waited for something that never came")
	}
	if len(got.Queue) == 0 {
		return res, nil
	}

	// One batch, as in the editor: one undo for the lot.
	r.post("/api/script/begin", nil)
	defer func() {
		changed := "0"
		if res.Wrote > 0 {
			changed = "1"
		}
		r.post("/api/script/end", url.Values{"changed": {changed}})
	}()
	for _, raw := range got.Queue {
		var step scriptStep
		if err := json.Unmarshal(raw, &step); err != nil {
			return res, err
		}
		if why := r.do(step); why != "" {
			return res, errors.New(why)
		}
		res.Wrote++
	}
	return res, nil
}

// Current is the score the app is showing.
func (a *App) Current() *model.Score {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.score
}

// scriptStep is one thing a script asked for, as consoleVerbs queued it.
type scriptStep struct {
	Do         string       `json:"do"`
	Line       string       `json:"line"`
	Name       string       `json:"name"`
	Pitch      string       `json:"pitch"`
	Pitches    []string     `json:"pitches"`
	Dur        string       `json:"dur"`
	Interval   *int         `json:"interval"`
	Bar        int          `json:"bar"`
	Staff      *int         `json:"staff"`
	Place      *int         `json:"place"`
	Voice      *int         `json:"voice"`
	Take       bool         `json:"take"`
	Instrument string       `json:"instrument"`
	Clef       string       `json:"clef"`
	Which      string       `json:"which"`
	Fifths     int          `json:"fifths"`
	Notes      []pickedNote `json:"notes"`
}

// pickedNote is one note a script picked up, counted from nought as the
// page counts it.
type pickedNote struct {
	Part    int `json:"part"`
	Measure int `json:"measure"`
	Index   int `json:"index"`
	Voice   int `json:"voice"`
}

// typedStep is one step of a typed line, as parseTyping read it.
type typedStep struct {
	Kind    string   `json:"kind"`
	Pitch   string   `json:"pitch"`
	Pitches []string `json:"pitches"`
	Dur     string   `json:"dur"`
	Dots    int      `json:"dots"`
	Drum    int      `json:"drum"`
	Mark    string   `json:"mark"`
	Name    string   `json:"name"`
	Barline string   `json:"barline"`
	Group   any      `json:"group"`
	// A pointer, because an interval of nought is a step and none at all
	// is something else.
	Interval *int `json:"interval"`
}

// scriptCursor is where the next thing goes: the page's state.selection,
// counted from nought as the page counts it.
type scriptCursor struct {
	part, measure, at, voice int
}

type scriptRunner struct {
	app     *App
	mux     *http.ServeMux
	vm      *goja.Runtime
	answers []string
	res     *ScriptResult
	cur     scriptCursor
	// picked is what the script has picked up, in reading order: the
	// page's state.multi, or its one clicked note.
	picked []pickedNote
	// tool is the length a note typed without one takes, as the palette's
	// is in the editor.
	tool  string
	drums []struct {
		Name string `json:"name"`
		Key  int    `json:"key"`
	}
}

// call sends one request to the app's own handlers.
func (r *scriptRunner) call(method, path string, q url.Values) (int, []byte) {
	target := path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	rec := httptest.NewRecorder()
	r.mux.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec.Code, rec.Body.Bytes()
}

func (r *scriptRunner) post(path string, q url.Values) (map[string]any, string) {
	code, body := r.call(http.MethodPost, path, q)
	if code != http.StatusOK {
		return nil, strings.TrimSpace(string(body))
	}
	var out map[string]any
	_ = json.Unmarshal(body, &out)
	return out, ""
}

func (r *scriptRunner) getJSON(path string, into any) error {
	code, body := r.call(http.MethodGet, path, nil)
	if code != http.StatusOK {
		return errors.New(strings.TrimSpace(string(body)))
	}
	return json.Unmarshal(body, into)
}

// measureCount is how many bars the score has, which is what the page's
// measureCount says.
func (r *scriptRunner) measureCount() int {
	s := r.app.Current()
	most := 0
	for _, p := range s.Parts {
		if len(p.Measures) > most {
			most = len(p.Measures)
		}
	}
	return most
}

// question answers one of the script's questions, as the dialog would.
func (r *scriptRunner) question(q map[string]any) goja.Value {
	title, _ := q["title"].(string)
	var answer any
	given := ""
	if len(r.answers) > 0 {
		given, r.answers = r.answers[0], r.answers[1:]
	}
	options, _ := q["options"].([]any)
	many, _ := q["many"].(bool)
	switch {
	case len(options) > 0:
		values := make([]string, 0, len(options))
		for _, o := range options {
			switch v := o.(type) {
			case string:
				values = append(values, v)
			case map[string]any:
				s, _ := v["value"].(string)
				values = append(values, s)
			}
		}
		pick := given
		if pick == "" {
			pick = values[0]
		}
		if many {
			var all []string
			for _, p := range strings.Split(pick, ",") {
				all = append(all, strings.TrimSpace(p))
			}
			answer = all
		} else {
			answer = pick
		}
		r.res.Asked = append(r.res.Asked, title+" → "+pick+r.offered(given))
	default:
		value, _ := q["value"].(string)
		if given != "" {
			value = given
		}
		answer = value
		r.res.Asked = append(r.res.Asked, title+" → "+value+r.offered(given))
	}
	p, resolve, _ := r.vm.NewPromise()
	resolve(answer)
	return r.vm.ToValue(p)
}

func (r *scriptRunner) offered(given string) string {
	if given == "" {
		return " (the answer it offered)"
	}
	return ""
}

// where is the cursor as the endpoints take it.
func (r *scriptRunner) where() url.Values {
	q := url.Values{
		"part":    {strconv.Itoa(r.cur.part)},
		"measure": {strconv.Itoa(r.cur.measure)},
		"at":      {strconv.Itoa(r.cur.at)},
	}
	if r.cur.voice != 0 {
		q.Set("voice", strconv.Itoa(r.cur.voice))
	}
	return q
}

// selOf names one element the way the server's selection grammar reads it.
func selOf(part, measure, index, voice int) string {
	pos := strconv.Itoa(index)
	if voice != 0 {
		pos = strconv.Itoa(voice) + "/" + pos
	}
	return fmt.Sprintf("%d:%d:%s", part, measure, pos)
}

// do carries out one step, and says what went wrong if it could not.
func (r *scriptRunner) do(s scriptStep) string {
	switch s.Do {
	case "note", "rest", "step", "chord", "drum", "at":
		// Writing, or moving the cursor away, puts down what was picked up,
		// as it does in the editor.
		r.picked = nil
	}
	switch s.Do {
	case "pick":
		return r.pick(s.Notes)
	case "line":
		return r.typeLine(s.Line)
	case "run":
		return r.runCommand(s.Name)
	case "at":
		part := r.cur.part
		if s.Staff != nil {
			part = *s.Staff
		}
		for r.measureCount() <= s.Bar {
			if _, why := r.post("/api/addmeasure", nil); why != "" {
				return why
			}
		}
		r.cur = scriptCursor{part: part, measure: s.Bar, voice: r.cur.voice}
		if s.Place != nil {
			r.cur.at = *s.Place
		}
		if s.Voice != nil {
			r.cur.voice = *s.Voice
		}
		return ""
	case "bar":
		return r.nextBar()
	case "staff":
		q := url.Values{"instrument": {s.Instrument}}
		if s.Clef != "" {
			q.Set("clef", s.Clef)
		}
		if s.Take {
			q.Set("part", "0")
			name := s.Name
			if name == "" {
				name = s.Instrument
			}
			q.Set("name", name)
			_, why := r.post("/api/staff", q)
			return why
		}
		if s.Name != "" {
			q.Set("name", s.Name)
		}
		_, why := r.post("/api/addstaff", q)
		return why
	case "drum":
		key := r.drumKey(s.Which)
		if key == 0 {
			return "there is no drum called " + s.Which
		}
		_, why := r.typeOne(typedStep{Kind: "note", Drum: key, Dur: s.Dur})
		return why
	case "key":
		_, why := r.post("/api/setkey", url.Values{"fifths": {strconv.Itoa(s.Fifths)}})
		return why
	case "dynamic":
		if r.cur.at == 0 {
			return "there is no note for " + s.Name
		}
		q := r.where()
		q.Set("dynamic", s.Name)
		_, why := r.post("/api/dynamic", q)
		return why
	case "chord":
		at, why := r.typeOne(typedStep{Kind: "note", Pitch: s.Pitches[0], Dur: s.Dur})
		if why != "" {
			return why
		}
		_ = at
		for _, p := range s.Pitches[1:] {
			q := url.Values{
				"part": {strconv.Itoa(r.cur.part)}, "measure": {strconv.Itoa(r.cur.measure)},
				"index": {strconv.Itoa(r.cur.at - 1)}, "pitch": {p},
			}
			if r.cur.voice != 0 {
				q.Set("voice", strconv.Itoa(r.cur.voice))
			}
			if _, why := r.post("/api/addpitch", q); why != "" {
				return why
			}
		}
		return ""
	case "note", "rest", "step":
		kind := "note"
		if s.Do == "rest" {
			kind = "rest"
		}
		_, why := r.typeOne(typedStep{Kind: kind, Pitch: s.Pitch, Dur: s.Dur, Interval: s.Interval})
		return why
	}
	return "a script cannot " + s.Do + " from the command line"
}

// typeOne writes one note, rest or chord at the cursor and moves the cursor
// on, as the page's typeOne does. It gives back where the thing went.
func (r *scriptRunner) typeOne(s typedStep) (string, string) {
	q := r.where()
	kind := "note"
	if s.Kind == "rest" {
		kind = "rest"
	}
	q.Set("kind", kind)
	dur := s.Dur
	if dur == "" {
		dur = r.tool
	}
	q.Set("dur", dur)
	if s.Dots > 0 {
		q.Set("dots", strconv.Itoa(s.Dots))
	}
	pitch := s.Pitch
	if s.Kind == "chord" && len(s.Pitches) > 0 {
		pitch = s.Pitches[0]
	}
	if pitch != "" {
		q.Set("pitch", pitch)
	}
	if s.Drum != 0 {
		q.Set("drum", strconv.Itoa(s.Drum))
	}
	if s.Interval != nil {
		q.Set("interval", strconv.Itoa(*s.Interval))
	}
	if pitch == "" && s.Interval == nil && s.Kind != "rest" && s.Drum == 0 {
		q.Set("step", "0")
	}
	d, why := r.post("/api/insert", q)
	if why != "" {
		return "", why
	}
	m, okM := d["measure"].(float64)
	at, okA := d["at"].(float64)
	if okM && okA {
		r.cur.measure, r.cur.at = int(m), int(at)
	} else {
		r.cur.at++
	}
	where := selOf(r.cur.part, r.cur.measure, r.cur.at-1, r.cur.voice)
	if s.Kind == "chord" {
		for _, p := range s.Pitches[1:] {
			aq := url.Values{
				"part": {strconv.Itoa(r.cur.part)}, "measure": {strconv.Itoa(r.cur.measure)},
				"index": {strconv.Itoa(r.cur.at - 1)}, "pitch": {p}, "above": {"1"},
			}
			if r.cur.voice != 0 {
				aq.Set("voice", strconv.Itoa(r.cur.voice))
			}
			if _, why := r.post("/api/addpitch", aq); why != "" {
				return "", why
			}
		}
	}
	return where, ""
}

// nextBar moves the cursor to the start of the next bar, making one where
// the music has run out.
func (r *scriptRunner) nextBar() string {
	if r.cur.measure >= r.measureCount()-1 {
		if _, why := r.post("/api/addmeasure", nil); why != "" {
			return why
		}
	}
	r.cur.measure++
	r.cur.at = 0
	return ""
}

func (r *scriptRunner) drumKey(which string) int {
	if n, err := strconv.Atoi(strings.TrimSpace(which)); err == nil && n > 0 {
		return n
	}
	if r.drums == nil {
		var got struct {
			Pads []struct {
				Name string `json:"name"`
				Key  int    `json:"key"`
			} `json:"pads"`
		}
		_ = r.getJSON("/api/percussion?kit=large", &got)
		r.drums = got.Pads
		if r.drums == nil {
			r.drums = r.drums[:0]
		}
	}
	want := strings.ToLower(strings.TrimSpace(which))
	for _, d := range r.drums {
		if strings.ToLower(d.Name) == want {
			return d.Key
		}
	}
	for _, d := range r.drums {
		if strings.HasPrefix(strings.ToLower(d.Name), want) {
			return d.Key
		}
	}
	return 0
}

// pick picks up the notes a script's pickUp() named, after finding each of
// them in the score as it now stands.
func (r *scriptRunner) pick(notes []pickedNote) string {
	r.picked = nil
	s := r.app.Current()
	seen := map[pickedNote]bool{}
	for _, n := range notes {
		if seen[n] {
			continue
		}
		seen[n] = true
		ok := n.Part < len(s.Parts) && n.Measure < len(s.Parts[n.Part].Measures)
		if ok {
			m := s.Parts[n.Part].Measures[n.Measure]
			ok = n.Voice < len(m.Voices) && n.Index < len(m.Voices[n.Voice].Elements)
		}
		if !ok {
			why := fmt.Sprintf("there is nothing at place %d of bar %d on staff %d",
				n.Index+1, n.Measure+1, n.Part+1)
			if n.Voice > 0 {
				why += fmt.Sprintf(" in voice %d", n.Voice+1)
			}
			return why
		}
		r.picked = append(r.picked, n)
	}
	sort.SliceStable(r.picked, func(i, j int) bool {
		a, b := r.picked[i], r.picked[j]
		if a.Part != b.Part {
			return a.Part < b.Part
		}
		if a.Measure != b.Measure {
			return a.Measure < b.Measure
		}
		return a.Index < b.Index
	})
	if len(r.picked) > 0 {
		f := r.picked[0]
		r.cur = scriptCursor{part: f.Part, measure: f.Measure, at: f.Index + 1, voice: f.Voice}
	}
	return ""
}

// pickedSel is what is picked up, in the server's selection grammar.
func (r *scriptRunner) pickedSel() string {
	names := make([]string, len(r.picked))
	for i, n := range r.picked {
		names[i] = selOf(n.Part, n.Measure, n.Index, n.Voice)
	}
	return strings.Join(names, ",")
}

// cliMarks are the commands that put a mark on the note before the cursor:
// the endpoint and what it is told, as the page's mark() sends them.
var cliMarks = map[string]struct {
	endpoint string
	params   url.Values
}{
	"artic-accent":        {"articulation", url.Values{"articulation": {"accent"}}},
	"artic-marcato":       {"articulation", url.Values{"articulation": {"marcato"}}},
	"artic-staccato":      {"articulation", url.Values{"articulation": {"staccato"}}},
	"artic-staccatissimo": {"articulation", url.Values{"articulation": {"staccatissimo"}}},
	"artic-tenuto":        {"articulation", url.Values{"articulation": {"tenuto"}}},
	"tie":                 {"tie", url.Values{"tie": {"on"}}},
	"stem-up":             {"stem", url.Values{"stem": {"up"}}},
	"stem-down":           {"stem", url.Values{"stem": {"down"}}},
	"hairpin-cresc":       {"hairpin", url.Values{"hairpin": {"crescendo"}}},
	"hairpin-dim":         {"hairpin", url.Values{"hairpin": {"diminuendo"}}},
}

// cliSpans are the marks that cover a passage, and so need one picked up.
var cliSpans = map[string]bool{"hairpin-cresc": true, "hairpin-dim": true}

// cliLengths are the commands that choose the length a bare note takes.
var cliLengths = map[string]string{
	"dur-whole": "whole", "dur-half": "half", "dur-quarter": "quarter",
	"dur-eighth": "eighth", "dur-sixteenth": "sixteenth", "dur-32nd": "32nd",
}

// runCommand does one of the editor's commands, by the id commandNamed
// found for it.
func (r *scriptRunner) runCommand(id string) string {
	if m, ok := cliMarks[id]; ok {
		if cliSpans[id] && len(r.picked) < 2 {
			return id + " covers a passage: pickUp() the notes it goes over first"
		}
		if r.cur.at == 0 && len(r.picked) == 0 {
			return "there is no note before the cursor for " + id
		}
		q := r.where()
		for k, v := range m.params {
			q[k] = v
		}
		// What is picked up, when something is, as the page's mark()
		// sends it: the mark goes on those notes and not on the cursor.
		if len(r.picked) > 0 {
			q.Set("sel", r.pickedSel())
		}
		_, why := r.post("/api/"+m.endpoint, q)
		return why
	}
	if d, ok := cliLengths[id]; ok {
		r.tool = d
		return ""
	}
	switch id {
	case "slur", "slur-semicolon":
		if len(r.picked) < 2 {
			return "a slur covers a passage: pickUp() the notes it goes over first"
		}
		q := r.where()
		q.Set("slur", "on")
		q.Set("sel", r.pickedSel())
		_, why := r.post("/api/slur", q)
		return why
	case "beam":
		// As the page's beamOrBreak: several picked up are beamed
		// together, one is where a beam is broken.
		if r.cur.at == 0 && len(r.picked) == 0 {
			return "there is no note before the cursor for beam"
		}
		q := r.where()
		q.Set("beam", "start")
		if len(r.picked) > 1 {
			q.Set("beam", "join")
		}
		if len(r.picked) > 0 {
			q.Set("sel", r.pickedSel())
		}
		_, why := r.post("/api/beam", q)
		return why
	case "delete":
		if len(r.picked) == 0 {
			return "delete takes away what is picked up: pickUp() it first"
		}
		_, why := r.post("/api/deleteselection", url.Values{"sel": {r.pickedSel()}})
		r.picked = nil
		return why
	case "transpose-up", "transpose-down":
		// As the page's transposeBy: what is picked up, or with nothing
		// picked up the whole piece, signature and all.
		n := "1"
		if id == "transpose-down" {
			n = "-1"
		}
		q := url.Values{"semitones": {n}, "steps": {n}, "key": {"1"}}
		if len(r.picked) > 0 {
			q.Set("sel", r.pickedSel())
			q.Set("key", "0")
		}
		_, why := r.post("/api/transpose", q)
		return why
	case "clear-selection":
		r.picked = nil
		return ""
	case "add-measure":
		_, why := r.post("/api/addmeasure", nil)
		return why
	case "cursor-left":
		if r.cur.at > 0 {
			r.cur.at--
		}
		return ""
	case "cursor-right":
		r.cur.at++
		return ""
	case "write-note":
		_, why := r.typeOne(typedStep{Kind: "note"})
		return why
	case "write-rest":
		_, why := r.typeOne(typedStep{Kind: "rest"})
		return why
	}
	return id + " is done by the editor itself, and the command line does " +
		"not have it; run the script in the editor"
}

// typeLine writes a line of the typing language, as the page's runTyping
// does: read whole first, so a line with a mistake in it writes nothing.
func (r *scriptRunner) typeLine(line string) string {
	parse, ok := goja.AssertFunction(r.vm.Get("parseTyping"))
	if !ok {
		return "the typing language could not be loaded"
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "abc ") {
		return "a line of ABC is read by the editor, not on the command line"
	}
	v, err := parse(goja.Undefined(), r.vm.ToValue(line))
	if err != nil {
		return err.Error()
	}
	var read struct {
		Error string      `json:"error"`
		Steps []typedStep `json:"steps"`
	}
	text, _ := json.Marshal(v.Export())
	if err := json.Unmarshal(text, &read); err != nil {
		return err.Error()
	}
	if read.Error != "" {
		return read.Error
	}

	type written struct {
		at     string
		marks  []string
		group  string
		beamed bool
	}
	on := map[string]bool{}
	var done []written
	for _, s := range read.Steps {
		switch s.Kind {
		case "mark":
			on[s.Mark] = !on[s.Mark]
			continue
		case "command":
			id, why := r.commandID(s.Name)
			if why != "" {
				return why
			}
			if why := r.runCommand(id); why != "" {
				return why
			}
			continue
		case "bar":
			if s.Barline != "" {
				q := url.Values{"part": {strconv.Itoa(r.cur.part)},
					"measure": {strconv.Itoa(r.cur.measure)}, "style": {s.Barline}}
				if _, why := r.post("/api/barline", q); why != "" {
					return why
				}
			}
			if why := r.nextBar(); why != "" {
				return why
			}
			continue
		}
		at, why := r.typeOne(s)
		if why != "" {
			return why
		}
		if s.Kind != "rest" {
			var marks []string
			for k, v := range on {
				if v {
					marks = append(marks, k)
				}
			}
			dur := s.Dur
			if dur == "" {
				dur = r.tool
			}
			done = append(done, written{at: at, marks: marks,
				group: fmt.Sprint(s.Group), beamed: beamedLength[dur]})
		}
	}

	// The sticky marks, once both ends of every tie and slur are written.
	kinds := r.typeMarks()
	for mark, what := range kinds {
		has := func(w written) bool {
			for _, m := range w.marks {
				if m == mark {
					return true
				}
			}
			return false
		}
		for i := 0; i < len(done); {
			if !has(done[i]) {
				i++
				continue
			}
			j := i
			for j+1 < len(done) && has(done[j+1]) {
				j++
			}
			var run []string
			for _, w := range done[i : j+1] {
				run = append(run, w.at)
			}
			i = j + 1
			sel := strings.Join(run, ",")
			switch {
			case what.Kind == "articulation":
				if _, why := r.post("/api/articulation",
					url.Values{"articulation": {what.Name}, "sel": {sel}}); why != "" {
					return why
				}
			case len(run) < 2:
			case what.Kind == "slur":
				if _, why := r.post("/api/slur", url.Values{"slur": {"yes"}, "sel": {sel}}); why != "" {
					return why
				}
			default:
				if _, why := r.post("/api/tie", url.Values{"tie": {"yes"}, "sel": {sel}}); why != "" {
					return why
				}
			}
		}
	}

	// And the beams, from the spaces in the line.
	for i := 0; i < len(done); {
		j := i
		for j+1 < len(done) && done[j+1].group == done[i].group {
			j++
		}
		var run []string
		for _, w := range done[i : j+1] {
			if w.beamed {
				run = append(run, w.at)
			}
		}
		i = j + 1
		if len(run) == 0 {
			continue
		}
		beam := "none"
		if len(run) > 1 {
			beam = "join"
		}
		if _, why := r.post("/api/beam", url.Values{"beam": {beam}, "sel": {strings.Join(run, ",")}}); why != "" {
			return why
		}
	}
	return ""
}

var beamedLength = map[string]bool{"eighth": true, "sixteenth": true, "32nd": true, "64th": true}

// commandID finds a command by name the way the page does, and refuses one
// that is not a script's to run.
func (r *scriptRunner) commandID(name string) (string, string) {
	find, ok := goja.AssertFunction(r.vm.Get("scriptCommandID"))
	if !ok {
		return "", "the commands could not be loaded"
	}
	v, err := find(goja.Undefined(), r.vm.ToValue(name))
	if err != nil {
		return "", err.Error()
	}
	var got struct {
		ID, Error string
	}
	text, _ := json.Marshal(v.Export())
	_ = json.Unmarshal(text, &got)
	return got.ID, got.Error
}

type typeMark struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

func (r *scriptRunner) typeMarks() map[string]typeMark {
	out := map[string]typeMark{}
	text, _ := json.Marshal(r.vm.Get("typeMarks").Export())
	_ = json.Unmarshal(text, &out)
	return out
}

// The page's own words, lifted out of its files.
//
// By name, the way the page's tests lift them, so that a function moved
// from one file to another is still found. Something renamed is not, and
// TestEveryScriptWordIsFoundInThePage fails before anybody runs a script.
var (
	scriptConsts = []string{
		"typeLengths", "typeBudget", "typeMarks", "typeBars", "consoleBudget",
		"KEY_BINDINGS", "WORD_COMMANDS", "SCRIPT_GROUPS", "SCRIPT_NOT",
		"SCRIPT_ALSO", "latinPlain", "latinVowels", "latinMutes",
		"latinAfterS", "letterSemis", "selectBudget",
	}
	scriptFuncs = []string{
		"consoleVerbs", "commandNamed", "scriptMayRun", "scriptRefusal",
		"chordNotesOf", "transposeName", "latinSyllables", "latinCarry",
		"typeNote", "splitRun", "typeChord", "parseTyping",
	}
)

// scriptDriver runs a script against the words, as the page's runConsole
// does up to the point where the queue is sent.
const scriptDriver = `
var state = { selection: null, multi: [], voice: 0 };
var setTimeout = function (f) { Promise.resolve().then(f); };

function scriptCommandID(name) {
  var cmd = commandNamed(String(name).trim().toLowerCase());
  if (!cmd) return { ID: "", Error: "there is no " + name };
  var why = scriptRefusal(cmd);
  return why ? { ID: "", Error: why } : { ID: cmd.id, Error: "" };
}

function runScriptForCLI(source, read, chords, question, bars, input) {
  var out = { queue: [], said: [], drawings: [], error: "", done: false };
  var verbs = consoleVerbs(out.queue, out.said, read || { staves: [] }, question,
                           { picked: null, chords: chords }, out.drawings);
  var staves = (read && read.staves) || [];
  var look = { bars: bars, staves: staves.length,
               staffNames: staves.map(function (s) { return s.name || ""; }) };
  var AsyncFunction = Object.getPrototypeOf(async function () {}).constructor;
  var run;
  try {
    run = new AsyncFunction(...Object.keys(verbs), "score", "input", "Math", "JSON",
                            '"use strict";\n' + source + "\n");
  } catch (e) {
    out.error = String(e && e.message ? e.message : e);
    out.done = true;
    return out;
  }
  run(...Object.values(verbs), look, JSON.parse(input), Math, JSON).then(
    function () { out.done = true; },
    function (e) { out.error = String(e && e.message ? e.message : e); out.done = true; });
  return out;
}
`

var (
	scriptBundleOnce sync.Once
	scriptBundleText string
	scriptBundleErr  error
)

// scriptBundle is the page's script words and the driver, as one program.
func scriptBundle() (string, error) {
	scriptBundleOnce.Do(func() {
		scriptBundleText, scriptBundleErr = buildScriptBundle(uiFiles)
	})
	return scriptBundleText, scriptBundleErr
}

func buildScriptBundle(files fs.FS) (string, error) {
	names, err := fs.Glob(files, "ui/*.js")
	if err != nil {
		return "", err
	}
	var src strings.Builder
	for _, n := range names {
		b, err := fs.ReadFile(files, n)
		if err != nil {
			return "", err
		}
		src.Write(b)
		src.WriteString("\n")
	}
	lines := strings.Split(src.String(), "\n")

	var out strings.Builder
	var missing []string
	for _, name := range scriptConsts {
		text := liftConst(lines, name)
		if text == "" {
			missing = append(missing, name)
			continue
		}
		// var rather than const: the driver declares its own globals, and a
		// program of lifted pieces is easier to keep whole without the
		// rules about where a const may be seen.
		out.WriteString("var" + strings.TrimPrefix(text, "const") + "\n")
	}
	for _, name := range scriptFuncs {
		text := liftFunc(lines, name)
		if text == "" {
			missing = append(missing, name)
			continue
		}
		out.WriteString(text + "\n")
	}
	if len(missing) > 0 {
		return "", fmt.Errorf("the page no longer has %s", strings.Join(missing, ", "))
	}
	out.WriteString(scriptDriver)
	return out.String(), nil
}

// liftFunc is a top-level function, from its first line to the brace that
// closes it at the start of a line.
func liftFunc(lines []string, name string) string {
	heads := []string{"function " + name + "(", "async function " + name + "("}
	for i, l := range lines {
		if !strings.HasPrefix(l, heads[0]) && !strings.HasPrefix(l, heads[1]) {
			continue
		}
		for j := i; j < len(lines); j++ {
			if strings.HasPrefix(lines[j], "}") {
				return strings.Join(lines[i:j+1], "\n")
			}
		}
	}
	return ""
}

// liftConst is a top-level const, from "const" to the semicolon that ends
// it: where the brackets opened since are all closed again, strings and
// comments not counted.
func liftConst(lines []string, name string) string {
	head := "const " + name + " ="
	for i, l := range lines {
		if !strings.HasPrefix(l, head) {
			continue
		}
		depth := 0
		for j := i; j < len(lines); j++ {
			depth += bracketDepth(lines[j])
			if depth <= 0 && strings.HasSuffix(strings.TrimSpace(lines[j]), ";") {
				return strings.Join(lines[i:j+1], "\n")
			}
		}
	}
	return ""
}

// bracketDepth is how many more brackets a line opens than it closes,
// leaving out what is inside a string or after a // comment.
func bracketDepth(line string) int {
	depth := 0
	var quote rune
	escaped := false
	runes := []rune(line)
	for i, c := range runes {
		if quote != 0 {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == quote:
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'', '`':
			quote = c
		case '/':
			if i+1 < len(runes) && runes[i+1] == '/' {
				return depth
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		}
	}
	return depth
}
