import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { addToChangelog, emptied, fixPrs, section, socialPost, thanksLines, writeUp } from "./release-notes.mjs";

const changelog = `# Changelog

## v0.2.0

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.30...v0.2.0)

### Fixes

- **chat:** Keep the draft when the agent restarts ([#360](https://github.com/Blaise1030/CMS/pull/360))

## v0.1.30

### Fixes

- **chat:** Clear running before recording turn_end ([#355](https://github.com/Blaise1030/CMS/pull/355))
`;

test("the write-up is the template without its comment, and applying empties it back to the comment", () => {
  const template = "<!--\nhow to\n-->\nChat keeps your draft.\n\nThanks, Sam, for reporting it.\n";
  assert.equal(writeUp(template), "Chat keeps your draft.\n\nThanks, Sam, for reporting it.");
  assert.equal(emptied(template), "<!--\nhow to\n-->\n");
  assert.equal(writeUp(emptied(template)), "");
});

test("the repo's template is empty between releases, and shows a thanks line", () => {
  const template = readFileSync(new URL("../release-notes.md", import.meta.url), "utf8");
  assert.equal(writeUp(template), "");
  assert.match(template, /^Thanks, <name>, for reporting <bug>\.$/m);
});

test("finds the fix PRs among squash-merge subjects", () => {
  const log = "fix(chat): keep the draft (#360)\nfeat: a thing (#361)\nfix: no PR number\nfix!: breaking fix (#362)\nci: x (#363)";
  assert.deepEqual(fixPrs(log), [360, 362]);
});

test("thanks only outside reporters, once per issue", () => {
  const issue = (number, login, authorAssociation) => ({ number, title: ` Draft lost (${number}) `, url: `https://github.com/Blaise1030/orso/issues/${number}`, authorAssociation, author: login && { login } });
  const lines = thanksLines([issue(1, "sam", "NONE"), issue(1, "sam", "NONE"), issue(2, "owner", "OWNER"), issue(3, "dependabot[bot]", "NONE"), issue(4, null, "NONE"), issue(5, "kim", "CONTRIBUTOR")]);
  assert.deepEqual(lines, [
    "- Thanks, @sam, for reporting Draft lost (1) ([#1](https://github.com/Blaise1030/orso/issues/1))",
    "- Thanks, @kim, for reporting Draft lost (5) ([#5](https://github.com/Blaise1030/orso/issues/5))",
  ]);
});

test("puts the write-up after the compare link and the thanks at the end of that release only", () => {
  const out = addToChangelog(changelog, "0.2.0", "Chat keeps your draft.", ["- Thanks, @sam, for reporting Draft lost ([#1](u))"]);
  assert.equal(out, changelog.replace("v0.2.0)\n", "v0.2.0)\n\nChat keeps your draft.\n").replace("pull/360))\n", "pull/360))\n\n### Thanks\n\n- Thanks, @sam, for reporting Draft lost ([#1](u))\n"));
  assert.equal(addToChangelog(changelog, "0.2.0", "", []), changelog);
  // The last section, and one without a compare link.
  assert.match(addToChangelog(changelog, "0.1.30", "Intro.", ["- t"]), /## v0\.1\.30\n\nIntro\.\n\n### Fixes\n\n.*\n\n### Thanks\n\n- t\n?$/);
  assert.throws(() => addToChangelog(changelog, "9.9.9", "x", []), /no "## v9\.9\.9" section/);
});

test("the social post leads with the write-up, links to /changelog and fits 280 characters", () => {
  const withNotes = addToChangelog(changelog, "0.2.0", "Chat keeps your draft.\n\nMore detail.", ["- Thanks, @sam, for reporting x ([#1](u))"]);
  assert.equal(socialPost(section(withNotes), "https://projectorso.cc/"), "orso v0.2.0: Chat keeps your draft. https://projectorso.cc/changelog/#v0-2-0");
  // No write-up: the items, without scopes, links or thanks.
  assert.equal(socialPost(section(withNotes.replace("Chat keeps your draft.\n\nMore detail.\n\n", ""), "0.2.0"), "https://x.cc"), "orso v0.2.0: Keep the draft when the agent restarts https://x.cc/changelog/#v0-2-0");
  const long = socialPost(section(addToChangelog(changelog, "0.2.0", "word ".repeat(100), [])), "https://projectorso.cc");
  assert.ok(long.length <= 280, `${long.length} characters`);
  assert.match(long, /… https:\/\/projectorso\.cc\/changelog\/#v0-2-0$/);
  assert.throws(() => section(changelog, "9.9.9"), /no v9\.9\.9 section/);
});

test("the CLI prints a post for the repo's newest release", () => {
  const result = spawnSync(process.execPath, [new URL("./release-notes.mjs", import.meta.url).pathname, "social"], { encoding: "utf8" });
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /^orso v\d+\.\d+\.\d+: .+ https:\/\/\S+\/changelog\/#v\d+-\d+-\d+\n$/);
  assert.ok(result.stdout.trim().length <= 280);
});
