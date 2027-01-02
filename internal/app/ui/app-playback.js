/*
 * app-playback.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Playback: the piano that shows what is played, the voices, the metronome, full screen.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- playback ---------- */

let audio = null;

// wakeAudio makes the sound context and asks it to start, without waiting.
//
// It has to be called straight from whatever the user did, so this is
// deliberately not async: the asking is what has to happen inside the
// gesture, not the finishing.
function wakeAudio() {
  if (!audio) {
    audio = new (window.AudioContext || window.webkitAudioContext)();
    noise = null;
  }
  if (audio.state !== "running") {
    // "interrupted" is WebKit's, for a context the system took away.
    audio.resume().catch(() => { /* answered by the check in play() */ });
  }
  return audio;
}
let voices = [];
let rafID = null;

// playAt is where the score's own time zero sits on the audio clock, so
// that the place being heard is audio.currentTime - outputLag() - playAt.
//
// The audio clock and not the wall clock. The sound is scheduled against
// audio.currentTime, and the cursor used to be driven by performance.now():
// two clocks, counted from one moment, which agree at the start and need
// not agree later. They are different oscillators, and the audio one stops
// when the system takes the context away and picks up where it left off —
// so on a long piece the cursor drifts away from the music it is following,
// which is the one thing it exists not to do.
let playAt = 0;

// playedSeconds is where in the score the sound coming out of the speakers
// has got to.
//
// Coming out of the speakers, which is later than audio.currentTime by
// whatever the machine takes to play what has been handed to it. A fifth of
// a second over Bluetooth headphones is ordinary, and a fifth of a second
// is a quaver at a brisk tempo: the notehead lights up, and the note is
// heard while the next one is lit.
function playedSeconds() {
  if (!audio) return 0;
  return audio.currentTime - outputLag() - playAt;
}

// outputLag is how far behind the audio clock the speakers are.
//
// outputLatency is the whole of it and is what to use where there is one.
// WebKit has no such property — which is the Mac application and every
// browser on a Mac — and baseLatency, which it does have, counts only the
// part of the journey inside the browser. It is better than nothing and
// wrong about Bluetooth; there is no third thing to ask.
function outputLag() {
  // What somebody has measured for their own ears, if they have, on top of
  // whatever the browser owns up to. Both: the browser's figure is right
  // about the part it can see, and the correction is for the part it
  // cannot — the headphones, the amplifier, the room.
  const mine = Number(state.playLag) || 0;
  if (!audio) return mine / 1000;
  const out = Number(audio.outputLatency);
  const own = Number.isFinite(out) && out > 0 ? out : 0;
  const base = Number(audio.baseLatency);
  const said = own || (Number.isFinite(base) && base > 0 ? base : 0);
  return said + mine / 1000;
}

// The performance being rendered on the other side, when the score is being
// played through a soundfont rather than through the oscillators.
//
// null whenever it is not: everything else about playing — the clock, the
// cursor, the notes lighting up — is driven by playAt and does not know
// or care which of the two is making the noise.
let live = null;
// The refs lit up right now, which is a set because a chord is several
// noteheads and a score is several staves.
let current = new Set();
let cursorEl = null;

/* ---------- the piano that shows what is played ---------- */

// playKeys is the piano along the bottom of the window that shows the notes
// as they are played. on is whether it is showing, lit which keys are down
// now, by MIDI number, and the staff each was played from — the colour.
const playKeys = { on: false, lit: new Map() };

// The piano's own range: A0 to C8, the eighty-eight keys.
const PLAYKEYS_LOW = 21;
const PLAYKEYS_HIGH = 108;

// isBlackKey says whether a MIDI note is a black key.
function isBlackKey(midi) {
  return [1, 3, 6, 8, 10].includes(((midi % 12) + 12) % 12);
}

// renderPlayKeys draws the eighty-eight keys: the white ones side by side,
// the black ones over the gaps between them, and each C named so that the
// octaves can be found.
function renderPlayKeys() {
  const box = $("#playkeys");
  if (!box) return;
  const whiteW = 10, whiteH = 60, blackW = 6, blackH = 38;
  let whites = 0;
  for (let m = PLAYKEYS_LOW; m <= PLAYKEYS_HIGH; m++) if (!isBlackKey(m)) whites++;
  const parts = [];
  const blacks = [];
  let x = 0;
  for (let m = PLAYKEYS_LOW; m <= PLAYKEYS_HIGH; m++) {
    if (isBlackKey(m)) {
      blacks.push(`<rect class="pk-black" data-midi="${m}" x="${x - blackW / 2}" ` +
        `y="0" width="${blackW}" height="${blackH}" rx="1"/>`);
      continue;
    }
    parts.push(`<rect class="pk-white" data-midi="${m}" x="${x}" y="0" ` +
      `width="${whiteW}" height="${whiteH}" rx="1.5"/>`);
    if (m % 12 === 0) {
      parts.push(`<text class="pk-c" x="${x + whiteW / 2}" y="${whiteH - 4}">` +
        `C${m / 12 - 1}</text>`);
    }
    x += whiteW;
  }
  box.innerHTML = `<svg viewBox="0 0 ${whites * whiteW} ${whiteH}" ` +
    `preserveAspectRatio="none" role="img" aria-label="Piano keyboard">` +
    parts.join("") + blacks.join("") + "</svg>";
  playKeys.lit = new Map();
}

// lightPlayKeys puts down the keys that are sounding and lets the others up.
// down is MIDI number to the staff it was played from. Only what changed is
// touched: at sixty frames a second a chord held for a bar is sixty calls
// that should do nothing.
function lightPlayKeys(down) {
  if (!playKeys.on) {
    playKeys.lit = new Map();
    return;
  }
  const box = $("#playkeys");
  if (!box) return;
  const key = (m) => box.querySelector(`rect[data-midi="${m}"]`);
  for (const [m, part] of playKeys.lit) {
    if (down.get(m) === part) continue;
    key(m)?.classList.remove(`pk-on-${part % 4}`);
  }
  for (const [m, part] of down) {
    if (playKeys.lit.get(m) === part) continue;
    key(m)?.classList.add(`pk-on-${part % 4}`);
  }
  playKeys.lit = new Map(down);
}

// setPlayKeys shows the piano or puts it away, and remembers which, so it
// is there again next time.
function setPlayKeys(on) {
  playKeys.on = !!on;
  const box = $("#playkeys");
  if (box) {
    box.hidden = !playKeys.on;
    if (playKeys.on) renderPlayKeys();
    else box.innerHTML = "";
  }
  playKeys.lit = new Map();
  try {
    localStorage.setItem("gscore.playKeys", playKeys.on ? "1" : "0");
  } catch (_) {
    /* a browser that keeps nothing still has the piano for this session */
  }
  markViewTicks();
  status(playKeys.on
    ? "Piano keyboard on \u2014 the keys go down as the notes are played"
    : "Piano keyboard off");
}

// sameSet avoids redrawing when nothing has changed, which at sixty frames a
// second across five staves is most of the time.
function sameSet(a, b) {
  if (a.size !== b.size) return false;
  for (const v of a) {
    if (!b.has(v)) return false;
  }
  return true;
}

const midiToHz = (m) => 440 * Math.pow(2, (m - 69) / 12);

/* ---------- the voices ---------- */

// A staff says what it sounds as, and this is where that becomes a sound.
//
// These are not samples and do not pretend to be: each family is built from
// the one or two things that actually tell it apart by ear — how fast the note
// arrives, whether it holds or dies away, and how much is going on above the
// fundamental. A flute is nearly a sine wave that fades in; a plucked string
// is bright at the start and gone by the end; brass arrives late and loud with
// the top opening up as it does. Those differences carry further than
// waveform names do.
//
// The families come from the server, from General MIDI by way of
// model.Instrument.Family, so adding an instrument needs nothing here.
const VOICES = {
  flute: {
    wave: "sine", partial: { wave: "triangle", gain: 0.12, ratio: 2 },
    attack: 0.06, decay: 0.05, sustain: 0.9, release: 0.08,
    cutoff: 3000, vibrato: { hz: 5, cents: 9, delay: 0.18 },
  },
  reed: {
    wave: "sawtooth", attack: 0.03, decay: 0.08, sustain: 0.72, release: 0.07,
    cutoff: 2200, vibrato: { hz: 5.5, cents: 7, delay: 0.25 },
  },
  brass: {
    wave: "sawtooth", attack: 0.05, decay: 0.09, sustain: 0.78, release: 0.06,
    // The brightness swells with the note, which is most of what says brass.
    cutoff: 1200, open: 3200,
  },
  bowed: {
    wave: "sawtooth", attack: 0.08, decay: 0.1, sustain: 0.8, release: 0.12,
    cutoff: 2600, vibrato: { hz: 5, cents: 12, delay: 0.3 },
  },
  plucked: {
    wave: "triangle", partial: { wave: "sawtooth", gain: 0.25, ratio: 1 },
    attack: 0.002, decay: 0.5, sustain: 0, release: 0.05, cutoff: 3500,
  },
  // Struck and left to ring. The hammer is softer than a plectrum, so the
  // attack is slower and there is no sawtooth at the fundamental to buzz
  // against it; the octave above gives it body instead. It keeps a little
  // sustain so the note lasts as long as it is written, rather than ringing
  // down to nothing halfway through — the decay here is capped at half the
  // note, and a whole note that stops after two beats is not a piano.
  piano: {
    wave: "triangle", partial: { wave: "sine", gain: 0.35, ratio: 2 },
    attack: 0.004, decay: 0.9, sustain: 0.16, release: 0.18, cutoff: 2400,
  },
  tuned: {
    wave: "sine", partial: { wave: "sine", gain: 0.3, ratio: 3 },
    attack: 0.001, decay: 0.35, sustain: 0.05, release: 0.06, cutoff: 5000,
  },
  sustained: {
    wave: "triangle", attack: 0.02, decay: 0.06, sustain: 0.8, release: 0.06,
    cutoff: 3000,
  },
};

// The kit.
//
// A drum is not a note. It has no pitch to speak of, it does not sustain, and
// what tells a snare from a kick is mostly how fast it dies away and how much
// of it is noise rather than tone. So these are built from the two things a
// drum is made of — a band of noise and a short falling tone — in the
// proportions that make each one recognisable.
//
// The keys are General MIDI percussion numbers, the same ones the server
// sends, so a drum part read out of a NoteWorthy or MusicXML file plays
// without anything in between.
const DRUMS = {
  35: { noise: 0.15, tone: 70, drop: 36, decay: 0.26, type: "lowpass", cut: 220 },  // acoustic kick
  36: { noise: 0.18, tone: 80, drop: 42, decay: 0.22, type: "lowpass", cut: 260 },  // kick
  37: { noise: 0.7,  tone: 420, drop: 300, decay: 0.07, type: "bandpass", cut: 1800 }, // side stick
  38: { noise: 0.85, tone: 190, drop: 90, decay: 0.17, type: "highpass", cut: 400 }, // snare
  40: { noise: 0.9,  tone: 210, drop: 100, decay: 0.13, type: "highpass", cut: 500 }, // electric snare
  41: { noise: 0.25, tone: 110, drop: 55, decay: 0.34, type: "lowpass", cut: 500 },  // low floor tom
  43: { noise: 0.25, tone: 135, drop: 65, decay: 0.32, type: "lowpass", cut: 600 },  // high floor tom
  45: { noise: 0.25, tone: 165, drop: 80, decay: 0.30, type: "lowpass", cut: 700 },  // low tom
  47: { noise: 0.25, tone: 200, drop: 95, decay: 0.28, type: "lowpass", cut: 800 },  // low-mid tom
  48: { noise: 0.25, tone: 240, drop: 110, decay: 0.26, type: "lowpass", cut: 900 }, // high-mid tom
  50: { noise: 0.25, tone: 290, drop: 130, decay: 0.24, type: "lowpass", cut: 1000 },// high tom
  42: { noise: 1,    tone: 0,   drop: 0,  decay: 0.055, type: "highpass", cut: 7000 }, // hi-hat closed
  44: { noise: 1,    tone: 0,   drop: 0,  decay: 0.07, type: "highpass", cut: 6500 }, // hi-hat pedal
  46: { noise: 1,    tone: 0,   drop: 0,  decay: 0.42, type: "highpass", cut: 6000 }, // hi-hat open
  49: { noise: 1,    tone: 0,   drop: 0,  decay: 1.5,  type: "highpass", cut: 4000 }, // crash
  51: { noise: 1,    tone: 0,   drop: 0,  decay: 0.65, type: "highpass", cut: 6500 }, // ride
  52: { noise: 1,    tone: 0,   drop: 0,  decay: 1.1,  type: "highpass", cut: 3500 }, // chinese
  53: { noise: 0.75, tone: 1200, drop: 0, decay: 0.5,  type: "highpass", cut: 5000 }, // ride bell
  55: { noise: 1,    tone: 0,   drop: 0,  decay: 0.55, type: "highpass", cut: 7000 }, // splash
  56: { noise: 0.3,  tone: 835, drop: 0,  decay: 0.28, type: "bandpass", cut: 2500 }, // cowbell
};

// noiseBuffer is the white noise every drum is partly made of. One buffer is
// made and shared: generating two seconds of random numbers for every hi-hat
// in a four-minute piece is thousands of times more work than reusing it.
let noise = null;
function noiseSource() {
  if (!noise) {
    const n = audio.sampleRate * 2;
    noise = audio.createBuffer(1, n, audio.sampleRate);
    const d = noise.getChannelData(0);
    for (let i = 0; i < n; i++) d[i] = Math.random() * 2 - 1;
  }
  const src = audio.createBufferSource();
  src.buffer = noise;
  src.loop = true;
  return src;
}

// hit plays one drum.
function hit(ev, start, master) {
  const k = DRUMS[ev.drum] || DRUMS[38];
  const gain = audio.createGain();
  const filter = audio.createBiquadFilter();
  filter.type = k.type;
  filter.frequency.value = k.cut;
  filter.Q.value = k.type === "bandpass" ? 2.5 : 0.8;

  const peak = (0.35 + 0.65 * ((ev.velocity ?? 90) / 127));
  const g = gain.gain;
  g.setValueAtTime(0, start);
  g.linearRampToValueAtTime(peak, start + 0.001);
  // A drum is decay and nothing else: no sustain to hold and no release to
  // taper, which is exactly what makes it read as a hit.
  g.exponentialRampToValueAtTime(0.0008, start + k.decay);

  if (k.noise > 0) {
    const src = noiseSource();
    const ng = audio.createGain();
    ng.gain.value = k.noise;
    src.connect(ng);
    ng.connect(filter);
    src.start(start);
    src.stop(start + k.decay + 0.05);
    voices.push(src);
  }
  if (k.tone > 0) {
    const osc = audio.createOscillator();
    osc.type = "sine";
    osc.frequency.setValueAtTime(k.tone, start);
    if (k.drop > 0) {
      // The pitch falling away is what makes a kick a kick rather than a
      // thump: the head tightens and lets go.
      osc.frequency.exponentialRampToValueAtTime(
        Math.max(20, k.tone - k.drop), start + k.decay * 0.7);
    }
    const tg = audio.createGain();
    tg.gain.value = 1 - k.noise * 0.6;
    osc.connect(tg);
    tg.connect(filter);
    osc.start(start);
    osc.stop(start + k.decay + 0.05);
    voices.push(osc);
  }

  filter.connect(gain);
  gain.connect(master);
}

// sound plays one event. Everything it makes stops by itself and is collected
// in `voices` so that pressing stop can cut it short.
/* ---------- playing without a soundfont ---------- */

// Served over a network there are no soundfonts to play through — they are
// files on somebody's machine — so the page builds the sound itself out of
// oscillators. One note is a handful of Web Audio nodes, and that is fine
// for a song and hopeless for a symphony: Beethoven's ninth is a hundred
// and thirty-two thousand notes and fifty-seven minutes long, and building
// all of it before the first note sounds means half a million nodes made up
// front. The browser either refuses or takes so long that the music has
// gone past by the time it starts.
//
// So the notes are built a few seconds ahead of the music and topped up as
// it goes, and the handles on the ones that have finished are let go. There
// are a few dozen nodes in hand at any moment rather than half a million,
// whatever the piece.

// scheduleAhead is how far in front of the music the notes are built, in
// seconds, and scheduleEvery how often that window moves forward.
//
// Two seconds is far more than the quarter of a second it takes to top up,
// so a browser busy with something else still has the next notes ready; and
// it is short enough that stopping is immediate, since nothing beyond it
// has been built.
const scheduleAhead = 2;
const scheduleEvery = 250;

let scheduleTimer = null;

// stopScheduling drops whatever was still to be built. What has already
// been scheduled is silenced separately, with everything else.
function stopScheduling() {
  if (scheduleTimer) clearInterval(scheduleTimer);
  scheduleTimer = null;
}

function scheduleOscillators(events, from, t0, master) {
  stopScheduling();

  // Only what is still to be heard: everything over before we came in is
  // nothing to build. Already in the order it is played — see
  // playbackData — so moving the window forward is a walk rather than a
  // search.
  const todo = events.filter((e) => e.start + e.dur > from);
  if (!todo.length) return;

  // The longest note in the piece, which is how long after building one it
  // may still be ringing — and so how long its handle has to be kept.
  let longest = 0;
  for (const e of todo) {
    if (e.dur > longest) longest = e.dur;
  }

  let next = 0;
  // Where the built notes reach to, so that handles on the ones that have
  // certainly finished can be let go rather than held for the whole piece.
  let marks = [];

  const tick = () => {
    // The music's own clock: where the piece has got to, plus the window.
    const until = audio.currentTime - t0 + from + scheduleAhead;
    while (next < todo.length && todo[next].start <= until) {
      const ev = todo[next++];
      if (ev.start >= from) {
        sound(ev, t0 + ev.start - from, master);
      } else {
        // A note already ringing when we come in: taken up part way, for
        // what is left of it, rather than struck again.
        sound({ ...ev, dur: ev.start + ev.dur - from }, t0, master);
      }
    }

    marks.push({ at: audio.currentTime, upto: voices.length });
    // Anything built longer ago than the longest note can last is over.
    const safe = audio.currentTime - longest - scheduleAhead - 1;
    let done = 0;
    while (marks.length && marks[0].at < safe) {
      done = marks[0].upto;
      marks.shift();
    }
    if (done > 0) {
      voices = voices.slice(done);
      marks = marks.map((m) => ({ at: m.at, upto: m.upto - done }));
    }

    if (next >= todo.length) stopScheduling();
  };

  tick();
  // A piece short enough to build in one go needs nothing to tick over it.
  if (next < todo.length) scheduleTimer = setInterval(tick, scheduleEvery);
}

/* ---------- the metronome ---------- */

// A click on every beat while the music plays.
//
// The same beats the View menu draws arrows over — both are counted in
// model.TimeSignature.BeatUnit, on the Go side, so a 6/8 jig clicks twice a
// bar and is marked twice a bar. A metronome that ticks somewhere the page
// does not show a beat is worse than none: the player trusts the click, and
// then the click and the score disagree.
//
// It is not an instrument of the score. It is scheduled alongside whatever is
// playing the notes — the soundfont or the oscillators, it makes no
// difference — into a gain of its own, so that its level is its own and it
// cannot be mistaken for something somebody wrote.

// metronomeBeats turns the bar timeline into the moments a click sounds.
//
// Each bar is divided by the number of beats the score says it holds, which
// is counted from the music in it rather than from the signature over it: a
// pickup is the bar where those differ, and a metronome that ticks a full bar
// through a one-beat pickup is three ticks of silence before the music.
function metronomeBeats(measures) {
  const out = [];
  for (const m of measures || []) {
    const beats = m.beats || 0;
    if (beats < 1 || !(m.dur > 0)) continue;
    const step = m.dur / beats;
    for (let i = 0; i < beats; i++) {
      // The first beat of a bar is the one you count from, so it is the one
      // that sounds different. A row of identical clicks tells you the
      // speed and not the place, and the place is the harder thing to keep.
      out.push({ at: m.start + i * step, strong: i === 0 });
    }
  }
  // The bars come in the order they are played, repeats and all, so the
  // clicks already do too.
  return out;
}

let metronomeTimer = null;

// stopMetronome drops whatever clicks were still to be built. What has been
// scheduled already is silenced with everything else, in silence().
function stopMetronome() {
  if (metronomeTimer) clearInterval(metronomeTimer);
  metronomeTimer = null;
}

// scheduleMetronome builds the clicks a window ahead of the music, the way
// the notes are built.
//
// A click is three Web Audio nodes and a symphony is fourteen thousand of
// them; built all at once that is the same wall the notes ran into.
function scheduleMetronome(measures, from, t0) {
  stopMetronome();
  if (!state.metronome) return;

  const beats = metronomeBeats(measures).filter((b) => b.at >= from);
  if (!beats.length) return;

  const dest = audio.createGain();
  // Under the music rather than over it. The click is there to be followed,
  // not listened to, and a metronome louder than the piece is one somebody
  // turns off.
  dest.gain.value = 0.5;
  dest.connect(audio.destination);

  let next = 0;
  const tick = () => {
    const until = audio.currentTime - t0 + from + scheduleAhead;
    while (next < beats.length && beats[next].at <= until) {
      const b = beats[next++];
      click(t0 + b.at - from, b.strong, dest);
    }
    if (next >= beats.length) stopMetronome();
  };

  tick();
  if (next < beats.length) metronomeTimer = setInterval(tick, scheduleEvery);
}

// click is one tick of the metronome.
//
// A short burst of a high tone with the edge taken off it, which is what a
// mechanical metronome sounds like and what carries over a piano without
// being part of it. Pitched rather than noisy on purpose: a noise burst
// disappears into a loud bar, and the thing has to be audible at the exact
// moment it is needed or it is no use at all.
function click(when, strong, dest) {
  const osc = audio.createOscillator();
  osc.type = "square";
  // The downbeat higher than the rest, which is the convention every
  // metronome with a bell follows.
  osc.frequency.value = strong ? 1600 : 1100;

  const gain = audio.createGain();
  const peak = strong ? 0.5 : 0.3;
  // Struck and gone: an attack short enough to be a click rather than a
  // beep, and a decay that is over well before the next beat at any speed
  // anybody plays at. Ramped and not switched, because a gain that jumps to
  // zero clicks a second time on its own.
  gain.gain.setValueAtTime(0.0001, when);
  gain.gain.exponentialRampToValueAtTime(peak, when + 0.001);
  gain.gain.exponentialRampToValueAtTime(0.0001, when + 0.05);

  osc.connect(gain);
  gain.connect(dest);
  osc.start(when);
  osc.stop(when + 0.06);
  // Collected with the notes so that stopping cuts the click short too.
  voices.push(osc);
}

// soundAsWritten plays the note that has just been written, where that is
// wanted.
//
// What it plays is the server's answer about the note it just wrote: the
// pitch it sounds at, through the part's transposition, or the drum the
// staff position names. The page works none of that out — see addSounding
// in edit.go.
//
// Through the editor's own oscillators rather than the soundfont, even
// where there is one. A note typed should be heard as it is typed, and the
// soundfont lives on the other side of a request that renders in blocks of
// nearly a second: by the time it answered, the next note would be written.
// The oscillators are in the page and start in a tenth of that.
//
// It is never part of the performance: a note sounded while writing is not
// scheduled, not collected with the voices, and stopping the score does not
// have to silence it, because it is over in under a second.
function soundAsWritten(wrote) {
  if (!wrote || !state.entrySound) return;
  if (state.playing) return; // the score is already making a noise
  // Nor while the microphone is listening, which would hear the note and
  // write it again.
  if (typeof voiceIn !== "undefined" && voiceIn.on) return;
  const drum = Number(wrote.drum) || 0;
  const midi = Number(wrote.midi);
  if (!drum && !Number.isFinite(midi)) return;
  try {
    wakeAudio();
    if (audio.state && audio.state !== "running") {
      // A context the browser has not let start yet. Nothing to say about
      // it: the score is still being written, and the first click on the
      // page will start it.
      void audio.resume();
      return;
    }
    const master = audio.createGain();
    // A touch under the level the oscillators play a score at, because
    // this is one note on its own and not a texture to be heard through.
    master.gain.value = 0.3;
    master.connect(audio.destination);
    // A second, whatever is being written.
    //
    // Not the note's own length. A semibreve at a slow tempo is four
    // seconds, and four seconds of sound for one keystroke is somebody
    // waiting for the program rather than hearing what they wrote. What
    // this is for is the pitch, and a second is plenty of it.
    const dur = entrySeconds;
    const at = audio.currentTime + 0.005;
    sound({
      midi: drum || midi, cents: drum ? 0 : Number(wrote.cents) || 0,
      dur, gate: 0.9, velocity: 96, family: wrote.family || "", drum,
    }, at, master);
    // The gain is let go once the note is over, rather than left hanging
    // off the destination for as long as the window is open.
    setTimeout(() => {
      try {
        master.disconnect();
      } catch (_) {
        /* already gone */
      }
    }, (dur + 0.5) * 1000);
  } catch (_) {
    // No audio in this browser, or it refused. Writing music does not
    // depend on hearing it.
  }
}

// entrySeconds is how long a note sounds when it is written, in seconds.
//
// One, for everything from a semiquaver to a semibreve. The written
// length is not used: it is the pitch somebody is listening for, and a
// semibreve at a slow tempo would hold the keyboard up for four seconds
// a note.
const entrySeconds = 1;

function sound(ev, start, master) {
  if (ev.drum) {
    hit(ev, start, master);
    return;
  }
  // Anything the score does not name is played as a piano, which is what a
  // keyboard with nothing else said about it should sound like. Sustained —
  // an organ — was the old answer, and a score that said nothing about its
  // instrument came out droning; plucked was the next one, and it buzzed.
  const v = VOICES[ev.family] || VOICES.piano;
  // A quarter tone is the key bent by its cents: MIDI has no key for it.
  const hz = midiToHz(ev.midi + (Number(ev.cents) || 0) / 100);

  // How much of its written length a note actually sounds is the marks on
  // it: staccato is short, tenuto is held to the end, a slurred note runs
  // into the next so the two are one breath. The server works that out and
  // sends it as the gate, because it is a question about music.
  //
  // Whatever the gate, two notes of the same pitch in a row have to be heard
  // as two. What separates them is not the silence between — a hair of it is
  // enough — but the attack at the front of each: a soft ramp makes the
  // second note sound like the first one still ringing. So a detached note
  // keeps at least that hair of silence, and a slurred one, whose gate is
  // over 1, overlaps what follows instead.
  let gap = ev.dur * (1 - (ev.gate > 0 ? ev.gate : 0.88));
  if (gap > 0) gap = Math.max(0.02, gap);
  const dur = Math.max(0.06, ev.dur - gap);

  const gain = audio.createGain();
  const filter = audio.createBiquadFilter();
  filter.type = "lowpass";
  filter.Q.value = 0.7;
  // Follow the pitch, so a high note is not duller than a low one.
  const cutoff = Math.min(audio.sampleRate / 2.5, Math.max(v.cutoff, hz * 4));
  filter.frequency.setValueAtTime(v.open ? Math.max(v.open * 0.4, hz * 3) : cutoff, start);
  if (v.open) {
    filter.frequency.linearRampToValueAtTime(
      Math.min(audio.sampleRate / 2.5, Math.max(v.open, hz * 5)),
      start + Math.min(0.12, dur * 0.4));
  }

  const made = [];
  const osc = audio.createOscillator();
  osc.type = v.wave;
  osc.frequency.setValueAtTime(hz, start);
  osc.connect(filter);
  made.push(osc);

  if (v.partial) {
    const p = audio.createOscillator();
    const pg = audio.createGain();
    p.type = v.partial.wave;
    p.frequency.setValueAtTime(hz * v.partial.ratio, start);
    pg.gain.value = v.partial.gain;
    p.connect(pg);
    pg.connect(filter);
    made.push(p);
  }

  // Vibrato starts a little after the note does, the way a player's does.
  if (v.vibrato && dur > v.vibrato.delay + 0.1) {
    const lfo = audio.createOscillator();
    const depth = audio.createGain();
    lfo.frequency.value = v.vibrato.hz;
    // Cents to hertz at this pitch.
    depth.gain.setValueAtTime(0, start);
    depth.gain.setValueAtTime(0, start + v.vibrato.delay);
    depth.gain.linearRampToValueAtTime(
      hz * (Math.pow(2, v.vibrato.cents / 1200) - 1), start + v.vibrato.delay + 0.15);
    lfo.connect(depth);
    for (const o of made) depth.connect(o.frequency);
    made.push(lfo);
  }

  // How loud, from the dynamic the server resolved.
  const peak = 0.3 + 0.7 * ((ev.velocity ?? 80) / 127);
  const attack = Math.min(v.attack, dur * 0.5);
  const decay = Math.min(v.decay, Math.max(0.01, (dur - attack) * 0.5));
  const release = Math.min(v.release, Math.max(0.01, dur * 0.35));
  const sustain = peak * v.sustain;

  const g = gain.gain;
  g.setValueAtTime(0, start);
  g.linearRampToValueAtTime(peak, start + attack);
  if (v.sustain === 0) {
    // Nothing holds it, so it rings down and the note ends when it is over.
    g.exponentialRampToValueAtTime(0.0005, start + Math.min(dur, decay));
  } else {
    g.linearRampToValueAtTime(sustain, start + attack + decay);
    g.setValueAtTime(sustain, Math.max(start + attack + decay, start + dur - release));
    g.linearRampToValueAtTime(0, start + dur);
  }

  filter.connect(gain);
  gain.connect(master);
  for (const o of made) {
    o.start(start);
    o.stop(start + dur + 0.05);
    voices.push(o);
  }
}

// playFromStart goes back to the top of the book before playing.
//
// A file of exercises holds many tunes and playing follows the one being
// looked at, so "play" means "play this one". Getting back to the first bar of
// the first tune should not mean scrolling up to find it and clicking.
async function playFromStart() {
  wakeAudio(); // in the gesture, before anything is awaited — see togglePlay
  stop();
  if ((state.info?.tunes?.length ?? 0) > 1 && (state.info?.current ?? 0) !== 0) {
    await selectTune(0);
  }
  scrollToTop();
  await play({ fromStart: true });
}

function scrollToTop() {
  const wrap = $("#canvas-wrap") || $("#canvas")?.parentElement;
  if (wrap && wrap.scrollTo) wrap.scrollTo({ top: 0, left: 0, behavior: "smooth" });
}

// play starts the music.
//
// From the note that is selected, if one is: having picked out the bar you
// are working on, hearing the piece from the top again is rarely what you
// wanted. Shift with the space bar still goes back to the beginning, and so
// does playing with nothing selected.
// startOfSelection is where in the performance whatever is picked up
// begins, or null when nothing is.
//
// A note carries the number the engraver gave it and the performance knows
// it by the same one, so it is found exactly. A bar has no number of its
// own, and neither has a cursor standing in one — and those are most of
// what anybody picks up. Without an answer for them, going to bar four
// hundred and pressing play started the piece from the top, which is never
// what somebody who has just gone to bar four hundred meant.
//
// Starting from the beginning is going to the beginning and pressing play,
// which is one gesture more than it was and the right way round: the common
// thing should be the easy one.
function startOfSelection(pb) {
  const sel = state.selection;
  const ref = state.multi.length ? orderedSelection()[0]?.ref : sel?.ref;
  if (ref !== null && ref !== undefined) {
    const ev = (pb.events || []).find((x) => x.ref === ref);
    if (ev) return ev.start;
  }
  if (!sel || sel.measure === null || sel.measure === undefined) return null;
  // The first time through: a bar inside a repeat is played more than once,
  // and the one being looked at is the first of them.
  //
  // Under a playing plan, the first time the staff the cursor is on is
  // played there. A staff that comes in at the third step has its bars
  // played twice before anybody plays them from it, and starting at the
  // first of those is starting in a step where the line being looked at is
  // silent — and, where a step nobody plays in follows, in front of half a
  // minute of nothing.
  const bars = (pb.measures || []).filter((x) => x.index === sel.measure);
  const m = bars.find((x) => planStepPlays(pb, x.step, sel.part)) || bars[0];
  return m ? m.start : null;
}

// planStepPlays says whether a staff is played in a step of the playing
// plan a performance follows. Steps are counted from one; with no plan
// every staff plays.
function planStepPlays(pb, step, part) {
  const st = step ? (pb.steps || [])[step - 1] : null;
  if (!st || part === null || part === undefined) return true;
  return !(st.silent || []).includes(part);
}

// planStepLabel is what is shown for the step being played: which of how
// many, what it is called, and that nobody plays in it where nobody does.
function planStepLabel(pb, step) {
  const steps = pb.steps || [];
  const st = step ? steps[step - 1] : null;
  if (!st) return "";
  const name = st.name || `${t("Step")} ${step}`;
  return `${step}/${steps.length} · ${name}`
    + (st.tacet ? ` — ${t("nobody plays")}` : "");
}

// showPlanStep puts the step being played beside the transport, or takes
// it away when step is nought. Written only when the step changes: it is
// asked on every frame.
let planStepShown = -1;
function showPlanStep(pb, step) {
  const at = pb && step ? step : 0;
  if (at === planStepShown) return;
  planStepShown = at;
  const el = $("#plan-step");
  if (!el) return;
  const text = at ? planStepLabel(pb, at) : "";
  el.textContent = text;
  el.hidden = !text;
  el.classList.toggle("tacet", !!(at && pb.steps[at - 1]?.tacet));
}

// play says what it is doing while it gets ready.
//
// Working out a performance and handing the first of it to the sound card
// takes a moment on a big score — a second or two on a symphony — and in
// that moment nothing happens at all, which is indistinguishable from the
// button not having worked. Gilbert waits a quarter of a second before
// appearing, so a score that starts at once never shows him.
async function play(opts) {
  busy("Getting ready to play…");
  try {
    return await playNow(opts);
  } finally {
    // Before the first sound rather than after the piece: what follows this
    // is scheduled, not waited on.
    idle();
  }
}

async function playNow(opts) {
  if (state.playing) stop();

  // Where a pause left off, if this is carrying on from one. Nothing about
  // resuming is up for discussion — not the place in the music and not, just
  // below, which tune is being played.
  const at = opts && opts.at > 0 ? opts.at : 0;

  // In a book, play the tune being looked at. Scrolling down to a tune and
  // pressing space is how somebody asks to hear it; without this the first
  // tune played instead, and since the cursor went with it the view jumped
  // back to the top of the book.
  //
  // A selection says which tune more precisely than the scroll position does,
  // so it wins — clicking a note in one tune and scrolling to another should
  // still play the note that was clicked.
  if (!(opts && opts.fromStart) && !at && !hasSelection()) {
    const seen = visibleTune();
    if (seen !== null && seen !== state.info?.current) {
      await selectTune(seen);
    }
  }

  // A plan that leaves a player a choice of staves is read afresh each
  // time Play is pressed — but not on carrying on from a pause, which is
  // the same playing.
  if (!at && typeof shufflePlan === "function") await shufflePlan();

  const pb = await playbackData();
  if (!pb || !pb.events || pb.events.length === 0) {
    status("Nothing to play");
    return;
  }

  // Where to begin. A note played more than once — anything inside a repeat
  // — is started at the first time through, which is the one being looked at.
  let from = 0;
  if (at) {
    // Carrying on from a pause wins over the selection: the selection has
    // not moved, and going back to it is the one thing resuming is not.
    from = at;
    // And a little before it: back to the start of the note that was
    // sounding when the music stopped.
    //
    // A pause lands wherever it lands, which is usually in the middle of a
    // note, and taking that note up from its middle strikes it halfway
    // through its own sustain — a sound nothing in the score asks for. The
    // note it goes back to is the last one to have started, so this is never
    // more than one note's worth of rewind, and it is what a player does
    // anyway. Anything still ringing from further back is taken up part way
    // as before: a held bass note would otherwise drag the whole piece back
    // to where it began.
    let began = -1;
    for (const ev of pb.events) {
      if (ev.start <= from && ev.start + ev.dur > from && ev.start > began) {
        began = ev.start;
      }
    }
    if (began >= 0) from = began;
    // A piece that has been edited since, or shortened, may no longer reach
    // that far. Then there is nothing to carry on from and the top is the
    // only sensible answer.
    if (from >= pb.duration) from = 0;
  } else if (!(opts && opts.fromStart)) {
    const at = startOfSelection(pb);
    if (at !== null) from = at;
  }
  // Whatever was paused has now been taken up or dropped on purpose.
  state.pausedAt = null;

  // The cursor is placed from the engraved positions, so they have to be in
  // hand before it can be shown — but they usually already are. They are
  // loaded when the score is opened and again after every edit, and nothing
  // else moves them. Asking for them again cost a round trip of every
  // clickable region in the score, which on a symphony is a hundred and
  // thirty-eight thousand of them and seventy megabytes: in the page, where
  // the core writing that out is WebAssembly, it was most of the wait
  // between pressing Play and hearing anything.
  if (!(state.hits || []).length) await loadHits();

  wakeAudio();
  await audio.resume();
  // Only where the context says outright that it is not running: a browser
  // that does not report a state at all is not a browser that is refusing.
  if (audio.state && audio.state !== "running") {
    // Say so rather than appear to play. A context that will not start is
    // silence that looks exactly like success: the cursor moves, the
    // noteheads light up, and nothing comes out.
    status("The browser will not let the sound start — click the score and try again");
    return;
  }

  const master = audio.createGain();
  master.connect(audio.destination);

  // The music first, the clock after: whatever rendering the first seconds
  // takes happens before there is a moment for them to be late for. See
  // startLive.
  const rendered = await startLive(from, master);

  const lead = 0.1;
  const t0 = audio.currentTime + lead;
  // The clock is kept in the score's own time, not in time since the button
  // was pressed, so everything downstream — the cursor, the highlight, the
  // end of the piece — needs no telling that it started in the middle.
  playAt = t0 - from;
  voices = [];

  let sounded = 0;
  for (const ev of pb.events) {
    if (ev.start + ev.dur > from) sounded++;
  }

  // Real instruments where there are any, and the oscillators where there
  // are not. Which one it is changes nothing else about playing: both end up
  // as sound scheduled against the same clock.
  master.gain.value = 1;
  if (rendered) {
    beginLive(t0);
  } else {
    master.gain.value = 0.22; // keep simultaneous notes from clipping
    scheduleOscillators(pb.events, from, t0, master);
  }
  // The click runs alongside whichever of those is playing the notes, on the
  // same clock and into a gain of its own. It is not one of the instruments.
  scheduleMetronome(pb.measures, from, t0);

  state.playing = true;
  // Starting is asking to be shown the music, so the page follows again
  // however it was left.
  userScrolled = false;
  followTop = null;
  // Starting anywhere but where we stopped means the walk down the bars has
  // to begin again rather than carry on from the last playing.
  cursorFrom = 0;
  $("#play-btn").classList.add("active");
  tellTabPlaying(true);
  const where = from > 0
    ? ` from bar ${(cursorAt(pb.measures, from)?.measure ?? 0) + 1}`
    : "";
  // What is making the sound, which until now the line did not say.
  //
  // There are two answers and they sound nothing alike: the recorded
  // instruments of a soundfont, or the oscillators the editor falls back
  // to when there is none — and a score played through the second sounds
  // wrong in a way that is easy to blame on the score. Naming the
  // soundfont also settles "which one is it using", which otherwise means
  // opening a dialog to find out.
  // And whether it is the plan being followed: staves that stay silent
  // and bars that come round again are otherwise a thing to wonder about.
  status(`Playing${where} with ${playingWith()} — `
    + `${sounded} notes at ${pb.tempo} bpm`
    + (pb.steps?.length ? ` — ${t("following the playing plan")}` : ""));

  // The cursor goes up before a note sounds, at the start of the music, so
  // pressing play is visibly answered even when the piece opens with rests —
  // Mozart's Introitus rests for nine bars before anyone sings.
  //
  // Not in a player, which lights the notes instead and has a clock
  // running in its own transport to answer the button. See follow.
  if (!state.player) makeCursor();
  const at0 = cursorAt(pb.measures, from);
  if (at0) {
    if (!state.player) moveCursor(at0);
    followCursor(at0);
  }
  follow(pb);
}

// playingWith is what is making the sound, in words.
//
// The soundfont by name where one is playing — live.font is what the core
// answered with when the performance began, so it is the bank actually
// being rendered through rather than whatever the settings say should be.
// Failing that, the editor's own voices, named as what they are: they are
// built from oscillators and do not pretend to be recordings, and somebody
// hearing a flute part as a sine wave is owed the reason.
function playingWith() {
  if (live && live.font) return live.font;
  return "the built-in voices";
}

// measureBox gives a measure's horizontal extent, shared by every staff
// showing it. The columns are aligned across parts by the engraver, so one
// range serves them all.
// measureBox is the box round one bar, across every staff it is drawn on.
//
// Taken from the index rather than by walking every region in the score:
// the playing cursor asks for this bar and the next one on every frame, and
// on a symphony a region is one of a hundred and thirty-eight thousand.
function measureBox(index) {
  let x0 = Infinity, x1 = -Infinity;
  let top = Infinity, bottom = -Infinity;
  for (const h of hitsIn(index)) {
    x0 = Math.min(x0, h.x0);
    x1 = Math.max(x1, h.x1);
    top = Math.min(top, h.staffTop);
    bottom = Math.max(bottom, h.staffTop + staffHeightOf(h));
  }
  if (x0 === Infinity) return null;
  return { x0, x1, top, bottom };
}

// How far down the bars the last search for the moment got. See cursorAt.
let cursorFrom = 0;

// cursorAt converts a moment into a place on the page.
//
// The cursor follows the timeline, not the notes. A score has one clock and
// many staves, each with its notes in different places, so a cursor built from
// note positions lurches backwards and forwards between parts. Walking the
// measures and sliding across each one keeps it moving the way a conductor's
// eye does.
function cursorAt(measures, now) {
  if (!measures || !measures.length) return null;

  // Walked on from where the last frame left off, not from the first bar.
  //
  // Starting at the beginning every time costs what the music has already
  // played: by the last movement of the ninth that is three thousand bars
  // looked at sixty times a second, and the following got heavier the
  // further in you went — worst exactly where the music is busiest.
  //
  // Playback only moves forward, so the next frame's bar is this one's or a
  // later one. A moment earlier than the last — somebody seeking, or a
  // repeat going back — starts the walk again. The bars are in playing
  // order, so their starts only ever increase even where their numbers do
  // not.
  if (cursorFrom >= measures.length || measures[cursorFrom].start > now) {
    cursorFrom = 0;
  }
  while (cursorFrom + 1 < measures.length &&
         measures[cursorFrom + 1].start <= now) {
    cursorFrom++;
  }
  const m = measures[cursorFrom];
  const box = measureBox(m.index);
  if (!box) return null;

  const f = m.dur > 0 ? Math.max(0, Math.min(1, (now - m.start) / m.dur)) : 0;
  return {
    x: cursorX(f, box, measureBox(m.index + 1)),
    top: box.top,
    bottom: box.bottom,
    measure: m.index,
  };
}

// cursorX turns a moment within a bar into a place along it.
//
// Linearly: the cursor crosses a bar at a steady rate, so it moves at the
// pace of the music rather than hurrying and dawdling between noteheads.
//
// It was briefly anchored to the notes instead, on the theory that the cursor
// should sit exactly on whatever is sounding. That cannot work while the
// engraver stretches each staff's bar by its own content: a half note on one
// staff and four eighths on another both fall halfway through the bar and are
// drawn at different places, so a list of anchors gathered across the staves
// and sorted by time has x values that do not increase. Interpolating through
// it walked the cursor backwards — small, but a cursor that ever goes
// backwards is worse than one that is a little ahead of a notehead.
//
// A steady rate is also the honest thing to draw. The cursor's job is to show
// where in the music you are, and that is a fact about time.
//
// The bar is crossed from its own start to where the next one begins, not to
// where its own music stops: a bar's region ends at its last notehead, and
// the barline and the air after it lie beyond. Stopping at the music left the
// cursor standing still at the end of every bar and then jumping the barline.
function cursorX(f, box, next) {
  let end = box.x1;
  // Only when the next bar really is to the right on the same staff line.
  // At the end of a system the next bar is back at the left margin, and the
  // cursor should finish this line rather than fly backwards across it.
  if (next && next.x0 > box.x0 && next.top === box.top) {
    end = next.x0;
  }
  return box.x0 + (end - box.x0) * f;
}

// systemSpan gives the vertical extent of every staff showing a measure, so
// the cursor can run the whole height of a system the way a conductor reads
// it, rather than sitting on one staff.
const STAFF_HEIGHT = 4;

// staffHeightOf is how tall one staff is, which is not always four spaces: a
// tablature has a line for each string. The engraver says, per staff; the
// constant is the answer for anything asked before a layout has arrived.
function staffHeightOf(hit) {
  return hit && hit.staffHeight > 0 ? hit.staffHeight : STAFF_HEIGHT;
}

function systemSpan(measure) {
  let top = Infinity;
  let bottom = -Infinity;
  for (const h of state.hits) {
    if (h.measure !== measure) continue;
    top = Math.min(top, h.staffTop);
    bottom = Math.max(bottom, h.staffTop + staffHeightOf(h));
  }
  if (top === Infinity) {
    // The measure is not on this page; fall back to the first system.
    const h = state.hits[0];
    if (!h) return null;
    return { top: h.staffTop, bottom: h.staffTop + staffHeightOf(h) };
  }
  return { top, bottom };
}

// eventIndex files a performance's events by the second each one begins in,
// and records how long the longest of them lasts.
//
// One bucket per second is fine enough: a frame then looks at the second it
// is in and at the few before it that could still be ringing, instead of at
// the whole piece.
function eventIndex(events) {
  const bins = new Map();
  let longest = 0;
  for (const ev of events || []) {
    const b = Math.floor(ev.start);
    const got = bins.get(b);
    if (got) got.push(ev);
    else bins.set(b, [ev]);
    if (ev.dur > longest) longest = ev.dur;
  }
  return { bins, longest };
}

// soundingAt is every event that could be ringing at a moment: the ones
// starting in this second and in the seconds a long note could reach across.
function soundingAt(when, at) {
  const out = [];
  const here = Math.floor(at);
  // A note cannot have started more than its own length ago and still be
  // sounding, so the longest note in the piece bounds how far back to look.
  const first = Math.floor(at - when.longest) - 1;
  for (let b = first; b <= here; b++) {
    const got = when.bins.get(b);
    if (got) out.push(...got);
  }
  return out;
}

// refIndex files a drawing's shapes by the number the engraver gave them.
//
// Lighting up a sounding note used to ask the drawing for the shapes with a
// given number, which on a symphony is an attribute selector run over nine
// hundred thousand of them — twice per note, sixty times a second. Filed
// once when the piece starts playing, it is a lookup.
//
// Built the first time it is asked for, because a score that is never played
// should not pay for it.
function refIndex() {
  // The shapes of each piece of the drawing, so that a piece arriving or
  // leaving costs only itself.
  //
  // Not a rebuild of the whole index: on a score long enough to be drawn in
  // pieces, the whole index is every shape on several screenfuls of
  // fifty-three staves, and rebuilding it each time a piece arrived — which
  // while the music plays is every few seconds — would cost more than the
  // search it was there to avoid.
  const map = new Map();      // ref -> the shapes carrying it
  const perTile = new Map();  // a piece of the drawing -> the refs in it
  let gen = -1;
  let host = null;
  const none = [];

  const take = (el) => {
    const refs = [];
    for (const n of el.querySelectorAll("[data-ref]")) {
      const k = n.getAttribute("data-ref");
      const got = map.get(k);
      if (got) got.push(n);
      else map.set(k, [n]);
      refs.push(k);
    }
    perTile.set(el, refs);
  };

  const drop = (el) => {
    for (const k of perTile.get(el) || []) {
      const got = map.get(k);
      if (!got) continue;
      // Whatever is still on the page. A shape in a piece that has been
      // taken away is no longer connected to it, which is the cheapest
      // true test there is and needs no bookkeeping of its own.
      const left = got.filter((n) => n.isConnected);
      if (left.length) map.set(k, left);
      else map.delete(k);
    }
    perTile.delete(el);
  };

  const sync = () => {
    const svg = currentSVG();
    if (!svg) return false;
    if (host !== svg) {
      // A different drawing altogether — another tune, or the score drawn
      // again from scratch. Nothing filed about the old one is any use.
      map.clear();
      perTile.clear();
      host = svg;
    }
    if (gen === drawGen && perTile.size > 0) return true;
    gen = drawGen;

    // The pieces on the page now. A score short enough to be drawn whole
    // has none, and is one piece: itself.
    const now = new Set();
    for (const g of tileEls.values()) {
      if (g) now.add(g);
    }
    if (now.size === 0) now.add(svg);

    for (const el of [...perTile.keys()]) {
      if (!now.has(el) || !el.isConnected) drop(el);
    }
    for (const el of now) {
      if (!perTile.has(el)) take(el);
    }
    return true;
  };

  const index = (ref) => {
    if (!sync()) return none;
    return map.get(String(ref)) || none;
  };
  // Whether the drawing has changed since this index last looked, so that
  // whoever is using it can put back anything it had marked on the shapes
  // that have gone.
  index.stale = () => gen !== drawGen;
  return index;
}

// follow moves the cursor and lights up whichever notehead is sounding. The
// engraver and the playback builder number elements identically, so an
// event's ref finds its glyph directly.
function follow(pb) {
  const total = pb.duration;
  // The events filed by the second they start in, and how long the longest
  // note in the piece lasts.
  //
  // What is sounding has to be worked out for every frame, and asking it of
  // every event in the performance means walking the whole piece sixty
  // times a second: Beethoven's ninth is a quarter of a million events, so
  // the question took longer to answer than the frame it was asked for and
  // playing it stopped dead. Filed by second, a frame looks at the handful
  // of events that could still be ringing.
  const when = eventIndex(pb.events);
  // And the glyphs filed by the number the engraver gave them, so that
  // lighting one up is a lookup rather than a search of the whole drawing.
  // It finds the drawing for itself each time: a long score is drawn a
  // screenful at a time, so the drawing is replaced underneath playback as
  // it moves along, and a list made from the one that has gone points at
  // nothing.
  const byRef = refIndex();

  const tick = () => {
    const now = playedSeconds();
    const shown = Math.max(0, Math.min(now, total));
    $("#clock").textContent = clock(shown);

    // And the harmonics panel, if it is open: while the music is playing
    // the moment it shows is wherever the cursor has got to. Asked at most
    // a few times a second — the answer cannot change faster than the notes
    // do, and the panel is read rather than watched.
    if (state.harm?.open) {
      state.harm.following = true;
      state.harm.at = shown;
      if (performance.now() - harmAsked > 200) {
        harmAsked = performance.now();
        void refreshHarmonics();
      }
    }

    // Where the cursor is, from the clock rather than from any one staff.
    const pt = cursorAt(pb.measures, shown);
    // And which step of the playing plan that bar is in, where there is
    // one. cursorAt has just found the bar.
    if (pb.steps) showPlanStep(pb, pb.measures[cursorFrom]?.step || 0);
    if (pt) {
      // Drawn, except in a player.
      //
      // The line crosses each bar at a steady rate because that is what
      // time does, and the engraver spaces a bar by what is in it — so
      // the two agree at the barlines and nowhere in between. The line
      // leaves the barline while the first notehead is still a little to
      // the right of it, and has overtaken by the middle of the bar. The
      // editor wants it anyway: it is the one thing on the page that says
      // where you are in the music rather than which note is sounding,
      // and it is where playing will pick up from if you pause.
      //
      // A player wants neither. The sounding noteheads are already lit,
      // exactly, on every staff at once — so the line adds nothing except
      // a second opinion about the same moment, and a reader watching the
      // two disagree believes the one that is wrong. See cursorX.
      if (!state.player) moveCursor(pt);
      followCursor(pt);
      lastMeasure = pt.measure;
    }

    // And which notes are sounding, which is not the same question: a note
    // keeps ringing after the cursor has moved past its head.
    //
    // Notes, plural. A score has as many lines as it has players and they
    // sound together — that is what a score is. Lighting up only the first
    // one found showed a Requiem for five voices as a solo.
    const sounding = new Set();
    let lead = null;
    for (const ev of soundingAt(when, shown)) {
      if (shown >= ev.start && shown < ev.start + ev.dur) {
        sounding.add(ev.ref);
        if (lead === null || ev.part === fingering.staff) lead = ev;
      }
    }
    // A piece of the score drawn since the last frame is new paper and
    // carries no marks. What is sounding may not have changed, so nothing
    // below would touch it, and the note being played would go dark and
    // stay dark for as long as it rang — which on a score long enough to be
    // drawn in pieces is from the first scroll onwards.
    const redrawn = byRef.stale();
    if (redrawn) current = new Set();

    if (redrawn || !sameSet(sounding, current)) {
      for (const ref of current) {
        if (sounding.has(ref)) continue;
        for (const n of byRef(ref)) n.classList.remove("playing");
      }
      // What has just come in is what gets a ring: a note held across thirty
      // frames was struck once, and should say so once.
      let struck = 0;
      for (const ref of sounding) {
        if (current.has(ref)) continue;
        for (const n of byRef(ref)) {
          n.classList.add("playing");
          // A tutti chord is fifty-four rings in one instant, which is a lot
          // of drawing for something nobody can pick out anyway. Past a
          // certain number the colour says it on its own.
          //
          // And nothing rings for paper that has only just been drawn: the
          // notes on it were struck a while ago and are merely still
          // sounding, so a ring there would be a second strike.
          if (!redrawn && struck < 24) ringAt(n);
        }
        struck++;
      }
      current = sounding;
      if (lead) updateFingering(lead);
    }
    // And the keys going down on the piano along the bottom, where it is
    // showing: every note sounding, whatever staff it is on.
    if (playKeys.on) {
      const down = new Map();
      for (const ev of soundingAt(when, shown)) {
        if (shown >= ev.start && shown < ev.start + ev.dur && ev.midi !== undefined) {
          if (!down.has(ev.midi)) down.set(ev.midi, ev.part || 0);
        }
      }
      lightPlayKeys(down);
    }

    if (now >= total + 0.3) {
      stop();
      window.dispatchEvent(new CustomEvent("gscore:ended"));
      // A page that embeds a scale or an exercise often wants it to go round
      // again, so the learner can keep playing along without reaching for
      // the mouse.
      if (state.loop) setTimeout(() => { if (state.loop) void play(); }, 400);
      return;
    }
    rafID = requestAnimationFrame(tick);
  };
  rafID = requestAnimationFrame(tick);
}

let lastMeasure = null;

// removeCursors takes every playback cursor off the page — the one being
// tracked, and any that is there without being tracked, which is the way
// this goes wrong.
function removeCursors() {
  cursorEl?.remove();
  cursorEl = null;
  currentSVG()?.querySelectorAll("rect.cursor").forEach((r) => r.remove());
}

function makeCursor() {
  const svg = currentSVG();
  if (!svg) return;
  // Take away whatever cursor is already on the page before putting one up.
  //
  // Playing used to be preceded by a stop, which removed it, so appending
  // was safe. Pausing keeps the cursor where it is on purpose — it is the
  // sign of where the music will pick up — and carrying on then left the old
  // one behind: a pale bar at every place the piece had ever been paused.
  removeCursors();
  cursorEl = document.createElementNS("http://www.w3.org/2000/svg", "rect");
  cursorEl.setAttribute("class", "cursor");
  // A height from the start, or there is nothing to see until the first note.
  cursorEl.setAttribute("width", String(Math.max(2, state.zoom * 0.22)));
  cursorEl.setAttribute("height", String(7 * state.zoom));
  cursorEl.setAttribute("x", "-100");
  cursorEl.setAttribute("y", "0");
  svg.appendChild(cursorEl);
  lastMeasure = null;
}

// moveCursor puts the bar at a point, spanning every staff of the system.
//
// It puts the cursor back first when it has gone. The cursor is a rect inside
// the drawing, and a redraw replaces the drawing whole — so zooming while the
// music was playing left this holding an element that was no longer in the
// document, and the cursor vanished until playback was restarted. Checking
// here rather than at each redraw covers every way the drawing can be
// replaced, which is several and will be more.
function moveCursor(pt) {
  if (!pt) return;
  if (!cursorEl || !cursorEl.isConnected) {
    makeCursor();
    // The lit noteheads went with the old drawing as well, and the next tick
    // only repaints them when the chord changes — so forget which were lit
    // and let it light them again.
    current = new Set();
    if (!cursorEl) return;
  }
  const z = state.zoom;
  // A little above the top staff and below the bottom one, so it reads as one
  // line through the whole system.
  cursorEl.setAttribute("x", String((pt.x - 0.2) * z));
  cursorEl.setAttribute("y", String((pt.top - 1.5) * z));
  cursorEl.setAttribute("width", String(Math.max(2, z * 0.22)));
  cursorEl.setAttribute("height", String((pt.bottom - pt.top + 3) * z));
}

// cursorLead is how far across the view the cursor is held, as a fraction of
// its width. A third leaves most of a screen of music ahead of it.
const cursorLead = 0.32;

// tuneOffsetY is how far down the canvas the current tune's drawing starts.
//
// In a book every tune is engraved on its own and the drawings are stacked,
// so a position out of the engraver is measured from the top of its own tune
// and not from the top of the page. Scrolling to it without adding this took
// the view to the top of the first tune whichever one was playing — which
// looks exactly like playback having lost its place.
function tuneOffsetY() {
  if (!state.showAll) return 0;
  const svg = currentSVG();
  const wrap = $("#canvas-wrap");
  if (!svg || !wrap) return 0;
  return svg.getBoundingClientRect().top - wrap.getBoundingClientRect().top + wrap.scrollTop;
}

// visibleTune is the tune the canvas is showing, or null outside a book.
//
// With the whole book on screen the keyboard has no way of knowing which tune
// somebody means, so it means the one they are looking at. Scrolling down to
// the last tune and pressing space used to play the first one.
function visibleTune() {
  if (!state.showAll) return null;
  const wrap = $("#canvas-wrap");
  if (!wrap) return null;
  const view = wrap.getBoundingClientRect();
  const mid = view.top + view.height / 2;

  let best = null;
  let bestGap = Infinity;
  for (const block of $$("#canvas .tune")) {
    const r = block.getBoundingClientRect();
    // A tune across the middle of the view wins outright; otherwise the one
    // whose edge is nearest to it, so a tune taller or shorter than the
    // window is still chosen the way it looks.
    const gap =
      r.top <= mid && r.bottom >= mid
        ? 0
        : Math.min(Math.abs(r.top - mid), Math.abs(r.bottom - mid));
    if (gap < bestGap) {
      best = Number(block.dataset.tune);
      bestGap = gap;
    }
  }
  return best;
}

// ringAt leaves a ring at a notehead as it speaks.
//
// The colour says which notes are sounding; the ring says they started
// together, which on a score of many staves is the thing the eye cannot get
// from colour alone — fifty-four red heads look the same whether they were
// struck as a chord or arrived one at a time.
//
// Drawn and thrown away: it is a moment, not a state. Nothing reads it back,
// so it is put straight into the drawing and taken out when the animation
// says it is over — or shortly after, for a browser that never ran it and so
// never says so.
function ringAt(el) {
  const svg = currentSVG();
  if (!svg) return;

  // Where the notehead is, read off the shape rather than measured.
  //
  // getBBox is a measurement, and a measurement forces the browser to work
  // out the layout of the whole drawing before it can answer. On a
  // screenful of Beethoven's ninth that is twenty thousand shapes, and a
  // tutti chord asks for it two dozen times in one frame — which is the
  // playback going from smooth to stepping. A notehead is a glyph set at a
  // place, and the place is written on it.
  const x = Number(el.getAttribute("x"));
  const y = Number(el.getAttribute("y"));
  if (!Number.isFinite(x) || !Number.isFinite(y)) return;

  // A notehead is about one staff space tall and a little wider, and the
  // staff space is what the drawing is scaled by.
  const space = state.zoom || 8;

  const c = document.createElementNS("http://www.w3.org/2000/svg", "circle");
  c.setAttribute("class", "ping");
  c.setAttribute("cx", x + space * 0.58);
  c.setAttribute("cy", y - space * 0.1);
  c.setAttribute("r", Math.max(2.2, space * 0.5));
  svg.appendChild(c);

  const gone = () => c.remove();
  c.addEventListener("animationend", gone);
  setTimeout(gone, 1200);
}

// followCursor keeps the music ahead of the cursor on screen.
//
// The view is locked to the cursor and moves with it, every frame, the way a
// side-scrolling game's camera is locked to the player. What it replaces
// waited until the cursor had nearly left the screen and then jumped the view
// forward, which meant the notes about to be played were the ones you could
// not see — exactly backwards for reading along.
//
// Going back at a repeat needs nothing special. The cursor itself goes back
// to the bar the repeat opens at, because playback follows the written
// repeats, and the view follows the cursor.
function followCursor(pt) {
  const wrap = $("#canvas-wrap");
  if (!wrap || !pt) return;
  const z = state.zoom;
  const off = tuneOffsetY();

  // Hands off while the page is being moved by the person reading it.
  //
  // Setting a scroll offset does not merely move the page: it ends whatever
  // scrolling was already under way, momentum and all. Following sets the
  // sideways offset on every frame, so a two-finger scroll down the staves
  // was being cancelled sixty times a second — the gesture arrived, moved
  // the page a hair, and was killed before it could carry. From the chair
  // it looks as though the score will not scroll at all while it plays,
  // which is exactly what it was reported as.
  //
  // So for a moment after each gesture the music does not touch the page.
  // When the reader stops, following picks the cursor up again.
  if (readerIsScrolling()) return;

  const max = Math.max(0, wrap.scrollWidth - wrap.clientWidth);
  const want = Math.min(max, Math.max(0, pt.x * z - wrap.clientWidth * cursorLead));
  // Set rather than animated: it is already a frame at a time, and asking
  // for a smooth scroll sixty times a second makes each one fight the last.
  //
  // Only when it would move. Writing a scroll offset is not free even when
  // the number is the one already there: it ends whatever scrolling is
  // under way, which on a wrapped score is the smooth scroll down to the
  // next system that this function asked for a frame ago. Written every
  // frame, it cancelled that scroll before it could start, over and over
  // — so a wrapped score in a frame never moved, and the music played on
  // off the bottom of it while the reader scrolled by hand.
  if (Math.abs(wrap.scrollLeft - want) >= 1) wrap.scrollLeft = want;

  // Down the page the music does not move continuously — it steps from one
  // system to the next — so this moves only when the cursor has left the
  // one in view.
  const top = pt.top * z + off;
  const bottom = pt.bottom * z + off;
  // Whether a whole system fits in the room there is.
  const fits = bottom - top <= wrap.clientHeight;

  // Nothing to bring into view when the music is deeper than the window.
  //
  // A system of fifty-three staves is eight thousand pixels of it and the
  // window holds nine hundred, so no scroll position shows the cursor's
  // whole band. Taking the top of the band as the thing to show instead
  // pinned the page to the first few staves of the score for the whole
  // piece.
  //
  // There is no right answer to pick here: which of fifty-three staves to
  // watch is a decision, and it is the reader's. So the page is left where
  // they put it.
  //
  // A player is the other case, and the rule above turned it into a bug.
  // Its frame is sized to about one system on purpose — that is what an
  // embedded score opens at — so the band and the room for it are within a
  // few pixels of each other, and which side of this test a given score
  // falls on is a coin toss. A three-staff exercise in a frame nine pixels
  // too short stopped following at the first system and left the reader
  // scrolling by hand through a piece that was playing. And there is no
  // decision of the reader's to protect: there is nothing to edit, nothing
  // else on the screen, and one system is all the frame was ever going to
  // hold. So it follows anyway, and shows the top of the system.
  if (!fits && !state.player) return;

  // Whether the music is on screen, which is a different question when it
  // is taller than the screen: then the top of the system is as much of it
  // as any scroll position can show, and asking for all of it is a test
  // that never passes — which would leave following switched off from the
  // first time the reader touched the page.
  const inView = fits
    ? top >= wrap.scrollTop && bottom <= wrap.scrollTop + wrap.clientHeight
    : top >= wrap.scrollTop && top < wrap.scrollTop + wrap.clientHeight;
  if (inView) {
    // The music is on screen. Whatever you were looking at, you are looking
    // at it again, so following takes over from here.
    userScrolled = false;
    followTop = null;
    return;
  }
  // Out of view, which is either the music having moved on or you having
  // gone to look at something else. Only the first is ours to answer.
  if (userScrolled) return;

  // A little of the system above the fold, so it does not sit hard against
  // the top edge.
  //
  // Less of it where the system is already taller than the view, because
  // every pixel spent above it is a pixel of music lost — but not none:
  // what is measured here is the top staff *line*, and the ledger lines
  // and slurs of a high passage are drawn above that. At nothing the
  // flute's top notes were scrolled off the top of the frame, which is
  // the one part of a solo nobody wants cut.
  //
  // On a phone, only the room the notes above the top staff need. A third
  // of the window is right for a page, where the next system follows
  // below; a phone's strip has no next system, and a third of a phone was
  // a band of white between the menus and the music.
  const lead = fits
    ? (typeof onPhone === "function" && onPhone() ? phoneLead * z : wrap.clientHeight * 0.3)
    : Math.min(wrap.clientHeight * 0.15, 4 * z);
  const target = Math.max(0, top - lead);
  // Asked for once per move, not once per frame.
  //
  // A smooth scroll takes a few hundred milliseconds to arrive, and for the
  // first of them the cursor is still outside the view that is on its way —
  // so this asked for the same scroll again on the next frame, and the one
  // after, each request restarting the easing from wherever the last had
  // got to. The view crept towards the new system instead of going to it,
  // and because the easing began again every frame it was always slowest
  // just as it should have been arriving. Sideways has never had the
  // problem, for the reason written above it: it is set, not animated.
  if (followTop !== null && Math.abs(followTop - target) < 1) return;
  followTop = target;
  // A phone's strip goes once, at once. Eased, the scroll down to it was
  // ended partway by the sideways following above, which sets the offset
  // every frame and so ends any scroll under way; part of the way was
  // enough for the strip to count as in view, and it was left there,
  // with the bottom staff under the status bar.
  if (typeof onPhone === "function" && onPhone()) {
    wrap.scrollTop = target;
    return;
  }
  wrap.scrollTo({ top: target, behavior: "smooth" });
}

// Whether the page belongs to the music or to the person reading it.
//
// Following drags the page to wherever the cursor is. That is what you want
// while you are watching it play and exactly what you do not want the moment
// you look somewhere else — the other staves of a big score, the bar you are
// about to fix — because the cursor is then out of view by definition and
// every frame drags you back to it.
//
// So scrolling up or down yourself takes the page off following, and
// bringing the music back into view puts it back on, without anything to
// press either way. Sideways is not affected: the strip is one long line and
// the cursor has to be kept on screen or there is nothing to watch.
let userScrolled = false;

// When the reader last moved the page themselves.
//
// Separate from userScrolled, which is about whether to follow down the
// page at all. This is about not writing to the page while a gesture is
// still in flight, whichever way it is going: a write ends the gesture.
let readerScrolledAt = 0;

// readerQuiet is how long after a gesture the music leaves the page alone.
//
// Long enough to cover the gaps between the events of one continuous
// scroll — a trackpad sends them in bursts — and short enough that letting
// go hands the page back to the music within about a page turn.
const readerQuiet = 400;

function readerIsScrolling() {
  return performance.now() - readerScrolledAt < readerQuiet;
}

// Where the view was last sent, so that one move down the page is one
// scroll and not one on every frame of it. See followCursor.
let followTop = null;

// setupFollowRelease watches for the scrolling being somebody's own.
//
// The gestures, not the scroll event: following sets scrollLeft on every
// frame, so by the time it is a scroll event there is no telling whose it
// was.
function setupFollowRelease() {
  const wrap = $("#canvas-wrap");
  if (!wrap) return;
  const mine = (e) => {
    // Any gesture at all means the page is theirs for the moment, sideways
    // included: a write would end that one too.
    readerScrolledAt = performance.now();
    // A sideways swipe is not looking away.
    if (e.type === "wheel" && !e.deltaY) return;
    if (state.playing) userScrolled = true;
  };
  wrap.addEventListener("wheel", mine, { passive: true });
  wrap.addEventListener("touchmove", mine, { passive: true });
}


// silence takes the sound and the clock down and leaves everything else
// where it is.
//
// Stopping and pausing both do this much. What divides them is what becomes
// of the place in the music: stopping forgets it, pausing keeps it.
function silence() {
  if (rafID) cancelAnimationFrame(rafID);
  rafID = null;
  endLive();
  // Nothing more is to be built. Without this the window went on filling
  // itself after the music had been stopped, and the piece played on.
  stopScheduling();
  // And the clicks, which are built on a window of their own: stopped
  // without this, the music went quiet and the metronome kept going.
  stopMetronome();
  for (const v of voices) {
    try {
      v.stop();
    } catch (_) {
      /* already finished */
    }
  }
  voices = [];
  const svg = currentSVG();
  // Clear every notehead that was lit, on every staff, and any ring still
  // on its way out — stopping should leave the page still, not fading.
  svg?.querySelectorAll(".playing").forEach((n) => n.classList.remove("playing"));
  svg?.querySelectorAll("circle.ping").forEach((n) => n.remove());
  current = new Set();
  state.playing = false;
  // The harmonics panel goes back to following what is picked up: with
  // nothing playing, the moment it should show is the one being written.
  if (state.harm) {
    state.harm.following = false;
    if (state.harm.open) void refreshHarmonics();
  }
  $("#play-btn").classList.remove("active");
  tellTabPlaying(false);
}

// stop goes back to the beginning.
function stop() {
  silence();
  // The keys come up: the music is over. Not on a pause, which is where
  // somebody learning a passage stops to look at the hands — the keys of
  // the chord they stopped on stay down until playing carries on.
  lightPlayKeys(new Map());
  state.pausedAt = null;
  removeCursors();
  lastMeasure = null;
  $("#clock").textContent = "0:00";
  showPlanStep(null, 0);
}

// pause holds the music where it is, so that playing again carries on from
// there rather than starting the piece over.
//
// The cursor stays on the page and the clock keeps its reading. They are the
// only sign of where the music will pick up; taking them away leaves a paused
// score looking exactly like a stopped one, and then the next keypress is a
// guess.
function pause() {
  if (!state.playing) return;
  // The clock is kept in the score's own time, so this is a place in the
  // music and not a length of time since a button was pressed — which is
  // what makes it something playing can be handed back.
  const at = playedSeconds();
  silence();
  state.pausedAt = Math.max(0, at);
  state.pausedSel = selectionKey();
  status(lastMeasure === null
    ? `Paused at ${clock(state.pausedAt)}`
    : `Paused at bar ${lastMeasure + 1} — ${clock(state.pausedAt)}`);
}

// togglePlay is the one thing the space bar, the play button and an embedding
// page all reach, so that pausing and carrying on cannot mean one thing in
// one place and something else in another.
function togglePlay() {
  // Wake the sound up here, in the keypress or the click itself, before
  // anything at all is awaited.
  //
  // A browser only lets a page start making sound from something the user
  // did, and the permission belongs to that one turn of the event loop:
  // await anything — the playback, the engraved positions — and it is gone.
  // play() asks the context to resume well after both, which works only
  // because the context is usually running already from the last time. Let
  // it go idle, as stopping and leaving it a while does, and the resume
  // quietly does nothing: the notes are scheduled on a context that is not
  // running and the piece plays in silence.
  wakeAudio();
  if (state.playing) {
    pause();
    return undefined;
  }
  // Clicking a different note while paused is a new instruction and not a
  // resume: playing from what is selected is what clicking a note and
  // pressing the space bar has always meant, and being paused should not
  // quietly take that away.
  const moved = selectionKey() !== state.pausedSel;
  return play({ at: moved ? null : state.pausedAt });
}

// selectionKey is what is selected, as one short string, for telling whether
// it is still what it was.
function selectionKey() {
  const s = state.selection;
  if (!s) return "";
  return [s.part, s.measure, s.at, s.ref ?? "", state.multi.length].join(":");
}

function clock(sec) {
  const m = Math.floor(sec / 60);
  const s = Math.floor(sec % 60);
  return m + ":" + String(s).padStart(2, "0");
}

/* ---------- full screen ---------- */

// Giving the whole display to the score.
//
// This is a browser's own full screen, not a window the program manages, so
// it works wherever gscore is opened as a page — including the one published
// from the repository. A page can only ask for it from a real click, which is
// why there is no way to start up in it.
function fullscreenElement() {
  return document.fullscreenElement || document.webkitFullscreenElement || null;
}

async function toggleFullscreen() {
  try {
    if (fullscreenElement()) {
      const exit = document.exitFullscreen || document.webkitExitFullscreen;
      await exit.call(document);
      return;
    }
    const el = document.documentElement;
    const enter = el.requestFullscreen || el.webkitRequestFullscreen;
    if (!enter) {
      status("This window cannot go full screen");
      return;
    }
    await enter.call(el);
  } catch (err) {
    // A native window may refuse; the window's own controls still work.
    tellRefusal("Could not go full screen: " + (err && err.message ? err.message : err));
  }
}

function setupFullscreen() {
  const sync = () => {
    const on = !!fullscreenElement();
    document.body.classList.toggle("fullscreen", on);
    $("#fs-label").textContent = on ? "Leave full screen" : "Full screen";
    $("#fs-btn").textContent = on ? "⤡" : "⤢";
    $("#fs-btn").title = (on ? "Leave full screen" : "Full screen") + " (F)";
  };
  document.addEventListener("fullscreenchange", sync);
  document.addEventListener("webkitfullscreenchange", sync);
  $("#fs-btn").addEventListener("click", toggleFullscreen);
  sync();
}

/* ---------- misc ---------- */

function status(msg) {
  // A message of its own replaces whatever the pointer was saying.
  hintWas = null;
  $("#status").textContent = msg;
}

// askedBy is how the command now running was asked for: "pointer" for a
// click, "menu" for the application's own menu bar, "window" for a key
// pressed in one of the editor's windows, and "keys" for one pressed on
// the score or a key played on a MIDI keyboard.
//
// It is what a refusal is shown by: see tellRefusal.
let askedBy = "";

function setupAskedBy() {
  // In the capturing phase, so it is known before whatever the press does.
  const pointer = () => { askedBy = "pointer"; };
  window.addEventListener("pointerdown", pointer, true);
  // And the click itself, for the ones no pointer made: a menu entry
  // chosen by a script is clicked without one.
  window.addEventListener("click", pointer, true);
  window.addEventListener("keydown", (e) => {
    askedBy = e.target?.closest?.("dialog") ? "window" : "keys";
  }, true);
}

// tellRefusal says something asked for was not done, and why.
//
// In the status line, always. And in a window of its own where the asking
// was a choice from a menu, a click or an answer given in a window: the
// status line is one line of small type at the foot of the screen, and a
// barline that was asked to go and did not looked as though the menu entry
// had done nothing — the reason was there all along and nobody saw it.
//
// Not for what is typed. A note the bar has no room for, an arrow key at
// the end of the piece, a key played on a MIDI keyboard: those come many
// to the second with the eyes on the music, and a window to dismiss
// after each would stop the writing every time.
function tellRefusal(msg) {
  status(msg);
  if (askedBy !== "pointer" && askedBy !== "menu" && askedBy !== "window") return;
  // One window, and it is busy: the question it is asking comes first.
  if ($("#ask")?.open) return;
  // "Could not remove it: the meter changes there" is a heading and a
  // reason. What the server said on its own is all reason.
  msg = String(msg || "").trim();
  let title = t("That could not be done"), note = msg;
  if (msg.startsWith("Could not")) {
    const cut = msg.indexOf(": ");
    title = cut < 0 ? msg : msg.slice(0, cut);
    note = cut < 0 ? "" : msg.slice(cut + 2);
  }
  if (note) note = note[0].toUpperCase() + note.slice(1);
  void tellThat({ title, note });
}
