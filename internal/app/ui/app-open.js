/*
 * app-open.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The key signature picker, printing, opening a file, pictures of pages and passwords.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- key signature picker ---------- */

// The picker shows each signature engraved on a staff rather than named, which
// is how gscore 0.0.9 did it with its treble_*.xpm pictures, and how Sibelius
// does it. You recognise two sharps faster than you decode the words "D major".
let keyOptions = null;

async function openKeyPicker(partIndex, at) {
  keyOptions = keyOptions || (await (await fetch("/api/keysignatures")).json());
  const staff = state.info?.parts?.[partIndex];
  const clef = staff?.clef || "treble";

  // Where it takes effect. A key set from bar nine looks exactly like a key
  // that did nothing, unless something says which bar it was.
  const measure = at !== undefined ? at : (state.selection?.measure ?? 0);
  $("#keysig-where").textContent = measure > 0
    ? `From bar ${barNumberOf(measure)} to the end, on every staff.`
    : "For the whole piece, on every staff.";

  // What the staff is in now: where the slider starts, and what a change at
  // this bar would be a change *from*, which is what decides the naturals.
  const from = keyFifthsOf(staff, measure);

  // The pictures are fetched and put straight into the page rather than
  // loaded as images. An SVG in an <img> is an isolated document: it cannot
  // reach /font.otf, so every glyph in it comes out as a missing-character
  // box. Inline, it uses the page's own font.
  //
  // All fifteen at once, because sliding along them has to be instant: a
  // picture that arrives after the slider has moved on is a flicker.
  const drawings = await Promise.all(
    keyOptions.map((k) => {
      const q = new URLSearchParams({
        fifths: String(k.fifths), clef, space: "11",
      });
      // At a bar partway through, the picture is of the change: the naturals
      // that cancel what is no longer sharp or flat, then the new key.
      if (measure > 0 && from !== null) q.set("from", String(from));
      return fetch("/keysig.svg?" + q.toString()).then((r) => r.text());
    })
  );

  const slider = $("#keysig-slider");
  const show = (fifths) => {
    const i = keyOptions.findIndex((k) => k.fifths === fifths);
    if (i < 0) return;
    $("#keysig-art").innerHTML = drawings[i];
    const k = keyOptions[i];
    $("#keysig-name").textContent = `${k.major} major or ${k.minor.replace("m", "")} minor`;
  };
  slider.value = String(from ?? 0);
  show(Number(slider.value));
  slider.oninput = () => show(Number(slider.value));

  // Offer to take a change away only where there is one.
  const hit = state.hits.find(
    (h) => h.part === partIndex && h.measure === measure);
  const remove = $("#keysig-remove");
  if (remove) remove.hidden = !(measure > 0 && hit?.keyChange);

  const dlg = $("#keysig");
  const result = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.returnValue = "";
    dlg.showModal();
    slider.focus();
  });

  if (result === "remove") {
    const q = new URLSearchParams({
      part: String(partIndex), at: String(measure), remove: "1",
    });
    const res = await fetch("/api/setkey?" + q.toString(), { method: "POST" });
    if (!res.ok) {
      status((await res.text()).trim());
      return;
    }
    await reload();
    status(`The key change at bar ${barNumberOf(measure)} is gone`);
    return;
  }
  if (result !== "ok") return;

  const fifths = Number(slider.value);
  const q = new URLSearchParams({
    part: String(partIndex), fifths: String(fifths),
  });
  if (measure > 0) q.set("at", String(measure));
  const res = await fetch("/api/setkey?" + q.toString(), { method: "POST" });
  if (!res.ok) {
    status("Could not set the key: " + (await res.text()).trim());
    return;
  }
  const d = await res.json().catch(() => ({}));
  await reload();
  const named = keyOptions.find((k) => k.fifths === fifths);
  const key = named ? named.major + " major" : "Key";
  // What happened, not what was asked for. Setting a bar to the key
  // already in force takes a change away rather than writing one, and
  // saying "E major from bar 9" over a page that has lost its key
  // change is how a change that worked looks like one that did not.
  if (measure > 0 && d.written === 0 && d.removed > 0) {
    status(`The key change at bar ${barNumberOf(measure)} is gone`);
    return;
  }
  status(measure > 0
    ? `${key} from bar ${barNumberOf(measure)}, on every staff`
    : `${key}, on every staff`);
}

// keyFifthsOf reads how many sharps or flats a staff has at a bar, out of the
// signature the info endpoint spells for it — "3\u266f", "2\u266d", "\u266e" for none.
//
// It is the written signature of that staff, not the concert key. For the
// picker that is the right one to open on: it is what the player in front of
// you is reading.
function keyFifthsOf(staff, measure) {
  const text = staff?.key;
  if (!text) return 0;
  if (text.startsWith("\u266e")) return 0;
  const n = parseInt(text, 10);
  if (!Number.isFinite(n)) return 0;
  if (text.includes("\u266d")) return -n;
  if (text.includes("\u266f")) return n;
  void measure;
  return 0;
}

/* ---------- printing ---------- */

// Printing always paginates, whatever the editor is showing: a continuous
// strip has no page breaks to print at. The width is chosen so a system fits
// the usable part of a portrait page.
// printScore asks what to print, then hands the page to the system's own
// print dialog, where the paper, the margins and "Save as PDF" already live.
async function printScore() {
  const many = (state.info?.tunes?.length ?? 0) > 1;
  const parts = (state.info?.parts?.length ?? 0) > 1;
  const choice = await askPrint(many, parts, "Print", "Print");
  if (!choice) return;

  const picked = partsQuery(choice)
    .map(([k, v]) => "&" + k + "=" + encodeURIComponent(v)).join("");
  // Named for this tab's score: the system's browser is given it to open.
  const path = withSession("/print?what=" + encodeURIComponent(choice.what) + picked +
    (choice.multiRests ? "&multirest=1" : "") +
    (choice.concert ? "&concert=1" : ""));

  // A native window has no print machinery: window.print() does nothing and
  // window.open answers with nothing, so none of what follows can work in
  // there.
  if (state.info?.local && state.info?.native) {
    // Where the application can print for us, it does, and it prints the
    // PDF rather than this page: the engraver has already cut those pages
    // to the paper, so the panel's preview is the sheet that comes out.
    if (nativePrinting()) {
      // The application fetches these pages itself, so they name this
      // tab's score: fetch is not what asks for them.
      postToApplication("print:" + withSession("/api/pdf?what=" +
        encodeURIComponent(choice.what) + picked +
        (choice.multiRests ? "&multirest=1" : "") +
        (choice.concert ? "&concert=1" : "") +
        (choice.cover === false ? "&cover=0" : "")));
      status("Opening the print panel…");
      return;
    }
    // And where it cannot — an older application than this page — the
    // pages go to the real browser, which has both. It prints itself.
    const res = await fetch("/api/openbrowser?path=" + encodeURIComponent(path),
                            { method: "POST" });
    status(res.ok ? "Opened the print view in your browser"
                  : "Could not open the print view");
    return;
  }

  status("Preparing to print…");
  const res = await fetch(path);
  if (!res.ok) {
    status("Could not prepare the print view");
    return;
  }
  const page = await res.text();

  const w = window.open("", "_blank");
  if (!w) {
    status("The browser blocked the print window");
    return;
  }
  // The page prints itself once its font has loaded, which is a decision the
  // server already made; writing it whole keeps that in one place.
  w.document.open();
  w.document.write(page);
  w.document.close();
  w.focus();
  status("Ready");
}

// nativePDFPrint says the print command will print gscore's own PDF rather
// than hand the browser a drawing of the music.
//
// It decides whether printing is asked about the cover. The cover is a page
// of the PDF and of nothing else: the browser's print view is the music
// alone, so there is nothing there to leave in or out — but the application
// prints the engraved PDF, where the cover is the first sheet that comes out
// of the printer and somebody had better have been asked.
function nativePDFPrint() {
  return !!(state.info?.local && state.info?.native && nativePrinting());
}

// partsQuery is what the dialog's choice of staves adds to a request, as
// pairs — nothing at all when everything was left ticked, which is the
// common case and the one older servers understand.
function partsQuery(choice) {
  const out = [];
  if (!choice || choice.what !== "parts") return out;
  if (choice.score === false) out.push(["score", "0"]);
  if (Array.isArray(choice.parts)) out.push(["parts", choice.parts.join(",")]);
  return out;
}

// partPickName is a staff as the checklist names it: what it is called,
// else what plays it — the same words the margin of its part will carry.
function partPickName(p, i) {
  return (p && (p.name || p.instrument)) || `Staff ${i + 1}`;
}

// fillPartPick lists the score's staves under "Score and parts", every one
// ticked: the whole set is still the default, and the list is there for
// the time one player's copy is all that is wanted.
function fillPartPick() {
  const box = $("#print-pick-parts");
  if (!box) return;
  box.textContent = "";
  (state.info?.parts || []).forEach((p, i) => {
    const label = document.createElement("label");
    const tick = document.createElement("input");
    tick.type = "checkbox";
    tick.checked = true;
    tick.dataset.part = String(i);
    const text = document.createElement("span");
    const name = document.createElement("b");
    name.textContent = partPickName(p, i);
    text.appendChild(name);
    label.appendChild(tick);
    label.appendChild(text);
    box.appendChild(label);
  });
  $("#print-pick-score").checked = true;
}

// partPickChoice reads the checklist back: whether the score is in, and
// which staves — null for all of them, so the request can say nothing.
function partPickChoice() {
  const ticks = $$("#print-pick-parts input");
  const on = ticks.filter((c) => c.checked).map((c) => Number(c.dataset.part));
  return {
    score: $("#print-pick-score").checked,
    parts: on.length === ticks.length ? null : on,
  };
}

// askPrint shows the choices that apply to this file and nothing else.
//
// It answers with an object rather than a string because the paper is a
// second question: gscore lays the PDF out itself, so turning the sheet on
// its side is something it has to be told. Printing does not ask — the paper
// there belongs to the system's own dialog, which opens next.
function askPrint(many, parts, title, verb, paper) {
  const dlg = $("#print");
  dlg.querySelector("h2").textContent = title || "Print";
  dlg.querySelector(".primary").textContent = verb || "Print";
  $("#print-book-row").hidden = !many;
  $("#print-parts-row").hidden = !parts;
  $("#print-paper").hidden = !paper;
  $("#print-note").textContent = paper
    ? "Choose what to export. Gscore engraves the pages itself, so the paper is set here."
    : "Choose what to print. Paper size, margins and “Save as PDF” are in your "
      + "system’s print dialog, which opens next.";
  // A book is almost always wanted whole; a single tune has nothing else to
  // offer, so the default is whichever is the obvious answer.
  const want = many ? "book" : "tune";
  $$('#print-what input[name="what"]').forEach((r) => (r.checked = r.value === want));
  // Starting from what is on the screen: somebody looking at the counted
  // bars is about to print them, and somebody who has never turned them on
  // is not asking for them by opening this.
  $("#print-multirest").checked = !!state.view.multirest;
  $("#print-concert").checked = !!state.view.concert;
  // The cover, where the score has one and the pages are gscore's to lay
  // out. Printing goes through the system's dialog from a drawing of the
  // music alone, so there is no cover there to leave in or out.
  const hasCover = (paper || nativePDFPrint()) && !!state.info?.cover;
  $("#print-cover-row").hidden = !hasCover;
  if (hasCover) $("#print-cover").checked = true;

  // Which staves, once "Score and parts" is the answer. The list unfolds
  // under that choice and folds away under the others, and the button
  // goes grey while nothing in it is ticked: a document of nothing is
  // not something to let anybody ask for.
  const whatIs = () => {
    const r = $$('#print-what input[name="what"]').find((x) => x.checked);
    return r ? r.value : "tune";
  };
  const settle = () => {
    const picking = parts && whatIs() === "parts";
    $("#print-parts-pick").hidden = !picking;
    const c = partPickChoice();
    dlg.querySelector(".primary").disabled =
      picking && !c.score && Array.isArray(c.parts) && c.parts.length === 0;
  };
  const tickAll = (on) => {
    $("#print-pick-score").checked = on;
    $$("#print-pick-parts input").forEach((c) => (c.checked = on));
    settle();
  };
  if (parts) fillPartPick();
  $("#print-what").onchange = settle;
  $("#print-pick-every").onclick = () => tickAll(true);
  $("#print-pick-none").onclick = () => tickAll(false);
  settle();

  return new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      dlg.querySelector(".primary").disabled = false;
      if (dlg.returnValue !== "ok") {
        resolve(null);
        return;
      }
      const picked = $$('#print-what input[name="what"]').find((r) => r.checked);
      const pick = picked && picked.value === "parts" && parts
        ? partPickChoice() : { score: true, parts: null };
      resolve({
        what: picked ? picked.value : "tune",
        // The staves wanted, where "Score and parts" was the answer:
        // whether the full score is among them, and which — null for all.
        score: pick.score,
        parts: pick.parts,
        landscape: paper && $("#print-landscape").checked,
        pageNumbers: !paper || $("#print-numbers").checked,
        multiRests: $("#print-multirest").checked,
        concert: $("#print-concert").checked,
        // True where there is nothing to decide, so the caller can send
        // the answer without asking again whether it applies.
        cover: !hasCover || $("#print-cover").checked,
      });
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
}

/* ---------- opening a file ---------- */

// isPDF says whether what was opened was a PDF, by its name.
//
// By the name and not by what the importer did, because the importer is on
// the other side of the wire and hands back a score like any other. The
// extension is what the person chose, which is the thing being answered.
function isPDF(name) {
  return typeof name === "string" && /\.pdf$/i.test(name.trim());
}

// tellAboutPDF explains, once per file opened, what a PDF does not carry,
// and shows what was made of it.
//
// A status line was not enough. The gap between the page somebody was
// looking at a moment ago and the score in front of them now is wide — no
// slurs, no dynamics, no words — and a line that fades is a line that was
// not read. This stops and says it.
//
// It also draws the reading back over the page, because one thing a PDF
// never says is how many staves make a system, and getting that wrong is
// not a small error: a band score read as single staves arrives as one part
// thousands of bars long, perfectly well formed and completely wrong. The
// drawing is the only way to see it, and the number beside it is the way to
// say otherwise.
function tellAboutPDF() {
  const dlg = $("#pdf-note");
  if (!dlg || dlg.open) return;
  dlg.showModal();
  loadPDFSurvey();
}

// pdfSurvey holds the last reading fetched, so that changing page or zoom
// redraws without asking the server again.
let pdfSurvey = null;

async function loadPDFSurvey(staves) {
  const box = $("#pdf-review");
  if (!box) return;
  const verdict = $("#pdf-verdict");
  try {
    let url = "/api/pdfsurvey";
    if (staves !== undefined) url += "?staves=" + encodeURIComponent(staves);
    const res = await fetch(url);
    if (!res.ok) {
      // Not every PDF gets this far: a scan has no glyphs to report. The
      // explanation above is still worth showing, so only the drawing goes.
      box.hidden = true;
      return;
    }
    const d = await res.json();
    pdfSurvey = d.survey || null;
    box.hidden = false;
    const pages = (pdfSurvey && pdfSurvey.pages) || [];
    const sel = $("#pdf-page");
    if (sel) {
      sel.innerHTML = "";
      pages.forEach((_, i) => {
        const o = document.createElement("option");
        o.value = String(i);
        o.textContent = String(i + 1);
        sel.appendChild(o);
      });
      sel.disabled = pages.length < 2;
    }
    // What the score was in fact read with, which is what a number typed
    // into the box is afterwards compared against. Without it there is no
    // telling an untouched box from one that has been changed and not yet
    // acted on.
    pdfReadAs = pdfSurvey ? pdfSurvey.perSystem || 0 : 0;
    const num = $("#pdf-staves");
    if (num && document.activeElement !== num) {
      num.value = String(pdfReadAs);
    }
    markPDFPending();
    if (verdict) describePDFReading(verdict, pdfSurvey);
    drawPDFPage(0);
  } catch (e) {
    box.hidden = true;
  }
}

// describePDFReading says in words what the drawing says in lines.
//
// Both, because they answer different questions. The drawing says whether
// this page was read right; the sentence says what the whole file became,
// which is the thing somebody is about to work in.
function describePDFReading(el, sv) {
  if (!sv) {
    el.textContent = "";
    return;
  }
  const per = sv.perSystem || 0;
  const parts = sv.parts || 0;
  let s = "Read as " + plural(parts, "part") +
    ", " + plural(per, "staff", "staves") + " to a system.";
  // The guess and the instruction are shown together only when they differ:
  // agreeing, they are one fact said twice.
  if (sv.detected && sv.detected !== per) {
    s += " Reading the page alone would have given " +
      plural(sv.detected, "staff", "staves") + ".";
  }
  // One part out of a file whose pages hold several staves is the failure
  // this window exists for, so it is named rather than left to be noticed.
  const many = (sv.pages || []).some((p) => (p.staves || []).length > 1);
  const one = parts === 1 && many;
  // A number that does not divide the page is the other way this goes wrong,
  // and it is the quieter one: the grouping obeys, the parts come out, and
  // they are cut across the middle of each system. It shows as a staff count
  // per page that the number leaves a remainder in — a band score whose
  // pages hold 9, 11, 10 and 11 staves cannot be read with any one number at
  // all, and saying which pages disagree is more use than saying so vaguely.
  const odd = (sv.pages || [])
    .map((p, i) => [i + 1, (p.staves || []).length])
    .filter(([, n]) => per > 0 && n > 0 && n % per !== 0);
  if (odd.length) {
    s += " Page " + odd.slice(0, 3).map(([i, n]) => i + " holds " + n)
      .join(", page ") +
      (odd.length > 3 ? ", and others" : "") +
      " — not a whole number of systems of " + per + ".";
  }
  el.textContent = s;
  el.classList.toggle("warn", one || odd.length > 0);
  if (one) {
    el.textContent += " Every staff became part of one long line — if the" +
      " page shows players reading at once, say how many here.";
  }
}

function plural(n, one, many) {
  return n + " " + (n === 1 ? one : (many || one + "s"));
}

// drawPDFPage puts the reading back on the page it was read from.
function drawPDFPage(i) {
  const svg = $("#pdf-overlay");
  if (!svg || !pdfSurvey) return;
  const pages = pdfSurvey.pages || [];
  const p = pages[i];
  if (!p) return;
  const zoom = parseFloat(($("#pdf-zoom") || {}).value || "1.5") || 1.5;
  const W = p.width || 612, H = p.height || 792;
  svg.setAttribute("viewBox", "0 0 " + W + " " + H);
  svg.setAttribute("width", String(Math.round(W * zoom)));
  svg.setAttribute("height", String(Math.round(H * zoom)));

  // A PDF counts upward from the foot of the page and SVG downward from the
  // head, so every y is turned over here rather than by a transform: a
  // flipped transform would mirror the text too, and a pitch written upside
  // down is worse than none.
  const Y = (y) => H - y;
  const ns = "http://www.w3.org/2000/svg";
  const el = (name, attrs, text) => {
    const n = document.createElementNS(ns, name);
    for (const k in attrs) n.setAttribute(k, String(attrs[k]));
    if (text !== undefined) n.textContent = text;
    return n;
  };
  const frag = document.createDocumentFragment();

  for (const r of p.rules || []) {
    frag.appendChild(el("line", {
      x1: r.x1, y1: Y(r.y1), x2: r.x2, y2: Y(r.y2),
      stroke: "#cbd5e1", "stroke-width": Math.max(r.w || 0.4, 0.3),
    }));
  }

  // Each part gets its own colour, so a page that should show one system of
  // five staves and shows five systems of one is a change of colour down the
  // page instead of across it.
  const hue = (k) => "hsl(" + ((k * 47) % 360) + ", 70%, 45%)";
  for (const st of p.staves || []) {
    const top = Y(st.y[4]), bot = Y(st.y[0]);
    frag.appendChild(el("rect", {
      x: st.x0, y: top, width: Math.max(st.x1 - st.x0, 1),
      height: Math.max(bot - top, 1),
      fill: hue(st.part), "fill-opacity": 0.12,
      stroke: hue(st.part), "stroke-width": 0.4, "stroke-opacity": 0.6,
    }));
    frag.appendChild(el("text", {
      x: st.x0 - 2, y: (top + bot) / 2 + st.inter / 2,
      "text-anchor": "end", "font-size": Math.max(st.inter * 1.4, 8 / zoom),
      fill: hue(st.part),
    }, "s" + (st.system + 1) + "·p" + (st.part + 1)));
  }

  for (const m of p.marks || []) {
    const st = (p.staves || [])[m.staff];
    const r = st ? Math.max(st.inter * 0.5, 0.8) : 2;
    if (m.kind === "note") {
      frag.appendChild(el("circle", {
        cx: m.x + r, cy: Y(m.y), r: r,
        fill: "none", stroke: "#dc2626", "stroke-width": r * 0.3,
      }));
      // Shown when they can be read, which is not the same as when the
      // zoom is high: a band score sets its staves at three and a half
      // points, a solo at ten, and the same zoom makes one legible and the
      // other a smear. What matters is the size on the glass, so that is
      // what is measured — and the type is held to a floor in those terms,
      // or a label on a small staff shrinks with it to nothing.
      if (m.pitch && st && st.inter * zoom >= 6) {
        frag.appendChild(el("text", {
          x: m.x + r, y: Y(m.y) - r * 1.7, "text-anchor": "middle",
          "font-size": Math.max(r * 1.6, 7 / zoom), fill: "#dc2626",
        }, m.pitch));
      }
    } else {
      frag.appendChild(el("circle", {
        cx: m.x, cy: Y(m.y), r: r * 0.5,
        fill: "#9ca3af", "fill-opacity": 0.8,
      }));
    }
  }

  svg.innerHTML = "";
  svg.appendChild(frag);
}

// setupPDFReview wires the controls of the drawing.
//
// Changing the page or the zoom only redraws what is already here; the number
// of staves goes back to the server, because only it changes the score.
//
// The number is an instruction, not a note to be typed and then confirmed
// somewhere else. That was wrong first: nothing but the button beside the box
// ever read what was in it, so typing 8 and pressing the dialog's own "Go on"
// threw the 8 away and left the file read exactly as it had been. What that
// looked like from outside was the reader failing — "I enter 8 and still get
// a single line" — when the reader had never been asked. So the number now
// takes effect on its own: when the box is left, when the window is
// dismissed, and still on the button or on Enter.
let pdfReadAs = null; // the number the open score was last read with
let pdfSoon = null; // a re-read waiting for the typing to settle

function setupPDFReview() {
  $("#pdf-reread")?.addEventListener("click", (e) => {
    e.preventDefault();
    rereadPDF();
  });
  $("#pdf-page")?.addEventListener("change", (e) =>
    drawPDFPage(Number(e.target.value) || 0));
  $("#pdf-zoom")?.addEventListener("input", () =>
    drawPDFPage(Number(($("#pdf-page") || {}).value) || 0));
  // Enter in the number box means the same as the button beside it; a form
  // that swallows it and closes the dialog would look like the reading had
  // been accepted.
  $("#pdf-staves")?.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      rereadPDF();
    }
  });
  // Typing marks the button as owing something, so a number sitting unread
  // in the box is visible rather than silent.
  $("#pdf-staves")?.addEventListener("input", markPDFPending);
  // Leaving the box applies it. The pause is for the spinner arrows: each
  // click is a change of its own, and a thirty-six page band score read once
  // per click would be unusable.
  $("#pdf-staves")?.addEventListener("change", () => {
    clearTimeout(pdfSoon);
    pdfSoon = setTimeout(() => {
      pdfSoon = null;
      if (pdfStaffBox() !== pdfReadAs) rereadPDF();
    }, 400);
  });
  // And dismissing the window applies it at once. "Go on" is the button of
  // somebody who has finished deciding, not of somebody throwing away what
  // they decided.
  $("#pdf-note")?.addEventListener("close", () => void (async () => {
    clearTimeout(pdfSoon);
    pdfSoon = null;
    if (pdfReadAs !== null && pdfStaffBox() !== pdfReadAs) await rereadPDF();
    await offerScoreSetup();
  })());
}

// offerScoreSetup opens Score setup on staves that were just read off a
// page and do not yet say what they are.
//
// This is the other half of reading a PDF, and it was missing. A page says
// how many staves there are and nothing about what plays them, so an import
// of a band score lands as eight staves called "Staff", all sounding like
// pianos — and somebody who does not already know there is a window for
// naming them has no reason to go looking for one. So the window comes to
// them, once, at the moment the question arises.
//
// Not where there is nothing to ask. One staff is a solo and needs no
// deciding, and a file that already named its instruments has answered.
async function offerScoreSetup() {
  const parts = state.info?.parts || [];
  if (parts.length < 2 || parts.some((p) => p.sound)) return;
  await scoreSetupDialog();
}

// pdfStaffBox is what the number box says, held to what the server accepts.
function pdfStaffBox() {
  const num = $("#pdf-staves");
  if (!num) return null;
  return Math.max(0, Math.min(64, parseInt(num.value, 10) || 0));
}

// markPDFPending shows whether the number in the box is still the number the
// score was read with.
function markPDFPending() {
  const b = $("#pdf-reread");
  if (!b) return;
  b.classList.toggle("pending",
    pdfReadAs !== null && pdfStaffBox() !== pdfReadAs);
}

// rereadPDF reads the same file again with the number that was given.
async function rereadPDF() {
  const num = $("#pdf-staves");
  if (!num) return;
  clearTimeout(pdfSoon);
  pdfSoon = null;
  const n = pdfStaffBox();
  busy("Reading again…");
  try {
    const res = await fetch("/api/pdfreread?staves=" + n, { method: "POST" });
    if (!res.ok) {
      status("Could not read again: " + (await res.text()).trim());
      return;
    }
    const d = await res.json();
    pdfReadAs = n;
    markPDFPending();
    await reopen();
    status("Read again as " + plural(d.parts || 0, "part"));
    await loadPDFSurvey(n);
  } finally {
    idle();
  }
}

async function openFile(file) {
  if (!file) return;
  status("Opening " + file.name + "…");
  busy("Opening " + file.name + "…");
  const stop = watchScanProgress("Importing " + file.name + "…");
  try {
    const body = await file.arrayBuffer();
    // A PDF that could be read either way is asked about first; the
    // bytes go again with the answer.
    let reader = isPDF(file.name) ? "&ask=1" : "";
    for (;;) {
      const res = await openWithPassword((password) =>
        fetch("/api/open?name=" + encodeURIComponent(file.name) + reader + movementTabs(), {
          method: "POST", body, headers: passwordHeader(password),
        }));
      if (!res) {
        status("Not opened");
        return false;
      }
      if (!res.ok) {
        await couldNotOpen((await res.text()).trim());
        return false;
      }
      // A slow answer — a picture read by the page reader — carries its
      // error in the body; see slowreply.go.
      const d = await res.json().catch(() => ({}));
      if (d.error) {
        await couldNotOpen(d.error);
        return false;
      }
      if (d.status === "choose") {
        const how = await pdfReaderDialog(d);
        if (!how) {
          status("Ready");
          return false;
        }
        reader = "&reader=" + how;
        continue;
      }
      await settleMovements(d);
      await reopen();
      status("Opened " + file.name);
      // Parts dropped by the page reader: said, with the way to keep them.
      if (d.warning && await scanNoteDialog(d.warning)) {
        reader = "&reader=glyphs";
        continue;
      }
      // A PDF read glyph by glyph has a reading to show; one read as a
      // picture by the page reader has not.
      if (isPDF(file.name) && d.engraved !== false) tellAboutPDF();
      return true;
    }
  } finally {
    // Whatever happened, including nothing: a mascot left spinning over a
    // window that has given up is worse than no mascot at all.
    stop();
    idle();
  }
}

/* ---------- pictures of pages ---------- */

// isScanName says a file is a picture of a page rather than a score.
function isScanName(name) {
  return /\.(png|jpe?g)$/i.test(name);
}

// openChosen opens what was picked or dropped: pictures of pages, however
// many, go to the page reader as one score; anything else opens as a file,
// the first of them.
async function openChosen(files) {
  if (!files.length) return false;
  if (files.every((f) => isScanName(f.name))) {
    if (files.length === 1) return openScans(files);
    const ordered = await pageOrderDialog(files.map((f) => ({ name: f.name, file: f })));
    if (!ordered) return false;
    return openScans(ordered.map((p) => p.file));
  }
  return openFile(files[0]);
}

// watchScanProgress keeps the mascot and the status line told how far the
// page reader has got, while something that may run it is under way. It
// asks the server every so often and says nothing until the reader is
// actually at work, so an ordinary open shows none of it. The function it
// returns stops the watching, and must be called.
function watchScanProgress(label) {
  let shown = false;
  let asking = false;
  const tick = async () => {
    if (asking) return;
    asking = true;
    try {
      const d = await (await fetch("/api/scanprogress")).json();
      if (!d.active) return;
      if (!shown) {
        shown = true;
        busy(label);
      }
      const pct = d.percent > 0 ? ` ${d.percent}%` : "";
      const t = $("#busy-text");
      if (t) t.textContent = `${label}${pct}`;
      status(`${label}${pct}${d.what ? " — " + d.what : ""}`);
    } catch (_) {
      /* the server will answer next time, or the import is over */
    } finally {
      asking = false;
    }
  };
  const timer = setInterval(tick, 700);
  return () => {
    clearInterval(timer);
    if (shown) idle();
  };
}

// pdfReaderDialog asks how a PDF that could be read either way is to be
// read: from its glyphs, or as pictures by the page reader. The staves to
// a system decide the suggestion: a lead sheet or a piano piece reads well
// as pictures, and anything with more instruments than that is kept
// apart only by its glyphs. Answers "glyphs", "pages", or null.
async function pdfReaderDialog(d) {
  const dlg = $("#pdfreader");
  if (!dlg) return "glyphs";
  const staves = d.staves || 0;
  const suggest = staves > 2 ? "glyphs" : "pages";
  const radio = dlg.querySelector(`input[name="pdfreader"][value="${suggest}"]`);
  if (radio) radio.checked = true;
  // Why one is suggested over the other, in the terms of this file.
  let why = t("homr is installed, and this PDF was drawn by a notation program, so it can be read two ways.");
  if (staves > 2) {
    why += ` ${t("With")} ${staves} ${t("staves to a system, only the glyphs keep the parts apart.")}`;
  } else if (staves > 0) {
    why += ` ${t("With")} ${staves} ${t("staves to a system, homr reads it well.")}`;
  }
  $("#pdfreader-what").textContent = why;
  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  if (answer !== "ok") return null;
  return dlg.querySelector('input[name="pdfreader"]:checked')?.value || "glyphs";
}

// scanNoteDialog shows what the page reader dropped — the staves of a
// system beyond the ones it models — and offers the glyph reading, which
// keeps every part. Answers true to read again from the glyphs.
async function scanNoteDialog(warning) {
  const dlg = $("#scan-note");
  if (!dlg) {
    status(warning);
    return false;
  }
  $("#scan-note-what").textContent = warning;
  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  return answer === "ok";
}

// importByPath opens a file on this machine by its path, with the mascot
// up and the page reader's progress shown while it reads; a PDF that
// could be read either way is asked about first.
async function importByPath(path, name, how) {
  const label = `Importing ${name}…`;
  status(label);
  busy(label);
  const stop = watchScanProgress(label);
  try {
    let reader = how ? "&reader=" + how : "&ask=1";
    for (;;) {
      const res = await openWithPassword((password) =>
        fetch("/api/openpath?path=" + encodeURIComponent(path) + reader + movementTabs(), {
          method: "POST", headers: passwordHeader(password),
        }));
      if (!res) {
        status("Not opened");
        return false;
      }
      if (!res.ok) {
        await couldNotOpen((await res.text()).trim());
        return false;
      }
      const d = await res.json().catch(() => ({}));
      if (d.error) {
        await couldNotOpen(d.error);
        return false;
      }
      if (d.status === "choose") {
        const how = await pdfReaderDialog(d);
        if (!how) {
          status("Ready");
          return false;
        }
        reader = "&reader=" + how;
        continue;
      }
      await settleMovements(d);
      await reopen();
      status("Opened " + name);
      // Parts dropped by the page reader: said, with the way to keep them.
      if (d.warning && await scanNoteDialog(d.warning)) {
        reader = "&reader=glyphs";
        continue;
      }
      if (isPDF(name) && d.engraved !== false) tellAboutPDF();
      return true;
    }
  } finally {
    stop();
    idle();
  }
}

// importPDF opens a PDF: the system's dialog where there is one, the
// page's own box where there is not. The dialog only picks; the reading
// is a request of its own, so that the mascot and the progress can be
// shown for it rather than the status still saying "choose".
async function importPDF() {
  if (!(await offerToSave("Open another score"))) {
    status("Not opened: the score is as it was");
    return;
  }
  if (state.info?.local) {
    status("Choose a PDF…");
    const res = await fetch("/api/pickfile?list=1", { method: "POST" });
    if (res.ok) {
      const d = await res.json();
      if (d.cancelled) {
        status("Ready");
        return;
      }
      if (d.status !== "pages" || !d.pages?.length) {
        await couldNotOpen((d.error || "nothing was picked"));
        return;
      }
      const [first] = d.pages;
      if (d.pages.length === 1 && isPDF(first.name)) {
        await importByPath(first.path, first.name);
      } else {
        await readPagesInOrder(d.pages);
      }
      return;
    }
    if (res.status !== 501) {
      await couldNotOpen(((await res.text()).trim() || res.statusText));
      return;
    }
  }
  $("#pdf-input").click();
}

// importImages reads pictures of pages as one score, asking what order
// they go in: the system's dialog where there is one, the page's own box
// where there is not.
async function importImages() {
  if (!(await offerToSave("Open another score"))) {
    status("Not opened: the score is as it was");
    return;
  }
  if (state.info?.local) {
    status("Choose the pictures of the pages…");
    const res = await fetch("/api/pickfile?list=1", { method: "POST" });
    if (res.ok) {
      const d = await res.json();
      if (d.cancelled) {
        status("Ready");
        return;
      }
      if (d.status === "pages") await readPagesInOrder(d.pages);
      return;
    }
    if (res.status !== 501) {
      await couldNotOpen(((await res.text()).trim() || res.statusText));
      return;
    }
  }
  $("#images-input").click();
}

// readPagesInOrder asks the order of pictures the server has by path, and
// has them read.
async function readPagesInOrder(pages) {
  const ordered = await pageOrderDialog(pages);
  if (!ordered) {
    status("Ready");
    return;
  }
  await openScans(null, null, ordered);
}

// byPageNumber orders names the way their numbers read: page2 before
// page10, which is where the plain alphabet puts them the other way
// round, and a scanner names its pages by number.
function byPageNumber(a, b) {
  return a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: "base" });
}

// pageOrderDialog shows the pages in the order they will be read, with
// arrows to move one, and answers the order chosen or null. One page
// needs no asking.
async function pageOrderDialog(pages) {
  if (pages.length < 2) return pages;
  const dlg = $("#pageorder");
  const list = $("#pageorder-list");
  if (!dlg || !list) return pages.slice().sort(byPageNumber);
  let order = pages.slice().sort(byPageNumber);
  const draw = () => {
    list.innerHTML = "";
    order.forEach((p, i) => {
      const li = document.createElement("li");
      const name = document.createElement("span");
      name.textContent = p.name;
      const up = document.createElement("button");
      up.type = "button";
      up.textContent = "▲";
      up.title = t("Earlier");
      up.disabled = i === 0;
      up.addEventListener("click", () => {
        [order[i - 1], order[i]] = [order[i], order[i - 1]];
        draw();
      });
      const down = document.createElement("button");
      down.type = "button";
      down.textContent = "▼";
      down.title = t("Later");
      down.disabled = i === order.length - 1;
      down.addEventListener("click", () => {
        [order[i], order[i + 1]] = [order[i + 1], order[i]];
        draw();
      });
      li.append(name, up, down);
      list.append(li);
    });
  };
  draw();
  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  return answer === "ok" ? order : null;
}

// openScans has pictures of pages read into one score, in the order given:
// files handed over by the browser, addresses on the web the server
// fetches, or paths on this machine the server reads. Reading takes a
// while, so the mascot works and the status says so.
async function openScans(files, urls, paths) {
  const n = files ? files.length : (urls || paths).length;
  const first = files ? files[0].name : urls ? urls[0] : paths[0].name;
  const what = n === 1 ? first : `${n} pages`;
  status(`Reading ${what}…`);
  busy(`Reading ${what}…`);
  const stop = watchScanProgress(`Reading ${what}…`);
  try {
    let res;
    if (files) {
      const body = new FormData();
      for (const f of files) body.append("page", f, f.name);
      res = await fetch("/api/openscan", { method: "POST", body });
    } else {
      const p = new URLSearchParams();
      for (const u of urls || []) p.append("url", u);
      for (const f of paths || []) p.append("path", f.path);
      res = await fetch("/api/openscan?" + p.toString(), { method: "POST" });
    }
    if (!res.ok) {
      await couldNotOpen((await res.text()).trim());
      return false;
    }
    // The answer arrives when the reader finishes, behind the spaces that
    // kept the line open; an error after that point is in the body.
    const d = await res.json().catch(() => ({ error: "the answer could not be read" }));
    if (d.error) {
      await couldNotOpen(d.error);
      return false;
    }
    await reopen();
    status(d.partial ? `Read ${what} — not all of it: ${d.partial}` : `Read ${what}`);
    return true;
  } finally {
    stop();
    idle();
  }
}

// openWebDialog asks for the addresses of pages on the web — pictures, or a
// PDF — one to a line, and has them read as one score.
async function openWebDialog() {
  const dlg = $("#openweb");
  const box = $("#openweb-urls");
  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
    box.focus();
  });
  if (answer !== "ok") return;
  const urls = box.value.split(/\s+/).map((u) => u.trim()).filter((u) => u);
  if (!urls.length) {
    status("No addresses given");
    return;
  }
  if (!(await offerToSave("Open another score"))) {
    status("Not opened: the score is as it was");
    return;
  }
  if (await openScans(null, urls)) box.value = "";
}

/* ---------- passwords ---------- */

// askingPassword says a password is being asked for already, so that the
// info that keeps arriving while the window is open does not ask again.
let askingPassword = false;

// passwordHeader is how a password travels with a request: in a header and
// not in the address, which gets written in logs.
function passwordHeader(password) {
  return password ? { "X-Gscore-Password": password } : {};
}

// openWithPassword runs an open, asking for the password as often as the
// server says one is needed or the one given was wrong. It hands back the
// response that was not about passwords, or null where the asking was
// given up.
async function openWithPassword(attempt) {
  let password = "";
  let note = "This score is protected by a password.";
  for (;;) {
    const res = await attempt(password);
    if (res.status !== 401 || !res.headers.get("X-Needs-Password")) return res;
    if (password) note = "That is not the password.";
    const given = await ask({
      title: "Password", label: "Password", note, secret: true,
    });
    if (given === null || given === "") return null;
    password = given;
  }
}

/* ---------- work left unsaved ---------- */

// offerRecovery offers back what gscore was stopped without saving: a crash,
// the power, the application quit without being asked. The core kept a copy
// of each score as it changed (see autosave.go); here, once, as gscore
// starts, the person is asked what to do with them.
//
// Asked by the first score's editor and no other, so that ten tabs coming up
// ask once rather than ten times.
async function offerRecovery() {
  if (tabSession) return;
  let list = [];
  try {
    const res = await fetch("/api/recovery");
    if (!res.ok) return; // a page, with no disk to have kept anything on
    list = (await res.json()).scores || [];
  } catch (_) {
    return;
  }
  if (!list.length) return;

  const one = list.length === 1;
  const name = (s) => s.title || (s.filename ? s.filename.split("/").pop() : t("an untitled score"));
  const when = (s) => {
    const d = new Date(s.saved);
    return isNaN(d) ? "" : " — " + d.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
  };
  const answer = await ask({
    title: t("Unsaved work"),
    label: t("What to do with it"),
    note: t(one ? "Gscore stopped before this score was saved:" : "Gscore stopped before these scores were saved:") +
      " " + list.map((s) => name(s) + when(s)).join("; "),
    options: [
      { value: "open", label: t(one ? "Open it" : "Open them") },
      { value: "discard", label: t(one ? "Throw it away" : "Throw them away") },
      { value: "later", label: t("Decide next time") },
    ],
  });

  if (answer === "discard") {
    for (const s of list) {
      await fetch("/api/recovery?discard=" + encodeURIComponent(s.id), { method: "POST" }).catch(() => {});
    }
    status(t(one ? "The unsaved score was thrown away" : "The unsaved scores were thrown away"));
    return;
  }
  if (answer !== "open") return;

  // The first goes into the empty score gscore opened on, where it is
  // still empty, rather than a tab beside a blank one nobody wants.
  let here = !!state.info?.pristine;
  let opened = 0, intoThis = false;
  for (const s of list) {
    const into = here ? "&into=default" : "";
    const res = await openWithPassword((password) =>
      fetch("/api/recovery?open=" + encodeURIComponent(s.id) + into, {
        method: "POST", headers: passwordHeader(password),
      }));
    if (!res) continue; // its password was not given: it is offered again next time
    if (!res.ok) {
      await couldNotOpen((await res.text()).trim());
      continue;
    }
    const d = await res.json().catch(() => ({}));
    if (d.session === "default") intoThis = true;
    here = false;
    opened++;
  }
  if (intoThis) await reopen();
  await tabsHost?.sync?.();
  if (opened) {
    status(t(opened === 1 ? "Recovered: save it to keep it" : "Recovered: save them to keep them"));
  }
}

// offerToSave asks what to do with unsaved changes before the score is
// replaced: save them first, throw them away, or stay. Answers true when it
// is all right to go on — nothing unsaved, saved now, or let go on purpose.
async function offerToSave(doing) {
  if (state.readOnly || !state.info?.unsaved) return true;
  const dlg = $("#unsaved");
  if (!dlg) return false;
  const name = state.info?.filename ? state.info.filename.split("/").pop() : t("this score");
  $("#unsaved-what").textContent =
    `${t(doing)}: ${name} ${t("has changes that are not saved.")}`;
  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  if (answer === "discard") return true;
  if (answer !== "ok") return false;
  await saveScore(false);
  await loadInfo();
  // A save given up — the panel cancelled, the write refused — is not a
  // save, and the changes are still the only copy.
  return !state.info?.unsaved;
}

// saveLockDialog asks, on Save as, whether the .gscore is saved open or
// locked under a password, and answers with the query and the headers the
// save carries — or null where the saving was given up. A score opened
// locked keeps its password unless a new one is typed or it is saved open.
async function saveLockDialog() {
  const dlg = $("#savelock");
  if (!dlg) return { query: "", headers: {} };
  const locked = !!state.info?.protected;
  const choice = () => dlg.querySelector('input[name="savelock"]:checked')?.value;
  const radio = dlg.querySelector(`input[name="savelock"][value="${locked ? "locked" : "open"}"]`);
  if (radio) radio.checked = true;
  $("#savelock-pw").value = "";
  $("#savelock-again").value = "";
  $("#savelock-kept").hidden = !locked;
  const fields = $("#savelock-fields");
  const show = () => { fields.hidden = choice() !== "locked"; };
  show();
  for (const r of dlg.querySelectorAll('input[name="savelock"]')) r.onchange = show;
  for (;;) {
    const answer = await new Promise((resolve) => {
      const done = () => {
        dlg.removeEventListener("close", done);
        resolve(dlg.returnValue);
      };
      dlg.addEventListener("close", done);
      dlg.showModal();
    });
    if (answer !== "ok") return null;
    if (choice() !== "locked") return { query: "lock=0", headers: {} };
    const pw = $("#savelock-pw").value;
    if (!pw && locked) return { query: "lock=1", headers: {} };
    if (!pw) {
      status("Type the password, or save it open");
      continue;
    }
    if (pw !== $("#savelock-again").value) {
      status("The two passwords are not the same");
      continue;
    }
    return { query: "lock=1", headers: passwordHeader(pw) };
  }
}

// openScore asks the system for a file when gscore is running as an
// application, and falls back to the browser's own picker when it is served.
// The native window has no file panel behind <input type="file">, so that
// element alone would do nothing at all.
async function openScore() {
  if (!(await offerToSave("Open another score"))) {
    status("Not opened: the score is as it was");
    return;
  }
  if (state.info?.local) {
    status("Choose a score…");
    try {
      // ask=1: a PDF that could be read either way comes back as a
      // question rather than being opened one way or the other.
      const res = await fetch("/api/pickfile?ask=1", { method: "POST" });
      if (res.ok) {
        const d = await res.json();
        if (d.cancelled) {
          status("Ready");
          return;
        }
        if (d.error) {
          await couldNotOpen(d.error);
          return;
        }
        // Several pictures of pages: they are put in order first, then
        // read as one score.
        if (d.status === "pages") {
          await readPagesInOrder(d.pages);
          return;
        }
        // A PDF with a choice to make: asked, then opened by its path,
        // with the reading's progress shown.
        if (d.status === "choose") {
          const how = await pdfReaderDialog(d);
          if (!how) {
            status("Ready");
            return;
          }
          await importByPath(d.filename, d.filename.split("/").pop(), how);
          return;
        }
        // From here on it is reading and laying out, which is the part that
        // takes the time. The panel itself was the person's own doing.
        busy("Opening " + d.filename + "…");
        try {
          await reopen();
        } finally {
          idle();
        }
        status("Opened " + d.filename);
        if (d.warning && await scanNoteDialog(d.warning)) {
          await importByPath(d.filename, d.filename.split("/").pop(), "glyphs");
          return;
        }
        if (isPDF(d.filename) && d.engraved !== false) tellAboutPDF();
        return;
      }
      // A file that was chosen and could not be read is not the same as
      // there being no panel to choose it with, and only one of them is
      // answered by offering another panel.
      //
      // Both fell through here, and in the application window the fallback
      // does nothing at all — there is no file panel behind the hidden
      // input, which is the whole reason the system is asked for a dialog.
      // So picking a Finale file told the person nothing: the panel closed,
      // no score arrived, and the status line still read "Choose a score…".
      // The server had said why in the answer that was thrown away.
      if (res.status !== 501) {
        await couldNotOpen(((await res.text()).trim() || res.statusText));
        return;
      }
    } catch (_) {
      /* no answer at all: the browser picker is the next thing to try */
    }
  }
  // The browser's own picker answers after this has returned, so a tab
  // opened for the file cannot tell from here whether one is coming. See
  // startTab.
  choosingInThePage = true;
  $("#file-input").click();
}

// freeTheFilePanels lets a file be chosen.
//
// accept is a list of extensions, and it was a guess at what gscore reads
// made in the one place that does not know: the browser. It was wrong twice.
// On iOS the list is turned into types the system has heard of, and it has
// heard of none of ours — .mscz, .gscore, .abc, .nwctxt and .sf2 are nobody's
// registered type — so the Files panel opened with every score greyed out and
// an iPhone could not open a score at all. On a desktop it is a filter, which
// is pleasant until the file you want is a kind gscore has just learned to
// read, or one you want to try: a .musx sitting in Downloads, greyed out,
// with nothing to say why.
//
// So the panel offers everything and the importers answer. They are where
// the knowledge is, they say what they cannot read and why — "export it from
// Finale as MusicXML" — and a sentence beats a file that cannot be clicked.
function freeTheFilePanels() {
  document.querySelectorAll('input[type="file"][accept]')
    .forEach((input) => input.removeAttribute("accept"));
}

function setupFileInput() {
  freeTheFilePanels();
  $("#file-input").addEventListener("change", async (e) => {
    await openChosen([...e.target.files]);
    e.target.value = "";
  });
  $("#pdf-input")?.addEventListener("change", async (e) => {
    await openChosen([...e.target.files]);
    e.target.value = "";
  });
  $("#images-input")?.addEventListener("change", async (e) => {
    await openChosen([...e.target.files]);
    e.target.value = "";
  });

  // A score dropped anywhere on the page opens, because a score dropped
  // anywhere on the page must not be followed.
  //
  // This listened on the canvas alone, and what a browser does with a file
  // dropped on a page it has not been told about is open the file. Dropping
  // a score on the toolbar, on the menus, or in the margin beside the music
  // took the editor away to it — and from a page served over https the
  // browser then refused the file:// it had just been sent to: "Security
  // Error: Content at https://gscore.music/app/ may not load
  // or link to file:///". The score did not open and the editor was gone.
  //
  // The window takes it instead, so there is nowhere on the page that is
  // not handled. preventDefault on dragover is what says the page will
  // deal with the drop; without it the drop never arrives.
  window.addEventListener("dragover", (e) => e.preventDefault());
  window.addEventListener("drop", async (e) => {
    e.preventDefault();
    const files = [...(e.dataTransfer?.files || [])];
    if (!files.length) return;
    if (!(await offerToSave("Open another score"))) {
      status("Not opened: the score is as it was");
      return;
    }
    await openChosen(files);
  });
}

/* ---------- templates ---------- */

// templateGallery is File ▸ New: a picture of the first page of every
// template, grouped, and a search over all of them. What is chosen becomes
// a new, untitled score. See templates.go.
//
// Blank is the first card and is where the cursor starts, so Enter and a
// click straight away still give what New always gave.
async function templateGallery() {
  const res = await fetch("/api/templates").catch(() => null);
  if (!res || !res.ok) {
    await newFromTemplate("builtin:blank");
    return;
  }
  const d = await res.json();
  const dlg = $("#templates");
  const list = $("#templates-list");
  const search = $("#templates-search");
  list.innerHTML = "";
  search.value = "";

  const cards = [];
  let chosen = null;
  const card = (id, name, words) => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "templates-card";
    b.dataset.id = id;
    b.dataset.words = [name, ...words].join(" ").toLowerCase();
    const page = document.createElement("div");
    page.className = "templates-page";
    const label = document.createElement("span");
    label.className = "templates-name";
    label.textContent = name;
    b.append(page, label);
    b.addEventListener("click", () => {
      chosen = id;
      dlg.close();
    });
    cards.push(b);
    return b;
  };
  const section = (title, sub) => {
    const s = document.createElement("section");
    s.className = "templates-section";
    if (title) {
      const h = document.createElement(sub ? "h4" : "h3");
      h.textContent = title;
      s.append(h);
    }
    const grid = document.createElement("div");
    grid.className = "templates-grid";
    s.append(grid);
    list.append(s);
    return grid;
  };

  // Blank, and the built-in ones with no group.
  const top = section("");
  for (const it of d.builtin.filter((x) => !x.category)) {
    top.append(card(it.id, t(it.name), []));
  }
  // Somebody's own, before what gscore ships: they made them to use. The
  // ones at the top of the folder, then one heading for each section.
  const mine = d.mine || [];
  if (mine.length) {
    let grid = null;
    let at = null;
    for (const m of mine) {
      if (grid === null || m.section !== at) {
        at = m.section;
        grid = section(m.section ? `${t("My templates")} › ${m.section}` : t("My templates"));
      }
      grid.append(card(m.id, m.name, [t("My templates"), m.section || ""]));
    }
  }
  for (const cat of d.categories) {
    const grid = section(t(cat));
    for (const it of d.builtin.filter((x) => x.category === cat)) {
      grid.append(card(it.id, t(it.name), [t(cat), cat, ...(it.instruments || []).map(t)]));
    }
  }
  $("#templates-folder").textContent = d.folder
    ? `${t("Your templates are kept in")} ${d.folder}`
    : "";

  // The pictures, as they come into view: there are fifty of them and most
  // are never scrolled to.
  const load = async (b) => {
    const page = b.querySelector(".templates-page");
    if (page.dataset.loaded) return;
    page.dataset.loaded = "1";
    const r = await fetch("/api/templatepreview?id=" + encodeURIComponent(b.dataset.id)).catch(() => null);
    if (r && r.ok) page.innerHTML = await r.text();
  };
  let seen = null;
  if (typeof IntersectionObserver === "function") {
    seen = new IntersectionObserver((entries) => {
      for (const e of entries) {
        if (e.isIntersecting) {
          seen.unobserve(e.target);
          void load(e.target);
        }
      }
    }, { root: list, rootMargin: "200px" });
    cards.forEach((b) => seen.observe(b));
  } else {
    cards.forEach((b) => void load(b));
  }

  // The search: every word somewhere in the card's name, its section or
  // its instruments.
  search.oninput = () => {
    const words = search.value.toLowerCase().split(/\s+/).filter(Boolean);
    let any = false;
    for (const b of cards) {
      const show = words.every((w) => b.dataset.words.includes(w));
      b.hidden = !show;
      any = any || show;
    }
    for (const s of list.querySelectorAll(".templates-section")) {
      s.hidden = ![...s.querySelectorAll(".templates-card")].some((b) => !b.hidden);
    }
    $("#templates-none").hidden = any;
  };
  // Enter in the search takes the first that is left.
  search.onkeydown = (e) => {
    if (e.key !== "Enter") return;
    e.preventDefault();
    const first = cards.find((b) => !b.hidden);
    if (first) first.click();
  };
  $("#templates-close").onclick = () => dlg.close();
  $("#templates-none").hidden = true;

  await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve();
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
    search.focus();
  });
  if (seen) seen.disconnect();
  if (!chosen) {
    status("Not started: the score is as it was");
    return;
  }
  if (await newFromTemplate(chosen)) await newScoreNames();
}

// newFromTemplate starts the new score, and says whether it did.
async function newFromTemplate(id) {
  const res = await fetch("/api/newfrom?id=" + encodeURIComponent(id), { method: "POST" });
  if (!res.ok) {
    status("Could not start it: " + (await res.text()).trim());
    return false;
  }
  await reopen();
  status(id === "builtin:blank" ? "New score" : "New score from the template");
  return true;
}

// NEW_SCORE_NAMES are the title block's words a new score is asked for,
// by the name the header endpoint and the score's info both use.
const NEW_SCORE_NAMES = ["title", "subtitle", "composer", "lyricist", "copyright"];

// newScoreNames asks what a score just started is called and who wrote it.
//
// Filled in with whatever the template already says, and only what is
// changed is sent: a template's title set in its own type keeps it unless
// somebody types over it. Not while the first-score guide is up, which
// asks for the title and composer itself, a few steps later.
async function newScoreNames() {
  const dlg = $("#newscore");
  if (!dlg || (typeof firstScore !== "undefined" && firstScore.open)) return;
  const info = state.info || {};
  for (const name of NEW_SCORE_NAMES) {
    $("#newscore-" + name).value = info[name] || "";
  }
  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.returnValue = "";
    dlg.showModal();
    $("#newscore-title").focus();
  });
  if (answer !== "ok") return;
  const p = new URLSearchParams();
  for (const name of NEW_SCORE_NAMES) {
    const v = $("#newscore-" + name).value.trim();
    if (v !== (info[name] || "")) p.set(name, v);
  }
  if (![...p.keys()].length) return;
  const res = await fetch("/api/header?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    status("Could not name it: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status(p.get("title") || info.title || "New score");
}

// saveTemplateDialog keeps the score as a template, under a name and in a
// section: a folder of Gscore/Templates, made if it is not there.
async function saveTemplateDialog() {
  const res = await fetch("/api/templates").catch(() => null);
  const d = res && res.ok ? await res.json() : {};
  if (!d.canSave) {
    status("Templates are kept on the computer gscore runs on, and there is none here");
    return;
  }
  const dlg = $("#savetemplate");
  const name = $("#savetemplate-name");
  const section = $("#savetemplate-section");
  const exists = $("#savetemplate-exists");
  name.value = state.info?.title || "";
  section.value = "";
  exists.hidden = true;
  const options = $("#savetemplate-sections");
  options.innerHTML = "";
  for (const s of d.sections || []) {
    const o = document.createElement("option");
    o.value = s;
    options.append(o);
  }

  let replace = false;
  for (;;) {
    const answer = await new Promise((resolve) => {
      const done = () => {
        dlg.removeEventListener("close", done);
        resolve(dlg.returnValue);
      };
      dlg.addEventListener("close", done);
      dlg.returnValue = "";
      dlg.showModal();
      name.focus();
      name.select();
    });
    if (answer !== "ok") {
      status("Ready");
      return;
    }
    const p = new URLSearchParams({ name: name.value, section: section.value });
    if (replace) p.set("replace", "1");
    const r = await fetch("/api/savetemplate?" + p.toString(), { method: "POST" });
    if (r.status === 409) {
      // Said in the box, and the next Save replaces it.
      exists.hidden = false;
      replace = true;
      continue;
    }
    if (!r.ok) {
      status("Could not save it: " + (await r.text()).trim());
      return;
    }
    const got = await r.json();
    status(`${t("Saved as a template")}: ${got.section ? got.section + " › " : ""}${got.name}`);
    return;
  }
}

/* ---------- fonts ---------- */

// fontsDialog is Score ▸ Fonts: the font the music is drawn in and the face
// the chord symbols are set in. See fonts.go.
async function fontsDialog() {
  const dlg = $("#fonts");
  const music = $("#fonts-music");
  const chords = $("#fonts-chords");
  music.value = state.info?.musicFont || "";
  chords.value = state.info?.chordFont || "";
  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.returnValue = "";
    dlg.showModal();
    music.focus();
  });
  if (answer !== "ok") {
    status("Ready");
    return;
  }
  const p = new URLSearchParams({ music: music.value, chords: chords.value });
  const res = await fetch("/api/fonts?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    status("Could not set them: " + (await res.text()).trim());
    return;
  }
  await reload();
  status(`${t("Music in")} ${music.value || "Bravura"}, ${t("chord symbols in")} ` +
    (chords.value || t("the score's own type")));
}
