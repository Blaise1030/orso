import { describe, expect, it } from "vitest";
import { demoStart } from "./entry";

describe("demoStart", () => {
  it("opens a blog post in Content, previewing the post", () => {
    expect(demoStart("/blog/welcome/")).toEqual({ route: "/p/demo/content/blog/welcome", previewPath: "/blog/welcome/" });
  });
  it("opens a help article in its collection", () => {
    expect(demoStart("/help/getting-started/").route).toBe("/p/demo/content/helpDocs/getting-started");
  });
  it("opens the collection from an index page", () => {
    expect(demoStart("/blog/").route).toBe("/p/demo/content/blog");
  });
  it("keeps the language prefix for the preview only", () => {
    expect(demoStart("/zh/blog/welcome/")).toEqual({ route: "/p/demo/content/blog/welcome", previewPath: "/zh/blog/welcome/" });
  });
  it("previews any other page, and the home page by default", () => {
    expect(demoStart("/privacy/").route).toBe("/p/demo/preview");
    expect(demoStart("/blog/categories/news/").route).toBe("/p/demo/preview");
    expect(demoStart(null)).toEqual({ route: "/p/demo/preview", previewPath: "/" });
  });
  it("ignores anything that is not a site path", () => {
    expect(demoStart("//evil.example/x").previewPath).toBe("/");
    expect(demoStart("https://evil.example/").previewPath).toBe("/");
  });
  it("ignores paths a URL parser reads as another origin", () => {
    // `new URL("/\\evil.example", origin)` is https://evil.example/, and a tab or newline is dropped before parsing.
    expect(demoStart("/\\evil.example/x").previewPath).toBe("/");
    expect(demoStart("/\t/evil.example/x").previewPath).toBe("/");
    expect(demoStart("/\n/evil.example/x").previewPath).toBe("/");
  });
});
