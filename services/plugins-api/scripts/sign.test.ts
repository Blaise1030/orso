import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { publicKeyRawB64, signBytes, verifyBytes } from "./sign.ts";

const fixtures = join(dirname(fileURLToPath(import.meta.url)), "../test/fixtures");
const pem = readFileSync(join(fixtures, "test-key.pem"), "utf8");
const pub = readFileSync(join(fixtures, "test-public-key.txt"), "utf8").trim();
const data = new TextEncoder().encode("hello catalog");

test("fixture key file has a test-only comment and still parses", () => {
  assert.match(pem, /^#.*test/i);
  assert.equal(publicKeyRawB64(pem), pub);
});

test("sign then verify succeeds", () => {
  assert.equal(verifyBytes(data, signBytes(data, pem), pub), true);
});

test("a flipped byte fails verification", () => {
  const sig = signBytes(data, pem);
  const bad = new Uint8Array(data);
  bad[0] ^= 1;
  assert.equal(verifyBytes(bad, sig, pub), false);
});

test("a wrong public key fails verification", () => {
  const other = Buffer.alloc(32, 7).toString("base64");
  assert.equal(verifyBytes(data, signBytes(data, pem), other), false);
});
