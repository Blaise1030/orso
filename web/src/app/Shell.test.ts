// @vitest-environment happy-dom
import { afterEach, describe, expect, it } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import Shell from "./Shell.vue";

function mountShell(chatDetached: boolean, showChat = true) {
  return mount(Shell, {
    props: { chatDetached, showChat },
    slots: { chat: "<div data-testid='chat'>chat</div>" },
    attachTo: document.body,
  });
}

const chatPanel = (w: ReturnType<typeof mountShell>) => w.find("[data-panel-id='chat']");

describe("Shell", () => {
  it("drops the top bar when asked, keeping the workspace", async () => {
    const w = mount(Shell, {
      props: { hideTopBar: true },
      slots: { menubar: "<div data-testid='menubar' />", workspace: "<div data-testid='ws' />" },
      attachTo: document.body,
    });
    await flushPromises();
    expect(w.find("[data-testid='top-bar']").exists()).toBe(false);
    expect(w.find("[data-testid='menubar']").exists()).toBe(false);
    expect(w.find("[data-testid='ws']").exists()).toBe(true);
    await w.setProps({ hideTopBar: false });
    expect(w.find("[data-testid='top-bar']").exists()).toBe(true);
    w.unmount();
  });

  it("docks the chat flush to the window and the top bar, with no line between", async () => {
    const w = mountShell(false);
    await flushPromises();
    const column = chatPanel(w).get("[data-shell-chat]");
    expect(column.classes().join(" ")).not.toMatch(/\bbg-/);
    const card = column.get("div");
    expect(card.classes()).toContain("bg-bar");
    expect(card.classes()).not.toContain("border-s");
    w.unmount();
  });

  it("carries the page's border round the corner only while the chat is docked beside it", async () => {
    const w = mountShell(false);
    await flushPromises();
    expect(w.get("[data-shell-outline]").classes()).toContain("border-r");
    await w.get("[data-testid='chat-toggle']").trigger("click");
    await flushPromises();
    expect(w.get("[data-shell-outline]").classes()).not.toContain("border-r");
    // Reopened, so the splitter's delayed save doesn't hand the next test a closed chat.
    await w.get("[data-testid='chat-toggle']").trigger("click");
    await flushPromises();
    expect(w.get("[data-shell-outline]").classes()).toContain("border-r");
    w.unmount();
  });

  it("collapses the chat column and hides its toggle while the chat is detached", async () => {
    const w = mountShell(false);
    await flushPromises();
    expect(chatPanel(w).attributes("data-state")).toBe("expanded");

    await w.setProps({ chatDetached: true });
    await flushPromises();
    expect(chatPanel(w).attributes("data-state")).toBe("collapsed");
    expect(w.find("[data-testid='chat-toggle']").exists()).toBe(false);
    // Kept mounted, so a live agent session survives.
    expect(w.find("[data-testid='chat']").exists()).toBe(true);

    await w.setProps({ chatDetached: false });
    await flushPromises();
    expect(chatPanel(w).attributes("data-state")).toBe("expanded");
    expect(w.find("[data-testid='chat-toggle']").exists()).toBe(true);
    w.unmount();
  });

  it("gives the workspace the chat column's space when chat is hidden", async () => {
    const w = mountShell(false, true);
    await flushPromises();
    const workspace = () => w.find("[data-panel-id='workspace']");
    const size = () => Number(workspace().attributes("data-panel-size"));
    const before = size();
    expect(before).toBeLessThan(100);

    await w.setProps({ showChat: false });
    await flushPromises();
    expect(w.find("[data-testid='chat']").exists()).toBe(false);
    // A lone panel grows to fill the group.
    expect(size()).toBe(1);

    await w.setProps({ showChat: true });
    await flushPromises();
    expect(w.find("[data-testid='chat']").exists()).toBe(true);
    expect(size()).toBeCloseTo(before, 0);
    w.unmount();
  });

  describe("top bar", () => {
    afterEach(() => delete document.documentElement.dataset.desktop);

    const topBar = (w: ReturnType<typeof mountShell>) => w.find("[data-testid='top-bar']");

    it("is a plain header in the browser", () => {
      const w = mountShell(false);
      expect(topBar(w).attributes("data-tauri-drag-region")).toBeUndefined();
      expect(topBar(w).classes()).not.toContain("pl-24");
      expect(topBar(w).classes()).toContain("px-2");
      w.unmount();
    });

    it("drags the macOS desktop window and clears the traffic lights", async () => {
      document.documentElement.dataset.desktop = "macos";
      const w = mountShell(false);
      await flushPromises();
      expect(topBar(w).attributes("data-tauri-drag-region")).toBe("deep");
      expect(topBar(w).classes()).toContain("pl-24");

      // Its buttons stay clickable.
      await w.find("[data-testid='chat-toggle']").trigger("click");
      await flushPromises();
      expect(chatPanel(w).attributes("data-state")).toBe("collapsed");
      w.unmount();
    });

    it("renders the rail inside the top bar and clears the traffic lights before it", () => {
      document.documentElement.dataset.desktop = "macos";
      const w = mount(Shell, { slots: { rail: "<nav data-testid='rail-nav' />" } });
      expect(topBar(w).classes()).toContain("pl-24");
      expect(topBar(w).find("[data-testid='rail-nav']").exists()).toBe(true);
      w.unmount();
    });

    it("keeps the rail in the top bar when the rest of the top bar is hidden", async () => {
      const w = mount(Shell, {
        props: { hideTopBar: true },
        slots: { rail: "<nav data-testid='rail-nav' />", workspace: "<div data-testid='ws' />" },
        attachTo: document.body,
      });
      await flushPromises();
      expect(w.find("[data-testid='top-bar']").exists()).toBe(true);
      expect(w.find("[data-testid='rail-nav']").exists()).toBe(true);
      expect(w.find("[data-testid='chat-toggle']").exists()).toBe(false);
      w.unmount();
    });
  });

  it("lets the workspace run to the window edge: the floating assistant is a button over it", async () => {
    const w = mount(Shell, {
      props: { hideTopBar: true },
      slots: { workspace: "<div data-testid='ws' class='h-full' />" },
      attachTo: document.body,
    });
    await flushPromises();
    expect(w.get("[data-testid='workspace-frame']").classes()).not.toContain("pb-10");
    w.unmount();
  });
});
