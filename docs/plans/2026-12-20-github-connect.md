# Connect a local site to GitHub: slice plan

- Status: approved (2026-12-20). The owner approved: (1) the post-approval spec correction that Publish lives in `TaskActions`' status menu (`usePublish.ts`), not `SharePreviewButton`; (2) `RepoBrowser` keeps clone-and-open by default and only emits `pick` when the new `canPush` prop is on, so `SetupCheck.vue` is unchanged; (3) deployment is merge only
- Spec: docs/specs/2026-12-19-github-connect.md
- Parent: #489
- Cost: unknown · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-20
- Revised 2026-12-20 for the owner's **Create on GitHub** decision (spec § Open questions): orso's GitHub App can't create repositories, so S1's create path (merged in #530) is replaced by a link to github.com/new, and that replacement ships with S2. S3 (name taken) is dropped: GitHub's own form handles names. S4 loses F3.1. S5 and S6 are unchanged apart from their tests no longer creating a repo in orso.

```mermaid
graph LR
  S1[S1 create a repo and upload the site, merged] --> S2[S2 link an existing repo, and Create on GitHub]
  S1 --> S4[S4 retry a failed link or upload]
  S4 --> S5[S5 Share or Publish before the site is on GitHub]
  S1 --> S6[S6 assistant points to Connect to GitHub]
```

S1 is the walking skeleton and has merged (#530). S2, S4 and S6 run in parallel on `main`. S5 waits for S4: it opens the dialog at S4's Retry step. There is no integration branch: each slice is based on `main`, branch `feat/github-connect-<issue>-<short>`.

S2 and S4 both edit `ConnectGithubDialog.vue` and `docs/conventions/testing.md`, so the later merge rebases. S4 adds one state to the dialog, so the conflicts are small.

How Connect tells an empty repo from a non-empty one (S1, S2, S4): from the refs fetched in step 2 (no `refs/remotes/origin/*` means empty), never from the API's `default_branch`, which GitHub reports even for an empty repo.

Every slice that changes what the writer sees runs `finding-help-docs-drift` and updates the help articles it flags ([ownership.md](../conventions/ownership.md) § definition of done). Known now: `site/src/content/helpDocs/en/create-your-first-site.md` ("Where your project lives" tells writers to run `git remote add` and push).

## Slice 1: Writer creates a new GitHub repo for a local site and sees it uploaded

- Tracker: #524 (merged as #530, 2026-12-20). Its create path (`POST /api/github/repos`, `Auth.CreateRepo`, the name field and Private checkbox) is replaced in S2 by Create on GitHub. F1.1, F1.6, F2.5, F2.6 and the Connect route stand as built. The criteria below are as first written.
- Depends on: none
- Flow: signed-in writer opens a local site's card menu → Connect to GitHub → Create new → confirms → sees "your site is on GitHub" with a link, and the card shows `owner/name`
- Acceptance criteria:
  - F1.1: Given a signed-in writer and a project with `repo: null`, when they open the project card menu, then it offers "Connect to GitHub". A project with a repo does not offer it.
  - F1.2: Given the dialog's Create new tab, then the name defaults to the project's id (already lowercase letters, digits and hyphens) and the repo is private by default, with a public option.
  - F1.3: Given a valid name, then the confirm step says, in plain words, that the site will be uploaded to GitHub as `owner/name`, and that if the site deploys from GitHub (as the Astro starter does) this also puts the live site online. Nothing is created until they confirm.
  - F1.4: When they confirm, then a repo is created under the signed-in account, `origin` points at it, the local live branch (`main`) is pushed to it, `origin/HEAD` is set to it, the dialog says the site is on GitHub with a link to the repo, and the card shows `owner/name`.
  - F1.6: Given a writer who is not signed in to GitHub, when they open Connect to GitHub, then the dialog shows the existing GitHub sign-in step first.
  - F2.5: Given a repo the writer can't push to (the dialog never lists one, F2.1), when a direct API call asks to link it, then the request is refused (403 `no_push_access`) and `origin` is unchanged.
  - F2.6: Given a project whose `origin` already exists and points anywhere other than the chosen repo (for example a folder opened from disk that uses GitLab), when they confirm, then the request is refused (409 `has_origin`), `origin` is unchanged, and the dialog says the site is already connected elsewhere.
- End-to-end test: `e2e/specs/projects/connect-github-create.spec.ts`: sign in through the stub → create a site from the Astro template → card shows no repo → card menu → Connect to GitHub → Create new shows the project id and Private checked → Continue → confirm text names `owner/<id>` and says the live site may go online → Confirm → dialog says it's on GitHub with a link → card shows `owner/<id>` → the stub's bare remote has `main` at the site's local `main` tip. Second test: signed out → Connect to GitHub shows the sign-in step (F1.6).
- Unit tests: F1.1 (`actionsFor` with and without `repo`), F1.2 (dialog defaults), F1.3 (confirm text; no store call before Confirm), F1.4 (Go: `CreateRepo` posts `/user/repos` with `auto_init: false`; `Connect` on an empty bare remote adds `origin`, pushes `main` with `-u`, sets `origin/HEAD`, returns `uploaded: true`; HTTP contract for both routes), F1.6 (dialog shows sign-in when signed out), F2.5 (`CanPush` false → 403 `no_push_access`, `origin` absent after), F2.6 (GitLab `origin` → 409 `has_origin`, `origin` URL unchanged; same repo already as `origin` passes this check).
- Touches: `wails/github/github.go`, `wails/github/http.go`, `wails/projects/http.go` (the `GitHub` port gains `CanPush`), `wails/projects/registry.go` (or a new `connect.go` in the package), `web/src/modules/projects/` (`ConnectGithubDialog.vue`, `ProjectsGrid.vue`, `store.ts`, `index.ts`), `web/src/modules/github/store.ts`, `web/src/core/types.ts` (the connect response), `e2e/fixtures/githubStub.ts` (`POST /user/repos` makes a bare remote; `GET /repos/{o}/{r}` answers for it), `docs/conventions/testing.md` (Route contracts rows), `site/src/content/helpDocs/en/create-your-first-site.md`
- Builds: `Auth.CreateRepo` and `POST /api/github/repos`; `CanPush` on the projects port; `Registry.Connect` steps 1, 2 and 4 (empty repo) and `POST /api/projects/{id}/github`, with fetch and push under `cloneTimeout`, and `origin` kept when the push fails (S4 only adds the reason and Retry); `ConnectGithubDialog.vue` (choose with the Create new tab, confirm, connect; Confirm disabled while a request runs, so a double click can't start two Connects); `createRepo` and `connectRepo` in the stores.
- Owner: Sites & onboarding (with Review & collaboration for `wails/github`, `web/src/modules/github`)  ·  Shared seams: `web/src/core/types.ts` (Platform review). Also Platform-owned, not a listed seam: `e2e/fixtures/githubStub.ts`
- Not in this slice: the Use existing tab and step 3 (non-empty repos, S2); name taken (S3); error state and Retry (S4); Share and Publish (S5); assistant text (S6). Until S4, a failed connect shows the error as a toast.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 2: Writer links a repo they already have, or creates one on GitHub

- Tracker: #525
- Depends on: S1
- Flow: writer → Connect to GitHub → filters and picks a repo (or follows Create on GitHub, makes the repo on github.com, gives orso access and comes back to pick it) → confirms → sees it linked (and uploaded if it was empty), or a plain reason it can't be with Create on GitHub offered
- Acceptance criteria:
  - F1.2: Given the dialog's choose step, then a **Create on GitHub** link opens `https://github.com/new?name=<project id>&owner=@me&visibility=private` in the browser. These are GitHub's documented query parameters for the new-repository form; the writer can change the name, owner and visibility on GitHub's form. Orso makes no GitHub call to create a repository.
  - F1.3: Next to that link, the dialog says in plain words: leave the new repository empty (don't add a README), give orso access to it, then pick it in the list below. The "give orso access" step is the list's existing **Choose repositories on GitHub** / **Manage repository access** link (App spec F1.4, F1.5); with no app slug there is no link (App spec F1.6), and a custom OAuth app or `gh` sign-in lists the new repo without it.
  - F1.4: Given the writer created the repo and gave orso access, when they come back to orso, then the list reloads on window focus (App spec F1.7) and shows the new repo. Picking it and confirming links it and uploads the site as F2.2: `origin` points at it, the local live branch (`main`) is pushed to it, `origin/HEAD` is set to it, the dialog says the site is on GitHub with a link to the repo, and the card shows `owner/name`.
  - F2.1: The choose step lists only the writer's repos with `canPush` (from `GET /api/github/repos`, which under orso's app is the repos the app can reach), with a filter. Picking one goes to the confirm step. It says, in plain words, that the site will be uploaded to GitHub as `owner/name`, that if the site deploys from GitHub (as the Astro starter does) this also puts the live site online, and that a repo already holding this site's history gets nothing uploaded or overwritten. Nothing is linked or uploaded until they confirm.
  - F2.2: Given an empty repo, when they confirm, then it is linked and the live branch is uploaded (as F1.4).
  - F2.3: Given a non-empty repo whose default branch shares history with local `main` (one contains the other, or they have a common commit), when they confirm, then it is linked, `origin/HEAD` is set to the repo's default branch (so that branch becomes the live branch, even if it is `master`), nothing is pushed or overwritten, and the dialog says the site is linked and nothing was uploaded.
  - F2.4: Given a repo with commits unrelated to the local site (for example only a README), when they confirm, then nothing is linked or pushed, `origin` is as it was before (removed if there was none), its fetched tracking refs are deleted, and the dialog says the repo already has other files and offers to go back and create a new one on GitHub instead.
  - F3.4: Given the dialog was closed after a failed link, when they reopen Connect to GitHub and pick the same repo, then it links and uploads (it is still empty, F2.2).
- End-to-end test: `e2e/specs/projects/connect-github-existing.spec.ts`: the stub lists three repos (empty and pushable, README-only and pushable, not pushable) → the choose step shows only the two pushable ones, and the filter narrows them; Create on GitHub links to `github.com/new` with the project id and private → pick the README-only repo → Confirm → "already has other files", card unchanged, no `origin` in the site → back → pick the empty repo → Confirm → linked and uploaded, card shows its name, the bare remote's `main` is the site's. `connect-github-create.spec.ts` changes to the Create on GitHub flow: the dialog opens with an empty list → the test adds the new repo to the stub (standing in for github.com) → the window regains focus → the repo is listed → pick → Confirm → uploaded. Its sign-in test stays.
- Unit tests: F1.2 (dialog: the link's URL; no `createRepo` in the GitHub store), F1.3 (the steps text is shown with the list), F2.1 (`RepoBrowser` with the `canPush` prop lists only pushable repos and emits `pick(fullName)`; without the prop it still clones and opens; confirm text; no store call before Confirm), F2.2 and F1.4 (Go: `Connect` on an empty remote pushes, as built in S1), F2.3 (remote default `master` that contains local `main`: linked, `origin/HEAD` → `master`, remote unchanged, `uploaded: false`; same for a common-ancestor case), F2.4 (README-only remote: 409 `unrelated_history`, no `origin`, no `refs/remotes/origin/*`; the dialog's message), F3.4 (`Connect` on an empty repo with no `origin` links and uploads).
- Touches: `wails/projects/connect.go` (step 3), `wails/github/` (remove `CreateRepo` and `POST /api/github/repos` with their tests), `web/src/core/api.ts` (remove `githubCreateRepo`), `web/src/modules/github/store.ts` (remove `createRepo`), `web/src/modules/projects/` (`RepoBrowser.vue`, `ConnectGithubDialog.vue`), `e2e/fixtures/githubStub.ts` (drop `POST /user/repos`; repo list and permissions set per test), `e2e/specs/projects/connect-github-create.spec.ts`, `docs/conventions/testing.md` (remove the create row; new reasons on the connect row), `site/src/content/helpDocs/en/create-your-first-site.md`, `.github/release-notes.md` (the spec's release note)
- Builds: `Connect` step 3 (related: `set-head`, no push; unrelated: 409, restore `origin`, delete fetched refs); `RepoBrowser`'s `canPush` prop: with it, a pick emits `pick(fullName)`; without it, today's clone-and-open stays inside `RepoBrowser`, so neither current parent (`ProjectsGrid.vue`, `web/src/app/SetupCheck.vue`) changes; the dialog's choose step (the list, and the Create on GitHub link with its steps, replacing the name field and Private checkbox); removing the create route.
- Owner: Sites & onboarding (with Review & collaboration for `wails/github`, `web/src/modules/github`)  ·  Shared seams: `web/src/core/api.ts` (Platform review). Platform-owned, not a listed seam: `e2e/fixtures/githubStub.ts`, `.github/release-notes.md`
- Not in this slice: Retry (S4).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 3: Writer picks a name that's already taken

- Dropped 2026-12-20: with Create on GitHub, GitHub's own form says when a name is taken, and orso has no create call to fail. #526 is closed. Kept below as first written.
- Tracker: #526
- Depends on: S1
- Flow: writer → Create new with a name that exists in their account → Confirm → sees "that name is taken" and edits the name
- Acceptance criteria:
  - F1.5: Given the name already exists in the account, when they confirm, then the dialog says the name is taken and goes back to the choose step with the name editable. No repo is created.
- End-to-end test: `e2e/specs/projects/connect-github-create.spec.ts` (added test): the stub already has `owner/<id>` → Create new → Confirm → "name is taken", back on choose with the name field focused → rename → Confirm → uploaded.
- Unit tests: F1.5 (Go: GitHub's 422 "name already exists" → 422 reason `name_taken`, HTTP contract; web: the dialog returns to choose, keeps the name, no `connectRepo` call).
- Touches: `wails/github/`, `web/src/modules/projects/ConnectGithubDialog.vue`, `e2e/fixtures/githubStub.ts` (422 on an existing name), `docs/conventions/testing.md`
- Builds: the `name_taken` reason on `POST /api/github/repos`.
- Owner: Sites & onboarding (with Review & collaboration for `wails/github`)  ·  Shared seams: none listed. Platform-owned, not a listed seam: `e2e/fixtures/githubStub.ts`
- Not in this slice: other create failures (they show as an error, as in S1).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 4: Writer retries a failed link or upload

- Tracker: #527
- Depends on: S1
- Flow: the upload fails after the repo was picked → writer sees a plain error naming the repo, with Retry → clicks Retry → sees the same repo linked and uploaded
- Acceptance criteria:
  - F3.2: Given the link succeeded and the upload failed (network, credentials, or no local `main`), then the dialog shows a plain error and Retry, and the link is kept (owner decision): the card shows `owner/name`.
  - F3.3: When they click Retry, then connect runs again for the same `owner/name`: it links if needed and uploads if GitHub still has no live branch. Connecting is idempotent: an `origin` already pointing at that repo is fine.
- End-to-end test: `e2e/specs/projects/connect-github-retry.spec.ts`: the stub lists an empty repo whose bare remote rejects the push (its `objects/` made read-only; a `pre-receive` hook won't run, because orso's git passes `-c core.hooksPath=/dev/null` and local receive-pack inherits it) → pick it → Confirm → plain error naming `owner/<id>`, Retry shown, card shows `owner/<id>` → make `objects/` writable again → Retry → uploaded.
- Unit tests: F3.2 (web: a failed connect names the repo; Retry calls `connectRepo` again for it), F3.2 (Go: push rejected → 500 `GIT_ERR` reason `push_failed`, `origin` kept; no local `main` → same), F3.3 (Go: `Connect` twice on the same repo: second run doesn't fail on `origin`, uploads only when the remote has no live branch, `uploaded` false when it already has it).
- Touches: `wails/projects/` (push failure keeps `origin`, reason `push_failed`), `web/src/modules/projects/ConnectGithubDialog.vue` (error state and Retry; replaces S1's inline error), the help article S1 changed if it mentions a failed upload, `e2e/fixtures/bareRemote.ts` (a way to make the push fail), `docs/conventions/testing.md`
- Builds: the `push_failed` reason; the dialog's connect error state with Retry (disabled while a request runs).
- Owner: Sites & onboarding  ·  Shared seams: none listed. Platform-owned, not a listed seam: `e2e/fixtures/bareRemote.ts`
- Not in this slice: opening the dialog from Share or Publish (S5).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 5: Writer clicks Share or Publish before the site is on GitHub

- Tracker: #528
- Depends on: S4 (which includes S1)
- Flow: writer clicks Share on a change in a local site → sees the Connect to GitHub dialog instead of an error → connects → clicks Share → the change is shared
- Acceptance criteria:
  - F4.1: Given a project with `repo: null`, when they click Share (`TaskActions`), then the Connect to GitHub dialog opens and no toast error appears.
  - F4.2: Given a linked project whose live branch was never uploaded (F3.2, dialog closed), when they click Share (`TaskActions`) or Publish (`TaskActions` status menu) on a change, then the dialog opens at the connect step for that repo, showing the confirm wording (F1.3) and Retry, instead of failing.
  - F4.3: Given they finish connecting, then Share is available again and sharing the change is a separate, explicit click. Connecting never pushes a change's branch or opens a PR.
- End-to-end test: `e2e/specs/changes/share-before-connect.spec.ts`: local site, the stub lists an empty repo → new change with an edit → Share → Connect to GitHub dialog, no toast → pick the empty repo → Confirm → the change's branch is not on the remote and no PR exists → Share → draft PR opened. Second test: site linked but the push failed (S4's read-only `objects/`), dialog closed → Share → dialog at the connect step with Retry → make it writable → Retry → Share works.
- Unit tests: F4.1 (TaskActions with `repo: null`: Share opens the dialog, no `share` call, no toast), F4.2 (Go: share and publish return 409 reason `needs_upload` when `refs/remotes/origin/<live>` is missing, HTTP contract; web: that error opens the dialog at connect for `project.repo`, from Share and from Publish), F4.3 (after connect, no `share` call and no PR request until Share is clicked).
- Touches: `wails/changes/http.go`, `wails/changes/*_test.go`, `web/src/modules/changes/` (`TaskActions.vue`, `usePublish.ts`, `store.ts`), `web/src/modules/projects/ConnectGithubDialog.vue` (the open-at-connect prop), `web/src/core/types.ts` (if the error reason is typed there), `docs/conventions/testing.md`, `e2e/specs/changes/`, help articles on sharing and publishing if `finding-help-docs-drift` flags them
- Builds: the `needs_upload` answer on share and publish; a dialog prop to open at the connect step for a given `owner/name`; opening `ConnectGithubDialog` (from `@/modules/projects`) from Share and Publish.
- Owner: Tasks & publishing  ·  Shared seams: `web/src/core/types.ts` if touched (Platform review)
- Not in this slice: nothing left in the spec.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 6: Writer asks the assistant to put the site on GitHub and is pointed to the app

- Tracker: #529
- Depends on: S1 (so `main` never tells writers about a button that doesn't exist yet; it can be written in parallel and merged after S1)
- Flow: writer asks the assistant to put the site on GitHub → the assistant tells them to choose Connect to GitHub on the site's card
- Acceptance criteria:
  - F5.1: The assistant's git guide (`GitGuide`, `wails/assistant/guides.go`) says that when there is no `origin`, the assistant must not create or link a repository (`gh repo create`, `git remote`) and should tell the writer to choose Connect to GitHub on the site's card in the app.
  - F5.2: The git shim's refusal for `git push` and `git remote add` (`ConnectMsg`, `gitshim.go:33-38`) says to ask the writer to choose Connect to GitHub on the site's card, instead of running commands in Terminal. Its advice for sharing a change (Share preview) stays. The shim's allow and deny rules don't change.
- End-to-end test: none. Both are text changes the spec tests by wording (§ Approach). `gitshim_test.go` already runs the real refusal for `push` and `remote add`, and its allow and deny cases are left as they are, which proves F5.2's last sentence.
- Unit tests: F5.1 (`providers_test.go`: `GitGuide` names Connect to GitHub and forbids `gh repo create` and `git remote` with no `origin`), F5.2 (`gitshim_test.go`: `ConnectMsg` names Connect to GitHub, keeps the Share preview advice, no longer says Terminal; the existing allow and deny table is unchanged).
- Touches: `wails/assistant/guides.go`, `wails/assistant/providers_test.go`, `wails/gitshim/gitshim.go`, `wails/gitshim/gitshim_test.go`
- Builds: new `GitGuide` and `ConnectMsg` text.
- Owner: Assistant  ·  Shared seams: `wails/gitshim/` (security path; Platform review, follow [SECURITY.md](../../SECURITY.md))
- Not in this slice: no change to what the shim allows.
- Done when: every criterion above has a passing test, the required checks are green, and the PR links this item

## Criteria coverage

| Criteria | Slice |
|---|---|
| F1.1, F1.6, F2.5, F2.6 | S1 (merged) |
| F1.2, F1.3, F1.4 (Create on GitHub, replacing S1's create), F2.1, F2.2, F2.3, F2.4, F3.4 | S2 |
| F3.2, F3.3 | S4 |
| F4.1, F4.2, F4.3 | S5 |
| F5.1, F5.2 | S6 |

All 19 criteria (F1.5 and F3.1 were removed on 2026-12-20), each in one slice. F2.5 and F2.6 are in S1 because they guard the Connect route that S1 adds. F1.2–F1.4 are in S2 because Create on GitHub ends in a pick from S2's list.

| Slice | Size | Depends on | Owner | Platform review |
|---|---|---|---|---|
| S1 Create a repo and upload | L | none | Sites & onboarding | `web/src/core/types.ts` |
| S2 Link an existing repo, and Create on GitHub | M | S1 | Sites & onboarding | `web/src/core/api.ts` |
| S3 Name taken (dropped) | — | — | — | — |
| S4 Retry | M | S1 | Sites & onboarding | none listed |
| S5 Share or Publish first | M | S4 | Tasks & publishing | `web/src/core/types.ts` if touched |
| S6 Assistant points to the app | S | S1 | Assistant | `wails/gitshim/` |

## Deployment

Merge only: it ships in the next desktop release through `release/next`. No migration, config or flag: no new GitHub App permission, and nothing new is stored. Same as the #491 plan. No deployment item: the owner confirmed merge only on 2026-12-20.
