/*
 * app-review.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Marking bars while checking a score, and the assistant.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- marking bars while checking a score ---------- */

// reviewBars is every bar a review mark goes on: the bars picked up by their
// bands, the bars of the notes picked up, or the bar the cursor stands in.
function reviewBars() {
  const sel = state.selection;
  const out = new Map();
  const add = (part, measure) => out.set(`${part}:${measure}`, { part, measure });
  if (sel?.bar) for (const b of selectedBars(sel)) add(b.part, b.measure);
  for (const m of state.multi) add(m.part, m.measure);
  for (const m of sel?.boxed || []) {
    if (m.item.part !== undefined && m.item.measure !== undefined) {
      add(m.item.part, m.item.measure);
    }
  }
  if (!out.size && sel && sel.measure !== undefined) add(sel.part ?? 0, sel.measure);
  return [...out.values()];
}

const reviewWords = { good: "good", check: "to check", fix: "to fix" };

// setReview marks the bars picked up as good, to check again or to fix, or
// takes the mark off ("none").
//
// A score is checked against its source a bar at a time, over more than one
// sitting; the marks are what say on the next day which bars were already
// found right. They are tinted behind the music on the screen only, and
// saved with the score. See review.go.
async function setReview(what) {
  const bars = reviewBars();
  if (!bars.length) {
    status("Pick a bar first — click the band over it, or a note in it");
    return;
  }
  const res = await fetch("/api/review?" + new URLSearchParams({
    review: what, bars: bars.map((b) => `${b.part}:${b.measure}`).join(","),
  }), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not mark it: " + (await res.text()).trim());
    return;
  }
  // Marking a bar with the marks hidden would look like nothing happened.
  if (what !== "none" && !state.review.show) await showReviews(true, true);
  await refreshScore();
  const nums = [...new Set(bars.map((b) => barNumberOf(b.measure)))];
  const which = (nums.length === 1 ? "Bar " : "Bars ") + nums.join(", ");
  status(what === "none" ? `${which}: mark taken off`
                         : `${which} marked ${reviewWords[what]}`);
}

// eraseReviews takes every review mark off the score, for when the checking
// is done. An edit like any other, so Undo puts them back.
async function eraseReviews() {
  if (!state.reviews.length) {
    status("No bar is marked");
    return;
  }
  const res = await fetch("/api/review?review=none&all=1", { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not erase them: " + (await res.text()).trim());
    return;
  }
  const d = await res.json().catch(() => ({}));
  await refreshScore();
  const n = d.changed || 0;
  status(`${n} ${n === 1 ? "mark" : "marks"} erased — Undo brings them back`);
}

// showReviews shows or hides the tints, and remembers which for next time.
async function showReviews(on, quiet = false) {
  state.review.show = !!on;
  markViewTicks();
  markSelection();
  try {
    await fetch("/api/settings?reviewMarks=" + (on ? "1" : "0"), { method: "POST" });
  } catch (_) {
    /* still holds for this session */
  }
  if (!quiet) status(on ? "Review marks shown" : "Review marks hidden");
}

// drawReviews tints each marked bar in its mark's colour, behind the music.
//
// The band over the staff the bar is on, as tall as the staff and a little
// more: on the screen alone, so nothing printed or exported carries it.
function drawReviews(svg) {
  svg.querySelectorAll("rect.review-band").forEach((n) => n.remove());
  if (!state.review.show || !state.reviews.length) return;
  const z = state.zoom;
  for (const r of state.reviews) {
    const hit = (state.hitsByBar?.get(r.measure) || []).find((h) => h.part === r.part);
    if (!hit) continue;
    const top = hit.staffTop - 1;
    const height = staffHeightOf(hit) + 2;
    const band = document.createElementNS("http://www.w3.org/2000/svg", "rect");
    band.setAttribute("class", "review-band");
    band.setAttribute("x", String(hit.x0 * z));
    band.setAttribute("y", String(top * z));
    band.setAttribute("width", String((hit.x1 - hit.x0) * z));
    band.setAttribute("height", String(height * z));
    band.style.fill = state.review.colours[r.review] || "transparent";
    svg.insertBefore(band, svg.firstChild);
  }
}

// reviewColoursDialog picks the colour of each mark.
async function reviewColoursDialog() {
  const dlg = $("#reviewcolours");
  const list = $("#reviewcolours-list");
  const send = async (colours) => {
    const res = await fetch("/api/settings?" + new URLSearchParams({
      reviewColours: JSON.stringify(colours),
    }), { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not change the colours");
      return;
    }
    const now = await res.json().catch(() => ({}));
    if (now.reviewColours) state.review.colours = { ...now.reviewColours };
    draw();
    markSelection();
  };
  const draw = () => {
    list.innerHTML = "";
    for (const mark of ["good", "check", "fix"]) {
      const row = document.createElement("label");
      row.className = "tempo-bar";
      const says = document.createElement("span");
      says.textContent = t({ good: "Good", check: "To check", fix: "To fix" }[mark]);
      row.appendChild(says);
      const pick = document.createElement("input");
      pick.type = "color";
      pick.value = state.review.colours[mark] || "#000000";
      // On change, as for the note colours: one choice, one round trip.
      pick.onchange = () => {
        void send({ ...state.review.colours, [mark]: pick.value });
      };
      row.appendChild(pick);
      list.appendChild(row);
    }
  };
  draw();
  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  if (answer === "reset") await send({});
  status("Ready");
}

async function noteColoursDialog() {
  const dlg = $("#notecolours");
  const on = $("#notecolours-on");
  const list = $("#notecolours-list");

  let now = await (await fetch("/api/settings")).json().catch(() => ({}));
  let colours = { ...(now.noteColours || {}) };

  // Sent as the whole palette, the way the key bindings are: the server
  // takes a complete set, and nothing in between is a half-written palette.
  const send = async (params) => {
    const res = await fetch("/api/settings?" + new URLSearchParams(params),
                            { method: "POST" });
    if (!res.ok) {
      tellRefusal("Could not change the colours");
      return;
    }
    now = await res.json().catch(() => now);
    colours = { ...(now.noteColours || {}) };
    state.colourNotes = !!now.colourNotes;
    markViewTicks();
    draw();
    await refreshScore();
  };

  const draw = () => {
    on.checked = !!now.colourNotes;
    list.innerHTML = "";
    for (const letter of NOTE_LETTERS) {
      const row = document.createElement("label");
      row.className = "tempo-bar";
      const says = document.createElement("span");
      says.textContent = letter;
      row.appendChild(says);
      const pick = document.createElement("input");
      pick.type = "color";
      pick.value = colours[letter] || "#000000";
      // On change and not on input: dragging round a colour wheel fires
      // every few pixels, and each one is a round trip and a redrawn
      // score. The colour follows the pointer in the picker itself either
      // way, so nothing is lost by waiting for the choice.
      pick.onchange = () => {
        colours[letter] = pick.value;
        void send({ noteColours: JSON.stringify(colours) });
      };
      row.appendChild(pick);
      list.appendChild(row);
    }
  };

  on.onchange = () => void send({ colourNotes: on.checked ? "1" : "0" });
  draw();

  const answer = await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve(dlg.returnValue);
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  // An empty palette is how the server is told to go back to its own
  // colours, which is the same way an empty set of bindings works.
  if (answer === "reset") await send({ noteColours: "{}" });
  status("Ready");
}

// settingsPage is the page of the settings shown last, so that the window
// opens where it was left: somebody changing two things on one page in an
// afternoon should not have to find the page twice.
let settingsPage = "general";

// showSettingsPage turns to one page of the settings window.
//
// By a class and not the hidden attribute, because hidden is already what
// says a part of the window does not apply here at all (no tabs to open
// movements in, no assistant): one attribute for two meanings, and turning
// to a page would bring back a part that should not be there.
function showSettingsPage(name) {
  const tabs = $$("#settings .settings-tabs [data-page]");
  // A page whose tab is not offered here is no page to open on.
  if (!tabs.some((b) => b.dataset.page === name && !b.hidden)) name = "general";
  settingsPage = name;
  for (const b of tabs) {
    const on = b.dataset.page === name;
    b.setAttribute("aria-selected", on ? "true" : "false");
    b.tabIndex = on ? 0 : -1;
  }
  for (const p of $$("#settings .settings-page")) {
    p.classList.toggle("shown", p.dataset.page === name);
  }
}

// settingsTabs draws the tabs and makes them turn the pages, once.
//
// The drawings are the menu's own, from MENU_DRAWINGS, so a page looks like
// the entries it gathers. The arrow keys move along the row, which is what a
// row of tabs does everywhere else.
function settingsTabs() {
  const row = $("#settings .settings-tabs");
  if (!row || row.dataset.ready) return;
  row.dataset.ready = "1";
  for (const b of row.querySelectorAll("[data-page]")) {
    const body = MENU_DRAWINGS[b.dataset.drawing];
    if (body) b.insertAdjacentHTML("afterbegin", menuDrawing(body));
    b.addEventListener("click", () => showSettingsPage(b.dataset.page));
  }
  row.addEventListener("keydown", (e) => {
    if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
    const shown = [...row.querySelectorAll("[data-page]")].filter((b) => !b.hidden);
    const at = shown.findIndex((b) => b.dataset.page === settingsPage);
    const next = shown[(at + (e.key === "ArrowRight" ? 1 : shown.length - 1)) % shown.length];
    if (!next) return;
    e.preventDefault();
    showSettingsPage(next.dataset.page);
    next.focus();
  });
  // The settings that are a dialog of their own are opened from here as
  // they are from the menu: the same command, so there is one of each.
  for (const b of $$("#settings [data-setting-action]")) {
    b.addEventListener("click", async () => {
      await action(b.dataset.settingAction);
      showPlayLag();
    });
  }
}

// showPlayLag says what the sound delay is set to, beside its button.
function showPlayLag() {
  const out = $("#setting-play-lag");
  if (out) out.textContent = `${state.playLag || 0} ms`;
}

async function settingsDialog() {
  const dlg = $("#settings");
  settingsTabs();
  const pdf = $("#setting-score-pdf");
  const hear = $("#setting-entry-sound");
  const recover = $("#setting-offer-recovery");
  const langBox = $("#setting-lang");
  const scan = $("#setting-scan");
  const scanCmd = $("#setting-scan-command");
  const now = await (await fetch("/api/settings")).json().catch(() => ({}));
  pdf.checked = now.scorePDF !== false;
  // Whether the file keeps its versions. Turned off, the warning under the
  // box says what goes with it, there and then: it is the one setting here
  // that loses something.
  const history = $("#setting-score-history");
  if (history) {
    history.checked = now.scoreHistory !== false;
    const warn = () => {
      $("#setting-score-history-warning").hidden = history.checked;
    };
    warn();
    history.onchange = warn;
  }
  // How often a copy of a changed score is kept without being asked: on
  // this computer, and so whatever the box above says about the file.
  const autosave = $("#setting-autosave");
  if (autosave) autosave.value = String(Number(now.autosave ?? 30) || 0);
  if (hear) hear.checked = now.entrySound !== false;
  if (recover) recover.checked = now.offerRecovery !== false;

  // The settings that are also on a menu take effect as they are changed,
  // through the same calls the menu makes, so the menu's tick and the box
  // here cannot disagree.
  const guide = $("#setting-first-score");
  if (guide) {
    guide.checked = now.firstScore !== false;
    guide.onchange = () => void firstScoreShowAtStart(guide.checked);
  }
  const meter = $("#setting-track-barlines");
  if (meter) {
    meter.checked = state.trackBarlines !== false;
    meter.onchange = () => void setTrackBarlines(meter.checked);
  }
  const marks = $("#setting-review-marks");
  if (marks) {
    marks.checked = !!state.review.show;
    marks.onchange = () => void showReviews(marks.checked);
  }
  const size = $("#setting-ui-scale");
  if (size) {
    size.innerHTML = "";
    for (const v of UI_SCALES) {
      const o = document.createElement("option");
      o.value = String(v);
      o.textContent = v === 1 ? t("Designed size") : Math.round(v * 100) + "%";
      size.append(o);
    }
    size.value = String(UI_SCALES.find((v) => Math.abs(v - state.uiScale) < 1e-6) ?? 1);
    size.onchange = () => void setUIScale(Number(size.value));
  }
  showPlayLag();
  // How a file of several movements is opened: asked, until it is said here
  // or in the question itself.
  const movements = $("#setting-movements");
  if (movements) movements.value = now.movements || "ask";
  if (scan) {
    // What reads scanned pages, and what was found to do it with.
    scan.value = now.scanReader || "cpu";
    scanCmd.value = now.scanCommand || "";
    const ownCommand = () => {
      const own = scan.value === "custom";
      scanCmd.hidden = !own;
      $("#setting-scan-command-label").hidden = !own;
    };
    ownCommand();
    scan.onchange = ownCommand;
    const eng = now.scanEngine || {};
    $("#setting-scan-status").textContent = eng.command
      ? `${t("Found")}: ${eng.command} (${eng.source})`
      : eng.error || "";
  }
  const ai = (state.info || {}).aiAssistant ? await loadAssistantSettings() : null;

  if (langBox) {
    langBox.innerHTML = "";
    // "Automatic" first, because it is right nearly always and is what
    // somebody who has never thought about it already has.
    const auto = document.createElement("option");
    auto.value = "auto";
    auto.textContent = t("Automatic (your browser’s)");
    langBox.append(auto);
    for (const l of LANGUAGES) {
      const o = document.createElement("option");
      o.value = l.code;
      // Each language named in itself, so somebody looking for their own
      // finds it without reading English first.
      o.textContent = l.name;
      langBox.append(o);
    }
    langBox.value = languageChoice();
  }

  showSettingsPage(settingsPage);
  await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve();
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });

  const want = langBox ? langBox.value : languageChoice();
  const p = new URLSearchParams({ scorePDF: pdf.checked ? "1" : "0", lang: want });
  if (hear) {
    p.set("entrySound", hear.checked ? "1" : "0");
    // Held here as well as written away, because this one is read on every
    // keystroke and reading it back off the server each time would be a
    // request per note.
    state.entrySound = hear.checked;
  }
  if (recover) p.set("offerRecovery", recover.checked ? "1" : "0");
  if (history) {
    p.set("scoreHistory", history.checked ? "1" : "0");
    state.scoreHistory = history.checked;
  }
  if (autosave) p.set("autosave", autosave.value);
  if (movements) {
    p.set("movements", movements.value);
    state.movementsOpen = movements.value;
  }
  if (scan) {
    p.set("scanReader", scan.value);
    // The command is kept while another choice is tried, so only what is
    // typed under "a command of my own" is sent.
    if (scan.value === "custom") p.set("scanCommand", scanCmd.value.trim());
  }
  await fetch("/api/settings?" + p.toString(), { method: "POST" });
  if (ai) await saveAssistantSettings();
  if (want !== languageChoice()) {
    await chooseLanguage(want);
    return;
  }
  status(pdf.checked
    ? "Saved scores will carry a PDF — rename one .pdf to read it anywhere"
    : "Saved scores will hold the music only");
}

/*
 * The assistant
 *
 * A box beside the score that asks a language model for bars. The words go
 * to the server with the score, and the bars come back written in; the
 * window only shows what was asked and what the server said about it.
 */

// toggleChat opens or puts away the chat prompt.
function toggleChat() {
  const on = document.body.classList.toggle("chat");
  const tick = $("#chat-tick");
  if (tick) tick.textContent = on ? "✓" : "";
  if (on) $("#chat-prompt").focus();
}

// chatSay adds a line to the log: what was asked, what was answered, or
// what went wrong.
function chatSay(kind, text) {
  const log = $("#chat-log");
  const p = document.createElement("p");
  p.className = "chat-" + kind;
  p.textContent = text;
  log.append(p);
  log.scrollTop = log.scrollHeight;
  return p;
}

// chatOffer puts a button under a message in the chat: the next step,
// offered rather than left for somebody to work out and type.
function chatOffer(p, label, run) {
  const b = document.createElement("button");
  b.className = "chat-offer";
  b.textContent = label;
  b.addEventListener("click", () => {
    b.disabled = true;
    void run();
  });
  p.append(document.createElement("br"), b);
  const log = $("#chat-log");
  log.scrollTop = log.scrollHeight;
  return b;
}

// carryOnPrompt is what is asked to carry on a request that stopped partway:
// the request itself, and where the music already written ends.
function carryOnPrompt(asked, next) {
  return `Carry on with what you were writing. The request was: \u201c${asked}\u201d. ` +
    `It is written up to bar ${next - 1}; continue from bar ${next}, ` +
    `writing only the bars still missing.`;
}

// chatBusy is the request on its way, so it can be stopped.
let chatBusy = null;

// chatHistory is what has been asked, oldest first, for bringing back with
// the arrow keys the way a shell does. Kept in the browser's store so it
// is there next time the window opens; if that store is not there it is
// kept for the session.
let chatHistory = [];
let chatAt = 0; // where the arrows are in it; history.length is the box
try {
  chatHistory = JSON.parse(localStorage.getItem("gscore.chat") || "[]");
  if (!Array.isArray(chatHistory)) chatHistory = [];
} catch (_) { /* no store, or nothing in it */ }
chatAt = chatHistory.length;

function rememberAsked(prompt) {
  if (chatHistory[chatHistory.length - 1] !== prompt) chatHistory.push(prompt);
  if (chatHistory.length > 50) chatHistory = chatHistory.slice(-50);
  chatAt = chatHistory.length;
  try { localStorage.setItem("gscore.chat", JSON.stringify(chatHistory)); } catch (_) { /* no store */ }
}

// chatRecall moves through what was asked: up is earlier, down is later,
// and past the latest is the empty box again. Only from the first line of
// the box going up and the last going down, so the arrows still move
// through a long request being written.
function chatRecall(box, dir) {
  const before = box.value.slice(0, box.selectionStart);
  const after = box.value.slice(box.selectionEnd);
  if (dir < 0 && before.includes("\n")) return false;
  if (dir > 0 && after.includes("\n")) return false;
  const at = chatAt + dir;
  if (at < 0 || at > chatHistory.length) return false;
  chatAt = at;
  box.value = at === chatHistory.length ? "" : chatHistory[at];
  box.selectionStart = box.selectionEnd = box.value.length;
  return true;
}

// chatProgress is what the log says while the answer arrives: the time,
// and how much music has come — the bars go onto the page as they do.
function chatProgress(wait, began, p) {
  const secs = Math.round((Date.now() - began) / 1000);
  let said = `${t("Writing…")} ${secs}s`;
  if (p && p.bars > 0) {
    said += ` · ${p.bars} ${p.bars === 1 ? t("bar") : t("bars")}`;
    if (p.voices > 1) said += ` × ${p.voices} ${t("voices")}`;
    if (p.placed) said += ` · ${t("on the page")}`;
  } else if (p && (p.chars > 0 || p.thinking)) {
    said += ` · ${t("thinking it over")}`;
  }
  if (p && p.prose) said += `\n${p.prose}`;
  // Where the reasoning has got to, for a model that shows it: the end
  // of it, which is what is being thought now.
  else if (p && p.thinking && !(p.bars > 0)) said += `\n${p.thinking}`;
  wait.textContent = said;
}

// askAssistant sends what is in the box and reports what came of it.
//
// A model takes its time — a minute for a few bars of a band, more for
// fifty — so while it does the log counts the seconds and says how much
// has arrived, the bars appear on the page as they come, and the Write
// button is a Stop button. Stopping ends the request on the server too,
// which ends its request to the service and takes the half-written bars
// off the page.
async function askAssistant(again) {
  if (chatBusy) {
    chatBusy.abort();
    return;
  }
  const box = $("#chat-prompt");
  // again is a request offered by the chat itself — carrying on from where
  // the last one stopped — with the bar it is to be written from.
  const prompt = again ? again.prompt : box.value.trim();
  if (!prompt) return;
  const original = again?.original || prompt;
  const send = $("#chat-send");
  chatSay("you", prompt);
  if (!again) {
    rememberAsked(prompt);
    box.value = "";
  }
  const wait = chatSay("wait", t("Writing…"));
  const began = Date.now();
  let latest = null;
  const clock = setInterval(() => chatProgress(wait, began, latest), 1000);
  chatBusy = new AbortController();
  send.textContent = t("Stop");
  status("Asking the assistant…");
  let redrawn = 0;
  try {
    const q = new URLSearchParams({ prompt });
    if (again?.bar) q.set("bar", String(again.bar));
    const res = await fetch("/api/assistant/compose?" + q,
      { method: "POST", signal: chatBusy.signal });
    if (!res.ok) {
      chatSay("err", (await res.text()).trim());
      status("The assistant could not write that");
      return;
    }
    // A line at a time as they come: progress, then done or error.
    let done = null, failed = null, kept = null, overflow = false;
    for await (const line of readLines(res.body)) {
      let msg;
      try { msg = JSON.parse(line); } catch (_) { continue; }
      // Something the server is doing about the request, said as it
      // happens: asking again with less of the score, say.
      if (msg.progress?.note) chatSay("wait", msg.progress.note);
      if (msg.progress) {
        latest = msg.progress;
        chatProgress(wait, began, latest);
        // The page shows what has been put on it so far.
        if (latest.placed && latest.placed !== redrawn) {
          redrawn = latest.placed;
          void refreshScore();
        }
      }
      if (msg.done) done = msg.done;
      if (msg.error) {
        failed = msg.error;
        kept = msg.kept || null;
        overflow = !!msg.overflow;
      }
    }
    if (failed || !done) {
      chatSay("err", failed || t("The assistant answered with nothing"));
      status("The assistant could not write that");
      if (redrawn || kept) await refreshScore();
      chatGuide(original, kept, overflow);
      return;
    }
    let said = done.whole
      ? `${t("Rewrote the score:")} ${done.bars} ${done.bars === 1 ? t("bar") : t("bars")}`
      : `${t("Wrote")} ${done.bars} ${done.bars === 1 ? t("bar") : t("bars")} ${t("from bar")} ${done.at}`;
    chatSay("them", (done.prose ? done.prose + "\n" : "") + said + ".");
    await refreshScore();
    status(said);
  } catch (e) {
    chatSay("err", e.name === "AbortError" ? t("Stopped.") : String(e));
    status("The assistant was stopped");
    if (redrawn) await refreshScore();
  } finally {
    clearInterval(clock);
    wait.remove();
    chatBusy = null;
    send.textContent = t("Write");
  }
}

// chatGuide says what can be done after a request that did not finish: what
// was kept of it, and the next step, as a button where there is one.
function chatGuide(original, kept, overflow) {
  if (kept) {
    const last = kept.at + kept.bars - 1;
    const p = chatSay("them",
      `${t("Kept what was written before it stopped:")} ` +
      `${kept.bars} ${kept.bars === 1 ? t("bar") : t("bars")} ` +
      `(${t("bars")} ${kept.at}\u2013${last}). ${modKeyName()}Z ${t("takes them off.")}`);
    chatOffer(p, `${t("Continue from bar")} ${kept.next}`, () =>
      askAssistant({ prompt: carryOnPrompt(original, kept.next), bar: kept.next, original }));
    return;
  }
  if (overflow) {
    chatSay("them",
      t("The score is sent with every request, and this one did not fit. " +
        "Ask for fewer bars at a time \u2014 \u201cthe next 8 bars\u201d \u2014 " +
        "or pick a model with a larger context in Settings. " +
        "Everything asked and answered is kept in ~/.gscore/ai.log."));
  }
}

// readLines reads a stream as the lines it holds, as they arrive.
async function* readLines(body) {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let rest = "";
  for (;;) {
    const { value, done } = await reader.read();
    if (done) break;
    rest += decoder.decode(value, { stream: true });
    const lines = rest.split("\n");
    rest = lines.pop();
    for (const line of lines) if (line.trim()) yield line;
  }
  if (rest.trim()) yield rest;
}

// loadAssistantSettings fills the settings dialog's assistant section.
async function loadAssistantSettings() {
  const s = await (await fetch("/api/assistant/settings")).json().catch(() => null);
  if (!s) return null;
  $("#setting-ai-provider").value = s.provider || "local";
  $("#setting-ai-url").value = s.baseURL || "";
  $("#setting-ai-key").value = s.apiKey || "";
  $("#setting-ai-model").value = "";
  $("#setting-ai-timeout").value = String(s.timeout || 10);
  // The list holds what is known: the model in use, until the service
  // has been asked for the rest.
  fillAssistantPick(s.model ? [s.model] : [], s.model || "");
  $("#setting-ai-status").textContent = "";
  showAssistantDefault(s.defaults || {});
  $("#setting-ai-provider").onchange = () => showAssistantDefault(s.defaults || {});
  $("#setting-ai-list").onclick = listAssistantModels;
  // Picking from the list is the choice; typing a name overrides it.
  $("#setting-ai-pick").onchange = () => { $("#setting-ai-model").value = ""; };
  return s;
}

// fillAssistantPick puts models in the list, with one of them chosen.
function fillAssistantPick(models, chosen) {
  const pick = $("#setting-ai-pick");
  pick.innerHTML = "";
  if (!models.length) {
    const o = document.createElement("option");
    o.value = "";
    o.textContent = t("(the service's default)");
    pick.append(o);
  }
  for (const m of models) {
    const o = document.createElement("option");
    o.value = m;
    o.textContent = m;
    pick.append(o);
  }
  pick.value = models.includes(chosen) ? chosen : (models[0] || "");
}

// showAssistantDefault puts the service's own address in the box as a
// hint, so an empty address says what it means.
function showAssistantDefault(defaults) {
  const url = $("#setting-ai-url");
  url.placeholder = defaults[$("#setting-ai-provider").value] || "";
}

function assistantForm() {
  const typed = $("#setting-ai-model").value.trim();
  return {
    provider: $("#setting-ai-provider").value,
    baseURL: $("#setting-ai-url").value.trim(),
    apiKey: $("#setting-ai-key").value.trim(),
    model: typed || $("#setting-ai-pick").value,
  };
}

async function saveAssistantSettings() {
  const q = new URLSearchParams(assistantForm());
  // How long to wait, in whole minutes between one and two hours.
  const mins = Math.round(Number($("#setting-ai-timeout")?.value));
  if (mins >= 1) q.set("timeout", String(Math.min(120, mins)));
  await fetch("/api/assistant/settings?" + q, { method: "POST" });
}

// listAssistantModels asks the service what it has, with what is typed
// rather than what is saved, so a key can be tried before it is kept.
async function listAssistantModels() {
  const out = $("#setting-ai-status");
  out.textContent = t("Asking…");
  const f = assistantForm();
  delete f.model;
  const res = await fetch("/api/assistant/models?" + new URLSearchParams(f));
  if (!res.ok) {
    out.textContent = (await res.text()).trim();
    return;
  }
  const { models } = await res.json();
  // The whole list, with the model in use still chosen if it is in it.
  fillAssistantPick(models, assistantForm().model);
  out.textContent = models.length
    ? `${models.length} ${t("models listed")}`
    : t("The service listed no models");
}

// chooseLanguage puts the interface into a language and keeps the choice.
//
// Kept in two places: the settings file, which is where a desktop build
// remembers things, and the browser's own store, which is the only one a
// page served from a web server has. Whichever answers first is read at
// startup, and they are written together so they cannot disagree.
async function chooseLanguage(choice) {
  setLanguage(choice);
  try {
    localStorage.setItem("lang", choice);
  } catch (_) {
    // A private window may refuse. The setting on the server still holds.
  }
  applyLanguage();
  status(t("The language the menus and panels are written in."));
}

// applyLanguage puts every word on the page into the language in force.
//
// The markup, then the parts built from tables: the palette is drawn from
// its own list and the menus carry the names of the keystrokes, and neither
// is in the page until script puts it there.
function applyLanguage() {
  document.documentElement.lang = currentLanguage();
  translateDOM(document.body);
  buildPalette(paletteAction);
  markTools();
  syncMenuKeys();
  syncMenuIcons();
}

// startLanguage settles which language the interface opens in.
//
// What somebody asked for, if they ever did; otherwise whatever the browser
// asks for. The server is asked first because that is where a desktop build
// keeps it, and the browser's own store answers when there is no server
// setting — a page on the web has no settings file behind it.
async function startLanguage(now) {
  let choice = (now && now.lang) || "";
  if (!choice) {
    try {
      choice = localStorage.getItem("lang") || "";
    } catch (_) {
      choice = "";
    }
  }
  setLanguage(choice || "auto");
  document.documentElement.lang = currentLanguage();
  translateDOM(document.body);
}

// ask puts one question and returns the answer, or null if it was dismissed.
//
// It replaces prompt(), which does not exist in a native window: the web
// views used by the desktop builds implement no JavaScript dialog delegate,
// so prompt() quietly returns null and whatever asked for the value does
// nothing at all.
function ask({ title, label, value = "", note = "", options = null,
               search = false, many = false, secret = false }) {
  const dlg = $("#ask");
  const input = $("#ask-input");
  const select = $("#ask-select");
  const filter = $("#ask-filter");
  // A password is typed unseen.
  input.type = secret ? "password" : "text";

  $("#ask-title").textContent = title;
  $("#ask-label").textContent = label;
  $("#ask-note").textContent = note;
  $("#ask-note").hidden = !note;

  const useList = Array.isArray(options) && options.length > 0;
  // A list long enough to scroll gets a search box. A hundred and twenty-eight
  // instruments is not a list you read, it is one you look something up in.
  const useFilter = useList && (search || options.length > 12);
  input.hidden = useList;
  select.hidden = !useList;
  filter.hidden = !useFilter;

  const asOption = (o) => ({
    value: typeof o === "string" ? o : o.value,
    label: typeof o === "string" ? o : o.label,
    // A heading to gather this one under. Options carrying one are drawn
    // in groups; a list where nothing carries one is drawn flat, as it
    // always was.
    group: typeof o === "string" ? "" : (o.group || ""),
    // An option that is a thing to do rather than a thing to choose.
    // Picking it answers the question there and then: "Download
    // another…" is not an answer to "play through which soundfont", it
    // is the next window, and making somebody press OK to get to it is
    // a press that decides nothing.
    now: typeof o === "string" ? false : !!o.now,
  });
  const all = useList ? options.map(asOption) : [];
  let onFilter = null;

  if (useList) {
    // Drawn under headings where the options carry them, which is what
    // turns three hundred instruments from a wall into a list somebody can
    // find a cor anglais in. The options arrive in order and a group is in
    // one piece, so this is a single pass: a heading opens when the group
    // changes and closes when the next one does.
    const render = (list, keep) => {
      let html = "", open = "";
      for (const o of list) {
        const g = o.group || "";
        if (g !== open) {
          if (open) html += "</optgroup>";
          if (g) html += `<optgroup label="${escapeHTML(g)}">`;
          open = g;
        }
        html += `<option value="${escapeHTML(o.value)}">${escapeHTML(o.label)}</option>`;
      }
      if (open) html += "</optgroup>";
      select.innerHTML = html;
      if (keep && list.some((o) => o.value === keep)) select.value = keep;
      else if (list.length) select.selectedIndex = 0;
    };
    render(all, value);
    // Several at once, where several is what the question is about: "which
    // instruments" has no single answer and asking it once per instrument
    // is asking it badly.
    select.multiple = !!many;
    select.size = many ? Math.min(10, all.length)
      : useFilter ? Math.min(10, all.length) : 0;
    if (many) {
      const want = [].concat(value || []);
      for (const o of select.options) o.selected = want.includes(o.value);
    }
    if (useFilter) {
      filter.value = "";
      onFilter = () => {
        const q = filter.value.trim().toLowerCase();
        const keep = select.value;
        // The heading counts as part of what is being searched: typing
        // "brass" should find the brass, and nothing in that group has
        // the word in its name.
        const hit = (o) => o.label.toLowerCase().includes(q) ||
          (o.group || "").toLowerCase().includes(q);
        render(q ? all.filter(hit) : all, keep);
      };
      filter.addEventListener("input", onFilter);
    }
    $("#ask-label").setAttribute("for", useFilter ? "ask-filter" : "ask-select");
  } else {
    input.value = value;
    $("#ask-label").setAttribute("for", "ask-input");
  }

  // The options that act the moment they are picked, and the guard that
  // keeps them from acting when nobody picked them.
  //
  // A closed dropdown on Windows and Linux moves its value with the arrow
  // keys and fires the same event the mouse does, so somebody feeling
  // their way down the list with the keyboard would open the download
  // window on the way past. A mouse press on the list comes first where
  // it was a real choice, and where it did not, the dialog waits for OK
  // exactly as it always has.
  const actNow = new Set(all.filter((o) => o.now).map((o) => o.value));
  let pointedAt = 0;
  const onPoint = () => { pointedAt = Date.now(); };
  const onPick = () => {
    if (!actNow.has(select.value)) return;
    if (Date.now() - pointedAt > 1500) return;
    dlg.close("ok");
  };
  if (actNow.size && !many) {
    select.addEventListener("pointerdown", onPoint);
    select.addEventListener("change", onPick);
  }

  return new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      select.removeEventListener("pointerdown", onPoint);
      select.removeEventListener("change", onPick);
      if (onFilter) filter.removeEventListener("input", onFilter);
      if (dlg.returnValue !== "ok") {
        resolve(null);
        return;
      }
      if (many) {
        resolve([...select.selectedOptions].map((o) => o.value));
        return;
      }
      resolve((useList ? select.value : input.value).trim());
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
    // Ready to type, which is the point of a one-question dialog — and for
    // a box that opens with something in it, ready to type *over*. The Go
    // to measure box opens at the bar you are standing in, and nobody
    // wants to delete that before typing the one they want.
    setTimeout(() => {
      const el = useFilter ? filter : useList ? select : input;
      el.focus();
      if (el === input && input.value) input.select();
    }, 0);
  });
}

// confirmThat asks a question that only needs "go on" or "don't".
//
// The same one-question dialog ask uses, with nothing to type in it. A
// question of this shape should not be a box to type into: making somebody
// retype the name of the staff they are standing on is a lock rather than a
// question, and it did not even work — a staff with no name of its own
// asked for the words "that staff", which nobody would guess and nobody
// should have to.
//
// Enter answers yes, because the dialog's own rule is that Enter presses the
// first button, and because everything it guards can be taken back.
function confirmThat({ title, note = "", ok = "OK" }) {
  const dlg = $("#ask");
  const label = $("#ask-label");
  const okBtn = $("#ask-ok");

  $("#ask-title").textContent = title;
  $("#ask-note").textContent = note;
  $("#ask-note").hidden = !note;
  label.hidden = true;
  $("#ask-input").hidden = true;
  $("#ask-select").hidden = true;
  $("#ask-select").multiple = false;
  $("#ask-filter").hidden = true;
  const wasOK = okBtn.textContent;
  okBtn.textContent = ok;

  return new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      // Put the dialog back the way the next question will want it.
      label.hidden = false;
      okBtn.textContent = wasOK;
      resolve(dlg.returnValue === "ok");
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
    setTimeout(() => okBtn.focus(), 0);
  });
}

// tellThat says something that has to be read, and waits for it to be.
//
// The status line is one line, and the things said here are not: what a
// page reader printed before it gave up is six lines, and squeezed into
// the status bar it was two rows of small grey type with the reason at
// the far end of the second. One button, since there is nothing to choose.
function tellThat({ title, note = "", ok = "OK" }) {
  const dlg = $("#ask");
  const noteEl = $("#ask-note");
  const cancel = dlg.querySelector('button[value="cancel"]');
  // The lines as they were written: a list is a list.
  noteEl.style.whiteSpace = "pre-line";
  if (cancel) cancel.hidden = true;
  return confirmThat({ title, note, ok }).finally(() => {
    noteEl.style.whiteSpace = "";
    if (cancel) cancel.hidden = false;
  });
}

// couldNotOpen says a file was not opened, and why, where it will be read.
async function couldNotOpen(why) {
  why = String(why || "").trim() || "nothing was said about why";
  status("Could not open: " + why.split("\n")[0]);
  await tellThat({ title: "This could not be opened", note: why });
}

// warnOfReading says, once for each opening, that a file was read but not
// all of it — and what was passed over, as far as a dialog has room for.
// The whole list stays in Help ▸ Lines that could not be read.
let warnedOf = "";
async function warnOfReading(i) {
  const key = i.warning ? (i.filename || "") + "\n" + i.warning : "";
  if (key === warnedOf) return;
  warnedOf = key;
  if (!key) return;
  const lines = (i.log || []).slice(0, 8);
  const more = (i.log || []).length - lines.length;
  const note = [i.warning, "", ...lines,
    ...(more > 0 ? [`… and ${more} more`] : []),
    "", "Compare it with the original before relying on it."].join("\n");
  const show = (i.log || []).length > lines.length;
  const seen = await tellThat({
    title: "Opened, but not all of it was read",
    note, ok: show ? "Show the whole list" : "OK",
  });
  if (show && seen) await action("import-log");
}

// The things that belong to the score or the staff rather than to a note.
// Each asks for one value and sends it; nothing here is worth a panel.

// setTempoDialog asks for a speed and the beat it is counted in.
//
// The beat matters as much as the number: 6/8 goes at so many dotted quarters
// a minute and not at so many quarters, and a tempo of 120 with no note
// beside it does not say anything. So the note is picked by looking at it,
// which is the way a musician reads a metronome mark in the first place.
//
// Where it lands is the bar that is selected, and the piece itself when
// nothing is — which is the same thing as the first bar, because the mark in
// the title block is that marking written over bar one.
// pickupDialog makes the first bar an upbeat, or a whole bar again.
async function pickupDialog() {
  const dlg = $("#pickup");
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
  const [dur, dots] = $("#pickup-dur").value.split(",");
  const p = new URLSearchParams({ dur });
  if (dots) p.set("dots", dots);

  const res = await fetch("/api/pickup?" + p.toString(), { method: "POST" });
  if (!res.ok) {
    tellRefusal("Could not set it: " + (await res.text()).trim());
    return;
  }
  const d = await res.json().catch(() => null);
  await refreshScore();
  markSelection();
  status(d && d.full
    ? "The first bar is a whole bar again"
    : "The first bar is an upbeat — bar one is the first full bar");
}
