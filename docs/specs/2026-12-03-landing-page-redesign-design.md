# Landing page redesign

Date: 2026-12-03. Status: approved in conversation, awaiting spec review.

## Goal

Rebuild `site/`'s landing page (`src/pages/[...locale]/index.astro`) so it shows what Orso is now: a Mac app that lets a content team edit a site in its Git repo, through tasks, a live preview, their own AI agent, a Reviews inbox and Publish.

**Reader:** a developer who owns the Astro repo and is deciding whether to set Orso up for their content team. The content team uses it day to day, but the developer installs it and approves the changes.

**Ideas the page must get across** (from the user):

1. **Hand off the site.** The developer stops being the bottleneck for copy changes.
2. **Review loop.** Task → Reviews → Approve / Send back → Publish. Every edit is a pull request the developer controls.
3. **AI that edits the site.** Writers use their own agent for changes a form can't make.
4. **Zero lock-in, real app.** A Mac app with nothing to host. It reads the Markdown already in the repo, and uninstalling changes nothing.
5. **GitHub as the CMS opens the door to agent-based editing.** Agents edit files in repos, and every edit comes back as a reviewable diff.

**Success:** a developer can explain the loop (task → review → Publish), say why a repo works better than a CMS database for agents, and see what they keep, without leaving the page.

## Constraints

- The hero headline stays **"Your repository is already a CMS."** (decided by the user).
- Product visuals are **real screenshots, captured by hand** in the Mac app (decided by the user). No new coded Vue mocks.
- Follow `site/AGENTS.md` and `site/DESIGN.md`. Use the design tokens and the six type roles only, Nuxt UI components, Hugeicons, all copy in `src/i18n/messages/en.json`, no scroll-triggered reveals, and the single hero `.word` sequence.
- Crowdin owns `zh.json` and `ms.json`. Change only `en.json`. Missing keys fall back to English.

## Page structure

Sections render in this order from `index.astro`:

| # | Section | Component |
|---|---|---|
| 1 | Hero | `sections/Hero.astro` (rewrite) |
| 2 | Works with your stack | `sections/Logos.astro` (keep, make it smaller) |
| 3 | One task, start to finish | `sections/TaskStory.astro` (new) |
| 4 | Why the repo makes a better CMS | `sections/RepoCms.astro` (new) |
| 5 | What you keep | `sections/Keep.astro` (new) |
| 6 | Set it up in an afternoon | `sections/Setup.astro` (rewrite the unused leftover) |
| 7 | FAQ | `sections/Faq.astro` (trim the questions) |
| 8 | Closing call to action | `Footer.astro` `#cta` (new copy) |

Delete `HowItWorks.astro` and `Bands.astro` and the Vue mocks only they use (`BentoHeroEditor`, `PreviewFrameMock`, `AgentComposerMock`, `BranchPickerMock`, `GitDiffMock`, `HistoryTimelineMock`, `SlashMenuMock`, `BentoBranchTile`, `BentoPreviewTile`, `PageDetailsMock`), along with the unused leftovers (`Ops`, `AgentBand`, `Cta`, `CtaBand`, `Proof`, `OpsCarousel`). Check every import with grep before deleting. Remove the `home.*` message keys that no section uses any more. Update the section list in `site/AGENTS.md`.

## Section content

### 1. Hero
- Headline: "Your repository is already a CMS." (same `.word` animation as now).
- Subhead: "Orso is a Mac app that lets your content team edit the site in your repo, with forms, a live preview and their own AI agent. Every edit is a pull request you review. Nothing goes live until someone clicks Publish."
- Buttons: `DownloadButton` (main) and "See how it works", which links to `#how-it-works` (the anchor the header nav already uses).
- Note: "Free, open-source Mac app. Content stays in your repo."
- Image: the `hero-workspace` shot.

### 2. Works with your stack
Keep the current component and copy. Reduce the vertical padding so it reads as a strip, not a full section.

### 3. One task, start to finish (`id="how-it-works"`)
- Title: "From request to live page, without you writing a line."
- Four steps that alternate text and screenshot (screenshot on the right for steps 1 and 3, on the left for 2 and 4; stacked on mobile). Each step has a number, a heading, a body and a shot. The captions follow one example task, "New post: Launch week".

| Step | Heading | Body | Shot |
|---|---|---|---|
| 1 | Start a task | The live site can't be edited directly. A writer clicks New task, gives it a title, and every save after that goes on its own branch. | `task-new` |
| 2 | Edit, or ask the agent | Forms and rich text for posts and pages. For anything a form can't do, such as a new section or a layout change, they ask their own agent in plain English and watch the preview update. | `task-edit` |
| 3 | You review it | The task lands in your Reviews inbox. Check the preview and What changed, then Approve or Send back with notes, the same as any pull request, because it is one. | `task-review` |
| 4 | Publish | Once it's approved, Publish merges to `main` and your existing deploy puts it live. Branch protection still applies. | `task-publish` |

### 4. Why the repo makes a better CMS
- Title: "GitHub is the CMS. Agents are the editors."
- Three points, each with an icon, a heading and a body:
  - **Agents already speak Git.** Content is Markdown and code in a repo, which is the format coding agents are built to edit. No CMS API, no plugin, no export.
  - **Every edit is a diff.** Whether a person or an agent made it, you review it in a pull request, with a preview deploy, checks and history. A bad change is one revert away.
  - **More agents, more opportunity.** Writers bring the agent they already pay for, and the same repo works with whatever agent comes next. Anything that can open a pull request can edit your site.
- One wide shot below the points: `changes-diff`.

### 5. What you keep
- Title: "What you keep".
- A six-tile grid (3×2 on desktop, 2 columns on tablet, 1 on mobile), each tile with an icon, a heading and one line:
  - **Your repo.** Content stays as Markdown in Git. There's nothing to migrate.
  - **Your deploy.** Cloudflare, Netlify or anything else that builds from `main`.
  - **Your rules.** Branch protection, required reviews and CODEOWNERS all apply to Orso's pull requests.
  - **Your agent plan.** Writers use the agent subscription they already pay for. Orso adds no AI charges.
  - **Nothing to host.** It's a Mac app with no server and no database.
  - **Nothing to undo.** Uninstall it and the site still builds, deploys and keeps its full history.

### 6. Set it up in an afternoon
- Three numbered steps:
  1. **Download the Mac app.** (This step has the `DownloadButton`.)
  2. **Open your repo.** Sign in with GitHub, pick the repo, and Orso starts the preview.
  3. **Run the setup skill.** It adds the integration and `orso.yml` on a branch you review. Starting from scratch instead? Use the built-in Astro template.
- Requirements line: "macOS 11 or later · Astro 7 · a GitHub repo", linking to `/help/is-my-site-compatible/`.

### 7. FAQ
Keep these keys: `sites` (what it adds to the repo), `live`, `break`, `agent`, `requirements`, `free`, `stop`. Remove `who`, `migrate`, `git`, `github` and `cms`. The answers already cover their content. Keep the `FAQPage` JSON-LD in step with the visible questions.

### 8. Closing call to action
Footer band title: "Give your content team the site. Keep the pull requests." Keep the `DownloadButton` and the platforms line.

## Screenshots (captured by hand)

The user captures these in the Mac app, using the starter template site and a task called "New post: Launch week".

**Format:** each shot as a light and a dark PNG, `src/assets/app/<id>-light.png` and `<id>-dark.png`. Capture at 2× (Retina) with the window at 1600×900 points, so files are 3200×1800, the same as the current shots. `lib/appShots.ts` loads them, and `AppShot.vue` renders them unchanged. Hide personal data (avatars, emails, private repo names) before capturing.

| id | Screen | State to set up |
|---|---|---|
| `hero-workspace` | Content tab | A blog post open in the editor, preview beside it, assistant open with one exchange, task status visible in the header |
| `task-new` | New task panel | Panel open, title "New post: Launch week" typed, description filled |
| `task-edit` | Content + assistant | Post body being edited, assistant mid-reply ("Added a launch timeline section…"), preview showing the new section |
| `task-review` | Reviews → task page | Conversation tab with a description and one comment, Approve and Send back visible |
| `task-publish` | Task status menu | Status **Approved**, menu open showing Open deployed preview, View on GitHub, Publish |
| `changes-diff` | Changes view | Changed-files tree on the left, a Markdown diff with additions highlighted on the right |

**Until the shots exist,** the build would fail (`appShot()` throws on a missing file). The implementation reuses existing shots as stand-ins (`hero-content` → `hero-workspace`, `how-drafts` → `task-new`, `how-agent` → `task-edit`, `how-review` → `task-review`, `hero-publish` → `task-publish`, `hero-history` → `changes-diff`), named in one map in the section components. The user then drops in the real files and removes the map.

## Testing

- `npm test` in `site/`: the build plus `scripts/*.test.mjs`. The design-token test, the sample-articles test and the manifest test already fail on `main` (the coffee button colours, among others), so check that nothing new fails.
- Check the page in `astro dev` at 375 px, 768 px and 1280 px, in light and dark, and with reduced motion on.
- Check that `#how-it-works` scrolls from the hero's second button, and that the FAQ JSON-LD matches the visible questions.

## Out of scope

- Writing a capture script (the user chose manual capture; `e2e/scripts/landing-shots.mjs` exists and can be revisited later).
- Changes to Blog, Help, nav or footer links.
- Translations (Crowdin).
