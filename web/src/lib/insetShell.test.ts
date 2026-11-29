import { describe, expect, it } from "vitest";
import { insetShellClass } from "./insetShell";

describe("insetShellClass", () => {
  it("docks under the menubar with a flat bottom edge", () => {
    const docked = insetShellClass(false);
    expect(docked).toContain("rounded-t-xl");
    expect(docked).toContain("border-b-0");
    expect(docked).toContain("border-default");
    expect(docked).not.toContain("rounded-xl");
  });

  it("floats as a full card", () => {
    expect(insetShellClass(true)).toContain("rounded-xl");
    expect(insetShellClass(true)).not.toContain("border-b-0");
  });

  it("rounds the top when the menubar is hidden", () => {
    expect(insetShellClass(false, { flushTop: true })).toContain("rounded-xl");
    expect(insetShellClass(false, { flushTop: true })).not.toContain("border-b-0");
    expect(insetShellClass(true, { flushTop: true })).toContain("rounded-xl");
  });
});