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

Try Orso in the browser.
No install needed.

Thanks, Sam, for reporting the \`/try\` crash.

### Features

- **site:** Try the real Orso app on the landing page at /try ([756af86a](https://github.com/Blaise1030/CMS/commit/756af86a))
- Open the Tasks picker as a palette ([#270](https://github.com/Blaise1030/CMS/pull/270))

### Fixes

- **web:** Unblock the release build (\`vue-tsc\` types in Page details)

### Thanks

- Thanks, @sam, for reporting Try page is blank ([#12](https://github.com/Blaise1030/orso/issues/12))

## v0.1.23

### Performance

- **ui:** Keep the workspace responsive ([#265](https://github.com/Blaise1030/CMS/pull/265))

### Reverts

- **site:** Bring back the old hero ([a1b2c3d4](https://github.com/Blaise1030/CMS/commit/a1b2c3d4))
`;

test("splits the file into releases, newest first, with their groups and items", () => {
  const releases = parseChangelog(sample);
  assert.deepEqual(releases.map((r) => r.version), ["0.1.24", "0.1.23"]);
  assert.deepEqual(releases[0].groups.map((g) => [g.title, g.items.length]), [["Features", 2], ["Fixes", 1], ["Thanks", 1]]);
  assert.deepEqual(releases[1].groups.map((g) => [g.title, g.items.length]), [["Performance", 1], ["Reverts", 1]]);
});

test("reads the scope, the text and the commit or PR link of each item", () => {
  const [feature, untitled] = parseChangelog(sample)[0].groups[0].items;
  assert.deepEqual(feature, {
    scope: "site",
    text: "Try the real Orso app on the landing page at /try",
    ref: { label: "756af86a", href: "https://github.com/Blaise1030/orso/commit/756af86a" },
  });
  assert.deepEqual(untitled, {
    scope: undefined,
    text: "Open the Tasks picker as a palette",
    ref: { label: "#270", href: "https://github.com/Blaise1030/orso/pull/270" },
  });
  const fix = parseChangelog(sample)[0].groups[1].items[0];
  assert.equal(fix.text, "Unblock the release build (`vue-tsc` types in Page details)");
  assert.equal(fix.ref, undefined);
});

test("reads the release's write-up paragraphs and its thanks lines", () => {
  const [latest, older] = parseChangelog(sample);
  assert.deepEqual(latest.notes, ["Try Orso in the browser. No install needed.", "Thanks, Sam, for reporting the `/try` crash."]);
  assert.deepEqual(older.notes, []);
  assert.deepEqual(latest.groups[2].items[0], {
    scope: undefined,
    text: "Thanks, @sam, for reporting Try page is blank",
    ref: { label: "#12", href: "https://github.com/Blaise1030/orso/issues/12" },
  });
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

test("loadChangelog dates each release from the repo's git history", () => {
  const dir = mkdtempSync(join(tmpdir(), "changelog-git-"));
  const git = (args, date) => {
    const env = { ...process.env, GIT_AUTHOR_DATE: date, GIT_COMMITTER_DATE: date };
    const result = spawnSync("git", ["-c", "user.name=t", "-c", "user.email=t@example.com", ...args], { cwd: dir, env, encoding: "utf8" });
    assert.equal(result.status, 0, result.stderr);
  };
  try {
    git(["init", "-q"]);
    writeFileSync(join(dir, "CHANGELOG.md"), sample);
    git(["add", "CHANGELOG.md"]);
    git(["commit", "-q", "-m", "chore(release): v0.1.23 (#266)"], "2026-12-10T10:00:00Z");
    git(["commit", "-q", "--allow-empty", "-m", "fix: something else"], "2026-12-11T10:00:00Z");
    git(["commit", "-q", "--allow-empty", "-m", "chore(release): v0.1.24"], "2026-12-12T10:00:00Z");
    const releases = loadChangelog(join(dir, "CHANGELOG.md"));
    assert.deepEqual(releases.map((r) => [r.version, r.date]), [["0.1.24", "2026-12-12"], ["0.1.23", "2026-12-10"]]);
  } finally { rmSync(dir, { recursive: true, force: true }); }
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
  assert.ok(releases.length > 0);
  for (const release of releases) {
    assert.match(release.version, /^\d+\.\d+\.\d+$/);
    assert.ok(release.groups.some((g) => g.items.length > 0), `v${release.version} has no items`);
  }
});

// `npm test` builds the site first (package.json), so dist/ is this commit's build.
test("the built /changelog page shows each release's groups, items, links and date", () => {
  const page = readFileSync(join(root, "dist", "changelog", "index.html"), "utf8");
  const releases = parseChangelog(readFileSync(join(root, "..", "CHANGELOG.md"), "utf8"));
  assert.match(page, /<h1[^>]*>Changelog<\/h1>/);
  for (const release of releases) {
    // The release's own block: from its anchor to the next release's.
    const block = page.split(`id="v${release.version.replaceAll(".", "-")}"`)[1]?.split(/id="v\d+-\d+-\d+"/)[0];
    assert.ok(block, `v${release.version} is missing`);
    assert.match(block, />v\d+\.\d+\.\d+<\/a>/);
    assert.match(block, /<time datetime="\d{4}-\d{2}-\d{2}">/, `v${release.version} has no date`);
    const group = release.groups.find((g) => g.items.length > 0);
    assert.match(block, new RegExp(`>${group.title}</h3>`));
    const item = group.items[0];
    if (item.scope) assert.ok(block.includes(`>${item.scope}<`), `v${release.version}: scope ${item.scope} missing`);
    if (item.ref) assert.ok(block.includes(`href="${item.ref.href}"`), `v${release.version}: link ${item.ref.href} missing`);
  }
  const withCode = releases.flatMap((r) => r.groups.flatMap((g) => g.items)).find((i) => i.text.includes("`"));
  if (withCode) assert.ok(page.includes(`<code class="rounded-sm bg-sand px-1 font-mono text-small">${inlineCode(withCode.text).find((p) => p.code).text}</code>`));
});

test("the footer links to /changelog/ on every page", () => {
  for (const path of ["index.html", "blog/index.html", "changelog/index.html"]) {
    const footer = readFileSync(join(root, "dist", path), "utf8").match(/<footer[\s\S]*?<\/footer>/)?.[0] ?? "";
    assert.match(footer, /href="\/changelog\/"/, `${path}: footer has no /changelog/ link`);
  }
});

test("without git history the releases still show, just without dates", () => {
  const dir = mkdtempSync(join(tmpdir(), "changelog-nogit-"));
  try {
    writeFileSync(join(dir, "CHANGELOG.md"), sample);
    const releases = loadChangelog(join(dir, "CHANGELOG.md"));
    assert.deepEqual(releases.map((r) => [r.version, r.date]), [["0.1.24", undefined], ["0.1.23", undefined]]);
  } finally { rmSync(dir, { recursive: true, force: true }); }
});

/** Builds a copy of the site in a temp folder's site/, with `changelog` as its ../CHANGELOG.md (none when undefined), and returns its /changelog page. */
function buildChangelogPage(changelog) {
  const outer = mkdtempSync(join(tmpdir(), "changelog-build-"));
  const dir = join(outer, "site");
  try {
    for (const path of ["src", "public", "integrations", "astro.config.mjs", "package.json"]) cpSync(join(root, path), join(dir, path), { recursive: true });
    symlinkSync(join(root, "node_modules"), join(dir, "node_modules"), "dir");
    if (changelog !== undefined) writeFileSync(join(outer, "CHANGELOG.md"), changelog);
    const result = spawnSync(process.execPath, [join(root, "node_modules/astro/bin/astro.mjs"), "build"], { cwd: dir, encoding: "utf8", env: process.env });
    assert.equal(result.status, 0, result.stdout + result.stderr);
    return readFileSync(join(dir, "dist", "changelog", "index.html"), "utf8");
  } finally { rmSync(outer, { recursive: true, force: true }); }
}

test("a site with no CHANGELOG.md builds a /changelog page that says there are no releases yet", () => {
  assert.deepEqual(loadChangelog(join(tmpdir(), "no-such-dir", "CHANGELOG.md")), []);
  const page = buildChangelogPage(undefined);
  assert.match(page, /No releases yet\./);
  assert.doesNotMatch(page, /<ol/);
});

test("the /changelog page shows a release's write-up and its thanks", () => {
  const page = buildChangelogPage(sample);
  assert.match(page, /<p[^>]*>Try Orso in the browser\. No install needed\.<\/p>/);
  assert.ok(page.includes('Thanks, Sam, for reporting the <code class="rounded-sm bg-sand px-1 font-mono text-small">/try</code> crash.'));
  assert.match(page, />Thanks<\/h3>/);
  assert.ok(page.includes('Thanks, @sam, for reporting Try page is blank'));
  assert.ok(page.includes('href="https://github.com/Blaise1030/orso/issues/12"'));
});

test("a release that changes CHANGELOG.md redeploys the site, with the history the dates need", () => {
  // Reads the workflow file: there is no way to run GitHub's path filter locally.
  const workflow = readFileSync(join(root, "..", ".github", "workflows", "deploy-site.yml"), "utf8");
  // One checkout step in the file, so its fetch-depth is the deploy job's.
  assert.equal(workflow.match(/uses: actions\/checkout@/g)?.length, 1);
  const sitePaths = workflow.match(/paths: &site-paths\n((?:\s+(?:- .+|#.*)\n)+)/)[1];
  assert.match(sitePaths, /^\s+- "CHANGELOG\.md"$/m);
  // The checkout step's indented lines (line by line, so a missing value fails fast instead of backtracking).
  const checkout = workflow.match(/actions\/checkout@v\d+\n((?:[ \t]+\S.*\n)+)/)?.[1] ?? "";
  assert.match(checkout, /^[ \t]+fetch-depth: 0$/m);
});
