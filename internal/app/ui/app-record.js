/*
 * app-record.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The instruments kept in the page, and recording: audio and video.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- instruments in the page ---------- */

// gscore running as a web page is the whole program: the core is compiled
// into it and answers its own requests. What it has not got is a disk, and a
// soundfont is thirty megabytes of somebody's recordings sitting on one.
//
// So the page fetches it once and keeps it in the browser's own store, which
// is what that store is for. After that it is loaded from there — no network,
// nothing to re-download — and handed to the core as bytes. Everything from
// that point is the same code that plays a soundfont on the desktop.

// instrumentStore is the cache the soundfont is kept in, named so that
// clearing it is an obvious thing to do and clears only this.
const instrumentStore = "gscore-instruments";
// And where the choice is remembered between visits.
const instrumentKey = "gscore-instrument-url";

const pageFont = { loaded: false, name: "", url: "" };

// canSound says whether gscore can play real instruments here at all.
function canSound() {
  return !!(state.info?.local || state.info?.inBrowser);
}

// storedInstrument is what was fetched last time, if the browser still has
// it. Nothing is downloaded here: a miss is a miss.
async function storedInstrument() {
  const url = (() => {
    try {
      return localStorage.getItem(instrumentKey) || "";
    } catch (_) {
      return "";
    }
  })();
  if (!url || !window.caches) return null;
  try {
    const cache = await caches.open(instrumentStore);
    const hit = await cache.match(url);
    if (!hit) return null;
    return { url, bytes: await hit.arrayBuffer() };
  } catch (_) {
    return null;
  }
}

// loadStoredInstruments hands the core whatever the browser already has.
//
// Quiet about failing: with nothing stored there is nothing to say, and the
// oscillators play. Saying "no instruments" every time somebody pressed play
// would be nagging about a download they have not asked for.
async function loadStoredInstruments() {
  if (pageFont.loaded) return true;
  const stored = await storedInstrument();
  if (!stored) return false;
  status("Loading the instruments…");
  const ok = await giveInstrumentsToCore(stored.bytes, nameFromURL(stored.url));
  if (ok) pageFont.url = stored.url;
  return ok;
}

// giveInstrumentsToCore hands over the bytes and remembers what came back.
async function giveInstrumentsToCore(bytes, name) {
  const res = await fetch("/api/soundfont/load?name=" + encodeURIComponent(name), {
    method: "POST",
    body: bytes,
  });
  if (!res.ok) {
    tellRefusal("Those instruments could not be read: " + (await res.text()).trim());
    return false;
  }
  const d = await res.json();
  pageFont.loaded = true;
  pageFont.name = d.font.name;
  record.font = d.font.path;
  await saveSetting("playbackFont", d.font.path);
  return true;
}

function nameFromURL(url) {
  try {
    const base = decodeURIComponent(new URL(url, location.href).pathname.split("/").pop());
    return base.replace(/\.sf2$/i, "") || "soundfont";
  } catch (_) {
    return "soundfont";
  }
}

// fetchInstruments downloads a soundfont into the page and keeps it.
//
// With a running count, because this is tens of megabytes over somebody's
// connection and a page that says nothing for a minute is a page that has
// crashed.
async function fetchInstruments(url, label) {
  status("Downloading " + label + "…");
  let res;
  try {
    res = await fetch(url);
  } catch (e) {
    // Almost always the same rule, found the hard way: a link somebody
    // pasted, from a site nobody had checked.
    await explainDownload(label, url);
    return false;
  }
  if (!res.ok) {
    tellRefusal("Could not download " + label + ": " + res.status);
    return false;
  }

  const total = Number(res.headers.get("Content-Length")) || 0;
  let bytes;
  if (res.body && res.body.getReader) {
    const reader = res.body.getReader();
    const parts = [];
    let got = 0;
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      parts.push(value);
      got += value.length;
      status(total
        ? `Downloading ${label}… ${Math.round((100 * got) / total)}%`
        : `Downloading ${label}… ${megabytes(got)}`);
    }
    bytes = new Blob(parts);
    bytes = await bytes.arrayBuffer();
  } else {
    bytes = await res.arrayBuffer();
  }

  // Kept before it is parsed: a soundfont the core refuses is still a
  // soundfont somebody waited to download, and the next attempt should not
  // have to wait again.
  if (!(await keepInstruments(url, bytes))) {
    // A browser with no room, or in private mode: it still plays, it just
    // downloads again next time.
    status("Downloaded, but there was no room to keep it for next time");
  }

  pageFont.loaded = false;
  if (!(await giveInstrumentsToCore(bytes, nameFromURL(url)))) return false;
  pageFont.url = url;
  status("Playing through " + pageFont.name);
  return true;
}

// keepInstruments puts a soundfont in the page's own store under an address,
// to be found there on the next visit. False where the browser would not
// keep it.
async function keepInstruments(url, bytes) {
  try {
    if (window.caches) {
      const cache = await caches.open(instrumentStore);
      await cache.put(url, new Response(bytes.slice(0), {
        headers: { "Content-Type": "application/octet-stream" },
      }));
    }
    localStorage.setItem(instrumentKey, url);
    return true;
  } catch (_) {
    return false;
  }
}

// forgetInstruments throws away what the page kept, for somebody who wants
// the room back or picked the wrong one.
async function forgetInstruments() {
  try {
    if (window.caches) await caches.delete(instrumentStore);
    localStorage.removeItem(instrumentKey);
  } catch (_) {
    /* nothing kept it in the first place */
  }
  // What the core has loaded stays loaded: it is in memory and throwing it
  // away would silence a page that is working perfectly well. The store is
  // what was asked about.
  status("The instruments will be downloaded again next time");
}

/* ---------- recording ---------- */

// What the recording dialog is showing: the soundfonts it knows about, which
// one is chosen, and which staves have been pointed at a different one.
const record = { fonts: [], catalogue: [], font: "", assign: {}, voices: [] };

// What the window remembers from one opening to the next, where it is
// allowed to keep anything: a private window is not, and forgets.
function remembered(key) {
  try { return localStorage.getItem(key); } catch (_) { return null; }
}
function remember(key, value) {
  try { localStorage.setItem(key, value); } catch (_) { /* no store */ }
}

// recordAudio writes the score out as sound.
//
// "Export as audio" in the menu rather than "record": recording is what you
// do to a performance that is happening, and nothing here is happening — the
// score is played through a soundfont and written to a file, which is an
// export like the others.
//
// The dialog exists because of the soundfont. A recording is only as good as
// the instruments it was played on, those are somebody else's thirty-megabyte
// file, and whether the one you have covers the instruments in this
// particular score is a real question with a real answer — a brass band
// scored into a piano soundfont comes out as nine pianos, silently.
// staffTitle is what a staff is called where the staves are listed to be
// chosen among: the name it has, except for the two staves of one
// instrument joined by a brace, which are its right hand and its left.
//
// A piano's staves carry whatever the file they came from called them —
// "Piano" over "Voice P1", read from MusicXML — and neither name says which
// is which. The brace does: the upper staff of the pair is the right hand.
//
// Only where the brace carries the instrument's name. Two staves under a
// brace with none are named by themselves, and are usually named for what
// they are already: "right" over "left" came out as "right right hand".
function staffTitle(info, idx) {
  const parts = info?.parts || [];
  const own = parts[idx]?.name || t("Staff {n}").replace("{n}", idx + 1);
  const pair = (info?.groups || []).find((g) =>
    g.symbol === "brace" && g.last === g.first + 1 && idx >= g.first && idx <= g.last);
  if (!pair || !pair.name) return own;
  const whose = pair.name;
  return (idx === pair.first ? t("{name} right hand") : t("{name} left hand"))
    .replace("{name}", whose);
}

// filmInstruments lists who is in the score, for choosing who is in a film
// of it: every staff by what staffTitle calls it, a piano's two hands
// apart, so that either can be left out or both. shown is whether the
// staff is on the page now, which is how the list opens.
function filmInstruments(info) {
  return (info?.parts || []).map((p, i) => ({
    name: staffTitle(info, i), staves: [i], shown: !p.hidden,
  }));
}

// offerFilmInstruments puts that list in the video window as boxes to
// tick, and answers with a function that says which staves were chosen —
// or nothing, where the choice is the score as it stands, or there was no
// choice to make. A film of nobody cannot be asked for: the button waits
// for one box.
function offerFilmInstruments(list) {
  const box = $("#video-staves");
  const title = $("#video-staves-title");
  const ok = $("#video-ok");
  box.textContent = "";
  ok.disabled = false;
  box.hidden = title.hidden = list.length < 2;
  if (list.length < 2) return () => null;
  const ticks = list.map((inst) => {
    const label = document.createElement("label");
    const tick = document.createElement("input");
    tick.type = "checkbox";
    tick.checked = inst.shown;
    const words = document.createElement("span");
    const name = document.createElement("b");
    name.textContent = inst.name;
    words.append(name);
    label.append(tick, words);
    box.append(label);
    tick.addEventListener("change", () => {
      ok.disabled = !ticks.some((c) => c.checked);
    });
    return tick;
  });
  ok.disabled = !ticks.some((c) => c.checked);
  return () => filmStaves(list, ticks.map((c) => c.checked));
}

// filmStaves is the staves a film is of, from which instruments were
// ticked: nothing where that is the score as it stands.
function filmStaves(list, ticked) {
  if (list.every((inst, i) => ticked[i] === inst.shown)) return null;
  return list.flatMap((inst, i) => (ticked[i] ? inst.staves : []));
}

// exportVideo makes a film of the score playing, after making sure the two
// programs it needs are there — and saying which are not, and how to get
// them, where they are not.
async function exportVideo() {
  const tools = await (await fetch("/api/videotools")).json().catch(() => null);
  if (!tools) {
    tellRefusal("Could not ask whether a video can be made");
    return;
  }
  if (tools.missing?.length) {
    const dlg = $("#videotools");
    $("#videotools-what").textContent = tools.missing.length === 1
      ? `${tools.missing[0]} ${t("is not installed on this computer.")}`
      : `${tools.missing.join(t(" and "))} ${t("are not installed on this computer.")}`;
    $("#videotools-cmd").textContent = tools.install || "";
    $("#videotools-ok").onclick = () => dlg.close();
    dlg.showModal();
    return;
  }
  // What the film shows: the piano or not, as it was last time.
  const dlg = $("#video");
  const piano = $("#video-piano");
  piano.checked = remembered("videoPiano") !== "0";
  // And who is in it: every instrument on the page, unless told otherwise.
  const chosen = offerFilmInstruments(filmInstruments(state.info));
  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.returnValue = "cancel";
    dlg.showModal();
  });
  if (answer !== "ok") return;
  remember("videoPiano", piano.checked ? "1" : "0");
  // Through the soundfont chosen for recording, as the audio export is.
  const p = new URLSearchParams({ as: "mp4", font: await rememberedRecordFont() || "" });
  if (!piano.checked) p.set("piano", "0");
  const staves = chosen();
  if (staves) p.set("staves", staves.join(","));
  status("Making the video… a minute or two for a few minutes of music");
  // How far it has got, in the busy window, a couple of times a second.
  const said = { sound: t("Making the sound…"), pictures: t("Drawing the score…"),
    frames: t("Making the video…"), finishing: t("Finishing the video…") };
  const ticker = setInterval(async () => {
    const d = await (await fetch("/api/videoprogress")).json().catch(() => null);
    const box = $("#busy-text");
    if (!d || !d.phase || !box) return;
    box.textContent = d.phase === "frames" || d.phase === "finishing"
      ? `${said[d.phase]} ${d.percent}%` : said[d.phase];
  }, 500);
  let res;
  try {
    res = await saveRequest(p.toString(), t("Making the video…"));
  } finally {
    clearInterval(ticker);
  }
  if (!res.ok) {
    tellRefusal("Could not make the video: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  status(d.cancelled ? "Ready" : "Video saved: " + d.path);
}

async function recordAudio() {
  if (!canSound()) {
    // The menu item is not there where gscore cannot make a sound, so this
    // is only reachable by a keyboard shortcut or a stale page.
    status("Exporting audio needs gscore running on your own machine");
    return;
  }
  if (state.info?.inBrowser && !pageFont.loaded && !(await loadStoredInstruments())) {
    status("Choose the instruments first — Play ▸ Playback sound…");
    return;
  }
  await loadSoundfonts();
  const dlg = $("#record");

  const go = async () => {
    dlg.close();
    const p = new URLSearchParams({ as: "flac", ...recordSettings() });
    status("Exporting audio… this takes a few seconds");
    const res = await saveRequest(p.toString(), "Writing the file…");
    if (!res.ok) {
      tellRefusal("Could not export: " + (await res.text()).trim());
      return;
    }
    const d = await res.json();
    status(d.cancelled ? "Ready" : "Exported " + d.path);
  };

  $("#record-go").onclick = go;
  $("#record-cancel").onclick = () => dlg.close();
  $("#record-pick").onclick = pickSoundfont;
  $("#record-get").onclick = getSoundfont;
  // Everything back onto the one chosen above. The staves that were put on
  // soundfonts of their own are not remembered afterwards: this is the
  // simple answer to "how do I undo all that", and somebody who wants one
  // of them back sets it again, which is one press rather than the hunt
  // through the list they would otherwise be doing.
  $("#record-all").onclick = async () => {
    const own = Object.values(record.assign).filter(Boolean).length;
    if (!own) return;
    record.assign = {};
    await refreshVoices();
    status(own === 1
      ? "One staff moved onto the chosen soundfont"
      : own + " staves moved onto the chosen soundfont");
  };
  $("#record-font").onchange = async (e) => {
    record.font = e.target.value;
    // Remembered, so the next export opens on it. Written here rather than
    // when the recording is made, because somebody who changes their mind
    // and closes the dialog has still said which one they want.
    void saveSetting("recordFont", record.font);
    await refreshVoices();
  };
  dlg.showModal();
}

// recordSettings is the dialog as query parameters.
function recordSettings() {
  const assign = Object.entries(record.assign)
    .filter(([, path]) => path && path !== record.font)
    .map(([part, path]) => part + "=" + path)
    .join(",");
  return {
    font: record.font,
    assign,
    rate: $("#record-rate").value,
    tail: $("#record-tail").value,
    reverb: $("#record-reverb").checked ? "1" : "0",
    normalize: $("#record-normalize").checked ? "1" : "0",
  };
}

async function loadSoundfonts() {
  // The one chosen last time, before anything is asked for: a recording is
  // rendered through whichever bank was picked for it, and picking it again
  // on every export is the kind of question a program should only ask once.
  if (!record.font) record.font = await rememberedRecordFont();
  const p = new URLSearchParams({ font: record.font });
  const res = await fetch("/api/soundfonts?" + p.toString());
  if (!res.ok) return;
  const d = await res.json();
  record.fonts = d.installed || [];
  record.catalogue = d.catalogue || [];
  record.collection = d.collection || null;
  record.voices = d.voices || [];
  record.dir = d.dir;
  // Whatever was remembered has to still be there: a soundfont is a file,
  // and a file that has been deleted or moved since would leave the dialog
  // pointing at nothing with no way to tell.
  if (record.font && !record.fonts.some((f) => f.path === record.font)) {
    record.font = "";
  }
  if (!record.font && record.fonts.length) record.font = record.fonts[0].path;
  drawSoundfonts();
  await refreshVoices();
}

function drawSoundfonts() {
  const sel = $("#record-font");
  sel.innerHTML = "";
  for (const f of record.fonts) {
    const o = document.createElement("option");
    o.value = f.path;
    o.textContent = f.name + " — " + megabytes(f.size) + ", " + f.where;
    o.selected = f.path === record.font;
    sel.append(o);
  }
  if (!record.fonts.length) {
    const o = document.createElement("option");
    o.value = "";
    o.textContent = "none yet — download one";
    sel.append(o);
  }
  $("#record-font-note").textContent = record.fonts.length
    ? ""
    : "Gscore does not come with instruments: they are recordings, and a good "
      + "set is tens of megabytes. Download one here, or point at any .sf2 you "
      + "already have.";
}

// downloadSoundfont fetches one and shows how it is getting on.
//
// The request answers when the file has arrived, which for two hundred
// megabytes is minutes; the counting is a second conversation, asked for
// under a job the server files the progress under. So the download is
// started and deliberately not waited for, the bar is driven by asking, and
// the two meet at the end.
//
// Returns the response where it worked, and nothing where it did not —
// having already said why.
async function downloadSoundfont(url, name) {
  const job = "dl" + Date.now() + "-" + Math.random().toString(36).slice(2, 8);
  const query = new URLSearchParams(name ? { url, name, job } : { url, job });

  const dlg = $("#sfdownload");
  $("#sfdownload-title").textContent = "Downloading " + (name || "a soundfont");
  $("#sfdownload-what").textContent =
    "It is kept in " + (record.dir || "your Gscore folder")
    + ", and every score you write afterwards will find it.";
  $("#sfdownload-bar").value = 0;
  $("#sfdownload-bar").removeAttribute("value"); // indeterminate until the size is known
  const numbers = $("#sfdownload-numbers");
  numbers.className = "";
  numbers.textContent = "Starting…";
  dlg.showModal();

  const fetching = fetch("/api/soundfont/fetch?" + query.toString(),
    { method: "POST" });

  let watching = true;
  const watch = async () => {
    while (watching) {
      await new Promise((r) => setTimeout(r, 200));
      if (!watching) break;
      try {
        const r = await fetch("/api/soundfont/progress?job=" + job);
        if (!r.ok) continue;
        const d = await r.json();
        drawDownload(d);
        if (d.done) break;
      } catch (_) { /* the answer comes from the download itself */ }
    }
  };
  void watch();

  let res = null;
  try {
    res = await fetching;
  } catch (e) {
    watching = false;
    if (dlg.open) dlg.close();
    tellRefusal("Could not download: " + e);
    return null;
  }
  watching = false;
  if (dlg.open) dlg.close();

  if (!res.ok) {
    tellRefusal("Could not download: " + (await res.text()).trim());
    return null;
  }
  return res;
}

// drawDownload puts one answer from the server on the bar.
function drawDownload(d) {
  const bar = $("#sfdownload-bar");
  const numbers = $("#sfdownload-numbers");
  const got = d.received || 0;
  const total = d.total || 0;
  if (total > 0) {
    bar.value = Math.min(1, got / total);
  } else {
    // A server that would not say how big it is. The bar runs rather than
    // filling, because a bar that pretends to a fraction it cannot know is
    // worse than one that only says "still going".
    bar.removeAttribute("value");
  }
  if (d.error) {
    numbers.className = "failed";
    numbers.textContent = d.error;
    return;
  }
  const parts = [total > 0 ? megabytes(got) + " of " + megabytes(total)
    : megabytes(got)];
  if (d.bytesPerSecond) parts.push(megabytes(d.bytesPerSecond) + "/s");
  if (d.secondsLeft > 0 && !d.done) parts.push(timeLeft(d.secondsLeft));
  if (d.done) parts.push("reading it");
  numbers.textContent = parts.join(" · ");
}

// timeLeft says how long is left, in units somebody waiting can use.
function timeLeft(s) {
  if (s < 1) return "nearly there";
  if (s < 60) return Math.round(s) + "s left";
  const m = Math.floor(s / 60);
  return m + "m " + Math.round(s - m * 60) + "s left";
}

// rememberedRecordFont is the soundfont the last recording was rendered
// through, or the one the editor plays through where there is none.
//
// Asked of the settings rather than kept in the page, because the page is
// reloaded whenever the application is opened and the answer is supposed to
// outlive that. An answer that cannot be had is no answer: the dialog then
// falls back to the first bank installed, as it always did.
async function rememberedRecordFont() {
  try {
    const res = await fetch("/api/settings");
    if (!res.ok) return "";
    const d = await res.json();
    return d.recordFont || d.playbackFont || "";
  } catch (_) {
    return "";
  }
}

function megabytes(n) {
  return (n / 1e6).toFixed(n > 1e8 ? 0 : 1) + " MB";
}

// refreshVoices asks what each staff is scored for and what the chosen
// soundfont will actually play it with.
async function refreshVoices() {
  const assign = Object.entries(record.assign)
    .filter(([, path]) => path)
    .map(([part, path]) => part + "=" + path)
    .join(",");
  const p = new URLSearchParams({ font: record.font, assign });
  const res = await fetch("/api/soundfonts?" + p.toString());
  if (res.ok) record.voices = (await res.json()).voices || [];
  drawVoices();
}

function drawVoices() {
  const body = $("#record-voices").querySelector("tbody");
  body.innerHTML = "";
  let missing = 0;
  for (const v of record.voices) {
    const tr = document.createElement("tr");

    const name = document.createElement("td");
    name.innerHTML = "<b></b><br><span class='small'></span>";
    name.querySelector("b").textContent = v.name;
    name.querySelector("span").textContent = v.drum
      ? "percussion"
      : v.instrument + " — program " + v.program;
    tr.append(name);

    const sound = document.createElement("td");
    if (v.missing) {
      missing++;
      sound.className = "missing";
      sound.textContent = "nothing in this soundfont";
    } else if (v.substitute) {
      // A soundfont of one instrument files it wherever it likes, so this is
      // the ordinary case for those and a mistake for a General MIDI bank.
      // Which it is depends on what was chosen, so it is shown and not
      // judged.
      sound.className = "substitute";
      sound.textContent = v.preset + " — the only thing it has";
    } else {
      sound.textContent = v.preset || "—";
    }
    tr.append(sound);

    // Any staff can be played through a different soundfont: a piano
    // library for the piano and an orchestra for the rest is an ordinary
    // thing to want, and nothing else can do it once the file is written.
    const pick = document.createElement("td");
    const sel = document.createElement("select");
    const def = document.createElement("option");
    def.value = "";
    def.textContent = "the chosen soundfont";
    sel.append(def);
    for (const f of record.fonts) {
      const o = document.createElement("option");
      o.value = f.path;
      o.textContent = f.name;
      o.selected = record.assign[v.part] === f.path;
      sel.append(o);
    }
    sel.onchange = async (e) => {
      record.assign[v.part] = e.target.value;
      await refreshVoices();
    };
    pick.append(sel);
    tr.append(pick);

    body.append(tr);
  }
  // How many staves have been put on a soundfont of their own, which is
  // what the way back is for and what tells somebody it is there at all.
  const own = Object.values(record.assign).filter(Boolean).length;
  const all = $("#record-all");
  if (all) {
    all.hidden = own === 0;
    all.textContent = own === 1
      ? "Use this for every staff (1 is on another)"
      : "Use this for every staff (" + own + " are on others)";
  }
  $("#record-voices-note").textContent = missing
    ? "This soundfont has nothing for " + missing
      + (missing === 1 ? " instrument" : " instruments")
      + " below. They will be silent — choose another soundfont for them."
    : own
      ? "What each staff is scored for. " + (own === 1 ? "One staff is" : own
        + " staves are") + " on a soundfont of their own; the rest follow "
        + "the one chosen above."
      : "What each staff is scored for, and what the soundfont will play it "
        + "with. Any staff can be put on a different one.";
  $("#record-go").disabled = !record.font;
}

// browseCollection walks the ZanderJaz collection: a category, then one of
// the instruments in it.
//
// Two questions rather than a list of five hundred, because the categories
// are the only thing anybody knows about a collection they have not heard:
// somebody looking for a Rhodes looks under pianos, not through everything
// beginning with R.
async function browseCollection() {
  const res = await fetch("/api/soundfont/collection");
  if (!res.ok) return null;
  const d = await res.json();

  const category = await ask({
    title: "ZanderJaz collection",
    label: "Which kind",
    note: d.about,
    options: d.categories.map((c) => ({
      value: c.name,
      label: c.name.replace(/-/g, " ") + " — " + c.fonts.length,
    })),
  });
  if (!category) return null;

  const found = d.categories.find((c) => c.name === category);
  if (!found) return null;
  const url = await ask({
    title: "ZanderJaz — " + category.replace(/-/g, " "),
    label: "Which one",
    search: true,
    options: found.fonts.map((f) => ({ value: f.url, label: f.name })),
  });
  if (!url) return null;
  return { url, name: found.fonts.find((f) => f.url === url)?.name || "" };
}

async function pickSoundfont() {
  if (state.info?.inBrowser) {
    const file = await pickLocalFile("#sf2-input");
    if (!file) return;
    status("Reading " + file.name + "…");
    pageFont.loaded = false;
    if (await giveInstrumentsToCore(await file.arrayBuffer(), file.name)) {
      status("Playing through " + pageFont.name);
    }
    return;
  }
  status("Choose a soundfont…");
  const res = await fetch("/api/soundfont/pick", { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not read that: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  if (d.cancelled || d.unavailable) {
    status("Ready");
    return;
  }
  record.fonts = [d.font, ...record.fonts.filter((f) => f.path !== d.font.path)];
  record.font = d.font.path;
  drawSoundfonts();
  await refreshVoices();
  status("Using " + d.font.name);
}

// getSoundfont downloads one, either from the short list or from a link.
async function getSoundfont() {
  // Everything is offered, here and in the page alike. Some of it the page
  // is not allowed to fetch for itself — a browser will not hand a page
  // bytes from a site that has not said other sites may read them — and
  // those are not dropped from the list, because the person's own browser
  // is under no such rule and can fetch any of them. What the page cannot
  // do for them, it tells them how to do.
  const page = !!state.info?.inBrowser;
  const options = record.catalogue.map((c) => ({
    value: c.id,
    label: c.name + " — " + megabytes(c.size)
      + (page && !c.browser ? " (download it yourself)" : ""),
  }));
  if (record.collection?.count) {
    options.push({
      value: "collection",
      label: "ZanderJaz collection — " + record.collection.count + " instruments…"
        + (page && !record.collection.browser ? " (download them yourself)" : ""),
    });
  }
  // A soundfont already on this machine, which is the first thing to try
  // and was the one thing this list did not offer.
  //
  // It was offered only in the page, which is backwards: in a browser it
  // is a file input and the bytes have to be handed to the core, and on a
  // machine it is the system's own open panel over the whole disk. Anybody
  // who already owns a soundfont — and anybody who has downloaded one
  // outside gscore — was being asked for a web address for a file sitting
  // in their Downloads folder.
  options.unshift({
    value: "file",
    label: page
      ? "Open a .sf2 from this computer…"
      : "Choose a .sf2 on this computer…",
  });
  options.push({ value: "url", label: "From a link to a .sf2 file…" });

  // What each one is goes in the note rather than in the list: a list of
  // soundfonts tells you nothing, and the sentence about what is in one and
  // whether you may use it is the part worth reading.
  const about = record.catalogue
    .map((c) => c.name + ": " + c.about + " " + c.license)
    .join("\n");
  const choice = await ask({
    title: "Download a soundfont",
    label: "Which one",
    options,
    note: page
      ? about + "\nKept by this page, so a later visit has it already and "
        + "nothing is fetched twice. The ones marked “download it yourself” "
        + "are on sites that do not let a page fetch from them; pick one and "
        + "gscore will show you the link and take the file."
      : about + "\nKept in " + (record.dir || "your settings folder")
        + ", where every score you write afterwards will find it.",
  });
  if (!choice) return;

  let url = "";
  let name = "";
  let fetchable = true;
  if (choice === "file") {
    await pickSoundfont();
    return;
  }
  if (choice === "url") {
    url = await ask({ title: "Download a soundfont", label: "Link to a .sf2 file" });
    if (!url) return;
  } else if (choice === "collection") {
    const picked = await browseCollection();
    if (!picked) return;
    url = picked.url;
    name = picked.name;
    fetchable = !!record.collection?.browser;
  } else {
    const entry = record.catalogue.find((c) => c.id === choice);
    if (!entry) return;
    url = entry.url;
    name = entry.name;
    fetchable = !!entry.browser;
  }

  // In the page there is nowhere to put a file, so it is kept in the
  // browser's own store and handed to the core as bytes — where the page is
  // allowed to fetch it at all. Where it is not, the person is shown how.
  if (state.info?.inBrowser) {
    if (!fetchable) {
      await explainDownload(name || nameFromURL(url), url);
      return;
    }
    await fetchInstruments(url, name || nameFromURL(url));
    return;
  }

  const res = await downloadSoundfont(url, name);
  if (!res) return;
  const d = await res.json();
  record.fonts = [d.font, ...record.fonts.filter((f) => f.path !== d.font.path)];
  record.font = d.font.path;
  drawSoundfonts();
  await refreshVoices();
  status("Downloaded " + d.font.name);
}
