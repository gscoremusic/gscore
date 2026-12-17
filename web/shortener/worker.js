/*
 * worker.js - short links for shared scores.
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

/*
 * A shared score is a link with the whole score in it, after #s= — see
 * internal/format/gscore/link.go. A song is a few hundred characters of it
 * and a symphony half a million, and nobody pastes half a million
 * characters into a message. So the editor offers a short link first:
 *
 *   https://gscore.music/app/#k=Xa83kdQ2pL
 *
 * and this is where the score behind it is kept. Two requests, nothing else:
 *
 *   POST /        the text after #s=, in the body. Answers {"k": "<id>"}.
 *   GET  /<id>    the text that was stored under the id, as it was sent.
 *
 * The site itself stays on GitHub Pages, with no server: this is the one
 * piece that has to be able to write somewhere, which a static page cannot.
 * It runs as a Cloudflare Worker with a KV namespace for storage; see
 * wrangler.toml beside it for how it is deployed.
 *
 * The id is the score's own hash, not a counter. The same score shared
 * twice is one entry and one id, a second share costs no write, and an id
 * says nothing about how many others there are or where to find them.
 * Ten characters of base62 is sixty bits: the chance that two different
 * scores ever meet is not worth a line of code.
 *
 * What it refuses, so that it stays a store for scores and does not become
 * free hosting for anything somebody can base64:
 *
 *   - anything that is not a gscore link: the two letters "ul" (see
 *     share.js), base64url, and the layout byte link.go writes first;
 *   - anything bigger than MAX_TEXT;
 *   - more than a few new links a minute from one address, where the
 *     LIMITER binding is configured.
 *
 * Nothing expires. A link somebody put in a concert programme should still
 * open next year; each entry carries the day it was made, for whoever one
 * day wants to clear out the ones nobody opened.
 */

// MAX_TEXT is as long as a stored link may be, in characters. Twice what a
// browser opens as an address, since the point of a short link is that the
// long one never has to be opened; far under the 25 MB a KV value may be.
export const MAX_TEXT = 2_000_000;

// The layout byte link.go writes first. A newer gscore with a newer layout
// is a new number here as well.
const LAYOUTS = new Set([1]);

const ID = /^[0-9A-Za-z]{10}$/;
const TEXT = /^ul[A-Za-z0-9\-_]+$/;
const ALPHABET = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz";

// Anybody may read and write: the editor runs on gscore.music, on
// 127.0.0.1 on whatever port the desktop build chose, and in a page
// somebody saved. Writing is limited by what is accepted, not by who asks.
const CORS = {
  "Access-Control-Allow-Origin": "*",
  "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
  "Access-Control-Allow-Headers": "Content-Type",
  "Access-Control-Max-Age": "86400",
};

function answer(status, body, headers = {}) {
  const type = typeof body === "string" ? "text/plain; charset=utf-8" : "application/json";
  return new Response(typeof body === "string" ? body : JSON.stringify(body), {
    status,
    headers: { "Content-Type": type, ...CORS, ...headers },
  });
}

// idFor is ten characters of base62 from the SHA-256 of the text.
export async function idFor(text) {
  const sum = new Uint8Array(
    await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text)));
  // Sixty-four bits of the hash as one number, then base62 digits of it.
  let n = 0n;
  for (let i = 0; i < 8; i++) n = (n << 8n) | BigInt(sum[i]);
  let out = "";
  for (let i = 0; i < 10; i++) {
    out += ALPHABET[Number(n % 62n)];
    n /= 62n;
  }
  return out;
}

// layoutOf is the first byte of the packed score, read from the first four
// characters of its base64url, or -1.
function layoutOf(text) {
  try {
    const head = text.slice(2, 6).replace(/-/g, "+").replace(/_/g, "/");
    return atob(head).charCodeAt(0);
  } catch (_) {
    return -1;
  }
}

// refusal says why a text is not stored, or "" where it is fine.
export function refusal(text) {
  if (!text) return "nothing was sent";
  if (text.length > MAX_TEXT) {
    return `too big: ${text.length} characters, and a short link holds ${MAX_TEXT}`;
  }
  if (!TEXT.test(text)) return "not a gscore link";
  if (!LAYOUTS.has(layoutOf(text))) return "not a gscore link this service knows";
  return "";
}

async function store(request, env) {
  if (env.LIMITER) {
    const who = request.headers.get("CF-Connecting-IP") || "unknown";
    const { success } = await env.LIMITER.limit({ key: who });
    if (!success) return answer(429, "too many links at once: try again in a minute");
  }
  // Refused before it is read where the body says how big it is.
  const claimed = Number(request.headers.get("Content-Length") || 0);
  if (claimed > MAX_TEXT + 1024) {
    return answer(413, `too big: a short link holds ${MAX_TEXT} characters`);
  }
  const text = (await request.text()).trim();
  const why = refusal(text);
  if (why) return answer(text.length > MAX_TEXT ? 413 : 400, why);

  const k = await idFor(text);
  // Shared before: nothing to write. A write is what the free plan has
  // fewest of.
  if ((await env.LINKS.get(k)) === null) {
    try {
      await env.LINKS.put(k, text, {
        metadata: { made: new Date().toISOString().slice(0, 10) },
      });
    } catch (err) {
      // Most likely the day's writes are used up. The editor falls back
      // to the long link, which needs nothing from here.
      return answer(503, "the link service is full for today: " + err.message);
    }
  }
  return answer(200, { k });
}

async function fetchLink(k, env) {
  const text = await env.LINKS.get(k);
  if (text === null) return answer(404, "no score has that link");
  // An id is a hash of what it names, so what is behind it never changes
  // and can be kept by any cache for as long as it likes.
  return answer(200, text, { "Cache-Control": "public, max-age=31536000, immutable" });
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    if (request.method === "OPTIONS") return new Response(null, { status: 204, headers: CORS });
    if (request.method === "POST" && url.pathname === "/") return store(request, env);
    if (request.method === "GET") {
      const k = url.pathname.slice(1);
      if (ID.test(k)) return fetchLink(k, env);
      if (k === "") return answer(200, "gscore short links: see gscore.music");
    }
    return answer(404, "nothing here");
  },
};
