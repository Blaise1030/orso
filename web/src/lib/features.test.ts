// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { connectFeatures, FEATURES_KEY, isFeatureOn, setFeature } from "./features";

afterEach(() => {
  setFeature("plugins", false);
  localStorage.clear();
});

describe("experimental features", () => {
  it("are off until turned on", () => {
    expect(isFeatureOn("plugins")).toBe(false);
  });

  it("turn on and off, kept locally and sent to the daemon", async () => {
    const save = vi.fn(async () => undefined);
    await connectFeatures({ load: async () => [], save });

    setFeature("plugins", true);
    expect(isFeatureOn("plugins")).toBe(true);
    expect(JSON.parse(localStorage.getItem(FEATURES_KEY)!)).toEqual(["plugins"]);
    expect(save).toHaveBeenLastCalledWith(["plugins"]);

    setFeature("plugins", false);
    expect(isFeatureOn("plugins")).toBe(false);
    expect(save).toHaveBeenLastCalledWith([]);
  });

  it("take the daemon's copy on connect, dropping ids the app doesn't know", async () => {
    await connectFeatures({ load: async () => ["plugins", "teleport"], save: vi.fn(async () => undefined) });
    expect(isFeatureOn("plugins")).toBe(true);
    expect(JSON.parse(localStorage.getItem(FEATURES_KEY)!)).toEqual(["plugins"]);
  });

  it("keep the local copy when the daemon can't be read", async () => {
    setFeature("plugins", true);
    await connectFeatures({ load: async () => Promise.reject(new Error("offline")), save: vi.fn(async () => undefined) });
    expect(isFeatureOn("plugins")).toBe(true);
  });

  it("start from the local copy before the daemon answers", async () => {
    localStorage.setItem(FEATURES_KEY, JSON.stringify(["plugins"]));
    vi.resetModules();
    const fresh = await import("./features");
    expect(fresh.isFeatureOn("plugins")).toBe(true);
    fresh.setFeature("plugins", false);
  });

  it("read a corrupt local copy as nothing turned on", async () => {
    localStorage.setItem(FEATURES_KEY, "{not json");
    vi.resetModules();
    const fresh = await import("./features");
    expect(fresh.isFeatureOn("plugins")).toBe(false);
  });
});
