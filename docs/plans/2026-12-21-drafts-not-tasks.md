# Drafts instead of tasks: slice plan

- Status: approved (2026-12-21)
- Spec: docs/specs/2026-12-21-drafts-not-tasks.md
- Parent: #566
- Cost: unknown · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-21

```mermaid
flowchart LR
  S1[S1 Save on Live site starts a draft] --> S2[S2 Settings, design, media, chat start drafts]
  S5[S5 Draft switcher] --> S3[S3 New draft]
  S6[S6 Send for review and Publish] --> S3
  S3 --> S4[S4 Rename drafts]
  S2 --> S4
  S7[S7 Pull main on open]
  S4 --> S8[S8 No task wording left]
  S6 --> S8
```

S1, S5, S6 and S7 start in parallel. S3 waits for S5 and S6 because all three edit the switcher and the status menu. S8 is the last sweep: it deletes the old "New task" dialog once no slice uses it, and removes the last "task" strings.

## Slice 1: Saving an entry on the Live site starts a draft

- Tracker: #567
- Depends on: none
- Flow: writer edits an entry on the Live site and saves → sees the edit saved on a new draft named after the entry
- Acceptance criteria:
  - F2.1: Given a GitHub project on the Live site, when the writer saves a content entry, then a new draft is cut from GitHub's `main`, the edit is saved on it, `main` is unchanged, and the draft switcher shows the new draft as current.
  - F2.3: No "Create a task to save" sheet, or any other naming prompt, appears in F2.1–F2.2.
  - F2.4: Given two saves on the Live site arrive before the first draft exists (for example autosave), then exactly one draft is created and both edits land on it.
  - F2.5: Given the writer is on a draft, when they save, then the edit goes to that draft.
  - F2.6: Given a local-only project (no GitHub), when the writer saves on `main`, then it saves on `main` as today.
  - F4.1: Given a draft started by saving the entry "Introducing orso", then the draft is named "Introducing orso".
  - F4.5: The branch name comes from the first name through the existing slug rule, with `-2`, `-3` added when a branch of that name exists. Renaming a draft doesn't rename its branch.
- End-to-end test: `e2e/specs/changes/draft-on-save.spec.ts`: open a GitHub project on Live site → edit "Introducing orso"'s title → Save → no dialog opens; the switcher shows "Introducing orso"; `git branch --show-current` is `content/introducing-orso`; `main` has no new commit. Save again → still one draft. Back on Live site, fire two saves without awaiting → exactly one new draft. Repeat on a second project where `content/introducing-orso` exists → branch is `content/introducing-orso-2`.
- Unit tests: F2.1, F2.3 (the content store saves through `ensureDraft`, no NewChangeDialog), F2.4 (`ensureDraft` single-flight), F2.5, F2.6, F4.1 (Go: the create title is stored on the branch and listed as `Change.Title`, punctuation kept; store), F4.5 (Go `BranchName`/`uniqueBranch`, existing tests extended).
- Touches: `wails/changes/changes.go` (store the create title in branch config beside `orsoDescription`; `branchTitle` reads it first), `web/src/modules/changes/store.ts`, `web/src/modules/content/store.ts` (where `CHANGE_REQUIRED` is caught today), `e2e/specs/content/content-editor.spec.ts` (drops `createChangeInDialog`), `e2e/fixtures`.
- Builds: `ensureDraft(name)` with single-flight; the stored draft name (read before the PR and branch titles) that S4's rename overwrites.
- Owner: Tasks & publishing (Editing reviews ContentPanel)  ·  Shared seams: none
- Not in this slice: other save sources (S2), New draft (S3), renaming (S4), deleting NewChangeDialog and the wording sweep (S8).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 2: Settings, design, media and chat start drafts too

- Tracker: #568
- Depends on: S1
- Flow: writer saves settings or design, uploads media, or sends a chat message on the Live site → sees it land on a new draft named after its source
- Acceptance criteria:
  - F2.2: Given the same, when the writer saves settings, saves design, uploads media, or sends a chat message, then each starts a draft the same way. A chat message starts a draft even if the assistant ends up changing nothing; the message is sent once the draft exists.
  - F4.2: Given a draft started from settings, design or chat, then it is named "Site settings", "Design", or the chat message's first 6 words (at most 40 characters, with "…" when cut).
- End-to-end test: `e2e/specs/changes/draft-from-sources.spec.ts`: on Live site, change a setting and save → draft "Site settings"; back to Live site, save design → draft "Design"; back to Live site, send chat "Make the homepage hero shorter and punchier please" → draft "Make the homepage hero shorter and…" and the message is sent once; on Live site, upload an image in the media library → it lands on a new draft.
- Unit tests: F2.2 (each of the settings store, the design store, media upload, ChatPanel's two `CHANGE_REQUIRED` paths), F4.2 (name helper).
- Touches: `web/src/modules/{settings,design}/store.ts`, `web/src/modules/chat/ChatPanel.vue`, media upload in `web/src/modules/content/` (it has no `CHANGE_REQUIRED` handling today; its retry must send the new draft's branch, or the daemon answers 409 `branch_changed`), `e2e/specs/chat/chat.spec.ts`, `e2e/specs/content/media-library.spec.ts`.
- Builds: the draft-name helper for settings, design and chat (F4.2), used again by S4.
- Owner: Tasks & publishing (Assistant reviews ChatPanel; Sites & onboarding reviews SettingsPanel; Editing reviews DesignPanel)  ·  Shared seams: none
- Not in this slice: New draft, renaming, wording sweep.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 3: New draft

- Tracker: #569
- Depends on: S5, S6
- Flow: writer picks New draft (or ⌘N) → sees an empty draft cut from GitHub's `main`
- Acceptance criteria:
  - F3.1: Given the Live site or another draft is open, when the writer picks New draft in the draft switcher (or presses ⌘N), then a new draft is cut from GitHub's `main` (local `main` for a local-only project) and becomes current.
  - F3.2: Given the writer is on draft A with unsaved edits, when they pick New draft, then A's edits are saved to A first (as switching does today) and the new draft has none of them.
- End-to-end test: `e2e/specs/changes/new-draft.spec.ts`: on draft A with an unsaved title edit, press ⌘N → A has the edit committed; the current draft is "New draft"; its branch's merge-base with `origin/main` is `origin/main`'s tip and it contains none of A's commits; pick New draft from the switcher on Live site → another "New draft" (`content/new-draft-2`).
- Unit tests: F3.1 (store `newDraft`; Go create with empty title), F3.2.
- Touches: `wails/changes/http.go` (create: empty title → "New draft"), `wails/server/routes_test.go` and the Route contracts table in `docs/conventions/testing.md` (the create body changes), `web/src/modules/changes/{store.ts,ChangesBranchPicker.vue,TaskActions.vue}` (its "New task" button on main becomes New draft), `web/src/app/ProjectPage.vue` and `web/src/app/palette/{usePaletteGroups.ts,CommandPalette.vue}` (the `newTask` entry points now call `newDraft()`), `web/src/lib/keybindings.ts` (⌘N label). `NewChangeDialog.vue` and `newTask.ts` stay until S8.
- Builds: `createReq.Title` optional; `newDraft()`.
- Owner: Tasks & publishing  ·  Shared seams: `web/src/lib/keybindings.ts`, `web/src/app/`, `wails/server/routes_test.go` (Platform reviews)
- Not in this slice: naming a "New draft" on its first save (S4); deleting the old dialog (S8).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 4: Rename drafts

- Tracker: #570
- Depends on: S2, S3
- Flow: writer renames a draft in the switcher → sees the new name in the switcher and the prefilled pull request title
- Acceptance criteria:
  - F4.3: Given a draft from New draft, then it is named "New draft" until its first save, which renames it as in F4.1–F4.2.
  - F4.4: Given the writer renames a draft in the switcher, then the switcher and the prefilled pull request title use the new name.
- End-to-end test: `e2e/specs/changes/rename-draft.spec.ts`: New draft → save entry "Introducing orso" → switcher shows "Introducing orso", branch is still `content/new-draft`; rename to "Launch post" → switcher shows "Launch post"; reload → still "Launch post"; Send for review → the title sheet is prefilled "Launch post".
- Unit tests: F4.3 (uses S2's name helper), F4.4 (Go: the PATCH overwrites S1's stored name; store `renameDraft`).
- Touches: `wails/changes/http.go` (the changes module's own `Register` mounts the route), `wails/server/routes_test.go` and the Route contracts table in `docs/conventions/testing.md`, `web/src/core/api.ts`, `web/src/modules/changes/`.
- Builds: `PATCH /api/changes/{branch}` (`renameReq`), `renameDraft()`.
- Owner: Tasks & publishing  ·  Shared seams: `wails/server/routes_test.go`, `web/src/core/api.ts` (Platform reviews; new route contract test)
- Not in this slice: renaming branches.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 5: The draft switcher

- Tracker: #571
- Depends on: none
- Flow: writer opens the draft switcher and picks a draft or Live site → sees its content and preview; old tasks show as drafts
- Acceptance criteria:
  - F5.1: Given several drafts, when the writer opens the switcher, then it lists Live site first, then each draft by name, with the current one marked.
  - F5.2: Given the writer picks another draft, then it switches as today (edits saved first, preview restarts) and the editor shows that draft.
  - F7.1: Given open tasks from an earlier version, when the writer opens the project after upgrading, then each is listed as a draft, named by its pull request's title if it has one, else by its branch name (today's naming), with its pull request kept.
  - F7.2: Given the writer was on a task when they upgraded, then that draft is current.
  - F7.3: The upgrade deletes or rewrites no branch, pull request or commit.
  - F8.3: Given the mode switch at the left of the top bar (today "Reviews · My work"), then it reads "Reviews · Drafts".
- End-to-end test: `e2e/specs/changes/draft-switcher.spec.ts`: seed two `content/*` branches (one with a stubbed PR titled "Spring launch") and check one out → open the project → switcher lists "Live site", "Spring launch", the other by branch title, with the checked-out one marked; pick the other → editor and preview follow; `git for-each-ref` output is unchanged; the mode switch reads "Reviews · Drafts".
- Unit tests: F5.1, F5.2, F7.1, F7.2 (picker and store), F7.3 (Go list leaves refs untouched), F8.3 (ProjectRail).
- Touches: `web/src/modules/changes/{ChangesBranchPicker.vue,ChangeMenu.vue,ConfirmSwitchDialog.vue,DeleteChangeDialog.vue}`, `web/src/app/{ProjectPage.vue,ProjectRail.vue}`, `packages/ui/src/ProjectRailView.vue`, the existing `changes-switch`/`picker-long-branch`/`titles-derived` e2e specs.
- Builds: nothing new; wording and grouping in the switcher.
- Owner: Tasks & publishing  ·  Shared seams: `web/src/app/`, `packages/ui/` (Platform reviews)
- Not in this slice: the New draft item (S3).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 6: Send for review and Publish

- Tracker: #572
- Depends on: none
- Flow: writer sends a draft for review, or publishes it → it merges into `main`, after approval when `main` is protected
- Acceptance criteria:
  - F6.1: Given a draft with no pull request, when the writer picks Send for review or Publish, then a sheet asks for a pull request title prefilled with the draft's name; confirming pushes the draft and opens the pull request with that title.
  - F6.2: Given `main` is not protected (or orso can't tell), then Publish is available on the draft without a review: it opens the pull request if needed (F6.1) and merges it into `main`.
  - F6.3: Given `main` is protected, then Send for review opens a ready-for-review pull request, and Publish stays disabled with "Needs approval" until it is approved; then Publish merges it.
  - F6.4: Given a publish succeeds, then the draft leaves the switcher, the writer lands on Live site, and local `main` is fast-forwarded as in F1.1 (publish cleanup already does this).
  - F6.5: Given GitHub refuses the merge, then the draft stays, and the writer sees GitHub's reason with a link to the pull request.
  - F8.4: Given a draft's status menu, then it has no "Back to draft" action, and a draft whose pull request is shared but not sent for review shows "Preview shared" (not "Draft").
- End-to-end test: `e2e/specs/changes/send-and-publish.spec.ts` (GitHub stub): unprotected → Publish on a draft with no PR → title sheet prefilled with the draft name → confirm → stub sees PR create with that title and a merge → writer on Live site, local `main` at the merge commit. Protected → Send for review → Publish disabled "Needs approval"; stub marks the PR approved → Publish merges. Stub refuses the merge → reason shown with the PR link, draft kept. Share preview → status reads "Preview shared"; no "Back to draft" in the menu.
- Unit tests: F6.1–F6.5, F8.4 (TaskActions/TaskActionsView, usePublish, Go publish handler for the refusal path).
- Touches: `web/src/modules/changes/{TaskActions.vue,usePublish.ts,PublishButton.vue,PrMenu.vue}`, `packages/ui/src/TaskActionsView.vue`, `wails/changes/http.go` (publish refusal reason), the `review/ready-for-review` and `changes/pr-status` e2e specs.
- Builds: a new pull request title sheet of its own (not NewChangeDialog, which S8 deletes). Approval gating reuses what exists: `usePublish.ts` already disables Publish when GitHub reports the merge state `blocked`, and `MainProtection` and `PRApproved` in `wails/changes/deps.go` already answer "protected?" and "approved?"; this slice adds the "Needs approval" reason and the Send for review action.
- Owner: Tasks & publishing (Review & collaboration reviews the approval check)  ·  Shared seams: `packages/ui/` (Platform reviews)
- Not in this slice: changes to the Reviews inbox.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 7: Opening a project pulls main

- Tracker: #573
- Depends on: none
- Flow: writer opens a GitHub project → sees the live site as it is on GitHub now
- Acceptance criteria:
  - F1.1: Given GitHub's `main` has commits the local `main` lacks, when the writer opens the project, then local `main` is fast-forwarded to `origin/main` before the Live site preview loads. The writer stays on whatever draft they had open.
  - F1.2: Given local `main` can't be fast-forwarded (it has commits GitHub lacks), when the project opens, then local `main` is left untouched. New drafts still start from GitHub's `main`, as they do today.
  - F1.3: Given GitHub can't be reached, when the project opens, then it opens on local `main` with no error dialog.
- End-to-end test: `e2e/specs/changes/pull-main-on-open.spec.ts`: push a commit to the fixture's bare `origin` → open the project on Live site → local `main` equals `origin/main` and the preview shows the new text. Check out a draft, push another commit to `origin`, reopen → local `main` updated and the draft is still checked out. Diverge local `main` → open → local `main` unchanged, no dialog. Point `origin` at an address that never answers → the project opens within 6 s, no dialog.
- Unit tests: F1.1 (both cases: `main` checked out, and a draft checked out), F1.2, F1.3 (Go: the 5 s fetch limit; web: no dialog on failure).
- Trigger: `ProjectPage.vue` calls a new `POST /api/changes/pull-main` when it mounts, before it starts the preview. The daemon fetches `origin` with a 5 s limit (git fetch has no timeout today), then moves `main` without a checkout: `git merge --ff-only` only when `main` is checked out and clean, otherwise the ref is moved with the `updateRefs` helper in `wails/changes/latest.go` after an is-ancestor check. It never checks out a branch, so the writer stays on their draft (F7.2). Publish cleanup's own fast-forward in `remote.go` is left as it is.
- Touches: `wails/changes/{latest.go,http.go}`, `wails/server/routes_test.go` and the Route contracts table in `docs/conventions/testing.md`, `web/src/core/api.ts`, `web/src/app/ProjectPage.vue`.
- Builds: `POST /api/changes/pull-main` → `{ updated: boolean, reason?: string }`.
- Owner: Tasks & publishing (Sites & onboarding reviews the ProjectPage hook)  ·  Shared seams: `wails/server/routes_test.go`, `web/src/core/api.ts`, `web/src/app/` (Platform reviews)
- Not in this slice: merging `main` into drafts on open (Get latest stays manual).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 8: No "task" wording left

- Tracker: #574
- Depends on: S4, S6
- Flow: writer uses orso → never sees the word task
- Acceptance criteria:
  - F8.1: Given the rendered text of the changes module, ProjectPage, ProjectRail, the command palette, the keyboard shortcut labels and the coach-mark tour, then none contains "task" or "tasks" (case-insensitive); a unit test checks each of them.
  - F8.2: Given the assistant's git guide, then it says drafts start on their own and never asks the writer to create a task or change.
  - F8.5: Given the entry list, then a post with a draft status keeps its "Draft" badge.
- End-to-end test: `e2e/specs/changes/no-task-wording.spec.ts`: open a project, open the switcher, the status menu, the palette, the shortcuts list and the tour → `page.getByText(/\btasks?\b/i)` matches nothing; the posts list still shows a "Draft" badge on a draft-status post.
- Unit tests: F8.1 (one per surface listed), F8.2 (Go: `assistant/guides.go` text), F8.5 (entry list).
- Touches: deletes `web/src/modules/changes/{NewChangeDialog.vue,newTask.ts}` and their last imports (all callers moved off them in S1–S3, S6), `web/src/modules/changes/**` strings, `web/src/app/{ProjectPage.vue,CoachMarks}`, `web/src/app/palette/`, `web/src/lib/keybindings.ts` labels, `wails/assistant/guides.go`, `wails/gitshim/gitshim.go` refusal text, `site/src/content/helpDocs` (task → draft where the flow matches).
- Builds: nothing new.
- Owner: Tasks & publishing (Assistant reviews `guides.go`; Growth & docs reviews help docs)  ·  Shared seams: `wails/gitshim/` (security path), `web/src/app/`, `web/src/lib/` (Platform reviews)
- Not in this slice: code identifiers (`change`, `task` in type and file names) stay as they are.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Criteria coverage

| Slice | Criteria |
|---|---|
| S1 | F2.1, F2.3, F2.5, F2.6, F4.1, F4.5 |
| S2 | F2.2, F2.4, F4.2 |
| S3 | F3.1, F3.2 |
| S4 | F4.3, F4.4 |
| S5 | F5.1, F5.2, F7.1, F7.2, F7.3, F8.3 |
| S6 | F6.1, F6.2, F6.3, F6.4, F6.5, F8.4 |
| S7 | F1.1, F1.2, F1.3 |
| S8 | F8.1, F8.2, F8.5 |

Every spec criterion (F1.1–F8.5, 31 in all) has exactly one slice.

## Deployment

Merge only: the desktop app ships through the normal `chore(release)` PR, and no slice needs a manual step (⚠️ confirm the Deployment rule).
