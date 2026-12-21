/*
 * drumpad_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The drum pads: when they are there, and what pressing one does.
 *
 * They used to be up for the whole of any score with a drum staff anywhere
 * in it. On an orchestral score that is a kit under the music the whole
 * time, for one staff out of fifty, and most of the time the cursor is
 * nowhere near it. A drum kit is for writing drums on.
 *
 * And pressing a pad used to only choose a drum: the drum then had to be
 * written by clicking the staff as well. Two gestures for one note, and the
 * second of them a click on five lines that name instruments rather than
 * pitches — which is exactly the guessing the pads are here to replace.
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

// showDrumPad, with a panel that is nothing but a hidden flag.
function pad({ kit = { pads: [] }, readOnly = false, parts = [], selection = null } = {}) {
  const panel = { hidden: true };
  const state = { kit, readOnly, selection, info: { parts } };
  const scope = { state, $: (sel) => (sel === "#drumpad" ? panel : null) };
  const body = grab("isDrumStaff") + "\n" + grab("showDrumPad") +
    "\nreturn { showDrumPad };";
  const api = new Function(...Object.keys(scope), body)(...Object.values(scope));
  return { ...api, panel };
}

const orchestra = [
  { clef: "treble" }, { clef: "treble" }, { clef: "bass" },
  { clef: "percussion" }, { clef: "treble" },
];

test("the pads are there when the cursor is on a drum staff", () => {
  const t = pad({ parts: orchestra, selection: { part: 3 } });
  t.showDrumPad();
  assert.equal(t.panel.hidden, false, "a drummer was given no pads");
});

test("and not when it is anywhere else in the same score", () => {
  for (const part of [0, 1, 2, 4]) {
    const t = pad({ parts: orchestra, selection: { part } });
    t.showDrumPad();
    assert.equal(t.panel.hidden, true,
      `staff ${part} is not a drum staff and had a kit under it`);
  }
});

test("nor with nothing picked up at all", () => {
  const t = pad({ parts: orchestra, selection: null });
  t.showDrumPad();
  assert.equal(t.panel.hidden, true, "the pads were up with no cursor anywhere");
});

test("nor on a score that cannot be written in", () => {
  const t = pad({ parts: orchestra, selection: { part: 3 }, readOnly: true });
  t.showDrumPad();
  assert.equal(t.panel.hidden, true, "a score that cannot be edited offered pads");
});

test("nor before the kit has arrived", () => {
  const t = pad({ kit: null, parts: orchestra, selection: { part: 3 } });
  t.showDrumPad();
  assert.equal(t.panel.hidden, true, "pads were drawn from a kit that is not here yet");
});

test("the pads follow the cursor as it moves", () => {
  const fn = grab("markSelection");
  assert.ok(fn.includes("showDrumPad()"),
    "the cursor moves to another staff and the kit stays where it was");
});

test("pressing a pad writes the drum", () => {
  const fn = grab("hitPad");
  assert.ok(fn.includes("pickDrum("), "pressing a pad does not choose its drum");
  assert.ok(fn.includes("insertAtSelection("),
    "pressing a pad chooses a drum and writes nothing, so the staff must be " +
    "clicked as well");

  // The letter on the pad and the pad itself are one thing, not two that
  // can drift apart.
  const typed = grab("typeDrum");
  assert.ok(typed.includes("hitPad("),
    "a pad's letter writes by its own route, which will not stay the same " +
    "as the pad's");

  // And the pad's click reaches it.
  const render = grab("renderDrumPads");
  assert.ok(/addEventListener\("click", \(e\) => \{[\s\S]*?void hitPad\(/.test(render),
    "a pad press does not write");
});

test("choosing a drum from the palette writes it too, where there is somewhere to write", () => {
  // The same two meanings a note value and an accidental already have:
  // with something in front of you it acts on it, with nothing it is a
  // decision about the next note.
  const fn = grab("paletteAction");
  const bit = fn.slice(fn.indexOf("item.drum !== undefined"));
  assert.ok(bit.includes("insertAtSelection("),
    "the palette's drums only arm the pen, where its note values write");
  assert.ok(bit.includes("isDrumStaff("),
    "the palette writes a drum wherever the cursor happens to be");
  // And the advice is right: a click points rather than writes, so what is
  // missing is a cursor on a drum staff, not another click.
  assert.ok(bit.includes("put the cursor on a drum staff"),
    "with nowhere to write it, it tells you to click the staff — which now " +
    "only picks music up");
});

// The kit arrives as its name, the sizes on offer and the pads. Naming the
// drum read it as a bare list of pads, so every drum written ended in an
// error instead of the line that says which drum it was.
test("the drum just written is named from the kit as it arrives", () => {
  const kit = {
    kit: "standard",
    kits: [{ id: "standard", name: "Standard", pads: 2 }],
    pads: [
      { key: 42, name: "Hi-hat closed", step: 10 },
      { key: 44, name: "Hi-hat with foot", step: -2 },
    ],
  };
  const named = (state) =>
    new Function("state", grab("drumName") + "\nreturn drumName;")(state);
  assert.equal(named({ kit })(44, 0), "Hi-hat with foot");
  assert.equal(named({ kit })(null, 9), "Hi-hat closed",
    "with no drum chosen it is the one nearest where the cursor stood");
  assert.equal(named({ kit })(99, 0), "", "a key the kit does not have");
  assert.equal(named({ kit: null })(44, 0), "", "before the kit has arrived");
});

/*
 * Drums struck together, picked with the mouse.
 *
 * Shift with a letter adds a drum to the beat just written, which a hand on
 * the mouse has no use for. Ctrl with a click was tried first, and on a Mac
 * that is the right button: the web view put up its own menu offering to
 * open the frame in a new window. So Ctrl or ⌘ with a click gathers pads,
 * the right button too, and Enter writes the lot as one beat.
 */
function gatherer() {
  const done = [];
  const pads = [36, 38, 42, 49].map((k) => ({
    dataset: { drum: String(k) },
    lit: false,
    classList: { toggle(c, on) { if (c === "gathered") this.owner.lit = on; } },
  }));
  for (const p of pads) p.classList.owner = p;
  const state = {
    selection: { part: 0 },
    info: { parts: [{ clef: "percussion" }] },
    kit: { pads: [
      { key: 36, name: "Bass drum" }, { key: 38, name: "Snare" },
      { key: 42, name: "Closed hi-hat" }, { key: 49, name: "Crash" },
    ] },
  };
  const said = [];
  const scope = {
    state,
    $$: (sel) => (sel === "#drumpad .pad" ? pads : []),
    status: (s) => said.push(s),
    hitPad: async (k) => done.push(["write", k]),
    addDrumToBeat: async (k) => done.push(["add", k]),
  };
  const body = ["isDrumStaff", "onDrumStaff", "gatherDrum", "lightGathered",
    "dropGathered", "writeGathered"].map(grab).join("\n") +
    "\nreturn { gatherDrum, dropGathered, writeGathered };";
  const api = new Function(...Object.keys(scope), body)(...Object.values(scope));
  return { ...api, state, pads, done, said };
}

test("pads gathered with the mouse are written as one beat", async () => {
  const g = gatherer();
  g.gatherDrum(42);
  g.gatherDrum(36);
  g.gatherDrum(49);
  g.gatherDrum(49); // and changed its mind about the crash
  assert.deepEqual(g.pads.filter((p) => p.lit).map((p) => p.dataset.drum), ["36", "42"],
    "the pads gathered are not the ones lit");
  assert.match(g.said.at(-1), /Enter/, "nothing says how to write them");

  assert.equal(await g.writeGathered(), true);
  assert.deepEqual(g.done, [["write", 42], ["add", 36]],
    "the gathered drums are not one beat: the first written, the rest added to it");
  assert.ok(!g.pads.some((p) => p.lit), "the pads stay lit after the beat was written");
  assert.equal(await g.writeGathered(), false, "the same beat is written twice");
});

test("Escape lets the gathered pads go without writing them", () => {
  const g = gatherer();
  g.gatherDrum(38);
  assert.equal(g.dropGathered(), true);
  assert.ok(!g.pads.some((p) => p.lit));
  assert.equal(g.done.length, 0, "letting them go wrote them");
  // With nothing gathered Escape means what it always does.
  assert.equal(g.dropGathered(), false);
});

test("Enter writes the gathered pads before it can mean a rest", () => {
  const keys = src.slice(src.indexOf('document.addEventListener("keydown"'));
  const enter = keys.indexOf("writeGathered()");
  assert.ok(enter > 0, "Enter does not write the gathered drums");
  assert.ok(enter < keys.indexOf("bindingFor(e)"),
    "the shortcuts see Enter first and write a rest");
  // The right button, which is Ctrl with a click on a Mac, gathers and
  // puts up no menu.
  const pads = grab("renderDrumPads");
  assert.match(pads, /"contextmenu"[\s\S]*?preventDefault\(\)[\s\S]*?gatherDrum/,
    "Ctrl with a click on a Mac opens the web view's menu over the pads");
});
