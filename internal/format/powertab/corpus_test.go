/*
 * corpus_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Every .ptb in a folder, read and imported:
 *
 *	PTB_CORPUS=<dir> go test ./internal/format/powertab -run Corpus -v
 *
 * It says how many files were read to their last byte, how many bars came
 * out holding exactly what their meter asks, and what was not read, most
 * often first. A panic on any file fails it.
 */

package powertab

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestCorpus(t *testing.T) {
	dir := os.Getenv("PTB_CORPUS")
	if dir == "" {
		t.Skip("PTB_CORPUS is not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.ptb"))
	refused := map[string]int{}
	said := map[string]int{}
	exact, bars, full := 0, 0, 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if d, err := parse(b); err == nil && d.trailing == 12 {
			exact++
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: %v", filepath.Base(f), r)
				}
			}()
			s, err := Import(bytes.NewReader(b))
			if s == nil {
				refused[err.Error()]++
				return
			}
			var p *Partial
			if errors.As(err, &p) {
				for _, n := range p.Notes {
					said[n]++
				}
			}
			for _, pt := range s.Parts {
				for mi, m := range pt.Measures {
					bars++
					if m.Voices[0].Duration().Cmp(pt.TimeAt(mi).BarDuration()) == 0 {
						full++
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
		if i == 25 {
			break
		}
		t.Logf("said %5d: %s", said[k], k)
	}
	t.Logf("%d files; %d read to their last byte; %d of %d bars full", len(files), exact, full, bars)
}
