// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { defineComponent, h } from "vue";

const hoisted = vi.hoisted(() => ({ written: [] as string[] }));

vi.mock("@/core/daemon", () => ({
  useDaemon: () => ({ config: { value: { origin: "http://127.0.0.1:7800", token: null } } }),
}));
vi.mock("@wterm/ghostty", () => ({ GhosttyCore: { load: () => Promise.reject(new Error("no wasm")) } }));
vi.mock("@wterm/vue/css", () => ({}));
// The real terminal needs a canvas; this stand-in reports ready and records what orso writes to it.
vi.mock("@wterm/vue", () => ({
  Terminal: defineComponent({
    emits: ["ready", "data", "resize"],
    setup(_, { emit }) {
      const wt = { write: (text: string) => hoisted.written.push(text), focus: () => {} };
      queueMicrotask(() => emit("ready", wt));
      return () => h("div");
    },
  }),
}));

import SetupTerminal from "@/app/SetupTerminal.vue";

enableAutoUnmount(afterEach);

describe("SetupTerminal greeting", () => {
  afterEach(() => {
    hoisted.written.length = 0;
    vi.useRealTimers();
  });

  it("greets with the 40-column, 18-row ORSO mark, not the bear", async () => {
    vi.useFakeTimers();
    mount(SetupTerminal);
    await vi.advanceTimersByTimeAsync(5000);
    await flushPromises();

    const screen = hoisted.written.join("");
    const art = screen
      .split("\r\n")
      .filter((line) => /^[ .:\-=+*#%@]+$/.test(line) && line.trim().length > 0);
    expect(art).toHaveLength(18);
    expect(Math.max(...art.map((line) => line.length))).toBeLessThanOrEqual(40);
    expect(screen).not.toContain("[o]");
    expect(screen).toContain("Hi, I'm orso.");
  });
});
