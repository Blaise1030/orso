import { createHash } from "node:crypto";
import { existsSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import type { EnvVar, SourceEntry } from "../src/catalog-types.ts";

const MAX_TARBALL_BYTES = 5 * 1024 * 1024;
const CATEGORIES = ["email", "hosting", "analytics", "design"];
const ID_RE = /^[a-z0-9-]{1,40}$/;
const PINNED_PACKAGE_RE =
  /^(@[a-z0-9][a-z0-9._~-]*\/)?[a-z0-9][a-z0-9._~-]*@\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$/;
const FILE_RE = /^[A-Za-z0-9._-]+\.tar\.gz$/;
const SEMVER_RE = /^\d+\.\d+\.\d+$/;
const ENV_NAME_RE = /^[A-Z][A-Z0-9_]*$/;
const ENTRY_KEYS = [
  "id", "name", "category", "summary", "when_to_suggest", "logo", "partner", "skill", "mcp", "min_app_version",
];
const PARTNER_KEYS = ["referral_url", "disclosure"];
const TEXT_FIELDS = ["name", "summary", "when_to_suggest"] as const;

function isNonEmptyString(value: unknown): boolean {
  return typeof value === "string" && value.trim() !== "";
}

// catalog.ts is type-stripped, not type-checked, when the build runs, so a typo such as
// `referal_url` would otherwise drop silently out of the signed catalog.
function unknownKeys(value: object, allowed: string[], where: string): string[] {
  return Object.keys(value)
    .filter((k) => !allowed.includes(k))
    .map((k) => `unknown ${where} key "${k}"`);
}

function isHttps(value: unknown): boolean {
  if (typeof value !== "string") return false;
  try {
    return new URL(value).protocol === "https:";
  } catch {
    return false;
  }
}

function validateEnv(env: EnvVar[] | undefined): string[] {
  const errors: string[] = [];
  for (const v of env ?? []) {
    if (!ENV_NAME_RE.test(v.name)) errors.push(`env name "${v.name}" must match ${ENV_NAME_RE}`);
    if (!isNonEmptyString(v.label)) errors.push(`env "${v.name}" needs a non-empty label`);
    if (typeof v.secret !== "boolean") errors.push(`env "${v.name}" secret must be true or false`);
  }
  return errors;
}

function validateEntry(entry: SourceEntry, skillsDir: string): string[] {
  const errors: string[] = [];

  if (!ID_RE.test(entry.id)) {
    // The id is joined into a filesystem path below, so stop here.
    return [`id "${entry.id}" must match ${ID_RE}`];
  }
  errors.push(...unknownKeys(entry, ENTRY_KEYS, "entry"));
  for (const field of TEXT_FIELDS) {
    if (!isNonEmptyString(entry[field])) errors.push(`${field} must be a non-empty string`);
  }
  // A remote logo URL would let a partner see who opens the Plugins page.
  if (typeof entry.logo !== "string" || !entry.logo.startsWith("data:image/")) {
    errors.push("logo must be a data:image/ URI, not a URL");
  }
  if (!CATEGORIES.includes(entry.category)) {
    errors.push(`category "${entry.category}" must be one of ${CATEGORIES.join(", ")}`);
  }
  if (!SEMVER_RE.test(entry.min_app_version)) {
    errors.push(`min_app_version "${entry.min_app_version}" must be MAJOR.MINOR.PATCH`);
  }

  const mcp = entry.mcp;
  if (mcp) {
    const fields = mcp as { package?: unknown; url?: unknown };
    if (mcp.transport === "stdio") {
      if (fields.url !== undefined) errors.push("mcp stdio transport must not have a url");
      if (!PINNED_PACKAGE_RE.test(mcp.package ?? "")) {
        errors.push(`mcp package "${mcp.package}" must be pinned to an exact version (name@1.2.3)`);
      }
    } else if (mcp.transport === "http") {
      if (fields.package !== undefined) errors.push("mcp http transport must not have a package");
      if (!isHttps(mcp.url)) errors.push("mcp http transport requires an https url");
    } else {
      errors.push("mcp transport must be stdio or http");
    }
    errors.push(...validateEnv(mcp.env));
  }

  const partner = entry.partner;
  if (partner) errors.push(...unknownKeys(partner, PARTNER_KEYS, "partner"));
  if (partner?.referral_url != null) {
    if (!isHttps(partner.referral_url)) errors.push("partner referral_url must be https");
    if (!partner.disclosure?.trim()) errors.push("partner referral_url requires a disclosure");
  }

  const { file, sha256 } = entry.skill;
  if (!FILE_RE.test(file) || file.includes("..")) {
    errors.push(`skill.file "${file}" must match ${FILE_RE} and not contain ".."`);
    return errors;
  }
  const path = join(skillsDir, entry.id, file);
  if (!existsSync(path)) {
    errors.push(`skill file not found: ${path}`);
    return errors;
  }
  if (statSync(path).size > MAX_TARBALL_BYTES) {
    errors.push(`skill file ${file} is larger than 5 MB`);
  }
  const actual = createHash("sha256").update(readFileSync(path)).digest("hex");
  if (actual !== sha256) errors.push(`skill sha256 mismatch: expected ${sha256}, file is ${actual}`);

  return errors;
}

export function validateCatalog(entries: SourceEntry[], skillsDir: string): string[] {
  const errors: string[] = [];
  const seen = new Set<string>();
  for (const entry of entries) {
    if (seen.has(entry.id)) errors.push(`${entry.id}: duplicate id`);
    seen.add(entry.id);
    for (const message of validateEntry(entry, skillsDir)) errors.push(`${entry.id}: ${message}`);
  }
  return errors;
}
