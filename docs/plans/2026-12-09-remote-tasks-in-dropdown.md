# Remote tasks in the Tasks dropdown: slice plan

- Status: approved (2026-12-09)
- Spec: [docs/specs/2026-12-09-remote-tasks-in-dropdown.md](../specs/2026-12-09-remote-tasks-in-dropdown.md)
- Parent: #255

```mermaid
graph LR
  S1[S1 list and pick up content/* task PRs] --> S2[S2 any-branch task PRs]
```

Until S2 lands, remote rows are limited to `content/*` heads in the project's own repo, so the dropdown never offers a row orso can't switch to. S1 alone is a complete, shippable feature; S2 can be dropped without touching it.

## Slice 1: Pick up a teammate's content/* task from the dropdown

- Tracker: #256
- Depends on: none
- Flow: editor opens the Tasks dropdown → sees a remote row for each task PR (once, never forks), picks one → orso fetches the branch and switches to it
- Acceptance criteria:
  - F1.1: Given a GitHub project, signed in, with an open PR labelled `orso` whose head branch is not local, when the editor opens the Tasks dropdown, then a row shows the PR's title and head branch, with a "remote" badge.
  - F1.4: Given a labelled **draft** PR, when the dropdown loads, then it is listed with the draft state.
  - F1.5: Given a labelled PR authored by someone other than the signed-in user, when the dropdown loads, then it is listed.
  - F1.6: Given a task PR whose head branch exists locally, when the dropdown loads, then it appears once, as the local task row with its PR state.
  - F1.7: Given a labelled PR from a **fork** (head repo ≠ project repo), when the dropdown loads, then it is not listed.
  - F1.8: Given the project is not on GitHub, the editor is signed out, or GitHub doesn't answer within 4 s, when the dropdown loads, then local tasks are listed as today, there are no remote rows, and no error is shown.
  - F1.9: Given a closed or merged labelled PR, when the dropdown loads, then it is not listed.
  - F2.1: Given a remote row with head `content/fix-typo` and a clean working tree, when the editor selects it, then a local `content/fix-typo` tracking `origin/content/fix-typo` is checked out, and the header shows it as the active task.
  - F2.2: Given the editor has unsaved edits, when they select a remote row, then the same confirm-switch dialog as for local tasks appears, and nothing is fetched until they confirm.
  - F2.3: Given a private repo, when the editor selects a remote row, then the fetch authenticates with the signed-in GitHub token and succeeds.
  - F2.4: Given the fetch fails, when the editor selects the row, then an error toast names the branch, and the active task is unchanged.
  - F2.5: Given a remote task was picked up, when the dropdown is reopened, then it shows as a local task row with no "remote" badge.
  - F2.6: Given `POST /api/changes/switch` with `remote: true` for a branch that is not the head of an open task PR (or is not a valid branch name), when it is called, then it returns 400 and nothing is fetched or marked.
- End-to-end test: `e2e/specs/changes/remote-tasks.spec.ts`: stub GitHub with a labelled open PR on `content/fix-typo` by another user (branch on origin only), a draft task PR, a fork PR and a PR whose branch is local → open the Tasks dropdown → see the two remote rows (the draft with its state), one local row, no fork → select `content/fix-typo` → the header shows its title → reopen → it has no badge. Then make an unsaved edit → select the draft's row → the confirm dialog appears → cancel → no new local branch. Delete the draft's branch on origin → select its row → an error toast names the branch, and the header is unchanged. Then sign out → reopen → local tasks only, no error toast.
- Unit tests: F1.4, F1.7, F1.9 (`open_task_pulls` filter, `src/github/`); F1.1, F1.5, F1.6, F1.8, F2.6 (`tests/changes/` route contracts for `GET /api/changes` and `POST /api/changes/switch`, stubbed, failing and timed-out GitHub); F2.1, F2.3, F2.4, F2.5 (`changes::pick_up` against a bare origin repo, asserting `env` reaches the fetch, and a missing remote branch leaving HEAD unchanged); F2.2 (picker and store: no switch call before confirming); store and picker test in `web/src/modules/changes/`.
- Touches: `src/github/mod.rs`, `src/changes/mod.rs`, `src/changes/http.rs`, `web/src/core/types.ts`, `web/src/core/api.ts`, `web/src/modules/changes/` (store, `ChangesBranchPicker.vue`), `e2e/fixtures/githubStub.ts` (configurable head ref, `head.repo`, draft)
- Builds: `TaskPull`, `open_task_pulls` (`review_inbox` unchanged), `ApiPullHead.repo`, `pick_up`, `Change.remote`, `POST /api/changes/switch` `{ remote: true }` with its task-PR check, which fails closed: 400 before any save or git call when GitHub errors, times out or the editor is signed out, using the same `open_task_pulls` result; a PR whose `head.repo` is missing (deleted fork) counts as a fork; the best-effort `PR_STATE_TIMEOUT` call; skipping PRs whose branch is local
- Owner: Tasks & publishing (`changes`) and Review & collaboration (`github`)  ·  Shared seams: `web/src/core/types.ts`, `web/src/core/api.ts`, `e2e/fixtures/githubStub.ts` (Platform review; the stub change runs the full e2e suite)
- Note: F1.1 is proved here with a `content/*` head; labelled PRs on other heads are listed from S2 (F1.2).
- Not in this slice: non-`content/*` heads (S2)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 2: Pick up labelled PRs on any branch

- Tracker: #257
- Depends on: S1
- Flow: editor picks a remote row whose head is `feature/x` → orso fetches it, switches to it, and treats it as the active task
- Acceptance criteria:
  - F1.2: Given `prLabels: [content, review]`, when the dropdown loads, then PRs labelled `content` or `review` (any letter case) are listed, and a PR on a non-`content/*` branch labelled only `orso` is not.
  - F1.3: Given `prLabels: []`, when the dropdown loads, then only task PRs whose head is `content/*` are listed.
  - F3.1: Given a labelled PR with head `feature/x`, when the editor selects it, then `feature/x` is checked out, and the header shows the PR title as the active task (not "Live site").
  - F3.2: Given `feature/x` is active, when the page reloads with GitHub unreachable, then it is still shown as the active task.
  - F3.3: Given `feature/x` was picked up, when the dropdown opens, then it is listed as a local task row.
  - F3.4: Given `feature/x` is active, when the editor saves an edit and shares, then the commit is pushed to `feature/x` and appears on its existing PR.
  - F3.5: Given a picked-up `feature/x` whose tip is in `main`, or whose PR the list sees as closed, merged or no longer labelled, when the dropdown loads, then `feature/x` is no longer listed and is no longer treated as a task.
  - F3.6: Given a local non-`content/*` branch that was never picked up (e.g. a developer's own `fix/foo`), when the dropdown loads, then it is not listed, and `POST /api/changes/switch` refuses it with 400.
  - F3.7: Given a PR whose head is `main`, when it would be listed or picked up, then it is skipped.
  - F3.8: Given `feature/x` is active, when the dropdown opens, then Delete, Update from main and Resolve conflicts are not offered for it.
- End-to-end test: `e2e/specs/changes/remote-tasks-any-branch.spec.ts`: stub GitHub with a PR labelled `orso` on `feature/x` → select its row → the header shows its title → reload → still active → edit, save and share → origin `feature/x` has the commit → the task menu has no Delete or Update from main → mark the PR closed in the stub → reopen the dropdown → `feature/x` is not listed.
- Unit tests: F1.2, F1.3 (`open_task_pulls` label matching once non-`content/*` heads are allowed); F3.1, F3.6, F3.7 (`switch`, `pick_up`, `is_task_branch`); F3.2 (`active` with a marked branch and no GitHub); F3.3, F3.5 (list and marker clearing, including two lists running at once under `git::lock_for`); F3.4 (`push` to a marked branch); F3.8 (picker test).
- Touches: `src/changes/mod.rs` (guards per the spec's table), `src/changes/http.rs`, `src/github/mod.rs`, `web/src/modules/changes/`, `e2e/fixtures/githubStub.ts` (closing a PR)
- Builds: `is_task_branch`, the `branch.<b>.orsoTask` marker (the list route writes it under the git lock); widens the `content/*` head filter
- Owner: Tasks & publishing and Review & collaboration  ·  Shared seams: `e2e/fixtures/githubStub.ts`
- Not in this slice: Delete, Update from main and conflicts on non-`content/*` branches (out of scope in the spec)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Deployment

Merge only: the daemon and its embedded UI ship together in the next `release/next` release. There's no schema, config or flag step.

## Criteria coverage

| Criterion | Slice |
|---|---|
| F1.1, F1.4–F1.9, F2.1–F2.6 | S1 |
| F1.2, F1.3, F3.1–F3.8 | S2 |
