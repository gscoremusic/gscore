/*
 * versions.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package gscore

/*
 * A .gscore that keeps its versions is three files in one.
 *
 *	a PDF          renamed .pdf, it opens in anything that reads one
 *	a git bundle   git clone score.gscore gives every version saved
 *	a ZIP          the container gscore has always read
 *
 * Each of the three is found by its own reader in its own way, which is what
 * lets them share a file. Git reads from the first byte and insists the
 * pack runs to the last one. A PDF may start anywhere in the first kilobyte
 * and is found again from its end. A ZIP is read from its end alone.
 *
 * So git owns the file, and the other two are written inside its pack:
 *
 *	# v2 git bundle, the branch, a blank line
 *	PACK
 *	  carriers     the PDF, as it is
 *	  the history  commits, trees, and the files of older versions
 *	  the newest version's files, each behind a ZIP entry's header
 *	  the last carrier: the ZIP's directory, and in the ZIP's comment
 *	  the PDF's cross-reference table
 *	the pack's checksum, which is the end of the ZIP's comment
 *
 * A carrier is an object git never looks at: a blob no version refers to,
 * written without compression, so that its bytes are in the file exactly
 * as they were given. A pack holds an object as a zlib stream, and a zlib
 * stream may be made of stored blocks; that is all a carrier is.
 *
 * The files of the newest version are not written twice. A pack holds a
 * file deflated, and so does a ZIP: the entry's header is put in a carrier
 * just in front of the object, and the entry's data is the object's own.
 *
 * One thing does not fit. A stored block holds 64 kilobytes at most, the
 * blocks of a carrier are five bytes apart, and the music font in a PDF is
 * a single stream of 400. It is written as a second zlib layer, itself of
 * stored blocks, whose blocks are the carrier's own: the same five bytes
 * are the header of both. The PDF is told to inflate the stream twice. Both
 * layers then end at the same byte and are followed by one checksum, which
 * has to be right for both, and a line of padding in front of the stream is
 * chosen so that it is.
 *
 * The idea of a PDF that is a git repository is Evan Sultanik's, in
 * PoC||GTFO 15:07.
 */

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/adler32"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/stricaud/gscore/internal/gitstore"
	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/symbol"
)

// Save is one writing of a .gscore: what goes in it, and how.
type Save struct {
	Scores  []*model.Score
	Symbols *symbol.Registry
	// PDF is the drawing of the score put where a PDF reader finds it, and
	// nothing where the file is to carry none. It is of this save alone:
	// the versions keep the music, not pictures of it.
	PDF []byte
	// Password locks the file. A locked file carries no PDF.
	Password string
	// History is the versions the file has so far, to which this save is
	// added. Nil writes the file as it was before versions were kept: a
	// PDF with a ZIP after it.
	History *gitstore.Repo
	// Message is what this version is called in the history, and When is
	// when it was saved.
	Message string
	When    time.Time
	// Always records a version even where nothing has changed since the
	// last one: somebody naming where they have got to.
	Always bool
}

// Write writes the file.
func (s Save) Write(w io.Writer) error {
	if len(s.Scores) == 0 {
		return errors.New("gscore: there is no score to save")
	}
	if s.History == nil {
		if s.Password != "" {
			return WriteAllEncrypted(w, s.Scores, s.Symbols, s.Password)
		}
		return WriteAllWithPDF(w, s.Scores, s.Symbols, s.PDF)
	}
	entries, err := collect(s.Scores, s.Symbols, usedByAll(s.Scores))
	if err != nil {
		return err
	}
	files := make(map[string][]byte, len(entries))
	for _, e := range entries {
		files[e.name] = e.data
	}
	if s.Always || s.History.Head.IsZero() || !s.History.Unchanged(files) {
		message := s.Message
		if message == "" {
			message = "Saved"
		}
		s.History.Add(files, s.When, message)
	}
	if s.Password != "" {
		// What is sealed is the same file without its PDF: the versions
		// are inside the lock with the music they are versions of.
		var inner bytes.Buffer
		if err := writeVersioned(&inner, entries, s.History, nil, s.When); err != nil {
			return err
		}
		return sealContainer(w, inner.Bytes(), s.Password)
	}
	return writeVersioned(w, entries, s.History, s.PDF, s.When)
}

// ReadRaw reads a score from its bare score.json: the music of a .gscore
// as it lies in a folder, which is what git gives when a file that keeps
// its versions is cloned, and what `git show REVISION:score.json` prints.
//
// Whatever the file is called, it is read as the score. Where it is called
// score.json it is taken to be lying in a container that was unpacked
// around it, and what a container holds beside the music is read from
// beside it: the other movements, the drawings and the fonts. A file of
// any other name is one somebody put somewhere by itself, and what
// happens to be in that folder is not the score's.
func ReadRaw(path string) ([]*model.Score, *symbol.Registry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	put := func(name string, data []byte) error {
		f, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	}
	if err := put("score.json", data); err != nil {
		return nil, nil, err
	}
	if filepath.Base(path) == "score.json" {
		dir := filepath.Dir(path)
		// Only what a container holds. The folder is somebody's, and has
		// a .git in it at the least.
		for _, part := range []string{"META-INF", "movements", "symbols", "fonts"} {
			root := filepath.Join(dir, part)
			_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil // not there, or not to be read: left out
				}
				rel, err := filepath.Rel(dir, p)
				if err != nil {
					return nil
				}
				if data, err := os.ReadFile(p); err == nil {
					_ = put(filepath.ToSlash(rel), data)
				}
				return nil
			})
		}
	}
	if err := zw.Close(); err != nil {
		return nil, nil, err
	}
	return ReadAllWithPassword(&b, "")
}

// HasPDF says whether a PDF reader finds a drawing in a file: one in front
// of the container, or one laid through a file that keeps its versions.
//
// Asked the way a reader asks. The header of a PDF has to be within the
// first 1024 bytes of its file and need not be the first of them, which
// is the allowance that lets a git bundle begin the file instead.
func HasPDF(data []byte) bool {
	return bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF-"))
}

// ReadHistory returns the versions a .gscore keeps, and nil where it keeps
// none: a file from before there were versions, or one saved without them.
func ReadHistory(data []byte, password string) (*gitstore.Repo, error) {
	if !gitstore.IsBundle(data) {
		inner, err := unlocked(data, password)
		if err != nil {
			return nil, err
		}
		if inner == nil || !gitstore.IsBundle(inner) {
			return nil, nil
		}
		data = inner
	}
	return gitstore.ReadBundle(data)
}

// ReadVersion loads the score as one of its versions had it.
func ReadVersion(repo *gitstore.Repo, id gitstore.ID) ([]*model.Score, *symbol.Registry, error) {
	files, err := repo.Files(id)
	if err != nil {
		return nil, nil, err
	}
	// As the container it was, and read as one: a version is a .gscore's
	// worth of files, and there is one reader of those.
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, name := range names {
		f, err := zw.Create(name)
		if err != nil {
			return nil, nil, err
		}
		if _, err := f.Write(files[name]); err != nil {
			return nil, nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, nil, err
	}
	return ReadAllWithPassword(&b, "")
}

/*
 * The layout.
 */

// blockMax is as much as one stored block of a zlib stream holds.
const blockMax = 65535

// errNoRoom says the PDF could not be laid out in the file: a table of it
// too long for the block it has to sit in. The file is then written
// without one.
var errNoRoom = errors.New("gscore: the PDF does not fit in a file that keeps its versions")

// writeVersioned writes the three-way file. Without a PDF it is two-way: a
// git bundle and a ZIP.
func writeVersioned(w io.Writer, entries []entry, repo *gitstore.Repo, pdf []byte, when time.Time) error {
	var doc *pdfLayout
	if len(pdf) > 0 {
		// A PDF that cannot be laid out is left out, and the music is
		// still saved with its versions: what is lost is a drawing that
		// can be made again, not the score.
		doc, _ = layoutPDF(pdf)
	}
	out, err := assemble(entries, repo, doc, when)
	if errors.Is(err, errNoRoom) && doc != nil {
		out, err = assemble(entries, repo, nil, when)
	}
	if err != nil {
		return err
	}
	_, err = w.Write(out)
	return err
}

func assemble(entries []entry, repo *gitstore.Repo, doc *pdfLayout, when time.Time) ([]byte, error) {
	// The files of the newest version, which are written behind ZIP
	// headers, and everything else the history holds.
	shared := map[gitstore.ID]bool{}
	for _, e := range entries {
		shared[gitstore.HashOf(gitstore.Blob, e.data)] = true
	}
	var plain []*gitstore.Object
	for _, o := range repo.Objects() {
		if !shared[o.ID] {
			plain = append(plain, o)
		}
	}
	count := len(plain) + 2*len(shared) + 1
	if doc != nil {
		count += len(doc.carriers)
	}

	var out bytes.Buffer
	out.Write(repo.BundleHeader())
	packAt := out.Len()
	out.Write(gitstore.PackHeader(count))

	// The PDF first: its header has to be within the first kilobyte.
	var pdfAt int
	where := map[int]int{}
	if doc != nil {
		for i, c := range doc.carriers {
			b, err := c.emit(out.Len())
			if err != nil {
				return nil, err
			}
			out.Write(b)
			if i == 0 {
				pdfAt = c.(*textCarrier).litAt
			}
			c.places(where)
		}
	}

	for _, o := range plain {
		out.Write(gitstore.ObjectHeader(o.Kind, len(o.Data)))
		out.Write(o.Pack())
	}

	// The newest version's files. Each is one object of the pack, with a
	// ZIP entry's header in a carrier just in front of it.
	date, clock := dosTime(when)
	var central bytes.Buffer
	written := map[gitstore.ID]zipPlace{}
	for _, e := range entries {
		id := gitstore.HashOf(gitstore.Blob, e.data)
		place, done := written[id]
		if !done {
			o, ok := repo.Get(id)
			if !ok {
				return nil, fmt.Errorf("gscore: %s is not in the version being written", e.name)
			}
			packed := o.Pack()
			if len(packed) < 6 || packed[1]&0x20 != 0 {
				return nil, fmt.Errorf("gscore: %s cannot be shared with the ZIP", e.name)
			}
			hdr := gitstore.ObjectHeader(gitstore.Blob, len(e.data))
			// The entry's "extra field" is what lies between its header
			// and the deflated bytes: the carrier's checksum, the object's
			// header, and the two bytes a zlib stream begins with.
			extra := 4 + 4 + len(hdr) + 2
			place = zipPlace{
				crc:  crc32.ChecksumIEEE(e.data),
				size: len(packed) - 6, full: len(e.data), extra: extra,
			}
			local := zipLocal(e.name, place, date, clock)
			local = binary.LittleEndian.AppendUint16(local, 0x6767)
			local = binary.LittleEndian.AppendUint16(local, uint16(extra-4))
			c := &textCarrier{body: local}
			b, _ := c.emit(out.Len())
			out.Write(b)
			place.at = c.litAt
			out.Write(hdr)
			out.Write(packed)
			written[id] = place
		}
		// A second entry with the bytes of an earlier one points at that
		// one's data: the pack holds an object once.
		central.Write(zipCentral(e.name, place, date, clock))
	}

	// The last carrier: the directory, the end record, and in the comment
	// the PDF's table and its end.
	var xref []byte
	if doc != nil {
		size := 0
		for num := range where {
			size = max(size, num+1)
		}
		xref = fmt.Appendf(nil, "\nxref\n0 %d\n0000000000 65535 f \n", size)
		for num := 1; num < size; num++ {
			at, ok := where[num]
			if !ok {
				return nil, errNoRoom
			}
			xref = fmt.Appendf(xref, "%010d 00000 n \n", at-pdfAt)
		}
		xref = fmt.Appendf(xref, "trailer\n%s\nstartxref\n", doc.trailer)
	}
	const endLen = 22
	tailLen := 0
	if doc != nil {
		tailLen = len(xref) + 10 + len("\n%%EOF\n")
	}
	litLen := central.Len() + endLen + tailLen
	if litLen > blockMax || tailLen+24 > 0xffff || len(entries) > 0xffff {
		return nil, errNoRoom
	}
	litAt := out.Len() + len(gitstore.ObjectHeader(gitstore.Blob, litLen)) + 7

	lit := append([]byte(nil), central.Bytes()...)
	lit = binary.LittleEndian.AppendUint32(lit, 0x06054b50)
	lit = binary.LittleEndian.AppendUint16(lit, 0)
	lit = binary.LittleEndian.AppendUint16(lit, 0)
	lit = binary.LittleEndian.AppendUint16(lit, uint16(len(entries)))
	lit = binary.LittleEndian.AppendUint16(lit, uint16(len(entries)))
	lit = binary.LittleEndian.AppendUint32(lit, uint32(central.Len()))
	lit = binary.LittleEndian.AppendUint32(lit, uint32(litAt))
	// The comment runs to the end of the file: the PDF's table, then this
	// carrier's checksum and the pack's.
	lit = binary.LittleEndian.AppendUint16(lit, uint16(tailLen+24))
	if doc != nil {
		// Where the table is, counted from the PDF's own header as every
		// reader counts it when something stands in front of one.
		xrefAt := litAt + central.Len() + endLen + 1
		lit = append(lit, xref...)
		lit = fmt.Appendf(lit, "%010d\n%%%%EOF\n", xrefAt-pdfAt)
	}
	last := &textCarrier{body: lit}
	b, err := last.emit(out.Len())
	if err != nil {
		return nil, err
	}
	out.Write(b)

	sum := sha1.Sum(out.Bytes()[packAt:])
	out.Write(sum[:])
	return out.Bytes(), nil
}

/*
 * The ZIP's records.
 */

// zipPlace is where an entry's data is and what it is.
type zipPlace struct {
	at    int // of its local header in the file
	crc   uint32
	size  int // deflated
	full  int
	extra int
}

func dosTime(t time.Time) (date, clock uint16) {
	if t.Year() < 1980 {
		t = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	date = uint16(t.Day() + int(t.Month())<<5 + (t.Year()-1980)<<9)
	clock = uint16(t.Second()/2 + t.Minute()<<5 + t.Hour()<<11)
	return date, clock
}

// zipFlags says a name is UTF-8 where it is not plain ASCII, as a ZIP has
// to be told.
func zipFlags(name string) uint16 {
	for i := 0; i < len(name); i++ {
		if name[i] >= utf8.RuneSelf {
			return 0x800
		}
	}
	return 0
}

func zipLocal(name string, p zipPlace, date, clock uint16) []byte {
	b := binary.LittleEndian.AppendUint32(nil, 0x04034b50)
	b = binary.LittleEndian.AppendUint16(b, 20)
	b = binary.LittleEndian.AppendUint16(b, zipFlags(name))
	b = binary.LittleEndian.AppendUint16(b, 8) // deflated
	b = binary.LittleEndian.AppendUint16(b, clock)
	b = binary.LittleEndian.AppendUint16(b, date)
	b = binary.LittleEndian.AppendUint32(b, p.crc)
	b = binary.LittleEndian.AppendUint32(b, uint32(p.size))
	b = binary.LittleEndian.AppendUint32(b, uint32(p.full))
	b = binary.LittleEndian.AppendUint16(b, uint16(len(name)))
	b = binary.LittleEndian.AppendUint16(b, uint16(p.extra))
	return append(b, name...)
}

func zipCentral(name string, p zipPlace, date, clock uint16) []byte {
	b := binary.LittleEndian.AppendUint32(nil, 0x02014b50)
	b = binary.LittleEndian.AppendUint16(b, 20)
	b = binary.LittleEndian.AppendUint16(b, 20)
	b = binary.LittleEndian.AppendUint16(b, zipFlags(name))
	b = binary.LittleEndian.AppendUint16(b, 8)
	b = binary.LittleEndian.AppendUint16(b, clock)
	b = binary.LittleEndian.AppendUint16(b, date)
	b = binary.LittleEndian.AppendUint32(b, p.crc)
	b = binary.LittleEndian.AppendUint32(b, uint32(p.size))
	b = binary.LittleEndian.AppendUint32(b, uint32(p.full))
	b = binary.LittleEndian.AppendUint16(b, uint16(len(name)))
	b = binary.LittleEndian.AppendUint16(b, 0) // extra
	b = binary.LittleEndian.AppendUint16(b, 0) // comment
	b = binary.LittleEndian.AppendUint16(b, 0) // disk
	b = binary.LittleEndian.AppendUint16(b, 0) // internal attributes
	b = binary.LittleEndian.AppendUint32(b, 0) // external attributes
	b = binary.LittleEndian.AppendUint32(b, uint32(p.at))
	return append(b, name...)
}

/*
 * Carriers.
 */

// carrier is an object of the pack that holds bytes for another reader.
type carrier interface {
	// size is how many bytes it holds, which is what git is told.
	size() int
	// emit writes the object, given where in the file it starts.
	emit(start int) ([]byte, error)
	// places records where each PDF object it holds ended up.
	places(where map[int]int)
}

// textCarrier holds up to one stored block of bytes.
type textCarrier struct {
	body []byte
	// marks is where each PDF object in it begins, by number.
	marks map[int]int
	// litAt is where its bytes are in the file, once written.
	litAt int
}

func (c *textCarrier) size() int { return len(c.body) }

func (c *textCarrier) emit(start int) ([]byte, error) {
	if len(c.body) > blockMax {
		return nil, errNoRoom
	}
	hdr := gitstore.ObjectHeader(gitstore.Blob, len(c.body))
	c.litAt = start + len(hdr) + 7
	out := append(hdr, 0x78, 0x01, 0x01)
	out = binary.LittleEndian.AppendUint16(out, uint16(len(c.body)))
	out = binary.LittleEndian.AppendUint16(out, ^uint16(len(c.body)))
	out = append(out, c.body...)
	return binary.BigEndian.AppendUint32(out, adler32.Checksum(c.body)), nil
}

func (c *textCarrier) places(where map[int]int) {
	for num, at := range c.marks {
		where[num] = c.litAt + at
	}
}

// padLen is how long the line of padding in front of a big stream is: long
// enough that its bytes can be chosen to make any checksum.
const padLen = 600

// lengthMark stands in a stream's dictionary where its length goes, until
// the length is known. Ten characters, which is how the length is written.
const lengthMark = "@@@@@@@@@@"

// streamCarrier holds one PDF stream too big for a stored block.
type streamCarrier struct {
	num int
	// head is the object up to and including "stream" and its newline,
	// with lengthMark where the length goes.
	head []byte
	// data is the stream as the PDF had it.
	data []byte
	// nextHdr is how long the header of the object after this one is: it
	// lies between the end of the stream and the word that closes it, so
	// the stream's length has to count it.
	nextHdr int
	objAt   int
}

// first is how much of the stream the first block holds, after the padding
// and the head.
func (c *streamCarrier) first() int {
	return min(len(c.data), blockMax-(1+padLen+1+len(c.head)+7))
}

func (c *streamCarrier) size() int { return 1 + padLen + 1 + len(c.head) + 7 + len(c.data) }

func (c *streamCarrier) places(where map[int]int) { where[c.num] = c.objAt }

func (c *streamCarrier) emit(start int) ([]byte, error) {
	c1 := c.first()
	if c1 < 0 {
		return nil, errNoRoom
	}
	rest := c.data[c1:]
	blocks := (len(rest) + blockMax - 1) / blockMax

	// What the PDF is told the stream's length is: the inner zlib stream
	// from its first byte to its checksum, and then what stands between
	// that and "endstream" — the header of the next object of the pack.
	// An inflater stops at the end of its stream and does not read it.
	length := 2 + 5*(1+blocks) + len(c.data) + 4 + c.nextHdr + 7
	head := bytes.Replace(c.head, []byte(lengthMark), fmt.Appendf(nil, "%010d", length), 1)

	final := func(last bool) byte {
		if last {
			return 1
		}
		return 0
	}
	// The inner stream begins inside the first block, with a block header
	// of its own. Every block after that has one header for both.
	inner := []byte{0x78, 0x01, final(blocks == 0)}
	inner = binary.LittleEndian.AppendUint16(inner, uint16(c1))
	inner = binary.LittleEndian.AppendUint16(inner, ^uint16(c1))

	suffix := append([]byte{'\n'}, head...)
	suffix = append(suffix, inner...)
	want := adler32.Checksum(c.data)
	pad, err := forge([]byte{'%'}, padLen, suffix, c.data, want)
	if err != nil {
		return nil, err
	}

	block1 := append([]byte{'%'}, pad...)
	block1 = append(block1, suffix...)
	block1 = append(block1, c.data[:c1]...)

	hdr := gitstore.ObjectHeader(gitstore.Blob, c.size())
	c.objAt = start + len(hdr) + 7 + 1 + padLen + 1
	out := append(hdr, 0x78, 0x01, final(blocks == 0))
	out = binary.LittleEndian.AppendUint16(out, uint16(len(block1)))
	out = binary.LittleEndian.AppendUint16(out, ^uint16(len(block1)))
	out = append(out, block1...)
	for i := 0; i < blocks; i++ {
		chunk := rest[i*blockMax : min(len(rest), (i+1)*blockMax)]
		out = append(out, final(i == blocks-1))
		out = binary.LittleEndian.AppendUint16(out, uint16(len(chunk)))
		out = binary.LittleEndian.AppendUint16(out, ^uint16(len(chunk)))
		out = append(out, chunk...)
	}
	return binary.BigEndian.AppendUint32(out, want), nil
}

// forge chooses padding so that prefix, the padding, suffix and data
// together have the checksum want, and returns the padding.
//
// Adler-32 is two sums: of the bytes, and of the bytes each counted once
// for every byte from it to the end. The first is set by what the padding
// adds up to. The second is then moved without changing the first, by
// taking from one byte of the padding and giving to another: a unit moved
// d places towards the front adds d.
//
// No byte of it is a line ending, because it stands in a PDF comment, which
// one would close.
func forge(prefix []byte, n int, suffix, data []byte, want uint32) ([]byte, error) {
	const mod = 65521
	h := adler32.New()
	h.Write(prefix)
	h.Write(make([]byte, n))
	h.Write(suffix)
	h.Write(data)
	base := h.Sum32()
	a := (int(want&0xffff) - int(base&0xffff) + mod) % mod
	b := (int(want>>16) - int(base>>16) + mod) % mod

	// The sum of the padding, as near the middle of what n bytes can add
	// up to as the checksum allows, so there is room to move both ways.
	total := a
	if 2*(128*n-a) >= mod {
		total += mod * ((128*n - a + mod/2) / mod)
	}
	pad := make([]int, n)
	for j := range pad {
		pad[j] = total / n
		if j < total%n {
			pad[j]++
		}
	}
	whole := len(prefix) + n + len(suffix) + len(data)
	have := 0
	for j, v := range pad {
		weight := (whole - (len(prefix) + j)) % mod
		have = (have + weight*v) % mod
	}
	delta := (b - have + mod) % mod
	for i := 0; i < n/2 && delta > 0; i++ {
		j := n - 1 - i
		d := j - i
		t := min(delta/d, 255-pad[i], pad[j]-14)
		if t <= 0 {
			continue
		}
		pad[i] += t
		pad[j] -= t
		delta -= t * d
	}
	if delta != 0 {
		return nil, errNoRoom
	}
	out := make([]byte, n)
	for j, v := range pad {
		if v < 14 || v > 255 {
			return nil, errNoRoom
		}
		out[j] = byte(v)
	}
	return out, nil
}

/*
 * The PDF, taken apart to be laid out again.
 */

// pdfLayout is a PDF as the carriers that will hold it.
type pdfLayout struct {
	carriers []carrier
	// trailer is its trailer dictionary, written again after the new
	// table.
	trailer []byte
}

// bigStream is how long an object with a stream has to be before it is
// given a carrier of its own.
const bigStream = 30000

// textRoom is how full a carrier of small objects is allowed to get.
const textRoom = 60000

var (
	pdfStartRe  = regexp.MustCompile(`startxref\s+(\d+)\s+%%EOF\s*$`)
	pdfEntryRe  = regexp.MustCompile(`(\d{10}) (\d{5}) ([nf])`)
	pdfLengthRe = regexp.MustCompile(`/Length (\d+) >>\nstream\n`)
	pdfNumRe    = regexp.MustCompile(`^(\d+) 0 obj\b`)
)

// layoutPDF takes a PDF apart into the carriers that hold it.
//
// A PDF as gscore writes one: a table of its objects at the end, each
// object whole and in one place. It is not a reader of PDFs in general,
// and one it cannot follow is refused, which leaves the file without one.
func layoutPDF(pdf []byte) (*pdfLayout, error) {
	bad := errors.New("gscore: the PDF is not laid out as gscore writes one")
	m := pdfStartRe.FindSubmatch(pdf)
	if m == nil {
		return nil, bad
	}
	xrefAt, _ := strconv.Atoi(string(m[1]))
	if xrefAt <= 0 || xrefAt >= len(pdf) || !bytes.HasPrefix(pdf[xrefAt:], []byte("xref")) {
		return nil, bad
	}
	table, after, ok := bytes.Cut(pdf[xrefAt:], []byte("trailer"))
	if !ok {
		return nil, bad
	}
	trailer, _, ok := bytes.Cut(after, []byte("startxref"))
	if !ok {
		return nil, bad
	}
	var offsets []int
	for i, e := range pdfEntryRe.FindAllSubmatch(table, -1) {
		if i == 0 {
			continue // the head of the free list
		}
		if e[3][0] != 'n' {
			return nil, bad
		}
		at, _ := strconv.Atoi(string(e[1]))
		offsets = append(offsets, at)
	}
	if len(offsets) == 0 {
		return nil, bad
	}
	order := append([]int(nil), offsets...)
	sort.Ints(order)

	doc := &pdfLayout{trailer: bytes.TrimSpace(trailer)}
	text := &textCarrier{body: append([]byte(nil), pdf[:order[0]]...), marks: map[int]int{}}
	doc.carriers = append(doc.carriers, text)
	for i, at := range order {
		end := xrefAt
		if i+1 < len(order) {
			end = order[i+1]
		}
		if at >= end {
			return nil, bad
		}
		raw := pdf[at:end]
		nm := pdfNumRe.FindSubmatch(raw)
		if nm == nil {
			return nil, bad
		}
		num, _ := strconv.Atoi(string(nm[1]))

		if lm := pdfLengthRe.FindSubmatchIndex(raw); lm != nil && len(raw) > bigStream {
			n, _ := strconv.Atoi(string(raw[lm[2]:lm[3]]))
			if lm[1]+n > len(raw) {
				return nil, bad
			}
			// Inflated twice now: once out of the layer that carries it,
			// and once as it always was.
			head := raw[:lm[0]]
			switch {
			case bytes.Contains(head, []byte("/Filter /FlateDecode")):
				head = bytes.Replace(head, []byte("/Filter /FlateDecode"), []byte("/Filter [/FlateDecode /FlateDecode]"), 1)
			case bytes.Contains(head, []byte("/Filter")):
				return nil, bad
			default:
				head = append(append([]byte(nil), head...), "/Filter /FlateDecode "...)
			}
			head = append(append([]byte(nil), head...), "/Length "+lengthMark+" >>\nstream\n"...)
			doc.carriers = append(doc.carriers, &streamCarrier{
				num: num, head: head, data: raw[lm[1] : lm[1]+n],
			})
			text = &textCarrier{body: append([]byte(nil), raw[lm[1]+n:]...), marks: map[int]int{}}
			doc.carriers = append(doc.carriers, text)
			continue
		}
		if len(raw) > textRoom {
			return nil, bad
		}
		if len(text.body)+len(raw) > textRoom {
			text = &textCarrier{marks: map[int]int{}}
			doc.carriers = append(doc.carriers, text)
		}
		text.marks[num] = len(text.body)
		text.body = append(text.body, raw...)
	}
	// Something harmless to read after the last object of each carrier. A
	// PDF reader looks a token or two past the "endobj" it has just read,
	// and what stands there otherwise is the carrier's checksum: read as
	// PDF it is rubbish, and a reader that opens the file perfectly well
	// says so on the way.
	for _, c := range doc.carriers {
		if t, ok := c.(*textCarrier); ok {
			t.body = append(t.body, "0 0 0\n"...)
		}
	}
	for i, c := range doc.carriers {
		if s, ok := c.(*streamCarrier); ok {
			s.nextHdr = len(gitstore.ObjectHeader(gitstore.Blob, doc.carriers[i+1].size()))
		}
	}
	return doc, nil
}
