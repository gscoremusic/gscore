package app

import (
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// Drawing over a bar, taking a drawing away, clearing bars, and undoing:
// the round a pencil goes through at a rehearsal.
func TestDrawingOverTheBars(t *testing.T) {
	h := newHarness(t)
	h.bars(3)
	ms := h.app.score.Parts[0].Measures
	circle := `{"shape":"ellipse","points":[{"x":0.1,"y":-1},{"x":0.9,"y":5}],"colour":"#cc0000","fill":"dotted","transparency":0.5}`
	arrow := `{"shape":"line","arrowEnd":true,"points":[{"x":0.2,"y":-3},{"x":1.4,"y":-2}]}`
	h.postBody("/api/drawing?op=add&part=0&measure=0", circle)
	h.postBody("/api/drawing?op=add&part=0&measure=0", arrow)
	h.postBody("/api/drawing?op=add&part=0&measure=2", arrow)
	if len(ms[0].Drawings) != 2 || ms[0].Drawings[0].Colour != "#cc0000" || len(ms[2].Drawings) != 1 {
		t.Fatalf("drawings %+v / %+v", ms[0].Drawings, ms[2].Drawings)
	}
	// The editor finds them on the page by name.
	if svg := h.get("/score.svg"); !strings.Contains(svg, `data-drawing="0:0:1"`) {
		t.Error("the arrow is not on the page under its name")
	}

	h.post("/api/drawing?op=remove&part=0&measure=0&index=0")
	if len(ms[0].Drawings) != 1 || !ms[0].Drawings[0].ArrowEnd {
		t.Fatalf("after taking the circle away: %+v", ms[0].Drawings)
	}
	h.post("/api/undo")
	if ms := h.app.score.Parts[0].Measures; len(ms[0].Drawings) != 2 {
		t.Errorf("undo left %d drawings, want the circle back", len(ms[0].Drawings))
	}

	h.post("/api/drawing?op=clear&bars=0:0,0:2")
	ms = h.app.score.Parts[0].Measures
	if ms[0].Drawings != nil || ms[2].Drawings != nil {
		t.Error("clearing the bars left drawings on them")
	}

	for _, bad := range []string{
		`{"shape":"spiral","points":[{"x":0},{"x":1}]}`,
		`{"shape":"line","points":[{"x":0}]}`,
		`{"shape":"line","colour":"red\" onclick=\"x","points":[{"x":0},{"x":1}]}`,
		`{"shape":"rect","fill":"solid","transparency":2,"points":[{"x":0},{"x":1}]}`,
		`not json`,
	} {
		if msg := h.postBodyFails("/api/drawing?op=add&part=0&measure=0", bad); msg == "" {
			t.Errorf("%s was accepted", bad)
		}
	}
	if msg := h.postFails("/api/drawing?op=remove&part=0&measure=1&index=0"); msg == "" {
		t.Error("taking away a drawing that is not there was accepted")
	}
}

// A drawing picked up is moved by the arrow keys: every point of it, so
// far across in bars and so far down in spaces.
func TestADrawingIsMoved(t *testing.T) {
	h := newHarness(t)
	h.bars(2)
	h.postBody("/api/drawing?op=add&part=0&measure=0",
		`{"shape":"line","points":[{"x":0.25,"y":-2},{"x":0.75,"y":-1}]}`)
	h.post("/api/drawing?op=move&part=0&measure=0&index=0&dx=0.125&dy=-0.5")
	d := h.app.score.Parts[0].Measures[0].Drawings[0]
	if d.Points[0].X != 0.375 || d.Points[0].Y != -2.5 || d.Points[1].X != 0.875 || d.Points[1].Y != -1.5 {
		t.Errorf("moved to %+v", d.Points)
	}
	h.post("/api/undo")
	if d := h.app.score.Parts[0].Measures[0].Drawings[0]; d.Points[0].X != 0.25 {
		t.Errorf("undo left it at %+v", d.Points)
	}
	for _, bad := range []string{"dx=1", "dx=x&dy=0", "dx=NaN&dy=0", "dx=0&dy=1e9"} {
		if msg := h.postFails("/api/drawing?op=move&part=0&measure=0&index=0&" + bad); msg == "" {
			t.Errorf("%s was taken", bad)
		}
	}
}

// A drawing picked up takes the look the panel gives it — a fill, a colour,
// how see-through — and keeps its shape and its place.
func TestADrawingIsRestyled(t *testing.T) {
	h := newHarness(t)
	h.bars(2)
	h.postBody("/api/drawing?op=add&part=0&measure=0",
		`{"shape":"ellipse","points":[{"x":0.1,"y":-1},{"x":0.9,"y":5}]}`)
	h.postBody("/api/drawing?op=style&part=0&measure=0&index=0",
		`{"fill":"solid","fillColour":"#ff8800","transparency":0.4}`)
	d := h.app.score.Parts[0].Measures[0].Drawings[0]
	if d.Fill != "solid" || d.FillColour != "#ff8800" || d.Transparency != 0.4 || d.Shape != "ellipse" || len(d.Points) != 2 {
		t.Errorf("restyled to %+v", d)
	}
	if got := h.get("/api/drawing?op=get&part=0&measure=0&index=0"); !strings.Contains(got, `"fillColour":"#ff8800"`) {
		t.Errorf("read back as %s", got)
	}
	h.post("/api/undo")
	if d := h.app.score.Parts[0].Measures[0].Drawings[0]; d.Fill != "" {
		t.Errorf("undo left the fill %q", d.Fill)
	}
	for _, bad := range []string{
		`{"shape":"rect"}`,
		`{"points":[]}`,
		`{"fill":"plaid"}`,
		`{"colour":"red"}`,
		`{"transparency":"lots"}`,
	} {
		if msg := h.postBodyFails("/api/drawing?op=style&part=0&measure=0&index=0", bad); msg == "" {
			t.Errorf("%s was taken", bad)
		}
	}
}

// A drawing beside the staff is kept as one in the margin, moved across by
// spaces and not by bars, and still one in the margin after its line is
// changed.
func TestADrawingInTheMargin(t *testing.T) {
	h := newHarness(t)
	h.bars(2)
	h.postBody("/api/drawing?op=add&part=0&measure=0",
		`{"shape":"rect","margin":true,"points":[{"x":-9,"y":-1},{"x":-3,"y":3}]}`)
	d := h.app.score.Parts[0].Measures[0].Drawings[0]
	if !d.Margin {
		t.Fatalf("kept as %+v, not in the margin", d)
	}
	h.post("/api/drawing?op=move&part=0&measure=0&index=0&dx=0.02&spaces=1.5&dy=-0.5")
	d = h.app.score.Parts[0].Measures[0].Drawings[0]
	if d.Points[0].X != -7.5 || d.Points[1].X != -1.5 || d.Points[0].Y != -1.5 {
		t.Errorf("moved to %+v, want a space and a half across", d.Points)
	}
	if msg := h.postFails("/api/drawing?op=move&part=0&measure=0&index=0&dx=0.02&dy=0"); msg == "" {
		t.Error("moved across by bars, which a drawing in the margin is not measured in")
	}
	h.postBody("/api/drawing?op=style&part=0&measure=0&index=0", `{"stroke":"dashed","colour":"#cc0000"}`)
	d = h.app.score.Parts[0].Measures[0].Drawings[0]
	if !d.Margin || d.Colour != "#cc0000" {
		t.Errorf("after changing its line: %+v", d)
	}
	if svg := h.get("/score.svg"); !strings.Contains(svg, `data-drawing="0:0:0"`) {
		t.Error("the box is not on the page")
	}
}

// Words are a drawing: written where they are put, changed in what they
// say and how they are set, and named on the page for the editor.
func TestWordsAreADrawing(t *testing.T) {
	h := newHarness(t)
	h.bars(2)
	h.postBody("/api/drawing?op=add&part=0&measure=0",
		`{"shape":"text","text":"For drums\nsolo only","size":1.2,"margin":true,"points":[{"x":-12,"y":-1}]}`)
	d := h.app.score.Parts[0].Measures[0].Drawings[0]
	if d.Shape != model.DrawText || d.Text != "For drums\nsolo only" || d.Size != 1.2 || !d.Margin {
		t.Fatalf("kept as %+v", d)
	}
	svg := h.get("/score.svg")
	if strings.Count(svg, `data-drawing="0:0:0">`) != 2 || !strings.Contains(svg, ">solo only</text>") {
		t.Error("the two lines are not on the page under the drawing's name")
	}
	if !strings.Contains(svg, `class="drawn-hit"`) {
		t.Error("nothing to pick the words up by")
	}
	h.postBody("/api/drawing?op=style&part=0&measure=0&index=0",
		`{"text":"Tacet","face":"sans","italic":true,"thick":true,"align":"centre","size":2.6,"colour":"#cc0000"}`)
	d = h.app.score.Parts[0].Measures[0].Drawings[0]
	if d.Text != "Tacet" || d.Face != "sans" || !d.Italic || !d.Thick || d.Align != model.DrawCentred ||
		d.Size != 2.6 || d.Colour != "#cc0000" || !d.Margin || len(d.Points) != 1 {
		t.Errorf("changed to %+v", d)
	}
	h.post("/api/undo")
	if d := h.app.score.Parts[0].Measures[0].Drawings[0]; d.Text != "For drums\nsolo only" || d.Italic {
		t.Errorf("undo left %+v", d)
	}
	for _, bad := range []string{`{"text":""}`, `{"face":"comic"}`, `{"align":"up"}`, `{"size":99}`} {
		if msg := h.postBodyFails("/api/drawing?op=style&part=0&measure=0&index=0", bad); msg == "" {
			t.Errorf("%s was taken", bad)
		}
	}
	// What only words have is not given to a line.
	h.postBody("/api/drawing?op=add&part=0&measure=0", `{"shape":"line","points":[{"x":0.1,"y":0},{"x":0.9,"y":0}]}`)
	for _, bad := range []string{`{"text":"x"}`, `{"italic":true}`, `{"face":"sans"}`} {
		if msg := h.postBodyFails("/api/drawing?op=style&part=0&measure=0&index=1", bad); msg == "" {
			t.Errorf("a line was given %s", bad)
		}
	}
	for _, bad := range []string{
		`{"shape":"text","points":[{"x":0,"y":0}]}`,
		`{"shape":"text","text":"   ","points":[{"x":0,"y":0}]}`,
		`{"shape":"text","text":"x","points":[]}`,
	} {
		if msg := h.postBodyFails("/api/drawing?op=add&part=0&measure=0", bad); msg == "" {
			t.Errorf("%s was accepted", bad)
		}
	}
}
