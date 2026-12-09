// @vitest-environment happy-dom
import { beforeEach, describe, expect, it } from "vitest";
import { bindingFor, bindingHint, clearBinding, resetOverrides, setBinding } from "./keybindings";
import {
  KEYBINDINGS_KEY,
  loadKeybindingOverrides,
  refusalOf,
  sanitizeOverrides,
} from "./keybindingOverrides";

beforeEach(() => {
  localStorage.clear();
  resetOverrides();
});

describe("refusalOf (F4.4: which keys can be a binding)", () => {
  it("accepts a key with Mod, Ctrl or Alt", () => {
    for (const key of ["Mod+K", "Ctrl+K", "Alt+K", "Mod+Shift+K", "Alt+Shift+1", "Mod+,", "Mod+Shift+Q"]) {
      expect(refusalOf(key, true), key).toBeNull();
    }
  });

  it("refuses a key with none of Mod, Ctrl or Alt, so a bare letter never fires while typing", () => {
    for (const key of ["K", "Shift+K", "Shift+1", "1"]) {
      expect(refusalOf(key, true), key).toMatch(/⌘, ⌃ or ⌥/);
    }
    expect(refusalOf("Shift+1", false)).toMatch(/Ctrl or Alt/);
  });

  it("refuses the standard app-menu and editing keys", () => {
    for (const letter of ["Q", "W", "H", "M", "C", "V", "X", "Z", "A"]) {
      expect(refusalOf(`Mod+${letter}`, true), letter).toMatch(/reserved/i);
    }
  });

  it("refuses a string that is not a key", () => {
    for (const key of ["", "Mod+", "Mod+Enter", "Mod+Alt+Alt+K", "Hyper+K", "Mod+KK"]) {
      expect(refusalOf(key, true), key).not.toBeNull();
    }
  });
});

describe("sanitizeOverrides (F4.8: a saved value that is no longer valid)", () => {
  it("keeps valid overrides, including null for no key", () => {
    expect(sanitizeOverrides({ newTask: "Mod+Shift+K", chat: null, palette: "Alt+K" }, true)).toEqual({
      newTask: "Mod+Shift+K",
      chat: null,
      palette: "Alt+K",
    });
  });

  it("drops an unknown action, an unreadable key string, a refused key and a wrong type", () => {
    expect(
      sanitizeOverrides(
        {
          nope: "Mod+K",
          newTask: "Mod+",
          chat: "K",
          palette: "Mod+Q",
          settings: 7,
          projects: ["Mod+K"],
          reviewMode: "Mod+Shift+J",
        },
        true,
      ),
    ).toEqual({ reviewMode: "Mod+Shift+J" });
  });

  it("reads anything that is not a map as no overrides", () => {
    for (const saved of [null, undefined, "x", 3, ["newTask"]]) {
      expect(sanitizeOverrides(saved, true)).toEqual({});
    }
  });

  it("gives a key two saved actions hold to the one earlier in the table; the other has none", () => {
    // Table order: palette … newTask … go:preview. Written the other way round to show order is the table's.
    expect(sanitizeOverrides({ "go:preview": "Mod+Shift+J", newTask: "Mod+Shift+J" }, true)).toEqual({
      newTask: "Mod+Shift+J",
      "go:preview": null,
    });
  });

  it("counts Mod+K and Ctrl+K as one key off a Mac", () => {
    expect(sanitizeOverrides({ newTask: "Mod+J", chat: "Ctrl+J" }, false)).toEqual({ newTask: "Mod+J", chat: null });
    expect(sanitizeOverrides({ newTask: "Mod+J", chat: "Ctrl+J" }, true)).toEqual({
      newTask: "Mod+J",
      chat: "Ctrl+J",
    });
  });
});

describe("loadKeybindingOverrides and the local copy (F4.2, F4.8)", () => {
  it("applies the saved overrides from local storage", () => {
    localStorage.setItem(KEYBINDINGS_KEY, JSON.stringify({ newTask: "Mod+Shift+K", chat: null, bogus: "Mod+L" }));
    loadKeybindingOverrides();
    expect(bindingFor("newTask")).toBe("Mod+Shift+K");
    expect(bindingFor("chat")).toBeNull();
    expect(bindingFor("palette")).toBe("Mod+K");
  });

  it("leaves an action on its default when its saved key is unknown, unreadable or refused", () => {
    localStorage.setItem(
      KEYBINDINGS_KEY,
      JSON.stringify({ newTask: "Mod+", chat: "K", palette: "Mod+Q", projects: "Mod+Shift+J" }),
    );
    loadKeybindingOverrides();
    expect(bindingFor("newTask")).toBe("Mod+N");
    expect(bindingFor("chat")).toBe("Mod+J");
    expect(bindingFor("palette")).toBe("Mod+K");
    expect(bindingFor("projects")).toBe("Mod+Shift+J");
  });

  it("uses the defaults when the saved text is not JSON, or nothing is saved", () => {
    loadKeybindingOverrides();
    expect(bindingFor("newTask")).toBe("Mod+N");
    localStorage.setItem(KEYBINDINGS_KEY, "{oops");
    loadKeybindingOverrides();
    expect(bindingFor("newTask")).toBe("Mod+N");
  });

  it("saves a change at once, so a reload reads it back", () => {
    loadKeybindingOverrides();
    setBinding("newTask", "Mod+Shift+K");
    clearBinding("chat");
    expect(JSON.parse(localStorage.getItem(KEYBINDINGS_KEY)!)).toEqual({ newTask: "Mod+Shift+K", chat: null });
    // A fresh start (empty memory, the same local storage) sees the same bindings.
    const saved = localStorage.getItem(KEYBINDINGS_KEY)!;
    resetOverrides();
    localStorage.setItem(KEYBINDINGS_KEY, saved);
    loadKeybindingOverrides();
    expect(bindingFor("newTask")).toBe("Mod+Shift+K");
    expect(bindingFor("chat")).toBeNull();
  });

  it("saves nothing for an action that is back on its default", () => {
    loadKeybindingOverrides();
    setBinding("newTask", "Mod+Shift+K");
    setBinding("newTask", "Mod+N");
    expect(JSON.parse(localStorage.getItem(KEYBINDINGS_KEY)!)).toEqual({});
  });

  it("shows a saved binding the way tooltips read it (F4.15: Alt+K is ⌥K)", () => {
    localStorage.setItem(KEYBINDINGS_KEY, JSON.stringify({ newTask: "Alt+K", chat: "Mod+Shift+1" }));
    loadKeybindingOverrides();
    expect(bindingHint("newTask", true)).toBe("⌥K");
    expect(bindingHint("chat", true)).toBe("⇧⌘1");
  });
});
