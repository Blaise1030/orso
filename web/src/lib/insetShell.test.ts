import { describe, expect, it } from "vitest";
import { insetShellClass } from "./insetShell";

describe("insetShellClass", () => {
  it("docks under the menubar with a framed card", () => {
    const docked = insetShellClass(false);
    expect(docked).toContain("rounded-t-xl");
    expect(docked).toContain("border");
    expect(docked).toContain("border-accented");
    expect(docked).not.toContain("rounded-xl");
  });

  it("floats as a full card", () => {
    expect(insetShellClass(true)).toContain("rounded-xl");
    expect(insetShellClass(true)).toContain("border");
  });

  it("rounds every corner when flush with the shell top", () => {
    expect(insetShellClass(false, { flushTop: true })).toContain("rounded-xl");
    expect(insetShellClass(false, { flushTop: true })).toContain("border");
    expect(insetShellClass(true, { flushTop: true })).toContain("rounded-xl");
  });
});