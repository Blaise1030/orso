import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, test } from "vitest";

import { interactionLatencies, missingCauses, p75, renderReport } from "./inp";

describe("interactionLatencies", () => {
  test("keeps the slowest event of each interaction and drops events that are not interactions", () => {
    const latencies = interactionLatencies([
      { interactionId: 7, duration: 40 }, // pointerdown
      { interactionId: 7, duration: 120 }, // click, same tap
      { interactionId: 0, duration: 500 }, // mousemove: not an interaction
      { interactionId: 9, duration: 16 },
    ]);
    expect(latencies.sort((a, b) => a - b)).toEqual([16, 120]);
  });
});

describe("p75", () => {
  test("is the nearest-rank 75th percentile", () => {
    expect(p75([10, 20, 30, 40])).toBe(30);
    expect(p75([400, 10, 20, 30, 40, 50, 60, 70])).toBe(60);
    expect(p75([5])).toBe(5);
  });
});

describe("renderReport", () => {
  const report = renderReport({
    date: "2026-12-15",
    commit: "abc1234",
    runs: [
      { flow: "Page navigation", cpu: "1×", latencies: [40, 48, 56, 64] },
      { flow: "Opening a dialog", cpu: "4×", latencies: [180, 260, 240, 300] },
    ],
  });

  test("gives each flow its p75 and interaction count, and flags the ones over 200 ms", () => {
    expect(report).toContain("| Page navigation | 1× | 4 | 56 | 64 | good |");
    expect(report).toContain("| Opening a dialog | 4× | 4 | 260 | 300 | over 200 ms |");
    expect(report).toContain("abc1234");
  });

  test("asks for a cause for each flow over 200 ms", () => {
    expect(missingCauses(report)).toEqual(["Opening a dialog"]);
  });
});

describe("missingCauses", () => {
  const table = "| Flow | CPU | Interactions | p75 (ms) | Max (ms) | Verdict |\n|---|---|---|---|---|---|\n| Typing | 4× | 30 | 250 | 300 | over 200 ms |\n";

  test("accepts a slow flow once it has a cause and a ranked next step linking an issue", () => {
    const md = `${table}\n## Causes and next steps\n\n### Typing\n\nCause: the form re-renders on every key.\n\n1. Debounce validation (#400)\n`;
    expect(missingCauses(md)).toEqual([]);
  });

  test("rejects a slow flow whose next step has no issue", () => {
    const md = `${table}\n## Causes and next steps\n\n### Typing\n\nCause: the form re-renders on every key.\n\n1. Debounce validation\n`;
    expect(missingCauses(md)).toEqual(["Typing"]);
  });

  test("rejects a slow flow when a later next step has no issue", () => {
    const md = `${table}\n## Causes and next steps\n\n### Typing\n\nCause: the form re-renders on every key.\n\n1. Debounce validation (#400)\n2. Virtualise the list\n`;
    expect(missingCauses(md)).toEqual(["Typing"]);
  });

  test("treats exactly 200 ms as good", () => {
    const md = renderReport({ date: "2026-12-15", commit: "abc1234", runs: [{ flow: "Typing", cpu: "1×", latencies: [200] }] });
    expect(md).toContain("| Typing | 1× | 1 | 200 | 200 | good |");
    expect(missingCauses(md)).toEqual([]);
  });
});

// The reports this benchmark wrote: every flow over 200 ms names its cause and a filed next step.
const dir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../../docs/perf");
const reports = fs.existsSync(dir) ? fs.readdirSync(dir).filter((f) => f.endsWith("-inp.md")) : [];
test("at least one INP report is committed", () => {
  expect(reports.length).toBeGreaterThan(0);
});
test.each(reports)("%s explains every flow over 200 ms", (file) => {
  expect(missingCauses(fs.readFileSync(path.join(dir, file), "utf8"))).toEqual([]);
});
