import { afterEach, describe, expect, it, vi } from "vitest";

import { orsoBin } from "./daemon";

describe("orsoBin", () => {
  afterEach(() => vi.unstubAllEnvs());

  it("runs the debug build when ORSO_BIN is unset", () => {
    vi.stubEnv("ORSO_BIN", "");
    expect(orsoBin("/repo")).toBe("/repo/target/debug/orso");
  });

  it("takes ORSO_BIN from the repo root, or as an absolute path", () => {
    vi.stubEnv("ORSO_BIN", "target/release/orso");
    expect(orsoBin("/repo")).toBe("/repo/target/release/orso");
    expect(orsoBin("/repo", "/opt/orso")).toBe("/opt/orso");
  });
});
