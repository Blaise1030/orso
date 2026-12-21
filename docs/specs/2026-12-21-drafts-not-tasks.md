# Drafts instead of tasks

- Status: draft
- Tracker: none yet
- Areas: `wails/changes`, `wails/assistant` (the git guide the assistant follows), `web/src/modules/changes`, `web/src/app` (ProjectPage, ProjectRail, command palette, coach-mark tour), `web/src/modules/{content,settings,design,chat}` (the callers that handle `CHANGE_REQUIRED`), `web/src/lib/keybindings.ts`, `packages/ui` (TaskActionsView, ProjectRailView), `e2e/specs`, `site/src/content/helpDocs`
- Cost: unknown · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-21

Terms: the **daemon** is orso's local Go server (`wails/`). **Share preview** pushes a draft and opens a draft pull request to get a preview link. **Get latest** merges GitHub's newest `main` into open drafts. **Greenlight** is an owner's approval in orso's Reviews inbox; orso posts it to GitHub as a pull request approval. An **owner** is anyone with write access to the site's repository.

## Problem

To change anything on a GitHub site, a writer must first "start a task" and name it. Saving on the live site is refused with "Start a change first — the live site can't be edited directly" (`CHANGE_REQUIRED`, returned by 8 daemon guards: content, media, lifecycle, settings, design, chat, checkpoints, remote). The web app answers that refusal with a "Create a task to save" sheet that asks for a task title before the edit can land.

So the first thing a writer meets is a Git idea under a new name. "Task" shows in the picker, the New task button (⌘N), the LIVE/TASK badge, the status menu, the command palette, the coach-mark tour ("Edits happen on a task") and the assistant's rules. A writer who wants to fix a typo has to invent a name for it first.

## What changes

| Today | After |
|---|---|
| Edit on the live site → refused → name a task → saved | Edit on the live site → saved on a new draft |
| "New task" asks for a title | "New draft" starts at once, always from GitHub's `main` |
| Tasks named by hand | Drafts named after what started them; renaming is optional |
| PR title = the task title typed up front | PR title asked when the PR opens, prefilled with the draft's name |
| "Task" in the UI, shortcuts, palette, tour, assistant | "Draft" everywhere; no "task" left in the product |

Unchanged: several drafts at once, switching, Share preview, Get latest, the Reviews inbox, and the git model underneath (a `content/<slug>` branch per draft, one checkout per project).

```mermaid
flowchart LR
  O[Open project] --> P[Fast-forward main from GitHub]
  P --> L[Live site]
  L -- edit --> D[New draft from GitHub's main]
  L -- New draft --> D
  D -- edit --> D
  D -- Publish, main not protected --> Pub[Merge into main]
  D -- Send for review --> R{main protected?}
  R -- no --> Pub
  R -- yes --> W[Waits for approval]
  W -- approved --> Pub
  Pub --> P
```

## Flows

### F1: Opening a project brings in the latest live site
`writer opens a GitHub project → sees the live site as it is on GitHub now`

- F1.1: Given GitHub's `main` has commits the local `main` lacks, when the writer opens the project, then local `main` is fast-forwarded to `origin/main` before the Live site preview loads. This reuses the fast-forward that publish cleanup already does.
- F1.2: Given local `main` can't be fast-forwarded (it has commits GitHub lacks), when the project opens, then local `main` is left untouched. New drafts still start from GitHub's `main`, as they do today.
- F1.3: Given GitHub can't be reached, when the project opens, then it opens on local `main` with no error dialog.

### F2: Editing the live site starts a draft
`writer edits on the Live site and saves → sees the edit saved on a new draft`

- F2.1: Given a GitHub project on the Live site, when the writer saves a content entry, then a new draft is cut from GitHub's `main`, the edit is saved on it, `main` is unchanged, and the draft switcher shows the new draft as current.
- F2.2: Given the same, when the writer saves settings, saves design, uploads media, or sends a chat message, then each starts a draft the same way. A chat message starts a draft even if the assistant ends up changing nothing; the message is sent once the draft exists.
- F2.3: No "Create a task to save" sheet, or any other naming prompt, appears in F2.1–F2.2.
- F2.4: Given two saves on the Live site arrive before the first draft exists (for example autosave), then exactly one draft is created and both edits land on it.
- F2.5: Given the writer is on a draft, when they save, then the edit goes to that draft.
- F2.6: Given a local-only project (no GitHub), when the writer saves on `main`, then it saves on `main` as today.

### F3: New draft
`writer picks New draft → sees an empty draft cut from GitHub's main`

- F3.1: Given the Live site or another draft is open, when the writer picks New draft in the draft switcher (or presses ⌘N), then a new draft is cut from GitHub's `main` (local `main` for a local-only project) and becomes current.
- F3.2: Given the writer is on draft A with unsaved edits, when they pick New draft, then A's edits are saved to A first (as switching does today) and the new draft has none of them.

### F4: Draft names
`writer opens the draft switcher → sees each draft named after what started it`

- F4.1: Given a draft started by saving the entry "Introducing orso", then the draft is named "Introducing orso".
- F4.2: Given a draft started from settings, design or chat, then it is named "Site settings", "Design", or the chat message's first 6 words (at most 40 characters, with "…" when cut).
- F4.3: Given a draft from New draft, then it is named "New draft" until its first save, which renames it as in F4.1–F4.2.
- F4.4: Given the writer renames a draft in the switcher, then the switcher and the prefilled pull request title use the new name.
- F4.5: The branch name comes from the first name through the existing slug rule, with `-2`, `-3` added when a branch of that name exists. Renaming a draft doesn't rename its branch.

### F5: Switching drafts
`writer picks a draft or Live site in the draft switcher → sees its content and preview`

- F5.1: Given several drafts, when the writer opens the switcher, then it lists Live site first, then each draft by name, with the current one marked.
- F5.2: Given the writer picks another draft, then it switches as today (edits saved first, preview restarts) and the editor shows that draft.

### F6: Send for review and Publish
`writer sends a draft for review, or publishes it → it merges into main, after approval when main is protected`

"Approved" means GitHub reports the pull request as approved: a greenlight in Reviews, or an approval on github.com.

- F6.1: Given a draft with no pull request, when the writer picks Send for review or Publish, then a sheet asks for a pull request title prefilled with the draft's name; confirming pushes the draft and opens the pull request with that title.
- F6.2: Given `main` is not protected (or orso can't tell), then Publish is available on the draft without a review: it opens the pull request if needed (F6.1) and merges it into `main`.
- F6.3: Given `main` is protected, then Send for review opens a ready-for-review pull request, and Publish stays disabled with "Needs approval" until it is approved; then Publish merges it.
- F6.4: Given a publish succeeds, then the draft leaves the switcher, the writer lands on Live site, and local `main` is fast-forwarded as in F1.1 (publish cleanup already does this).
- F6.5: Given GitHub refuses the merge, then the draft stays, and the writer sees GitHub's reason with a link to the pull request.

### F7: Existing tasks become drafts
`writer upgrades with open tasks → sees each of them as a draft`

An open task is what the task picker lists today: a `content/*` branch (or one orso marked as a task) not yet merged into `main`.

- F7.1: Given open tasks from an earlier version, when the writer opens the project after upgrading, then each is listed as a draft, named by its pull request's title if it has one, else by its branch name (today's naming), with its pull request kept.
- F7.2: Given the writer was on a task when they upgraded, then that draft is current.
- F7.3: The upgrade deletes or rewrites no branch, pull request or commit.

### F8: No "task" left in the product
`writer uses orso → never sees the word task`

- F8.1: Given the rendered text of the changes module, ProjectPage, ProjectRail, the command palette, the keyboard shortcut labels and the coach-mark tour, then none contains "task" or "tasks" (case-insensitive); a unit test checks each of them.
- F8.2: Given the assistant's git guide, then it says drafts start on their own and never asks the writer to create a task or change.
- F8.3: Given the mode switch at the left of the top bar (today "Reviews · My work"), then it reads "Reviews · Drafts".

## Approach

**Chosen: keep the branch model; change how drafts start and what they're called.** A draft is today's task: a `content/<slug>` branch plus an optional pull request, in the project's one checkout. Only the entry point changes. Today 5 web callers catch `CHANGE_REQUIRED` and open the naming sheet: ContentPanel, SettingsPanel, DesignPanel, and two places in ChatPanel. Each now calls one shared `ensureDraft(name)` in the changes store, which creates the draft once (a second call waits for the first) and retries the save. The daemon's 8 guards stay as they are. A draft's name is the existing change title; a rename is stored on the branch and read first. Reviews, Share preview and Get latest don't change.

Rejected:
- **Auto-create inside the daemon's 8 guards.** Each guard would branch on its own and race the assistant mid-turn. It's harder to test, and the web retry already exists.
- **One draft at a time.** Simpler, but the interview chose several drafts (see Clarifications).
- **A worktree per draft.** It would allow editing two drafts side by side, but it changes the preview, the assistant's checkout and Get latest, and switching doesn't need it.
- **A "+ N more" suffix on names.** It needs a diff per draft on every list load; dropped for now.

Shapes:

```go
// wails/changes: POST /api/changes (CHANGED) — title becomes optional.
type createReq struct {
	Title *string `json:"title"` // empty → "New draft"; the branch name comes from it (F4.5)
}

// wails/changes: PATCH /api/changes/{branch} (NEW) — rename a draft (F4.3, F4.4).
type renameReq struct {
	Title string `json:"title"` // stored on the branch; read before the branch-derived title
}
// Change.Title (existing) is the draft's name: the stored rename, else the PR title, else the branch-derived title.
```

```ts
// web/src/modules/changes/store.ts (CHANGED)
ensureDraft(name: string): Promise<void>        // NEW: replaces opening NewChangeDialog on CHANGE_REQUIRED; single-flight (F2.4)
newDraft(): Promise<void>                       // NEW: F3
renameDraft(branch: string, name: string): Promise<void> // NEW: F4.4
```

Project open (F1.1) runs the fast-forward that publish cleanup already uses; the plan decides where it's triggered.

## Out of scope

- Editing two drafts side by side (a worktree per draft).
- Changing how Reviews, greenlight or send back work for the reviewer.
- Renaming branches when a draft is renamed.
- Local-only projects keep saving on `main` when no draft is open.
- Removing empty drafts on their own (for example, a chat that changed nothing); the writer can delete them as today.
- Help docs beyond replacing "task" with "draft" where the flow is the same; new screenshots ship with the release.

## Open questions

- **The word "draft" already means two things in orso.** A pull request can be a "Draft" (with a "Back to draft" action in the status menu), and a post can have a draft status (a "Draft" badge in the entry list). Recommended: keep "draft" for this feature, remove "Back to draft" (Send for review replaces that step), show a shared-but-not-sent pull request as "Preview shared", and leave the post status badge as is, since it lives in the entry list. Alternative: call these "edits" or "versions" instead.

## Clarifications

- Q: How many drafts at once? → A: Several, switchable.
- Q: Is review still needed? → A: Yes. Open project pulls `main`; work on drafts; Send for review; if `main` has a protection rule the writer can't publish until it's approved, otherwise they can publish directly; after publishing, pull from GitHub again.
- Q: Where does the pull request title come from? → A: Asked when the pull request opens, prefilled.
- Q: How are drafts named? → A: Automatically, from what started them; renamable.
- Q: How do you start another draft? → A: A New draft item in the UI, always cut from `main`.
- Q: What happens to existing tasks? → A: All open tasks become drafts; the current one stays current.

The "What changes" table and this Clarifications list are added to the template on purpose, for the gate reader.

## Release notes

Tasks are gone. Just start editing: orso keeps your edits on a draft until you publish, and you can keep several drafts open and switch between them.
