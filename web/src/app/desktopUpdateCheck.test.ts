// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  detectMacArch,
  dmgUrl,
  downloadUrlForArch,
} from "./desktopUpdateCheck";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("detectMacArch / dmgUrl", () => {
  function root(arch?: string): HTMLElement {
    const el = document.createElement("html");
    if (arch) el.dataset.desktopArch = arch;
    return el;
  }

  it("uses the hardware arch the desktop shell marks, not the user agent", () => {
    // WKWebView's UA says Intel on Apple Silicon too; the shell's marker is what counts.
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)" });
    expect(detectMacArch(root("aarch64"))).toBe("aarch64-apple-darwin");
    expect(detectMacArch(root("x86_64"))).toBe("x86_64-apple-darwin");
  });

  it("returns null without a marker so the prompt links the releases page", () => {
    expect(detectMacArch(root())).toBeNull();
    expect(detectMacArch(root("riscv"))).toBeNull();
    expect(downloadUrlForArch(null)).toBe("https://github.com/Blaise1030/orso/releases/latest");
  });

  it("builds the DMG asset URL", () => {
    expect(dmgUrl("aarch64-apple-darwin")).toContain("orso-aarch64-apple-darwin.dmg");
  });
});

describe("downloadUrlForArch", () => {
  // The desktop shell (wails/daemon.go) marks <html data-desktop-arch>; the release
  // publishes one DMG per chip under these names.
  it.each([
    ["aarch64", "orso-aarch64-apple-darwin.dmg"],
    ["x86_64", "orso-x86_64-apple-darwin.dmg"],
  ])("links the %s Mac's DMG from the shell's marker", (marker, dmg) => {
    document.documentElement.dataset.desktopArch = marker;
    try {
      expect(downloadUrlForArch(detectMacArch())).toBe(
        `https://github.com/Blaise1030/orso/releases/latest/download/${dmg}`,
      );
    } finally {
      delete document.documentElement.dataset.desktopArch;
    }
  });
});
