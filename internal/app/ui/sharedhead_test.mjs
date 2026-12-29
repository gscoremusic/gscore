/*
 * sharedhead_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * "When I click on the note head it only shows the first voice." Two
 * voices on the same note are written as one notehead, and a click on it
 * has to be able to reach either of them: the pen's own line first, and
 * the other by clicking again.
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

function load(state) {
  return new Function("state",
    grab("elementAt") + grab("awayFromElement") + grab("sharingHead") +
    grab("underClick") + "; return { elementAt, sharingHead, underClick };")(state);
}

// An A flat written by both voices at once, and the next note of each.
const lower = { index: 6, voice: 0, kind: "note", x: 20, y: 3, width: 1.2, steps: [12] };
const upper = { index: 2, voice: 1, kind: "note", x: 20, y: 3, width: 1.2, steps: [12] };
const after = { index: 7, voice: 0, kind: "note", x: 23, y: 3.5, width: 1.2, steps: [11] };
const hit = { part: 0, measure: 9, elements: [lower, upper, after] };

test("the notehead is the note of the line the pen is on", () => {
  assert.equal(load({ voice: 0 }).elementAt(hit, 20.5, 3), lower);
  assert.equal(load({ voice: 1 }).elementAt(hit, 20.5, 3), upper);
});

test("a note with a notehead to itself is nobody else's", () => {
  assert.equal(load({ voice: 1 }).elementAt(hit, 23.5, 3.5), after);
  assert.equal(load({ voice: 1 }).sharingHead(hit, after), null);
});

test("clicking the notehead again picks up the other voice's note", () => {
  const state = { voice: 0, multi: [], selection: null };
  const ui = load(state);
  assert.equal(ui.underClick(hit, lower), lower, "nothing picked up yet");

  state.selection = { part: 0, measure: 9, voice: 0, at: 7, replace: true };
  assert.equal(ui.underClick(hit, lower), upper, "the first voice's is held");

  state.voice = 1; // the pen follows what is picked up
  state.selection = { part: 0, measure: 9, voice: 1, at: 3, replace: true };
  assert.equal(ui.underClick(hit, ui.elementAt(hit, 20.5, 3)), lower,
    "and a third click is the first voice's again");
});

test("a caret beside the notehead is not the note picked up", () => {
  const state = { voice: 0, multi: [],
    selection: { part: 0, measure: 9, voice: 0, at: 7 } };
  assert.equal(load(state).underClick(hit, lower), lower);
});

test("the click that picks a note up asks which of the two it means", () => {
  assert.match(src, /select\(hit, underClick\(hit, el\), step\);/);
});
