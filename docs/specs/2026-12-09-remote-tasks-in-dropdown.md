# Remote tasks in the Tasks dropdown

- Status: approved (2026-12-09)
- Tracker: #255
- Areas: `src/changes/` (`mod.rs`, `http.rs`), `src/github/` (open task PRs), `src/settings/` (`prLabels`, read only), `web/src/modules/changes/` (`ChangesBranchPicker.vue`, store), `web/src/core/types.ts`, `tests/changes/`, `e2e/specs/changes/`
- Platform review needed: `web/src/core/types.ts`

## Problem

The Tasks dropdown (`web/src/modules/changes/ChangesBranchPicker.vue`) lists only **local** `content/*` branches that are not merged into `main` (`changes::list`, `src/changes/mod.rs:391`). A task shared from another machine, or opened by a teammate, never appears. To pick it up, you have to fetch and check out the branch outside orso.

The project already says which PRs are orso's: `prLabels` in `orso.yml` (or `orso.json`; default `[orso]`, read by `settings::pr_labels`, `src/settings/mod.rs:861`). Today the setting only tags the PRs orso opens and filters the Review inbox (`github::is_task_pull`). The Tasks dropdown ignores it.

**Task PR** (the term used below): an open PR in the project's own repo that carries a `prLabels` label (case-insensitive) **or** whose head branch is `content/*`. This is exactly `is_task_pull`, the Review inbox's rule. Unlike the inbox, drafts count. PRs from forks don't.

**Remote row:** a dropdown row for a task PR whose head branch has no local branch yet. Picking it fetches the branch from GitHub.

## Behaviour: before and after

| | Today | After |
|---|---|---|
| Dropdown lists | local unmerged `content/*` branches | those, plus a remote row for each task PR with no local branch |
| Picking a row | checks out a local `content/*` branch | the same; for a remote row, it fetches first, then checks out |
| Branches orso treats as a task | `content/*` | `content/*`, plus any branch picked up from a task PR (F3) |

## Flows

F1 and F2 cover task PRs on `content/*` branches. F3 widens pick-up to task PRs on other branches. It's the larger half and can ship as a later PR (see Open questions).

### F1: See task PRs in the dropdown
`editor opens the Tasks dropdown → sees a remote row for each task PR, from anyone, after local tasks`

Acceptance criteria:
- F1.1: Given a GitHub project, signed in, with an open PR labelled `orso` whose head branch is not local, when the editor opens the Tasks dropdown, then a row shows the PR's title and head branch, with a "remote" badge.
- F1.2: Given `prLabels: [content, review]`, when the dropdown loads, then PRs labelled `content` or `review` (any letter case) are listed, and a PR on a non-`content/*` branch labelled only `orso` is not.
- F1.3: Given `prLabels: []`, when the dropdown loads, then only task PRs whose head is `content/*` are listed.
- F1.4: Given a labelled **draft** PR, when the dropdown loads, then it is listed with the draft state.
- F1.5: Given a labelled PR authored by someone other than the signed-in user, when the dropdown loads, then it is listed.
- F1.6: Given a task PR whose head branch exists locally, when the dropdown loads, then it appears once, as the local task row with its PR state.
- F1.7: Given a labelled PR from a **fork** (head repo ≠ project repo), when the dropdown loads, then it is not listed.
- F1.8: Given the project is not on GitHub, the editor is signed out, or GitHub doesn't answer within 4 s, when the dropdown loads, then local tasks are listed as today, there are no remote rows, and no error is shown.
- F1.9: Given a closed or merged labelled PR, when the dropdown loads, then it is not listed.

### F2: Pick up a remote `content/*` task
`editor picks a remote content/* row → orso fetches the branch and switches to it, as for a local task`

Acceptance criteria:
- F2.1: Given a remote row with head `content/fix-typo` and a clean working tree, when the editor selects it, then a local `content/fix-typo` tracking `origin/content/fix-typo` is checked out, and the header shows it as the active task.
- F2.2: Given a chat turn is running, when the editor selects a remote row, then the same confirm-switch dialog as for local tasks appears, and nothing is fetched until they confirm.
- F2.3: Given a private repo, when the editor selects a remote row, then the fetch authenticates with the signed-in GitHub token and succeeds.
- F2.4: Given the fetch fails, when the editor selects the row, then an error toast names the branch, and the active task is unchanged.
- F2.5: Given a remote task was picked up, when the dropdown is reopened, then it shows as a local task row with no "remote" badge.
- F2.6: Given `POST /api/changes/switch` with `remote: true` for a branch that is not the head of an open task PR (or is not a valid branch name), when it is called, then it returns 400 and nothing is fetched or marked.

### F3: Pick up a task PR on a non-`content/*` branch
`editor picks a remote row whose head is e.g. feature/x → orso fetches it, switches to it, and treats it as the active task`

Acceptance criteria:
- F3.1: Given a labelled PR with head `feature/x`, when the editor selects it, then `feature/x` is checked out, and the header shows the PR title as the active task (not "Live site").
- F3.2: Given `feature/x` is active, when the page reloads with GitHub unreachable, then it is still shown as the active task.
- F3.3: Given `feature/x` was picked up, when the dropdown opens, then it is listed as a local task row.
- F3.4: Given `feature/x` is active, when the editor saves an edit and shares, then the commit is pushed to `feature/x` and appears on its existing PR.
- F3.5: Given a picked-up `feature/x` whose tip is in `main`, or whose PR the list sees as closed, merged or no longer labelled, when the dropdown loads, then `feature/x` is no longer listed and is no longer treated as a task.
- F3.6: Given a local non-`content/*` branch that was never picked up (e.g. a developer's own `fix/foo`), when the dropdown loads, then it is not listed, and `POST /api/changes/switch` refuses it with 400.
- F3.7: Given a PR whose head is `main`, when it would be listed or picked up, then it is skipped.
- F3.8: Given `feature/x` is active, when the dropdown opens, then Delete, Update from main and Resolve conflicts are not offered for it.

## Approach

Extend the existing list and switch paths rather than adding a parallel "remote" feature.

- **List.** `GET /api/changes` keeps returning local tasks. When the project is on GitHub and signed in, it also calls `state.github.open_task_pulls(...)`, the same direct call `changes/http.rs` already makes to `state.github`. It appends a remote row for each task PR with no local branch. The call shares the existing `PR_STATE_TIMEOUT` (4 s, `changes/http.rs:30`) and is best effort: a failure drops the remote rows, not the request. Local rows keep their per-branch `pr_states` lookup, which also reports merged and closed states that an open-PR listing can't see.
- **Switch.** `POST /api/changes/switch` takes `{ branch, remote: true }` for a remote row. The route first checks the branch is a valid name (`ChangeBranch::parse`) and the head of an open task PR (F2.6), so a client can't make orso fetch or mark an arbitrary branch. It then calls `changes::pick_up`, which reuses the existing authenticated fetch (`+refs/heads/<b>:refs/remotes/origin/<b>` with `state.github.git_env()`, as in `integrate_remote`, `mod.rs:247`), creates a tracking branch, then checks it out under the same clean-tree rule as `switch`.
- **Task branches (F3 only).** "Is this a task branch?" becomes one predicate, `is_task_branch`: `content/*`, or a branch marked `branch.<name>.orsoTask = true` in the repo's git config. `pick_up` sets the marker. The list clears it, under the repo's git lock (`git::lock_for`), when the branch's tip is in `main`, or when GitHub answers and the branch has no open task PR (F3.5). The marker lets `active()` stay offline and fast (F3.2). The marker is per checkout, so another machine has to pick up the branch itself.

Each `content/*` guard in `src/changes/` after the change:

| Function (file:line) | Uses |
|---|---|
| `active` (mod.rs:379), `list` (:413), `get` (:338), `switch` (:436), `push` (:300), `integrate_remote` (:233) | `is_task_branch` |
| `change_branches` (:630), `check_cleanup` (:843), `check_discard` (:1030), `delete_remote` (:1057), `conflict_sessions::start` (conflict_sessions.rs:66) | stay `content/*` (F3.8) |

Shapes:

```rust
// src/github/mod.rs (NEW): the Tasks list's listing. review_inbox is left unchanged (it still shows fork PRs).
pub struct TaskPull { pub number: u64, pub title: String, pub branch: String, pub draft: bool, pub url: String }
/// Open PRs in `repo`, drafts included, matching `is_task_pull`; forks and a `main` head excluded.
pub async fn open_task_pulls(&self, repo: &str, labels: &[String]) -> Result<Vec<TaskPull>, ApiError>;
// (CHANGED) ApiPullHead gains `repo: Option<ApiRepoRef { full_name }>` to spot forks.

// src/changes/mod.rs (NEW)
/// `content/*`, or a branch marked `branch.<b>.orsoTask`. Never `main`.
pub async fn is_task_branch(dir: &Path, branch: &str) -> bool;
/// Fetch `origin/<branch>` with `env`, create a tracking branch, mark it if not `content/*`,
/// check it out (clean tree required).
pub async fn pick_up(dir: &Path, branch: &str, env: &[(String, String)]) -> Result<Change, ApiError>;
```

```ts
// web/src/core/types.ts (CHANGED)
export interface Change {
  branch: string; title: string; lastEdited?: number; prUrl?: string; prState?: PrState;
  /** A task PR with no local branch; selecting it fetches the branch first. */
  remote?: boolean;
}
```

Rejected:
- **A separate `/api/changes/remote` endpoint and dropdown group.** This duplicates the PR-state and duplicate-row handling, and leaves two lists to keep in sync after a pick-up.
- **Asking GitHub on every `active()` call whether the branch is a task.** That makes the header depend on the network and slows every status poll.

## Out of scope

- PRs from forks (orso can't push to them).
- Closed or merged PRs as remote rows.
- Delete, Update from main and conflict resolution on non-`content/*` branches (F3.8).
- Labelling or relabelling PRs from the dropdown.

## Open questions

- Q1: Should F3 (non-`content/*` branches) ship with this spec, or move to a follow-up spec? It doubles the size and is the only reason for the git-config marker. **Recommended:** keep it in this spec as the last slice, so F1 and F2 ship first and F3 can be dropped without touching them.

## Release notes

The Tasks menu now shows open pull requests that carry your project's `prLabels` label, including teammates' work and drafts. Pick one to fetch it and start editing.
