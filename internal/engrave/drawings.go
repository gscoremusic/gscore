/*
 * drawings.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/textmetric"
)

// Drawings made over the music by hand. See model.Drawing.
//
// They are drawn last, once every bar is in place, because a drawing is
// measured from bars: a point is so far along a bar and so far below its
// staff's top line, and an arrow drawn from one bar into the next needs
// both of them to have been put somewhere first.

const (
	drawThin  = 0.14 // the ordinary pen, a little heavier than a staff line
	drawThick = 0.32 // the heavy one
	drawDash  = 0.7  // the dashes of a dashed line
	drawWave  = 1.0  // the length of one wave of a wavy line
	drawSwing = 0.22 // and how far it swings each side
	drawHatch = 0.55 // how far apart the hatching is
	drawDots  = 0.5  // and the dots
	drawDot   = 0.09 // how large a dot is, from its middle

	// A line that changes along its length: as wide as this at its widest,
	// for the thin pen and the thick one, and this narrow at its point.
	drawBrushThin  = 0.45
	drawBrushThick = 0.75
	drawBrushPoint = 0.03
	// A wave that changes swings this far each side at its widest and this
	// far at its narrowest, its waves longer as they are wider.
	drawSwingWide   = 0.6
	drawSwingNarrow = 0.05
)

// drawDrawings draws every bar's drawings, each on the system its bar was
// put on.
func (e *engraver) drawDrawings() {
	var bars map[[2]int]Hit
	for pi, p := range e.score.Parts {
		for mi, m := range p.Measures {
			if m == nil || len(m.Drawings) == 0 {
				continue
			}
			if bars == nil {
				// The blank bar drawn past the end of the music too: it is
				// not a bar of the piece and nothing belongs to it, but a
				// drawing run on into it is measured by it, as the editor
				// measured it when it was drawn there.
				bars = map[[2]int]Hit{}
				for _, h := range e.lay.Hits {
					bars[[2]int{h.Part, h.Measure}] = h
				}
			}
			// A bar that was not drawn — one inside a run of rests drawn
			// as a single bar, a staff left out of this part — has nowhere
			// for its drawings to go.
			home, ok := bars[[2]int{pi, mi}]
			if !ok {
				continue
			}
			place := func(pt model.DrawPoint) (float64, float64) {
				return barX(bars, home, pi, mi, pt.X), home.StaffTop + pt.Y
			}
			// One drawn in the margin is measured from where the staff's
			// lines begin, in staff spaces: see model.Drawing.Margin.
			margin := func(pt model.DrawPoint) (float64, float64) {
				return home.StaffLeft + pt.X, home.StaffTop + pt.Y
			}
			for di, d := range m.Drawings {
				if !d.Valid() {
					continue
				}
				at := place
				if d.Margin {
					at = margin
				}
				e.drawOne(d, at, fmt.Sprintf("%d:%d:%d", pi, mi, di))
			}
		}
	}
}

// barX is where a point so many bars along from the start of the bar home
// falls on the page.
//
// Read off the bar it lands in, so the point keeps its place in the music
// however the bars around it are spaced. A bar runs from the barline before
// it to its own — not from its first note, which is where its box starts —
// and the first bar of a line from where its music begins. A bar that is
// not on the same system — the drawing runs off the end of the line — is
// measured from the last one on it that is, at the width of the bar the
// drawing belongs to.
func barX(bars map[[2]int]Hit, home Hit, part, measure int, x float64) float64 {
	same := func(k int) (Hit, bool) {
		h, ok := bars[[2]int{part, measure + k}]
		return h, ok && math.Abs(h.StaffTop-home.StaffTop) < 0.01
	}
	span := func(k int, h Hit) (float64, float64) {
		if before, ok := same(k - 1); ok && before.XMax <= h.XMin {
			return before.XMax, h.XMax
		}
		return h.XMin, h.XMax
	}
	k := int(math.Floor(x))
	frac := x - float64(k)
	if h, ok := same(k); ok {
		a, b := span(k, h)
		return a + frac*(b-a)
	}
	// The end of the last bar of a line is the start of a bar on the next.
	if frac == 0 {
		if h, ok := same(k - 1); ok {
			return h.XMax
		}
	}
	a, b := span(0, home)
	width := b - a
	step := 1
	if k < 0 {
		step = -1
	}
	last, at := home, 0
	for j := step; j != k; j += step {
		h, ok := same(j)
		if !ok {
			break
		}
		last, at = h, j
	}
	if step > 0 {
		return last.XMax + (x-float64(at+1))*width
	}
	l, _ := span(at, last)
	return l + (x-float64(at))*width
}

// drawOne draws one drawing, its points placed by place.
func (e *engraver) drawOne(d model.Drawing, place func(model.DrawPoint) (float64, float64), id string) {
	pts := make([][2]float64, len(d.Points))
	for i, p := range d.Points {
		pts[i][0], pts[i][1] = place(p)
	}
	if d.Shape == model.DrawText {
		e.drawWords(d, pts[0], id)
		return
	}
	path, closed := outline(d.Shape, pts)
	if len(path) < 2 {
		return
	}
	closed = closed || d.Closed()
	if d.Stroke == model.StrokeWavy {
		path = wave(path, closed, d.Taper, d.Thick)
	}
	pen := drawThin
	if d.Thick {
		pen = drawThick
	}

	// The inside first, so the outline is drawn over its edge.
	if closed && d.Fill != model.FillNone {
		e.fill(d, path, id)
	}

	// No line: the fill is the whole of it.
	if d.Stroke == model.StrokeNone {
		return
	}

	// The heads before the line, which stops where each head begins: run
	// on to the tip, a heavy line is wider there than the point of the
	// head and shows either side of it.
	if !closed && (d.ArrowEnd || d.ArrowStart) {
		path = append([][2]float64(nil), path...)
		if d.ArrowEnd {
			path[len(path)-1] = e.arrowHead(path, false, pen, d.Colour, id)
		}
		if d.ArrowStart {
			path[0] = e.arrowHead(path, true, pen, d.Colour, id)
		}
	}

	// A whole line that changes along its length is drawn as a pen draws
	// one, a shape filled in the ink, rather than as a line of one weight.
	if d.Taper != model.TaperEven && d.Stroke == model.StrokeSolid && !closed {
		brush := drawBrushThin
		if d.Thick {
			brush = drawBrushThick
		}
		if outline := brushStroke(path, d.Taper, brush); outline != nil {
			e.addShape(outline, true, 0, d.Colour, inkOr(d.Colour), id)
			return
		}
	}

	s := e.addShape(path, closed, pen, d.Colour, "", id)
	switch d.Stroke {
	case model.StrokeDashed:
		e.lay.Shapes[s].Dash = drawDash
	case model.StrokeDotted:
		e.lay.Shapes[s].Dotted = true
	}
}

// Words drawn by hand: how far the first line's baseline is below the top
// of the words, and how far apart the lines are, both by the type size.
const (
	drawTextRise = 0.8
	drawTextLead = 1.2
)

// drawWords sets a drawing that is words, its top left corner at at: one
// text to a line, each naming the drawing, and round them all a box that
// draws nothing, for the editor to pick them up by.
func (e *engraver) drawWords(d model.Drawing, at [2]float64, id string) {
	size := d.Size
	if size == 0 {
		size = model.DrawTextSize
	}
	lines := strings.Split(strings.ReplaceAll(d.Text, "\r\n", "\n"), "\n")
	// Blank lines at the end are a Return too many, not a line.
	for len(lines) > 1 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	style := textmetric.Style{Bold: d.Thick, Italic: d.Italic, Family: d.Face}
	wide := 0.0
	for _, line := range lines {
		wide = math.Max(wide, textmetric.Width(line, size, style))
	}
	// Ranged within the width of the longest line, so the words stay
	// where they were put whichever way their lines are ranged.
	x, anchor := at[0], "start"
	switch d.Align {
	case model.DrawCentred:
		x, anchor = at[0]+wide/2, "middle"
	case model.DrawRangedRight:
		x, anchor = at[0]+wide, "end"
	}
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		e.lay.Texts = append(e.lay.Texts, Text{
			S: line, X: x, Y: at[1] + size*(drawTextRise+drawTextLead*float64(i)),
			Size: size, Anchor: anchor, Bold: d.Thick, Italic: d.Italic, Face: d.Face,
			Colour: d.Colour, Drawing: id,
		})
	}
	high := size * (1 + drawTextLead*float64(len(lines)-1))
	box := [][2]float64{at, {at[0] + wide, at[1]}, {at[0] + wide, at[1] + high}, {at[0], at[1] + high}}
	s := e.addShape(box, true, 0, "", "", id)
	e.lay.Shapes[s].Area = true
}

func inkOr(c string) string {
	if c == "" {
		return "#000"
	}
	return c
}

// addShape appends a shape and says where it went.
func (e *engraver) addShape(path [][2]float64, closed bool, pen float64, colour, fill, id string) int {
	s := Shape{Closed: closed, Thickness: pen, Colour: colour, Fill: fill, ID: id}
	s.X = make([]float64, len(path))
	s.Y = make([]float64, len(path))
	for i, p := range path {
		s.X[i], s.Y[i] = p[0], p[1]
	}
	e.lay.Shapes = append(e.lay.Shapes, s)
	return len(e.lay.Shapes) - 1
}

// outline turns a drawing's points into the run of points that draws it,
// and says whether the run closes on itself.
func outline(shape model.DrawShape, p [][2]float64) ([][2]float64, bool) {
	switch shape {
	case model.DrawRect:
		a, b := p[0], p[len(p)-1]
		return [][2]float64{{a[0], a[1]}, {b[0], a[1]}, {b[0], b[1]}, {a[0], b[1]}}, true
	case model.DrawEllipse:
		a, b := p[0], p[len(p)-1]
		cx, cy := (a[0]+b[0])/2, (a[1]+b[1])/2
		rx, ry := math.Abs(b[0]-a[0])/2, math.Abs(b[1]-a[1])/2
		const n = 72
		out := make([][2]float64, n)
		for i := range out {
			t := 2 * math.Pi * float64(i) / n
			out[i] = [2]float64{cx + rx*math.Cos(t), cy + ry*math.Sin(t)}
		}
		return out, true
	case model.DrawArc:
		// The quadratic that passes through the middle point halfway
		// along: its control point is twice as far out as that point.
		a, m, b := p[0], p[1], p[2]
		c := [2]float64{2*m[0] - (a[0]+b[0])/2, 2*m[1] - (a[1]+b[1])/2}
		const n = 40
		out := make([][2]float64, n+1)
		for i := range out {
			t := float64(i) / n
			u := 1 - t
			out[i] = [2]float64{
				u*u*a[0] + 2*u*t*c[0] + t*t*b[0],
				u*u*a[1] + 2*u*t*c[1] + t*t*b[1],
			}
		}
		return out, false
	case model.DrawWedge:
		// Opening as a hairpin does: wide enough to read as a mouth at any
		// length, and never so wide it stops looking like one.
		a, b := p[0], p[len(p)-1]
		dx, dy := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dy)
		if l == 0 {
			return nil, false
		}
		h := math.Max(0.45, math.Min(1.5, l*0.12))
		nx, ny := -dy/l*h, dx/l*h
		return [][2]float64{{b[0] + nx, b[1] + ny}, a, {b[0] - nx, b[1] - ny}}, false
	}
	return p, false
}

// taperAt is how much of its full width a line that changes has, so far
// along it: t runs from 0 at its start to 1 at its end.
func taperAt(taper model.DrawTaper, t float64) float64 {
	switch taper {
	case model.TaperGrow:
		return t
	case model.TaperFade:
		return 1 - t
	case model.TaperSwell:
		// Raised to a power so it leaves its points slowly, the way a pen
		// is pressed down into a stroke rather than dropped onto the page.
		return math.Pow(math.Sin(math.Pi*t), 1.5)
	}
	return 1
}

// pathLength is how long a run of points is.
func pathLength(path [][2]float64) float64 {
	l := 0.0
	for i := 0; i+1 < len(path); i++ {
		l += math.Hypot(path[i+1][0]-path[i][0], path[i+1][1]-path[i][1])
	}
	return l
}

// wave turns a run of points into a line that swings either side of it:
// evenly, or wider and with longer waves where a taper makes it wider.
func wave(path [][2]float64, closed bool, taper model.DrawTaper, thick bool) [][2]float64 {
	if closed {
		path = append(path[:len(path):len(path)], path[0])
	}
	total := pathLength(path)
	wide := drawSwingWide
	if thick {
		wide *= 1.3
	}
	var out [][2]float64
	along, phase := 0.0, 0.0
	for i := 0; i+1 < len(path); i++ {
		a, b := path[i], path[i+1]
		dx, dy := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dy)
		if l == 0 {
			continue
		}
		nx, ny := -dy/l, dx/l
		steps := int(math.Ceil(l / (drawWave / 16)))
		for s := 0; s < steps; s++ {
			t := float64(s) / float64(steps)
			swing, length := drawSwing, drawWave
			if taper != model.TaperEven && total > 0 {
				k := taperAt(taper, (along+t*l)/total)
				swing = drawSwingNarrow + (wide-drawSwingNarrow)*k
				length = drawWave * (0.5 + k)
			}
			off := swing * math.Sin(2*math.Pi*phase)
			out = append(out, [2]float64{a[0] + dx*t + nx*off, a[1] + dy*t + ny*off})
			phase += (l / float64(steps)) / length
		}
		along += l
	}
	last := path[len(path)-1]
	if len(out) == 0 || !closed {
		out = append(out, last)
	}
	return out
}

// fill draws the inside of a closed drawing, under the music.
func (e *engraver) fill(d model.Drawing, path [][2]float64, id string) {
	colour := d.FillColour
	if colour == "" {
		colour = inkOr(d.Colour)
	}
	under := func(i int) {
		e.lay.Shapes[i].Beneath = true
		e.lay.Shapes[i].Transparency = d.Transparency
	}
	switch d.Fill {
	case model.FillSolid:
		under(e.addShape(path, true, 0, "", colour, id))
	case model.FillHatched, model.FillCrossed:
		// Rising to the right on a page whose y runs down, and for crossed
		// falling across them as well.
		normals := [][2]float64{{math.Sqrt2 / 2, math.Sqrt2 / 2}}
		if d.Fill == model.FillCrossed {
			normals = append(normals, [2]float64{math.Sqrt2 / 2, -math.Sqrt2 / 2})
		}
		for _, n := range normals {
			for _, seg := range hatch(path, n, drawHatch) {
				under(e.addShape(seg[:], false, drawThin*0.8, colour, "", id))
			}
		}
	case model.FillDotted:
		for _, c := range dots(path, drawDots) {
			const sides = 8
			dot := make([][2]float64, sides)
			for i := range dot {
				t := 2 * math.Pi * float64(i) / sides
				dot[i] = [2]float64{c[0] + drawDot*math.Cos(t), c[1] + drawDot*math.Sin(t)}
			}
			under(e.addShape(dot, true, 0, "", colour, id))
		}
	}
}

// brushStroke is the outline of a line drawn wider and narrower along
// its length, at most wide across: the run of points walked out along
// one side and back along the other.
func brushStroke(path [][2]float64, taper model.DrawTaper, wide float64) [][2]float64 {
	total := pathLength(path)
	if total == 0 {
		return nil
	}
	// Evenly along it, so the width changes smoothly however far apart the
	// points were put.
	const step = 0.1
	var even [][2]float64
	along := 0.0
	next := 0.0
	for i := 0; i+1 < len(path); i++ {
		a, b := path[i], path[i+1]
		l := math.Hypot(b[0]-a[0], b[1]-a[1])
		for next <= along+l && l > 0 {
			t := (next - along) / l
			even = append(even, [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t})
			next += step
		}
		along += l
	}
	if last := path[len(path)-1]; len(even) == 0 || even[len(even)-1] != last {
		even = append(even, last)
	}
	if len(even) < 2 {
		return nil
	}
	left := make([][2]float64, len(even))
	right := make([][2]float64, len(even))
	for i, p := range even {
		a, b := even[max(i-1, 0)], even[min(i+1, len(even)-1)]
		dx, dy := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dy)
		if l == 0 {
			l = 1
		}
		w := (drawBrushPoint + (wide-drawBrushPoint)*taperAt(taper, float64(i)/float64(len(even)-1))) / 2
		left[i] = [2]float64{p[0] - dy/l*w, p[1] + dx/l*w}
		right[i] = [2]float64{p[0] + dy/l*w, p[1] - dx/l*w}
	}
	out := append([][2]float64(nil), left...)
	for i := len(right) - 1; i >= 0; i-- {
		out = append(out, right[i])
	}
	return out
}

// hatch is the strokes that fill a closed run of points with parallel
// lines gap apart, square to the normal n: each line cut where it crosses
// the outline and kept where it is inside.
func hatch(path [][2]float64, n [2]float64, gap float64) [][2][2]float64 {
	along := func(p [2]float64) float64 { return p[0]*n[0] + p[1]*n[1] }
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, p := range path {
		lo, hi = math.Min(lo, along(p)), math.Max(hi, along(p))
	}
	// Square to the lines, so the crossings can be put in order along one.
	dir := [2]float64{-n[1], n[0]}
	var out [][2][2]float64
	for c := lo + gap/2; c < hi; c += gap {
		var cuts [][2]float64
		for i := range path {
			a, b := path[i], path[(i+1)%len(path)]
			fa, fb := along(a)-c, along(b)-c
			if (fa < 0) == (fb < 0) {
				continue
			}
			t := fa / (fa - fb)
			cuts = append(cuts, [2]float64{a[0] + t*(b[0]-a[0]), a[1] + t*(b[1]-a[1])})
		}
		sort.Slice(cuts, func(i, j int) bool {
			return cuts[i][0]*dir[0]+cuts[i][1]*dir[1] < cuts[j][0]*dir[0]+cuts[j][1]*dir[1]
		})
		for i := 0; i+1 < len(cuts); i += 2 {
			out = append(out, [2][2]float64{cuts[i], cuts[i+1]})
		}
	}
	return out
}

// dots is where the dots of a dotted fill go: rows gap apart, every other
// row moved along by half a gap, kept where they are inside the outline.
func dots(path [][2]float64, gap float64) [][2]float64 {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range path {
		x0, y0 = math.Min(x0, p[0]), math.Min(y0, p[1])
		x1, y1 = math.Max(x1, p[0]), math.Max(y1, p[1])
	}
	var out [][2]float64
	row := 0
	for y := y0 + gap/2; y < y1; y += gap {
		shift := 0.0
		if row%2 == 1 {
			shift = gap / 2
		}
		for x := x0 + gap/2 + shift; x < x1; x += gap {
			if inside(path, x, y) {
				out = append(out, [2]float64{x, y})
			}
		}
		row++
	}
	return out
}

// inside says the point is within the closed run of points, by counting
// how many of its edges a line out to the right crosses.
func inside(path [][2]float64, x, y float64) bool {
	in := false
	for i := range path {
		a, b := path[i], path[(i+1)%len(path)]
		if (a[1] > y) != (b[1] > y) && x < a[0]+(y-a[1])/(b[1]-a[1])*(b[0]-a[0]) {
			in = !in
		}
	}
	return in
}

// arrowHead puts a filled head on one end of an open run of points,
// pointing the way the line was going when it got there, and says where
// the head's base is — which is where the line under it should stop.
func (e *engraver) arrowHead(path [][2]float64, atStart bool, pen float64, colour, id string) [2]float64 {
	tip, i, dir := path[len(path)-1], len(path)-2, -1
	if atStart {
		tip, i, dir = path[0], 1, 1
	}
	// Back along the line far enough to know which way it was going: the
	// last two points of a freehand stroke can be a hair apart.
	length := 0.9 + pen*2
	from := path[i]
	for ; i >= 0 && i < len(path); i += dir {
		from = path[i]
		if math.Hypot(tip[0]-from[0], tip[1]-from[1]) >= length*0.6 {
			break
		}
	}
	dx, dy := tip[0]-from[0], tip[1]-from[1]
	l := math.Hypot(dx, dy)
	if l == 0 {
		return tip
	}
	ux, uy := dx/l, dy/l
	half := length * 0.38
	bx, by := tip[0]-ux*length, tip[1]-uy*length
	head := [][2]float64{tip, {bx - uy*half, by + ux*half}, {bx + uy*half, by - ux*half}}
	e.addShape(head, true, 0, colour, inkOr(colour), id)
	// A little short of the base, so no hairline shows between the two.
	return [2]float64{bx + ux*0.15, by + uy*0.15}
}
