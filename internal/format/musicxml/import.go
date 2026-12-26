/*
 * import.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package musicxml

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/model"
)

// Import reads a MusicXML document, compressed or not.
// log collects what a file asked for that gscore could not give it exactly.
//
// A MusicXML file is a conversation between two programs that do not have the
// same ideas, and the gaps matter: a microtone silently rounded to the nearest
// semitone changes the music, and the person who wrote the file is the only
// one who can decide whether that is acceptable. So it is written down and
// handed back with the score rather than either discarded or treated as a
// reason to refuse the whole file.
type log struct {
	seen    map[string]bool
	skipped []string
}

func (l *log) say(format string, args ...any) {
	if l == nil {
		return
	}
	msg := fmt.Sprintf(format, args...)
	if l.seen == nil {
		l.seen = map[string]bool{}
	}
	if l.seen[msg] {
		return
	}
	l.seen[msg] = true
	l.skipped = append(l.skipped, msg)
}

func Import(r io.Reader) (*model.Score, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("musicxml: %w", err)
	}
	if isZip(data) {
		data, err = unwrapMXL(data)
		if err != nil {
			return nil, err
		}
	}

	var doc scorePartwise
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("musicxml: %w", err)
	}
	if len(doc.Parts) == 0 {
		return nil, errors.New("musicxml: no parts; score-timewise is not supported")
	}
	lg := &log{}
	s, err := convert(&doc, lg)
	if err != nil {
		return nil, err
	}
	if len(lg.skipped) > 0 {
		return s, &PartialError{Skipped: lg.skipped}
	}
	return s, nil
}

func isZip(b []byte) bool {
	return len(b) > 4 && b[0] == 'P' && b[1] == 'K' && (b[2] == 3 || b[2] == 5)
}

// unwrapMXL pulls the score out of a compressed .mxl container.
//
// The container names the real document in META-INF/container.xml; when that
// is missing or unreadable, the first .xml or .musicxml file that is not
// container metadata is used instead.
func unwrapMXL(data []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("musicxml: bad .mxl container: %w", err)
	}

	wanted := ""
	for _, f := range zr.File {
		if f.Name != "META-INF/container.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			break
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		var c struct {
			Rootfiles []struct {
				FullPath string `xml:"full-path,attr"`
			} `xml:"rootfiles>rootfile"`
		}
		if xml.Unmarshal(b, &c) == nil && len(c.Rootfiles) > 0 {
			wanted = c.Rootfiles[0].FullPath
		}
		break
	}

	for _, f := range zr.File {
		name := f.Name
		if wanted != "" && name != wanted {
			continue
		}
		if wanted == "" {
			if strings.HasPrefix(name, "META-INF/") {
				continue
			}
			lower := strings.ToLower(name)
			if !strings.HasSuffix(lower, ".xml") && !strings.HasSuffix(lower, ".musicxml") {
				continue
			}
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("musicxml: %w", err)
		}
		defer rc.Close()
		return io.ReadAll(rc)
	}
	return nil, errors.New("musicxml: no score found inside the .mxl container")
}

func convert(doc *scorePartwise, lg *log) (*model.Score, error) {
	// A file that states no speed is played at one all the same, but it is
	// not printed with one: the mark would be a number nobody wrote, set
	// above the first bar as though it were the composer's, and written
	// into every file saved from it. A speed the file does give replaces
	// this one; see the end of this function.
	s := &model.Score{
		Tempo: model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}, Hidden: true},
	}
	movement := readHeader(s, doc)

	names := map[string]string{}
	programs := map[string]model.Instrument{}
	// The drums each part declares, by the name its notes call them by.
	//
	// A drum kit is written as one part holding a list of instruments,
	// each with the General MIDI key it plays, and every note names the
	// one it is. That name is the only thing in the file that says what
	// is struck. Without it the reader kept where each note was drawn and
	// nothing else, so a drum part came back as notes on a staff and was
	// played as those notes — on a piano.
	kits := map[string]map[string]int{}
	for _, sp := range doc.PartList.ScoreParts {
		for _, mi := range sp.MidiInsts {
			// Counted from one in the file, like the program.
			key := mi.Unpitched - 1
			if key < model.PercussionLowKey || key > model.PercussionHighKey {
				continue
			}
			if kits[sp.ID] == nil {
				kits[sp.ID] = map[string]int{}
			}
			kits[sp.ID][mi.ID] = key
		}
	}
	abbrevs := map[string]string{}
	for _, sp := range doc.PartList.ScoreParts {
		names[sp.ID] = sp.Name
		abbrevs[sp.ID] = strings.TrimSpace(sp.Abbreviation)
		// The name first, where it names something.
		//
		// A file can say one thing in the name and another in the program,
		// and when it does the name is the truer of the two: it is what is
		// printed over the staff and what a musician reads. The Lieder corpus
		// writes program 69 on a part called "Voice" — a stand-in for playing
		// a song back, 69 being the oboe — so every song in it was sung by an
		// oboe. The name said "Voice" the whole time.
		//
		// Only where the name names something gscore recognises. A part
		// called "Right hand", or anything the guesser is not sure of, leaves
		// the program to answer as it always did.
		if inst, ok := model.InstrumentNamed(sp.Name); ok {
			programs[sp.ID] = inst
			continue
		}
		// The first that names a program: a part with several instruments
		// is a kit, whose program says nothing, or a player doubling, who
		// starts on the first.
		for _, mi := range sp.MidiInsts {
			if mi.Program > 0 {
				// Counted from one in the file, from zero in General MIDI.
				programs[sp.ID] = model.Instrument(mi.Program - 1)
				break
			}
		}
	}

	// Where the speed is set, by the bar it is set at.
	//
	// Kept by bar rather than applied as it is read, because a tempo
	// belongs to the piece and not to a staff: a score writes "a tempo"
	// over the top line only, and a part copied out of it writes the same
	// mark on its own line. Gathering them all and settling afterwards
	// means the first part to mention a bar speaks for everybody, and a
	// second saying the same thing changes nothing.
	tempoAt := map[int]model.Tempo{}
	// The rehearsal marks, by the bar they name. Collected as the parts
	// are read and written onto every staff once they are all in, because
	// the mark belongs to the bar and not to whichever part the file
	// happened to write it on — "from letter B" has to mean one bar to
	// everybody in the room.
	marks := map[int]string{}
	// The signs and jumps, by bar, for the same reason as the marks: a
	// D.C. sends everybody back, whichever staff the file wrote it on.
	signs := map[int]signAt{}
	jumps := map[int]*model.Jump{}
	// Where the file starts a new line, by bar. A line of music is a line
	// on every staff at once.
	breaks := map[int]bool{}
	// Which model parts each part of the file became, for the groups.
	staffRange := map[string][2]int{}
	partStaves := map[string]int{}
	for _, xp := range doc.Parts {
		// A part may be written on more than one staff — a piano is one
		// instrument played with two hands, and the file says so with
		// <staves>. gscore draws a staff per part, so each becomes a part
		// here and they are braced together again below.
		staves := 1
		for _, xm := range xp.Measures {
			for _, it := range xm.Content {
				if it.Attributes != nil && it.Attributes.Staves > staves {
					staves = it.Attributes.Staves
				}
			}
		}

		parts := make([]*model.Part, staves)
		for i := range parts {
			name := ""
			if i == 0 {
				// Named once. Printing "Piano" beside both staves of a
				// piano says there are two of them.
				name = names[xp.ID]
			}
			abbrev := ""
			if i == 0 {
				abbrev = abbrevs[xp.ID]
			}
			parts[i] = &model.Part{
				ID:           xp.ID,
				Name:         name,
				Abbreviation: abbrev,
				Instrument:   programs[xp.ID],
				Clef:         model.Treble,
				Key:          model.KeySignature{Fifths: 0, Mode: model.Major},
				Time:         model.TimeSignature{Beats: 4, BeatValue: 4, Symbol: model.TimeNumeric},
			}
		}

		// Divisions carry over from measure to measure until restated.
		divisions := 1
		// What the last bar was called, for noticing where the file's
		// own numbering stops simply counting on.
		counted := 0
		// What each staff is written in as the reading stands.
		//
		// A signature is not a property of a part: a piece changes key and
		// meter, a hand drops into the bass clef and comes back, and a
		// collection like this one is three movements in a single file,
		// each with a key and a meter of its own. All of that used to be
		// written onto the part, where each change overwrote the last —
		// so the whole piece was drawn in whatever the file happened to
		// say last. Altès's 10me Solo opens in E flat and 3/4 and came out
		// in C and cut time, which is where the third movement ends up.
		//
		// The part keeps what the piece starts in, because that is what
		// gets drawn at the head of every system. Everything after it is
		// a change, written on the bar it happens at.
		type signature struct {
			key  model.KeySignature
			time model.TimeSignature
			clef model.Clef
		}
		state := make([]signature, staves)
		// Which staves the file has given a transposition.
		transposed := make([]bool, staves)
		// How many lines each staff is ruled with, where the file has
		// said: a drum's place on one line is not its place on five.
		ruled := make([]int, staves)
		for i, p := range parts {
			// Seeded with what the part starts as, so that a file which
			// states nothing until its second bar is not read as changing
			// to the very thing it was already in.
			state[i] = signature{key: p.Key, time: p.Time, clef: p.Clef}
		}
		for _, xm := range xp.Measures {
			// What this bar changes, by staff, gathered before the bar is
			// built so it can be written onto it.
			type change struct {
				key   *model.KeySignature
				time  *model.TimeSignature
				clef  *model.Clef
				lines int
				// midClef is a clef written between the notes of the
				// bar, which the bar after this one starts in.
				midClef *model.Clef
			}
			chg := make([]change, staves)
			// Which staves have had a note so far: a clef that follows
			// one on its staff is a change partway through the bar, while
			// the second staff's own clef, written after the first
			// staff's notes and a backup, is still that staff's first.
			seenNote := make([]bool, staves+1)
			// The clef each staff is in as the bar is read through, for
			// the drums: where one is drawn means nothing without it.
			inForce := make([]model.Clef, staves)
			for i := range inForce {
				inForce[i] = state[i].clef
			}
			for _, it := range xm.Content {
				if it.Note != nil {
					if st := staffOf(it.Note.Staff); st <= staves {
						seenNote[st] = true
						it.Note.onDrumStaff = inForce[st-1].IsPercussion()
						it.Note.staffLines = ruled[st-1]
					}
					it.Note.drumKey = drumOf(it.Note, kits[xp.ID])
				}
				a := it.Attributes
				if a == nil {
					continue
				}
				if a.Divisions > 0 {
					divisions = a.Divisions
				}
				for i := range parts {
					staff := i + 1
					for ki := range a.Keys {
						// No number means every staff of the part, which
						// is what a part on one staff always writes.
						if n := a.Keys[ki].Number; n != 0 && n != staff {
							continue
						}
						k := model.KeySignature{
							Fifths: a.Keys[ki].Fifths,
							Mode:   modeValues[strings.ToLower(a.Keys[ki].Mode)],
						}
						chg[i].key = &k
					}
					for ti := range a.Times {
						if n := a.Times[ti].Number; n != 0 && n != staff {
							continue
						}
						if a.Times[ti].Type <= 0 {
							continue
						}
						t := convertTime(&a.Times[ti], lg)
						chg[i].time = &t
					}
					for ci := range a.Clefs {
						if staffOf(a.Clefs[ci].Number) != staff {
							continue
						}
						c := convertClef(&a.Clefs[ci], lg)
						inForce[i] = c
						if seenNote[staff] {
							// Written after notes, the clef changes
							// partway through the bar: it goes on the
							// note it precedes (see convertMeasure),
							// and only the bar after starts in it.
							chg[i].midClef = &c
							continue
						}
						chg[i].clef = &c
					}
					// How the staff is ruled, which is a property of the
					// staff rather than of the bar: a drum with no pitch
					// is written on one line, and a file that says so is
					// not describing a five-line staff with something
					// odd about it.
					for di := range a.Details {
						if staffOf(a.Details[di].Number) != staff {
							continue
						}
						if n := a.Details[di].Lines; n != nil && *n > 0 && *n < 5 {
							chg[i].lines = *n
						}
						if n := a.Details[di].Lines; n != nil && *n > 0 {
							ruled[i] = *n
						}
					}
					// What the staff sounds as. The notes of a transposing
					// part are in the file as its player reads them, and
					// this is the only thing that says they are not what
					// is heard: left unread, an alto saxophone's part was
					// played a major sixth too high, in tune with nothing
					// around it.
					for ti := range a.Transposes {
						if n := a.Transposes[ti].Number; n != 0 && n != staff {
							continue
						}
						t := convertTranspose(&a.Transposes[ti], lg)
						switch {
						case !transposed[i]:
							parts[i].Transpose = t
							transposed[i] = true
						case t != parts[i].Transpose:
							// A player putting down the clarinet in B flat
							// and picking up the one in A. gscore gives a
							// staff one transposition, so the bars after
							// the change are read in the first.
							lg.say("a staff that changes transposition "+
								"partway through (in bar %d) keeps the one "+
								"it starts in; the bars after the change "+
								"sound in the wrong key", len(parts[i].Measures)+1)
						}
					}
				}
			}

			// Which side of the bar each barline is written on.
			//
			// It used to take whichever came last and make it this bar's
			// right-hand one, with the location ignored. A repeat that opens
			// a passage is written on the left of the bar it opens, so it
			// landed on the right of that bar instead — one bar late, and
			// the music turned back to the wrong place. A bar carrying one
			// of each lost whichever came first.
			var barline, opening *barline
			noteSeen := false
			for _, it := range xm.Content {
				if it.Note != nil {
					noteSeen = true
				}
				if it.Print != nil && strings.EqualFold(it.Print.NewSystem, "yes") {
					breaks[len(parts[0].Measures)] = true
				}
				// A sign or a jump: Fine, the segno, D.C. al Fine. Written
				// after the music of the bar, it stands at the bar's end.
				if it.Direction != nil {
					if sign, jump, ok := jumpOf(it.Direction); ok {
						at := len(parts[0].Measures)
						if sign != model.NoSign {
							if _, taken := signs[at]; !taken {
								signs[at] = signAt{sign: sign, atEnd: noteSeen}
							}
						}
						if jump != nil && jumps[at] == nil {
							jumps[at] = jump
						}
					}
				}
				if it.Barline != nil {
					// No location means the right-hand one: that is the
					// default in the specification, and most writers leave
					// it out.
					if strings.EqualFold(it.Barline.Location, "left") {
						opening = it.Barline
					} else {
						barline = it.Barline
					}
				}
				// A speed, written where it changes.
				//
				// A piece is not one tempo. This file is three movements
				// — Allegro Moderato, Andantino, Allegro — and reading
				// only the first meant the whole of it played at the
				// first speed found, which was not even the opening one:
				// the opening said "Allegro Moderato" with the number in
				// <sound> and no metronome mark, so the reader walked
				// past it and took a metronome mark from bar 24.
				if it.Direction != nil {
					if t, ok := convertTempo(*it.Direction); ok {
						at := len(parts[0].Measures)
						if _, taken := tempoAt[at]; !taken {
							tempoAt[at] = t
						}
					}
				}
				// A rehearsal mark names the bar for everybody in the
				// room, so it is kept against the bar and not against
				// the part it happened to be written on. Files write it
				// once, nearly always on the top staff; gscore puts it
				// on every staff of that bar once all the parts are in.
				if it.Direction != nil && it.Direction.rehearsal() != "" {
					text := it.Direction.rehearsal()
					switch at := len(parts[0].Measures); {
					case marks[at] == "":
						marks[at] = text
					case marks[at] != text:
						// A bar carrying two of them — "12" and "bis"
						// over the same bar is in the specification's
						// own test suite. gscore names a bar once,
						// because a conductor calling it calls it one
						// thing, so the second is left out and said so.
						lg.say("bar %d carries more than one rehearsal "+
							"mark; %q was kept and %q left out",
							at+1, marks[at], text)
					}
				}
			}

			// What opens this bar closes the one before it: in a score the
			// two are one mark, written between them.
			//
			// A repeat opening the very first bar has no bar before it to be
			// written on, and is the bar's own: see model.Measure.OpenRepeat.
			openFirst := false
			if open := convertBarline(opening); open != model.BarSingle {
				for _, p := range parts {
					if len(p.Measures) == 0 {
						openFirst = open == model.BarRepeatStart || open == model.BarRepeatBoth
						continue
					}
					prev := p.Measures[len(p.Measures)-1]
					prev.RightBarline = joinBarlines(prev.RightBarline, open)
				}
			}

			ms := convertMeasure(xm, divisions, staves, lg)
			// What the file calls this bar, where that is not simply the
			// one after the last. See numberedFrom.
			from := numberedFrom(xm, len(parts[0].Measures), &counted)
			for i, p := range parts {
				ms[i].RightBarline = convertBarline(barline)
				ms[i].OpenRepeat = openFirst
				ms[i].Ending = endingOf(opening, barline)
				if from != nil {
					n := *from
					ms[i].NumberFrom = &n
				}
				// The signature this bar is in, and whether it is news.
				//
				// A file restates the key and meter at the head of every
				// system, and at the start of a movement whether or not
				// anything changed. Written down as a change each time,
				// that would draw a signature in the middle of the music
				// saying what it already said — so only a difference
				// from what is in force counts.
				st := &state[i]
				first := len(p.Measures) == 0
				if k := chg[i].key; k != nil {
					switch {
					case first:
						p.Key = *k
					case *k != st.key:
						c := *k
						ms[i].Key = &c
					}
					st.key = *k
				}
				if tm := chg[i].time; tm != nil {
					switch {
					case first:
						p.Time = *tm
					case *tm != st.time:
						c := *tm
						ms[i].Time = &c
					}
					st.time = *tm
				}
				if c := chg[i].clef; c != nil {
					switch {
					case first:
						p.Clef = *c
					case *c != st.clef:
						v := *c
						ms[i].Clef = &v
					}
					st.clef = *c
				}
				if c := chg[i].midClef; c != nil {
					st.clef = *c
				}
				// How many lines the staff is ruled with belongs to the
				// staff and not to a bar of it, so the first one that
				// says settles it.
				if n := chg[i].lines; n > 0 && p.StaffLines == 0 {
					p.StaffLines = n
				}
				p.Measures = append(p.Measures, ms[i])
			}
		}

		for _, p := range parts {
			writeAnOctaveUp(p, lg)
		}

		staffRange[xp.ID] = [2]int{len(s.Parts), len(s.Parts) + staves - 1}
		partStaves[xp.ID] = staves
		if staves > 1 {
			// The brace, and barlines running down through the gap: what
			// makes two staves read as one instrument rather than two.
			s.Groups = append(s.Groups, model.StaffGroup{
				First:    len(s.Parts),
				Last:     len(s.Parts) + staves - 1,
				Symbol:   model.GroupBrace,
				Barlines: true,
				Name:     names[xp.ID],
			})
		}
		s.Parts = append(s.Parts, parts...)
	}

	// The groups the part list joins the parts in: the bracket over the
	// woodwind, the brace of a pair of horns.
	readGroups(s, doc, staffRange, partStaves, lg)

	// What the movement is called, over its first bar, where the file
	// gives a movement a name of its own.
	if movement != "" && len(s.Parts) > 0 && len(s.Parts[0].Measures) > 0 {
		s.Parts[0].Measures[0].SectionTitle = movement
	}

	// The signs, the jumps and the line breaks, onto every staff.
	for _, p := range s.Parts {
		for at, sg := range signs {
			if at < len(p.Measures) {
				p.Measures[at].Sign = sg.sign
				p.Measures[at].SignAtEnd = sg.atEnd
			}
		}
		for at, j := range jumps {
			if at < len(p.Measures) {
				c := *j
				p.Measures[at].Jump = &c
			}
		}
		for at := range breaks {
			if at > 0 && at < len(p.Measures) {
				p.Measures[at].SystemBreak = true
			}
		}
	}

	// And now the marks, onto every staff of the bars they name.
	for at, text := range marks {
		for _, p := range s.Parts {
			if at < len(p.Measures) {
				p.Measures[at].Marker = text
			}
		}
	}

	// And the speeds, in bar order, because each one only counts as a
	// change against the one before it. The piece's own tempo is whatever
	// stands at the first bar; a mark later on is written onto its bar.
	bars := make([]int, 0, len(tempoAt))
	for at := range tempoAt {
		bars = append(bars, at)
	}
	sort.Ints(bars)
	inForce := s.Tempo
	for i, at := range bars {
		t := tempoAt[at]
		// One beat equalling another names no number of its own: it is
		// the speed in force, counted in the new beat. See convertTempo.
		if t.BPM <= 0 && !t.From.IsZero() && inForce.BPM > 0 {
			t.BPM = int(float64(inForce.BPM)*inForce.Unit.Float()/t.From.Float() + 0.5)
		}
		if i == 0 && at == 0 {
			s.Tempo = t
			inForce = t
			continue
		}
		if t == inForce {
			continue
		}
		inForce = t
		for _, p := range s.Parts {
			if at < len(p.Measures) {
				c := t
				p.Measures[at].Tempo = &c
			}
		}
	}
	return s, nil
}

// numberedFrom is the number the file gives a bar, where gscore would not
// arrive at it by counting.
//
// The engraver works bar numbers out for itself, and has to: most formats
// do not carry them, and the rule — bar one is the first full bar, so an
// upbeat is not counted — is what every edition does. MusicXML is the
// exception. It says what each bar is called, and says separately, with
// implicit="yes", when a bar is not to be counted. A file whose first bar
// is short but not implicit means a short first bar that is still bar
// one, and the engraver guessing an upbeat there numbered the whole piece
// one low: the Nocturne's bar 11 came out as 10, all the way to the end.
//
// So the file wins wherever it has an opinion. Only where it disagrees
// with plain counting is anything written down, which keeps the ordinary
// file — numbered 1, 2, 3 — free of a restart on every bar.
//
// A number that is not a number is left alone: "12a" is what a publisher
// writes for the second half of a split bar, and there is nothing useful
// to be done with it here.
func numberedFrom(xm xmlMeasure, at int, counted *int) *int {
	if xm.Implicit {
		// The file says this bar is not counted. That is the engraver's
		// own rule for an upbeat, so there is nothing to override.
		return nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(xm.Number))
	if err != nil {
		return nil
	}
	was := *counted
	*counted = n
	// Counting on from the last bar, which is what the engraver does
	// anyway once it has been told where to start.
	if at > 0 && n == was+1 {
		return nil
	}
	return &n
}

// countBeats reads what stands above the line in a time signature.
//
// Usually a number. Sometimes a sum — "3+2" is a bar of five, counted three
// and two, and writing it that way is the whole point of a composite meter.
// gscore has one number there, so the sum is added up; the grouping is lost
// but the bar is the right length, which is the part the music depends on.
func countBeats(s string, lg *log) int {
	s = strings.TrimSpace(s)
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	total, any := 0, false
	for _, part := range strings.Split(s, "+") {
		if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
			total += n
			any = true
		}
	}
	if !any {
		lg.say("a time signature of %q could not be read; four beats assumed", s)
		return 4
	}
	return total
}

func convertTime(t *time, lg *log) model.TimeSignature {
	out := model.TimeSignature{Beats: countBeats(t.Beats, lg), BeatValue: t.Type}
	// A composite meter keeps its sum: the groups are where the beats are.
	if strings.Contains(t.Beats, "+") {
		var parts []string
		for _, f := range strings.Split(t.Beats, "+") {
			parts = append(parts, strings.TrimSpace(f))
		}
		out.Groups = strings.Join(parts, "+")
		if out.GroupSizes() == nil {
			out.Groups = ""
		}
	}
	switch strings.ToLower(t.Symbol) {
	case "common":
		out.Symbol = model.TimeCommon
	case "cut":
		out.Symbol = model.TimeCut
	default:
		out.Symbol = model.TimeNumeric
	}
	// A meter the file says is not printed is in force all the same: the
	// bars are counted in it and nothing is drawn.
	if strings.EqualFold(t.PrintObject, "no") {
		out.Symbol = model.TimeHidden
	}
	return out
}

// convertClef is the clef the file names: a sign on a line, with the octave
// written over or under it.
//
// A G clef on any line but the first two, an F below the third and the
// like are signs nobody writes; they are read on the line the file says
// all the same, which is where its notes sit. What gscore cannot draw is a
// clef moved more than two octaves, read as moved two, and a tab or jianpu
// clef, read as the treble — both said out loud, since a clef read as its
// neighbour puts every note a line or two from where it was written.
func convertClef(c *clef, lg *log) model.Clef {
	sign := strings.ToUpper(strings.TrimSpace(c.Sign))
	var s model.ClefSign
	line := c.Line
	switch sign {
	case "G":
		s = model.SignG
		if line == 0 {
			line = 2
		}
	case "F":
		s = model.SignF
		if line == 0 {
			line = 4
		}
	case "C":
		s = model.SignC
		if line == 0 {
			line = 3
		}
	case "PERCUSSION":
		return model.Percussion
	case "NONE":
		return model.NoClef
	case "TAB", "JIANPU", "":
		lg.say("a %q clef is not one gscore draws; it was read as the "+
			"treble clef", c.Sign)
		return model.Treble
	default:
		lg.say("a %q clef is not one gscore knows; it was read as the "+
			"treble clef", c.Sign)
		return model.Treble
	}
	if line < 1 || line > 5 {
		lg.say("a %s clef on line %d is not on the staff; it was read on "+
			"the nearest line", sign, line)
	}
	if c.OctaveChange < -2 || c.OctaveChange > 2 {
		lg.say("a %s clef moved %d octaves is not one gscore draws; it "+
			"was read as moved two", sign, c.OctaveChange)
	}
	return model.NewClef(s, line, c.OctaveChange)
}

// writeAnOctaveUp moves a staff written in a clef with an 8 under it, the
// treble or the bass, up to where it is written.
//
// The file keeps what sounds; gscore keeps what is written, and under this
// clef the two are an octave apart. The men of "La Mer" sing their first
// note on the D below middle C and read it as the D above — which is the
// whole purpose of the sign. Left at sounding pitch the line was drawn an
// octave low, hanging off the bottom of the staff on ledger lines and down
// through the words. See model.Part.WriteForClef.
func writeAnOctaveUp(p *model.Part, lg *log) {
	p.WriteForClef()
}

// convertTempo is the speed a direction sets, if it sets one.
//
// Two ways of saying it, and a file may use either. A metronome mark is
// the printed one — a note, an equals sign and a number — and is what a
// reader sees. <sound tempo="…"> is the played one, in quarter notes per
// minute, and carries no instruction for the page.
//
// Taking only the metronome mark was wrong twice over: a word with a
// <sound> behind it — "Allegro Moderato", 114 to the quarter, which is
// how MuseScore writes every tempo it is not asked to print — set no
// speed at all, and the word itself was thrown away with it.
func convertTempo(d direction) (model.Tempo, bool) {
	text := d.words()
	if m := d.metronome(); m != nil {
		units := m.units()
		parens := m.Parentheses == "yes"
		if bpm := m.bpm(); bpm > 0 && len(units) > 0 {
			t := model.Tempo{BPM: bpm, Unit: units[0], Text: text, Parens: parens}
			// A mark the file says not to print: the word over the bar
			// is still drawn if there is one, and the number is not.
			if strings.EqualFold(m.PrintObject, "no") {
				t.Silent = text != ""
				t.Hidden = text == ""
			}
			return t, true
		}
		// One beat equalling another, with no number: "♩ = ♩." where the
		// meter changes. The number is the speed in force before, counted
		// in the new beat, and the caller works it out once it knows what
		// that speed was; a nought here says so. See model.Tempo.From.
		if len(units) >= 2 {
			return model.Tempo{From: units[0], Unit: units[1], Text: text, Parens: parens}, true
		}
	}
	// No mark to print, but a speed to play at. Quarter notes per minute
	// is what the attribute means, whatever the meter is.
	if d.Sound != nil && d.Sound.Tempo > 0 {
		return model.Tempo{
			BPM:  int(d.Sound.Tempo + 0.5),
			Unit: model.Duration{Num: 1, Den: 4},
			Text: text,
			// Nothing was written on the page beyond the word, so
			// nothing but the word is drawn.
			Silent: true,
		}, true
	}
	return model.Tempo{}, false
}

// joinBarlines is the one mark written between two bars, from what closes the
// first and what opens the second.
//
// A repeat closing where another opens is one sign — dots, a heavy line,
// dots — and the model holds it as one style on the bar it stands after. Two
// separate marks is what MusicXML writes and not what a score shows.
func joinBarlines(closing, opening model.BarlineStyle) model.BarlineStyle {
	if opening != model.BarRepeatStart {
		return closing
	}
	switch closing {
	case model.BarRepeatEnd, model.BarRepeatBoth:
		return model.BarRepeatBoth
	case model.BarSingle, model.BarNone:
		return model.BarRepeatStart
	}
	// A repeat opening straight after a double or a final bar is not
	// something one mark can say, and the bar that is already written is the
	// more important of the two. Rare enough to leave alone rather than
	// guess at.
	return closing
}

// endingOf is the volta bracket a bar is under, from the ending written on
// either of its barlines: it opens on the left-hand one and closes on the
// right-hand one, and a bracket one bar long is on both.
func endingOf(opening, closing *barline) *model.Ending {
	var out *model.Ending
	take := func(b *barline) {
		if b == nil || b.Ending == nil {
			return
		}
		if out == nil {
			out = &model.Ending{}
		}
		if len(out.Numbers) == 0 {
			out.Numbers = endingNumbers(b.Ending.Number)
		}
		switch strings.ToLower(b.Ending.Type) {
		case "start":
			out.Start = true
		case "stop":
			out.Stop = true
		case "discontinue":
			out.Stop = true
			out.Open = true
		}
	}
	take(opening)
	take(closing)
	return out
}

// endingNumbers reads the times through a bracket covers: "1", "1, 2" and
// "1,2" all mean what they say.
func endingNumbers(s string) []int {
	var out []int
	for _, f := range strings.FieldsFunc(s, func(r rune) bool {
		return r < '0' || r > '9'
	}) {
		if n, err := strconv.Atoi(f); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func convertBarline(b *barline) model.BarlineStyle {
	if b == nil {
		return model.BarSingle
	}
	if b.Repeat != nil {
		if strings.EqualFold(b.Repeat.Direction, "forward") {
			return model.BarRepeatStart
		}
		return model.BarRepeatEnd
	}
	switch b.BarStyle {
	case "light-light":
		return model.BarDouble
	case "light-heavy":
		return model.BarFinal
	case "heavy-light":
		return model.BarHeavyLight
	case "none":
		return model.BarNone
	}
	return model.BarSingle
}

// convertNotes turns one measure's notes into elements, gathering the runs
// marked <chord/> back into chords.
func convertNotes(notes []xmlNote, divisions int, v *model.Voice, lg *log) {
	var pending *model.Chord

	flush := func() {
		if pending != nil {
			settleCross(pending)
			v.Elements = append(v.Elements, pending)
			pending = nil
		}
	}

	// Grace notes waiting for the note they lean on. They take no time out
	// of the bar — that is what makes them grace notes — so they cannot go
	// into the voice on their own account and have to be carried until the
	// note they belong to turns up.
	var grace *model.GraceGroup
	takeGrace := func(m *model.Marks) {
		if grace != nil {
			m.Grace = grace
			grace = nil
		}
	}

	// The tuplets met, in order, so that where a group begins and ends can
	// be settled once the whole voice has been read.
	//
	// A file may say so itself, with <tuplet type="start"> on the first
	// note and "stop" on the last. It may also say nothing at all and give
	// only the arithmetic on each note, which is legal and common — so the
	// ends are inferred from a run of notes sharing the same ratio where
	// the file has not marked them. Without that a group of eleven comes
	// out as eleven groups of one, each with its own 11 over it.
	type tupletRun struct {
		marks    *model.Marks
		actual   int
		normal   int
		start    bool
		stop     bool
		explicit bool
		// outer is the groups this one is inside, where it is inside any:
		// the triplet round a quintuplet.
		outer *model.Tuplet
		// bracketed says the note is inside a bracket the file numbered,
		// and starts and stops which of them open and close on it, the
		// outermost being nought. A voice with one group inside another
		// is read by these: there the ratio changes in the middle of the
		// outer group, and the run of one ratio is not a group.
		bracketed     bool
		starts, stops []int
	}
	var runs []tupletRun
	// The groups open as the voice is read, outermost first, by the
	// number the file gives each. A group inside another is only told
	// apart by these: the notes of a quintuplet inside a triplet carry
	// fifteen in the time of eight, which is the two ratios multiplied,
	// and the brackets say which two.
	type openGroup struct {
		number         int
		actual, normal int
	}
	var open []openGroup
	nested := func(xn *xmlNote, tm *timeModElem, r *tupletRun) {
		if xn.Notations != nil {
			for _, t := range startsInOrder(xn.Notations.Tuplets) {
				if !strings.EqualFold(t.Type, "start") {
					continue
				}
				num := t.Number
				if num <= 0 {
					num = 1
				}
				g := openGroup{number: num}
				r.starts = append(r.starts, len(open))
				if t.Actual != nil && t.Normal != nil && t.Actual.Number > 0 && t.Normal.Number > 0 {
					g.actual, g.normal = t.Actual.Number, t.Normal.Number
				} else {
					// The group's own ratio is what is left of the note's
					// once the groups round it are taken out.
					a, n := tm.Actual, tm.Normal
					for _, o := range open {
						a, n = a*o.normal, n*o.actual
					}
					if k := gcd(a, n); k > 0 {
						a, n = a/k, n/k
					}
					g.actual, g.normal = a, n
				}
				open = append(open, g)
			}
		}
		r.bracketed = len(open) > 0
		if len(open) >= 2 {
			// Only where the groups multiply out to what the note says:
			// a file that disagrees with itself is read as it was, one
			// group with the note's own ratio. (See mendNestedRatios for
			// the file that disagrees with itself only there.)
			a, n := 1, 1
			for _, o := range open {
				a, n = a*o.actual, n*o.normal
			}
			if a*tm.Normal == n*tm.Actual {
				inner := open[len(open)-1]
				r.actual, r.normal = inner.actual, inner.normal
				var outer *model.Tuplet
				for _, o := range open[:len(open)-1] {
					outer = &model.Tuplet{Actual: o.actual, Normal: o.normal, Outer: outer}
				}
				r.outer = outer
			}
		}
		if xn.Notations != nil {
			for _, t := range xn.Notations.Tuplets {
				if !strings.EqualFold(t.Type, "stop") {
					continue
				}
				num := t.Number
				if num <= 0 {
					num = 1
				}
				for i := len(open) - 1; i >= 0; i-- {
					if open[i].number == num && !slices.Contains(r.stops, i) {
						r.stops = append(r.stops, i)
						break
					}
				}
			}
			// Closed together once each has been found where it stood: an
			// outer bracket closed first would move the inner one down a
			// level before it was looked for.
			kept := open[:0]
			for i, g := range open {
				if !slices.Contains(r.stops, i) {
					kept = append(kept, g)
				}
			}
			open = kept
		}
	}
	takeTuplet := func(m *model.Marks, xn *xmlNote) {
		tm := xn.TimeMod
		if tm == nil || tm.Actual <= 0 || tm.Normal <= 0 || tm.Actual == tm.Normal {
			return
		}
		r := tupletRun{marks: m, actual: tm.Actual, normal: tm.Normal}
		nested(xn, tm, &r)
		if xn.Notations != nil {
			// A tremolo's arithmetic is not a tuplet.
			//
			// Two half notes shaken against each other are written as two
			// half notes in the time of one, because that is how long the
			// shake lasts — and what a reader sees is the strokes, not a
			// 2. The file says so by leaving the <tuplet> element out, or
			// by marking it unprinted; where it leaves it out the ratio
			// would otherwise be inferred and a figure drawn over music
			// that has none.
			if o := xn.Notations.Ornaments; o != nil && len(o.Tremolo) > 0 {
				m.Tuplet = &model.Tuplet{Hidden: true}
				r.explicit, r.start, r.stop = true, true, true
			}
			for _, t := range xn.Notations.Tuplets {
				r.explicit = true
				switch strings.ToLower(t.Type) {
				case "start":
					r.start = true
					// Written down for the arithmetic and not to be read:
					// a measured tremolo is six sixteenths in the time of
					// four, and the strokes through the stem are how that
					// is written, not a 6.
					if strings.EqualFold(t.PrintObject, "no") ||
						strings.EqualFold(t.ShowNumber, "none") {
						m.Tuplet = &model.Tuplet{Hidden: true}
					}
				case "stop":
					r.stop = true
				}
			}
		}
		runs = append(runs, r)
	}
	// moveTuplet follows a run from one set of marks to another, for when
	// what carries them changes after the run was filed.
	moveTuplet := func(from, to *model.Marks) {
		for i := range runs {
			if runs[i].marks == from {
				runs[i].marks = to
			}
		}
	}

	mendNestedRatios(notes, divisions, lg)
	for i := range notes {
		xn := &notes[i]
		dur := model.Duration{Num: xn.Duration, Den: 4 * divisions}.Reduced()
		dur = tupletDuration(xn, dur)

		if xn.Grace != nil {
			if xn.Pitch == nil && xn.Unpitched == nil {
				continue // a grace rest is not a thing anybody writes
			}
			if grace == nil {
				grace = &model.GraceGroup{}
			}
			if strings.EqualFold(xn.Grace.Slash, "yes") {
				grace.Slashed = true
			}
			g := convertNote(xn, writtenValue(xn.Type), lg)
			grace.Notes = append(grace.Notes, g)
			continue
		}

		if xn.Duration == 0 {
			// No duration and not marked as a grace note. There is nothing
			// to be done with it: giving it time it does not claim would
			// push the rest of the bar along.
			lg.say("a note with no duration was left out")
			continue
		}

		if xn.Rest != nil {
			flush()
			r := &model.Rest{Dur: dur}
			takeGrace(&r.Marks)
			takeTuplet(&r.Marks, xn)
			// A rest is marked too: the fermata over the pause at the
			// end, the breath before the next phrase, a syllable held
			// across it.
			applyNotations(&r.Marks, xn)
			// A rest the file says not to print is space and not
			// silence: the other voice's music is there.
			if strings.EqualFold(xn.PrintObject, "no") {
				r.Hidden = true
			}
			v.Elements = append(v.Elements, r)
			continue
		}
		if xn.Pitch == nil && xn.Unpitched == nil {
			lg.say("a note with neither a pitch nor a drum was left out")
			continue
		}

		n := convertNote(xn, dur, lg)
		takeGrace(&n.Marks)
		// Only the note that starts a chord: the rest of its notes sound
		// with it and are not a group of their own.
		if xn.Chord == nil {
			takeTuplet(&n.Marks, xn)
		}

		if xn.Chord != nil {
			// This note sounds with the one before it.
			if pending != nil {
				pending.Notes = append(pending.Notes, n)
				joinChordMarks(&pending.Marks, &n.Marks)
				continue
			}
			if k := len(v.Elements); k > 0 {
				if prev, ok := v.Elements[k-1].(*model.Note); ok {
					v.Elements = v.Elements[:k-1]
					pending = &model.Chord{
						Notes: []*model.Note{prev, n},
						Dur:   prev.Dur,
						Marks: prev.Marks,
					}
					// The chord takes the first note's marks by value,
					// and the tuplets are not settled until the whole
					// voice has been read — so a run still pointing at
					// that note writes its figure onto something no
					// longer in the music. Every triplet of chords in
					// the piano part of Altès's 10me Solo lost its 3
					// this way: the notes were the right length and
					// nothing was written over them.
					moveTuplet(&prev.Marks, &pending.Marks)
					// A tie read from the file belongs to the one notehead
					// it was written on, which keeps it in its own marks.
					// On the chord it would mean every notehead is tied: a
					// chord whose first note alone was held over the bar
					// came back with all its notes tied, one of them to a
					// different pitch, and the tied note tied twice.
					pending.Marks.TieStart, pending.Marks.TieStop = false, false
					joinChordMarks(&pending.Marks, &n.Marks)
					continue
				}
			}
			// Nothing to attach to; treat it as its own note.
		}

		flush()
		v.Elements = append(v.Elements, n)
	}
	flush()
	if grace != nil {
		// Grace notes at the very end of a bar, or after the note they lean
		// on, which MusicXML allows and gscore has nowhere to put: a grace
		// group hangs off the note in front of it, and there is no note in
		// front of it here.
		lg.say("%d grace note(s) at the end of a bar were left out",
			len(grace.Notes))
	}

	// And now the tuplets, which could not be settled until the whole
	// voice was read: a group's end is only known once something that is
	// not part of it turns up.
	nestedVoice := false
	for _, r := range runs {
		if r.outer != nil {
			nestedVoice = true
		}
	}
	for i := range runs {
		r := &runs[i]
		start, stop := r.start, r.stop
		if nestedVoice && r.bracketed {
			// Each level opens and closes where its own bracket does.
			level := r.outer.Depth()
			start, stop = slices.Contains(r.starts, level), slices.Contains(r.stops, level)
			for o := r.outer; o != nil; o = o.Outer {
				level--
				o.Start, o.Stop = slices.Contains(r.starts, level), slices.Contains(r.stops, level)
			}
		} else if !r.explicit {
			// The file gave the arithmetic and not the brackets, so the
			// group is the run of notes sharing the ratio: this one
			// begins it if what came before was something else, and ends
			// it if what comes after is.
			start = i == 0 || runs[i-1].actual != r.actual ||
				runs[i-1].normal != r.normal || !touching(runs[i-1].marks, r.marks, v)
			stop = i == len(runs)-1 || runs[i+1].actual != r.actual ||
				runs[i+1].normal != r.normal || !touching(r.marks, runs[i+1].marks, v)
		}
		hidden := r.marks.Tuplet != nil && r.marks.Tuplet.Hidden
		r.marks.Tuplet = &model.Tuplet{
			Actual: r.actual, Normal: r.normal,
			Start: start, Stop: stop, Hidden: hidden,
			Outer: r.outer,
		}
	}
}

// joinChordMarks carries up to a chord the marks written on one of its
// noteheads that belong to the whole chord.
//
// A chord is one event written as several <note> elements, and the file is
// free to put a mark on any of them. The spread of an arpeggio is written
// on each notehead in turn; the syllable under a chord is written once, on
// whichever note the editor was on; a fermata, a trill, a tremolo, the
// word sung — all of them land wherever they land. gscore keeps a chord's
// marks on the chord and reads only those, so everything written on the
// second notehead onward was read and then dropped: four arpeggios in
// fifteen, four syllables in twelve, two tremolos in five.
//
// Not everything moves. A tie belongs to the notehead it is written on —
// holding the top note while the others move is ordinary writing — and the
// engraver reads a chord's ties from the noteheads as well as the chord,
// so they are left where they are.
func joinChordMarks(dst, src *model.Marks) {
	if dst.Arpeggio == nil {
		dst.Arpeggio = src.Arpeggio
	}
	if dst.Tremolo == nil {
		dst.Tremolo = src.Tremolo
	}
	if dst.Trill == nil {
		dst.Trill = src.Trill
	}
	if dst.Glissando == nil {
		dst.Glissando = src.Glissando
	}
	if dst.Chord == nil {
		dst.Chord = src.Chord
	}
	if dst.Break == model.NoBreath {
		dst.Break = src.Break
	}
	if dst.Dynamic == model.DynamicNone {
		dst.Dynamic = src.Dynamic
	}
	// A slur drawn from inside a chord is a slur from the chord: there is
	// one curve, however many noteheads it was written against.
	dst.SlurStart = model.MoreSlurs(dst.SlurStart, src.SlurStart)
	dst.SlurStop = model.MoreSlurs(dst.SlurStop, src.SlurStop)
	dst.Lyrics = append(dst.Lyrics, src.Lyrics...)
	dst.Fingering = append(dst.Fingering, src.Fingering...)
	dst.Texts = append(dst.Texts, src.Texts...)
	for _, a := range src.Articulations {
		dst.AddArticulation(a)
	}
}

// touching says whether two tupleted elements are next to each other in
// the voice.
//
// Two groups of three in a row, with the same ratio and no bracket in the
// file to tell them apart, are one group of six to anything that only
// looks at the numbers. What separates them is a note between them that
// is not in a tuplet at all — so this asks the voice, which is the only
// thing that knows the order.
func touching(a, b *model.Marks, v *model.Voice) bool {
	at := -1
	for i, el := range v.Elements {
		m := marksOfElement(el)
		if m == a {
			at = i
		} else if m == b {
			return at == i-1
		}
	}
	return false
}

// marksOfElement is the marks an element carries, where it carries any.
func marksOfElement(el model.Element) *model.Marks {
	switch e := el.(type) {
	case *model.Note:
		return &e.Marks
	case *model.Chord:
		return &e.Marks
	case *model.Rest:
		return &e.Marks
	}
	return nil
}

// convertMeasure walks a measure in document order, so that each dynamic
// lands on the note that follows it rather than all of them on the first.
// where is one place in a bar: which staff, which voice, and when.
type where struct {
	staff int
	voice string
}

// timed is one note with the moment it starts at.
type timed struct {
	at model.Duration
	n  xmlNote
	// seq is the note's place in the bar as written, which is the order
	// a voice put together from two staves is read back in.
	seq int
}

/*
 * How a bar is actually written.
 *
 * MusicXML does not write a bar voice by voice or staff by staff. It writes
 * a stream of notes with a cursor, and <backup> winds the cursor back so
 * that something else can be written over what is already there. Whether
 * that something else is another voice of the same staff or the other hand
 * of a piano is not said by the backup at all — it is said by the <staff>
 * and <voice> on the notes that follow.
 *
 * So the cursor is what is followed here, and every note is filed under the
 * staff and voice it claims, at the moment the cursor had reached. The
 * staves become parts, the voices become voices, and a gap in either is a
 * rest that is not printed — the other line is already holding that beat.
 */

// convertMeasure splits one written measure into one gscore measure per
// staff, each with its own voices.
func convertMeasure(xm xmlMeasure, divisions, staves int, lg *log) []*model.Measure {
	zero := model.Duration{Num: 0, Den: 1}
	cursor := zero
	last := zero // where the note before this one began, for <chord/>

	notes := map[where][]timed{}
	var order []where
	seq := 0
	file := func(w where, t timed) {
		if _, seen := notes[w]; !seen {
			order = append(order, w)
		}
		t.seq = seq
		seq++
		notes[w] = append(notes[w], t)
	}

	// What has been written on each staff and is waiting for something to
	// be written against.
	//
	// A direction stands before the music it applies to: the dynamic, the
	// hairpin's open end, the "cresc.", the pedal going down. It belongs
	// to the next thing on that staff, which has not been made yet — the
	// voices are built afterwards — so each one is kept with the staff and
	// the moment it was written at, and applied once there is something
	// there to apply it to.
	var standing []marking
	queue := func(staff int, at model.Duration, f func(*model.Marks)) {
		standing = append(standing, marking{staff: staffOf(staff), at: at, apply: f})
	}
	// Grace notes waiting for the note they lean on.
	var graces []xmlNote
	// The chord symbol last written, waiting for its note.
	var harmony *model.ChordSymbol

	seenNote := map[int]bool{}
	for _, it := range xm.Content {
		switch {
		case it.Attributes != nil:
			// A clef written between the notes of a bar changes the clef
			// from the next note on: a mark on that note rather than a
			// property of the bar. One written before any note is the
			// bar's own, and was read with the bar's other changes.
			for ci := range it.Attributes.Clefs {
				if !seenNote[staffOf(it.Attributes.Clefs[ci].Number)] {
					continue
				}
				c := convertClef(&it.Attributes.Clefs[ci], lg)
				queue(it.Attributes.Clefs[ci].Number, cursor, func(m *model.Marks) {
					v := c
					m.Clef = &v
				})
			}

		case it.Harmony != nil:
			h := convertHarmony(it.Harmony)
			switch {
			case h == nil:
			case harmony == nil:
				harmony = h
			default:
				// Two symbols before one note: the chord changes partway
				// through it. gscore writes one symbol over a note, so
				// the one that sounds with the note is kept and the other
				// is said out loud rather than dropped in silence.
				lg.say("the chord symbol %q shares a note with %q and was "+
					"left out", h.String(), harmony.String())
			}

		case it.Direction != nil:
			d := it.Direction
			// A direction may be several things at once — a word and the
			// line that carries it, a dynamic and the wedge that follows
			// — so each is asked about in turn rather than chosen between.
			at := cursor
			if dy := d.dynamic(); dy != model.DynamicNone {
				queue(d.Staff, at, func(m *model.Marks) { m.Dynamic = dy })
			}
			// A span's two ends may land on the same note — a hairpin
			// over a single whole note, an 8va lasting one bar — and the
			// model holds a span as one mark with an end at each side, so
			// the second to arrive is merged into the first rather than
			// put in its place. Replacing it left a hairpin that only
			// ever stopped.
			if w := d.wedge(); w != nil {
				if h, ok := convertWedge(w); ok {
					queue(d.Staff, at, func(m *model.Marks) {
						if m.Hairpin == nil {
							m.Hairpin = &h
							return
						}
						m.Hairpin.Start = m.Hairpin.Start || h.Start
						m.Hairpin.Stop = m.Hairpin.Stop || h.Stop
						if h.Start {
							m.Hairpin.Kind = h.Kind
						}
					})
				}
			}
			if o := d.octave(); o != nil {
				if sh, ok := convertOctave(o, lg); ok {
					queue(d.Staff, at, func(m *model.Marks) {
						if m.Octave == nil {
							m.Octave = &sh
							return
						}
						m.Octave.Start = m.Octave.Start || sh.Start
						m.Octave.Stop = m.Octave.Stop || sh.Stop
						if sh.Start {
							m.Octave.Amount = sh.Amount
						}
					})
				}
			}
			if p := d.pedal(); p != nil {
				if pm, ok := convertPedal(p); ok {
					put := func(pm model.PedalMark) func(m *model.Marks) {
						return func(m *model.Marks) {
							if m.Pedal == nil {
								m.Pedal = &pm
								return
							}
							m.Pedal.Start = m.Pedal.Start || pm.Start
							m.Pedal.Stop = m.Pedal.Stop || pm.Stop
							m.Pedal.StopAfter = m.Pedal.StopAfter || pm.StopAfter
							m.Pedal.Change = m.Pedal.Change || pm.Change
						}
					}
					queue(d.Staff, at, put(pm))
					// Let up after the last note of the bar rather than
					// as it is struck, where that is where it stands.
					if pm.Stop {
						late := pm
						late.StopAfter = true
						standing[len(standing)-1].after = put(late)
					}
				}
			}
			// A word over the staff: "dolce", "cresc.", "con sordino".
			// Not a tempo — those are read in convert, where the speed
			// they set belongs to the piece — and not a rehearsal mark,
			// which names the bar rather than saying anything about it.
			_, _, isJump := jumpOf(d)
			if _, isTempo := convertTempo(*d); !isTempo && !isJump && d.rehearsal() == "" {
				if t, ok := convertWords(d); ok {
					queue(d.Staff, at, func(m *model.Marks) {
						m.Texts = append(m.Texts, t)
					})
				}
			}

		case it.Shift != nil:
			by := model.Duration{Num: it.Shift.Duration, Den: 4 * divisions}.Reduced()
			if it.Shift.Back {
				cursor = cursor.Sub(by)
				if cursor.Cmp(zero) < 0 {
					lg.say("a backup reached past the start of its bar; " +
						"it was read as the start")
					cursor = zero
				}
			} else {
				cursor = cursor.Add(by)
			}

		case it.Note != nil:
			seenNote[staffOf(it.Note.Staff)] = true
			xn := *it.Note
			if xn.Grace != nil {
				// Held until the note it leans on turns up, and filed with
				// that note rather than with its own <staff>. A grace note
				// may be written on the other staff of a piano from the
				// note it decorates — the hand reaches across — and a
				// grace group hangs off a note, so put on a staff where
				// there is no such note it has nothing to hang from and is
				// lost.
				graces = append(graces, xn)
				continue
			}
			w := where{staff: staffOf(xn.Staff), voice: xn.Voice}
			at := cursor
			for _, g := range graces {
				file(w, timed{at: at, n: g})
			}
			graces = nil
			inChord := xn.Chord != nil
			if inChord {
				// Sounds with the note before it, and took no time of its
				// own when that one was counted.
				at = last
			}
			file(w, timed{at: at, n: xn})

			// The chord symbol written just before this note stands over
			// it. Only over a note that starts something: a symbol does
			// not belong to the second note of a chord.
			if harmony != nil && !inChord {
				h := harmony
				queue(w.staff, at, func(m *model.Marks) { m.Chord = h })
				harmony = nil
			}

			if !inChord {
				last = cursor
				cursor = cursor.Add(model.Duration{
					Num: xn.Duration, Den: 4 * divisions,
				}.Reduced())
			}
		}
	}

	if len(graces) > 0 {
		lg.say("%d grace note(s) at the end of a bar were left out", len(graces))
	}
	order = crossStaffVoices(order, notes, divisions)

	out := make([]*model.Measure, staves)
	for i := range out {
		out[i] = &model.Measure{}
	}
	// Voices in the order they were first written, so that the upper line
	// of a staff is voice one and gets its stems up.
	for _, w := range order {
		if w.staff < 1 || w.staff > staves {
			lg.say("a note on staff %d was moved to staff 1; the part has %d",
				w.staff, staves)
			w.staff = 1
		}
		v := buildVoice(notes[w], divisions, lg)
		if v == nil {
			continue
		}
		m := out[w.staff-1]
		m.Voices = append(m.Voices, v)
	}
	for _, m := range out {
		if len(m.Voices) == 0 {
			m.Voices = append(m.Voices, &model.Voice{})
		}
	}
	for _, k := range standing {
		if k.staff >= 1 && k.staff <= len(out) {
			k.mark(out[k.staff-1])
		}
	}
	return out
}

// settleCross says once, on the chord, which staff a chord is written on
// when all its notes are on the same one, and leaves it to each note when
// they are not. See model.Chord.CrossOf.
//
// The chord took its marks from its first note, and that note's staff with
// them: a chord whose top note was on the staff above came in with every
// note sent up there.
func settleCross(ch *model.Chord) {
	if len(ch.Notes) == 0 {
		return
	}
	first := ch.Notes[0].Marks.Cross
	for _, n := range ch.Notes[1:] {
		if n.Marks.Cross != first {
			ch.Marks.Cross = model.OnOwnStaff
			return
		}
	}
	ch.Marks.Cross = first
	for _, n := range ch.Notes {
		n.Marks.Cross = model.OnOwnStaff
	}
}

// crossStaffVoices puts back together a voice that runs from one staff to
// the other.
//
// A piano figure that starts in the left hand's staff and climbs into the
// right's is one voice under one beam, and MusicXML writes it so: the same
// <voice> throughout, with <staff> changing from note to note. Filed by
// staff, it came apart into two voices that each held half the figure and a
// hidden rest for the other half, and the beam across the staves was gone.
//
// gscore keeps such a voice on one staff and marks the notes written on the
// other one as Cross. That is done here for a voice that is on two staves
// next to each other and never sounds on both at once: the same voice number
// on both staves at the same moment is two lines that happen to share a
// number, which some encoders write, and is left as two voices. Its home is
// the staff that holds more of its notes, or the one it starts on.
//
// Notes of one chord are struck at once and are not two lines: a chord
// written across the staves, one stem through all of it, has its notes on
// each staff and is one chord again here. So is a voice over three staves,
// an organ's chord over both hands and the pedals or the test suite's
// chords over three: its home is the middle staff, the one the others are
// next to.
func crossStaffVoices(order []where, notes map[where][]timed, divisions int) []where {
	byVoice := map[string][]where{}
	for _, w := range order {
		byVoice[w.voice] = append(byVoice[w.voice], w)
	}
	gone := map[where]bool{}
	for _, ws := range byVoice {
		if len(ws) != 2 && len(ws) != 3 {
			continue
		}
		staves := append([]where{}, ws...)
		sort.Slice(staves, func(i, j int) bool { return staves[i].staff < staves[j].staff })
		if staves[len(staves)-1].staff-staves[0].staff != len(staves)-1 {
			continue
		}
		clash := false
		for i := range staves {
			for j := i + 1; j < len(staves); j++ {
				clash = clash || overlaps(notes[staves[i]], notes[staves[j]], divisions)
			}
		}
		if clash {
			continue
		}
		var home where
		var away []where
		if len(staves) == 3 {
			home, away = staves[1], []where{staves[0], staves[2]}
		} else {
			a, b := ws[0], ws[1]
			home, away = a, []where{b}
			count := func(ts []timed) int {
				n := 0
				for _, t := range ts {
					if t.n.Grace == nil && t.n.Chord == nil {
						n++
					}
				}
				return n
			}
			ca, cb := count(notes[a]), count(notes[b])
			if cb > ca || (cb == ca && notes[b][0].seq < notes[a][0].seq) {
				home, away = b, []where{a}
			}
		}
		merged := append([]timed{}, notes[home]...)
		for _, w := range away {
			cross := model.OnStaffBelow
			if w.staff < home.staff {
				cross = model.OnStaffAbove
			}
			moved := notes[w]
			for i := range moved {
				moved[i].n.cross = cross
			}
			merged = append(merged, moved...)
			delete(notes, w)
			gone[w] = true
		}
		sort.SliceStable(merged, func(i, j int) bool { return merged[i].seq < merged[j].seq })
		notes[home] = merged
	}
	if len(gone) == 0 {
		return order
	}
	var kept []where
	for _, w := range order {
		if !gone[w] {
			kept = append(kept, w)
		}
	}
	return kept
}

// overlaps says whether two runs of notes sound at the same time anywhere.
func overlaps(a, b []timed, divisions int) bool {
	span := func(t timed) (model.Duration, model.Duration) {
		d := model.Duration{Num: t.n.Duration, Den: 4 * divisions}.Reduced()
		return t.at, t.at.Add(d)
	}
	for _, x := range a {
		if x.n.Grace != nil {
			continue
		}
		xs, xe := span(x)
		for _, y := range b {
			if y.n.Grace != nil {
				continue
			}
			ys, ye := span(y)
			// Two notes struck together are a chord across the staves only
			// when one says so; otherwise they are two lines.
			if xs.Cmp(ys) == 0 && x.n.Chord == nil && y.n.Chord == nil {
				return true
			}
			if xs.Cmp(ye) < 0 && ys.Cmp(xe) < 0 && xs.Cmp(ys) != 0 {
				return true
			}
		}
	}
	return false
}

// readHeader is what goes above the first system: the title, whatever
// stands under it, and the people whose names are at the right.
//
// MusicXML says this in three places and a file may use any of them. The
// elements under <identification> are the catalogued form. <credit> is
// what is actually printed on the first page, and is the only place the
// format has for a subtitle. <miscellaneous> is where an encoder puts
// what the format has no element for — MuseScore writes the subtitle
// there, which is how "Op. 36" arrives.
//
// Reading only the creators lost the subtitle every time, and lost the
// arranger always: "subtitle" is not a kind of creator and never matched,
// and nothing looked for "arranger" at all.
func readHeader(s *model.Score, doc *scorePartwise) (movement string) {
	if doc.Work != nil {
		s.Identity.Title = doc.Work.Title
	}
	// The movement's own name. Where the work has no title of its own it
	// is the title — a single piece is often written with only this — and
	// where the two differ it names the movement, over its first bar.
	s.Identity.MovementNumber = strings.TrimSpace(doc.MovementNumber)
	if mt := strings.TrimSpace(doc.MovementTitle); mt != "" {
		switch strings.TrimSpace(s.Identity.Title) {
		case "":
			s.Identity.Title = mt
		case mt:
		default:
			movement = mt
		}
	}

	subtitle := ""
	if doc.Ident != nil {
		s.Identity.Copyright = doc.Ident.Rights
		s.Identity.Source = strings.TrimSpace(doc.Ident.Source)
		for _, f := range doc.Ident.Misc {
			if strings.EqualFold(f.Name, "subtitle") {
				if subtitle == "" {
					subtitle = strings.TrimSpace(f.Value)
				}
				continue
			}
			// Anything else the encoder wanted kept, kept.
			s.Identity.Extra = append(s.Identity.Extra, model.IdentityField{
				Name: f.Name, Value: strings.TrimSpace(f.Value),
			})
		}
		// gscore itself used to write the subtitle as a kind of creator,
		// which is not one of the kinds there are. Files written that way
		// are out in the world and are still read.
		for _, c := range doc.Ident.Creators {
			if strings.EqualFold(c.Type, "subtitle") && subtitle == "" {
				subtitle = strings.TrimSpace(c.Name)
			}
		}
	}

	// What is printed on the first page, taken as it is set there.
	//
	// The credits win over the catalogue where there are any, and are not
	// merged with it: a file writes "Joseph Henry Altès" as its composer
	// and "Joseph Henry Altès / Bearbeitet von: Rainer Marwan (2025)" as
	// its credit, and those are the same two people said twice. What the
	// page says is the better of the two, because somebody set it.
	var credit []string
	for i := range doc.Credits {
		c := &doc.Credits[i]
		lines := c.lines()
		if len(lines) == 0 {
			continue
		}
		kind := ""
		if len(c.Type) > 0 {
			kind = strings.ToLower(strings.TrimSpace(c.Type[0]))
		}
		switch kind {
		case "title":
			if strings.TrimSpace(s.Identity.Title) == "" {
				s.Identity.Title = c.text()
			}
		case "subtitle":
			if subtitle == "" {
				subtitle = c.text()
			}
		case "arranger":
			// Its own field, not a line of the composer's name. The two
			// are different people and every format worth reading says so.
			if strings.TrimSpace(s.Identity.Arranger) == "" {
				s.Identity.Arranger = c.text()
			}
		case "lyricist", "poet":
			// Its own field now, for the arranger's reason: the words and
			// the music are by different people, a song prints the two of
			// them level with each other at opposite ends of the page, and
			// joined into one field they come back as one person with a
			// long name.
			if strings.TrimSpace(s.Identity.Lyricist) == "" {
				s.Identity.Lyricist = c.text()
			}
		case "composer":
			credit = append(credit, lines...)
		case "rights":
			if strings.TrimSpace(s.Identity.Copyright) == "" {
				s.Identity.Copyright = c.text()
			}
		}
	}

	// And the catalogue where the page said nothing: the names in the
	// order a title page sets them, which is who wrote it, who wrote the
	// words, and who arranged it.
	if len(credit) == 0 && doc.Ident != nil {
		seen := map[string]bool{}
		add := func(v string) {
			v = strings.TrimSpace(v)
			if v == "" || seen[strings.ToLower(v)] {
				return
			}
			seen[strings.ToLower(v)] = true
			credit = append(credit, v)
		}
		for _, want := range []string{"composer", ""} {
			for _, c := range doc.Ident.Creators {
				if strings.EqualFold(strings.TrimSpace(c.Type), want) {
					add(c.Name)
				}
			}
		}
	}

	// The lyricist, where the page did not say it and the catalogue does.
	if strings.TrimSpace(s.Identity.Lyricist) == "" && doc.Ident != nil {
		for _, c := range doc.Ident.Creators {
			t := strings.ToLower(strings.TrimSpace(c.Type))
			if t == "lyricist" || t == "poet" {
				s.Identity.Lyricist = strings.TrimSpace(c.Name)
				break
			}
		}
	}

	// The arranger, where the page did not say it and the catalogue does.
	if strings.TrimSpace(s.Identity.Arranger) == "" && doc.Ident != nil {
		for _, c := range doc.Ident.Creators {
			if strings.EqualFold(strings.TrimSpace(c.Type), "arranger") {
				s.Identity.Arranger = strings.TrimSpace(c.Name)
				break
			}
		}
	}

	if subtitle == "" && doc.Work != nil {
		// A work number is what a subtitle usually holds anyway.
		subtitle = strings.TrimSpace(doc.Work.Number)
	}
	s.Identity.Subtitle = subtitle
	s.Identity.Composer = strings.Join(credit, "\n")
	return movement
}

// convertWedge is a hairpin: where a crescendo opens and where it closes.
//
// The kind is only on the opening: "stop" says a hairpin ends here and not
// which one, because the file has already said. gscore reads the kind from
// the note that opens it too, so the end carries whatever is convenient.
func convertWedge(w *wedgeElem) (model.Hairpin, bool) {
	switch strings.ToLower(w.Type) {
	case "crescendo":
		return model.Hairpin{Kind: model.Crescendo, Start: true}, true
	case "diminuendo":
		return model.Hairpin{Kind: model.Diminuendo, Start: true}, true
	case "stop":
		return model.Hairpin{Stop: true}, true
	}
	// "continue" says a hairpin carries on through here, which is already
	// true of every note between its two ends.
	return model.Hairpin{}, false
}

// convertOctave is 8va and its relatives.
//
// The size is in notes and the model counts octaves: 8 is one, 15 two, 22
// three. And the direction is the other way round from how a reader says
// it — type="down" is the sign written *above* the staff, because the
// notes are written down an octave from where they sound.
func convertOctave(o *octaveShiftElem, lg *log) (model.OctaveShift, bool) {
	size := o.Size
	if size == 0 {
		size = 8
	}
	amount := 0
	switch size {
	case 8:
		amount = 1
	case 15:
		amount = 2
	case 22:
		amount = 3
	default:
		lg.say("an octave shift of %d notes is not one anybody writes; "+
			"it was read as an octave", size)
		amount = 1
	}
	switch strings.ToLower(o.Type) {
	case "down":
		return model.OctaveShift{Amount: amount, Start: true}, true
	case "up":
		return model.OctaveShift{Amount: -amount, Start: true}, true
	case "stop":
		return model.OctaveShift{Stop: true}, true
	}
	return model.OctaveShift{}, false
}

// convertPedal is the sustaining pedal going down, coming up, or being
// flicked without being released.
func convertPedal(p *pedalElem) (model.PedalMark, bool) {
	out := model.PedalMark{
		// "line=no" is the word "Ped." with a hook at the end; anything
		// else is the bracketed line.
		Text: strings.EqualFold(p.Line, "no"),
	}
	switch strings.ToLower(p.Type) {
	case "start", "sostenuto":
		out.Start = true
	case "stop", "discontinue":
		out.Stop = true
	case "change":
		out.Change = true
	default:
		return model.PedalMark{}, false
	}
	return out, true
}

// convertWords is a word written over or under the staff.
func convertWords(d *direction) (model.TextMark, bool) {
	text := d.words()
	if text == "" {
		return model.TextMark{}, false
	}
	out := model.TextMark{Text: text, Style: model.TextExpression}
	switch strings.ToLower(d.Placement) {
	case "above":
		out.Placement = model.PlacementAbove
	case "below":
		out.Placement = model.PlacementBelow
	}
	// How it was set. A word in italic is an expression mark — "dolce",
	// "cantabile" — and one in roman upright is usually an instruction.
	for _, t := range d.Types {
		for _, w := range t.Words {
			if strings.EqualFold(w.Style, "italic") {
				out.Italic = true
			}
			if strings.EqualFold(w.Weight, "bold") {
				out.Bold = true
			}
		}
	}
	// A word carried on by a dashed line is a direction that lasts —
	// "cresc. - - -" is not said once and done with.
	if d.dashed() {
		out.Style = model.TextDirection
	}
	return out, true
}

// convertHarmony is a chord symbol.
func convertHarmony(h *harmonyElem) *model.ChordSymbol {
	out := &model.ChordSymbol{}
	if h.Root != nil {
		out.Root = h.Root.name()
	}
	if h.Bass != nil {
		out.Bass = h.Bass.name()
	}
	// What the file wants printed, where it says: "maj7" rather than the
	// element name "major-seventh". The name is the fallback.
	switch {
	case strings.TrimSpace(h.Kind.Text) != "":
		out.Quality = strings.TrimSpace(h.Kind.Text)
	case strings.EqualFold(h.Kind.Value, "major"):
		// A plain major chord is written as its letter and nothing else.
	case strings.TrimSpace(h.Kind.Value) != "":
		out.Quality = chordKinds[strings.ToLower(strings.TrimSpace(h.Kind.Value))]
		if out.Quality == "" {
			out.Quality = strings.TrimSpace(h.Kind.Value)
		}
	}
	// What is added to the chord, taken from it or altered in it, written
	// after its kind as a chart writes it: "maj7(#11)", "7(b9,#11)".
	//
	// Unless the kind's text already says them, which is how gscore writes
	// a chord out — "maj7(#11)" as the text, the ♯11 as a degree as well
	// for a program that builds the chord rather than prints it.
	if !mentionsDegrees(out.Quality, h.Degrees) {
		out.Quality += degreeSuffix(h.Degrees)
	}
	if out.Root == "" && out.Quality == "" && out.Bass == "" {
		return nil
	}
	return out
}

// mentionsDegrees says a printed quality already shows every degree: each
// one's number is in it.
func mentionsDegrees(quality string, ds []degreeElem) bool {
	if len(ds) == 0 {
		return true
	}
	for _, d := range ds {
		if d.Value > 0 && !strings.Contains(quality, strconv.Itoa(d.Value)) {
			return false
		}
	}
	return true
}

// degreeSuffix is a chord's added, removed and altered notes as they are
// printed after its kind, in brackets: "(#11)", "(add9)", "(no3)".
func degreeSuffix(ds []degreeElem) string {
	var parts []string
	for _, d := range ds {
		if d.Value <= 0 {
			continue
		}
		v := strconv.Itoa(d.Value)
		switch {
		case strings.EqualFold(d.Type, "subtract"):
			parts = append(parts, "no"+v)
		case d.Alter > 0:
			parts = append(parts, strings.Repeat("#", int(math.Round(d.Alter)))+v)
		case d.Alter < 0:
			parts = append(parts, strings.Repeat("b", int(math.Round(-d.Alter)))+v)
		default:
			parts = append(parts, "add"+v)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "(" + strings.Join(parts, ",") + ")"
}

// chordKinds is how the specification's names for chords are usually
// printed. Only the ones a chart actually uses; anything else is written
// out as the file names it, which is at least readable.
var chordKinds = map[string]string{
	"major":              "",
	"minor":              "m",
	"augmented":          "+",
	"diminished":         "dim",
	"dominant":           "7",
	"major-seventh":      "maj7",
	"minor-seventh":      "m7",
	"diminished-seventh": "dim7",
	"augmented-seventh":  "+7",
	"half-diminished":    "m7b5",
	"major-minor":        "mMaj7",
	"major-sixth":        "6",
	"minor-sixth":        "m6",
	"dominant-ninth":     "9",
	"major-ninth":        "maj9",
	"minor-ninth":        "m9",
	"dominant-11th":      "11",
	"major-11th":         "maj11",
	"minor-11th":         "m11",
	"dominant-13th":      "13",
	"major-13th":         "maj13",
	"minor-13th":         "m13",
	"suspended-second":   "sus2",
	"suspended-fourth":   "sus4",
	"power":              "5",
	"none":               "N.C.",
}

// marking is something written on a staff at a moment in the bar, waiting
// for the note it belongs to.
type marking struct {
	staff int
	at    model.Duration
	apply func(*model.Marks)
	// after is what to do instead where the marking stands after the last
	// note it could belong to — written once the bar's music is over —
	// for the marks that say so: the pedal let up after the final chord
	// rather than as it is struck. Nil for the rest, which are written on
	// that note either way.
	after func(*model.Marks)
}

// mark writes the marking onto the note it belongs to.
//
// The first one at or after the moment it was written, which is what a
// direction standing in front of the music means. Failing that, the last
// note before it: a hairpin closes after the note it reaches, and a word
// may be written against the end of a bar — and either dropped for want of
// something to the right of it takes a crescendo's far end with it.
func (k marking) mark(m *model.Measure) {
	var fallback *model.Marks
	for _, v := range m.Voices {
		t := model.Duration{Num: 0, Den: 1}
		for _, el := range v.Elements {
			mk := marksOfElement(el)
			switch {
			case mk == nil:
			case t.Cmp(k.at) >= 0:
				k.apply(mk)
				return
			default:
				fallback = mk
			}
			t = t.Add(el.Duration())
		}
		if fallback != nil {
			break
		}
	}
	if fallback != nil {
		if k.after != nil {
			k.after(fallback)
			return
		}
		k.apply(fallback)
	}
}

// buildVoice turns one staff-and-voice's notes into a line of music, with a
// rest that is not printed wherever it was not playing.
func buildVoice(ts []timed, divisions int, lg *log) *model.Voice {
	v := &model.Voice{}
	at := model.Duration{Num: 0, Den: 1}

	var run []xmlNote
	runAt := at
	flush := func() {
		if len(run) == 0 {
			return
		}
		if gap := runAt.Sub(at); gap.Cmp(model.Duration{Num: 0, Den: 1}) > 0 {
			v.Elements = append(v.Elements, &model.Rest{Dur: gap, Hidden: true})
			at = runAt
		}
		before := len(v.Elements)
		convertNotes(run, divisions, v, lg)
		for _, el := range v.Elements[before:] {
			at = at.Add(el.Duration())
		}
		run = nil
	}

	var prev *timed
	for i := range ts {
		t := ts[i]
		// A chord across staves the voice was not put back together from
		// — three of them, or two that sound at once — is a chord on each:
		// its notes are written one after another whatever staff they are
		// on, and the first of them on this one starts the chord here.
		// Left marked as part of a chord, it was joined to whatever this
		// staff held before, the chord before it, and a bar of three
		// chords came out as one chord of all their notes.
		if t.n.Chord != nil && (prev == nil || prev.at.Cmp(t.at) != 0) {
			t.n.Chord = nil
		}
		if t.n.Grace == nil {
			prev = &ts[i]
		}
		// A run is as much as can be converted together: consecutive notes
		// that follow on from one another. A jump means the voice was
		// silent in between.
		if len(run) == 0 {
			runAt = t.at
		} else if t.n.Chord == nil && t.n.Grace == nil && t.at.Cmp(at.Add(runLength(run, divisions))) != 0 {
			flush()
			runAt = t.at
		}
		run = append(run, t.n)
	}
	flush()
	if len(v.Elements) == 0 {
		return nil
	}
	return v
}

// runLength is how much time a run of notes has taken so far.
func runLength(run []xmlNote, divisions int) model.Duration {
	total := model.Duration{Num: 0, Den: 1}
	for _, n := range run {
		if n.Chord != nil || n.Grace != nil {
			continue
		}
		total = total.Add(model.Duration{
			Num: n.Duration, Den: 4 * divisions,
		}.Reduced())
	}
	return total
}

// attachDynamic puts a dynamic on the first sounding element of a run.
func attachDynamic(els []model.Element, d model.Dynamic) {
	for _, el := range els {
		switch e := el.(type) {
		case *model.Note:
			e.Dynamic = d
			return
		case *model.Chord:
			e.Dynamic = d
			return
		}
	}
}

func convertNote(xn *xmlNote, dur model.Duration, lg *log) *model.Note {
	// A drum is written where it is played, not at a pitch: the file says
	// which line of the staff the notehead sits on and nothing about what
	// note it is. That line is a position, so it is kept as one.
	if xn.Pitch == nil && xn.Unpitched != nil {
		step, _ := model.StepFromLetter(firstByte(xn.Unpitched.Step))
		n := &model.Note{
			Pitch: model.Pitch{Step: step, Octave: xn.Unpitched.Octave},
			Dur:   dur,
		}
		at := drumStep(n.Pitch)
		// A staff of fewer lines is drawn as the middle of the usual five,
		// and the file counts from its own bottom line: the one line of a
		// triangle part is the file's first line and gscore's third.
		if xn.staffLines > 0 && xn.staffLines < 5 {
			at += 5 - xn.staffLines
		}
		if strings.TrimSpace(xn.Unpitched.Step) == "" {
			// No place given at all, which the specification reads as the
			// middle line. It was read as the C five octaves down, and
			// drawn there.
			at = percussionMiddle
			n.Pitch = model.Pitch{Step: model.StepB, Octave: 4}
		}
		if xn.onDrumStaff {
			// gscore's drum staff counts from its middle line, where
			// the file counts as a treble clef would. Kept as the file
			// had it, the bass drum was drawn on the fourth line and
			// the cymbals a long way above the staff.
			n.Pitch = model.PitchFromDiatonicIndex(at - percussionMiddle)
		}
		strikeDrum(n, xn, at, lg)
		// A drum is accented, rolled, tied and stemmed like any note. It
		// used to be handed back here with none of that read.
		switch xn.Stem {
		case "up":
			n.Stem = model.StemUp
		case "down":
			n.Stem = model.StemDown
		case "none":
			n.Stemless = true
		}
		applyNotations(&n.Marks, xn)
		return n
	}
	step, _ := model.StepFromLetter(firstByte(xn.Pitch.Step))
	alter, quarter := 0, 0
	if xn.Pitch.Alter != nil {
		// A decimal here is a microtone — -1.5 is a sesquiflat. Quarter
		// tones gscore keeps: the semitones on the pitch and the quarter
		// on the note (see model.Note.Quarter). Anything finer it cannot,
		// and rounding is the only thing it can do — said out loud,
		// because changing somebody's music without telling them is the
		// one thing it must not do.
		halves := int(math.Round(*xn.Pitch.Alter * 2))
		alter = halves / 2
		quarter = halves - 2*alter
		if *xn.Pitch.Alter*2 != float64(halves) {
			lg.say("a microtone (alter %g) was rounded to the nearest quarter tone",
				*xn.Pitch.Alter)
		}
	}
	n := &model.Note{
		Pitch:   model.Pitch{Step: step, Octave: xn.Pitch.Octave, Alter: alter},
		Quarter: quarter,
		Dur:     dur,
	}
	// A quarter tone with no sign written for it still needs its sign:
	// worked out from the pitch, nothing else would know to draw it.
	if a, ok := model.QuarterToneAccidental(alter, quarter); ok && xn.Accidental.name() == "" {
		n.Accidental = a
		n.Forced = true
	}
	if a, ok := accidentalValues[xn.Accidental.name()]; ok {
		n.Accidental = a
		// A sign in brackets is a reminder: the courtesy natural after a
		// barline, the cautionary sharp an editor adds.
		n.Parens = strings.EqualFold(xn.Accidental.Parentheses, "yes")
		// And it stands. MusicXML keeps the pitch and the sign apart —
		// <alter> is what sounds, <accidental> is what was printed — so
		// an <accidental> here is the other program telling us what was
		// on its page, decided by whatever its own rules and its own
		// user said. Recomputing it would be gscore overruling that, and
		// the two will usually agree anyway; where they do not, the file
		// is the one that was looking at the page.
		//
		// A note with <alter> and no <accidental> says nothing about the
		// sign, and SpellAccidentals works that one out — which is how
		// the second B flat of a bar comes out without a flat on it,
		// where the first has one.
		n.Forced = true
	} else if xn.Pitch.Alter == nil {
		// Neither element: the file has said nothing about this note at
		// all, and gscore must not answer a question nobody asked.
		//
		// Strictly, no <alter> is an alteration of nothing, so a C in the
		// key of C flat major would be a C natural and would need a
		// natural printed on it. Files do not mean that. The test suite
		// alone has half a dozen that set a key signature and then write
		// bare pitches under it — ten notes in D major with not one
		// <alter> between them — and taken at its word every F and C in
		// them grows a natural that no printed copy of the music has.
		//
		// So a note the file left bare is left bare. It costs nothing
		// real: a file that means a note to be altered says so with
		// <alter>, which is the case just above, and the accidental it
		// needs is worked out there.
		n.Forced = true
	}
	switch xn.Stem {
	case "up":
		n.Stem = model.StemUp
	case "down":
		n.Stem = model.StemDown
	case "none":
		// A note written without a stem: the slashes of a bar to comp in.
		n.Stemless = true
	}
	// Some writers give a drum a pitch — the line it is drawn on — and
	// leave it to the instrument to say it is a drum. The instrument is
	// the one to believe: a note that plays key 38 is a snare whatever
	// it was spelled as.
	if xn.drumKey > 0 || xn.Notehead.name() != "" {
		strikeDrum(n, xn, drumStep(n.Pitch), lg)
	}
	n.Bracketed = xn.Notehead.bracketed()

	applyNotations(&n.Marks, xn)
	return n
}

// percussionMiddle is the staff step of the middle line, counting half
// spaces up from the bottom one, which is how the kit's table counts and
// not how a pitch does: on gscore's drum staff a note on the middle line
// has a diatonic index of nothing.
const percussionMiddle = 4

// drumStep is the staff step a drum is written on, counting half spaces up
// from the bottom line.
//
// The file gives the place as a step and an octave and means them the way
// a treble clef reads them, which is the convention every program writing
// drums follows: the bass drum in the bottom space is an F, the snare in
// the third a C. The E on the bottom line is two steps above middle C.
func drumStep(written model.Pitch) int {
	return written.DiatonicIndex() - 2
}

// drumOf is the drum a note plays by the part's own list of instruments,
// or nothing where the list does not say.
//
// A note names its instrument. One that names none, in a part that has
// only the one drum, is that drum: a triangle part declares a triangle
// and then writes notes, and saying so again on each of them would be
// saying nothing.
func drumOf(xn *xmlNote, kit map[string]int) int {
	if len(kit) == 0 {
		return 0
	}
	if xn.Instrument != nil {
		return kit[xn.Instrument.ID]
	}
	if xn.Unpitched != nil && len(kit) == 1 {
		for _, key := range kit {
			return key
		}
	}
	return 0
}

// strikeDrum says which drum a note is and what its head looks like.
//
// The file's instrument comes first, since it is the one thing there that
// was written to say so. A file that names none has only where the note is
// drawn, and that is read against gscore's own kit: the space above the
// bottom line is a bass drum because drummers agree it is. Two programs do
// not always agree on the cymbals, so that is a guess — but the other
// answer is a drum part played on a piano, which is not a guess anybody
// would thank us for declining to make.
//
// The position is left where the file put it either way. It is what was on
// the page. at is that position, as a step of the staff.
func strikeDrum(n *model.Note, xn *xmlNote, at int, lg *log) {
	head, said := noteheadOf(xn.Notehead.name(), lg)
	if said {
		n.Head = head
	}
	n.Bracketed = xn.Notehead.bracketed()
	switch {
	case xn.drumKey > 0:
		n.Percussion = xn.drumKey
		if pn, ok := model.PercussionByKey(xn.drumKey); ok && !said {
			n.Head = pn.Head
		}
	case xn.Unpitched != nil:
		pn, ok := model.PercussionFor(at)
		if !ok {
			return
		}
		if pn.Step != at {
			lg.say("a drum written where gscore's kit has none (%s%d) was "+
				"read as the nearest one, the %s", xn.Unpitched.Step,
				xn.Unpitched.Octave, strings.ToLower(pn.Name))
		}
		// Where two share a position the head tells them apart: a cross
		// in a circle on the hi-hat's line is the open one.
		for _, alt := range model.PercussionAt(pn.Step) {
			if said && alt.Head == head {
				pn = alt
				break
			}
		}
		n.Percussion = pn.Key
		if !said {
			n.Head = pn.Head
		}
	}
}

// noteheadValues are the notehead shapes MusicXML names that gscore draws.
//
// "cross" is the plus sign, as the specification has it, and not the x,
// which has a name of its own.
var noteheadValues = map[string]model.NoteheadKind{
	"normal":            model.HeadNormal,
	"x":                 model.HeadX,
	"cross":             model.HeadPlus,
	"circle-x":          model.HeadCircleX,
	"triangle":          model.HeadTriangle,
	"inverted triangle": model.HeadTriangleDown,
	"diamond":           model.HeadDiamond,
	"slash":             model.HeadSlash,
	"square":            model.HeadSquare,
	"rectangle":         model.HeadSquare,
	"circled":           model.HeadCircled,
	"slashed":           model.HeadSlashed,
	"back slashed":      model.HeadBackSlashed,
	"arrow up":          model.HeadArrowUp,
	"arrow down":        model.HeadArrowDown,
}

// noteheadOf is the shape a <notehead> asks for, and whether it asked.
func noteheadOf(s string, lg *log) (model.NoteheadKind, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return model.HeadNormal, false
	}
	if h, ok := noteheadValues[s]; ok {
		return h, true
	}
	lg.say("a %q notehead is not one gscore draws; it was drawn as an "+
		"ordinary one", s)
	return model.HeadNormal, false
}

// convertTranspose is the interval between what a staff reads and what is
// heard, as the file gives it.
func convertTranspose(t *transpose, lg *log) model.Transposition {
	chromatic := int(math.Round(t.Chromatic))
	if t.Chromatic != float64(chromatic) {
		lg.say("a transposition of %g semitones was rounded to %d",
			t.Chromatic, chromatic)
	}
	return model.Transposition{
		Diatonic:     t.Diatonic,
		Chromatic:    chromatic,
		OctaveChange: t.OctaveChange,
	}
}

// applyNotations writes onto an element everything the file says about it
// that is not its pitch or its length.
//
// Separate from convertNote because a rest carries marks too, and used to
// carry none: the pause with a fermata over it — which is how half the
// endings in the repertoire are written — came back as a plain pause, and
// a syllable sung over a rest was dropped with it.
func applyNotations(n *model.Marks, xn *xmlNote) {
	if xn.cross != model.OnOwnStaff {
		n.Cross = xn.cross
	}
	for _, t := range xn.Tie {
		switch t.Type {
		case "start":
			n.TieStart = true
		case "stop":
			n.TieStop = true
		}
	}
	if nt := xn.Notations; nt != nil {
		for _, t := range nt.Tied {
			switch t.Type {
			case "start":
				n.TieStart = true
			case "stop":
				n.TieStop = true
			}
		}
		// Counted, not set. A note may begin or end more than one curve
		// — MusicXML numbers them for exactly that reason, and the
		// specification's own 33c sample opens slur 1, opens slur 2 inside
		// it, and closes them in the other order. Set rather than counted,
		// the inner phrase was read as the outer one again and drawn once.
		for _, sl := range nt.Slurs {
			switch sl.Type {
			case "start":
				n.SlurStart++
			case "stop":
				n.SlurStop++
			}
		}
		if nt.Fermata != nil {
			n.AddArticulation(model.Fermata)
		}
		if a := nt.Articulations; a != nil {
			if a.Staccato != nil {
				n.AddArticulation(model.Staccato)
			}
			if a.Staccatissimo != nil {
				n.AddArticulation(model.Staccatissimo)
			}
			if a.Stress != nil {
				n.AddArticulation(model.Stress)
			}
			if a.Unstress != nil {
				n.AddArticulation(model.Unstress)
			}
			if a.Accent != nil {
				n.AddArticulation(model.Accent)
			}
			if a.Tenuto != nil {
				n.AddArticulation(model.Tenuto)
			}
			if a.Marcato != nil {
				n.AddArticulation(model.Marcato)
			}
			if a.UpBow != nil {
				n.AddArticulation(model.UpBow)
			}
			if a.DownBow != nil {
				n.AddArticulation(model.DownBow)
			}
			// Where a player breathes, and the two strokes that stop a
			// phrase dead. The specification keeps them among the
			// articulations; a reader sees them between the notes.
			if a.Breath != nil {
				n.Break = model.BreathComma
				if strings.EqualFold(strings.TrimSpace(a.Breath.Value), "tick") {
					n.Break = model.BreathTick
				}
			}
			if a.Caesura != nil {
				n.Break = model.Caesura
			}
		}
		if o := nt.Ornaments; o != nil {
			applyOrnaments(n, o)
		}
		if t := nt.Technical; t != nil {
			// Fingering, which is most of what an exercise book is for.
			for _, f := range t.Fingering {
				if f = strings.TrimSpace(f); f != "" {
					n.Fingering = append(n.Fingering, f)
				}
			}
			if t.UpBow != nil {
				n.AddArticulation(model.UpBow)
			}
			if t.DownBow != nil {
				n.AddArticulation(model.DownBow)
			}
		}
		if a := nt.Arpeggiate; a != nil {
			n.Arpeggio = &model.Arpeggio{
				Down: strings.EqualFold(a.Direction, "down"),
			}
		} else if nt.NonArpeggiate != nil {
			n.Arpeggio = &model.Arpeggio{}
		}
		// A slide between two notes. <glissando> draws a wavy line and
		// <slide> a straight one; to a player they are the same
		// instruction, so the only difference kept is the line.
		for _, g := range nt.Glissando {
			applyGliss(n, g, true)
		}
		for _, g := range nt.Slide {
			applyGliss(n, g, false)
		}
	}
	// The words sung on this note.
	for _, l := range xn.Lyrics {
		if ly, ok := convertLyric(l); ok {
			n.Lyrics = append(n.Lyrics, ly)
		}
	}
	// A cue note is drawn small: an orchestral part showing what the
	// clarinet plays, so the player knows when to come in.
	if xn.Cue != nil {
		n.Small = true
	}
}

// applyOrnaments writes what stands over a note: a trill and the line that
// carries it, a turn, a mordent, the strokes of a tremolo.
func applyOrnaments(n *model.Marks, o *ornaments) {
	// The shake, and the wavy line saying how far it reaches.
	//
	// Both ends may be on the same note, and a file that means a shake on
	// one note says so three times over — a trill-mark, a line that
	// starts and a line that stops, all on that note. So each end is
	// turned on and none of them turns the other off; written the other
	// way, as an assignment per element, the last one read won and every
	// such trill came back as an end with no beginning.
	if o.Trill != nil || len(o.WavyLine) > 0 {
		if n.Trill == nil {
			n.Trill = &model.Trill{}
		}
	}
	if o.Trill != nil {
		n.Trill.Start = true
		// The accidental over the "tr": which upper note to shake with.
		for _, a := range o.AccMarks {
			if acc, ok := accidentalValues[strings.TrimSpace(a)]; ok {
				n.Trill.Accidental = acc
				break
			}
		}
	}
	for _, w := range o.WavyLine {
		switch strings.ToLower(w.Type) {
		case "start":
			n.Trill.Start = true
		case "stop":
			n.Trill.Stop = true
		}
	}
	// A trill-mark with no line after it is a shake on this note and no
	// further: it ends where it began.
	if o.Trill != nil && len(o.WavyLine) == 0 {
		n.Trill.Stop = true
	}
	if o.Turn != nil {
		n.AddArticulation(model.Turn)
	}
	if o.TurnInv != nil {
		n.AddArticulation(model.TurnInverted)
	}
	if o.Mordent != nil {
		n.AddArticulation(model.Mordent)
	}
	if o.MordInv != nil {
		n.AddArticulation(model.ShortTrill)
	}
	for i := range o.Tremolo {
		t := &o.Tremolo[i]
		strokes, _ := strconv.Atoi(strings.TrimSpace(t.Strokes))
		if strokes <= 0 {
			strokes = 3
		}
		tr := &model.Tremolo{Strokes: strokes}
		switch strings.ToLower(t.Type) {
		case "start":
			tr.Start = true
		case "stop":
			tr.Stop = true
		case "unmeasured":
			tr.Buzz = true
		}
		n.Tremolo = tr
	}
}

// applyGliss marks one end of a slide between two notes.
func applyGliss(n *model.Marks, g glissElem, wavy bool) {
	if n.Glissando == nil {
		n.Glissando = &model.Glissando{Wavy: wavy}
	}
	switch strings.ToLower(g.Type) {
	case "start":
		n.Glissando.Start = true
		if s := strings.TrimSpace(g.Text); s != "" {
			n.Glissando.Text = s
		}
	case "stop":
		n.Glissando.Stop = true
	}
}

// convertLyric is one syllable under a note.
func convertLyric(l lyricElem) (model.Lyric, bool) {
	// Two syllables sung on one note are joined by the elision between
	// them, which is printed: "et‿il". Run together with nothing between
	// them they read as one word that is not French.
	var b strings.Builder
	for i, t := range l.Text {
		if i > 0 {
			elision := "‿"
			if i-1 < len(l.Elision) && strings.TrimSpace(l.Elision[i-1]) != "" {
				elision = strings.TrimSpace(l.Elision[i-1])
			}
			b.WriteString(elision)
		}
		b.WriteString(t)
	}
	text := b.String()
	if strings.TrimSpace(text) == "" && l.Extend == nil {
		return model.Lyric{}, false
	}
	// The line going on under a note with no word: a note with no word
	// is sung on the syllable running anyway. Kept, it read as the mark
	// that ends the line, which is the one written type="stop".
	if strings.TrimSpace(text) == "" && strings.TrimSpace(l.Extend.Type) == "continue" {
		return model.Lyric{}, false
	}
	out := model.Lyric{Text: text, Verse: 1, Extend: l.Extend != nil}
	// Numbered by the file where there is more than one line of words.
	// The attribute is text, because a file may name a line rather than
	// number it ("chorus"), and a name has no place in the order.
	if n, err := strconv.Atoi(strings.TrimSpace(l.Number)); err == nil && n > 0 {
		out.Verse = n
	}
	// Which part of a word this is, and so whether a hyphen follows it.
	//
	// Where an elision joins several syllables, the first says whether a
	// hyphen comes before the lot and the last whether one comes after.
	if len(l.Syllabic) > 0 {
		syl := func(i int) string { return strings.ToLower(strings.TrimSpace(l.Syllabic[i])) }
		first, last := syl(0), syl(len(l.Syllabic)-1)
		before := first == "middle" || first == "end"
		after := last == "begin" || last == "middle"
		switch {
		case before && after:
			out.Syllabic = model.SyllableMiddle
		case before:
			out.Syllabic = model.SyllableEnd
		case after:
			out.Syllabic = model.SyllableBegin
		default:
			out.Syllabic = model.SyllableSingle
		}
	}
	return out, true
}

func firstByte(s string) byte {
	if s == "" {
		return 'C'
	}
	return s[0]
}

// writtenValue is how long a grace note is drawn as.
//
// A grace note carries no <duration>, because it takes no time out of the
// bar, but it is still written as something — an eighth with one flag, a
// sixteenth with two — and that is what decides how it looks.
// tupletDuration is how long a note in a tuplet really sounds.
//
// <duration> is in divisions and a tuplet rarely divides them evenly:
// eleven notes in the time of six eighths of a 6/4 bar come to 130.9
// divisions each, and the file writes 130 — so the eleven of them are
// ten divisions short of the time they fill, and scaling that back up by
// eleven sixths gives 143/1152 of a whole note, which is not a length any
// notehead spells. The notes then had no flags, so no beam, so the figure
// over them was given a bracket to hang from.
//
// The file says what they are: <type>eighth</type>, and eleven in the
// time of six. Taken from there the arithmetic is exact and the rounding
// never happens. Only for tuplets, because everywhere else <duration> is
// the thing to trust — a file may hold a note longer than its type says
// on purpose, and that is not this.
func tupletDuration(xn *xmlNote, dur model.Duration) model.Duration {
	tm := xn.TimeMod
	if tm == nil || tm.Actual <= 0 || tm.Normal <= 0 || xn.Type == "" {
		return dur
	}
	if _, ok := typeValues[xn.Type]; !ok {
		return dur // a type this does not know; the duration is all there is
	}
	w := writtenValue(xn.Type)
	for range xn.Dots {
		w = model.Duration{Num: w.Num * 3, Den: w.Den * 2}.Reduced()
	}
	return model.Duration{
		Num: w.Num * tm.Normal,
		Den: w.Den * tm.Actual,
	}.Reduced()
}

// mendNestedRatios puts right the <time-modification> of a note inside
// nested tuplets where the file got it wrong and said so everywhere else.
//
// The note of a quintuplet inside a triplet is five for four within three
// for two: fifteen in the time of eight. The test suite's own nested
// tuplet writes fifteen in the time of four on those notes, while its
// brackets say three for two round five for four and its <duration>s are
// the fifteen in eight. Two of the three say the same thing, and the third
// made every note of the quintuplet a thirty-second and its group a 15.
// Only a note whose brackets and duration agree is changed.
// startsInOrder is the brackets a note carries with the groups that open
// on it outermost first, as numbered: a file is free to list the inner
// group's start before the outer one's on the note they share, and the
// groups are kept in a stack.
func startsInOrder(ts []tupletElem) []tupletElem {
	out := slices.Clone(ts)
	slices.SortStableFunc(out, func(a, b tupletElem) int {
		if !strings.EqualFold(a.Type, "start") || !strings.EqualFold(b.Type, "start") {
			return 0
		}
		return max(a.Number, 1) - max(b.Number, 1)
	})
	return out
}

func mendNestedRatios(notes []xmlNote, divisions int, lg *log) {
	type group struct{ number, actual, normal int }
	var open []group
	mended := 0
	for i := range notes {
		xn := &notes[i]
		tm := xn.TimeMod
		var tuplets []tupletElem
		if xn.Notations != nil && xn.Chord == nil {
			tuplets = startsInOrder(xn.Notations.Tuplets)
		}
		for _, t := range tuplets {
			if !strings.EqualFold(t.Type, "start") {
				continue
			}
			g := group{number: max(t.Number, 1)}
			switch {
			case t.Actual != nil && t.Normal != nil && t.Actual.Number > 0 && t.Normal.Number > 0:
				g.actual, g.normal = t.Actual.Number, t.Normal.Number
			case tm != nil && tm.Actual > 0 && tm.Normal > 0:
				a, n := tm.Actual, tm.Normal
				for _, o := range open {
					a, n = a*o.normal, n*o.actual
				}
				if k := gcd(a, n); k > 0 {
					a, n = a/k, n/k
				}
				g.actual, g.normal = a, n
			default:
				continue
			}
			open = append(open, g)
		}
		if len(open) >= 2 && tm != nil && tm.Actual > 0 && tm.Normal > 0 {
			a, n := 1, 1
			for _, o := range open {
				a, n = a*o.actual, n*o.normal
			}
			if a*tm.Normal != n*tm.Actual && lastsAs(xn, divisions, a, n) {
				xn.TimeMod = &timeModElem{Actual: a, Normal: n}
				mended++
			}
		}
		for _, t := range tuplets {
			if !strings.EqualFold(t.Type, "stop") {
				continue
			}
			num := max(t.Number, 1)
			for k := len(open) - 1; k >= 0; k-- {
				if open[k].number == num {
					open = append(open[:k], open[k+1:]...)
					break
				}
			}
		}
	}
	if mended > 0 {
		lg.say("%d note(s) in nested tuplets gave a time-modification their "+
			"brackets and durations disagree with; the brackets were followed", mended)
	}
}

// lastsAs says whether a note's <duration> is its written value, dots and
// all, taken actual in the time of normal.
func lastsAs(xn *xmlNote, divisions, actual, normal int) bool {
	if xn.Duration <= 0 || divisions <= 0 || strings.TrimSpace(xn.Type) == "" {
		return false
	}
	written := writtenValue(xn.Type)
	add := written
	for range xn.Dots {
		add = model.Duration{Num: add.Num, Den: add.Den * 2}
		written = written.Add(add)
	}
	scaled := model.Duration{Num: written.Num * normal, Den: written.Den * actual}.Reduced()
	given := model.Duration{Num: xn.Duration, Den: 4 * divisions}.Reduced()
	return scaled.Cmp(given) == 0
}

func writtenValue(kind string) model.Duration {
	if v, ok := typeValues[kind]; ok {
		return v.Duration()
	}
	return model.Eighth.Duration()
}

// signAt is a sign written in a bar, and whether it stands at the bar's end
// rather than its head.
type signAt struct {
	sign  model.Sign
	atEnd bool
}

// jumpOf is the sign or the jump a direction writes, if it writes one: the
// segno and the coda, Fine and To Coda, D.C. and D.S. in their forms.
//
// The <sound> is what says so for certain — it is what a player follows —
// and the words are only what is printed. A file that writes the words with
// no sound behind them is common enough, so the words are read too, but only
// where they are nothing but the instruction: "Fine" is a Fine, and "fine
// tuning" is not.
func jumpOf(d *direction) (sign model.Sign, jump *model.Jump, ok bool) {
	for _, t := range d.Types {
		if t.Segno != nil {
			sign = model.Segno
		}
		if t.Coda != nil {
			sign = model.Coda
		}
	}
	words := strings.ToLower(strings.TrimSpace(d.words()))
	if snd := d.Sound; snd != nil {
		if strings.EqualFold(snd.Fine, "yes") || (snd.Fine != "" && snd.Fine != "no") {
			sign = model.Fine
		}
		if snd.ToCoda != "" {
			sign = model.ToCoda
		}
		if strings.EqualFold(snd.DaCapo, "yes") {
			jump = &model.Jump{From: model.FromStart}
		}
		if snd.DalSegno != "" {
			jump = &model.Jump{From: model.FromSegno}
		}
	}
	if sign == model.NoSign && jump == nil && words != "" {
		if j, found := model.JumpFromName(words); found && j != nil {
			jump = j
		} else if sg, found := model.SignFromName(words); found &&
			(sg == model.Fine || sg == model.ToCoda) {
			sign = sg
		}
	}
	if jump != nil {
		// Where the music goes once it has gone back, which only the words
		// say.
		switch {
		case strings.Contains(words, "fine"):
			jump.Until = model.UntilFine
		case strings.Contains(words, "coda"):
			jump.Until = model.UntilCoda
		}
	}
	return sign, jump, sign != model.NoSign || jump != nil
}

// readGroups turns the part list's groups into groups of staves.
//
// The file groups parts and gscore groups staves, and a part may be written on
// several: staffRange is which staves each part became. A group that holds
// nothing but one part's own staves is that part's brace, which the reading
// already put there, so it is not made twice.
func readGroups(s *model.Score, doc *scorePartwise, staffRange map[string][2]int,
	staves map[string]int, lg *log) {
	type open struct {
		g      partGroup
		before int
	}
	opened := map[string]open{}
	have := map[[2]int]bool{}
	for _, g := range s.Groups {
		have[[2]int{g.First, g.Last}] = true
	}
	sp := doc.PartList.ScoreParts
	for _, at := range doc.PartList.Groups {
		g := at.Group
		num := strings.TrimSpace(g.Number)
		switch strings.ToLower(g.Type) {
		case "start":
			opened[num] = open{g: g, before: at.Before}
		case "stop":
			o, found := opened[num]
			if !found {
				continue
			}
			delete(opened, num)
			if o.before >= at.Before || at.Before > len(sp) {
				continue
			}
			first, ok1 := staffRange[sp[o.before].ID]
			last, ok2 := staffRange[sp[at.Before-1].ID]
			if !ok1 || !ok2 {
				continue
			}
			span := [2]int{first[0], last[1]}
			if span[1] <= span[0] || have[span] {
				continue
			}
			have[span] = true
			sg := model.StaffGroup{
				First: span[0], Last: span[1],
				Name:     strings.TrimSpace(o.g.Name),
				Barlines: o.g.Barline != "" && !strings.EqualFold(o.g.Barline, "no"),
			}
			switch strings.ToLower(strings.TrimSpace(o.g.Symbol)) {
			case "brace":
				sg.Symbol = model.GroupBrace
			case "line", "none", "":
				sg.Symbol = model.GroupLine
			default:
				// A bracket, or the square that is a bracket without the
				// hooks; gscore draws the bracket for both.
				sg.Symbol = model.GroupBracket
			}
			s.Groups = append(s.Groups, sg)
		}
	}
	for num := range opened {
		lg.say("the part group %q is opened and never closed; it was left out", num)
	}
}
