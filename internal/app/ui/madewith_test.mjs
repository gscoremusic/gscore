/*
 * madewith_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Music shown on somebody else's page says where it came from.
 *
 * Every embed is the editor in player mode — a frame, embed.js, or music
 * written into the page — so the link is put there once and is under all
 * of them: in the player's bar, or in the corner where there is no bar.
 * Not in the editor itself, and not on gscore.music's own front page,
 * where it would be a link to the page it is on.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const html = readFileSync(new URL("./index.html", import.meta.url), "utf8");
const css = readFileSync(new URL("./style.css", import.meta.url), "utf8");
const i18n = readFileSync(new URL("./i18n.js", import.meta.url), "utf8");

const frontPageFrame = (() => {
  const m = src.match(/^function frontPageFrame\([\s\S]*?^\}/m);
  if (!m) throw new Error("no frontPageFrame");
  return new Function(m[0] + "; return frontPageFrame;")();
})();

// A window framed by a page at top, which cannot be read when it is
// another site's.
const framed = (top, self = { host: "gscore.music", pathname: "/app/" }) => {
  const w = { location: self };
  w.top = top === null ? w : {
    get location() {
      if (top.foreign) throw new Error("SecurityError");
      return top;
    },
  };
  return w;
};

test("the link goes to gscore.music, in a tab of its own", () => {
  const a = html.match(/<a id="made-with"[^>]*>([^<]*)<\/a>/);
  assert.ok(a, "index.html has no #made-with link");
  assert.match(a[0], /href="https:\/\/gscore\.music\/"/);
  assert.match(a[0], /target="_blank"/);
  assert.match(a[0], /rel="noopener"/);
  assert.equal(a[1], "Made with Gscore");
  assert.match(i18n, /"Made with Gscore": "Fait avec Gscore"/);
});

test("it is shown in player mode only", () => {
  assert.match(css, /^#made-with \{ display: none; \}/m);
  assert.match(css, /body\.player #made-with \{\s*display: block;/);
  // With no bar to stand in, it goes to the corner.
  assert.match(css, /body\.player\.bare #made-with \{[^}]*bottom:/);
});

test("on another site's page it stays", () => {
  assert.equal(frontPageFrame(framed({ foreign: true })), false);
  assert.equal(frontPageFrame(framed({ host: "example.org", pathname: "/" })), false);
});

test("opened on its own, with nothing round it, it stays", () => {
  assert.equal(frontPageFrame(framed(null)), false);
});

test("on gscore.music's front page it goes, and nowhere else there", () => {
  assert.equal(frontPageFrame(framed({ host: "gscore.music", pathname: "/" })), true);
  assert.equal(frontPageFrame(framed({ host: "gscore.music", pathname: "/index.html" })), true);
  // The embedding guide shows what an embed looks like, link and all.
  assert.equal(frontPageFrame(framed({ host: "gscore.music", pathname: "/embed.html" })), false);
});
