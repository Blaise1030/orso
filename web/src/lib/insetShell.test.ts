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

  it("floats as a full card when not flush", () => {
    expect(insetShellClass(true)).toContain("rounded-xl");
    expect(insetShellClass(true)).toContain("border-b-0");
  });

  it("rounds the top when the menubar is hidden", () => {
    expect(insetShellClass(false, { flushTop: true })).toContain("rounded-xl");
    expect(insetShellClass(false, { flushTop: true })).not.toContain("border-b-0");
    expect(insetShellClass(true, { flushTop: true })).toContain("rounded-t-xl");
    expect(insetShellClass(true, { flushTop: true })).toContain("rounded-b-none");
    expect(insetShellClass(true, { flushTop: true })).toContain("border-b-0");
  });

  it("omits the inset ring on a light frame", () => {
    const light = insetShellClass(false, { flushTop: true, light: true });
    expect(light).toContain("border-default");
    expect(light).not.toContain("ring-inset");
    expect(light).not.toContain("shadow-sm");
  });
});