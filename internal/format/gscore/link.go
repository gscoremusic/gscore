/*
 * link.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package gscore

/*
 * A score in a link.
 *
 * The web page reads a score out of its own address: gscore.music/app/#s=…
 * opens the editor with that score in it. ABC and MusicXML went into links
 * first, but neither is the score — MusicXML forgets the drum keys and
 * the transposition, ABC most of everything — and a link that opens the
 * flute part on a piano is not the piece somebody sent. So the link carries
 * the program's own format, the same score.json a .gscore holds.
 *
 * Not a .gscore as it is, though. A file is laid out to be a file: a PDF in
 * front, JSON indented for whoever opens it in an editor, each entry
 * compressed on its own in a ZIP. Of those only the music is worth carrying,
 * and carried alone it is half the size:
 *
 *   - the JSON is written compact, with no indentation;
 *   - the entries are framed one after another and deflated as one stream,
 *     so the second movement is compressed against the first;
 *   - the stream starts from a preset dictionary (link1.dict): thirty-two
 *     kilobytes of what score.json is made of — the keys, the skeleton of
 *     a part, the notes and rests every piece has. Deflate then refers back
 *     into it from the first byte instead of spelling each of those out
 *     once. On a short piece that is a fifth to a third off the link.
 *
 * And what is not the music stays behind: the cover picture and the stamp,
 * the fonts, the comments, where the cursor was and how the score was being
 * looked at. A cover is a scan, and one scan is a megabyte of link.
 *
 * Deflate rather than anything stronger because this package is all there
 * is at both ends — the desktop writes a link and the page decodes it in the
 * same Go — and Go has deflate and nothing better. brotli and xz do a tenth
 * better on a short piece, which is less than the dictionary does.
 *
 * The bytes, before base64:
 *
 *   1              the version of this layout and of the dictionary
 *   deflate(...)   raw deflate, preset dictionary link1.dict, over frames:
 *                  uvarint length, name, uvarint length, bytes — the
 *                  entries of a container, by the names they have in one
 *
 * The dictionary is part of the format. Every link anybody has sent was
 * deflated against those exact bytes and is unreadable against any others,
 * so link1.dict never changes: a better one is link2.dict and version 2,
 * and version 1 is still read. link_test.go holds the file to its hash.
 */

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/symbol"
)

//go:embed link1.dict
var linkDict1 []byte

// LinkBase is the address a shared score is put on the end of: the web
// editor, which reads #s= out of its own address and opens what it finds.
//
// After the #, not in a query. The fragment of an address never leaves the
// browser, so the score is not sent to the site's host at all, and the
// host's limit on an address — it answers anything much over eight thousand
// characters with 414 — does not apply to it. A query would have made every
// score longer than a song unshareable.
const LinkBase = "https://gscore.music/app/#s="

// LinkMaxURL is how long a whole link may be: what every browser will open.
// Chrome takes two million characters and Firefox one; past that a link is
// refused by somebody's browser, so a score that packs to more is too big
// to share as a link, and is told so. app-score.js says the same, for the
// editor.
const LinkMaxURL = 1_000_000

// LinkLongURL is where a link starts to be at risk on the way rather than
// at the end: some mail and chat programs cut a long address short. Still
// a link, but the person sending it is told.
const LinkLongURL = 8000

// LinkShortener is the service that keeps the score behind a short link,
// https://gscore.music/app/#k=<id>: see web/shortener, and wrangler.toml
// there for how it is deployed. Empty, the editor offers the long link
// alone.
// The editor asks the core for it (/api/share), and so does the page that
// opens a short link (gscoreShortener, set in web/main_wasm.go), so this is
// the one place it is written.
const LinkShortener = "https://gscore-links.sebastien-tricaud.workers.dev"

// ShortLinkBase is what a short link is: the id goes on the end.
const ShortLinkBase = "https://gscore.music/app/#k="

// linkPrefix goes in front of the packed score in a link: "u" for bytes the
// page passes on as they are, "l" for what they are. share.js reads the two
// letters; the other formats a link can carry have letters of their own.
const linkPrefix = "ul"

// LinkText is packed bytes as the text after #s=.
func LinkText(packed []byte) string {
	return linkPrefix + base64.RawURLEncoding.EncodeToString(packed)
}

// linkVersion is the first byte of every link this writes.
const linkVersion = 1

// linkMaxSize is as much as a link is allowed to grow to once inflated. A
// link is somebody else's bytes, and sixty-four kilobytes of deflate can
// say a gigabyte of zeros.
const linkMaxSize = 64 << 20

// ErrLinkLocked refuses a locked score. A link is the music in the clear,
// for anybody who has it, which is the opposite of what the password asked.
var ErrLinkLocked = errors.New("gscore: a score locked with a password is not put in a link")

// WriteLink packs the movements of a score, and the symbols they use, into
// the bytes a link carries. See the comment at the top of this file.
func WriteLink(scores []*model.Score, symbols *symbol.Registry) ([]byte, error) {
	if len(scores) == 0 {
		return nil, errors.New("gscore: there is no score to share")
	}
	var frames []byte
	frame := func(name string, data []byte) {
		frames = binary.AppendUvarint(frames, uint64(len(name)))
		frames = append(frames, name...)
		frames = binary.AppendUvarint(frames, uint64(len(data)))
		frames = append(frames, data...)
	}

	// No generator: whoever opens the link is reading it with the page's
	// own gscore, and the version that wrote it is bytes in every link.
	info, err := json.Marshal(formatInfo{Format: "gscore", Version: FormatVersion})
	if err != nil {
		return nil, err
	}
	frame("META-INF/format.json", info)
	for i, s := range scores {
		doc := encodeScore(s)
		doc.Cover, doc.Stamp = nil, nil
		doc.Fonts = nil
		doc.Comments = nil
		doc.Cursor = nil
		doc.View = nil
		b, err := json.Marshal(doc)
		if err != nil {
			return nil, err
		}
		name := "score.json"
		if i > 0 {
			name = movementEntry(i + 1)
		}
		frame(name, b)
	}
	drawn, err := symbolEntries(symbols, usedByAll(scores))
	if err != nil {
		return nil, err
	}
	for _, e := range drawn {
		data := e.data
		if e.name == "symbols/index.json" {
			var compact bytes.Buffer
			if json.Compact(&compact, data) == nil {
				data = compact.Bytes()
			}
		}
		frame(e.name, data)
	}

	var out bytes.Buffer
	out.WriteByte(linkVersion)
	fw, err := flate.NewWriterDict(&out, flate.BestCompression, linkDict1)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(frames); err != nil {
		return nil, err
	}
	if err := fw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// ReadLink unpacks what WriteLink packed: every movement, and the symbols.
func ReadLink(data []byte) ([]*model.Score, *symbol.Registry, error) {
	container, err := LinkContainer(data)
	if err != nil {
		return nil, nil, err
	}
	return ReadAllWithPassword(bytes.NewReader(container), "")
}

// LinkContainer turns what WriteLink packed back into a .gscore: the same
// entries, in a ZIP, with nothing in front.
//
// So a score that comes in by a link is opened by the code that opens a
// file, symbols and movements and all, and is a .gscore from then on — Save
// writes it as one.
func LinkContainer(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("gscore: the link is empty")
	}
	if data[0] != linkVersion {
		return nil, fmt.Errorf(
			"gscore: the link was made by a newer gscore (layout %d); this one reads layout %d",
			data[0], linkVersion)
	}
	fr := flate.NewReaderDict(bytes.NewReader(data[1:]), linkDict1)
	defer fr.Close()
	frames, err := io.ReadAll(io.LimitReader(fr, linkMaxSize+1))
	if err != nil {
		return nil, fmt.Errorf("gscore: the link is damaged: %w", err)
	}
	if len(frames) > linkMaxSize {
		return nil, errors.New("gscore: the link unpacks to more than any score is")
	}

	var container bytes.Buffer
	zw := zip.NewWriter(&container)
	next := func() ([]byte, error) {
		n, used := binary.Uvarint(frames)
		if used <= 0 || n > uint64(len(frames)-used) {
			return nil, errors.New("gscore: the link is cut short")
		}
		b := frames[used : used+int(n)]
		frames = frames[used+int(n):]
		return b, nil
	}
	for len(frames) > 0 {
		name, err := next()
		if err != nil {
			return nil, err
		}
		body, err := next()
		if err != nil {
			return nil, err
		}
		// Stored, not deflated: the container is read once and dropped,
		// and a save writes the score out afresh.
		f, err := zw.CreateHeader(&zip.FileHeader{Name: string(name), Method: zip.Store})
		if err != nil {
			return nil, err
		}
		if _, err := f.Write(body); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return container.Bytes(), nil
}
