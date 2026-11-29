import { readFileSync, readdirSync, statSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";

/**
 * Clean-architecture conformance (web): dependencies point inward only.
 * domain < application < {infrastructure, ui}. See docs/architecture.md.
 */
const SRC = path.resolve(import.meta.dirname);

function filesUnder(rel: string): string[] {
  const dir = path.join(SRC, rel);
  const out: string[] = [];
  const walk = (d: string) => {
    for (const name of readdirSync(d)) {
      const p = path.join(d, name);
      if (statSync(p).isDirectory()) walk(p);
      else if (/\.(ts|vue)$/.test(name)) out.push(p);
    }
  };
  walk(dir);
  return out;
}

function violations(rel: string, banned: string[]): string[] {
  const hits: string[] = [];
  for (const f of filesUnder(rel)) {
    // Only import/export-from lines count: prose mentioning a layer is fine.
    const imports = readFileSync(f, "utf8")
      .split("\n")
      .filter((l) => /^\s*(import|export)\b/.test(l) || /\bfrom\s+["']/.test(l))
      .join("\n");
    const full = readFileSync(f, "utf8");
    for (const b of banned) {
      const haystack = b.includes("(") ? full : imports;
      if (haystack.includes(b)) hits.push(`${path.relative(SRC, f)} imports ${b}`);
    }
  }
  return hits;
}

describe("clean architecture (web)", () => {
  it("domain has no I/O, framework, or outer-layer imports", () => {
    expect(
      violations("domain", [
        "fetch(",
        "WebSocket",
        "from \"vue\"",
        "@/core/api",
        "@/core/socket",
        "@/infrastructure",
        "@/application",
        "@/ui",
        "@/app/",
        "@/modules/",
      ]),
    ).toEqual([]);
  });

  it("application depends only on domain", () => {
    expect(
      violations("application", [
        "@/infrastructure",
        "@/core/api",
        "@/core/socket",
        "@/ui",
        "@/app/",
        "@/modules/",
        "from \"vue\"",
      ]),
    ).toEqual([]);
  });

  it("application use-cases work against a fake port", async () => {
    const { daemonHealthy, listProjects } = await import("@/application");
    const fake = {
      listProjects: async () => [],
      health: async () => ({ status: "ok", version: "test" }),
    };
    await expect(listProjects(fake)).resolves.toEqual([]);
    await expect(daemonHealthy(fake)).resolves.toBe(true);
    await expect(
      daemonHealthy({
        ...fake,
        health: async () => {
          throw new Error("down");
        },
      }),
    ).resolves.toBe(false);
  });
});
