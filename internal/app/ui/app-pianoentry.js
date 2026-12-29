/*
 * app-pianoentry.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Playing the music in, and the typing keyboard as a piano.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- playing the music in ---------- */

/*
 * A MIDI keyboard, writing where the cursor is.
 *
 * This is how most people put music into a notation program, and gscore
 * had no way to do it at all: every note had to be clicked or typed.
 *
 * Step time rather than real time. A key pressed writes one note of
 * whatever length the toolbar is holding, and the cursor moves on; the
 * rhythm comes from the toolbar and not from how long the key was held.
 * Real time — playing in tempo and having the rhythm worked out — is a
 * different and much harder thing, and it is not what somebody entering a
 * part wants: they want the notes right.
 *
 * Keys pressed together are a chord. Together means within a short window,
 * because no two fingers land at the same millisecond: the first key
 * writes a note and the ones that follow it closely are added to that
 * note as noteheads. A hand playing a triad gets a triad, and a hand
 * playing a scale gets a scale, with no mode to switch between them.
 *
 * What arrives is a sounding pitch and nothing else — the same number for
 * D sharp and E flat — so the spelling is left to the server, where the
 * key signature is. See PitchInKey.
 */

const midiIn = {
  // access is the MIDIAccess object once it has been granted, and inputs
  // the ports it offered.
  access: null,
  inputs: [],
  // port is the one being listened to, or null for none. Kept by id, not
  // by object, so a device unplugged and plugged back in is recognised.
  portId: null,
  // chord is the note being built: where it was written, and when, so a
  // key pressed soon after is added to it rather than written after it.
  chord: null,
  // Milliseconds within which two keys count as played together. Long
  // enough for a hand, short enough that two deliberate notes are two.
  window: 60,
  // busy guards against a second note arriving while the first is still
  // being written: the server decides where the cursor goes next, and two
  // writes racing would both aim at where it used to be.
  busy: false,
  queue: [],
};

// midiSupported says whether this build can listen at all.
//
// Web MIDI is in Chrome, Edge and Opera, and not in Safari — which is what
// the macOS application is built on. The application reads the keyboards
// itself instead, through the Mac's own MIDI, and hands what is played to
// the page: see nativeMidi. Anywhere with neither, the menu entry says why
// rather than failing silently when it is clicked.
function midiSupported() {
  return nativeMidi() || webMidi();
}

function webMidi() {
  return typeof navigator !== "undefined" &&
    typeof navigator.requestMIDIAccess === "function";
}

/*
 * The keyboards as the Mac application reads them.
 *
 * WebKit has no Web MIDI, so inside the application the keyboards are
 * CoreMIDI's: the page asks for the list and is sent it, says which one to
 * listen to, and is handed every key pressed on it. See MIDI.swift.
 *
 * Which keyboard is listened to belongs to the application and not to one
 * score: the key goes to the score in front, whichever tab that is. So it
 * is kept by the strip of tabs, where there is one.
 */
function nativeMidi() {
  return !!(window.gscoreNativeMidi || (tabsHost && tabsHost.nativeMidi));
}

// nativeSources asks the application which keyboards there are, and waits
// a moment for the answer.
function nativeSources() {
  return new Promise((resolve) => {
    const timer = setTimeout(() => {
      midiIn.waiting = null;
      resolve([]);
    }, 2000);
    midiIn.waiting = (list) => {
      clearTimeout(timer);
      midiIn.waiting = null;
      resolve(list);
    };
    postToApplication("midi-sources");
  });
}

// listeningTo is the keyboard being listened to, or null.
function listeningTo() {
  if (nativeMidi() && tabsHost && "midiPort" in tabsHost) return tabsHost.midiPort || null;
  return midiIn.portId;
}

// What the application sends: the list of keyboards, and a key pressed.
window.gscoreMidiSources = (list) => {
  const sources = Array.isArray(list) ? list : [];
  midiIn.sources = sources;
  if (midiIn.waiting) midiIn.waiting(sources);
  // The one being listened to has gone: said, as a keyboard unplugged
  // from Web MIDI is.
  const on = listeningTo();
  if (on && !sources.some((s) => s.id === on)) status("The MIDI keyboard was unplugged");
};
window.gscoreMidiIn = (note, velocity) => {
  if (!listeningTo()) return;
  if (take.on) {
    takeKey(Number(note), Number(velocity) || 0, performance.now());
    return;
  }
  if (!velocity) return;
  playedNote(Number(note));
};

// openMidi asks for the keyboards and remembers what it was given.
async function openMidi() {
  if (midiIn.access) return midiIn.access;
  if (!midiSupported()) return null;
  // sysex is not asked for: nothing here needs it, and asking raises the
  // permission prompt from "use your MIDI devices" to one most people say
  // no to.
  const access = await navigator.requestMIDIAccess({ sysex: false });
  midiIn.access = access;
  readMidiPorts();
  // A keyboard switched on after the program was started is still a
  // keyboard: the list is rebuilt rather than being read once.
  access.onstatechange = () => {
    readMidiPorts();
    if (midiIn.portId && !midiIn.inputs.some((i) => i.id === midiIn.portId)) {
      status("The MIDI keyboard was unplugged");
      listenToMidi(null);
    }
  };
  return access;
}

function readMidiPorts() {
  midiIn.inputs = midiIn.access ? [...midiIn.access.inputs.values()] : [];
}

// listenToMidi starts listening to one port and stops listening to the
// rest. Exactly one at a time, which is what a person has hands for.
function listenToMidi(id) {
  for (const port of midiIn.inputs) port.onmidimessage = null;
  midiIn.portId = id;
  midiIn.chord = null;
  if (!id) return;
  const port = midiIn.inputs.find((p) => p.id === id);
  if (port) port.onmidimessage = onMidiMessage;
}

// onMidiMessage picks the note-ons out of what the keyboard sends.
function onMidiMessage(e) {
  const [a, note, velocity] = e.data;
  // The bottom nibble is the channel, which is ignored: a keyboard on
  // channel 3 is still the person playing.
  const kind = a & 0xf0;
  // Recording in time: every key down and up, at the moment it happened.
  if (take.on) {
    if (kind === 0x90 || kind === 0x80) takeKey(note, kind === 0x90 ? velocity : 0, e.timeStamp || performance.now());
    return;
  }
  // A note-on with no velocity is how a great many keyboards send
  // note-off, and taking it for a key press writes every note twice.
  if (kind !== 0x90 || !velocity) return;
  playedNote(note);
}

// playedNote writes one key press, or adds it to the note being built.
//
// Queued rather than written at once. Each write asks the server where the
// cursor ends up, and two of them in flight would both be working from
// where it was before either had landed — which on a chord played with
// five fingers is five notes written one after another in the wrong bar.
//
// join says whether this note belongs to the one before it. A MIDI keyboard
// leaves it unsaid and is answered by the clock, because all that arrives
// from it is the moment a key went down. The typing keyboard says so
// outright: it can see that the first key is still held. See pianoKeyDown.
//
// note is a number or a name, and which it is matters. A number is a pitch
// that sounded — what a MIDI keyboard sends, and what a black key on the
// drawn keyboard means — and the key signature only chooses how to spell
// it. A name is a letter of the scale, and the key signature says what it
// is: F in G major is F sharp. See pianoPress.
function playedNote(note, join) {
  // A note played is a note typed, whatever it was played on: what it is
  // refused for is said in the status line. See tellRefusal.
  askedBy = "keys";
  midiIn.queue.push({ note, at: Date.now(), join });
  drainMidi();
}

// playedParam says which of the two a note is, for the request.
//
// A bare letter and a sounding number are different questions to ask of the
// server, and asking the wrong one is what put a natural in front of every
// F somebody typed in G major.
function playedParam(p, note) {
  p.set(typeof note === "number" ? "midi" : "pitch", String(note));
}

async function drainMidi() {
  if (midiIn.busy) return;
  midiIn.busy = true;
  try {
    while (midiIn.queue.length) {
      const { note, at, join } = midiIn.queue.shift();
      await writePlayedNote(note, at, join);
    }
  } finally {
    midiIn.busy = false;
  }
}

async function writePlayedNote(note, at, join) {
  const sel = state.selection;
  if (!sel) {
    status("Click where the music should go first");
    return;
  }
  // Part of the note already being written: because the player said so, or
  // failing that because it arrived soon enough — and either way only while
  // the cursor is still standing where the last note left it.
  //
  // Where it left it, and not where the note went: a note that fills its bar
  // leaves the caret at the start of the next one, with the note it wrote
  // behind the barline. Asking instead whether the caret is still in the
  // note's own bar made the second note of a chord written at the end of a
  // full bar start a new note in the bar after. See carryCaretOn.
  const caret = midiIn.chord?.caret;
  const unmoved = !!caret && caret.part === sel.part &&
    caret.measure === sel.measure && caret.at === sel.at;
  // A rest — note null, which only the letters send — is never part of a
  // chord. See letterRest.
  const rest = note === null;
  const together = !rest && !!midiIn.chord && unmoved &&
    (join === undefined ? at - midiIn.chord.at < midiIn.window : join);

  if (together) {
    const p = new URLSearchParams({
      part: String(midiIn.chord.part), measure: String(midiIn.chord.measure),
      index: String(midiIn.chord.index),
    });
    playedParam(p, note);
    // The line the note under it was written in.
    withVoice(p, midiIn.chord.voice);
    const res = await fetch("/api/addpitch?" + p, { method: "POST" });
    if (!res.ok) {
      tellRefusal((await res.text()).trim());
      return;
    }
    soundAsWritten(await res.json().catch(() => null));
    await refreshScore();
    markSelection();
    return;
  }

  const p = new URLSearchParams({
    part: String(sel.part), measure: String(sel.measure),
    at: String(sel.at), dur: state.tool.duration, kind: rest ? "rest" : "note",
  });
  if (!rest) playedParam(p, note);
  if (state.tool.dots > 0) p.set("dots", String(state.tool.dots));
  withVoice(p);
  const res = await fetch("/api/insert?" + p, { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not write it: " + (await res.text()).trim());
    return;
  }
  const where = await res.json().catch(() => null);
  soundAsWritten(where);
  // The line the pen is on is the line it went into: see insertAtSelection.
  sel.voice = state.voice;
  if (where && where.measure !== undefined) {
    sel.measure = where.measure;
    sel.at = where.at;
  } else {
    sel.at += 1;
  }
  sel.replace = false;
  sel.ref = null;
  sel.head = null;
  sel.wrote = true;
  state.multi = [];
  state.anchor = null;
  state.focus = null;
  // Where the note landed, so the keys pressed with it are added to it
  // rather than written after it. at is already past the note, so the
  // note itself is the one before.
  const landed = {
    at, part: sel.part, measure: sel.measure, index: sel.at - 1,
    voice: sel.voice,
  };
  await refreshScore();
  carryCaretOn(sel);
  // And where that left the caret, which is what the next key is measured
  // against. Read after carrying it on, so a full bar is accounted for.
  landed.caret = { part: sel.part, measure: sel.measure, at: sel.at };
  // Nothing is added to a rest: the next key starts a note of its own.
  midiIn.chord = rest ? null : landed;
  markSelection();
  scrollSelectionIntoView();
}

// midiDialog offers the keyboards that are plugged in.
async function midiDialog() {
  if (!midiSupported()) {
    status("This window cannot reach a MIDI keyboard — " +
           "use the Gscore application, or open gscore in Chrome, Edge or Opera");
    return;
  }
  if (nativeMidi()) {
    await nativeMidiDialog();
    return;
  }
  let access = null;
  try {
    access = await openMidi();
  } catch (e) {
    tellRefusal("Could not reach the MIDI keyboards: " + (e.message || e));
    return;
  }
  if (!access) return;
  readMidiPorts();

  if (!midiIn.inputs.length) {
    status("No MIDI keyboard is plugged in");
    return;
  }
  const options = [{ value: "", label: "none — do not listen" }].concat(
    midiIn.inputs.map((i) => ({
      value: i.id,
      label: i.name + (i.manufacturer ? " — " + i.manufacturer : ""),
    })));
  const chosen = await ask({
    title: "MIDI keyboard",
    note: "A key pressed writes a note where the cursor is, with the " +
          "length the toolbar is holding. Keys pressed together are a chord.",
    label: "Listen to",
    options,
    value: midiIn.portId || "",
  });
  if (chosen === null) return;
  listenToMidi(chosen || null);
  const port = midiIn.inputs.find((p) => p.id === chosen);
  status(port ? "Listening to " + port.name : "Not listening to any keyboard");
}

// nativeMidiDialog is midiDialog inside the Mac application: the same
// question, about the keyboards the application can see.
async function nativeMidiDialog() {
  const sources = await nativeSources();
  if (!sources.length) {
    status("No MIDI keyboard is plugged in");
    return;
  }
  const chosen = await ask({
    title: "MIDI keyboard",
    note: "A key pressed writes a note where the cursor is, with the " +
          "length the toolbar is holding. Keys pressed together are a chord.",
    label: "Listen to",
    options: [{ value: "", label: "none — do not listen" }].concat(
      sources.map((s) => ({
        value: s.id,
        label: s.name + (s.manufacturer && !s.name.includes(s.manufacturer)
          ? " — " + s.manufacturer : ""),
      }))),
    value: listeningTo() || "",
  });
  if (chosen === null) return;
  midiIn.portId = chosen || null;
  midiIn.chord = null;
  postToApplication("midi-listen:" + (chosen || ""));
  const source = sources.find((s) => s.id === chosen);
  status(source ? "Listening to " + source.name : "Not listening to any keyboard");
}

// midiTick is the mark beside the menu entry, so the menu says whether
// anything is being listened to.
function midiTick() {
  playInTick();
}

/* ---------- playing notes in: the one window ---------- */

/*
 * Every way of playing music in, chosen in one place.
 *
 * Two questions, and they are the same two whatever the instrument: where
 * the notes come from — a MIDI keyboard, or the microphone — and whether
 * each note is written as it is played, with the length the toolbar holds,
 * or a passage is played in time against the click and its rhythm written
 * too. They were five menu entries, one for each answer and one for the
 * microphone's timing, and five entries for one idea is a menu nobody can
 * read. So it is one entry, and this window asks the two questions.
 */

// setMidiPort listens to one keyboard, by its id, or to none.
function setMidiPort(id) {
  midiIn.portId = id || null;
  midiIn.chord = null;
  if (nativeMidi()) postToApplication("midi-listen:" + (id || ""));
  else listenToMidi(id || null);
  midiTick();
}

// playInTick is the mark beside the menu entry: something is listening.
function playInTick() {
  const el = $("#playin-tick");
  if (el) el.textContent = listeningTo() || voiceIn.on ? "✓" : "";
}

// playInSources is every keyboard there is, as the window offers them.
async function playInSources() {
  if (nativeMidi()) return nativeSources();
  if (!webMidi()) return [];
  try {
    await openMidi();
  } catch (_) {
    return [];
  }
  readMidiPorts();
  return midiIn.inputs.map((i) => ({ id: i.id, name: i.name, manufacturer: i.manufacturer || "" }));
}

async function playInDialog() {
  if (take.on) {
    await finishTake();
    return;
  }
  const dlg = $("#playin");
  const from = $("#playin-from");
  const micRow = $("#playin-mic");
  const shift = $("#playin-shift");
  const note = $("#playin-note");
  const sources = await playInSources();

  from.innerHTML = "";
  const add = (value, label) => {
    const o = document.createElement("option");
    o.value = value;
    o.textContent = label;
    from.append(o);
  };
  for (const s of sources) {
    add("midi:" + s.id, s.name + (s.manufacturer && !s.name.includes(s.manufacturer)
      ? " — " + s.manufacturer : ""));
  }
  add("mic", t("Microphone — sing, whistle or play"));
  // What was chosen last, where it is still there; the keyboard being
  // listened to; the first keyboard; the microphone.
  const kept = remembered("playInFrom") || "";
  const values = [...from.options].map((o) => o.value);
  from.value = values.includes(kept) ? kept
    : listeningTo() && values.includes("midi:" + listeningTo()) ? "midi:" + listeningTo()
      : values[0];
  const how = remembered("playInHow") === "time" ? "time" : "step";
  dlg.querySelector(`input[name="playin-how"][value="${how}"]`).checked = true;
  shift.value = String(voiceIn.shift || 0);
  const grid = $("#playin-grid");
  grid.value = takeGrid(remembered("playInGrid")).slice(2);

  const draw = () => {
    const mic = from.value === "mic";
    micRow.hidden = !mic;
    $("#playin-time").hidden =
      dlg.querySelector('input[name="playin-how"]:checked')?.value !== "time";
    note.textContent = !sources.length && !midiSupported()
      ? t("A MIDI keyboard can be used in the Gscore application, or in Chrome, Edge or Opera.")
      : !sources.length ? t("No MIDI keyboard is plugged in.") : "";
  };
  from.onchange = draw;
  for (const r of dlg.querySelectorAll('input[name="playin-how"]')) r.onchange = draw;
  draw();
  $("#playin-stop").hidden = !(listeningTo() || voiceIn.on);
  $("#playin-timing").onclick = () => {
    dlg.close("timing");
  };

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.returnValue = "";
    dlg.addEventListener("close", done);
    dlg.showModal();
  });

  if (answer === "timing") {
    await micTiming();
    return;
  }
  if (answer === "stop") {
    setMidiPort(null);
    if (voiceIn.on) stopVoice();
    playInTick();
    status(t("Not listening"));
    return;
  }
  if (answer !== "ok") return;

  const chosen = from.value;
  const mode = dlg.querySelector('input[name="playin-how"]:checked')?.value || "step";
  remember("playInFrom", chosen);
  remember("playInHow", mode);
  take.grid = takeGrid(grid.value);
  remember("playInGrid", grid.value);
  voiceIn.shift = Number(shift.value) || 0;
  remember("voiceShift", String(voiceIn.shift));

  if (chosen === "mic") {
    // One source at a time: the keyboard is let go of.
    setMidiPort(null);
    if (mode === "time") {
      if (voiceIn.on) stopVoice();
      await startTake("mic");
    } else {
      await startVoice();
    }
  } else {
    if (voiceIn.on) stopVoice();
    const id = chosen.slice("midi:".length);
    setMidiPort(id);
    const source = sources.find((s) => s.id === id);
    if (mode === "time") {
      await startTake("midi");
    } else {
      status(t("Listening to {name} — each key writes a note at the cursor")
        .replace("{name}", source ? source.name : t("the keyboard")));
    }
  }
  playInTick();
}

/* ---------- recording in time ---------- */

/*
 * Playing a passage in, in time, against the click.
 *
 * Step time writes one note per key and takes the length from the toolbar.
 * This takes the length from the playing: a bar of clicks counts in, the
 * click goes on, every key that goes down and comes up is noted against the
 * first beat, and when it is stopped the whole take goes to the core, which
 * works out what was meant and writes it from the start of the bar the
 * cursor is in. See package perform.
 *
 * The finest note it writes is chosen in the window it starts from — a
 * sixteenth for a busy passage, an eighth for a tune — and not taken from
 * the toolbar: a quarter there, for writing a note at a time, would round
 * every quick note of a take to a quarter and drop the ones between.
 */

const take = {
  on: false,
  // Where it is written, and what it is played against.
  where: null,
  plan: null,
  // The moment the first beat is heard, on the page's own clock, in
  // milliseconds; how long a beat is, in seconds; and when the clicks
  // began on the audio clock.
  downbeat: 0,
  beatSeconds: 0,
  clickFrom: 0,
  clicked: 0,
  timer: 0,
  // Keys down, by key, from when; and keys played, done.
  held: new Map(),
  notes: [],
  // The finest note it is written in: see takeGrid.
  grid: "1/16",
};

// takeGrid is the finest note a take is written in, as a fraction of a
// whole note, from the note chosen as the shortest ("16" for a sixteenth):
// a quarter, an eighth, a sixteenth or a thirty-second, and a sixteenth
// where nothing that makes sense was chosen.
function takeGrid(den) {
  const n = Number(den);
  return "1/" + ([4, 8, 16, 32].includes(n) ? n : 16);
}

// fraction reads "3/8" as a number of whole notes.
function fraction(s) {
  const [n, d] = String(s || "").split("/").map(Number);
  return n > 0 && d > 0 ? n / d : 0;
}

// takeKey notes a key going down or coming up, at a moment of the page's
// clock. A key down earlier than half a beat before the first beat is part
// of nothing and is let go of.
function takeKey(note, velocity, at) {
  // A take through the microphone is not the keyboard's to add to.
  if (take.source && take.source !== "midi") return;
  const t = (at - take.downbeat) / 1000;
  if (velocity > 0) {
    if (t < -take.beatSeconds / 2) return;
    if (take.held.has(note)) take.notes.push({ key: note, on: take.held.get(note), off: t });
    take.held.set(note, t);
    // Heard as it is played: most keyboards that plug into a computer make
    // no sound of their own.
    soundAsWritten({ midi: note });
    return;
  }
  if (!take.held.has(note)) return;
  take.notes.push({ key: note, on: take.held.get(note), off: t });
  take.held.delete(note);
}

// startTake counts in and starts listening: to the MIDI keyboard, or with
// source "mic" to the microphone.
async function startTake(source = "midi") {
  if (micTimingOn) return;
  if (source === "mic") {
    // Measured once, before the first take: see micTiming.
    if (!state.micMeasured && !(await micTiming())) return;
    try {
      await askForMicrophone();
    } catch (e) {
      status(t("The microphone could not be opened:") + " " + String(e.message || e));
      return;
    }
  } else if (!listeningTo()) {
    await midiDialog();
    midiTick();
    if (!listeningTo()) {
      status(t("Recording in time needs a MIDI keyboard: choose one in Play ▸ MIDI keyboard…"));
      return;
    }
  }
  const sel = state.selection;
  if (!sel) {
    status(t("Click the bar to record into first"));
    return;
  }
  let plan;
  try {
    const q = new URLSearchParams({ part: String(sel.part), measure: String(sel.measure) });
    plan = await (await fetch("/api/perform?" + q.toString())).json();
  } catch (_) {
    status(t("Could not read the tempo of that bar"));
    return;
  }
  if (state.playing) stop();
  wakeAudio();
  await audio.resume().catch(() => {});

  // How long a beat is: the bar's beat, as so many of the tempo's unit.
  const beatSeconds = fraction(plan.beat) / fraction(plan.unit) * 60 / plan.bpm;
  const clickFrom = audio.currentTime + 0.35;
  const downbeatAudio = clickFrom + plan.beats * beatSeconds;
  Object.assign(take, {
    on: true,
    source,
    downbeatHeard: downbeatAudio + outputLag(),
    capture: source === "mic" ? micCapture() : null,
    where: { part: sel.part, measure: sel.measure, voice: state.voice || 0 },
    plan, beatSeconds, clickFrom, clicked: 0,
    // Heard when it reaches the ears, which is later than the audio clock
    // says by however far behind the speakers are: and the player plays
    // to what they hear.
    downbeat: performance.now() + (downbeatAudio - audio.currentTime + outputLag()) * 1000,
    held: new Map(),
    notes: [],
  });
  const dest = audio.createGain();
  dest.gain.value = 0.8;
  dest.connect(audio.destination);
  take.dest = dest;
  // The clicks, a little ahead of when they are heard, for as long as it
  // records; and the bar, said as it goes.
  take.timer = setInterval(() => {
    while (take.clickFrom + take.clicked * take.beatSeconds < audio.currentTime + 0.4) {
      const k = take.clicked++;
      click(take.clickFrom + k * take.beatSeconds, k % take.plan.beats === 0, take.dest);
    }
    const beat = Math.floor((audio.currentTime - outputLag() - take.clickFrom) / take.beatSeconds);
    const where = $("#take-where");
    if (where) {
      where.textContent = beat < take.plan.beats
        ? t("Count-in") + " " + (Math.max(0, beat) + 1)
        : t("Bar") + " " + barNumberOf(take.where.measure + Math.floor(beat / take.plan.beats) - 1) +
          " · " + (beat % take.plan.beats + 1);
    }
  }, 50);
  $("#takebar").hidden = false;
  $("#take-grid").textContent = take.grid.replace("1/", "");
  status(source === "mic"
    ? t("Recording — sing, whistle or play after the count-in; Stop or Esc to finish")
    : t("Recording — play after the count-in; Stop or Esc to finish"));
}

// finishTake stops, and writes what was played.
async function finishTake() {
  if (!take.on) return;
  clearInterval(take.timer);
  const now = (performance.now() - take.downbeat) / 1000;
  for (const [key, on] of take.held) take.notes.push({ key, on, off: now });
  take.held.clear();
  take.on = false;
  try { take.dest.disconnect(); } catch (_) { /* gone */ }
  $("#takebar").hidden = true;
  if (take.source === "mic") {
    const heard = take.capture.stop();
    take.capture = null;
    if (!voiceIn.on) closeMicrophone();
    status(t("Listening to the take…"));
    try {
      const got = await listenTo(heard, "notes");
      take.notes = micNotes(heard, got.notes || [], take.downbeatHeard,
        (Number(state.micLag) || 0) / 1000, take.beatSeconds, take.plan.beats)
        // Written an octave or two from where it was heard, as asked:
        // see the octave setting, which a whistle wants.
        .map((n) => ({ ...n, key: n.key + 12 * (voiceIn.shift || 0) }))
        .filter((n) => n.key >= 0 && n.key <= 127);
    } catch (e) {
      status(t("Could not read the take:") + " " + String(e.message || e));
      return;
    }
  }
  if (!take.notes.length) {
    status(t("Nothing was played, so nothing was written"));
    return;
  }
  const body = {
    ...take.where, bpm: take.plan.bpm, unit: take.plan.unit,
    grid: take.grid, notes: take.notes,
    // Through the microphone it is one line, and never a chord.
    line: take.source === "mic",
  };
  const res = await fetch("/api/perform", {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    tellRefusal(t("Could not write the take:") + " " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  await refreshScore();
  status(t("Recorded {notes} notes into {bars} bars — Undo takes it back")
    .replace("{notes}", String(d.notes)).replace("{bars}", String(d.bars)));
}

function setupTake() {
  $("#take-stop")?.addEventListener("click", () => void finishTake());
}

/* ---------- recording in time through the microphone ---------- */

/*
 * The same take, sung, whistled or played into the microphone.
 *
 * Nothing is decided while it is played. The whole of the sound is kept,
 * and when it is stopped it goes to the core, which reads the notes out of
 * it and when each began (see recording.Notes); then it is written exactly
 * as a take from a keyboard is. Read afterwards it is read with all of it in
 * hand, which is what lets the start of a note be found to a few
 * milliseconds rather than guessed at as it went by.
 *
 * What it cannot know by itself is how late the microphone hears things.
 * The sound goes through the air, the converter and the browser before the
 * page has it, and that is tens of milliseconds — the difference between a
 * note on the beat and a note a sixteenth late. So it is measured once, by
 * clapping along with the click (see micTiming), and taken off.
 */

// micCapture keeps everything the microphone hears from now until it is
// stopped, and when on the audio clock the first of it was heard.
function micCapture() {
  const node = audio.createScriptProcessor(1024, 1, 1);
  const chunks = [];
  let firstAt = null;
  node.onaudioprocess = (ev) => {
    if (firstAt === null) {
      // The input runs a buffer ahead of the output whose time is given.
      const t = Number.isFinite(ev.playbackTime) ? ev.playbackTime : audio.currentTime;
      firstAt = t - ev.inputBuffer.duration;
    }
    chunks.push(new Float32Array(ev.inputBuffer.getChannelData(0)));
  };
  mic.source.connect(node);
  const sink = audio.createGain();
  sink.gain.value = 0;
  node.connect(sink);
  sink.connect(audio.destination);
  return {
    stop() {
      node.onaudioprocess = null;
      try {
        mic.source.disconnect(node);
        node.disconnect();
        sink.disconnect();
      } catch (_) {
        /* gone */
      }
      let n = 0;
      for (const c of chunks) n += c.length;
      const samples = new Int16Array(n);
      let at = 0;
      for (const c of chunks) {
        for (let i = 0; i < c.length; i++) {
          const v = Math.max(-1, Math.min(1, c[i]));
          samples[at++] = v < 0 ? v * 32768 : v * 32767;
        }
      }
      return { samples, rate: audio.sampleRate, firstAt: firstAt ?? audio.currentTime };
    },
  };
}

// listenTo sends a recording to the core to be read: what=notes or onsets.
async function listenTo(heard, what) {
  const res = await fetch("/api/listen?what=" + what + "&rate=" + Math.round(heard.rate), {
    method: "POST",
    headers: { "Content-Type": "application/octet-stream" },
    body: heard.samples.buffer,
  });
  if (!res.ok) throw new Error((await res.text()).trim());
  return res.json();
}

// micNotes turns notes read off a recording into notes of the take: timed
// from the first beat as it was heard, less the microphone's own delay, and
// without the click, where the microphone heard the click as well — a note
// as short as a click and on one is the click.
function micNotes(heard, notes, downbeatHeard, micLag, beatSeconds, beats) {
  const out = [];
  for (const n of notes) {
    const on = heard.firstAt + n.on - downbeatHeard - micLag;
    const off = heard.firstAt + n.off - downbeatHeard - micLag;
    if (off < -beatSeconds / 2) continue;
    // The clicks, in the take's own time, are every beat from the start of
    // the count-in.
    const k = Math.round(on / beatSeconds);
    const onClick = Math.abs(on - k * beatSeconds) < 0.05 && k >= -beats;
    if (onClick && off - on < 0.09) continue;
    out.push({ key: n.key, on, off });
  }
  return out;
}

// micTiming measures how late the microphone hears: four clicks to listen
// to, then eight to clap on, and the middle of how far the claps were from
// the clicks is the delay.
let micTimingOn = false;
async function micTiming() {
  // One at a time, and not while a take is recording: both want the
  // microphone and the click to themselves.
  if (micTimingOn || take.on) return false;
  const go = await confirmThat({
    title: t("Microphone timing"),
    note: t("Four clicks to listen to, then clap on each of the next eight. Gscore works out how late the microphone hears the claps, and takes that off every note you record through it."),
    ok: t("Start"),
  });
  if (!go) return false;
  micTimingOn = true;
  try {
    return await measureMic();
  } finally {
    micTimingOn = false;
  }
}

async function measureMic() {
  try {
    await askForMicrophone();
  } catch (e) {
    status(t("The microphone could not be opened:") + " " + String(e.message || e));
    return false;
  }
  if (state.playing) stop();
  wakeAudio();
  await audio.resume().catch(() => {});
  const beat = 0.6;
  const from = audio.currentTime + 0.35;
  const dest = audio.createGain();
  dest.gain.value = 0.8;
  dest.connect(audio.destination);
  for (let k = 0; k < 12; k++) click(from + k * beat, k % 4 === 0, dest);
  const capture = micCapture();
  $("#takebar").hidden = false;
  $("#take-grid").parentElement.hidden = true;
  const timer = setInterval(() => {
    const k = Math.floor((audio.currentTime - outputLag() - from) / beat);
    $("#take-where").textContent = k < 4
      ? t("Listen") + " " + (Math.max(0, k) + 1)
      : k < 12 ? t("Clap") + " " + (k - 3) : "…";
  }, 50);
  await new Promise((r) => setTimeout(r, (from - audio.currentTime + 12 * beat + 0.5) * 1000));
  clearInterval(timer);
  const heard = capture.stop();
  $("#takebar").hidden = true;
  $("#take-grid").parentElement.hidden = false;
  try { dest.disconnect(); } catch (_) { /* gone */ }
  closeMicrophone();

  let onsets = [];
  try {
    onsets = (await listenTo(heard, "onsets")).onsets || [];
  } catch (e) {
    status(String(e.message || e));
    return false;
  }
  const lag = micLagOf(onsets.map((o) => heard.firstAt + o),
    Array.from({ length: 8 }, (_, i) => from + (i + 4) * beat + outputLag()));
  if (lag === null) {
    status(t("Not enough claps were heard on the clicks — try again, a little louder"));
    return false;
  }
  const ms = Math.round(lag * 1000);
  state.micLag = ms;
  state.micMeasured = true;
  try {
    await fetch("/api/settings?micLag=" + ms, { method: "POST" });
  } catch (_) {
    /* kept for this window */
  }
  status(t("The microphone hears {ms} ms late; that is taken off every note recorded through it").replace("{ms}", String(ms)));
  return true;
}

// micLagOf is the delay between clicks and the claps on them: the middle
// of how far each clap was from its click, counting only claps within a
// quarter of a second of one, and only where five or more were.
function micLagOf(claps, clicks) {
  const gaps = [];
  for (const c of clicks) {
    let best = null;
    for (const h of claps) {
      if (Math.abs(h - c) < 0.25 && (best === null || Math.abs(h - c) < Math.abs(best - c))) best = h;
    }
    if (best !== null) gaps.push(best - c);
  }
  if (gaps.length < 5) return null;
  gaps.sort((a, b) => a - b);
  return gaps[Math.floor(gaps.length / 2)];
}

/* ---------- singing or whistling the music in ---------- */

/*
 * The microphone as a keyboard.
 *
 * Step time, as a MIDI keyboard is: a note sung, whistled or played writes
 * one note of whatever length the toolbar is holding, and the cursor moves
 * on. The rhythm is the toolbar's; what the voice gives is the pitch, which
 * is the part that is slow to click in and quick to sing.
 *
 * Twenty-five times a second the last moment of sound goes to the core and
 * comes back as a note or as nothing (see /api/pitch, and recording.Now).
 * A note is written once it has been held steady for long enough to be
 * meant — a tenth of a second and a bit — and not again until the voice
 * either stops or moves to another note. So a scale sung legato is a
 * scale, a note sung twice with a breath between is two notes, and one
 * long note is one note however long it is held.
 */

const voiceIn = {
  // on says it is listening; timer is the clock it listens by.
  on: false,
  timer: 0,
  analyser: null,
  sink: null,
  // shift is how many octaves to move what is heard before it is written:
  // a whistle sounds an octave or two above the part it is whistling, and a
  // man singing a treble part sings it an octave down.
  shift: 0,
  // What has been heard lately: see voiceStep.
  heard: { key: null, run: 0, written: null },
  // asking says a frame is with the core, so a slow answer is not queued
  // behind by the next one.
  asking: false,
};

// How many readings in a row a note has to be held to be written, at one
// reading every forty milliseconds: a tenth of a second and a bit, which is
// longer than a scoop into a note and shorter than any note anybody means.
const voiceSteady = 3;
// How loud a moment has to be to be listened to at all, as the root mean
// square of the samples: under it is the room.
const voiceQuiet = 0.01;
// How often to listen, in milliseconds.
const voiceEvery = 40;

// voiceStep is what one reading does: the key the voice is holding, or null
// for no note, taken against what was heard before it. It answers the key
// to write, or null for nothing to write yet.
//
// A key is written when it has been held for voiceSteady readings and is
// not the one written last — unless the voice stopped between the two,
// which is a note sung again. A key held after it is written writes
// nothing more.
function voiceStep(heard, key) {
  if (key === null || key === undefined) {
    // Silence, a breath, a consonant: whatever is next is a new note,
    // even if it is the same one again.
    heard.key = null;
    heard.run = 0;
    heard.written = null;
    return null;
  }
  if (key !== heard.key) {
    heard.key = key;
    heard.run = 1;
  } else {
    heard.run++;
  }
  if (heard.run === voiceSteady && key !== heard.written) {
    heard.written = key;
    return key;
  }
  return null;
}

// voiceLevel is how loud a frame is, from 0 to 1.
function voiceLevel(frame) {
  let sum = 0;
  for (let i = 0; i < frame.length; i++) sum += frame[i] * frame[i];
  return Math.sqrt(sum / Math.max(1, frame.length));
}

// voiceName is a MIDI key as a musician says it: 69 is A4.
function voiceName(key) {
  const names = ["C", "C♯", "D", "D♯", "E", "F", "F♯", "G", "G♯", "A", "A♯", "B"];
  return names[((key % 12) + 12) % 12] + (Math.floor(key / 12) - 1);
}

// startVoice opens the microphone and starts listening.
async function startVoice() {
  if (voiceIn.on) return;
  try {
    await askForMicrophone();
  } catch (e) {
    status(t("The microphone could not be opened:") + " " + String(e.message || e));
    return;
  }
  // Long enough for two periods of the lowest note listened for: see
  // recording.Lowest.
  const analyser = audio.createAnalyser();
  analyser.fftSize = 4096;
  mic.source.connect(analyser);
  // Into a gain of nothing, so that the analyser runs, and the microphone
  // is not put through the speakers, which is a howl.
  const sink = audio.createGain();
  sink.gain.value = 0;
  analyser.connect(sink);
  sink.connect(audio.destination);
  Object.assign(voiceIn, {
    on: true, analyser, sink, asking: false,
    heard: { key: null, run: 0, written: null },
  });
  voiceIn.timer = setInterval(() => void listenOnce(), voiceEvery);
  $("#voicebar").hidden = false;
  $("#voice-shift").value = String(voiceIn.shift);
  $("#voice-heard").textContent = "—";
  voiceTick();
  status(state.selection
    ? t("Listening — sing, whistle or play a note and it is written where the cursor is")
    : t("Listening — click where the music should go, then sing, whistle or play"));
}

// stopVoice stops listening and lets the microphone go.
function stopVoice() {
  if (!voiceIn.on) return;
  clearInterval(voiceIn.timer);
  try {
    mic?.source.disconnect(voiceIn.analyser);
    voiceIn.analyser.disconnect();
    voiceIn.sink.disconnect();
  } catch (_) {
    /* already gone */
  }
  Object.assign(voiceIn, { on: false, timer: 0, analyser: null, sink: null });
  closeMicrophone();
  $("#voicebar").hidden = true;
  voiceTick();
  status(t("Not listening"));
}

// listenOnce reads the last moment of sound and acts on it.
async function listenOnce() {
  if (!voiceIn.on || voiceIn.asking) return;
  const frame = new Float32Array(voiceIn.analyser.fftSize);
  voiceIn.analyser.getFloatTimeDomainData(frame);
  const level = voiceLevel(frame);
  const meter = $("#voice-level");
  if (meter) meter.style.width = Math.min(100, Math.round(level * 400)) + "%";

  let key = null;
  if (level >= voiceQuiet) {
    const samples = new Int16Array(frame.length);
    for (let i = 0; i < frame.length; i++) {
      const v = Math.max(-1, Math.min(1, frame[i]));
      samples[i] = v < 0 ? v * 32768 : v * 32767;
    }
    voiceIn.asking = true;
    try {
      const res = await fetch("/api/pitch?rate=" + Math.round(audio.sampleRate), {
        method: "POST",
        headers: { "Content-Type": "application/octet-stream" },
        body: samples.buffer,
      });
      const d = res.ok ? await res.json() : null;
      if (d && d.hz > 0) key = d.key;
    } catch (_) {
      /* a reading missed is a reading missed */
    }
    voiceIn.asking = false;
    if (!voiceIn.on) return;
  }
  const written = key === null ? null : key + 12 * voiceIn.shift;
  $("#voice-heard").textContent = written === null ? "—" : voiceName(written);
  const write = voiceStep(voiceIn.heard, written);
  if (write === null || write < 0 || write > 127) return;
  if (!state.selection) {
    status(t("Click where the music should go first"));
    return;
  }
  // Through the same door as a key on a MIDI keyboard, and never as part
  // of a chord: one voice sings one note at a time.
  playedNote(write, false);
}

// voiceTick is the mark beside the menu entries: Play notes in…, which is
// on for a keyboard too, and Sing or whistle notes in, which is the
// microphone alone.
function voiceTick() {
  playInTick();
  const el = $("#voice-tick");
  if (el) el.textContent = voiceIn.on ? "✓" : "";
}

// setupVoice wires the bar's own controls.
function setupVoice() {
  $("#voice-shift")?.addEventListener("change", (e) => {
    voiceIn.shift = Number(e.target.value) || 0;
    remember("voiceShift", String(voiceIn.shift));
  });
  $("#voice-stop")?.addEventListener("click", () => stopVoice());
  const kept = Number(remembered("voiceShift"));
  if (Number.isFinite(kept) && kept >= -3 && kept <= 3) voiceIn.shift = kept;
}

/* ---------- the typing keyboard as a piano ---------- */

/*
 * Piano mode: the letters are a keyboard.
 *
 * Most people do not have a MIDI keyboard plugged in, and the ones who do
 * have not got it plugged in at the kitchen table. The keys are already
 * under the hands, so they are the keyboard: press a letter and the note
 * is written, exactly as a MIDI key is, through the same path and with the
 * same length from the toolbar. Asked for as "I would love to use the
 * keyboard like a piano so I can select the range easily".
 *
 * Three rows, three octaves, every row starting on C. One finger is one
 * note name whichever row it is in \u2014 D is always the third key along \u2014 so
 * there is one row to learn rather than twenty-six keys, and three octaves
 * are under the hands at once with nothing to switch between. That is the
 * range part of it: C3 to E6 without reaching for anything, and [ and ]
 * for the music that goes outside it.
 *
 * Held together is a chord. Not a stopwatch, which is what a MIDI keyboard
 * needs because all it ever says is that a key went down: here the program
 * can see that the first key is still down, so holding the lower note and
 * pressing the upper one stacks them, and letting go between them writes
 * two notes. That is what a piano does, and it is how the thirds and sixths
 * of a two-part study get typed \u2014 the reason the mode was asked for.
 *
 * It is a mode because it has to be: the letters are commands the rest of
 * the time, and twenty-six of them. So it is switched on deliberately, it
 * says so in the status line, it puts the whole map on the screen while it
 * is on, the menus strike through the keys they have lent it, and Escape
 * ends it. Nothing about it is remembered for next time.
 *
 * Only the diatonic notes are here. The accidental keys are untouched and
 * still arm the next note, and the key signature does the rest: the server
 * spells what it is sent by the key it is in, so F in D major is written
 * F sharp without anybody saying so. See PitchInKey.
 */

// The rows, bottom to top, written as the letters a QWERTY keyboard has in
// those places. A row is read left to right as a scale from the C it starts
// on. The rows run past an octave where the keys are there to be used \u2014 k
// and l carry the home row up to D5 \u2014 and stop short of the punctuation,
// which goes on meaning what it means everywhere else: the digits are still
// the note lengths and the full stop is still the dot.
const PIANO_ROWS = [
  { keys: "zxcvbnm", octave: 3 },
  { keys: "asdfghjkl", octave: 4 },
  { keys: "qwertyuiop", octave: 5 },
];

// The map the keys obey, kept by where a key is and not by what it prints:
// KeyA, not "a".
//
// Where a key is is the whole of what this layout is about \u2014 three rows
// one above another, the same finger the same note name in each \u2014 and on
// an AZERTY keyboard the letters are in different places, so a map kept by
// letter would have the rows crossing over each other. By place, the
// keyboard is three rows under the hands whatever is printed on it.
const PIANO_KEYS = new Map();
for (const row of PIANO_ROWS) {
  [...row.keys].forEach((k, i) => PIANO_KEYS.set(
    "Key" + k.toUpperCase(), { octave: row.octave, degree: i, letter: k }));
}

const PIANO_NAMES = ["C", "D", "E", "F", "G", "A", "B"];
const PIANO_SEMIS = [0, 2, 4, 5, 7, 9, 11];

const pianoIn = {
  // The keys that are down. A key pressed while this is not empty is a
  // notehead on the note the first one wrote.
  held: new Set(),
  // How many octaves the whole map has been moved, for a part that lies
  // outside the three rows. Shown on the map, so it is never a surprise.
  shift: 0,
  // What is printed on each key, where that is not what a QWERTY keyboard
  // prints. See pianoLabelOf.
  labels: new Map(),
};

// pianoNoteOf says what note a key plays, or nothing if it is not one of
// them. It is given a place on the keyboard \u2014 KeyA \u2014 and not a letter.
function pianoNoteOf(code) {
  const p = PIANO_KEYS.get(code);
  if (!p) return null;
  const octave = p.octave + Math.floor(p.degree / 7) + pianoIn.shift;
  const degree = p.degree % 7;
  return {
    name: PIANO_NAMES[degree] + octave,
    midi: (octave + 1) * 12 + PIANO_SEMIS[degree],
  };
}

// pianoLabelOf is the letter to write on a drawn key: what that key prints
// on the keyboard in front of the person, which is not always what it
// prints on a QWERTY one.
//
// Learnt two ways, because neither on its own covers everybody. Chrome and
// Edge will say outright what the layout is; Safari and the native window
// will not, so the keys themselves are taken at their word as they are
// pressed \u2014 a key pressed says what is written on it, and the picture
// corrects itself under the hands. See notePianoLabel.
function pianoLabelOf(code) {
  return pianoIn.labels.get(code) || PIANO_KEYS.get(code)?.letter || "";
}

// readKeyboardLayout asks the browser what is printed on the keys.
async function readKeyboardLayout() {
  try {
    const map = await navigator.keyboard?.getLayoutMap?.();
    if (!map) return false;
    let learnt = false;
    for (const code of PIANO_KEYS.keys()) {
      const ch = map.get(code);
      if (ch && ch.length === 1 && ch !== pianoLabelOf(code)) {
        pianoIn.labels.set(code, ch);
        learnt = true;
      }
    }
    return learnt;
  } catch (_) {
    return false; // not every browser has one, and it is not needed
  }
}

// notePianoLabel takes a key at its word about what is printed on it.
function notePianoLabel(code, ch) {
  if (!ch || ch.length !== 1 || !/\p{L}/u.test(ch)) return;
  if (!PIANO_KEYS.has(code) || pianoLabelOf(code) === ch) return;
  pianoIn.labels.set(code, ch);
  renderPianoKeys();
}

function togglePiano() {
  setPiano(!state.piano);
}

// setPiano switches the mode, and says so in every place somebody might be
// looking: the status line, the tick on the menu, the keys the menus have
// lent it, and the map along the bottom of the window.
function setPiano(on) {
  state.piano = !!on && !state.readOnly;
  // The two modes want the same letters, so only one is ever on.
  if (state.piano && state.letters) setLetters(false);
  pianoIn.held.clear();
  document.body.classList.toggle("piano-mode", state.piano);
  const strip = $("#pianokeys");
  if (strip) strip.hidden = !state.piano;
  if (state.piano) {
    renderPianoKeys();
    // Drawn first and corrected a moment later, where the browser will say
    // what the keys print: waiting on the answer to draw anything would
    // hold the keyboard back for a question most browsers cannot answer.
    void readKeyboardLayout().then((learnt) => learnt && renderPianoKeys());
  }
  markViewTicks();
  status(state.piano
    ? "Piano mode: the letters play. Hold one and press another for a chord, " +
      "[ and ] for an octave down or up, Escape to stop"
    : "Piano mode off \u2014 the letters are commands again");
}

/* ---------- letter mode ---------- */
// The letters as note names: a to g write that note, at the cursor, in the
// length the palette is holding. Asked for as "a mode where I can enter
// notes using letters such as abcdefg which disables the keyboard shortcuts
// on this while we type those notes, then quickly switch to the other
// regular mode".
//
// Piano mode is a keyboard laid out under the hands; this is the other way
// musicians name notes, by their letter, and the octave is left unsaid. It
// is the nearest one to the cursor, which then moves to the note written,
// so "c d e f g" climbs and "c b a" falls the way they are said \u2014 and
// shift with the up and down arrows, an octave anywhere else, is the way to
// a note further away. Shift with a letter adds the next note of that name
// above to the note just written, which is how a chord is spelled out: from
// the bottom up.
//
// While it is on every bare letter belongs to it. The ones that are not a
// note name do nothing rather than what they do everywhere else, because
// s, p and o save, print and open, and one of those typed among the notes
// is not a command anybody meant. r is the rest. N, the key that started
// it, stops it, and so does Escape: it is a mode to drop in and out of.
// What is not a letter goes on as it was \u2014 the digits are the lengths, the
// signs the accidentals, and shift with a letter that is not a note is
// still a tie or a slur.

// LETTER_NAMES is the scale, in the order the staff climbs it.
const LETTER_NAMES = "cdefgab";

// letterTarget is where a letter lands: from is the cursor's place as steps
// up from middle C, and the answer is the note of that name nearest to it \u2014
// at most three steps away either way, the fourth going up, so that "c f"
// is a fourth up and not a fifth down. For a chord it is the next of that
// name strictly above: a chord's notes are added from the bottom up.
function letterTarget(letter, from, chord) {
  const want = LETTER_NAMES.indexOf(letter);
  const here = ((from % 7) + 7) % 7;
  const up = (want - here + 7) % 7;
  if (chord) return from + (up || 7);
  return from + (up <= 3 ? up : up - 7);
}

// letterName names a place counted in steps from middle C, the way the
// server is asked for it: "f4", a letter and an octave. The key signature
// spells it, as it does a white key of the piano: f in G major is F sharp.
function letterName(steps) {
  return LETTER_NAMES[((steps % 7) + 7) % 7].toUpperCase() +
    String(4 + Math.floor(steps / 7));
}

function toggleLetters() {
  setLetters(!state.letters);
}

// setLetters switches the mode, and says so where it can be seen: a badge
// in the status bar for as long as it lasts, the tick in the menu, and the
// menus' keys struck through, as for the piano.
function setLetters(on) {
  state.letters = !!on && !state.readOnly;
  if (state.letters && state.piano) setPiano(false);
  document.body.classList.toggle("letter-mode", state.letters);
  const badge = $("#letter-badge");
  if (badge) badge.hidden = !state.letters;
  markViewTicks();
  status(state.letters
    ? "Letter mode: a\u2013g write notes, shift adds one to the chord, r a rest, " +
      "shift \u2191 \u2193 an octave \u2014 N or Escape to stop"
    : "Letter mode off \u2014 the letters are commands again");
}

// letterNote writes the note a letter names, or adds it to the chord.
function letterNote(letter, chord) {
  const sel = state.selection;
  if (!sel) {
    status("Click where the music should go first");
    return;
  }
  const bottom = clefBottom(sel.part);
  const to = letterTarget(letter, bottom + (sel.step ?? 0), chord);
  // The cursor goes with it, so the next letter is measured from here. Kept
  // on the page as moveCursorPitch keeps it; the note itself is written
  // where it was asked for.
  sel.step = Math.max(-10, Math.min(18, to - bottom));
  markSelection();
  playedNote(letterName(to), chord);
}

// letterRest writes a rest, in its turn among the notes: through the same
// queue, so a rest typed straight after a note does not land before it.
function letterRest() {
  if (!state.selection) {
    status("Click where the music should go first");
    return;
  }
  playedNote(null, false);
}

// lettersKey is what the mode does with a keystroke, and says whether it
// took it.
function lettersKey(e) {
  if (e.altKey || e.ctrlKey || e.metaKey) return false;
  const k = e.key;
  if (k === "Escape" || (k === "n" && !e.shiftKey)) {
    setLetters(false);
    return true;
  }
  // By what the key prints, not where it is: a note's name is a letter,
  // and on a French keyboard the a is where a Q is elsewhere. Caps Lock
  // prints capitals with no shift held, so the shift is asked of the key.
  if (/^[a-g]$/i.test(k)) {
    // A key held down repeats, and a repeat is not a note somebody typed.
    if (!e.repeat) letterNote(k.toLowerCase(), e.shiftKey);
    return true;
  }
  if (k === "r" && !e.shiftKey) {
    if (!e.repeat) letterRest();
    return true;
  }
  if (!e.shiftKey && /^\p{L}$/u.test(k)) {
    status("Letter mode: a\u2013g are notes \u2014 N or Escape for the other letters");
    return true;
  }
  return false;
}

// pianoPress plays one key of the drawn keyboard, by whatever pressed it.
//
// id is what is holding it down — the place on the keyboard for a typed
// key, the pitch for a black one clicked with the mouse — so that the same
// key released by the same finger lets go of it and nothing else does.
//
// note is a name for a white key and a number for a black one, and that is
// the difference between the two rows of a piano rather than an accident.
// A white key is a letter of the scale: press F in G major and you mean the
// F of that key, which is F sharp — which is what somebody typing a part in
// G major means every time, and what the key signature is there to say. A
// black key is a note outside the scale and has nothing but its sound to go
// on, so it goes as a number and is spelled by the key it lands in.
//
// It used to send the sounding pitch for both. Reported as "why are natural
// put? There is no need, I have to remove this all the time": every white
// key the signature altered came out as the natural of that letter, with a
// natural printed in front of it, and in three flats that is three notes of
// every scale.
function pianoPress(id, note) {
  // Still holding one means this is a notehead on it, and not the next
  // note. Decided here, while the fingers are where they are, rather than
  // where the note is written: the writing is a round trip to the server
  // and the hand will have moved on by the time it comes back.
  const join = pianoIn.held.size > 0;
  pianoIn.held.add(id);
  markPianoKeys();
  playedNote(note, join);
}

function pianoRelease(id) {
  if (!pianoIn.held.delete(id)) return;
  markPianoKeys();
}

// pianoKeyDown writes the note a key of the keyboard plays.
function pianoKeyDown(code) {
  const note = pianoNoteOf(code);
  if (!note) return false;
  // By name: a letter key is a letter of the scale. See pianoPress.
  pianoPress(code, note.name);
  return true;
}

function pianoKeyUp(code) {
  pianoRelease(code);
}

// lettingGo drops every key being held. A key that is down when the window
// loses focus never sends its keyup \u2014 the keystroke that switched windows
// went somewhere else \u2014 and a key the program still thinks is down makes
// the next note a chord with one written minutes ago.
function lettingGo() {
  for (const k of [...pianoIn.held]) pianoRelease(k);
}

// shiftPianoOctave moves the whole map, for the music that lies outside the
// three rows: a bass part under them, a piccolo part over them.
function shiftPianoOctave(by) {
  const was = pianoIn.shift;
  // Three either way, which is as far as there is anywhere to go: the top
  // row three octaves up is already past the top of a piano.
  pianoIn.shift = Math.max(-3, Math.min(3, was + by));
  if (pianoIn.shift === was) {
    status(by > 0 ? "The keys are as high as they go"
                  : "The keys are as low as they go");
    return;
  }
  renderPianoKeys();
  // The leftmost key of the home row, named by where it is: KeyA is that
  // place on every keyboard, whatever is printed on it.
  status("The home row starts on " + pianoNoteOf("KeyA").name);
}

// pianoWhites lists the keyboard the letters add up to, lowest note first:
// one entry a white key, with the letters that play it.
//
// Built from the rows rather than written out, so the picture and the keys
// cannot disagree. Two letters land on the same note where the rows overlap
// \u2014 the home row carries on to D5 and the top row starts at C5 \u2014 and that
// is worth seeing rather than hiding: both are printed on the key.
function pianoWhites() {
  const byMidi = new Map();
  for (const code of PIANO_KEYS.keys()) {
    const n = pianoNoteOf(code);
    const had = byMidi.get(n.midi) || { midi: n.midi, name: n.name, keys: [] };
    had.keys.push(code);
    byMidi.set(n.midi, had);
  }
  return [...byMidi.values()].sort((a, b) => a.midi - b.midi);
}

// renderPianoKeys draws a piano with the letters written on its keys.
//
// A picture of a keyboard rather than a list of letters, because that is
// the thing being explained: where a letter is on the keyboard is the whole
// of what there is to learn here, and three octaves drawn end to end say it
// at a glance \u2014 including that the rows overlap and that the hands sit
// where the music is. Asked for as "maybe we could see a piano and the keys
// written on it so it would be easier to understand".
//
// It is a real keyboard and not a diagram: every key plays, with the mouse,
// by the same rules as the letters \u2014 hold one down and press another and
// they are a chord. The black keys have no letter, because the letters are
// the notes of the scale and the key signature spells the rest; they are
// drawn because a keyboard without them is not one you can read, and they
// are clickable because once they are drawn, anybody will try.
function renderPianoKeys() {
  const board = $("#pianokeys-board");
  if (!board) return;
  board.textContent = "";
  // Which degrees have a black key above them: C, D, F, G and A. No E or
  // B, which is the gap that makes a keyboard readable at all.
  const sharped = new Set([0, 1, 3, 4, 5]);
  const whites = pianoWhites();
  for (const [i, note] of whites.entries()) {
    const printed = note.keys.map((c) => pianoLabelOf(c).toUpperCase());
    const key = document.createElement("div");
    key.className = "piano-white";
    key.dataset.keys = note.keys.join(" ");
    key.title = note.name + " \u2014 press " + printed.join(" or ");

    const name = document.createElement("span");
    name.className = "piano-name";
    name.textContent = note.name;
    const letters = document.createElement("span");
    letters.className = "piano-letters";
    for (const ch of printed) {
      const kbd = document.createElement("kbd");
      kbd.textContent = ch;
      letters.append(kbd);
    }
    key.append(name, letters);
    pianoPlayable(key, note.keys[0], note.name);

    // The black key sits astride the line between this white one and the
    // next, which is where it is on a piano \u2014 and only where there is a
    // next one for it to sit against.
    const degree = PIANO_NAMES.indexOf(note.name[0]);
    if (sharped.has(degree) && i < whites.length - 1) {
      const black = document.createElement("div");
      black.className = "piano-black";
      black.title = note.name[0] + "\u266f" + note.name.slice(1) +
        " \u2014 no letter: the key signature spells the sharps and flats, " +
        "and # _ = write one on the note";
      pianoPlayable(black, "#" + (note.midi + 1), note.midi + 1);
      key.append(black);
    }
    board.append(key);
  }
  const shift = $("#pianokeys-shift");
  if (shift) {
    shift.textContent = pianoIn.shift
      ? "moved " + Math.abs(pianoIn.shift) +
        (Math.abs(pianoIn.shift) === 1 ? " octave " : " octaves ") +
        (pianoIn.shift > 0 ? "up" : "down")
      : "";
  }
  markPianoKeys();
}

// pianoPlayable makes a drawn key play when it is pressed with the mouse.
//
// mousedown and mouseup rather than click, so that the mouse is a finger
// like any other: hold a key down with it and type a letter, and the two
// are a chord.
function pianoPlayable(el, id, note) {
  el.dataset.id = id;
  el.addEventListener("mousedown", (e) => {
    e.preventDefault(); // the music keeps the focus
    e.stopPropagation(); // a black key is drawn over a white one
    pianoPress(id, note);
  });
  const up = (e) => {
    e.stopPropagation();
    pianoRelease(id);
  };
  el.addEventListener("mouseup", up);
  el.addEventListener("mouseleave", up);
}

// markPianoKeys lights the keys that are held, which is what says a chord
// is being built rather than two notes written one after the other.
function markPianoKeys() {
  for (const el of $$("#pianokeys-board [data-keys]")) {
    el.classList.toggle("down",
      el.dataset.keys.split(" ").some((c) => pianoIn.held.has(c)));
  }
  for (const el of $$("#pianokeys-board .piano-black")) {
    el.classList.toggle("down", pianoIn.held.has(el.dataset.id));
  }
}

// slash writes a rhythmic slash of the length the palette shows instead
// of a note: the / key.
async function insertAtSelection(rest, keepSelection, slash) {
  const sel = state.selection;
  if (!sel) {
    status("Click a bar first");
    return;
  }
  // What was picked up is written over; what the cursor is pointing between
  // is written into. A range of notes is neither: it is not one thing to
  // replace, so it falls back to writing.
  const replacing = !!sel.replace && state.multi.length <= 1 && sel.at > 0;
  const p = new URLSearchParams({
    part: String(sel.part),
    measure: String(sel.measure),
    at: String(replacing ? sel.at - 1 : sel.at),
    step: String(sel.step),
    dur: state.tool.duration,
    kind: rest ? "rest" : slash ? "slash" : "note",
  });
  if (state.tool.dots > 0) p.set("dots", String(state.tool.dots));
  if (replacing) p.set("replace", "1");
  if (!rest && !slash && state.tool.accidental !== "none") {
    p.set("accidental", state.tool.accidental);
  }
  // On a drum staff, which drum rather than where the click landed. A
  // drummer picks the snare and then says where in the bar; making them
  // remember which line it is on and hit it is the wrong way round.
  if (!rest && !slash && state.tool.drum !== null && isDrumStaff(sel.part)) {
    p.set("drum", String(state.tool.drum));
  }
  withVoice(p);
  const res = await fetch("/api/insert?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not insert: " + (await res.text()).trim());
    return;
  }
  // The note is written, so the accidental that was held has been used up.
  // Not after a rest, which never carried it.
  if (!rest && !slash) useAccidental();
  // A bar that is already full sends what is written next into the bar after
  // it, making one if there is none, so the answer says where the note ended
  // up rather than where it was aimed. The cursor follows it there, which is
  // what makes writing bar after bar a matter of carrying on clicking.
  const where = await res.json().catch(() => null);
  // Heard as it is written, before the score is drawn again: the drawing
  // is the slow part and the point of this is that it answers the moment
  // the key is pressed.
  soundAsWritten(where);
  const moved = where && where.measure !== undefined && where.measure !== sel.measure;
  // The pen says which line of the staff it went into, so that is the line
  // the cursor is in now. It matters because at counts the elements of one
  // voice and not of the bar: with the cursor still claiming the first
  // voice, everything that looks up "the note just written" by counting
  // along the bar found somebody else's note — a dynamic, a tie or a sign
  // typed straight afterwards landed in the voice above.
  sel.voice = state.voice;
  if (where && where.measure !== undefined) {
    // where.at is already the place after the element, whether it was
    // written in or written over.
    sel.measure = where.measure;
    sel.at = where.at;
  } else {
    sel.at += 1;
  }
  // One correction at a time: having written over what was picked up, the
  // cursor is past it and the next thing typed is written, not another
  // replacement.
  sel.replace = false;
  sel.ref = null;
  // And nothing is picked up any more. Writing is not a selecting
  // gesture: whatever was held before it — a range dragged out, a note
  // pointed at — is behind you now.
  //
  // It was left standing, and heldForMoving asks about a range before it
  // asks whether the note was merely written, so the up and down arrows
  // went on moving whatever had been picked up earlier instead of aiming
  // the next note. The arrow after writing a note is somebody saying
  // where the next one goes.
  state.multi = [];
  state.anchor = null;
  state.focus = null;
  await refreshScore();
  // Select what was just written, so a dynamic or a stem change lands on it.
  // By voice and index rather than by counting along the drawn bar: the
  // drawing lists every voice, so in a bar of two the note written second
  // in the lower line sits nowhere near that place in the list.
  const el = drawnAt(sel.part, sel.measure, sel.at - 1, sel.voice);
  if (el) sel.ref = el.ref;
  // A notehead of a chord picked up earlier is not a notehead of this.
  sel.head = null;
  // Selected, but not picked up: see heldForMoving. What was just written
  // is what a dynamic or a stem change should land on, and it is not what
  // an arrow key should move — the gesture after writing a note is to go
  // up or down and write the next one.
  sel.wrote = true;
  // A bar with no room left in it is no place for the caret.
  //
  // The next note written there goes into the bar after anyway — the server
  // sends it on — so a caret sitting past the last note of a full bar is
  // pointing at somewhere nothing can be written, hard against the barline.
  // It belongs at the start of the next bar, which is where the writing is
  // about to carry on.
  //
  // What was just written stays selected, so a dynamic or a stem change
  // still lands on it: the caret says where the next note goes and the
  // selection says what the last one was, and after a bar fills those are
  // two different places.
  carryCaretOn(sel);
  markSelection();
  // Writing is the one thing that moves the caret a note at a time, and the
  // only thing that moves it without anybody having asked to go anywhere.
  scrollSelectionIntoView();
  let what = rest ? "Rest" : slash ? state.tool.duration + " slash" : state.tool.duration + " note";
  if (replacing) {
    what = "Replaced with a " + (rest ? "rest" : state.tool.duration + (slash ? " slash" : " note"));
  }
  // On a drum staff, say which drum. "quarter note" tells a drummer nothing
  // about what they just wrote.
  if (!rest && !slash && isDrumStaff(sel.part)) {
    const name = drumName(state.tool.drum, sel.step);
    if (name) what = name + ", " + state.tool.duration;
  }
  status(moved ? `${what} — bar ${barNumberOf(sel.measure)}` : what + " inserted");
  void keepSelection;
}

// addPitch stacks another notehead on a note or chord already written.
//
// What is left behind is the same state writing a note leaves behind, and for
// the same reason: adding a notehead is writing. A chord is built from the
// bottom up — write the lowest, move the cursor, add the next — so the arrow
// that comes after has to move the cursor, and leaving the chord picked up
// meant the arrow moved the chord instead. The note just added went back
// where it came from and took the rest of the chord with it.
async function addPitch(hit, el, step, drum) {
  const voice = el.voice || 0;
  const p = new URLSearchParams({
    part: String(hit.part),
    measure: String(hit.measure),
    index: String(el.index),
    step: String(step),
  });
  // On a drum staff, which drum: it goes on its own line with its own
  // notehead, and step is that line, which the caller knows from the pad.
  if (drum !== undefined && drum !== null) {
    p.set("drum", String(drum));
  } else if (state.tool.accidental !== "none") {
    p.set("accidental", state.tool.accidental);
  }
  // The line of the staff the note is written in. Without it the notehead
  // was stacked on the first voice's element at the same index, which in a
  // bar of two voices is a different note.
  withVoice(p, voice);
  const res = await fetch("/api/addpitch?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal((await res.text()).trim());
    return;
  }
  soundAsWritten(await res.json().catch(() => null));
  // The notehead carries it now, so the pen does not.
  useAccidental();
  state.multi = [];
  // This chord is both ends of a selection now, the way a clicked note is:
  // an anchor left pointing at whatever was picked up before would make the
  // next shift-click select a passage starting somewhere else entirely.
  state.anchor = { part: hit.part, measure: hit.measure, index: el.index, voice };
  state.focus = null;
  state.selection = {
    part: hit.part, measure: hit.measure, at: el.index + 1, voice,
    step: step,
    // Which notehead this is, so a sign or a Backspace straight afterwards
    // is about the note just added and not about the whole chord.
    head: step,
    ref: null,
    replace: false,
    // Selected, so a dynamic or a tie lands on the chord; not picked up, so
    // the arrows aim the next note. See heldForMoving.
    wrote: true,
  };
  await refreshScore();
  const now = drawnAt(hit.part, hit.measure, el.index, voice);
  if (now) state.selection.ref = now.ref;
  // The caret belongs where the next note goes, and the chord just added to
  // may be the one that filled its bar — reached from the next bar, which is
  // where the caret had already been carried. Without this the caret came
  // back over the barline and sat hard against it, pointing at a bar with no
  // room in it. Adding a notehead is writing, so it leaves the caret where
  // writing leaves it.
  carryCaretOn(state.selection);
  markSelection();
  status("Added to the chord");
}

async function deleteSelected() {
  // A box that took in markings as well as notes: everything in it goes.
  if (state.selection?.boxed?.length) {
    await deleteBoxed();
    return;
  }
  // A symbol was picked up by clicking it. It is picked the way a
  // hairpin is and is not part of the note selection, so it has to be
  // asked about here — and it comes first, because a symbol sitting over
  // a note is what the click landed on and is what somebody pressing
  // delete means.
  if (pickedSymbol) {
    const p = new URLSearchParams({
      part: String(pickedSymbol.part), measure: String(pickedSymbol.measure),
      at: String(pickedSymbol.index + 1), name: pickedSymbol.name,
    });
    withVoice(p, pickedSymbol.voice);
    const res = await fetch("/api/removesymbol?" + p, { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    const gone = pickedSymbol.name;
    pickedSymbol = null;
    await refreshScore();
    status("Removed " + gone);
    return;
  }

  // A swell was picked up by clicking it. Both of its ends go: a hairpin
  // with its start cleared and its end left behind opens and never closes,
  // and is drawn to the end of the system.
  const hair = state.selection?.hairpin;
  if (hair && !state.multi.length) {
    const ends = [refTarget(hair.from), refTarget(hair.to)].filter(Boolean);
    if (!ends.length) {
      tellRefusal("Could not find that hairpin any more");
      return;
    }
    const res = await fetch(
      "/api/hairpin?hairpin=none&sel=" + encodeURIComponent(ends.join(",")),
      { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    state.selection.hairpin = null;
    await refreshScore();
    status(`${hair.kind} removed`);
    return;
  }
  // A change of key or meter was picked up by clicking it: the key or the
  // meter before it carries on.
  const signChange = state.selection?.signChange;
  if (signChange && !state.multi.length) {
    const key = signChange.kind === "key";
    const p = new URLSearchParams({ part: String(signChange.part), at: String(signChange.measure) });
    p.set(key ? "remove" : "time", key ? "1" : "none");
    const res = await fetch((key ? "/api/setkey?" : "/api/staff?") + p.toString(),
                            { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    state.selection.signChange = null;
    await refreshScore();
    status(`The ${key ? "key" : "meter"} change at bar ${barNumberOf(signChange.measure)} is gone`);
    return;
  }
  // A change of clef was picked up by clicking it. The music after it goes
  // back to being read in the clef before it.
  const clefChange = state.selection?.clefChange;
  if (clefChange && !state.multi.length) {
    const p = new URLSearchParams({
      clef: "none", part: String(clefChange.part), measure: String(clefChange.measure),
    });
    if (clefChange.at !== undefined && clefChange.at !== null) {
      p.set("sel", selOf(clefChange.part, clefChange.measure, clefChange.at, clefChange.voice || 0));
    } else {
      p.set("head", "1");
    }
    withVoice(p, clefChange.voice || 0);
    const res = await fetch("/api/clef?" + p.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    state.selection.clefChange = null;
    await refreshScore();
    status("Clef change removed");
    return;
  }
  // An octave line was picked up by clicking it. The whole of it goes,
  // from the note it opens on to where it stops, however far that is.
  const ottava = state.selection?.octaveLine;
  if (ottava && !state.multi.length) {
    const from = refTarget(ottava.from);
    if (!from) {
      tellRefusal("Could not find that octave line any more");
      return;
    }
    const res = await fetch(
      "/api/octave?octave=none&whole=1&sel=" + encodeURIComponent(from),
      { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    state.selection.octaveLine = null;
    await refreshScore();
    status("Octave line removed");
    return;
  }
  // A pedal was picked up by clicking it. Both of its ends go: a pedal
  // left with its start and no end is held to the end of the piece.
  const ped = state.selection?.pedal;
  if (ped && !state.multi.length) {
    const ends = [refTarget(ped.from), refTarget(ped.to)].filter(Boolean);
    if (!ends.length) {
      tellRefusal("Could not find that pedal any more");
      return;
    }
    const res = await fetch(
      "/api/pedal?pedal=none&sel=" + encodeURIComponent([...new Set(ends)].join(",")),
      { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    state.selection.pedal = null;
    await refreshScore();
    status("Pedal removed");
    return;
  }
  // A roll was picked up by clicking its sign: the roll comes off and the
  // chord stays.
  if (state.selection?.arpeggio && !state.multi.length) {
    const d = await mark("arpeggio", { arpeggio: "none" }, "Roll removed");
    if (d && state.selection) state.selection.arpeggio = null;
    return;
  }
  // A line from one staff to the other was picked up by clicking it: the
  // line goes and the note and the rest it joined stay.
  const join = state.selection?.staffLine;
  if (join && !state.multi.length) {
    const ends = [refTarget(join.from), refTarget(join.to)].filter(Boolean);
    if (ends.length !== 2) {
      tellRefusal("Could not find that line any more");
      return;
    }
    const p = new URLSearchParams({ sel: ends.join(","), remove: "1" });
    const res = await fetch("/api/staffline?" + p.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    state.selection.staffLine = null;
    await refreshScore();
    status("Line to the other staff taken away");
    return;
  }
  // A tie or a slur was picked up by clicking it. Both of its ends go, and
  // only its own ends: a note in the middle of a phrase closes one slur and
  // opens the next, and a note held through three bars stops one tie and
  // starts another on the same notehead.
  const arc = state.selection?.arc;
  if (arc && !state.multi.length) {
    const ends = [refTarget(arc.from), refTarget(arc.to)].filter(Boolean);
    if (!ends.length) {
      tellRefusal(`Could not find that ${arc.kind} any more`);
      return;
    }
    const p = new URLSearchParams({
      ends: "1", sel: ends.join(","),
      [arc.kind]: "none",
    });
    // Which notehead of the chord, for a tie: a chord is tied notehead by
    // notehead and the others keep theirs.
    if (arc.kind === "tie") p.set("step", String(arc.step));
    const res = await fetch(`/api/${arc.kind}?` + p.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    state.selection.arc = null;
    await refreshScore();
    status(arc.kind === "tie" ? "Tie removed" : "Slur removed");
    return;
  }

  // A tremolo was picked up by clicking its beams. Both of its notes go
  // back to being notes: half a mark draws nothing and plays as an ordinary
  // note, but it is still in the file for the next thing written beside it
  // to pair with.
  const trem = state.selection?.tremolo;
  if (trem && !state.multi.length) {
    const first = refTarget(trem.from);
    if (!first) {
      tellRefusal("Could not find that tremolo any more");
      return;
    }
    const res = await fetch(
      "/api/tremolo?strokes=0&sel=" + encodeURIComponent(first),
      { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    state.selection.tremolo = null;
    await refreshScore();
    status("Tremolo removed");
    return;
  }

  // A group was picked up by its figure. The figure goes and the notes
  // stay, each written as it was drawn.
  const tup = state.selection?.tuplet;
  if (tup && !state.multi.length) {
    const where = refTarget(tup.from);
    if (!where) {
      tellRefusal("Could not find that tuplet any more");
      return;
    }
    const { part, measure, voice, index } = readSel(where);
    const p = new URLSearchParams({
      free: "1", part: String(part), measure: String(measure),
      at: String(index + 1),
    });
    withVoice(p, voice);
    const res = await fetch("/api/tuplet?" + p.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not take it off: " + (await res.text()).trim());
      return;
    }
    const d = await res.json();
    state.selection.tuplet = null;
    await refreshScore();
    status(`Grouping taken off — ${d.freed} ` +
      (d.freed === 1 ? "note is" : "notes are") + " written as they stand");
    return;
  }

  // A tempo marking was picked up by clicking it, so it is the change that
  // goes and the bar carries on at the speed it had before.
  const atBar = state.selection?.tempo;
  if (atBar !== undefined && atBar !== null && !state.multi.length) {
    if (atBar === 0) {
      status("The piece has a speed whether or not anybody chose it");
      return;
    }
    const res = await fetch("/api/tempo?remove=1&measure=" + atBar,
                            { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    state.selection.tempo = null;
    await refreshScore();
    status(`Bar ${atBar + 1} carries on at the tempo before it`);
    return;
  }
  // A chord symbol was picked up by clicking it, so it is the chord that
  // goes and not the note holding it up.
  if (state.selection?.chordSymbol && !state.multi.length) {
    const was = state.selection.chordSymbol;
    await markChord({ chord: "none" }, `${was} removed`);
    if (state.selection) state.selection.chordSymbol = null;
    return;
  }
  // A mark on a note was picked up by clicking it, so it is the mark that
  // goes and the note stays.
  if (state.selection?.articulation && !state.multi.length) {
    const a = state.selection.articulation;
    const d = await mark("articulation",
      { articulation: a.mark, remove: "1", ...pickedHead() },
      `${t(articulationLabel(a.mark))} removed`);
    if (d && state.selection) state.selection.articulation = null;
    return;
  }
  // A rehearsal mark was picked up by clicking it, so it is the letter
  // that goes and the bar stays. The marks after it move up the sequence
  // by themselves, which is what makes them worth keeping as places.
  // A sign or a direction was picked up by clicking it: that is what goes.
  if (state.selection?.sign && !state.multi.length) {
    const s = state.selection.sign;
    const what = s.kind === "jump" ? "jump" : "sign";
    const res = await fetch(
      `/api/jump?measure=${s.measure}&${what}=none`, { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    if (state.selection) state.selection.sign = null;
    await refreshScore();
    status(`${s.text} removed`);
    return;
  }
  // And a volta bracket, over every bar it covered.
  if (state.selection?.ending && !state.multi.length) {
    const v = state.selection.ending;
    const res = await fetch(
      `/api/ending?measure=${v.measure}&to=${v.to}&ending=none`, { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    if (state.selection) state.selection.ending = null;
    await refreshScore();
    status(`Ending ${v.text} removed`);
    return;
  }
  if (state.selection?.marker && !state.multi.length) {
    const m = state.selection.marker;
    const res = await fetch(
      "/api/marker?measure=" + m.measure + "&text=", { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    if (state.selection) state.selection.marker = null;
    await refreshScore();
    status(`Mark ${m.text} removed`);
    return;
  }
  // Words were picked up by clicking them, so it is the words that go and
  // not the note holding them up.
  if (state.selection?.textMark && !state.multi.length) {
    const t = state.selection.textMark;
    const p = new URLSearchParams({
      part: String(t.part), measure: String(t.measure),
      at: String(state.selection.at), text: "", index: String(t.index),
    });
    withVoice(p, state.selection.voice);
    const res = await fetch("/api/text?" + p.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not remove it: " + (await res.text()).trim());
      return;
    }
    if (state.selection) state.selection.textMark = null;
    await refreshScore();
    status(`\u201c${t.text}\u201d removed`);
    return;
  }
  // A dynamic was picked up by clicking it, so it is the dynamic that goes.
  if (state.selection?.dynamic && !state.multi.length) {
    const was = state.selection.dynamic;
    await setDynamic("none");
    // There is nothing there to have selected any more.
    if (state.selection) state.selection.dynamic = null;
    status(`${was} removed`);
    return;
  }
  if (state.multi.length) {
    const sel = state.multi.map((m) => selOf(m.part, m.measure, m.index, m.voice)).join(",");
    const res = await fetch("/api/deleteselection?sel=" + encodeURIComponent(sel),
                            { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not delete: " + (await res.text()).trim());
      return;
    }
    const n = state.multi.length;
    state.multi = [];
    await refreshScore();
    status(`Deleted ${n}`);
    return;
  }
  const sel = state.selection;

  // A bar with nothing in it: the bar is what goes.
  if (emptyBarPicked() !== null) {
    await removeMeasure();
    return;
  }

  // A whole bar picked up: everything in it goes and the empty bar stays.
  // A bar has no element of its own to point at, so this used to fall
  // through to "nothing selected to delete" — which is the one thing
  // somebody who has just clicked a bar knows to be untrue.
  if (sel && sel.bar) {
    // One request a run: the server empties from a bar to a bar, and a
    // set put together one bar at a time may have bars between that were
    // not picked up.
    let removed = 0;
    for (const run of barRuns(sel)) {
      const p = new URLSearchParams({
        part: String(run.part), measure: String(run.from),
        to: String(run.to),
      });
      const res = await fetch("/api/clearmeasure?" + p.toString(),
                              { method: "POST" });
      if (!res.ok) {
        tellRefusal("Could not empty it: " + (await res.text()).trim());
        return;
      }
      const d = await res.json().catch(() => ({}));
      removed += d.removed || 0;
    }
    await refreshScore();
    const bars = selectedBars(sel);
    const which = bars.length === 1
      ? `Bar ${barNumberOf(bars[0].measure)}`
      : (sel.bars
          ? `Bars ${[...new Set(bars.map((b) => barNumberOf(b.measure)))].join(", ")}`
          : `Bars ${barNumberOf(sel.measure)}\u2013${barNumberOf(sel.barTo)}`);
    status(removed ? `${which} emptied — ${removed} removed`
                   : `${which} ${bars.length === 1 ? "was" : "were"} already empty`);
    return;
  }

  // What the caret is standing just after, which is behind the barline when
  // the caret has been carried into the next bar. Backspace straight after
  // writing the note that filled a bar used to answer "nothing selected to
  // delete", which is the one thing somebody who has just written a note
  // knows to be untrue. By the caret and not by what is picked up, because
  // aiming the next note with an arrow lets go of this one on purpose and
  // Backspace after that still means the note behind the caret.
  //
  // Not a caret a click put at the front of a bar, though. Nothing was
  // written a moment ago there, and the bar before is not what was pointed
  // at.
  if (sel && sel.placed && sel.at === 0 &&
      (sel.ref === null || sel.ref === undefined)) {
    status("Nothing before the cursor in this bar to delete");
    return;
  }
  const gone = !sel ? null : elementBeforeCaret();
  if (!gone) {
    status("Nothing selected to delete");
    return;
  }
  const p = new URLSearchParams({
    part: String(sel.part), measure: String(gone.hit.measure),
    at: String(gone.el.index),
    // The notehead that was clicked, where one was: a note of a chord
    // picked up and deleted is that note, not the chord it is in.
    ...pickedHead(),
    // And a grace note picked up is that grace note, not the note it
    // leans on — which is what deleting would otherwise have taken.
    ...(sel.grace !== null && sel.grace !== undefined
      ? { grace: String(sel.grace) } : {}),
  });
  withVoice(p, sel.voice);
  const res = await fetch("/api/delete?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not delete: " + (await res.text()).trim());
    return;
  }
  const d = await res.json().catch(() => ({}));
  // What is left says what happened. A notehead taken out of a chord
  // leaves the chord there and the caret where it was; anything else
  // leaves a gap, and the caret steps back into it.
  if (d && d.left > 0) {
    sel.head = null;
    await refreshScore();
    markSelection();
    status(d.left === 1 ? "Notehead removed — one note left"
                        : `Notehead removed — ${d.left} left`);
    return;
  }
  // Into the gap it left — which is in the bar the note was in, not the bar
  // the caret had been carried on to.
  sel.measure = gone.hit.measure;
  sel.at = gone.el.index;
  sel.head = null;
  await refreshScore();
  status("Deleted");
}

async function setBarline(style) {
  const sel = state.selection;
  if (!sel) {
    status("Click the bar whose barline you want to change");
    return;
  }
  const p = new URLSearchParams({
    part: String(sel.part), measure: String(sel.measure), style,
  });
  const res = await fetch("/api/barline?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not set the barline: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status("Barline: " + style);
}

// refreshScore redraws and reloads the hit regions, which move whenever the
// music changes.
async function refreshScore() {
  await drawScore();
  await loadHits();
  await loadInfo();
  markSelection();
  // The grid and the rest laid over the score went with the drawing the
  // score replaced.
  drawRefreshed();
}

// markSelection draws what is selected.
//
// A selection should look like one thing, not like a handful of recoloured
// noteheads: a rounded rectangle drawn around exactly what is picked up, the
// way every notation program worth using does it. The notes are tinted too,
// but the rectangle is what the eye reads.
function markSelection() {
  rememberCursor();
  // The typing line stands where the cursor is, so it moves when the
  // cursor does.
  placeTypeBar();
  // The drum pads belong to the staff the cursor is on, and the cursor has
  // just moved.
  showDrumPad();
  // The harmonics panel follows what is picked up, so that writing a chord
  // and looking at it are the same gesture.
  if (state.harm?.open && !state.harm.following) void refreshHarmonics();
  const svg = currentSVG();
  if (!svg) return;
  // Everything the last selection drew. Picking something up replaces what
  // was picked up before, so none of this survives into the next one.
  svg.querySelectorAll("rect.selection").forEach((r) => r.remove());
  // The lit tie or slur, which is drawn rather than tinted and so has to be
  // taken away rather than untinted. Left behind, every curve ever clicked
  // stayed lit: clicking a slur, then a tie, then a note showed all three
  // picked up at once.
  svg.querySelectorAll("path.selection-arc").forEach((n) => n.remove());
  svg.querySelectorAll(".selected").forEach((n) => n.classList.remove("selected"));
  // And the writing cursor, which is redrawn below. Appending a new one
  // without taking the old one away left a trail of them down the bar: every
  // place the cursor had been was still on the page.
  svg.querySelectorAll(".write-cursor").forEach((n) => n.remove());
  // The review tints, which are redrawn with everything else that is laid
  // over the music rather than engraved in it.
  drawReviews(svg);

  const sel = state.selection;
  if (!sel) return;
  const z = state.zoom;

  // What a box took in besides notes, each lit the way it is lit when it
  // is clicked on its own; the notes are lit below, as any are.
  for (const m of sel.boxed || []) {
    if (m.kind === "arc") {
      svg.insertBefore(selectionArc(m.item, z), svg.firstChild);
      continue;
    }
    const b = m.box || (m.kind === "grace"
      ? { x: m.item.x, y: m.item.y - 0.5, width: m.item.width, height: 1 }
      : m.item);
    svg.insertBefore(
      selectionRect(b.x - 0.3, b.y - 0.3, b.width + 0.6, b.height + 0.6, z),
      svg.firstChild);
  }
  if (sel.boxed?.length && !state.multi.length) return;

  // A dynamic picked up by clicking it: the box goes round the marking
  // itself, under the staff, not round the note it is written on. Seeing a
  // notehead light up after clicking an ff would say the wrong thing about
  // what Backspace is going to take away.
  // A whole bar picked up: the box goes round the bar.
  //
  // Nothing was drawn at all before, which is why the gesture was a guess.
  // A barline has a bar on either side of it, so shift-clicking one and
  // seeing no change left nothing to say which of the two had been picked
  // up — and then Delete emptied whichever it was. Shown, there is nothing
  // to wonder about.
  if (sel.bar) {
    // One box per bar, not one box round the lot: a run of bars can turn
    // the corner at the end of a system, and a single rectangle round the
    // first and the last would be a rectangle round the whole page.
    let drew = false;
    for (const b of selectedBars(sel)) {
      const hit = state.hits.find(
        (h) => h.part === b.part && h.measure === b.measure);
      if (!hit) continue;
      let top = hit.staffTop - 1.6;
      let bottom = hit.staffTop + staffHeightOf(hit) + 1.6;
      // Round the music, not only round the staff: a run climbing above the
      // staff is as much a part of the bar as the notes inside it.
      for (const el of hit.elements || []) {
        const a = Math.min(el.y, el.y2 ?? el.y) - 1.4;
        const b = Math.max(el.y, el.y2 ?? el.y) + 1.4;
        if (a < top) top = a;
        if (b > bottom) bottom = b;
      }
      svg.insertBefore(
        selectionRect(hit.x0, top, hit.x1 - hit.x0, bottom - top, z),
        svg.firstChild);
      drew = true;
    }
    if (drew) return;
  }

  if (sel.hairpin) {
    const h = sel.hairpin;
    svg.insertBefore(
      selectionRect(h.x - 0.3, h.y - 0.5, h.width + 0.6, h.height + 1.0, z),
      svg.firstChild);
    return;
  }

  // A curve picked up by clicking it. The curve itself is lit: it is the
  // whole of the mark, and lighting the notes at its ends would say
  // Backspace was about to take those away.
  if (sel.arc) {
    svg.insertBefore(selectionArc(sel.arc, z), svg.firstChild);
    return;
  }
  if (sel.clefChange || sel.signChange) {
    const was = sel.clefChange || sel.signChange;
    const c = (state.headers || []).find((h) => h.change && h.kind === was.kind &&
      h.part === sel.part && h.measure === sel.measure &&
      (h.at ?? null) === (was.at ?? null)) || was;
    svg.insertBefore(selectionRect(c.x0 - 0.3, c.top, c.x1 - c.x0 + 0.6,
      c.bottom - c.top, z), svg.firstChild);
    return;
  }
  if (sel.pedal) {
    const p = (state.spans || []).find((x) => x.kind === "pedal" &&
      x.from === sel.pedal.from) || sel.pedal;
    const right = Math.max(p.x2, p.x1 + 3.5);
    svg.insertBefore(selectionRect(p.x1 - 0.4, p.y1 - 1.1, right - p.x1 + 0.8,
      p.y2 - p.y1 + 1.6, z), svg.firstChild);
    return;
  }
  if (sel.octaveLine) {
    const o = (state.spans || []).filter((x) => x.kind === "octave" &&
      x.from === sel.octaveLine.from);
    for (const p of (o.length ? o : [sel.octaveLine])) {
      svg.insertBefore(selectionRect(p.x1 - 0.3, p.y1 - 0.2, p.x2 - p.x1 + 0.6,
        p.y2 - p.y1 + 0.4, z), svg.firstChild);
    }
    return;
  }
  if (sel.arpeggio) {
    const a = (state.arpeggios || []).find((x) => x.ref === sel.ref) || sel.arpeggio;
    svg.insertBefore(selectionRect(a.x - 0.3, a.y - 0.3, a.width + 0.6,
      a.height + 0.6, z), svg.firstChild);
    return;
  }
  if (sel.staffLine) {
    const l = sel.staffLine;
    // A straight curve is a straight line: the control point halfway.
    svg.insertBefore(selectionArc({ x1: l.x1, y1: l.y1, x2: l.x2, y2: l.y2,
      cx: (l.x1 + l.x2) / 2, cy: (l.y1 + l.y2) / 2 }, z), svg.firstChild);
    return;
  }

  if (sel.tremolo) {
    const t = sel.tremolo;
    svg.insertBefore(
      selectionRect(t.x - 0.4, t.y - 0.4, t.width + 0.8, t.height + 0.8, z),
      svg.firstChild);
    return;
  }

  // The figure alone, not the notes under it: lighting those would say
  // Backspace was about to take the music away.
  if (sel.tuplet) {
    const t = sel.tuplet;
    svg.insertBefore(
      selectionRect(t.x - 0.3, t.y - 0.3, t.width + 0.6, t.height + 0.6, z),
      svg.firstChild);
    return;
  }

  if (sel.tempo !== undefined && sel.tempo !== null) {
    const t = (state.tempos || []).find((x) => x.measure === sel.tempo);
    if (t) {
      svg.insertBefore(
        selectionRect(t.x - 0.4, t.y - 0.4, t.width + 0.8, t.height + 0.8, z),
        svg.firstChild);
      return;
    }
  }

  if (sel.dynamic) {
    const d = (state.dynamics || []).find(
      (x) => x.part === sel.part && x.measure === sel.measure && x.ref === sel.ref);
    if (d) {
      svg.insertBefore(
        selectionRect(d.x - 0.4, d.y - 0.4, d.width + 0.8, d.height + 0.8, z),
        svg.firstChild);
      return;
    }
  }

  if (sel.articulation) {
    const a = (state.articulations || []).find(
      (x) => x.part === sel.part && x.measure === sel.measure &&
             x.ref === sel.ref && x.mark === sel.articulation.mark);
    if (a) {
      svg.insertBefore(
        selectionRect(a.x - 0.4, a.y - 0.4, a.width + 0.8, a.height + 0.8, z),
        svg.firstChild);
      return;
    }
  }

  // A grace note picked up: the box goes round the small notehead and not
  // round the note it leans on. The two are a notehead apart on the page,
  // and lighting the wrong one would say the wrong thing about what
  // Backspace is about to take away.
  if (sel.grace !== null && sel.grace !== undefined) {
    const g = (state.graces || []).find(
      (x) => x.part === sel.part && x.measure === sel.measure &&
             x.index === sel.at - 1 && x.ord === sel.grace);
    if (g) {
      svg.insertBefore(
        selectionRect(g.x - 0.3, g.y - 0.7, g.width + 0.6, 1.4, z),
        svg.firstChild);
      return;
    }
  }

  if (sel.sign) {
    const s = (state.signs || []).find(
      (x) => x.measure === sel.sign.measure && x.kind === sel.sign.kind &&
             x.text === sel.sign.text);
    if (s) {
      svg.insertBefore(
        selectionRect(s.x - 0.4, s.y - 0.4, s.width + 0.8, s.height + 0.8, z),
        svg.firstChild);
      return;
    }
  }

  if (sel.ending) {
    const v = (state.endings || []).find(
      (x) => x.measure === sel.ending.measure && x.to === sel.ending.to);
    if (v) {
      svg.insertBefore(
        selectionRect(v.x - 0.4, v.y - 0.6, v.width + 0.8, v.height + 1.2, z),
        svg.firstChild);
      return;
    }
  }

  if (sel.marker) {
    const m = (state.markers || []).find(
      (x) => x.measure === sel.marker.measure && !x.repeat);
    if (m) {
      svg.insertBefore(
        selectionRect(m.x - 0.4, m.y - 0.4, m.width + 0.8, m.height + 0.8, z),
        svg.firstChild);
      return;
    }
  }

  if (sel.textMark) {
    const t = (state.textMarks || []).find(
      (x) => x.part === sel.part && x.measure === sel.measure &&
             x.ref === sel.ref && x.index === sel.textMark.index);
    if (t) {
      svg.insertBefore(
        selectionRect(t.x - 0.4, t.y - 0.4, t.width + 0.8, t.height + 0.8, z),
        svg.firstChild);
      return;
    }
  }

  if (sel.chordSymbol) {
    const c = (state.chordMarks || []).find(
      (x) => x.part === sel.part && x.measure === sel.measure && x.ref === sel.ref);
    if (c) {
      svg.insertBefore(
        selectionRect(c.x - 0.4, c.y - 0.4, c.width + 0.8, c.height + 0.8, z),
        svg.firstChild);
      return;
    }
  }

  // One notehead of a chord, picked up by clicking it. The box goes round
  // that head alone: the next accidental is going to change one note of the
  // chord, and a box round the whole chord would say otherwise.
  //
  // Only ever from a click. A dragged selection picks up whole chords, which
  // is what makes it the way to sharpen all of them at once.
  if (!state.multi.length && sel.ref !== null && sel.ref !== undefined &&
      sel.head !== null && sel.head !== undefined) {
    const hit = state.hits.find(
      (h) => h.part === sel.part && h.measure === sel.measure);
    const el = hit && (hit.elements || []).find((e) => e.ref === sel.ref);
    if (el && el.kind === "chord" && (el.steps || []).length > 1) {
      const g = headGlyphAt(svg, sel.ref, hit.staffTop + 4 - sel.head / 2, z);
      if (g) {
        g.classList.add("selected");
        const x = Number(g.getAttribute("x")) / z;
        const y = Number(g.getAttribute("y")) / z;
        svg.insertBefore(
          selectionRect(x - 0.4, y - 0.9, el.width + 0.8, 1.8, z),
          svg.firstChild);
        // Over it, as it is over any other selection: the chord is picked
        // up and the next note still goes after it.
        drawInsertCursor(svg, hit, sel, z);
        return;
      }
    }
  }

  // What the rectangle has to enclose.
  let picked = [];
  if (state.multi.length) {
    picked = state.multi;
  } else if (sel.ref) {
    picked = [{ part: sel.part, measure: sel.measure, ref: sel.ref }];
  }

  for (const m of picked) {
    // All of them: a chord is drawn as several noteheads that share one ref,
    // and a note may carry a hand-drawn symbol with the same ref again.
    // Lighting up only the first is what made a selected chord look like a
    // selected note.
    svg.querySelectorAll(`[data-ref="${m.ref}"]`).forEach((el) =>
      el.classList.add("selected"));
  }

  if (picked.length) {
    // One rectangle per staff, since a selection may run across measures but
    // a box spanning two staves would enclose music it did not select.
    const byStaff = new Map();
    for (const m of picked) {
      const hit = state.hits.find(
        (h) => h.part === m.part && h.measure === m.measure
      );
      if (!hit) continue;
      const el = (hit.elements || []).find((e) => e.ref === m.ref);
      if (!el) continue;
      const key = hit.staffTop;
      const b = byStaff.get(key) || {
        x0: Infinity, x1: -Infinity,
        top: hit.staffTop - 1.6, bottom: hit.staffTop + staffHeightOf(hit) + 1.6,
      };
      b.x0 = Math.min(b.x0, el.x - 0.5);
      b.x1 = Math.max(b.x1, el.x + el.width + 0.5);
      // The box has to reach whatever is selected, not just the staff: a
      // note on a ledger line, the top of a chord, or a symbol drawn well
      // above the music all belong inside it.
      const top = Math.min(el.y, el.y2 ?? el.y, el.top ?? Infinity);
      const bottom = Math.max(el.y, el.y2 ?? el.y, el.bottom ?? -Infinity);
      b.top = Math.min(b.top, top - 1.4);
      b.bottom = Math.max(b.bottom, bottom + 1.4);
      byStaff.set(key, b);
    }
    for (const b of byStaff.values()) {
      svg.insertBefore(
        selectionRect(b.x0, b.top, b.x1 - b.x0, b.bottom - b.top, z), svg.firstChild);
    }
    // The cursor is drawn over the selection as well, not instead of it: a
    // note has just been written and the next one goes after it, and typing
    // a melody means watching the place the next note will land while the
    // one before it is still picked up.
    const on = state.hits.find(
      (h) => h.part === sel.part && h.measure === sel.measure
    );
    if (on) drawInsertCursor(svg, on, sel, z);
    return;
  }

  // Nothing picked, but a measure is current: outline the measure, and show
  // where in it the next note would go and at what pitch.
  const hit = state.hits.find(
    (h) => h.part === sel.part && h.measure === sel.measure
  );
  if (!hit) return;
  svg.insertBefore(
    selectionRect(hit.x0, hit.staffTop - 1.6, hit.x1 - hit.x0, 7.2, z),
    svg.firstChild
  );
  drawInsertCursor(svg, hit, sel, z);
}

// CURSOR_W and CURSOR_H are the block, in staff spaces.
//
// They are the C program's, converted: key_cursor.c drew a rectangle ten
// pixels by six on a staff whose spaces were eight, in a grey of 20000 out of
// 65535. A block rather than a ghost notehead — it does not pretend to be
// music, which is what stops you reading it as a note you have already
// written.
const CURSOR_W = 10 / 8;
const CURSOR_H = 6 / 8;

// drawInsertCursor shows the place the next note will be written and the
// pitch it will be written at.
//
// Both halves matter. A mark that says where in the bar but not which line
// means the first thing you do after pressing a key is look at what came out;
// sitting the block on the line says it before you commit to it, which is
// what makes typing a melody something you can do without stopping.
function drawInsertCursor(svg, hit, sel, z) {
  const els = hit.elements || [];
  let x;
  const next = els.find(
    (e) => e.index === sel.at && (e.voice || 0) === (sel.voice || 0));
  // At the end of its own line, past the last thing in that line; a bar of
  // two lines lists both, and the last listed may be the other line's.
  const mine = els.filter((e) => (e.voice || 0) === (sel.voice || 0));
  const line = mine.length ? mine : els;
  if (next) {
    x = next.x - 0.9;
  } else if (line.length) {
    const last = line.reduce((a, b) => (b.x + b.width > a.x + a.width ? b : a));
    x = last.x + last.width + 1.1;
  } else {
    x = hit.x0 + 1;
  }
  const step = sel.step ?? 0;
  const y = hit.staffTop + STAFF_HEIGHT - step / 2;

  // The ledger lines first, so the block sits on top of them the way a
  // notehead does. Without them a cursor below the staff floats in space and
  // says nothing about which note it is.
  for (let s = 10; s <= step; s += 2) ledger(svg, x, hit.staffTop, s, z);
  for (let s = -2; s >= step; s -= 2) ledger(svg, x, hit.staffTop, s, z);

  const block = document.createElementNS("http://www.w3.org/2000/svg", "rect");
  block.setAttribute("class", "write-cursor write-block");
  block.setAttribute("x", String((x - CURSOR_W / 2) * z));
  block.setAttribute("y", String((y - CURSOR_H / 2) * z));
  block.setAttribute("width", String(Math.max(2, CURSOR_W * z)));
  block.setAttribute("height", String(Math.max(2, CURSOR_H * z)));
  svg.appendChild(block);
}

function ledger(svg, x, staffTop, step, z) {
  const line = document.createElementNS("http://www.w3.org/2000/svg", "rect");
  line.setAttribute("class", "write-cursor write-ledger");
  // Shorter than the staff's own ledger lines, so that a cursor standing
  // next to a note below the staff does not run its line into the note's.
  line.setAttribute("x", String((x - 0.85) * z));
  line.setAttribute("y", String((staffTop + STAFF_HEIGHT - step / 2 - 0.065) * z));
  line.setAttribute("width", String(1.7 * z));
  line.setAttribute("height", String(Math.max(1, 0.13 * z)));
  svg.appendChild(line);
}

// headGlyphAt finds one notehead of a chord: the glyph of that element
// nearest the height given.
//
// Every notehead of a chord carries the chord's ref, which is what makes
// clicking any of them find the chord. Telling them apart afterwards is a
// matter of where they are drawn, and the only thing that knows a notehead's
// height is the step it was clicked at.
function headGlyphAt(svg, ref, y, z) {
  let best = null;
  let away = Infinity;
  for (const g of svg.querySelectorAll(`[data-ref="${ref}"]`)) {
    const d = Math.abs(Number(g.getAttribute("y")) - y * z);
    if (d < away) { best = g; away = d; }
  }
  // Within half a space, or the chord has been redrawn since it was picked
  // up and the head that was clicked is no longer where it was.
  return away <= z * 0.5 ? best : null;
}

// selectionArc is the highlight drawn along a picked-up tie or slur.
//
// Not a rectangle. A slur arcs over everything it covers, so the smallest
// box holding the curve holds all of that music too — a phrase across two
// bars came back as a pale band over both of them, and what the eye read
// was "these two bars are selected". Reported as "it does not seem obvious
// the slur was selected, the selection looks too large on two measures".
//
// So the curve is traced instead, thick and in the selection colour, and
// drawn behind the black arc it belongs to: the one shape on the page that
// is the mark, lit up as itself.
function selectionArc(a, z) {
  const p = document.createElementNS("http://www.w3.org/2000/svg", "path");
  p.setAttribute("class", "selection-arc");
  const c = arcControls(a);
  p.setAttribute("d", `M ${a.x1 * z} ${a.y1 * z} C ${c[0] * z} ${c[1] * z} ` +
    `${c[2] * z} ${c[3] * z} ${a.x2 * z} ${a.y2 * z}`);
  // Wide enough to show on both sides of the black curve it sits behind,
  // which is what makes it read as the curve lit up rather than as a curve
  // drawn slightly badly. In staff spaces, so it holds at any zoom.
  p.setAttribute("stroke-width", String(0.75 * z));
  return p;
}

function selectionRect(x, y, w, h, z) {
  const r = document.createElementNS("http://www.w3.org/2000/svg", "rect");
  r.setAttribute("class", "selection");
  r.setAttribute("x", String(x * z));
  r.setAttribute("y", String(y * z));
  r.setAttribute("width", String(Math.max(w * z, 2)));
  r.setAttribute("height", String(h * z));
  // Corners in proportion to the staff, so the shape holds at any zoom.
  r.setAttribute("rx", String(0.45 * z));
  return r;
}

// mark applies something to the element the cursor sits after — the note just
// placed or just clicked.
// orderedSelection sorts what is selected into the order it is read in.
function orderedSelection() {
  return state.multi.slice().sort(
    (a, b) => a.part - b.part || a.measure - b.measure || a.index - b.index);
}

// The commands that draw a line over a passage: from the first note picked
// up to the last.
const SPANNERS = new Set(["octave", "hairpin", "slur", "trill", "pedal"]);

// barSpans is a bar selection as the notes a line over it goes from and to,
// one list for each staff: the first line of music in those bars, bar after
// bar. A line over a piano's bars is a line on each staff, not one from the
// top of the right hand to the end of the left.
function barSpans(sel) {
  const byPart = new Map();
  for (const b of selectedBars(sel)) {
    const hit = state.hits.find((h) => h.part === b.part && h.measure === b.measure);
    if (!byPart.has(b.part)) byPart.set(b.part, []);
    for (const el of hit?.elements || []) {
      byPart.get(b.part).push({ measure: b.measure, index: el.index, voice: el.voice || 0 });
    }
  }
  const out = [];
  for (const [part, els] of byPart) {
    if (!els.length) continue;
    const voice = Math.min(...els.map((e) => e.voice));
    const line = els.filter((e) => e.voice === voice)
      .sort((a, b) => a.measure - b.measure || a.index - b.index);
    out.push({ part, measure: line[0].measure,
               sel: line.map((e) => selOf(part, e.measure, e.index, e.voice)).join(",") });
  }
  return out;
}

// markBars draws a line over the bars picked up, a staff at a time.
//
// mark sent the cursor's place and nothing else for a bar selection, which
// with no note at it was nowhere: 8va over four bars picked up by their
// bands did nothing at all, and the crescendo and the slur the same.
async function markBars(endpoint, params, said) {
  const spans = barSpans(state.selection);
  if (!spans.length) {
    status("There are no notes in those bars");
    return null;
  }
  let d = null;
  for (const s of spans) {
    const p = new URLSearchParams({
      part: String(s.part), measure: String(s.measure), at: "0", ...params, sel: s.sel,
    });
    const res = await fetch(`/api/${endpoint}?` + p.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not apply: " + (await res.text()).trim());
      await refreshScore();
      return null;
    }
    d = await res.json().catch(() => ({}));
  }
  await refreshScore();
  status(said);
  return d;
}

async function mark(endpoint, params, said) {
  const sel = state.selection;
  if (!sel) {
    status("Click a note first");
    return;
  }
  if (sel.bar && SPANNERS.has(endpoint)) return markBars(endpoint, params, said);
  const p = new URLSearchParams({
    part: String(sel.part), measure: String(sel.measure), at: String(sel.at),
    ...params,
  });
  if (state.multi.length) {
    // In order. A hairpin opens on the first and closes on the last, so a
    // selection handed over shuffled would draw a crescendo backwards.
    p.set("sel", orderedSelection().map((m) => selOf(m.part, m.measure, m.index, m.voice)).join(","));
  } else if (sel.grace !== null && sel.grace !== undefined) {
    // The fourth number names the small note: the element it leans on
    // cannot name it, because it is not an element of the voice at all.
    p.set("sel", selOf(sel.part, sel.measure, sel.at - 1, sel.voice, sel.grace));
  } else if (sel.ref !== null && sel.ref !== undefined) {
    // One note picked up: the mark goes on that note, wherever the caret
    // has moved on to. The caret and the selection part company as soon as
    // a bar fills — the caret carries on into the next bar while what was
    // written stays selected behind it.
    const target = refTarget(sel.ref);
    if (target) p.set("sel", target);
  } else {
    // A bare caret: the mark goes on the note just before it, in the line
    // the caret is in. Without the voice the server reads the first line,
    // so an accent typed after a note of voice 2 went on voice 1's note.
    withVoice(p, sel.voice);
  }
  const res = await fetch(`/api/${endpoint}?` + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not apply: " + (await res.text()).trim());
    return null;
  }
  const d = await res.json().catch(() => ({}));
  await refreshScore();
  status(said);
  return d;
}

// carryCaretOn moves the caret into the next bar when this one is full.
function carryCaretOn(sel) {
  const hit = state.hits.find(
    (h) => h.part === sel.part && h.measure === sel.measure);
  if (!hit) return;
  // The line being written on, not the bar around it. On a staff two voices
  // share, one can be full while the other has three beats left in it, and
  // it is the one the pen is on that decides where the next note goes.
  const voice = sel.voice || 0;
  const full = hit.fullVoices
    ? hit.fullVoices.includes(voice)
    : hit.full && voice === 0;
  if (!full) return;
  // Not at the end of that line. Counted in its own elements: a bar holding
  // two voices holds both their notes, and measuring the caret of one
  // against the whole bar said it was somewhere in the middle.
  const mine = (hit.elements || []).filter((el) => (el.voice || 0) === voice);
  if (sel.at < mine.length) return;
  const next = state.hits.find(
    (h) => h.part === sel.part && h.measure === sel.measure + 1);
  if (!next) return; // nothing after it yet; the server will make one
  sel.measure += 1;
  sel.at = 0;
  sel.replace = false;
  sel.placed = false;
}

// refTarget says where a note is, as the server names places.
function refTarget(ref) {
  for (const h of state.hits) {
    const el = (h.elements || []).find((e) => e.ref === ref);
    if (el) return selOf(h.part, h.measure, el.index, el.voice);
  }
  return null;
}

// hasSelection says whether a note is picked up, rather than merely a place
// in a measure being remembered.
function hasSelection() {
  if (state.multi.length) return true;
  const sel = state.selection;
  return !!(sel && sel.ref !== null && sel.ref !== undefined);
}

// pickedNotes says whether what is picked up is music, rather than a marking
// written over music.
//
// Every marking names the note it was written on, so that Backspace can find
// it — a dynamic, a hairpin, a tempo, a tie, a slur, the beams of a tremolo.
// That makes hasSelection true for all of them, which is right for "is there
// something to act on" and wrong for the arrows: moving a slur up a step
// means moving the note under it, which is not what clicking the slur asked
// for.
function pickedNotes() {
  if (state.multi.length) return true;
  const sel = state.selection;
  if (!sel || sel.ref === null || sel.ref === undefined) return false;
  if (sel.bar) return false;
  return !(sel.arc || sel.staffLine || sel.arpeggio || sel.pedal || sel.octaveLine || sel.hairpin || sel.tremolo || sel.tuplet || sel.dynamic ||
    sel.chordSymbol || sel.textMark || sel.marker || sel.articulation ||
    sel.sign || sel.ending ||
    (sel.tempo !== undefined && sel.tempo !== null));
}

// heldForMoving says whether an arrow key should move the notes that are
// picked up, rather than move the caret.
//
// A note just written is selected — it has to be, or a dynamic, a stem
// change or a tie typed straight after it would have nothing to land on —
// but being selected is not the same as being picked up to move. Writing a
// note and then pressing Up means "the next one is a step higher", and
// while that counted as a picked-up note the arrow moved the note that had
// just been written instead: the way to write a scale from the keyboard
// was to write a note, click somewhere else, click back and write the
// next. Clicking a note still picks it up, and Alt with an arrow still
// moves whatever is selected, written this moment or not.
function heldForMoving() {
  if (state.multi.length) return true;
  if (state.selection && state.selection.wrote) return false;
  return pickedNotes();
}

// heldForChanging says the selection is music somebody picked up and meant
// to change, rather than the note they have just this moment written.
//
// The difference is the whole of what makes typing bearable. A note value
// clicked with four sixteenths picked up means "those four are wrong" and
// has to retime them. The same click a moment after writing a note means
// "the next one is shorter" — somebody looking at a bar with a beat left
// in it, choosing what to fill it with — and retiming what they just
// wrote is the opposite of what they asked for, undone by hand every time.
//
// Written notes stay selected on purpose, so a dynamic or a stem change
// still lands on them. This is the same line heldForMoving draws, for the
// same reason, and in the same words: selected is not picked up.
function heldForChanging() {
  if (state.multi.length) return true;
  if (state.selection && state.selection.wrote) return false;
  return hasSelection();
}

// pickedHead names the notehead of a chord that was clicked, for the
// commands that act on one note rather than on the whole element.
//
// Nothing when a range is picked up: a dragged selection is whole chords,
// and a staff step shared by two of them is a different note in each.
function pickedHead() {
  const sel = state.selection;
  if (state.multi.length || !sel) return {};
  if (sel.head === null || sel.head === undefined) return {};
  return { head: String(sel.head) };
}

// onThatNotehead says so, when the accidental went on one note of a chord
// rather than on all of them.
function onThatNotehead() {
  const sel = state.selection;
  if (state.multi.length || !sel || sel.head === null || sel.head === undefined) {
    return "";
  }
  const hit = state.hits.find(
    (h) => h.part === sel.part && h.measure === sel.measure);
  const el = hit && (hit.elements || []).find((e) => e.ref === sel.ref);
  return el && el.kind === "chord" && (el.steps || []).length > 1
    ? " on that notehead" : "";
}

// typeAccidental is what a sign key does, which is what the palette's button
// of the same name does.
//
// With music picked up it belongs to that music and is written now. With
// nothing picked up it is a decision about the next note, and the button
// lights to say the pen is holding it. A marking picked up is neither: a
// sharp on a slur means a sharp on the note under it, which is not what
// pointing at the slur asked for.
function typeAccidental(name, said) {
  if (pickedNotes()) {
    void setAccidental(name, said);
    return;
  }
  if (state.selection && isDrumStaff(state.selection.part)) {
    status("A drum staff has no accidentals");
    return;
  }
  state.tool.accidental = name;
  markTools();
  status(said + " — on the next note written");
}

// bracketAccidental puts the sign already on a note into brackets, or takes
// the brackets off again.
//
// A reminder rather than an instruction: the note sounds the same either
// way, so this says nothing about which sign is there, and a note without
// one has nothing to bracket.
const bracketAccidental = () =>
  mark("accidental", { parens: "toggle", ...pickedHead() }, "Brackets");

// cycleAccidental moves what is picked up one step sharper or flatter.
const cycleAccidental = (dir) =>
  mark("accidental", { cycle: dir > 0 ? "up" : "down", ...pickedHead() },
       (dir > 0 ? "Sharpened" : "Flattened") + onThatNotehead());

// setAccidental writes a sign on what is picked up, and says what came of
// it.
//
// A sign asked for where the music already says it is printed anyway — a
// sharp on an F in a key that sharpens every F, which a beginner reading
// the part has not learnt yet — and the status bar says that is why, so
// that a sign nothing required does not look like a mistake. Asking again
// takes it off.
const setAccidental = async (acc, said) => {
  const d = await mark("accidental", { accidental: acc, ...pickedHead() },
    (acc === "none" ? "Accidental removed" : "Written as " + said.toLowerCase()) +
    onThatNotehead());
  if (!d) return d;
  if (d.forced) {
    status(said + " — the music already said it, so it is printed because " +
           "you asked for it. Ask again to take it off.");
  } else if (d.unforced) {
    status(said + " taken off — the music said it anyway, so the note is " +
           "unchanged.");
  }
  return d;
};

// beamOrBreak is what the b key does, which depends on how much is picked up.
//
// Two notes or more are a group, and a group is a thing to join: that is
// what beaming is, and it is what the key has always done. One note is not a
// group, and asking to beam it was an error — so there the key means the
// other half of the same job, which is where a group ends.
//
// Breaking at the fifth of eight is a break between the fourth and the
// fifth, not something done to the fifth: it belongs to the group that
// opens, and is left joined to the three after it. Taking it off the beam
// instead meant selecting those four and beaming them again to get what the
// break was asked for in the first place.
async function beamOrBreak() {
  if (state.multi.length > 1) {
    await mark("beam", { beam: "join" }, "Beamed together");
    return;
  }
  await mark("beam", { beam: "start" }, "Beam broken before this note");
}

// A hairpin and an octave line both cover a stretch of music, so they act on
// the range that is selected rather than on one note.
const setHairpin = (kind, said) =>
  mark("hairpin", { hairpin: kind }, said);

const setOctave = (amount, said) =>
  mark("octave", { octave: amount }, said);

// setEnding puts a volta bracket over the selected measures, on every staff.
// setRepeatBarline writes the repeat signs round the bars that are picked
// up: open in front of the first, close after the last, or both.
//
// The other door to the same barline is clicking it, which offers every
// kind of line there is. This one is for somebody who has picked up the
// passage and wants it repeated, which is how the question is usually put.
// A line that already closes a repeat and is asked to open one as well
// becomes the one sign that does both, rather than losing the first.
async function setRepeatBarline(which) {
  const sel = state.selection;
  if (!sel) {
    status("Click a bar first");
    return;
  }
  let first = sel.measure, last = sel.measure;
  for (const m of state.multi) {
    first = Math.min(first, m.measure);
    last = Math.max(last, m.measure);
  }
  const lines = [];
  if (which !== "close") {
    // The line in front of the first bar is the one closing the bar before
    // it. In front of bar one there is no bar before it, so the sign is bar
    // one's own, drawn after the clef and the meter. A repeat goes back to
    // the beginning without one, but a reader is told where it goes back
    // to, and asking for it here was answered with a status line and
    // nothing on the page.
    lines.push(first > 0
      ? { measure: first - 1, style: "repeat-start" }
      : { measure: 0, style: "repeat-start", before: true });
  }
  if (which !== "open") lines.push({ measure: last, style: "repeat-end" });
  for (const line of lines) {
    const p = new URLSearchParams({
      part: String(sel.part), measure: String(line.measure), style: line.style, join: "1",
    });
    if (line.before) p.set("before", "1");
    const res = await fetch("/api/barline?" + p.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not write it: " + (await res.text()).trim());
      return;
    }
  }
  await refreshScore();
  markSelection();
  const span = first === last ? `bar ${barNumberOf(first)}`
                              : `bars ${barNumberOf(first)}–${barNumberOf(last)}`;
  status(which === "open" ? `Repeat opens at ${span}`
       : which === "close" ? `Repeat closes after ${span}`
       : `Repeat round ${span}`);
}

async function setEnding(numbers) {
  const sel = state.selection;
  if (!sel) {
    status("Click a bar first");
    return;
  }
  const { first, last } = endingSpan(sel);
  const p = new URLSearchParams({ measure: String(first), to: String(last) });
  if (numbers === "") p.set("ending", "none");
  else p.set("numbers", numbers);

  const res = await fetch("/api/ending?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not set it: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status(numbers === "" ? "Ending removed"
                        : `Ending ${numbers.split(",").map((n) => n + ".").join(" ")} over ` +
                          (first === last ? `bar ${first + 1}`
                                          : `bars ${first + 1}–${last + 1}`));
}

// endingSpan is the bars an ending goes over: the bracket picked up, the
// bars picked up, or the bars a run of notes lies in.
//
// Bars picked up by their bands were not read at all, only the first of
// them, so a bracket over three bars had to be asked for by picking up the
// notes in them.
function endingSpan(sel) {
  if (sel.ending) return { first: sel.ending.measure, last: sel.ending.to };
  let first = sel.measure, last = sel.measure;
  const bars = sel.bar ? selectedBars(sel) : state.multi;
  for (const m of bars) {
    first = Math.min(first, m.measure);
    last = Math.max(last, m.measure);
  }
  return { first, last };
}

// endingNumbers reads the times an ending is played, as somebody types
// them — "1, 3, 5", "1. 3. 5.", "2 4" — into the list the server takes,
// in order and each once. Nothing that is not a time through comes back
// as an empty list.
function endingNumbers(typed) {
  const out = [];
  for (const f of String(typed).split(/[\s,.;]+/)) {
    if (!f) continue;
    if (!/^\d+$/.test(f)) return [];
    const n = Number(f);
    if (n < 1 || n > 99) return [];
    if (!out.includes(n)) out.push(n);
  }
  return out.sort((a, b) => a - b);
}

// endingDialog asks which times through an ending is played, for the ones
// the menu does not offer: 1. 3. 5. over the bars that are played the odd
// times round and 2. 4. over the others. With a bracket picked up it opens
// on that bracket's numbers, so changing them is changing them.
async function endingDialog() {
  const sel = state.selection;
  if (!sel) {
    status("Click a bar first");
    return;
  }
  const dlg = $("#ending-times");
  const box = $("#ending-times-numbers");
  const then = $("#ending-times-then");
  box.value = sel.ending ? endingNumbers(sel.ending.text).join(", ") : "";
  // The direction already at the end of the bracket, if there is one.
  const { last } = endingSpan(sel);
  const was = endingJumpAt(last);
  then.value = was;
  // "2 D.C." typed in the box says both: the time, and where to go.
  box.oninput = () => {
    const said = endingJumpIn(box.value);
    if (said) then.value = said;
  };
  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
    box.focus();
    box.select();
  });
  if (answer !== "ok") {
    status("Ready");
    return;
  }
  const typed = endingJumpIn(box.value);
  const numbers = endingNumbers(withoutJump(box.value));
  if (!numbers.length) {
    status("Times through are numbers: 1, 3, 5");
    return;
  }
  await setEnding(numbers.join(","));
  const want = typed || then.value;
  if (want !== was) {
    // Written on the bracket's last bar, where the player leaves it.
    const p = new URLSearchParams({ measure: String(last), jump: want || "none" });
    const res = await fetch("/api/jump?" + p.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not write the direction: " + (await res.text()).trim());
      return;
    }
    await refreshScore();
    if (want) status(`Ending ${numbers.map((n) => n + ".").join(" ")} then ` +
      then.querySelector(`option[value="${want}"]`).textContent);
  }
}

// The directions, as they are written and as /api/jump names them. Longest
// first, so "D.C. al Fine" is not read as "D.C." and words after it.
const ENDING_JUMPS = [
  ["D.C. al Fine", "dc-fine"], ["D.C. al Coda", "dc-coda"],
  ["D.S. al Fine", "ds-fine"], ["D.S. al Coda", "ds-coda"],
  ["D.C.", "dc"], ["D.S.", "ds"],
];

// endingJumpIn is the direction somebody typed beside the times — "2 D.C."
// — or nothing.
function endingJumpIn(typed) {
  const t = String(typed).toLowerCase().replace(/\s+/g, " ");
  for (const [words, name] of ENDING_JUMPS) {
    if (t.includes(words.toLowerCase())) return name;
  }
  // Without its full stops, as it is often typed.
  for (const [words, name] of ENDING_JUMPS) {
    const bare = words.toLowerCase().replace(/\./g, "");
    if (new RegExp("(^|[^a-z])" + bare.replace(/ /g, "\\s+") + "($|[^a-z])").test(t.replace(/\./g, ""))) {
      return name;
    }
  }
  return "";
}

// withoutJump is what was typed with the direction taken out, the times
// alone.
function withoutJump(typed) {
  return String(typed).replace(/d\.?\s*[cs]\.?(\s+al\s+(fine|coda))?/gi, " ");
}

// endingJumpAt is the direction written at the end of a bar, as /api/jump
// names it, from what the page drew there.
function endingJumpAt(measure) {
  const s = (state.signs || []).find((x) => x.kind === "jump" && x.measure === measure);
  if (!s) return "";
  for (const [words, name] of ENDING_JUMPS) {
    if ((s.text || "").startsWith(words)) return name;
  }
  return "";
}

// The marks gscore could read and not write: a trill, the pedal, the stroke
// up a chord, the slide from one note to the next.
//
// All four go through the same machinery as a hairpin: what is picked up is
// what they are hung on, and a mark that reaches over a passage opens on the
// first note and closes on the last.
async function setTrill(what) {
  await mark("trill", { trill: what },
             what === "none" ? "Trill removed" : "Trill");
}

async function setPedal(what, style) {
  const said = { none: "Pedal removed", change: "Pedal change" }[what] ||
    (style === "text" ? "Ped." : "Pedal");
  await mark("pedal", { pedal: what, style }, said);
}

async function setArpeggio(what) {
  await mark("arpeggio", { arpeggio: what },
             what === "none" ? "Roll removed" : "Rolled");
}

// pairNotation puts a staff of pitches over every staff written as tab.
//
// A Guitar Pro file is tablature and nothing else, because that is what the
// file says. The pitches are known all the same — they are what it plays —
// so the staff above is the same music written the other way and not a
// transcription of it: one set of notes, shown twice, which is what keeps
// the two from drifting apart.
async function pairNotation() {
  const res = await fetch("/api/pairnotation", { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not add it: " + (await res.text()).trim());
    return;
  }
  const d = await res.json().catch(() => ({}));
  await refreshScore();
  status(d.added === 1
    ? "Notation added above the tab"
    : `Notation added above ${d.added} tab staves`);
}

// pairTabDialog puts a tablature under the staff the cursor is on.
//
// The other way up from pairNotation, and what was missing: a guitar part
// written on a staff had only "Write as tablature…" to go to, which turns
// the staff into a tab and takes the notation away. This keeps the staff
// and adds the tab beneath it, joined as one instrument, with the music
// held once — so a note written on the staff is a fret on the tab the
// moment it is written, and a fret typed on the tab is a note on the staff.
async function pairTabDialog() {
  const part = state.selection?.part ?? 0;
  const staff = state.info?.parts?.[part];
  if (!staff) return;
  // Said before the tuning is asked for, where the answer would be no
  // whatever the tuning: the question would be a question about nothing.
  const has = (state.info?.parts || []).some((p) => p.mirrorOf === part);
  if (staff.tab || staff.mirrorOf !== undefined && staff.mirrorOf !== null || has) {
    status(has ? "That staff has its tablature already"
      : "That staff is a tablature already — put the cursor on a staff of pitches");
    return;
  }
  const tunings = await (await fetch("/api/tunings")).json();
  // The instrument's own where its name says which it is: a bass is not
  // offered a guitar's six strings first.
  const called = ((staff.instrument || "") + " " + (staff.name || "")).toLowerCase();
  const own = tunings.find((t) => called.includes(t.name.toLowerCase())) ||
    tunings.find((t) => called.includes(t.name.toLowerCase().split(" ")[0]));
  const v = await ask({
    title: `Tablature below ${staffTitle(state.info, part)}`,
    label: "Tuned as",
    value: own ? own.name : "guitar",
    // On one line, as the French is looked up by the whole of it.
    note: "The staff keeps its notes and the tablature shows the same music: write on either and it is written on both.",
    search: true,
    options: tunings.map((t) => ({
      value: t.name, label: `${t.name} — ${t.strings.join(" ")}`,
    })),
  });
  if (v === null) return;
  const res = await fetch(`/api/pairtab?part=${part}&tuning=${encodeURIComponent(v)}`,
                          { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not add it: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status("Tablature added below — a note written on either staff is written on both");
}

// setGrace turns the notes picked up into the small ones leaning on the note
// written after them.
//
// What is picked up is the ornament and not what it ornaments, which is the
// way round that needs no second way of saying a pitch: the notes were
// entered as notes, with the clefs, octaves and accidentals the note entry
// already handles, and are then told to lean. A command carrying a pitch of
// its own would have its own mistakes about transposing staves.
//
// They leave the bar, because a grace note takes no time out of it — that is
// what it is — so the bar is that much shorter and what is left shows as
// room to write in.
async function setGrace(what) {
  if (what === "none") {
    await mark("grace", { grace: "none" }, "Grace notes removed");
    return;
  }
  const slashed = what === "slashed" ? "1" : "0";
  await mark("grace", { slashed, make: "1" },
             slashed === "1" ? "Grace note" : "Appoggiatura");
}

// slurGrace slurs a group of grace notes into the note they lean on, or
// takes that slur away; the grace note or its note may be picked up.
const slurGrace = (what) =>
  mark("grace", { slur: what },
       what === "none" ? "Slur from the grace note removed"
                       : "Grace note slurred to its note");

// slashGrace puts the stroke through a group that is already there, or
// takes it off: a crush, or an appoggiatura.
const slashGrace = (on) =>
  mark("grace", { slashed: on ? "1" : "0" },
       on ? "Grace notes slashed" : "Grace notes without a slash");

// addGraceNote hangs one more small note on the note that is picked up.
//
// The other verb, and both are wanted. Turning written notes into ornaments
// needs room in the bar to write them in first, and a bar that is already
// full has none — which is the usual state of a bar somebody is ornamenting.
// This adds nothing to the voice, so it works anywhere.
//
// It lands a step above the note it leans on, which is the commonest
// ornament there is, and then Alt with the arrows moves it: a grace note can
// be picked up now, which is what makes that an answer rather than an
// excuse. Two or more are beamed by the engraver, so a group built one note
// at a time comes out as a group.
//
// It is written at the length the pen is set to when that is a grace
// note's — an eighth or shorter, beamed with as many beams as it has
// flags — and as an eighth otherwise. See addGrace.
async function addGraceNote() {
  const d = await mark("grace", { add: "1", value: state.tool.duration || "" },
                       "Grace note added");
  if (!d) return;
  // Picked up, so that the arrows move the note just written rather than
  // whatever was in hand before it.
  const sel = state.selection;
  if (sel && d.ord !== undefined) {
    state.selection = { ...sel, grace: d.ord };
    markSelection();
  }
}

async function setGlissando(what) {
  if (what !== "none" && state.multi.length < 2) {
    status("A glissando runs between two notes — click one, " +
           "then shift-click the next");
    return;
  }
  await mark("glissando", { glissando: what },
             what === "none" ? "Glissando removed" : "Glissando");
}

// setStaffLine joins two things on different staves with a line, or takes
// the line away: a line of music shown going on in the other hand. The two
// are picked up the way any two things on two staves are — click the one,
// then shift-drag a box round the other.
async function setStaffLine(remove) {
  const two = state.multi;
  if (two.length !== 2 || two[0].part === two[1].part) {
    status("Pick up the two ends, one on each staff: click one, " +
           "then shift-drag a box round the other");
    return;
  }
  const p = new URLSearchParams({
    sel: two.map((m) => selOf(m.part, m.measure, m.index, m.voice)).join(","),
  });
  if (remove) p.set("remove", "1");
  const res = await fetch("/api/staffline?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not draw it: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status(remove ? "Line to the other staff taken away"
                : "Line to the other staff drawn");
}

// setJump writes a sign or a direction at the bar the cursor is in.
//
// These act on a bar and not on a note: a D.S. belongs at the end of a bar,
// and a segno at the head of one. The bar is the selection's, so clicking
// anywhere in it is enough.
async function setJump(what, label) {
  const sel = state.selection;
  if (!sel) {
    status("Click a bar first");
    return;
  }
  const p = new URLSearchParams({ measure: String(sel.measure), ...what });
  const res = await fetch("/api/jump?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not write it: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  const none = what.sign === "none" || what.jump === "none";
  status(none ? `Cleared at bar ${barNumberOf(sel.measure)}`
              : `${label.split(" \u2014 ")[0]} at bar ${barNumberOf(sel.measure)}`);
}

// What each sign does to its bar, which is the same at either end of it.
const SIGN_SIDE_NOTES = {
  tocoda: "Either way the whole bar is played, and the music leaves for the coda at the end of it.",
  fine: "Either way the whole bar is played, and the piece ends at the end of it.",
  coda: "Either way the coda begins with the first note of this bar.",
  segno: "Either way a D.S. comes back to the first note of this bar.",
};

// signSideDialog asks which end of its bar a sign is written at, and moves
// it there. The segno and the coda sign are read at the head of a bar; a To
// Coda is where the music is left, and is as often set at the end of the
// bar, against the barline. Either is right somewhere, so it is asked.
async function signSideDialog(s) {
  const dlg = $("#sign-side");
  const names = { segno: "Segno", coda: "Coda", tocoda: "To Coda" };
  const name = names[s.text] || s.text;
  $("#sign-side-what").textContent = `${name} at bar ${barNumberOf(s.measure)}.`;
  // The side is where the sign is written and nothing else. Which note was
  // picked chose the bar; what the sign does, it does to the whole bar.
  // The sign's name as the engraver sends it: "tocoda" under the circle and
  // "To Coda" under the words beside it, which are the one sign.
  const which = String(s.text).toLowerCase().replace(/\s+/g, "");
  $("#sign-side-note").textContent = t(SIGN_SIDE_NOTES[which] || "");
  const now = s.atEnd ? "right" : "left";
  $$('#sign-side-form input[name="sign-side"]').forEach(
    (r) => (r.checked = r.value === now),
  );
  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  if (answer !== "ok") return;
  const side = $('#sign-side-form input[name="sign-side"]:checked')?.value || "left";
  if (side === now) return;
  const res = await fetch(`/api/jump?measure=${s.measure}&side=${side}`,
                          { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not move it: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status(`${name} at the ${side === "right" ? "end" : "head"} of bar ${barNumberOf(s.measure)}`);
}

// hairpinLineDialog asks how long the broken line after a "cresc." or
// "dim." is — to where the marking stops, none at all, or so many dashes —
// and writes the answer on the hairpin picked up.
async function hairpinLineDialog(h) {
  const dlg = $("#hairpin-line");
  const word = h.kind === "diminuendo" ? "dim." : "cresc.";
  $("#hairpin-line-what").textContent =
    `${word} at bar ${barNumberOf(h.measure)}.`;
  const now = h.dashes < 0 ? "none" : h.dashes > 0 ? "count" : "end";
  $$('#hairpin-line-form input[name="hairpin-line"]').forEach(
    (r) => (r.checked = r.value === now),
  );
  if (h.dashes > 0) $("#hairpin-line-count").value = String(h.dashes);
  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  if (answer !== "ok") return;
  let dashes = $('#hairpin-line-form input[name="hairpin-line"]:checked')?.value || "end";
  if (dashes === "count") {
    dashes = String(Math.max(1, parseInt($("#hairpin-line-count").value, 10) || 1));
  }
  // The hairpin is written on the note it starts from.
  const from = refTarget(h.from);
  if (!from) {
    tellRefusal("Could not find that hairpin any more");
    return;
  }
  const res = await fetch(
    `/api/hairpin?dashes=${dashes}&sel=${encodeURIComponent(from)}`,
    { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not change it: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status(dashes === "none" ? `${word} alone, no line`
       : dashes === "end" ? `${word} with its line to the end`
       : `${word} with ${dashes} dashes`);
}

// A slur arcs over a passage and a tie joins neighbours, so both want a range
// selected: click a note, then shift-click a later one.
async function setSlur(what) {
  // A grace note picked up on its own has one slur it can have: from it
  // into the note it leans on. The server knows the grace note by its
  // position and draws that one.
  const sel = state.selection;
  const onGrace = !state.multi.length && sel &&
    sel.grace !== null && sel.grace !== undefined;
  if (onGrace) {
    await slurGrace(what === "none" ? "none" : "1");
    return;
  }
  // A box round a grace note and the note it leans on is the same request:
  // the grace note is in what the box took in, and the only note beside it
  // is its own. Read as a phrase it was one note, which is no phrase, and
  // nothing happened.
  const carriers = boxedGraceCarriers();
  if (carriers) {
    const res = await fetch("/api/grace?" + new URLSearchParams({
      slur: what === "none" ? "none" : "1", sel: carriers.join(","),
    }), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not slur it: " + (await res.text()).trim());
      return;
    }
    await refreshScore();
    status(what === "none" ? "Slur from the grace note removed"
                           : "Grace note slurred to its note");
    return;
  }
  if (what !== "none" && state.multi.length < 2) {
    status("A slur covers a passage — click a note, then shift-click a later one");
    return;
  }
  await mark("slur", { slur: what },
             what === "none" ? "Slur removed" : "Slurred");
}

// boxedGraceCarriers is the notes a box's grace notes lean on, as positions
// for the server, where the box took in grace notes and no note other than
// those; null otherwise. A box round a passage that happens to hold a grace
// note is a phrase to slur, and this leaves it to be one.
function boxedGraceCarriers() {
  const graces = (state.selection?.boxed || [])
    .filter((m) => m.kind === "grace").map((m) => m.item);
  if (!graces.length) return null;
  const refs = new Set(graces.map((g) => g.ref));
  if (!state.multi.every((m) => refs.has(m.ref))) return null;
  const out = new Set();
  for (const g of graces) {
    const hit = state.hits.find((h) => h.part === g.part && h.measure === g.measure);
    const el = hit && (hit.elements || []).find((e) => e.ref === g.ref);
    if (el) out.add(selOf(g.part, g.measure, el.index, el.voice || 0));
  }
  return out.size ? [...out] : null;
}

// setTie joins the selected notes. "head" ties only the notehead that was
// clicked, which is how one note of a chord is held while the others move.
//
// One note is enough. A tie means "hold this note into the next one", and
// the note it runs to is the one that follows — the server has found it for
// a while now, across the barline if that is where it is. This went on
// asking for both anyway and never sent the request, so the only way to tie
// was to shift-click the second note and say a thing the mark already says.
// Where there is genuinely nothing after it, the server says so.
async function setTie(what, head) {
  const params = { tie: what };
  if (head && state.selection?.head !== null && state.selection?.head !== undefined) {
    params.step = String(state.selection.head);
  }
  await mark("tie", params,
    what === "none" ? "Tie removed"
      : params.step !== undefined ? "Tied that notehead" : "Tied");
}

// A tremolo is a mark on the note, so it goes through the same door as the
// rest of them — including the selection, which is what the two-note form
// is asked for with: pick the two notes the beams go between. One note
// still works, pairing with whatever is written next to it, but having to
// know that is having to know how the file is stored rather than what the
// mark means.
const tremoloNames = ["no tremolo", "one slash", "two slashes", "three slashes",
                      "four slashes", "five slashes"];

const setTremolo = (strokes, buzz, pair = false) =>
  mark("tremolo",
       { strokes: String(strokes), buzz: buzz ? "1" : "0", pair: pair ? "1" : "0" },
       pair ? "Two-note tremolo — " + strokes + " beams"
            : buzz ? "Buzz roll" : strokes === 0 ? "Tremolo removed"
            : "Tremolo — " + tremoloNames[strokes]);

// shiftPassage moves what is picked up one place along the music.
//
// Ctrl or Cmd with the left and right arrows, where the plain ones move the
// selection and leave the notes where they are. Making a passage into a
// tuplet, or shortening it, leaves room in the bar that was not there before,
// and walking the following phrase back into that room is the next thing
// anybody wants.
//
// The notes move, so the places the selection named them by are gone by the
// time this returns; the server says where each of them ended up and the
// selection follows them there, the way changing a length does.
async function shiftPassage(dir) {
  const sel = state.selection;
  if (!sel) return;
  const run = state.multi.length
    ? orderedSelection()
    : [{ part: sel.part, measure: sel.measure, index: Math.max(0, (sel.at || 1) - 1) }];

  const p = new URLSearchParams({
    dir: String(dir),
    sel: run.map((m) => selOf(m.part, m.measure, m.index, m.voice)).join(","),
  });
  const res = await fetch("/api/shift?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal((await res.text()).trim());
    return;
  }
  const d = await res.json().catch(() => ({}));
  await refreshScore();

  if (Array.isArray(d.now) && d.now.length) {
    const was = state.multi.length;
    state.multi = d.now.map((at) => {
      const { part, measure, voice, index } = readSel(at);
      const hit = state.hits.find((h) => h.part === part && h.measure === measure);
      const el = hit && (hit.elements || []).find(
        (e) => e.index === index && (e.voice || 0) === voice);
      return { part, measure, voice, index, ref: el ? el.ref : null };
    }).filter((m) => m.ref !== null);
    const f = state.multi[0];
    const l = state.multi[state.multi.length - 1];
    if (f) {
      state.selection = {
        part: f.part, measure: f.measure, at: f.index + 1, step: 0, ref: f.ref,
      };
      // Still the same passage, so shift with an arrow still grows it from
      // the end it was growing from before.
      state.anchor = { part: f.part, measure: f.measure, index: f.index };
      state.focus = { part: l.part, measure: l.measure, index: l.index };
    }
    // One note moved on its own stays one note, not a passage of one.
    if (!was) state.multi = [];
  }
  markSelection();
  status(dir > 0 ? "Moved later" : "Moved earlier");
}

// setTuplet turns the note at the cursor into a group played in its time.
//
// It is not a mark but a change to the music, so it has its own call: the
// one note becomes n of them, the first keeping the pitch and the rest
// coming in as rests to be written over.
//
// With several notes picked up it works the other way: those notes are the
// group. Nothing is thrown away — they keep their noteheads and are read as
// n in the time of normal, and the time the group gives back becomes a rest
// after it. Which is what you want after writing a passage out plain and
// then noticing it was a triplet.
const tupletNames = {
  2: "Duplet", 3: "Triplet", 4: "Quadruplet", 5: "Quintuplet",
  6: "Sextuplet", 7: "Septuplet", 8: "Octuplet", 9: "Nonuplet",
};

async function setTuplet(n) {
  const sel = state.selection;
  if (!sel) {
    status("Click a note or a rest first");
    return;
  }
  const p = new URLSearchParams({
    part: String(sel.part), measure: String(sel.measure),
    at: String(sel.at), n: String(n),
  });
  withVoice(p, sel.voice);
  if (state.multi.length > 1) {
    // In order, because the group opens on the first and closes on the last.
    p.set("sel", orderedSelection()
      .map((m) => selOf(m.part, m.measure, m.index, m.voice)).join(","));
  }
  const res = await fetch("/api/tuplet?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not do that: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  state.multi = [];
  sel.ref = null;
  await refreshScore();
  markSelection();
  if (n <= 1) {
    status(`Tuplet removed — ${d.removed} notes back to one`);
    return;
  }
  // Say the ratio as well as the name: asked for four on a plain quarter it
  // is four in the time of two, not the four-in-three a dotted beat gets,
  // and the figure printed over the notes says so.
  const name = tupletNames[n] || n + "-tuplet";
  let said = `${name} — ${d.tuplet} in the time of ${d.normal}`;
  if (d.kept > 1) {
    // What became of the notes, since the bar now has room in it that was
    // not there before and the next thing to do is usually to move
    // something into it.
    said += `, ${d.kept} note${d.kept === 1 ? "" : "s"} kept`;
    if (d.members > d.kept) said += ` and ${d.members - d.kept} to write`;
    if (d.freed && d.freed !== "0/1") said += `; ${d.freed} freed as a rest`;
  }
  status(said);
}

// setSelectionDuration rewrites the length of the notes that are picked up,
// and keeps them picked up.
//
// Making notes longer pushes what no longer fits into the bars after them,
// so the places the selection named them by are not where they are any more.
// Left alone, a second change asked for on the same selection reached only
// the notes that happened not to have moved — which on a run of sixty-fourths
// is the first group and nothing else. The server says where each of them
// ended up and the selection follows them there.
async function setSelectionDuration(value, label) {
  const d = await mark("duration", { value, dots: String(0) },
                       "Changed to " + (label || value).toLowerCase());
  if (!d || !Array.isArray(d.now) || !d.now.length) return;

  state.multi = d.now.map((at) => {
    const { part, measure, voice, index } = readSel(at);
    const hit = state.hits.find((h) => h.part === part && h.measure === measure);
    const el = hit && (hit.elements || []).find(
      (e) => e.index === index && (e.voice || 0) === voice);
    return { part, measure, voice, index, ref: el ? el.ref : null };
  }).filter((m) => m.ref !== null);

  const first = state.multi[0];
  if (first) {
    state.selection = {
      part: first.part, measure: first.measure,
      at: first.index + 1, step: 0, ref: first.ref,
    };
  }
  // Making a note longer is the other way a bar fills. See dotSelection.
  if (state.selection) carryCaretOn(state.selection);
  markSelection();
}

// setStem points the stems of what is picked up — or, where what is picked
// up is a tie, turns the tie over.
//
// The same two keys for both, because they are the same gesture: here is a
// thing the engraver placed for you, and here is you overruling it. A tie
// has no stem of its own to point, so there is nothing for the keys to mean
// on one, and a tie drawn the wrong way round is the commonest thing on a
// page somebody wants to say "no, the other way" about. Asked for as "I
// also want to type u or d and change it myself like stems".
async function setStem(dir) {
  const arc = state.selection?.arc;
  if (arc && arc.kind === "tie" && !state.multi.length) {
    return setTieDirection(arc, dir);
  }
  return mark("stem", { stem: dir },
              dir === "auto" ? "Stem left to the engraver" : "Stem " + dir);
}

// toggleHidden takes what is picked up off the page, or puts it back.
//
// An invisible note or rest keeps its room and its time — the bar still
// adds up, and an invisible note is not played — and prints nothing,
// which is how a bar is left looking as the printed original has it where
// the arithmetic wants a rest the original never wrote. In the editor it
// is drawn grey, so it can be found again and picked up. The server says
// which way it went.
async function toggleHidden() {
  // A tempo marking picked up by clicking it: the marking goes off the
  // page, words and number, and the music is still played at it.
  const tempo = state.selection?.tempo;
  if (tempo !== undefined && tempo !== null && !state.multi.length) {
    const res = await fetch("/api/tempo?hidden=toggle&measure=" + tempo,
                            { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not hide it: " + (await res.text()).trim());
      return;
    }
    const d = await res.json();
    await refreshScore();
    status(d.hidden ? "Tempo invisible \u2014 still played at, printed nowhere"
                    : "Tempo visible again");
    return;
  }
  const d = await mark("hidden", { hidden: "toggle" }, "");
  if (!d) return;
  status(d.hidden ? "Invisible — it keeps its room and prints nothing"
                  : "Visible again");
}

// setTieDirection turns over the tie that was clicked.
//
// Named by the note it leaves, as the engraver names it, and by which
// notehead of a chord where it is one curve of several.
async function setTieDirection(arc, dir) {
  const from = refTarget(arc.from);
  if (!from) {
    tellRefusal("Could not find that tie any more");
    return null;
  }
  const p = new URLSearchParams({ sel: from, dir, step: String(arc.step) });
  const res = await fetch("/api/tie?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not turn it over: " + (await res.text()).trim());
    return null;
  }
  await refreshScore();
  status(dir === "auto" ? "Tie left to the engraver" : "Tie " + dir);
  return true;
}

const setDynamic = (d) =>
  mark("dynamic", { dynamic: d }, d === "none" ? "Dynamic removed" : d);

const setArticulation = (a) =>
  mark("articulation", { articulation: a },
       a === "" ? "Articulations cleared" : a);

// Where the player breathes. Said back in the words a player uses — a breath
// mark is the comma, and the others are named for the sign they draw.
const BREATH_MARKS = {
  "comma": "Breath mark",
  "tick": "Breath mark, tick",
  "caesura": "Caesura",
  "curved caesura": "Curved caesura",
};

const setBreath = (b) =>
  mark("breath", { breath: b },
       b === "none" ? "Breath mark removed" : (BREATH_MARKS[b] || b));

// How a fretted instrument plays the note. Named for what a guitarist
// calls it rather than for the endpoint's word, since that is what the
// status line says back.
const TAB_MARKS = {
  "hammer-on": "Hammer-on",
  "pull-off": "Pull-off",
  "slide-up": "Slide up",
  "slide-down": "Slide down",
  "bend": "Bend a whole tone",
  "bend-half": "Bend a semitone",
  "bend-release": "Bend and release",
  "pre-bend": "Pre-bend",
  "vibrato": "Vibrato",
  "wide-vibrato": "Wide vibrato",
  "palm-mute": "Palm mute",
  "let-ring": "Let ring",
  "natural-harmonic": "Natural harmonic",
  "artificial-harmonic": "Artificial harmonic",
  "pinch-harmonic": "Pinch harmonic",
  "tap": "Tap",
};

const setCrossStaff = (to) =>
  mark("crossstaff", { to },
       to === "own" ? "Back on its own staff"
                    : "Written on the staff " + to);

const setTechnique = (t) =>
  mark("technique", { technique: t },
       t === "" ? "Tab marks cleared" : (TAB_MARKS[t] || t));

// A dead note is a notehead and not a technique: the drum staves already
// write one, and on a tab it comes out as the x the books print. Going
// through the notehead endpoint rather than adding a second way to say it
// is what keeps a file from having two marks that mean the same thing.
const setDeadNote = () =>
  mark("notehead", { shape: "x" }, "Dead note");

// The shapes of Edit ▸ Notehead, by action, with what each is called. The
// ones a drum staff draws are here too, so a note on any staff can be given
// any of them: a cross for a spoken note, a diamond for a harmonic.
const NOTEHEADS = {
  "head-normal": ["normal", "Normal"],
  "head-x": ["x", "Cross"],
  "head-circle-x": ["circle-x", "Circled cross"],
  "head-plus": ["plus", "Plus"],
  "head-circled": ["circled", "Circled"],
  "head-square": ["square", "Square"],
  "head-triangle": ["triangle", "Triangle"],
  "head-triangle-down": ["triangle-down", "Triangle, point down"],
  "head-diamond": ["diamond", "Diamond"],
  "head-slashed": ["slashed", "Slashed"],
  "head-back-slashed": ["back-slashed", "Slashed the other way"],
  "head-arrow-up": ["arrow-up", "Arrow up"],
  "head-arrow-down": ["arrow-down", "Arrow down"],
  "head-slash": ["slash", "Slash"],
};

// setNotehead draws what is picked up with one of those shapes. One
// notehead of a chord picked up is that notehead and not the chord; a bar
// picked up is every note in it.
function setNotehead(which) {
  const [shape, said] = NOTEHEADS[which];
  if (state.selection?.bar) return markBarNotes("notehead", { shape }, said);
  return mark("notehead", { shape, ...pickedHead() }, said);
}

// bracketNotehead puts the notehead in brackets, or takes them off where
// every note picked up has them: a note that may be left out, or one that
// is heard without being played. Its accidental goes inside them.
async function bracketNotehead() {
  const d = state.selection?.bar
    ? await markBarNotes("notehead", { brackets: "toggle" }, "")
    : await mark("notehead", { brackets: "toggle", ...pickedHead() }, "");
  if (d) status(d.brackets ? "Notehead in brackets" : "Brackets taken off");
  return d;
}

// bracketRun puts one pair of brackets round the notes picked up — opening
// before the first, outside its accidental, and closing after the last —
// or takes the pair off where they already have it. Brackets round each
// notehead are bracketNotehead; these are round the passage.
async function bracketRun() {
  const d = state.selection?.bar
    ? await markBarNotes("notehead", { run: "toggle" }, "")
    : await mark("notehead", { run: "toggle" }, "");
  if (d) status(d.run ? "Notes in brackets" : "Brackets taken off");
  return d;
}

// markBarNotes is mark for bars picked up: every note in them, in every
// voice, in one request. mark alone sends where the caret is, which in a
// bar picked up is one note at most — the Slash notehead changed the last
// note of the bar, or said it was not a note when that was a rest.
async function markBarNotes(endpoint, params, said) {
  const sel = state.selection;
  const targets = [];
  for (const b of selectedBars(sel)) {
    const hit = state.hits.find((h) => h.part === b.part && h.measure === b.measure);
    for (const e of (hit && hit.elements) || []) {
      targets.push(selOf(b.part, b.measure, e.index, e.voice || 0));
    }
  }
  if (!targets.length) {
    status("There are no notes in that bar");
    return null;
  }
  const p = new URLSearchParams({
    part: String(sel.part), measure: String(sel.measure), at: "0",
    ...params, sel: targets.join(","),
  });
  const res = await fetch(`/api/${endpoint}?` + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not apply: " + (await res.text()).trim());
    return null;
  }
  const d = await res.json().catch(() => ({}));
  await refreshScore();
  status(said);
  return d;
}
