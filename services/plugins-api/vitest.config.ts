import { cloudflareTest } from "@cloudflare/vitest-pool-workers";
import { defineConfig } from "vitest/config";

// Installed @cloudflare/vitest-pool-workers 0.23 replaces defineWorkersConfig
// with the cloudflareTest() Vite plugin.
export default defineConfig({
  plugins: [cloudflareTest({ wrangler: { configPath: "./wrangler.test.toml" } })],
  test: {
    include: ["test/**/*.test.ts"],
    globalSetup: ["./test/global-setup.ts"],
  },
});
