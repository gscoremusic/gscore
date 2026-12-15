/*
 * corpus_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package kern

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// TestCorpus reads every .krn under KERN_CORPUS and says how it went: what
// was left out, and how many bars do not add up to the time their voices
// take. Skipped without the variable; the KernScores Beethoven sonatas are
// a good one to point it at.
func TestCorpus(t *testing.T) {
	dir := os.Getenv("KERN_CORPUS")
	if dir == "" {
		t.Skip("KERN_CORPUS is not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.krn"))
	missed := map[string]int{}
	bars, odd, failed, slurs, lines := 0, 0, 0, 0, 0
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		s, err := Import(fh)
		fh.Close()
		var p *Partial
		if errors.As(err, &p) {
			for _, n := range p.Notes {
				missed[n]++
			}
		} else if err != nil {
			failed++
			t.Logf("%s: %v", filepath.Base(f), err)
			continue
		}
		for _, part := range s.Parts {
			// Every slur begun is ended, in its own voice.
			open := map[int]int{}
			for _, m := range part.Measures {
				for vi, v := range m.Voices {
					for _, el := range v.Elements {
						mk := marksOf(el)
						if mk == nil {
							continue
						}
						if mk.Grace != nil {
							for _, g := range mk.Grace.Notes {
								open[vi] += g.SlurStart
							}
						}
						if open[vi] -= mk.SlurStop; open[vi] < 0 {
							slurs++
							if slurs <= 6 {
								t.Logf("%s: a slur ends that was not begun, in voice %d", filepath.Base(f), vi)
							}
							open[vi] = 0
						}
						open[vi] += mk.SlurStart
					}
				}
			}
			// And every hairpin, pedal and octave line, read the way the
			// engraver reads them: each within one voice of the staff.
			lines += unpairedLines(t, filepath.Base(f), part)
			for v, n := range open {
				if n > 0 && slurs < 6 {
					t.Logf("%s: %d slurs left open in voice %d", filepath.Base(f), n, v)
				}
				slurs += n
			}
			for mi, m := range part.Measures {
				bars++
				want := part.Measures[mi].Voices[0].Duration()
				for vi, v := range m.Voices {
					if v.Duration().Cmp(want) != 0 {
						odd++
						if odd <= 10 {
							t.Logf("%s bar %d voice %d is %v, the first voice %v", filepath.Base(f), mi, vi, v.Duration(), want)
						}
						break
					}
				}
				_ = model.Duration{}
			}
		}
	}
	var keys []string
	for k := range missed {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return missed[keys[i]] > missed[keys[j]] })
	for _, k := range keys {
		t.Logf("%4d files: %s", missed[k], k)
	}
	t.Logf("%d files, %d failed; %d bars, %d whose voices disagree; %d slurs that do not pair", len(files), failed, bars, odd, slurs)
	if slurs > 0 {
		t.Errorf("%d slurs begun and not ended in their voice, or ended and not begun", slurs)
	}
	if lines > 0 {
		t.Errorf("%d hairpins, pedal or octave lines begun and not ended in their voice", lines)
	}
}

// unpairedLines counts the hairpins and octave lines of a staff that open
// and never close in their voice — the ones drawn on to the end of the
// piece. One that closes with nothing open draws nothing, and is only
// said.
func unpairedLines(t *testing.T, file string, part *model.Part) int {
	bad := 0
	type state struct{ hairpin, pedal, octave bool }
	open := map[int]*state{}
	for mi, m := range part.Measures {
		for vi, v := range m.Voices {
			if open[vi] == nil {
				open[vi] = &state{}
			}
			st := open[vi]
			for _, el := range v.Elements {
				mk := marksOf(el)
				if mk == nil {
					continue
				}
				if h := mk.Hairpin; h != nil {
					was := st.hairpin
					alone := h.Alone || (h.Start && h.Stop && !was)
					if h.Stop && !alone {
						// An end with nothing open draws nothing; said, and
						// not counted against the file.
						if !was {
							t.Logf("%s bar %d voice %d: a hairpin ends that was not begun", file, mi, vi)
						}
						st.hairpin = false
					}
					if h.Start && !alone {
						st.hairpin = true
					}
				}
				if pd := mk.Pedal; pd != nil {
					switch {
					case pd.Start:
						st.pedal = true
					case pd.Stop:
						if !st.pedal {
							t.Logf("%s bar %d voice %d: the pedal comes up that was not down", file, mi, vi)
						}
						st.pedal = false
					}
				}
				if o := mk.Octave; o != nil {
					if o.Start {
						st.octave = true
					}
					if o.Stop {
						st.octave = false
					}
				}
			}
		}
	}
	for vi, st := range open {
		if st.hairpin || st.octave {
			bad++
			t.Logf("%s voice %d: a hairpin or an octave line is never closed", file, vi)
		}
	}
	return bad
}
