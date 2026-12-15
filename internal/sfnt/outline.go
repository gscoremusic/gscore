/*
 * outline.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package sfnt

import (
	"errors"
	"math"
)

// What a glyph looks like.
//
// The rest of this package reads what a PDF needs to embed a font whole. A
// font that has the characters a score's words need — a Japanese title, the
// tie of an elision — is often one nobody wants embedded whole: the fonts
// with ideographs in them run to ten megabytes, for the sake of four
// characters. So the characters are drawn instead, from their outlines, and
// this reads them: the PostScript outlines of a CFF font, and the quadratic
// ones of a TrueType font, both handed back as the same moves, lines and
// cubic curves in font units, y up.

// Seg is one step of an outline: Op is 'm' (move to P[0]), 'l' (line to
// P[0]), 'c' (curve through P[0] and P[1] to P[2]) or 'z' (close).
type Seg struct {
	Op byte
	P  [3][2]float64
}

// Outline is the shape of a glyph, in font units.
func (f *Font) Outline(g uint16) ([]Seg, error) {
	if int(g) >= f.NumGlyphs {
		return nil, errors.New("sfnt: no such glyph")
	}
	if t, ok := f.tables["CFF "]; ok {
		if f.cff == nil {
			c, err := parseCFF(t)
			if err != nil {
				return nil, err
			}
			f.cff = c
		}
		return f.cff.outline(int(g))
	}
	if _, ok := f.tables["glyf"]; ok {
		return f.glyfOutline(g, 0)
	}
	return nil, errors.New("sfnt: the font has no outlines this can read")
}

/*
 * CFF
 */

type cffFont struct {
	charStrings [][]byte
	gsubrs      [][]byte
	// One set of local subroutines for a plain font; one per font dict for
	// a CID-keyed font, chosen glyph by glyph through fdSelect.
	lsubrs   [][][]byte
	fdSelect []byte // per glyph, which of lsubrs; nil for a plain font
}

var errCFF = errors.New("sfnt: cannot read the CFF table")

// cffIndex reads an INDEX at off: its entries, and where it ends.
func cffIndex(b []byte, off int) ([][]byte, int, error) {
	if off+2 > len(b) {
		return nil, 0, errCFF
	}
	count := int(be16(b, off))
	if count == 0 {
		return nil, off + 2, nil
	}
	if off+3 > len(b) {
		return nil, 0, errCFF
	}
	size := int(b[off+2])
	if size < 1 || size > 4 {
		return nil, 0, errCFF
	}
	offs := off + 3
	base := offs + (count+1)*size - 1
	read := func(i int) int {
		v := 0
		for k := 0; k < size; k++ {
			v = v<<8 | int(b[offs+i*size+k])
		}
		return v
	}
	if offs+(count+1)*size > len(b) {
		return nil, 0, errCFF
	}
	out := make([][]byte, count)
	for i := 0; i < count; i++ {
		s, e := base+read(i), base+read(i+1)
		if s < 0 || e < s || e > len(b) {
			return nil, 0, errCFF
		}
		out[i] = b[s:e]
	}
	return out, base + read(count), nil
}

// cffDict reads a DICT into its operators and their operands. A two-byte
// operator is keyed 1200 + its second byte.
func cffDict(b []byte) map[int][]float64 {
	out := map[int][]float64{}
	var ops []float64
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case c <= 21:
			op := int(c)
			i++
			if c == 12 && i < len(b) {
				op = 1200 + int(b[i])
				i++
			}
			out[op] = ops
			ops = nil
		case c == 28 && i+2 < len(b):
			ops = append(ops, float64(int16(be16(b, i+1))))
			i += 3
		case c == 29 && i+4 < len(b):
			ops = append(ops, float64(int32(be32(b, i+1))))
			i += 5
		case c == 30:
			// A real, in nibbles. Only its place in the operand list
			// matters here: no offset is ever written as one.
			i++
			for i < len(b) {
				n := b[i]
				i++
				if n&0x0f == 0x0f || n>>4 == 0x0f {
					break
				}
			}
			ops = append(ops, 0)
		case c >= 32 && c <= 246:
			ops = append(ops, float64(int(c)-139))
			i++
		case c >= 247 && c <= 250 && i+1 < len(b):
			ops = append(ops, float64((int(c)-247)*256+int(b[i+1])+108))
			i += 2
		case c >= 251 && c <= 254 && i+1 < len(b):
			ops = append(ops, float64(-(int(c)-251)*256-int(b[i+1])-108))
			i += 2
		default:
			i++
		}
	}
	return out
}

// privateSubrs reads the local subroutines a Private DICT points at.
func privateSubrs(t []byte, priv []float64) [][]byte {
	if len(priv) < 2 {
		return nil
	}
	size, off := int(priv[0]), int(priv[1])
	if off < 0 || size < 0 || off+size > len(t) {
		return nil
	}
	d := cffDict(t[off : off+size])
	s, ok := d[19]
	if !ok || len(s) == 0 {
		return nil
	}
	subrs, _, err := cffIndex(t, off+int(s[0]))
	if err != nil {
		return nil
	}
	return subrs
}

func parseCFF(t []byte) (*cffFont, error) {
	if len(t) < 4 {
		return nil, errCFF
	}
	_, next, err := cffIndex(t, int(t[2])) // names
	if err != nil {
		return nil, err
	}
	tops, next, err := cffIndex(t, next)
	if err != nil || len(tops) == 0 {
		return nil, errCFF
	}
	_, next, err = cffIndex(t, next) // strings
	if err != nil {
		return nil, err
	}
	gsubrs, _, err := cffIndex(t, next)
	if err != nil {
		return nil, err
	}
	top := cffDict(tops[0])
	cs, ok := top[17]
	if !ok || len(cs) == 0 {
		return nil, errCFF
	}
	charStrings, _, err := cffIndex(t, int(cs[0]))
	if err != nil {
		return nil, err
	}
	c := &cffFont{charStrings: charStrings, gsubrs: gsubrs}

	fdArray, cid := top[1236]
	if !cid {
		c.lsubrs = [][][]byte{privateSubrs(t, top[18])}
		return c, nil
	}
	// A CID-keyed font: each glyph belongs to one of several font dicts,
	// each with subroutines of its own.
	fds, _, err := cffIndex(t, int(fdArray[0]))
	if err != nil {
		return nil, err
	}
	for _, fd := range fds {
		c.lsubrs = append(c.lsubrs, privateSubrs(t, cffDict(fd)[18]))
	}
	sel, ok := top[1237]
	if !ok || len(sel) == 0 {
		return c, nil
	}
	n := len(charStrings)
	c.fdSelect = make([]byte, n)
	o := int(sel[0])
	if o >= len(t) {
		return nil, errCFF
	}
	switch t[o] {
	case 0:
		if o+1+n > len(t) {
			return nil, errCFF
		}
		copy(c.fdSelect, t[o+1:o+1+n])
	case 3:
		if o+3 > len(t) {
			return nil, errCFF
		}
		ranges := int(be16(t, o+1))
		p := o + 3
		for r := 0; r < ranges; r++ {
			if p+5 > len(t) {
				return nil, errCFF
			}
			first, fd, end := int(be16(t, p)), t[p+2], int(be16(t, p+3))
			for g := first; g < end && g < n; g++ {
				c.fdSelect[g] = fd
			}
			p += 3
		}
	default:
		return nil, errCFF
	}
	return c, nil
}

func subrBias(n int) int {
	switch {
	case n < 1240:
		return 107
	case n < 33900:
		return 1131
	}
	return 32768
}

// outline runs a Type 2 charstring. Hints are read past and ignored: they
// are for rasterising at small sizes, and a PDF reader does its own.
func (c *cffFont) outline(g int) ([]Seg, error) {
	if g >= len(c.charStrings) {
		return nil, errCFF
	}
	var lsubrs [][]byte
	if c.fdSelect != nil {
		if fd := int(c.fdSelect[g]); fd < len(c.lsubrs) {
			lsubrs = c.lsubrs[fd]
		}
	} else if len(c.lsubrs) > 0 {
		lsubrs = c.lsubrs[0]
	}

	var (
		out      []Seg
		stack    []float64
		x, y     float64
		stems    int
		widthSet bool
		open     bool
		depth    int
		done     bool
	)
	moveTo := func(dx, dy float64) {
		if open {
			out = append(out, Seg{Op: 'z'})
		}
		x, y = x+dx, y+dy
		out = append(out, Seg{Op: 'm', P: [3][2]float64{{x, y}}})
		open = true
	}
	lineTo := func(dx, dy float64) {
		x, y = x+dx, y+dy
		out = append(out, Seg{Op: 'l', P: [3][2]float64{{x, y}}})
	}
	curveTo := func(a, b, cc, d, e, f float64) {
		x1, y1 := x+a, y+b
		x2, y2 := x1+cc, y1+d
		x, y = x2+e, y2+f
		out = append(out, Seg{Op: 'c', P: [3][2]float64{{x1, y1}, {x2, y2}, {x, y}}})
	}
	// The first stack-clearing operator may carry the advance width in
	// front of its own operands, told apart by there being one too many.
	width := func(even bool) {
		if widthSet {
			return
		}
		widthSet = true
		if (len(stack)%2 == 1) == even && len(stack) > 0 {
			stack = stack[1:]
		}
	}

	var run func(code []byte) error
	run = func(code []byte) error {
		depth++
		defer func() { depth-- }()
		if depth > 10 {
			return errCFF
		}
		for i := 0; i < len(code) && !done; {
			b := code[i]
			switch {
			case b >= 32 && b <= 246:
				stack = append(stack, float64(int(b)-139))
				i++
				continue
			case b >= 247 && b <= 250:
				if i+1 >= len(code) {
					return errCFF
				}
				stack = append(stack, float64((int(b)-247)*256+int(code[i+1])+108))
				i += 2
				continue
			case b >= 251 && b <= 254:
				if i+1 >= len(code) {
					return errCFF
				}
				stack = append(stack, float64(-(int(b)-251)*256-int(code[i+1])-108))
				i += 2
				continue
			case b == 28:
				if i+2 >= len(code) {
					return errCFF
				}
				stack = append(stack, float64(int16(be16(code, i+1))))
				i += 3
				continue
			case b == 255:
				if i+4 >= len(code) {
					return errCFF
				}
				stack = append(stack, float64(int32(be32(code, i+1)))/65536)
				i += 5
				continue
			}
			i++
			switch b {
			case 1, 3, 18, 23: // hstem, vstem, hstemhm, vstemhm
				width(true)
				stems += len(stack) / 2
				stack = stack[:0]
			case 19, 20: // hintmask, cntrmask
				width(true)
				stems += len(stack) / 2
				stack = stack[:0]
				i += (stems + 7) / 8
			case 21: // rmoveto
				width(true)
				if len(stack) >= 2 {
					moveTo(stack[0], stack[1])
				}
				stack = stack[:0]
			case 22: // hmoveto
				width(false)
				if len(stack) >= 1 {
					moveTo(stack[0], 0)
				}
				stack = stack[:0]
			case 4: // vmoveto
				width(false)
				if len(stack) >= 1 {
					moveTo(0, stack[0])
				}
				stack = stack[:0]
			case 5: // rlineto
				for k := 0; k+1 < len(stack); k += 2 {
					lineTo(stack[k], stack[k+1])
				}
				stack = stack[:0]
			case 6, 7: // hlineto, vlineto: alternating
				horiz := b == 6
				for _, v := range stack {
					if horiz {
						lineTo(v, 0)
					} else {
						lineTo(0, v)
					}
					horiz = !horiz
				}
				stack = stack[:0]
			case 8: // rrcurveto
				for k := 0; k+5 < len(stack); k += 6 {
					s := stack[k:]
					curveTo(s[0], s[1], s[2], s[3], s[4], s[5])
				}
				stack = stack[:0]
			case 24: // rcurveline
				k := 0
				for ; k+5 < len(stack)-2; k += 6 {
					s := stack[k:]
					curveTo(s[0], s[1], s[2], s[3], s[4], s[5])
				}
				if k+1 < len(stack) {
					lineTo(stack[k], stack[k+1])
				}
				stack = stack[:0]
			case 25: // rlinecurve
				k := 0
				for ; k+1 < len(stack)-6; k += 2 {
					lineTo(stack[k], stack[k+1])
				}
				if k+5 < len(stack) {
					s := stack[k:]
					curveTo(s[0], s[1], s[2], s[3], s[4], s[5])
				}
				stack = stack[:0]
			case 26: // vvcurveto
				k, dx1 := 0, 0.0
				if len(stack)%2 == 1 {
					dx1, k = stack[0], 1
				}
				for ; k+3 < len(stack); k += 4 {
					s := stack[k:]
					curveTo(dx1, s[0], s[1], s[2], 0, s[3])
					dx1 = 0
				}
				stack = stack[:0]
			case 27: // hhcurveto
				k, dy1 := 0, 0.0
				if len(stack)%2 == 1 {
					dy1, k = stack[0], 1
				}
				for ; k+3 < len(stack); k += 4 {
					s := stack[k:]
					curveTo(s[0], dy1, s[1], s[2], s[3], 0)
					dy1 = 0
				}
				stack = stack[:0]
			case 30, 31: // vhcurveto, hvcurveto: alternating
				horiz := b == 31
				k := 0
				for ; k+3 < len(stack); k += 4 {
					s := stack[k:]
					last := 0.0
					if k+5 == len(stack) {
						last = stack[k+4]
					}
					if horiz {
						curveTo(s[0], 0, s[1], s[2], last, s[3])
					} else {
						curveTo(0, s[0], s[1], s[2], s[3], last)
					}
					horiz = !horiz
				}
				stack = stack[:0]
			case 10, 29: // callsubr, callgsubr
				if len(stack) == 0 {
					return errCFF
				}
				subrs := lsubrs
				if b == 29 {
					subrs = c.gsubrs
				}
				n := int(stack[len(stack)-1]) + subrBias(len(subrs))
				stack = stack[:len(stack)-1]
				if n < 0 || n >= len(subrs) {
					return errCFF
				}
				if err := run(subrs[n]); err != nil {
					return err
				}
			case 11: // return
				return nil
			case 14: // endchar
				width(false)
				done = true
				stack = stack[:0]
			case 12:
				if i >= len(code) {
					return errCFF
				}
				op := code[i]
				i++
				s := stack
				switch op {
				case 35: // flex
					if len(s) >= 12 {
						curveTo(s[0], s[1], s[2], s[3], s[4], s[5])
						curveTo(s[6], s[7], s[8], s[9], s[10], s[11])
					}
				case 34: // hflex: dx1 dx2 dy2 dx3 dx4 dx5 dx6
					if len(s) >= 7 {
						curveTo(s[0], 0, s[1], s[2], s[3], 0)
						curveTo(s[4], 0, s[5], -s[2], s[6], 0)
					}
				case 36: // hflex1: dx1 dy1 dx2 dy2 dx3 dx4 dx5 dy5 dx6
					if len(s) >= 9 {
						curveTo(s[0], s[1], s[2], s[3], s[4], 0)
						curveTo(s[5], 0, s[6], s[7], s[8], -(s[1] + s[3] + s[7]))
					}
				case 37: // flex1: five points and a last coordinate
					if len(s) >= 11 {
						dx := s[0] + s[2] + s[4] + s[6] + s[8]
						dy := s[1] + s[3] + s[5] + s[7] + s[9]
						curveTo(s[0], s[1], s[2], s[3], s[4], s[5])
						if math.Abs(dx) > math.Abs(dy) {
							curveTo(s[6], s[7], s[8], s[9], s[10], -dy)
						} else {
							curveTo(s[6], s[7], s[8], s[9], -dx, s[10])
						}
					}
				}
				stack = stack[:0]
			default:
				stack = stack[:0]
			}
		}
		return nil
	}
	if err := run(c.charStrings[g]); err != nil {
		return nil, err
	}
	if open {
		out = append(out, Seg{Op: 'z'})
	}
	return out, nil
}

/*
 * TrueType
 */

func (f *Font) glyphData(g uint16) []byte {
	loca, glyf, head := f.tables["loca"], f.tables["glyf"], f.tables["head"]
	if len(head) < 54 {
		return nil
	}
	var s, e int
	if be16(head, 50) == 0 {
		i := int(g) * 2
		if i+4 > len(loca) {
			return nil
		}
		s, e = int(be16(loca, i))*2, int(be16(loca, i+2))*2
	} else {
		i := int(g) * 4
		if i+8 > len(loca) {
			return nil
		}
		s, e = int(be32(loca, i)), int(be32(loca, i+4))
	}
	if s < 0 || e <= s || e > len(glyf) {
		return nil
	}
	return glyf[s:e]
}

// glyfOutline reads a TrueType glyph, a composite one by reading its parts.
func (f *Font) glyfOutline(g uint16, depth int) ([]Seg, error) {
	if depth > 8 {
		return nil, errors.New("sfnt: composite glyph nested too deep")
	}
	b := f.glyphData(g)
	if len(b) < 10 {
		return nil, nil // a space
	}
	n := int(int16(be16(b, 0)))
	if n < 0 {
		return f.compositeOutline(b, depth)
	}
	p := 10
	if p+2*n+2 > len(b) {
		return nil, errors.New("sfnt: glyph runs past its end")
	}
	ends := make([]int, n)
	for i := range ends {
		ends[i] = int(be16(b, p))
		p += 2
	}
	points := 0
	if n > 0 {
		points = ends[n-1] + 1
	}
	p += 2 + int(be16(b, p)) // instructions
	flags := make([]byte, 0, points)
	for len(flags) < points && p < len(b) {
		fl := b[p]
		p++
		flags = append(flags, fl)
		if fl&8 != 0 && p < len(b) {
			for r := int(b[p]); r > 0 && len(flags) < points; r-- {
				flags = append(flags, fl)
			}
			p++
		}
	}
	if len(flags) < points {
		return nil, errors.New("sfnt: glyph runs past its end")
	}
	coords := func(short, same byte) ([]float64, error) {
		out := make([]float64, points)
		v := 0
		for i, fl := range flags {
			switch {
			case fl&short != 0:
				if p >= len(b) {
					return nil, errors.New("sfnt: glyph runs past its end")
				}
				d := int(b[p])
				p++
				if fl&same == 0 {
					d = -d
				}
				v += d
			case fl&same == 0:
				if p+2 > len(b) {
					return nil, errors.New("sfnt: glyph runs past its end")
				}
				v += int(int16(be16(b, p)))
				p += 2
			}
			out[i] = float64(v)
		}
		return out, nil
	}
	xs, err := coords(2, 16)
	if err != nil {
		return nil, err
	}
	ys, err := coords(4, 32)
	if err != nil {
		return nil, err
	}

	var out []Seg
	start := 0
	for _, end := range ends {
		out = append(out, quadContour(xs[start:end+1], ys[start:end+1], flags[start:end+1])...)
		start = end + 1
	}
	return out, nil
}

// quadContour turns one TrueType contour — points on the curve and control
// points off it, with an on-curve point implied between two off-curve ones
// — into moves, lines and cubic curves.
func quadContour(xs, ys []float64, flags []byte) []Seg {
	n := len(xs)
	if n == 0 {
		return nil
	}
	on := func(i int) bool { return flags[i]&1 != 0 }
	pt := func(i int) [2]float64 { return [2]float64{xs[i], ys[i]} }
	mid := func(a, b [2]float64) [2]float64 { return [2]float64{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2} }

	// Start on a point that is on the curve: the first if it is, else the
	// last if that is, else the one implied between them.
	var start [2]float64
	var order []int
	switch {
	case on(0):
		start = pt(0)
		for i := 1; i < n; i++ {
			order = append(order, i)
		}
	case on(n - 1):
		start = pt(n - 1)
		for i := 0; i < n-1; i++ {
			order = append(order, i)
		}
	default:
		start = mid(pt(n-1), pt(0))
		for i := 0; i < n; i++ {
			order = append(order, i)
		}
	}
	out := []Seg{{Op: 'm', P: [3][2]float64{start}}}
	cur := start
	quad := func(q, to [2]float64) {
		c1 := [2]float64{cur[0] + 2.0/3*(q[0]-cur[0]), cur[1] + 2.0/3*(q[1]-cur[1])}
		c2 := [2]float64{to[0] + 2.0/3*(q[0]-to[0]), to[1] + 2.0/3*(q[1]-to[1])}
		out = append(out, Seg{Op: 'c', P: [3][2]float64{c1, c2, to}})
		cur = to
	}
	var q *[2]float64
	for _, i := range order {
		p := pt(i)
		switch {
		case on(i) && q != nil:
			quad(*q, p)
			q = nil
		case on(i):
			cur = p
			out = append(out, Seg{Op: 'l', P: [3][2]float64{p}})
		case q != nil:
			quad(*q, mid(*q, p))
			q = &p
		default:
			q = &p
		}
	}
	if q != nil {
		quad(*q, start)
	}
	return append(out, Seg{Op: 'z'})
}

// compositeOutline reads a glyph made of other glyphs, each moved and
// perhaps scaled into place.
func (f *Font) compositeOutline(b []byte, depth int) ([]Seg, error) {
	var out []Seg
	p := 10
	for {
		if p+4 > len(b) {
			return out, nil
		}
		flags, g := be16(b, p), be16(b, p+2)
		p += 4
		var dx, dy float64
		if flags&1 != 0 {
			if p+4 > len(b) {
				return out, nil
			}
			dx, dy = float64(int16(be16(b, p))), float64(int16(be16(b, p+2)))
			p += 4
		} else {
			if p+2 > len(b) {
				return out, nil
			}
			dx, dy = float64(int8(b[p])), float64(int8(b[p+1]))
			p += 2
		}
		if flags&2 == 0 {
			dx, dy = 0, 0 // matched points, which nothing here needs
		}
		f2 := func(i int) float64 { return float64(int16(be16(b, i))) / 16384 }
		a, bb, c, d := 1.0, 0.0, 0.0, 1.0
		switch {
		case flags&8 != 0 && p+2 <= len(b):
			a = f2(p)
			d = a
			p += 2
		case flags&0x40 != 0 && p+4 <= len(b):
			a, d = f2(p), f2(p+2)
			p += 4
		case flags&0x80 != 0 && p+8 <= len(b):
			a, bb, c, d = f2(p), f2(p+2), f2(p+4), f2(p+6)
			p += 8
		}
		part, err := f.glyfOutline(g, depth+1)
		if err != nil {
			return nil, err
		}
		for _, s := range part {
			for k := range s.P {
				x, y := s.P[k][0], s.P[k][1]
				s.P[k] = [2]float64{a*x + c*y + dx, bb*x + d*y + dy}
			}
			out = append(out, s)
		}
		if flags&0x20 == 0 {
			return out, nil
		}
	}
}
