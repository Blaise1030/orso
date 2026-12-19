// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { useActionHandler } from "@/lib/keybindingDispatch";
import { ACTIONS, bindingFor, clearBinding, resetOverrides, setBinding, type ActionId } from "@/lib/keybindings";
import { KEYBINDINGS_KEY, loadKeybindingOverrides } from "@/lib/keybindingOverrides";
import KeybindingSettings from "./KeybindingSettings.vue";
import { setFeature } from "@/lib/features";

enableAutoUnmount(afterEach);

const press = (init: KeyboardEventInit) => {
  const e = new KeyboardEvent("keydown", { bubbles: true, cancelable: true, ...init });
  window.dispatchEvent(e);
  return e;
};
const cmd = (key: string, extra: KeyboardEventInit = {}) =>
  press({ key, code: /^[a-z]$/i.test(key) ? `Key${key.toUpperCase()}` : `Digit${key}`, metaKey: true, ...extra });

/** The page's settings section, with the handlers the app would have mounted for each action. */
function mountSection(handlers: Partial<Record<ActionId, () => void>> = {}) {
  return mount(
    defineComponent({
      setup() {
        for (const [id, run] of Object.entries(handlers)) useActionHandler(id as ActionId, run);
        return () => h(KeybindingSettings);
      },
    }),
    { attachTo: document.body },
  );
}
type W = ReturnType<typeof mountSection>;
const get = (w: W, id: string) => w.get(`[data-testid='${id}']`);
const click = async (w: W, id: string) => {
  await get(w, id).trigger("click");
  await flushPromises();
};

beforeEach(() => {
  localStorage.clear();
  resetOverrides();
  // As at start: the registry is kept in local storage from here on.
  loadKeybindingOverrides();
  vi.stubGlobal("navigator", { platform: "MacIntel", userAgent: "" });
});
afterEach(() => vi.unstubAllGlobals());
// These cover every action, so Plugins (an experimental tab, off by default) is turned on;
// AppSettingsPage.test.ts covers its Go to key staying out of the list while it is off.
beforeEach(() => {
  setFeature("plugins", true);
  setFeature("code", true);
});
afterEach(() => {
  setFeature("plugins", false);
  setFeature("code", false);
});

describe("the Keybindings section", () => {
  it("lists every action with its label and binding, and Reset only where it differs (F4.1)", async () => {
    setBinding("chat", "Mod+Shift+K");
    const w = mountSection();
    for (const a of ACTIONS) {
      expect(get(w, `keybinding-row-${a.id}`).text()).toContain(a.label);
    }
    expect(ACTIONS).toHaveLength(14);
    expect(w.findAll("[data-testid^='keybinding-row-']")).toHaveLength(14);
    expect(get(w, "keybinding-binding-newTask").text()).toBe("⌘N");
    expect(get(w, "keybinding-binding-reviewMode").text()).toBe("⇧⌘R");
    expect(get(w, "keybinding-binding-chat").text()).toBe("⇧⌘K");
    for (const a of ACTIONS) {
      for (const button of ["change", "clear", "reset"]) {
        expect(w.find(`[data-testid='keybinding-${button}-${a.id}']`).exists(), `${button} ${a.id}`).toBe(true);
      }
    }
    expect(get(w, "keybinding-reset-newTask").attributes("disabled")).toBeDefined();
    expect(get(w, "keybinding-reset-chat").attributes("disabled")).toBeUndefined();
    // A cleared action differs from its default too.
    await click(w, "keybinding-clear-palette");
    expect(get(w, "keybinding-reset-palette").attributes("disabled")).toBeUndefined();
    expect(w.find("[data-testid='keybindings-reset-all']").exists()).toBe(true);
  });

  it("writes Ctrl keys the way the platform does off a Mac", () => {
    vi.stubGlobal("navigator", { platform: "Win32", userAgent: "" });
    const w = mountSection();
    expect(get(w, "keybinding-binding-reviewMode").text()).toBe("Ctrl+Shift+R");
  });

  it("changes a binding to the next allowed key, and the new key works at once (F4.2)", async () => {
    const newTask = vi.fn();
    const w = mountSection({ newTask });
    await click(w, "keybinding-change-newTask");
    expect(w.find("[data-testid='keybinding-recording-newTask']").exists()).toBe(true);
    cmd("k", { shiftKey: true });
    await flushPromises();
    expect(bindingFor("newTask")).toBe("Mod+Shift+K");
    expect(get(w, "keybinding-binding-newTask").text()).toBe("⇧⌘K");
    expect(w.find("[data-testid='keybinding-recording-newTask']").exists()).toBe(false);
    // Recording is over: the new key runs the action, the old one doesn't.
    cmd("n");
    expect(newTask).not.toHaveBeenCalled();
    cmd("k", { shiftKey: true });
    expect(newTask).toHaveBeenCalledTimes(1);
  });

  it("stops recording on Esc and leaves the binding alone (F4.3)", async () => {
    setBinding("newTask", "Mod+Shift+K");
    const saved = localStorage.getItem(KEYBINDINGS_KEY);
    const palette = vi.fn();
    const w = mountSection({ palette });
    await click(w, "keybinding-change-newTask");
    // Esc after a refused key stops recording too.
    press({ key: "k", code: "KeyK" });
    await flushPromises();
    const e = press({ key: "Escape", code: "Escape" });
    await flushPromises();
    expect(e.defaultPrevented).toBe(true);
    expect(w.find("[data-testid='keybinding-recording-newTask']").exists()).toBe(false);
    expect(w.find("[data-testid='keybinding-refused-newTask']").exists()).toBe(false);
    expect(bindingFor("newTask")).toBe("Mod+Shift+K");
    expect(localStorage.getItem(KEYBINDINGS_KEY)).toBe(saved);
    // Shortcuts are running again.
    cmd("k");
    expect(palette).toHaveBeenCalledTimes(1);
  });

  it("refuses a bare key with a reason and keeps recording (F4.4)", async () => {
    const w = mountSection();
    await click(w, "keybinding-change-newTask");
    press({ key: "k", code: "KeyK" });
    await flushPromises();
    expect(get(w, "keybinding-refused-newTask").text()).toMatch(/⌘, ⌃ or ⌥/);
    expect(w.find("[data-testid='keybinding-recording-newTask']").exists()).toBe(true);
    expect(bindingFor("newTask")).toBe("Mod+N");
    // A reserved key too, and then a good one still lands.
    cmd("q");
    await flushPromises();
    expect(get(w, "keybinding-refused-newTask").text()).toMatch(/reserved/i);
    cmd("l", { shiftKey: true });
    await flushPromises();
    expect(bindingFor("newTask")).toBe("Mod+Shift+L");
    expect(w.find("[data-testid='keybinding-refused-newTask']").exists()).toBe(false);
  });

  it("runs no action from a key pressed while recording, even the one being rebound (F4.9)", async () => {
    const newTask = vi.fn();
    const palette = vi.fn();
    const w = mountSection({ newTask, palette });
    await click(w, "keybinding-change-newTask");
    const own = cmd("n");
    await flushPromises();
    expect(newTask).not.toHaveBeenCalled();
    // The recorder cancels the key itself, so the browser doesn't act on it either.
    expect(own.defaultPrevented).toBe(true);
    // Another action's key, pressed while recording, is read as the answer and not run either.
    await click(w, "keybinding-change-newTask");
    const other = cmd("k");
    await flushPromises();
    expect(palette).not.toHaveBeenCalled();
    expect(other.defaultPrevented).toBe(true);
    // Once recording stops, the keys run again.
    await click(w, "keybinding-cancel");
    cmd("k");
    expect(palette).toHaveBeenCalledTimes(1);
  });

  describe("recording is never a trap", () => {
    it("ends when the designer clicks anywhere else, so typing elsewhere works again", async () => {
      const palette = vi.fn();
      const w = mountSection({ palette });
      await click(w, "keybinding-change-newTask");
      document.body.dispatchEvent(new Event("pointerdown", { bubbles: true }));
      await flushPromises();
      expect(w.find("[data-testid='keybinding-recording-newTask']").exists()).toBe(false);
      const typed = press({ key: "g", code: "KeyG" });
      expect(typed.defaultPrevented).toBe(false);
      cmd("k");
      expect(palette).toHaveBeenCalledTimes(1);
      expect(bindingFor("newTask")).toBe("Mod+N");
    });

    it("moves to another row when its Change is pressed", async () => {
      const w = mountSection();
      await click(w, "keybinding-change-newTask");
      get(w, "keybinding-change-chat").element.dispatchEvent(new Event("pointerdown", { bubbles: true }));
      await click(w, "keybinding-change-chat");
      expect(w.find("[data-testid='keybinding-recording-newTask']").exists()).toBe(false);
      expect(w.find("[data-testid='keybinding-recording-chat']").exists()).toBe(true);
    });

    it("ends when the window loses focus", async () => {
      const palette = vi.fn();
      const w = mountSection({ palette });
      await click(w, "keybinding-change-newTask");
      window.dispatchEvent(new Event("blur"));
      await flushPromises();
      expect(w.find("[data-testid='keybinding-recording-newTask']").exists()).toBe(false);
      cmd("k");
      expect(palette).toHaveBeenCalledTimes(1);
    });

    it("lets Tab move focus on and ends recording, instead of swallowing it", async () => {
      const w = mountSection();
      await click(w, "keybinding-change-newTask");
      const tab = press({ key: "Tab", code: "Tab" });
      await flushPromises();
      expect(tab.defaultPrevented).toBe(false);
      expect(w.find("[data-testid='keybinding-recording-newTask']").exists()).toBe(false);
      expect(w.find("[data-testid='keybinding-refused-newTask']").exists()).toBe(false);
    });
  });

  it("names the action that holds the key and offers Replace or Cancel (F4.5)", async () => {
    const w = mountSection();
    await click(w, "keybinding-change-projects");
    cmd("k");
    await flushPromises();
    expect(get(w, "keybinding-conflict").text()).toContain("Command palette");
    expect(bindingFor("projects")).toBe("Mod+Shift+O");
    expect(bindingFor("palette")).toBe("Mod+K");

    await click(w, "keybinding-cancel");
    expect(w.find("[data-testid='keybinding-conflict']").exists()).toBe(false);
    expect(bindingFor("projects")).toBe("Mod+Shift+O");
    expect(bindingFor("palette")).toBe("Mod+K");

    await click(w, "keybinding-change-projects");
    cmd("k");
    await flushPromises();
    await click(w, "keybinding-replace");
    expect(bindingFor("projects")).toBe("Mod+K");
    expect(bindingFor("palette")).toBeNull();
    expect(get(w, "keybinding-binding-palette").text()).toBe("");
    expect(w.find("[data-testid='keybinding-conflict']").exists()).toBe(false);
  });

  it("clears a binding: the key stops working and none is saved (F4.6)", async () => {
    const newTask = vi.fn();
    const w = mountSection({ newTask });
    await click(w, "keybinding-clear-newTask");
    cmd("n");
    expect(newTask).not.toHaveBeenCalled();
    expect(JSON.parse(localStorage.getItem(KEYBINDINGS_KEY)!)).toEqual({ newTask: null });
    expect(bindingFor("newTask")).toBeNull();
    expect(get(w, "keybinding-binding-newTask").text()).toBe("");
    expect(get(w, "keybinding-clear-newTask").attributes("disabled")).toBeDefined();
    // Its Reset is live, since none differs from the default Mod+N.
    expect(get(w, "keybinding-reset-newTask").attributes("disabled")).toBeUndefined();
  });

  it("resets one action to its default (F4.7)", async () => {
    setBinding("newTask", "Mod+Shift+K");
    const w = mountSection();
    await click(w, "keybinding-reset-newTask");
    expect(bindingFor("newTask")).toBe("Mod+N");
    expect(get(w, "keybinding-reset-newTask").attributes("disabled")).toBeDefined();
  });

  it("asks first when another action holds the default a Reset brings back (F4.7)", async () => {
    setBinding("newTask", "Mod+Shift+K");
    setBinding("chat", "Mod+N");
    const w = mountSection();
    await click(w, "keybinding-reset-newTask");
    expect(get(w, "keybinding-conflict").text()).toContain("Show or hide chat");
    expect(bindingFor("newTask")).toBe("Mod+Shift+K");
    await click(w, "keybinding-replace");
    expect(bindingFor("newTask")).toBe("Mod+N");
    expect(bindingFor("chat")).toBeNull();
  });

  it("puts every default back with Reset all, asks nothing, and saves that (F4.7)", async () => {
    setBinding("newTask", "Mod+Shift+K");
    setBinding("chat", "Mod+N");
    setBinding("palette", "Alt+P");
    clearBinding("reviewMode");
    const w = mountSection();
    await click(w, "keybindings-reset-all");
    for (const a of ACTIONS) expect(bindingFor(a.id), a.id).toBe(a.defaultKey);
    expect(JSON.parse(localStorage.getItem(KEYBINDINGS_KEY)!)).toEqual({});
    expect(w.find("[data-testid='keybinding-conflict']").exists()).toBe(false);
  });

  it("shows an Alt or Shift key the way it will be read (F4.15)", async () => {
    const run = vi.fn();
    const w = mountSection({ chat: run });
    await click(w, "keybinding-change-chat");
    // Option+K types "˚" on a Mac; the physical key is what counts.
    press({ key: "˚", code: "KeyK", altKey: true, metaKey: false, ctrlKey: false });
    await flushPromises();
    expect(get(w, "keybinding-binding-chat").text()).toBe("⌥K");
    press({ key: "˚", code: "KeyK", altKey: true });
    expect(run).toHaveBeenCalledTimes(1);

    await click(w, "keybinding-change-chat");
    cmd("1", { shiftKey: true, key: "!" });
    await flushPromises();
    expect(get(w, "keybinding-binding-chat").text()).toBe("⇧⌘1");
    cmd("1", { shiftKey: true, key: "!" });
    expect(run).toHaveBeenCalledTimes(2);
  });

  it("stops suspending the shortcuts when it goes away mid-recording", async () => {
    const palette = vi.fn();
    const w = mountSection({ palette });
    await click(w, "keybinding-change-newTask");
    w.unmount();
    // The handler went with the component: remount one to see the key run again.
    const again = mountSection({ palette });
    cmd("k");
    expect(palette).toHaveBeenCalledTimes(1);
    again.unmount();
  });
});
