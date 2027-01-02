/*
 * app-score.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The score on the screen: fetching it, drawing a long one a screenful at a time, and the names and buttons at the ends of the staves.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- score ---------- */

// viewParams says which picture is being asked about: which tune, how big a
// staff space is, strip or pages, how wide a system may be.
//
// Shared, because two routes answer questions about the same picture — what
// it looks like and how big it is — and a size that belongs to a different
// picture sends the editor to the wrong place in the music.
function viewParams(opts = {}) {
  const p = new URLSearchParams({ space: String(opts.space ?? state.zoom) });
  if (opts.tune !== undefined) p.set("tune", String(opts.tune));
  // Always say which, rather than naming the strip and letting silence mean
  // the other one. The server starts in the strip, so an unnamed mode meant
  // the strip too — and choosing Paginated, which said nothing, drew the
  // strip again. The menu ticked over and the page did not move.
  const mode = opts.mode ?? state.mode;
  p.set("mode", mode === "strip" ? "strip" : "page");
  if (opts.width) p.set("width", String(opts.width));
  // How much room there is on the screen, in pixels. The server turns
  // that into a system width, because the margins it has to take off are
  // an engraving setting and it is the one that knows them.
  const fit = playerWidth();
  if (fit) p.set("fit", String(fit));
  // A player shows the music, not the name of the piece: the page around
  // it has said that already, in its own type, and the title block
  // engraved inside the frame takes the top of it. What a reader saw
  // first was a title they had just read, with the music below the fold.
  // The title goes to the embedding page instead — see announceToParent.
  if (state.player) p.set("title", "0");
  return p;
}

// playerWidth is how wide a system may be when the score is embedded, in
// staff spaces.
//
// A frame in a page is a few hundred pixels wide and the music has to
// fit it: drawn as one unbroken strip, a tune of forty bars is forty
// bars wide and the reader sees the first two with a scrollbar under
// them. Wrapped to the frame, the whole tune is on the screen.
//
// Zero when gscore is not embedded, which leaves the layout as it was:
// the editor scrolls, and its strip is the point of it.
function playerWidth() {
  if (!state.player || state.mode === "strip") return 0;
  const room = $("#canvas-wrap");
  const px = (room ? room.clientWidth : window.innerWidth) - 16;
  return Math.max(160, Math.round(px));
}

function scoreURL(opts = {}) {
  const p = viewParams(opts);
  // A stretch of the score rather than all of it, and whether to send the
  // shapes alone to go inside a drawing the page already has. See tilePlan.
  const w = opts.window;
  if (w) {
    p.set("x0", w.x0.toFixed(2));
    p.set("y0", w.y0.toFixed(2));
    p.set("x1", w.x1.toFixed(2));
    p.set("y1", w.y1.toFixed(2));
  }
  if (opts.fragment) p.set("frag", "1");
  p.set("_", String(Date.now()));
  return "/score.svg?" + p.toString();
}

/* ---------- drawing a long score a screenful at a time ---------- */

// A browser is given the shapes it can see, and a screenful either way, and
// not the rest.
//
// A big orchestral score is not a big picture, it is a great many small
// ones: Beethoven's ninth is fifty-three staves of two and a half thousand
// bars and comes to nine hundred thousand shapes. Handed all of them, the
// browser spends seconds laying them out, keeps hundreds of megabytes, and
// then walks the lot on every repaint to work out what is on screen — so
// scrolling stutters and playing stops dead while it catches up. It is the
// same problem a list widget has with a million rows, and the same answer:
// put the rows you can see in the page and fetch the others as they come
// into view.
//
// A score that fits is drawn whole and nothing below does anything, which
// is every ordinary one.

// drawPad is how far beyond the view to draw, as a fraction of the view: a
// screenful past each edge, so that ordinary scrolling never reaches the end
// of what is drawn before the next stretch has arrived.
const drawPad = 1.0;

// drawSlack is how much of that margin may be used up before the next
// stretch is fetched. A quarter of a screen in hand is enough to cover the
// fetch, and redrawing at a quarter rather than at the edge means a scroll
// of one screenful costs one fetch rather than several.
const drawSlack = 0.25;

// windowArea is how much music goes in the page at once, in square staff
// spaces.
//
// In the score's own units rather than in screenfuls, because what a browser
// minds is how many shapes it is holding, and that is a property of the
// music and not of how far it is zoomed in. Measured in screenfuls the same
// score wanted cutting up differently at every zoom, and the seam moved
// about with it.
//
// Beethoven's ninth comes to about thirty-five square spaces per shape, so
// this is some fifteen thousand of them — comfortable for a browser, and
// about a twentieth of one per cent of that score. A flute study is a third
// of it and is handed over whole.
const windowArea = 550000;

// viewBox is the stretch of the score on screen, in staff spaces.
function viewBox() {
  const wrap = $("#canvas-wrap");
  if (!wrap) return null;
  const z = state.zoom || 8;
  let x0 = 0, y0 = 0;
  const svg = currentSVG();
  if (svg) {
    // Measured against the drawing rather than from the scroll offsets,
    // because the paper is inset from the edge of the panel and the drawing
    // is where the coordinates in it are measured from.
    const wr = wrap.getBoundingClientRect();
    const sr = svg.getBoundingClientRect();
    x0 = (wr.left - sr.left) / z;
    y0 = (wr.top - sr.top) / z;
  }
  return {
    x0, y0,
    x1: x0 + wrap.clientWidth / z,
    y1: y0 + wrap.clientHeight / z,
  };
}

// The drawing is one <svg> the size of the whole score, filled with pieces.
//
// A piece is a stretch of the long side — a few bars of the strip, a page or
// two of the paginated view — drawn as a <g> and put inside the drawing that
// is already there. Moving along adds the piece ahead and drops the one left
// behind, so a scroll costs one piece rather than everything in view, and
// the cursor, the selection and the lit noteheads are not swept away and
// rebuilt every time the view moves.
//
// Rebuilding the lot was the first way this worked and it showed: every few
// seconds of scrolling the whole of what was on screen was thrown away and
// parsed again.

// tilePad is how far beyond the view to keep drawn, in screenfuls. One
// either way means an ordinary scroll never reaches an edge that is not
// already there.
const tilePad = 1;

// tileKeep is how far beyond that to keep a piece before dropping it.
// Scrolling back a little should not have to fetch what was just there.
const tileKeep = 3;

// tilePlan says how the score is cut up, or null to draw the whole of it in
// one piece — which is every ordinary score.
//
// Along the long side, because that is the one being windowed: the editing
// strip is cut across its length and a paginated score down its length. The
// short side is taken whole, so moving along it never fetches anything.
function tilePlan(size) {
  const vis = viewBox();
  if (!vis || !size || !(size.width > 0) || !(size.height > 0)) return null;
  const viewW = vis.x1 - vis.x0;
  const viewH = vis.y1 - vis.y0;
  if (!(viewW > 0) || !(viewH > 0)) return null;
  if (size.width * size.height <= windowArea) return null;

  // Which side to cut, and how much of the other side one piece may hold
  // before it is too much to hand a browser at once.
  const downTheLength = size.height > size.width;
  const across = downTheLength ? size.width : size.height;
  const view = downTheLength ? viewH : viewW;

  // A piece is a screenful of the long side, or less where the short side
  // is so deep that a screenful of both would be too much at once.
  let span = view;
  if (across > 0 && span * across > windowArea) span = windowArea / across;
  if (!(span > 0)) return null;

  return { downTheLength, span, across, view };
}

// tileBox is the stretch of score one piece covers.
function tileBox(plan, size, i) {
  const a = i * plan.span;
  const b = a + plan.span;
  if (plan.downTheLength) {
    return { x0: 0, y0: a, x1: size.width, y1: Math.min(size.height, b) };
  }
  return { x0: a, y0: 0, x1: Math.min(size.width, b), y1: size.height };
}

// tileRange is the pieces covering the view with a margin round it, in
// screenfuls.
function tileRange(plan, size, margin) {
  const vis = viewBox();
  if (!vis) return null;
  const from = plan.downTheLength ? vis.y0 : vis.x0;
  const to = plan.downTheLength ? vis.y1 : vis.x1;
  const pad = plan.view * margin;
  const end = plan.downTheLength ? size.height : size.width;
  const lo = Math.max(0, Math.floor((from - pad) / plan.span));
  const hi = Math.min(Math.ceil(end / plan.span) - 1,
                      Math.floor((to + pad) / plan.span));
  return { lo, hi };
}

// loadSize asks how big the engraved score is, in staff spaces, for the view
// being shown. It is what decides whether the score needs any of this.
async function loadSize() {
  try {
    const res = await fetch("/api/layout?" + viewParams().toString());
    if (!res.ok) return null;
    const d = await res.json();
    if (!(d.width > 0) || !(d.height > 0)) return null;
    return d;
  } catch (_) {
    // Served without the route behind it. The whole score is drawn, as
    // before.
    return null;
  }
}

// The pieces on the page, and the ones already asked for.
//
// tileText holds what has come back but may not be on the page yet: the
// piece ahead is asked for before it is wanted, so that arriving at it costs
// only the drawing of it.
let tileEls = new Map();
let tileText = new Map();
// Pieces already turned into shapes and waiting to be put on the page.
//
// Turning a piece of a long score into shapes is the expensive half of
// drawing it: a screenful of Beethoven's ninth is some hundred and eighty
// thousand characters of markup and a few thousand shapes, and the browser
// does that work on the one thread that also moves the music. Done at the moment the piece is
// wanted, it lands in the middle of playing and the scrolling stops dead
// for as long as it takes.
//
// So it is done early, while nothing else is happening, and what is left
// for the moment the piece is wanted is putting it on the page.
let tileReady = new Map();
let tileHome = null;

// tileGen counts the drawings. A piece asked for under one drawing and
// answered after the next has replaced it belongs to neither.
//
// The pieces are numbered along the score, and what number a stretch of
// music has depends on how the score was cut — which a new zoom, a new view
// or an edit changes. A pass over the pieces still under way when the
// drawing was replaced went on putting pieces cut the old way into the new
// drawing, under numbers that meant other stretches now. The piece that
// should have had that number was then taken to be there already and never
// asked for: a run of bars with the staff lines across them and nothing
// on them, until the score was opened again.
let tileGen = 0;

// forgetTiles throws the drawing away, which is what a new score, a new
// zoom or a new view needs.
function forgetTiles() {
  tileGen++;
  tileEls = new Map();
  tileText = new Map();
  tileReady = new Map();
  tileHome = null;
  drawnAgain();
}

// fetchTile asks for one piece, once. The answer is kept, so asking for it
// again while it is in the air waits for the same one.
//
// Null where the piece could not be had, which is not the same as a piece
// with nothing in it, and is not kept: the next time the piece is wanted it
// is asked for again. A failure that was kept was a hole in the music for
// as long as the score was open.
function fetchTile(plan, size, i) {
  const got = tileText.get(i);
  if (got) return got;
  const box = tileBox(plan, size, i);
  const texts = tileText;
  const p = fetch(scoreURL({ window: box, fragment: true }))
    .then((res) => (res.ok ? res.text() : null))
    .catch(() => null)
    .then((text) => {
      if (text === null && texts.get(i) === p) texts.delete(i);
      return text;
    });
  texts.set(i, p);
  return p;
}

// tileRetry is the wait before asking again for a piece that did not come,
// in milliseconds. It doubles each time one fails, up to tileRetryMost,
// and starts again from the beginning once a piece arrives.
const tileRetryFirst = 250;
const tileRetryMost = 4000;
let tileRetry = tileRetryFirst;
let tileRetryTimer = 0;

// retryTiles asks for the view's pieces again after a while, for a piece
// that failed while the view stood still: nothing else would ask, since
// what asks is the view moving.
function retryTiles() {
  if (tileRetryTimer) return;
  const wait = tileRetry;
  tileRetry = Math.min(tileRetryMost, tileRetry * 2);
  tileRetryTimer = setTimeout(() => {
    tileRetryTimer = 0;
    void ensureTiles();
  }, wait);
}

// buildTile turns one piece of markup into shapes, off the page.
//
// Off the page on purpose: a subtree built on its own costs nothing to make
// beyond the making, where the same markup parsed into the drawing makes
// the browser lay the whole thing out again as it goes.
function buildTile(text, i) {
  const g = document.createElementNS("http://www.w3.org/2000/svg", "g");
  g.setAttribute("data-tile", String(i));
  g.innerHTML = text;
  return g;
}

// prepareTile turns a piece into shapes before anybody needs it.
async function prepareTile(plan, size, i) {
  // Asked for in a gap between frames, which may come after the score was
  // cut again: a piece of the old cut is no piece of this one.
  if (plan !== state.tiles) return;
  if (tileReady.has(i) || tileEls.has(i)) return;
  const gen = tileGen;
  const text = await fetchTile(plan, size, i);
  if (text === null) return;
  // Asked for in earnest while we waited, or thrown away.
  if (gen !== tileGen) return;
  if (tileReady.has(i) || tileEls.has(i) || !tileHome) return;
  tileReady.set(i, buildTile(text, i));
}

// showTile puts one piece on the page.
async function showTile(plan, size, i) {
  if (tileEls.has(i)) return;

  // Already turned into shapes while nothing was happening, which is the
  // whole point: what is left to do now is one append.
  const ready = tileReady.get(i);
  if (ready) {
    tileReady.delete(i);
    tileEls.set(i, ready);
    tileHome.appendChild(ready);
    drawnAgain();
    return;
  }

  // Claimed before it is awaited, so two passes over the same piece do not
  // both draw it.
  const gen = tileGen;
  tileEls.set(i, null);
  const text = await fetchTile(plan, size, i);
  if (gen !== tileGen) return;                    // another drawing now
  if (!tileHome || !tileHome.isConnected) return; // the drawing has gone
  if (tileEls.get(i) !== null) return;            // forgotten while we waited
  if (text === null) {
    // Not come. The claim is let go, so that the piece is wanted again
    // rather than taken to be there.
    tileEls.delete(i);
    retryTiles();
    return;
  }
  tileRetry = tileRetryFirst;
  const g = buildTile(text, i);
  tileHome.appendChild(g);
  tileEls.set(i, g);
  drawnAgain();
}

/*
 * When the drawing last changed under whatever is reading it.
 *
 * A long score is not one picture: it is drawn a piece at a time into one
 * SVG, and the pieces come and go as the view moves. Anything that files
 * the shapes away — the index that finds a notehead by its number, so that
 * the note being played can be lit — has to know that the shapes it filed
 * are not the shapes on the page any more.
 *
 * It was watching the SVG element instead, which never changes: the pieces
 * are added inside it. So on a score long enough to be tiled, the index was
 * built once and never again, and every note drawn after that moment lit
 * nothing. On Beethoven's ninth that is everything past the first screenful.
 */
let drawGen = 0;

function drawnAgain() {
  drawGen++;
}

// ensureTiles draws what the view needs, drops what it has left well behind,
// and asks for what it is about to want.
async function ensureTiles() {
  const plan = state.tiles;
  const size = state.size;
  if (!plan || !size || !tileHome) return;

  const want = tileRange(plan, size, tilePad);
  if (!want) return;

  // Away from the middle outwards, so that what is under the eye arrives
  // first when several are missing at once.
  const mid = Math.round((want.lo + want.hi) / 2);
  const order = [];
  for (let i = want.lo; i <= want.hi; i++) order.push(i);
  order.sort((a, b) => Math.abs(a - mid) - Math.abs(b - mid));
  const gen = tileGen;
  for (const i of order) {
    // Redrawn while this pass waited: the numbers it is working through
    // are the old drawing's. The new one has a pass of its own.
    if (gen !== tileGen) return;
    await showTile(plan, size, i);
  }
  if (gen !== tileGen) return;

  // What is far enough behind to be worth the room it takes.
  const keep = tileRange(plan, size, tileKeep);
  for (const [i, g] of [...tileEls]) {
    if (keep && i >= keep.lo && i <= keep.hi) continue;
    if (g) g.remove();
    tileEls.delete(i);
    tileText.delete(i);
    drawnAgain();
  }

  // Pieces turned into shapes and then left far behind are shapes nobody
  // is going to look at.
  for (const i of [...tileReady.keys()]) {
    if (keep && i >= keep.lo && i <= keep.hi) continue;
    tileReady.delete(i);
  }

  // And the next one along each way, turned into shapes but not put on the
  // page, so that reaching it is one append and not a megabyte of parsing
  // in the middle of the music.
  //
  // When there is a moment, not now: this is called from the scrolling, and
  // doing it here would be the very stall it is there to prevent.
  for (const i of [want.lo - 1, want.hi + 1]) {
    if (i < 0 || tileReady.has(i) || tileEls.has(i)) continue;
    const end = plan.downTheLength ? size.height : size.width;
    if (i * plan.span >= end) continue;
    whenIdle(() => void prepareTile(plan, size, i));
  }
}

// whenIdle runs something in a gap between frames.
//
// A fallback for where there are no idle callbacks: a timeout is not the
// same promise — it will run whether there is a gap or not — but it does at
// least leave the frame it was asked in, which is most of the benefit.
function whenIdle(fn) {
  if (typeof requestIdleCallback === "function") {
    requestIdleCallback(fn, { timeout: 2000 });
    return;
  }
  setTimeout(fn, 0);
}

/* ---------- the end of a staff ---------- */

// A score opens at its beginning, the way a document does. Somebody who
// opened it to carry on writing wants the end of a staff, and on a score of
// fifty-three staves the end of *which* staff is a real question — so there
// is one of these per staff, down the left of the music, and it says which.
//
// Stuck to the edge of the panel rather than drawn into the margin of the
// score, so that they are still reachable after the view has moved along.

// sprintRows is one entry per staff on the page: where it is, and what it
// is called.
function sprintRows() {
  const seen = new Map();
  for (const h of state.hits || []) {
    if (seen.has(h.part)) continue;
    seen.set(h.part, {
      part: h.part,
      top: h.staffTop,
      height: staffHeightOf(h),
      name: staffTitle(state.info, h.part),
    });
  }
  return [...seen.values()].sort((a, b) => a.top - b.top);
}

// staffEntry is the bar a staff first has a note in.
//
// Not the first bar it has: an orchestral staff begins with rests, and on
// the Rossini the piccolo holds twenty-eight of them before it plays. The
// bar somebody wants to be taken to is the one the instrument comes in at.
//
// Null for a staff that never plays — a part somebody has added and not
// written yet, and a staff of nothing but rests through a whole movement.
function staffEntry(part, top) {
  let best = null;
  for (const h of state.hits || []) {
    if (h.part !== part) continue;
    if (top != null && Math.abs(h.staffTop - top) > 0.01) continue;
    if (best && h.measure >= best.measure) continue;
    // A note or a chord. A rest is the staff counting, not playing, and a
    // symbol is something written over the music rather than in it.
    const plays = (h.elements || []).some(
      (el) => el.kind === "note" || el.kind === "chord");
    if (plays) best = h;
  }
  return best;
}

// What is on the page now, so that scrolling only moves the buttons rather
// than building them again.
let sprintKey = "";

function drawSprints() {
  const box = $("#staff-sprints");
  if (!box) return;
  const wrap = $("#canvas-wrap");
  const svg = currentSVG();
  // Only where there is somewhere to sprint to. A score that already fits
  // across the panel has its end on screen, and a row of buttons pointing
  // at it would be furniture.
  const far = wrap && (state.size?.width || 0) * state.zoom > wrap.clientWidth * 1.5;
  // And only at the beginning of the staff.
  //
  // They are a way of leaving the start: once the view has moved along,
  // they are pointing at where you already are and are in front of the
  // music. Scrolling back to the beginning brings them back.
  const atStart = wrap && wrap.scrollLeft <= 16;
  if (!wrap || !svg || !far || !atStart || state.mode !== "strip" || state.readOnly) {
    // Only where it is not already away. This runs on every frame of every
    // scroll, and writing to the page to say what it already says is still
    // writing to the page — which while the music plays is sixty needless
    // touches a second.
    if (!box.hidden) {
      box.hidden = true;
      box.textContent = "";
      sprintKey = "";
    }
    return;
  }
  box.hidden = false;

  const rows = sprintRows();
  const key = rows.map((r) => r.part + "@" + r.top.toFixed(2)).join(",");
  if (key !== sprintKey) {
    sprintKey = key;
    box.textContent = "";
    for (const r of rows) {
      const entry = staffEntry(r.part, r.top);
      const b = document.createElement("button");
      b.type = "button";
      b.className = "staff-sprint";
      b.dataset.name = r.name;
      // Which bar, in the tooltip, because that is the question somebody
      // is asking when they look at a staff of rests: not "take me
      // somewhere" but "when does this come in".
      //
      // A staff with no notes at all has no answer to that, so it gives
      // the other one: the end, which is where writing it would start.
      const what = entry
        ? r.name + " comes in at bar " + barNumberOf(entry.measure)
        : "Go to the end of " + r.name + ", which has no notes yet";
      b.title = what;
      b.setAttribute("aria-label", what);
      // A note: go to where this instrument plays.
      b.textContent = "♪";
      b.addEventListener("click", () => void sprintToStaffEntry(r.part, r.top));
      box.appendChild(b);
    }
  }
  placeSprints(rows, box, svg, wrap);
}

// What the name strip is showing now, so that scrolling moves the labels
// rather than building them again.
let staffNameKey = "";

// drawStaffNames keeps each staff's name beside it once the names written
// at the head of the score have scrolled away.
//
// A score of twenty-three staves is read across, and the only thing saying
// which line belongs to which instrument is a column of words at the far
// left. Four screens along, finding out what you are looking at means
// going all the way back and all the way out again — on the William Tell
// overture that is four hundred and seventy-seven bars of travel to read
// one word.
//
// So the names follow. They are the other half of the sprint buttons above
// and the mirror of them: those are a way of leaving the beginning and
// appear only there, these are for everywhere else and appear as soon as
// the real names are gone. Neither is ever on screen at the same time as
// the thing it stands in for.
function drawStaffNames() {
  const box = $("#staff-names");
  if (!box) return;
  const wrap = $("#canvas-wrap");
  const svg = currentSVG();
  // Only where the names have actually gone. At the head of the score they
  // are on the page already, and a second copy over the first is clutter.
  const away = wrap && wrap.scrollLeft > 16;
  // And only where the score is naming its staves at all.
  //
  // View, Staff names takes the words off the page, and somebody who has
  // just taken them off does not want them back three bars later in a
  // different shape. These stand in for the names at the head of the
  // score; where there are none to stand in for, there is nothing to do.
  const named = state.view?.names !== false;
  if (!wrap || !svg || !away || !named || state.mode !== "strip") {
    // Only where it is not already away: this runs on every frame of every
    // scroll, and writing to the page to say what it already says is still
    // writing to the page.
    if (!box.hidden) {
      box.hidden = true;
      box.textContent = "";
      staffNameKey = "";
    }
    return;
  }
  box.hidden = false;

  // A staff that is not called anything is not labelled.
  //
  // sprintRows makes up "Staff 4" for one with no name, which is right for
  // a button that has to say out loud what it points at and wrong here: a
  // staff whose name somebody has cleared is a staff they want unnamed,
  // and "Staff 4" beside it is the label coming back under another name.
  const rows = sprintRows().filter((r) => nameOf(r.part) !== "");
  const key = rows.map((r) => r.part + ":" + r.name + "@" + r.top.toFixed(2))
    .join(",");
  if (key !== staffNameKey) {
    staffNameKey = key;
    box.textContent = "";
    for (const r of rows) {
      // The label is the button.
      //
      // It began as a label and the sprint beside it as a button, each
      // showing where the other did not: the buttons at the head of the
      // score, the names once it had scrolled away. That was right while
      // the button meant "run to the end of this staff", which is a thing
      // you ask for from the beginning. It means "take me to where this
      // instrument comes in" now, and that is wanted wherever you are —
      // most of all in the middle of a page of rests, which is exactly
      // where the buttons had gone and only the names were left.
      const el = document.createElement("button");
      el.type = "button";
      el.className = "staff-name";
      el.textContent = r.name;
      const entry = staffEntry(r.part, r.top);
      el.title = entry
        ? r.name + " comes in at bar " + barNumberOf(entry.measure) +
          " — click to go there"
        : "Go to the end of " + r.name + ", which has no notes yet";
      el.addEventListener("click", () => void sprintToStaffEntry(r.part, r.top));
      box.appendChild(el);
    }
  }
  placeSprints(rows, box, svg, wrap);
}

// nameOf is what a staff is called, as the score itself has it — empty for
// one nobody has named.
function nameOf(part) {
  return ((state.info?.parts || [])[part]?.name || "").trim();
}

// placeSprints puts each button beside its own staff, and takes away the
// ones whose staff has scrolled off the panel.
// The bar numbers, when the ones on the page have scrolled away.
//
// A bar's number is written once, over the top staff of its system. That is
// the right place on paper and no help in a score of twenty staves looked at
// from the bottom: with the trombones and the basses in front of you the
// numbers are a screen and a half up, and during a rehearsal "where are we"
// is the one thing that has to be answerable at a glance.
//
// So they follow, the way the staff names do: along the top of the view,
// each over its own barline, for as long as the system they belong to is
// crossing the top of the view and its own numbers are above it. Never at
// the same time as the real ones.

// pinnedBarNumbers is which bars want a number along the top of a view, and
// where: every bar whose own number is above the view's top while the bar
// itself is still crossing it. In the page's own terms — bars as they were
// drawn, a view as so many points of the drawing — so that it can be worked
// out without a page.
function pinnedBarNumbers(hits, view) {
  const bars = new Map();
  for (const h of hits || []) {
    if (h.measure === undefined || h.measure === null) continue;
    const tall = h.staffHeight || 4;
    const b = bars.get(h.measure);
    if (!b) {
      bars.set(h.measure, { measure: h.measure, x: h.x0, top: h.staffTop, bottom: h.staffTop + tall });
      continue;
    }
    b.x = Math.min(b.x, h.x0);
    b.top = Math.min(b.top, h.staffTop);
    b.bottom = Math.max(b.bottom, h.staffTop + tall);
  }
  const out = [];
  for (const b of bars.values()) {
    // Its own number stands a little over its top staff: still in sight,
    // there is nothing to add.
    if (b.top - view.over >= view.top) continue;
    // And a bar wholly above the view, or below it, is not being read.
    if (b.bottom <= view.top + view.room || b.top >= view.bottom) continue;
    if (b.x < view.left || b.x > view.right) continue;
    out.push({ measure: b.measure, x: b.x });
  }
  out.sort((p, q) => p.x - q.x);
  // Not one on top of another: in a run of narrow bars every other number
  // is still enough to count from.
  const kept = [];
  for (const b of out) {
    if (kept.length && b.x - kept[kept.length - 1].x < view.apart) continue;
    kept.push(b);
  }
  return kept;
}

function drawBarNumbers() {
  const box = $("#bar-numbers");
  if (!box) return;
  const wrap = $("#canvas-wrap");
  const svg = currentSVG();
  const z = state.zoom;
  if (!wrap || !svg || !z || !(state.hits || []).length) {
    if (!box.hidden) {
      box.hidden = true;
      box.textContent = "";
    }
    return;
  }
  const here = wrap.getBoundingClientRect();
  const drawing = svg.getBoundingClientRect();
  // The view, in the drawing's own measure.
  const view = {
    top: (here.top - drawing.top) / z,
    bottom: (here.bottom - drawing.top) / z,
    left: (here.left - drawing.left) / z,
    right: (here.right - drawing.left) / z - 3,
    // How far over its staff a number stands, how much of a bar has to be
    // in sight for it to count as being read, and how far apart two
    // numbers have to be to be read as two.
    over: 3, room: 4, apart: 34 / z,
  };
  const want = pinnedBarNumbers(state.hits, view);
  box.hidden = !want.length;
  // The same few elements, moved: this runs whenever the view moves.
  while (box.children.length > want.length) box.lastChild.remove();
  while (box.children.length < want.length) {
    const el = document.createElement("span");
    el.className = "bar-number";
    box.appendChild(el);
  }
  const origin = box.getBoundingClientRect();
  want.forEach((b, i) => {
    const el = box.children[i];
    const n = String(barNumberOf(b.measure));
    if (el.textContent !== n) el.textContent = n;
    el.style.left = (drawing.left + b.x * z - origin.left) + "px";
  });
}

function placeSprints(rows, box, svg, wrap) {
  const z = state.zoom;
  const here = box.getBoundingClientRect();
  const drawing = svg.getBoundingClientRect();
  const tall = wrap.clientHeight;
  const kids = box.children;
  for (let i = 0; i < rows.length && i < kids.length; i++) {
    const mid = drawing.top - here.top + (rows[i].top + rows[i].height / 2) * z;
    const el = kids[i];
    el.hidden = mid < 2 || mid > tall - 10;
    el.style.top = (mid - 10) + "px";
  }
}

// sprintToStaffEnd goes to the last bar of one staff and leaves the cursor
// ready to write in it.
//
// top is where that staff is drawn. A score with movements draws each one
// in its own band, one under the other, so the same part is on the page
// several times over; "as far as this goes" means as far as this band
// goes. Without it the arrow beside the first movement of the Moonlight
// sonata ran to the last bar of the third.
// sprintToStaffEntry goes to the bar this staff first plays in.
//
// What the button beside a staff's name does. It used to go to the staff's
// last bar — "carry on writing here" — which is a reasonable thing to want
// and a strange thing to offer from a label at the head of the score: one
// press and you are four hundred bars away, at the end of a piece you were
// looking at the beginning of. Carrying on writing is now asked for from
// the menu, where a thing that moves you that far belongs.
// goToStaffEnd takes the cursor to the end of the staff it is on.
//
// The staff it is on, because from a menu there is nothing else to mean:
// the buttons at the head of the score knew which staff they stood beside
// and a menu entry does not. Somebody who wants another staff's end puts
// the cursor on it first, which is one click and says plainly which one
// they meant.
async function goToStaffEnd() {
  const sel = state.selection;
  if (!sel) {
    status("Click a staff first — this goes to the end of the one you are on");
    return;
  }
  await sprintToStaffEnd(sel.part, null);
}

async function sprintToStaffEntry(part, top) {
  const name = (state.info?.parts || [])[part]?.name || `Staff ${part + 1}`;
  const entry = staffEntry(part, top);
  if (!entry) {
    // Nothing to come in at. The end of the staff is the other place
    // worth being — it is where writing this part would start — so that
    // is where it goes rather than refusing to move.
    await sprintToStaffEnd(part, top);
    return;
  }
  // On the first thing written in the bar rather than after it: this is a
  // place to look at, where the end of the staff is a place to write from.
  state.selection = {
    part, measure: entry.measure, at: 0,
    step: 4, ref: null, replace: false,
  };
  markSelection();

  const box = {
    x0: entry.x0, x1: entry.x1,
    top: entry.staffTop, bottom: entry.staffTop + staffHeightOf(entry),
  };
  await glideTo(box);
  await ensureTiles();
  flashMeasure(box);
  const where = movementAt(entry.measure);
  const named = where && where.title ? ` of ${where.title}` : "";
  status(`${name} comes in at bar ${barNumberOf(entry.measure)}${named}`);
}

async function sprintToStaffEnd(part, top) {
  let last = null;
  for (const h of state.hits || []) {
    if (h.part !== part) continue;
    if (top != null && Math.abs(h.staffTop - top) > 0.01) continue;
    if (!last || h.measure > last.measure) last = h;
  }
  const name = (state.info?.parts || [])[part]?.name || `Staff ${part + 1}`;
  if (!last) {
    status("There is nothing on " + name + " to go to");
    return;
  }
  // After the last thing written in the bar, which is where carrying on
  // starts. The middle line, having no reason to be anywhere else.
  state.selection = {
    part, measure: last.measure,
    at: (last.elements || []).length,
    step: 4, ref: null, replace: false,
  };
  markSelection();

  const box = {
    x0: last.x0, x1: last.x1,
    top: last.staffTop, bottom: last.staffTop + staffHeightOf(last),
  };
  await glideTo(box);
  // The view has moved a long way, so the pieces under it are different
  // ones. Waiting for the glide to finish first means asking once rather
  // than once for every frame of it.
  await ensureTiles();
  flashMeasure(box);
  const where = movementAt(last.measure);
  const named = where && where.title ? ` of ${where.title}` : "";
  status(`${name}: bar ${barNumberOf(last.measure)}${named}`);
}

// setupVirtualDraw fetches the next stretch as the view approaches the edge
// of what is drawn.
function setupVirtualDraw() {
  const wrap = $("#canvas-wrap");
  if (!wrap) return;
  let frame = 0;
  let ran = 0;
  const check = () => {
    frame = 0;
    ran = performance.now();
    // The buttons and the names are pinned to the panel and their staves
    // are not, so they move whenever the view does.
    drawSprints();
    drawStaffNames();
    drawBarNumbers();
    if (!state.tiles) return; // the whole score is in the page
    void ensureTiles();
  };
  // A few times a second, not sixty.
  //
  // While the music plays the view is moved every frame, so this is asked
  // every frame — and what it does is work out which pieces of a long score
  // are wanted, which changes a handful of times a minute. The pieces are
  // turned into shapes two screenfuls ahead, so there is a great deal of
  // margin to spend on not asking.
  //
  // Looking rather than scrolling is the same question asked at the same
  // rate, and an eighth of a second is still quicker than a page turn.
  const askEvery = 125;
  const ask = () => {
    if (frame) return;
    const since = performance.now() - ran;
    if (since >= askEvery) {
      frame = requestAnimationFrame(check);
      return;
    }
    frame = -1;
    setTimeout(() => {
      frame = 0;
      ask();
    }, askEvery - since);
  };
  wrap.addEventListener("scroll", ask, { passive: true });
  window.addEventListener("resize", ask);
}

async function drawScore() {
  if (state.showAll && (state.info?.tunes || []).length > 1) {
    // A book is drawn whole, one tune after another, by its own path.
    // Saying so matters: a tiling left over from the single-tune view
    // would have the next scroll put one tune's piece into the book.
    state.tiles = null;
    forgetTiles();
    await drawBook();
    return;
  }
  // How big it is, which is what says whether it has to be drawn a piece
  // at a time at all.
  state.size = await loadSize();
  state.tiles = tilePlan(state.size);
  forgetTiles();

  if (!state.tiles) {
    // Small enough to hand over whole, which is every ordinary score.
    const res = await fetch(scoreURL());
    if (!res.ok) {
      tellRefusal("Could not draw the score");
      return;
    }
    $("#canvas").innerHTML = await res.text();
    drawSprints();
    drawBarNumbers();
    return;
  }

  // The drawing itself, the size of the whole score and empty: a window off
  // the edge of the music, which nothing is in, so what comes back is the
  // <svg> and the rules the shapes are drawn under and nothing else. The
  // pieces go inside it.
  //
  // Off the edge rather than a sliver at the origin, because the
  // coordinates are sent to the hundredth of a space and a sliver thinner
  // than that rounds to nothing at all — which the server reads as no
  // window, and answers with the whole score. Fifty-six megabytes of it.
  const shell = await fetch(scoreURL({
    window: { x0: -2, y0: -2, x1: -1, y1: -1 },
  }));
  if (!shell.ok) {
    tellRefusal("Could not draw the score");
    return;
  }
  $("#canvas").innerHTML = await shell.text();
  const svg = currentSVG();
  if (!svg) return;
  // First, so that everything put in afterwards — the selection, the
  // cursor, the lit noteheads — is drawn over the music rather than under
  // it, and so that a piece arriving later does not jump in front of them.
  tileHome = document.createElementNS("http://www.w3.org/2000/svg", "g");
  tileHome.setAttribute("class", "tiles");
  svg.appendChild(tileHome);

  await ensureTiles();
  drawSprints();
  drawBarNumbers();
}

// drawBook puts every score in the file on screen, one under another.
//
// Each is engraved on its own — they are separate pieces with their own
// clefs, keys and meters, and running them together would be a lie about the
// music. Stacking the drawings is the honest way to see a whole book at once.
async function drawBook() {
  const tunes = state.info.tunes;
  const canvas = $("#canvas");
  canvas.innerHTML = "";
  status(`Drawing ${tunes.length} tunes…`);

  const parts = await Promise.all(
    tunes.map((t) => fetch(scoreURL({ tune: t.index })).then((r) => r.text()))
  );
  canvas.innerHTML = parts
    .map((svg, i) => `<div class="tune" data-tune="${tunes[i].index}">${svg}</div>`)
    .join("");

  markCurrentTune();
  status(`${tunes.length} tunes`);
}

function markCurrentTune() {
  $$("#canvas .tune").forEach((d) =>
    d.classList.toggle("current", Number(d.dataset.tune) === state.info?.current)
  );
}

async function selectTune(i) {
  const res = await fetch("/api/tune?i=" + i, { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not switch: " + (await res.text()).trim());
    return;
  }
  stop();
  state.selection = null;
  state.multi = [];
  await loadInfo();
  if (state.showAll) markCurrentTune();
  else await drawScore();
  await loadHits();
  const t = state.info.tunes?.[i]?.title || "Tune " + (i + 1);
  status(`${t} — press space to play it`);
}

async function loadInfo() {
  const res = await fetch("/api/info");
  state.info = await res.json();
  // Whether the playing plan is being followed, for the tick in the menu.
  if (typeof markPlanTick === "function") markPlanTick();
  // The fonts this score carries, for the words on the page to be drawn in.
  for (const f of state.info.textFonts || []) richFontWanted(f);
  // A locked file the shell was handed waits here for its password: the
  // Finder opened it and had nobody to ask. See info.AskPassword.
  if (state.info.askPassword && !askingPassword) {
    const path = state.info.askPassword;
    askingPassword = true;
    setTimeout(() => {
      openRecent(path).finally(() => { askingPassword = false; });
    }, 0);
  }
  const i = state.info;

  // What the score carries, read with the score rather than when the
  // console is opened. A warning about losing the scripts on export is no
  // use if the editor only finds out there are any once you have gone
  // looking for them.
  void loadScripts();

  // In a native window the title bar already says gscore; repeating it
  // inside the window is what makes a web view look like a web page.
  document.body.classList.toggle("native", !!i.native);
  // Some things need gscore to be able to make a sound, which means a
  // soundfont it can reach: on this machine, or fetched into the page when
  // the core is the page. Served to somebody else's browser they are not
  // offered at all — an item that is there and answers with an apology is
  // worse than one that was never there.
  $$("[data-needs-instruments]").forEach((el) => (el.hidden = !canSound()));
  // What is about tabs is offered where there are tabs.
  $$("[data-needs-tabs]").forEach((el) => (el.hidden = !(tabsHost && tabsHost.sync)));
  // Whether a keyboard is being listened to is the application's, and may
  // have been said in another tab.
  midiTick();
  // And the things that need a disk with the person's own files on it.
  $$("[data-needs-files]").forEach((el) => (el.hidden = !i.local));
  // And the assistant, which exists only when gscore was started with it.
  $$("[data-needs-assistant]").forEach((el) => (el.hidden = !i.aiAssistant));
  if (!i.aiAssistant) document.body.classList.remove("chat");
  if (i.local) void loadRecent();
  // And the scripts in the plugins folder, read once when the window opens:
  // the folder is the person's and nothing in the page changes it, so there
  // is nothing to keep in step while they work.
  if (i.local) void loadPlugins();
  // And the parts, which belong to the score and so are read with it.
  void loadSheets();
  $("#version").textContent = "Gscore " + i.version;
  $("#about-version").textContent = "Version " + i.version;
  // A star beside the name while there is work that is not on the disk yet,
  // which is how every editor says it. The flag is the server's own — the
  // same one that makes quitting stop and ask — so the star and the question
  // at the end can never disagree about whether anything was lost.
  $("#filename").textContent = documentName(i);
  // And in the Mac application's own title bar, which is where somebody
  // looking at the window looks: the status line along the bottom is not
  // where a Mac says whether a document is saved.
  tellNativeTitle(documentName(i), documentLabel(i));
  tellMovements(i);

  const rows = [];
  if (i.title) rows.push(["Title", i.title]);
  if (i.subtitle) rows.push(["Subtitle", i.subtitle]);
  if (i.composer) rows.push(["Composer", i.composer]);
  $("#score-info").innerHTML =
    rows.map(([k, v]) => `<div><span>${k}</span><b>${escapeHTML(v)}</b></div>`).join("") +
    `<div><span>Tempo</span><button class="linklike" id="tempo-btn">${i.tempo} bpm</button></div>`;
  $("#tempo-btn")?.addEventListener("click", setTempoDialog);

  // What the people working on the score said about it. Not music and not
  // drawn on the page — a comment is a conversation about the score — but
  // kept in front of whoever opens it, since an editor's reasoning is the
  // one thing nobody can work out again from the notes.
  const notes = i.comments || [];
  const noteBox = $("#comment-group");
  if (noteBox) {
    noteBox.hidden = notes.length === 0;
    $("#comment-list").innerHTML = notes.map((c) => {
      const who = c.author ? escapeHTML(c.author) + ", " : "";
      const where = "bar " + (c.bar + 1) +
        (c.part >= 0 && i.parts[c.part]
          ? ", " + escapeHTML(i.parts[c.part].name) : "");
      return `<div class="comment"><button class="linklike"
          data-comment-bar="${c.bar}">${who}${where}</button>
        <div>${escapeHTML(c.text)}</div></div>`;
    }).join("");
    for (const b of $$("#comment-list [data-comment-bar]")) {
      b.addEventListener("click", () =>
        void goToMeasure(Number(b.dataset.commentBar)));
    }
  }

  $("#part-info").innerHTML = i.parts
    .map(
      (p, idx) => `<div class="part-card${p.hidden ? " hidden-staff" : ""}">
        <div class="name">
          <button class="eye" data-show-part="${idx}"
                  title="${p.hidden ? "Show this staff" : "Hide this staff"}"
                  aria-pressed="${p.hidden ? "true" : "false"}">${p.hidden ? "◌" : "●"}</button>
          <button class="linklike staff-rename" data-name-part="${idx}"
                  title="Name this staff…">${escapeHTML(staffTitle(i, idx))}</button>
        </div>
        <div><span>Clef</span><b>${p.clef}</b></div>
        <div><span>Key</span><button class="linklike" data-key-part="${idx}">${p.key}</button></div>
        <div><span>Time</span><button class="linklike" data-time-part="${idx}">${p.time}</button></div>
        <div><span>Sounds as</span><button class="linklike" data-inst-part="${idx}">${escapeHTML(p.instrument || "piano")}</button></div>
        <div><span>Bars</span><b>${p.measures}</b></div>
        ${p.hidden
          ? `<button class="show-again" data-show-part="${idx}">Hidden — show it again</button>`
          : ""}
      </div>`
    )
    .join("");
  $$("[data-show-part]").forEach((b) =>
    b.addEventListener("click", async (ev) => {
      ev.stopPropagation();
      const idx = Number(b.dataset.showPart);
      const now = !!state.info?.parts?.[idx]?.hidden;
      const res = await fetch(`/api/staff?part=${idx}&hidden=${now ? 0 : 1}`,
                              { method: "POST" });
      if (!res.ok) {
        tellRefusal("Could not change it: " + (await res.text()).trim());
        return;
      }
      await reload();
      status(now ? "Staff shown" : "Staff hidden — it still plays");
    })
  );
  $$("[data-key-part]").forEach((b) =>
    b.addEventListener("click", () => openKeyPicker(Number(b.dataset.keyPart)))
  );
  $$("[data-time-part]").forEach((b) =>
    b.addEventListener("click", () => {
      state.selection = { ...(state.selection || {}), part: Number(b.dataset.timePart) };
      setTimeDialog();
    })
  );
  $$("[data-name-part]").forEach((b) =>
    b.addEventListener("click", () => void nameStaffDialog(Number(b.dataset.namePart))));
  $$("[data-inst-part]").forEach((b) =>
    b.addEventListener("click", () => {
      state.selection = { ...(state.selection || {}), part: Number(b.dataset.instPart) };
      setInstrumentDialog();
    })
  );

  const tunes = i.tunes || [];

  // Opening a file that holds many scores shows all of them. Being handed
  // one exercise out of forty-eight, with no sign the others exist, is not
  // what anyone meant by opening the file.
  if (!state.showAllDecided) {
    state.showAll = tunes.length > 1;
    state.showAllDecided = true;
  }

  $("#tune-group").hidden = tunes.length < 2;
  if (tunes.length > 1) {
    $("#tune-count").textContent = `${tunes.length} tunes in this file`;
    const sel = $("#tune-select");
    sel.innerHTML = tunes
      .map((t) => `<option value="${t.index}">${escapeHTML(t.title)}</option>`)
      .join("");
    sel.value = String(i.current);
    $("#show-all").checked = state.showAll;
  }

  // The empty score gscore opens on, and nothing else. A score started from
  // a template has no notes either, and was chosen: telling somebody who has
  // just picked a lead sheet to go and open a file was answering a question
  // they had not asked.
  $("#empty-hint").hidden = !(i.pristine && i.parts.every((p) => p.notes === 0));
  markFingeringMenu();
  markViewTicks();
  await loadKit();
  markHistory(!!i.canUndo, !!i.canRedo);

  // An importer that only understood part of a file says so here, rather than
  // leaving half a score on screen with no explanation. The whole list is in
  // Help ▸ Lines that could not be read; the status bar gets the count.
  importLog = i.log || [];
  if (i.warning) {
    status("Opened with warnings — " + i.warning +
           " — see Help ▸ Lines that could not be read");
  }
  // And in a dialog the first time, since a status line is easy to miss
  // and half a score is not something to find out about later. Not waited
  // for: the score is drawn behind it.
  void warnOfReading(i);
}

// reload re-reads everything after the file itself has changed.
//
// It does not forget how the score is being looked at. Changing a key
// signature used to put the view back to "every tune at once", which from the
// outside looks like the score suddenly shrinking — the change was to one
// exercise and the answer was the whole book.
async function reload() {
  // The one place every open and every redraw of the whole score goes
  // through, which is why Gilbert is put up here rather than beside each of
  // them. A score opened from the command line never touches openFile at
  // all — the server has it before the window exists — and that is exactly
  // the case where the wait is longest.
  //
  // No words: whoever started the work has usually already said what it is,
  // and busy only replaces the line when it is given something to say.
  busy();
  try {
    stop();
    state.selection = null;
    state.multi = [];
    await loadInfo();
    // Before the drawing, because the drawing is made with the mode this
    // reads. A .gscore carries the drawing options it was saved with, and
    // this is where they arrive.
    await syncView();
    await drawScore();
    await loadHits();
    placeCursorOnOpen();
    // The sprints come from the hit regions, which are only just here.
    drawSprints();
    drawBarNumbers();
    // On a phone, at the size that puts the whole strip on the screen.
    await fitPhoneZoom();
  } finally {
    idle();
  }
  // And then, with the score on screen and nothing being waited on, work
  // out how to play it.
  //
  // Nothing needs the performance until Play is pressed, and on a symphony
  // it is a hundred and thirty-two thousand notes and sixteen megabytes —
  // a second of work in the page, where the core is WebAssembly. Done
  // while the score is being read rather than when the button is pressed,
  // it is already in hand. Not awaited: the score is on screen and
  // editable, and if Play comes first it simply waits for this.
  warmPlayback();
}

// warmPlayback works the performance out in the background, once the
// browser has nothing better to do.
function warmPlayback() {
  const go = () => {
    if (state.playback || state.playing) return;
    void playbackData();
  };
  if (window.requestIdleCallback) window.requestIdleCallback(go, { timeout: 3000 });
  else setTimeout(go, 400);
}

// placeCursorOnOpen puts the writing cursor on the page as soon as the score
// is there.
//
// A score with no cursor on it looks like something to read rather than
// something to write, and the first thing anybody had to do on opening a
// piece was click it to find out where they were. The server says where:
// the place the file recorded, or the end of the first staff for a file from
// a format that records none.
function placeCursorOnOpen() {
  if (state.selection || state.readOnly) return;
  const c = state.info?.cursor;
  if (!c) return;
  state.selection = {
    part: c.part, measure: c.measure, at: c.at, step: c.step, ref: null,
    voice: c.voice || 0,
    replace: false,
  };
  // The pen goes to the line the cursor was left on, so that the first
  // thing typed carries on the music rather than starting a second line
  // under it. A score on the first line is the usual one and setVoice says
  // nothing; a score opening on a second line says so, which is the one
  // time somebody needs telling.
  setVoice(c.voice || 0);
  markSelection();
  scrollSelectionIntoView();
}

// rememberCursor tells the server where the cursor is, so that saving keeps
// it and opening the file again puts it back.
//
// Sent a moment after it settles rather than on every keystroke: arrowing
// along a bar would otherwise be one request per note, and only where it
// stops is worth recording.
let cursorTimer = null;
function rememberCursor() {
  const sel = state.selection;
  if (!sel || state.readOnly) return;
  if (cursorTimer) clearTimeout(cursorTimer);
  cursorTimer = setTimeout(() => {
    cursorTimer = null;
    const q = new URLSearchParams({
      part: String(sel.part), measure: String(sel.measure),
      at: String(sel.at), step: String(sel.step ?? 0),
    });
    withVoice(q, sel.voice);
    void fetch("/api/cursor?" + q.toString(), { method: "POST" })
      .catch(() => { /* where the cursor is is not worth an error */ });
  }, 500);
}

// reopen is for a different file: the view starts over with it.
async function reopen() {
  state.showAllDecided = false;
  await reload();
}

// showZoom sets the size without drawing anything, for the one moment
// that happens before there is anything to draw.
function showZoom(z) {
  state.zoom = Math.min(26, Math.max(5, Math.round(z)));
  const slider = $("#zoom");
  if (slider) slider.value = String(state.zoom);
  const readout = $("#zoom-readout");
  if (readout) readout.textContent = state.zoom + " px/space";
}

function setZoom(z) {
  state.zoom = Math.min(26, Math.max(5, Math.round(z)));
  $("#zoom").value = String(state.zoom);
  $("#zoom-readout").textContent = state.zoom + " px/space";
  // Remembered, so that a reader who found the size they like finds it
  // again next time. See startingZoom. The phone layout keeps its own:
  // the size that reads well on a phone is not the one for a laptop.
  try {
    localStorage.setItem(zoomKey(), String(state.zoom));
  } catch (_) {
    // A private window may refuse. The size still holds for this visit.
  }
  drawScore().then(markSelection);
}

// A native window cannot download. Clicking a blob link does nothing there:
// a web view has no download machinery behind it, which is why this appeared
// to do nothing at all. Running as an application, the file is written by the
// server through a real save panel; served to a browser, the link still works.
// exportPDF writes the score as a PDF, which is what a finished score is for.
//
// It is made here rather than by a browser's print dialog: gscore's own
// engraver lays out the pages and embeds the music font, so the file is the
// same on every machine and can be made by a script with no screen attached.
async function exportPDF() {
  const many = (state.info?.tunes?.length ?? 0) > 1;
  const parts = (state.info?.parts?.length ?? 0) > 1;
  const choice = await askPrint(many, parts, "Export PDF", "Export", true);
  if (!choice) return;

  const q = new URLSearchParams({ as: "pdf", what: choice.what });
  partsQuery(choice).forEach(([k, v]) => q.set(k, v));
  if (choice.landscape) q.set("orientation", "landscape");
  if (!choice.pageNumbers) q.set("pagenumbers", "0");
  if (choice.multiRests) q.set("multirest", "1");
  if (choice.concert) q.set("concert", "1");
  if (choice.cover === false) q.set("cover", "0");

  if (state.info?.local) {
    let res = await saveRequest(q.toString(), "Writing the file…");
    if (!res.ok) {
      tellRefusal("Could not export: " + (await res.text()).trim());
      return;
    }
    let d = await res.json();
    if (d.needPath) {
      const where = await ask({
        title: "Export PDF", label: "Save to",
        value: (d.suggested || "score.pdf").replace(/\.gscore$/, ".pdf"),
        note: "The system's save panel would not open here, so type the path.",
      });
      if (where === null || where.trim() === "") {
        status("Ready");
        return;
      }
      q.set("path", where.trim());
      res = await saveRequest(q.toString(), "Writing the file…");
      if (!res.ok) {
        tellRefusal("Could not export: " + (await res.text()).trim());
        return;
      }
      d = await res.json();
    }
    status(d.cancelled ? "Export cancelled" : "Wrote " + d.path);
    return;
  }

  // Served rather than run: the browser downloads it.
  status("Making the PDF…");
  const res = await fetch("/api/pdf?" + q.toString());
  if (!res.ok) {
    tellRefusal("Could not export: " + (await res.text()).trim());
    return;
  }
  const blob = await res.blob();
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = (state.info?.title || "score").replace(/[^\w-]+/g, "-") + ".pdf";
  a.click();
  URL.revokeObjectURL(a.href);
  status("PDF downloaded");
}

async function exportSVG() {
  if (state.info?.local) {
    const p = new URLSearchParams({ as: "svg", mode: state.mode, space: String(state.zoom) });
    const res = await saveRequest(p.toString(), "Writing the file…");
    if (!res.ok) {
      tellRefusal("Could not export: " + (await res.text()).trim());
      return;
    }
    const d = await res.json();
    status(d.cancelled ? "Ready" : "Exported " + d.path);
    return;
  }
  const res = await fetch(scoreURL());
  const blob = new Blob([await res.text()], { type: "image/svg+xml" });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = (state.info?.title || "score").replace(/[^\w-]+/g, "-") + ".svg";
  a.click();
  URL.revokeObjectURL(a.href);
  status("Exported SVG");
}

// exportPage writes the score as a web page that carries itself.
//
// For sending to somebody who has no music program: they open it and read
// it, with nothing to install and nothing fetched. It is still the score —
// it can be opened here again and gone on with — which a PDF is not.
async function exportPage() {
  if (state.info?.local) {
    const p = new URLSearchParams({
      as: "html", mode: state.mode, space: String(state.zoom),
    });
    const res = await saveRequest(p.toString(), "Writing the file…");
    if (!res.ok) {
      tellRefusal("Could not export: " + (await res.text()).trim());
      return;
    }
    const d = await res.json();
    status(d.cancelled ? "Ready" : "Exported " + d.path);
    return;
  }
  // As a page there is no filesystem to write to, so the file comes back
  // and the browser does what it does with a download.
  const p = new URLSearchParams({ mode: state.mode, space: String(state.zoom) });
  const res = await fetch("/api/page?" + p.toString());
  if (!res.ok) {
    tellRefusal("Could not export: " + (await res.text()).trim());
    return;
  }
  const blob = new Blob([await res.text()], { type: "text/html" });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = (state.info?.title || "score").replace(/[^\w-]+/g, "-") + ".html";
  a.click();
  URL.revokeObjectURL(a.href);
  status("Exported a web page");
}

/*
 * shareLink puts the score in a link to the web editor.
 *
 * The core packs it — every staff with its instrument, its transposition
 * and its drums, the program's own format squeezed against a dictionary:
 * see share.go. Then there are two links to be had, and the short one is
 * offered first:
 *
 *   short   gscore.music/app/#k=Xa83kdQ2pL. The packed score is kept by the
 *           link service (web/shortener) under its own hash, and the page
 *           fetches it from there. What anybody can paste into a message.
 *   full    gscore.music/app/#s=<the whole score>. Nothing is kept
 *           anywhere: the part of an address after the # never even reaches
 *           a server. As long as the music is long, which for a symphony is
 *           half a million characters; a browser opens about a million.
 *
 * The full link is one button away, for whoever would rather the score were
 * not kept by anybody. And where the short one cannot be had — no service
 * configured, the network down, the day's links used up — the full one is
 * what is offered, with the reason.
 */
const SHORTEN_TIMEOUT_MS = 10000;

async function shareLink() {
  const dlg = $("#share");
  const input = $("#share-link");
  const copy = $("#share-copy");
  const note = $("#share-note");
  const toLong = $("#share-long");
  const toShort = $("#share-short");
  status("Packing the score into a link…");
  const res = await fetch("/api/share");
  if (!res.ok) {
    tellRefusal("Could not share: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();

  let short = null, shortError = "";
  if (d.shortener) {
    status("Making a short link…");
    try {
      short = d.short + (await shorten(d.shortener, d.s));
    } catch (err) {
      shortError = err.message || String(err);
    }
  }

  const show = (want) => {
    const v = shareView(d, short, shortError, want);
    input.value = v.link;
    input.hidden = !v.link;
    copy.hidden = !v.link;
    toLong.hidden = !v.canLong;
    toShort.hidden = !v.canShort;
    note.textContent = v.note;
    if (v.link && dlg.open) {
      input.focus();
      input.select();
    }
    status(v.link ? "Ready" : "Too big to share as a link");
  };
  toLong.onclick = () => show("long");
  toShort.onclick = () => show("short");
  copy.onclick = async () => {
    if (await copyText(input)) {
      status("The link is on the clipboard");
      dlg.close("ok");
    } else {
      // Left selected, for a ⌘C that no script is allowed to press.
      input.focus();
      input.select();
      tellRefusal("Could not reach the clipboard: the link is selected, copy it from there");
    }
  };
  if (!dlg.open) dlg.showModal();
  show("short");
}

// shorten asks the link service to keep a packed score and answers the id
// it is kept under. It throws, with something a person can read, where it
// cannot: the caller falls back to the full link.
async function shorten(service, packed) {
  const ctl = new AbortController();
  const timer = setTimeout(() => ctl.abort(), SHORTEN_TIMEOUT_MS);
  try {
    let res;
    try {
      res = await fetch(service.replace(/\/+$/, "") + "/", {
        method: "POST",
        body: packed,
        headers: { "Content-Type": "text/plain" },
        signal: ctl.signal,
      });
    } catch (_) {
      throw new Error("the link service could not be reached");
    }
    if (!res.ok) throw new Error((await res.text()).trim() || "the link service said no");
    const { k } = await res.json();
    if (!/^[0-9A-Za-z]{10}$/.test(k || "")) throw new Error("the link service answered nonsense");
    return k;
  } finally {
    clearTimeout(timer);
  }
}

// shareView is what the Share dialog shows: which link, what is said about
// it, and which way there is to switch. want is "short" or "long"; d is what
// /api/share answered; short is the short link, or null with shortError
// saying why there is none.
function shareView(d, short, shortError, want) {
  const long = d.long + d.s;
  const longFits = long.length <= d.max;
  const n = (x) => x.toLocaleString("en-US");
  const instruments = "Whoever opens this link has the score in the web editor, " +
    "every staff on its own instrument.";
  if (short && (want === "short" || !longFits)) {
    return {
      link: short, canLong: longFits, canShort: false,
      note: instruments + " The score is kept by gscore's link service, which is " +
        "what lets the link be short." +
        (longFits ? " The full link carries the whole score in itself instead, " +
          `and nothing is kept anywhere (${n(long.length)} characters).` : ""),
    };
  }
  if (longFits) {
    let note = instruments + " Nothing is kept anywhere: the music is in the " +
      `link itself (${n(long.length)} characters).`;
    if (long.length > d.longish) {
      note += " That is a long link: some mail and chat programs cut long links " +
        "short. If it arrives broken, send the .gscore file instead.";
    }
    if (!short && shortError) note += ` (No short link: ${shortError}.)`;
    return { link: long, canLong: false, canShort: !!short, note };
  }
  return {
    link: "", canLong: false, canShort: false,
    note: "This score is too big to share as a link. Packed as small as it goes " +
      `it is ${n(long.length)} characters, and a browser opens at most about ` +
      `${n(d.max)}` + (shortError ? `; and no short link could be made: ${shortError}. ` : ". ") +
      "Send the .gscore file instead (File > Save as…).",
  };
}

// copyText puts what an input holds on the clipboard, by whichever way this
// browser or web view allows: the clipboard API where there is one, the old
// copy command on a selection where there is not.
async function copyText(input) {
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(input.value);
      return true;
    }
  } catch (_) {
    // Refused: a web view without permission. Try the old way.
  }
  try {
    input.focus();
    input.select();
    return document.execCommand("copy");
  } catch (_) {
    return false;
  }
}

// exportAs writes the score through one of the exporters the core
// registers, by the extension that names it.
//
// On this machine the server writes the file through a save panel; served
// to a browser it comes back and the browser downloads it. The same two
// paths every export takes.
// keepFile hands an answer to the browser to put somewhere.
//
// The name comes from the server when it sent one, because the server is
// what knows the score's title and the format it just wrote.
async function keepFile(res, fallbackName) {
  const blob = await res.blob();
  let name = fallbackName;
  const told = res.headers.get("content-disposition") || "";
  const m = told.match(/filename="?([^";]+)"?/);
  if (m) name = m[1];

  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = name;
  a.click();
  URL.revokeObjectURL(a.href);
  return name;
}

// keepsScripts says a format can carry the scripts a score holds.
//
// Only gscore's own can. Every other format in the world is a format for
// music, and a script is not music: it is the thought that made it.
function keepsScripts(ext) {
  return String(ext).toLowerCase() === "gscore";
}

async function exportAs(ext, type, what) {
  // Said before anything is written, because the thing being lost is not
  // the file — the file is fine — it is the work that went into the file,
  // and finding that out afterwards is finding it out too late.
  //
  // The score itself is untouched, and the warning says so: exporting is
  // not saving, and somebody who has just been told they are about to lose
  // something needs to know they have not lost it yet.
  if (!keepsScripts(ext) && state.scripts.length) {
    const n = state.scripts.length;
    const ok = await confirmThat({
      title: `Export without the ${n === 1 ? "script" : `${n} scripts`}?`,
      note: `A ${String(ext).toUpperCase()} file holds music, and a script ` +
        `is not music — it is the process that made it. ${n === 1
          ? "The script stays"
          : "They stay"} in this score, and in any .gscore you save; ` +
        `${n === 1 ? "it" : "they"} will not be in the exported file.`,
      ok: "Export anyway",
    });
    if (!ok) {
      status("Ready");
      return;
    }
  }
  if (state.info?.local) {
    const p = new URLSearchParams({ as: ext });
    const res = await saveRequest(p.toString(), "Writing the file…");
    if (!res.ok) {
      tellRefusal("Could not export: " + (await res.text()).trim());
      return;
    }
    const d = await res.json();
    status(d.cancelled ? "Ready" : "Exported " + d.path);
    return;
  }
  const res = await fetch("/api/convert?as=" + encodeURIComponent(ext));
  if (!res.ok) {
    tellRefusal("Could not export: " + (await res.text()).trim());
    return;
  }
  // The bytes as they are. Read as text, a .gscore and a compressed
  // MusicXML — both zips — come out with every byte that is not valid
  // UTF-8 replaced, which is a file nothing can open.
  await keepFile(res,
    (state.info?.title || "score").replace(/[^\w-]+/g, "-") + "." + ext);
  status("Exported " + what);
}

// exportMIDI writes the score as a standard MIDI file.
//
// Not the page and not the drawing: the performance. What comes out is what
// pressing play sounds, with the dynamics, the swells, the slurs held and
// the staccato notes short, for anything else that makes sound out of it.
async function exportMIDI() {
  if (state.info?.local) {
    const p = new URLSearchParams({ as: "mid" });
    const res = await saveRequest(p.toString(), "Writing the file…");
    if (!res.ok) {
      tellRefusal("Could not export: " + (await res.text()).trim());
      return;
    }
    const d = await res.json();
    status(d.cancelled ? "Ready" : "Exported " + d.path);
    return;
  }
  const res = await fetch("/api/midi");
  if (!res.ok) {
    tellRefusal("Could not export: " + (await res.text()).trim());
    return;
  }
  const blob = await res.blob();
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = (state.info?.title || "score").replace(/[^\w-]+/g, "-") + ".mid";
  a.click();
  URL.revokeObjectURL(a.href);
  status("Exported MIDI");
}
