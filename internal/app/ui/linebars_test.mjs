/*
 * linebars_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * "I selected bars, I do Insert > Line > 8va and nothing happens." A line
 * over bars picked up goes over their notes, a staff at a time.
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
const spannersLine = src.match(/^const SPANNERS = .*$/m)[0];

// Two bars of a piano, the right hand in two voices in the first.
const hits = [
  { part: 0, measure: 15, elements: [
    { index: 0, voice: 0 }, { index: 1, voice: 0 }, { index: 0, voice: 1 }] },
  { part: 0, measure: 16, elements: [{ index: 0, voice: 0 }] },
  { part: 1, measure: 15, elements: [{ index: 0 }, { index: 1 }] },
  { part: 1, measure: 16, elements: [{ index: 0 }] },
];

async function run(selection) {
  const sent = [];
  const said = [];
  const state = { selection, multi: [], hits };
  const fetch = async (url) => {
    sent.push(new URLSearchParams(url.split("?")[1]));
    return { ok: true, json: async () => ({ changed: 1 }) };
  };
  const body = [spannersLine, grab("selOf"), grab("withVoice"), grab("selectedBars"),
    grab("barSpans"), grab("markBars"), grab("mark")].join("\n") + "\nreturn mark;";
  const mark = new Function("state", "fetch", "status", "refreshScore", body)(
    state, fetch, (s) => said.push(s), async () => {});
  await mark("octave", { octave: "8va" }, "8va");
  return { sent, said };
}

test("8va over two bars picked up on two staves is a line on each", async () => {
  const { sent, said } = await run({ part: 0, measure: 15, at: 0, ref: null, bar: true,
    barTo: 16, bars: [{ part: 0, measure: 15 }, { part: 0, measure: 16 },
                      { part: 1, measure: 15 }, { part: 1, measure: 16 }] });
  assert.equal(sent.length, 2, "one request per staff");
  assert.equal(sent[0].get("octave"), "8va");
  assert.equal(sent[0].get("part"), "0");
  // The first line of music only: the second voice's note is not in it.
  assert.equal(sent[0].get("sel").split(",").length, 3);
  assert.equal(sent[1].get("part"), "1");
  assert.equal(sent[1].get("sel").split(",").length, 3);
  assert.equal(said.at(-1), "8va");
});

test("a note picked up still goes through as before", async () => {
  const { sent } = await run({ part: 0, measure: 15, at: 1, ref: null });
  assert.equal(sent.length, 1);
  assert.equal(sent[0].get("sel"), null);
});

// A bare caret marks the note before it in the line the caret is in. Sent
// without the voice, the server read the first line, and an accent typed
// after a note of voice 2 went on voice 1's note.
test("a mark at a bare caret goes on the note of the caret's own voice", async () => {
  const second = await run({ part: 0, measure: 3, at: 1, ref: null, voice: 1 });
  assert.equal(second.sent[0].get("voice"), "1");
  const first = await run({ part: 0, measure: 3, at: 1, ref: null, voice: 0 });
  assert.equal(first.sent[0].get("voice"), null);
});

test("a double click on an octave line asks where it ends, and the next click says", () => {
  const start = src.indexOf('$("#canvas").addEventListener("dblclick"');
  const handler = src.slice(start, src.indexOf("\n  });", start));
  assert.match(handler, /const ottavaLine = octaveLineAt\(x, y\);[\s\S]{0,200}askOctaveEnd\(ottavaLine\)/);
  assert.match(src, /if \(state\.octaveEnding\) \{[\s\S]{0,400}await endOctaveLineOn\(line, at, el\)/);
});

test("the end goes to the server as the start and the note clicked", async () => {
  const sent = [];
  const body = [grab("selOf"), grab("endOctaveLineOn")].join("\n") + "\nreturn endOctaveLineOn;";
  const end = new Function("refTarget", "fetch", "refreshScore", "status", "barNumberOf", body)(
    () => "0:13:0", async (url) => { sent.push(decodeURIComponent(url)); return { ok: true }; },
    async () => {}, () => {}, (m) => m + 1);
  await end({ from: 7 }, { part: 0, measure: 28 }, { index: 0, voice: 0 });
  assert.equal(sent[0], "/api/octave?octave=end&sel=0:13:0,0:28:0");
});

test("Remove this bar with bars picked up removes them all", () => {
  const body = grab("removeMeasure");
  assert.match(body, /selectedBars\(sel\)/);
  assert.match(body, /await removeMeasures\(picked\)/);
  assert.match(grab("removeMeasures"), /\/api\/removemeasure\?measures=" \+ list\.join\(","\)/);
});
