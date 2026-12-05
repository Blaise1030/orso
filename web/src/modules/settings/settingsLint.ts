import type { Diagnostic } from "@codemirror/lint";
import { isMap, isScalar, isSeq, parseDocument, type Document, type Node as YamlNode } from "yaml";
import { crossFieldIssues, orsoSchema } from "./orsoSchema";

export type JsonPath = readonly (string | number)[];
export interface SettingsProblem { path: JsonPath; message: string }
export type Parsed = { ok: true; value: unknown } | { ok: false; message: string; offset: number };

export const isYamlFile = (file: string) => /\.ya?ml$/i.test(file);

/**
 * Parse the settings text in its file's format, like the daemon does: YAML for `orso.yml`,
 * strict JSON for `orso.json`. An empty YAML file is an empty map.
 */
export function parseSettings(text: string, file = "orso.yml"): Parsed {
  if (isYamlFile(file)) {
    if (!text.trim()) return { ok: true, value: {} };
    const doc = parseDocument(text, { prettyErrors: false, uniqueKeys: true });
    const error = doc.errors[0];
    if (error) return { ok: false, message: `invalid YAML: ${error.message.split("\n")[0]}`, offset: error.pos[0] };
    return { ok: true, value: doc.toJS() };
  }
  try {
    return { ok: true, value: JSON.parse(text) };
  } catch (e) {
    const message = e instanceof Error ? e.message : String(e);
    const at = /position (\d+)/.exec(message);
    const line = /line (\d+) column (\d+)/.exec(message);
    let offset = at ? Number(at[1]) : text.length;
    if (!at && line) {
      const lines = text.split("\n");
      offset = lines.slice(0, Number(line[1]) - 1).reduce((n, l) => n + l.length + 1, 0) + Number(line[2]) - 1;
    }
    return { ok: false, message: `invalid JSON: ${message}`, offset: Math.min(offset, text.length) };
  }
}

/** Schema problems in parsed settings, as paths into the document. */
export function schemaProblems(value: unknown): SettingsProblem[] {
  if (!value || typeof value !== "object" || Array.isArray(value)) return [{ path: [], message: "must be a map of settings" }];
  const result = orsoSchema.safeParse(value);
  const issues = result.success ? [] : result.error.issues.map(issue => ({ path: issue.path as (string | number)[], message: issue.message }));
  return [...issues, ...crossFieldIssues(value)];
}

/** Not errors, but likely mistakes: shown as warnings and never block a save. */
export function settingsWarnings(value: unknown): SettingsProblem[] {
  const dev = value && typeof value === "object" ? (value as Record<string, unknown>).dev : undefined;
  if (typeof dev === "string" && /\bastro\s+dev\b/.test(dev) && !dev.includes("--ignore-lock")) {
    return [{ path: ["dev"], message: "Astro without --ignore-lock: a restart can be blocked by the previous dev server" }];
  }
  return [];
}

/**
 * The text range a path points at. JSON is valid YAML, so one YAML syntax tree serves both
 * formats. A missing key marks the nearest existing parent's key, so "needs a path" lands on the
 * entry that lacks it; maps and lists mark their key (or first character), not their whole body.
 */
export function rangeForPath(doc: Document, path: JsonPath, length: number): { from: number; to: number } {
  let node = doc.contents as YamlNode | null;
  let key: YamlNode | null = null;
  for (const segment of path) {
    let next: YamlNode | null = null;
    if (isMap(node)) {
      const pair = node.items.find(p => isScalar(p.key) && String(p.key.value) === String(segment));
      if (pair) {
        key = isScalar(pair.key) ? pair.key : null;
        next = (pair.value as YamlNode | null) ?? key;
      }
    } else if (isSeq(node) && typeof segment === "number") {
      next = (node.items[segment] as YamlNode | undefined) ?? null;
      key = null;
    }
    if (!next) break;
    node = next;
  }
  const clamp = (n: number) => Math.max(0, Math.min(n, length));
  if (!node?.range) return { from: 0, to: clamp(1) };
  if (isMap(node) || isSeq(node)) {
    if (key?.range && key.range[0] < node.range[0]) return { from: key.range[0], to: key.range[1] };
    return { from: clamp(node.range[0]), to: clamp(node.range[0] + 1) };
  }
  return { from: clamp(node.range[0]), to: clamp(node.range[1]) };
}

/**
 * Every problem in the settings text: syntax first (nothing else can be checked then), else the
 * zod schema and cross-field rules, plus `extra` problems the daemon reported, plus warnings.
 */
export function settingsDiagnostics(text: string, file: string, extra: SettingsProblem[] = []): Diagnostic[] {
  const parsed = parseSettings(text, file);
  if (!parsed.ok) {
    const from = Math.max(0, Math.min(parsed.offset, text.length));
    return [{ from, to: Math.min(from + 1, text.length), severity: "error", source: file, message: parsed.message }];
  }
  const doc = parseDocument(text);
  const problems = [
    ...[...schemaProblems(parsed.value), ...extra].map(p => ({ ...p, severity: "error" as const })),
    ...settingsWarnings(parsed.value).map(p => ({ ...p, severity: "warning" as const })),
  ];
  const seen = new Set<string>();
  return problems.flatMap(p => {
    const id = `${p.path.join(".")}\u0000${p.message}`;
    if (seen.has(id)) return [];
    seen.add(id);
    const { from, to } = rangeForPath(doc, p.path, text.length);
    const where = p.path.length ? `${p.path.join(".")}: ` : "";
    return [{ from, to, severity: p.severity, source: file, message: `${where}${p.message}` }];
  });
}
