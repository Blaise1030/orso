# Framework templates: Next.js, Nuxt, 11ty, SvelteKit and Remix

- Status: approved (2026-12-19)
- Tracker: #444
- Areas: `templates/` (5 new starters) · `wails/projects/` (`registry.go`, `assets.go`, `http.go`, new `templates.go`) · `wails/static/` (`gen.go`, `static.go`), `wails/server/server.go`, `wails/cmd/orso/wire.go` (Platform review) · `web/src/app/SetupCheck.vue`, `web/src/App.vue` (onboarding) · `web/src/modules/projects/` (`TemplateGallery.vue`, `RepoBrowser.vue`, `NewProjectDialog.vue`, `ProjectsGrid.vue`) · `web/src/core/api.ts` · `e2e/specs/projects/`, `e2e/fixtures/` · `.github/workflows/ci.yml`, `.github/scripts/ci-select.mjs` (Platform review) · `docs/conventions/ai-sdlc.md` (release audit list) · help: `site/src/content/helpDocs`
- Cost: $unknown (the host reports no usage) · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-19

## Problem

The landing page's "works with your stack" row (`site/src/components/sections/Logos.astro:9`) shows Astro, Next.js, Nuxt, Remix and Svelte (11ty is the user's addition). A new project, though, can start only from `templates/astro-starter`. Only that one template is wired in, from start to finish:

- `wails/static/gen.go:23` embeds only `templates/astro-starter`.
- `wails/projects/assets.go:15` has one `Template fs.FS`, and `registry.go:663` hard-codes the commit message `Initial commit from astro-starter template`.
- `POST /api/projects` takes only `{name}` (`http.go:80`), and `TemplateGallery.vue` has one hard-coded card.

So someone who wants a Next.js or Nuxt site has to make the site somewhere else, push it to GitHub and open it in orso. Since #413 removed the `orso()` Astro integration, orso works with any framework through three things:
- `orso.yml`, which drives the Content tab,
- its preview proxy, which adds the bridge script to every page,
- `DefaultDevFor` (`wails/settings/settings.go:45`), which picks the dev command.

Templates are the only part of orso still tied to Astro.

## Decisions (from the user)

- Ship six new templates: Next.js, Nuxt, 11ty, SvelteKit, Remix and TanStack Start (TanStack Start added by the user on 2026-12-19).
- **Nothing is embedded.** Every template, Astro included, is downloaded from this repo's `templates/<id>/` on GitHub when a project is created.
- The download comes from **the app's release tag**, so a template always matches the app version that created it.
- **No orso package or plugin in any template.** Each one is a plain site for its framework.
- **Onboarding asks how to start.** A new last step asks whether to start from a template or from one of the user's GitHub repositories.
- **Minimal and easy to start.** Each new template is the smallest working site: three pages, one layout, plain CSS, and as few dependencies as its framework allows.

Assumed: "Remix" means React Router v7 framework mode, which is what Remix became. Its id is `react-router-starter`, and its card reads "Remix (React Router)".

## Flows

### F1: Pick a template
`User opens Projects → sees seven template cards (Astro, Next.js, Nuxt, 11ty, SvelteKit, Remix (React Router), TanStack Start), each with its framework's logo as the thumbnail, its name and a one-line description`

- F1.1: Given the Projects screen, when it loads, then the gallery shows one card for each entry in `GET /api/templates`, in the response's order, with Astro first.
- F1.2: Given the gallery, when the user clicks a card, then the New project dialog opens and names that template ("New Next.js site").
- F1.3: Given the gallery, when a card has keyboard focus and the user presses Enter, then the dialog opens the same way.

### F2: Create a project from a template
`User names the site and confirms → sees the new project open with its dev server running and the template's home page in the preview`

- F2.1: Given a network connection, when the user creates a project from any template, then the project dir holds only that template's files. Nothing outside the template folder comes along, including the source repo's `.git`.
- F2.2: Given F2.1, then the project has a fresh git repo on `main` with exactly one commit, `Initial commit from <id> template`. The commit is authored as the signed-in user, or `orso` when nobody is signed in, and the repo has no remote.
- F2.3: Given F2.1, then the bundled skills (`BundledSkillNames`) exist under `.agents/skills` and `.claude/skills`.
- F2.4: Given F2.1, then dependencies are installed with `orso.yml`'s `install` command, and the dev server reaches `running`.
- F2.5: Given a template, when a project is created from it and started, then `GET /` through the preview proxy returns 200 HTML that carries the bridge script.
- F2.6: Given a release build, then the template is downloaded from tag `v<app version>`. Given a dev build (version `dev`), it is downloaded from `main`.
- F2.7: Given the built app, then it contains no template files. `wails/static` embeds no `templates/` folder, only the Design tab's starter `DESIGN.md` (see Approach).
- F2.8: Given `POST /api/projects` with no `template`, then the project is created from `astro-starter`, as today.

### F3: Edit content in a new template
`User opens the Content tab → sees Posts with the sample posts; edits a title → sees the new title on the post's page in the preview`

- F3.1: Given a project from any of the new templates, when the Content tab opens, then it lists a `Posts` collection with at least two sample posts.
- F3.2: Given F3.1, when the user changes a post's title and saves, then the post's `preview` path (`/posts/{slug}/`) shows the new title once the dev server reloads.
- F3.3: Given F3.1, when the user creates a new post, then it appears on the posts index page.

### F4: Creation fails cleanly
`User creates a project while offline → sees an error that says the template could not be downloaded, and no half-made project`

- F4.1: Given no network, or a failed download, when the user creates a project from any template, then the API answers 502 with the error envelope and code `GITHUB_ERR` (the existing `platform.GithubErr`). The message names the template and says to check the connection.
- F4.2: Given F4.1, then no project is registered and no project dir is left in the projects dir.
- F4.3: Given F4.1, then the dialog stays open showing the error, and the user can try again.
- F4.4: Given `POST /api/projects` with a `template` id not in the list, then the API answers 400 and creates nothing.

### F5: Each template is a plain, working site
`A maintainer opens a PR that changes a template → CI installs, builds and checks it`

- F5.1: Given each template, then its `package.json` has no dependency whose name contains `orso`.
- F5.2: Given each template, then it has an `orso.yml` with `install`, `dev` and a `posts` collection that matches `schemas/orso.schema.json`, plus `DESIGN.md`, `AGENTS.md` and `README.md`.
- F5.3: Given each template, then its `orso.yml` sets `dev` explicitly, so the dev command doesn't depend on `DefaultDevFor`.
- F5.4: Given each template, when CI runs (`gh workflow run ci.yml --ref <branch>`, the PR gate in `verification.md`), then a `Template (<id>)` job installs and builds it, and the built posts index lists every sample post. Today only `astro-starter` has such a job (`ci.yml:181`). This spec turns it into a matrix over all six templates and adds an entry for each in `ci-select.mjs`.
- F5.5: Given a release, then the release checklist's security step runs `npm audit --omit=dev` in every template, not just `astro-starter`.
- F5.6: Given each new template, then its routes are exactly `/`, `/posts/` and `/posts/{slug}/`, sharing one layout.
- F5.7: Given each new template, then its `dependencies` and `devDependencies` hold only the framework, its official adapter or content module if it needs one, and at most one Markdown/front-matter parser. There's no CSS framework, UI library, linter or test runner; styling is one plain CSS file.
- F5.8: Given each new template, then its `README.md` gets a reader from clone to a running site in at most three commands (`npm install`, `npm run dev`), and names the files to edit first: the home page, the layout, the CSS file and `src/content/posts/`.

### F6: Choose how to start, during onboarding
`New user finishes the assistant step → sees "Your first site" with two choices: start from a template, or open one of their GitHub repositories → picks one → sees the new project open`

- F6.1: Given onboarding with the assistant step done, when the user presses Continue, then a 4th step, "Your first site", shows two choices: "Start from a template" and "Use a GitHub repository".
- F6.2: Given F6.1, when the user picks "Start from a template", then the template gallery from F1 shows in the step. Picking a card and naming the site creates the project (F2), closes onboarding and opens the project.
- F6.3: Given F6.1, when the user picks "Use a GitHub repository", then the user's repositories list shows in the step (the same list as on the Projects screen). Opening one clones it, closes onboarding and opens the project.
- F6.4: Given F6.1, when the user presses "Skip for now", then onboarding closes on the Projects screen, as "Start building" does today.
- F6.5: Given the user already has at least one project, when onboarding opens, then the "Your first site" step isn't shown, and the assistant step's button reads "Start building" as today.
- F6.6: Given F6.2 and the download fails, then the F4 error shows in the step, and onboarding stays open.

## Approach

**Template sources live in this repo under `templates/<id>/`.** To create a project, the daemon does a shallow, sparse clone of the public `Blaise1030/orso` repo at the app's release tag. It copies the one template folder into the new project, then runs the steps Astro runs today: bundled skills, install, `git init` and the first commit. `ExtractTemplate`'s copy from an embedded `fs.FS` becomes this fetch, and `static.Template` is removed.

Why this approach:
- **One source of truth.** One CI covers every template, with no new repos, mirror jobs or secrets.
- **Matching versions.** Pinning to the release tag means a template always matches the app that clones it (the `orso.yml` schema and the dev command), and it has passed the release gate, including the security audit. Template fixes ship with app releases.
- **Small download.** `--depth 1 --filter=blob:none --sparse` downloads only the one folder's files, not the whole 380 MB repo. It needs git 2.25 or later.

**The Design tab's starter.** `server.go:206` reads the embedded template's `DESIGN.md` and offers it in the Design tab when a project has none. The app keeps embedding that one file (`templates/astro-starter/DESIGN.md`) as `static.StarterDesign`. It's a starter document, not a template, so a project with no `DESIGN.md` still gets the offer when offline.

**Where the repo address comes from.** The template repo is `<GitHub git URL>/Blaise1030/orso.git`, built from the existing `github.Config.GitURL` (`--github-git-url`, `ORSO_GITHUB_GIT_URL`). The ref comes from `platform.Version`. There's no new setting. Tests already point `GitURL` at a local folder (`e2e/fixtures/daemon.ts`), so every e2e test seeds a bare `Blaise1030/orso` repo from the checkout with `createBareRemote`, and nothing touches the network.

**Trust.** The downloaded `orso.yml`'s `install` command runs on the user's machine, and a git tag can be moved. We accept the tag: anyone who can move a release tag on `Blaise1030/orso` can also replace the app download on that release, so pinning a commit adds no protection.

**Onboarding reuses the Projects screen's parts.** The new step puts `TemplateGallery` (with `NewProjectDialog`) and `RepoBrowser` from `web/src/modules/projects/` inside `SetupCheck.vue`. It adds no new API.

**The template list lives in the daemon.** The daemon has to check the requested id, and serving the card text from the same list keeps one source.

Rejected:
- **One GitHub template repo per framework** (`orso-template-nextjs`, …). Users could press "Use this template" on GitHub, but this means five repos, each with its own CI, or a mirror workflow with a push token. Worth doing later if people ask. The daemon would then switch from a sparse copy of one folder to a full clone of each repo.
- **Clone at `main`.** Every merge would reach every installed app at once, skipping the release gate and its audit. An older app could also receive a template that needs a newer `orso.yml` schema.
- **Embed the templates in the app.** The user ruled this out: always pull from the remote.

Shapes:

```go
// wails/projects/templates.go (NEW)
type Template struct {
	ID          string `json:"id"`          // "nextjs-starter"; also the folder under templates/
	Name        string `json:"name"`        // "Next.js"
	Description string `json:"description"` // one line for the card
	Framework   string `json:"framework"`   // icon key the web app maps to an icon it already has:
	                                          // "astro" | "next" | "nuxt" | "eleventy" | "svelte" | "react-router" | "tanstack"
}

// Order is part of the contract (F1.1): Astro, Next.js, Nuxt, 11ty, SvelteKit, Remix, TanStack Start.
var Templates = []Template{ /* astro-starter, nextjs-starter, nuxt-starter,
                               eleventy-starter, sveltekit-starter, react-router-starter,
                               tanstack-start-starter */ }

// wails/projects/registry.go (CHANGED)
type Source struct {
	Repo     string
	URL      string
	Env      []string
	Template string // NEW: template id when Repo is empty; "" means astro-starter
}

// Repo: GitURL + "/Blaise1030/orso.git" (existing github.Config.GitURL; no new option).
// Ref:  "v" + platform.Version; "main" when the version is "dev".

// wails/projects/assets.go (CHANGED): Assets.Template removed.
// wails/static (CHANGED): Template removed; StarterDesign []byte added.
```

```
GET  /api/templates            (NEW)     → 200 {templates: Template[]}
POST /api/projects             (CHANGED) {name, template?: string} → 201 Info
                                         unknown template → 400 BAD_REQUEST; download failure → 502 GITHUB_ERR
                                         (both listed under Route contracts in testing.md, tested in wails/projects/http_test.go)
```

```ts
// web/src/core/api.ts (CHANGED)
templates: () => json<{ templates: Template[] }>("GET", "/api/templates"),
createProject: (name: string, template?: string) => json<Project>("POST", "/api/projects", { body: { name, template } }),
```

Each template sets `dev` in `orso.yml` for its framework, for example `npx @11ty/eleventy --serve --port {port}` for 11ty. Each one keeps posts as Markdown in `src/content/posts/*.md` with `title` and `date` front matter, and reads them the usual way for its framework:

| Framework | How it reads the posts |
|---|---|
| Nuxt | Nuxt Content |
| 11ty | 11ty collections |
| Next.js | `fs` plus a Markdown parser |
| SvelteKit, React Router | `import.meta.glob` |
| TanStack Start | `import.meta.glob` in a server function, so post text stays on the server |

## Out of scope

- Creating a project offline. With nothing embedded, the user needs a network connection, and on first run they get the F4 error until they're online.
- Templates beyond these six, and user-made or community templates.
- A "Use this template" GitHub repo for each framework (see Rejected).
- Changing `DefaultDevFor`: templates set `dev` themselves.
- Landing page changes, including adding 11ty to the logo row. The release's landing and help PR decides those.
- Deleting the leftover `templates/astro-marketing/`, which holds only committed build output. That's a separate cleanup.

## Open questions

None. All three were answered on 2026-12-19:
- Download from the release tag.
- Templates come from this repo.
- Nothing is embedded.

## Release notes

New sites can start from Next.js, Nuxt, 11ty, SvelteKit, Remix or TanStack Start templates, as well as Astro. orso downloads the template when you create a project, so the app stays small. Creating a project now needs an internet connection.
