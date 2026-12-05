import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import type { TestProject } from "vitest/node";

declare module "vitest" {
  export interface ProvidedContext {
    catalogJson: string;
    publicKey: string;
    tarballSha256: string;
  }
}

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const fixtures = join(root, "test/fixtures");

export default function setup({ provide }: TestProject) {
  const r = spawnSync(
    process.execPath,
    [
      join(root, "scripts/build-catalog.ts"),
      "--out", ".",
      "--source", join(fixtures, "catalog.ts"),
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
  if (r.status !== 0) throw new Error(`build-catalog failed: ${r.stderr}`);
  provide("catalogJson", readFileSync(join(root, "generated/catalog.json"), "utf8"));
  provide("publicKey", readFileSync(join(fixtures, "test-public-key.txt"), "utf8").trim());
}
