/*
 * measure.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package musicxml

import (
	"encoding/xml"
	"strings"
)

// A measure's children have to keep the order they were written in.
//
// MusicXML interleaves <direction> and <note>, and the order is the meaning: a
// dynamic applies to the notes that follow it, so three dynamics in a bar are
// three separate instructions at three separate points. Go's XML decoder
// gathers same-named elements into their own slices and loses that, which
// silently reduced a bar to one dynamic in each direction. Reading and writing
// the children as one ordered list is the fix.

// measureItem is one child of a measure. Exactly one field is set.
type measureItem struct {
	Attributes *attributes
	Direction  *direction
	Note       *xmlNote
	Barline    *barline
	Shift      *shift
	// A chord symbol. It is written just before the note it stands over,
	// so it belongs in the ordered stream like a direction and not in a
	// list of its own.
	Harmony *harmonyElem
	// Print is a layout instruction: this bar begins a new line or a new
	// page.
	Print *printElem
}

// printElem is <print>, as far as the breaks.
type printElem struct {
	NewSystem string `xml:"new-system,attr,omitempty"`
	NewPage   string `xml:"new-page,attr,omitempty"`
}

// shift is <backup> or <forward>: a move of the place the next note is
// written to, without writing anything there.
//
// This is how MusicXML puts two voices on one staff, and how it puts two
// staves in one part. A bar is written through once for the first voice,
// then <backup> winds the position all the way to the start of the bar and
// it is written through again for the second. Read without honouring it,
// the second voice is simply appended to the first and the bar comes out
// holding twice the music it should.
type shift struct {
	Duration int  `xml:"duration"`
	Back     bool // <backup> rather than <forward>
	// Which line a <forward> moves along: it stands in for a rest that is
	// not printed, and that rest belongs to a voice on a staff.
	Voice string
	Staff int
}

// xmlMeasure is a measure with its children in document order.
type xmlMeasure struct {
	Number string
	// implicit="yes" is how a file says a bar is not counted: a pickup,
	// or the short bar left by a repeat. Anything else is a bar with a
	// number of its own, and that number is the file's to decide.
	Implicit bool
	Content  []measureItem
}

// add appends a child.
func (m *xmlMeasure) add(it measureItem) { m.Content = append(m.Content, it) }

// notes returns the measure's notes, for callers that do not care about order.
func (m *xmlMeasure) notes() []xmlNote {
	var out []xmlNote
	for _, it := range m.Content {
		if it.Note != nil {
			out = append(out, *it.Note)
		}
	}
	return out
}

// MarshalXML writes the measure with its children in the order held.
func (m xmlMeasure) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	start.Name = xml.Name{Local: "measure"}
	start.Attr = []xml.Attr{{Name: xml.Name{Local: "number"}, Value: m.Number}}
	if m.Implicit {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "implicit"}, Value: "yes"})
	}
	if err := e.EncodeToken(start); err != nil {
		return err
	}
	for _, it := range m.Content {
		var err error
		switch {
		case it.Attributes != nil:
			err = e.EncodeElement(it.Attributes, xml.StartElement{
				Name: xml.Name{Local: "attributes"}})
		case it.Direction != nil:
			err = e.EncodeElement(it.Direction, xml.StartElement{
				Name: xml.Name{Local: "direction"}})
		case it.Note != nil:
			err = e.EncodeElement(it.Note, xml.StartElement{
				Name: xml.Name{Local: "note"}})
		case it.Barline != nil:
			err = e.EncodeElement(it.Barline, xml.StartElement{
				Name: xml.Name{Local: "barline"}})
		case it.Harmony != nil:
			err = e.EncodeElement(it.Harmony, xml.StartElement{
				Name: xml.Name{Local: "harmony"}})
		case it.Print != nil:
			err = e.EncodeElement(it.Print, xml.StartElement{
				Name: xml.Name{Local: "print"}})
		case it.Shift != nil:
			if it.Shift.Back {
				err = e.EncodeElement(struct {
					Duration int `xml:"duration"`
				}{it.Shift.Duration}, xml.StartElement{Name: xml.Name{Local: "backup"}})
				break
			}
			err = e.EncodeElement(struct {
				Duration int    `xml:"duration"`
				Voice    string `xml:"voice,omitempty"`
				Staff    int    `xml:"staff,omitempty"`
			}{it.Shift.Duration, it.Shift.Voice, it.Shift.Staff},
				xml.StartElement{Name: xml.Name{Local: "forward"}})
		}
		if err != nil {
			return err
		}
	}
	return e.EncodeToken(start.End())
}

// UnmarshalXML reads the children in the order they appear, ignoring the ones
// gscore does not model rather than failing on them.
func (m *xmlMeasure) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	for _, a := range start.Attr {
		if a.Name.Local == "number" {
			m.Number = a.Value
		}
		if a.Name.Local == "implicit" {
			m.Implicit = strings.EqualFold(a.Value, "yes")
		}
	}
	for {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "attributes":
				var v attributes
				if err := d.DecodeElement(&v, &t); err != nil {
					return err
				}
				m.add(measureItem{Attributes: &v})
			case "direction":
				var v direction
				if err := d.DecodeElement(&v, &t); err != nil {
					return err
				}
				m.add(measureItem{Direction: &v})
			case "note":
				var v xmlNote
				if err := d.DecodeElement(&v, &t); err != nil {
					return err
				}
				m.add(measureItem{Note: &v})
			case "backup", "forward":
				var v struct {
					Duration int `xml:"duration"`
				}
				if err := d.DecodeElement(&v, &t); err != nil {
					return err
				}
				m.add(measureItem{Shift: &shift{
					Duration: v.Duration,
					Back:     t.Name.Local == "backup",
				}})
			case "barline":
				var v barline
				if err := d.DecodeElement(&v, &t); err != nil {
					return err
				}
				m.add(measureItem{Barline: &v})
			case "harmony":
				var v harmonyElem
				if err := d.DecodeElement(&v, &t); err != nil {
					return err
				}
				m.add(measureItem{Harmony: &v})
			case "print":
				var v printElem
				if err := d.DecodeElement(&v, &t); err != nil {
					return err
				}
				m.add(measureItem{Print: &v})
			default:
				if err := d.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			return nil
		}
	}
}
