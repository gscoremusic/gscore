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
