# Writing scripts

A script is a short JavaScript program that reads a score, writes into it,
or both. One gives you a scale in every key, another puts an accent on every
downbeat of a piece, another counts how many sixteenth notes there are. If a
job would take you an afternoon of clicking and can be said as a rule, it can
be a script.

This page takes you from a three-line script to one you would put on a menu,
then gives you more examples to copy, and ends with the full list of what a
script can say.

You need to know a little JavaScript — `const`, `for`, `if`, a function.
You do not need to know anything about how Gscore works inside.

## Where scripts live

There are three ways to run a script.

**The console.** <span class="menu-path">Insert → Script console…</span>
opens a box to type a script in and run it. It is the place to try things
out. The console also has a few complete examples to open and read.

**The Scripts menu.** Every `.js` file in your plugins folder is an entry on
the <span class="menu-path">Scripts</span> menu. The folder is
`Documents/Gscore/plugins` in your home folder (the menu shows its full path
at the bottom). Putting a file there installs it, and deleting the file
uninstalls it. The menu is read again each time a window opens.

**The command line.** `gscore -run script.js -convert out.gscore in.gscore`
runs a script on a file and writes the result under another name. See
[From the command line](#from-the-command-line).

A score can also carry scripts of its own. Opening the score never runs
them: they are shown to you, and you run them yourself if you want to.

## A first script

Open the console on a new score, type this, and press Run:

```js
note("c4", 4);
note("e4", 4);
note("g4", 2);
```

Three notes appear: two quarter notes and a half note. `"c4"` is middle C;
the number is the length — 1 is a whole note, 2 a half, 4 a quarter, 8 an
eighth, 16 a sixteenth, 32 and 64 after that.

Now a loop, which is what a script is for:

```js
for (const p of ["c4", "d4", "e4", "f4", "g4", "a4", "b4", "c5"]) note(p, 8);
say("Eight eighth notes.");
```

`say` prints a line in the panel that opens when the script finishes.
Press <kbd>⌘Z</kbd> (<kbd>Ctrl+Z</kbd>) and the eight notes go away together:
everything one script writes is one undo.

## How a script runs

Five rules explain almost every surprise.

**It reads first and writes after.** `note()` does not write a note at that
moment: it adds the note to a list, and the whole list is written when the
script ends. So what `notes()` or `measure()` read is the score as it was
when you pressed Run, never what the script has just written. Read what you
need, then write.

**If it stops with an error, nothing is written.** A mistake halfway through
leaves the score untouched and shows the error.

**It has a budget.** A script may write 4,000 things and run for three
seconds. A loop that never ends is stopped and says so. (A loop that calls
nothing at all, `while (true) {}`, cannot be stopped this way: don't write
one.)

**Bars, staves and voices are counted from one,** the way the page numbers
them. Bar 1 is the first bar, staff 1 the top staff.

**Some commands are not a script's to run.** A script writes music. It
cannot open, save or print files, undo, play, or change the window.

Two practical points follow from the way a script is run. It is the body of
a function, so `return` stops it early — `if (!answer) return say("Nothing
written.");` is a common line. And the script's words (`note`, `staff`,
`bar`, `key` and the rest, and also `score` and `input`) are names already
taken: `const staff = 2;` is an error. Call your variable something else.

## From A to Z: a scale exercise

This walks through a complete script, the kind you would put on the menu: it
asks which scale and which key, and writes the scale up and down after the
music already on the staff, one key per pair of bars. Asked for all twelve
keys, it writes a whole page of practice.

### 1. The heading

Three comment lines at the top give the script its place on the menu:

```text
// @name  Scales
// @about writes a scale up and down, in one key or in all twelve, after the music on the staff
// @menu  Scripts
```

`@name` is what the menu says, and `@about` its tooltip. `@menu Scripts` is
what puts it on the menu at all: a file without it stays in the folder and
off the menu, which is useful for a script you have not finished.

### 2. The music theory, as data

A scale is a pattern of semitones above its keynote. Writing that down as a
table keeps the rest of the script short, and adding a scale later is one
more line:

```text
const KINDS = {
  "major":          [0, 2, 4, 5, 7, 9, 11],
  "natural minor":  [0, 2, 3, 5, 7, 8, 10],
  "harmonic minor": [0, 2, 3, 5, 7, 8, 11],
};
```

### 3. Spelling the notes

Here is the one real problem in the script. The notes of F sharp major are
F♯ G♯ A♯ B C♯ D♯ **E♯**, not F: every scale uses each letter once. So each
note takes the next letter up, and then gets whatever accidental brings that
letter to the pitch the scale wants. Work out the letter and the pitch
separately, and the difference between them is the accidental:

```text
const LETTERS = ["c", "d", "e", "f", "g", "a", "b"];
const ABOVE_C = [0, 2, 4, 5, 7, 9, 11];
const SIGN = { "-2": "bb", "-1": "b", "0": "n", "1": "#", "2": "##" };

function spell(tonic, steps, degree, octave) {
  const letter = LETTERS.indexOf(tonic[0].toLowerCase());
  const shift = { "#": 1, "b": -1 }[tonic.slice(1)] || 0;
  const climb = letter + degree;
  const name = LETTERS[climb % 7];
  const higher = Math.floor(climb / 7);
  const wanted = ABOVE_C[letter] + shift + steps[degree % 7] +
                 12 * Math.floor(degree / 7);
  const plain = ABOVE_C[climb % 7] + 12 * higher;
  return name + SIGN[wanted - plain] + (octave + higher);
}
```

Every note gets its accidental written out, `n` for a natural included. A
note written `"f4"` follows the key signature; `"fn4"` is F natural whatever
the signature says. Spelling everything means the scale is right on any
staff, and Gscore only prints the signs that are needed. `##` is a double
sharp and `bb` a double flat, so G sharp harmonic minor comes out with its
F double sharp.

### 4. Asking

`ask` puts a question up and waits for the answer, which is why it needs
`await`. Given a list it shows a menu; given text it shows a box with that
text already in it. Closing the question answers `null`, and the script
should stop rather than write something nobody asked for:

```text
const kind = await ask("Which scale?", Object.keys(KINDS));
if (!kind) return say("Nothing written.");
```

A choice can show one thing and answer another:
`{ value: "8", label: "Eighth notes" }`.

### 5. Finding where to write

The script writes on the staff the cursor is on, starting in the bar after
the last note there. `selection()` says where the cursor is, `staves()`
describes each staff, and `notes(bar, staff)` lists what is in a bar:

```text
const here = selection();
const target = here ? here.staff : 1;
const info = staves()[target - 1];
let last = 0;
for (let b = 1; b <= info.bars; b++) {
  if (notes(b, target).some((n) => !n.rest)) last = b;
}
at(last + 1, target);
```

`at(bar, staff)` moves the cursor; the bar is made if the score is not that
long yet.

### 6. Filling bars

What happens to a note that does not fit in the bar depends on a setting,
<span class="menu-path">Bar → Keep bars to the meter</span>: on, it goes into
the next bar; off, the bar takes it and runs long. A script that counts its
own bars and calls `bar()` when one is full writes the same music either
way. Lengths are in whole notes, so an eighth is `1 / 8`:

```text
const [beats, unit] = info.time.match(/(\d+)\/(\d+)/).slice(1).map(Number);
const whole = beats / unit;   // a bar of 4/4 is one whole note long
let filled = 0;
function put(pitch, length) {
  if (filled >= whole) { bar(); filled = 0; }
  if (pitch) note(pitch, length); else rest(length);
  filled += 1 / length;
}
```

The full script below also fills the end of the last bar with rests that
start on the beat, so 15 eighth notes in 4/4 end with one eighth rest.

### 7. Saying what was done

A script that writes forty bars should say where they are. `say` takes any
number of things and prints them on one line.

### The whole script

Save this as `scales.js` in your plugins folder. Then put the cursor on a
staff and choose <span class="menu-path">Scripts → Scales</span>.

```js
// @name  Scales
// @about writes a scale up and down, in one key or in all twelve, after the music on the staff
// @menu  Scripts

// What each kind of scale is: how many semitones each note is above the
// keynote.
const KINDS = {
  "major":          [0, 2, 4, 5, 7, 9, 11],
  "natural minor":  [0, 2, 3, 5, 7, 8, 10],
  "harmonic minor": [0, 2, 3, 5, 7, 8, 11],
};

// The twelve keys round the circle of fifths, spelled the way each is
// usually written: D flat major rather than C sharp, F sharp minor rather
// than G flat.
const KEYS = {
  major: ["C", "G", "D", "A", "E", "B", "F#", "Db", "Ab", "Eb", "Bb", "F"],
  minor: ["A", "E", "B", "F#", "C#", "G#", "Eb", "Bb", "F", "C", "G", "D"],
};

// The seven letters, and how far each is above C.
const LETTERS = ["c", "d", "e", "f", "g", "a", "b"];
const ABOVE_C = [0, 2, 4, 5, 7, 9, 11];
// How a note is spelled, by how far it is from its plain letter.
const SIGN = { "-2": "bb", "-1": "b", "0": "n", "1": "#", "2": "##" };

// spell names one note of a scale: the next letter up, sharpened or
// flattened to the pitch the scale wants.
function spell(tonic, steps, degree, octave) {
  const letter = LETTERS.indexOf(tonic[0].toLowerCase());
  const shift = { "#": 1, "b": -1 }[tonic.slice(1)] || 0;
  const climb = letter + degree;                // letters, counted up
  const name = LETTERS[climb % 7];
  const higher = Math.floor(climb / 7);         // octaves above the keynote's C
  const wanted = ABOVE_C[letter] + shift + steps[degree % 7] +
                 12 * Math.floor(degree / 7);
  const plain = ABOVE_C[climb % 7] + 12 * higher;
  return name + SIGN[wanted - plain] + (octave + higher);
}

// 1. Ask what to write, and stop if a question is closed.
const kind = await ask("Which scale?", Object.keys(KINDS));
if (!kind) return say("Nothing written.");
const keys = KEYS[kind === "major" ? "major" : "minor"];
const which = await ask("In which key?", ["All twelve", ...keys]);
if (!which) return say("Nothing written.");
const octaves = Number(await ask("How many octaves?", ["1", "2"]));
if (!octaves) return say("Nothing written.");
const len = Number(await ask("In which notes?",
  [{ value: "8", label: "Eighth notes" }, { value: "16", label: "Sixteenth notes" },
   { value: "4", label: "Quarter notes" }]));
if (!len) return say("Nothing written.");

// 2. Find where to write: the staff the cursor is on, in the first bar
// after its music.
const here = selection();
const target = here ? here.staff : 1;
const info = staves()[target - 1];
let last = 0;
for (let b = 1; b <= info.bars; b++) {
  if (notes(b, target).some((n) => !n.rest)) last = b;
}
const first = last + 1;
at(first, target);

// 3. Write, counting the bar as it fills, so that the music is the same
// whether or not the bars are kept to the meter.
const [beats, unit] = (info.time.match(/(\d+)\/(\d+)/) || [0, 4, 4])
  .slice(1).map(Number);
const whole = beats / unit;   // how long a bar is, in whole notes
let filled = 0;               // how much of this bar is written
let barNow = first;
function put(pitch, length) {
  if (filled >= whole - 1e-9) {
    bar();
    filled = 0;
    barNow++;
  }
  if (pitch) note(pitch, length); else rest(length);
  filled += 1 / length;
}
// Rests to the end of the bar, each starting where a rest of its length
// can: an eighth on the off-beat, then a quarter on the beat.
function finishBar() {
  while (filled > 1e-9 && filled < whole - 1e-9) {
    let length = 1;
    while (length < 64 &&
           (1 / length > whole - filled + 1e-9 ||
            Math.abs(filled * length - Math.round(filled * length)) > 1e-9)) {
      length *= 2;
    }
    put(null, length);
  }
}

// The keynote goes in the octave that suits the clef.
const octave = { bass: 2, tenor: 3, alto: 3 }[info.clef] ?? 4;
const steps = KINDS[kind];
const top = 7 * octaves;
const written = [];
for (const tonic of which === "All twelve" ? keys : [which]) {
  // The bar the scale starts in: the next one, if this one is full.
  const from = filled >= whole - 1e-9 ? barNow + 1 : barNow;
  written.push("bar " + from + ": " + tonic + " " + kind);
  for (let d = 0; d <= top; d++) put(spell(tonic, steps, d, octave), len);
  for (let d = top - 1; d >= 0; d--) put(spell(tonic, steps, d, octave), len);
  finishBar();
}

// 4. Say what was done. Everything above is one undo.
say("Wrote " + written.length + " scale" + (written.length === 1 ? "" : "s") +
    " on " + info.name + ":");
for (const w of written) say(w);
```

Ways to take it further, each a few lines: a melodic minor that goes up one
way and down another (two tables instead of one); scales in thirds (write
degree `d` then `d + 2`); arpeggios (degrees 0, 2, 4 and 7 only); a choice of
starting octave added to the questions.

## More examples

Each of these is complete: save it in the plugins folder and it is on the
menu.

### Accents on downbeats

Writes by running one of the editor's own commands. `at(bar, staff, place,
voice)` stands the cursor just after a note, and `run("artic-accent")` does
what the Accent key does to the note before the cursor. `n.place` and
`n.voice` come from `notes()`, so the accent lands on the note that was
read, in its own voice.

```js
// @name  Accents on downbeats
// @about puts an accent on the first note of every bar, in what is picked up or in the whole score
// @menu  Scripts

// With bars picked up, only those; with nothing picked up, every bar of
// every staff.
const held = selection();
const all = staves();
let bars = [1, score.bars], from = [1, all.length];
if (held && held.count) {
  bars = [Math.min(held.from.bar, held.to.bar), Math.max(held.from.bar, held.to.bar)];
  from = [Math.min(held.from.staff, held.to.staff), Math.max(held.from.staff, held.to.staff)];
}

let added = 0, already = 0;
for (let s = from[0]; s <= from[1]; s++) {
  for (let b = bars[0]; b <= bars[1]; b++) {
    for (const n of notes(b, s)) {
      // On the downbeat: "0/1" is the start of the bar. A rest has nothing
      // to accent, and a note tied over from the bar before is not struck
      // again, so it is left alone too.
      if (n.at !== "0/1" || n.rest || n.tieStop) continue;
      if ((n.articulations || []).includes("accent")) {
        already++;
        continue;
      }
      // Stand just after the note, in its own voice, and run the command
      // the Accent key runs.
      at(b, s, n.place, n.voice || 1);
      run("artic-accent");
      added++;
    }
  }
}

// Back where the cursor was.
if (held) at(held.bar, held.staff, held.at);
say(added ? "Accented " + added + " downbeat" + (added === 1 ? "" : "s") + "."
          : "No downbeat was left to accent.");
if (already) say(already + " already had an accent.");
```

The same shape — walk the bars, pick notes by a rule, `at()` then `run()` —
gives staccato on every note before a rest, tenuto on every half note, and
so on.

### Note lengths

Reads and reports, and changes nothing. It also draws: `draw(svg, caption)`
puts a picture in the result panel. `currentColor` takes the panel's own
text colour, so the chart reads in the light theme and the dark one.

```js
// @name  Note lengths
// @about counts the notes of each length on every staff, and draws it
// @menu  Scripts

// What the lengths are called, by the number the score gives them.
const NAMES = { 1: "whole", 2: "half", 4: "quarter", 8: "eighth",
                16: "16th", 32: "32nd", 64: "64th" };

// Count. A chord is one thing played, so it counts once; a rest is not a
// note; a note tied from the one before is the same sound carrying on.
const count = {};
let total = 0;
for (const st of staves()) {
  for (let b = 1; b <= st.bars; b++) {
    for (const n of notes(b, st.number)) {
      if (n.rest || n.tieStop) continue;
      const name = (NAMES[n.length] || "1/" + n.length) + (n.dots ? " dotted" : "");
      count[name] = (count[name] || 0) + 1;
      total++;
    }
  }
}
if (!total) return say("There are no notes to count.");

// Longest first, the way a list of lengths is read.
const rows = Object.entries(count).sort((x, y) =>
  Object.values(NAMES).indexOf(x[0].split(" ")[0]) -
  Object.values(NAMES).indexOf(y[0].split(" ")[0]) || x[0].localeCompare(y[0]));
for (const [name, n] of rows) {
  say(name.padEnd(16) + String(n).padStart(6) + "  " +
      (100 * n / total).toFixed(1) + "%");
}
say("total".padEnd(16) + String(total).padStart(6));

// The same as a picture: one bar per length.
const most = Math.max(...rows.map((r) => r[1]));
const rowH = 22, labelW = 110, barW = 260;
let svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${labelW + barW + 60}" ` +
          `height="${rows.length * rowH + 8}" font-size="13" fill="currentColor">`;
rows.forEach(([name, n], i) => {
  const y = 4 + i * rowH, w = Math.max(1, Math.round(barW * n / most));
  svg += `<text x="0" y="${y + 15}">${name}</text>` +
         `<rect x="${labelW}" y="${y + 3}" width="${w}" height="${rowH - 8}" opacity=".7"/>` +
         `<text x="${labelW + w + 6}" y="${y + 15}">${n}</text>`;
});
draw(svg + "</svg>", total + " notes");
```

### Pick up a pitch

Picks up every note of one pitch, the way clicking them one by one with
<kbd>⌘</kbd> held would. When the script ends they are still picked up, so
whatever you do next, such as an accidental, a colour or a delete, is done
to all of them.

`pickUp()` takes notes exactly as `notes()` gave them back: each note knows
its own staff, bar, place and voice. A chord is read as well as a single
note: `pitch` is a note's pitch, or the lowest note of a chord, and `chord`
lists the other notes above it.

The pitch can be given to the script instead of asked for: `input` is what
the command line's `-input` hands it, and `null` in the editor. Checking it
first is how one script serves both.

```js
// @name  Pick up a pitch
// @about picks up every note of one pitch, so the next command acts on all of them
// @menu  Scripts

// "F#" finds every F sharp, in any octave; "F#4" only the one above
// middle C. Spelled as written: G flat is not F sharp. From the command
// line the pitch can come in as -input '{"pitch": "F#"}'.
const asked = input && input.pitch
  ? input.pitch
  : await ask("Which note? A name finds it in every octave; " +
              "with a number, only that one.", "F#");
if (!asked) return say("Nothing looked for.");
const want = asked.trim().replace(/^([a-g])/, (c) => c.toUpperCase());
if (!/^[A-G](#{1,2}|b{1,2})?\d?$/.test(want)) {
  return say(asked + " is not a note name — F#, Bb, C4.");
}
const anyOctave = !/\d$/.test(want);
const matches = (pitch) =>
  anyOctave ? pitch.replace(/\d+$/, "") === want : pitch === want;

const found = [];
for (const st of staves()) {
  for (let b = 1; b <= st.bars; b++) {
    for (const n of notes(b, st.number)) {
      // pitch is the lowest note; a chord lists the others above it.
      if (!n.rest && [n.pitch, ...(n.chord || [])].some(matches)) found.push(n);
    }
  }
}
if (!found.length) return say("No " + want + " anywhere in the score.");

pickUp(found);
// By staff, with the bars as a player would read them.
for (const st of staves()) {
  const here = found.filter((n) => n.staff === st.number)
    .map((n) => measure(n.bar, n.staff).number);
  if (here.length) say(st.name + ": bars " + [...new Set(here)].join(", "));
}
say(found.length + " picked up.");
```

`measure(b, staff).number` is the bar number printed on the page, which
can differ from `n.bar`, the bar's position: a pickup bar or a score that
restarts its numbering makes them part company.

### Staccato on the short notes

Picks up notes and runs a command on them. One `run()` does all the notes
that are picked up, the way one key press does in the editor. `pickUp()`
with nothing puts them down at the end, so the script leaves no selection
behind.

```js
// @name  Staccato on the short notes
// @about a staccato on every note of an eighth or shorter
// @menu  Scripts

// What counts as short can be given from the command line:
// -input '{"longest": 16}' marks sixteenths and shorter only.
const longest = (input && input.longest) || 8;

let marked = 0;
for (const st of staves()) {
  const short = [];
  for (let b = 1; b <= st.bars; b++) {
    for (const n of notes(b, st.number)) {
      if (n.rest || n.length < longest) continue;
      if ((n.articulations || []).includes("staccato")) continue;
      // A note tied on sounds longer than it is written.
      if (n.tieStart) continue;
      short.push(n);
    }
  }
  if (!short.length) continue;
  // One staff at a time: picked up together, they take one command.
  pickUp(short);
  run("artic-staccato");
  marked += short.length;
}
pickUp();
say(marked ? `${marked} notes marked staccato.` : "No short notes without one.");
```

### The ones Gscore comes with

Your plugins folder starts with five scripts, each written to be read:

| Script | Shows how to |
|---|---|
| Remove repeated dynamics | walk every staff keeping track of a state, and change marks with `at()` and `dynamic()` |
| Parallel fifths and octaves | compare two staves note against note, and report by bar |
| Accompaniment from the chord symbols | read chord symbols and write chords from them with `chordNotes()` |
| Divide a Latin text into syllables | work with text from `ask()`, with `latinSyllables()` |
| Flute fingerings | draw a picture for each note with `draw()` |

## From the command line

```text
gscore -run SCRIPT.js -convert OUT.gscore IN.gscore
```

runs the script on `IN.gscore` and writes the result to `OUT.gscore`.
`IN.gscore` is not changed. Any format Gscore reads and writes works the
same way: `-convert out.musicxml in.musicxml`, or a different format out
than in. `-o OUT.pdf` engraves the result instead, and `-describe` prints
it.

A `.gscore` written this way keeps the versions the input had, with the run
as the newest one: `git log` on it shows `Ran SCRIPT.js`.

Questions are answered with `-answer`, once per question, in the order the
script asks them:

```text
gscore -run scales.js -answer "harmonic minor" -answer "F#" -answer 2 \
       -convert practice.gscore piece.gscore
```

A question with no `-answer` left takes the answer it offers: the text
already in the box, or the first choice in the list. Each question and the
answer it got is printed, so you can see what was chosen. What the script
says with `say` is printed too.

Some things are different without a window:

- Nothing is picked up, so `selection()` is `null` and the cursor starts at
  bar 1 of staff 1. A script that works "on what is picked up, or on
  everything" works on everything. A script can still pick notes up itself
  with `pickUp()`.
- `draw()` pictures are not shown; the command line says how many there
  were.
- `run()` can do these, on what is picked up or, with nothing picked up,
  on the note before the cursor: the articulations, `tie`, `slur`,
  `beam`, `stem-up` and `stem-down`, `hairpin-cresc` and `hairpin-dim`,
  `delete`, and `transpose-up` and `transpose-down` (the whole piece when
  nothing is picked up, as in the editor). Also the `dur-…` lengths,
  `add-measure`, `clear-selection`, `cursor-left` and `cursor-right`,
  `write-note` and `write-rest`. Any other command stops the script with
  a message saying to run it in the editor.
- `write()` takes the typing language as it does in the editor, apart from a
  line of ABC.

A script can be given data to work from with `-input`, as JSON: a file, or
the JSON itself. The script reads it as `input`:

```text
gscore -run short-staccato.js -input '{"longest": 16}' -convert out.gscore in.gscore
gscore -run pick-a-pitch.js -input settings.json -describe in.gscore
```

`input` is whatever the JSON is: an object, a list, a number. Without
`-input`, and always in the editor, it is `null`, so a script that wants to
run both ways checks for it and asks otherwise:
`const key = input ? input.key : await ask("Which key?", "D");`.

If the script stops with an error, no file is written. `-run` refuses to
write over the file it read: give the result another name.

## What a script can say

### Writing

| Word | Does |
|---|---|
| `note(pitch, len)` | a note: `note("c#4", 8)`. The length is 1, 2, 4, 8, 16, 32 or 64; left out, it is the length chosen in the palette (a quarter note on the command line) |
| `rest(len)` | a rest |
| `chord(pitches, len)` | a chord, from the bottom: `chord(["c4", "e4", "g4"], 2)` |
| `step(n, len)` | a note `n` steps from the one before: `step(2)` is a third up, `step(-1)` a step down |
| `bar()` | go to the start of the next bar, making one if the music has run out |
| `at(bar, staff, place, voice)` | move the cursor. Without `place`, to the start of the bar; with it, just after that note; with `voice`, in that voice |
| `staff(instrument, opts)` | add a staff and give back its number: `const v = staff("violin", { name: "Violin I" })`. On a new, empty score the first one replaces the empty staff |
| `key(fifths)` | the key signature of the piece: `key(3)` is three sharps, `key(-2)` two flats |
| `dynamic(name)` | a dynamic on the note before the cursor: `dynamic("mf")`; `dynamic("none")` takes it off |
| `drum(which, len)` | on a drum staff, by name: `drum("snare drum", 8)` |
| `write(line)` | a line of the typing language: `write("4.c 8d | 2e")`. Dotted notes, ties, slurs, barlines — anything the other words do not cover. <span class="menu-path">Help → How to type music</span> is the full list |
| `pickUp(notes)` | pick up notes, as clicking or dragging over them does: one note or a list of them, as `notes()` gives them back. `pickUp()` puts everything down. The cursor goes after the first. What is picked up when the script ends stays picked up |
| `run(name)` | one of the editor's commands, by the name the keyboard shortcuts window gives it: `run("tie")`, `run("artic-staccato")`. The start of a name is enough when only one command has it |

Pitches are a letter, then any accidentals — `#`, `##`, `b`, `bb`, or `n`
for a natural — then the octave: `c4` is middle C, `b3` the B below it.
Without `n`, a note follows the key signature.

### Reading

| Word | Gives |
|---|---|
| `notes(bar, staff)` | what is in a bar, as a list of notes and rests (see below) |
| `measure(bar, staff)` | what is on a bar rather than in it: `number` (as printed), `clef`, `key`, `time`, `barline`, `marker` (rehearsal mark), `section`, `tempo`, `ending`, `repeat`, and `notes` as above. Only what is set on that bar is there |
| `staves()` | each staff: `number`, `name`, `instrument`, `clef`, `key`, `time`, `transpose` (semitones from written to sounding), `bars` |
| `selection()` | where the cursor is and what is picked up: `staff`, `bar`, `at` (how many notes are before the cursor), `count` (how many are picked up), and `from` and `to` (`staff`, `bar`, `index`) when there is a stretch. `null` when there is no cursor |
| `score` | `score.bars`, `score.staves`, and `score.staffNames` |
| `input` | what the command line's `-input` gave the script, read from JSON; `null` when there is none, and in the editor |
| `transpose(pitch, steps)` | a pitch moved by steps of the scale: `transpose("c4", 4)` is `"g4"` |
| `chordNotes(symbol, octave)` | the notes of a chord symbol, ready for `chord()`: `chordNotes("Am7")` is `["an4", "cn5", "en5", "gn5"]` |
| `latinSyllables(word)` | a Latin word divided as it is sung: `["al", "le", "lu", "ia"]` |
| `await ask(question, answer)` | asks, and gives back the answer, or `null` if the question was closed. `answer` is either text to start the box with, or a list of choices — strings, or `{ value, label }` |

Each note or rest from `notes()` has:

| Field | Is |
|---|---|
| `pitch` | `"F#4"`; for a chord, its lowest note |
| `chord` | for a chord, the other notes, lowest first |
| `midi`, `chordMidi` | the same pitches as MIDI numbers, for comparing: middle C is 60 |
| `rest` | `true` for a rest |
| `length`, `dots` | 4 for a quarter note, and how many dots |
| `at` | where in the bar it starts, as a fraction of a whole note: `"0/1"`, `"1/4"`, `"3/8"` |
| `beats` | how long it lasts, the same way |
| `staff`, `bar` | where it is, counted from 1 like `notes(bar, staff)`; `bar` is the bar's position, not its printed number |
| `voice`, `place` | its voice (1 to 4), and its place in that voice from 1. `at(bar, staff, place, voice)` stands just after it, and `pickUp(n)` picks it up |
| `accidental` | the sign printed, if any |
| `articulations` | `["staccato", "accent"]` and so on |
| `dynamic`, `dynamicText` | the dynamic, and what it says if that is more |
| `hairpin` | a crescendo or diminuendo that starts here |
| `tieStart`, `tieStop` | tied to the next note, or from the one before |
| `slurStart`, `slurStop` | where a slur starts and ends |
| `text`, `lyrics`, `chordSymbol`, `fingering` | words on the note |
| `tuplet`, `grace`, `tremolo`, `trill`, `octave`, `stem` | as named |

A field that does not apply is left out rather than empty, so
`(n.articulations || [])` is the safe way to read one.

### Showing

| Word | Does |
|---|---|
| `say(…)` | prints a line in the result panel; objects are shown as JSON |
| `draw(svg, caption)` | shows an SVG picture under what was said |
| `await progress(done, total)` | a progress bar, for a script that takes a while. The `await` is what lets the window draw it |

### Commands a script may run

These groups from <span class="menu-path">Help → Keyboard shortcuts</span>:
**Writing**, **Note lengths**, **Accidentals**, **Marks**, **Tuplets** and
**Selecting and moving**, and also `transpose-up` and `transpose-down`. Not
the modes (write with the mouse, piano mode, the typing bar) and not the
go-to-bar window: `at()` does that.

Most commands act on what is picked up, or on the note before the cursor
when nothing is. So the usual pattern is to read, choose the notes, pick
them up and run the command once:

```text
pickUp(notes(4).filter((n) => !n.rest));
run("slur");
```

Moving the cursor with `at()`, or writing a note, puts down what was picked
up, the way a click elsewhere does.

Notes are picked up by where they were when the script began, like
everything else it reads. If the script has already written or deleted
notes earlier in the same bar, a place counted before that can now point
at a different note.

## When it goes wrong

| It says | Because |
|---|---|
| *Identifier 'staff' has already been declared* | a variable has the name of one of the script's words; rename it |
| *there is no command called …* | the name is misspelled, or its start is shared by two commands; use the full name from the shortcuts window |
| *… is not a script's to run* | a file, undo, playing or window command |
| *… is not a note length* | the length is not 1, 2, 4, 8, 16, 32 or 64; for a dotted note use `write("4.c")` |
| *a script may write 4000 things* | a loop that does not end, or a very big job: split it in two |
| *this script has been running too long* | the same, on the clock |
| *there is no note for mf* | `dynamic()` before any note: write the note first, or `at()` to one |
| *there is nothing at place 5 of bar 3 on staff 1* | `pickUp()` was given a note that is not there, often because the script deleted or wrote notes earlier in that bar |
| *pickUp takes notes as notes() gives them back* | `pickUp()` was given something other than notes, or notes without `bar` and `place` |
| *… covers a passage: pickUp() the notes it goes over first* | a slur or hairpin needs two notes or more picked up |
| *… the command line does not have it* | a command the command line cannot run; run the script in the editor |
| the mark lands on the wrong note in a bar of two voices | `at()` was given no voice; pass `n.voice` from `notes()` |
