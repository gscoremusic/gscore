/*
 * corpus_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Every .mei under a folder, read:
 *
 *	MEI_CORPUS=<dir> go test ./internal/format/mei -run Corpus -v
 *
 * The MEI community's sample encodings (github.com/music-encoding/
 * sample-encodings) are the corpus this was checked against. It says how
 * many files were read, how many bars hold what their meter asks, and what
 * was not read, most often first. A panic on any file fails it.
 */

package mei

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestCorpus(t *testing.T) {
	dir := os.Getenv("MEI_CORPUS")
	if dir == "" {
		t.Skip("MEI_CORPUS is not set")
	}
	var files []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".mei") {
			files = append(files, p)
		}
		return nil
	})
	refused := map[string]int{}
	said := map[string]int{}
	read, bars, full := 0, 0, 0
	for _, f := range files {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: %v", f, r)
				}
			}()
			r, _ := os.Open(f)
			defer r.Close()
			scores, err := ImportAll(r)
			if len(scores) == 0 {
				msg := err.Error()
				if len(msg) > 70 {
					msg = msg[:70]
				}
				refused[msg]++
				return
			}
			read++
			var p *Partial
			if errors.As(err, &p) {
				for _, n := range p.Notes {
					// Counted by what, not by how many times.
					if i := strings.Index(n, " was not read"); i >= 0 {
						n = strings.TrimPrefix(n[:i], "one ")
					}
					said[n]++
				}
			}
			for _, s := range scores {
				for _, pt := range s.Parts {
					for mi, m := range pt.Measures {
						bars++
						if m.Voices[0].Duration().Cmp(pt.TimeAt(mi).BarDuration()) == 0 {
							full++
						}
					}
				}
			}
		}()
	}
	for k, n := range refused {
		t.Logf("refused %4d: %s", n, k)
	}
	var keys []string
	for k := range said {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return said[keys[i]] > said[keys[j]] })
	for i, k := range keys {
		if i == 30 {
			break
		}
		t.Logf("said in %4d files: %s", said[k], k)
	}
	t.Logf("%d files; %d read; %d of %d bars full", len(files), read, full, bars)
}
