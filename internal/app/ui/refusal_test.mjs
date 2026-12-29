/*
 * refusal_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Where something asked for and not done is said.
 *
 * A barline was asked to go, from the window a click on it opens, and
 * could not: the reason was written in the status line, at the foot of the
 * screen, and the menu entry looked as though it had done nothing. What is
 * refused after a click, a menu or a window is said in a window now. What
 * is refused while typing is not: a window after every wrong key would
 * stop the writing each time.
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

// load is tellRefusal and the listeners that say how a thing was asked
// for, with a window to press on and a dialog that may be open already.
function load({ asking = false } = {}) {
  const said = [];
  const told = [];
  const listeners = {};
  const scope = {
    status: (s) => said.push(s),
    tellThat: async (what) => { told.push(what); },
    t: (s) => s,
    $: (sel) => (sel === "#ask" ? { open: asking } : null),
    window: {
      addEventListener(kind, fn) { (listeners[kind] ||= []).push(fn); },
    },
  };
  const body = 'let askedBy = "";\n' + grab("setupAskedBy") + "\n" + grab("tellRefusal") +
    "\nsetupAskedBy();" +
    "\nreturn { tellRefusal, menu() { askedBy = \"menu\"; } };";
  const api = new Function(...Object.keys(scope), body)(...Object.values(scope));
  const fire = (kind, e = {}) => { for (const fn of listeners[kind] || []) fn(e); };
  return { ...api, said, told, fire };
}

const inDialog = { target: { closest: (sel) => (sel === "dialog" ? {} : null) } };
const onScore = { target: { closest: () => null } };

test("what a click is refused is said in a window, heading and reason", () => {
  const t = load();
  t.fire("pointerdown");
  t.tellRefusal("Could not remove it: the key changes at that barline");
  assert.deepEqual(t.said, ["Could not remove it: the key changes at that barline"]);
  assert.deepEqual(t.told,
    [{ title: "Could not remove it", note: "The key changes at that barline" }]);
});

test("so is what a menu or an answer in a window is refused", () => {
  const t = load();
  t.menu();
  t.tellRefusal("Could not paste: there is nothing to paste");
  t.fire("keydown", inDialog);
  t.tellRefusal("Could not find that hairpin any more");
  assert.deepEqual(t.told, [
    { title: "Could not paste", note: "There is nothing to paste" },
    { title: "Could not find that hairpin any more", note: "" },
  ]);
});

test("what the server says on its own is the reason, under a plain heading", () => {
  const t = load();
  t.fire("click");
  t.tellRefusal("there is no such staff");
  assert.deepEqual(t.told,
    [{ title: "That could not be done", note: "There is no such staff" }]);
});

test("what is typed and refused stays in the status line", () => {
  const t = load();
  t.fire("pointerdown");
  t.fire("keydown", onScore);
  t.tellRefusal("Could not insert: the bar is full");
  assert.deepEqual(t.said, ["Could not insert: the bar is full"]);
  assert.deepEqual(t.told, []);
});

test("and so does a refusal nobody asked for, before anything is pressed", () => {
  const t = load();
  t.tellRefusal("Could not fetch the list");
  assert.deepEqual(t.told, []);
});

test("a question already being asked is not written over", () => {
  const t = load({ asking: true });
  t.fire("pointerdown");
  t.tellRefusal("Could not change it: no such bar");
  assert.deepEqual(t.said, ["Could not change it: no such bar"]);
  assert.deepEqual(t.told, []);
});

test("every refusal the server gives is told, not only written", () => {
  // The message after a request that was refused, wherever one is written.
  const bare = [...src.matchAll(/if \(!\w+\.ok\b[^\n]*\n\s*status\(/g)].map((m) => m[0]);
  assert.deepEqual(bare, [], "a refusal written with status() is only in the status line");
});
