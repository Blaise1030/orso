import { defineConfig } from "@playwright/test";

/** Scratch config for onboarding-demo.spec.ts: a visible browser window, so the user can type. */
export default defineConfig({
  testDir: ".",
  testMatch: "onboarding-demo.spec.ts",
  workers: 1,
  reporter: "list",
  use: { headless: false },
});
