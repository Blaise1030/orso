import { describe, expect, it } from "vitest";

import { libraryForField, mediaAssetPath, mediaLibraries } from "./media";

const media = { name: "default", input: "public/uploads", output: "/uploads" };
const libraries = [
  { name: "images", input: "public/images", output: "/images" },
  { name: "docs", input: "public/docs", output: "/docs" },
];

describe("mediaAssetPath", () => {
  it("maps a stored media URL back to the file in the media folder", () => {
    expect(mediaAssetPath(media, "/uploads/team.png")).toBe("public/uploads/team.png");
    expect(mediaAssetPath(media, "/uploads/a%20b.png")).toBe("public/uploads/a b.png");
    expect(mediaAssetPath(media, "/uploads/My Photo.png")).toBe("public/uploads/My Photo.png");
    expect(mediaAssetPath(media, "/uploads/nested/x.png?v=2")).toBe("public/uploads/nested/x.png");
  });

  it("leaves links outside the media URL alone", () => {
    for (const src of ["/uploadsx/a.png", "/uploads", "/uploads/", "/other.png", "../../assets/a.png", "blob:abc", "", "/uploads/../secret.png", "/uploads/100%.png"]) {
      expect(mediaAssetPath(media, src)).toBeNull();
    }
    expect(mediaAssetPath(null, "/uploads/team.png")).toBeNull();
    expect(mediaAssetPath(undefined, "/uploads/team.png")).toBeNull();
  });

  it("handles a site-root output and a full URL output", () => {
    expect(mediaAssetPath({ name: "default", input: "public", output: "" }, "/a.png")).toBe("public/a.png");
    const cdn = { name: "cdn", input: "public/img", output: "https://cdn.example.com/img" };
    expect(mediaAssetPath(cdn, "https://cdn.example.com/img/a.png")).toBe("public/img/a.png");
    expect(mediaAssetPath(cdn, "https://cdn.example.com/other/a.png")).toBeNull();
  });

  it("resolves a URL against any of several libraries", () => {
    expect(mediaAssetPath(libraries, "/docs/a.pdf")).toBe("public/docs/a.pdf");
    expect(mediaAssetPath(libraries, "/images/a.png")).toBe("public/images/a.png");
  });

  it("prefers the longest output prefix when libraries overlap", () => {
    const overlapping = [
      { name: "short", input: "public/up", output: "/up" },
      { name: "full", input: "public/uploads", output: "/uploads" },
    ];
    expect(mediaAssetPath(overlapping, "/uploads/a.png")).toBe("public/uploads/a.png");
  });
});

describe("libraryForField", () => {
  it("picks the first library by default, a named one, or none when false", () => {
    expect(libraryForField(libraries, undefined)?.name).toBe("images");
    expect(libraryForField(libraries, "docs")?.name).toBe("docs");
    expect(libraryForField(libraries, false)).toBeNull();
    expect(libraryForField(libraries, "missing")).toBeNull();
    expect(mediaLibraries(media)[0]?.name).toBe("default");
  });
});
