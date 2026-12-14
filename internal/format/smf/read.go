/*
 * read.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Reading a standard MIDI file into what it says happened: notes struck and
 * let go on channels, and the tempo, meter, key and names given along the
 * way. Nothing is made of it here; smf.go turns it into music.
 */

package smf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"unicode/utf8"
)

// sounded is one note: struck and let go.
type sounded struct {
	track, channel int
	key, velocity  int
	start, end     int // ticks
}

// change is something given at a tick: a tempo, a meter, a key, words.
type tempoChange struct {
	tick, usPerQuarter int
}

type meterChange struct {
	tick, beats, value int
}

type keyChange struct {
	tick, fifths int
	minor        bool
}

type marker struct {
	tick int
	text string
}

// song is the file read.
type song struct {
	format        int
	ticksPerQuart int
	notes         []sounded
	tempos        []tempoChange
	meters        []meterChange
	keys          []keyChange
	markers       []marker
	// names is each track's name, and programs the instrument each
	// channel was given first, by track and channel.
	names     map[int]string
	programs  map[[2]int]int
	copyright string
	// texts and lyrics are counted, to be said rather than read; pedal is
	// how many presses of the sustaining pedal there were.
	lyrics, pedal, programChanges int
	end                           int // the last tick anything happened at
}

var errNotMIDI = errors.New("this is not a MIDI file: it does not start with MThd")

func read(b []byte) (*song, error) {
	if len(b) < 14 || string(b[:4]) != "MThd" {
		return nil, errNotMIDI
	}
	hlen := int(binary.BigEndian.Uint32(b[4:]))
	if hlen < 6 || 8+hlen > len(b) {
		return nil, errors.New("the MIDI file's header is cut short")
	}
	s := &song{
		format:   int(binary.BigEndian.Uint16(b[8:])),
		names:    map[int]string{},
		programs: map[[2]int]int{},
	}
	division := int(binary.BigEndian.Uint16(b[12:]))
	if division&0x8000 != 0 {
		// Timed in frames of a second rather than in beats: read at
		// the quarter note a file with no tempo has, 120 to the minute.
		fps := -int(int8(division >> 8))
		s.ticksPerQuart = fps * (division & 0xff) / 2
	} else {
		s.ticksPerQuart = division
	}
	if s.ticksPerQuart <= 0 {
		return nil, errors.New("the MIDI file says a beat has no length")
	}

	p := 8 + hlen
	track := 0
	for p+8 <= len(b) {
		kind := string(b[p : p+4])
		n := int(binary.BigEndian.Uint32(b[p+4:]))
		p += 8
		if n < 0 || p+n > len(b) {
			n = len(b) - p // a last track cut short is read as far as it goes
		}
		if kind == "MTrk" {
			s.track(track, b[p:p+n])
			track++
		}
		p += n
	}
	if track == 0 {
		return nil, errors.New("the MIDI file has no tracks")
	}
	sort.SliceStable(s.notes, func(i, j int) bool { return s.notes[i].start < s.notes[j].start })
	sort.SliceStable(s.tempos, func(i, j int) bool { return s.tempos[i].tick < s.tempos[j].tick })
	sort.SliceStable(s.meters, func(i, j int) bool { return s.meters[i].tick < s.meters[j].tick })
	sort.SliceStable(s.keys, func(i, j int) bool { return s.keys[i].tick < s.keys[j].tick })
	return s, nil
}

// track reads one track's events.
func (s *song) track(index int, b []byte) {
	type held struct{ start, velocity int }
	down := map[[2]int][]held{} // by channel and key, oldest first
	pedalDown := map[int]bool{}
	tick, p := 0, 0
	var status byte
	varint := func() (int, bool) {
		v := 0
		for i := 0; i < 4; i++ {
			if p >= len(b) {
				return 0, false
			}
			c := b[p]
			p++
			v = v<<7 | int(c&0x7f)
			if c&0x80 == 0 {
				return v, true
			}
		}
		return v, true
	}
	for p < len(b) {
		delta, ok := varint()
		if !ok {
			break
		}
		tick += delta
		if p >= len(b) {
			break
		}
		c := b[p]
		if c&0x80 != 0 {
			p++
			if c < 0xf0 {
				status = c // running status is kept only for channel messages
			}
		} else if status == 0 {
			break // data with nothing to belong to: the track is damaged
		} else {
			c = status
		}

		switch {
		case c == 0xff: // meta
			if p >= len(b) {
				return
			}
			kind := b[p]
			p++
			n, ok := varint()
			if !ok || p+n > len(b) {
				return
			}
			data := b[p : p+n]
			p += n
			s.meta(index, tick, kind, data)
			if kind == 0x2f {
				s.end = max(s.end, tick)
				p = len(b)
			}
		case c == 0xf0 || c == 0xf7: // system exclusive
			n, ok := varint()
			if !ok || p+n > len(b) {
				return
			}
			p += n
		case c >= 0xf0:
			// A system message with no business in a file; its length is
			// not known, so nothing after it can be trusted.
			return
		default:
			ch := int(c & 0x0f)
			need := 2
			if c&0xf0 == 0xc0 || c&0xf0 == 0xd0 {
				need = 1
			}
			if p+need > len(b) {
				return
			}
			a := int(b[p])
			v := 0
			if need == 2 {
				v = int(b[p+1])
			}
			p += need
			switch c & 0xf0 {
			case 0x90:
				if v > 0 {
					down[[2]int{ch, a}] = append(down[[2]int{ch, a}], held{tick, v})
					break
				}
				fallthrough
			case 0x80:
				k := [2]int{ch, a}
				if h := down[k]; len(h) > 0 {
					s.notes = append(s.notes, sounded{track: index, channel: ch, key: a,
						velocity: h[0].velocity, start: h[0].start, end: tick})
					down[k] = h[1:]
				}
			case 0xc0:
				key := [2]int{index, ch}
				if _, ok := s.programs[key]; !ok {
					s.programs[key] = a
				} else if s.programs[key] != a {
					s.programChanges++
				}
			case 0xb0:
				if a == 64 { // the sustaining pedal
					if v >= 64 && !pedalDown[ch] {
						s.pedal++
					}
					pedalDown[ch] = v >= 64
				}
			}
		}
		s.end = max(s.end, tick)
	}
	// A note never let go lasts to the end of its track.
	for k, hs := range down {
		for _, h := range hs {
			s.notes = append(s.notes, sounded{track: index, channel: k[0], key: k[1],
				velocity: h.velocity, start: h.start, end: max(tick, h.start+1)})
		}
	}
}

func (s *song) meta(track, tick int, kind byte, data []byte) {
	switch kind {
	case 0x51:
		if len(data) == 3 {
			us := int(data[0])<<16 | int(data[1])<<8 | int(data[2])
			if us > 0 {
				s.tempos = append(s.tempos, tempoChange{tick, us})
			}
		}
	case 0x58:
		if len(data) >= 2 && data[0] > 0 && data[1] < 7 {
			s.meters = append(s.meters, meterChange{tick, int(data[0]), 1 << data[1]})
		}
	case 0x59:
		if len(data) >= 2 {
			s.keys = append(s.keys, keyChange{tick, int(int8(data[0])), data[1] == 1})
		}
	case 0x03:
		if _, ok := s.names[track]; !ok {
			s.names[track] = text(data)
		}
	case 0x02:
		if s.copyright == "" {
			s.copyright = text(data)
		}
	case 0x05:
		s.lyrics++
	case 0x06:
		if t := text(data); t != "" {
			s.markers = append(s.markers, marker{tick, t})
		}
	}
}

// text reads the words of a meta event. MIDI says nothing of their
// encoding: UTF-8 where they are valid as it, and Latin-1, which is what
// older files were written in, where they are not.
func text(b []byte) string {
	if isUTF8(b) {
		return string(b)
	}
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

func isUTF8(b []byte) bool { return utf8.Valid(b) }

func (s *song) String() string {
	return fmt.Sprintf("format %d, %d ticks a quarter, %d notes", s.format, s.ticksPerQuart, len(s.notes))
}
