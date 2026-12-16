// @name  Remove repeated dynamics
// @about takes away every dynamic that says again the level the staff is already at
// @menu  Scripts

// Remove repeated dynamics.
//
// A p, four bars of music, and another p: the second one says nothing the
// first did not. They come in with imported files, with parts copied
// together a page at a time, and with every bar a dynamic was pasted
// into, and on the page each one reads as a change that is not there.
//
// Each staff is read from the start of the piece, keeping the level it is
// at. A dynamic that names that level again is taken away. Anything that
// makes the level uncertain means the next dynamic is a real one and is
// kept, even if it names the same level as before:
//
//   - a hairpin, or cresc., dim. and the like written as words
//   - an accent dynamic: sfz, sf, fp, rfz
//   - a new movement, and the start of a first or second ending
//
// A dynamic marked subito is always kept.
//
// With bars picked up, only those are changed. The level is still read
// from the start of the piece, so the first dynamic in the stretch is
// compared with the one before it. Everything taken away is one undo.

// The marks that say how loud to play from here on.
const LEVELS = ["niente", "pppp", "ppp", "pp", "p", "mp", "mf",
  "f", "ff", "fff", "ffff"];
// Words that move the level, so that the dynamic after them is a new one.
const MOVING = /cresc|dim|decresc|morendo|calando|smorz|perdendo|rinforz/i;
const SUBITO = /\bsub/i;

// "3/4" to three quarters, so that notes can be put in time order.
const fraction = (s) => {
  const [a, b] = String(s || "0").split("/").map(Number);
  return b ? a / b : a || 0;
};

const pick = staves();
const held = selection();
let bars = [1, score.bars], from = [1, pick.length];
if (held && held.count) {
  bars = [Math.min(held.from.bar, held.to.bar), Math.max(held.from.bar, held.to.bar)];
  from = [Math.min(held.from.staff, held.to.staff), Math.max(held.from.staff, held.to.staff)];
}
const inside = (bar, staff) =>
  bar >= bars[0] && bar <= bars[1] && staff >= from[0] && staff <= from[1];

const gone = [];
for (let s = 1; s <= pick.length; s++) {
  // The level the staff is at, or "" where nobody can say.
  let level = "";
  for (let b = 1; b <= score.bars; b++) {
    await progress((s - 1) * score.bars + b, pick.length * score.bars);
    const bar = measure(b, s);
    if (!bar) continue;
    if (bar.section || (bar.ending && bar.ending.length)) level = "";

    // Every voice of the staff together, in the order they are played.
    const here = bar.notes.slice().sort((x, y) =>
      fraction(x.at) - fraction(y.at) || (x.voice || 1) - (y.voice || 1));
    for (const n of here) {
      const words = (n.text || []).join(" ");
      if (n.dynamic) {
        const said = n.dynamicText || n.dynamic;
        if (LEVELS.indexOf(n.dynamic) < 0) {
          level = "";
        } else if (said === level && !SUBITO.test(words) && inside(b, s)) {
          at(b, s, n.place, n.voice || 1);
          dynamic("none");
          gone.push("bar " + bar.number + ", " + pick[s - 1].name + ": " + said);
        } else {
          level = said;
        }
      }
      // After the dynamic, because a hairpin starts from the level written
      // on the note it starts on.
      if (n.hairpin || MOVING.test(words)) level = "";
    }
  }
}

// Back where the cursor was, rather than after the last mark taken away.
if (held && gone.length) at(held.bar, held.staff, held.at);
if (!gone.length) {
  say("No dynamic repeats the one before it.");
} else {
  say("Removed " + gone.length + " repeated dynamic" +
      (gone.length === 1 ? "" : "s") + ":");
  for (const g of gone.slice(0, 40)) say(g);
  if (gone.length > 40) say("and " + (gone.length - 40) + " more.");
}
