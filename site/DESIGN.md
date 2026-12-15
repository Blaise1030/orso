---
version: alpha
name: Project Orso
description: Developer tools for content teams.
colors:
  surface: "#fafaf9"
  surface-raised: "#ffffff"
  sand: "#f4f4f5"
  mist: "#eaeae7"
  ridge: "#c4c4c0"
  glow: "#fafaf9"
  ink: "#18181b"
  muted: "#52525b"
  line: "#e4e4e7"
  line-strong: "#a1a1aa"
  accent: "#18181b"
  accent-hover: "#3f3f46"
  on-accent: "#ffffff"
  night: "#18181b"
  night-raised: "#242427"
  night-line: "#3f3f46"
  on-night: "#fafafa"
  on-night-muted: "#a1a1aa"
  status-draft: "#b45309"
  status-review: "#2563eb"
  status-live: "#15803d"
  status-danger: "#b91c1c"
  surface-dark: "#0c0c0d"
  surface-raised-dark: "#141416"
  sand-dark: "#18181a"
  mist-dark: "#222225"
  ink-dark: "#f4f4f5"
  muted-dark: "#a1a1aa"
  line-dark: "#27272a"
  line-strong-dark: "#52525b"
  accent-dark: "#f4f4f5"
  accent-hover-dark: "#d4d4d8"
  night-dark: "#1b1b1e"
  status-draft-dark: "#fbbf24"
  status-review-dark: "#60a5fa"
  status-live-dark: "#4ade80"
  status-danger-dark: "#f87171"
typography:
  display:
    fontFamily: "Instrument Serif"
    fontSize: clamp(2.75rem, 6vw, 4.75rem)
    fontWeight: 400
    lineHeight: 1.02
    letterSpacing: -0.01em
  title:
    fontFamily: "Instrument Serif"
    fontSize: clamp(2.25rem, 4vw, 3rem)
    fontWeight: 400
    lineHeight: 1.08
    letterSpacing: -0.01em
  heading:
    fontFamily: "Geist"
    fontSize: 1.5rem
    fontWeight: 500
    lineHeight: 1.25
    letterSpacing: -0.015em
  body:
    fontFamily: "Geist"
    fontSize: 1rem
    fontWeight: 400
    lineHeight: 1.65
  small:
    fontFamily: "Geist"
    fontSize: 0.875rem
    fontWeight: 400
    lineHeight: 1.55
  label:
    fontFamily: "Geist"
    fontSize: 0.75rem
    fontWeight: 500
    lineHeight: 1.5
    letterSpacing: 0.02em
rounded:
  sm: 0.25rem
  md: 0.5rem
  lg: 0.75rem
  xl: 1rem
  full: 9999px
spacing:
  base: 0.25rem
  gutter: 1.25rem
  gutter-wide: 2.5rem
  section: 4.5rem
  section-wide: 7rem
  header: 3.25rem
  rise: 0.75rem
  handle: 0.5rem
---

## Overview

Project Orso is a working desk for a content team, so the site looks like a well-set technical document rather than a brochure. Paper and ink, white space, hairlines, and the product itself as the only illustration. Type is large and tightly set; copy is small and plain; colour is saved for status.

Every value below is a CSS variable in the `@theme` block of `src/styles/global.css`, and components use only those tokens (`scripts/design-tokens.test.mjs` enforces it). Change a value there and here together.

## Colors

Light mode is the default; dark mode follows the visitor's system setting by giving the same variables neutral values (keys ending in `-dark` above). Components never switch colours themselves.

| Token | Utility | Light | Dark | Use |
| --- | --- | --- | --- | --- |
| `--color-surface` | `bg-surface` | `#fafaf9` proof paper | `#0c0c0d` | Page background, `theme-color` |
| `--color-surface-raised` | `bg-surface-raised` | `#ffffff` | `#141416` | Product panels, inputs, mini-site paper |
| `--color-sand` | `bg-sand` | `#f4f4f5` | `#18181a` | Quiet bands, rails, inset panels |
| `--color-mist` | `bg-mist` | `#eaeae7` | `#222225` | Selection, legal note, subtle blocks |
| `--color-ridge` | `fill-ridge` | `#c4c4c0` | `#3f3f46` | Muted illustration strokes |
| `--color-glow` | `fill-glow` | `#fafaf9` | `#e4e4e7` | Illustration highlights |
| `--color-ink` | `text-ink` | `#18181b` | `#f4f4f5` | Headings, body, primary buttons |
| `--color-muted` | `text-muted` | `#52525b` | `#a1a1aa` | Supporting text, labels, metadata |
| `--color-line` | `border-line` | `#e4e4e7` | `#27272a` | Hairline dividers and panel edges |
| `--color-line-strong` | `border-line-strong` | `#a1a1aa` | `#52525b` | Outline buttons, link underlines |
| `--color-accent` | `bg-accent`, `text-accent`, `bg-primary` | `#18181b` | `#f4f4f5` | Black primary (near-white in dark mode; Nuxt UI `--ui-primary`), focus ring, links |
| `--color-accent-hover` | `hover:bg-accent-hover` | `#3f3f46` | `#d4d4d8` | Accent hover |
| `--color-on-accent` | `text-on-accent` | `#ffffff` | `#0c0c0d` | Text on accent |
| `--color-night` | `bg-night` | `#18181b` | `#1b1b1e` | Code-style surfaces |
| `--color-night-raised` | `bg-night-raised` | `#242427` | `#232326` | Raised detail on night surfaces |
| `--color-night-line` | `border-night-line` | `#3f3f46` | `#3f3f46` | Hairlines on night |
| `--color-night-ghost` | `text-night-ghost` | `#2f2f36` | `#2f2f36` | The oversized wordmark behind the footer |
| `--color-on-night` | `text-on-night` | `#fafafa` | `#fafafa` | Type on night |
| `--color-on-night-muted` | `text-on-night-muted` | `#a1a1aa` | `#a1a1aa` | Supporting type on night |
| `--color-status-draft` | `text-status-draft` | `#b45309` | `#fbbf24` | Waiting for a person |
| `--color-status-review` | `text-status-review` | `#2563eb` | `#60a5fa` | Preview and review ready |
| `--color-status-live` | `text-status-live` | `#15803d` | `#4ade80` | Published, passing checks |
| `--color-status-danger` | `text-status-danger` | `#b91c1c` | `#f87171` | Deletions, failures |

Status colours are information, never decoration. They appear in small dots, pills and diff numbers; a page should still read correctly in monochrome. Ink on surface stays well above 7:1; muted stays readable on every surface. Rendered Markdown (`prose`) maps the typography plugin's `--tw-prose-*` variables to these tokens.

## Typography

Two families, in the editorial spirit of resurf.so: **Instrument Serif**, a narrow, high-contrast display serif (one weight, 400, with italic), for `h1`/`h2` and other display text (`--font-display`), and **Geist** (Vercel) for everything else (`--font-sans`), including `h3`/`h4` card and point titles. Both are self-hosted from `@fontsource/instrument-serif` and `@fontsource-variable/geist` through Astro's font API (`--font-instrument-serif`, `--font-geist`); Astro preloads each upright file, uses `font-display: swap`, and generates metric-matched fallbacks. `--font-mono` is the system monospace stack for repo paths, hashes and field values.

The scale has six roles (`--text-*`): `label` 0.75rem/1.5, `small` 0.875rem/1.55, `body` 1rem/1.65, `heading` 1.5rem/1.25, `title` `clamp(2.25rem, 4vw, 3rem)`/1.08 and `display` `clamp(2.75rem, 6vw, 4.75rem)`/1.02. Components use the matching utilities (`text-label`, `text-small`, `text-body`, `text-heading`, `text-title`, `text-display`) and never numeric size classes; the six roles are the whole scale. (Tailwind's numeric steps, palette, radii and shadows remain defined only for Nuxt UI's internal classes; Nuxt UI's colours map onto these tokens through the `--ui-*` variables in `src/styles/global.css`.) `display` is reserved for the home hero. `title` covers page and article titles, featured posts, the closing CTA and major section headlines; `heading` covers sub-section headings, card titles and product-mock headings; `body` is all prose, navigation and controls; `small` is supporting copy and metadata in larger blocks; `label` is the smallest step for dates, categories, eyebrows and column headings. Display type is Instrument Serif at weight 400 with slightly tight tracking (`tracking-display`, -0.01em); body copy is Geist 400; `h3`/`h4` are Geist 500. The footer watermark uses its own `watermark` step (`clamp(7rem, 36vw, 40rem)`, line-height 0.78) as decorative artwork, not part of the text scale.

## Layout

The home page is a **simple open column**: product-first, on Orso tokens, content left-aligned in the `max-w-6xl` column. Below the hero each section is a row (`frame` / `frame-cell`), but rows draw no rails, rules or handles, and side-by-side cells sit in a plain grid with `gap-10` — no hairline splits. The FAQ is one centred `max-w-3xl` column: title and intro above the accordion, text left-aligned, so answers keep a readable line length. Centred statements (the RepoCms intro, the footer CTA) sit in a plain padded row with no arch or panel behind them. Blog, Help and legal keep the open `page mx-auto max-w-6xl` column; interiors use stacked hairline lists and a quiet help nav instead of bordered card grids.

Home order: hero (left-aligned headline, lead, dual CTAs, one inset product shot) → logos (title, body, marks) → task story (centred title, then each of the four steps as its own block of three frame rows: number, title and one-line intro; the full-width shot; two explanation points side by side from `md` up; no scroll behaviour) → repo-as-CMS → what you keep → setup → FAQ → footer CTA. The hero uses `pt-section` (`md:pt-section-wide` at the page top); every other section is frame rows, separated by their padding.

The hero shows the product tour spanning the full `max-w-6xl` column. No sand plate and no `shadow-raised` on the shot.

## Elevation & Depth

Depth comes from tone (surface, sand, night), 1px hairlines, and a black-tinted raised shadow. `--shadow-soft` is a light lift; `--shadow-raised` is the stronger lift used on agent windows and raised chrome, not on home product figures. Carousel cards stay flat with a hairline ring, and shadows never tint with the text colour so dark mode shows a shadow rather than a glow.

## Art

The home page uses paintings behind the two RepoCms feature cards and the Setup panel, where the floating capture takes `shadow-raised`; elsewhere there are no painting stages or raised shadows on product plates. Product shots sit in the `max-w-6xl` column: the hero fills that width; each TaskStory step shows its visual full width in its own frame row (`68rem` sizes); the RepoCms diff shot runs wide in its own frame row; the Setup Projects shot sits in its own row at `42rem`. Every capture comes from the staged demo (`just landing-shots`) in light and dark. Clips (hero, steps 1–2) autoplay muted and loop, and show the still under `prefers-reduced-motion`; flows with several screens (steps 3–4) use `ShotSlideshow`: slides stacked in one place that cross-fade with a CSS opacity transition (`duration-slow`, `ease-gentle`) and advance on their own every 4.5 s while on screen, pausing on hover, focus or the pause button, never autoplaying under `prefers-reduced-motion`; dots, arrows and a caption under each slide. Public-domain Renaissance landscapes back the RepoCms cards and remain available for other surfaces — files, sources and licences in `public/paintings/CREDITS.md`; ids in `src/lib/paintings.ts` via `Painting.astro`. When a painting is used, crop to fill, add a flat `bg-night` scrim (20–30%), and never use it for meaning.


## Shapes

Buttons use `--radius-md` (0.5rem) and are compact, never pills. Product panels, carousel cards and the tab frame use `--radius-md`; large bands are square-edged; the soft feature cards use `--radius-xl`. `full` is reserved for status pills, tags, avatars, carousel arrows and the blog category filters.

## Motion

| Token | Value | Use |
| --- | --- | --- |
| `--transition-duration-quick` | 160ms | Link and nav colour changes |
| `--transition-duration-gentle` | 320ms | Buttons, tab underline, FAQ open/close |
| `--transition-duration-slow` | 700ms | Hero words, the hero's rotating line |
| `--ease-gentle` | cubic-bezier(0.22, 0.61, 0.36, 1) | Hovers |
| `--ease-settle` | cubic-bezier(0.16, 1, 0.3, 1) | The hero sequence |
| `--motion-stagger` | 45ms | Delay between hero words |
| `--spacing-rise` | 0.75rem | Entrance travel |
| `--spacing-handle` | 0.5rem | Side of the square handles on frame rules |
| `--spacing-grid` | 2.5rem | Cell size of the `bg-grid` hairline grid behind the footer band |

There is one orchestrated page-load moment: the hero headline arrives word by word with a short blur, followed by the lead, actions and product panel. Nothing fades in on scroll. Two ambient loops are allowed: the logo marquee and the release illustration in `RepoOpsArt` (`art-step-*`, a 12s cycle: rows arrive in turn, hold, fade and restart; static under `prefers-reduced-motion`). Motion after load answers an action (a tab click, an FAQ opening, a page change). Scrolling is the browser's own: no smoothed or eased wheel scrolling and no `scroll-behavior: smooth`, so anchor links jump straight to their section. Under `prefers-reduced-motion: reduce` every animation, transition and view transition is switched off.

## Components

- **Header**: full width (gutter padding only, no `max-w-6xl`): wordmark plus name on the left; the main links (`site.nav`: Product, How it works, FAQ, Blog, Help) centred on the bar from `lg` up as Nuxt UI ghost buttons (muted, ink on hover; the current section's link in ink with `aria-current`) with one shared `nav-pill` (`bg-mist`, `rounded-md`) behind them that slides (`duration-gentle`, `ease-settle`) to the hovered or focused link and fades out when the pointer leaves; home anchors resolve to `/#…` on other pages; language menu and the segmented download control on the right. Below `lg` the centred links are hidden and the footer carries them. No bottom border. Background is a `from-surface` → transparent vertical fade (not frosted glass) so page content softens under the sticky bar.
- **Hero**: left-aligned serif display headline, then a rotating line in muted serif `title` (`home.hero.rotating`: four short statements stacked in one grid cell via `rotator` / `rotator-item`, the active one rising in from a soft blur every 2.8 s; the first line stays put under reduced motion, and screen readers get all four once), lead, dual CTAs, then the product tour (`HeroTour.vue`, after resurf.so): one large app window (`rounded-xl`, `shadow-soft`, fixed to the first capture's proportions, each screen cropped from the top-left) cycling six real captures — Preview, Tasks, Content, Reviews, Changes, Publish (`home.hero.tour`) — with round `bg-surface-raised` arrows straddling its edges from `md` up and a Play/Pause pill at its bottom-right; under it a centred caption (screen name in `ink` medium, then one muted line) and a strip of `tour-thumb` thumbnails, the current one ringed in `accent` with a 2px `tour-progress` line filling along its foot over 6 s; the tour advances when the line fills, holds while hovered or focused or off screen, and does not autoplay under reduced motion.
- **Logos**: a centred title and body, then two marquee rows of soft tiles (after resurf.so): the site stack on top (Astro, Markdown, GitHub, then Next.js, Nuxt, Remix and Svelte with an outline Coming soon badge) drifting left, the agents below (Claude Code, Cursor, Codex, OpenCode, repeated to fill) drifting right. Tiles are `bg-sand` `rounded-xl`, `w-52 h-32`, a brand symbol top-left (`size-7`, grey at 60% until the tile is hovered, then full colour) and the name at the foot. `marquee` fades both edges with a mask; each `marquee-track` holds two copies of its row (the second `aria-hidden`) and slides one copy every 48 s; a row pauses on hover; under reduced motion the tracks stand still and wrap, centred. Lockup logos use symbol-only crops (`public/logos/*-mark.svg`, same artwork with a cropped `viewBox`).
- **TaskStory** (`#how-it-works`): a centred title row, then four task steps (start, edit, review, publish), each its own block of three frame rows: step number, title and one-line intro; the step's visual full width (a clip for start and edit, a slideshow for review — inbox, conversation, what changed — and publish — greenlit, published); two explanation points side by side as `bg-sand` cards with `rounded-xl` corners (`gap-4`, `p-8`, no border or shadow).
- **RepoCms**: the centred label, title and body in a plain row, then two feature cards side by side from `md` up (after resurf.so): each a `bg-sand` `rounded-xl` card whose top is a painting (`Painting.astro`, flat `bg-night/20` scrim, `aspect-square`, `sm:aspect-5/4`) with a crop of a real capture floating on it in a `rounded-lg` `shadow-raised` window, then the point's title (`text-heading`, Geist 400) and body under it. Agents: the assistant panel cropped from `hero-workspace` on El Greco's *View of Toledo*; Diff: the `repo-diff` capture on Altdorfer's *Danube Landscape*. (The `git` point's copy is kept in `en.json` but not shown.)
- **Keep** (after resurf.so): a title row, then a bento grid of `bg-sand` `rounded-xl` cards (`gap-4`, `p-8`, `min-h-80`) — one column on mobile, two at `sm`, four at `lg` where the first and last span two. Each card shows a small decorative illustration (`aria-hidden`) built from real UI parts — white `bg-surface` `rounded-lg` `border-line` `shadow-soft` pieces with Nuxt UI badges and Hugeicons — above its title and line: repo, a file tree on `main` with `launch-week.md` marked Modified; deploy, host chips (Cloudflare, Netlify, Vercel, a dashed "Any host"); rules, a checks list (Branch protection, Required reviews, CODEOWNERS) with `status-live` ticks; agent plan, Claude Code / Cursor / Codex tiles with their marks; nothing to host, a Mac app tile with "No server" and "No database" badges; nothing to undo, a short commit history on `main` using the demo's task names. Copy for the illustrations is in `home.keep.art`.
- **Setup** (after resurf.so): one large `bg-sand` `rounded-xl` panel with a `border-line` border and Verhaecht's *Alpine Landscape* behind it (`Painting.astro`) under an even `bg-night/45` tint (no fade), with the title, step line and requirements in `on-night`, centred: the title, then the three steps as pill tabs (`SetupSteps.vue` on Nuxt UI `UTabs`, pill variant: a `bg-mist` `rounded-full` track with the active step on a sliding `bg-surface` `shadow-soft` pill; labels "1 Download the Mac app", "2 Open your repo", "3 Run the setup skill"), the chosen step's line under them (`min-h-14` so switching does not shift the page), the requirements line with the "Is my site compatible?" link, then a laptop frame (`bg-night` bezel, `night-raised` notch, `shadow-raised`; its `aspect-16/7` wrapper shows only the top, so the panel's bottom edge cuts it off) whose screen cross-fades to the chosen step: 1 a `bg-surface` card with the bear, the download button and the builds line; 2 the Projects capture; 3 a `night-raised` terminal with the real `npx skills add … --skill setup-orso` command and the "Set up this site for orso." request from the agent-skill Help article. Screen content sits near the top so it is never cut off.
- **FAQ**: one row split 2:3 — title and intro on the left, hairline accordion on the right (stacked below `md`) — with FAQPage JSON-LD.
- **Blog**: one featured post with cover (or proof-sheet artwork) on the left and date · category, headline and excerpt on the right (stacked on small screens) — above a "Recent posts" bar with rounded category filters and a client-side search. Other posts are stacked hairline list rows (date, category, title, excerpt) — no bordered grid cells. A post is a single `max-w-measure` column: back link, meta, title, lead, cover or proof-sheet artwork, inline TOC when needed, then prose. Keep-reading below uses the same list rows.
- **Help**: `HelpShell` — sticky left nav (search + collapsible categories) beside a `max-w-measure` article column inside `max-w-6xl`. Articles put "On this page" in a collapsible under the lead (same as blog posts). Overview and category pages use stacked hairline lists, not card grids. Prev/next at the foot of an article are plain text links.
- **Compare** (`/compare/` and `/compare/{id}/`, `ComparePage.astro`): the changelog's `max-w-5xl` column. Index is a stacked hairline list. Each comparison: header with back link and the "Reviewed" date, verdict cards as `bg-sand` `rounded-xl` cards (`p-8`, no border, like the TaskStory points), a hairline table (row headers in ink, cells muted, scrolls sideways on small screens), short `max-w-measure` sections, then the cited sources and links to the other comparisons.
- **Footer**: two parts, both on `bg-surface` and scrolling normally (no sticky reveal, no background grid). First the closing CTA (`#cta` / `#get-orso`: title, body, download + GitHub, platforms) centred in a plain padded row. Then a Resurf-style link area: the bear mark and name with the tagline (`text-body` muted) and `© {year} {name}` (`text-small` muted) under it in the left third beside four equal link columns in the other two-thirds from `lg` up (stacked below): Product, Resources, More, Legal, with group names in `text-body` medium `ink` and links in `text-body` muted, then the large wordmark: "Orso" (the last word of `site.name`) as SVG text in the display serif across the full `max-w-6xl` column in `text-mist`, its `viewBox` set to the letters' ink box and cut off below so the word runs off the page's bottom edge, decorative and `aria-hidden`. Footer links are plain anchors (`quiet-link`), not buttons. Micro-interactions, all transitions on hover/focus/active: links fade from `muted` to `ink` while a 1px underline draws in from the left (`quiet-link-label`, `duration-gentle`, `ease-settle`); external links carry an up-right arrow at half opacity that brightens and nudges out (`quiet-link-arrow`); the bear mark lifts slightly when the brand is hovered; CTA buttons give slightly when pressed (`press`, scale 0.97, `duration-quick`). On every page, not just home.

## Do's and Don'ts

Do use the tokens and shared utilities (`page`, `label`, `link`, `button`, `button-quiet`, `chip`). Keep every new product mock monochrome apart from the four status colours. Don't add hex values, Tailwind palette classes, arbitrary colour values or `dark:` colour variants outside the token file. Don't add decorative gradients, stock photography, rounded feature cards, raised shadows on home product figures, or scroll-triggered reveals.

## Voice & Tone

Calm, plain and specific. Lead with the repo reframe and the team handoff; treat the agent as a supporting capability. Say what happens: a draft, a preview, a Publish button. Headlines in sentence case and outcome-led; buttons name the outcome ("Get Orso", "See what it does"). No cleverness that hides the point.

## Editor demo (landing page)

The "Edit this page" switch (`EditorMode.vue`, centred at the bottom of every page) opens `/try` on the page's own module (blog and help entries open in Content, other pages in the preview) (`TryDemo.vue`), which shows the real Orso app, running on a fake daemon, full-window under a banner. The app is built from `web/` (`vite build --mode demo`) into `public/app-demo/`; its preview shows the landing page again, embedded, where the pill hides itself. The banner slides down and the app scales up (no fades); the app's own top bar and chat column enter from the top and the right. The app brings its own styles inside the frame, so nothing here styles it.
