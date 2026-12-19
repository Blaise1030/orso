# Git state from the repository

- Status: draft (F5 added 2026-12-20: titles derived; F1–F4 approved 2026-12-19)
- Tracker: #491 (blocks #489)
- Areas: `wails/projects`, `wails/changes` (sessions, conflicts, sync, http), `wails/chat` (sync record), `wails/server` (preview pruning, `PendingUpdate` wiring at `server.go:201`), `web/src/modules/changes`, `web/src/modules/projects`, `e2e/specs/changes/`
- Model: claude-opus-5-5 · review opus · generated 2026-12-19

## Problem

Orso keeps its own copies of facts git already knows. When git changes without orso (a restart, Terminal, the assistant, GitHub), the copies are wrong:

| Copy | Where | How it goes wrong |
|---|---|---|
| GitHub repo `owner/name` | `repo` in `.orso/projects.json` (`wails/projects/registry.go:101-108`), set only on clone (`:548`) | A remote added later is never seen, so a local site can't be shared even after `origin` exists (#489) |
| Conflict sessions | daemon memory, 1-hour expiry (`wails/changes/sessions.go:13,40`) | Lost on restart. The AI combine chat's on-disk record (`wails/chat/history.go:44`) then points at a session that no longer exists. A session left after the change was combined some other way blocks Get latest and Publish (#488) |
| "Finish Get latest at turn end" | daemon memory `s.pending` (`wails/changes/http.go:814,867`) | Lost on restart |
| "Retry this share/publish after combining" | browser `pendingPush` (`web/src/modules/changes/store.ts:137`) | Lost on reload |

The rest of change status is already read from git (up to date, shared, merged: `wails/changes/remote.go`) or from GitHub, which owns PR state. The task marker (`branch.<b>.orsoTask`) and the writer's note for a change (`branch.<b>.orsoDescription`, the PR body before it is shared) are things the writer said, not git facts; they stay in the repo's git config. The title (`branch.<b>.description`) is a copy: of the typed name (already in the branch slug) or of the PR title (already on GitHub). It is local-only, so a teammate or a fresh clone never sees it (F5).

Terms:

| Term | Meaning in git |
|---|---|
| Change `B` | a `content/<slug>` branch |
| Live site | the live branch: `main`, or the GitHub repo's default branch read from `origin/HEAD` |
| Share | push `B` to `origin` and open or update its draft PR |
| Publish | mark the PR ready and merge it into the live branch on GitHub |
| Get latest | merge the live branch into each change |
| Combine | resolving the files where `B` and incoming commits (the live branch, or `origin/B` when someone else pushed to `B`) changed the same lines |
| Yours / Latest / Both | for one file: `B`'s version (git's "ours"), the incoming version ("theirs"), or both, built by today's `both()` (`wails/changes/conflicts.go:302`) |
| Combine worktree | the git worktree where one combine runs, under `{StateDir}/combine/` |
| GitHub git URL | the base clones use for `origin` (`GitURL`, `wails/github/github.go:407`): `https://github.com`, or a `file://` base in e2e |

## Flows

### F1: The GitHub repo comes from `origin`
`writer opens a project → sees it connected exactly when its origin is a GitHub repo`

- F1.1: Given a project whose `origin` is `<GitHub git URL>/owner/name(.git)` or `git@<its host>:owner/name(.git)`, then the project's `repo` is `owner/name`.
- F1.2: Given a project with no `origin`, one that isn't a GitHub URL (GitLab, a local path), or a git error reading it (missing folder), then `repo` is `null`, and Share and Publish behave as they do for a local site.
- F1.3: Given `git remote add origin <github url>` is run outside orso, when the project list is next read, then the project shows `owner/name` with no restart.
- F1.4: `projects.json` no longer stores `repo`. An existing `repo` key is ignored on load and dropped on the next write. Clones already have `origin`, so no project loses its link.

### F2: A combine is a real git merge that survives a restart
`writer starts a combine, restarts orso → sees the same combine with the choices already made`

- F2.1: When a combine starts for change `B`, then a combine worktree is created **detached** at `B`'s tip (git won't check out `B` twice) and `git merge --no-commit --no-ff <incoming>` runs in it. Its path is `{StateDir}/combine/{project}/{id}`, where `id` is `B` encoded to be safe in a URL and a path (branches like `content/x` have slashes), so the branch is decoded from the path; the old tip is the worktree's `HEAD` and the incoming commit is its `MERGE_HEAD`. Nothing else is recorded. The writer's project folder and its preview are not touched.
- F2.2: The combines listed for a project are exactly its combine worktrees that have `MERGE_HEAD`. A combine's files are the merge's conflicted paths, recomputed with `git merge-tree --write-tree HEAD MERGE_HEAD` (today's `discover`, `wails/changes/conflicts.go:169`). A file is unresolved while `git ls-files -u` lists it.
- F2.3: When the writer picks Yours, Latest or Both for a file, then that worktree's index and file get that version (`checkout --ours/--theirs`, or `both()`'s output for Both) and are staged. When the chosen side deleted the file, the choice is `git rm`; Both isn't offered for a deleted side, as today. The combine reports a file's choice by comparing its staged blob with each side.
- F2.4: Given a combine with two choices made, when the daemon restarts, then `GET /api/changes/conflicts` lists the same combine with both choices, and finishing it works.
- F2.5: When every file is resolved and the writer finishes, then the worktree commits the merge, `B` moves from its old tip to that commit only if `B` still points at the old tip (today's `ensureTip` and `AdvanceBranch`, `conflicts.go:115,128`, which also fast-forward the project folder when `B` is checked out), and the worktree is removed.
- F2.6: Given `B` already contains the combine's incoming commit (combined another way) or `B` was deleted, when combines are listed, then that combine is removed (`git merge --abort`, then `git worktree remove --force`), any open combine chat for `B` is ended, and it is not listed. This replaces today's `dropStaleConflicts` (`wails/changes/http.go:579`). Nothing else stops Get latest or Publish.
- F2.7: When the writer abandons a combine, then `git merge --abort` runs and the worktree is removed. `B` is unchanged.
- F2.8: The AI combine chat works in that same worktree. Its record keeps `conflictSessionId`, which is now the id derived from `B`, so it still opens after a restart with no wire change. Today's `Recover` and `worktreeMatches` (`wails/changes/sync.go:249,270`) check the record against the combine worktree instead of the chat's own worktree; a record whose combine worktree is gone (including old random ids) is ended. When the chat lands its result, `combined()` (`sync.go:594`) finishes the combine instead of abandoning it.
- F2.10: Given a combine worktree left without `MERGE_HEAD` (orso stopped mid-start, or after committing but before moving `B`), it isn't listed, and starting a combine for `B` removes it first. `B` is unchanged in both cases.
- F2.9: Ending or expiring a combine chat (`EndSync`, `Sweep`) never removes the combine worktree; only Finish, Abandon and F2.6 do. While a chat is active, the Yours/Latest/Both choices are disabled, as starting a second chat already is (`activeForProject`).

### F3: After a combine, a shared change is pushed; nothing is published
`writer clicks Share, has to combine first, finishes → sees the change shared without clicking again`

The rule reads only git, so it doesn't depend on what started the combine (Share, Publish or Get latest).

- F3.1: Given `B` was shared before (`origin/B` exists), when a combine on `B` finishes and `B` is ahead of `origin/B`, then orso pushes `B` as Share does, with no further click, whatever started the combine. This works after a reload too.
- F3.2: Given the writer clicked Publish and had to combine first, when they finish the combine, then nothing is published (F3.1 may push `B`) and Publish is offered again.
- F3.3: Given `B` was never shared, when a combine finishes, then nothing is pushed.

### F4: Get latest leaves no hidden to-do
`writer clicks Get latest while the assistant is working → sees the other changes updated, then the current one offered again`

- F4.1: Given the checked-out change was skipped because the assistant was working, when the turn ends, then nothing runs by itself. The change shows Get latest as available, because git shows the live site has commits the change doesn't (`NeedsLatest`, `wails/changes/http.go:779`).
- F4.2: `s.pending`, `FinishPendingUpdate` and its `PendingUpdate:` wiring (`wails/server/server.go:201`) are removed.

This replaces today's automatic finish at turn end with one more click, so that orso holds no to-do of its own.

### F5: A change's title comes from its PR or its branch
`writer opens the task picker → sees each change titled by its PR, or by its branch name made readable`

- F5.1: Given a change with a PR (open, draft or merged), when the task list is read, then its title is the PR's title, so a rename on GitHub shows on the next read.
- F5.2: Given a change with no PR, then its title is its branch name made readable: `content/` dropped, dashes to spaces, first letter capitalised (`content/fix-hero` → "Fix hero").
- F5.3: Creating a change or picking up a task no longer writes `branch.<b>.description`; an existing one is ignored.
- F5.4: Given GitHub can't be reached, then titles fall back to F5.2 and the list still loads.

Trade-off: until a change is shared, its title is what the slug keeps of the typed name: lowercase, no punctuation, at most 48 characters (`slugify`, `wails/changes/changes.go:61`).

## Approach

Each fact is read from git when it's needed, at the existing seam, so callers don't change:

- **Remote:** `platformView.Get` (`registry.go:359`) and `Info.Repo` fill `Repo` from one `git config --get remote.origin.url`, parsed against the GitHub git URL (passed in through `projects.Options`); any git error gives `""`. About 40 readers of `p.Repo` stay as they are. That is one local git call per read; cache only if profiling shows it matters.
- **Combines:** `ConflictSessions` keeps its methods (`Start`, `List`, `Get`, `Choose`, `Finish`, `Abandon`, `ActiveIDs`) but holds no map. Each method reads or changes the combine worktree. The id is derived from the branch, stable and safe in a URL, so `{id}` in today's routes still works.
- **Reuse:** `discover` (merge-tree), `both()`, `ensureTip` and `AdvanceBranch` (`conflicts.go`); `prepare` and `RemoveWorktree` (`sync.go`). **Removed:** the in-memory map and TTL (`sessions.go`), `candidateTree` and `MergedTree` (the result preview's tree becomes `git write-tree` in the combine worktree), `dropStaleConflicts`, `s.pending`, and the web store's `pendingPush`.
- **Titles:** `branchTitle` (`changes.go:259`) stops reading git config; `GET /api/changes` takes titles from the PR list it already fetches for `prState` (`http.go:319`), falling back to the readable branch name.
- **Share after combining:** the web store drops `pendingPush`. After `conflicts/{id}/finish`, the daemon pushes when F3.1 holds and returns `{pushed: bool}`.

Rejected:
- **Persist sessions to disk:** survives restarts, but it is still a second copy that can disagree with the branch (#488).
- **Merge in the project folder:** conflict markers would break the live preview and the assistant's working copy (owner decision).
- **Store publish intent in git config so Publish resumes:** publishing stays an explicit click (owner decision).

Shapes:

```go
// wails/projects (CHANGED): stored.Repo removed; Info.Repo derived.
func originRepo(dir, githubWebURL string) string // "owner/name" or ""

// wails/changes (CHANGED): ConflictSession loses ExpiresAt. Dir stays the project folder;
// new Worktree is {StateDir}/combine/{project}/{id}. Tip = its HEAD, Incoming = its MERGE_HEAD.
type ConflictSession struct {
	ID, ProjectID, Branch, Tip, Incoming, Base string
	Files   []ConflictFile
	Choices map[string]Choice // derived from the index (F2.3)
}

// POST /api/changes/conflicts/{id}/finish (CHANGED) → 200 {pushed: bool}
```

```go
// wails/chat: SyncState unchanged; ConflictSessionID now holds the derived id (F2.8).
// changes/sync.go uses the combine worktree instead of making its own.
```

Wire changes: `ConflictSession.expiresAt` is removed and `finish` returns `{pushed}`. Both get contract tests updated in `wails/changes/*_test.go` and rows in `docs/conventions/testing.md`'s Route contracts table. `wails/server/server.go:293` prunes previews against the derived ids. Shared seams (`wails/server`, `wails/chat`) are flagged for Platform review.

Tests: Go tests restart the `Service` mid-combine (F2.4), move the branch outside orso (F2.6), and add `origin` with git directly (F1.3). Playwright specs in `e2e/specs/changes/` cover F2.4 (restart the daemon mid-combine) and F3.1 against the GitHub stub's bare remote.

## Out of scope

- Remotes other than GitHub (owner decision: they count as unconnected).
- Combining more than one change at a time. Today's limit of one combine per change stays.
- Moving the task marker and the writer's note out of git config.
- Renaming a change before it is shared.
- PR state, which stays with GitHub.
- Connect to GitHub (#489), which is specced on top of this.

## Open questions

- F5 trade-off: an unshared change shows a lowercase, punctuation-free title (above). Accept, or keep the typed title in git config until the change is shared?
- Decided 2026-12-19:
  - Q: F4.1, no automatic finish at turn end? → A: Accepted with the spec.
  - Q: F3.1, push after any combine on a shared change? → A: Accepted with the spec.
  - Q: Scope? → A: This spec first; #489's Connect spec is revised on top of it.
  - Q: Where does a combine live? → A: A real `git merge` in a worktree per change.
  - Q: After a combine? → A: Share resumes when the change was already shared; Publish never resumes.
  - Q: Non-GitHub origin? → A: Unconnected.

## Release notes

Orso now reads your site's GitHub link and any combine in progress straight from git: adding a remote outside the app is picked up, and a half-finished combine is still there after a restart.
