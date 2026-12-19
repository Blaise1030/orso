// A static site: `npm run build` writes it to .output/public. Pages end in a slash (/posts/hello-orso/).
export default defineNuxtConfig({
  srcDir: "src",
  modules: ["@nuxt/content"],
  css: ["~/assets/main.css"],
  // Node's built-in SQLite, so installing needs no native module (better-sqlite3).
  content: { experimental: { sqliteConnector: "native" } },
  compatibilityDate: "2026-12-01",
});
