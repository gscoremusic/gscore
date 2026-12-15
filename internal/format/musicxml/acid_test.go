/*
 * acid_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package musicxml_test

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/format/musicxml"
)

/*
 * The Scorewriter Acid Test's round trip, run on every build.
 *
 * Each score is read, written back out, and both files are reduced to facts
 * the way the acid test reduces them (its acid/model.py, ported line for
 * line below): a note is its part, bar, staff, onset and pitch; a tie is
 * that and which end; a dynamic is its bar and beat. Things that are free
 * to differ — voice numbers, ids, element order, layout — are not facts.
 * Every fact of the source has to be in the export.
 *
 * The facts are taken from the two files and not from gscore's model, so a
 * mistake the importer and the exporter make together — a note read onto
 * the wrong beat and written back from it — shows here and would not in a
 * comparison of the model with itself.
 *
 * testdata/acid/README.md says where the scores came from.
 */

const acidDir = "testdata/acid"

// The fact categories, and the ones that are hints about how the music is
// written rather than what it is. Both have to survive.
var (
	acidCategories = []string{
		"metadata", "structure", "attributes", "barlines", "notes", "rhythm",
		"accidentals", "ties", "tuplets", "beams", "slurs", "markings",
		"directions", "harmony", "lyrics",
	}
	acidPresentation = map[string]bool{"accidentals": true, "beams": true, "structure": true}
)

func TestAcidScoresSurviveTheRoundTrip(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(acidDir, "*.musicxml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no scores in %s", acidDir)
	}
	sort.Strings(files)
	for _, path := range files {
		name := strings.TrimSuffix(filepath.Base(path), ".musicxml")
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			s, notes := read(t, path)
			for _, n := range notes {
				if strings.HasPrefix(n, "FAILED") {
					t.Fatal(n)
				}
			}
			var out bytes.Buffer
			if err := musicxml.Export(&out, s); err != nil {
				t.Fatal(err)
			}
			before, err := acidFacts(src)
			if err != nil {
				t.Fatalf("the source: %v", err)
			}
			after, err := acidFacts(out.Bytes())
			if err != nil {
				t.Fatalf("the export: %v", err)
			}
			for _, cat := range acidCategories {
				missing := before.missingFrom(after, cat)
				if len(missing) == 0 {
					continue
				}
				kind := "content"
				if acidPresentation[cat] {
					kind = "presentation"
				}
				t.Errorf("%s (%s): %d of %d facts lost:\n    %s", cat, kind,
					len(missing), before.count(cat), strings.Join(missing, "\n    "))
			}
		})
	}
}

/*
 * The facts.
 */

type facts map[string]map[string]int

func (f facts) add(cat string, parts ...any) {
	s := make([]string, len(parts))
	for i, p := range parts {
		s[i] = fmt.Sprint(p)
	}
	if f[cat] == nil {
		f[cat] = map[string]int{}
	}
	f[cat][strings.Join(s, " | ")]++
}

func (f facts) count(cat string) int {
	n := 0
	for _, c := range f[cat] {
		n += c
	}
	return n
}

// missingFrom is the facts of one category f has more of than other, each
// as many times as it is short.
func (f facts) missingFrom(other facts, cat string) []string {
	var out []string
	for k, n := range f[cat] {
		for i := other[cat][k]; i < n; i++ {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

/*
 * A small tree of the document: what the extractor walks is ElementTree's
 * find and findall, and encoding/xml has nothing like it.
 */

type xnode struct {
	tag  string
	attr map[string]string
	text string // the character data directly inside it
	kids []*xnode
}

func parseTree(b []byte) (*xnode, error) {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	var stack []*xnode
	var root *xnode
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch tk := tok.(type) {
		case xml.StartElement:
			n := &xnode{tag: tk.Name.Local, attr: map[string]string{}}
			for _, a := range tk.Attr {
				n.attr[a.Name.Local] = a.Value
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.kids = append(p.kids, n)
			} else {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += string(tk)
			}
		}
	}
	if root == nil {
		return nil, fmt.Errorf("no document")
	}
	return root, nil
}

func (n *xnode) get(name string) string { return n.attr[name] }

func (n *xnode) has(name string) bool {
	_, ok := n.attr[name]
	return ok
}

// findAll follows a path of child tags, "identification/creator".
func (n *xnode) findAll(path string) []*xnode {
	cur := []*xnode{n}
	for _, step := range strings.Split(path, "/") {
		var next []*xnode
		for _, c := range cur {
			for _, k := range c.kids {
				if k.tag == step {
					next = append(next, k)
				}
			}
		}
		cur = next
	}
	return cur
}

func (n *xnode) find(path string) *xnode {
	if all := n.findAll(path); len(all) > 0 {
		return all[0]
	}
	return nil
}

// t is the trimmed text at path, or def where there is none.
func (n *xnode) t(path, def string) string {
	f := n.find(path)
	if f == nil {
		return def
	}
	return strings.TrimSpace(f.text)
}

// iter is every element at or under n with the tag.
func (n *xnode) iter(tag string, out []*xnode) []*xnode {
	if n.tag == tag {
		out = append(out, n)
	}
	for _, k := range n.kids {
		out = k.iter(tag, out)
	}
	return out
}

/*
 * Numbers, written as the extractor writes them.
 */

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(strings.TrimSpace(s))
	if !ok {
		return new(big.Rat)
	}
	return r
}

// whole is the integer part of a number, as Python's int() takes it.
func whole(s string) int64 {
	if n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
		return n
	}
	r := rat(s)
	return new(big.Int).Quo(r.Num(), r.Denom()).Int64()
}

func frac(r *big.Rat) string { return r.RatString() }

func alterText(s string, present bool) string {
	if !present {
		return ""
	}
	a := rat(s)
	if a.Sign() == 0 {
		return ""
	}
	if a.IsInt() {
		n := a.Num().Int64()
		if n > 0 {
			return strings.Repeat("#", int(n))
		}
		return strings.Repeat("b", int(-n))
	}
	return "(" + frac(a) + ")"
}

// textOf is the text at path and whether the element is there at all.
func (n *xnode) textOf(path string) (string, bool) {
	f := n.find(path)
	if f == nil {
		return "", false
	}
	return strings.TrimSpace(f.text), true
}

func timeLength(ts *xnode) *big.Rat {
	if ts == nil || ts.find("senza-misura") != nil {
		return nil
	}
	beats, types := ts.findAll("beats"), ts.findAll("beat-type")
	total := new(big.Rat)
	for i := 0; i < len(beats) && i < len(types); i++ {
		var n int64
		for _, x := range strings.Split(strings.TrimSpace(beats[i].text), "+") {
			n += whole(x)
		}
		total.Add(total, big.NewRat(4*n, whole(types[i].text)))
	}
	return total
}

/*
 * The extractor.
 */

func acidFacts(b []byte) (facts, error) {
	root, err := parseTree(b)
	if err != nil {
		return nil, err
	}
	if root.tag != "score-partwise" {
		return nil, fmt.Errorf("%s is not read here", root.tag)
	}
	f := facts{}

	for _, tag := range []string{"work/work-title", "work/work-number", "movement-title", "movement-number"} {
		if v := root.t(tag, ""); v != "" {
			f.add("metadata", tag, v)
		}
	}
	for _, c := range root.findAll("identification/creator") {
		if v := strings.TrimSpace(c.text); v != "" {
			f.add("metadata", "creator", c.get("type"), v)
		}
	}
	for _, r := range root.findAll("identification/rights") {
		if v := strings.TrimSpace(r.text); v != "" {
			f.add("metadata", "rights", v)
		}
	}
	if v := root.t("identification/source", ""); v != "" {
		f.add("metadata", "source", v)
	}
	for _, m := range root.findAll("identification/miscellaneous/miscellaneous-field") {
		f.add("metadata", "misc", m.get("name"), strings.TrimSpace(m.text))
	}
	for _, cw := range root.findAll("credit/credit-words") {
		if v := strings.TrimSpace(cw.text); v != "" {
			f.add("metadata", "credit", v)
		}
	}

	pindex := map[string]string{}
	for i, p := range root.findAll("part") {
		pindex[p.get("id")] = fmt.Sprintf("P%d", i+1)
	}
	type openGroup struct {
		el      *xnode
		members []string
	}
	open := map[string]*openGroup{}
	var openOrder []string
	if pl := root.find("part-list"); pl != nil {
		for _, el := range pl.kids {
			switch el.tag {
			case "score-part":
				p, ok := pindex[el.get("id")]
				if !ok {
					p = el.get("id")
				}
				f.add("metadata", p, "part-name", el.t("part-name", ""))
				if ab := el.t("part-abbreviation", ""); ab != "" {
					f.add("metadata", p, "part-abbreviation", ab)
				}
				for _, num := range openOrder {
					if g := open[num]; g != nil {
						g.members = append(g.members, p)
					}
				}
				for _, mi := range el.findAll("midi-instrument") {
					if prog := mi.t("midi-program", ""); prog != "" {
						f.add("metadata", p, "midi-program", prog)
					}
					if unp := mi.t("midi-unpitched", ""); unp != "" {
						f.add("metadata", p, "midi-unpitched", unp)
					}
				}
			case "part-group":
				num := el.get("number")
				if num == "" {
					num = "1"
				}
				if el.get("type") == "start" {
					open[num] = &openGroup{el: el}
					openOrder = append(openOrder, num)
				} else if g := open[num]; g != nil {
					delete(open, num)
					members := strings.Join(g.members, "+")
					f.add("metadata", "group", members, g.el.t("group-symbol", "none"))
					if name := g.el.t("group-name", ""); name != "" {
						f.add("metadata", "group-name", members, name)
					}
				}
			}
		}
	}

	for _, part := range root.findAll("part") {
		P := pindex[part.get("id")]
		divisions := int64(1)
		var measureLen *big.Rat
		for mi, measure := range part.findAll("measure") {
			M := mi + 1
			t := new(big.Rat)
			lastOnset := new(big.Rat)
			if measure.get("implicit") == "yes" {
				f.add("structure", P, M, "implicit")
			}
			offsetFrom := func(el *xnode) *big.Rat {
				on := new(big.Rat).Set(t)
				if off := el.t("offset", ""); off != "" {
					on.Add(on, big.NewRat(whole(off), divisions))
				}
				return on
			}
			for _, el := range measure.kids {
				switch el.tag {
				case "print":
					if el.get("new-system") == "yes" && M > 1 {
						f.add("structure", P, M, "new-system")
					} else if el.get("new-page") == "yes" && M > 1 {
						f.add("structure", P, M, "new-page")
					}
				case "attributes":
					if d := el.t("divisions", ""); d != "" {
						divisions = whole(d)
					}
					on := frac(t)
					for _, k := range el.findAll("key") {
						if fifths, ok := k.textOf("fifths"); ok {
							f.add("attributes", P, M, on, "key", fifths)
						}
					}
					for _, ts := range el.findAll("time") {
						var beats, types []string
						for _, b := range ts.findAll("beats") {
							beats = append(beats, strings.TrimSpace(b.text))
						}
						for _, b := range ts.findAll("beat-type") {
							types = append(types, strings.TrimSpace(b.text))
						}
						f.add("attributes", P, M, on, "time",
							strings.Join(beats, "+")+"/"+strings.Join(types, ","))
						measureLen = timeLength(ts)
					}
					if st := el.t("staves", ""); st != "" && st != "1" {
						f.add("attributes", P, M, on, "staves", st)
					}
					for _, c := range el.findAll("clef") {
						sign := c.t("sign", "")
						line := c.t("line", "")
						if sign == "percussion" {
							line = ""
						}
						number := c.get("number")
						if !c.has("number") {
							number = "1"
						}
						f.add("attributes", P, M, on, "clef", number,
							sign+line+c.t("clef-octave-change", ""))
					}
					for _, tr := range el.findAll("transpose") {
						f.add("attributes", P, M, on, "transpose",
							tr.t("diatonic", "0"), tr.t("chromatic", "0"), tr.t("octave-change", "0"))
					}
					for _, sd := range el.findAll("staff-details") {
						if sl := sd.t("staff-lines", ""); sl != "" && sl != "5" {
							f.add("attributes", P, M, on, "staff-lines", sl)
						}
					}
				case "backup":
					t.Sub(t, big.NewRat(whole(el.t("duration", "0")), divisions))
				case "forward":
					t.Add(t, big.NewRat(whole(el.t("duration", "0")), divisions))
				case "barline":
					loc := el.get("location")
					if loc == "" {
						loc = "right"
					}
					if style := el.t("bar-style", ""); style != "" && style != "regular" {
						f.add("barlines", P, M, loc, "style", style)
					}
					if rep := el.find("repeat"); rep != nil {
						f.add("barlines", P, M, loc, "repeat", rep.get("direction"))
					}
					if end := el.find("ending"); end != nil {
						f.add("barlines", P, M, loc, "ending", end.get("number"), end.get("type"))
					}
				case "direction":
					on := offsetFrom(el)
					// The end of one bar and the start of the next are the
					// same moment, and either is a fair place to write it;
					// a jump stays with its bar.
					if measureLen != nil && on.Cmp(measureLen) == 0 && !isJump(el) {
						directionFacts(f, el, P, M+1, "0")
					} else {
						directionFacts(f, el, P, M, frac(on))
					}
				case "harmony":
					harmonyFacts(f, el, P, M, frac(offsetFrom(el)))
				case "note":
					chord := el.find("chord") != nil
					grace := el.find("grace")
					dur := new(big.Rat)
					if grace == nil {
						dur = big.NewRat(whole(el.t("duration", "0")), divisions)
					}
					onset := new(big.Rat).Set(lastOnset)
					if !chord {
						onset.Set(t)
						lastOnset.Set(t)
						t.Add(t, dur)
					}
					noteFacts(f, el, P, M, frac(onset), dur, grace)
				}
			}
		}
	}
	return f, nil
}

func pitchName(n *xnode) string {
	if p := n.find("pitch"); p != nil {
		alter, ok := p.textOf("alter")
		return p.t("step", "") + alterText(alter, ok) + p.t("octave", "")
	}
	if u := n.find("unpitched"); u != nil {
		return "x" + u.t("display-step", "") + u.t("display-octave", "")
	}
	return "rest"
}

func noteFacts(f facts, n *xnode, P string, M int, onset string, dur *big.Rat, grace *xnode) {
	staff := n.t("staff", "1")
	pitch := pitchName(n)
	if grace != nil {
		g := "grace"
		if grace.get("slash") == "yes" {
			g = "grace/"
		}
		pitch += "[" + g + "]"
	}
	key := []any{P, M, staff, onset, pitch}
	with := func(more ...any) []any { return append(append([]any{}, key...), more...) }

	f.add("notes", with(frac(dur))...)

	typ := n.t("type", "")
	dots := len(n.findAll("dot"))
	ratio := ""
	if tm := n.find("time-modification"); tm != nil {
		ratio = tm.t("actual-notes", "None") + ":" + tm.t("normal-notes", "None")
	}
	if r := n.find("rest"); pitch == "rest" && r != nil && r.get("measure") == "yes" {
		typ = "measure"
	}
	f.add("rhythm", with(typ, strings.Repeat(".", dots), ratio)...)

	if acc := n.find("accidental"); acc != nil && acc.text != "" {
		flags := ""
		for _, fl := range []struct{ mark, attr string }{
			{"(", "parentheses"}, {"c", "cautionary"}, {"e", "editorial"},
		} {
			if acc.get(fl.attr) == "yes" {
				flags += fl.mark
			}
		}
		f.add("accidentals", with(strings.TrimSpace(acc.text), flags)...)
	}

	for _, tie := range n.findAll("tie") {
		f.add("ties", with(tie.get("type"))...)
	}
	for _, beam := range n.findAll("beam") {
		number := beam.get("number")
		if !beam.has("number") {
			number = "1"
		}
		f.add("beams", with(number, strings.TrimSpace(beam.text))...)
	}

	for _, nots := range n.findAll("notations") {
		for _, tup := range nots.findAll("tuplet") {
			f.add("tuplets", with(tup.get("type"))...)
		}
		for _, s := range nots.findAll("slur") {
			if ty := s.get("type"); ty == "start" || ty == "stop" {
				f.add("slurs", with(ty)...)
			}
		}
		for _, group := range []string{"articulations", "technical", "ornaments"} {
			for _, g := range nots.findAll(group) {
				for _, a := range g.kids {
					switch a.tag {
					case "accidental-mark":
						f.add("markings", with("accidental-mark", strings.TrimSpace(a.text))...)
					case "tremolo":
						ty := a.get("type")
						if !a.has("type") {
							ty = "single"
						}
						f.add("markings", with("tremolo", ty, strings.TrimSpace(a.text))...)
					default:
						f.add("markings", with(a.tag)...)
					}
				}
			}
		}
		for _, tag := range []string{"fermata", "arpeggiate", "non-arpeggiate", "glissando", "slide"} {
			for range nots.findAll(tag) {
				f.add("markings", with(tag)...)
			}
		}
		for _, dyn := range nots.findAll("dynamics") {
			for _, d := range dyn.kids {
				f.add("markings", with("dynamics", d.tag)...)
			}
		}
	}

	for _, ly := range n.findAll("lyric") {
		var texts, syl []string
		for _, x := range ly.findAll("text") {
			texts = append(texts, x.text)
		}
		for _, x := range ly.findAll("syllabic") {
			syl = append(syl, x.text)
		}
		ext := ""
		if ly.find("extend") != nil {
			ext = "_"
		}
		number := ly.get("number")
		if !ly.has("number") {
			number = "1"
		}
		f.add("lyrics", with(number, strings.Join(syl, ","), strings.Join(texts, "‿"), ext)...)
	}
}

func isJump(d *xnode) bool {
	if snd := d.find("sound"); snd != nil {
		for _, a := range []string{"fine", "dacapo", "dalsegno", "tocoda"} {
			if snd.get(a) != "" {
				return true
			}
		}
	}
	var words []string
	for _, w := range d.iter("words", nil) {
		words = append(words, w.text)
	}
	all := strings.ToLower(strings.Join(words, " "))
	for _, k := range []string{"fine", "d.c.", "d.s.", "coda", "segno"} {
		if strings.Contains(all, k) {
			return true
		}
	}
	return false
}

func directionFacts(f facts, d *xnode, P string, M int, on string) {
	for _, dt := range d.findAll("direction-type") {
		for _, el := range dt.kids {
			switch el.tag {
			case "dynamics":
				for _, x := range el.kids {
					v := x.tag
					if x.tag == "other-dynamics" {
						v = strings.TrimSpace(x.text)
					}
					f.add("directions", P, M, on, "dynamics", v)
				}
			case "wedge":
				f.add("directions", P, M, on, "wedge", el.get("type"))
			case "words", "rehearsal":
				if v := strings.TrimSpace(el.text); v != "" {
					f.add("directions", P, M, on, el.tag, v)
				}
			case "metronome":
				f.add("directions", P, M, on, "metronome", el.t("beat-unit", ""),
					strings.Repeat(".", len(el.findAll("beat-unit-dot"))), el.t("per-minute", ""))
			case "pedal":
				f.add("directions", P, M, on, "pedal", el.get("type"))
			case "segno", "coda":
				f.add("directions", P, M, on, el.tag)
			case "octave-shift":
				size := el.get("size")
				if !el.has("size") {
					size = "8"
				}
				f.add("directions", P, M, on, "octave-shift", el.get("type"), size)
			}
		}
	}
	if snd := d.find("sound"); snd != nil {
		for _, a := range []string{"tempo", "dacapo", "dalsegno", "fine", "tocoda", "segno", "coda"} {
			if !snd.has(a) {
				continue
			}
			v := snd.get(a)
			if a == "tempo" {
				v = frac(rat(v))
			}
			f.add("directions", P, M, on, "sound", a, v)
		}
	}
}

func harmonyFacts(f facts, h *xnode, P string, M int, on string) {
	r := ""
	if root := h.find("root"); root != nil {
		alter, ok := root.textOf("root-alter")
		r = root.t("root-step", "") + alterText(alter, ok)
	}
	b := ""
	if bass := h.find("bass"); bass != nil {
		alter, ok := bass.textOf("bass-alter")
		b = bass.t("bass-step", "") + alterText(alter, ok)
	}
	var degrees []string
	for _, dg := range h.findAll("degree") {
		alter, ok := dg.textOf("degree-alter")
		degrees = append(degrees, dg.t("degree-type", "")+dg.t("degree-value", "")+alterText(alter, ok))
	}
	f.add("harmony", P, M, on, r, h.t("kind", ""), b, strings.Join(degrees, ","))
}
