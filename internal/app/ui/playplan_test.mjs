/*
 * playplan_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The playing plan, as its window holds it and as it is sent.
 *
 * The window counts bars from one, the way they are read, and the core
 * counts them from nought; a step is named by the staves that play and kept
 * by the ones that do not. The places those two meet are small, and each is
 * a place a plan could come back one bar or one staff out.
 */

import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const grab = (name) => {
  const m = src.match(new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("the editor has no " + name);
  return m[0];
};
const lift = (name, env = "") => new Function(env + grab(name) + "\nreturn " + name + ";")();

const planPayload = lift("planPayload");
const planStepFrom = lift("planStepFrom");
const planWithin = lift("planWithin");
const planLength = lift("planLength");

test("a plan is sent with bars and staves counted from nought", () => {
  const steps = [
    { name: " Melody ", first: 1, last: 12, times: 1, repeats: false, silent: new Set([4]) },
    { name: "Solo", first: 5, last: 8, times: 3, repeats: true, silent: new Set([6, 0, 2]) },
  ];
  const sent = planPayload(true, steps, [new Set([6, 5])]);
  assert.deepEqual(sent, {
    on: true,
    steps: [
      { name: "Melody", first: 0, last: 11, times: 1, mark: "", repeats: false, silent: [4] },
      { name: "Solo", first: 4, last: 7, times: 3, mark: "", repeats: true, silent: [0, 2, 6] },
    ],
    oneOf: [[5, 6]],
  });
});

test("a set with no choice in it is not sent", () => {
  const step = [{ name: "", first: 1, last: 2, times: 1, silent: new Set() }];
  assert.deepEqual(planPayload(false, step, [new Set(), new Set([3]), new Set([1, 2])]).oneOf, [[1, 2]]);
});

test("the first row of a new plan is the score as it is already played", () => {
  assert.deepEqual(planStepFrom(null, 12, true),
    { name: "", first: 1, last: 12, times: 1, repeats: true, silent: new Set() });
  assert.equal(planStepFrom(null, 12, false).repeats, false);
});

test("a new row is the row above it, with a name of its own to be given", () => {
  const above = { name: "Melody", first: 3, last: 9, times: 4, repeats: false, silent: new Set([1]) };
  const made = planStepFrom(above, 12, true);
  assert.deepEqual(made, { name: "", first: 3, last: 9, times: 1, repeats: false, mark: "", silent: new Set([1]) });
  // Its own ticks: unticking a staff in the new row leaves the old one be.
  made.silent.add(2);
  assert.deepEqual([...above.silent], [1]);
});

test("a number typed into the plan is held to what it can be", () => {
  assert.equal(planWithin("40", 1, 12, 5), 12);
  assert.equal(planWithin("0", 1, 12, 5), 1);
  assert.equal(planWithin("7", 1, 12, 5), 7);
  assert.equal(planWithin("2.6", 1, 12, 5), 3);
  // Nothing typed, or not a number: what was there stays.
  assert.equal(planWithin("abc", 1, 12, 5), 5);
  assert.equal(planWithin("", 1, 12, 5), 1);
});

test("how long a plan lasts is said in minutes once it is one", () => {
  assert.equal(planLength(56), "56 s");
  assert.equal(planLength(112), "1 min 52");
  assert.equal(planLength(125.4), "2 min 05");
});

// What is playing says which step it has reached. A step nobody plays in
// is half a minute of a cursor moving in silence, and was taken for the
// sound having failed.
const planStepLabel = lift("planStepLabel", "const t = (s) => s;\n");
const planStepPlays = lift("planStepPlays");
const heard = {
  steps: [
    { name: "Melody", silent: [4] },
    { name: "Drum solo", silent: [0, 1, 2, 3, 4], tacet: true },
    { name: "", silent: [0, 1] },
  ],
};

test("the step being played is named, and a silent one is called silent", () => {
  assert.equal(planStepLabel(heard, 1), "1/3 · Melody");
  assert.equal(planStepLabel(heard, 2), "2/3 · Drum solo — nobody plays");
  // A step nobody named goes by its number.
  assert.equal(planStepLabel(heard, 3), "3/3 · Step 3");
  // No plan, no label.
  assert.equal(planStepLabel(heard, 0), "");
  assert.equal(planStepLabel({}, 1), "");
});

test("a staff plays in a step unless the step silences it", () => {
  assert.equal(planStepPlays(heard, 1, 4), false);
  assert.equal(planStepPlays(heard, 1, 0), true);
  assert.equal(planStepPlays(heard, 3, 4), true);
  // With no plan every staff plays, and so does a cursor on no staff.
  assert.equal(planStepPlays({}, 0, 4), true);
  assert.equal(planStepPlays(heard, 1, null), true);
});

// Playing from a bar on a staff starts where that staff first plays it.
test("playing from a bar starts in the first step its staff is heard in", () => {
  const pb = {
    ...heard,
    events: [],
    measures: [
      { index: 0, start: 0, step: 1 }, { index: 1, start: 4, step: 1 },
      { index: 0, start: 8, step: 2 }, { index: 1, start: 12, step: 2 },
      { index: 0, start: 16, step: 3 }, { index: 1, start: 20, step: 3 },
    ],
  };
  const from = (part, measure) => new Function("pb", "state", "orderedSelection", "planStepPlays",
    grab("startOfSelection") + "\nreturn startOfSelection(pb);")(
    pb, { selection: { part, measure, ref: null }, multi: [] }, () => [], planStepPlays);
  // The fifth staff is silent until the third step.
  assert.equal(from(4, 1), 20);
  // The third plays from the first.
  assert.equal(from(2, 1), 4);
  // With no plan, the first time the bar comes round, as it always was.
  pb.steps = undefined;
  assert.equal(from(4, 1), 4);
});

// A form called out by its rehearsal marks.
const planForm = lift("planForm");
const planFormOf = lift("planFormOf");
const marks = [
  { name: "A", first: 0, last: 7 },
  { name: "B", first: 8, last: 15 },
  { name: "C", first: 16, last: 19 },
  { name: "Verse 2", first: 20, last: 27 },
];
const named = (read) => read.marks.map((m) => m.name);

test("a form is read however it is typed", () => {
  for (const said of ["A-B-B-A-C", "a-b-b-a-c", "A B B A C", "A, B, B, A, C", "A → B → B → A → C", " a – b — b | a / c "]) {
    const read = planForm(said, marks);
    assert.deepEqual(named(read), ["A", "B", "B", "A", "C"], said);
    assert.deepEqual(read.unknown, [], said);
  }
});

test("a mark of two words is one mark", () => {
  assert.deepEqual(named(planForm("A - Verse 2 - A", marks)), ["A", "Verse 2", "A"]);
  assert.deepEqual(named(planForm("verse 2, b", marks)), ["Verse 2", "B"]);
});

test("a mark the score has not got is said, and nothing is guessed", () => {
  const read = planForm("A-B-D-A-X", marks);
  assert.deepEqual(read.unknown, ["D", "X"]);
  assert.deepEqual(named(read), ["A", "B", "A"]);
  assert.deepEqual(planForm("", marks), { marks: [], unknown: [] });
});

test("a form brings the bars of each mark with it", () => {
  const read = planForm("B-A", marks);
  assert.deepEqual(read.marks, [marks[1], marks[0]]);
});

test("the steps spell their form where every one plays from a mark", () => {
  assert.equal(planFormOf([{ mark: "A" }, { mark: "B" }, { mark: "B" }, { mark: "A" }]), "A-B-B-A");
  assert.equal(planFormOf([{ mark: "A" }, { mark: "" }]), "");
  assert.equal(planFormOf([]), "");
});

test("a step is sent with the mark it plays from", () => {
  const sent = planPayload(true,
    [{ name: "", mark: "B", first: 9, last: 16, times: 1, silent: new Set() }], []);
  assert.equal(sent.steps[0].mark, "B");
  assert.equal(sent.steps[0].first, 8);
  // And a new row under it plays from the same mark.
  assert.equal(planStepFrom({ mark: "B", first: 9, last: 16, silent: new Set() }, 20, false).mark, "B");
});

test("the Play menu has the plan and its switch", () => {
  assert.match(src, /case "playing-plan": await playPlanDialog\(\); break;/);
  assert.match(src, /case "plan-follow": await planFollow\(\); break;/);
});
