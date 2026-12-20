# Connect a local site to GitHub

- Status: approved (2026-12-20)
- Tracker: #489
- Areas: `wails/github`, `wails/projects`, `wails/changes`, `wails/gitshim`, `wails/assistant` (guide text), `web/src/modules/projects`, `web/src/modules/github`, `web/src/modules/changes`, `e2e/specs/projects/`, `e2e/specs/changes/`, `e2e/fixtures/githubStub.ts`
- Cost: unknown · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-19, revised 2026-12-20

## Problem

A site made from a starter template is a local git repo with no `origin`: create runs `git init -b main` and adds no remote (`wails/projects/registry.go:800`). Since #491, a project's `repo` (`owner/name`) is read from its `origin` URL every time (`wails/projects/origin.go:17`, `registry.go:371`); it is no longer stored. So a site is connected exactly when its `origin` points at GitHub, but no route and no button in the app adds one. Once a writer has a local site, they can't share or publish it:

- **Share** on a change returns 400 "this project has no GitHub remote — open a repository first" (`noRemote`, `wails/changes/http.go:531`), shown as a toast with no next step. Publish is hidden while `repo` is null (`usePublish.ts:16-18`).
- **Asking the assistant** fails partway. `gh repo create --source --push` creates the GitHub repo, then its `git remote add` is refused by the assistant's git shim (`wails/gitshim/gitshim.go`: `remote` is list-only, `push` denied). The writer is left with an empty GitHub repo and a local site, as reported in #489. Since #519 the refusal (`ConnectMsg`, `gitshim.go:33-38`) tells the assistant to ask the writer to open Terminal and run `git remote add` and `git push` themselves, which a non-technical writer can't be expected to do.
- The "Connect GitHub" button that does exist (`TaskActions.vue:283`) only opens sign-in.

Facts to build on: sign-in already asks for the `repo` scope (`wails/github/github.go:37`), so creating repos needs no new permission. `apiJSON` (`github.go:871`) handles GitHub API calls, `GitEnv()` (`github.go:411`) gives push credentials, `CanPush(repo)` (`github.go:752`) already exists (the review module uses it), and `GET /api/github/repos` lists repos as `RepoInfo` with `canPush` (`github.go:113`). A remote added by any route shows up on the next project list read (F1.3 of `docs/specs/2026-12-19-git-native-state.md`).

## Terms

| Term | Meaning |
|---|---|
| Writer | the person using orso, usually not technical |
| Project card | a site's tile on the Projects screen; its menu is `actionsFor` in `ProjectsGrid.vue` |
| Change | a draft: a `content/<slug>` branch |
| Share | push a change's branch and open or update its draft PR (`TaskActions`) |
| Publish (a change) | mark the change's PR ready and merge it into the live branch (`TaskActions` status menu, `usePublish.ts`) |
| Live branch | the branch the live site is built from: the GitHub repo's default branch (read from `origin/HEAD`, `platform.DefaultBranch`, `wails/platform/git.go:345`), or `main` when that isn't set. A template site starts on `main` |
| Upload | push the local live branch to GitHub. On a template with a deploy workflow (today the Astro starter, `templates/astro-starter/.github/workflows/deploy.yml`), this also puts the live site online |

## Flows

The **Connect to GitHub dialog** has three steps: *choose* (create new, or pick existing), *confirm*, then *connect*, which links the repo and uploads the site in one go. If connecting fails, the connect step shows the error, names the repo, and offers **Retry**, which runs connect again for that repo (F3). Every flow below uses the dialog.

### F1: Create a new repository
`writer opens a local site's card menu → Connect to GitHub → Create new → confirms → sees the site on GitHub and the repo named on the card`

- F1.1: Given a signed-in writer and a project with `repo: null`, when they open the project card menu, then it offers "Connect to GitHub". A project with a repo does not offer it.
- F1.2: Given the dialog's Create new tab, then the name defaults to the project's id (already lowercase letters, digits and hyphens) and the repo is private by default, with a public option.
- F1.3: Given a valid name, then the confirm step says, in plain words, that the site will be uploaded to GitHub as `owner/name`, and that if the site deploys from GitHub (as the Astro starter does) this also puts the live site online. Nothing is created until they confirm.
- F1.4: When they confirm, then a repo is created under the signed-in account, `origin` points at it, the local live branch (`main`) is pushed to it, `origin/HEAD` is set to it, the dialog says the site is on GitHub with a link to the repo, and the card shows `owner/name`.
- F1.5: Given the name already exists in the account, when they confirm, then the dialog says the name is taken and goes back to the choose step with the name editable. No repo is created.
- F1.6: Given a writer who is not signed in to GitHub, when they open Connect to GitHub, then the dialog shows the existing GitHub sign-in step first.

### F2: Link an existing repository
`writer → Connect to GitHub → Use existing → picks a repo → confirms → sees it linked (and uploaded if it was empty), or a plain reason it can't be`

- F2.1: The Use existing tab lists only the writer's repos with `canPush` (from `GET /api/github/repos`), with a filter. Picking one goes to the confirm step (as F1.3), which also says that a repo already holding this site's history gets nothing uploaded or overwritten.
- F2.2: Given an empty repo, when they confirm, then it is linked and the live branch is uploaded (as F1.4).
- F2.3: Given a non-empty repo whose default branch shares history with local `main` (one contains the other, or they have a common commit), when they confirm, then it is linked, `origin/HEAD` is set to the repo's default branch (so that branch becomes the live branch, even if it is `master`), nothing is pushed or overwritten, and the dialog says the site is linked and nothing was uploaded.
- F2.4: Given a repo with commits unrelated to the local site (for example only a README), when they confirm, then nothing is linked or pushed, `origin` is as it was before (removed if there was none), its fetched tracking refs are deleted, and the dialog says the repo already has other files and offers Create new instead.
- F2.5: Given a repo the writer can't push to (the dialog never lists one, F2.1), when a direct API call asks to link it, then the request is refused (403 `no_push_access`) and `origin` is unchanged.
- F2.6: Given a project whose `origin` already exists and points anywhere other than the chosen repo (for example a folder opened from disk that uses GitLab), when they confirm, then the request is refused (409 `has_origin`), `origin` is unchanged, and the dialog says the site is already connected elsewhere.

### F3: Retry a failed link or upload
`linking or uploading fails → writer clicks Retry → sees the same repo linked and uploaded, no duplicate created`

- F3.1: Given the create call succeeded and connect failed, then the dialog shows the error, names the created repo, and offers Retry, which never creates a repo again.
- F3.2: Given the link succeeded and the upload failed (network, credentials, or no local `main`), then the dialog shows a plain error and Retry, and the link is kept (owner decision): the card shows `owner/name`.
- F3.3: When they click Retry, then connect runs again for the same `owner/name`: it links if needed and uploads if GitHub still has no live branch. Connecting is idempotent: an `origin` already pointing at that repo is fine, and no repo is created.
- F3.4: Given the dialog was closed after a failed link, when they reopen Connect to GitHub and pick the created repo under Use existing, then it links and uploads (it is empty, F2.2).

### F4: Share or publish a change before the site is on GitHub
`writer clicks Share on a change in a local site → sees the Connect to GitHub dialog, then can share`

- F4.1: Given a project with `repo: null`, when they click Share (`TaskActions`), then the Connect to GitHub dialog opens and no toast error appears.
- F4.2: Given a linked project whose live branch was never uploaded (F3.2, dialog closed), when they click Share (`TaskActions`) or Publish (`TaskActions` status menu) on a change, then the dialog opens at the connect step for that repo, showing the confirm wording (F1.3) and Retry, instead of failing.
- F4.3: Given they finish connecting, then Share is available again and sharing the change is a separate, explicit click. Connecting never pushes a change's branch or opens a PR.

### F5: The assistant points to the app
`writer asks the assistant to put the site on GitHub → assistant tells them to use Connect to GitHub`

- F5.1: The assistant's git guide (`GitGuide`, `wails/assistant/guides.go`) says that when there is no `origin`, the assistant must not create or link a repository (`gh repo create`, `git remote`) and should tell the writer to choose Connect to GitHub on the site's card in the app.
- F5.2: The git shim's refusal for `git push` and `git remote add` (`ConnectMsg`, `gitshim.go:33-38`) says to ask the writer to choose Connect to GitHub on the site's card, instead of running commands in Terminal. Its advice for sharing a change (Share preview) stays. The shim's allow and deny rules don't change.

## Approach

Two daemon calls, so that creating and connecting can fail independently (F3.1), and the dialog runs them in order. Create lives in `github` (it only touches GitHub). Connect lives in `projects` (it changes the project's git remote) and runs git through `projects`' existing `git()` wrapper (`registry.go:876`), so no `platform` API is added. Since `repo` is read from `origin` (#491), Connect writes nothing to `projects.json`. Connect runs, in order:

1. Check `canPush` (else 403) and that `origin` is absent or already this repo (else 409 `has_origin`).
2. Add `origin` if absent, and fetch it.
3. If GitHub has a default branch: refuse unrelated history (409, then put `origin` back as it was and delete the fetched refs), else `git remote set-head origin <default>`. Nothing is pushed.
4. If GitHub has no branches (empty repo): push the local live branch (`main`) with `-u`, then set `origin/HEAD` to it. A failed push keeps `origin` (F3.2).

So Retry is simply Connect again, and there is no separate upload route.

Share and publish keep their current `p.Repo == ""` check and add one local check, with no network call: `refs/remotes/origin/<live>` missing means the site was never uploaded (step 4 pushes with `-u`, so that ref exists exactly when GitHub has the live branch). It is the same `rev-parse --verify --quiet` check `HasEdits` already makes (`wails/changes/changes.go:360`).

Rejected:
- **A separate "Upload site to GitHub" step and route:** replaced by the owner's push-on-connect decision (Open questions); Connect's retry already covers it.
- **Let the assistant add remotes and push** (loosen the git shim): weakens the shim's default-deny boundary, and the writer still has no guided path.
- **One combined create-and-connect call:** a failure after create would leave a repo the UI can't name, so the writer would have to start over (the bug in #489).
- **Merging an unrelated existing repo** (owner decision): more code and surprising. Unrelated repos are refused (F2.4).

Shapes:

```go
// wails/github (NEW) — POST /api/github/repos {name, private} → 201 RepoInfo
// 422 reason "name_taken"; 401 when not signed in.
func (a *Auth) CreateRepo(name string, private bool) (RepoInfo, error) // POST /user/repos, auto_init false

// wails/projects (CHANGED): the GitHub port (http.go:16) gains one line. The server adapter
// (projectsGitHub, adapters.go:181) embeds *github.Auth, which already has CanPush: no adapter code.
CanPush(repo string) (bool, error)

// wails/projects (NEW) — POST /api/projects/{id}/github {repo:"owner/name"} → 200 {project, uploaded}
// Steps 1–4 above. `uploaded` picks the dialog's success text (F1.4 vs F2.3).
// 409 reason "unrelated_history"; 403 reason "no_push_access"; 409 reason "has_origin" when origin
// exists and is not this repo; 500 GIT_ERR reason "push_failed" with the link kept.
// Guarantees: a refused link leaves origin as it was (F2.4, F2.6); connecting the same repo
// again is fine and only uploads if GitHub still lacks the live branch (F3.3).
func (r *Registry) Connect(id, repo string, env []string) (info Info, uploaded bool, err error)

// wails/changes (CHANGED): share/publish return 409 reason "needs_upload"
// when refs/remotes/origin/<live> doesn't exist.
```

```ts
// web/src/modules/projects (NEW): ConnectGithubDialog.vue, exported from projects/index.ts so
// modules/changes can open it: from the project card menu, TaskActions' Share (when
// project.repo is null), and on a "needs_upload" error from Share or Publish.
// web/src/modules/github/store.ts (CHANGED): createRepo(name, isPrivate)
// web/src/modules/projects/store.ts (CHANGED): connectRepo(id, repo)
```

The repo picker reuses `RepoBrowser.vue`'s listing: it gains a `canPush` filter prop and emits `pick(fullName)`, and each parent decides what a pick does (today's clone-and-open moves to its current parent), so cloning and linking share one list.

`ConnectMsg` and `GitGuide` are text changes; their existing tests assert the new wording.

Every new route, and the new `needs_upload` answer on Share and Publish, gets an HTTP contract test in its module's `*_test.go` and a row in `docs/conventions/testing.md`'s Route contracts table. Playwright specs cover F1, F2.4 and F3.2 in `e2e/specs/projects/`, and F4 in `e2e/specs/changes/`, against the e2e GitHub stub (which gains `POST /user/repos`) and its bare remote (`e2e/fixtures/bareRemote`). `wails/gitshim/` (a security path) and any wire type added to `web/src/core/types.ts` are shared seams, so those PRs are flagged for Platform review ([ownership.md](../conventions/ownership.md) § Shared seams).

## Out of scope

- Creating repos under an organisation (owner decision). Org repos can still be linked through Use existing.
- Changing or removing a project's repo once linked.
- Combining an unrelated existing repo with the site (owner decision: refused, F2.4).
- Choosing which branch to upload. A folder opened from disk with no local `main` fails the upload with a plain error (F3.2).
- Stopping Create new before it creates a repo for a project whose `origin` isn't GitHub. F2.6 keeps that `origin` safe; the created repo stays and is named, as F3.1.
- Listing more than the first 100 repos (`/user/repos` reads one page today). It's a known limit of the existing picker, not changed here.
- Setting up deployment (Cloudflare and so on) for the new repo.

## Open questions

- None. Decided:
  - 2026-12-20, after approval: F4.2, Terms and Problem named `SharePreviewButton` for Publish, but that component isn't mounted in the app (only the unused `ChangePanel` imports it). Publish is in `TaskActions`' status menu (`usePublish.ts`), so the references now point there. Same behaviour; the owner confirmed it at the plan gate (2026-12-20).
  - 2026-12-20 Q: Upload on connect? → A: **Push on connect.** Creating or picking a repo links it and uploads the live branch in one step, after a confirm that says plainly the site goes to GitHub and may go live. This replaces the 2026-12-19 answer ("an explicit Upload site to GitHub step; nothing is pushed on connect").
  - 2026-12-20 Q: Where is Connect to GitHub offered, and which choices? → A: On the project card menu when `repo` is null; both pick existing and create new (confirmed again).
  - 2026-12-19 Q: Existing repo with unrelated history? → A: Link only if empty or related; otherwise explain and offer Create new.
  - 2026-12-19 Q: Where can a repo be created? → A: The signed-in personal account, private by default.
  - 2026-12-19 Q: New assistant abilities? → A: None. The assistant points the writer to Connect to GitHub.
- Assumed (say if wrong): the confirm step's "this may also publish the live site" line is shown for every site, rather than detecting a deploy workflow, so no new check or route is needed.

## Release notes

Put a local site on GitHub from the app: Connect to GitHub creates a new repository or links one you already have, and uploads your site in the same step.
