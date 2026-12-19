# Git state from the repository: slice plan

- Status: draft (Slice 7 added 2026-12-20; Slices 1–6 approved 2026-12-19)
- Spec: docs/specs/2026-12-19-git-native-state.md
- Parent: #491
- Model: claude-opus-5-5 · review opus · generated 2026-12-19

```mermaid
graph LR
  S1[S1 combine survives a restart] --> S3[S3 stale combine cleans itself]
  S1 --> S4[S4 AI chat in the combine worktree]
  S1 --> S5[S5 shared change pushed after combine]
  S2[S2 repo from origin]
  S6[S6 Get latest leaves no to-do]
  S7[S7 titles from PR or branch]
```

S1 (the walking skeleton of the main flow), S2 and S6 start in parallel. S3, S4 and S5 start when S1 merges, or stack on it (`gh stack`, [branching.md](../conventions/branching.md)). S3 and S4 are independent because the chat record keeps `conflictSessionId` (F2.8).

## Slice 1: A combine survives a restart

- Tracker: #493
- Depends on: none
- Flow: writer starts a combine, picks a version for one file, restarts orso → sees the same combine with that choice, and finishes it
- Acceptance criteria:
  - F2.1: When a combine starts for change `B`, then a combine worktree is created **detached** at `B`'s tip (git won't check out `B` twice) and `git merge --no-commit --no-ff <incoming>` runs in it. Its path is `{StateDir}/combine/{project}/{id}`, where `id` is `B` encoded to be safe in a URL and a path (branches like `content/x` have slashes), so the branch is decoded from the path; the old tip is the worktree's `HEAD` and the incoming commit is its `MERGE_HEAD`. Nothing else is recorded. The writer's project folder and its preview are not touched.
  - F2.2: The combines listed for a project are exactly its combine worktrees that have `MERGE_HEAD`. A combine's files are the merge's conflicted paths, recomputed with `git merge-tree --write-tree HEAD MERGE_HEAD` (today's `discover`, `wails/changes/conflicts.go:169`). A file is unresolved while `git ls-files -u` lists it.
  - F2.3: When the writer picks Yours, Latest or Both for a file, then that worktree's index and file get that version (`checkout --ours/--theirs`, or `both()`'s output for Both) and are staged. When the chosen side deleted the file, the choice is `git rm`; Both isn't offered for a deleted side, as today. The combine reports a file's choice by comparing its staged blob with each side.
  - F2.4: Given a combine with two choices made, when the daemon restarts, then `GET /api/changes/conflicts` lists the same combine with both choices, and finishing it works.
  - F2.5: When every file is resolved and the writer finishes, then the worktree commits the merge, `B` moves from its old tip to that commit only if `B` still points at the old tip (today's `ensureTip` and `AdvanceBranch`, `conflicts.go:115,128`, which also fast-forward the project folder when `B` is checked out), and the worktree is removed.
  - F2.7: When the writer abandons a combine, then `git merge --abort` runs and the worktree is removed. `B` is unchanged.
  - F2.10: Given a combine worktree left without `MERGE_HEAD` (orso stopped mid-start, or after committing but before moving `B`), it isn't listed, and starting a combine for `B` removes it first. `B` is unchanged in both cases.
- End-to-end test: `e2e/specs/changes/conflicts-restart.spec.ts`: make a change and a conflicting live commit → Get latest → combine opens → pick Latest for one file → restart the daemon → reopen the change → combine shows that choice → pick the rest → finish → the change has both commits, no combine listed.
- Unit tests: F2.1 (branch `content/a-b`: worktree detached at tip, `MERGE_HEAD` = incoming, id round-trips, project folder untouched), F2.2 (list = worktrees with `MERGE_HEAD`; files from merge-tree; unresolved from `ls-files -u`), F2.3 (each choice staged and read back; modify/delete uses `git rm`), F2.4 (new `Service` on the same dirs lists the same combine and choices), F2.5 (finish moves `B`; refused if `B` moved), F2.7 (abort leaves `B` and removes the worktree), F2.10 (leftover dir without `MERGE_HEAD`; leftover after commit; both unlisted, next Start succeeds).
- Touches: `wails/changes/sessions.go`, `conflicts.go`, `http.go`, `wails/server/server.go` (`ActiveIDs` pruning), `web/src/core/types.ts` (`expiresAt` removed), `web/src/modules/changes/` (if it reads `expiresAt`), `docs/conventions/testing.md` (route contracts), `e2e/specs/changes/`
- Builds: `ConflictSession` without `ExpiresAt`, with `Worktree` (`Dir` stays the project folder, which `http.go:902` and `Previews.Prepare` rely on); `ConflictSessions` with no map (`Start`, `List`, `Get`, `Choose`, `Finish`, `Abandon`, `ActiveIDs` read the combine worktree); id encoded from the branch; result preview tree from `git write-tree`. Removes the map, TTL, `candidateTree` and `MergedTree`.
- Owner: Tasks & publishing  ·  Shared seams: `wails/server/server.go`, `web/src/core/types.ts`
- Not in this slice: stale cleanup (S3; `dropStaleConflicts` stays and still works through the new `Abandon`), the AI chat sharing the worktree (S4; until then it keeps its own worktree outside `combine/`), the push after finishing (S5).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 2: A project shows the GitHub repo its origin points at

- Tracker: #494
- Depends on: none
- Flow: writer adds a GitHub `origin` to a local site outside orso → sees the project connected as `owner/name`, with no restart
- Acceptance criteria:
  - F1.1: Given a project whose `origin` is `<GitHub git URL>/owner/name(.git)` or `git@<its host>:owner/name(.git)`, then the project's `repo` is `owner/name`.
  - F1.2: Given a project with no `origin`, one that isn't a GitHub URL (GitLab, a local path), or a git error reading it (missing folder), then `repo` is `null`, and Share and Publish behave as they do for a local site.
  - F1.3: Given `git remote add origin <github url>` is run outside orso, when the project list is next read, then the project shows `owner/name` with no restart.
  - F1.4: `projects.json` no longer stores `repo`. An existing `repo` key is ignored on load and dropped on the next write. Clones already have `origin`, so no project loses its link.
- End-to-end test: `e2e/specs/projects/repo-from-origin.spec.ts`: create a local site → card shows no repo → `git remote add origin <stub git URL>/owner/site.git` in its folder → reload the projects page → card shows `owner/site`. The existing clone, Share and Publish specs keep passing (cloned projects still report their repo).
- Unit tests: F1.1 (https, `file://` and ssh forms, with and without `.git`), F1.2 (no origin, GitLab URL, local path, missing folder), F1.3 (HTTP `GET /api/projects` after adding origin), F1.4 (load a `projects.json` with `repo`, write, key gone; cloned project still reports its repo).
- Touches: `wails/projects/registry.go`, `wails/projects/*_test.go`, `wails/server/server.go` (`GitURL` into `projects.Options`), `e2e/specs/projects/`
- Builds: `originRepo(dir, gitURL)` reading `git config --get remote.origin.url`, no cache (F1.3); `stored.Repo` removed; `Info.Repo` and `platformView.Get` derived. Hot callers: `GET /api/projects`, `changes/http.go`, `chat/http.go:136`.
- Owner: Sites & onboarding  ·  Shared seams: `wails/server/server.go` (`Options` wiring)
- Not in this slice: Connect to GitHub (#489).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 3: A combine finished some other way stops blocking

- Tracker: #495
- Depends on: S1
- Flow: writer combines a change outside orso (or deletes it) → sees no combine listed, and Get latest and Publish work
- Acceptance criteria:
  - F2.6: Given `B` already contains the combine's incoming commit (combined another way) or `B` was deleted, when combines are listed, then that combine is removed (`git merge --abort`, then `git worktree remove --force`), any open combine chat for `B` is ended, and it is not listed. This replaces today's `dropStaleConflicts` (`wails/changes/http.go:579`). Nothing else stops Get latest or Publish.
- End-to-end test: `e2e/specs/changes/conflicts-stale.spec.ts`: open a combine → in the project folder, `git merge -s ours` the incoming commit into `B` → reload → no combine listed → Get latest succeeds.
- Unit tests: F2.6 (incoming already in `B`; `B` deleted; an open chat for `B`, found by `conflictSessionId`, is ended).
- Touches: `wails/changes/sessions.go`, `http.go`, `conflicts_test.go`
- Builds: stale check inside `List`; removes `dropStaleConflicts`.
- Owner: Tasks & publishing  ·  Shared seams: none
- Not in this slice: —
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 4: The AI combine chat works in the combine worktree

- Tracker: #496
- Depends on: S1
- Flow: writer asks the assistant to combine, restarts orso mid-chat → sees the chat reopen on the same combine
- Acceptance criteria:
  - F2.8: The AI combine chat works in that same worktree. Its record keeps `conflictSessionId`, which is now the id derived from `B`, so it still opens after a restart with no wire change. Today's `Recover` and `worktreeMatches` (`wails/changes/sync.go:249,270`) check the record against the combine worktree instead of the chat's own worktree; a record whose combine worktree is gone (including old random ids) is ended. When the chat lands its result, `combined()` (`sync.go:594`) finishes the combine instead of abandoning it.
  - F2.9: Ending or expiring a combine chat (`EndSync`, `Sweep`) never removes the combine worktree; only Finish, Abandon and F2.6 do. While a chat is active, the Yours/Latest/Both choices are disabled, as starting a second chat already is (`activeForProject`).
- End-to-end test: `e2e/specs/changes/sync-restart.spec.ts` (with the e2e fake assistant used by `sync-auto-resolve.spec.ts`): start a combine → start the AI chat → restart the daemon → the chat reopens on the combine → end the chat → the combine is still listed.
- Unit tests: F2.8 (`Recover` after a restart finds the combine worktree; old random id is ended; a landed chat leaves `B` holding the merge and the worktree gone), F2.9 (`EndSync` and `Sweep` leave the worktree; `Choose` refused while a chat is active).
- Touches: `wails/changes/sync.go`, `web/src/modules/changes/` (choices disabled during a chat), `e2e/specs/changes/`
- Builds: `StartSync` uses the combine worktree instead of `prepare`'s own; `combined()` calls Finish; `Recover`/`worktreeMatches` read the combine worktree.
- Owner: Tasks & publishing  ·  Shared seams: `wails/changes/sync.go` (Assistant reviews)
- Not in this slice: —
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 5: A shared change is pushed after its combine

- Tracker: #497
- Depends on: S1
- Flow: writer clicks Share, has to combine first, finishes → sees the change shared without clicking again, even after a reload
- Acceptance criteria:
  - F3.1: Given `B` was shared before (`origin/B` exists), when a combine on `B` finishes and `B` is ahead of `origin/B`, then orso pushes `B` as Share does, with no further click, whatever started the combine. This works after a reload too.
  - F3.2: Given the writer clicked Publish and had to combine first, when they finish the combine, then nothing is published (F3.1 may push `B`) and Publish is offered again.
  - F3.3: Given `B` was never shared, when a combine finishes, then nothing is pushed.
- End-to-end test: `e2e/specs/changes/conflicts-share-resume.spec.ts` (GitHub stub, bare remote): share `B` → a teammate pushes a conflicting commit to `B` → Share → combine opens → reload the page → finish → the bare remote has the combined `B`; then the same with Publish → nothing merged, Publish offered.
- Unit tests: F3.1 (finish returns `{pushed: true}` and `origin/B` = `B`), F3.2 (no merge call to the GitHub port), F3.3 (`{pushed: false}`, no push).
- Touches: `wails/changes/http.go` (`finishConflict`), `web/src/modules/changes/store.ts` (`pendingPush`, `retryPendingPush` removed), `web/src/core/types.ts`, `docs/conventions/testing.md`, `e2e/specs/changes/`
- Builds: `POST /api/changes/conflicts/{id}/finish` → `{pushed: bool}`; removes `pendingPush`.
- Owner: Tasks & publishing  ·  Shared seams: `web/src/core/types.ts`
- Not in this slice: —
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 6: Get latest leaves no hidden to-do

- Tracker: #498
- Depends on: none
- Flow: writer clicks Get latest while the assistant is working → sees the other changes updated, then Get latest offered again on the current one
- Acceptance criteria:
  - F4.1: Given the checked-out change was skipped because the assistant was working, when the turn ends, then nothing runs by itself. The change shows Get latest as available, because git shows the live site has commits the change doesn't (`NeedsLatest`, `wails/changes/http.go:779`).
  - F4.2: `s.pending`, `FinishPendingUpdate` and its `PendingUpdate:` wiring (`wails/server/server.go:201`) are removed.
- End-to-end test: `e2e/specs/changes/get-latest.spec.ts` (extend): with a fake assistant turn running, Get latest → other change updated, current one skipped → turn ends → current change unchanged, Get latest still offered → click it → updated.
- Unit tests: F4.1 (turn end runs no update; `GET /api/changes/sync` says `needed: true`), F4.2 (removed; covered by the build and the F4.1 test).
- Touches: `wails/changes/http.go`, `wails/server/server.go`, `web/src/modules/changes/` (if it waits for the `changes.updated` event after a skip), `e2e/specs/changes/get-latest.spec.ts`
- Builds: removes `s.pending`, `FinishPendingUpdate`.
- Owner: Tasks & publishing  ·  Shared seams: `wails/server/server.go`
- Not in this slice: —
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 7: A change's title comes from its PR or its branch

- Tracker:
- Depends on: none
- Flow: writer opens the task picker → sees each change titled by its PR, or by its branch name made readable
- Acceptance criteria:
  - F5.1: Given a change with a PR (open, draft or merged), when the task list is read, then its title is the PR's title, so a rename on GitHub shows on the next read.
  - F5.2: Given a change with no PR, then its title is its branch name made readable: `content/` dropped, dashes to spaces, first letter capitalised (`content/fix-hero` → "Fix hero").
  - F5.3: Creating a change or picking up a task no longer writes `branch.<b>.description`; an existing one is ignored.
  - F5.4: Given GitHub can't be reached, then titles fall back to F5.2 and the list still loads.
- End-to-end test: `e2e/specs/changes/titles-derived.spec.ts` (GitHub stub): create "Fix hero!" → picker shows "Fix hero" → share → stub renames the PR to "Hero refresh" → reload → picker shows "Hero refresh".
- Unit tests: F5.1 (title from the PR list), F5.2 (readable branch name), F5.3 (no `description` written on create or pickup; an existing one ignored), F5.4 (GitHub error → fallback, 200).
- Touches: `wails/changes/changes.go` (`branchTitle`, `CreateEnv`), `remote.go` (`SetTitle` removed), `http.go` (`list`, pickup at `:457`), the GitHub port's PR list (title field), `e2e/specs/changes/`
- Builds: titles derived in `GET /api/changes`; removes `SetTitle` and the `description` writes.
- Owner: Tasks & publishing  ·  Shared seams: the GitHub port (`wails/server/adapters.go`) if the PR list needs a title field
- Not in this slice: renaming a change before it is shared.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Criteria coverage

| Criteria | Slice |
|---|---|
| F2.1, F2.2, F2.3, F2.4, F2.5, F2.7, F2.10 | S1 |
| F1.1, F1.2, F1.3, F1.4 | S2 |
| F2.6 | S3 |
| F2.8, F2.9 | S4 |
| F3.1, F3.2, F3.3 | S5 |
| F4.1, F4.2 | S6 |
| F5.1, F5.2, F5.3, F5.4 | S7 |

## Deployment

Merge only: it ships in the next desktop release through `release/next`. There's no migration step: `projects.json`'s `repo` key is ignored and dropped (F1.4), and in-memory combines already disappeared on every restart.
