/*
 * app-analysis.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The analysis windows: harmonics, range, keys, shape, voice leading, spacing, rhythm, melody.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- harmonics ---------- */

// What is sounding at one moment, and whether its partials agree.
//
// Not a picture of the loudspeaker. A spectrum taken off the audio shows the
// soundfont — its samples, its filters, its reverb — and gives a different
// answer for the same chord played on another instrument. The question a
// composer is asking when they ask whether a chord works is about the notes:
// every one of them carries a series of partials, and whether the chord is
// smooth or rough depends on whether those partials land on each other,
// stand clear, or land close enough to beat. All of that is arithmetic on
// the written pitches, so it answers before you press play and answers the
// same way every time.

// harmColours are the colours the notes are told apart by, which also tint
// the partials belonging to each. Chosen to stay distinct for the most
// common kinds of colour blindness, since the whole panel is read by colour.
const harmColours = ["#2f6fb3", "#d1702f", "#3f8f5a", "#9a4fa3", "#b03a4a", "#7a6a3a"];

// state.harm is what the panel is showing and whether it is open.
state.harm = { open: false, at: 0, following: false };

// harmAsked is when the panel last asked, so that playing does not ask sixty
// times a second for an answer that changes when the notes do.
let harmAsked = 0;

async function openHarmonics() {
  const dlg = $("#harmonics");
  if (!dlg) return;
  state.harm.open = true;
  if (!dlg.open) dlg.showModal();
  dlg.addEventListener("close", () => { state.harm.open = false; }, { once: true });
  await refreshHarmonics();
}

// refreshHarmonics asks the core what is sounding and draws the answer.
//
// The moment is named by the note that is picked up rather than by a time:
// the editor knows which notehead that is and nothing about the clock, and
// the core has the timeline. While the music is playing the time wins,
// because then the moment is wherever the cursor has got to.
async function refreshHarmonics() {
  if (!state.harm.open) return;
  const p = new URLSearchParams();
  if (state.harm.following) {
    p.set("at", String(state.harm.at));
  } else if (state.selection?.ref) {
    p.set("ref", String(state.selection.ref));
  } else if (state.selection) {
    p.set("measure", String(state.selection.measure));
  } else {
    p.set("at", "0");
  }

  let d;
  try {
    const res = await fetch("/api/harmonics?" + p.toString());
    if (!res.ok) return;
    d = await res.json();
  } catch (_) {
    return; // the panel is a reader, not an editor: a failed read is nothing
  }
  drawHarmonics(d);
}

// uprightSigns is a note's name as markup, with its sharp or flat stood
// upright where the name is slanted.
//
// The names are set in italics and the system's text face has no italic
// sharp: asked for one, a browser goes looking through other fonts and
// some of them come back with something else entirely — a block of lines
// where the sign should be. Upright, the sign is the one the face has.
function uprightSigns(name) {
  return escapeHTML(name).replace(/[\u266d-\u266f]/g, (sign) => `<span class="sign">${sign}</span>`);
}

// staffName is what a staff is called, by the number the analysis gives it.
function staffName(staves, part) {
  return (staves || [])[part] || `Staff ${(part || 0) + 1}`;
}

// harmStaves is every staff the sounding notes are on, in the order they
// are listed and without repeats.
function harmStaves(d) {
  const staves = d.staves || [];
  const out = [];
  for (const n of d.notes || []) {
    const name = staffName(staves, n.part);
    if (!out.includes(name)) out.push(name);
  }
  return out;
}

function drawHarmonics(d) {
  const words = $("#harm-words");
  const number = $("#harm-number");
  const fill = $("#harm-fill");
  if (words) words.textContent = d.verdict || "";
  if (number) number.textContent = (d.roughness || 0).toFixed(2);
  if (fill) {
    // The bar runs to one semitone's worth of roughness, which is where the
    // words stop being about a chord and start being about two notes
    // arguing. Past that it is full.
    fill.style.width = Math.min(100, (d.roughness || 0) * 100) + "%";
  }

  // The head says what is being read and when, and stays one line so that
  // the window does not move while the selection does.
  const staff = $("#harm-staff");
  if (staff) {
    const line = harmStaves(d).join(" · ");
    staff.textContent = line
      ? `${line} — at ${(d.at || 0).toFixed(2)}s`
      : `Nothing sounding at ${(d.at || 0).toFixed(2)}s`;
    // The whole of it, for a head too narrow to show the whole of it.
    staff.title = staff.textContent;
  }

  const where = $("#harm-where");
  if (where) {
    // Which staff each note is on, where the chord is spread over more than
    // one of them. On a single staff the head has already said so, and
    // repeating it beside every note would be noise.
    const staves = d.staves || [];
    const spread = harmStaves(d).length > 1;
    const names = (d.notes || []).map((n, i) => {
      const colour = harmColours[i % harmColours.length];
      const on = spread
        ? ` <span class="harm-on">(${escapeHTML(staffName(staves, n.part))})</span>`
        : "";
      return `<em style="color:${colour}">${uprightSigns(n.name)}</em>${on}`;
    });
    where.innerHTML = names.length ? names.join(" ") : "Nothing is sounding there.";
  }

  drawChord(d);
  drawSpectrum(d);
  drawIntervals(d);
}

// drawChord says what the chord is called and what it is doing.
//
// Two different claims. The name is a fact about the notes: A, C♯ and E with
// E at the bottom is A major in second inversion whatever else is going on.
// The numeral is a fact about the notes and the key together — in E that is
// IV, and in A it is the tonic — and it is the one that says what the chord
// is *for*, which is the question somebody trying to understand a piece is
// actually asking.
//
// The key is read from the phrase around the chord rather than from the key
// signature, so it follows the music where it goes. How clear that reading
// is comes back with it, and a reading that is not clear says so: a bare
// fifth is in a dozen keys at once and claiming one of them would be a
// guess told in the voice of a fact.
function drawChord(d) {
  const box = $("#harm-chord");
  if (!box) return;
  const c = d.chord;
  if (!c || !c.named) {
    box.innerHTML = "";
    return;
  }
  const clear = (d.keyFit?.margin ?? 0) >= 0.15;
  const where = d.keyName
    ? `<span class="harm-in-key">in ${escapeHTML(d.keyName)}` +
      `${clear ? "" : ", though the key is not settled here"}</span>`
    : "";
  const numeral = d.numeral && clear
    ? `<span class="harm-numeral">${escapeHTML(d.numeral)}</span>` : "";
  const what = d.function && clear ? ` · ${escapeHTML(d.function)}` : "";
  box.innerHTML = numeral +
    `<span class="harm-chord-name">${escapeHTML(c.name)}${what}</span> ${where}`;

  // And whether it will speak down there. The roughness bar below says how
  // rough the chord is; this is the orchestrator's version of the same
  // thing about the bottom of it, where a chord turns to mud first.
  const thin = $("#harm-thick");
  if (thin) {
    thin.textContent = d.thick ? d.thick.text : "";
    thin.hidden = !d.thick;
  }
}

// drawSpectrum draws every partial as a line on a log frequency axis.
//
// Logarithmic because that is how pitch works: an octave is a doubling
// wherever it falls, so on a log axis every octave is the same width and the
// partials of a note are evenly spread rather than crowded at the bottom.
// The lines are drawn tallest first so a quiet partial is never hidden
// behind a loud one at the same place — which is exactly where the
// interesting ones are.
function drawSpectrum(d) {
  const box = $("#harm-spectrum");
  if (!box) return;
  const partials = d.partials || [];
  if (!partials.length) {
    box.innerHTML = `<p class="small">Nothing is sounding there.</p>`;
    return;
  }

  const W = 560, H = 150, pad = 22;
  const lo = Math.log2(Math.min(...partials.map((p) => p.freq)) * 0.9);
  const hi = Math.log2(Math.max(...partials.map((p) => p.freq)) * 1.1);
  const x = (f) => pad + (Math.log2(f) - lo) / (hi - lo) * (W - pad * 2);
  const y = (a) => H - pad - a * (H - pad * 2);

  const parts = [];
  // The octave gridlines, so the eye has something to measure against.
  for (let f = 27.5; f < 20000; f *= 2) {
    if (Math.log2(f) < lo || Math.log2(f) > hi) continue;
    parts.push(`<line class="harm-grid" x1="${x(f).toFixed(1)}" y1="${pad - 6}" ` +
      `x2="${x(f).toFixed(1)}" y2="${H - pad}"/>`);
    parts.push(`<text class="harm-tick" x="${x(f).toFixed(1)}" y="${H - pad + 11}">` +
      `${f < 1000 ? Math.round(f) : (f / 1000).toFixed(1) + "k"}</text>`);
  }

  for (const p of [...partials].sort((a, b) => b.amp - a.amp)) {
    const colour = harmColours[p.note % harmColours.length];
    parts.push(`<line class="harm-partial" stroke="${colour}" ` +
      `x1="${x(p.freq).toFixed(1)}" y1="${(H - pad).toFixed(1)}" ` +
      `x2="${x(p.freq).toFixed(1)}" y2="${y(p.amp).toFixed(1)}"/>`);
  }

  // Where two notes' partials meet, which is what consonance is made of.
  for (const c of d.coincident || []) {
    parts.push(`<circle class="harm-meet" cx="${x(c.freq).toFixed(1)}" ` +
      `cy="${(pad - 4).toFixed(1)}" r="3"/>`);
  }

  box.innerHTML = `<svg viewBox="0 0 ${W} ${H}" class="harm-svg" ` +
    `role="img" aria-label="The partials of the sounding notes">${parts.join("")}</svg>`;

  const legend = $("#harm-legend");
  if (legend) {
    const met = (d.coincident || []).length;
    legend.textContent = met === 0
      ? "No partials meet: nothing is reinforcing anything."
      : met === 1
        ? "One pair of partials meets (circled)."
        : `${met} pairs of partials meet (circled).`;
  }
}

// drawIntervals lists what is between each pair of notes, and how far equal
// temperament has moved it from the ratio it is named after.
function drawIntervals(d) {
  const table = $("#harm-intervals");
  if (!table) return;
  const rows = d.intervals || [];
  if (!rows.length) {
    table.innerHTML = "";
    return;
  }
  const name = (i) => {
    const n = (d.notes || [])[i];
    const colour = harmColours[i % harmColours.length];
    return `<span style="color:${colour}">${n ? n.name : "?"}</span>`;
  };
  table.innerHTML =
    `<tr><th>Notes</th><th>Interval</th><th>Just</th><th>Tempered by</th></tr>` +
    rows.map((iv) => {
      // Two cents is nothing; fifteen is a third on a piano, and audible as
      // a slow beat. Saying which is which is the point of the column.
      const off = Math.abs(iv.cents) < 5 ? "harm-near" : "harm-far";
      return `<tr><td>${name(iv.a)}–${name(iv.b)}</td><td>${iv.name}</td>` +
        `<td>${iv.ratio}</td>` +
        `<td class="${off}">${iv.cents >= 0 ? "+" : ""}${iv.cents.toFixed(1)}¢</td></tr>`;
    }).join("");
}

/* ---------- how far each staff reaches ---------- */

// The one check a composer cannot do for themselves.
//
// Everything else about a part can be heard by reading it: whether the tune
// is any good, whether the rhythm sits, whether the harmony moves. Whether a
// horn can play a written passage cannot — it depends on the horn and not on
// the music, and somebody who does not play one has no way of knowing and no
// way of finding out except by asking a player.
//
// Two different kinds of answer come back and the panel keeps them apart. A
// note outside the instrument altogether is a fact: it will not be played.
// A part sitting above the comfortable stretch is a judgement: the top of a
// trumpet part is where the piece arrives, and that is the point of it.
// Running the two together would make the facts arguable and the judgements
// binding, and both of those are worse than saying nothing.

// The lowest and highest notes a piano has, which every staff's strip is
// drawn against so that two staves can be compared by looking at them.
const rangeLowest = 21;
const rangeHighest = 108;

// practiceScales asks which instrument, and has a sheet of scales made for
// it from the chord symbols of this score: each chord once, its scale under
// it as that instrument reads it. The sheet is a score of its own, in a tab
// of its own. See practice.go.
async function practiceScales() {
  const parts = state.info?.parts || [];
  // The staves of this score first — the player's own is usually among
  // them, already in its key — and then every instrument there is.
  const options = parts
    .map((p, i) => ({ p, i }))
    .filter(({ p }) => p.clef !== "percussion" && !p.tab)
    .map(({ p, i }) => ({
      value: "part:" + i,
      label: (p.name || t("Staff") + " " + (i + 1)) +
        (p.instrument && p.instrument !== p.name && !/^program \d+$/.test(p.instrument)
          ? " — " + p.instrument : ""),
      group: t("Staves of this score"),
    }));
  const seen = new Set();
  for (const o of await instrumentOptions()) {
    const sound = o.value.split("/")[0];
    if (seen.has(sound)) continue;
    seen.add(sound);
    options.push({ value: "sound:" + sound, label: o.label, group: o.group });
  }
  const mine = state.selection ? "part:" + state.selection.part : (options[0] || {}).value;
  const answer = await ask({
    title: t("Scales to practise"),
    label: t("Written for"),
    options,
    search: true,
    value: options.some((o) => o.value === mine) ? mine : (options[0] || {}).value,
    note: t("One scale for each chord symbol of the score, written as this instrument reads it, on a sheet of its own."),
  });
  if (answer === null || !answer) return;
  const [kind, which] = [answer.slice(0, answer.indexOf(":")), answer.slice(answer.indexOf(":") + 1)];
  const q = new URLSearchParams(kind === "part" ? { part: which } : { sound: which });
  const res = await fetch("/api/practice?" + q.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not make the sheet: " + (await res.text()).trim());
    return;
  }
  const d = await res.json();
  const left = (d.skipped || []).length
    ? " · " + t("no scale for") + " " + d.skipped.join(", ") : "";
  status(`${t("Scales written for")} ${d.chords} ${d.chords === 1 ? t("chord") : t("chords")}${left}`);
  // A tab for it, brought to the front; where there are no tabs — a
  // window of its own — it is a score the server has open, and says so.
  if (tabsHost && tabsHost.show) await tabsHost.show(d.session);
  else if (d.session) window.open("?session=" + encodeURIComponent(d.session), "_blank");
}

async function openRange() {
  const dlg = $("#range");
  if (!dlg) return;
  if (!dlg.open) dlg.showModal();
  await refreshRange();
}

async function refreshRange() {
  const box = $("#range-body");
  if (!box) return;
  let d;
  try {
    const res = await fetch("/api/reach");
    if (!res.ok) return;
    d = await res.json();
  } catch (_) {
    return; // a reader, not an editor: a failed read is nothing
  }
  drawRange(d);
}

function drawRange(d) {
  const box = $("#range-body");
  if (!box) return;
  const parts = d.parts || [];
  if (!parts.length) {
    box.innerHTML = `<p class="small">There is nothing written yet.</p>`;
    return;
  }
  box.innerHTML = parts.map(rangeStaff).join("");

  const where = $("#range-where");
  if (where) {
    const found = parts.reduce((n, p) => n + (p.findings || []).length, 0);
    where.textContent = found === 0
      ? `${parts.length} ${parts.length === 1 ? "staff" : "staves"}, nothing out of reach`
      : `${found} thing${found === 1 ? "" : "s"} to look at`;
  }
}

// rangeStaff is one staff's row: what it covers, drawn, and anything worth
// saying about it.
function rangeStaff(p) {
  const head =
    `<div class="range-name"><b>${escapeHTML(p.name || "Staff " + (p.part + 1))}</b>` +
    `<span class="range-inst">${escapeHTML(p.instrument || "")}</span></div>`;

  if (p.percussion) {
    return `<div class="range-staff">${head}` +
      `<div class="range-quiet">Percussion — its lines are places on a kit ` +
      `rather than pitches, so there is no range to ask about.</div></div>`;
  }
  if (!p.notes) {
    return `<div class="range-staff">${head}` +
      `<div class="range-quiet">Nothing written on it.</div></div>`;
  }

  const says =
    `${escapeHTML(p.lowest.name)} to ${escapeHTML(p.highest.name)}` +
    (p.tessitura ? `, sitting ${escapeHTML(midiName(p, p.tessitura.low))}` +
      `–${escapeHTML(midiName(p, p.tessitura.high))}` : "");

  return `<div class="range-staff">${head}${rangeStrip(p)}` +
    `<div class="range-says">${says}</div>${rangeFindings(p)}</div>`;
}

// midiName names a pitch the panel only has a number for. The two ends of
// the part arrive named; the tessitura is a number because it is worked out
// rather than read off a note.
function midiName(p, midi) {
  if (midi === p.lowest?.midi) return p.lowest.name;
  if (midi === p.highest?.midi) return p.highest.name;
  const names = ["C", "C♯", "D", "E♭", "E", "F", "F♯", "G", "A♭", "A", "B♭", "B"];
  return names[((midi % 12) + 12) % 12] + (Math.floor(midi / 12) - 1);
}

// rangeStrip draws the staff against its instrument: the whole keyboard as
// the ruler, the instrument's range as the track, the comfortable stretch
// lighter inside it, and what is written as a bar across it.
function rangeStrip(p) {
  const W = 300, H = 20;
  const x = (midi) => {
    const t = (midi - rangeLowest) / (rangeHighest - rangeLowest);
    return Math.max(0, Math.min(1, t)) * W;
  };
  const parts = [];
  // Every octave C, so the eye has something to measure against.
  for (let m = 24; m <= rangeHighest; m += 12) {
    parts.push(`<line class="range-grid" x1="${x(m).toFixed(1)}" y1="2" ` +
      `x2="${x(m).toFixed(1)}" y2="${H - 2}" stroke="currentColor" ` +
      `stroke-opacity=".12"/>`);
  }
  if (p.playable) {
    parts.push(`<rect x="${x(p.playable.low).toFixed(1)}" y="7" ` +
      `width="${(x(p.playable.high) - x(p.playable.low)).toFixed(1)}" height="6" ` +
      `rx="3" fill="currentColor" fill-opacity=".12"/>`);
  }
  if (p.easy) {
    parts.push(`<rect x="${x(p.easy.low).toFixed(1)}" y="7" ` +
      `width="${(x(p.easy.high) - x(p.easy.low)).toFixed(1)}" height="6" ` +
      `rx="3" fill="currentColor" fill-opacity=".16"/>`);
  }
  // What is written: the whole span as a line, the tessitura solid.
  parts.push(`<line x1="${x(p.lowest.midi).toFixed(1)}" y1="10" ` +
    `x2="${x(p.highest.midi).toFixed(1)}" y2="10" stroke="currentColor" ` +
    `stroke-width="1.5"/>`);
  if (p.tessitura) {
    parts.push(`<rect x="${x(p.tessitura.low).toFixed(1)}" y="6" ` +
      `width="${Math.max(2, x(p.tessitura.high) - x(p.tessitura.low)).toFixed(1)}" ` +
      `height="8" rx="2" class="range-tessitura"/>`);
  }
  // The two ends, so the extremes are not lost in the band.
  for (const end of [p.lowest, p.highest]) {
    parts.push(`<line x1="${x(end.midi).toFixed(1)}" y1="4" ` +
      `x2="${x(end.midi).toFixed(1)}" y2="16" stroke="currentColor" stroke-width="1.5"/>`);
  }
  return `<svg class="range-strip" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" ` +
    `role="img" aria-label="Where this staff sits in its instrument's range">` +
    parts.join("") + `</svg>`;
}

function rangeFindings(p) {
  const list = p.findings || [];
  if (!list.length) return "";
  return `<ul class="range-findings">` + list.map((f) => {
    const kind = f.severity === "impossible" ? "range-impossible" : "range-strain";
    const mark = f.severity === "impossible" ? "cannot be played" : "worth a look";
    const bars = f.fromBar === f.toBar
      ? `bar ${barNumberOf(f.fromBar)}`
      : `bars ${barNumberOf(f.fromBar)}–${barNumberOf(f.toBar)}`;
    return `<li class="${kind}"><span class="mark">${mark}</span> — ` +
      `<button type="button" class="range-go" data-part="${p.part}" ` +
      `data-bar="${f.worst?.bar ?? f.fromBar}">${escapeHTML(f.text)} ` +
      `<span class="where">(${bars})</span></button></li>`;
  }).join("") + `</ul>`;
}

// Clicking a finding goes to the bar it is about, on the staff it is about.
function setupRangeClicks() {
  const box = $("#range-body");
  if (!box) return;
  box.addEventListener("click", async (e) => {
    const go = e.target.closest ? e.target.closest(".range-go") : null;
    if (!go) return;
    const dlg = $("#range");
    if (dlg?.open) dlg.close();
    await goToMeasure(Number(go.dataset.bar), Number(go.dataset.part));
  });
}

/* ---------- where the music goes ---------- */

// The key the music is in, through the piece.
//
// Not what the key signature says. A signature is written once and stands
// until somebody writes another one; the music moves through keys inside it
// all the time, and where it moves is most of what there is to understand
// about a piece. The development of a sonata is the signature of the
// exposition and almost none of its keys.
//
// Read from how long each of the twelve notes sounds over the phrase around
// each bar, against profiles of how long each degree sounds in music known
// to be in a key. The method is Krumhansl and Schmuckler's and it is
// arithmetic on the written notes, so it answers before anything is played.

async function openKeyMap() {
  const dlg = $("#keymap");
  if (!dlg) return;
  if (!dlg.open) dlg.showModal();
  await refreshKeyMap();
}

async function refreshKeyMap() {
  let d;
  try {
    const res = await fetch("/api/keys");
    if (!res.ok) return;
    d = await res.json();
  } catch (_) {
    return; // a reader, not an editor
  }
  drawKeyMap(d);
}

// keyColour puts related keys next to each other in colour, by where the
// tonic falls on the circle of fifths rather than where it falls on the
// keyboard. A move to the dominant is then a small step of hue and a move to
// the far side of the circle is the other side of the wheel — which is what
// the circle is a picture of, and is the thing worth seeing at a glance.
function keyColour(key, muted) {
  const pc = (((key?.tonic ?? 0) % 12) + 12) % 12;
  const hue = ((pc * 7) % 12) * 30;
  if (key?.minor) return `hsl(${hue} 38% ${muted ? 62 : 46}%)`;
  return `hsl(${hue} 58% ${muted ? 72 : 58}%)`;
}

function drawKeyMap(d) {
  const strip = $("#keymap-strip");
  const body = $("#keymap-body");
  if (!strip || !body) return;
  const keys = d.keys || [];
  const bars = d.bars || 0;
  if (!keys.length || !bars) {
    strip.innerHTML = "";
    body.innerHTML = `<p class="small">There is not enough music to read a key from.</p>`;
    return;
  }

  // The whole piece as one bar, each stretch as wide as it is long.
  strip.innerHTML =
    `<div class="keymap-bar">` +
    keys.map((k) => {
      const width = ((k.toBar - k.fromBar + 1) / bars) * 100;
      const title = `${k.name}, ${barsLabel(k)}`;
      return `<span class="keymap-seg${k.clear ? "" : " unsettled"}" ` +
        `style="width:${width.toFixed(3)}%;background:${keyColour(k.key, !k.clear)}" ` +
        `title="${escapeHTML(title)}"></span>`;
    }).join("") +
    `</div><div class="keymap-scale"><span>${escapeHTML(barsAt(0))}</span>` +
    `<span>${escapeHTML(barsAt(bars - 1))}</span></div>`;

  body.innerHTML = keys.map((k) =>
    `<button type="button" class="keymap-row" data-bar="${k.fromBar}">` +
    `<span class="keymap-swatch" style="background:${keyColour(k.key, !k.clear)}"></span>` +
    `<span class="keymap-name">${escapeHTML(k.name)}</span>` +
    `<span class="keymap-bars">${escapeHTML(barsLabel(k))}</span>` +
    (k.clear ? "" : `<span class="keymap-doubt">unsettled</span>`) +
    `</button>`).join("");

  const where = $("#keymap-where");
  if (where) {
    const moves = keys.length - 1;
    where.textContent = moves <= 0
      ? `${bars} bars, and it never leaves ${keys[0].name}`
      : `${bars} bars, through ${keys.length} keys`;
  }
}

// barsLabel names a stretch the way the bars are numbered on the page,
// which in a piece with movements is from the start of each movement.
function barsLabel(k) {
  return k.fromBar === k.toBar
    ? `bar ${barNumberOf(k.fromBar)}`
    : `bars ${barNumberOf(k.fromBar)}–${barNumberOf(k.toBar)}`;
}

function barsAt(bar) {
  const m = movementAt(bar);
  const n = barNumberOf(bar);
  return m && m.title ? `${m.title}, bar ${n}` : `bar ${n}`;
}

// Clicking a stretch goes to where it begins.
function setupKeyMapClicks() {
  const body = $("#keymap-body");
  if (!body) return;
  body.addEventListener("click", async (e) => {
    const row = e.target.closest ? e.target.closest(".keymap-row") : null;
    if (!row) return;
    const dlg = $("#keymap");
    if (dlg?.open) dlg.close();
    await goToMeasure(Number(row.dataset.bar));
  });
}

/* ---------- the shape of a piece ---------- */

// Who is playing when, and what repeats what.
//
// Both are questions about the whole of a piece, and the editor could answer
// nothing of that kind. A symphony is fifty-three staves and two and a half
// thousand bars: there was no way to see which instruments carry a passage,
// where the material comes back, or where the piece is thick and where it
// thins out — all of which are read off a score in a glance by anybody
// holding one, and none of which a window showing twelve bars can show.
//
// What repeats what is the nearer thing to an explanation. Music is made of
// things coming back, and where they come back is the skeleton somebody
// listening is trying to hear.

// mapColumns is how many columns the piece is drawn in.
//
// A bar of the Ninth is a fifth of a pixel wide, so the bars are gathered
// into columns and each column shows the busiest bar in it. Busiest and not
// the average: an entry is the thing worth seeing, and averaging it with the
// rests around it is how an entry disappears.
const mapColumns = 360;

// mapLevels is how many shades the strip is drawn in. Five is enough to tell
// resting from playing from a tutti, and few enough that the rectangles join
// into runs instead of being one per bar.
const mapLevels = 5;

async function openScoreMap() {
  const dlg = $("#scoremap");
  if (!dlg) return;
  if (!dlg.open) dlg.showModal();
  await refreshScoreMap();
}

async function refreshScoreMap() {
  let d;
  try {
    const res = await fetch("/api/map");
    if (!res.ok) return;
    d = await res.json();
  } catch (_) {
    return; // a reader, not an editor
  }
  drawScoreMap(d);
}

function drawScoreMap(d) {
  const body = $("#map-body");
  if (!body) return;
  const bars = d.bars || 0;
  if (!bars) {
    body.innerHTML = `<p class="small">There is nothing written yet.</p>`;
    return;
  }
  const staves = d.staves || [];
  const echoes = d.echoes || [];

  body.innerHTML =
    `<h3>who is playing when</h3>` +
    staves.map((s) => mapRow(s, bars, d.busiest || 1)).join("") +
    `<h3>what repeats what</h3>` +
    (echoes.length
      ? echoes.map(mapEcho).join("")
      : `<p class="small">Nothing in it comes back — no stretch of two bars ` +
        `or more is heard twice.</p>`);

  const where = $("#map-where");
  if (where) {
    where.textContent =
      `${bars} bars · ${staves.length} ${staves.length === 1 ? "staff" : "staves"}` +
      (echoes.length ? ` · ${echoes.length} return${echoes.length === 1 ? "" : "s"}` : "");
  }
}

function mapRow(s, bars, busiest) {
  return `<div class="map-row"><span class="map-staff" title="${escapeHTML(s.name)}">` +
    `${escapeHTML(s.name)}</span>${mapStrip(s.bars || [], bars, busiest)}</div>`;
}

// mapStrip draws one staff's whole part as a strip.
//
// Adjacent columns of the same shade are drawn as one rectangle rather than
// one each: a staff that rests for eighty bars is one wide pale rectangle,
// and a symphony comes out in a few hundred shapes rather than twenty
// thousand.
function mapStrip(counts, bars, busiest) {
  const W = mapColumns, H = 9;
  const per = bars / W;
  const level = (col) => {
    let most = 0;
    const from = Math.floor(col * per);
    const to = Math.max(from + 1, Math.ceil((col + 1) * per));
    for (let i = from; i < to && i < counts.length; i++) {
      if (counts[i] > most) most = counts[i];
    }
    if (most === 0) return 0;
    const n = Math.ceil((most / Math.max(1, busiest)) * (mapLevels - 1));
    return Math.min(mapLevels - 1, Math.max(1, n));
  };

  const parts = [`<rect class="map-rest" x="0" y="0" width="${W}" height="${H}"/>`];
  let at = 0;
  while (at < W) {
    const here = level(at);
    let end = at + 1;
    while (end < W && level(end) === here) end++;
    if (here > 0) {
      const shade = 0.22 + (here / (mapLevels - 1)) * 0.78;
      parts.push(`<rect x="${at}" y="0" width="${end - at}" height="${H}" ` +
        `class="map-busy" fill-opacity="${shade.toFixed(2)}"/>`);
    }
    at = end;
  }
  return `<svg class="map-busy" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" ` +
    `role="img" aria-label="Where this staff plays">${parts.join("")}</svg>`;
}

function mapEcho(e) {
  const here = e.fromBar === e.toBar
    ? `bar ${barNumberOf(e.fromBar)}`
    : `bars ${barNumberOf(e.fromBar)}–${barNumberOf(e.toBar)}`;
  const there = e.bars === 1
    ? `bar ${barNumberOf(e.likeBar)}`
    : `bars ${barNumberOf(e.likeBar)}–${barNumberOf(e.likeBar + e.bars - 1)}`;
  return `<button type="button" class="map-echo" data-bar="${e.fromBar}">` +
    `<span><b>${escapeHTML(here)}</b> are ${escapeHTML(there)} again</span>` +
    `<span class="moved">${escapeHTML(movedBy(e.transposed))}</span></button>`;
}

// movedBy says how far a return has moved, in the words a musician uses: the
// recapitulation of a sonata brings its second subject back a fifth lower,
// and "−7 semitones" is the same fact in a language nobody reads music in.
function movedBy(semitones) {
  if (!semitones) return "the same notes";
  const names = ["", "a semitone", "a tone", "a minor third", "a major third",
                 "a fourth", "a tritone", "a fifth", "a minor sixth",
                 "a major sixth", "a minor seventh", "a major seventh"];
  const up = semitones > 0;
  const n = Math.abs(semitones);
  const octaves = Math.floor(n / 12);
  const rest = n % 12;
  let what = names[rest] || "";
  if (octaves && rest) what = `${what} and ${octaves === 1 ? "an octave" : octaves + " octaves"}`;
  else if (octaves) what = octaves === 1 ? "an octave" : `${octaves} octaves`;
  return `${what} ${up ? "higher" : "lower"}`;
}

function setupScoreMapClicks() {
  const body = $("#map-body");
  if (!body) return;
  body.addEventListener("click", async (e) => {
    const row = e.target.closest ? e.target.closest(".map-echo") : null;
    if (!row) return;
    const dlg = $("#scoremap");
    if (dlg?.open) dlg.close();
    await goToMeasure(Number(row.dataset.bar));
  });
}

/* ---------- how the lines move against each other ---------- */

// The one part of the analysis that judges rather than measures, and it has
// to be honest about that.
//
// Parallel fifths are not wrong. They are wrong *in a tradition* — roughly,
// European art music between Palestrina and Brahms — and they are the whole
// sound of organum, of Debussy, of most film music and of every power chord
// ever played. A panel that said "error" would be saying something false
// about every one of those.
//
// So nothing here is an error. Each finding says what was seen, where, and
// in which pair of lines, and the composer decides whether it is what they
// meant. Where it is, they ignore it and have lost a glance; where it is
// not, they have been handed the one thing that is genuinely hard to see in
// your own work, because you know what you meant by it.

async function openVoiceLeading() {
  const dlg = $("#voices");
  if (!dlg) return;
  if (!dlg.open) dlg.showModal();
  await refreshVoiceLeading();
}

async function refreshVoiceLeading() {
  let d;
  try {
    const res = await fetch("/api/voices");
    if (!res.ok) return;
    d = await res.json();
  } catch (_) {
    return; // a reader, not an editor
  }
  drawVoiceLeading(d);
}

// What it judges by, said once at the top rather than argued in every line.
const voicesTradition =
  "Judged by the part-writing of European art music between Palestrina and " +
  "Brahms, which is the tradition these rules come from and the only one " +
  "they are about. Nothing here is an error: parallel fifths are the sound " +
  "of organum, of Debussy and of every power chord ever played. What is " +
  "offered is what was seen, so that you can decide whether it is what you " +
  "meant.";

function drawVoiceLeading(d) {
  const body = $("#voices-body");
  const where = $("#voices-where");
  if (!body) return;

  if (d.tooMany) {
    body.innerHTML = `<p class="voices-tradition">${escapeHTML(voicesTradition)}</p>` +
      `<p class="small">This score has ${d.lines} lines of music, and the ` +
      `rules are about music of ${d.tooMany} or fewer — a chorale, a quartet, ` +
      `a keyboard piece in parts. The fifths between a second clarinet and a ` +
      `cello eight bars apart in register are not a fact anybody can use, and ` +
      `there would be thousands of them.</p>`;
    if (where) where.textContent = `${d.lines} lines — too many to be worth asking`;
    return;
  }

  const motions = d.motions || [];
  body.innerHTML = `<p class="voices-tradition">${escapeHTML(voicesTradition)}</p>` +
    (motions.length
      ? motions.map(voiceLeadingRow).join("")
      : `<p class="small">Nothing to report: no parallel fifths or octaves, ` +
        `no crossing, no overlap.</p>`);

  if (where) {
    const lines = `${d.lines} line${d.lines === 1 ? "" : "s"}`;
    where.textContent = motions.length
      ? `${lines} · ${motions.length} thing${motions.length === 1 ? "" : "s"} to look at`
      : `${lines} · nothing to look at`;
  }
}

function voiceLeadingRow(m) {
  const bars = m.fromBar === m.toBar
    ? `bar ${barNumberOf(m.fromBar)}`
    : `bars ${barNumberOf(m.fromBar)}–${barNumberOf(m.toBar)}`;
  // How often, where it is more than once. A left hand in octaves does the
  // same thing in every bar for pages, and the count is what says so.
  const often = m.times > 1 ? `, ${m.times} times` : "";
  return `<button type="button" class="voices-row" data-bar="${m.fromBar}">` +
    `<span><span class="voices-kind">${escapeHTML(m.kind)}</span>` +
    `${escapeHTML(m.text)}</span>` +
    `<span class="where">${escapeHTML(bars + often)}</span></button>`;
}

function setupVoiceLeadingClicks() {
  const body = $("#voices-body");
  if (!body) return;
  body.addEventListener("click", async (e) => {
    const row = e.target.closest ? e.target.closest(".voices-row") : null;
    if (!row) return;
    const dlg = $("#voices");
    if (dlg?.open) dlg.close();
    await goToMeasure(Number(row.dataset.bar));
  });
}

/* ---------- how low the bottom of the harmony is spaced ---------- */

// The roughness of the harmonics panel, pointed outward.
//
// That panel answers "is this chord rough" with a number. An orchestrator is
// asking the same question the other way round — "will this spacing speak
// down there" — and wants a warning on a bar rather than a number in a
// dialog. It is the same physics: low notes have their partials packed close
// together in frequency, so an interval that is clear in the middle of the
// piano beats against itself an octave and a half down. A major third on
// middle C is a chord; the same third two octaves lower is a rumble with no
// third in it.
//
// Advice and never a fault. The limits are conventional and the books do not
// agree to the semitone, a piano's left hand does this all day and is fine,
// and a composer writing a low third in the bassoons may want exactly that
// rumble. Plenty of music is made of it.

const spacingNote =
  "An orchestrator's guideline, about chords held low rather than notes " +
  "going past: the lower two notes of a sonority have their partials packed " +
  "close enough together to beat, and the narrower the interval the higher " +
  "it has to sit to stay clear. The numbers are conventional and the books " +
  "differ by a semitone or so. A piano's left hand does this all day and is " +
  "fine; a low third in the bassoons may be exactly the rumble you want.";

// spacingDeepest is how far below a limit the bar is drawn full. Past an
// octave under there is nothing left to say but "very".
const spacingDeepest = 12;

async function openSpacing() {
  const dlg = $("#spacing");
  if (!dlg) return;
  if (!dlg.open) dlg.showModal();
  await refreshSpacing();
}

async function refreshSpacing() {
  let d;
  try {
    const res = await fetch("/api/spacing");
    if (!res.ok) return;
    d = await res.json();
  } catch (_) {
    return; // a reader, not an editor
  }
  drawSpacing(d);
}

function drawSpacing(d) {
  const body = $("#spacing-body");
  const where = $("#spacing-where");
  if (!body) return;
  const thick = d.thick || [];

  body.innerHTML = `<p class="voices-tradition">${escapeHTML(spacingNote)}</p>` +
    (thick.length
      ? thick.map(spacingRow).join("")
      : `<p class="small">Nothing held low enough to turn thick.</p>`);

  if (where) {
    where.textContent = thick.length
      ? `${thick.length} place${thick.length === 1 ? "" : "s"} to listen to`
      : "Nothing to listen to";
  }
}

function spacingRow(t) {
  const bars = t.fromBar === t.toBar
    ? `bar ${barNumberOf(t.fromBar)}`
    : `bars ${barNumberOf(t.fromBar)}–${barNumberOf(t.toBar)}`;
  const often = t.times > 1 ? `, ${t.times} times` : "";
  const deep = Math.min(100, (t.below / spacingDeepest) * 100);
  return `<button type="button" class="spacing-row" data-bar="${t.fromBar}" ` +
    `title="${escapeHTML(t.below + " semitones below the usual limit")}">` +
    `<span class="spacing-deep"><i style="width:${deep.toFixed(0)}%"></i></span>` +
    `<span>${escapeHTML(t.text)}</span>` +
    `<span class="where">${escapeHTML(bars + often)}</span></button>`;
}

function setupSpacingClicks() {
  const body = $("#spacing-body");
  if (!body) return;
  body.addEventListener("click", async (e) => {
    const row = e.target.closest ? e.target.closest(".spacing-row") : null;
    if (!row) return;
    const dlg = $("#spacing");
    if (dlg?.open) dlg.close();
    await goToMeasure(Number(row.dataset.bar));
  });
}

/* ---------- where the notes fall against the beat ---------- */

// A metre is a pattern of strong and weak, and almost everything a rhythm
// does it does by agreeing with that pattern or pulling against it. A bar of
// four with the notes on one and three is the metre spoken plainly; the same
// notes a quaver late are the same notes and a different piece.
//
// What comes back is a description and not a verdict: syncopation is not a
// fault, it is most of what makes music move. Two things in the panel are
// checks rather than descriptions and are kept apart from it — a bar holding
// more or less than its metre says, and a passage written faster than it can
// be articulated.

async function openRhythm() {
  const dlg = $("#rhythm");
  if (!dlg) return;
  if (!dlg.open) dlg.showModal();
  await refreshRhythm();
}

async function refreshRhythm() {
  let d;
  try {
    const res = await fetch("/api/rhythm");
    if (!res.ok) return;
    d = await res.json();
  } catch (_) {
    return; // a reader, not an editor
  }
  drawRhythm(d);
}

function drawRhythm(d) {
  const body = $("#rhythm-body");
  if (!body) return;
  const pulses = (d.pulses || []).filter((p) => p.notes > 0);
  if (!pulses.length) {
    body.innerHTML = `<p class="small">There is nothing written yet.</p>`;
    return;
  }
  const odd = d.odd || [];
  const rushed = d.rushed || [];

  body.innerHTML =
    `<h3>where the notes fall</h3>` +
    pulses.map((p) => beatRow(p, d.bars || 0)).join("") +
    (odd.length
      ? `<h3>bars that do not add up</h3>` + odd.map(oddRow).join("")
      : "") +
    (rushed.length
      ? `<h3>faster than it can be played</h3>` + rushed.map(rushedRow).join("")
      : "");

  const where = $("#rhythm-where");
  if (where) {
    const sync = pulses.reduce((n, p) => n + p.syncopated, 0);
    where.textContent = `${d.bars} bars · ` +
      (sync ? `${sync} notes pull against the metre` : "nothing pulls against the metre") +
      (odd.length ? ` · ${odd.length} bar${odd.length === 1 ? "" : "s"} do not add up` : "");
  }
}

function beatRow(p, bars) {
  const total = Math.max(1, p.notes);
  const part = (n) => (n / total) * 100;
  const pct = (n) => Math.round(part(n));
  return `<div class="beat-row">` +
    `<div class="beat-name"><b>${escapeHTML(p.name)}</b>` +
    `<span class="beat-of">${p.notes} notes · ${pct(p.downbeats)}% on the ` +
    `downbeat, ${pct(p.onBeat)}% on other beats, ${pct(p.offBeat)}% between them` +
    (p.syncopated ? ` · ${p.syncopated} syncopated` : "") +
    `</span></div>` +
    `<div class="beat-bar">` +
    `<span class="beat-down" style="width:${part(p.downbeats).toFixed(2)}%"></span>` +
    `<span class="beat-on" style="width:${part(p.onBeat).toFixed(2)}%"></span>` +
    `<span class="beat-off" style="width:${part(p.offBeat).toFixed(2)}%"></span>` +
    `</div>` +
    (p.syncopated ? mapStrip(p.bars || [], bars, maxOf(p.bars)) : "") +
    `</div>`;
}

function maxOf(ns) {
  let most = 1;
  for (const n of ns || []) if (n > most) most = n;
  return most;
}

function oddRow(o) {
  return `<button type="button" class="voices-row" data-bar="${o.bar}">` +
    `<span>${escapeHTML(o.text)}</span>` +
    `<span class="where">bar ${barNumberOf(o.bar)}</span></button>`;
}

function rushedRow(r) {
  const bars = r.fromBar === r.toBar
    ? `bar ${barNumberOf(r.fromBar)}`
    : `bars ${barNumberOf(r.fromBar)}–${barNumberOf(r.toBar)}`;
  const ms = Math.round(r.each * 1000);
  return `<button type="button" class="voices-row" data-bar="${r.fromBar}">` +
    `<span><span class="voices-kind">${escapeHTML(r.name)}</span>` +
    `${r.notes} notes of about ${ms} milliseconds each, where this instrument ` +
    `needs ${Math.round(r.limit * 1000)} to speak</span>` +
    `<span class="where">${escapeHTML(bars)}</span></button>`;
}

function setupRhythmClicks() {
  const body = $("#rhythm-body");
  if (!body) return;
  body.addEventListener("click", async (e) => {
    const row = e.target.closest ? e.target.closest(".voices-row") : null;
    if (!row) return;
    const dlg = $("#rhythm");
    if (dlg?.open) dlg.close();
    await goToMeasure(Number(row.dataset.bar));
  });
}

/* ---------- what each line is made of ---------- */

// A melody is a shape, and the shape is made of the intervals between one
// note and the next. A line that is nearly all steps is a tune somebody can
// hum after one hearing; a line of leaps is an accompaniment figure, a
// fanfare or an arpeggio. Neither is better. What is worth being told is
// which one you have written, because a composer writing a vocal line and
// getting the second is usually not doing it on purpose.
//
// A description and not a mark. Stravinsky's lines leap and are not
// improvable.

async function openMelody() {
  const dlg = $("#melody");
  if (!dlg) return;
  if (!dlg.open) dlg.showModal();
  await refreshMelody();
}

async function refreshMelody() {
  let d;
  try {
    const res = await fetch("/api/melody");
    if (!res.ok) return;
    d = await res.json();
  } catch (_) {
    return; // a reader, not an editor
  }
  drawMelody(d);
}

function drawMelody(d) {
  const body = $("#melody-body");
  if (!body) return;
  const shapes = (d.shapes || []).filter((s) => s.moves > 0);
  if (!shapes.length) {
    body.innerHTML = `<p class="small">There is nothing written yet.</p>`;
    return;
  }
  const awkward = d.awkward || [];
  body.innerHTML =
    `<h3>what each line is made of</h3>` +
    shapes.map(shapeRow).join("") +
    (awkward.length
      ? `<h3>moves worth a second look</h3>` + awkward.map(awkwardRow).join("")
      : "");

  const where = $("#melody-where");
  if (where) {
    const hum = shapes.filter((s) => (s.same + s.steps) / s.moves >= 0.66).length;
    where.textContent = `${shapes.length} line${shapes.length === 1 ? "" : "s"} · ` +
      `${hum} mostly stepwise`;
  }
}

// intervalWord names a width the way a musician says it, for the one
// interval a line uses more than any other.
function intervalWord(semitones) {
  const names = ["the same note", "a semitone", "a tone", "a minor third",
                 "a major third", "a fourth", "a tritone", "a fifth",
                 "a minor sixth", "a major sixth", "a minor seventh",
                 "a major seventh", "an octave"];
  return names[semitones] || "more than an octave";
}

function shapeRow(s) {
  const part = (n) => (n / Math.max(1, s.moves)) * 100;
  const stepwise = (s.same + s.steps) / Math.max(1, s.moves) >= 0.66;
  return `<div class="shape-row">` +
    `<div class="beat-name"><b>${escapeHTML(s.name)}</b>` +
    `<span class="shape-hum">${stepwise ? "mostly steps — singable" : "mostly leaps"}` +
    `</span></div>` +
    `<div class="shape-bar">` +
    `<span class="shape-same" style="width:${part(s.same).toFixed(2)}%"></span>` +
    `<span class="shape-step" style="width:${part(s.steps).toFixed(2)}%"></span>` +
    `<span class="shape-leap" style="width:${part(s.leaps).toFixed(2)}%"></span>` +
    `</div>` +
    `<div class="shape-says">${s.moves} moves · ${Math.round(part(s.steps))}% steps, ` +
    `${Math.round(part(s.same))}% repeated, ${Math.round(part(s.leaps))}% leaps · ` +
    `mostly ${escapeHTML(intervalWord(s.commonest))} · widest ` +
    `${escapeHTML(intervalWord(Math.min(13, s.widest)))} in bar ` +
    `${barNumberOf(s.widestBar)}</div></div>`;
}

function awkwardRow(a) {
  const bars = a.bar === a.toBar
    ? `bar ${barNumberOf(a.bar)}`
    : `bars ${barNumberOf(a.bar)}–${barNumberOf(a.toBar)}`;
  const often = a.times > 1 ? `, ${a.times} times` : "";
  return `<button type="button" class="voices-row" data-bar="${a.bar}">` +
    `<span><span class="voices-kind">${escapeHTML(a.name)}</span>` +
    `${escapeHTML(a.text)}</span>` +
    `<span class="where">${escapeHTML(bars + often)}</span></button>`;
}

function setupMelodyClicks() {
  const body = $("#melody-body");
  if (!body) return;
  body.addEventListener("click", async (e) => {
    const row = e.target.closest ? e.target.closest(".voices-row") : null;
    if (!row) return;
    const dlg = $("#melody");
    if (dlg?.open) dlg.close();
    await goToMeasure(Number(row.dataset.bar));
  });
}
