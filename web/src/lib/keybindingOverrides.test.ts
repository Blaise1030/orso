// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { bindingFor, bindingHint, clearBinding, resetOverrides, setBinding } from "./keybindings";
import { installToast } from "./toast";
import {
  connectKeybindingOverrides,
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

describe("overrides kept by the daemon (F4.10 to F4.13)", () => {
  /** A daemon whose copy is `saved` (null: none yet); `load` can be held until `release` is called. */
  function daemon(saved: Record<string, string | null> | null, hold = false) {
    let release!: () => void;
    const gate = new Promise<void>((resolve) => (release = resolve));
    return {
      release,
      load: vi.fn(async () => {
        if (hold) await gate;
        return saved;
      }),
      save: vi.fn(async (_overrides: unknown) => ({})),
    };
  }

  /** What the toaster shows: a repeat id replaces in place, `remove` closes. */
  let toasts: { id: string; title: string; description?: string }[];
  let updates: number;
  beforeEach(() => {
    toasts = [];
    updates = 0;
    installToast({
      toasts: { value: toasts },
      add: (t: { id: string; title: string; description?: string }) => {
        toasts.push(t);
        return t;
      },
      update: (id: string, t: { title: string }) => {
        updates++;
        return Object.assign(toasts.find((x) => x.id === id)!, t);
      },
      remove: (id: string) => toasts.splice(0, toasts.length, ...toasts.filter((x) => x.id !== id)),
    } as never);
  });

  it("takes the daemon's overrides over a fresh origin's empty local copy (F4.10)", async () => {
    loadKeybindingOverrides();
    const store = daemon({ newTask: "Mod+Shift+K", chat: null });

    await connectKeybindingOverrides(store);

    expect(bindingFor("newTask")).toBe("Mod+Shift+K");
    expect(bindingFor("chat")).toBeNull();
    // The local copy follows, so the next first paint already has them.
    expect(JSON.parse(localStorage.getItem(KEYBINDINGS_KEY)!)).toEqual({ newTask: "Mod+Shift+K", chat: null });
    // Taking the daemon's copy is not a change to send back.
    expect(store.save).not.toHaveBeenCalled();
  });

  it("replaces the local copy with the daemon's when it has overrides, and ignores what is not valid in them", async () => {
    localStorage.setItem(KEYBINDINGS_KEY, JSON.stringify({ palette: "Alt+K" }));
    loadKeybindingOverrides();
    expect(bindingFor("palette")).toBe("Alt+K");

    await connectKeybindingOverrides(daemon({ newTask: "Mod+Shift+K", chat: "K", bogus: "Mod+L" }));

    expect(bindingFor("palette")).toBe("Mod+K");
    expect(bindingFor("newTask")).toBe("Mod+Shift+K");
    expect(bindingFor("chat")).toBe("Mod+J");
    // What the daemon sent that isn't valid is not kept anywhere, and the local copy follows.
    expect(JSON.parse(localStorage.getItem(KEYBINDINGS_KEY)!)).toEqual({ newTask: "Mod+Shift+K" });
  });

  it("reads an empty daemon copy as 'reset all', not as 'nothing saved'", async () => {
    localStorage.setItem(KEYBINDINGS_KEY, JSON.stringify({ palette: "Alt+K" }));
    loadKeybindingOverrides();
    const store = daemon({});

    await connectKeybindingOverrides(store);

    expect(bindingFor("palette")).toBe("Mod+K");
    expect(JSON.parse(localStorage.getItem(KEYBINDINGS_KEY)!)).toEqual({});
    expect(store.save).not.toHaveBeenCalled();
  });

  it("sends the local overrides up when the daemon has none (F4.12)", async () => {
    localStorage.setItem(KEYBINDINGS_KEY, JSON.stringify({ newTask: "Mod+Shift+K", chat: null }));
    loadKeybindingOverrides();
    const store = daemon(null);

    await connectKeybindingOverrides(store);

    expect(store.save).toHaveBeenCalledTimes(1);
    expect(store.save).toHaveBeenCalledWith({ newTask: "Mod+Shift+K", chat: null });
    expect(bindingFor("newTask")).toBe("Mod+Shift+K");
  });

  it("sends nothing when neither side has overrides", async () => {
    loadKeybindingOverrides();
    const store = daemon(null);
    await connectKeybindingOverrides(store);
    expect(store.save).not.toHaveBeenCalled();
  });

  it("saves each change to the daemon as well as locally", async () => {
    loadKeybindingOverrides();
    const store = daemon(null);
    await connectKeybindingOverrides(store);

    setBinding("newTask", "Mod+Shift+K");
    await vi.waitFor(() => expect(store.save).toHaveBeenCalledWith({ newTask: "Mod+Shift+K" }));
    clearBinding("chat");
    await vi.waitFor(() => expect(store.save).toHaveBeenLastCalledWith({ newTask: "Mod+Shift+K", chat: null }));
    expect(JSON.parse(localStorage.getItem(KEYBINDINGS_KEY)!)).toEqual({ newTask: "Mod+Shift+K", chat: null });
  });

  it("sends saves in the order they were made, so the daemon ends on the last one", async () => {
    loadKeybindingOverrides();
    const order: unknown[] = [];
    let finishFirst!: () => void;
    const store = {
      load: async () => null,
      save: vi.fn(async (o: unknown) => {
        order.push(o);
        if (order.length === 1) await new Promise<void>((resolve) => (finishFirst = resolve));
      }),
    };
    await connectKeybindingOverrides(store);

    setBinding("newTask", "Mod+Shift+K");
    setBinding("chat", "Mod+Shift+J");
    await vi.waitFor(() => expect(store.save).toHaveBeenCalledTimes(1));
    // The second save waits for the first, however slow it is.
    expect(order).toEqual([{ newTask: "Mod+Shift+K" }]);
    finishFirst();
    await vi.waitFor(() => expect(order).toHaveLength(2));
    expect(order[1]).toEqual({ newTask: "Mod+Shift+K", chat: "Mod+Shift+J" });
  });

  it("keeps the local copy when the daemon can't be reached, and says so when a change can't be saved (F4.11)", async () => {
    localStorage.setItem(KEYBINDINGS_KEY, JSON.stringify({ palette: "Alt+K" }));
    loadKeybindingOverrides();
    const store = {
      load: vi.fn(async () => Promise.reject(new Error("offline"))),
      save: vi.fn(async () => Promise.reject(new Error("offline"))),
    };

    await expect(connectKeybindingOverrides(store)).resolves.toBeUndefined();
    expect(bindingFor("palette")).toBe("Alt+K");
    // A failed load is not a save: nothing to tell the designer yet.
    expect(toasts).toEqual([]);

    setBinding("newTask", "Mod+Shift+K");
    await vi.waitFor(() => expect(toasts).toHaveLength(1));
    expect(toasts[0]!.title).toMatch(/couldn.t save keybindings/i);
    expect(bindingFor("newTask")).toBe("Mod+Shift+K");
    expect(JSON.parse(localStorage.getItem(KEYBINDINGS_KEY)!)).toEqual({ palette: "Alt+K", newTask: "Mod+Shift+K" });

    // Failing again replaces the toast rather than stacking another.
    setBinding("chat", "Mod+Shift+J");
    await vi.waitFor(() => expect(updates).toBe(1));
    expect(toasts).toHaveLength(1);
  });

  it("never saves what it holds over a daemon copy it has not read: it reads it first, and keeps it", async () => {
    loadKeybindingOverrides();
    let reachable = false;
    const store = {
      load: vi.fn(async () => {
        if (!reachable) throw new Error("starting up");
        return { chat: "Mod+Shift+L", palette: "Alt+K" } as Record<string, string | null>;
      }),
      save: vi.fn(async (_o: unknown) => undefined),
    };
    await connectKeybindingOverrides(store);

    // The daemon is still unreachable: the change is kept here, and nothing is sent in its place.
    setBinding("newTask", "Mod+Shift+K");
    await vi.waitFor(() => expect(toasts).toHaveLength(1));
    expect(store.save).not.toHaveBeenCalled();

    // Once it answers, the daemon's other overrides are kept next to the change, not replaced by it.
    reachable = true;
    setBinding("projects", "Mod+Shift+P");
    await vi.waitFor(() => expect(store.save).toHaveBeenCalledTimes(1));
    expect(store.save).toHaveBeenCalledWith({
      chat: "Mod+Shift+L",
      palette: "Alt+K",
      newTask: "Mod+Shift+K",
      projects: "Mod+Shift+P",
    });
    expect(bindingFor("chat")).toBe("Mod+Shift+L");
    expect(toasts).toHaveLength(0);
  });

  it("closes the failure toast once a later save goes through", async () => {
    loadKeybindingOverrides();
    let failing = true;
    const store = {
      load: async () => null,
      save: vi.fn(async () => {
        if (failing) throw new Error("disk full");
      }),
    };
    await connectKeybindingOverrides(store);
    setBinding("newTask", "Mod+Shift+K");
    await vi.waitFor(() => expect(toasts).toHaveLength(1));

    failing = false;
    setBinding("chat", "Mod+Shift+J");
    await vi.waitFor(() => expect(toasts).toHaveLength(0));
  });

  it("keeps a change made before the daemon's copy loaded, saves it, and doesn't let the load overwrite it (F4.13)", async () => {
    loadKeybindingOverrides();
    const store = daemon({ newTask: "Mod+Shift+J", chat: "Mod+Shift+L", palette: "Alt+K" }, true);
    const connected = connectKeybindingOverrides(store);

    // The designer rebinds New task while the daemon is still answering.
    setBinding("newTask", "Mod+Shift+K");
    expect(store.save).not.toHaveBeenCalled();
    store.release();
    await connected;

    // Theirs wins for New task; the daemon's other overrides are kept, not wiped by the early save.
    expect(bindingFor("newTask")).toBe("Mod+Shift+K");
    expect(bindingFor("chat")).toBe("Mod+Shift+L");
    expect(bindingFor("palette")).toBe("Alt+K");
    await vi.waitFor(() => expect(store.save).toHaveBeenCalledTimes(1));
    expect(store.save).toHaveBeenCalledWith({ newTask: "Mod+Shift+K", chat: "Mod+Shift+L", palette: "Alt+K" });
  });

  it("takes a key the designer chose before the load from the daemon's action that held it", async () => {
    loadKeybindingOverrides();
    const store = daemon({ chat: "Mod+Shift+K" }, true);
    const connected = connectKeybindingOverrides(store);

    setBinding("newTask", "Mod+Shift+K");
    store.release();
    await connected;

    expect(bindingFor("newTask")).toBe("Mod+Shift+K");
    expect(bindingFor("chat")).toBeNull();
    await vi.waitFor(() => expect(store.save).toHaveBeenCalledWith({ newTask: "Mod+Shift+K", chat: null }));
  });

  it("reports a change made before a load that failed, which it could not save", async () => {
    loadKeybindingOverrides();
    const store = {
      load: () => Promise.reject(new Error("offline")),
      save: vi.fn(async () => undefined),
    };
    const connected = connectKeybindingOverrides(store);
    setBinding("newTask", "Mod+Shift+K");
    await connected;
    await vi.waitFor(() => expect(toasts).toHaveLength(1));
    expect(store.save).not.toHaveBeenCalled();
    expect(bindingFor("newTask")).toBe("Mod+Shift+K");
  });
});
