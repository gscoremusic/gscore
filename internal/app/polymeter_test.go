/*
 * polymeter_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Staves in meters of their own: an alto in 5/4, a second saxophone in 7/4
 * and a bass in 4/4, on one quarter note. Each staff draws its own barlines
 * solid and the others' dashed, and a note held over another staff's
 * barline is tied across it.
 */

package app

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/format/gscore"
	"github.com/stricaud/gscore/internal/model"
)

// threeMeters is three staves, set to 5/4, 7/4 and 4/4 one by one.
func threeMeters(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	h.post("/api/addstaff?sound=wind.reed.saxophone.alto")
	h.post("/api/addstaff?sound=strings.contrabass")
	if n := len(h.app.score.Parts); n != 3 {
		t.Fatalf("%d staves, want 3", n)
	}
	h.post("/api/staff?part=0&staff=1&time=5/4")
	h.post("/api/staff?part=1&staff=1&time=7/4")
	h.post("/api/staff?part=2&staff=1&time=4/4")
	return h
}

func TestAStaffCanBeGivenAMeterOfItsOwn(t *testing.T) {
	h := threeMeters(t)
	s := h.app.score
	if !s.Polymetric() {
		t.Fatal("the score is not polymetric")
	}
	for i, want := range []int{5, 7, 4} {
		if got := s.Parts[i].MeterOfBar(0).Beats; got != want {
			t.Errorf("staff %d is in %d/4, want %d/4", i+1, got, want)
		}
	}
	// The first bar ends where the first of them does, at the bass's.
	if got := s.Parts[0].TimeAt(0).BarDuration(); got.Cmp(model.Duration{Num: 1, Den: 1}) != 0 {
		t.Errorf("the first bar lasts %v, want a whole note", got)
	}
}

func TestTypingAcrossAnotherStaffsBarlineTiesTheNote(t *testing.T) {
	h := threeMeters(t)
	// Three quarters and a half on the alto: its whole first bar of 5/4,
	// over the bass's barline at the fourth beat.
	var last map[string]any
	for range 3 {
		last = h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=a4")
	}
	last = h.post("/api/insert?part=0&measure=0&at=-1&dur=half&kind=note&pitch=b4")
	p := h.app.score.Parts[0]
	if got := len(p.Measures[0].Voices[0].Elements); got != 4 {
		t.Fatalf("the first bar has %d notes, want 4", got)
	}
	held := p.Measures[0].Voices[0].Elements[3].(*model.Note)
	on := p.Measures[1].Voices[0].Elements[0].(*model.Note)
	if !held.TieStart || !on.Carried || held.Dur.Cmp(model.Duration{Num: 1, Den: 4}) != 0 {
		t.Errorf("the half note is %v tied %v, and goes on as %+v", held.Dur, held.TieStart, on)
	}
	// The cursor is after the whole of it, not between the two halves.
	if last["measure"].(float64) != 1 || last["at"].(float64) != 1 {
		t.Errorf("the cursor is at bar %v, place %v; want after the tied-on quarter", last["measure"], last["at"])
	}
	// So the next note goes after it: the bar from the fourth beat to the
	// fifth is full, and the C is the first of the 7/4's barline's bar.
	h.post("/api/insert?part=0&measure=1&at=1&dur=quarter&kind=note&pitch=c5")
	if got := line(p, 1) + " | " + line(p, 2); got != "B4 | C5" {
		t.Errorf("the alto's second and third bars read %q", got)
	}
}

// line is the pitches in one bar of a staff, for reading a test.
func line(p *model.Part, bar int) string {
	var b bytes.Buffer
	for i, el := range p.Measures[bar].Voices[0].Elements {
		if i > 0 {
			b.WriteByte(' ')
		}
		if n, ok := el.(*model.Note); ok {
			b.WriteString(n.Pitch.String())
		} else {
			b.WriteString("r")
		}
	}
	return b.String()
}

func TestEachStaffDrawsItsOwnBarlinesAndDashesTheOthers(t *testing.T) {
	h := threeMeters(t)
	for range 10 {
		h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=a4")
	}
	opt := engrave.DefaultOptions()
	opt.WriteAhead = false
	lay := engrave.Engrave(h.app.score, opt)
	solid, dashed := 0, 0
	for _, l := range lay.Lines {
		if l.X1 != l.X2 || l.Y2-l.Y1 < 3.5 || l.Y2-l.Y1 > 4.5 {
			continue // not a barline through one staff
		}
		if l.Dash > 0 {
			dashed++
		} else {
			solid++
		}
	}
	if solid == 0 || dashed == 0 {
		t.Errorf("%d solid and %d dashed barlines; want some of each", solid, dashed)
	}
	// Each staff writes its own meter.
	var meters []string
	for _, g := range lay.Glyphs {
		if len(g.Name) > 7 && g.Name[:7] == "timeSig" {
			meters = append(meters, g.Name)
		}
	}
	for _, want := range []string{"timeSig5", "timeSig7", "timeSig4"} {
		found := false
		for _, m := range meters {
			if m == want {
				found = true
			}
		}
		if !found {
			t.Errorf("no %s drawn; the meters are %v", want, meters)
		}
	}
}

// barlineInk is what is drawn at the first barline of a polymetric score,
// read down the system: on each staff "solid", "dashed" or "none", and
// between each staff and the next whether a line runs through the gap.
func barlineInk(t *testing.T, s *model.Score) (staves []string, gaps []bool) {
	t.Helper()
	opt := engrave.DefaultOptions()
	opt.WriteAhead = false
	lay := engrave.Engrave(s, opt)
	var at []engrave.BarlinePos
	for _, b := range lay.Barlines {
		if b.Measure == 0 && !b.Before {
			at = append(at, b)
		}
	}
	if len(at) != len(s.Parts) {
		t.Fatalf("%d staves have a first barline, want %d", len(at), len(s.Parts))
	}
	// It is the bass's, which is how the window that changes it knows to
	// offer the saxophones a dashed line and the bass a plain one.
	for i, b := range at {
		if want := i < len(at)-1; b.Anothers != want {
			t.Errorf("staff %d: the line is another staff's: %v, want %v", i+1, b.Anothers, want)
		}
	}
	const near = 0.01
	inked := func(top, bottom float64) string {
		for _, l := range lay.Lines {
			if l.X1 != l.X2 || l.X1 < at[0].X-near || l.X1 > at[0].X+near ||
				l.Y1 > top+near || l.Y2 < bottom-near {
				continue
			}
			if l.Dash > 0 {
				return "dashed"
			}
			return "solid"
		}
		return "none"
	}
	for i, b := range at {
		staves = append(staves, inked(b.Top, b.Bottom))
		if i+1 < len(at) {
			// The middle of the gap, so a line on either staff is not it.
			mid := (b.Bottom + at[i+1].Top) / 2
			gaps = append(gaps, inked(mid-0.5, mid+0.5) != "none")
		}
	}
	return staves, gaps
}

// Reported from a chart with a bass in 6/4 under four staves in 7/4: the
// dashed line was made invisible on the top staff, and the bass lost its
// own barline with it, while the dashed line went on hanging from the top
// staff down to the piano.
func TestABarlineIsHiddenOnOneStaffOfAPolymetricScore(t *testing.T) {
	h := threeMeters(t)
	said := func() string {
		staves, gaps := barlineInk(t, h.app.score)
		out := ""
		for i, s := range staves {
			out += s
			if i < len(gaps) {
				if gaps[i] {
					out += " | "
				} else {
					out += " . "
				}
			}
		}
		return out
	}
	// The first barline is the bass's, at the fourth beat.
	if got, want := said(), "dashed | dashed | solid"; got != want {
		t.Fatalf("before anything is hidden: %s; want %s", got, want)
	}
	h.post("/api/barline?part=0&measure=0&style=none")
	if got, want := said(), "none . dashed | solid"; got != want {
		t.Errorf("hidden on the alto: %s; want %s", got, want)
	}
	h.post("/api/barline?part=1&measure=0&style=none")
	if got, want := said(), "none . none . solid"; got != want {
		t.Errorf("hidden on both saxophones: %s; want %s", got, want)
	}
	// Brought back on the one staff it is asked on.
	h.post("/api/barline?part=1&measure=0&style=single")
	if got, want := said(), "none . dashed | solid"; got != want {
		t.Errorf("brought back on the second saxophone: %s; want %s", got, want)
	}
	// A plain barline chosen again where it is drawn already leaves the
	// alto's hidden.
	h.post("/api/barline?part=2&measure=0&style=single")
	if got := h.app.score.Parts[0].Measures[0].RightBarline; got != model.BarNone {
		t.Errorf("the alto's hidden barline became %v", got)
	}
	// A repeat is everybody's.
	h.post("/api/barline?part=2&measure=0&style=repeat-end")
	for i, p := range h.app.score.Parts {
		if got := p.Measures[0].RightBarline; got != model.BarRepeatEnd {
			t.Errorf("staff %d closes the bar with %v, want the repeat", i+1, got)
		}
	}
}

// Asked to remove another staff's barline, the score said "the meter
// changes at that barline; take the meter change away first", about a
// meter nobody can see or take away.
func TestABarlineOfAPolymetricScoreCannotBeRemovedAndSaysWhy(t *testing.T) {
	h := threeMeters(t)
	for range 10 {
		h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=a4")
	}
	bars := len(h.app.score.Parts[0].Measures)
	why := h.postFails("/api/joinmeasure?measure=0")
	if !strings.Contains(why, "different meters") || strings.Contains(why, "meter change") {
		t.Errorf("refused with %q", why)
	}
	if got := len(h.app.score.Parts[0].Measures); got != bars {
		t.Errorf("%d bars afterwards, want the %d there were", got, bars)
	}
}

// Where every staff counts with the others a barline is the system's, and
// hidden it is hidden down all of it.
func TestABarlineIsHiddenOnEveryStaffOfAnOrdinaryScore(t *testing.T) {
	h := newHarness(t)
	h.post("/api/addstaff?sound=strings.contrabass")
	h.post("/api/barline?part=0&measure=0&style=none")
	for i, p := range h.app.score.Parts {
		if got := p.Measures[0].RightBarline; got != model.BarNone {
			t.Errorf("staff %d closes the bar with %v, want nothing", i+1, got)
		}
	}
}

func TestAPolymetricScoreIsSavedAndReadBack(t *testing.T) {
	h := threeMeters(t)
	for range 3 {
		h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=a4")
	}
	h.post("/api/insert?part=0&measure=0&at=-1&dur=half&kind=note&pitch=b4")
	var buf bytes.Buffer
	if err := gscore.Write(&buf, h.app.score, nil); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("GSCORE_POLY_OUT"); path != "" {
		_ = os.WriteFile(path, buf.Bytes(), 0o644)
	}
	back, _, err := gscore.Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if !back.Polymetric() || back.Parts[1].MeterOfBar(0).Beats != 7 {
		t.Fatalf("read back, the second staff is in %v", back.Parts[1].MeterOfBar(0))
	}
	on := back.Parts[0].Measures[1].Voices[0].Elements[0].(*model.Note)
	if !on.Carried {
		t.Error("read back, the tied-on quarter is not carried")
	}
	// And laid out again it is the same score.
	before := buf.String()
	back.Regrid()
	var again bytes.Buffer
	_ = gscore.Write(&again, back, nil)
	if again.String() != before {
		t.Error("read back and laid out again, the score changed")
	}
}

func TestANoteTiedOverAnotherStaffsBarlineIsPlayedOnce(t *testing.T) {
	h := threeMeters(t)
	for range 3 {
		h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=a4")
	}
	h.post("/api/insert?part=0&measure=0&at=-1&dur=half&kind=note&pitch=b4")
	// And the bass under it, a quarter a beat, for the clock.
	for range 5 {
		h.post("/api/insert?part=2&measure=0&at=-1&dur=quarter&kind=note&pitch=c3")
	}
	var alto, bass []Event
	for _, e := range buildPlayback(h.app.score).Events {
		switch e.Part {
		case 0:
			alto = append(alto, e)
		case 2:
			bass = append(bass, e)
		}
	}
	if len(alto) != 4 {
		t.Fatalf("the alto plays %d notes, want 4: %+v", len(alto), alto)
	}
	// The B begins on the fourth beat, as the bass's fourth quarter does,
	// and lasts twice as long.
	if len(bass) != 5 {
		t.Fatalf("the bass plays %d notes, want 5", len(bass))
	}
	if b := alto[3]; b.Start != bass[3].Start || b.Dur < 1.9*bass[3].Dur || b.Dur > 2.1*bass[3].Dur {
		t.Errorf("the held B plays from %v for %v; the bass's fourth beat is at %v for %v",
			b.Start, b.Dur, bass[3].Start, bass[3].Dur)
	}
}

func TestAStaffsOwnMeterIsUndone(t *testing.T) {
	h := threeMeters(t)
	h.post("/api/staff?part=2&staff=1&time=2/4&at=0")
	if got := h.app.score.Parts[2].MeterOfBar(0).Beats; got != 2 {
		t.Fatalf("the bass is in %d/4, want 2/4", got)
	}
	h.post("/api/undo")
	if got := h.app.score.Parts[2].MeterOfBar(0).Beats; got != 4 {
		t.Errorf("undone, the bass is in %d/4, want 4/4 again", got)
	}
}

// altoLine is the alto's music bar by bar: each length, "~" where it is
// tied over, "+" before a piece carried on from a cut.
func altoLine(h *harness) string {
	var bars []string
	for _, m := range h.app.score.Parts[0].Measures {
		var els []string
		for _, el := range m.Voices[0].Elements {
			w := el.Duration().String()
			if carried(el) {
				w = "+" + w
			}
			if n, ok := el.(*model.Note); ok && n.TieStart {
				w += "~"
			}
			els = append(els, w)
		}
		bars = append(bars, strings.Join(els, " "))
	}
	return strings.Join(bars, " | ")
}

// The dot goes round on a staff of a polymetric score as it does anywhere:
// one, two, three, and none again. The second dot used to come out as a
// dotted quarter tied to a sixteenth, and the third press then dotted the
// dotted quarter alone with the sixteenth still tied on — a half note.
func TestTheDotGoesRoundInAPolymetricScore(t *testing.T) {
	h := threeMeters(t)
	h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=a4")
	h.post("/api/insert?part=0&measure=0&at=-1&dur=eighth&kind=note&pitch=b4")
	for _, want := range []string{"3/8 1/8", "7/16 1/8", "15/32 1/8", "1/4 1/8"} {
		h.post("/api/dot?part=0&measure=0&at=1")
		got := altoLine(h)
		if got, _, _ = strings.Cut(got, " |"); got != want {
			t.Fatalf("the alto reads %q, want %q", got, want)
		}
	}
}

// A note cut at another staff's barline is one note, and the dot is given
// to the whole of it whichever piece was picked up.
func TestTheDotIsGivenToTheWholeOfANoteCutAtABarline(t *testing.T) {
	h := threeMeters(t)
	for range 3 {
		h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=a4")
	}
	h.post("/api/insert?part=0&measure=0&at=-1&dur=half&kind=note&pitch=b4")
	if got, want := altoLine(h), "1/4 1/4 1/4 1/4~ | +1/4"; !strings.HasPrefix(got, want) {
		t.Fatalf("before any dot the alto reads %q, want %q", got, want)
	}
	// The piece that is struck: a dotted half, cut at the bass's barline
	// and again at the alto's own, a beat later.
	h.post("/api/dot?part=0&measure=0&at=4")
	if got, want := altoLine(h), "1/4 1/4 1/4 1/4~ | +1/4~ | +1/4"; !strings.HasPrefix(got, want) {
		t.Fatalf("dotted, the alto reads %q, want %q", got, want)
	}
	// And the piece tied on after the barline: the second dot, on the
	// same note.
	h.post("/api/dot?part=0&measure=1&at=1")
	total := model.Duration{Num: 0, Den: 1}
	for i, m := range h.app.score.Parts[0].Measures {
		for j, el := range m.Voices[0].Elements {
			if (i == 0 && j == 3) || carried(el) {
				total = total.Add(el.Duration())
			}
		}
	}
	if want := (model.Duration{Num: 7, Den: 8}); total.Cmp(want) != 0 {
		t.Errorf("dotted twice the note lasts %s, want %s: %s", total, want, altoLine(h))
	}
}

// A quarter tied to a sixteenth is no one note, so there is nothing to
// give a dot to but the piece picked up — and the sixteenth is then let go
// of it, or the two would be read back as one note with one dot too many.
func TestTheDotOnALengthNoNoteSpellsIsGivenToThePiece(t *testing.T) {
	h := threeMeters(t)
	h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=note&pitch=a4")
	h.post("/api/insert?part=0&measure=0&at=-1&dur=eighth&kind=note&pitch=b4")
	els := h.app.score.Parts[0].Measures[0].Voices[0].Elements
	setDuration(els[0], model.Duration{Num: 5, Den: 16})
	h.app.score.Regrid()
	if got, want := altoLine(h), "1/4~ +1/16 1/8"; !strings.HasPrefix(got, want) {
		t.Fatalf("five sixteenths read %q, want %q", got, want)
	}
	h.post("/api/dot?part=0&measure=0&at=1")
	if got, want := altoLine(h), "3/8~ 1/16 1/8"; !strings.HasPrefix(got, want) {
		t.Errorf("dotted, the alto reads %q, want %q", got, want)
	}
}
