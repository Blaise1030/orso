# Orso creates the GitHub repository: slice plan

- Status: approved (2026-12-25)
- Spec: docs/specs/2026-12-25-create-github-repo.md
- Parent: #619
- Cost: unknown · model claude-opus-5-6 · review claude-opus-5-6 · generated 2026-12-25

```mermaid
graph LR
  S0[S0 prove GitHub allows it, by hand] --> P{{Owner adds the permissions}}
  S4[S4 no failed first deploy] --> A{{Release A}}
  S5[S5 ask before pushing workflow changes] --> A
  A --> P
  P --> S1[S1 create from Connect to GitHub]
  S1 --> S2[S2 explain a refused workflow file]
  S2 --> S3[S3 create with a new site]
  S3 --> B{{Release B}}
```

S0, S4 and S5 start now. S1–S3 don't merge until orso's app has the permissions, so no release can contain a button that leads to nothing to approve, and no feature switch is needed. If S0 shows that GitHub needs Administration too, S1–S3 are dropped and S4 and S5 still stand. S1 is the walking skeleton.

Branches: `feat/create-github-repo-<issue>-<short>`, each from `main` after the slices it depends on have merged. Every slice that changes what writers see runs `finding-help-docs-drift` and updates the articles it flags.

## Slice 0: Prove that GitHub lets orso create and upload

- Tracker: #620
- Depends on: none
- Flow: owner signs in to a throwaway GitHub App → runs one script → sees each check pass or fail
- Acceptance criteria:
  - F0.1: Given an app with today's permissions plus Repository creation: write, and without Administration, when a person's token calls `POST /user/repos`, then a private repository is created.
  - F0.2: Given that repository and an installation limited to selected repositories, then the app lists it with push access, and a push to it works.
  - F0.3: Record what GitHub answers when the app isn't installed or the permission isn't approved, and which page shows the pending approval. F1.6 is built on those answers.
  - F4.1: Given the writer approved **Workflows: write**, when an Astro starter site is uploaded, then the push succeeds.
- End-to-end test: by hand, because no stub can answer for GitHub. The owner makes a throwaway app with today's permissions, installs it on selected repositories of their own account, and signs in to a second orso with `ORSO_GITHUB_CLIENT_ID`. A script then uses that session to try two things, creating a private repository and pushing the Astro starter, in each of these states:
  1. today's permissions only
  2. both permissions added, not yet approved (where existing users will be). Record the exact refusals and the page that offers the approval
  3. approved: both must work
  4. app uninstalled

  The owner deletes the test repositories and the app afterwards.
- Unit tests: none; the results go into the spec under F0
- Touches: `docs/specs/2026-12-25-create-github-repo.md` only. The script isn't committed and never prints the token
- Owner: Review & collaboration, with the owner at the keyboard · Shared seams: none
- Done when: the spec records GitHub's exact answer in all four states, and the approval page's address

## Slice 1: Writer creates a repository from Connect to GitHub

- Tracker: #621
- Depends on: S0, Release A, and the owner adding the permissions
- Flow: writer opens Connect to GitHub on a local site → Create repository → confirms → sees the site on GitHub
- Acceptance criteria:
  - F1.1: Given a signed-in writer, when the dialog opens, then it shows a repository name filled in with the project's id, a **Private** checkbox that is ticked, and **Create repository**. The list of existing repositories stays below.
  - F1.2: Given a name GitHub wouldn't accept, then **Create repository** is disabled and the field says which characters are allowed.
  - F1.3: Given they click **Create repository**, then a confirm step says the site will be uploaded to `<login>/<name>`. It doesn't say the site goes live or mention existing history, because neither is true of a new repository. Nothing is created until they confirm.
  - F1.4: Given they confirm, then orso creates the repository empty, links it and uploads the site; the dialog says the site is on GitHub, with a link, and the project card shows `owner/name`.
  - F1.5: Given they already have a repository with that name, when they confirm, then the dialog says so, returns to the name field and suggests picking the existing one in the list. Nothing is linked.
  - F1.6: Given GitHub refuses because orso may not create repositories, then the dialog says "orso needs your permission to create repositories", with **Approve on GitHub** (when orso has a link to its app's settings) and **Create on GitHub**, today's prefilled github.com form. That link is also always shown under the list, for organisation repositories. Any other refusal, such as a rate limit, shows as an ordinary error.
  - F1.7: Given the repository was created and linking or uploading failed, when they click **Retry**, then orso connects the same repository and doesn't create a second one.
- End-to-end test: `e2e/specs/projects/connect-github-create.spec.ts`: sign in through the stub → create a local site → Connect to GitHub → the name is the project id and Private is ticked → Create repository → Confirm → the dialog links to it, the card shows `owner/<id>`, and the stub's bare remote has the site's `main`. Second test: the stub refuses with F0.3's answer → the approval message, **Approve on GitHub** and **Create on GitHub** show. The existing github.com test keeps its flow, with two assertions changed on purpose because the spec reverses them: that `POST /api/github/repos` answers 405, and the text around **Create on GitHub**.
- Unit tests: F1.1–F1.7 in `ConnectGithubDialog.test.ts` (one each; F1.7 asserts one create call after Retry); Go contract tests for the create route: 201, `name_taken`, another 422, `create_not_allowed`, a rate-limit 403, signed out
- Touches: `wails/github/`, `web/src/modules/github/store.ts`, `web/src/modules/projects/ConnectGithubDialog.vue`, `web/src/core/api.ts`, `e2e/fixtures/githubStub.ts`, `docs/conventions/testing.md`, `docs/github-setup.md` (Repository creation), help: `create-your-first-site.md`
- Builds: `Auth.CreateRepo`, `POST /api/github/repos`, `createGithubRepo`, and `useGithubUpload` (create, connect, Retry and messages, moved out of the dialog so S3 reuses it)
- Owner: Sites & onboarding, with Review & collaboration for `github` · Shared seams: `web/src/core/api.ts`
- Not in this slice: workflow refusals (S2), the New site dialog (S3)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 2: Writer learns why GitHub refused a site with a workflow file

- Tracker: #622
- Depends on: S1
- Flow: writer connects an Astro site before approving → sees why the upload was refused → approves → Retry → sees it on GitHub
- Acceptance criteria:
  - F4.2: Given they haven't, when GitHub refuses the push, then the message says "orso needs your permission to upload this site's deploy workflow", with **Retry**, and **Approve on GitHub** when orso has that link. The link to the repository is kept.
  - F4.5: Given GitHub refuses a draft's push for the same reason, when the writer clicks Share or Publish, then they see F4.2's explanation instead of "Get latest, then try again".
- End-to-end test: `e2e/specs/projects/connect-github-retry.spec.ts`, a new test: the bare remote refuses the push with the message S0 recorded → the dialog explains it and shows Retry and Approve on GitHub → the remote stops refusing → Retry → the site is uploaded
- Unit tests: F4.2 in `connect_test.go` (`workflow_not_allowed`, `origin` kept; any other refusal stays `push_failed`), in `store.test.ts` (the card shows the repository) and in `ConnectGithubDialog.test.ts` (with and without the approval link). F4.5 in Go for share and publish, and in `TaskActions.test.ts`
- Touches: `wails/projects/connect.go`, `wails/changes/http.go` (`publishStepError` must let the reason through), `web/src/modules/projects/` (`store.ts` keeps the link only for `push_failed` today), `TaskActions.vue`, `e2e/fixtures/bareRemote.ts` (it can only fail with a disk error today, and hooks are off), `docs/conventions/testing.md`, `docs/github-setup.md` (Workflows), help: `github-sign-in-problems.md`
- Builds: the `workflow_not_allowed` reason
- Owner: Sites & onboarding, with Tasks & publishing for F4.5 · Shared seams: `e2e/fixtures/bareRemote.ts`
- Done when: as S1

## Slice 3: Writer creates a site that is already on GitHub

- Tracker: #623
- Depends on: S1, S2 (and S4, already released)
- Flow: signed-in writer picks a template → names the site → Create project → sees the site open, already on GitHub
- Acceptance criteria:
  - F2.1: Given a signed-in writer, when the New site dialog opens, then it shows "Also create a private GitHub repository", ticked, and says that the site is uploaded there.
  - F2.2: Given a writer who isn't signed in, or whose sign-in orso can't confirm, then the checkbox isn't shown and creating a site makes no GitHub call.
  - F2.3: Given the box is ticked, when they click **Create project**, then orso creates the site, then a private repository named after the project's id, then links and uploads it. The button shows which part is running. Then the site opens, and its card shows `owner/name`.
  - F2.4: Given the box is unticked, then only the local site is created.
  - F2.5: Given the site was created and a GitHub step failed, then the dialog stays open and says the site was created but isn't on GitHub, and why, with **Retry** and **Open site**. Retry continues from the step that failed: it never creates a second site or repository. When GitHub refused for lack of permission, it also shows **Approve on GitHub** as in F1.6.
  - F2.6: Given creating the site itself failed, then no repository is created and the dialog shows the error, as today.
  - F2.7: Given a first-run writer creating a site in the setup wizard, then F2.1–F2.8 apply there too: it uses the same dialog.
  - F2.8: Given they chose **Open site** (or closed the dialog, which does the same), then **Connect to GitHub** works for that site later: at Retry if the repository was linked; otherwise F1.5 leads them to pick the repository already made.
- End-to-end test: `e2e/specs/projects/create-from-template.spec.ts`, new tests: signed in, box ticked → Create project → the site opens and the bare remote has its `main`; and: the stub refuses the create → the dialog stays with Retry and Open site → Open site opens it, and Connect to GitHub is still offered on its card. Existing specs that create a site only to test the starter untick the box
- Unit tests: F2.1–F2.8 in `NewProjectDialog.test.ts` (F2.5 asserts that Retry repeats neither the site nor the repository), F2.7 through `SetupCheck`'s existing test
- Touches: `web/src/modules/projects/NewProjectDialog.vue`, `store.ts`, help: `create-your-first-site.md`
- Builds: no new shapes; reuses `useGithubUpload` from S1
- Owner: Sites & onboarding · Shared seams: none
- Done when: as S1

## Slice 4: A new Astro site doesn't report a failed deploy

- Tracker: #624
- Depends on: none
- Flow: writer uploads a new Astro site → GitHub shows a passing run that says Cloudflare isn't set up
- Acceptance criteria:
  - F3.1: Given a repository without `CLOUDFLARE_API_TOKEN` or `CLOUDFLARE_ACCOUNT_ID`, when the deploy workflow runs, then the deploy job is skipped, a notice names the missing secrets, and the run passes.
  - F3.2: Given both secrets are set, then it deploys as today.
  - F3.3: Given such a run, when a writer publishes a draft, then orso says it's published but the site isn't connected to a host yet, with a link to the help article. It never says "It's live."
- End-to-end test: by hand on a scratch repository without the secrets: push the starter → the run passes with the notice, the deploy job is skipped and no deployment is recorded. CI can't run a template's own workflow
- Unit tests: F3.1 and F3.2 in `wails/projects/units_test.go`, which already reads `deploy.yml` (the deploy job needs the check job's answer); F3.3 in `wails/github/pulls_test.go` (all deploy checks skipped → `not_set_up`; one passed → `live`) and `web/src/modules/changes/store.test.ts` (the message)
- Touches: `templates/astro-starter/.github/workflows/deploy.yml` and its README, `wails/github/pulls.go`, `wails/changes/`, `wails/review/` (they copy the deploy states), `web/src/core/types.ts`, `web/src/modules/changes/store.ts`, help: `publish-to-cloudflare.md`
- Builds: `not_set_up`; a small job that checks for the secrets, which the deploy job waits on. Until the secrets exist, GitHub no longer builds the site as a check
- Owner: Sites & onboarding · with Tasks & publishing and Review & collaboration for F3.3 · Shared seams: `web/src/core/types.ts`
- Done when: the tests pass, the hand run is linked in the PR, the required checks are green, and the PR links this item

## Slice 5: Writer is asked before a workflow change reaches GitHub

- Tracker: #625
- Depends on: none
- Flow: writer clicks Share on a draft that changes a workflow → sees which files and why it matters → confirms → the draft is shared
- Acceptance criteria:
  - F4.3: Given a draft with changes under `.github/workflows/` that aren't on GitHub yet, when the writer clicks Share or Publish, then nothing is pushed until they confirm a dialog that names the files and says they can use the repository's secrets.
  - F4.4: Given such a draft was shared before, when finishing a combine would push it automatically, then it isn't pushed, and the writer can still click Share, which asks as in F4.3.
- End-to-end test: `e2e/specs/changes/share-workflow-change.spec.ts`: a draft edits `.github/workflows/deploy.yml` → Share → the dialog names the file and the bare remote has no such branch → Cancel → still none → Share → confirm → the branch is there
- Unit tests: F4.3 (Go: share and publish answer 409 `workflow_changes` and push nothing; with `allowWorkflows` they push; workflow changes that only came from the live branch don't ask), F4.4 (Go: finishing a combine answers `pushed: false`), and the dialog in `TaskActions.test.ts` for both actions
- Touches: `wails/changes/http.go` (`publishStepError` must let the reason and paths through), `remote.go`, `web/src/modules/changes/` (`TaskActions.vue`, `usePublish.ts`, `store.ts`), `web/src/core/api.ts`, `docs/conventions/testing.md`, `SECURITY.md`, help: `share-a-preview.md`
- Builds: `allowWorkflows`, the `workflow_changes` reason
- Owner: Tasks & publishing · Shared seams: `web/src/core/api.ts`. Needs a security review
- Done when: as S1

## Deployment

- Tracker: #626
- Done by the owner. Steps 1–2 come before S1–S3 merge

1. [ ] Release A, with S4 and S5.
2. [ ] After S0 has passed and a few days for updates: add **Repository creation: write** and **Workflows: write** to `orso-integration`, in one save. Not Administration.
3. [ ] Release B, with S1, S2 and S3.
4. [ ] Check: approve on your own account, create an Astro site with the box ticked, and see it on GitHub with a passing run. To undo, remove the two permissions; that takes effect immediately.

## Criteria coverage

S0: F0.1–F0.3, F4.1 · S1: F1.1–F1.7 · S2: F4.2, F4.5 · S3: F2.1–F2.8 · S4: F3.1–F3.3 · S5: F4.3, F4.4. Every criterion has one slice.
