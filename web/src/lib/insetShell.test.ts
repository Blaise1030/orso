import { describe, expect, it } from "vitest";
import { insetShellClass } from "./insetShell";

describe("insetShellClass", () => {
  it("docks with side rails and a rounded top", () => {
    const docked = insetShellClass(false);
    expect(docked).toContain("bg-background");
    expect(docked).toContain("rounded-t-xl");
    expect(docked).toContain("rounded-b-none");
    expect(docked).toContain("border-x");
    expect(docked).toContain("border-t-0");
    expect(docked).toContain("border-b-0");
    expect(docked).toContain("border-default");
    expect(docked).not.toContain("rounded-xl");
  });

  it("floats as a full card", () => {
    expect(insetShellClass(true)).toContain("rounded-xl");
    expect(insetShellClass(true)).toContain("border-b-0");
    expect(insetShellClass(true)).toContain("border-t-0");
  });

  it("meets the shell header and bottom chrome flush", () => {
    expect(insetShellClass(false, { flushTop: true })).toContain("rounded-t-none");
    expect(insetShellClass(false, { flushTop: true })).toContain("rounded-b-xl");
    expect(insetShellClass(false, { flushTop: true })).not.toContain("shadow-sm");

    expect(insetShellClass(true, { flushTop: true })).toContain("rounded-t-none");
    expect(insetShellClass(true, { flushTop: true })).toContain("rounded-b-none");
  });
});