---
version: alpha
name: Project Orso
description: Developer tools for content teams.
colors:
  surface: "#ffffff"
  studio: "#e9e5dc"
  forest: "#305542"
  studio-dark: "#262823"
  forest-dark: "#adcfb9"
  surface-raised: "#ffffff"
  sand: "#f4f4f5"
  mist: "#eaeae7"
  ridge: "#c4c4c0"
  glow: "#fafaf9"
  ink: "#191918"
  muted: "#696860"
  line: "#e4e1da"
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
  surface-dark: "#000000"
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
  setup: "clamp(14rem, 18vw, 17rem)"
  header: 3.75rem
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
| `--color-surface` | `bg-surface` | `#ffffff` | `#000000` | Page background, `theme-color` |
| `--color-studio` | `bg-studio` | `#e9e5dc` | `#262823` | Quiet inset panels (kept for legacy surfaces) |
| `--color-forest` | `text-forest` | `#305542` | `#adcfb9` | Secondary tour action |
| `--color-surface-raised` | `bg-surface-raised` | `#ffffff` | `#141416` | Product panels, inputs, mini-site paper |
| `--color-sand` | `bg-sand` | `#f4f4f5` | `#18181a` | Quiet bands, rails, inset panels |
| `--color-mist` | `bg-mist` | `#eaeae7` | `#222225` | Selection, legal note, subtle blocks |
| `--color-ridge` | `fill-ridge` | `#c4c4c0` | `#3f3f46` | Muted illustration strokes |
| `--color-glow` | `fill-glow` | `#fafaf9` | `#e4e4e7` | Illustration highlights |
| `--color-ink` | `text-ink` | `#191918` | `#f4f4f5` | Headings, body, primary buttons |
| `--color-muted` | `text-muted` | `#696860` | `#a1a1aa` | Supporting text, labels, metadata |
| `--color-line` | `border-line` | `#e4e1da` | `#27272a` | Hairline dividers and panel edges |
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

The home page is a **simple open column**: product-first, on Orso tokens, with the hero in the wider `max-w-page` (80rem) column and content below left-aligned in the `max-w-6xl` frame. Below the hero each section is a row (`frame` / `frame-cell`), but rows draw no rails, rules or handles, and side-by-side cells sit in a plain grid with `gap-10` — no hairline splits. The FAQ is one centred `max-w-3xl` column: title and intro above the accordion, text left-aligned, so answers keep a readable line length. Centred statements (the RepoCms intro, the footer CTA) sit in a plain padded row with no arch or panel behind them. Blog, Help and legal keep the open `page mx-auto max-w-6xl` column; interiors use stacked hairline lists and a quiet help nav instead of bordered card grids.

Home order: centred hero → logos → how a post goes live → repo-as-CMS → what you keep → setup → FAQ → footer CTA.

Landing-page section links ease over 1.2 seconds. Vertical wheel and trackpad gestures travel 65% of the input distance, with a 145ms easing time constant and immediate reversal. Touchscreen gestures and reduced-motion scrolling stay native. The landing page and its scrollable areas hide scrollbar tracks and thumbs.

The Alpha badge uses warm amber (`bg-alpha`) with `text-night` in both colour schemes.

Landing interactions: the Setup selection slides in 200ms (`duration-switch`); Copy confirms in terminal green without resizing. The walkthrough zoom cue appears on hover or keyboard focus and stays visible on touchscreens. Guide and external footer arrows move in the link direction on pointer hover. These cues use `duration-quick` (160ms) and respect reduced motion.

Every page uses the same 60px header with three rounded pills for the brand, navigation and actions. After the page scrolls, each pill has a 75% raised surface, `backdrop-blur-xl`, a fine border and `shadow-header-pill`. Over the home hero, and at the top of a page, the pills sit bare with no border. The space between pills stays clear and transparent, including when sticky. Allow 8px above and below the pills and on both sides inside the actions pill. As the hero leaves the viewport, the sticky header fades in over 200ms, or appears immediately with reduced motion. Below `lg`, only the brand and actions appear.

The full-screen walkthrough uses a 70% page surface over a blurred backdrop in both colour schemes, with neutral outline buttons for playback, navigation, zoom and close. Setup's instruction panel uses `rounded-xl` corners, a compact 2rem title bar with the title beside the window controls, and a 15:8 desktop frame that grows to fit its content. New site shows four labelled framework marks: Astro, Next.js, Nuxt and 11ty.

Existing site uses a dark Mac terminal with decorative window lights (`terminal-close`, `terminal-minimize`, `terminal-expand`), a green `terminal-prompt` and a coral `claude` label. The prompt markers and cursor are visual only; each Copy button copies the command or instruction alone.

In light mode, the Setup tint concentrates behind the introduction (60% night) and drops to 18% over the surrounding landscape. The painting extends 6–10rem (`setup-bleed`) behind the lower Keep cards and the top of FAQ. Mirrored fades cover that overlap plus 115% of Setup’s vertical padding. The blurred copy (`blur-setup`, 4rem) shows through at those edges. Both setup paths use an outlined guide button with a trailing right arrow.

The hero lead uses `on-night` for contrast. On phones, `hero-mobile-shade` darkens the painting across the full width of the copy. A single eased mask blends the painting and its dark base into `bg-background` over the lower 48% of the landscape, fading upward from the page surface. One frosted `rounded-xl` card (`bg-surface/60`, `backdrop-blur-xl`) contains the demo and toolbar, with tabs 2px apart on the left and playback at the far right. The selected tab has a `ring-line-strong` outline; the other tabs keep the same ring at opacity 0. The toolbar has 2px of padding above and below on phones and 4px from `sm` up; the sides stay 4px and 8px. The image sits flush below the toolbar, with 4px of side and bottom padding on phones and 8px from `sm` up.

The hero uses the original *Alpine Daybreak* landscape with a slow approach, drifting mist, a pause control and a dark overlay for readability. The painting runs under the header and its edges blur and fade into the page. Phones download a smaller copy of that painting; the full 1920 px file stays for large screens. The opening slide uses supplied light and dark screenshots of Orso editing a pottery site, cropped to the window edges.

## Elevation & Depth

Depth comes from tone (surface, sand, night), 1px hairlines, and a black-tinted raised shadow. `--shadow-soft` is a light lift; `--shadow-raised` is the stronger lift used on agent windows and raised chrome, not on home product figures. Carousel cards stay flat with a hairline ring, and shadows never tint with the text colour so dark mode shows a shadow rather than a glow.

## Art

The landing page uses original landscapes generated with drawing code. Files, sources and licences are in `public/paintings/CREDITS.md`; ids in `src/lib/paintings.ts`. Crop decorative paintings to fill and use a dark overlay for legibility. The hero and Setup paintings keep a blurred copy under the sharp picture so the edges soften into the page. The hero mist and approach loop pause off screen, from the pause control, and under `prefers-reduced-motion`.

Product shots: the hero tour fills the page column between the gutters (75rem maximum); the walkthrough shows one capture on *Cedar Pass*. Other captures come from the staged demo (`just landing-shots`) in light and dark. Clips (hero, walkthrough start and edit) autoplay muted and loop, and show the still under `prefers-reduced-motion`.


## Shapes

Buttons use `--radius-md` (0.5rem) and are compact, never pills. Product panels, carousel cards and the tab frame use `--radius-md`; large bands are square-edged; the soft feature cards use `--radius-xl`. `full` is reserved for status pills, tags, avatars, carousel arrows and the blog category filters.

## Motion

| Token | Value | Use |
| --- | --- | --- |
| `--transition-duration-quick` | 160ms | Link and nav colour changes |
| `--transition-duration-gentle` | 320ms | Buttons, tab underline, FAQ open/close |
| `--transition-duration-slow` | 700ms | Hero words and tour crossfades |
| `--ease-gentle` | cubic-bezier(0.22, 0.61, 0.36, 1) | Hovers |
| `--ease-settle` | cubic-bezier(0.16, 1, 0.3, 1) | The hero sequence |
| `--motion-stagger` | 45ms | Delay between hero words |
| `--spacing-rise` | 0.75rem | Entrance travel |
| `--spacing-handle` | 0.5rem | Side of the square handles on frame rules |
| `--spacing-grid` | 2.5rem | Cell size of the `bg-grid` hairline grid behind the footer band |

The hero headline arrives word by word, followed by the lead, actions and product panel. Nothing fades in on scroll. Ambient loops are limited to the hero landscape, the logo strips and the release illustration in `RepoOpsArt`. Keep native scrolling. On the landing page, in-page links ease to the section over `--transition-duration-slow` with `--ease-settle`, and jump under `prefers-reduced-motion`. Disable transitions and animations under `prefers-reduced-motion`.

## Components

- **Header**: full width with gutter padding. The wordmark sits on the left. Blog and Help (`site.headerNav`) sit in the right-hand island as Nuxt UI ghost buttons (muted, ink on hover; the current page's link in ink with `aria-current`). Over the home hero the painting is dark, so the wordmark, links, language and GitHub controls use `on-night`, and the hover pill is a light wash of `on-night`. After the hero, and on every other page, they return to muted and ink. One shared `nav-pill` (`bg-mist`, `rounded-full`) slides (`duration-gentle`, `ease-settle`) to the hovered or focused link and fades out when the pointer leaves. Language, GitHub and download controls sit with Blog and Help on the right. The GitHub control is a **Star on GitHub** button with the mark. Below `lg` the label shortens to **Star**. The download is one fully rounded button with a chevron at the end; the whole button opens the menu of Mac builds. The demo fills the remaining viewport below the header.
- **Hero**: full-bleed *Alpine Daybreak* with drifting mist (`HeroLandscape.vue`), a pause control, centred serif headline in `on-night`, brief lead, primary download and quieter tour link, in a `max-w-page` column. The download is one button: Apple mark, **Download Orso**, and a chevron at the end; the whole button opens the menu of Mac builds. The six-screen tour opens paused. During playback a primary-colour progress line runs along the top edge of each screenshot or video. Its labels scroll horizontally on small screens while playback stays within reach.
- **Logos**: from `lg`, the heading and description sit on the left and two softly masked strips of `bg-sand` tiles on the right in a 2:3 split. Smaller screens centre the copy above the tiles. Site tools move left and agents move right (`--animate-logos`, 48s per loop). Hover pauses each row. The marquee always scrolls (it does not honour `prefers-reduced-motion`).
- **TaskStory** (`#how-it-works`): title and **Watch the tour** on one row, then the capture on *Cedar Pass* on the left and four steps on the right (start, write, review, publish). Below `lg`, steps stack above the capture. Choosing a step swaps the capture. Watch the tour, or the capture, opens a full-screen dialog with play, next, previous, zoom and keyboard arrows.
- **RepoCms**: the centred label, title and body in a plain row, then two feature cards side by side from `md` up. Each `bg-sand` `rounded-xl` card opens with a painting (`Painting.astro`, flat `bg-night/20` scrim, `aspect-square`, `sm:aspect-5/4`) behind a `rounded-lg` `shadow-raised` window, then the point's title (`text-heading`, Geist 400) and body. Agents: the activity illustration on Altdorfer's *Danube Landscape*, cropped from the left to show the river; Diff: the `repo-diff` capture on *Moonlit Inlet*.
- **Keep** (after resurf.so): a title row, then a bento grid of `bg-sand` `rounded-xl` cards (`gap-4`, `p-8`, `min-h-80`) — one column on mobile, two at `sm`, four at `lg` where the first and last span two. Each card shows a small decorative illustration (`aria-hidden`) built from real UI parts — white `bg-surface` `rounded-lg` `border-line` `shadow-soft` pieces with Nuxt UI badges and Hugeicons — above its title and line: repo, a file tree on `main` with `launch-week.md` marked Modified; deploy, host chips (Cloudflare, Netlify, Vercel, a dashed "Any host"); rules, a checks list (Branch protection, Required reviews, CODEOWNERS) with `status-live` ticks; agent plan, Claude Code / Cursor / Codex tiles with their marks; nothing to host, a Mac app tile with "No server" and "No database" badges; nothing to undo, a short commit history on `main` using the demo's task names. Copy for the illustrations is in `home.keep.art`.
- **Setup**: a tall, full-bleed band of *Hilltown at Dusk*. The `py-setup` spacing gives the painting room above and below the content. The centre stays sharp all the way to the left and right edges. Left: **Set up Orso**, Existing site / New site, a short line and a help link. Right: a night panel with copy buttons for the setup command and agent prompt, or the Astro starter steps and download button aligned to the bottom.
- **FAQ**: one row split 2:3 — title and intro on the left, hairline accordion on the right (stacked below `md`) — with FAQPage JSON-LD.
- **Blog**: one featured post with cover (or proof-sheet artwork) on the left and date · category, headline and excerpt on the right (stacked on small screens) — above a "Recent posts" bar with rounded category filters and a client-side search. Other posts are stacked hairline list rows (date, category, title, excerpt) — no bordered grid cells. A post is a single `max-w-measure` column: back link, meta, title, lead, cover or proof-sheet artwork, inline TOC when needed, then prose. Keep-reading below uses the same list rows.
- **Help**: `HelpShell` — sticky left nav (search + collapsible categories) beside a `max-w-measure` article column inside `max-w-6xl`. Articles put "On this page" in a collapsible under the lead (same as blog posts). Overview and category pages use stacked hairline lists, not card grids. Prev/next at the foot of an article are plain text links.
- **Compare** (`/compare/` and `/compare/{id}/`, `ComparePage.astro`): the changelog's `max-w-5xl` column. Index is a stacked hairline list. Each comparison: header with back link and the "Reviewed" date, verdict cards as `bg-sand` `rounded-xl` cards (`p-8`, no border, like the TaskStory points), a hairline table (row headers in ink, cells muted, scrolls sideways on small screens), short `max-w-measure` sections, then the cited sources and links to the other comparisons.
- **Footer**: the closing CTA (`#cta` / `#get-orso`) and footer share one full-width *Wildflower Meadow* painting on every page. Anchor it to the bottom so the flowers stay visible on wide screens. A vertical `footer-wash` gradient fades in from the page surface, stays strong behind the links and reveals the landscape behind the cropped `text-on-night/75` Orso wordmark. Below `lg` the wash extends further down to cover the stacked links. Centre the title, body, download + GitHub buttons and platform note. The download is one button: Apple mark, **Download Orso**, and a chevron at the end; the whole button opens the menu of Mac builds. Below, the bear mark, tagline, Product Hunt badge and copyright sit beside four link columns (Product, Resources, More, Legal). The badge uses Product Hunt’s light image, and the dark image when the visitor’s colour scheme is dark. Secondary text and links use `text-ink/80`; links brighten to `text-ink` on hover. External links carry a trailing arrow.

## Do's and Don'ts

Do use the tokens and shared utilities (`page`, `label`, `link`, `button`, `button-quiet`, `chip`). Keep every new product mock monochrome apart from the four status colours. Don't add hex values, Tailwind palette classes, arbitrary colour values or `dark:` colour variants outside the token file. Don't add decorative gradients, stock photography, rounded feature cards, raised shadows on home product figures, or scroll-triggered reveals.

## Voice & Tone

Calm, plain and specific. Lead with the repo reframe and the team handoff; treat the agent as a supporting capability. Say what happens: a draft, a preview, a Publish button. Headlines in sentence case and outcome-led; buttons name the outcome ("Get Orso", "See what it does"). No cleverness that hides the point.

## Editor demo (landing page)

After the page scrolls, a compact dark pill (`AskAi.vue`) sits at the bottom right: **Ask your AI what Orso is**, then ChatGPT, Claude, Perplexity, Grok and Mistral. Grok uses the official logomark. Each icon opens that assistant with the question and the live page plus `llms.txt`. Close hides the bar for the rest of the visit. It stays off the `/try` demo.

The "Edit this page" switch (`EditorMode.vue`, centred at the bottom of every page) opens `/try` on the page's own module (blog and help entries open in Content, other pages in the preview) (`TryDemo.vue`), which shows the real Orso app, running on a fake daemon, full-window under a banner. The app is built from `web/` (`vite build --mode demo`) into `public/app-demo/`; its preview shows the landing page again, embedded, where the pill hides itself. The banner slides down and the app scales up (no fades); the app's own top bar and chat column enter from the top and the right. The app brings its own styles inside the frame, so nothing here styles it.
