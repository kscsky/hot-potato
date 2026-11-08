"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const { parseDeepLink, isSafeExternal } = require("../src/main/links.cjs");

test("parses workspace and issue deep links", () => {
  assert.equal(parseDeepLink("hotpotato://w/spud-lab"), "/w/spud-lab");
  assert.equal(
    parseDeepLink("hotpotato://w/spud-lab/issues/3e9f6092-0000"),
    "/w/spud-lab/issues/3e9f6092-0000",
  );
});

test("rejects unknown protocols and traversal", () => {
  assert.equal(parseDeepLink("https://example.com/w/spud-lab"), null);
  assert.equal(parseDeepLink("hotpotato://w/../../etc"), null);
  assert.equal(parseDeepLink("hotpotato://issues/abc"), null);
  assert.equal(parseDeepLink(""), null);
});

test("only http and https are external", () => {
  assert.equal(isSafeExternal("https://example.com/a"), true);
  assert.equal(isSafeExternal("http://localhost:3000/w/x"), true);
  assert.equal(isSafeExternal("file:///etc/passwd"), false);
  assert.equal(isSafeExternal("javascript:alert(1)"), false);
});
