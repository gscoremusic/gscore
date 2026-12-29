/*
 * arc_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Picking up a tie or a slur.
 *
 * A curve belongs to the two notes at its ends and to none of the ones it
 * arcs over, so there was nothing on the page to click: the only way to take
 * a slur off was to select the notes under it again and ask for no slur.
 *
 * Clicking the curve picks up the curve. Backspace takes it away and leaves
 * the music alone — and takes away only that one, which is the whole
 * difficulty: a note in the middle of a phrase closes one slur and opens the
 * next, and a note held through three bars stops one tie and starts another
 * on the same notehead.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const grab = (name) => {
  const m = src.match(new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("app.js has no " + name);
  return m[0];
};
const konst = (name) => {
  const m = src.match(new RegExp("^const " + name + " = .*?;$", "m"));
  if (!m) throw new Error("app.js has no const " + name);
  return m[0];
};

// A tie between two notes a bar apart, arcing above them, and a slur over
// four notes climbing from the staff. Both as the engraver reports them.
const TIE = {
  part: 0, measure: 0, from: 1, to: 2, step: 2, kind: "tie",
  x1: 12, y1: 16, cx: 14, cy: 14.6, x2: 16, y2: 16,
};
const SLUR = {
  part: 0, measure: 0, from: 3, to: 6, step: 0, kind: "slur",
  x1: 20, y1: 14, cx: 26, cy: 7, x2: 32, y2: 12,
};
const HITS = [{
  part: 0, measure: 0, staffTop: 12,
  elements: [
    { ref: 1, index: 0, x: 11.4, y: 16, y2: 16, width: 1.2, kind: "note", steps: [2] },
    { ref: 2, index: 1, x: 15.4, y: 16, y2: 16, width: 1.2, kind: "note", steps: [2] },
    { ref: 3, index: 2, x: 19.4, y: 14, y2: 14, width: 1.2, kind: "note", steps: [6] },
    { ref: 6, index: 3, x: 31.4, y: 12, y2: 12, width: 1.2, kind: "note", steps: [10] },
  ],
}];

// at is a point on a quadratic, so a test can aim at the curve itself.
function at(a, t) {
  const u = 1 - t;
  return {
    x: u * u * a.x1 + 2 * u * t * a.cx + t * t * a.x2,
    y: u * u * a.y1 + 2 * u * t * a.cy + t * t * a.y2,
  };
}

function load(names, extra = {}) {
  const said = [];
  const asked = [];
  const state = {
    hits: HITS, arcs: [TIE, SLUR], multi: [], selection: null,
    anchor: null, focus: null, zoom: 8, ...(extra.state || {}),
  };
  const scope = {
    state,
    // No symbol has been clicked in these: deleteSelected asks about one
    // before it asks about a curve, since a symbol over a note is what a
    // click lands on.
    pickedSymbol: null,
    document: extra.document,
    status: (s) => said.push(s),
    // A refusal is said too, and in these that is all it is: see tellRefusal.
    tellRefusal: (s) => said.push(s),
    markSelection() {},
    refreshScore: async () => {},
    URLSearchParams,
    fetch: async (url) => {
      asked.push(url);
      return { ok: true, text: async () => "", json: async () => ({}) };
    },
  };
  const body = [konst("arcReach"), grab("selOf"), grab("arcControls"), grab("arcPointAt"),
    ...names.map(grab)].join("\n") +
    "\nreturn { " + names.join(", ") + " };";
  const api = new Function(...Object.keys(scope), body)(...Object.values(scope));
  return { ...api, state, said, asked };
}

test("a click on the middle of a curve finds it", () => {
  const t = load(["awayFromArc", "arcAt"]);
  for (const a of [TIE, SLUR]) {
    const p = at(a, 0.5);
    assert.equal(t.arcAt(p.x, p.y)?.kind, a.kind, `the ${a.kind}'s own middle`);
  }
});

// The ends sit on the two noteheads the curve joins, and a click there is a
// click on the note.
test("a click on the note a curve starts from is not a click on the curve", () => {
  const t = load(["awayFromArc", "arcAt"]);
  for (const a of [TIE, SLUR]) {
    assert.equal(t.arcAt(a.x1, a.y1), null, `the ${a.kind}'s first note`);
    assert.equal(t.arcAt(a.x2, a.y2), null, `the ${a.kind}'s last note`);
  }
});

test("a click away from every curve finds none of them", () => {
  const t = load(["awayFromArc", "arcAt"]);
  assert.equal(t.arcAt(14, 20), null, "below the staff, under the tie");
  assert.equal(t.arcAt(26, 16), null, "under the slur, among the notes");
  assert.equal(t.arcAt(60, 10), null, "off the end of the music");
});

// Two curves on one page: the nearer one answers.
test("the nearer of two curves is the one picked up", () => {
  const t = load(["awayFromArc", "arcAt"]);
  const p = at(SLUR, 0.5);
  assert.equal(t.arcAt(p.x, p.y)?.kind, "slur");
  const q = at(TIE, 0.5);
  assert.equal(t.arcAt(q.x, q.y)?.kind, "tie");
});

// A slur is open air: a three-pixel target at the zoom the editor opens at,
// which is a hunt rather than a click. Reported as "I find it hard to
// select slurs".
test("a click near a curve finds it, not only one on the line", () => {
  const t = load(["awayFromArc", "arcAt"]);
  const p = at(SLUR, 0.5);
  for (const off of [-0.9, -0.5, 0.5, 0.9]) {
    assert.equal(t.arcAt(p.x, p.y + off)?.kind, "slur",
                 `${off} of a space from the slur`);
  }
  // A tie keeps a tighter one: it is tucked between the two noteheads it
  // joins, and the gap between them is where a click puts the cursor.
  const q = at(TIE, 0.5);
  assert.equal(t.arcAt(q.x, q.y + 0.5)?.kind, "tie", "half a space from the tie");
  assert.equal(t.arcAt(q.x, q.y + 1.1), null, "a space and more below the tie");
});

// What is drawn to show it: the curve, not a box round the curve.
test("a picked-up curve is lit along itself", () => {
  const made = [];
  const t = load(["selectionArc"], {
    document: {
      createElementNS(ns, name) {
        const el = { ns, name, attrs: {}, setAttribute(k, v) { this.attrs[k] = v; } };
        made.push(el);
        return el;
      },
    },
  });
  const p = t.selectionArc(SLUR, 8);

  assert.equal(p.name, "path", "a box was drawn instead of the curve");
  assert.equal(p.attrs.class, "selection-arc");
  // The same curve the engraver drew, at the same zoom: the parabola
  // through its three points, written as the cubic it is drawn as.
  const nums = p.attrs.d.match(/-?[\d.]+/g).map(Number);
  const want = [160, 112, 192, 224 / 3, 224, 208 / 3, 256, 96];
  assert.match(p.attrs.d, /^M [\d. ]+ C [\d. ]+$/);
  assert.equal(nums.length, want.length);
  nums.forEach((n, i) => assert.ok(Math.abs(n - want[i]) < 1e-6, `${p.attrs.d} is not the curve`));

  // A long slur's shoulders are pushed out, and what is lit follows them:
  // the same ends and the same height, the two inner points further apart.
  const level = t.selectionArc({ ...SLUR, flat: 0.6 }, 8);
  const pushed = level.attrs.d.match(/-?[\d.]+/g).map(Number);
  assert.ok(pushed[2] < nums[2] && pushed[4] > nums[4],
    "a slur that runs level is lit as the plain arc it is not");
  assert.deepEqual([pushed[0], pushed[1], pushed[6], pushed[7]], [160, 112, 256, 96]);
  assert.ok(Number(p.attrs["stroke-width"]) > 8 * 0.2,
            "the highlight is no thicker than the curve under it");
});

test("picking one up selects the curve, not the notes at its ends", () => {
  const t = load(["selectArc"]);
  t.selectArc(SLUR);
  assert.equal(t.state.selection.arc, SLUR);
  assert.equal(t.state.selection.ref, 3, "the note it starts on, for the server");
  assert.deepEqual(t.state.multi, [], "no passage is picked up with it");
  assert.ok(t.said.join(" ").includes("Backspace"),
            "nothing said it can be taken away: " + t.said.join(" | "));
});

test("Backspace asks for that curve alone", async () => {
  const t = load(["refTarget", "deleteSelected"],
    { state: { selection: { part: 0, measure: 0, ref: 1, arc: TIE } } });
  await t.deleteSelected();

  assert.equal(t.asked.length, 1, "asked for " + t.asked.join(" | "));
  const url = new URL(t.asked[0], "http://x");
  assert.equal(url.pathname, "/api/tie");
  assert.equal(url.searchParams.get("tie"), "none");
  assert.equal(url.searchParams.get("ends"), "1",
               "without this the ties either side of it go too");
  assert.equal(url.searchParams.get("step"), "2",
               "a chord is tied notehead by notehead");
  assert.equal(url.searchParams.get("sel"), "0:0:0,0:0:1");
  assert.ok(t.said.join(" ").includes("Tie removed"));
});

test("Backspace on a slur asks the slur for it, with no notehead", async () => {
  const t = load(["refTarget", "deleteSelected"],
    { state: { selection: { part: 0, measure: 0, ref: 3, arc: SLUR } } });
  await t.deleteSelected();

  const url = new URL(t.asked[0], "http://x");
  assert.equal(url.pathname, "/api/slur");
  assert.equal(url.searchParams.get("slur"), "none");
  assert.equal(url.searchParams.get("ends"), "1");
  assert.equal(url.searchParams.get("step"), null,
               "a slur is not written notehead by notehead");
  assert.equal(url.searchParams.get("sel"), "0:0:2,0:0:3");
});

// A curve whose notes have been edited away since it was drawn.
test("a curve that is no longer there is said so rather than half removed", async () => {
  const t = load(["refTarget", "deleteSelected"], {
    state: {
      arcs: [], hits: [],
      selection: { part: 0, measure: 0, ref: 1, arc: TIE },
    },
  });
  await t.deleteSelected();
  assert.equal(t.asked.length, 0, "it asked anyway: " + t.asked.join(" | "));
  assert.ok(t.said.join(" ").includes("Could not find"),
            "nothing said why: " + t.said.join(" | "));
});

// Picking something up puts down whatever was picked up before.
//
// The lit curve is drawn into the page rather than tinted onto a glyph, so
// it has to be taken away again by hand — and it was not. Every curve ever
// clicked stayed lit: "I clicked on slur then tie then a note, everything is
// selected."
test("a new selection takes away the last one's marks", () => {
  // Enough of an <svg> to put shapes in and take them out again.
  const kids = [];
  const hit = (k, sel) => ({
    "rect.selection": k.name === "rect" && k.cls === "selection",
    "path.selection-arc": k.name === "path" && k.cls === "selection-arc",
    ".selected": (k.cls || "").split(" ").includes("selected"),
    ".write-cursor": (k.cls || "").split(" ").includes("write-cursor"),
  })[sel] ?? false;
  const svg = {
    get firstChild() { return kids[0] || null; },
    insertBefore(node) { kids.unshift(node); return node; },
    querySelectorAll(sel) {
      return kids.filter((k) => hit(k, sel)).map((k) => ({
        classList: { remove: () => { k.cls = ""; } },
        remove: () => { kids.splice(kids.indexOf(k), 1); },
      }));
    },
  };
  const el = (name) => ({
    name, cls: "", attrs: {},
    setAttribute(k, v) { this.attrs[k] = v; if (k === "class") this.cls = v; },
  });

  const state = { selection: null, multi: [], zoom: 8, hits: HITS, arcs: [TIE, SLUR] };
  const scope = {
    state,
    document: { createElementNS: (ns, name) => el(name) },
    currentSVG: () => svg,
    rememberCursor() {}, placeTypeBar() {}, showDrumPad() {},
    refreshHarmonics() {}, drawInsertCursor() {}, selectionRect: () => el("rect"),
    drawReviews() {},
    staffHeightOf: () => 4, headGlyphAt: () => null, barNumberOf: (m) => m + 1,
  };
  const body = [grab("markSelection"), grab("arcControls"), grab("selectionArc")].join("\n") +
    "\nreturn { markSelection };";
  const api = new Function(...Object.keys(scope), body)(...Object.values(scope));

  const lit = () => kids.filter((k) => k.cls === "selection-arc");

  state.selection = { part: 0, measure: 0, ref: 3, arc: SLUR };
  api.markSelection();
  assert.equal(lit().length, 1, "the slur was not lit");

  state.selection = { part: 0, measure: 0, ref: 1, arc: TIE };
  api.markSelection();
  assert.equal(lit().length, 1, "the slur stayed lit when the tie was picked up");
  // The tie's own ends, which the slur does not share.
  const lit8 = lit()[0].attrs.d.match(/-?[\d.]+/g).map(Number);
  assert.deepEqual([lit8[0], lit8[1], lit8[6], lit8[7]],
    [TIE.x1 * 8, TIE.y1 * 8, TIE.x2 * 8, TIE.y2 * 8],
    "what is lit is not the curve that was just picked up");

  // And a note after them, which lights nothing of its own here.
  state.selection = { part: 0, measure: 0, ref: 1, at: 1, step: 2 };
  api.markSelection();
  assert.equal(lit().length, 0, "a curve stayed lit after a note was picked up");

  // Clicking empty space puts everything down.
  state.selection = { part: 0, measure: 0, ref: 3, arc: SLUR };
  api.markSelection();
  state.selection = null;
  api.markSelection();
  assert.equal(lit().length, 0, "a curve stayed lit with nothing picked up");
});

// A slur that runs across a whole system — a stray one, whose far end was
// lost, drawn from a grace note on to whatever closed next. It is nearly
// flat and a hundred and twenty spaces long, and it is exactly the one that
// wants clicking, to take it away.
test("a click anywhere along a long slur finds it", () => {
  const LONG = {
    part: 0, measure: 0, from: 3, to: 6, step: 0, kind: "slur",
    x1: 20, y1: 10, cx: 80, cy: 8, x2: 140, y2: 9,
  };
  const t = load(["awayFromArc", "arcAt"], { state: { arcs: [LONG] } });
  // Every point a little apart along it, so none can fall between samples.
  for (let t0 = 0.1; t0 <= 0.9; t0 += 0.0137) {
    const p = at(LONG, t0);
    assert.equal(t.arcAt(p.x, p.y)?.kind, "slur", `a click at t=${t0.toFixed(3)}`);
  }
});
