/*
 * textplace_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Words go where the cursor is.
 *
 * T wrote words beside a note that was picked up, and said "Click a note
 * first" otherwise. A new score is one empty bar with the cursor in it and
 * no note to click, which is where somebody writes the first words of a
 * piece: "Intro", a tempo, a note to themselves. The bar's rest holds words
 * as well as a note does, and the server had always been willing.
 */

import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const js = appSource();

function source(name) {
  const at = js.indexOf(`function ${name}(`);
  assert.ok(at >= 0, `the editor has no function ${name}`);
  let depth = 0;
  for (let i = js.indexOf("{", at); i < js.length; i++) {
    if (js[i] === "{") depth++;
    if (js[i] === "}" && --depth === 0) return js.slice(at, i + 1);
  }
  return "";
}

// place runs textPlace against a cursor, picked up or not.
function place(selection, picked) {
  const run = new Function("state", "hasSelection", `${source("textPlace")}\nreturn textPlace();`);
  return run({ selection }, () => picked);
}

test("with nothing picked up, the words go where the cursor is", () => {
  // Before the first thing in the bar: on the first. That is the rest of
  // an empty bar, and the first note of one that has notes.
  assert.equal(place({ part: 0, measure: 3, at: 0, ref: null, voice: 0 }, false).at, 1);
  // After the second: on the second, which is the one just written.
  assert.equal(place({ part: 0, measure: 3, at: 2, ref: null, voice: 1 }, false).at, 2);
  assert.equal(place({ part: 1, measure: 3, at: 2, ref: null, voice: 1 }, false).voice, 1);
});

test("what is picked up is still where they go", () => {
  const sel = { part: 0, measure: 0, at: 4, ref: 9, voice: 0 };
  assert.equal(place(sel, true), sel);
});

test("no cursor at all is nowhere to write", () => {
  assert.equal(place(null, false), null);
});

test("T does not ask for a note any more", () => {
  const dlg = source("textDialog");
  assert.ok(/textPlace\(\)/.test(dlg), "the Text window does not ask where the cursor is");
  assert.ok(!js.includes("the words go beside it"),
    "the Text window still refuses when no note is picked up");
});
