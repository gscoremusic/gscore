/*
 * tileholes_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A long score with a run of bars missing from the middle of the view.
 *
 * A score too big to draw at once is drawn a stretch at a time, and a
 * stretch the page has is never asked for again. Two things put a stretch
 * on the books that was not on the page, and the bars it covered stayed
 * empty, staff lines across them and nothing on them, until the score was
 * opened again: a stretch that could not be had was kept as an empty one,
 * and a pass still under way when the score was cut again went on putting
 * stretches of the old cut into the new drawing, under numbers that meant
 * other bars now.
 */

import { strict as assert } from "node:assert";
import test from "node:test";
import vm from "node:vm";
import { appSource } from "./appsource.mjs";

const src = appSource();

const grab = (name) => {
  const m = src.match(new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("app.js has no " + name);
  return m[0];
};

const constant = (name) => {
  const m = src.match(new RegExp("^const " + name + " = [^;]+;", "m"));
  if (!m) throw new Error("app.js has no " + name);
  return m[0];
};

// A shape the tiles go into: enough of an element to be appended to and
// taken off again.
function element() {
  const el = {
    children: [],
    isConnected: true,
    attrs: {},
    innerHTML: "",
    setAttribute(k, v) { el.attrs[k] = v; },
    appendChild(c) { el.children.push(c); c.parent = el; return c; },
    remove() {
      if (el.parent) el.parent.children = el.parent.children.filter((c) => c !== el);
    },
  };
  return el;
}

// pager is the tile code of the page, running against a score whose
// stretches are answered by answer(box) — a string, or null for a stretch
// that does not come — with the view wherever view says.
function pager(answer) {
  const timers = [];
  const ctx = {
    state: { tiles: null },
    view: { x0: 0, y0: 0, x1: 10, y1: 5 },
    answer,
    timers,
    setTimeout: (fn) => { timers.push(fn); return timers.length; },
    requestIdleCallback: () => {},
    document: { createElementNS: () => element() },
    scoreURL: (o) => o.window,
    fetch: async (box) => {
      const text = ctx.answer(box);
      if (text === null) return { ok: false, text: async () => "" };
      return { ok: true, text: async () => text };
    },
    viewBox: () => ctx.view,
    element,
  };
  vm.createContext(ctx);
  const code = [
    "let drawGen = 0;",
    "let tileEls = new Map(), tileText = new Map(), tileReady = new Map();",
    "let tileHome = null, tileGen = 0;",
    "let tileRetry = 0, tileRetryTimer = 0;",
    constant("tilePad"), constant("tileKeep"),
    constant("tileRetryFirst"), constant("tileRetryMost"),
    "tileRetry = tileRetryFirst;",
    ...["drawnAgain", "forgetTiles", "fetchTile", "retryTiles", "buildTile",
      "prepareTile", "showTile", "tileBox", "tileRange", "ensureTiles",
      "whenIdle"].map(grab),
    // What drawScore does around the tiles, without the rest of it.
    `function cut(plan) {
       state.tiles = plan;
       forgetTiles();
       tileHome = element();
     }`,
    // The bars each piece on the page holds, in order along the score.
    `function shown() {
       return [...tileHome.children]
         .sort((a, b) => Number(a.attrs["data-tile"]) - Number(b.attrs["data-tile"]))
         .map((g) => g.innerHTML);
     }`,
    "this.api = { cut, shown, ensureTiles };",
  ].join("\n");
  vm.runInContext(code, ctx);
  return ctx;
}

// A strip of twelve spaces' width, cut every two: pieces 0 to 5, each
// answered with the stretch it covers.
const size = { width: 12, height: 5 };
const plan = (span) => ({ downTheLength: false, span, across: 5, view: 2 });
const stretch = (box) => `${box.x0}-${box.x1}`;

// What is on the page, as an array of this realm's for the comparing.
const shown = (p) => Array.from(p.api.shown());

test("a stretch that did not come is asked for again", async () => {
  let failing = true;
  const p = pager((box) => (failing && box.x0 === 4 ? null : stretch(box)));
  p.view = { x0: 0, y0: 0, x1: 2, y1: 5 };
  p.state.size = size;
  p.api.cut(plan(2));
  // state.size is read by ensureTiles; the cut does not set it.
  p.state.size = size;
  await p.api.ensureTiles();
  assert.deepEqual(shown(p), ["0-2", "2-4"],
    "the stretch that failed was put on the page as an empty one");

  // The view stands still. What asks again is the retry.
  failing = false;
  assert.equal(p.timers.length, 1, "nothing is going to ask for it again");
  p.timers.shift()();
  await new Promise((r) => setTimeout(r, 0));
  assert.deepEqual(shown(p), ["0-2", "2-4", "4-6"],
    "the bars it covers stay empty");
});

test("a pass begun before the score was cut again draws nothing into the new drawing", async () => {
  // The first answer is held until the score has been cut again.
  let release;
  const held = new Promise((r) => { release = r; });
  let first = true;
  const p = pager((box) => stretch(box));
  p.fetch = async (box) => {
    if (first) {
      first = false;
      await held;
    }
    return { ok: true, text: async () => stretch(box) };
  };
  p.view = { x0: 0, y0: 0, x1: 2, y1: 5 };
  p.state.size = size;
  p.api.cut(plan(2));
  const old = p.api.ensureTiles();

  // A new zoom: the same view, cut in threes.
  p.api.cut(plan(3));
  const now = p.api.ensureTiles();
  release();
  await old;
  await now;

  for (const s of shown(p)) {
    const [a, b] = s.split("-").map(Number);
    assert.equal(b - a, 3,
      `a stretch of the old cut, ${s}, is in the new drawing`);
  }
  assert.deepEqual(shown(p), ["0-3", "3-6"],
    "the new drawing is missing a stretch of its own");
});
