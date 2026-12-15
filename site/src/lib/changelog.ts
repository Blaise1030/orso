import { execFileSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";

/**
 * The repo's CHANGELOG.md, read for the /changelog page. changelogen writes one `## vX.Y.Z` section
 * per release with `### Features` / `### Fixes` / `### Performance` groups of
 * `- **scope:** Text ([ref](url))` items (see changelog.config.json), after the release's write-up paragraphs
 * and before its `### Thanks` group (.github/scripts/release-notes.mjs adds both). The file has no dates, so each
 * release is dated by its `chore(release): vX.Y.Z` commit on main, when git history is available.
 */
export type ChangelogItem = { scope?: string; text: string; ref?: { label: string; href: string } };
export type ChangelogGroup = { title: string; items: ChangelogItem[] };
export type ChangelogRelease = { version: string; date?: string; compare?: string; notes: string[]; groups: ChangelogGroup[] };

/** The repo was renamed from CMS to orso; GitHub redirects, but the page links to the new name. */
const repoUrl = (url: string) => url.replace(/github\.com\/Blaise1030\/cms\b/i, "github.com/Blaise1030/orso");

const itemLine = /^- (?:\*\*(.+?):\*\* )?(.*?)(?: \(\[([^\]]+)\]\(([^)]+)\)\))?$/;

export function parseChangelog(markdown: string): ChangelogRelease[] {
  const releases: ChangelogRelease[] = [];
  let release: ChangelogRelease | undefined;
  let group: ChangelogGroup | undefined;
  let prevBlank = true;
  for (const line of markdown.split("\n")) {
    const version = line.match(/^## v(\d+\.\d+\.\d+)\s*$/);
    if (version) {
      release = { version: version[1], notes: [], groups: [] };
      releases.push(release);
      group = undefined;
      continue;
    }
    if (!release) continue;
    const compare = line.match(/^\[compare changes\]\((.+)\)$/);
    if (compare) {
      release.compare = repoUrl(compare[1]);
      continue;
    }
    const heading = line.match(/^### (.+)$/);
    if (heading) {
      group = { title: heading[1].trim(), items: [] };
      release.groups.push(group);
      continue;
    }
    // The write-up: plain-text paragraphs between the heading and the first group.
    if (!group && line.trim()) {
      if (prevBlank || release.notes.length === 0) release.notes.push(line.trim());
      else release.notes[release.notes.length - 1] += ` ${line.trim()}`;
    }
    prevBlank = !line.trim();
    const item = group && line.match(itemLine);
    if (item && group) {
      const [, scope, text, label, href] = item;
      group.items.push({ scope: scope || undefined, text, ref: label && href ? { label, href: repoUrl(href) } : undefined });
    }
  }
  return releases;
}

/** `git log` lines (`YYYY-MM-DD subject`) → the date each version's release commit landed. */
export function releaseDates(log: string): Record<string, string> {
  const dates: Record<string, string> = {};
  for (const line of log.split("\n")) {
    const match = line.match(/^(\d{4}-\d{2}-\d{2}) chore\(release\): v(\d+\.\d+\.\d+)\b/);
    // git log is newest first: keep the newest commit for a version.
    if (match && !dates[match[2]]) dates[match[2]] = match[1];
  }
  return dates;
}

/** Splits `code` spans out of an item's text, so the page renders them as <code>. */
export function inlineCode(text: string): { code: boolean; text: string }[] {
  return text
    .split(/(`[^`]+`)/)
    .filter(Boolean)
    .map((part) => (part.startsWith("`") && part.endsWith("`") ? { code: true, text: part.slice(1, -1) } : { code: false, text: part }));
}

/**
 * Reads ../CHANGELOG.md (the site builds from site/, inside the orso repo) and dates the releases
 * from git. Missing file → no releases; no git history (a shallow clone) → no dates.
 */
export function loadChangelog(file = resolve(process.cwd(), "..", "CHANGELOG.md")): ChangelogRelease[] {
  if (!existsSync(file)) return [];
  const releases = parseChangelog(readFileSync(file, "utf8"));
  let log = "";
  try {
    log = execFileSync("git", ["log", "--format=%cs %s", "--grep=^chore(release): v"], { cwd: resolve(file, ".."), encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] });
  } catch {
    // Not a git checkout, or git isn't installed: show the releases without dates.
  }
  const dates = releaseDates(log);
  return releases.map((release) => ({ ...release, date: dates[release.version] }));
}
