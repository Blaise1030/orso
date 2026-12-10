// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";

type Features = typeof import("./features");
let f: Features;

/** A fresh module per test: no connection or state carries over from the one before. */
beforeEach(async () => {
  localStorage.clear();
  vi.resetModules();
  f = await import("./features");
});

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((r) => (resolve = r));
  return { promise, resolve };
}

describe("experimental features", () => {
  it("are off until turned on", () => {
    expect(f.isFeatureOn("plugins")).toBe(false);
  });

  it("turn on and off, kept locally and sent to the daemon", async () => {
    const save = vi.fn(async () => undefined);
    await f.connectFeatures({ load: async () => [], save });

    f.setFeature("plugins", true);
    expect(f.isFeatureOn("plugins")).toBe(true);
    expect(JSON.parse(localStorage.getItem(f.FEATURES_KEY)!)).toEqual(["plugins"]);
    await vi.waitFor(() => expect(save).toHaveBeenLastCalledWith(["plugins"]));

    f.setFeature("plugins", false);
    expect(f.isFeatureOn("plugins")).toBe(false);
    await vi.waitFor(() => expect(save).toHaveBeenLastCalledWith([]));
  });

  it("take the daemon's copy on connect, dropping ids the app doesn't know", async () => {
    await f.connectFeatures({ load: async () => ["plugins", "teleport"], save: vi.fn(async () => undefined) });
    expect(f.isFeatureOn("plugins")).toBe(true);
    expect(JSON.parse(localStorage.getItem(f.FEATURES_KEY)!)).toEqual(["plugins"]);
  });

  it("keep the local copy when the daemon can't be read", async () => {
    f.setFeature("plugins", true);
    await f.connectFeatures({ load: async () => Promise.reject(new Error("offline")), save: vi.fn(async () => undefined) });
    expect(f.isFeatureOn("plugins")).toBe(true);
  });

  it("keep a switch flipped before the daemon answers, and save it", async () => {
    const load = deferred<string[]>();
    const save = vi.fn(async () => undefined);
    const connected = f.connectFeatures({ load: () => load.promise, save });

    f.setFeature("plugins", true);
    load.resolve([]);
    await connected;

    expect(f.isFeatureOn("plugins")).toBe(true);
    await vi.waitFor(() => expect(save).toHaveBeenLastCalledWith(["plugins"]));
  });

  it("send saves one after another, so the last choice is the one kept", async () => {
    const first = deferred<void>();
    const save = vi.fn().mockReturnValueOnce(first.promise).mockResolvedValue(undefined);
    await f.connectFeatures({ load: async () => [], save });

    f.setFeature("plugins", true);
    f.setFeature("plugins", false);
    await vi.waitFor(() => expect(save).toHaveBeenCalledTimes(1));
    await new Promise((r) => setTimeout(r, 0));
    expect(save).toHaveBeenCalledTimes(1);

    first.resolve();
    await vi.waitFor(() => expect(save).toHaveBeenCalledTimes(2));
    expect(save).toHaveBeenLastCalledWith([]);
  });

  it("start from the local copy before the daemon answers", async () => {
    localStorage.setItem(f.FEATURES_KEY, JSON.stringify(["plugins"]));
    vi.resetModules();
    const fresh = await import("./features");
    expect(fresh.isFeatureOn("plugins")).toBe(true);
  });

  it("read a corrupt local copy as nothing turned on", async () => {
    localStorage.setItem(f.FEATURES_KEY, "{not json");
    vi.resetModules();
    const fresh = await import("./features");
    expect(fresh.isFeatureOn("plugins")).toBe(false);
  });
});
