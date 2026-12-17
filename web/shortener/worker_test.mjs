/*
 * worker_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The short-link service, run against a KV namespace kept in a Map.
 */

import { strict as assert } from "node:assert";
import test from "node:test";
import worker, { idFor, refusal, MAX_TEXT } from "./worker.js";

// A KV namespace as far as the worker uses one, counting the writes:
// those are what the free plan has fewest of.
function kv() {
  const m = new Map();
  return {
    m,
    writes: 0,
    async get(k) { return m.has(k) ? m.get(k) : null; },
    async put(k, v) { this.writes++; m.set(k, v); },
  };
}

// A link as link.go writes it: "ul", then base64url of the layout byte and
// whatever follows.
function link(bytes) {
  const s = Buffer.from([1, ...bytes]).toString("base64url");
  return "ul" + s;
}

const post = (body, headers = {}) =>
  new Request("https://links.example/", { method: "POST", body, headers });
const get = (path) => new Request("https://links.example" + path);

test("a score stored is the score given back", async () => {
  const env = { LINKS: kv() };
  const text = link([0x9d, 0x55, 0x12, 0x00, 0xff, 0x7e]);
  const res = await worker.fetch(post(text), env);
  assert.equal(res.status, 200);
  const { k } = await res.json();
  assert.match(k, /^[0-9A-Za-z]{10}$/);
  const back = await worker.fetch(get("/" + k), env);
  assert.equal(back.status, 200);
  assert.equal(await back.text(), text);
  assert.match(back.headers.get("Cache-Control"), /immutable/);
  assert.equal(back.headers.get("Access-Control-Allow-Origin"), "*");
});

test("the same score shared twice is one entry and one write", async () => {
  const env = { LINKS: kv() };
  const text = link([1, 2, 3, 4, 5]);
  const a = await (await worker.fetch(post(text), env)).json();
  const b = await (await worker.fetch(post(text), env)).json();
  assert.equal(a.k, b.k);
  assert.equal(env.LINKS.writes, 1);
});

test("two scores are two ids", async () => {
  assert.notEqual(await idFor(link([1])), await idFor(link([2])));
});

test("what is not a gscore link is not kept", async () => {
  const env = { LINKS: kv() };
  for (const bad of [
    "",
    "hello",
    "zaSGVsbG8",                                  // a front-page ABC link
    "ul" + Buffer.from([7, 1, 2]).toString("base64url"), // an unknown layout
    "ul abc",                                     // not base64url
    "ul" + "A".repeat(MAX_TEXT),                  // too big
  ]) {
    assert.notEqual(refusal(bad), "", `accepted ${bad.slice(0, 20)}`);
    const res = await worker.fetch(post(bad), env);
    assert.ok(res.status === 400 || res.status === 413, `${res.status} for ${bad.slice(0, 20)}`);
  }
  assert.equal(env.LINKS.writes, 0);
});

test("a body that says it is too big is refused before it is read", async () => {
  const env = { LINKS: kv() };
  const res = await worker.fetch(
    post("ulAQ", { "Content-Length": String(MAX_TEXT * 2) }), env);
  assert.equal(res.status, 413);
});

test("an id nobody made is not found", async () => {
  const res = await worker.fetch(get("/0123456789"), { LINKS: kv() });
  assert.equal(res.status, 404);
});

test("one address making links too fast is slowed down", async () => {
  const env = {
    LINKS: kv(),
    LIMITER: { limit: async () => ({ success: false }) },
  };
  const res = await worker.fetch(post(link([1, 2])), env);
  assert.equal(res.status, 429);
  assert.equal(env.LINKS.writes, 0);
});

test("a full day falls back rather than failing silently", async () => {
  const env = { LINKS: kv() };
  env.LINKS.put = async () => { throw new Error("KV put() limit exceeded for the day"); };
  const res = await worker.fetch(post(link([3])), env);
  assert.equal(res.status, 503);
});

test("a browser asking first may ask", async () => {
  const res = await worker.fetch(
    new Request("https://links.example/", { method: "OPTIONS" }), { LINKS: kv() });
  assert.equal(res.status, 204);
  assert.match(res.headers.get("Access-Control-Allow-Methods"), /POST/);
});
