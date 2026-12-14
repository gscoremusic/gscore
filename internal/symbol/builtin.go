/*
 * builtin.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package symbol

import (
	"fmt"
	"math"
	"strings"
)

// Symbols every score has without anybody drawing them.
//
// Marks that are part of how music is worked on but that no music font
// carries, because they are not notation: they are what a player pencils in
// at a rehearsal. A registry that has not been given one of these by name
// finds it here, so a score that uses one draws it on any machine — and a
// score saved with one carries the drawing in its file, as it would any
// other symbol, so it still draws in a version of the program without it.

// Glasses is the pair of spectacles written over a bar to say "watch":
// look up at the conductor, or mind what happens here.
const Glasses = "glasses"

var builtins = map[string]*Symbol{
	Glasses: {Name: Glasses, Kind: FromVector, Path: glassesPath(), Advance: 5.7, Source: Builtin},
}

// Builtins lists the symbols every registry finds, in order of name.
func Builtins() []*Symbol {
	return []*Symbol{builtins[Glasses]}
}

// glassesPath draws the spectacles: two rims, the bridge over the nose
// between them, and the start of each arm.
//
// In staff spaces from the left edge, the middle on the position the
// symbol is placed at, as a drawing read from a file is. Every rim is one
// outline that goes round the outside and back round the inside the other
// way, so the inside is left empty: a printer fills each outline of a path
// on its own, and a hole that is a separate outline would be filled in.
func glassesPath() string {
	const (
		lens  = 1.0  // how wide each rim is across, from its middle
		tall  = 0.85 // and how tall
		rim   = 0.26 // the weight of the rim, as heavy as a beam is
		apart = 1.32 // from the middle of the pair to each lens's middle
		mid   = 2.85 // the middle of the pair, from the left edge
	)
	var b strings.Builder
	pt := func(cmd string, x, y float64) {
		fmt.Fprintf(&b, "%s%.3f %.3f ", cmd, x, y)
	}
	ellipse := func(cx, cy, rx, ry float64, back bool) [][2]float64 {
		const n = 40
		out := make([][2]float64, n)
		for i := range out {
			t := 2 * math.Pi * float64(i) / n
			if back {
				t = -t
			}
			out[i] = [2]float64{cx + rx*math.Cos(t), cy + ry*math.Sin(t)}
		}
		return out
	}
	for _, side := range []float64{-1, 1} {
		cx := mid + side*apart
		outer := ellipse(cx, 0, lens, tall, false)
		inner := ellipse(cx, 0, lens-rim, tall-rim, true)
		pt("M", outer[0][0], outer[0][1])
		for _, p := range outer[1:] {
			pt("L", p[0], p[1])
		}
		pt("L", outer[0][0], outer[0][1])
		for _, p := range inner {
			pt("L", p[0], p[1])
		}
		pt("L", inner[0][0], inner[0][1])
		b.WriteString("Z ")
	}
	// The bridge, an arch from rim to rim, drawn the same way round as the
	// rims' outsides so that where it overlaps them stays filled.
	inEdge := apart - lens + rim/2
	const n = 16
	var top, bot [][2]float64
	for i := 0; i <= n; i++ {
		t := float64(i) / n
		x := mid - inEdge + 2*inEdge*t
		lift := math.Sin(math.Pi * t)
		top = append(top, [2]float64{x, -0.14 - 0.36*lift})
		bot = append(bot, [2]float64{x, 0.1 - 0.36*lift})
	}
	pt("M", top[0][0], top[0][1])
	for _, p := range top[1:] {
		pt("L", p[0], p[1])
	}
	for i := len(bot) - 1; i >= 0; i-- {
		pt("L", bot[i][0], bot[i][1])
	}
	b.WriteString("Z ")
	// The arms, a short way out from the top of each rim and back.
	for _, side := range []float64{-1, 1} {
		x0 := mid + side*(apart+lens-0.08)
		x1 := mid + side*(apart+lens+0.55)
		y0, y1 := -0.35, -0.65
		w := rim / 2
		quad := [][2]float64{{x0, y0 - w}, {x1, y1 - w}, {x1, y1 + w}, {x0, y0 + w}}
		if side < 0 {
			quad[0], quad[1], quad[2], quad[3] = quad[1], quad[0], quad[3], quad[2]
		}
		pt("M", quad[0][0], quad[0][1])
		for _, p := range quad[1:] {
			pt("L", p[0], p[1])
		}
		b.WriteString("Z ")
	}
	return strings.TrimSpace(b.String())
}
