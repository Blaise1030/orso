import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { parseArgs } from "node:util";
import { pathToFileURL } from "node:url";
import type { CatalogDocument, SourceEntry } from "../src/catalog-types.ts";
import { publicKeyRawB64, signBytes } from "./sign.ts";
import { validateCatalog } from "./validate.ts";

export function buildDocument(entries: SourceEntry[], origin: string, generatedAt: string): string {
  const base = origin.replace(/\/+$/, "");
  const doc: CatalogDocument = {
    schema: 1,
    generated_at: generatedAt,
    entries: entries.map((e) => ({
      ...e,
      skill: { url: `${base}/v1/skills/${e.id}/${e.skill.file}`, sha256: e.skill.sha256 },
    })),
  };
  return JSON.stringify(doc);
}

function fail(message: string): never {
  process.stderr.write(`${message}\n`);
  process.exit(1);
}

function isAllowedOrigin(origin: string): boolean {
  try {
    const u = new URL(origin);
    return u.protocol === "https:" || (u.protocol === "http:" && u.hostname === "localhost");
  } catch {
    return false;
  }
}

async function main() {
  const { values } = parseArgs({
    options: {
      check: { type: "boolean", default: false },
      source: { type: "string", default: "src/catalog.ts" },
      "skills-dir": { type: "string", default: "skills" },
      "public-key-file": { type: "string", default: "catalog-public-key.txt" },
      out: { type: "string", default: "." },
    },
  });

  const mod = await import(pathToFileURL(resolve(values.source!)).href);
  const entries = mod.catalog as SourceEntry[];
  const errors = validateCatalog(entries, values["skills-dir"]!);
  if (errors.length > 0) fail(errors.join("\n"));
  if (values.check) return;

  const keyPem = process.env.PLUGINS_CATALOG_SIGNING_KEY;
  if (!keyPem) fail("PLUGINS_CATALOG_SIGNING_KEY is not set");
  const origin = process.env.PLUGINS_API_ORIGIN;
  if (!origin || !isAllowedOrigin(origin)) fail("PLUGINS_API_ORIGIN must be an https:// origin");

  let actual: string;
  try {
    actual = publicKeyRawB64(keyPem!);
  } catch {
    return fail("PLUGINS_CATALOG_SIGNING_KEY is not a valid PEM private key");
  }
  const expected = readFileSync(values["public-key-file"]!, "utf8").trim();
  if (actual !== expected) fail(`public key mismatch: signing key is ${actual}, ${values["public-key-file"]} has ${expected}`);

  const text = buildDocument(entries, origin!, new Date().toISOString());
  const sig = signBytes(new TextEncoder().encode(text), keyPem!);
  const files: [string, string][] = [
    [join(values.out!, "generated/catalog.json"), text],
    [join(values.out!, "generated/catalog.json.sig"), sig],
    [
      join(values.out!, "src/generated/signed.ts"),
      `export const CATALOG_JSON: string = ${JSON.stringify(text)};\nexport const CATALOG_SIG: string = ${JSON.stringify(sig)};\n`,
    ],
  ];
  for (const [path, content] of files) {
    mkdirSync(dirname(path), { recursive: true });
    writeFileSync(path, content);
  }
}

if (import.meta.main) await main();
