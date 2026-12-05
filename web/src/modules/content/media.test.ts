import { describe, expect, it } from "vitest";

import { mediaAssetPath } from "./media";

const media = { input: "public/uploads", output: "/uploads" };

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
    expect(mediaAssetPath({ input: "public", output: "" }, "/a.png")).toBe("public/a.png");
    const cdn = { input: "public/img", output: "https://cdn.example.com/img" };
    expect(mediaAssetPath(cdn, "https://cdn.example.com/img/a.png")).toBe("public/img/a.png");
    expect(mediaAssetPath(cdn, "https://cdn.example.com/other/a.png")).toBeNull();
  });
});
