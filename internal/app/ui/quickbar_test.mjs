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
    "#play-btn": el("play-btn"),
  };
  const did = [];
  const document = {
    body: { classList: { contains: (c) => c === "wasm" && wasm } },
    addEventListener: (type, fn) => { (docListeners[type] ||= []).push(fn); },
  };
  class MutationObserver { observe() {} }
  const state = { zoom: 15 };
  const wire = new Function(
    "$", "$$", "document", "MutationObserver", "state", "togglePlay", "stop",
    "setZoom", "closeMenus", "t",
    grab("wireQuickBar") + "\nreturn wireQuickBar;")(
    (s) => els[s], () => [], document, MutationObserver, state,
    async () => did.push("play"), () => did.push("stop"),
    (z) => { did.push("zoom " + z); state.zoom = z; }, () => did.push("close menus"),
    (s) => s);
  wire();
  return { els, did, docClick: () => (docListeners.click || []).forEach((f) => f({})) };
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
