/*
 * copyrepeat_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * "I cannot copy/paste the double-repeat sign nor select it." A bar drawn
 * as a repeat sign has no notes on the page: a click on it is a click on
 * the bar, and a copy of it names the bar.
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

// What Copy sends, for a selection over bars where bar 3 is a sign.
async function copied(selection) {
  const sent = [];
  const state = {
    selection, multi: [],
    hits: [
      { part: 0, measure: 1, elements: [{ index: 0, ref: 4 }] },
      { part: 0, measure: 2, repeat: 2, elements: [] },
    ],
  };
  const said = [];
  const fetch = async (url) => {
    sent.push(url);
    return { ok: true, json: async () => ({ copied: 0, repeats: 1 }) };
  };
  const body = ["selOf", "orderedSelection", "selectedElement", "selectedBars",
    "selectionTargets", "measureTargets", "wholeBars", "isRepeatBar", "copiedWhat",
    "copySelection"].map(grab).join("\n") + "\nreturn copySelection;";
  await new Function("state", "fetch", "status", body)(state, fetch, (s) => said.push(s))();
  return { sent, said };
}

test("a bar that is a sign is copied by name", async () => {
  const { sent, said } = await copied({ part: 0, measure: 2, at: 0, ref: null, bar: true, barTo: 2 });
  assert.equal(sent.length, 1, `nothing was sent: ${said}`);
  assert.match(decodeURIComponent(sent[0]), /bars=0:2/);
  assert.equal(said[0], "Copied 1 repeat sign");
});

test("the cursor standing on a sign copies the sign", async () => {
  const { sent } = await copied({ part: 0, measure: 2, at: 0, ref: null });
  assert.match(decodeURIComponent(sent[0] || ""), /bars=0:2/);
});

test("a note picked up is copied on its own", async () => {
  const { sent } = await copied({ part: 0, measure: 1, at: 1, ref: 4 });
  assert.doesNotMatch(sent[0], /bars=/);
});

test("a click on a sign picks the bar up", () => {
  const click = src.slice(src.indexOf("if (hit.repeat) {"), src.indexOf("const step = stepAt(hit, y);"));
  assert.match(click, /selectMeasure\(hit\.part, hit\.measure\)/);
});
