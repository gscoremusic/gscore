/*
 * sysfont.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Package sysfont is the fonts installed on this machine.
//
// Words on a score can be set in any of them. A font chosen here is copied
// into the score that uses it, so that the score looks the same on a
// machine that has not got it; this package is only how one is found and
// read in the first place.
//
// Nothing asks the system. Each of the three kinds of machine keeps its
// fonts as files in a few known folders, and a font file says what it is.
package sysfont

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/stricaud/gscore/internal/sfnt"
)

// Face is one installed font: a file, and which font in it.
type Face struct {
	sfnt.Face
	Path string
}

// Family is the faces installed under one name.
type Family struct {
	Name  string
	Faces []Face
}

var (
	once     sync.Once
	families []Family
	byName   map[string]*Family
)

// folders is where this kind of machine keeps its fonts.
func folders() []string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/System/Library/Fonts", "/Library/Fonts",
			filepath.Join(home, "Library", "Fonts"),
		}
	case "windows":
		out := []string{filepath.Join(os.Getenv("WINDIR"), "Fonts")}
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			out = append(out, filepath.Join(local, "Microsoft", "Windows", "Fonts"))
		}
		return out
	}
	return []string{
		"/usr/share/fonts", "/usr/local/share/fonts",
		filepath.Join(home, ".fonts"), filepath.Join(home, ".local", "share", "fonts"),
	}
}

// dirs is where the fonts are looked for. It is folders, and a variable
// so that a test can look in a folder of its own instead of at whatever
// the machine it runs on happens to have installed.
var dirs = folders

func scan() {
	byName = map[string]*Family{}
	seen := map[string]bool{}
	for _, dir := range dirs() {
		if dir == "" {
			continue
		}
		filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			switch strings.ToLower(filepath.Ext(path)) {
			case ".ttf", ".otf", ".ttc", ".otc":
			default:
				return nil
			}
			f, err := os.Open(path)
			if err != nil {
				return nil
			}
			faces, err := sfnt.Faces(f)
			f.Close()
			if err != nil {
				return nil
			}
			for _, face := range faces {
				// A name that begins with a full stop is one the system
				// keeps for itself and shows in no font menu.
				if strings.HasPrefix(face.Family, ".") {
					continue
				}
				key := strings.ToLower(face.Family) + "\x00" + strings.ToLower(face.Style)
				if seen[key] {
					continue
				}
				seen[key] = true
				fam := byName[strings.ToLower(face.Family)]
				if fam == nil {
					fam = &Family{Name: face.Family}
					byName[strings.ToLower(face.Family)] = fam
				}
				fam.Faces = append(fam.Faces, Face{Face: face, Path: path})
			}
			return nil
		})
	}
	families = make([]Family, 0, len(byName))
	for _, f := range byName {
		families = append(families, *f)
	}
	sort.Slice(families, func(a, b int) bool {
		return strings.ToLower(families[a].Name) < strings.ToLower(families[b].Name)
	})
}

// Families lists what is installed, by name. The machine is looked over
// once, the first time anything asks.
func Families() []Family {
	once.Do(scan)
	return families
}

// Names is the names alone, in order, of the families there are to choose.
func Names() []string {
	fs := Families()
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		// A family whose upright face may not be copied into a document is
		// not one a score can be written in, so it is not offered.
		if face, ok := Find(f.Name, false, false); ok && face.Restricted {
			continue
		}
		out = append(out, f.Name)
	}
	return out
}

// Find is the face of a family nearest to what is asked for: its bold,
// its italic, both or neither.
//
// A family is rarely four faces. Some have one; some have nine weights and
// no italic. So the answer is the nearest there is, and says whether it is
// the bold and the italic that were wanted — a run asked for in bold in a
// family with no bold is set in what the family has, and the caller knows.
func Find(family string, bold, italic bool) (Face, bool) {
	once.Do(scan)
	fam := byName[strings.ToLower(strings.TrimSpace(family))]
	if fam == nil || len(fam.Faces) == 0 {
		return Face{}, false
	}
	want := 400
	if bold {
		want = 700
	}
	best, score := fam.Faces[0], 1<<30
	for _, f := range fam.Faces {
		d := f.Weight - want
		if d < 0 {
			d = -d
		}
		if f.Italic != italic {
			d += 10000
		}
		if d < score {
			best, score = f, d
		}
	}
	return best, true
}

// MaxSize is the largest font that will be copied into a score. A face of
// a Western alphabet is a few hundred kilobytes; this is room for the big
// ones and a stop before a score carries forty megabytes of ideographs for
// the sake of one word.
const MaxSize = 12 << 20

// ErrRestricted says a font's licence forbids copying it into a document,
// which the font itself records.
var ErrRestricted = errors.New("the font's licence does not allow it to be carried inside a document")

// Load reads a face as a font file of its own.
func Load(f Face) ([]byte, error) {
	if f.Restricted {
		return nil, ErrRestricted
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return nil, err
	}
	one, err := sfnt.Extract(data, f.Offset)
	if err != nil {
		return nil, err
	}
	if len(one) > MaxSize {
		return nil, errors.New("the font is too large to carry inside a score")
	}
	// A copy, so that the whole collection is not kept alive by one face.
	return append([]byte(nil), one...), nil
}
