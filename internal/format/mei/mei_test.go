/*
 * mei_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package mei

import (
	"errors"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// piece is two movements: the first three bars of a piano piece in G with
// most of what a file says, and a short second movement.
const piece = `<?xml version="1.0" encoding="UTF-8"?>
<mei xmlns="http://www.music-encoding.org/ns/mei" meiversion="5.1">
 <meiHead><fileDesc><titleStmt>
   <title>Little Suite</title>
   <title type="subordinate">Op. 1</title>
   <respStmt><persName role="composer">A. Composer</persName></respStmt>
 </titleStmt><pubStmt><availability>Public domain</availability></pubStmt></fileDesc></meiHead>
 <music><body>
  <mdiv label="Prelude"><score>
   <scoreDef meter.count="3" meter.unit="4" keysig="1s">
    <staffGrp symbol="brace" bar.thru="true" label="Piano">
     <staffDef n="1" lines="5" clef.shape="G" clef.line="2"/>
     <staffDef n="2" lines="5" clef.shape="F" clef.line="4"/>
    </staffGrp>
   </scoreDef>
   <section>
    <measure n="1" left="rptstart">
     <staff n="1"><layer n="1">
      <note xml:id="a" pname="f" oct="5" dur="4"><verse n="1"><syl wordpos="i" con="d">Hal</syl></verse></note>
      <beam>
       <note xml:id="b" pname="f" oct="5" dur="8" accid="n"/>
       <note xml:id="c" pname="f" oct="5" dur="8"/>
      </beam>
      <tuplet num="3" numbase="2">
       <note pname="g" oct="5" dur="8"/>
       <note pname="a" oct="5" dur="8"/>
       <note xml:id="d" pname="b" oct="5" dur="8" tie="i"/>
      </tuplet>
     </layer></staff>
     <staff n="2"><layer n="1">
      <chord xml:id="e" dur="2" dots="1"><note pname="g" oct="2"/><note pname="d" oct="3"/></chord>
     </layer></staff>
     <slur startid="#a" endid="#c"/>
     <dynam staff="1" tstamp="1">p</dynam>
     <hairpin staff="1" form="cres" tstamp="2" tstamp2="0m+3"/>
     <tempo staff="1" tstamp="1" mm="72" mm.unit="4">Andante</tempo>
     <dir staff="2" tstamp="1" place="below"><rend fontstyle="italic">dolce</rend></dir>
     <pedal staff="2" tstamp="1" dir="down"/>
     <harm staff="1" tstamp="1">G/B</harm>
    </measure>
    <scoreDef keysig="2f"/>
    <measure n="2" right="rptend">
     <staff n="1"><layer n="1">
      <note xml:id="f" pname="b" oct="5" dur="4" tie="t"/>
      <graceGrp grace="acc"><note pname="c" oct="6" dur="16"/></graceGrp>
      <note pname="b" oct="5" dur="4"/>
      <note xml:id="g" pname="e" oct="5" dur="4"/>
     </layer></staff>
     <staff n="2"><layer n="1"><mRest/></layer></staff>
     <fermata startid="#g"/>
     <pedal staff="2" tstamp="1" dir="up"/>
    </measure>
    <ending n="1">
     <measure n="3" right="end">
      <staff n="1"><layer n="1"><rest dur="2" dots="1"/></layer></staff>
      <staff n="2" copyof="#s"/>
      <surprise staff="1" tstamp="1"/>
     </measure>
    </ending>
   </section>
  </score></mdiv>
  <mdiv label="Gigue"><score>
   <scoreDef meter.count="6" meter.unit="8"><staffGrp><staffDef n="1" clef.shape="G" clef.line="2"/></staffGrp></scoreDef>
   <section><measure n="1"><staff n="1"><layer n="1"><mRest/></layer></staff></measure></section>
  </score></mdiv>
 </body></music>
</mei>`

func TestAnMEIScoreIsRead(t *testing.T) {
	scores, err := ImportAll(strings.NewReader(piece))
	var p *Partial
	if !errors.As(err, &p) || len(p.Notes) != 1 || !strings.Contains(p.Notes[0], "surprise") {
		t.Fatalf("got %v, want the one unknown mark said", err)
	}
	if len(scores) != 2 {
		t.Fatalf("%d movements, want 2", len(scores))
	}
	s := scores[0]
	if s.Identity.Title != "Little Suite" || s.Identity.Subtitle != "Prelude" || s.Identity.Composer != "A. Composer" ||
		s.Identity.Copyright != "Public domain" {
		t.Errorf("identity %+v", s.Identity)
	}
	if s.Tempo.BPM != 72 || s.Tempo.Text != "Andante" {
		t.Errorf("tempo %+v", s.Tempo)
	}
	if len(s.Parts) != 2 || len(s.Groups) != 1 || s.Groups[0].Symbol != model.GroupBrace || s.Parts[0].Name != "Piano" {
		t.Fatalf("%d parts, groups %+v", len(s.Parts), s.Groups)
	}
	rh, lh := s.Parts[0], s.Parts[1]
	if rh.Key.Fifths != 1 || rh.Time.Beats != 3 || lh.Clef != model.Bass {
		t.Errorf("key %+v time %+v clef %v", rh.Key, rh.Time, lh.Clef)
	}

	one := rh.Measures[0].Voices[0].Elements
	if len(one) != 6 {
		t.Fatalf("%d elements in bar 1, want 6", len(one))
	}
	a, b, c := one[0].(*model.Note), one[1].(*model.Note), one[2].(*model.Note)
	// The key's sharp, a natural written, and the natural carried on.
	if a.Pitch.Alter != 1 || b.Pitch.Alter != 0 || c.Pitch.Alter != 0 {
		t.Errorf("the Fs are altered %d %d %d, want sharp, natural, natural", a.Pitch.Alter, b.Pitch.Alter, c.Pitch.Alter)
	}
	if a.SlurStart != 1 || c.SlurStop != 1 {
		t.Error("the slur from a to c was not read")
	}
	if a.Dynamic != model.Piano || a.Chord == nil || a.Chord.Root != "G" || a.Chord.Bass != "B" {
		t.Errorf("on the first note: dynamic %v, chord %+v", a.Dynamic, a.Chord)
	}
	if len(a.Lyrics) != 1 || a.Lyrics[0].Text != "Hal" || a.Lyrics[0].Syllabic != model.SyllableBegin {
		t.Errorf("lyrics %+v", a.Lyrics)
	}
	if b.Beam != model.BeamStart || c.Beam != model.BeamStop {
		t.Errorf("beams %v %v", b.Beam, c.Beam)
	}
	if b.Hairpin == nil || !b.Hairpin.Start || one[3].(*model.Note).Hairpin == nil || !one[3].(*model.Note).Hairpin.Stop {
		t.Error("the hairpin from beat 2 to the note on beat 3 was not read")
	}
	tri := one[3].(*model.Note)
	if tri.Tuplet == nil || !tri.Tuplet.Start || tri.Dur.Cmp(model.Duration{Num: 1, Den: 12}) != 0 {
		t.Errorf("the triplet is %+v for %v", tri.Tuplet, tri.Dur)
	}

	chord := lh.Measures[0].Voices[0].Elements[0].(*model.Chord)
	if chord.Pedal == nil || !chord.Pedal.Start || len(chord.Texts) != 1 || chord.Texts[0].Style != model.TextExpression {
		t.Errorf("the left hand's chord: pedal %+v, texts %+v", chord.Pedal, chord.Texts)
	}

	// Bar 2 is in B flat from the definition before it, and the tie from
	// bar 1 arrives.
	two := rh.Measures[1]
	if two.Key == nil || two.Key.Fifths != -2 {
		t.Errorf("bar 2's key is %+v", two.Key)
	}
	f, bflat := two.Voices[0].Elements[0].(*model.Note), two.Voices[0].Elements[1].(*model.Note)
	if !f.TieStop || f.Pitch.Alter != -1 || bflat.Grace == nil || !bflat.Grace.Slashed {
		t.Errorf("bar 2: tie %v alter %d, grace %+v", f.TieStop, f.Pitch.Alter, bflat.Grace)
	}
	if g := two.Voices[0].Elements[2].(*model.Note); len(g.Articulations) != 1 || g.Articulations[0] != model.Fermata {
		t.Errorf("the fermata is %+v", g.Articulations)
	}
	if rest := lh.Measures[1].Voices[0].Elements[0].(*model.Rest); rest.Pedal == nil || !rest.Pedal.Stop ||
		rest.Dur.Cmp(model.Duration{Num: 3, Den: 4}) != 0 {
		t.Errorf("the whole-bar rest is %v with pedal %+v", rest.Dur, rest.Pedal)
	}
	if two.RightBarline != model.BarRepeatEnd {
		t.Errorf("bar 2 ends with %v", two.RightBarline)
	}
	three := rh.Measures[2]
	if three.Ending == nil || three.Ending.Numbers[0] != 1 || three.RightBarline != model.BarFinal {
		t.Errorf("bar 3: ending %+v, barline %v", three.Ending, three.RightBarline)
	}

	if g := scores[1]; g.Identity.Subtitle != "Gigue" || g.Parts[0].Time.Beats != 6 {
		t.Errorf("the second movement is %q in %+v", g.Identity.Subtitle, g.Parts[0].Time)
	}
}

func TestNotAnMEIFile(t *testing.T) {
	if _, err := Import(strings.NewReader(`<score-partwise/>`)); err == nil {
		t.Error("MusicXML was read as MEI")
	}
	if _, err := Import(strings.NewReader("not xml at all")); err == nil {
		t.Error("text was read as MEI")
	}
}
