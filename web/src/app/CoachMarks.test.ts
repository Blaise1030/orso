// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

import CoachMarks, { type CoachStep } from "./CoachMarks.vue";

enableAutoUnmount(afterEach);

const STEPS: CoachStep[] = [
  { anchors: ['[data-testid="a"]'], title: "Your edits go on a draft", body: "one" },
  { anchors: ['[data-testid="missing"]'], title: "Not on screen", body: "skipped" },
  { anchors: ['[data-testid="b"]'], title: "Review, then publish", body: "three" },
];

let seen: string[];
let marked: ReturnType<typeof vi.fn>;

beforeEach(() => {
  vi.useFakeTimers();
  localStorage.clear();
  seen = [];
  marked = vi.fn(async (tour: string) => ({ seen: [...seen, tour] }));
  h.daemon = createFakeDaemon({ toursSeen: vi.fn(async () => seen), markTourSeen: marked });
  document.body.innerHTML = '<button data-testid="a">A</button><button data-testid="b">B</button>';
  // happy-dom lays nothing out; give the anchors a size so they count as on screen.
  for (const el of document.querySelectorAll("button")) {
    el.getBoundingClientRect = () => ({ left: 10, top: 10, right: 60, bottom: 30, width: 50, height: 20, x: 10, y: 10, toJSON() {} }) as DOMRect;
  }
});
afterEach(() => vi.useRealTimers());

async function start() {
  const w = mount(CoachMarks, { props: { steps: STEPS, tourId: "modes" }, attachTo: document.body });
  await flushPromises();
  vi.advanceTimersByTime(700);
  await flushPromises();
  return w;
}
const card = () => document.querySelector('[data-testid="coach-mark"]');
const click = async (id: string) => { (document.querySelector(`[data-testid="${id}"]`) as HTMLElement).click(); await flushPromises(); };

describe("CoachMarks", () => {
  it("walks the steps on screen, skipping missing ones, and is not shown again", async () => {
    await start();
    expect(card()?.textContent).toContain("Your edits go on a draft");
    expect(card()?.textContent).toContain("1 of 2");
    await click("coach-next");
    expect(card()?.textContent).toContain("Review, then publish");
    await click("coach-next");
    expect(card()).toBeNull();
    expect(marked).toHaveBeenCalledWith("modes");
    expect(localStorage.getItem("orso.tour.modes")).toBe("done");
  });

  it("stays hidden when the daemon says it was seen on another launch", async () => {
    seen = ["modes"];
    await start();
    expect(card()).toBeNull();
  });

  it("starts again from the first step when asked, even once seen", async () => {
    seen = ["modes"];
    const w = await start();
    (w.vm as unknown as { start(): void }).start();
    vi.advanceTimersByTime(700);
    await flushPromises();
    expect(card()?.textContent).toContain("Your edits go on a draft");
  });

  it("can be skipped", async () => {
    await start();
    await click("coach-skip");
    expect(card()).toBeNull();
    expect(marked).toHaveBeenCalledWith("modes");
  });
});
