/*
 * page.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package dorico

import (
	"math"
	"strconv"

	"github.com/stricaud/gscore/internal/model"
)

// pageOf is the paper the project's full score is printed on, and how large.
//
// Each layout keeps its own: the page in points, the margins in points, and
// the staff space — how large a staff is drawn — in points too. The full
// score's is the one gscore's score is, the parts being gscore's to lay out
// afresh. Without it a score of twenty-five staves Dorico sets on A3 with a
// space of 3.9 points came out on A4 at gscore's own size, each system
// running over two pages and sixty-six pages in all for Dorico's twenty.
func pageOf(t *tree, root int32) model.Page {
	var page model.Page
	for _, l := range t.list(root, "layouts") {
		if t.str(l, "layoutType") != "kFullScoreLayout" {
			continue
		}
		lo := t.child(l, "layoutOptions")
		if lo < 0 {
			continue
		}
		num := func(n int32, name string) float64 {
			v, _ := strconv.ParseFloat(t.str(n, name), 64)
			return v
		}
		if space := num(lo, "defaultSpaceSize"); space > 0 {
			page.StaffSpace = space
		}
		ps := t.child(lo, "pageSizeAndMarginOptions")
		if ps < 0 {
			return page
		}
		w, h := mm(num(ps, "pageWidth")), mm(num(ps, "pageHeight"))
		if w > 0 && h > 0 {
			page.Landscape = w > h
			short, long := math.Min(w, h), math.Max(w, h)
			named := ""
			for _, p := range model.Papers {
				if math.Abs(p.Width-short) < 2 && math.Abs(p.Height-long) < 2 {
					named = p.Name
					break
				}
			}
			if named == "" {
				page.Paper = "custom"
				page.CustomWidth, page.CustomHeight = short, long
			} else if named != model.DefaultPaper {
				page.Paper = named
			}
		}
		if m := t.path(ps, "margins", "margins"); m >= 0 {
			// Inner and outer are the two sides of a bound page; a score
			// printed on one side of the sheet has the outer on the right.
			page.MarginLeft = mm(num(m, "inner"))
			page.MarginRight = mm(num(m, "outer"))
			page.MarginTop = mm(num(m, "top"))
			page.MarginBottom = mm(num(m, "bottom"))
		}
		return page
	}
	return page
}

// mm is a length in points, in millimetres.
func mm(points float64) float64 {
	return math.Round(points*25.4/72*10) / 10
}
