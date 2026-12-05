// @vitest-environment happy-dom
import { beforeEach, describe, expect, it } from "vitest";
import { favoriteKey, loadModelFavorites, saveModelFavorites, toggleModelFavorite } from "./modelFavorites";

beforeEach(() => localStorage.clear());

describe("modelFavorites", () => {
  it("round-trips favorites through localStorage", () => {
    saveModelFavorites(["cursor:default", "claude:sonnet"]);
    expect([...loadModelFavorites()]).toEqual(["cursor:default", "claude:sonnet"]);
  });

  it("toggles a favorite on and off", () => {
    const key = favoriteKey("opencode", "qwen/coder");
    let favs = loadModelFavorites();
    favs = toggleModelFavorite(favs, key);
    expect(favs.has(key)).toBe(true);
    favs = toggleModelFavorite(favs, key);
    expect(favs.has(key)).toBe(false);
    expect(loadModelFavorites().has(key)).toBe(false);
  });
});