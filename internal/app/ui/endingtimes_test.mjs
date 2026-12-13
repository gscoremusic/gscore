/*
 * endingtimes_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * An ending over the bars picked up, for any times through.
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

const numbers = new Function(grab("endingNumbers") + "\nreturn endingNumbers;")();

test("the times are read however they are typed", () => {
  for (const typed of ["1, 3, 5", "1. 3. 5.", "5 3 1", "1,3,5,3", " 1 ;3; 5 "]) {
    assert.deepEqual(numbers(typed), [1, 3, 5], typed);
  }
  assert.deepEqual(numbers("2. 4."), [2, 4]);
  // The label printed on a bracket comes back as its numbers.
  assert.deepEqual(numbers("1., 3., 5."), [1, 3, 5]);
});

test("what is not a time through is refused", () => {
  for (const typed of ["", "first", "0", "1, two", "1.5x"]) {
    assert.deepEqual(numbers(typed), [], typed);
  }
});

function span(selection, multi = []) {
  const state = { selection, multi };
  const body = grab("selectedBars") + "\n" + grab("endingSpan") + "\nreturn endingSpan;";
  return new Function("state", body)(state)(selection);
}

test("the bars picked up are the bracket's", () => {
  assert.deepEqual(span({ part: 0, measure: 4, bar: true, barTo: 7 }), { first: 4, last: 7 });
  assert.deepEqual(span({ part: 0, measure: 4, bar: true, barTo: 7,
                          bars: [{ part: 0, measure: 4 }, { part: 0, measure: 6 }] }),
                   { first: 4, last: 6 });
});

test("a bracket picked up keeps its bars", () => {
  assert.deepEqual(span({ part: 0, measure: 4, ending: { measure: 4, to: 6, text: "1." } }),
                   { first: 4, last: 6 });
});

test("a run of notes still gives the bars it lies in", () => {
  assert.deepEqual(span({ part: 0, measure: 2 }, [{ measure: 2 }, { measure: 3 }]),
                   { first: 2, last: 3 });
});

test("a double click on an ending opens it", () => {
  const start = src.indexOf('$("#canvas").addEventListener("dblclick"');
  const handler = src.slice(start, src.indexOf("\n  });", start));
  const at = handler.indexOf("endingAt(x, y)");
  assert.ok(at > 0, "the double click does not look for an ending");
  assert.match(handler.slice(at, at + 300), /selectEnding\(volta\);\s*await endingDialog\(\)/);
});

// "2 D.C." typed in the box: the time, and where to go after.
test("a direction typed beside the times is read as the direction", () => {
  const consts = src.match(/^const ENDING_JUMPS = \[[\s\S]*?^\];/m)[0];
  const fns = new Function(consts + "\n" + grab("endingJumpIn") + "\n" + grab("withoutJump") +
    "\nreturn [endingJumpIn, withoutJump];")();
  const [jumpIn, without] = fns;
  assert.equal(jumpIn("2 D.C."), "dc");
  assert.equal(jumpIn("2 dc"), "dc");
  assert.equal(jumpIn("2. D.S. al Coda"), "ds-coda");
  assert.equal(jumpIn("2 D.C. al Fine"), "dc-fine");
  assert.equal(jumpIn("1, 3, 5"), "");
  assert.deepEqual(numbers(without("2 D.C.")), [2]);
  assert.deepEqual(numbers(without("2. 4. D.S. al Coda")), [2, 4]);
});

test("the direction chosen is written on the bracket's last bar", () => {
  const body = grab("endingDialog");
  assert.match(body, /const \{ last \} = endingSpan\(sel\)/);
  assert.match(body, /measure: String\(last\), jump: want \|\| "none"/);
});
