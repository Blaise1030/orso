// @vitest-environment happy-dom
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { afterEach, expect, it, vi } from "vitest";
import { createFakeDaemon } from "@/test/fakeDaemon";
import { readText } from "@/test/readText";

vi.mock("@/core/daemon", () => ({
  useDaemon: () => createFakeDaemon({ toursSeen: vi.fn(async () => ["modes"]), markTourSeen: vi.fn(async () => ({ seen: [] })) }),
}));

import CoachMarks from "./CoachMarks.vue";
import { PROJECT_TOUR, PROJECT_TOUR_ID } from "./tour";

enableAutoUnmount(afterEach);
afterEach(() => { document.body.innerHTML = ""; });

it("walks through all eight steps without saying task (F8.1)", async () => {
  // Every control the tour points at is on screen.
  for (const step of PROJECT_TOUR) {
    const el = document.createElement("i");
    el.dataset.testid = step.anchors[0]!.match(/"(.+)"/)![1]!;
    el.getBoundingClientRect = () => new DOMRect(10, 10, 50, 20);
    document.body.append(el);
  }
  const tour = mount(CoachMarks, { props: { steps: PROJECT_TOUR, tourId: PROJECT_TOUR_ID }, attachTo: document.body });
  (tour.vm as unknown as { start(): void }).start();
  // The tour waits a moment for the top bar to settle.
  await vi.waitFor(() => expect(document.querySelector('[data-testid="coach-mark"]')).not.toBeNull(), { timeout: 3000 });
  const cards: string[] = [];
  for (let card = document.querySelector('[data-testid="coach-mark"]'); card; card = document.querySelector('[data-testid="coach-mark"]')) {
    cards.push(readText(card));
    document.querySelector<HTMLElement>('[data-testid="coach-next"]')!.click();
    await flushPromises();
  }
  expect(cards).toHaveLength(8);
  expect(cards.join("\n")).not.toMatch(/task/i);
});
