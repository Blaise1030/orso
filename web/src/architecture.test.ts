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

/**
 * Rule 3 of docs/conventions/architecture.md: other modules and the app import a module only
 * through its `index.ts` (`@/modules/review`, never `@/modules/review/store`). `vi.mock(...)`
 * calls in tests are exempt: stubbing one component or store needs its file path.
 */
describe("modules (web)", () => {
  const MODULES = readdirSync(path.join(SRC, "modules")).filter((n) =>
    statSync(path.join(SRC, "modules", n)).isDirectory(),
  );

  it("every module has an index.ts", () => {
    const missing = MODULES.filter((m) => {
      try {
        return !statSync(path.join(SRC, "modules", m, "index.ts")).isFile();
      } catch {
        return true;
      }
    });
    expect(missing).toEqual([]);
  });

  it("modules import each other only through index.ts", () => {
    const hits: string[] = [];
    for (const f of filesUnder(".")) {
      const rel = path.relative(SRC, f);
      const own = rel.startsWith("modules/") ? rel.split("/")[1] : null;
      readFileSync(f, "utf8")
        .split("\n")
        .forEach((line, i) => {
          if (/\bvi\.(mock|doMock)\(/.test(line)) return;
          // `@/modules/<m>/<file>` from outside <m>, in static and dynamic imports alike.
          for (const m of line.matchAll(/["']@\/modules\/([a-z-]+)\/[^"']*["']/g)) {
            if (m[1] !== own) hits.push(`${rel}:${i + 1} imports ${m[0]}`);
          }
          // A relative path that climbs out of the module into another one.
          if (own) {
            for (const m of line.matchAll(/(?:from\s+|import\()["'](\.\.\/[^"']*)["']/g)) {
              const target = path.relative(SRC, path.resolve(path.dirname(f), m[1]!));
              const other = target.startsWith("modules/") ? target.split("/")[1]! : null;
              if (other && other !== own && MODULES.includes(other)) {
                hits.push(`${rel}:${i + 1} imports ${m[1]}`);
              }
            }
          }
        });
    }
    expect(hits).toEqual([]);
  });
});
