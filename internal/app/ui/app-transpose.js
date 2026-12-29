/*
 * app-transpose.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Transposing.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- transposing ---------- */

// intervalNames are what each interval is called, for saying afterwards
// what was done. Keyed by the two numbers the interval actually is.
const intervalNames = {
  "1,1": "a semitone", "1,2": "a tone",
  "2,3": "a minor third", "2,4": "a major third",
  "3,5": "a fourth", "3,6": "an augmented fourth",
  "4,6": "a diminished fifth", "4,7": "a fifth",
  "5,8": "a minor sixth", "5,9": "a major sixth",
  "6,10": "a minor seventh", "6,11": "a major seventh",
  "7,12": "an octave",
};

// transposeSelection is what the music being moved is: the notes picked up,
// or the whole piece where nothing is.
//
// The same rule the dialog shows and the two one-key commands follow, so
// that "transpose up" means the same thing however it was asked for.
function transposeSelection() {
  const refs = pickedRefs();
  return refs.length ? refs.join(",") : "";
}

// pickedRefs is every note picked up, as the server names them.
function pickedRefs() {
  const out = [];
  for (const m of state.multi) out.push(selOf(m.part, m.measure, m.index, m.voice));
  if (out.length) return out;
  const sel = state.selection;
  if (sel && sel.ref !== null && sel.ref !== undefined && !sel.bar &&
      sel.at > 0 && pickedNotes()) {
    out.push(selOf(sel.part, sel.measure, sel.at - 1, sel.voice));
  }
  return out;
}

// transposeBy moves the music and says what it did.
async function transposeBy(steps, semitones, opt) {
  opt = opt || {};
  const sel = transposeSelection();
  const p = new URLSearchParams({ semitones: String(semitones) });
  // Left out rather than sent as zero where the caller did not say.
  //
  // Zero letters is a real interval — an augmented unison, C to C sharp —
  // so the two cannot be the same request. Saying nothing asks for the
  // ordinary reading of the distance, which is worked out where the move
  // is made.
  if (steps !== null && steps !== undefined) p.set("steps", String(steps));
  if (sel) p.set("sel", sel);
  if (opt.diatonic) p.set("mode", "diatonic");
  // To a key: the distance is worked out on the other side, from the key
  // the music is in, and comes back with the answer.
  if (opt.toKey !== undefined && opt.toKey !== null) {
    p.delete("semitones");
    p.set("tokey", String(opt.toKey));
    p.set("direction", opt.direction || "closest");
  }
  // The signature only ever moves when the whole piece does; the server
  // holds to that as well, and says so here so the two cannot drift.
  p.set("key", !sel && opt.key !== false && !opt.diatonic ? "1" : "0");

  const res = await fetch("/api/transpose?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not transpose: " + (await res.text()).trim());
    return false;
  }
  const d = await res.json().catch(() => null);
  await refreshScore();
  markSelection();

  // Moved to a key, the distance is the server's to say.
  if (d && opt.toKey !== undefined && opt.toKey !== null) {
    steps = d.steps;
    semitones = d.semitones;
  }
  const name = (steps === null || steps === undefined
    ? null
    : intervalNames[`${Math.abs(steps)},${Math.abs(semitones)}`]) ||
    `${Math.abs(semitones)} semitones`;
  const way = (semitones || steps) > 0 ? "up" : "down";
  const what = sel ? "The selection" : "The piece";
  let said = `${what} moved ${way} ${name}`;
  if (d && d.fifths !== undefined) said += `, now in ${keyNamed(d.fifths)}`;
  // A drum staff is instruments rather than pitches and a tab staff is
  // fingers rather than pitches, so neither moved. Said rather than done
  // quietly: a part that did not move is the thing somebody would notice
  // last and mind most.
  if (d && d.left) {
    said += ` — ${d.left} ${d.left === 1 ? "staff" : "staves"} left alone ` +
      `(drums and tablature are not pitches)`;
  }
  status(said);
  return true;
}

// keyNamed is what a signature is called.
//
// The names are fetched by the key dialog and kept; before it has ever
// been opened there is nothing to name a key with, and the count of sharps
// or flats says it plainly enough to be going on with.
function keyNamed(fifths) {
  const k = (keyOptions || []).find((o) => o.fifths === fifths);
  if (k) return k.major + " major";
  if (fifths === 0) return "C major";
  const n = Math.abs(fifths);
  return `${n} ${fifths > 0 ? "sharp" : "flat"}${n === 1 ? "" : "s"}`;
}

// transposeDialog asks how far, and which way.
async function transposeDialog() {
  const dlg = $("#transpose");
  const sel = transposeSelection();
  const n = sel ? sel.split(",").length : 0;
  $("#transpose-where").textContent = sel
    ? `${n} ${n === 1 ? "note" : "notes"} picked up. The key signature stays as it is.`
    : "The whole piece, every staff of it.";
  // Only a whole piece changes key: a phrase moved inside a piece is still
  // in the key it was in, and is written with accidentals.
  $("#transpose-key-row").hidden = !!sel;

  // The keys to choose from, named both ways round as the key window
  // names them, opening on the key the music is in now.
  keyOptions = keyOptions || (await (await fetch("/api/keysignatures")).json());
  const part = state.selection?.part ?? 0;
  const now = keyFifthsOf(state.info?.parts?.[part], state.selection?.measure ?? 0) ?? 0;
  $("#transpose-tokey").innerHTML = keyOptions.map((k) =>
    `<option value="${k.fifths}">${escapeHTML(k.major)} major — ` +
    `${escapeHTML(k.minor.replace(/m$/, ""))} minor</option>`).join("");
  $("#transpose-tokey").value = String(now);
  const howChanged = () => {
    const byKey = $$('#transpose-form input[name="transpose-how"]')
      .find((r) => r.checked)?.value === "key";
    $("#transpose-by-key").hidden = !byKey;
    $("#transpose-by-interval").hidden = byKey;
  };
  $$('#transpose-form input[name="transpose-how"]').forEach((r) => (r.onchange = howChanged));
  howChanged();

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

  if ($$('#transpose-form input[name="transpose-how"]').find((r) => r.checked)?.value === "key") {
    const toKey = Number($("#transpose-tokey").value);
    const direction = $$('#transpose-form input[name="transpose-way"]')
      .find((r) => r.checked)?.value || "closest";
    await transposeBy(null, 0, { toKey, direction, key: $("#transpose-key").checked });
    return;
  }
  const picked = $("#transpose-interval").value.split(",");
  let steps = Number(picked[0]), semitones = Number(picked[1]);
  const down = $$('#transpose-form input[name="transpose-dir"]')
    .find((r) => r.checked)?.value === "down";
  if (down) {
    steps = -steps;
    semitones = -semitones;
  }
  const diatonic = $$('#transpose-form input[name="transpose-mode"]')
    .find((r) => r.checked)?.value === "diatonic";
  await transposeBy(steps, semitones, {
    diatonic, key: $("#transpose-key").checked,
  });
}

async function setTempoDialog() {
  const dlg = $("#tempo");

  // Where the marking lands, shown and changeable rather than taken from
  // whatever happened to be selected. Asking for a change of speed with
  // nothing selected used to rewrite the mark at the top of the score and
  // say nothing about it, so the bar somebody wanted it in stayed as it was.
  const measure = $("#tempo-measure");
  measure.value = String((state.selection?.measure ?? 0) + 1);
  measure.max = String(
    (state.hits || []).reduce((n, h) => Math.max(n, h.measure + 1), 1));

  const barNow = () => Math.max(1, parseInt(measure.value, 10) || 1);

  // What the rest of the dialog shows follows the bar, so changing the bar
  // shows what is written there rather than what was written where it was.
  const describe = () => {
    const at = barNow();
    const here = tempoAtBar(at - 1);
    $("#tempo-where").textContent = at === 1
      ? "The speed the piece starts at."
      : `A change of speed from bar ${at} on.`;
    $("#tempo-bpm").value = String(here.bpm);
    $("#tempo-text").value = here.text;
    $("#tempo-dotted").checked = !!here.dotted;
    $("#tempo-parens").checked = !!here.parens;
    $("#tempo-silent").checked = !!here.silent;
    // One beat equalling another only means something where there is a
    // beat before: not at bar one. The left-hand beat opens on the one in
    // force before this bar, which is nearly always the one meant, and the
    // right-hand on the beat this bar is counted in.
    $("#tempo-from-row").hidden = at === 1;
    $("#tempo-from").checked = at > 1 && !!here.from;
    if (here.from) {
      setBeat($("#tempo-from-beat"), here.from, !!here.fromDotted);
    } else if (at > 1) {
      const before = tempoAtBar(at - 2);
      setBeat($("#tempo-from-beat"), before.unit, !!before.dotted);
    }
    setBeat($("#tempo-to-beat"), here.unit, !!here.dotted);
    fromChanged();
    $$('#tempo-notes input[name="tempo-unit"]').forEach(
      (r) => (r.checked = r.value === here.unit),
    );
    // There is nothing to remove at bar one: the piece has a speed whether
    // or not anybody chose it.
    $("#tempo-remove").hidden = at === 1 || !here.written;
  };
  // A beat is one of the popup's entries: the note's name, with a dot
  // after it for a dotted one.
  const setBeat = (sel, unit, dotted) => {
    const want = unit + (dotted ? "." : "");
    if ([...sel.options].some((o) => o.value === want)) sel.value = want;
  };
  const beatOf = (sel) => ({
    unit: sel.value.replace(/\.$/, ""), dotted: sel.value.endsWith("."),
  });
  // With one beat equalling another, the two popups say which beats and
  // the number follows from them, so the note picker and the number are
  // put away rather than left saying something else.
  const fromChanged = () => {
    const on = $("#tempo-from").checked;
    $("#tempo-bpm").disabled = on;
    $("#tempo-dotted").disabled = on;
    $$('#tempo-notes input[name="tempo-unit"]').forEach((r) => (r.disabled = on));
    $("#tempo-from-beat").disabled = !on;
    $("#tempo-to-beat").disabled = !on;
  };
  $("#tempo-from").onchange = fromChanged;
  measure.oninput = describe;
  describe();

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
    $("#tempo-bpm").focus();
    $("#tempo-bpm").select();
  });
  if (answer !== "ok" && answer !== "remove") return;

  const bar = barNow() - 1;
  const q = new URLSearchParams();
  if (bar > 0) q.set("measure", String(bar));

  const carries = bar > 0 && $("#tempo-from").checked;
  if (answer === "remove") {
    q.set("remove", "1");
  } else {
    const bpm = parseInt($("#tempo-bpm").value, 10);
    if (carries) {
      // One beat equals another: the two popups say which, and the number
      // follows from the speed in force, which the server has.
      const from = beatOf($("#tempo-from-beat"));
      const to = beatOf($("#tempo-to-beat"));
      q.set("from", from.unit);
      if (from.dotted) q.set("fromdotted", "1");
      q.set("unit", to.unit);
      if (to.dotted) q.set("dotted", "1");
    } else if (!Number.isFinite(bpm) || bpm < 10 || bpm > 400) {
      status("A tempo is between 10 and 400 beats a minute");
      return;
    } else {
      q.set("bpm", String(bpm));
      const unit = $$('#tempo-notes input[name="tempo-unit"]').find((r) => r.checked);
      q.set("unit", unit ? unit.value : "quarter");
      if ($("#tempo-dotted").checked) q.set("dotted", "1");
    }
    if ($("#tempo-parens").checked) q.set("parens", "1");
    if ($("#tempo-silent").checked) q.set("silent", "1");
    q.set("text", $("#tempo-text").value.trim());
  }

  const res = await fetch("/api/tempo?" + q.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not set the tempo: " + (await res.text()).trim());
    return;
  }
  const d = await res.json().catch(() => ({}));
  await refreshScore();
  if (answer === "remove") {
    status(`Bar ${bar + 1} carries on at the tempo before it`);
    return;
  }
  if (carries) {
    const said = (sel) => sel.options[sel.selectedIndex]?.text.toLowerCase() || "";
    status(`Bar ${bar + 1}: ${said($("#tempo-from-beat"))} = ` +
           `${said($("#tempo-to-beat"))}, ${d.bpm ?? ""} to the new beat`);
    return;
  }
  status(bar === 0 ? `${d.bpm ?? ""} bpm` : `Bar ${bar + 1}: ${d.bpm ?? ""} bpm`);
}

// tempoAtBar is what the dialog should open showing: the marking written at
// this bar if there is one, and otherwise the one in force there, so that
// changing the number does not silently change the beat as well.
function tempoAtBar(bar) {
  const changes = state.info?.tempoChanges || {};
  const written = changes[String(bar)];
  if (written) return { ...written, written: true };
  if (bar === 0) {
    return {
      bpm: state.info?.tempo || 120,
      unit: state.info?.tempoUnit || "quarter",
      dotted: !!state.info?.tempoDotted,
      text: state.info?.tempoText || "",
      parens: !!state.info?.tempoParens,
      silent: !!state.info?.tempoSilent,
      from: state.info?.tempoFrom || "",
      written: true,
    };
  }
  // Walk back to whatever is in force here.
  let best = {
    bpm: state.info?.tempo || 120,
    unit: state.info?.tempoUnit || "quarter",
    dotted: !!state.info?.tempoDotted,
    text: state.info?.tempoText || "",
    parens: !!state.info?.tempoParens,
    silent: !!state.info?.tempoSilent,
  };
  for (let i = 1; i <= bar; i++) {
    const c = changes[String(i)];
    if (c) best = c;
  }
  // The mark in force is what the number and the beat are taken from;
  // that it was written as one beat equalling another is its own
  // business, not this bar's.
  return { ...best, text: "", from: "", written: false };
}
