# Framework templates: slice plan

- Status: approved (2026-12-19)
- Spec: docs/specs/2026-12-19-framework-templates.md
- Parent: #444
- Cost: $unknown (the host reports no usage) · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-19

```mermaid
graph LR
  S1[1: Astro downloaded from GitHub] --> S2[2: Template gallery]
  S1 --> S3[3: Download error in the dialog]
  S2 --> S4[4: Next.js]
  S2 --> S5[5: Nuxt]
  S2 --> S6[6: 11ty]
  S2 --> S7[7: SvelteKit]
  S2 --> S8[8: Remix / React Router]
  S2 --> S9[9: Onboarding: choose how to start]
  S2 --> S10[10: TanStack Start]
  S3 --> S9
```

Slice 1 comes first. After it, slices 2 and 3 run in parallel. After slice 2 merges, slices 4–9 run, at most 3 at a time.

**Per-template criteria.** F2.5, F3.1–F3.3, F5.1–F5.4 and F5.6–F5.8 hold for each template. Each slice owns them for its own template, marked `(<id>)`. Slice 1 owns them for `astro-starter`.

**Shared lines in template slices 4–8.** Each template slice adds one entry to `Templates`, one CI matrix row and one `ci-select.mjs` entry. The slice that merges second rebases onto the first. `Templates` entries go in the order the spec fixes (Astro, Next.js, Nuxt, 11ty, SvelteKit, Remix), not in merge order.

**Release safety.** Any release cut after slice 1 is complete on its own: the download, its error handling (F4.1, F4.2) and Astro all ship together.

## Slice 1: User creates an Astro site that orso downloads from GitHub, not from the app

- Tracker: #445
- Depends on: none
- Flow: User creates a project from Projects → sees it open with its dev server running. The template was downloaded from this repo at the app's release tag, and the app holds no template.
- Acceptance criteria:
  - F2.1: Given a network connection, when the user creates a project from any template, then the project dir holds only that template's files. Nothing outside the template folder comes along, including the source repo's `.git`.
  - F2.2: Given F2.1, then the project has a fresh git repo on `main` with exactly one commit, `Initial commit from <id> template`. The commit is authored as the signed-in user, or `orso` when nobody is signed in, and the repo has no remote.
  - F2.3: Given F2.1, then the bundled skills (`BundledSkillNames`) exist under `.agents/skills` and `.claude/skills`.
  - F2.4: Given F2.1, then dependencies are installed with `orso.yml`'s `install` command, and the dev server reaches `running`.
  - F2.5 (astro-starter): Given a template, when a project is created from it and started, then `GET /` through the preview proxy returns 200 HTML that carries the bridge script.
  - F2.6: Given a release build, then the template is downloaded from tag `v<app version>`. Given a dev build (version `dev`), it is downloaded from `main`.
  - F2.7: Given the built app, then it contains no template files. `wails/static` embeds no `templates/` folder, only the Design tab's starter `DESIGN.md` (see Approach).
  - F2.8: Given `POST /api/projects` with no `template`, then the project is created from `astro-starter`, as today.
  - F4.1: Given no network, or a failed download, when the user creates a project from any template, then the API answers 502 with the error envelope and code `GITHUB_ERR` (the existing `platform.GithubErr`). The message names the template and says to check the connection.
  - F4.2: Given F4.1, then no project is registered and no project dir is left in the projects dir.
  - F5.1 (astro-starter): Given each template, then its `package.json` has no dependency whose name contains `orso`.
  - F5.2 (astro-starter): Given each template, then it has an `orso.yml` with `install`, `dev` and a `posts` collection that matches `schemas/orso.schema.json`, plus `DESIGN.md`, `AGENTS.md` and `README.md`.
  - F5.3 (astro-starter): Given each template, then its `orso.yml` sets `dev` explicitly, so the dev command doesn't depend on `DefaultDevFor`.
  - F5.4 (astro-starter): Given each template, when CI runs (`gh workflow run ci.yml --ref <branch>`, the PR gate in `verification.md`), then a `Template (<id>)` job installs and builds it, and the built posts index lists every sample post. Today only `astro-starter` has such a job (`ci.yml:181`). This spec turns it into a matrix over all six templates and adds an entry for each in `ci-select.mjs`.
  - F5.5: Given a release, then the release checklist's security step runs `npm audit --omit=dev` in every template, not just `astro-starter`.
- End-to-end test: the existing project-creating e2e specs, unchanged, run against the downloaded template. Plus `e2e/specs/projects/create-from-template.spec.ts`:
  1. Create a project and wait for `running`.
  2. Check that the preview's `/` shows the Astro home page with the bridge.
  3. Point the template repo at an empty remote, create again, and check for the `GITHUB_ERR` reply and no new project.
- Unit tests:
  - In `wails/projects`:
    - F2.1, F2.2, F2.3, F2.8, F4.1 and F4.2: `CreateFrom` against a local bare repo, and against an unreachable one.
    - F2.6: picking the ref from the version.
    - F5.1–F5.3: a test that walks every `Templates` entry, so later slices get it for free.
  - In `wails/static`: F2.7.
  - F2.4 and F2.5 (astro-starter): covered by the e2e test.
  - F5.4 and F5.5: the CI matrix job and the `ai-sdlc.md` audit line, shown in the PR's evidence.
- Touches:
  - `wails/projects/` (`templates.go` with the Astro entry only, `registry.go`, `assets.go`, tests and helpers)
  - `wails/static/` (`gen.go`, `static.go`, `static_test.go`)
  - `wails/server/server.go`: `StarterDesign` for the Design tab, and the template repo from `GitURL`
  - `wails/cmd/orso/wire.go`: drop `Assets.Template`. This is a compile-only change to `orso init`; `projects.Init` never reads the field
  - `e2e/fixtures/daemon.ts` (`startorso`): seed a bare `Blaise1030/orso` remote from the checkout for **every** e2e test, since about 10 specs create projects
  - `.github/workflows/ci.yml` (the Template job becomes a matrix), `.github/scripts/ci-select.mjs`
  - `docs/conventions/ai-sdlc.md` (audit every `templates/*`), and `docs/conventions/architecture.md` and `ownership.md`, which name `templates/astro-starter` and should say `templates/*`
- Builds: `Template`, `Templates`, `Source.Template`, the download, `static.StarterDesign`. Removes `static.Template` and `Assets.Template`.
- Owner: Sites & onboarding · Shared seams: `wails/static/`, `wails/server/server.go`, `wails/cmd/orso/wire.go`, `e2e/fixtures/`, `.github/`, `docs/conventions/`. Platform review needed.
- Not in this slice: the gallery and choosing a template (slice 2), and the error in the dialog (slice 3).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item.

## Slice 2: User picks a template from a gallery the daemon serves

- Tracker: #446
- Depends on: 1
- Flow: User opens Projects → sees a card for each template, clicks one → sees the New project dialog for that template, and creates it.
- Acceptance criteria:
  - F1.1: Given the Projects screen, when it loads, then the gallery shows one card for each entry in `GET /api/templates`, in the response's order, with Astro first.
  - F1.2: Given the gallery, when the user clicks a card, then the New project dialog opens and names that template ("New Next.js site").
  - F1.3: Given the gallery, when a card has keyboard focus and the user presses Enter, then the dialog opens the same way.
  - F4.4: Given `POST /api/projects` with a `template` id not in the list, then the API answers 400 and creates nothing.
- End-to-end test: `e2e/specs/projects/create-from-template.spec.ts`:
  1. Check that the gallery lists the Astro card.
  2. Press Enter on it, and check that the dialog reads "New Astro site".
  3. Create the site, and check that the project opens.
- Unit tests:
  - In `http_test.go`: F4.4 and `GET /api/templates`, plus Route contracts in `testing.md`.
  - In `TemplateGallery.test.ts`: F1.1, F1.2 and F1.3.
- Touches: `wails/projects/http.go`, `web/src/core/api.ts`, `web/src/modules/projects/` (`TemplateGallery.vue`, `NewProjectDialog.vue`, `ProjectsGrid.vue`), `docs/conventions/testing.md` (Route contracts)
- Builds: `GET /api/templates`, `POST /api/projects {template?}`
- Owner: Sites & onboarding · Shared seams: `web/src/core/api.ts`, `docs/conventions/testing.md`. Platform review needed.
- Not in this slice: templates other than Astro.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item.

## Slice 3: User sees the download error in the New project dialog

- Tracker: #447
- Depends on: 1
- Flow: User creates a project while offline → sees the error in the dialog, which stays open, and can try again.
- Acceptance criteria:
  - F4.3: Given F4.1, then the dialog stays open showing the error, and the user can try again.
- End-to-end test: `e2e/specs/projects/create-from-template.spec.ts`:
  1. Point the template repo at an empty remote, then create a project.
  2. Check that the dialog shows the error and stays open.
  3. Restore the remote, retry, and check that the project opens.
- Unit tests: F4.3, in `NewProjectDialog.test.ts`.
- Touches: `web/src/modules/projects/NewProjectDialog.vue`
- Builds: nothing new; it shows slice 1's error
- Owner: Sites & onboarding · Shared seams: none
- Not in this slice: retrying automatically, and offline caching
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item.

## Slices 4–8 and 10: User creates a <framework> site and edits its posts

One slice per template. They all have the same shape:

| Slice | Template id | Card name | Posts read with |
|---|---|---|---|
| 4 | `nextjs-starter` | Next.js | `fs` plus a Markdown parser |
| 5 | `nuxt-starter` | Nuxt | Nuxt Content |
| 6 | `eleventy-starter` | 11ty | 11ty collections |
| 7 | `sveltekit-starter` | SvelteKit | `import.meta.glob` |
| 8 | `react-router-starter` | Remix (React Router) | `import.meta.glob` |
| 10 | `tanstack-start-starter` | TanStack Start | `import.meta.glob` in a server function (added 2026-12-19) |

- Tracker: #448 (Next.js), #449 (Nuxt), #450 (11ty), #451 (SvelteKit), #452 (Remix), #486 (TanStack Start)
- Depends on: 2
- Flow: User clicks the <framework> card and names the site → sees it running in the preview. Then the user opens Content → sees Posts, edits a title → sees it on the post's page.
- Acceptance criteria (for `<id>`):
  - F2.5 (`<id>`): Given a template, when a project is created from it and started, then `GET /` through the preview proxy returns 200 HTML that carries the bridge script.
  - F3.1 (`<id>`): Given a project from any of the five new templates, when the Content tab opens, then it lists a `Posts` collection with at least two sample posts.
  - F3.2 (`<id>`): Given F3.1, when the user changes a post's title and saves, then the post's `preview` path (`/posts/{slug}/`) shows the new title once the dev server reloads.
  - F3.3 (`<id>`): Given F3.1, when the user creates a new post, then it appears on the posts index page.
  - F5.1 (`<id>`): Given each template, then its `package.json` has no dependency whose name contains `orso`.
  - F5.2 (`<id>`): Given each template, then it has an `orso.yml` with `install`, `dev` and a `posts` collection that matches `schemas/orso.schema.json`, plus `DESIGN.md`, `AGENTS.md` and `README.md`.
  - F5.3 (`<id>`): Given each template, then its `orso.yml` sets `dev` explicitly, so the dev command doesn't depend on `DefaultDevFor`.
  - F5.4 (`<id>`): Given each template, when CI runs (`gh workflow run ci.yml --ref <branch>`, the PR gate in `verification.md`), then a `Template (<id>)` job installs and builds it, and the built posts index lists every sample post.
  - F5.6 (`<id>`): Given each new template, then its routes are exactly `/`, `/posts/` and `/posts/{slug}/`, sharing one layout.
  - F5.7 (`<id>`): Given each new template, then its `dependencies` and `devDependencies` hold only the framework, its official adapter or content module if it needs one, and at most one Markdown/front-matter parser. There's no CSS framework, UI library, linter or test runner; styling is one plain CSS file.
  - F5.8 (`<id>`): Given each new template, then its `README.md` gets a reader from clone to a running site in at most three commands (`npm install`, `npm run dev`), and names the files to edit first: the home page, the layout, the CSS file and `src/content/posts/`.
- End-to-end test: `e2e/specs/projects/templates/<id>.spec.ts`:
  1. Create a project from `<id>` and wait for `running`.
  2. Check that `/` has the bridge.
  3. Open Content and check that Posts lists the sample posts.
  4. Edit a title, then check that `/posts/{slug}/` shows it.
  5. Add a post, then check that `/posts/` lists it.
- Unit tests:
  - F5.1–F5.3: slice 1's walk over `Templates`.
  - F5.7: an allow-list of dependencies for each template, in the same walk.
  - F5.8: the same walk checks that the README contains `npm install` and `npm run dev` and names the four paths.
  - F5.4 and F5.6: the CI matrix row builds the site and checks that the output has exactly the three routes and lists every sample.
  - F2.5 and F3.1–F3.3: the e2e test.
- Touches: `templates/<id>/` (new), one entry in `wails/projects/templates.go`, one CI matrix row, one `ci-select.mjs` entry, and the framework icon in `TemplateGallery.vue`
- Builds: the template
- Owner: Sites & onboarding · Shared seams: `.github/` (one matrix row). Platform review needed.
- Not in this slice: help articles, which the release's landing and help PR covers.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item.

## Slice 9: New user chooses how to start, during onboarding

- Tracker: #453
- Depends on: 2, 3
- Flow: New user finishes the assistant step → sees "Your first site" with two choices: start from a template, or open one of their GitHub repositories → picks one → sees the new project open.
- Acceptance criteria:
  - F6.1: Given onboarding with the assistant step done, when the user presses Continue, then a 4th step, "Your first site", shows two choices: "Start from a template" and "Use a GitHub repository".
  - F6.2: Given F6.1, when the user picks "Start from a template", then the template gallery from F1 shows in the step. Picking a card and naming the site creates the project (F2), closes onboarding and opens the project.
  - F6.3: Given F6.1, when the user picks "Use a GitHub repository", then the user's repositories list shows in the step (the same list as on the Projects screen). Opening one clones it, closes onboarding and opens the project.
  - F6.4: Given F6.1, when the user presses "Skip for now", then onboarding closes on the Projects screen, as "Start building" does today.
  - F6.5: Given the user already has at least one project, when onboarding opens, then the "Your first site" step isn't shown, and the assistant step's button reads "Start building" as today.
  - F6.6: Given F6.2 and the download fails, then the F4 error shows in the step, and onboarding stays open.
- End-to-end test: `e2e/specs/settings/onboarding-first-site.spec.ts`:
  1. Start a fresh daemon with no projects, and open onboarding.
  2. Go through to step 4.
  3. Pick a template, name the site, and check that the project page opens.
  4. In a second test, pick a repo from the GitHub fixture, and check that the cloned project opens.
- Unit tests: `SetupCheck.test.ts` covers F6.1, F6.4, F6.5 and F6.6. F6.2 and F6.3 are covered by the e2e test.
- Touches: `web/src/app/SetupCheck.vue`, `web/src/app/setup.ts` (the `Step` type and `onboardingStartStep`), `web/src/App.vue`, `web/src/modules/projects/index.ts` (exports)
- Builds: onboarding step 4, reusing `TemplateGallery`, `NewProjectDialog` and `RepoBrowser`
- Owner: Sites & onboarding · Shared seams: `web/src/app/`. Platform review needed.
- Not in this slice: changing the earlier onboarding steps
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item.

## Coverage

| Criterion | Slice |
|---|---|
| F1.1, F1.2, F1.3, F4.4 | 2 |
| F2.1, F2.2, F2.3, F2.4, F2.6, F2.7, F2.8, F4.1, F4.2, F5.5 | 1 |
| F2.5, F5.1, F5.2, F5.3, F5.4 | 1 (astro-starter), 4–8 and 10 (one template each) |
| F3.1, F3.2, F3.3, F5.6, F5.7, F5.8 | 4–8 and 10 (one template each) |
| F4.3 | 3 |
| F6.1–F6.6 | 9 |

## Deployment

- Tracker: #454 · Blocked by: every slice item · Deployed by: a human, ticking each step at release

1. [ ] Merge the release PR (`release-pr.yml`). `release.yml` creates tag `v<version>` before the desktop build, so the tag the app downloads from exists before anyone can install that app.
2. [ ] Check after the release: for each `Templates` id, `git clone --depth 1 --filter=blob:none --sparse --branch v<version> https://github.com/Blaise1030/orso.git` followed by `git sparse-checkout set templates/<id>` succeeds, and the folder has an `orso.yml`. This is the only check against the real GitHub remote. If it fails, delete the release's DMGs and fix the tag. ⚠️ confirm Platform
