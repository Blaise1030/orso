# Toasts for the result of an action

- Status: approved (2026-12-08)
- Tracker: #218
- Areas: `web/src/modules/` (`plugins`, `settings`, `design`, `changes`, `content`, `review`), each with its tests, and `e2e/specs/plugins/`. One line in `web/src/lib/AGENTS.md` (shared, owned by Platform: **Platform review needed** for that file). `web/src/lib/toast.ts` is used as it is. A module's own `AGENTS.md` changes only if its rules change.

## Problem

When the designer does something and it finishes, the result sometimes shows as a coloured box inside the panel: a green "Connected — applies to new chats", or a red error line above the form. The box pushes the layout down, stays until something else clears it, and looks different in each panel. The app already has a toast for this (`@/lib/toast`: top centre, used 71 times). The same kind of message, a result, should use it. Today that is one success message and the failures listed below.

## Words used here

| Term | Means |
|---|---|
| Result message | A message about something the designer just did that has finished, worked or failed. It is true for a moment |
| Toast | The app's `toast.success` / `error` from `@/lib/toast`. It closes itself after Nuxt UI's default time (5 seconds) and can be replaced by a later toast with the same id |
| Inline | A box or line in the panel itself (`UAlert`, or a red `role="alert"` line) |
| Composer | A box where the designer types something to send: the chat message box, the comment box on the preview canvas |

## What moves and what stays

A message moves to a toast when it is a result message that sits **away from what the designer would fix**, in a panel-level box. These stay inline:

- **Next to an input, or in a box they retry in:** field errors, errors in an open dialog, popover or composer (chat and comments included), and a queue or list kept for another try.
- **A state that stays true:** read-only, changed on disk, a merge conflict, "this task was updated since you opened it", protection hint, update notice, daemon unreachable, a preview that has crashed, progress and loading.
- **A panel that failed to load:** the message stays where the content would be, with its Retry where it has one.

The canvas-comments error in the composer (F1.7 of `2026-12-06-canvas-comments.md`) stays inline for this reason.

The audit read all 45 `UAlert` tags and all 46 `role="alert"` lines in `web/src`. Six messages move:

| # | Today | Becomes |
|---|---|---|
| 1 | Plugins: green "Connected — applies to new chats" (`PluginsPanel.vue`) | `toast.success` |
| 2 | Settings: error after saving (`SettingsPanel.vue`, `settings/store.ts`) | `toast.error` |
| 3 | Design: error after saving (`DesignPanel.vue`, `design/store.ts`) | `toast.error` |
| 4 | Changes: a conflict action failed (`conflictError`: resolve and abandon, `ConflictView.vue`, `changes/store.ts`) | `toast.error` |
| 5 | Content: a failed save or reload that is not a field problem (`saveError`, `ContentPanel.vue`), and a failed image upload or removal (`MediaLibrary.vue`, `mediaStore.ts`) | `toast.error` |
| 6 | Review: approve or send back failed with the dialog closed (`decideError`, `ReviewChange.vue`), except "This task was updated since you opened it" | `toast.error` |

## Considered, and staying inline

These four fit the "result" idea, but each sits where the designer retries, or the state stays true. The default is to leave them. Tell me if you want any moved.

| Message | Why it stays |
|---|---|
| Chat: the send error with Sign in / Set up (`ChatPanel.vue`) | A composer error: the draft stays and they send again. Moving it also needs a toast that stays and carries the buttons |
| Projects: a repo that failed to open (`RepoBrowser.vue`) | Sits under the list they pick from, so they pick again |
| Review: the screenshot queue's send error (`ShotQueue.vue`) | The queue is kept in its popover for another try |
| Preview: Restart failed (`PreviewPanel.vue`) | The crashed state stays on screen, and the message explains it |

## Flows

### F1: Connect a plugin
`Designer connects a plugin → sees a toast "Connected — applies to new chats", not a green box in the panel`

- F1.1: Given a plugin connects, then a success toast says "Connected — applies to new chats" and the panel shows no inline success box.
- F1.2: Given the designer connects another plugin right after, then the toast is replaced, not stacked.

### F2: Settings and design save
`Designer saves settings or the design and it fails → sees an error toast; the form and their edits stay`

- F2.1: Given a save in Settings fails with a document open, then an error toast shows the reason and no inline error line shows. Their unsaved edits stay.
- F2.2: Same for the Design panel.
- F2.3: Given the settings or design file could not be loaded at all (no document), then the error shows in the panel, as today.
- F2.4: Given a save failed and the designer then saves successfully, then the failure toast closes.

### F3: Other actions that fail
`Designer resolves a conflict, saves content, uploads an image or approves a task and it fails → sees an error toast`

- F3.1: Given resolving or abandoning in the conflict view fails, then an error toast shows the reason and the conflict view stays as it was.
- F3.2: Given saving or reloading content fails for a reason that is not a field problem, then an error toast shows the reason. Given the save fails because fields are invalid, then the field errors show inline, as today.
- F3.3: Given an image upload or removal fails, then an error toast shows the reason. Given the library fails to load, then the message stays in the panel.
- F3.4: Given approving or sending back a task fails with the dialog closed, then an error toast shows the reason. Given the failure is "This task was updated since you opened it", then it stays inline. With the dialog open, the error stays in the dialog.
- F3.5: Given the same action fails twice, then there is one toast with the latest reason, not two.

### F4: The rule is written down
`A developer adds a new result message → finds when to use a toast and when to stay inline`

- F4.1: `web/src/lib/AGENTS.md` states the rule from "What moves and what stays" in a few lines, with the test: "Is it about something the designer just did, and it is over? Toast. Does it stay true, or sit where they must fix or retry? Inline."

## How it works (decisions, so the criteria are testable)

- **Who shows the toast:** the code that owns the action, in its failure path: the store where there is one (as the assistant store already does), the component where there is not (the plugins panel and the media library). A store sets its inline `error` only for a load failure, including a background reload. This is how F2.1 and F2.3 differ: `settings/store.ts` and `design/store.ts` put a failed save in a toast and a load failure in `error`. In `content/store.ts` a field problem sets `fieldErrors` and a banner, and stays inline; any other failure toasts. `mediaStore.ts` keeps its one `error` for the callers that show it next to an input (a file field, the image dialog); the media library toasts the failures of upload and removal it starts, and shows only a load failure in its panel.
- **Toast ids:** one constant per action, named `<module>-<action>`, for example `plugins-connect`, `settings-save`, `design-save`, `content-save`. A repeat replaces the toast (F1.2, F3.5), and a later success dismisses the failure (F2.4). Settings and design never share an id.
- **No new code outside `modules/`.** `@/lib/toast` is used as it is.

## How each is tested

| Flow | Level |
|---|---|
| F1 to F3 | vitest next to each store or component, with `@/lib/toast` replaced by a spy: make the failure, check the toast call (kind, text, id) and that the inline element is gone |
| The stays-inline halves (F2.3, F3.2, F3.3, F3.4) | vitest: the same module's other failure still shows inline |
| F1.1 | The e2e spec that read the `plugins-connected` box now reads the toast text |
| F4 | A reviewer reads the `AGENTS.md` line; no test |

## Out of scope

- Everything under "stays inline" and "Considered, and staying inline", even where it is a `UAlert` today.
- `window.confirm("Discard unsaved … changes?")` in three stores (six calls: `settings`, `design`, `content`). These ask a question; they are not a result message. A confirmation dialog is its own change.
- The look, time and position of toasts.
- Restyling alerts that stay.

## Open questions

- Default chosen: the four messages in "Considered, and staying inline" stay. Say which, if any, should move. Chat's also needs a toast that stays until closed and carries the Sign in / Set up button.

## Release notes

Results of your actions, such as connecting a plugin, or a settings, design or content save that fails, now show as a short toast at the top of the window instead of a box inside the panel.
