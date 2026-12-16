/*
 * mei.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * MEI files (.mei), read into a score.
 *
 * The Music Encoding Initiative's format is what libraries, editions and
 * musicologists keep music in, and what Verovio draws. A file is a header —
 * who wrote what — and the music: one score per movement, each a definition
 * of its staves and then sections of measures, each measure a staff for
 * every staff in use and each staff a layer for every voice on it.
 *
 * What makes MEI different from the other formats read here is that the
 * marks over the music are kept apart from it. A slur, a dynamic, a hairpin,
 * a pedal, even a tie, is an element of the measure that says where it
 * starts and stops: by the id of a note, or by a time stamp in beats. So a
 * file is read in two passes — the notes, remembering each one's id and
 * where in its bar it falls, and then the marks, hung on the notes they
 * point at.
 *
 * Files from MEI 2013 to 5.1 are read; the releases differ in where a few
 * things are kept (a key as an attribute or as an element, its name keysig
 * or key.sig), and both places are looked in. What a file has that is not
 * read is counted and said.
 */

package mei

import (
	"bytes"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
)

func init() {
	format.RegisterImporter(importer{})
}

type importer struct{}

func (importer) Name() string { return "MEI" }

func (importer) Extensions() []string { return []string{".mei"} }

func (importer) Import(r io.Reader) (*model.Score, error) { return Import(r) }

// ImportAll reads every movement of a file, each a score of its own.
func (importer) ImportAll(r io.Reader) ([]*model.Score, error) { return ImportAll(r) }

// Partial is returned beside a score some of which was not read.
type Partial struct {
	Notes []string
}

func (p *Partial) Error() string {
	if len(p.Notes) == 1 {
		return "mei: " + p.Notes[0]
	}
	return fmt.Sprintf("mei: %d things in the file were not read", len(p.Notes))
}

func (p *Partial) Partial()          {}
func (p *Partial) Details() []string { return p.Notes }

// Import reads the first movement of an MEI file.
func Import(r io.Reader) (*model.Score, error) {
	scores, err := ImportAll(r)
	if len(scores) == 0 {
		return nil, err
	}
	return scores[0], err
}

// ImportAll reads every movement of an MEI file.
func ImportAll(r io.Reader) ([]*model.Score, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("mei: %w", err)
	}
	root, perr := parseTree(bytes.NewReader(data))
	if root == nil {
		return nil, fmt.Errorf("mei: this is not an MEI file: %v", perr)
	}
	docs := []*node{root}
	switch root.name {
	case "mei", "music":
	case "meiCorpus":
		// Several documents in one file: each read in turn.
		docs = root.all("mei")
	default:
		return nil, fmt.Errorf("mei: this is not an MEI file: it opens with <%s>", root.name)
	}
	nodes := map[string]*node{}
	var index func(*node)
	index = func(n *node) {
		if id := n.id(); id != "" {
			if _, ok := nodes[id]; !ok {
				nodes[id] = n
			}
		}
		for _, c := range n.children {
			index(c)
		}
	}
	index(root)
	var scores []*model.Score
	missed := map[string]int{}
	for _, doc := range docs {
		ident := identity(doc.child("meiHead"))
		music := doc
		if doc.name == "mei" {
			music = doc.child("music")
		}
		movements := mdivs(music)
		for _, mdiv := range movements {
			var s *model.Score
			if sc := mdiv.child("score"); sc != nil {
				b := newBuilder(missed, nodes)
				s = b.build(sc)
				if ident.Title == "" {
					ident.Title = pageTitle(sc)
				}
			} else if parts := mdiv.child("parts"); parts != nil {
				s = fromParts(parts, missed, nodes)
			}
			if s == nil {
				continue
			}
			s.Identity = ident
			if label := mdiv.attr("label"); label != "" && len(movements) > 1 {
				s.Identity.Subtitle = label
			}
			s.Normalise()
			scores = append(scores, s)
		}
	}
	if len(scores) == 0 {
		return nil, fmt.Errorf("mei: the file holds no score")
	}
	var notes []string
	if perr != nil {
		notes = append(notes, fmt.Sprintf("the file is damaged (%v); what came before it was read", perr))
	}
	var keys []string
	for k := range missed {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if n := missed[k]; n == 1 {
			notes = append(notes, "one "+k+" was not read")
		} else {
			notes = append(notes, fmt.Sprintf("%s was not read, %d times", k, n))
		}
	}
	if len(notes) > 0 {
		return scores, &Partial{Notes: notes}
	}
	return scores, nil
}

// fromParts reads a movement kept only as its parts, each part its own
// staves, and sets them side by side as a score.
func fromParts(parts *node, missed map[string]int, nodes map[string]*node) *model.Score {
	var out *model.Score
	for _, part := range parts.all("part") {
		b := newBuilder(missed, nodes)
		s := b.build(part)
		if out == nil {
			out = s
			continue
		}
		base := len(out.Parts)
		for _, g := range s.Groups {
			g.First += base
			g.Last += base
			out.Groups = append(out.Groups, g)
		}
		out.Parts = append(out.Parts, s.Parts...)
	}
	if out == nil {
		return nil
	}
	// Parts need not have as many bars as each other: a part that stops
	// early rests to the end.
	most := 0
	for _, p := range out.Parts {
		most = max(most, len(p.Measures))
	}
	for _, p := range out.Parts {
		for len(p.Measures) < most {
			t := p.TimeAt(len(p.Measures) - 1)
			p.Measures = append(p.Measures, &model.Measure{Voices: []*model.Voice{{
				Elements: []model.Element{&model.Rest{Dur: t.BarDuration()}}}}})
		}
	}
	return out
}

// mdivs is the movements of the music, in order: an mdiv can hold others.
func mdivs(music *node) []*node {
	var out []*node
	var walk func(*node)
	walk = func(n *node) {
		for _, c := range n.children {
			switch c.name {
			case "body", "group":
				walk(c)
			case "mdiv":
				if c.child("mdiv") != nil {
					walk(c)
				} else {
					out = append(out, c)
				}
			}
		}
	}
	if music != nil {
		walk(music)
	}
	return out
}

// identity reads who wrote the piece and what it is called, from the
// header's title statement — and the work's, which some files fill in
// instead.
func identity(head *node) model.Identity {
	var id model.Identity
	if head == nil {
		return id
	}
	stmts := []*node{}
	if fd := head.child("fileDesc"); fd != nil {
		stmts = append(stmts, fd.child("titleStmt"))
	}
	for _, w := range []string{"workList", "workDesc"} {
		if wl := head.child(w); wl != nil {
			for _, work := range wl.all("work") {
				stmts = append(stmts, work.child("titleStmt"), work)
			}
		}
	}
	set := func(to *string, v string) {
		if *to == "" {
			*to = strings.TrimSpace(v)
		}
	}
	for _, ts := range stmts {
		if ts == nil {
			continue
		}
		for _, t := range ts.all("title") {
			switch t.attr("type") {
			case "subordinate", "subtitle", "alternative":
				set(&id.Subtitle, textOf(t))
			default:
				set(&id.Title, textOf(t))
			}
		}
		for _, role := range []string{"composer", "lyricist", "librettist", "arranger"} {
			if c := ts.child(role); c != nil {
				setRole(&id, role, textOf(c), set)
			}
		}
		for _, rs := range ts.all("respStmt") {
			for _, p := range append(rs.all("persName"), rs.all("corpName")...) {
				setRole(&id, strings.ToLower(p.attr("role")), textOf(p), set)
			}
		}
	}
	if fd := head.child("fileDesc"); fd != nil {
		if ps := fd.child("pubStmt"); ps != nil {
			if av := ps.child("availability"); av != nil {
				set(&id.Copyright, textOf(av))
			}
		}
	}
	return id
}

func setRole(id *model.Identity, role, name string, set func(*string, string)) {
	switch role {
	case "composer", "creator":
		set(&id.Composer, name)
	case "lyricist", "librettist":
		set(&id.Lyricist, name)
	case "arranger":
		set(&id.Arranger, name)
	}
}

// pageTitle is the title as the page heading gives it, where the header
// gives none.
func pageTitle(sc *node) string {
	sd := sc.child("scoreDef")
	if sd == nil {
		return ""
	}
	for _, h := range sd.all("pgHead") {
		var found string
		var walk func(*node)
		walk = func(n *node) {
			for _, c := range n.children {
				if found != "" {
					return
				}
				if c.name == "rend" && c.attr("type") == "title" {
					found = textOf(c)
					return
				}
				walk(c)
			}
		}
		walk(h)
		if found != "" {
			return found
		}
	}
	return ""
}

// staff is one staff of the score as it is read.
type staff struct {
	n    string
	part *model.Part
	key  model.KeySignature
	// clef is the clef in force, and pendingClef one written at the end
	// of a bar, which the next bar opens in.
	clef        model.Clef
	pendingClef *model.Clef
	// ppq is how many pulses make a quarter, where lengths are given in
	// pulses ("16p").
	ppq int
}

// placed is an element with where it is: which bar, staff and layer, and
// how far into the bar, in whole notes.
type placed struct {
	el      model.Element
	note    *model.Note // where the id was a note's, inside a chord or not
	measure int
	staff   int
	layer   int
	onset   float64
}

type builder struct {
	missed map[string]int
	staves []*staff
	byN    map[string]*staff
	time   model.TimeSignature
	key    model.KeySignature

	ids map[string]*placed
	// layers is every bar's elements, by staff and layer, in order.
	layers []map[[2]int][]*placed
	times  []model.TimeSignature
	// controls is the marks over the music, kept to be hung on it once
	// all of it is read.
	controls []control
	score    *model.Score

	// What a definition between two bars changes, for the bar after it.
	timeChange *model.TimeSignature
	keyChange  *model.KeySignature
	staffKey   map[int]*model.KeySignature
	staffClef  map[int]*model.Clef
	// nodes is every element of the file by its id, for what is written as
	// a copy of another: copyof and sameas.
	nodes map[string]*node
	// ending is the volta the bars being read are under.
	ending *model.Ending
	// leftRepeat is a repeat opening at the left of the next bar.
	leftRepeat bool
	// ppq is the score's pulses to a quarter.
	ppq int
}

type control struct {
	n       *node
	measure int
}

func newBuilder(missed map[string]int, nodes map[string]*node) *builder {
	return &builder{
		missed: missed, byN: map[string]*staff{}, ids: map[string]*placed{}, nodes: nodes,
		time:      model.TimeSignature{Beats: 4, BeatValue: 4},
		key:       model.KeySignature{Mode: model.Major},
		staffKey:  map[int]*model.KeySignature{},
		staffClef: map[int]*model.Clef{},
	}
}

func (b *builder) miss(what string) { b.missed[what]++ }

func (b *builder) build(sc *node) *model.Score {
	b.score = &model.Score{Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}}}
	for _, c := range sc.children {
		switch c.name {
		case "scoreDef":
			if len(b.staves) == 0 {
				b.firstDef(c)
			} else {
				b.changeDef(c)
			}
		case "section", "ending", "expansion":
			b.section(c)
		case "measure":
			b.measure(b.resolve(c))
		case "staffDef":
			b.changeStaff(c)
		case "sb", "pb", "annot", "anchoredText", "staffGrp":
		default:
			b.miss("<" + c.name + "> in a score")
		}
	}
	if len(b.staves) == 0 {
		// A score with no definition of its staves: one staff, as plain
		// as it can be.
		b.addStaff(&node{name: "staffDef", attrs: map[string]string{"n": "1"}}, "")
	}
	for _, st := range b.staves {
		b.score.Parts = append(b.score.Parts, st.part)
	}
	b.hang()
	if len(b.layers) == 0 {
		for _, p := range b.score.Parts {
			p.Measures = []*model.Measure{{Voices: []*model.Voice{{Elements: []model.Element{
				&model.Rest{Dur: b.time.BarDuration()}}}}}}
		}
	}
	return b.score
}

// firstDef reads the score's definition: its meter and key, and its
// staves and how they are grouped.
func (b *builder) firstDef(sd *node) {
	b.ppq, _ = strconv.Atoi(sd.attr("ppq"))
	meter := false
	if t, ok := meterOf(sd); ok {
		b.time, meter = t, true
	}
	if k, ok := keyOf(sd); ok {
		b.key = k
	}
	if g := sd.child("staffGrp"); g != nil {
		b.group(g, "")
	}
	for _, s := range sd.all("staffDef") {
		b.addStaff(s, "")
	}
	// A file that gives the meter on each staff rather than once for the
	// score: the bars are as long as the first staff's.
	if !meter && len(b.staves) > 0 {
		b.time = b.staves[0].part.Time
	}
}

// group reads a group of staves, and the groups inside it: a bracket over
// the strings, a brace over the piano.
func (b *builder) group(g *node, outer string) {
	first := len(b.staves)
	name := labelOf(g)
	for _, c := range g.children {
		switch c.name {
		case "staffDef":
			b.addStaff(c, name)
		case "staffGrp":
			b.group(c, name)
		case "label", "labelAbbr", "grpSym", "instrDef":
		default:
			b.miss("<" + c.name + "> in a group of staves")
		}
	}
	last := len(b.staves) - 1
	symbol := g.attr("symbol")
	if gs := g.child("grpSym"); gs != nil && symbol == "" {
		symbol = gs.attr("symbol")
	}
	if last <= first {
		return
	}
	sg := model.StaffGroup{First: first, Last: last, Name: name,
		Barlines: g.attr("bar.thru") == "true" || g.attr("barthru") == "true"}
	switch symbol {
	case "brace":
		sg.Symbol = model.GroupBrace
	case "bracket", "bracketsq":
		sg.Symbol = model.GroupBracket
	case "line":
		sg.Symbol = model.GroupLine
	default:
		if !sg.Barlines {
			return // nothing drawn and nothing joined: not a group on the page
		}
		sg.Symbol = model.GroupLine
	}
	b.score.Groups = append(b.score.Groups, sg)
}

func labelOf(n *node) string {
	if l := n.child("label"); l != nil {
		return textOf(l)
	}
	return n.attr("label")
}

// addStaff makes the part a staff definition is for.
func (b *builder) addStaff(sd *node, group string) {
	n := sd.attr("n")
	if n == "" {
		n = strconv.Itoa(len(b.staves) + 1)
	}
	name := labelOf(sd)
	if name == "" {
		name = group
	}
	st := &staff{n: n, key: b.key, clef: model.Treble, ppq: b.ppq}
	if v, err := strconv.Atoi(sd.attr("ppq")); err == nil && v > 0 {
		st.ppq = v
	}
	if c, ok := b.clefOf(sd); ok {
		st.clef = c
	}
	if k, ok := keyOf(sd); ok {
		st.key = k
	}
	p := &model.Part{ID: fmt.Sprintf("P%d", len(b.staves)+1), Name: name, Clef: st.clef, Key: st.key, Time: b.time}
	if t, ok := meterOf(sd); ok {
		p.Time = t
	} else if len(b.staves) > 0 {
		p.Time = b.staves[0].part.Time
	}
	if lines, err := strconv.Atoi(sd.attr("lines")); err == nil && lines != 5 && lines > 0 {
		p.StaffLines = lines
	}
	if semi := sd.attr("trans.semi"); semi != "" {
		s, _ := strconv.Atoi(semi)
		d, _ := strconv.Atoi(sd.attr("trans.diat"))
		oct := d / 7
		p.Transpose = model.Transposition{Diatonic: d - 7*oct, Chromatic: s - 12*oct, OctaveChange: oct}
	}
	instr := sd.child("instrDef")
	if instr == nil {
		if lg := sd.child("layerDef"); lg != nil {
			instr = lg.child("instrDef")
		}
	}
	if instr != nil {
		if v, err := strconv.Atoi(instr.attr("midi.instrnum")); err == nil && v >= 0 && v < 128 {
			p.Instrument = model.Instrument(v)
			if sound, ok := model.SoundForInstrument(p.Instrument); ok {
				p.Sound = sound
			}
		}
	}
	st.part = p
	b.staves = append(b.staves, st)
	b.byN[n] = st
}

// changeDef reads a definition between bars: a new meter or key for every
// staff, and changes to single staves.
func (b *builder) changeDef(sd *node) {
	if t, ok := meterOf(sd); ok {
		b.timeChange = &t
	}
	if k, ok := keyOf(sd); ok {
		b.keyChange = &k
	}
	var walk func(*node)
	walk = func(n *node) {
		for _, c := range n.children {
			switch c.name {
			case "staffDef":
				b.changeStaff(c)
			case "staffGrp":
				walk(c)
			}
		}
	}
	walk(sd)
}

func (b *builder) changeStaff(sd *node) {
	st := b.byN[sd.attr("n")]
	if st == nil {
		// A staff that comes in partway through: a part of its own,
		// resting until it starts.
		if sd.attr("n") == "" {
			return
		}
		b.addStaff(sd, "")
		st = b.staves[len(b.staves)-1]
		for i := range b.layers {
			st.part.Measures = append(st.part.Measures, &model.Measure{Voices: []*model.Voice{{
				Elements: []model.Element{&model.Rest{Dur: b.times[i].BarDuration()}}}}})
		}
		return
	}
	i := b.indexOf(st)
	if c, ok := b.clefOf(sd); ok {
		b.staffClef[i] = &c
	}
	if k, ok := keyOf(sd); ok {
		b.staffKey[i] = &k
	}
	if t, ok := meterOf(sd); ok {
		b.timeChange = &t
	}
}

func (b *builder) indexOf(st *staff) int {
	for i, s := range b.staves {
		if s == st {
			return i
		}
	}
	return -1
}

// section reads a section's bars, and the sections and endings in it.
func (b *builder) section(sec *node) {
	if sec.name == "ending" {
		nums := endingNumbers(sec)
		b.ending = &model.Ending{Numbers: nums}
		defer func() { b.ending = nil }()
	}
	before := len(b.layers)
	for _, c := range sec.children {
		switch c.name {
		case "measure":
			b.measure(b.resolve(c))
		case "section", "ending", "expansion":
			b.section(c)
		case "scoreDef":
			b.changeDef(c)
		case "staffDef":
			b.changeStaff(c)
		case "sb", "pb", "annot", "anchoredText", "div":
		case "app", "choice":
			if pick := reading(c); pick != nil {
				b.section(pick)
			}
		default:
			b.miss("<" + c.name + "> in a section")
		}
	}
	if sec.name == "ending" && len(b.layers) > before {
		first, last := before, len(b.layers)-1
		open := true
		if m := b.staves[0].part.Measures[last]; m.RightBarline == model.BarRepeatEnd || m.RightBarline == model.BarRepeatBoth {
			open = false
		}
		for _, st := range b.staves {
			for i := first; i <= last; i++ {
				st.part.Measures[i].Ending = &model.Ending{
					Numbers: b.ending.Numbers, Start: i == first, Stop: i == last, Open: open && i == last,
				}
			}
		}
	}
}

// resolve is an element written as a copy of another — copyof, or sameas —
// read as that one: its attributes and, where it has none of its own, what
// is inside it.
func (b *builder) resolve(n *node) *node {
	src := ref(n.attr("copyof"))
	if src == "" {
		src = ref(n.attr("sameas"))
	}
	t := b.nodes[src]
	if src == "" || t == nil || t == n || t.name != n.name {
		return n
	}
	out := &node{name: n.name, attrs: map[string]string{}, children: n.children, parts: n.parts}
	for k, v := range t.attrs {
		if k != "id" && k != "copyof" && k != "sameas" {
			out.attrs[k] = v
		}
	}
	for k, v := range n.attrs {
		if k != "copyof" && k != "sameas" {
			out.attrs[k] = v
		}
	}
	if len(n.children) == 0 {
		out.children, out.parts = t.children, t.parts
	}
	return out
}

// reading is the version of a passage to read where a file gives more than
// one: the lemma or the first reading, the correction, the regularised.
func reading(n *node) *node {
	for _, want := range []string{"lem", "corr", "reg", "expan"} {
		if c := n.child(want); c != nil {
			return c
		}
	}
	for _, c := range n.children {
		if c.name == "rdg" || c.name == "sic" || c.name == "orig" {
			return c
		}
	}
	return nil
}

func endingNumbers(e *node) []int {
	var out []int
	for _, s := range []string{e.attr("n"), e.attr("label"), labelOf(e)} {
		for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r < '0' || r > '9' }) {
			if v, err := strconv.Atoi(f); err == nil && v > 0 {
				out = append(out, v)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return []int{1}
}

// meterOf reads a meter from a definition, as attributes or as a meterSig.
func meterOf(n *node) (model.TimeSignature, bool) {
	count, unit, sym := n.attr("meter.count"), n.attr("meter.unit"), n.attr("meter.sym")
	if ms := n.child("meterSig"); ms != nil {
		count, unit, sym = ms.attr("count"), ms.attr("unit"), ms.attr("sym")
	}
	if count == "" && sym == "" {
		return model.TimeSignature{}, false
	}
	t := model.TimeSignature{}
	switch sym {
	case "common":
		t = model.TimeSignature{Beats: 4, BeatValue: 4, Symbol: model.TimeCommon}
	case "cut":
		t = model.TimeSignature{Beats: 2, BeatValue: 2, Symbol: model.TimeCut}
	}
	if count != "" {
		beats := 0
		for _, f := range strings.FieldsFunc(count, func(r rune) bool { return r == '+' || r == ' ' }) {
			v, _ := strconv.Atoi(f)
			beats += v
		}
		u, _ := strconv.Atoi(unit)
		if beats > 0 && u > 0 {
			t.Beats, t.BeatValue = beats, u
		}
	}
	if t.Beats <= 0 || t.BeatValue <= 0 {
		return model.TimeSignature{}, false
	}
	return t, true
}

// keyOf reads a key: "3s" three sharps, "2f" two flats, "0" none.
func keyOf(n *node) (model.KeySignature, bool) {
	sig, mode := n.attr("key.sig"), n.attr("key.mode")
	if sig == "" {
		sig = n.attr("keysig")
	}
	if ks := n.child("keySig"); ks != nil {
		sig, mode = ks.attr("sig"), ks.attr("mode")
	}
	if sig == "" || sig == "mixed" {
		return model.KeySignature{}, false
	}
	k := model.KeySignature{Mode: model.Major}
	if mode == "minor" {
		k.Mode = model.Minor
	}
	if sig == "0" {
		return k, true
	}
	v, err := strconv.Atoi(strings.TrimRight(sig, "sf"))
	if err != nil || v < 0 || v > 7 {
		return model.KeySignature{}, false
	}
	if strings.HasSuffix(sig, "f") {
		v = -v
	}
	k.Fifths = v
	return k, true
}

// clefOf reads a clef from a definition or from a clef of its own.
func (b *builder) clefOf(n *node) (model.Clef, bool) {
	shape, line, dis, place := n.attr("clef.shape"), n.attr("clef.line"), n.attr("clef.dis"), n.attr("clef.dis.place")
	if n.name == "clef" {
		shape, line, dis, place = n.attr("shape"), n.attr("line"), n.attr("dis"), n.attr("dis.place")
	} else if c := n.child("clef"); c != nil {
		shape, line, dis, place = c.attr("shape"), c.attr("line"), c.attr("dis"), c.attr("dis.place")
	}
	if shape == "" {
		return model.Treble, false
	}
	switch shape {
	case "perc":
		return model.Percussion, true
	case "TAB":
		b.miss("tablature staff (read as a staff of notes)")
		return model.Treble8vb, true
	case "G", "GG", "F", "C":
		// The sign on its line, with the 8 or 15 the clef carries over
		// or under it.
		sign := map[string]model.ClefSign{"G": model.SignG, "GG": model.SignG,
			"F": model.SignF, "C": model.SignC}[shape]
		n, err := strconv.Atoi(line)
		if err != nil || n < 1 || n > 5 {
			n = map[model.ClefSign]int{model.SignG: 2, model.SignF: 4, model.SignC: 3}[sign]
		}
		octave := map[string]int{"8": 1, "15": 2}[dis]
		if place == "below" {
			octave = -octave
		}
		if shape == "GG" && octave == 0 {
			octave = -1 // the doubled G is the tenor's, an octave down
		}
		return model.NewClef(sign, n, octave), true
	}
	b.miss("clef " + shape + line)
	return model.Treble, false
}
