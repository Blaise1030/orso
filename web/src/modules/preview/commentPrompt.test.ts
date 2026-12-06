import { describe, expect, it } from "vitest";
import { commentPrompt } from "./commentPrompt";

const element = {
  label: "h1.title",
  tag: '<h1 class="title">',
  selector: "body > main > h1",
  text: "Pricing",
  file: "src/pages/pricing.astro",
  loc: "4:3",
};

describe("F1.4: the first message of a comment's chat", () => {
  it("holds the note, the page path, the frame, and the element's label, selector, file and line", () => {
    const text = commentPrompt({
      note: "make this bigger",
      path: "/pricing",
      device: "tablet",
      element,
      screenshot: "/tmp/orso/shots/h1.png",
    });

    expect(text).toBe(
      [
        "make this bigger",
        "",
        "This is a comment left on the preview canvas.",
        "Page: /pricing",
        "Frame: Tablet",
        "Element: h1.title",
        "Selector: body > main > h1",
        "Source: src/pages/pricing.astro:4:3",
        "Screenshot of the element: /tmp/orso/shots/h1.png",
      ].join("\n"),
    );
  });

  it("leaves out the source and the screenshot when they aren't known", () => {
    const text = commentPrompt({
      note: "tighten the spacing",
      path: "/",
      device: "desktop",
      element: { label: "body", tag: "<body>", selector: "body", text: "" },
    });

    expect(text).toContain("Frame: Desktop");
    expect(text).toContain("Selector: body");
    expect(text).not.toContain("Source:");
    expect(text).not.toContain("Screenshot");
  });

  it("gives the file without a line when only the file is known, and escapes spaces in the screenshot path", () => {
    const text = commentPrompt({
      note: "x",
      path: "/",
      device: "mobile",
      element: { ...element, loc: undefined },
      screenshot: "/Users/me/My Shots/h1.png",
    });

    expect(text).toContain("Source: src/pages/pricing.astro\n");
    expect(text).toContain("Screenshot of the element: /Users/me/My\\ Shots/h1.png");
  });
});
