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
    props: ["collapsed"],
    emits: ["expand"],
    template: `
      <div>
        <textarea data-testid="chat-input" />
        <button type="button" data-testid="stub-send" @click="$emit('expand')">Send</button>
        <div v-if="!collapsed" data-testid="agent-panel-stub">chat</div>
      </div>
    `,
  },
}));

import AgentFloatingHost from "./AgentFloatingHost.vue";
import { FAB_KEY } from "./fabPosition";
import { PANEL_LAYOUT_KEY, useChatPanelLayout } from "@/lib/chatPanelLayout";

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

const button = (w: Awaited<ReturnType<typeof mountHost>>) => w.get('[data-testid="agent-expand"]');
const isExpanded = (w: Awaited<ReturnType<typeof mountHost>>) => w.find('[data-testid="agent-panel-stub"]').exists();

async function press(w: Awaited<ReturnType<typeof mountHost>>) {
  await button(w).trigger("click");
  await flushPromises();
}
const handle = (w: Awaited<ReturnType<typeof mountHost>>) => w.get('[data-testid="agent-drag"]');
async function dragBy(w: Awaited<ReturnType<typeof mountHost>>, by: { x: number; y: number }) {
  await handle(w).trigger("pointerdown", { button: 0, pointerId: 1, clientX: 10, clientY: 10 });
  await handle(w).trigger("pointermove", { pointerId: 1, clientX: 10 + by.x, clientY: 10 + by.y });
  await handle(w).trigger("pointerup", { button: 0, pointerId: 1, clientX: 10 + by.x, clientY: 10 + by.y });
  await flushPromises();
}

describe("AgentFloatingHost", () => {
  it("shows the message box from the start; the arrow opens the whole chat and closes it again", async () => {
    const w = await mountHost();
    const input = w.get('[data-testid="chat-input"]').element;
    expect(isExpanded(w)).toBe(false);

    await press(w);
    expect(isExpanded(w)).toBe(true);
    expect(button(w).attributes("aria-expanded")).toBe("true");
    expect(document.activeElement).toBe(input);

    await press(w);
    expect(isExpanded(w)).toBe(false);
    // The same chat stays mounted, so the draft and a turn in flight carry on.
    expect(w.get('[data-testid="chat-input"]').element).toBe(input);
    expect(document.activeElement).toBe(input);
  });

  it("opens the whole chat when the chat asks for it (a message was sent)", async () => {
    const w = await mountHost();
    await w.get('[data-testid="stub-send"]').trigger("click");
    expect(isExpanded(w)).toBe(true);
  });

  it("remembers where the handle dropped it", async () => {
    const w = await mountHost();
    await dragBy(w, { x: -200, y: 0 });
    expect(isExpanded(w)).toBe(false);
    expect(localStorage.getItem(FAB_KEY)).not.toBeNull();
  });

  it("shows on the arrow when a session is working", async () => {
    h.daemon = createFakeDaemon({ listChats: async () => ({ chats: [chat("c1"), chat("c2", true)], running: "c2" }) });
    setActivePinia(createPinia());
    const w = await mountHost();
    expect(button(w).attributes("data-status")).toBe("running");
    expect(button(w).attributes("aria-label")).toContain("working");
  });

  it("moves with the handle's arrow keys and remembers it", async () => {
    const w = await mountHost();
    await handle(w).trigger("keydown", { key: "ArrowLeft" });
    await handle(w).trigger("keydown", { key: "ArrowUp" });
    expect(JSON.parse(localStorage.getItem(FAB_KEY)!)).toEqual({ x: 0.9, y: 0.9 });
  });

  it("moves the chat to the sidebar", async () => {
    const w = await mountHost();
    await w.get('[data-testid="agent-dock-sidebar"]').trigger("click");
    expect(localStorage.getItem(PANEL_LAYOUT_KEY)).toBe("sidebar");
    useChatPanelLayout().set("floating");
  });

  it("exposes expand for outbox-driven opens, and toggle for the chat key", async () => {
    const w = await mountHost();
    const vm = w.vm as unknown as { expand: () => void; toggle: () => void };
    vm.expand();
    await flushPromises();
    expect(isExpanded(w)).toBe(true);
    vm.toggle();
    await flushPromises();
    expect(isExpanded(w)).toBe(false);
    vm.toggle();
    await flushPromises();
    expect(isExpanded(w)).toBe(true);
  });
});
