import { defineConfig } from "@playwright/test";

/** The product-demo video of the whole journey (journey.spec.ts). Not part of `just e2e`. */
export default defineConfig({
  testDir: ".",
  testMatch: "journey.spec.ts",
  timeout: 30 * 60_000,
  workers: 1,
  reporter: "list",
  use: { headless: true },
});
