// @vitest-environment happy-dom
import { nextTick } from "vue";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

import { usePreviewStore } from "./store";

/**
 * A fresh Pinia over the same localStorage: what the app sees after a reload or restart.
 * localStorage writes are flushed on the next tick, so wait for them like a real reload would.
 */
async function reopen() {
  await nextTick();
  h.daemon = createFakeDaemon();
  setActivePinia(createPinia());
  return usePreviewStore();
}

beforeEach(() => {
  localStorage.clear();
});

describe("saved preview view", () => {
  it("F5.1: opens on the device the designer picked, not on Canvas", async () => {
    for (const device of ["desktop", "tablet", "mobile"] as const) {
      const before = await reopen();
      before.setCanvas(true);
      before.setDevice(device);

      const after = await reopen();

      expect(after.device).toBe(device);
      expect(after.canvas).toBe(false);
    }
  });

  it("F5.2: opens on the canvas after the designer picked Canvas", async () => {
    const before = await reopen();
    before.setDevice("tablet");
    before.setCanvas(true);

    expect((await reopen()).canvas).toBe(true);
  });

  it("F5.2: a canvas saved before the device was saved (no device key) still opens on the canvas", async () => {
    localStorage.setItem("orso.preview.canvas", "true");

    const after = await reopen();

    expect(after.canvas).toBe(true);
    expect(after.device).toBe("desktop");
  });

  it("F5.3: leaving Canvas by picking a device opens that device next time", async () => {
    const before = await reopen();
    before.setDevice("tablet");
    before.setCanvas(true);
    before.setDevice("mobile");

    const after = await reopen();

    expect(after.device).toBe("mobile");
    expect(after.canvas).toBe(false);
  });

  it("F5.3: picking the device that was saved before Canvas still leaves Canvas", async () => {
    const before = await reopen();
    before.setDevice("tablet");
    before.setCanvas(true);
    before.setDevice("tablet");

    const after = await reopen();

    expect(after.device).toBe("tablet");
    expect(after.canvas).toBe(false);
  });

  it.each(["laptop", "", "Tablet", "null", "toString", "{\"device\":\"mobile\"}"])(
    "F5.4: a saved device of %j opens on Desktop",
    async (bad) => {
      localStorage.setItem("orso.preview.device", bad);

      const after = await reopen();

      expect(after.device).toBe("desktop");
      expect(after.canvas).toBe(false);
    },
  );

  it("F5.5: the saved view is one value for the machine, so another project opens on it too", async () => {
    const first = await reopen();
    first.setFramePath("site-a", "/about");
    first.setDevice("tablet");

    const second = await reopen();
    second.setFramePath("site-b", "/pricing");

    expect(second.device).toBe("tablet");
    expect(Object.keys(localStorage).filter((k) => k.startsWith("orso.preview.device"))).toEqual([
      "orso.preview.device",
    ]);
  });
});
