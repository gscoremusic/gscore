/*
 * margindrawing_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pdf

import (
	"bytes"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
)

// A box drawn in the margin beside a staff, and the arrow from it to the
// staff, are printed: each in its own colour, once, on the paper.
func TestADrawingInTheMarginIsPrinted(t *testing.T) {
	s := buildDemo()
	s.Parts[0].Measures[0].Drawings = []model.Drawing{
		{Shape: model.DrawRect, Margin: true, Colour: "#ff0080",
			Points: []model.DrawPoint{{X: -9, Y: -1}, {X: -3, Y: 3}}},
		{Shape: model.DrawLine, Margin: true, Colour: "#0080ff",
			Points: []model.DrawPoint{{X: -3, Y: 1}, {X: -0.5, Y: 2}}},
	}
	s.Engraving = map[string]float64{"leftRoom": 10}

	eopt := engrave.DefaultOptions()
	eopt.Mode = engrave.Paginated
	eopt.LineWidth = 76
	eopt.ShowPartNames = true
	lay := engrave.Engrave(s, eopt)

	// Left of the staff, and not off the left of the page.
	var box *engrave.Shape
	for i := range lay.Shapes {
		if lay.Shapes[i].ID == "0:0:0" {
			box = &lay.Shapes[i]
		}
	}
	if box == nil {
		t.Fatal("the box was not engraved")
	}
	staff := 0.0
	for _, h := range lay.Hits {
		if h.Part == 0 && h.Measure == 0 {
			staff = h.StaffLeft
		}
	}
	for _, x := range box.X {
		if x < lay.Inset || x >= staff {
			t.Errorf("the box reaches x %.2f: the page begins at %.2f and the staff at %.2f", x, lay.Inset, staff)
		}
	}

	var buf bytes.Buffer
	if err := Render(&buf, lay, DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	if n := countOp(t, out, "1.000 0.000 0.502 RG\n"); n != 1 {
		t.Errorf("the box was drawn %d times in the PDF, want once", n)
	}
	if n := countOp(t, out, "0.000 0.502 1.000 RG\n"); n != 1 {
		t.Errorf("the arrow's line was drawn %d times in the PDF, want once", n)
	}
}
