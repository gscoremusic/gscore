/*
 * sharelink_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * File > Share as a link: the short link first, the full one a button away,
 * and the full one alone where there is no short one to be had.
 */

import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const grab = (name) => {
  const m = src.match(new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("app.js has no " + name);
  return m[0];
};
const shareView = new Function(grab("shareView") + "\nreturn shareView;")();

// What /api/share answers, for a score whose packing is n characters.
const answer = (n) => ({
  s: "ul" + "A".repeat(n - 2),
  long: "https://gscore.music/app/#s=",
  short: "https://gscore.music/app/#k=",
  max: 1000000,
  longish: 8000,
  shortener: "https://links.example",
});
const SHORT = "https://gscore.music/app/#k=Xa83kdQ2pL";

test("the short link is what is offered first, and the full one is a button away", () => {
  const v = shareView(answer(900), SHORT, "", "short");
  assert.equal(v.link, SHORT);
  assert.ok(v.canLong, "no way to the full link");
  assert.ok(!v.canShort);
  assert.match(v.note, /kept by gscore's link service/);
});

test("the full link, asked for, is the whole score and says nothing is kept", () => {
  const d = answer(900);
  const v = shareView(d, SHORT, "", "long");
  assert.equal(v.link, d.long + d.s);
  assert.ok(v.canShort, "no way back to the short link");
  assert.match(v.note, /Nothing is kept anywhere/);
  assert.doesNotMatch(v.note, /long link/, "a short score is not warned about");
});

test("a full link long enough to be cut on the way says so", () => {
  const v = shareView(answer(20000), SHORT, "", "long");
  assert.match(v.note, /some mail and chat programs cut long links/);
});

test("no short link to be had: the full one, and why", () => {
  const d = answer(900);
  const v = shareView(d, null, "the link service could not be reached", "short");
  assert.equal(v.link, d.long + d.s);
  assert.ok(!v.canShort && !v.canLong);
  assert.match(v.note, /No short link: the link service could not be reached/);
});

test("with no service configured, the full link says nothing about one", () => {
  const v = shareView({ ...answer(900), shortener: "" }, null, "", "short");
  assert.doesNotMatch(v.note, /short link/i);
});

test("a score too big for an address still has a short link", () => {
  const v = shareView(answer(1200000), SHORT, "", "long");
  assert.equal(v.link, SHORT, "the full link would not open, so it is not offered");
  assert.ok(!v.canLong);
  assert.doesNotMatch(v.note, /full link/);
});

test("too big and no short link: nothing to copy, and the file instead", () => {
  const v = shareView(answer(1200000), null, "the link service is full for today", "short");
  assert.equal(v.link, "");
  assert.match(v.note, /too big to share as a link/);
  assert.match(v.note, /full for today/);
  assert.match(v.note, /Send the \.gscore file instead/);
});

// shorten against a service that answers once.
function shortenWith(reply) {
  const asked = [];
  const fetch = async (url, init) => {
    asked.push({ url, init });
    if (reply instanceof Error) throw reply;
    return new Response(reply.body, { status: reply.status || 200 });
  };
  const f = new Function("fetch", "SHORTEN_TIMEOUT_MS",
    grab("shorten") + "\nreturn shorten;")(fetch, 1000);
  return { shorten: f, asked };
}

test("a short link is asked for with the packed score and nothing else", async () => {
  const { shorten, asked } = shortenWith({ body: '{"k":"Xa83kdQ2pL"}' });
  assert.equal(await shorten("https://links.example/", "ulAQID"), "Xa83kdQ2pL");
  assert.equal(asked[0].url, "https://links.example/");
  assert.equal(asked[0].init.method, "POST");
  assert.equal(asked[0].init.body, "ulAQID");
});

test("what the service refuses with is what the person is told", async () => {
  const { shorten } = shortenWith({ status: 503, body: "the link service is full for today" });
  await assert.rejects(shorten("https://links.example", "ulAQID"), /full for today/);
});

test("no answer at all is said plainly", async () => {
  const { shorten } = shortenWith(new TypeError("Failed to fetch"));
  await assert.rejects(shorten("https://links.example", "ulAQID"), /could not be reached/);
});

test("an id that is not one is not made into a link", async () => {
  const { shorten } = shortenWith({ body: '{"k":"../../etc"}' });
  await assert.rejects(shorten("https://links.example", "ulAQID"), /nonsense/);
});
