import { defineConfig } from "@playwright/test";

/**
 * Captures the landing page's screenshots, slideshows and clips from a staged local demo.
 *
 *   just landing-shots                      # both schemes
 *   SCHEMES=dark just landing-shots         # one scheme
 *   ONLY=task-new,hero-workspace just landing-shots
 *
 * Not part of `just e2e`: it installs the site's dependencies, records video and writes into
 * site/src/assets/app and site/public/app.
 */
export default defineConfig({
  testDir: ".",
  testMatch: "capture.spec.ts",
  timeout: 20 * 60_000,
  expect: { timeout: 60_000 },
  workers: 1,
  reporter: "list",
  use: { headless: true },
});
