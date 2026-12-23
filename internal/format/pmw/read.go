/*
 * read.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pmw

import (
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/symbol"
)

// The reader: the preprocessed text, as a header and then the staves, one
// movement after another.

// movement is one piece of music in the file: a header and its staves.
type movement struct {
	headings []heading
	key      model.KeySignature
	keyN     bool // the pseudo-key N, which is C and does not transpose
	extra    map[model.Step]keyAcc
	time     timeSig
	notime   bool
	// halve is how many times the notes are halved from the start of every
	// stave (negative for doubled), from the halvenotes and doublenotes
	// header directives.
	halve      int
	unfinished bool
	transpose  int
	tempo      int // crotchets a minute, from miditempo
	braces     [][2]int
	brackets   [][2]int
	staves     map[int]*staveOut
}

type heading struct {
	left, centre, right string
}

// timeSig is a meter as PMW writes it, with the multiplier a 2*3/4 has.
type timeSig struct {
	sig  model.TimeSignature
	mult int
}

// length is how long a bar of it is.
func (t timeSig) length() model.Duration {
	m := t.mult
	if m == 0 {
		m = 1
	}
	return model.Duration{Num: t.sig.Beats * m, Den: t.sig.BeatValue}.Reduced()
}

type reader struct {
	s      string
	i      int
	log    *notes
	movs   []*movement
	mov    *movement
	custom map[string][]keyAcc // the keys makekey defines, X1 to X10

	drawDefs  map[string]string           // the drawings, by name, as written
	drawn     map[string]model.SymbolMark // each [draw] worked out, by call
	drawNames map[string]string           // the symbols made, and the shape each is for
	symbols   *symbol.Registry            // what they came to
}

// keyAcc is one accidental of a key: on which letter, and what it does.
type keyAcc struct {
	step           model.Step
	alter, quarter int
	acc            model.Accidental
}

func newReader(s string, log *notes) *reader {
	return &reader{s: s, log: log, drawDefs: map[string]string{}, symbols: symbol.NewRegistry()}
}

func newMovement(prev *movement) *movement {
	m := &movement{
		key:    model.KeySignature{Mode: model.Major},
		time:   timeSig{sig: model.TimeSignature{Beats: 4, BeatValue: 4}},
		staves: map[int]*staveOut{},
	}
	if prev != nil {
		// What a movement does not set it takes from the one before, apart
		// from the things PMW says belong to one movement only.
		m.braces, m.brackets = prev.braces, prev.brackets
	}
	return m
}

func (r *reader) eof() bool { return r.i >= len(r.s) }

func (r *reader) peek() byte {
	if r.i >= len(r.s) {
		return 0
	}
	return r.s[r.i]
}

func (r *reader) at(off int) byte {
	if r.i+off >= len(r.s) || r.i+off < 0 {
		return 0
	}
	return r.s[r.i+off]
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func (r *reader) skipSpace() {
	for r.i < len(r.s) && isSpace(r.s[r.i]) {
		r.i++
	}
}

// number reads a number with an optional sign and fraction, and says
// whether there was one.
func (r *reader) number() (float64, bool) {
	j := r.i
	if j < len(r.s) && (r.s[j] == '-' || r.s[j] == '+') {
		j++
	}
	k := j
	for k < len(r.s) && isDigit(r.s[k]) {
		k++
	}
	if k < len(r.s) && r.s[k] == '.' && k+1 < len(r.s) && isDigit(r.s[k+1]) {
		k++
		for k < len(r.s) && isDigit(r.s[k]) {
			k++
		}
	}
	if k == j {
		return 0, false
	}
	v, err := strconv.ParseFloat(r.s[r.i:k], 64)
	if err != nil {
		return 0, false
	}
	r.i = k
	return v, true
}

// integer reads a run of digits.
func (r *reader) integer() (int, bool) {
	j := r.i
	for j < len(r.s) && isDigit(r.s[j]) {
		j++
	}
	if j == r.i {
		return 0, false
	}
	n, _ := strconv.Atoi(r.s[r.i:j])
	r.i = j
	return n, true
}

// word reads letters and digits.
func (r *reader) word() string {
	j := r.i
	for j < len(r.s) && isAlnum(r.s[j]) {
		j++
	}
	w := r.s[r.i:j]
	r.i = j
	return w
}

// token reads anything up to white space or a closing bracket.
func (r *reader) token() string {
	j := r.i
	for j < len(r.s) && !isSpace(r.s[j]) && r.s[j] != ']' {
		if r.s[j] == '"' {
			// A string inside a token is read whole.
			j++
			for j < len(r.s) && r.s[j] != '"' {
				if r.s[j] == '\\' {
					j = escapeEnd(r.s, j)
					continue
				}
				j++
			}
		}
		j++
	}
	if j > len(r.s) {
		j = len(r.s)
	}
	t := r.s[r.i:j]
	r.i = j
	return t
}

// escapeEnd is where the escape that starts with the backslash at s[i]
// ends. One closed by a second backslash, \it\ or \p\, is taken whole, so
// that \p\" is the page number and the end of the string, not a quote.
func escapeEnd(s string, i int) int {
	if j := strings.IndexByte(s[i+1:], '\\'); j > 0 && j <= 12 && isEscapeBody(s[i+1:i+1+j]) {
		return i + j + 2
	}
	if i+2 > len(s) {
		return len(s)
	}
	return i + 2
}

// quoted reads a string whose opening quote is next, and returns what is
// between the quotes with its escapes still in it.
func (r *reader) quoted() string {
	r.i++ // the opening quote
	var b strings.Builder
	for r.i < len(r.s) {
		c := r.s[r.i]
		if c == '"' {
			r.i++
			break
		}
		if c == '\\' && r.i+1 < len(r.s) {
			e := escapeEnd(r.s, r.i)
			b.WriteString(strings.ReplaceAll(r.s[r.i:e], "\n", " "))
			r.i = e
			continue
		}
		if c == '\n' {
			c = ' '
		}
		b.WriteByte(c)
		r.i++
	}
	return b.String()
}

// options reads the /a/b3/u2 qualifiers that follow a string or a mark,
// each without its slash.
func (r *reader) options() []string {
	var out []string
	for r.peek() == '/' {
		r.i++
		j := r.i
		if j < len(r.s) && r.s[j] == '"' {
			// A further string at the same point, as stave names allow.
			r.quoted()
			out = append(out, "\"")
			continue
		}
		for j < len(r.s) && !isSpace(r.s[j]) && r.s[j] != '/' && r.s[j] != ']' &&
			r.s[j] != '"' && r.s[j] != '[' && r.s[j] != '|' {
			j++
		}
		out = append(out, r.s[r.i:j])
		r.i = j
	}
	return out
}

// shortOptions reads the qualifiers of a tie, an irregular group, a
// hairpin or an accidental: a slash, letters, and a number, as /b, /ip,
// /u4 or /1a. Unlike a string's, they can be followed by a note with
// nothing between.
func (r *reader) shortOptions() []string {
	var out []string
	for r.peek() == '/' {
		c := r.at(1)
		if !isAlnum(c) && c != '-' {
			return out
		}
		r.i++
		j := r.i
		for j < len(r.s) && isDigit(r.s[j]) {
			j++
		}
		for j < len(r.s) && r.s[j] >= 'a' && r.s[j] <= 'z' {
			j++
		}
		if j < len(r.s) && r.s[j] == '-' {
			j++
		}
		for j < len(r.s) && (isDigit(r.s[j]) || r.s[j] == '.') {
			j++
		}
		out = append(out, r.s[r.i:j])
		r.i = j
	}
	return out
}

// parse reads the whole file.
func (r *reader) parse() {
	r.mov = newMovement(nil)
	r.movs = append(r.movs, r.mov)
	r.header()
	for {
		r.skipSpace()
		if r.eof() {
			return
		}
		if r.peek() != '[' {
			r.log.add("music outside any stave was left out")
			for !r.eof() && r.peek() != '[' {
				r.i++
			}
			continue
		}
		r.i++
		st, sig := r.bracket(nil)
		if sig == sigNewMovement {
			r.mov = newMovement(r.mov)
			r.movs = append(r.movs, r.mov)
			r.header()
			continue
		}
		if st != nil && sig != sigEndStave {
			r.staveData(st)
		}
	}
}

// signal is what a bracket of stave directives says about the reading.
type signal int

const (
	sigNone signal = iota
	sigEndStave
	sigNewMovement
)

// headerNames are PMW's header directives. A name that is not one is the
// start of the arguments of the one before, which is how directives whose
// arguments gscore has no use for are passed over.
var headerNames = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`accadjusts accspacing b2pffont bar barlinesize
	barlinespace barlinestyle barnumberlevel barnumbers beamendrests beamflaglength
	beamrests beamthickness bottommargin brace bracestyle bracket breakbarlines
	breakbarlinesx breveledgerextra breverests caesurastyle check checkdoublebars
	clefsize clefstyle clefwidths codemultirests copyzero cuegracesize cuesize
	dotspacefactor doublenotes draw drawbarlines drawstavelines endlinesluradjust
	endlineslurstyle endlinetieadjust endlinetiestyle eps extenderlevel fbsize
	footing footnotesep footnotesize gracesize gracespacing gracestyle
	hairpinlinewidth hairpinwidth halfflatstyle halfsharpstyle halvenotes heading
	hyphenstring hyphenthreshold incpmwfont includepmwfont join joindotted justify
	key keydoublebar keysinglebar keytranspose keywarn landscape lastfooting layout
	ledgerstyle leftmargin linelength longrestfont magnification makekey
	maxbeamslope maxvertjustify midichannel midifornotesoff midistart miditempo
	miditranspose miditremolo midivolume midkeyspacing midtimespacing musicfont
	nobeamendrests nobeamrests nocheck nocheckdoublebars nocodemultirests nokerning
	nokeywarn nosluroverwarnings nospreadunderlay notespacing notime notimebase
	notimewarn nounderlayextenders nowidechars output overlaydepth overlaysize page
	pagefooting pageheading pagelength pmwversion printadjust printgutter printkey
	printscale printtime rehearsalmarks repeatbarfont repeatstyle righttoleft
	selectstave selectstaves sheetdepth sheetsize sheetwidth shortenstems
	sluroverwarnings smallcapsize startbracketbar startlinespacing startnotime
	stavesize stavesizes stavespacing stemlengths stemswap stemswaplevel stretchrule
	suspend systemgap systemseparator textfont textsizes thinbracket time timebase
	timefont timewarn topmargin transpose transposedacc transposedkey trillstring
	tripletfont tripletlinewidth tupletfont tupletlinewidth underlaydepth
	underlayextenders underlaysize underlaystyle unfinished vertaccsize
	b2pf psheading psfooting pslastfooting pspagefooting pspageheading`) {
		m[n] = true
	}
	return m
}()

// header reads header directives up to the first square bracket.
func (r *reader) header() {
	m := r.mov
	for {
		r.skipSpace()
		if r.eof() || r.peek() == '[' {
			return
		}
		c := r.peek()
		if c == '"' {
			r.quoted()
			r.options()
			r.log.add("a string in the header with no directive before it")
			continue
		}
		if !isAlnum(c) {
			r.i++
			continue
		}
		name := strings.ToLower(r.word())
		switch name {
		case "heading", "pageheading":
			r.headingLine(m, name == "heading")
		case "footing", "pagefooting", "lastfooting":
			r.headingLine(nil, false)
		case "key":
			r.skipSpace()
			if k, n, extra, ok := r.keyOf(r.token()); ok {
				m.key, m.keyN, m.extra = k, n, extra
			}
		case "time":
			r.skipSpace()
			if t, ok := timeOf(r.token()); ok {
				m.time = t
			}
		case "notime", "startnotime":
			m.notime = true
		case "unfinished":
			m.unfinished = true
		case "miditempo":
			r.skipSpace()
			if v, ok := r.number(); ok && v > 0 {
				m.tempo = int(v + 0.5)
			}
			r.skipArgs(headerNames)
		case "halvenotes":
			m.halve++
		case "doublenotes":
			m.halve--
		case "transpose":
			r.skipSpace()
			if v, ok := r.number(); ok {
				m.transpose += int(v)
			}
		case "brace", "bracket", "thinbracket":
			ranges := r.staveRanges()
			if name == "brace" {
				m.braces = ranges
			} else if name == "bracket" {
				m.brackets = ranges
			}
		case "draw":
			// A drawing's definition runs to enddraw.
			r.skipSpace()
			name := strings.ToLower(r.word())
			start, end := r.i, r.i
			for !r.eof() {
				r.skipSpace()
				end = r.i
				t := r.token()
				if t == "" {
					r.i++ // a bracket, which a token does not take
				}
				if strings.EqualFold(t, "enddraw") {
					break
				}
				end = r.i
			}
			if name != "" {
				r.drawDefs[name] = r.s[start:end]
			}
		case "makekey":
			r.makeKey()
		default:
			if !headerNames[name] {
				r.log.add("%q is not a header directive gscore knows", name)
			}
			r.skipArgs(headerNames)
		}
	}
}

// skipArgs passes over the arguments of a directive, up to the next name in
// names or the next bracket.
func (r *reader) skipArgs(names map[string]bool) {
	for {
		save := r.i
		r.skipSpace()
		if r.eof() || r.peek() == '[' || r.peek() == ']' {
			return
		}
		if r.peek() == '"' {
			r.quoted()
			r.options()
			continue
		}
		t := r.token()
		w := strings.ToLower(t)
		if k := strings.IndexByte(w, '/'); k > 0 {
			w = w[:k]
		}
		if names[w] {
			r.i = save
			return
		}
	}
}

// staveRanges reads a list such as 1-3 4 5-6.
func (r *reader) staveRanges() [][2]int {
	var out [][2]int
	for {
		save := r.i
		for r.peek() == ' ' || r.peek() == '\t' || r.peek() == ',' {
			r.i++
		}
		a, ok := r.integer()
		if !ok {
			r.i = save
			return out
		}
		b := a
		if r.peek() == '-' {
			r.i++
			if v, ok := r.integer(); ok {
				b = v
			}
		}
		out = append(out, [2]int{a, b})
	}
}

// headingLine reads a heading's size, text and space. Only the text is
// kept, and only for headings, not footings.
func (r *reader) headingLine(m *movement, keep bool) {
	r.skipSpace()
	r.number()
	r.skipSpace()
	if r.peek() != '"' {
		// heading draw <name>: a drawing, which is not read.
		if strings.EqualFold(r.word(), "draw") {
			r.skipSpace()
			r.word()
			r.log.add("a drawing in a heading is not read")
		}
		r.skipArgs(headerNames)
		return
	}
	text := r.quoted()
	r.options()
	save := r.i
	r.skipSpace()
	if _, ok := r.number(); !ok {
		r.i = save
	}
	if m == nil || !keep {
		return
	}
	parts := splitBars(text)
	h := heading{}
	if len(parts) > 0 {
		h.left = plainText(parts[0])
	}
	if len(parts) > 1 {
		h.centre = plainText(parts[1])
	}
	if len(parts) > 2 {
		h.right = plainText(strings.Join(parts[2:], " "))
	}
	m.headings = append(m.headings, h)
}

// splitBars divides a heading at its vertical bars, which are not escaped.
func splitBars(s string) []string {
	var out []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			cur.WriteByte(s[i])
			cur.WriteByte(s[i+1])
			i++
			continue
		}
		if s[i] == '|' {
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(s[i])
	}
	return append(out, cur.String())
}

// keyOf reads a key signature: a letter, a sharp or a flat, and m for
// minor; N; or one of the keys makekey defines. A custom key is drawn as the
// ordinary key it begins with, and the accidentals past that are given back
// to be shown on the notes.
func (r *reader) keyOf(s string) (model.KeySignature, bool, map[model.Step]keyAcc, bool) {
	k := model.KeySignature{Mode: model.Major}
	if s == "" {
		return k, false, nil, false
	}
	l := strings.ToLower(s)
	if l == "n" {
		return k, true, nil, true
	}
	if l[0] == 'x' {
		accs, ok := r.custom[l]
		if !ok {
			// The manual: a custom key never defined is C major.
			return k, false, nil, true
		}
		return customKey(accs, r.log)
	}
	fifths, ok := map[byte]int{'c': 0, 'g': 1, 'd': 2, 'a': 3, 'e': 4, 'b': 5, 'f': -1}[l[0]]
	if !ok {
		r.log.add("%q is not a key signature", s)
		return k, false, nil, false
	}
	rest := l[1:]
	switch {
	case strings.HasPrefix(rest, "#"):
		fifths += 7
		rest = rest[1:]
	case strings.HasPrefix(rest, "$"):
		fifths -= 7
		rest = rest[1:]
	}
	if strings.HasPrefix(rest, "m") {
		k.Mode = model.Minor
		fifths -= 3
	}
	k.Fifths = fifths
	return k, false, nil, true
}

// customKey is a key makekey made, as the ordinary signature it starts
// with and the accidentals left over.
func customKey(accs []keyAcc, log *notes) (model.KeySignature, bool, map[model.Step]keyAcc, bool) {
	k := model.KeySignature{Mode: model.Major}
	sharps := []model.Step{model.StepF, model.StepC, model.StepG, model.StepD, model.StepA, model.StepE, model.StepB}
	flats := []model.Step{model.StepB, model.StepE, model.StepA, model.StepD, model.StepG, model.StepC, model.StepF}
	has := func(order []model.Step, alter int) int {
		n := 0
		for n < len(order) {
			found := false
			for _, a := range accs {
				if a.step == order[n] && a.alter == alter && a.quarter == 0 {
					found = true
				}
			}
			if !found {
				break
			}
			n++
		}
		return n
	}
	// Read the way it is written: a key that starts with a flat is a flat
	// key with something added, and the same for sharps.
	if len(accs) > 0 && accs[0].alter < 0 {
		k.Fifths = -has(flats, -1)
	} else {
		k.Fifths = has(sharps, 1)
	}
	extra := map[model.Step]keyAcc{}
	for _, a := range accs {
		if a.quarter == 0 && a.alter == k.AlterFor(a.step) && a.alter != 0 {
			continue
		}
		extra[a.step] = a
	}
	if len(extra) == 0 {
		extra = nil
	} else {
		log.add("a custom key signature is drawn as the ordinary one it starts with, and the rest of its accidentals on the notes")
	}
	return k, false, extra, true
}

// makeKey reads a makekey directive: the key's name, then accidentals each
// followed by its place on a treble staff, 0 for the bottom line.
func (r *reader) makeKey() {
	r.skipSpace()
	name := strings.ToLower(r.word())
	var accs []keyAcc
	for {
		save := r.i
		r.skipSpace()
		found := false
		for _, a := range accidentals {
			if strings.HasPrefix(r.s[r.i:], a.text) && r.i+len(a.text) < len(r.s) && isDigit(r.s[r.i+len(a.text)]) {
				r.i += len(a.text)
				pos := int(r.s[r.i] - '0')
				r.i++
				step := model.Step((int(model.StepE) + pos) % 7)
				accs = append(accs, keyAcc{step: step, alter: a.alter, quarter: a.quarter, acc: a.acc})
				found = true
				break
			}
		}
		if !found {
			r.i = save
			break
		}
	}
	if r.custom == nil {
		r.custom = map[string][]keyAcc{}
	}
	r.custom[name] = accs
}

// timeOf reads a time signature: 3/4, C, A, or any of them after n*.
func timeOf(s string) (timeSig, bool) {
	t := timeSig{mult: 1}
	if i := strings.IndexByte(s, '*'); i > 0 {
		if n, err := strconv.Atoi(s[:i]); err == nil && n > 0 {
			t.mult = n
		}
		s = s[i+1:]
	}
	switch strings.ToLower(s) {
	case "c":
		t.sig = model.TimeSignature{Beats: 4, BeatValue: 4, Symbol: model.TimeCommon}
		return t, true
	case "a":
		t.sig = model.TimeSignature{Beats: 2, BeatValue: 2, Symbol: model.TimeCut}
		return t, true
	}
	a, b, ok := strings.Cut(s, "/")
	if !ok {
		return t, false
	}
	n, err1 := strconv.Atoi(a)
	d, err2 := strconv.Atoi(b)
	if err1 != nil || err2 != nil || n <= 0 || d <= 0 {
		return t, false
	}
	t.sig = model.TimeSignature{Beats: n, BeatValue: d}
	return t, true
}
