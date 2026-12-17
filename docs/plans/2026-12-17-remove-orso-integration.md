# Any framework: remove the orso() Astro integration — slice plan

- Status: approved (2026-12-17)
- Spec: docs/specs/2026-12-17-remove-orso-integration.md
- Parent: #413
- Cost: $unknown (the host reports no usage) · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-17

```mermaid
graph LR
  S1[1 Preview any framework, any folder] --> S4[4 Setup skill and help]
  S2[2 Content from orso.yml only] --> S4
  S1 --> S5[5 Delete the integration]
  S2 --> S5
  S3[3 PR preview screenshots] --> S5
```

Slices 1–3 run in parallel. Only slice 1 edits `wails/settings/settings.go` and only slice 2 edits `wails/projects/init.go`. Shared files, a few lines apart: `wails/projects/helpers_test.go` (slices 1 and 2) and `wails/server/server.go` (slices 2 and 3); the second to merge rebases. e2e sites are fake dev servers (`node serve.mjs`, as `e2e/fixtures/bareRemote.ts` does); a framework is faked by its dependency in `package.json`, and the fake server records the flags it was started with. Real Next.js and Nuxt run only in slice 1's opt-in spec (below).

## Slice 1: Preview any framework, in any folder

- Tracker: #414
- Depends on: none
- Flow: Site owner opens a Next.js, Nuxt or Astro project, at the repo root or in a subfolder, that has no orso() and no integrations/orso/ → sees the live preview, can pick an element and comment on it
- Acceptance criteria:
  - F1.1: Given an Astro project without `orso()`, when the preview loads, then the page carries exactly one bridge and the picker selects an element.
  - F1.2: Given a Next.js project (`next` in the `dependencies` or `devDependencies` of `<root>/package.json`) with no `dev` in `orso.yml`, when orso starts its dev server, then the command passes `--port {port} --hostname {host}` and not `--host` or `--ignore-lock`, and the preview loads with the picker working. This e2e passing is the condition for any public "works with Next.js" claim.
  - F1.3: Given a Nuxt project (`nuxt` in the same `package.json`) with no `dev` in `orso.yml`, when orso starts its dev server, then the command passes `--port {port} --host {host}` and not `--ignore-lock`, and the preview loads with the picker working.
  - F1.4: Given a project with neither dependency and no `dev` in `orso.yml`, then the command is today's default, `--ignore-lock` included.
  - F1.5: Given `dev` is set in `orso.yml`, then orso runs it as written, whatever the framework.
  - F1.6: Given a site that still includes the old `orso()` integration, when the preview loads, then the page carries one bridge, not two.
  - F3.1: Given `root` names a folder inside the project with no `astro.config.*`, when settings load, then there is no error on `root`.
  - F3.2: Given `root` points outside the project, to a missing folder or to a file, then today's errors still apply.
- End-to-end tests:
  - `e2e/specs/preview/framework-dev-command.spec.ts` (every run): fake Next.js, Nuxt and Astro sites with no `dev` in `orso.yml`; open each, wait for the preview, read the flags the fake server recorded, pick an element, count `orso:preview` bridges (one). Repeat with a page that already carries the bridge (F1.6), and with a fake Next.js site at `root: apps/web` with no `astro.config.*` (F3.1).
  - `e2e/specs/preview/real-frameworks.spec.ts` (opt-in, `ORSO_E2E_REAL_FRAMEWORKS=1`, needs network for `npm install`): a minimal real `next` app and a minimal real `nuxt` app; open each with no `dev` in `orso.yml`, the preview loads through orso's preview origin, the picker selects an element, no dev request is blocked (`allowedDevOrigins`). Proves F1.2 and F1.3 for real; run on the slice PR (result in **How it was tested**) and in the release regression. If Next.js blocks orso's origin, fixing that is part of this slice (spec, Out of scope).
- Unit tests: F1.2–F1.5 `wails/settings` `DefaultDevFor` table test and the resolve path with and without `dev`; F1.1, F1.6 `wails/preview/bridge_test.go` (one bridge added, none when present); F3.1 `wails/settings/settings_test.go` and `wails/content/settings_test.go` (no error without `astro.config.*`); F3.2 the existing outside/missing/file cases in both, kept passing.
- Touches: `wails/settings/settings.go`, `wails/content/settings.go`, `wails/settings/schemas/orso.schema.json:15` and `web/src/modules/settings/orsoSchema.ts:276` (the `root` description), `wails/projects/helpers_test.go:37,67` (stop requiring `astro.config.mjs` for a non-`.` root), `wails/preview/` (tests), `e2e/fixtures/`
- Builds: `DefaultDevFor`; the `root` check without `requireAstro`. F1.1 and F1.6: tests only, `bridge.go:38` already skips a page that carries the bridge.
- Owner: Sites & onboarding (settings, preview), Editing (`wails/content/settings.go`) · Shared seams: none
- Not in this slice: `orso init` (slice 2); docs (slice 4)
- Done when: every criterion above has a passing test, both end-to-end specs pass (the opt-in one run once, with its output in the PR), the required checks are green, and the PR links this item

## Slice 2: Edit content from orso.yml only

- Tracker: #415
- Depends on: none
- Flow: Site owner opens the Content tab → sees the collections from orso.yml, edits an entry and saves it, with no orso code in the site
- Acceptance criteria:
  - F2.1: Given `orso.yml` has `content`, when the Content tab opens, then it lists those collections, for an Astro, a Next.js and a Nuxt project alike.
  - F2.2: Given a collection from `orso.yml`, when an entry is created, saved, renamed or deleted, then the file on disk changes and no request goes to the dev server.
  - F2.3: Given a collection with a `preview` key, when the user previews an entry, then the preview opens that path. Given no `preview` key, then the entry has no preview link and no error.
  - F2.4: Given `orso.yml` has no `content` (even if `.astro/orso-content.json` exists), when the Content tab opens, then it shows an empty state that says to describe the content in `orso.yml`, links the help article `/help/orso-yml-content/`, and offers an "Ask the agent to set it up" action.
  - F2.5: Given that action is used, then the agent's request asks it to write `content` in `orso.yml` and does not mention `orso()` or `orsoGlob`.
  - F5.1: Given a new project from the starter template, then it has an `orso.yml` with `content` for the starter's collections, no `integrations/orso/`, and no `orso` import in `astro.config.mjs`; the Content tab lists those collections and saves to them.
  - F5.2: Given `orso init` runs, then its output does not tell the user to add `orso()`, and the `orso.yml` it writes has no `dev` key, so F1.2–F1.4 pick the command.
  - F6.2: `wails/content` has no `/__orso` client and no `.astro/orso-content.json` reader; `wails/projects` copies no integration into new sites.
  - F6.3: The default dev command is defined once.
- End-to-end test: `e2e/specs/content/content-from-orso-yml.spec.ts`: (a) fake Next.js and Nuxt sites with `orso.yml` `content`: open Content, create, edit, rename and delete an entry, check the files, check the fake server saw no `/__orso` request; (b) a site with only `.astro/orso-content.json`: see the empty state, its link and the agent action; (c) a new project from the starter: Content lists its collections and saves. The existing `e2e/specs/content/*` keep passing on the migrated starter.
- Unit tests: F2.1 `catalog_test.go` (settings-only catalog); F2.2 `mutation_test.go`/`lifecycle_test.go` (no endpoint needed); F2.3 preview-link test with and without `preview`; F2.4 `ContentPanel.test.ts` empty state; F2.5 `agentRequests` test; F5.1 `wails/projects` template test (no `integrations/orso`, `orso.yml` content present); F5.2 `wails/projects/init_test.go` (no `dev` key, no `orso()` text); F6.2 `catalog_test.go` ignores `.astro/orso-content.json`, assets test has no integration extract. F6.3: deleting `projects.DefaultDev` is the check (the compiler enforces it); no separate test.
- Touches: `wails/content/` (catalog, mutation, lifecycle, http; delete `integration.go` and its tests), `wails/server/adapters.go:169–200` (`contentEndpoints`, builds `content.Endpoint`), `wails/content/http.go:17` (`ContentEndpoint` interface), `wails/server/server.go:139,211`, `wails/server/ctl_port_test.go:276,347–352` (drop `Integration:` and the content-endpoint assertions), `wails/projects/assets.go`, `wails/projects/init.go` (`:15` `DefaultDev`, `:59` `dev` key, `:159` `ExtractIntegration` call, `:173` "refreshed" line, `:182` `orso()` snippet), `wails/cmd/orso/wire.go:17`, `wails/cmd/orso/main.go:20,32,114` (`orso init` help text), tests that build or expect the integration: `wails/projects/helpers_test.go:30`, `units_test.go:79`, `wails/server/devserver_port_test.go:287,346,364`, `wails/static/static_test.go:163` (drop the template from the sync check); `web/src/modules/content/` (`ContentPanel.vue`, `agentRequests.ts`), `templates/astro-starter/` (`astro.config.mjs`, `src/content/collections.js`, new `orso.yml`, delete `integrations/orso/`; `scripts/manifest.test.mjs` deleted or rewritten to check `orso.yml` content; `scripts/content-pages.test.mjs:13` stops copying `integrations`)
- Builds: catalog from `orso.yml` only; `Assets.Integration` and `ExtractIntegration` removed (`static.Integration` stays until slice 5, for the bridge)
- Owner: Editing (content), Sites & onboarding (starter, projects) · Shared seams: `wails/server/server.go`, `wails/server/adapters.go`, `wails/cmd/` (Platform review)
- Not in this slice: deleting `packages/astro` and `site/integrations/orso` (slice 5); help docs and the setup skill (slice 4)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 3: Screenshot a pull request preview without sharing the screen

- Tracker: #416
- Depends on: none
- Flow: Reviewer opens a pull request whose preview is deployed, picks an area → gets a screenshot comment with no screen-sharing prompt
- Acceptance criteria:
  - F4.1: Given a pull request whose head has a successful deployment URL, when the Review page shows it, then the frame loads it through a remote preview origin, not the deployment URL directly.
  - F4.2: Given that framed preview, when the reviewer picks an area, then the screenshot comes from self-capture and the browser shows no screen-sharing prompt, in the Mac app and in a browser.
  - F4.3: Given the preview's pages reference their CSS, JS, images and pages by relative or root-relative URLs, then they load through the remote preview origin and the page renders as it does unproxied (e2e against a fixture site).
  - F4.4: Given any request to a remote preview origin, then the daemon forwards it only to the deployment host fixed when the origin was made, follows no redirect to another host, and forwards no orso cookie or token to it.
  - F4.5: Given the deployment answers 401 or 403 (a password-protected preview), then the frame shows the deployment's answer and screenshots fall back to sharing the tab.
  - F4.6: Given a pull request with no deployment URL, then the Review page behaves as today.
- End-to-end test: `e2e/specs/review/review-preview-proxy.spec.ts`: the GitHub stub reports a deployment URL served by a local fixture site with no bridge (relative CSS, an image, a second page); open the review, check the frame's origin is orso's, the page renders, pick an area, check a screenshot is queued and `getDisplayMedia` was never called. Second case: the fixture answers 401, the answer shows and picking falls back to sharing. `review-inbox.spec.ts` stops reading `packages/astro/src/bridge.js` (`:15`): its deployed fixture gets the bridge from the remote preview origin like any other.
- Manual check (F4.2, Mac app): in the built Mac app, screenshot a real pull request preview with no prompt; note the result in **How it was tested**. The e2e runs Chromium only.
- Unit tests: F4.1 the new route returns a proxied URL (`wails/review`); F4.2 `ShotPicker.test.ts` uses self-capture first; F4.3 `wails/preview` remote proxy forwards paths and adds the bridge; F4.4 `wails/preview` refuses other hosts and cross-host redirects, and strips orso cookies and tokens; F4.5 `ShotPicker.test.ts` falls back on a frame without a bridge; F4.6 route returns `{"url": ""}` with no deployment.
- Touches: `wails/preview/` (`EnsureRemote`, extending `Origins.Ensure`), `wails/review/` (route), `wails/server/` wiring, `web/src/modules/review/`, `web/src/components/ui/browser-frame/BrowserFrame.vue`, delete `web/src/modules/review/shots/desktop.ts` (+ test), `e2e/specs/review/`, `e2e/fixtures/githubStub.ts`
- Builds: remote preview origin (`EnsureRemote`); `GET /api/projects/{id}/reviews/{number}/preview`
- Owner: Review & collaboration (review), Sites & onboarding (preview) · Shared seams: `wails/server/`, and `web/src/core/api.ts`/`types.ts` if the route's client lands there (Platform review). Runs `security-review` against `SECURITY.md` (spec: new attack surface).
- Not in this slice: rewriting absolute links; password-protected previews beyond F4.5
- Done when: every criterion above has a passing test, the end-to-end test passes, the manual Mac check is recorded, `security-review` has no open finding, the required checks are green, and the PR links this item

## Slice 4: Set up a site with orso.yml, and say so in the help

- Tracker: #417
- Depends on: 1, 2
- Flow: New user adopts an existing repo with the setup skill → gets an orso.yml and no orso code, and the help centre describes that
- Acceptance criteria:
  - F5.3: Given `skills/setup-orso`, then it tells the agent to write `orso.yml` (`content`, and `dev` only when the defaults don't fit) and never to add `orso()`, `orsoGlob` or `integrations/orso/`.
  - F6.5: No help article says a site needs Astro, `orso()` or `orsoGlob` to use the preview or the Content tab.
- End-to-end test: none in Playwright (no UI change). `finding-help-docs-drift` run, result in the PR.
- Unit tests: F6.5 add `orso()`, `orsoGlob` and "needs Astro" patterns to `removed` in `site/scripts/help-docs-current.test.mjs`; F5.3 one more case in that file that reads `skills/setup-orso/`.
- Touches: `skills/setup-orso/`, the six help articles in the spec's Docs row, `site/scripts/help-docs-current.test.mjs`
- Builds: none
- Owner: Growth & docs (help), Editing (skill) · Shared seams: none
- Not in this slice: landing page or Product Hunt claims (they wait for slice 1's real-framework spec)
- Done when: every criterion above has a passing test, the required checks are green, and the PR links this item

## Slice 5: Delete the integration

- Tracker: #418
- Depends on: 1, 2, 3
- Flow: Maintainer builds orso → there is one copy of the bridge and no integration code
- Acceptance criteria:
  - F6.1: `packages/astro/`, `templates/astro-starter/integrations/orso/` and `site/integrations/orso/` do not exist; the bridge source lives in one folder, which the daemon embeds.
  - F6.4: `just build`, `just test` and `just e2e` pass with no step that builds, tests or audits `packages/astro`.
- End-to-end test: the whole suite, `just e2e`, on the build from this branch.
- Unit tests: F6.1 `wails/static/static_test.go` (`static.Bridge` has `bridge.js` and `capture.js`; no `Integration`), the bridge's node tests moved to `packages/bridge/test/`; F6.4 the CI run on the branch.
- Touches:
  - Move: `bridge.js`, `capture.js` and their tests to `packages/bridge/`; `packages/astro/test/fixtures/fake-devserver.mjs` to `wails/testdata/` (used by `wails/content/preview_test.go:32`, `wails/server/ctl_port_test.go:405`).
  - Daemon: `wails/static/` (`gen.go`, `static.go`), `wails/server/server.go:501`.
  - Delete: `packages/astro/`, `site/integrations/orso/`, `orso()` in `site/astro.config.mjs`, `scripts/sync-orso-integration.sh`.
  - Point at `packages/bridge`: `e2e/fixtures/bareRemote.ts:71`, `web/src/modules/preview/pageErrors.test.ts:5`, and the comments in `pageErrors.ts:3`, `elementPicker.ts:3`, `PreviewPanel.vue:76`.
  - Stop treating `packages/astro` as content: `web/src/modules/content/store.ts:50`, `refresh.test.ts:34`.
  - Build and CI: `justfile:13,38,43,52`, `.github/workflows/ci.yml:79–216` (paths, the `npm ci` for `/__orso`, the `packages/astro` job), `.github/scripts/ci-select.mjs:27` and its test, `.github/CODEOWNERS`.
  - Docs: `docs/architecture.md`, `docs/conventions/{architecture,ai-sdlc,ownership}.md`, `AGENTS.md`/`CLAUDE.md` under deleted folders.
  - Left as is: `e2e/fixtures/rust-written/**/orso-bridge.js` (recorded test data, not a source copy).
- Builds: `packages/bridge/`, `static.Bridge`
- Owner: Platform (static, server, CI) with Editing · Shared seams: `wails/server/server.go`, `wails/static/`, `.github/` (Platform review)
- Not in this slice: nothing; this closes the feature
- Done when: every criterion above has a passing test, the full e2e suite passes, the required checks are green, and the PR links this item

## Coverage

| Criteria | Slice |
|---|---|
| F1.1–F1.6, F3.1–F3.2 | 1 |
| F2.1–F2.5, F5.1, F5.2, F6.2, F6.3 | 2 |
| F4.1–F4.6 | 3 |
| F5.3, F6.5 | 4 |
| F6.1, F6.4 | 5 |

All 27 criteria, each in exactly one slice.

## Deployment

Merge only (⚠️ confirm the Deployment rule): every slice ships through the normal `release/next` PR, with no migration or manual step. Add `ORSO_E2E_REAL_FRAMEWORKS=1` to the release regression once slice 1 lands. Existing users with `orso()` keep their preview; sites without `orso.yml` content see the F2.4 empty state.
