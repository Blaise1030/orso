// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import { mount } from "@vue/test-utils";
import { setDispatchSuspended, useActionHandler } from "./keybindingDispatch";
import { clearBinding, resetOverrides, setBinding, type ActionId } from "./keybindings";

function mountHandler(id: ActionId, run: () => void) {
  return mount(
    defineComponent({
      setup() {
        useActionHandler(id, run);
        return () => h("div");
      },
    }),
  );
}

const press = (init: KeyboardEventInit, target: EventTarget = window) => {
  const e = new KeyboardEvent("keydown", { bubbles: true, cancelable: true, ...init });
  target.dispatchEvent(e);
  return e;
};
const cmdK = { key: "k", code: "KeyK", metaKey: true };

let mounted: { unmount(): void }[] = [];
const mountTracked = (id: ActionId, run: () => void) => {
  const w = mountHandler(id, run);
  mounted.push(w);
  return w;
};

beforeEach(() => {
  resetOverrides();
  vi.stubGlobal("navigator", { platform: "MacIntel", userAgent: "" });
});
afterEach(() => {
  setDispatchSuspended(false);
  mounted.forEach((w) => w.unmount());
  mounted = [];
  vi.unstubAllGlobals();
});

describe("keybinding dispatch", () => {
  it("runs the handler of the action whose default key is pressed, and cancels the key", () => {
    const run = vi.fn();
    mountTracked("palette", run);
    const e = press(cmdK);
    expect(run).toHaveBeenCalledTimes(1);
    expect(e.defaultPrevented).toBe(true);
  });

  it("runs the settings and projects handlers on Mod+, and Mod+Shift+O", () => {
    const settings = vi.fn();
    const projects = vi.fn();
    mountTracked("settings", settings);
    mountTracked("projects", projects);
    press({ key: ",", code: "Comma", metaKey: true });
    press({ key: "O", code: "KeyO", metaKey: true, shiftKey: true });
    expect(settings).toHaveBeenCalledTimes(1);
    expect(projects).toHaveBeenCalledTimes(1);
  });

  it("uses Ctrl as Mod off a Mac", () => {
    vi.stubGlobal("navigator", { platform: "Win32", userAgent: "" });
    const run = vi.fn();
    mountTracked("palette", run);
    press({ key: "k", code: "KeyK", metaKey: true });
    expect(run).not.toHaveBeenCalled();
    press({ key: "k", code: "KeyK", ctrlKey: true });
    expect(run).toHaveBeenCalledTimes(1);
  });

  it("reaches the handler before an element that would swallow the key (editor, terminal)", () => {
    const run = vi.fn();
    mountTracked("palette", run);
    const editor = document.createElement("div");
    editor.addEventListener("keydown", (e) => e.stopPropagation());
    document.body.append(editor);
    press(cmdK, editor);
    editor.remove();
    expect(run).toHaveBeenCalledTimes(1);
  });

  it("does nothing, and leaves the key to the browser, when no handler is mounted (F1.7)", () => {
    const e = press({ key: "f", code: "KeyF", metaKey: true });
    expect(e.defaultPrevented).toBe(false);
    // Another action's handler being mounted does not make ⌘F ours.
    mountTracked("palette", vi.fn());
    expect(press({ key: "f", code: "KeyF", metaKey: true }).defaultPrevented).toBe(false);
  });

  it("stops handling a key once its component unmounts", () => {
    const run = vi.fn();
    const w = mountHandler("settingsSearch", run);
    expect(press({ key: "f", code: "KeyF", metaKey: true }).defaultPrevented).toBe(true);
    w.unmount();
    const after = press({ key: "f", code: "KeyF", metaKey: true });
    expect(run).toHaveBeenCalledTimes(1);
    expect(after.defaultPrevented).toBe(false);
  });

  it("lets the last mounted handler of an action win, and hands back to the earlier one on unmount", () => {
    const first = vi.fn();
    const second = vi.fn();
    mountTracked("palette", first);
    const w2 = mountHandler("palette", second);
    press(cmdK);
    expect(first).not.toHaveBeenCalled();
    expect(second).toHaveBeenCalledTimes(1);
    w2.unmount();
    press(cmdK);
    expect(first).toHaveBeenCalledTimes(1);
  });

  it("does nothing for an action with no binding, and nothing for its old key (F1.5)", () => {
    const run = vi.fn();
    mountTracked("palette", run);
    clearBinding("palette");
    const e = press(cmdK);
    expect(run).not.toHaveBeenCalled();
    expect(e.defaultPrevented).toBe(false);
  });

  it("follows a rebound key at once, and drops the old one", () => {
    const run = vi.fn();
    mountTracked("palette", run);
    setBinding("palette", "Mod+P");
    press(cmdK);
    expect(run).not.toHaveBeenCalled();
    press({ key: "p", code: "KeyP", metaKey: true });
    expect(run).toHaveBeenCalledTimes(1);
  });

  it("runs once for a held key: repeats are swallowed, not run (F1.6)", () => {
    const run = vi.fn();
    mountTracked("settingsSearch", run);
    press({ key: "f", code: "KeyF", metaKey: true });
    const repeat = press({ key: "f", code: "KeyF", metaKey: true, repeat: true });
    press({ key: "f", code: "KeyF", metaKey: true, repeat: true });
    expect(run).toHaveBeenCalledTimes(1);
    // Cancelled still: a held ⌘F must not open the browser's find on the second tick.
    expect(repeat.defaultPrevented).toBe(true);
  });

  it("leaves a held key to the browser when no handler is mounted for it (F1.6 with F1.7)", () => {
    const find = { key: "f", code: "KeyF", metaKey: true, repeat: true };
    expect(press(find).defaultPrevented).toBe(false);
    const w = mountHandler("settingsSearch", vi.fn());
    expect(press(find).defaultPrevented).toBe(true);
    w.unmount();
    expect(press(find).defaultPrevented).toBe(false);
  });

  it("ignores keys while an input method is composing (F1.6)", () => {
    const run = vi.fn();
    mountTracked("palette", run);
    const composing = press({ ...cmdK, isComposing: true });
    const legacy = press({ ...cmdK, keyCode: 229 });
    expect(run).not.toHaveBeenCalled();
    expect(composing.defaultPrevented).toBe(false);
    expect(legacy.defaultPrevented).toBe(false);
  });

  it("gives the key to the first bound action that has a handler when two share a key", () => {
    const settings = vi.fn();
    mountTracked("settings", settings);
    setBinding("projects", "Mod+,");
    const projects = vi.fn();
    mountTracked("projects", projects);
    press({ key: ",", code: "Comma", metaKey: true });
    expect(settings).toHaveBeenCalledTimes(1);
    expect(projects).not.toHaveBeenCalled();
  });

  it("runs no action while suspended, even the one on that key, and leaves the key alone (F4.9)", () => {
    const palette = vi.fn();
    const newTask = vi.fn();
    mountTracked("palette", palette);
    mountTracked("newTask", newTask);
    setDispatchSuspended(true);
    const k = press(cmdK);
    const n = press({ key: "n", code: "KeyN", metaKey: true });
    expect(palette).not.toHaveBeenCalled();
    expect(newTask).not.toHaveBeenCalled();
    expect(k.defaultPrevented).toBe(false);
    expect(n.defaultPrevented).toBe(false);
    setDispatchSuspended(false);
    press(cmdK);
    expect(palette).toHaveBeenCalledTimes(1);
  });
});
