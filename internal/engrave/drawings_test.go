/*
 * drawings_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"math"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

func twoBars(d ...model.Drawing) *model.Score {
	q := model.Duration{Num: 1, Den: 1}
	s := model.NewScore()
	bar := func() *model.Measure {
		n := &model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 5}, Dur: q}
		return &model.Measure{Voices: []*model.Voice{{Elements: []model.Element{n}}}}
	}
	s.Parts[0].Measures = []*model.Measure{bar(), bar()}
	s.Parts[0].Measures[0].Drawings = d
	return s
}

func hitOf(lay *Layout, m int) Hit {
	for _, h := range lay.Hits {
		if h.Part == 0 && h.Measure == m {
			return h
		}
	}
	return Hit{}
}

// A line drawn from the middle of one bar to the middle of the next joins
// those two places, read off the bars where they landed.
func TestALineIsMeasuredFromTheBars(t *testing.T) {
	s := twoBars(model.Drawing{Shape: model.DrawLine,
		Points: []model.DrawPoint{{X: 0.5, Y: -2}, {X: 1.5, Y: 6}}})
	lay := Engrave(s, DefaultOptions())
	if len(lay.Shapes) != 1 {
		t.Fatalf("%d shapes, want 1", len(lay.Shapes))
	}
	sh := lay.Shapes[0]
	one, two := hitOf(lay, 0), hitOf(lay, 1)
	// The second bar runs from the barline the first ends with.
	want := []float64{(one.XMin + one.XMax) / 2, (one.XMax + two.XMax) / 2}
	for i, x := range want {
		if math.Abs(sh.X[i]-x) > 1e-9 {
			t.Errorf("point %d at x %.2f, want %.2f", i, sh.X[i], x)
		}
	}
	if sh.Y[0] != one.StaffTop-2 || sh.Y[1] != one.StaffTop+6 || sh.ID != "0:0:0" {
		t.Errorf("y %v, id %q", sh.Y, sh.ID)
	}
}

// An arrow is a line and a filled head; the line stops short of the tip so
// a heavy pen does not show either side of the point.
func TestAnArrowHasAHead(t *testing.T) {
	s := twoBars(model.Drawing{Shape: model.DrawLine, ArrowEnd: true, Thick: true,
		Points: []model.DrawPoint{{X: 0.1, Y: -2}, {X: 0.9, Y: -2}}})
	lay := Engrave(s, DefaultOptions())
	if len(lay.Shapes) != 2 {
		t.Fatalf("%d shapes, want the head and the line", len(lay.Shapes))
	}
	head, line := lay.Shapes[0], lay.Shapes[1]
	if head.Fill == "" || head.Thickness != 0 || !head.Closed {
		t.Errorf("the head is %+v", head)
	}
	if line.X[1] >= head.X[0] {
		t.Errorf("the line runs to %.2f, past the head's base, the tip being at %.2f", line.X[1], head.X[0])
	}
}

// A hatched ellipse is its outline and lines inside it, every one of them
// inside the box the ellipse was drawn in.
func TestHatchingStaysInside(t *testing.T) {
	s := twoBars(model.Drawing{Shape: model.DrawEllipse, Fill: model.FillHatched,
		Points: []model.DrawPoint{{X: 0, Y: -1}, {X: 1, Y: 5}}})
	lay := Engrave(s, DefaultOptions())
	one := hitOf(lay, 0)
	hatches := 0
	for _, sh := range lay.Shapes {
		if !sh.Closed {
			hatches++
			for i := range sh.X {
				if sh.X[i] < one.XMin-1e-6 || sh.X[i] > one.XMax+1e-6 ||
					sh.Y[i] < one.StaffTop-1-1e-6 || sh.Y[i] > one.StaffTop+5+1e-6 {
					t.Fatalf("a hatching line reaches (%.2f, %.2f), outside the ellipse's box", sh.X[i], sh.Y[i])
				}
			}
		}
	}
	if hatches < 3 {
		t.Errorf("%d hatching lines", hatches)
	}
}

// A drawing that runs off the end of the line is carried on past the last
// bar on it at its own bar's width, rather than reaching back to the start
// of the next line.
func TestAPointPastTheLineIsCarriedOn(t *testing.T) {
	home := Hit{Part: 0, Measure: 0, XMin: 10, XMax: 30, StaffTop: 5}
	bars := map[[2]int]Hit{{0, 0}: home, {0, 1}: {XMin: 32, XMax: 40, StaffTop: 5},
		{0, 2}: {XMin: 2, XMax: 20, StaffTop: 40}}
	for _, c := range []struct{ x, want float64 }{
		{0.5, 20}, {1.5, 35}, {2, 40}, {2.5, 50}, {-0.5, 0},
	} {
		if got := barX(bars, home, 0, 0, c.x); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("at %.1f bars: %.2f, want %.2f", c.x, got, c.want)
		}
	}
}

// A shape this version does not know is left out, not drawn as another.
func TestAnUnknownShapeIsNotDrawn(t *testing.T) {
	s := twoBars(model.Drawing{Shape: "spiral", Points: []model.DrawPoint{{X: 0}, {X: 1}}})
	if lay := Engrave(s, DefaultOptions()); len(lay.Shapes) != 0 {
		t.Errorf("%d shapes drawn", len(lay.Shapes))
	}
}

// Every kind of fill stays inside its shape, goes under the music, and is
// as see-through as it was asked to be.
func TestEveryFillStaysInside(t *testing.T) {
	for _, f := range []model.DrawFill{model.FillSolid, model.FillHatched, model.FillCrossed, model.FillDotted} {
		s := twoBars(model.Drawing{Shape: model.DrawRect, Fill: f, FillColour: "#ffcc00", Transparency: 0.6,
			Points: []model.DrawPoint{{X: 0.1, Y: -1}, {X: 0.9, Y: 5}}})
		lay := Engrave(s, DefaultOptions())
		one := hitOf(lay, 0)
		x0, x1 := one.XMin+0.1*(one.XMax-one.XMin), one.XMin+0.9*(one.XMax-one.XMin)
		under := 0
		for _, sh := range lay.Shapes {
			if !sh.Beneath {
				if sh.Transparency != 0 {
					t.Errorf("%s: the outline is see-through", f)
				}
				continue
			}
			under++
			if sh.Transparency != 0.6 || (sh.Fill != "#ffcc00" && sh.Colour != "#ffcc00") {
				t.Errorf("%s: a piece of the fill is %+v", f, sh)
			}
			for i := range sh.X {
				if sh.X[i] < x0-0.1 || sh.X[i] > x1+0.1 || sh.Y[i] < one.StaffTop-1.1 || sh.Y[i] > one.StaffTop+5.1 {
					t.Fatalf("%s reaches (%.2f, %.2f), outside the rectangle", f, sh.X[i], sh.Y[i])
				}
			}
		}
		if under == 0 || (f != model.FillSolid && under < 4) {
			t.Errorf("%s: %d pieces of fill", f, under)
		}
	}
}

// A drawing run on past the last bar into the blank one the editor draws
// after it is measured by that blank bar, as it was drawn over it.
func TestADrawingRunsOnIntoTheBlankBar(t *testing.T) {
	q := model.Duration{Num: 1, Den: 1}
	s := model.NewScore()
	n := &model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 5}, Dur: q}
	s.Parts[0].Measures = []*model.Measure{{Voices: []*model.Voice{{Elements: []model.Element{n}}}}}
	s.Parts[0].Measures[0].Drawings = []model.Drawing{{Shape: model.DrawLine,
		Points: []model.DrawPoint{{X: 0.5, Y: -2}, {X: 1.5, Y: -2}}}}
	opt := DefaultOptions()
	opt.Mode = Strip
	lay := Engrave(s, opt)
	var one, blank Hit
	for _, h := range lay.Hits {
		if h.Ahead {
			blank = h
		} else if h.Measure == 0 {
			one = h
		}
	}
	if !blank.Ahead {
		t.Fatal("no blank bar was drawn")
	}
	if len(lay.Shapes) != 1 {
		t.Fatalf("%d shapes", len(lay.Shapes))
	}
	if want := (one.XMax + blank.XMax) / 2; math.Abs(lay.Shapes[0].X[1]-want) > 1e-9 {
		t.Errorf("the end is at %.2f, want %.2f, the middle of the blank bar", lay.Shapes[0].X[1], want)
	}
}

// A filled wedge is the triangle between its lines, and with no line it is
// only that: the soft grey wedge of a swell.
func TestAFilledWedgeIsATriangle(t *testing.T) {
	s := twoBars(model.Drawing{Shape: model.DrawWedge, Fill: model.FillSolid, FillColour: "#999999",
		Stroke: model.StrokeNone, Points: []model.DrawPoint{{X: 0.1, Y: 2}, {X: 0.9, Y: 2}}})
	lay := Engrave(s, DefaultOptions())
	if len(lay.Shapes) != 1 {
		t.Fatalf("%d shapes, want the fill alone", len(lay.Shapes))
	}
	if sh := lay.Shapes[0]; !sh.Closed || len(sh.X) != 3 || sh.Fill != "#999999" || sh.Thickness != 0 {
		t.Errorf("the wedge is %+v", sh)
	}
}

// A whole line that swells is drawn as a pen draws one: a shape filled in
// the ink, narrow at both ends and wide in the middle.
func TestASwellingLineIsAPenStroke(t *testing.T) {
	s := twoBars(model.Drawing{Shape: model.DrawLine, Taper: model.TaperSwell, Thick: true,
		Points: []model.DrawPoint{{X: 0, Y: 2}, {X: 1, Y: 2}}})
	lay := Engrave(s, DefaultOptions())
	if len(lay.Shapes) != 1 {
		t.Fatalf("%d shapes", len(lay.Shapes))
	}
	sh := lay.Shapes[0]
	if !sh.Closed || sh.Fill == "" || sh.Thickness != 0 {
		t.Fatalf("the stroke is %+v", sh)
	}
	// The line is level, so how wide it is at each end and in the middle is
	// how far apart the two sides are there.
	n := len(sh.Y) / 2
	width := func(i int) float64 { return math.Abs(sh.Y[i] - sh.Y[len(sh.Y)-1-i]) }
	if w0, wm := width(0), width(n/2); w0 > 0.1 || wm < 0.7 {
		t.Errorf("%.2f wide at the end and %.2f in the middle", w0, wm)
	}
}

// A wave that grows swings further at its end than at its start.
func TestAGrowingWaveOpensOut(t *testing.T) {
	s := twoBars(model.Drawing{Shape: model.DrawLine, Stroke: model.StrokeWavy, Taper: model.TaperGrow,
		Points: []model.DrawPoint{{X: 0, Y: 2}, {X: 2, Y: 2}}})
	lay := Engrave(s, DefaultOptions())
	if len(lay.Shapes) != 1 {
		t.Fatalf("%d shapes", len(lay.Shapes))
	}
	sh := lay.Shapes[0]
	mid := sh.Y[0]
	swing := func(from, to int) float64 {
		m := 0.0
		for _, y := range sh.Y[from:to] {
			m = math.Max(m, math.Abs(y-mid))
		}
		return m
	}
	n := len(sh.Y)
	if a, b := swing(0, n/5), swing(4*n/5, n); b < 3*a || b < 0.4 {
		t.Errorf("swings %.2f at the start and %.2f at the end", a, b)
	}
}

// A drawing in the margin is measured from where the staff's lines begin,
// in staff spaces, and not in bars: a box beside the staff stays the size
// it was drawn and where it was drawn when notes are written into the
// first bar and widen it.
func TestADrawingInTheMarginIsMeasuredFromTheStaff(t *testing.T) {
	box := model.Drawing{Shape: model.DrawRect, Margin: true,
		Points: []model.DrawPoint{{X: -9, Y: -1}, {X: -3, Y: 3}}}
	arrow := model.Drawing{Shape: model.DrawLine, Margin: true, ArrowEnd: true,
		Points: []model.DrawPoint{{X: -3, Y: 1}, {X: -0.5, Y: 2}}}
	s := twoBars(box, arrow)
	lay := Engrave(s, DefaultOptions())
	home := hitOf(lay, 0)
	if home.StaffLeft <= 0 || home.StaffLeft > home.XMin {
		t.Fatalf("the staff begins at %.2f, its first bar at %.2f", home.StaffLeft, home.XMin)
	}
	edges := func(lay *Layout, id string) (lo, hi float64) {
		lo, hi = math.Inf(1), math.Inf(-1)
		for _, sh := range lay.Shapes {
			if sh.ID != id {
				continue
			}
			for _, x := range sh.X {
				lo, hi = math.Min(lo, x), math.Max(hi, x)
			}
		}
		return lo, hi
	}
	lo, hi := edges(lay, "0:0:0")
	if math.Abs(lo-(home.StaffLeft-9)) > 1e-9 || math.Abs(hi-(home.StaffLeft-3)) > 1e-9 {
		t.Errorf("the box runs %.2f to %.2f, want %.2f to %.2f",
			lo, hi, home.StaffLeft-9, home.StaffLeft-3)
	}
	if _, tip := edges(lay, "0:0:1"); tip >= home.StaffLeft {
		t.Errorf("the arrow ends at %.2f, past where the staff begins at %.2f", tip, home.StaffLeft)
	}

	// Sixteen notes in the first bar make it wider; the box does not move.
	sx := model.Duration{Num: 1, Den: 16}
	var many []model.Element
	for i := 0; i < 16; i++ {
		many = append(many, &model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 5}, Dur: sx})
	}
	s.Parts[0].Measures[0].Voices[0].Elements = many
	wide := Engrave(s, DefaultOptions())
	if w := hitOf(wide, 0); w.XMax-w.XMin <= home.XMax-home.XMin {
		t.Fatalf("the bar did not widen: %.2f then %.2f", home.XMax-home.XMin, w.XMax-w.XMin)
	}
	lo2, hi2 := edges(wide, "0:0:0")
	left := hitOf(wide, 0).StaffLeft
	if math.Abs((lo2-left)-(lo-home.StaffLeft)) > 1e-9 || math.Abs((hi2-lo2)-(hi-lo)) > 1e-9 {
		t.Errorf("the box moved or changed size: %.2f–%.2f from the staff at %.2f, was %.2f–%.2f from %.2f",
			lo2, hi2, left, lo, hi, home.StaffLeft)
	}
}

// Room asked for to the left of the staves moves every staff in by that
// much and leaves the room blank, and a drawing in the margin goes with
// the staff it is beside.
func TestRoomLeftOfTheStavesMovesThemIn(t *testing.T) {
	box := model.Drawing{Shape: model.DrawRect, Margin: true,
		Points: []model.DrawPoint{{X: -9, Y: -1}, {X: -3, Y: 3}}}
	s := twoBars(box)
	plain := Engrave(s, DefaultOptions())
	opt := DefaultOptions()
	opt.Spacings.LeftRoom = 12
	roomy := Engrave(s, opt)
	was, now := hitOf(plain, 0), hitOf(roomy, 0)
	if math.Abs(now.StaffLeft-was.StaffLeft-12) > 1e-9 || math.Abs(now.XMin-was.XMin-12) > 1e-9 {
		t.Errorf("the staff begins at %.2f and its first bar at %.2f, were %.2f and %.2f: want twelve spaces further in",
			now.StaffLeft, now.XMin, was.StaffLeft, was.XMin)
	}
	if len(plain.Shapes) == 0 || len(roomy.Shapes) != len(plain.Shapes) {
		t.Fatalf("%d shapes, then %d", len(plain.Shapes), len(roomy.Shapes))
	}
	if d := roomy.Shapes[0].X[0] - plain.Shapes[0].X[0]; math.Abs(d-12) > 1e-9 {
		t.Errorf("the box moved %.2f, want twelve with its staff", d)
	}
	// And the score may ask for it itself, by the name a file keeps it under.
	s.Engraving = map[string]float64{"leftRoom": 12}
	if got := hitOf(Engrave(s, DefaultOptions()), 0).StaffLeft; math.Abs(got-now.StaffLeft) > 1e-9 {
		t.Errorf("asked for by the score, the staff begins at %.2f, want %.2f", got, now.StaffLeft)
	}
}

// Words drawn by hand are set a line to a text, each naming the drawing,
// from the corner they were put at; round them is a box that draws nothing,
// for the editor to pick them up by.
func TestWordsAreSetLineByLine(t *testing.T) {
	words := model.Drawing{Shape: model.DrawText, Text: "For drums\nsolo only\n", Size: 1.5,
		Thick: true, Italic: true, Face: model.FontSans, Colour: "#c00",
		Points: []model.DrawPoint{{X: 0.25, Y: -6}}}
	s := twoBars(words)
	lay := Engrave(s, DefaultOptions())
	home := hitOf(lay, 0)
	var lines []Text
	for _, x := range lay.Texts {
		if x.Drawing == "0:0:0" {
			lines = append(lines, x)
		}
	}
	if len(lines) != 2 || lines[0].S != "For drums" || lines[1].S != "solo only" {
		t.Fatalf("set as %+v", lines)
	}
	left := home.XMin + 0.25*(home.XMax-home.XMin)
	for i, l := range lines {
		if math.Abs(l.X-left) > 1e-9 || l.Anchor != "start" || l.Size != 1.5 ||
			!l.Bold || !l.Italic || l.Face != model.FontSans || l.Colour != "#c00" {
			t.Errorf("line %d: %+v", i, l)
		}
	}
	top := home.StaffTop - 6
	if lines[0].Y <= top || lines[0].Y > top+1.5 || math.Abs(lines[1].Y-lines[0].Y-1.5*drawTextLead) > 1e-9 {
		t.Errorf("baselines at %.2f and %.2f, under a top at %.2f", lines[0].Y, lines[1].Y, top)
	}
	var area *Shape
	for i := range lay.Shapes {
		if lay.Shapes[i].ID == "0:0:0" {
			area = &lay.Shapes[i]
		}
	}
	if area == nil || !area.Area || !area.Closed || area.Thickness != 0 || area.Fill != "" {
		t.Fatalf("the box to pick them up by: %+v", area)
	}
	if area.X[0] != left || area.Y[0] != top || area.X[1] <= left || area.Y[2] < lines[1].Y {
		t.Errorf("the box runs %v by %v, round words from %.2f, %.2f", area.X, area.Y, left, top)
	}

	// Ranged right or centred, the lines stay inside the same box.
	for align, anchor := range map[model.DrawAlign]string{model.DrawCentred: "middle", model.DrawRangedRight: "end"} {
		words.Align = align
		lay := Engrave(twoBars(words), DefaultOptions())
		want := (area.X[0] + area.X[1]) / 2
		if align == model.DrawRangedRight {
			want = area.X[1]
		}
		for _, x := range lay.Texts {
			if x.Drawing != "" && (x.Anchor != anchor || math.Abs(x.X-want) > 1e-9) {
				t.Errorf("%s: a line at %.2f from its %s, want %.2f", align, x.X, x.Anchor, want)
			}
		}
	}
}

// Words with nothing in them, or set in a way this version does not know,
// are not a drawing.
func TestWordsThatCannotBeSetAreNotDrawn(t *testing.T) {
	at := []model.DrawPoint{{X: 0.5, Y: -4}}
	for _, d := range []model.Drawing{
		{Shape: model.DrawText, Text: "  \n ", Points: at},
		{Shape: model.DrawText, Text: "a", Points: nil},
		{Shape: model.DrawText, Text: "a", Size: 40, Points: at},
		{Shape: model.DrawText, Text: "a", Face: "wingdings", Points: at},
		{Shape: model.DrawText, Text: "a", Align: "justified", Points: at},
	} {
		if d.Valid() {
			t.Errorf("%+v is taken for a drawing", d)
		}
	}
	if !(model.Drawing{Shape: model.DrawText, Text: "a", Points: at}).Valid() {
		t.Error("one word is not taken for a drawing")
	}
}
