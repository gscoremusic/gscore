/*
 * gscore - a musical score editor
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * The editor front end: menus, toolbox, the engraved score, and playback.
 * The score is drawn by the Go engraver and arrives as SVG, so what runs here
 * only has to present it, scroll it and make a noise.
 *
 * This is the first piece of it. The editor is one program in one scope,
 * divided by subject into this file and the app-*.js files beside it, which
 * index.html loads straight after this one and in a fixed order:
 *
 *   app-score.js         the score on the screen: fetching it, drawing a long one a screenful at a time, and the names and buttons at the ends of the staves
 *   app-soundfont.js     playing through a soundfont
 *   app-parts.js         the files opened before, the parts of a score, and the scripts in the plugins folder
 *   app-record.js        the instruments kept in the page, and recording: audio and video
 *   app-editing.js       editing: writing notes and marks, selections, and the paper
 *   app-pianoentry.js    playing the music in, and the typing keyboard as a piano
 *   app-symbols.js       drawing a symbol
 *   app-review.js        marking bars while checking a score, and the assistant
 *   app-versions.js      the versions a file keeps of its score: saving with a note, and looking back
 *   app-layout.js        finding words and changing them, where the lines of music end, and how the bars are numbered
 *   app-engraving.js     the engraving window and its pictures, and the flute's fingerings
 *   app-transpose.js     transposing
 *   app-richtext.js      the header's rich text
 *   app-staves.js        staves, score setup, tablature and the chord builder
 *   app-open.js          the key signature picker, printing, opening a file, pictures of pages and passwords
 *   app-playback.js      playback: the piano that shows what is played, the voices, the metronome, full screen
 *   app-keyboard.js      saying that it is working, the keyboard and its bindings, moving, copying and pasting, movements
 *   app-player.js        player mode, and the page as it is embedded
 *   app-analysis.js      the analysis windows: harmonics, range, keys, shape, voice leading, spacing, rhythm, melody
 *   app-typing.js        typing music in
 *   app-console.js       the script console
 *   app-find.js          finding a command: Help ▸ Find a command…
 *   app-listen.js        listening, and the editor starting
 *
 * They are plain scripts and not modules: everything declared at the top of
 * any of them is known to all of them, as it was when this was one file.
 * Two things follow. A piece may use, as it loads, only what an earlier
 * piece declares — inside a function anything goes, since nothing runs
 * until the last piece has been read. And the editor is started in one
 * place, at the end of the last piece: see app-listen.js.
 */

const $ = (sel) => document.querySelector(sel);

/* ---------- one tab of several ---------- */

// tabSession is the score this page is about, where it is one of several the
// server has open: each tab is this editor in a frame, given its score's
// session in the address. Empty for the first score, which is the server's
// default session and is talked to by naming none. See tabs.js.
const tabSession = new URLSearchParams(location.search).get("session") || "";

// tabsHost is the page holding the tabs, where this is one of them, and
// null where it is not: a browser tab of its own, an embedded score, the
// site build.
const tabsHost = (() => {
  try {
    return window.parent !== window && window.parent.gscoreTabs ? window.parent.gscoreTabs : null;
  } catch (_) {
    return null; // a frame on somebody else's page, which is not ours to read
  }
})();

// withSession names this page's score in a request to the server.
function withSession(path) {
  if (!tabSession) return path;
  const u = new URL(path, location.origin);
  if (!u.searchParams.has("session")) u.searchParams.set("session", tabSession);
  return u.pathname + u.search;
}

// Every request the editor makes goes to its own score. All of them go
// through fetch, so naming the session there is naming it everywhere, and a
// request written tomorrow cannot forget to.
//
// Every request to this server, not only those under /api/: the drawing is
// /score.svg, and with only /api/ named a new tab drew the score of the
// first one over its own. A file that is the same for every score ignores
// the name.
if (tabSession) {
  const fetchFromTheServer = window.fetch.bind(window);
  window.fetch = (input, init) => {
    if (typeof input === "string" && input.startsWith("/") && !input.startsWith("//")) {
      input = withSession(input);
    } else if (input instanceof URL && input.origin === location.origin) {
      input = new URL(withSession(input.pathname + input.search), location.origin);
    }
    return fetchFromTheServer(input, init);
  };
}

// startingTab is set while a tab opened for a command is running it, so
// that the command runs here rather than asking for yet another tab.
let startingTab = false;
// choosingInThePage is set once the browser's own file picker has been
// shown, whose answer comes after the command that showed it has finished.
let choosingInThePage = false;

// bringsAScore is a command that puts a score in front of the person: a new
// one, or one read from somewhere. Each goes to a tab of its own unless the
// tab it was asked in is the empty score gscore opened on. See tabs.js.
//
// Not the log of what an import could not read, whose name begins as the
// imports' do: that is about the score in this tab, and sent to a tab of
// its own it showed an empty score's empty log.
function bringsAScore(name) {
  if (name === "import-log") return false;
  return name === "new" || name === "open" || name.startsWith("open-recent-") ||
    name.startsWith("open-path:") || name.startsWith("import-");
}

// postToApplication sends one of the Mac application's messages: through
// the tabs where there are some, so that only the score in front is heard.
function postToApplication(message) {
  if (tabsHost) {
    tabsHost.native(window, message);
    return;
  }
  try {
    window.webkit?.messageHandlers?.gscore?.postMessage(message);
  } catch (_) {
    /* not inside the application */
  }
}

// nativeApplication and nativePrinting say whether the Mac application is
// around this page. It says so to the page it loads, which is the tabs
// where there are some.
const nativeApplication = () => !!(window.gscoreNativeMenu || tabsHost?.nativeMenu);
const nativePrinting = () => !!(window.gscoreNativePrint || tabsHost?.nativePrint) &&
  !!(tabsHost || window.webkit?.messageHandlers?.gscore);

// importLog holds the lines the importer could not read, for the log window.
let importLog = [];

const $$ = (sel) => Array.from(document.querySelectorAll(sel));

// setupFolds makes the sections of the panel on the right that carry
// data-fold open and close by their titles, the way the palette's do, and
// remembers each one's way in this browser. How a section starts, before
// anybody has touched it, is said in the markup: folded or not.
function setupFolds() {
  for (const box of $$("[data-fold]")) {
    try {
      const saved = localStorage.getItem("pal:" + box.dataset.fold);
      if (saved !== null) box.classList.toggle("closed", saved === "0");
    } catch (_) {
      /* a private window may refuse; the markup's way stands */
    }
    const head = box.querySelector(".pal-head");
    head?.addEventListener("click", () => setFolded(box, !box.classList.contains("closed"), true));
  }
}

// setFolded folds a section or opens it, and remembers that when it was
// somebody's choice rather than the program's.
function setFolded(box, folded, remember = false) {
  box.classList.toggle("closed", folded);
  box.querySelector(".pal-head")?.setAttribute("aria-expanded", String(!folded));
  if (!remember) return;
  try {
    localStorage.setItem("pal:" + box.dataset.fold, folded ? "0" : "1");
  } catch (_) {
    /* still folds, only not remembered */
  }
}

// currentSVG is the drawing being worked on.
//
// When a whole book is on screen the canvas holds one drawing per tune, and
// asking for "#canvas svg" hands back the first of them whatever is selected.
// Everything that places a cursor, highlights a note or measures a click has
// to ask for the right one.
function currentSVG() {
  if (state.showAll) {
    const d = $(`#canvas .tune[data-tune="${state.info?.current ?? 0}"] svg`);
    if (d) return d;
  }
  return $("#canvas svg");
}

const state = {
  zoom: 8,
  // Embedded in a page as a player rather than opened as the editor.
  // See applyPlayerMode.
  player: false,
  // How big the interface is drawn, where one is the size it was designed
  // at. Read from the settings at boot; see applyUIScale.
  uiScale: 1,
  // How far behind the audio clock the sound reaches the ears, in
  // milliseconds, where the browser will not say and somebody has measured
  // it for their own headphones. Read from the settings at boot; see
  // outputLag.
  playLag: 0,
  // Whether a note is sounded as it is written. Read from the settings at
  // boot; see soundAsWritten.
  entrySound: true,
  // Whether work an earlier run left unsaved is offered back at start-up.
  offerRecovery: true,
  // Whether a saved .gscore keeps its versions. Read from the settings at
  // boot; see app-versions.js.
  scoreHistory: true,
  // The continuous strip is gscore's own view and stays the default: the
  // program called itself non-page-oriented, and the strip is what makes it
  // good to edit in. Pagination is for printing.
  mode: "strip",
  info: null,
  playing: false,
  // What is selected.
  selection: null,
  // Whether a click on the staff writes a note or picks one up.
  //
  // Off, which is to say the mouse points and the keyboard writes. A click
  // means "this one" — the thing everybody expects a click to mean, and the
  // thing you do far more often than writing. Notes are typed, which is
  // faster than clicking them in anyway once the cursor is where you want
  // it.
  //
  // Writing with the mouse used to be the only way round: a click wrote a
  // note and shift-click was the only way to pick one up, so selecting —
  // the commonest thing anybody does — needed two hands. Insert ▸ Write
  // with the mouse turns it back on for anyone who prefers it, and shift
  // still selects while it is on.
  mouseWrites: false,
  // Whether the letters are a piano keyboard rather than commands. Off, and
  // not remembered between sessions: a mode that has taken every letter in
  // the alphabet is one somebody wants to have switched on themselves, and
  // not to find already on in the morning. See setPiano.
  piano: false,
  // Whether a to g write notes by name rather than being commands. Off and
  // not remembered, for the same reason as the piano. See setLetters.
  letters: false,
  // Whether a click sounds on every beat while the music plays. Off until
  // somebody asks for it: nobody presses Play expecting a metronome.
  // Remembered between sessions, like the mouse. See setMetronome.
  metronome: false,
  // Whether the noteheads are coloured by what note they are. Kept on the
  // server, because the printed page is drawn there too; this is a copy for
  // the tick in the menu. See noteColoursDialog.
  colourNotes: false,
  // How a file of several movements is opened: "ask", "tabs" or "together".
  movementsOpen: "ask",

  hits: [],
  // The performance, kept until the music changes. See playbackData.
  playback: null,
  // How big the engraved score is, in staff spaces, and how it is cut into
  // pieces — null when the whole of it goes in the page at once. See
  // tilePlan.
  size: null,
  tiles: null,
  tool: { duration: "quarter", dots: 0, accidental: "none", rest: false, drum: null },
  // Which line of the staff is being written, counted from zero.
  //
  // A staff can carry more than one independent line, and the two are
  // written across each other rather than after each other — so a click on
  // the staff cannot say which of them it means and the line has to be
  // chosen beforehand. Zero is the only line most music has.
  //
  // It is reset to the first line whenever a note already written is picked
  // up, so that the pen follows the music rather than staying where it was
  // last put: clicking a note of the upper voice and typing writes in the
  // upper voice, which is the only thing that could be meant.
  voice: 0,
  // The kit, once fetched. A score without a drum staff never asks for it.
  kit: null,
  // A file may hold many scores; showAll puts the whole book on screen at
  // once rather than one tune at a time. It is decided when a file is opened:
  // opening a book should show the book.
  showAll: false,
  showAllDecided: false,
  // Everything a dragged selection picked up, as staff:measure:index.
  multi: [],
  // The bars marked while the score is being checked, as the server reports
  // them with the bars' positions, and whether and in what colours they are
  // tinted. See setReview.
  reviews: [],
  review: { show: true, colours: { good: "#2e9e44", check: "#f08c00", fix: "#d6332e" } },
  // Where a shift-click measures from: the last note picked up on its own.
  anchor: null,
  // Player mode: nothing edits, and playing may go round again at the end.
  readOnly: false,
  loop: false,
  // Where playing was paused, in seconds of the score's own time, or null
  // for "not paused". Playing again carries on from here.
  pausedAt: null,
  // And what was selected at the time, so that picking a different note
  // while paused can be told from not having touched anything.
  pausedSel: "",
  // Drawing options that belong to the view rather than to the file.
  // Measure numbers are on: the engraver's DefaultOptions says so, and this
  // has to say the same thing or the tick beside "Bar numbers" in the
  // View menu starts out contradicting the page.
  // What the drawing shows. The metronome marking starts on, which is
  // what DefaultOptions does on the other side — a tick that starts out
  // lying is worse than no tick.
  // The beat marks start off: they are an aid to reading rather than
  // notation, and a score nobody asked to have marked up should open
  // looking like the score.
  view: { names: false, numbers: true, multirest: false, tempomark: true,
          beatmarks: false, concert: false },
  // Whether a bar that is too long has its last notes moved along. Read from
  // the server at startup, because it is remembered between sessions.
  trackBarlines: true,
  // The two ends of a selection being grown from the keyboard: the one that
  // stays put and the one the arrows move.
  anchor: null,
  focus: null,
  // Whether a saved .gscore carries a PDF of itself in front of the music.
  //
  // It does by default: renamed .pdf the same file opens in anything that
  // reads one, which is most of what somebody might send it to. The cost is
  // the size — the engraving is far larger than the music — so it can be
  // turned off.
  // Where each measure's closing barline was drawn, so one can be clicked.
  barlines: [],
  // Where each arrow of the beat marks was drawn, likewise: a click on one
  // changes how far down the system the beats are shown.
  beats: [],
  // The clef, key and meter at the head of each system, likewise.
  headers: [],
  // The band over each bar, which is how a whole bar is picked up.
  strips: [],
};

/* ---------- toolbox ---------- */

// hint says what the pointer is over, and unhint puts back whatever the
// status line was saying before.
//
// A name shown while the pointer rests on a button is the cheapest
// documentation there is: forty small pictures in a grid are forty things
// to guess at otherwise, and a tooltip is a second late and in the way.
let hintWas = null;

function hint(text) {
  const bar = document.getElementById("status");
  if (!bar) return;
  if (hintWas === null) hintWas = bar.textContent;
  bar.textContent = text;
}

function unhint() {
  const bar = document.getElementById("status");
  if (!bar || hintWas === null) return;
  bar.textContent = hintWas;
  hintWas = null;
}


// The palette lives in palette.js, which holds what is in it. This is what
// happens when one is clicked.
async function paletteAction(item) {
  // A button that writes something, kept for Repeat. The ones named for a
  // menu entry are kept by that entry, and a pen is a choice, not an edit.
  if (!item.action && item.tool === undefined && item.drum === undefined) {
    rememberAction(t(item.label), () => paletteAction(item));
  }
  // A mark picked up by clicking it on the page, and then an articulation
  // chosen from the palette: that is asking for this mark to be written
  // there instead — which, when it is the same mark, means move it to the
  // side the palette's own Above and Below say.
  if (item.apply === "articulation" && state.selection?.articulation &&
      !state.multi.length) {
    const was = state.selection.articulation;
    if (item.value === was.mark) {
      await mark("articulation",
        { articulation: was.mark, placement: was.above ? "below" : "above",
          ...pickedHead() },
        `${t(item.label)} moved ${was.above ? "under" : "over"} the note`);
      return;
    }
  }

  // Which line of the staff the pen writes on. Nothing is written now:
  // it is a choice about what happens next, like a note value.
  if (item.voice !== undefined) {
    await chooseVoice(item.voice);
    return;
  }

  if (item.tool) {
    switch (item.tool) {
      case "rest":
        state.tool.rest = true;
        if (item.dur) state.tool.duration = item.dur;
        if (item.dur && heldForChanging()) {
          await setSelectionDuration(item.dur, item.label);
        }
        break;
      case "acc":
        // An accidental means two things depending on what is in front of
        // you. With a note selected it belongs to that note and is written
        // on it now, and nothing is left held: the click was asked to change
        // one note and changing one note is all of it. Arming the pen as
        // well wrote a natural on every note that followed, and the button
        // that said so was never lit.
        //
        // With a rest picked up it is neither. A rest has no notehead to
        // put a sign on, so writing it there fails — "there is no note in
        // the selection" — and because the click was spent on failing, the
        // pen was not armed either. Clicking a bar of rest and reaching for
        // a sharp is somebody about to write a sharpened note into that
        // bar, and the answer they got was that they could not write
        // anything at all.
        if (hasSelection() && pickedUpIsPitched()) {
          await setAccidental(item.acc, item.label);
          markTools();
          return;
        }
        // With nothing selected it is a decision about the next note, the
        // way the palette's other tools are — and only about the next one.
        state.tool.accidental = item.acc;
        markTools();
        status(item.label + " — on the next note written");
        return;
      default:
        state.tool.rest = false;
        state.tool.duration = item.tool;
        // A note value means two things depending on what is in front of
        // you, exactly as an accidental does. With nothing selected it is a
        // decision about the next note; with notes picked up it is those
        // notes that are meant — somebody who has selected four sixteenths
        // and clicked the thirty-second is not choosing a pen, they are
        // telling you the four notes are wrong.
        //
        // The note just written is the exception, and it is the common
        // case while typing: the value clicked then is for the note about
        // to be written, not for the one behind the cursor. See
        // heldForChanging.
        if (heldForChanging()) {
          await setSelectionDuration(item.tool, item.label);
        }
    }
    markTools();
    status(item.label);
    return;
  }

  if (item.apply === "dot") {
    // The same dot the full stop types: with something picked up it dots
    // that, and with nothing picked up it belongs to the value being held
    // for the next note. The button used to do only the second of those, so
    // selecting a rest and pressing the dot changed what the next note
    // would be and left the rest alone.
    await dotSelection();
    return;
  }
  // An ending is a bracket over whole bars, so it acts on the measure the
  // cursor is in rather than on the note.
  // A drum means two things depending on what is in front of you, exactly
  // as a note value and an accidental do. With the cursor on a drum staff
  // it is that drum, there, now; with nothing to write on it is a decision
  // about the next note. It used to be only the second of those, so
  // choosing the snare and then having to go and click the staff was two
  // gestures for one note — and the second of them a click on five lines
  // that name instruments rather than pitches, which is the guessing the
  // drum list is here to replace.
  if (item.drum !== undefined) {
    state.tool.drum = item.drum;
    state.tool.rest = false;
    markPaletteTool((label) => label === item.label);
    if (state.selection && isDrumStaff(state.selection.part)) {
      await insertAtSelection(false);
      return;
    }
    // Not "click the drum staff": a click points, it does not write. What
    // is missing is a cursor on a staff that takes drums.
    status(item.label + " — put the cursor on a drum staff to write it");
    return;
  }
  if (item.ending !== undefined) {
    await setEnding(item.ending);
    return;
  }
  if (item.sign !== undefined) {
    await setJump({ sign: item.sign }, item.label);
    return;
  }
  if (item.jump !== undefined) {
    await setJump({ jump: item.jump }, item.label);
    return;
  }
  // An item that does exactly what a menu entry does, named by that entry,
  // so the palette and the menu cannot drift apart.
  if (item.action) {
    await action(item.action);
    return;
  }
  if (item.apply) {
    // A mark that covers a stretch of music needs a stretch selected. Without
    // this it was sent for a single note, where a hairpin opens and closes in
    // the same place and so draws nothing at all — the button appeared to do
    // nothing, which is worse than refusing.
    if (item.needsRange && state.multi.length < 2) {
      status(item.label +
        " covers a passage \u2014 click a note, then shift-click a later one");
      return;
    }
    await mark(item.apply, { [item.apply]: item.value }, item.label);
    return;
  }
  if (item.measure === "barline") {
    await setBarline(item.value);
    return;
  }
  // A key signature, written at the bar the cursor is in: a modulation
  // partway through, or the key of the piece where that bar is the first.
  // The palette had clefs and meters and no keys, so the one signature a
  // piece actually changes was the one with no button.
  if (item.key !== undefined) {
    await setKeyHere(item.key);
    return;
  }
  if (item.staff) {
    // A clef is the one of these that can change partway down a staff, so
    // its buttons say so and write at the bar the cursor is in; a meter
    // and an instrument belong to the staff whatever bar is picked up.
    if (item.atBar) {
      await setStaffProperty(item.staff, item.value, true);
      return;
    }
    await setStaffProperty(item.staff, item.value, false);
  }
}

// setKeyHere writes a key signature at the selection's bar.
async function setKeyHere(fifths) {
  const sel = state.selection;
  const part = sel ? sel.part : 0;
  const at = sel ? sel.measure : 0;
  const p = new URLSearchParams({ part: String(part), at: String(at) });
  if (fifths === "none") {
    if (at <= 0) {
      status("The key of the piece cannot be taken away — choose another");
      return;
    }
    p.set("remove", "1");
    p.set("fifths", "0");
  } else {
    p.set("fifths", String(fifths));
  }
  const res = await fetch("/api/setkey?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not change the key: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  if (fifths === "none") {
    status(`Key change at bar ${barNumberOf(at)} removed`);
    return;
  }
  status(at > 0
    ? `Key changed at bar ${barNumberOf(at)}`
    : "Key of the piece changed");
}

// pickDuration chooses what the next note written is worth.
//
// It is the palette's job done from the keyboard, and it says so: a value
// chosen and nothing written yet is only visible in the toolbox and the
// status line, so both are brought up to date.
//
// It turns the rest tool off. A number asks for a note; a rest of that value
// is the rest tool, or Enter, which writes one at the cursor whatever is
// held.
function pickDuration(dur, dots) {
  state.tool.duration = dur;
  state.tool.dots = dots || 0;
  state.tool.rest = false;
  markTools();
  status(durationName(dur, state.tool.dots));
}

// removeMeasure takes the bar being looked at out of the score.
//
// The bar the selection is in, or the last one where nothing is picked up,
// which is what somebody who has typed two bars too many at the end of a
// piece means. Every staff loses it: a bar is a bar across the score, and
// taking one out of a single staff would leave that staff a bar short of
// the others for the rest of the piece.
//
// A bar with music in it is worth a question first. It can be taken back —
// everything here can — but a passage that goes because somebody meant to
// press the entry above is a passage they have to notice going.
async function removeMeasure() {
  const sel = state.selection;
  const bars = state.info?.measures ?? 0;
  // Every bar picked up: a run of them, or a set picked one at a time,
  // whichever staff each was picked on — a bar is a bar across the score.
  // Only the one the cursor was in went, whatever else was picked up.
  const picked = sel && sel.bar
    ? [...new Set(selectedBars(sel).map((b) => b.measure))].sort((a, b) => a - b)
    : [];
  if (picked.length > 1) {
    await removeMeasures(picked);
    return;
  }
  const at = sel && sel.measure !== undefined && sel.measure !== null
    ? sel.measure
    : bars - 1;
  if (at < 0) {
    status("There is no bar to remove");
    return;
  }

  if (barHasMusic(at)) {
    const sure = await confirmThat({
      title: `Bar ${at + 1} has music in it — remove it anyway?`,
      note: "The bar goes from every staff and the ones after it move up. " +
            "Undo puts it back.",
      ok: "Remove it",
    });
    if (!sure) return;
  }

  const res = await fetch("/api/removemeasure?measure=" + at,
                          { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not remove it: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  state.selection = null;
  state.multi = [];
  await reload();
  status(`Bar ${at + 1} removed — ${d.measures} ` +
    (d.measures === 1 ? "bar" : "bars") + " left");
}

// removeMeasures takes several bars out at once, as one step to undo.
// closeGap closes a gap on the staff the cursor is on: the one in its bar,
// or the next one after it.
//
// A gap is a bar of a polymetric score that holds less than it lasts, with
// more music after it; the score draws a red rest in it. The music after
// it comes back to where the gap began — as far as the next gap, which
// grows by as much, so asking again and again walks the silence down to the
// end of the staff. The bar is left picked up, which shows where it
// happened and is where the next asking starts from.
async function closeGap() {
  const sel = state.selection;
  const part = sel?.part ?? 0;
  const p = new URLSearchParams({
    part: String(part), measure: String(sel?.measure ?? 0),
  });
  const res = await fetch("/api/closegap?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not close a gap: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  await refreshScore();
  selectMeasure(part, d.measure);
  status(`Gap closed in bar ${barNumberOf(d.measure)}` +
    (d.left > 0 ? ` \u00b7 ${d.left} more on this staff` : " \u00b7 none left on this staff"));
}

async function removeMeasures(list) {
  const named = list.map((m) => barNumberOf(m)).join(", ");
  if (list.some((m) => barHasMusic(m))) {
    const sure = await confirmThat({
      title: `Bars ${named} have music in them — remove them anyway?`,
      note: "The bars go from every staff and the ones after them move up. " +
            "Undo puts them back.",
      ok: "Remove them",
    });
    if (!sure) return;
  }
  const res = await fetch("/api/removemeasure?measures=" + list.join(","),
                          { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not remove them: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  state.selection = null;
  state.multi = [];
  await reload();
  status(`${d.removed} bars removed — ${d.measures} ` +
    (d.measures === 1 ? "bar" : "bars") + " left");
}

// barHasMusic says whether anything is written in a bar, on any staff.
//
// A rest is not music for this: an empty bar is drawn as a bar of rest, so
// asking about one would be asking about every untouched bar in the score.
function barHasMusic(measure) {
  for (const h of state.hits || []) {
    if (h.measure !== measure) continue;
    for (const el of h.elements || []) {
      if (el.kind && el.kind !== "rest") return true;
    }
  }
  return false;
}

// emptyBarPicked is the bar Delete should take away altogether: one bar
// picked up, or the bar a click put the cursor in, with nothing written in
// it on any staff.
//
// Delete on a bar empties it and leaves the bar, which is right while there
// is something in it. With nothing in it there is nothing left to mean but
// the bar itself — and a cursor clicked into an empty bar is drawn as that
// bar boxed, where Delete went looking behind the caret and took the last
// note of the bar before.
function emptyBarPicked() {
  const sel = state.selection;
  if (!sel || state.multi.length) return null;
  if (sel.bar) {
    if (selectedBars(sel).length !== 1) return null;
  } else if (!sel.placed || (sel.ref !== null && sel.ref !== undefined)) {
    return null;
  }
  return barHasMusic(sel.measure) ? null : sel.measure;
}

// dotSelection lengthens the note that is selected by half.
//
// The dot in the palette belongs to the value being held — "3" is the half
// button and then the dot — and this is the same dot aimed at a note that
// is already on the page. With nothing selected it falls back to the value
// held, so the key does something sensible either way.
async function dotSelection() {
  const sel = state.selection;
  if (!hasSelection()) {
    state.tool.dots = state.tool.dots > 0 ? 0 : 1;
    markTools();
    status(durationName(state.tool.duration, state.tool.dots));
    return;
  }
  // The note itself, not where the caret is standing. Dotting the note that
  // fills a bar carries the caret into the next one — see below — and a
  // second dot aimed at the caret would then land in that bar instead of on
  // the note it was meant for.
  const aim = aimedAt(sel);
  const p = new URLSearchParams({
    part: String(aim.part), measure: String(aim.measure), at: String(aim.at),
  });
  withVoice(p, aim.voice);
  const res = await fetch("/api/dot?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not dot that: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  await refreshScore();
  // A dot is a note getting longer, and the note that gets longer is usually
  // the last one of the bar — so this is one of the two ways a bar fills.
  // Writing already carried the caret over the barline when it did; dotting
  // did not, so the caret sat inside a bar with no room left in it and the
  // next note written went in beside the barline. Reported from bar 46 of
  // Bumpty Bump: "entering the last note should have moved to the next bar.
  // Why it didn't?" — the last note was a dotted quarter.
  carryCaretOn(sel);
  markSelection();
  status(d.dots > 0 ? "Dotted — now " + d.dur : "Dot removed — now " + d.dur);
}

// aimedAt spells where a picked-up note is now, for the commands that name a
// place in a bar rather than the note itself.
//
// The caret and the note part company as soon as a bar fills: the caret goes
// on to the next bar, which is where the next note goes, and the note stays
// where it was. Everything that looks up "the note picked up" by counting
// along from the caret finds the wrong one after that.
function aimedAt(sel) {
  if (sel.ref !== null && sel.ref !== undefined) {
    for (const h of state.hits) {
      const el = (h.elements || []).find((e) => e.ref === sel.ref);
      if (el) {
        return { part: h.part, measure: h.measure,
                 at: el.index + 1, voice: el.voice || 0 };
      }
    }
  }
  return { part: sel.part, measure: sel.measure, at: sel.at, voice: sel.voice };
}

// durationName is what a value is called, for saying so.
function durationName(dur, dots) {
  const name = { whole: "whole", half: "half", quarter: "quarter",
                 eighth: "eighth", sixteenth: "sixteenth", "32nd": "32nd",
                 "64th": "64th" }[dur] || dur;
  const dotted = ["", "Dotted ", "Double-dotted "][dots || 0] || "";
  return dotted + name + " note";
}

// currentToolLabel names the tool held, so the palette can show it.
function currentToolLabel() {
  if (state.tool.rest) {
    return { whole: "Whole rest", half: "Half rest", quarter: "Quarter rest",
             eighth: "Eighth rest", sixteenth: "16th rest", "32nd": "32nd rest" }[state.tool.duration];
  }
  return { whole: "Whole", half: "Half", quarter: "Quarter", eighth: "Eighth",
           sixteenth: "16th", "32nd": "32nd", "64th": "64th" }[state.tool.duration];
}

// currentAccidentalLabel is the palette's name for the accidental being
// held, or null when there is none. The names are the buttons' own, because
// the button is what has to light up.
function currentAccidentalLabel() {
  return { sharp: "Sharp", flat: "Flat", natural: "Natural",
           "double sharp": "Double sharp",
           "double flat": "Double flat" }[state.tool.accidental] || null;
}

// markTools lights what is held, which is a note value and, sometimes, an
// accidental to write on it.
//
// Two tools, one at a time, was the whole of the trouble: markPaletteTool
// takes a single predicate and the note value always won it, so an armed
// accidental was a mode with nothing on the screen to say it was on.
function markTools() {
  const acc = currentAccidentalLabel();
  const voice = `Voice ${state.voice + 1}`;
  markPaletteTool((label) =>
    label === currentToolLabel() || label === acc || label === voice);
}

// setVoice chooses the line of the staff the pen writes on.
//
// Said out loud, because it is a mode and a mode nobody can see is a mode
// that writes in the wrong place. The lit button says which line is held;
// the status line says so at the moment it changes, which is when somebody
// is looking for the answer.
function setVoice(n) {
  n = Math.max(0, Math.min(3, n | 0));
  if (state.voice === n) return;
  state.voice = n;
  markTools();
  status(n === 0
    ? "Writing in voice 1 — the only line most music has"
    : `Writing in voice ${n + 1} — stems ${n % 2 ? "down" : "up"}`);
}

// chooseVoice is what a voice button means: with notes picked up, move
// them to that line of the staff; with none, write the next note there.
//
// Selecting a note of the second voice lights 2, and pressing 1 then lit 1
// and left the note where it was — "I expect it to change to voice 1".
//
// Picked up, not merely selected: the note just written stays selected,
// and Alt+2 typed after it means "now the second line", not "this note
// belongs to it". See heldForMoving.
async function chooseVoice(n) {
  if (heldForMoving()) {
    await moveToVoice(n);
    return;
  }
  setVoice(n);
}

// moveToVoice moves the notes picked up to another line of their staff, at
// the same place in the bar. See tovoice.go.
async function moveToVoice(n) {
  const sel = selectionTargets();
  if (!sel) {
    setVoice(n);
    return;
  }
  const res = await fetch("/api/tovoice?" + new URLSearchParams({ to: String(n), sel }),
                          { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not move it: " + (await res.text()).trim());
    return;
  }
  const d = await res.json().catch(() => ({}));
  state.multi = [];
  state.anchor = state.focus = null;
  await refreshScore();
  setVoice(n);
  // The note in its new place, picked up, so that the next thing done to
  // it reaches it where it now is.
  const hit = state.hits.find((h) => h.part === d.part && h.measure === d.measure);
  const el = hit && drawnAt(d.part, d.measure, d.index, n);
  if (el) select(hit, el, (el.steps || [0])[0]);
  else markSelection();
  const what = d.moved === 1 ? "Note" : `${d.moved} notes`;
  status(`${what} moved to voice ${n + 1}` + (d.refused ? ` — some stayed: ${d.refused}` : ""));
}

// drawnAt is the element drawn at one position, or null.
function drawnAt(part, measure, index, voice) {
  const h = state.hits.find((x) => x.part === part && x.measure === measure);
  if (!h) return null;
  return (h.elements || []).find(
    (e) => e.index === index && (e.voice || 0) === (voice || 0)) || null;
}

// selectedElement finds the one note that is selected: the bar it is drawn
// in and the element itself, or null when nothing is selected.
//
// By the ref the server gave it, and not by counting back from the caret.
// The two agree for as long as the caret stands just past the note, which
// is where writing leaves it — and they part company the moment a bar
// fills. The caret is carried to the front of the next bar while the
// selection goes on naming the note that filled the bar before, because
// the caret says where the next note goes and the selection says what the
// last one was, and once a bar is full those are two different places.
//
// Counting back from the caret then asked for element -1 of a bar the note
// is not in. Reported as Mod+Space refusing to stack a notehead — "there
// is no note to add to" — as soon as the bar being filled ran out; and the
// same miss aimed a dynamic or a tie typed in the same breath at nothing
// at all.
function selectedElement() {
  const sel = state.selection;
  if (!sel || sel.ref === null || sel.ref === undefined) return null;
  // Refs are numbered in reading order over the whole engraving, so one
  // ref is one element and the bar it lies in is whichever one holds it.
  for (const h of state.hits) {
    if (h.part !== sel.part) continue;
    const el = (h.elements || []).find((e) => e.ref === sel.ref);
    if (el) return { hit: h, el };
  }
  return null;
}

// elementBeforeCaret is the element the caret is standing just after — the
// one written last, because that is where writing leaves the caret — with
// the bar it is drawn in. Null when there is nothing behind the caret.
//
// It steps back over a barline, because the caret does. Writing the note
// that fills a bar carries the caret to the front of the next bar, so the
// note it has just written is the last one of the bar behind it, and
// counting back inside the caret's own bar asked for element -1 and found
// nothing. Reported as: "pressing ctrl+space does not add the note to the
// previous one as a chord once it moved to the next measure".
//
// Back one bar and no further. A caret at the front of a bar that follows
// an empty one is not standing after anything: the question this answers
// is what was written a moment ago, and the answer there is nothing.
//
// Unlike selectedElement this does not ask what is picked up, and it must
// not: aiming the next notehead with an arrow key lets go of the note, on
// purpose, and the chord being built is still the one behind the caret.
function elementBeforeCaret() {
  const sel = state.selection;
  if (!sel) return null;
  const voice = sel.voice || 0;
  const barOf = (m) =>
    state.hits.find((h) => h.part === sel.part && h.measure === m) || null;
  if (sel.at > 0) {
    const el = drawnAt(sel.part, sel.measure, sel.at - 1, voice);
    return el ? { hit: barOf(sel.measure), el } : null;
  }
  const hit = barOf(sel.measure - 1);
  if (!hit) return null;
  const line = (hit.elements || []).filter((e) => (e.voice || 0) === voice);
  return line.length ? { hit, el: line[line.length - 1] } : null;
}

// pickedUpIsPitched says what is selected has a notehead to write a sign on:
// a note or a chord, rather than a rest or a sign standing in the bar.
function pickedUpIsPitched() {
  const pitched = (e) => !!e && (e.kind === "note" || e.kind === "chord");
  if (state.multi.length) {
    return state.multi.some(
      (m) => pitched(drawnAt(m.part, m.measure, m.index, m.voice)));
  }
  return pitched(selectedElement()?.el);
}

// withVoice puts the line being written into a request, where it is not
// the first. Left out it means the first, which is what every request
// written before voices existed already means.
function withVoice(p, voice) {
  const v = voice === undefined || voice === null ? state.voice : voice;
  if (v) p.set("voice", String(v));
  return p;
}

// selOf writes one position the way the server's selection grammar reads
// it: staff:measure:index, with the index written "voice/index" where the
// music is on a line of the staff other than the first.
//
// One place, because there were ten of these templates and a voice left
// out of any one of them is a command aimed at the wrong line. A bare
// index goes on meaning the first voice, which is what every one of those
// ten already meant.
// readSel takes one apart again: the inverse of selOf, so that the one
// grammar is written and read in the same place.
//
// The index may carry its voice in front of it — "1/2" is the third
// element of the second line — and five places used to pull the third
// field out with split(":") and hand it straight to Number. With a voice
// in it that is NaN, and a command aimed at NaN reaches nothing.
function readSel(sel) {
  const f = String(sel).split(":");
  let voice = 0, pos = f[2] ?? "";
  const slash = pos.indexOf("/");
  if (slash >= 0) {
    voice = Number(pos.slice(0, slash));
    pos = pos.slice(slash + 1);
  }
  return {
    part: Number(f[0]), measure: Number(f[1]),
    voice, index: Number(pos),
    grace: f[3] === undefined ? null : Number(f[3]),
  };
}

function selOf(part, measure, index, voice, grace) {
  // A position carrying no voice of its own is the cursor rather than a
  // note that was clicked, and the cursor stands on whichever line the pen
  // is writing. A note always brings its voice with it, from the drawing.
  const v = voice === undefined || voice === null ? state.voice : voice;
  const pos = v ? `${v}/${index}` : String(index);
  const s = `${part}:${measure}:${pos}`;
  return grace === undefined || grace === null || grace === ""
    ? s : `${s}:${grace}`;
}

// useAccidental takes the held accidental off, the note it was for having
// been written.
//
// An accidental belongs to a note and not to the pen. Held on past the note
// it was clicked for, it is a mode somebody has to know to turn off, and the
// only way to find out it was still on was to read back what you had just
// written.
function useAccidental() {
  if (state.tool.accidental === "none") return;
  state.tool.accidental = "none";
  markTools();
}

// setStaffProperty changes something about the staff itself, rather than
// about a note on it.
async function setStaffProperty(what, value, atBar, extra) {
  const sel = state.selection;
  const part = sel ? sel.part : 0;
  // A clef is the one of these that can change partway down a staff, and
  // the bar the cursor is in is where it changes.
  const at = atBar && sel && sel.measure > 0 ? `&at=${sel.measure}` : "";
  const more = extra ? "&" + new URLSearchParams(extra) : "";
  const res = await fetch(
    `/api/staff?part=${part}&${what}=${encodeURIComponent(value)}${at}${more}`,
    { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not change the staff: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  // "sound" is the name of a field, not a word to say to somebody: what
  // they chose was an instrument.
  status(what === "sound"
    ? `Instrument: ${instrumentNamed(value)}`
    : `${what}: ${value}`);
}

/* ---------- menus ---------- */

function setupMenus() {
  // A menu does not take the focus.
  //
  // Pressing a button focuses it, and focusing something inside a box that
  // scrolls makes the box scroll it into view. A menu too tall for the
  // window is exactly such a box — so the press moved the entry out from
  // under the finger, the release landed somewhere else, and a click is
  // only delivered when the press and the release are on the same thing.
  // No click: the entry did nothing at all.
  //
  // Which is why it was the Edit and Insert menus and no others. They are
  // the two long enough to scroll, so they are the two whose entries moved
  // when pressed. Everything short enough to fit worked, in every engine,
  // which is why it never showed up in a browser on a big screen.
  //
  // mousedown rather than pointerdown: calling preventDefault on a
  // pointerdown is allowed to suppress the mouse events that follow it,
  // the click among them, which would be this bug again by another route.
  const dontFocus = (e) => {
    if (e.target.closest && e.target.closest("button")) e.preventDefault();
  };

  $$(".menu").forEach((menu) => {
    menu.querySelector(".menu-items")?.addEventListener("mousedown", dontFocus);
    menu.querySelector(".menu-title").addEventListener("click", (e) => {
      e.stopPropagation();
      const wasOpen = menu.classList.contains("open");
      closeMenus();
      if (!wasOpen) menu.classList.add("open");
      // A last chance for any picture that could not be drawn when the page
      // was built, because the music font had not arrived yet. Everything
      // already drawn is left alone, so opening a menu costs nothing.
      if (!wasOpen) fitGlyphs(menu);
    });
    // Moving back up to the plain items closes the submenu, so the panel
    // does not sit over the item being reached for.
    // The menu's own items, not the ones inside its submenus: those are
    // matched by the same selector, so hovering "Crescendo" would have
    // closed the submenu it is in.
    menu.querySelectorAll(":scope > .menu-items > button").forEach((b) => {
      b.addEventListener("mouseenter", closeSubmenusSoon);
    });
    menu.addEventListener("mouseenter", () => {
      // Once one menu is open, sliding along the bar opens the others, the
      // way a menu bar is expected to behave.
      if ($(".menu.open")) {
        closeMenus();
        menu.classList.add("open");
      }
    });
  });
  // A submenu opens on hover, but a click has to work too: on a touch screen
  // and with a keyboard there is no hover to open it with.
  $$(".submenu").forEach((sub) => {
    const title = sub.querySelector(".submenu-title");
    // Opened by the press, not by the click. The press is the half of the
    // gesture that is certainly delivered: a click needs the release to
    // land on the same entry, and in a menu that scrolls it may not.
    //
    // preventDefault here too, for the focus — this is the same button the
    // panel's own handler covers, and saying it twice costs nothing and
    // means the rule holds wherever this listener is reached from.
    let justPressed = false;
    title.addEventListener("mousedown", (e) => {
      // Only the plain button of the mouse opens things.
      if (e.button !== 0) return;
      e.preventDefault();
      e.stopPropagation();
      justPressed = true;
      if (sub.classList.contains("open")) {
        closeSubmenu(sub);
        justPressed = false;
        return;
      }
      openSubmenu(sub);
    });
    title.addEventListener("click", (e) => {
      e.stopPropagation();
      // The press already decided. Without this the click that follows it
      // would close what the press opened, and the panel would flash.
      if (justPressed) {
        justPressed = false;
        return;
      }
      if (sub.classList.contains("open")) {
        closeSubmenu(sub);
        return;
      }
      openSubmenu(sub);
    });
    // Hovering the title opens it and closes every other, which is how a
    // menu bar behaves. Hovering the open panel itself must not close it, so
    // the listener is on the title and not on the submenu as a whole.
    sub.querySelector(".submenu-title").addEventListener("mouseenter", () => {
      openSubmenuSoon(sub);
    });
    // Moved on without stopping: it was being crossed, not chosen.
    sub.querySelector(".submenu-title").addEventListener("mouseleave",
      cancelSubmenuOpen);
    // Reaching the panel is arriving. Whatever was pending because the
    // pointer crossed other entries on the way here — a close from the
    // plain ones, an open from the other titles — is called off.
    panelOf(sub)?.addEventListener("mouseenter", () => {
      cancelSubmenuOpen();
      keepSubmenus();
    });
    // Parked on the body, a flyout is outside the menu panel that holds
    // the rule off the focus, so it carries its own.
    panelOf(sub)?.addEventListener("mousedown", dontFocus);
  });

  // A menu too tall for the window scrolls, and a submenu opened out of it
  // is fixed to the window rather than to the panel — so it stays put while
  // the entry that owns it moves away under it. Moved back level each time
  // the panel scrolls, which is cheap: there is at most one open.
  $$(".menu > .menu-items").forEach((panel) => {
    panel.addEventListener("scroll", () => {
      const open = panel.querySelector(".submenu.open");
      if (open) placeSubmenu(open);
    });
  });

  document.addEventListener("click", closeMenus);

  $$("[data-action]").forEach((b) => {
    b.addEventListener("click", () => {
      if (b.disabled) return;
      closeMenus();
      action(b.dataset.action);
    });
  });
}

function closeMenus() {
  keepSubmenus();
  cancelSubmenuOpen();
  $$(".menu").forEach((m) => m.classList.remove("open"));
  shutSubmenus();
}

/* ---------- how big the interface is drawn ---------- */

// uiScale is the size of the menus, the palette and the panels, where one
// is the size they were designed at.
//
// Everything in the interface is measured in pixels, and a pixel is a
// physical size that depends on the screen: on a large high-resolution
// display the whole interface came out tiny while the score beside it was
// perfectly readable. The score is not scaled by this — it has a size of
// its own, in staff spaces, under View ▸ Zoom — because the two are
// different questions.
//
// Remembered for the person rather than kept in a score: it is a fact
// about the screen in front of them.
const UI_SCALES = [0.75, 0.9, 1, 1.15, 1.3, 1.5, 1.75, 2];

// fillUIScaleMenu writes the sizes into the menu from the one list of
// them, so that adding a size is adding it in one place.
function fillUIScaleMenu() {
  const box = $("#uiscale-menu");
  if (!box) return;
  box.innerHTML = "";
  for (const v of UI_SCALES) {
    const b = document.createElement("button");
    b.dataset.action = "ui-scale-" + Math.round(v * 100);
    const name = document.createElement("span");
    name.textContent = v === 1
      ? t("Designed size")
      : Math.round(v * 100) + "%";
    const tick = document.createElement("kbd");
    b.append(name, tick);
    b.addEventListener("click", () => {
      closeMenus();
      void setUIScale(v);
    });
    box.appendChild(b);
  }
  markUIScaleTicks();
}

// rememberedUIScale is the size to come up at.
//
// The settings first, where a desktop build keeps it. One is what they say
// when nobody has chosen — there is no telling that from a deliberate one
// — so the browser's own store answers for a page, which has no settings
// file behind it at all.
function rememberedUIScale(kept) {
  const said = Number(kept && kept.uiScale);
  if (said > 0 && said !== 1) return said;
  try {
    const mine = Number(localStorage.getItem("uiScale"));
    if (mine > 0) return mine;
  } catch (_) {
    // A private window may refuse to say.
  }
  // Nobody has chosen, so whatever this way of running gscore comes up
  // at: a page sets its own, the desktop build sets none. See
  // gscoreDefaults in web/boot.js.
  const page = Number(window.gscoreDefaults && window.gscoreDefaults.uiScale);
  if (page > 0) return page;
  return said > 0 ? said : 1;
}

// startingZoom is how big the score is drawn to begin with, in pixels to
// a staff space.
//
// The same question as the interface size and the same answer: a page
// comes up at what a page should come up at, the desktop build at what it
// always did, and a reader who moves the slider has moved it for good.
//
// The phone layout has a size of its own, remembered apart and with a
// default of its own: at the page's fifteen a phone showed a bar or two of
// the music at a time, and the reader who said so asked for it smaller.
function startingZoom() {
  try {
    const mine = Number(localStorage.getItem(zoomKey()));
    if (mine >= 5 && mine <= 26) return mine;
  } catch (_) {
    // A private window may refuse to say.
  }
  const d = window.gscoreDefaults;
  const page = Number(d && ((onPhone() && d.phoneZoom) || d.zoom));
  if (page >= 5 && page <= 26) return page;
  return state.zoom;
}

// zoomKey is where the size chosen is remembered: one for the phone
// layout and one for everything else.
function zoomKey() {
  return onPhone() ? "zoom.phone" : "zoom";
}

function applyUIScale(v) {
  if (!(v > 0)) v = 1;
  state.uiScale = v;
  document.documentElement.style.setProperty("--ui-scale", String(v));
  markUIScaleTicks();
}

function markUIScaleTicks() {
  for (const b of $$("[data-action^='ui-scale-']")) {
    const want = Number(b.dataset.action.slice("ui-scale-".length)) / 100;
    const tick = b.querySelector("kbd");
    if (tick) tick.textContent = Math.abs(want - state.uiScale) < 1e-6 ? "✓" : "";
  }
}

// setUIScale changes it and remembers it.
//
// In two places, as the language is: the settings file, which is where a
// desktop build remembers things, and the browser's own store, which is
// the only one a page served from a web server has. Written together so
// they cannot disagree, and the page's store is what answers when the
// settings have nothing to say — a page has no disk to keep a file on, so
// without this the menus went back to their old size on every visit.
async function setUIScale(v) {
  const res = await fetch("/api/settings?uiScale=" + encodeURIComponent(v),
                          { method: "POST" }).catch(() => null);
  if (res && !res.ok) {
    tellRefusal("Could not change the interface size: " + (await res.text()).trim());
    return;
  }
  try {
    localStorage.setItem("uiScale", String(v));
  } catch (_) {
    // A private window may refuse. The size still changes for this visit.
  }
  applyUIScale(v);
  // The menu panels are placed by script against the window, and the
  // window has not changed size — what changed is the pixel they are
  // measured in. Anything open is in the wrong place until it is put
  // there again.
  for (const sub of $$(".submenu.open")) placeSubmenu(sub);
  status(v === 1
    ? "Interface at its designed size"
    : `Interface at ${Math.round(v * 100)}%`);
}

// How long the pointer has to reach a submenu it opened, in milliseconds.
//
// Moving to another entry closes the open submenu, so that its panel is not
// left sitting over the item being reached for. That is right when the
// pointer is leaving and wrong while it is arriving, and the two look
// identical at the moment an entry is crossed — so the close waits to see
// which it was.
//
// It has to wait, because the journey crosses other entries. A submenu too
// tall for the room under it is pulled up the window to fit, which puts its
// panel above its own entry: the line from Insert ▸ Tab to the panel it
// just opened runs back over three plain items, and each of them shut it.
// The panel flashed open and was gone before the hand arrived. Reported as
// "I cannot open the submenus".
// The other half of the same journey: a submenu title the pointer is only
// passing over must not open. The Insert menu has six of them, so going up
// to a panel that was pulled above its entry crosses three or four, each
// opening itself and closing the one being reached for. Waiting for the
// pointer to settle is how every menu bar tells crossing from choosing.
const submenuGrace = 400;
const submenuHoverDelay = 180;
let closingSubmenus = null;
let openingSubmenu = null;

function shutSubmenus() {
  $$(".submenu").forEach(closeSubmenu);
}

// closeSubmenusSoon closes them unless the pointer arrives somewhere that
// says it was on its way.
function closeSubmenusSoon() {
  keepSubmenus();
  closingSubmenus = setTimeout(() => {
    closingSubmenus = null;
    shutSubmenus();
  }, submenuGrace);
}

// keepSubmenus calls off a close that has not happened yet.
function keepSubmenus() {
  if (closingSubmenus === null) return;
  clearTimeout(closingSubmenus);
  closingSubmenus = null;
}

// openSubmenuSoon opens one if the pointer is still on it a moment from
// now, which is what tells a choice from a pointer on its way past.
function openSubmenuSoon(sub) {
  cancelSubmenuOpen();
  openingSubmenu = setTimeout(() => {
    openingSubmenu = null;
    openSubmenu(sub);
  }, submenuHoverDelay);
}

// cancelSubmenuOpen calls off an open that has not happened yet: the
// pointer moved on, so it was passing over and not choosing.
function cancelSubmenuOpen() {
  if (openingSubmenu === null) return;
  clearTimeout(openingSubmenu);
  openingSubmenu = null;
}

// The panel belonging to each submenu, found wherever it is.
//
// It is not always where the markup put it: while a submenu is open its
// panel is parked on the body. See openSubmenu.
const flyouts = new WeakMap();

function panelOf(sub) {
  let panel = flyouts.get(sub);
  if (!panel) {
    panel = sub.querySelector(".menu-items");
    if (panel) flyouts.set(sub, panel);
  }
  return panel;
}

// openSubmenu shows one submenu and closes the rest.
//
// Exactly one is open at a time, and this is the only thing that decides it.
//
// The panel is lifted out of the menu and parked on the body for as long as
// it is open, and this is not tidiness: a menu too tall for the window
// scrolls, and WebKit clips a position: fixed element inside a scrolling
// box away to nothing. Nothing about that reads as clipping. The panel is
// open, it is display: block, it is where it should be on the page, and
// elementFromPoint at its middle answers with the panel — every way of
// asking says it is there, and the screen shows nothing. Hence a submenu
// that could not be opened in the Edit and Insert menus, which are the two
// long enough to scroll, and nowhere else and in no browser.
//
// On the body there is no scrolling ancestor to be clipped by, in any
// engine. Everything else about the panel stays as it was, its listeners
// with it.
function openSubmenu(sub) {
  // Opening one is arriving somewhere, so nothing is still on its way.
  keepSubmenus();
  cancelSubmenuOpen();
  $$(".submenu").forEach((s) => {
    if (s !== sub) closeSubmenu(s);
  });
  sub.classList.add("open");
  const panel = panelOf(sub);
  const park = flyoutHome();
  if (panel && park && panel.parentNode !== park) {
    panel.classList.add("flyout");
    park.appendChild(panel);
  }
  placeSubmenu(sub);
}

// closeSubmenu shuts one and puts its panel back where the markup has it.
//
// Back, rather than left on the body: the markup is where the panel
// belongs, and a page with eighteen stray panels on its body is one where
// nothing can be found by reading it.
function closeSubmenu(sub) {
  sub.classList.remove("open", "flip");
  const panel = flyouts.get(sub);
  if (panel && panel.parentNode === flyoutHome()) {
    panel.classList.remove("flyout");
    sub.appendChild(panel);
  }
}

// flyoutHome is where an open submenu's panel is parked.
//
// The body, clear of every box that could clip it or scale it. Both of
// those were tried: inside the menu it lives in, WebKit clips it away to
// nothing, and inside anything the interface scale is applied to, the
// panel is drawn where it belongs and the clicks on it go to whatever is
// behind — in Chromium at any scale but one, in WebKit at none.
//
// So it is parked where nothing is done to it, and the interface scale
// reaches it as type size rather than as a scaling of the whole box. See
// .menu-items.flyout in the stylesheet.
function flyoutHome() {
  return document.body;
}

// placeSubmenu puts a submenu where it can be read.
//
// The panel is fixed to the window rather than hung off the entry that owns
// it, because the menu it lives in scrolls and a panel inside a scrolling
// box is clipped by it. Fixed means nothing places it, so everything about
// where it goes is decided here.
//
// Level with its own entry and to the right of it; to the left where there
// is no room on the right, which there is not near the window edge; and up
// where it would run off the bottom, which a submenu near the foot of a
// long menu does. Cut, its entries were drawn and could not be reached, and
// nothing said they were there. Reported as "menus are sometimes cut".
function placeSubmenu(sub) {
  sub.classList.remove("flip");
  const items = panelOf(sub);
  if (!items) return;

  // Measured where it will be read: the panel is already shown by the time
  // this runs, and its size is what decides which side it goes on.
  //
  // Every measurement here is the window's own: the row it sits beside,
  // its own size, innerWidth and innerHeight. One kind of pixel
  // throughout, which is what keeps the arithmetic below honest.
  const row = sub.getBoundingClientRect();
  const box = items.getBoundingClientRect();
  const w = box.width;
  const h = box.height;

  // To the right, unless that runs off the edge. Then to the left — and if
  // there is no room either side, the right is still the better guess,
  // because the menu itself is at the left of the window.
  let left = row.right + 2;
  if (left + w > window.innerWidth - 8 && row.left - w - 2 >= 8) {
    left = row.left - w - 2;
    sub.classList.add("flip");
  }
  left = Math.max(8, Math.min(left, window.innerWidth - w - 8));

  // Level with the entry, pulled up by however much hangs over the foot,
  // and never above the top of the window: a panel taller than the window
  // scrolls, which its own max-height already arranges.
  let top = row.top - 5;
  const over = top + h - (window.innerHeight - 8);
  if (over > 0) top -= over;
  top = Math.max(8, top);

  // In the window's own pixels, which is what everything here is
  // measured in: the rectangles, innerWidth and innerHeight all answer in
  // those, and the panel is fixed to the window and scaled by nothing. Its
  // size grows with the interface because the type in it does, which is a
  // real layout and not a scaling of one — see .menu-items.flyout.
  items.style.left = left + "px";
  items.style.top = top + "px";
}

// What "Repeat the last action" does again.
//
// The last thing done to the music: a menu entry, a palette button or a key
// that writes a mark. Not the file, the window, the playing or the moving
// about, and not Undo, Copy and their kind, which have keys of their own —
// repeating is for the tenth triplet, three levels down a menu each time.
// It is the command that is kept and not what it did, so it runs again on
// whatever is picked up now.
let lastAction = null;

const REPEATABLE = new RegExp("^(" + [
  "tuplet-", "tremolo-", "slur", "tie", "beam-", "pitch-", "octave-", "acc-",
  "hairpin-", "ending-", "sign-", "jump-", "bar-", "stem-", "hidden$",
  // The notehead: its shape, and the brackets round it. Left out, a
  // notehead put in brackets was not kept, and Repeat did again whatever
  // had been done before it — a beam broken two notes away.
  "head-",
  "dyn-", "artic-", "breath-", "cross-", "tab-", "repeat-", "trill",
  "pedal", "arpeggio-", "grace", "gliss", "staff-line", "string-",
  "fingering", "review-(good|check|fix|none)$", "insert-note$",
  "insert-rest$", "split-measure$", "add-measure$", "paste$",
].join("|") + ")");

function repeatable(name) {
  // Two that only look the part: a dialog about the staff, and Repeat
  // itself, which would otherwise be the thing it does again.
  return REPEATABLE.test(name) &&
    name !== "tab-transposition" && name !== "repeat-last";
}

function rememberAction(label, run) {
  lastAction = { label, run };
  const b = $('[data-action="repeat-last"]');
  if (b) b.disabled = false;
}

async function repeatLast() {
  if (!lastAction) {
    status("Nothing to repeat yet");
    return;
  }
  await lastAction.run();
}

async function action(name) {
  // A score brought in goes to a tab of its own, unless this one is the
  // empty score gscore opened on. A file opened before is named by its path
  // on the way, since the list it is numbered in belongs to this tab.
  if (tabsHost && !startingTab && bringsAScore(name)) {
    if (name.startsWith("open-recent-")) {
      const path = recentPaths[Number(name.slice("open-recent-".length))];
      if (!path) return;
      name = "open-path:" + path;
    }
    try {
      if ((await tabsHost.route(name, window)) === "elsewhere") return;
    } catch (e) {
      tellRefusal("Could not open another tab: " + (e?.message || e));
      return;
    }
  }
  // A file named by its path: the Finder handing one to the application,
  // or one opened before, on its way to a tab of its own.
  if (name.startsWith("open-path:")) {
    await openRecent(name.slice("open-path:".length));
    return;
  }
  // The files opened before are a list that changes, so their commands are
  // numbered rather than named. Everything that drives the editor comes
  // through here — the page's menus and the application's — so they have to
  // be reachable by name like the rest.
  if (name.startsWith("open-recent-")) {
    await openRecent(recentPaths[Number(name.slice("open-recent-".length))]);
    return;
  }
  // The scripts in the plugins folder, which are a list that changes for the
  // same reason: they are named by their file, so that two plugins calling
  // themselves the same thing are still two commands.
  if (name.startsWith("plugin:")) {
    await runPlugin(name.slice("plugin:".length));
    return;
  }
  // And the parts, which are a list that changes because the score says
  // what is in it.
  if (name.startsWith("show-part-")) {
    await showSheet(Number(name.slice("show-part-".length)));
    return;
  }
  if (repeatable(name)) {
    const said = $(`[data-action="${name}"] span`)?.textContent || name;
    rememberAction(said, () => action(name));
  }
  switch (name) {
    case "new":
      if (!(await offerToSave("Start a new score"))) {
        status("Not started: the score is as it was");
        break;
      }
      await templateGallery();
      break;
    case "save-template":
      await saveTemplateDialog();
      break;
    case "score-fonts":
      await fontsDialog();
      break;
    case "open":
      await openScore();
      break;
    case "import-web":
      await openWebDialog();
      break;
    case "import-pdf":
      await importPDF();
      break;
    case "import-images":
      await importImages();
      break;
    case "save-pdf":
      await exportPDF();
      break;
    case "save-svg":
      await exportSVG();
      break;
    case "save-page":
      await exportPage();
      break;
    case "share-link":
      await shareLink();
      break;
    case "save-midi":
      await exportMIDI();
      break;
    case "save-musicxml":
      await exportAs("musicxml", "application/vnd.recordare.musicxml+xml", "MusicXML");
      break;
    case "save-mxl":
      await exportAs("mxl", "application/vnd.recordare.musicxml", "compressed MusicXML");
      break;
    case "save-abc":
      await exportAs("abc", "text/vnd.abc", "ABC");
      break;
    case "save-lilypond":
      await exportAs("ly", "text/plain", "LilyPond");
      break;
    case "save-guido":
      await exportAs("gmn", "text/plain", "GUIDO");
      break;
    case "save-pmw":
      await exportAs("pmw", "text/plain", "PMW");
      break;
    case "save-audio":
      await recordAudio();
      break;
    case "save-video":
      await exportVideo();
      break;
    case "clear-recent":
      await fetch("/api/recent?clear=1", { method: "POST" });
      await loadRecent();
      status("The list of recent files was cleared");
      break;
    case "playback-sound":
      await playbackSound();
      break;
    case "sound-delay":
      await soundDelayDialog();
      break;
    case "print":
      await printScore();
      break;
    case "zoom-in":
      setZoom(state.zoom + 1);
      break;
    case "zoom-out":
      setZoom(state.zoom - 1);
      break;
    case "zoom-reset":
      setZoom(8);
      break;
    case "fullscreen":
      await toggleFullscreen();
      break;
    case "show-all-tunes":
      state.showAll = !state.showAll;
      state.showAllDecided = true;
      $("#show-all").checked = state.showAll;
      await drawScore();
      status(state.showAll ? "Showing every tune" : "Showing one tune");
      break;
    case "mode-page":
    case "mode-strip":
      state.mode = name === "mode-strip" ? "strip" : "page";
      markMode();
      // Told to the core as well, which has always been sent the mode with
      // each drawing but never kept it. It keeps it now so the score can
      // remember which way it was being read, and saving the file keeps
      // that with it.
      void fetch(`/api/view?mode=${state.mode}`, { method: "POST" })
        .catch(() => { /* the drawing still carries the mode */ });
      await drawScore();
      await loadHits();
      // And the selection, which was drawn with the other mode's
      // positions while the new drawing went in.
      markSelection();
      status(state.mode === "strip" ? "Continuous strip" : "Paginated");
      break;
    case "play":
      // The menus say Play / Pause and the space bar does the same thing, so
      // this is the same one function and not a second opinion about it.
      void togglePlay();
      break;
    case "play-from-start":
      await playFromStart();
      break;
    case "stop":
      // Stopping a take writes it.
      if (take.on) {
        await finishTake();
        break;
      }
      stop();
      break;
    case "metronome":
      setMetronome(!state.metronome);
      break;
    case "play-keyboard": setPlayKeys(!playKeys.on); break;
    case "type-music": toggleTypeBar(); break;
    case "typing-help": openTypingHelp(); break;
    case "show-score": await showSheet("score"); break;
    case "part-setup": await partSetupDialog(); break;
    case "make-parts": await makeParts(); break;
    case "console": await openConsole(); break;
    case "chat-prompt": toggleChat(); break;
    case "note-input":
      setMouseWrites(!state.mouseWrites);
      break;
    case "piano-mode":
      togglePiano();
      break;
    case "letter-mode":
      toggleLetters();
      break;
    case "insert-note":
      await insertAtSelection(false);
      break;
    case "insert-rest":
      await insertAtSelection(true);
      break;
    case "split-measure":
      await splitMeasure();
      break;
    case "add-measure":
      await fetch("/api/addmeasure", { method: "POST" });
      await reload();
      status("Bar added");
      break;
    case "insert-measures": await insertMeasuresDialog(); break;
    case "remove-measure": await removeMeasure(); break;
    case "close-gap": await closeGap(); break;
    case "flute-chart": await fluteDialog(); break;
    case "delete":
      await deleteSelected();
      break;
    case "repeat-last": await repeatLast(); break;
    case "undo": await stepHistory("undo"); break;
    case "redo": await stepHistory("redo"); break;

    case "copy": await copySelection(); break;
    case "cut": await cutSelection(); break;
    case "paste": await pasteClipboard(); break;

    case "slur": await setSlur("on"); break;
    case "slur-none": await setSlur("none"); break;
    case "tie": await setTie("on", false); break;
    case "tie-head": await setTie("on", true); break;
    case "tie-none": await setTie("none", false); break;

    case "harmonics": await openHarmonics(); break;
    case "range": await openRange(); break;
    case "keymap": await openKeyMap(); break;
    case "practice-scales": await practiceScales(); break;
    case "scoremap": await openScoreMap(); break;
    case "voices": await openVoiceLeading(); break;
    case "spacing": await openSpacing(); break;
    case "rhythm": await openRhythm(); break;
    case "melody": await openMelody(); break;

    case "beam-join": await mark("beam", { beam: "join" }, "Beamed together"); break;
    case "beam-here": await beamOrBreak(); break;
    case "beam-break": await mark("beam", { beam: "break" }, "Beam broken"); break;
    case "beam-auto": await mark("beam", { beam: "auto" }, "Beaming left to the engraver"); break;

    case "pitch-up": if (!(await moveArticulation(1))) await nudge(1); break;
    case "pitch-down": if (!(await moveArticulation(-1))) await nudge(-1); break;
    case "octave-up": if (!(await moveArticulation(7))) await nudge(7); break;
    case "octave-down": if (!(await moveArticulation(-7))) await nudge(-7); break;

    case "acc-sharp": await setAccidental("sharp", "Sharp"); break;
    case "acc-flat": await setAccidental("flat", "Flat"); break;
    case "shortcuts": await shortcutsDialog(); break;
    case "first-score": firstScoreStart(); break;
    case "find-command": await findCommandDialog(); break;
    case "acc-natural": await setAccidental("natural", "Natural"); break;
    case "acc-dsharp": await setAccidental("double sharp", "Double sharp"); break;
    case "acc-dflat": await setAccidental("double flat", "Double flat"); break;
    case "acc-qsharp": await setAccidental("quarter sharp", "Half sharp"); break;
    case "acc-qflat": await setAccidental("quarter flat", "Half flat"); break;
    case "acc-parens": await bracketAccidental(); break;
    case "head-brackets": await bracketNotehead(); break;
    case "head-run-brackets": await bracketRun(); break;
    case "head-normal":
    case "head-x":
    case "head-circle-x":
    case "head-plus":
    case "head-circled":
    case "head-square":
    case "head-triangle":
    case "head-triangle-down":
    case "head-diamond":
    case "head-slashed":
    case "head-back-slashed":
    case "head-arrow-up":
    case "head-arrow-down":
    case "head-slash":
      await setNotehead(action); break;
    case "hairpin-cresc": await setHairpin("crescendo", "Crescendo"); break;
    case "hairpin-dim": await setHairpin("diminuendo", "Diminuendo"); break;
    // The same markings written as the word and a broken line, which is
    // how a long crescendo is printed and what some editions use throughout.
    // Played exactly as the wedge is.
    case "hairpin-cresc-words": await setHairpin("cresc.", "cresc."); break;
    case "hairpin-dim-words": await setHairpin("dim.", "dim."); break;
    case "hairpin-none": await setHairpin("none", "Hairpin removed"); break;

    case "octave-8va": await setOctave("8va", "8va"); break;
    case "octave-8vb": await setOctave("8vb", "8vb"); break;
    case "octave-15ma": await setOctave("15ma", "15ma"); break;
    case "octave-15mb": await setOctave("15mb", "15mb"); break;
    case "octave-none": await setOctave("none", "Octave line removed"); break;

    case "staff-end":
      await goToStaffEnd();
      break;
    case "jump": await jumpToMeasure(); break;

    case "tuplet-3": await setTuplet(3); break;
    case "tuplet-4": await setTuplet(4); break;
    case "tuplet-5": await setTuplet(5); break;
    case "tuplet-6": await setTuplet(6); break;
    case "tuplet-7": await setTuplet(7); break;
    case "tuplet-8": await setTuplet(8); break;
    case "tuplet-9": await setTuplet(9); break;
    case "tuplet-other": {
      const n = await ask({
        title: "Tuplet",
        label: "How many notes in the time of one",
        value: "13",
        note: "Two to sixteen. A cadenza marked ad libitum may run thirteen " +
              "into a beat, and the figure is printed over the group.",
      });
      if (n === null) break;
      const want = parseInt(String(n).trim(), 10);
      if (!Number.isFinite(want) || want < 2 || want > 16) {
        status("A tuplet is between 2 and 16 notes");
        break;
      }
      await setTuplet(want);
      break;
    }
    case "tuplet-none": await setTuplet(0); break;

    case "tremolo-1": await setTremolo(1, false); break;
    case "tremolo-2": await setTremolo(2, false); break;
    case "tremolo-3": await setTremolo(3, false); break;
    case "tremolo-4": await setTremolo(4, false); break;
    case "tremolo-pair-1": await setTremolo(1, false, true); break;
    case "tremolo-pair-2": await setTremolo(2, false, true); break;
    case "tremolo-pair-3": await setTremolo(3, false, true); break;
    case "tremolo-buzz": await setTremolo(0, true); break;
    case "tremolo-none": await setTremolo(0, false); break;

    case "repeat-bars": await setRepeatBarline("both"); break;
    case "repeat-open": await setRepeatBarline("open"); break;
    case "repeat-close": await setRepeatBarline("close"); break;

    case "ending-1": await setEnding("1"); break;
    case "ending-2": await setEnding("2"); break;
    case "ending-12": await setEnding("1,2"); break;
    case "ending-none": await setEnding(""); break;
    case "ending-other": await endingDialog(); break;

    case "sign-segno": await setJump({ sign: "segno" }, "Segno"); break;
    case "sign-coda": await setJump({ sign: "coda" }, "Coda"); break;
    case "sign-fine": await setJump({ sign: "fine" }, "Fine"); break;
    case "sign-tocoda": await setJump({ sign: "tocoda" }, "To Coda"); break;
    case "sign-none": await setJump({ sign: "none" }, "No sign"); break;

    case "jump-dc": await setJump({ jump: "dc" }, "D.C."); break;
    case "jump-dc-fine": await setJump({ jump: "dc-fine" }, "D.C. al Fine"); break;
    case "jump-dc-coda": await setJump({ jump: "dc-coda" }, "D.C. al Coda"); break;
    case "jump-ds": await setJump({ jump: "ds" }, "D.S."); break;
    case "jump-ds-fine": await setJump({ jump: "ds-fine" }, "D.S. al Fine"); break;
    case "jump-ds-coda": await setJump({ jump: "ds-coda" }, "D.S. al Coda"); break;
    case "jump-none": await setJump({ jump: "none" }, "No direction"); break;

    case "bar-single": await setBarline("single"); break;
    case "bar-double": await setBarline("double"); break;
    case "bar-final": await setBarline("final"); break;
    case "bar-heavy-light": await setBarline("heavy-light"); break;
    case "bar-open": await setBarline("repeat-start"); break;
    case "bar-close": await setBarline("repeat-end"); break;
    case "stem-up": await setStem("up"); break;
    case "stem-down": await setStem("down"); break;
    case "stem-auto": await setStem("auto"); break;

    case "hidden": await toggleHidden(); break;

    case "dyn-pppp": await setDynamic("pppp"); break;
    case "dyn-ppp": await setDynamic("ppp"); break;
    case "dyn-pp": await setDynamic("pp"); break;
    case "dyn-p": await setDynamic("p"); break;
    case "dyn-mp": await setDynamic("mp"); break;
    case "dyn-mf": await setDynamic("mf"); break;
    case "dyn-f": await setDynamic("f"); break;
    case "dyn-ff": await setDynamic("ff"); break;
    case "dyn-fff": await setDynamic("fff"); break;
    case "dyn-none": await setDynamic("none"); break;
    case "dyn-custom": await customDynamicDialog(); break;

    case "artic-none": await setArticulation(""); break;
    case "artic-staccato": await setArticulation("staccato"); break;
    case "artic-staccatissimo": await setArticulation("staccatissimo"); break;
    case "artic-tenuto": await setArticulation("tenuto"); break;
    case "artic-accent": await setArticulation("accent"); break;
    case "artic-marcato-up": await setArticulation("marcato"); break;
    case "artic-marcato-down": await setArticulation("marcato down"); break;
    case "breath-none": await setBreath("none"); break;
    case "breath-comma": await setBreath("comma"); break;
    case "breath-tick": await setBreath("tick"); break;
    case "breath-caesura": await setBreath("caesura"); break;
    case "breath-caesura-curved": await setBreath("curved caesura"); break;

    // Piano writing: the note is drawn on the staff next door and
    // nothing about the music changes.
    case "cross-below": await setCrossStaff("below"); break;
    case "cross-above": await setCrossStaff("above"); break;
    case "cross-own": await setCrossStaff("own"); break;

    // How a fretted instrument plays the note. Written out one by one
    // rather than matched by their prefix, so that the entry on the menu
    // and the case that answers it can be read against each other.
    case "tab-hammer-on": await setTechnique("hammer-on"); break;
    case "tab-pull-off": await setTechnique("pull-off"); break;
    case "tab-slide-up": await setTechnique("slide-up"); break;
    case "tab-slide-down": await setTechnique("slide-down"); break;
    case "tab-bend": await setTechnique("bend"); break;
    case "tab-bend-half": await setTechnique("bend-half"); break;
    case "tab-bend-release": await setTechnique("bend-release"); break;
    case "tab-pre-bend": await setTechnique("pre-bend"); break;
    case "tab-vibrato": await setTechnique("vibrato"); break;
    case "tab-wide-vibrato": await setTechnique("wide-vibrato"); break;
    case "tab-palm-mute": await setTechnique("palm-mute"); break;
    case "tab-let-ring": await setTechnique("let-ring"); break;
    case "tab-natural-harmonic": await setTechnique("natural-harmonic"); break;
    case "tab-artificial-harmonic": await setTechnique("artificial-harmonic"); break;
    case "tab-pinch-harmonic": await setTechnique("pinch-harmonic"); break;
    case "tab-tap": await setTechnique("tap"); break;
    case "tab-dead-note": await setDeadNote(); break;
    case "tab-none": await setTechnique(""); break;

    case "set-pickup":
      await pickupDialog();
      break;
    case "score-options":
      await engravingDialog();
      break;
    case "set-numbering":
      await numberingDialog();
      break;
    case "set-systems":
      await systemsDialog();
      break;
    case "find-text":
      await findDialog();
      break;
    case "select-all":
      selectAll();
      break;
    case "select-region":
      await selectRegionDialog();
      break;
    case "transpose":
      await transposeDialog();
      break;
    case "set-tempo":
      await setTempoDialog();
      break;
    case "set-key":
      await openKeyPicker(state.selection?.part ?? 0);
      break;
    case "set-time":
      await setTimeDialog();
      break;
    // Written where the cursor is: the sign a player meets partway
    // through. The staff's own clef is in Score setup.
    case "insert-clef":
      await setClefDialog(state.selection?.part ?? 0);
      break;

    case "trill": await setTrill("on"); break;
    case "trill-none": await setTrill("none"); break;
    case "pedal": await setPedal("on", "line"); break;
    case "pedal-text": await setPedal("on", "text"); break;
    case "pedal-change": await setPedal("change", "line"); break;
    case "pedal-none": await setPedal("none", "line"); break;
    case "arpeggio-up": await setArpeggio("up"); break;
    case "arpeggio-down": await setArpeggio("down"); break;
    case "arpeggio-none": await setArpeggio("none"); break;
    case "symbol-picture": await symbolPictureDialog(); break;
    case "symbol-paste": await symbolFromClipboard(); break;
    case "grace-add": await addGraceNote(); break;
    case "grace": await setGrace("slashed"); break;
    case "grace-appoggiatura": await setGrace("appoggiatura"); break;
    case "grace-none": await setGrace("none"); break;
    case "grace-slash": await slashGrace(true); break;
    case "grace-unslash": await slashGrace(false); break;
    case "grace-slur": await slurGrace("1"); break;
    case "gliss": await setGlissando("on"); break;
    case "gliss-none": await setGlissando("none"); break;
    case "staff-line": await setStaffLine(false); break;
    case "staff-line-none": await setStaffLine(true); break;
    case "staff-name":
      await nameStaffDialog(state.selection?.part ?? 0);
      break;
    case "staff-lines":
      await setStaffLinesDialog(state.selection?.part ?? 0);
      break;
    case "set-instrument":
      await setInstrumentDialog();
      break;
    case "instrument-key": await instrumentKeyDialog(); break;
    case "add-staff": await addStaffDialog(); break;
    case "add-grand-staff": await addGrandStaff(); break;
    case "pair-notation": await pairNotation(); break;
    case "pair-tab": await pairTabDialog(); break;
    case "remove-staff": await removeStaff(); break;
    case "hide-staff": await toggleStaffShown(); break;
    case "chord-staff": await chordStaffDialog(); break;
    case "chord-sound": await chordSoundDialog(); break;
    case "playing-plan": await playPlanDialog(); break;
    case "plan-follow": await planFollow(); break;
    case "singing-voices": await singersDialog(); break;
    case "show-all-staves": await showAllStaves(); break;
    case "staff-up": await moveStaff(-1); break;
    case "staff-down": await moveStaff(1); break;
    case "page-setup": await pageSetupDialog(); break;
    case "space-pages": await spacePagesDialog(); break;
    case "play-in": await playInDialog(); break;
    case "midi-input": await midiDialog(); midiTick(); break;
    case "voice-input": if (voiceIn.on) stopVoice(); else await startVoice(); break;
    case "record-take": if (take.on) await finishTake(); else await startTake(); break;
    case "record-take-mic": if (take.on) await finishTake(); else await startTake("mic"); break;
    case "mic-timing": if (!take.on) await micTiming(); break;
    case "tab": await tabDialog(); break;
    case "chord-builder": await chordBuilderDialog(); break;
    case "tab-transposition": await tabMoveDialog(); break;
    case "string-up": await moveToString("up"); break;
    case "string-down": await moveToString("down"); break;

    case "repeat-bar": await setMeasureRepeat(1); break;
    case "repeat-2bars": await setMeasureRepeat(2); break;
    case "repeat-none": await setMeasureRepeat(0); break;
    case "slash-fill": await fillWithSlashes(); break;
    case "slash-rhythm": await toggleRhythmicSlashes(); break;

    case "set-lyrics":
      await lyricsDialog();
      break;
    case "fingering":
      toggleFingering();
      break;
    case "fingering-off":
      fingering.on = false;
      $("#fingering-group").hidden = true;
      markFingeringMenu();
      status("Ready");
      break;

    case "view-names": await setView("names", !state.view.names); break;
    case "view-numbers": await setView("numbers", !state.view.numbers); break;
    case "view-draw-grid": toggleDrawView("grid"); break;
    case "view-rulers": toggleDrawView("rulers"); break;
    case "view-multirest": await setView("multirest", !state.view.multirest); break;
    case "view-tempomark": await setView("tempomark", !state.view.tempomark); break;
    case "view-beatmarks": await setView("beatmarks", !state.view.beatmarks); break;
    case "note-colours": await noteColoursDialog(); break;
    case "review-good": await setReview("good"); break;
    case "review-check": await setReview("check"); break;
    case "review-fix": await setReview("fix"); break;
    case "review-none": await setReview("none"); break;
    case "review-erase": await eraseReviews(); break;
    case "view-review": await showReviews(!state.review.show); break;
    case "review-colours": await reviewColoursDialog(); break;
    case "view-concert": await setView("concert", !state.view.concert); break;

    case "insert-chord": await chordSymbolDialog(); break;
    case "insert-text": await textDialog(); break;
    case "insert-marker": await markerDialog(); break;
    case "marker-style": await markerStyleDialog(); break;
    case "score-setup": await scoreSetupDialog(); break;

    case "group-brace": await joinStaves("brace"); break;
    case "group-bracket": await joinStaves("bracket"); break;
    case "group-none": await joinStaves("none"); break;
    case "save":
      await saveScore(false);
      break;
    case "save-as":
      await saveScore(true);
      break;
    case "save-note":
      await saveWithNote();
      break;
    case "versions":
      await versionsDialog();
      break;
    case "settings":
      await settingsDialog();
      break;
    case "track-barlines":
      await setTrackBarlines(!state.trackBarlines);
      break;
    case "import-symbols":
      await importSymbolPack();
      break;
    case "export-symbols":
      await exportSymbolPack();
      break;
    case "draw-symbol":
      drawInit(draw.size);
      $("#draw").showModal();
      break;
    case "symbol-palette":
      await openPalette();
      break;
    case "draw-on-score":
      if (drawMode.on) closeDrawTools();
      else openDrawTools();
      break;
    case "report-bug":
      window.open("https://github.com/gscoremusic/gscore/issues", "_blank");
      break;
    case "import-log":
      showImportLog();
      break;
    case "save-together":
      await saveTogetherDialog();
      break;
    case "about":
      $("#about").showModal();
      break;
  }
}

// showImportLog lists the lines the importer had to pass over.
//
// Reading a hand-written tune book means reading past the mistakes in it, and
// a reader that does that silently is a reader you cannot trust. This is where
// it owns up: one line per line it could not read, so the file can be fixed
// where it is wrong rather than the score being wrong where nobody looks.
function showImportLog() {
  const list = $("#import-log-list");
  list.textContent = "";
  if (!importLog.length) {
    const li = document.createElement("li");
    li.textContent = "Every line of this file was read.";
    list.append(li);
  }
  for (const line of importLog) {
    const li = document.createElement("li");
    li.textContent = line;
    list.append(li);
  }
  $("#import-log").showModal();
}

function markMode() {
  const strip = $('[data-action="mode-strip"] kbd');
  const page = $('[data-action="mode-page"] kbd');
  if (strip) strip.remove();
  if (page) page.remove();
  const target = $(`[data-action="mode-${state.mode === "strip" ? "strip" : "page"}"]`);
  const tick = document.createElement("kbd");
  tick.textContent = "✓";
  target.appendChild(tick);
  // The printed pages are spaced from the paginated view, which stands for
  // them; the strip has no pages to space.
  for (const b of $$('[data-action="space-pages"]')) b.disabled = state.mode === "strip";
}
