/*
 * grace_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
)

/*
 * Making a grace note.
 *
 * Everything else about them was here already — the model holds them, the
 * engraver sets them at cue size, playback steals their time, and both the
 * ABC and the Guitar Pro readers bring them in. There was no way to write
 * one. They could be imported and played and never made.
 *
 * The verb is "turn these notes into grace notes": the pitches are entered
 * with the note entry that exists, and then told to lean on the note after
 * them. A command carrying a pitch of its own would be a second way of
 * saying a pitch, with its own bugs about clefs and transposing staves.
 */

// graceOf is the group hanging on one element, or nil.
func graceOf(el model.Element) *model.GraceGroup {
	if mk := marksOfElement(el); mk != nil {
		return mk.Grace
	}
	return nil
}

// fails posts and expects a refusal, returning the reason given.
func (h *harness) fails(path string) string {
	h.t.Helper()
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
	if rec.Code == http.StatusOK {
		h.t.Fatalf("POST %s was meant to be refused", path)
	}
	return strings.TrimSpace(rec.Body.String())
}

func TestGraceNoteLeansOnTheNoteAfterIt(t *testing.T) {
	h := newHarness(t)
	h.note(0, 0, 2, "quarter") // the ornament
	h.note(0, 0, 4, "quarter") // the note it will lean on
	h.note(0, 0, 5, "quarter")

	h.post("/api/grace?part=0&measure=0&at=1")

	els := h.elements(0, 0)
	if len(els) != 2 {
		t.Fatalf("the bar holds %d elements, want 2: a grace note takes no "+
			"time and leaves the voice", len(els))
	}
	g := graceOf(els[0])
	if g == nil || len(g.Notes) != 1 {
		t.Fatalf("the first note carries %v, want one grace note", g)
	}
	if !g.Slashed {
		t.Error("the group is not slashed; a crush is the usual sense of the word")
	}
}

func TestSeveralNotesBecomeOneGroupInOrder(t *testing.T) {
	h := newHarness(t)
	for _, step := range []int{2, 3, 6} {
		h.note(0, 0, step, "quarter")
	}
	h.post("/api/grace?sel=0:0:0,0:0:1")

	els := h.elements(0, 0)
	if len(els) != 1 {
		t.Fatalf("the bar holds %d elements, want the one they lean on", len(els))
	}
	g := graceOf(els[0])
	if g == nil || len(g.Notes) != 2 {
		t.Fatalf("the note carries %v, want two grace notes", g)
	}
	// In the order they were written: an ornament played backwards is a
	// different ornament.
	if g.Notes[0].Pitch.Step >= g.Notes[1].Pitch.Step {
		t.Errorf("the group runs %v then %v, want the order they were written in",
			g.Notes[0].Pitch, g.Notes[1].Pitch)
	}
}

func TestAnAppoggiaturaIsNotSlashed(t *testing.T) {
	// The stroke is the difference between a crush before the beat and an
	// appoggiatura that takes its time from the note it leans on. A player
	// does two different things with them.
	h := newHarness(t)
	h.note(0, 0, 2, "quarter")
	h.note(0, 0, 4, "quarter")
	h.post("/api/grace?part=0&measure=0&at=1&slashed=0&make=1")
	if g := graceOf(h.elements(0, 0)[0]); g == nil || g.Slashed {
		t.Errorf("the group is %v, want one that is not slashed", g)
	}
}

func TestTheSlashCanBeChangedAfterwards(t *testing.T) {
	h := newHarness(t)
	h.note(0, 0, 2, "quarter")
	h.note(0, 0, 4, "quarter")
	h.post("/api/grace?part=0&measure=0&at=1")
	h.post("/api/grace?part=0&measure=0&at=1&slashed=0")
	if g := graceOf(h.elements(0, 0)[0]); g == nil || g.Slashed {
		t.Errorf("the group is %v, want the stroke taken off", g)
	}
}

func TestGraceNotesCanBeTakenOff(t *testing.T) {
	h := newHarness(t)
	h.note(0, 0, 2, "quarter")
	h.note(0, 0, 4, "quarter")
	h.post("/api/grace?part=0&measure=0&at=1")
	h.post("/api/grace?part=0&measure=0&at=1&grace=none")
	if g := graceOf(h.elements(0, 0)[0]); g != nil {
		t.Errorf("the note still carries %v", g)
	}
}

func TestAGraceNoteNeedsSomethingToLeanOn(t *testing.T) {
	h := newHarness(t)
	h.note(0, 0, 2, "quarter")
	if msg := h.fails("/api/grace?part=0&measure=0&at=1"); !strings.Contains(msg, "lean") {
		t.Errorf("refused with %q, want a word about what it leans on", msg)
	}
}

func TestAGraceNoteCannotLeanOnARest(t *testing.T) {
	h := newHarness(t)
	h.note(0, 0, 2, "quarter")
	h.post("/api/insert?part=0&measure=0&at=-1&dur=quarter&kind=rest")
	if msg := h.fails("/api/grace?part=0&measure=0&at=1"); !strings.Contains(msg, "rest") {
		t.Errorf("refused with %q, want a word about the rest", msg)
	}
}

func TestGraceNotesStayInOneBar(t *testing.T) {
	// "The note after it" stops meaning anything once the selection is
	// scattered over the score, so the command says so rather than taking
	// the first few and leaving the rest.
	h := newHarness(t)
	h.note(0, 0, 2, "quarter")
	h.post("/api/addmeasure")
	h.note(0, 1, 4, "quarter")
	msg := h.fails("/api/grace?sel=0:0:0,0:1:0")
	if !strings.Contains(msg, "one bar") {
		t.Errorf("refused with %q, want a word about the one bar", msg)
	}
}

func TestGraceNotesAreEngravedSmallAndFirst(t *testing.T) {
	// End to end, because the point of the command is a page: the editor
	// asks, the model holds, and the engraver has to draw the result at cue
	// size in front of the note it leans on. Anything short of that is a
	// field set in memory.
	h := newHarness(t)
	h.note(0, 0, 2, "eighth")
	h.note(0, 0, 3, "eighth")
	h.note(0, 0, 4, "half")
	h.post("/api/grace?sel=0:0:0,0:0:1")

	lay := engrave.Engrave(h.app.score, engrave.DefaultOptions())
	var small, full []engrave.Glyph
	for _, g := range lay.Glyphs {
		if !strings.HasPrefix(g.Name, "notehead") {
			continue
		}
		// A cue note is drawn at three fifths of the size; a full-size one
		// is left at the default, which the renderer fills in as zero here.
		if g.Size > 0 && g.Size < 4 {
			small = append(small, g)
		} else {
			full = append(full, g)
		}
	}
	if len(small) != 2 {
		t.Fatalf("%d small noteheads engraved, want the 2 grace notes", len(small))
	}
	if len(full) != 1 {
		t.Fatalf("%d full-size noteheads, want the one they lean on", len(full))
	}
	// In front of it, which is what "leaning on" means on the page.
	for i, g := range small {
		if g.X >= full[0].X {
			t.Errorf("grace note %d is at x=%.2f, not before the note at %.2f",
				i+1, g.X, full[0].X)
		}
	}
	if small[0].X >= small[1].X {
		t.Error("the two grace notes are not in the order they were written")
	}
}

/*
 * Reaching a grace note once it is written.
 *
 * Reported as "I cannot select the grace note, and when I go left, it does
 * not select it", which was fair: a grace note is not an element of a voice,
 * every command in the editor reaches a note by its place in one, and so
 * there was no way to name one. It could be written and then never touched.
 *
 * A fourth number in a selection names it — staff:measure:index:ord — and
 * the engraver now says where each one landed so that it can be clicked.
 */

func TestTheEngraverSaysWhereGraceNotesLanded(t *testing.T) {
	h := newHarness(t)
	h.note(0, 0, 2, "eighth")
	h.note(0, 0, 3, "eighth")
	h.note(0, 0, 4, "half")
	h.post("/api/grace?sel=0:0:0,0:0:1")

	lay := engrave.Engrave(h.app.score, engrave.DefaultOptions())
	if len(lay.Graces) != 2 {
		t.Fatalf("the layout reports %d grace notes, want 2", len(lay.Graces))
	}
	for i, g := range lay.Graces {
		if g.Ord != i {
			t.Errorf("grace %d calls itself number %d", i, g.Ord)
		}
		// The element it leans on, which is the only one left in the bar.
		if g.Index != 0 {
			t.Errorf("grace %d leans on element %d, want 0", i, g.Index)
		}
		if g.Width <= 0 {
			t.Errorf("grace %d has no width, so nothing can be clicked", i)
		}
	}
	if !lay.Graces[1].Last || lay.Graces[0].Last {
		t.Error("the group does not say which of them is the last")
	}
}

func TestOneGraceNoteCanBeDeleted(t *testing.T) {
	h := newHarness(t)
	h.note(0, 0, 2, "eighth")
	h.note(0, 0, 3, "eighth")
	h.note(0, 0, 4, "half")
	h.post("/api/grace?sel=0:0:0,0:0:1")

	h.post("/api/delete?part=0&measure=0&at=0&grace=0")
	g := graceOf(h.elements(0, 0)[0])
	if g == nil || len(g.Notes) != 1 {
		t.Fatalf("after deleting one the group is %v, want one note left", g)
	}
	// The last one takes the group with it: an empty group is a thing the
	// page cannot show and nothing could then be clicked to be rid of.
	h.post("/api/delete?part=0&measure=0&at=0&grace=0")
	if g := graceOf(h.elements(0, 0)[0]); g != nil {
		t.Errorf("the empty group is still there: %v", g)
	}
}

func TestAnAccidentalCanBePutOnAGraceNote(t *testing.T) {
	// Not a command taught about grace notes one at a time: notesOf is
	// where everything that works on pitches goes, so teaching it reaches
	// the accidentals, the brackets round them and transposition at once.
	h := newHarness(t)
	h.note(0, 0, 2, "eighth")
	h.note(0, 0, 4, "half")
	h.post("/api/grace?sel=0:0:0")

	h.post("/api/accidental?sel=0:0:0:0&accidental=sharp")
	g := graceOf(h.elements(0, 0)[0])
	if g == nil || len(g.Notes) != 1 {
		t.Fatalf("the group is %v", g)
	}
	if got := g.Notes[0].Accidental; got != model.Sharp {
		t.Errorf("the grace note carries %v, want a sharp", got)
	}
	// And the note it leans on is untouched, which is the whole point of
	// being able to name one.
	n, ok := h.elements(0, 0)[0].(*model.Note)
	if !ok {
		t.Fatalf("the carrier is %T", h.elements(0, 0)[0])
	}
	if n.Accidental != model.NoAccidental {
		t.Errorf("the note it leans on was given %v as well", n.Accidental)
	}
}

func TestAMarkAimedAtAGraceNoteIsRefused(t *testing.T) {
	// The dangerous case: a command that does not know what a grace note is
	// would otherwise take the carrier's marks and put the staccato on the
	// wrong note, and report that it had worked.
	h := newHarness(t)
	h.note(0, 0, 2, "eighth")
	h.note(0, 0, 4, "half")
	h.post("/api/grace?sel=0:0:0")

	msg := h.fails("/api/articulation?sel=0:0:0:0&articulation=staccato")
	if !strings.Contains(msg, "grace note") {
		t.Errorf("refused with %q, want a word about the grace note", msg)
	}
	if mk := marksOfElement(h.elements(0, 0)[0]); len(mk.Articulations) != 0 {
		t.Error("the mark landed on the note it leans on after all")
	}
}

func TestThreeNumbersStillMeanWhatTheyMeant(t *testing.T) {
	// The fourth number is new; everything written before it must go on
	// meaning the element, not its first grace note.
	h := newHarness(t)
	h.note(0, 0, 2, "eighth")
	h.note(0, 0, 4, "half")
	h.post("/api/grace?sel=0:0:0")

	h.post("/api/accidental?sel=0:0:0&accidental=flat")
	n := h.elements(0, 0)[0].(*model.Note)
	if n.Accidental != model.Flat {
		t.Errorf("the note it leans on carries %v, want the flat", n.Accidental)
	}
	if g := graceOf(h.elements(0, 0)[0]); g.Notes[0].Accidental != model.NoAccidental {
		t.Error("the flat went on the grace note instead")
	}
}

func TestAGraceNoteCanBeAddedToAFullBar(t *testing.T) {
	// The case the other way round could not reach. Turning written notes
	// into ornaments needs room in the bar to write them first, and a bar
	// that is already full has none — which is the usual state of a bar
	// somebody is ornamenting. Writing the notes there pushed them into
	// the next bar, so the gesture could not even be started.
	h := newHarness(t)
	for i := 0; i < 4; i++ {
		h.note(0, 0, 2+i, "quarter")
	}
	if n := len(h.app.score.Parts[0].Measures); n != 1 {
		t.Fatalf("the setup already spilled into %d bars", n)
	}
	h.post("/api/grace?part=0&measure=0&at=1&add=1")

	if n := len(h.app.score.Parts[0].Measures); n != 1 {
		t.Errorf("adding a grace note made the music %d bars long", n)
	}
	if n := len(h.elements(0, 0)); n != 4 {
		t.Errorf("the bar now holds %d elements, want the 4 it held", n)
	}
	g := graceOf(h.elements(0, 0)[0])
	if g == nil || len(g.Notes) != 1 {
		t.Fatalf("the first note carries %v, want one grace note", g)
	}
}

func TestAnAddedGraceNoteSitsAStepAbove(t *testing.T) {
	// Somewhere plausible, and somewhere that can then be moved: a grace
	// note can be picked up now, so the arrows are an answer to "not that
	// pitch".
	h := newHarness(t)
	h.note(0, 0, 4, "quarter")
	h.post("/api/grace?part=0&measure=0&at=1&add=1")

	carrier := h.elements(0, 0)[0].(*model.Note)
	g := graceOf(h.elements(0, 0)[0])
	clef := h.app.score.Parts[0].ClefAt(0)
	want := engrave.StaffStep(clef, carrier.Pitch) + 1
	if got := engrave.StaffStep(clef, g.Notes[0].Pitch); got != want {
		t.Errorf("the grace note is at step %d, want %d — a step above", got, want)
	}
}

func TestGraceNotesAddedOneByOneAreBeamed(t *testing.T) {
	// Built a note at a time, they still have to come out as a group: the
	// engraver beams two or more, and a row of separately flagged small
	// notes is what they looked like before it did.
	h := newHarness(t)
	h.note(0, 0, 4, "half")
	for i := 0; i < 3; i++ {
		h.post("/api/grace?part=0&measure=0&at=1&add=1&step=" + itoa(6+i))
	}
	g := graceOf(h.elements(0, 0)[0])
	if g == nil || len(g.Notes) != 3 {
		t.Fatalf("the group is %v, want three notes", g)
	}
	lay := engrave.Engrave(h.app.score, engrave.DefaultOptions())
	if len(lay.Quads) == 0 {
		t.Error("nothing was beamed: the group is a row of flagged notes")
	}
	if len(lay.Graces) != 3 {
		t.Errorf("the layout reports %d grace notes, want 3", len(lay.Graces))
	}
}

func TestAGraceNoteCanBeNudgedLikeAnyNote(t *testing.T) {
	// Not a command taught about grace notes: /api/nudge goes through
	// notesOf, so it reaches one for the same reason the accidentals do.
	h := newHarness(t)
	h.note(0, 0, 4, "quarter")
	h.post("/api/grace?part=0&measure=0&at=1&add=1")
	clef := h.app.score.Parts[0].ClefAt(0)
	before := engrave.StaffStep(clef, graceOf(h.elements(0, 0)[0]).Notes[0].Pitch)

	h.post("/api/nudge?sel=0:0:0:0&steps=-1")
	after := engrave.StaffStep(clef, graceOf(h.elements(0, 0)[0]).Notes[0].Pitch)
	if after != before-1 {
		t.Errorf("the grace note moved from step %d to %d, want one step down",
			before, after)
	}
	// And not the note it leans on.
	if got := engrave.StaffStep(clef, h.elements(0, 0)[0].(*model.Note).Pitch); got != 4 {
		t.Errorf("the note it leans on moved to step %d", got)
	}
}

func TestNotationCanBeAddedOverTheTabFromTheEditor(t *testing.T) {
	// The same thing -notation does at the door, offered from inside: a
	// Guitar Pro file is tablature and nothing else, and finding that out
	// after opening it should not mean quitting and starting again with a
	// flag.
	h := newHarness(t)
	p := h.app.score.Parts[0]
	p.Tab, _ = model.TuningNamed("guitar")
	h.note(0, 0, 2, "quarter")

	h.post("/api/pairnotation")
	if n := len(h.app.score.Parts); n != 2 {
		t.Fatalf("%d staves, want the tab and a staff of pitches", n)
	}
	above, below := h.app.score.Parts[0], h.app.score.Parts[1]
	if above.Tab != nil || below.Tab == nil {
		t.Error("the pair is the wrong way up")
	}
	if len(above.Measures) == 0 || len(below.Measures) != 0 {
		t.Error("the music is not on the staff above, or is on both")
	}

	// Asking twice says so rather than stacking another one on top.
	msg := h.fails("/api/pairnotation")
	if !strings.Contains(msg, "already") {
		t.Errorf("refused with %q", msg)
	}
}

// A grace note picked up on its own can be slurred into the note it leans
// on, through the ordinary slur command, and the slur taken away again.
// The slur command used to refuse a grace note outright, so the commonest
// slur in ornamented music — crushed note into chord — could not be written.
func TestAGraceNoteSlursIntoTheNoteItLeansOn(t *testing.T) {
	h := newHarness(t)
	h.note(0, 0, 2, "quarter")
	h.note(0, 0, 4, "quarter")
	h.post("/api/grace?part=0&measure=0&at=1")
	carrier := marksOfElement(h.elements(0, 0)[0])
	small := carrier.Grace.Notes[0]

	h.post("/api/slur?slur=on&sel=0:0:0:0")
	if small.Marks.SlurStart != 1 || carrier.SlurStop != 1 {
		t.Fatalf("slur opens %d on the grace note and closes %d on its note, "+
			"want 1 and 1", small.Marks.SlurStart, carrier.SlurStop)
	}
	// Asking twice draws it once.
	h.post("/api/grace?slur=1&sel=0:0:0")
	if small.Marks.SlurStart != 1 || carrier.SlurStop != 1 {
		t.Error("slurring a slurred grace note doubled the slur")
	}

	h.post("/api/slur?slur=none&sel=0:0:0:0")
	if small.Marks.SlurStart != 0 || carrier.SlurStop != 0 {
		t.Error("the slur from the grace note is still there")
	}
}

// The slash goes on and off a group that already exists, with either the
// small note or the note it leans on picked up. An imported crush that came
// in without its slash could not be given one.
func TestSlashingGraceNotesThatAreAlreadyThere(t *testing.T) {
	h := newHarness(t)
	h.note(0, 0, 2, "quarter")
	h.note(0, 0, 4, "quarter")
	h.post("/api/grace?part=0&measure=0&at=1&slashed=0&make=1")
	g := graceOf(h.elements(0, 0)[0])
	if g.Slashed {
		t.Fatal("an appoggiatura came out slashed")
	}
	h.post("/api/grace?slashed=1&sel=0:0:0:0")
	if !g.Slashed {
		t.Error("picking the grace note up and asking for the slash did not slash it")
	}
	h.post("/api/grace?slashed=0&sel=0:0:0")
	if g.Slashed {
		t.Error("the slash is still there")
	}
}

// And it is drawn: a curve from the small note to its note, which is what
// the click and the Delete key then find.
func TestASlurredGraceNoteIsDrawn(t *testing.T) {
	h := newHarness(t)
	h.note(0, 0, 2, "quarter")
	h.note(0, 0, 4, "quarter")
	h.note(0, 0, 5, "quarter")
	h.post("/api/grace?part=0&measure=0&at=1")
	h.post("/api/grace?slur=1&sel=0:0:0:0")
	slurs := 0
	for _, a := range h.layoutField("arcs") {
		if a["kind"] == "slur" {
			slurs++
		}
	}
	if slurs != 1 {
		t.Errorf("%d slurs drawn, want the one from the grace note", slurs)
	}
}

// A grace note read in opening a slur that nothing closes — the stray that
// runs across the system — is repaired by asking for the slur: it closes on
// the note the grace leans on.
func TestSlurringAGraceNoteClosesAStraySlur(t *testing.T) {
	h := newHarness(t)
	h.note(0, 0, 2, "quarter")
	h.note(0, 0, 4, "quarter")
	h.post("/api/grace?part=0&measure=0&at=1")
	carrier := marksOfElement(h.elements(0, 0)[0])
	carrier.Grace.Notes[0].Marks.SlurStart = 1 // as a file left it

	h.post("/api/slur?slur=on&sel=0:0:0:0")
	if carrier.SlurStop != 1 {
		t.Error("the stray slur is still not closed on the note the grace leans on")
	}
}

// A grace note picked up takes the length asked for, and the note it
// leans on keeps its own. It used to be the other way round: the grace
// note was ignored and the note it leans on changed.
func TestAGraceNoteTakesTheLengthAskedFor(t *testing.T) {
	h := newHarness(t)
	h.note(0, 0, 4, "quarter")
	h.post("/api/grace?part=0&measure=0&at=1&add=1")
	h.post("/api/duration?sel=0:0:0:0&value=sixteenth")

	carrier := h.elements(0, 0)[0].(*model.Note)
	if want := (model.Duration{Num: 1, Den: 4}); carrier.Dur != want {
		t.Errorf("the note it leans on is now %v, want it left a quarter", carrier.Dur)
	}
	g := graceOf(carrier)
	if want := (model.Duration{Num: 1, Den: 16}); g.Notes[0].Dur != want {
		t.Errorf("the grace note is %v, want a sixteenth", g.Notes[0].Dur)
	}
}

// A grace note added is written at the length the pen is set to where
// that is a grace note's length, and as an eighth where it is longer.
func TestAnAddedGraceNoteTakesThePensLength(t *testing.T) {
	h := newHarness(t)
	h.note(0, 0, 4, "half")
	h.post("/api/grace?part=0&measure=0&at=1&add=1&value=sixteenth")
	h.post("/api/grace?part=0&measure=0&at=1&add=1&value=quarter")
	h.post("/api/grace?part=0&measure=0&at=1&add=1")

	g := graceOf(h.elements(0, 0)[0])
	if g == nil || len(g.Notes) != 3 {
		t.Fatalf("the group is %v, want three notes", g)
	}
	for i, want := range []model.Duration{{Num: 1, Den: 16}, {Num: 1, Den: 8}, {Num: 1, Den: 8}} {
		if g.Notes[i].Dur != want {
			t.Errorf("grace note %d is %v, want %v", i, g.Notes[i].Dur, want)
		}
	}
}
