# Landing page redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rebuild `site/`'s landing page around a developer handing the site to their content team: hero, task story, why the repo is the CMS, what you keep, setup, FAQ, CTA.

**Architecture:** One Astro component per section in `site/src/components/sections/`, rendered in order by `src/pages/[...locale]/index.astro`. Copy lives in `src/i18n/messages/en.json` under `home.*`. Product images are real app shots resolved by a new `landingShot()` helper that falls back to existing shots until the hand-captured files arrive.

**Tech Stack:** Astro 7, Vue islands, Nuxt UI, Tailwind v4 tokens, `node:test` source/dist tests in `site/scripts/`.

**Spec:** `docs/superpowers/specs/2026-12-03-landing-page-redesign-design.md` (read it: it has the exact copy for every section and the screenshot list).

## Global Constraints

- Work in `/Users/blaise/Developer/cms-landing/site` on branch `feat/landing-redesign`. Run `npm ci` once before Task 1.
- Hero headline stays exactly `Your repository is already a CMS.`
- All visitor-facing copy goes in `src/i18n/messages/en.json`; never edit `zh.json` / `ms.json`.
- Styling: design tokens and the six type roles only (`text-label`, `text-small`, `text-body`, `text-heading`, `text-title`, `text-display`); no hex, palette or arbitrary colours, no `dark:` colour variants (`scripts/design-tokens.test.mjs`).
- Nuxt UI components for buttons/badges/accordions; icons as full literal `i-hugeicons-…` names.
- No scroll-triggered reveals; only the hero `.word` / `rise-*` sequence.
- Section anchor for the task story is `how-it-works` (header nav and hero button already link to it).
- Tests: `npm test` builds then runs `scripts/*.test.mjs`. Three tests already fail on `main` (`content-pages` sample articles, `design-tokens` coffee button, `manifest`); they must not gain new failure lines, and every other test must pass.
- Commit after each task: `feat(site): …` subject, body ending `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **Missing hand-captured shot** — when `task-new-light.png` etc. don't exist yet, the build must still pass using the stand-in; when only one of light/dark exists, use the stand-in pair, never mix. Test in Task 1.
2. **Narrow screens** — task story steps and the keep grid stack to one column at 375 px with no horizontal scroll. Checked in Task 8's manual pass; Tasks 3 and 5 assert the responsive grid classes.
3. **FAQ JSON-LD drift** — the structured data must list exactly the visible questions after trimming. Test in Task 7.
4. **Dead copy and components** — deleted sections must leave no imports or `home.*` keys behind, or the build breaks / Crowdin translates dead strings. Test in Task 8.
5. **Anchor breakage** — `#how-it-works` must exist exactly once on the built page so the nav and hero button still scroll. Test in Task 3.

---

## File Structure

| File | Responsibility |
|---|---|
| `src/lib/landingShots.ts` (new) | `landingShot(id)`: real shot if both files exist, else stand-in |
| `src/components/sections/Hero.astro` (rewrite) | Hero |
| `src/components/sections/Logos.astro` (modify) | Smaller stack strip |
| `src/components/sections/TaskStory.astro` (new) | Four-step task story |
| `src/components/sections/RepoCms.astro` (new) | Why the repo makes a better CMS |
| `src/components/sections/Keep.astro` (new) | What you keep grid |
| `src/components/sections/Setup.astro` (rewrite) | Three setup steps |
| `src/components/sections/Faq.astro` (modify) | Trimmed FAQ |
| `src/components/Footer.astro` (copy only via `en.json`) | Closing CTA |
| `src/pages/[...locale]/index.astro` (modify) | Section order |
| `scripts/home-layout.test.mjs` (rewrite) | Landing tests (source + built `dist/index.html`) |

Test helper used by every task, defined at the top of `scripts/home-layout.test.mjs` in Task 1:

```js
const root = resolve(import.meta.dirname, "..");
const read = (path) => readFileSync(resolve(root, path), "utf8");
const built = () => read("dist/index.html"); // npm test builds first
const messages = () => JSON.parse(read("src/i18n/messages/en.json"));
```

---

### Task 1: Shot helper with stand-ins

**Files:**
- Create: `src/lib/landingShots.ts`
- Modify: `src/lib/appShots.ts` (export a `hasAppShot(id: string): boolean`)
- Test: `scripts/home-layout.test.mjs` (replace the whole file; old tests target deleted components)

**Interfaces:**
- Produces: `type LandingShotId = "hero-workspace" | "task-new" | "task-edit" | "task-review" | "task-publish" | "changes-diff"`; `landingShot(id: LandingShotId): Promise<AppShotData>`; `STAND_INS: Record<LandingShotId, string>` = `{ "hero-workspace": "hero-content", "task-new": "how-drafts", "task-edit": "how-agent", "task-review": "how-review", "task-publish": "hero-publish", "changes-diff": "hero-history" }`.

- [ ] **Step 1: Write the failing tests**

```js
test("landing shots fall back to stand-ins until both real files exist", () => {
  const src = read("src/lib/landingShots.ts");
  for (const [id, standIn] of Object.entries({ "hero-workspace": "hero-content", "task-new": "how-drafts", "task-edit": "how-agent", "task-review": "how-review", "task-publish": "hero-publish", "changes-diff": "hero-history" })) {
    assert.match(src, new RegExp(`"${id}":\\s*"${standIn}"`));
    assert.ok(existsSync(resolve(root, `src/assets/app/${standIn}-light.png`)));
    assert.ok(existsSync(resolve(root, `src/assets/app/${standIn}-dark.png`)));
  }
  assert.match(src, /hasAppShot\(id\)/);
});
test("hasAppShot needs both light and dark", () => {
  assert.match(read("src/lib/appShots.ts"), /export function hasAppShot\(id: string\): boolean/);
  assert.match(read("src/lib/appShots.ts"), /-light\.png[\s\S]*-dark\.png|-dark\.png[\s\S]*-light\.png/);
});
```

- [ ] **Step 2: Run `npm test`.** Expected: the two new tests FAIL (file missing).
- [ ] **Step 3: Implement** `hasAppShot` in `appShots.ts` (true only if both `../assets/app/<id>-light.png` and `-dark.png` are in the existing `files` glob) and `landingShot` in `landingShots.ts` (`appShot(hasAppShot(id) ? id : STAND_INS[id])`). Doc comment: delete `STAND_INS` once all six real shots are in `src/assets/app/`.
- [ ] **Step 4: Run `npm test`.** Expected: new tests PASS; only the three pre-existing failures remain.
- [ ] **Step 5: Commit** `feat(site): landing shot helper with stand-ins`.

### Task 2: Hero

**Files:** Modify `src/components/sections/Hero.astro`, `en.json` (`home.hero`). Test: `scripts/home-layout.test.mjs`.

**Interfaces:** Consumes `landingShot("hero-workspace")`.

- [ ] **Step 1: Write the failing tests**

```js
test("hero keeps the headline and speaks to the developer", () => {
  const hero = messages().home.hero;
  assert.equal(hero.headline, "Your repository is already a CMS.");
  assert.equal(hero.body, "Orso is a Mac app that lets your content team edit the site in your repo, with forms, a live preview and their own AI agent. Every edit is a pull request you review. Nothing goes live until someone clicks Publish.");
  assert.equal(hero.note, "Free, open-source Mac app. Content stays in your repo.");
  assert.match(read("src/components/sections/Hero.astro"), /landingShot\("hero-workspace"\)/);
  assert.match(read("src/components/sections/Hero.astro"), /#how-it-works/);
});
```

- [ ] **Step 2: Run `npm test`.** Expected: FAIL on `hero.body` and `landingShot`.
- [ ] **Step 3: Implement.** Swap `appShot("hero-preview")` for `landingShot("hero-workspace")`; set `home.hero.body`; update `home.hero.shotAlt` to "Orso with a blog post open in the editor, the live preview beside it and the assistant open." Keep the rest of the markup.
- [ ] **Step 4: Run `npm test`.** Expected: PASS (plus the three known failures).
- [ ] **Step 5: Commit** `feat(site): hero speaks to the developer handing off the site`.

### Task 3: Task story section

**Files:** Create `src/components/sections/TaskStory.astro`; `en.json` `home.taskStory`. Test: `scripts/home-layout.test.mjs`.

**Interfaces:** Consumes `landingShot` for `task-new`, `task-edit`, `task-review`, `task-publish`. Produces message group `home.taskStory = { title, steps: { start, edit, review, publish: { title, body, shotAlt } } }`.

- [ ] **Step 1: Write the failing tests**

```js
test("task story has four ordered steps with real shots", () => {
  const story = messages().home.taskStory;
  assert.equal(story.title, "From request to live page, without you writing a line.");
  assert.deepEqual(Object.values(story.steps).map((s) => s.title), ["Start a task", "Edit, or ask the agent", "You review it", "Publish"]);
  const src = read("src/components/sections/TaskStory.astro");
  assert.match(src, /<ol\b/);
  assert.match(src, /md:grid-cols-2/);
  for (const id of ["task-new", "task-edit", "task-review", "task-publish"]) assert.match(src, new RegExp(`landingShot\\("${id}"\\)`));
});
test("how-it-works anchor appears exactly once on the built page", () => {
  assert.equal(built().match(/id="how-it-works"/g)?.length, 1);
});
```

- [ ] **Step 2: Run `npm test`.** Expected: FAIL.
- [ ] **Step 3: Implement.** `<section id="how-it-works" class="pt-section">` with `page` wrapper, `h2` title, then `<ol>` of four `<li>` each a `grid gap-8 md:grid-cols-2 md:items-center`; even steps put the figure first with `md:order-first`. Step number as `text-label text-muted`, heading `text-title`, body `text-body text-muted`, figure uses `AppShot` (not `client:` hydrated, no `play`) with `sizes="(min-width: 48rem) 32rem, 100vw"`. Copy bodies verbatim from the spec table; write a `shotAlt` per step describing the screen.
- [ ] **Step 4: Render it** temporarily in `index.astro` after `<Logos />` (Task 8 finalises order). Run `npm test`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(site): one-task story section`.

### Task 4: Why the repo makes a better CMS

**Files:** Create `src/components/sections/RepoCms.astro`; `en.json` `home.repoCms`. Test: same file.

**Interfaces:** Consumes `landingShot("changes-diff")`. Produces `home.repoCms = { title, points: { git, diff, agents: { title, body } }, shotAlt }`.

- [ ] **Step 1: Write the failing test**

```js
test("repo-as-CMS section makes the agent argument", () => {
  const s = messages().home.repoCms;
  assert.equal(s.title, "GitHub is the CMS. Agents are the editors.");
  assert.deepEqual(Object.values(s.points).map((p) => p.title), ["Agents already speak Git.", "Every edit is a diff.", "More agents, more opportunity."]);
  assert.match(read("src/components/sections/RepoCms.astro"), /landingShot\("changes-diff"\)/);
  assert.match(built(), /GitHub is the CMS\. Agents are the editors\./);
});
```

- [ ] **Step 2: Run `npm test`.** Expected: FAIL.
- [ ] **Step 3: Implement.** Section `id="repo-cms"`, title `h2`, three points in `grid gap-8 md:grid-cols-3` each with an `Icon`/`UIcon` (`i-hugeicons-git-branch`, `i-hugeicons-git-compare`, `i-hugeicons-ai-magic`; confirm each exists in `node_modules/@iconify-json/hugeicons/icons.json`, else pick the nearest that does), then a full-width `AppShot` figure. Bodies verbatim from the spec. Render after `TaskStory` in `index.astro`.
- [ ] **Step 4: Run `npm test`.** Expected: PASS.
- [ ] **Step 5: Commit** `feat(site): why the repo makes a better CMS`.

### Task 5: What you keep

**Files:** Create `src/components/sections/Keep.astro`; `en.json` `home.keep`. Test: same file.

**Interfaces:** Produces `home.keep = { title, items: { repo, deploy, rules, agent, host, undo: { title, body } } }`.

- [ ] **Step 1: Write the failing test**

```js
test("keep grid lists six things the developer keeps", () => {
  const k = messages().home.keep;
  assert.equal(k.title, "What you keep");
  assert.deepEqual(Object.values(k.items).map((i) => i.title), ["Your repo.", "Your deploy.", "Your rules.", "Your agent plan.", "Nothing to host.", "Nothing to undo."]);
  assert.match(read("src/components/sections/Keep.astro"), /grid-cols-1[^"]*sm:grid-cols-2[^"]*lg:grid-cols-3/);
});
```

- [ ] **Step 2: Run `npm test`.** Expected: FAIL.
- [ ] **Step 3: Implement.** Section `id="keep"`, `<ul class="grid grid-cols-1 gap-px sm:grid-cols-2 lg:grid-cols-3 …">` of six tiles (token borders/surfaces), each icon + `text-body font-medium text-ink` title + `text-small text-muted` body, bodies verbatim from spec. Icons: `i-hugeicons-folder-01`, `i-hugeicons-cloud-upload`, `i-hugeicons-shield-01`, `i-hugeicons-credit-card`, `i-hugeicons-laptop`, `i-hugeicons-undo-02` (verify as in Task 4). Render after `RepoCms`.
- [ ] **Step 4: Run `npm test`.** Expected: PASS.
- [ ] **Step 5: Commit** `feat(site): what you keep grid`.

### Task 6: Setup steps

**Files:** Rewrite `src/components/sections/Setup.astro`; `en.json` `home.setup` (replace whatever leftover keys it reads). Test: same file — this replaces the old "landing page omits the setup copy band" test.

**Interfaces:** Produces `home.setup = { title: "Set it up in an afternoon", steps: { download, open, skill: { title, body } }, requirements, requirementsLink }`.

- [ ] **Step 1: Write the failing test**

```js
test("setup shows three steps, download button and requirements", () => {
  const s = messages().home.setup;
  assert.equal(s.title, "Set it up in an afternoon");
  assert.deepEqual(Object.values(s.steps).map((x) => x.title), ["Download the Mac app.", "Open your repo.", "Run the setup skill."]);
  assert.equal(s.requirements, "macOS 11 or later · Astro 7 · a GitHub repo");
  const src = read("src/components/sections/Setup.astro");
  assert.match(src, /DownloadButton/);
  assert.match(src, /\/help\/is-my-site-compatible\//);
});
```

- [ ] **Step 2: Run `npm test`.** Expected: FAIL.
- [ ] **Step 3: Implement.** Section `id="setup"`, `<ol class="grid gap-6 md:grid-cols-3">`; step 1 includes `<DownloadButton client:visible labels={group("download")} />`; bodies verbatim from spec; requirements `p` with a `path("/help/is-my-site-compatible/")` link labelled by `requirementsLink` ("Is my site compatible?"). Render after `Keep`.
- [ ] **Step 4: Run `npm test`.** Expected: PASS.
- [ ] **Step 5: Commit** `feat(site): setup in three steps`.

### Task 7: FAQ trim, smaller logos strip, CTA copy

**Files:** `en.json` (`home.faq.items`, `home.cta.title`), `src/components/sections/Logos.astro`. Test: same file.

- [ ] **Step 1: Write the failing tests**

```js
test("FAQ keeps the developer questions and JSON-LD matches", () => {
  assert.deepEqual(Object.keys(messages().home.faq.items), ["sites", "live", "break", "agent", "requirements", "free", "stop"]);
  const ld = [...built().matchAll(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/g)].map((m) => JSON.parse(m[1])).find((j) => j["@type"] === "FAQPage");
  assert.equal(ld.mainEntity.length, 7);
});
test("closing CTA hands the site to the content team", () => {
  assert.equal(messages().home.cta.title, "Give your content team the site. Keep the pull requests.");
});
```

- [ ] **Step 2: Run `npm test`.** Expected: FAIL.
- [ ] **Step 3: Implement.** Delete FAQ items `who`, `migrate`, `git`, `github`, `cms` and reorder the rest to the asserted order; set `home.cta.title`. In `Logos.astro`, reduce section top padding from `pt-section` to `pt-16 md:pt-20` (use whichever spacing utilities `global.css`/`DESIGN.md` define; add a token if none fits).
- [ ] **Step 4: Run `npm test`.** Expected: PASS.
- [ ] **Step 5: Commit** `feat(site): trim FAQ and sharpen the closing CTA`.

### Task 8: Final order, remove old sections, docs

**Files:** `src/pages/[...locale]/index.astro`; delete `HowItWorks.astro`, `Bands.astro`, `Ops.astro`, `AgentBand.astro`, `Cta.astro`, `CtaBand.astro`, `Proof.astro` and Vue mocks no longer imported anywhere (`BentoHeroEditor`, `PreviewFrameMock`, `AgentComposerMock`, `BranchPickerMock`, `GitDiffMock`, `HistoryTimelineMock`, `SlashMenuMock`, `BentoBranchTile`, `BentoPreviewTile`, `PageDetailsMock`, `OpsCarousel` — `grep -rn <Name> src` must be empty before each delete); remove now-unused `home.*` keys (`howItWorks`, `bands`, `ops`, `proof`, `agentBand`, and any other key no `.astro`/`.vue` reads); update the section list in `site/AGENTS.md`. Test: same file.

- [ ] **Step 1: Write the failing tests**

```js
test("landing renders the sections in the agreed order", () => {
  const home = read("src/pages/[...locale]/index.astro");
  const order = ["<Hero", "<Logos", "<TaskStory", "<RepoCms", "<Keep", "<Setup", "<Faq"].map((tag) => home.indexOf(tag));
  assert.ok(order.every((i) => i >= 0), "every section rendered");
  assert.deepEqual([...order].sort((a, b) => a - b), order);
  assert.match(home, /max-w-5xl/);
});
test("old sections and mocks are gone, with their copy", () => {
  for (const f of ["sections/HowItWorks.astro", "sections/Bands.astro", "vue/BentoHeroEditor.vue", "vue/GitDiffMock.vue", "vue/OpsCarousel.vue"]) assert.ok(!existsSync(resolve(root, `src/components/${f}`)), f);
  const home = messages().home;
  for (const k of ["howItWorks", "bands"]) assert.equal(home[k], undefined, k);
});
```

- [ ] **Step 2: Run `npm test`.** Expected: FAIL.
- [ ] **Step 3: Implement** the final `index.astro` order (Hero, Logos, TaskStory, RepoCms, Keep, Setup, Faq inside the `max-w-5xl` wrapper), the deletions and key removals, and the `AGENTS.md` line listing sections.
- [ ] **Step 4: Run `npm test`.** Expected: PASS except the three known failures; the `design-tokens` failure lists only the existing coffee-button lines.
- [ ] **Step 5: Manual check.** `npm run dev`, open `/` at 375, 768 and 1280 px in light and dark, and with reduced motion: no horizontal scroll, steps stack on mobile, hero and nav "How it works" scroll to the story, stand-in shots render.
- [ ] **Step 6: Commit** `feat(site): new landing page order and remove old sections`.
