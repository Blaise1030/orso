import { parse } from "yaml";
import type { DesignDoc, FileContent, ProjectSettings, SettingsDoc, Tree, TreeEntry } from "@/core/types";

/**
 * The demo's Code, Design and Settings tabs: a small slice of the marketing site's own repository,
 * read at build time. Saves change the in-memory copy only, for as long as the page stays open.
 */
const raw = (glob: Record<string, unknown>) => glob as Record<string, string>;
const SITE = "../../../site/";

const sources: Record<string, string> = {};
for (const glob of [
  raw(import.meta.glob("../../../site/{DESIGN.md,package.json,astro.config.mjs}", { query: "?raw", import: "default", eager: true })),
  raw(import.meta.glob("../../../site/src/{site.ts,styles/global.css,i18n/messages/en.json}", { query: "?raw", import: "default", eager: true })),
  raw(import.meta.glob("../../../site/src/pages/**/index.astro", { query: "?raw", import: "default", eager: true })),
  raw(import.meta.glob("../../../site/src/components/sections/*.astro", { query: "?raw", import: "default", eager: true })),
  raw(import.meta.glob("../../../site/src/content/**/en/*.md", { query: "?raw", import: "default", eager: true })),
]) {
  for (const [key, text] of Object.entries(glob)) sources[key.replace(SITE, "")] = text;
}

const SETTINGS_FILE = "orso.yml";
sources[SETTINGS_FILE] = `# How Orso runs this site.
root: .
install: npm install
dev: npm run dev -- --port {port}
mergeMethod: squash
prLabels:
  - content
`;

const DEFAULTS: ProjectSettings = { root: ".", installDir: ".", install: "npm install", dev: "npm run dev -- --port {port}", mergeMethod: "squash", prLabels: [] };
const BRANCH = "draft/launch-week";

// ---- Code ---------------------------------------------------------------

export function tree(path: string): Tree {
  const prefix = path ? `${path.replace(/\/$/, "")}/` : "";
  const children = new Map<string, TreeEntry>();
  for (const file of Object.keys(sources)) {
    if (!file.startsWith(prefix)) continue;
    const rest = file.slice(prefix.length);
    const [head, ...more] = rest.split("/");
    if (!head) continue;
    const isDir = more.length > 0;
    children.set(head, { name: head, path: `${prefix}${head}`, kind: isDir ? "dir" : "file", size: isDir ? null : sources[file]!.length });
  }
  const entries = [...children.values()].sort((a, b) => (a.kind === b.kind ? a.name.localeCompare(b.name) : a.kind === "dir" ? -1 : 1));
  return { path, entries };
}

export function file(path: string): FileContent | null {
  const content = sources[path];
  return content === undefined ? null : { path, size: content.length, content, binary: false };
}

// ---- Design -------------------------------------------------------------

function splitFrontMatter(text: string): { tokens: Record<string, unknown>; body: string } {
  const m = text.match(/^---\r?\n([\s\S]*?)\r?\n---\r?\n?([\s\S]*)$/);
  if (!m) return { tokens: {}, body: text };
  const tokens = parse(m[1]!);
  return { tokens: tokens && typeof tokens === "object" ? (tokens as Record<string, unknown>) : {}, body: m[2]! };
}

let design: DesignDoc = { exists: true, ...splitFrontMatter(sources["DESIGN.md"] ?? ""), hash: "demo-design", branch: BRANCH };
export const designDoc = () => design;
export function saveDesign(update: { tokens: Record<string, unknown>; body: string }): DesignDoc {
  design = { ...design, tokens: update.tokens, body: update.body, hash: `${design.hash}+` };
  return design;
}

// ---- Settings -----------------------------------------------------------

function settingsDoc(source: string): SettingsDoc {
  let settings: Record<string, unknown> = {};
  const errors: Record<string, string> = {};
  try {
    const value = parse(source);
    if (value && typeof value === "object" && !Array.isArray(value)) settings = value as Record<string, unknown>;
    else errors._file = "The settings file must be a map of keys to values.";
  } catch (cause) {
    errors._file = cause instanceof Error ? cause.message : "The settings file does not parse.";
  }
  return { exists: true, file: SETTINGS_FILE, source, settings, defaults: DEFAULTS, hash: "demo-settings", branch: BRANCH, errors, siteRoot: "." };
}
export const settings = () => settingsDoc(sources[SETTINGS_FILE]!);
export function saveSettings(update: { source?: string }): SettingsDoc {
  if (typeof update.source === "string") sources[SETTINGS_FILE] = update.source;
  return settings();
}
