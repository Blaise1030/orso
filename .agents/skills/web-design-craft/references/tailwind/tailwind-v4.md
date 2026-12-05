# Tailwind CSS v4 for crafted UI

Written for this skill from the Tailwind CSS v4 documentation (tailwindcss.com/docs, checked against v4.3). Read it before writing Tailwind code. The official docs are the authority when something here looks out of date: `https://tailwindcss.com/docs/<topic>` (theme, dark-mode, adding-custom-styles, functions-and-directives, responsive-design, hover-focus-and-other-states).

## Contents

1. Setup by project type
2. Tokens: `@theme`, `@theme inline`, and the shadcn variable bridge
3. Making Tailwind not look like Tailwind
4. Utilities that carry the craft floor
5. States, variants, responsive and container queries
6. Custom utilities, variants and component classes
7. Dark mode
8. Mistakes to avoid
9. v3 projects

## 1. Setup by project type

| Situation | Setup |
|---|---|
| New React app (default) | `npx shadcn@latest init` creates Vite or Next.js with Tailwind v4 already wired. Don't install Tailwind separately. |
| Existing Vite project | `npm i tailwindcss @tailwindcss/vite`, add `tailwindcss()` to `vite.config` plugins, put `@import "tailwindcss";` at the top of the main CSS file |
| Existing Next.js / PostCSS project | `npm i tailwindcss @tailwindcss/postcss postcss`, `postcss.config.mjs` with `{ plugins: { "@tailwindcss/postcss": {} } }`, `@import "tailwindcss";` in `globals.css` |
| Plain HTML, build allowed | Tailwind CLI: `npx @tailwindcss/cli -i ./src/input.css -o ./dist/output.css --minify` and link the output |
| One HTML file, no build step | `<script src="https://cdn.jsdelivr.net/npm/@tailwindcss/browser@4"></script>` in `<head>` and custom CSS in `<style type="text/tailwindcss">`. The browser build compiles in the page, so it's for prototypes and demos; tell the user, and offer the CLI command above for production. |

v4 needs no `tailwind.config.js`: configuration lives in CSS. It scans the project for class names automatically (ignoring `.gitignore`d files); add `@source "../path";` for anything it misses, such as classes inside a package in `node_modules`.

Class detection is literal: Tailwind finds complete class strings in source files. Never build class names from fragments (`` `bg-${color}-500` ``); map values to full class strings instead.

## 2. Tokens

`@theme` variables create utilities. A variable in a namespace becomes a utility family:

| Namespace | Generates |
|---|---|
| `--color-*` | `bg-*`, `text-*`, `border-*`, `fill-*`, `ring-*`, `outline-*`, `decoration-*`, `shadow-*` colors... |
| `--font-*` | `font-*` family utilities |
| `--text-*` | font size (`--text-lg--line-height` pairs a line height) |
| `--font-weight-*`, `--tracking-*`, `--leading-*` | weight, letter spacing, line height |
| `--spacing` (single base) or `--spacing-*` | padding, margin, gap, width, height, inset... (`p-4` = 4 x `--spacing`) |
| `--radius-*` | `rounded-*` |
| `--shadow-*`, `--inset-shadow-*`, `--drop-shadow-*` | shadows |
| `--breakpoint-*` | responsive variants (`md:`) |
| `--container-*` | container query variants (`@md:`) and `max-w-*` sizes |
| `--ease-*`, `--animate-*` | easing and animation utilities (put `@keyframes` inside `@theme`) |
| `--aspect-*`, `--blur-*`, `--perspective-*` | the matching utilities |

```css
@import "tailwindcss";

@theme {
  --font-display: "Fraunces Variable", Georgia, serif;   /* use the world's faces, not this example */
  --font-sans: "Source Sans 3", system-ui, sans-serif;
  --text-display: clamp(2.4rem, 1.6rem + 3.2vw, 4.75rem);
  --text-display--line-height: 1.05;
  --ease-out-expo: cubic-bezier(.16, 1, .3, 1);
  --radius-card: 0.375rem;
}
```

Use `:root` for variables that shouldn't create utilities, `@theme` for tokens that should.

**Replace the default palette when the world calls for it.** The stock palette (`slate`, `indigo`, `violet`...) is shared by every Tailwind site; it's the category average in a box. To remove it and keep only your world's colors:

```css
@theme {
  --color-*: initial;
  --color-white: #fff;
  --color-black: #000;
  --color-ink: oklch(22% 0.02 250);
  --color-paper: oklch(98% 0.006 85);
  --color-signal: oklch(60% 0.17 32);
}
```

**`@theme inline` and the shadcn bridge.** When a token refers to another variable, use `@theme inline` so the utility resolves the variable where it's used (this is what makes `.dark` overrides work). shadcn projects follow this pattern: raw values on `:root` and `.dark`, mapped to utilities in `@theme inline`.

```css
:root {
  --background: oklch(0.985 0.006 85);
  --foreground: oklch(0.22 0.02 250);
  --primary: oklch(0.60 0.17 32);
  --primary-foreground: oklch(0.99 0.01 85);
  --muted: oklch(0.95 0.01 85);
  --muted-foreground: oklch(0.45 0.02 250);
  --border: oklch(0.88 0.01 85);
  --ring: oklch(0.60 0.17 32);
  --radius: 0.375rem;
}
.dark {
  --background: oklch(0.18 0.015 250);
  --foreground: oklch(0.95 0.01 85);
  /* ...every variable redefined for dark... */
}
@theme inline {
  --color-background: var(--background);
  --color-foreground: var(--foreground);
  --color-primary: var(--primary);
  --color-primary-foreground: var(--primary-foreground);
  /* ...one line per variable... */
  --font-sans: var(--font-text);
  --font-display: var(--font-display-face);
}
```

Edit the project's existing global CSS file (shadcn reports it as `tailwindCssFile`); never start a second one.

## 3. Making Tailwind not look like Tailwind

Tailwind makes the defaults one keystroke away, which is exactly why Tailwind sites drift to one look. Spend the effort here:

- **Palette**: no stock palette classes in components (`bg-indigo-600`, `text-slate-500`, `from-purple-500 to-blue-500`). Components use semantic tokens (`bg-primary`, `text-muted-foreground`, `border-border`). The token values come from the visual world.
- **Type**: set `--font-sans` and a display family from the world, loaded for real. The default system stack as a brand voice reads unfinished. Build a scale with obvious steps; don't settle for `text-4xl font-bold` everywhere.
- **Radius**: pick one radius character for the world and set `--radius` (or each `--radius-*`). `rounded-2xl` on everything is the default look.
- **Shadow**: define your own `--shadow-*` elevation scale with offset and soft blur; stock `shadow-xl` with no world reason is decoration.
- **Spacing**: vary it deliberately (tight in groups, generous between). `py-24` on every section and `gap-6` on every grid is the machine rhythm.
- **Layout**: the centered `max-w-7xl mx-auto` column with a three-column card grid is the template. Use the plan's section map: asymmetric grids, full-bleed bands, prose columns, tables.
- **Copy-paste blocks**: blocks from component galleries carry their author's defaults. Rebuild them in the world's tokens, or don't use them.

## 4. Utilities that carry the craft floor

| Need | Utility |
|---|---|
| Measure | `max-w-[65ch]` or a `--container-prose` token |
| Balanced headings, pretty paragraphs | `text-balance`, `text-pretty` |
| Tabular figures where digits align | `tabular-nums` on that element only |
| Text selection, caret, native controls, scrollbars | `selection:bg-primary/20 selection:text-foreground`, `caret-primary`, `accent-primary`, `scheme-light dark:scheme-dark`, `[scrollbar-color:var(--border)_transparent]` |
| Focus ring | `focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring` (never `outline-none` without a replacement) |
| Underlines | `underline underline-offset-4 decoration-1 hover:decoration-2` |
| Wrap long strings | `wrap-anywhere` or `wrap-break-word`, `min-w-0` on flex and grid children |
| Truncate | `truncate`, `line-clamp-2` |
| Equal width and height | `size-10` |
| Gaps | `flex flex-col gap-4` instead of `space-y-4` |
| Mobile viewport | `min-h-dvh`, `h-svh`; `pb-[env(safe-area-inset-bottom)]` |
| Motion | `transition-[transform,opacity] duration-200 ease-out-expo`; `motion-safe:` for decorative motion, `motion-reduce:` to soften; never `transition-all` |
| Images | `aspect-[4/3] object-cover` plus width and height attributes |
| Forced colors | `forced-colors:outline` and similar where shadows carry boundaries |
| Fluid sizes | `text-[clamp(...)]` or, better, a `--text-*` token |

## 5. States, variants, responsive, container queries

- Variants stack left to right as conditions: `md:hover:bg-primary/90`, `dark:md:text-foreground`.
- Interaction: `hover:`, `focus-visible:`, `active:`, `disabled:`, `aria-invalid:`, `aria-expanded:`, `data-[state=open]:`, `open:` (details, dialog, popover), `placeholder-shown:`, `user-invalid:` (validation after interaction).
- Parent and sibling state: `group` + `group-hover:`, `peer` + `peer-invalid:`; `has-[:checked]:` for parent-from-child state.
- Breakpoints are mobile-first min-width (`sm` 40rem, `md` 48rem, `lg` 64rem, `xl` 80rem, `2xl` 96rem); `max-md:` targets below one. Add world-specific ones with `--breakpoint-*`.
- Container queries are built in: `@container` on the parent, `@md:grid-cols-2` on children, `@container/name` and `@md/name:` for named containers. Prefer them for components; keep breakpoints for page structure.
- Arbitrary values (`top-[117px]`, `grid-cols-[2fr_1fr]`) are an escape hatch. Two uses of the same arbitrary value means it's a token.
- `starting:` styles the first frame for entry transitions (`@starting-style`), with `transition-discrete` for `display` changes.

## 6. Custom utilities, variants and component classes

```css
@utility text-display {
  font-family: var(--font-display);
  font-size: var(--text-display);
  line-height: 1.05;
  letter-spacing: -0.02em;
  text-wrap: balance;
}
@custom-variant hocus (&:hover, &:focus-visible);
@layer components {
  .prose-world { @apply max-w-[65ch] text-pretty leading-relaxed; }
}
```

`@utility` makes a class that works with every variant (`md:text-display`). Use `@apply` sparingly: in React, a component is the reuse unit, not a CSS class. In Vue or Svelte `<style>` blocks or CSS modules, add `@reference "../app.css";` before using `@apply`. Functions: `--alpha(var(--color-primary) / 40%)` for opacity, `--spacing(4)` for theme spacing in custom CSS.

## 7. Dark mode

By default `dark:` follows `prefers-color-scheme`. For a toggle (and for shadcn, which uses a `.dark` class), override the variant:

```css
@custom-variant dark (&:where(.dark, .dark *));
```

Then set `.dark` on `<html>` from a small inline script in `<head>` (read the saved choice or the system preference) so the first paint is correct. In a token-driven project, dark mode is a second set of variable values, not `dark:` classes sprinkled through components.

## 8. Mistakes to avoid

- Dynamic class fragments (`bg-${tone}-500`): Tailwind can't see them. Use a lookup of full class strings.
- `transition-all`, `outline-none` without a focus replacement, `h-screen` on mobile (use `min-h-dvh`), fixed heights on text containers.
- `space-x-*` / `space-y-*` (fragile with wrapping and conditional children); use `gap-*`.
- Stock palette or arbitrary hex values in components instead of semantic tokens.
- Overriding a shadcn component's colors or typography through `className`; change its tokens or its `cva` variant instead.
- `@apply` in long chains to recreate BEM; it hides the system instead of expressing it.
- Long unordered class strings. Keep a stable order (layout, box, type, color, state, responsive), and use `cn()` / `clsx` for conditions.
- The Play CDN in production.

## 9. v3 projects

If the project is on Tailwind v3 (`tailwind.config.js` with `content` and `theme.extend`, `@tailwind base;` directives), keep v3 conventions for a refinement: tokens go in `theme.extend`, dark mode via `darkMode: "class"`. Offer the upgrade tool (`npx @tailwindcss/upgrade`) as a separate step; don't migrate silently inside a design task.
