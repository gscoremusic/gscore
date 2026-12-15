/*
 * slashes_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Slash notation from the Bar menu: a slash on every beat of the bars, and
 * the notes picked up turned into slashes keeping their rhythm, and back.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const html = readFileSync(new URL("./index.html", import.meta.url), "utf8");
const i18n = readFileSync(new URL("./i18n.js", import.meta.url), "utf8");

const grab = (name) => {
  const m = src.match(new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("the editor has no " + name);
  return m[0];
};

test("both are in the Bar menu, in French too", () => {
  const bar = html.slice(html.indexOf('data-menu="bar"'), html.indexOf('data-menu="score"'));
  for (const [action, label] of [["slash-fill", "Fill with slashes"],
                                 ["slash-rhythm", "Rhythmic slashes"]]) {
    assert.ok(bar.includes(`data-action="${action}"><span>${label}</span>`), `${label} is not in the Bar menu`);
    assert.ok(i18n.includes(`"${label}":`), `${label} has no French`);
  }
  assert.ok(src.includes('case "slash-fill": await fillWithSlashes(); break;'));
  assert.ok(src.includes('case "slash-rhythm": await toggleRhythmicSlashes(); break;'));
});

test("filling writes the voice the cursor is on, run by run", () => {
  const fill = grab("fillWithSlashes");
  assert.ok(fill.includes('fetch("/api/slashfill?"'));
  assert.ok(fill.includes("state.selection.voice || 0"));
  assert.ok(grab("slashBars").includes("barRuns(sel)"));
});

test("rhythmic slashes go on and come off with one command, a bar at a time too", () => {
  const toggle = grab("toggleRhythmicSlashes");
  assert.ok(toggle.includes('shape: "slash", toggle: "1"'));
  assert.ok(toggle.includes("markBarNotes("), "a bar picked up is not every note in it");
  assert.ok(grab("markBarNotes").includes("selectedBars(sel)"));
});

test("a notehead from the Notehead menu goes on every note of the bars picked up", () => {
  for (const name of ["setNotehead", "bracketNotehead"]) {
    const fn = grab(name);
    assert.ok(fn.includes("state.selection?.bar") && fn.includes('markBarNotes("notehead"'),
      `${name} changes one note of a bar picked up`);
  }
  // Every note, in every voice, in one request.
  const each = grab("markBarNotes");
  assert.ok(each.includes("e.voice || 0"));
  assert.ok(each.includes('sel: targets.join(",")'));
});
