import { describe, expect, it } from "vitest";
import { insetShellClass } from "./insetShell";

describe("insetShellClass", () => {
  it("is flush: no frame and no fill of its own, whatever the layout", () => {
    for (const cls of [insetShellClass(false), insetShellClass(true), insetShellClass(false, { flushTop: true, light: true })]) {
      expect(cls).not.toMatch(/\bbg-/);
      expect(cls).not.toMatch(/\bborder\b|rounded/);
    }
  });

  it("keeps the caller's extra classes", () => {
    expect(insetShellClass(false, "min-h-0")).toContain("min-h-0");
    expect(insetShellClass(false, { extra: "min-h-0" })).toContain("min-h-0");
  });
});
