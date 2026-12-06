import { spawnSync } from "node:child_process";
import assert from "node:assert/strict";
import { generateKeyPairSync } from "node:crypto";
import { existsSync, mkdtempSync, readFileSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";
import { buildDocument, originError } from "./build-catalog.ts";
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
  const source = join(mkdtempSync(join(tmpdir(), "catalog-src-")), "catalog.ts");
  writeFileSync(source, "export const catalog = [];\n");
  const r = run(
    ["--source", source, "--skills-dir", join(fixtures, "skills"), "--public-key-file", join(fixtures, "test-public-key.txt")],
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

test("http://localhost and http://127.0.0.1 origins are allowed", () => {
  for (const origin of ["http://localhost:8787", "http://127.0.0.1:8787"]) {
    const r = run(fixtureArgs, { PLUGINS_API_ORIGIN: origin });
    assert.equal(r.status, 0, r.stderr);
  }
});

test("an origin with a path, query or hash fails with a named error and writes nothing", () => {
  const cases: [string, RegExp][] = [
    ["https://x.workers.dev/api", /PLUGINS_API_ORIGIN must not have a path/],
    ["https://x.workers.dev/?a=1", /PLUGINS_API_ORIGIN must not have a query string/],
    ["https://x.workers.dev?", /PLUGINS_API_ORIGIN must not have a query string/],
    ["https://x.workers.dev/#top", /PLUGINS_API_ORIGIN must not have a hash/],
  ];
  for (const [origin, message] of cases) {
    const r = run(fixtureArgs, { PLUGINS_API_ORIGIN: origin });
    assert.notEqual(r.status, 0, origin);
    assert.match(r.stderr, message, origin);
    assert.equal(existsSync(join(r.out, "generated")), false, origin);
    assert.equal(existsSync(join(r.out, "src")), false, origin);
  }
});

test("a trailing slash on the origin is accepted and not doubled", () => {
  assert.equal(originError("https://p.example/"), null);
  const r = run(fixtureArgs, { PLUGINS_API_ORIGIN: "https://p.example/" });
  assert.equal(r.status, 0, r.stderr);
  const doc = JSON.parse(readFileSync(join(r.out, "generated/catalog.json"), "utf8"));
  assert.equal(doc.entries[0].skill.url, "https://p.example/v1/skills/resend/skill-1.0.0.tar.gz");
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

// npm scripts run the CLI by a relative path. If the entry-script check failed (as
// `import.meta.main` does before Node 24.2) the CLI would do nothing and exit 0.
test("the CLI runs when started by a relative path or a symlink", () => {
  const dir = mkdtempSync(join(tmpdir(), "catalog-src-"));
  writeFileSync(join(dir, "bad.ts"), `export const catalog = ${JSON.stringify([{ ...fixture[0], id: "Bad!" }])};\n`);
  const link = join(dir, "cli-link.ts");
  symlinkSync(cli, link);
  for (const entry of ["scripts/build-catalog.ts", link]) {
    const r = spawnSync(process.execPath, [entry, "--check", "--source", join(dir, "bad.ts")], {
      cwd: root,
      env: { PATH: process.env.PATH },
      encoding: "utf8",
    });
    assert.notEqual(r.status, 0, entry);
    assert.match(r.stderr, /Bad!/, entry);
  }
});

test("buildDocument is compact and keeps generated_at", () => {
  const text = buildDocument(fixture, "https://p.example", "2026-01-02T03:04:05.000Z");
  assert.ok(!/[\n]|\s{2}/.test(text));
  assert.equal(JSON.parse(text).generated_at, "2026-01-02T03:04:05.000Z");
});
