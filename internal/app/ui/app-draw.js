/*
 * app-draw.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Drawing on the score.
//
// Pencil on a part: a circle round the passage that keeps going wrong, an
// arrow to where the eye goes next, glasses over the bar where everybody
// has to look up. Each drawing belongs to the bar it was started in and is
// measured from it — across in bars, down in staff spaces from the top line
// — so it stays on the music it was drawn on however the bars are spaced
// later. See model.Drawing; the engraver draws them, and this only turns a
// pointer into one.
//
// The tools are a section of the panel on the right, which folds away like
// the sections on the left. Picking a tool starts drawing; picking it again,
// or Escape, stops.
//
// What helps a hand draw straight is what any drawing program offers:
//
//   - a grid over the bars being worked on, ruled by the beats across and
//     by half spaces down, that a point snaps to — and from the View menu,
//     over the whole score whether drawing or not;
//   - guides: a point that comes into line with a note, a barline, a staff
//     line or another drawing snaps into line, and a line shows what it is
//     lined up with;
//   - rulers along the top and the side, in beats and in staff spaces;
//   - Shift for a straight line (every 45°), a square or a circle, and a
//     bend that is the same on both sides; Alt to draw from the middle out,
//     the same both ways; Cmd or Ctrl held while drawing to put a point
//     anywhere at all.

const drawMode = {
  on: false,
  tool: "freehand",
  thick: false,
  stroke: "",
  taper: "",
  arrowStart: false,
  arrowEnd: false,
  colour: "#000000",
  fill: "",
  fillColour: "#ffd400",
  transparency: 0,
  snap: true,
  guides: true,
  // What is being drawn: its bar, its points so far in staff spaces on the
  // page, whether it is being drawn from its middle, and for an arc
  // whether the ends are down and the bend is next.
  live: null,
  // The bar under the pointer, for the grid when no bars are picked up.
  hover: null,
  erasing: false,
  busy: false,
  // Everything a point can come into line with, gathered once per drawing
  // of the score. See alignmentTargets.
  targets: null,
  // How words are set: their size in staff spaces, their face — nothing
  // for the score's serif, "sans" or "mono" — slanted or not, and how
  // their lines are ranged: "" from the left, "centre" or "right". Bold is
  // the thick pen.
  textSize: 1.8,
  textFace: "",
  italic: false,
  align: "",
  // The words being typed: where, for which drawing if they are one
  // already there, and the box they are typed in. See openWords.
  words: null,
  // The drawing picked up, by the name it is drawn under — "part:measure:
  // index" — so that Delete can take it away. And eat, the click that
  // picked it up, so the editor does not go on to pick up a note there too.
  picked: null,
  eat: false,
};

// What the View menu shows whether drawing or not. Kept per person in the
// browser rather than in the score: it is how somebody likes to look at
// music, not something about the music.
const drawView = { grid: false, rulers: false, pointer: null };

// The tools, each with the picture on its button.
const DRAW_TOOLS = [
  ["select", "Pick up a drawing", '<path d="M5 3v14l3.8-3.6 2.5 5.6 2.4-1-2.5-5.6H16z"/>'],
  ["freehand", "Freehand", '<path d="M3 15c3-7 5-8 6-5s1 6 4 3 4-8 6-6"/>'],
  ["line", "Line", '<path d="M4 17 18 5"/>'],
  ["polyline", "Joined lines", '<path d="M3 16 8 6l5 8 6-9"/>'],
  ["arrow", "Arrow", '<path d="M4 16 16 6"/><path d="M10 6h6v6"/>'],
  ["arc", "Arc", '<path d="M3 15C6 5 14 5 18 15"/>'],
  ["rect", "Rectangle", '<rect x="3.5" y="5.5" width="14" height="10" rx=".5"/>'],
  ["ellipse", "Ellipse", '<path d="M3 10.5a7.5 5 0 1 0 15 0a7.5 5 0 1 0-15 0"/>'],
  ["wedge", "Wedge", '<path d="M18 5 3 10.5 18 16"/>'],
  ["text", "Words", '<path d="M4.5 7V5h12v2M10.5 5v11.5M8 16.5h5"/>'],
  ["glasses", "Glasses — watch here", '<circle cx="6.5" cy="12" r="3"/><circle cx="14.5" cy="12" r="3"/>' +
    '<path d="M9.5 11.5q1-1.5 2 0M3.5 11 2 9.5M17.5 11 19 9.5"/>'],
  ["eraser", "Eraser", '<path d="m4 14 7-8 6 5-6 7H7z"/><path d="M7 18h11"/>'],
];

const DRAW_PENS = [
  ["thin", "Thin", '<path d="M3 10.5h15"/>'],
  ["thick", "Thick", '<path d="M3 10.5h15" stroke-width="3.2"/>'],
  ["start", "Arrowhead at the start", '<path d="M5 10.5h13"/><path d="M8 7 4 10.5 8 14"/>'],
  ["end", "Arrowhead at the end", '<path d="M3 10.5h13"/><path d="M13 7l4 3.5-4 3.5"/>'],
];

// How words are set. The pictures are letters and lines of text.
const DRAW_WORDS = [
  ["bold", "Bold", '<path d="M6.5 4.5h5a3 3 0 0 1 0 6h-5zM6.5 10.5h6a3 3 0 0 1 0 6h-6z" stroke-width="2.2"/>'],
  ["italic", "Italic", '<path d="M9 4.5h6M6 16.5h6M12.5 4.5l-4 12"/>'],
  ["left", "Lines ranged left", '<path d="M3 5.5h15M3 9h9M3 12.5h13M3 16h7"/>'],
  ["centre", "Lines centred", '<path d="M3 5.5h15M6 9h9M4 12.5h13M7 16h7"/>'],
  ["right", "Lines ranged right", '<path d="M3 5.5h15M9 9h9M5 12.5h13M11 16h7"/>'],
];

const DRAW_STROKES = [
  ["", "Solid line", '<path d="M3 10.5h15"/>'],
  ["dashed", "Dashed line", '<path d="M3 10.5h15" stroke-dasharray="3.5 2.5"/>'],
  ["dotted", "Dotted line", '<path d="M3 10.5h15" stroke-dasharray="0 3" stroke-linecap="round" stroke-width="2"/>'],
  ["wavy", "Wavy line", '<path d="M3 10.5q1.9-3 3.75 0t3.75 0 3.75 0 3.75 0"/>'],
  ["none", "No line — only the fill", '<rect x="3.5" y="5.5" width="14" height="10" fill="currentColor" ' +
    'stroke="none" opacity=".45"/>'],
];

// How the line changes along its length: a pen pressed harder and lighter,
// a wave opening out or dying away.
const DRAW_TAPERS = [
  ["", "Even", '<path d="M3 10.5h15" stroke-width="2.4"/>'],
  ["grow", "Growing", '<path d="M3 10.5 18 7.5v6z" fill="currentColor" stroke="none"/>'],
  ["fade", "Fading", '<path d="M18 10.5 3 7.5v6z" fill="currentColor" stroke="none"/>'],
  ["swell", "Swelling", '<path d="M3 10.5Q10.5 5 18 10.5 10.5 16 3 10.5z" fill="currentColor" stroke="none"/>'],
];

const DRAW_FILLS = [
  ["", "No fill", '<rect x="3.5" y="5.5" width="14" height="10"/>'],
  ["solid", "Colour", '<rect x="3.5" y="5.5" width="14" height="10" fill="currentColor"/>'],
  ["hatched", "Hatched", '<rect x="3.5" y="5.5" width="14" height="10"/><path d="M5 15.5l9-10M10 15.5l7.5-8.3"/>'],
  ["crossed", "Crossed lines", '<rect x="3.5" y="5.5" width="14" height="10"/>' +
    '<path d="M5 15.5l9-10M10 15.5l7.5-8.3M7 5.5l9 10M3.5 9.5l5.4 6"/>'],
  ["dotted", "Dots", '<rect x="3.5" y="5.5" width="14" height="10"/><g fill="currentColor" stroke="none">' +
    '<circle cx="7" cy="8.5" r="1"/><circle cx="11" cy="8.5" r="1"/><circle cx="15" cy="8.5" r="1"/>' +
    '<circle cx="9" cy="12.5" r="1"/><circle cx="13" cy="12.5" r="1"/></g>'],
];

const DRAW_HINTS = {
  select: "Click a drawing to pick it up; the arrows move it, Shift further; Delete takes it away.",
  freehand: "Hold the button down and draw.",
  line: "Drag from one end to the other. Shift keeps it straight, Alt draws it out from the middle.",
  polyline: "Click each corner; double-click or Enter to finish. Shift keeps each side straight.",
  arrow: "Drag from the tail to the point. Shift keeps it straight.",
  arc: "Drag from one end to the other, then move to bend it and click. Shift bends it evenly.",
  rect: "Drag from corner to corner. Shift for a square, Alt to draw it out from the middle.",
  ellipse: "Drag across it. Shift for a circle, Alt to draw it out from the middle.",
  wedge: "Drag from the point to the mouth. Shift keeps it straight; a fill closes it.",
  text: "Click where the words begin and type; Return starts a new line. Click elsewhere to keep them, Esc to give them up. Click words to change them.",
  glasses: "Click over or under the bar where everybody has to look.",
  eraser: "Click a drawing, or hold the button down and rub over several.",
};

const drawIcon = (inner) =>
  `<svg viewBox="0 0 21 21" width="21" height="21" fill="none" stroke="currentColor" ` +
  `stroke-width="1.5" stroke-linejoin="round">${inner}</svg>`;

// The shapes that close on themselves, which are the ones a fill is for, and
// the ones that do not, which are the ones an arrowhead is for.
const drawClosed = (tool) => tool === "rect" || tool === "ellipse";
// And the ones a fill can be given: a wedge is two lines until it is
// filled, and then it is the triangle between them.
const drawFillable = (tool) => drawClosed(tool) || tool === "wedge";
const drawFromMiddle = (tool) => ["rect", "ellipse", "line", "arrow"].includes(tool);

const said = (s) => (typeof t === "function" ? t(s) : s);

function setupScoreDrawing() {
  const panel = $("#draw-tools");
  if (!panel) return;

  const buttons = (box, list, key) => {
    box.insertAdjacentHTML("afterbegin", list
      .map(([v, title, pic]) =>
        `<button type="button" class="pal-item draw-btn" data-${key}="${v}" ` +
        `title="${escapeHTML(said(title))}" aria-label="${escapeHTML(said(title))}">${drawIcon(pic)}</button>`)
      .join(""));
  };
  buttons($("#draw-tool-list"), DRAW_TOOLS, "tool");
  buttons($("#draw-pen-list"), DRAW_PENS, "pen");
  buttons($("#draw-stroke-list"), DRAW_STROKES, "stroke");
  buttons($("#draw-taper-list"), DRAW_TAPERS, "taper");
  buttons($("#draw-fill-list"), DRAW_FILLS, "fill");
  buttons($("#draw-words-list"), DRAW_WORDS, "words");

  try {
    drawView.grid = localStorage.getItem("draw:grid") === "1";
    drawView.rulers = localStorage.getItem("draw:rulers") === "1";
  } catch (_) {
    /* a private window may refuse; the defaults stand */
  }

  // A button pressed while words are being typed leaves them being typed:
  // bold is chosen for the words in the box, not for the next ones.
  panel.addEventListener("mousedown", (e) => {
    if (drawMode.words && e.target.closest && e.target.closest("button[data-words], button[data-pen]")) {
      e.preventDefault();
    }
  });
  panel.addEventListener("click", (e) => {
    const b = e.target.closest ? e.target.closest("button") : null;
    if (!b || b.classList.contains("pal-head")) return;
    if (b.dataset.tool !== undefined) {
      // The tool in hand, picked again, puts the pencil down.
      if (drawMode.on && drawMode.tool === b.dataset.tool) {
        closeDrawTools();
        return;
      }
      // Another tool is the end of what was just drawn: it is put down,
      // so that setting the panel up for the next shape does not change
      // the last one.
      if (drawMode.picked) pickDrawing(null);
      void closeWords(true);
      drawMode.tool = b.dataset.tool;
      drawMode.live = null;
      if (!drawMode.on) openDrawTools();
      drawPreview();
    } else if (b.dataset.stroke !== undefined) {
      drawMode.stroke = b.dataset.stroke;
      void restylePicked({ stroke: drawMode.stroke });
    } else if (b.dataset.taper !== undefined) {
      drawMode.taper = b.dataset.taper;
      void restylePicked({ taper: drawMode.taper });
    } else if (b.dataset.fill !== undefined) {
      drawMode.fill = b.dataset.fill;
      void restylePicked(drawMode.fill
        ? { fill: drawMode.fill, fillColour: drawMode.fillColour }
        : { fill: "" });
    } else if (b.dataset.words !== undefined) {
      const w = b.dataset.words;
      let look;
      if (w === "bold") look = { thick: (drawMode.thick = !drawMode.thick) };
      else if (w === "italic") look = { italic: (drawMode.italic = !drawMode.italic) };
      else look = { align: (drawMode.align = w === "left" ? "" : w) };
      // Words being typed take it there and then; words picked up are
      // given it; otherwise it is how the next ones will be set.
      if (drawMode.words) sizeWords();
      else void restylePicked(look, true);
    } else if (b.dataset.pen === "thin" || b.dataset.pen === "thick") {
      drawMode.thick = b.dataset.pen === "thick";
      if (drawMode.words) sizeWords();
      else void restylePicked({ thick: drawMode.thick });
    } else if (b.dataset.pen === "start") {
      drawMode.arrowStart = !drawMode.arrowStart;
      void restylePicked({ arrowStart: drawMode.arrowStart });
    } else if (b.dataset.pen === "end") {
      drawMode.arrowEnd = !drawMode.arrowEnd;
      void restylePicked({ arrowEnd: drawMode.arrowEnd });
    } else if (b.id === "draw-clear") {
      void clearDrawnBars();
    }
    showDrawTools();
  });
  // Kept as the box moves, and given to the drawing picked up once the
  // choice is made: a colour box sends a colour for every step of the
  // drag, and each one would be an edit to undo.
  $("#draw-colour").addEventListener("input", (e) => (drawMode.colour = e.target.value));
  $("#draw-colour").addEventListener("change", () => {
    void restylePicked({ colour: drawMode.colour.toLowerCase() === "#000000" ? "" : drawMode.colour });
  });
  $("#draw-fill-colour").addEventListener("input", (e) => {
    drawMode.fillColour = e.target.value;
    // Choosing the colour of a fill is asking for one.
    if (!drawMode.fill) {
      drawMode.fill = "solid";
      showDrawTools();
    }
  });
  $("#draw-fill-colour").addEventListener("change", () => {
    void restylePicked({ fill: drawMode.fill || "solid", fillColour: drawMode.fillColour });
  });
  $("#draw-transparency").addEventListener("input", (e) => {
    drawMode.transparency = Number(e.target.value) / 100;
    showDrawTools();
  });
  $("#draw-transparency").addEventListener("change", () => {
    void restylePicked({ transparency: drawMode.transparency });
  });
  // A list opened takes the typing box's place, which keeps what was typed
  // in it; the choice is then given to those words, picked up as they are.
  $("#draw-text-size").addEventListener("change", (e) => {
    drawMode.textSize = Number(e.target.value) || 1.8;
    if (drawMode.words) sizeWords();
    else void restylePicked({ size: drawMode.textSize }, true);
  });
  $("#draw-text-face").addEventListener("change", (e) => {
    drawMode.textFace = e.target.value;
    if (drawMode.words) sizeWords();
    else void restylePicked({ face: drawMode.textFace }, true);
  });
  $("#draw-snap").addEventListener("change", (e) => (drawMode.snap = e.target.checked));
  $("#draw-guides").addEventListener("change", (e) => (drawMode.guides = e.target.checked));

  const wrap = $("#canvas-wrap");
  // Cmd or Ctrl with a click still picks bars up, so the grid can be put
  // over the bars wanted without putting the pencil down.
  const ours = (e) => drawMode.on && !e.ctrlKey && !e.metaKey;
  const swallow = (e) => {
    if (!ours(e) && !drawMode.eat) return;
    if (e.type === "click") drawMode.eat = false;
    e.stopPropagation();
    e.stopImmediatePropagation();
    e.preventDefault();
  };
  wrap.addEventListener("pointerdown", (e) => {
    // With the pencil down a drawing is still there to be picked up: by a
    // click on its own line, and not through a note, which a click there
    // is about.
    if (!drawMode.on) {
      if (e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || state.readOnly) return;
      const id = drawingAt(e, false);
      if (!id) {
        if (drawMode.picked) pickDrawing(null);
        return;
      }
      drawMode.eat = true;
      swallow(e);
      pickDrawing(id);
      return;
    }
    if (!ours(e) || e.button !== 0) return;
    swallow(e);
    void drawDown(e);
  }, true);
  wrap.addEventListener("pointermove", (e) => {
    drawView.pointer = drawPoint(e);
    if (drawView.rulers) laterOverlay();
    // Once a stroke has begun, Cmd or Ctrl is how a point is put off the
    // grid, not a click about bars.
    if (drawMode.on && (ours(e) || drawMode.live)) drawMove(e);
  }, true);
  wrap.addEventListener("pointerup", (e) => {
    if (!drawMode.on || (!ours(e) && !drawMode.live)) return;
    e.stopPropagation();
    e.stopImmediatePropagation();
    e.preventDefault();
    void drawUp(e);
  }, true);
  for (const kind of ["mousedown", "mouseup", "click"]) wrap.addEventListener(kind, swallow, true);
  wrap.addEventListener("dblclick", (e) => {
    if (!ours(e)) return;
    swallow(e);
    if (drawMode.tool === "polyline" && drawMode.live) void finishPolyline();
  }, true);
  wrap.addEventListener("pointerleave", () => {
    drawView.pointer = null;
    showGuides([]);
    if (drawView.rulers) laterOverlay();
  });
  // The grid over the whole score is ruled only where the score can be
  // seen, so it is ruled again as the score moves under it.
  wrap.addEventListener("scroll", () => {
    // The box the words are typed in stands over the page and does not
    // move with it: what was typed is kept before it is left behind.
    if (drawMode.words) void closeWords(true);
    if (drawView.grid || drawView.rulers) laterOverlay();
  }, { passive: true });
  window.addEventListener("resize", () => {
    if (drawView.grid || drawView.rulers) laterOverlay();
  });

  // On the window, so it is heard before the editor's own keys are: Escape
  // here puts the pencil down rather than whatever else Escape does.
  window.addEventListener("keydown", (e) => {
    // Words being typed: every key is theirs. Escape gives them up, Cmd or
    // Ctrl with Return keeps them, and the rest is typing — nothing else
    // in the editor hears it.
    if (drawMode.words && e.target === drawMode.words.box) {
      e.stopImmediatePropagation();
      if (e.key === "Escape") {
        e.preventDefault();
        void closeWords(false);
      } else if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
        e.preventDefault();
        void closeWords(true);
      }
      return;
    }
    // A drawing picked up is what Delete is about, not the note the caret
    // happens to be on.
    if (drawMode.picked && (e.key === "Delete" || e.key === "Backspace") && !typingInField(e)) {
      e.preventDefault();
      e.stopImmediatePropagation();
      void removePicked();
      return;
    }
    // The arrows move it: a quarter of a space, or a whole one with Shift.
    const arrow = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key];
    if (drawMode.picked && arrow && !e.ctrlKey && !e.metaKey && !e.altKey && !typingInField(e)) {
      e.preventDefault();
      e.stopImmediatePropagation();
      const step = e.shiftKey ? 1 : 0.25;
      nudgePicked(arrow[0] * step, arrow[1] * step);
      return;
    }
    if (drawMode.picked && e.key === "Escape" && !drawMode.live) {
      e.preventDefault();
      e.stopImmediatePropagation();
      pickDrawing(null);
      return;
    }
    if (!drawMode.on) return;
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopImmediatePropagation();
      if (drawMode.live) {
        drawMode.live = null;
        drawPreview();
        showGuides([]);
      } else {
        closeDrawTools();
      }
    } else if (e.key === "Enter" && drawMode.tool === "polyline" && drawMode.live) {
      e.preventDefault();
      e.stopImmediatePropagation();
      void finishPolyline();
    }
  }, true);

  showDrawTools();
  markDrawView();
}

function openDrawTools() {
  if (state.readOnly) {
    status("This score is open for reading only");
    return;
  }
  drawMode.on = true;
  const panel = $("#draw-tools");
  setFolded(panel, false);
  panel.scrollIntoView({ block: "nearest" });
  document.body.classList.add("drawing-on");
  showDrawTools();
  drawGrid();
}

function closeDrawTools() {
  void closeWords(true);
  drawMode.on = false;
  drawMode.live = null;
  drawMode.hover = null;
  document.body.classList.remove("drawing-on");
  drawPreview();
  showGuides([]);
  showDrawTools();
  drawGrid();
}

// toggleDrawView turns the grid over the whole score, or the rulers, on or
// off from the View menu.
function toggleDrawView(which) {
  drawView[which] = !drawView[which];
  try {
    localStorage.setItem("draw:" + which, drawView[which] ? "1" : "0");
  } catch (_) {
    /* on for now, if not remembered */
  }
  markDrawView();
  drawGrid();
  drawRulers();
}

function markDrawView() {
  const g = $("#drawgrid-tick");
  const r = $("#rulers-tick");
  if (g) g.textContent = drawView.grid ? "✓" : "";
  if (r) r.textContent = drawView.rulers ? "✓" : "";
}

// showDrawTools marks which of everything is chosen.
function showDrawTools() {
  const panel = $("#draw-tools");
  if (!panel) return;
  const on = (sel, yes) => panel.querySelectorAll(sel).forEach((b) => {
    const pressed = !!yes(b);
    b.classList.toggle("selected", pressed);
    b.setAttribute("aria-pressed", String(pressed));
  });
  on("[data-tool]", (b) => drawMode.on && b.dataset.tool === drawMode.tool);
  on("[data-stroke]", (b) => b.dataset.stroke === drawMode.stroke);
  on("[data-taper]", (b) => b.dataset.taper === drawMode.taper);
  on("[data-fill]", (b) => b.dataset.fill === drawMode.fill);
  on("[data-pen]", (b) => ({
    thin: !drawMode.thick, thick: drawMode.thick,
    start: drawMode.arrowStart, end: drawMode.arrowEnd,
  })[b.dataset.pen]);
  $("#draw-transparency-value").textContent = Math.round(drawMode.transparency * 100) + "%";
  document.body.classList.toggle("erasing", drawMode.on && drawMode.tool === "eraser");
  const placed = !["select", "glasses", "eraser", "freehand", "text"].includes(drawMode.tool);
  on("[data-words]", (b) => ({
    bold: drawMode.thick, italic: drawMode.italic,
    left: !drawMode.align, centre: drawMode.align === "centre", right: drawMode.align === "right",
  })[b.dataset.words]);
  $("#draw-text-size").value = String(drawMode.textSize);
  $("#draw-text-face").value = drawMode.textFace;
  $("#draw-hint").textContent = drawMode.on
    ? said(DRAW_HINTS[drawMode.tool] || "") + (placed ? " " + said("Cmd or Ctrl held puts a point anywhere.") : "")
    : said("Pick a tool to draw on the score.");
}

// Where the pointer is, in staff spaces on the page.
function drawPoint(e) {
  const svg = currentSVG();
  if (!svg) return null;
  const r = svg.getBoundingClientRect();
  return { x: (e.clientX - r.left) / state.zoom, y: (e.clientY - r.top) / state.zoom };
}

// The bars that are music, not the blank one past the end; and allBars,
// that one as well. A drawing belongs to a bar of the music, but the blank
// bar is on the page to be drawn over like any other, and is measured and
// ruled as one — here and in the engraver alike.
const drawBars = () => (state.hits || []).filter((h) => !h.ahead);
const allBars = () => state.hits || [];

// sameRow says two bars are on the same staff of the same system.
const sameRow = (a, b) => a.part === b.part && Math.abs(a.staffTop - b.staffTop) < 0.01;

// barSpan is where a bar runs across the page: from the barline before it
// to its own. The engraver measures a drawing from the same two places —
// see engrave.barX — and the two have to agree or a drawing lands
// somewhere other than where it was drawn.
function barSpan(h) {
  const before = allBars().find((o) => o.measure === h.measure - 1 && sameRow(o, h));
  return before && before.x1 <= h.x0 ? [before.x1, h.x1] : [h.x0, h.x1];
}

// drawBarAt is the bar a point is in: the one it is across from, on the
// nearest staff. Asked for a bar to hang a drawing on, the blank bar past
// the end gives way to the last bar of music before it.
function drawBarAt(p, music = false) {
  if (!p) return null;
  let best = null;
  let bestD = Infinity;
  for (const h of allBars()) {
    const [a, b] = barSpan(h);
    if (p.x < a || p.x > b) continue;
    const bottom = h.staffTop + staffHeightOf(h);
    const d = p.y < h.staffTop ? h.staffTop - p.y : Math.max(0, p.y - bottom);
    if (d < bestD) {
      best = h;
      bestD = d;
    }
  }
  if (best && best.ahead && music) {
    return drawBars().find((o) => o.measure === best.measure - 1 && sameRow(o, best)) || null;
  }
  return best;
}

// rowStart is where the music of a bar's row begins: the start of the first
// bar on that staff of that system. Left of it are the clef, the bracket
// and the staff's name — the margin.
function rowStart(h) {
  let first = h;
  for (const o of allBars()) {
    if (sameRow(o, h) && o.x0 < first.x0) first = o;
  }
  return { first, x: barSpan(first)[0] };
}

// marginBarAt is the bar a drawing begun in the margin belongs to: the
// first bar of the staff the point is beside, on the nearest staff. Null
// where the point is not left of any staff's music.
//
// A drawing could only be begun over a bar, so the room beside the staves
// — where a box round a word to the player goes, with an arrow to the
// staff it is about — could be drawn into from a bar and never started in.
function marginBarAt(p) {
  if (!p) return null;
  let best = null;
  let bestD = Infinity;
  const seen = new Set();
  for (const h of drawBars()) {
    const key = h.part + ":" + h.staffTop.toFixed(2);
    if (seen.has(key)) continue;
    seen.add(key);
    const { first, x } = rowStart(h);
    if (first.ahead || p.x >= x) continue;
    const bottom = first.staffTop + staffHeightOf(first);
    const d = p.y < first.staffTop ? first.staffTop - p.y : Math.max(0, p.y - bottom);
    if (d < bestD) {
      best = first;
      bestD = d;
    }
  }
  return best;
}

// toMargin turns a point on the page into one measured from where the
// staff's lines begin: across in staff spaces, as a drawing in the margin
// is kept. See model.Drawing.Margin.
function toMargin(home, p) {
  return { x: p.x - (home.staffLeft || 0), y: p.y - home.staffTop };
}

// toBars turns a point on the page into one measured from the bar the
// drawing belongs to.
function toBars(home, p) {
  const row = allBars().filter((h) => sameRow(h, home)).sort((a, b) => a.measure - b.measure);
  const [ha, hb] = barSpan(home);
  const width = hb - ha || 1;
  for (const h of row) {
    const [a, b] = barSpan(h);
    if (p.x >= a && p.x <= b) {
      return { x: h.measure - home.measure + (p.x - a) / ((b - a) || 1), y: p.y - home.staffTop };
    }
  }
  const first = row[0];
  const last = row[row.length - 1];
  if (last && p.x > last.x1) {
    return { x: last.measure - home.measure + 1 + (p.x - last.x1) / width, y: p.y - home.staffTop };
  }
  if (first) {
    const [a] = barSpan(first);
    return { x: first.measure - home.measure + (p.x - a) / width, y: p.y - home.staffTop };
  }
  return { x: (p.x - ha) / width, y: p.y - home.staffTop };
}

// gridPoint is the nearest place on the grid: the nearest half beat across
// and the nearest half space down.
function gridPoint(p, home) {
  const over = drawBarAt(p);
  // In the margin there are no beats to be on: half a space each way,
  // counted from where the staff's lines begin.
  if (!over && home && p.x < rowStart(home).x) {
    const left = home.staffLeft || 0;
    return {
      x: left + Math.round((p.x - left) * 2) / 2,
      y: home.staffTop + Math.round((p.y - home.staffTop) * 2) / 2,
    };
  }
  const h = over || home;
  if (!h) return p;
  const [a, b] = barSpan(h);
  const n = Math.max(1, h.beats || 4) * 2;
  const frac = Math.round(((p.x - a) / ((b - a) || 1)) * n) / n;
  return { x: a + frac * (b - a), y: h.staffTop + Math.round((p.y - h.staffTop) * 2) / 2 };
}

// alignmentTargets is everything a point can come into line with: across,
// the middle of every notehead, every barline, the edges and middles of
// what is already drawn; down, every staff line, every notehead and the
// same edges and middles. Gathered once for each time the score is drawn.
function alignmentTargets() {
  if (drawMode.targets) return drawMode.targets;
  const xs = [];
  const ys = [];
  for (const h of drawBars()) {
    const [a, b] = barSpan(h);
    const top = h.staffTop;
    const bottom = top + staffHeightOf(h);
    xs.push({ v: a, y: top, y2: bottom }, { v: b, y: top, y2: bottom });
    for (let y = top; y <= bottom + 1e-6; y += 1) ys.push({ v: y, x: a, x2: b });
    for (const el of h.elements || []) {
      const cx = el.x + (el.width || 1.2) / 2;
      xs.push({ v: cx, y: el.y, y2: el.y2 ?? el.y });
      ys.push({ v: el.y, x: cx, x2: cx });
    }
  }
  const svg = currentSVG();
  const z = state.zoom;
  for (const path of svg ? svg.querySelectorAll("path.drawn[data-drawing]") : []) {
    const pts = [...(path.getAttribute("d") || "").matchAll(/[ML]\s*(-?[\d.]+)[ ,](-?[\d.]+)/g)]
      .map((m) => ({ x: Number(m[1]) / z, y: Number(m[2]) / z }));
    if (!pts.length) continue;
    const xs0 = pts.map((p) => p.x);
    const ys0 = pts.map((p) => p.y);
    const [x0, x1, y0, y1] = [Math.min(...xs0), Math.max(...xs0), Math.min(...ys0), Math.max(...ys0)];
    for (const v of [x0, x1, (x0 + x1) / 2]) xs.push({ v, y: y0, y2: y1 });
    for (const v of [y0, y1, (y0 + y1) / 2]) ys.push({ v, x: x0, x2: x1 });
    for (const p of [pts[0], pts[pts.length - 1]]) {
      xs.push({ v: p.x, y: p.y, y2: p.y });
      ys.push({ v: p.y, x: p.x, x2: p.x });
    }
  }
  drawMode.targets = { xs, ys };
  return drawMode.targets;
}

// alignTo finds what a point is nearly in line with, across and down,
// within a few pixels on the screen and the same stretch of music.
function alignTo(p, also) {
  const tol = 6 / state.zoom;
  const { xs, ys } = alignmentTargets();
  const near = 30;
  let gx = null;
  let gy = null;
  for (const c of xs.concat((also || []).map((q) => ({ v: q.x, y: q.y, y2: q.y })))) {
    const d = Math.abs(c.v - p.x);
    if (d > tol || Math.abs(c.y - p.y) > near) continue;
    if (!gx || d < gx.d) gx = { ...c, d };
  }
  for (const c of ys.concat((also || []).map((q) => ({ v: q.y, x: q.x, x2: q.x })))) {
    const d = Math.abs(c.v - p.y);
    if (d > tol || Math.abs(c.x - p.x) > near * 2) continue;
    if (!gy || d < gy.d) gy = { ...c, d };
  }
  return { gx, gy };
}

// placePoint is where a point the pointer is at goes: into line with
// something it is nearly in line with, otherwise onto the grid — unless Cmd
// or Ctrl is held, or the tool is the freehand pencil, which goes where the
// hand goes. It shows the guides it lined up on.
function placePoint(raw, e, home, also) {
  if (e.ctrlKey || e.metaKey || drawMode.tool === "freehand") {
    showGuides([]);
    return { ...raw };
  }
  const g = drawMode.snap ? gridPoint(raw, home) : raw;
  const p = { ...g };
  const lines = [];
  if (drawMode.guides) {
    const { gx, gy } = alignTo(raw, also);
    if (gx) p.x = gx.v;
    if (gy) p.y = gy.v;
    if (gx) lines.push({ x1: gx.v, y1: Math.min(gx.y, p.y) - 1, x2: gx.v, y2: Math.max(gx.y2 ?? gx.y, p.y) + 1 });
    if (gy) lines.push({ x1: Math.min(gy.x, p.x) - 1, y1: gy.v, x2: Math.max(gy.x2 ?? gy.x, p.x) + 1, y2: gy.v });
  }
  showGuides(lines, p);
  return p;
}

// constrain keeps a point that has Shift held straight from the one it
// is drawn from: along the nearest of every 45°, or square from it for a
// rectangle or an ellipse.
function constrain(a, b, e) {
  if (!e.shiftKey || !a) return b;
  const dx = b.x - a.x;
  const dy = b.y - a.y;
  if (drawClosed(drawMode.tool)) {
    const s = Math.max(Math.abs(dx), Math.abs(dy));
    return { x: a.x + (dx < 0 ? -s : s), y: a.y + (dy < 0 ? -s : s) };
  }
  const ang = Math.round(Math.atan2(dy, dx) / (Math.PI / 4)) * (Math.PI / 4);
  const ux = Math.cos(ang);
  const uy = Math.sin(ang);
  const t = dx * ux + dy * uy;
  return { x: a.x + ux * t, y: a.y + uy * t };
}

async function drawDown(e) {
  const raw = drawPoint(e);
  if (!raw) return;
  const tool = drawMode.tool;

  if (tool === "select") {
    pickDrawing(drawingAt(e, true));
    return;
  }
  if (tool === "eraser") {
    drawMode.erasing = true;
    await eraseUnder(e);
    return;
  }
  if (tool === "glasses") {
    await putGlasses(raw);
    return;
  }
  if (tool === "text") {
    // A click with words being typed keeps them, and is not also the
    // start of the next ones.
    if (drawMode.words) {
      await closeWords(true);
      return;
    }
    await openWords(e, raw);
    return;
  }

  const live = drawMode.live;
  // The click that settles an arc's bend, or adds a corner to joined lines.
  if (live && live.bending) {
    await commitDrawing();
    return;
  }
  if (live && tool === "polyline") {
    live.points.push({ ...live.points[live.points.length - 1] });
    drawPreview();
    return;
  }

  // Over a bar, or in the margin beside a staff: see marginBarAt.
  const beside = drawBarAt(raw, true) ? null : marginBarAt(raw);
  const home = beside || drawBarAt(raw, true);
  if (!home) {
    status("Start a drawing over a bar, or beside a staff");
    return;
  }
  // Drawing the next one puts the last one down.
  if (drawMode.picked) pickDrawing(null);
  const p = placePoint(raw, e, home);
  drawMode.live = { home, margin: !!beside, points: [p, { ...p }], down: true, centre: false };
  drawMode.hover = home;
  drawGrid();
  drawPreview();
}

function drawMove(e) {
  const raw = drawPoint(e);
  if (!raw) return;
  const live = drawMode.live;
  if (drawMode.tool === "eraser") {
    if (drawMode.erasing && e.buttons & 1) void eraseUnder(e);
    return;
  }
  if (!live) {
    const h = drawBarAt(raw);
    if (h !== drawMode.hover) {
      drawMode.hover = h;
      drawGrid();
    }
    // Where a press would start, lined up already.
    if (!["glasses", "select", "eraser"].includes(drawMode.tool)) placePoint(raw, e, h);
    return;
  }
  const pts = live.points;
  if (live.bending) {
    let m = placePoint(raw, e, live.home);
    if (e.shiftKey) {
      // The same bend on both sides: the middle on the line square to
      // the arc's chord, through its middle.
      const [a, b] = [pts[0], pts[1]];
      const c = { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 };
      const l = Math.hypot(b.x - a.x, b.y - a.y) || 1;
      const n = { x: -(b.y - a.y) / l, y: (b.x - a.x) / l };
      const t = (m.x - c.x) * n.x + (m.y - c.y) * n.y;
      m = { x: c.x + n.x * t, y: c.y + n.y * t };
    }
    live.mid = m;
  } else if (drawMode.tool === "freehand") {
    if (!live.down) return;
    const last = pts[pts.length - 1];
    if (Math.hypot(raw.x - last.x, raw.y - last.y) < 0.12) return;
    pts.push(raw);
  } else if (live.down || drawMode.tool === "polyline") {
    const from = pts[pts.length - 2];
    const p = placePoint(raw, e, live.home, pts.slice(0, -1));
    pts[pts.length - 1] = constrain(from, p, e);
    live.centre = e.altKey && drawFromMiddle(drawMode.tool);
  }
  drawPreview();
}

async function drawUp(e) {
  drawMode.erasing = false;
  const live = drawMode.live;
  if (!live || !live.down) return;
  live.down = false;
  const tool = drawMode.tool;
  if (tool === "polyline") return;
  const pts = livePoints(live);
  const [a, b] = [pts[0], pts[pts.length - 1]];
  const far = Math.hypot(b.x - a.x, b.y - a.y);
  if (tool === "freehand" ? pts.length < 2 : far < 0.25) {
    drawMode.live = null;
    drawPreview();
    return;
  }
  if (tool === "arc") {
    // Bent up by a quarter of its length to begin with, which is what an
    // arc over a phrase looks like; the pointer bends it from there.
    live.points = [a, b];
    live.bending = true;
    live.mid = { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 - far / 4 };
    drawPreview();
    return;
  }
  showGuides([]);
  await commitDrawing();
}

// livePoints is what is being drawn, with a shape drawn out from its
// middle turned into the two corners it stands for.
function livePoints(live) {
  const pts = live.points;
  if (live.centre && drawFromMiddle(drawMode.tool) && pts.length >= 2) {
    const a = pts[0];
    const b = pts[pts.length - 1];
    return [{ x: 2 * a.x - b.x, y: 2 * a.y - b.y }, b];
  }
  return pts;
}

async function finishPolyline() {
  const live = drawMode.live;
  if (!live) return;
  // A double click lands two corners on top of each other at the end.
  const pts = [];
  for (const p of live.points) {
    const q = pts[pts.length - 1];
    if (!q || Math.hypot(p.x - q.x, p.y - q.y) > 0.05) pts.push(p);
  }
  if (pts.length < 2) {
    drawMode.live = null;
    drawPreview();
    return;
  }
  live.points = pts;
  showGuides([]);
  await commitDrawing();
}

// drawingOf is what is being drawn as the score keeps it.
function drawingOf(live) {
  const tool = drawMode.tool;
  const pts = livePoints(live);
  let points = pts;
  if (tool === "arc") points = [pts[0], live.mid, pts[pts.length - 1]];
  if (["line", "arrow", "rect", "ellipse", "wedge"].includes(tool)) points = [pts[0], pts[pts.length - 1]];
  const d = {
    shape: tool === "arrow" ? "line" : tool,
    points: points.map((p) => {
      const q = live.margin ? toMargin(live.home, p) : toBars(live.home, p);
      return { x: Math.round(q.x * 10000) / 10000, y: Math.round(q.y * 1000) / 1000 };
    }),
  };
  if (live.margin) d.margin = true;
  if (drawMode.stroke) d.stroke = drawMode.stroke;
  if (drawMode.taper && !drawClosed(tool)) d.taper = drawMode.taper;
  if (drawMode.thick) d.thick = true;
  if (drawMode.colour && drawMode.colour.toLowerCase() !== "#000000") d.colour = drawMode.colour;
  if (drawFillable(tool) && drawMode.fill) {
    d.fill = drawMode.fill;
    d.fillColour = drawMode.fillColour;
    if (drawMode.transparency > 0) d.transparency = drawMode.transparency;
  }
  if (!drawFillable(tool)) {
    if (drawMode.arrowStart) d.arrowStart = true;
    if (drawMode.arrowEnd || tool === "arrow") d.arrowEnd = true;
  }
  return d;
}

async function commitDrawing() {
  const live = drawMode.live;
  drawMode.live = null;
  if (!live) return;
  showGuides([]);
  const d = drawingOf(live);
  const q = new URLSearchParams({ op: "add", part: String(live.home.part), measure: String(live.home.measure) });
  const res = await fetch("/api/drawing?" + q.toString(), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(d),
  });
  if (!res.ok) {
    tellRefusal("Could not draw: " + (await res.text()).trim());
    drawPreview();
    return;
  }
  const { index } = await res.json();
  await refreshScore();
  // What was just drawn stays picked up, as it does in any drawing
  // program, so the fill or the colour chosen next is given to it: drawn
  // with no fill and then given a yellow one, the shape stayed empty and
  // the yellow waited for the next shape instead. The panel already shows
  // its look, being what it was drawn with.
  pickDrawing(`${live.home.part}:${live.home.measure}:${index}`, false);
}

// Words: a drawing that is text, typed on the page where it is to stand.
//
// Typed in a box put over the page at the place clicked, in the face and at
// the size the words will be drawn in, so what is typed is seen as it will
// be. The box is not part of the page: it is fixed over the window, because
// everything under the pencil is the pencil's and a click inside a box that
// was part of the page would be taken for the start of a drawing.

// isWords says the drawing so named is words, by how it is on the page.
function isWords(id) {
  const svg = currentSVG();
  return !!(svg && svg.querySelector(`text[data-drawing="${CSS.escape(id)}"]`));
}

// The faces words may be set in, as a page asks a browser for them: the
// score's serif, and the two the engraver knows the widths of besides.
const WORD_FACES = {
  "": '"Times New Roman", Times, "Liberation Serif", serif',
  sans: 'Helvetica, Arial, "Liberation Sans", sans-serif',
  mono: '"Courier New", Courier, "Liberation Mono", monospace',
};

// wordsLook sets the panel to how words already there are set.
function wordsLook(d) {
  drawMode.textSize = d.size || 1.8;
  drawMode.textFace = d.face || "";
  drawMode.italic = !!d.italic;
  drawMode.align = d.align || "";
}

// wordsStyle is how the words are to be set, as a drawing says it.
function wordsStyle() {
  return {
    size: drawMode.textSize,
    face: drawMode.textFace,
    italic: drawMode.italic,
    align: drawMode.align,
    thick: drawMode.thick,
    colour: drawMode.colour && drawMode.colour.toLowerCase() !== "#000000" ? drawMode.colour : "",
  };
}

// Resolved once the words last typed have been kept or given up.
let wordsKept = Promise.resolve();

// sizeWords sets the box to the size and the look the words will have.
function sizeWords() {
  const w = drawMode.words;
  if (!w) return;
  const px = drawMode.textSize * state.zoom;
  w.box.style.fontSize = px + "px";
  w.box.style.lineHeight = px * 1.2 + "px";
  w.box.style.fontWeight = drawMode.thick ? "bold" : "normal";
  w.box.style.fontStyle = drawMode.italic ? "italic" : "normal";
  w.box.style.fontFamily = WORD_FACES[drawMode.textFace] || WORD_FACES[""];
  w.box.style.textAlign = drawMode.align === "centre" ? "center" : drawMode.align || "left";
  w.box.style.color = drawMode.colour;
  // As wide and as tall as what is in it, and a little over to type into.
  const lines = w.box.value.split("\n");
  w.box.rows = Math.max(1, lines.length);
  w.box.cols = Math.max(8, ...lines.map((l) => l.length + 2));
}

// openWords begins typing at the place clicked: the words already there, if
// the click was on some, and new ones otherwise.
async function openWords(e, raw) {
  let at = { x: e.clientX, y: e.clientY };
  let was = null;
  let home = null;
  let margin = false;
  let point = null;
  const id = drawingAt(e, true);
  if (id && isWords(id)) {
    const [part, measure, index] = id.split(":");
    const res = await fetch("/api/drawing?" + new URLSearchParams({ op: "get", part, measure, index }));
    if (!res.ok) return;
    was = { id, ...(await res.json()) };
    // Typed over where they stand: the corner of the box that is theirs.
    const area = currentSVG().querySelector(`path.drawn-hit[data-drawing="${CSS.escape(id)}"]`);
    if (area) {
      const r = area.getBoundingClientRect();
      at = { x: r.left, y: r.top };
    }
    pickDrawing(id, false);
    wordsLook(was);
    drawMode.thick = !!was.thick;
    drawMode.colour = was.colour || "#000000";
    $("#draw-colour").value = expandColour(drawMode.colour);
    showDrawTools();
  } else {
    // Over a bar, or in the margin beside a staff: see marginBarAt.
    const beside = drawBarAt(raw, true) ? null : marginBarAt(raw);
    home = beside || drawBarAt(raw, true);
    if (!home) {
      status("Start a drawing over a bar, or beside a staff");
      return;
    }
    margin = !!beside;
    if (drawMode.picked) pickDrawing(null);
    point = placePoint(raw, e, home);
    showGuides([]);
    const r = currentSVG().getBoundingClientRect();
    at = { x: r.left + point.x * state.zoom, y: r.top + point.y * state.zoom };
  }
  const box = document.createElement("textarea");
  box.className = "draw-words";
  box.spellcheck = false;
  box.wrap = "off";
  box.value = was ? was.text || "" : "";
  box.style.left = at.x + "px";
  box.style.top = at.y + "px";
  document.body.appendChild(box);
  drawMode.words = { box, was, home, margin, point };
  sizeWords();
  box.addEventListener("input", sizeWords);
  // Leaving the box any other way — a click on the panel, on a menu —
  // keeps what was typed too.
  box.addEventListener("blur", () => {
    if (drawMode.words && drawMode.words.box === box) void closeWords(true);
  });
  box.focus();
  box.select();
}

// closeWords puts the box away, and keeps the words typed in it unless
// they are being given up.
function closeWords(keep) {
  const w = drawMode.words;
  if (!w) return wordsKept;
  drawMode.words = null;
  wordsKept = keepWords(w, keep).catch(() => {});
  return wordsKept;
}

async function keepWords(w, keep) {
  const text = w.box.value.replace(/\s+$/, "");
  w.box.remove();
  if (!keep) return;
  // Words that are already there, changed: emptied, they are taken away.
  if (w.was) {
    const [part, measure, index] = w.was.id.split(":");
    if (!text.trim()) {
      pickDrawing(w.was.id, false);
      await removePicked();
      return;
    }
    const now = { text, ...wordsStyle() };
    const same = Object.entries(now).every(([k, v]) =>
      (w.was[k] || (k === "size" ? 1.8 : typeof v === "boolean" ? false : "")) === v);
    if (same) return;
    const q = new URLSearchParams({ op: "style", part, measure, index });
    const res = await fetch("/api/drawing?" + q.toString(), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(now),
    });
    if (!res.ok) {
      tellRefusal("Could not change the words: " + (await res.text()).trim());
      return;
    }
    await refreshScore();
    pickDrawing(w.was.id, false);
    return;
  }
  if (!text.trim()) return;
  const q0 = w.margin ? toMargin(w.home, w.point) : toBars(w.home, w.point);
  const d = {
    shape: "text",
    text,
    points: [{ x: Math.round(q0.x * 10000) / 10000, y: Math.round(q0.y * 1000) / 1000 }],
  };
  // Only what is not the usual, as every other drawing is kept.
  for (const [k, v] of Object.entries(wordsStyle())) if (v) d[k] = v;
  if (w.margin) d.margin = true;
  const q = new URLSearchParams({ op: "add", part: String(w.home.part), measure: String(w.home.measure) });
  const res = await fetch("/api/drawing?" + q.toString(), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(d),
  });
  if (!res.ok) {
    tellRefusal("Could not write that: " + (await res.text()).trim());
    return;
  }
  const { index } = await res.json();
  await refreshScore();
  pickDrawing(`${w.home.part}:${w.home.measure}:${index}`, false);
}

// drawingAt is the drawing under the pointer, by its name, or null.
//
// Looked for among everything under the pointer, not only what is on top:
// a glyph of the music is hit-tested as the whole square of its type, far
// larger than its ink, so a line drawn through a bar has notes "over" it
// nearly everywhere. Through anything with the pencil in hand; without it,
// only until something that is music is met — a note, a mark on one, a
// symbol — because a click there is about that.
function drawingAt(e, through) {
  if (!through) {
    // A note is where its notehead is, which the editor knows; the box a
    // glyph is hit-tested by is the whole square of its type, and stands
    // over a line drawn well clear of the note.
    const p = drawPoint(e);
    const h = p && hitAt(p.x, p.y);
    if (h && elementAt(h, p.x, p.y)) return null;
  }
  for (const el of document.elementsFromPoint(e.clientX, e.clientY)) {
    if (!el.closest) continue;
    const d = el.closest("[data-drawing]");
    // A fill lies under whole bars, and a click in a shaded bar is about
    // the bar; only the outline is the drawing's, unless the pencil is in
    // hand.
    if (d && (through || !d.classList.contains("fill"))) return d.dataset.drawing;
    if (!through && symbolUnder(el)) return null;
  }
  return null;
}

// pickDrawing picks a drawing up, or puts down the one that was.
function pickDrawing(id, readLook = true) {
  if (drawNudge.id && drawNudge.id !== id) void flushNudge();
  drawMode.picked = id || null;
  showPicked();
  if (!id) return;
  status(said("Drawing picked up: the arrows move it, Delete takes it away, Esc puts it down"));
  if (readLook) void showLookOf(id);
}

// showLookOf sets the panel to how the drawing picked up is drawn, so what
// it shows is what there is, and changing it changes that.
async function showLookOf(id) {
  const [part, measure, index] = id.split(":");
  const q = new URLSearchParams({ op: "get", part, measure, index });
  const res = await fetch("/api/drawing?" + q.toString());
  if (!res.ok || drawMode.picked !== id) return;
  const d = await res.json();
  drawMode.stroke = d.stroke || "";
  drawMode.taper = d.taper || "";
  drawMode.thick = !!d.thick;
  drawMode.arrowStart = !!d.arrowStart;
  drawMode.arrowEnd = !!d.arrowEnd;
  drawMode.colour = d.colour || "#000000";
  drawMode.fill = d.fill || "";
  if (d.fillColour) drawMode.fillColour = d.fillColour;
  drawMode.transparency = d.transparency || 0;
  if (d.shape === "text") wordsLook(d);
  $("#draw-colour").value = expandColour(drawMode.colour);
  $("#draw-fill-colour").value = expandColour(drawMode.fillColour);
  $("#draw-transparency").value = String(Math.round(drawMode.transparency * 100));
  showDrawTools();
}

// A colour box only takes the six-digit form.
function expandColour(c) {
  const m = /^#([0-9a-f])([0-9a-f])([0-9a-f])$/i.exec(c || "");
  return m ? `#${m[1]}${m[1]}${m[2]}${m[2]}${m[3]}${m[3]}` : c || "#000000";
}

// restylePicked gives the drawing picked up the look just chosen in the
// panel.
async function restylePicked(look, wordsOnly = false) {
  // Words just typed are picked up once they are kept, which takes a
  // moment: a choice made straight after is for them.
  await wordsKept;
  const id = drawMode.picked;
  if (!id) return;
  // What only words have is not given to a line or a box picked up.
  if (wordsOnly && !isWords(id)) return;
  const [part, measure, index] = id.split(":");
  const q = new URLSearchParams({ op: "style", part, measure, index });
  const res = await fetch("/api/drawing?" + q.toString(), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(look),
  });
  if (!res.ok) {
    tellRefusal("Could not change it: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
}

// showPicked draws the box round the drawing picked up.
function showPicked() {
  const g = overlayLayer("draw-picked");
  if (!g) return;
  const id = drawMode.picked;
  const svg = currentSVG();
  const parts = id && svg ? [...svg.querySelectorAll(`[data-drawing="${CSS.escape(id)}"]`)] : [];
  if (id && !parts.length) drawMode.picked = null;
  if (!parts.length) {
    g.innerHTML = "";
    return;
  }
  let [x0, y0, x1, y1] = [Infinity, Infinity, -Infinity, -Infinity];
  for (const el of parts) {
    if (el.classList.contains("drawn-hit")) continue;
    const b = el.getBBox();
    x0 = Math.min(x0, b.x);
    y0 = Math.min(y0, b.y);
    x1 = Math.max(x1, b.x + b.width);
    y1 = Math.max(y1, b.y + b.height);
  }
  const pad = 4;
  // Moved by the arrows and not yet written down: drawn where it is going.
  if (drawNudge.id === id) {
    const z = state.zoom;
    x0 += drawNudge.dx * z;
    x1 += drawNudge.dx * z;
    y0 += drawNudge.dy * z;
    y1 += drawNudge.dy * z;
  }
  g.innerHTML = `<rect class="picked-box" x="${x0 - pad}" y="${y0 - pad}" ` +
    `width="${x1 - x0 + 2 * pad}" height="${y1 - y0 + 2 * pad}" rx="3"/>`;
}

// Moving a drawing with the arrow keys.
//
// Each press moves it on the page at once, and the move is written to the
// score when the keys stop: a press is an edit, and twenty presses to put a
// circle where it belongs would be twenty edits to undo and twenty times
// the score engraved while the key is held. So the presses are added up,
// shown as a shift of what is already drawn, and sent as one.
const drawNudge = { id: null, dx: 0, dy: 0, timer: 0 };

// nudgePicked moves the drawing picked up so many staff spaces across and
// down.
function nudgePicked(dx, dy) {
  const id = drawMode.picked;
  if (drawNudge.id !== id) {
    void flushNudge();
    drawNudge.id = id;
  }
  drawNudge.dx += dx;
  drawNudge.dy += dy;
  const z = state.zoom;
  const svg = currentSVG();
  for (const el of svg ? svg.querySelectorAll(`[data-drawing="${CSS.escape(id)}"]`) : []) {
    el.setAttribute("transform", `translate(${drawNudge.dx * z},${drawNudge.dy * z})`);
  }
  showPicked();
  clearTimeout(drawNudge.timer);
  drawNudge.timer = setTimeout(() => void flushNudge(), 350);
}

// flushNudge writes the move the arrows have made into the score.
async function flushNudge() {
  clearTimeout(drawNudge.timer);
  const { id, dx, dy } = drawNudge;
  drawNudge.id = null;
  drawNudge.dx = drawNudge.dy = 0;
  if (!id || (!dx && !dy)) return;
  const [part, measure, index] = id.split(":");
  // Across in bars, as a drawing is kept: so many spaces is so much of the
  // bar it belongs to.
  const home = drawBars().find((h) => h.part === Number(part) && h.measure === Number(measure));
  const [a, b] = home ? barSpan(home) : [0, 1];
  const q = new URLSearchParams({
    op: "move", part, measure, index,
    dx: String(Math.round((dx / ((b - a) || 1)) * 1e5) / 1e5),
    dy: String(dy),
    // And in spaces, which is how one drawn in the margin is kept: the
    // server knows which it is.
    spaces: String(dx),
  });
  const res = await fetch("/api/drawing?" + q.toString(), { method: "POST" });
  if (!res.ok) tellRefusal("Could not move it: " + (await res.text()).trim());
  await refreshScore();
}

// removePicked takes the drawing picked up away.
async function removePicked() {
  const id = drawMode.picked;
  if (!id) return;
  // A move still on its way is moot.
  if (drawNudge.id === id) {
    clearTimeout(drawNudge.timer);
    drawNudge.id = null;
    drawNudge.dx = drawNudge.dy = 0;
  }
  drawMode.picked = null;
  const [part, measure, index] = id.split(":");
  const q = new URLSearchParams({ op: "remove", part, measure, index });
  const res = await fetch("/api/drawing?" + q.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not take it away: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status(said("Drawing taken away"));
}

// typingInField says a key is going into a box being typed in, where
// Delete means a letter and not a drawing.
function typingInField(e) {
  const t = e.target;
  return !!(t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName)));
}

// eraseUnder takes away the drawing under the pointer, if there is one.
async function eraseUnder(e) {
  const id = drawingAt(e, true);
  if (!id || drawMode.busy) return;
  if (id === drawMode.picked) drawMode.picked = null;
  const [part, measure, index] = id.split(":");
  drawMode.busy = true;
  try {
    const q = new URLSearchParams({ op: "remove", part, measure, index });
    const res = await fetch("/api/drawing?" + q.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not rub it out: " + (await res.text()).trim());
      return;
    }
    await refreshScore();
  } finally {
    drawMode.busy = false;
  }
}

// putGlasses writes the glasses over the bar clicked, or under it when the
// click was below the middle of the staff.
async function putGlasses(p) {
  const hit = drawBarAt(p, true);
  if (!hit) {
    status("Click over the bar the glasses are for");
    return;
  }
  const below = p.y > hit.staffTop + staffHeightOf(hit) / 2;
  const q = new URLSearchParams({
    name: "glasses",
    part: String(hit.part),
    measure: String(hit.measure),
    at: String(insertIndex(hit, p.x, 0)),
    placement: below ? "below" : "above",
  });
  // In the first line of music, which is the one the place was counted in.
  withVoice(q, 0);
  const res = await fetch("/api/insertsymbol?" + q.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not put the glasses there: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status("Glasses over bar " + barNumberOf(hit.measure));
}

async function clearDrawnBars() {
  const bars = selectedBars(state.selection);
  if (!bars.length) {
    status("Pick up the bars to clear first: Ctrl-click them, or click the band over one");
    return;
  }
  const q = new URLSearchParams({ op: "clear", bars: bars.map((b) => `${b.part}:${b.measure}`).join(",") });
  const res = await fetch("/api/drawing?" + q.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not clear: " + (await res.text()).trim());
    return;
  }
  const n = (await res.json()).removed || 0;
  await refreshScore();
  status(n ? `Took ${n} drawing${n === 1 ? "" : "s"} away` : "There was nothing drawn on those bars");
}

// drawRefreshed is told the score has been drawn afresh: what was laid
// over the old drawing went with it, and what lines up with what may have
// moved.
function drawRefreshed() {
  drawMode.targets = null;
  showPicked();
  if (drawMode.on || drawView.grid) drawGrid();
  if (drawView.rulers) drawRulers();
}

// overlayLayer is a group over the score for the grid, the guides and the
// drawing in progress, made again when the score has been drawn afresh.
function overlayLayer(name) {
  const svg = currentSVG();
  if (!svg) return null;
  const NS = "http://www.w3.org/2000/svg";
  let top = svg.querySelector(".draw-overlay");
  if (!top) {
    top = document.createElementNS(NS, "g");
    top.setAttribute("class", "draw-overlay");
    svg.appendChild(top);
  }
  let g = top.querySelector("." + name);
  if (!g) {
    g = document.createElementNS(NS, "g");
    g.setAttribute("class", name);
    // The grid under everything else laid over the score.
    if (name === "draw-grid") top.insertBefore(g, top.firstChild);
    else top.appendChild(g);
  }
  return g;
}

// laterOverlay redraws the grid and the rulers at the next frame, once
// however many times it is asked before then.
let drawFrame = 0;
function laterOverlay() {
  if (drawFrame) return;
  drawFrame = requestAnimationFrame(() => {
    drawFrame = 0;
    if (drawView.grid) drawGrid();
    drawRulers();
  });
}

// visibleBox is the part of the score that can be seen, in staff spaces.
function visibleBox() {
  const svg = currentSVG();
  const wrap = $("#canvas-wrap");
  if (!svg || !wrap) return null;
  const r = svg.getBoundingClientRect();
  const w = wrap.getBoundingClientRect();
  const z = state.zoom;
  return { x0: (w.left - r.left) / z, x1: (w.right - r.left) / z, y0: (w.top - r.top) / z, y1: (w.bottom - r.top) / z };
}

// drawGrid rules the bars being worked on: every bar that can be seen when
// the grid is on from the View menu, otherwise the bars picked up, or the
// one being drawn on, or the one under the pointer.
function drawGrid() {
  const g = overlayLayer("draw-grid");
  if (!g) return;
  let bars = [];
  if (drawView.grid) {
    const v = visibleBox();
    bars = allBars().filter((h) => v && h.x1 >= v.x0 && h.x0 <= v.x1 &&
      h.staffTop + staffHeightOf(h) + 6 >= v.y0 && h.staffTop - 6 <= v.y1);
  } else if (drawMode.on) {
    const picked = selectedBars(state.selection);
    bars = allBars().filter((h) => picked.some((b) => b.part === h.part && b.measure === h.measure));
    if (!bars.length && drawMode.live) bars = [drawMode.live.home];
    if (!bars.length && drawMode.hover) bars = [drawMode.hover];
  }
  const z = state.zoom;
  const out = [];
  for (const h of bars) {
    const [a, b] = barSpan(h);
    const top = h.staffTop - 6;
    const bottom = h.staffTop + staffHeightOf(h) + 6;
    const n = Math.max(1, h.beats || 4) * 2;
    out.push(`<rect class="cell" x="${a * z}" y="${top * z}" width="${(b - a) * z}" height="${(bottom - top) * z}"/>`);
    for (let i = 0; i <= n; i++) {
      const x = (a + ((b - a) * i) / n) * z;
      out.push(`<line class="${i % 2 ? "half" : "beat"}" x1="${x}" y1="${top * z}" x2="${x}" y2="${bottom * z}"/>`);
    }
    for (let y = top; y <= bottom + 1e-6; y += 0.5) {
      const whole = Math.abs((y - h.staffTop) % 1) < 1e-6;
      out.push(`<line class="${whole ? "space" : "half"}" x1="${a * z}" y1="${y * z}" x2="${b * z}" y2="${y * z}"/>`);
    }
  }
  g.innerHTML = out.join("");
}

// showGuides draws the lines a point has been brought into line along, and
// the point itself.
function showGuides(lines, at) {
  const g = overlayLayer("draw-guides");
  if (!g) return;
  const z = state.zoom;
  const out = lines.map((l) =>
    `<line class="guide" x1="${l.x1 * z}" y1="${l.y1 * z}" x2="${l.x2 * z}" y2="${l.y2 * z}"/>`);
  if (at && lines.length) out.push(`<circle class="guide-at" cx="${at.x * z}" cy="${at.y * z}" r="3"/>`);
  g.innerHTML = out.join("");
}

// drawPreview shows what is being drawn before it is in the score.
function drawPreview() {
  const g = overlayLayer("draw-live");
  if (!g) return;
  const live = drawMode.live;
  if (!live || !drawMode.on) {
    g.innerHTML = "";
    return;
  }
  const z = state.zoom;
  const tool = drawMode.tool;
  const pts = livePoints(live);
  const a = pts[0];
  const b = pts[pts.length - 1];
  const P = (p) => `${(p.x * z).toFixed(1)},${(p.y * z).toFixed(1)}`;
  let shape = "";
  if (tool === "rect") {
    shape = `<rect x="${Math.min(a.x, b.x) * z}" y="${Math.min(a.y, b.y) * z}" ` +
      `width="${Math.abs(b.x - a.x) * z}" height="${Math.abs(b.y - a.y) * z}"`;
  } else if (tool === "ellipse") {
    shape = `<ellipse cx="${((a.x + b.x) / 2) * z}" cy="${((a.y + b.y) / 2) * z}" ` +
      `rx="${(Math.abs(b.x - a.x) / 2) * z}" ry="${(Math.abs(b.y - a.y) / 2) * z}"`;
  } else if (tool === "arc" && live.bending) {
    const m = live.mid;
    const c = { x: 2 * m.x - (a.x + b.x) / 2, y: 2 * m.y - (a.y + b.y) / 2 };
    shape = `<path d="M${P(a)} Q${P(c)} ${P(b)}"`;
  } else if (tool === "wedge") {
    const dx = b.x - a.x;
    const dy = b.y - a.y;
    const l = Math.hypot(dx, dy) || 1;
    const h = Math.max(0.45, Math.min(1.5, l * 0.12));
    const n = { x: (-dy / l) * h, y: (dx / l) * h };
    const tag = drawMode.fill ? "polygon" : "polyline";
    shape = `<${tag} points="${P({ x: b.x + n.x, y: b.y + n.y })} ${P(a)} ${P({ x: b.x - n.x, y: b.y - n.y })}"`;
  } else if (tool === "freehand" || tool === "polyline") {
    shape = `<polyline points="${pts.map(P).join(" ")}"`;
  } else {
    shape = `<polyline points="${P(a)} ${P(b)}"`;
  }
  const pen = (drawMode.thick ? 0.32 : 0.14) * z;
  const dash = drawMode.stroke === "dashed" ? ` stroke-dasharray="${0.7 * z} ${0.5 * z}"`
    : drawMode.stroke === "dotted" ? ` stroke-dasharray="0 ${pen * 2.6}" stroke-linecap="round"` : "";
  const fill = drawFillable(tool) && drawMode.fill
    ? `fill="${escapeHTML(drawMode.fillColour)}" fill-opacity="${(1 - drawMode.transparency) * 0.6}"`
    : `fill="none"`;
  g.innerHTML = `${shape} ${fill} stroke="${escapeHTML(drawMode.colour)}" stroke-width="${pen}"${dash} ` +
    `stroke-linejoin="round"/>`;
}

// drawRulers draws the rulers along the top and the left of the score: in
// beats and bars across, for the line of music under the pointer, and in
// staff spaces from its top line down. A drawing is kept in those two
// measures, so they are the ones worth reading off.
function drawRulers() {
  const top = $("#ruler-top");
  const left = $("#ruler-left");
  if (!top || !left) return;
  top.hidden = left.hidden = !drawView.rulers;
  if (!drawView.rulers) return;
  const wrap = $("#canvas-wrap");
  const svg = currentSVG();
  if (!wrap || !svg) return;
  const w = wrap.getBoundingClientRect();
  const r = svg.getBoundingClientRect();
  const z = state.zoom;
  const band = 18;
  Object.assign(top.style, { left: w.left + band + "px", top: w.top + "px", width: Math.max(0, w.width - band) + "px", height: band + "px" });
  Object.assign(left.style, { left: w.left + "px", top: w.top + band + "px", width: band + "px", height: Math.max(0, w.height - band) + "px" });

  // The line of music to measure: the one under the pointer, or the first
  // that can be seen.
  const v = visibleBox();
  const p = drawView.pointer;
  let h = drawBarAt(p);
  if (!h && v) {
    h = allBars().find((o) => o.x1 >= v.x0 && o.x0 <= v.x1 && o.staffTop >= v.y0 && o.staffTop <= v.y1);
  }
  const sx = (x) => r.left + x * z - (w.left + band);
  const sy = (y) => r.top + y * z - (w.top + band);

  const across = [];
  if (h) {
    for (const o of allBars().filter((o) => sameRow(o, h))) {
      const [a, b] = barSpan(o);
      if (sx(b) < 0 || sx(a) > w.width) continue;
      const n = Math.max(1, o.beats || 4) * 2;
      for (let i = 0; i < n; i++) {
        const x = sx(a + ((b - a) * i) / n);
        const tall = i === 0 ? band : i % 2 ? 4 : 8;
        across.push(`<line class="${i === 0 ? "bar" : "tick"}" x1="${x}" y1="${band - tall}" x2="${x}" y2="${band}"/>`);
      }
      across.push(`<text x="${sx(a) + 3}" y="9">${escapeHTML(String(barNumberOf(o.measure)))}</text>`);
    }
  }
  if (p) across.push(`<line class="here" x1="${sx(p.x)}" y1="0" x2="${sx(p.x)}" y2="${band}"/>`);
  top.innerHTML = `<svg width="100%" height="${band}">${across.join("")}</svg>`;

  const down = [];
  if (h) {
    const t0 = h.staffTop;
    const height = staffHeightOf(h);
    down.push(`<rect class="staff" x="0" y="${sy(t0)}" width="${band}" height="${height * z}"/>`);
    for (let s = -10; s <= height + 10 + 1e-6; s += 0.5) {
      const y = sy(t0 + s);
      if (y < 0 || y > w.height) continue;
      const whole = Math.abs(s % 1) < 1e-6;
      const tall = whole ? (Math.abs(s % 2) < 1e-6 ? 9 : 6) : 3;
      down.push(`<line class="tick" x1="${band - tall}" y1="${y}" x2="${band}" y2="${y}"/>`);
      if (whole && Math.abs(s % 2) < 1e-6) down.push(`<text x="1" y="${y - 1}">${s}</text>`);
    }
  }
  if (p) down.push(`<line class="here" x1="0" y1="${sy(p.y)}" x2="${band}" y2="${sy(p.y)}"/>`);
  left.innerHTML = `<svg width="${band}" height="100%">${down.join("")}</svg>`;
}
