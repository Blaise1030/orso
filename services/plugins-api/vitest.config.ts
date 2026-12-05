import { cloudflareTest } from "@cloudflare/vitest-pool-workers";
import { defineConfig } from "vitest/config";
import { testSignedModule } from "./test/test-build-dir.ts";

// Installed @cloudflare/vitest-pool-workers 0.23 replaces defineWorkersConfig
// with the cloudflareTest() Vite plugin.
export default defineConfig({
  plugins: [cloudflareTest({ wrangler: { configPath: "./wrangler.test.toml" } })],
  resolve: {
    // src/index.ts imports ./generated/signed.ts; tests serve the fixture build from a temp dir
    // instead (see test/test-build-dir.ts). worker.test.ts fails if this alias stops applying.
    alias: [{ find: /^(?:\.\.?\/)+(?:src\/)?generated\/signed\.ts$/, replacement: testSignedModule }],
  },
  test: {
    include: ["test/**/*.test.ts"],
    globalSetup: ["./test/global-setup.ts"],
  },
});
