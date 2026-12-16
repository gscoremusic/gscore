/*
 * versions_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The versions a file keeps of its score, as the page has them.
 *
 * Two promises are easy to break without anything looking wrong. Save asks
 * nothing: the note is asked for by a command of its own, and a save that
 * grew a question would still save. And turning the history off says what
 * that loses, under the box, at the moment it is turned off: a warning
 * nobody sees is the same file with nothing to go back to.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appFiles, appSource } from "./appsource.mjs";

const src = appSource();
const html = readFileSync(new URL("./index.html", import.meta.url), "utf8");
const i18n = readFileSync(new URL("./i18n.js", import.meta.url), "utf8");

function grab(name) {
  const m = src.match(
    new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("the editor has no " + name);
  return m[0];
}

// What is between a case and its break.
function handler(name) {
  const at = src.indexOf(`case "${name}":`);
  assert.ok(at >= 0, `nothing handles ${name}`);
  return src.slice(at, src.indexOf("break;", at));
}

test("the piece is loaded", () => {
  assert.ok(appFiles().includes("app-versions.js"));
});

test("the history box is beside the PDF one, with its warning under it", () => {
  const pdf = html.indexOf('id="setting-score-pdf"');
  const history = html.indexOf('id="setting-score-history"');
  const warning = html.indexOf('id="setting-score-history-warning"');
  const autosave = html.indexOf('id="setting-autosave"');
  assert.ok(pdf > 0 && history > pdf && warning > history && autosave > warning,
    "PDF, git bundle, its warning and autosave are not in that order");
  // One page of the settings holds them all.
  const page = html.lastIndexOf('<section class="settings-page"', pdf);
  assert.equal(html.lastIndexOf('<section class="settings-page"', autosave), page);
  // Hidden until the box is unticked; said in red where it is not.
  assert.match(html, /<p class="small settings-warning" id="setting-score-history-warning" hidden>/);
  assert.match(html.slice(warning, warning + 400), /cannot keep track of the history/);
});

test("the history is kept unless it is turned off", () => {
  const fn = grab("settingsDialog");
  assert.match(fn, /history\.checked = now\.scoreHistory !== false/);
  // Unticking shows the warning there and then.
  assert.match(fn, /"#setting-score-history-warning"\)\.hidden = history\.checked/);
  // Autosave keeps its copies on this computer and not in the file, so
  // the box says nothing about it.
  assert.doesNotMatch(fn, /autosave\.disabled/);
  assert.match(fn, /history\.onchange = warn/);
  assert.match(fn, /p\.set\("scoreHistory", history\.checked \? "1" : "0"\)/);
  assert.match(fn, /p\.set\("autosave", autosave\.value\)/);
  assert.match(src, /^\s*scoreHistory: true,/m, "the page starts with the history off");
});

test("autosave is every half hour, until somebody chooses", () => {
  const select = html.slice(html.indexOf('<select id="setting-autosave"'));
  const options = [...select.slice(0, select.indexOf("</select>"))
    .matchAll(/<option value="(\d+)">/g)].map((m) => Number(m[1]));
  assert.equal(options[0], 0, "the first choice is not Never");
  assert.ok(options.length > 3 && options.every((v) => v <= 60));
  // What it is before anybody chooses is one of the choices.
  assert.ok(options.includes(30), "there is no half hour to choose");
  assert.match(grab("settingsDialog"), /Number\(now\.autosave \?\? 30\)/);
});

// The copies are the server's to make, on its own disk. A page that saved
// the score every so often would be writing to somebody's file without
// being asked, which is the one thing autosave is not to do.
test("the page saves nothing by itself", () => {
  assert.doesNotMatch(src, /\/api\/autosave/);
  const versions = readFileSync(new URL("./app-versions.js", import.meta.url), "utf8");
  assert.doesNotMatch(versions, /setInterval|setTimeout/);
  // And says of a copy that it is one.
  assert.match(grab("versionPlace"), /v\.local/);
  assert.match(html, /never in your file/);
});

test("save asks nothing, and the note has a command and a key of its own", () => {
  assert.match(handler("save"), /saveScore\(false\)/);
  assert.doesNotMatch(handler("save"), /ask\(|saveWithNote/);
  assert.match(handler("save-note"), /saveWithNote\(\)/);
  const noted = grab("saveWithNote");
  assert.match(noted, /await ask\(/);
  assert.match(noted, /saveScore\(false, note\.trim\(\)\)/);
  // The note goes with the save, whichever way the save goes.
  const save = grab("saveScore");
  assert.match(save, /"note=" \+ encodeURIComponent\(note\)/);
  assert.match(save, /\[q, lock\.query, noted\]/);
  // On the menu, with a key that is not Save's.
  assert.match(html, /<button data-action="save-note"><span>Save with a note…<\/span><kbd><\/kbd><\/button>/);
  const key = src.match(/\{ id: "save-note", menu: "save-note", keys: "([^"]+)"/);
  assert.ok(key, "save-note is bound to no key");
  const saveKey = src.match(/\{ id: "save", menu: "save", keys: "([^"]+)", also: "([^"]+)"/);
  assert.ok(!saveKey.slice(1).includes(key[1]), "it is on Save's own key");
});

// A Mac with ⌘ held sends the letter without its shift, and its menu bar
// takes a chord before the page sees it. Either one alone turned the key
// for Save with a note into Save.
test("shift with the command key is still shift", () => {
  const chordOf = new Function(grab("chordOf") + "; return chordOf;")();
  const press = (key, mods) => chordOf({ key, ctrlKey: false, metaKey: false,
    altKey: false, shiftKey: false, ...mods });
  // As a Mac sends ⌘⇧S, and as everything else sends Ctrl+Shift+S.
  assert.equal(press("s", { metaKey: true, shiftKey: true }), "Mod+S");
  assert.equal(press("S", { ctrlKey: true, shiftKey: true }), "Mod+S");
  assert.equal(press("z", { metaKey: true, shiftKey: true }), "Mod+Z");
  // And nothing else is changed by it.
  assert.equal(press("s", { metaKey: true }), "Mod+s");
  assert.equal(press("S", { shiftKey: true }), "S");
  assert.equal(press("=", { metaKey: true, shiftKey: true }), "Mod+=");
  assert.equal(press(" ", { metaKey: true, shiftKey: true }), "Mod+Shift+Space");
  assert.equal(press("ß", { metaKey: true, shiftKey: true }), "Mod+ß");
});

test("the Mac menu bar claims every chord with shift that the page binds", () => {
  let swift;
  try {
    swift = readFileSync(new URL("../../../ui/macosx/Sources/Menu.swift", import.meta.url), "utf8");
  } catch (_) {
    return; // the Mac sources are not here
  }
  // The table of keys the bar advertises: name, letter, and whether shift.
  const table = swift.slice(swift.indexOf("static let keys"), swift.indexOf("]\n", swift.indexOf("static let keys")));
  const mac = new Map([...table.matchAll(/"([a-z-]+)": \("(.)", (\[[^\]]*\]|\.command)\)/g)]
    .map((m) => [m[1], { key: m[2], shift: m[3].includes(".shift") }]));
  assert.ok(mac.size > 5, "the table of the bar's keys was not read");
  // A chord of ⌘, shift and a letter on a command the menus hold: left
  // out of the table, the bar lets it through and the page is handed the
  // letter without its shift. The command is the menu entry the binding
  // names, or the binding's own name where that is an entry too.
  const bound = [...src.matchAll(/\{ id: "([a-z-]+)",(?: menu: "([a-z-]+)",)? keys: "Mod\+([A-Z])"/g)]
    .map((m) => ({ action: m[2] || m[1], letter: m[3] }))
    .filter((b) => html.includes(`data-action="${b.action}"`));
  for (const name of ["save-note", "redo", "view-concert"]) {
    assert.ok(bound.some((b) => b.action === name), `${name} was not found among the bindings`);
  }
  for (const { action, letter } of bound) {
    const got = mac.get(action);
    assert.ok(got, `the Mac menu bar has no key for ${action}, which the page puts on ⌘⇧${letter}`);
    assert.deepEqual(got, { key: letter.toLowerCase(), shift: true },
      `the Mac menu bar has ${action} on another key than ⌘⇧${letter}`);
  }
});

test("the versions are on the menu and in the settings, and drawn", () => {
  assert.match(handler("versions"), /versionsDialog\(\)/);
  assert.ok(html.includes('<button data-action="versions">'));
  assert.ok(html.includes('data-setting-action="versions"'));
  for (const name of ["save-note", "versions"]) {
    assert.ok(new RegExp(`^\\s*"${name}":`, "m").test(src), `no drawing for ${name}`);
  }
});

test("going back is asked of the server and can be undone", () => {
  const fn = grab("versionsDialog");
  assert.match(fn, /fetch\("\/api\/versions"\)/);
  assert.match(fn, /"\/api\/versions\/page\?id="/);
  assert.match(fn, /"\/api\/versions\?restore=" \+ encodeURIComponent\(chosen\.id\)/);
  // Only on the button that says so.
  assert.match(fn, /if \(answer !== "ok" \|\| !chosen\) return;/);
  assert.match(fn, /markHistory\(true, false\)/);
});

test("it is all said in French too", () => {
  for (const en of ["Save with a note…", "Versions…", "Go back to this version",
    "Autosave", "Never", "Show versions…", "Carry a git bundle inside saved",
    "Saved", "Autosaved", "Files", "on this computer, not in the file"]) {
    assert.ok(i18n.includes(`"${en}": "`), `no French for ${en}`);
  }
});
