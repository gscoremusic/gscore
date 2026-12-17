/*
 * drumentry_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * On a drum staff: Shift with a pad's letter adds that drum to the beat,
 * Ctrl/⌘+Space adds the lit pad's, and + and − step a drum through the
 * others on its line.
 */

import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const grab = (name) => {
  const m = src.match(new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("the editor has no " + name);
  return m[0];
};

test("Shift with a pad's letter adds that drum to the beat", () => {
  assert.match(src, /e\.shiftKey && !e\.altKey && !e\.ctrlKey && !e\.metaKey && state\.selection &&\s+isDrumStaff\(state\.selection\.part\) && e\.key\.length === 1 &&\s+drumPadForKey\(e\.key\.toLowerCase\(\)\)/);
  assert.ok(src.includes("void addDrumForKey(e.key.toLowerCase());"));
  const add = grab("addDrumToBeat");
  assert.ok(add.includes("elementBeforeCaret()"));
  assert.ok(add.includes("await addPitch(one.hit, one.el, pad ? pad.step : 0, key);"));
});

test("adding a notehead on a drum staff adds the lit pad's drum", () => {
  assert.ok(grab("chordAtCursor").includes("await addDrumToBeat(state.tool.drum);"));
  const add = grab("addPitch");
  assert.ok(add.includes('p.set("drum", String(drum));'), "the drum is not sent");
});

test("+ and − change the drum on a drum staff, and the accidental elsewhere", () => {
  assert.ok(src.includes("run: () => (onDrumStaff() ? cycleDrum(1) : cycleAccidental(1)) },"));
  assert.ok(src.includes("run: () => (onDrumStaff() ? cycleDrum(-1) : cycleAccidental(-1)) },"));
  assert.ok(grab("cycleDrum").includes('mark("drumcycle"'));
});
