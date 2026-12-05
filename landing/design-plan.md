# Design plan: orso landing page (`landing/`)

## Revamp direction (2026-12-05)

The first screen should make the review promise immediate: writers can change the real site, while owners keep every change in Git. Keep the existing factual copy, release links, product captures, and static Astro build. Use a restrained editorial layout with warm pale paper, near-black ink, fine rules, and a small red review mark. Newsreader gives the page a distinct voice while Schibsted Grotesk keeps controls and explanations contemporary. The real review screen is the sole large visual, shown directly below the offer and action.

The page then moves through four numbered workflow moments with alternating copy and product captures, the existing stack and ownership proof, setup, and FAQ. Keep native links, details, and copy button, visible focus, responsive image crops, reduced motion, and light and dark support. Check the static build and rendered layouts at phone, tablet, and desktop widths.

## Brief
- **Who:** developers who own a company's Astro site in Git, and the content leads they would hand it to. They evaluate on a laptop at a desk during the workday, often in a dark-mode OS, then forward the page to the other party.
- **Mode:** Persuade.
- **Job:** get a developer to download the Mac app (or star or read the repo) once they believe content people can edit the real site without ever bypassing pull-request review. The first viewport must prove "edits are reviewed changes in your own repo", and show the real product.
- **Product:** an open-source desktop site editor / Git-based CMS. Should feel *trustworthy, editorial, calm-but-confident*.
- **Assets:** real product stills (light + dark) for workspace, task-new, task-edit, review inbox/conversation/changes, publish/merged, repo diff and setup; webm clips (hero-workspace, task-new, task-edit); bear mark SVG (CC0); stack/agent logos (Astro, Markdown, GitHub, Claude, Cursor, Codex, OpenCode).
- **Constraints:** standalone Astro project at `landing/`; leave `site/` untouched; static output; light and dark from `prefers-color-scheme`.
- **Stack:** Astro 7 + Tailwind CSS v4 (`@tailwindcss/vite`). No React, so no shadcn; native elements (`<details>`, links, buttons) with shadcn-style token names.
- **Facts given** (from `site/src/i18n/messages/en.json`, `site/src/site.ts` and the README): Your repository is already a CMS; Mac app, free, open source, MIT; macOS 11+, Apple Silicon and Intel; forms, a live preview and their own AI agent; every edit is a pull request; nothing goes live until someone clicks Publish; tasks = branches; Reviews inbox with Approve / Send back; What changed diff; Publish merges to main and the existing deploy puts it live; branch protection, required reviews and CODEOWNERS apply; agents are Claude, Cursor, Codex, OpenCode (OpenCode is free, no account); Orso adds no AI charges; Astro 7, Markdown and GitHub; no server, no database; uninstalling leaves the site intact; the setup skill is `npx skills add Blaise1030/cms --skill setup-orso`; downloads at `github.com/Blaise1030/cms/releases/latest/download/orso-<target>.dmg`; every save is a checkpoint you can roll back.

## Rut
- Category default: a dark slate hero with a purple/blue gradient and glow, a centred headline, a Badge pill, three icon cards, a logo strip, then a pricing table. The current `site/` is the quieter version of the same thing (Geist, zinc neutrals, a blue accent).
- Its predictable opposite: a brutalist mono "terminal" page.
- UI UX Pro Max said: Flat Design, Hero + Features + CTA, slate `#0F172A` / `#020617` with gold `#A16207`, Poppins + Open Sans. Its palette and fonts are rejected. Kept: flat (no glow, no gradients), a sticky CTA plus a bottom CTA, the install command shown, no marketing fluff.

## World
**The proof desk.** The page is set like an edited galley proof: newspaper serif headlines, ruled columns, a margin that carries the notes, and the editor's red pencil (strike-through and caret) plus the green insertion of a diff. This comes straight from the product's truth: every change is a marked-up proof that someone approves before it runs. It sits among editorial tools (Ghost, iA Writer, Linear's changelog) while still reading as a developer tool, because the green and red are literally the diff colours.
- **Signature (from the audience):** proofreader's marks, which both writers and reviewers already know.
- **Memorable moment:** the hero headline is a tracked change: "Your repository is already a ~~website~~ CMS." A red pencil line draws through "website" once on load; "CMS" sits inline in diff green on an insert-wash highlight. Static and readable with motion off.
- **Lost alternatives:** (a) "Bear country": Altdorfer landscape paintings with a forest palette, which is pretty but says nothing about review and reads heritage; (b) "Blueprint": a technical-drawing grid on blue, which is a decorative-grid slop tell and cold for content people.

## Tokens (OKLCH; contrast to be computed in build and recorded below)
| Token | Light | Dark | Use |
|---|---|---|---|
| paper | 97.6% 0.008 165 | 17% 0.018 170 | ground (cool proof stock, not cream) |
| paper-raised | 99.4% 0.004 165 | 21% 0.02 170 | code blocks, screenshot mats |
| ink | 23% 0.035 170 | 94% 0.01 165 | text, primary button fill (deep spruce) |
| ink-muted | 44% 0.03 170 | 74% 0.02 165 | secondary text |
| rule | 87% 0.014 165 | 32% 0.02 170 | hairlines |
| mark | 53% 0.19 30 | 72% 0.15 35 | red pencil: strikes, carets, focus ring |
| insert | 45% 0.11 155 | 80% 0.13 155 | inserted text, success |
| insert-wash | 93% 0.045 155 | 30% 0.06 155 | highlight behind inserted words |
- **Faces:** Newsreader (display, variable optical size, 400–500, roman, no italic heroes); Schibsted Grotesk (text, a newspaper house sans); JetBrains Mono only for real code (the install command, file names).
- **Scale:** body 1.0625rem/1.55; small 0.875rem; heading 1.5rem; title clamp(2rem→3rem); display clamp(2.6rem→5.25rem), line-height 1.02, tracking -0.02em.
- **Radius:** 2px on controls, 6px on screenshot frames. Flat: one shadow token only, for screenshots (`0 1px 2px` + `0 12px 32px -12px`, ink-tinted).
- **Spacing:** a 4px base; sections at 7rem/4.5rem (desktop/mobile); groups at 1–1.5rem.
- **Motion:** ease-out-expo, 180ms on interactions; the single hero sequence takes about 900ms in total.

## Imagery
Only the real product: the hero-workspace clip (with a still poster, `<picture>` light/dark) in the hero; the task-new, task-edit, review-inbox, review-changes and task-publish stills for the steps; the repo-diff still; the setup-projects still. Logos only as the actual marks. No illustration.

## Sections
1. **Header** (sticky, one compact row): the bear mark and "Project Orso", an "Alpha" label set in small caps text (not a pill); links to How it works, FAQ and GitHub; a "Download for Mac" button.
2. **Hero** (first viewport at 1280): a left-aligned headline in Newsreader display with the tracked-change moment; the body copy beside it in a margin-note column at ≥1024px (stacked below on mobile); primary "Download for macOS" (Apple Silicon), a text link "Intel Mac", and a secondary "View source on GitHub"; the note "Free and open source. Content stays in your repo." The product clip follows full-width in a thin ruled frame and is cropped into the first viewport at 1280×800.
3. **Works with** (one ruled line): "Astro · Markdown · GitHub" and "Claude · Cursor · Codex · OpenCode" as logos with labels, plus the sentence about no AI charges. Not a card strip.
4. **How it works** (id `how-it-works`): four steps (Start a task / Edit, or ask the agent / You review / Publish). The sequence matters, so steps are numbered with proof-margin numerals in the left margin column and a screenshot in the main column. Review shows the changes diff still; Publish shows the publish still.
5. **GitHub is the CMS. Agents are the editors.** Three short points as a ruled three-column text set (no icons, no cards), next to the repo-diff still.
6. **What you keep:** six items as a two-column ruled definition list ("Your repo." / "Your deploy." ...).
7. **Set it up in an afternoon** (id `get-orso`): three steps, the setup-skill command in a copyable code block, requirements and the setup still.
8. **FAQ** (id `faq`): the seven questions as native `<details>`.
9. **Closing CTA + footer:** "Give your content team the site. Keep the pull requests." with both download buttons and GitHub; a footer with the licence, releases, issues and the bear.

## Copy
- H1: "Your repository is already a ~~website~~ CMS." (the struck word is decorative and marked `aria-hidden`; the accessible name reads "Your repository is already a CMS.")
- Primary CTA: "Download for macOS"; secondary: "View source on GitHub". Every other line is reused from Facts given.

## Components
Custom Astro components only: Header, Hero, Stack, Steps, Thesis, Keep, Setup, Faq, Closing, Footer, Shot (a light/dark `<picture>`), and CopyButton (a tiny inline script). Native `<details>` handles the FAQ.

## Token map
Tailwind `@theme inline` maps `--color-background`→paper, `foreground`→ink, `muted-foreground`→ink-muted, `border`→rule, `primary`→ink, `primary-foreground`→paper, `ring`→mark, plus mark/insert/insert-wash. The default palette is cleared with `--color-*: initial`.

## Platform
`<details>`/`<summary>` (accessibility guide), `<picture>` with `prefers-color-scheme` sources, `<video>` with `preload="none"`, `prefers-reduced-motion`, the Clipboard API with a fallback that selects the text, `color-scheme`, `text-wrap: balance`.

## Stack rules
`npm create astro@latest landing -- --template minimal`, then `npx astro add tailwind`. Fonts via `@fontsource-variable/newsreader`, `@fontsource-variable/schibsted-grotesk` and `@fontsource-variable/jetbrains-mono`. No Vercel React rules (no React).

## Risks
- Newsreader at hero size can read "heritage"; the diff green/red and real product UI keep it a software tool. Watch for this in the first-screen check.
- The struck word must not confuse screen readers: render it `aria-hidden`.
- Mobile: the margin column collapses; the step numerals move inline.
- The hero clip is ~350 KB: use the still as the LCP poster and lazy-start the video.

## G3 plan review — resolutions
- Fix (Major): hero body quotes `home.hero.body` ("…Every edit is a pull request you review. Nothing goes live until someone clicks Publish."); the hero frame gets a margin note naming the task, since the clip shows a task with its changes count.
- Fix (Major): one label everywhere, "Download for macOS", with "Apple Silicon" beside it. The Intel link is separate. Targets are pinned to `aarch64-apple-darwin` / `x86_64-apple-darwin` `.dmg`.
- Fix (Major): sections 5 and 6 merged into "GitHub is the CMS. Agents are the editors.": the thesis as prose beside the repo-diff still, then the six keep items as a ruled list. 8 sections total.
- Fix (Major): the steps carry the world. Each step's margin note puts its key phrase in an `insert-wash` highlight, and the step numerals are set in `mark` red.
- Fix (Major): the secondary button is outlined in ink-muted (≥3:1). `rule` is only for decorative hairlines.
- Fix (Major): the tracked change is inline at all widths ("already a ~~website~~ CMS."), so nothing sits above the line. "CMS" is visible by default; only the pencil stroke animates, via a scaleX clip.
- Fix (Nit): the dropped draft was removed from the Memorable moment. Copy source: `site/src/i18n/messages/en.json`, which counts as Facts given.
- Decline (Nit): the red focus ring stays; checked against the headline in the render.
- Escalate: `.github/workflows/release.yml` has uncommitted changes, so confirm the versionless `orso-<target>.dmg` aliases ship before going live.

## Build changes after review (G4 first-screen check, G6 round 1)
- Hero: the struck-word headline was dropped (a fresh reader found "website → CMS" confusing). The headline is the plain brand line. The one motion moment is the green insertion sweeping across "Every edit is a pull request you review." The hero shot is now the What changed diff with Send back / Approve, with a close-up crop below 640px.
- Steps: every still is capped at its 1× size so the app shows at one scale. Step 2 uses the task-edit still instead of the unreadable full-window clip, and the clip is removed.
- Thesis: the image is dropped (it repeated step 4). The three points are set as lede prose.
- One heading system: a serif h2 in the main column for every section. The margin labels are removed (they read as kickers).
- Night tokens for the closing band, so dark mode doesn't invert it to a bright slab. The closing band gains a GitHub link.
- Contested: "toolbar over the diff" was the local Astro dev toolbar (now disabled in dev), not part of the capture.
- Declined: rewriting "More agents, more opportunity." (the user's own copy); the sample dates inside the captures (fixed assets).

## Measured contrast (light / dark)
ink/paper 15.6 / 16.0 · ink-muted/paper 7.2 / 8.3 · insert/insert-wash 5.8 / 7.5 · mark/paper 5.4 / 7.2 · on-night/night 15.6 / 14.5 · on-night-muted/night 10.3 / 9.0 · control borders (ink-muted) 7.2 / 8.3
