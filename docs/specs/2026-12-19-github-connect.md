# Connect a local site to GitHub

- Status: draft (on hold: revised after #491, git state from the repository)
- Tracker: #489
- Areas: `wails/github`, `wails/projects`, `wails/platform` (git), `wails/changes`, `wails/assistant` (guide text), `web/src/modules/projects`, `web/src/modules/github`, `web/src/modules/changes`, `e2e/specs/projects/`
- Cost: unknown · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-19

## Problem

A site made from the starter template is a local git repo with no `origin` (`wails/projects/registry.go:648-671` runs `git init -b main` and adds no remote). Only a clone sets the project's `repo` field (`registry.go:544`). `PATCH /api/projects/{id}` can't change it, and no route sets a remote. So once a writer has a local site, they can't share or publish it:

- **Share** on a change returns 400 "this project has no GitHub remote — open a repository first" (`wails/changes/http.go:501`), shown as a toast with no next step. Publish and the live link are hidden (`SharePreviewButton.vue:37-50`).
- **Asking the assistant** fails partway. `gh repo create --source --push` creates the GitHub repo, but its `git remote add` is then refused by the assistant's git shim (`wails/gitshim/gitshim.go`, `remote` is list-only, `push` denied). The writer is left with an empty GitHub repo and a local site, as reported in #489.
- The "Connect GitHub" buttons that do exist (`TaskActions.vue:283`, `SharePreviewButton.vue:143`) only open sign-in.

Facts to build on: sign-in already asks for the `repo` scope (`wails/github/github.go:37`), so creating repos needs no new permission. `apiJSON` (`github.go:871`) handles GitHub API calls, `GitEnv()` (`github.go:411`) gives push credentials, and `GET /api/github/repos` lists repos as `RepoInfo` with `canPush` (`github.go:113`).

**Live branch:** the branch the live site is built from: the GitHub repo's default branch (read from `origin/HEAD`, `wails/platform/git.go:335`), or `main` when that isn't set. A template site starts on `main`.

## Flows

The **Connect to GitHub dialog** is one dialog with three steps: *choose* (create new, or pick existing), *link*, *upload*. Every flow below uses it.

### F1: Create a new repository
`writer opens a local site's card menu → Connect to GitHub → Create new → sees the repo created, linked and named on the card`

- F1.1: Given a signed-in writer and a project with `repo: null`, when they open the project card menu, then it offers "Connect to GitHub". A project with a repo does not offer it.
- F1.2: Given the dialog's Create new tab, then the name defaults to the project's id (already lowercase letters, digits and hyphens) and the repo is private by default, with a public option.
- F1.3: Given a valid name, when they confirm, then a repo is created under the signed-in account, `origin` points at it, the project's `repo` is `owner/name`, and the card shows `owner/name`.
- F1.4: Given the name already exists in the account, when they confirm, then the dialog says the name is taken and keeps the dialog open with the name editable. No repo is created.
- F1.5: Given a writer who is not signed in to GitHub, when they open Connect to GitHub, then the dialog shows the existing GitHub sign-in step first.

### F2: Link an existing repository
`writer → Connect to GitHub → Use existing → picks a repo → sees it linked, or a plain reason it can't be`

- F2.1: The Use existing tab lists only the writer's repos with `canPush` (from `GET /api/github/repos`), with a filter.
- F2.2: Given an empty repo, when they pick it, then it is linked (as F1.3) and the dialog goes to the upload step (F4).
- F2.3: Given a non-empty repo whose default branch shares history with local `main` (one contains the other, or they have a common commit), when they pick it, then it is linked, `origin/HEAD` is set to the repo's default branch (so that branch becomes the live branch, even if it is `master`), and nothing is pushed or overwritten.
- F2.4: Given a repo with commits unrelated to the local site (for example only a README), when they pick it, then nothing is linked, `origin` is as it was before (removed if there was none), its fetched tracking refs are deleted, and the dialog says the repo already has other files and offers Create new instead.
- F2.5: Given a repo the writer can't push to, when it's linked through the API anyway, then the request is refused (403 `no_push_access`) and `origin` is unchanged.

### F3: Retry a failed link
`repo created, linking fails → writer clicks Retry → sees the same repo linked, no duplicate created`

- F3.1: Given the create step succeeded and the link step failed, then the dialog shows the error, names the created repo, and offers Retry (link only) instead of creating again.
- F3.2: When they click Retry, then the link step runs again for the same `owner/name`. Linking is idempotent: an `origin` already pointing at that repo is fine.
- F3.3: Given the dialog was closed after a failed link, when they reopen Connect to GitHub and pick the created repo under Use existing, then it links (it is empty, F2.2).

### F4: First upload
`linked to an empty repo → writer clicks Upload site → sees the site on GitHub and can share changes`

- F4.1: Given a linked repo with no live branch on GitHub, then the dialog's last step shows "Upload site to GitHub" and nothing is pushed until it is clicked.
- F4.2: When they click it, then the local live branch (`main`) is pushed to `origin`, `origin/HEAD` is set, and the dialog says the site is on GitHub with a link to the repo.
- F4.3: Given the writer closed the dialog without uploading, when they click Share (`TaskActions`) or Publish (`SharePreviewButton`) on a change, then the dialog opens at the upload step instead of failing.
- F4.4: Given the upload fails (network or credentials), then the dialog shows a plain error and Retry, and the link is kept.

### F5: Share an unconnected change
`writer clicks Share on a change in a local site → sees the Connect to GitHub dialog, then can share`

- F5.1: Given a project with `repo: null`, when they click Share (`TaskActions`), then the Connect to GitHub dialog opens and no toast error appears.
- F5.2: Given they finish connecting (and uploading), then Share is available again and sharing is a separate, explicit click. Connecting never shares or publishes by itself.

### F6: The assistant points to the app
`writer asks the assistant to put the site on GitHub → assistant tells them to use Connect to GitHub`

- F6.1: The assistant's git guide (`GitGuide`, `wails/assistant/guides.go`) says that when there is no `origin`, the assistant must not create or link a repository (`gh repo create`, `git remote`) and should tell the writer to use Connect to GitHub in the app. The git shim's rules don't change.

## Approach

Two daemon calls, so that creating and linking can fail independently (F3), plus an upload call. The dialog runs them in order. Create lives in `github` (it only touches GitHub). Link and upload live in `projects` (they change the project's git remote and the registry); they run git through `projects`' existing `git()` wrapper (`registry.go:737`), so no `platform` API is added. Share and publish keep their current `p.Repo == ""` check and add one local check, with no network call: `refs/remotes/origin/<live>` missing means the site was never uploaded (Connect fetches and Upload pushes with `-u`, so that ref exists exactly when GitHub has the live branch).

Rejected:
- **Let the assistant add remotes and push** (loosen the git shim): weakens the shim's default-deny boundary, and the writer still has no guided path.
- **One combined create-and-link call:** a link failure after create would leave a repo the UI can't name, so the writer would have to start over (the bug in #489).
- **Merging an unrelated existing repo** (owner decision): more code and surprising. Unrelated repos are refused (F2.4).

Shapes:

```go
// wails/github (NEW) — POST /api/github/repos {name, private} → 201 RepoInfo
// 422 reason "name_taken"; 401 when not signed in.
func (a *Auth) CreateRepo(name string, private bool) (RepoInfo, error) // POST /user/repos, auto_init false

// wails/projects (CHANGED): the existing GitHub port (http.go:16) gains one method,
// filled in by wails/server/adapters.go from GET /repos/{owner}/{name} permissions.push.
CanPush(repo string) (bool, error)

// wails/projects (NEW) — POST /api/projects/{id}/github {repo:"owner/name"} → 200 {project, needsUpload}
// 409 reason "unrelated_history"; 403 reason "no_push_access"; 409 reason "repo_mismatch"
// when the project already has a different repo.
// Guarantees: a refused link leaves origin as it was (F2.4); linking the same repo twice is fine (F3.2).
func (r *Registry) Connect(id, repo string, env []string) (info Info, needsUpload bool, err error)

// wails/projects (NEW) — POST /api/projects/{id}/github/upload → 200 {project}
func (r *Registry) Upload(id string, env []string) error // push -u origin main; set origin/HEAD

// wails/changes (CHANGED): share/publish return 409 reason "needs_upload"
// when refs/remotes/origin/<live> doesn't exist.
```

```ts
// web/src/modules/projects (NEW): ConnectGithubDialog.vue, exported from projects/index.ts so
// modules/changes can open it: from the project card menu, TaskActions' Share (when
// project.repo is null), and on a "needs_upload" error from Share or Publish.
// web/src/modules/github/store.ts (CHANGED): createRepo(name, isPrivate)
// web/src/modules/projects/store.ts (CHANGED): connectRepo(id, repo), uploadSite(id)
```

The repo picker reuses `RepoBrowser.vue`'s listing with two new props: the click action (today it always calls `projects.cloneRepo`) and a `canPush` filter, so cloning and linking share one list.

Every new route gets an HTTP contract test in its module's `*_test.go` and a row in `docs/conventions/testing.md`'s Route contracts table. Playwright specs in `e2e/specs/projects/` cover F1, F2.4, F4 and F5 against the e2e GitHub stub and its bare remote (`e2e/fixtures/githubStub`). `wails/server/adapters.go` and `changes/http.go` are shared seams, so their PRs are flagged for Platform review.

## Out of scope

- Creating repos under an organisation (owner decision). Org repos can still be linked through Use existing.
- Changing or removing a project's repo once linked.
- Combining an unrelated existing repo with the site (owner decision: refused, F2.4).
- Listing more than the first 100 repos (`/user/repos` reads one page today). It's a known limit of the existing picker, not changed here.
- Setting up deployment (Cloudflare and so on) for the new repo.

## Open questions

- None. Decided 2026-12-19:
  - Q: Existing repo with unrelated history? → A: Link only if empty or related; otherwise explain and offer Create new.
  - Q: First upload to an empty repo? → A: An explicit "Upload site to GitHub" step; nothing is pushed on connect.
  - Q: Where can a repo be created? → A: The signed-in personal account, private by default.
  - Q: New assistant abilities? → A: None. The assistant points the writer to Connect to GitHub.

## Release notes

Put a local site on GitHub from the app: Connect to GitHub creates a new repository or links one you already have, then uploads your site when you say so.
