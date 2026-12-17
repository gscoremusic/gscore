/*
 * link_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package gscore

import (
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/symbol"
)

// band is two movements: a saxophone, which is written a sixth above where
// it sounds, beside a drum kit, whose notes are drums and not pitches. The
// two things a link in MusicXML lost, and what this one is for.
func band(t *testing.T) []*model.Score {
	t.Helper()
	first := model.NewScore()
	first.Identity.Title = "Shared"
	sax := first.Parts[0]
	sax.Name = "Alto Sax"
	sax.Instrument = model.AltoSax
	sax.Transpose = model.TranspositionFor(model.AltoSax)
	sax.Sound = "wind.reed.saxophone.alto"
	n := &model.Note{Pitch: model.Pitch{Step: model.StepG, Octave: 4},
		Dur: model.Duration{Num: 1, Den: 4}}
	n.Symbols = []model.SymbolMark{{Name: "wiggle"}}
	sax.Measures[0].Voices[0].Elements = []model.Element{n}

	perc, ok := model.ClefNamed("percussion")
	if !ok {
		t.Fatal("no percussion clef")
	}
	drums := &model.Part{
		Name: "Drums", Clef: perc, Sound: "drum.group.set",
		Key: sax.Key, Time: sax.Time,
		Measures: []*model.Measure{{Voices: []*model.Voice{{Elements: []model.Element{
			&model.Note{Pitch: model.Pitch{Step: model.StepA, Octave: 3},
				Dur: model.Duration{Num: 1, Den: 4}, Percussion: 36},
		}}}}},
	}
	first.Parts = append(first.Parts, drums)

	// What a link leaves behind.
	first.Cover = &model.Artwork{Data: bytes.Repeat([]byte{0xff}, 4096), Format: "png"}
	first.Comments = []model.Comment{{Text: "too loud here", Author: "somebody"}}

	second := model.NewScore()
	second.Identity.Title = "Shared, slowly"
	return []*model.Score{first, second}
}

func TestALinkCarriesTheInstrumentsOfEveryStaff(t *testing.T) {
	scores := band(t)
	reg := symbol.NewRegistry()
	if err := reg.Add(&symbol.Symbol{Name: "wiggle", Kind: symbol.FromVector,
		Path: "M0 0L1 1", Advance: 1}); err != nil {
		t.Fatal(err)
	}
	packed, err := WriteLink(scores, reg)
	if err != nil {
		t.Fatal(err)
	}
	back, gotSymbols, err := ReadLink(packed)
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != 2 {
		t.Fatalf("%d movements came back, want 2", len(back))
	}
	if _, ok := gotSymbols.Lookup("wiggle"); !ok {
		t.Error("the symbol the saxophone uses did not come with the link")
	}
	// The music, all of it, compared as the file would write it.
	for i := range scores {
		want, got := musicJSON(t, scores[i]), musicJSON(t, back[i])
		if want != got {
			t.Errorf("movement %d changed on the way through a link:\nwant %s\ngot  %s",
				i+1, want, got)
		}
	}
	sax, drums := back[0].Parts[0], back[0].Parts[1]
	if sax.Instrument != model.AltoSax || sax.Transpose != model.TranspositionFor(model.AltoSax) {
		t.Errorf("the saxophone came back as %v transposed %+v", sax.Instrument, sax.Transpose)
	}
	if got := drums.Measures[0].Voices[0].Elements[0].(*model.Note).Percussion; got != 36 {
		t.Errorf("the bass drum came back as drum %d", got)
	}
	if back[0].Cover != nil || len(back[0].Comments) != 0 {
		t.Error("the cover and the comments went into the link")
	}
}

// musicJSON is a score as a link writes it: what is not the music left out.
func musicJSON(t *testing.T, s *model.Score) string {
	t.Helper()
	doc := encodeScore(s)
	doc.Cover, doc.Stamp, doc.Fonts, doc.Comments, doc.Cursor, doc.View = nil, nil, nil, nil, nil, nil
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The dictionary is half of every link ever sent. A link made with it is
// unreadable against anything else, so a change to the file is a change to
// the format: it belongs in a link2.dict, under a new version byte.
func TestTheLinkDictionaryNeverChanges(t *testing.T) {
	sum := sha256.Sum256(linkDict1)
	const want = "ba9da3918da54684c10c3c5b30bc7aa3fd51d60b04b89892e082d3a61b47aa91"
	if got := hex.EncodeToString(sum[:]); got != want {
		t.Fatalf("link1.dict is %s, was %s: every link already sent would stop opening", got, want)
	}
	if len(linkDict1) > 32<<10 {
		t.Fatalf("link1.dict is %d bytes; deflate looks back 32768 at most", len(linkDict1))
	}
}

// The dictionary earns its place: a short piece is a good deal shorter with
// it than without.
func TestTheDictionaryShortensAShortPiece(t *testing.T) {
	packed, err := WriteLink(band(t)[:1], nil)
	if err != nil {
		t.Fatal(err)
	}
	// The same frames, deflated from nothing.
	frames := inflateLink(t, packed)
	var plain bytes.Buffer
	fw, _ := flate.NewWriter(&plain, flate.BestCompression)
	fw.Write(frames)
	fw.Close()
	if len(packed) >= plain.Len()*3/4 {
		t.Errorf("with the dictionary %d bytes, without %d: it should save a quarter at least",
			len(packed), plain.Len())
	}
}

func inflateLink(t *testing.T, packed []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	fr := flate.NewReaderDict(bytes.NewReader(packed[1:]), linkDict1)
	if _, err := out.ReadFrom(fr); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestADamagedLinkIsRefusedAndNotAPanic(t *testing.T) {
	packed, err := WriteLink(band(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{
		nil,
		{9},                    // a layout from the future
		packed[:len(packed)/2], // cut off in the middle
		append([]byte{1}, bytes.Repeat([]byte{0x55}, 200)...),
	} {
		if _, _, err := ReadLink(bad); err == nil {
			t.Errorf("%d bytes of damage read as a score", len(bad))
		}
	}
}
