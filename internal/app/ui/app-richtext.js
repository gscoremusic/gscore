/*
 * app-richtext.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The header's rich text.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- the header's rich text ---------- */

/*
 * A title and a credit are set, not just typed.
 *
 * "Music by" plain and the name bold after it; an arranger's line in grey
 * under a composer's in black; a subtitle smaller than the rest of the
 * subtitle. None of that is decoration — it is how a printed score says who
 * did what — and a box that can only hold one face in one colour cannot
 * write it down.
 *
 * So each of these fields is a small editor. What it holds is kept as the
 * words and the runs they are set in: the words go on being the words, so
 * everything that reads a score — a file, an export, a shelf of pieces —
 * sees what it always saw, and the runs are extra.
 *
 * The runs are read back off the DOM by asking for the *computed* style of
 * each piece of text rather than by trusting the tags. That is what makes
 * pasted text work: whatever a browser or another program puts in the box,
 * what comes out is what it looks like.
 */

// richBoxes is each field's box, by the name the server knows it as.
const richBoxes = {};

// scoreAside takes the engraved music out of the page while a window with a
// formatted box in it is open, and puts it back when that window closes.
//
// A box you can type formatting into and a full score cannot be in one page
// together. While a caret sits in such a box, WebKit works out the word
// around it once for every frame it draws — it is for the system's own
// correction candidates — and it finds the beginning of that word by walking
// backwards from the caret through the page, out of the box and into
// everything that comes before it. The music comes before the dialogs, so
// that walk is over the whole score: 223,000 elements for a symphony, every
// frame. The window stops dead. Nothing is drawn, so the dialog never
// appears, and nothing answers afterwards either — which is exactly what
// opening Title and composer on a symphony did.
//
// Hiding the music is not enough: the walk is over the nodes and not over
// what is drawn, so nodes nobody can see are walked just the same. They have
// to leave the page. They are kept here, in order, and go back untouched —
// taking a symphony out costs 80ms and putting it back 260ms, against a
// window that never came back at all.
//
// Nothing is lost by it. A modal window covers the music and there is
// nothing to be done to the score while one is open.
function scoreAside(dlg) {
  const canvas = $("#canvas");
  if (!dlg || !canvas || !canvas.firstChild) return;
  const wrap = $("#canvas-wrap");
  const kept = [...canvas.childNodes];
  const x = wrap ? wrap.scrollLeft : 0;
  const y = wrap ? wrap.scrollTop : 0;
  canvas.replaceChildren();
  const back = () => {
    dlg.removeEventListener("close", back);
    // Unless something has drawn in the meantime. Saving a new title lays
    // the score out again, and the music held here is the music from before
    // the change: putting it back over the new drawing would show the old
    // title until the next time anything moved.
    if (canvas.firstChild) return;
    canvas.replaceChildren(...kept);
    // The view was somewhere. An empty page has nothing to scroll, so the
    // place it was at is gone by now and is put back by hand.
    if (wrap) {
      wrap.scrollLeft = x;
      wrap.scrollTop = y;
    }
  };
  dlg.addEventListener("close", back);
}

// richFields builds the boxes, once, out of the placeholders in the markup.
function richFields() {
  for (const field of $$(".rich-field")) {
    const name = field.dataset.field;
    if (richBoxes[name]) continue;
    const id = "score-about-" + name;
    field.innerHTML =
      `<div class="rich-head"><label class="small" for="${id}">${field.dataset.label}</label>` +
      `<span class="rich-bar">` +
      `<button type="button" data-rich="bold" title="Bold"><b>B</b></button>` +
      `<button type="button" data-rich="italic" title="Italic"><i>I</i></button>` +
      `<select data-rich="font" title="Font" aria-label="Font">` +
      `<option value="">Font</option>` +
      `<option value="serif" style="font-family:${richFaces.serif}">Serif</option>` +
      `<option value="sans" style="font-family:${richFaces.sans}">Sans</option>` +
      `<option value="mono" style="font-family:${richFaces.mono}">Mono</option>` +
      `</select>` +
      `<select data-rich="size" title="Size" aria-label="Size">` +
      `<option value="1">Size</option>` +
      `<option value="0.6">Smallest</option>` +
      `<option value="0.75">Smaller</option>` +
      `<option value="1">Normal</option>` +
      `<option value="1.2">Large</option>` +
      `<option value="1.4">Larger</option>` +
      `<option value="2">Largest</option>` +
      `</select>` +
      `<input type="color" data-rich="colour" value="#000000" title="Colour" aria-label="Colour">` +
      `<button type="button" data-rich="default" title="Back to how this kind of text is set">Default</button>` +
      `</span></div>` +
      `<div class="rich-box" id="${id}" contenteditable="true" role="textbox" ` +
      `aria-multiline="true" aria-label="${field.dataset.label}"></div>`;
    const box = $("#" + id);
    richBoxes[name] = box;
    for (const b of field.querySelectorAll("[data-rich]")) {
      const what = b.dataset.rich;
      if (b.tagName === "BUTTON") {
        // mousedown, not click: by the time a click lands the box has
        // lost the selection to the button.
        b.addEventListener("mousedown", (e) => {
          e.preventDefault();
          richApply(box, what);
        });
      } else {
        b.addEventListener("input", () => richApply(box, what, b.value));
        // And once it is chosen, back to the words: a colour picked
        // before anything is typed is for what is typed next, and that
        // cannot be typed into a colour swatch.
        b.addEventListener("change", () => {
          richApply(box, what, b.value);
          box.focus();
        });
      }
    }
  }
  richWatch();
  richFonts();
}

// richFaces are the families a run can be set in, as the page asks a
// browser for them: the same three the engraving draws and a PDF prints.
// The serif is the score's own, so choosing it is choosing no family.
const richFaces = {
  serif: `"Times New Roman", Times, "Liberation Serif", serif`,
  sans: `Helvetica, Arial, "Liberation Sans", sans-serif`,
  mono: `"Courier New", Courier, "Liberation Mono", monospace`,
};

// richStack is what a page is asked for to get a run's font: one of the
// three, or a font by name with the score's serif behind it for the day the
// font is not to be had — which is what the engraving falls back to as well.
function richStack(font) {
  if (richFaces[font]) return richFaces[font];
  return `"${String(font).replace(/["\\]/g, "")}", ${richFaces.serif}`;
}

// richNamed are the fonts there are to choose besides the three, by their
// names in small letters: gscore's own, the ones this score carries, and
// the ones installed on the machine gscore is running on.
const richNamed = new Map();

// richFonts fills the font lists with what there is to choose from.
//
// Asked for each time a window with words in it opens and not once, because
// one of the groups is the fonts this score carries and that changes with
// the score. A font from the machine is copied into the score when words
// are set in it, so the list is of everything installed and nobody has to
// think about which of them the next reader has.
async function richFonts() {
  let list;
  try {
    const res = await fetch("/api/textfonts");
    if (!res.ok) return;
    list = await res.json();
  } catch (e) {
    return;
  }
  const carried = [...new Set((list.score || []).map((f) => f.family))];
  const groups = [
    ["With Gscore", list.shipped || []],
    ["In this score", carried],
    ["On this computer", list.system || []],
  ];
  richNamed.clear();
  for (const [, names] of groups) {
    for (const n of names) richNamed.set(n.toLowerCase(), n);
  }
  for (const pick of $$('select[data-rich="font"]')) {
    const was = pick.value;
    for (const g of pick.querySelectorAll("optgroup")) g.remove();
    for (const [label, names] of groups) {
      if (!names.length) continue;
      const g = document.createElement("optgroup");
      g.label = label;
      for (const n of names) {
        const o = document.createElement("option");
        o.value = n;
        o.textContent = n;
        g.appendChild(o);
      }
      pick.appendChild(g);
    }
    pick.value = was;
    if (pick.selectedIndex < 0) pick.selectedIndex = 0;
  }
}

// richFontWanted sees to it that the page can draw a font that is not one
// of the three: the score's copy of it, gscore's own, or the machine's,
// whichever the server has — the same file the PDF is made with, so what
// is on screen is what is printed even where the browser has a different
// cut under the same name, or is on another machine altogether.
//
// Four faces are named and none is fetched until words are drawn in it.
const richLoaded = new Set();
function richFontWanted(family) {
  if (!family || richFaces[family] || richLoaded.has(family)) return;
  if (typeof FontFace === "undefined" || !document.fonts) return;
  richLoaded.add(family);
  for (const bold of [false, true]) {
    for (const italic of [false, true]) {
      const url = "/api/textfont?family=" + encodeURIComponent(family) +
        (bold ? "&bold=1" : "") + (italic ? "&italic=1" : "");
      document.fonts.add(new FontFace(family, `url("${url}")`, {
        weight: bold ? "bold" : "normal",
        style: italic ? "italic" : "normal",
      }));
    }
  }
}

// richShow sets a box's controls to how the words at the caret are set.
//
// Without it they showed the last thing chosen: the swatch stayed red after
// Default had made the words black again, and went on saying red beside
// words that were not, which is a control telling a lie. A control that
// shows what is there needs no remembering, and after Default it shows the
// kind's own setting because that is what is there.
function richShow(box, range) {
  const bar = box.parentElement && box.parentElement.querySelector(".rich-bar");
  if (!bar) return;
  const base = getComputedStyle(box);
  const st = range ? getComputedStyle(richFirst(box, range)) : base;
  const control = (what) => bar.querySelector(`[data-rich="${what}"]`);
  const press = (what, on) => {
    const b = control(what);
    if (b) b.setAttribute("aria-pressed", on ? "true" : "false");
  };
  press("bold", richIsBold(st));
  press("italic", st.fontStyle === "italic");
  const colour = control("colour");
  if (colour) colour.value = richHex(st.color);
  const font = control("font");
  if (font) {
    font.value = richFamily(st.fontFamily, base.fontFamily);
    if (font.selectedIndex < 0) font.selectedIndex = 0;
  }
  const size = control("size");
  if (size) {
    const at = parseFloat(st.fontSize) / parseFloat(base.fontSize);
    size.selectedIndex = 0;
    if (Math.abs(at - 1) > 0.01) {
      [...size.options].forEach((o, i) => {
        if (i && Math.abs(Number(o.value) - at) <= 0.01) size.selectedIndex = i;
      });
    }
  }
}

// richWatch remembers what was last picked out in each box.
//
// A button keeps the selection because it refuses the click that would
// take it. A list and a colour swatch cannot: opening one moves the
// keyboard to it, and in some browsers the words that were picked out are
// let go at that moment — so the colour arrives with nothing to put it on.
// What was picked out in the box a moment before is what was meant.
let richWatching = false;
function richWatch() {
  if (richWatching) return;
  richWatching = true;
  document.addEventListener("selectionchange", () => {
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount) return;
    const range = sel.getRangeAt(0);
    for (const box of Object.values(richBoxes)) {
      if (box.contains(range.commonAncestorContainer)) {
        box.richPicked = range.cloneRange();
        richShow(box, range);
      }
    }
  });
}

// richApply puts one piece of formatting on the words in a box: the ones
// picked out, or all of them where none are.
//
// It used to refuse when nothing was picked out, on the grounds that a
// face chosen for nothing in particular is a mode. The refusal was said in
// the status line, which is behind the window this box is in, so what
// somebody saw was a swatch turned red and words that stayed black — a
// text written in red and printed in black, with nothing anywhere to say
// why. A colour chosen with nothing picked out means the words: all that
// are there, and the ones about to be typed.
function richApply(box, what, value) {
  const sel = window.getSelection();
  let range = sel && sel.rangeCount ? sel.getRangeAt(0) : null;
  if (!range || !box.contains(range.commonAncestorContainer)) {
    // The list or the swatch has the keyboard: see richWatch.
    const was = box.richPicked;
    range = was && box.contains(was.commonAncestorContainer) ? was.cloneRange() : null;
  }
  let whole = false;
  if (!range || range.collapsed) {
    range = document.createRange();
    range.selectNodeContents(box);
    whole = true;
  }
  // Default is the way this kind of writing is set, which is what the box
  // itself shows: italic for an expression, bold for a tempo. It used to be
  // called Plain, which is not what it gives — the words go back to their
  // kind, and a kind is seldom plain.
  if (what === "default") {
    const text = range.toString();
    range.deleteContents();
    range.insertNode(document.createTextNode(text));
    richNormalise(box);
    // The words were written out again, so the caret that was in them is
    // nowhere. It goes to the end, and the controls say what is there now.
    const end = document.createRange();
    end.selectNodeContents(box);
    end.collapse(false);
    sel.removeAllRanges();
    sel.addRange(end);
    box.richPicked = end.cloneRange();
    richShow(box, end);
    return;
  }
  const now = getComputedStyle(richFirst(box, range));
  const set = {};
  switch (what) {
    case "bold":
      set.fontWeight = richIsBold(now) ? "normal" : "bold";
      break;
    case "italic":
      set.fontStyle = now.fontStyle === "italic" ? "normal" : "italic";
      break;
    case "colour":
      set.color = value;
      break;
    case "font":
      // The score's own serif is what the box is set in, so asking for
      // it is asking for what the box has.
      set.fontFamily = value && value !== "serif"
        ? richStack(value) : getComputedStyle(box).fontFamily;
      richFontWanted(value);
      break;
    case "size": {
      // The size asked for is a multiple of the box's own, and the span
      // goes inside whatever is already there — so what it is given is the
      // step from where this piece of text already is to where it should
      // be. Without that, setting the same size twice doubles it.
      const base = parseFloat(getComputedStyle(box).fontSize);
      const here = parseFloat(now.fontSize) / base;
      set.fontSize = (Number(value) / here) + "em";
      break;
    }
    default:
      return;
  }
  // A swatch reports every colour the pointer passes over. Each of those
  // is the same words set again, so the span made for the first is the
  // one the rest are written on, and the box does not fill with a span
  // inside a span for every shade on the way to the one chosen.
  let span = richWrapping(box, range);
  if (span) {
    if (what === "size") {
      // Its own size is part of where the text already is.
      const base = parseFloat(getComputedStyle(box).fontSize);
      const outer = parseFloat(getComputedStyle(span.parentElement).fontSize) / base;
      set.fontSize = (Number(value) / outer) + "em";
    }
    Object.assign(span.style, set);
  } else {
    span = document.createElement("span");
    Object.assign(span.style, set);
    if (whole && richBare(box.textContent) === "") {
      // Nothing written yet, so this is for what is typed next. A span
      // with nothing in it has nowhere to put a caret, and a browser
      // throws it away; a space of no width holds it open, and richRuns
      // leaves it out of the words.
      box.textContent = "";
      span.textContent = "\u200b";
      box.appendChild(span);
    } else {
      span.appendChild(range.extractContents());
      range.insertNode(span);
    }
  }
  // What is being set is set for all of these words, so a piece of them
  // that was set otherwise before gives way: all the words in blue means
  // the one that was red as well. A style inside wins over one outside,
  // so left alone it would be the one thing the choice did not reach.
  for (const el of span.querySelectorAll("*")) {
    for (const k of Object.keys(set)) el.style[k] = "";
  }
  const kept = document.createRange();
  kept.selectNodeContents(span);
  // With nothing picked out the caret goes to the end, inside the span,
  // so that what is typed next is set the same way.
  if (whole) kept.collapse(false);
  sel.removeAllRanges();
  sel.addRange(kept);
  box.richPicked = kept.cloneRange();
  richShow(box, kept);
}

// richBare is text without the spaces of no width that hold an empty span
// open. They are scaffolding and never part of the words.
function richBare(text) {
  return String(text).replace(/\u200b/g, "");
}

// richFirst is the element the first of the words in a range is in, which
// is the one whose style says how they are set now.
function richFirst(box, range) {
  let n = range.startContainer;
  if (n.nodeType !== 3) n = n.childNodes[range.startOffset] || n;
  while (n.nodeType === 1 && n.firstChild) n = n.firstChild;
  const el = n.nodeType === 3 ? n.parentElement : n;
  return el && box.contains(el) ? el : box;
}

// richWrapping is the span a range is exactly the contents of, if it is:
// the one richApply made the last time, for the same words.
function richWrapping(box, range) {
  let el = range.commonAncestorContainer;
  if (el.nodeType === 3) el = el.parentElement;
  if (el === box) {
    // All of the box, and the box holds one span and nothing else.
    const only = box.childNodes.length === 1 ? box.firstChild : null;
    return only && only.nodeName === "SPAN" ? only : null;
  }
  if (!el || el.nodeName !== "SPAN" || !box.contains(el)) return null;
  // The range is inside the span, so holding the same words as the span
  // is holding all of it.
  return range.toString() === el.textContent ? el : null;
}

function richIsBold(style) {
  const w = style.fontWeight;
  return w === "bold" || w === "bolder" || parseInt(w, 10) >= 600;
}

// richNormalise writes a box out and reads it back, which flattens whatever
// nest of tags an edit or a paste left behind into the runs it looks like.
function richNormalise(box) {
  richSet(box, richRuns(box), "");
}

// richRuns is what is in a box: the runs of text with how each is set.
//
// Read from the computed style of each piece of text, so that what comes out
// is what the box looks like however it got that way — typed, pasted from a
// word processor, or built by richSet.
function richRuns(box) {
  const base = getComputedStyle(box);
  const baseSize = parseFloat(base.fontSize);
  const baseColour = base.color;
  const out = [];
  const add = (text, el) => {
    text = richBare(text);
    if (!text) return;
    const st = el ? getComputedStyle(el) : base;
    const run = { text: text };
    // Bold and italic are what a run adds to its kind, so words that are
    // only as bold as the box they are in add nothing: a tempo is bold
    // already, and writing that down on every run of one would keep it
    // bold after somebody made it an expression instead.
    if (richIsBold(st) && !richIsBold(base)) run.bold = true;
    if (st.fontStyle === "italic" && base.fontStyle !== "italic") run.italic = true;
    if (st.color !== baseColour) run.colour = richHex(st.color);
    const size = parseFloat(st.fontSize) / baseSize;
    if (Math.abs(size - 1) > 0.01) run.size = Math.round(size * 100) / 100;
    const font = richFamily(st.fontFamily, base.fontFamily);
    if (font) run.font = font;
    const last = out[out.length - 1];
    if (last && !!last.bold === !!run.bold && !!last.italic === !!run.italic &&
        (last.colour || "") === (run.colour || "") &&
        (last.font || "") === (run.font || "") &&
        (last.size || 1) === (run.size || 1)) {
      last.text += text;
      return;
    }
    out.push(run);
  };
  const walk = (node) => {
    for (const n of node.childNodes) {
      if (n.nodeType === 3) {
        add(n.nodeValue, n.parentElement);
      } else if (n.nodeName === "BR") {
        add("\n", n.parentElement);
      } else if (n.nodeType === 1) {
        // A block — which is what a browser leaves behind when Return is
        // pressed — begins a line of its own.
        if (out.length && getComputedStyle(n).display !== "inline") {
          add("\n", n);
        }
        walk(n);
      }
    }
  };
  walk(box);
  return out;
}

// richFamily is the font a piece of text is in, from the list of faces a
// browser says it is set in: "sans", "mono", the name of a font, or nothing
// for the score's own serif.
//
// Read from what the text looks like and not from what was asked for, the
// way the rest of a run is, so that words pasted in from somewhere else
// come out in a font there is — theirs where this machine has it, and the
// nearest of the three where it has not. The box's own face is the serif,
// so whatever matches the box is no font at all.
function richFamily(family, base) {
  if (!family || family === base) return "";
  const flat = (v) => String(v).replace(/["']/g, "").replace(/\s*,\s*/g, ",")
    .trim().toLowerCase();
  const f = flat(family);
  for (const [name, stack] of Object.entries(richFaces)) {
    if (f === flat(stack)) return name === "serif" ? "" : name;
  }
  const first = String(family).split(",")[0].replace(/["']/g, "").trim();
  // A font by name over the score's serif is what richStack asks for, so
  // it is a font somebody chose here, whether or not the list of them has
  // arrived yet.
  if (first && f === flat(richStack(first))) {
    return richNamed.get(first.toLowerCase()) || first;
  }
  if (richNamed.has(first.toLowerCase())) return richNamed.get(first.toLowerCase());
  if (/mono|courier|menlo|consolas/.test(f)) return "mono";
  if (/sans|helvetica|arial|verdana|tahoma|system-ui|-apple-system|segoe|roboto/.test(f)) return "sans";
  return "";
}

// richFormatted says a run is set in something: plain words need no runs
// kept beside them.
function richFormatted(r) {
  return !!(r.bold || r.italic || r.colour || r.font ||
    (r.size && Math.abs(r.size - 1) >= 0.01));
}

// richSet fills a box from runs, or from plain words where there are none.
function richSet(box, runs, text) {
  box.textContent = "";
  const list = (runs && runs.length) ? runs : (text ? [{ text: text }] : []);
  for (const r of list) {
    const parts = String(r.text).split("\n");
    parts.forEach((part, i) => {
      if (i) box.appendChild(document.createElement("br"));
      if (!part) return;
      if (!richFormatted(r)) {
        box.appendChild(document.createTextNode(part));
        return;
      }
      const span = document.createElement("span");
      if (r.bold) span.style.fontWeight = "bold";
      if (r.italic) span.style.fontStyle = "italic";
      if (r.colour) span.style.color = r.colour;
      if (r.font) {
        span.style.fontFamily = richStack(r.font);
        richFontWanted(r.font);
      }
      if (r.size && Math.abs(r.size - 1) >= 0.01) {
        span.style.fontSize = r.size + "em";
      }
      span.textContent = part;
      box.appendChild(span);
    });
  }
  richShow(box, null);
}

// richHex turns whatever colour a browser reports into the #rrggbb a file
// keeps and a colour picker shows.
function richHex(colour) {
  const m = /^rgba?\(([^)]+)\)$/.exec(colour);
  if (!m) return colour;
  const parts = m[1].split(",").map((v) => parseFloat(v));
  const hex = (v) => Math.max(0, Math.min(255, Math.round(v)))
    .toString(16).padStart(2, "0");
  return "#" + hex(parts[0]) + hex(parts[1]) + hex(parts[2]);
}

// setupAboutFill puts what the score says it is into the Title and the
// Cover and notes parts of Score setup.
function setupAboutFill() {
  const i = state.info || {};
  const field = (id, v) => { $("#score-about-" + id).value = v || ""; };
  richFields();
  // Each box in the face its field is printed in: the title bold, the
  // subtitle italic. Default in either goes back to that.
  richBoxes.title.style.fontWeight = "bold";
  richBoxes.subtitle.style.fontStyle = "italic";
  richSet(richBoxes.title, i.titleRuns, i.title);
  richSet(richBoxes.subtitle, i.subtitleRuns, i.subtitle);
  richSet(richBoxes.composer, i.composerRuns, i.composer);
  richSet(richBoxes.arranger, i.arrangerRuns, i.arranger);
  richSet(richBoxes.lyricist, i.lyricistRuns, i.lyricist);
  setupArtwork();
  showArtwork(i);
  field("copyright", i.copyright);
  field("description", i.description);
  field("reference", i.reference);
  showReferenceLink();
  $("#score-about-reference").oninput = showReferenceLink;
  field("tags", (i.tags || []).join(", "));

  // What gscore will make of the tag line, shown as it is typed.
  //
  // A comma-separated line is easy to write and easy to get subtly
  // wrong — a stray comma, the same word twice, a space that looks like
  // a separator and is not. Reading it back as the tags it becomes is
  // the difference between a field somebody trusts and one they check
  // afterwards by saving and reopening.
  //
  // The same rule the server uses, which is the one that counts: this is
  // a preview of what will be stored, so a second opinion here would be
  // a lie half the time.
  const tags = $("#score-about-tags");
  const tagged = $("#score-about-tagged");
  const preview = () => {
    tagged.innerHTML = "";
    const seen = new Set();
    for (const raw of tags.value.split(",")) {
      const t = raw.trim();
      if (!t || seen.has(t.toLowerCase())) continue;
      seen.add(t.toLowerCase());
      const chip = document.createElement("span");
      chip.textContent = t;
      tagged.appendChild(chip);
    }
  };
  tags.oninput = preview;
  preview();
  // What the boxes said when they were filled, so that OK sends nothing
  // where nothing was changed.
  setupAboutWas = setupAboutParams().toString();
}

let setupAboutWas = "";

// setupAboutParams is what the boxes say, as the header endpoint takes it.
//
// The words and their formatting go together: each field is sent as the
// text it holds and the runs that spell it, and the server refuses a pair
// that disagree rather than keeping formatting of words nobody wrote.
function setupAboutParams() {
  const p = new URLSearchParams({
    copyright: $("#score-about-copyright").value,
    description: $("#score-about-description").value,
    reference: $("#score-about-reference").value,
    tags: $("#score-about-tags").value,
  });
  for (const name of ["title", "subtitle", "composer", "arranger", "lyricist"]) {
    const runs = richRuns(richBoxes[name]);
    const text = runs.map((r) => r.text).join("");
    p.set(name, text);
    // Plain words need no runs, and leaving them out keeps a file that
    // nobody formatted exactly as small and as readable as it was.
    if (runs.some(richFormatted)) p.set(name + "Runs", JSON.stringify(runs));
  }
  return p;
}

// setupAboutSave sends the title, the credits and the notes, where any of
// them was changed. True where it sent them, false where there was nothing
// to send, and null where the server said no.
async function setupAboutSave() {
  const p = setupAboutParams();
  if (p.toString() === setupAboutWas) return false;
  const res = await fetch("/api/header?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not set it: " + (await res.text()).trim());
    return null;
  }
  setupAboutWas = p.toString();
  return true;
}

// showReferenceLink puts a link under the reference box when what is in
// it is a web address, so the original is a click away. Anything else —
// an edition, a shelf mark — is words, and words get no link.
function showReferenceLink() {
  const box = $("#score-about-reference-link");
  if (!box) return;
  const ref = ($("#score-about-reference").value || "").trim();
  box.textContent = "";
  if (!/^https?:\/\//i.test(ref)) return;
  const a = document.createElement("a");
  a.href = ref;
  a.target = "_blank";
  a.rel = "noopener";
  a.textContent = "Open " + ref;
  box.appendChild(a);
}

// The meters worth a button. Everything else is typed, which is what the
// escape hatch at the bottom of the picker is for.
const METERS = [
  { v: "C",    label: "Common" },
  { v: "C|",   label: "Cut" },
  { v: "2/4",  label: "2/4" },
  { v: "3/4",  label: "3/4" },
  { v: "4/4",  label: "4/4" },
  { v: "5/4",  label: "5/4" },
  { v: "3/8",  label: "3/8" },
  { v: "6/8",  label: "6/8" },
  { v: "9/8",  label: "9/8" },
  { v: "12/8", label: "12/8" },
  { v: "2/2",  label: "2/2" },
  { v: "7/8",  label: "7/8" },
];

// setTimeDialog shows the meters rather than asking for one to be typed.
//
// You recognise the shape of 6/8 faster than you decide what to type, and the
// two with glyphs of their own have no obvious spelling at all — typing "C"
// for common time and being told it does not look like 4/4 was the box being
// wrong, not the person using it.
async function setTimeDialog(at) {
  const part = state.selection?.part ?? 0;
  const now = state.info?.parts?.[part]?.time || "4/4";
  // Where it takes effect: the bar that was clicked, or the one the cursor
  // is in. Zero means the piece starts in it.
  const measure = at !== undefined ? at : (state.selection?.measure ?? 0);

  // Drawn by the engraver and put into the page, rather than loaded as
  // images: an SVG inside an <img> is an isolated document and cannot reach
  // the music font, so every glyph in it would come out as a missing
  // character box.
  const drawings = await Promise.all(
    METERS.map((m) =>
      fetch("/timesig.svg?space=9&meter=" + encodeURIComponent(m.v))
        .then((r) => (r.ok ? r.text() : ""))
        .catch(() => ""))
  );

  $("#timesig-grid").innerHTML = METERS.map((m, i) =>
    `<button class="timesig-option" data-meter="${escapeHTML(m.v)}"
             ${m.v === now || (m.v === "C" && now === "4/4") ? 'aria-current="true"' : ""}>
       <span class="timesig-art">${drawings[i]}</span>
       <span>${escapeHTML(m.label)}</span>
     </button>`).join("");

  // For this staff alone, or for every staff. Alone where the score already
  // has staves in meters of their own: there a meter for everybody is the
  // rare thing.
  const alone = $("#timesig-staff");
  if (alone) alone.checked = !!state.info?.polymetric;
  const staffName = state.info?.parts?.[part]?.name || `staff ${part + 1}`;

  // Say where it takes effect. A meter changed from bar nine looks exactly
  // like a meter that did nothing, if nothing says which bar it was.
  const where = $("#timesig-where");
  const sayWhere = () => {
    if (!where) return;
    if (alone?.checked) {
      where.textContent = measure > 0
        ? `From the bar of ${staffName} that bar ${barNumberOf(measure)} is in, on that staff alone.`
        : `For the whole piece, on ${staffName} alone.`;
      return;
    }
    where.textContent = measure > 0
      ? `From bar ${barNumberOf(measure)} to the end, on every staff.`
      : "For the whole piece, on every staff.";
  };
  sayWhere();
  if (alone) alone.onchange = sayWhere;
  const hitHere = state.hits.find(
    (h) => h.part === part && h.measure === measure);
  const removeBtn = $("#timesig-remove");
  if (removeBtn) removeBtn.hidden = !(measure > 0 && hitHere?.timeChange);

  const dlg = $("#timesig");
  let typed = false;

  const pick = (v) => { dlg.returnValue = "picked:" + v; dlg.close(); };
  $$("#timesig-grid .timesig-option").forEach((b) =>
    b.addEventListener("click", () => pick(b.dataset.meter)));
  $("#timesig-other").onclick = () => { typed = true; dlg.close(); };

  const result = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.returnValue = "";
    dlg.showModal();
  });
  $("#timesig-other").onclick = null;

  const onlyHere = !!alone?.checked;
  if (alone) alone.onchange = null;

  if (result === "remove") {
    const q = new URLSearchParams({
      part: String(part), at: String(measure), time: "none",
    });
    if (onlyHere) q.set("staff", "1");
    const res = await fetch("/api/staff?" + q.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal((await res.text()).trim());
      return;
    }
    await refreshScore();
    status(`The meter change at bar ${barNumberOf(measure)} is gone`);
    return;
  }

  let meter = null;
  if (typed) {
    meter = await ask({
      title: "Time signature", label: "Meter", value: now,
      note: "Written as 7/8. C is common time and C| is cut time. " +
            "Four and a half beats is 4^1/2/4 or 4.5/4, printed 4½ over 4.",
    });
    if (meter === null || meter === "") return;
  } else if (result.startsWith("picked:")) {
    meter = result.slice(7);
  }
  if (!meter) return;

  const p = new URLSearchParams({ part: String(part), time: meter });
  if (measure > 0) p.set("at", String(measure));
  if (onlyHere) p.set("staff", "1");
  const res = await fetch("/api/staff?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not set the meter: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  if (onlyHere) {
    status(measure > 0
      ? `${meter} on ${staffName}, from its bar that bar ${barNumberOf(measure)} is in`
      : `${meter} on ${staffName}`);
    return;
  }
  status(measure > 0
    ? `${meter} from bar ${barNumberOf(measure)}, on every staff`
    : `${meter}, on every staff`);
}

// instrumentOptions is the catalogue as the picker wants it: one option per
// instrument, carrying the heading it belongs under.
//
// The value is the sound id and not the name, because the id is what says
// which instrument this is. Two of them are called "timpani" and several
// are called some kind of guitar; the names are for reading and the id is
// what gets sent back and written into the file.
let instrumentCatalogue = null;
async function instrumentOptions() {
  if (!instrumentCatalogue) {
    const d = await (await fetch("/api/instruments")).json();
    instrumentCatalogue = d.instruments || [];
  }
  return instrumentCatalogue.map((x) => ({
    // The way it is written down travels with the instrument, because
    // that is how it is chosen: "guitar — notation and tablature" is one
    // thing somebody picks, not an instrument and then a setting.
    value: x.written ? x.sound + "/" + x.written : x.sound,
    label: x.name, group: x.group,
  }));
}

// keepOrMove asks what becomes of the music on the staves when they are
// given an instrument that reads in another key: moved, so that it sounds
// as it does now, or kept as it is written, because it was written for the
// new instrument all along — an alto part that arrived on a piano staff.
// "move", "keep", or null for neither. Nothing is asked where there is no
// music to move or the key it is read in stays the same.
async function keepOrMove(staves, sound) {
  await instrumentOptions();
  const to = instrumentCatalogue.find((x) => x.sound === sound);
  const parts = state.info?.parts || [];
  const differs = staves.some((n) => parts[n] && parts[n].notes > 0 &&
    (parts[n].transposeSemitones || 0) !== (to?.semitones || 0));
  if (!differs) return "move";
  return ask({
    title: t("Instrument"),
    label: t("The notes already on the staff"),
    note: (to?.name || instrumentNamed(sound)) + " — " +
      t("reads in another key. Moving the notes keeps the music sounding as it does; keeping them says it is already written for this instrument, and only how it plays back changes."),
    value: "move",
    options: [
      { value: "move", label: t("Transpose them, so the music sounds the same") },
      { value: "keep", label: t("Keep them as written, key signature and all") },
    ],
  });
}

async function setInstrumentDialog() {
  const options = await instrumentOptions();
  const part = state.selection?.part ?? 0;
  const staff = state.info?.parts?.[part];
  const v = await ask({
    title: "Instrument",
    label: staff ? `What ${staff.name} plays` : "Instrument",
    value: staff?.sound || "keyboard.piano",
    note: "Sets the clef, the transposition and the range it is checked " +
          "against, as well as what it is played with. Type to search.",
    search: true,
    options,
  });
  if (v === null) return;
  const how = await keepOrMove([part], soundChosen(v).sound);
  if (how === null) return;
  // Changing what a staff is, which is not the same question as how it
  // is written: that is Staff ▸ Write as tablature, on the staff itself.
  await setStaffProperty("sound", soundChosen(v).sound, false,
    how === "keep" ? { keep: "written" } : null);
}

// INSTRUMENT_KEYS are the keys an instrument can be in: what is sent for
// each, what it is called, and how far above a C its note is, in steps of
// the staff and in semitones. Both, because the semitones say what is heard
// and the steps how it is spelled: six semitones is F sharp here and would
// be G flat a step further on.
const INSTRUMENT_KEYS = [
  { name: "C", shown: "in C", steps: 0, semis: 0 },
  { name: "Db", shown: "in D♭", steps: 1, semis: 1 },
  { name: "D", shown: "in D", steps: 1, semis: 2 },
  { name: "Eb", shown: "in E♭", steps: 2, semis: 3 },
  { name: "E", shown: "in E", steps: 2, semis: 4 },
  { name: "F", shown: "in F", steps: 3, semis: 5 },
  { name: "F#", shown: "in F♯", steps: 3, semis: 6 },
  { name: "G", shown: "in G", steps: 4, semis: 7 },
  { name: "Ab", shown: "in A♭", steps: 5, semis: 8 },
  { name: "A", shown: "in A", steps: 5, semis: 9 },
  { name: "Bb", shown: "in B♭", steps: 6, semis: 10 },
  { name: "B", shown: "in B", steps: 6, semis: 11 },
];

// INSTRUMENT_OCTAVES are which of that note it is, counted in octaves down
// from the one just under what is written: 0 is a trumpet's B flat, 1 a
// tenor saxophone's, 2 a sousaphone's, and -1 the small clarinet's E flat
// above. From a glockenspiel to a contrabass clarinet.
const INSTRUMENT_OCTAVES = [-2, -1, 0, 1, 2, 3];

// heardIn is what a written middle C sounds as on an instrument in a key,
// so many octaves down: the pitch by name, which is what the staff is
// asked for, and how far from the C it is.
function heardIn(key, down) {
  const below = key.semis === 0 ? down : down + 1;
  const steps = key.steps - 7 * below;
  return {
    name: key.name + (4 + Math.floor(steps / 7)),
    steps, semis: key.semis - 12 * below,
  };
}

// instrumentKeyOf reads a staff's transposition back into those two
// answers, which is what the dialog opens on.
function instrumentKeyOf(semitones) {
  const pc = ((semitones % 12) + 12) % 12;
  const key = INSTRUMENT_KEYS.findIndex((k) => k.semis === pc);
  const below = Math.round((pc - semitones) / 12);
  return { key, down: pc === 0 ? below : below - 1 };
}

// intervalSaid is an interval in words: "a major ninth lower".
//
// Made of pieces that are each looked up, so that it can be said in
// another language without a line in the dictionary for every interval at
// every octave.
function intervalSaid(steps, semis) {
  if (steps === 0 && semis === 0) return t("as written");
  const way = t(steps > 0 || (steps === 0 && semis > 0) ? "higher" : "lower");
  const octaves = Math.floor(Math.abs(steps) / 7);
  const within = Math.abs(steps) % 7;
  const size = Math.abs(semis) - 12 * octaves;
  const named = [
    null,
    { 1: "a minor second", 2: "a major second" },
    { 3: "a minor third", 4: "a major third" },
    { 5: "a perfect fourth", 6: "an augmented fourth" },
    { 6: "a diminished fifth", 7: "a perfect fifth" },
    { 8: "a minor sixth", 9: "a major sixth" },
    { 10: "a minor seventh", 11: "a major seventh" },
  ][within];
  const many = ["", "an octave", "two octaves", "three octaves",
                "four octaves"][octaves] || `${octaves} octaves`;
  // Written out, each of them, and not put together from the one above:
  // these are the words the dictionary is looked up by.
  const manyAnd = ["", "an octave and", "two octaves and",
                   "three octaves and", "four octaves and"][octaves] ||
    `${octaves} octaves and`;
  const ninth = { 1: "a minor ninth", 2: "a major ninth" }[size];
  const name = (named && named[size]) || `${size} semitones`;
  let words;
  if (within === 0) words = t(many);
  else if (octaves === 0) words = t(name);
  else if (octaves === 1 && within === 1 && ninth) words = t(ninth);
  else words = t(manyAnd) + " " + t(name);
  return words + " " + way;
}

// instrumentKeyDialog sets the key a staff's instrument is in, by itself.
//
// Set instrument… brings a key with it, and that was the only way to get
// one: a staff could be in B flat only if the list had an instrument that
// was. A band writes its euphonium and its sousaphone in B flat in the
// treble clef, the list had both at concert pitch, and the part that read
// no flats sat on a staff that printed two — which could only be taken
// off by changing the key of the whole piece.
async function instrumentKeyDialog() {
  const part = state.selection?.part ?? 0;
  const staff = state.info?.parts?.[part];
  if (!staff) return;
  if (staff.clef === "percussion") {
    status("A drum staff reads no pitches, so it is in no key");
    return;
  }
  const dlg = $("#instkey");
  const note = $("#instkey-note");
  const octave = $("#instkey-octave");
  $("#instkey-where").textContent = staff.name ? staff.name + "." : t("This staff.");

  note.innerHTML = INSTRUMENT_KEYS.map((k, i) =>
    `<option value="${i}">${escapeHTML(t(k.shown))}</option>`).join("");
  const fill = (down) => {
    const key = INSTRUMENT_KEYS[Number(note.value)];
    octave.innerHTML = INSTRUMENT_OCTAVES.map((d) => {
      const h = heardIn(key, d);
      return `<option value="${d}">` +
        `${escapeHTML(intervalSaid(h.steps, h.semis))}</option>`;
    }).join("");
    octave.value = String(down);
  };
  const now = instrumentKeyOf(staff.transposeSemitones || 0);
  note.value = String(now.key);
  fill(Math.min(3, Math.max(-2, now.down)));
  // Another key, the same distance down: a staff a tone below what it
  // reads, changed to E flat, is the sixth below and not the third above.
  note.onchange = () => fill(Number(octave.value));

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  if (answer !== "ok") {
    status("Ready");
    return;
  }

  const key = INSTRUMENT_KEYS[Number(note.value)];
  const heard = heardIn(key, Number(octave.value));
  const res = await fetch(
    `/api/staff?part=${part}&transposition=${encodeURIComponent(heard.name)}`,
    { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not change the staff: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status(`${staff.name || t("This staff")}: ${t(key.shown)}, ` +
    intervalSaid(heard.steps, heard.semis));
}

// openBarlinePicker asks what the clicked barline should be.
async function openBarlinePicker(bar) {
  // The open repeat in front of the first bar, which is the bar's own and
  // not a barline between two bars: it can be there or not, and nothing
  // else. See model.Measure.OpenRepeat.
  if (bar.before) {
    const keep = await ask({
      title: `Before bar ${barNumberOf(bar.measure)}`,
      label: "Draw it as",
      value: "repeat-start",
      options: [
        { value: "repeat-start", label: "Open repeat" },
        { value: "single", label: "Nothing — take the repeat away" },
      ],
    });
    if (keep === null || keep === "repeat-start") return;
    const p = new URLSearchParams({
      part: String(bar.part), measure: String(bar.measure), style: keep, before: "1",
    });
    const res = await fetch("/api/barline?" + p.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not change it: " + (await res.text()).trim());
      return;
    }
    await refreshScore();
    status("Open repeat taken away");
    return;
  }
  const v = await ask({
    title: `Barline after bar ${barNumberOf(bar.measure)}`,
    label: "Draw it as",
    value: bar.style,
    note: "A repeat sends the player back to the matching open repeat.",
    options: [
      // Another staff's barline on this one is drawn dashed, and is asked
      // for as that: with only "Single" to choose, there was no telling
      // how to bring back a dashed line that had been made invisible.
      { value: "single", label: bar.anothers ? "Dashed" : "Single" },
      { value: "double", label: "Double" },
      { value: "final", label: "Final" },
      { value: "repeat-start", label: "Open repeat" },
      { value: "repeat-end", label: "Close repeat" },
      { value: "repeat-both", label: "Close then open" },
      // One staff's, where the staves count in meters of their own: the
      // dashed line that shows the alto where the bass's bar ends can be
      // taken off the alto and left on the bass.
      { value: "none",
        label: state.info?.polymetric ? "Invisible on this staff" : "Invisible" },
      // Not a way of drawing it: a way of not having it. Invisible still
      // ends a bar and still counts as one; this makes the two bars one.
      // Not offered where the staves count in meters of their own: the
      // line is where one of them ends a bar, and it cannot be taken away.
      ...(state.info?.polymetric ? [] :
        [{ value: "remove", label: "Remove it — join the two bars" }]),
    ],
  });
  if (v === null) return;

  if (v === "remove") {
    const res = await fetch("/api/joinmeasure?measure=" + bar.measure,
                            { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    clearSelection();
    await refreshScore();
    status(`Bars ${barNumberOf(bar.measure)} and ${barNumberOf(bar.measure + 1)} are now one`);
    return;
  }

  const p = new URLSearchParams({
    part: String(bar.part), measure: String(bar.measure), style: v,
  });
  const res = await fetch("/api/barline?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not change it: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status("Barline changed");
}

// lyricsDialog types a whole verse at once, which is how NoteWorthy asks for
// words and is still the quickest way anyone has found.
async function lyricsDialog() {
  const parts = state.info?.parts || [];
  if (!parts.length) return;

  const dlg = $("#lyrics");
  const staff = $("#lyrics-staff");
  const verse = $("#lyrics-verse");
  const text = $("#lyrics-text");
  const count = $("#lyrics-count");

  staff.innerHTML = parts
    .map((p, i) => `<option value="${i}">${escapeHTML(p.name || "Staff " + (i + 1))}</option>`)
    .join("");
  staff.value = String(state.selection?.part ?? 0);
  verse.value = "1";

  // Whatever is already there comes back as it would be typed, so a verse is
  // corrected rather than written again.
  const load = async () => {
    const p = new URLSearchParams({ part: staff.value, verse: verse.value });
    const res = await fetch("/api/getlyrics?" + p.toString());
    if (!res.ok) return;
    const d = await res.json();
    text.value = d.text || "";
    count.textContent = `${d.notes} note${d.notes === 1 ? "" : "s"} to sing on` +
      (d.verses > 1 ? ` · ${d.verses} verses written so far` : "");
  };
  await load();
  staff.onchange = load;
  verse.onchange = load;

  const chosen = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue === "ok");
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
    // The caret at the end of what is already there, so that opening the
    // box and typing carries the verse on. A textarea focused without
    // being told puts the caret at the front of its text, which turns
    // "press l and keep writing" into words typed in front of the ones
    // already sung.
    setTimeout(() => {
      text.focus();
      text.setSelectionRange(text.value.length, text.value.length);
      text.scrollTop = text.scrollHeight;
    }, 0);
  });
  staff.onchange = null;
  verse.onchange = null;
  if (!chosen) return;

  const p = new URLSearchParams({
    part: staff.value, verse: verse.value, text: text.value,
  });
  const res = await fetch("/api/lyrics?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not set the words: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  await refreshScore();
  status(d.warning ? d.warning
                   : `${d.set} syllable${d.set === 1 ? "" : "s"} written`);
}

// toggleFingering switches the fingering chart on and off.
//
// It is a plugin in the sense that matters: it watches what is playing and
// what is selected, and draws beside them. Nothing else in the editor knows
// it exists, so a chart for the clarinet is a chart, not a change to gscore.
function toggleFingering() {
  fingering.on = !fingering.on;
  fingering.last = null;
  // Default to the first staff that has a chart, so switching it on shows
  // something rather than "no chart for this staff".
  const parts = state.info?.parts || [];
  if (fingering.on && !fingeringChartFor(parts[fingering.staff]?.instrument)) {
    const i = parts.findIndex((p) => fingeringChartFor(p.instrument));
    if (i >= 0) fingering.staff = i;
  }
  $("#fingering-group").hidden = !fingering.on;
  markFingeringMenu();
  const item = $('[data-action="fingering"] span');
  if (item) item.textContent = fingering.on ? "Hide fingering" : "Show fingering";
  if (fingering.on) {
    updateFingering();
    status("Fingering shown — the note that sounds, as fingers");
  } else {
    status("Ready");
  }
}

// updateFingering draws the chart for whatever is current: the note being
// played, or failing that the one selected.
//
// It is the *written* pitch that is shown, because fingers follow the page. A
// saxophone part written in A is fingered in A whatever note leaves the bell,
// and showing the sounding pitch would teach the wrong thing.
function updateFingering(ev) {
  if (!fingering.on) return;
  const parts = state.info?.parts || [];

  if (ev) {
    // Only the staff being followed. A score has many, and a student is
    // learning one instrument.
    if (ev.part !== fingering.staff) return;
    showFingering(writtenMidiOf(ev), parts[ev.part]?.instrument);
    return;
  }
  const sel = state.selection;
  const part = parts[fingering.staff] || parts[sel?.part ?? 0];
  if (!sel || sel.part !== fingering.staff || sel.ref === null || sel.ref === undefined) {
    fingering.last = null;
    showFingering(null, part?.instrument);
    return;
  }
  const hit = state.hits.find((h) => h.part === sel.part && h.measure === sel.measure);
  const el = hit && (hit.elements || []).find((x) => x.ref === sel.ref);
  if (!el || !el.steps || !el.steps.length) {
    fingering.last = null;
    showFingering(null, part?.instrument);
    return;
  }
  // The staff step is what is on the page; the clef turns it into a pitch,
  // and the sign written on it — or the one the signature gives it — says
  // how far from the plain letter it is. Without that, a player asking for
  // the F sharp in front of them was handed the fingering for F.
  const which = el.steps.length - 1;
  const alter = (el.alters || [])[which] || 0;
  showFingering(midiForStep(part?.clef || "treble", el.steps[which]) + alter,
                part?.instrument);
}

// writtenMidiOf undoes the transposition playback applied, to get back to
// what is printed on the staff.
function writtenMidiOf(ev) {
  const t = state.info?.parts?.[ev.part]?.transposeSemitones || 0;
  return ev.midi - t;
}

// midiForStep turns a staff position into a pitch, mirroring the engraver.
function midiForStep(clef, step) {
  const offsets = { treble: -2, bass: 10, alto: 4, tenor: 6, percussion: 4 };
  const index = step - (offsets[clef] ?? -2);
  // Diatonic index 0 is middle C, not C0: the engraver counts from the
  // middle of the keyboard, because that is where a staff is. Counted from
  // C0 instead, every note came out four octaves below itself — a flute
  // part was answered with "G0, out of the range of this chart", which is
  // true of G0 and says nothing about the G the player is looking at.
  const octave = Math.floor(index / 7) + 4;
  const degree = ((index % 7) + 7) % 7;
  const semis = [0, 2, 4, 5, 7, 9, 11][degree];
  return (octave + 1) * 12 + semis;
}

// nextBeatStyle changes how far the beat marks reach, to the next of the
// three ways: the arrows alone, a line down from each through every staff,
// a band of colour for each beat. It is what a click on an arrow does.
//
// Over the top staff an arrow says where the beat is on the top staff. To
// read a bass at the foot of the system against it, counting six to the
// others' seven, the beat has to be seen down there as well.
async function nextBeatStyle() {
  const res = await fetch("/api/view?beatstyle=next", { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not change the beat marks: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  state.view.beatstyle = d.beatstyle || "arrows";
  await refreshScore();
  status({
    lines: "Beats marked with a line down every staff — click an arrow again for bands of colour",
    bands: "Beats marked with bands of colour — click an arrow again for the arrows alone",
  }[state.view.beatstyle] ||
    "Beats marked with arrows — click one to draw them down every staff");
}

// setView turns one of the drawing options on or off. These change how the
// score is drawn, not what it says, so they belong to the view and not to the
// file.
async function setView(what, on) {
  const res = await fetch(`/api/view?${what}=${on ? 1 : 0}`, { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not change the view");
    return;
  }
  const d = await res.json();
  state.view.names = !!d.names;
  state.view.numbers = !!d.numbers;
  state.view.multirest = !!d.multirest;
  state.view.tempomark = !!d.tempomark;
  state.view.beatmarks = !!d.beatmarks;
  state.view.concert = !!d.concert;
  markViewTicks();
  await refreshScore();
  const said = {
    names: on ? "Staff names shown" : "Staff names hidden",
    numbers: on ? "Bar numbers shown" : "Bar numbers hidden",
    // Said in full, because what it does to the page is not obvious from
    // the words: the bars are still there, and still played.
    multirest: on
      ? "Bars of rest counted — they are still there, and still played"
      : "Every bar drawn",
    // Said in full too: taking the mark off does not change the speed.
    tempomark: on
      ? "Tempo marking shown"
      : "Tempo marking hidden — the piece still plays at that speed",
    // Said in full as well, because what it draws is not notation and
    // nobody should print it by accident.
    beatmarks: on
      ? "Beats marked — an arrow over every beat, to read by rather than to print"
      : "Beat marks hidden",
    // Said in full as well: what is stored has not changed, and writing
    // on a transposing staff still goes in as what its player reads.
    concert: on
      ? "Shown as it sounds — the parts are still written as they are read"
      : "Shown as each player reads it",
  };
  status(said[what] || "Ready");
}

// syncView reads back how the core says this score is being looked at.
//
// A .gscore carries the drawing options it was saved with — which staff
// names, which marks, pages or strip, and the colours — and the core applies
// them as it reads the file. Without this the editor would go on showing the
// ticks and the mode of the score before it, and the menus would disagree
// with the page.
//
// It is read rather than pushed because the core is where the answer is: for
// every other reason the editor reloads, the two already agree and this
// re-asserts what is already true.
async function syncView() {
  try {
    const d = await (await fetch("/api/view", { method: "POST" })).json();
    state.view.names = !!d.names;
    state.view.numbers = !!d.numbers;
    state.view.multirest = !!d.multirest;
    state.view.tempomark = !!d.tempomark;
    state.view.beatmarks = !!d.beatmarks;
    state.view.concert = !!d.concert;
    state.colourNotes = !!d.colourNotes;
    if (d.mode) {
      const mode = d.mode === "page" ? "page" : "strip";
      // The phone layout is a strip whatever the score says, and what it
      // says is kept for when the layout goes. See setPhoneLayout.
      if (onPhone()) state.modeBeforePhone = mode;
      else state.mode = mode;
    }
    markViewTicks();
    markMode();
  } catch (_) {
    /* No answer: the ticks go on saying what they said, which is better
       than a menu that has gone blank. */
  }
}

function markViewTicks() {
  const n = $("#names-tick"), m = $("#numbers-tick"), r = $("#multirest-tick");
  const c = $("#concert-tick"), t = $("#tempomark-tick");
  const b = $("#beatmarks-tick");
  if (n) n.textContent = state.view.names ? "✓" : "";
  if (m) m.textContent = state.view.numbers ? "✓" : "";
  if (r) r.textContent = state.view.multirest ? "✓" : "";
  if (t) t.textContent = state.view.tempomark ? "✓" : "";
  if (b) b.textContent = state.view.beatmarks ? "✓" : "";
  if (c) c.textContent = state.view.concert ? "✓" : "";
  const k = $("#metronome-tick");
  if (k) k.textContent = state.metronome ? "✓" : "";
  const nc = $("#notecolours-tick");
  if (nc) nc.textContent = state.colourNotes ? "✓" : "";
  const rv = $("#review-tick");
  if (rv) rv.textContent = state.review.show ? "✓" : "";
  const pk = $("#playkeys-tick");
  if (pk) pk.textContent = playKeys.on ? "✓" : "";
  markMouseWrites();
  const pn = $("#piano-tick");
  if (pn) pn.textContent = state.piano ? "✓" : "";
  const lt = $("#letter-tick");
  if (lt) lt.textContent = state.letters ? "✓" : "";
}

// markMouseWrites makes the Insert menu's entry name the way it goes to:
// "Write with the mouse" while the mouse points, and "Write with the
// keyboard" while it writes.
//
// It was one name with a tick beside it. The menu bar a Mac draws is given
// each entry's words and not its tick, so there the entry read the same
// either way, and somebody who had chosen it saw nothing that would take
// them back.
function markMouseWrites() {
  const label = $("#mouse-writes-label");
  if (!label) return;
  const says = state.mouseWrites ? "Write with the keyboard" : "Write with the mouse";
  // In English, for the dictionary to put into the language in force: the
  // words are then kept by it, and follow a change of language.
  if ((label.firstChild?.gscoreEnglish ?? label.textContent).trim() === says) return;
  label.textContent = says;
  if (typeof translateDOM === "function") translateDOM(label);
}

// setMouseWrites switches between pointing and writing, and remembers which.
//
// Remembered here rather than with the score, because it is a fact about
// how somebody works and not about the music: open another file and the
// mouse should still do what it did a moment ago.
function setMouseWrites(on) {
  state.mouseWrites = !!on;
  try {
    localStorage.setItem("mousewrites", on ? "1" : "0");
  } catch (_) {
    /* a private window may refuse; it still holds for this session */
  }
  markViewTicks();
  // The entry has changed its name, and the application's own menu bar is
  // made from the names.
  rebuildNativeMenus();
  status(on
    ? "Writing with the mouse — a click writes a note, shift-click picks music up, and the band above a bar picks the bar"
    : "Pointing with the mouse — a click picks music up, and the keyboard writes");
}

// loadMouseWrites brings back what was chosen last time.
function loadMouseWrites() {
  try {
    state.mouseWrites = localStorage.getItem("mousewrites") === "1";
  } catch (_) {
    /* the default stands */
  }
  markViewTicks();
}

// setMetronome turns the click on the beat on or off, and remembers which.
//
// Remembered the same way and for the same reason as the mouse: somebody
// practising with a click wants it still there when they open the next
// piece, and somebody who has never asked for one should never get one.
//
// It takes effect at the next play rather than in the middle of this one.
// Starting a click halfway through a bar is a click out of time, and a
// metronome out of time is the one thing a metronome must not be.
function setMetronome(on) {
  state.metronome = !!on;
  try {
    localStorage.setItem("metronome", on ? "1" : "0");
  } catch (_) {
    /* a private window may refuse; it still holds for this session */
  }
  markViewTicks();
  status(on
    ? (state.playing
      ? "Metronome on — it starts with the next play"
      : "Metronome on — a click on every beat while the music plays")
    : "Metronome off");
}

// loadMetronome brings back what was chosen last time.
function loadMetronome() {
  try {
    state.metronome = localStorage.getItem("metronome") === "1";
  } catch (_) {
    /* off, which is the default */
  }
  markViewTicks();
}

// chordSymbolDialog writes a chord over the music.
//
// It shows what it is about to write: the same engraver draws the picture in
// the box and the symbol on the page, so what you see is what lands there.
// Typing is also the only way to find out what the program makes of "C7#9"
// without writing it into the score first.
//
// The name and the diagram are separate: either, or both. And it does not
// ask for a note — the bar being selected is enough, and the symbol goes on
// the first thing in it, which is where a chord that governs a bar belongs.
async function chordSymbolDialog() {
  const sel = state.selection;
  if (!sel) {
    status("Click a bar first — the chord goes above it");
    return;
  }
  const dlg = $("#chord");
  const name = $("#chord-name");
  const frets = $("#chord-frets");
  const useName = $("#chord-show-name");
  const useFrame = $("#chord-show-frame");
  const image = $("#chord-image");

  // What is there already, so changing a chord is changing it and not
  // typing it again.
  const had = chordAt(sel);
  name.value = had.name;
  frets.value = had.frets;
  useName.checked = had.name !== "" || had.frets === "";
  useFrame.checked = had.frets !== "";

  // The fingering is filled in from the name until somebody types their
  // own, and then it is theirs. Clearing the field asks for the suggestion
  // again.
  let suggested = frets.value;
  let timer = null;

  const suggest = async () => {
    const text = name.value.trim();
    if (text === "" || (frets.value !== "" && frets.value !== suggested)) {
      return; // nothing to go on, or a fingering of their own
    }
    const res = await fetch("/api/chordfingering?chord=" + encodeURIComponent(text));
    if (!res.ok) return;
    const d = await res.json();
    if (frets.value !== "" && frets.value !== suggested) return; // typed meanwhile
    suggested = d.frets || "";
    frets.value = suggested;
  };

  // Drawn into the page rather than loaded as an image, so the music font
  // the page has reaches it: in an image the sharp of C#7 was a box. The
  // answers can come back out of order, so the last one asked for wins.
  let asked = 0;
  const draw = async () => {
    const p = new URLSearchParams({ chord: name.value.trim(), space: "13" });
    if (!useName.checked) p.set("name", "0");
    if (useFrame.checked && frets.value.trim() !== "") {
      p.set("frame", frets.value.trim());
    }
    frets.disabled = !useFrame.checked;
    const mine = ++asked;
    const res = await fetch("/api/chordpreview?" + p.toString());
    if (!res.ok || mine !== asked) return;
    image.innerHTML = await res.text();
    $("#chord-frets-label").style.opacity = useFrame.checked ? "" : ".5";
  };
  // A moment behind the typing: a request a keystroke is a request a
  // keystroke, and the picture only has to keep up with the eye.
  const later = () => {
    if (timer) clearTimeout(timer);
    timer = setTimeout(async () => {
      await suggest();
      draw();
    }, 150);
  };
  name.addEventListener("input", later);
  frets.addEventListener("input", draw);
  // The signs no keyboard has, put in where the cursor is.
  const signs = $$("#chord-signs [data-sign]");
  const putSign = (ev) => {
    const sign = ev.currentTarget.dataset.sign;
    const at = name.selectionStart ?? name.value.length;
    const to = name.selectionEnd ?? at;
    name.value = name.value.slice(0, at) + sign + name.value.slice(to);
    name.focus();
    name.setSelectionRange(at + sign.length, at + sign.length);
    later();
  };
  signs.forEach((b) => b.addEventListener("click", putSign));
  // Turning the diagram on with nothing in the field asks for the shape of
  // whatever has been typed.
  const onFrame = async () => {
    if (useFrame.checked && frets.value.trim() === "") await suggest();
    draw();
  };
  useFrame.addEventListener("change", onFrame);
  useName.addEventListener("change", draw);
  draw();

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      if (timer) clearTimeout(timer);
      name.removeEventListener("input", later);
      frets.removeEventListener("input", draw);
      useFrame.removeEventListener("change", onFrame);
      useName.removeEventListener("change", draw);
      signs.forEach((b) => b.removeEventListener("click", putSign));
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
    setTimeout(() => name.focus(), 0);
  });
  if (answer === "cancel" || answer === "") return;

  if (answer === "remove") {
    await markChord({ chord: "none" }, "Chord symbol removed");
    return;
  }

  const text = name.value.trim();
  const frame = frets.value.trim();
  if ((!useName.checked || text === "") && (!useFrame.checked || frame === "")) {
    await markChord({ chord: "none" }, "Chord symbol removed");
    return;
  }
  const params = { chord: text };
  if (!useName.checked) params.name = "0";
  if (useFrame.checked && frame !== "") params.frame = frame;
  await markChord(params,
    useName.checked && text !== ""
      ? (params.frame ? text + " with a diagram" : text)
      : "Chord diagram");
}

/*
 * The cover and the stamp.
 *
 * Sent as they are picked rather than when the dialog is saved, because
 * they are not words: a file is chosen once and either it is in the score
 * or it is not, and holding it until Save would mean holding megabytes of
 * picture in the page waiting for a button.
 */

// showArtwork says what the score is carrying, so the dialog does not open
// with two empty file pickers and no way of telling whether there is a
// cover already.
// showOneArtwork says what one of the two is now.
//
// art is null where there is none: the field is left out of the score's
// own answer when it is empty, so "absent" and "gone" have to be told
// apart by the caller rather than guessed at here.
function showOneArtwork(which, art) {
  const el = $("#score-about-" + which + "-is");
  if (el) {
    el.textContent = art && art.format
      ? `${art.format.toUpperCase()}, ${Math.round((art.bytes || 0) / 1024)} kB` +
        " — choose another to replace it"
      : (which === "cover" ? "No cover." : "No stamp.");
  }
  if (which === "stamp") {
    const al = $("#score-about-stamp-align");
    if (al) al.value = (art && art.align) || "center";
  }
}

// showArtwork says what the score is carrying, from its own answer, where
// a picture that is not there is a field that is not sent.
function showArtwork(i) {
  showOneArtwork("cover", i.cover || null);
  showOneArtwork("stamp", i.stamp || null);
}

// sendArtwork puts one picture into the score.
async function sendArtwork(which, file) {
  if (!file) return;
  const q = which === "stamp"
    ? "?align=" + encodeURIComponent($("#score-about-stamp-align").value)
    : "";
  const res = await fetch(`/api/${which}${q}`,
    { method: "POST", body: await file.arrayBuffer() });
  if (!res.ok) {
    tellRefusal("Could not use it: " + (await res.text()).trim());
    return;
  }
  const d = await res.json().catch(() => ({}));
  showOneArtwork(which, { format: d.format, bytes: d.bytes, align: d.align });
  status(which === "cover" ? "Cover page set" : "Final stamp set");
}

// symbolPictureDialog makes a symbol out of a picture, as it is.
//
// The drawing window is for drawing: a grid of ink and nothing. A
// photograph or a publisher's device put through it is reduced to one bit
// and then has to be repaired square by square, which is not editing. This
// keeps the picture — an SVG as outlines, anything else as its own colours
// — and leaves how large it is drawn to the score, where a corner handle
// settles it.
async function symbolPictureDialog() {
  const dlg = $("#sympic");
  const name = $("#sympic-name");
  const why = $("#sympic-why");
  if (!dlg || !name) return;
  why.hidden = true;
  name.value = "";

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.returnValue = "";
    dlg.showModal();
    setTimeout(() => name.focus(), 0);
  });
  if (answer !== "ok") return;

  const given = name.value.trim();
  if (!given) {
    status("A symbol needs a name to be inserted by");
    return;
  }
  await pickSymbolPicture(given);
}

// pickSymbolPicture asks for the file and registers what comes back.
//
// Through the platform's dialog where there is one, as every other picture
// in this program is: a hidden file box does nothing at all in the native
// window.
async function pickSymbolPicture(name) {
  if (state.info?.local) {
    const res = await fetch(
      "/api/pickfile?symbolpicture=1&name=" + encodeURIComponent(name),
      { method: "POST" });
    if (res.ok) {
      const d = await res.json();
      if (d.cancelled) {
        status("Ready");
        return;
      }
      await afterSymbolPicture(d);
      return;
    }
    // Served rather than local, or no dialog to be had: the file box is
    // what a browser answers with.
  }
  const box = $("#sympic-file");
  if (!box) return;
  box.onchange = async () => {
    const file = box.files && box.files[0];
    box.value = "";
    if (!file) return;
    const res = await fetch(
      "/api/symbolpicture?name=" + encodeURIComponent(name),
      { method: "POST", body: await file.arrayBuffer() });
    if (!res.ok) {
      tellRefusal("Could not use that picture: " + (await res.text()).trim());
      return;
    }
    await afterSymbolPicture(await res.json());
  };
  box.click();
}

async function afterSymbolPicture(d) {
  if (!d || !d.name) return;
  // The palette is where a symbol is inserted from, and it has just gained
  // one — the same two steps a pack import takes.
  await loadInfo();
  await openPalette();
  status(`${d.name} is ready — pick it from the palette, ` +
         "then drag a corner to size it");
}

/*
 * A picture off the clipboard, used as a symbol.
 *
 * The other door needs a file: something copied out of another program has
 * to be saved to the disk first and then chosen from a box, which is two
 * steps that exist only because nobody wrote this one. Asked for as "so I
 * do not have to go through an on-disc image all the time".
 *
 * It is not named. A picture pasted in is a picture somebody is in the
 * middle of placing, and stopping to invent a name for it is the thing that
 * makes the trip through the disk feel short by comparison — so the server
 * makes a UUID and the palette shows the picture, which is what anybody
 * actually picks it by.
 */

async function symbolFromClipboard() {
  const picture = await clipboardPicture();
  if (picture) {
    await useClipboardPicture(picture);
    return;
  }
  // Nothing could be read. Reading the clipboard outright is a permission
  // the browser may refuse and the native window may not offer at all, but
  // a paste the person asks for themselves carries the same picture — so
  // the next one is taken as the answer to this.
  state.pastingSymbol = true;
  status("Press " + shortcutText("Mod+v", true) + " to paste the picture in");
}

// clipboardPicture is the picture on the clipboard, where it can be read.
//
// Null for every way it can fail — no such interface, permission refused,
// nothing on the clipboard, nothing on it that is a picture — because the
// caller does the same thing in all of them.
async function clipboardPicture() {
  try {
    if (!navigator.clipboard || !navigator.clipboard.read) return null;
    for (const item of await navigator.clipboard.read()) {
      const type = (item.types || []).find((t) => t.startsWith("image/"));
      if (type) return await item.getType(type);
    }
  } catch {
    // Refused, or there is nothing there. Either way there is nothing to
    // be had this way.
  }
  return null;
}

// pictureInPaste is the picture carried by a paste, where it carries one.
function pictureInPaste(e) {
  for (const item of e.clipboardData?.items || []) {
    if (item.kind === "file" && (item.type || "").startsWith("image/")) {
      const file = item.getAsFile();
      if (file) return file;
    }
  }
  return null;
}

// useClipboardPicture registers it and puts it in.
//
// Straight into the score where the cursor is standing, because this is on
// the Insert menu and the whole of what was asked for is fewer steps: a
// picture pasted in is a picture somebody is placing, not one they are
// filing. Where there is nowhere to put it the palette opens instead, as it
// does for a picture off the disk, and it can be put in from there.
async function useClipboardPicture(blob) {
  if (!blob.size) {
    status("There is no picture on the clipboard");
    return;
  }
  const res = await fetch("/api/symbolpicture?auto=1", {
    method: "POST", body: await blob.arrayBuffer(),
  });
  if (!res.ok) {
    tellRefusal("Could not use that picture: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  if (!d || !d.name) return;
  await loadInfo();
  if (!state.selection) {
    await openPalette();
    status("The picture is in the palette — click the bar to put it in, " +
           "then pick it");
    return;
  }
  await insertSymbol(d.name);
  status("Pasted in — drag a corner to size it");
}

// pickArtwork asks for a picture and puts it into the score.
//
// Through the native dialog where there is one, exactly as the symbol
// importer does. A hidden <input type="file"> does nothing at all in the
// native window — the shell puts no panel up — so a bare file box sat
// there doing nothing with no way to tell why. Reported as "I click on
// Choose file and I don't see anything happening", which is precisely what
// it looked like.
async function pickArtwork(which) {
  if (state.info?.local) {
    const q = which === "stamp"
      ? "&align=" + encodeURIComponent($("#score-about-stamp-align").value)
      : "";
    const res = await fetch(`/api/pickfile?artwork=${which}${q}`,
      { method: "POST" });
    if (res.ok) {
      const d = await res.json();
      if (d.cancelled) {
        status("Ready");
        return;
      }
      showOneArtwork(which, d);
      status(which === "cover" ? "Cover page set" : "Final stamp set");
      return;
    }
    // Served rather than local, or no dialog to be had: fall through to
    // the file box, which is what a browser answers with.
  }
  $("#score-about-" + which).click();
}

// clearArtwork takes one away.
async function clearArtwork(which) {
  const res = await fetch(`/api/${which}?clear=1`, { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not remove it: " + (await res.text()).trim());
    return;
  }
  showOneArtwork(which, null);
  status(which === "cover" ? "Cover removed" : "Stamp removed");
}

// setupArtwork wires the two pickers and the alignment, once.
function setupArtwork() {
  for (const which of ["cover", "stamp"]) {
    const input = $("#score-about-" + which);
    if (!input || input.dataset.wired) continue;
    input.dataset.wired = "1";
    input.onchange = async () => {
      await sendArtwork(which, input.files && input.files[0]);
      input.value = "";
    };
    const pick = $("#score-about-" + which + "-pick");
    if (pick) pick.onclick = () => void pickArtwork(which);
    const clear = $("#score-about-" + which + "-clear");
    if (clear) clear.onclick = () => void clearArtwork(which);
  }
  const al = $("#score-about-stamp-align");
  if (al && !al.dataset.wired) {
    al.dataset.wired = "1";
    // On its own, for a stamp already there: moving it from the middle to
    // the right should not mean finding the file again.
    al.onchange = async () => {
      const res = await fetch("/api/stamp?align=" + encodeURIComponent(al.value),
        { method: "POST" });
      if (res.ok) status("Stamp moved");
    };
  }
}

// markChord writes the symbol where the selection says, which is the note
// picked up or, failing that, the first thing in the bar.
async function markChord(params, said) {
  const sel = state.selection;
  const at = hasSelection() && sel.at > 0 ? sel.at : 1;
  const p = new URLSearchParams({
    part: String(sel.part), measure: String(sel.measure), at: String(at),
    ...params,
  });
  withVoice(p, sel.voice);
  const res = await fetch("/api/chordsymbol?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not write it: " + (await res.text()).trim());
    return;
  }
  const d = await res.json().catch(() => ({}));
  await refreshScore();
  markSelection();
  // A second chord over a rest split the rest in two, so that each chord
  // has its own place: worth saying, since the bar now looks different.
  status(d.split ? `${said} — the rest was split in two, this chord over the second half`
                 : said);
}

// chordAt is what is written over the selection already — the name and the
// fingering apart, which is how the dialog holds them.
function chordAt(sel) {
  const empty = { name: "", frets: "" };
  if (!sel) return empty;
  const hit = state.hits.find(
    (h) => h.part === sel.part && h.measure === sel.measure);
  const els = (hit && hit.elements) || [];
  const el = els.find((e) => e.ref === sel.ref) || els[0];
  if (!el) return empty;
  return { name: el.chord || "", frets: el.chordFrets || "" };
}

// textPlace is where words go: beside what is picked up, or where the
// cursor is in a bar where nothing is.
//
// It used to need a note picked up, and said "Click a note first". A new
// score is one empty bar with the cursor in it, and that is exactly where
// somebody wants to write "Intro" or a note to themselves — before there
// is a note to click. The bar's rest holds words as well as a note does.
//
// The cursor stands after an element, so with nothing picked up the words
// go on the one it stands after; standing before the first, on the first.
function textPlace() {
  const sel = state.selection;
  if (!sel || sel.part === undefined || sel.measure === undefined) return null;
  if (hasSelection()) return sel;
  return { ...sel, at: sel.at > 0 ? sel.at : 1 };
}

// textDialog writes words beside the selected note, or where the cursor is.
async function textDialog() {
  if (!textPlace()) {
    status("Click in a bar first — the words go where the cursor is");
    return;
  }
  const dlg = $("#textmark");
  const styles = await (await fetch("/api/textstyles")).json();

  const pick = $("#tm-style");
  pick.innerHTML = styles
    .map((s) => `<option value="${escapeHTML(s.name)}">${escapeHTML(s.label)}</option>`)
    .join("");
  // Words that were picked up by clicking them: the window opens on what
  // they say, in the kind they are and on the side they were put, so that
  // changing them is changing them rather than writing them again. Without
  // it the only way back to a text was to write over the note and hope.
  const editing = state.selection?.textMark || null;
  // The one most words are. Remembered between windows, because somebody
  // writing in the expression markings writes several in a row.
  pick.value = editing ? (editing.style || lastTextStyle) : lastTextStyle;
  richFields();
  richSet(richBoxes["tm-words"], editing && editing.runs,
          editing ? editing.text : "");
  $("#tm-place").value = editing ? (editing.place || "") : "";
  $("#tm-align").value = editing ? (editing.align || "") : "";
  $("#tm-dashes").value = String(editing ? (editing.dashes || 0) : 0);

  // What the choice means, in the words a reader would use rather than as
  // a list of font settings: where it goes and who it is for.
  const describe = () => {
    const s = styles.find((x) => x.name === pick.value);
    if (!s) {
      $("#tm-look").textContent = "";
      return;
    }
    const chosen = $("#tm-place").value;
    const where = chosen === "above" ? "Over the staff"
      : chosen === "below" ? "Under the staff"
      : s.system
      ? "Over the whole system, for everybody"
      : s.place === "below" ? "Under the staff" : "Over the staff";
    const how = [s.italic ? "italic" : "", s.bold ? "bold" : ""]
      .filter(Boolean).join(" and ");
    $("#tm-look").textContent = how ? `${where}, ${how}.` : `${where}.`;
    // And the box is set that way, so that what is typed looks the way
    // this kind is printed and Default has something to go back to.
    const box = richBoxes["tm-words"];
    box.style.fontStyle = s.italic ? "italic" : "normal";
    box.style.fontWeight = s.bold ? "bold" : "normal";
    const at = box.richPicked;
    richShow(box, at && box.contains(at.commonAncestorContainer) ? at : null);
  };
  pick.oninput = describe;
  $("#tm-place").oninput = describe;
  describe();

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    scoreAside(dlg);
    dlg.showModal();
    richBoxes["tm-words"].focus();
  });
  if (answer === "cancel" || answer === "") {
    status("Ready");
    return;
  }

  const sel = textPlace();
  if (!sel) return;
  const runs = richRuns(richBoxes["tm-words"]);
  const words = answer === "remove" ? "" : runs.map((r) => r.text).join("");
  if (answer !== "remove") lastTextStyle = pick.value;
  const p = new URLSearchParams({
    part: String(sel.part), measure: String(sel.measure), at: String(sel.at),
    text: words, style: pick.value, placement: $("#tm-place").value,
    align: $("#tm-align").value,
    dashes: String(Math.max(0, Math.min(200,
      parseInt($("#tm-dashes").value, 10) || 0))),
  });
  // The words go beside the note that was clicked, which is on the line it
  // is on. Left out, a staff whose music is written in the second voice
  // with the first left empty refused every text with "the bar is empty".
  withVoice(p, sel.voice);
  // Plain words need no runs, and leaving them out keeps a score nobody
  // formatted as small and as readable as it was.
  if (answer !== "remove" && runs.some(richFormatted)) {
    p.set("runs", JSON.stringify(runs));
  }
  // Changing the words that were picked up, rather than adding more to the
  // note: a note may carry two, and the other one stays as it is.
  if (editing) p.set("index", String(editing.index));
  const res = await fetch("/api/text?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not write it: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status(words === "" ? "Text removed" : "Text written");
}

// The kind chosen last time. Somebody putting the expression markings into
// a piece writes several in a row, and choosing the same thing each time
// is the sort of asking a program should only do once.
let lastTextStyle = "expression";

// markerDialog puts a rehearsal mark on the current bar, across every staff.
//
// Two kinds, and the difference is what happens next. A mark in the
// sequence is kept as a place and named from where it falls, so putting
// one in before the others moves every letter after it along by itself. A
// mark written out as itself — "1a" at an insert, a word over a chorus —
// is left alone by the sequence and does not advance it.
//
// The sequence is offered first because it is what nearly every mark is.
async function markerDialog() {
  const sel = state.selection;
  if (!sel) {
    status("Click a bar first");
    return;
  }
  // The cursor is standing in the blank bar past the end the moment the
  // last note of the last bar is written, which is exactly when somebody
  // reaches for a letter — and that bar is somewhere to click to carry on
  // writing rather than a bar of the piece, so there is nothing there for
  // a mark to be written over. Said before the question rather than after
  // it: the sequence named the mark, offered it, took the answer and then
  // put "there is no such bar" in the status line, which from the
  // other side of the screen is a letter that was asked for and silently
  // not drawn.
  if (blankBarPastTheEnd(sel.measure)) {
    status("That is the blank bar past the end — click a bar of the music " +
           "to mark it");
    return;
  }
  const style = state.info?.markerStyle || "letters";
  const next = nextMarkerName(sel.measure);
  const bar = String(barNumberOf(sel.measure));
  const here = (state.info?.marks || {})[sel.measure];

  // The bar number is offered here as well as in the window that sets the
  // style, because this is where somebody is standing when they want it:
  // a mark that says which bar it is on is a mark nobody has to think of a
  // name for, and typing the number by hand writes a mark that stops being
  // true the moment a bar is put in before it.
  //
  // It is still one decision about the whole score — half the marks
  // lettered and half numbered would be two systems of names for one set
  // of places — so the label says that is what it does.
  const byBar = style === "bars"
    ? []
    : [{ value: "bars", label: bar + " — the number of its bar, and the rest by theirs" }];

  const v = await ask({
    title: `Rehearsal mark at bar ${barNumberOf(sel.measure)}`,
    label: "Mark",
    value: "auto",
    note: "Written over every staff, because “from B” has to mean the same " +
          "bar to everyone. A mark in the sequence renames itself when " +
          "another is put in before it, and one that says the number of " +
          "its bar follows the bar.",
    options: [
      {
        value: "auto",
        label: next + (style === "bars"
          ? " — the number of this bar" : " — next in the sequence"),
      },
    ].concat(byBar, [
      { value: "custom", label: "Something else…" },
    ]).concat(here ? [{ value: "remove", label: "Take the mark away" }] : []),
  });
  if (v === null) return;

  const p = new URLSearchParams({ measure: String(sel.measure) });
  let said = "";
  switch (v) {
    case "auto":
      p.set("auto", "1");
      said = "Mark " + next;
      break;
    case "bars":
      // The style and the mark in one go: the server takes both, and
      // doing it in two would redraw the score twice over.
      p.set("auto", "1");
      p.set("style", "bars");
      said = "Mark " + bar + " — rehearsal marks are numbered by their bars";
      break;
    case "remove":
      p.set("text", "");
      said = "Mark removed";
      break;
    default: {
      const text = await ask({
        title: `Rehearsal mark at bar ${barNumberOf(sel.measure)}`,
        label: "Call it",
        value: here && here !== next ? here : "",
        note: "Left out of the sequence, so the letters either side of it " +
              "are unaffected.",
      });
      if (text === null) return;
      if (text.trim() === "") return;
      p.set("text", text);
      said = "Mark " + text;
    }
  }

  const res = await fetch("/api/marker?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not set it: " + (await res.text()).trim());
    return;
  }
  // Setting one mark renames the others, so the editor reads the whole
  // score again rather than patching the bar it touched.
  await refreshScore();
  status(said);
}

// markerStyleDialog chooses what the marks in the sequence are called.
//
// A decision about the whole score. A conductor calls the places one way
// through a piece, and half of them lettered and half numbered would be
// two systems of names for one set of places.
async function markerStyleDialog() {
  const now = state.info?.markerStyle || "letters";
  const v = await ask({
    title: "Rehearsal marks",
    label: "Call them",
    value: now,
    note: "Marks written out as themselves keep what they say, whichever " +
          "this is.",
    options: [
      { value: "letters", label: "Letters — A, B, C" },
      { value: "numbers", label: "Numbers — 1, 2, 3" },
      { value: "bars", label: "The number of the bar they stand on" },
    ],
  });
  if (v === null || v === now) return;

  const res = await fetch("/api/marker?style=" + encodeURIComponent(v),
                          { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not set it: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status("Rehearsal marks are " + v);
}

// nextMarkerName is what a mark put at this bar would be called.
//
// Asked of the score rather than counted here, because what a mark is
// called depends on every mark before it in its own movement — and
// because counting the marks already written, which is what this used to
// do, offered the letter after the last one wherever the cursor was. A
// mark put in between B and C was then offered D, and the page read A, B,
// D, C.
function nextMarkerName(at) {
  const style = state.info?.markerStyle || "letters";
  if (style === "bars") return String(barNumberOf(at));

  // How many sequence marks come before this bar. The ones written out as
  // themselves are not places the sequence counts through, so they are
  // not among these.
  const n = (state.info?.sequenced || []).filter((bar) => bar < at).length;
  return style === "numbers" ? String(n + 1) : rehearsalLetter(n);
}

// rehearsalLetter is the nth name in the sequence, counting from zero.
//
// A to Z and then AA, BB, CC — doubling, because a conductor shouting
// "A B" across a hall is not heard as one thing. I is skipped: it reads as
// a one at a glance, which is the one thing a rehearsal mark must never be
// mistaken for in a room where people are also calling out bar numbers.
function rehearsalLetter(n) {
  const letters = "ABCDEFGHJKLMNOPQRSTUVWXYZ"; // no I
  if (n < 0) return "";
  const c = letters[n % letters.length];
  return c.repeat(Math.floor(n / letters.length) + 1);
}

// staffRange reads "2-4" as the staves it names, counted from one the way
// they are numbered down the side of the score.
//
// A dash, an en dash or a comma, because all three are what somebody types
// for a range and none of them is wrong. A single number is a range of one
// staff, which is not a group, and is refused by the caller rather than
// quietly turned into something else.
function staffRange(raw, have) {
  const text = String(raw).trim();
  // Digits and separators, beginning with a digit. Checked before it is
  // split rather than after: splitting "-1-2" throws the sign away and
  // reads it as staves 1 to 2, which is an answer to a question nobody
  // asked.
  if (!/^\d[\d\s,–—-]*$/.test(text)) return null;
  const n = text.split(/[-–—,\s]+/).map((s) => s.trim())
    .filter((s) => s !== "").map(Number);
  if (!n.length || n.some((v) => !Number.isInteger(v) || v < 1 || v > have)) {
    return null;
  }
  const first = Math.min(...n) - 1, last = Math.max(...n) - 1;
  return last > first ? { first, last } : null;
}

// joinStaves draws a brace or a bracket down a run of staves.
//
// Not only a pianist's two. A bracket gathers a family — the strings, the
// woodwind, a rhythm section — and that is most of what it is for, so which
// staves it covers is a question and not an assumption. Selecting across
// the staves answers it; where nothing is selected the question is asked,
// because the old behaviour of silently taking every staff in the score was
// right about as often as it was wrong.
async function joinStaves(symbol) {
  const parts = state.info?.parts || [];
  if (parts.length < 2) {
    status("There is only one staff to join");
    return;
  }
  // Which staves: the ones touched by the selection, or whatever is asked
  // for. Taking a group away is about a group that is already there, so it
  // asks nothing.
  let first = 0, last = parts.length - 1;
  if (state.multi.length) {
    first = Math.min(...state.multi.map((m) => m.part));
    last = Math.max(...state.multi.map((m) => m.part));
  }
  if (last <= first && symbol !== "none") {
    const named = parts.map((p, i) => (i + 1) + " " + (p.name || "Staff " + (i + 1)));
    const answer = await ask({
      title: symbol === "brace" ? "Brace which staves?" : "Bracket which staves?",
      label: "Staves",
      value: "1–" + parts.length,
      note: "A range, as 2–4. Of " + named.join(", ") + ".",
    });
    if (answer === null) return;
    const got = staffRange(answer, parts.length);
    if (!got) {
      status(`${answer} is not a range of two staves or more`);
      return;
    }
    ({ first, last } = got);
  }
  if (last <= first) { first = 0; last = parts.length - 1; }

  const p = new URLSearchParams({
    first: String(first), last: String(last), symbol,
  });
  if (symbol === "brace") p.set("barlines", "1");
  // Staves that all carry one name are one instrument on several staves,
  // and joined they are named once, between them, as a piano's two are —
  // not "Violin" written against each staff of the same violins.
  if (symbol !== "none") {
    const names = new Set(parts.slice(first, last + 1).map((x) => (x.name || "").trim()));
    if (names.size === 1 && [...names][0]) p.set("name", [...names][0]);
  }
  const res = await fetch("/api/group?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not join them: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status(symbol === "none"
    ? "Staves no longer joined"
    : `Staves ${first + 1}–${last + 1} joined with a ${symbol}`);
}

// markFingeringMenu builds the list of staves to follow, since which staff is
// worth watching depends on what is in the score.
function markFingeringMenu() {
  const box = $("#fingering-menu");
  if (!box) return;
  const parts = state.info?.parts || [];
  box.innerHTML =
    `<button data-action="fingering-off"><span>Off</span>` +
    `<kbd>${fingering.on ? "" : "✓"}</kbd></button>` +
    (parts.length ? "<hr>" : "") +
    parts.map((p, i) => {
      const has = !!fingeringChartFor(p.instrument);
      const tick = fingering.on && fingering.staff === i ? "✓" : "";
      return `<button data-fingering-staff="${i}"${has ? "" : " disabled"}>` +
             `<span>${escapeHTML(p.name || "Staff " + (i + 1))}` +
             ` — ${escapeHTML(p.instrument || "no instrument")}</span>` +
             `<kbd>${tick}</kbd></button>`;
    }).join("");

  $$("[data-fingering-staff]").forEach((b) =>
    b.addEventListener("click", () => {
      if (b.disabled) return;
      closeMenus();
      fingering.on = true;
      fingering.staff = Number(b.dataset.fingeringStaff);
      fingering.last = null;
      $("#fingering-group").hidden = false;
      markFingeringMenu();
      updateFingering();
      status("Following " + (state.info?.parts?.[fingering.staff]?.instrument || "that staff"));
    })
  );
}

// openHeaderPicker changes whatever was clicked at the head of a staff.
//
// Where it takes effect is where it was clicked: the one at the very start of
// the piece is the piece's, and the one restated at the head of a later system
// changes things from that bar on. Either way it goes on every staff, because
// a key and a meter belong to the music and not to one player — one staff in
// 4/4 and the next in 2/4 does not mean anything.
async function openHeaderPicker(head) {
  state.selection = {
    ...(state.selection || {}),
    part: head.part, measure: 0, at: 0, step: 0, ref: null,
  };
  switch (head.kind) {
    case "clef":
      await setClefDialog(head.part);
      return;
    case "key":
      await openKeyPicker(head.part, 0);
      return;
    case "time":
      await setTimeDialog(0);
      return;
  }
}

// setStaffLinesDialog changes how many lines a staff is ruled with.
//
// One line is the ordinary way to write a drum that has no pitch, and the
// reason this is here rather than hidden in the importers: a percussion
// staff typed into gscore should be able to look like one.
//
// What is drawn changes and where the notes go does not — the staff keeps
// the height and the positions of a five-line staff — so this can be
// changed back and forth without touching the music.
// printedStaffName is the name drawn in front of a staff: its own, or the
// one name the brace joining it to its neighbour carries for both.
function printedStaffName(info, part) {
  const g = (info?.groups || []).find((g) =>
    g.symbol === "brace" && g.name && part >= g.first && part <= g.last);
  return (g && g.name) || info?.parts?.[part]?.name || "";
}

// nameStaffDialog asks what a staff is called and calls it that.
//
// The name comes from wherever the staff did — "Voice" from a page that
// was read, the instrument's from the list it was chosen in — and there
// was no way to say otherwise short of choosing the instrument again. An
// empty answer takes the name away, and the staff goes by its instrument's.
async function nameStaffDialog(part) {
  const now = printedStaffName(state.info, part);
  const v = await ask({
    title: "Name this staff", label: "Called", value: now,
    note: "Written in front of the staff. Leave it empty to go by the instrument's name.",
  });
  if (v === null || v.trim() === now) return;
  const res = await fetch(`/api/staff?part=${part}&name=${encodeURIComponent(v.trim())}`,
                          { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not name the staff: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status(v.trim() ? "The staff is called " + v.trim()
    : "The staff goes by its instrument's name now");
}

async function setStaffLinesDialog(part) {
  const now = String(state.info?.parts?.[part]?.staffLines || 5);
  const v = await ask({
    title: "Staff lines", label: "Rule this staff with", value: now,
    note: "One line is how a drum with no pitch is written.",
    options: [
      { value: "5", label: "Five — the usual staff" },
      { value: "1", label: "One — a drum with no pitch" },
      { value: "2", label: "Two" },
      { value: "3", label: "Three" },
      { value: "4", label: "Four" },
    ],
  });
  if (v === null || v === now) return;
  const res = await fetch(`/api/staff?part=${part}&lines=${encodeURIComponent(v)}`,
                          { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not change the staff: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status(v === "1" ? "One line" : v + " lines");
}

// clefHow is how the last clef was applied — to which staves, and what
// became of the notes — offered again the next time.
const clefHow = { staves: "staff", notes: "pitches" };

// setClefDialog changes one staff's clef, which unlike the key and the meter
// really does belong to the staff alone.
async function setClefDialog(part, at) {
  const now = state.info?.parts?.[part]?.clef || "treble";
  // Where it takes effect. At the first bar it is the staff's own clef; at
  // any other it is a change written there — a cellist going up into the
  // tenor clef for a passage and dropping back — which is a thing gscore
  // has drawn since the importers learned to read one and had no way to
  // write.
  const measure = at !== undefined ? at : (state.selection?.measure ?? 0);
  // Where the cursor is inside the bar. A clef written on the third note of
  // a bar is drawn in front of that note, which is what a part that changes
  // clef partway through a bar asks for — waiting for the barline would put
  // the sign somewhere the player does not change.
  const spot = state.selection?.at ?? 0;
  const here = measure > 0 || spot > 1;

  $("#clefpick-where").textContent = !here
    ? "For this staff, from its first bar."
    : spot > 1
      ? `In bar ${barNumberOf(measure)}, in front of the note the ` +
        "cursor is on."
      : `From bar ${barNumberOf(measure)}, where the sign is drawn at ` +
        "the barline.";

  // Drawn rather than listed. A musician knows the signs and would have to
  // turn the words back into them to choose; the picture is the choice.
  //
  // Through the same drawing the key picker uses — a staff with nothing on
  // it but the clef — so the two windows show the music the same way. In
  // rows by sign, the way the clefs are thought of: the treble clefs, the alto
  // clefs, the bass clefs, and the rest.
  const listed = await fetch("/api/clefs?part=" + part)
    .then((r) => r.json()).catch(() => ({ clefs: [], staves: 1 }));
  const choices = listed.clefs || [];

  // How it applies: to this staff or to every staff of the instrument —
  // both hands of a piano — and what becomes of the notes already there.
  // Kept from one time to the next, as a choice somebody made.
  const stavesSel = $("#clefpick-staves");
  const notesSel = $("#clefpick-notes");
  const many = (listed.staves || 1) > 1;
  stavesSel.options[1].textContent =
    t("All staves of the instrument") + (many ? ` (${listed.staves})` : "");
  stavesSel.value = many ? clefHow.staves : "staff";
  stavesSel.disabled = !many;
  stavesSel.onchange = () => { clefHow.staves = stavesSel.value; };
  notesSel.value = clefHow.notes;
  const drawings = await Promise.all(choices.map((c) =>
    fetch("/keysig.svg?" + new URLSearchParams({
      fifths: "0", clef: c.value, space: "8",
    }).toString()).then((r) => r.text()).catch(() => "")));

  // The bar the cursor is in, as it is and as it would be: the notes keep
  // their pitches and move on the staff, which is what a clef does and
  // the thing worth seeing before choosing one.
  const barURL = (clef) => "/clefbar.svg?" + new URLSearchParams({
    part: String(part), measure: String(measure),
    ...(clef ? { clef, notes: notesSel.value } : {}),
  }).toString();
  const before = $("#clefpick-before");
  const after = $("#clefpick-after");
  before.innerHTML = await fetch(barURL("")).then((r) => r.text()).catch(() => "");
  let drawn = 0;
  const drawAfter = async () => {
    const mine = ++drawn;
    const svg = picked
      ? await fetch(barURL(picked)).then((r) => r.text()).catch(() => "")
      : "";
    if (mine === drawn) after.innerHTML = svg;
  };
  notesSel.onchange = () => { clefHow.notes = notesSel.value; drawAfter(); };

  let picked = here ? "" : now;
  const groups = $("#clefpick-groups");
  groups.innerHTML = "";
  const name = $("#clefpick-name");
  const show = () => {
    const c = choices.find((x) => x.value === picked);
    name.textContent = c ? t(c.name) : t("Pick a clef");
    for (const b of groups.querySelectorAll(".clefpick-one")) {
      b.classList.toggle("chosen", b.dataset.clef === picked);
    }
    drawAfter();
  };
  let row = null;
  let group = "";
  choices.forEach((c, i) => {
    if (c.group !== group) {
      group = c.group;
      const h = document.createElement("h3");
      h.textContent = t(group);
      row = document.createElement("div");
      row.className = "clefpick-row";
      const box = document.createElement("div");
      box.className = "clefpick-group";
      box.append(h, row);
      groups.appendChild(box);
    }
    const b = document.createElement("button");
    b.type = "button";
    b.className = "clefpick-one";
    b.dataset.clef = c.value;
    b.title = t(c.name);
    b.setAttribute("aria-label", t(c.name));
    // The drawing comes from the server as an SVG document and goes
    // straight into the page: in an <img> it would be a document of its
    // own, unable to reach the music font, and every clef would be an
    // empty box.
    b.innerHTML = drawings[i] ||
      `<span class="small">${escapeHTML(t(c.name))}</span>`;
    b.addEventListener("click", () => {
      picked = c.value;
      show();
    });
    b.addEventListener("dblclick", () => {
      picked = c.value;
      $("#clefpick").close("ok");
    });
    row.appendChild(b);
  });
  show();

  // Offer to take a change away only where there is one to take.
  const hit = state.hits.find(
    (h) => h.part === part && h.measure === measure);
  const remove = $("#clefpick-remove");
  if (remove) remove.hidden = !(here && hit?.clefChange);

  const dlg = $("#clefpick");
  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.returnValue = "";
    dlg.showModal();
  });
  if (answer === "cancel" || answer === "") return;

  let v = picked;
  if (answer === "remove") {
    v = "none";
  } else if (!v || (!here && v === now)) {
    return;
  }
  // Written into the music, at the cursor. /api/staff sets the clef of the
  // whole staff and is what Score setup uses; this one writes the sign.
  const p = new URLSearchParams({
    part: String(part), measure: String(measure),
    at: String(spot), clef: v,
    staves: stavesSel.value, notes: notesSel.value,
  });
  const sel = state.selection;
  // Which line of music, for the bars where the cursor is all there is to
  // go on: a clef written mid-bar is written on a note.
  withVoice(p, sel?.voice);
  if (sel && sel.ref !== null && sel.ref !== undefined) {
    const target = refTarget(sel.ref);
    if (target) p.set("sel", target);
  }
  const res = await fetch("/api/clef?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not change the clef: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  if (v === "none") {
    status(`Clef change in bar ${barNumberOf(measure)} removed`);
    return;
  }
  const said = t(choices.find((c) => c.value === v)?.name || v);
  status(here ? `${said} from bar ${barNumberOf(measure)}` : said);
}

// stepHistory takes an edit back, or puts it on again.
//
// The score is redrawn from the server's copy rather than patched here: the
// browser holds no music, so there is nothing on this side to roll back.
async function stepHistory(which) {
  const res = await fetch("/api/" + which, { method: "POST" });
  if (!res.ok) {
    tellRefusal((await res.text()).trim());
    return;
  }
  const d = await res.json();
  // Undoing can land on a different tune of a book, if that is where the
  // edit was made. That is a different score on the screen, so the whole of
  // it is read again and the caret goes wherever that score left it.
  if (d.tune !== undefined && d.tune !== state.info?.current) {
    await reload();
    markHistory(d.canUndo, d.canRedo);
    status(which === "undo" ? "Undone" : "Redone");
    return;
  }

  // Otherwise the caret stays where it is.
  //
  // Taking a note back went through the same path as opening a file: the
  // selection was dropped and the caret put back wherever the score was
  // last left, which on a piece being written from the top is bar one. So
  // writing a wrong note in bar 40 and taking it back sent you to the
  // beginning, and the way to carry on was to find bar 40 again. Undo is
  // not a change of place — it is the same place with one thing less in
  // it.
  const was = state.selection ? { ...state.selection } : null;
  await refreshScore();
  restoreCaret(was);
  markHistory(d.canUndo, d.canRedo);
  status(which === "undo" ? "Undone" : "Redone");
}

// restoreCaret puts the caret back where it was after the music under it
// has changed, as far as what is left allows.
//
// What it was pointing at may be gone — that is what was undone — so
// nothing is picked up and nothing is held for a mark to land on. The place
// is kept and clamped: the bar it was in may have been the one taken away,
// and the note it stood after may have been the note taken back.
function restoreCaret(was) {
  if (!was) return;
  const parts = state.info?.parts?.length || 1;
  const part = Math.max(0, Math.min(was.part ?? 0, parts - 1));
  const bars = state.hits.filter((h) => h.part === part).map((h) => h.measure);
  if (!bars.length) return;
  const measure = Math.max(0, Math.min(was.measure ?? 0, Math.max(...bars)));
  const hit = state.hits.find((h) => h.part === part && h.measure === measure);
  const held = hit ? (hit.elements || []).length : 0;
  state.selection = {
    part, measure,
    at: Math.max(0, Math.min(was.at ?? 0, held)),
    step: was.step ?? 0,
    ref: null,
    replace: false,
  };
  // Whatever was picked up was picked up in the score as it was a moment
  // ago, and every one of those refs is stale.
  state.multi = [];
  state.anchor = null;
  state.focus = null;
  // Marked, not scrolled to: the point of this is that the view does not
  // move.
  markSelection();
}

// markHistory greys the entries when there is nothing to take back, so the
// menu says what it will do rather than looking the same either way.
function markHistory(canUndo, canRedo) {
  const u = $('[data-action="undo"]');
  const r = $('[data-action="redo"]');
  if (u) u.disabled = !canUndo;
  if (r) r.disabled = !canRedo;
}

// drumName is what was written: the drum that was chosen, or failing that
// the one nearest the position that was clicked, which is what the engraver
// will have put there.
function drumName(key, step) {
  // The kit is what the server sent — its name, the sizes there are, and
  // the pads — and the instruments are the pads.
  const pads = state.kit?.pads;
  if (!pads) return "";
  if (key !== null && key !== undefined) {
    return pads.find((d) => d.key === key)?.name || "";
  }
  let best = null;
  for (const d of pads) {
    if (best === null || Math.abs(d.step - step) < Math.abs(best.step - step)) {
      best = d;
    }
  }
  return best ? best.name : "";
}

// isDrumStaff says whether a staff's lines name instruments rather than
// pitches.
function isDrumStaff(part) {
  return state.info?.parts?.[part]?.clef === "percussion";
}

// loadKit fetches the drum kit and shows the pads, for a score that has a
// drum staff and not otherwise.
async function loadKit() {
  const wanted = (state.info?.parts || []).some((p) => p.clef === "percussion");
  if (!wanted) {
    fillPaletteSection("drums", [], paletteAction);
    $("#drumpad").hidden = true;
    return;
  }
  if (!state.kit) {
    await fetchKit(savedKitID());
    if (!state.kit) return;
  }
  // The palette keeps a list of the kit as well. It is the long way round —
  // scroll, read, click — but it is where every other mark in the score is
  // chosen from, and somebody who has learnt the palette should not have to
  // learn somewhere else for drums.
  const items = state.kit.pads.map((d) => ({
    g: HEAD_GLYPH[d.notehead] || HEAD_GLYPH.normal,
    label: d.name,
    drum: d.key,
  }));
  fillPaletteSection("drums", items, paletteAction, 15);
  renderDrumPads();
}

// fetchKit asks for one of the kit sizes and remembers which was chosen.
async function fetchKit(id) {
  const res = await fetch("/api/percussion" + (id ? "?kit=" + encodeURIComponent(id) : ""));
  if (!res.ok) return;
  state.kit = await res.json();
  try {
    localStorage.setItem("drumkit", state.kit.kit);
  } catch (_) {
    /* a private window may refuse; the kit still works for this session */
  }
}

// savedKitID is the size last chosen, so a drummer who works on the large kit
// does not pick it again every time they open a chart.
function savedKitID() {
  try {
    return localStorage.getItem("drumkit") || "";
  } catch (_) {
    return "";
  }
}

// renderDrumPads draws the grid.
//
// Each pad shows the notehead it writes, what the instrument is called, the
// letter that types it and the General MIDI key it sounds on. The letter is
// on the pad rather than in a help page because that is the only place it
// will be read, and the MIDI key is there because a part that has to line up
// with a sampler is lined up by number.
function renderDrumPads() {
  const grid = $("#drumpad-grid");
  if (!state.kit) return;
  grid.textContent = "";

  // A pad is chosen already, or the snare is: starting with nothing chosen
  // means the first click on the staff writes whatever the position happens
  // to name, which is the guessing the pads exist to replace.
  if (!state.kit.pads.some((d) => d.key === state.tool.drum)) {
    const snare = state.kit.pads.find((d) => /snare/i.test(d.name));
    state.tool.drum = (snare || state.kit.pads[0] || {}).key ?? null;
  }

  for (const d of state.kit.pads) {
    const pad = document.createElement("button");
    pad.className = "pad" + (d.key === state.tool.drum ? " on" : "");
    pad.dataset.drum = String(d.key);
    pad.title = `${d.name} — MIDI key ${d.key}`;

    const head = document.createElement("span");
    head.className = "pad-head";
    head.textContent = HEAD_GLYPH[d.notehead] || HEAD_GLYPH.normal;

    const name = document.createElement("span");
    name.className = "pad-name";
    name.textContent = d.name;

    const keys = document.createElement("span");
    keys.className = "pad-key";
    if (d.shortcut) {
      const kbd = document.createElement("kbd");
      kbd.textContent = d.shortcut;
      keys.append(kbd);
    }
    const midi = document.createElement("span");
    midi.className = "pad-midi";
    midi.textContent = d.key;
    keys.append(midi);

    pad.append(head, name, keys);
    if ((state.drumBeat || []).includes(d.key)) pad.classList.add("gathered");
    // Ctrl or ⌘ with the click gathers the drum into a beat rather than
    // writing it, and Enter writes the lot as one; see gatherDrum.
    pad.addEventListener("click", (e) => {
      // Ctrl on a Mac is gathered by the right button below, which is
      // what it is there; taken here as well it would be gathered and
      // then let go again by the one click.
      const mac = navigator.platform.startsWith("Mac");
      if (e.metaKey || (e.ctrlKey && !mac)) {
        gatherDrum(d.key);
        return;
      }
      if (e.ctrlKey) return;
      void hitPad(d.key);
    });
    // On a Mac Ctrl with a click is the right button, which never arrives
    // as a click: the web view put up its own menu instead, offering to
    // open the frame in a new window. A pad has no menu to offer, so the
    // right button gathers too.
    pad.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      gatherDrum(d.key);
    });
    grid.append(pad);
  }

  const sel = $("#drumpad-kit");
  sel.textContent = "";
  for (const k of state.kit.kits) {
    const opt = document.createElement("option");
    opt.value = k.id;
    opt.textContent = `${k.name} (${k.pads})`;
    opt.title = k.description;
    opt.selected = k.id === state.kit.kit;
    sel.append(opt);
  }
  const chosen = state.kit.kits.find((k) => k.id === state.kit.kit);
  $("#drumpad-note").textContent = chosen ? chosen.description : "";
  showDrumPad();
}

// showDrumPad puts the pads up when the cursor is on a drum staff and takes
// them away when it is not.
//
// They used to be up for the whole of any score with a drum staff anywhere
// in it. On an orchestral score that means a kit under the music the whole
// time, for one staff out of fifty — and most of the time the cursor is
// nowhere near it. A drum kit is for writing drums on.
function showDrumPad() {
  const pad = $("#drumpad");
  if (!pad) return;
  pad.hidden = !(state.kit && !state.readOnly &&
                 isDrumStaff(state.selection?.part));
}

// hitPad writes a pad's drum at the cursor.
//
// A pad used to only choose a drum, and the drum then had to be written by
// clicking the staff as well: two gestures for one note, and the second of
// them a click on five lines that name instruments rather than pitches —
// which is exactly the guessing the pads are here to replace. A pad is a
// drum. Pressing it writes it, the way its letter already does.
async function hitPad(key) {
  pickDrum(key);
  await insertAtSelection(false);
}

// pickDrum chooses what the next note written on a drum staff will be, and
// lights the pad that says so.
function pickDrum(key) {
  state.tool.drum = key;
  state.tool.rest = false;
  for (const pad of $$("#drumpad .pad")) {
    pad.classList.toggle("on", Number(pad.dataset.drum) === key);
  }
}

// drumPadForKey finds the pad a letter types, or nothing if the letter is not
// one of them.
function drumPadForKey(letter) {
  return (state.kit?.pads || []).find((d) => d.shortcut === letter);
}

// typeDrum writes a pad's drum at the cursor, which is what a pad's letter is
// for: a groove is typed, not clicked thirty-two times.
async function typeDrum(letter) {
  const pad = drumPadForKey(letter);
  if (!pad) return false;
  await hitPad(pad.key);
  return true;
}

// addDrumToBeat adds a drum to the beat the caret is just after: the bass
// drum under a hi-hat, the crash over a snare. A groove is drums struck
// together, and a pad on its own only ever wrote one at a time.
//
// Shift with a pad's letter, or Ctrl/⌘+Space for the pad that is lit. The
// drum goes on its own line with its own notehead; the caret does not move,
// so a third can be added the same way.
async function addDrumToBeat(key) {
  const one = elementBeforeCaret();
  if (!one || one.el.kind === "rest") {
    status("Write a drum first, then add another to it");
    return;
  }
  const pad = (state.kit?.pads || []).find((d) => d.key === key);
  await addPitch(one.hit, one.el, pad ? pad.step : 0, key);
  if (pad) pickDrum(key);
}

// gatherDrum puts a drum into the beat being gathered, or takes it out
// again, and lights its pad to say which.
//
// Drums struck together, picked with the mouse: Ctrl or ⌘ with a click on
// each pad, then Enter writes them as one beat at the cursor. The keyboard
// way is a letter and then Shift with the others, which a hand on the mouse
// has no use for.
function gatherDrum(key) {
  const beat = state.drumBeat || [];
  const at = beat.indexOf(key);
  if (at >= 0) beat.splice(at, 1);
  else beat.push(key);
  state.drumBeat = beat;
  lightGathered();
  const names = beat
    .map((k) => (state.kit?.pads || []).find((d) => d.key === k)?.name)
    .filter(Boolean);
  status(names.length
    ? `${names.join(" + ")} — Enter writes them together, Esc lets them go`
    : "No drums gathered");
}

// lightGathered marks the pads in the beat being gathered.
function lightGathered() {
  const beat = state.drumBeat || [];
  for (const pad of $$("#drumpad .pad")) {
    pad.classList.toggle("gathered", beat.includes(Number(pad.dataset.drum)));
  }
}

// dropGathered lets the gathered drums go without writing them. False when
// there were none, so that Escape can go on to mean what it otherwise does.
function dropGathered() {
  if (!(state.drumBeat || []).length) return false;
  state.drumBeat = [];
  lightGathered();
  status("Gathered drums let go");
  return true;
}

// writeGathered writes the gathered drums at the cursor as one beat: the
// first as a pad writes it, the others added to it as Shift with their
// letters adds them. False when nothing is gathered.
async function writeGathered() {
  const beat = state.drumBeat || [];
  if (!beat.length || !onDrumStaff()) return false;
  state.drumBeat = [];
  lightGathered();
  const [first, ...rest] = beat;
  await hitPad(first);
  for (const key of rest) await addDrumToBeat(key);
  return true;
}

// addDrumForKey is addDrumToBeat for the drum a letter types.
async function addDrumForKey(letter) {
  const pad = drumPadForKey(letter);
  if (!pad) return false;
  await addDrumToBeat(pad.key);
  return true;
}

// cycleDrum changes the drum picked up to the next instrument on its line,
// or the one before: closed hi-hat, open hi-hat; snare, side stick; ride,
// ride 2, ride bell. Its notehead goes with it. On the keys that raise and
// lower a note everywhere else, which on a drum staff there is nothing to.
async function cycleDrum(delta) {
  const d = await mark("drumcycle", { delta: String(delta) }, "");
  if (d && d.name) status(d.name);
}

// onDrumStaff says the cursor is on a drum staff.
function onDrumStaff() {
  return !!state.selection && isDrumStaff(state.selection.part);
}

// changeDrumKit switches how much of the kit is offered.
async function changeDrumKit(id) {
  await fetchKit(id);
  renderDrumPads();
  await loadKit();
}
