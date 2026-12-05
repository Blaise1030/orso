---
name: web-design-craft
description: Design, build, critique and polish web interfaces so they look deliberately crafted rather than AI-generated - landing pages, dashboards, app screens, components, forms, design systems and React/Next.js UIs. Builds with shadcn/ui on Tailwind CSS v4 by default, themed from a chosen visual world so it never looks like stock shadcn. Bundles and automatically applies the official shadcn skill, a Tailwind v4 guide, Impeccable and UI UX Pro Max (anti-AI-slop taste and UX rules), Chrome Modern Web Guidance (214 modern HTML/CSS/JS guides), every Vercel React/UI agent skill (React best practices, composition patterns, view transitions, React Native, Web Interface Guidelines, writing guidelines), Anthropic's design plugin (critique, accessibility, UX copy, handoff, design systems) and the Elephant-Goldfish fresh-eyes review, run on the plan before building and on the result after. Use this whenever the user asks to build, redesign, restyle, polish, review, critique or audit any UI, page, screen or component, writes frontend HTML/CSS/React, or says a design looks generic, bland, templated or AI-made, even if they never say the word design and never name any of these sources.
---

# Web Design Craft

One skill for interfaces a stranger would not guess were generated. Models drift to the statistical middle: every unforced choice (font, palette, layout, copy) lands on the same defaults, and those defaults are what read as "AI-made". This skill makes each choice deliberate, checks the plan with fresh eyes before any code exists, builds against the bundled rulebooks, and checks the result with fresh eyes again.

The user never has to name a source, a checklist or a review step. Everything below runs because the task is UI work. That is the point of the skill: the user asks for a page, and gets the brief, the plan review, the platform guides, the React rules, the render check and the critique without asking for any of them.

## The bundled sources

Everything lives under `references/` beside this file (call this folder `<skill>`). Read files from there; nothing needs the network.

| Source | Folder | What it is for |
|---|---|---|
| shadcn/ui (official skill) | `references/shadcn/` | The component layer: CLI, component selection, composition, forms, icons, styling rules, theming, design-system mapping |
| Tailwind CSS v4 | `references/tailwind/tailwind-v4.md` | The styling layer: setup per project type, `@theme` tokens, the shadcn variable bridge, utilities for the craft floor, dark mode |
| Impeccable (pbakaus) | `references/impeccable/` | Surface modes, craft floor and bans, topical playbooks (typeset, layout, colorize, animate, harden, adapt, optimize, polish...), critique heuristics |
| UI UX Pro Max (nextlevelbuilder) | `references/ui-ux-pro-max/` | Offline search tool over product patterns, 141 UX rules, stack guidelines, chart and icon guidance; quick-reference and pro-rules checklists |
| Modern Web Guidance (GoogleChrome) | `references/modern-web-guidance/` | 214 guides for native HTML/CSS/JS patterns with Baseline status and fallbacks; `INDEX.md` lists them |
| Vercel agent skills | `references/vercel/` | React/Next.js performance rules, composition patterns, view transitions, React Native rules, Web Interface Guidelines, writing guidelines |
| Anthropic design plugin | `references/anthropic-design/` | Critique, accessibility review, UX copy, handoff, design system, user research, research synthesis |
| Elephant-Goldfish Model (google) | `references/egm/` | Reviewer personas (comprehension, zoom-out, design critic, inventive catalyst) used in both goldfish reviews |

### Commands the upstream files mention

The bundled files were written for their own tooling. When one tells you to run something, use the substitute:

| The file says | Do this instead |
|---|---|
| `impeccable shot <page>` | `python3 <skill>/scripts/render_check.py <file or URL> --out <dir>` |
| `impeccable detect ...` | The slop tells in `render_check.py` output, plus a manual pass against section 9. If the user allows npm, `npx impeccable detect <file or URL>` adds deterministic rules. |
| `impeccable font-fetch <Family>` | Load the family from Google Fonts or self-host it; never fall back to the nearest installed font for a display face |
| `impeccable critique-storage`, `audit-storage`, `motion-capture`, `concept-seed`, `comp-*`, `live*`, PRODUCT.md / DESIGN.md flows | Not bundled. Keep findings in the review notes; use section 3's visual-world method for direction |
| `npx modern-web-guidance search/retrieve "<id>"` | Search `references/modern-web-guidance/INDEX.md`, then read `guides/<area>/<id>.md` |
| `python scripts/search.py ...` (UI UX Pro Max) | `python3 <skill>/references/ui-ux-pro-max/scripts/search.py ...` (stdlib only) |
| Writing guidelines "fetch from URL" | Read `references/vercel/writing-guidelines/command.md` (bundled snapshot) |
| A link to `new-work.md`, `critique.md` or `init.md` | Sections 3, 6 and 2 of this file |
| The shadcn skill's "Current Project Context" block (upstream injects `npx shadcn@latest info --json` output there), or a link to `./SKILL.md` or `../SKILL.md` inside a `references/` folder | Run `npx shadcn@latest info --json` yourself in the project (in a monorepo, add `-c <workspace>`; see the stack table); read `references/shadcn/UPSTREAM-SKILL.md` |
| `npx shadcn@latest docs <component>` then "fetch the URLs" | Do it when network is available. Offline, use the component source the CLI installed in `components/ui/` and the rule files |

### When sources disagree

1. The user's brief and explicit choices
2. Accessibility (contrast, focus, labels, keyboard, motion safety)
3. Impeccable's bans and the slop catalog (section 9)
4. shadcn rules for which component to use and how to compose it; Tailwind conventions for styling
5. Modern Web Guidance on platform correctness and fallbacks (for what shadcn doesn't cover: layout, CSS, forms semantics, performance, plain-HTML builds)
6. Vercel rules on React performance and composition
7. UI UX Pro Max suggestions

shadcn's defaults (the stock neutral palette, the preset fonts, the default radius, the Card-grid page) are the newest category average: a page assembled from untouched shadcn blocks is as recognizable as a purple gradient. Use shadcn for structure, behavior and accessibility; take every visual value from the plan's world (section 5, "Theme shadcn from the world").

UI UX Pro Max and Impeccable split the design decision. **UI UX Pro Max reads what is being built**: its product reasoning knows the product type, what its users expect, and which style family and page pattern suit it; that sets the direction in section 3. Its exact hex values and font pairing are the category average, though (purple and Inter for an AI product): keep the style family, the pattern, the "avoid" list, the UX rules and the checklist, and derive your own colors and faces. **Impeccable decides how well it's done**: its craft floor, playbooks and bans shape execution and veto surface treatments. When a recommended style collides with the slop catalog (glassmorphism, aurora gradients), keep what the style is for and drop the banned treatment.

## The gates

Each request runs through gates in order. A gate is done when its record exists: a written brief, a plan, a review with resolved findings, a render report. Don't skip a gate because the user didn't ask for it; they hired the skill so they wouldn't have to. Scale the depth to the request (section 1), never the existence of the gate.

| Gate | What happens | Record |
|---|---|---|
| G1 Brief | Audience, mode, job, constraints, stack; product reasoning from UI UX Pro Max | Brief block |
| G2 Plan | Visual world, tokens sketch, section map, the guides and rules this build will apply | `design-plan.md` |
| G3 Goldfish on the plan | Fresh reviewer reads the plan before any code exists; findings resolved | Plan review + resolutions |
| G4 Build | Read the required references, build the tokens and the first screen, check that screen with a fresh reviewer, then build the rest | First-screen check + code |
| G5 Render and measure | `render_check.py` at 375/768/1280 and dark; exercise the controls | report.json + screenshots |
| G6 Goldfish on the result | A fresh visual reviewer each round until it's clean; one fresh code reviewer at the end; findings resolved | Review + resolutions |
| G7 Deliver | Summary with direction, review changes, trade-offs and the sources ledger | Delivery note |

## 1. Route the request

| Request | Gates |
|---|---|
| New page, screen, site, app view or redesign | All, G1 to G7 |
| Refinement of existing UI ("make the cards bolder", "fix the spacing") | G1 short brief (from the existing code), G4 with the references for the touched area, G5, G6 single reviewer, G7. Skip G2-G3 unless the change alters the visual world. |
| "Review / critique / what do you think" | Critique (section 6). Render first if it's code or a URL. Don't edit unless asked. |
| "Audit this code / check accessibility" | Code audit (section 6) |
| Button labels, errors, empty states, onboarding text | UX copy (section 7) |
| "Spec this for developers" | Handoff (section 8) |
| Tokens, components, "set up our design system" | G1, G2, then `references/anthropic-design/design-system.md` and `references/impeccable/extract.md` |

**Refinement preserves, redesign replaces.** In a refinement keep the incumbent look, behavior, copy and everything outside scope; ask before replacing factual copy or adding claims. In a redesign keep product truth, content, function and constraints, but treat the old look as evidence of what not to repeat. Never split the difference by polishing a look the user asked to replace.

## 2. G1 Brief (the elephant holds the context)

The building agent holds the context (the "elephant"). Infer what you can from the request, the codebase and any existing DESIGN.md, tokens or brand files; ask only for what you cannot infer, in one message. For Persuade and Experience surfaces with no imagery supplied, that message asks for it (photos, product screenshots, illustration, logo files); imagery decides more of the direction than anything else you can ask for.

```
Who:         audience and the real scene of use (where, when, device, ambient light)
Mode:        Persuade | Operate | Read | Experience
Job:         the one thing this surface must achieve; what the first viewport must prove
Product:     what kind of product this is (UI UX Pro Max's product type) and how it should feel: the user's own words if they gave any, otherwise three words for how the strongest products of this kind feel
Assets:      logo, photos, product screenshots and illustration the user supplied or can supply; "none" if none
Constraints: brand assets, required content, browser support, deadline
Stack:       from the default-stack table below, after checking the project (package.json, components.json, framework files)
Facts given: every claim, price, stat, name the user actually supplied, or read from a page the user pointed to (nothing else may appear)
```

### The default stack: shadcn/ui on Tailwind CSS v4

Build with shadcn/ui and Tailwind unless the situation says otherwise:

| Situation | Stack |
|---|---|
| New project, app screen, dashboard or tool | `npx shadcn@latest init --template vite --name <app>` (React + Vite + Tailwind v4 + shadcn) |
| New marketing site, landing page or anything that needs SEO or several routes | `npx shadcn@latest init --template next --name <app>` |
| Existing React project with Tailwind, no shadcn | `npx shadcn@latest init` in the project (it's additive), then add components |
| Existing project with shadcn (`components.json`) | Use it: `npx shadcn@latest info --json` for aliases, base (radix or base), icon library, Tailwind version and CSS file. In a monorepo, run shadcn commands against the workspace you're changing (`-c apps/web`); from the root, `info` returns a `monorepo_root` error that lists the workspaces |
| Existing project on another styling system (CSS modules, styled-components, MUI...) | Refinement: keep the incumbent. New surface: ask once whether to add Tailwind + shadcn; if no answer, keep the incumbent. Never migrate silently. |
| Vue, Nuxt or Svelte project | Tailwind v4 plus the community port (shadcn-vue, shadcn-svelte) if the project uses it or the user agrees; apply the same rules |
| User explicitly wants one HTML file or no build step | Tailwind's browser build (`references/tailwind/tailwind-v4.md` §1) with shadcn's token names and component anatomy written by hand; say it's prototype-grade and give the CLI build command |
| The user names another stack | The user's stack wins |

Install dependencies with the project's package manager. The shadcn CLI and `npm install` need network; if it's blocked, ask the user to allow it rather than hand-copying component sources from the web.

Then, for new work:

1. Read the mode file: `references/impeccable/mode-persuade.md`, `mode-operate.md` or `mode-read.md`. For Operate and Read also read `references/impeccable/operate.md`. For a feature whose task flow is unclear, read `references/impeccable/shape.md` and settle the flow before visuals.
2. Run UI UX Pro Max product reasoning: `python3 <skill>/references/ui-ux-pro-max/scripts/search.py "<product> <audience> <the user's own words about the look, if any>" --design-system -f markdown`. Keep the product type it detected, its style recommendation, the pattern and section order, the "avoid" list and the checklist; they feed section 3. For the recommended style and one or two alternatives, run `search.py "<style name>" --domain style` to read their traits. Record its exact palette and fonts as the rut.
3. If the user supplied research (interviews, survey results, analytics), read `references/anthropic-design/research-synthesis.md` and pull the findings into "Who" and "Job".

**The brief wins.** If the user pins an aesthetic, era, font, palette or reference, honor it even when it appears in the slop catalog. Steering a clear brief toward your own taste is a failure, not a fix.

### Surface modes

Choose the mode from the surface, not the company: a developer tool's landing page is still Persuade; a fashion brand's docs are still Read.

- **Persuade**: landing, marketing, pricing, campaigns. The visitor decides and acts. Full commitment: a point of view, real imagery, one memorable moment.
- **Operate**: dashboards, admin, editors, settings, tools. The visitor completes tasks. Scanability, density, consistency and familiar patterns outrank expression; the brand lives in precise details.
- **Read**: docs, articles, help, changelogs. The visitor understands something. Structure for comprehension, then make reading pleasant.
- **Experience**: portfolios, galleries, showcases. The work leads from the first viewport and the interface recedes.

## 3. G2 Plan: choose a direction from what is being built

Skip the direction for refinements; the incumbent look stands. The chosen direction is the plan's visual world; later sections call it "the world".

1. **Name the rut.** Write the page this category always ships (for a SaaS: purple gradient hero, three icon cards, logo strip, pricing table) and its predictable opposite. UI UX Pro Max's exact palette and fonts belong here too; its style family and pattern do not. All of these are off the table unless the brief asks for them.
2. **Start from the product.** From the brief's "Product" line, UI UX Pro Max's style recommendation and pattern, and the product's own truth (what it does, what it shows, what it promises), set the direction: style family, how it should feel, how much color and contrast, imagery or product visuals, and for Persuade and Experience the one memorable moment. Test it against the category: beside the strongest real products of this kind it should belong among them, look good to the people it's for, and still be recognizably itself. Distinctive but wrong for the product (a heritage-firm look for an AI platform, a toy look for a bank) is a failed direction, not a bold one. Decide imagery here, from the brief's "Assets" line: with no photos, pick a direction that carries without them (type, color, the product's own interface, honest illustration) instead of planning placeholder slots a reviewer will find empty.
3. **Optionally, one signature from the audience.** A motif, a type habit or a color from something the audience knows by heart can make the direction unmistakably this product's. It decorates the direction; it never sets the ground, the palette or the overall look. On Operate/Read surfaces don't costume the UI as the user's instrument (a fake terminal for developers, a cockpit for analysts).
4. **Commit** and derive palette, type pairing, shape language, texture, motion character and imagery from the direction.
5. **Choose light or dark from the use scene and the product**, never by habit.

Product cues that usually hold (the brief overrides them): finance leans on restraint, tabular numerals and plain language; B2B tools on density and one action accent; e-commerce on product imagery; health on calm, legible, generous spacing; editorial on measure and rhythm; portfolios on the work filling the first viewport; kids and games earn bolder color and motion, still with real contrast.

**Write `design-plan.md`** (in the project, or in a scratch folder if the user wouldn't want it committed). Keep it to about a page:

```
Brief:        the G1 block
Rut:          the category default, its opposite, UI UX Pro Max's exact palette and fonts
World:        the direction in one line (style family, feel, where it came from: brief, UI UX Pro Max, product truth), the optional audience signature, and two alternatives with why they lost
Tokens:       ground, ink, accent, semantic colors (with computed contrast ratios), display and text faces, radius, spacing rhythm, motion character
Imagery:      what the page shows and where it comes from (the user's assets, the product's own UI built as real markup, illustration the build can honestly author), or how the direction carries with none
Sections:     ordered list of what appears, with the first viewport described concretely
Copy:         headline and primary CTA drafts; every claim traced to "Facts given" or marked as a placeholder
Components:   the shadcn components each section uses (Button, NavigationMenu, Sheet, Accordion, Card...), and where custom markup is needed instead
Token map:    world tokens -> shadcn variables (--background, --foreground, --primary, --muted, --accent, --border, --ring, --radius, chart colors) and the fonts behind --font-sans and the display face
Platform:     the capabilities this build needs (dialog, popover, table, form validation, container queries, view transitions...) and the Modern Web Guidance guide for each
Stack rules:  the setup command from the default-stack table, and the Vercel rule IDs that apply to this build
Risks:        what could go generic, inaccessible or slow, and how the plan prevents it
```

## 4. G3 Goldfish review of the plan (before any code)

The elephant can't see its own defaults in a plan any better than in a page; it remembers what it meant. A plan that is generic, confusing or built on invented facts is cheap to fix now and expensive after 600 lines of CSS. So the plan gets a goldfish: a reviewer with no memory of the conversation.

**With a subagent tool** (Claude Code: `Agent`): spawn one fresh read-only reviewer. Give it only: the path to `design-plan.md`, the paths to `references/egm/comprehension.md`, `references/egm/zoom_out.md` and `references/egm/design_critic.md` (tell it to adopt those personas in turn), `references/impeccable/craft-floor.md` (the Refuse list), and section 9 of this file. Never pass your reasoning, the conversation or your opinion of the plan. Ask it to answer, with severity (Blocker / Major / Nit), location and a concrete fix for each finding:

1. **Paraphrase.** In its own words: who this is for, what the page must do, what it will look like. A section it can't paraphrase is a Blocker.
2. **Rut test.** Is the chosen world the category default in disguise? Name any slop-catalog item the plan would produce.
3. **Product fit and appeal.** Name the kind of product. Would this direction look at home among the strongest real products of that kind, and would the people it's for find it attractive? A direction that is distinctive but wrong for the product, or likely to render flat and dull, is a Blocker.
4. **Brief fit.** Does every section serve the stated audience, mode and job? Anything required missing?
5. **Zoom out.** Is anything there that the job doesn't need? Anything over-built for the mode?
6. **Truth.** Any claim, number, testimonial or logo not traceable to "Facts given"?
7. **Feasibility and access.** Do the planned contrast ratios pass? Is the type scale legible on a phone? Do the chosen platform features have fallbacks where needed?

**Without a subagent tool:** do a cold read of the plan file only, answer the seven questions literally, and tell the user it was a self-review, not an independent one.

Resolve each finding as in section 5's G6 (Fix / Contest / Escalate / Decline), update `design-plan.md`, and move on. One round, plus one re-check only if a Blocker changed the world or the sections. Escalations go to the user in one message before building; if the user is unavailable, choose the conservative option and list it in the delivery.

## 5. G4-G6 Build, render, review

### G4 Required reading for this build

Read these before writing the code they govern. They are what turns the plan into code that follows each source; skipping them is how the sources get dropped.

| When | Read |
|---|---|
| Always, immediately before the first UI edit | `references/impeccable/craft-floor.md` |
| Always (Tailwind is the default styling layer) | `references/tailwind/tailwind-v4.md` |
| shadcn projects (the default) | `references/shadcn/UPSTREAM-SKILL.md`, then `rules/styling.md`, `rules/composition.md`, `rules/icons.md`, `customization.md`; `rules/forms.md` for any form; `rules/base-vs-radix.md` once you know the project's base; `rules/chat.md` for chat UI; `design-system.md` when theming from a brand spec or building a design system. Run `npx shadcn@latest docs <component>` for each component you use. |
| Always | `references/modern-web-guidance/INDEX.md`, then the guide for every capability listed in the plan, plus `guides/css/css.md`, `guides/html/html.md`, `guides/accessibility/accessibility.md` |
| Forms, inputs, validation | `guides/forms/forms.md` + the matching form guides; `references/impeccable/harden.md` |
| Images, fonts, heavy content, lists | `guides/performance/` guides from the index; `references/impeccable/optimize.md` |
| Typography and color for a new world | `references/impeccable/typeset.md`, `references/impeccable/colorize.md` |
| Layout and responsiveness | `references/impeccable/layout.md`, `references/impeccable/adapt.md` |
| Any motion | `references/impeccable/animate.md`; `python3 .../search.py "<effect>" --domain ux` for timing rules |
| Empty states, first run, onboarding | `references/impeccable/onboard.md` |
| Persuade or Experience surfaces | `references/impeccable/bolder.md` and `delight.md` (`overdrive.md` only when the brief asks for spectacle) |
| Operate surfaces that feel busy | `references/impeccable/quieter.md`, `distill.md` |
| Charts, data tables | `python3 .../search.py "<chart need>" --domain chart` |
| Copy of any kind | `references/anthropic-design/ux-copy.md`; `references/impeccable/clarify.md` |
| React or Next.js | `references/vercel/react-best-practices/UPSTREAM-SKILL.md` (the rule index), then every CRITICAL and HIGH rule file in `rules/` that touches this build (`async-*`, `bundle-*`, `server-*` for Next.js), plus the MEDIUM rules for patterns you use. `references/vercel/composition-patterns/UPSTREAM-SKILL.md` and its rules for any reusable component. `python3 .../search.py "<topic>" --stack react` (or `nextjs`). |
| Route or state-change animation in React | `references/vercel/react-view-transitions/UPSTREAM-SKILL.md` and its `references/` |
| React Native or Expo | `references/vercel/react-native-skills/UPSTREAM-SKILL.md` and its rules |
| Other stacks (Vue, Svelte, Astro, Tailwind, shadcn...) | `python3 .../search.py "<topic>" --stack <stack>` |
| Docs, help, changelogs (Read mode) | `references/vercel/writing-guidelines/command.md` |

Note what you read; it goes in the sources ledger at delivery.

### G4 Build to the system

The defaults below are the floor the references elaborate on; the references win when they're more specific.

**First screen first.** Build the tokens, the fonts and the first viewport (for an app screen: the shell and its main view) before anything else, and render it at 375 and 1280 (`render_check.py`, or a browser tool). Then spawn one fresh visual goldfish with only those screenshots and the brief block, and ask rubric items 1 and 2 of G6 (first two seconds; looks good and looks like this product). A direction that fails here is cheap to change: change it, update `design-plan.md`, and re-check once. Build the remaining sections only after the first screen passes. The whole-page reviews in G6 then judge execution, not direction.

**Tokens first.** Every visual value is a token; components use semantic utilities (`bg-primary`, `text-muted-foreground`), never stock palette classes or raw hex. Check for existing token names before inventing new ones.

**Theme shadcn from the world.** After `init`, open the project's global CSS file (`tailwindCssFile` from `npx shadcn@latest info`) and replace the preset values with the plan's token map:

1. Set every shadcn variable on `:root` and `.dark` from the world (`--background`, `--foreground`, `--card`, `--popover`, `--primary`, `--secondary`, `--muted`, `--accent`, `--destructive`, `--border`, `--input`, `--ring`, `--chart-1..5`, `--sidebar-*`), each pair checked for contrast. Neutrals are tinted toward the world's hue, not zinc.
2. Load the world's fonts (`next/font` in Next.js, `@fontsource` or a `<link>` in Vite) and map them in `@theme inline` (`--font-sans`, plus a display family). Remove the preset font if the world didn't choose it.
3. Set `--radius` (or pin each `--radius-*`) and an own `--shadow-*` scale from the world's shape language.
4. Add world tokens shadcn lacks (display sizes, easing, a signature color) to `@theme`, following `references/tailwind/tailwind-v4.md` §2.
5. Restyle components by editing their `cva` variants in `components/ui/` (change control heights together), not by overriding colors or type through `className`. `className` is for layout.
6. Compose pages from shadcn parts plus custom sections; the section map comes from the plan, not from a block gallery.

For a plain-CSS project (the incumbent isn't Tailwind), use the same token set as custom properties:

```css
@layer reset, base, tokens, components, utilities;
@layer reset { *, *::before, *::after { box-sizing: border-box; } }
@layer tokens {
  :root {
    color-scheme: light dark;
    --ink: oklch(22% 0.02 250);          /* text, tinted toward the brand hue, never pure gray */
    --paper: oklch(98.5% 0.004 250);     /* a ground chosen from the world, not reflexive cream */
    --accent: oklch(58% 0.16 35);        /* actions and state only */
    --accent-soft: color-mix(in oklab, var(--accent), var(--paper) 85%);
    --font-display: "Display Face", serif;
    --font-text: "Text Face", system-ui, sans-serif;
    --step-0: 1rem; --step-1: 1.25rem; --step-2: 1.563rem; --step-3: clamp(1.95rem, 1.4rem + 2.2vw, 3.05rem);
    --space-1: .25rem; --space-2: .5rem; --space-3: 1rem; --space-4: 1.5rem; --space-5: 3rem; --space-6: 6rem;
    --radius-s: 4px; --radius-m: 10px;
    --shadow-1: 0 1px 2px oklch(0% 0 0 / .08), 0 4px 12px oklch(0% 0 0 / .06);
    --ease-out: cubic-bezier(.16, 1, .3, 1);
  }
}
```

The `box-sizing` reset matters: without it `min-block-size` plus padding makes buttons and inputs taller than intended.

**Typography.** A display face with character and a workhorse text face, loaded for real (`font-display: swap`). At least 1.25x between heading and body roles. Body measure 60-75ch, unitless line-height near 1.5 (1.05-1.2 for display). Sizes in `rem`; fluid display with `clamp()`, max at most 2.5x min so zoom still reaches 200%. `text-wrap: balance` on headings, `pretty` on paragraphs. Tracking no tighter than -0.04em; uppercase only for short labels. No fixed `height` on anything holding text. `tabular-nums` only on elements where digits align (counters, figure columns), never on `body`: many fonts widen punctuation in tabular mode, so "RM 4.8M" goes gappy. An emphasized phrase in a headline starts its own line.

**Color.** A neutral ramp tinted toward the brand hue, one accent used sparingly, semantic success/warning/danger. Contrast 4.5:1 for body text; 3:1 for large text, icons, input borders, focus rings. Secondary text on colored surfaces is tinted from that surface, never gray. Never color alone for state. Tints via `color-mix(in oklab, ...)`; don't mix neutrals in `oklch`. Honor `prefers-color-scheme` and add `forced-colors` fallbacks where shadows or gradients carry boundaries.

**Space, shape, depth.** Tight inside groups, generous between them, more space above a heading than below. One radius scale; shadows with offset and blur from one elevation scale. Prefer spacing, type and dividers over boxes; never nest cards.

**Theme the parts you didn't draw**: `::selection`, `caret-color`, `accent-color`, `scrollbar-color`, `:focus-visible`, `text-underline-offset`, `<meta name="theme-color">`.

**Icons and imagery.** One icon library, one stroke weight; no emoji as icons. Real imagery or none; no hero art from piles of SVG primitives; no placeholder `src`. Images get dimensions or `aspect-ratio`, `loading="lazy"` below the fold, `fetchpriority="high"` on the hero.

**Motion.** One authored moment per view. Animate `transform`/`opacity` (and `clip-path`, `filter` when smooth); never `transition: all`. Exponential ease-out; no bounce. 150-250ms for micro-interactions, exits about two-thirds of entrances, 30-50ms stagger. Content starts visible; a failed script never leaves it at `opacity: 0`. Reduced motion per rule (`no-preference` to opt in decorative motion, `reduce` to soften meaningful motion), not a global `0.01ms` hack. Auto-motion over five seconds gets a pause control.

**CSS architecture.** `@layer` order up front, `:where()` for zero-specificity defaults, native nesting, `:has()` for parent-from-child state, `@scope` where proximity should win. Reset specific elements, not everything through `*`. Logical properties where layout should flip in RTL.

**Layout.** Container queries for components, media queries for page structure. `dvh`/`svh`, `env(safe-area-inset-*)`. `minmax(0, 1fr)` for tracks holding text, `min-inline-size: 0` on flex children, `overflow-wrap: anywhere` for emails, URLs and IDs. Wide tables in a focusable, labeled scroll region with a sticky first column. Decorations that hang outside their box need a clipping ancestor on narrow screens. No horizontal scroll at 320px; no disabled zoom. Sticky bars stay one compact row; no modals on load.

**Components and primitives.** In a shadcn project use its components for overlays, menus, forms and feedback (Dialog, Sheet, Popover, DropdownMenu, Field, Empty, Alert, Skeleton...): they already wrap accessible primitives, and the shadcn rules govern their composition. Outside shadcn, or for what it doesn't cover, native primitives come first: `<dialog>` + `showModal()`, `popover` + `popovertarget`/`commandfor`, `<details>`, anchor positioning, view transitions, scroll-driven animations, `@starting-style` with `transition-behavior: allow-discrete`. Baseline widely available features need no fallback; newer ones get feature detection and the fallback the guide specifies, unless the user set a browser policy.

**Accessibility floor.** Landmarks, one `h1`, no skipped levels, `lang`, unique `<title>`. Native elements before ARIA. Visible `<label for>` on every input; hints and errors via `aria-describedby`. Visible focus with 3:1 contrast, never hidden under sticky UI. Targets at least 24x24 (primary touch about 44x44). Named icon buttons, `aria-hidden` decorative icons, alt text. `aria-live="polite"` for async messages; keyboard alternatives for drag and gestures.

**Forms.** Right `type`, `inputmode`, `name`, `autocomplete`; never block paste; validate on blur, clear errors as soon as valid, focus the first error on submit; keep input on error; submit stays enabled until the request starts.

### G5 Render and measure

```
python3 <skill>/scripts/render_check.py <file.html or http://localhost:PORT/path> --out <dir>
```

It screenshots 375, 768 and 1280px in light plus dark at the widest and narrowest, and reports overflow (with the offending elements), page and console errors, heading structure, unsized or alt-less images, small targets, unnamed buttons, tiny text, fonts that failed to load, and slop tells (gradient text, `transition: all`, side stripes, kickers, reflex fonts). Needs Python Playwright; if it's missing, ask to install it (`pip install playwright && playwright install chromium`) or use a browser tool and check the same things by hand.

Look at every screenshot. Fix everything one look reveals before rendering again. Then use it: click through the main controls, open and close dialogs with the keyboard, trigger empty and error states, and read every string the interface builds from templates (stitched strings produce copy like "whole beans, whole beans").

### G6 Goldfish review of the result

Two fresh read-only reviewers with different jobs and different timing. The visual goldfish runs every round, because looks are what change between rounds. The code goldfish runs once, after the visual rounds stop: its findings are fixed and re-rendered (G5), with no new review round unless a fix changes what a visitor sees. A refinement gets the visual goldfish only, plus the code goldfish when the change touched logic, state or markup structure. Give each only what's listed, never your reasoning or the conversation:

- **Visual goldfish**: the screenshots, the brief block (not the full plan, so it judges what a visitor sees), `references/impeccable/critique-rubric.md`, `references/anthropic-design/design-critique.md`, section 9 of this file, and `references/ui-ux-pro-max/pro-rules.md` (its pre-delivery checklist). Rubric below.
- **Code goldfish**: the source files, `report.json`, `references/vercel/web-interface-guidelines/command.md`, `references/anthropic-design/accessibility-review.md`, the Critical Rules of `references/shadcn/UPSTREAM-SKILL.md` with its `rules/` files, §8 of `references/tailwind/tailwind-v4.md`, and for React the Vercel rule index files. It reports in `file:line - issue -> fix` form, and also flags preset shadcn values left in the global CSS. It takes `report.json` as measured and doesn't re-check what it already reports (overflow, console errors, headings, targets, fonts, slop tells, stock classes).

Visual rubric:

1. **First two seconds.** What draws the eye first, and is that right? Is the purpose obvious? Would a stranger guess this was AI-generated? Name the tells.
2. **Looks good, and looks like this product.** Is it attractive to the people it's for? Would it hold up beside the strongest real products of this kind, and does it read as that kind of product? Flat, dull, low-contrast or wrong for the category is Major even when nothing is technically broken.
3. **Brief fit.** Serves the audience, mode and job? Every required element present and findable?
4. **Hierarchy and layout.** Reading order, emphasis, rhythm, alignment, density for the mode.
5. **Consistency.** Tokens, type, radius, icons and behavior applied evenly.
6. **Accessibility.** Contrast, focus, targets, text size, labels.
7. **Copy.** Specific, human, consistent; no buzzwords; no invented facts.

Each finding: severity, where, what's wrong, a concrete fix. Severity is about the visitor, for both reviewers and for the plan review in G3:

- **Blocker**: a visitor can't do the job, or something is broken, inaccessible or untrue.
- **Major**: a visitor would notice and think less of it: looks wrong for the product, dull, confusing, hard to use on a phone.
- **Nit**: everything else, including rule and convention breaches no visitor would notice, unless they cause a bug.

**Without a subagent tool:** look at the screenshots before re-reading any code, answer both rubrics literally, and tell the user it was a self-review.

**Resolve** every finding, in the elephant's context:

- **Fix**: valid; change the design.
- **Contest**: the reviewer misread something. Cite evidence it could have seen (a brief line, a user instruction, a visible element). "It was intentional" is not evidence.
- **Escalate**: a real trade-off only the user can decide (brand risk, content they must supply, a pinned choice the reviewer dislikes).
- **Decline**: a nit not worth changing; note it.

Don't add things only to satisfy a reviewer who lacks context a real visitor would have, and never contest a comprehension gap: if a fresh reader can't tell what the page is for, the page is missing something.

**When to stop:** the first visual round with no unsettled Blocker or Major, or three visual rounds at most. Re-render (G5) after each round of fixes. Then run the code goldfish, fix, re-render, and list open findings by severity.

## 6. Critique and audit

**Design critique** (screenshots, mockups, live pages): render first if you can, then follow `references/anthropic-design/design-critique.md` with the heuristics in `references/impeccable/critique-rubric.md`. Match feedback to the stage (exploration gets direction, polish gets detail), be specific, explain why, propose a fix, and say what works. Always state whether it reads as generated and which tells. For the critique to be fresh, run it as a goldfish when a subagent tool exists.

**Code audit** (HTML/CSS/JSX): apply `references/vercel/web-interface-guidelines/command.md` (its output format), `references/anthropic-design/accessibility-review.md`, `references/impeccable/audit.md`, and for React the Vercel rule files. Group by file, one line per issue as `file:line - issue -> fix`, `✓ pass` for clean files, ordered by the priority list in "When sources disagree".

## 7. UX copy

Follow `references/anthropic-design/ux-copy.md` and `references/impeccable/clarify.md`. In short: verb-plus-object buttons ("Save changes", never "Submit"); errors say what happened, why, and how to fix it; empty states say what this is, why it's empty, and the action that fills it; confirmations name the action and its consequence; loading text ends with `…`. Curly quotes, non-breaking space between number and unit, `translate="no"` on brand names.

**Don't invent facts.** Statistics, prices, delivery times, customer counts, testimonials, guarantees and addresses come from the user. When the layout needs one you don't have, use a clearly marked placeholder and list it in the delivery. A made-up "10x faster" is both slop and a liability.

## 8. Developer handoff

Follow `references/anthropic-design/design-handoff.md`: overview, layout grid and breakpoints, tokens by name, components with variants, a states table (default, hover, focus, active, disabled, loading, error, empty), responsive behavior, edge cases (long text, slow network, missing data), motion specs with reduced-motion behavior, and accessibility (focus order, roles, keyboard, announcements).

## 9. The AI-slop catalog

Defaults generators reach for when nothing forces a choice. A brief can ask for any of them; if one appears and the brief didn't ask, you weren't deciding. Rewrite the element instead of softening it.

**Color and surface**: purple-to-blue or violet gradients; cyan or neon on near-black; reflexive warm cream backgrounds; gradient text; colored glow shadows, zero-offset halos, radial spotlight blobs; frosted glass as decoration; hairline border plus wide soft shadow on every card; decorative grid or stripe backgrounds.

**Layout and components**: the grid of identical icon-tile cards; cards in cards; a colored stripe down one side of a rounded box; the hero-metric block (giant number, small label, three stats); kicker or eyebrow labels above headlines (banned unless the user explicitly asks); "01 / 02 / 03" numbering when sequence doesn't matter; everything centered; every section the same height and entrance animation; one spacing value everywhere; pulsing "live" dots without live data; blinking cursors; marquees; hard offset shadows outside a deliberate neobrutalist world; monospace as a "technical" costume; emoji icons; hero art from SVG primitives.

**Stock shadcn and Tailwind**: the preset palette and font left in place; zinc/slate neutrals with one blue or violet primary; `rounded-xl` cards with `shadow-sm` as every section's container; a page of gallery blocks stacked in their authors' styles; stock palette classes (`bg-indigo-600`, `text-slate-500`) in components; `max-w-7xl mx-auto` center column with `py-24` on every section; a Badge pill above the hero headline.

**Type**: reflex faces (Inter, Roboto, Geist, Plus Jakarta Sans, Space Grotesk, Fraunces, Poppins) when the brand didn't choose them; oversized italic serif heroes; a full sentence at display size; crushed tracking; a flat scale.

**Copy**: streamline, empower, supercharge, unlock, seamless, world-class, enterprise-grade, next-generation, cutting-edge, revolutionize; "Not a tool. A platform." cadence; em-dash saturation; "Get started" and "Learn more" everywhere; lorem ipsum; fake testimonials and logos.

**Quality failures that look generated**: low contrast, gray on color, tight leading, lines over 80 characters, cramped padding, text flush to the viewport edge, headings closer to the previous block than to their own content, overflow, content stuck invisible after a failed reveal.

## 10. G7 Deliver

Before handing over, confirm on the rendered result: brief honored and the world visible; it looks good and at home among the strongest products of its kind; nothing from section 9 unless asked; no overflow at any width; contrast passes in every theme; full keyboard path with visible focus; all states designed; semantic HTML; tokens used consistently; real fonts load; images sized; motion handles reduced-motion; copy specific with no invented facts; controls exercised; browser surfaces themed; the first-screen check, the plan review and the result reviews done, or self-review disclosed.

Then tell the user, briefly: the direction and why; what the plan review and result review changed; open trade-offs and placeholders they must fill; and the sources ledger, so they can see every source was applied:

```
Sources applied
- Stack: Next.js + Tailwind v4 + shadcn (radix); theme rebuilt from the world, preset values removed
- shadcn: styling, composition, icons, forms rules; Button, NavigationMenu, Sheet, Accordion, Field
- Tailwind: @theme tokens, shadcn bridge, dark variant
- Impeccable: craft-floor, mode-persuade, typeset, layout, animate
- UI UX Pro Max: --design-system "<query>" (pattern and avoid list kept, palette rejected as the rut); --stack react
- Modern Web Guidance: dialog, popover, form validation; css, html, accessibility
- Vercel: async-parallel, bundle-dynamic-imports, rerender-no-inline-components; composition patterns; Web Interface Guidelines review
- Anthropic design: ux-copy, design-critique, accessibility-review
- Goldfish: plan review (2 fixed, 1 escalated); result review, 2 rounds (7 fixed, 1 contested)
```

List only what was actually read and applied. If a source didn't apply (no React, so no Vercel React rules), say so in one line instead of dropping it silently.

---
Bundled sources keep their own licenses (see each folder's LICENSE and the repo's NOTICE): pbakaus/impeccable (Apache-2.0), nextlevelbuilder/ui-ux-pro-max-skill (MIT), GoogleChrome/modern-web-guidance (Apache-2.0), vercel-labs/agent-skills, web-interface-guidelines and writing-guidelines (MIT), anthropics/knowledge-work-plugins (Apache-2.0), google/elephant-goldfish-model (Apache-2.0).
