/*
 * clickvoice_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * "If I click after the first 8th rest I expect the cursor to go there, not
 * to stay at the end of the bar." A click's place in a bar is counted in
 * the line of music the caret goes into.
 */

import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const grab = (name) => {
  const m = src.match(new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("app.js has no " + name);
  return m[0];
};
const insertIndex = new Function(grab("insertIndex") + "\nreturn insertIndex;")();

// The bar in the screenshot: the first line a rest, two chords, a note and
// two chords; the second a half note and three eighth rests.
const hit = {
  elements: [
    { index: 0, voice: 0, x: 2 }, { index: 0, voice: 1, x: 2 },
    { index: 1, voice: 0, x: 4 }, { index: 2, voice: 0, x: 6 },
    { index: 3, voice: 0, x: 8 }, { index: 1, voice: 1, x: 8 },
    { index: 4, voice: 0, x: 12 }, { index: 2, voice: 1, x: 12 },
    { index: 5, voice: 0, x: 16 }, { index: 3, voice: 1, x: 16 },
  ],
};

test("a click after the first eighth rest is a place inside the bar", () => {
  assert.equal(insertIndex(hit, 10, 0), 4, "the first line: before its fifth thing");
  assert.equal(insertIndex(hit, 10, 1), 2, "the second line: after its first rest");
});

test("a click past everything is the end of that line", () => {
  assert.equal(insertIndex(hit, 20, 0), 6);
  assert.equal(insertIndex(hit, 20, 1), 4);
});

test("the click puts the caret in the line the pen is on", () => {
  assert.match(src, /const idx = insertIndex\(hit, x, voice\);/);
  assert.match(src, /part: hit\.part, measure: hit\.measure, voice,/);
});
