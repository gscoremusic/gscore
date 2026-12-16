/*
 * app-versions.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The versions a file keeps of its score: saving with a note, saving
 * without being asked, and looking back.
 *
 * A .gscore that keeps its history is a git bundle as well as a container,
 * and every save of it is a commit — see internal/app/versions.go. Nothing
 * here knows that. What the page has is a list of saves, each with the time
 * it was made and what it was called, a drawing of any of them, and a way
 * back to one.
 *
 * A piece of the editor: see app.js for how the pieces fit.
 */

/* ---------- a save with a note on it ---------- */

// keepsVersions says whether a save of this score would be a version, and
// says why not on the status line where it would not.
function keepsVersions() {
  if (state.scoreHistory === false) {
    status(t("Versions are turned off in Settings, so there is nowhere to keep a note"));
    return false;
  }
  const here = state.info?.filename || "";
  if (here && !/\.gscore$/i.test(here)) {
    status(t("Only a .gscore keeps versions: save this score as one first"));
    return false;
  }
  return true;
}

// saveWithNote saves the score and asks first what to call the version.
//
// The only save that asks anything. Save itself is a keystroke that writes
// the file and says so, which is what makes it something to press without
// thinking; a version worth naming — the one before the cuts, the one that
// went to the printer — is the exception, and has a keystroke of its own.
async function saveWithNote() {
  if (!keepsVersions()) return;
  const note = await ask({
    title: t("Save with a note"),
    label: t("Note"),
    note: t("A line saying what this version is. It is kept with the save among the versions of the file."),
  });
  if (note === null) {
    status("Save cancelled");
    return;
  }
  await saveScore(false, note.trim());
}

/* ---------- saving without being asked ---------- */

// How often the page asks whether it is time. Whether it is, is the
// server's to say: it knows how long the score has had its changes.
const autosaveEvery = 20000;
let autosaveClock = 0;
let autosaving = false;

// autosaveOn says whether there is anything to ask about: autosave is set
// to something, and versions are kept for it to save into.
function autosaveOn() {
  return Number(state.autosave) > 0 && state.scoreHistory !== false;
}

// watchAutosave starts or stops asking, as the settings stand.
function watchAutosave() {
  if (autosaveOn() === !!autosaveClock) return;
  if (autosaveClock) {
    clearInterval(autosaveClock);
    autosaveClock = 0;
    return;
  }
  autosaveClock = setInterval(() => void autosaveNow(), autosaveEvery);
}

// autosaveNow asks the server to save the score if it is time, and says so
// where it did.
async function autosaveNow() {
  // Nor where there is no disk, or the score is only being read.
  if (autosaving || !autosaveOn() || state.readOnly || !state.info?.local) return;
  autosaving = true;
  try {
    const res = await fetch("/api/autosave", { method: "POST" });
    if (!res.ok) return; // said the next time somebody saves; tried again meanwhile
    const d = await res.json();
    if (!d.saved) return;
    await loadInfo();
    status(t("Autosaved") + " " + d.path);
  } catch (_) {
    // The server is away. So is everything else, and that is said elsewhere.
  } finally {
    autosaving = false;
  }
}

/* ---------- looking back ---------- */

// versionName is what a version is called: the note somebody put on it, or
// how it came to be saved.
function versionName(v) {
  if (v.noted) return v.message;
  return t(v.auto ? "Autosaved" : "Saved");
}

function versionTime(v) {
  const d = new Date(v.when);
  return isNaN(d) ? "" : d.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}

// versionsDialog lists the versions of the score, shows the one chosen and
// goes back to it if asked.
async function versionsDialog() {
  const dlg = $("#versions");
  const list = $("#versions-list");
  const page = $("#versions-page");
  const none = $("#versions-none");
  const go = $("#versions-restore");

  const res = await fetch("/api/versions");
  const got = res.ok ? await res.json() : { versions: [], kept: true };
  const versions = got.versions || [];

  list.innerHTML = "";
  page.innerHTML = "";
  let chosen = null;

  const show = async (v, row) => {
    chosen = v;
    for (const li of list.children) {
      li.classList.toggle("chosen", li === row);
      li.firstChild.setAttribute("aria-selected", li === row ? "true" : "false");
    }
    go.disabled = false;
    const r = await fetch("/api/versions/page?id=" + encodeURIComponent(v.id));
    const body = await r.text();
    if (chosen !== v) return; // another was chosen while this one was drawn
    if (r.ok) page.innerHTML = body;
    else page.textContent = body.trim();
  };

  const rows = [];
  for (const v of versions) {
    const row = document.createElement("li");
    const b = document.createElement("button");
    b.type = "button";
    b.setAttribute("role", "option");
    const what = document.createElement("span");
    what.className = "versions-what";
    what.textContent = versionName(v);
    const when = document.createElement("span");
    when.className = "versions-when";
    when.textContent = versionTime(v);
    b.append(what, when);
    b.addEventListener("click", () => void show(v, row));
    row.append(b);
    list.append(row);
    rows.push(row);
  }
  // Up and down the list, as a list is walked everywhere else.
  list.onkeydown = (e) => {
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    const at = versions.indexOf(chosen);
    const next = rows[at + (e.key === "ArrowDown" ? 1 : -1)];
    if (!next) return;
    e.preventDefault();
    next.firstChild.focus();
    void show(versions[rows.indexOf(next)], next);
  };

  const empty = versions.length === 0;
  $("#versions-body").hidden = empty;
  none.hidden = !empty;
  go.disabled = true;
  go.hidden = empty;
  if (empty) {
    none.textContent = got.kept
      ? t("No version yet. The first is made when this score is saved as a .gscore.")
      : t("No version is kept: the git bundle is turned off in Settings, under Files.");
  } else {
    void show(versions[0], rows[0]);
  }

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.returnValue = "";
    dlg.showModal();
  });
  page.innerHTML = "";
  if (answer !== "ok" || !chosen) return;

  const back = await fetch("/api/versions?restore=" + encodeURIComponent(chosen.id),
                           { method: "POST" });
  if (!back.ok) {
    status((await back.text()).trim());
    return;
  }
  // A different score on the screen, so the whole of it is read again.
  await reload();
  markHistory(true, false);
  status(`${t("Back at the version of")} ${versionTime(chosen)} — ${t("Undo brings back what was there")}`);
}
