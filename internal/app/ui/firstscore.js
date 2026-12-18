/*
 * firstscore.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The guide to a first score.
 *
 * Somebody who has never written anything in gscore is met by an empty
 * staff and forty menus. This walks them from there to four bars of real
 * music — the opening of Black and Tan Fantasy, for piano — one thing at a
 * time: a new score, a grand staff, a title, a key, an upbeat, chords in the
 * right hand, octaves in the left, a bar copied, a dynamic and a slur, and
 * the whole of it played back.
 *
 * It tells and does not do. Every step says what to choose, click or type,
 * rings the thing to click where the page can see it, and ticks itself off
 * when the score says it has been done: the score is read back from the
 * server after every change and compared with the bars written below. So
 * the guide cannot say "done" about music that is not there, and somebody
 * who writes the bar another way — clicking the notes in, typing them — is
 * told they are done all the same.
 *
 * It is a panel and not a dialog, because a dialog stops everything behind
 * it and what is behind it is the thing being taught.
 */

/* ---------- the music ---------- */

// The left hand's bar: B flat in octaves, then F, twice.
const FIRST_SCORE_LEFT_BAR = ["Bb1+Bb2/4", "F2/4", "Bb1+Bb2/4", "F2/4"];

// The four bars the guide writes, as firstScoreBar says a bar: every note
// or chord as its pitches from the bottom up, a slash and its length, and a
// rest as r. From the copy in internal/engrave/testdata/scores, which is the
// 1927 sheet: five flats, an upbeat of one F, and the chords over a bass
// that walks.
const FIRST_SCORE = {
  title: "Black and Tan Fantasy",
  composer: "Bub Miley and Duke Ellington",
  right: [["F4/4"], ["Db4+F4+Bb4/1"], ["Db4+F4/2", "r/4", "Db4+F4/4"], ["F4+Bb4+Db5/1"]],
  left: [["r/4"], FIRST_SCORE_LEFT_BAR, FIRST_SCORE_LEFT_BAR, FIRST_SCORE_LEFT_BAR],
};

// firstScoreBar is a bar as /api/contents tells it, in the words above.
//
// The heads of a chord are put in order by how they sound and not by how
// they were written: a chord built from the top down is the same chord.
function firstScoreBar(notes) {
  return (notes || []).map((n) => {
    const dots = ".".repeat(n.dots || 0);
    if (n.rest) return "r/" + n.length + dots;
    const heads = [[n.pitch, n.midi || 0]];
    (n.chord || []).forEach((p, i) => heads.push([p, (n.chordMidi || [])[i] || 0]));
    heads.sort((a, b) => a[1] - b[1]);
    return heads.map((h) => h[0]).join("+") + "/" + n.length + dots;
  });
}

// firstScoreStep is where a pitch is written on a staff, counted in lines
// and spaces from the bottom line: F4 is 1 in the treble clef, the first
// space. The same count the cursor keeps, read the other way round from
// pitchAtCursor in app.js.
function firstScoreStep(pitch, clef) {
  const m = /^([A-G])(-?\d+)$/.exec(pitch || "");
  if (!m) return null;
  const bottom = { treble: 2, bass: -10, alto: -4, tenor: -6 }[clef] ?? 2;
  return (Number(m[2]) - 4) * 7 + "CDEFGAB".indexOf(m[1]) - bottom;
}

function firstScoreSame(a, b) {
  return !!a && !!b && a.length === b.length && a.every((w, i) => w === b[i]);
}

// firstScoreRead is everything a step's check may ask about the score: what
// the editor says of it, and its bars read back from the server.
function firstScoreRead(info, contents, ui) {
  const staves = (contents && contents.staves) || [];
  const hand = (i) => ((staves[i] && staves[i].bars) || []).map(firstScoreBar);
  const parts = (info && info.parts) || [];
  const notes = ((staves[0] && staves[0].bars) || []).flat();
  return {
    info: info || {},
    parts,
    // Everything written on any staff, rests too: a new score has none.
    written: parts.reduce((n, p) => n + (p.notes || 0), 0),
    groups: (info && info.groups) || [],
    right: hand(0),
    left: hand(1),
    // The first bar is an upbeat when it is not counted: bar one is the
    // bar after it. While it is the only bar there is nothing after it to
    // count from, and what says so then is the other hand, which is given
    // a rest as long as the upbeat when the bar is made one.
    upbeat: !!(staves[0] && staves[0].measures && staves[0].measures[0] &&
               staves[0].measures[0].number === 0) ||
      firstScoreSame(hand(1)[0], ["r/4"]),
    forte: !!notes[0] && notes[0].dynamic === "f",
    slurred: notes.some((n) => n.slurStart) && notes.some((n) => n.slurStop),
    ui: ui || {},
  };
}

// What the steps ask, each of them of the score alone.
const firstScoreIs = {
  // One staff with nothing on it and no name: what File ▸ New score makes.
  blank: (c) => c.parts.length === 1 && c.written === 0 && !c.info.title,
  piano: (c) => c.parts.length === 2 && c.parts[0].clef === "treble" &&
    c.parts[1].clef === "bass" &&
    c.groups.some((g) => g.symbol === "brace" && g.first === 0 && g.last === 1),
  named: (c) => !!(c.info.title || "").trim() && !!(c.info.composer || "").trim(),
  fiveFlats: (c) => c.parts.length > 0 && String(c.parts[0].key || "").startsWith("5♭"),
  right: (c, i) => firstScoreSame(c.right[i], FIRST_SCORE.right[i]),
  left: (c, i) => firstScoreSame(c.left[i], FIRST_SCORE.left[i]),
  // A word of a bar, by where it stands: the second thing in bar two.
  word: (bars, i, at) => (bars[i] || [])[at] || "",
  // Whether the first bar has been made an upbeat.
  //
  // Read off the score where the score shows it, and otherwise taken from
  // the editor, which was asked to make it one and said it had. An upbeat
  // is not written down anywhere: it is a first bar shorter than its meter
  // with a full bar after it, and until that bar is written the only sign
  // of it is the rest the other staves are given. A score with one staff —
  // the step that makes the piano skipped — has no other staff, and the
  // guide sat on this step with the upbeat already made.
  upbeat: (c) => c.upbeat || !!(c.ui.did && c.ui.did["/api/pickup"]),
  // Whether the cursor is standing in a bar, or the bar has been begun.
  //
  // Every step that starts a bar asks for the cursor to be put in it. With
  // Bar ▸ Keep bars to the meter on, a note too long for the bar the cursor
  // is in is moved into the next one, and the steps worked without saying
  // so; with it off the note stays where it was written, and the first
  // chord of the piece landed in the upbeat.
  inBar: (c, part, measure) => {
    const s = c.ui.sel;
    const bars = part === 0 ? c.right : c.left;
    return !!(s && s.part === part && s.measure === measure) || (bars[measure] || []).length > 0;
  },
};

/* ---------- the steps ---------- */

// What a step adds when something is in the way of it.
const FIRST_SCORE_NOTES = {
  elsewhere: "This score has music in it, so the new one opens in a tab of its own. The guide follows it there.",
  written: "This score already has something written in it. Go back a step and start a new one first.",
  silent: "If nothing sounds, Gscore has no recorded instruments to play through yet: {m:playback-sound} downloads some.",
  oneStaff: "This score has one staff, and the left hand is written on a second. Go back to the step that makes the piano, or skip this one.",
};

// Each step: what it is called, what it says, the things to do in order —
// each with the question that ticks it off — and the question that says the
// whole step is done. `ring` names the thing to click now, and `pitch` on a
// thing to do is where the cursor has to be for it: the ring goes round
// that place on the staff, for whoever does not know D4 by sight. In the
// words,
// {k:…} is a key by the name of its command, so a key somebody has moved is
// shown where they moved it; {m:…} is a menu entry, shown as the path to it;
// {l:…} is a word on a button or beside a box, said as the window says it in
// the language in force; {now} is the pitch the cursor is on.
const FIRST_SCORE_STEPS = [
  {
    id: "welcome",
    title: "Write your first score",
    text: [
      "This guide walks you through writing the first four bars of <i>Black and Tan Fantasy</i>, by Bub Miley and Duke Ellington, for piano. It takes about ten minutes.",
      "Each step says what to choose, click or type. A blue ring shows where to click, and where on the staff the cursor has to go. A step ticks itself off when the score says it is done.",
      "You can drag this panel out of the way by its top edge. Made a mistake? {k:undo} takes it back.",
    ],
    todos: [],
    start: true,
  },
  {
    id: "new",
    title: "A new score",
    text: [
      "Every piece starts with an empty score: one staff, in 4/4, with nothing on it.",
    ],
    todos: [
      { say: "Choose {m:new}, then <b>Blank</b>.", ok: (c) => firstScoreIs.blank(c) },
    ],
    note: (c) => (c.ui.elsewhere ? FIRST_SCORE_NOTES.elsewhere : ""),
    ring: () => ({ menu: "new" }),
    done: (c) => firstScoreIs.blank(c),
  },
  {
    id: "piano",
    title: "A grand piano",
    text: [
      "A piano reads two staves joined by a brace: the right hand in the treble clef, the left hand in the bass clef.",
    ],
    todos: [
      { say: "Choose {m:score-setup}.",
        ok: (c) => c.ui.open === "score-setup" || firstScoreIs.piano(c) },
      { say: "Type <b>piano</b> in the search box.",
        ok: (c) => (c.ui.filter || "").trim() !== "" || c.ui.chosen > 0 || firstScoreIs.piano(c) },
      { say: "Click <b>piano</b> in the list of instruments, then press {l:Add →}.",
        ok: (c) => c.ui.chosen > 0 || firstScoreIs.piano(c) },
      { say: "Press {l:OK}.", ok: (c) => firstScoreIs.piano(c) },
    ],
    note: (c) => (c.parts.length === 1 && c.written > 0 ? FIRST_SCORE_NOTES.written : ""),
    ring: (c) => {
      if (c.ui.open !== "score-setup") return { menu: "score-setup" };
      if (c.ui.chosen > 0) return { el: "#setup-apply" };
      if ((c.ui.filter || "").trim() === "") return { el: "#setup-filter" };
      if (!c.ui.picked) return { el: '#setup-pick option[value="keyboard.piano"]', or: "#setup-pick" };
      return { el: "#setup-add" };
    },
    done: (c) => firstScoreIs.piano(c),
  },
  {
    id: "title",
    title: "Title and composer",
    text: [
      "What the piece is called and who wrote it are printed at the top of the first page.",
    ],
    todos: [
      { say: "Choose {m:score-setup}, and its {l:Title} tab.",
        ok: (c) => (c.ui.open === "score-setup" && c.ui.tab === "title") || firstScoreIs.named(c) },
      { say: "In the {l:Title} box, type <b>Black and Tan Fantasy</b>.",
        ok: (c) => !!c.ui.titleTyped || firstScoreIs.named(c) },
      { say: "Click the {l:Composer} box and type <b>Bub Miley and Duke Ellington</b>.",
        ok: (c) => !!c.ui.composerTyped || firstScoreIs.named(c) },
      { say: "Press {l:OK}.", ok: (c) => firstScoreIs.named(c) },
    ],
    ring: (c) => {
      if (c.ui.open !== "score-setup") return { menu: "score-setup" };
      if (c.ui.tab !== "title") return { el: "#setup-tab-title" };
      if (!c.ui.titleTyped) return { el: "#score-about-title" };
      if (!c.ui.composerTyped) return { el: "#score-about-composer" };
      return { el: "#setup-apply" };
    },
    done: (c) => firstScoreIs.named(c),
  },
  {
    id: "key",
    title: "The key: five flats",
    text: [
      "The piece is in B♭ minor, which is written with five flats at the head of every staff.",
    ],
    todos: [
      { say: "Choose {m:set-key}.",
        ok: (c) => c.ui.open === "keysig" || firstScoreIs.fiveFlats(c) },
      { say: "Drag the slider to the left until it reads {l:D♭ major or B♭ minor}.",
        ok: (c) => c.ui.slider === -5 || firstScoreIs.fiveFlats(c) },
      { say: "Press {l:OK}.", ok: (c) => firstScoreIs.fiveFlats(c) },
    ],
    ring: (c) => {
      if (c.ui.open !== "keysig") return { menu: "set-key" };
      if (c.ui.slider !== -5) return { el: "#keysig-slider" };
      return { el: '#keysig button[value="ok"]' };
    },
    done: (c) => firstScoreIs.fiveFlats(c),
  },
  {
    id: "note",
    title: "The first note",
    music: true,
    cursor: true,
    text: [
      "The tune begins with a single F. Notes are written from the keyboard: a number for how long, the arrows for which pitch, and {k:write-note} to write it.",
    ],
    todos: [
      { say: "Click in the first bar of the top staff.",
        ok: (c) => (c.ui.sel && c.ui.sel.part === 0 && c.ui.sel.measure === 0) || firstScoreIs.right(c, 0) },
      { say: "Press {k:dur-quarter} for a quarter note.",
        ok: (c) => (c.ui.tool && c.ui.tool.duration === "quarter" && !c.ui.tool.dots) || firstScoreIs.right(c, 0) },
      { say: "Press {k:cursor-down} or {k:cursor-up} until the cursor is on <b>F4</b>, the bottom space of the staff.",
        pitch: "F4",
        ok: (c) => c.ui.cursor === "F4" || firstScoreIs.right(c, 0) },
      { say: "Press {k:write-note}.", pitch: "F4", ok: (c) => firstScoreIs.right(c, 0) },
    ],
    ring: (c) => ((c.ui.sel && c.ui.sel.part === 0 && c.ui.sel.measure === 0) ? null : { bar: [0, 0] }),
    done: (c) => firstScoreIs.right(c, 0),
  },
  {
    id: "pickup",
    title: "An upbeat",
    music: true,
    text: [
      "That F comes before the first full bar: it is an upbeat. Telling Gscore so leaves its bar one beat long, and the bar after it becomes bar one.",
    ],
    todos: [
      { say: "Choose {m:set-pickup}.",
        ok: (c) => c.ui.open === "pickup" || firstScoreIs.upbeat(c) },
      { say: "Leave it on {l:a quarter note} and press {l:Set}.", ok: (c) => firstScoreIs.upbeat(c) },
    ],
    ring: (c) => (c.ui.open === "pickup" ? { el: '#pickup button[value="ok"]' } : { menu: "set-pickup" }),
    done: (c) => firstScoreIs.upbeat(c) && firstScoreIs.right(c, 0),
  },
  {
    id: "chord",
    title: "The first chord",
    music: true,
    cursor: true,
    text: [
      "Bar one is one chord held for the whole bar: D♭, F and B♭. A chord is built from the bottom up: write the lowest note, then add the others to it with {k:chord-note}.",
      "The cursor names the line or space it is on. The flats come from the key signature, so the D you write is a D♭.",
    ],
    todos: [
      { say: "Click in the next bar of the top staff, the first full bar: the cursor goes there.",
        ok: (c) => firstScoreIs.inBar(c, 0, 1) },
      { say: "Press {k:dur-whole} for a whole note.",
        ok: (c) => (c.ui.tool && c.ui.tool.duration === "whole") || (c.right[1] || []).length > 0 },
      { say: "Move the cursor down to <b>D4</b>, just under the staff, and press {k:write-note}.",
        pitch: "D4",
        ok: (c) => firstScoreIs.word(c.right, 1, 0).startsWith("Db4") },
      { say: "Move up to <b>F4</b> and press {k:chord-note}.",
        pitch: "F4",
        ok: (c) => firstScoreIs.word(c.right, 1, 0).startsWith("Db4+F4") },
      { say: "Move up to <b>B4</b>, the middle line, and press {k:chord-note} again.",
        pitch: "B4",
        ok: (c) => firstScoreIs.right(c, 1) },
    ],
    ring: (c) => (firstScoreIs.inBar(c, 0, 1) ? null : { bar: [0, 1] }),
    done: (c) => firstScoreIs.right(c, 1),
  },
  {
    id: "rhythm",
    title: "A half note, a rest, a quarter note",
    music: true,
    cursor: true,
    text: [
      "Bar two: the two lower notes again for a half note, a quarter rest, and the same two notes for a quarter. {k:write-rest} writes a rest of the length chosen.",
    ],
    todos: [
      { say: "Click in the next bar of the top staff, unless the cursor is already in it.",
        ok: (c) => firstScoreIs.inBar(c, 0, 2) },
      { say: "Press {k:dur-half}. Move the cursor to <b>D4</b> and press {k:write-note}.",
        pitch: "D4",
        ok: (c) => /^Db4.*\/2$/.test(firstScoreIs.word(c.right, 2, 0)) },
      { say: "Move up to <b>F4</b> and press {k:chord-note}.",
        pitch: "F4",
        ok: (c) => firstScoreIs.word(c.right, 2, 0) === "Db4+F4/2" },
      { say: "Press {k:dur-quarter}, then {k:write-rest} for the rest.",
        ok: (c) => firstScoreIs.word(c.right, 2, 1) === "r/4" },
      { say: "Move the cursor back to <b>D4</b> and press {k:write-note}.",
        pitch: "D4",
        ok: (c) => firstScoreIs.word(c.right, 2, 2).startsWith("Db4") },
      { say: "Move up to <b>F4</b> and press {k:chord-note}.",
        pitch: "F4",
        ok: (c) => firstScoreIs.right(c, 2) },
    ],
    ring: (c) => (firstScoreIs.inBar(c, 0, 2) ? null : { bar: [0, 2] }),
    done: (c) => firstScoreIs.right(c, 2),
  },
  {
    id: "last",
    title: "The last chord",
    music: true,
    cursor: true,
    text: [
      "Bar three is the first chord turned over, with the D♭ on top: F, B♭ and D♭, for the whole bar.",
    ],
    todos: [
      { say: "Click in the next bar of the top staff, unless the cursor is already in it.",
        ok: (c) => firstScoreIs.inBar(c, 0, 3) },
      { say: "Press {k:dur-whole}. Move the cursor to <b>F4</b> and press {k:write-note}.",
        pitch: "F4",
        ok: (c) => firstScoreIs.word(c.right, 3, 0).startsWith("F4") },
      { say: "Move up to <b>B4</b> and press {k:chord-note}.",
        pitch: "B4",
        ok: (c) => firstScoreIs.word(c.right, 3, 0).startsWith("F4+Bb4") },
      { say: "Move up to <b>D5</b> and press {k:chord-note}.",
        pitch: "D5",
        ok: (c) => firstScoreIs.right(c, 3) },
    ],
    ring: (c) => (firstScoreIs.inBar(c, 0, 3) ? null : { bar: [0, 3] }),
    done: (c) => firstScoreIs.right(c, 3),
  },
  {
    id: "left",
    title: "The left hand",
    music: true,
    cursor: true,
    text: [
      "The left hand walks in quarter notes: B♭ in octaves, then F, twice in every bar. {k:cursor-up-octave} moves the cursor a whole octave.",
    ],
    todos: [
      { say: "Click in the bottom staff, in the bar after the upbeat.",
        ok: (c) => firstScoreIs.inBar(c, 1, 1) },
      { say: "Press {k:dur-quarter}. Move the cursor down to <b>B1</b>, well under the staff, and press {k:write-note}.",
        pitch: "B1",
        ok: (c) => firstScoreIs.word(c.left, 1, 0).startsWith("Bb1") },
      { say: "Press {k:cursor-up-octave} to go up to <b>B2</b>, then {k:chord-note}: an octave.",
        pitch: "B2",
        ok: (c) => firstScoreIs.word(c.left, 1, 0) === "Bb1+Bb2/4" },
      { say: "Move down to <b>F2</b> and press {k:write-note}.",
        pitch: "F2",
        ok: (c) => firstScoreIs.word(c.left, 1, 1) === "F2/4" },
      { say: "The same again. Move down to <b>B1</b> and press {k:write-note}.",
        pitch: "B1",
        ok: (c) => firstScoreIs.word(c.left, 1, 2).startsWith("Bb1") },
      { say: "Press {k:cursor-up-octave} to go up to <b>B2</b>, then {k:chord-note}.",
        pitch: "B2",
        ok: (c) => firstScoreIs.word(c.left, 1, 2) === "Bb1+Bb2/4" },
      { say: "Move down to <b>F2</b> and press {k:write-note}.",
        pitch: "F2",
        ok: (c) => firstScoreIs.left(c, 1) },
    ],
    note: (c) => (c.parts.length < 2 ? FIRST_SCORE_NOTES.oneStaff : ""),
    ring: (c) => (firstScoreIs.inBar(c, 1, 1) ? null : { bar: [1, 1] }),
    done: (c) => firstScoreIs.left(c, 1),
  },
  {
    id: "copy",
    title: "Copy the bar",
    music: true,
    text: [
      "The next two bars of the left hand are the same as that one. Nobody writes the same bar three times: pick it up, copy it, and paste it.",
    ],
    todos: [
      { say: "With the cursor still in the bottom staff, move the pointer over the bar you just wrote: a band appears above it, over the top staff. Click the band, and the whole bar is picked up.",
        ok: (c) => !!c.ui.pickedUp || firstScoreIs.left(c, 2) },
      { say: "Press {k:copy}." },
      { say: "Click in the next bar of the bottom staff and press {k:paste}.",
        ok: (c) => firstScoreIs.left(c, 2) },
      { say: "Click in the bar after that one and press {k:paste} again.",
        ok: (c) => firstScoreIs.left(c, 3) },
    ],
    ring: (c) => {
      const s = c.ui.sel;
      // One bar pasted: the next paste goes in the bar after it.
      if (firstScoreIs.left(c, 2)) {
        return firstScoreIs.left(c, 3) || (s && s.part === 1 && s.measure === 3) ? null : { bar: [1, 3] };
      }
      // Picked up, and so copied or about to be: the next bar is where it
      // goes. Once the cursor is there, there is nothing left to click.
      if (c.ui.pickedUp) return s && s.bar ? { bar: [1, 2] } : null;
      // The band picks up the bar of the staff the cursor is in.
      return s && s.part === 1 ? { band: 1 } : { bar: [1, 1] };
    },
    note: (c) => (c.parts.length < 2 ? FIRST_SCORE_NOTES.oneStaff : ""),
    done: (c) => firstScoreIs.left(c, 2) && firstScoreIs.left(c, 3),
  },
  {
    id: "marks",
    title: "Loud, and in one breath",
    music: true,
    text: [
      "Two marks from the printed page: a forte under the first note, and a slur from that note to the half note in bar two.",
    ],
    todos: [
      { say: "Click the very first note, the F in the top staff.",
        ok: (c) => (c.ui.sel && c.ui.sel.part === 0 && c.ui.sel.measure === 0 && c.ui.sel.picked) || c.forte },
      { say: "Choose {m:dyn-f}.", ok: (c) => c.forte },
      { say: "With the F still picked up, hold {shift} and click the half-note chord in bar two: every note between is picked up with them.",
        ok: (c) => c.ui.multi >= 2 || c.slurred },
      { say: "Press {k:slur}.", ok: (c) => c.slurred },
    ],
    ring: (c) => {
      if (c.forte && c.slurred) return null;
      const onF = c.ui.sel && c.ui.sel.part === 0 && c.ui.sel.measure === 0 && c.ui.sel.picked;
      if (!c.forte) return onF ? { menu: "dyn-f" } : { note: [0, 0, 0] };
      if (c.ui.multi >= 2) return null;
      return onF ? { note: [0, 2, 0] } : { note: [0, 0, 0] };
    },
    done: (c) => c.forte && c.slurred,
  },
  {
    id: "play",
    title: "Hear it",
    text: [
      "That is four bars for two hands. Listen to them.",
    ],
    todos: [
      { say: "Press {k:play}, or the play button at the top of the window. The same key stops it.",
        ok: (c) => !!c.ui.played },
    ],
    note: () => FIRST_SCORE_NOTES.silent,
    ring: (c) => (c.ui.played ? null : { el: "#play-btn" }),
    done: (c) => !!c.ui.played,
  },
  {
    id: "end",
    title: "Keep it",
    text: [
      "You have written a score: a grand staff, a title, a key, an upbeat, chords in both hands, a dynamic and a slur.",
      "{m:save} keeps it on your disk, and {m:save-pdf} makes the page to print.",
      "From here: {m:shortcuts} lists every key, {m:typing-help} is a faster way to write notes, and this guide stays under {m:first-score}.",
    ],
    todos: [],
    end: true,
  },
];

/* ---------- saying it ---------- */

// The words of the panel that are not a step's.
const FIRST_SCORE_WORDS = {
  count: "Step {n} of {total}",
  start: "Start",
  next: "Next",
  skip: "Skip this step",
  back: "Back",
  finish: "Finish",
  close: "Close the guide",
  done: "Done",
  off: "Do not show this when Gscore starts",
  cursor: "The cursor is on <b>{now}</b>. Length: <b>{length}</b>.",
  nocursor: "There is no cursor yet: click in a bar.",
  menus: "The menus are at the top of the screen.",
  refused: "Gscore says: {said}",
  // How far the cursor is from where the ring is.
  down: "<b>{pitch}</b> is {n} steps down: press {k:cursor-down} {n} times.",
  downOne: "<b>{pitch}</b> is one step down: press {k:cursor-down} once.",
  up: "<b>{pitch}</b> is {n} steps up: press {k:cursor-up} {n} times.",
  upOne: "<b>{pitch}</b> is one step up: press {k:cursor-up} once.",
  there: "That is where the ring is.",
};

// The lengths as the guide names them beside the cursor: the names the
// keys for them already go by.
const FIRST_SCORE_LENGTHS = {
  whole: "Whole note", half: "Half note", quarter: "Quarter note",
  eighth: "Eighth note", sixteenth: "Sixteenth note", "32nd": "Thirty-second note",
};

// firstScoreWords is everything the guide can say, for whoever puts it into
// another language to be held to.
function firstScoreWords() {
  const out = [];
  for (const step of FIRST_SCORE_STEPS) {
    out.push(step.title, ...step.text, ...step.todos.map((todo) => todo.say));
  }
  return out.concat(Object.values(FIRST_SCORE_NOTES), Object.values(FIRST_SCORE_WORDS),
    Object.values(FIRST_SCORE_LENGTHS));
}

// firstScoreKeys is a keystroke as keycaps: "Mod+Space" as Ctrl and Space.
//
// Mod is said as Ctrl with the space bar even on a Mac, where it would
// otherwise read as Command: Command and Space together belong to the
// system there and never reach a window, and Control does the same thing.
function firstScoreKeys(chord, mac) {
  let parts = String(chord).split("+");
  if (parts.length > 1 && parts[parts.length - 1] === "") parts = parts.slice(0, -2).concat("+");
  const key = parts[parts.length - 1];
  let mods = parts.slice(0, -1);
  if (/^[A-Z]$/.test(key) && !mods.includes("Shift")) mods = mods.concat("Shift");
  const caps = mods.map((m) => {
    if (m === "Mod") return mac && key !== "Space" ? "⌘" : "Ctrl";
    if (m === "Alt") return mac ? "⌥" : "Alt";
    if (m === "Shift") return "⇧";
    return m;
  });
  const named = {
    ArrowUp: "↑", ArrowDown: "↓", ArrowLeft: "←", ArrowRight: "→",
    Enter: "Enter", Space: "Space", Backspace: "⌫", Escape: "Esc",
  };
  caps.push(named[key] || (/^[a-z]$/.test(key) ? key.toUpperCase() : key));
  return caps.map((c) => "<kbd>" + c + "</kbd>").join("+");
}

// firstScoreSay puts a sentence into the language in force and fills in
// what it names: the keys, the menu entries, the pitch the cursor is on.
function firstScoreSay(text, fill) {
  const said = typeof t === "function" ? t(text) : text;
  return said.replace(/\{(k|m):([a-z0-9-]+)\}|\{l:([^}]+)\}|\{(\w+)\}/g,
    (whole, kind, name, label, word) => {
      if (kind === "k") return fill.key(name);
      if (kind === "m") return fill.menu(name);
      if (label) return "<b>" + fill.label(label) + "</b>";
      return word in fill ? fill[word] : whole;
    });
}

/* ---------- the panel ---------- */

const firstScore = {
  open: false,
  step: 0,
  // How far the guide has got, so going back to a step already done does
  // not send it forward again by itself.
  reached: 0,
  contents: null,
  infoSeen: null,
  fetching: false,
  fetchedAt: 0,
  played: false,
  // Whether the left hand's bar has been picked up whole, on the step that
  // copies it: what is asked for next depends on it, and by then the bar
  // has been let go of again.
  pickedUp: false,
  // What the editor has been asked to do while the guide is up and has
  // done, by the address it was asked at; and the last thing it said no
  // to, in its own words. See firstScoreHears.
  did: {},
  refused: "",
  // The step that was found done, and the timer taking the guide on.
  doneAt: -1,
  timer: 0,
  ticker: 0,
  ringer: 0,
  // Which windows were open the last time the panel was put on top.
  raisedFor: "",
  // Where the panel was dragged to, when it was.
  at: null,
  html: "",
  rings: new Map(),
  owner: "",
};

// What is kept between one page and the next: which step, and which score.
const FIRST_SCORE_KEPT = "gscore.firstscore";
// The cookie that says not to bring the guide up by itself. See
// firstScoreShowAtStart.
const FIRST_SCORE_COOKIE = "gscore_firstscore";

function firstScoreKept() {
  try {
    return JSON.parse(localStorage.getItem(FIRST_SCORE_KEPT) || "null");
  } catch (_) {
    return null;
  }
}

function firstScoreKeep() {
  try {
    if (!firstScore.open) localStorage.removeItem(FIRST_SCORE_KEPT);
    else {
      localStorage.setItem(FIRST_SCORE_KEPT, JSON.stringify({
        step: firstScore.step, reached: firstScore.reached, owner: firstScore.owner,
      }));
    }
  } catch (_) {
    /* a private window keeps nothing; the guide still runs */
  }
}

// firstScoreLook is what the page is showing just now, for the questions
// that are about the window and not the score: which dialog is open, what
// is typed in it, where the cursor is.
function firstScoreLook() {
  const sel = state.selection;
  const open = Array.from(document.querySelectorAll("dialog[open]")).map((d) => d.id);
  const typed = (id) => (document.getElementById(id)?.textContent || "").trim();
  return {
    sel: sel ? {
      part: sel.part, measure: sel.measure, bar: !!sel.bar,
      // A note picked up, as against a cursor standing in a bar.
      picked: sel.ref !== null && sel.ref !== undefined && !sel.bar,
    } : null,
    multi: (state.multi || []).length,
    tool: state.tool ? { duration: state.tool.duration, dots: state.tool.dots } : null,
    cursor: sel && !sel.bar ? pitchAtCursor() : "",
    // The window on top, which is the one the next thing to do is in.
    open: open[open.length - 1] || "",
    opened: open.join(" "),
    filter: document.getElementById("setup-filter")?.value || "",
    picked: document.getElementById("setup-pick")?.value || "",
    chosen: document.querySelectorAll("#setup-chosen option").length,
    slider: Number(document.getElementById("keysig-slider")?.value),
    tab: document.getElementById("score-setup")?.dataset.tab || "",
    titleTyped: typed("score-about-title"),
    composerTyped: typed("score-about-composer"),
    played: firstScore.played,
    pickedUp: firstScore.pickedUp,
    did: firstScore.did,
    // A new score would open in another tab: this one has work in it.
    elsewhere: !!tabsHost && state.info && state.info.pristine === false &&
      !firstScoreIs.blank(firstScoreRead(state.info, null)),
  };
}

// firstScoreAway is how many lines and spaces the cursor is from a pitch on
// the staff it stands in: below zero when the pitch is under it.
function firstScoreAway(pitch) {
  const sel = state.selection;
  if (!sel || sel.bar) return null;
  const step = firstScoreStep(pitch, state.info?.parts?.[sel.part]?.clef);
  return step === null ? null : step - (sel.step ?? 0);
}

// firstScoreMenuPath is a menu entry as the way to it: Score ▸ Score setup…
function firstScoreMenuPath(action) {
  const item = document.querySelector(`#menubar [data-action="${action}"]`);
  if (!item) return action;
  const words = [];
  const menu = item.closest(".menu");
  if (menu) words.push((menu.querySelector(".menu-title")?.textContent || "").trim());
  const sub = item.closest(".submenu");
  if (sub) words.push((sub.querySelector(".submenu-title span")?.textContent || "").trim());
  words.push((item.querySelector("span")?.textContent || "").trim());
  return '<span class="firstscore-path">' +
    words.filter(Boolean).map(escapeHTML).join(" ▸ ") + "</span>";
}

function firstScoreFill() {
  const mac = navigator.platform.startsWith("Mac");
  const now = state.selection && !state.selection.bar ? pitchAtCursor() : "";
  return {
    key: (id) => {
      const b = KEY_BINDINGS.find((k) => k.id === id);
      return b ? firstScoreKeys(keyFor(b), mac) : id;
    },
    menu: firstScoreMenuPath,
    // A word the window shows, as the window shows it.
    label: (words) => escapeHTML(t(words)),
    now,
    shift: "<kbd>⇧</kbd>",
    length: t(FIRST_SCORE_LENGTHS[state.tool?.duration] || state.tool?.duration || ""),
  };
}

// firstScoreBuild makes the panel and the ring, once.
function firstScoreBuild() {
  let box = document.getElementById("firstscore");
  if (box) return box;
  box = document.createElement("aside");
  box.id = "firstscore";
  box.setAttribute("aria-live", "polite");
  // Its own layer where the browser has one, so that it stays above the
  // windows the steps open: the instructions for a dialog are no use
  // behind it.
  if (typeof box.showPopover === "function") box.setAttribute("popover", "manual");
  box.innerHTML =
    '<div id="firstscore-head"><span id="firstscore-count"></span>' +
    '<button type="button" id="firstscore-close">✕</button></div>' +
    '<h2 id="firstscore-title"></h2>' +
    '<div id="firstscore-body"></div>' +
    '<div id="firstscore-foot">' +
    '<label id="firstscore-off-label"><input type="checkbox" id="firstscore-off"> <span></span></label>' +
    '<span class="firstscore-buttons"><button type="button" id="firstscore-back"></button>' +
    '<button type="button" id="firstscore-next" class="primary"></button></span></div>';
  document.body.appendChild(box);

  // A button pressed here keeps the keyboard otherwise: Space is the key
  // that writes a note, and with Next still holding it the next press of
  // Space would be Next again.
  const letGo = () => {
    const a = document.activeElement;
    if (a && box.contains(a)) a.blur();
  };
  box.querySelector("#firstscore-close").addEventListener("click", () => firstScoreClose());
  box.querySelector("#firstscore-back").addEventListener("click", () => {
    firstScoreGo(firstScore.step - 1);
    letGo();
  });
  box.querySelector("#firstscore-next").addEventListener("click", () => {
    if (FIRST_SCORE_STEPS[firstScore.step].end) firstScoreClose();
    else firstScoreGo(firstScore.step + 1);
    letGo();
  });
  box.querySelector("#firstscore-off").addEventListener("change", (e) => {
    void firstScoreShowAtStart(!e.target.checked);
    letGo();
  });
  firstScoreDrags(box);
  return box;
}

// firstScoreDrags lets the panel be moved by its top edge: it sits over the
// corner of the window, and now and then what is wanted is under it.
function firstScoreDrags(box) {
  const head = box.querySelector("#firstscore-head");
  let from = null;
  head.addEventListener("pointerdown", (e) => {
    if (e.target.closest("button")) return;
    const r = box.getBoundingClientRect();
    from = { x: e.clientX - r.left, y: e.clientY - r.top };
    head.setPointerCapture(e.pointerId);
    e.preventDefault();
  });
  head.addEventListener("pointermove", (e) => {
    if (!from) return;
    const r = box.getBoundingClientRect();
    const x = Math.max(4, Math.min(window.innerWidth - r.width - 4, e.clientX - from.x));
    const y = Math.max(4, Math.min(window.innerHeight - 40, e.clientY - from.y));
    firstScore.at = { x, y };
    firstScorePlace(box);
  });
  const drop = () => { from = null; };
  head.addEventListener("pointerup", drop);
  head.addEventListener("pointercancel", drop);
}

function firstScorePlace(box) {
  if (!firstScore.at) return;
  // Kept on the screen: a step with more to say is a taller panel.
  const r = box.getBoundingClientRect();
  const y = Math.max(4, Math.min(firstScore.at.y, window.innerHeight - r.height - 8));
  box.style.left = firstScore.at.x + "px";
  box.style.top = y + "px";
  box.style.right = "auto";
  box.style.bottom = "auto";
}

// firstScoreDodge moves the panel off the thing it is pointing at: a ring
// round a button the panel is covering shows nobody where to click.
function firstScoreDodge(box, rect) {
  if (!rect) return;
  const b = box.getBoundingClientRect();
  const over = (x, y) => !(rect.left > x + b.width || rect.left + rect.width < x ||
    rect.top > y + b.height || rect.top + rect.height < y);
  if (!over(b.left, b.top)) return;
  const edge = 18, W = window.innerWidth, H = window.innerHeight;
  // The corners, its own first.
  const free = [
    [W - b.width - edge, H - b.height - 40], [edge, H - b.height - 40],
    [W - b.width - edge, 56], [edge, 56],
  ].find(([x, y]) => !over(x, y));
  if (!free) return;
  firstScore.at = { x: Math.max(4, free[0]), y: Math.max(4, free[1]) };
  firstScorePlace(box);
}

// firstScoreRaise puts the panel on top of whatever window has just opened.
function firstScoreRaise(box, opened) {
  if (typeof box.showPopover !== "function") {
    box.hidden = false;
    return;
  }
  const up = box.matches(":popover-open");
  if (up && firstScore.raisedFor === opened) return;
  firstScore.raisedFor = opened;
  try {
    if (up) box.hidePopover();
    box.showPopover();
  } catch (_) {
    box.removeAttribute("popover"); // an engine that has the word and not the thing
  }
}

/* ---------- the ring ---------- */

// firstScoreRingIn is the ring drawn in a document: this one, or the page
// holding the tabs, where the menus are.
function firstScoreRingIn(doc) {
  let ring = firstScore.rings.get(doc);
  if (ring && ring.isConnected) return ring;
  // One to a page: the page holding the tabs is every tab's, and the guide
  // that went on in another tab draws with the ring the first one made.
  ring = doc.getElementById("firstscore-ring");
  if (ring) {
    firstScore.rings.set(doc, ring);
    return ring;
  }
  ring = doc.createElement("div");
  ring.id = "firstscore-ring";
  // Styled here and not in the stylesheet, because the page holding the
  // tabs has a stylesheet of its own.
  ring.style.cssText =
    "position:fixed;inset:auto;margin:0;padding:0;box-sizing:border-box;" +
    "border:3px solid #2f8fd8;border-radius:8px;background:transparent;" +
    "box-shadow:0 0 0 4px rgba(47,143,216,.28);pointer-events:none;" +
    "z-index:2147483000;overflow:visible;display:none;";
  if (doc === document && typeof ring.showPopover === "function") ring.setAttribute("popover", "manual");
  doc.body.appendChild(ring);
  if (typeof ring.animate === "function") {
    ring.animate([{ opacity: 1 }, { opacity: 0.45 }, { opacity: 1 }],
      { duration: 1400, iterations: Infinity });
  }
  firstScore.rings.set(doc, ring);
  return ring;
}

function firstScoreHideRings(keep) {
  for (const [doc, ring] of firstScore.rings) {
    if (doc === keep) continue;
    ring.style.display = "none";
    try { if (ring.matches(":popover-open")) ring.hidePopover(); } catch (_) { /* not one */ }
  }
}

// firstScoreMenuTarget is the thing to click to get to a menu entry: the
// entry itself while its menu is open, and the menu's name while it is not.
// Null where the menus are the system's own and no page can see them.
function firstScoreMenuTarget(action) {
  const own = document.querySelector(`#menubar [data-action="${action}"]`);
  if (!own) return null;
  let bar = null;
  if (!document.documentElement.classList.contains("native-menu")) {
    bar = document.getElementById("menubar");
  } else if (tabsHost && !nativeApplication()) {
    try {
      bar = window.parent.document.getElementById("menubar");
    } catch (_) {
      bar = null;
    }
  }
  if (!bar || bar.hidden) return null;
  const shown = (el) => {
    if (!el) return false;
    const r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0;
  };
  const item = bar.querySelector(`[data-action="${action}"]`);
  if (shown(item)) return item;
  const at = Array.from(document.querySelectorAll("#menubar .menu")).indexOf(own.closest(".menu"));
  const theirs = Array.from(bar.querySelectorAll(".menu"))[at];
  if (!theirs) return null;
  const sub = own.closest(".submenu");
  if (sub && theirs.classList.contains("open")) {
    const label = (sub.querySelector(".submenu-title span")?.textContent || "").trim();
    const title = Array.from(theirs.querySelectorAll(".submenu-title"))
      .find((b) => (b.querySelector("span")?.textContent || "").trim() === label);
    if (shown(title)) return title;
  }
  return theirs.querySelector(".menu-title");
}

// firstScoreSpot is where on the page a place in the music is: a bar, the
// band over a bar, a note.
function firstScoreSpot(want) {
  const svg = currentSVG();
  if (!svg) return null;
  const r = svg.getBoundingClientRect();
  const z = state.zoom;
  const box = (x0, y0, x1, y1) => ({
    left: r.left + x0 * z, top: r.top + y0 * z, width: (x1 - x0) * z, height: (y1 - y0) * z,
  });
  if (want.band !== undefined) {
    const s = (state.strips || []).find((b) => b.measure === want.band);
    return s ? box(s.x0, s.top, s.x1, s.bottom) : null;
  }
  if (want.pitch) {
    // Where the cursor will be standing when it is on that pitch: across
    // the bar where it is now, at the height of the line or space.
    const sel = state.selection;
    if (!sel || sel.bar) return null;
    const h = (state.hits || []).find((b) => b.part === sel.part && b.measure === sel.measure);
    const step = h ? firstScoreStep(want.pitch, h.clef || state.info?.parts?.[sel.part]?.clef) : null;
    if (step === null) return null;
    // Along the bar as drawInsertCursor puts it, in app.js.
    const els = h.elements || [];
    const next = els.find((e) => e.index === sel.at && (e.voice || 0) === (sel.voice || 0));
    const x = next ? next.x - 0.9
      : els.length ? els[els.length - 1].x + els[els.length - 1].width + 1.1 : h.x0 + 1;
    const y = h.staffTop + staffHeightOf(h) - step / 2;
    return box(x - 1.05, y - 0.8, x + 1.05, y + 0.8);
  }
  const [part, measure, index] = want.bar || want.note;
  const h = (state.hits || []).find((b) => b.part === part && b.measure === measure);
  if (!h) return null;
  if (want.bar) return box(h.x0, h.staffTop - 0.6, h.x1, h.staffTop + staffHeightOf(h) + 0.6);
  const el = (h.elements || [])[index];
  if (!el) return null;
  const top = Math.min(el.y, el.y2 ?? el.y), bottom = Math.max(el.y, el.y2 ?? el.y);
  return box(el.x - 0.5, top - 1.1, el.x + 1.9, bottom + 1.1);
}

// firstScoreRing draws the ring round the thing to click, or takes it away,
// and says where on this page it drew it.
function firstScoreRing(want) {
  let doc = document, rect = null;
  if (want && want.menu) {
    const el = firstScoreMenuTarget(want.menu);
    if (el) {
      doc = el.ownerDocument;
      rect = el.getBoundingClientRect();
    }
  } else if (want && want.el) {
    let el = document.querySelector(want.el);
    let r = el ? el.getBoundingClientRect() : null;
    // An entry in a list has no box of its own in every engine; the list
    // it is in does.
    if ((!r || r.width === 0) && want.or) {
      el = document.querySelector(want.or);
      r = el ? el.getBoundingClientRect() : null;
    }
    if (r && r.width > 0) rect = r;
  } else if (want) {
    rect = firstScoreSpot(want);
  }
  firstScoreHideRings(rect ? doc : null);
  if (!rect) return null;
  const ring = firstScoreRingIn(doc);
  const pad = 4;
  ring.style.left = (rect.left - pad) + "px";
  ring.style.top = (rect.top - pad) + "px";
  ring.style.width = (rect.width + 2 * pad) + "px";
  ring.style.height = (rect.height + 2 * pad) + "px";
  ring.style.display = "block";
  if (ring.hasAttribute("popover")) {
    // Above the window the thing is in, the same way the panel is.
    const up = ring.matches(":popover-open");
    if (!up || ring.dataset.raisedFor !== firstScore.raisedFor) {
      ring.dataset.raisedFor = firstScore.raisedFor;
      try {
        if (up) ring.hidePopover();
        ring.showPopover();
      } catch (_) {
        ring.removeAttribute("popover");
      }
    }
  }
  return doc === document ? rect : null;
}

/* ---------- running it ---------- */

// firstScoreDraw says the step the guide is on, with what is done ticked.
function firstScoreDraw() {
  if (!firstScore.open) return;
  const box = firstScoreBuild();
  const step = FIRST_SCORE_STEPS[firstScore.step];
  const ui = firstScoreLook();
  const c = firstScoreRead(state.info, firstScore.contents, ui);
  const fill = firstScoreFill();
  const say = (s) => firstScoreSay(s, fill);

  const done = !!step.done && step.done(c);
  // The first thing not yet done is the thing to do now.
  let current = -1;
  const ticks = step.todos.map((todo, i) => {
    const later = step.todos.slice(i + 1).some((o) => o.ok && o.ok(c));
    const ok = done || (todo.ok ? todo.ok(c) : later);
    if (!ok && current < 0) current = i;
    return ok;
  });

  let html = step.text.map((p) => "<p>" + say(p) + "</p>").join("");
  if (step.todos.length) {
    html += '<ol id="firstscore-todos">' + step.todos.map((todo, i) =>
      `<li class="${ticks[i] ? "done" : i === current ? "now" : ""}">` + say(todo.say) + "</li>").join("") + "</ol>";
  }
  const note = step.note ? step.note(c) : "";
  if (note) html += '<p class="firstscore-note">' + say(note) + "</p>";
  // What the editor said no to, in its own words: a step that does not
  // tick is otherwise a step that seems to be ignoring what was done.
  if (firstScore.refused && !done) {
    html += '<p class="firstscore-note">' +
      say(FIRST_SCORE_WORDS.refused).replace("{said}", escapeHTML(firstScore.refused)) + "</p>";
  }
  // Where the cursor has to be for the thing to do now, if it says.
  const pitch = !done && current >= 0 ? step.todos[current].pitch : "";
  if (step.cursor && !done) {
    let line = say(ui.cursor ? FIRST_SCORE_WORDS.cursor : FIRST_SCORE_WORDS.nocursor);
    const away = pitch && ui.cursor ? firstScoreAway(pitch) : null;
    if (away !== null) {
      const words = away === 0 ? FIRST_SCORE_WORDS.there
        : away === -1 ? FIRST_SCORE_WORDS.downOne : away === 1 ? FIRST_SCORE_WORDS.upOne
          : away < 0 ? FIRST_SCORE_WORDS.down : FIRST_SCORE_WORDS.up;
      line += " " + say(words).replaceAll("{pitch}", pitch).replaceAll("{n}", String(Math.abs(away)));
    }
    html += '<p class="firstscore-cursor">' + line + "</p>";
  }
  // Where the menus are the system's, nothing here can point at them.
  if (!done && step.ring && (step.ring(c) || {}).menu && !firstScoreMenuTarget(step.ring(c).menu)) {
    html += '<p class="firstscore-cursor">' + say(FIRST_SCORE_WORDS.menus) + "</p>";
  }
  if (done) html += '<p id="firstscore-done">✓ ' + say(FIRST_SCORE_WORDS.done) + "</p>";

  const last = FIRST_SCORE_STEPS.length - 1;
  const head = firstScore.step === 0 ? "" : say(FIRST_SCORE_WORDS.count)
    .replace("{n}", String(firstScore.step)).replace("{total}", String(last));
  const next = step.start ? FIRST_SCORE_WORDS.start : step.end ? FIRST_SCORE_WORDS.finish
    : done ? FIRST_SCORE_WORDS.next : FIRST_SCORE_WORDS.skip;
  const all = [head, step.title, html, next, t(FIRST_SCORE_WORDS.back)].join("\u0001");
  // Written only when it has changed: a panel redrawn three times a second
  // cannot have its words selected, or its box ticked.
  if (all !== firstScore.html) {
    firstScore.html = all;
    box.querySelector("#firstscore-count").textContent = head;
    box.querySelector("#firstscore-title").textContent = t(step.title);
    box.querySelector("#firstscore-body").innerHTML = html;
    const nextBtn = box.querySelector("#firstscore-next");
    nextBtn.textContent = t(next);
    nextBtn.classList.toggle("primary", done || !!step.start || !!step.end);
    const back = box.querySelector("#firstscore-back");
    back.textContent = t(FIRST_SCORE_WORDS.back);
    back.hidden = firstScore.step === 0;
    box.querySelector("#firstscore-close").setAttribute("aria-label", t(FIRST_SCORE_WORDS.close));
    box.querySelector("#firstscore-close").title = t(FIRST_SCORE_WORDS.close);
    box.querySelector("#firstscore-off-label span").textContent = t(FIRST_SCORE_WORDS.off);
  }
  firstScorePlace(box);
  firstScoreRaise(box, ui.opened);
  // Round the thing to click; and with nothing to click, round the place
  // on the staff the cursor has to go.
  let want = done || !step.ring ? null : step.ring(c);
  if (!want && pitch) want = { pitch };
  firstScoreDodge(box, firstScoreRing(want));

  // Done for the first time: on to the next, after a moment to see the tick.
  if (done && !step.end && firstScore.step >= firstScore.reached && firstScore.doneAt !== firstScore.step) {
    firstScore.doneAt = firstScore.step;
    const from = firstScore.step;
    clearTimeout(firstScore.timer);
    firstScore.timer = setTimeout(() => {
      if (firstScore.open && firstScore.step === from) firstScoreGo(from + 1);
    }, 1300);
  }
}

// firstScoreTick looks again: at the score when it has changed, and at the
// window every time.
function firstScoreTick() {
  if (!firstScore.open) return;
  const step = FIRST_SCORE_STEPS[firstScore.step];
  if (step.id === "play" && state.playing) firstScore.played = true;
  const sel = state.selection;
  if (step.id === "copy" && sel && sel.bar && sel.part === 1 && sel.measure === 1) {
    firstScore.pickedUp = true;
  }
  // Asked again when the editor has looked at the score again, which it
  // does after nearly every change — and every couple of seconds on a step
  // that writes music, for the changes after which it does not.
  const stale = step.music && Date.now() - firstScore.fetchedAt > 2000;
  if ((state.info !== firstScore.infoSeen || stale) && !firstScore.fetching) {
    const seen = state.info;
    firstScore.fetching = true;
    firstScore.fetchedAt = Date.now();
    fetch("/api/contents")
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (d) {
          firstScore.contents = d;
          firstScore.infoSeen = seen;
        }
      })
      .catch(() => { /* asked again at the next look */ })
      .finally(() => {
        firstScore.fetching = false;
        firstScoreDraw();
      });
  }
  firstScoreDraw();
}

function firstScoreGo(to) {
  const last = FIRST_SCORE_STEPS.length - 1;
  firstScore.step = Math.max(0, Math.min(last, to));
  firstScore.reached = Math.max(firstScore.reached, firstScore.step);
  firstScore.doneAt = -1;
  clearTimeout(firstScore.timer);
  if (FIRST_SCORE_STEPS[firstScore.step].id === "play") firstScore.played = false;
  firstScore.pickedUp = false;
  firstScore.refused = "";
  firstScoreKeep();
  firstScoreDraw();
}

// firstScoreOpen brings the guide up at a step.
function firstScoreOpen(step, reached) {
  const box = firstScoreBuild();
  firstScore.open = true;
  firstScore.step = step || 0;
  firstScore.reached = Math.max(reached || 0, firstScore.step);
  firstScore.doneAt = -1;
  firstScore.html = "";
  firstScore.raisedFor = "\u0000";
  firstScore.infoSeen = null;
  firstScore.owner = tabSession || "default";
  firstScore.did = {};
  firstScore.refused = "";
  box.hidden = false;
  box.querySelector("#firstscore-off").checked = !firstScoreShownAtStart();
  firstScoreKeep();
  clearInterval(firstScore.ticker);
  firstScore.ticker = setInterval(firstScoreTick, 300);
  firstScoreTick();
}

function firstScoreClose(quietly) {
  firstScore.open = false;
  clearInterval(firstScore.ticker);
  clearTimeout(firstScore.timer);
  firstScoreHideRings(null);
  const box = document.getElementById("firstscore");
  if (box) {
    try { if (box.matches(":popover-open")) box.hidePopover(); } catch (_) { /* not one */ }
    box.hidden = true;
  }
  // Carried on in another tab: what is kept is that tab's now.
  if (!quietly) firstScoreKeep();
}

/* ---------- whether it comes up by itself ---------- */

// firstScoreCookieSays reads the box out of a page's cookies: "off" when
// it was ticked, "on" when it was unticked again, and nothing where it has
// never been touched.
function firstScoreCookieSays(cookies) {
  for (const one of String(cookies || "").split(";")) {
    const [name, value] = one.trim().split("=");
    if (name === FIRST_SCORE_COOKIE) return value === "off" ? "off" : "on";
  }
  return "";
}

// firstScoreCookie is the cookie that keeps the box, as it is written.
//
// For a year, which is as long as a browser will keep one a page wrote — a
// good many keep it for less, so it is written again on every visit while
// it says off. Kept to the folder gscore is served from, because a site
// that puts the editor at /app/ has other pages that have no use for it;
// and marked for a secure page where the page is one.
function firstScoreCookie(show, path, secure) {
  return FIRST_SCORE_COOKIE + "=" + (show ? "on" : "off") +
    "; Max-Age=31536000; Path=" + (String(path || "/").replace(/[^/]*$/, "") || "/") +
    "; SameSite=Lax" + (secure ? "; Secure" : "");
}

function firstScoreShownAtStart() {
  try {
    if (firstScoreCookieSays(document.cookie) === "off") return false;
  } catch (_) {
    /* a page that may keep no cookies; the settings say */
  }
  return state.firstScore !== false;
}

// firstScoreShowAtStart remembers the box, in two places.
//
// In a cookie, which is what lasts where gscore is a page on a web site:
// the editor there is the whole program running in the browser, with no
// settings file behind it, and everything it is told is gone when the page
// is. And with the settings, which is what lasts in the application, whose
// page is at a different address every time it starts.
async function firstScoreShowAtStart(show) {
  state.firstScore = show;
  try {
    document.cookie = firstScoreCookie(show, location.pathname, location.protocol === "https:");
  } catch (_) {
    /* kept by the settings alone */
  }
  try {
    await fetch("/api/settings?firstScore=" + (show ? "1" : "0"), { method: "POST" });
  } catch (_) {
    /* kept by the page alone */
  }
}

// firstScoreStart is Help ▸ Write your first score: from the beginning,
// whenever it is asked for.
function firstScoreStart() {
  firstScoreOpen(0, 0);
}

// firstScoreBoot is the page coming up: the guide carries on where a new
// score was opened for it, comes back after a reload, or — the first time,
// on an empty score — begins.
function firstScoreBoot() {
  if (state.player || state.readOnly) return;
  // Nor on a phone: the guide teaches the keyboard and the menus, and the
  // phone layout has neither. What was kept of it waits for the desktop.
  if (typeof onPhone === "function" && onPhone()) return;
  const info = state.info || {};
  const mine = tabSession || "default";
  const kept = firstScoreKept();
  const blank = firstScoreIs.blank(firstScoreRead(info, null));
  if (kept && typeof kept.step === "number") {
    const at = FIRST_SCORE_STEPS[kept.step];
    // The step that asks for a new score, and this is the new score: the
    // guide was waiting in another tab for exactly this.
    if (at && at.id === "new" && blank) {
      firstScoreOpen(kept.step, kept.reached);
      return;
    }
    // This score's own guide, over a reload of the page.
    if (at && kept.owner === mine && !info.pristine) {
      firstScoreOpen(kept.step, kept.reached);
      return;
    }
    // Left over from another day.
    if (kept.owner === mine) {
      try { localStorage.removeItem(FIRST_SCORE_KEPT); } catch (_) { /* nothing kept */ }
    }
  }
  // Told not to: the cookie is written again, so that it lasts from this
  // visit and not from the day the box was ticked.
  try {
    if (firstScoreCookieSays(document.cookie) === "off") {
      document.cookie = firstScoreCookie(false, location.pathname, location.protocol === "https:");
    }
  } catch (_) {
    /* no cookies here */
  }
  // By itself only on the empty score gscore starts with, and only in the
  // first tab: a file somebody opened is what they came for.
  if (!firstScoreShownAtStart() || !info.pristine || tabSession) return;
  if (new URLSearchParams(location.search).get("run")) return;
  firstScoreOpen(0, 0);
}

// firstScoreHears notes what the editor is asked to change while the guide
// is up, and what it answers: done, at that address, or no and why.
//
// Every change goes to the server as a POST through fetch, so listening
// there is listening to all of them without touching any. Nothing is
// altered on the way: the answer is handed on as it came, and what a
// refusal said is read from a copy.
function firstScoreHears(url, answer) {
  const at = String(url).split("?")[0];
  answer.then((res) => {
    if (res.ok) {
      firstScore.did[at] = true;
      firstScore.refused = "";
      return null;
    }
    return res.clone().text().then((said) => { firstScore.refused = said.trim(); });
  }).catch(() => { /* the editor says so itself */ });
}

if (typeof window !== "undefined" && typeof window.fetch === "function") {
  const fetchAsBefore = window.fetch.bind(window);
  window.fetch = (input, init) => {
    const answer = fetchAsBefore(input, init);
    if (firstScore.open && typeof input === "string" && init && init.method === "POST" &&
        input.startsWith("/api/")) {
      firstScoreHears(input, answer);
    }
    return answer;
  };
}

// Another tab took the guide on: this one puts its panel away.
if (typeof window !== "undefined" && window.addEventListener) {
  window.addEventListener("storage", (e) => {
    if (e.key !== FIRST_SCORE_KEPT || !firstScore.open) return;
    const kept = firstScoreKept();
    if (kept && kept.owner !== firstScore.owner) firstScoreClose(true);
  });
}
