/*
 * tabs.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The tabs.
 *
 * A server holds as many scores as are open — each one a session, see
 * session.go — and every one of them is a tab here. A tab is the editor
 * itself in a frame, given its score's session in the address, so each keeps
 * everything the editor keeps — the zoom, the selection, where it was on the
 * page — for as long as it is open, and switching tabs loses none of it.
 *
 * The editor in a frame asks this page two things. Where a new score or a
 * file should go: into its own tab when that tab is the empty score gscore
 * opened on, with nothing written in it, and into a tab of its own
 * otherwise (see route). And it hands over what it would have told the Mac
 * application directly, its name and its menus, because only the tab being
 * looked at should be telling the application anything.
 *
 * The application talks to this page as it talked to the editor —
 * gscoreCommand, gscoreMenuTree — and it is passed on to the tab in front.
 *
 * And there is one menu bar, over the tabs, rather than one in each: the
 * menus are the score in front's, so this page shows a copy of that tab's own
 * menu bar, taken again whenever a menu is opened, and sends what is chosen
 * from it to that tab. The tabs hide theirs, as they do inside the Mac
 * application, whose menu bar at the top of the screen is the same idea.
 */

"use strict";

(() => {
  // Framed itself: a page embedding gscore wants the editor, not the tabs.
  if (window.parent !== window) {
    location.replace("/?frame=1");
    return;
  }

  // The strip: a row of tabs that scrolls where there are more than fit,
  // and an arrow at each end to scroll it by, as a browser has.
  const strip = document.getElementById("tabs");
  const row = document.createElement("div");
  row.className = "tabs-row";
  const arrow = (cls, label, by) => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "tabs-arrow " + cls;
    b.title = label;
    b.setAttribute("aria-label", label);
    b.hidden = true;
    // Most of a stripful at a press, so that a tab at the edge is still in
    // sight afterwards and the place is not lost.
    b.addEventListener("click", () => {
      row.scrollBy({ left: by * Math.max(120, row.clientWidth * 0.75), behavior: "smooth" });
    });
    return b;
  };
  const earlier = arrow("earlier", "Earlier tabs", -1);
  const later = arrow("later", "Later tabs", 1);
  strip.append(earlier, row, later);

  // arrows shows the two where the tabs do not all fit, each greyed at the
  // end it leads to. Both or neither: one appearing by itself would move
  // every tab under the pointer by its own width.
  function arrows() {
    const over = row.scrollWidth > row.clientWidth + 1;
    earlier.hidden = later.hidden = !over;
    earlier.disabled = row.scrollLeft <= 0;
    later.disabled = row.scrollLeft + row.clientWidth >= row.scrollWidth - 1;
  }
  row.addEventListener("scroll", arrows);
  window.addEventListener("resize", arrows);

  // reveal scrolls the row just far enough to show a tab whole. The row and
  // nothing else: scrollIntoView moves everything that can scroll, the page
  // included.
  function reveal(tab) {
    const r = row.getBoundingClientRect();
    const t = tab.el.getBoundingClientRect();
    if (t.left < r.left) row.scrollLeft -= r.left - t.left + 8;
    else if (t.right > r.right) row.scrollLeft += t.right - r.right + 8;
  }
  const bar = document.getElementById("menubar");
  const frames = document.getElementById("frames");

  // Every tab: its session, its frame and its place in the strip.
  const tabs = [];
  let active = null;
  // early is what the application asked for before there was a tab to ask
  // it of; the first tab to come to the front is given it. See gscoreCommand.
  const early = [];
  // The MIDI keyboard the application is listening to, by its id, or "".
  let midiPort = "";
  // Tabs being opened, whose session the server already lists: a sync in
  // that moment would give the same score a second tab.
  let opening = 0;
  // And the scores of tabs that have been closed. A sync that asked the
  // server what was open a moment before one was closed still has it on
  // its list, and gave it its tab back: a tab called "untitled" onto a
  // score that was no longer there.
  const closed = new Set();

  if (window.gscoreNativeMenu) document.documentElement.classList.add("native-menu");
  // The application has a menu bar of its own; anywhere else, this page
  // draws one.
  const drawsMenus = !window.gscoreNativeMenu;

  // api names a session in a request, the way the editor in a tab does.
  // The first score is the server's default session and is named by
  // naming none.
  const api = (path, token) =>
    !token || token === "default"
      ? path
      : path + (path.includes("?") ? "&" : "?") + "session=" + encodeURIComponent(token);

  const frameAddress = (token, run) => {
    const q = new URLSearchParams({ frame: "1" });
    if (token && token !== "default") q.set("session", token);
    if (run) q.set("run", run);
    return "/?" + q.toString();
  };

  const native = (message) => {
    try {
      window.webkit?.messageHandlers?.gscore?.postMessage(message);
    } catch (_) {
      /* not inside the application */
    }
  };

  const tabOf = (win) => tabs.find((t) => t.frame.contentWindow === win) || null;
  const baseName = (name) => String(name || "").split("/").pop();

  function render() {
    strip.hidden = tabs.length < 2;
    // Put in again only where the tabs are not the ones there, in that
    // order. This runs every time a score says its name, and taking every
    // tab out and putting it back each time is a strip that cannot be
    // relied on to be where it was left.
    const want = tabs.map((t) => t.el);
    if (want.length !== row.children.length || want.some((el, i) => row.children[i] !== el)) {
      row.replaceChildren(...want);
    }
    for (const t of tabs) {
      const on = t === active;
      t.el.classList.toggle("active", on);
      t.el.setAttribute("aria-selected", on ? "true" : "false");
      t.frame.style.visibility = on ? "visible" : "hidden";
      t.frame.style.zIndex = on ? "1" : "0";
    }
    if (active) {
      document.title = (active.name ? baseName(active.name) + " — " : "") + "Gscore";
    }
    arrows();
  }

  function addTab(token, run, from) {
    const frame = document.createElement("iframe");
    frame.src = frameAddress(token, run);
    // The microphone, for recording an instrument into a soundfont, and the
    // screen, for filling it: the editor asks for both from inside its frame.
    frame.allow = "microphone; fullscreen; autoplay; clipboard-read; clipboard-write";

    const el = document.createElement("div");
    el.className = "tab";
    el.setAttribute("role", "tab");
    // The mark of a score that is playing, shown while it is: see playing.
    const sound = document.createElement("span");
    sound.className = "sound";
    sound.title = "Playing";
    sound.setAttribute("role", "img");
    sound.setAttribute("aria-label", "Playing");
    sound.hidden = true;
    const name = document.createElement("span");
    name.className = "name";
    name.textContent = "untitled";
    const close = document.createElement("button");
    close.className = "close";
    close.type = "button";
    close.title = "Close this score";
    close.textContent = "×";
    el.append(sound, name, close);

    const tab = { token, frame, el, label: name, sound, name: "", ready: false, waiting: [], from };
    el.addEventListener("mousedown", (e) => {
      if (e.target === close) return;
      select(tab);
    });
    // The middle button closes a tab, as it does in every program with them.
    el.addEventListener("auxclick", (e) => {
      if (e.button === 1) void closeTab(tab);
    });
    close.addEventListener("click", () => void closeTab(tab));

    tabs.push(tab);
    frames.append(frame);
    return tab;
  }

  function select(tab) {
    if (!tab) return;
    const changed = active !== tab;
    active = tab;
    // What the application asked for before there was a tab to ask.
    for (const name of early.splice(0)) window.gscoreCommand(name);
    render();
    try {
      tab.frame.contentWindow?.focus();
    } catch (_) {
      /* not loaded yet */
    }
    if (changed) {
      // The tab that has come to the front is brought into sight, here and
      // nowhere else. It was done every time the strip was drawn, which is
      // every time a score says its name or the window takes the keys: a
      // strip scrolled along by hand to find a tab jumped back under the
      // pointer, and the press meant for one tab landed on another.
      reveal(tab);
      // The application's title bar and menu bar are about the score in
      // front, so they are told whenever that changes.
      if (tab.name) native("title:" + tab.name);
      if (tab.ready) native("menus");
      copyMenus();
    }
  }

  /* ---------- the menu bar ---------- */

  const frameDocument = (tab) => {
    try {
      return tab?.frame.contentDocument || null;
    } catch (_) {
      return null;
    }
  };

  // copyMenus puts the menus of the tab in front in the bar: its own markup,
  // so every entry is drawn as it is there — the marks beside them, the
  // keys, what is greyed out and what is hidden.
  function copyMenus() {
    if (!drawsMenus) return;
    const doc = active?.ready ? frameDocument(active) : null;
    const theirs = doc?.getElementById("menubar");
    if (!theirs) return;
    closeMenus();
    bar.replaceChildren(...[...theirs.children]
      .filter((el) => el.classList.contains("brand") || el.classList.contains("menu"))
      .map((el) => document.importNode(el, true)));
    bar.hidden = false;
    // As big as the editor's own interface is set to be.
    const scale = doc.documentElement.style.getPropertyValue("--ui-scale");
    if (scale) document.documentElement.style.setProperty("--ui-scale", scale);
  }

  const menus = () => [...bar.querySelectorAll(":scope > .menu")];
  const openMenu = () => bar.querySelector(":scope > .menu.open");

  // Each open panel, and the submenu it was taken out of.
  //
  // An open panel is lifted out of its menu onto the bar, for the reason
  // openSubmenu in app.js gives: a menu too tall for the window scrolls,
  // and WebKit clips a fixed panel inside a scrolling box away to nothing —
  // open, measured where it should be, and not drawn. So the submenus of
  // the Edit menu, the one long enough to scroll, could not be opened from
  // this bar while those of the File menu could. The bar scrolls nothing
  // and clips nothing, and the bar's own listeners still hear the panel.
  const panels = new WeakMap(); // submenu -> its panel
  const owners = new Map();     // open panel -> its submenu

  function panelOf(sub) {
    let p = panels.get(sub);
    if (!p) {
      p = sub.querySelector(":scope > .menu-items");
      if (p) panels.set(sub, p);
    }
    return p;
  }

  function closeFlyouts(keep) {
    for (const f of bar.querySelectorAll(".menu-items.flyout")) {
      if (keep && f.contains(keep)) continue;
      f.classList.remove("flyout");
      const sub = owners.get(f);
      if (sub) {
        owners.delete(f);
        sub.appendChild(f);
      }
    }
  }

  function closeMenus() {
    closeFlyouts(null);
    for (const m of menus()) m.classList.remove("open");
  }

  function showMenu(menu) {
    closeMenus();
    menu.classList.add("open");
  }

  // showFlyout opens a submenu beside the entry that owns it, held to the
  // window. Its panel is fixed to the window, so it is placed here.
  function showFlyout(sub) {
    const items = panelOf(sub);
    if (!items) return;
    closeFlyouts(sub);
    const r = sub.getBoundingClientRect();
    if (items.parentNode !== bar) {
      owners.set(items, sub);
      bar.appendChild(items);
    }
    items.classList.add("flyout");
    let left = r.right - 2;
    if (left + items.offsetWidth > window.innerWidth - 8) {
      left = Math.max(8, r.left - items.offsetWidth + 2);
    }
    let top = r.top - 4;
    const over = top + items.offsetHeight - (window.innerHeight - 8);
    if (over > 0) top = Math.max(8, top - over);
    items.style.left = left + "px";
    items.style.top = top + "px";
  }

  // A command chosen from the bar goes to the tab in front, which is then
  // given the keys back.
  function choose(name) {
    closeMenus();
    window.gscoreCommand(name);
    try {
      active?.frame.contentWindow?.focus();
    } catch (_) {
      /* gone */
    }
  }

  bar.addEventListener("mousedown", (e) => {
    const title = e.target.closest(".menu-title");
    if (!title) return;
    e.preventDefault();
    const menu = title.closest(".menu");
    if (menu.classList.contains("open")) {
      closeMenus();
      return;
    }
    // Taken again as it opens, so what it offers is what the score in front
    // offers now: the files opened since, Undo greyed or not.
    const at = menus().indexOf(menu);
    copyMenus();
    const fresh = menus()[at];
    if (fresh) showMenu(fresh);
  });
  bar.addEventListener("mouseover", (e) => {
    if (!openMenu()) return;
    const title = e.target.closest(".menu-title");
    if (title) {
      const menu = title.closest(".menu");
      if (!menu.classList.contains("open")) showMenu(menu);
      return;
    }
    const sub = e.target.closest(".submenu");
    if (sub && e.target.closest(".submenu-title")) {
      showFlyout(sub);
      return;
    }
    const item = e.target.closest(".menu-items button");
    if (item) closeFlyouts(item);
  });
  bar.addEventListener("click", (e) => {
    const sub = e.target.closest(".submenu-title");
    if (sub) {
      showFlyout(sub.closest(".submenu"));
      return;
    }
    const item = e.target.closest("button[data-action]");
    if (!item || item.disabled) return;
    choose(item.dataset.action);
  });
  // Anywhere else — the tabs, the score, another window — closes it. By
  // the path the press took rather than where its target is now: opening a
  // menu copies the bar again, and the title pressed is no longer in it.
  document.addEventListener("mousedown", (e) => {
    if (!e.composedPath().includes(bar)) closeMenus();
  });
  window.addEventListener("blur", closeMenus);
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") closeMenus();
    if (closesTab(e)) {
      e.preventDefault();
      closeFront();
    }
  });

  // closesTab says a keystroke is the one that closes a tab: W with Command
  // or Control and nothing else, as in everything that has tabs.
  function closesTab(e) {
    return (e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey &&
      String(e.key).toLowerCase() === "w";
  }

  // closeFront closes the tab in front. The last one is the window's own to
  // close, so where there is only one the application is asked to, and
  // anywhere else nothing happens: a page cannot shut the window it is in.
  function closeFront() {
    if (!active) return;
    if (tabs.length < 2) {
      native("close-window");
      return;
    }
    void closeTab(active);
  }

  // closeTab lets go of a score, asking first about work that is not saved.
  async function closeTab(tab, { ask = true } = {}) {
    if (tabs.length < 2 || !tabs.includes(tab)) return;
    if (ask) {
      const w = tab.frame.contentWindow;
      if (w?.gscoreTab?.offerToSave) {
        // In front, so the question is asked where it can be seen.
        select(tab);
        if (!(await w.gscoreTab.offerToSave())) return;
      }
    }
    // Not the first score, which the server keeps and empties, and which
    // may be given a file again.
    if (tab.token !== "default") closed.add(tab.token);
    try {
      await fetch("/api/session?close=" + encodeURIComponent(tab.token), { method: "POST" });
    } catch (_) {
      /* the server has gone; the tab goes anyway */
    }
    const i = tabs.indexOf(tab);
    tabs.splice(i, 1);
    tab.frame.remove();
    if (active === tab) {
      const back = tab.from && tabs.includes(tab.from) ? tab.from : tabs[Math.min(i, tabs.length - 1)];
      active = null;
      select(back);
    } else {
      render();
    }
  }

  // openTab makes a score of its own on the server and a tab for it, which
  // runs the command that brought it about.
  async function openTab(run) {
    opening++;
    try {
      const res = await fetch("/api/session", { method: "POST" });
      if (!res.ok) throw new Error((await res.text()).trim() || res.statusText);
      const d = await res.json();
      const tab = addTab(d.session, run, active);
      select(tab);
      return tab;
    } finally {
      opening--;
    }
  }

  // sessions is what the server has open, in the order of the tabs.
  async function sessions() {
    try {
      const res = await fetch("/api/sessions");
      if (!res.ok) return [];
      return (await res.json()).sessions || [];
    } catch (_) {
      return [];
    }
  }

  // sync gives a tab to every score the server has open that has none —
  // opened by a script, or by another window on the same server. An empty
  // first score beside others is the one gscore opened on, which nobody
  // wants to see a tab for.
  async function sync() {
    if (opening) return;
    const all = await sessions();
    if (opening) return;
    const others = all.filter((s) => !s.default).length;
    for (const s of all) {
      if (tabs.some((t) => t.token === s.session)) continue;
      if (closed.has(s.session)) continue;
      if (s.default && s.pristine && (others > 0 || tabs.length > 0)) continue;
      addTab(s.session);
    }
    if (!tabs.length) addTab("default");
    if (!active) select(tabs[0]);
    render();
  }

  // What the editor in a tab asks of this page.
  window.gscoreTabs = {
    get nativeMenu() { return !!window.gscoreNativeMenu; },
    // The application reads MIDI keyboards itself: see MIDI.swift.
    get nativeMidi() { return !!window.gscoreNativeMidi; },
    // Which keyboard it is listening to, for whichever score is in front.
    get midiPort() { return midiPort; },
    get nativePrint() { return !!window.gscoreNativePrint; },

    // route says where a command that brings a score in should run:
    // "here", in the tab that asked, or "elsewhere", which this has seen to.
    // A file already open is the tab it is open in.
    async route(name, win) {
      const tab = tabOf(win);
      if (!tab) return "here";
      if (name.startsWith("open-path:")) {
        const path = name.slice("open-path:".length);
        const open = (await sessions()).find((s) => s.filename === path);
        if (open) {
          // One movement of a work. The others that have been closed since
          // come back with it, and the ones still open are left as they
          // are.
          if (open.movement) {
            try {
              await fetch("/api/session?movements=1&path=" + encodeURIComponent(path), { method: "POST" });
            } catch (_) {
              /* the one that is open is still the one to show */
            }
            await sync();
          }
          let there = tabs.find((t) => t.token === open.session);
          if (!there) there = addTab(open.session);
          select(there);
          return "elsewhere";
        }
      }
      let pristine = false;
      try {
        const res = await fetch(api("/api/info", tab.token));
        pristine = res.ok && (await res.json()).pristine === true;
      } catch (_) {
        /* asked nothing: a tab of its own is the safe answer */
      }
      if (pristine) return "here";
      await openTab(name);
      return "elsewhere";
    },

    // playing is a score saying it has started playing, or has stopped.
    //
    // The music goes on when another tab is brought to the front, and then
    // nothing on the screen says where it is coming from. So the tab it is
    // coming from carries a mark for as long as it sounds: the triangle of
    // the play button, which is what was pressed to start it.
    playing(win, on) {
      const tab = tabOf(win);
      if (!tab) return;
      tab.sound.hidden = !on;
      tab.el.classList.toggle("playing", !!on);
      arrows();
    },

    // ready is the editor in a tab saying it can be talked to.
    ready(win) {
      const tab = tabOf(win);
      if (!tab) return;
      tab.ready = true;
      // An editor that has just come up is not playing, whatever the one
      // it replaced in this frame was doing.
      tab.sound.hidden = true;
      tab.el.classList.remove("playing");
      for (const name of tab.waiting.splice(0)) win.gscoreCommand?.(name);
      if (tab === active) {
        native("menus");
        copyMenus();
      }
    },

    // title is what the score in a tab is called, with its star, and what
    // its tab says where that is something shorter: one movement of a work
    // goes by its own title there.
    title(win, name, label) {
      const tab = tabOf(win);
      if (!tab) return;
      tab.name = name;
      tab.label.textContent = label || baseName(name) || "untitled";
      tab.el.title = name;
      // A name is as wide as it is long, so what fits has changed.
      arrows();
      if (tab === active) {
        native("title:" + name);
        render();
      }
    },

    menus(win) {
      if (tabOf(win) !== active) return;
      native("menus");
      if (!openMenu()) copyMenus();
    },

    // native passes on something only the application can do, such as
    // printing, from the tab in front.
    native(win, message) {
      if (tabOf(win) !== active) return;
      if (message.startsWith("midi-listen:")) {
        midiPort = message.slice("midi-listen:".length);
        // Every score's menu says whether a keyboard is listened to,
        // since it is listened to for all of them.
        for (const t of tabs) {
          try {
            t.frame.contentWindow?.midiTick?.();
          } catch (_) {
            /* not loaded yet, and will ask when it is */
          }
        }
      }
      native(message);
    },

    // renamed has every tab say again what it is called: several of them
    // were saved together and are movements of one file now, which each
    // of them learns by asking.
    renamed() {
      for (const tab of tabs) {
        try {
          tab.frame.contentWindow?.gscoreTab?.renamed?.();
        } catch (_) {
          /* not loaded, and will say what it is when it is */
        }
      }
    },

    // closesTab and closeFront are the keystroke that closes a tab, for the
    // editor in a tab: the keys are its own while it is being worked in,
    // and it hands this one on.
    closesTab(e) {
      return closesTab(e);
    },
    closeFront(win) {
      if (tabOf(win) === active) closeFront();
    },

    // sync gives a tab to every score the server has open and this page
    // has none for: the other movements of a work one tab has just opened.
    sync() {
      return sync();
    },

    // show brings a score the server has just opened to the front: the
    // sheet one tab had made from its own score. A tab is made for it if
    // it has none.
    async show(token) {
      await sync();
      let tab = tabs.find((t) => t.token === token);
      if (!tab) tab = addTab(token);
      select(tab);
      render();
    },

    // done is a tab that was opened for a score and got none — the file
    // panel cancelled — going away again, without asking anything.
    done(win) {
      const tab = tabOf(win);
      if (tab) void closeTab(tab, { ask: false });
    },
  };

  // The application, talking to whichever tab is in front. A command sent
  // before the editor in it is up waits for it, rather than being lost: a
  // score double-clicked in the Finder arrives as one.
  //
  // And one sent before there is a tab at all waits for the first. The
  // tabs are made once the server has said what is open, which is after
  // this page has finished loading — and finished loading is when the
  // application hands over the file it was started with. That command
  // was dropped here: double-clicking a score started Gscore on an empty
  // one, and opened the score only where Gscore was running already.
  window.gscoreCommand = (name) => {
    if (!active) {
      early.push(name);
      return;
    }
    const w = active.frame.contentWindow;
    if (active.ready && w?.gscoreCommand) w.gscoreCommand(name);
    else active.waiting.push(name);
  };
  // What the application's MIDI sends: a key pressed goes to the score in
  // front, and the list of keyboards to every score, since whichever asked
  // is waiting for it.
  window.gscoreMidiIn = (note, velocity) => {
    try {
      active?.frame.contentWindow?.gscoreMidiIn?.(note, velocity);
    } catch (_) {
      /* not loaded yet */
    }
  };
  window.gscoreMidiSources = (list) => {
    for (const t of tabs) {
      try {
        t.frame.contentWindow?.gscoreMidiSources?.(list);
      } catch (_) {
        /* not loaded yet */
      }
    }
  };
  window.gscoreMenuTree = () => {
    try {
      return active?.frame.contentWindow?.gscoreMenuTree?.() || [];
    } catch (_) {
      return [];
    }
  };

  // Scores opened on the server some other way get their tabs when the
  // window comes back to the front.
  window.addEventListener("focus", () => void sync());

  void sync();
})();
