# Orso creates the GitHub repository

- Status: approved (2026-12-25)
- Tracker: #619, follows #489 (closed); amends F1 of [Connect a local site to GitHub](2026-12-19-github-connect.md) ("the older spec"): its F1.2–F1.4 become the fallback in F1.6 here; its F1.1 (only a site with no repository offers Connect to GitHub) and F1.6 (signed out, sign-in comes first) stay
- Areas: `wails/github`, `web/src/modules/projects`, `web/src/modules/github`, `web/src/core` (types, api), `templates/astro-starter/.github/`, `e2e/specs/projects/`, `e2e/fixtures/githubStub.ts`, `docs/github-setup.md`, `docs/conventions/testing.md`, `site/src/content/helpDocs`
- Cost: unknown · model claude-opus-5-6 · review claude-opus-5-6 · generated 2026-12-25

## Problem

A site made from a template exists only on the writer's Mac. To put it on GitHub they open **Connect to GitHub**, follow **Create on GitHub** to github.com, fill in a form without adding a README, give orso access to the new repository, come back, pick it in a list and confirm. Until then they can't share or publish.

On 2026-12-20 we ruled out creating the repository from orso, for two reasons. GitHub's documentation now points the other way on both:

| Reason then | What GitHub documents |
|---|---|
| It needs **Administration**, which also allows deleting and reconfiguring repositories | `POST /user/repos` is also listed under **Repository creation: write**, which covers only creating, forking and generating repositories ([permissions list](https://docs.github.com/en/rest/authentication/permissions-required-for-github-apps)) |
| The new repository wouldn't be in the app's installation | "If the app creates any repositories, the app will automatically be granted access to those repositories as well" ([installing a GitHub App](https://docs.github.com/en/apps/using-github-apps/installing-a-github-app-from-a-third-party)) |

**The first row was in doubt,** because GitHub marks that call as involving additional permissions. F0 proved that Repository creation alone is enough.

Two more problems, found while writing this spec, would break the new flow for the Astro starter. Its files include `.github/workflows/deploy.yml`.

- **The upload is refused.** GitHub rejects a push that adds a workflow file unless the app has **Workflows: write**. orso's app doesn't have it, so uploading an Astro starter site through the app's sign-in already fails today (F0 reproduced the refusal). The other six starters have no workflow file, and a `gh` sign-in with the `workflow` scope isn't affected.
- **The first deploy fails.** The workflow runs on the first push, but a new repository has no Cloudflare secrets, so the run goes red and GitHub may email the writer about it.

## Terms

| Term | Meaning |
|---|---|
| Writer | the person using orso, usually not technical |
| orso's app | the GitHub App `orso-integration`, used by orso's own sign-in |
| Approve | the writer accepts orso's app's new permissions on GitHub. Until they do, their old permissions stay in force |
| Project id | the name orso derives from the site's name, in lowercase letters, digits and hyphens: "My Site" becomes `my-site`. It is the repository's default name |
| Upload | push the local `main` to GitHub. Connect already does this for an empty repository |

## What each sign-in can do

| Sign-in | Create a repository | Upload a workflow file | When GitHub refuses |
|---|---|---|---|
| orso's app | after the writer approves | after the writer approves | **Approve on GitHub** |
| An organisation's own GitHub App | after its admin adds the permission and the writer approves | the same | "Ask whoever set up orso's GitHub access", plus the link when there is one |
| `gh`, or a custom OAuth App | yes, with the `repo` scope | only with the `workflow` scope | GitHub's own message; no Approve button |

## Flows

### F0: Prove the permission first (by hand, before any code)
`owner adds the permission to a GitHub App → creates a repository with a signed-in person's token → sees that orso can push to it`

- F0.1: Given an app with today's permissions plus Repository creation: write, and without Administration, when a person's token calls `POST /user/repos`, then a private repository is created.
- F0.2: Given that repository and an installation limited to selected repositories, then the app lists it with push access, and a push to it works.
- F0.3: Record what GitHub answers when the app isn't installed or the permission isn't approved, and which page shows the pending approval. F1.6 is built on those answers.

**Results (2026-12-25, throwaway app installed on selected repositories):**

| State | Create a private repository | Push the Astro starter |
|---|---|---|
| Today's permissions | 403 `Resource not accessible by integration` | refused: `refusing to allow a GitHub App to create or update workflow ... without `workflows` permission` |
| Both added, not approved | the same 403 | the same refusal |
| Repository creation approved, Workflows not | worked, without Administration; the app listed the new repository with push access | the same refusal, on the new repository too |
| Both approved | worked | worked |
| App uninstalled | the same 403 | 403 `Write access to repository not granted` |

So F0.1, F0.2 and F4.1 hold. The create refusal is the same whether the writer hasn't approved or hasn't installed the app; `GET /user/installations` tells them apart: it is empty when the app isn't installed. Approving takes effect without signing in again. Still to record for F0.3: the page that offers the approval.

### F1: Create the repository from Connect to GitHub
`writer opens Connect to GitHub on a local site → clicks Create repository → confirms → sees the site on GitHub`

- F1.1: Given a signed-in writer, when the dialog opens, then it shows a repository name filled in with the project's id, a **Private** checkbox that is ticked, and **Create repository**. The list of existing repositories stays below.
- F1.2: Given a name GitHub wouldn't accept, then **Create repository** is disabled and the field says which characters are allowed.
- F1.3: Given they click **Create repository**, then a confirm step says the site will be uploaded to `<login>/<name>`. It doesn't say the site goes live or mention existing history, because neither is true of a new repository. Nothing is created until they confirm.
- F1.4: Given they confirm, then orso creates the repository empty, links it and uploads the site; the dialog says the site is on GitHub, with a link, and the project card shows `owner/name`.
- F1.5: Given they already have a repository with that name, when they confirm, then the dialog says so, returns to the name field and suggests picking the existing one in the list. Nothing is linked.
- F1.6: Given GitHub refuses because orso may not create repositories, then the dialog says "orso needs your permission to create repositories", with **Approve on GitHub** (when orso has a link to its app's settings) and **Create on GitHub**, today's prefilled github.com form. That link is also always shown under the list, for organisation repositories. Any other refusal, such as a rate limit, shows as an ordinary error.
- F1.7: Given the repository was created and linking or uploading failed, when they click **Retry**, then orso connects the same repository and doesn't create a second one.

### F2: Create the repository with a new site
`signed-in writer picks a template → names the site → clicks Create project → sees the site open, already on GitHub`

- F2.1: Given a signed-in writer, when the New site dialog opens, then it shows "Also create a private GitHub repository", ticked, and says that the site is uploaded there.
- F2.2: Given a writer who isn't signed in, or whose sign-in orso can't confirm, then the checkbox isn't shown and creating a site makes no GitHub call.
- F2.3: Given the box is ticked, when they click **Create project**, then orso creates the site, then a private repository named after the project's id, then links and uploads it. The button shows which part is running. Then the site opens, and its card shows `owner/name`.
- F2.4: Given the box is unticked, then only the local site is created.
- F2.5: Given the site was created and a GitHub step failed, then the dialog stays open and says the site was created but isn't on GitHub, and why, with **Retry** and **Open site**. Retry continues from the step that failed: it never creates a second site or repository. When GitHub refused for lack of permission, it also shows **Approve on GitHub** as in F1.6.
- F2.6: Given creating the site itself failed, then no repository is created and the dialog shows the error, as today.
- F2.7: Given a first-run writer creating a site in the setup wizard, then F2.1–F2.8 apply there too: it uses the same dialog.
- F2.8: Given they chose **Open site** (or closed the dialog, which does the same), then **Connect to GitHub** works for that site later: at Retry if the repository was linked; otherwise F1.5 leads them to pick the repository already made.

### F3: A new Astro site doesn't report a failed deploy
`writer uploads a new Astro starter site → GitHub shows a passing run that says Cloudflare isn't set up`

- F3.1: Given a repository without `CLOUDFLARE_API_TOKEN` or `CLOUDFLARE_ACCOUNT_ID`, when the deploy workflow runs, then the deploy job is skipped, a notice names the missing secrets, and the run passes.
- F3.2: Given both secrets are set, then it deploys as today.
- F3.3: Given such a run, when a writer publishes a draft, then orso says it's published but the site isn't connected to a host yet, with a link to the help article. It never says "It's live."

### F4: Uploading a site that has a workflow file
`writer signed in through orso's app uploads an Astro starter site → sees it on GitHub`

- F4.1: Given the writer approved **Workflows: write**, when an Astro starter site is uploaded, then the push succeeds.
- F4.2: Given they haven't, when GitHub refuses the push, then the message says "orso needs your permission to upload this site's deploy workflow", with **Retry**, and **Approve on GitHub** when orso has that link. The link to the repository is kept.
- F4.3: Given a draft with changes under `.github/workflows/` that aren't on GitHub yet, when the writer clicks Share or Publish, then nothing is pushed until they confirm a dialog that names the files and says they can use the repository's secrets.
- F4.4: Given such a draft was shared before, when finishing a combine would push it automatically, then it isn't pushed, and the writer can still click Share, which asks as in F4.3.
- F4.5: Given GitHub refuses a draft's push for the same reason, when the writer clicks Share or Publish, then they see F4.2's explanation instead of "Get latest, then try again".

Without F4.3 and F4.4, a workflow edited by the assistant could run with those secrets as soon as the draft reaches GitHub.

F4.1 can only be proven against real GitHub, by hand, after the app has both permissions. Do it before any code that depends on it merges.

## Approach

Restore the create route that #530 added and #551 removed, add two refusal reasons to it, and call today's Connect after it. `NewProjectDialog` runs the steps in order (create the site, create the repository, connect) and stays open until they finish or the writer chooses **Open site**, so recovery needs no state shared between pages. No new combined route is needed: each step already leaves a state that the Connect dialog can continue from. Both dialogs use one shared `useGithubUpload` in the `projects` module for create, connect, Retry and the refusal messages.

```go
// wails/github (NEW, restored from #530) — POST /api/github/repos {name, private} → 201 RepoInfo
// Creates an empty repository under the signed-in account.
// 409 reason "name_taken"           GitHub answered 422 and the name exists
// 403 reason "create_not_allowed"   GitHub's permission refusal only (F0.3), not every 403
func (a *Auth) CreateRepo(name string, private bool) (RepoInfo, error)

// wails/projects (CHANGED) — POST /api/projects/{id}/github
// A push refused over a workflow file answers reason "workflow_not_allowed" instead of "push_failed".
// The link is kept in both cases.

// wails/changes (CHANGED) — POST /api/changes/{branch}/share and /publish {…, allowWorkflows?: bool}
// Without allowWorkflows, a draft as in F4.3 answers 409 reason "workflow_changes" with the paths in
// details, and nothing is pushed. The check sits in pushAfterCombining, which every draft push uses.

// wails/github (CHANGED) — DeployState gains "not_set_up": every deploy check was skipped (F3.3).
// Today a skipped check counts as passed, which would read as "live".
```

```ts
// web/src/core/api.ts (NEW)
createGithubRepo(name: string, isPrivate: boolean): Promise<RepoInfo>
```

**Approve on GitHub** opens the existing `manageAccessUrl`, or the page F0.3 finds.

`docs/github-setup.md` lists each new permission, and says that organisations with their own app must add it.

F0 uses a throwaway GitHub App, so nobody is emailed about a permission that may not be enough.

It ships in two releases, with orso's own app changed in between:

1. **Release A:** F3, F4.3 and F4.4. They are useful on their own, and they put the workflow check in people's hands before the permission exists.
2. **The owner adds both permissions** to `orso-integration`. GitHub emails everyone who installed it. Allow a few days first, because the Mac app looks for updates once a day and v0.1.40 and older never update themselves. Someone on an older version who approves early has no workflow check until they update.
3. **Release B:** F1, F2, F4.2 and F4.5.

**Cost to know about:** everyone already signed in through orso's app must approve the new permission. Until they do, their first new site with the ticked box ends in F2.5.

Rejected:
- **Administration: write:** it would let orso delete and reconfigure repositories.
- **Checking the permission before showing the checkbox:** it adds a GitHub call and a status field to cover a state each writer leaves once, by approving.
- **Creating the repository before the site:** a failed scaffold would leave an empty repository on GitHub.
- **Opening the site at once and reporting a GitHub failure in a message there:** the dialog that started the work is gone by then, so recovery would need new state shared between pages.
- **Uploading in the background after the site opens:** faster to open, but it needs its own progress and failure states.
- **GitHub's own template repositories:** the starters live inside this repository and orso scaffolds them locally.

## Out of scope

- Creating a repository under an organisation. **Create on GitHub** still covers it.
- Choosing a public repository in the New site dialog. Connect to GitHub has that choice.
- Setting up Cloudflare or any other hosting.
- Deleting the GitHub repository when a site is deleted.
- Changing what the assistant may do: it still can't create repositories or add remotes.

## Open questions

- None.

Decided by the owner on 2026-12-25:
- orso's app gets **Repository creation: write**, never Administration.
- The Astro starter keeps `deploy.yml`, and orso's app also gets **Workflows: write**. It is how orso's help says to go live, and previews depend on it. Accepted risk: a stolen orso token could change workflows in every repository the app can reach, and those can read the repositories' secrets. Rejected: removing the file.
- When a GitHub step fails, the New site dialog stays open with Retry and Open site (F2.5).
- The checkbox starts ticked when signed in and is hidden when signed out.
- Creating the site also uploads it. The older spec asked for a separate confirm because the site might go live; a new repository has no hosting secrets, so the ticked box and its text replace that confirm here.

## Release notes

New sites can go straight to GitHub: orso creates a private repository and uploads your site when you create it. If you sign in through orso, approve its new permissions on GitHub first.
