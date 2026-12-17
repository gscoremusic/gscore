/*
 * app-console.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The script console.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- the script console ---------- */

// A place to write a program that writes music.
//
// A piece built from a process — a row, an isorhythm, a phase, a canon at
// the fifth — is a piece nobody wants to type out twice. The process is the
// thought; the notes are its output. So this is a console, and what it
// gives you is a dozen words and JavaScript's own loops and conditions: the
// power is in the language, which everybody already has, and not in a music
// language nobody has ever written in.
//
// Four things make it a tool rather than a liability, and each of them is
// here on purpose.
//
//   - The verbs are few. Eight of them and one that takes a line of the
//     typing language, which is how anything not worth a verb is reached.
//   - Everything one script writes is one undo. A script of two hundred
//     notes that came back two hundred presses at a time is a script
//     nobody would dare run.
//   - There is a budget. A loop that writes for ever stops, and says so.
//   - Nothing in a file ever runs by itself. A score carries its scripts
//     and opening it shows them, unrun. A document that executes code on
//     being opened is a document that can attack whoever opens it, which
//     is the mistake Word made and spent a decade undoing.

// consoleBudget is how much one script may write, and how long it may take
// about it.
//
// The count catches a loop that writes for ever; the clock catches one that
// writes slowly for ever. Neither catches a loop that calls nothing at all
// — "while (true) {}" will hang the page the same way it would in any
// browser console — and the help says so rather than pretending otherwise.
const consoleBudget = { steps: 4000, ms: 3000 };

// consoleVerbs builds the words a script is given.
//
// They are synchronous and they queue: calling note() writes nothing, it
// remembers that a note was asked for, and the whole queue is sent in order
// once the script has finished. That is what lets a script read as music
// rather than as plumbing —
//
//     for (const p of row) note(p, 8);
//
// — with no await anywhere to forget. The cost is that what a script reads
// is the score as it stood when the script began, which is said plainly in
// the help.
// given is everything else that was read before the script ran: what the
// person had picked up, and what the server says a chord is made of. Both
// are read once for the same reason the music is — the verbs are
// synchronous, and a synchronous verb cannot go and ask.
// drawings is where draw() puts its pictures, beside said: both are what the
// script has to show when it has finished, and they are shown together.
function consoleVerbs(out, said, read, question, given, drawings = []) {
  const picked = given && given.picked ? given.picked : null;
  const chords = given && given.chords ? given.chords : null;
  const started = Date.now();
  // How many staves the script has asked for so far, so that staff() can
  // say which number the next one will be without waiting to find out.
  let made = 0;
  // How long a question has been on the screen.
  //
  // The clock is on what the script does, not on how long somebody takes
  // to answer it. Without this, a script that asks two questions is stopped
  // for running too long while the person it asked is still reading the
  // first one — which is the one script in the editor that cannot possibly
  // be in a loop, because it is waiting for them.
  let waited = 0;
  // When the progress bar was last drawn, so that a script calling for it
  // every bar of a long score hands back a frame a few times a second
  // rather than a few thousand times.
  let drawn = 0;
  // A score that has just been made is one staff with nothing on it. A
  // script writing for four instruments should finish with four staves and
  // not five, so the first one it asks for moves into the staff that is
  // already there rather than standing beside it. Only a brand new score:
  // an empty staff somebody put in the middle of their own music is a staff
  // they meant to have.
  const spare = (read.staves || []).length === 1 &&
    ((read.staves[0] || {}).bars || []).every((b) => b.every((n) => n.rest));
  const spend = () => {
    if (out.length >= consoleBudget.steps) {
      throw new Error(`a script may write ${consoleBudget.steps} things; ` +
        `this one is still going`);
    }
    if (Date.now() - started - waited > consoleBudget.ms) {
      throw new Error("this script has been running too long and was stopped");
    }
  };
  const lengthOf = (len) => {
    if (len === undefined || len === null) return undefined;
    const name = typeLengths[Number(len)];
    if (!name) throw new Error(`${len} is not a note length`);
    return name;
  };

  return {
    // write takes a line of the typing language, which is how everything
    // the verbs do not cover is reached: marks, barlines, commands.
    write(line) {
      spend();
      out.push({ do: "line", line: String(line) });
    },
    // run does one of the editor's own commands, by the name the
    // shortcuts window lists it under: run("tie"), run("beam"),
    // run("artic-staccato"). The start of what it is called will do, the
    // same way the typing bar takes it.
    //
    // This is most of what a plug-in elsewhere is made of. Everything the
    // editor can do to the music is already written and named, and a
    // script that could not reach it would be reduced to asking the
    // server for each of them again in its own words.
    //
    // Which commands is decided where the commands are, not here: the
    // file, undo, playing and the window are not a script's to run, and
    // the reason is written beside the rule.
    run(name) {
      spend();
      const want = String(name).trim().toLowerCase();
      if (!want) throw new Error("run needs the name of a command");
      // Looked up now rather than when the queue is written, so that a
      // misspelled command is an error where it was written and nothing
      // has been done to the score yet.
      const cmd = commandNamed(want);
      if (!cmd) throw new Error(`there is no command called ${want}`);
      const why = scriptRefusal(cmd);
      if (why) throw new Error(why);
      out.push({ do: "run", name: cmd.id });
    },
    note(pitch, len) {
      spend();
      out.push({ do: "note", pitch: String(pitch), dur: lengthOf(len) });
    },
    rest(len) {
      spend();
      out.push({ do: "rest", dur: lengthOf(len) });
    },
    chord(pitches, len) {
      spend();
      const all = [].concat(pitches).map(String);
      if (!all.length) throw new Error("a chord needs notes in it");
      out.push({ do: "chord", pitches: all, dur: lengthOf(len) });
    },
    // measure reads what is written on a bar rather than in it: the clef,
    // the key, the meter, the rehearsal mark, the tempo, the barline
    // that closes it.
    //
    // Separate from notes() because they are separate questions. "Which
    // bars have no dynamic" walks the notes; "which bars are marked a
    // tempo" does not look at a note at all.
    // Called measure and not bar because bar() already writes one. The
    // two words mean the same thing and the score model uses this one.
    measure(n, staff) {
      const staves = read.staves || [];
      const si = staff === undefined
        ? (state.selection?.part ?? 0)
        : Math.max(0, Math.trunc(Number(staff)) - 1);
      const bi = Math.max(0, Math.trunc(Number(n)) - 1);
      const got = (staves[si]?.measures || [])[bi];
      if (!got) return null;
      // A copy, so a script may do as it likes with what it is given.
      return { ...got, notes: got.notes.map((x) => ({ ...x })) };
    },
    // draw puts a picture in what the script has to show, under what it
    // has said. A drawing and a caption: draw(svg, "Bar 12").
    //
    // Because a great deal of what a script finds out is not a sentence. A
    // flute fingering is a row of circles, some of them filled in; a chart
    // of where the parallel fifths are is a row of bars; a key map is a
    // colour. Said in words — "Th 1 2 3 | 1 2 3 D#" — it is something to
    // decode rather than something to read, and a player reading it at the
    // stand has no time for that.
    //
    // SVG, because that is what the rest of the editor draws in and what
    // the window can show at any size. The markup goes in as the script
    // wrote it: a script is already running in this page and could reach
    // the window anyway, so what is kept here is a vocabulary, not a cage
    // — the promise gscore makes is that nothing runs until you have read
    // it, and that is a promise about running, not about drawing.
    draw(picture, caption) {
      spend();
      const svg = String(picture);
      if (!svg.trim()) throw new Error("draw needs something to draw");
      if (drawings.length >= 200) {
        throw new Error("a script may draw 200 pictures; this one is still going");
      }
      drawings.push({
        svg,
        caption: caption === undefined ? "" : String(caption),
      });
    },
    // progress says how far the script has got, as a bar in the console's
    // own window.
    //
    // await progress(i, n) — because of what the await is for. A script
    // runs on the same thread that draws the window, so a loop over two
    // and a half thousand bars holds the screen exactly as it was until it
    // finishes: a progress bar written without yielding is a progress bar
    // nobody ever sees move. The await hands the frame back, the bar is
    // drawn, and the script carries on.
    //
    // Called without the await it still works and still shows nothing
    // until the script next waits for something, which is honest enough:
    // it is the yielding that makes it visible, not the telling.
    //
    // The reading time is not the script's, the same way a question's is
    // not: a script stopped for having spent its three seconds drawing the
    // bar it was asked to draw would be a trap rather than a budget. What
    // is not given away is the counting — a frame is handed back at most
    // every fiftieth of a second, so a script calling this in a tight loop
    // is still a script on the clock.
    progress(done, total) {
      // Synchronously, before any promise: a script that calls this
      // without awaiting it should still be stopped by the budget, and a
      // throw inside a promise nobody waits for stops nothing.
      spend();
      const n = Math.max(0, Math.trunc(Number(done)) || 0);
      const all = total === undefined || total === null
        ? 0 : Math.max(0, Math.trunc(Number(total)) || 0);
      const now = Date.now();
      if (now - drawn < 50) return Promise.resolve();
      drawn = now;
      if (typeof showConsoleProgress === "function") {
        showConsoleProgress(n, all);
      }
      return new Promise((go) => {
        const back = () => {
          waited += Date.now() - now;
          go();
        };
        if (typeof requestAnimationFrame === "function") {
          requestAnimationFrame(back);
        } else {
          setTimeout(back, 0);
        }
      });
    },
    // selection is what the person picked up before pressing Run.
    //
    // The commonest shape a script has anywhere is "do this to what I have
    // selected", and without this a script can only be told about the
    // whole piece. It is what makes run() worth having too: a command acts
    // on the selection, so a script that walks a passage has to know where
    // the passage is.
    //
    // Nothing picked up gives back nothing, which is a script's cue to say
    // so rather than quietly going over the whole score.
    //
    // As it was when the script began, for the same reason the music is:
    // the verbs queue, and the cursor moves as the queue is written. A
    // script that wants to put it back where it found it says
    // at(was.bar, was.staff, was.at).
    selection() {
      if (!picked) return null;
      return {
        ...picked,
        from: picked.from ? { ...picked.from } : null,
        to: picked.to ? { ...picked.to } : null,
      };
    },
    // chordNotes says what a chord symbol is made of: chordNotes("Cmaj7")
    // is ["cn4", "en4", "gn4", "bn4"], ready to hand to chord().
    //
    // This is what makes a lead sheet playable from a script. Every verb
    // here could already write a chord; none of them could say which notes
    // "Bbm7b5" is, and working that out in the script means a table of
    // chord spellings in every script anybody writes.
    //
    // The second number is the octave the root goes in, four by default —
    // middle C's. Notes above the root climb out of it as they must, so
    // the ninth of a chord is in the octave above whatever its root is in.
    //
    // Spelled out, accidental or natural on every note, because the staff
    // it is going on may be in a key the script was not thinking in.
    // Nothing is guessed: a quality gscore does not know gives back
    // nothing rather than the triad somebody probably meant.
    chordNotes(symbol, octave) {
      if (!chords) {
        throw new Error("the chords could not be read from the score");
      }
      return chordNotesOf(symbol, octave, chords);
    },
    // latinSyllables divides a Latin word the way it is sung:
    // latinSyllables("alleluia") is ["al", "le", "lu", "ia"].
    //
    // Setting a text under music means knowing where the words break, and
    // a Mass is four hundred words to hyphenate before a note of it can be
    // typed. Latin divides by rule and English does not — heav-en and
    // bea-ver are the same shape — so this is Latin, and the name says so
    // rather than a comment somewhere saying so.
    //
    // Nothing is guessed. A word that cannot be Latin at all, and anything
    // that is not a word, comes back as nothing.
    latinSyllables(word) {
      return latinSyllables(word);
    },
    // staves lists what each staff is: its name, its instrument, the clef
    // and key and meter it starts in, and how far its written pitches sit
    // from what is heard. A script checking whether the clarinet goes
    // over its range has to know the staff is a clarinet.
    staves() {
      return (read.staves || []).map((st, i) => ({
        number: i + 1,
        name: st.name,
        instrument: st.instrument || "",
        clef: st.clef || "",
        key: st.key || "",
        time: st.time || "",
        transpose: st.transpose || 0,
        bars: (st.measures || []).length,
      }));
    },
    // step moves from the note before by an interval, which is how a
    // melody is thought about: up a third, down a step.
    step(n, len) {
      spend();
      out.push({ do: "step", interval: Math.trunc(Number(n)), dur: lengthOf(len) });
    },
    bar() {
      spend();
      out.push({ do: "bar" });
    },
    // staff adds a staff and gives back its number, so that at(bar, staff)
    // has something to be pointed at.
    //
    // The number is known before the staff exists, because staves are added
    // at the end in the order they are asked for. That is what lets the verb
    // queue with the rest of them instead of being the second thing in the
    // language a script has to await.
    staff(instrument, opts) {
      spend();
      const o = opts || {};
      made++;
      const take = spare && made === 1;
      out.push({
        do: "staff", take,
        instrument: String(instrument),
        name: o.name === undefined ? "" : String(o.name),
        clef: o.clef === undefined ? "" : String(o.clef),
      });
      return take ? 1 : (read.staves || []).length + made - (spare ? 1 : 0);
    },
    // drum names what to hit on a drum staff, where a line of the staff is
    // an instrument and not a pitch. By name — "snare drum", "hi-hat
    // closed" — or by its MIDI key, for whoever already thinks in those.
    drum(which, len) {
      spend();
      out.push({ do: "drum", which: String(which), dur: lengthOf(len) });
    },
    // key is the signature of the piece, counted in sharps or flats:
    // key(4) is four sharps, key(-3) is three flats.
    //
    // Set once for the piece and not per staff, because a signature is a
    // fact about the music — a part for an instrument in B-flat gets the
    // signature its own player reads for that key, which is a different
    // number, and the score works that out rather than the script.
    key(fifths) {
      spend();
      const n = Math.trunc(Number(fifths));
      if (!(n >= -7 && n <= 7)) {
        throw new Error(`${fifths} is not a key signature — \u22127 to 7`);
      }
      out.push({ do: "key", fifths: n });
    },
    // dynamic marks the note just written. Written after the note rather
    // than given to it, because that is where it goes in the music.
    dynamic(name) {
      spend();
      out.push({ do: "dynamic", name: String(name) });
    },
    // at moves the cursor to a bar, and with a third number to a place
    // inside it — how many things are before the cursor there, counted the
    // way selection() reports it. Without one it goes to the start of the
    // bar, which is where a script that is about to write wants it; with
    // one, at(was.bar, was.staff, was.at) is how a script that moved the
    // cursor puts it back where it found it.
    //
    // The fourth number is the voice, counted from one the way notes()
    // reports it: at(bar, staff, n.place, n.voice) stands just after that
    // note, in its own line, so dynamic() and run() act on it. Without one
    // the cursor stays in whatever line it was in, which in a bar of two
    // voices may be the other note at that place.
    at(bar, staff, place, voice) {
      spend();
      out.push({
        do: "at",
        bar: Math.max(0, Math.trunc(Number(bar)) - 1),
        staff: staff === undefined ? undefined : Math.max(0, Math.trunc(Number(staff)) - 1),
        place: place === undefined ? undefined : Math.max(0, Math.trunc(Number(place))),
        voice: voice === undefined ? undefined
          : Math.max(0, Math.min(3, Math.trunc(Number(voice)) - 1)),
      });
    },
    // pickUp picks notes up, the way clicking one or dragging over a
    // passage does: pickUp(n) for one, pickUp(list) for many, pickUp() to
    // put them down.
    // A note is one notes() or measure() gave back — it says its own staff,
    // bar, place and voice.
    //
    // Because most of what the editor does is done to what is picked up.
    // A script that could only stand the cursor after a note could mark
    // that note, and nothing else: a slur, a hairpin, a transposition or a
    // deletion is asked of a passage, and a script that has found the
    // passage has to be able to hold it the way a hand would.
    //
    // What is picked up when the script ends stays picked up, so a script
    // can also be the finding: pick up every G sharp and leave the rest to
    // whoever ran it. The cursor goes after the first note picked up, in
    // its line, as it does after a click.
    //
    // pickUp and not pick: pick is the name the samples and the console's
    // own examples give the helper that chooses at random, and a script's
    // words are names a script cannot declare again.
    pickUp(what) {
      spend();
      const list = what === undefined || what === null ? [] : [].concat(what);
      if (list.length > selectBudget) {
        throw new Error(`that is ${list.length} notes; ${selectBudget} is ` +
          "the most that can be picked up at once");
      }
      const notes = list.map((n) => {
        const bar = Math.trunc(Number(n && n.bar));
        const place = Math.trunc(Number(n && n.place));
        if (!(bar >= 1) || !(place >= 1)) {
          throw new Error("pickUp takes notes as notes() gives them back, " +
            "each with its bar and its place");
        }
        const staff = n.staff === undefined ? 1 : Math.trunc(Number(n.staff));
        const voice = n.voice === undefined ? 1 : Math.trunc(Number(n.voice));
        return {
          part: Math.max(0, staff - 1), measure: bar - 1, index: place - 1,
          voice: Math.max(0, Math.min(3, voice - 1)),
        };
      });
      out.push({ do: "pick", notes });
    },
    // notes reads a bar: what is written there, as it stood when the
    // script began.
    //
    // As it stood, because the verbs queue and nothing has been written
    // yet. A script reads the music it was given and writes a new one from
    // it — copy this bar up a fifth, answer it in the bass, invert it —
    // which is what reading is for; a script that wants to read what it
    // has just written is asking the queue a question, and the queue is
    // not a score.
    notes(bar, staff) {
      const staves = read.staves || [];
      const si = staff === undefined
        ? ((state.selection?.part ?? 0))
        : Math.max(0, Math.trunc(Number(staff)) - 1);
      const bi = Math.max(0, Math.trunc(Number(bar)) - 1);
      const got = (staves[si]?.bars || [])[bi] || [];
      // A copy, so that a script may do as it likes with what it is given.
      return got.map((n) => ({ ...n, chord: n.chord ? [...n.chord] : undefined }));
    },
    // transpose moves a note by diatonic steps, which is how a passage is
    // moved: up a fifth is four steps, down an octave is seven.
    //
    // Steps and not semitones, because the key signature spells what comes
    // out — the same way a note written by hand is spelled. A script that
    // wants an exact semitone writes the accidental itself.
    transpose(pitch, steps) {
      return transposeName(String(pitch), Math.trunc(Number(steps)));
    },
    // ask puts a question to whoever is running the script.
    //
    // The one word here that has to be waited for, and the only place a
    // script says await. The writing verbs queue and so stay synchronous,
    // which is what keeps a loop of them readable; a question cannot
    // queue, because the answer is what the rest of the script is about.
    //
    // Answering nothing — closing the question — comes back as null, and a
    // script that carries on regardless is a script that writes something
    // nobody asked for. The examples check it.
    async ask(q, choices, opts) {
      const began = Date.now();
      try {
        const many = !!(opts && opts.many);
        if (Array.isArray(choices) && choices.length) {
          return await question({
            title: String(q), label: (opts && opts.label) || "Choose",
            options: choices, many,
            note: (opts && opts.note) || "",
          });
        }
        return await question({
          title: String(q), label: (opts && opts.label) || "",
          value: choices === undefined || choices === null ? "" : String(choices),
          note: (opts && opts.note) || "",
        });
      } finally {
        waited += Date.now() - began;
      }
    },
    // say prints, which is how a script explains itself to whoever runs it.
    say(...what) {
      said.push(what.map((w) =>
        typeof w === "object" ? JSON.stringify(w) : String(w)).join(" "));
    },
  };
}

// runConsole runs a script and then does what it asked for.
//
// Two halves, and the split is the whole design. The script runs first and
// writes nothing: it fills a queue. Then the queue is sent, in order, inside
// one undo. A script that throws halfway has asked for nothing, so nothing
// has happened, and the error is the only thing that reaches the score.
// showConsoleProgress says how far a script has got, or takes the line away
// when called with nothing.
//
// In the console's own window rather than over the whole editor with
// Gilbert: the window is open and being watched, and a mascot covering the
// script somebody is halfway through reading is the wrong place for the
// news. The bar is the browser's own, so it needs no drawing and reads
// right in both themes.
function showConsoleProgress(done, total) {
  const box = $("#console-progress");
  if (!box) return;
  if (done === undefined || done === null) {
    box.hidden = true;
    return;
  }
  box.hidden = false;
  const bar = $("#console-progress-bar");
  const text = $("#console-progress-text");
  if (total > 0) {
    if (bar) {
      bar.max = total;
      bar.value = Math.min(done, total);
      bar.removeAttribute("data-waiting");
    }
    if (text) text.textContent = `${done} of ${total}`;
    return;
  }
  // No total: a script that knows how far it has got and not how far there
  // is to go. The bar has nothing to show, so it shows nothing.
  if (bar) {
    bar.max = 1;
    bar.value = 0;
    bar.setAttribute("data-waiting", "1");
  }
  if (text) text.textContent = String(done);
}

// pickedSelection says what is picked up, in the numbers a script counts in.
//
// Staves and bars from one, the way the page is numbered and the way every
// other verb takes them. The editor counts from nought inside itself, and a
// script that had to know which of the two it was being handed would get it
// wrong once and never find out: an off-by-one in a bar number is a report
// about the wrong bar, not an error.
//
// from and to are the ends of a stretch, in reading order. A bare cursor is
// not a stretch — there is a place but nothing picked up — so it has none,
// and count says which of the two it is.
function pickedSelection() {
  const sel = state.selection;
  const multi = state.multi || [];
  if (!sel && !multi.length) return null;

  const where = (s) => ({
    staff: s.part + 1, bar: s.measure + 1, index: s.index,
  });
  let from = null, to = null;
  if (multi.length) {
    // In reading order: the list is kept in it, but a selection grown by
    // dragging backwards is put back in order rather than trusted.
    const sorted = multi.slice().sort((a, b) =>
      a.part - b.part || a.measure - b.measure || a.index - b.index);
    from = where(sorted[0]);
    to = where(sorted[sorted.length - 1]);
  }
  return {
    staff: sel ? sel.part + 1 : from.staff,
    bar: sel ? sel.measure + 1 : from.bar,
    // How many things are before the cursor in its bar, which is what at()
    // takes back.
    at: sel ? (sel.at || 0) : 0,
    count: multi.length,
    from, to,
  };
}

async function runConsole(source) {
  const queue = [], said = [], drawings = [];
  // The score as it stands, read once before the script runs. The verbs
  // are synchronous so that a script reads as music rather than as
  // plumbing, and a synchronous verb cannot go and ask.
  let read = { staves: [] };
  try {
    const res = await fetch("/api/contents");
    if (res.ok) read = await res.json();
  } catch (_) {
    // A script that writes without reading still works.
  }
  // What a chord is made of, which the server owns: the one place in the
  // program that says what maj7 means.
  let chords = null;
  try {
    const res = await fetch("/api/chordqualities");
    if (res.ok) chords = (await res.json()).qualities || null;
  } catch (_) {
    // A script that never asks about a chord does not need it, and one
    // that does is told it could not be read rather than given a guess.
  }
  const verbs = consoleVerbs(queue, said, read, ask,
                             { picked: pickedSelection(), chords }, drawings);

  // What the score looked like when the script began, for a script that
  // wants to know. It does not change as the queue is written, which the
  // help says in as many words.
  const look = {
    bars: measureCount(),
    staves: (state.info?.parts || []).length,
    staffNames: (state.info?.parts || []).map((p) => p.name || ""),
  };

  try {
    // Run as an async function, so that a script may await a question or
    // the drawing of its progress. The writing verbs stay synchronous and
    // queue, so there is no await to forget in a loop that writes.
    const AsyncFunction = Object.getPrototypeOf(async function () {}).constructor;
    // input is what the script was given to work from, which only the
    // command line has a way to hand it (gscore -input); here it is null,
    // so the same script can see it was given nothing and ask instead.
    const run = new AsyncFunction(...Object.keys(verbs), "score", "input",
      "Math", "JSON", `"use strict";\n${source}\n`);
    await run(...Object.values(verbs), look, null, Math, JSON);
  } catch (e) {
    return { said, drawings, error: String(e && e.message ? e.message : e) };
  } finally {
    // Whatever the script showed about how far it had got, it has got
    // there. A bar left at four fifths after the script has stopped is a
    // script that looks as though it is still going.
    showConsoleProgress(null);
  }
  if (!queue.length) {
    return { said, drawings, wrote: 0 };
  }

  await fetch("/api/script/begin", { method: "POST" });
  let wrote = 0, error = "";
  try {
    for (const step of queue) {
      const why = await doConsoleStep(step);
      if (why) {
        error = why;
        break;
      }
      wrote++;
    }
  } finally {
    await fetch("/api/script/end?changed=" + (wrote ? "1" : "0"),
                { method: "POST" });
  }
  await refreshScore();
  markSelection();
  return { said, drawings, wrote, error };
}

// What was run last, so that the result panel can run it again without
// anybody having to find it on the menu a second time.
let lastScript = { source: "", name: "", about: "" };

// runConsoleAndShow runs a script and shows what it had to show.
//
// One place, because there are three ways in — the Run button, a plugin
// picked off the Scripts menu, and Run it again — and a script run one way
// that said nothing where the same script run another way said five things
// would be a script that looked broken.
//
// The console window closes first. A script is about the music, and the
// window it was started from sits squarely over the music: the thing a
// script wrote cannot be seen until the window is out of the way, and the
// thing it found out is about bars you want to be looking at. So what it
// said and drew goes to a panel in the corner instead, which leaves the
// score usable underneath it.
async function runConsoleAndShow(source, called, about) {
  lastScript = { source, name: called || "Script", about: about || "" };
  const dlg = $("#console");
  if (dlg && dlg.open) dlg.close();

  const got = await runConsole(source);
  const lines = [...got.said];
  if (got.error) lines.push(got.error);
  else if (got.wrote) {
    lines.push(`Wrote ${got.wrote} thing${got.wrote === 1 ? "" : "s"}.`);
  }
  // The console keeps its own copy, for whoever reopens it to carry on
  // writing: the panel is the result, the box is the workshop.
  consoleSay(lines.join("\n") || "Nothing to do.", !!got.error);
  showScriptResult(lastScript, lines, got.drawings || [], !!got.error);
  return got;
}

// showScriptResult puts what a script said and drew in the corner panel.
//
// Always, even when there is nothing to say. "I ran it and nothing
// happened" is the complaint a script that silently did nothing earns, and
// a panel that says in as many words that the script looked and found
// nothing is the answer to it.
function showScriptResult(what, lines, drawings, bad) {
  const dlg = $("#script-result");
  if (!dlg) return;
  $("#script-result-name").textContent = what.name || "Script";
  const about = $("#script-result-about");
  about.textContent = what.about || "";
  about.hidden = !what.about;

  const said = $("#script-result-said");
  said.textContent = lines.join("\n");
  said.classList.toggle("console-bad", !!bad);

  const drawn = $("#script-result-drawn");
  drawn.innerHTML = "";
  for (const picture of drawings) {
    const fig = document.createElement("figure");
    // The drawing as the script wrote it. A script already runs in this
    // page and could reach the window without asking, so nothing is gained
    // by picking its markup apart here — what gscore promises is that
    // nothing runs until you have read it.
    fig.innerHTML = picture.svg;
    if (picture.caption) {
      const cap = document.createElement("figcaption");
      cap.textContent = picture.caption;
      fig.append(cap);
    }
    drawn.append(fig);
  }

  // Shown, not shown modally: the score behind it stays scrollable,
  // clickable and playable while the report is up, which is the whole
  // reason the report is not in the window it was started from.
  if (!dlg.open) dlg.show();
}

// Whether state.hits is still the score as it stands. A script's pickUp()
// finds notes by where they are, so what the queue has written since the
// last drawing has to be read before anything is picked up — and only then:
// reading the whole layout again for every pick in a loop over a long score
// is most of the time the script takes.
let consoleHitsFresh = true;

// doConsoleStep carries out one thing the script asked for.
async function doConsoleStep(step) {
  if (step.do !== "pick") consoleHitsFresh = false;
  // Writing puts down what was picked up: the cursor walks on from it, and
  // a run() after the new note means the new note.
  if (["note", "rest", "step", "chord", "drum"].includes(step.do)) {
    state.multi = [];
  }
  switch (step.do) {
    case "line":
      // The typing language, so everything it can say the console can say
      // — under the same rule about which commands a script may run, since
      // a bare word in a typed line is a command like any other.
      return (await runTyping(step.line, true))
        ? "" : "could not write " + step.line;
    case "run": {
      const cmd = commandNamed(step.name);
      if (!cmd) return "there is no command called " + step.name;
      const why = scriptRefusal(cmd);
      if (why) return why;
      // Waited for, which is why the commands a script may run hand back
      // their promise rather than void: a transposition still on its way
      // to the server when the next step picks up the notes it moved picks
      // up the notes where they were.
      await cmd.run();
      consoleHitsFresh = false;
      return "";
    }
    case "pick":
      return pickForScript(step.notes);
    case "at": {
      const sel = state.selection || { part: 0, measure: 0, step: 4 };
      const part = step.staff === undefined ? sel.part : step.staff;
      while (measureCount() <= step.bar) {
        await fetch("/api/addmeasure", { method: "POST" });
        await loadHits();
      }
      state.selection = {
        ...sel, part, measure: step.bar,
        at: step.place === undefined ? 0 : step.place,
        ref: null, replace: false,
      };
      if (step.voice !== undefined) {
        state.selection.voice = step.voice;
        // And the pen, which is what a note is written with: the cursor
        // alone in voice 2 put marks on voice 2's notes and wrote the next
        // note in voice 1. The command line already wrote it in voice 2.
        if (step.voice !== state.voice) setVoice(step.voice);
      }
      // The cursor has gone somewhere else, so what was picked up is put
      // down, as a click elsewhere puts it down. Left picked up, the next
      // run() would act on notes the script had walked away from.
      state.multi = [];
      return "";
    }
    case "bar":
      await nextBarForTyping();
      return "";
    case "staff": {
      const q = new URLSearchParams({ instrument: step.instrument });
      if (step.clef) q.set("clef", step.clef);
      if (step.take) {
        // Moving into the empty staff a new score comes with, rather than
        // leaving it above the music as a staff nobody asked for. It has to
        // be given a name here: the staff already has one, and the one it
        // has is "Staff".
        q.set("part", "0");
        q.set("name", step.name || step.instrument);
        const res = await fetch("/api/staff?" + q, { method: "POST" });
        if (!res.ok) return (await res.text()).trim();
        await loadHits();
        return "";
      }
      if (step.name) q.set("name", step.name);
      const res = await fetch("/api/addstaff?" + q, { method: "POST" });
      if (!res.ok) return (await res.text()).trim();
      // The new staff has the bars the others have, and at() counts them.
      await loadHits();
      return "";
    }
    case "drum": {
      const key = await drumKeyFor(step.which);
      if (!key) return "there is no drum called " + step.which;
      const got = await typeOne({ kind: "note", drum: key, dur: step.dur });
      return got.error || "";
    }
    case "key": {
      const res = await fetch("/api/setkey?fifths=" + step.fifths,
                              { method: "POST" });
      return res.ok ? "" : (await res.text()).trim();
    }
    case "dynamic": {
      const sel = state.selection;
      if (!sel || !sel.at) return "there is no note for " + step.name;
      const q = new URLSearchParams({
        part: String(sel.part), measure: String(sel.measure),
        at: String(sel.at), dynamic: step.name,
      });
      withVoice(q, sel.voice);
      const res = await fetch("/api/dynamic?" + q, { method: "POST" });
      return res.ok ? "" : (await res.text()).trim();
    }
    case "chord": {
      // The first note is written and the rest are stacked onto it, which
      // is how a chord is built everywhere else in the editor.
      const first = await typeOne({ kind: "note", pitch: step.pitches[0], dur: step.dur });
      if (first.error) return first.error;
      const sel = state.selection;
      for (const p of step.pitches.slice(1)) {
        const q = new URLSearchParams({
          part: String(sel.part), measure: String(sel.measure),
          index: String(sel.at - 1), pitch: p,
        });
        // The line the first note went into, which is the line the chord
        // is built in.
        withVoice(q, sel.voice);
        const res = await fetch("/api/addpitch?" + q, { method: "POST" });
        if (!res.ok) return (await res.text()).trim();
      }
      return "";
    }
    default: {
      const what = {
        kind: step.do === "rest" ? "rest" : "note",
        pitch: step.pitch, dur: step.dur,
      };
      if (step.do === "step") what.interval = step.interval;
      const got = await typeOne(what);
      return got.error || "";
    }
  }
}

// pickForScript picks up what a script's pickUp() named, as clicking or
// dragging over it would: one note as a click picks it up, several as a
// stretch. Nothing named puts everything down.
async function pickForScript(notes) {
  if (!notes.length) {
    clearSelection();
    return "";
  }
  if (!consoleHitsFresh) {
    await loadHits();
    consoleHitsFresh = true;
  }
  const found = [];
  const seen = new Set();
  for (const n of notes) {
    const key = `${n.part}:${n.measure}:${n.voice}/${n.index}`;
    if (seen.has(key)) continue;
    seen.add(key);
    const hit = state.hits.find((h) => h.part === n.part && h.measure === n.measure);
    const el = hit && (hit.elements || []).find(
      (e) => e.index === n.index && (e.voice || 0) === n.voice);
    if (!el) {
      return `there is nothing at place ${n.index + 1} of bar ${n.measure + 1} ` +
        `on staff ${n.part + 1}` + (n.voice ? ` in voice ${n.voice + 1}` : "");
    }
    found.push({ hit, el });
  }
  if (found.length === 1) {
    select(found[0].hit, found[0].el);
    return "";
  }
  state.multi = found.map(({ hit, el }) => ({
    part: hit.part, measure: hit.measure, index: el.index, voice: el.voice, ref: el.ref,
  }));
  state.multi = orderedSelection();
  const first = state.multi[0];
  const last = state.multi[state.multi.length - 1];
  state.selection = {
    part: first.part, measure: first.measure, at: first.index + 1,
    voice: first.voice, step: 0, ref: first.ref,
  };
  state.anchor = { part: first.part, measure: first.measure, index: first.index };
  state.focus = { part: last.part, measure: last.measure, index: last.index };
  if ((first.voice || 0) !== state.voice) setVoice(first.voice || 0);
  markSelection();
  return "";
}

// drumKeyFor turns what a script called a drum into the key that sounds it.
//
// The largest kit is asked for, not the one the drum pad happens to be set
// to: a script naming the ride bell should not be told there is no such
// drum because somebody left the pad on the six-pad kit.
let drumNames = null;
async function drumKeyFor(which) {
  const n = Number(which);
  if (Number.isInteger(n) && n > 0) return n;
  if (!drumNames) {
    try {
      const res = await fetch("/api/percussion?kit=large");
      drumNames = res.ok ? (await res.json()).pads || [] : [];
    } catch (_) {
      drumNames = [];
    }
  }
  const want = String(which).trim().toLowerCase();
  const pad = drumNames.find((d) => d.name.toLowerCase() === want) ||
    drumNames.find((d) => d.name.toLowerCase().startsWith(want));
  return pad ? pad.key : 0;
}

// consoleHelp is the vocabulary, beside the buttons.
//
// Two lines, where it was one and was getting longer every time a word was
// added. One line was the right shape while every word wrote music: a dozen
// verbs that do one kind of thing read as a sentence. Then the console
// learned to read the score and to run the editor's own commands, and the
// line was carrying two unrelated languages end to end — a script writer
// looking for "how do I ask what is in this bar" had to read past eleven
// ways of writing a note to find out.
//
// So the split is the one the language actually has, and it is a better
// answer than a longer line: what writes music, what asks about it, what
// shows you the answer. Three short labelled lines read faster than one
// long one, which is the test — not the count. A line long enough to need
// reading twice is the thing to avoid, and the answer to that would be a
// help that is not the bar at the bottom of the window.
const consoleHelp = [
  "Writing: note(\"c4\", 8) · rest(4) · chord(…, 2) · step(+3) · bar() · " +
  "at(bar) · staff(name) · key(4) · dynamic(name) · drum(name) · " +
  "write(\"8abc\") · run(\"tie\")",
  "Asking: notes(bar) · measure(bar) · staves() · selection() · " +
  "score.bars · transpose(\"c4\", 4) · chordNotes(\"Cmaj7\") · " +
  "latinSyllables(\"alleluia\") · ask(q)",
  "Showing: say(…) · draw(svg, caption) · await progress(i, n)",
];

// consoleExamples are whole scripts to start from, built into the editor.
//
// They open in the box and do not run, which is the same rule a script a
// file carries lives under: nothing in gscore runs code you have not read.
// One example that really writes a piece says more about what the console
// is for than a page of documentation about what each verb does.
const consoleExamples = [
  {
    name: "After the Moonlight",
    about: "asks which instruments, then writes a Presto agitato of its own",
    body: `// After the Moonlight — a Presto agitato out of rules and dice.
//
// Not a copy of Beethoven's finale. What is taken from it is the argument:
// C sharp minor at speed, a texture that never stops moving, sforzandi
// that arrive without being led up to, a dry bass underneath, and a
// harmony that refuses to settle. What is left to the dice is everything
// else — which bar does what, how long a thought lasts, where it sits,
// how loud, and what the kit is doing about it.
//
// So it writes a different piece every time, and none of them is his. Run
// it twice and compare the two; that difference is the part that is yours
// to steer, and every knob for it is a table at the top of this script.

// What each player is given, and what it can reach.
//
// base is the octave a figure would like to start from, span how many notes
// of the chord it climbs through, low and high the notes the instrument
// actually has — in concert pitch, what you hear. The range is not
// decoration: a figure that will not fit inside it is moved by octaves
// until it does, and narrowed if that is not enough, so an oboe gets the
// shape a piano gets without being asked for notes it does not own.
//
// up is how far the part is written above what it sounds, in letters and
// semitones, so a part for an instrument in E flat comes out in the key its
// player reads. poly says the staff can hold a chord; one flute cannot.
const PLAYERS = {
  piano:         { role: "both",  base: 3, span: 9, low: "a0",  high: "c8", poly: true },
  harpsichord:   { role: "both",  base: 3, span: 8, low: "f1",  high: "f6", poly: true },
  harp:          { role: "both",  base: 3, span: 9, low: "c1",  high: "g7", poly: true },
  violin:        { role: "line",  base: 4, span: 8, low: "g3",  high: "a7" },
  viola:         { role: "line",  base: 3, span: 8, low: "c3",  high: "e6", clef: "alto" },
  flute:         { role: "line",  base: 4, span: 8, low: "c4",  high: "d7" },
  oboe:          { role: "line",  base: 4, span: 7, low: "bb3", high: "a6" },
  clarinet:      { role: "line",  base: 4, span: 8, low: "d3",  high: "bb6", up: [1, 2] },
  trumpet:       { role: "line",  base: 4, span: 7, low: "e3",  high: "c6",  up: [1, 2] },
  "french horn": { role: "line",  base: 3, span: 7, low: "b1",  high: "f5",  up: [4, 7] },
  "alto sax":    { role: "line",  base: 4, span: 7, low: "db3", high: "ab5", up: [5, 9] },
  "tenor sax":   { role: "line",  base: 3, span: 7, low: "ab2", high: "e5",  up: [8, 14] },
  cello:         { role: "bass",  base: 2, span: 6, low: "c2",  high: "a5" },
  bassoon:       { role: "bass",  base: 2, span: 6, low: "bb1", high: "e5" },
  contrabass:    { role: "bass",  base: 2, span: 5, low: "e1",  high: "g3", up: [7, 12] },
  "drum kit":    { role: "drums" },
};

const CHOICES = Object.keys(PLAYERS);

// The chords, spelled out. A diminished fifth is not an augmented fourth
// and a B sharp is not a C, however the keyboard feels about it: the
// spelling says which chord this is, and it is the spelling that has to
// survive being written out for a part in another key.
const CHORDS = {
  "i":     ["c#", "e",  "g#"],
  "iv":    ["f#", "a",  "c#"],
  "V7":    ["g#", "b#", "d#", "f#"],
  "VI":    ["a",  "c#", "e"],
  "ii0":   ["d#", "f#", "a"],
  "N":     ["d",  "f#", "a"],
  "vii07": ["b#", "d#", "f#", "a"],
  "III":   ["e",  "g#", "b"],
};

// Where each chord is willing to go next. This is the whole of the harmony:
// no rule about what a chord is, only about what follows what, which is the
// part a listener actually hears.
const NEXT = {
  "i":     ["iv", "V7", "VI", "N", "vii07", "III"],
  "iv":    ["V7", "vii07", "i", "N"],
  "V7":    ["i", "VI"],
  "VI":    ["iv", "ii0", "N", "V7"],
  "ii0":   ["V7", "vii07"],
  "N":     ["V7", "vii07"],
  "vii07": ["i", "V7"],
  "III":   ["VI", "iv"],
};

// The scale the runs walk. The seventh is raised where the harmony leans on
// it, which is the one thing the minor scale cannot make its mind up about.
const SCALE = ["c#", "d#", "e", "f#", "g#", "a", "b"];
const LEADING = ["V7", "vii07"];

const LETTERS = "cdefgab";
const STEPS = [0, 2, 4, 5, 7, 9, 11];
const SIGNS = ["bb", "b", "n", "#", "x"];

function pick(list) {
  return list[Math.floor(Math.random() * list.length)];
}

function chance(p) {
  return Math.random() < p;
}

// midi is what a written note sounds as, so two of them can be compared.
function midi(note) {
  const letter = LETTERS.indexOf(note[0]);
  const octave = Number(note[note.length - 1]);
  let alter = 0;
  for (const c of note.slice(1, -1)) {
    if (c === "#") alter += 1;
    else if (c === "x") alter += 2;
    else if (c === "b") alter -= 1;
  }
  return 12 * (octave + 1) + STEPS[letter] + alter;
}

function moveOctave(note, by) {
  return note.slice(0, -1) + (Number(note[note.length - 1]) + by);
}

// written turns a note as it sounds into the note its player reads, spelled
// out — accidental and all, including the naturals.
//
// Spelled out because the key signature is not to be trusted to say it. A D
// in C sharp minor is a D sharp unless somebody writes otherwise, and the D
// of the Neapolitan is the one note in the chord that has to.
//
// up is how far above the sounding note the written one goes, as a number
// of letters and a number of semitones — a major sixth for an alto
// saxophone is five letters and nine semitones. Both are needed and
// neither on its own will do: the letters decide what it is called and the
// semitones decide what it sounds like, and the accidental is whatever
// makes the two agree. That is how the leading note of C sharp minor,
// written for alto saxophone, comes out a G double sharp.
function written(note, up) {
  up = up || [0, 0];
  const letter = LETTERS.indexOf(note[0]);
  const octave = Number(note[note.length - 1]);
  let alter = 0;
  for (const c of note.slice(1, -1)) {
    if (c === "#") alter += 1;
    else if (c === "x") alter += 2;
    else if (c === "b") alter -= 1;
  }
  const reach = letter + up[0];
  const over = Math.floor(reach / 7);
  const to = reach - over * 7;
  const plain = STEPS[to] + 12 * over - STEPS[letter];
  const sign = alter + up[1] - plain;
  if (sign < -2 || sign > 2) {
    throw new Error(note + " cannot be written for that instrument");
  }
  return LETTERS[to] + SIGNS[sign + 2] + (octave + over);
}

// climb is a set of notes laid out upward from an octave, as many as asked.
//
// The octave goes up whenever the letter does not: F sharp, A, C sharp is a
// chord of F sharp minor, and its C sharp is the one above the A and not
// the one three notes below it.
function climb(notes, from, count) {
  const out = [];
  let octave = from, last = -1;
  for (let i = 0; i < count; i++) {
    const note = notes[i % notes.length];
    const letter = LETTERS.indexOf(note[0]);
    if (letter <= last) octave++;
    last = letter;
    out.push(note + octave);
  }
  return out;
}

// inside moves a run of notes by whole octaves until all of it is within
// reach, and says so by answering with nothing if it cannot be.
function inside(run, p) {
  const low = midi(p.low), high = midi(p.high);
  for (const by of [0, -1, 1, -2, 2, -3, 3]) {
    const moved = run.map((n) => moveOctave(n, by));
    const got = moved.map(midi);
    if (Math.min(...got) >= low && Math.max(...got) <= high) return moved;
  }
  return null;
}

// reach is the notes this player can have of this chord, as high and as
// wide as it can take them.
//
// The home octave first, then the octave either side of it, and only then
// a narrower figure: a sweep in the wrong octave is further from what was
// meant than a shorter one in the right place.
function reach(notes, p, lift) {
  // Never fewer than four notes to work with: the shapes below count on
  // having somewhere to fall to, and a chord narrowed to three of them is
  // a shape with a hole where its fourth note should be.
  for (let span = p.span; span >= 4; span--) {
    const got = inside(climb(notes, p.base + (lift || 0), span), p);
    if (got) return got;
  }
  throw new Error("nothing of that chord fits this instrument");
}

// zigzag walks up the notes it is given and turns round at the top.
function zigzag(tones, count, from) {
  const out = [];
  let i = from || 0, step = 1;
  for (let k = 0; k < count; k++) {
    out.push(tones[i]);
    i += step;
    if (i >= tones.length) { i = tones.length - 2; step = -1; }
    if (i < 0) { i = 1; step = 1; }
  }
  return out;
}

// ------------------------------------------------------------ the shapes
//
// A bar is a list of moments: what sounds, for how long, and whether
// anything is marked on it. Building it as a list rather than writing it
// out as we go puts the arithmetic in one place — a shape that does not
// add up to a bar is caught here, by the bar itself, and not later by
// somebody counting beats on the page.

function bar16(events, what) {
  let held = 0;
  for (const e of events) held += 1 / e.len;
  if (Math.abs(held - 1) > 1e-9) {
    throw new Error((what || "a shape") + " came out " + held + " of a bar");
  }
  return events;
}

const one = (t, len, mark) => ({ tones: [t], len, mark });
const many = (ts, len, mark) => ({ tones: ts, len, mark });
const gap = (len) => ({ rest: true, len });

// Every shape is handed the same four things: the chord tones it may use,
// the scale behind them, who is playing, and the bar's dice.
//
// The dice are thrown once for the bar and then given to everybody, rather
// than each player throwing their own. That is what lets two instruments
// double a line: they are reading the same throw, so they turn at the same
// note. Each throwing separately gave four players four different versions
// of one idea, played at once, which is not an orchestration — it is a
// smear.

// The sweep: eight sixteenths climbing, two eighths where it breaks, four
// falling away. The one shape that is his outright.
function sweep(tones, scale, p, r) {
  const run = zigzag(tones, 14, r.from);
  const top = tones[tones.length - 1];
  return bar16([
    ...run.slice(0, 8).map((t) => one(t, 16)),
    one(top, 8, "sfz"), one(top, 8, "sfz"),
    ...[2, 3, 4, 5].map((k) => one(tones[Math.max(0, tones.length - k)], 16)),
  ], "the sweep");
}

// A wave with no break in it: up and straight back down.
function wave(tones, scale, p, r) {
  return bar16(zigzag(tones, 16, r.from).map((t) => one(t, 16)), "the wave");
}

// A run up the scale, which is where the piece goes when the arpeggios have
// been going long enough.
function scaleRun(tones, scale, p, r) {
  const from = midi(tones[0]);
  const line = climb(scale, Number(tones[0][tones[0].length - 1]), 24)
    .filter((n) => midi(n) >= from);
  if (line.length < 8) throw new Error("the scale ran out under the run");
  const walk = r.upward ? line.slice(0, 8) : line.slice(0, 8).reverse();
  return bar16([
    ...walk.map((t) => one(t, 16)),
    ...walk.slice().reverse().map((t) => one(t, 16)),
  ], "the run");
}

// Broken octaves, or whatever interval the chord puts under the hand.
function broken(tones, scale, p, r) {
  const lo = tones[r.from], hi = tones[Math.min(r.from + 2, tones.length - 1)];
  const out = [];
  for (let i = 0; i < 16; i++) out.push(one(i % 2 ? hi : lo, 16));
  return bar16(out, "the broken octaves");
}

// A turn round each chord tone: the note, the one above, the note, the one
// below. Four beats of fidgeting, which is what agitato means.
function turn(tones, scale, p, r) {
  const out = [];
  for (let beat = 0; beat < 4; beat++) {
    const t = tones[(beat + r.from) % tones.length];
    const i = scale.indexOf(t.slice(0, -1));
    const oct = Number(t[t.length - 1]);
    const ladder = climb(scale, oct, 9);
    const over = i < 0 ? t : ladder[i + 1];
    const under = i <= 0 ? t : ladder[i - 1];
    out.push(one(t, 16), one(over, 16), one(t, 16), one(under, 16));
  }
  return bar16(out, "the turn");
}

// The chord itself, hammered.
//
// A piano can hammer a chord; one flute cannot, and eight repetitions of a
// single note is not a texture, it is a stuck key. So a part that can hold
// only one note at a time rocks between two of the chord instead, which is
// the same energy and is a line.
function hammer(tones, scale, p, r) {
  const top = tones.slice(-3);
  const two = [tones[tones.length - 1], tones[Math.max(0, tones.length - 3)]];
  const out = [];
  for (let i = 0; i < 8; i++) {
    const mark = i === 0 ? "sfz" : undefined;
    out.push(p.poly ? many(top, 8, mark) : one(two[i % 2], 8, mark));
  }
  return bar16(out, "the hammered chord");
}

// Two blows and two silences. Nothing in the movement is louder than the
// beat he leaves empty after one.
function stab(tones, scale, p, r) {
  const top = p.poly ? tones.slice(-3) : [tones[tones.length - 1]];
  return bar16(
    [many(top, 4, "sfz"), gap(4), many(top, 4, "sfz"), gap(4)], "the stab");
}

// The end: one chord, held, and done.
function close(tones, scale, p, r) {
  return bar16([many(p.poly ? tones.slice(-3) : [tones[0]], 1)], "the last bar");
}

const FIGURES = {
  sweep, wave, run: scaleRun, broken, turn, hammer, stab,
};
// What the figure does over a phrase, and how often. The sweep is the
// piece's own voice and the rest are what it says in between, so it comes
// up more often than any one of them.
const FIGURE_WEIGHTS = [
  "sweep", "sweep", "sweep", "wave", "wave",
  "run", "run", "broken", "turn", "hammer", "stab",
];

// ------------------------------------------------------------- the bass

function bassLine(chord, p, kind) {
  const tones = reach(chord, p, 0);
  const root = tones[0];
  const fifth = tones[Math.min(2, tones.length - 1)];
  const over = inside([moveOctave(root, 1)], p);
  const high = over ? over[0] : fifth;

  switch (kind) {
    case "held":
      return bar16([one(root, 1)]);
    case "halves":
      return bar16([one(root, 2), one(fifth, 2)]);
    case "walk":
      // Four quarters, however many notes the chord gave us to walk on.
      return bar16([0, 1, 2, 3].map((i) => one(tones[i % tones.length], 4)));
    case "offbeat": {
      const out = [];
      for (let i = 0; i < 4; i++) out.push(gap(8), one(i % 2 ? fifth : root, 8));
      return bar16(out);
    }
    case "murky": {
      // The eighteenth century's own engine: root and fifth alternating in
      // sixteenths under everything, and nobody has bettered it.
      const out = [];
      for (let i = 0; i < 16; i++) out.push(one(i % 2 ? fifth : root, 16));
      return bar16(out);
    }
    case "pedal": {
      const out = [];
      for (let i = 0; i < 8; i++) out.push(one(root, 8));
      return bar16(out);
    }
    default: {
      const out = [];
      for (let i = 0; i < 8; i++) out.push(one(i % 2 ? high : root, 8));
      return bar16(out);
    }
  }
}

const BASSES = [
  "octaves", "octaves", "pedal", "murky", "held", "halves", "walk", "offbeat",
];
// Which bass goes under which figure. A held chord under a hammered one is
// two things standing still; the engine shapes want something moving.
const BASS_FOR = {
  hammer: ["held", "halves", "offbeat"],
  stab: ["held", "halves"],
  run: ["octaves", "pedal", "held"],
};

// ------------------------------------------------------------- the drums

const KICK = "bass drum", HAT = "hi-hat closed", OPEN = "hi-hat open";
const SNARE = "snare drum", CRASH = "crash cymbal", RIDE = "ride cymbal";
const TOMS = ["high tom", "low-mid tom", "low tom", "low floor tom"];

function drumLine(kind, breaks, ending) {
  const hit = (name, len) => ({ drum: name, len });
  if (ending) {
    // A fill, because a phrase that simply stops has not ended.
    return bar16([
      hit(KICK, 4), hit(SNARE, 4),
      ...TOMS.map((t) => hit(t, 16)),
      hit(SNARE, 16), hit(SNARE, 16), hit(SNARE, 16), hit(CRASH, 16),
    ], "the fill");
  }
  switch (kind) {
    case "backbeat":
      return bar16([
        hit(KICK, 8), hit(HAT, 8), hit(SNARE, 8), hit(HAT, 8),
        hit(KICK, 8), hit(KICK, 8), hit(SNARE, 8), hit(OPEN, 8),
      ]);
    case "roll": {
      const out = [];
      for (let i = 0; i < 16; i++) out.push(hit(i % 4 ? SNARE : KICK, 16));
      return bar16(out);
    }
    case "sparse":
      return bar16([
        hit(breaks ? CRASH : KICK, 4), { rest: true, len: 4 },
        hit(RIDE, 4), { rest: true, len: 4 },
      ]);
    default: {
      const out = [hit(KICK, 16)];
      for (let i = 1; i < 8; i++) out.push(hit(HAT, 16));
      out.push(hit(breaks ? CRASH : HAT, 8), hit(breaks ? CRASH : HAT, 8));
      for (const t of TOMS) out.push(hit(t, 16));
      return bar16(out);
    }
  }
}

const KITS = ["drive", "drive", "backbeat", "roll", "sparse"];

// -------------------------------------------------------------- the page

// play writes one bar out, in whatever key its player reads.
function play(events, p) {
  for (const e of events) {
    if (e.rest) { rest(e.len); continue; }
    if (e.drum) { drum(e.drum, e.len); continue; }
    const notes = e.tones.map((t) => written(t, p.up));
    if (notes.length > 1 && p.poly) chord(notes, e.len);
    else note(notes[notes.length - 1], e.len);
    if (e.mark) dynamic(e.mark);
  }
}

// ---------------------------------------------------------------- the run

const want = await ask("Which instruments?", CHOICES, {
  many: true, label: "Instruments",
  note: "Hold shift or command to take more than one.",
});
if (!want || !want.length) {
  say("Nothing chosen, so nothing written.");
  return;
}

const asked = await ask("How many bars?", "16", {
  note: "Four to twenty-four. It comes out in four-bar thoughts.",
});
if (asked === null) {
  say("Nothing written.");
  return;
}
let bars = Math.trunc(Number(asked));
if (!(bars >= 4)) bars = 16;
if (bars > 24) bars = 24;
bars -= bars % 4;

// The piece, phrase by phrase, before a note of it is written.
//
// Deciding it all first is what lets a phrase be a thought rather than four
// unrelated bars: the bass knows what the figure is doing, the kit knows
// where the phrase ends, and the harmony can hold a chord across two bars
// because somebody is looking at the whole four.
// Who the figure belongs to, phrase by phrase.
//
// Four instruments playing the same line is one instrument with a thicker
// sound, and that is what four bars of it sound like. So they take turns:
// one carries the figure, one holds a note under it, one plays the bass,
// one sits the phrase out and comes back. Rotating the jobs is what turns
// a texture into an orchestration, and it costs four lines.
const JOBS = ["under", "hold", "hold", "figure", "tacet"];

const melodic = want.filter((n) => PLAYERS[n] && PLAYERS[n].role === "line");

const phrases = [];
for (let at = 0; at < bars; at += 4) {
  const last = at + 4 >= bars;
  const shape = last ? "sweep" : pick(FIGURE_WEIGHTS);
  const n = phrases.length;
  // A different one leads each phrase, and the rest fall in behind it in
  // the order they were chosen.
  const jobs = {};
  melodic.forEach((name, i) => {
    const away = (i - n % melodic.length + melodic.length) % melodic.length;
    jobs[name] = away === 0 ? "figure" : pick(JOBS);
  });
  phrases.push({
    at,
    shape,
    jobs,
    bass: pick(BASS_FOR[shape] || BASSES),
    kit: pick(KITS),
    // Where it sits. A phrase an octave up is the same thought said
    // higher, and it is most of what stops sixteen bars sounding like four
    // bars written out four times.
    lift: pick([0, 0, 0, 1, -1]),
    loud: last ? "ff" : pick(["p", "p", "mp", "mf", "f", "f"]),
    last,
  });
}

// The dice for each bar, thrown once and read by everybody. Two players
// doubling a line have to turn at the same note, and they cannot if each
// of them is throwing separately.
const rolls = [];
for (let i = 0; i < bars; i++) {
  rolls.push({ from: chance(0.3) ? 1 : 0, upward: chance(0.5) });
}

// The harmony. One chord to the bar, except where a phrase wants to lean on
// one for two bars, which is how a piece breathes.
const plan = [];
let now = "i";
for (let i = 0; i < bars; i++) {
  plan.push(now);
  if (!chance(0.25)) now = pick(NEXT[now]);
}
// Home at the end whatever the dice said. A piece that stops wherever the
// random walk had got to does not sound finished, it sounds dropped.
plan[bars - 3] = "V7";
plan[bars - 2] = "V7";
plan[bars - 1] = "i";

say("C sharp minor, " + bars + " bars, " + phrases.length + " phrases");
say(plan.join(" "));
say(phrases.map((f) => f.shape + "/" + f.bass + " " + f.loud).join(", "));
for (const name of melodic) {
  say("  " + name + ": " + phrases.map((f) => f.jobs[name]).join(" "));
}

// Four sharps, once, for the whole score — before any staff is made, so
// that a drum staff, which is in no key at all, is never given one. Every
// other staff gets the signature its own player reads for that key.
key(4);

function scaleFor(name) {
  return LEADING.includes(name)
    ? SCALE.slice(0, 6).concat("b#")
    : SCALE;
}

// oneBar writes whatever this player is doing in this bar.
function oneBar(p, f, i, voice) {
  const name = plan[i];
  const notes = CHORDS[name];
  const ending = f.last && i === bars - 1;
  const job = ending ? "figure" : (f.jobs ? f.jobs[p.who] : "figure");

  if (job === "tacet") {
    rest(1);
    return;
  }
  if (job === "under") {
    play(bassLine(notes, p, f.bass), p);
    return;
  }
  if (job === "hold") {
    // One note of the chord, held — a different one for each player, so
    // that what they are holding between them is the chord.
    const tones = reach(notes, p, f.lift);
    const held = tones[voice % tones.length];
    play(bar16([one(held, 1, i === f.at ? "p" : undefined)], "a held note"), p);
    return;
  }
  const tones = reach(notes, p, f.lift);
  const shape = ending ? close : FIGURES[f.shape];
  const events = shape(tones, scaleFor(name), p, rolls[i]);
  if (i === f.at) events[0] = { ...events[0], mark: f.loud };
  play(events, p);
}

for (const name of want) {
  const p = PLAYERS[name];
  if (!p) continue;

  if (p.role === "drums") {
    const where = staff(name);
    at(1, where);
    for (let i = 0; i < bars; i++) {
      const f = phrases[Math.floor(i / 4)];
      play(drumLine(f.kit, i % 2 === 1, i === f.at + 3 && !f.last), p);
      if (i < bars - 1) bar();
    }
    continue;
  }

  const two = p.role === "both";
  if (two || p.role === "line") {
    // who is how the phrase finds out what this player was given to do, and
    // voice is which note of a held chord is theirs.
    const me = { ...p, who: name };
    const voice = Math.max(0, melodic.indexOf(name));
    const where = staff(name, {
      clef: p.clef || "treble",
      name: two ? name + " right" : "",
    });
    at(1, where);
    for (let i = 0; i < bars; i++) {
      oneBar(me, phrases[Math.floor(i / 4)], i, voice);
      if (i < bars - 1) bar();
    }
  }
  if (two || p.role === "bass") {
    const low = two ? { ...p, base: p.base - 1, span: 6 } : p;
    const where = staff(name, {
      clef: "bass",
      name: two ? name + " left" : "",
    });
    at(1, where);
    for (let i = 0; i < bars; i++) {
      const f = phrases[Math.floor(i / 4)];
      const kind = f.last && i === bars - 1 ? "held" : f.bass;
      play(bassLine(CHORDS[plan[i]], low, kind), low);
      if (i < bars - 1) bar();
    }
  }
}

say("Written. Run it again for a different piece.");
`,
  },
];

function drawExamples() {
  const box = $("#console-examples");
  if (!box) return;
  box.innerHTML =
    '<span class="console-saved-note">Examples:</span>' +
    consoleExamples.map((e, i) =>
      `<button type="button" class="console-script" data-example="${i}" ` +
      `title="${escapeHTML(e.about)}">${escapeHTML(e.name)}</button>`).join("");
}

// state.scripts is what the score carries. Shown, never run.
state.scripts = [];

async function openConsole() {
  const dlg = $("#console");
  if (!dlg) return;
  await loadScripts();
  if (!dlg.open) dlg.showModal();
  $("#console-source")?.focus?.();
}

// loadScripts reads what the file carries and puts it on the screen.
//
// On the screen and nowhere else. This is the whole of the promise: a score
// may arrive from anybody, and opening one must never be a way for them to
// run something on your machine. So the scripts are shown, and a person
// reads them and presses Run.
async function loadScripts() {
  try {
    const res = await fetch("/api/scripts");
    if (res.ok) state.scripts = (await res.json()).scripts || [];
  } catch (_) {
    state.scripts = [];
  }
  drawSavedScripts();
  drawExamples();
  const help = $("#console-help");
  if (help) {
    help.textContent = "";
    for (const line of consoleHelp) {
      const row = document.createElement("div");
      row.textContent = line;
      help.append(row);
    }
  }
  return state.scripts;
}

function drawSavedScripts() {
  const box = $("#console-saved");
  if (!box) return;
  if (!state.scripts.length) {
    box.innerHTML = "";
    return;
  }
  box.innerHTML =
    state.scripts.map((s, i) =>
      `<button type="button" class="console-script" data-script="${i}">` +
      `${escapeHTML(s.Name || s.name || `script ${i + 1}`)}</button>`).join("") +
    `<span class="console-saved-note">kept with the score — opened, not run</span>`;
}

// saveScript keeps what is in the box with the score, under the name given.
async function saveScript() {
  const source = $("#console-source")?.value ?? "";
  if (!source.trim()) {
    consoleSay("There is nothing to keep", true);
    return;
  }
  // A name, always. A score may carry several scripts and the name is the
  // only thing that tells them apart: an unnamed one is one nobody can ask
  // for again. Keeping a script under a name that is already there
  // replaces it, which is what saving the thing you just opened means.
  const name = ($("#console-name")?.value || "").trim();
  if (!name) {
    consoleSay("Give it a name first — that is how you find it again", true);
    $("#console-name")?.focus?.();
    return;
  }
  const next = state.scripts.filter((s) => (s.Name || s.name) !== name);
  next.push({ Name: name, Body: source });

  const res = await fetch("/api/scripts", {
    method: "POST",
    body: JSON.stringify({ scripts: next }),
  });
  if (!res.ok) {
    consoleSay((await res.text()).trim(), true);
    return;
  }
  state.scripts = next;
  drawSavedScripts();
  consoleSay(name ? `Kept as "${name}"` : "Kept with the score");
}

function consoleSay(text, bad) {
  const out = $("#console-out");
  if (!out) return;
  out.textContent = text;
  out.className = bad ? "console-bad" : "";
}

// setupChat wires the chat prompt's buttons. Enter sends; a newline is
// Shift-Enter, as it is in every chat box.
function setupChat() {
  $("#chat-send")?.addEventListener("click", () => void askAssistant());
  $("#chat-settings")?.addEventListener("click", () => void settingsDialog());
  $("#chat-prompt")?.addEventListener("keydown", (ev) => {
    if (ev.key === "Enter" && !ev.shiftKey) {
      ev.preventDefault();
      void askAssistant();
    } else if (ev.key === "ArrowUp" || ev.key === "ArrowDown") {
      // What was asked before, the way a shell brings it back.
      if (chatRecall(ev.target, ev.key === "ArrowUp" ? -1 : 1)) ev.preventDefault();
    }
  });
}

function setupConsole() {
  const dlg = $("#console");
  if (!dlg) return;
  const source = $("#console-source");

  $("#console-run")?.addEventListener("click", () =>
    void runConsoleAndShow(source?.value ?? ""));

  $("#console-save")?.addEventListener("click", () => void saveScript());

  // An example opens in the box, under its own name, so that keeping it
  // after changing it keeps it as something of yours.
  $("#console-examples")?.addEventListener("click", (e) => {
    const b = e.target.closest ? e.target.closest(".console-script") : null;
    if (!b || !source) return;
    const ex = consoleExamples[Number(b.dataset.example)];
    if (!ex) return;
    source.value = ex.body;
    const name = $("#console-name");
    if (name) name.value = ex.name;
    consoleSay("Opened. Read it, then press Run.");
  });

  // Clicking a saved script opens it in the box. Opens: the one thing it
  // does not do is run it.
  $("#console-saved")?.addEventListener("click", (e) => {
    const b = e.target.closest ? e.target.closest(".console-script") : null;
    if (!b || !source) return;
    const s = state.scripts[Number(b.dataset.script)];
    if (!s) return;
    source.value = s.Body || s.body || "";
    const name = $("#console-name");
    if (name) name.value = s.Name || s.name || "";
    consoleSay("Opened. Read it, then press Run.");
  });

  // What is typed in the box is not typed at the score.
  for (const kind of ["keydown", "keypress", "keyup"]) {
    source?.addEventListener(kind, (e) => e.stopPropagation());
    $("#console-name")?.addEventListener(kind, (e) => e.stopPropagation());
  }
}

// transposeName moves a written note by diatonic steps.
//
// Diatonic, so that "up a fifth" is four steps and comes out spelled the
// way the key spells it rather than as whatever semitone arithmetic
// produces: a fifth above F is C and not B sharp, and no amount of counting
// semitones will tell you which of those was meant. Any accidental written
// on the note is dropped for the same reason — the key signature spells the
// answer, exactly as it does for a note written by hand.
/*
 * Dividing a Latin word into the syllables it is sung on.
 *
 * Setting a text under music means knowing where the words break, and
 * doing it by hand is the slowest part of entering a chorus: a Mass is
 * four hundred words and every one of them has to be hyphenated before a
 * note of it can be typed.
 *
 * Latin only, and it says so in its name. Latin can be divided by rule —
 * the rules below are the ones printed at the front of the Liber Usualis
 * and are what choral editions follow — and English cannot: "heaven" is
 * heav-en and "beaver" is bea-ver, and nothing in the letters says which.
 * English needs a hyphenation dictionary, which is a different piece of
 * work; a guesser that was right four words in five would leave every
 * word to be checked by eye, which is the work this is meant to save.
 *
 * It cannot tell Latin from English by looking — "mea" and "idea" are the
 * same shape — so the name is the contract. What it does refuse is a word
 * that cannot be Latin at all, and anything that is not a word.
 *
 * The rules, in the order they are applied:
 *
 *	ch ph th rh gn	one consonant, never divided: a-gnus, ma-chi-na
 *	qu, and gu after n	the u belongs to the consonant: a-qua, lin-gua
 *	i before a vowel	a consonant where it begins a word or stands
 *			between two vowels: Je-sus, al-le-lu-ia
 *	ae oe au	sung on one note, so one syllable: cae-lum, lau-da
 *	x		closes the syllable before it: dix-it, ex-cel-sis
 *	one consonant	begins the next syllable: Do-mi-nus
 *	two consonants	divided, the first closing: om-nis, ec-ce
 *	 but s+consonant,
 *	 mute+l or r	not divided: ho-stis, pa-tris
 *	three or more	the first closes, the rest begin: san-ctus, mon-stro
 *
 * Two places where editions disagree with each other rather than with
 * this: "eu" is a diphthong in words taken from Greek and two syllables in
 * Latin's own — De-us, me-us, but Eu-cha-ri-sti-a — and nothing in the
 * letters says which, so it is read as two; and "ct" is divided here by
 * the two-consonant rule, where editions set in Italy often keep it
 * together as di-ctus.
 */

// The letters Latin is written in, with the accents chant books mark the
// stress with, each against the plain letter it is.
const latinPlain = {
  à: "a", á: "a", â: "a", ä: "a", ā: "a",
  è: "e", é: "e", ê: "e", ë: "e", ē: "e",
  ì: "i", í: "i", î: "i", ï: "i", ī: "i",
  ò: "o", ó: "o", ô: "o", ö: "o", ō: "o",
  ù: "u", ú: "u", û: "u", ü: "u", ū: "u",
  ý: "y", ÿ: "y",
};
const latinVowels = "aeiouyæœ";
// A mute followed by a liquid is not divided: pa-tris, du-plex, a-gri.
const latinMutes = "bcdfgpt";
// And s before one of these is not divided: ho-stis, Chri-stus, pa-schae.
// These and not every consonant, because Latin begins words with st, sp and
// sc and never with sr or sl — the broader rule divided Is-ra-el as I-sra-el.
const latinAfterS = "cptq";

// latinSyllables divides a Latin word, giving back its syllables in order,
// or nothing where the word cannot be Latin.
//
// The syllables come back spelled as they were given, accents and capitals
// and all, so that joining them with hyphens gives the word back.
function latinSyllables(word) {
  const raw = String(word).trim();
  if (!raw) return null;
  const letters = [...raw];
  const plain = letters.map((ch) => {
    const low = ch.toLowerCase();
    return latinPlain[low] || low;
  });
  // A word, and a word that could be Latin. W is the one letter Latin has
  // no use for at all; j and k and y it has, in the words it took from
  // Greek and in the spellings modern books print.
  for (const ch of plain) {
    if (ch < "a" || ch > "z") {
      if (ch !== "æ" && ch !== "œ") return null;
    }
    if (ch === "w") return null;
  }

  const isVowel = (i) => i >= 0 && i < plain.length &&
    latinVowels.includes(plain[i]);

  // Which letters are vowels, once the ones that are standing in for
  // consonants have been taken out of the count.
  const vowel = plain.map((ch, i) => latinVowels.includes(ch));
  for (let i = 0; i < plain.length; i++) {
    if (plain[i] === "i" && isVowel(i + 1)) {
      // The consonant the English alphabet writes J. It begins a word, or
      // stands between two vowels; an i after a consonant is a vowel, so
      // the i of "Gloria" is not this.
      if (i === 0 || isVowel(i - 1)) vowel[i] = false;
    }
    if (plain[i] === "u" && i > 0) {
      // The u of qu, and of the ngu in lingua, belongs to the consonant
      // before it rather than being a syllable of its own.
      if (plain[i - 1] === "q") vowel[i] = false;
      if (plain[i - 1] === "g" && plain[i - 2] === "n" && isVowel(i + 1)) {
        vowel[i] = false;
      }
    }
  }

  // The nuclei: one per syllable, each the vowel or the pair of vowels it
  // is sung on. Everything between them is the consonants to be divided.
  const pairs = ["ae", "oe", "au"];
  const spelled = plain.join("");
  const nuclei = [];
  for (let i = 0; i < plain.length; i++) {
    if (!vowel[i]) continue;
    let end = i;
    if (vowel[i + 1] && pairs.includes(plain[i] + plain[i + 1])) {
      end = i + 1;
      // Except in the Hebrew names, where the two vowels are sung
      // separately: Is-ra-el, Mi-cha-el, Ra-pha-el, Na-tha-na-el. They all
      // end in -ael, which is as near a rule as there is — Latin's own
      // words have no such ending, and nothing else in the letters
      // distinguishes the two. (The word for air is the one that gets
      // away: a-er, read here as one syllable.)
      if (plain[i] === "a" && plain[i + 1] === "e" && spelled.endsWith("ael") &&
          i + 2 === plain.length - 1) {
        end = i;
      }
    }
    nuclei.push({ from: i, to: end });
    i = end;
  }
  if (!nuclei.length) return null; // no vowel in it, so not a word

  // Where each syllable begins. The first one begins at the beginning,
  // whatever consonants are in front of its vowel.
  const cuts = [0];
  for (let n = 1; n < nuclei.length; n++) {
    const after = nuclei[n - 1].to + 1;
    const before = nuclei[n].from;
    cuts.push(after + latinCarry(plain, after, before));
  }

  const out = [];
  for (let i = 0; i < cuts.length; i++) {
    const end = i + 1 < cuts.length ? cuts[i + 1] : letters.length;
    out.push(letters.slice(cuts[i], end).join(""));
  }
  return out;
}

// latinCarry says how many of the consonants between two vowels stay with
// the first of them.
function latinCarry(plain, from, to) {
  const run = plain.slice(from, to);
  if (!run.length) return 0;
  // x is two sounds in one letter and closes the syllable it follows:
  // dix-it, ex-cel-sis.
  if (run[0] === "x") return 1;

  // The pairs that are one consonant. Counted as one so that the rule
  // about two consonants is not applied to the two halves of a single
  // sound: a-gnus and ma-chi-na, not ag-nus and mach-i-na.
  const digraphs = ["ch", "ph", "th", "rh", "gn", "qu"];
  const units = [];
  for (let i = 0; i < run.length; i++) {
    if (i + 1 < run.length && digraphs.includes(run[i] + run[i + 1])) {
      units.push(run[i] + run[i + 1]);
      i++;
      continue;
    }
    units.push(run[i]);
  }

  if (units.length === 1) return 0; // one consonant begins the next syllable
  if (units.length === 2) {
    const [a, b] = units;
    // s before a mute, and a mute before l or r, are never divided:
    // ho-stis, Chri-stus, pa-schae, pa-tris.
    //
    // Before a mute, not before any consonant: Latin begins words with st,
    // sp and sc and never with sr or sl, and the broader rule divided
    // Is-ra-el as I-sra-el.
    if (a === "s" && latinAfterS.includes(b[0])) return 0;
    if (a.length === 1 && latinMutes.includes(a) && (b === "l" || b === "r")) {
      return 0;
    }
    return a.length; // divided, the first closing the syllable
  }
  // Three or more: the first closes the syllable and the rest begin the
  // next one — san-ctus, mon-stro, ex-em-plum.
  return units[0].length;
}

// How many semitones above C each letter sits, naturally.
const letterSemis = { c: 0, d: 2, e: 4, f: 5, g: 7, a: 9, b: 11 };

// chordNotesOf spells a chord symbol out as the notes it is made of.
//
// qualities is the table from the server, which owns what a chord is; this
// owns the letters. Nothing here knows that maj7 has an eleventh in it, and
// nothing there knows that the third of E flat is spelled G.
//
// The spelling is the point. Four semitones above C is E or F flat, and the
// difference between the two is the difference between a chord and a puzzle:
// what makes it E is being the third, so each tone is spelled on the letter
// its degree lands on and given whatever accidental makes it sound right.
// Doing it the other way about — picking the nearest black note and calling
// it a sharp — gives Cmaj7 a B and E flat major a D sharp, and a page of
// those is a page nobody can read.
//
// A quality the table does not know gives back nothing, because a chord
// filled in with the triad somebody probably meant is a chord that will be
// read, believed and played.
function chordNotesOf(symbol, octave, qualities) {
  if (!qualities) return null;
  const text = String(symbol).trim();
  // The root, and everything after it. A flat or a sharp belongs to the
  // root; a lower-case "b" straight after a letter is the flat and not the
  // start of the quality, which is why the accidentals are spelled out here
  // rather than left to a looser pattern.
  const m = /^([A-Ga-g])(##|bb|#|b|x|♯|♭|𝄪|𝄫)?(.*)$/.exec(text);
  if (!m) return null;
  // A slash bass is where the chord sits, not what it is made of. The
  // notes are the same either way, so the bass is dropped rather than
  // guessed at.
  const after = m[3].split("/")[0];
  const tones = qualities[after] ?? qualities[after.toLowerCase()];
  if (!tones) return null;

  const letters = "cdefgab";
  const letter = m[1].toLowerCase();
  const alter = { "#": 1, "♯": 1, "##": 2, x: 2, "𝄪": 2,
                  b: -1, "♭": -1, bb: -2, "𝄫": -2 }[m[2]] || 0;
  const from = letters.indexOf(letter);
  const oct = octave === undefined || octave === null ? 4 : Math.trunc(Number(octave));
  const rootSemi = letterSemis[letter] + alter;

  const marks = { 2: "x", 1: "#", 0: "n", "-1": "b", "-2": "bb" };
  const out = [];
  for (const t of tones) {
    const deg = from + t.degree;
    const up = letters[deg % 7];
    // Where the letter has crossed a C, and so an octave, on the way.
    const crossed = Math.floor(deg / 7);
    // What that letter sounds at, counted from the root's own C, and what
    // it has to be sharpened or flattened by to land where the chord says.
    const plain = letterSemis[up] + 12 * crossed;
    const want = rootSemi + t.semitones;
    const need = want - plain;
    if (!(need in marks)) return null; // nothing anybody would write
    // Every note spelled out, accidental or natural, because a script may
    // be writing onto a staff whose key signature is not the one it was
    // thinking in — a plain letter there is a different note.
    out.push(up + marks[need] + String(oct + crossed));
  }
  return out;
}

function transposeName(pitch, steps) {
  const m = /^([a-gA-G])([#sbxnSBXN]*)(-?\d+)?$/.exec(String(pitch).trim());
  if (!m) return pitch;
  const letters = "cdefgab";
  const from = letters.indexOf(m[1].toLowerCase());
  if (from < 0) return pitch;
  const octave = m[3] === undefined ? 4 : Number(m[3]);
  // Counted from C of octave zero, so that moving across a C is moving
  // into the next octave without a special case for it.
  const index = octave * 7 + from + steps;
  let letter = index % 7;
  let oct = Math.floor(index / 7);
  if (letter < 0) {
    letter += 7;
    oct -= 1;
  }
  return letters[letter] + (m[3] === undefined ? "" : String(oct));
}
