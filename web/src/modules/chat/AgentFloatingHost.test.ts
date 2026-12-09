// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

vi.mock("./AgentPanel.vue", () => ({
  default: {
    name: "AgentPanel",
    emits: ["minimize", "close"],
    template: `
      <div>
        <button type="button" data-testid="agent-minimize" @click="$emit('minimize')">Min</button>
        <div data-testid="agent-panel-stub">chat</div>
      </div>
    `,
  },
}));

import AgentFloatingHost from "./AgentFloatingHost.vue";
import { FAB_KEY } from "./fabPosition";

enableAutoUnmount(afterEach);

beforeEach(() => {
  localStorage.clear();
  h.daemon = createFakeDaemon({ listChats: async () => ({ chats: [], running: null }) });
  setActivePinia(createPinia());
});

const chat = (id: string, running = false) => ({ id, provider: "cursor" as const, kind: "chat" as const, title: id, updatedAt: 1, live: true, running });

async function mountHost() {
  const w = mount(AgentFloatingHost, { props: { projectId: "p1" }, attachTo: document.body });
  await flushPromises();
  return w;
}

/** A click is a press and release without moving. */
async function click(w: Awaited<ReturnType<typeof mountHost>>) {
  const fab = w.get('[data-testid="agent-fab"]');
  await fab.trigger("pointerdown", { button: 0, pointerId: 1, clientX: 10, clientY: 10 });
  await fab.trigger("pointerup", { button: 0, pointerId: 1, clientX: 10, clientY: 10 });
  await flushPromises();
}

describe("AgentFloatingHost", () => {
  it("opens the chat from the button, and the button or minimize hides it again", async () => {
    const w = await mountHost();
    expect(w.find('[data-testid="agent-floating-panel"]').exists()).toBe(false);
    await click(w);
    expect(w.get('[data-testid="agent-floating-panel"]').isVisible()).toBe(true);
    expect(w.get('[data-testid="agent-fab"]').attributes("aria-expanded")).toBe("true");

    await w.get('[data-testid="agent-minimize"]').trigger("click");
    // Minimized, the chat stays mounted so a turn in flight keeps going.
    expect(w.find('[data-testid="agent-panel-stub"]').exists()).toBe(true);
    expect(w.get('[data-testid="agent-fab"]').attributes("aria-expanded")).toBe("false");
    await click(w);
    expect(w.get('[data-testid="agent-fab"]').attributes("aria-expanded")).toBe("true");
    await click(w);
    expect(w.get('[data-testid="agent-fab"]').attributes("aria-expanded")).toBe("false");
  });

  it("shows on the button when a session is working", async () => {
    h.daemon = createFakeDaemon({ listChats: async () => ({ chats: [chat("c1"), chat("c2", true)], running: "c2" }) });
    setActivePinia(createPinia());
    const w = await mountHost();
    expect(w.get('[data-testid="agent-fab"]').attributes("data-status")).toBe("running");
    expect(w.get('[data-testid="agent-fab"]').attributes("aria-label")).toContain("working");
  });

  it("moves to another edge with Alt+Arrow and remembers it", async () => {
    const w = await mountHost();
    expect(w.get('[data-testid="agent-fab"]').attributes("data-edge")).toBe("right");
    await w.get('[data-testid="agent-fab"]').trigger("keydown", { key: "ArrowLeft", altKey: true });
    expect(w.get('[data-testid="agent-fab"]').attributes("data-edge")).toBe("left");
    expect(JSON.parse(localStorage.getItem(FAB_KEY)!).edge).toBe("left");
  });

  it("exposes expand for outbox-driven opens", async () => {
    const w = await mountHost();
    (w.vm as unknown as { expand: () => void }).expand();
    await flushPromises();
    expect(w.get('[data-testid="agent-floating-panel"]').isVisible()).toBe(true);
  });

  it("exposes toggle, which shows the panel when hidden and hides it when shown", async () => {
    const w = await mountHost();
    const toggle = () => (w.vm as unknown as { toggle: () => void }).toggle();
    toggle();
    await flushPromises();
    expect(w.get('[data-testid="agent-floating-panel"]').isVisible()).toBe(true);
    toggle();
    await flushPromises();
    expect(w.get('[data-testid="agent-floating-panel"]').isVisible()).toBe(false);
  });
});
