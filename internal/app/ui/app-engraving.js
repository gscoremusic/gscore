/*
 * app-engraving.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The engraving window and its pictures, and the flute's fingerings.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- what each engraving measurement does ---------- */

// A picture for each measurement, showing which gap it is.
//
// The number on its own says nothing: nobody knows what 0.4 of a staff
// space between an accidental and its note looks like, and a dialog of
// thirty-four numbered fields is thirty-four guesses. gscore 0.0.9 drew a
// little picture beside each one — the music in the ink of the words, and
// the distance being set marked in red — and that is the whole of what
// makes such a window usable. Same idea here, and the same two colours:
// black is what is written, red is what the field changes.
//
// Built from a description rather than drawn by hand, because thirty-four
// hand-drawn SVGs are thirty-four chances to mark the wrong gap. Each
// picture names its glyphs and where they stand, and the red mark is one
// span across or down.
//
//   g: [codepoint, x, staffStep]  a music glyph, by its place on the staff
//   l: [x0, y0, x1, y1, weight]   a plain line: a barline, a beam, a staff
//   b: [x0, y0, x1, y1, rise, flat, middle, tips, red, dotted]
//                                 a slur or a tie, as the blade it is cut
//                                 as: how far its middle rises in staff
//                                 spaces, how far its shoulders are pushed
//                                 out, and its weight at the middle and at
//                                 the tips
//   h: [x0, x1, step]             the red mark, measuring across
//   v: [x, step0, step1]          the red mark, measuring down; v2 a second
//   staff: step                   five staff lines behind it all
//
// x is in staff spaces from the left. A step is half a staff space, zero
// at the middle line and positive upwards, which is how the engraver
// counts everywhere else.
const KNOB_PICTURES = {
  // Notes and rests. The width of a slot is the distance from one note to
  // the next, so two notes and the gap between them.
  noteBase: { g: [["\ue1d5", 1, 0], ["\ue1d5", 6, 0]], h: [1.6, 6.6, -5] },
  // Two slots of different lengths, because the exponent is what sets how
  // much wider a long note's slot is than a short one's.
  noteExponent: { g: [["\ue1d3", 0.8, 0], ["\ue1d5", 5.6, 0], ["\ue1d5", 7.6, 0]],
    h: [1.4, 6.2, -5], h2: [6.2, 8.2, -5] },
  minNote: { g: [["\ue1d5", 1, 0], ["\ue1d5", 3.2, 0]], h: [1.6, 3.8, -5] },

  // Accidentals.
  beforeAccidental: { g: [["\ue1d5", 0.6, 0], ["\ue260", 4.3, 0], ["\ue1d5", 5.4, 0]],
    h: [1.6, 4.3, -5] },
  accidentalToNote: { g: [["\ue260", 1.6, 0], ["\ue1d5", 3.2, 0]], h: [2.5, 3.2, -5] },
  betweenAccidentals: { g: [["\ue260", 1, 0], ["\ue260", 2.4, 0], ["\ue1d5", 4, 0]],
    h: [1.9, 2.4, -5] },

  // Augmentation dots.
  dotToNote: { g: [["\ue1d5", 1, 0], ["\ue1e7", 3, 1]], h: [2.1, 3, -5] },
  betweenDots: { g: [["\ue1d5", 1, 0], ["\ue1e7", 2.6, 1], ["\ue1e7", 3.5, 1]],
    h: [2.9, 3.5, -5] },

  // Clefs.
  clefBefore: { g: [["\ue050", 2.2, -2]], h: [0.4, 2.2, -6] },
  clefAfter: { g: [["\ue050", 0.6, -2], ["\ue1d5", 4.4, 0]], h: [2.9, 4.4, -6] },

  // Key signatures.
  betweenKeyAccidentals: { g: [["\ue050", 0.6, -2], ["\ue260", 3.1, 4], ["\ue260", 4.2, 1]],
    h: [3.5, 4.2, -6] },
  afterKeyCancel: { g: [["\ue261", 0.6, 4], ["\ue261", 1.5, 1], ["\ue262", 3.6, 4],
    ["\ue262", 4.6, 1]], h: [2.2, 3.6, -6] },
  afterKeySignature: { g: [["\ue260", 0.6, 4], ["\ue260", 1.7, 1], ["\ue1d5", 4.4, 0]],
    h: [2.4, 4.4, -6] },

  // Time signatures.
  afterTimeSignature: { g: [["\ue084", 0.8, 2], ["\ue084", 0.8, -2], ["\ue1d5", 4.2, 0]],
    h: [2.2, 4.2, -6] },

  /* Barlines. A thickness is shown by drawing the thing itself in the
   * colour the field changes, beside one drawn normally — which is how
   * gscore 0.0.9 showed them, and it reads at a glance where a pair of
   * calipers half a staff space tall does not. */
  thinBarlineThickness: { l: [[2, 2, 2, -2, 0.16], [3.4, 2, 3.4, -2, 0.16, 1]] },
  thickBarlineThickness: { l: [[2, 2, 2, -2, 0.16], [3.6, 2, 3.6, -2, 0.5, 1]] },
  barlineSeparation: { l: [[1.8, 2, 1.8, -2, 0.16], [3, 2, 3, -2, 0.16]],
    h: [1.8, 3, -5] },
  afterBarline: { l: [[1, 2, 1, -2, 0.16]], g: [["\ue1d5", 3.2, 0]], h: [1, 3.2, -5] },
  betweenMeasures: { l: [[1, 2, 1, -2, 0.16], [5, 2, 5, -2, 0.16]],
    g: [["\ue1d5", 1.5, 0]], h: [2.7, 5, -5] },

  // Beams, drawn rather than set: the font carries beams only as part of
  // whole notes and what is shown here is the beam alone.
  beamThickness: { l: [[2, 2, 2, -1, 0.12], [5, 2, 5, -1, 0.12],
    [1.94, 2, 5.06, 2, 0.5, 1]] },
  beamSpacing: { l: [[2, 2.6, 2, -1, 0.12], [5, 2.6, 5, -1, 0.12],
    [1.94, 2.6, 5.06, 2.6, 0.5], [1.94, 1.6, 5.06, 1.6, 0.5]],
    v: [6, 2.35, 1.85] },
  // How far it falls from one end to the other: two notes a way apart,
  // the beam over them, and the fall marked at its far end.
  beamSlant: { g: [["\ue0a4", 0.9, -3], ["\ue0a4", 5.9, 0]],
    l: [[2.02, -3, 2.02, 3.6, 0.12], [7.02, 0, 7.02, 5.6, 0.12],
      [1.96, 3.6, 7.08, 5.6, 0.5]],
    v: [8.2, 3.6, 5.6] },

  // Stems and ledger lines.
  stemThickness: { g: [["\ue1d5", 1.6, -2]], l: [[2.76, -2, 2.76, 5, 0.12, 1]] },
  legerLineThickness: { g: [["\ue0a4", 2, 6]], l: [[1.6, 6, 3.6, 6, 0.16, 1]] },
  legerLineExtension: { g: [["\ue0a4", 2, 6]], l: [[1.6, 6, 3.6, 6, 0.16]],
    h: [3.18, 3.6, 7.4] },

  // Slurs and ties, whose weight is measured at the middle of the curve.
  slurMidpointThickness: { g: [["\ue0a4", 0.9, -2], ["\ue0a4", 7.5, -2]],
    b: [[1.5, 0, 8.1, 0, 1.5, 0.4, 0.6, 0.1]], v: [4.8, 2.2, 3.8] },
  tieMidpointThickness: { g: [["\ue0a4", 1.2, 1], ["\ue0a4", 6.8, 1]],
    b: [[2.6, 2.2, 6.6, 2.2, 0.7, 0.2, 0.55, 0.1]], v: [4.6, 2.9, 4.3] },
  // The rest of how the two are shaped, each with a picture of its own:
  // the curve is drawn as it is engraved — a blade — and exaggerated where
  // the number is about its weight, since a tenth of a space is nothing
  // anybody can see at this size.
  slurEndpointThickness: { g: [["\ue0a4", 0.9, -2], ["\ue0a4", 7.5, -2]],
    b: [[1.5, 0, 8.1, 0, 1.5, 0.4, 0.5, 0.3]],
    v: [1.5, -0.7, 0.7], v2: [8.1, -0.7, 0.7] },
  // How high: the red mark runs from the line between its ends to its top.
  slurRise: { g: [["\ue0a4", 0.3, -2], ["\ue0a4", 8.1, -2]],
    b: [[0.9, 0, 8.7, 0, 1.7, 0.55, 0.3, 0.1]],
    l: [[0.9, 0, 8.7, 0, 0.06]], v: [4.8, 0, 3.4] },
  // How quickly: a short slur beside a long one, each with its own height.
  slurRatio: { g: [["\ue0a4", 0.2, -2], ["\ue0a4", 2.1, -2], ["\ue0a4", 3.9, -2], ["\ue0a4", 8.1, -2]],
    b: [[0.8, 0, 2.7, 0, 0.45, 0, 0.3, 0.1], [4.5, 0, 8.7, 0, 1.3, 0.3, 0.3, 0.1]],
    v: [1.75, 0, 0.9], v2: [6.6, 0, 2.6] },
  // How level: the plain arc dotted behind, and the curve as set in red.
  slurShoulder: { g: [["\ue0a4", 0.3, -2], ["\ue0a4", 8.1, -2]],
    b: [[0.9, 0, 8.7, 0, 1.6, 0, 0.12, 0.12, false, true],
        [0.9, 0, 8.7, 0, 1.6, 0.8, 0.3, 0.1, true]] },
  tieEndpointThickness: { g: [["\ue0a4", 1.2, 1], ["\ue0a4", 6.8, 1]],
    b: [[2.6, 2.2, 6.6, 2.2, 0.7, 0.2, 0.5, 0.3]],
    v: [2.6, 1.5, 2.9], v2: [6.6, 1.5, 2.9] },
  tieRise: { g: [["\ue0a4", 1.2, 1], ["\ue0a4", 6.8, 1]],
    b: [[2.6, 2.2, 6.6, 2.2, 0.9, 0.2, 0.3, 0.1]],
    l: [[2.6, 2.2, 6.6, 2.2, 0.06]], v: [4.6, 2.2, 4] },
  tieRatio: { g: [["\ue0a4", 0.2, 1], ["\ue0a4", 2.4, 1], ["\ue0a4", 4.1, 1], ["\ue0a4", 8.1, 1]],
    b: [[1.5, 2.2, 2.3, 2.2, 0.25, 0, 0.3, 0.1], [5.4, 2.2, 8, 2.2, 0.75, 0.15, 0.3, 0.1]],
    v: [1.9, 2.2, 2.7], v2: [6.7, 2.2, 3.7] },
  // How far off the note: from the middle of the notehead up to the tie's end.
  tieLift: { g: [["\ue0a4", 1.2, 1], ["\ue0a4", 6.8, 1]],
    b: [[2.6, 3.4, 6.6, 3.4, 0.6, 0.2, 0.3, 0.1]],
    l: [[1.2, 1, 3.4, 1, 0.06]], v: [3, 1, 3.4] },
  // How long at least: the room between the two noteheads.
  tieRoom: { g: [["\ue0a4", 1.2, 1], ["\ue0a4", 6.8, 1]],
    b: [[2.6, 2.2, 6.6, 2.2, 0.6, 0.2, 0.3, 0.1]],
    h: [2.4, 6.8, -1.6] },

  // The lines that are not notes.
  staffLineThickness: { redLine: 0 },
  hairpinThickness: { l: [[1, -6, 5.4, -7, 0.16, 1], [1, -6, 5.4, -5, 0.16, 1]] },
  octaveLineThickness: { g: [["\ue511", 0.6, 6.4]],
    l: [[2.7, 5.6, 6.2, 5.6, 0.16, 1]] },
  tupletBracketThickness: { l: [[1.4, 5, 1.4, 4, 0.16, 1],
    [1.4, 5, 5.4, 5, 0.16, 1], [5.4, 5, 5.4, 4, 0.16, 1]],
    g: [["\ue083", 2.9, 6.6]] },

  // The page. Two staves, and the room between or around them. Drawn
  // closer together than they really stand, because the picture has to
  // fit beside a number: what it says is which gap, not how big.
  staffGap: { staff2: -12, h: 17, z: 4, v: [3, -4, -8] },
  systemGap: { staff2: -14, h: 19, z: 4, v: [3, -4, -10], divider: true },
  margin: { page: true, h: [0.4, 2.2, 0] },
  marginY: { page: true, v: [4.6, 5.6, 4.2] },
};

// knobPicture draws one of those descriptions.
//
// In staff spaces throughout, scaled once at the end, so the numbers above
// read as music — "the flat stands a space and a half to the left of the
// note" — rather than as pixels.
function knobPicture(spec) {
  if (!spec) return "";
  // Pixels to a staff space. The two-staff pictures ask for less: a
  // picture of two staves and the gap between them is three times the
  // height of a picture of one, and a row of this list cannot be.
  const z = spec.z || 7;
  const w = 9.6;
  const h = spec.h && !Array.isArray(spec.h) ? spec.h : 8;
  // The staff sits in the middle, which leaves about four spaces above it
  // and four below for what is written there — a stem, a ledger line, an
  // octave line, a hairpin.
  const sy = (step) => h / 2 - step / 2;
  // The colour goes on as a class, not as an attribute.
  //
  // stroke="var(--mark)" does not work: a presentation attribute is not a
  // CSS declaration, and a custom property in one is not resolved — the
  // attribute is thrown away and the shape falls back to whatever it
  // inherits. In dark mode that left the beams and the measure marks
  // drawn in the light theme's ink on a dark ground. currentColor is a
  // real attribute keyword and does work, which is why the staff lines
  // were right and nothing else was.
  const mark = (red) => (red ? ' class="mark"' : '');
  const out = [];

  const staffAt = (at, redLine) => {
    for (let i = -4; i <= 4; i += 2) {
      const on = redLine !== undefined && i === redLine;
      out.push(`<line${mark(on)} x1="0.3" y1="${sy(at + i)}" x2="${w - 0.3}" ` +
        `y2="${sy(at + i)}" stroke="currentColor" ` +
        `stroke-width="${on ? 0.22 : 0.1}" opacity="${on ? 1 : 0.55}"/>`);
    }
  };
  if (spec.page) {
    out.push(`<rect x="0.4" y="0.6" width="${w - 0.8}" height="${h - 1.2}" ` +
      `fill="none" stroke="currentColor" stroke-width="0.12" opacity=".55"/>`);
    for (let i = 0; i < 3; i++) {
      out.push(`<line x1="2.2" y1="${2 + i * 0.9}" x2="${w - 2.2}" y2="${2 + i * 0.9}" ` +
        `stroke="currentColor" stroke-width="0.1" opacity=".45"/>`);
    }
  } else {
    staffAt(0, spec.redLine);
    if (spec.staff2 !== undefined) staffAt(spec.staff2);
    // The line between two systems, so that the gap above it reads as the
    // gap between systems and not as another pair of staves.
    if (spec.divider) {
      // Midway between the first staff's bottom line and the second's
      // top line, which in steps is simply half of where the second
      // staff's middle is.
      const at = sy(spec.staff2 / 2);
      out.push(`<line x1="0.3" y1="${at}" x2="1.5" y2="${at}" ` +
        `stroke="currentColor" stroke-width="0.12" opacity=".55"/>`);
    }
  }

  for (const [x0, s0, x1, s1, t, red] of spec.l || []) {
    out.push(`<line${mark(red)} x1="${x0}" y1="${sy(s0)}" x2="${x1}" ` +
      `y2="${sy(s1)}" stroke="currentColor" stroke-width="${t}" ` +
      `stroke-linecap="butt"/>`);
  }
  for (const [x0, s0, x1, s1, cx, cs, red] of spec.c || []) {
    out.push(`<path${mark(red)} d="M${x0} ${sy(s0)} Q${cx} ${sy(cs)} ` +
      `${x1} ${sy(s1)}" fill="none" stroke="currentColor" stroke-width="0.16"/>`);
  }
  // A slur or a tie, by the same arithmetic the engraver draws one with:
  // a cubic between its two ends, its inner points pushed out towards them
  // by flat, and the ink the shape between that curve moved up and moved
  // down — see engrave.Curve.Blade.
  for (const [x0, s0, x1, s1, rise, flat, mid, tip, red, dotted] of spec.b || []) {
    const y0 = sy(s0), y1 = sy(s1);
    const inset = (1 - (flat || 0)) / 3;
    const lift = -rise * 4 / 3;
    const ax = x0 + inset * (x1 - x0), ay = y0 + inset * (y1 - y0) + lift;
    const bx = x1 - inset * (x1 - x0), by = y1 - inset * (y1 - y0) + lift;
    if (dotted || mid <= tip) {
      out.push(`<path${mark(red)} d="M${x0} ${y0} C${ax} ${ay} ${bx} ${by} ${x1} ${y1}" ` +
        `fill="none" stroke="currentColor" stroke-width="${mid}"` +
        (dotted ? ' stroke-dasharray="0.3 0.3" opacity=".6"' : "") + "/>");
      continue;
    }
    const off = (mid - tip) / 1.5;
    out.push(`<path${mark(red)} d="M${x0} ${y0} C${ax} ${ay - off} ${bx} ${by - off} ${x1} ${y1} ` +
      `C${bx} ${by + off} ${ax} ${ay + off} ${x0} ${y0} Z" fill="currentColor" ` +
      `stroke="currentColor" stroke-width="${tip}" stroke-linejoin="round"/>`);
  }
  for (const [ch, x, step, red] of spec.g || []) {
    out.push(`<text${mark(red)} x="${x}" y="${sy(step)}" font-family="Bravura" ` +
      `font-size="4" fill="currentColor">${ch}</text>`);
  }

  // The red mark for a distance. End ticks and not an arrowhead: at this
  // size an arrow is a blob, and two ticks say "from here to here" just as
  // plainly.
  const red = 'class="mark" stroke="currentColor" stroke-width="0.14" ' +
    'stroke-linecap="butt"';
  const across = (x0, x1, step) => {
    const y = sy(step);
    out.push(`<line x1="${x0}" y1="${y}" x2="${x1}" y2="${y}" ${red}/>`);
    out.push(`<line x1="${x0}" y1="${y - 0.35}" x2="${x0}" y2="${y + 0.35}" ${red}/>`);
    out.push(`<line x1="${x1}" y1="${y - 0.35}" x2="${x1}" y2="${y + 0.35}" ${red}/>`);
  };
  if (Array.isArray(spec.h)) across(...spec.h);
  if (spec.h2) across(...spec.h2);
  for (const down of [spec.v, spec.v2]) {
    if (!down) continue;
    const [x, s0, s1] = down, y0 = sy(s0), y1 = sy(s1);
    out.push(`<line x1="${x}" y1="${y0}" x2="${x}" y2="${y1}" ${red}/>`);
    out.push(`<line x1="${x - 0.35}" y1="${y0}" x2="${x + 0.35}" y2="${y0}" ${red}/>`);
    out.push(`<line x1="${x - 0.35}" y1="${y1}" x2="${x + 0.35}" y2="${y1}" ${red}/>`);
  }

  return `<svg class="knob-pic" viewBox="0 0 ${w} ${h}" width="${w * z}" ` +
    `height="${h * z}" aria-hidden="true">${out.join("")}</svg>`;
}

/* ---------- the flute's fingerings ---------- */

// fluteDialog is the whole table of them, to be looked through.
//
// Two questions, which are different questions. "How else can I play this
// note" is asked of one note and answered by its alternates, nearest the
// standard chart first. "How do I trill these two" is asked of a pair and
// answered by the fingerings that differ by the one key that shakes —
// which is what a trill is, and why the trill chart in a method book is
// not derivable from the fingering chart beside it.
//
// Nothing about the instrument is written here. The keys, their names,
// which hand they belong to and what notes there are all come from the
// endpoint, so the picture and the table cannot drift apart.
async function fluteDialog() {
  const dlg = $("#flute");
  const list = $("#flute-list");
  const count = $("#flute-count");

  let kit = null;              // the instrument: keys, left, notes
  let note = "D5";             // the note being looked at
  let to = null;               // the other note, for a trill
  let trills = false;
  let shown = 0;               // how many of the answer are on the page
  const page = 24;

  const ask = async (extra) => {
    const p = new URLSearchParams(extra || {});
    const res = await fetch("/api/flute?" + p.toString());
    if (!res.ok) {
      tellRefusal("Could not read the fingerings: " + (await res.text()).trim());
      return null;
    }
    return res.json();
  };

  // The note buttons, which are the whole range of the instrument.
  const drawNotes = () => {
    const box = $("#flute-notes");
    box.innerHTML = "";
    for (const n of kit.notes) {
      const b = document.createElement("button");
      b.type = "button";
      b.textContent = n.replace("#", "♯");
      b.className = n === note ? "on" : "";
      b.onclick = () => {
        note = n;
        if (trills) to = nextNote(n);
        drawNotes();
        fillTo();
        void show(true);
      };
      box.appendChild(b);
    }
  };

  // The note a trill goes to, which is nearly always the one above.
  const nextNote = (n) => {
    const i = kit.notes.indexOf(n);
    return kit.notes[Math.min(i + 1, kit.notes.length - 1)];
  };

  const fillTo = () => {
    const pick = $("#flute-to");
    pick.innerHTML = "";
    for (const n of kit.notes) {
      if (n === note) continue;
      const o = new Option(n.replace("#", "♯"), n);
      pick.add(o);
    }
    pick.value = to || nextNote(note);
    to = pick.value;
  };

  // The keys a fingering can be asked to hold, by the names the table
  // uses: the list is the instrument's, not a second copy of it.
  const fillUsing = () => {
    const pick = $("#flute-using");
    pick.innerHTML = "";
    pick.add(new Option(t("any key"), ""));
    const seen = new Set();
    kit.keys.forEach((k, i) => {
      const name = (i < kit.left ? "left " : "right ") + k;
      if (seen.has(k)) return;
      seen.add(k);
      pick.add(new Option(name, k));
    });
  };

  const card = (html, caption) => {
    const box = document.createElement("figure");
    box.className = "fl-card";
    box.innerHTML = html + "<figcaption>" + caption + "</figcaption>";
    return box;
  };

  const show = async (fresh) => {
    if (fresh) {
      list.innerHTML = "";
      shown = 0;
    }
    const d = trills
      ? await ask({ from: note, to, limit: String(page), offset: String(shown) })
      : await ask({
          note,
          away: $("#flute-away").value,
          within: $("#flute-within").value,
          using: $("#flute-using").value,
          limit: String(page), offset: String(shown),
        });
    if (!d) return;

    if (fresh && !trills) {
      // The standard chart first and on its own: it is the answer to the
      // question nine times in ten, and burying it in five thousand
      // alternates would be hiding it.
      const std = d.standard;
      const box = card(
        fluteChart(std.keys, kit.keys, kit.left),
        `<b>${note.replace("#", "♯")}</b> — the standard fingering, ` +
        fluteTuning(std.cents));
      box.classList.add("fl-standard");
      list.appendChild(box);
    }

    const rows = trills ? d.trills : d.shown;
    for (const row of rows || []) {
      if (trills) {
        const side = row.hold.spell.split("|")[0].includes(row.key) ? "L" : "R";
        box(list, card(
          fluteChart(row.hold.keys, kit.keys, kit.left,
                     { shake: { id: row.key, side } }),
          `shake <b>${row.key}</b> ${row.down ? "down" : "off"} — ` +
          `${note.replace("#", "♯")} ${fluteTuning(row.hold.cents)}, ` +
          `${to.replace("#", "♯")} ${fluteTuning(row.upper)}` +
          (row.hold.away ? `, ${row.hold.away} from the chart` : ", on the chart") +
          (fluteNeeds(row.hold.keys, kit.keys).length ? " — needs <b>split E</b>" : "")));
      } else {
        const needs = fluteNeeds(row.keys, kit.keys);
        box(list, card(
          fluteChart(row.keys, kit.keys, kit.left),
          `${fluteTuning(row.cents)} — ` +
          (row.away === 1 ? "1 key" : row.away + " keys") + " from the chart" +
          (needs.length ? ` — needs <b>${needs.join(", ")}</b>` : "")));
      }
    }
    shown += (rows || []).length;
    count.textContent = trills
      ? `${d.total} ways of trilling ${note.replace("#", "♯")} to ` +
        `${to.replace("#", "♯")} — showing ${shown}`
      : `${d.total} other fingerings for ${note.replace("#", "♯")}` +
        (d.total ? ` — showing ${shown}` : "");
    $("#flute-more").hidden = shown >= d.total;
  };

  const box = (into, el) => into.appendChild(el);

  if (!kit) {
    kit = await ask({});
    if (!kit) return;
  }
  if (!kit.notes.includes(note)) note = kit.notes[0];
  to = nextNote(note);
  drawNotes();
  fillTo();
  fillUsing();

  const mode = (onTrills) => {
    trills = onTrills;
    $("#flute-mode-note").classList.toggle("on", !onTrills);
    $("#flute-mode-trill").classList.toggle("on", onTrills);
    $("#flute-trill-to").hidden = !onTrills;
    $("#flute-filters").hidden = onTrills;
    void show(true);
  };
  $("#flute-mode-note").onclick = () => mode(false);
  $("#flute-mode-trill").onclick = () => mode(true);
  $("#flute-to").onchange = () => { to = $("#flute-to").value; void show(true); };
  for (const id of ["#flute-away", "#flute-within", "#flute-using"]) {
    $(id).onchange = () => void show(true);
  }
  $("#flute-more").onclick = () => void show(false);
  $("#flute-done").onclick = () => dlg.close();

  await show(true);
  dlg.showModal();
}

/* ---------- how this score is engraved ---------- */

// engravingDialog shows the measurements the engraver works from, and lets
// this score set its own.
//
// Nothing about them is written here. The endpoint hands over the
// engraver's own list — name, label, the heading it belongs under, what it
// is allowed to be — and the window is built from that, so a measurement
// added to the engraver appears here without this function being touched.
// A dialog with fifty fields written out by hand is a dialog that is wrong
// a week after it is written.
//
// Each change is applied as it is made rather than on a button, because
// what these do cannot be judged from the number. Nobody knows what a beam
// of 0.55 looks like; they know whether the page in front of them looks
// right. The score is redrawn behind the open window after every change,
// which is the whole point of doing it this way.
// knobTitle is what hovering a measurement says: what it is now, what the
// house style is, and the range most scores are in.
//
// The range is advice and says so. It used to be the range the field would
// take, which made it a rule — and a rule about somebody's house style is
// not the program's to have.
function knobTitle(k) {
  const unit = k.unit ? " " + k.unit : "";
  const usual = `Most scores are between ${k.min} and ${k.max}${unit}, ` +
    "but you can set what you like.";
  return k.set
    ? `${t(k.label)}: ${k.value}${unit} — the house style is ${k.default}. ` +
      `Empty the field to go back to it. ${usual}`
    : `${t(k.label)}: the house style, ${k.default}${unit}. ${usual}`;
}

async function engravingDialog() {
  const dlg = $("#engraving");
  const cats = $("#engraving-cats");
  const rows = $("#engraving-rows");
  // Which heading is open. Kept across a redraw so that changing a number
  // does not throw you back to the first page of the window.
  let open = null;

  // The fields on the screen, by the measurement each one sets.
  //
  // Kept so that a change can be shown without building the window again.
  // Building it again was the bug this exists to prevent: a number field
  // that is replaced while somebody is clicking its arrows is an arrow that
  // answers once and then does nothing, because the thing under their
  // finger has gone. It looked like a measurement that would not go past
  // 0.91.
  const fields = new Map();

  // What this score was engraved by when the window opened, and what it is
  // engraved by now.
  //
  // Every change in here is applied as it is made, which it has to be:
  // nobody can judge a beam of 0.55 from the number, only from the page.
  // But a window that changes the score as you go still needs a way of
  // saying none of it was meant, and that is what these two are for —
  // Cancel is the difference between them, sent back the other way.
  //
  // opened maps each measurement's name to the value this score had set,
  // or null for "nothing of its own". null and a number are told apart on
  // purpose: a measurement that was inherited has to go back to being
  // inherited, not be frozen at the number it happened to inherit.
  let opened = null;
  let latest = [];
  // The change still being sent, and whether we have given up on this
  // visit.
  //
  // Both are for one gesture: typing a number and clicking Cancel without
  // stopping in between. The field commits what was typed as it loses the
  // focus, so a change is in the air at the moment Cancel is clicked — and
  // if Cancel does not wait for it, it works out what to put back from
  // before the number landed, and the number nobody wanted is what
  // survives. Afterwards the other way round: a change that arrives once
  // the window has been given up on is dropped, rather than writing itself
  // over what was just put back.
  let sending = Promise.resolve();
  let giveUp = false;
  // Whose measurements are on the screen, for the questions that have to
  // name them. The window writes to whatever is being looked at.
  let whose = "this score";

  const snapshot = (knobs) => {
    const m = new Map();
    for (const k of knobs) m.set(k.name, k.set ? k.value : null);
    return m;
  };

  const draw = (knobs) => {
    fields.clear();
    const groups = [];
    for (const k of knobs) {
      // The page's own — bars to a line, the space between staves and
      // the margins — are set in Page setup, with the paper they are
      // about. Two windows setting one number is one window too many.
      if (k.group === "The page") continue;
      let g = groups.find((x) => x.name === k.group);
      if (!g) groups.push(g = { name: k.group, rows: [] });
      g.rows.push(k);
    }
    if (!groups.some((g) => g.name === open)) open = groups[0]?.name ?? null;

    cats.innerHTML = "";
    for (const g of groups) {
      const b = document.createElement("button");
      b.type = "button";
      b.textContent = t(g.name);
      // The heading's own name, kept where a later change can find it: the
      // dot that says "something is set under here" is drawn by the
      // stylesheet, so reading it back off the text would not work.
      b.dataset.group = g.name;
      b.className = g.name === open ? "on" : "";
      // A heading with something set under it says so, so that a score's
      // own choices can be found without opening every page in turn.
      if (g.rows.some((k) => k.set)) b.classList.add("has-set");
      b.onclick = () => { open = g.name; draw(knobs); };
      cats.appendChild(b);
    }

    rows.innerHTML = "";
    for (const k of (groups.find((g) => g.name === open)?.rows) || []) {
      const row = document.createElement("div");
      row.className = "knob";

      const name = document.createElement("label");
      name.htmlFor = "engraving-" + k.name;
      name.textContent = t(k.label);
      row.appendChild(name);

      const field = document.createElement("input");
      field.type = "number";
      field.id = "engraving-" + k.name;
      // What the number may be, which is what can be drawn — not what is
      // usual. A field that will not take the number somebody wants is a
      // window telling them their taste is wrong, which is not its place:
      // the usual range is in the tooltip, as advice, and the arrows step
      // through it.
      field.min = String(k.floor ?? k.min);
      field.max = String(k.ceiling ?? k.max);
      // A hundredth of a staff space: the difference between a beam of
      // 0.5 and one of 0.55 is one somebody can see.
      field.step = "0.01";
      field.value = String(k.value);
      // What it would be if this score said nothing, so a field that has
      // been changed says so. Without it there is no telling whether 2.8
      // was chosen or merely inherited, and a field like that is one
      // nobody dares touch.
      field.placeholder = String(k.default);
      if (k.set) field.classList.add("is-set");
      field.title = knobTitle(k);
      field.addEventListener("change", () => {
        sending = set(k.name, field.value);
      });
      row.appendChild(field);
      fields.set(k.name, field);

      const pic = document.createElement("i");
      pic.className = "knob-picture";
      pic.innerHTML = knobPicture(KNOB_PICTURES[k.name]);
      row.appendChild(pic);

      rows.appendChild(row);
    }
  };

  const said = (d) => {
    const knobs = d.knobs || [];
    const n = knobs.filter((k) => k.set).length;
    whose = d.of ? `the ${d.of} part` : "this score";
    // Whose measurements these are. The window writes to whatever is on
    // the screen, so a part being looked at is a part being engraved, and
    // saying "this score" over a part's numbers would be a lie.
    const line = $("#engraving-whose");
    if (line && d.of) {
      line.textContent = t("What this part is engraved by, in staff spaces. Its own, over the score's: empty a field to go back to what the score says.");
    }
    status(n
      ? `Engraving — ${n} ${n === 1 ? "measurement" : "measurements"} set for ${whose}`
      : `Engraving — ${whose} is on the house style`);
  };

  // The profile this score follows, as it was when the window opened, for
  // Cancel to put back; undefined until the window has been filled in.
  let openedProfile;

  // profiles fills in the line about them: which there are, which this
  // score asks for and which it is in fact on.
  const profiles = (d) => {
    const pick = $("#engraving-profile-pick");
    if (!pick) return;
    if (openedProfile === undefined) openedProfile = d.profile || "";
    const def = d.default || "";
    pick.textContent = "";
    const add = (value, label) => {
      const o = document.createElement("option");
      o.value = value;
      o.textContent = label;
      pick.append(o);
    };
    // Whatever the default is, by name, so that "the default" is not a
    // word for something the reader has to go and look up.
    add("", t("The default — {name}").replace("{name}", def || t("Gscore's own style")));
    add("@house", t("Gscore's own style"));
    for (const name of d.profiles || []) add(name, name);
    // A profile the score names and this machine does not keep is still
    // what the score says, and is shown as that.
    const asks = d.profile || "";
    if (asks && asks !== "@house" && !(d.profiles || []).includes(asks)) {
      add(asks, t("{name} — not kept on this computer").replace("{name}", asks));
    }
    pick.value = asks;
    const named = asks && asks !== "@house" && !d.missing;
    $("#engraving-profile-default").disabled = !named || asks === def;
    $("#engraving-profile-delete").disabled = !named;
    const own = (d.knobs || []).filter((k) => k.set).length;
    const note = $("#engraving-profile-note");
    note.textContent = d.missing
      ? t("This score asks for a profile that is not kept on this computer, and is engraved by the default until it is.")
      : own
        ? t("The fields marked as set are this score's own, over its profile, and are saved in its file. Save as a profile to keep them for other scores.")
        : t("Nothing here is this score's own: it is engraved by its profile.");
  };

  const show = (d) => {
    latest = d.knobs || [];
    // Only the first time the window is filled in, so that resetting
    // everything inside it is itself something Cancel can take back.
    if (!opened) opened = snapshot(latest);
    draw(latest);
    profiles(d);
    said(d);
  };

  // patch shows what changed without building the window again: which
  // headings have something set under them, which fields say so, and what
  // each one now holds.
  const patch = (d) => {
    latest = d.knobs || [];
    for (const k of d.knobs || []) {
      const field = fields.get(k.name);
      if (!field) continue;
      field.classList.toggle("is-set", !!k.set);
      field.title = knobTitle(k);
      // Only when it really differs, so that a field somebody is still
      // typing in is not rewritten underneath them — and when it does
      // differ it is written, because a number the engraver would not take
      // has to be seen rather than left sitting there looking as though it
      // took.
      if (Number(field.value) !== k.value) field.value = String(k.value);
    }
    const under = {};
    for (const k of d.knobs || []) {
      under[k.group] = under[k.group] || k.set;
    }
    for (const b of cats.querySelectorAll("button")) {
      b.classList.toggle("has-set", !!under[b.dataset.group]);
    }
    profiles(d);
    said(d);
  };

  const set = async (name, value) => {
    if (giveUp) return;
    const p = new URLSearchParams();
    p.set(name, value);
    const res = await fetch("/api/engraving?" + p.toString(), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not set it: " + (await res.text()).trim());
      // Back to what it really is, rather than leaving a refused number
      // sitting in the field looking as though it took.
      await load();
      return;
    }
    patch(await res.json());
    await refreshScore();
  };

  const load = async (how) => {
    const res = await fetch("/api/engraving" + (how || ""), how ? { method: "POST" } : {});
    if (!res.ok) {
      tellRefusal("Could not read the engraving settings");
      return;
    }
    show(await res.json());
  };

  // restore puts back what was there when the window opened.
  //
  // Everything that differs in one request, because the endpoint reads the
  // lot before writing any of it: a measurement at a time would redraw the
  // page once per measurement and could stop half way, leaving a score
  // that is neither what it was nor what was asked for. An empty value
  // means "have no answer of your own for this one", which is how a
  // measurement set inside this window is unset again.
  const restore = async () => {
    if (!opened) return;
    // Whatever was typed on the way out, first, so that what is put back is
    // worked out from everything that happened and not from most of it.
    await sending.catch(() => {});
    giveUp = true;
    const p = new URLSearchParams();
    for (const k of latest) {
      const was = opened.has(k.name) ? opened.get(k.name) : null;
      const is = k.set ? k.value : null;
      if (was === is) continue;
      p.set(k.name, was === null ? "" : String(was));
    }
    const changed = [...p.keys()].length;
    // And the profile it followed. Profiles kept or deleted in here are
    // the person's and stay as they are; which one this score follows is
    // the score's, and goes back.
    const now = $("#engraving-profile-pick")?.value ?? openedProfile;
    const moved = openedProfile !== undefined && now !== openedProfile;
    if (moved) p.set("profile", openedProfile);
    if (!changed && !moved) return;
    const res = await fetch("/api/engraving?" + p.toString(),
      { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not put the engraving back: " + (await res.text()).trim());
      return;
    }
    latest = (await res.json()).knobs || [];
    await refreshScore();
    status(`Engraving — left as it was, ${changed} ` +
      (changed === 1 ? "measurement" : "measurements") + " put back");
  };

  $("#engraving-reset").onclick = async () => {
    const n = latest.filter((k) => k.set).length;
    // Nothing set is nothing to lose, and a question whose answer changes
    // nothing is a question not worth asking.
    if (n) {
      const sure = await confirmThat({
        title: "This will remove all the specific settings you used — " +
               "are you sure?",
        note: (n === 1
          ? `The one measurement set for ${whose} goes back to the house style.`
          : `The ${n} measurements set for ${whose} go back to the house style.`) +
          " Cancel still puts everything back the way it was when this " +
          "window opened.",
        ok: "Reset all",
      });
      if (!sure) return;
    }
    await load("?reset");
    await refreshScore();
  };

  // The profile. Choosing one changes what this score follows; the three
  // buttons keep, promote and forget profiles, which are the person's and
  // are kept with their settings.
  const profile = async (address, failed) => {
    await sending.catch(() => {});
    const res = await fetch(address, { method: "POST" });
    if (!res.ok) {
      tellRefusal(failed + ": " + (await res.text()).trim());
      await load();
      return false;
    }
    show(await res.json());
    await refreshScore();
    return true;
  };
  $("#engraving-profile-pick").onchange = (ev) =>
    void profile("/api/engraving?profile=" + encodeURIComponent(ev.target.value),
      "Could not change the profile");
  $("#engraving-profile-save").onclick = async () => {
    const pick = $("#engraving-profile-pick");
    const on = pick.value && pick.value !== "@house" ? pick.value : "";
    const name = await ask({
      title: "Save as a profile", label: "Called", value: on,
      note: "What this score is engraved by now is kept under this name, " +
        "for any score to follow. An existing name is replaced.",
    });
    if (name === null || !name.trim()) return;
    if (await profile("/api/engravingprofile?save=" + encodeURIComponent(name.trim()),
      "Could not save the profile")) {
      // Kept, and so no longer something Cancel should take back: what was
      // this score's own is the profile's now.
      opened = snapshot(latest);
      openedProfile = name.trim();
      status("Engraving — saved as the profile " + name.trim());
    }
  };
  $("#engraving-profile-default").onclick = async () => {
    const name = $("#engraving-profile-pick").value;
    if (await profile("/api/engravingprofile?default=" + encodeURIComponent(name),
      "Could not make it the default")) {
      status("Engraving — " + name + " is the default now, for every score that names no other");
    }
  };
  $("#engraving-profile-delete").onclick = async () => {
    const name = $("#engraving-profile-pick").value;
    const sure = await confirmThat({
      title: "Delete the profile " + name + "?",
      note: "Scores that follow it are engraved by the default from then on. " +
        "Cancel in the Engraving window does not bring a deleted profile back.",
      ok: "Delete it",
    });
    if (!sure) return;
    if (await profile("/api/engravingprofile?delete=" + encodeURIComponent(name),
      "Could not delete the profile")) {
      status("Engraving — the profile " + name + " is deleted");
    }
  };

  // Esc is Cancel rather than Done. A window with a Cancel button in it
  // that keeps the changes when it is dismissed is a window that lies, and
  // dismissing one is how most people say they did not mean it.
  let keeping = false;
  const closed = async () => {
    dlg.removeEventListener("close", closed);
    if (!keeping) await restore();
  };
  dlg.addEventListener("close", closed);
  $("#engraving-cancel").onclick = () => dlg.close();
  $("#engraving-done").onclick = () => { keeping = true; dlg.close(); };

  await load();
  dlg.showModal();
}
