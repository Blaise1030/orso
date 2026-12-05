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

function isHttps(value: unknown): boolean {
  if (typeof value !== "string") return false;
  try {
    return new URL(value).protocol === "https:";
  } catch {
    return false;
  }
}

function validateEnv(env: EnvVar[] | undefined): string[] {
  return (env ?? [])
    .filter((v) => !ENV_NAME_RE.test(v.name))
    .map((v) => `env name "${v.name}" must match ${ENV_NAME_RE}`);
}

function validateEntry(entry: SourceEntry, skillsDir: string): string[] {
  const errors: string[] = [];

  if (!ID_RE.test(entry.id)) {
    // The id is joined into a filesystem path below, so stop here.
    return [`id "${entry.id}" must match ${ID_RE}`];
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
