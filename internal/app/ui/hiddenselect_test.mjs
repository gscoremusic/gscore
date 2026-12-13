/*
 * hiddenselect_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * "I cannot select the invisible rests." They were selected, and stayed
 * grey: the grey is written on the glyph, and outranked the selection.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";

const css = readFileSync(new URL("./style.css", import.meta.url), "utf8");

test("the selection colour outranks the grey of something hidden", () => {
  assert.match(css, /#canvas \.selected\s*\{\s*fill:\s*var\(--accent\)\s*!important;\s*\}/);
});

test("a template the search leaves out is not on the screen", () => {
  assert.match(css, /dialog \.templates-card\[hidden\]\s*\{\s*display:\s*none;\s*\}/);
});
