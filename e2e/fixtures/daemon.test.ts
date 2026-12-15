import { afterEach, describe, expect, it, vi } from "vitest";

import { orsoBin } from "./daemon";

describe("orsoBin", () => {
  afterEach(() => vi.unstubAllEnvs());

  it("runs the Go binary `just build` writes when ORSO_BIN is unset or empty", () => {
    vi.stubEnv("ORSO_BIN", undefined);
    expect(orsoBin("/repo")).toBe("/repo/target/go/orso");
    vi.stubEnv("ORSO_BIN", "");
    expect(orsoBin("/repo")).toBe("/repo/target/go/orso");
  });

  it("takes ORSO_BIN from the repo root, or as an absolute path", () => {
    vi.stubEnv("ORSO_BIN", "target/release/orso");
    expect(orsoBin("/repo")).toBe("/repo/target/release/orso");
    expect(orsoBin("/repo", "/opt/orso")).toBe("/opt/orso");
  });
});
