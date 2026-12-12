# `@orso/ui` — shared presentational components

Vue components that the desktop app (`web/`) and the marketing site (`site/`) both render, so the landing page's editor demo looks like the product because it *is* the same markup. Source only: nothing is published or installed. Each consumer aliases `@orso/ui` to `packages/ui/src/index.ts` (`web/vite.config.ts`, `web/tsconfig.app.json`, `site/astro.config.mjs`).

## Rules (what makes a component shareable)

- **Props, slots and emits only.** No Pinia, no router, no daemon API, no `@/…` imports, no `vue-i18n`, no `fetch`. A component that needs data takes it as a prop; one that does something emits an event. Links take a `link` component prop (the app passes `RouterLink`; the site passes nothing and gets `<a>`).
- **All visible text comes in as props** (the site translates; the app does not). No default English strings except where noted.
- **Nuxt UI parts and semantic classes only** (`text-muted`, `text-highlighted`, `bg-elevated`, `border-default`, `UButton`, `UBadge`, …), so each app's theme styles them. No hex/rgb colours, no Tailwind palette colours, no app tokens.
- Imports are `vue`, `@nuxt/ui/components/<Name>.vue` and other files in this package, relative. Both are peer dependencies, resolved by the consumer's Vite alias.
- Icon names are literal `i-hugeicons-…` strings so the consumers' icon scan bundles them.
- `data-testid`s the app's tests rely on stay in the markup of the component they came from (they are inert on the site). New ones are passed in by a prop (`*Testid`) or as an attribute.
- Tests sit next to the file (`*.test.ts`, `// @vitest-environment happy-dom`) and run with `pnpm -C web test`.

## What is in it

| Component | Shared by |
|---|---|
| `ProjectRailView` (+ `SegmentedControl`) | the app's `ProjectRail`; the landing toolbar |
| `TaskActionsView` (+ `ChangesButton`, `MaybeTooltip`) | the app's `TaskActions`; the landing toolbar |
| `ShellView` (the page frame: top bar, workspace, chat column) | the app's `Shell`; the landing editor (its workspace is the page itself) |
| `ChatHeader`, `ChatEmpty`, `ContextChip`, `PromptBox` | the app's `ChatPanel` and `ChatComposer`; the landing agent panel |

The app keeps the stores, router, shortcuts, menus, model picker and file upload, and passes them in as props and slots.

Consumers must define the `bg-shell`, `bg-sidebar` and `bg-background` utilities that `ShellView` paints with (the app's theme has them; the site maps them to its tokens in `global.css`).

## Adding a component

Extract it when the app and the site (or a second consumer) both need it: take the stores/router/API out of the app component first, leave a thin wrapper in the app that supplies them, then move the presentational part here and export it from `src/index.ts`. Platform owns this folder ([ownership](../../docs/conventions/ownership.md)).
