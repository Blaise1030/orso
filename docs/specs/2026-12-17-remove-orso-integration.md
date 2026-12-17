# Any framework: remove the orso() Astro integration

- Status: approved (2026-12-17)
- Tracker: none yet (the plan creates the parent issue)
- Areas: see the table below
- Cost: $unknown (the host reports no usage) · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-17

| Kind | Paths |
|---|---|
| Deleted | `packages/astro/` (its two bridge files and their tests move, see Approach) · `templates/astro-starter/integrations/orso/` · `site/integrations/orso/` · `wails/content/integration.go` · `web/src/modules/review/shots/desktop.ts` (+ test) |
| Daemon | `wails/static/` (`gen.go`, `static.go`) · `wails/projects/` (`assets.go` `ExtractIntegration`, `init.go`) · `wails/cmd/orso/wire.go` · `wails/server/server.go` (shared seam: Platform review) · `wails/content/` (`catalog.go`, `mutation.go`, `lifecycle.go`, `http.go`, `settings.go`) · `wails/settings/settings.go` · `wails/preview/` · `wails/review/` |
| Web | `web/src/modules/content/` (`ContentPanel.vue`, `agentRequests.ts`, `store.ts`) · `web/src/modules/review/shots/ShotPicker.vue` · `web/src/components/ui/browser-frame/BrowserFrame.vue` · `web/src/modules/preview/pageErrors.test.ts` |
| Sites and skills | `templates/astro-starter/` (`astro.config.mjs`, `src/content/collections.js`, new `orso.yml`) · `site/astro.config.mjs` · `skills/setup-orso/` |
| Tests and CI | `e2e/fixtures/`, `e2e/specs/review/review-inbox.spec.ts` · `.github/workflows/*` steps that build, test or audit `packages/astro` · `.github/CODEOWNERS` |
| Docs | help: `is-my-site-compatible.md`, `orso-yml-project.md`, `set-up-by-hand.md`, `set-up-with-the-agent-skill.md`, `make-collections-editable.md`, `configure-orso-yml.md` · `docs/architecture.md` · `docs/conventions/architecture.md`, `ai-sdlc.md` (release audit list), `ownership.md` · every `AGENTS.md`/`CLAUDE.md` under a deleted folder |

## Terms

| Term | Means |
|---|---|
| Integration | `orso()`, the Astro integration in `packages/astro/src`, copied into each site as `integrations/orso/` |
| Bridge | `bridge.js` + `capture.js`: the script in a previewed page that runs the element picker, comment pins and error reports |
| Self-capture | The bridge drawing a picked area of its own page to an image (`capture.js`), so a screenshot needs no screen-sharing permission |
| Preview proxy | The daemon's per-project origin (`Origins`, `wails/preview/preview.go`) that forwards to the site's dev server and adds the bridge to every HTML page (`wails/preview/bridge.go`) |
| Pull request preview | A deployed build of a pull request's head (Cloudflare, Netlify, …). The daemon reads its address from GitHub deployments (`review.PreviewURL`, `wails/review/http.go:95`) |
| Remote preview origin | NEW: a preview proxy origin whose target is a pull request preview instead of a local dev server |
| `orso.yml` content | The `content` key in `orso.yml` that lists collections and files (help: `orso-yml-content.md`) |

## Problem

orso only edits Astro sites, and only ones that carry orso's own code. A site must add `orso()` to `astro.config`, copy `integrations/orso/` into the repo and load collections with `orsoGlob` (help: `is-my-site-compatible.md`). That rules out Next.js and Nuxt, and makes adoption a code change in the user's repo.

Most of what the integration does, the daemon already does without it:

- **Bridge.** The preview proxy adds the bridge to any HTML page and strips compression first (`bridge.go`, `preview.go:509`). It skips pages that already carry it.
- **Content.** When `orso.yml` has `content`, the daemon builds the Content tab from it alone (`catalog.go:4`) and saves those collections straight to disk (`mutation.go:725`). orso's own `site/` already works this way.
- **Dev server ready.** `preview.ReadyPort` reads any `http://localhost:PORT` line, which Next.js and Nuxt both print.

What still ties orso to Astro or to the integration:

1. Collections from Astro's content config come from `.astro/orso-content.json`, written by `orso()`, and save through its `POST /__orso` endpoint (`wails/content/integration.go`). Entry preview links without a `preview` key ask the same endpoint.
2. `root` must contain `astro.config.*` (`wails/settings/settings.go:292`, `wails/content/settings.go:204`), so a Next.js app in `apps/web` is rejected.
3. The default dev command `npm run dev -- --port {port} --host {host} --ignore-lock` fails on Next.js, whose flag is `--hostname` and which rejects unknown options. `--ignore-lock` exists because Astro backgrounds `astro dev` when it detects an agent (commit a629374c). `orso init` writes this command into every `orso.yml` it creates (`init.go:59`), and it is defined twice (`init.go:15`, `settings.go:31`).
4. Review screenshots of a pull request preview avoid the screen-sharing prompt only when the deployed build carries the bridge, which `orso()` adds when the site is built with `ORSO_PREVIEW=1`. The Mac app moved from Tauri to Wails; the other prompt-free path, `desktopCapture` (`web/src/modules/review/shots/desktop.ts`), still calls Tauri's `capture_region`, which the Wails app lacks. So without the integration every screenshot asks to share the screen.
5. `orso init` prints "Add orso() to astro.config" (`init.go:182`) and copies the integration into new sites (`ExtractIntegration`, `wails/projects/assets.go:49`). The Content tab's empty state and its agent request ask for `orso()` and `orsoGlob` (`ContentPanel.vue:578`, `agentRequests.ts:6`). The starter template uses `orso({ collections })`. `skills/setup-orso` teaches `orso()` and `orsoGlob`.
6. The daemon gets the bridge source from the integration: `wails/static/gen.go:24` embeds `packages/astro/src` as `static.Integration`, and `server.go:501` reads `bridge.js` and `capture.js` from it.

## Flows

### F1: Preview a site with no orso code
`Site owner opens a Next.js, Nuxt or Astro project that has no orso() and no integrations/orso/ → sees the live preview, can pick an element and comment on it`

Acceptance criteria:
- F1.1: Given an Astro project without `orso()`, when the preview loads, then the page carries exactly one bridge and the picker selects an element.
- F1.2: Given a Next.js project (`next` in the `dependencies` or `devDependencies` of `<root>/package.json`) with no `dev` in `orso.yml`, when orso starts its dev server, then the command passes `--port {port} --hostname {host}` and not `--host` or `--ignore-lock`, and the preview loads with the picker working. This e2e passing is the condition for any public "works with Next.js" claim.
- F1.3: Given a Nuxt project (`nuxt` in the same `package.json`) with no `dev` in `orso.yml`, when orso starts its dev server, then the command passes `--port {port} --host {host}` and not `--ignore-lock`, and the preview loads with the picker working.
- F1.4: Given a project with neither dependency and no `dev` in `orso.yml`, then the command is today's default, `--ignore-lock` included.
- F1.5: Given `dev` is set in `orso.yml`, then orso runs it as written, whatever the framework.
- F1.6: Given a site that still includes the old `orso()` integration, when the preview loads, then the page carries one bridge, not two.

### F2: Edit content described in orso.yml
`Site owner opens the Content tab → sees the collections from orso.yml, edits an entry and saves it, with no orso code in the site`

Acceptance criteria:
- F2.1: Given `orso.yml` has `content`, when the Content tab opens, then it lists those collections, for an Astro, a Next.js and a Nuxt project alike.
- F2.2: Given a collection from `orso.yml`, when an entry is created, saved, renamed or deleted, then the file on disk changes and no request goes to the dev server.
- F2.3: Given a collection with a `preview` key, when the user previews an entry, then the preview opens that path. Given no `preview` key, then the entry has no preview link and no error.
- F2.4: Given `orso.yml` has no `content` (even if `.astro/orso-content.json` exists), when the Content tab opens, then it shows an empty state that says to describe the content in `orso.yml`, links the help article `/help/orso-yml-content/`, and offers an "Ask the agent to set it up" action.
- F2.5: Given that action is used, then the agent's request asks it to write `content` in `orso.yml` and does not mention `orso()` or `orsoGlob`.

### F3: Site in a subfolder
`Site owner sets root: apps/web for a Next.js app → orso accepts it`

Acceptance criteria:
- F3.1: Given `root` names a folder inside the project with no `astro.config.*`, when settings load, then there is no error on `root`.
- F3.2: Given `root` points outside the project, to a missing folder or to a file, then today's errors still apply.

### F4: Screenshot a pull request preview without sharing the screen
`Reviewer opens a pull request whose preview is deployed, picks an area → gets a screenshot comment with no screen-sharing prompt`

Acceptance criteria:
- F4.1: Given a pull request whose head has a successful deployment URL, when the Review page shows it, then the frame loads it through a remote preview origin, not the deployment URL directly.
- F4.2: Given that framed preview, when the reviewer picks an area, then the screenshot comes from self-capture and the browser shows no screen-sharing prompt, in the Mac app and in a browser.
- F4.3: Given the preview's pages reference their CSS, JS, images and pages by relative or root-relative URLs, then they load through the remote preview origin and the page renders as it does unproxied (e2e against a fixture site).
- F4.4: Given any request to a remote preview origin, then the daemon forwards it only to the deployment host fixed when the origin was made, follows no redirect to another host, and forwards no orso cookie or token to it.
- F4.5: Given the deployment answers 401 or 403 (a password-protected preview), then the frame shows the deployment's answer and screenshots fall back to sharing the tab.
- F4.6: Given a pull request with no deployment URL, then the Review page behaves as today.

### F5: Start or adopt a site without the integration
`New user creates a site from the starter, or adopts an existing repo with the setup skill → gets an orso.yml and no orso code`

Acceptance criteria:
- F5.1: Given a new project from the starter template, then it has an `orso.yml` with `content` for the starter's collections, no `integrations/orso/`, and no `orso` import in `astro.config.mjs`; the Content tab lists those collections and saves to them.
- F5.2: Given `orso init` runs, then its output does not tell the user to add `orso()`, and the `orso.yml` it writes has no `dev` key, so F1.2–F1.4 pick the command.
- F5.3: Given `skills/setup-orso`, then it tells the agent to write `orso.yml` (`content`, and `dev` only when the defaults don't fit) and never to add `orso()`, `orsoGlob` or `integrations/orso/`.

### F6: The integration is gone
`Maintainer builds orso → there is one copy of the bridge and no integration code`

Acceptance criteria:
- F6.1: `packages/astro/`, `templates/astro-starter/integrations/orso/` and `site/integrations/orso/` do not exist; the bridge source lives in one folder, which the daemon embeds.
- F6.2: `wails/content` has no `/__orso` client and no `.astro/orso-content.json` reader; `wails/projects` copies no integration into new sites.
- F6.3: The default dev command is defined once.
- F6.4: `just build`, `just test` and `just e2e` pass with no step that builds, tests or audits `packages/astro`.
- F6.5: No help article says a site needs Astro, `orso()` or `orsoGlob` to use the preview or the Content tab.

## Approach

Make `orso.yml` the only source of content and the daemon the only place the bridge comes from, then delete the integration. Pull request previews go through a remote preview origin, so the daemon adds the bridge there instead of at build time.

Rejected:
- **Keep reading Astro's content config in the daemon** (parse `content.config.ts`). Astro-only code to keep up with Astro's API; the owner chose one content source for every framework (2026-12-17).
- **Accept the screen-sharing prompt for pull request previews.** Removing the integration takes the prompt-free path away from every site that has it today; the owner chose to keep it prompt-free (2026-12-17).
- **Native window snapshot in the Mac app** (a Wails `capture_region`). Works only in the Mac app, not in a browser.
- **Headless Chrome in the daemon.** Needs Chrome on the user's machine and a large dependency.
- **Keep `packages/astro` as an optional extra.** Two ways to set up a site, and its copies drift (three copies of `bridge.js` today).

Shapes:

- (MOVED) `packages/bridge/`: `bridge.js`, `capture.js` and their node tests (today `packages/astro/test/comment-mode.test.mjs` and the bridge cases in `integration.test.mjs`). It stays a JS package, not a folder under `wails/`, because those tests run under node in CI.
- (CHANGED) `wails/static`: embeds `packages/bridge` as `static.Bridge`; `static.Integration` goes. `projects.Assets.Integration` and `ExtractIntegration` go; `server.go` reads the bridge from `static.Bridge`.
- (CHANGED) `wails/content/catalog.go`: collections come from `orso.yml` `content` only. `Collection.fromSettings` and the `needsEndpoint` branches in `mutation.go`/`lifecycle.go` go, since every collection saves locally.
- (CHANGED) the `root` check no longer requires `astro.config.*` (both `settings.go` files).
- (CHANGED) `orso init` writes no `dev` key; `projects.DefaultDev` goes in favour of `settings.DefaultDev`.

```go
// (NEW) wails/settings — the dev command when orso.yml sets none.
// Called where the dev command is resolved today (settings.go:323); reads <root>/package.json.
// next → "npm run dev -- --port {port} --hostname {host}"
// nuxt → "npm run dev -- --port {port} --host {host}"
// else → DefaultDev (unchanged)
func DefaultDevFor(packageJSON []byte) string

// (NEW) wails/preview — Origins.Ensure (preview.go:440) gains a remote target instead of a twin.
// The target host is fixed at creation; the proxy refuses other hosts and strips orso credentials.
func (o *Origins) EnsureRemote(projectID string, pr int, target *url.URL) (Access, error)
```

```
// (NEW) route, in wails/review
GET /api/projects/{id}/reviews/{number}/preview → {"url": "<remote preview origin>"} or {"url": ""}
// The daemon looks up the head's deployment URL itself; the client never sends a target.
```

- (CHANGED) `web/src/modules/review`: the frame's URL is the remote preview origin from that route. `ShotPicker` tries self-capture, then sharing the tab.
- (DELETED) `desktop.ts`: the Tauri capture path, dead under Wails.

The remote preview origin is new attack surface (remote content on an orso origin, with the bridge talking to the app). The slice that builds it runs `security-review`.

## Out of scope

- A Next.js or Nuxt starter template. New projects still start from the Astro starter.
- Frameworks other than Next.js and Nuxt for the dev command. Others set `dev` in `orso.yml`.
- Migrating users' existing sites automatically. Their `orso()` keeps working for the preview (F1.6); the Content tab asks them to add `orso.yml` content (F2.4).
- Post-build page checks (`astro:build:done` audit): dropped, not replaced (owner, 2026-12-17).
- Rewriting absolute links to the deployment's own host inside a remote preview. Assets at such links still load directly; a page reached by one leaves the remote preview origin and has no bridge there.
- Password-protected pull request previews (F4.5 only says what happens).
- Next.js `allowedDevOrigins` blocking dev requests from orso's preview origin. If F1.2's e2e shows it, that's a fix inside F1, not a follow-up.

## Open questions

- None. Decided by the owner on 2026-12-17: content only from `orso.yml`; page checks dropped; pull request preview screenshots go through a remote preview origin in the daemon.

## Release notes

orso now opens Next.js and Nuxt sites as well as Astro, with no orso code in your repo: describe your content in `orso.yml` and open the project. Sites that used `orso()` keep their preview; add a `content` section to `orso.yml` to keep editing content.
