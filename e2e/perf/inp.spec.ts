/**
 * INP benchmark: scripts each key flow on the staged demo daemon at two CPU speeds, and writes
 * the p75 interaction latency of each to docs/perf/<date>-inp.md. Run it with `just inp`.
 */
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { expect, test, type Page } from "@playwright/test";

import { openContext, project, ROOT, settle, startDemo } from "../landing/demo";
import { interactionLatencies, renderReport, type EventEntry, type FlowRun } from "./inp";

/** The browser reports no Event Timing entry under 16 ms; such an interaction counts as 16. */
const FLOOR_MS = 16;
const CPU = [1, 4];
const REPEAT = 6;

type Events = { __events: EventEntry[] };

/** Run one interaction and return its latency: the slowest event the browser reported for it. */
async function timed(page: Page, action: () => Promise<unknown>): Promise<number> {
  await page.evaluate(() => ((window as unknown as Events).__events.length = 0));
  await action();
  await page.waitForTimeout(400); // the observer reports after the next paint
  const entries = await page.evaluate(() => (window as unknown as Events).__events);
  return Math.max(FLOOR_MS, ...interactionLatencies(entries));
}

const TABS = [
  { id: "content", label: "Content" },
  { id: "code", label: "Code" },
  { id: "settings", label: "Settings" },
];

const navigation = TABS.map((tab, i) => ({
  name: `Navigating to ${tab.label}`,
  run: async (page: Page) => {
    const from = TABS[(i + 1) % TABS.length].id;
    const out: number[] = [];
    for (let n = 0; n < REPEAT; n++) {
      await page.getByTestId(`rail-tab-item-${from}`).click();
      await expect(page).toHaveURL(new RegExp(`/${from}`));
      await page.waitForTimeout(300);
      out.push(await timed(page, () => page.getByTestId(`rail-tab-item-${tab.id}`).click()));
      await expect(page).toHaveURL(new RegExp(`/${tab.id}`));
    }
    return out;
  },
}));

const FLOWS: { name: string; run: (page: Page) => Promise<number[]> }[] = [
  ...navigation,
  {
    name: "Opening a dialog",
    run: async (page) => {
      await page.getByTestId("rail-tab-item-content").click();
      const out: number[] = [];
      for (let n = 0; n < REPEAT; n++) {
        out.push(await timed(page, () => page.getByTestId("header-new-task").click()));
        await page.getByRole("button", { name: "Cancel", exact: true }).click();
        await page.getByTestId("new-change-title").waitFor({ state: "hidden" });
      }
      return out;
    },
  },
  {
    name: "Typing in a form",
    run: async (page) => {
      await page.getByTestId("header-new-task").click();
      const title = page.getByTestId("new-change-title");
      const out: number[] = [];
      for (const key of "New post: Launch week") out.push(await timed(page, () => title.press(key)));
      await page.getByRole("button", { name: "Cancel", exact: true }).click();
      return out;
    },
  },
];

test("INP of the key flows", async ({ browser }) => {
  const env = await startDemo();
  try {
    const runs: FlowRun[] = [];
    for (const rate of CPU) {
      const { context, page } = await openContext(browser, env, "light", { width: 1440, height: 900 }, undefined, (p) =>
        p.addInitScript(() => {
          const w = window as unknown as Events;
          w.__events = [];
          new PerformanceObserver((list) => {
            for (const e of list.getEntries() as PerformanceEventTiming[]) {
              w.__events.push({ interactionId: e.interactionId, duration: e.duration });
            }
          }).observe({ type: "event", durationThreshold: 16, buffered: true } as PerformanceObserverInit);
        }),
      );
      await page.goto(project(env, "content"));
      await page.getByTestId("rail-tab-item-content").waitFor();
      await settle(page, 1500);
      const cdp = await context.newCDPSession(page);
      await cdp.send("Emulation.setCPUThrottlingRate", { rate });
      for (const flow of FLOWS) runs.push({ flow: flow.name, cpu: `${rate}×`, latencies: await flow.run(page) });
      await context.close();
    }
    // Every latency at the floor means the observer never ran, not a fast app.
    expect(runs.some((r) => r.latencies.some((l) => l > FLOOR_MS)), "no Event Timing entries recorded").toBe(true);

    const date = new Date().toLocaleDateString("sv"); // YYYY-MM-DD, local
    const commit = execFileSync("git", ["-C", ROOT, "rev-parse", "--short", "HEAD"], { encoding: "utf8" }).trim();
    const file = path.join(ROOT, "docs/perf", `${date}-inp.md`);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, renderReport({ date, commit, runs }));
    console.log(`wrote ${path.relative(ROOT, file)}`);
    for (const flow of FLOWS) expect(fs.readFileSync(file, "utf8")).toContain(`| ${flow.name} |`);
  } finally {
    await env.stop();
  }
});
