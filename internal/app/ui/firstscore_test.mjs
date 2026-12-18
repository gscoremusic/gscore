/*
 * firstscore_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Help ▸ Write your first score: the guide somebody new is met with.
 *
 * It says "done" from the score alone, so what is tested here is that a
 * score written the way each step says is found done at that step and not
 * before, and that everything a step names — a key, a menu entry, a word on
 * a button — is really there to be pressed.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const read = (name) => readFileSync(new URL("./" + name, import.meta.url), "utf8");
const src = read("firstscore.js");
const app = appSource();
const html = read("index.html");
const i18n = read("i18n.js");

// The guide without a page: everything in it that is not the panel.
const guide = new Function("t", src.slice(0, src.indexOf("\n// Another tab took the guide on")) +
  `\nreturn { FIRST_SCORE, FIRST_SCORE_STEPS, FIRST_SCORE_WORDS, FIRST_SCORE_NOTES,
    firstScoreBar, firstScoreRead, firstScoreIs, firstScoreKeys, firstScoreSay, firstScoreWords,
    firstScoreStep, firstScoreCookie, firstScoreCookieSays };`)((s) => s);
const steps = guide.FIRST_SCORE_STEPS;
const step = (id) => steps.find((s) => s.id === id);

/* ---------- a score, written a stage at a time ---------- */

// A note as /api/contents says one: n("Db4 F4 Bb4", 1), n("r", 4).
const midi = (p) => {
  const m = p.match(/^([A-G])(b|#)?(\d)$/);
  return (Number(m[3]) + 1) * 12 + { C: 0, D: 2, E: 4, F: 5, G: 7, A: 9, B: 11 }[m[1]] +
    (m[2] === "b" ? -1 : m[2] === "#" ? 1 : 0);
};
const n = (pitches, length, more = {}) => {
  if (pitches === "r") return { pitch: "", length, rest: true, ...more };
  const [first, ...rest] = pitches.split(" ");
  const note = { pitch: first, length, midi: midi(first), ...more };
  if (rest.length) {
    note.chord = rest;
    note.chordMidi = rest.map(midi);
  }
  return note;
};
const octave = () => n("Bb1 Bb2", 4);
const leftBar = () => [octave(), n("F2", 4), octave(), n("F2", 4)];

// What the editor and the server say of the score at each stage of the
// guide, in the order the stages are reached.
function stages() {
  const part = (clef, notes, key = "♮ major") => ({ clef, notes, key });
  const brace = [{ symbol: "brace", first: 0, last: 1 }];
  const out = {};
  const count = (bars) => bars.flat().length;
  const say = (info, right, left, numbers) => ({
    info,
    contents: {
      staves: [right, left].filter(Boolean).map((bars, i) => ({
        bars, measures: bars.map((_, m) => ({ number: (numbers && i === 0 ? numbers[m] : m + 1) })),
      })),
    },
  });
  const piano = (right, left, key, title = true) => ({
    title: title ? "Black and Tan Fantasy" : "", composer: title ? "Bub Miley and Duke Ellington" : "",
    groups: brace,
    parts: [part("treble", count(right), key), part("bass", count(left), key)],
  });
  const flats = "5♭ major";

  // Gscore as it starts: one staff with a bar of rest on it.
  out.launch = say({ title: "", parts: [part("treble", 1)], pristine: true }, [[n("r", 1)]]);
  out.fresh = say({ title: "", parts: [part("treble", 0)] }, [[]]);
  out.staves = say(piano([[]], [[]], "♮ major", false), [[]], [[]]);
  out.named = say(piano([[]], [[]], "♮ major"), [[]], [[]]);
  out.keyed = say(piano([[]], [[]], flats), [[]], [[]]);
  const f = [n("F4", 4)];
  out.note = say(piano([f], [[]], flats), [f], [[]]);
  const rest = [n("r", 4)];
  out.upbeat = say(piano([f], [rest], flats), [f], [rest]);
  const one = [n("Db4 F4 Bb4", 1)];
  out.bottom = say(piano([f, [n("Db4", 1)]], [rest], flats), [f, [n("Db4", 1)]], [rest, []], [0, 1]);
  out.chord = say(piano([f, one], [rest], flats), [f, one], [rest, []], [0, 1]);
  const two = [n("Db4 F4", 2), n("r", 4), n("Db4 F4", 4)];
  out.rhythm = say(piano([f, one, two], [rest], flats), [f, one, two], [rest, [], []], [0, 1, 2]);
  const three = [n("F4 Bb4 Db5", 1)];
  const right = [f, one, two, three];
  out.right = say(piano(right, [rest], flats), right, [rest, [], [], []], [0, 1, 2, 3]);
  const l1 = [rest, leftBar(), [], []];
  out.left = say(piano(right, l1, flats), right, l1, [0, 1, 2, 3]);
  const l3 = [rest, leftBar(), leftBar(), leftBar()];
  out.copied = say(piano(right, l3, flats), right, l3, [0, 1, 2, 3]);
  const marked = [[n("F4", 4, { dynamic: "f", slurStart: true })], one,
    [n("Db4 F4", 2, { slurStop: true }), n("r", 4), n("Db4 F4", 4)], three];
  out.marked = say(piano(marked, l3, flats), marked, l3, [0, 1, 2, 3]);
  return out;
}
const at = (stage, ui) => guide.firstScoreRead(stage.info, stage.contents, ui || {});

test("the four bars are the opening of Black and Tan Fantasy", () => {
  assert.deepEqual(guide.FIRST_SCORE.right,
    [["F4/4"], ["Db4+F4+Bb4/1"], ["Db4+F4/2", "r/4", "Db4+F4/4"], ["F4+Bb4+Db5/1"]]);
  assert.deepEqual(guide.FIRST_SCORE.left[0], ["r/4"]);
  for (const bar of guide.FIRST_SCORE.left.slice(1)) {
    assert.deepEqual(bar, ["Bb1+Bb2/4", "F2/4", "Bb1+Bb2/4", "F2/4"]);
  }
  // Every bar after the upbeat is a whole bar of 4/4, in both hands.
  const beats = (bar) => bar.reduce((sum, w) => sum + 4 / Number(w.split("/")[1]), 0);
  assert.equal(beats(guide.FIRST_SCORE.right[0]), 1);
  for (const hand of [guide.FIRST_SCORE.right, guide.FIRST_SCORE.left]) {
    assert.equal(hand.length, 4);
    for (const bar of hand.slice(1)) assert.equal(beats(bar), 4);
  }
});

test("a bar is read back in the guide's own words", () => {
  assert.deepEqual(guide.firstScoreBar([n("Db4 F4", 2), n("r", 4), n("Db4 F4", 4)]),
    ["Db4+F4/2", "r/4", "Db4+F4/4"]);
  // Built from the top down it is the same chord.
  assert.deepEqual(guide.firstScoreBar([n("Bb4 F4 Db4", 1)]), ["Db4+F4+Bb4/1"]);
  assert.deepEqual(guide.firstScoreBar([{ ...n("F4", 4), dots: 1 }]), ["F4/4."]);
  assert.deepEqual(guide.firstScoreBar(undefined), []);
});

test("each step is done when the score says so, and not before", () => {
  const s = stages();
  // The stage before a step, the stage after it, and whatever of the
  // window the step also asks about.
  const walk = [
    ["new", s.launch, s.fresh],
    ["piano", s.fresh, s.staves],
    ["title", s.staves, s.named],
    ["key", s.named, s.keyed],
    ["note", s.keyed, s.note],
    ["pickup", s.note, s.upbeat],
    ["chord", s.upbeat, s.chord],
    ["rhythm", s.chord, s.rhythm],
    ["last", s.rhythm, s.right],
    ["left", s.right, s.left],
    ["copy", s.left, s.copied],
    ["marks", s.copied, s.marked],
  ];
  for (const [id, before, after] of walk) {
    assert.equal(step(id).done(at(before)), false, `${id} is done before it is begun`);
    assert.equal(step(id).done(at(after)), true, `${id} is not done once it is`);
    // And everything it asked for is ticked.
    for (const todo of step(id).todos) {
      if (todo.ok) assert.equal(todo.ok(at(after)), true, `${id}: "${todo.say}" is left unticked`);
    }
  }
  // Every step between the first card and the last is in that walk, or is
  // the one that is listened to.
  const walked = new Set(walk.map((w) => w[0]).concat("play"));
  for (const st of steps) {
    if (!st.start && !st.end) assert.ok(walked.has(st.id), `nothing checks the step ${st.id}`);
  }
  assert.equal(step("play").done(at(s.marked, { played: false })), false);
  assert.equal(step("play").done(at(s.marked, { played: true })), true);
});

test("the score gscore starts on is not a new score, and File ▸ New makes one", () => {
  const s = stages();
  assert.equal(guide.firstScoreIs.blank(at(s.launch)), false);
  assert.equal(guide.firstScoreIs.blank(at(s.fresh)), true);
  assert.equal(guide.firstScoreIs.blank(at(s.staves)), false);
});

test("the things to do are ticked one at a time, in order", () => {
  const s = stages();
  const ticks = (id, stage, ui) => step(id).todos.map((todo) => (todo.ok ? todo.ok(at(stage, ui)) : null));

  // A chord goes in from the bottom up, in the bar the cursor was put in.
  const upbeatBar = { part: 0, measure: 0 }, barOne = { part: 0, measure: 1 };
  assert.deepEqual(ticks("chord", s.upbeat, { sel: upbeatBar, tool: { duration: "quarter" } }),
    [false, false, false, false, false]);
  assert.deepEqual(ticks("chord", s.upbeat, { sel: barOne, tool: { duration: "quarter" } }),
    [true, false, false, false, false]);
  assert.deepEqual(ticks("chord", s.upbeat, { sel: barOne, tool: { duration: "whole" } }),
    [true, true, false, false, false]);
  assert.deepEqual(ticks("chord", s.bottom, { sel: barOne, tool: { duration: "whole" } }),
    [true, true, true, false, false]);
  assert.deepEqual(ticks("chord", s.chord, {}), [true, true, true, true, true]);

  // The window a step opens is followed through it.
  const setup = (ui) => ticks("piano", s.fresh, ui);
  assert.deepEqual(setup({ open: "" }), [false, false, false, false]);
  assert.deepEqual(setup({ open: "score-setup", filter: "", chosen: 0 }), [true, false, false, false]);
  assert.deepEqual(setup({ open: "score-setup", filter: "pia", chosen: 0 }), [true, true, false, false]);
  assert.deepEqual(setup({ open: "score-setup", filter: "piano", chosen: 1 }), [true, true, true, false]);

  // The first note: the cursor has to be walked to the F.
  const note = (ui) => ticks("note", s.keyed, ui);
  const there = { part: 0, measure: 0 };
  assert.deepEqual(note({ sel: there, tool: { duration: "quarter", dots: 0 }, cursor: "B4" }), [true, true, false, false]);
  assert.deepEqual(note({ sel: there, tool: { duration: "quarter", dots: 0 }, cursor: "F4" }), [true, true, true, false]);
  assert.deepEqual(note({ sel: { part: 1, measure: 0 }, tool: { duration: "half" }, cursor: "F4" }), [false, false, true, false]);
});

test("the ring is round the next thing to click", () => {
  const s = stages();
  const ring = (id, stage, ui) => step(id).ring(at(stage, ui));
  // Through the score setup window.
  assert.deepEqual(ring("piano", s.fresh, { open: "" }), { menu: "score-setup" });
  assert.deepEqual(ring("piano", s.fresh, { open: "score-setup", filter: "", chosen: 0 }), { el: "#setup-filter" });
  assert.equal(ring("piano", s.fresh, { open: "score-setup", filter: "piano", picked: "", chosen: 0 }).or, "#setup-pick");
  assert.deepEqual(ring("piano", s.fresh, { open: "score-setup", filter: "piano", picked: "keyboard.piano", chosen: 0 }),
    { el: "#setup-add" });
  assert.deepEqual(ring("piano", s.fresh, { open: "score-setup", filter: "piano", chosen: 1 }), { el: "#setup-apply" });
  // The key: the menu, the slider, the button.
  assert.deepEqual(ring("key", s.named, { open: "" }), { menu: "set-key" });
  assert.deepEqual(ring("key", s.named, { open: "keysig", slider: 0 }), { el: "#keysig-slider" });
  assert.equal(ring("key", s.named, { open: "keysig", slider: -5 }).el, '#keysig button[value="ok"]');
  // The left hand starts with a click in its own staff.
  assert.deepEqual(ring("left", s.right, { sel: { part: 0, measure: 4 } }), { bar: [1, 1] });
  assert.equal(ring("left", s.right, { sel: { part: 1, measure: 1 } }), null);
  // Copying: the band over the bar, then the bar it is pasted into.
  assert.deepEqual(ring("copy", s.left, { sel: { part: 1, measure: 2 } }), { band: 1 });
  assert.deepEqual(ring("copy", s.left, { sel: { part: 0, measure: 2 } }), { bar: [1, 1] });
  assert.deepEqual(ring("copy", s.left, { sel: { part: 1, measure: 1, bar: true }, pickedUp: true }), { bar: [1, 2] });
  assert.equal(ring("copy", s.left, { sel: { part: 1, measure: 2 }, pickedUp: true }), null);
  // The marks: the note, the menu, the chord the slur ends on.
  assert.deepEqual(ring("marks", s.copied, { sel: null, multi: 0 }), { note: [0, 0, 0] });
  assert.deepEqual(ring("marks", s.copied, { sel: { part: 0, measure: 0, picked: true }, multi: 0 }), { menu: "dyn-f" });
});

// With Bar ▸ Keep bars to the meter off, a note is written in the bar the
// cursor is in however full that bar is: the whole note of bar one went
// into the upbeat. So every step that begins a bar sends the cursor there
// first, and rings the bar until it is.
test("a step that begins a bar puts the cursor in it first", () => {
  const s = stages();
  const begins = [["chord", s.upbeat, 0, 1], ["rhythm", s.chord, 0, 2],
    ["last", s.rhythm, 0, 3], ["left", s.right, 1, 1]];
  for (const [id, stage, part, measure] of begins) {
    const before = { sel: { part, measure: measure - 1 } };
    const there = { sel: { part, measure } };
    assert.deepEqual(step(id).ring(at(stage, before)), { bar: [part, measure] },
      `${id} does not ring the bar it is written in`);
    assert.equal(step(id).ring(at(stage, there)), null, `${id} still rings the bar the cursor is in`);
    assert.equal(step(id).todos[0].ok(at(stage, before)), false, `${id} takes the bar before for its own`);
    assert.equal(step(id).todos[0].ok(at(stage, there)), true);
    assert.match(step(id).todos[0].say, /^Click in /);
  }
  // The second paste has a bar of its own to go in.
  const one = stages().copied;
  one.contents.staves[1].bars[3] = [];
  assert.deepEqual(step("copy").ring(at(one, { sel: { part: 1, measure: 2 } })), { bar: [1, 3] });
  assert.equal(step("copy").ring(at(one, { sel: { part: 1, measure: 3 } })), null);
  assert.match(step("copy").todos[3].say, /^Click in the bar after that one/);
});

// An upbeat is written down nowhere. With two staves it shows as the rest
// the other staff is given; with one — the piano step skipped — nothing in
// the score says the bar was made an upbeat, and the guide sat on the step
// with it done. The editor was asked and said yes, and that is taken.
test("an upbeat on a score with one staff is taken from the editor's answer", () => {
  const one = {
    info: { title: "", parts: [{ clef: "treble", notes: 1, key: "5♭ major" }] },
    contents: { staves: [{ bars: [[n("F4", 4)]], measures: [{ number: 1 }] }] },
  };
  const pickup = step("pickup");
  assert.equal(pickup.done(at(one, {})), false);
  assert.equal(pickup.done(at(one, { did: {} })), false);
  assert.equal(pickup.done(at(one, { did: { "/api/pickup": true } })), true);
  assert.deepEqual(pickup.todos.map((todo) => todo.ok(at(one, { did: { "/api/pickup": true } }))), [true, true]);
  // The answer is heard where every change goes through.
  const hears = src.slice(src.indexOf("function firstScoreHears("));
  assert.match(hears, /firstScore\.did\[at\] = true;/);
  assert.match(hears, /res\.clone\(\)\.text\(\)/);
  assert.match(hears, /window\.fetch = \(input, init\) => \{\s*const answer = fetchAsBefore\(input, init\);/);
  assert.match(hears, /return answer;/);
  // And the steps for the left hand say what they are missing.
  for (const id of ["left", "copy"]) {
    assert.equal(step(id).note(at(one, {})), guide.FIRST_SCORE_NOTES.oneStaff);
    assert.equal(step(id).note(at(stages().right, {})), "");
  }
});

// "Move the cursor to D4" is no help to somebody who does not know where
// D4 is written. Every thing to do that names a pitch says which, and the
// ring goes round that place on the staff.
test("a pitch to move the cursor to is ringed on the staff", () => {
  // Where each pitch of the piece is written, counted from the bottom line
  // as the cursor counts: the numbers the editor's own cursor showed.
  const treble = { F4: 1, D4: -1, B4: 4, D5: 6, E4: 0, C4: -2 };
  for (const [p, want] of Object.entries(treble)) assert.equal(guide.firstScoreStep(p, "treble"), want, p);
  const bass = { B1: -5, B2: 2, F2: -1, G2: 0 };
  for (const [p, want] of Object.entries(bass)) assert.equal(guide.firstScoreStep(p, "bass"), want, p);
  assert.equal(guide.firstScoreStep("H4", "treble"), null);
  // The same count pitchAtCursor makes the other way round.
  assert.match(app, /const bottom = \{ treble: 2, bass: -10, alto: -4, tenor: -6 \}\[p\?\.clef\] \?\? 2;/);

  // One pitch to a thing to do, and it is the pitch the words name.
  let pitched = 0;
  for (const st of steps) {
    for (const todo of st.todos) {
      const named = [...todo.say.matchAll(/<b>([A-G]\d)<\/b>/g)].map((m) => m[1]);
      if (!todo.pitch) {
        assert.deepEqual(named, [], `"${todo.say}" names a pitch and rings none`);
        continue;
      }
      pitched++;
      assert.ok(st.cursor, `${st.id} rings a pitch and does not say where the cursor is`);
      assert.ok(named.length <= 1, `"${todo.say}" names two pitches: only one can be ringed`);
      if (named.length) assert.equal(named[0], todo.pitch, todo.say);
    }
  }
  assert.ok(pitched >= 16, `only ${pitched} things to do ring a pitch`);

  // The ring goes there when there is nothing to click, and the panel says
  // how far away the cursor is.
  const draw = src.slice(src.indexOf("function firstScoreDraw("), src.indexOf("function firstScoreTick("));
  assert.match(draw, /if \(!want && pitch\) want = \{ pitch \};/);
  assert.match(draw, /firstScoreAway\(pitch\)/);
  const spot = src.slice(src.indexOf("function firstScoreSpot("), src.indexOf("function firstScoreRing("));
  assert.match(spot, /firstScoreStep\(want\.pitch/);
  assert.match(spot, /h\.staffTop \+ staffHeightOf\(h\) - step \/ 2/);
});

/* ---------- what the steps name is there to be pressed ---------- */

const tokens = (s) => [...s.matchAll(/\{(k|m|l):([^}]+)\}|\{(\w+)\}/g)].map((m) => m[0]).sort();

test("every key, menu entry and button a step names exists", () => {
  const keys = new Set([...app.matchAll(/\{ id: "([a-z0-9-]+)"/g)].map((m) => m[1]));
  const actions = new Set([...html.matchAll(/data-action="([a-z0-9-]+)"/g)].map((m) => m[1]));
  const page = (html + app).replace(/\s+/g, " ");
  for (const words of guide.firstScoreWords()) {
    for (const [, kind, name] of words.matchAll(/\{(k|m|l):([^}]+)\}/g)) {
      if (kind === "k") assert.ok(keys.has(name), `no key is called ${name}: "${words}"`);
      if (kind === "m") assert.ok(actions.has(name), `no menu entry does ${name}: "${words}"`);
      // The name of the key comes from the server, built from its two notes.
      if (kind === "l" && name !== "D♭ major or B♭ minor") {
        assert.ok(page.includes(">" + name + "<") || page.includes('data-label="' + name + '"'),
          `nothing on the page is labelled ${name}: "${words}"`);
      }
    }
  }
  // And every dialog a step waits for.
  for (const id of ["score-setup", "keysig", "pickup"]) {
    assert.ok(html.includes(`<dialog id="${id}"`), `there is no ${id} window`);
    assert.ok(src.includes(`"${id}"`), `no step waits for ${id}`);
  }
  for (const sel of ["setup-filter", "setup-pick", "setup-add", "setup-apply", "keysig-slider", "play-btn"]) {
    assert.ok(html.includes(`id="${sel}"`), `the page has no #${sel}`);
    assert.ok(src.includes("#" + sel), `no step points at #${sel}`);
  }
});

test("every word of it has its French, with the same things named", () => {
  const table = new Function(i18n + "\nreturn MESSAGES.fr;")();
  for (const words of guide.firstScoreWords()) {
    const fr = table[words];
    assert.ok(fr, `no French for "${words}"`);
    assert.deepEqual(tokens(fr), tokens(words), `the French names other things: "${fr}"`);
  }
  assert.ok(table["Write your first score…"], "the menu entry has no French");
});

test("a keystroke is said as the keys to press", () => {
  const k = guide.firstScoreKeys;
  assert.equal(k("Space", true), "<kbd>Space</kbd>");
  assert.equal(k("1", false), "<kbd>1</kbd>");
  assert.equal(k("ArrowUp", true), "<kbd>↑</kbd>");
  assert.equal(k("Shift+ArrowUp", true), "<kbd>⇧</kbd>+<kbd>↑</kbd>");
  assert.equal(k("Mod+c", true), "<kbd>⌘</kbd>+<kbd>C</kbd>");
  assert.equal(k("Mod+c", false), "<kbd>Ctrl</kbd>+<kbd>C</kbd>");
  // Command and Space belong to the system on a Mac; Control does it there.
  assert.equal(k("Mod+Space", true), "<kbd>Ctrl</kbd>+<kbd>Space</kbd>");
  assert.equal(k("Mod+Space", false), "<kbd>Ctrl</kbd>+<kbd>Space</kbd>");
  // A capital is shift and the letter: the slur is not the key that saves.
  assert.equal(k("S", true), "<kbd>⇧</kbd>+<kbd>S</kbd>");
  assert.equal(k("Mod++", false), "<kbd>Ctrl</kbd>+<kbd>+</kbd>");
  // Either Control or Command is the key, wherever it is pressed.
  assert.match(app, /if \(e\.ctrlKey \|\| e\.metaKey\) parts\.push\("Mod"\)/);
});

test("a sentence is filled in with what it names", () => {
  const fill = {
    key: (id) => `[${id}]`, menu: (a) => `<${a}>`, label: (w) => w.toUpperCase(),
    now: "F4", length: "Whole note",
  };
  assert.equal(guide.firstScoreSay("Press {k:write-note}.", fill), "Press [write-note].");
  assert.equal(guide.firstScoreSay("Choose {m:score-setup}.", fill), "Choose <score-setup>.");
  assert.equal(guide.firstScoreSay("Press {l:Add →}.", fill), "Press <b>ADD →</b>.");
  assert.equal(guide.firstScoreSay(guide.FIRST_SCORE_WORDS.cursor, fill),
    "The cursor is on <b>F4</b>. Length: <b>Whole note</b>.");
  // What it has no answer for is left as it was written.
  assert.equal(guide.firstScoreSay("Step {n} of {total}", fill), "Step {n} of {total}");
});

/* ---------- where it is wired in ---------- */

test("it is on the Help menu, comes up at the start, and can be told not to", () => {
  assert.match(html, /data-menu="help"[\s\S]*?data-action="first-score"><span>Write your first score…<\/span>/);
  // After the editor, all of it: the guide calls into the editor and is
  // looked for by it once it has started.
  const scripts = [...html.matchAll(/<script src="([a-z-]+\.js)"><\/script>/g)].map((m) => m[1]);
  const lastOfTheEditor = Math.max(...scripts.map((f, i) => (/^app(-[a-z]+)?\.js$/.test(f) ? i : -1)));
  assert.equal(scripts[lastOfTheEditor + 1], "firstscore.js",
    "the guide is not loaded straight after the editor");
  assert.match(app, /case "first-score": firstScoreStart\(\); break;/);
  assert.match(app, /"first-score": '<path/);
  // After the score is on the screen, which is what it looks at.
  assert.match(app, /await startTab\(\);[\s\S]{0,300}firstScoreBoot\(\);/);
  assert.match(app, /state\.firstScore = kept\.firstScore !== false;/);

  const boot = src.slice(src.indexOf("function firstScoreBoot("));
  // Not over a score somebody opened, nor in a page that only plays one.
  assert.match(boot, /if \(state\.player \|\| state\.readOnly\) return;/);
  assert.match(boot, /if \(!firstScoreShownAtStart\(\) \|\| !info\.pristine \|\| tabSession\) return;/);
  // The box is kept with the settings, and in a cookie where there are none.
  const keep = src.slice(src.indexOf("async function firstScoreShowAtStart("), src.indexOf("function firstScoreStart("));
  assert.match(keep, /\/api\/settings\?firstScore=/);
  assert.match(keep, /document\.cookie = firstScoreCookie\(show, location\.pathname, location\.protocol === "https:"\)/);
  assert.equal(guide.FIRST_SCORE_WORDS.off, "Do not show this when Gscore starts");
});

// The editor on a web site is the whole program in the browser, with no
// settings file: what it is told is gone when the page is. The box is kept
// there in a cookie.
test("on a web page the box is remembered in a cookie", () => {
  const off = guide.firstScoreCookie(false, "/gscore/app/index.html", true);
  assert.equal(off, "gscore_firstscore=off; Max-Age=31536000; Path=/gscore/app/; SameSite=Lax; Secure");
  assert.equal(guide.firstScoreCookie(true, "/", false),
    "gscore_firstscore=on; Max-Age=31536000; Path=/; SameSite=Lax");
  // Served from a folder, the address may name the folder and no file.
  assert.match(guide.firstScoreCookie(false, "/app/", false), /; Path=\/app\/;/);
  assert.match(guide.firstScoreCookie(false, "", false), /; Path=\/;/);

  // Read back out of whatever else the site keeps.
  assert.equal(guide.firstScoreCookieSays("theme=dark; gscore_firstscore=off; lang=fr"), "off");
  assert.equal(guide.firstScoreCookieSays("gscore_firstscore=on"), "on");
  assert.equal(guide.firstScoreCookieSays("theme=dark"), "");
  assert.equal(guide.firstScoreCookieSays(""), "");
  assert.equal(guide.firstScoreCookieSays("not_gscore_firstscore=off"), "");

  // Asked at the start, before the settings are, and written again on every
  // visit while it says off: a browser keeps a cookie a page wrote for less
  // time than the page asks.
  const shown = src.slice(src.indexOf("function firstScoreShownAtStart("), src.indexOf("async function firstScoreShowAtStart("));
  assert.match(shown, /firstScoreCookieSays\(document\.cookie\) === "off"\) return false;/);
  const boot = src.slice(src.indexOf("function firstScoreBoot("));
  assert.match(boot, /=== "off"\) \{\s*document\.cookie = firstScoreCookie\(false,/);
  // And the site's build carries the guide: every file of the interface is
  // copied, and the page's scripts are the page's.
  const build = readFileSync(new URL("../../../web/build.sh", import.meta.url), "utf8");
  assert.match(build, /for f in "\$root"\/internal\/app\/ui\/\*; do/);
});

// The guide teaches the keyboard and the menus, which the phone layout has
// none of: it does not come up there, and going to the phone puts it away
// with its step kept for the desktop.
test("on a phone the guide does not come up", () => {
  const boot = src.slice(src.indexOf("function firstScoreBoot("));
  const phone = boot.indexOf("onPhone()) return;");
  assert.ok(phone > 0, "the guide's start does not ask about the phone");
  // Before what was kept is read, so a guide left on the desktop is not
  // opened over the phone either, nor thrown away.
  assert.ok(phone < boot.indexOf("firstScoreKept()"));
  assert.ok(phone < boot.indexOf("firstScoreOpen("));

  const player = read("app-player.js");
  const layout = player.slice(player.indexOf("function setPhoneLayout("), player.indexOf("function onPhone("));
  assert.match(layout, /if \(on && !was\) \{[\s\S]*?firstScore\.open\) firstScoreClose\(true\);/);
});

test("a button pressed in the panel gives the keyboard back", () => {
  // Space writes a note. With Next still holding the keyboard, the next
  // press of Space would be Next again.
  const build = src.slice(src.indexOf("function firstScoreBuild("), src.indexOf("function firstScoreDrags("));
  assert.match(build, /a\.blur\(\)/);
  assert.equal((build.match(/letGo\(\);/g) || []).length, 3);
});
