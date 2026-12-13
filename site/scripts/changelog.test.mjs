// The /changelog page reads the repo's CHANGELOG.md (written by changelogen on each release).
import assert from "node:assert/strict";
import { test } from "node:test";
import { spawnSync } from "node:child_process";
import { cpSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { inlineCode, loadChangelog, parseChangelog, releaseDates } from "../src/lib/changelog.ts";

const root = resolve(import.meta.dirname, "..");

const sample = `# Changelog

## v0.1.24

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.23...v0.1.24)

### Features

- **site:** Try the real Orso app on the landing page at /try ([756af86a](https://github.com/Blaise1030/CMS/commit/756af86a))
- Open the Tasks picker as a palette ([#270](https://github.com/Blaise1030/CMS/pull/270))

### Fixes

- **web:** Unblock the release build (\`vue-tsc\` types in Page details)

## v0.1.23

### Performance

- **ui:** Keep the workspace responsive ([#265](https://github.com/Blaise1030/CMS/pull/265))
`;

test("splits the file into releases, newest first, with their groups and items", () => {
  const releases = parseChangelog(sample);
  assert.deepEqual(releases.map((r) => r.version), ["0.1.24", "0.1.23"]);
  assert.deepEqual(releases[0].groups.map((g) => [g.title, g.items.length]), [["Features", 2], ["Fixes", 1]]);
  assert.deepEqual(releases[1].groups.map((g) => g.title), ["Performance"]);
});

test("reads the scope, the text and the commit or PR link of each item", () => {
  const [feature, untitled] = parseChangelog(sample)[0].groups[0].items;
  assert.deepEqual(feature, {
    scope: "site",
    text: "Try the real Orso app on the landing page at /try",
    ref: { label: "756af86a", href: "https://github.com/Blaise1030/orso/commit/756af86a" },
  });
  assert.equal(untitled.scope, undefined);
  assert.equal(untitled.ref?.label, "#270");
  const fix = parseChangelog(sample)[0].groups[1].items[0];
  assert.equal(fix.text, "Unblock the release build (`vue-tsc` types in Page details)");
  assert.equal(fix.ref, undefined);
});

test("points links at the orso repo, not the old CMS path", () => {
  const [latest] = parseChangelog(sample);
  assert.equal(latest.compare, "https://github.com/Blaise1030/orso/compare/v0.1.23...v0.1.24");
  assert.doesNotMatch(JSON.stringify(parseChangelog(sample)), /Blaise1030\/CMS/i);
});

test("dates each release by its release commit on main", () => {
  const log = "2026-12-12 chore(release): v0.1.24\n2026-12-10 chore(release): v0.1.23 (#266)\n2026-12-09 fix: unrelated\n";
  assert.deepEqual(releaseDates(log), { "0.1.24": "2026-12-12", "0.1.23": "2026-12-10" });
  assert.deepEqual(releaseDates(""), {});
});

test("splits inline code out of an item so it can render as <code>", () => {
  assert.deepEqual(inlineCode("Unblock the build (`vue-tsc` types)"), [
    { code: false, text: "Unblock the build (" },
    { code: true, text: "vue-tsc" },
    { code: false, text: " types)" },
  ]);
});

test("the real CHANGELOG.md parses: every release has items", () => {
  const releases = parseChangelog(readFileSync(join(root, "..", "CHANGELOG.md"), "utf8"));
  assert.ok(releases.length > 10);
  for (const release of releases) {
    assert.match(release.version, /^\d+\.\d+\.\d+$/);
    assert.ok(release.groups.some((g) => g.items.length > 0), `v${release.version} has no items`);
  }
});

test("the built /changelog page lists the releases and the footer links to it", () => {
  const page = readFileSync(join(root, "dist", "changelog", "index.html"), "utf8");
  const latest = parseChangelog(readFileSync(join(root, "..", "CHANGELOG.md"), "utf8"))[0];
  assert.match(page, /<h1[^>]*>Changelog<\/h1>/);
  assert.match(page, new RegExp(`id="v${latest.version.replaceAll(".", "-")}"`));
  assert.match(readFileSync(join(root, "dist", "index.html"), "utf8"), /href="\/changelog\/"/);
});

test("without git history the releases still show, just without dates", () => {
  const dir = mkdtempSync(join(tmpdir(), "changelog-nogit-"));
  try {
    writeFileSync(join(dir, "CHANGELOG.md"), sample);
    const releases = loadChangelog(join(dir, "CHANGELOG.md"));
    assert.deepEqual(releases.map((r) => [r.version, r.date]), [["0.1.24", undefined], ["0.1.23", undefined]]);
  } finally { rmSync(dir, { recursive: true, force: true }); }
});

test("a site with no CHANGELOG.md builds a /changelog page that says there are no releases yet", () => {
  assert.deepEqual(loadChangelog(join(tmpdir(), "no-such-dir", "CHANGELOG.md")), []);
  // Build a copy of the site outside the repo, so ../CHANGELOG.md doesn't exist.
  const dir = mkdtempSync(join(tmpdir(), "changelog-empty-"));
  try {
    for (const path of ["src", "public", "integrations", "astro.config.mjs", "package.json"]) cpSync(join(root, path), join(dir, path), { recursive: true });
    symlinkSync(join(root, "node_modules"), join(dir, "node_modules"), "dir");
    const result = spawnSync(process.execPath, [join(root, "node_modules/astro/bin/astro.mjs"), "build"], { cwd: dir, encoding: "utf8", env: process.env });
    assert.equal(result.status, 0, result.stdout + result.stderr);
    const page = readFileSync(join(dir, "dist", "changelog", "index.html"), "utf8");
    assert.match(page, /No releases yet\./);
    assert.doesNotMatch(page, /<ol/);
  } finally { rmSync(dir, { recursive: true, force: true }); }
});

test("a release that changes CHANGELOG.md redeploys the site, with the history the dates need", () => {
  const workflow = readFileSync(join(root, "..", ".github", "workflows", "deploy-site.yml"), "utf8");
  const sitePaths = workflow.match(/paths: &site-paths\n((?:\s+(?:- .+|#.*)\n)+)/)[1];
  assert.match(sitePaths, /^\s+- "CHANGELOG\.md"$/m);
  assert.match(workflow, /actions\/checkout@v\d+\n\s+with:\n(?:\s+.+\n)*?\s+fetch-depth: 0\n/);
});
