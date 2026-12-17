/*
 * share_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Reading a score out of the address bar: the score itself after #s=, or
 * after #k= the id of one the short link service keeps.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";

const src = readFileSync(new URL("./share.js", import.meta.url), "utf8");

// share.js in a page at this address, with a short link service that holds
// these entries.
function page(hash, { shortener = "https://links.example/", kept = {} } = {}) {
  const asked = [];
  const window = {
    location: { hash, search: "" },
    gscoreShortener: shortener,
    fetch: async (url) => {
      asked.push(url);
      const k = url.split("/").pop();
      return k in kept
        ? new Response(kept[k] + "\n")
        : new Response("no score has that link", { status: 404 });
    },
  };
  new Function("window", src)(window);
  return { share: window.gscoreShare, asked };
}

const packed = "ul" + Buffer.from([1, 0x9d, 0x55, 0x12]).toString("base64url");

test("a full link is read as it always was", async () => {
  const { share, asked } = page("#s=" + packed);
  const got = await share.fromLocation();
  assert.equal(got.kind, "gslink");
  assert.deepEqual([...got.bytes], [1, 0x9d, 0x55, 0x12]);
  assert.equal(asked.length, 0, "a full link asked the service for something");
});

test("a short link is fetched, then read the same way", async () => {
  const { share, asked } = page("#k=Xa83kdQ2pL", { kept: { Xa83kdQ2pL: packed } });
  const got = await share.fromLocation();
  assert.deepEqual(asked, ["https://links.example/Xa83kdQ2pL"]);
  assert.equal(got.kind, "gslink");
  assert.deepEqual([...got.bytes], [1, 0x9d, 0x55, 0x12]);
});

test("a short link that leads nowhere says so", async () => {
  const { share } = page("#k=Xa83kdQ2pL");
  await assert.rejects(share.fromLocation(), /does not lead to a score/);
});

test("with no service, a short link is not a score and nothing is asked", async () => {
  const { share, asked } = page("#k=Xa83kdQ2pL", { shortener: "" });
  assert.equal(await share.fromLocation(), null);
  assert.equal(asked.length, 0);
});

test("a fragment that is neither is nobody's business", async () => {
  const { share, asked } = page("#section-2");
  assert.equal(await share.fromLocation(), null);
  assert.equal(asked.length, 0);
});
