/*
 * copyright_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pdf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
)

// A score's copyright is printed at the foot of its first page.
func TestTheCopyrightIsPrinted(t *testing.T) {
	s := model.NewScore()
	s.Identity.Copyright = "© Somebody 2022"
	o, eo := Fit(s, DefaultOptions(), engrave.DefaultOptions())
	if o.Copyright != s.Identity.Copyright {
		t.Fatalf("the options carry %q", o.Copyright)
	}
	var buf bytes.Buffer
	if err := Render(&buf, engrave.Engrave(s, eo), o); err != nil {
		t.Fatal(err)
	}
	pages := pageText(t, buf.Bytes())
	if len(pages) == 0 || !strings.Contains(pages[0], "Somebody 2022") {
		t.Errorf("the copyright is not on the first page: %q", pages)
	}
}
