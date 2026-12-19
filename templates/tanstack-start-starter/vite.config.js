import { tanstackStart } from "@tanstack/react-start/plugin/vite";
import viteReact from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [
    // A static site: `npm run build` renders each page to HTML in dist/client/, following the links from /.
    tanstackStart({ prerender: { enabled: true, crawlLinks: true, failOnError: true } }),
    viteReact(),
  ],
});
