import { defineConfig } from "@playwright/test";

/** Scratch config for try-demo.spec.ts: records the /try demo against the site's dev server. */
export default defineConfig({
  testDir: ".",
  testMatch: "try-demo.spec.ts",
  workers: 1,
  reporter: "list",
});
