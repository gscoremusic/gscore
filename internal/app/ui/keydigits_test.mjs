/*
 * keydigits_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Alt and a number, on a keyboard that makes something else of it.
 *
 * A Mac sends Alt with 1 as "¡". A binding written Alt+1 is looked up by
 * what was sent, so on that keyboard it was bound to nothing: the voices
 * had keys in the table and none under the hand. The number printed on
 * the key is read where the character matched nothing — and only then,
 * because on other keyboards Alt and a number is how # is typed.
 */

import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();

function grab(name) {
  const m = src.match(
    new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("the editor has no " + name);
  return m[0];
}

// bindingFor over a table of the test's own.
function finder(bindings, own = {}) {
  return new Function("KEY_BINDINGS", "state",
    [grab("chordOf"), grab("boundKeys"), grab("bindingFor"), "return bindingFor;"].join("\n"),
  )(bindings, { keys: own });
}

const press = (key, code, mods = {}) => ({
  key, code, altKey: false, ctrlKey: false, metaKey: false, shiftKey: false, ...mods,
});

const table = [
  { id: "voice-1", keys: "Alt+1", also: "Mod+Alt+1" },
  { id: "voice-3", keys: "Alt+3", also: "Mod+Alt+3" },
  { id: "triplet", keys: "Mod+3" },
  { id: "sharp", keys: "#" },
  { id: "quarter", keys: "4" },
];

test("Alt and a number is that number, whatever the keyboard made of it", () => {
  const find = finder(table);
  // As a Mac sends them, and as a keyboard that leaves the number alone does.
  assert.equal(find(press("¡", "Digit1", { altKey: true }))?.id, "voice-1");
  assert.equal(find(press("1", "Digit1", { altKey: true }))?.id, "voice-1");
  assert.equal(find(press("£", "Digit3", { altKey: true }))?.id, "voice-3");
  // With the command key as well, which is the voices' second key.
  assert.equal(find(press("¡", "Digit1", { altKey: true, metaKey: true }))?.id, "voice-1");
  assert.equal(find(press("1", "Digit1", { altKey: true, ctrlKey: true }))?.id, "voice-1");
});

test("a character typed with Alt and a number is still that character", () => {
  // A German Mac: # is Alt and 3. The sharp, not voice 3.
  const find = finder(table);
  assert.equal(find(press("#", "Digit3", { altKey: true }))?.id, "sharp");
});

test("nothing else is read off the key", () => {
  const find = finder(table);
  // Without Alt the character is the key: a keyboard whose number row
  // prints something else is not sent to the numbers.
  assert.equal(find(press("&", "Digit1")), null);
  assert.equal(find(press("4", "Digit4"))?.id, "quarter");
  assert.equal(find(press("3", "Digit3", { metaKey: true }))?.id, "triplet");
  // And a number nothing is bound to is nothing.
  assert.equal(find(press("∞", "Digit5", { altKey: true })), null);
  assert.equal(find(press("å", "KeyA", { altKey: true })), null);
});

test("the voices answer to the command key as well, and the two views have keys", () => {
  for (let n = 1; n <= 4; n++) {
    assert.ok(src.includes(`{ id: "voice-${n}", keys: "Alt+${n}", also: "Mod+Alt+${n}", group: "Voices",`),
      `voice ${n} has lost a key`);
  }
  assert.match(src, /\{ id: "view-mode", keys: "Mod\+e", group: "The window",/);
  assert.match(src, /state\.mode === "strip" \? "mode-page" : "mode-strip"/);
  assert.match(src, /\{ id: "view-concert", keys: "Mod\+K", group: "The window",/);
  // No key is on two commands.
  const keys = [...src.slice(src.indexOf("const KEY_BINDINGS"), src.indexOf("\n];", src.indexOf("const KEY_BINDINGS")))
    .matchAll(/keys: "([^"]+)"(?:, also: "([^"]+)")?/g)].flatMap((m) => [m[1], m[2]].filter(Boolean));
  const twice = keys.filter((k, i) => keys.indexOf(k) !== i);
  assert.deepEqual(twice, [], `bound twice: ${twice.join(", ")}`);
});
