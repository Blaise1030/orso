import { defineConfig } from "@playwright/test";

/** The product-demo video of the conflict demo (conflict-demo.spec.ts). Not part of `just e2e`. */
export default defineConfig({
  testDir: ".",
  testMatch: "conflict-demo.spec.ts",
  timeout: 30 * 60_000,
  workers: 1,
  reporter: "list",
  use: { headless: true },
});
