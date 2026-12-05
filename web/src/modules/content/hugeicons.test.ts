import { describe, expect, it } from "vitest";
import set from "@iconify-json/hugeicons/icons.json";
import { hugeicon, navIcon } from "./hugeicons";

const known = new Set([...Object.keys(set.icons), ...Object.keys(set.aliases ?? {})]);

describe("hugeicon", () => {
  it("maps a PascalCase Hugeicons name to its i-hugeicons-* class", () => {
    expect(hugeicon("News01", known)).toBe("i-hugeicons-news-01");
    expect(hugeicon("Image01", known)).toBe("i-hugeicons-image-01");
    expect(hugeicon("Newspaper", known)).toBe("i-hugeicons-newspaper");
    expect(hugeicon("ArrowDown01", known)).toBe("i-hugeicons-arrow-down-01");
    expect(hugeicon("AiImage01", known)).toBe("i-hugeicons-ai-image-01");
  });

  it("reads names whose digits and letters run together", () => {
    expect(hugeicon("3dPrinter", known)).toBe("i-hugeicons-3d-printer");
    expect(hugeicon("4k", known)).toBe("i-hugeicons-4k");
    expect(hugeicon("SortingAZ01", known)).toBe("i-hugeicons-sorting-a-z-01");
    expect(hugeicon("TShirt", known)).toBe("i-hugeicons-t-shirt");
    expect(hugeicon("Clock1", known)).toBe("i-hugeicons-clock1");
  });

  it("accepts the React export name and the kebab name too", () => {
    expect(hugeicon("News01Icon", known)).toBe("i-hugeicons-news-01");
    expect(hugeicon("news-01", known)).toBe("i-hugeicons-news-01");
  });

  it("is null for a name Hugeicons does not have, or none", () => {
    expect(hugeicon("NotAnIconAtAll", known)).toBeNull();
    expect(hugeicon("", known)).toBeNull();
    expect(hugeicon(undefined, known)).toBeNull();
  });
});

describe("navIcon", () => {
  it("uses the configured icon when known, else the default for the entry type", () => {
    expect(navIcon({ name: "n", type: "collection", icon: "News01" }, known)).toBe("i-hugeicons-news-01");
    expect(navIcon({ name: "n", type: "collection", icon: "Nope" }, known)).toBe("i-hugeicons-folder-01");
    expect(navIcon({ name: "n", type: "collection" }, known)).toBe("i-hugeicons-folder-01");
    expect(navIcon({ name: "n", type: "file", icon: "Nope" }, known)).toBe("i-hugeicons-file-01");
    expect(navIcon({ name: "n", type: "group", icon: "Image01" }, known)).toBe("i-hugeicons-image-01");
    expect(navIcon({ name: "n", type: "group" }, known)).toBeUndefined();
  });

  it("uses the default until the icon set has loaded", () => {
    expect(navIcon({ name: "n", type: "collection", icon: "News01" }, null)).toBe("i-hugeicons-folder-01");
  });
});
