/*
 * app-symbols.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Drawing a symbol.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- drawing a symbol ---------- */

// gscore drew all 287 of its symbols as XPM files — grids of characters anyone
// could edit in a text editor. This is that, with a mouse: the only way to get
// a mark onto the page that no music font carries.

// picture is the file an imported symbol was made from, kept so that the
// size selector can ask for it again at another size. Cleared when the grid
// is emptied, because then there is nothing to zoom.
const draw = { size: 16, pixels: null, scale: 0.125, painting: false,
  erase: false, picture: null };

function drawInit(size) {
  draw.size = size;
  draw.pixels = new Int8Array(size * size);
  drawRender();
}

function drawRender() {
  const c = $("#sym-canvas");
  const ctx = c.getContext("2d");
  const n = draw.size;
  const cell = c.width / n;

  ctx.clearRect(0, 0, c.width, c.height);
  ctx.fillStyle = "#fff";
  ctx.fillRect(0, 0, c.width, c.height);

  // The grid, faint, so the pixels can be counted.
  ctx.strokeStyle = "#e2e0dc";
  ctx.lineWidth = 1;
  for (let i = 0; i <= n; i++) {
    const p = Math.round(i * cell) + 0.5;
    ctx.beginPath(); ctx.moveTo(p, 0); ctx.lineTo(p, c.height); ctx.stroke();
    ctx.beginPath(); ctx.moveTo(0, p); ctx.lineTo(c.width, p); ctx.stroke();
  }

  // Where the staff line falls, which is the symbol's own origin.
  ctx.strokeStyle = "#2f6f9f";
  ctx.setLineDash([4, 4]);
  const mid = Math.round(c.height / 2) + 0.5;
  ctx.beginPath(); ctx.moveTo(0, mid); ctx.lineTo(c.width, mid); ctx.stroke();
  ctx.setLineDash([]);

  ctx.fillStyle = "#000";
  for (let y = 0; y < n; y++) {
    for (let x = 0; x < n; x++) {
      if (draw.pixels[y * n + x]) {
        ctx.fillRect(Math.round(x * cell), Math.round(y * cell),
                     Math.ceil(cell), Math.ceil(cell));
      }
    }
  }
}

function drawPaintAt(e) {
  const c = $("#sym-canvas");
  const r = c.getBoundingClientRect();
  const n = draw.size;
  const x = Math.floor(((e.clientX - r.left) / r.width) * n);
  const y = Math.floor(((e.clientY - r.top) / r.height) * n);
  if (x < 0 || y < 0 || x >= n || y >= n) return;
  draw.pixels[y * n + x] = draw.erase ? 0 : 1;
  drawRender();
}

function setupDrawing() {
  const c = $("#sym-canvas");
  c.addEventListener("pointerdown", (e) => {
    draw.painting = true;
    draw.erase = e.altKey;
    c.setPointerCapture(e.pointerId);
    drawPaintAt(e);
  });
  c.addEventListener("pointermove", (e) => {
    if (draw.painting) drawPaintAt(e);
  });
  c.addEventListener("pointerup", () => { draw.painting = false; });

  $("#sym-size").addEventListener("change", async (e) => {
    const size = Number(e.target.value);
    // With a picture in hand the size is how large to draw it, not a
    // reason to throw it away: refitPicture asks for it again at that
    // size and only an empty grid starts over.
    if (await refitPicture(size)) return;
    drawInit(size);
  });
  $("#sym-scale").addEventListener("change", (e) => { draw.scale = Number(e.target.value); });
  $("#sym-clear").addEventListener("click", () => {
    draw.picture = null;
    drawInit(draw.size);
  });
  $("#sym-import").addEventListener("click", () => void importPicture());

  $("#pack-file").addEventListener("change", async (e) => {
    const file = e.target.files[0];
    if (!file) return;
    const res = await fetch("/api/importsymbols", {
      method: "POST", body: await file.arrayBuffer(),
    });
    if (!res.ok) {
      tellRefusal("Could not import: " + (await res.text()).trim());
      return;
    }
    await afterPackImport(await res.json());
    e.target.value = "";
  });

  $("#sym-file").addEventListener("change", async (e) => {
    const file = e.target.files[0];
    if (!file) return;
    const bytes = await file.arrayBuffer();
    const res = await fetch(
      "/api/symbolimport?fit=" + encodeURIComponent($("#sym-size").value),
      { method: "POST", body: bytes });
    if (!res.ok) {
      tellRefusal("Could not read that picture: " + (await res.text()).trim());
      return;
    }
    // Kept, so the size selector can ask for it again at another size
    // without the file being found a second time.
    draw.picture = { bytes, name: file.name };
    usePicture(await res.json(), file.name);
    e.target.value = "";
  });

  $("#sym-name").addEventListener("input", () => symbolNameIsFine());
  $("#sym-save").addEventListener("click", () => void saveDrawnSymbol());
}

// importPicture asks for a picture to trace a symbol from.
//
// Through the native dialog where there is one. The window has a hidden
// file box for this, and in the native shell clicking it does nothing at
// all: <input type="file"> needs the shell to put a panel up and this one
// does not, so the button sat there doing nothing with no way to tell
// why. The same route the symbol packs already take.
async function importPicture() {
  if (state.info?.local) {
    // Fitted to the grid that is set, the same as the file box asks for.
    // Without it the picture came back at its own size and was laid into
    // the grid corner-first, so a wide drawing arrived as its left-hand
    // end — which is what it did, because only the browser's half of this
    // was given a size to fit.
    const res = await fetch(
      "/api/pickfile?picture=1&fit=" + encodeURIComponent($("#sym-size").value),
      { method: "POST" });
    if (res.ok) {
      const d = await res.json();
      if (!d.cancelled) {
        // The bytes come back with it, so the size selector can ask for
        // the picture again without the dialog opening a second time.
        if (d.source) {
          draw.picture = { bytes: base64Bytes(d.source), name: d.name || "" };
        }
        usePicture(d, d.name || "");
      } else {
        status("Ready");
      }
      return;
    }
    // Served rather than local, or no dialog to be had: fall through to
    // the file box, which is what a browser answers with.
  }
  $("#sym-file").click();
}

// usePicture puts an imported picture onto the drawing canvas.
function usePicture(d, filename) {
  // The grid it came back fitted to, or the smallest the editor offers
  // that holds it whole.
  const n = Math.max(d.w, d.h);
  const choices = [12, 16, 24, 32, 48].filter((v) => v >= n);
  const size = choices.length ? choices[0] : 48;
  drawInit(size);
  // And the selector says so. It used to go on showing whatever it was
  // set to while the grid under it was another size entirely, which is
  // how a window saying "16 x 16" came to be drawn on a grid of 48.
  $("#sym-size").value = String(size);
  // Centred in the grid rather than jammed into the corner: a picture
  // scaled to fit is as wide or as tall as the grid but rarely both, and
  // the spare band belongs on both sides of it.
  const offX = Math.max(0, Math.floor((draw.size - d.w) / 2));
  const offY = Math.max(0, Math.floor((draw.size - d.h) / 2));
  for (let y = 0; y < d.h && y + offY < draw.size; y++) {
    for (let x = 0; x < d.w && x + offX < draw.size; x++) {
      draw.pixels[(y + offY) * draw.size + x + offX] = d.pixels[y * d.w + x];
    }
  }
  if (d.pixelSize) {
    draw.scale = d.pixelSize;
    $("#sym-scale").value = String(d.pixelSize);
  }
  const named = String(filename || "").replace(/\.[^.]+$/, "").replace(/[^\w-]+/g, "");
  if (!$("#sym-name").value && named) $("#sym-name").value = named;
  drawRender();
  status(filename
    ? `Imported ${filename} at ${d.w}\u00d7${d.h} — name it and save`
    : `Imported at ${d.w}\u00d7${d.h} — name it and save`);
}

// base64Bytes turns what the server sent back into bytes to post again.
function base64Bytes(b64) {
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out.buffer;
}

// refitPicture brings the imported picture back at another size.
//
// The grid selector is the zoom once a picture is in: choosing a larger
// grid asks the server for the picture scaled to it, rather than keeping
// the pixels there are and surrounding them with empty squares. The bytes
// are kept in the page so that zooming does not mean finding the file
// again.
async function refitPicture(size) {
  if (!draw.picture) return false;
  const res = await fetch("/api/symbolimport?fit=" + encodeURIComponent(size), {
    method: "POST", body: draw.picture.bytes,
  });
  if (!res.ok) {
    tellRefusal("Could not read that picture: " + (await res.text()).trim());
    return false;
  }
  const keep = $("#sym-name").value;
  usePicture(await res.json(), draw.picture.name);
  if (keep) $("#sym-name").value = keep;
  return true;
}

// symbolNameIsFine clears the complaint about the name as soon as it is
// being answered, so the box stops being red while somebody is typing.
function symbolNameIsFine() {
  $("#sym-name")?.classList.remove("wrong");
  const why = $("#sym-name-why");
  if (why) {
    why.hidden = true;
    why.textContent = "";
  }
}

// symbolNameIsWrong says why the window is not closing, beside the box it
// is about.
//
// Beside the box and not only in the status bar, and the window stays
// open: somebody who has just pressed Save is looking at the button they
// pressed, and a drawing that vanished along with the reason it would not
// save is a drawing they have to make again.
function symbolNameIsWrong(why) {
  const box = $("#sym-name");
  const said = $("#sym-name-why");
  if (said) {
    said.textContent = why;
    said.hidden = false;
  }
  if (box) {
    box.classList.add("wrong");
    box.focus();
    box.select();
  }
  status(why);
}

// saveDrawnSymbol keeps the drawing until it has somewhere to go.
async function saveDrawnSymbol() {
  const name = $("#sym-name").value.trim();
  if (!name) {
    symbolNameIsWrong("The symbol needs a name before it can be saved");
    return;
  }

  const send = (replace) => fetch(
    "/api/symbols" + (replace ? "?replace=1" : ""),
    {
      method: "POST",
      body: JSON.stringify({
        name,
        w: draw.size,
        h: draw.size,
        pixels: Array.from(draw.pixels),
        pixelSize: draw.scale,
        originX: 0,
        originY: draw.size / 2,
      }),
    });

  let res = await send(false);
  if (res.status === 409) {
    // A name already taken. The one that would go is a symbol they drew
    // earlier and may already have used, so it is their decision.
    const sure = await confirmThat({
      title: `There is already a symbol called ${name}`,
      note: "Replacing it changes that symbol everywhere it has been " +
            "used, in this score and in any other.",
      ok: "Replace it",
    });
    if (!sure) {
      symbolNameIsWrong(`There is already a symbol called ${name} — ` +
        "give this one another name");
      return;
    }
    res = await send(true);
  }
  if (!res.ok) {
    symbolNameIsWrong("Could not save: " + (await res.text()).trim());
    return;
  }

  symbolNameIsFine();
  status("Saved the symbol " + name);
  $("#draw").close();
  await openPalette();
}

// The symbols the palette is showing, with their pictures, so that
// searching does not fetch them all again on every keystroke.
let paletteSymbols = [];

async function openPalette() {
  const list = await (await fetch("/api/symbols")).json();
  $("#palette-empty").hidden = list.length > 0;

  // Fetched rather than given as an <img src>. Running as a page there is no
  // server: requests are answered by the core compiled to WebAssembly, and
  // that can only intercept fetch — an <img> goes straight to the network
  // and finds nothing there.
  const pics = await Promise.all(
    list.map(async (s) => {
      const r = await fetch("/symbol.png?name=" + encodeURIComponent(s.name));
      return r.ok ? URL.createObjectURL(await r.blob()) : "";
    })
  );
  paletteSymbols = list.map((s, i) => ({ ...s, pic: pics[i] }));

  // A search box once there are more than a screenful. A folder of forty
  // marks is a folder somebody looks something up in; four is a row of
  // pictures and a box over it would only be in the way.
  const search = $("#palette-search");
  if (search) search.hidden = paletteSymbols.length < 8;
  const filter = $("#palette-filter");
  if (filter) {
    filter.value = "";
    filter.oninput = () => drawPalette(filter.value);
  }

  const folder = paletteSymbols.filter((s) => s.source === "folder").length;
  const note = $("#palette-folder");
  if (note) {
    note.textContent = folder
      ? `${folder} of these are in your symbols folder, so they are in every score you open.`
      : "";
  }

  drawPalette("");
  $("#palette").showModal();
}

// drawPalette fills the grid with whatever matches.
function drawPalette(query) {
  const q = String(query || "").trim().toLowerCase();
  const shown = q === ""
    ? paletteSymbols
    : paletteSymbols.filter((s) => s.name.toLowerCase().includes(q));

  const none = $("#palette-none");
  if (none) none.hidden = shown.length > 0 || paletteSymbols.length === 0;

  $("#palette-grid").innerHTML = shown
    .map(
      (s) => `<button class="palette-item" data-symbol="${escapeHTML(s.name)}">
        <img src="${s.pic}" alt="">
        <span>${escapeHTML(s.name)}</span>
        ${s.source === "folder" ? '<span class="from">folder</span>' : ""}
        ${s.source === "builtin" ? '<span class="from">built in</span>' : ""}
      </button>`
    )
    .join("");
  $$("#palette-grid .palette-item").forEach((b) =>
    b.addEventListener("click", () => insertSymbol(b.dataset.symbol))
  );
}

async function insertSymbol(name) {
  const sel = state.selection;
  if (!sel) {
    status("Click the bar to put it in first");
    return;
  }
  const p = new URLSearchParams({
    name,
    part: String(sel.part),
    measure: String(sel.measure),
    at: String(sel.at),
    attach: "1",
  });
  // Which line of music: a symbol put on a note of the second voice
  // belongs to that note, and a request that does not say which line is
  // answered about the first.
  withVoice(p, sel.voice);
  const res = await fetch("/api/insertsymbol?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not insert: " + (await res.text()).trim());
    return;
  }
  $("#palette").close();
  await refreshScore();
  status("Inserted " + name);
}

// A .gscore carries its symbols, so one can be used as a library: somebody
// draws a set of marks their music needs, saves it, and anyone can take them.
async function importSymbolPack() {
  if (state.info?.local) {
    const res = await fetch("/api/pickfile?symbols=1", { method: "POST" });
    if (res.ok) {
      const d = await res.json();
      if (!d.cancelled) {
        await afterPackImport(d);
        return;
      }
      status("Ready");
      return;
    }
  }
  $("#pack-file").click();
}

async function afterPackImport(d) {
  await loadInfo();
  await openPalette();
  status(`Imported ${d.added} symbols` + (d.replaced ? `, replaced ${d.replaced}` : ""));
}

async function exportSymbolPack() {
  if (state.info?.local) {
    let res = await fetch("/api/exportsymbols?dialog=1", { method: "POST" });
    if (res.ok) {
      let d = await res.json();
      if (d.needPath) {
        const where = await ask({
          title: "Share symbols", label: "Save to",
          value: d.suggested || "symbols.gscore",
          note: "The system's save panel would not open here, so type the path.",
        });
        if (where === null || where.trim() === "") {
          status("Ready");
          return;
        }
        res = await fetch("/api/exportsymbols?path=" + encodeURIComponent(where.trim()),
                          { method: "POST" });
        if (!res.ok) {
          tellRefusal("Could not share: " + (await res.text()).trim());
          return;
        }
        d = await res.json();
      }
      status(d.cancelled ? "Save cancelled" : `Shared ${d.symbols} symbols`);
      return;
    }
    tellRefusal("Could not share: " + (await res.text()).trim());
    return;
  }
  // Served rather than run: hand the file to the browser.
  const res = await fetch("/api/exportsymbols", { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not share: " + (await res.text()).trim());
    return;
  }
  const blob = await res.blob();
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = "symbols.gscore";
  a.click();
  URL.revokeObjectURL(a.href);
  status("Symbols downloaded");
}

// saveScore writes the score out: back where it came from, or wherever the
// save panel is told to put it.
//
// Save and Save as are the same work with one question between them, and the
// question is whether there is already an answer. A score opened from a file
// has one, and writing it back is what Save means everywhere else; a score
// that came from nowhere, or from a format gscore cannot write, falls
// through to the panel rather than refusing.
//
// Whether a .gscore carries a PDF of itself is not asked here. It is a
// setting, which is what it always was — a decision about the program, not
// about this file — and it used to be a second menu entry that had to be
// found and understood before the first one could be trusted.
// saveAs says to ask where this goes rather than writing it back where it
// came from, which is what Save as… means and what a score with no file of
// its own needs anyway.
//
// Not called "ask": that is the name of the window-asking helper, and a
// parameter of that name shadowed it — so the one path that needs to ask
// for a name, a browser with no system save panel, called a boolean and
// threw. Save did nothing at all there, and said nothing about why.
async function saveScore(saveAs, note = "") {
  const here = state.info?.filename || "";
  // What this save is called among the versions of the file, where
  // somebody said: see saveWithNote.
  const noted = note ? "note=" + encodeURIComponent(note) : "";

  // Save as is where a .gscore is locked or unlocked; a plain save keeps
  // the file as it was opened.
  let lock = { query: "", headers: {} };
  // Where the system's save panel asks about the password itself, it is
  // not asked before the panel as well.
  if (saveAs && !state.info?.savePanelLocks) {
    lock = await saveLockDialog();
    if (!lock) {
      status("Save cancelled");
      return;
    }
  }
  const withLock = (q) => [q, lock.query, noted].filter(Boolean).join("&");
  const saved = (where) => status(lock.query === "lock=1"
    ? "Saved " + where + " — locked under the password"
    : "Saved " + where);

  // Nowhere to write to: the file comes back and the browser asks where it
  // goes, so saving in a page is always a save-as. The bytes are the ones
  // the desktop would have written — the drawings and the PDF of the page
  // are in there, which the plain exporter does not carry.
  if (!state.info?.local && !state.info?.native) {
    const res = await saveRequest(withLock(""), "Saving…", lock.headers);
    if (!res.ok) {
      tellRefusal("Could not save: " + (await res.text()).trim());
      return;
    }
    const name = await keepFile(res, "score.gscore");
    await loadInfo();
    saved(name);
    return;
  }

  if (!saveAs && here) {
    const back = await saveRequest(withLock("path=" + encodeURIComponent(here)), "Saving…");
    if (back.ok) {
      const d = await back.json();
      await loadInfo();
      status("Saved " + d.path);
      return;
    }
    // gscore cannot write that format back. Ask where it should go instead.
  }
  let res = await saveRequest(withLock(""), "Saving…", lock.headers);
  if (!res.ok) {
    tellRefusal("Could not save: " + (await res.text()).trim());
    return;
  }
  let d = await res.json();

  // The system's save panel could not be shown. That is not a reason for the
  // menu entry to do nothing, which is what it did before: gscore asks for
  // the name itself and writes the file.
  if (d.needPath) {
    const where = await ask({
      title: "Save as .gscore",
      label: "Save to",
      value: d.suggested || "untitled.gscore",
      note: "The system's save panel would not open here, so type the path.",
    });
    if (where === null || where.trim() === "") {
      status("Ready");
      return;
    }
    res = await saveRequest(withLock("path=" + encodeURIComponent(where.trim())),
                          "Saving…", lock.headers);
    if (!res.ok) {
      tellRefusal("Could not save: " + (await res.text()).trim());
      return;
    }
    d = await res.json();
  }

  if (d.cancelled) {
    status("Save cancelled");
    return;
  }
  await loadInfo();
  saved(d.path);
}

// splitMeasure ends the bar where the cursor is.
async function splitMeasure() {
  const sel = state.selection;
  if (!sel || !sel.at) {
    status("Put the cursor where the bar should end");
    return;
  }
  const q = new URLSearchParams({
    part: String(sel.part), measure: String(sel.measure), at: String(sel.at),
  });
  withVoice(q, sel.voice);
  const res = await fetch("/api/splitmeasure?" + q.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not put a barline there: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status("Barline added");
}

// setTrackBarlines turns the arithmetic on a bar's length on and off.
//
// Turning it back on changes nothing that is already written: the bars that
// do not add up stay as they are, and only the next thing typed is moved
// along if it will not fit. That is the point of the switch — somebody
// typing in a piece of old music wants the program to stop correcting them
// for a while, not to be told later that it has gone back and tidied up.
async function setTrackBarlines(on) {
  const res = await fetch("/api/settings?trackBarlines=" + (on ? "1" : "0"),
                          { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not change that");
    return;
  }
  state.trackBarlines = on;
  markBarlineTick();
  status(on
    ? "Bars are kept to the meter — what will not fit moves into the next bar"
    : "Bars are left as written — notes stay in the bar they are typed in");
}

function markBarlineTick() {
  const t = $("#barline-tick");
  if (t) t.textContent = state.trackBarlines ? "✓" : "";
}

// settingsDialog is what gscore remembers between sessions.
// The notes, in the order the palette is indexed in: the scale spelled
// from C, which is model.Step's own order on the other side.
const NOTE_LETTERS = ["C", "D", "E", "F", "G", "A", "B"];

// noteColoursDialog turns the coloured noteheads on and off, and changes the
// colours.
//
// Everything in it takes effect as it is changed, with the score behind the
// window redrawn each time. There is nothing to confirm: what the colours
// look like is the whole question, and a window that hid the answer until it
// was closed would be asking somebody to choose blind. The one button that
// is not immediate is the one that puts the palette back, because that is
// the only thing in here that throws work away.
//
// The colours are sent to the server rather than kept in the page. They are
// remembered for the person and they have to reach the engraver, which is
// where the PDF and the printed page are drawn: a palette that lived in the
// browser would colour the screen and print black.
