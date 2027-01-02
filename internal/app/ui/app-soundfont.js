/*
 * app-soundfont.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Playing through a soundfont.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- playing through a soundfont ---------- */

// How far ahead of the listener to keep the rendered music, in seconds.
//
// Enough that a slow render or a busy moment in the browser cannot open a
// gap you would hear, short enough that stopping does not throw much away.
//
// Three was enough for a quartet and nowhere near enough for an orchestra.
// Rendering fifty-two staves runs at about five times real time on this
// machine and perhaps twice that slowly in the page, where the core is
// WebAssembly and shares the one thread with drawing the score and moving
// the cursor — so every time the view fetched the next stretch of music,
// the rendering stopped for as long as that took and the three seconds ran
// out. The music stopped, caught up, and went on, every few seconds.
const liveAhead = 12;

// How many chunks to render in one go before letting the page breathe.
//
// Filling twelve seconds of orchestra is several seconds of work, and doing
// it in one pass would hold the only thread there is for all of it: the
// cursor would stand still and the window would not answer. Two at a time
// with a moment in between fills the buffer about as fast and leaves the
// page usable while it does.
const liveBurst = 2;

// And how soon to come back: at once while there is catching up to do,
// otherwise at the pace the music is consumed.
const livePumpSoon = 30;
const livePumpIdle = 250;

// startLive asks the server to play the score through a soundfont and
// schedules what comes back.
//
// Returns false if it cannot — no soundfont, or served from somewhere that
// has no disk — and the oscillators take over, which is what gscore has
// always done and still sounds like something.
async function startLive(from, master) {
  if (!canSound()) return false;
  // In the page the instruments have to be in hand before anything can be
  // played with them. Loading them from the browser's own store takes a
  // moment and no network; the first time, when there is nothing stored,
  // playing is not held up for a thirty-megabyte download nobody asked for.
  if (state.info?.inBrowser && !pageFont.loaded) {
    if (!(await loadStoredInstruments())) return false;
  }
  const p = new URLSearchParams({
    from: String(from),
    // At the rate the browser is mixing at, so that nothing is resampled on
    // the way in.
    rate: String(Math.round(audio.sampleRate)),
  });
  let d;
  try {
    const res = await fetch("/api/play/start?" + p.toString(), { method: "POST" });
    if (!res.ok) return false;
    d = await res.json();
  } catch (_) {
    return false;
  }

  live = { id: d.id, rate: d.rate, at: 0, ended: false, timer: null, master,
           font: d.font, first: null };

  // The first stretch of music is rendered before the clock is started, not
  // after it.
  //
  // It used to be the other way about: the moment the music was to begin at
  // was fixed a tenth of a second ahead, and then the server was asked to
  // open a performance and render the first seconds of it. On a quartet
  // through the built-in voices that is quick enough to fit in the tenth of
  // a second. On the Rossini — twenty-three staves through a soundfont of
  // real recordings — it is not, and what came back was scheduled at the
  // first moment still in the future rather than at the moment it was
  // meant for. The sound started late; the cursor had started on time; and
  // the gap between them was however long that first render took, which is
  // why it grew with the size of the soundfont and vanished with the
  // oscillators.
  //
  // Rendered first, the clock is started around music that is already in
  // hand, and the cursor, the clicks and the notes lighting up are all one
  // thing again.
  const first = await liveChunk(live);
  if (!first) {
    endLive();
    return false;
  }
  live.first = first;
  return true;
}

// beginLive starts the rendered performance, on the clock everything else
// in this piece is on.
function beginLive(t0) {
  const mine = live;
  if (!mine) return;
  mine.at = t0;
  if (mine.first) {
    const src = audio.createBufferSource();
    src.buffer = mine.first;
    src.connect(mine.master);
    src.start(mine.at);
    mine.at += mine.first.duration;
    voices.push(src);
    mine.first = null;
  }
  pumpLive();
}

// liveChunk asks for the next stretch of rendered music, as something that
// can be scheduled.
//
// null when there is no more to come: the end of the piece, or a
// performance that has gone away from under us.
async function liveChunk(mine) {
  let res;
  try {
    res = await fetch("/api/play/chunk?id=" + encodeURIComponent(mine.id));
  } catch (_) {
    mine.ended = true; // stopped, or the server went away
    return null;
  }
  if (mine !== live) return null; // something else started while we waited
  if (!res.ok) {
    mine.ended = true;
    return null;
  }
  const pcm = new Int16Array(await res.arrayBuffer());
  if (res.headers.get("X-Gscore-End")) mine.ended = true;
  if (!pcm.length) return null;

  const frames = pcm.length / 2;
  const buf = audio.createBuffer(2, frames, mine.rate);
  const L = buf.getChannelData(0);
  const R = buf.getChannelData(1);
  for (let i = 0; i < frames; i++) {
    L[i] = pcm[2 * i] / 32768;
    R[i] = pcm[2 * i + 1] / 32768;
  }
  return buf;
}

// pumpLive keeps the music rendered a few seconds ahead of where it is being
// listened to.
//
// One piece at a time, each scheduled to start exactly where the last one
// ended, so the joins are not joins: the server is rendering one continuous
// performance and these are only the lengths it was handed over in.
async function pumpLive() {
  const mine = live;
  if (!mine || mine.ended) return;
  let made = 0;
  while (mine === live && !mine.ended && made < liveBurst &&
         mine.at - audio.currentTime < liveAhead) {
    made++;
    const buf = await liveChunk(mine);
    if (mine !== live) return; // something else started while we waited
    if (!buf) break;

    const src = audio.createBufferSource();
    src.buffer = buf;
    src.connect(mine.master);
    // Never in the past: a render that took longer than the music it
    // produced would otherwise schedule itself behind the clock and be
    // dropped, leaving a hole.
    mine.at = Math.max(mine.at, audio.currentTime + 0.02);
    src.start(mine.at);
    mine.at += buf.duration;
    voices.push(src);
  }
  if (mine === live && !mine.ended) {
    // Still short of the buffer it wants, so straight back to it; otherwise
    // at the pace the music is being listened to.
    const behind = mine.at - audio.currentTime < liveAhead;
    mine.timer = setTimeout(pumpLive, behind ? livePumpSoon : livePumpIdle);
  }
}

// endLive stops asking for music and tells the server it can let go.
function endLive() {
  const mine = live;
  live = null;
  if (!mine) return;
  if (mine.timer) clearTimeout(mine.timer);
  // Nothing waits on this: the performance is over here whatever the server
  // makes of it, and it would be dropped on its own soon enough.
  fetch("/api/play/stop?id=" + encodeURIComponent(mine.id), { method: "POST" })
    .catch(() => {});
}

// playbackSound lets somebody choose what the editor plays through.
// soundDelayDialog asks how far behind the picture the sound is.
//
// The cursor is put on the note being heard, which means knowing how long
// the sound takes to get out of the machine. Where the browser says — and
// Chrome and Firefox do — nothing here is needed and the answer is zero.
// WebKit does not, which is the Mac application and every browser on a
// Mac, and over Bluetooth headphones the gap is a fifth of a second: a
// quaver at a brisk tempo, and plainly visible.
//
// Nothing can measure it but the person listening, so they are asked, and
// told how to tell which way it is out: whether the notehead lights before
// the note or after it.
async function soundDelayDialog() {
  const now = Number(state.playLag) || 0;
  const answer = await ask({
    title: "Sound delay",
    label: "Milliseconds the sound is behind the picture",
    value: String(now),
    note: "Play something and watch the cursor. If a note lights up " +
          "before you hear it, put the number up; if you hear it first, " +
          "put it down. 0 is right where the browser reports its own " +
          "latency; wireless headphones are usually 150 to 300.",
  });
  if (answer === null) return;
  const n = Math.round(Number(String(answer).trim()));
  if (!Number.isFinite(n) || n < -250 || n > 1000) {
    status("The sound delay is a number of milliseconds between -250 and 1000");
    return;
  }
  // Kept first, so that it holds for this performance whether or not there
  // is a disk to write it to — the page has none at all.
  state.playLag = n;
  try {
    await fetch("/api/settings?playLag=" + encodeURIComponent(String(n)),
      { method: "POST" });
  } catch (_) {
    // Nothing to keep it on, which is not a reason to refuse the setting.
  }
  status(n === 0
    ? "The cursor follows whatever the browser says the delay is"
    : `The cursor is held back ${n} ms to meet the sound`);
}

async function playbackSound() {
  if (!canSound()) {
    status("Choosing the playback sound needs gscore running on your own machine");
    return;
  }
  await loadSoundfonts();
  const current = await (await fetch("/api/settings")).json();

  const options = record.fonts.map((f) => ({
    value: f.path,
    label: f.name + (f.path === current.playbackFont ? " — playing now" : ""),
  }));
  // The ones that are things to do rather than soundfonts to play
  // through. Picked, they open what they are: the question has been
  // answered by the picking and there is nothing for OK to add.
  options.push({ value: "get", label: "Download another…", now: true });
  options.push({
    value: "file",
    label: state.info?.inBrowser
      ? "Open a .sf2 from this computer…"
      : "Choose a .sf2 on this computer…",
    now: true,
  });
  // And the one that is neither: an instrument of one's own, played into
  // the microphone a note at a time and made into a soundfont here.
  options.push({ value: "make", label: "Record your own instrument…", now: true });
  if (state.info?.inBrowser && pageFont.url) {
    options.push({
      value: "forget", label: "Forget the kept instruments", now: true,
    });
  }

  const choice = await ask({
    title: "Playback sound",
    label: "Play through",
    value: current.playbackFont || "",
    note: record.fonts.length
      ? "The editor plays through this. It is also what a new recording starts with."
      : state.info?.inBrowser
        ? "There are no instruments yet. Download a set once and this page keeps "
          + "it, so the next visit has it already and nothing is fetched again."
        : "There are no soundfonts yet. Download one and the editor will play through it.",
    options,
  });
  if (!choice) return;
  if (choice === "get") {
    await getSoundfont();
    if (!record.font) return;
    await saveSetting("playbackFont", record.font);
    return;
  }
  if (choice === "file") {
    await pickSoundfont();
    return;
  }
  if (choice === "forget") {
    await forgetInstruments();
    return;
  }
  if (choice === "make") {
    await makeSoundfontDialog();
    return;
  }
  await saveSetting("playbackFont", choice);
}

// explainDownload says what the page cannot do and how to do it instead.
//
// A refusal is not useful on its own. The file is right there, the person's
// browser will fetch it perfectly well, and the only thing in the way is a
// rule about which page asked. So: the link, in as many words, and the
// button that takes the file once they have it.
async function explainDownload(name, url) {
  const dlg = $("#get-font");
  let host = url;
  try {
    host = new URL(url, location.href).host;
  } catch (_) {
    /* a link we could not parse is still a link they can click */
  }
  $("#get-font-why").textContent =
    `${host} does not let this page fetch files from it, so gscore cannot `
    + `download ${name} for you. Your browser can — the rule is about which `
    + `page asked, not about the file.`;
  const link = $("#get-font-link");
  link.href = url;
  link.textContent = url;

  return new Promise((resolve) => {
    const close = (open) => {
      dlg.close();
      $("#get-font-open").onclick = null;
      $("#get-font-cancel").onclick = null;
      if (open) {
        void pickSoundfont().then(() => resolve(true));
      } else {
        status("Ready");
        resolve(false);
      }
    };
    $("#get-font-open").onclick = () => close(true);
    $("#get-font-cancel").onclick = () => close(false);
    dlg.showModal();
  });
}

// pickLocalFile shows the browser's file picker and waits for an answer.
function pickLocalFile(sel) {
  const input = $(sel);
  if (!input) return Promise.resolve(null);
  return new Promise((resolve) => {
    const done = () => {
      input.removeEventListener("change", done);
      const file = input.files && input.files[0];
      input.value = "";
      resolve(file || null);
    };
    input.addEventListener("change", done);
    input.click();
  });
}

async function saveSetting(key, value) {
  const p = new URLSearchParams({ [key]: value });
  const res = await fetch("/api/settings?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not keep that: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  // Anything already playing is playing through the old one.
  if (state.playing) stop();
  status("Playing through " + (d.playbackFontName || "the chosen soundfont"));
}

/* ---------- singing voices ---------- */

// The languages a voice files its dictionaries under, as somebody reads
// them. A voice may name one gscore has no word for — a dictionary by its
// maker's name — and that is shown as the voice wrote it.
const SINGER_LANGUAGES = {
  en: "English", ja: "Japanese", zh: "Mandarin", ko: "Korean", fr: "French",
  es: "Spanish", it: "Italian", de: "German", pt: "Portuguese", ru: "Russian",
};

function singerLanguage(code) {
  const name = SINGER_LANGUAGES[String(code).split("-")[0]];
  return name ? t(name) : code;
}

// singersDialog is the window of singing voices: which staff is sung by
// which voice, the voices on this machine, and the ones that can be
// fetched.
//
// Nothing in it waits for OK. Giving a staff a voice is an edit made when
// it is chosen, and undone like any other; fetching a voice and taking one
// away are things done to the disk, which no Cancel could take back.
async function singersDialog() {
  const res = await fetch("/api/singers").catch(() => null);
  if (!res || !res.ok) {
    tellRefusal("Could not read the singing voices");
    return;
  }
  let now = await res.json();
  let edited = false;

  const dlg = $("#singers");
  const rows = $("#singers-staves tbody");
  const voices = $("#singers-voices");
  const says = $("#singers-says");
  const el = (tag, cls, text) => {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined) e.textContent = text;
    return e;
  };
  const option = (value, label, chosen) => {
    const o = el("option", "", label);
    o.value = value;
    o.selected = !!chosen;
    return o;
  };
  const languagesOf = (id) =>
    ((now.installed || []).find((v) => v.id === id) || {}).languages || [];

  // One staff's choice, sent when it is made.
  const sing = async (part, singer, lang) => {
    const set = await fetch("/api/singer", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ part, singer, lang }),
    }).catch(() => null);
    if (!set || !set.ok) {
      says.textContent = t("Could not give the staff that voice") + ": "
        + (set ? (await set.text()).trim() : "");
      return;
    }
    now = await set.json();
    edited = true;
    says.textContent = "";
    draw();
  };

  const drawStaves = () => {
    rows.replaceChildren();
    // Named as the playing plan names them, and without the staves that
    // only mirror another: a tablature under its notation has no music of
    // its own to sing.
    const named = new Map(planStaves().map((s) => [s.i, s.name]));
    (now.staves || []).forEach((st, i) => {
      if (named.size && !named.has(i)) return;
      const tr = el("tr");
      tr.append(el("td", "", named.get(i) || st.name));

      const who = el("select");
      who.append(option("", t("Played by its instrument"), !st.singer));
      const here = (now.installed || []).some((v) => v.id === st.singer);
      for (const v of now.installed || []) {
        who.append(option(v.id, v.id, v.id === st.singer));
      }
      // A voice the score names and this machine has not: still the
      // staff's voice, and said to be missing rather than dropped.
      if (st.singer && !here) {
        who.append(option(st.singer, `${st.singer} (${t("not on this machine")})`, true));
      }
      who.onchange = () => {
        const langs = languagesOf(who.value);
        const keep = langs.includes(st.lang) ? st.lang : (langs[0] || "");
        void sing(i, who.value, who.value ? keep : "");
      };
      const whoCell = el("td");
      whoCell.append(who);
      tr.append(whoCell);

      const langCell = el("td");
      const langs = languagesOf(st.singer);
      if (st.singer && langs.length) {
        const lang = el("select");
        for (const code of langs) {
          lang.append(option(code, singerLanguage(code), code === st.lang));
        }
        lang.title = t("The language the words are in");
        lang.onchange = () => void sing(i, st.singer, lang.value);
        langCell.append(lang);
      }
      tr.append(langCell);

      let note = "";
      if (st.singer && !here) note = t("Played by its instrument until the voice is here");
      else if (st.singer && !st.words) note = t("No words: sung on “la”");
      else if (!st.singer && st.words) note = t("Has words");
      tr.append(el("td", "sg-note", note));
      rows.append(tr);
    });
  };

  const drawVoices = () => {
    voices.replaceChildren();
    const listed = new Set();
    const row = (name, lines, needs, button) => {
      const div = el("div", "sg-voice");
      const about = el("div", "sg-about");
      about.append(el("b", "", name));
      for (const line of lines) about.append(line);
      if (needs) about.append(el("em", "sg-needs", needs));
      div.append(about, button);
      voices.append(div);
    };
    const link = (url) => {
      const em = el("em");
      const a = el("a", "", t("About this voice, and its terms of use"));
      a.href = url;
      a.target = "_blank";
      a.rel = "noopener";
      em.append(a);
      return em;
    };
    const speaks = (langs) => el("em", "",
      langs.length ? t("Words in") + " " + langs.map(singerLanguage).join(", ")
                   : t("Words in the one language it was made for"));

    for (const v of now.installed || []) {
      listed.add(v.id);
      const from = (now.catalogue || []).find((c) => c.name === v.id);
      const lines = [speaks(v.languages || [])];
      if (from) lines.push(link(from.page));
      // Two presses to take a voice off the disk: the first asks.
      const remove = el("button", "", t("Remove"));
      remove.type = "button";
      remove.onclick = async () => {
        if (!remove.dataset.sure) {
          remove.dataset.sure = "1";
          remove.textContent = t("Remove it from the disk?");
          return;
        }
        const gone = await fetch("/api/singers/remove?id=" + encodeURIComponent(v.id),
          { method: "POST" }).catch(() => null);
        if (!gone || !gone.ok) {
          says.textContent = t("Could not remove the voice") + ": "
            + (gone ? (await gone.text()).trim() : "");
          return;
        }
        now = await gone.json();
        draw();
      };
      row(v.id, lines, v.missing ? t("It cannot sing yet: it needs") + " " + v.missing : "",
          remove);
    }
    for (const c of now.catalogue || []) {
      if (c.installed || listed.has(c.name)) continue;
      const get = el("button", "", `${t("Download")} (${megabytes(c.size)})`);
      get.type = "button";
      get.onclick = async () => {
        const got = await downloadVoice(c, now.dir);
        if (!got) return;
        now = got;
        draw();
      };
      row(c.name, [el("em", "", c.about), link(c.page)], "", get);
    }
    if (!voices.children.length) {
      voices.append(el("div", "sg-none", t("No voice on this machine yet.")));
    }
  };

  const draw = () => {
    $("#singers-why").hidden = !!now.available;
    $("#singers-why").textContent = now.available ? "" : (now.why || "");
    $("#singers-body").hidden = !now.available;
    $("#singers-dir").textContent = now.dir
      ? t("Voices are kept in") + " " + now.dir : "";
    drawStaves();
    drawVoices();
  };

  $("#singers-add").onclick = async () => {
    says.textContent = t("Choose the voice's zip file…");
    const job = "sv" + Date.now() + "-" + Math.random().toString(36).slice(2, 8);
    const added = await fetch("/api/singers/add?job=" + job, { method: "POST" })
      .catch(() => null);
    if (!added || !added.ok) {
      says.textContent = t("Could not add the voice") + ": "
        + (added ? (await added.text()).trim() : "");
      return;
    }
    const d = await added.json();
    says.textContent = d.note ? d.note : "";
    if (d.cancelled || !d.singers) return;
    now = d.singers;
    draw();
  };

  says.textContent = "";
  draw();
  await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve();
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  if (edited) await refreshScore();
  status("Ready");
}

// downloadVoice fetches a singing voice and whatever it needs, with the bar
// that shows a soundfont arriving. Answers the list of voices as it then
// stands, or nothing where the download failed — having said why.
async function downloadVoice(voice, dir) {
  const job = "sv" + Date.now() + "-" + Math.random().toString(36).slice(2, 8);
  const query = new URLSearchParams({ id: voice.id, job });

  const dlg = $("#sfdownload");
  $("#sfdownload-title").textContent = t("Downloading") + " " + voice.name;
  $("#sfdownload-what").textContent =
    t("The voice, and what it needs to sing, are kept in") + " "
    + (dir || t("your Gscore folder")) + ".";
  $("#sfdownload-bar").removeAttribute("value");
  const numbers = $("#sfdownload-numbers");
  numbers.className = "";
  numbers.textContent = t("Starting…");
  dlg.showModal();

  const fetching = fetch("/api/singers/fetch?" + query.toString(), { method: "POST" });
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
  return res.json();
}
