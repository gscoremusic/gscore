/*
 * richformat_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A face, a colour and a size for words, chosen any way round.
 *
 * A text written in red was printed in black. The window that writes words
 * only coloured the ones that were picked out; a colour chosen before
 * typing, or after it with nothing picked out, was refused — in the status
 * line, which is behind that window. The swatch showed red and the words
 * stayed black.
 *
 * The behaviour itself is in the browser and was checked there. What is
 * held here is the part that can be read without one: that the refusal is
 * gone, that a face is something the bar offers and the runs carry, and
 * that the pieces which decide what a run is are right.
 */

import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const js = appSource();

// lift takes one function out of the editor's source and makes it callable.
function lift(name, ...needs) {
  const at = js.indexOf(`function ${name}(`);
  assert.ok(at >= 0, `the editor has no function ${name}`);
  let depth = 0, end = at;
  for (let i = js.indexOf("{", at); i < js.length; i++) {
    if (js[i] === "{") depth++;
    if (js[i] === "}" && --depth === 0) { end = i + 1; break; }
  }
  const deps = needs.map((n) => lift.source(n)).join("\n");
  return new Function(`${deps}\n${js.slice(at, end)}\nreturn ${name};`)();
}
lift.source = (name) => {
  const at = js.indexOf(`function ${name}(`);
  let depth = 0, end = at;
  for (let i = js.indexOf("{", at); i < js.length; i++) {
    if (js[i] === "{") depth++;
    if (js[i] === "}" && --depth === 0) { end = i + 1; break; }
  }
  return js.slice(at, end);
};

test("a colour chosen with nothing picked out is not refused", () => {
  const body = lift.source("richApply");
  assert.ok(!js.includes("Pick out the words to change first"),
    "the editor still refuses a choice made with nothing picked out");
  assert.ok(/selectNodeContents\(box\)/.test(body),
    "with nothing picked out, richApply does not take all the words in the box");
  assert.ok(/richPicked/.test(body),
    "richApply does not fall back on what was picked out before a list or a swatch took the keyboard");
});

test("the bar offers a face as well as a size and a colour", () => {
  const bar = lift.source("richFields");
  for (const what of ["bold", "italic", "font", "size", "colour", "plain"]) {
    assert.ok(bar.includes(`data-rich="${what}"`), `the bar has no control for ${what}`);
  }
  for (const face of ["serif", "sans", "mono"]) {
    assert.ok(bar.includes(`value="${face}"`), `the font list does not offer ${face}`);
  }
});

test("a run in a face of its own is formatted, and plain words are not", () => {
  const formatted = lift("richFormatted");
  assert.equal(formatted({ text: "x" }), false);
  assert.equal(formatted({ text: "x", size: 1 }), false);
  assert.equal(formatted({ text: "x", font: "sans" }), true);
  assert.equal(formatted({ text: "x", colour: "#ff0000" }), true);
  assert.equal(formatted({ text: "x", size: 1.4 }), true);
  assert.equal(formatted({ text: "x", bold: true }), true);
});

test("the face of a piece of text is read from what it looks like", () => {
  const family = lift("richFamily");
  const box = `"Times New Roman", Times, "Liberation Serif", serif`;
  assert.equal(family(box, box), "", "the box's own face is no family at all");
  assert.equal(family(`Helvetica, Arial, "Liberation Sans", sans-serif`, box), "sans");
  assert.equal(family(`"Courier New", Courier, "Liberation Mono", monospace`, box), "mono");
  // Pasted from somewhere else: the nearest of the three.
  assert.equal(family(`-apple-system, BlinkMacSystemFont, sans-serif`, box), "sans");
  assert.equal(family(`Menlo, Consolas, monospace`, box), "mono");
  assert.equal(family(`Georgia, serif`, box), "");
});

test("the space that holds an empty span open is never part of the words", () => {
  const bare = lift("richBare");
  assert.equal(bare("\u200brouge"), "rouge");
  assert.equal(bare("\u200b"), "");
  assert.equal(bare("un deux"), "un deux");
  assert.ok(/richBare\(text\)/.test(lift.source("richRuns")),
    "richRuns does not leave that space out of what it reads");
});

test("the faces the window shows are the ones the page is drawn in", () => {
  const m = /const richFaces = \{([\s\S]*?)\};/.exec(js);
  assert.ok(m, "the editor does not say which faces a run can be set in");
  for (const face of ["Times", "Helvetica", "Courier"]) {
    assert.ok(m[1].includes(face), `${face} is not among them`);
  }
});
