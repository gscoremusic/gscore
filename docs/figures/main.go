/*
 * main.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Command figures draws the musical examples in the user manual.
//
// Each one is written as a few bars of ABC, read by gscore's own reader,
// touched up where ABC has no way to say something (a meter that is not
// printed, a note written on the other staff, a slash for a notehead), and
// engraved by gscore's own engraver. So a picture in the manual is what
// gscore draws, and when the engraver changes the pictures are drawn again
// rather than going stale:
//
//	go run ./docs/figures           # every figure
//	go run ./docs/figures marks     # the ones named
//
// Drawn as gscore's PDF, which carries its fonts, and turned into a PNG by
// pdftoppm (poppler): a PNG of four bars is a few kilobytes and shows the
// same everywhere, GitHub included. Not by way of the SVG, whose font a
// converter is free to ignore in favour of whatever is installed — a
// figure in Petaluma came out in another font's glyphs.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/format"
	_ "github.com/stricaud/gscore/internal/format/abc"
	"github.com/stricaud/gscore/internal/model"
	gpdf "github.com/stricaud/gscore/internal/render/pdf"
)

// figure is one picture: its file, its music, and what is done to either.
type figure struct {
	name string // docs/images/manual-NAME.png
	abc  string
	// width is the line of music, in staff spaces. Short, so that a few
	// bars are drawn at the size they are read at rather than stretched
	// across a page.
	width float64
	// edit changes the music where ABC could not say it.
	edit func(*model.Score)
	// opts changes how it is drawn.
	opts func(*engrave.Options)
}

const out = "docs/images"

// display is how much of a figure's width the manual shows it at, the
// width its img is given: a staff space of twelve points or so beside text
// of sixteen, the size music is read at.
const display = 0.46

func main() {
	want := map[string]bool{}
	for _, a := range os.Args[1:] {
		want[a] = true
	}
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		fail("pdftoppm is needed to turn the drawings into PNGs " +
			"(brew install poppler, or apt install poppler-utils)")
	}
	for _, f := range figures {
		if len(want) > 0 && !want[f.name] {
			continue
		}
		size, err := draw1(f)
		if err != nil {
			fail(f.name + ": " + err.Error())
		}
		fmt.Printf("drew %s, shown at width=\"%d\" height=\"%d\"\n",
			filepath.Join(out, "manual-"+f.name+".png"),
			int(float64(size.X)*display+0.5), int(float64(size.Y)*display+0.5))
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "figures:", msg)
	os.Exit(1)
}

func draw1(f figure) (image.Point, error) {
	s, err := read(f.abc)
	if err != nil {
		return image.Point{}, err
	}
	if f.edit != nil {
		f.edit(s)
	}
	eopt := engrave.DefaultOptions()
	eopt.ShowTitle = false
	eopt.ShowTempoMark = false
	eopt.ShowMeasureNumbers = false
	eopt.WriteAhead = false
	eopt.LineWidth = f.width
	if eopt.LineWidth == 0 {
		eopt.LineWidth = 60
	}
	if f.opts != nil {
		f.opts(&eopt)
	}
	lay := engrave.Engrave(s, eopt)

	// A sheet as wide as the line of music and no wider, and a top margin
	// with no room in it for the mascot, which belongs on a score and not
	// on an example in the middle of a paragraph.
	popt := gpdf.DefaultOptions()
	popt.MarginTop, popt.MarginBottom = 4, 4
	popt.MarginLeft, popt.MarginRight = 12, 12
	popt.PageWidth = eopt.LineWidth*popt.StaffSpace + popt.MarginLeft + popt.MarginRight + 20
	var pic bytes.Buffer
	if err := gpdf.Render(&pic, lay, popt); err != nil {
		return image.Point{}, err
	}
	return writePNG(pic.Bytes(), filepath.Join(out, "manual-"+f.name+".png"))
}

// read is the ABC as gscore reads a file of it.
func read(abc string) (*model.Score, error) {
	imp, err := format.ImporterFor("figure.abc")
	if err != nil {
		return nil, err
	}
	return imp.Import(strings.NewReader(strings.TrimSpace(abc) + "\n"))
}

// writePNG draws the first page of the PDF at a staff space of about
// twenty-six pixels, and cuts the paper down to the music with a margin
// round it. The manual shows it at a little under half that, in its img
// width (see display), so that it stays sharp on a screen of two pixels to
// the point.
func writePNG(pic []byte, path string) (image.Point, error) {
	dir, err := os.MkdirTemp("", "figures")
	if err != nil {
		return image.Point{}, err
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "figure.pdf")
	if err := os.WriteFile(in, pic, 0o644); err != nil {
		return image.Point{}, err
	}
	cmd := exec.Command("pdftoppm", "-png", "-r", "300", "-f", "1", "-l", "1",
		"-singlefile", in, filepath.Join(dir, "figure"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return image.Point{}, fmt.Errorf("pdftoppm: %v: %s", err, stderr.String())
	}
	raw, err := os.ReadFile(filepath.Join(dir, "figure.png"))
	if err != nil {
		return image.Point{}, err
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return image.Point{}, err
	}
	img = trim(img, 24)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return image.Point{}, err
	}
	return img.Bounds().Size(), os.WriteFile(path, b.Bytes(), 0o644)
}

// trim is the picture cut to what is drawn on it, and pad pixels of white
// round that.
func trim(img image.Image, pad int) image.Image {
	r := img.Bounds()
	x0, y0, x1, y1 := r.Max.X, r.Max.Y, r.Min.X, r.Min.Y
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			if cr > 0xf000 && cg > 0xf000 && cb > 0xf000 {
				continue
			}
			x0, y0 = min(x0, x), min(y0, y)
			x1, y1 = max(x1, x+1), max(y1, y+1)
		}
	}
	if x1 <= x0 || y1 <= y0 {
		return img
	}
	w, h := x1-x0+2*pad, y1-y0+2*pad
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src)
	draw.Draw(dst, image.Rect(pad, pad, pad+x1-x0, pad+y1-y0), img, image.Pt(x0, y0), draw.Src)
	return dst
}

// hideMeter keeps the bars and does not print what they are counted in:
// for a row of examples that are not a piece of music.
func hideMeter(o *engrave.Options) { o.HideTimeSignature = true }

// crossAbove writes every note of the staff from middle C up on the staff
// above: what a pianist's left hand does when a figure climbs into the
// right hand's room.
func crossAbove(s *model.Score) {
	for _, m := range s.Parts[1].Measures {
		for _, v := range m.Voices {
			for _, el := range v.Elements {
				switch e := el.(type) {
				case *model.Note:
					if e.Pitch.MIDI() >= 60 {
						e.Cross = model.OnStaffAbove
					}
				case *model.Chord:
					for _, n := range e.Notes {
						if n.Pitch.MIDI() >= 60 {
							n.Cross = model.OnStaffAbove
						}
					}
				}
			}
		}
	}
}

// eachNote calls fn on every note in the named bars of a staff, chords
// included, for the figures that change what the notes look like.
func eachNote(p *model.Part, bars []int, fn func(*model.Note)) {
	for _, b := range bars {
		for _, v := range p.Measures[b].Voices {
			for _, el := range v.Elements {
				switch e := el.(type) {
				case *model.Note:
					fn(e)
				case *model.Chord:
					for _, n := range e.Notes {
						fn(n)
					}
				}
			}
		}
	}
}

var figures = []figure{
	{
		// With the keyboard: the key for each length.
		name: "lengths",
		abc: `
X:1
L:1/4
M:4/4
K:C
c4 | c2 | c3 | c | c3/2 | c/2 | c/4 | c/8 |]
w: 1 2 3 4 5 8 9 0
`,
		opts: hideMeter,
	},
	{
		// An accidental holds to the end of its bar, and is printed once.
		name: "accidentals",
		abc: `
X:1
L:1/4
M:4/4
K:C
_B B =B B | B4 |]
w: B♭ B♭ B♮ B♮ B
`,
		width: 56,
	},
	{
		// The typing bar: 4ce 8fgab.
		name: "typing",
		abc: `
X:1
L:1/4
M:4/4
K:C
C E F/2G/2A/2B/2 |]
w: 4c e 8f g a b
`,
		width: 30,
	},
	{
		// Keep bars to the meter, on: a note that does not fit goes into
		// the next bar whole, and is not cut in two and tied (see spill in
		// internal/app/edit.go).
		name: "meter-on",
		abc: `
X:1
L:1/4
M:4/4
K:C
C D E | F2 G A |]
`,
		width: 36,
	},
	{
		// And off: the bar is as long as what was written in it.
		name: "meter-off",
		abc: `
X:1
L:1/4
M:4/4
K:C
C D E F2 |]
`,
		width: 30,
	},
	{
		// A beamed triplet needs no bracket; one that is not beamed does.
		name: "tuplets",
		abc: `
X:1
L:1/8
M:4/4
K:C
(3cde (3fga (3B2c2d2 |]
`,
		width: 30,
	},
	{
		// The marks with a key of their own, the key under each.
		name: "marks",
		abc: `
X:1
L:1/4
M:4/4
K:C
"^T"c- c "^S"(d e) | "^!"!>!c "^^"!^!c "^,"!.!c "^'"!wedge!c | "^:"!tenuto!c "^<"!crescendo(!d e !crescendo)!f | "^>"!diminuendo(!g f e !diminuendo)!d |]
`,
		width: 80,
	},
	{
		// Slash notation: a bar filled with slashes, its chords kept, and
		// a rhythm in slashes.
		name: "slashes",
		abc: `
X:1
L:1/4
M:4/4
K:C
"C"B "Am"B B B | "F"B3/2 B/2 "G7"B2 |]
`,
		width: 40,
		edit: func(s *model.Score) {
			eachNote(s.Parts[0], []int{0}, func(n *model.Note) {
				n.Head = model.HeadSlash
				n.Stemless = true
			})
			eachNote(s.Parts[0], []int{1}, func(n *model.Note) { n.Head = model.HeadSlash })
		},
	},
	{
		// The shapes a notehead can be drawn in.
		name: "noteheads",
		abc: `
X:1
L:1/4
M:7/4
K:C
B B B B B B B | B B B B B B |]
w: cross circled~cross plus circled square triangle triangle~down diamond struck back~struck arrow~up arrow~down slash
`,
		width: 72,
		opts:  hideMeter,
		edit: func(s *model.Score) {
			kinds := []model.NoteheadKind{
				model.HeadX, model.HeadCircleX, model.HeadPlus, model.HeadCircled,
				model.HeadSquare, model.HeadTriangle, model.HeadTriangleDown,
				model.HeadDiamond, model.HeadSlashed, model.HeadBackSlashed,
				model.HeadArrowUp, model.HeadArrowDown, model.HeadSlash,
			}
			i := 0
			eachNote(s.Parts[0], []int{0, 1}, func(n *model.Note) {
				if i < len(kinds) {
					n.Head = kinds[i]
				}
				i++
			})
		},
	},
	{
		// Endings for any times through: 1, 3, 5 and 2, 4.
		name: "endings",
		abc: `
X:1
L:1/4
M:4/4
K:C
|: c d e f |[1,3,5 g2 g2 :|[2,4 c4 |]
`,
		width: 50,
	},
	{
		// A left hand that climbs onto the treble staff, beam and all, and
		// a chord split between the hands with one stem.
		name: "crossstaff",
		abc: `
X:1
L:1/8
M:4/4
%%score {RH LH}
K:C
V:RH clef=treble
V:LH clef=bass
[V:RH] e4 d4 | x8 |]
[V:LH] C,G,CE GEC G, | [C,G,EG]4 [D,G,FB]4 |]
`,
		width: 50,
		edit:  crossAbove,
	},
	{
		// Notation and tab, one line of music written down twice.
		name: "tab",
		abc: `
X:1
L:1/8
M:4/4
K:G
G,B,DG BGDB, | A,CEA c2 B2 |]
`,
		width: 50,
		edit: func(s *model.Score) {
			above := 0
			tab, _ := model.TuningNamed("guitar")
			below := s.Parts[0].Clone()
			below.Name = ""
			below.Tab = tab
			below.Measures = nil
			below.MirrorOf = &above
			s.Parts = append(s.Parts, below)
			s.Groups = append(s.Groups, model.StaffGroup{
				First: 0, Last: 1, Symbol: model.GroupLine, Barlines: true,
			})
		},
	},
	{
		// A drum kit: hi-hat over the top line, snare in the third space,
		// bass drum in the bottom space.
		name: "drums",
		abc: `
X:1
L:1/8
M:4/4
K:C
V:1 clef=perc
B B [BD] B B B [BD] B & G,2 z2 G,G, z2 |]
`,
		width: 40,
	},
	{
		// Eight bars in which nobody plays, drawn as they are...
		name: "multirest-off",
		abc: `
X:1
L:1/4
M:4/4
K:C
c4 | z4 | z4 | z4 | z4 | z4 | z4 | c4 |]
`,
		width: 80,
	},
	{
		// ...and counted as one.
		name: "multirest-on",
		abc: `
X:1
L:1/4
M:4/4
K:C
c4 | z4 | z4 | z4 | z4 | z4 | z4 | c4 |]
`,
		width: 40,
		opts:  func(o *engrave.Options) { o.MultiRests = true },
	},
	{
		// The same two bars in Bravura...
		name:  "font-bravura",
		abc:   leadSheet,
		width: 40,
	},
	{
		// ...and in Petaluma, with its chords in Petaluma Script.
		name:  "font-petaluma",
		abc:   leadSheet,
		width: 40,
		opts: func(o *engrave.Options) {
			o.MusicFont, o.ChordFont = "Petaluma", "Petaluma Script"
		},
	},
}

// leadSheet is two bars of a chart, for the fonts.
const leadSheet = `
X:1
L:1/8
M:4/4
K:F
"Fmaj7"A2 c2 "Dm7"d3 c | "Gm7"B2 G2 "C7"E4 |]
`
