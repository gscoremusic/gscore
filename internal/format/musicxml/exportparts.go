/*
 * exportparts.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package musicxml

import (
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/version"
)

/*
 * The parts of the file, and the staves each is written on.
 *
 * gscore draws a staff per part and joins the two hands of a piano with a
 * brace; MusicXML writes the piano as one part on two staves. Written out a
 * staff to a part, a piano came back from any other program as two
 * instruments — the second of them called "Part 2" — and the pedalling, the
 * clef of the left hand and every note in it were in a part the file never
 * said was a piano. So a brace that joins the staves of one instrument goes
 * out as what it is: one part, with <staves>.
 */

// filePart is one <part> of the file: the staves it is written on, in
// order, and their indices in the score.
type filePart struct {
	id     string
	staves []*model.Part
	index  []int
	// name is what the part is called, which for a braced instrument is
	// the brace's name: "Piano" stands between its two staves.
	name string
}

// planParts decides which staves go out as which part, and returns where
// each staff of the score went.
func planParts(s *model.Score) ([]filePart, map[int]int) {
	// A brace joining the staves of one instrument. Only one whose staves
	// past the first are unnamed: a brace over two named staves is two
	// instruments somebody chose to join, and the file can say that with
	// a group instead.
	joined := map[int]model.StaffGroup{}
	taken := map[int]bool{}
	for _, g := range s.Groups {
		if g.Symbol != model.GroupBrace || !g.Barlines || g.Last <= g.First ||
			g.First < 0 || g.Last >= len(s.Parts) {
			continue
		}
		ok := true
		for i := g.First; i <= g.Last; i++ {
			p := s.Parts[i]
			if taken[i] || p.Mirrors() ||
				(i > g.First && strings.TrimSpace(p.Name) != "") ||
				len(p.Measures) != len(s.Parts[g.First].Measures) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		for i := g.First; i <= g.Last; i++ {
			taken[i] = true
		}
		joined[g.First] = g
	}

	var out []filePart
	at := map[int]int{}
	for i := 0; i < len(s.Parts); i++ {
		p := s.Parts[i]
		// A staff that shows another's music holds none of its own: the
		// tab under a guitar's notation. The music goes out once.
		if p.Mirrors() {
			continue
		}
		fp := filePart{id: partID(len(out)), name: p.Name}
		if g, ok := joined[i]; ok {
			for j := g.First; j <= g.Last; j++ {
				fp.staves = append(fp.staves, s.Parts[j])
				fp.index = append(fp.index, j)
				at[j] = len(out)
			}
			if strings.TrimSpace(g.Name) != "" {
				fp.name = g.Name
			}
			i = g.Last
		} else {
			fp.staves = []*model.Part{p}
			fp.index = []int{i}
			at[i] = len(out)
		}
		if strings.TrimSpace(fp.name) == "" {
			fp.name = "Part " + strconv.Itoa(len(out)+1)
		}
		out = append(out, fp)
	}
	return out, at
}

// partGroups writes the score's other groups as the part list's: the
// bracket over the woodwind, the line joining a choir.
func partGroups(s *model.Score, plan []filePart, at map[int]int) []partGroupAt {
	type span struct {
		first, last int
		g           model.StaffGroup
	}
	var spans []span
	seen := map[[2]int]bool{}
	for _, g := range s.Groups {
		f, ok1 := at[g.First]
		l, ok2 := at[g.Last]
		if !ok1 || !ok2 || l <= f || seen[[2]int{f, l}] {
			// Inside one part — the piano's own brace — or nothing at all.
			continue
		}
		seen[[2]int{f, l}] = true
		spans = append(spans, span{f, l, g})
	}
	type end struct {
		before int
		stop   bool
		width  int
		g      partGroup
	}
	var ends []end
	for i, sp := range spans {
		num := strconv.Itoa(i + 1)
		symbol := "bracket"
		switch sp.g.Symbol {
		case model.GroupBrace:
			symbol = "brace"
		case model.GroupLine:
			symbol = "line"
		}
		barline := "no"
		if sp.g.Barlines {
			barline = "yes"
		}
		w := sp.last - sp.first
		ends = append(ends,
			end{before: sp.first, width: w, g: partGroup{
				Number: num, Type: "start", Name: sp.g.Name,
				Symbol: symbol, Barline: barline}},
			end{before: sp.last + 1, stop: true, width: w, g: partGroup{
				Number: num, Type: "stop"}})
	}
	// At one place in the list: what closes before what opens, the outer
	// group opening first and closing last.
	sort.SliceStable(ends, func(i, j int) bool {
		a, b := ends[i], ends[j]
		if a.before != b.before {
			return a.before < b.before
		}
		if a.stop != b.stop {
			return a.stop
		}
		if a.stop {
			return a.width < b.width
		}
		return a.width > b.width
	})
	out := make([]partGroupAt, len(ends))
	for i, e := range ends {
		out[i] = partGroupAt{Before: e.before, Group: e.g}
	}
	return out
}

func build(s *model.Score) *scorePartwise {
	divisions := chooseDivisions(s)

	doc := &scorePartwise{Version: "4.0"}
	if s.Identity.Title != "" {
		doc.Work = &work{Title: s.Identity.Title}
	}
	doc.MovementNumber = s.Identity.MovementNumber
	// The movement's own name, where the first bar carries one: the work
	// is the suite and this is the Rondeau.
	for _, p := range s.Parts {
		if len(p.Measures) > 0 && p.Measures[0].SectionTitle != "" {
			doc.MovementTitle = p.Measures[0].SectionTitle
			break
		}
	}
	doc.Ident = &identity{
		Encoding: &encoding{Software: "gscore " + version.Version},
		Source:   s.Identity.Source,
	}
	for _, f := range s.Identity.Extra {
		doc.Ident.Misc = append(doc.Ident.Misc, miscField{Name: f.Name, Value: f.Value})
	}
	if s.Identity.Composer != "" {
		doc.Ident.Creators = append(doc.Ident.Creators,
			creator{Type: "composer", Name: s.Identity.Composer})
	}
	// The arranger is a creator of its own kind, which is the whole reason
	// for keeping it apart from the composer: written into the composer's
	// name it comes back as part of it, and a catalogue looking for the
	// arranger's work finds nothing.
	if s.Identity.Arranger != "" {
		doc.Ident.Creators = append(doc.Ident.Creators,
			creator{Type: "arranger", Name: s.Identity.Arranger})
	}
	// And the lyricist, for the same reason: "lyricist" is one of the
	// kinds of creator the specification lists, and a song whose words
	// are by somebody else says so there.
	if s.Identity.Lyricist != "" {
		doc.Ident.Creators = append(doc.Ident.Creators,
			creator{Type: "lyricist", Name: s.Identity.Lyricist})
	}
	// The title as it is printed, first among the credits. The work-title
	// is the catalogue's; this is the page's, and a reader laying out a
	// title page reads this one.
	if s.Identity.Title != "" {
		doc.Credits = append(doc.Credits, creditElem{
			Type:  []string{"title"},
			Words: []string{s.Identity.Title},
		})
	}
	// The subtitle, where the format has somewhere for it.
	//
	// Not as a creator: a subtitle is not a person, "subtitle" is not one
	// of the kinds of creator the specification lists, and nothing else
	// reading the file would have found it there — gscore included, which
	// is how a file gscore wrote came back without the subtitle it went
	// out with. It belongs in the credits, which are what is printed on
	// the first page, and in <work-number>, which is where a catalogue
	// number goes and is what a subtitle most often holds.
	if s.Identity.Subtitle != "" {
		doc.Credits = append(doc.Credits, creditElem{
			Type:  []string{"subtitle"},
			Words: []string{s.Identity.Subtitle},
		})
		if doc.Work == nil {
			doc.Work = &work{}
		}
		doc.Work.Number = s.Identity.Subtitle
	}
	if s.Identity.Composer != "" {
		doc.Credits = append(doc.Credits, creditElem{
			Type:  []string{"composer"},
			Words: strings.Split(s.Identity.Composer, "\n"),
		})
	}
	if s.Identity.Arranger != "" {
		doc.Credits = append(doc.Credits, creditElem{
			Type:  []string{"arranger"},
			Words: strings.Split(s.Identity.Arranger, "\n"),
		})
	}
	if s.Identity.Lyricist != "" {
		doc.Credits = append(doc.Credits, creditElem{
			Type:  []string{"lyricist"},
			Words: strings.Split(s.Identity.Lyricist, "\n"),
		})
	}
	doc.Ident.Rights = s.Identity.Copyright

	plan, at := planParts(s)
	numbers, pickup := barNumbers(s)
	for pi, fp := range plan {
		sp := scorePart{ID: fp.id, Name: fp.name,
			Abbreviation: fp.staves[0].Abbreviation}
		kit := drumKeys(fp.staves)
		if len(kit) > 0 {
			// A drum part is a list of the drums it plays, each its own
			// instrument with the key it sounds on; the notes name them.
			for _, key := range kit {
				name := "Drum"
				if pn, ok := model.PercussionByKey(key); ok {
					name = pn.Name
				}
				iid := drumID(fp.id, key)
				sp.ScoreInsts = append(sp.ScoreInsts, scoreInstrument{ID: iid, Name: name})
				sp.MidiInsts = append(sp.MidiInsts, midiInstrument{
					ID: iid, Channel: 10, Unpitched: key + 1,
				})
			}
		} else {
			iid := fp.id + "-I1"
			sp.ScoreInsts = []scoreInstrument{{ID: iid, Name: fp.name}}
			// MusicXML counts programs from one. Channel ten is the
			// drums' in General MIDI, so a pitched part steps over it.
			ch := pi + 1
			if ch >= 10 {
				ch++
			}
			if ch > 16 {
				ch = 0
			}
			sp.MidiInsts = []midiInstrument{{
				ID: iid, Channel: ch, Program: int(fp.staves[0].Instrument) + 1,
			}}
		}
		doc.PartList.ScoreParts = append(doc.PartList.ScoreParts, sp)
		doc.Parts = append(doc.Parts, buildPart(s, fp, pi, divisions, numbers, pickup))
	}
	doc.PartList.Groups = partGroups(s, plan, at)
	return doc
}

func partID(i int) string { return "P" + strconv.Itoa(i+1) }

// drumID names the instrument one drum of a part is.
func drumID(part string, key int) string {
	return part + "-I" + strconv.Itoa(key+1)
}

// drumKeys is every drum a part's staves strike, in key order.
func drumKeys(staves []*model.Part) []int {
	seen := map[int]bool{}
	note := func(n *model.Note) {
		if n != nil && n.Percussion > 0 {
			seen[n.Percussion] = true
		}
	}
	for _, p := range staves {
		for _, m := range p.Measures {
			for _, v := range m.Voices {
				for _, el := range v.Elements {
					switch e := el.(type) {
					case *model.Note:
						note(e)
					case *model.Chord:
						for _, n := range e.Notes {
							note(n)
						}
					}
					if mk := marksOf(el); mk != nil && mk.Grace != nil {
						for _, n := range mk.Grace.Notes {
							note(n)
						}
					}
				}
			}
		}
	}
	out := make([]int, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// barNumbers is what each bar is called, and whether the first is an upbeat.
//
// The file says both, which is more than gscore keeps: the engraver works the
// numbering out — bar one is the first full bar, so an opening bar shorter
// than its meter followed by a full one is an upbeat and is not counted — and
// a bar that restarts the count says so. The same rule here, so the file
// numbers its bars the way the page does and marks the upbeat as one.
func barNumbers(s *model.Score) ([]string, bool) {
	n := s.MeasureCount()
	pickup := false
	if n >= 2 {
		var bar model.Duration
		for _, p := range s.Parts {
			if len(p.Measures) > 0 {
				bar = p.TimeAt(0).BarDuration()
				break
			}
		}
		first := s.MeasureDuration(0)
		pickup = !bar.IsZero() && !first.IsZero() && first.Cmp(bar) < 0 &&
			s.MeasureDuration(1).Cmp(bar) == 0
	}
	out := make([]string, n)
	count := 1
	if pickup {
		count = 0
	}
	for i := 0; i < n; i++ {
		for _, p := range s.Parts {
			if i < len(p.Measures) && p.Measures[i].NumberFrom != nil {
				count = *p.Measures[i].NumberFrom
				break
			}
		}
		out[i] = strconv.Itoa(count)
		count++
	}
	return out, pickup
}

// staffCtx is what writing one staff of a part needs to know.
type staffCtx struct {
	part      *model.Part
	number    int // which staff of the part, from one; nothing for a part on one
	staves    int // how many staves the part has
	octaves   int // the octave a Treble8vb staff keeps in its clef
	clef      model.Clef
	divisions int
	partID    string
}

// writtenOn is the staff a note goes on in the file: its own, or the one
// next to it for a note written across (see model.CrossStaff). MusicXML
// says that with the note's <staff> alone, the voice carrying on as it was.
// A part on one staff has nowhere to send it and keeps it.
func (c *staffCtx) writtenOn(mk *model.Marks) int {
	if c.number == 0 || mk == nil || mk.Cross == model.OnOwnStaff {
		return c.number
	}
	if n := c.number + int(mk.Cross); n >= 1 && n <= c.staves {
		return n
	}
	return c.number
}

func buildPart(s *model.Score, fp filePart, index, divisions int,
	numbers []string, pickup bool) xmlPart {
	out := xmlPart{ID: fp.id}
	lead := fp.staves[0]
	multi := len(fp.staves) > 1

	// A repeat that opens is written on the left of the bar it opens, so the
	// style of the bar before decides it. Carried forward rather than looked
	// back at, because it has to be the first thing in the measure.
	var opening *barline

	// The rehearsal marks, with the sequence worked out: a mark is kept as
	// a place in the sequence and the letter is derived, so the letter is
	// what has to be written into the file.
	//
	// Counted by position, with no bar numbers handed in. That is what the
	// rest of this file does too — every <measure number> below is its
	// place — so a score whose marks are named after their bars comes out
	// agreeing with its own numbering. The engraver knows better, about
	// upbeats and about a numbering a file stated for itself, and it is
	// the engraver's business: it is about the page and this is about the
	// file.
	marks := s.RehearsalMarks(nil)

	ctxs := make([]*staffCtx, len(fp.staves))
	for si, p := range fp.staves {
		c := &staffCtx{part: p, divisions: divisions, partID: fp.id, staves: len(fp.staves)}
		if multi {
			c.number = si + 1
		}
		// The treble clef with an 8 under it is the one clef that carries
		// an octave in its sign, and MusicXML writes the notes under it
		// where they sound. gscore keeps what is written — see
		// model.Treble8vb — so the octave the clef puts in the sound is
		// taken out of the writing here, as the reading put it in. A
		// tenor's middle C goes back out as the C below it, which is the
		// one that will be read as middle C.
		if p.Clef == model.Treble8vb {
			c.octaves = -1
		}
		ctxs[si] = c
	}

	for mi, m := range lead.Measures {
		number := strconv.Itoa(mi + 1)
		if mi < len(numbers) {
			number = numbers[mi]
		}
		xm := xmlMeasure{Number: number, Implicit: pickup && mi == 0}

		// A new line of music, where somebody asked for one.
		if mi > 0 && m.SystemBreak {
			xm.add(measureItem{Print: &printElem{NewSystem: "yes"}})
		}

		// A volta bracket opens on the left of its first bar, on the
		// barline the repeat before it may already have put there.
		if m.Ending != nil && m.Ending.Start {
			if opening == nil {
				opening = &barline{Location: "left"}
			}
			opening.Ending = &endingTag{Number: endingNumber(m.Ending), Type: "start"}
		}
		if opening != nil {
			xm.add(measureItem{Barline: opening})
			opening = nil
		}

		// The clef, key and meter: stated in full on the first measure,
		// and again wherever the music changes one of them.
		//
		// They used to be written once and never again, which was the
		// reading of them said back: a piece that changes key or meter
		// halfway through came out of gscore having changed neither, and
		// a file of three movements was written as one.
		if a := measureAttributes(fp, ctxs, mi, divisions); a != nil {
			xm.add(measureItem{Attributes: a})
		}
		for _, c := range ctxs {
			c.clef = c.part.ClefAt(mi)
		}

		if index == 0 {
			// The speed, on the bar it is set at. Like the mark at the head
			// of the score it belongs to the piece, so it is written once,
			// on the first part.
			if mi == 0 && s.Tempo.BPM > 0 && !unwrittenTempo(s.Tempo) {
				d := buildTempo(s.Tempo)
				xm.add(measureItem{Direction: &d})
			}
			if mi > 0 {
				if t := s.TempoChangeAt(mi); t != nil {
					d := buildTempo(*t)
					xm.add(measureItem{Direction: &d})
				}
			}
			// The rehearsal mark, written once on the top part.
			//
			// gscore keeps it on every staff of the bar, because that is
			// what it means; the file writes it once, because that is what
			// every program reading one expects and because writing it on
			// all twenty staves of an orchestral score would have every
			// reader print twenty letters. It is first in the bar, before
			// the notes, since it names the bar rather than anything in it.
			if text := marks[mi]; text != "" {
				d := direction{
					Placement: "above",
					Types:     []directionType{{Rehearsal: text}},
				}
				xm.add(measureItem{Direction: &d})
			}
			// A segno or a coda sign marks the bar it stands over, and
			// stands at its head unless it was put at the end.
			if m.Sign != model.NoSign && !m.SignAtEnd {
				d := buildSign(m.Sign)
				xm.add(measureItem{Direction: &d})
			}
		}

		// Every staff of the part, and every voice of each.
		//
		// A bar is written through once for each voice, with <backup>
		// winding the position back to the start of the bar between them.
		// That is the only way MusicXML has of saying two lines share a
		// staff, and the way it says the two hands of a piano share a bar.
		// Writing voice one and stopping meant a piano part whose right
		// hand held a note under a moving line came out of gscore with the
		// held note simply gone — no warning, no sign in the file that
		// anything had been there. The music still looked right in gscore,
		// which is the worst way for an export to be wrong.
		pos, longest := 0, 0
		for si, c := range ctxs {
			if mi >= len(c.part.Measures) {
				continue
			}
			sm := c.part.Measures[mi]
			for vi, voice := range sm.Voices {
				if voice == nil || len(voice.Elements) == 0 {
					continue
				}
				// Back to the start of the bar before each voice after the
				// first. By what was actually written rather than by the
				// bar's nominal length: a bar that does not add up — a
				// pickup, or one somebody is halfway through — still has to
				// wind back to where it began and no further.
				if pos > 0 {
					xm.add(measureItem{Shift: &shift{Duration: pos, Back: true}})
				}
				// Numbered across the part, four to a staff: the voices of
				// the left hand are not the voices of the right.
				name := strconv.Itoa(vi + 1)
				if multi {
					name = strconv.Itoa(si*4 + vi + 1)
				}
				pos = writeVoice(&xm, c, voice, name, mi)
				if pos > longest {
					longest = pos
				}
			}
		}

		// What is written at the end of the bar stands at its end: on to
		// it from wherever the last voice stopped.
		var closing []direction
		if index == 0 {
			if m.Sign != model.NoSign && m.SignAtEnd {
				closing = append(closing, buildSign(m.Sign))
			}
			if m.Jump != nil {
				closing = append(closing, buildJump(m.Jump))
			}
		}
		closing = append(closing, closingSpans(ctxs, mi)...)
		if len(closing) > 0 && longest > pos {
			xm.add(measureItem{Shift: &shift{Duration: longest - pos}})
		}
		for i := range closing {
			xm.add(measureItem{Direction: &closing[i]})
		}

		b := buildBarline(m.RightBarline)
		if m.Ending != nil && m.Ending.Stop {
			if b == nil {
				b = &barline{Location: "right"}
			}
			kind := "stop"
			if m.Ending.Open {
				kind = "discontinue"
			}
			b.Ending = &endingTag{Number: endingNumber(m.Ending), Type: kind}
		}
		if b != nil {
			xm.add(measureItem{Barline: b})
		}
		// And what it opens goes at the head of the next one.
		opening = openingBarline(m.RightBarline)
		out.Measures = append(out.Measures, xm)
	}
	return out
}

// measureAttributes is the clef, key, meter and the rest a bar states: all of
// them on the first bar, and on any other only what changes there.
func measureAttributes(fp filePart, ctxs []*staffCtx, mi, divisions int) *attributes {
	lead := fp.staves[0]
	multi := len(fp.staves) > 1
	m := lead.Measures[mi]
	clefOf := func(c *staffCtx, cl model.Clef) clef {
		v := clefSigns[cl]
		v.Number = c.number
		return v
	}
	if mi == 0 {
		a := &attributes{
			Divisions: divisions,
			Keys:      []key{{Fifths: lead.Key.Fifths, Mode: modeNames[lead.Key.Mode]}},
			Times:     []time{*buildTime(lead.Time)},
		}
		if multi {
			a.Staves = len(fp.staves)
		}
		for _, c := range ctxs {
			a.Clefs = append(a.Clefs, clefOf(c, c.part.Clef))
			// How many lines the staff is ruled with, where it is not the
			// ordinary five: one for a drum that has no pitch, three for a
			// percussion desk. Read and never written, so a score of
			// one-line staves saved back out came in again as a page of
			// violins.
			if n := c.part.StaffLines; n > 0 && n != 5 {
				lines := n
				a.Details = append(a.Details, staffDetails{Number: c.number, Lines: &lines})
			}
		}
		// What the staff sounds as against what it reads: the clarinet in
		// B flat a tone below its part. The octave the reading moved into
		// the transposition for a treble clef with an 8 under it goes back
		// into the clef, where the file keeps it (see writeAnOctaveUp).
		t := lead.Transpose
		if lead.Clef == model.Treble8vb {
			t.OctaveChange++
		}
		if !t.IsZero() {
			a.Transposes = []transpose{{
				Diatonic: t.Diatonic, Chromatic: float64(t.Chromatic),
				OctaveChange: t.OctaveChange,
			}}
		}
		return a
	}
	a := &attributes{}
	any := false
	if m.Key != nil {
		a.Keys = []key{{Fifths: m.Key.Fifths, Mode: modeNames[m.Key.Mode]}}
		any = true
	}
	if m.Time != nil {
		a.Times = []time{*buildTime(*m.Time)}
		any = true
	}
	for _, c := range ctxs {
		if mi < len(c.part.Measures) {
			if cl := c.part.Measures[mi].Clef; cl != nil {
				a.Clefs = append(a.Clefs, clefOf(c, *cl))
				any = true
			}
		}
	}
	if !any {
		return nil
	}
	return a
}

// writeVoice writes one voice of one staff of a bar, and reports how far into
// the bar it reached, in divisions.
func writeVoice(xm *xmlMeasure, c *staffCtx, voice *model.Voice, name string, mi int) int {
	pos := 0
	beams := beamsOf(voice, c.part.TimeAt(mi))
	bar := c.part.TimeAt(mi).BarDuration()
	for ei, el := range voice.Elements {
		dur := durationIn(el.Duration(), c.divisions)
		mk := marksOf(el)

		// A rest that is not printed is space and not silence: the other
		// voice is holding that beat. MusicXML says so with <forward>,
		// which a reader takes as space; written as a rest it came back
		// as one, printed, in the middle of the other voice's music.
		if r, ok := el.(*model.Rest); ok && r.Hidden && !carriesMarks(mk) {
			xm.add(measureItem{Shift: &shift{Duration: dur, Voice: name, Staff: c.number}})
			pos += dur
			continue
		}

		// The chord symbol over this note, just before it.
		if mk != nil && mk.Chord != nil {
			if h := buildHarmony(mk.Chord); h != nil {
				xm.add(measureItem{Harmony: h})
			}
		}
		// The words written on a note go before it, and before its
		// dynamic: "più p" is a word in front of the letters, and the order
		// the directions are written in is the order a reader prints them
		// in.
		for _, t := range textsOf(el) {
			if dir, ok := buildWords(t); ok {
				dir.Staff = c.number
				xm.add(measureItem{Direction: &dir})
			}
		}
		// A dynamic is a direction, written immediately before the note it
		// applies to. The order is the meaning.
		if d := dynamicOf(el); d != model.DynamicNone {
			text := ""
			if mk != nil {
				text = mk.DynamicText
			}
			dir := buildDynamic(d, text)
			dir.Staff = c.number
			xm.add(measureItem{Direction: &dir})
		}
		// A clef written in the middle of a bar: the sign goes in front of
		// the note it changes at, which is what the specification means by
		// attributes between notes.
		if mk != nil && mk.Clef != nil {
			cl := clefSigns[*mk.Clef]
			cl.Number = c.number
			xm.add(measureItem{Attributes: &attributes{Clefs: []clef{cl}}})
			c.clef = *mk.Clef
		}
		// And the spans that begin or end here: the hairpin, the octave
		// line, the pedal. Directions like the rest, so they stand before
		// the note they are hung on, which is where a reader looks for
		// them.
		for _, dir := range buildSpans(mk) {
			d := dir
			d.Staff = c.number
			xm.add(measureItem{Direction: &d})
		}

		// The little notes before it, which take no time of their own.
		if mk != nil && mk.Grace != nil {
			for _, g := range buildGraces(mk.Grace, c) {
				note := g
				note.Voice, note.Staff = name, c.number
				xm.add(measureItem{Note: &note})
			}
		}

		notes := buildElement(el, c)
		for i := range notes {
			note := notes[i]
			note.Voice = name
			note.Staff = c.writtenOn(mk)
			// Beams on the note that starts a chord, which is what is
			// beamed; the rest of its noteheads hang from the same stem.
			if i == 0 {
				note.Beams = beams[ei]
			}
			// A bar nobody plays is the rest that fills it, whatever its
			// length: not a note value, and so not written as one.
			if r, ok := el.(*model.Rest); ok && len(voice.Elements) == 1 &&
				!r.Hidden && !bar.IsZero() && r.Dur.Cmp(bar) == 0 && r.Tuplet == nil {
				note.Rest = &restElem{Measure: "yes"}
				note.Type, note.Dots = "", nil
			}
			xm.add(measureItem{Note: &note})
		}
		pos += dur
	}
	return pos
}

// carriesMarks says a hidden rest has something written on it that has to
// stand on a note: a fermata, a dynamic, the end of a slur.
func carriesMarks(m *model.Marks) bool {
	if m == nil {
		return false
	}
	return len(m.Articulations) > 0 || m.Dynamic != model.DynamicNone ||
		m.Hairpin != nil || m.Pedal != nil || m.Octave != nil ||
		m.SlurStart > 0 || m.SlurStop > 0 || len(m.Texts) > 0 ||
		m.Chord != nil || len(m.Lyrics) > 0 || m.Tuplet != nil || m.Grace != nil
}

// closingSpans are the ends of spans that close after the last note of a bar
// rather than on it: the pedal let up once the chord it holds is over.
func closingSpans(ctxs []*staffCtx, mi int) []direction {
	var out []direction
	for _, c := range ctxs {
		if mi >= len(c.part.Measures) {
			continue
		}
		for _, v := range c.part.Measures[mi].Voices {
			if v == nil {
				continue
			}
			for _, el := range v.Elements {
				mk := marksOf(el)
				if mk == nil || mk.Pedal == nil || !mk.Pedal.StopAfter {
					continue
				}
				line := "yes"
				if mk.Pedal.Text {
					line = "no"
				}
				out = append(out, direction{
					Placement: "below",
					Types:     []directionType{{Pedal: &pedalElem{Type: "stop", Line: line}}},
					Staff:     c.number,
				})
			}
		}
	}
	return out
}

// buildSign writes a segno, a coda sign, Fine or To Coda: the sign or the
// words, and what it means to a player.
func buildSign(sg model.Sign) direction {
	d := direction{Placement: "above"}
	switch sg {
	case model.Segno:
		d.Types = []directionType{{Segno: &empty{}}}
		d.Sound = &sound{Segno: "segno"}
	case model.Coda:
		d.Types = []directionType{{Coda: &empty{}}}
		d.Sound = &sound{Coda: "coda"}
	case model.Fine:
		d.Types = []directionType{{Words: []wordsElem{{Text: sg.Label(), Style: "italic"}}}}
		d.Sound = &sound{Fine: "yes"}
	case model.ToCoda:
		d.Types = []directionType{{Words: []wordsElem{{Text: sg.Label(), Style: "italic"}}}}
		d.Sound = &sound{ToCoda: "coda"}
	}
	return d
}

// buildJump writes D.C., D.S. and their forms: the words, and the going back.
func buildJump(j *model.Jump) direction {
	snd := &sound{DaCapo: "yes"}
	if j.From == model.FromSegno {
		snd = &sound{DalSegno: "segno"}
	}
	return direction{
		Placement: "above",
		Types:     []directionType{{Words: []wordsElem{{Text: j.Label(), Style: "italic"}}}},
		Sound:     snd,
	}
}

// beamsOf is the beams on each element of a voice, as the page draws them.
//
// Every level of them. The first beam joins the whole group; the second joins
// the runs of sixteenths in it, and a sixteenth alone at the end of a group
// carries a stub pointing back at the note before it — the hook after a
// dotted eighth.
func beamsOf(v *model.Voice, t model.TimeSignature) map[int][]beamElem {
	out := map[int][]beamElem{}
	for _, g := range engrave.BeamGroups(v, t) {
		flags := make([]int, len(g))
		for i, ei := range g {
			flags[i] = flagsOf(v.Elements[ei])
		}
		for i, b := range beamLevels(flags) {
			out[g[i]] = b
		}
	}
	return out
}

// flagsOf is how many flags an element would have on its own.
func flagsOf(el model.Element) int {
	mk := marksOf(el)
	d := el.Duration()
	if mk != nil {
		d = mk.WrittenDuration(d)
	}
	v, _, ok := d.Written()
	if !ok {
		return 0
	}
	return v.Flags()
}

// beamLevels spells out the beams of one group, note by note, from how many
// flags each note would have alone.
func beamLevels(flags []int) [][]beamElem {
	out := make([][]beamElem, len(flags))
	most := 0
	for _, f := range flags {
		if f > most {
			most = f
		}
	}
	for level := 1; level <= most; level++ {
		for i := 0; i < len(flags); {
			if flags[i] < level {
				i++
				continue
			}
			j := i
			for j+1 < len(flags) && flags[j+1] >= level {
				j++
			}
			switch {
			case level == 1 || j > i:
				for k := i; k <= j; k++ {
					v := "continue"
					switch k {
					case i:
						v = "begin"
					case j:
						v = "end"
					}
					out[k] = append(out[k], beamElem{Number: level, Value: v})
				}
			default:
				// A note alone at this level: a stub, pointing into the
				// group. Back at the end of it and after a longer note,
				// forward at its start.
				v := "forward hook"
				if i == len(flags)-1 || (i > 0 && flags[i-1] < flags[i]) {
					v = "backward hook"
				}
				out[i] = append(out[i], beamElem{Number: level, Value: v})
			}
			i = j + 1
		}
	}
	return out
}

// buildGraces writes the little notes before a note: small, taking no time,
// slashed where they are crushed in, and beamed together where there are
// several short ones.
func buildGraces(g *model.GraceGroup, c *staffCtx) []xmlNote {
	out := make([]xmlNote, 0, len(g.Notes))
	flags := make([]int, len(g.Notes))
	for i, n := range g.Notes {
		note := buildNote(n, n.Dur, c, false)
		note.Duration = 0
		note.Grace = &graceElem{}
		if g.Slashed {
			note.Grace.Slash = "yes"
		}
		flags[i] = 0
		if v, _, ok := n.Dur.Written(); ok {
			flags[i] = v.Flags()
		}
		out = append(out, note)
	}
	// Beamed when there is more than one and all of them have a flag.
	if len(out) > 1 {
		all := true
		for _, f := range flags {
			if f == 0 {
				all = false
			}
		}
		if all {
			for i, b := range beamLevels(flags) {
				out[i].Beams = b
			}
		}
	}
	return out
}
