/*
 * tovoice_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A voice button with notes picked up moves them; with none, or with only
 * the note just written, it chooses the line the next note goes on.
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

async function press(held) {
  const calls = [];
  const body = grab("chooseVoice") + "\nreturn chooseVoice;";
  const choose = new Function("heldForMoving", "moveToVoice", "setVoice", body)(
    () => held, async (n) => calls.push(["move", n]), (n) => calls.push(["pen", n]));
  await choose(0);
  return calls;
}

test("with notes picked up, the button moves them", async () => {
  assert.deepEqual(await press(true), [["move", 0]]);
});

test("with nothing picked up, it chooses the line to write on", async () => {
  assert.deepEqual(await press(false), [["pen", 0]]);
});

test("the palette and the keys both go through it", () => {
  assert.match(src, /if \(item\.voice !== undefined\) \{\s*await chooseVoice\(item\.voice\)/);
  for (const n of [0, 1, 2, 3]) {
    assert.match(src, new RegExp(`run: \\(\\) => void chooseVoice\\(${n}\\)`));
  }
});
