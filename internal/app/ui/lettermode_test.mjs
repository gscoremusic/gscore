/*
 * lettermode_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The letters as note names.
 *
 * Asked for as "a mode where I can enter notes using letters such as
 * abcdefg which disables the keyboard shortcuts on this while we type those
 * notes, then quickly switch to the other regular mode".
 *
 * The octave is never typed: a letter is the nearest note of that name to
 * the cursor, and the cursor follows the notes. That rule is most of this
 * file, run out of app.js rather than written out again. The rest is that
 * the mode is a mode and not a trap: the key that starts it stops it, the
 * letters that are not notes are held back from their commands, and what
 * is not a letter is left alone.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const html = readFileSync(new URL("./index.html", import.meta.url), "utf8");
const fr = readFileSync(new URL("./i18n.js", import.meta.url), "utf8");

const grab = (name) => {
  const m = src.match(new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("app.js has no " + name);
  return m[0];
};

const letters = new Function(
  /const LETTER_NAMES = .*;/.exec(src)[0] + "\n" +
  grab("letterTarget") + "\n" + grab("letterName") +
  "\nreturn { letterTarget, letterName };")();

// Steps from middle C, the way the cursor is measured: C4 is 0, B4 is 6.
const C4 = 0, B4 = 6, E4 = 2;

// Typing a line of letters from a cursor, the way the mode does it: each
// note is measured from the one before, a chord's from its top note.
function type(from, keys) {
  const out = [];
  let at = from;
  for (const k of keys.split(" ")) {
    const chord = k === k.toUpperCase();
    at = letters.letterTarget(k.toLowerCase(), at, chord);
    out.push(letters.letterName(at));
  }
  return out.join(" ");
}

test("a scale climbs and comes back down without an octave being said", () => {
  assert.equal(type(C4 - 1, "c d e f g a b c"), "C4 D4 E4 F4 G4 A4 B4 C5");
  assert.equal(type(7, "c b a g f e d c"), "C5 B4 A4 G4 F4 E4 D4 C4");
});

test("the nearest note of that name: a fourth up, a fifth down", () => {
  // From C, F is a fourth up rather than a fifth down, and G is a fourth
  // down rather than a fifth up.
  assert.equal(type(C4, "f"), "F4");
  assert.equal(type(C4, "g"), "G3");
  // The same letter again is the same note, not an octave away.
  assert.equal(type(C4, "c"), "C4");
});

test("the first letter is measured from the cursor", () => {
  // The treble staff's middle line, where a cursor sits by default.
  assert.equal(type(B4, "c"), "C5");
  assert.equal(type(E4, "c"), "C4");
  // Below middle C the octave numbers go on down.
  assert.equal(type(-10, "g"), "G2");
});

test("shift with a letter builds the chord from the bottom up", () => {
  assert.equal(type(C4 - 1, "c E G"), "C4 E4 G4");
  // The next of that name strictly above, so the same letter is an octave.
  assert.equal(type(C4 - 1, "c C"), "C4 C5");
  // And far enough above to be past a note the nearest rule would go under.
  assert.equal(type(C4 - 1, "c A"), "C4 A4");
});

test("N starts it and stops it, and Escape stops it too", () => {
  const key = grab("lettersKey");
  assert.match(src, /id: "letter-mode", menu: "letter-mode", keys: "n"/);
  assert.match(key, /k === "Escape" \|\| \(k === "n" && !e\.shiftKey\)/);
  assert.match(key, /setLetters\(false\)/);
});

test("every bare letter is the mode's while it is on", () => {
  const key = grab("lettersKey");
  // a to g write, r rests, and any other bare letter is kept from its
  // command — s, p and o would save, print and open in the middle of a tune.
  assert.match(key, /\/\^\[a-g\]\$\/i\.test\(k\)/);
  assert.match(key, /k === "r" && !e\.shiftKey/);
  assert.match(key, /!e\.shiftKey && \/\^\\p\{L\}\$\/u\.test\(k\)/);
  // Anything with a modifier is a command and goes past it.
  assert.match(key, /if \(e\.altKey \|\| e\.ctrlKey \|\| e\.metaKey\) return false;/);
});

test("the keys see the mode before the bindings do", () => {
  const keys = grab("setupKeys");
  const mode = keys.indexOf("state.letters && lettersKey(e)");
  assert.ok(mode > 0, "the keydown handler never asks the mode");
  assert.ok(mode < keys.indexOf("const bound = bindingFor(e)"),
            "the bindings are asked first, so the letters would still be commands");
});

test("a rest goes through the queue the notes do", () => {
  // Written straight away, a rest typed after a note can land before it.
  assert.match(grab("letterRest"), /playedNote\(null, false\)/);
  const write = grab("writePlayedNote");
  assert.match(write, /kind: rest \? "rest" : "note"/);
  assert.match(write, /midiIn\.chord = rest \? null : landed;/);
});

test("the piano and the letters are never both on", () => {
  assert.match(grab("setPiano"), /if \(state\.piano && state\.letters\) setLetters\(false\);/);
  assert.match(grab("setLetters"), /if \(state\.letters && state\.piano\) setPiano\(false\);/);
});

test("it is in the menu, says it is on, and is said in French", () => {
  assert.match(html, /data-action="letter-mode"/);
  assert.match(html, /id="letter-tick"/);
  assert.match(html, /id="letter-badge" hidden/);
  assert.ok(fr.includes('"Letter mode":'), "no French");
});

test("the letters and the cursor's name for its note read the clef alike", () => {
  // Two copies of one table: if they drift, the status line names one note
  // and the letter writes another.
  const table = /\{ treble: 2, bass: -10, alto: -4, tenor: -6 \}/;
  assert.match(grab("clefBottom"), table);
  assert.match(grab("pitchAtCursor"), table);
});
