/*
 * app-keyboard.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Saying that it is working, the keyboard and its bindings, moving, copying and pasting, movements.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- saying that it is working ---------- */

// Opening a score is not instant on a big one. Beethoven's ninth is six
// megabytes of MuseScore, fifty-three staves and two and a half thousand
// bars, and reading it, laying it out and drawing it takes seconds. For
// those seconds the window did nothing at all and said nothing at all, which
// is indistinguishable from a window that has stopped working.
//
// So Gilbert comes up over it. Counted rather than switched, because one
// slow thing can start inside another and the inner one finishing does not
// mean the outer one has.
let busyDepth = 0;
let busyTimer = 0;

function busy(msg) {
  busyDepth++;
  const t = $("#busy-text");
  if (t && msg) t.textContent = msg;
  if (busyTimer) return;
  // Only once it has actually taken a moment. Most scores open faster than
  // the eye, and a mascot that appears and vanishes inside a frame reads as
  // a flicker rather than as progress.
  busyTimer = setTimeout(() => {
    busyTimer = 0;
    const el = $("#busy");
    if (el) el.hidden = false;
  }, 250);
}

// saveRequest asks the server to write a file, with Gilbert over the
// window while it does.
//
// Writing is not instant on a big score. A .gscore carries a PDF of the
// music inside it, and drawing one of Beethoven's ninth — fifty-three
// staves of two and a half thousand bars — takes half a minute. For that
// half minute the window said nothing, which is how somebody comes to
// look at the folder, see the file not there yet, and think it saved
// nothing.
//
// Gilbert waits a quarter of a second before appearing, so an ordinary
// save never shows him at all.
//
// Where the system's own save panel is part of the request — a save with
// no path asks the server to put the panel up — he comes up behind it
// while somebody is still choosing a name. That is the panel's own
// moment and he is behind it; when it closes he is already there, which
// is when he is wanted.
//
// together is the other save there is: several tabs as the movements of
// one work. See saveTogetherDialog.
async function saveRequest(query, saying, headers = {}, together = false) {
  busy(saying);
  try {
    return await fetch("/api/save" + (together ? "together" : "") + (query ? "?" + query : ""),
                       { method: "POST", headers });
  } finally {
    idle();
  }
}

function idle() {
  if (busyDepth > 0) busyDepth--;
  if (busyDepth > 0) return;
  if (busyTimer) {
    clearTimeout(busyTimer);
    busyTimer = 0;
  }
  const el = $("#busy");
  if (el) el.hidden = true;
}

function escapeHTML(s) {
  const d = document.createElement("div");
  d.textContent = String(s);
  return d.innerHTML;
}

// Ctrl or Command with a drag pans the score, and so does the middle button.
// In a long strip the music runs far off to the right, and reaching for a
// scrollbar to follow it is the wrong gesture.
let panned = false;
// A drag ends by firing a click as well. Without this the click that ends a
// rubber-band drag runs the ordinary click handler, which clears the very
// selection the drag just made — and, with a note tool held, writes a note.
let suppressClick = false;

// The rubber band.
//
// A drag with the left button draws a box, and every note, chord and rest
// any part of which falls inside it is picked up — on every staff the box
// crosses, so the two hands of a piano come up together. A press that does
// not move is still a click and picks up the one note under it, so the box
// only appears once the pointer has travelled a few pixels. With shift held
// the box adds to what is already picked up instead of starting afresh.
//
// Ctrl and Command drag to pan and a drawn symbol drags to move, so those
// presses are left to them.
function setupMarquee() {
  const wrap = $("#canvas-wrap");
  // Where the button went down, in staff spaces and in screen pixels, from
  // the press until it is let go.
  let press = null;
  let band = null;
  let svg = null;

  const at = (e) => {
    const r = svg.getBoundingClientRect();
    return { x: (e.clientX - r.left) / state.zoom, y: (e.clientY - r.top) / state.zoom };
  };
  const cancel = () => {
    press = null;
    band?.remove();
    band = null;
  };

  wrap.addEventListener("mousedown", (e) => {
    if (e.button !== 0 || e.ctrlKey || e.metaKey || e.altKey) return;
    const t = e.target;
    if (t.closest?.("[data-symbol], .symbol-hit, .symbol-handle, input, textarea, select, button")) return;
    // The scrollbars belong to the wrapper too, and dragging one is
    // scrolling, not selecting.
    if (t === wrap && (e.offsetX >= wrap.clientWidth || e.offsetY >= wrap.clientHeight)) return;
    svg = currentSVG();
    if (!svg) return;
    // In a book, only the tune being edited: the hits are that tune's.
    const tune = t.closest?.(".tune");
    if (tune && !tune.contains(svg)) return;
    press = { ...at(e), cx: e.clientX, cy: e.clientY, add: e.shiftKey };
  });

  window.addEventListener("mousemove", (e) => {
    if (!press) return;
    // Let go outside the window, where the mouseup never arrives.
    if (!(e.buttons & 1)) {
      cancel();
      return;
    }
    if (!band) {
      if (Math.abs(e.clientX - press.cx) < 4 && Math.abs(e.clientY - press.cy) < 4) return;
      band = document.createElementNS("http://www.w3.org/2000/svg", "rect");
      band.setAttribute("class", "marquee");
      svg.appendChild(band);
    }
    window.getSelection()?.removeAllRanges();
    const p = at(e);
    const z = state.zoom;
    band.setAttribute("x", String(Math.min(press.x, p.x) * z));
    band.setAttribute("y", String(Math.min(press.y, p.y) * z));
    band.setAttribute("width", String(Math.abs(p.x - press.x) * z));
    band.setAttribute("height", String(Math.abs(p.y - press.y) * z));
  });

  window.addEventListener("mouseup", (e) => {
    if (!press) return;
    const from = press;
    if (!band) {
      // A click, which the click handler has.
      press = null;
      return;
    }
    const p = at(e);
    cancel();
    window.getSelection()?.removeAllRanges();
    // The click that ends the drag is not a click. Cleared once it has
    // gone by, because a drag let go outside the canvas fires no click and
    // the flag would otherwise swallow the next real one.
    suppressClick = true;
    setTimeout(() => { suppressClick = false; }, 0);

    const x0 = Math.min(from.x, p.x), y0 = Math.min(from.y, p.y);
    const x1 = Math.max(from.x, p.x), y1 = Math.max(from.y, p.y);
    let picked = elementsInBox(x0, y0, x1, y1);
    let marks = marksInBox(x0, y0, x1, y1, currentSVG());
    if (from.add) {
      let had = state.multi;
      if (!had.length) {
        const one = selectedElement();
        had = one ? [{ part: one.hit.part, measure: one.hit.measure,
          index: one.el.index, voice: one.el.voice, ref: one.el.ref }] : [];
      }
      const key = (m) => `${m.part}:${m.measure}:${m.voice || 0}:${m.index}`;
      const seen = new Set(had.map(key));
      picked = had.concat(picked.filter((m) => !seen.has(key(m))));
      const kept = state.selection?.boxed || [];
      marks = kept.concat(marks.filter((m) => !kept.some((k) => k.item === m.item)));
    }
    if (picked.length + marks.length > selectBudget) {
      status(`That is ${picked.length + marks.length} things; ${selectBudget} ` +
        `is the most that can be picked up at once`);
      return;
    }
    if (!picked.length && !marks.length) {
      clearSelection();
      status("Nothing in that box");
      return;
    }
    // One thing is picked up the way a click picks it up, so that typing or
    // Enter changes it: a slur boxed in open air is a slur picked up.
    if (!picked.length && marks.length === 1) {
      selectBoxed(marks[0]);
      return;
    }
    if (picked.length === 1 && !marks.length) {
      const m = picked[0];
      const hit = state.hits.find((h) => h.part === m.part && h.measure === m.measure);
      const el = hit && (hit.elements || []).find((x) => x.ref === m.ref);
      if (el) {
        select(hit, el);
        return;
      }
    }
    // A symbol picked up by clicking is held apart from the selection;
    // boxed, it is one of the things in the box, and the click's pick goes.
    if (pickedSymbol) {
      pickedSymbol = null;
      markPickedSymbol();
    }
    state.multi = picked;
    state.multi = orderedSelection();
    const f = state.multi[0];
    const l = state.multi[state.multi.length - 1];
    const where = f || marks.find((m) => m.item.part !== undefined)?.item ||
      { part: state.selection?.part ?? 0, measure: marks[0].item.measure ?? 0 };
    state.selection = {
      part: where.part ?? 0, measure: where.measure ?? 0,
      at: f ? f.index + 1 : 0, step: 0, ref: f ? f.ref : null,
      // Everything else the box took in, which only Delete acts on.
      boxed: marks.length ? marks : undefined,
    };
    // The far end is where shift with an arrow carries on from.
    state.anchor = f ? { part: f.part, measure: f.measure, index: f.index, voice: f.voice } : null;
    state.focus = l ? { part: l.part, measure: l.measure, index: l.index, voice: l.voice } : null;
    markSelection();
    const staves = new Set(state.multi.map((m) => m.part)).size;
    const n = state.multi.length + marks.length;
    status(`${n} selected` + (staves > 1 ? ` on ${staves} staves` : "") +
      (marks.length && state.multi.length
        ? ` — ${state.multi.length} ${state.multi.length === 1 ? "note" : "notes"}` +
          ` and ${marks.length} ${marks.length === 1 ? "marking" : "markings"}`
        : ""));
  });
}

// arcPoints walks a slur or tie a quarter of a space at a time.
function arcPoints(a) {
  const reach = Math.hypot(a.cx - a.x1, a.cy - a.y1) + Math.hypot(a.x2 - a.cx, a.y2 - a.cy);
  const steps = Math.max(30, Math.ceil(reach / 0.25));
  const out = [];
  const controls = arcControls(a);
  for (let i = 0; i <= steps; i++) out.push(arcPointAt(a, i / steps, controls));
  return out;
}

// boxKinds is every marking a box picks up by its own rectangle: what the
// selection calls it, and where the drawing's report of them is kept.
const boxKinds = [
  ["hairpin", "hairpins"], ["tremolo", "tremolos"], ["tuplet", "tuplets"],
  ["dynamic", "dynamics"], ["articulation", "articulations"],
  ["chordSymbol", "chordMarks"], ["textMark", "textMarks"],
  ["tempo", "tempos"], ["sign", "signs"], ["ending", "endings"],
  ["marker", "markers"],
];

// marksInBox is everything other than notes, chords and rests that a box
// given in staff spaces touches: the markings, the curves running through
// it, the grace notes and the symbols drawn by hand. Each as {kind, item},
// the item being what a click on it would have picked up.
function marksInBox(x0, y0, x1, y1, svg) {
  const out = [];
  for (const [kind, list] of boxKinds) {
    for (const it of state[list] || []) {
      if (it.x + it.width < x0 || it.x > x1) continue;
      if (it.y + it.height < y0 || it.y > y1) continue;
      out.push({ kind, item: it });
    }
  }
  // A curve broken at the end of a line is reported in two pieces, and it
  // is one curve to take away.
  const curves = new Set();
  for (const a of state.arcs || []) {
    const id = `${a.kind}:${a.from}:${a.to}:${a.step}`;
    if (curves.has(id)) continue;
    if (arcPoints(a).some(([px, py]) => px >= x0 && px <= x1 && py >= y0 && py <= y1)) {
      curves.add(id);
      out.push({ kind: "arc", item: a });
    }
  }
  for (const g of state.graces || []) {
    if (g.x + g.width < x0 || g.x > x1 || g.y + 0.5 < y0 || g.y - 0.5 > y1) continue;
    out.push({ kind: "grace", item: g });
  }
  // The symbols are known only to the drawing, so they are measured on it.
  if (svg) {
    const r = svg.getBoundingClientRect();
    const z = state.zoom;
    for (const img of svg.querySelectorAll("[data-symbol]")) {
      const b = img.getBoundingClientRect();
      const sx = (b.left - r.left) / z, sy = (b.top - r.top) / z;
      if (sx + b.width / z < x0 || sx > x1 || sy + b.height / z < y0 || sy > y1) continue;
      const where = elementByRef(Number(img.dataset.ref || 0));
      if (!where) continue;
      out.push({ kind: "symbol", item: { ...where, name: img.dataset.symbol },
        box: { x: sx, y: sy, width: b.width / z, height: b.height / z } });
    }
  }
  return out;
}

// selectBoxed picks up one thing a box took in, the way clicking it would.
function selectBoxed(m) {
  const it = m.item;
  switch (m.kind) {
    case "hairpin": selectHairpin(it); break;
    case "tremolo": selectTremolo(it); break;
    case "tuplet": selectTuplet(it); break;
    case "dynamic": selectDynamic(it); break;
    case "articulation": selectArticulation(it); break;
    case "chordSymbol": selectChordSymbol(it); break;
    case "textMark": selectTextMark(it); break;
    case "tempo": selectTempo(it); break;
    case "sign": selectSign(it); break;
    case "ending": selectEnding(it); break;
    case "marker": selectMarker(it); break;
    case "arc": selectArc(it); break;
    case "grace": {
      const hit = state.hits.find((h) => h.part === it.part && h.measure === it.measure);
      if (!hit) return false;
      selectGrace(hit, it);
      break;
    }
    case "symbol":
      clearSelection();
      pickSymbol(it);
      break;
    default:
      return false;
  }
  return true;
}

// boxedOrder is the order the things in a box are taken away in.
//
// The curves, the swells and the marks on notes are found again by the
// numbers the notes are drawn under, and a grace note has one of those
// numbers too: taking one away renumbers everything after it. So everything
// found by number goes first, then what belongs to a bar, then the grace
// notes — the last of a group first, so the ones before keep their place —
// and the notes themselves after all of it, by where they stand.
const boxedRank = {
  arc: 0, hairpin: 0, tremolo: 0, tuplet: 0, dynamic: 0, articulation: 0,
  chordSymbol: 0, textMark: 0, tempo: 1, sign: 1, ending: 1, marker: 1,
  symbol: 1, grace: 2,
};
function boxedOrder(marks) {
  return marks.slice().sort((a, b) =>
    (boxedRank[a.kind] - boxedRank[b.kind]) ||
    (a.kind === "grace" && b.kind === "grace"
      ? (b.item.part - a.item.part) || (b.item.measure - a.item.measure) ||
        (b.item.index - a.item.index) || (b.item.ord - a.item.ord)
      : 0));
}

// deleteBoxed takes away everything a box picked up, as one undo.
//
// Each thing goes the way it goes when it is clicked and deleted on its
// own — a slur both its ends, a hairpin both of its, a tuplet its figure
// and not its notes — so a box is not a second set of rules about what
// deleting means.
async function deleteBoxed() {
  const marks = boxedOrder(state.selection.boxed || []);
  const notes = state.multi.slice();
  const total = marks.length + notes.length;
  await fetch("/api/script/begin", { method: "POST" });
  try {
    for (const m of marks) {
      state.multi = [];
      if (!selectBoxed(m)) continue;
      if (state.selection) state.selection.boxed = undefined;
      await deleteSelected();
    }
    if (pickedSymbol) {
      pickedSymbol = null;
      markPickedSymbol();
    }
    if (notes.length) {
      state.multi = notes;
      state.selection = { part: notes[0].part, measure: notes[0].measure,
        at: notes[0].index + 1, step: 0, ref: notes[0].ref };
      await deleteSelected();
    }
  } finally {
    await fetch("/api/script/end?changed=1", { method: "POST" });
  }
  clearSelection();
  status(`Deleted ${total} ${total === 1 ? "thing" : "things"}`);
}

// elementsInBox is every note, chord and rest any part of which lies inside
// a box given in staff spaces, on whichever staves it crosses. Half a space
// either side of the outermost noteheads, so a box drawn to the edge of a
// notehead takes it rather than grazing its centre and missing.
function elementsInBox(x0, y0, x1, y1) {
  const picked = [];
  for (const h of state.hits) {
    if (h.x1 < x0 || h.x0 > x1) continue;
    for (const el of h.elements || []) {
      if (el.x + el.width < x0 || el.x > x1) continue;
      const top = Math.min(el.y, el.y2 ?? el.y) - 0.5;
      const bottom = Math.max(el.y, el.y2 ?? el.y) + 0.5;
      if (bottom < y0 || top > y1) continue;
      picked.push({ part: h.part, measure: h.measure, index: el.index, voice: el.voice, ref: el.ref });
    }
  }
  return picked;
}

// Dragging a symbol.
//
// A hand-drawn mark lands where the engraver puts it, which is above or below
// the note it belongs to. That is a guess, and the person who drew it knows
// better: a mark of their own invention may want to sit anywhere. So it can be
// picked up and moved, and where it is moved to is saved with the score as an
// offset from the note — not as a position on the page, which would be wrong
// again the moment anything around it changed.
function setupSymbolDragging() {
  const wrap = $("#canvas-wrap");
  let dragging = null;
  let resizing = null;

  wrap.addEventListener("pointerdown", (e) => {
    // Any drawn symbol, whichever way it was drawn. A grid comes out as
    // an <image> and an outline as a <path>, and asking only for the
    // first made every symbol from the folder unpickable — visible on
    // the page and deaf to the mouse.
    // A corner square resizes what is already picked, rather than picking
    // something up: the squares are drawn over the symbol and a press on
    // one is a press about its size.
    const grip = e.target.closest ? e.target.closest(".symbol-handle") : null;
    if (grip && pickedSymbol && e.button === 0) {
      const on = $("#canvas-wrap [data-symbol].picked");
      if (on) {
        e.preventDefault();
        e.stopPropagation();
        const box = on.getBBox();
        resizing = {
          el: on,
          cx: box.x + box.width / 2,
          cy: box.y + box.height / 2,
          // How far the corner is from the middle now, and what that is a
          // picture of: the ratio of the two is the new size.
          from: Math.hypot(box.width / 2, box.height / 2),
          was: Number(on.dataset.scale || 1) || 1,
          // An outline is placed by a transform of its own, so the one
          // that shows the resize is put in front of it rather than over
          // it: written over, the symbol would jump to the top left
          // corner of the page for as long as the drag lasted.
          transform: on.getAttribute("transform") || "",
        };
        on.setPointerCapture(e.pointerId);
        status("Resizing " + pickedSymbol.name);
      }
      return;
    }
    const img = symbolUnder(e.target);
    if (!img || e.button !== 0) return;
    const ref = Number(img.dataset.ref || 0);
    const where = elementByRef(ref);
    if (!where) return;

    e.preventDefault();
    e.stopPropagation();
    dragging = {
      img, where, name: img.dataset.symbol,
      startX: e.clientX, startY: e.clientY,
      x: parseFloat(img.getAttribute("x") || "0"),
      y: parseFloat(img.getAttribute("y") || "0"),
      // An outline is placed by its transform rather than by x and y, so
      // it is moved by adding one in front of the one it has.
      transform: img.getAttribute("transform") || "",
      isPath: img.tagName.toLowerCase() === "path",
    };
    // And it stays picked after the mouse lets go, so the arrow keys can
    // take over. A mark is put roughly where it goes with the mouse and
    // then settled with the keys, which is how anybody does this.
    pickSymbol({ ...where, name: img.dataset.symbol });
    img.setPointerCapture(e.pointerId);
    img.classList.add("dragging");
    status(withGuides("Moving " + symbolLabel(dragging.name)));
  });

  // Where a pointer is, in the drawing's own coordinates: the handles and
  // the symbol live in the SVG, and the page is scrolled and zoomed under
  // them.
  const inDrawing = (e) => {
    const svg = currentSVG();
    if (!svg || !svg.getScreenCTM) return null;
    const m = svg.getScreenCTM();
    if (!m) return null;
    const p = svg.createSVGPoint();
    p.x = e.clientX;
    p.y = e.clientY;
    return p.matrixTransform(m.inverse());
  };

  wrap.addEventListener("pointermove", (e) => {
    if (resizing) {
      const at = inDrawing(e);
      if (!at) return;
      // How far the pointer is from the middle, against how far the corner
      // was: a drag outward makes it larger in proportion, which is what a
      // corner handle means everywhere.
      const now = Math.hypot(at.x - resizing.cx, at.y - resizing.cy);
      if (resizing.from <= 0) return;
      const k = Math.max(0.1, Math.min(10, now / resizing.from));
      resizing.scale = resizing.was * k;
      // Shown live from the middle, so it is clear what is happening
      // before the score is drawn again from the model.
      resizing.el.setAttribute("transform",
        `translate(${resizing.cx},${resizing.cy}) scale(${k}) ` +
        `translate(${-resizing.cx},${-resizing.cy}) ` + resizing.transform);
      return;
    }
    if (!dragging) return;
    // Moved live, so it is clear what is happening; the score is redrawn
    // from the model once the mark is let go.
    const mx = e.clientX - dragging.startX;
    const my = e.clientY - dragging.startY;
    if (dragging.isPath) {
      dragging.img.setAttribute("transform",
        `translate(${mx},${my}) ` + dragging.transform);
      return;
    }
    dragging.img.setAttribute("x", String(dragging.x + mx));
    dragging.img.setAttribute("y", String(dragging.y + my));
  });

  const drop = async (e) => {
    if (resizing) {
      const r = resizing;
      resizing = null;
      // Back to the transform it had, if it had one: the score is about
      // to be drawn again from the model anyway, and an outline left
      // without its own placement in the meantime jumps across the page.
      if (r.transform) {
        r.el.setAttribute("transform", r.transform);
      } else {
        r.el.removeAttribute("transform");
      }
      suppressClick = true;
      if (!r.scale || Math.abs(r.scale - r.was) < 0.01) {
        status("Ready");
        return;
      }
      await setSymbolScale(Math.max(0.1, Math.min(10, r.scale)));
      return;
    }
    if (!dragging) return;
    const d = dragging;
    dragging = null;
    d.img.classList.remove("dragging");
    suppressClick = true;

    // In staff spaces, which is what the model keeps: a nudge that still
    // means the same thing at any zoom and on any paper.
    const dx = (e.clientX - d.startX) / state.zoom;
    const dy = (e.clientY - d.startY) / state.zoom;
    if (Math.abs(dx) < 0.05 && Math.abs(dy) < 0.05) {
      // Picked up and not moved, which is a click. It used to go quiet,
      // which is the one moment there is something worth saying: this is
      // when somebody is looking at the thing and asking whether it
      // matches the one over there. See drawSymbolGuides.
      status(withGuides("Picked up " + symbolLabel(d.name)));
      return;
    }

    const p = new URLSearchParams({
      part: String(d.where.part), measure: String(d.where.measure),
      at: String(d.where.index + 1), name: d.name,
      dx: dx.toFixed(3), dy: dy.toFixed(3),
    });
    withVoice(p, d.where.voice);
    const res = await fetch("/api/movesymbol?" + p.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not move it: " + (await res.text()).trim());
      await refreshScore();
      return;
    }
    await refreshScore();
    status(withGuides("Moved " + symbolLabel(d.name)));
  };
  wrap.addEventListener("pointerup", drop);
  wrap.addEventListener("pointercancel", drop);
}

// The symbol the arrow keys will move, or nothing.
//
// Kept here rather than read off the drawing, because the drawing is
// thrown away and made again after every edit: a selection held as an
// element of the page would be lost the moment the thing it points at
// moved, which is exactly when it is wanted.
let pickedSymbol = null;

function pickSymbol(what) {
  pickedSymbol = what;
  markPickedSymbol();
}

function dropSymbol() {
  if (!pickedSymbol) return;
  pickedSymbol = null;
  markPickedSymbol();
  status("Ready");
}

// symbolUnder is the symbol a click landed on: the one it is inside, or
// the one a box to click it by stands for. An outline takes a click only on
// its ink, so each is drawn with an unseen box over the whole of it just
// before it (see drawVectorSymbol), and a click in the hollow of a drawing —
// inside a lens of the glasses — is a click on the drawing.
function symbolUnder(t) {
  if (!t || !t.closest) return null;
  const sym = t.closest("[data-symbol]");
  if (sym) return sym;
  const hit = t.closest(".symbol-hit");
  const next = hit && hit.nextElementSibling;
  return next && next.matches("[data-symbol]") ? next : null;
}

// markPickedSymbol outlines the one that is picked, so that it is clear
// what the arrow keys are about to move.
function markPickedSymbol() {
  let on = null;
  $$("#canvas-wrap [data-symbol]").forEach((img) => {
    const where = elementByRef(Number(img.dataset.ref || 0));
    const mine = pickedSymbol && where &&
      where.part === pickedSymbol.part &&
      where.measure === pickedSymbol.measure &&
      where.index === pickedSymbol.index &&
      img.dataset.symbol === pickedSymbol.name;
    img.classList.toggle("picked", !!mine);
    if (mine) on = img;
  });
  drawSymbolHandles(on);
  drawSymbolGuides(on);
}

// drawSymbolHandles puts a square at each corner of the picked symbol.
//
// The outline already says which symbol the keys will move; the squares
// say it can be resized, which nothing on the page said before. Drawn over
// the music rather than built into the symbol, because they are not part
// of the score: they come and go with the selection and never print.
//
// Corners and not edges. A symbol keeps its proportions — it is a drawing,
// and a drawing stretched one way is a different drawing — so there is
// only one number to change, and a corner is where a reader expects to
// take hold of it.
function drawSymbolHandles(img) {
  const svg = currentSVG();
  if (!svg) return;
  svg.querySelectorAll(".symbol-handle").forEach((n) => n.remove());
  if (!img) return;
  let box;
  try {
    box = img.getBBox();
  } catch (_) {
    return; // not laid out yet; the next repaint will bring it back
  }
  if (!box || box.width <= 0 || box.height <= 0) return;
  const r = Math.max(3, Math.min(6, box.width / 6));
  for (const [cx, cy, corner] of [
    [box.x, box.y, "nw"], [box.x + box.width, box.y, "ne"],
    [box.x, box.y + box.height, "sw"],
    [box.x + box.width, box.y + box.height, "se"],
  ]) {
    const h = document.createElementNS("http://www.w3.org/2000/svg", "rect");
    h.setAttribute("class", "symbol-handle");
    h.setAttribute("x", String(cx - r / 2));
    h.setAttribute("y", String(cy - r / 2));
    h.setAttribute("width", String(r));
    h.setAttribute("height", String(r));
    h.dataset.corner = corner;
    svg.appendChild(h);
  }
}

/*
 * How the picked symbol stands against the others.
 *
 * Two questions somebody placing a second copy of a symbol asks and cannot
 * answer by looking: is it the same size as the one over there, and is it in
 * line with it. At the size these are drawn both are a difference of a pixel
 * or two — invisible while you are working and perfectly visible on the
 * printed page, which is the worst way round. Asked for as "is there a way
 * to visualize if there is a size match with the left symbol? and if they
 * are aligned?".
 *
 * Shown and not enforced: nothing is snapped and nothing moves on its own.
 * The guides say what is true at this moment, and the arrow keys are still
 * what changes it.
 */

// symbolGuideNear is how close counts as in line, in staff spaces, and
// symbolSizeNear how near in size counts as the same. A fiftieth of the
// height is under a pixel on screen and under a printer's dot on paper.
const symbolGuideNear = 0.15;
const symbolSizeNear = 0.02;

function drawSymbolGuides(img) {
  const svg = currentSVG();
  if (!svg) return;
  svg.querySelectorAll(".symbol-guide, .symbol-twin").forEach((n) => n.remove());
  if (!img) return;

  const mine = boxOf(img);
  if (!mine) return;
  const near = symbolGuideNear * state.zoom;

  const line = (x1, y1, x2, y2) => {
    const l = document.createElementNS("http://www.w3.org/2000/svg", "line");
    l.setAttribute("class", "symbol-guide");
    l.setAttribute("x1", String(x1));
    l.setAttribute("y1", String(y1));
    l.setAttribute("x2", String(x2));
    l.setAttribute("y2", String(y2));
    svg.appendChild(l);
  };

  let twins = 0;
  const said = new Set();
  for (const other of svg.querySelectorAll("[data-symbol]")) {
    if (other === img) continue;
    const b = boxOf(other);
    if (!b) continue;

    // The same size, which for a drawing is one number: it keeps its
    // proportions, so the height says it.
    if (Math.abs(b.height - mine.height) <= mine.height * symbolSizeNear) {
      twins++;
      const box = document.createElementNS("http://www.w3.org/2000/svg", "rect");
      box.setAttribute("class", "symbol-twin");
      box.setAttribute("x", String(b.x - 2));
      box.setAttribute("y", String(b.y - 2));
      box.setAttribute("width", String(b.width + 4));
      box.setAttribute("height", String(b.height + 4));
      svg.appendChild(box);
    }

    // In line. Down the page: a shared top, bottom or middle, drawn as a
    // line running between the two. Across it: the same, turned.
    for (const [a, c, what] of [
      [mine.y, b.y, "tops"],
      [mine.y + mine.height, b.y + b.height, "bottoms"],
      [mine.y + mine.height / 2, b.y + b.height / 2, "middles"],
    ]) {
      if (Math.abs(a - c) > near) continue;
      line(Math.min(mine.x, b.x) - 6, a,
           Math.max(mine.x + mine.width, b.x + b.width) + 6, a);
      said.add(what);
    }
    for (const [a, c, what] of [
      [mine.x, b.x, "left edges"],
      [mine.x + mine.width, b.x + b.width, "right edges"],
      [mine.x + mine.width / 2, b.x + b.width / 2, "centres"],
    ]) {
      if (Math.abs(a - c) > near) continue;
      line(a, Math.min(mine.y, b.y) - 6,
           a, Math.max(mine.y + mine.height, b.y + b.height) + 6);
      said.add(what);
    }
  }

  symbolGuideText = guideWords(twins, [...said]);
}

// symbolGuideText is what the guides are showing, in words, for whoever
// says something about the symbol next. Said rather than shouted: the
// click, the drag and the arrow keys each have their own message, and this
// belongs on the end of whichever of them has just happened.
let symbolGuideText = "";

// withGuides puts that on the end of a message about the picked symbol.
function withGuides(said) {
  return symbolGuideText ? said + " — " + symbolGuideText : said;
}

// boxOf is a drawn thing's box, or null where it has not been laid out yet.
function boxOf(el) {
  try {
    const b = el.getBBox();
    return b && b.width > 0 && b.height > 0 ? b : null;
  } catch (_) {
    return null;
  }
}

// guideWords says in words what the guides are showing, for anybody who
// would rather read it than count dashed lines.
function guideWords(twins, lined) {
  const parts = [];
  if (twins > 0) {
    parts.push(twins === 1 ? "same size as one other"
                           : `same size as ${twins} others`);
  }
  if (lined.length) parts.push("in line by " + listOf(lined));
  return parts.join(", ");
}

// listOf reads a handful of things out as English does: commas between and
// "and" before the last. "tops and bottoms and middles" is a list written
// by a program.
function listOf(words) {
  if (words.length < 2) return words.join("");
  return words.slice(0, -1).join(", ") + " and " + words[words.length - 1];
}

// symbolLabel is a symbol's name as it should be read.
//
// A pasted symbol is named by a UUID — see Insert ▸ Symbol ▸ From the
// clipboard — and thirty-six characters of hexadecimal in a sentence is
// not a name anybody reads. The first group is enough to tell one from
// another, which is all the message is for.
function symbolLabel(name) {
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/
    .test(name) ? name.slice(0, 8) + "\u2026" : name;
}

// scaleSymbol makes the picked symbol larger or smaller.
//
// By a step of what it is now rather than to a size, so that the same press
// does the same thing whatever the symbol is already at: a tenth larger is
// a tenth larger at any size, where "to 1.1" would be a jump back to nearly
// nothing for a mark somebody had made three times as big.
//
// Per placement. The symbol itself is untouched, so the same drawing
// standing somewhere else on the page does not change.
async function scaleSymbol(by) {
  if (!pickedSymbol) return false;
  const p = new URLSearchParams({
    part: String(pickedSymbol.part), measure: String(pickedSymbol.measure),
    at: String(pickedSymbol.index + 1), name: pickedSymbol.name,
    by: by.toFixed(4),
  });
  withVoice(p, pickedSymbol.voice);
  const res = await fetch("/api/symbolscale?" + p, { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not resize it: " + (await res.text()).trim());
    return true;
  }
  const d = await res.json().catch(() => ({}));
  await refreshScore();
  markPickedSymbol();
  status(withGuides(`${symbolLabel(pickedSymbol.name)} at ${Math.round((d.scale || 1) * 100)}%`));
  return true;
}

// setSymbolScale puts it at a size outright, which is what a handle
// dragged across the page has worked out.
async function setSymbolScale(scale) {
  if (!pickedSymbol) return;
  const p = new URLSearchParams({
    part: String(pickedSymbol.part), measure: String(pickedSymbol.measure),
    at: String(pickedSymbol.index + 1), name: pickedSymbol.name,
    scale: scale.toFixed(4),
  });
  withVoice(p, pickedSymbol.voice);
  const res = await fetch("/api/symbolscale?" + p, { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not resize it: " + (await res.text()).trim());
    return;
  }
  const d = await res.json().catch(() => ({}));
  await refreshScore();
  markPickedSymbol();
  status(`${pickedSymbol.name} at ${Math.round((d.scale || 1) * 100)}%`);
}

// nudgeSymbol moves the picked symbol by a step, in staff spaces.
//
// A quarter of a space a press, and a whole one with shift: the first is
// small enough to settle a mark by eye and the second is large enough to
// cross the staff without holding the key down.
async function nudgeSymbol(dx, dy) {
  if (!pickedSymbol) return false;
  const p = new URLSearchParams({
    part: String(pickedSymbol.part), measure: String(pickedSymbol.measure),
    at: String(pickedSymbol.index + 1), name: pickedSymbol.name,
    dx: dx.toFixed(3), dy: dy.toFixed(3),
  });
  withVoice(p, pickedSymbol.voice);
  const res = await fetch("/api/movesymbol?" + p, { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not move it: " + (await res.text()).trim());
    return true;
  }
  await refreshScore();
  markPickedSymbol();
  status(withGuides(`Moved ${symbolLabel(pickedSymbol.name)}`));
  return true;
}

// elementByRef finds which measure and position an element's ref belongs to.
function elementByRef(ref) {
  if (!ref) return null;
  for (const h of state.hits) {
    for (const el of h.elements || []) {
      if (el.ref === ref) {
        return { part: h.part, measure: h.measure, index: el.index, voice: el.voice };
      }
    }
  }
  return null;
}

function setupPanning() {
  const wrap = $("#canvas-wrap");
  let panning = false;
  let startX = 0, startY = 0, scrollX = 0, scrollY = 0;

  wrap.addEventListener("mousedown", (e) => {
    const wants = e.button === 1 || ((e.ctrlKey || e.metaKey) && e.button === 0);
    if (!wants) return;
    e.preventDefault();
    panning = true;
    panned = false;
    startX = e.clientX;
    startY = e.clientY;
    scrollX = wrap.scrollLeft;
    scrollY = wrap.scrollTop;
    wrap.classList.add("panning");
  });

  window.addEventListener("mousemove", (e) => {
    if (!panning) return;
    const dx = e.clientX - startX;
    const dy = e.clientY - startY;
    // A few pixels of movement is a click with a modifier held, not a drag.
    if (Math.abs(dx) > 3 || Math.abs(dy) > 3) panned = true;
    wrap.scrollLeft = scrollX - dx;
    wrap.scrollTop = scrollY - dy;
  });

  window.addEventListener("mouseup", () => {
    if (!panning) return;
    panning = false;
    wrap.classList.remove("panning");
    // Let the click that ends the drag pass before accepting notes again.
    setTimeout(() => { panned = false; }, 0);
  });

  // macOS turns Ctrl-click into a context menu; suppress it over the score so
  // the gesture is usable there.
  wrap.addEventListener("contextmenu", (e) => {
    if (e.ctrlKey || e.metaKey) e.preventDefault();
  });
}

function setupZoomGestures() {
  // Ctrl or Command with the wheel zooms, which is what every other canvas
  // does; without the modifier the wheel scrolls as usual.
  $("#canvas-wrap").addEventListener(
    "wheel",
    (e) => {
      if (!e.ctrlKey && !e.metaKey) return;
      e.preventDefault();
      zoomAccum -= e.deltaY;
      // The trackpad sends many small deltas; accumulate so one gesture is
      // not a dozen redraws.
      if (Math.abs(zoomAccum) >= 40) {
        setZoom(state.zoom + Math.sign(zoomAccum));
        zoomAccum = 0;
      }
    },
    { passive: false }
  );
}
let zoomAccum = 0;

/* ---------- the keyboard ---------- */

// Every key the editor answers to, in one table.
//
// It was a switch, and a switch is a fine way to write sixty bindings and a
// hopeless way to read them: nothing could list them for the person using
// the program, nothing could tell you two of them had quietly ended up on
// the same key, and nothing could let anybody change one. The keystroke is
// data now, and the switch is gone.
//
// A chord is written the way it is read, with the modifiers in a fixed order:
// Mod for ctrl-or-cmd — the same binding on both, because it is the same
// finger — then Alt, then Shift, then the key. Shift is only named for keys
// that do not print a character, since the character already says it: the
// tie is "T" and not "Shift+t".
//
// group is the heading the shortcuts window lists it under, and label is the
// line it reads. Both are for the person, so they say what the key does and
// not what the function is called.
const KEY_BINDINGS = [
  // Writing notes.
  { id: "write-note", keys: "Space", group: "Writing",
    label: "Write the note the palette is showing",
    run: () => insertAtSelection(false) },
  { id: "write-rest", keys: "Enter", group: "Writing",
    label: "Write a rest of the same length",
    // A chord symbol picked up by clicking it is what Enter is about:
    // opening it for changing, with what is there already in the box. The
    // status line says so when one is selected, and nothing else is: a
    // rest written under a symbol somebody has just pointed at is not what
    // the key was pressed for.
    run: () => (state.selection?.chordSymbol
      ? chordSymbolDialog()
      : state.selection?.textMark
        ? textDialog()
        : state.selection?.marker
          ? markerDialog()
          : state.selection?.ending
            ? endingDialog()
            : state.selection?.clefChange || state.selection?.signChange
              ? openChange()
              : insertAtSelection(true)) },
  { id: "write-slash", keys: "/", group: "Writing",
    label: "Write a rhythmic slash of the same length",
    run: () => insertAtSelection(false, false, true) },
  { id: "chord-note", keys: "Mod+Space", group: "Writing",
    label: "Add another notehead to the note just written",
    run: () => chordAtCursor() },
  { id: "split-measure", menu: "split-measure", keys: "Tab", group: "Writing",
    label: "End the bar here", run: () => action("split-measure") },
  { id: "add-measure", menu: "add-measure", keys: "m", group: "Writing",
    label: "Add a bar at the end", run: () => action("add-measure") },
  { id: "delete", menu: "delete", keys: "Backspace", group: "Writing",
    label: "Delete what is picked up", run: () => action("delete") },
  { id: "mouse-writes", menu: "note-input", keys: "i", group: "Writing",
    label: "Write with the mouse, rather than pointing with it",
    run: () => setMouseWrites(!state.mouseWrites) },
  // Mod rather than a bare letter, because a bare letter is the one thing
  // the mode itself needs: every letter means a note while it is on, so the
  // key that started it could never stop it. Escape does that.
  { id: "piano-mode", menu: "piano-mode", keys: "Mod+p", group: "Writing",
    label: "Play the notes in from the letter keys",
    run: () => togglePiano() },
  // A bare letter, unlike the piano, because N is not a note's name: the
  // mode takes a to g and leaves N to stop it again, so going in and out
  // is the one key either way. See lettersKey.
  { id: "letter-mode", menu: "letter-mode", keys: "n", group: "Writing",
    label: "Write notes by their letters, a to g",
    run: () => toggleLetters() },
  { id: "type-music", menu: "type-music", keys: "Mod+k", group: "Writing",
    label: "Type the music in, at the cursor",
    run: () => toggleTypeBar() },

  // How long the next note is. The figures run down the values, with the
  // dotted ones beside the plain ones they lengthen.
  { id: "dur-whole", keys: "1", group: "Note lengths",
    label: "Whole note", run: () => pickDuration("whole", 0) },
  { id: "dur-half", keys: "2", group: "Note lengths",
    label: "Half note", run: () => pickDuration("half", 0) },
  { id: "dur-half-dot", keys: "3", group: "Note lengths",
    label: "Dotted half", run: () => pickDuration("half", 1) },
  { id: "dur-quarter", keys: "4", group: "Note lengths",
    label: "Quarter note", run: () => pickDuration("quarter", 0) },
  { id: "dur-quarter-dot", keys: "5", group: "Note lengths",
    label: "Dotted quarter", run: () => pickDuration("quarter", 1) },
  { id: "dur-eighth", keys: "8", group: "Note lengths",
    label: "Eighth note", run: () => pickDuration("eighth", 0) },
  { id: "dur-sixteenth", keys: "9", group: "Note lengths",
    label: "Sixteenth note", run: () => pickDuration("sixteenth", 0) },
  { id: "dur-32nd", keys: "0", group: "Note lengths",
    label: "Thirty-second note", run: () => pickDuration("32nd", 0) },
  { id: "dot", keys: ".", group: "Note lengths",
    label: "Dot what is picked up — again for two dots, three, then none",
    run: () => dotSelection() },

  // Accidentals, on the keys that mean raise and lower everywhere else.
  { id: "sharpen", keys: "+", group: "Accidentals",
    label: "Sharpen — again for a double sharp, again for none",
    run: () => (onDrumStaff() ? cycleDrum(1) : cycleAccidental(1)) },
  { id: "flatten", keys: "-", group: "Accidentals",
    label: "Flatten — again for a double flat, again for none",
    run: () => (onDrumStaff() ? cycleDrum(-1) : cycleAccidental(-1)) },
  // The signs as they are written, which is what a hand reaches for: a
  // sharp is #, a flat is _ and a natural is =. They do what the palette's
  // buttons do — write the sign on what is picked up, or hold it for the
  // next note where nothing is.
  { id: "accidental-sharp", keys: "#", group: "Accidentals",
    label: "Sharp", run: () => typeAccidental("sharp", "Sharp") },
  { id: "accidental-flat", keys: "_", group: "Accidentals",
    label: "Flat", run: () => typeAccidental("flat", "Flat") },
  { id: "accidental-natural", keys: "=", group: "Accidentals",
    label: "Natural — or tie, with nothing picked up",
    run: () => {
      // The sign that belongs between + and -, which is what the key is
      // next to and what = means wherever a tune is typed out in words.
      //
      // It took the written accidental away instead, and that looks like
      // nothing happening: the note goes back to whatever the key signature
      // says for it and no sign is drawn at all. What was wanted was the
      // natural — the sign that says this one is not sharp, out loud, which
      // is the whole reason anybody writes one. Pressing it again on a note
      // that already has one still takes it off, because every accidental
      // here is its own undo.
      //
      // The key is free when nothing is picked up, and tying two notes is
      // what it has always done there.
      if (pickedNotes()) void setAccidental("natural", "Natural");
      else action("tie");
    } },

  // Marks on the notes.
  //
  // The tie and the slur on the bare letters, with no shift to hold: they
  // are written all day, and the letters were spent on things that are
  // not. A word over the music is the rarer of the two that want t, so it
  // has the capital; and saving has the key every program saves with, and
  // does not need s as well. Asked for in those words.
  //
  // The capital S still slurs, as it did, for the hands that learned it.
  { id: "tie", menu: "tie", keys: "t", group: "Marks",
    label: "Tie", run: () => action("tie") },
  { id: "slur", menu: "slur", keys: "s", also: "S", group: "Marks",
    label: "Slur", run: () => action("slur") },
  { id: "beam", menu: "beam-join", keys: "b", group: "Marks",
    label: "Beam the selected notes together — on one note, break the beam before it",
    run: () => action("beam-here") },
  { id: "stem-up", menu: "stem-up", keys: "u", group: "Marks",
    label: "Stem up, or a tie above", run: () => action("stem-up") },
  { id: "stem-down", menu: "stem-down", keys: "d", group: "Marks",
    label: "Stem down, or a tie below", run: () => action("stem-down") },
  { id: "repeat-bar", menu: "repeat-bar", keys: "r", group: "Marks",
    label: "Repeat the bar before", run: () => action("repeat-bar") },
  { id: "insert-text", menu: "insert-text", keys: "T", group: "Marks",
    label: "Write a word over the music", run: () => action("insert-text") },
  { id: "insert-chord", menu: "insert-chord", keys: "c", group: "Marks",
    label: "Chord symbol", run: () => action("insert-chord") },
  { id: "set-lyrics", menu: "set-lyrics", keys: "l", group: "Marks",
    label: "Lyrics", run: () => action("set-lyrics") },
  { id: "fingering", keys: "F2", group: "Marks",
    label: "Show the fingering", run: () => toggleFingering() },

  // The marks that go on a note, on the keys NoteWorthy puts them on.
  //
  // Each of these was already a menu item and a palette button and nothing
  // else, which is three gestures for a staccato dot. They are typed far
  // more often than anything else in a score is, and the keys are the ones
  // a hand that has written music before already knows: the mark's own
  // shape where it has one, so > is a diminuendo and ^ a marcato.
  { id: "artic-accent", menu: "artic-accent", keys: "!", group: "Marks",
    label: "Accent", run: () => action("artic-accent") },
  { id: "artic-marcato", menu: "artic-marcato-up", keys: "^", group: "Marks",
    label: "Marcato", run: () => action("artic-marcato-up") },
  { id: "artic-staccato", menu: "artic-staccato", keys: ",", group: "Marks",
    label: "Staccato", run: () => action("artic-staccato") },
  { id: "artic-staccatissimo", menu: "artic-staccatissimo", keys: "'", group: "Marks",
    label: "Staccatissimo", run: () => action("artic-staccatissimo") },
  // The underscore pictures a tenuto, and it is also how a flat is written
  // wherever music is typed rather than drawn. The flat has it: an
  // accidental is reached far oftener than a tenuto, and nothing else
  // spells one. No free key pictures a tenuto, so this one sits with the
  // other articulations instead — , is staccato and ’ staccatissimo,
  // and : is the next key along.
  { id: "artic-tenuto", menu: "artic-tenuto", keys: ":", group: "Marks",
    label: "Tenuto", run: () => action("artic-tenuto") },
  { id: "hairpin-cresc", menu: "hairpin-cresc", keys: "<", group: "Marks",
    label: "Crescendo over what is picked up", run: () => action("hairpin-cresc") },
  { id: "hairpin-dim", menu: "hairpin-dim", keys: ">", group: "Marks",
    label: "Diminuendo over what is picked up", run: () => action("hairpin-dim") },
  // The slur already answers to S. This is the key NoteWorthy uses, kept
  // as well rather than instead: a second key for a thing already bound
  // costs nothing, and either hand is right. / was the tie's second key the
  // same way, and gave it up to the slash it pictures: T still ties.
  { id: "slur-semicolon", keys: ";", group: "Marks",
    label: "Slur — the same as S", run: () => action("slur") },

  // The line of the staff being written. Alt and a number, which is where
  // Sibelius puts it and so where a hand that has written music before
  // already goes; Mod and a number is the tuplets, which were here first.
  // With Mod held as well, each answers too: the same four numbers under
  // the hand of somebody who learned the voices there.
  { id: "voice-1", keys: "Alt+1", also: "Mod+Alt+1", group: "Voices",
    label: "Write in voice 1, or move the notes picked up to it", run: () => void chooseVoice(0) },
  { id: "voice-2", keys: "Alt+2", also: "Mod+Alt+2", group: "Voices",
    label: "Write in voice 2 — a second line on the same staff",
    run: () => void chooseVoice(1) },
  { id: "voice-3", keys: "Alt+3", also: "Mod+Alt+3", group: "Voices",
    label: "Write in voice 3, or move the notes picked up to it", run: () => void chooseVoice(2) },
  { id: "voice-4", keys: "Alt+4", also: "Mod+Alt+4", group: "Voices",
    label: "Write in voice 4, or move the notes picked up to it", run: () => void chooseVoice(3) },

  // Tuplets, where every other notation program puts them. Written out one
  // by one rather than worked out from a list, because this table is read as
  // often as it is run: a row nobody can grep for is a row nobody can check.
  { id: "tuplet-1", keys: "Mod+1", group: "Tuplets",
    label: "No tuplet \u2014 the group back to one note",
    run: () => setTuplet(1) },
  { id: "tuplet-2", keys: "Mod+2", group: "Tuplets",
    label: "Duplet \u2014 on a selection, those notes become the group",
    run: () => setTuplet(2) },
  { id: "tuplet-3", keys: "Mod+3", group: "Tuplets",
    label: "Triplet \u2014 on a selection, those notes become the group",
    run: () => setTuplet(3) },
  { id: "tuplet-4", keys: "Mod+4", group: "Tuplets",
    label: "Quadruplet \u2014 on a selection, those notes become the group",
    run: () => setTuplet(4) },
  { id: "tuplet-5", keys: "Mod+5", group: "Tuplets",
    label: "Quintuplet \u2014 on a selection, those notes become the group",
    run: () => setTuplet(5) },
  { id: "tuplet-6", keys: "Mod+6", group: "Tuplets",
    label: "Sextuplet \u2014 on a selection, those notes become the group",
    run: () => setTuplet(6) },
  { id: "tuplet-7", keys: "Mod+7", group: "Tuplets",
    label: "Septuplet \u2014 on a selection, those notes become the group",
    run: () => setTuplet(7) },
  { id: "tuplet-8", keys: "Mod+8", group: "Tuplets",
    label: "Octuplet \u2014 on a selection, those notes become the group",
    run: () => setTuplet(8) },
  { id: "tuplet-9", keys: "Mod+9", group: "Tuplets",
    label: "Nonuplet \u2014 on a selection, those notes become the group",
    run: () => setTuplet(9) },

  // Moving about, and what is picked up.
  { id: "cursor-left", keys: "ArrowLeft", group: "Selecting and moving",
    label: "Back one note — or move the selection back",
    run: () => {
      if (textPicked()) void moveTextMark(-textStep, 0);
      else if (state.multi.length) slideSelection(-1); else moveCursorBy(-1);
    } },
  { id: "cursor-right", keys: "ArrowRight", group: "Selecting and moving",
    label: "On one note — or move the selection on",
    run: () => {
      if (textPicked()) void moveTextMark(textStep, 0);
      else if (state.multi.length) slideSelection(1); else moveCursorBy(1);
    } },
  { id: "extend-left", keys: "Shift+ArrowLeft", group: "Selecting and moving",
    label: "Take the selection one note further back",
    run: () => { if (textPicked()) void moveTextMark(-1, 0); else extendSelection(-1); } },
  { id: "extend-right", keys: "Shift+ArrowRight", group: "Selecting and moving",
    label: "Take the selection one note further on",
    run: () => { if (textPicked()) void moveTextMark(1, 0); else extendSelection(1); } },
  // One note picked up is picked up, the same as twenty. Asked of the
  // dragged selection alone, these moved the cursor instead wherever a note
  // had been picked up by clicking it — and moving the cursor lets go of
  // the note, so the arrow appeared to do nothing and quietly dropped the
  // selection as well.
  { id: "cursor-up", menu: "pitch-up", keys: "ArrowUp", group: "Selecting and moving",
    label: "Up a step — or move the selected notes up",
    run: () => {
      if (textPicked()) void moveTextMark(0, -textStep);
      else if (articulationPicked()) void moveArticulation(1);
      else if (heldForMoving()) void nudge(1); else moveCursorPitch(1);
    } },
  { id: "cursor-down", menu: "pitch-down", keys: "ArrowDown", group: "Selecting and moving",
    label: "Down a step — or move the selected notes down",
    run: () => {
      if (textPicked()) void moveTextMark(0, textStep);
      else if (articulationPicked()) void moveArticulation(-1);
      else if (heldForMoving()) void nudge(-1); else moveCursorPitch(-1);
    } },
  { id: "cursor-up-octave", menu: "octave-up", keys: "Shift+ArrowUp", group: "Selecting and moving",
    label: "Up an octave",
    run: () => {
      if (textPicked()) void moveTextMark(0, -1);
      else if (heldForMoving()) void nudge(7); else moveCursorPitch(7);
    } },
  { id: "cursor-down-octave", menu: "octave-down", keys: "Shift+ArrowDown", group: "Selecting and moving",
    label: "Down an octave",
    run: () => {
      if (textPicked()) void moveTextMark(0, 1);
      else if (heldForMoving()) void nudge(-7); else moveCursorPitch(-7);
    } },
  { id: "chord-above", keys: "Mod+ArrowUp", group: "Writing",
    label: "Add a note above the chord picked up \u2014 then the arrows move it",
    run: () => growChord(1) },
  { id: "chord-below", keys: "Mod+ArrowDown", group: "Writing",
    label: "Add a note below the chord picked up \u2014 then the arrows move it",
    run: () => growChord(-1) },
  { id: "nudge-up", keys: "Alt+ArrowUp", group: "Selecting and moving",
    label: "Move the note or rest up a step",
    run: () => { if (articulationPicked()) void moveArticulation(1); else void nudge(1); } },
  { id: "nudge-down", keys: "Alt+ArrowDown", group: "Selecting and moving",
    label: "Move the note or rest down a step",
    run: () => { if (articulationPicked()) void moveArticulation(-1); else void nudge(-1); } },
  // Moving the music to another key, which is not the same thing as moving
  // notes about the staff: a semitone here is a minor second, so the notes
  // land spelled the way the new key spells them — C to D flat going up,
  // and not to a C sharp the signature knows nothing about.
  { id: "shift-earlier", keys: "Mod+ArrowLeft", group: "Selecting and moving",
    label: "Move the notes themselves earlier", run: () => shiftPassage(-1) },
  { id: "shift-later", keys: "Mod+ArrowRight", group: "Selecting and moving",
    label: "Move the notes themselves later", run: () => shiftPassage(1) },
  { id: "select-all", menu: "select-all", keys: "Mod+a", group: "Selecting and moving",
    label: "Pick up the whole staff", run: () => selectAll() },
  { id: "clear-selection", keys: "Escape", group: "Selecting and moving",
    label: "Stop playing, or let go of the selection",
    run: () => {
      if (state.octaveEnding) {
        state.octaveEnding = null;
        status("The octave line is as it was");
        return;
      }
      if (state.playing || state.pausedAt !== null) stop(); else clearSelection();
    } },
  { id: "jump", menu: "jump", keys: "j", group: "Selecting and moving",
    label: "Go to a bar", run: () => action("jump") },
  { id: "jump-mod", keys: "Mod+g", group: "Selecting and moving",
    label: "Go to a bar", run: () => void jumpToMeasure() },

  // The clipboard and the history, where every other program puts them.
  { id: "copy", menu: "copy", keys: "Mod+c", group: "Editing",
    label: "Copy", run: () => void copySelection() },
  { id: "cut", menu: "cut", keys: "Mod+x", group: "Editing",
    label: "Cut", run: () => void cutSelection() },
  { id: "paste", menu: "paste", keys: "Mod+v", group: "Editing",
    label: "Paste", run: () => void pasteClipboard() },
  { id: "undo", menu: "undo", keys: "Mod+z", group: "Editing",
    label: "Undo", run: () => void stepHistory("undo") },
  { id: "redo", menu: "redo", keys: "Mod+Z", group: "Editing",
    label: "Redo", run: () => void stepHistory("redo") },
  { id: "repeat-last", menu: "repeat-last", keys: "Mod+r", group: "Editing",
    label: "Repeat the last action", run: () => void repeatLast() },
  { id: "redo-y", keys: "Mod+y", group: "Editing",
    label: "Redo", run: () => void stepHistory("redo") },

  // Playing it.
  { id: "play", keys: "Shift+Space", group: "Playing",
    label: "Play, pause, and carry on from where it paused",
    run: () => void togglePlay() },
  { id: "play-from-start", keys: "Mod+Shift+Space", group: "Playing",
    label: "Play from the beginning", run: () => void playFromStart() },

  // The file, and the window.
  // With the modifier, as everywhere else: a bare n is a key typed while
  // writing music, and one slip of it threw the whole score away.
  { id: "new", menu: "new", keys: "Mod+n", group: "The file",
    label: "New score", run: () => action("new") },
  { id: "open", menu: "open", keys: "o", group: "The file",
    label: "Open", run: () => action("open") },
  // The key every other program on the machine saves with, which is Mod —
  // ⌘ on a Mac, Ctrl everywhere else — and that one alone. The bare s
  // saved too, once; it slurs now. See the tie and the slur.
  { id: "save", menu: "save", keys: "Mod+s", group: "The file",
    label: "Save", run: () => action("save") },
  // Save with shift held: the same key, and a line asked for to say what
  // this version is. See saveWithNote.
  { id: "save-note", menu: "save-note", keys: "Mod+S", group: "The file",
    label: "Save with a note", run: () => action("save-note") },
  { id: "print", menu: "print", keys: "p", group: "The file",
    label: "Print", run: () => action("print") },
  { id: "save-pdf", menu: "save-pdf", keys: "P", group: "The file",
    label: "Export as PDF", run: () => action("save-pdf") },
  { id: "save-svg", menu: "save-svg", keys: "e", group: "The file",
    label: "Export as SVG", run: () => action("save-svg") },
  { id: "save-page", menu: "save-page", keys: "H", group: "The file",
    label: "Export as a web page", run: () => action("save-page") },
  { id: "fullscreen", keys: "f", group: "The window",
    label: "Fill the screen", run: () => action("fullscreen") },
  { id: "fullscreen-f11", keys: "F11", group: "The window",
    label: "Fill the screen", run: () => action("fullscreen") },
  { id: "zoom-in", keys: "Mod++", group: "The window",
    label: "Bigger", run: () => setZoom(state.zoom + 1) },
  { id: "zoom-in-equals", keys: "Mod+=", group: "The window",
    label: "Bigger", run: () => setZoom(state.zoom + 1) },
  { id: "zoom-out", keys: "Mod+-", group: "The window",
    label: "Smaller", run: () => setZoom(state.zoom - 1) },
  { id: "zoom-out-under", keys: "Mod+_", group: "The window",
    label: "Smaller", run: () => setZoom(state.zoom - 1) },
  { id: "zoom-reset", keys: "Mod+0", group: "The window",
    label: "Back to the usual size", run: () => setZoom(8) },
  // The page as it will be printed, and back to the strip it is written
  // in: one key for both, since it is the same question asked again.
  { id: "view-mode", keys: "Mod+e", group: "The window",
    label: "Paginated, or back to the continuous strip",
    run: () => action(state.mode === "strip" ? "mode-page" : "mode-strip") },
  // No menu named, though the entry is on one: what stands beside
  // Concert pitch there is its tick, and a key written in would be
  // written over it.
  { id: "view-concert", keys: "Mod+K", group: "The window",
    label: "Concert pitch, or back to written pitch", run: () => action("view-concert") },
];

// chordParts splits a keystroke into the modifiers and the key.
//
// Plus is both the separator and a key, so "Mod++" splits into three pieces
// of which the last two are empty: the key is the plus that was lost between
// them.
function chordParts(chord) {
  const parts = chord.split("+");
  if (parts.length > 1 && parts[parts.length - 1] === "") {
    return { mods: parts.slice(0, -2), key: "+" };
  }
  return { mods: parts.slice(0, -1), key: parts[parts.length - 1] };
}

// shortcutText is the keystroke as it should be read, which is not quite how
// it is stored: Mod is a key with a different name on each platform, and the
// space bar is not a space.
function shortcutText(chord, compact) {
  const mac = navigator.platform.startsWith("Mac");
  const { mods, key } = chordParts(chord);
  // A capital letter is shift and that letter, and reading it as the letter
  // alone would have the tie look like a press of t.
  const named = /^[A-Z]$/.test(key) && !mods.includes("Shift")
    ? mods.concat("Shift") : mods;
  // Keycaps are read in upper case whether or not shift is held — the key
  // next to A is S, and what distinguishes Save from Slur is the arrow
  // above, not the case of the letter.
  const shown = named.map((m) => {
    if (m === "Mod") return mac ? "\u2318" : "Ctrl";
    if (m === "Alt") return mac ? "\u2325" : "Alt";
    if (m === "Shift") return "\u21e7";
    return m;
  });
  shown.push(((part) => {
    if (/^[a-z]$/.test(part)) return part.toUpperCase();
    switch (part) {
      case "Space": return "Space";
      case "ArrowLeft": return "\u2190";
      case "ArrowRight": return "\u2192";
      case "ArrowUp": return "\u2191";
      case "ArrowDown": return "\u2193";
      case "Enter": return "\u21b5";
      case "Backspace": return "\u232b";
      case "Escape": return "Esc";
      case "Tab": return "\u21e5";
    }
    return part;
  })(key));
  return shown.join(compact ? "" : " ");
}

// syncMenuKeys writes the keys into the menus.
//
// The hints were in the markup, which was fine while the keys could not
// change and is a promise the program cannot keep now that they can: a menu
// still offering Ctrl+S after somebody moved Save is worse than no hint. The
// dynamics and the hairpins keep theirs, because what is in their kbd is the
// name of the marking and not a key at all.
/*
 * The pictures in the menus.
 *
 * gscore 0.0.9 drew the mark beside every menu entry that writes one, so a
 * staccato was found by looking for the dot rather than by reading seven
 * words. Asked for again: "I had icons in menu to help the user to quickly
 * find what they wanted."
 *
 * They are glyphs from the score's own font, so a menu entry shows exactly
 * the mark it writes — not a picture of one. Entries that write nothing on
 * the page have none, because an icon that stands for nothing is one more
 * thing to read.
 *
 * Colour carries the meaning, as it did in 0.0.9: what the entry writes is
 * red, and anything there only to show where it goes is the black of the
 * text around it. So a staccato is a black note with a red dot under it,
 * and an accidental — which is the whole of what that entry writes — is
 * red on its own. "It helps to know what it does more easily."
 *
 * Two characters means a note with a mark on it: the first is the note and
 * the second is the mark, hung under it and centred by its own ink so that
 * a dot and a wedge both land where they should.
 *
 * The names in the comments are the canonical SMuFL ones, so the characters
 * can be checked against the font rather than taken on trust.
 */
const MENU_ICONS = {
  // Going somewhere, and taking music with you.
  //
  // The arrow pointing along is what the old program put beside "jump to
  // measure", and it is the right picture: the others here move a note up
  // or down and this one moves you along the piece. Transposing is the
  // music moving up and along at once, which is what the diagonal says.
  "jump": "\ueb62",               // arrowBlackRight
  // The end of a staff is further along the same arrow, with the barline
  // it stops at: a thin and a thick line, which is how a piece ends.
  "staff-end": "\ue032",          // barlineFinal
  "transpose": "\ueb61",          // arrowBlackUpRight

  // Moving a note up and down the staff.
  "pitch-up": "\ueb60",            // arrowBlackUp
  "pitch-down": "\ueb64",          // arrowBlackDown
  "octave-up": "\ueb60",           // arrowBlackUp
  "octave-down": "\ueb64",         // arrowBlackDown

  // Stems: the note drawn the way its stem will point says what the entry
  // does, and a bare stem glyph says nothing at all.
  "stem-up": "\ue1d5",             // noteQuarterUp
  "stem-down": "\ue1d6",           // noteQuarterDown

  // Accidentals.
  "acc-sharp": "\ue262",           // accidentalSharp
  "acc-flat": "\ue260",            // accidentalFlat
  "acc-natural": "\ue261",         // accidentalNatural
  "acc-dsharp": "\ue263",          // accidentalDoubleSharp
  "acc-dflat": "\ue264",           // accidentalDoubleFlat
  "acc-qsharp": "\ue282",          // accidentalQuarterToneSharpStein
  "acc-qflat": "\ue284",           // accidentalNarrowReversedFlat, as the page draws it
  "acc-parens": "\ue26a",          // accidentalParensLeft

  // Noteheads, each drawn as itself.
  "head-brackets": "\ue0f5\ue0a4\ue0f6", // noteheadParenthesisLeft noteheadBlack noteheadParenthesisRight
  "head-run-brackets": "\ue26a\ue0a4\ue0a4\ue26b", // accidentalParensLeft noteheadBlack noteheadBlack accidentalParensRight
  "head-normal": "\ue0a4",          // noteheadBlack
  "head-x": "\ue0a9",               // noteheadXBlack
  "head-circle-x": "\ue0b3",        // noteheadCircleX
  "head-plus": "\ue0af",            // noteheadPlusBlack
  "head-circled": "\ue0e4",         // noteheadCircledBlack
  "head-square": "\ue0b9",          // noteheadSquareBlack
  "head-triangle": "\ue0be",        // noteheadTriangleUpBlack
  "head-triangle-down": "\ue0c7",   // noteheadTriangleDownBlack
  "head-diamond": "\ue0db",         // noteheadDiamondBlack
  "head-slashed": "\ue0cf",         // noteheadSlashedBlack1
  "head-back-slashed": "\ue0d0",    // noteheadSlashedBlack2
  "head-arrow-up": "\ue0f0",        // noteheadLargeArrowUpBlack
  "head-arrow-down": "\ue0f4",      // noteheadLargeArrowDownBlack
  "head-slash": "\ue101",           // noteheadSlashHorizontalEnds

  // Articulations, each on the note it is written on. Under it, because the
  // note is drawn with its stem up and an articulation goes on the side
  // away from the stem.
  "artic-staccato": "\ue1d5\ue4a3",      // noteQuarterUp articStaccatoBelow
  "artic-staccatissimo": "\ue1d5\ue4a7", // noteQuarterUp articStaccatissimoBelow
  "artic-tenuto": "\ue1d5\ue4a5",        // noteQuarterUp articTenutoBelow
  "artic-accent": "\ue1d5\ue4a1",        // noteQuarterUp articAccentBelow
  // The two marcatos differ by which way the wedge points, so they show the
  // wedge they write rather than both showing the same one.
  "artic-marcato-up": "\ue1d5\ue4ac",    // noteQuarterUp articMarcatoAbove
  "artic-marcato-down": "\ue1d5\ue4ad",  // noteQuarterUp articMarcatoBelow

  // Where the player breathes: the sign itself, since each of these is a
  // different sign rather than a different way of writing one. They go
  // after the note, so the note comes first here too.
  "breath-comma": "\ue1d5\ue4ce",        // noteQuarterUp breathMarkComma
  "breath-tick": "\ue1d5\ue4cf",         // noteQuarterUp breathMarkTick
  "breath-caesura": "\ue1d5\ue4d1",      // noteQuarterUp caesura
  "breath-caesura-curved": "\ue1d5\ue4d4", // noteQuarterUp caesuraCurved

  // Ties and slurs.
  "slur": "\ue1fd",                // textTie
  "tie": "\ue1fd",                 // textTie
  "tie-head": "\ue1fd",            // textTie

  // What is written on a bar.
  "bar-single": "\ue030",          // barlineSingle
  "bar-double": "\ue031",          // barlineDouble
  "bar-final": "\ue032",           // barlineFinal
  "bar-heavy-light": "\ue033",     // barlineReverseFinal
  "bar-open": "\ue040",            // repeatLeft
  "bar-close": "\ue041",           // repeatRight
  // The repeat signs, the places a direction sends the player to, and the
  // directions themselves. A direction's picture is its own sign, and
  // what it stops at after it: a D.C. that ends at the Fine carries the
  // final barline, one that goes on to the coda carries the coda.
  "repeat-bars": "\ue042",         // repeatRightLeft
  "repeat-open": "\ue040",         // repeatLeft
  "repeat-close": "\ue041",        // repeatRight
  "sign-segno": "\ue047",          // segno
  "sign-coda": "\ue048",           // coda
  "sign-fine": "\ue032",           // barlineFinal
  "jump-dc": "\ue046",             // daCapo
  "jump-dc-fine": "\ue046\ue032", // daCapo barlineFinal
  "jump-dc-coda": "\ue046\ue048", // daCapo coda
  "jump-ds": "\ue045",             // dalSegno
  "jump-ds-fine": "\ue045\ue032", // dalSegno barlineFinal
  "jump-ds-coda": "\ue045\ue048", // dalSegno coda
  "repeat-bar": "\ue500",          // repeat1Bar
  "slash-fill": "\ue100",          // noteheadSlashVerticalEnds
  "slash-rhythm": "\ue101",        // noteheadSlashHorizontalEnds
  "repeat-2bars": "\ue501",        // repeat2Bars

  // Dynamics.
  "dyn-pppp": "\ue529",            // dynamicPPPP
  "dyn-ppp": "\ue52a",             // dynamicPPP
  "dyn-pp": "\ue52b",              // dynamicPP
  "dyn-p": "\ue520",               // dynamicPiano
  "dyn-mp": "\ue52c",              // dynamicMP
  "dyn-mf": "\ue52d",              // dynamicMF
  "dyn-f": "\ue522",               // dynamicForte
  "dyn-ff": "\ue52f",              // dynamicFF
  "dyn-fff": "\ue530",             // dynamicFFF
  "dyn-custom": "\ue540",          // dynamicMessaDiVoce: the swell nobody can spell

  // Lines over a stretch of music.
  "hairpin-cresc": "\ue53e",       // dynamicCrescendoHairpin
  "hairpin-dim": "\ue53f",         // dynamicDiminuendoHairpin
  "octave-8va": "\ue511",          // ottavaAlta
  "octave-8vb": "\ue51c",          // ottavaBassaVb
  "octave-15ma": "\ue515",         // quindicesimaAlta
  "octave-15mb": "\ue51d",         // quindicesimaBassaMb

  // Tuplets and tremolos.
  "tuplet-3": "\ue883",            // tuplet3
  "tuplet-4": "\ue884",            // tuplet4
  "tuplet-5": "\ue885",            // tuplet5
  "tuplet-6": "\ue886",            // tuplet6
  "tuplet-7": "\ue887",            // tuplet7
  "tuplet-8": "\ue888",            // tuplet8
  "tuplet-9": "\ue889",            // tuplet9
  "tremolo-1": "\ue220",           // tremolo1
  "tremolo-2": "\ue221",           // tremolo2
  "tremolo-3": "\ue222",           // tremolo3
  "tremolo-4": "\ue223",           // tremolo4
  "tremolo-pair-1": "\ue220",      // tremolo1
  "tremolo-pair-2": "\ue221",      // tremolo2
  "tremolo-pair-3": "\ue222",      // tremolo3
  "tremolo-buzz": "\ue22a",        // buzzRoll

  // How a fretted instrument plays the note. The font carries the ones
  // that are signs — the vibrato strokes, the tapping hand, the harmonic
  // circle, the laissez vibrer tick — and the arrows the bends are drawn
  // with. The rest are drawn, down in MENU_DRAWINGS: a hammer-on is a
  // slur with a letter over it, and no font has that.
  "tab-bend": "\ueb61",            // arrowBlackUpRight
  "tab-bend-half": "\ueb71",       // arrowOpenUpRight
  "tab-bend-release": "\ueb63",    // arrowBlackDownRight
  "tab-pre-bend": "\ueb60",        // arrowBlackUp
  "tab-vibrato": "\ueab2",         // guitarVibratoStroke
  "tab-wide-vibrato": "\ueab3",    // guitarWideVibratoStroke
  "tab-palm-mute": "\ue638",       // pluckedDamp
  "tab-let-ring": "\ue4ba",        // articLaissezVibrerAbove
  "tab-natural-harmonic": "\ue614", // stringsHarmonic
  "tab-tap": "\ue841",             // guitarRightHandTapping
  "tab-dead-note": "\ue0a9",       // noteheadXBlack

  // The metronome mark: the note the beats are counted in, which is the
  // left half of what the mark says.
  "view-tempomark": "\ueca5",      // metNoteQuarterUp
  "view-beatmarks": "\ueb64",      // arrowBlackDown: the mark it draws
  "metronome": "\ueca5",           // metNoteQuarterUp: the beat it ticks
  "note-colours": "\ue0a4",       // noteheadBlack: the head it colours

  // What is written on a note or a staff.
  "insert-note": "\ue1d5",         // noteQuarterUp
  "insert-rest": "\ue4e5",         // restQuarter
  "set-key": "\ue262",             // accidentalSharp
  "set-time": "\ue08a",            // timeSigCommon
  "insert-clef": "\ue050",         // gClef

  // The marks that had no way in. Each is its own sign and nothing else
  // looks like it, which is the whole reason a palette is drawn in the
  // music font.
  "trill": "\ue566",               // ornamentTrill
  "pedal": "\ue650",               // keyboardPedalPed
  "pedal-text": "\ue650\ue655",    // keyboardPedalPed keyboardPedalUp
  "pedal-change": "\ue659",        // keyboardPedalSost
  "arpeggio-up": "\ue634",         // arpeggiatoUp
  "arpeggio-down": "\ue635",       // arpeggiatoDown
  "gliss": "\ue585",               // glissandoUp
  "grace": "\ue560",               // graceNoteAcciaccaturaStemUp
  "grace-add": "\ue564",           // graceNoteSlashStemUp
  "grace-appoggiatura": "\ue562",  // graceNoteAppoggiaturaStemUp
  "grace-slash": "\ue560",         // graceNoteAcciaccaturaStemUp
  "grace-unslash": "\ue562",       // graceNoteAppoggiaturaStemUp
  "grace-slur": "\ue560\ue1fd",    // graceNoteAcciaccaturaStemUp textTie
  // A staff of pitches, which is the thing this adds: the tab it goes over
  // is already there.
  // A picture used as it is, rather than a grid traced from one. The
  // camera says "a picture that was taken rather than drawn", which is
  // exactly the difference between this entry and the one above it.
  "symbol-picture": "\ueb1b",      // elecCamera
  "pair-notation": "\ue014",       // staff5Lines
  "pair-tab": "\ue06d",            // 6stringTabClef
  "group-brace": "\ue000",         // brace
  "group-bracket": "\ue002",       // bracket

  // Writing notes: the same note the entry is about to put down.
  "note-input": "\ue1d5",          // noteQuarterUp

  // Bars. A plain barline for the one that adds a bar, and the dashed one
  // for the entry that cuts a bar in two — a dashed line is where a thing
  // is to be divided, which is what the entry does.
  "add-measure": "\ue030",         // barlineSingle
  // Bars pushed in rather than added on: the repeat-dots barline, which
  // is the one that reads as "and more of it here".
  "insert-measures": "\ue034",     // barlineHeavy
  // And the bar taken out again: the final barline, which is what the end
  // of the music looks like once the spare bars after it have gone.
  "remove-measure": "\ue032",      // barlineFinal
  "split-measure": "\ue036",       // barlineDashed
  // The rest that is drawn in the gap, which is what the entry takes away.
  "close-gap": "\ue4e6",           // rest8th
  "track-barlines": "\ue030",      // barlineSingle

  // The guitar frame, which is the one of these the font really has.
  "chord-builder": "\ue856",       // fretboard6String

  // The tempo mark, which is written as a note and a number.
  "set-tempo": "\ueca5",           // metNoteQuarterUp

  // Staves that are not five lines of pitches, and what is written on them.
  "tab": "\ue06d",                 // 6stringTabClef
  // Moving the written pitch of a tab staff is transposing, so it is the
  // arrow the transpose entry uses and not another tab clef: the entry is
  // about the move, not about the staff.
  "tab-transposition": "\ueb61",   // arrowBlackUpRight
  // Moving a note along the neck is a move up or down the page, and that
  // is what the arrows say. Not a string number: the entry is about
  // taking the note somewhere, not about where it ends up.
  "string-up": "\ueb60",           // arrowBlackUp
  "string-down": "\ueb64",         // arrowBlackDown
  "fingering": "\ued11",           // fingering1
  "add-grand-staff": "\ue000",     // brace

  // What a run of empty bars is drawn as, which is what the entry turns on.
  "view-multirest": "\ue4ee",      // restHBar

  // Looking at the music rather than writing it.
  "harmonics": "\ue614",           // stringsHarmonic
  "rhythm": "\ue101",              // noteheadSlashHorizontalEnds
};

// menuIconSize is the staff height a menu picture is drawn at, in pixels.
// Larger than the words beside it: a notehead set at text size is a dot.
const menuIconSize = 21;

// syncMenuIcons draws the mark beside every menu entry that writes one.
//
// Written in from the table rather than into the markup, for the reason the
// keys are: a hundred and sixty entries kept in step by hand are a hundred
// and sixty chances to put a sharp beside the flat.
//
// Every entry gets the element, including the ones with no icon. It is empty
// for those, and it holds the column open so the words line up — a menu
// where half the labels are indented and half are not is harder to read than
// one with no pictures at all.
function syncMenuIcons() {
  for (const b of document.querySelectorAll("[data-action]")) {
    if (b.querySelector(".menu-icon")) continue;
    const i = document.createElement("i");
    i.className = "menu-icon";
    const ch = MENU_ICONS[b.dataset.action];
    if (ch) {
      // Two characters is a note with a mark on it. The note is drawn in
      // the colour of the words beside it and the mark in the colour kept
      // for what an entry writes.
      i.textContent = [...ch][0];
      const mark = [...ch].slice(1).join("");
      if (mark) i.dataset.mark = mark;
      else i.classList.add("is-mark");
      i.dataset.size = String(menuIconSize);
    } else {
      // Not music, so not the music font and not the marks' colour: a
      // drawing of our own, in the ink the words are written in.
      //
      // A command made at run time — one of the scripts in the plugins
      // folder — is named for the file it is in, which nobody can draw a
      // picture of in advance. Those are named kind:rest, so the kind in
      // front of the colon carries the drawing and every one of them gets
      // it.
      const kind = b.dataset.action.split(":")[0];
      const drawing = MENU_DRAWINGS[b.dataset.action] || MENU_DRAWINGS[kind];
      if (drawing) i.innerHTML = menuDrawing(drawing);
    }
    b.insertBefore(i, b.firstChild);
  }
  fitGlyphs(document);
}

function syncMenuKeys() {
  for (const b of KEY_BINDINGS) {
    if (!b.menu) continue;
    const el = document.querySelector(`[data-action="${b.menu}"] kbd`);
    if (!el) continue;
    // Both keys where there are two, the command's own first. A menu that
    // showed one of them would be telling half the truth about Save.
    const key = keyFor(b);
    let text = shortcutText(key, true);
    if (b.also && !(b.id in (state.keys || {}))) {
      text += " " + shortcutText(b.also, true);
    }
    el.textContent = text;
    // A bare letter is a key piano mode borrows while it is on, and the
    // menu says so by striking the hint through. Every letter, because the
    // mode takes all twenty-six places and every keyboard has the same
    // twenty-six letters on them somewhere. Marked here rather than when
    // the mode is switched, because which keys they are is a fact about
    // the binding and does not change with the mode — and a key somebody
    // has rebound is marked or unmarked as it should be, because this runs
    // again when they do.
    if (/^[a-z]$/.test(key)) el.dataset.lent = "";
    else delete el.dataset.lent;
  }
}

// shortcutsDialog lists every key, and lets one be changed.
//
// The list is built from the table rather than written out, so a binding
// added to the program is a binding that shows up here. Nothing to keep in
// step, which is the only reason this can be trusted to be complete.
// redrawShortcuts is the open window's own draw, so that Reset all can take
// effect in front of the person rather than after they close it.
let redrawShortcuts = null;

async function shortcutsDialog() {
  const dlg = $("#shortcuts");
  const body = $("#shortcuts-list");

  const draw = () => {
    const bound = boundKeys();
    body.innerHTML = "";
    const groups = [];
    for (const b of KEY_BINDINGS) {
      let g = groups.find((x) => x.name === b.group);
      if (!g) groups.push(g = { name: b.group, rows: [] });
      g.rows.push(b);
    }
    for (const g of groups) {
      const h = document.createElement("h3");
      h.textContent = t(g.name);
      body.appendChild(h);
      for (const b of g.rows) {
        const chord = keyFor(b);
        const row = document.createElement("div");
        row.className = "shortcut";

        const key = document.createElement("kbd");
        key.textContent = shortcutText(chord);
        if (b.also && !(b.id in (state.keys || {}))) {
          key.textContent += "  " + shortcutText(b.also);
        }
        // A binding another one has taken over is still listed, because it
        // is still in the program; saying so is better than showing a key
        // that does nothing.
        if (bound.get(chord) !== b) {
          row.classList.add("shadowed");
          key.title = t("Taken by") + " " + t(bound.get(chord).label);
        }
        row.appendChild(key);

        const what = document.createElement("span");
        what.textContent = t(b.label);
        row.appendChild(what);

        const change = document.createElement("button");
        change.type = "button";
        change.className = "linklike";
        change.textContent = (state.keys || {})[b.id]
          ? t("Change") + " \u00b7 " + t("reset") : t("Change");
        change.addEventListener("click", () => {
          if ((state.keys || {})[b.id] && change.textContent.endsWith("reset")) {
            // Two things on one button is one thing too many, so the second
            // click is what it offers once there is something to reset.
            delete state.keys[b.id];
            void saveKeys();
            draw();
            return;
          }
          key.textContent = "Press a key\u2026";
          row.classList.add("catching");
          state.catchKey = (got) => {
            row.classList.remove("catching");
            if (got) {
              state.keys = state.keys || {};
              state.keys[b.id] = got;
              void saveKeys();
            }
            draw();
          };
        });
        row.appendChild(change);
        body.appendChild(row);
      }
    }
  };
  redrawShortcuts = draw;
  draw();

  await new Promise((resolve) => {
    const done = () => {
      state.catchKey = null;
      redrawShortcuts = null;
      dlg.removeEventListener("close", done);
      resolve();
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
}

// saveKeys keeps the changed bindings, and only the changed ones.
async function saveKeys() {
  syncMenuKeys();
  try {
    await fetch("/api/settings?keys=" +
                encodeURIComponent(JSON.stringify(state.keys || {})),
                { method: "POST" });
  } catch (_) {
    // Served without a disk behind it: the bindings hold for this session.
  }
}

// resetKeys puts every binding back to the key it came with.
async function resetKeys() {
  state.keys = {};
  await saveKeys();
  status("Every key back to its default");
}

// chordOf is the keystroke, written the way the table writes it.
function chordOf(e) {
  const parts = [];
  if (e.ctrlKey || e.metaKey) parts.push("Mod");
  if (e.altKey) parts.push("Alt");
  let key = e.key === " " ? "Space" : e.key;
  // Except on a Mac with ⌘ held, which hands over the letter as if shift
  // were not: ⌘⇧S arrives as "s" with shift down, and read as it came it
  // is ⌘S — so the key for Save with a note saved without asking for one,
  // and ⌘⇧Z took back what it was meant to do again. Put back the way
  // every other keyboard sends it.
  if (e.shiftKey && (e.metaKey || e.ctrlKey) && key.length === 1 &&
      key.toUpperCase().length === 1) {
    key = key.toUpperCase();
  }
  // Shift is in the character for anything a keyboard prints, so naming it
  // as well would make the tie "Shift+T" and match nothing.
  if (e.shiftKey && key.length > 1) parts.push("Shift");
  parts.push(key);
  return parts.join("+");
}

// keyFor is the keystroke a command is on, the one that was asked for or the
// one it came with.
function keyFor(b) {
  const mine = (state.keys || {})[b.id];
  return mine || b.keys;
}

// boundKeys is what each keystroke does, built fresh so that changing one
// takes effect without reloading.
//
// Later wins, so a keystroke somebody has asked for beats a default on the
// same keys — otherwise taking Mod+c for something else would leave Copy
// still answering to it and the new binding dead.
function boundKeys() {
  const out = new Map();
  // The second key a command answers to as well as its own, where it has
  // one. Laid down first, so a binding that holds that chord in its own
  // right — its default or somebody's own — beats it.
  for (const b of KEY_BINDINGS) {
    if (b.also) out.set(b.also, b);
  }
  for (const b of KEY_BINDINGS) {
    if (!(b.id in (state.keys || {}))) out.set(b.keys, b);
  }
  for (const b of KEY_BINDINGS) {
    const mine = (state.keys || {})[b.id];
    if (mine) out.set(mine, b);
  }
  return out;
}

// bindingFor is what a keystroke does, or nothing where it does nothing.
//
// The chord as it was pressed, and then the character alone where the
// modifiers were how that character was typed at all. On a good many
// layouts # or _ is Option or AltGr with a digit, so a binding written
// against the character would be unreachable for the people whose keyboards
// make it that way — which is most of them outside the US.
//
// Only where nothing claims the chord, so a real Alt binding still wins, and
// only for punctuation: Alt with a letter, a digit or a named key is a chord
// and is left alone.
function bindingFor(e) {
  const keys = boundKeys();
  const bound = keys.get(chordOf(e));
  if (bound) return bound;
  if (e.altKey && !e.ctrlKey && !e.metaKey &&
      e.key.length === 1 && !/[\p{L}\p{N}]/u.test(e.key)) {
    const typed = keys.get(e.key);
    if (typed) return typed;
  }
  // And last the number on the key itself, where Alt has made something
  // else of it. A Mac sends Alt with 1 as "¡" and with 3 as "£", so a
  // binding written as Alt+3 answered on every keyboard but that one —
  // the voices could not be chosen from the keys at all. After the two
  // above, so that a layout on which Alt and a number is how # is typed
  // still gets its sharp.
  const digit = e.altKey && /^Digit\d$/.test(e.code || "") ? e.code.slice(5) : "";
  if (digit && digit !== e.key) {
    return keys.get(chordOf({ key: digit, altKey: true, shiftKey: e.shiftKey,
                              ctrlKey: e.ctrlKey, metaKey: e.metaKey })) || null;
  }
  return null;
}

// The groups of keys Repeat keeps. Writing a note, moving about and the
// clipboard are left out: each is one key already.
const REPEATED_GROUPS = new Set(["Tuplets", "Marks", "Accidentals", "Voices"]);

function setupKeys() {
  document.addEventListener("keydown", (e) => {
    // The keystroke that closes the tab this score is in is the same
    // wherever the keys happen to be, in a word being typed as much as on
    // the staff: it is let past here and taken below.
    const closing = !!(tabsHost && tabsHost.closesTab && tabsHost.closesTab(e));
    if (!closing && e.target.matches("input, textarea")) return;

    // Catching a keystroke for the shortcuts window, which is the one thing
    // that wants the key itself rather than what it does.
    //
    // Before the dialog guard below, and not after it: the window doing the
    // asking is a dialog, so a check for an open one turns every key away
    // and nothing could ever be caught.
    if (state.catchKey) {
      e.preventDefault();
      // The modifiers on their own are not a keystroke; they are what is
      // being held while one is pressed.
      if (["Shift", "Control", "Alt", "Meta"].includes(e.key)) return;
      const catcher = state.catchKey;
      state.catchKey = null;
      catcher(e.key === "Escape" ? null : chordOf(e));
      return;
    }

    // A dialog has its own keys: enter means its OK button and space means
    // whatever has focus. Writing a note behind an open dialog would be a
    // keystroke landing in two places at once.
    if (document.querySelector("dialog[open]")) return;

    // Closing the tab, which is the strip's to do. After the two above: a
    // key being caught for the shortcuts window is that window's, and a
    // tab is not closed from under a question waiting for its answer.
    if (closing) {
      e.preventDefault();
      tabsHost.closeFront(window);
      return;
    }

    // On a drum staff the letters type the kit. A groove is typed, not
    // clicked thirty-two times, and each pad shows the letter that writes it.
    // The rule is the cursor: while it is on a drum staff those letters mean
    // drums, and everywhere else they mean what they mean everywhere else.
    // Scoping it to the staff is what lets both sets of letters be the easy
    // ones to reach.
    if (!e.shiftKey && !e.altKey && !e.ctrlKey && !e.metaKey && state.selection &&
        isDrumStaff(state.selection.part) && drumPadForKey(e.key)) {
      e.preventDefault();
      void typeDrum(e.key);
      return;
    }
    // Drums gathered from the pads with Ctrl or ⌘: Enter writes them as one
    // beat, and Escape lets them go. Before the shortcuts, where Enter is a
    // rest; and taken here, so that the pad last clicked, which has the
    // focus, is not pressed again by the same key.
    if (!e.shiftKey && !e.altKey && !e.ctrlKey && !e.metaKey &&
        (state.drumBeat || []).length) {
      if (e.key === "Enter" && onDrumStaff()) {
        e.preventDefault();
        void writeGathered();
        return;
      }
      if (e.key === "Escape" && dropGathered()) {
        e.preventDefault();
        return;
      }
    }
    // And Shift with a pad's letter adds that drum to the beat just written:
    // the bass drum under the hi-hat. s and t, with shift or without, are
    // the slur, the tie and a word everywhere else; on a drum staff they
    // are drums, and the tie and the slur are still on / and ;.
    if (e.shiftKey && !e.altKey && !e.ctrlKey && !e.metaKey && state.selection &&
        isDrumStaff(state.selection.part) && e.key.length === 1 &&
        drumPadForKey(e.key.toLowerCase())) {
      e.preventDefault();
      void addDrumForKey(e.key.toLowerCase());
      return;
    }

    // A symbol that has been picked up takes the arrow keys, so that a
    // mark put roughly in place with the mouse can be settled with the
    // keys. Escape lets it go and gives the keys back.
    if (pickedSymbol && !e.ctrlKey && !e.metaKey) {
      const step = e.shiftKey ? 1 : 0.25;
      const by = {
        ArrowLeft: [-step, 0], ArrowRight: [step, 0],
        ArrowUp: [0, -step], ArrowDown: [0, step],
      }[e.key];
      if (by) {
        e.preventDefault();
        void nudgeSymbol(by[0], by[1]);
        return;
      }
      // Larger and smaller, on the keys that mean that everywhere else.
      // The handles are the obvious way and these are the exact one: a
      // tenth a press, so a mark can be brought to a size rather than
      // dragged past it and back.
      if (e.key === "+" || e.key === "=") {
        e.preventDefault();
        void scaleSymbol(1.1);
        return;
      }
      if (e.key === "-" || e.key === "_") {
        e.preventDefault();
        void scaleSymbol(1 / 1.1);
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        dropSymbol();
        return;
      }
    }

    // And on a tab staff the digits type frets, by the same rule and for
    // the same reason: a tab is written by saying which fret, and the
    // number is what the player is reading. Scoped to the staff, so the
    // digits go on meaning what they mean everywhere else.
    if (!e.shiftKey && !e.altKey && !e.ctrlKey && !e.metaKey && state.selection &&
        isTabStaff(state.selection.part) && /^[0-9]$/.test(e.key)) {
      e.preventDefault();
      void typeFret(Number(e.key));
      return;
    }

    // Letter mode: a to g are notes by name, for as long as it is on. After
    // the drum and tab staves for the same reason as the piano below. What
    // it does not take falls through to the bindings. See lettersKey.
    if (state.letters && lettersKey(e)) {
      e.preventDefault();
      return;
    }

    // Piano mode: the letters are a keyboard rather than commands, for as
    // long as it is switched on. Last of the three, so a drum staff's
    // letters and a tab staff's digits still win on their own staves —
    // those are what that staff is written with, and they are not a mode
    // anybody switched on.
    //
    // The letters only. Everything else goes on doing what it did: the
    // digits are still the note lengths, the signs are still the
    // accidentals, Space still writes what the palette is holding, and
    // every command with a modifier on it is untouched.
    if (state.piano && !e.shiftKey && !e.altKey && !e.ctrlKey && !e.metaKey) {
      if (e.key === "Escape") {
        e.preventDefault();
        setPiano(false);
        return;
      }
      if (e.key === "[" || e.key === "]") {
        e.preventDefault();
        shiftPianoOctave(e.key === "[" ? -1 : 1);
        return;
      }
      // By where the key is, not by what it prints: see PIANO_KEYS.
      if (PIANO_KEYS.has(e.code)) {
        e.preventDefault();
        // And what it prints is worth knowing, for the picture. A key
        // pressed is a key saying what is written on it.
        notePianoLabel(e.code, e.key);
        // A key held down repeats, and a repeat is not a finger. Held is
        // how a chord is asked for here, so without this the lower note of
        // every chord would be written over and over while it was waited on.
        if (!e.repeat) pianoKeyDown(e.code);
        return;
      }
    }

    const bound = bindingFor(e);
    if (!bound) return;
    // Inputs and open dialogs are already out, so there is no default worth
    // keeping: Tab would move the focus off the music and Backspace would
    // ask the browser to go back a page.
    e.preventDefault();
    // The keys that write on what is picked up are kept for Repeat, like
    // the menu entries they stand for.
    if (REPEATED_GROUPS.has(bound.group)) rememberAction(bound.label, bound.run);
    bound.run();
  });

  // The other half of a piano key: letting go of it. Only the mode's own
  // keys are in the set, so every other keyup falls straight through.
  document.addEventListener("keyup", (e) => {
    if (pianoIn.held.size) pianoKeyUp(e.code);
  });
  // And a window that loses the focus has let go of everything, whatever
  // its keys did on the way out. See lettingGo.
  window.addEventListener("blur", lettingGo);
}

// setupClipboard makes the system's own copy, cut and paste reach the music.
//
// The three are bound as Mod+c, Mod+x and Mod+v along with everything else,
// and in a browser that is the whole story. A native window is not a browser.
// A web view answers those keys itself, as the editing commands they are
// everywhere else on the system, and tells the page about them as copy, cut
// and paste events rather than as keystrokes — so bound to the keystroke
// alone the three commands did nothing at all in the window most people run
// gscore in.
//
// Both, and never twice. A keystroke the page gets to see is stopped where it
// is handled — see the end of setupKeys — so the editing command behind it
// never runs and no event follows it. Exactly one of the two arrives.
function setupClipboard() {
  // The same two questions the keystrokes ask: words in a box are the
  // browser's business, and a dialog has its own keys.
  const forTheMusic = (e) =>
    !(e.target && e.target.matches && e.target.matches("input, textarea")) &&
    !document.querySelector("dialog[open]");

  for (const [event, run] of [
    ["copy", copySelection],
    ["cut", cutSelection],
    ["paste", pasteClipboard],
  ]) {
    document.addEventListener(event, (e) => {
      if (!forTheMusic(e)) return;
      // A picture, where one was asked for: Insert ▸ Symbol ▸ From the
      // clipboard arms this when it cannot read the clipboard itself. One
      // paste only, so the keys go back to meaning music straight after.
      if (event === "paste" && state.pastingSymbol) {
        state.pastingSymbol = false;
        const picture = pictureInPaste(e);
        if (picture) {
          e.preventDefault();
          void useClipboardPicture(picture);
          return;
        }
        status("There is no picture on the clipboard");
      }
      // Nothing of ours goes on the system clipboard and nothing is read off
      // it: what is copied is music, which gscore holds itself. Stopping the
      // event is what keeps the web view from also copying the page.
      e.preventDefault();
      void run();
    });
  }
}

/* ---------- moving, copying and pasting ---------- */

// nudge moves what is selected up or down the staff.
//
// Steps, not semitones: a step up from F in G major is G, and from F sharp it
// is still G. The arrow keys are for moving a note to the right place on the
// staff, which is what a player reads.
async function nudge(steps) {
  if (!pickedNotes()) {
    status("Click a note or a rest first");
    return;
  }
  // The notehead that was clicked, where one was: clicking a note of a
  // chord and pressing Up means that note, not the chord. Without it the
  // whole chord went up a step and the one note somebody was correcting
  // came back wrong along with the two that were already right.
  //
  // Nothing on a single note, which has one notehead and moves whichever
  // way it is asked, and nothing on a dragged run, where what is picked
  // up is whole chords.
  const head = pickedHead();
  const d = await mark("nudge", { steps: String(steps), ...head },
             steps > 0 ? (steps === 7 ? "Up an octave" : "Up")
                       : (steps === -7 ? "Down an octave" : "Down"));
  // A notehead is named by where it sits, so moving it moves its name
  // with it. Left alone, a second press would be aimed at the line the
  // note has just left — which holds nothing, or worse, holds another
  // note of the same chord.
  if (d && head.head !== undefined && state.selection) {
    state.selection.head = Number(head.head) + steps;
    markSelection();
  }
}

// moveCursorBy steps the selection along the music, one element at a time,
// over barlines and on to the next measure.
// moveCursorPitch moves the cursor up or down the staff, which is where the
// next note will be written.
//
// Steps, not semitones: the cursor is a place on the staff and a step up from
// F is G whether or not either is sharpened. Seven of them is an octave,
// which is why shift with the arrow is an octave and not twelve semitones of
// something that does not land on a line.
function moveCursorPitch(steps) {
  const sel = state.selection;
  if (!sel) {
    status("Click a bar first");
    return;
  }
  // Four ledger lines either way is as far as anybody writes without
  // changing clef, and a cursor that can wander off the page is a cursor you
  // have to hunt for.
  const step = Math.max(-10, Math.min(18, (sel.step ?? 0) + steps));
  if (step === sel.step) return;
  sel.step = step;
  // Moving the cursor is not selecting a note: what it is pointing at is a
  // place to write, so nothing is picked up and a mark typed next would have
  // nothing to land on.
  sel.ref = null;
  state.multi = [];
  markSelection();
  scrollSelectionIntoView();
  status(pitchAtCursor());
}

// pitchAtCursor names the note the cursor is sitting on, so that moving it is
// something you can do without looking.
function pitchAtCursor() {
  const sel = state.selection;
  if (!sel) return "";
  const p = state.info?.parts?.[sel.part];
  const names = ["C", "D", "E", "F", "G", "A", "B"];
  // Where the bottom line is, by clef, counted in diatonic steps from middle
  // C: E4 for the treble, G2 for the bass, F3 for the alto, D3 for the
  // tenor. A staff step is one diatonic degree — half a space — so the two
  // add straight up.
  const bottom = { treble: 2, bass: -10, alto: -4, tenor: -6 }[p?.clef] ?? 2;
  const idx = bottom + (sel.step ?? 0);
  const n = ((idx % 7) + 7) % 7;
  const octave = 4 + Math.floor(idx / 7);
  return names[n] + octave;
}

// clefBottom is that same bottom line for a part, for letterNote. The table
// is pitchAtCursor's and has to stay the same: the cursor names the note
// the letters measure from.
function clefBottom(part) {
  const p = state.info?.parts?.[part];
  return { treble: 2, bass: -10, alto: -4, tenor: -6 }[p?.clef] ?? 2;
}

// chordAtCursor stacks another notehead on the note just written.
//
// A chord is built from the bottom up, a note at a time: write the lowest,
// move the cursor, add the next. That is how it is played and how it reads
// to type.
// growChord adds a note to the chord picked up: a step above its top note,
// or a step below its bottom one, and leaves that note picked up on its own
// so that the arrows walk it to the pitch that was meant.
//
// Adding to a chord from the keyboard used to mean getting the caret to the
// right pitch first — and with the chord picked up, the arrows move the
// chord, so the caret could not be got there without stepping off it and
// coming back. This needs no aiming at all: click the chord, add a note,
// and move the new note.
async function growChord(dir) {
  if (state.multi.length > 1) {
    status("Pick up one note or chord to add to");
    return;
  }
  const one = selectedElement() || elementBeforeCaret();
  if (!one || (one.el.kind !== "note" && one.el.kind !== "chord")) {
    status("Click a note or a chord first");
    return;
  }
  const { hit, el } = one;
  const steps = el.steps || [];
  if (!steps.length) return;
  const step = dir > 0 ? Math.max(...steps) + 1 : Math.min(...steps) - 1;
  if (step > 18 || step < -10) {
    status("That is as far as the staff goes");
    return;
  }
  await addPitch(hit, el, step);
  // Picked up again, with the new notehead as the one pointed at, the way
  // clicking it would: the arrows then move that note and not the chord.
  const now = drawnAt(hit.part, hit.measure, el.index, el.voice || 0);
  const bar = state.hits.find((h) => h.part === hit.part && h.measure === hit.measure);
  if (now && bar && (now.steps || []).includes(step)) {
    select(bar, now, step);
    status(`Added ${dir > 0 ? "above" : "below"} \u2014 \u2191 \u2193 move the new note, ` +
           `${modKeyName()}${dir > 0 ? "\u2191" : "\u2193"} adds another`);
  }
}

async function chordAtCursor() {
  const sel = state.selection;
  if (!sel) {
    status("Write a note first");
    return;
  }
  // On a drum staff the notehead to add is a drum, the one whose pad is
  // lit, and not whatever the line under the cursor happens to name.
  if (isDrumStaff(sel.part) && state.tool.drum !== null && state.tool.drum !== undefined) {
    await addDrumToBeat(state.tool.drum);
    return;
  }
  // The note the caret is standing just after, which steps back over a
  // barline because the caret does.
  const one = elementBeforeCaret();
  if (!one) {
    status("Write a note first");
    return;
  }
  const { hit, el } = one;
  if (el.kind === "rest") {
    status("There is no note to add to");
    return;
  }
  // Two noteheads cannot share a line, unless an accidental tells them
  // apart: an F beside an F sharp is an altered unison, and the page sets
  // the two side by side. So a step that is taken is refused here only
  // when no accidental is picked — the server says no to the same pitch
  // twice either way, but saying which note it is here, and what would
  // make it two notes, is the difference between knowing what happened
  // and being told no.
  if ((el.steps || []).includes(sel.step ?? 0) && state.tool.accidental === "none") {
    status(`There is already a ${pitchAtCursor()} in that chord — ` +
           `pick an accidental to put a second one beside it, ` +
           `or move the cursor to another line`);
    return;
  }
  await addPitch(hit, el, sel.step ?? 0);
}

function moveCursorBy(delta) {
  const sel = state.selection;
  if (!sel) {
    status("Click a bar first");
    return;
  }
  const staff = state.hits
    .filter((h) => h.part === sel.part)
    .sort((a, b) => a.measure - b.measure);
  if (!staff.length) return;

  // Everything on this staff, end to end, so moving off a bar simply lands
  // on the first note of the next.
  const line = [];
  for (const h of staff) {
    const els = h.elements || [];
    // A bar with nothing in it is somewhere to be, not something to step
    // over. The editor draws one after the last bar of the music so there
    // is a place to start the next one, and walking from note to note
    // skipped it — so the end of what was written was the end of where the
    // arrows could go, and the only way to begin the next bar was to reach
    // for the mouse. The cursor goes to the front of it, which is where
    // the writing would start.
    if (!els.length) {
      line.push({ measure: h.measure, index: -1, ref: null });
      continue;
    }
    for (const el of els) {
      // The small notes leaning on this one come first, because that is
      // where they are on the page and walking the music is walking what
      // is drawn. Reported as "when I go left, it does not select it":
      // the caret stepped from the note straight past its own ornament to
      // the note before, and a grace note could never be reached at all.
      for (const g of gracesOn(h.part, h.measure, el.index)) {
        line.push({
          measure: h.measure, index: el.index, voice: el.voice, ref: el.ref,
          grace: g.ord, step: g.step,
        });
      }
      line.push({
        measure: h.measure, index: el.index, voice: el.voice, ref: el.ref,
        step: el.steps && el.steps.length ? el.steps[0] : undefined,
      });
    }
  }
  if (!line.length) return;

  // Which place the caret is standing on. The grace number is part of the
  // answer: a small note and the note it leans on share a ref and an index,
  // so without it the caret standing on the ornament is found at the note
  // and one step back lands where it already was.
  const here = sel.grace ?? null;
  let at = line.findIndex((p) =>
    p.measure === sel.measure && p.ref === sel.ref && (p.grace ?? null) === here);
  if (at < 0) {
    at = line.findIndex((p) =>
      p.measure === sel.measure && p.index === sel.at - 1 &&
      (p.grace ?? null) === here);
  }
  at = at < 0 ? placeNear(line, sel, delta) : at + delta;
  at = Math.max(0, Math.min(line.length - 1, at));

  const p = line[at];
  state.multi = [];
  // An empty bar has nothing to anchor a selection to, so shift with an
  // arrow from there starts from the cursor rather than from a note that
  // is not there.
  state.anchor = p.ref === null
    ? null
    : { part: sel.part, measure: p.measure, index: p.index };
  state.focus = null;
  // The cursor takes the pitch of whatever it lands on, so that arrowing
  // onto a note and then pressing up writes the next one a step above it
  // rather than jumping back to the bottom line.
  state.selection = {
    part: sel.part, measure: p.measure, at: p.index + 1,
    step: p.step ?? sel.step ?? 0, ref: p.ref,
    ...(p.grace === undefined ? {} : { grace: p.grace }),
    // Moving along the music is going somewhere to write, so what is written
    // goes in at the cursor. Replacing is for what you pointed at.
    replace: false,
  };
  markSelection();
  scrollSelectionIntoView();
  if (p.grace !== undefined) {
    status(`Bar ${barNumberOf(p.measure)}, grace note ${p.grace + 1} ` +
           `on note ${p.index + 1}`);
    return;
  }
  status(p.ref === null
    ? `Bar ${barNumberOf(p.measure)} — nothing written here yet`
    : `Bar ${barNumberOf(p.measure)}, note ${p.index + 1}`);
}

// placeNear is where an arrow goes from a selection that is not standing on
// a note: a whole bar picked up, or a place in a bar before its first note.
//
// It used to go to the far end of the score — the last place for left, the
// first for right — because not finding where the caret stood was taken to
// mean it was nowhere. A bar picked up and then left pressed, to put the
// caret between two notes, sent it to the last bar of the piece. From a bar
// the caret leaves by the side the arrow points: left to just before the
// bar, after the last note of the bar in front of it, and right to the end
// of the bars picked up. From a place in a bar, the note on that side.
function placeNear(line, sel, delta) {
  const first = sel.measure;
  const last = sel.bar ? (sel.barTo ?? sel.measure) : sel.measure;
  // The caret stands after element at-1; a bar picked up stands before
  // the first of its notes going left and after the last going right.
  const before = (p) => p.measure < first ||
    (!sel.bar && p.measure === first && p.index < (sel.at ?? 0) - 1);
  const upTo = (p) => p.measure < last ||
    (p.measure === last && (sel.bar || p.index <= (sel.at ?? 0) - 1));
  if (delta < 0 || sel.bar) {
    const want = delta < 0 ? before : upTo;
    for (let i = line.length - 1; i >= 0; i--) {
      if (want(line[i])) return i;
    }
    return 0;
  }
  for (let i = 0; i < line.length; i++) {
    if (!upTo(line[i])) return i;
  }
  return line.length - 1;
}

// scrollSelectionIntoView keeps the cursor on screen as it walks the music.
/* ---------- going to a measure ---------- */

// jumpToMeasure asks which bar and takes the page there.
//
// A long piece is a long way to scroll. Hunting for bar 184 by dragging is
// the kind of thing a computer should be doing, and it is the first thing
// anybody wants after being told "from bar 184" across a rehearsal room.
/* ---------- movements ---------- */

// Bars are numbered from one in every movement, so a bar number means
// nothing without saying which movement it is in.
//
// Going to bar four of the Presto is what somebody standing in the Presto
// means by "go to bar four" — it is the number printed over the bar they
// are looking at. Counted from the first bar of the whole sonata it took
// them to the Adagio, two movements back.

// movementAt is the movement a bar belongs to, or null in a score that has
// only one — which is every ordinary score, and where none of this applies.
function movementAt(measure) {
  const all = state.info?.movements || [];
  if (all.length < 2) return null;
  for (const m of all) {
    if (measure >= m.first && measure <= m.last) return m;
  }
  return all[all.length - 1];
}

// movementHere is the movement the cursor is standing in.
function movementHere() {
  return movementAt(state.selection?.measure ?? 0);
}

// barNumberOf is the number printed over a bar: its place in its own
// movement.
function barNumberOf(measure) {
  const m = movementAt(measure);
  return measure - (m ? m.first : 0) + 1;
}

// barIndexOf turns a number somebody typed back into a bar of the score,
// within the movement they are standing in.
function barIndexOf(n, movement) {
  return (movement ? movement.first : 0) + n - 1;
}

async function jumpToMeasure() {
  const total = measureCount();
  if (!total) {
    status("There is nothing to go to yet");
    return;
  }
  // Within the movement the cursor is in, because that is what the numbers
  // over the bars say.
  const where = movementHere();
  const last = where ? where.last - where.first + 1 : total;
  const named = where && where.title ? ` of ${where.title}` : "";

  const answer = await ask({
    title: "Go to bar",
    label: `Bar number (1 to ${last})${named}`,
    value: String(barNumberOf(state.selection?.measure ?? 0)),
    note: where
      ? `${where.title || "This movement"} is numbered from its own first ` +
        `full bar, as it is on the page.`
      : "The score is numbered from the first full bar.",
  });
  if (answer === null) return;

  const n = Math.round(Number(String(answer).trim()));
  if (!Number.isFinite(n) || n < 1) {
    status("That is not a bar number");
    return;
  }
  if (n > last) {
    status(`There ${last === 1 ? "is" : "are"} only ${last} bar` +
           `${last === 1 ? "" : "s"}${named}`);
    return;
  }
  await goToMeasure(barIndexOf(n, where));
}

// measureCount is how many bars the part being written in has.
// measureCount is how many bars the piece has.
//
// The blank bar past the end does not count. It is drawn so there is
// somewhere to click to carry on writing, and it is not a bar until
// something is written in it — counted as one, the editor believes in a bar
// that is not there, writes into it, and the bar comes into being on that
// one staff while every other staff is left a bar short of it.
function measureCount() {
  let most = 0;
  for (const h of state.hits) {
    if (h.ahead) continue;
    if (h.measure + 1 > most) most = h.measure + 1;
  }
  return most;
}

// blankBarPastTheEnd says a bar is the blank one drawn after the music.
//
// The engraver says so of the region it drew, which is the thing to ask:
// the bar has a number, a clickable region and a cursor that lands in it
// like any other, and the only thing that distinguishes it is that it is
// not there. Whatever is to be written *on* a bar rather than in it — a
// rehearsal letter over the bar line — has nothing to be written on.
//
// With no drawing to go by, nothing is past the end: it is better to ask
// the server and be told no than to refuse a bar that is really there.
function blankBarPastTheEnd(measure) {
  const hits = state.hits || [];
  const here = hits.find((h) => h.measure === measure);
  if (here) return !!here.ahead;
  return hits.length > 0 && measure >= measureCount();
}

// goToMeasure moves the page to a bar, selects it and says where it landed.
//
// It takes a bar of the score, not a number somebody typed: everything else
// the editor holds — the clickable regions, the performance, the cursor —
// counts bars from the beginning of the file, and only what is written on
// the page and typed into the box is counted from the movement.
async function goToMeasure(index, part) {
  const box = measureBox(index);
  if (!box) {
    status(`Bar ${barNumberOf(index)} is not on the page`);
    return;
  }
  selectMeasure(part ?? state.selection?.part ?? 0, index);
  await glideTo(box);
  // The view has moved a long way, so the pieces under it are different
  // ones.
  await ensureTiles();
  flashMeasure(box);
  const where = movementAt(index);
  status(`Bar ${barNumberOf(index)}` +
         (where && where.title ? ` — ${where.title}` : ""));
}

// glideTo scrolls the view to a box, over time rather than in one jump.
//
// A page that simply appears somewhere else leaves you looking for the bar
// you asked for: nothing on the screen connects where you were to where you
// are. Moving there, even quickly, carries the eye along with it.
//
// The scroll is driven here rather than handed to the browser's own smooth
// behaviour because that is a single speed for any distance — a crawl across
// a long score, a lurch across a short one. This takes longer for a longer
// journey, but not proportionally, and never longer than about half a
// second.
function glideTo(box) {
  const wrap = $("#canvas-wrap");
  if (!wrap) return Promise.resolve();

  const z = state.zoom;
  const off = tuneOffsetY();
  // A third in from the left, so there is music either side of the bar: the
  // bar before it is as much a part of "where am I" as the bar itself.
  const wantX = Math.max(0, box.x0 * z - wrap.clientWidth * 0.33);
  const wantY = Math.max(0, (box.top * z + off) - wrap.clientHeight * 0.3);
  const maxX = Math.max(0, wrap.scrollWidth - wrap.clientWidth);
  const maxY = Math.max(0, wrap.scrollHeight - wrap.clientHeight);
  const toX = Math.min(wantX, maxX);
  const toY = Math.min(wantY, maxY);

  const fromX = wrap.scrollLeft;
  const fromY = wrap.scrollTop;
  const far = Math.hypot(toX - fromX, toY - fromY);
  if (far < 2) return Promise.resolve();

  // Somebody who has asked for less movement gets none of this.
  const still = window.matchMedia &&
                window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  if (still) {
    wrap.scrollLeft = toX;
    wrap.scrollTop = toY;
    return Promise.resolve();
  }

  // Long enough to follow, short enough not to be waited on.
  const ms = Math.min(520, 220 + far * 0.12);
  const started = performance.now();
  return new Promise((done) => {
    const step = (now) => {
      const t = Math.min(1, (now - started) / ms);
      // Ease in and out: it sets off and arrives gently, which is what makes
      // it read as the page moving rather than as the page being replaced.
      const e = t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2;
      wrap.scrollLeft = fromX + (toX - fromX) * e;
      wrap.scrollTop = fromY + (toY - fromY) * e;
      if (t < 1) {
        requestAnimationFrame(step);
        return;
      }
      done();
    };
    requestAnimationFrame(step);
  });
}

// flashMeasure lights the bar that was arrived at, and lets it fade.
//
// The selection marks it too, but a selection is a quiet thing that stays;
// this says "here" once, at the moment the movement stops, and takes itself
// away. The fading is the stylesheet's — it ends with the animation, so
// there is nothing to clean up if the view moves again first.
function flashMeasure(box) {
  const svg = currentSVG();
  if (!svg) return;
  svg.querySelectorAll("rect.goto-flash").forEach((r) => r.remove());

  const z = state.zoom;
  const r = document.createElementNS("http://www.w3.org/2000/svg", "rect");
  r.setAttribute("class", "goto-flash");
  r.setAttribute("x", String((box.x0 - 0.5) * z));
  r.setAttribute("y", String((box.top - 1.5) * z));
  r.setAttribute("width", String((box.x1 - box.x0 + 1) * z));
  r.setAttribute("height", String((box.bottom - box.top + 3) * z));
  r.setAttribute("rx", String(z * 0.4));
  svg.appendChild(r);
  r.addEventListener("animationend", () => r.remove());
}

// cursorMargin is how near the edge of the window the caret may come before
// the page moves, in staff spaces. A note's width is about one and a half of
// them, so this is a bar or so of warning: writing against the edge of the
// glass, with the next note off it, is what this is here to prevent.
const cursorMargin = 6;

function scrollSelectionIntoView() {
  const svg = currentSVG();
  const wrap = $("#canvas-wrap");
  if (!svg || !wrap) return;
  // The caret first, and the notehead only if there is none.
  //
  // What was picked up and where the next note goes are two different
  // places, and typing moves the second one. Following the first meant the
  // page stood still while the caret walked off the right of it: the note
  // being written was the one note that could not be seen, which is exactly
  // backwards. With nothing picked up there was no scrolling at all, and
  // writing a bar of notes picks nothing up.
  const target = svg.querySelector(".write-block") ||
    (state.selection?.ref
      ? svg.querySelector(`[data-ref="${state.selection.ref}"]`)
      : null);
  if (!target || !target.getBoundingClientRect) return;

  const box = target.getBoundingClientRect();
  const view = wrap.getBoundingClientRect();
  const margin = cursorMargin * state.zoom;

  // Across: the page moves only when the caret comes near an edge, and then
  // it moves far enough to leave most of a screen of room in the direction
  // the writing is going. Moving by just enough to bring the caret back
  // inside would leave it against that edge, and then every note after it
  // would move the page again.
  const x = box.left - view.left + wrap.scrollLeft;
  const furthest = Math.max(0, wrap.scrollWidth - wrap.clientWidth);
  let left = wrap.scrollLeft;
  if (box.right > view.right - margin) {
    left = x - wrap.clientWidth * cursorLead;
  } else if (box.left < view.left + margin) {
    // Going back the other way, the room goes behind it instead.
    left = x - wrap.clientWidth * (1 - cursorLead);
  }
  left = Math.min(furthest, Math.max(0, left));

  // Down the page the music does not move continuously — it steps from one
  // system to the next — so this moves only when the caret has left the one
  // in view.
  const top = box.top - view.top + wrap.scrollTop;
  const bottom = box.bottom - view.top + wrap.scrollTop;
  let up = wrap.scrollTop;
  if (top < wrap.scrollTop || bottom > wrap.scrollTop + wrap.clientHeight) {
    up = Math.max(0, top - wrap.clientHeight * 0.3);
  }

  if (left === wrap.scrollLeft && up === wrap.scrollTop) return;
  if (wrap.scrollTo) wrap.scrollTo({ left, top: up, behavior: "smooth" });
}

async function copySelection() {
  const picked = selectionTargets();
  const sel = picked || measureTargets();
  const whole = wholeBars(picked);
  if (!sel && !whole.some(isRepeatBar)) {
    status("Select something to copy");
    return;
  }
  const p = new URLSearchParams();
  if (sel) p.set("sel", sel);
  if (whole.length) p.set("bars", whole.map((b) => `${b.part}:${b.measure}`).join(","));
  const res = await fetch("/api/copy?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not copy: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  status(copiedWhat(d, "Copied"));
}

// copiedWhat says what a copy or a paste moved: the notes, and the repeat
// signs, which are bars and not notes.
function copiedWhat(d, verb) {
  const n = verb === "Pasted" ? d.pasted : d.copied;
  const parts = [];
  if (n || !d.repeats) parts.push(`${n} ${n === 1 ? "note" : "notes"}`);
  if (d.repeats) parts.push(`${d.repeats} repeat ${d.repeats === 1 ? "sign" : "signs"}`);
  return `${verb} ${parts.join(" and ")}`;
}

// wholeBars is the bars a copy takes whole: the bars picked up, or the bar
// the cursor stands in with nothing picked up. They go to the copy by
// name as well as by their notes, because a bar drawn as a repeat sign has
// no notes on the page to name it by. See clipboard.whole. picked is the
// notes picked up, which with no bar picked up are the copy on their own.
function wholeBars(picked) {
  const sel = state.selection;
  if (!sel || state.multi.length) return [];
  if (sel.bar) return selectedBars(sel);
  if (picked || (sel.ref !== null && sel.ref !== undefined)) return [];
  return [{ part: sel.part, measure: sel.measure }];
}

// isRepeatBar says the bar is drawn as a repeat sign.
function isRepeatBar(b) {
  const hit = state.hits.find((h) => h.part === b.part && h.measure === b.measure);
  return !!hit?.repeat;
}

// measureTargets is the bar the cursor stands in, for a copy that was asked
// for with nothing picked up.
//
// Being in a bar is being somewhere, and "copy" said about a place with no
// note picked up has one sensible meaning: this bar. It used to answer
// "Select something to copy" to somebody who could see perfectly well where
// they were — and the way to pick a whole bar up, the band over it, is not
// something anybody finds without being told.
//
// Only copy falls back to this. Cut does not: emptying a bar on a keystroke
// meant for one note is not a mistake anybody would forgive, and Backspace
// at a cursor already means the note before it, not the bar around it.
function measureTargets() {
  const sel = state.selection;
  if (!sel || state.multi.length) return null;
  if (sel.ref !== null && sel.ref !== undefined) return null;
  const hit = state.hits.find(
    (h) => h.part === sel.part && h.measure === sel.measure);
  const els = hit?.elements || [];
  if (!els.length) return null;
  return els.map((el) => selOf(sel.part, sel.measure, el.index, el.voice)).join(",");
}

async function cutSelection() {
  const sel = selectionTargets();
  if (!sel) {
    status("Select something to cut");
    return;
  }
  const res = await fetch("/api/copy?sel=" + encodeURIComponent(sel), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not cut: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  await deleteSelected();
  status(`Cut ${d.copied} ${d.copied === 1 ? "note" : "notes"}`);
}

async function pasteClipboard() {
  const sel = state.selection;
  if (!sel) {
    status("Click where it should go");
    return;
  }
  const p = new URLSearchParams({
    part: String(sel.part), measure: String(sel.measure), at: String(sel.at),
  });
  // Over a bar, the copy takes the bar's place rather than being pushed into
  // the front of it: pasting four bars of a part into another should give
  // four bars of it, not eight bars of everything shoved along.
  if (sel.bar) p.set("at", "0");
  withVoice(p);
  const res = await fetch("/api/paste?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not paste: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  if (d.measure !== undefined) {
    sel.measure = d.measure;
    sel.at = d.at;
  }
  sel.ref = null;
  state.multi = [];
  await refreshScore();
  markSelection();
  // Where it came from, where that was another program, and what of it
  // could not be read.
  let msg = copiedWhat(d, "Pasted");
  if (d.from) msg += ` from ${d.from}`;
  // Copied from an instrument that reads differently — a B flat trumpet's
  // bars given to a flute — and written out again so that it sounds the
  // same. Said, because the notes on the page are not the ones copied.
  if (d.transposed) msg += ", transposed for this instrument so it sounds the same";
  if (d.skipped?.length) {
    msg += `; ${d.skipped.length} ${d.skipped.length === 1 ? "thing" : "things"} could not be read`;
  }
  status(msg);
}

// selectionTargets spells what is selected the way the server wants it, or
// returns null when nothing is.
function selectionTargets() {
  if (state.multi.length) {
    return orderedSelection().map((m) => selOf(m.part, m.measure, m.index, m.voice)).join(",");
  }
  const sel = state.selection;
  if (!sel) return null;
  if (sel.bar) {
    // Whole bars: everything in each, in the order it is played, bar after
    // bar — so what is copied carries its barlines with it and comes back
    // out as bars. See clipboard.breaks.
    const out = [];
    for (const b of selectedBars(sel)) {
      const hit = state.hits.find((h) => h.part === b.part && h.measure === b.measure);
      for (const el of hit?.elements || []) {
        out.push(selOf(b.part, b.measure, el.index, el.voice));
      }
    }
    if (!out.length) return null;
    return out.join(",");
  }
  // Where the note is drawn, rather than where the caret is: after a bar
  // fills they are different bars. See selectedElement.
  const one = selectedElement();
  if (!one) return null;
  return selOf(one.hit.part, one.hit.measure, one.el.index, one.el.voice);
}
