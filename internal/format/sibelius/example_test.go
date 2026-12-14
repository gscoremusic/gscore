/*
 * example_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The example of docs/sibelius-format.pdf: the first six bars of "Black and
 * Tan Fantasy" (Bubber Miley and Duke Ellington, 1927), written byte by byte
 * as Sibelius 8.6 to 2020.1 lays a file out, and read back.
 *
 * It is the document's example and its check at once. Every byte the
 * document draws comes from here, and this test fails if the reader stops
 * finding in them what the document says is there. Bytes the reader does not
 * use are written as zeros — the document calls them "not read" — except the
 * tail of a note record, which is written as Sibelius writes it.
 *
 *	SIB_EXAMPLE_OUT=dir go test ./internal/format/sibelius -run Example
 *
 * also writes the file, its unscrambled payload, and where each record the
 * document draws starts (see docs/sibelius/build.sh).
 */

package sibelius

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// bew writes big-endian, and remembers where things were written.
type bew struct {
	bytes.Buffer
	at map[string]int
}

func (w *bew) u8(v int)      { w.WriteByte(byte(v)) }
func (w *bew) u16(v int)     { binary.Write(&w.Buffer, binary.BigEndian, uint16(v)) }
func (w *bew) u32(v uint32)  { binary.Write(&w.Buffer, binary.BigEndian, v) }
func (w *bew) zeros(n int)   { w.Write(make([]byte, n)) }
func (w *bew) str(s string)  { u := utf16be(s); w.u32(uint32(len(u))); w.Write(u) }
func (w *bew) mark(k string) { w.at[k] = w.Len() }

// exNote is one notehead: its staff step (middle C 35) and key.
type exNote struct{ step, midi int }

// exEvent is a note, a chord or a rest of the example: where in the bar,
// its value code, its articulations, and its notes, lowest first.
type exEvent struct {
	pos   int
	code  byte
	artic uint16
	notes []exNote
}

var (
	db4, f4, bb4, db5 = exNote{36, 61}, exNote{38, 65}, exNote{41, 70}, exNote{43, 73}
	eb4, gb4, g4, a4  = exNote{37, 63}, exNote{39, 66}, exNote{39, 67}, exNote{40, 69}
	bb1, f2, bb2      = exNote{20, 34}, exNote{24, 41}, exNote{27, 46}
	eb2, eb3          = exNote{23, 39}, exNote{30, 51}
)

const (
	half, quarter, whole, eighth = 9, 8, 10, 7
	dottedQuarter                = 0x18
	tenuto                       = 0x0010 // Sibelius's articulation 11
)

// The two staves of the piano, bar by bar. A bar with nothing in it holds
// a bar rest, which is an object of its own.
var exampleBars = [2][6][]exEvent{
	{ // the right hand
		{{0, half, 0, nil}, {512, quarter, 0, nil}, {768, quarter, 0, []exNote{f4}}},
		{{0, whole, 0, []exNote{db4, f4, bb4}}},
		{{0, half, 0, []exNote{db4, f4}}, {512, quarter, 0, nil}, {768, quarter, 0, []exNote{db4, f4}}},
		{{0, whole, 0, []exNote{f4, bb4, db5}}},
		{{0, half, 0, []exNote{db4, f4, bb4}}, {512, quarter, 0, nil}, {768, quarter, tenuto, []exNote{db4, f4, bb4}}},
		{{0, half, tenuto, []exNote{eb4, gb4, bb4}}, {512, dottedQuarter, tenuto, []exNote{eb4, gb4, bb4}}, {896, eighth, 0, []exNote{eb4, g4, a4}}},
	},
	{ // the left hand
		nil,
		{{0, quarter, 0, []exNote{bb1, bb2}}, {256, quarter, 0, []exNote{f2}}, {512, quarter, 0, []exNote{bb1, bb2}}, {768, quarter, 0, []exNote{f2}}},
		{{0, quarter, 0, []exNote{bb1, bb2}}, {256, quarter, 0, []exNote{f2}}, {512, quarter, 0, []exNote{bb1, bb2}}, {768, quarter, 0, []exNote{f2}}},
		{{0, quarter, 0, []exNote{bb1, bb2}}, {256, quarter, 0, []exNote{f2}}, {512, quarter, 0, []exNote{bb1, bb2}}, {768, quarter, 0, []exNote{f2}}},
		{{0, quarter, 0, []exNote{bb1, bb2}}, {256, quarter, 0, []exNote{f2}}, {512, quarter, 0, []exNote{bb1, bb2}}, {768, quarter, 0, []exNote{f2}}},
		{{0, quarter, 0, []exNote{eb2, eb3}}, {256, quarter, 0, []exNote{bb2}}, {512, quarter, 0, []exNote{eb2, eb3}}, {768, quarter, 0, []exNote{bb2}}},
	},
}

// noteTail is what Sibelius writes after the last note of a record: 1d 02
// and a run of playback settings, the same in every record seen.
func noteTail() []byte {
	t := make([]byte, 146)
	for _, v := range [][2]int{{0, 0x1d}, {1, 0x02}, {39, 1}, {61, 112}, {87, 2}, {113, 100}, {144, 24}} {
		t[v[0]] = byte(v[1])
	}
	return t
}

// object writes an object's opening, then its body.
func (w *bew) object(typ, pos, voices int, body []byte) {
	w.u8(typ)
	w.u16(pos)
	w.zeros(16) // four offsets: where it was dragged to on the page
	w.u8(voices)
	w.Write(anchor)
	w.u8(0) // not hidden
	w.zeros(18)
	w.Write(bodyMark)
	w.Write(body)
}

func (w *bew) bar(objects int) {
	w.u8(0x18)
	w.zeros(12)
	w.u8(5)
	w.zeros(15)
	w.u32(uint32(objects))
}

func body(write func(b *bew)) []byte {
	b := &bew{at: map[string]int{}}
	write(b)
	return b.Bytes()
}

func noteRestBody(e exEvent) []byte {
	return body(func(b *bew) {
		b.u8(int(e.code))
		b.u8(0) // beaming
		b.u16(int(e.artic))
		b.zeros(3)
		b.u8(len(e.notes))
		for _, n := range e.notes {
			b.u8(0x4b)
			b.u8(0) // flags: not tied
			b.u8(n.step)
			b.u8(2 * n.midi)
			b.u8(0) // the notehead where it belongs
			b.u8(0x22)
			b.zeros(3)
			b.u8(0xff)
			b.u8(n.step)
			b.zeros(12)
		}
		b.Write(noteTail())
	})
}

func textBody(words, style string) []byte {
	return body(func(b *bew) {
		b.u8(0x20)
		b.str(words)
		b.str(style)
		b.zeros(8)
	})
}

// examplePayload is the score, as it is once unscrambled and inflated.
func examplePayload() (*bew, error) {
	w := &bew{at: map[string]int{}}
	w.zeros(16)

	// The score's details, a fixed way after the PDF export name and the
	// paper size.
	w.mark("info")
	w.str("%f - %p.pdf")
	w.zeros(0x4d)
	w.str("A4")
	w.zeros(0x27)
	for _, s := range []string{"Black And Tan Fantasy", "", "Bubber Miley and Duke Ellington", "", "", "", "", "", ""} {
		w.str(s)
	}
	w.zeros(32)

	keyBody := body(func(b *bew) { b.u8(0xfb); b.zeros(18) }) // five flats
	timeBody := body(func(b *bew) {
		b.u8(4)
		b.u8(quarter)
		b.zeros(4)
		b.str(`4\n\4`)
		b.zeros(8)
	})

	// The system staff: the opening meter and key, then a bar record for
	// every bar, with the tempo over the first.
	w.mark("time")
	w.object(tTime, 0xffff, 0x0f, timeBody)
	w.mark("key")
	w.object(tKey, 0xffff, 0x0f, keyBody)
	for i := 0; i < 6; i++ {
		w.mark(fmt.Sprintf("system.bar%d", i+1))
		if i == 0 {
			w.bar(1)
			w.mark("tempo")
			w.object(tSystemText, 0, 0x0f, textBody("Moderato con moto", "text.system.tempo"))
			continue
		}
		w.bar(0)
	}

	for s, staff := range exampleBars {
		// The staff's header stands after the last bar of the staff
		// before it: its clef, its key, and its instrument with its names.
		clef := "clef.treble"
		if s == 1 {
			clef = "clef.bass"
		}
		w.mark(fmt.Sprintf("staff%d.clef", s+1))
		w.object(tClef, endOfBar, 0x0f, body(func(b *bew) { b.str(clef); b.zeros(8) }))
		w.mark(fmt.Sprintf("staff%d.key", s+1))
		w.object(tKey, endOfBar, 0x0f, keyBody)
		w.mark(fmt.Sprintf("staff%d.instrument", s+1))
		w.object(tInstrument, endOfBar, 0x0f, body(func(b *bew) {
			b.u8(0)
			b.str("Piano")
			b.str("text.instrumentname")
			b.str("Pno.")
			b.str("text.instrumentname")
			b.str("instrument.keyboard.piano")
			b.zeros(8)
		}))
		for i, events := range staff {
			w.mark(fmt.Sprintf("staff%d.bar%d", s+1, i+1))
			if len(events) == 0 {
				w.bar(1)
				w.mark(fmt.Sprintf("staff%d.bar%d.rest", s+1, i+1))
				w.object(tBarRest, 0, 0x01, make([]byte, 16))
				continue
			}
			w.bar(len(events))
			for k, e := range events {
				w.mark(fmt.Sprintf("staff%d.bar%d.%d", s+1, i+1, k+1))
				w.object(tNoteRest, e.pos, 0x01, noteRestBody(e))
			}
		}
	}
	w.mark("end")
	w.zeros(16)
	return w, nil
}

// exampleSeed seeds the keystream: the day the piece was first recorded.
const exampleSeed = 0x19270407

// exampleFile is the whole .sib: a directory, and the score chunk it points
// at, scrambled and deflated.
func exampleFile() (file []byte, payload *bew, scrambled []byte) {
	payload, _ = examplePayload()
	var z bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&z, zlib.BestCompression)
	zw.Write(payload.Bytes())
	zw.Close()
	scrambled = append([]byte(nil), z.Bytes()...)
	k := newKeystream(exampleSeed)
	for i := range scrambled {
		scrambled[i] ^= k.next()
	}

	const version = 0x003f0004 // Sibelius 8.6 to 2020.1
	w := &bew{at: map[string]int{}}
	w.Write(magic)
	w.u32(version)
	w.u32(0) // the timestamp
	w.u32(0x30)
	w.u32(1) // one entry
	w.u32(chunkScore)
	at := w.Len() + 4
	w.u32(uint32(at))

	w.Write(magic)
	w.u32(version)
	w.u32(0)
	w.u32(0x3a) // compressed and scrambled
	w.u32(0)
	w.zeros(0x17)
	w.u32(exampleSeed)
	w.zeros(0x23)
	w.u32(0)
	w.mark("stream")
	w.Write(scrambled)
	payload.at["chunk"] = at
	payload.at["stream"] = w.at["stream"]
	return w.Bytes(), payload, scrambled
}

func TestTheDocumentedExampleIsRead(t *testing.T) {
	file, _, _ := exampleFile()
	s, err := Import(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if s.Identity.Title != "Black And Tan Fantasy" || s.Identity.Composer != "Bubber Miley and Duke Ellington" {
		t.Errorf("the score's details are %+v", s.Identity)
	}
	if s.Tempo.Text != "Moderato con moto" {
		t.Errorf("the tempo is %+v", s.Tempo)
	}
	if len(s.Parts) != 2 || len(s.Groups) != 1 || s.Groups[0].Symbol != model.GroupBrace {
		t.Fatalf("%d parts and groups %+v, want a piano's two staves in a brace", len(s.Parts), s.Groups)
	}
	for i, want := range []model.Clef{model.Treble, model.Bass} {
		p := s.Parts[i]
		if p.Name != "Piano" || p.Clef != want || p.Key.Fifths != -5 || p.Time.Beats != 4 || p.Time.BeatValue != 4 {
			t.Errorf("staff %d: %q, clef %v, key %+v, time %+v", i+1, p.Name, p.Clef, p.Key, p.Time)
		}
		if len(p.Measures) != 6 {
			t.Fatalf("staff %d has %d bars, want 6", i+1, len(p.Measures))
		}
		for b, m := range p.Measures {
			var got []string
			for _, el := range m.Voices[0].Elements {
				got = append(got, describeElement(el))
			}
			wantBar := exampleBars[i][b]
			var want []string
			for _, e := range wantBar {
				want = append(want, describeEvent(e))
			}
			if len(wantBar) == 0 {
				want = []string{"rest 1/1"}
			}
			if strings.Join(got, ", ") != strings.Join(want, ", ") {
				t.Errorf("staff %d bar %d: %s, want %s", i+1, b+1, strings.Join(got, ", "), strings.Join(want, ", "))
			}
		}
	}
}

func describeElement(el model.Element) string {
	var keys []int
	tenuto := false
	switch e := el.(type) {
	case *model.Rest:
		return "rest " + e.Dur.String()
	case *model.Note:
		keys = []int{e.Pitch.MIDI()}
		tenuto = has(e.Articulations, model.Tenuto)
	case *model.Chord:
		for _, n := range e.Notes {
			keys = append(keys, n.Pitch.MIDI())
		}
		tenuto = has(e.Articulations, model.Tenuto)
	}
	sort.Ints(keys)
	s := fmt.Sprint(keys, " ", el.Duration())
	if tenuto {
		s += " tenuto"
	}
	return s
}

func has(as []model.Articulation, a model.Articulation) bool {
	for _, x := range as {
		if x == a {
			return true
		}
	}
	return false
}

func describeEvent(e exEvent) string {
	d, _ := noteValue(e.code)
	if len(e.notes) == 0 {
		return "rest " + d.String()
	}
	var keys []int
	for _, n := range e.notes {
		keys = append(keys, n.midi)
	}
	s := fmt.Sprint(keys, " ", d)
	if e.artic&tenuto != 0 {
		s += " tenuto"
	}
	return s
}

// TestWriteTheExample writes the example out for the document to draw.
func TestWriteTheExample(t *testing.T) {
	out := os.Getenv("SIB_EXAMPLE_OUT")
	if out == "" {
		t.Skip("SIB_EXAMPLE_OUT is not set")
	}
	file, payload, scrambled := exampleFile()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(out, "black-and-tan.sib"), file, 0o644))
	must(os.WriteFile(filepath.Join(out, "black-and-tan.payload"), payload.Bytes(), 0o644))

	// Where each record starts, for posapic's -offset.
	var keys []string
	for k := range payload.at {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&sb, "%s %d\n", k, payload.at[k])
	}
	fmt.Fprintf(&sb, "payload.size %d\nfile.size %d\n", payload.Len(), len(file))
	must(os.WriteFile(filepath.Join(out, "offsets.txt"), []byte(sb.String()), 0o644))

	// Each record of the payload on its own, from where it starts to where
	// the next begins, for a picture of just that record: nothing in a
	// record says how long it is.
	must(os.MkdirAll(filepath.Join(out, "rec"), 0o755))
	type rec struct {
		name string
		at   int
	}
	var recs []rec
	for k, v := range payload.at {
		if k != "chunk" && k != "stream" {
			recs = append(recs, rec{k, v})
		}
	}
	sort.Slice(recs, func(i, j int) bool { return recs[i].at < recs[j].at })
	for i, r := range recs {
		end := payload.Len()
		if i+1 < len(recs) {
			end = recs[i+1].at
		}
		must(os.WriteFile(filepath.Join(out, "rec", r.name+".bin"), payload.Bytes()[r.at:end], 0o644))
	}

	// The payload as a column of its parts, each as tall as it is long
	// (with a floor, so the small ones can be read), for the map page.
	parts := []struct{ from, to, name string }{
		{"", "info", "not read"},
		{"info", "time", "Score Info: PDF name, paper, 9 strings"},
		{"time", "system.bar1", "system staff: the opening meter and key"},
		{"system.bar1", "staff1.clef", "system staff: 6 bars, the tempo in bar 1"},
		{"staff1.clef", "staff1.bar1", "staff 1's header: clef, key, instrument"},
		{"staff1.bar1", "staff2.clef", "staff 1: 6 bar records and their notes"},
		{"staff2.clef", "staff2.bar1", "staff 2's header: clef, key, instrument"},
		{"staff2.bar1", "end", "staff 2: 6 bar records and their notes"},
		{"end", "", "not read"},
	}
	var m strings.Builder
	y := 0.0
	for i, pt := range parts {
		from, to := payload.at[pt.from], payload.Len()
		if pt.to != "" {
			to = payload.at[pt.to]
		}
		h := max(0.8, float64(to-from)/float64(payload.Len())*15)
		fmt.Fprintf(&m, "\\maprow{%d}{%.2f}{%.2f}{%s}{0x%04x}{0x%04x}{%d}\n", i, y, h, pt.name, from, to, to-from)
		y += h
	}
	must(os.WriteFile(filepath.Join(out, "map.tex"), []byte(m.String()), 0o644))

	// The first bytes of the stream, scrambled, the keystream, and what
	// their exclusive-or gives: the zlib header.
	k := newKeystream(exampleSeed)
	var tex strings.Builder
	row := func(name string, f func(i int) byte) {
		fmt.Fprintf(&tex, "%s", name)
		for i := 0; i < 12; i++ {
			fmt.Fprintf(&tex, " & \\texttt{%02x}", f(i))
		}
		tex.WriteString(" \\\\\n")
	}
	ks := make([]byte, 12)
	for i := range ks {
		ks[i] = k.next()
	}
	tex.WriteString("\\begin{tabular}{@{}l*{12}{c}@{}}\n\\toprule\n")
	row("in the file", func(i int) byte { return scrambled[i] })
	row("keystream", func(i int) byte { return ks[i] })
	row("XOR", func(i int) byte { return scrambled[i] ^ ks[i] })
	tex.WriteString("\\bottomrule\n\\end{tabular}\n")
	must(os.WriteFile(filepath.Join(out, "keystream.tex"), []byte(tex.String()), 0o644))
}
