/*
 * slashes_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package powertab

import (
	"bytes"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// strummed is a file of two bars, the second in three-four: rhythm slashes
// under a D the file has a diagram for and an E it has none for, a single
// note among them, two guitars taking turns on the one staff, and a section
// name placed freely on the page across the barline.
func strummed() []byte {
	w := &ptw{}
	w.WriteString("ptab")
	w.u16(4)
	w.u8(0)
	w.u8(0)
	w.str("Strummed")
	w.str("The Band")
	w.u8(3)
	w.u8(1) // traditional
	for i := 0; i < 7; i++ {
		w.str("")
	}

	guitar := func(n int, name string) func() {
		return func() {
			w.u8(n)
			w.str(name)
			w.u8(29)
			w.u8(104)
			w.u8(64)
			w.u32(0)
			w.u8(0)
			w.str("Standard")
			w.u8(0)
			w.u8(6)
			for _, m := range []int{64, 59, 55, 50, 45, 40} {
				w.u8(m)
			}
		}
	}
	d := 1<<12 | 2<<8 | 1<<4 | 2 // D, over D
	e := 1<<12 | 4<<8 | 1<<4 | 4 // E, over E
	chord := func(key, extra int) {
		w.u16(key)
		w.u8(0)
		w.u16(0)
		w.u8(extra)
	}
	diagram := func(extra int, frets ...int) func() {
		return func() {
			chord(d, extra)
			w.u8(0)
			w.u8(len(frets))
			for _, f := range frets {
				w.u8(f)
			}
		}
	}

	w.list("CGuitar", guitar(0, "Clean"), guitar(1, "Dirty"))
	// The D named plainly, and a D up the neck named with its place: the
	// plain name is the one the chord over the slashes has.
	w.list("CChordDiagram",
		diagram(0, 2, 3, 2, 0, fretMuted, fretMuted),
		diagram(5, fretMuted, fretMuted, 7, 7, 5, fretMuted))
	w.list("CFloatingText", func() {
		w.str("Verse:")
		// The system starts at 50; its barline at position 5 is drawn 161
		// into it, past the clef and the meter.
		for _, v := range []int{200, 30, 240, 45} {
			w.u32(uint32(v))
		}
		w.u8(0)
		w.font()
	})
	guitarIn := func(pos, slashes, guitars int) func() {
		return func() {
			w.u16(0)
			w.u8(0)
			w.u8(pos)
			w.u8(slashes)
			w.u8(guitars)
		}
	}
	w.list("CGuitarIn", guitarIn(0, 2, 1), guitarIn(6, 0, 2))
	w.u16(0) // tempos
	w.u16(0) // dynamics
	w.u16(0) // endings
	w.list("CSystem", func() {
		for _, v := range []int{50, 20, 800, 220} {
			w.u32(uint32(v))
		}
		w.u8(0)
		w.u8(20) // the spacing
		w.u8(0)
		w.u8(0)
		w.u8(0)
		w.barline(0, barSingle, 0, 0, meter(4, 4), 0x7f, "")
		w.u16(0) // directions
		w.list("CChordText",
			func() { w.u8(1); chord(d, 0) },
			func() { w.u8(4); chord(e, 0) })
		quarter := uint32(2 << 21)
		slash := func(pos int, data uint32) func() {
			return func() { w.u8(pos); w.u8(0); w.u32(data) }
		}
		w.list("CRhythmSlash",
			slash(1, quarter),
			slash(2, quarter|slashTied),
			slash(3, quarter|slashSingleNote|1<<24|3<<27), // the B string, third fret
			slash(4, quarter),
			slash(6, slashRest)) // a whole rest
		w.list("CStaff", func() {
			w.u8(0x06)
			w.u32(0)
			w.list("CPosition",
				func() { w.position(1, 4, 0, ptNote{0, 0, 0}) },
				func() { w.position(2, 4, 0, ptNote{0, 1, 0}) },
				func() { w.position(3, 4, 0, ptNote{0, 2, 0}) },
				func() { w.position(4, 4, 0, ptNote{0, 3, 0}) },
				func() { w.position(6, 1, posRest) },
			)
			w.u16(0)
		})
		w.list("CMusicBar", func() { w.barline(5, barSingle, 0, 0, meter(3, 4), 0x7f, "") })
	})
	w.emptyScore()
	for i := 0; i < 3; i++ {
		w.font()
	}
	w.Write(make([]byte, 12))
	return w.Bytes()
}

func TestRhythmSlashesAreReadAsTheirChords(t *testing.T) {
	d, err := parse(strummed())
	if err != nil || d.trailing != 12 {
		t.Fatalf("%v, %d bytes left over", err, d.trailing)
	}
	s, err := Import(bytes.NewReader(strummed()))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Parts) != 2 {
		t.Fatalf("%d parts, want the slashes and the staff", len(s.Parts))
	}
	rhythm, gtr := s.Parts[0], s.Parts[1]
	if rhythm.Name != "Dirty" {
		t.Errorf("the slashes are called %q, want the guitar that plays them", rhythm.Name)
	}
	one := rhythm.Measures[0].Voices[0].Elements
	if len(one) != 4 {
		t.Fatalf("%d slashes in the first bar, want 4", len(one))
	}
	c, ok := one[0].(*model.Chord)
	if !ok || len(c.Notes) != 4 {
		t.Fatalf("the first slash is %+v, want the D of the diagram named plainly", one[0])
	}
	for i, want := range []struct{ str, fret int }{{4, 0}, {3, 2}, {2, 3}, {1, 2}} {
		if n := c.Notes[i]; n.String != want.str || n.Fret != want.fret {
			t.Errorf("note %d of the D is string %d fret %d, want %d %d", i, n.String, n.Fret, want.str, want.fret)
		}
	}
	if c.Chord == nil || c.Chord.String() != "D" {
		t.Errorf("the chord name is %+v", c.Chord)
	}
	if tied, ok := one[1].(*model.Chord); !ok || !tied.Notes[0].TieStop {
		t.Errorf("the second slash is %+v, want the D tied over", one[1])
	}
	if n, ok := one[2].(*model.Note); !ok || n.String != 2 || n.Fret != 3 {
		t.Errorf("the third slash is %+v, want the one note it names", one[2])
	}
	if n, ok := one[3].(*model.Note); !ok || n.Head != model.HeadSlash {
		t.Errorf("the fourth slash is %+v, want a slash: there is no diagram for E", one[3])
	}

	// The second bar is in three-four, and its whole rest is the bar's.
	for _, p := range s.Parts {
		r, ok := p.Measures[1].Voices[0].Elements[0].(*model.Rest)
		if !ok || r.Dur.Cmp(model.Duration{Num: 3, Den: 4}) != 0 {
			t.Errorf("%s: the second bar is %+v, want a rest of three quarters", p.Name, p.Measures[1].Voices[0].Elements)
		}
	}

	// Two guitars take turns on the staff, so it is named for its place
	// and each is named where it comes in.
	if gtr.Name != "Gtr. 1" {
		t.Errorf("the staff is called %q", gtr.Name)
	}
	texts := func(el model.Element) []string {
		var out []string
		for _, t := range marksOf(el).Texts {
			out = append(out, t.Text)
		}
		return out
	}
	if got := texts(gtr.Measures[0].Voices[0].Elements[0]); len(got) != 1 || got[0] != "Clean" {
		t.Errorf("the first guitar in is %q", got)
	}
	if got := texts(gtr.Measures[1].Voices[0].Elements[0]); len(got) != 1 || got[0] != "Dirty" {
		t.Errorf("the second guitar in is %q", got)
	}

	// The section name runs across the barline, and names the bar after it.
	if got := texts(rhythm.Measures[1].Voices[0].Elements[0]); len(got) != 1 || got[0] != "Verse:" {
		t.Errorf("the second bar's slashes carry %q, want the section name", got)
	}
}
