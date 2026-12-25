// @vitest-environment happy-dom
import { beforeEach, describe, expect, it } from "vitest";
import {
  ACTIONS,
  bindingFor,
  bindingHint,
  bindingKbds,
  clearBinding,
  formatBinding,
  matchesEvent,
  parseBinding,
  resetBinding,
  resetOverrides,
  setBinding,
} from "./keybindings";

const ev = (init: KeyboardEventInit) => new KeyboardEvent("keydown", init);

beforeEach(() => resetOverrides());

describe("the action table", () => {
  it("holds every action with its label and default key, in the spec's order", () => {
    expect(ACTIONS.map((a) => [a.id, a.label, a.defaultKey])).toEqual([
      ["palette", "Command palette", "Mod+K"],
      ["settings", "App settings", "Mod+,"],
      ["projects", "Projects", "Mod+Shift+O"],
      ["settingsSearch", "Search settings", "Mod+F"],
      ["newTask", "New draft", "Mod+N"],
      ["chat", "Show or hide chat", "Mod+J"],
      ["reviewMode", "Switch between Drafts and Reviews", "Mod+Shift+R"],
      ["selectElement", "Select an element in the preview", "Mod+Shift+C"],
      ["go:preview", "Go to Preview", "Mod+1"],
      ["go:content", "Go to Content", "Mod+2"],
      ["go:design", "Go to Design", "Mod+3"],
      ["go:code", "Go to Code", "Mod+4"],
      ["go:plugins", "Go to Plugins", "Mod+5"],
      ["go:settings", "Go to Project settings", "Mod+6"],
    ]);
  });

  it("starts every action on its default", () => {
    expect(ACTIONS.map((a) => bindingFor(a.id))).toEqual(ACTIONS.map((a) => a.defaultKey));
  });

  it("binds each Go to key on its own, so rebinding one tab leaves the others", () => {
    setBinding("go:content", "Mod+9");
    expect(bindingFor("go:content")).toBe("Mod+9");
    expect(bindingFor("go:design")).toBe("Mod+3");
  });
});

describe("parseBinding", () => {
  it.each([
    ["Mod+K", { mod: true, ctrl: false, alt: false, shift: false, key: "K" }],
    ["Mod+,", { mod: true, ctrl: false, alt: false, shift: false, key: "," }],
    ["Mod+Shift+O", { mod: true, ctrl: false, alt: false, shift: true, key: "O" }],
    ["Alt+1", { mod: false, ctrl: false, alt: true, shift: false, key: "1" }],
    ["Ctrl+Alt+Shift+Mod+J", { mod: true, ctrl: true, alt: true, shift: true, key: "J" }],
  ])("reads %s", (text, want) => {
    expect(parseBinding(text)).toEqual(want);
  });

  it.each(["", "Mod+", "K+Mod", "Mod+K+L", "Cmd+K", "Mod+Enter", "Mod+Mod+K", "mod+k"])("refuses %j", (text) => {
    expect(parseBinding(text)).toBeNull();
  });
});

describe("formatBinding", () => {
  it.each([
    ["Mod+K", true, "⌘K"],
    ["Mod+K", false, "Ctrl+K"],
    ["Mod+Shift+O", true, "⇧⌘O"],
    ["Mod+Shift+O", false, "Ctrl+Shift+O"],
    ["Mod+,", true, "⌘,"],
    ["Alt+K", true, "⌥K"],
    ["Alt+K", false, "Alt+K"],
    ["Shift+1", true, "⇧1"],
    ["Ctrl+Alt+Shift+Mod+J", true, "⌃⌥⇧⌘J"],
    ["Mod+Ctrl+J", false, "Ctrl+J"],
  ])("shows %s (mac %s) as %s", (text, mac, want) => {
    expect(formatBinding(text, mac)).toBe(want);
  });

  it("shows nothing for an unbound action", () => {
    expect(formatBinding(null, true)).toBe("");
  });
});

describe("matchesEvent", () => {
  it("takes ⌘ as Mod on a Mac and Ctrl elsewhere", () => {
    expect(matchesEvent("Mod+K", ev({ code: "KeyK", metaKey: true }), true)).toBe(true);
    expect(matchesEvent("Mod+K", ev({ code: "KeyK", ctrlKey: true }), true)).toBe(false);
    expect(matchesEvent("Mod+K", ev({ code: "KeyK", ctrlKey: true }), false)).toBe(true);
    expect(matchesEvent("Mod+K", ev({ code: "KeyK", metaKey: true }), false)).toBe(false);
  });

  it("needs the modifiers to match exactly", () => {
    expect(matchesEvent("Mod+K", ev({ code: "KeyK", metaKey: true, shiftKey: true }), true)).toBe(false);
    expect(matchesEvent("Mod+K", ev({ code: "KeyK", metaKey: true, altKey: true }), true)).toBe(false);
    expect(matchesEvent("Mod+Shift+O", ev({ code: "KeyO", metaKey: true }), true)).toBe(false);
    expect(matchesEvent("Mod+Shift+O", ev({ code: "KeyO", metaKey: true, shiftKey: true }), true)).toBe(true);
    expect(matchesEvent("Mod+K", ev({ code: "KeyK" }), true)).toBe(false);
  });

  it("matches letters and digits by physical key, so Alt does not change them", () => {
    // Alt+K types "˚" on a Mac: the key says "˚", the code still says KeyK.
    expect(matchesEvent("Alt+K", ev({ key: "˚", code: "KeyK", altKey: true }), true)).toBe(true);
    // Shift+1 types "!".
    expect(matchesEvent("Mod+Shift+1", ev({ key: "!", code: "Digit1", metaKey: true, shiftKey: true }), true)).toBe(true);
    // A different layout puts K elsewhere: the key says "t", the code says KeyK.
    expect(matchesEvent("Mod+K", ev({ key: "t", code: "KeyK", metaKey: true }), true)).toBe(true);
    expect(matchesEvent("Mod+K", ev({ key: "k", code: "KeyT", metaKey: true }), true)).toBe(false);
  });

  it("matches punctuation by the character it types", () => {
    expect(matchesEvent("Mod+,", ev({ key: ",", code: "Comma", metaKey: true }), true)).toBe(true);
    expect(matchesEvent("Mod+,", ev({ key: ".", code: "Period", metaKey: true }), true)).toBe(false);
  });

  it("never matches an unbound or unreadable binding", () => {
    expect(matchesEvent(null, ev({ code: "KeyK", metaKey: true }), true)).toBe(false);
    expect(matchesEvent("nonsense", ev({ code: "KeyK", metaKey: true }), true)).toBe(false);
  });
});

describe("overrides, in memory", () => {
  it("setBinding replaces the default", () => {
    setBinding("palette", "Mod+P");
    expect(bindingFor("palette")).toBe("Mod+P");
    expect(bindingFor("settings")).toBe("Mod+,");
  });

  it("clearBinding leaves the action with no key", () => {
    clearBinding("palette");
    expect(bindingFor("palette")).toBeNull();
  });

  it("resetBinding brings the default back, whether the action was rebound or cleared", () => {
    setBinding("palette", "Mod+P");
    resetBinding("palette");
    expect(bindingFor("palette")).toBe("Mod+K");
    clearBinding("palette");
    resetBinding("palette");
    expect(bindingFor("palette")).toBe("Mod+K");
  });
});

describe("hints", () => {
  it("shows a default key the way the platform writes it", () => {
    expect(bindingHint("go:content", true)).toBe("⌘2");
    expect(bindingHint("reviewMode", true)).toBe("⇧⌘R");
    expect(bindingHint("go:content", false)).toBe("Ctrl+2");
    expect(bindingHint("reviewMode", false)).toBe("Ctrl+Shift+R");
  });

  it("gives a tooltip one entry per binding, not one per key", () => {
    expect(bindingKbds("reviewMode", false)).toEqual(["Ctrl+Shift+R"]);
    expect(bindingKbds("reviewMode", true)).toEqual(["⇧⌘R"]);
  });

  it("follows a changed binding at once, and shows nothing for an action with none", () => {
    setBinding("newTask", "Mod+Shift+K");
    expect(bindingHint("newTask", true)).toBe("⇧⌘K");
    clearBinding("newTask");
    expect(bindingHint("newTask", true)).toBe("");
    expect(bindingKbds("newTask", true)).toEqual([]);
    resetBinding("newTask");
    expect(bindingKbds("newTask", true)).toEqual(["⌘N"]);
  });
});

it("names no shortcut after a task (F8.1)", () => {
  expect(ACTIONS.map((a) => a.label).join("\n")).not.toMatch(/task/i);
});
