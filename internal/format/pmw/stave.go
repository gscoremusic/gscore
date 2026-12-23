/*
 * stave.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pmw

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/model"
)

// staveOut is one stave as read: its name and its bars.
type staveOut struct {
	num        int
	name, abbr string
	lines      int // stave lines, or -1 where the file does not say
	percussion bool
	bars       []*barOut
}

// barOut is one bar of a stave.
type barOut struct {
	voices      [][]model.Element
	right       model.BarlineStyle
	rightSet    bool
	repeatStart bool
	key         *model.KeySignature
	keyN        bool
	time        *model.TimeSignature
	clef        *model.Clef
	marker      string
	ending      []int
	endingAll   bool
	newline     bool
	repeatSign  bool // T!, the sign for the bar before again
}

func (b *barOut) empty() bool {
	for _, v := range b.voices {
		if len(v) > 0 {
			return false
		}
	}
	return true
}

// ulItem is one piece of underlay waiting for its note.
type ulItem struct {
	text   string
	hyphen bool // the word goes on into the next syllable
	extend bool // the syllable is held, with a line after it
	cont   bool // a note the syllable before is held over
}

// tupletFrame is an irregular group being read.
type tupletFrame struct {
	actual, normal int
	hidden         bool
	elems          []model.Element
}

// pendingTie is an underscore after a note or chord, waiting for the next.
type pendingTie struct {
	from  model.Element
	glide bool // /g: a glissando
	slur  bool // /s, /a or /b with /g: a slur as well
}

// staveState is everything that carries from one item of a stave to the
// next while it is read.
type staveState struct {
	out  *staveOut
	mov  *movement
	bar  *barOut
	zero bool // stave 0, which holds what belongs over the whole score

	octave  int
	halve   int
	key     model.KeySignature
	keyN    bool
	extra   map[model.Step]keyAcc // a custom key's accidentals not drawn
	showAcc model.Accidental
	time    timeSig
	textDef string // what a string with no position is: "below", "above", "ul", "ol"
	stems   model.Stem
	notesOn bool
	cue     bool
	marks   string // [\...\]: marks put on every note until cancelled

	voice  int
	pos    model.Duration // where the next item goes in the current voice
	barAcc map[int]int    // accidentals so far in the bar, by line

	last      model.Element // the last note, chord or rest of the voice
	lastStart model.Duration
	sounding  model.Element // the last note or chord, for x and p
	soundRaw  model.Duration
	tie       *pendingTie
	slurs     int // [slur]s waiting for the next note
	texts     []model.TextMark
	hairpin   *model.Hairpin // opened, waiting for its first note
	openPin   *model.HairpinKind
	pinLast   model.Element // the last element under the open hairpin
	graces    []*model.Note
	slashed   bool
	draws     []drawCall // [draw]s waiting for the next note
	clef      model.Clef // the clef in force, which places the notes
	clefNext  *model.Clef
	keyNext   *model.KeySignature
	keyNextN  bool
	tuplets   []*tupletFrame
	beam      []model.Element
	verses    map[int][]ulItem
	inWord    map[int]bool
}

var ordinal = regexp.MustCompile(`^(\d+)(st|nd|rd|th)$`)

// staveNames are the stave directives, which divide one directive's
// arguments from the next inside a bracket.
var staveNames = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`all alto assume backup baritone barlinestyle
	barnumber bass beamacc beammove beamrit beamslope bottommargin bowing
	breakbarline c cbaritone comma contrabass copyzero couple cue deepbass dots
	doublenotes draw el endcue endline endslur es endstaff endstave ensure fbfont fbtextsize
	footnote h hairpins hairpinwidth halvenotes hclef justify key line linegap mezzo
	midichannel midipitch miditranspose miditremolo midivoice midivolume move name
	newline newmovement newpage nocheck noclef nocount noteheads notes notespacing
	ns o octave olevel olhere oltextsize overdraw overlayfont page printpitch reset
	resume rlevel rmove rsmove rspace sgabove sghere sgnext skip sl slur slurgap
	smove soprabass soprano space ssabove sshere ssnext stave staff stemlength stems
	suspend tenor text textfont textshow textsize tick ties time topmargin transpose
	transposedacc treble trebledescant trebletenor trebletenorb tremolo tripletize
	triplets tuplets ulevel ulhere ultextsize unbreakbarline underlayfont x xline
	xslur z`) {
		m[n] = true
	}
	return m
}()

var clefs = map[string]model.Clef{
	"treble": model.Treble, "bass": model.Bass, "alto": model.Alto, "tenor": model.Tenor,
	"soprano": model.Soprano, "mezzo": model.Mezzo, "baritone": model.Baritone,
	"cbaritone": model.BaritoneC, "contrabass": model.Bass8vb, "deepbass": model.SubBass,
	"hclef": model.Percussion, "noclef": model.NoClef, "soprabass": model.Bass8va,
	"trebledescant": model.Treble8va, "trebletenor": model.Treble8vb,
	"trebletenorb": model.Treble8vb,
}

// adjustTime applies the movement's halvenotes and doublenotes to a meter.
func (m *movement) adjustTime(t timeSig) timeSig {
	for h := m.halve; h > 0; h-- {
		if t.sig.Symbol != model.TimeNumeric {
			if t.mult%2 == 0 {
				t.mult /= 2
			}
			continue
		}
		t.sig.BeatValue *= 2
	}
	for h := m.halve; h < 0; h++ {
		if t.sig.Symbol == model.TimeNumeric && t.sig.BeatValue%2 == 0 {
			t.sig.BeatValue /= 2
		} else {
			t.mult *= 2
		}
	}
	return t
}

func (r *reader) newStave(num int) *staveState {
	m := r.mov
	out := &staveOut{num: num, lines: -1}
	if _, dup := m.staves[num]; dup {
		r.log.add("stave %d is given twice; the second is read", num)
	}
	m.staves[num] = out
	return &staveState{
		out: out, mov: m, bar: &barOut{}, zero: num == 0,
		halve: m.halve, key: m.key, keyN: m.keyN, extra: m.extra, time: m.adjustTime(m.time),
		textDef: "below", notesOn: true, clef: model.Treble,
		barAcc: map[int]int{}, verses: map[int][]ulItem{}, inWord: map[int]bool{},
		pos: model.Duration{Num: 0, Den: 1}, lastStart: model.Duration{Num: 0, Den: 1},
	}
}

// bracket reads stave directives up to the closing bracket, whose opening
// one has been read. Outside a stave st is nil and only [stave] and
// [newmovement] mean anything.
func (r *reader) bracket(st *staveState) (*staveState, signal) {
	sig := sigNone
	for {
		r.skipSpace()
		if r.eof() {
			return st, sig
		}
		c := r.peek()
		if c == ']' {
			r.i++
			return st, sig
		}
		if c == '"' {
			// A rehearsal mark.
			text := plainText(r.quoted())
			r.options()
			if st != nil {
				st.bar.marker = text
			}
			continue
		}
		if c == '\\' {
			// [\.\]: marks for every note from here on.
			j := strings.IndexByte(r.s[r.i+1:], '\\')
			if j < 0 {
				r.i = len(r.s)
				return st, sig
			}
			if st != nil {
				st.marks = r.s[r.i+1 : r.i+1+j]
			}
			r.i += j + 2
			continue
		}
		if isDigit(c) {
			t := r.token()
			if k := strings.IndexByte(t, '/'); k > 0 {
				t = t[:k] // the mark's movement, or its own words
			}
			if m := ordinal.FindStringSubmatch(t); m != nil {
				n, _ := strconv.Atoi(m[1])
				if st != nil {
					st.bar.ending = append(st.bar.ending, n)
				}
				continue
			}
			if n, err := strconv.Atoi(t); err == nil && st != nil {
				r.skipSpace()
				if r.peek() == ']' {
					r.i++
				}
				r.repeatBar(n)
				return st, sig
			}
			continue
		}
		if !isAlnum(c) {
			r.i++
			continue
		}
		name := strings.ToLower(r.word())
		opts := r.options()
		if name == "stave" || name == "staff" {
			r.skipSpace()
			n, ok := r.integer()
			if !ok {
				r.log.add("a [stave] without its number")
				continue
			}
			st = r.newStave(n)
			r.staveArgs(st)
			continue
		}
		if name == "newmovement" {
			// Its options, newpage and the like, are all about the page.
			for !r.eof() && r.peek() != ']' {
				r.i++
			}
			sig = sigNewMovement
			continue
		}
		if st == nil {
			r.log.add("[%s] outside any stave", name)
			r.skipArgs(staveNames)
			continue
		}
		if s := r.directive(st, name, opts); s != sigNone {
			sig = s
		}
	}
}

// staveArgs reads what follows the number in [stave]: the number of lines,
// omitempty, and the names.
func (r *reader) staveArgs(st *staveState) {
	if r.peek() == '/' {
		r.i++
		if n, ok := r.integer(); ok {
			st.out.lines = n
		}
	}
	var names []string
	for {
		save := r.i
		r.skipSpace()
		switch c := r.peek(); {
		case c == '"':
			names = append(names, staveName(r.quoted()))
			r.options()
			continue
		case isAlnum(c):
			w := strings.ToLower(r.token())
			if w == "omitempty" {
				continue
			}
			if w == "draw" {
				r.log.add("a drawing at the start of a stave is not read")
				r.skipArgs(staveNames)
				continue
			}
			r.i = save
		default:
			r.i = save
		}
		break
	}
	if len(names) > 0 {
		st.out.name = names[0]
	}
	if len(names) > 1 {
		st.out.abbr = names[1]
	}
}

// staveName is a stave's name with its line breaks made spaces.
func staveName(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(plainText(s), "|", " ")), " ")
}

// directive does one stave directive.
func (r *reader) directive(st *staveState, name string, opts []string) signal {
	if c, ok := clefs[name]; ok {
		r.skipSpace()
		if v, ok := r.number(); ok {
			st.octave = int(v)
		}
		if name == "hclef" {
			st.out.percussion = true
		}
		clef := c
		st.clef = clef
		if st.bar.empty() {
			st.bar.clef = &clef
		} else {
			st.clefNext = &clef
		}
		return sigNone
	}
	switch name {
	case "endstave", "endstaff":
		r.endStave(st)
		return sigEndStave
	case "key":
		r.skipSpace()
		if k, n, extra, ok := r.keyOf(r.token()); ok {
			st.key, st.keyN, st.extra = k, n, extra
			if st.bar.empty() {
				st.bar.key, st.bar.keyN = &k, n
			} else {
				r.log.add("a key signature in the middle of a bar is taken from the next bar")
				st.pendingKey(k, n)
			}
		}
	case "time":
		r.skipSpace()
		if t, ok := timeOf(r.token()); ok {
			t = st.mov.adjustTime(t)
			st.time = t
			sig := t.sig
			st.bar.time = &sig
		}
		save := r.i
		r.skipSpace()
		if strings.HasPrefix(r.s[r.i:], "->") {
			r.i += 2
			r.skipSpace()
			r.token()
			r.log.add("a time signature shown as another ([time a -> b]) is read as the first")
		} else {
			r.i = save
		}
	case "octave":
		r.skipSpace()
		if v, ok := r.number(); ok {
			st.octave = int(v)
		}
	case "halvenotes":
		st.halve++
	case "doublenotes":
		st.halve--
	case "transpose":
		r.skipSpace()
		if _, ok := r.number(); ok {
			r.log.add("a transposition inside a stave is not applied")
		}
	case "text":
		r.skipSpace()
		w := strings.ToLower(r.word())
		switch w {
		case "underlay":
			st.textDef = "ul"
		case "overlay":
			st.textDef = "ol"
		case "above":
			st.textDef = "above"
		case "below":
			st.textDef = "below"
		case "fb":
			st.textDef = "below"
		}
		save := r.i
		r.skipSpace()
		if _, ok := r.number(); !ok {
			r.i = save
		}
	case "slur", "xslur":
		st.slurs++
	case "endslur", "es":
		if st.sounding != nil {
			marksOf(st.sounding).SlurStop++
		}
	case "line", "xline":
		r.log.add("lines over notes ([line]) are not read")
	case "endline", "el":
	case "reset":
		r.newVoice(st, model.Duration{Num: 0, Den: 1})
		// The manual: after [reset] the accidentals are the key
		// signature's again, where [backup] leaves them as they were.
		st.barAcc = map[int]int{}
	case "backup":
		r.newVoice(st, st.lastStart)
	case "notes":
		r.skipSpace()
		st.notesOn = strings.ToLower(r.word()) != "off"
	case "cue":
		st.cue = true
	case "endcue":
		st.cue = false
	case "stems":
		r.skipSpace()
		switch strings.ToLower(r.word()) {
		case "up":
			st.stems = model.StemUp
		case "down":
			st.stems = model.StemDown
		default:
			st.stems = model.StemAuto
		}
	case "noteheads":
		r.skipSpace()
		r.word()
	case "name":
		r.skipSpace()
		if r.peek() == '"' {
			n := staveName(r.quoted())
			r.options()
			if st.out.name == "" {
				st.out.name = n
			}
		}
		r.skipArgs(staveNames)
	case "all":
		st.bar.endingAll = true
	case "newline":
		st.bar.newline = true
	case "comma", "tick":
		if st.last != nil {
			b := model.BreathComma
			if name == "tick" {
				b = model.BreathTick
			}
			marksOf(st.last).Break = b
		}
	case "skip":
		r.skipSpace()
		if n, ok := r.integer(); ok {
			for i := 0; i < n; i++ {
				r.closeBar(st, model.BarSingle)
			}
		}
	case "draw", "overdraw":
		if c, ok := r.drawArgs(); ok {
			if _, ok := r.drawDefs[strings.ToLower(c.name)]; ok {
				st.draws = append(st.draws, c)
			} else {
				r.log.add("there is no drawing called %s", c.name)
			}
		}
	case "footnote":
		r.log.add("footnotes are not read")
		r.skipArgs(staveNames)
	case "tremolo":
		r.log.add("tremolos between two notes are not read")
	case "tripletize":
		r.log.add("tripletized dotted rhythms ([tripletize]) are read at their written lengths")
	case "couple":
		r.skipSpace()
		r.word()
		r.log.add("coupled staves are read as written, on their own stave")
	default:
		if !staveNames[name] {
			r.log.add("[%s] is not a stave directive gscore knows", name)
		}
		r.skipArgs(staveNames)
	}
	_ = opts
	return sigNone
}

// pendingKey puts a key that came in the middle of a bar on the next one.
func (st *staveState) pendingKey(k model.KeySignature, n bool) {
	st.keyNext = &k
	st.keyNextN = n
}

// repeatBar does [n]: what follows in the bar, its bar line included, n
// times. The bar is written out again in the text, n times over, with \r\
// in its strings counting the copies.
func (r *reader) repeatBar(n int) {
	start := r.i
	end := start
	quoted, depth := false, 0
	for end < len(r.s) {
		c := r.s[end]
		switch {
		case c == '"':
			quoted = !quoted
		case quoted:
			if c == '\\' {
				end = escapeEnd(r.s, end)
				continue
			}
		case c == '[':
			// The stave's end, or a movement's, ends the bar that has no
			// bar line of its own.
			w := strings.ToLower(strings.TrimLeft(r.s[end+1:], " \t\n"))
			if depth == 0 && (strings.HasPrefix(w, "endstave") || strings.HasPrefix(w, "stave") ||
				strings.HasPrefix(w, "endstaff") || strings.HasPrefix(w, "staff") ||
				strings.HasPrefix(w, "newmovement")) {
				goto found
			}
			depth++
		case c == ']':
			depth--
		case c == '|' && depth <= 0:
			end++
			for end < len(r.s) && strings.IndexByte("|?=0123456789", r.s[end]) >= 0 {
				end++
			}
			goto found
		}
		end++
	}
found:
	seg := r.s[start:end]
	closed := strings.Contains(seg, "|")
	var b strings.Builder
	for k := 1; k <= n; k++ {
		if !closed && k > 1 {
			// A bar that ends with the stave is a bar each time.
			b.WriteString("| ")
		}
		s := strings.ReplaceAll(seg, `\r\`, strconv.Itoa(k))
		if k == 1 {
			s = strings.ReplaceAll(s, `\r2\`, "")
		} else {
			s = strings.ReplaceAll(s, `\r2\`, strconv.Itoa(k))
		}
		b.WriteString(s)
		b.WriteByte(' ')
	}
	r.s = r.s[:start] + b.String() + r.s[end:]
}

// newVoice starts another line of music in the bar, at the given point:
// [reset] at its start, [backup] at the note before.
func (r *reader) newVoice(st *staveState, at model.Duration) {
	r.flushBeam(st)
	st.voice++
	for len(st.bar.voices) <= st.voice {
		st.bar.voices = append(st.bar.voices, nil)
	}
	st.pos = at
	st.last = nil
	if at.Num > 0 {
		st.bar.voices[st.voice] = append(st.bar.voices[st.voice],
			&model.Rest{Dur: at, Hidden: true})
	}
}

// staveData reads a stave's music up to [endstave].
func (r *reader) staveData(st *staveState) {
	for {
		r.skipSpace()
		if r.eof() {
			r.endStave(st)
			return
		}
		c := r.peek()
		switch {
		case c == '[':
			r.i++
			next, sig := r.bracket(st)
			if sig == sigEndStave {
				return
			}
			if sig == sigNewMovement {
				r.log.add("[newmovement] inside a stave")
			}
			if next != st {
				// A [stave] with no [endstave] before it.
				r.endStave(st)
				st = next
			}
		case c == '|':
			r.barline(st)
		case c == '"':
			r.text(st)
		case c == '(' && r.at(1) == ':':
			r.i += 2
			st.bar.repeatStart = true
			if !st.bar.empty() {
				r.log.add("a repeat that starts in the middle of a bar is put at the bar's start")
			}
		case c == ':' && r.at(1) == ')':
			r.i += 2
			st.bar.right, st.bar.rightSet = model.BarRepeatEnd, true
		case c == ':':
			r.i++ // a dotted bar line in the middle of a bar
		case c == '(':
			r.i++
			r.chord(st)
		case c == '{':
			r.i++
			r.tupletStart(st)
		case c == '}':
			r.i++
			r.tupletEnd(st)
		case c == '<' || c == '>':
			r.i++
			r.shortOptions()
			kind := model.Crescendo
			if c == '>' {
				kind = model.Diminuendo
			}
			r.hairpinMark(st, kind)
		case c == '/' && r.at(1) == '/':
			r.i += 2
			if st.last != nil {
				marksOf(st.last).Break = model.Caesura
			}
		case c == '_':
			r.i++
			r.tieMark(st)
		case c == ';':
			r.i++
			r.flushBeam(st)
		case c == ',':
			r.i++
			r.integer() // a secondary beam break, which is not kept
		case c == '#' || c == '$' || c == '%' || isAlnum(c):
			r.item(st)
		default:
			r.log.add("%q in a stave is not something gscore reads", string(c))
			r.i++
		}
	}
}

// barline reads a bar line and ends the bar.
func (r *reader) barline(st *staveState) {
	n := 0
	for r.peek() == '|' {
		n++
		r.i++
	}
	style := model.BarSingle
	switch {
	case n == 2:
		style = model.BarDouble
	case n >= 3:
		style = model.BarFinal
	}
	for {
		c := r.peek()
		if c == '?' {
			style = model.BarNone
			r.i++
		} else if c == '=' || isDigit(c) {
			r.i++
		} else {
			break
		}
	}
	r.closeBar(st, style)
}

// closeBar ends the bar being read.
func (r *reader) closeBar(st *staveState, style model.BarlineStyle) {
	r.flushBeam(st)
	b := st.bar
	if len(st.texts) > 0 {
		// Words at the end of a bar go with its last note.
		if el := lastIn(b); el != nil {
			r.attachTexts(st, el)
		}
	}
	if len(st.draws) > 0 {
		// A drawing at the bar line: on the last note, a little after it.
		if el := lastIn(b); el != nil {
			m := marksOf(el)
			for _, c := range st.draws {
				if d, ok := r.placeDrawing(c, noteGeom{}); ok {
					d.OffsetX += 2
					m.Symbols = append(m.Symbols, d)
				}
			}
		}
		st.draws = nil
	}
	if !b.rightSet {
		b.right = style
	} else if b.right == model.BarRepeatEnd && style == model.BarNone {
		b.right = model.BarRepeatEnd
	}
	st.out.bars = append(st.out.bars, b)
	st.bar = &barOut{}
	if st.clefNext != nil {
		st.bar.clef, st.clefNext = st.clefNext, nil
	}
	if st.keyNext != nil {
		st.bar.key, st.bar.keyN, st.keyNext = st.keyNext, st.keyNextN, nil
	}
	st.barAcc = map[int]int{}
	st.voice = 0
	st.pos = model.Duration{Num: 0, Den: 1}
	st.lastStart = st.pos
}

func lastIn(b *barOut) model.Element {
	if len(b.voices) == 0 || len(b.voices[0]) == 0 {
		return nil
	}
	return b.voices[0][len(b.voices[0])-1]
}

// endStave finishes a stave at [endstave] or the end of the file.
func (r *reader) endStave(st *staveState) {
	if !st.bar.empty() || st.bar.marker != "" {
		style := model.BarSingle
		r.closeBar(st, style)
	}
	if n := len(st.out.bars); n > 0 && !st.mov.unfinished {
		last := st.out.bars[n-1]
		if last.right == model.BarSingle {
			last.right = model.BarFinal
		}
	}
	if len(st.tuplets) > 0 {
		r.log.add("an irregular group ({) is not closed")
	}
}

// add puts an element into the current voice.
func (r *reader) add(st *staveState, el model.Element, raw model.Duration) {
	for len(st.bar.voices) <= st.voice {
		st.bar.voices = append(st.bar.voices, nil)
	}
	st.bar.voices[st.voice] = append(st.bar.voices[st.voice], el)
	for _, f := range st.tuplets {
		f.elems = append(f.elems, el)
	}
	if st.clefNext != nil {
		marksOf(el).Clef, st.clefNext = st.clefNext, nil
	}
	if len(st.draws) > 0 {
		m := marksOf(el)
		g := geomOf(el, st.clef)
		for _, c := range st.draws {
			if mark, ok := r.placeDrawing(c, g); ok {
				m.Symbols = append(m.Symbols, mark)
			}
		}
		st.draws = nil
	}
	r.attachTexts(st, el)
	st.lastStart = st.pos
	st.pos = st.pos.Add(el.Duration())
	st.last = el
	if _, rest := el.(*model.Rest); !rest {
		st.sounding, st.soundRaw = el, raw
	}
}

// attachTexts puts the words waiting for a note on it.
func (r *reader) attachTexts(st *staveState, el model.Element) {
	if len(st.texts) == 0 {
		return
	}
	m := marksOf(el)
	for _, t := range st.texts {
		if d, ok := dynamicOf(t.Text); ok && m.Dynamic == model.DynamicNone {
			m.Dynamic = d
			continue
		}
		m.Texts = append(m.Texts, t)
	}
	st.texts = nil
}

func marksOf(el model.Element) *model.Marks {
	switch e := el.(type) {
	case *model.Note:
		return &e.Marks
	case *model.Chord:
		return &e.Marks
	case *model.Rest:
		return &e.Marks
	}
	return &model.Marks{}
}

// text reads a string among the notes: words to sing, or words to read.
func (r *reader) text(st *staveState) {
	raw := r.quoted()
	opts := r.options()
	kind := st.textDef
	for _, o := range opts {
		switch {
		case o == "ul":
			kind = "ul"
		case o == "ol":
			kind = "ol"
		case o == "fb" || o == "fbu":
			kind = "below"
		case o == "a" || o == "ao" || (strings.HasPrefix(o, "a") && len(o) > 1 && isNumberish(o[1:])):
			kind = "above"
		case o == "b" || o == "bu" || o == "m" || (strings.HasPrefix(o, "b") && len(o) > 1 && isNumberish(o[1:])):
			kind = "below"
		}
	}
	if kind == "ul" || kind == "ol" {
		st.addVerse(underlay(raw))
		if kind == "ol" {
			r.log.add("words over the stave (overlay) are read as another verse under it")
		}
		return
	}
	t := textMark(raw)
	if kind == "above" {
		t.Placement = model.PlacementAbove
	} else {
		t.Placement = model.PlacementBelow
	}
	if t.Text == "" {
		return
	}
	st.texts = append(st.texts, t)
}

func isNumberish(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

// hairpinMark opens or closes a hairpin.
func (r *reader) hairpinMark(st *staveState, kind model.HairpinKind) {
	if st.openPin != nil && *st.openPin == kind {
		// Closing: on the last note under it.
		if st.pinLast != nil {
			m := marksOf(st.pinLast)
			if m.Hairpin != nil && m.Hairpin.Kind == kind {
				m.Hairpin.Stop = true
			} else if m.Hairpin == nil {
				m.Hairpin = &model.Hairpin{Kind: kind, Stop: true}
			}
		}
		st.openPin, st.pinLast, st.hairpin = nil, nil, nil
		return
	}
	if st.openPin != nil && st.pinLast != nil {
		// The other kind closes this one first.
		m := marksOf(st.pinLast)
		if m.Hairpin == nil {
			m.Hairpin = &model.Hairpin{Kind: *st.openPin, Stop: true}
		} else {
			m.Hairpin.Stop = true
		}
	}
	k := kind
	st.openPin = &k
	st.pinLast = nil
	st.hairpin = &model.Hairpin{Kind: kind, Start: true}
}

// tieMark reads an underscore after a note or chord.
func (r *reader) tieMark(st *staveState) {
	t := &pendingTie{from: st.sounding}
	if len(st.graces) > 0 {
		t.from = st.graces[len(st.graces)-1]
	}
	hasAB := false
	for _, o := range r.shortOptions() {
		switch {
		case o == "g":
			t.glide = true
		case o == "s":
			t.slur = true
		case strings.HasSuffix(o, "a") || strings.HasSuffix(o, "b"):
			hasAB = true
		}
	}
	if t.glide && hasAB {
		t.slur = true
	}
	if t.from != nil {
		st.tie = t
	}
}

// tupletStart reads the opening of an irregular group: {, {5, {3/7, and
// its options.
func (r *reader) tupletStart(st *staveState) {
	n, s := 3, 0
	if v, ok := r.integer(); ok {
		n = v
		if r.peek() == '/' && isDigit(r.at(1)) {
			r.i++
			v2, _ := r.integer()
			s, n = n, v2
		}
	}
	if s == 0 {
		s = 2
		if n&(n-1) == 0 {
			s = 3
		}
	}
	hidden := false
	for _, o := range r.shortOptions() {
		if o == "x" {
			hidden = !hidden
		}
	}
	var normal int
	switch {
	case n < 2*s:
		normal = s
	case n < 4*s:
		normal = 2 * s
	default:
		normal = 4 * s
	}
	st.tuplets = append(st.tuplets, &tupletFrame{actual: n, normal: normal, hidden: hidden})
}

// tupletEnd closes the innermost irregular group.
func (r *reader) tupletEnd(st *staveState) {
	n := len(st.tuplets)
	if n == 0 {
		r.log.add("a } with no { before it")
		return
	}
	f := st.tuplets[n-1]
	st.tuplets = st.tuplets[:n-1]
	for i, el := range f.elems {
		t := &model.Tuplet{Actual: f.actual, Normal: f.normal, Hidden: f.hidden,
			Start: i == 0, Stop: i == len(f.elems)-1}
		m := marksOf(el)
		if m.Tuplet == nil {
			m.Tuplet = t
			continue
		}
		in := m.Tuplet
		for in.Outer != nil {
			in = in.Outer
		}
		in.Outer = t
	}
}

// tupletScale is what the open irregular groups do to a length.
func (st *staveState) tupletScale(d model.Duration) model.Duration {
	for _, f := range st.tuplets {
		d = d.Scale(f.normal, f.actual)
	}
	return d
}

// flushBeam ends the beam being gathered.
func (r *reader) flushBeam(st *staveState) {
	b := st.beam
	st.beam = nil
	if len(b) == 1 {
		marksOf(b[0]).Beam = model.BeamNone
		return
	}
	for i, el := range b {
		m := marksOf(el)
		switch i {
		case 0:
			m.Beam = model.BeamStart
		case len(b) - 1:
			m.Beam = model.BeamStop
		default:
			m.Beam = model.BeamContinue
		}
	}
}
