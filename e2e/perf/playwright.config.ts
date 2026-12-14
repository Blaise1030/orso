import { defineConfig } from "@playwright/test";

/**
 * The INP benchmark: `just inp`. Not part of `just e2e`; it writes docs/perf/<date>-inp.md.
 */
export default defineConfig({
  testDir: ".",
  testMatch: "inp.spec.ts",
  globalSetup: "../globalSetup.ts",
  timeout: 10 * 60_000,
  expect: { timeout: 60_000 },
  workers: 1,
  reporter: "list",
  use: { headless: true, actionTimeout: 30_000 },
});
