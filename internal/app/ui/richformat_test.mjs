/*
 * richformat_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A face, a colour and a size for words, chosen any way round.
 *
 * A text written in red was printed in black. The window that writes words
 * only coloured the ones that were picked out; a colour chosen before
 * typing, or after it with nothing picked out, was refused — in the status
 * line, which is behind that window. The swatch showed red and the words
 * stayed black.
 *
 * The behaviour itself is in the browser and was checked there. What is
 * held here is the part that can be read without one: that the refusal is
 * gone, that a face is something the bar offers and the runs carry, and
 * that the pieces which decide what a run is are right.
 */

import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const js = appSource();

// lift takes one function out of the editor's source and makes it callable.
function lift(name, ...needs) {
  const at = js.indexOf(`function ${name}(`);
  assert.ok(at >= 0, `the editor has no function ${name}`);
  let depth = 0, end = at;
  for (let i = js.indexOf("{", at); i < js.length; i++) {
    if (js[i] === "{") depth++;
    if (js[i] === "}" && --depth === 0) { end = i + 1; break; }
  }
  const deps = needs.map((n) => lift.source(n)).join("\n");
  return new Function(`${deps}\n${js.slice(at, end)}\nreturn ${name};`)();
}
lift.source = (name) => {
  const at = js.indexOf(`function ${name}(`);
  let depth = 0, end = at;
  for (let i = js.indexOf("{", at); i < js.length; i++) {
    if (js[i] === "{") depth++;
    if (js[i] === "}" && --depth === 0) { end = i + 1; break; }
  }
  return js.slice(at, end);
};

test("a colour chosen with nothing picked out is not refused", () => {
  const body = lift.source("richApply");
  assert.ok(!js.includes("Pick out the words to change first"),
    "the editor still refuses a choice made with nothing picked out");
  assert.ok(/selectNodeContents\(box\)/.test(body),
    "with nothing picked out, richApply does not take all the words in the box");
  assert.ok(/richPicked/.test(body),
    "richApply does not fall back on what was picked out before a list or a swatch took the keyboard");
});

test("the bar offers a face as well as a size and a colour", () => {
  const bar = lift.source("richFields");
  for (const what of ["bold", "italic", "font", "size", "colour", "default"]) {
    assert.ok(bar.includes(`data-rich="${what}"`), `the bar has no control for ${what}`);
  }
  // Default, not Plain: it goes back to how that kind of text is set,
  // and an expression's default is italic.
  assert.ok(/>Default<\/button>/.test(bar) && !/>Plain</.test(bar),
    "the button that takes the formatting off is not called Default");
  for (const face of ["serif", "sans", "mono"]) {
    assert.ok(bar.includes(`value="${face}"`), `the font list does not offer ${face}`);
  }
});

test("a run in a face of its own is formatted, and plain words are not", () => {
  const formatted = lift("richFormatted");
  assert.equal(formatted({ text: "x" }), false);
  assert.equal(formatted({ text: "x", size: 1 }), false);
  assert.equal(formatted({ text: "x", font: "sans" }), true);
  assert.equal(formatted({ text: "x", colour: "#ff0000" }), true);
  assert.equal(formatted({ text: "x", size: 1.4 }), true);
  assert.equal(formatted({ text: "x", bold: true }), true);
});

test("the face of a piece of text is read from what it looks like", () => {
  // On a machine that has none of the fonts the words came in.
  const m = /const richFaces = \{([\s\S]*?)\};/.exec(js);
  const family = new Function(
    `const richFaces = {${m[1]}};\nconst richNamed = new Map();\n` +
    `${lift.source("richStack")}\n${lift.source("richFamily")}\nreturn richFamily;`)();
  const box = `"Times New Roman", Times, "Liberation Serif", serif`;
  assert.equal(family(box, box), "", "the box's own face is no family at all");
  assert.equal(family(`Helvetica, Arial, "Liberation Sans", sans-serif`, box), "sans");
  assert.equal(family(`"Courier New", Courier, "Liberation Mono", monospace`, box), "mono");
  // Pasted from somewhere else: the nearest of the three.
  assert.equal(family(`-apple-system, BlinkMacSystemFont, sans-serif`, box), "sans");
  assert.equal(family(`Menlo, Consolas, monospace`, box), "mono");
  assert.equal(family(`Georgia, serif`, box), "");
});

test("the space that holds an empty span open is never part of the words", () => {
  const bare = lift("richBare");
  assert.equal(bare("\u200brouge"), "rouge");
  assert.equal(bare("\u200b"), "");
  assert.equal(bare("un deux"), "un deux");
  assert.ok(/richBare\(text\)/.test(lift.source("richRuns")),
    "richRuns does not leave that space out of what it reads");
});

test("the faces the window shows are the ones the page is drawn in", () => {
  const m = /const richFaces = \{([\s\S]*?)\};/.exec(js);
  assert.ok(m, "the editor does not say which faces a run can be set in");
  for (const face of ["Times", "Helvetica", "Courier"]) {
    assert.ok(m[1].includes(face), `${face} is not among them`);
  }
});

test("bold and italic are what a run adds to its kind", () => {
  const runs = (js.match(/function richRuns\(box\) \{[\s\S]*?\n\}/) || [""])[0];
  assert.ok(/richIsBold\(st\) && !richIsBold\(base\)/.test(runs),
    "words as bold as the box they are in are written down as bold of their own");
  assert.ok(/st\.fontStyle === "italic" && base\.fontStyle !== "italic"/.test(runs),
    "words as italic as the box they are in are written down as italic of their own");
});

test("any font can be asked for by name, over the score's serif", () => {
  const m = /const richFaces = \{([\s\S]*?)\};/.exec(js);
  const stack = new Function(`const richFaces = {${m[1]}};\n${lift.source("richStack")}\nreturn richStack;`)();
  assert.ok(stack("sans").startsWith("Helvetica"), "one of the three is not its own list of faces");
  assert.equal(stack("Avenir Next"), `"Avenir Next", "Times New Roman", Times, "Liberation Serif", serif`);
  // A name is written inside quotes, so it cannot be let to close them.
  assert.ok(!/"Odd"Name/.test(stack(`Odd"Name`)), "a quote in a font's name ends the name early");
});

test("a font chosen by name is read back as that font", () => {
  const m = /const richFaces = \{([\s\S]*?)\};/.exec(js);
  const family = new Function(
    `const richFaces = {${m[1]}};\nconst richNamed = new Map([["georgia", "Georgia"]]);\n` +
    `${lift.source("richStack")}\n${lift.source("richFamily")}\nreturn richFamily;`)();
  const box = `"Times New Roman", Times, "Liberation Serif", serif`;
  // As richStack asked for it and a browser reports it, quoted or not.
  assert.equal(family(`"Avenir Next", "Times New Roman", Times, "Liberation Serif", serif`, box), "Avenir Next");
  assert.equal(family(`Zapfino, "Times New Roman", Times, "Liberation Serif", serif`, box), "Zapfino");
  // Arial chosen as Arial is Arial, and not the sans that has Arial in it.
  assert.equal(family(`Arial, "Times New Roman", Times, "Liberation Serif", serif`, box), "Arial");
  assert.equal(family(`Helvetica, Arial, "Liberation Sans", sans-serif`, box), "sans");
  // Pasted in from somewhere else, in a font there is, under the name
  // the list has it by.
  assert.equal(family(`georgia, serif`, box), "Georgia");
  assert.equal(family(box, box), "");
});

test("the font list is every font there is to choose, and none is copied until used", () => {
  const fonts = lift.source("richFonts");
  assert.ok(fonts.includes(`"/api/textfonts"`), "the list of fonts is not asked of the server");
  for (const group of ["With Gscore", "In this score", "On this computer"]) {
    assert.ok(fonts.includes(group), `the list has no group for "${group}"`);
  }
  const wanted = lift.source("richFontWanted");
  assert.ok(wanted.includes("/api/textfont?family="), "a font is not fetched for the page to draw in");
  assert.ok(/richFaces\[family\]/.test(wanted), "one of the three is fetched as if it were a file");
  assert.ok(/new FontFace\(/.test(wanted) && /document\.fonts\.add/.test(wanted),
    "the page is not given the font");
  // The fonts a score carries are asked for when it is opened, or its
  // words are drawn in whatever the browser has instead.
  assert.ok(/state\.info\.textFonts[\s\S]{0,40}richFontWanted/.test(js),
    "the fonts a score carries are not loaded with the score");
  assert.ok(/richFontWanted\(r\.font\)/.test(lift.source("richSet")),
    "words opened again are not drawn in their font");
});

test("the controls show how the words are set, and Default puts them back", () => {
  const show = lift.source("richShow");
  for (const what of ["colour", "font", "size", "bold", "italic"]) {
    assert.ok(show.includes(`"${what}"`), `richShow does not set the control for ${what}`);
  }
  // The swatch stayed red after Default had made the words black again.
  const apply = lift.source("richApply");
  const def = apply.slice(apply.indexOf(`what === "default"`), apply.indexOf("const now ="));
  assert.ok(/richShow\(box, /.test(def), "Default leaves the controls on what was chosen before");
  assert.ok(/richShow\(box, kept\)/.test(apply), "a choice is not shown once it is made");
  assert.ok(/richShow\(box, range\)/.test(lift.source("richWatch")),
    "moving through the words does not show how each is set");
  // The placeholder is no font, so it is not the serif chosen.
  assert.ok(lift.source("richFields").includes(`<option value="">Font</option>`),
    "the font list's own label stands for a font");
});
