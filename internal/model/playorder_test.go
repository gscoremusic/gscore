package model

import (
	"fmt"
	"strings"
	"testing"
)

// bars builds a score of n empty bars on one staff, so the structure can be
// described by its barlines alone.
func bars(n int) *Score {
	s := NewScore()
	p := s.Parts[0]
	p.Measures = nil
	for i := 0; i < n; i++ {
		p.Measures = append(p.Measures, &Measure{Voices: []*Voice{{}}})
	}
	return s
}

func (s *Score) bar(i int) *Measure { return s.Parts[0].Measures[i] }

func order(s *Score) string {
	var b strings.Builder
	for i, n := range s.PlayOrder() {
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%d", n+1) // bar numbers, as a player counts them
	}
	return b.String()
}

func TestPlayOrderStraightThrough(t *testing.T) {
	s := bars(4)
	if got, want := order(s), "1 2 3 4"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// |: 1 2 3 4 :|  — round twice, then out.
func TestPlayOrderSimpleRepeat(t *testing.T) {
	s := bars(5)
	s.bar(3).RightBarline = BarRepeatEnd
	if got, want := order(s), "1 2 3 4 1 2 3 4 5"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// 1 |: 2 3 :| 4 — the repeat opens part way in.
func TestPlayOrderRepeatFromAMark(t *testing.T) {
	s := bars(4)
	s.bar(0).RightBarline = BarRepeatStart
	s.bar(2).RightBarline = BarRepeatEnd
	if got, want := order(s), "1 2 3 2 3 4"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// |: 1 2 [1. 3 :][2. 4 ] 5 — first and second time bars.
func TestPlayOrderWithEndings(t *testing.T) {
	s := bars(5)
	s.bar(2).Ending = &Ending{Numbers: []int{1}, Start: true, Stop: true}
	s.bar(2).RightBarline = BarRepeatEnd
	s.bar(3).Ending = &Ending{Numbers: []int{2}, Start: true, Stop: true, Open: true}
	if got, want := order(s), "1 2 3 1 2 4 5"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A repeat that sends you back to a bar that sends you back must still stop.
func TestPlayOrderCannotRunForever(t *testing.T) {
	s := bars(3)
	s.bar(0).RightBarline = BarRepeatStart
	s.bar(1).RightBarline = BarRepeatEnd
	s.bar(2).RightBarline = BarRepeatEnd
	got := s.PlayOrder()
	if len(got) == 0 {
		t.Fatal("nothing was played")
	}
	if len(got) >= maxPlayedBars {
		t.Errorf("it ran to the limit (%d bars), so it was not going to stop", len(got))
	}
	t.Logf("played %d bars: %s", len(got), order(s))
}

// Every bar of a score with no repeats is played exactly once.
func TestPlayOrderCoversEveryBar(t *testing.T) {
	s := bars(12)
	got := s.PlayOrder()
	if len(got) != 12 {
		t.Fatalf("played %d of 12 bars", len(got))
	}
	for i, n := range got {
		if n != i {
			t.Errorf("position %d is bar %d", i, n)
		}
	}
}

/*
 * Jumps: D.C., D.S., Fine and the coda
 */

// 1 2 3 4 D.C. — back to the head and out.
func TestPlayOrderDaCapo(t *testing.T) {
	s := bars(4)
	s.bar(3).Jump = &Jump{FromStart, UntilEnd}
	if got, want := order(s), "1 2 3 4 1 2 3 4"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// 1 2 Fine 3 4 D.C. al Fine — the last bar written is not the last played.
func TestPlayOrderDaCapoAlFine(t *testing.T) {
	s := bars(4)
	s.bar(1).Sign = Fine
	s.bar(3).Jump = &Jump{FromStart, UntilFine}
	if got, want := order(s), "1 2 3 4 1 2"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Fine does nothing on the way down: it is only the direction that makes it
// mean anything, which is why a piece with a Fine and no D.C. plays through.
func TestFineWithoutADirectionDoesNothing(t *testing.T) {
	s := bars(4)
	s.bar(1).Sign = Fine
	if got, want := order(s), "1 2 3 4"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// 1 §2 3 4 D.S. — back to the sign.
func TestPlayOrderDalSegno(t *testing.T) {
	s := bars(4)
	s.bar(1).Sign = Segno
	s.bar(3).Jump = &Jump{FromSegno, UntilEnd}
	if got, want := order(s), "1 2 3 4 2 3 4"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// 1 §2 3[To Coda] 4 D.S. al Coda ... 5[Coda] 6
func TestPlayOrderDalSegnoAlCoda(t *testing.T) {
	s := bars(6)
	s.bar(1).Sign = Segno
	s.bar(2).Sign = ToCoda
	s.bar(3).Jump = &Jump{FromSegno, UntilCoda}
	s.bar(4).Sign = Coda
	if got, want := order(s), "1 2 3 4 2 3 5 6"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// To Coda is passed straight over on the way down. A chart that jumped to the
// coda the first time through would never play the bars in between.
func TestToCodaIsIgnoredOnTheWayDown(t *testing.T) {
	s := bars(5)
	s.bar(1).Sign = ToCoda
	s.bar(3).Sign = Coda
	if got, want := order(s), "1 2 3 4 5"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// 1 |: 2 3[To Coda] 4 5 :| 6[Coda] 7 — and no D.S. anywhere, as band parts
// are written: the second time round the music leaves at the sign.
func TestToCodaWithNoDirectionIsTakenOnTheRepeat(t *testing.T) {
	s := bars(7)
	s.bar(0).RightBarline = BarRepeatStart
	s.bar(2).Sign = ToCoda
	s.bar(4).RightBarline = BarRepeatEnd
	s.bar(5).Sign = Coda
	if got, want := order(s), "1 2 3 4 5 2 3 6 7"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// The same on another staff than the first: the signs are the piece's.
	s = bars(7)
	s.Parts = append(s.Parts, &Part{})
	for range s.Parts[0].Measures {
		s.Parts[1].Measures = append(s.Parts[1].Measures, &Measure{Voices: []*Voice{{}}})
	}
	s.bar(0).RightBarline = BarRepeatStart
	s.Parts[1].Measures[2].Sign = ToCoda
	s.bar(4).RightBarline = BarRepeatEnd
	s.Parts[1].Measures[5].Sign = Coda
	if got, want := order(s), "1 2 3 4 5 2 3 6 7"; got != want {
		t.Errorf("on the second staff: got %q, want %q", got, want)
	}
}

// With first and second time bars, the second time is the one that leaves.
func TestToCodaOnTheRepeatLeavesBeforeTheSecondEnding(t *testing.T) {
	s := bars(7)
	s.bar(1).Sign = ToCoda
	s.bar(2).Ending = &Ending{Numbers: []int{1}, Stop: true}
	s.bar(2).RightBarline = BarRepeatEnd
	s.bar(3).Ending = &Ending{Numbers: []int{2}, Stop: true}
	s.bar(5).Sign = Coda
	if got, want := order(s), "1 2 3 1 2 6 7"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A repeat sign inside the coda goes back to the coda, not to the repeat
// that was left to reach it.
func TestARepeatInTheCodaStaysInTheCoda(t *testing.T) {
	s := bars(7)
	s.bar(1).Sign = ToCoda
	s.bar(2).RightBarline = BarRepeatEnd
	s.bar(3).Sign = Coda
	s.bar(4).RightBarline = BarRepeatEnd
	if got, want := order(s), "1 2 3 1 2 4 5 4 5 6 7"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Where the piece does say D.S. al Coda, the sign waits for it as it always
// did, repeat or no repeat.
func TestToCodaInARepeatWaitsForItsDirection(t *testing.T) {
	s := bars(7)
	s.bar(0).Sign = Segno
	s.bar(1).Sign = ToCoda
	s.bar(2).RightBarline = BarRepeatEnd
	s.bar(4).Jump = &Jump{FromSegno, UntilCoda}
	s.bar(5).Sign = Coda
	if got, want := order(s), "1 2 3 1 2 3 4 5 1 2 6 7"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// And a To Coda in a repeat that is not its own — one that has closed, or
// one that opens after it — is in no repeat, and says nothing.
func TestToCodaOutsideARepeatSaysNothingByItself(t *testing.T) {
	s := bars(7)
	s.bar(1).RightBarline = BarRepeatEnd
	s.bar(2).Sign = ToCoda
	s.bar(2).RightBarline = BarRepeatStart
	s.bar(4).RightBarline = BarRepeatEnd
	s.bar(5).Sign = Coda
	if got, want := order(s), "1 2 1 2 3 4 5 4 5 6 7"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// Nor does a coda written before it send the music backwards.
	s = bars(5)
	s.bar(0).Sign = Coda
	s.bar(2).Sign = ToCoda
	s.bar(3).RightBarline = BarRepeatEnd
	if got, want := order(s), "1 2 3 4 1 2 3 4 5"; got != want {
		t.Errorf("a coda before its sign: got %q, want %q", got, want)
	}
}

// A D.S. is taken once. Taking it every time round is how a chart that ends
// "D.S. al Coda" would play for ever.
func TestAJumpIsTakenOnlyOnce(t *testing.T) {
	s := bars(3)
	s.bar(2).Jump = &Jump{FromStart, UntilEnd}
	if got, want := order(s), "1 2 3 1 2 3"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// On the way through again the written repeats are not observed. That is what
// D.C. means to a player in every chart that uses it.
func TestRepeatsAreNotTakenAfterAJump(t *testing.T) {
	s := bars(4)
	s.bar(1).RightBarline = BarRepeatEnd
	s.bar(3).Jump = &Jump{FromStart, UntilEnd}
	if got, want := order(s), "1 2 1 2 3 4 1 2 3 4"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A section marked 1. and 2. and reached a third time, which is what a D.C.
// does, goes through the second ending and not the first.
//
//	1 |: 2 3 [1. 4 :][2. 5 ] 6 D.C.
func TestAfterAJumpTheLastEndingIsTaken(t *testing.T) {
	s := bars(6)
	s.bar(0).RightBarline = BarRepeatStart
	s.bar(3).Ending = &Ending{Numbers: []int{1}, Start: true, Stop: true}
	s.bar(3).RightBarline = BarRepeatEnd
	s.bar(4).Ending = &Ending{Numbers: []int{2}, Start: true, Stop: true}
	s.bar(5).Jump = &Jump{FromStart, UntilEnd}

	// Down: round twice, through the first ending and then the second.
	// Back: once through, taking the second ending, because the repeats are
	// not observed again.
	if got, want := order(s), "1 2 3 4 2 3 5 6 1 2 3 5 6"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A D.S. in a score with no sign in it goes back to the beginning. The score
// is wrong either way; playing it from the top is the reading that leaves the
// music audible.
func TestDalSegnoWithNoSignGoesToTheStart(t *testing.T) {
	s := bars(3)
	s.bar(2).Jump = &Jump{FromSegno, UntilEnd}
	if got, want := order(s), "1 2 3 1 2 3"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Likewise a direction al Coda with no coda written: it plays to the end
// rather than stopping dead.
func TestAlCodaWithNoCodaPlaysOn(t *testing.T) {
	s := bars(3)
	s.bar(1).Sign = ToCoda
	s.bar(2).Jump = &Jump{FromStart, UntilCoda}
	if got, want := order(s), "1 2 3 1 2 3"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The directions belong to the piece, so they are read from whichever staff
// carries them: a conductor's score has them over the top line only.
func TestJumpsAreReadFromAnyStaff(t *testing.T) {
	s := bars(4)
	s.Parts = append(s.Parts, &Part{Measures: []*Measure{
		{Voices: []*Voice{{}}}, {Voices: []*Voice{{}}},
		{Voices: []*Voice{{}}}, {Voices: []*Voice{{}}},
	}})
	s.Parts[1].Measures[1].Sign = Fine
	s.Parts[1].Measures[3].Jump = &Jump{FromStart, UntilFine}
	if got, want := order(s), "1 2 3 4 1 2"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestJumpNamesRoundTrip(t *testing.T) {
	for _, name := range []string{"dc", "dc-fine", "dc-coda", "ds", "ds-fine", "ds-coda"} {
		j, ok := JumpFromName(name)
		if !ok || j == nil {
			t.Fatalf("%q was not read as a jump", name)
		}
		if got := j.Name(); got != name {
			t.Errorf("%q came back as %q", name, got)
		}
		if j.Label() == "" {
			t.Errorf("%q has nothing to print", name)
		}
	}
	if _, ok := JumpFromName("nonesuch"); ok {
		t.Error("a name that is not a jump was accepted")
	}
	if j, ok := JumpFromName("none"); !ok || j != nil {
		t.Error(`"none" should be no jump at all`)
	}
}

func TestSignNamesRoundTrip(t *testing.T) {
	for _, want := range []Sign{Segno, Coda, Fine, ToCoda} {
		got, ok := SignFromName(want.String())
		if !ok || got != want {
			t.Errorf("%v came back as %v", want, got)
		}
	}
	if _, ok := SignFromName("nonesuch"); ok {
		t.Error("a name that is not a sign was accepted")
	}
}

// |: 1 2 [1. 3 :][2. 4 ] |: 5 6 [1. 7 :][2. 8 ] — two repeated sections,
// each with its own first and second time bars.
//
// The second section was played once and through its second ending: the
// count of times through was carried over from the first section instead of
// starting again, and by then it already said "second time". Für Elise has
// exactly this shape, and the repeat at bar 23 was dropped — the bar itself
// never played, the music running straight on through the second ending.
func TestPlayOrderWithTwoSectionsOfEndings(t *testing.T) {
	s := bars(8)
	s.bar(2).Ending = &Ending{Numbers: []int{1}, Start: true, Stop: true}
	s.bar(2).RightBarline = BarRepeatEnd
	s.bar(3).Ending = &Ending{Numbers: []int{2}, Start: true, Stop: true, Open: true}
	s.bar(3).RightBarline = BarRepeatStart
	s.bar(6).Ending = &Ending{Numbers: []int{1}, Start: true, Stop: true}
	s.bar(6).RightBarline = BarRepeatEnd
	s.bar(7).Ending = &Ending{Numbers: []int{2}, Start: true, Stop: true, Open: true}

	if got, want := order(s), "1 2 3 1 2 4 5 6 7 5 6 8"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A section break is where the music starts afresh: one movement ends and
// another begins.
//
// Everything that sends a player somewhere else is written as though its own
// movement were the whole piece. "D.C. al Fine" at the end of a minuet's
// trio means the beginning of the minuet and the Fine in the middle of it,
// not the first bar of the sonata and not the end of the evening.
//
// Read as one stretch, the Moonlight sonata played its first movement, its
// second, went back to bar one for the D.C., stopped at the Fine halfway
// through the second — and never played the third movement at all. Which
// made every bar of it unreachable: going to one and pressing play started
// the piece from the top, because that bar was in no part of the
// performance.
func TestADaCapoGoesBackToTheStartOfItsOwnSection(t *testing.T) {
	// Two movements of three bars. The second is a minuet in miniature:
	// Fine on its middle bar, D.C. al Fine on its last.
	s := bars(7)
	s.bar(2).EndsSection = true
	s.bar(4).Sign = Fine
	s.bar(5).Jump = &Jump{From: FromStart, Until: UntilFine}
	s.bar(5).EndsSection = true

	// 1 2 3, then 4 5 6, then back to 4 and as far as the Fine on 5, and
	// then the third movement — which the Fine must not have ended.
	if got, want := order(s), "1 2 3 4 5 6 4 5 7"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestWithoutASectionBreakNothingChanges(t *testing.T) {
	// The same score with the break taken out: the D.C. reaches back to the
	// first bar of all and the Fine ends the piece, which is what a score
	// with one movement in it means.
	s := bars(7)
	s.bar(4).Sign = Fine
	s.bar(5).Jump = &Jump{From: FromStart, Until: UntilFine}

	if got, want := order(s), "1 2 3 4 5 6 1 2 3 4 5"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestARepeatGoesBackInsideItsOwnSection(t *testing.T) {
	// A repeat with no opening sign goes back to the beginning — of the
	// section it is in, not of the score.
	s := bars(6)
	s.bar(2).EndsSection = true
	s.bar(5).RightBarline = BarRepeatEnd

	if got, want := order(s), "1 2 3 4 5 6 4 5 6"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestASegnoBelongsToItsOwnSection(t *testing.T) {
	// A D.S. in the second movement must not land on the first movement's
	// segno. With none of its own it goes to the start of its section.
	s := bars(8)
	s.bar(1).Sign = Segno // in the first movement
	s.bar(3).EndsSection = true
	s.bar(7).Jump = &Jump{From: FromSegno, Until: UntilEnd}

	if got, want := order(s), "1 2 3 4 5 6 7 8 5 6 7 8"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestABreakOnTheLastBarOpensNothing(t *testing.T) {
	// MuseScore writes one there to end the piece on a double barline; it
	// is not the start of a movement with no bars in it.
	s := bars(3)
	s.bar(2).EndsSection = true
	if got, want := order(s), "1 2 3"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Sections is the one definition of where the movements are.
//
// Playing uses it, the layout uses it to break the page, the bar numbers
// use it, and the editor is told it so that "go to bar four" means the
// fourth bar of the movement you are standing in. Two definitions would be
// two answers.
func TestSectionsAreTheMovementsOfAScore(t *testing.T) {
	s := bars(12)
	s.bar(3).EndsSection = true
	s.bar(7).EndsSection = true
	s.bar(4).SectionTitle = "Movement II"
	s.bar(8).SectionTitle = "Movement III"

	got := s.Sections()
	want := []Section{
		{First: 0, Last: 3},
		{First: 4, Last: 7, Title: "Movement II"},
		{First: 8, Last: 11, Title: "Movement III"},
	}
	if len(got) != len(want) {
		t.Fatalf("%d movements, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("movement %d is %+v, want %+v", i+1, got[i], want[i])
		}
	}
}

func TestAScoreWithNoBreaksIsOneSection(t *testing.T) {
	// Which is every ordinary score.
	got := bars(6).Sections()
	if len(got) != 1 || got[0].First != 0 || got[0].Last != 5 {
		t.Errorf("a plain score came out as %+v, want one movement of all six bars", got)
	}
	if len(bars(0).Sections()) != 0 {
		t.Error("a score with no bars has a movement in it")
	}
}

func TestABreakOnTheLastBarAddsNoMovement(t *testing.T) {
	s := bars(4)
	s.bar(3).EndsSection = true
	got := s.Sections()
	if len(got) != 1 {
		t.Errorf("%d movements, want 1: a break on the last bar closes the "+
			"piece rather than opening a movement with no bars in it", len(got))
	}
}

// |: 1 2 [1. 3 ] 4 :|[2. 5 ] 6 — a first-time bracket drawn short of the
// repeat sign.
//
// The bar between the end of the bracket and the repeat is still first-time
// music: it leads back to the start, and the second ending begins right after
// it. Reported as: the second time round, bar 16 was played before going on
// to the second ending at 17.
func TestAFirstEndingRunsToItsRepeat(t *testing.T) {
	s := bars(6)
	s.bar(2).Ending = &Ending{Numbers: []int{1}, Start: true, Stop: true}
	s.bar(3).RightBarline = BarRepeatEnd
	s.bar(4).Ending = &Ending{Numbers: []int{2}, Start: true, Stop: true}
	if got, want := order(s), "1 2 3 4 1 2 5 6"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// |: 1 [1. 3. 5. 2 :][2. 4. 3 :][6. 4 ] 5 — an ending for every other time,
// five times round and out through the sixth.
func TestEndingsForEveryOtherTime(t *testing.T) {
	s := bars(5)
	s.bar(1).Ending = &Ending{Numbers: []int{1, 3, 5}, Start: true, Stop: true}
	s.bar(1).RightBarline = BarRepeatEnd
	s.bar(2).Ending = &Ending{Numbers: []int{2, 4}, Start: true, Stop: true}
	s.bar(2).RightBarline = BarRepeatEnd
	s.bar(3).Ending = &Ending{Numbers: []int{6}, Start: true, Stop: true, Open: true}
	want := "1 2 1 3 1 2 1 3 1 2 1 4 5"
	if got := order(s); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// |: 1 [1. 2. 2 :][3. 3 ] 4 — one bracket for two times, then the third.
func TestOneBracketForTwoTimesAndThenTheThird(t *testing.T) {
	s := bars(4)
	s.bar(1).Ending = &Ending{Numbers: []int{1, 2}, Start: true, Stop: true}
	s.bar(1).RightBarline = BarRepeatEnd
	s.bar(2).Ending = &Ending{Numbers: []int{3}, Start: true, Stop: true, Open: true}
	if got, want := order(s), "1 2 1 2 1 3 4"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// 1 2 3 |: 4 [1. 5 :][2. 6 ] 7 D.C. al Coda | 8 | ⊕ 9 — the D.C. is in the
// second ending, and coming back to that ending after it is leaving for the
// coda, with no To Coda written.
func TestADaCapoAlCodaInAnEndingLeavesThereTheNextTime(t *testing.T) {
	s := bars(9)
	s.bar(2).RightBarline = BarRepeatStart
	s.bar(4).Ending = &Ending{Numbers: []int{1}, Start: true, Stop: true}
	s.bar(4).RightBarline = BarRepeatEnd
	s.bar(5).Ending = &Ending{Numbers: []int{2}, Start: true, Stop: true, Open: true}
	s.bar(6).Jump = &Jump{From: FromStart, Until: UntilCoda}
	s.bar(8).Sign = Coda
	want := "1 2 3 4 5 4 6 7 1 2 3 4 9"
	if got := order(s); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// With no coda sign, the coda is what follows the direction.
	s.bar(8).Sign = NoSign
	if got, want := order(s), "1 2 3 4 5 4 6 7 1 2 3 4 8 9"; got != want {
		t.Errorf("with no coda sign, got %q, want %q", got, want)
	}
}

// A plain D.C. in an ending plays the ending again on the way through and
// on to the end: it says nothing about a coda.
func TestAPlainDaCapoInAnEndingPlaysOn(t *testing.T) {
	s := bars(6)
	s.bar(1).Ending = &Ending{Numbers: []int{1}, Start: true, Stop: true}
	s.bar(1).RightBarline = BarRepeatEnd
	s.bar(2).Ending = &Ending{Numbers: []int{2}, Start: true, Stop: true}
	s.bar(2).Jump = &Jump{From: FromStart}
	if got, want := order(s), "1 2 1 3 1 3 4 5 6"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The end of a bracket whose start was taken away is not drawn, and is not
// a bracket: its bar is played every time.
func TestAPieceOfABracketWithNoStartIsNotOne(t *testing.T) {
	s := bars(4)
	s.bar(0).RightBarline = BarRepeatEnd
	s.bar(2).Ending = &Ending{Numbers: []int{2}, Stop: true}
	if got, want := order(s), "1 1 2 3 4"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// 1 2 [%2] 4 — a two-bar sign written in one bar is played as the two bars
// it stands for.
func TestATwoBarSignInOneBarIsPlayedAsTwoBars(t *testing.T) {
	s := bars(4)
	s.bar(2).Repeat = 2
	if got, want := order(s), "1 2 3 3 4"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// 1 2 [% 2 %] 5 — written over two bars, as it is printed, each bar is one
// bar of the repeat and nothing is added.
func TestATwoBarSignOverTwoBarsIsTwoBars(t *testing.T) {
	s := bars(5)
	s.bar(2).Repeat = 2
	s.bar(3).Repeat = 2
	if got, want := order(s), "1 2 3 4 5"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Where another staff plays its own music in that bar, the bar cannot last
// two bars on one staff and one on the other: it is one bar.
func TestATwoBarSignAgainstMusicIsOneBar(t *testing.T) {
	s := bars(4)
	s.Parts = append(s.Parts, s.Parts[0].Clone())
	s.bar(2).Repeat = 2
	if got, want := order(s), "1 2 3 4"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
