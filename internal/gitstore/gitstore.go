/*
 * gitstore.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Package gitstore keeps the versions of a score as a git history.
//
// A .gscore that keeps its versions is a git bundle: git clone score.gscore
// gives the score as it was at every save, and git log and git diff say
// what changed between them. So the history is not in a format of gscore's
// own that only gscore can read. It is commits, trees and blobs, written
// the way git writes them, and anything that reads git reads it.
//
// This is the part of git that takes: an object is its kind, its length and
// its bytes, named by the SHA-1 of the three; a tree lists names and the
// objects they are; a commit names a tree and the commit before it. There
// is no index, no working tree and no network here, and nothing is ever
// rewritten: a version is added on top of the last one.
//
// The branch is main. See WriteBundle for how the objects are packed, and
// the gscore format's own writer for how a pack is also a PDF and a ZIP.
package gitstore

import (
	"bytes"
	"compress/zlib"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Branch is the one branch a score's history is kept on.
const Branch = "refs/heads/main"

// The kinds of object, numbered as a pack numbers them.
const (
	Commit byte = 1
	Tree   byte = 2
	Blob   byte = 3
)

var kindNames = map[byte]string{Commit: "commit", Tree: "tree", Blob: "blob", 4: "tag"}

// ID names an object: the SHA-1 of its kind, its length and its bytes.
type ID [20]byte

func (id ID) String() string { return hex.EncodeToString(id[:]) }

// IsZero says the ID names nothing, which is what the head of an empty
// history is.
func (id ID) IsZero() bool { return id == ID{} }

// ParseID reads an ID written as forty hexadecimal digits.
func ParseID(s string) (ID, error) {
	var id ID
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != len(id) {
		return id, fmt.Errorf("gitstore: %q is not an object name", s)
	}
	copy(id[:], b)
	return id, nil
}

// HashOf is the name git gives these bytes as an object of this kind.
func HashOf(kind byte, data []byte) ID {
	h := sha1.New()
	fmt.Fprintf(h, "%s %d\x00", kindNames[kind], len(data))
	h.Write(data)
	var id ID
	copy(id[:], h.Sum(nil))
	return id
}

// Object is one object of a history.
type Object struct {
	ID   ID
	Kind byte
	Data []byte
	// Packed is the object as a pack holds it, a zlib stream, where it was
	// read from one or has been written to one. Kept so that saving a
	// score with a long history does not compress every old version again.
	Packed []byte
}

// Repo is a history: its objects, and the commit the branch is at.
type Repo struct {
	objects map[ID]*Object
	// Head is the newest version, and zero where there is none yet.
	Head ID
}

// New is an empty history.
func New() *Repo { return &Repo{objects: map[ID]*Object{}} }

// Clone is a history to add to without touching this one. The objects are
// shared: one is never changed once it is in a history.
func (r *Repo) Clone() *Repo {
	out := &Repo{objects: make(map[ID]*Object, len(r.objects)), Head: r.Head}
	for id, o := range r.objects {
		out.objects[id] = o
	}
	return out
}

// Last is a history of the newest n versions of this one and none of the
// ones before: for a history that is a convenience and not a record, and
// would otherwise grow for as long as it was added to.
//
// A new history, written again from what the versions held. A version is
// named after the one before it, so the ones kept are not the same
// commits they were; what they hold, when they were made and what they
// were called are.
func (r *Repo) Last(n int) (*Repo, error) {
	log := r.Log()
	if len(log) > n {
		log = log[:max(n, 0)]
	}
	out := New()
	for i := len(log) - 1; i >= 0; i-- {
		files, err := r.Files(log[i].ID)
		if err != nil {
			return nil, err
		}
		out.Add(files, log[i].When, log[i].Message)
	}
	return out, nil
}

// Get returns an object by its name.
func (r *Repo) Get(id ID) (*Object, bool) {
	o, ok := r.objects[id]
	return o, ok
}

func (r *Repo) put(kind byte, data []byte) ID {
	id := HashOf(kind, data)
	if _, ok := r.objects[id]; !ok {
		r.objects[id] = &Object{ID: id, Kind: kind, Data: data}
	}
	return id
}

/*
 * Writing a version.
 */

// Add records files as a new version on top of the last one, and says which
// commit it is.
//
// The names are paths with forward slashes, as a ZIP names its entries, and
// a folder in one becomes a tree. A file that has not changed since the
// version before is the same object and is kept once.
func (r *Repo) Add(files map[string][]byte, when time.Time, message string) ID {
	root := r.writeTree(files)
	var b bytes.Buffer
	fmt.Fprintf(&b, "tree %s\n", root)
	if !r.Head.IsZero() {
		fmt.Fprintf(&b, "parent %s\n", r.Head)
	}
	// Nobody's name. A score is sent to other people, and its history goes
	// with it: who saved it, and from which machine, is not the file's to
	// tell them.
	_, offset := when.Zone()
	sign := '+'
	if offset < 0 {
		sign, offset = '-', -offset
	}
	who := fmt.Sprintf("gscore <gscore@localhost> %d %c%02d%02d",
		when.Unix(), sign, offset/3600, offset%3600/60)
	fmt.Fprintf(&b, "author %s\ncommitter %s\n\n%s\n", who, who, strings.TrimSpace(message))
	r.Head = r.put(Commit, b.Bytes())
	return r.Head
}

// Unchanged says these files are exactly what the newest version holds, so
// that saving them again would record a version that differs from the last
// in nothing.
func (r *Repo) Unchanged(files map[string][]byte) bool {
	c, ok := r.objects[r.Head]
	if !ok {
		return false
	}
	line, _, _ := bytes.Cut(c.Data, []byte("\n"))
	return string(line) == "tree "+r.writeTree(files).String()
}

// writeTree writes the tree of these files and the trees of the folders in
// them, and returns the top one.
func (r *Repo) writeTree(files map[string][]byte) ID {
	type entry struct {
		name string
		dir  bool
		id   ID
	}
	var entries []entry
	folders := map[string]map[string][]byte{}
	for path, data := range files {
		name, rest, nested := strings.Cut(path, "/")
		if !nested {
			entries = append(entries, entry{name: name, id: r.put(Blob, data)})
			continue
		}
		if folders[name] == nil {
			folders[name] = map[string][]byte{}
		}
		folders[name][rest] = data
	}
	for name, inside := range folders {
		entries = append(entries, entry{name: name, dir: true, id: r.writeTree(inside)})
	}
	// Git's own order: by name, a folder sorting as though its name ended
	// in a slash. A tree in any other order is a different object, and one
	// git fsck calls broken.
	key := func(e entry) string {
		if e.dir {
			return e.name + "/"
		}
		return e.name
	}
	sort.Slice(entries, func(i, j int) bool { return key(entries[i]) < key(entries[j]) })

	var b bytes.Buffer
	for _, e := range entries {
		mode := "100644"
		if e.dir {
			mode = "40000"
		}
		fmt.Fprintf(&b, "%s %s\x00", mode, e.name)
		b.Write(e.id[:])
	}
	return r.put(Tree, b.Bytes())
}

/*
 * Reading the versions back.
 */

// Version is one saved state of the score.
type Version struct {
	ID      ID
	When    time.Time
	Message string
}

// Log lists the versions, the newest first.
func (r *Repo) Log() []Version {
	var out []Version
	seen := map[ID]bool{}
	for id := r.Head; !id.IsZero() && !seen[id]; {
		seen[id] = true
		c, ok := r.objects[id]
		if !ok || c.Kind != Commit {
			break
		}
		head, message, _ := bytes.Cut(c.Data, []byte("\n\n"))
		v := Version{ID: id, Message: strings.TrimSpace(string(message))}
		var parent ID
		for _, line := range strings.Split(string(head), "\n") {
			word, rest, _ := strings.Cut(line, " ")
			switch word {
			case "parent":
				if parent.IsZero() {
					parent, _ = ParseID(rest)
				}
			case "author":
				// The name, then the time and the zone it was written in.
				f := strings.Fields(rest)
				if len(f) >= 2 {
					secs, _ := strconv.ParseInt(f[len(f)-2], 10, 64)
					v.When = time.Unix(secs, 0)
				}
			}
		}
		out = append(out, v)
		id = parent
	}
	return out
}

// Files returns what a version held, by path.
func (r *Repo) Files(version ID) (map[string][]byte, error) {
	c, ok := r.objects[version]
	if !ok || c.Kind != Commit {
		return nil, fmt.Errorf("gitstore: there is no version %s", version)
	}
	line, _, _ := bytes.Cut(c.Data, []byte("\n"))
	root, err := ParseID(strings.TrimPrefix(string(line), "tree "))
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	if err := r.readTree(root, "", out, 0); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *Repo) readTree(id ID, prefix string, out map[string][]byte, depth int) error {
	if depth > 64 {
		return errors.New("gitstore: the folders are nested too deep to be real")
	}
	return r.eachEntry(id, func(mode, name string, child ID) error {
		if mode == "40000" {
			return r.readTree(child, prefix+name+"/", out, depth+1)
		}
		b, ok := r.objects[child]
		if !ok || b.Kind != Blob {
			return fmt.Errorf("gitstore: %s is missing from the history", prefix+name)
		}
		out[prefix+name] = b.Data
		return nil
	})
}

// eachEntry walks the entries of one tree.
func (r *Repo) eachEntry(id ID, visit func(mode, name string, child ID) error) error {
	t, ok := r.objects[id]
	if !ok || t.Kind != Tree {
		return fmt.Errorf("gitstore: the tree %s is missing from the history", id)
	}
	for data := t.Data; len(data) > 0; {
		nul := bytes.IndexByte(data, 0)
		if nul < 0 || len(data) < nul+21 {
			return errors.New("gitstore: a tree is cut short")
		}
		mode, name, _ := strings.Cut(string(data[:nul]), " ")
		var child ID
		copy(child[:], data[nul+1:nul+21])
		data = data[nul+21:]
		if err := visit(mode, name, child); err != nil {
			return err
		}
	}
	return nil
}

// Objects lists every object the history is made of, each once: the commits
// from the newest back, each followed by the trees and files it introduced.
//
// Only what the branch reaches. A pack read from a .gscore also holds the
// objects that carry its PDF and its ZIP directory, which belong to that
// one writing of the file and not to the history: listing what is reached
// is what leaves them behind when the file is written again.
func (r *Repo) Objects() []*Object {
	var out []*Object
	seen := map[ID]bool{}
	var walk func(id ID)
	walk = func(id ID) {
		if seen[id] {
			return
		}
		o, ok := r.objects[id]
		if !ok {
			return
		}
		seen[id] = true
		out = append(out, o)
		if o.Kind == Tree {
			_ = r.eachEntry(id, func(_, _ string, child ID) error {
				walk(child)
				return nil
			})
		}
	}
	for _, v := range r.Log() {
		c := r.objects[v.ID]
		seen[v.ID] = true
		out = append(out, c)
		line, _, _ := bytes.Cut(c.Data, []byte("\n"))
		if root, err := ParseID(strings.TrimPrefix(string(line), "tree ")); err == nil {
			walk(root)
		}
	}
	return out
}

/*
 * The pack.
 */

// BundleHeader is how a git bundle of this history begins: the format, the
// branch and where it is, and a blank line. The pack follows it.
func (r *Repo) BundleHeader() []byte {
	return []byte(fmt.Sprintf("# v2 git bundle\n%s %s\n%s HEAD\n\n", r.Head, Branch, r.Head))
}

// IsBundle says whether data begins as a git bundle does.
func IsBundle(data []byte) bool {
	return bytes.HasPrefix(data, []byte("# v2 git bundle\n"))
}

// ObjectHeader is what stands in front of an object in a pack: its kind and
// how long it is once inflated, in as many bytes as the length needs.
func ObjectHeader(kind byte, size int) []byte {
	first := kind<<4 | byte(size&15)
	size >>= 4
	var out []byte
	for size > 0 {
		out = append(out, first|0x80)
		first = byte(size & 0x7f)
		size >>= 7
	}
	return append(out, first)
}

// PackHeader begins a pack of count objects.
func PackHeader(count int) []byte {
	out := []byte("PACK\x00\x00\x00\x02\x00\x00\x00\x00")
	binary.BigEndian.PutUint32(out[8:], uint32(count))
	return out
}

// Pack is the object as a pack holds it: deflated, in a zlib stream.
func (o *Object) Pack() []byte {
	if o.Packed == nil {
		var b bytes.Buffer
		zw, _ := zlib.NewWriterLevel(&b, zlib.BestCompression)
		zw.Write(o.Data)
		zw.Close()
		o.Packed = b.Bytes()
	}
	return o.Packed
}

// WriteBundle writes the history as a git bundle and nothing else: what
// git bundle create would have written of it.
func (r *Repo) WriteBundle(w io.Writer) error {
	if r.Head.IsZero() {
		return errors.New("gitstore: there is no version to write")
	}
	objects := r.Objects()
	var b bytes.Buffer
	b.Write(r.BundleHeader())
	start := b.Len()
	b.Write(PackHeader(len(objects)))
	for _, o := range objects {
		b.Write(ObjectHeader(o.Kind, len(o.Data)))
		b.Write(o.Pack())
	}
	sum := sha1.Sum(b.Bytes()[start:])
	b.Write(sum[:])
	_, err := w.Write(b.Bytes())
	return err
}

// ReadBundle reads a history from a git bundle.
//
// The whole of data is the bundle: a pack runs to the end of its file, which
// is what makes a .gscore that is one a .gscore git will clone.
//
// Objects written as differences from other objects are not read. gscore
// never writes one, and a pack that has them was made by something else.
func ReadBundle(data []byte) (*Repo, error) {
	if !IsBundle(data) {
		return nil, errors.New("gitstore: not a git bundle")
	}
	r := New()
	rest := data[len("# v2 git bundle\n"):]
	for {
		line, after, ok := bytes.Cut(rest, []byte("\n"))
		if !ok {
			return nil, errors.New("gitstore: the bundle has no pack")
		}
		rest = after
		if len(line) == 0 {
			break
		}
		if line[0] == '-' {
			return nil, errors.New("gitstore: the bundle needs commits it does not hold")
		}
		name, ref, _ := strings.Cut(string(line), " ")
		if ref == Branch || r.Head.IsZero() {
			id, err := ParseID(name)
			if err != nil {
				return nil, err
			}
			r.Head = id
		}
	}

	if len(rest) < 12+20 || string(rest[:4]) != "PACK" {
		return nil, errors.New("gitstore: the bundle has no pack")
	}
	if v := binary.BigEndian.Uint32(rest[4:]); v != 2 {
		return nil, fmt.Errorf("gitstore: pack version %d is not read", v)
	}
	count := int(binary.BigEndian.Uint32(rest[8:]))
	at := 12
	for i := 0; i < count; i++ {
		if at >= len(rest) {
			return nil, errors.New("gitstore: the pack is cut short")
		}
		c := rest[at]
		at++
		kind := c >> 4 & 7
		size, shift := int(c&15), 4
		for c&0x80 != 0 {
			if at >= len(rest) {
				return nil, errors.New("gitstore: the pack is cut short")
			}
			c = rest[at]
			at++
			size |= int(c&0x7f) << shift
			shift += 7
		}
		if kind < Commit || kind > 4 {
			return nil, errors.New("gitstore: the pack holds objects written as differences, which are not read")
		}
		// A reader of bytes one at a time, so that the inflater takes
		// exactly the stream and where it stopped is where the next
		// object begins.
		br := bytes.NewReader(rest[at:])
		zr, err := zlib.NewReader(br)
		if err != nil {
			return nil, fmt.Errorf("gitstore: object %d: %w", i+1, err)
		}
		body, err := io.ReadAll(zr)
		if err != nil {
			return nil, fmt.Errorf("gitstore: object %d: %w", i+1, err)
		}
		if len(body) != size {
			return nil, fmt.Errorf("gitstore: object %d is %d bytes and says %d", i+1, len(body), size)
		}
		used := len(rest[at:]) - br.Len()
		id := HashOf(kind, body)
		if _, ok := r.objects[id]; !ok {
			r.objects[id] = &Object{ID: id, Kind: kind, Data: body, Packed: rest[at : at+used]}
		}
		at += used
	}
	if _, ok := r.objects[r.Head]; !ok {
		return nil, errors.New("gitstore: the bundle does not hold the version it says is newest")
	}
	return r, nil
}
