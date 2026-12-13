import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "specs",
  // One e2e run per machine at a time (fixtures/e2eLock.ts; ORSO_E2E_LOCK=off skips it).
  globalSetup: "./globalSetup.ts",
  timeout: 180_000,
  expect: { timeout: 60_000 },
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  use: {
    headless: true,
    // A click or fill on an element that never appears fails here, not at the test timeout.
    actionTimeout: 30_000,
    trace: "on-first-retry",
  },
});
