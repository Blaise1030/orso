import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import type { TestProject } from "vitest/node";
import { testBuildDir } from "./test-build-dir.ts";

declare module "vitest" {
  export interface ProvidedContext {
    catalogJson: string;
    publicKey: string;
    emptyCatalogJson: string;
    emptyCatalogSig: string;
  }
}

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const fixtures = join(root, "test/fixtures");

export default function setup({ provide }: TestProject) {
  const build = (out: string, source: string) => spawnSync(
    process.execPath,
    [
      join(root, "scripts/build-catalog.ts"),
      "--out", out,
      "--source", source,
      "--skills-dir", join(fixtures, "skills"),
      "--public-key-file", join(fixtures, "test-public-key.txt"),
    ],
    {
      cwd: root,
      encoding: "utf8",
      env: {
        PATH: process.env.PATH,
        PLUGINS_CATALOG_SIGNING_KEY: readFileSync(join(fixtures, "test-key.pem"), "utf8"),
        PLUGINS_API_ORIGIN: "https://p.example",
      },
    },
  );
  const run = (out: string, source: string) => {
    const r = build(out, source);
    if (r.status !== 0) throw new Error(`build-catalog failed: ${r.stderr}`);
  };
  // Never build into the package itself: generated/ and src/generated/ are what deploys.
  rmSync(testBuildDir, { recursive: true, force: true });
  run(testBuildDir, join(fixtures, "catalog.ts"));
  const emptyOut = mkdtempSync(join(tmpdir(), "empty-catalog-"));
  // An explicit empty source: the real src/catalog.ts has entries.
  const emptySource = join(emptyOut, "empty-catalog.ts");
  writeFileSync(emptySource, "export const catalog = [];\n");
  run(emptyOut, emptySource);
  provide("emptyCatalogJson", readFileSync(join(emptyOut, "generated/catalog.json"), "utf8"));
  provide("emptyCatalogSig", readFileSync(join(emptyOut, "generated/catalog.json.sig"), "utf8"));
  provide("catalogJson", readFileSync(join(testBuildDir, "generated/catalog.json"), "utf8"));
  provide("publicKey", readFileSync(join(fixtures, "test-public-key.txt"), "utf8").trim());
  rmSync(emptyOut, { recursive: true, force: true });

  return () => rmSync(testBuildDir, { recursive: true, force: true });
}
