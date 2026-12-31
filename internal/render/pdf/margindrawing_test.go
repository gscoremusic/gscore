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

// Words drawn by hand are printed, in their colour, a line at a time, and
// the box the editor picks them up by is not.
func TestWordsDrawnByHandArePrinted(t *testing.T) {
	render := func(d ...model.Drawing) []byte {
		s := buildDemo()
		s.Parts[0].Measures[0].Drawings = d
		s.Engraving = map[string]float64{"leftRoom": 12}
		eopt := engrave.DefaultOptions()
		eopt.Mode = engrave.Paginated
		eopt.LineWidth = 76
		eopt.ShowPartNames = true
		var buf bytes.Buffer
		if err := Render(&buf, engrave.Engrave(s, eopt), DefaultOptions()); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	plain := render()
	out := render(model.Drawing{Shape: model.DrawText, Margin: true, Colour: "#ff0080",
		Text: "For drums\nsolo only", Face: model.FontSans, Thick: true,
		Points: []model.DrawPoint{{X: -11, Y: -1}}})
	// The colour is set for filling, once a line of words.
	const pink = "1.000 0.000 0.502 rg\n"
	if n := countOp(t, out, pink) - countOp(t, plain, pink); n != 2 {
		t.Errorf("the words' colour was set %d times, want once for each of two lines", n)
	}
	if !bytes.Contains(out, []byte("/Helvetica-Bold")) || bytes.Contains(plain, []byte("/Helvetica-Bold")) {
		t.Error("the words are not in the face they were set in")
	}
	// Nothing is stroked or filled for the box round them: the page has
	// as many painted paths as it had without the words.
	for _, op := range []string{" S\n", " f\n", " B\n", "\nn\n"} {
		if a, b := countOp(t, out, op), countOp(t, plain, op); a != b {
			t.Errorf("%q painted %d times with the words and %d without", op, a, b)
		}
	}
}
