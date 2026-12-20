import path from "node:path";
import { defineConfig } from "vitest/config";
import vue from "@vitejs/plugin-vue";
import ui from "@nuxt/ui/vite";
import { VitePWA } from "vite-plugin-pwa";
import { pwaOptions } from "./pwa.config.ts";

// Set both to run a second copy next to `just dev`; the desktop shell reads
// ORSO_DAEMON_PORT too, to start its daemon where this proxies.
const daemonPort = process.env.ORSO_DAEMON_PORT ?? "7800";
const uiPort = Number(process.env.ORSO_VITE_PORT ?? 5173);

const sharedUi = path.resolve(import.meta.dirname, "../packages/ui/src/index.ts");
const nuxtUiComponents = path.resolve(import.meta.dirname, "node_modules/@nuxt/ui/dist/runtime/components");

// `vite build --mode demo` builds the marketing site's embedded demo (demo.html, src/demo/) instead of the app.
export default defineConfig(({ mode }) => ({
  // Served by the site under /app-demo/.
  base: mode === "demo" ? "/app-demo/" : undefined,
  plugins: [
    vue(),
    // Nuxt UI registers Tailwind's Vite plugin itself, so `@tailwindcss/vite` is not added here.
    ui({
      // The app owns light/dark (`lib/theme.ts` + the inline script in index.html).
      colorMode: false,
      // Components are imported explicitly; nothing is auto-imported.
      autoImport: false,
      components: false,
      ui: {
        colors: { primary: "neutral", neutral: "neutral" },
        // Splitter panels are flex rows; make each panel's content fill it, as the old shadcn
        // resizable panels did, so views that measure their own size (the preview fit) see the
        // real panel width instead of their content's.
        splitter: { slots: { panel: "flex *:min-w-0 *:flex-1" } },
        // No divider under a modal's header: the body follows it directly. The footer is shaded,
        // with its own top border, so its actions read apart; it inherits the dialog's rounded
        // corners (none when fullscreen).
        modal: {
          slots: {
            content: "divide-y-0",
            body: "pt-1 sm:pt-1", // just room for a focused field's ring; the body scrolls, so it clips
            footer: "border-t border-default bg-muted rounded-b-[inherit]",
          },
        },
        // Side sheets: no background, border, ring, shadow or dividers; the form sits on the overlay,
        // which is the page background behind the sheet (28rem, its max-w-md) fading out to the left.
        slideover: {
          slots: {
            overlay: "bg-[linear-gradient(to_left,color-mix(in_oklab,var(--ui-bg)_75%,transparent)_28rem,transparent)] backdrop-blur-sm",
            content: "divide-y-0 ring-0 sm:ring-0 shadow-none sm:shadow-none bg-transparent",
          },
        },
        // Menus are frosted glass: the page shows through, blurred.
        dropdownMenu: { slots: { content: "bg-default/80 backdrop-blur-xl" } },
        contextMenu: { slots: { content: "bg-default/80 backdrop-blur-xl" } },
        // Single-line fields are pills like the buttons; a textarea keeps a soft corner so lines fit.
        input: { slots: { base: "rounded-full" } },
        inputNumber: { slots: { base: "rounded-full" } },
        inputMenu: { slots: { base: "rounded-full", content: "bg-default/80 backdrop-blur-xl" } },
        inputTags: { slots: { base: "rounded-full" } },
        select: { slots: { base: "rounded-full", content: "bg-default/80 backdrop-blur-xl" } },
        selectMenu: { slots: { base: "rounded-full", content: "bg-default/80 backdrop-blur-xl" } },
        textarea: { slots: { base: "rounded-xl" } },
        button: {
          // Every button is a pill; pressing scales it down a touch, so a click is felt at once.
          slots: { base: "rounded-full transition-[color,background-color,border-color,box-shadow,scale] duration-150 ease-out active:scale-[0.97] motion-reduce:active:scale-100 disabled:active:scale-100 aria-disabled:active:scale-100" },
          // Secondary (neutral subtle) buttons are white like outline ones; grey `soft` stays for
          // selected states.
          compoundVariants: [
            // 3% of a small icon button is under a pixel: icon-only buttons press deeper to be felt.
            { square: true, class: "active:scale-[0.9]" },
            {
              color: "neutral",
              variant: "subtle",
              class: "bg-default hover:bg-elevated active:bg-elevated disabled:bg-default aria-disabled:bg-default",
            },
          ],
        },
        // Neutral pill tabs: a flat active tab on the grey track (Nuxt UI's default paints it inverted/black).
        tabs: {
          compoundVariants: [
            {
              color: "neutral",
              variant: "pill",
              class: {
                indicator: "bg-default ring ring-default",
                trigger: [
                  "data-[state=active]:text-highlighted outline-primary/25",
                  // Used when the list has no measured indicator: the active tab paints its own.
                  "in-[[data-slot=list]:not(:has([data-slot=indicator]))]:data-[state=active]:before:bg-default",
                ],
              },
            },
          ],
        },
        // The app's icon set is Hugeicons; swap Nuxt UI's built-in Lucide defaults to match.
        icons: {
          arrowDown: "i-hugeicons-arrow-down-02",
          arrowLeft: "i-hugeicons-arrow-left-02",
          arrowRight: "i-hugeicons-arrow-right-02",
          arrowUp: "i-hugeicons-arrow-up-02",
          caution: "i-hugeicons-alert-circle",
          check: "i-hugeicons-tick-02",
          chevronDoubleLeft: "i-hugeicons-arrow-left-double",
          chevronDoubleRight: "i-hugeicons-arrow-right-double",
          chevronDown: "i-hugeicons-arrow-down-01",
          chevronLeft: "i-hugeicons-arrow-left-01",
          chevronRight: "i-hugeicons-arrow-right-01",
          chevronUp: "i-hugeicons-arrow-up-01",
          close: "i-hugeicons-cancel-01",
          copy: "i-hugeicons-copy-01",
          copyCheck: "i-hugeicons-tick-double-02",
          dark: "i-hugeicons-moon-02",
          drag: "i-hugeicons-drag-drop-vertical",
          ellipsis: "i-hugeicons-more-horizontal",
          error: "i-hugeicons-cancel-circle",
          external: "i-hugeicons-arrow-up-right-01",
          eye: "i-hugeicons-view",
          eyeOff: "i-hugeicons-view-off",
          file: "i-hugeicons-file-01",
          folder: "i-hugeicons-folder-01",
          folderOpen: "i-hugeicons-folder-open",
          hash: "i-hugeicons-hashtag",
          info: "i-hugeicons-information-circle",
          light: "i-hugeicons-sun-03",
          loading: "i-hugeicons-loading-03",
          menu: "i-hugeicons-menu-01",
          minus: "i-hugeicons-minus-sign",
          panelClose: "i-hugeicons-sidebar-left-01",
          panelOpen: "i-hugeicons-sidebar-left",
          plus: "i-hugeicons-plus-sign",
          reload: "i-hugeicons-arrow-turn-backward",
          search: "i-hugeicons-search-01",
          stop: "i-hugeicons-stop",
          star: "i-hugeicons-star",
          success: "i-hugeicons-checkmark-circle-02",
          system: "i-hugeicons-computer",
          tip: "i-hugeicons-bulb",
          upload: "i-hugeicons-upload-01",
          warning: "i-hugeicons-alert-02",
        },
      },
      // The app runs offline (embedded in the daemon / desktop shell): bundle every Hugeicons icon
      // used in `icon="i-hugeicons-…"` props instead of fetching from the Iconify API.
      icon: { clientBundle: { scan: { globInclude: ["src/**/*.{vue,ts}", "../packages/ui/src/**/*.vue"] } } },
      // Only generate theme CSS for the Nuxt UI components the app uses (scanned at startup, so
      // restart `vite` after using a new component). Without it, every component's classes ship.
      experimental: { componentDetection: true },
    }),
    // The demo is a page inside the site, not an installable app: no service worker.
    ...(mode === "demo" ? [] : [VitePWA(pwaOptions)]),
  ],
  build: {
    ...(mode === "demo" ? { outDir: "dist-demo", rollupOptions: { input: path.resolve(import.meta.dirname, "demo.html") } } : {}),
    // The chunks above Vite's 500 kB default are all loaded on demand: Shiki grammars (cpp,
    // emacs-lisp, its wasm) when a file in that language is opened, and the rich editor with an
    // entry. Start-up size is guarded by scripts/check-pwa.mjs (the shell's byte budget) instead.
    chunkSizeWarningLimit: 800,
  },
  resolve: {
    // `@orso/ui` is source shared with the marketing site (../packages/ui); it is not installed.
    // Its imports of Vue and Nuxt UI resolve from here, since that folder has no node_modules.
    alias: [
      { find: "@", replacement: path.resolve(import.meta.dirname, "./src") },
      { find: /^@orso\/ui$/, replacement: sharedUi },
      { find: /^@nuxt\/ui\/components\//, replacement: `${nuxtUiComponents}/` },
    ],
    dedupe: ["vue"],
  },
  // The demo reads the marketing site's sources as `?raw` strings (src/demo/repo.ts). Vite would still
  // transform `site/src/site.ts`, loading its tsconfig, which extends `astro`: absent unless `site/` is installed.
  oxc: { exclude: [/\.js$/, /\/site\/src\//] },
  test: {
    // The shared package's tests import test tools from here, not from their own (absent) node_modules.
    alias: { "@vue/test-utils": path.resolve(import.meta.dirname, "node_modules/@vue/test-utils") },
    environment: "node",
    include: ["src/**/*.test.ts", "../packages/ui/src/**/*.test.ts"],
    // Component tests opt in with `// @vitest-environment happy-dom`; never load iframe URLs.
    environmentOptions: { happyDOM: { settings: { disableIframePageLoading: true } } },
  },
  server: {
    // Serve the shared package, which sits outside web/.
    fs: { allow: [path.resolve(import.meta.dirname, "..")] },
    // Fixed so the daemon's dev ready link (`just dev`, --ui-url) always points here.
    port: uiPort,
    strictPort: true,
    proxy: {
      // `ws: true` is required: the terminal lives at `/api/terminal/{id}/ws`.
      // The string form proxies HTTP only, so the panel stays blank in `just dev`.
      "/api": { target: `http://127.0.0.1:${daemonPort}`, ws: true },
      "/ws": { target: `ws://127.0.0.1:${daemonPort}`, ws: true },
      "/preview": `http://127.0.0.1:${daemonPort}`,
    },
  },
}));
