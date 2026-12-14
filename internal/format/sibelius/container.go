/*
 * container.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The outside of a .sib file: a tree of chunks, each scrambled and
 * deflated.
 *
 * Every chunk starts the same way — a 0x0F byte, "SIBELIUS" and a zero —
 * followed by big-endian words: the format version, a timestamp, and a mode
 * whose bits say whether what follows is compressed (8) and scrambled (2).
 * A chunk that is neither is a directory: a count, then that many pairs of
 * a type and an offset to another chunk. The file itself is a directory;
 * the chunk of type 1 in it is the score.
 *
 * The scrambling is an exclusive-or with a stream of pseudo-random bytes
 * from two linear congruential generators, seeded by a word stored in the
 * chunk, interleaved by a third. It hides the music from a text editor and
 * from nothing else. Under it is an ordinary zlib stream.
 */

package sibelius

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

var magic = []byte("\x0fSIBELIUS\x00")

// Chunk types in a file's directory.
const (
	chunkScore = 1
)

// chunk is one decoded chunk: either a payload or a directory of others.
type chunk struct {
	version uint32
	mode    uint32
	payload []byte // the inflated contents, for a compressed chunk
	entries []entry
}

type entry struct {
	typ, offset uint32
}

const (
	modeScrambled  = 2
	modeCompressed = 8
)

// readChunk decodes the chunk starting at off in b.
func readChunk(b []byte, off int) (*chunk, error) {
	if off < 0 || off+len(magic) > len(b) || !bytes.Equal(b[off:off+len(magic)], magic) {
		return nil, errors.New("this is not a Sibelius file: it does not start the way one does")
	}
	p := off + len(magic)
	word := func() (uint32, error) {
		if p+4 > len(b) {
			return 0, io.ErrUnexpectedEOF
		}
		v := binary.BigEndian.Uint32(b[p:])
		p += 4
		return v, nil
	}
	c := &chunk{}
	var err error
	if c.version, err = word(); err != nil {
		return nil, err
	}
	if c.version > 6 {
		if _, err = word(); err != nil { // when it was saved
			return nil, err
		}
	}
	if c.mode, err = word(); err != nil {
		return nil, err
	}
	if c.mode&modeCompressed != 0 {
		if _, err = word(); err != nil {
			return nil, err
		}
	}
	var key *keystream
	if c.mode&modeScrambled != 0 {
		p += 0x17
		seed, err := word()
		if err != nil {
			return nil, err
		}
		p += 0x23
		key = newKeystream(seed)
	}
	var items uint32
	if c.version > 0x210000 {
		if items, err = word(); err != nil {
			return nil, err
		}
	}
	if c.mode&modeCompressed == 0 {
		if items > uint32(len(b)) {
			return nil, fmt.Errorf("a directory claims %d entries", items)
		}
		for i := uint32(0); i < items; i++ {
			t, err := word()
			if err != nil {
				return nil, err
			}
			o, err := word()
			if err != nil {
				return nil, err
			}
			c.entries = append(c.entries, entry{t, o})
		}
		return c, nil
	}
	if p > len(b) {
		return nil, io.ErrUnexpectedEOF
	}
	var src io.Reader = bytes.NewReader(b[p:])
	if key != nil {
		src = &unscramble{r: bytes.NewReader(b[p:]), k: key}
	}
	z, err := zlib.NewReader(src)
	if err != nil {
		return nil, fmt.Errorf("the score could not be unpacked: %w", err)
	}
	c.payload, err = io.ReadAll(z)
	if err != nil && len(c.payload) == 0 {
		return nil, fmt.Errorf("the score could not be unpacked: %w", err)
	}
	return c, nil
}

// scoreChunk finds the score in a file and returns it decoded.
func scoreChunk(b []byte) (*chunk, error) {
	top, err := readChunk(b, 0)
	if err != nil {
		return nil, err
	}
	if top.payload != nil {
		return top, nil
	}
	for _, e := range top.entries {
		if e.typ == chunkScore && e.offset > 0 && int(e.offset) < len(b) {
			return readChunk(b, int(e.offset))
		}
	}
	return nil, errors.New("the file holds no score")
}

// keystream is the scrambling: two generators, one of them chosen or both
// mixed for each byte by a third.
type keystream struct {
	a, b, pick uint32
}

func newKeystream(seed uint32) *keystream {
	return &keystream{
		a:    seed&^7 ^ 0x1F30D27B,
		b:    seed&^7 ^ 0x3A4C80B2,
		pick: (seed & 7) << 4,
	}
}

var postXor = [4]uint32{27811, 12742, 37606, 5005}

func (k *keystream) next() byte {
	k.pick = (k.pick * 13821) & 0x7FFF
	which := (k.pick >> 8) & 3
	var v uint32
	if which != 2 {
		k.a = k.a*214013 + 2531011
		v = k.a
	}
	if which != 1 {
		k.b = k.b*1103515245 + 12345
		v ^= k.b
	}
	return byte(postXor[which] ^ (v>>16)&0x7FFF)
}

// unscramble reads through the keystream, a byte at a time so that the
// inflater asks for no more than it uses.
type unscramble struct {
	r *bytes.Reader
	k *keystream
}

func (u *unscramble) ReadByte() (byte, error) {
	c, err := u.r.ReadByte()
	if err != nil {
		return 0, err
	}
	return c ^ u.k.next(), nil
}

func (u *unscramble) Read(p []byte) (int, error) {
	for i := range p {
		c, err := u.ReadByte()
		if err != nil {
			return i, err
		}
		p[i] = c
	}
	return len(p), nil
}
