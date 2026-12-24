/**
 * INP benchmark: scripts each key flow on the staged demo daemon at two CPU speeds, and writes
 * the p75 interaction latency of each to docs/perf/<date>-inp.md. Run it with `just inp`.
 */
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { expect, test, type Page } from "@playwright/test";

import { api } from "../fixtures/daemon";
import { openTab } from "../fixtures/orso";
import { openContext, project, ROOT, settle, startDemo } from "../landing/demo";
import { interactionLatencies, renderReport, type EventEntry, type FlowRun } from "./inp";

/** The browser reports no Event Timing entry under 16 ms; such an interaction counts as 16. */
const FLOOR_MS = 16;
const CPU = [1, 4];
const REPEAT = 6;

type Events = { __events: (EventEntry & { startTime: number })[] };

/** Run one interaction and return its latency: the slowest event the browser reported for it. */
async function timed(page: Page, action: () => Promise<unknown>): Promise<number> {
  const t0 = await page.evaluate(() => performance.now());
  await action();
  // Two frames: the interaction has painted, so its entry is queued if it will ever be.
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  // Entries from before t0 (a slow setup click painting late) are not this interaction's.
  const mine = () => page.evaluate((t) => (window as unknown as Events).__events.filter((e) => e.startTime >= t), t0);
  await page
    .waitForFunction((t) => (window as unknown as Events).__events.some((e) => e.startTime >= t && e.interactionId > 0), t0, { timeout: 500 })
    .catch(() => {}); // none: the interaction was under the floor
  return Math.max(FLOOR_MS, ...interactionLatencies(await mine()));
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
      await openTab(page, from);
      await expect(page).toHaveURL(new RegExp(`/${from}`));
      await page.waitForTimeout(300);
      // Only the choice is timed, not opening the menu, so results stay about navigation.
      await page.getByTestId("rail-tabs").click();
      out.push(await timed(page, () => page.getByTestId(`workspace-tab-${tab.id}`).click()));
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
      await openTab(page, "content");
      const out: number[] = [];
      for (let n = 0; n < REPEAT; n++) {
        out.push(await timed(page, () => page.keyboard.press("ControlOrMeta+n")));
        await page.getByRole("button", { name: "Cancel", exact: true }).click();
        await page.getByTestId("new-change-title").waitFor({ state: "hidden" });
      }
      return out;
    },
  },
  {
    name: "Typing in a form",
    run: async (page) => {
      await page.keyboard.press("ControlOrMeta+n");
      const title = page.getByTestId("new-change-title");
      const text = "New post: Launch week";
      const out: number[] = [];
      for (const key of text) out.push(await timed(page, () => title.press(key)));
      await expect(title).toHaveValue(text);
      await page.getByRole("button", { name: "Cancel", exact: true }).click();
      return out;
    },
  },
];

test("INP of the key flows", async ({ browser }) => {
  const env = await startDemo();
  try {
    // The Code tab is a feature flag, off by default; the navigation flows click it.
    await api(env.origin, env.token, "PUT", "/api/setup/features", { enabled: ["code"] });
    const runs: FlowRun[] = [];
    for (const rate of CPU) {
      const { context, page } = await openContext(browser, env, "light", { width: 1440, height: 900 }, undefined, (p) =>
        p.addInitScript(() => {
          const w = window as unknown as Events;
          w.__events = [];
          new PerformanceObserver((list) => {
            for (const e of list.getEntries() as PerformanceEventTiming[]) {
              w.__events.push({ interactionId: e.interactionId, duration: e.duration, startTime: e.startTime });
            }
          }).observe({ type: "event", durationThreshold: 16, buffered: true } as PerformanceObserverInit);
        }),
      );
      await page.goto(project(env, "content"));
      await page.getByTestId("rail-tabs").waitFor();
      await settle(page, 1500);
      const cdp = await context.newCDPSession(page);
      await cdp.send("Emulation.setCPUThrottlingRate", { rate });
      for (const flow of FLOWS) runs.push({ flow: flow.name, cpu: `${rate}×`, latencies: await flow.run(page) });
      await context.close();
    }
    // Every latency at the floor means the observer never ran, not a fast app.
    expect(runs.some((r) => r.latencies.some((l) => l > FLOOR_MS)), "no Event Timing entries recorded").toBe(true);
    expect(runs.map((r) => r.latencies.length)).toEqual(CPU.flatMap(() => [REPEAT, REPEAT, REPEAT, REPEAT, 21]));

    const date = new Date().toLocaleDateString("sv"); // YYYY-MM-DD, local
    const commit = execFileSync("git", ["-C", ROOT, "rev-parse", "--short", "HEAD"], { encoding: "utf8" }).trim();
    // A same-day rerun gets its own file, so it never erases a report's written causes.
    let n = 1;
    const name = () => path.join(ROOT, "docs/perf", `${date}${n > 1 ? `-${n}` : ""}-inp.md`);
    while (fs.existsSync(name())) n++;
    const file = name();
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, renderReport({ date, commit, runs }));
    console.log(`wrote ${path.relative(ROOT, file)}`);
  } finally {
    await env.stop();
  }
});
