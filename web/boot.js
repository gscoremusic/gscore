/*
 * gscore - a musical score editor
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Starting gscore in a browser with no server behind it.
 *
 * The interface talks to gscore over HTTP, and that does not change here: the
 * requests are answered by the same Go handlers, compiled to WebAssembly and
 * reached through a replacement for fetch. app.js is untouched and does not
 * know which it is talking to.
 */

(function () {
  /*
   * What the page comes up at, when nobody has said otherwise.
   *
   * A page is opened on whatever screen the reader has, and these days
   * that is usually a large one: the sizes the desktop build starts at —
   * eight pixels to a staff space, an interface drawn at the size it was
   * designed — come out small on it. The desktop build keeps those,
   * because somebody who installed it has a window they chose.
   *
   * Defaults, not settings. Anything the reader picks is remembered and
   * wins over these; these only decide what the first visit looks like.
   */
  //
  // A phone in the phone layout starts smaller: at fifteen a phone showed
  // a bar or two of one staff. This is only the first drawing: as soon as
  // the score is in, the strip is set to the size that puts all of its
  // staves on the screen (see fitPhoneZoom), and nine is about where that
  // usually lands.
  window.gscoreDefaults = { zoom: 15, uiScale: 1.5, phoneZoom: 9 };

  // Running as a page, the core is a WebAssembly module that takes a moment
  // to start. app.js runs as soon as it is parsed and immediately asks the
  // core for the score — so without something to wait on, that request goes
  // out to the network, the host answers 404, and the interface comes up
  // empty with no sign of why. This promise is what app.js waits on; the
  // desktop build has no boot.js, finds no promise, and carries straight on.
  let coreReady;
  window.gscoreCoreReady = new Promise((resolve) => {
    coreReady = resolve;
  });

  // Every path the interface asks the core for. Anything missing here goes
  // to the network instead, where there is nothing to answer it.
  const HANDLED = [
    /^\/api\//,
    /^\/score\.svg/,
    /^\/keysig\.svg/,
    /^\/timesig\.svg/,
    /^\/symbol\.png/,
    /^\/font\.otf/,
    /^\/print/,
  ];

  function isOurs(url) {
    return HANDLED.some((re) => re.test(url));
  }

  const realFetch = window.fetch.bind(window);

  // The version mark the page put on this script, to put on the core too.
  //
  // The editor and the core are one program in two files, and a browser that
  // keeps one and fetches the other has half of each. index.html stamps every
  // script with the version it was built with; taking the same stamp from
  // here puts it on the WebAssembly as well, so the pair is always from one
  // build. Read now rather than inside start(), because currentScript is only
  // this script while this script is being run.
  const stamp = (document.currentScript && document.currentScript.src &&
                 new URL(document.currentScript.src, location.href).search) || "";

  window.fetch = async function (input, init) {
    const url = typeof input === "string" ? input : input.url;
    const path = url.startsWith("http") ? new URL(url).pathname + new URL(url).search : url;

    if (!isOurs(path) || typeof window.gscoreFetch !== "function") {
      return realFetch(input, init);
    }

    const method = (init && init.method) || "GET";
    let body = null;
    if (init && init.body) {
      body =
        init.body instanceof ArrayBuffer
          ? new Uint8Array(init.body)
          : new Uint8Array(await new Response(init.body).arrayBuffer());
    }

    const res = window.gscoreFetch(method, path, body);
    // Every header the core set, not only the type: one of them tells the
    // player that the music has run out.
    const headers = { "Content-Type": res.contentType || "application/octet-stream" };
    if (res.headers) Object.assign(headers, res.headers);
    return new Response(res.body, { status: res.status, headers });
  };

  // A score carried in the address bar, put into the core before the
  // interface asks it for one.
  //
  // This is the other half of what the front page's share button does. The
  // part of a URL after the # never leaves the browser, so a shared score
  // was never uploaded anywhere and there is nothing to fetch here: the
  // notes are in the link, and they go straight in through the same /api/open
  // the file dialog uses.
  async function openShared() {
    if (!window.gscoreShare) return;
    let score;
    try {
      score = await window.gscoreShare.fromLocation();
    } catch (err) {
      // A short link that leads nowhere — the service down, the score
      // gone — is said, since somebody clicked it expecting music and
      // would otherwise get an empty page and no reason. Any other
      // fragment that is not a score is most of them, and is nobody's
      // business.
      if (/[#&]k=/.test(location.hash)) {
        window.alert("Could not open the shared score: " + err.message);
      }
      return;
    }
    if (!score) return;
    try {
      // The name is how the core picks which importer to use, so the
      // fragment's own word for what it is carrying becomes the extension.
      await window.fetch("/api/open?name=shared." + score.kind, {
        method: "POST",
        body: score.bytes,
      });
    } catch (err) {
      console.error("could not open the shared score:", err);
    }
  }

  // The desktop build opens files through the system dialog; a page cannot, so
  // the hidden file input does the work and app.js already falls back to it.
  window.gscoreReady = function () {
    document.body.classList.add("wasm");
    const el = document.getElementById("status");
    if (el) el.textContent = "Ready";
    // The interface waits on this promise before asking for a score, so the
    // shared one has to be in place before it resolves.
    openShared().finally(coreReady);
  };

  async function start() {
    const el = document.getElementById("status");
    if (el) el.textContent = "Loading gscore…";

    const go = new Go();
    const resp = await realFetch("gscore.wasm" + stamp);
    // Streaming compilation avoids holding the whole module twice, but not
    // every host serves wasm with the right type, so fall back.
    let result;
    try {
      result = await WebAssembly.instantiateStreaming(resp.clone(), go.importObject);
    } catch (_) {
      const bytes = await resp.arrayBuffer();
      result = await WebAssembly.instantiate(bytes, go.importObject);
    }
    go.run(result.instance);
  }

  window.addEventListener("DOMContentLoaded", () => {
    start().catch((err) => {
      const el = document.getElementById("status");
      if (el) el.textContent = "Could not start gscore: " + err;
      console.error(err);
      // Let the interface come up anyway and say so, rather than hang.
      coreReady();
    });
  });
})();
