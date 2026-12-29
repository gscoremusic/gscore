/*
 * app-layout.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Finding words and changing them, where the lines of music end, and how the bars are numbered.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- finding words, and changing them ---------- */

// findDialog finds words anywhere in the score and can change them all.
//
// The matches are listed as they are typed rather than on a button,
// because "replace all" without having seen what all of it is is how
// somebody renames an instrument and silently rewrites a lyric that
// happened to contain the same letters. The list says what will be
// changed before anything is.
async function findDialog() {
  const dlg = $("#find");
  const what = $("#find-what");
  const with_ = $("#find-with");
  const fold = $("#find-case");
  const list = $("#find-hits");

  const show = (hits) => {
    list.innerHTML = "";
    if (!hits.length) {
      list.innerHTML = `<p class="small">${t("Nothing found.")}</p>`;
      return;
    }
    const head = document.createElement("p");
    head.className = "small";
    head.textContent = `${hits.length} ${hits.length === 1
      ? t("place") : t("places")}`;
    list.appendChild(head);
    // The first twenty. A score with four hundred lyrics matching "the"
    // would otherwise build four hundred rows nobody reads, and the
    // count above already says how many there are.
    for (const h of hits.slice(0, 20)) {
      const row = document.createElement("div");
      row.className = "find-hit";
      const where = document.createElement("span");
      where.className = "find-where";
      where.textContent = h.measure >= 0
        ? `${t(h.where)} · ${t("bar")} ${barNumberOf(h.measure)}`
        : t(h.where);
      row.appendChild(where);
      const text = document.createElement("span");
      text.textContent = h.text;
      row.appendChild(text);
      list.appendChild(row);
    }
    if (hits.length > 20) {
      const more = document.createElement("p");
      more.className = "small";
      more.textContent = `… ${t("and")} ${hits.length - 20} ${t("more")}`;
      list.appendChild(more);
    }
  };

  const look = async () => {
    const q = what.value;
    if (!q) {
      list.innerHTML = "";
      return;
    }
    const p = new URLSearchParams({ q });
    if (fold.checked) p.set("case", "1");
    const res = await fetch("/api/find?" + p.toString());
    if (!res.ok) {
      list.innerHTML = "";
      return;
    }
    show((await res.json()).hits || []);
  };

  what.oninput = () => void look();
  fold.onchange = () => void look();
  what.value = "";
  with_.value = "";
  list.innerHTML = "";

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
    what.focus();
  });
  if (answer !== "ok" || !what.value) {
    status("Ready");
    return;
  }

  const p = new URLSearchParams({ q: what.value, with: with_.value });
  if (fold.checked) p.set("case", "1");
  const res = await fetch("/api/find?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not replace: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  await refreshScore();
  markSelection();
  status(d.changed
    ? `Changed ${d.changed} ${d.changed === 1 ? "place" : "places"}`
    : "Nothing to change");
}

/* ---------- where the lines of music end ---------- */

// systemsDialog lays the bars out so many to a line, or lets them reflow.
//
// The two buttons are the two things anybody wants here and they are
// opposites, which is why both are on the window rather than one being
// hidden behind the other: having said "four to a line" there has to be a
// way back, and hunting for it among the breaks you just made is not one.
async function systemsDialog() {
  const dlg = $("#systems");
  const fit = $("#systems-fit");
  const from = $("#systems-from");
  const to = $("#systems-to");
  const says = $("#systems-says");

  const bars = state.hits.reduce((n, h) => Math.max(n, h.measure + 1), 0);
  if (!bars) {
    status("There is nothing written yet");
    return;
  }
  const where = movementHere();
  from.max = to.max = String(bars);
  from.value = String(barNumberOf(state.selection?.measure ?? 0));
  to.value = String(barNumberOf(bars - 1));

  const show = (d) => {
    const n = (d.breaks || []).length;
    says.textContent = n
      ? `${n} ${n === 1 ? t("line is set where it is") : t("lines are set where they are")}`
      : t("The bars are laid out as they fall.");
  };

  const read = await fetch("/api/systems");
  if (!read.ok) {
    tellRefusal("Could not read the layout");
    return;
  }
  show(await read.json());

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  if (answer !== "ok" && answer !== "clear") {
    status("Ready");
    return;
  }

  // The fields ask for bars by the names the score calls them; the
  // endpoint wants the indices they are stored under.
  const p = new URLSearchParams({
    from: String(barIndexOf(Number(from.value), where)),
    to: String(barIndexOf(Number(to.value), where)),
  });
  // Clearing first either way: laying out afresh means forgetting what
  // was there, not adding to it.
  p.set("clear", "1");
  if (answer === "ok") p.set("fit", fit.value);

  const res = await fetch("/api/systems?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not lay it out: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  await refreshScore();
  markSelection();
  status(answer === "ok"
    ? `${fit.value} bars to a line, from bar ${from.value} to ${to.value}`
    : "The bars will fall where they will again");
  show(d);
}

/* ---------- how the bars are numbered ---------- */

// numberingDialog settles where the bar numbers are printed.
//
// Three things, and the third is a different shape from the other two: how
// often and whether boxed belong to the score, while starting the count
// again belongs to a bar. So the window has a list of the restarts already
// written, each of which can be taken away — without it there would be no
// way to find one again except by scrolling the score looking for a number
// that goes backwards.
async function numberingDialog() {
  const dlg = $("#numbering");
  const every = $("#numbering-every");
  const boxed = $("#numbering-boxed");
  const overSymbols = $("#numbering-symbols");
  const at = $("#numbering-at");
  const number = $("#numbering-number");
  const list = $("#numbering-list");

  const show = (d) => {
    every.value = String(d.every || 0);
    boxed.checked = !!d.boxed;
    if (overSymbols) overSymbols.checked = !!d.notOverSymbols;
    const bars = Object.keys(d.restarts || {})
      .map(Number).sort((a, b) => a - b);
    list.innerHTML = "";
    if (!bars.length) {
      list.textContent = t("The count runs straight through.");
      return;
    }
    for (const bar of bars) {
      const row = document.createElement("div");
      row.className = "tempo-bar";
      const says = document.createElement("span");
      // The bar as the editor names it, which is not the same as the index
      // it is stored under: a piece with an upbeat counts from zero.
      says.textContent = `${t("Bar")} ${barNumberOf(bar)} → ${d.restarts[bar]}`;
      row.appendChild(says);
      const drop = document.createElement("button");
      drop.type = "button";
      drop.className = "linklike";
      drop.textContent = t("Remove");
      drop.onclick = () => void send({ at: String(bar), number: "none" });
      row.appendChild(drop);
      list.appendChild(row);
    }
  };

  const send = async (params) => {
    const res = await fetch("/api/numbering?" + new URLSearchParams(params),
                            { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not set it: " + (await res.text()).trim());
      return false;
    }
    show(await res.json());
    await refreshScore();
    return true;
  };

  // How often and whether boxed take effect as they are changed, because
  // what they do is only visible on the page behind the window.
  every.onchange = () => void send({ every: every.value });
  boxed.onchange = () => void send({ boxed: boxed.checked ? "1" : "0" });
  if (overSymbols) {
    overSymbols.onchange = () => void send(
      { notoversymbols: overSymbols.checked ? "1" : "0" });
  }

  const res = await fetch("/api/numbering");
  if (!res.ok) {
    tellRefusal("Could not read the numbering");
    return;
  }
  show(await res.json());
  at.value = String(barNumberOf(state.selection?.measure ?? 0));
  // Left empty on purpose. Enter confirms this window, and somebody who
  // opened it to change how often the numbers are printed should not get
  // a restart written at whatever bar they happened to be standing on.
  number.value = "";

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  if (answer !== "ok" || number.value.trim() === "") {
    status("Ready");
    return;
  }
  // The field asks for the bar by the name the score calls it; the
  // endpoint wants the index it is stored under. The same conversion the
  // Go-to-measure dialog uses, and within the movement the cursor is in,
  // because that is what the number in the field means to the person who
  // typed it.
  const bar = barIndexOf(Number(at.value), movementHere());
  if (!Number.isInteger(bar) || bar < 0) {
    status(`There is no bar ${at.value}`);
    return;
  }
  if (await send({ at: String(bar), number: number.value })) {
    status(`Bar ${at.value} is now called ${number.value}`);
  }
}
