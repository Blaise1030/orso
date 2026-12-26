import { defineConfig } from "@playwright/test";

/**
 * Retakes the help docs' screenshots from a staged local site.
 *
 *   just help-shots                    # all of them
 *   just help-shots content.spec.ts    # one group
 *
 * Not part of `just e2e`: it writes into site/src/assets/helpDocs. The groups are independent, each
 * on its own daemon, so they run side by side.
 */
export default defineConfig({
  testDir: ".",
  timeout: 5 * 60_000,
  expect: { timeout: 30_000 },
  fullyParallel: true,
  workers: 4,
  reporter: "list",
  use: { headless: true, actionTimeout: 8_000 },
});
