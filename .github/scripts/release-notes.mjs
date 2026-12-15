// Writes each release up once and reuses it (see .github/release-notes.md).
//
//   node .github/scripts/release-notes.mjs apply <version>   release-pr.yml, after changelogen: moves the
//       write-up in .github/release-notes.md, plus thanks lines for outside bug reporters, into CHANGELOG.md's
//       `## v<version>` section (the GitHub Release note and the site's /changelog), then empties the write-up.
//   node .github/scripts/release-notes.mjs social [version]  prints a post of at most 280 characters for that
//       release (default: the newest in CHANGELOG.md).
import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "..", "..");
const NOTES = resolve(root, ".github/release-notes.md");
const CHANGELOG = resolve(root, "CHANGELOG.md");
const SITE = resolve(root, "site/src/site.ts");

/** The write-up: the file without its instructions comment. */
export const writeUp = (template) => template.replace(/<!--[\s\S]*?-->/g, "").trim();
/** The file as it is between releases: only the instructions comment. */
export const emptied = (template) => (template.match(/<!--[\s\S]*?-->/)?.[0] ?? "") + "\n";

/** `fix` PR numbers from squash-merge subjects (`fix(scope): text (#123)`). */
export const fixPrs = (subjects) =>
  [...subjects.matchAll(/^fix(?:\([^)]*\))?!?: .* \(#(\d+)\)$/gm)].map((m) => Number(m[1]));

const TEAM = new Set(["OWNER", "MEMBER", "COLLABORATOR"]);
/** One line per issue opened by someone outside the team, deduplicated, in the order given. */
export function thanksLines(issues) {
  const seen = new Set();
  return issues
    .filter((i) => i.author && !TEAM.has(i.authorAssociation) && !i.author.login.endsWith("[bot]"))
    .filter((i) => !seen.has(i.number) && seen.add(i.number))
    .map((i) => `- Thanks, @${i.author.login}, for reporting ${i.title.trim()} ([#${i.number}](${i.url}))`);
}

/** Puts the write-up under the version's heading (after its compare link) and the thanks at the section's end. */
export function addToChangelog(changelog, version, notes, thanks) {
  const lines = changelog.split("\n");
  const start = lines.indexOf(`## v${version}`);
  if (start < 0) throw new Error(`CHANGELOG.md has no "## v${version}" section`);
  let end = lines.findIndex((l, i) => i > start && l.startsWith("## "));
  if (end < 0) end = lines.length;
  while (end > start + 1 && lines[end - 1] === "") end--;
  if (thanks.length) lines.splice(end, 0, "", "### Thanks", "", ...thanks);
  if (notes) {
    const compare = lines.findIndex((l, i) => i > start && i < end && l.startsWith("[compare changes]"));
    lines.splice((compare < 0 ? start : compare) + 1, 0, "", notes);
  }
  return lines.join("\n");
}

/** The `## v<version>` section's text (the newest when no version is given). */
export function section(changelog, version) {
  const parts = changelog.split(/^## v/m).slice(1);
  const part = version ? parts.find((p) => p.startsWith(`${version}\n`)) : parts[0];
  if (!part) throw new Error(`CHANGELOG.md has no ${version ? `v${version}` : "release"} section`);
  const [heading, ...body] = part.split("\n");
  return { version: heading.trim(), body: body.join("\n") };
}

/** The post: the write-up's first paragraph, else the release's items, cut to fit, then the /changelog link. */
export function socialPost({ version, body }, siteUrl) {
  const link = `${siteUrl.replace(/\/$/, "")}/changelog/#v${version.replaceAll(".", "-")}`;
  const intro = body.split(/^### /m)[0].replace(/^\[compare changes\].*$/m, "").trim().split(/\n\s*\n/)[0] ?? "";
  const items = [...body.matchAll(/^- (?:\*\*[^*]+:\*\* )?(.*?)(?: \(\[[^\]]+\]\([^)]+\)\))?$/gm)]
    .filter((m) => !m[1].startsWith("Thanks, "))
    .map((m) => m[1]);
  let text = `orso v${version}: ${(intro || items.join("; ")).replace(/\s+/g, " ")}`;
  const room = 280 - link.length - 1;
  if (text.length > room) text = text.slice(0, room - 1).trimEnd() + "…";
  return `${text} ${link}`;
}

function gh(args) {
  return JSON.parse(execFileSync("gh", args, { cwd: root, encoding: "utf8" }));
}

/** Issues closed by the `fix` PRs since the last tag, from GitHub. */
function closedIssues() {
  const git = (...args) => execFileSync("git", args, { cwd: root, encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] }).trim();
  let lastTag = "";
  try {
    lastTag = git("describe", "--tags", "--abbrev=0", "--match", "v*");
  } catch {
    // No tag yet: every commit is in the release.
  }
  const query = `query($owner: String!, $repo: String!, $pr: Int!) { repository(owner: $owner, name: $repo) {
    pullRequest(number: $pr) { closingIssuesReferences(first: 20) { nodes { number title url authorAssociation author { login } } } } } }`;
  return fixPrs(git("log", lastTag ? `${lastTag}..HEAD` : "HEAD", "--format=%s")).flatMap(
    (pr) =>
      gh(["api", "graphql", "-F", "owner={owner}", "-F", "repo={repo}", "-F", `pr=${pr}`, "-f", `query=${query}`]).data
        .repository.pullRequest?.closingIssuesReferences.nodes ?? [],
  );
}

function main([command, version]) {
  if (command === "apply" && version) {
    const template = readFileSync(NOTES, "utf8");
    let thanks = [];
    try {
      thanks = thanksLines(closedIssues());
    } catch (error) {
      // The release PR still opens; the maintainer can add thanks to the write-up by hand.
      console.log(`::warning::Couldn't look up bug reporters to thank: ${error.message}`);
    }
    writeFileSync(CHANGELOG, addToChangelog(readFileSync(CHANGELOG, "utf8"), version, writeUp(template), thanks));
    writeFileSync(NOTES, emptied(template));
  } else if (command === "social") {
    const siteUrl = readFileSync(SITE, "utf8").match(/\burl: "([^"]+)"/)[1];
    console.log(socialPost(section(readFileSync(CHANGELOG, "utf8"), version), siteUrl));
  } else {
    console.error("Usage: release-notes.mjs apply <version> | social [version]");
    process.exit(1);
  }
}

if (import.meta.main) main(process.argv.slice(2));
