/*
 * quickbar_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The quick bar under the Gscore mark: Play and Zoom for a phone, on the
 * web only.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const html = readFileSync(new URL("./index.html", import.meta.url), "utf8");
const grab = (name) => {
  const m = src.match(new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("app.js has no " + name);
  return m[0];
};

// Just enough of a page for wireQuickBar: elements that take listeners and
// a click that bubbles from an element to the document, which is the part
// that matters — a click inside the bar must not reach the document.
function page({ wasm }) {
  const docListeners = {};
  const el = (id, parent) => {
    const listeners = {};
    const attrs = {};
    const classes = new Set();
    return {
      id, parent, hidden: id === "quick", textContent: "", title: "",
      classList: {
        contains: (c) => classes.has(c),
        add: (c) => classes.add(c),
        remove: (c) => classes.delete(c),
      },
      setAttribute: (k, v) => { attrs[k] = v; },
      getAttribute: (k) => attrs[k],
      addEventListener: (type, fn) => { (listeners[type] ||= []).push(fn); },
      // A click, with propagation: the element, its parents, the document.
      click() {
        let stopped = false;
        const e = { stopPropagation: () => { stopped = true; } };
        for (let n = this; n && !stopped; n = n.parent) {
          for (const fn of n.listeners.click || []) fn(e);
        }
        if (!stopped) for (const fn of docListeners.click || []) fn(e);
      },
      listeners,
    };
  };
  const bar = el("quick");
  const els = {
    "#brand": el("brand"),
    "#quick": bar,
    "#quick-play": el("quick-play", bar),
    "#quick-stop": el("quick-stop", bar),
    "#quick-zoom-in": el("quick-zoom-in", bar),
    "#quick-zoom-out": el("quick-zoom-out", bar),
    "#quick-phone": el("quick-phone", bar),
    "#play-btn": el("play-btn"),
    "#canvas-wrap": el("canvas-wrap"),
  };
  const did = [];
  const body = new Set(wasm ? ["wasm"] : []);
  const document = {
    body: { classList: { contains: (c) => body.has(c) } },
    addEventListener: (type, fn) => { (docListeners[type] ||= []).push(fn); },
  };
  class MutationObserver { observe() {} }
  const state = { zoom: 15 };
  const wire = new Function(
    "$", "$$", "document", "MutationObserver", "state", "togglePlay", "stop",
    "setZoom", "closeMenus", "t", "setPhoneLayout", "onPhone",
    grab("wireQuickBar") + "\nreturn wireQuickBar;")(
    (s) => els[s], () => [], document, MutationObserver, state,
    async () => did.push("play"), () => did.push("stop"),
    (z) => { did.push("zoom " + z); state.zoom = z; }, () => did.push("close menus"),
    (s) => s,
    (on, remember) => {
      did.push(`phone ${on}${remember ? " remembered" : ""}`);
      if (on) body.add("phone"); else body.delete("phone");
    },
    () => body.has("phone"));
  wire();
  // A tap on the music, or on a control drawn over it. Returns whether the
  // score's own click would still have heard it.
  const tapScore = (onControl = false) => {
    let stopped = false;
    const e = {
      target: { closest: () => (onControl ? {} : null) },
      stopPropagation: () => { stopped = true; },
      preventDefault() {},
    };
    for (const fn of els["#canvas-wrap"].listeners.click || []) fn(e);
    return !stopped;
  };
  return { els, did, body, tapScore,
    docClick: () => (docListeners.click || []).forEach((f) => f({})) };
}

test("on the web, the mark opens the bar and the bar plays and zooms", () => {
  const { els, did } = page({ wasm: true });
  els["#brand"].click();
  assert.equal(els["#quick"].hidden, false, "the bar did not open");
  assert.equal(els["#brand"].getAttribute("aria-expanded"), "true");
  els["#quick-zoom-in"].click();
  els["#quick-zoom-in"].click();
  els["#quick-zoom-out"].click();
  els["#quick-play"].click();
  els["#quick-stop"].click();
  assert.deepEqual(did, ["close menus", "zoom 16", "zoom 17", "zoom 16", "play", "stop"]);
});

// It closed itself when Play was pressed: Play clicked the transport's own
// button, whose click went on up to the page, and a click on the page is
// what closes the bar.
test("pressing the bar's buttons keeps it open", () => {
  const { els } = page({ wasm: true });
  els["#brand"].click();
  for (const b of ["#quick-play", "#quick-zoom-in", "#quick-stop", "#quick-zoom-out"]) {
    els[b].click();
    assert.equal(els["#quick"].hidden, false, `${b} closed the bar`);
  }
});

test("a tap anywhere else closes it, and so does the mark again", () => {
  const { els, docClick } = page({ wasm: true });
  els["#brand"].click();
  docClick();
  assert.equal(els["#quick"].hidden, true);
  els["#brand"].click();
  els["#brand"].click();
  assert.equal(els["#quick"].hidden, true);
  assert.equal(els["#brand"].getAttribute("aria-expanded"), "false");
});

test("on the desktop the mark is only the mark", () => {
  const { els, did } = page({ wasm: false });
  els["#brand"].click();
  assert.equal(els["#quick"].hidden, true);
  assert.deepEqual(did, []);
});

test("the bar starts closed, outside the menu bar that would clip it", () => {
  assert.match(html, /<div id="quick"[^>]*\bhidden\b/);
  const bar = html.indexOf('<div id="menubar">');
  const end = html.indexOf('<div id="main">');
  const quick = html.indexOf('<div id="quick"');
  const brand = html.indexOf('id="brand"');
  assert.ok(brand > bar && brand < quick, "the mark is not in the menu bar");
  assert.ok(quick < end, "the bar is not where it is expected");
  assert.match(src, /wireQuickBar\(\);/, "nothing wires the bar");
});

test("the layout switch turns the phone layout on and off, and is remembered", () => {
  const { els, did } = page({ wasm: true });
  els["#brand"].click();
  els["#quick-phone"].click();
  els["#quick-phone"].click();
  assert.deepEqual(did.slice(1), ["phone true remembered", "phone false remembered"]);
  assert.equal(els["#quick"].hidden, false, "the switch closed the bar");
});

const phoneLayoutWanted = new Function(
  grab("phoneLayoutWanted") + "\nreturn phoneLayoutWanted;")();
const media = (coarse) => (q) => ({ matches: q === "(pointer: coarse)" && coarse });

test("a phone comes up in the phone layout, and nothing else does", () => {
  const iPhone = { width: 390, height: 844 };
  const pixel = { width: 412, height: 915 };
  const iPad = { width: 820, height: 1180 };
  const laptop = { width: 1440, height: 900 };
  assert.equal(phoneLayoutWanted("", media(true), iPhone), true);
  assert.equal(phoneLayoutWanted("", media(true), pixel), true);
  assert.equal(phoneLayoutWanted("", media(true), { width: 844, height: 390 }), true,
    "a phone turned on its side is still a phone");
  assert.equal(phoneLayoutWanted("", media(true), iPad), false, "a tablet has room");
  assert.equal(phoneLayoutWanted("", media(false), laptop), false);
  assert.equal(phoneLayoutWanted("", media(false), { width: 390, height: 844 }), false,
    "a narrow window on a computer is not a phone");
});

test("what somebody chose beats the guess", () => {
  assert.equal(phoneLayoutWanted("desktop", media(true), { width: 390, height: 844 }), false);
  assert.equal(phoneLayoutWanted("phone", media(false), { width: 1440, height: 900 }), true);
});

test("the phone layout keeps File and Play, and the score its width", () => {
  const css = readFileSync(new URL("./style.css", import.meta.url), "utf8");
  assert.match(css,
    /body\.phone #menubar \.menu:not\(\[data-menu="file"\]\):not\(\[data-menu="play"\]\)/);
  assert.match(css, /body\.phone #toolbox/);
  assert.match(css, /body\.phone #main \{ grid-template-columns: 1fr; \}/);
  assert.match(html, /id="quick-phone" role="switch"/);
});

// In the phone layout a tap on the music plays or pauses it, as a tap on a
// video does, and the score's own click — which selects — never hears it.
test("on a phone a tap on the music plays and pauses it", () => {
  const { did, body, tapScore } = page({ wasm: true });
  body.add("phone");
  assert.equal(tapScore(), false, "the score's own click heard the tap too");
  tapScore();
  assert.deepEqual(did, ["play", "play"]);
});

test("in the desktop layout a tap on the music is a click on the music", () => {
  const { did, tapScore } = page({ wasm: true });
  assert.equal(tapScore(), true);
  assert.deepEqual(did, []);
});

test("a tap on a control over the music is a tap on the control", () => {
  const { did, body, tapScore } = page({ wasm: true });
  body.add("phone");
  assert.equal(tapScore(true), true);
  assert.deepEqual(did, []);
});

test("with the quick bar open, a tap on the music only closes it", () => {
  const { els, did, body, tapScore } = page({ wasm: true });
  body.add("phone");
  els["#brand"].click();
  tapScore();
  assert.equal(els["#quick"].hidden, true, "the bar stayed open");
  assert.deepEqual(did, ["close menus"], "the music started as well");
});

// The phone layout is paginated and wrapped to the screen, and gives the
// editor its own choice back when it goes.
test("the phone layout pages the music and puts the strip back after", () => {
  const body = new Set();
  const state = { mode: "strip", zoom: 15 };
  const did = [];
  const document = { body: { classList: {
    contains: (c) => body.has(c),
    toggle: (c, on) => (on ? body.add(c) : body.delete(c)),
  } } };
  const fns = new Function("document", "state", "$", "localStorage", "showZoom",
    "startingZoom", "markMode", "refreshScore",
    grab("setPhoneLayout") + "\n" + grab("onPhone") + "\nreturn { setPhoneLayout, onPhone };")(
    document, state, () => null, { setItem() {} },
    (z) => { state.zoom = z; }, () => (body.has("phone") ? 7 : 15),
    () => {}, async () => did.push("refresh"));
  fns.setPhoneLayout(true, false);
  assert.equal(state.mode, "page");
  fns.setPhoneLayout(true, false);
  assert.equal(state.modeBeforePhone, "strip", "turning it on twice lost the strip");
  fns.setPhoneLayout(false, true);
  assert.equal(state.mode, "strip");
  assert.equal(state.zoom, 15);
  fns.setPhoneLayout(true, true);
  assert.equal(state.zoom, 7, "the phone layout came up at the desktop's size");
  assert.deepEqual(did, ["refresh", "refresh"]);
});

test("the phone layout wraps the music to the screen", () => {
  assert.match(grab("playerWidth"), /state\.player \|\| onPhone\(\)/);
});
