/*
 * draw.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pmw

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/symbol"
)

// Drawings: the shapes a PMW file defines with draw … enddraw, in a small
// stack language much like PostScript, and puts on the music with [draw].
//
// Each becomes one of the score's own symbols, an outline in staff spaces,
// so that it is drawn where the file put it and is in the symbols list to
// be put anywhere else. A line drawn with stroke is turned into the outline
// of the line, since a symbol is a shape that is filled.
//
// A drawing is worked out once, not once per note. The ones that measure
// the note they go with — a box round it, a bracket as tall as the chord —
// are worked out for a crotchet on the middle line, and the log says so.

// pointsPerSpace is the size of PMW's stave: its lines are 4 points apart.
const pointsPerSpace = 4.0

// drawCall is a [draw] in a stave: what to draw, with what on the stack.
type drawCall struct {
	name string
	args []drawValue
}

// key names the symbol a call makes: the drawing, and its arguments where
// it has any, since each set of them is a different picture.
func (c drawCall) key() string {
	if len(c.args) == 0 {
		return c.name
	}
	var parts []string
	for _, a := range c.args {
		parts = append(parts, a.String())
	}
	return c.name + "(" + strings.Join(parts, ", ") + ")"
}

type drawKind int

const (
	drawNum drawKind = iota
	drawStr
	drawBlock
	drawName // /name, waiting for def
)

// drawValue is an item on the drawing stack.
type drawValue struct {
	kind  drawKind
	num   float64
	str   string
	block []string
}

func (v drawValue) String() string {
	switch v.kind {
	case drawStr:
		return strconv.Quote(v.str)
	case drawBlock:
		return "{…}"
	}
	return strconv.FormatFloat(v.num, 'g', -1, 64)
}

// drawTokens divides a drawing's text into its words, a string with its
// options being one word and a block being its brackets around words.
func drawTokens(s string) []string {
	var out []string
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case isSpace(c):
			i++
		case c == '{' || c == '}':
			out = append(out, string(c))
			i++
		case c == '"':
			j := i + 1
			for j < len(s) && s[j] != '"' {
				if s[j] == '\\' {
					j = escapeEnd(s, j)
					continue
				}
				j++
			}
			j++
			for j < len(s) && s[j] == '/' {
				for j < len(s) && !isSpace(s[j]) && s[j] != '{' && s[j] != '}' {
					j++
				}
			}
			if j > len(s) {
				j = len(s)
			}
			out = append(out, s[i:j])
			i = j
		default:
			j := i
			for j < len(s) && !isSpace(s[j]) && s[j] != '{' && s[j] != '}' && s[j] != '"' {
				j++
			}
			out = append(out, s[i:j])
			i = j
		}
	}
	return out
}

// noteVariables are the system variables that describe the note a drawing
// goes with, and what they are for a crotchet with its stem up on the
// middle line of the stave: what they are taken to be where there is no
// note to measure.
var noteVariables = map[string]float64{
	"accleft": 0, "headbottom": 6, "headleft": 0, "headright": 6, "headtop": 10,
	"linebottom": 0, "linetop": 0, "stembottom": 6, "stemtop": 22, "dots": 0,
	"leftbarx": -20,
}

// otherVariables are the rest, as they are for a drawing on a stave of a
// piece that is not magnified.
var otherVariables = map[string]float64{
	"barnumber": 1, "calledfrom": 0, "gaptype": 0, "gapx": 0, "gapy": 0,
	"linegapx": 0, "linegapy": 0, "linelength": 480, "magnification": 1,
	"originx": 0, "originy": 0, "pagelength": 720, "pagenumber": 1,
	"stavesize": 1, "stavespace": 44, "stavestart": -20, "systemdepth": 0,
}

// segment is a piece of a path in PMW's points: a move, a line, or a curve
// with two control points.
type segment struct {
	kind byte // 'M', 'L', 'C'
	p    [3][2]float64
}

// drawing is the state of a drawing being obeyed.
type drawing struct {
	defs     map[string]string
	note     map[string]float64
	vars     map[string]float64
	stack    []drawValue
	path     []segment
	cur      [2]float64
	hasCur   bool
	origin   [2]float64
	width    float64
	out      []segment // the outline so far: contours to fill
	usesNote bool
	wrote    bool // show was used: words, which are not drawn
	depth    int
	steps    int
	exit     bool
}

type drawError string

func (e drawError) Error() string { return string(e) }

// runDrawing obeys a drawing with arguments on its stack, and gives back
// the outline it makes.
func runDrawing(defs map[string]string, name string, args []drawValue, note map[string]float64) (*drawing, error) {
	if note == nil {
		note = noteVariables
	}
	d := &drawing{defs: defs, note: note, vars: map[string]float64{}, width: 0.5}
	d.stack = append(d.stack, args...)
	d.vars["argcount"] = float64(len(args))
	err := d.call(name)
	return d, err
}

func (d *drawing) call(name string) (err error) {
	body, ok := d.defs[strings.ToLower(name)]
	if !ok {
		return drawError(fmt.Sprintf("no drawing called %s", name))
	}
	if d.depth > 20 {
		return drawError("drawings call each other too deeply")
	}
	d.depth++
	defer func() { d.depth-- }()
	return d.run(drawTokens(body))
}

func (d *drawing) pop() (drawValue, error) {
	if len(d.stack) == 0 {
		return drawValue{}, drawError("the stack ran out")
	}
	v := d.stack[len(d.stack)-1]
	d.stack = d.stack[:len(d.stack)-1]
	return v, nil
}

func (d *drawing) num() (float64, error) {
	v, err := d.pop()
	if err != nil {
		return 0, err
	}
	if v.kind != drawNum {
		return 0, drawError("a number was wanted")
	}
	return v.num, nil
}

func (d *drawing) nums(n int) ([]float64, error) {
	out := make([]float64, n)
	for i := n - 1; i >= 0; i-- {
		v, err := d.num()
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func (d *drawing) push(f float64) { d.stack = append(d.stack, drawValue{num: f}) }

func truth(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// run obeys a list of words.
func (d *drawing) run(toks []string) error {
	for i := 0; i < len(toks) && !d.exit; i++ {
		d.steps++
		if d.steps > 200000 {
			return drawError("the drawing does not finish")
		}
		t := toks[i]
		if t == "{" {
			depth, j := 1, i+1
			for ; j < len(toks) && depth > 0; j++ {
				switch toks[j] {
				case "{":
					depth++
				case "}":
					depth--
				}
			}
			d.stack = append(d.stack, drawValue{kind: drawBlock, block: toks[i+1 : j-1]})
			i = j - 1
			continue
		}
		if t == "}" {
			continue
		}
		if t[0] == '"' {
			end := strings.LastIndexByte(t, '"')
			if end <= 0 {
				end = len(t)
			}
			d.stack = append(d.stack, drawValue{kind: drawStr, str: plainText(t[1:end])})
			continue
		}
		if t[0] == '/' {
			// A variable's name, for def.
			d.stack = append(d.stack, drawValue{kind: drawName, str: t[1:]})
			continue
		}
		if f, err := strconv.ParseFloat(t, 64); err == nil {
			d.push(f)
			continue
		}
		if t == "draw" && i+1 < len(toks) {
			i++
			if err := d.call(toks[i]); err != nil {
				return err
			}
			continue
		}
		if err := d.op(t); err != nil {
			return err
		}
	}
	return nil
}

// op obeys one operator or pushes one variable.
func (d *drawing) op(t string) error {
	if v, ok := d.vars[t]; ok {
		d.push(v)
		return nil
	}
	if v, ok := d.note[t]; ok {
		d.usesNote = true
		d.push(v)
		return nil
	}
	if v, ok := otherVariables[t]; ok {
		d.push(v)
		return nil
	}
	binary := func(f func(a, b float64) float64) error {
		v, err := d.nums(2)
		if err != nil {
			return err
		}
		d.push(f(v[0], v[1]))
		return nil
	}
	unary := func(f func(a float64) float64) error {
		v, err := d.num()
		if err != nil {
			return err
		}
		d.push(f(v))
		return nil
	}
	switch t {
	case "add":
		return binary(func(a, b float64) float64 { return a + b })
	case "sub":
		return binary(func(a, b float64) float64 { return a - b })
	case "mul":
		return binary(func(a, b float64) float64 { return a * b })
	case "div":
		return binary(func(a, b float64) float64 {
			if b == 0 {
				return 0
			}
			return a / b
		})
	case "neg":
		return unary(func(a float64) float64 { return -a })
	case "cos":
		return unary(func(a float64) float64 { return math.Cos(a * math.Pi / 180) })
	case "sin":
		return unary(func(a float64) float64 { return math.Sin(a * math.Pi / 180) })
	case "sqrt":
		return unary(func(a float64) float64 { return math.Sqrt(math.Abs(a)) })
	case "true":
		d.push(1)
	case "false":
		d.push(0)
	case "eq":
		return binary(func(a, b float64) float64 { return truth(a == b) })
	case "ne":
		return binary(func(a, b float64) float64 { return truth(a != b) })
	case "ge":
		return binary(func(a, b float64) float64 { return truth(a >= b) })
	case "gt":
		return binary(func(a, b float64) float64 { return truth(a > b) })
	case "le":
		return binary(func(a, b float64) float64 { return truth(a <= b) })
	case "lt":
		return binary(func(a, b float64) float64 { return truth(a < b) })
	case "and":
		return binary(func(a, b float64) float64 { return float64(int64(a) & int64(b)) })
	case "or":
		return binary(func(a, b float64) float64 { return float64(int64(a) | int64(b)) })
	case "xor":
		return binary(func(a, b float64) float64 { return float64(int64(a) ^ int64(b)) })
	case "not":
		return unary(func(a float64) float64 { return float64(^int64(a)) })
	case "dup":
		v, err := d.pop()
		if err != nil {
			return err
		}
		d.stack = append(d.stack, v, v)
	case "copy":
		n, err := d.num()
		if err != nil {
			return err
		}
		k := int(n)
		if k < 0 || k > len(d.stack) {
			return drawError("copy of more than the stack holds")
		}
		d.stack = append(d.stack, d.stack[len(d.stack)-k:]...)
	case "exch":
		if len(d.stack) < 2 {
			return drawError("the stack ran out")
		}
		n := len(d.stack)
		d.stack[n-1], d.stack[n-2] = d.stack[n-2], d.stack[n-1]
	case "pop":
		_, err := d.pop()
		return err
	case "roll":
		v, err := d.nums(2)
		if err != nil {
			return err
		}
		n, shift := int(v[0]), int(v[1])
		if n < 0 || n > len(d.stack) {
			return drawError("roll of more than the stack holds")
		}
		if n == 0 {
			return nil
		}
		items := append([]drawValue(nil), d.stack[len(d.stack)-n:]...)
		shift = ((shift % n) + n) % n
		for i := range items {
			d.stack[len(d.stack)-n+(i+shift)%n] = items[i]
		}
	case "translate":
		v, err := d.nums(2)
		if err != nil {
			return err
		}
		d.origin[0] += v[0]
		d.origin[1] += v[1]
		d.cur[0] -= v[0]
		d.cur[1] -= v[1]
	case "currentpoint":
		d.push(d.cur[0])
		d.push(d.cur[1])
	case "currentlinewidth":
		d.push(d.width)
	case "currentgray", "currentgrey":
		d.push(0)
	case "currentcolor", "currentcolour":
		d.push(0)
		d.push(0)
		d.push(0)
	case "currentdash":
		d.push(0)
		d.push(0)
	case "setlinewidth":
		v, err := d.num()
		if err != nil {
			return err
		}
		d.width = v
	case "setgray", "setgrey":
		_, err := d.num()
		return err
	case "setcolor", "setcolour":
		_, err := d.nums(3)
		return err
	case "setdash":
		_, err := d.nums(2)
		return err
	case "moveto", "rmoveto", "lineto", "rlineto":
		v, err := d.nums(2)
		if err != nil {
			return err
		}
		p := [2]float64{v[0], v[1]}
		if t[0] == 'r' {
			if !d.hasCur {
				return drawError(t + " with no current point")
			}
			p[0] += d.cur[0]
			p[1] += d.cur[1]
		}
		kind := byte('L')
		if strings.HasSuffix(t, "moveto") {
			kind = 'M'
		} else if !d.hasCur {
			return drawError(t + " with no current point")
		}
		d.path = append(d.path, segment{kind: kind, p: [3][2]float64{d.abs(p)}})
		d.cur, d.hasCur = p, true
	case "curveto", "rcurveto":
		v, err := d.nums(6)
		if err != nil {
			return err
		}
		if !d.hasCur {
			return drawError(t + " with no current point")
		}
		var ps [3][2]float64
		for k := 0; k < 3; k++ {
			ps[k] = [2]float64{v[2*k], v[2*k+1]}
			if t[0] == 'r' {
				ps[k][0] += d.cur[0]
				ps[k][1] += d.cur[1]
			}
		}
		d.cur = ps[2]
		for k := range ps {
			ps[k] = d.abs(ps[k])
		}
		d.path = append(d.path, segment{kind: 'C', p: ps})
	case "fill", "fillretain":
		d.out = append(d.out, d.path...)
		if t == "fill" {
			d.path, d.hasCur = nil, false
		}
	case "stroke":
		d.out = append(d.out, strokeOutline(d.path, d.width)...)
		d.path, d.hasCur = nil, false
	case "show":
		v, err := d.pop()
		if err != nil {
			return err
		}
		d.wrote = true
		if v.kind == drawStr {
			d.cur[0] += textWidth(v.str)
		}
	case "stringwidth":
		v, err := d.pop()
		if err != nil {
			return err
		}
		d.push(textWidth(v.str))
		d.push(0)
	case "fontsize":
		if _, err := d.pop(); err != nil {
			return err
		}
		d.push(10)
	case "cvs":
		if _, err := d.pop(); err != nil {
			return err
		}
		n, err := d.num()
		if err != nil {
			return err
		}
		d.stack = append(d.stack, drawValue{kind: drawStr, str: strconv.FormatFloat(n, 'g', -1, 64)})
	case "topleft":
		d.push(0)
		d.push(0)
	case "if", "ifelse":
		var no drawValue
		var err error
		if t == "ifelse" {
			if no, err = d.pop(); err != nil {
				return err
			}
		}
		yes, err := d.pop()
		if err != nil {
			return err
		}
		c, err := d.num()
		if err != nil {
			return err
		}
		if c != 0 {
			return d.run(yes.block)
		}
		if t == "ifelse" {
			return d.run(no.block)
		}
	case "repeat":
		b, err := d.pop()
		if err != nil {
			return err
		}
		n, err := d.num()
		if err != nil {
			return err
		}
		for k := 0; k < int(n) && k < 1000; k++ {
			if err := d.run(b.block); err != nil {
				return err
			}
			if d.exit {
				d.exit = false
				break
			}
		}
	case "loop":
		b, err := d.pop()
		if err != nil {
			return err
		}
		for k := 0; k < 1000; k++ {
			if err := d.run(b.block); err != nil {
				return err
			}
			if d.exit {
				d.exit = false
				break
			}
		}
	case "exit":
		d.exit = true
	case "def":
		v, err := d.num()
		if err != nil {
			return err
		}
		n, err := d.pop()
		if err != nil {
			return err
		}
		if n.kind != drawName {
			return drawError("def without a /name")
		}
		d.vars[n.str] = v
	default:
		return drawError(fmt.Sprintf("%q is not something a drawing can do", t))
	}
	return nil
}

// abs is a point of the drawing's own coordinates where translate has
// moved them, back in the note's.
func (d *drawing) abs(p [2]float64) [2]float64 {
	return [2]float64{p[0] + d.origin[0], p[1] + d.origin[1]}
}

// textWidth is roughly how wide words are in PMW's ten-point type.
func textWidth(s string) float64 { return float64(len([]rune(s))) * 5 }

// strokeOutline is the outline of a line of some width drawn along a path:
// a band for each straight piece, curves taken as many short ones, with
// square ends so that where two pieces meet the corner is filled.
func strokeOutline(path []segment, width float64) []segment {
	if width <= 0 {
		width = 0.5
	}
	h := width / 2
	var out []segment
	var at [2]float64
	band := func(a, b [2]float64) {
		dx, dy := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dy)
		if l == 0 {
			return
		}
		ux, uy := dx/l*h, dy/l*h // along, half the width long
		nx, ny := -uy, ux        // across
		p := [4][2]float64{
			{a[0] - ux + nx, a[1] - uy + ny},
			{b[0] + ux + nx, b[1] + uy + ny},
			{b[0] + ux - nx, b[1] + uy - ny},
			{a[0] - ux - nx, a[1] - uy - ny},
		}
		out = append(out, segment{kind: 'M', p: [3][2]float64{p[0]}})
		for _, q := range p[1:] {
			out = append(out, segment{kind: 'L', p: [3][2]float64{q}})
		}
		out = append(out, segment{kind: 'Z'})
	}
	for _, s := range path {
		switch s.kind {
		case 'M':
			at = s.p[0]
		case 'L':
			band(at, s.p[0])
			at = s.p[0]
		case 'C':
			const n = 12
			prev := at
			for k := 1; k <= n; k++ {
				t := float64(k) / n
				mt := 1 - t
				x := mt*mt*mt*at[0] + 3*mt*mt*t*s.p[0][0] + 3*mt*t*t*s.p[1][0] + t*t*t*s.p[2][0]
				y := mt*mt*mt*at[1] + 3*mt*mt*t*s.p[0][1] + 3*mt*t*t*s.p[1][1] + t*t*t*s.p[2][1]
				band(prev, [2]float64{x, y})
				prev = [2]float64{x, y}
			}
			at = s.p[2]
		}
	}
	return out
}

// symbolOf is a drawing's outline as a gscore symbol, and where its origin
// goes from the middle of the note's head and the stave's bottom line, in
// staff spaces.
func symbolOf(name string, outline []segment) (*symbol.Symbol, float64, float64, bool) {
	// From PMW's points, measured up from the bottom line and across from
	// the left of a notehead 6 points wide, to spaces measured down and
	// across from the middle of the head.
	conv := func(p [2]float64) [2]float64 {
		return [2]float64{(p[0] - 3) / pointsPerSpace, -p[1] / pointsPerSpace}
	}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, s := range outline {
		n := map[byte]int{'M': 1, 'L': 1, 'C': 3}[s.kind]
		for k := 0; k < n; k++ {
			q := conv(s.p[k])
			minX, maxX = math.Min(minX, q[0]), math.Max(maxX, q[0])
			minY, maxY = math.Min(minY, q[1]), math.Max(maxY, q[1])
		}
	}
	if math.IsInf(minX, 0) || (maxX-minX <= 0 && maxY-minY <= 0) {
		return nil, 0, 0, false
	}
	// The symbol itself starts at its left edge and is centred across its
	// middle, as every outline symbol is; where that is from the note is
	// the placement's offset.
	dx, dy := minX, (minY+maxY)/2
	var b strings.Builder
	f := func(v float64) string { return strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64) }
	for _, s := range outline {
		switch s.kind {
		case 'Z':
			b.WriteString("Z")
			continue
		case 'M', 'L':
			q := conv(s.p[0])
			fmt.Fprintf(&b, "%c%s %s", s.kind, f(q[0]-dx), f(q[1]-dy))
		case 'C':
			b.WriteString("C")
			for k := 0; k < 3; k++ {
				q := conv(s.p[k])
				if k > 0 {
					b.WriteByte(' ')
				}
				fmt.Fprintf(&b, "%s %s", f(q[0]-dx), f(q[1]-dy))
			}
		}
	}
	return &symbol.Symbol{
		Name: name, Kind: symbol.FromVector, Path: b.String(),
		Advance: maxX - minX, Source: symbol.FromScore,
	}, dx, dy, true
}

// placeDrawing works out a [draw] for the note it goes with, and gives the
// mark that puts it there. A drawing that measures its note is a different
// picture for each shape of note, and is a symbol for each, named after
// the notes it was made for.
func (r *reader) placeDrawing(c drawCall, g noteGeom) (model.SymbolMark, bool) {
	key := c.key()
	full := key + "\x00" + g.sig()
	if done, ok := r.drawn[full]; ok {
		return done, done.Name != ""
	}
	if r.drawn == nil {
		r.drawn = map[string]model.SymbolMark{}
	}
	d, err := runDrawing(r.drawDefs, c.name, c.args, g.vars)
	mark := model.SymbolMark{}
	switch {
	case err != nil:
		r.log.add("the drawing %s could not be worked out: %v", c.name, err)
	case d.wrote && len(d.out) == 0:
		r.log.add("words written by a drawing are not drawn")
	default:
		if d.wrote {
			r.log.add("words written by a drawing are not drawn")
		}
		name := key
		if d.usesNote && g.label != "" {
			name = key + " for " + g.label
			if r.drawNames == nil {
				r.drawNames = map[string]string{}
			}
			// Two notes of the same name can still be shaped differently,
			// by their stems: each shape is its own symbol.
			base := name
			for n := 2; ; n++ {
				if was, ok := r.drawNames[name]; !ok || was == full {
					break
				}
				name = fmt.Sprintf("%s (%d)", base, n)
			}
			r.drawNames[name] = full
		}
		if sym, dx, dy, ok := symbolOf(name, d.out); ok {
			r.symbols.Add(sym)
			mark = model.SymbolMark{Name: name, OffsetX: dx, OffsetY: dy, Pinned: true}
		}
	}
	r.drawn[full] = mark
	return mark, mark.Name != ""
}

// noteGeom is what a drawing can ask about the note it goes with, worked
// out from where its heads are on the stave, and a name for it.
type noteGeom struct {
	vars  map[string]float64
	label string
}

func (g noteGeom) sig() string {
	if g.vars == nil {
		return ""
	}
	keys := make([]string, 0, len(g.vars))
	for k := range g.vars {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s=%g;", k, g.vars[k])
	}
	return b.String()
}

// geomOf measures a note, chord or rest as PMW would for a drawing: its
// heads 4 points high on a stave whose lines are 4 points apart, 6 points
// wide, the stem 14 points from the head, up for a note under the middle
// line unless the file says otherwise.
func geomOf(el model.Element, clef model.Clef) noteGeom {
	vars := map[string]float64{}
	for k, v := range noteVariables {
		vars[k] = v
	}
	if clef.IsPercussion() || clef == model.NoClef {
		clef = model.Treble // PMW places notes on these as on a treble stave
	}
	var notes []*model.Note
	var marks *model.Marks
	switch e := el.(type) {
	case *model.Note:
		notes, marks = []*model.Note{e}, &e.Marks
	case *model.Chord:
		notes, marks = e.Notes, &e.Marks
	case *model.Rest:
		// A rest: in the middle of the stave, with nothing either side.
		vars["headtop"], vars["headbottom"] = 12, 4
		vars["stemtop"], vars["stembottom"] = 12, 4
		return noteGeom{vars: vars, label: "a rest"}
	default:
		return noteGeom{}
	}
	lo, hi := 1000, -1000
	var names []string
	acc := 0.0
	steps := map[int]bool{}
	for _, n := range notes {
		st := n.Pitch.DiatonicIndex() + clef.Offset()
		steps[st] = true
		lo, hi = min(lo, st), max(hi, st)
		names = append(names, n.Pitch.String())
		switch n.Accidental {
		case model.NoAccidental:
		case model.DoubleSharp, model.DoubleFlat:
			acc = math.Max(acc, 8)
		default:
			acc = math.Max(acc, 5.5)
		}
	}
	up := lo+hi < 8
	switch marks.Stem {
	case model.StemUp:
		up = true
	case model.StemDown:
		up = false
	}
	second := false
	for s := range steps {
		if steps[s+1] {
			second = true
		}
	}
	yLo, yHi := float64(lo)*2, float64(hi)*2
	vars["headbottom"], vars["headtop"] = yLo-2, yHi+2
	vars["linebottom"], vars["linetop"] = 0, 0
	if lo%2 != 0 {
		vars["linebottom"] = 2
	}
	if hi%2 != 0 {
		vars["linetop"] = 2
	}
	vars["stembottom"], vars["stemtop"] = yLo-2, yHi+2
	if up {
		vars["stemtop"] = yHi + 14
	} else {
		vars["stembottom"] = yLo - 14
	}
	if _, dots, ok := marksWritten(el); ok {
		vars["dots"] = float64(dots)
	}
	vars["headleft"], vars["headright"] = 0, 6
	if second && up {
		vars["headright"] = 12
	}
	if second && !up {
		vars["headleft"] = 6
	}
	vars["accleft"] = acc
	label := strings.Join(names, "+")
	if !up {
		label += ", stem down"
	}
	return noteGeom{vars: vars, label: label}
}

// marksWritten is how many dots an element is written with.
func marksWritten(el model.Element) (model.NoteValue, int, bool) {
	d := el.Duration()
	if m := marksOf(el); m.Tuplet != nil {
		d = d.Scale(m.Tuplet.Actual, m.Tuplet.Normal)
	}
	return d.Written()
}

// listDrawings puts every drawing the file defines into its symbols, the
// ones never used in it as well: what a file draws is there to be used.
// One that wants arguments and is never given any cannot be drawn, and is
// left out.
func (r *reader) listDrawings() {
	names := make([]string, 0, len(r.drawDefs))
	for n := range r.drawDefs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if _, ok := r.symbols.Lookup(n); ok {
			continue
		}
		if d, err := runDrawing(r.drawDefs, n, nil, nil); err == nil {
			if sym, _, _, ok := symbolOf(n, d.out); ok {
				r.symbols.Add(sym)
			}
		}
	}
}

// drawArgs reads what follows draw in a stave: numbers and strings to go
// on the stack, then the drawing's name.
func (r *reader) drawArgs() (drawCall, bool) {
	var c drawCall
	for {
		r.skipSpace()
		switch ch := r.peek(); {
		case ch == '"':
			s := r.quoted()
			r.options()
			c.args = append(c.args, drawValue{kind: drawStr, str: plainText(s)})
		case ch == '-' || ch == '+' || ch == '.' || isDigit(ch):
			v, ok := r.number()
			if !ok {
				r.i++
				continue
			}
			c.args = append(c.args, drawValue{num: v})
		case isAlnum(ch):
			c.name = r.word()
			return c, true
		default:
			return c, false
		}
	}
}
