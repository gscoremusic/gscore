/*
 * settingstabs_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The settings window, a page to each part of the program.
 *
 * What is easy to lose here is a setting: a page added without a tab, a box
 * left outside every page and so never shown, or a button naming a command
 * nobody handles. Each of those is a setting that is in the file and cannot
 * be reached, which looks exactly like a setting that works.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const html = readFileSync(new URL("./index.html", import.meta.url), "utf8");
const dialog = html.slice(html.indexOf('<dialog id="settings">'),
  html.indexOf("</dialog>", html.indexOf('<dialog id="settings">')));

function grab(name) {
  const m = src.match(
    new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("app.js has no " + name);
  return m[0];
}

const all = (re) => [...dialog.matchAll(re)].map((m) => m[1]);
const tabs = all(/role="tab" data-page="([a-z]+)"/g);
const pages = all(/<section class="settings-page" data-page="([a-z]+)"/g);

test("every page has a tab and every tab a page", () => {
  assert.ok(tabs.length >= 4, `${tabs.length} tabs`);
  assert.deepEqual(tabs, pages, "the tabs and the pages are not the same list");
  assert.equal(tabs[0], "general", "the window does not open on General");
});

test("each tab is drawn with a drawing the menus have", () => {
  for (const name of all(/data-drawing="([a-z-]+)"/g)) {
    assert.ok(new RegExp(`^\\s*"${name}":`, "m").test(src),
      `there is no drawing called ${name}`);
  }
});

// A box outside every page is never on the screen.
test("every setting is on a page", () => {
  const first = dialog.indexOf('<section class="settings-page"');
  const last = dialog.lastIndexOf("</section>");
  for (const m of dialog.matchAll(/id="(setting-[a-z-]+)"/g)) {
    assert.ok(m.index > first && m.index < last, `${m[1]} is on no page`);
  }
});

// hidden already says a part of the window does not apply here (no tabs, no
// assistant). Turning pages with it as well would bring those back.
test("the pages are turned by a class, not by hidden", () => {
  const fn = grab("showSettingsPage");
  assert.match(fn, /classList\.toggle\("shown"/);
  assert.doesNotMatch(fn, /\.hidden\s*=/);
});

test("the buttons open the commands the menus run", () => {
  const names = all(/data-setting-action="([a-z-]+)"/g);
  assert.ok(names.length > 0);
  for (const name of names) {
    assert.ok(src.includes(`case "${name}":`), `nothing handles ${name}`);
    assert.ok(html.includes(`data-action="${name}"`),
      `${name} is on no menu, so this is not the same command as a menu's`);
  }
  assert.match(grab("settingsTabs"), /action\(b\.dataset\.settingAction\)/);
});

// The settings also on a menu change through the menu's own calls, so the
// menu's tick and the box cannot disagree.
test("a setting also on a menu is changed the way the menu changes it", () => {
  const fn = grab("settingsDialog");
  for (const call of ["setTrackBarlines(", "showReviews(", "setUIScale(", "firstScoreShowAtStart("]) {
    assert.ok(fn.includes(call), `the settings do not call ${call}…)`);
  }
});
