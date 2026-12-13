/*
 * clefchange_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A change of clef in the music is picked up by a click, taken away by
 * Backspace, changed by Enter or a double click.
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

test("a click on a clef change picks it up, ahead of the barline beside it", () => {
  const at = src.indexOf("const clefHere = headerAt(x, y);");
  const bar = src.indexOf("const bar = barlineAt(x, y);");
  assert.ok(at > 0 && at < bar, "the clef is not tried before the barline");
  assert.match(src.slice(at, bar), /pickChange\(clefHere\)/);
});

test("picking it up says where the dialog should write", () => {
  const said = [];
  const state = { multi: [], selection: null };
  const body = grab("selectClefChange") + "\nreturn selectClefChange;";
  const pick = new Function("state", "markSelection", "status", "barNumberOf", body)(
    state, () => {}, (s) => said.push(s), (m) => m + 1);
  pick({ part: 1, measure: 29, change: true });
  assert.deepEqual(
    { part: state.selection.part, measure: state.selection.measure, at: state.selection.at },
    { part: 1, measure: 29, at: 0 });
  pick({ part: 1, measure: 29, change: true, at: 2, voice: 1 });
  assert.equal(state.selection.at, 3);
  assert.equal(state.selection.voice, 1);
  assert.match(said[0], /bar 30/);
});

test("Backspace takes away that one change", () => {
  const del = src.slice(src.indexOf("const clefChange = state.selection?.clefChange;"));
  assert.match(del.slice(0, 900), /clef: "none"/);
  assert.match(del.slice(0, 900), /p\.set\("head", "1"\)/);
});

test("Enter changes it", () => {
  assert.match(src, /state\.selection\?\.clefChange \|\| state\.selection\?\.signChange\s*\?\s*openChange\(\)/);
});

// A change of key or meter in the music is picked up the same way.
async function opened(change) {
  const calls = [];
  const state = { multi: [], selection: null };
  const body = [grab("selectClefChange"), grab("selectSignatureChange"), grab("pickChange"),
    grab("openChange")].join("\n") + "\nreturn [pickChange, openChange];";
  const [pick, open] = new Function("state", "markSelection", "status", "barNumberOf",
    "setClefDialog", "openKeyPicker", "setTimeDialog", body)(
    state, () => {}, () => {}, (m) => m + 1,
    async (...a) => calls.push(["clef", ...a]), async (...a) => calls.push(["key", ...a]),
    async (...a) => calls.push(["time", ...a]));
  pick(change);
  await open();
  return { calls, sel: state.selection };
}

test("a key change opens the key window at its bar", async () => {
  const { calls, sel } = await opened({ part: 0, measure: 29, kind: "key", change: true });
  assert.deepEqual(calls, [["key", 0, 29]]);
  assert.equal(sel.signChange.kind, "key");
});

test("a meter change opens the meter window at its bar", async () => {
  const { calls } = await opened({ part: 1, measure: 29, kind: "time", change: true });
  assert.deepEqual(calls, [["time", 29]]);
});

test("Backspace on a key change asks for it to be taken away", () => {
  const del = src.slice(src.indexOf("const signChange = state.selection?.signChange;"));
  assert.match(del.slice(0, 900), /\/api\/setkey\?/);
  assert.match(del.slice(0, 900), /p\.set\(key \? "remove" : "time", key \? "1" : "none"\)/);
});
