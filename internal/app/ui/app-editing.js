/*
 * app-editing.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Editing: writing notes and marks, selections, and the paper.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- editing ---------- */

// Every edit changes the model on the server and the score is drawn again.
// Nothing is patched in place, because the drawing holds no music and the
// music holds no geometry; that separation is what makes this simple.

// playbackData is the performance, worked out once and kept until the music
// changes.
//
// Working one out is every note of every repeat with its own time, its own
// loudness and its own instrument: a hundred and thirty-two thousand of
// them on a symphony, and eighteen megabytes of JSON. In the page the core
// writing that is WebAssembly, so it is a second rather than a moment —
// and it was paid again every time Play was pressed, for a performance that
// had not changed since the last one.
//
// Let go whenever the hit regions are, which is whenever the music has been
// touched.
async function playbackData() {
  if (state.playback) return state.playback;
  try {
    const d = await (await fetch("/api/playback")).json();
    // In the order it is played, once. Everything downstream either wants
    // that order or does not care, and sorting a hundred and thirty-two
    // thousand notes is not work to do twice.
    (d.events || []).sort((a, b) => a.start - b.start);
    state.playback = d;
    return d;
  } catch (_) {
    return null;
  }
}

async function loadHits() {
  // The music may have changed, so the performance worked out from it is no
  // longer the performance.
  state.playback = null;
  // The same picture the score is drawn from — viewParams and not the mode
  // alone. A staff space or a width that belongs to a different picture
  // puts the notes somewhere they are not: the editor sends a click to the
  // wrong bar, and an embedded score, whose systems are wrapped to the
  // frame, measures a system the reader is not looking at.
  const res = await fetch("/api/hits?" + viewParams().toString());
  const d = await res.json();
  state.hits = d.hits || [];
  state.reviews = d.reviews || [];
  state.dynamics = d.dynamics || [];
  state.textMarks = d.textMarks || [];
  state.markers = d.markers || [];
  state.signs = d.signs || [];
  state.endings = d.endings || [];
  state.articulations = d.articulations || [];
  state.chordMarks = d.chords || [];
  state.tempos = d.tempos || [];
  state.hairpins = d.hairpins || [];
  state.arcs = d.arcs || [];
  state.staffLines = d.staffLines || [];
  state.arpeggios = d.arpeggios || [];
  state.spans = d.spans || [];
  state.tremolos = d.tremolos || [];
  state.tuplets = d.tuplets || [];
  state.graces = d.graces || [];
  state.barlines = d.barlines || [];
  state.beats = d.beats || [];
  state.headers = d.headers || [];
  state.strips = d.strips || [];
  state.stripIndex = indexStrips(state.strips);
  state.hitsByBar = indexHits(state.hits);
  // The review tints are placed from these positions, so they are placed
  // again whenever these arrive. Left to the next selection, they stayed
  // where the last drawing had its bars: switching from pages to the strip
  // drew every marked bar at a page's coordinates, off the strip, and the
  // marks looked lost.
  const svg = currentSVG();
  if (svg) drawReviews(svg);
}

// indexHits files the clickable regions by which bar they are part of.
function indexHits(hits) {
  const bars = new Map();
  for (const h of hits || []) {
    const got = bars.get(h.measure);
    if (got) got.push(h);
    else bars.set(h.measure, [h]);
  }
  return bars;
}

// hitsIn is the regions belonging to one bar, on every staff.
function hitsIn(index) {
  const bars = state.hitsByBar;
  if (bars) return bars.get(index) || [];
  return (state.hits || []).filter((h) => h.measure === index);
}

// dynamicAt finds the dynamic a click landed on.
//
// A dynamic sits under the staff, which is inside the bar's clickable region
// but nowhere near the note it belongs to. So a click on an ff used to be
// read as a click on the empty space below that note — which, with a note
// tool in hand, wrote a note there. Writing one was easy and pointing at the
// result was impossible.
//
// The box comes from the engraver, because only the engraver knows how far
// down this stretch of music pushed it.
function dynamicAt(x, y) {
  for (const d of state.dynamics || []) {
    if (x >= d.x - 0.4 && x <= d.x + d.width + 0.4 &&
        y >= d.y - 0.4 && y <= d.y + d.height + 0.4) {
      return d;
    }
  }
  return null;
}

// articulationAt finds the mark on a note that a click landed on.
//
// A staccato dot or a fermata is not where its note is: it is drawn clear
// of the notehead, the stem and the staff, as far out as that stretch of
// music needed. The box comes from the engraver for the same reason every
// other one does.
function articulationAt(x, y) {
  for (const a of state.articulations || []) {
    if (x >= a.x - 0.4 && x <= a.x + a.width + 0.4 &&
        y >= a.y - 0.4 && y <= a.y + a.height + 0.4) {
      return a;
    }
  }
  return null;
}

// markerAt finds the rehearsal mark a click landed on.
//
// A letter belongs to a bar and not to any note in it, and is written in a
// row above the music as far up as that bar needed — so there was nothing on
// the page to point at: taking one away meant finding the bar, selecting a
// note in it and asking the window. The box comes from the engraver, which
// is the only thing that knows where the row ended up.
function markerAt(x, y) {
  for (const m of state.markers || []) {
    if (x >= m.x - 0.4 && x <= m.x + m.width + 0.4 &&
        y >= m.y - 0.4 && y <= m.y + m.height + 0.4) {
      return m;
    }
  }
  return null;
}

// signAt finds the sign or the direction a click landed on: a segno, a
// coda, Fine, To Coda, or a D.C. or D.S. at the end of its bar.
function signAt(x, y) {
  for (const s of state.signs || []) {
    if (x >= s.x - 0.4 && x <= s.x + s.width + 0.4 &&
        y >= s.y - 0.4 && y <= s.y + s.height + 0.4) {
      return s;
    }
  }
  return null;
}

// endingAt finds the volta bracket a click landed on: its line, its hook,
// or the number under it.
function endingAt(x, y) {
  for (const v of state.endings || []) {
    if (x >= v.x - 0.4 && x <= v.x + v.width + 0.4 &&
        y >= v.y - 0.6 && y <= v.y + v.height + 0.6) {
      return v;
    }
  }
  return null;
}

// textMarkAt finds the words a click landed on.
//
// The box comes from the engraver for the reason a dynamic's does: words
// written on a note are not where the note is. They sit as far above or
// below the staff as that stretch of music pushed them, and until the staff
// was drawn nothing knew how far. Without this they could be written and
// never pointed at again — which is how somebody ends up with a "pizz." on
// the page and no way to take it off.
function textMarkAt(x, y) {
  for (const t of state.textMarks || []) {
    if (x >= t.x - 0.4 && x <= t.x + t.width + 0.4 &&
        y >= t.y - 0.4 && y <= t.y + t.height + 0.4) {
      return t;
    }
  }
  return null;
}

// chordSymbolAt finds the chord symbol a click landed on.
//
// The box comes from the engraver for the same reason a dynamic's does: the
// symbols of a staff are written on one line above all of its music, as far
// up as the highest note pushed them, and nothing else knows where that
// turned out to be. A click on "C7" used to find the empty air above the
// notes and, with a note tool in hand, write a note into it.
function chordSymbolAt(x, y) {
  for (const c of state.chordMarks || []) {
    // One lent by a chord staff is changed on that staff, not here.
    if (c.lent) continue;
    if (x >= c.x - 0.4 && x <= c.x + c.width + 0.4 &&
        y >= c.y - 0.4 && y <= c.y + c.height + 0.4) {
      return c;
    }
  }
  return null;
}

// hairpinAt finds the swell a click landed on.
//
// A hairpin is a wedge under a stretch of music, belonging to the two notes
// at its ends and to none of the ones between. Taking one away means taking
// away both ends, which is why the engraver reports both.
function hairpinAt(x, y) {
  for (const h of state.hairpins || []) {
    if (x >= h.x - 0.3 && x <= h.x + h.width + 0.3 &&
        y >= h.y - 0.5 && y <= h.y + h.height + 0.5) {
      return h;
    }
  }
  return null;
}

// arcAt finds the tie or slur a click landed on.
//
// Against the curve itself, not a box round it. A slur arcs over the music it
// covers, and anything enclosing the curve encloses that music with it: a box
// would have swallowed every click on the notes of a slurred phrase.
//
// The ends are left out. They sit on the two noteheads the curve joins, where
// a click means the note — so only the middle of the arc answers, which is
// the part drawn in clear air anyway.
function arcAt(x, y) {
  let best = null;
  let away = Infinity;
  for (const a of state.arcs || []) {
    const d = awayFromArc(a, x, y);
    if (d > (arcReach[a.kind] ?? arcReach.tie) || d >= away) continue;
    best = a;
    away = d;
  }
  return best;
}

// staffLineAt finds the line from one staff to another under a point.
//
// Its ends are left out, as a slur's are: they stand beside the note and
// the rest it joins, where a click means the note or the rest.
function staffLineAt(x, y) {
  let best = null;
  let away = Infinity;
  for (const l of state.staffLines || []) {
    const d = awayFromSegment(l, x, y);
    if (d === null || d > 0.7 || d >= away) continue;
    best = l;
    away = d;
  }
  return best;
}

// awayFromSegment is how far a point is from a straight line between its
// two ends, or null where the nearest place on it is within a space of
// either end.
function awayFromSegment(l, x, y) {
  const dx = l.x2 - l.x1;
  const dy = l.y2 - l.y1;
  const len = Math.hypot(dx, dy);
  if (len < 2) return null;
  const t = ((x - l.x1) * dx + (y - l.y1) * dy) / (len * len);
  const end = 1 / len;
  if (t < end || t > 1 - end) return null;
  return Math.hypot(x - (l.x1 + t * dx), y - (l.y1 + t * dy));
}

// arpeggioAt finds the rolled-chord sign under a point. The sign is a thin
// wavy line, so the box round it is given a little room either side.
function arpeggioAt(x, y) {
  for (const a of state.arpeggios || []) {
    if (x >= a.x - 0.4 && x <= a.x + a.width + 0.4 &&
        y >= a.y - 0.3 && y <= a.y + a.height + 0.3) return a;
  }
  return null;
}

// pedalAt finds the pedal mark under a point: its line, or the "Ped." and
// the star. The box is given room round the signs, which stand clear of the
// line the engraver records, and a pedal held for one note, whose two ends
// are one place, still has the width of its "Ped.".
function pedalAt(x, y) {
  for (const p of state.spans || []) {
    if (p.kind !== "pedal") continue;
    const right = Math.max(p.x2, p.x1 + 3.5);
    if (x >= p.x1 - 0.5 && x <= right + 0.5 &&
        y >= p.y1 - 1.2 && y <= p.y2 + 0.6) return p;
  }
  return null;
}

// pickChange picks up a change of clef, key or meter written in the music.
function pickChange(c) {
  if (c.kind === "clef") selectClefChange(c);
  else selectSignatureChange(c);
}

// selectSignatureChange picks up a change of key or meter at the head of a
// bar. Only the ones a line opens with answered a click; the naturals and
// sharps of a change in the middle of a line were paper.
function selectSignatureChange(c) {
  state.multi = [];
  state.anchor = state.focus = null;
  state.selection = {
    part: c.part, measure: c.measure, at: 0, step: 0, ref: null, signChange: c,
  };
  markSelection();
  const what = c.kind === "key" ? "Key change" : "Meter change";
  status(`${what} in bar ${barNumberOf(c.measure)} \u2014 ` +
         "Enter to change it, Backspace to take it away");
}

// openChange opens the window for the change picked up, at its bar.
async function openChange() {
  const sel = state.selection;
  if (sel?.clefChange) return setClefDialog(sel.part, sel.measure);
  const c = sel?.signChange;
  if (!c) return;
  if (c.kind === "key") return openKeyPicker(c.part, c.measure);
  return setTimeDialog(c.measure);
}

// selectClefChange picks up a change of clef written in the music.
//
// It could not be clicked at all: only the clef a line opens with answered,
// and a click on one in the middle of the line fell through to the bar.
function selectClefChange(c) {
  state.multi = [];
  state.anchor = state.focus = null;
  state.selection = {
    part: c.part, measure: c.measure, voice: c.voice || 0,
    // Where the dialog reads the place from: in front of the note it is
    // written on, or the head of the bar.
    at: c.at !== undefined && c.at !== null ? c.at + 1 : 0,
    step: 0, ref: null, clefChange: c,
  };
  markSelection();
  status(`Clef change in bar ${barNumberOf(c.measure)} \u2014 ` +
         "Enter to change it, Backspace to take it away");
}

// octaveLineAt finds the 8va, 8vb, 15ma or 15mb line a click landed on: the
// sign at its head or the broken line after it.
function octaveLineAt(x, y) {
  for (const o of state.spans || []) {
    if (o.kind !== "octave") continue;
    if (x >= o.x1 - 0.4 && x <= o.x2 + 0.4 && y >= o.y1 - 0.3 && y <= o.y2 + 0.3) return o;
  }
  return null;
}

// askOctaveEnd waits for the note an octave line is to end on. The next
// click on a note is it; a click anywhere else, or Esc, leaves the line as
// it was.
function askOctaveEnd(o) {
  selectOctaveLine(o);
  state.octaveEnding = o;
  status("Click the note the octave line should end on \u2014 Esc to leave it");
}

// endOctaveLineOn ends the line on the note clicked, before where it ended
// or after.
async function endOctaveLineOn(o, hit, el) {
  const from = refTarget(o.from);
  if (!from) {
    tellRefusal("Could not find that octave line any more");
    return;
  }
  const to = selOf(hit.part, hit.measure, el.index, el.voice || 0);
  const res = await fetch(
    "/api/octave?octave=end&sel=" + encodeURIComponent(from + "," + to), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not end it there: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  status(`The octave line now ends in bar ${barNumberOf(hit.measure)}`);
}

// selectOctaveLine picks up an octave line. What is picked up is the line,
// not the notes under it: Backspace takes the line away and leaves the notes
// where they are written.
function selectOctaveLine(o) {
  state.multi = [];
  state.anchor = state.focus = null;
  let at = 1;
  const target = refTarget(o.from);
  if (target) at = readSel(target).index + 1;
  state.selection = {
    part: o.part, measure: o.measure, ref: o.from, at, step: 0, octaveLine: o,
  };
  markSelection();
  status("Octave line \u2014 double-click to choose where it ends, " +
         "Backspace to take it away");
}

// selectPedal picks up a pedal mark. What is picked up is the pedal, not the
// notes under it: Backspace lifts the pedal and leaves the notes.
function selectPedal(p) {
  state.multi = [];
  state.anchor = state.focus = null;
  let at = 1;
  const target = refTarget(p.from);
  if (target) at = readSel(target).index + 1;
  state.selection = {
    part: p.part, measure: p.measure, ref: p.from, at, step: 0, pedal: p,
  };
  markSelection();
  status("Pedal \u2014 press Backspace to take it away");
}

// selectArpeggio picks up the sign that rolls a chord. What is picked up is
// the roll and not the chord: Backspace takes the roll off and leaves the
// notes.
function selectArpeggio(a) {
  state.multi = [];
  state.anchor = state.focus = null;
  let at = 1;
  const target = refTarget(a.ref);
  if (target) at = readSel(target).index + 1;
  state.selection = {
    part: a.part, measure: a.measure, ref: a.ref, at, step: 0, arpeggio: a,
  };
  markSelection();
  status(`Rolled chord${a.down ? ", downwards" : ""} \u2014 ` +
         "press Backspace to take the roll off");
}

// selectStaffLine picks up a line from one staff to the other. What is
// picked up is the line, not the notes at its ends: Backspace takes the line
// away and leaves them.
function selectStaffLine(l) {
  state.multi = [];
  state.anchor = state.focus = null;
  state.selection = { part: 0, measure: 0, at: 0, step: 0, ref: l.from, staffLine: l };
  const from = refTarget(l.from);
  if (from) {
    const s = readSel(from);
    state.selection.part = s.part;
    state.selection.measure = s.measure;
  }
  markSelection();
  status("Line to the other staff \u2014 press Backspace to take it away");
}

// arcReach is how near a click has to be to a curve to count as on it, in
// staff spaces.
//
// A curve is drawn a fifth of a space thick, and asking for a click within
// that was asking for the line itself: at eight pixels to the space a slur
// was a three-pixel target in open air, and finding it was a hunt. So the
// reach is the curve's neighbourhood rather than the curve.
//
// Wider for a slur than for a tie. A slur is drawn clear of the music it
// covers and there is nothing else up there to hit, so a generous reach
// costs nothing. A tie is tucked between the two noteheads it joins, and
// the gap between them is where a click means "put the cursor here".
const arcReach = { slur: 1.2, tie: 0.7 };

// arcControls is a slur or a tie as the cubic it is drawn as: the two
// points between its ends that it is pulled towards.
//
// The engraver hands over both ends and one point between them, which is a
// parabola, and how far the curve's shoulders are pushed out from that —
// a long slur runs level over its phrase and turns down only at the ends.
// The same arithmetic as engrave.Curve.Controls, because what is clicked
// and what is lit has to be the curve that was drawn.
function arcControls(a) {
  const inset = (1 - (a.flat || 0)) / 3;
  const ox = (a.cx - (a.x1 + a.x2) / 2) * 2 / 3;
  const oy = (a.cy - (a.y1 + a.y2) / 2) * 2 / 3;
  return [a.x1 + inset * (a.x2 - a.x1) + ox, a.y1 + inset * (a.y2 - a.y1) + oy,
          a.x2 - inset * (a.x2 - a.x1) + ox, a.y2 - inset * (a.y2 - a.y1) + oy];
}

// arcPointAt is the point a fraction t of the way along it.
function arcPointAt(a, t, c = arcControls(a)) {
  const u = 1 - t;
  return [u * u * u * a.x1 + 3 * u * u * t * c[0] + 3 * u * t * t * c[2] + t * t * t * a.x2,
          u * u * u * a.y1 + 3 * u * u * t * c[1] + 3 * u * t * t * c[3] + t * t * t * a.y2];
}

// awayFromArc is how far a point is from a quadratic, by walking it.
//
// Sampled rather than solved: the exact distance from a point to a quadratic
// is the root of a cubic, and walking it a quarter of a space at a time
// answers to well within a notehead.
//
// The steps are counted from the curve's length. A fixed thirty answered a
// slur two or three spaces wide and not one that runs across the system:
// over a hundred spaces the samples were three spaces apart, and a click
// right on the line between two of them was further from both than the
// reach — so a long slur could only be picked up by luck.
function awayFromArc(a, x, y) {
  // The ends belong to the notes the curve joins. A ring is left clear
  // around each of them, wider than the reach — so no click near enough to
  // count as on the curve can also be a click on the note it springs from,
  // or on the air above that note, which is where clicking means building a
  // chord on it.
  const free = (arcReach[a.kind] ?? arcReach.tie) + 0.1;
  let best = Infinity;
  let middle = Infinity;
  // The control polygon is never shorter than the curve it holds.
  const reach = Math.hypot(a.cx - a.x1, a.cy - a.y1) + Math.hypot(a.x2 - a.cx, a.y2 - a.cy);
  const steps = Math.max(30, 2 * Math.ceil(reach / 0.5));
  const controls = arcControls(a);
  for (let i = 0; i <= steps; i++) {
    const [px, py] = arcPointAt(a, i / steps, controls);
    const d = Math.hypot(px - x, py - y);
    if (i === steps / 2) middle = d;
    if (Math.hypot(px - a.x1, py - a.y1) < free) continue;
    if (Math.hypot(px - a.x2, py - a.y2) < free) continue;
    if (d < best) best = d;
  }
  // A curve too short to have any middle outside those rings — a tie
  // between two neighbours — is answered by its midpoint alone, which is
  // the one point on it that is not an end.
  return best === Infinity ? middle : best;
}

// tremoloAt finds the two-note tremolo a click landed on.
//
// The beams between the two stems are the whole of the mark: it is not a
// glyph on a note and there is nothing else on the page that stands for it.
// A click on them fell through to whatever was underneath, so there was no
// way to pick a tremolo up — or to see that one had been picked up, which
// is the same thing from where anybody is sitting.
//
// The box is drawn tight. The beams run over the noteheads of the two notes
// they join, and a generous target here would be a notehead that cannot be
// clicked.
function tremoloAt(x, y) {
  for (const t of state.tremolos || []) {
    if (x >= t.x && x <= t.x + t.width &&
        y >= t.y - 0.2 && y <= t.y + t.height + 0.2) {
      return t;
    }
  }
  return null;
}

// tupletAt finds the tuplet figure a click landed on.
//
// The figure — the 3 over a triplet, the 12 over a run — belongs to all of
// the notes under it and to none of them, so nothing in the music could be
// clicked to reach it. The box comes from the engraver, which is the only
// thing that knows how far over the group the figure had to go.
//
// Over a beamed group the box is the figure alone, not the width of the
// run: the notes are right underneath, and a box across them would swallow
// every click meant for a note.
function tupletAt(x, y) {
  for (const t of state.tuplets || []) {
    if (x >= t.x - 0.3 && x <= t.x + t.width + 0.3 &&
        y >= t.y - 0.3 && y <= t.y + t.height + 0.3) {
      return t;
    }
  }
  return null;
}

// tempoAt finds the tempo marking a click landed on.
//
// Like a dynamic, a tempo marking belongs to a bar rather than to a note and
// is written off the staff, so nothing in the music can be clicked to reach
// it. Unlike a dynamic it sits above everything, where a click used to find
// nothing at all.
function tempoMarkAt(x, y) {
  for (const t of state.tempos || []) {
    if (x >= t.x - 0.4 && x <= t.x + t.width + 0.4 &&
        y >= t.y - 0.4 && y <= t.y + t.height + 0.4) {
      return t;
    }
  }
  return null;
}

// headerAt finds the clef, key signature or meter a click landed on.
function headerAt(x, y) {
  for (const h of state.headers) {
    if (x >= h.x0 && x <= h.x1 && y >= h.top && y <= h.bottom) return h;
  }
  return null;
}

// stripAt finds the bar whose band a point is in.
//
// The band sits over the music, where the bar numbers are. It is how a whole
// bar is selected: "key change from here" is something said about a bar, and
// clicking inside one finds a note instead — a full bar has no empty space to
// click in at all.
// stripBin is how wide one bucket of the index below is, in staff spaces.
// A bar is narrower than this, so a strip falls in one bucket or two.
const stripBin = 64;

// indexStrips files the bars by where they are across the page.
//
// stripAt is asked on every movement of the pointer, and walking every bar
// of every staff to answer it is a hundred and thirty-eight thousand
// comparisons on a symphony — for one frame of hover. Bucketed, it is the
// few bars that share a stretch of the page.
function indexStrips(strips) {
  const bins = new Map();
  for (const st of strips) {
    const lo = Math.floor(st.x0 / stripBin);
    const hi = Math.floor(st.x1 / stripBin);
    for (let b = lo; b <= hi; b++) {
      const got = bins.get(b);
      if (got) got.push(st);
      else bins.set(b, [st]);
    }
  }
  return bins;
}

function stripAt(x, y) {
  const bins = state.stripIndex;
  const here = bins ? bins.get(Math.floor(x / stripBin)) : state.strips;
  for (const st of here || []) {
    if (x >= st.x0 && x <= st.x1 && y >= st.top && y <= st.bottom) return st;
  }
  return null;
}

// barlineAt finds the barline a click landed on.
//
// A barline is a thin line and nobody clicks a thin line exactly, so the
// target is a band around it — narrow enough not to swallow clicks meant for
// the notes on either side.
function barlineAt(x, y) {
  for (const b of state.barlines) {
    if (Math.abs(x - b.x) > 0.7) continue;
    if (y < b.top - 1 || y > b.bottom + 1) continue;
    return b;
  }
  return null;
}

// beatMarkAt finds the arrow of the beat marks a click landed on.
//
// A little wider than the arrow, which is small on purpose, and no taller:
// the band over the bar is just above it and the music just below.
function beatMarkAt(x, y) {
  for (const b of state.beats || []) {
    if (Math.abs(x - b.x) > 0.9) continue;
    if (y < b.top - 0.3 || y > b.bottom + 0.3) continue;
    return b;
  }
  return null;
}

// hitAt finds the measure under a point given in staff spaces.
function hitAt(x, y) {
  // As far as the music actually goes, not a guess at it.
  //
  // The reach above and below used to be a fixed five spaces, which covers
  // a couple of ledger lines and no more. A flute run climbing to four and
  // a half spaces above the staff was therefore right on the edge of being
  // clickable at all, and the notes at the top of it could not be picked up
  // without landing the pointer inside half a space — which is what made
  // selecting a long run across the top of the staff a struggle.
  let best = null;
  let bestDist = Infinity;
  let onNote = null;
  let onNoteDist = Infinity;
  for (const h of state.hits) {
    if (x < h.x0 || x > h.x1) continue;
    const staffBottom = h.staffTop + staffHeightOf(h);
    let top = h.staffTop - 5;
    let bottom = staffBottom + 5;
    for (const el of h.elements || []) {
      const a = Math.min(el.y, el.y2 ?? el.y) - 1.5;
      const b = Math.max(el.y, el.y2 ?? el.y) + 1.5;
      if (a < top) top = a;
      if (b > bottom) bottom = b;
    }
    if (y < top || y > bottom) continue;
    // A note under the pointer settles it, whichever staff it belongs to.
    // A left-hand note written on the treble staff is drawn among the right
    // hand's notes and belongs to the bass staff's bar; giving the click to
    // the nearer staff gave it to the treble, which has no such note, and
    // the notehead could not be picked up at all.
    const el = elementAt(h, x, y);
    if (el) {
      const [dx, dy] = awayFromElement(el, x, y);
      const d = dx * dx + dy * dy;
      if (!onNote || d < onNoteDist) {
        onNote = h;
        onNoteDist = d;
      }
    }
    // Where two staves reach the same place — the two hands of a piano, a
    // run below one and a run above the other — the nearer staff owns it.
    const d = y < h.staffTop ? h.staffTop - y
      : Math.max(0, y - staffBottom);
    if (d < bestDist) {
      best = h;
      bestDist = d;
    }
  }
  return onNote || best;
}

// stepAt converts a y position into a staff step: 0 is the bottom line, and
// each step is half a space, so the value is snapped to the nearest line or
// space rather than left continuous.
function stepAt(hit, y) {
  return Math.round((hit.staffTop + 4 - y) * 2);
}

// insertIndex decides where in the measure a click falls.
//
// Counted in the line of music the caret is going into, because that is
// what the caret's place is counted in. Counted across every line, a click
// after the first of three eighth rests in the second voice of a bar whose
// first voice held six things was the tenth place of a line of six — past
// its end, and the caret stood at the end of the bar.
function insertIndex(hit, x, voice = 0) {
  const els = (hit.elements || []).filter((el) => (el.voice || 0) === voice);
  for (let i = 0; i < els.length; i++) {
    if (x < els[i].x) return i;
  }
  return els.length;
}

// columnAt finds the element whose column a point falls in, whatever its
// height.
//
// Height says which pitch, not which note: a click a sixth above a written
// note is still a click on that note's column, and treating it as one is what
// lets a chord be built by clicking above what is already there.
function columnAt(hit, x) {
  for (const el of hit.elements || []) {
    if (x >= el.x - 0.4 && x <= el.x + el.width + 0.4) return el;
  }
  return null;
}

// gracesOn is the small notes leaning on one element, in the order they are
// played.
function gracesOn(part, measure, index) {
  return (state.graces || [])
    .filter((g) => g.part === part && g.measure === measure && g.index === index)
    .sort((a, b) => a.ord - b.ord);
}

// graceAt finds the small note under a point.
//
// Tried before the ordinary notes and with less slack than they are given: a
// grace note is drawn inside the column of the note it leans on, at three
// fifths the size and a notehead or two to its left, so generous tolerances
// would read every click on the ornament as a click on the big note — which
// is what happened when there was nothing here at all.
function graceAt(hit, x, y) {
  let best = null;
  let bestDist = Infinity;
  for (const g of state.graces || []) {
    if (g.part !== hit.part || g.measure !== hit.measure) continue;
    const dx = x < g.x ? g.x - x : Math.max(0, x - (g.x + g.width));
    const dy = Math.abs(y - g.y);
    if (dx > 0.4 || dy > 0.9) continue;
    const d = dx * dx + dy * dy;
    if (d < bestDist) {
      best = g;
      bestDist = d;
    }
  }
  return best;
}

// selectGrace picks up one of the small notes.
function selectGrace(hit, g) {
  state.multi = [];
  state.anchor = null;
  state.focus = null;
  state.selection = {
    part: hit.part, measure: hit.measure, at: g.index + 1,
    step: g.step, ref: g.ref, grace: g.ord, replace: true,
  };
  markSelection();
  status("Grace note");
}

// elementAt finds the element under a point, if the click is near enough to
// one to have meant it.
function elementAt(hit, x, y) {
  let best = null;
  let bestDist = Infinity;
  for (const el of hit.elements || []) {
    const [dx, dy] = awayFromElement(el, x, y);
    if (dx > 0.6 || dy > 1.2) continue;

    const d = dx * dx + dy * dy;
    // Two lines of music on one note are written as one notehead, and are
    // exactly as near as each other: the line the pen is on has it. See
    // sharingHead for how the other is reached.
    const level = best !== null && Math.abs(d - bestDist) < 1e-9;
    if (level ? (el.voice || 0) === (state.voice || 0) : d < bestDist) {
      best = el;
      bestDist = d;
    }
  }
  return best;
}

// sharingHead is the note of another line of music written on the very
// notehead el is, or null.
//
// Where two voices have the same note at the same moment it is drawn once,
// with a stem each way, so one notehead is two notes and a click on it can
// only say one of them. "When I click on the note head it only shows the
// first voice": the second voice's note could not be picked up at all, and
// so could not be tied or slurred to the note after it.
function sharingHead(hit, el) {
  if (!el || el.kind !== "note") return null;
  return (hit.elements || []).find((o) =>
    o !== el && o.kind === "note" && (o.voice || 0) !== (el.voice || 0) &&
    Math.abs(o.x - el.x) < 0.01 && Math.abs(o.y - el.y) < 0.01) || null;
}

// underClick is the note a click on el picks up: el, or — when el is
// already the one thing picked up and shares its notehead with a note of
// another voice — that other note. Clicking the notehead again is how the
// note behind it is reached, and again brings the first one back.
function underClick(hit, el) {
  const sel = state.selection;
  const other = sharingHead(hit, el);
  if (!other || !sel || !sel.replace || (state.multi || []).length) return el;
  const picked = sel.part === hit.part && sel.measure === hit.measure &&
    (sel.voice || 0) === (el.voice || 0) && sel.at === el.index + 1;
  return picked ? other : el;
}

// awayFromElement is how far a point is from an element, horizontally and
// vertically: within the notehead with a little slack across, and within
// about a staff space of it down the page — which for a chord means
// anywhere between its lowest and highest notehead.
function awayFromElement(el, x, y) {
  const dx = x < el.x ? el.x - x : Math.max(0, x - (el.x + el.width));
  const top = Math.min(el.y, el.y2 ?? el.y);
  const bottom = Math.max(el.y, el.y2 ?? el.y);
  const dy = y < top ? top - y : Math.max(0, y - bottom);
  return [dx, dy];
}

// setupStripHover shows the band under the pointer.
//
// An invisible click target that nobody discovers is the same as no click
// target. It appears on approach and goes when the pointer leaves, so it
// costs nothing to look at and explains itself the first time the pointer
// crosses it.
function setupStripHover() {
  const wrap = $("#canvas-wrap");
  let shown = null;
  // The band itself, made once and moved, rather than made and thrown away.
  //
  // It used to be found with querySelectorAll over the drawing and then put
  // back with insertBefore. On a symphony the drawing is nine hundred
  // thousand shapes: the search walked all of them and the insertion made
  // the browser lay all of them out again, twice for every movement of the
  // pointer. Scrolling with the pointer over the music was unusable.
  let band = null;
  let bandIn = null;

  const bandFor = (svg) => {
    if (band && bandIn === svg) return band;
    band = document.createElementNS("http://www.w3.org/2000/svg", "rect");
    band.setAttribute("class", "strip");
    svg.insertBefore(band, svg.firstChild);
    bandIn = svg;
    return band;
  };

  const clear = () => {
    // Hidden where it is. Taking it out of the drawing is what cost the
    // layout; leaving it there and empty costs nothing.
    if (band) band.setAttribute("width", "0");
    document.body.classList.remove("over-strip");
    shown = null;
  };

  // At most one of these per frame. A mouse reports its position far more
  // often than the screen is redrawn, and the work below is only worth
  // doing once per picture.
  let queued = null;
  let frame = 0;

  const show = () => {
    frame = 0;
    const e = queued;
    queued = null;
    if (!e) return;
    if (state.readOnly || state.playing) {
      if (shown !== null) clear();
      return;
    }
    const svg = currentSVG();
    if (!svg) return;
    const r = svg.getBoundingClientRect();
    const x = (e.x - r.left) / state.zoom;
    const y = (e.y - r.top) / state.zoom;

    const strip = stripAt(x, y);
    if (!strip) {
      if (shown !== null) clear();
      return;
    }
    if (shown === strip.measure) return;
    shown = strip.measure;

    const z = state.zoom;
    const b = bandFor(svg);
    b.setAttribute("x", String(strip.x0 * z));
    b.setAttribute("y", String(strip.top * z));
    b.setAttribute("width", String((strip.x1 - strip.x0) * z));
    b.setAttribute("height", String((strip.bottom - strip.top) * z));
    b.setAttribute("rx", String(0.3 * z));
    document.body.classList.add("over-strip");
  };

  wrap.addEventListener("mousemove", (e) => {
    queued = { x: e.clientX, y: e.clientY };
    if (!frame) frame = requestAnimationFrame(show);
  });

  wrap.addEventListener("mouseleave", () => {
    queued = null;
    clear();
    document.body.classList.remove("over-strip");
  });
}

function setupCanvasClicks() {
  // A double click on a dynamic opens it for changing: the dialog that
  // writes one by hand, filled in with what is there. One click picks it
  // up and says what it plays as; two is the way to change it, as it is
  // for a chord symbol or a word.
  $("#canvas").addEventListener("dblclick", async (e) => {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return;
    const svg = currentSVG();
    if (!svg) return;
    const r = svg.getBoundingClientRect();
    const x = (e.clientX - r.left) / state.zoom;
    const y = (e.clientY - r.top) / state.zoom;
    const dyn = dynamicAt(x, y);
    if (dyn) {
      e.preventDefault();
      // Whatever the browser picked up on the second click.
      window.getSelection()?.removeAllRanges();
      selectDynamic(dyn);
      await customDynamicDialog();
      return;
    }
    // A tempo marking opens the dialog that changes it, the way a dynamic
    // does: one click picks it up, two say "edit this".
    const tempo = tempoMarkAt(x, y);
    if (tempo) {
      e.preventDefault();
      window.getSelection()?.removeAllRanges();
      selectTempo(tempo);
      await setTempoDialog();
      return;
    }
    // And a chord symbol, which Enter opened and a double click did not:
    // the one gesture everybody tries first on a thing they want to change.
    const chord = chordSymbolAt(x, y);
    if (chord) {
      e.preventDefault();
      window.getSelection()?.removeAllRanges();
      selectChordSymbol(chord);
      await chordSymbolDialog();
      return;
    }
    // A sign — the segno, the coda, Fine, To Coda — opens the dialog that
    // says which end of its bar it is written at. A direction is always
    // at the end, so there is nothing to ask about one.
    const sign = signAt(x, y);
    if (sign && sign.kind === "sign") {
      e.preventDefault();
      window.getSelection()?.removeAllRanges();
      selectSign(sign);
      await signSideDialog(sign);
      return;
    }
    // An octave line asks for the note it should end on.
    const ottavaLine = octaveLineAt(x, y);
    if (ottavaLine) {
      e.preventDefault();
      window.getSelection()?.removeAllRanges();
      askOctaveEnd(ottavaLine);
      return;
    }
    // A change of clef, key or meter opens its window, for its bar.
    const change = headerAt(x, y);
    if (change && change.change) {
      e.preventDefault();
      window.getSelection()?.removeAllRanges();
      pickChange(change);
      await openChange();
      return;
    }
    // An ending opens the window that says which times through it is
    // played, on its own numbers, as Enter does once it is picked up.
    const volta = endingAt(x, y);
    if (volta) {
      e.preventDefault();
      window.getSelection()?.removeAllRanges();
      selectEnding(volta);
      await endingDialog();
      return;
    }
    // A hairpin written as words opens the dialog for the line after the
    // word: to the end, none, or so many dashes. A wedge has no such
    // choice to make.
    const hair = hairpinAt(x, y);
    if (hair && hair.words) {
      e.preventDefault();
      window.getSelection()?.removeAllRanges();
      selectHairpin(hair);
      await hairpinLineDialog(hair);
      return;
    }
    // Words written on a note open the window that changes them, as
    // Enter does once they are picked up: the words, the kind, the side
    // of the staff and where along the bar.
    const words = textMarkAt(x, y);
    if (words) {
      e.preventDefault();
      window.getSelection()?.removeAllRanges();
      selectTextMark(words);
      await textDialog();
    }
  });

  $("#canvas").addEventListener("click", async (e) => {
    // The click that ends a drag is not a click at all.
    if (panned) return;
    if (suppressClick) {
      suppressClick = false;
      return;
    }
    // Ctrl or Command held and the pointer not moved: a pan that went
    // nowhere, which means the click. It adds the bar under it to the
    // bars picked up, so a passage is put together one bar at a time —
    // the band over the bar or the bar itself, whichever was pointed at.
    // Not in the phone layout, where a plain tap plays and this is how a
    // note is picked to play from: there it goes on as a plain click.
    if ((e.ctrlKey || e.metaKey) && !onPhone()) {
      const svg = currentSVG();
      if (!svg) return;
      const r = svg.getBoundingClientRect();
      const x = (e.clientX - r.left) / state.zoom;
      const y = (e.clientY - r.top) / state.zoom;
      const strip = stripAt(x, y);
      if (strip) {
        toggleMeasure(state.selection?.part ?? 0, strip.measure);
        return;
      }
      const hit = hitAt(x, y);
      if (hit) toggleMeasure(hit.part, hit.measure);
      return;
    }

    // In a book, a click on a tune that is not the current one switches to
    // it. Playing, editing and the cursor all follow the current tune, so
    // picking one is the first thing a click can mean.
    const block = e.target.closest ? e.target.closest(".tune") : null;
    if (block) {
      const i = Number(block.dataset.tune);
      if (i !== state.info?.current) {
        await selectTune(i);
        return;
      }
    }

    const svg = currentSVG();
    if (!svg) return;
    const r = svg.getBoundingClientRect();
    const x = (e.clientX - r.left) / state.zoom;
    const y = (e.clientY - r.top) / state.zoom;

    // Waiting for the note an octave line is to end on: this click is it.
    if (state.octaveEnding) {
      const line = state.octaveEnding;
      state.octaveEnding = null;
      const at = hitAt(x, y);
      const el = at && elementAt(at, x, y);
      if (!el) {
        status("The octave line is as it was");
        return;
      }
      await endOctaveLineOn(line, at, el);
      return;
    }

    // An arrow of the beat marks carries the beats down the system: a
    // line from each through every staff, then a band of colour for each
    // beat, then the arrows alone again. Asked first, since the arrows
    // stand in the room just under the band that picks up a bar.
    if (!e.shiftKey && beatMarkAt(x, y)) {
      await nextBeatStyle();
      return;
    }

    // The band over a bar picks up the whole bar, and with shift every bar
    // between it and the one already picked up. One bar at a time was the
    // only thing it could say, and a passage is almost never one bar.
    const strip = stripAt(x, y);
    if (strip) {
      const part = state.selection?.part ?? 0;
      const anchor = state.barAnchor;
      if (e.shiftKey && anchor && anchor.part === part) {
        selectMeasure(part, anchor.measure, strip.measure);
      } else {
        selectMeasure(part, strip.measure);
      }
      return;
    }

    // A barline is its own thing to click: the line between two bars, which
    // belongs to neither of them. Plain, it asks what kind of barline to
    // draw. With shift it picks up the bar it closes, which is how you say
    // "from here" to a key or a meter — and taking the click for the dialog
    // whatever was held meant the bar beside a barline could not be chosen
    // at all.
    // A change of clef just after a barline is close enough to the line to
    // be taken for it; a click inside the clef is the clef.
    const clefHere = headerAt(x, y);
    if (clefHere && clefHere.change && !e.shiftKey) {
      pickChange(clefHere);
      return;
    }
    const bar = barlineAt(x, y);
    if (bar) {
      if (e.shiftKey) {
        // And with a bar already picked up on that staff, everything from
        // it to this one: shift-clicking a second barline started again
        // from the bar it closes, so a run of bars could not be picked up
        // the way a bar is.
        if (!extendBars(bar.part, bar.measure)) selectMeasure(bar.part, bar.measure);
      } else {
        await openBarlinePicker(bar);
      }
      return;
    }

    // So are the clef, the key signature and the meter at the head of a
    // system. Clicking the thing you want to change is the obvious way to
    // change it, and far better than hunting through a menu for its name.
    const head = headerAt(x, y);
    // A change of clef inside the music is picked up, the way a note is:
    // Backspace takes it away, Enter or a double click changes it.
    if (head && head.change) {
      pickChange(head);
      return;
    }
    if (head) {
      await openHeaderPicker(head);
      return;
    }

    // Before the staff, because the box is under it: a click here means the
    // marking, not the space below the note.
    const dyn = dynamicAt(x, y);
    if (dyn) {
      selectDynamic(dyn);
      return;
    }

    // And above it, for the same reason.
    const tempo = tempoMarkAt(x, y);
    if (tempo) {
      selectTempo(tempo);
      return;
    }

    // The marks written on a note, which are above it or below it.
    const artic = articulationAt(x, y);
    if (artic) {
      selectArticulation(artic);
      return;
    }

    // The signs and the directions share that row, and the brackets are
    // just under it. Picked up to be taken away: a D.C. nobody could point
    // at was a D.C. nobody could remove.
    const sign = signAt(x, y);
    if (sign) {
      selectSign(sign);
      return;
    }
    const volta = endingAt(x, y);
    if (volta) {
      selectEnding(volta);
      return;
    }

    // The rehearsal marks are in the row above everything.
    const letter = markerAt(x, y);
    if (letter) {
      selectMarker(letter);
      return;
    }

    // Words written on a note, which are above the staff or below it.
    const words = textMarkAt(x, y);
    if (words) {
      selectTextMark(words);
      return;
    }

    // The chord symbols are up there too.
    const chord = chordSymbolAt(x, y);
    if (chord) {
      selectChordSymbol(chord);
      return;
    }

    // The swells run under the staff with the dynamics. Tested after them
    // because a hairpin is wide and a dynamic sitting on one of its ends
    // would otherwise be unreachable.
    const hair = hairpinAt(x, y);
    if (hair) {
      selectHairpin(hair);
      return;
    }

    // The beams of a two-note tremolo, which stand between the notes rather
    // than on either of them. Before the notes, because that is where they
    // are drawn: over the heads of the pair they join.
    const trem = tremoloAt(x, y);
    if (trem) {
      selectTremolo(trem);
      return;
    }

    // The figure over a group. Before the notes, since over a beamed group
    // it sits just above them.
    const tup = tupletAt(x, y);
    if (tup) {
      selectTuplet(tup);
      return;
    }

    const hit = hitAt(x, y);

    // The ties and the slurs arc over the music, so they are looked for
    // before the staff they are drawn above — but never in front of a
    // notehead. A curve ends on the two notes it joins and passes over the
    // ones between, and every one of those clicks belongs to its note.
    //
    // A tie between two neighbours is the exception, because there is no
    // air round it to aim at: the whole curve lies in the gap between two
    // noteheads a notehead apart, inside the reach of both, so under the
    // rule above it could never be picked at all — and a tie that cannot be
    // picked cannot be turned over or taken away. Whichever is nearer wins,
    // for a tie. A slur keeps the plain rule: it is drawn in open air and
    // what it passes over belongs to the music, not to the curve.
    const under = hit && elementAt(hit, x, y);
    // A line from one staff to the other is drawn across the empty gap
    // between them, so a click near it means it, unless there is a note
    // right under the pointer.
    const join = staffLineAt(x, y);
    if (join && !under) {
      selectStaffLine(join);
      return;
    }
    // The wavy line rolling a chord stands in front of it, clear of the
    // noteheads, so a click on it is a click on it.
    const roll = arpeggioAt(x, y);
    if (roll && !under) {
      selectArpeggio(roll);
      return;
    }
    // The pedal runs under the staff, below the notes: a click on it is
    // a click on it unless a note is right under the pointer.
    const ped = pedalAt(x, y);
    if (ped && !under) {
      selectPedal(ped);
      return;
    }
    // An octave line runs over the music, clear of it: a click on it is a
    // click on it unless a note is right under the pointer.
    const ottava = octaveLineAt(x, y);
    if (ottava && !under) {
      selectOctaveLine(ottava);
      return;
    }
    const arc = arcAt(x, y);
    if (arc && (!under || (arc.kind === "tie" &&
        awayFromArc(arc, x, y) < Math.hypot(...awayFromElement(under, x, y))))) {
      selectArc(arc);
      return;
    }
    if (!hit) {
      clearSelection();
      status("Ready");
      return;
    }
    // Shift with bars picked up means more bars: from the first one to the
    // bar this click is in, whatever in the bar it landed on. Read as a
    // click on a note it picked the note up and dropped the bars.
    if (e.shiftKey && extendBars(hit.part, hit.measure)) return;
    // A bar drawn as a repeat sign is the sign and nothing else: there is
    // no note on the page to pick up and nowhere to write one, so a click
    // on it picks up the bar — which is the sign, to copy or take away.
    if (hit.repeat) {
      if (!(e.shiftKey && startBarsFrom(hit.part, hit.measure))) {
        selectMeasure(hit.part, hit.measure);
      }
      return;
    }

    const step = stepAt(hit, y);
    // A click picks music up, unless writing with the mouse has been turned
    // on — and then shift picks up, the way it always did.
    const picking = !state.mouseWrites || e.shiftKey;
    // A grace note first. It sits inside the column of the note it leans
    // on, so a click meant for the small note is otherwise read as a click
    // on the big one — and then nothing on the page can ever pick it up.
    if (picking && !e.shiftKey) {
      const g = graceAt(hit, x, y);
      if (g) {
        selectGrace(hit, g);
        return;
      }
    }
    const el = picking ? elementAt(hit, x, y) : columnAt(hit, x);

    // A click landing on something already there picks it up — writing a note
    // exactly on top of one is never what was meant. But with a note tool
    // held, a click in the same column at a height nothing occupies stacks a
    // second pitch on what is there: that is how a chord is written. gscore
    // asked for Ctrl to be held for this; the column does the asking now.
    if (el) {
      // Shift with something already picked up means "and everything from
      // there to here": the usual way of selecting a passage, and what makes
      // it possible to put one crescendo over eight bars.
      if (e.shiftKey && state.anchor) {
        selectRange(state.anchor, { part: hit.part, measure: hit.measure, index: el.index, voice: el.voice });
        return;
      }
      // On the notehead, or above it.
      //
      // Clicking a note's column at a height the note does not occupy adds
      // that pitch to it, which is how a chord is written. Whether you are
      // on the note was an exact match on the step the click rounds to —
      // and a step is half a space, so the part of a notehead that counted
      // as the notehead was the middle quarter of it. Everywhere else on
      // the same notehead built a chord instead of picking the note up,
      // which is why clicking a note sitting on a staff line so often gave
      // you two notes.
      //
      // A notehead is a space tall, so anywhere within one step of its
      // centre is on it. Further out than that is the gesture that means a
      // chord, and it still does.
      const onNote = (el.steps || []).some((st) => Math.abs(st - step) <= 1);
      const stackable =
        !picking && !state.tool.rest &&
        (el.kind === "note" || el.kind === "chord") && !onNote;
      if (stackable) {
        await addPitch(hit, el, step);
        return;
      }
      select(hit, underClick(hit, el), step);
      return;
    }

    // Shift in the empty part of a bar, with a note or the cursor standing
    // in another bar of this staff: the bars from that one to this one.
    // The cursor's bar is drawn boxed and is the bar Copy takes, so it reads
    // as a bar picked up — and shift-clicking a later bar only moved the
    // cursor there. Shift on a note still picks up the notes between.
    if (e.shiftKey && startBarsFrom(hit.part, hit.measure)) return;

    state.multi = [];
    // Where in the bar the click fell, and whether there is already
    // something sounding there.
    //
    // A bar that is full has no empty part: the white space to the right of
    // a whole-bar rest is the four beats that rest lasts, and clicking it
    // means "write over that", not "add after it". Appending there found the
    // bar full and put the note in the next bar instead, which is how
    // clicking one bar wrote in the one beside it.
    // The line the pen is on: a click in a bar puts the caret in it.
    const voice = state.voice || 0;
    const idx = insertIndex(hit, x, voice);
    const mine = (hit.elements || []).filter((el) => (el.voice || 0) === voice);
    const full = hit.fullVoices ? hit.fullVoices.includes(voice) : hit.full && voice === 0;
    const over = full && mine.length > 0;
    state.selection = {
      part: hit.part, measure: hit.measure, voice,
      // A click left of everything in a full bar is still a click on the
      // first thing in it, so there is always something to write over.
      at: over ? Math.max(1, idx) : idx,
      step: step, ref: null,
      replace: over,
      // Put here by a click and not carried here by writing: see
      // emptyBarPicked.
      placed: true,
    };

    // Picking up never writes. What is left is a cursor in the bar, which
    // is where the keyboard will write.
    if (picking || state.readOnly) {
      markSelection();
      status(`Bar ${barNumberOf(hit.measure)}`);
      return;
    }
    await insertAtSelection(state.tool.rest, false);
  });
}

// extendSelection reaches one note further along the music, the way shift
// with an arrow reaches one character further in a line of text.
//
// Selecting a long run by clicking the first note and shift-clicking the
// last works, and wants the pointer on both of them; a run of sixty-fourths
// climbing above the staff gives you two targets half a space wide at either
// end of it. From the keyboard there is nothing to aim at.
function extendSelection(dir) {
  const sel = state.selection;
  if (!sel) {
    status("Pick a note first");
    return;
  }
  // The end that stays put. Set on a plain click, so shift with an arrow
  // after clicking a note grows the selection away from that note.
  if (!state.anchor) {
    state.anchor = {
      part: sel.part, measure: sel.measure,
      index: Math.max(0, (sel.at || 1) - 1),
    };
  }
  const from = state.focus || state.anchor;
  const next = elementAlong(from, dir);
  if (!next) {
    status(dir > 0 ? "That is the end of the music" : "That is the beginning");
    return;
  }
  state.focus = next;
  selectRange(state.anchor, next);
  // selectRange points the caret at the start of the range; the end that is
  // moving is the one to keep typing from.
  const hit = state.hits.find(
    (h) => h.part === next.part && h.measure === next.measure);
  const el = hit && (hit.elements || []).find(
    (e) => e.index === next.index && (e.voice || 0) === (next.voice || 0));
  if (el) {
    state.selection = {
      part: next.part, measure: next.measure, at: next.index + 1,
      step: (el.steps && el.steps.length) ? el.steps[0] : 0, ref: el.ref,
    };
  }
}

// slideSelection moves the selection itself along the music, keeping its size.
//
// The left and right arrows with a passage in hand. Shift with them grows the
// selection by a note; plain, they carry the whole of it one note further on,
// so a run of four stays a run of four. The notes are not touched — what moves
// is which notes are picked up.
//
// Both ends move together, so the far end runs off the end of the music
// before the near end does: when it will not fit the selection stays where it
// is rather than quietly getting shorter.
function slideSelection(dir) {
  const run = orderedSelection();
  if (!run.length) return;

  const moved = [];
  for (const m of run) {
    const next = elementAlong(m, dir);
    if (!next) {
      status(dir > 0 ? "That is the end of the music" : "That is the beginning");
      return;
    }
    const hit = state.hits.find(
      (h) => h.part === next.part && h.measure === next.measure);
    const el = hit && (hit.elements || []).find(
      (e) => e.index === next.index && (e.voice || 0) === (next.voice || 0));
    if (!el) return;
    moved.push({ part: next.part, measure: next.measure, index: next.index,
                  voice: next.voice, ref: el.ref });
  }

  state.multi = moved;
  const f = moved[0];
  const l = moved[moved.length - 1];
  state.selection = {
    part: f.part, measure: f.measure, at: f.index + 1, step: 0, ref: f.ref,
    replace: true,
  };
  // The pinned end and the moving end travel with it, so shift with an arrow
  // after sliding still grows the selection from the end it was growing from.
  state.anchor = { part: f.part, measure: f.measure, index: f.index };
  state.focus = { part: l.part, measure: l.measure, index: l.index };
  markSelection();
  status(moved.length === 1 ? "1 selected" : `${moved.length} selected`);
}

// elementAlong is the element one step either side of this one, crossing
// barlines as it goes: the music is a line, not a series of boxes.
function elementAlong(at, dir) {
  const bars = state.hits
    .filter((h) => h.part === at.part)
    .sort((a, b) => a.measure - b.measure);
  const here = bars.findIndex((h) => h.measure === at.measure);
  if (here < 0) return null;

  let i = here;
  let index = at.index + dir;
  while (i >= 0 && i < bars.length) {
    const els = bars[i].elements || [];
    if (index >= 0 && index < els.length) {
      return { part: at.part, measure: bars[i].measure, index };
    }
    i += dir;
    if (i < 0 || i >= bars.length) return null;
    const next = bars[i].elements || [];
    index = dir > 0 ? 0 : next.length - 1;
    if (!next.length) continue;
    return { part: at.part, measure: bars[i].measure, index };
  }
  return null;
}

// selectRange picks up everything between two points, in reading order.
//
// A passage is a range, not a list of clicks: from this note to that one,
// taking in the bars between. It stays on one staff, because a selection
// across staves is a different thing and a crescendo over it would mean
// something else again.
function selectRange(from, to) {
  const part = from.part;
  let a = from, b = to;
  if (b.measure < a.measure || (b.measure === a.measure && b.index < a.index)) {
    [a, b] = [b, a];
  }

  state.multi = [];
  for (const h of state.hits) {
    if (h.part !== part || h.measure < a.measure || h.measure > b.measure) continue;
    for (const el of h.elements || []) {
      if (h.measure === a.measure && el.index < a.index) continue;
      if (h.measure === b.measure && el.index > b.index) continue;
      // A range runs along one line of the staff. Taking in every
      // voice would pick up the held note under a run of quarters
      // because its index happens to fall between the two ends.
      if ((el.voice || 0) !== (a.voice || 0)) continue;
      state.multi.push({ part, measure: h.measure, index: el.index, voice: el.voice, ref: el.ref });
    }
  }
  state.multi = orderedSelection();
  const first = state.multi[0];
  if (first) {
    state.selection = {
      part, measure: first.measure, at: first.index + 1, step: 0, ref: first.ref,
    };
  }
  // Which end is pinned and which end moves, kept as they were asked for
  // rather than as they sort. Shift with an arrow carries on from the end
  // the selection was dragged to; without this it started again from the
  // first note, and the first shift-arrow after a selection shrank it to
  // two notes instead of growing it by one.
  state.anchor = { part, measure: from.measure, index: from.index };
  state.focus = { part, measure: to.measure, index: to.index };
  markSelection();
  status(state.multi.length === 1
    ? "1 selected"
    : `${state.multi.length} selected \u2014 bars ${barNumberOf(a.measure)}\u2013${barNumberOf(b.measure)}`);
}

// selectBudget is the most that can be picked up at once.
//
// Every command that works on a selection names each note in the query it
// sends, so a selection is a few bytes a note on the way to the server.
// Thousands is a working selection; a hundred thousand is a symphony, and
// nobody applies a staccato to a symphony.
const selectBudget = 5000;

// selectSpan picks up everything on one staff between two bars.
//
// One staff, because that is what a selection is here: a slur or a
// crescendo over notes on three staves at once means nothing anybody can
// draw, and the commands that take a selection are mostly those. Picking
// up a whole piece is not needed for the ones that do span staves —
// transposing with nothing picked up moves all of it.
function selectSpan(part, firstBar, lastBar, what) {
  const bars = state.hits.filter((h) => h.part === part);
  if (!bars.length) {
    status("There is nothing on that staff");
    return false;
  }
  const picked = [];
  for (const h of bars) {
    if (h.measure < firstBar || h.measure > lastBar) continue;
    for (const el of h.elements || []) {
      picked.push({ part, measure: h.measure, index: el.index, voice: el.voice, ref: el.ref });
    }
  }
  if (!picked.length) {
    status("There is nothing written in those bars");
    return false;
  }
  if (picked.length > selectBudget) {
    status(`That is ${picked.length} things; ${selectBudget} is the most ` +
      `that can be picked up at once`);
    return false;
  }

  state.multi = picked;
  state.multi = orderedSelection();
  const first = state.multi[0];
  const last = state.multi[state.multi.length - 1];
  state.selection = {
    part, measure: first.measure, at: first.index + 1, step: 0, ref: first.ref,
  };
  state.anchor = { part, measure: first.measure, index: first.index };
  state.focus = { part, measure: last.measure, index: last.index };
  markSelection();
  scrollSelectionIntoView();
  status(`${picked.length} picked up — ${what}`);
  return true;
}

// selectAll picks up the whole of the staff the cursor is on.
function selectAll() {
  const part = state.selection?.part ?? 0;
  const last = state.hits.reduce(
    (n, h) => (h.part === part ? Math.max(n, h.measure) : n), 0);
  const name = (state.info?.parts || [])[part]?.name;
  selectSpan(part, 0, last, name ? `every bar of the ${name}` : "every bar of the staff");
}

// selectRegionDialog asks for a stretch of bars by number.
//
// Dragging is the other way, and on a long piece it is the wrong way: to
// pick up bars 40 to 96 you have to find both ends and hold the mouse down
// over everything in between. Saying so in numbers is two fields.
async function selectRegionDialog() {
  const dlg = $("#region");
  const parts = state.info?.parts || [];
  const bars = state.hits.reduce((n, h) => Math.max(n, h.measure + 1), 0);

  const staff = $("#region-staff");
  staff.innerHTML = parts.map((p, i) =>
    `<option value="${i}">${escapeHTML(p.name || `Staff ${i + 1}`)}</option>`).join("");
  staff.value = String(state.selection?.part ?? 0);
  // Opening on what is already picked up, so the dialog is a way of
  // adjusting a selection as well as of making one.
  const from = $("#region-from"), to = $("#region-to");
  from.max = to.max = String(Math.max(1, bars));
  from.value = String(barNumberOf(state.selection?.measure ?? 0));
  to.value = String(Math.max(Number(from.value), barNumberOf(bars - 1)));

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
    from.focus();
    from.select();
  });
  if (answer !== "ok") {
    status("Ready");
    return;
  }

  // Back from the numbers on the page to the bars behind them. Within the
  // movement the cursor is in, which is what the numbers over the bars say
  // and what Go to bar reads them as.
  const part = Number(staff.value) || 0;
  const where = movementHere();
  let a = barIndexOf(Number(from.value), where);
  let b = barIndexOf(Number(to.value), where);
  if (b < a) [a, b] = [b, a];
  selectSpan(part, a, b, `bars ${barNumberOf(a)}–${barNumberOf(b)}`);
}

// selectDynamic picks up a dynamic marking.
//
// What is selected is the marking, not the note under it — so Backspace
// takes the ff away and leaves the music alone, which is what somebody who
// clicked the ff meant by pressing it.
function selectDynamic(d) {
  state.multi = [];
  state.anchor = state.focus = null;
  state.selection = {
    part: d.part, measure: d.measure, ref: d.ref,
    at: 0, step: 0, dynamic: d.name, plays: d.plays || null,
  };
  markSelection();
  // One written by hand says how it sounds, since the letters cannot.
  const sounds = d.plays ? ` (played as ${d.plays})` : "";
  status(`${d.name}${sounds} \u2014 press Backspace to take it away`);
}

// dynamicLevelOf guesses how loud a dynamic written by hand is played,
// from the last standard marking in it: "mp-f" is a swell to f, "p subito"
// is p. Nothing recognisable is nothing, and the dialog keeps what it had.
function dynamicLevelOf(text) {
  const known = ["pppp", "ppp", "pp", "p", "mp", "mf", "f", "ff", "fff", "ffff",
                 "sfz", "sf", "fp", "rfz", "niente", "n"];
  let found = "";
  for (const word of String(text).split(/[\s\-\/]+/)) {
    if (known.includes(word)) found = word === "n" ? "niente" : word;
  }
  return found;
}

// customDynamicDialog writes a dynamic the menu does not have.
//
// "mp-f" on the first note of a swell, "più f", "p subito": markings every
// score has and no menu can list. They are set in the dynamics font, as
// the others are, and because a player cannot read them the dialog asks
// how loud they sound. The music then plays as it should whatever is
// written over it.
async function customDynamicDialog() {
  if (!state.selection) {
    status("Click a note first");
    return;
  }
  const dlg = $("#dyntext");
  const text = $("#dyntext-text"), plays = $("#dyntext-plays");
  // Opening on the marking picked up, so a marking can be changed as well
  // as written.
  const sel = state.selection;
  const on = sel.dynamic
    ? (state.dynamics || []).find(
        (x) => x.part === sel.part && x.measure === sel.measure && x.ref === sel.ref)
    : null;
  text.value = on ? on.name : "";
  plays.value = (on && (on.plays || on.name)) || dynamicLevelOf(text.value) || "mf";
  // The level follows the words as they are typed, until it is chosen by
  // hand: typing "mp-f" offers f without being asked.
  let chosen = false;
  const follow = () => {
    if (chosen) return;
    const guess = dynamicLevelOf(text.value);
    if (guess) plays.value = guess;
  };
  const choose = () => { chosen = true; };
  text.addEventListener("input", follow);
  plays.addEventListener("change", choose);

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
    text.focus();
    text.select();
  });
  text.removeEventListener("input", follow);
  plays.removeEventListener("change", choose);
  if (answer !== "ok") {
    status("Ready");
    return;
  }
  const written = text.value.trim();
  if (!written) {
    status("Nothing was written");
    return;
  }
  await mark("dynamic", { dynamic: plays.value, text: written },
             `${written} \u2014 played as ${plays.value}`);
}

// selectChordSymbol picks up a chord written over the music.
//
// What is selected is the symbol, not the note under it: Backspace takes the
// chord away and leaves the music alone, and Enter opens it for changing
// with what is there already in the box. Which is what somebody who clicked
// a chord meant by either of them.
function selectChordSymbol(c) {
  state.multi = [];
  state.anchor = state.focus = null;
  // Which element in the bar holds it, because a bar can hold more than
  // one: "F7 Bb7" over two halves of a bar are two symbols, and changing
  // the second must not rewrite the first.
  let at = 1;
  const target = refTarget(c.ref);
  if (target) at = readSel(target).index + 1;

  state.selection = {
    part: c.part, measure: c.measure, ref: c.ref,
    at, step: 0, chordSymbol: c.name || c.frets || "chord",
  };
  markSelection();
  status(`${state.selection.chordSymbol} \u2014 press Enter to change it, ` +
         `Backspace to take it away`);
}

// selectArticulation picks up a mark written on a note.
//
// What is selected is the mark and not the note: Backspace takes the dot
// away and leaves the music, and the status line says which mark it is —
// which is also the answer to "what is this one called".
function selectArticulation(a) {
  state.multi = [];
  state.anchor = state.focus = null;
  let at = 1;
  const target = refTarget(a.ref);
  if (target) at = readSel(target).index + 1;

  state.selection = {
    part: a.part, measure: a.measure, ref: a.ref, at, step: 0, articulation: a,
  };
  markSelection();
  status(`${t(articulationLabel(a.mark))} \u2014 ` +
         `${a.above ? "over" : "under"} the note. Press Backspace to take ` +
         `it away, or Up and Down to move it over or under the note.`);
}

// articulationPicked says a mark on a note is what was clicked.
function articulationPicked() {
  return !!(state.selection?.articulation && !state.multi.length);
}

// moveArticulation puts a mark that was clicked over the note or under it:
// up puts it over, down under. The engraver's choice is a default — an
// accent goes on the side away from the stem — and a part written with its
// accents over the notes whatever the stems do is a choice the person
// copying it makes. Says whether there was a mark to move.
async function moveArticulation(steps) {
  if (!articulationPicked() || !steps) return false;
  const a = state.selection.articulation;
  const above = steps > 0;
  if (a.above === above) {
    status(`${t(articulationLabel(a.mark))} is already ${above ? "over" : "under"} the note`);
    return true;
  }
  const d = await mark("articulation",
    { articulation: a.mark, placement: above ? "above" : "below", ...pickedHead() },
    `${t(articulationLabel(a.mark))} moved ${above ? "over" : "under"} the note`);
  if (d) {
    a.above = above;
    markSelection();
  }
  return true;
}

// articulationLabel is what a mark is called in front of somebody, from the
// palette that writes it: one list of names, not two.
function articulationLabel(name) {
  for (const section of (typeof PALETTE === "undefined" ? [] : PALETTE)) {
    for (const item of section.items || []) {
      if (item.apply === "articulation" && item.value === name) return item.label;
    }
  }
  return name;
}

// selectMarker picks up a rehearsal mark.
//
// What is selected is the mark, so Backspace takes the letter away and
// leaves the bar, and Enter opens the window that names it.
function selectMarker(m) {
  state.multi = [];
  state.anchor = state.focus = null;
  state.selection = {
    part: 0, measure: m.measure, ref: null, at: 0, step: 0, marker: m,
  };
  markSelection();
  status(`Mark ${m.text} at bar ${barNumberOf(m.measure)} — press Enter to ` +
         `change it, Backspace to take it away`);
}

// selectSign picks up a sign or a direction written over a bar.
//
// What is selected is the sign and not the bar: Backspace takes it away
// and leaves the music alone.
function selectSign(s) {
  state.multi = [];
  state.anchor = state.focus = null;
  state.selection = {
    part: 0, measure: s.measure, ref: null, at: 0, step: 0, sign: s,
  };
  markSelection();
  status(`${s.text} at bar ${barNumberOf(s.measure)} — Backspace to take it away`);
}

// selectEnding picks up a volta bracket.
function selectEnding(v) {
  state.multi = [];
  state.anchor = state.focus = null;
  state.selection = {
    part: 0, measure: v.measure, ref: null, at: 0, step: 0, ending: v,
  };
  markSelection();
  const span = v.measure === v.to ? `bar ${barNumberOf(v.measure)}`
                                  : `bars ${barNumberOf(v.measure)}–${barNumberOf(v.to)}`;
  status(`Ending ${v.text} over ${span} — Enter to change the times, ` +
         "Backspace to take it away");
}

// selectTextMark picks up the words written on a note.
//
// What is selected is the words and not the note under them: Backspace takes
// them away and leaves the music, and Enter opens them for changing with
// what they say already in the box.
function selectTextMark(t) {
  state.multi = [];
  state.anchor = state.focus = null;
  let at = 1;
  // And which line of the staff the note is on. Words written on a note of
  // the second voice were picked up as though they were on the first: the
  // note at the same place in the first voice was asked to give up words
  // it did not have, it said it had, and "Page 4" stayed where it was.
  let voice = 0;
  const target = refTarget(t.ref);
  if (target) {
    const r = readSel(target);
    at = r.index + 1;
    voice = r.voice || 0;
  }

  state.selection = {
    part: t.part, measure: t.measure, ref: t.ref, voice,
    at, step: 0, textMark: t,
  };
  markSelection();
  status(`\u201c${t.text}\u201d \u2014 press Enter to change it, ` +
         `Backspace to take it away, the arrows to move it`);
}

// textPicked says words written on a note are what was clicked.
function textPicked() {
  return !!(state.selection?.textMark && !state.multi.length);
}

// textStep is how far one press of an arrow moves words, in staff spaces;
// with Shift it is a whole space.
const textStep = 0.25;

// moveTextMark moves the words that were clicked by dx and dy staff spaces,
// right and down. The engraver sets words by rule, beside their note and
// clear of the staff, and on a crowded page the rule puts an "l.h." against
// the noteheads it is about; the arrows are how it is moved somewhere
// clearer. The words stay picked up, so each press moves them on.
async function moveTextMark(dx, dy) {
  const t = state.selection?.textMark;
  if (!t) return;
  const p = new URLSearchParams({
    part: String(state.selection.part), measure: String(state.selection.measure),
    at: String(state.selection.at), index: String(t.index ?? 0),
    dx: String(dx), dy: String(dy),
  });
  withVoice(p, state.selection.voice);
  const target = refTarget(t.ref);
  if (target) p.set("sel", target);
  const res = await fetch("/api/textmove?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not move it: " + (await res.text()).trim());
    return;
  }
  await refreshScore();
  // Picked up again from where it is now drawn, so the outline follows it.
  const now = (state.textMarks || []).find(
    (x) => x.ref === t.ref && x.index === t.index);
  if (now && state.selection) state.selection.textMark = now;
  markSelection();
  status(`\u201c${t.text}\u201d moved \u2014 arrows move it on, ` +
         `Shift with an arrow a whole space`);
}

// selectTempo picks up a tempo marking.
//
// What is selected is the marking, so Backspace takes the change away and
// the bar carries on at whatever speed it had before it. The marking at bar
// one is the piece's own speed and is not a change: a piece has a speed
// whether or not anybody chose it, so that one can be selected and looked at
// but not removed.
function selectTempo(t) {
  state.multi = [];
  state.anchor = state.focus = null;
  state.selection = {
    part: 0, measure: t.measure, ref: null,
    at: 0, step: 0, tempo: t.measure,
  };
  markSelection();
  status(t.measure === 0
    ? `${t.label} — the speed the piece starts at`
    : `${t.label} at bar ${barNumberOf(t.measure)} — press Backspace to take it away`);
}

// selectHairpin picks up a swell.
function selectHairpin(h) {
  state.multi = [];
  state.anchor = state.focus = null;
  state.selection = {
    part: h.part, measure: h.measure, ref: h.from,
    at: 0, step: 0, hairpin: h,
  };
  markSelection();
  status(`${h.kind} \u2014 press Backspace to take it away`);
}

// selectArc picks up a tie or a slur.
//
// What is picked up is the curve, not the notes under it: Backspace takes
// the curve away and leaves the music alone. A tie on one notehead of a
// chord is one curve of several, and it is that one.
function selectArc(a) {
  state.multi = [];
  state.anchor = state.focus = null;
  state.selection = {
    part: a.part, measure: a.measure, ref: a.from,
    at: 0, step: 0, arc: a,
  };
  markSelection();
  status(`${a.kind === "tie" ? "Tie" : "Slur"} \u2014 press Backspace to take it away`);
}

// selectTremolo picks up the mark between two notes.
//
// What is picked up is the first of the two, because that is the note the
// mark is written on and the note every command that touches it names —
// taking it off either end takes off the whole of it. The box, though, goes
// round the beams, because the beams are what was clicked.
function selectTremolo(t) {
  state.multi = [];
  state.anchor = state.focus = null;
  state.selection = {
    part: t.part, measure: t.measure, ref: t.from,
    at: 0, step: 0, tremolo: t,
  };
  markSelection();
  const beams = t.beams === 1 ? "one beam" : `${t.beams} beams`;
  status(`Two-note tremolo, ${beams} \u2014 press Backspace to take it away`);
}

// selectTuplet picks up a group by its figure.
//
// Taking it off leaves the notes where they are: a run of twelve under a 12
// that turns out not to be a tuplet is still twelve notes, and the menu's
// "back to one note" — right for a group made out of one note — would throw
// eleven of them away.
function selectTuplet(t) {
  state.multi = [];
  state.anchor = state.focus = null;
  state.selection = {
    part: t.part, measure: t.measure, ref: t.from,
    at: 0, step: 0, tuplet: t,
  };
  markSelection();
  status(`${t.figure} in the time of the notes under it — ` +
    "press Backspace to take the grouping off and keep the notes");
}

// selectMeasure picks up a whole bar rather than a note in it.
//
// This is what a key or a meter needs: "from this bar on" is a thing you say
// about a bar, and there was no way to say it except by finding a note in the
// bar and selecting that instead.
function selectMeasure(part, measure, to) {
  state.multi = [];
  state.anchor = state.focus = null;
  const first = Math.min(measure, to ?? measure);
  const last = Math.max(measure, to ?? measure);
  // bar says the whole measure is what is picked up, not a place in it.
  // Copying needs to know: a bar has no ref of its own, and without this
  // "copy" found nothing selected and said so, which is the one thing
  // somebody who has just clicked a bar knows to be untrue.
  //
  // barTo is the last of a run of them, and the same bar where only one was
  // picked up — so everything that reads a bar selection reads a run of one
  // rather than having two cases to know about.
  state.selection = { part, measure: first, at: 0, step: 0, ref: null,
                      bar: true, barTo: last };
  // Where a run grows from. A plain click sets it; shift-clicking either
  // side of it takes in the bars between, which is how shift already
  // extends a selection of notes.
  if (to === undefined) state.barAnchor = { part, measure };
  markSelection();
  if (last > first) {
    const n = last - first + 1;
    status(`Bars ${barNumberOf(first)}\u2013${barNumberOf(last)} ` +
      `\u00b7 ${n} bars picked up`);
    return;
  }
  const hit = state.hits.find((h) => h.part === part && h.measure === first);
  const has = [];
  if (hit?.keyChange) has.push("a key change");
  if (hit?.timeChange) has.push("a meter change");
  if (hit?.repeat) has.push(hit.repeat === 1 ? "repeats the bar before"
                                            : `repeats the ${hit.repeat} bars before`);
  status(`Bar ${barNumberOf(first)}` +
    (has.length ? ` — ${has.join(" and ")} here` : "") +
    " · Shift-click another to take in the bars between, " +
    modKeyName() + "-click to add one");
}

// extendBars takes a bar selection on to another bar of the same staff,
// taking in every bar between it and the bar the selection began from. It
// reports whether there was a bar selection there to extend.
function extendBars(part, measure) {
  const anchor = state.barAnchor;
  if (!state.selection?.bar || !anchor || anchor.part !== part) return false;
  selectMeasure(part, anchor.measure, measure);
  return true;
}

// startBarsFrom picks up the bars from the one the selection is standing in
// — a note, a place in a bar — to measure, on the same staff, and reports
// whether there was a selection on that staff to start from. The bar it
// started from is where shift-clicking carries on from.
function startBarsFrom(part, measure) {
  const sel = state.selection;
  if (!sel || sel.bar || sel.part !== part ||
      sel.measure === undefined || sel.measure === null) return false;
  const from = sel.measure;
  selectMeasure(part, from, measure);
  state.barAnchor = { part, measure: from };
  return true;
}

// selectedBars is every bar a bar selection holds, as the staff it is on
// and the bar, staff by staff and in order along each.
//
// A run is two numbers, the first bar and the last, on one staff; a set
// made by adding bars one at a time is a list, may lie on several staves,
// and the bars between two of them are not in it. Everything that reads a
// bar selection reads it through this, so a copy of bars 1, 3 and 5 is
// three bars and not five.
function selectedBars(sel) {
  if (!sel || !sel.bar) return [];
  if (sel.bars) return sel.bars.map((b) => ({ part: b.part, measure: b.measure }));
  const out = [];
  for (let i = sel.measure; i <= (sel.barTo ?? sel.measure); i++) {
    out.push({ part: sel.part, measure: i });
  }
  return out;
}

// barRuns is a bar selection as runs of neighbouring bars on one staff,
// for the commands that take a first bar and a last.
function barRuns(sel) {
  const runs = [];
  for (const b of selectedBars(sel)) {
    const last = runs[runs.length - 1];
    if (last && b.part === last.part && b.measure === last.to + 1) last.to = b.measure;
    else runs.push({ part: b.part, from: b.measure, to: b.measure });
  }
  return runs;
}

// toggleMeasure adds a bar to the bars picked up, or takes it back out.
//
// Ctrl or Command with a click, the way files are added to a selection
// one at a time. Shift-click takes in every bar between two on one staff;
// this takes in the one bar, on whichever staff it is, so the bars of a
// passage that are wanted can be picked up without the ones that are not,
// and the bass can be picked up under its treble.
//
// What is in hand to begin with is the bars picked up by their bands, or
// the bar the cursor is standing in: standing in a bar with nothing picked
// up is being in that bar, and Copy already takes it as the bar. Starting
// afresh from it instead threw the bar away on the first click — "it
// removes my current selection and selects the next one". A note in hand
// is not a bar, and the click is the first bar of a new set.
function toggleMeasure(part, measure) {
  const sel = state.selection;
  let bars = selectedBars(sel);
  const standing = sel && !sel.bar && !state.multi.length &&
    (sel.ref === null || sel.ref === undefined) && !sel.hairpin && !sel.arc;
  if (!bars.length && standing) bars = [{ part: sel.part, measure: sel.measure }];
  if (!bars.length) {
    selectMeasure(part, measure);
    return;
  }
  const i = bars.findIndex((b) => b.part === part && b.measure === measure);
  if (i >= 0) bars.splice(i, 1);
  else bars.push({ part, measure });
  bars.sort((a, b) => a.part - b.part || a.measure - b.measure);
  if (!bars.length) {
    clearSelection();
    status(`Bar ${barNumberOf(measure)} put down`);
    return;
  }
  state.multi = [];
  state.anchor = state.focus = null;
  if (!sel.bar) state.barAnchor = { part: bars[0].part, measure: bars[0].measure };
  // part, measure and barTo still bound the set, for everything that only
  // needs to know where it starts — pasting over it, a key change from it
  // on. The top staff and the first bar, which is where a paste lands.
  const first = bars[0];
  state.selection = {
    part: first.part, measure: first.measure, at: 0, step: 0, ref: null,
    bar: true, barTo: Math.max(...bars.map((b) => b.measure)), bars,
  };
  markSelection();
  const staves = new Set(bars.map((b) => b.part)).size;
  const which = [...new Set(bars.map((b) => barNumberOf(b.measure)))].join(", ");
  const on = staves > 1 ? ` on ${staves} staves` : "";
  status(i >= 0
    ? `Bar ${barNumberOf(measure)} put down \u00b7 bars ${which}${on} picked up`
    : (bars.length === 1
        ? `Bar ${which} picked up`
        : `Bars ${which}${on} \u00b7 ${bars.length} bars picked up`));
}

// modKeyName is the key that adds to a selection, as it is read on this
// machine: Command on a Mac, Ctrl everywhere else.
function modKeyName() {
  return navigator.platform.startsWith("Mac") ? "\u2318" : "Ctrl";
}

// select picks up an existing element, so the next command acts on it.
function select(hit, el, step) {
  // This note is both ends of the selection until an arrow or a shift-click
  // moves one of them.
  state.anchor = { part: hit.part, measure: hit.measure, index: el.index, voice: el.voice };
  state.focus = null;
  state.multi = [];
  // Which notehead of a chord was clicked, so a tie or an accidental can be
  // put on that one rather than on all of them. Null means the element as a
  // whole, which is what a dragged selection always picks up.
  //
  // The nearest head within a step, which is the same reach that decides
  // whether the click was on a notehead or in the space above one. An exact
  // match asked for the middle quarter of a notehead: everywhere else on the
  // same head picked up the chord and then could not say which note of it
  // had been pointed at.
  let head = null;
  if (step !== undefined) {
    for (const st of el.steps || []) {
      if (Math.abs(st - step) > 1) continue;
      if (head === null || Math.abs(st - step) < Math.abs(head - step)) head = st;
    }
  }
  state.selection = {
    part: hit.part,
    measure: hit.measure,
    // The marking commands act on the element before the cursor, so the
    // cursor sits just after what is selected.
    at: el.index + 1,
    voice: el.voice,
    step: (el.steps && el.steps.length) ? el.steps[0] : 0,
    head,
    ref: el.ref,
    // Pointed at, so typing changes it rather than adding to it. Writing at
    // the cursor still writes; this is only ever set by picking something up.
    replace: true,
  };
  // The pen follows the music. Picking up a note of the second voice and
  // typing means writing in the second voice — there is nothing else it
  // could mean — and leaving the pen on whichever line it was last put
  // would write the next note into a different line from the one being
  // looked at.
  if ((el.voice || 0) !== state.voice) setVoice(el.voice || 0);
  markSelection();
  updateFingering();
  // Naming the notehead, because what the next accidental changes is one
  // note of the chord and the box round that head is easy to read as a
  // box round a small chord.
  const what = el.kind === "chord" && head !== null && (el.steps || []).length > 1
    ? "one notehead of chord" : el.kind;
  status(`Selected ${what} ${el.index + 1} of bar ${barNumberOf(hit.measure)}`);
}

function clearSelection() {
  state.selection = null;
  state.multi = [];
  state.anchor = state.focus = null;
  markSelection();
}


/* ---------- the paper ---------- */

/*
 * Page setup.
 *
 * Not only how the score comes out of the printer. The paper decides how
 * wide a system may be, and the engraver has to be told that before it
 * lays anything out — so a score set up for A3 on its side is a different
 * engraving from the same music on A4 upright, with different bars on
 * different lines. That is why this is kept with the score and not asked
 * at every print.
 */

async function pageSetupDialog() {
  const dlg = $("#pagesetup");
  const now = await (await fetch("/api/pagesetup")).json();

  // On a part, whose paper it is and whether it has its own. Following the
  // score, its fields show the score's paper stood upright and are greyed:
  // ticking the box is how it is given paper of its own, starting there.
  const part = now.of !== undefined;
  $("#ps-intro").hidden = part;
  $("#ps-part-intro").hidden = !part;
  $("#ps-own-row").hidden = !part;
  $("#ps-part-name").textContent = now.of || "";
  const own = $("#ps-own");
  own.checked = !part || !!now.own;
  const ownChanged = () => { $("#ps-paperset").disabled = !own.checked; };
  own.onchange = ownChanged;
  ownChanged();

  const papers = $("#ps-paper");
  papers.innerHTML = now.papers
    .map((p) => `<option value="${escapeHTML(p.name)}">${escapeHTML(p.label)}</option>`)
    .join("");
  papers.value = now.paper;
  $$('#pagesetup-form input[name="ps-orient"]').forEach((r) => {
    r.checked = (r.value === "landscape") === !!now.landscape;
  });
  $("#ps-width").value = String(Math.round(now.width));
  $("#ps-height").value = String(Math.round(now.height));
  $("#ps-top").value = String(now.marginTop);
  $("#ps-bottom").value = String(now.marginBottom);
  $("#ps-left").value = String(now.marginLeft);
  $("#ps-right").value = String(now.marginRight);
  // A size the list does not offer — set by a script, or by a later
  // version — is added to it rather than silently becoming something else.
  const space = $("#ps-space");
  if (![...space.options].some((o) => Number(o.value) === Number(now.space))) {
    space.add(new Option(now.space + " pt", String(now.space)));
  }
  space.value = String(now.space);

  // The layout: the engraver's own settings for whatever is on the screen,
  // read and written through the same endpoint as the Engraving window, so
  // the two never disagree. A box shows a number only where this score
  // has said one; otherwise it is empty, with what gscore would do as the
  // hint inside it.
  const layout = await readLayout();
  const layoutBox = { barsPerLine: "#ps-bars", staffGap: "#ps-staffgap",
    systemGap: "#ps-systemgap", leftRoom: "#ps-leftroom" };
  for (const [name, sel] of Object.entries(layoutBox)) {
    const k = layout.knobs[name];
    const box = $(sel);
    box.value = k && k.set && !(name === "barsPerLine" && !k.value)
      ? String(k.value) : "";
    if (name !== "barsPerLine") box.placeholder = k ? String(k.default) : "";
    else box.placeholder = k && k.default ? String(k.default) : t("any");
  }
  $("#ps-layout-head").textContent = layout.of
    ? `${t("Layout of the part")} ${layout.of}` : t("Layout");

  // What is left to print on, worked out as the fields are typed in. The
  // number that matters is the width: it is what a system has to fit into,
  // and margins that leave forty millimetres are margins nobody meant.
  const showRoom = () => {
    const custom = papers.value === "custom";
    $("#ps-custom").hidden = !custom;
    let w, h;
    if (custom) {
      w = Number($("#ps-width").value) || 0;
      h = Number($("#ps-height").value) || 0;
    } else {
      const p = now.papers.find((x) => x.name === papers.value);
      w = p ? p.width : 0;
      h = p ? p.height : 0;
    }
    const sideways = $$('#pagesetup-form input[name="ps-orient"]')
      .find((r) => r.checked)?.value === "landscape";
    if (sideways && w < h) [w, h] = [h, w];
    const across = w - (Number($("#ps-left").value) || 0) -
      (Number($("#ps-right").value) || 0);
    const down = h - (Number($("#ps-top").value) || 0) -
      (Number($("#ps-bottom").value) || 0);
    $("#ps-room").textContent = across > 0 && down > 0
      ? `${Math.round(across)} × ${Math.round(down)} mm to print on.`
      : "Those margins leave no room for any music.";
  };
  papers.oninput = showRoom;
  $$("#pagesetup-form input").forEach((i) => { i.oninput = showRoom; });
  showRoom();

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  if (answer === "cancel" || answer === "") {
    status("Ready");
    return;
  }
  // A part told to follow the score again: its own paper goes, and the
  // layout below is still its own to set.
  const following = part && !own.checked;
  if (answer === "reset" || following) {
    const res = await fetch("/api/pagesetup?reset=1", { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not change the paper: " + (await res.text()).trim());
      return;
    }
  }
  if (answer === "reset") {
    // Every box in the window goes back, the layout with the paper.
    const back = new URLSearchParams();
    for (const name of Object.keys(layoutBox)) back.set(name, "");
    await fetch("/api/engraving?" + back, { method: "POST" });
    await refreshScore();
    status(part ? t("The part follows the score again") : "Back to the default paper");
    return;
  }
  if (!following) {
    const p = new URLSearchParams({
      paper: papers.value,
      landscape: $$('#pagesetup-form input[name="ps-orient"]')
        .find((r) => r.checked)?.value === "landscape" ? "1" : "0",
      marginTop: $("#ps-top").value,
      marginBottom: $("#ps-bottom").value,
      marginLeft: $("#ps-left").value,
      marginRight: $("#ps-right").value,
      space: $("#ps-space").value,
    });
    if (papers.value === "custom") {
      p.set("width", $("#ps-width").value);
      p.set("height", $("#ps-height").value);
    }
    const res = await fetch("/api/pagesetup?" + p, { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not change the paper: " + (await res.text()).trim());
      return;
    }
  }

  // An empty box, or no limit on the bars, is "let gscore choose": sent
  // empty, which takes this score's own answer away.
  const l = new URLSearchParams();
  for (const [name, sel] of Object.entries(layoutBox)) {
    const v = $(sel).value.trim();
    l.set(name, name === "barsPerLine" && Number(v) <= 0 ? "" : v);
  }
  const lres = await fetch("/api/engraving?" + l, { method: "POST" });
  await refreshScore();
  if (!lres.ok) {
    tellRefusal("Could not change the layout: " + (await lres.text()).trim());
    return;
  }
  const d = await (await fetch("/api/pagesetup")).json();
  const size = `${Math.round(d.width)} × ${Math.round(d.height)} mm`;
  status(following ? `${t("The part follows the score")}: ${size}` : size);
}

// readLayout is the engraver's settings for what is on the screen, by name,
// with the part they belong to where a part is showing.
// spacePagesDialog spaces the systems of the printed pages evenly: so many
// to a page, and spread down to the bottom margin. The pages are the ones
// the PDF prints, of the score or of the part on the screen. See
// pagespace.go.
async function spacePagesDialog() {
  if (state.mode === "strip") {
    status("The continuous strip has no pages: switch to Paginated");
    return;
  }
  const res = await fetch("/api/pages").catch(() => null);
  if (!res || !res.ok) {
    tellRefusal("Could not read the printed pages");
    return;
  }
  const now = await res.json();
  const pages = now.pages || [];
  if (!pages.length) {
    status("There is nothing written yet");
    return;
  }
  const dlg = $("#spacepages");
  const n = pages.length;
  $("#spacepages-of").textContent = (now.of
    ? t("The printed pages of the part {part}: {n}.")
    : t("The printed pages of the score: {n}."))
    .replace("{part}", now.of).replace("{n}", String(n));
  // The page the selection is on, which is the one most likely meant.
  const bar = state.selection?.measure ?? 0;
  const here = pages.find((p) => bar >= p.first && bar <= p.last) || pages[0];
  for (const id of ["#spacepages-page", "#spacepages-from", "#spacepages-to"]) {
    $(id).max = String(n);
  }
  $("#spacepages-page").value = String(here.number);
  $("#spacepages-from").value = String(here.number);
  $("#spacepages-to").value = String(n);
  const rule = here.rule || {};
  if (rule.Systems) $("#spacepages-n").value = String(rule.Systems);
  if (rule.Spread) $("#spacepages-full").value = String(Math.round((rule.Full || 0) * 100));
  // The margins: the page's own where its rule gives it some, and left
  // empty for the paper's, which the empty box shows.
  const paper = await fetch("/api/pagesetup").then((r) => r.ok ? r.json() : {}).catch(() => ({}));
  const mm = (v) => String(Math.round((v || 0) * 10) / 10);
  for (const [box, own, its] of [["#spacepages-top", rule.MarginTop, paper.marginTop],
    ["#spacepages-bottom", rule.MarginBottom, paper.marginBottom]]) {
    $(box).value = own ? mm(own) : "";
    $(box).placeholder = its ? mm(its) : "";
  }
  $("#spacepages-paper").textContent = t("Empty: the paper's own, {top} mm and {bottom} mm. Only the top and the bottom: the sides are the paper's, in Page setup.")
    .replace("{top}", mm(paper.marginTop)).replace("{bottom}", mm(paper.marginBottom));
  // A number typed in picks the choice it belongs to.
  for (const [box, value] of [["#spacepages-page", "one"], ["#spacepages-from", "range"],
    ["#spacepages-to", "range"]]) {
    $(box).onfocus = () => { $(`[name="spacepages-range"][value="${value}"]`).checked = true; };
  }
  $("#spacepages-n").onfocus = () => { $('[name="spacepages-systems"][value="n"]').checked = true; };

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.returnValue = "";
    dlg.showModal();
  });
  if (answer !== "ok" && answer !== "clear") {
    status("Ready");
    return;
  }
  const p = new URLSearchParams();
  const range = $('[name="spacepages-range"]:checked').value;
  if (range === "one") {
    p.set("from", $("#spacepages-page").value);
    p.set("to", $("#spacepages-page").value);
  } else if (range === "range") {
    p.set("from", $("#spacepages-from").value);
    p.set("to", $("#spacepages-to").value);
  }
  if (answer === "clear") {
    p.set("clear", "1");
  } else {
    const systems = $('[name="spacepages-systems"]:checked').value;
    p.set("systems", systems === "n" ? $("#spacepages-n").value : systems);
    // Not spread at all is spread only where the page is more than full,
    // which none is.
    p.set("full", $("#spacepages-spread").checked ? $("#spacepages-full").value : "100");
    // An empty box is the paper's margin, which is nought to the rule.
    p.set("marginTop", $("#spacepages-top").value.trim() || "0");
    p.set("marginBottom", $("#spacepages-bottom").value.trim() || "0");
  }
  const set = await fetch("/api/pages?" + p, { method: "POST" });
  if (!set.ok) {
    tellRefusal(t("Could not space them: ") + (await set.text()).trim());
    return;
  }
  const after = (await set.json()).pages || [];
  await refreshScore();
  status(answer === "clear"
    ? t("The pages are back as they fall")
    : t("Spaced: the document is now {n} pages").replace("{n}", String(after.length)));
}

async function readLayout() {
  const res = await fetch("/api/engraving").catch(() => null);
  const d = res && res.ok ? await res.json() : { knobs: [] };
  const knobs = {};
  for (const k of d.knobs || []) knobs[k.name] = k;
  return { knobs, of: d.of || "" };
}
