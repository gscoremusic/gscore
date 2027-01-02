/*
 * clone.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package model

// Taking a copy of a score.
//
// This is what undo is built on. The alternative — recording each edit and
// knowing how to reverse it — needs every command to carry its own inverse,
// and the first one that gets it slightly wrong corrupts the score in a way
// nobody notices until they save. A copy cannot be slightly wrong.
//
// It is only expensive in the sense that it is proportional to the score,
// which for the largest thing anyone edits here is some tens of thousands of
// small structures. A person pressing a key cannot tell.
//
// The one rule: every pointer reachable from a Score has to be copied, or the
// copy and the original share something and editing one changes the other.
// CloneTest in the tests walks a fully populated score to check exactly that.

// Clone returns a deep copy of the score, sharing nothing with it.
//
// It starts from a copy of the whole struct and then replaces the fields
// that hold a reference, rather than listing the fields to bring along.
// Listed, the list goes out of date: it was missing the paper size, the
// rehearsal-mark style and the cursor, and since undo takes a copy before
// every edit and puts it back afterwards, one press of undo set a score
// printed on letter paper back to A4 and its rehearsal marks back to
// letters. Nothing said so — the music was right and the page was not.
//
// A field added to Score now comes along by itself. Only a field holding a
// slice, a map or a pointer needs a line here, and a field that needs one
// and does not have one is caught by the tests below, which compare a
// fully populated score with its copy and then walk both for anything they
// share.
func (s *Score) Clone() *Score {
	if s == nil {
		return nil
	}
	c := *s
	out := &c
	out.Identity = s.Identity.Clone()
	out.Groups = append([]StaffGroup(nil), s.Groups...)
	// The pictures printed around the music: the cover page and the block
	// at the foot of the last page. Bytes, so they are copied rather than
	// pointed at.
	out.Cover = s.Cover.Clone()
	out.Stamp = s.Stamp.Clone()
	if s.Cursor != nil {
		cur := *s.Cursor
		out.Cursor = &cur
	}
	// The scripts come too. Undo restores one of these, and a score that
	// forgot its scripts every time somebody pressed Ctrl-Z would lose the
	// thought that made it on the first mistake after writing it down.
	// Unconditionally, because out already holds a copy of the original's
	// slice headers: an append that only ran when the field was set would
	// leave the two sharing the array whenever it was.
	out.Comments = append([]Comment(nil), s.Comments...)
	out.Scripts = append([]Script(nil), s.Scripts...)
	out.Tags = append([]string(nil), s.Tags...)
	// The fonts are files that are never written to, so the list is
	// copied and the files are shared: megabytes copied on every edit for
	// the sake of undo would be megabytes nobody changed.
	out.Fonts = append([]*FontFace(nil), s.Fonts...)
	// And the parts, each of which carries lists of its own.
	out.Sheets = nil
	for _, sh := range s.Sheets {
		out.Sheets = append(out.Sheets, sh.Clone())
	}
	// And so do the engraving settings, for the same reason: a snapshot
	// taken for undo is the whole score, and one that dropped these would
	// put the house style back the first time anything was undone.
	out.Engraving = nil
	if s.Engraving != nil {
		out.Engraving = make(map[string]float64, len(s.Engraving))
		for k, v := range s.Engraving {
			out.Engraving[k] = v
		}
	}
	// The playing plan, which holds lists of its own.
	out.Plan = s.Plan.Clone()
	out.Parts = nil
	for _, p := range s.Parts {
		out.Parts = append(out.Parts, p.Clone())
	}
	return out
}

// Clone returns a deep copy of one part.
//
// It shares nothing, which matters here for the same reason it matters
// everywhere else in this file: undo restores a snapshot, and a sheet whose
// list of staves was shared with the snapshot would have its staves changed
// by the edit that was supposed to have been undone.
func (sh Sheet) Clone() Sheet {
	out := sh
	if sh.Staves != nil {
		out.Staves = append([]int(nil), sh.Staves...)
	}
	if sh.Breaks != nil {
		out.Breaks = append([]int(nil), sh.Breaks...)
	}
	if sh.Pages != nil {
		out.Pages = append([]PageRuleAt(nil), sh.Pages...)
	}
	if sh.Page != nil {
		pg := *sh.Page
		out.Page = &pg
	}
	if sh.Cues != nil {
		out.Cues = append([]Cue(nil), sh.Cues...)
	}
	if sh.Engraving != nil {
		out.Engraving = make(map[string]float64, len(sh.Engraving))
		for k, v := range sh.Engraving {
			out.Engraving[k] = v
		}
	}
	return out
}

// Clone returns a deep copy of one staff.
func (p *Part) Clone() *Part {
	if p == nil {
		return nil
	}
	out := *p
	// Its own: a meter changed on the staff must not change it in the copy
	// that undo is holding.
	out.Meters = append([]StaffMeter(nil), p.Meters...)
	out.Measures = make([]*Measure, len(p.Measures))
	for i, m := range p.Measures {
		out.Measures[i] = m.Clone()
	}
	return &out
}

// Clone returns a deep copy of one bar.
func (m *Measure) Clone() *Measure {
	if m == nil {
		return nil
	}
	out := *m
	if m.Pages != nil {
		r := *m.Pages
		out.Pages = &r
	}
	if m.Key != nil {
		k := *m.Key
		out.Key = &k
	}
	if m.Clef != nil {
		c := *m.Clef
		out.Clef = &c
	}
	if m.Time != nil {
		t := *m.Time
		out.Time = &t
	}
	if m.Tempo != nil {
		t := *m.Tempo
		out.Tempo = &t
	}
	if m.Ending != nil {
		e := *m.Ending
		if m.Ending.Numbers != nil {
			e.Numbers = append([]int(nil), m.Ending.Numbers...)
		}
		out.Ending = &e
	}
	if m.NumberFrom != nil {
		n := *m.NumberFrom
		out.NumberFrom = &n
	}
	if m.Jump != nil {
		j := *m.Jump
		out.Jump = &j
	}
	if m.Drawings != nil {
		out.Drawings = make([]Drawing, len(m.Drawings))
		for i, d := range m.Drawings {
			out.Drawings[i] = d.Clone()
		}
	}
	out.Voices = make([]*Voice, len(m.Voices))
	for i, v := range m.Voices {
		out.Voices[i] = v.Clone()
	}
	return &out
}

// Clone returns a deep copy of one voice.
func (v *Voice) Clone() *Voice {
	if v == nil {
		return nil
	}
	out := &Voice{}
	if v.Elements != nil {
		out.Elements = make([]Element, len(v.Elements))
		for i, el := range v.Elements {
			out.Elements[i] = CloneElement(el)
		}
	}
	return out
}

// CloneElement copies a note, rest, chord or symbol.
func CloneElement(el Element) Element {
	switch e := el.(type) {
	case *Note:
		n := *e
		n.Marks = CloneMarks(e.Marks)
		return &n
	case *Rest:
		r := *e
		r.Marks = CloneMarks(e.Marks)
		return &r
	case *Chord:
		c := *e
		c.Marks = CloneMarks(e.Marks)
		c.Notes = make([]*Note, len(e.Notes))
		for i, n := range e.Notes {
			cn := *n
			cn.Marks = CloneMarks(n.Marks)
			c.Notes[i] = &cn
		}
		return &c
	case *SymbolElement:
		sy := *e
		return &sy
	}
	return el
}

// CloneMarks copies everything written on an element.
func CloneMarks(m Marks) Marks {
	out := m
	if m.Articulations != nil {
		out.Articulations = append([]Articulation(nil), m.Articulations...)
	}
	if m.ArticulationPlace != nil {
		out.ArticulationPlace = append([]Placement(nil), m.ArticulationPlace...)
	}
	if m.Techniques != nil {
		out.Techniques = append([]Technique(nil), m.Techniques...)
	}
	if m.Symbols != nil {
		out.Symbols = append([]SymbolMark(nil), m.Symbols...)
	}
	if m.Lyrics != nil {
		out.Lyrics = append([]Lyric(nil), m.Lyrics...)
	}
	if m.Figures != nil {
		out.Figures = make([]FiguredBass, len(m.Figures))
		for i, f := range m.Figures {
			f.Figures = append([]Figure(nil), f.Figures...)
			out.Figures[i] = f
		}
	}
	if m.Texts != nil {
		out.Texts = append([]TextMark(nil), m.Texts...)
		// The words come with the copy; how they are set is a slice and
		// does not.
		for i := range out.Texts {
			if r := out.Texts[i].Runs; r != nil {
				out.Texts[i].Runs = append([]Span(nil), r...)
			}
		}
	}
	if m.Tuplet != nil {
		t := *m.Tuplet
		// And the group it is inside, which is its own copy too.
		for in := &t; in.Outer != nil; in = in.Outer {
			o := *in.Outer
			in.Outer = &o
		}
		out.Tuplet = &t
	}
	if m.Tremolo != nil {
		tr := *m.Tremolo
		out.Tremolo = &tr
	}
	if m.Hairpin != nil {
		h := *m.Hairpin
		out.Hairpin = &h
	}
	if m.Octave != nil {
		o := *m.Octave
		out.Octave = &o
	}
	if m.Trill != nil {
		t := *m.Trill
		out.Trill = &t
	}
	if m.Arpeggio != nil {
		a := *m.Arpeggio
		out.Arpeggio = &a
	}
	if m.Glissando != nil {
		g := *m.Glissando
		out.Glissando = &g
	}
	if m.Pedal != nil {
		p := *m.Pedal
		out.Pedal = &p
	}
	if m.Fingering != nil {
		out.Fingering = append([]string(nil), m.Fingering...)
	}
	if m.Chord != nil {
		c := *m.Chord
		if m.Chord.Frame != nil {
			f := *m.Chord.Frame
			if m.Chord.Frame.Frets != nil {
				f.Frets = append([]int(nil), m.Chord.Frame.Frets...)
			}
			if m.Chord.Frame.Fingers != nil {
				f.Fingers = append([]int(nil), m.Chord.Frame.Fingers...)
			}
			c.Frame = &f
		}
		out.Chord = &c
	}
	if m.Grace != nil {
		g := *m.Grace
		g.Notes = make([]*Note, len(m.Grace.Notes))
		for i, n := range m.Grace.Notes {
			cn := *n
			cn.Marks = CloneMarks(n.Marks)
			g.Notes[i] = &cn
		}
		out.Grace = &g
	}
	return out
}
