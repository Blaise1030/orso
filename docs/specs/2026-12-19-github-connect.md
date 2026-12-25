# Connect a local site to GitHub

- Status: approved (2026-12-20). F1 is being replaced by [Orso creates the GitHub repository](2026-12-25-create-github-repo.md) (draft)
- Tracker: #489
- Areas: `wails/github`, `wails/projects`, `wails/changes`, `wails/gitshim`, `wails/assistant` (guide text), `web/src/modules/projects`, `web/src/modules/github`, `web/src/modules/changes`, `e2e/specs/projects/`, `e2e/specs/changes/`, `e2e/fixtures/githubStub.ts`
- Cost: unknown · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-19, revised 2026-12-20 (twice: the second time for Create on GitHub, see Open questions)

## Problem

A site made from a starter template is a local git repo with no `origin`: create runs `git init -b main` and adds no remote (`wails/projects/registry.go:800`). Since #491, a project's `repo` (`owner/name`) is read from its `origin` URL every time (`wails/projects/origin.go:17`, `registry.go:371`); it is no longer stored. So a site is connected exactly when its `origin` points at GitHub, but no route and no button in the app adds one. Once a writer has a local site, they can't share or publish it:

- **Share** on a change returns 400 "this project has no GitHub remote — open a repository first" (`noRemote`, `wails/changes/http.go:531`), shown as a toast with no next step. Publish is hidden while `repo` is null (`usePublish.ts:16-18`).
- **Asking the assistant** fails partway. `gh repo create --source --push` creates the GitHub repo, then its `git remote add` is refused by the assistant's git shim (`wails/gitshim/gitshim.go`: `remote` is list-only, `push` denied). The writer is left with an empty GitHub repo and a local site, as reported in #489. Since #519 the refusal (`ConnectMsg`, `gitshim.go:33-38`) tells the assistant to ask the writer to open Terminal and run `git remote add` and `git push` themselves, which a non-technical writer can't be expected to do.
- The "Connect GitHub" button that does exist (`TaskActions.vue:283`) only opens sign-in.

Facts to build on: since the GitHub App sign-in (`docs/specs/2026-12-20-github-app-signin.md`, #541, #546) orso signs in with its own GitHub App, which has no Administration permission (Contents, Pull requests, Issues read and write; Checks, Deployments read). GitHub's `POST /user/repos` needs Administration (or Repository creation) write for a GitHub App token ([GitHub: permissions required for GitHub Apps](https://docs.github.com/en/rest/authentication/permissions-required-for-github-apps)), so orso can't create a repository, and a new repository is only in orso's list once the writer gives orso's app access to it (`GET /user/installations/{id}/repositories`, App spec F1.3). `apiJSON` handles GitHub API calls, `GitEnv()` (`github.go:411`) gives push credentials, `CanPush(repo)` (`github.go:752`) already exists (the review module uses it), and `GET /api/github/repos` lists repos as `RepoInfo` with `canPush` (`github.go:113`). A remote added by any route shows up on the next project list read (F1.3 of `docs/specs/2026-12-19-git-native-state.md`).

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

The **Connect to GitHub dialog** has three steps: *choose* (pick a repo from the list, with a link to create one on GitHub first), *confirm*, then *connect*, which links the repo and uploads the site in one go. If connecting fails, the connect step shows the error, names the repo, and offers **Retry**, which runs connect again for that repo (F3). Every flow below uses the dialog.

### F1: Create a new repository on GitHub
`writer opens a local site's card menu → Connect to GitHub → Create on GitHub → makes the repo on github.com and gives orso access → back in orso, picks it in the list → confirms → sees the site on GitHub and the repo named on the card`

Orso doesn't create the repository: GitHub's own new-repository page does (owner decision 2026-12-20, Open questions).

- F1.1: Given a signed-in writer and a project with `repo: null`, when they open the project card menu, then it offers "Connect to GitHub". A project with a repo does not offer it.
- F1.2: Given the dialog's choose step, then a **Create on GitHub** link opens `https://github.com/new?name=<project id>&owner=@me&visibility=private` in the browser. These are GitHub's documented query parameters for the new-repository form ([GitHub: creating a new repository from a URL query](https://docs.github.com/en/repositories/creating-and-managing-repositories/creating-a-new-repository#creating-a-new-repository-from-a-url-query)); the writer can change the name, owner and visibility on GitHub's form. Orso makes no GitHub call to create a repository.
- F1.3: Next to that link, the dialog says in plain words: leave the new repository empty (don't add a README), give orso access to it, then pick it in the list below. The "give orso access" step is the list's existing **Choose repositories on GitHub** / **Manage repository access** link (App spec F1.4, F1.5); with no app slug there is no link (App spec F1.6), and a custom OAuth app or `gh` sign-in lists the new repo without it.
- F1.4: Given the writer created the repo and gave orso access, when they come back to orso, then the list reloads on window focus (App spec F1.7) and shows the new repo. Picking it and confirming links it and uploads the site as F2.2: `origin` points at it, the local live branch (`main`) is pushed to it, `origin/HEAD` is set to it, the dialog says the site is on GitHub with a link to the repo, and the card shows `owner/name`.
- F1.5: (Removed 2026-12-20: GitHub's own form says when a name is taken.)
- F1.6: Given a writer who is not signed in to GitHub, when they open Connect to GitHub, then the dialog shows the existing GitHub sign-in step first.

### F2: Link an existing repository
`writer → Connect to GitHub → Use existing → picks a repo → confirms → sees it linked (and uploaded if it was empty), or a plain reason it can't be`

- F2.1: The choose step lists only the writer's repos with `canPush` (from `GET /api/github/repos`, which under orso's app is the repos the app can reach), with a filter. Picking one goes to the confirm step. It says, in plain words, that the site will be uploaded to GitHub as `owner/name`, that if the site deploys from GitHub (as the Astro starter does) this also puts the live site online, and that a repo already holding this site's history gets nothing uploaded or overwritten. Nothing is linked or uploaded until they confirm.
- F2.2: Given an empty repo, when they confirm, then it is linked and the live branch is uploaded (as F1.4).
- F2.3: Given a non-empty repo whose default branch shares history with local `main` (one contains the other, or they have a common commit), when they confirm, then it is linked, `origin/HEAD` is set to the repo's default branch (so that branch becomes the live branch, even if it is `master`), nothing is pushed or overwritten, and the dialog says the site is linked and nothing was uploaded.
- F2.4: Given a repo with commits unrelated to the local site (for example only a README), when they confirm, then nothing is linked or pushed, `origin` is as it was before (removed if there was none), its fetched tracking refs are deleted, and the dialog says the repo already has other files and offers to go back and create a new one on GitHub instead.
- F2.5: Given a repo the writer can't push to (the dialog never lists one, F2.1), when a direct API call asks to link it, then the request is refused (403 `no_push_access`) and `origin` is unchanged.
- F2.6: Given a project whose `origin` already exists and points anywhere other than the chosen repo (for example a folder opened from disk that uses GitLab), when they confirm, then the request is refused (409 `has_origin`), `origin` is unchanged, and the dialog says the site is already connected elsewhere.

### F3: Retry a failed link or upload
`linking or uploading fails → writer clicks Retry → sees the same repo linked and uploaded, no duplicate created`

- F3.1: (Removed 2026-12-20: orso no longer creates repositories, so there is no create call that can succeed before connect fails. F3.2 covers a failed connect.)
- F3.2: Given the link succeeded and the upload failed (network, credentials, or no local `main`), then the dialog shows a plain error and Retry, and the link is kept (owner decision): the card shows `owner/name`.
- F3.3: When they click Retry, then connect runs again for the same `owner/name`: it links if needed and uploads if GitHub still has no live branch. Connecting is idempotent: an `origin` already pointing at that repo is fine.
- F3.4: Given the dialog was closed after a failed link, when they reopen Connect to GitHub and pick the same repo, then it links and uploads (it is still empty, F2.2).

### F4: Share or publish a change before the site is on GitHub
`writer clicks Share on a change in a local site → sees the Connect to GitHub dialog, then can share`

- F4.1: Given a project with `repo: null`, when they click Share (`TaskActions`), then the Connect to GitHub dialog opens and no toast error appears.
- F4.2: Given a linked project whose live branch was never uploaded (F3.2, dialog closed), when they click Share (`TaskActions`) or Publish (`TaskActions` status menu) on a change, then the dialog opens at the connect step for that repo, showing the confirm wording (F2.1) and Retry, instead of failing.
- F4.3: Given they finish connecting, then Share is available again and sharing the change is a separate, explicit click. Connecting never pushes a change's branch or opens a PR.

### F5: The assistant points to the app
`writer asks the assistant to put the site on GitHub → assistant tells them to use Connect to GitHub`

- F5.1: The assistant's git guide (`GitGuide`, `wails/assistant/guides.go`) says that when there is no `origin`, the assistant must not create or link a repository (`gh repo create`, `git remote`) and should tell the writer to choose Connect to GitHub on the site's card in the app.
- F5.2: The git shim's refusal for `git push` and `git remote add` (`ConnectMsg`, `gitshim.go:33-38`) says to ask the writer to choose Connect to GitHub on the site's card, instead of running commands in Terminal. Its advice for sharing a change (Share preview) stays. The shim's allow and deny rules don't change.

## Approach

One daemon call, Connect. Creating a repository happens on github.com (F1.2), so orso has no create route. Connect lives in `projects` (it changes the project's git remote) and runs git through `projects`' existing `git()` wrapper (`registry.go:876`), so no `platform` API is added. Since `repo` is read from `origin` (#491), Connect writes nothing to `projects.json`. Connect runs, in order:

1. Check `canPush` (else 403) and that `origin` is absent or already this repo (else 409 `has_origin`).
2. Add `origin` if absent, and fetch it.
3. If GitHub has a default branch: refuse unrelated history (409, then put `origin` back as it was and delete the fetched refs), else `git remote set-head origin <default>`. Nothing is pushed.
4. If GitHub has no branches (empty repo): push the local live branch (`main`) with `-u`, then set `origin/HEAD` to it. A failed push keeps `origin` (F3.2).

So Retry is simply Connect again, and there is no separate upload route.

Share and publish keep their current `p.Repo == ""` check and add one local check, with no network call: `refs/remotes/origin/<live>` missing means the site was never uploaded (step 4 pushes with `-u`, so that ref exists exactly when GitHub has the live branch). It is the same `rev-parse --verify --quiet` check `HasEdits` already makes (`wails/changes/changes.go:360`).

Rejected:
- **Create the repository through the API (`POST /user/repos`), as first built in #530:** orso's GitHub App has no Administration permission, so GitHub refuses it, and a created repository wouldn't be in the app's installation anyway. Adding Administration write to the app would let orso delete and reconfigure every repository it can reach, which is what the App sign-in was meant to stop (owner decision 2026-12-20).
- **Keep the API create for custom OAuth apps only:** the dialog would need to know what kind of token is signed in (a new status field), and two create flows would need their own tests and help text, including a name-taken state (old F1.5). One path is less code, and a custom OAuth app lists the new repository without any access step (F1.3).
- **A separate "Upload site to GitHub" step and route:** replaced by the owner's push-on-connect decision (Open questions); Connect's retry already covers it.
- **Let the assistant add remotes and push** (loosen the git shim): weakens the shim's default-deny boundary, and the writer still has no guided path.
- **Merging an unrelated existing repo** (owner decision): more code and surprising. Unrelated repos are refused (F2.4).

Shapes:

```go
// wails/github (REMOVED 2026-12-20): POST /api/github/repos and Auth.CreateRepo, added in #530.

// wails/projects (CHANGED): the GitHub port (http.go:16) gains one line. The server adapter
// (projectsGitHub, adapters.go:181) embeds *github.Auth, which already has CanPush: no adapter code.
CanPush(repo string) (bool, error)

// wails/projects (NEW) — POST /api/projects/{id}/github {repo:"owner/name"} → 200 {project, uploaded}
// Steps 1–4 above. `uploaded` picks the dialog's success text (F2.2 vs F2.3).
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
// web/src/modules/projects/store.ts (CHANGED): connectRepo(id, repo)
```

The repo picker reuses `RepoBrowser.vue`'s listing: it gains a `canPush` filter prop and emits `pick(fullName)`, and each parent decides what a pick does (today's clone-and-open moves to its current parent), so cloning and linking share one list.

`ConnectMsg` and `GitGuide` are text changes; their existing tests assert the new wording.

Every new route, and the new `needs_upload` answer on Share and Publish, gets an HTTP contract test in its module's `*_test.go` and a row in `docs/conventions/testing.md`'s Route contracts table. Playwright specs cover F1, F2 and F3.2 in `e2e/specs/projects/`, and F4 in `e2e/specs/changes/`, against the e2e GitHub stub and its bare remote (`e2e/fixtures/bareRemote`). A test stands in for the writer creating the repo on github.com by adding it to the stub directly. `wails/gitshim/` (a security path) and any wire type added to `web/src/core/types.ts` are shared seams, so those PRs are flagged for Platform review ([ownership.md](../conventions/ownership.md) § Shared seams).

## Out of scope

- Creating repos from inside orso (owner decision 2026-12-20: Create on GitHub). GitHub's form also covers organisations (`owner` can be changed there).
- Changing or removing a project's repo once linked.
- Combining an unrelated existing repo with the site (owner decision: refused, F2.4).
- Choosing which branch to upload. A folder opened from disk with no local `main` fails the upload with a plain error (F3.2).
- Listing more than the first 100 repos for a custom OAuth app or `gh` sign-in (`/user/repos` reads one page). It's a known limit of the existing picker, not changed here.
- Setting up deployment (Cloudflare and so on) for the new repo.

## Open questions

- None. Decided:
  - 2026-12-20 Q (after the GitHub App sign-in shipped): How does Create new work now that orso's app can't create repositories? → A: **Create on GitHub.** "Create on GitHub" opens github.com/new with the name and private visibility filled in; the writer creates the repo there, gives orso's app access with the existing Choose repositories link, then picks it in the list. No new app permissions. Push on connect, the confirm wording and the rest of the spec stand. Custom OAuth apps use the same path (one path for all, see Rejected). This replaces F1.2–F1.5 and F3.1 as first written, and the create route built in #530 is removed.
  - 2026-12-20, after approval: F4.2, Terms and Problem named `SharePreviewButton` for Publish, but that component isn't mounted in the app (only the unused `ChangePanel` imports it). Publish is in `TaskActions`' status menu (`usePublish.ts`), so the references now point there. Same behaviour; the owner confirmed it at the plan gate (2026-12-20).
  - 2026-12-20 Q: Upload on connect? → A: **Push on connect.** Creating or picking a repo links it and uploads the live branch in one step, after a confirm that says plainly the site goes to GitHub and may go live. This replaces the 2026-12-19 answer ("an explicit Upload site to GitHub step; nothing is pushed on connect").
  - 2026-12-20 Q: Where is Connect to GitHub offered, and which choices? → A: On the project card menu when `repo` is null; both pick existing and create new (confirmed again).
  - 2026-12-19 Q: Existing repo with unrelated history? → A: Link only if empty or related; otherwise explain and offer Create new.
  - 2026-12-19 Q: Where can a repo be created? → A: The signed-in personal account, private by default. (Since 2026-12-20 that is only the prefill on GitHub's form; the writer can change it there.)
  - 2026-12-19 Q: New assistant abilities? → A: None. The assistant points the writer to Connect to GitHub.
- Assumed (say if wrong): the confirm step's "this may also publish the live site" line is shown for every site, rather than detecting a deploy workflow, so no new check or route is needed.

## Release notes

Put a local site on GitHub from the app: Connect to GitHub links a repository you already have, or helps you make a new one on GitHub, and uploads your site in the same step when the repository is empty.
