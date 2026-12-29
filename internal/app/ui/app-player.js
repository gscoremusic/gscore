/*
 * app-player.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Player mode, and the page as it is embedded.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- player mode ---------- */

// Reading the settings in the page's address.
//
// gscore is an editor, but a page that is about a piece of music does not want
// an editor on it: it wants the music, and a way to hear it. Player mode is
// that — the same program with everything that edits taken away, which is
// better than a second, lesser program that only plays, because there is only
// one engraver and one synthesiser to get right.
//
//   ?player=1      no menus, no palette, no inspector: the score and a play button
//   ?player=bare   not even that: only the score, which plays when clicked
//   ?score=URL     the file to show, fetched and opened
//   ?autoplay=1    start playing as soon as it can
//   ?tune=N        which tune of a book to show
//   ?zoom=N        staff space in pixels
//   ?loop=1        start again at the end
//
// Autoplay is asked for, not taken: a browser will not make a sound until
// somebody has clicked on the page, so the first click plays it.
function readOptions() {
  const q = new URLSearchParams(location.search);
  const opt = {
    player: q.get("player"),
    score: q.get("score"),
    autoplay: q.get("autoplay") === "1",
    loop: q.get("loop") === "1",
    // "strip" draws the music as one unbroken line and "page" breaks it
    // into pages. Both have always been in the editor, under View; this
    // lets a page that embeds the editor say which it wants. A score shown
    // in a band across a web page wants the line, not a paginated score
    // squeezed into a frame.
    mode: q.get("mode"),
    tune: q.has("tune") ? Number(q.get("tune")) : null,
    zoom: q.has("zoom") ? Number(q.get("zoom")) : null,
  };
  opt.isPlayer = opt.player === "1" || opt.player === "bare" || opt.player === "true";
  opt.bare = opt.player === "bare";
  return opt;
}

// applyPlayerMode strips the editor down to a player.
async function applyPlayerMode(opt) {
  document.body.classList.add("player");
  if (opt.bare) document.body.classList.add("bare");
  state.player = true;

  // Wrapped to the frame unless the page asked for the strip. The strip
  // is the editor's view and the right one for a band across a page; for
  // a frame it shows the first two bars and a scrollbar.
  if (!opt.mode) state.mode = "page";

  // A frame can be resized — by the page, by the reader turning a phone
  // — and the music has to be re-wrapped when it is. Settled a moment
  // after the last change rather than on every pixel of a drag.
  let settling = null;
  window.addEventListener("resize", () => {
    if (settling) clearTimeout(settling);
    settling = setTimeout(() => {
      settling = null;
      void refreshScore();
    }, 150);
  });

  // Nothing writes any more, so a click on the staff is not an edit.
  state.readOnly = true;

  // The link back to gscore.music stays, except on gscore.music's own
  // front page, where the music is the page and a link to it goes nowhere.
  // Another site's page cannot be looked into, and keeps it.
  if (frontPageFrame()) $("#made-with")?.remove();

  if (opt.bare) {
    // With no transport to press, the score itself is the button.
    $("#canvas-wrap").addEventListener("click", () => {
      void togglePlay();
    });
    $("#canvas-wrap").style.cursor = "pointer";
  }
  if (opt.loop) state.loop = true;
}

// frontPageFrame says this player is the music on gscore.music's front page:
// framed by a page of this site, at its root.
function frontPageFrame(win) {
  const w = win || window;
  try {
    if (w.top === w) return false;
    const top = w.top.location;
    return top.host === w.location.host && /^\/(index\.html)?$/.test(top.pathname);
  } catch (e) {
    return false; // somebody else's page
  }
}

// loadFromURL opens a score named in the address, so a page can point at one.
async function loadFromURL(url) {
  status("Loading…");
  const res = await fetch(url);
  if (!res.ok) {
    tellRefusal("Could not fetch " + url);
    return false;
  }
  const blob = await res.blob();
  const name = url.split("/").pop() || "score";
  const ok = await openFile(new File([blob], name));
  return ok !== false;
}

async function main() {
  // The palette and the menus are built first: they need nothing from the
  // core and showing them at once makes the window look alive.
  buildPalette(paletteAction);
  markTools();
  setupMenus();
  setupFileInput();
  setupKeys();
  setupClipboard();
  setupZoomGestures();
  setupRangeClicks();
  setupKeyMapClicks();
  setupScoreMapClicks();
  setupVoiceLeadingClicks();
  setupSpacingClicks();
  setupRhythmClicks();
  setupMelodyClicks();
  setupTypeBar();
  setupConsole();
  setupChat();
  setupScriptResult();
  setupVoice();
  setupTake();
  setupPartDialog();
  setupScoreSetupDialog();
  setupPanning();
  setupMarquee();
  setupSymbolDragging();
  setupFolds();
  setupScoreDrawing();
  setupFollowRelease();
  setupFullscreen();
  setupAskedBy();
  setupCanvasClicks();
  setupStripHover();
  setupVirtualDraw();
  setupDrawing();
  setupPDFReview();
  markMode();

  $("#shortcuts-reset").addEventListener("click", async () => {
    await resetKeys();
    if (redrawShortcuts) redrawShortcuts();
  });
  $("#tune-select").addEventListener("change", (e) => selectTune(Number(e.target.value)));
  $("#show-all").addEventListener("change", async (e) => {
    state.showAll = e.target.checked;
    await drawScore();
  });
  $("#zoom").addEventListener("input", (e) => setZoom(Number(e.target.value)));
  $("#drumpad-kit").addEventListener("change", (e) => void changeDrumKit(e.target.value));
  $("#play-btn").addEventListener("click", () => void togglePlay());
  $("#stop-btn").addEventListener("click", () => stop());
  wireQuickBar();

  const opt = readOptions();
  if (opt.mode === "strip" || opt.mode === "page") {
    // Before anything is drawn, so the first drawing is the right one.
    state.mode = opt.mode;
  }
  if (opt.isPlayer) await applyPlayerMode(opt);
  // The phone layout, on the web and before anything is drawn, so the
  // first drawing is the width it will be. A player page has its own
  // idea of what to hide. window.gscoreCoreReady is boot.js saying this is
  // the web; body.wasm only arrives once the core has started.
  else if (window.gscoreCoreReady) {
    setPhoneLayout(phoneLayoutWanted(storedLayout(), window.matchMedia, window.screen), false);
  }
  if (opt.zoom) setZoom(opt.zoom);

  // As a page, the core is WebAssembly and is still starting.
  if (window.gscoreCoreReady) {
    status("Starting…");
    await window.gscoreCoreReady;
  }

  // What was remembered from last time.
  //
  // After the core is up, not before. Asked earlier, this request found no
  // core to answer it and went out to the network instead, where the host
  // that serves the page has no /api/settings and says 404 — so on the web
  // nothing was ever remembered between visits, and the only sign of it was
  // a line in the browser's console.
  let kept = null;
  try {
    kept = await (await fetch("/api/settings")).json();
    state.trackBarlines = kept.trackBarlines !== false;
    state.movementsOpen = kept.movements || "ask";
    state.keys = kept.keys || {};
    // So the tick in the View menu tells the truth from the first look:
    // the colours are remembered for the person, so a score opened today
    // comes up coloured if that is how it was left.
    state.colourNotes = !!kept.colourNotes;
    // The review tints: shown unless they were hidden, in the colours the
    // person chose.
    state.review.show = kept.reviewMarks !== false;
    if (kept.reviewColours) state.review.colours = { ...kept.reviewColours };
    // How far behind the sound is, where the browser will not say and
    // somebody has measured it. See outputLag.
    state.playLag = Number(kept.playLag) || 0;
    state.micLag = Number(kept.micLag) || 0;
    state.micMeasured = !!kept.micMeasured;
    // Whether a note is sounded as it is written. On unless it has been
    // turned off: see soundAsWritten.
    state.entrySound = kept.entrySound !== false;
    // Whether work left unsaved is offered back as gscore starts. See
    // offerRecovery.
    state.offerRecovery = kept.offerRecovery !== false;
    // Whether a file keeps its versions. See app-versions.js.
    state.scoreHistory = kept.scoreHistory !== false;
    // Whether the guide to a first score comes up by itself. It does until
    // its own box says not to: see firstscore.js.
    state.firstScore = kept.firstScore !== false;
    // The piano that shows what is played, where it was left on.
    try {
      if (localStorage.getItem("gscore.playKeys") === "1") {
        playKeys.on = true;
        const box = $("#playkeys");
        if (box) {
          box.hidden = false;
          renderPlayKeys();
        }
      }
    } catch (_) {
      /* nothing remembered: it starts put away */
    }
    // Before anything is drawn, so the interface does not come up at one
    // size and jump to another.
    applyUIScale(rememberedUIScale(kept));
    showZoom(startingZoom());
  } catch (_) {
    // Served without a core behind it. What the browser remembers still
    // holds: the sizes are the browser's to know.
    applyUIScale(rememberedUIScale(null));
    showZoom(startingZoom());
  }
  // Before the menus are filled in and the keys are written into them: a
  // menu translated after its keystrokes were put there would have to have
  // them put there twice.
  await startLanguage(kept);
  markBarlineTick();
  // After the language, since the sizes are named in it.
  fillUIScaleMenu();
  loadMouseWrites();
  loadMetronome();
  syncMenuKeys();
  syncMenuIcons();

  if (opt.score) {
    await loadFromURL(opt.score);
  } else {
    await reopen();
  }
  if (opt.tune !== null && !Number.isNaN(opt.tune)) {
    await selectTune(opt.tune);
  }

  const n = (state.info?.tunes || []).length;
  status(n > 1 ? `${n} tunes in this file` : "Ready");

  // Work an earlier gscore was stopped without saving, offered back. Not
  // to a page showing one score it was handed, which is somebody else's
  // reading of somebody else's music. See offerRecovery.
  if (!opt.score && !opt.isPlayer) void offerRecovery();

  // Instruments kept from a previous visit are loaded now, so that the first
  // time play is pressed there is nothing to wait for. Not awaited: it takes
  // a second to parse thirty megabytes of samples and the score is already
  // on screen and editable.
  if (state.info?.inBrowser) {
    void loadStoredInstruments().then((ok) => {
      if (ok) status("Playing through " + pageFont.name);
    });
  }

  if (opt.autoplay) {
    // Browsers refuse to make a sound before the page has been clicked, so
    // this tries and, if it is refused, arms the next click to play.
    try {
      await play();
    } catch (_) {
      const once = () => {
        document.removeEventListener("click", once);
        void play();
      };
      document.addEventListener("click", once);
    }
  }

  // A page that embeds gscore can drive it, and wants to know when it may.
  window.gscore = {
    play, pause, stop, loadFromURL,
    selectTune,
    isPlaying: () => state.playing,
    setZoom,
  };

  // The macOS application drives the editor from its menu bar. Each item
  // carries the name of a command — the same name the toolbar puts in a
  // data-action attribute — and sends it here, so the menu bar and the
  // interface reach one dispatcher and cannot drift apart: there is one list
  // of things gscore can do and two ways of reaching it.
  // Inside the Mac application there is a menu bar at the top of the screen
  // with these same commands on it, so the page's own goes away: two menu
  // bars is the same list twice, and one of them in the place a Mac does not
  // put menus.
  //
  // And in a tab: the menus are the tabs' one bar over all the scores, for
  // the score in front, and each score keeps only its play and stop. See
  // tabs.js.
  if (nativeApplication() || tabsHost) {
    document.documentElement.classList.add("native-menu");
  }

  // The menu bar a Mac puts at the top of the screen is built from these
  // same menus, rather than being a second list in another language that
  // drifts from this one. Everything here is what the page shows; the
  // application reads it once and makes its own bar out of it.
  window.gscoreMenuTree = () => {
    const read = (root) =>
      Array.from(root.children).flatMap((node) => {
        if (node.tagName === "HR") return [{ kind: "separator" }];
        if (node.classList.contains("submenu")) {
          const title = node.querySelector(".submenu-title span");
          const items = node.querySelector(".menu-items");
          return [{
            kind: "submenu",
            label: (title?.textContent || "").trim(),
            items: items ? read(items) : [],
          }];
        }
        // Hidden here, hidden in the native menu bar: one list of what can
        // be done, not two that disagree.
        if (node.hidden) return [];
        if (node.tagName !== "BUTTON" || !node.dataset.action) return [];
        // And what is only for menus the page draws: the application has
        // the system's own way of finding a menu entry.
        if (node.dataset.pageMenus !== undefined && nativeApplication()) return [];
        return [{
          kind: "item",
          label: (node.querySelector("span")?.textContent || "").trim(),
          action: node.dataset.action,
          enabled: !node.disabled,
          // The picture beside the words, as the characters it is made of
          // rather than as a drawing of them. A Mac draws its own menus and
          // wants to draw these too — in the colours the system is using at
          // the moment, at the size its own text is at — so it is given the
          // music font's codepoints and left to it. One table of what each
          // command looks like, two places that draw from it.
          icon: MENU_ICONS[node.dataset.action] || "",
        }];
      });

    return Array.from(document.querySelectorAll("#menubar .menu")).map((m) => ({
      // Which menu it is, whatever language its name is in: the
      // application has to know Help when it sees it.
      id: m.dataset.menu || "",
      label: (m.querySelector(".menu-title")?.textContent || "").trim(),
      items: read(m.querySelector(".menu-items")),
    }));
  };

  window.gscoreCommand = (name) => {
    // The shell has opened a file into the server underneath us, so the page
    // goes and looks again. A reload would do it too and would lose the
    // zoom, the selection and where you were on the page.
    if (name === "reopen-file") {
      void reopen();
      return;
    }
    // Chosen from the menu bar: see tellRefusal.
    askedBy = "menu";
    void action(name);
  };
  window.dispatchEvent(new CustomEvent("gscore:ready", { detail: window.gscore }));
  setupEmbedMessages();
  announceToParent();
  await startTab();
  // Last, when the score this page is about is the one on the screen: the
  // guide to a first score looks at it to decide whether it is wanted.
  if (typeof firstScoreBoot === "function") firstScoreBoot();
}

// startTab is this page saying to the tabs it is up, and running the command
// its tab was opened for: a new score, a file, an import.
//
// A tab opened for a file that never came — the panel cancelled — goes away
// again. Untouched after its command is how that is known: every way of
// opening waits for the score to arrive before it returns.
async function startTab() {
  if (!tabsHost) return;
  // Closing a tab asks about its unsaved work in the tab itself.
  window.gscoreTab = {
    offerToSave: () => offerToSave("Close this score"),
    // Its name may have changed under it: see saveTogetherDialog.
    renamed: () => void loadInfo(),
  };
  tabsHost.ready(window);
  const run = new URLSearchParams(location.search).get("run");
  if (!run) return;
  // Once: a reload of this frame is not asked to open the file again.
  history.replaceState(null, "", location.pathname + "?" +
    new URLSearchParams([...new URLSearchParams(location.search)]
      .filter(([k]) => k !== "run")).toString());
  startingTab = true;
  try {
    await action(run);
  } finally {
    startingTab = false;
  }
  if (choosingInThePage) return;
  try {
    const res = await fetch("/api/info");
    if (res.ok && (await res.json()).pristine) tabsHost.done(window);
  } catch (_) {
    /* left open: an empty tab is closed with a click */
  }
}

// Being driven from the page that embeds it.
//
// An iframe is a different document on a different origin, so a page cannot
// simply call into it: the only way across is a message. Every message gscore
// answers carries a `gscore` key, so nothing else on the page can be mistaken
// for one, and anything it does not recognise is ignored rather than guessed
// at.
//
//   { gscore: "play" }                  start, from the beginning
//   { gscore: "stop" }
//   { gscore: "toggle" }                 play, or pause where it is
//   { gscore: "tune",  value: 3 }       show tune 3 of a book
//   { gscore: "load",  value: "x.abc" } open another score
//   { gscore: "open",  value: "X:1\n…", name: "tune.abc" }
//                                       one written into the page itself
//   { gscore: "zoom",  value: 10 }
//   { gscore: "mode",  value: "strip" } one unbroken line, or "page" to
//                                       wrap it to the frame again
//
// It sends two of its own back to whoever embedded it: "ready" once the score
// is up, and "ended" when the music stops.
function setupEmbedMessages() {
  window.addEventListener("message", async (e) => {
    const m = e.data;
    if (!m || typeof m !== "object" || typeof m.gscore !== "string") return;
    switch (m.gscore) {
      case "play": await playFromStart(); break;
      case "stop": stop(); break;
      case "toggle": await togglePlay(); break;
      case "tune": await selectTune(Number(m.value) || 0); break;
      case "load":
        await loadFromURL(String(m.value));
        tellParent("ready");
        break;
      // A score written into the page rather than kept in a file.
      //
      // Whatever arrives is handed to the reader the name belongs to,
      // which is how a file dropped on the window is read too — so every
      // format gscore knows works here, and one it learns later will too.
      // Text for ABC and MusicXML, bytes for the zipped ones: a
      // MuseScore file cannot be written into a page as itself, so a
      // page sends it decoded. Both are what File takes.
      case "open": {
        const what = typeof m.value === "string"
          ? String(m.value)
          : new Uint8Array(m.value);
        await openFile(new File([what], String(m.name || "tune.abc")));
        // What it turned out to be, for the page to write under it.
        tellParent("ready");
        break;
      }
      case "zoom": setZoom(Number(m.value) || state.zoom); break;
      // Wrapped to the frame, or one unbroken line.
      //
      // The same switch as the View menu's, reachable from the page, so
      // that a page offering its reader the choice can make it without
      // reloading the frame and losing where the music had got to.
      case "mode": {
        const want = String(m.value) === "strip" ? "strip" : "page";
        if (want === state.mode) break;
        state.mode = want;
        markMode();
        await drawScore();
        await loadHits();
        tellParent("ready"); // the music is a different shape now
        break;
      }
    }
  });
}

// Leaving a browser tab with work in hand.
//
// The browser writes the warning, not the page — every one of them refuses a
// custom message now — and it only shows one at all if the page objects
// during the event itself. So the answer has to be already in hand, which it
// is: the server sets it on every edit and clears it on every save, and the
// interface reloads what it knows after each one.
//
// This is the browser's half. The native window cannot be asked this way at
// all, because its close button belongs to the operating system; gscore asks
// there after the window has gone. See OfferToSaveOnExit.
window.addEventListener("beforeunload", (e) => {
  if (state.readOnly || !state.info?.unsaved) return;
  e.preventDefault();
  e.returnValue = ""; // what older browsers look at
});

// announceToParent tells the embedding page that the score is up and that it
// may start sending messages.
function announceToParent() {
  if (window.parent === window) return;
  tellParent("ready");
  window.addEventListener("gscore:ended", () => tellParent("ended"));
}

// oneSystem is how tall one system of this score is, in pixels: every
// instrument of it, once, with the room its marks take above and below.
//
// It is what an embedded score should come up at. The whole music is the
// wrong answer — a tune of forty systems would open a frame forty
// systems tall — and a fixed number is the wrong answer too, because a
// song is one staff and a symphony is twenty-nine. A system is the unit
// the music is actually read in: a frame that tall shows every
// instrument playing at once, and a reader who wants less says so and
// scrolls.
//
// Measured from where the staves were drawn rather than counted from the
// parts: what a system costs is its staves plus whatever the slurs, the
// dynamics and the bar numbers needed, and only the engraver knows that.
function oneSystem() {
  const hits = state.hits || [];
  if (!hits.length) return 0;
  // The first system is every staff drawn at the first bar of it.
  let first = Infinity;
  for (const h of hits) first = Math.min(first, h.measure);
  let top = Infinity, bottom = -Infinity;
  for (const h of hits) {
    if (h.measure !== first) continue;
    top = Math.min(top, h.staffTop);
    bottom = Math.max(bottom, h.staffTop + h.staffHeight);
  }
  if (!isFinite(top) || !isFinite(bottom)) return 0;

  // From the top of the drawing to the foot of the system: the room
  // above the first staff is where its marks went, so measuring from
  // zero counts them, and a couple of spaces under the last staff keeps
  // the system off the edge. Adding the room above a second time, as
  // this did at first, opened a frame half again as tall as it needed
  // for a score with anything written over it.
  const music = (bottom + 2) * state.zoom;

  // And the chrome around the music: the transport, if there is one.
  const wrap = $("#canvas-wrap");
  const chrome = wrap
    ? Math.max(0, document.documentElement.clientHeight - wrap.clientHeight)
    : 0;
  return Math.round(music + chrome + 8);
}

// tellParent sends one of gscore's own messages out to the page that
// embedded it.
//
// "ready" is sent again whenever a score is opened, not only at startup.
// A page that writes the music into itself sends it after the frame is
// up, so the first "ready" is the empty page saying it is listening and
// the second carries what the piece turned out to be — which is how the
// page gets the title to write under the music. Nothing is lost on a
// page that only reads the first: the fields say the same things.
function tellParent(what) {
  if (window.parent === window) return;
  try {
    window.parent.postMessage({
      gscore: what,
      title: state.info?.title || "",
      tunes: (state.info?.tunes || []).length,
      // How tall the music turned out to be, so that a page sizing a
      // frame for it need not guess. A frame guessed at is a frame that
      // cuts the second system in half.
      //
      // Two numbers, because they answer different questions: system is
      // one system of every instrument, which is what a frame should
      // open at, and height is all of the music, which is what a page
      // that wants no scrollbar at all would need.
      system: oneSystem(),
      height: Math.ceil(document.documentElement.scrollHeight),
    }, "*");
  } catch (_) {
    /* a parent on another origin that refuses messages is not an error */
  }
}

/*
 * The quick bar: Play / Pause, Stop and Zoom, opened from the Gscore mark.
 *
 * For the web, and for a phone above all. A phone is narrow: the menu bar
 * runs off the right edge of the screen, taking Play with it, and the zoom
 * slider is at the foot of a tool panel that is most of the width. The mark
 * is the one thing on the bar that is always in reach, so it opens the
 * four things somebody reading a score on a phone reaches for.
 *
 * Web only, because the desktop has a window wide enough for the transport
 * and a menu bar of its own; there the mark stays a mark. body.wasm is what
 * boot.js puts on the page when the core is the WebAssembly one.
 *
 * The bar stays open while it is used — Zoom in is pressed several times
 * in a row — and closes on a tap anywhere else, on Escape, and when a menu
 * is opened, like a menu.
 */
// longPress is how long a finger is held on the music, in milliseconds,
// before it picks a note rather than playing; pressSlop is how far, in
// pixels, it may wander in that time and still be held rather than
// scrolling.
const longPress = 500;
const pressSlop = 10;

function wireQuickBar() {
  const brand = $("#brand");
  const bar = $("#quick");
  const playBtn = $("#quick-play");
  if (!brand || !bar) return;

  const open = (yes) => {
    bar.hidden = !yes;
    brand.setAttribute("aria-expanded", yes ? "true" : "false");
  };
  brand.addEventListener("click", (e) => {
    if (!document.body.classList.contains("wasm")) return;
    e.stopPropagation();
    const was = !bar.hidden;
    closeMenus();
    open(!was);
  });
  // A tap inside the bar is not a tap elsewhere.
  bar.addEventListener("click", (e) => e.stopPropagation());
  document.addEventListener("click", () => open(false));
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && !bar.hidden) open(false);
  });
  // Opening a menu closes the bar, as opening one menu closes another.
  $$(".menu-title").forEach((m) => m.addEventListener("click", () => open(false)));

  // What the transport's own buttons do, so playing from here is playing,
  // with nothing of its own to get out of step. Called, not clicked: a
  // click on the transport's button would bubble to the page, and a click
  // on the page is what closes this bar.
  playBtn.addEventListener("click", () => void togglePlay());
  $("#quick-stop").addEventListener("click", () => stop());
  $("#quick-zoom-in").addEventListener("click", () => setZoom(state.zoom + 1));
  $("#quick-zoom-out").addEventListener("click", () => setZoom(state.zoom - 1));
  // Phone layout on or off, and remembered either way: once somebody has
  // said, the guess is not made again.
  $("#quick-phone").addEventListener("click", () =>
    setPhoneLayout(!document.body.classList.contains("phone"), true));

  // In the phone layout a tap on the music plays it or pauses it, the way
  // a tap on a video does. Nothing is written on a phone and a tap that
  // picked a bar out did nothing anybody could see a use for; Play, by
  // contrast, was at the far end of the bar. Caught on the way down, so
  // the score's own click — which selects — never hears it. A tap while
  // the quick bar is open only closes the bar. A control drawn over the
  // music is still a control.
  //
  // With Command or Ctrl held the tap is the score's: it picks out the note
  // under it, as a click does in the desktop layout, and the next tap plays
  // from there. Playing from a note was otherwise out of reach on the web,
  // where every click on the music started it from the top or where it
  // was paused. A phone has no Command key: there a finger held on a note
  // does it (see the long press below).
  const wrap = $("#canvas-wrap");
  const control = "button, a, input, select, textarea, [contenteditable]";
  // picking lets the long press's own click through to the score; held
  // swallows the click a phone may still send when the finger lifts.
  let picking = false;
  let held = false;
  wrap?.addEventListener("click", (e) => {
    if (!onPhone() || picking) return;
    if (held) {
      held = false;
      e.stopPropagation();
      e.preventDefault();
      return;
    }
    if (e.ctrlKey || e.metaKey) return;
    if (e.target.closest?.(control)) return;
    e.stopPropagation();
    e.preventDefault();
    if (!bar.hidden) {
      open(false);
      return;
    }
    void togglePlay();
  }, true);

  // A finger held still on the music for longPress picks out the note
  // under it, as a click does in the desktop layout, and the next tap plays
  // from there. A finger that moves is scrolling, and one that lifts first
  // was a tap. The press ends in a click of its own, at the spot, which
  // the score hears as any click: what selects there selects here.
  let press = null;
  const release = () => {
    if (press) clearTimeout(press.timer);
    press = null;
  };
  wrap?.addEventListener("pointerdown", (e) => {
    held = false; // a new touch: whatever the last one left is spent
    release();
    if (!onPhone() || e.pointerType !== "touch" || !e.isPrimary) return;
    if (e.target.closest?.(control)) return;
    const x = e.clientX, y = e.clientY;
    press = { x, y, timer: setTimeout(() => {
      press = null;
      held = true;
      if (!bar.hidden) open(false);
      const at = document.elementFromPoint(x, y);
      if (!at) return;
      picking = true;
      try {
        at.dispatchEvent(new MouseEvent("click",
          { bubbles: true, cancelable: true, clientX: x, clientY: y, view: window }));
      } finally {
        picking = false;
      }
      navigator.vibrate?.(10);
    }, longPress) };
  });
  wrap?.addEventListener("pointermove", (e) => {
    if (press && Math.hypot(e.clientX - press.x, e.clientY - press.y) > pressSlop) release();
  });
  wrap?.addEventListener("pointerup", release);
  wrap?.addEventListener("pointercancel", release);
  // The menu a phone opens on a held finger would cover the note just
  // picked.
  wrap?.addEventListener("contextmenu", (e) => {
    if (onPhone() && (held || press)) e.preventDefault();
  });

  // Play shows Pause while the music plays. The transport's button is what
  // playback marks, starting and stopping — and the music also stops by
  // itself, at the end — so this follows that button rather than keeping a
  // second account of whether anything is playing.
  const showPlaying = () => {
    const playing = $("#play-btn").classList.contains("active");
    // U+FE0E asks for the plain triangle: a phone otherwise draws ▶ as a
    // coloured emoji.
    playBtn.textContent = playing ? "❚❚" : "▶︎";
    playBtn.title = t(playing ? "Pause" : "Play");
    playBtn.setAttribute("aria-label", playBtn.title);
  };
  new MutationObserver(showPlaying).observe($("#play-btn"),
    { attributes: true, attributeFilter: ["class"] });
  showPlaying();
}

/*
 * The phone layout: the web editor on a phone.
 *
 * A phone is a third of a laptop's width, and at that width the editor is
 * mostly not the score: the tools down the left take more than half of it
 * and the menu bar runs off the right. On a phone the score is read and
 * played far more than it is written, so the phone layout keeps the score,
 * File and Play, and hides the rest — the other menus, the tools, the
 * inspector. Hidden, not taken away: the keys still work, and the switch
 * in the quick bar turns the desktop layout back on.
 *
 * It comes on by itself on a phone, and is otherwise off. Once somebody
 * has used the switch, their choice is remembered and the guess is not
 * made again.
 */
const LAYOUT_KEY = "gscore.layout";

// storedLayout is the layout somebody chose, "phone" or "desktop", or ""
// where nobody has.
function storedLayout() {
  try {
    return localStorage.getItem(LAYOUT_KEY) || "";
  } catch (_) {
    return ""; // storage refused: a private window, say
  }
}

// phoneLayoutWanted says whether to come up in the phone layout: what was
// chosen, if anything was, and otherwise whether this looks like a phone —
// a finger for a pointer and a screen under 600 points on its short side,
// which is every phone and no tablet.
function phoneLayoutWanted(stored, matchMedia, screen) {
  if (stored === "phone") return true;
  if (stored === "desktop") return false;
  if (typeof matchMedia !== "function" || !screen) return false;
  return matchMedia("(pointer: coarse)").matches &&
    Math.min(screen.width, screen.height) < 600;
}

// setPhoneLayout turns the phone layout on or off, and with remember says it
// was asked for rather than guessed.
//
// On a phone the music is one unbroken strip, whatever the editor was
// showing, and playback carries it sideways under a cursor that stays put.
// Pages were tried: wrapped to a phone's width a dense score is a bar a
// system, the systems still run off the edge, and the reader lost the
// cursor between scrolling down and scrolling across. The editor's own
// choice is kept aside, not changed, and is back when the layout goes.
function setPhoneLayout(on, remember) {
  const was = onPhone();
  document.body.classList.toggle("phone", on);
  $("#quick-phone")?.setAttribute("aria-checked", on ? "true" : "false");
  if (on && !was) {
    state.modeBeforePhone = state.mode;
    state.mode = "strip";
    // The guide to a first score is for the desktop: put away, keeping the
    // step it was at. See firstScoreBoot.
    if (typeof firstScore === "object" && firstScore.open) firstScoreClose(true);
  } else if (!on && was && state.modeBeforePhone) {
    state.mode = state.modeBeforePhone;
    state.modeBeforePhone = null;
  }
  if (remember) {
    try {
      localStorage.setItem(LAYOUT_KEY, on ? "phone" : "desktop");
    } catch (_) {
      /* not remembered, which is all that goes wrong */
    }
    // Each layout has its own size; see startingZoom.
    showZoom(startingZoom());
    if (typeof markMode === "function") markMode();
    // The score has a different width now, and is set again to fit it.
    void refreshScore().then(fitPhoneZoom);
  }
}

// phoneLead is how much room, in staff spaces, playback leaves above a
// phone's strip when it brings it into view: enough for a flute's high
// notes on their ledger lines and the bar numbers over them. See
// followCursor.
const phoneLead = 5;

// phoneFitZoom is the size that puts a phone's strip on its screen: every
// staff of it at once, from the top line of the highest to the bottom
// line of the lowest, with the room above it that playback leaves (see
// phoneLead), the margin of the page above the music, and a little for
// the notes and the cursor past the bottom line. Without the margin an
// iPhone SE's bottom staff sat on the status bar, its low notes under it.
//
// No bigger than ten, which on a phone is already a single bar of one
// staff: a solo part fitted to the height of a screen would be drawn a
// note at a time. Zero where there is nothing to measure yet.
function phoneFitZoom(hits, room) {
  let top = Infinity;
  let bottom = -Infinity;
  for (const h of hits || []) {
    top = Math.min(top, h.staffTop);
    bottom = Math.max(bottom, h.staffTop + staffHeightOf(h));
  }
  if (!(bottom > top) || !(room > 0)) return 0;
  return Math.max(5, Math.min(10, Math.floor((room - 20) / (bottom - top + phoneLead + 3))));
}

// fitPhoneZoom draws a phone's strip at that size, until the reader has
// picked a size of their own: one picked is remembered (see setZoom) and
// is theirs from then on.
async function fitPhoneZoom() {
  if (!onPhone()) return;
  try {
    if (localStorage.getItem(zoomKey())) return;
  } catch (_) {
    /* nothing remembered: fitted */
  }
  const z = phoneFitZoom(state.hits, $("#canvas-wrap")?.clientHeight);
  if (!z || z === state.zoom) return;
  showZoom(z);
  await drawScore();
  markSelection();
}

// onPhone says whether the phone layout is on.
function onPhone() {
  return document.body.classList.contains("phone");
}
