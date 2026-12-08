// @vitest-environment happy-dom
import { beforeEach, describe, expect, it } from "vitest";
import { bindingFor, clearBinding, resetOverrides, setBinding } from "@/lib/keybindings";
import { confirmBinding, recordKey, requestBinding, requestReset } from "./keybindingEditor";

const ev = (init: KeyboardEventInit) => new KeyboardEvent("keydown", init);

beforeEach(() => resetOverrides());

describe("recordKey: what a key press means while recording", () => {
  it("turns an allowed combination into a key string (F4.2)", () => {
    expect(recordKey(ev({ key: "K", code: "KeyK", metaKey: true, shiftKey: true }), true)).toEqual({
      kind: "key",
      key: "Mod+Shift+K",
    });
    // Off a Mac, Ctrl is Mod.
    expect(recordKey(ev({ key: "k", code: "KeyK", ctrlKey: true }), false)).toEqual({ kind: "key", key: "Mod+K" });
    // On a Mac, ⌃ stays Ctrl, apart from ⌘.
    expect(recordKey(ev({ key: "k", code: "KeyK", ctrlKey: true }), true)).toEqual({ kind: "key", key: "Ctrl+K" });
  });

  it("reads letters and digits from the physical key, so Alt or Shift doesn't change them (F4.15)", () => {
    // Option+K types "˚" on a Mac; Shift+1 types "!".
    expect(recordKey(ev({ key: "˚", code: "KeyK", altKey: true }), true)).toEqual({ kind: "key", key: "Alt+K" });
    expect(recordKey(ev({ key: "!", code: "Digit1", metaKey: true, shiftKey: true }), true)).toEqual({
      kind: "key",
      key: "Mod+Shift+1",
    });
  });

  it("reads punctuation from the character it types", () => {
    expect(recordKey(ev({ key: ",", code: "Comma", metaKey: true }), true)).toEqual({ kind: "key", key: "Mod+," });
  });

  it("cancels on a bare Esc (F4.3)", () => {
    expect(recordKey(ev({ key: "Escape", code: "Escape" }), true)).toEqual({ kind: "cancel" });
  });

  it("refuses a combination with no Mod, Ctrl or Alt, with a reason (F4.4)", () => {
    for (const init of [
      { key: "k", code: "KeyK" },
      { key: "!", code: "Digit1", shiftKey: true },
    ]) {
      const r = recordKey(ev(init), true);
      expect(r.kind).toBe("refused");
      expect(r.kind === "refused" && r.reason).toMatch(/⌘, ⌃ or ⌥/);
    }
  });

  it("refuses the reserved keys (F4.4)", () => {
    for (const init of [
      { key: "q", code: "KeyQ", metaKey: true },
      { key: "v", code: "KeyV", metaKey: true },
      { key: "Enter", code: "Enter", metaKey: true },
      { key: "ArrowUp", code: "ArrowUp", altKey: true },
      { key: "ArrowDown", code: "ArrowDown", altKey: true },
    ]) {
      const r = recordKey(ev(init), true);
      expect(r.kind, init.key).toBe("refused");
      expect(r.kind === "refused" && r.reason, init.key).toMatch(/reserved/i);
    }
  });

  it("refuses a key that has no spelling, such as F5 or Tab, rather than recording nothing (F4.4)", () => {
    const r = recordKey(ev({ key: "F5", code: "F5", metaKey: true }), true);
    expect(r.kind).toBe("refused");
  });

  it("waits through a bare modifier, a key repeat and an input method", () => {
    expect(recordKey(ev({ key: "Meta", code: "MetaLeft", metaKey: true }), true)).toEqual({ kind: "ignore" });
    expect(recordKey(ev({ key: "Shift", code: "ShiftLeft", shiftKey: true }), true)).toEqual({ kind: "ignore" });
    expect(recordKey(ev({ key: "k", code: "KeyK", metaKey: true, repeat: true }), true)).toEqual({ kind: "ignore" });
    expect(recordKey(ev({ key: "k", code: "KeyK", metaKey: true, isComposing: true }), true)).toEqual({
      kind: "ignore",
    });
  });
});

describe("requestBinding and confirmBinding: a key another action holds (F4.2, F4.5, F4.6)", () => {
  it("binds a free key at once", () => {
    expect(requestBinding("newTask", "Mod+Shift+K", true)).toBeNull();
    expect(bindingFor("newTask")).toBe("Mod+Shift+K");
  });

  it("names the action that holds the key and changes nothing until confirmed", () => {
    expect(requestBinding("projects", "Mod+K", true)).toEqual({ other: "palette", key: "Mod+K" });
    expect(bindingFor("projects")).toBe("Mod+Shift+O");
    expect(bindingFor("palette")).toBe("Mod+K");
  });

  it("finds a conflict in any scope, such as a project key from the settings page", () => {
    expect(requestBinding("palette", "Mod+N", true)).toEqual({ other: "newTask", key: "Mod+N" });
  });

  it("finds a conflict by an override too, not only by a default", () => {
    setBinding("chat", "Mod+Shift+K");
    expect(requestBinding("newTask", "Mod+Shift+K", true)).toEqual({ other: "chat", key: "Mod+Shift+K" });
  });

  it("finds Mod+K and Ctrl+K to be one key off a Mac", () => {
    expect(requestBinding("projects", "Ctrl+K", false)).toEqual({ other: "palette", key: "Ctrl+K" });
    expect(requestBinding("projects", "Ctrl+K", true)).toBeNull();
  });

  it("Replace gives the key to the action and sets the other to none", () => {
    confirmBinding("projects", "Mod+K", "palette");
    expect(bindingFor("projects")).toBe("Mod+K");
    expect(bindingFor("palette")).toBeNull();
  });

  it("Cancel is not calling confirmBinding: nothing changed", () => {
    requestBinding("projects", "Mod+K", true);
    expect(bindingFor("projects")).toBe("Mod+Shift+O");
  });

  it("an action pressing its own key is no conflict", () => {
    expect(requestBinding("palette", "Mod+K", true)).toBeNull();
    expect(bindingFor("palette")).toBe("Mod+K");
  });

  it("a key an action no longer has is free to take", () => {
    clearBinding("palette");
    expect(requestBinding("projects", "Mod+K", true)).toBeNull();
    expect(bindingFor("projects")).toBe("Mod+K");
  });
});

describe("requestReset (F4.7)", () => {
  it("brings the default back when nobody else holds it", () => {
    setBinding("newTask", "Mod+Shift+K");
    expect(requestReset("newTask", true)).toBeNull();
    expect(bindingFor("newTask")).toBe("Mod+N");
  });

  it("names the action that holds the default, and Replace sets that one to none", () => {
    setBinding("newTask", "Mod+Shift+K");
    setBinding("chat", "Mod+N");
    expect(requestReset("newTask", true)).toEqual({ other: "chat", key: "Mod+N" });
    expect(bindingFor("newTask")).toBe("Mod+Shift+K");
    confirmBinding("newTask", "Mod+N", "chat");
    expect(bindingFor("newTask")).toBe("Mod+N");
    expect(bindingFor("chat")).toBeNull();
  });
});
