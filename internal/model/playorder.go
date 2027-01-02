/*
 * playorder.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package model

// The order the bars are actually played in.
//
// A score is not read from the first bar to the last. A repeat sends you
// back, a first-time bar is skipped on the way through again, and a player
// who ignored all that would finish well before everybody else. Playback has
// to follow the same instructions, and so does the cursor — a line that runs
// down the page once while the music goes round twice is worse than no line.
//
// This turns the written score into the sequence of bars a player performs,
// which both of them then walk. Working it out once, here, is what keeps the
// two agreeing: the drawn score and the played score are different things and
// the only safe way to relate them is a list that says which is which.
//
// A measure's RightBarline is its closing barline, so an opening repeat on
// bar five is recorded as the closing barline of bar four.

// maxPlayedBars stops a malformed score — a repeat that always sends you back
// to a bar that sends you back — from running forever.
const maxPlayedBars = 20000

// PlayOrder returns the bars in the order they are played, as indices into
// the score. A bar played twice appears twice.
func (s *Score) PlayOrder() []int {
	n := s.MeasureCount()
	if n == 0 {
		return nil
	}
	d := s.directions(n)

	var out []int
	for _, sec := range s.Sections() {
		if len(out) >= maxPlayedBars {
			break
		}
		out = append(out, d.play(sec.First, sec.Last+1, maxPlayedBars-len(out))...)
	}
	return s.withTwoBarSigns(out)
}

// withTwoBarSigns is a run of played bars with each two-bar sign written
// in one bar played as the two bars it stands for: the bar comes twice,
// the first time as the bar two back and the second as the bar before.
// See LoneTwoBarSign.
func (s *Score) withTwoBarSigns(bars []int) []int {
	var twice []int
	for _, i := range bars {
		twice = append(twice, i)
		if s.LoneTwoBarSign(i) {
			twice = append(twice, i)
		}
	}
	return twice
}

// Section is one movement of a score: the bars it holds, and its name.
type Section struct {
	// First and Last are indices into the score's bars, inclusive.
	First, Last int
	// Title is what the movement is called, where the file says — "Movement
	// III", "Presto agitato" — and empty where it does not.
	Title string
}

// Sections is the stretches a score is read in.
//
// A section break is where the music starts afresh: one movement ends and
// another begins. It matters because everything that sends a player
// somewhere else is written as though its own movement were the whole
// piece — "D.C. al Fine" at the end of a minuet's trio means the beginning
// of the minuet, not the beginning of the sonata, and the Fine it stops at
// ends the movement rather than the evening.
//
// Read as one stretch, the Moonlight sonata played its first movement, its
// second, went back to bar one for the D.C., played until the Fine in the
// middle of the second movement and stopped — with the whole third movement
// unplayed, and so unreachable: pressing play from a bar in it started the
// piece from the top, because that bar was in no part of the performance.
//
// A score with no breaks in it is one section, which is every ordinary
// score.
func (s *Score) Sections() []Section {
	n := s.MeasureCount()
	if n == 0 {
		return nil
	}
	var out []Section
	from := 0
	add := func(to int) {
		out = append(out, Section{First: from, Last: to, Title: s.sectionTitle(from)})
	}
	for i := 0; i < n; i++ {
		ends := false
		for _, p := range s.Parts {
			if i < len(p.Measures) && p.Measures[i].EndsSection {
				ends = true
				break
			}
		}
		// A break on the last bar closes the piece rather than opening
		// another section, so it adds nothing.
		if ends && i+1 < n {
			add(i)
			from = i + 1
		}
	}
	add(n - 1)
	return out
}

// sectionTitle is what the movement beginning at a bar is called, from
// whichever staff carries it.
func (s *Score) sectionTitle(at int) string {
	for _, p := range s.Parts {
		if at < len(p.Measures) && p.Measures[at].SectionTitle != "" {
			return p.Measures[at].SectionTitle
		}
	}
	return ""
}

// play is one section's bars in the order they are played.
//
// budget is how many more bars the whole performance may hold, so that a
// malformed score — a repeat that always sends you back to a bar that sends
// you back — cannot run forever however many sections it has.
func (d directions) play(from, to, budget int) []int {
	// The signs that belong to this section. A segno in the first movement
	// is not where the second movement's D.S. goes.
	segno, coda, lastEnding := -1, -1, 0
	// Whether anything here says "al Coda". Where nothing does, To Coda is
	// read off the repeat it stands in instead; see leavesOnRepeat.
	alCoda := false
	for i := from; i < to; i++ {
		if j := d.jumps[i]; j != nil && j.Until == UntilCoda {
			alCoda = true
		}
		switch d.signs[i] {
		case Segno:
			if segno < 0 {
				segno = i
			}
		case Coda:
			if coda < 0 {
				coda = i
			}
		}
		if e := d.endings[i]; e != nil {
			for _, num := range e.Numbers {
				if num > lastEnding {
					lastEnding = num
				}
			}
		}
	}

	var out []int
	// Where a repeat sends you back to, and how many times each closing
	// repeat has already sent you.
	back := from
	taken := map[int]int{}
	// Which time through the current repeated section this is, counted from
	// one, which is what a volta's numbers mean.
	pass := 1
	// Each D.C. or D.S. is taken once. Taking it again is how a chart that
	// ends "D.S. al Coda" would otherwise play for ever.
	jumped := map[int]bool{}

	// After a D.C. or D.S. the piece is read differently: the written
	// repeats are not observed again, and Fine and To Coda, which meant
	// nothing on the way down, become live. That second reading is what the
	// directions are for.
	afterJump := false
	stopAtFine := false
	leaveAtCoda := false

	for i := from; i < to && len(out) < budget; {
		// Back at an ending that holds a D.C. or D.S. al Coda already taken:
		// the music leaves for the coda here. "2. D.C. al Coda" is the
		// second time through played on to the direction and back to the
		// beginning, and the time after it, reaching the same bracket,
		// straight to the coda — the To Coda is the bracket, and needs no
		// sign of its own.
		if afterJump && leaveAtCoda {
			if k := d.jumpInEnding(i, to); k >= 0 && jumped[k] && d.jumps[k].Until == UntilCoda {
				i = k + 1
				if coda > k {
					i = coda
				}
				continue
			}
		}
		// A bar inside a volta that is not for this time through is skipped,
		// along with the rest of its bracket.
		if e := d.endings[i]; e != nil && !playsOn(e, pass, lastEnding) {
			j := i
			for j < to && d.endings[j] != nil && !playsOn(d.endings[j], pass, lastEnding) {
				// Past this bracket, and past any that follows it and is
				// also not for this time through.
				if d.endings[j].Stop {
					j++
					break
				}
				j++
			}
			if j <= i {
				j = i + 1
			}
			i = runToRepeat(d, j, to)
			continue
		}

		out = append(out, i)

		if afterJump {
			// Fine ends the piece. The last bar written is not the last bar
			// played in a piece marked al Fine.
			if stopAtFine && d.signs[i] == Fine {
				break
			}
			// To Coda leaves the music here and goes on at the coda.
			if leaveAtCoda && d.signs[i] == ToCoda && coda >= 0 {
				i = coda
				continue
			}
		}

		if j := d.jumps[i]; j != nil && !jumped[i] {
			jumped[i] = true
			afterJump = true
			stopAtFine = j.Until == UntilFine
			leaveAtCoda = j.Until == UntilCoda

			// The beginning of this section, not of the score: a trio's
			// "D.C. al Fine" means the beginning of the minuet.
			target := from
			if j.From == FromSegno && segno >= 0 {
				target = segno
			}
			// On the way through again a repeated section is played once,
			// through its last ending: a piece marked 1. and 2. and reached
			// a third time goes through the second.
			pass = lastEnding + 1
			i = target
			continue
		}

		if afterJump {
			i++
			continue
		}

		// To Coda in a piece with no D.S. or D.C. al Coda: taken the last
		// time round the repeat it is written in.
		if !alCoda && d.signs[i] == ToCoda && coda > i && d.leavesOnRepeat(i, to, taken) {
			// The coda is outside that repeat, and a repeat sign in it goes
			// back no further than its own beginning.
			back, pass = coda, 1
			i = coda
			continue
		}

		switch d.closing[i] {
		case BarRepeatStart:
			// The repeat opens at the next bar, and its own count starts
			// there: pass is which time through *this* section it is.
			//
			// It was left where the section before had got to, and the
			// count is only put back by a closing repeat that has already
			// sent you round — which the second time through never reaches,
			// because skipping the first ending skips the barline at the
			// end of it. So a piece with two repeated sections arrived at
			// the second one still counting two, took its second ending
			// straight away and never went round at all. In Für Elise that
			// is bar 23 unplayed and the repeat at bar 24 silently dropped.
			back = i + 1
			pass = 1
			i++
		case BarRepeatEnd, BarRepeatBoth:
			// Back once, as a repeat is played twice; and back again for as
			// long as an ending of this section is for the time after this
			// one — 1. 3. 5. and 2. 4. are five times round.
			if taken[i] == 0 || d.endingFor(back, i, to, pass+1) {
				taken[i]++
				pass++
				target := back
				if d.closing[i] == BarRepeatBoth {
					// Closes one section and opens another, so coming back
					// to it later returns here.
					back = i + 1
				}
				i = target
				continue
			}
			// Already been round; carry on, and a later repeat in the piece
			// starts counting again from here.
			if d.closing[i] == BarRepeatBoth {
				back = i + 1
			}
			pass = 1
			i++
		case BarFinal:
			// A final barline ends the piece unless a repeat has yet to send
			// us back, which the loop above has already settled.
			i++
		default:
			i++
		}
	}
	return out
}

// endingFor reports whether an ending of the repeated section that runs
// from back to the closing repeat at bar i is played the nth time through.
//
// The section's endings are the brackets inside it and the ones that follow
// the repeat sign without a break: the second-time bar starts right after
// the sign that sends you back for it.
func (d directions) endingFor(back, i, to, n int) bool {
	end := i + 1
	for end < to && d.endings[end] != nil {
		end++
	}
	for k := back; k < end && k < to; k++ {
		if e := d.endings[k]; e != nil {
			for _, num := range e.Numbers {
				if num == n {
					return true
				}
			}
		}
	}
	return false
}

// jumpInEnding is the bar of the direction written in the ending that opens
// at bar i, or -1 where no ending opens there or it holds none.
//
// The ending is its bracket and the bars after it that are played with it:
// a bracket drawn over the first bar of the ending only, and the direction
// at the end of the bar after. The search stops at anything that starts
// something else — another bracket, a repeat opening, a sign.
func (d directions) jumpInEnding(i, to int) int {
	if i < 0 || i >= to || d.endings[i] == nil || !d.endings[i].Start {
		return -1
	}
	for k := i; k < to; k++ {
		if k > i && (d.signs[k] != NoSign || (d.endings[k] != nil && d.endings[k].Start)) {
			return -1
		}
		if d.jumps[k] != nil {
			return k
		}
		if d.closing[k] == BarRepeatStart || (d.closing[k] != BarSingle && d.endings[k] == nil &&
			d.closing[k] != BarDouble) {
			return -1
		}
	}
	return -1
}

// leavesOnRepeat reports whether the To Coda at bar i is where the music is
// left now: whether the repeat it stands in has already been gone round.
//
// The textbook coda is reached by a D.S. or D.C. al Coda, and To Coda means
// nothing until one has been taken. Band parts and song charts are often
// written shorter: a repeated section with To Coda in the middle of it, the
// coda after the closing repeat, and no direction at all. There is one way
// to read that, which is the way it is played — the first time straight
// through, and the second time out at the sign — and read by the book the
// sign did nothing: the section was played twice in full and the coda
// arrived at from the bar before it.
//
// Outside a repeat, To Coda with no direction still says nothing: there is
// no second time for it to be taken on.
func (d directions) leavesOnRepeat(i, to int, taken map[int]int) bool {
	for k := i; k < to; k++ {
		switch d.closing[k] {
		case BarRepeatEnd, BarRepeatBoth:
			return taken[k] > 0
		case BarRepeatStart:
			return false // another repeat opens before this one closes: it is in none
		}
	}
	return false
}

// directions is everything about a bar that decides what is played next.
//
// It is gathered from whichever staff has it, because all of it belongs to
// the piece rather than to one player: everybody goes back at the same bar,
// and the editor writes these on every part.
type directions struct {
	closing []BarlineStyle
	endings []*Ending
	signs   []Sign
	jumps   []*Jump
}

func (s *Score) directions(n int) directions {
	d := directions{
		closing: make([]BarlineStyle, n),
		endings: make([]*Ending, n),
		signs:   make([]Sign, n),
		jumps:   make([]*Jump, n),
	}
	for i := 0; i < n; i++ {
		for _, p := range s.Parts {
			if i >= len(p.Measures) {
				continue
			}
			m := p.Measures[i]
			if m.RightBarline != BarSingle && d.closing[i] == BarSingle {
				d.closing[i] = m.RightBarline
			}
			if m.Ending != nil && d.endings[i] == nil {
				d.endings[i] = m.Ending
			}
			if m.Sign != NoSign && d.signs[i] == NoSign {
				d.signs[i] = m.Sign
			}
			if m.Jump != nil && d.jumps[i] == nil {
				d.jumps[i] = m.Jump
			}
		}
	}
	// A piece of a bracket that no bracket opens is not a bracket. It is
	// what is left when the start of one is taken away, and it is not
	// drawn; heard, it silenced its bar every time through but the first —
	// a bar the page shows plainly, with nothing over it.
	open := false
	for i, e := range d.endings {
		if e == nil {
			continue
		}
		if e.Start {
			open = true
		} else if !open {
			d.endings[i] = nil
			continue
		}
		if e.Stop {
			open = false
		}
	}
	return d
}

// playsOn reports whether a volta bracket is taken on a given time through.
//
// A bracket with no numbers is taken whenever it is reached, which is how a
// last ending with nothing written on it behaves.
//
// Past the highest number written anywhere in the piece, the bracket holding
// that number is the one taken: a section marked 1. and 2. and reached a
// third time — which is what a D.S. does — goes through the second ending and
// not the first.
func playsOn(e *Ending, pass, lastEnding int) bool {
	if len(e.Numbers) == 0 {
		return true
	}
	for _, n := range e.Numbers {
		if n == pass {
			return true
		}
		if pass > lastEnding && n == lastEnding {
			return true
		}
	}
	return false
}

// runToRepeat is where a skipped ending really ends, from the bar after its
// bracket.
//
// A bracket is often drawn shorter than the music it stands over: the "1."
// over one bar, and the bar after it — the one that leads back, with the
// repeat sign at its end — left uncovered. Read literally, the second time
// through skipped the bracketed bar and played the uncovered one, then went
// on to the second ending. A player reads it the other way: everything up to
// the repeat sign is first-time music, because the second ending starts
// right after that sign.
//
// So where the bars that follow the bracket, bracket-less, run to a closing
// repeat, and another ending opens straight after it, those bars are skipped
// with the bracket. Anything that changes the reading on the way — an opening
// repeat, a jump, a sign — stops the search and leaves the bars alone.
func runToRepeat(d directions, from, to int) int {
	for k := from; k < to && d.endings[k] == nil; k++ {
		if d.jumps[k] != nil || d.signs[k] != NoSign {
			return from
		}
		switch d.closing[k] {
		case BarRepeatStart:
			return from
		case BarRepeatEnd, BarRepeatBoth:
			if k+1 < to && d.endings[k+1] != nil {
				return k + 1
			}
			return from
		}
	}
	return from
}
