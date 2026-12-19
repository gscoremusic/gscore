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
  // What a held finger presses on: the score, which hears a click there
  // by way of the wrapper's listeners, as a real one bubbles up through it.
  const heard = [];
  const music = {
    closest: () => null,
    dispatchEvent(ev) {
      let stopped = false;
      const e = { ...ev, target: music, stopPropagation: () => { stopped = true; },
        preventDefault() {} };
      for (const fn of els["#canvas-wrap"].listeners.click || []) fn(e);
      if (!stopped) heard.push([ev.clientX, ev.clientY]);
    },
  };
  const document = {
    body: { classList: { contains: (c) => body.has(c) } },
    addEventListener: (type, fn) => { (docListeners[type] ||= []).push(fn); },
    elementFromPoint: () => music,
  };
  // Timers that go off when the test says.
  const timers = new Map();
  let nextTimer = 1;
  const setTimeout = (fn) => { timers.set(nextTimer, fn); return nextTimer++; };
  const clearTimeout = (id) => timers.delete(id);
  const elapse = () => {
    const due = [...timers.values()];
    timers.clear();
    due.forEach((fn) => fn());
  };
  class MouseEvent {
    constructor(type, init) { Object.assign(this, init, { type }); }
  }
  class MutationObserver { observe() {} }
  const state = { zoom: 15 };
  const wire = new Function(
    "$", "$$", "document", "MutationObserver", "state", "togglePlay", "stop",
    "setZoom", "closeMenus", "t", "setPhoneLayout", "onPhone",
    "setTimeout", "clearTimeout", "MouseEvent", "navigator", "window",
    "longPress", "pressSlop",
    grab("wireQuickBar") + "\nreturn wireQuickBar;")(
    (s) => els[s], () => [], document, MutationObserver, state,
    async () => did.push("play"), () => did.push("stop"),
    (z) => { did.push("zoom " + z); state.zoom = z; }, () => did.push("close menus"),
    (s) => s,
    (on, remember) => {
      did.push(`phone ${on}${remember ? " remembered" : ""}`);
      if (on) body.add("phone"); else body.delete("phone");
    },
    () => body.has("phone"),
    setTimeout, clearTimeout, MouseEvent, {}, {}, 500, 10);
  wire();
  // A tap on the music, or on a control drawn over it. Returns whether the
  // score's own click would still have heard it.
  const tapScore = (onControl = false, keys = {}) => {
    let stopped = false;
    const e = {
      ...keys,
      target: { closest: () => (onControl ? {} : null) },
      stopPropagation: () => { stopped = true; },
      preventDefault() {},
    };
    for (const fn of els["#canvas-wrap"].listeners.click || []) fn(e);
    return !stopped;
  };
  // A finger put down on the music, by default a touch at 100, 100.
  const touch = (type, init = {}) => {
    const e = { pointerType: "touch", isPrimary: true, clientX: 100, clientY: 100,
      target: { closest: () => null }, preventDefault() {}, ...init };
    for (const fn of els["#canvas-wrap"].listeners[type] || []) fn(e);
  };
  return { els, did, body, tapScore, touch, elapse, heard, timers,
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

// A tap plays, so picking a note to play from needs something else: on
// the web, Command or Ctrl held, and then it is the score's click, which
// selects — not the click that adds a bar to the selection, as it is in
// the desktop layout. The next tap plays from the note picked.
test("on a phone a tap with Command or Ctrl held picks a note instead", () => {
  const { did, body, tapScore } = page({ wasm: true });
  body.add("phone");
  assert.equal(tapScore(false, { metaKey: true }), true, "Command-tap never reached the score");
  assert.equal(tapScore(false, { ctrlKey: true }), true, "Ctrl-tap never reached the score");
  assert.deepEqual(did, [], "the music started as well");
  const click = src.slice(src.indexOf('$("#canvas").addEventListener("click"'));
  assert.match(click.slice(0, 2000), /if \(\(e\.ctrlKey \|\| e\.metaKey\) && !onPhone\(\)\) \{/,
    "on a phone the score's click still adds the bar instead of picking the note");
});

// A phone has no Command key: a finger held on a note picks it instead.
// The press's own click reaches the score, which selects; the click the
// phone may send as the finger lifts plays nothing; and the next tap
// plays, from the note picked (see togglePlay).
test("on a phone a finger held on a note picks it, and the next tap plays", () => {
  const { did, body, tapScore, touch, elapse, heard } = page({ wasm: true });
  body.add("phone");
  touch("pointerdown", { clientX: 120, clientY: 80 });
  elapse();
  assert.deepEqual(heard, [[120, 80]], "the score never heard the press");
  touch("pointerup");
  assert.equal(tapScore(), false, "the click as the finger lifted reached the score");
  assert.deepEqual(did, [], "the music started on the press");
  touch("pointerdown");
  touch("pointerup");
  tapScore();
  assert.deepEqual(did, ["play"], "the tap after the press did not play");
});

test("a finger that moves is scrolling, and one that lifts first was a tap", () => {
  const { did, body, tapScore, touch, heard, timers } = page({ wasm: true });
  body.add("phone");
  touch("pointerdown");
  touch("pointermove", { clientX: 130 });
  assert.equal(timers.size, 0, "a scroll still picked a note");
  touch("pointerdown");
  touch("pointerup");
  assert.equal(timers.size, 0, "a tap still picked a note");
  tapScore();
  assert.deepEqual(heard, []);
  assert.deepEqual(did, ["play"]);
});

test("a held mouse, or a finger in the desktop layout, picks nothing", () => {
  const { body, touch, timers } = page({ wasm: true });
  touch("pointerdown");
  assert.equal(timers.size, 0, "the desktop layout waited on a held finger");
  body.add("phone");
  touch("pointerdown", { pointerType: "mouse" });
  assert.equal(timers.size, 0, "a held mouse button waited to pick a note");
});

test("with the quick bar open, a tap on the music only closes it", () => {
  const { els, did, body, tapScore } = page({ wasm: true });
  body.add("phone");
  els["#brand"].click();
  tapScore();
  assert.equal(els["#quick"].hidden, true, "the bar stayed open");
  assert.deepEqual(did, ["close menus"], "the music started as well");
});

// The phone layout is one strip, whatever the score was saved as, and
// gives the editor its own choice back when it goes. Pages were tried and
// lost the reader: down the page and across it at once.
test("the phone layout shows the strip and puts the editor's mode back after", () => {
  const body = new Set();
  const state = { mode: "page", zoom: 15 };
  const did = [];
  const document = { body: { classList: {
    contains: (c) => body.has(c),
    toggle: (c, on) => (on ? body.add(c) : body.delete(c)),
  } } };
  const fns = new Function("document", "state", "$", "localStorage", "showZoom",
    "startingZoom", "markMode", "refreshScore", "fitPhoneZoom",
    grab("setPhoneLayout") + "\n" + grab("onPhone") + "\nreturn { setPhoneLayout, onPhone };")(
    document, state, () => null, { setItem() {} },
    (z) => { state.zoom = z; }, () => (body.has("phone") ? 8 : 15),
    () => {}, async () => did.push("refresh"), () => did.push("fit"));
  fns.setPhoneLayout(true, false);
  assert.equal(state.mode, "strip");
  fns.setPhoneLayout(true, false);
  assert.equal(state.modeBeforePhone, "page", "turning it on twice lost the editor's mode");
  fns.setPhoneLayout(false, true);
  assert.equal(state.mode, "page");
  assert.equal(state.zoom, 15);
  fns.setPhoneLayout(true, true);
  assert.equal(state.mode, "strip");
  assert.equal(state.zoom, 8, "the phone layout came up at the desktop's size");
  return new Promise((done) => setTimeout(done, 0)).then(() =>
    assert.deepEqual(did, ["refresh", "refresh", "fit", "fit"]));
});

test("the phone's strip is not wrapped to the screen", () => {
  assert.doesNotMatch(grab("playerWidth"), /onPhone/);
});

// Every staff of the strip on the screen at once, with the room playback
// leaves above it when it scrolls the strip into view: on a phone, only
// what the notes over the top staff need.
test("on a phone the strip is sized to fit the screen's height", () => {
  const fit = new Function("staffHeightOf",
    "const phoneLead = 5;\n" + grab("phoneFitZoom") + "\nreturn phoneFitZoom;")((h) => h.staffHeight || 4);
  // A flute over a piano, as the reader's score: 46 spaces from the top
  // line to the bottom one, on an iPhone 13's 589 pixels.
  const trio = [{ staffTop: 41 }, { staffTop: 60 }, { staffTop: 82.7 }];
  assert.equal(fit(trio, 589), 10);
  // Every staff it is on: a hit per bar, the same staves over and over.
  assert.equal(fit([...trio, ...trio, { staffTop: 41 }], 589), 10);
  // Smaller on a smaller phone, and never below the smallest size there is.
  assert.equal(fit(trio, 493), 8);
  assert.equal(fit([{ staffTop: 0 }, { staffTop: 400 }], 589), 5);
  // A solo part is not drawn a note at a time.
  assert.equal(fit([{ staffTop: 10 }], 589), 10);
  // Nothing to measure: nothing said.
  assert.equal(fit([], 589), 0);
  assert.equal(fit(trio, 0), 0);
});

test("the fitted size gives way to one the reader picked", () => {
  const body = new Set(["phone"]);
  const state = { zoom: 7, hits: [{ staffTop: 41 }, { staffTop: 82.7 }] };
  const did = [];
  const make = (kept) => new Function("document", "state", "$", "localStorage",
    "zoomKey", "showZoom", "drawScore", "markSelection", "staffHeightOf",
    "const phoneLead = 5;\n" + grab("onPhone") + "\n" + grab("phoneFitZoom") + "\n" + grab("fitPhoneZoom") +
    "\nreturn fitPhoneZoom;")(
    { body: { classList: { contains: (c) => body.has(c) } } }, state,
    () => ({ clientHeight: 589 }), { getItem: () => kept },
    () => "zoom.phone", (z) => { state.zoom = z; did.push("size " + z); },
    async () => did.push("draw"), () => did.push("mark"), () => 4);
  return make("12")().then(() => {
    assert.deepEqual(did, [], "a size the reader picked was fitted over");
    return make(null)();
  }).then(() => {
    assert.deepEqual(did, ["size 10", "draw", "mark"]);
    did.length = 0;
    // Already at it: not drawn again.
    return make(null)();
  }).then(() => {
    assert.deepEqual(did, []);
    // And not on the desktop.
    body.delete("phone");
    state.zoom = 15;
    return make(null)();
  }).then(() => assert.deepEqual(did, []));
});

test("on a phone playback leaves only the notes' room above the strip", () => {
  const play = readFileSync(new URL("./app-playback.js", import.meta.url), "utf8");
  const follow = play.slice(play.indexOf("function followCursor("));
  assert.match(follow, /onPhone\(\) \? phoneLead \* z : wrap\.clientHeight \* 0\.3/);
  // And goes there at once: eased, the sideways following ended the
  // scroll partway down.
  assert.match(follow, /onPhone\(\)\) \{\s*wrap\.scrollTop = target;\s*return;\s*\}\s*wrap\.scrollTo\(\{ top: target, behavior: "smooth" \}\);/);
});

test("every score opened on a phone is fitted", () => {
  assert.match(grab("reload"), /drawBarNumbers\(\);\s*\/\/[^\n]*\n\s*await fitPhoneZoom\(\);/);
});

// The body's grid column is as wide as the widest thing in it: a long
// status line made the whole page wider than the phone while it played.
test("on a phone the page is never wider than the screen", () => {
  const css = readFileSync(new URL("./style.css", import.meta.url), "utf8");
  assert.match(css, /body\.phone \{ grid-template-columns: minmax\(0, 1fr\); \}/);
  // Nor laid over the music it plays: the names that follow a strip
  // along are a third of a phone's width.
  assert.match(css, /body\.phone #staff-names \{ display: none; \}/);
});
