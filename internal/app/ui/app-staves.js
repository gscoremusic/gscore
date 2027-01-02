/*
 * app-staves.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Staves, score setup, tablature and the chord builder.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- staves ---------- */

// addStaffDialog adds a staff, asking what it is for.
//
// A score starts with one staff and a piece for three players needs three.
// Without this the only way to a trio chart was to write it somewhere else
// and import it, which is not a notation program.
async function addStaffDialog() {
  const options = await instrumentOptions();
  const inst = await ask({
    title: "Add a staff",
    label: "What plays it",
    value: "wind.flutes.flute",
    note: "The clef and the transposition follow from the instrument. " +
          "Choose a drum or a kit for a staff whose lines name instruments " +
          "rather than pitches. Type to search.",
    search: true,
    options,
  });
  if (inst === null) return;

  const chosen = soundChosen(inst);
  // How many lines the tab is ruled with is not a setting of its own: it
  // is however many strings the instrument has, so the question to ask
  // is the tuning. A bass is four strings and often five or six.
  if (chosen.written) {
    const tuning = await askTuningFor(chosen.sound);
    if (tuning === null) return;
    if (tuning) chosen.tuning = tuning;
  }
  const p = new URLSearchParams(chosen);
  // Below the staff the cursor is on, which is where somebody adding a
  // staff while looking at one almost always means.
  if (state.selection) p.set("at", String((state.selection.part ?? 0) + 1));

  const res = await fetch("/api/addstaff?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not add it: " + (await res.text()).trim());
    return;
  }
  await reload();
  status("Added a staff for " + instrumentNamed(inst));
}

// askTuningFor asks which tuning a tab staff is written in, where the
// instrument has more than one worth offering.
//
// Silent where it has only one: a mandolin is tuned one way and being
// asked about it is a question with a single answer. The strings are
// named beside each, because that is what tells a five-string bass from
// a four and drop D from DADGAD.
async function askTuningFor(sound) {
  const want = (instrumentCatalogue || []).find((x) => x.sound === sound);
  const theirs = want && want.tuning;
  if (!theirs) return "";

  const all = await (await fetch("/api/tunings")).json();
  // The ones for this instrument: a tuning is named after what it is
  // for, so the family is the first word of the default's name.
  const family = String(theirs).split(" ")[0];
  const mine = all.filter((t) => t.name.split(" ")[0] === family);
  if (mine.length < 2) return "";

  return ask({
    title: "Tuning",
    label: "Written for",
    value: theirs,
    note: "The tab is ruled with a line for each string, so this is also " +
          "how many lines it has.",
    search: mine.length > 8,
    options: mine.map((t) => ({
      value: t.name,
      label: `${t.name} — ${t.strings.length} strings — ${t.strings.join(" ")}`,
    })),
  });
}

// soundChosen splits what the picker sends back into the instrument and
// the way it is written down.
function soundChosen(value) {
  const at = String(value).indexOf("/");
  if (at < 0) return { sound: value };
  return { sound: value.slice(0, at), written: value.slice(at + 1) };
}

// instrumentNamed is what to call a sound id in a sentence to the person,
// who chose "bass clarinet" and should not be told about
// "wind.reed.clarinet.bass".
function instrumentNamed(value) {
  const { sound, written } = soundChosen(value);
  const found = (instrumentCatalogue || []).find(
    (x) => x.sound === sound && (x.written || "") === (written || ""));
  return found ? found.name : sound;
}

// insertMeasuresDialog puts empty bars in after the bar the cursor is on.
//
// Two questions, and the second one only where there is more than one
// staff to ask it about. Every staff is nearly always right — a bar is a
// bar across the score and the barlines have to stay in a column — so it
// is what the dialog opens on, and the other answer is there for the case
// it exists for: a line typed a bar short against the rest.
async function insertMeasuresDialog() {
  const sel = state.selection;
  if (!sel) {
    status("Click a bar first");
    return;
  }
  const at = sel.measure;
  const howMany = await ask({
    title: `Insert after bar ${barNumberOf(at)}`,
    label: "How many",
    value: "1",
    note: "Empty bars, to the right of this one. The rest of the piece " +
          "moves over, and what is written about a bar — a page turn, a " +
          "cue, a repeat — moves with it.",
  });
  if (howMany === null) return;
  const count = Number(String(howMany).trim());
  if (!Number.isInteger(count) || count < 1 || count > 100) {
    status(`${howMany} is not a number of bars — 1 to 100`);
    return;
  }

  const p = new URLSearchParams({ measure: String(at), count: String(count) });
  const staves = (state.info?.parts || []).length;
  if (staves > 1) {
    const name = state.info?.parts?.[sel.part]?.name || "this staff";
    const where = await ask({
      title: `Insert ${count === 1 ? "a bar" : count + " bars"}`,
      label: "Into",
      value: "all",
      note: "Into one staff only moves that staff's music along against " +
            "everybody else's, and the other staves are made up at the " +
            "end so the score stays the same length.",
      options: [
        { value: "all", label: "Every staff" },
        { value: "staff", label: `${name} only` },
      ],
    });
    if (where === null) return;
    if (where === "staff") {
      p.set("where", "staff");
      p.set("part", String(sel.part));
    }
  }

  const res = await fetch("/api/insertmeasure?" + p, { method: "POST" });
  if (!res.ok) {
    tellRefusal((await res.text()).trim());
    return;
  }
  await reload();
  status(count === 1 ? "A bar put in" : count + " bars put in");
}

/* ---------- score setup ---------- */

// Who is playing, chosen all at once.
//
// gscore opens with a staff ready and that is right: a tune goes in before
// anybody has decided what it is for, and being asked to fill in a form
// first is how a good idea gets lost. This is the other case — somebody
// who already knows the piece is a wind quintet, and who should not have
// to add five staves one at a time, order them by hand and then bracket
// them.
//
// The chosen list is kept here rather than read back off the dialog,
// because it is a list with an order and a select is a set.
//
// Each entry carries an id of its own, and the groups are kept as sets of
// those ids rather than of positions: a group named by position stops
// meaning what it meant the moment anything is moved or taken away, and
// moving things about is most of what this dialog is for.
let setupChosen = [];
let setupGroups = [];
let setupNextId = 1;

// setupApart holds the staves somebody has taken out of an entry above
// them, by staff number.
//
// Two staves are listed as one entry either because the score braces them
// or because the editor read a pair of them as one instrument's two hands.
// Ungroup has to undo both, and undoing the second cannot be done to the
// score — there is nothing in the file to take away. So it is remembered
// here, and the reading consults it: a staff in this set begins its own
// entry however much it looks like the one above.
//
// It is cleared when the dialog opens, because it is an answer about the
// staves in front of somebody and staff numbers do not survive a score
// being laid out again.
let setupApart = new Set();

// scoreSetupDialog opens Score setup on one of its parts: "title",
// "instruments", "start" or "details". Unsaid, it is the instruments on a
// score nobody has said anything about yet, which is where a score begins,
// and the title on any other.
async function scoreSetupDialog(tab) {
  const dlg = $("#score-setup");
  if (!dlg) return;
  const options = await instrumentOptions();

  // What the score already holds, so the dialog opens on it rather than
  // on nothing: somebody reopening it means to change the ensemble, not
  // to start again from an empty list.
  // An empty score is being built, not described. gscore opens with one
  // staff ready so that a tune can be typed in without filling in a form
  // first, and that staff is not an answer to "who is playing" — listing it
  // would make somebody take a piano out of the score before they could put
  // a wind quintet in.
  const blank = !scoreHasMusic() &&
    (state.info?.parts || []).every((p) => !p.sound);
  setupApart = new Set();
  setupChosen = blank ? [] : setupFromScore();
  setupGroups = [];

  // The order the staves are actually in, not the order a score is
  // conventionally laid out in: a dialog opened on an existing score is
  // showing that score, and a list that silently reshuffles it cannot be
  // read against the page. Putting them in order is still a tick away.
  const order = $("#setup-order");
  if (order) order.checked = !scoreHasMusic();

  drawSetupPick(options, "");
  drawSetupChosen();
  void drawSetupSounds();

  const filter = $("#setup-filter");
  if (filter) {
    filter.value = "";
    filter.oninput = () => drawSetupPick(options, filter.value);
  }
  setupAboutFill();
  await setupStartFill();
  const first = tab || (blank ? "instruments" : "title");
  // The part first and the window after: on the title, the music has to be
  // out of the page before the caret goes into a box. See setupTab.
  setupTab(first);
  if (!dlg.open) dlg.showModal();
  if (first === "title") richBoxes.title?.focus();
}

// setupTab shows one part of Score setup.
function setupTab(name) {
  const dlg = $("#score-setup");
  if (!dlg) return;
  dlg.dataset.tab = name;
  for (const b of $$("#score-setup .setup-tabs [data-tab]")) {
    b.setAttribute("aria-selected", String(b.dataset.tab === name));
  }
  for (const p of $$("#score-setup .setup-panel")) p.hidden = p.dataset.panel !== name;
  // The title boxes take formatting, and a page holding one of those and a
  // whole score stops dead: see scoreAside. The music goes while they are
  // on the screen. Not for the instruments, whose changes are drawn as
  // they are made.
  if (name === "title") setupAside();
}

// setupKept is the music taken out of the page while the title boxes are
// up, and where the view was, to go back when the window closes.
//
// Its own and not scoreAside's, because here it can happen more than once
// in one opening: a staff added draws the score again, and going back to
// the title takes the new drawing aside. Only the latest is put back.
let setupKept = null;

function setupAside() {
  const canvas = $("#canvas");
  if (!canvas || !canvas.firstChild) return;
  const wrap = $("#canvas-wrap");
  setupKept = {
    nodes: [...canvas.childNodes],
    x: wrap ? wrap.scrollLeft : 0,
    y: wrap ? wrap.scrollTop : 0,
  };
  canvas.replaceChildren();
}

// setupPutBack returns the music, unless the score has been drawn again
// since, which is the newer picture.
function setupPutBack() {
  const kept = setupKept;
  setupKept = null;
  const canvas = $("#canvas");
  if (!kept || !canvas || canvas.firstChild) return;
  canvas.replaceChildren(...kept.nodes);
  const wrap = $("#canvas-wrap");
  if (wrap) {
    wrap.scrollLeft = kept.x;
    wrap.scrollTop = kept.y;
  }
}

/* How the piece begins: its key, its meter and its tempo, for every staff.
   The same requests the pickers under Insert make at bar one. */

// setupStartNow is how the piece begins, as the score says it now.
function setupStartNow() {
  const staff = state.info?.parts?.[0];
  const tempo = tempoAtBar(0);
  return {
    fifths: String(keyFifthsOf(staff, 0) ?? 0),
    time: staff?.time || "4/4",
    beat: tempo.unit + (tempo.dotted ? "." : ""),
    bpm: String(tempo.bpm),
    text: tempo.text || "",
    parens: !!tempo.parens,
    silent: !!tempo.silent,
  };
}

// setupKeyArt is the fifteen signatures drawn in the first staff's clef,
// kept from one opening to the next: they only change with the clef.
let setupKeyArt = null;

async function setupStartFill() {
  keyOptions = keyOptions || (await (await fetch("/api/keysignatures")).json());
  // The signatures drawn, all at once, because sliding along them has to be
  // instant: a picture that arrives after the slider has moved on is a
  // flicker. Put into the page rather than loaded as images, so that they
  // reach the music font. See openKeyPicker.
  const clef = state.info?.parts?.[0]?.clef || "treble";
  if (!setupKeyArt || setupKeyArt.clef !== clef) {
    const drawings = await Promise.all(keyOptions.map((k) =>
      fetch("/keysig.svg?" + new URLSearchParams({ fifths: String(k.fifths), clef, space: "11" }))
        .then((r) => (r.ok ? r.text() : "")).catch(() => "")));
    setupKeyArt = { clef, drawings };
  }
  const key = $("#setup-key");
  const show = () => {
    const i = keyOptions.findIndex((k) => k.fifths === Number(key.value));
    if (i < 0) return;
    $("#setup-key-art").innerHTML = setupKeyArt.drawings[i];
    const k = keyOptions[i];
    $("#setup-key-name").textContent = `${k.major} major or ${k.minor.replace("m", "")} minor`;
  };
  key.oninput = show;
  $("#setup-meters").innerHTML = METERS.map((m) =>
    `<option value="${escapeHTML(m.v)}">${escapeHTML(m.label)}</option>`).join("");
  const now = setupStartNow();
  key.value = now.fifths;
  show();
  $("#setup-time").value = now.time;
  const beat = $("#setup-beat");
  if (![...beat.options].some((o) => o.value === now.beat)) {
    beat.add(new Option(now.beat, now.beat));
  }
  beat.value = now.beat;
  $("#setup-bpm").value = now.bpm;
  $("#setup-tempo-text").value = now.text;
}

// setupStartSave writes what was changed of how the piece begins, against
// the score as it is now — which, after the staves have been made, is
// staves that know nothing of the key the boxes still show. True where it
// wrote something, false where nothing was changed, null where the server
// said no.
async function setupStartSave() {
  const now = setupStartNow();
  const post = async (url, what) => {
    const res = await fetch(url, { method: "POST" });
    if (res.ok) return true;
    setupTab("start");
    tellRefusal(`Could not set the ${what}: ` + (await res.text()).trim());
    return false;
  };
  let wrote = false;
  const fifths = $("#setup-key").value;
  if (fifths !== now.fifths) {
    if (!(await post("/api/setkey?" + new URLSearchParams({ part: "0", fifths }), "key"))) return null;
    wrote = true;
  }
  const time = $("#setup-time").value.trim();
  if (time && time !== now.time) {
    if (!(await post("/api/staff?" + new URLSearchParams({ part: "0", time }), "meter"))) return null;
    wrote = true;
  }
  const beat = $("#setup-beat").value;
  const bpm = $("#setup-bpm").value.trim();
  const text = $("#setup-tempo-text").value.trim();
  if (beat !== now.beat || bpm !== now.bpm || text !== now.text) {
    const n = parseInt(bpm, 10);
    if (!Number.isFinite(n) || n < 10 || n > 400) {
      setupTab("start");
      status("A tempo is between 10 and 400 beats a minute");
      return null;
    }
    const q = new URLSearchParams({ bpm: String(n), unit: beat.replace(/\.$/, ""), text });
    if (beat.endsWith(".")) q.set("dotted", "1");
    // What the boxes do not show stays as it was.
    if (now.parens) q.set("parens", "1");
    if (now.silent) q.set("silent", "1");
    if (!(await post("/api/tempo?" + q, "tempo"))) return null;
    wrote = true;
  }
  return wrote;
}

// applySetupAll is OK: everything that was changed in any part of the
// window, in the order that keeps it.
//
// Who plays first, because making the staves lays the score out again and
// the key, the meter and the tempo go on the staves that come out of it.
async function applySetupAll() {
  let changed = false;
  if (setupLive()) {
    const done = await applySetupInstruments();
    if (done === null) return;
    changed = done;
  } else if (setupChosen.length) {
    const done = await applyScoreSetup();
    if (done === null) return;
    changed = done;
  }
  const named = await setupAboutSave();
  if (named === null) {
    setupTab("title");
    return;
  }
  const started = await setupStartSave();
  if (started === null) return;
  $("#score-setup")?.close();
  if (named || started) await reload();
  status(changed || named || started ? "Score setup saved" : "Nothing was changed");
}

// drawSetupSounds lists the instruments in this score and which recordings
// each of them is played with.
//
// One row per instrument and not per staff: a score with four horns in it
// is one answer about horns, and asking it four times is asking somebody to
// keep four answers in step by hand. The staves follow the instrument they
// are playing.
//
// Only where there is a choice to make. A machine with one soundfont on it
// has nothing to say here, and a row of dropdowns all reading the same
// thing is furniture.
async function drawSetupSounds() {
  const box = $("#setup-sounds");
  if (!box) return;
  const body = $("#setup-sounds-table").querySelector("tbody");
  body.innerHTML = "";

  // The instruments in this score, each once, in the order the staves are.
  //
  // By the catalogue name where the score has one, and by what the staff
  // sounds as where it does not. A score read from a format that records
  // the General MIDI program and not the catalogue — which is most of
  // them — has staves that know they are flutes without knowing what
  // gscore calls a flute, and asking only for the catalogue name left
  // this list empty on exactly the scores that most want it.
  const seen = new Map();
  for (const p of state.info?.parts || []) {
    const sound = p.sound || soundForInstrumentName(p.instrument);
    if (!sound || seen.has(sound)) continue;
    seen.set(sound, p.name || p.instrument || sound);
  }
  let fonts = [];
  let chosen = {};
  try {
    const [sf, st] = await Promise.all([
      fetch("/api/soundfonts").then((r) => r.ok ? r.json() : null),
      fetch("/api/settings").then((r) => r.ok ? r.json() : null),
    ]);
    fonts = (sf && sf.installed) || [];
    chosen = (st && st.instrumentFonts) || {};
  } catch (_) { /* nothing installed, nothing to choose */ }

  // Shown even when there is nothing in it to set, and told why.
  //
  // It used to take itself off the page whenever it had nothing to say,
  // which is the worst thing a setting can do: somebody looking for it
  // finds a dialog with no such section and no way to tell whether they
  // are in the wrong window or whether it is not there yet. The only time
  // it stays away is when there are no staves at all, and then the whole
  // dialog is about making some.
  const note = $("#setup-sounds-note");
  if (!(state.info?.parts || []).length) {
    box.hidden = true;
    return;
  }
  box.hidden = false;
  if (fonts.length < 2) {
    note.textContent = fonts.length === 1
      ? "There is one soundfont on this machine, so there is nothing to "
        + "choose between yet. Download another under Play, Playback sound "
        + "and the instruments will be listed here."
      : "There are no soundfonts on this machine yet. Download one under "
        + "Play, Playback sound and the instruments will be listed here.";
    return;
  }
  note.textContent = "Said once about the instrument, and it holds in every "
    + "score you write. Kept on this machine rather than in the score, "
    + "because these are files on your own disk: a score you send somebody "
    + "names instruments, not the recordings you happen to own.";

  for (const [sound, name] of seen) {
    const tr = document.createElement("tr");
    const label = document.createElement("td");
    label.textContent = name;
    tr.append(label);

    const cell = document.createElement("td");
    const sel = document.createElement("select");
    const def = document.createElement("option");
    def.value = "";
    def.textContent = "whichever is chosen at the time";
    sel.append(def);
    for (const f of fonts) {
      const o = document.createElement("option");
      o.value = f.path;
      o.textContent = f.name;
      o.selected = chosen[sound] === f.path;
      sel.append(o);
    }
    sel.onchange = async (e) => {
      await saveSetting("instrumentFont", sound + "=" + e.target.value);
      status(e.target.value
        ? name + " will play through " + (fonts.find(
          (f) => f.path === e.target.value)?.name || "that soundfont")
        : name + " follows whichever soundfont is chosen");
    };
    cell.append(sel);
    tr.append(cell);
    body.append(tr);
  }
}

// soundForInstrumentName is the catalogue's name for what a staff sounds
// as, found by the name the score reports it under.
//
// A part says "flute" because that is what its General MIDI program is
// called, and the catalogue calls the same thing "wind.flutes.flute".
// Matched by name against the catalogue the server already sent, so there
// is one list of instruments and this is not a second opinion about it.
function soundForInstrumentName(name) {
  const want = (name || "").trim().toLowerCase();
  if (!want) return "";
  const hit = (instrumentCatalogue || []).find(
    (c) => !c.percussion && (c.name || "").toLowerCase() === want);
  return hit ? hit.sound : "";
}

// scoreHasMusic says there is something here worth not throwing away.
function scoreHasMusic() {
  return (state.info?.parts || []).some((p) => (p.notes || 0) > 0);
}

// setupFromScore is the staves that are in the score, as entries this
// dialog can work on.
//
// One entry to a staff, and each remembers which staff or staves it came
// from. That is what makes it possible to change an instrument without
// rebuilding anything: the entry knows where to send the answer.
//
// A staff that was never told what it is comes back as a piano, because a
// piano is what it plays. Saying nothing would be truer to the file and
// useless here — a PDF read as eight staves arrives with eight blanks, and
// a window that answers "who is playing" with an empty list is the window
// that was wrong before. The blank is recorded all the same, in `said`, so
// nothing claims the file named an instrument it did not.
//
// Two staves of one instrument — a piano's two hands, a harp's — are one
// entry, or reopening the dialog would add a second piano every time.
//
// What makes them one is the brace. That is not a detail of drawing: a
// brace is how a score says "one player, two staves", and a bracket says
// "different players, same family". Two staves of a piano and two staves of
// cello look alike in every other way, so the brace is the only thing that
// tells them apart, and it is read rather than guessed at.
//
// Where there is no brace — a file that came in without one — a pair is
// taken for a grand staff if it is exactly two staves, side by side, of the
// same named instrument, and that instrument is one that is written on two
// staves at all. Each clause is doing work. Two flutes in a row are Flute 1
// and Flute 2 and must stay two; three pianos in a row are three pianos and
// not one on three staves; and eight staves read out of a PDF, which name
// no instrument whatever, are eight staves and not four pianos, which is
// why a sound that was merely defaulted to never pairs.
function setupFromScore() {
  const parts = state.info?.parts || [];
  const braced = new Map();
  for (const g of state.info?.groups || []) {
    if (g.symbol !== "brace") continue;
    for (let n = g.first; n <= g.last; n++) braced.set(n, g.first);
  }
  const out = [];
  parts.forEach((p, idx) => {
    const last = out[out.length - 1];
    const after = last && last.staves[last.staves.length - 1] === idx - 1;
    // Joined by a brace to the staff above: the same instrument, said so
    // by the score itself.
    const sameBrace = after && !setupApart.has(idx) && braced.has(idx) &&
      braced.get(idx) === braced.get(last.staves[0]);
    // Or a pair that looks like one and says nothing to the contrary.
    //
    // A pair, and only a pair. Two staves of piano in a row are one
    // pianist's hands; ten in a row are not, they are a score whose
    // staves have not been told what they are, and pairing them off down
    // the page turns twenty-three instruments into eleven two-handed
    // pianists. An orchestral score read from a file that records no
    // instruments arrives exactly that way, and then the only way to set
    // one staff is to break a pair the score never had.
    //
    // So the run of staves playing the same thing has to be two long.
    // A piano sonata is two and merges; a piano and a violin is two and
    // merges; a page of unnamed staves is not and is left alone.
    const run = sameSoundRun(parts, idx);
    const looksGrand = after && !setupApart.has(idx) &&
      !braced.has(idx) && !braced.has(last.staves[0]) &&
      p.sound && last.said && last.sound === p.sound &&
      last.staves.length === 1 && grandSound(p.sound) && run === 2;
    if (sameBrace || looksGrand) {
      last.staves.push(idx);
      return;
    }
    out.push({
      id: setupNextId++,
      sound: p.sound || "keyboard.piano",
      said: !!p.sound,
      staves: [idx],
    });
  });
  return out;
}

// sameSoundRun is how many staves in a row play what this one plays,
// counting from wherever that run begins.
//
// The run and not the pair: asked of the second staff of ten pianos it
// answers ten, which is what says they are not a grand staff.
function sameSoundRun(parts, idx) {
  const sound = parts[idx] && parts[idx].sound;
  if (!sound) return 0;
  let first = idx;
  while (first > 0 && parts[first - 1].sound === sound) first--;
  let last = idx;
  while (last + 1 < parts.length && parts[last + 1].sound === sound) last++;
  return last - first + 1;
}

// grandSound says an instrument is normally written on two staves joined by
// a brace. Asked of the catalogue the server sends, so there is one list of
// them and it is the one the staves are made from.
function grandSound(value) {
  const { sound } = soundChosen(value);
  return !!(instrumentCatalogue || []).find((x) => x.sound === sound)?.grand;
}

// setupInPlace is the chosen list where it still describes the score's own
// staves, one for one and in their order — and null where it has become a
// different ensemble.
//
// Adding an instrument, removing one or moving one about is a request to
// lay the score out again, which throws the music away and has to be asked
// about. Changing what a staff plays is not, and must not be charged the
// same price. The test is exact rather than a guess at intent: every entry
// still carries the staves it came from, and together they still come to
// every staff in the score, in order.
function setupInPlace() {
  const list = setupOrdered();
  const parts = state.info?.parts || [];
  const seen = [];
  for (const it of list) {
    if (!it.staves) return null;
    seen.push(...it.staves);
  }
  if (seen.length !== parts.length) return null;
  if (seen.some((n, i) => n !== i)) return null;
  return list;
}

// drawSetupPick fills the list of instruments to choose from, under the
// headings the catalogue is grouped by.
function drawSetupPick(options, query) {
  const pick = $("#setup-pick");
  if (!pick) return;
  const q = query.trim().toLowerCase();
  const hit = (o) => q === "" || o.label.toLowerCase().includes(q) ||
    o.group.toLowerCase().includes(q);

  let html = "", open = "";
  for (const o of options) {
    if (!hit(o)) continue;
    if (o.group !== open) {
      if (open) html += "</optgroup>";
      html += `<optgroup label="${escapeHTML(o.group)}">`;
      open = o.group;
    }
    html += `<option value="${escapeHTML(o.value)}">${escapeHTML(o.label)}</option>`;
  }
  if (open) html += "</optgroup>";
  pick.innerHTML = html;
}

// drawSetupChosen fills the list of what is in the score, in the order it
// will be laid out.
function drawSetupChosen() {
  const box = $("#setup-chosen");
  if (!box) return;
  const list = setupOrdered();
  box.innerHTML = list.map((it, i) => {
    // A mark against the ones that are bracketed together, so a group is
    // something you can see rather than something you have to remember.
    const g = setupGroups.findIndex((ids) => ids.includes(it.id));
    const tag = g < 0 ? "" : "  ⌈" + (g + 1) + "⌉";
    // Which staff on the page this is. Eight staves all reading "Piano" is
    // a list nobody can change the third of; with the staff numbers on them
    // the list can be read against the score.
    const no = it.staves
      ? it.staves.map((n) => n + 1).join("+") + ". "
      : "";
    return `<option value="${i}">${escapeHTML(no + instrumentNamed(it.sound) + tag)}</option>`;
  }).join("");
  drawSetupBar();
}

// drawSetupBar settles which of the two things this dialog can do is the
// one being offered.
//
// Both stay reachable. Which is primary follows from what is in front of
// somebody: a score with music whose staves are all still listed is a score
// whose instruments are being named, and making the staves again would
// throw away what they came here to keep.
function drawSetupBar() {
  setupClefRow();
  setupBracketLabel();
  const live = setupLive();
  // The window says which of the two things it is doing, rather than
  // describing the one it is not. OK does whichever it is.
  const note = $("#setup-live");
  if (note) note.hidden = !live;
  const blurb = $("#setup-blurb");
  if (blurb) blurb.hidden = live;
  // Guessing from the names is for staves that are there to be named.
  const guess = $("#setup-guess-row");
  if (guess) guess.hidden = !live;
  // The automatic order rearranges a list; over a score it would be asking
  // for the staves themselves to be moved, which is what the arrows are
  // for and is done one at a time.
  const order = $("#setup-order");
  if (order) {
    order.disabled = live;
    order.closest("label")?.classList.toggle("off", live);
  }
}

// setupChange asks what the staff that is picked should play, and changes
// that entry rather than adding another.
//
// Remove-then-add would do the same to the list and not to the score: it
// drops the staff the entry stood for, and with it the only means of
// changing an instrument without laying every staff out again.
// Picking two staves at once and naming one instrument is how a grand staff
// gets made out of a score that arrived without one: a PDF of piano music
// read two staves to a system comes in as two nameless staves, and what it
// is is one pianist. So two staves side by side, given an instrument that is
// written on two staves, become one entry and are braced when it is applied.
// Two staves given a flute stay two flutes, because two flutes are two
// players however close together they are printed.
// setupGuess fills the list in from the names the staves already have.
//
// A score arrives without its instruments more often than not — a PDF says
// how many staves there are and nothing about who is reading them, and a
// file written by a program that never asked gives every staff the piano it
// opened with, so Boléro comes in as forty-four pianos. The names down the
// left are still right, and they are what a reader goes by.
//
// Only the staves the score itself says nothing about. A file that names an
// instrument has been believed everywhere else in gscore and is believed
// here: the guess is for the ones nobody has answered for.
async function setupGuess() {
  let guesses;
  try {
    const res = await fetch("/api/guessinstruments", { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not read the names: " + (await res.text()).trim());
      return;
    }
    guesses = await res.json();
  } catch (_) {
    tellRefusal("Could not read the names");
    return;
  }

  // What each entry would become, by the first staff it stands for.
  const changes = [];
  for (const it of setupChosen) {
    const first = (it.staves || [])[0];
    if (first === undefined) continue;
    const g = guesses[first];
    if (!g || !g.sound || g.said) continue;
    if (soundChosen(it.sound).sound === g.sound) continue;
    changes.push({ entry: it, sound: g.sound, staves: it.staves || [] });
  }
  if (!changes.length) {
    status(guesses.some((g) => g.said)
      ? "Every staff already says what it is"
      : "Nothing in the staff names to go on");
    return;
  }

  // Live over a score with staves on it, the same as changing one by hand:
  // one press of undo takes the lot back.
  if (setupLive()) {
    busy("Reading the staff names…");
    try {
      for (const c of changes) {
        for (const n of c.staves) {
          const p = new URLSearchParams({ part: String(n), sound: c.sound });
          const res = await fetch("/api/staff?" + p, { method: "POST" });
          if (!res.ok) {
            tellRefusal("Could not set staff " + (n + 1) + ": " +
              (await res.text()).trim());
            return;
          }
        }
      }
    } finally {
      idle();
    }
    await setupReload();
  } else {
    for (const c of changes) {
      c.entry.sound = c.sound;
      c.entry.said = true;
    }
    drawSetupChosen();
  }
  const left = guesses.filter((g) => !g.sound && !g.said).length;
  status("Guessed " + changes.length +
    (changes.length === 1 ? " staff" : " staves") +
    (left ? ", and " + left + " could not be read from the name" : "") +
    " — look them over");
}

async function setupChange() {
  const picked = setupPicked();
  if (!picked.length) {
    status("Pick a staff to change");
    return;
  }
  const staves = picked.flatMap((it) => it.staves || []);
  const v = await ask({
    title: "Instrument",
    label: staves.length
      ? "What staff " + staves.map((n) => n + 1).join(" and ") + " plays"
      : "Instrument",
    value: picked[0].sound,
    note: "Sets the clef, the transposition and the range it is checked " +
          "against, as well as what it is played with. Type to search.",
    search: true,
    options: await instrumentOptions(),
  });
  if (v === null) return;
  // Two single staves, one under the other, of an instrument that is
  // written on two: one player, and from here on one entry.
  const livePair = picked.length === 2 && grandSound(v) &&
    picked.every((it) => (it.staves || []).length === 1) &&
    staves.length === 2 && staves[1] === staves[0] + 1;
  // Over a score that already has staves, this goes to the score now.
  //
  // Everything else in this dialog does — adding a staff, taking one away,
  // moving one, taking a pair apart — so an instrument that only changed
  // the list was the one change somebody could make here, close the window
  // on, and lose, with the name beside the file never starring to say
  // there was anything to save. It is one press of undo to take back, the
  // same as the rest.
  if (setupLive() && staves.length) {
    const sound = soundChosen(v).sound;
    const how = await keepOrMove(staves, sound);
    if (how === null) return;
    busy("Setting the instrument…");
    try {
      for (const n of staves) {
        const p = new URLSearchParams({ part: String(n), sound });
        if (how === "keep") p.set("keep", "written");
        const res = await fetch("/api/staff?" + p, { method: "POST" });
        if (!res.ok) {
          tellRefusal("Could not set staff " + (n + 1) + ": " +
            (await res.text()).trim());
          return;
        }
      }
      // Two staves made one instrument that is written on two get the
      // brace that says so, with the barlines run through the gap.
      if (livePair) {
        const p = new URLSearchParams({
          first: String(staves[0]), last: String(staves[1]),
          symbol: "brace", barlines: "1",
        });
        await fetch("/api/group?" + p, { method: "POST" });
        // And they are no longer apart: the score itself now says they
        // are one player.
        for (const n of staves) setupApart.delete(n);
      }
    } finally {
      idle();
    }
    await setupReload();
    status((staves.length === 1 ? "Staff " : "Staves ") +
      staves.map((n) => n + 1).join(" and ") + " now play" +
      (staves.length === 1 ? "s " : " ") + instrumentNamed(v));
    return;
  }
  for (const it of picked) {
    it.sound = v;
    it.said = true;
  }

  // Two single staves, one under the other, of an instrument that is
  // written on two: one player, and from here on one entry.
  const pair = picked.length === 2 && grandSound(v) &&
    picked.every((it) => (it.staves || []).length === 1) &&
    picked[1].staves[0] === picked[0].staves[0] + 1;
  if (pair) {
    picked[0].staves = [picked[0].staves[0], picked[1].staves[0]];
    picked[0].brace = true;
    const gone = picked[1].id;
    setupChosen = setupOrdered().filter((it) => it.id !== gone);
    setupGroups = setupGroups
      .map((ids) => ids.filter((id) => id !== gone))
      .filter((ids) => ids.length > 1);
    status("Staves " + picked[0].staves.map((n) => n + 1).join(" and ") +
      " are one " + instrumentNamed(v));
  }
  drawSetupChosen();
}

// applySetupInstruments tells the staves that are already in the score what
// they play, and leaves every note where it is.
//
// One request per staff rather than one for the lot, because that is the
// request that already exists and already does the whole job — the clef,
// the transposition, the sound. A second way of saying the same thing to
// the server would be a second way for it to be said differently.
async function applySetupInstruments() {
  const list = setupInPlace();
  if (!list) {
    status("The staves have been added to or moved — make them instead");
    return null;
  }
  const parts = state.info?.parts || [];
  const work = [];
  for (const it of list) {
    for (const n of it.staves) {
      // A staff already playing this is left alone: an untouched staff
      // should not come back transposed because the dialog was opened.
      if ((parts[n]?.sound || "") === it.sound) continue;
      work.push([n, it.sound]);
    }
  }
  // Any bracket drawn here goes on too, since there is a way of drawing one
  // round staves that already exist. Only the ones drawn here: this dialog
  // never read the brackets the score came with, so it is in no position to
  // take one away.
  const runs = setupGroups.map((ids) => {
    const of = list.filter((it) => ids.includes(it.id))
      .flatMap((it) => it.staves);
    return of.length > 1 ? [Math.min(...of), Math.max(...of), "bracket"] : null;
  }).filter(Boolean);
  // And a brace round each pair that has been made one instrument, with the
  // barlines run through the gap: that is what says the two staves are
  // played together rather than merely printed together.
  for (const it of list) {
    if (it.brace && it.staves.length === 2) {
      runs.push([it.staves[0], it.staves[1], "brace"]);
    }
  }

  if (!work.length && !runs.length) return false;
  busy("Setting the instruments…");
  try {
    for (const [n, sound] of work) {
      const p = new URLSearchParams({
        part: String(n), sound: soundChosen(sound).sound,
      });
      const res = await fetch("/api/staff?" + p, { method: "POST" });
      if (!res.ok) {
        tellRefusal("Could not set staff " + (n + 1) + ": " +
          (await res.text()).trim());
        return null;
      }
    }
    for (const [first, last, symbol] of runs) {
      const p = new URLSearchParams({
        first: String(first), last: String(last), symbol,
      });
      if (symbol === "brace") p.set("barlines", "1");
      await fetch("/api/group?" + p, { method: "POST" });
    }
  } finally {
    idle();
  }
  await reload();
  status(work.length === 1
    ? "Staff " + (work[0][0] + 1) + " is now " + instrumentNamed(work[0][1])
    : work.length
      ? "Set " + work.length + " staves"
      : "Staves joined");
}

// setupOrdered is the chosen instruments in the order they will be laid
// out, which is what the box shows and what the positions mean.
function setupOrdered() {
  return $("#setup-order")?.checked ? inScoreOrder(setupChosen) : setupChosen;
}

// inScoreOrder sorts the chosen instruments the way a score is laid out.
//
// Asked of the server's own ranking rather than worked out again here: a
// second copy of the convention is a second thing to be wrong, and the
// order is already written down where the staves are made.
function inScoreOrder(chosen) {
  const rank = (value) => {
    // The value may carry how it is written — "pluck.guitar/both" — and
    // where a thing goes down the page is about the instrument, not
    // about the way it is written down.
    const { sound } = soundChosen(value);
    const i = (instrumentCatalogue || []).findIndex((x) => x.sound === sound);
    return i < 0 ? 1e9 : (instrumentCatalogue[i].scoreRank ?? 1e9);
  };
  return chosen.map((it, i) => [it, i]).sort((a, b) => {
    const d = rank(a[0].sound) - rank(b[0].sound);
    return d !== 0 ? d : a[1] - b[1]; // two of the same keep their order
  }).map(([it]) => it);
}

// setupLive says this window is working on a score that already has music
// in it, and so must not replace it.
//
// This is the lesson of a score read out of a PDF and then emptied. The
// window had two kinds of operation in it and no sign of which was which:
// Change kept the music, Add and Remove quietly built a *different*
// ensemble, and the button at the bottom laid that ensemble out over the
// top of the old one. Somebody naming eight imported staves reaches for
// Add and Remove — they are the obvious controls — and the music is gone.
//
// So over a score with music there is no second kind. Adding, removing,
// moving and bracketing go straight to the score as they are done, each
// one undoable on its own, and the list is read back from the score
// afterwards rather than kept beside it. "Make the staves" is not offered
// at all: there is no way through this window to empty a staff.
function setupLive() {
  return scoreHasMusic();
}

// setupReload reads the list back off the score, after a change that went
// straight to it.
async function setupReload() {
  await reload();
  setupChosen = setupFromScore();
  setupGroups = [];
  drawSetupChosen();
}

// setupAdd puts the instrument the cursor is on into the score.
async function setupAdd() {
  const pick = $("#setup-pick");
  if (!pick || !pick.value) return;
  if (setupLive()) {
    const { sound, written } = soundChosen(pick.value);
    const p = new URLSearchParams({ sound });
    if (written) p.set("written", written);
    const res = await fetch("/api/addstaff?" + p, { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not add it: " + (await res.text()).trim());
      return;
    }
    await setupReload();
    status("Added " + instrumentNamed(pick.value));
    return;
  }
  setupChosen.push({ id: setupNextId++, sound: pick.value });
  drawSetupChosen();
}

async function setupRemove() {
  const picked = setupPicked();
  if (!picked.length) return;
  if (setupLive()) {
    // Highest first, so that taking one away does not renumber the ones
    // still to go.
    const staves = picked.flatMap((it) => it.staves || [])
      .sort((a, b) => b - a);
    if (!staves.length) return;
    const parts = state.info?.parts || [];
    const notes = staves.reduce((n, i) => n + (parts[i]?.notes || 0), 0);
    if (notes > 0) {
      // Taking away a staff that has music on it is the one thing here
      // that loses any, so it is the one thing that asks.
      const sure = await confirmThat({
        title: staves.length === 1 ? "Remove this staff?" : "Remove these staves?",
        note: "There " + (notes === 1 ? "is a note" : "are " + notes + " notes") +
              " on " + (staves.length === 1 ? "it" : "them") +
              ". Undo brings it back.",
        ok: "Remove",
      });
      if (!sure) return;
    }
    for (const n of staves) {
      const res = await fetch("/api/removestaff?part=" + n, { method: "POST" });
      if (!res.ok) {
        tellRefusal("Could not remove it: " + (await res.text()).trim());
        break;
      }
    }
    await setupReload();
    return;
  }
  const gone = new Set(picked.map((it) => it.id));
  setupChosen = setupOrdered().filter((it) => !gone.has(it.id));
  // And out of whatever groups they were in, so a group does not go on
  // holding a staff that is no longer in the score.
  setupGroups = setupGroups
    .map((ids) => ids.filter((id) => !gone.has(id)))
    .filter((ids) => ids.length > 1);
  drawSetupChosen();
}

// setupPicked is what is selected in the chosen list, as entries.
function setupPicked() {
  const box = $("#setup-chosen");
  if (!box) return [];
  const list = setupOrdered();
  return [...box.selectedOptions]
    .map((o) => list[Number(o.value)]).filter(Boolean);
}

// setupMove moves what is picked up or down the list.
//
// Moving by hand is arranging the score, so it turns the automatic order
// off: the two cannot both be in charge, and the one somebody just used
// their hands on is the one that wins.
async function setupMove(dir) {
  const box = $("#setup-chosen");
  if (!box || box.selectedIndex < 0) return;
  if (setupLive()) {
    await setupMoveStaves(box.selectedIndex, dir);
    return;
  }
  setupArrangedByHand();
  const i = box.selectedIndex;
  const j = i + dir;
  if (j < 0 || j >= setupChosen.length) return;
  [setupChosen[i], setupChosen[j]] = [setupChosen[j], setupChosen[i]];
  drawSetupChosen();
  box.selectedIndex = j;
}

// setupMoveStaves moves one entry past the one beside it, in the score
// itself.
//
// A staff is moved by taking it out and putting it back somewhere else, so
// a pair of staves is two of those, and the order they are done in matters:
// going up, the top staff of the pair goes first and the rest follow it;
// going down, the bottom goes first. Done the other way round, the pair
// comes out inside out.
async function setupMoveStaves(at, dir) {
  const list = setupOrdered();
  const me = list[at];
  const other = list[at + dir];
  if (!me || !other || !me.staves || !other.staves) return;
  const n = me.staves.length;
  const from = me.staves[0];
  const to = dir < 0 ? other.staves[0] : from + other.staves.length;
  const steps = [];
  for (let i = 0; i < n; i++) steps.push([from + i, to + i]);
  if (dir > 0) steps.reverse();
  for (const [f, t] of steps) {
    const res = await fetch(`/api/movestaff?part=${f}&to=${t}`,
      { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not move it: " + (await res.text()).trim());
      break;
    }
  }
  await setupReload();
  const box = $("#setup-chosen");
  if (box) box.selectedIndex = at + dir;
}

// setupArrangedByHand freezes the order somebody is about to rearrange.
//
// Moving by hand turns the automatic order off: the two cannot both be in
// charge, and the one somebody just used their hands on is the one that
// wins.
function setupArrangedByHand() {
  const order = $("#setup-order");
  if (order?.checked) {
    setupChosen = inScoreOrder(setupChosen);
    order.checked = false;
  }
}

// setupBracket draws a bracket round the staves that are selected.
//
// A bracket is a vertical line down the left of a run of staves, so it
// covers everything between its ends — there is no bracketing the first
// and the third and not the second. Staves picked apart from each other
// are therefore brought together first, under the topmost of them, which
// is what somebody picking them apart is asking for. It is said out loud
// rather than done quietly, because it moves the score about.
// setupBracketWould says what the bracket button does with what is picked:
// "ungroup" where it is one entry, or staves already bracketed together,
// and "bracket" otherwise.
function setupBracketWould(picked) {
  if (picked.length === 1) return "ungroup";
  if (picked.length < 2) return "bracket";
  if (setupLive()) {
    const of = picked.flatMap((it) => it.staves || []);
    const lo = Math.min(...of);
    const hi = Math.max(...of);
    return (state.info?.groups || []).some((g) =>
      g.symbol === "bracket" && g.first <= lo && hi <= g.last) ? "ungroup" : "bracket";
  }
  const ids = picked.map((it) => it.id);
  return setupGroups.some((g) => ids.every((id) => g.includes(id))) ? "ungroup" : "bracket";
}

function setupBracketLabel() {
  const b = $("#setup-bracket");
  if (!b) return;
  const picked = setupPicked();
  b.textContent = t(setupBracketWould(picked) === "ungroup" ? "Ungroup" : "Bracket");
  b.disabled = !picked.length;
}

// setupBracketOrUngroup is the bracket button.
async function setupBracketOrUngroup() {
  if (setupBracketWould(setupPicked()) === "ungroup") await setupUngroup();
  else await setupBracket();
}

async function setupBracket() {
  const picked = setupPicked();
  if (picked.length < 2) {
    status("Pick two staves or more to bracket them");
    return;
  }
  if (setupLive()) {
    const of = picked.flatMap((it) => it.staves || []).sort((a, b) => a - b);
    // A bracket is a line down the side of a run, so the staves have to be
    // a run. In the score itself they are where they are, and moving them
    // to suit a bracket is a bigger thing than drawing one — so it is said
    // rather than done.
    if (of.some((n, i) => i > 0 && n !== of[i - 1] + 1)) {
      status("Those staves are not next to each other — move them together first");
      return;
    }
    const p = new URLSearchParams({
      first: String(of[0]), last: String(of[of.length - 1]),
      symbol: "bracket",
    });
    const res = await fetch("/api/group?" + p, { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not bracket them: " + (await res.text()).trim());
      return;
    }
    await setupReload();
    status("Staves " + (of[0] + 1) + "–" + (of[of.length - 1] + 1) + " bracketed");
    return;
  }
  setupArrangedByHand();

  const ids = picked.map((it) => it.id);
  const want = new Set(ids);
  const at = setupChosen.findIndex((it) => want.has(it.id));
  const moved = setupChosen.filter((it) => want.has(it.id));
  const rest = setupChosen.filter((it) => !want.has(it.id));
  const apart = moved.some((it, i) =>
    setupChosen.indexOf(it) !== setupChosen.indexOf(moved[0]) + i);

  setupChosen = rest.slice(0, at).concat(moved, rest.slice(at));
  // Out of any group they were in before: a staff is in one bracket.
  setupGroups = setupGroups
    .map((g) => g.filter((id) => !want.has(id)))
    .filter((g) => g.length > 1);
  setupGroups.push(ids);

  drawSetupChosen();
  status(apart
    ? "Bracketed, and brought together — a bracket covers the staves between its ends"
    : "Bracketed");
}

// setupUngroup takes the selected staves apart: out of their brackets, and
// out of each other.
//
// An entry reading "2+3" is two staves listed as one instrument, and
// somebody who wants the third staff to be an oboe has to get it onto a
// line of its own first. That is the same word for both, and it was only
// doing the bracket — so on a pair it appeared to do nothing at all, and
// on a braced pair it took the brace away and read the pair back exactly
// as it was.
async function setupUngroup() {
  const picked = setupPicked();
  if (!picked.length) return;
  // Every staff but the first of each entry begins its own entry from
  // here on, whatever the score braces or the reading would make of it.
  const split = picked.filter((it) => (it.staves || []).length > 1);
  for (const it of split) for (const n of it.staves.slice(1)) setupApart.add(n);
  if (setupLive()) {
    const of = picked.flatMap((it) => it.staves || []).sort((a, b) => a - b);
    if (!of.length) return;
    const p = new URLSearchParams({
      first: String(of[0]), last: String(of[of.length - 1]), symbol: "none",
    });
    const res = await fetch("/api/group?" + p, { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not ungroup them: " + (await res.text()).trim());
      return;
    }
    await setupReload();
    status(split.length ? "Taken apart, one entry a staff"
                        : "Taken out of the bracket");
    return;
  }
  const want = new Set(picked.map((it) => it.id));
  setupGroups = setupGroups
    .map((g) => g.filter((id) => !want.has(id)))
    .filter((g) => g.length > 1);
  // And a two-staff entry becomes one entry a staff, in its place in the
  // list, each still playing what the entry played.
  if (split.length) {
    setupChosen = setupChosen.flatMap((it) =>
      split.includes(it)
        ? it.staves.map((n, i) => i === 0
            ? { ...it, staves: [n] }
            : { ...it, id: setupNextId++, staves: [n] })
        : [it]);
  }
  drawSetupChosen();
  status(split.length ? "Taken apart, one entry a staff"
                      : "Taken out of the bracket");
}

async function applyScoreSetup() {
  if (!setupChosen.length) {
    status("Choose an instrument or two");
    return null;
  }
  if (scoreHasMusic()) {
    const sure = await confirmThat({
      title: "Make the staves again?",
      note: "This score has music in it, and laying it out again throws " +
            "it away.",
      ok: "Make them",
    });
    if (!sure) return null;
  }
  const list = setupOrdered();
  const p = new URLSearchParams({
    instruments: list.map((it) => it.sound).join(","),
  });
  // The server orders them unless the dialog already has.
  if (!$("#setup-order")?.checked) p.set("order", "keep");
  // The groups, as runs over the list being sent. They are contiguous by
  // construction — bracketing brings the staves together — so a run is
  // all that has to go across.
  const runs = setupGroups.map((ids) => {
    const at = list.findIndex((it) => ids.includes(it.id));
    return at < 0 ? null : at + "-" + (at + ids.length - 1);
  }).filter(Boolean);
  if (runs.length) p.set("brackets", runs.join(","));
  if (scoreHasMusic()) p.set("replace", "1");

  const res = await fetch("/api/setup?" + p, { method: "POST" });
  if (!res.ok) {
    setupTab("instruments");
    tellRefusal((await res.text()).trim());
    return null;
  }
  const d = await res.json();
  await reload();
  status(d.staves === 1 ? "Made 1 staff" : "Made " + d.staves + " staves");
  return true;
}

// setupClefRow shows the clef of the staff picked in Score setup, and
// changes it.
//
// The staff's own clef, from its first bar: what the whole part is read in.
// A change partway through is a different thing — the sign a player meets
// in the middle of a piece — and is written into the music under Insert.
//
// Only with one staff picked. Two staves read in different clefs have no
// one answer to show, and setting both from a box that was showing one of
// them is a change nobody asked for.
function setupClefRow() {
  const row = $("#setup-clef-row");
  const box = $("#setup-clef");
  if (!row || !box) return;
  const picked = setupPicked();
  const live = setupLive();
  const one = live && picked.length === 1 ? picked[0] : null;
  row.hidden = !live;
  box.disabled = !one;
  if (!one) return;
  const part = state.info?.parts?.[one.part ?? setupIndexOf(one)];
  box.value = part?.clef || "treble";
}

// setupIndexOf is where a chosen entry sits in the score.
function setupIndexOf(entry) {
  return setupOrdered().indexOf(entry);
}

async function setupClefChanged() {
  const picked = setupPicked();
  if (picked.length !== 1 || !setupLive()) return;
  const at = picked[0].part ?? setupIndexOf(picked[0]);
  const v = $("#setup-clef").value;
  const res = await fetch(`/api/staff?part=${at}&clef=${encodeURIComponent(v)}`,
                          { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not change the clef: " + (await res.text()).trim());
    return;
  }
  await setupReload();
  setupClefRow();
  status("Clef changed");
}

function setupScoreSetupDialog() {
  $("#setup-add")?.addEventListener("click", () => void setupAdd());
  $("#setup-remove")?.addEventListener("click", () => void setupRemove());
  $("#setup-up")?.addEventListener("click", () => void setupMove(-1));
  $("#setup-bracket")?.addEventListener("click", () => void setupBracketOrUngroup());
  $("#setup-guess")?.addEventListener("click", () => void setupGuess());
  $("#setup-down")?.addEventListener("click", () => void setupMove(1));
  $("#setup-order")?.addEventListener("change", drawSetupChosen);
  // One OK for every part of the window, and a Cancel that keeps nothing
  // still only typed in. What the instruments did over a score with music
  // is done already, and Undo is how it is taken back.
  $("#setup-apply")?.addEventListener("click", () => void applySetupAll());
  const shut = () => {
    $("#score-setup")?.close();
    status("Ready");
  };
  $("#setup-cancel")?.addEventListener("click", shut);
  $("#setup-close")?.addEventListener("click", shut);
  $("#score-setup")?.addEventListener("close", setupPutBack);
  for (const b of $$("#score-setup .setup-tabs [data-tab]")) {
    b.addEventListener("click", () => setupTab(b.dataset.tab));
  }
  // Double-clicking an instrument is how everybody expects to add one.
  $("#setup-pick")?.addEventListener("dblclick", () => void setupAdd());
  // And double-clicking a staff is how everybody expects to change it.
  $("#setup-chosen")?.addEventListener("dblclick", () => void setupChange());
  // The clef of whichever staff is picked, shown and changed.
  $("#setup-chosen")?.addEventListener("change", () => {
    setupClefRow();
    setupBracketLabel();
  });
  $("#setup-clef")?.addEventListener("change", () => void setupClefChanged());
}

/* ---------- tablature ---------- */

// isTabStaff reports whether a staff is written as tab rather than as a
// staff of pitches.
function isTabStaff(part) {
  return !!state.info?.parts?.[part]?.tab;
}

// tabWithTuning is the staff that carries the tuning for the one named.
//
// Itself where it is a tablature, and otherwise the staff that mirrors it
// and is one. A guitar written as a staff of pitches with a tab under it is
// one instrument on two staves, and the cursor is usually on the half with
// the notes on it — so anything asked of the instrument has to find the
// other half rather than refuse.
function tabWithTuning(part) {
  const parts = state.info?.parts || [];
  if (parts[part]?.tab) return part;
  for (let i = 0; i < parts.length; i++) {
    if (parts[i].tab && parts[i].mirrorOf === part) return i;
  }
  return -1;
}

/* ---------- moving a tab ---------- */

// tabMoveDialog asks how far a fretted part moves, and which of the two
// things that means.
//
// The music moving and the instrument moving are both "put it up a tone"
// and they are different edits: one changes the notes and leaves the
// instrument alone, the other changes the instrument and leaves the hand
// alone. Nothing in the request says which, so it is asked.
async function tabMoveDialog() {
  const at = state.selection?.part ?? 0;
  const tabAt = tabWithTuning(at);
  if (tabAt < 0) {
    status("That staff is not written as tablature");
    return;
  }
  const staff = state.info?.parts?.[tabAt];
  const dlg = $("#tabmove");
  $("#tabmove-where").textContent = staff?.name
    ? `${staff.name} — ${staff.tab.strings.length} strings.`
    : "This staff.";
  const showTuning = () => {
    $("#tabmove-tuning").textContent =
      "Tuned to " + (staff.tab.strings || []).join(" ") + ".";
  };
  showTuning();

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  if (answer !== "ok") {
    status("Ready");
    return;
  }

  let semitones = Number($("#tabmove-interval").value);
  if ($$('#tabmove-form input[name="tabmove-dir"]').find((r) => r.checked)
      ?.value === "down") {
    semitones = -semitones;
  }
  const how = $$('#tabmove-form input[name="tabmove-how"]')
    .find((r) => r.checked)?.value;

  if (how === "tuning") {
    const p = new URLSearchParams({
      part: String(tabAt), semitones: String(semitones),
    });
    const res = await fetch("/api/retune?" + p, { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not retune: " + (await res.text()).trim());
      return;
    }
    const d = await res.json();
    await refreshScore();
    status(`Retuned to ${d.strings.join(" ")} — the fingering is unchanged`);
    return;
  }

  // The music moves, which is ordinary transposition: it works out the
  // fingering again afterwards, so the tab follows.
  //
  // The semitones alone, because the interval is spelled where the move is
  // made. A caller that gives only the distance gets the ordinary reading
  // of it — four semitones is a major third, not a diminished fourth — and
  // working that out a second time here would be a second place for it to
  // be wrong.
  await transposeBy(null, semitones, { diatonic: false, key: true });
}

/* ---------- the chord builder ---------- */

// A chord on a fretted instrument is a shape, not six pitches.
//
// Typed one string at a time it is six frets on six different lines with the
// caret moved between every one of them, and the shape — the thing actually
// being written down — never appears anywhere. So this is the shape: a grid
// of strings and frets to click at, and the chord it turns out to be
// underneath, which is how you find out you have built an F sharp minor
// seventh rather than having to know it first.

// chordShape holds what the builder is showing: one entry a string, lowest
// string first, each a fret number or null for a string that is not played.
let chordShape = null;

// fretboardSpan is how many frets are shown at once. Four frets and the nut
// is what a chord diagram shows, because that is as far as a hand reaches.
const fretboardSpan = 4;

async function chordBuilderDialog() {
  const at = state.selection?.part ?? 0;
  const tabAt = tabWithTuning(at);
  if (tabAt < 0) {
    status("Chord builder is for a staff written as tablature");
    return;
  }
  const staff = state.info.parts[tabAt];
  const strings = staff.tab.strings;
  const dlg = $("#fretboard");

  $("#fretboard-where").textContent =
    `${staff.tab.strings.length} strings, tuned ${strings.join(" ")}.`;
  chordShape = new Array(strings.length).fill(null);
  $("#fretboard-at").value = "0";
  $("#fretboard-at").max = String(Math.max(0, (staff.tab.frets || 24) - fretboardSpan));
  $("#fretboard-shape").value = "";
  $("#fretboard-name").textContent = "\u00a0";

  // The grid and the written shape are two views of one thing, so each
  // redraws the other rather than keeping a copy.
  $("#fretboard-at").oninput = () => drawFretboard(strings, tabAt);
  $("#fretboard-shape").oninput = () => {
    readShapeText(strings.length);
    drawFretboard(strings, tabAt);
    nameShape(tabAt);
  };
  drawFretboard(strings, tabAt);

  const answer = await new Promise((resolve) => {
    const done = () => {
      // Clear is a button inside the form, so it closes the dialog; what
      // it means is empty the grid and carry on. Opening it again is left
      // to the next turn of the loop, because showModal on a dialog that
      // is in the middle of closing is not reliably allowed.
      if (dlg.returnValue === "clear") {
        chordShape = chordShape.map(() => null);
        showShapeText();
        drawFretboard(strings, tabAt);
        nameShape(tabAt);
        setTimeout(() => dlg.showModal(), 0);
        return;
      }
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  if (answer !== "ok") {
    status("Ready");
    return;
  }
  await writeFretChord(at);
}

// shapeText is the shape as a chord diagram writes it: one field a string,
// lowest first, x for a string that is not played.
//
// Separated by commas rather than run together whenever a fret runs past
// nine, because "x0221000" cannot say a tenth fret and a chord high on the
// neck is not unusual.
function shapeText() {
  if (!chordShape) return "";
  const wide = chordShape.some((f) => f !== null && f > 9);
  const one = (f) => (f === null ? "x" : String(f));
  return wide ? chordShape.map(one).join(",") : chordShape.map(one).join("");
}

function showShapeText() {
  $("#fretboard-shape").value = shapeText();
}

// readShapeText takes what was typed back into the grid, so the two agree.
// Anything that is not a shape yet leaves the grid as it was: somebody
// halfway through typing one has not made a mistake.
function readShapeText(lines) {
  const raw = $("#fretboard-shape").value.trim();
  const fields = /[ ,-]/.test(raw) ? raw.split(/[ ,-]+/).filter(Boolean)
                                   : raw.split("");
  if (fields.length !== lines) return;
  const next = fields.map((f) => {
    if (/^[xX.]$/.test(f)) return null;
    const n = Number(f);
    return Number.isInteger(n) && n >= 0 ? n : undefined;
  });
  if (next.some((f) => f === undefined)) return;
  chordShape = next;
}

// drawFretboard draws the neck: a row for each string, a column for each
// fret in view, and the dots where the fingers are.
//
// String one at the top, the way the tab staff itself is drawn and the way
// the player is already reading. The shape is written lowest-string-first,
// which is the other way about, so the rows are walked in reverse — that
// turning-round happens here and once.
function drawFretboard(strings, tabAt) {
  const grid = $("#fretboard-grid");
  const from = Math.max(0, Number($("#fretboard-at").value) || 0);
  const lines = strings.length;
  const cols = fretboardSpan + 1;

  const rows = [];
  for (let row = 0; row < lines; row++) {
    const str = row + 1;                 // string one at the top
    const idx = lines - str;             // its place in the shape
    const fret = chordShape[idx];
    const cells = [];
    // Open or muted, in front of the nut, which is where a diagram puts it.
    cells.push(`<button type="button" class="fb-open${fret === 0 ? " on" : ""}"
       data-str="${idx}" data-fret="0" title="Open">o</button>`);
    cells.push(`<button type="button" class="fb-mute${fret === null ? " on" : ""}"
       data-str="${idx}" data-fret="x" title="Not played">x</button>`);
    for (let c = 1; c <= fretboardSpan; c++) {
      const f = from + c;
      cells.push(`<button type="button" class="fb-cell${fret === f ? " on" : ""}"
         data-str="${idx}" data-fret="${f}"></button>`);
    }
    rows.push(`<div class="fb-row"><span class="fb-name">${
      escapeHTML(strings[row])}</span>${cells.join("")}</div>`);
  }
  // The fret numbers along the bottom, so a shape up the neck says where.
  const foot = ['<div class="fb-row fb-feet"><span class="fb-name"></span>',
                '<span class="fb-open"></span><span class="fb-mute"></span>'];
  for (let c = 1; c <= fretboardSpan; c++) {
    foot.push(`<span class="fb-cell">${from + c}</span>`);
  }
  foot.push("</div>");
  grid.innerHTML = rows.join("") + foot.join("");

  $$("#fretboard-grid button").forEach((b) => {
    b.onclick = () => {
      const idx = Number(b.dataset.str);
      const was = chordShape[idx];
      const f = b.dataset.fret === "x" ? null : Number(b.dataset.fret);
      // Clicking what is already there takes it off, so a finger put down
      // by mistake comes up again with a second click rather than needing
      // the string muted and un-muted.
      chordShape[idx] = (was === f) ? null : f;
      showShapeText();
      drawFretboard(strings, tabAt);
      nameShape(tabAt);
    };
  });
}

// nameShape asks what the shape is called and shows it.
//
// Asked of the program rather than worked out here, because the program
// already knows: the same naming the analysis window uses, so the builder
// and the analysis cannot disagree about what a shape is.
async function nameShape(tabAt) {
  const label = $("#fretboard-name");
  const frets = shapeText();
  if (!chordShape || chordShape.every((f) => f === null)) {
    label.textContent = "\u00a0";
    return;
  }
  const p = new URLSearchParams({
    part: String(tabAt), measure: String(state.selection?.measure ?? 0),
    frets, preview: "1",
  });
  const res = await fetch("/api/fretchord?" + p, { method: "POST" });
  if (!res.ok) {
    label.textContent = (await res.text()).trim();
    return;
  }
  const d = await res.json();
  label.textContent = d.name
    ? `${d.name} — ${d.notes.join(" ")}`
    : `No name for it — ${d.notes.join(" ")}`;
}

// writeFretChord puts the shape into the music at the cursor.
async function writeFretChord(part) {
  const sel = state.selection;
  if (!sel) {
    status("Click the bar to put it in first");
    return;
  }
  const p = new URLSearchParams({
    part: String(sel.part), measure: String(sel.measure), at: String(sel.at),
    frets: shapeText(), dur: state.tool.duration,
  });
  withVoice(p, sel.voice);
  if (state.tool.dots) p.set("dots", String(state.tool.dots));
  const res = await fetch("/api/fretchord?" + p, { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not write it: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  // The caret goes past what was written, into whichever bar it landed in,
  // the way a single fret does.
  sel.measure = d.measure ?? sel.measure;
  sel.at = (d.at ?? 0) + 1;
  sel.ref = null;
  sel.wrote = true;
  state.multi = [];
  state.anchor = null;
  state.focus = null;
  await refreshScore();
  carryCaretOn(sel);
  markSelection();
  scrollSelectionIntoView();
  status(d.name ? "Wrote " + d.name : "Wrote the chord");
}

// tabDialog chooses the tuning a staff is written in, or takes the tab
// away.
//
// A tablature is a tuning and nothing else: the same 3 on the same line is
// a G on a guitar and a C on a ukulele, so there is no such thing as a tab
// staff without one and the question cannot be skipped.
async function tabDialog() {
  const part = state.selection?.part ?? 0;
  const staff = state.info?.parts?.[part];
  const tunings = await (await fetch("/api/tunings")).json();

  const options = [{ value: "off", label: "a staff of pitches" }].concat(
    tunings.map((t) => ({
      value: t.name,
      // The strings, because that is what tells two tunings apart, and
      // somebody choosing between drop D and DADGAD is choosing by them.
      label: `${t.name} — ${t.strings.join(" ")}`,
    })));

  const now = staff?.tab?.tuning;
  const v = await ask({
    title: staff ? `${staff.name} as tablature` : "Tablature",
    label: "Written as",
    value: now && now !== "custom" ? now : "guitar",
    note: "The notes keep their pitches either way — a tab is how the " +
          "music is written, not what it is. Type a fret number to write " +
          "a note on the line the cursor is on.",
    search: true,
    options,
  });
  if (v === null) return;

  const res = await fetch(`/api/staff?part=${part}&tab=${encodeURIComponent(v)}`,
                          { method: "POST" });
  if (!res.ok) {
    tellRefusal((await res.text()).trim());
    return;
  }
  await refreshScore();
  status(v === "off" ? "Written on a staff of pitches" : "Written as " + v);
}

// moveToString moves the selected note a string along the neck, keeping
// what it sounds.
//
// The same pitch is in several places and they do not finger alike: the
// open B string and the fourth fret of the G are the same note and a
// different thing to play. Which one the music wants is a decision, and
// this is where it is made.
async function moveToString(dir) {
  const sel = state.selection;
  if (!sel || sel.index == null) {
    status("Pick a note first");
    return;
  }
  if (!isTabStaff(sel.part)) {
    status("That staff is not written as tablature");
    return;
  }
  const p = new URLSearchParams({
    part: String(sel.part), measure: String(sel.measure),
    at: String(sel.index), move: dir,
  });
  withVoice(p, sel.voice);
  const res = await fetch("/api/restring?" + p, { method: "POST" });
  if (!res.ok) {
    tellRefusal((await res.text()).trim());
    return;
  }
  const d = await res.json();
  await refreshScore();
  status(`String ${d.string}, fret ${d.fret}`);
}

// typing holds the fret being typed, while it is being typed.
//
// Frets run past nine and are typed a digit at a time, so "1" then "2" is
// the twelfth fret and not the first followed by the second. The only
// thing that can tell them apart is whether the player is still typing,
// which is what this remembers: a digit arriving soon after another, on
// the same note, extends it instead of starting a new one.
let fretTyping = null;
const fretTypingWindow = 900;

// typeFret writes the digit the player typed onto the line the cursor is
// on.
async function typeFret(digit) {
  const sel = state.selection;
  if (!sel) return false;
  const str = stringAtCursor(sel);
  if (!str) return false;

  const now = Date.now();
  const extending = fretTyping &&
    now - fretTyping.at < fretTypingWindow &&
    fretTyping.part === sel.part && fretTyping.measure === sel.measure &&
    fretTyping.string === str;

  const fret = extending ? fretTyping.fret * 10 + digit : digit;
  const p = new URLSearchParams({
    part: String(sel.part), measure: String(sel.measure),
    string: String(str), fret: String(fret), dur: state.tool.duration,
  });
  if (state.tool.dots) p.set("dots", String(state.tool.dots));
  if (extending) {
    p.set("at", String(fretTyping.index));
    p.set("replace", "1");
  } else {
    // At the caret, the way a note typed on a staff of pitches goes in
    // at the caret. Appending to the end of the bar instead meant the
    // caret said nothing about where the next fret would land, so there
    // was no way to put one in between two others.
    p.set("at", String(sel.at));
  }
  // The line being written, the same as a note typed on a staff of pitches.
  withVoice(p);
  const res = await fetch("/api/fret?" + p, { method: "POST" });
  if (!res.ok) {
    // A two-digit fret that does not exist is almost always a first digit
    // the player has finished with — "1" then "5" on a twelve-fret neck —
    // so the second digit starts again rather than being refused.
    if (extending) {
      fretTyping = null;
      return typeFret(digit);
    }
    status((await res.text()).trim());
    return true;
  }
  const d = await res.json();
  // Where it actually landed, which is not always the bar it was aimed
  // at: a bar with no room left in it passes the note to the next one.
  const landed = d.measure == null ? sel.measure : d.measure;
  fretTyping = {
    at: now, part: sel.part, measure: landed,
    string: str, fret, index: d.at,
  };

  // The caret goes past what was just written, the way it does when a
  // note is typed on a staff of pitches.
  //
  // It used to stay where it was, so the next digit landed on top of the
  // last one and the only way to write a second fret was to move the
  // caret by hand first. A second digit arriving while the player is
  // still typing is the one case that means the note already written —
  // that is the twelfth fret rather than a first and a second — and it
  // has its own index to aim at, so moving on does not disturb it.
  if (!extending) {
    sel.measure = landed;
    sel.at = d.at + 1;
    sel.ref = null;
    // Selected, not picked up: the arrows should move the caret from
    // string to string, not drag the note that was just written.
    sel.wrote = true;
    state.multi = [];
    state.anchor = null;
    state.focus = null;
  }
  await refreshScore();
  if (!extending) {
    // A bar with no room left in it is no place to leave the caret: the
    // next fret goes into the bar after, and that is where the caret
    // belongs. It is read after the refresh, because it asks the bar how
    // full it is and the answer it had before was one note out of date.
    carryCaretOn(sel);
  }
  markSelection();
  scrollSelectionIntoView();
  return true;
}

// stringAtCursor is which string the cursor is sitting on, counted from
// the top line of the tab down.
//
// The cursor's step is in half spaces from the bottom line, which is how
// the whole editor measures height; a tab's strings are its lines, so the
// string is which line that lands on, counted the other way about.
function stringAtCursor(sel) {
  const tab = state.info?.parts?.[sel.part]?.tab;
  if (!tab) return 0;
  const lines = tab.strings.length;
  const step = sel.step ?? 0;
  // Counted down from the top line, because that is where the engraver
  // anchors it: string one is the top line of a tab whatever the
  // instrument, and each string below it is a line — two half spaces —
  // lower. So the sum does not mention how many strings there are, and
  // that is the tell. Counting up from the bottom instead looks like the
  // same sum and is not: it puts string one on the top line only when the
  // tab happens to have as many lines as stepAt's zero is spaces above
  // the bottom, which for a six-string guitar it does not.
  //
  // What that cost: every string came out one too high, so a fret typed
  // on the line the cursor was sitting on was written on the line below
  // it, and the bottom string could not be reached at all — the step it
  // sits at came out as one string past the end of the neck.
  const fromTop = Math.round(STAFF_HEIGHT - step / 2);
  const str = 1 + fromTop;
  if (str < 1 || str > lines) return 0;
  return str;
}

// addGrandStaff adds the two staves a pianist reads, joined by a brace with
// the barlines running through — which is what makes them one instrument on
// the page rather than two next to each other.
async function addGrandStaff() {
  const at = state.info?.parts?.length ?? 0;
  for (const clef of ["treble", "bass"]) {
    const p = new URLSearchParams({ instrument: "piano", clef, name: "Piano" });
    const res = await fetch("/api/addstaff?" + p.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not add it: " + (await res.text()).trim());
      return;
    }
  }
  const g = new URLSearchParams({
    first: String(at), last: String(at + 1),
    symbol: "brace", barlines: "1", name: "Piano",
  });
  await fetch("/api/group?" + g.toString(), { method: "POST" });
  await reload();
  status("Added a grand staff");
}

// toggleStaffShown takes the staff the cursor is on out of the drawing, or
// puts it back. The music stays either way, and so does the sound.
async function toggleStaffShown() {
  const part = state.selection?.part ?? 0;
  const now = !!state.info?.parts?.[part]?.hidden;
  const res = await fetch(`/api/staff?part=${part}&hidden=${now ? 0 : 1}`,
                          { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not change it: " + (await res.text()).trim());
    return;
  }
  await reload();
  status(now ? "Staff shown" : "Staff hidden — it still plays");
}

// chordStaffDialog says whether the chord symbols of the staff under the
// cursor are its own or the piece's, printed in every part.
async function chordStaffDialog() {
  const part = state.selection?.part ?? 0;
  const p = state.info?.parts?.[part];
  if (!p) {
    status("There is no staff here");
    return;
  }
  const dlg = $("#chordstaff");
  $("#chordstaff-where").textContent = p.name || p.instrument || t("This staff.");
  $$('#chordstaff-form input[name="chordstaff"]').forEach((r) => {
    r.checked = (r.value === "1") === !!p.chordStaff;
  });
  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.returnValue = "";
    dlg.showModal();
  });
  if (answer !== "ok") {
    status("Ready");
    return;
  }
  const all = $$('#chordstaff-form input[name="chordstaff"]')
    .find((r) => r.checked)?.value === "1";
  const res = await fetch(`/api/staff?part=${part}&chordStaff=${all ? 1 : 0}`,
                          { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not change it: " + (await res.text()).trim());
    return;
  }
  await reload();
  status(all ? "Its chords are printed in every part" : "Its chords are for this staff only");
}

// chordSoundDialog says whether the chord symbols are played, on what and
// how loud. See chordplay.go.
async function chordSoundDialog() {
  const res = await fetch("/api/chordsound").catch(() => null);
  if (!res || !res.ok) {
    tellRefusal("Could not read how the chords are played");
    return;
  }
  const now = await res.json();
  const dlg = $("#chordsound");
  const play = $("#chordsound-play");
  const program = $("#chordsound-program");
  const level = $("#chordsound-level");
  const says = $("#chordsound-level-says");
  play.checked = !!now.play;
  // An instrument the list does not offer — set by a script or a later
  // version — is added to it rather than silently becoming the piano.
  if (![...program.options].some((o) => Number(o.value) === now.program)) {
    program.add(new Option(`${t("Instrument")} ${now.program}`, String(now.program)));
  }
  program.value = String(now.program);
  level.value = String(now.level);
  const show = () => {
    says.textContent = `${Math.round(Number(level.value) * 100)}%`;
    program.disabled = level.disabled = !play.checked;
  };
  level.oninput = show;
  play.onchange = show;
  show();

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.returnValue = "";
    dlg.showModal();
  });
  if (answer !== "ok") {
    status("Ready");
    return;
  }
  const p = new URLSearchParams({
    play: play.checked ? "1" : "0",
    program: program.value,
    level: level.value,
  });
  const set = await fetch("/api/chordsound?" + p, { method: "POST" });
  if (!set.ok) {
    tellRefusal("Could not change it: " + (await set.text()).trim());
    return;
  }
  await refreshScore();
  status(play.checked ? "The chord symbols are played" : "The chord symbols are silent");
}

async function showAllStaves() {
  const parts = state.info?.parts || [];
  let n = 0;
  for (let i = 0; i < parts.length; i++) {
    if (!parts[i].hidden) continue;
    await fetch(`/api/staff?part=${i}&hidden=0`, { method: "POST" });
    n++;
  }
  if (n === 0) {
    status("Every staff is already shown");
    return;
  }
  await reload();
  status(`Showing ${n} staff${n === 1 ? "" : "s"} again`);
}

async function removeStaff() {
  const parts = state.info?.parts || [];
  const part = state.selection?.part ?? 0;
  if (parts.length <= 1) {
    status("A score has to have a staff");
    return;
  }
  // Named where it has a name, and numbered where it has not: a staff
  // somebody is about to lose should be said back to them, and "staff 4" is
  // a better answer than nothing.
  const name = parts[part]?.name || `staff ${part + 1}`;
  const sure = await confirmThat({
    title: "Remove this staff?",
    note: `This takes away ${name} and the music on it. Undo brings it back.`,
    ok: "Remove",
  });
  if (!sure) return;
  const res = await fetch("/api/removestaff?part=" + part, { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not remove it: " + (await res.text()).trim());
    return;
  }
  await reload();
  status(`Removed ${name} — Undo brings it back`);
}

async function moveStaff(delta) {
  const from = state.selection?.part ?? 0;
  const to = from + delta;
  const n = state.info?.parts?.length ?? 0;
  if (to < 0 || to >= n) {
    status(delta < 0 ? "That staff is already at the top" : "Already at the bottom");
    return;
  }
  const res = await fetch(`/api/movestaff?part=${from}&to=${to}`, { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not move it: " + (await res.text()).trim());
    return;
  }
  if (state.selection) state.selection.part = to;
  await refreshScore();
  status("Staff moved");
}

// Slash notation. See internal/app/slashes.go.
//
// The bars to work on: the ones picked up, or the bars a run of notes
// picked up spans, or the bar the cursor is in.
function slashBars() {
  const sel = state.selection;
  if (!sel) return [];
  if (sel.bar) return barRuns(sel);
  if (state.multi.length) {
    const runs = new Map();
    for (const m of state.multi) {
      const r = runs.get(m.part);
      if (!r) runs.set(m.part, { part: m.part, from: m.measure, to: m.measure });
      else {
        r.from = Math.min(r.from, m.measure);
        r.to = Math.max(r.to, m.measure);
      }
    }
    return [...runs.values()];
  }
  return [{ part: sel.part, from: sel.measure, to: sel.measure }];
}

// fillWithSlashes writes a stemless slash on every beat of the bars: the
// chart's "comp here". The voice the cursor is on is the one rewritten; its
// chord symbols stay, each on the slash of its beat.
async function fillWithSlashes() {
  const runs = slashBars();
  if (!runs.length) {
    status("Click the bar first");
    return;
  }
  const voice = String(state.selection.voice || 0);
  let bars = 0;
  for (const run of runs) {
    const p = new URLSearchParams({
      part: String(run.part), measure: String(run.from), to: String(run.to), voice,
    });
    const res = await fetch("/api/slashfill?" + p.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not fill it: " + (await res.text()).trim());
      return;
    }
    bars += (await res.json().catch(() => ({}))).bars || 0;
  }
  await refreshScore();
  status(bars === 1 ? "A slash on every beat"
                    : `A slash on every beat of ${bars} bars`);
}

// toggleRhythmicSlashes turns the notes picked up into slashes that keep
// their rhythm, or back into the notes where they all are slashes already.
// A bar picked up is every note in it.
async function toggleRhythmicSlashes() {
  const sel = state.selection;
  if (!sel) {
    status("Click a note first");
    return;
  }
  const d = sel.bar
    ? await markBarNotes("notehead", { shape: "slash", toggle: "1" }, "")
    : await mark("notehead", { shape: "slash", toggle: "1" }, "");
  if (!d) return;
  status(d.shape === "slash" ? "Rhythmic slashes" : "Back to the notes");
}

// setMeasureRepeat marks the bar as a repeat of the one before it.
async function setMeasureRepeat(bars) {
  const sel = state.selection;
  if (!sel) {
    status("Click the bar first");
    return;
  }
  const p = new URLSearchParams({
    part: String(sel.part), measure: String(sel.measure), bars: String(bars),
  });
  const res = await fetch("/api/measurerepeat?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not set it: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status(bars === 0 ? "Bar written out"
                    : bars === 1 ? "Repeats the bar before"
                                 : `Repeats the ${bars} bars before`);
}

/* ---------- the playing plan ---------- */

// The playing plan is how the piece is performed, where that is more than
// reading it through: steps played one after another, each a stretch of
// bars with the staves that play in it, and the sets of staves one player
// moves freely between. What a plan is, and why it is a table and not a
// script, is in model/playplan.go.
//
// The window shows all of it at once — a row a step, a column a staff —
// because the question somebody has about a plan is "who is playing when",
// and that is a question a grid answers and a list of settings does not.

// planStaves is the staves a plan can name: the ones with music of their
// own. A tablature that mirrors the staff above it is the same notes.
//
// Two staves called the same — the two hands of a piano, two staves marked
// for one player — are numbered, so that a column can be told from its
// neighbour.
function planStaves() {
  const parts = state.info?.parts || [];
  const named = parts.map((p, i) => ({
    i,
    name: (p.name || p.instrument || `${t("Staff")} ${i + 1}`).trim(),
    instrument: p.instrument || "",
    mirror: p.mirrorOf !== undefined && p.mirrorOf !== null,
  })).filter((s) => !s.mirror);
  const count = {};
  for (const s of named) count[s.name] = (count[s.name] || 0) + 1;
  const seen = {};
  for (const s of named) {
    if (count[s.name] < 2) continue;
    seen[s.name] = (seen[s.name] || 0) + 1;
    s.name = `${s.name} ${seen[s.name]}`;
  }
  return named;
}

// planPayload is the plan as the server takes it: bars and staves counted
// from nought, sets with no choice in them left out.
function planPayload(on, steps, sets) {
  const inOrder = (set) => [...set].sort((a, b) => a - b);
  return {
    on,
    steps: steps.map((st) => ({
      name: st.name.trim(),
      first: st.first - 1,
      last: st.last - 1,
      times: st.times,
      mark: st.mark || "",
      repeats: !!st.repeats,
      silent: inOrder(st.silent),
    })),
    oneOf: sets.map(inOrder).filter((set) => set.length > 1),
  };
}

// planStepFrom is the step a new row starts as: the row above it over
// again, since the step after "the melody" is nearly always the same bars
// with different people playing; or the whole piece with everybody, where
// there is no row above.
//
// repeats is whether the repeat signs written in the bars are followed.
// The first row of a new plan follows them, so that it is the score as it
// is already played; after that a row does what the row above it does.
function planStepFrom(prev, bars, repeats) {
  if (!prev) {
    return { name: "", first: 1, last: bars, times: 1, repeats: !!repeats, silent: new Set() };
  }
  return {
    name: "", first: prev.first, last: prev.last, times: 1, repeats: prev.repeats,
    mark: prev.mark || "", silent: new Set(prev.silent),
  };
}

// planForm reads a form called out by its rehearsal marks — "A-B-B-A-C",
// "a b b a c", "Verse, Chorus, Verse" — as the marks it names, in order.
//
// marks is the score's own, each with the bars it heads. A name is taken
// whatever its case; one the score has not got is handed back in unknown,
// so that the window can say which and what there is to choose from.
// Dashes, commas, arrows and bars between the names all mean "then"; so
// does a space, unless the words either side of it are together the name
// of a mark, as "Verse 2" is.
function planForm(text, marks) {
  const find = (name) => {
    const want = name.trim().toLowerCase();
    return marks.find((m) => m.name === name.trim())
      || marks.find((m) => m.name.toLowerCase() === want) || null;
  };
  const out = { marks: [], unknown: [] };
  for (const piece of String(text || "").split(/[-–—,;>→|/]+/)) {
    const said = piece.trim();
    if (!said) continue;
    const whole = find(said);
    if (whole) {
      out.marks.push(whole);
      continue;
    }
    for (const word of said.split(/\s+/)) {
      const m = find(word);
      if (m) out.marks.push(m);
      else out.unknown.push(word);
    }
  }
  return out;
}

// planFormOf is the form a plan's steps spell, where every one of them
// plays from a mark, and nothing where one does not: "A-B-B-A-C".
function planFormOf(steps) {
  if (!steps.length || steps.some((st) => !st.mark)) return "";
  return steps.map((st) => st.mark).join("-");
}

// planLength is how long a performance lasts, in words a person counts in.
function planLength(seconds) {
  const s = Math.round(seconds);
  if (s < 60) return `${s} s`;
  return `${Math.floor(s / 60)} min ${String(s % 60).padStart(2, "0")}`;
}

// planWithin holds a number typed into the plan to what it can be.
function planWithin(v, lo, hi, otherwise) {
  const n = Math.round(Number(v));
  if (!Number.isFinite(n)) return otherwise;
  return Math.min(hi, Math.max(lo, n));
}

async function playPlanDialog() {
  const res = await fetch("/api/plan").catch(() => null);
  if (!res || !res.ok) {
    tellRefusal("Could not read the playing plan");
    return;
  }
  const now = await res.json();
  const bars = Math.max(1, now.bars || 1);
  const staves = planStaves();

  const dlg = $("#playplan");
  const on = $("#playplan-on");
  const head = $("#playplan-steps thead tr");
  const body = $("#playplan-steps tbody");
  const setsBox = $("#playplan-sets");
  const says = $("#playplan-says");

  // What is being edited, bars counted from one as they are read.
  let steps = (now.steps || []).map((st) => ({
    name: st.name || "", first: st.first + 1, last: st.last + 1,
    times: st.times || 1, repeats: !!st.repeats, mark: st.mark || "",
    silent: new Set(st.silent || []),
  }));
  const marks = now.marks || [];
  let sets = (now.oneOf || []).map((set) => new Set(set));
  // A score with no plan opens on the plan it is already played by: the
  // whole piece once, everybody playing. Something to change is easier to
  // begin from than an empty table.
  if (!steps.length) steps = [planStepFrom(null, bars, now.hasRepeats)];
  if (!sets.length) sets = [new Set()];
  on.checked = now.exists ? !!now.on : true;
  $("#playplan-remove").hidden = !now.exists;
  const began = JSON.stringify(planPayload(on.checked, steps, sets));

  const inSet = (i) => sets.some((set) => set.size > 1 && set.has(i));
  const el = (tag, cls, text) => {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined) e.textContent = text;
    return e;
  };

  // What the plan comes to, under the table while it is being filled in:
  // how many bars and how long. The core is asked, because only it knows
  // what the repeats inside a step add up to; the answer to an older
  // question is dropped when a newer one has been asked since.
  let asked = 0;
  const sayTotals = () => {
    dlg.classList.toggle("pp-off", !on.checked);
    const mine = ++asked;
    const count = `${steps.length} ${t(steps.length === 1 ? "step" : "steps")}`;
    says.textContent = count;
    fetch("/api/plan/try", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(planPayload(true, steps, sets)),
    }).then(async (res) => {
      if (mine !== asked) return;
      if (!res.ok) {
        says.textContent = (await res.text()).trim();
        return;
      }
      const d = await res.json();
      says.textContent = `${count} · ${d.played} ${t(d.played === 1 ? "bar" : "bars")}`
        + ` · ${planLength(d.seconds)}`;
    }).catch(() => {});
  };

  // What a row says about itself, where it is worth saying: a step with
  // nobody in it is a silence that is counted, which is a real thing to
  // want and also what a row looks like when every tick was taken off by
  // mistake.
  const noteOf = (st) => {
    if (staves.every((s) => st.silent.has(s.i))) return t("nobody plays — counted as silence");
    return "";
  };

  const drawHead = () => {
    head.textContent = "";
    head.append(el("th", "pp-left", t("Step")), el("th", "", t("Bars")), el("th", "", t("Times")));
    // Only where the score has a repeat in it: there is otherwise nothing
    // for the column to ask.
    if (now.hasRepeats) {
      const th = el("th", "", t("Repeats"));
      th.title = t("Ticked, the repeat signs and endings written in these bars are followed. Unticked, the bars are played straight through.");
      head.append(th);
    }
    for (const s of staves) {
      const th = el("th", "pp-staff" + (inSet(s.i) ? " pp-alt" : ""));
      const name = el("span", "", s.name);
      th.title = (s.instrument && s.instrument !== s.name ? `${s.name} — ${s.instrument}. ` : `${s.name}. `)
        + t("Click to tick it, or untick it, in every step.");
      name.onclick = () => {
        // In every step at once: off everywhere if it plays anywhere.
        const plays = steps.some((st) => !st.silent.has(s.i));
        for (const st of steps) {
          if (plays) st.silent.add(s.i);
          else st.silent.delete(s.i);
        }
        drawRows();
      };
      th.append(name);
      head.append(th);
    }
    head.append(el("th"), el("th"));
  };

  const drawRows = () => {
    body.textContent = "";
    steps.forEach((st, k) => {
      const tr = el("tr");
      const note = el("td", "pp-note");
      const renote = () => {
        note.textContent = noteOf(st);
        tr.classList.toggle("pp-tacet", !!note.textContent);
      };

      const name = el("input");
      name.type = "text";
      name.value = st.name;
      name.placeholder = `${t("Step")} ${k + 1}`;
      name.setAttribute("aria-label", t("What this step is called"));
      name.oninput = () => { st.name = name.value; };
      const left = el("td", "pp-left");
      left.append(name);

      const num = (value, label, set) => {
        const box = el("input");
        box.type = "number";
        box.value = String(value);
        box.min = "1";
        box.setAttribute("aria-label", label);
        box.onchange = () => { box.value = String(set(box.value)); sayTotals(); };
        return box;
      };
      const first = num(st.first, t("First bar"), (v) => {
        st.first = planWithin(v, 1, bars, st.first);
        // The end follows the beginning rather than the step being refused.
        if (st.last < st.first) { st.last = st.first; last.value = String(st.last); }
        return st.first;
      });
      const last = num(st.last, t("Last bar"), (v) => {
        st.last = planWithin(v, 1, bars, st.last);
        if (st.first > st.last) { st.first = st.last; first.value = String(st.first); }
        return st.last;
      });
      first.max = last.max = String(bars);
      const range = el("td");
      // From a rehearsal mark, where the score has any: the step is then
      // that mark's bars, shown and not typed.
      const fromMark = () => {
        const m = marks.find((x) => x.name === st.mark);
        if (!m) st.mark = "";
        first.disabled = last.disabled = !!m;
        if (m) {
          st.first = m.first + 1;
          st.last = m.last + 1;
          first.value = String(st.first);
          last.value = String(st.last);
        }
        name.placeholder = m ? m.name : `${t("Step")} ${k + 1}`;
      };
      if (marks.length) {
        const from = el("select");
        from.className = "pp-from";
        from.setAttribute("aria-label", t("Which bars: typed, or from a rehearsal mark"));
        from.add(new Option(t("bars"), ""));
        for (const m of marks) from.add(new Option(m.name, m.name));
        from.value = marks.some((m) => m.name === st.mark) ? st.mark : "";
        from.onchange = () => { st.mark = from.value; fromMark(); sayTotals(); };
        range.append(from);
      }
      range.append(first, " – ", last);
      fromMark();

      const times = num(st.times, t("How many times it is played"),
        (v) => (st.times = planWithin(v, 1, 99, st.times)));
      times.max = "99";
      const count = el("td");
      count.append(times);

      tr.append(left, range, count);
      if (now.hasRepeats) {
        const td = el("td");
        const box = el("input");
        box.type = "checkbox";
        box.className = "pp-repeats";
        box.checked = !!st.repeats;
        box.setAttribute("aria-label", t("Follow the repeats written in these bars"));
        box.title = t("Ticked, the repeat signs and endings written in these bars are followed. Unticked, the bars are played straight through.");
        box.onchange = () => { st.repeats = box.checked; sayTotals(); };
        td.append(box);
        tr.append(td);
      }
      for (const s of staves) {
        const td = el("td", inSet(s.i) ? "pp-alt" : "");
        const box = el("input");
        box.type = "checkbox";
        box.checked = !st.silent.has(s.i);
        box.dataset.staff = String(s.i);
        box.setAttribute("aria-label", s.name);
        box.title = s.name;
        box.onchange = () => {
          if (box.checked) st.silent.delete(s.i);
          else st.silent.add(s.i);
          renote();
        };
        td.append(box);
        tr.append(td);
      }

      const tools = el("td", "pp-tools");
      const tool = (text, label, able, act) => {
        const b = el("button", "", text);
        b.type = "button";
        b.title = label;
        b.setAttribute("aria-label", label);
        b.disabled = !able;
        b.onclick = () => { act(); drawRows(); };
        tools.append(b);
      };
      tool("↑", t("Play this step earlier"), k > 0, () => {
        [steps[k - 1], steps[k]] = [steps[k], steps[k - 1]];
      });
      tool("↓", t("Play this step later"), k + 1 < steps.length, () => {
        [steps[k + 1], steps[k]] = [steps[k], steps[k + 1]];
      });
      tool("✕", t("Take this step out"), steps.length > 1, () => { steps.splice(k, 1); });

      renote();
      tr.append(note, tools);
      body.append(tr);
    });
    sayTotals();
  };

  const drawSets = () => {
    setsBox.textContent = "";
    sets.forEach((set, k) => {
      const row = el("div", "pp-set");
      row.append(el("span", "small", t("One of:")));
      for (const s of staves) {
        const label = el("label");
        const box = el("input");
        box.type = "checkbox";
        box.checked = set.has(s.i);
        box.dataset.staff = String(s.i);
        box.onchange = () => {
          // A staff belongs to one player.
          for (const other of sets) other.delete(s.i);
          if (box.checked) set.add(s.i);
          drawHead();
          drawRows();
          drawSets();
        };
        label.append(box, " " + s.name);
        row.append(label);
      }
      if (sets.length > 1) {
        const gone = el("button", "", t("Remove"));
        gone.type = "button";
        gone.onclick = () => {
          sets.splice(k, 1);
          drawHead();
          drawRows();
          drawSets();
        };
        row.append(gone);
      }
      setsBox.append(row);
    });
  };

  $("#playplan-add").onclick = () => {
    steps.push(planStepFrom(steps[steps.length - 1], bars, now.hasRepeats));
    drawRows();
    // The new row is what is about to be filled in.
    const rows = body.querySelectorAll("tr");
    const made = rows[rows.length - 1];
    made?.scrollIntoView({ block: "nearest" });
    made?.querySelector("input[type=text]")?.focus();
  };
  $("#playplan-addset").onclick = () => {
    sets.push(new Set());
    drawSets();
  };

  // The form, called out by its rehearsal marks.
  const formRow = $("#playplan-form-row");
  const formText = $("#playplan-formtext");
  const formSays = $("#playplan-marks");
  const marksSaid = () => `${t("The score has")} ${marks.map((m) => m.name).join(", ")}`;
  formRow.hidden = !marks.length;
  formText.value = planFormOf(steps);
  formSays.textContent = marks.length ? marksSaid() : "";
  formSays.classList.remove("pp-wrong");
  const makeForm = () => {
    const read = planForm(formText.value, marks);
    const wrong = read.unknown.length > 0;
    formSays.classList.toggle("pp-wrong", wrong);
    if (wrong) {
      formSays.textContent = `${t("There is no rehearsal mark")} ${read.unknown.join(", ")}. ${marksSaid()}.`;
      return;
    }
    formSays.textContent = marksSaid();
    if (!read.marks.length) return;
    // Who plays in a section already in the plan is kept: making the form
    // again to add a chorus should not tick the horns back into the solo.
    const was = new Map();
    for (const st of steps) if (st.mark && !was.has(st.mark)) was.set(st.mark, st);
    steps = read.marks.map((m) => {
      const old = was.get(m.name);
      return {
        name: "", mark: m.name, first: m.first + 1, last: m.last + 1, times: 1,
        repeats: old ? old.repeats : false,
        silent: new Set(old ? old.silent : []),
      };
    });
    drawRows();
  };
  $("#playplan-formgo").onclick = makeForm;
  // Enter in a window presses OK, and here it means "make these steps".
  formText.onkeydown = (e) => {
    if (e.key !== "Enter") return;
    e.preventDefault();
    makeForm();
  };
  on.onchange = sayTotals;

  drawHead();
  drawRows();
  drawSets();

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.returnValue = "";
    dlg.showModal();
  });

  let sent;
  if (answer === "remove" && now.exists) {
    sent = { on: false, steps: [], oneOf: [] };
  } else if (answer === "ok") {
    sent = planPayload(on.checked, steps, sets);
    // Nothing touched: a score that had no plan still has none, rather
    // than one that says what the score already did.
    if (JSON.stringify(sent) === began) sent = null;
  }
  if (!sent) {
    status("Ready");
    return;
  }
  const set = await fetch("/api/plan", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(sent),
  }).catch(() => null);
  if (!set || !set.ok) {
    tellRefusal("Could not keep the plan: " + (set ? (await set.text()).trim() : ""));
    return;
  }
  const kept = await set.json();
  await refreshScore();
  if (!kept.exists) {
    status(t("The playing plan is gone — the score plays as written"));
  } else if (!kept.on) {
    status(t("The plan is kept, and the score plays as written until it is switched on"));
  } else {
    status(`${t("The score is played by its plan")}: ${kept.steps.length} `
      + `${t(kept.steps.length === 1 ? "step" : "steps")}, ${kept.played} `
      + `${t(kept.played === 1 ? "bar" : "bars")}`);
  }
}

// planFollow switches the plan on or off, which is what the tick in the
// Play menu is. A score with no plan has nothing to switch, so the entry
// opens the window that makes one.
async function planFollow() {
  const plan = state.info?.plan;
  if (!plan) {
    await playPlanDialog();
    return;
  }
  const res = await fetch(`/api/plan?on=${plan.on ? 0 : 1}`, { method: "POST" }).catch(() => null);
  if (!res || !res.ok) {
    tellRefusal("Could not change it: " + (res ? (await res.text()).trim() : ""));
    return;
  }
  await refreshScore();
  status(plan.on
    ? t("The score plays as written")
    : t("The score follows its playing plan"));
}

// markPlanTick shows in the Play menu whether the plan is being followed.
function markPlanTick() {
  const k = $("#plan-tick");
  if (k) k.textContent = state.info?.plan?.on ? "✓" : "";
}

// shufflePlan asks for a new reading of the plan's free choices, where it
// has any: which of a player's staves is heard in which bar. Asked when
// Play is pressed, so that one playing is not the next.
//
// The performance in hand was the old reading, so it is let go. The sound
// and the cursor are both worked out after this, from the same reading.
async function shufflePlan() {
  if (!state.info?.plan?.varies) return;
  const res = await fetch("/api/plan/shuffle", { method: "POST" }).catch(() => null);
  if (res && res.ok) state.playback = null;
}
