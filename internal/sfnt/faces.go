/*
 * faces.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package sfnt

import (
	"encoding/binary"
	"errors"
	"io"
	"sort"
	"strings"
	"unicode/utf16"
)

// What a font file says about itself, and one font taken out of a file
// that holds several.
//
// Parse reads a font to draw with it: the widths, and which glyph is which
// character. Choosing a font needs less and needs it of every font on the
// machine — what family it is, and whether it is the bold or the italic of
// that family — so that is read here on its own, from the three small
// tables that say it, without loading a hundred megabytes of Chinese to
// learn that the file is called PingFang.

// Face is one font in a file.
type Face struct {
	// Family is the name the font is chosen by: "Avenir Next", not "Avenir
	// Next Demi Bold Italic".
	Family string
	// Style is what the font calls this face of the family: "Bold Italic".
	Style string
	// Weight is 400 for a regular face and 700 for a bold one, and
	// whatever the font says for the ones between and beyond.
	Weight       int
	Bold, Italic bool
	// Restricted says the font's licence forbids carrying it inside a
	// document, which the font records in itself.
	Restricted bool
	// Offset is where this font's table directory is in the file: nothing
	// for a file that is one font, and somewhere further on for each font
	// of a collection.
	Offset int
}

const collectionTag = 0x74746366 // "ttcf"

// Faces lists the fonts in a file, reading only what names them.
func Faces(r io.ReaderAt) ([]Face, error) {
	head := make([]byte, 12)
	if _, err := r.ReadAt(head, 0); err != nil {
		return nil, errors.New("sfnt: not a font: too short")
	}
	offsets := []int{0}
	if be32(head, 0) == collectionTag {
		n := int(be32(head, 8))
		if n <= 0 || n > 4096 {
			return nil, errors.New("sfnt: a collection of no fonts")
		}
		list := make([]byte, 4*n)
		if _, err := r.ReadAt(list, 12); err != nil {
			return nil, errors.New("sfnt: the collection's list runs past the end")
		}
		offsets = offsets[:0]
		for i := 0; i < n; i++ {
			offsets = append(offsets, int(be32(list, 4*i)))
		}
	}
	var out []Face
	for _, off := range offsets {
		tables, err := someTables(r, off, "name", "OS/2", "head")
		if err != nil {
			continue
		}
		f := Face{Offset: off, Weight: 400}
		name := tables["name"]
		// The family a typographer means, where the font gives one: the
		// older field splits a family of nine weights into nine families.
		f.Family = nameString(name, 16)
		f.Style = nameString(name, 17)
		if f.Family == "" {
			f.Family = nameString(name, 1)
			f.Style = nameString(name, 2)
		}
		if f.Family == "" {
			continue
		}
		if os2 := tables["OS/2"]; len(os2) >= 64 {
			f.Weight = int(be16(os2, 4))
			f.Restricted = be16(os2, 8)&0x0002 != 0
			sel := be16(os2, 62)
			f.Italic = sel&0x0001 != 0 || sel&0x0200 != 0
			f.Bold = sel&0x0020 != 0
		} else if h := tables["head"]; len(h) >= 46 {
			style := be16(h, 44)
			f.Bold, f.Italic = style&1 != 0, style&2 != 0
			if f.Bold {
				f.Weight = 700
			}
		}
		if f.Weight >= 600 {
			f.Bold = true
		}
		// Some fonts leave the bit unset on a face they call italic.
		if low := strings.ToLower(f.Style); strings.Contains(low, "italic") || strings.Contains(low, "oblique") {
			f.Italic = true
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return nil, errors.New("sfnt: no font in the file names itself")
	}
	return out, nil
}

// someTables reads the named tables of the font whose directory is at off.
func someTables(r io.ReaderAt, off int, want ...string) (map[string][]byte, error) {
	head := make([]byte, 12)
	if _, err := r.ReadAt(head, int64(off)); err != nil {
		return nil, err
	}
	switch be32(head, 0) {
	case 0x4F54544F, 0x00010000, 0x74727565:
	default:
		return nil, errors.New("sfnt: not a font")
	}
	n := int(be16(head, 4))
	dir := make([]byte, 16*n)
	if _, err := r.ReadAt(dir, int64(off)+12); err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for i := 0; i < n; i++ {
		tag := string(dir[16*i : 16*i+4])
		wanted := false
		for _, w := range want {
			wanted = wanted || w == tag
		}
		if !wanted {
			continue
		}
		at, length := int64(be32(dir, 16*i+8)), int(be32(dir, 16*i+12))
		if length <= 0 || length > 8<<20 {
			continue
		}
		b := make([]byte, length)
		if _, err := r.ReadAt(b, at); err != nil {
			continue
		}
		out[tag] = b
	}
	return out, nil
}

// nameString reads one of a font's names: in English where it has one, as
// Windows writes it, and failing that as a Macintosh does.
func nameString(t []byte, id uint16) string {
	if len(t) < 6 {
		return ""
	}
	count := int(be16(t, 2))
	strOff := int(be16(t, 4))
	best, rank := "", 0
	for i := 0; i < count; i++ {
		rec := 6 + i*12
		if rec+12 > len(t) {
			break
		}
		platform, encoding, lang := be16(t, rec), be16(t, rec+2), be16(t, rec+4)
		if be16(t, rec+6) != id {
			continue
		}
		length := int(be16(t, rec+8))
		off := strOff + int(be16(t, rec+10))
		if off < 0 || length <= 0 || off+length > len(t) {
			continue
		}
		raw := t[off : off+length]
		var s string
		r := 0
		switch {
		case platform == 3 && (encoding == 0 || encoding == 1 || encoding == 10), platform == 0:
			u := make([]uint16, length/2)
			for j := range u {
				u[j] = be16(raw, 2*j)
			}
			s = string(utf16.Decode(u))
			r = 2
			if platform == 3 && lang == 0x0409 {
				r = 4
			}
		case platform == 1 && encoding == 0:
			// Mac Roman, of which the part a font's name uses is ASCII.
			b := make([]rune, 0, length)
			for _, c := range raw {
				if c < 0x80 {
					b = append(b, rune(c))
				}
			}
			s = string(b)
			r = 1
			if lang == 0 {
				r = 3
			}
		}
		if s != "" && r > rank {
			best, rank = s, r
		}
	}
	return best
}

// Extract is the font whose table directory is at offset, as a file of its
// own.
//
// A collection keeps several fonts in one file and lets them share tables,
// which is how four weights of a face fit in the room of two. A PDF and a
// web page each want one font in one file, so the one asked for is copied
// out: its own tables, a directory of them, and the checksums a font is
// required to carry worked out again for the file it has become.
//
// A file that is one font already is handed back as it is.
func Extract(data []byte, offset int) ([]byte, error) {
	if len(data) < 12 {
		return nil, errors.New("sfnt: not a font: too short")
	}
	if be32(data, 0) != collectionTag {
		if offset != 0 {
			return nil, errors.New("sfnt: the file is one font and has no font there")
		}
		return data, nil
	}
	if offset < 12 || offset+12 > len(data) {
		return nil, errors.New("sfnt: no font there in the collection")
	}
	version := be32(data, offset)
	n := int(be16(data, offset+4))
	if offset+12+16*n > len(data) {
		return nil, errors.New("sfnt: the table directory runs past the end")
	}
	type table struct {
		tag  string
		body []byte
	}
	var tables []table
	for i := 0; i < n; i++ {
		rec := offset + 12 + 16*i
		at, length := int(be32(data, rec+8)), int(be32(data, rec+12))
		if at < 0 || length < 0 || at+length > len(data) {
			continue
		}
		tables = append(tables, table{string(data[rec : rec+4]), data[at : at+length]})
	}
	sort.Slice(tables, func(a, b int) bool { return tables[a].tag < tables[b].tag })

	k := len(tables)
	entry, pow := 0, 1
	for pow*2 <= k {
		pow *= 2
		entry++
	}
	size := 12 + 16*k
	for _, t := range tables {
		size += (len(t.body) + 3) &^ 3
	}
	out := make([]byte, size)
	binary.BigEndian.PutUint32(out, version)
	binary.BigEndian.PutUint16(out[4:], uint16(k))
	binary.BigEndian.PutUint16(out[6:], uint16(pow*16))
	binary.BigEndian.PutUint16(out[8:], uint16(entry))
	binary.BigEndian.PutUint16(out[10:], uint16(k*16-pow*16))
	at := 12 + 16*k
	headAt := -1
	for i, t := range tables {
		copy(out[at:], t.body)
		if t.tag == "head" && len(t.body) >= 12 {
			headAt = at
			// Counted as nothing while the sums are taken, and filled in
			// from them at the end.
			binary.BigEndian.PutUint32(out[at+8:], 0)
		}
		rec := 12 + 16*i
		copy(out[rec:], t.tag)
		binary.BigEndian.PutUint32(out[rec+4:], checksum(out[at:at+(len(t.body)+3)&^3]))
		binary.BigEndian.PutUint32(out[rec+8:], uint32(at))
		binary.BigEndian.PutUint32(out[rec+12:], uint32(len(t.body)))
		at += (len(t.body) + 3) &^ 3
	}
	if headAt >= 0 {
		binary.BigEndian.PutUint32(out[headAt+8:], 0xB1B0AFBA-checksum(out))
	}
	return out, nil
}

// checksum is the sum a font keeps of each of its tables: the bytes as
// big-endian words, added up.
func checksum(b []byte) uint32 {
	var sum uint32
	for i := 0; i+4 <= len(b); i += 4 {
		sum += binary.BigEndian.Uint32(b[i:])
	}
	return sum
}
