import { spawnSync } from "node:child_process";
import assert from "node:assert/strict";
import { generateKeyPairSync } from "node:crypto";
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";
import { buildDocument } from "./build-catalog.ts";
import { verifyBytes } from "./sign.ts";
import { catalog as fixture } from "../test/fixtures/catalog.ts";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const fixtures = join(root, "test/fixtures");
const cli = join(root, "scripts/build-catalog.ts");
const pem = readFileSync(join(fixtures, "test-key.pem"), "utf8");
const pub = readFileSync(join(fixtures, "test-public-key.txt"), "utf8").trim();

function run(args: string[], env: Record<string, string | undefined>) {
  const out = mkdtempSync(join(tmpdir(), "catalog-out-"));
  const full = {
    PATH: process.env.PATH,
    PLUGINS_CATALOG_SIGNING_KEY: pem,
    PLUGINS_API_ORIGIN: "https://p.example",
    ...env,
  };
  const r = spawnSync(process.execPath, [cli, "--out", out, ...args], {
    cwd: root,
    env: full as NodeJS.ProcessEnv,
    encoding: "utf8",
  });
  return { ...r, out };
}
const fixtureArgs = [
  "--source", join(fixtures, "catalog.ts"),
  "--skills-dir", join(fixtures, "skills"),
  "--public-key-file", join(fixtures, "test-public-key.txt"),
];

test("builds, signs and writes the fixture catalog", async () => {
  const r = run(fixtureArgs, {});
  assert.equal(r.status, 0, r.stderr);
  const bytes = readFileSync(join(r.out, "generated/catalog.json"));
  const doc = JSON.parse(bytes.toString("utf8"));
  assert.equal(doc.schema, 1);
  assert.equal(doc.entries.length, 1);
  assert.equal(doc.entries[0].skill.url, "https://p.example/v1/skills/resend/skill-1.0.0.tar.gz");
  const sig = readFileSync(join(r.out, "generated/catalog.json.sig"), "utf8");
  assert.equal(verifyBytes(bytes, sig, pub), true);
  const signed = await import(pathToFileURL(join(r.out, "src/generated/signed.ts")).href);
  assert.equal(signed.CATALOG_JSON, bytes.toString("utf8"));
  assert.equal(signed.CATALOG_SIG, sig);
});

test("empty source builds an empty signed catalog", () => {
  const r = run(
    ["--skills-dir", join(fixtures, "skills"), "--public-key-file", join(fixtures, "test-public-key.txt")],
    {},
  );
  assert.equal(r.status, 0, r.stderr);
  const bytes = readFileSync(join(r.out, "generated/catalog.json"));
  assert.deepEqual(JSON.parse(bytes.toString("utf8")).entries, []);
  const sig = readFileSync(join(r.out, "generated/catalog.json.sig"), "utf8");
  assert.equal(verifyBytes(bytes, sig, pub), true);
});

test("missing signing key fails and writes nothing", () => {
  const r = run(fixtureArgs, { PLUGINS_CATALOG_SIGNING_KEY: undefined });
  assert.notEqual(r.status, 0);
  assert.match(r.stderr, /PLUGINS_CATALOG_SIGNING_KEY/);
  assert.equal(existsSync(join(r.out, "generated")), false);
  assert.equal(existsSync(join(r.out, "src")), false);
});

test("missing or non-https origin fails", () => {
  for (const origin of [undefined, "http://p.example", "not a url"]) {
    const r = run(fixtureArgs, { PLUGINS_API_ORIGIN: origin });
    assert.notEqual(r.status, 0, String(origin));
    assert.match(r.stderr, /PLUGINS_API_ORIGIN/);
    assert.equal(existsSync(join(r.out, "generated")), false);
  }
});

test("http://localhost origin is allowed", () => {
  const r = run(fixtureArgs, { PLUGINS_API_ORIGIN: "http://localhost:8787" });
  assert.equal(r.status, 0, r.stderr);
});

test("a key that does not match the public key file is rejected", () => {
  const other = generateKeyPairSync("ed25519").privateKey.export({ type: "pkcs8", format: "pem" }) as string;
  const r = run(fixtureArgs, { PLUGINS_CATALOG_SIGNING_KEY: other });
  assert.notEqual(r.status, 0);
  assert.match(r.stderr, /public key mismatch/);
  assert.equal(existsSync(join(r.out, "generated")), false);
});

test("the placeholder public key file is a mismatch, not a crash", () => {
  const args = [...fixtureArgs];
  args[args.indexOf("--public-key-file") + 1] = join(root, "catalog-public-key.txt");
  const r = run(args, {});
  assert.notEqual(r.status, 0);
  assert.match(r.stderr, /public key mismatch/);
});

test("--check needs no env and writes nothing", () => {
  const r = run(["--check", ...fixtureArgs], {
    PLUGINS_CATALOG_SIGNING_KEY: undefined,
    PLUGINS_API_ORIGIN: undefined,
  });
  assert.equal(r.status, 0, r.stderr);
  assert.equal(existsSync(join(r.out, "generated")), false);
});

test("--check prints validation errors one per line", () => {
  const dir = mkdtempSync(join(tmpdir(), "catalog-src-"));
  const bad = [{ ...fixture[0], id: "Bad!" }, { ...fixture[0], min_app_version: "1.2" }];
  writeFileSync(
    join(dir, "bad.ts"),
    `export const catalog = ${JSON.stringify(bad)};\n`,
  );
  const r = run(
    ["--check", "--source", join(dir, "bad.ts"), "--skills-dir", join(fixtures, "skills")],
    {},
  );
  assert.notEqual(r.status, 0);
  const lines = r.stderr.trim().split("\n");
  assert.ok(lines.length >= 2, r.stderr);
});

test("buildDocument is compact and keeps generated_at", () => {
  const text = buildDocument(fixture, "https://p.example", "2026-01-02T03:04:05.000Z");
  assert.ok(!/[\n]|\s{2}/.test(text));
  assert.equal(JSON.parse(text).generated_at, "2026-01-02T03:04:05.000Z");
});
