import type { ContentView } from "@/core/types";

export type FilenameVisibility = "hidden" | "create" | "always";

export interface FilenameSpec {
  template: string;
  field: FilenameVisibility;
}

/** How the name field is shown. No template means the slug is always editable. */
export function filenameSpec(filename: unknown): FilenameSpec | null {
  if (typeof filename === "string" && filename.trim()) return { template: filename, field: "hidden" };
  if (!filename || typeof filename !== "object" || Array.isArray(filename)) return null;
  const template = "template" in filename && typeof filename.template === "string" ? filename.template : "";
  if (!template.trim()) return null;
  const field = "field" in filename ? filename.field : false;
  const visibility: FilenameVisibility = field === true || field === "true" ? "always" : field === "create" ? "create" : "hidden";
  return { template, field: visibility };
}

export function patternExtension(pattern?: string): string {
  if (!pattern) return "";
  const body = pattern.startsWith("**/") ? pattern.slice(3) : pattern;
  return body.startsWith("*.") ? body.slice(1) : "";
}

/** `view.primary`, or "" to take the first of title, name and label that has a value. */
export function primaryKey(view?: ContentView): string {
  return view?.primary || "";
}

function slugify(value: string): string {
  let out = "";
  let hyphen = false;
  for (const c of value) {
    if (/[a-z0-9]/i.test(c)) {
      out += c.toLowerCase();
      hyphen = false;
    } else if (!hyphen && out) {
      out += "-";
      hyphen = true;
    }
  }
  return out.replace(/-+$/g, "");
}

function fieldString(fields: Record<string, unknown>, key: string): string {
  const name = key.startsWith("fields.") ? key.slice("fields.".length) : key;
  const value = fields[name];
  if (typeof value === "string" || typeof value === "number" || typeof value === "boolean") return String(value);
  // Localized maps (`{en: "Title"}`): use the first string/number/boolean slot for `{primary}`.
  if (value && typeof value === "object" && !Array.isArray(value)) {
    for (const slot of Object.values(value as Record<string, unknown>)) {
      if (typeof slot === "string" || typeof slot === "number" || typeof slot === "boolean") return String(slot);
    }
  }
  return "";
}

function pad(n: number): string {
  return String(n).padStart(2, "0");
}

function render(template: string, lookup: (key: string) => string): string {
  return template.replace(/\{([^{}]+)\}/g, (_m, key: string) => lookup(key));
}

/** Entry id from a filename template. The pattern extension is stripped when the template includes it. */
export function filenameId(
  template: string,
  extension: string,
  primary: string,
  fallback: string,
  fields: Record<string, unknown>,
  now = new Date(),
  folder = "",
): string {
  const fromField = primary
    ? slugify(fieldString(fields, primary))
    : ["title", "name", "label"].map(key => slugify(fieldString(fields, key))).find(Boolean) ?? "";
  const primarySlug = fromField || fallback;
  // A leading `/` names the entry from the collection's root; otherwise it goes in `folder`.
  const fromRoot = template.startsWith("/");
  const rendered = render(fromRoot ? template.slice(1) : template, (key) => {
    switch (key) {
      case "primary":
      case "slug":
        return primarySlug;
      case "year":
        return String(now.getFullYear());
      case "month":
        return pad(now.getMonth() + 1);
      case "day":
        return pad(now.getDate());
      case "hour":
        return pad(now.getHours());
      case "minute":
        return pad(now.getMinutes());
      case "second":
        return pad(now.getSeconds());
      default:
        return slugify(fieldString(fields, key));
    }
  });
  let path = rendered;
  if (extension && path.endsWith(extension)) path = path.slice(0, -extension.length);
  const base = fromRoot ? "" : folder.replace(/^\/+|\/+$/g, "");
  const id = base ? `${base}/${path}` : path;
  return id.split("/").every(plainSegment) ? id : "";
}

/** One path segment a file can be named with: not empty, not `.` or `..`, no backslash. */
function plainSegment(segment: string): boolean {
  return !!segment && segment !== "." && segment !== ".." && !segment.includes("\\");
}


/** Fill a preview template. Field tokens keep their stored text. */
export function previewLink(
  template: string,
  id: string,
  primary: string,
  fields: Record<string, unknown>,
  now = new Date(),
): string {
  const primaryValue = fieldString(fields, primary) || id;
  const rendered = render(template, (key) => {
    switch (key) {
      case "slug":
      case "id":
        return id;
      case "primary":
        return primaryValue;
      case "year":
        return String(now.getFullYear());
      case "month":
        return pad(now.getMonth() + 1);
      case "day":
        return pad(now.getDate());
      default:
        return fieldString(fields, key);
    }
  }).trim();
  if (!rendered || rendered.includes("..")) return "";
  return rendered.startsWith("/") ? rendered : `/${rendered}`;
}
