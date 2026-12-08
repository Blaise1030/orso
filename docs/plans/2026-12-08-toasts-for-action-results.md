# Toasts for the result of an action: slice plan

- Status: approved (2026-12-08)
- Spec: [docs/specs/2026-12-08-toasts-for-action-results.md](../specs/2026-12-08-toasts-for-action-results.md)
- Parent: #218
- Integration: every slice goes straight to `main`. Each moves one message and is safe to ship alone, so there is no integration branch ([branching.md](../conventions/branching.md)).

Six slices, split by flow and by owner. They touch different modules and share no code, so none depends on another and up to 3 can run at once. Slice 1 is the first to merge by convention only: it writes the rule the others follow.

```
S1 plugin connected + the rule      S4 content save and media
S2 settings save                    S5 conflict actions
S3 design save                      S6 approve / send back
```

**Rules for every slice**
- **The code that owns the action shows the toast, in the failure path.** That is the store where there is one (`settings`, `design`, `content`, `changes`, `review/queries.ts`, as `assistant/store.ts` does today) and the component where there is not (`PluginsPanel.vue`, `MediaLibrary.vue`).
- **A load failure keeps its inline `error`.** That includes a background reload that fails while a document is open. Only a failure of what the designer just did becomes a toast.
- **Toast text:** the title names what failed in a few words ("Couldn't save settings"); the description carries the reason. The time is Nuxt UI's default.
- **Toast ids** are `<module>-<action>` constants, for example `plugins-connect`, `settings-save`. A later success dismisses the failure toast of the same id. Settings and design never share one. Ignore a failure that arrives after a project switch (the store's `generation` check).
- **Tests:** replace `@/lib/toast` with a spy, as `assistant/store.test.ts` does. Each slice proves (a) its toast, (b) its **stays-inline** case, and (c) that a repeat failure reuses the id (F3.5 is owned by S2; the others assert it too).
- **Removing an inline box** means deleting it and its `data-testid`, then fixing every test and e2e spec that read it. Search `web/src` and `e2e` for each id. An e2e `toHaveCount(0)` on a deleted id passes for the wrong reason: rewrite it to assert what the designer sees (no toast, or the field errors).
- **Help docs:** before the PR, run `finding-help-docs-drift` for the area's article and say "no article reads this" or fix it (`ownership.md`, definition of done).

## Criteria coverage

| Slice | Criteria |
|---|---|
| S1 | F1.1, F1.2, F4.1 |
| S2 | F2.1, F2.3, F2.4, F3.5 |
| S3 | F2.2 |
| S4 | F3.2, F3.3 |
| S5 | F3.1 |
| S6 | F3.4 |

All 12 spec criteria (F1.1, F1.2, F2.1 to F2.4, F3.1 to F3.5, F4.1) are covered once. S3 also checks that the design panel behaves as F2.3, F2.4 and F3.5 say, but those criteria are owned by S2.

## Slice 1: Connect a plugin and see a toast

- Tracker: #219
- Depends on: none
- Flow: Designer connects a plugin → sees a toast "Connected — applies to new chats", not a green box in the panel
- Acceptance criteria:
  - F1.1: Given a plugin connects, then a success toast says "Connected — applies to new chats" and the panel shows no inline success box.
  - F1.2: Given the designer connects another plugin right after, then the toast is replaced, not stacked.
  - F4.1: `web/src/lib/AGENTS.md` states the rule from "What moves and what stays" in a few lines, with the test: "Is it about something the designer just did, and it is over? Toast. Does it stay true, or sit where they must fix or retry? Inline."
- End-to-end test: `e2e/specs/plugins/plugins.spec.ts`: connect a plugin and read the toast text (it used the `plugins-connected` box at line 41).
- Unit tests: F1.1 and F1.2 in `PluginsPanel.test.ts`: the success toast, the same id on a second connect, the inline box gone. The box used to clear on a project change, on starting another connect and on disconnect (tests at lines 89 to 111): the toast is dismissed on a project change and on disconnect, and those tests are updated to say so. F4.1: no test; a reviewer reads the line.
- Touches: `web/src/modules/plugins/PluginsPanel.vue`, its test, `e2e/specs/plugins/plugins.spec.ts`, `web/src/lib/AGENTS.md`, and `site/src/content/helpDocs/en/plugins.md` if it needs a change
- Owner: whoever `.github/CODEOWNERS` lists for `plugins` (`ownership.md` has no team for it) · Shared seams: `web/src/lib/AGENTS.md` (Platform). Check whether CI treats a change there as shared and runs the full suite; if so, say so in the PR.
- Not in this slice: every failure toast (S2 to S6)
- Done when: every criterion except F4.1 has a passing test, F4.1's line is in the file, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 2: A failed settings save shows a toast

- Tracker: #220
- Depends on: none
- Flow: Designer saves settings and it fails → sees an error toast; the form and their edits stay
- Acceptance criteria:
  - F2.1: Given a save in Settings fails with a document open, then an error toast shows the reason and no inline error line shows. Their unsaved edits stay.
  - F2.3: Given the settings or design file could not be loaded at all (no document), then the error shows in the panel, as today.
  - F2.4: Given a save failed and the designer then saves successfully, then the failure toast closes.
  - F3.5: Given the same action fails twice, then there is one toast with the latest reason, not two.
- End-to-end test: `e2e/specs/settings/save-failure.spec.ts` (new, with its CODEOWNERS line in the same PR): fail the settings save request, press save, see the error toast and the unsaved edit still in the form; save again successfully and see the toast close.
- Unit tests: in `settings/store.test.ts` and `SettingsPanel.test.ts`: F2.1 (a failed `write` toasts and leaves `error` unset); F2.3 (a failed load, and a failed background reload with a document open, still set `error` and show inline); F2.4 (a successful `write` dismisses `settings-save`); F3.5 (two failed saves, one id). `recordFailure` is told whether the failure was a save or a load.
- Touches: `web/src/modules/settings/store.ts`, `SettingsPanel.vue`, their tests, a new e2e spec, `.github/CODEOWNERS`
- Owner: Sites & onboarding · Shared seams: `.github/CODEOWNERS` (Platform)
- Not in this slice: the design panel (S3). The `window.confirm` prompts stay. A parse error thrown before the save request is sent is not recorded today and stays so.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 3: A failed design save shows a toast

- Tracker: #221
- Depends on: none
- Flow: Designer saves the design and it fails → sees an error toast; the form and their edits stay
- Acceptance criteria:
  - F2.2: Same for the Design panel.
- End-to-end test: none new: the flow is a failed request on a panel with no e2e spec today, and S2's spec covers the same mechanism. The design store and panel tests carry it (stated here so a reviewer sees the choice).
- Unit tests: in `design/store.test.ts` and `DesignPanel.test.ts`: F2.2 (a failed `write` toasts with a `design-save` id, `error` unset, edits kept), plus the same stays-inline (a failed load or background reload), dismiss-on-success and repeat-failure behaviour as S2.
- Touches: `web/src/modules/design/store.ts`, `DesignPanel.vue`, their tests
- Owner: Editing · Shared seams: none
- Not in this slice: settings (S2). The `window.confirm` prompts stay.
- Done when: every criterion above has a passing test, the required checks are green, and the PR links this item

## Slice 4: A failed content save or image upload shows a toast

- Tracker: #222
- Depends on: none
- Flow: Designer saves content or uploads an image and it fails → sees an error toast
- Acceptance criteria:
  - F3.2: Given saving or reloading content fails for a reason that is not a field problem, then an error toast shows the reason. Given the save fails because fields are invalid, then the field errors show inline, as today.
  - F3.3: Given an image upload or removal fails, then an error toast shows the reason. Given the library fails to load, then the message stays in the panel.
- End-to-end test: `e2e/specs/content/content-editor.spec.ts`: fail the save request and see the error toast; make the draft invalid and see the field errors inline with no toast. `media-library.spec.ts` and `field-types.spec.ts` assert `content-save-error` / `media-error` with `toHaveCount(0)`: rewrite them to assert what the designer sees.
- Unit tests:
  - F3.2 in `content/store.test.ts` and `ContentPanel.test.ts`. A plain failure (a message, or `compare` or `reload` failing) toasts. The two field paths keep the inline banner and toast nothing: a client-side `INVALID_DRAFT` (set with `fieldErrors` by `checkDraft`), and a server error whose details carry field paths (`recordFailure`).
  - F3.3 in `mediaStore.test.ts` and `MediaLibrary.test.ts`: `MediaLibrary.vue` toasts when an upload or removal it started fails, and shows only a load failure in the panel.
  - `mediaStore.error` stays set, because `FrontmatterForm.vue` (a file field) and `ImageDialog.vue` read it and show it next to their input. A test in `FrontmatterForm.test.ts` and `ImageDialog.test.ts` proves a failed upload from those still shows inline with no toast.
- Touches: `web/src/modules/content/store.ts`, `ContentPanel.vue`, `MediaLibrary.vue`, `mediaStore.ts` (a separate load error for the panel), their tests, `FrontmatterForm.test.ts`, `ImageDialog.test.ts`, `e2e/specs/content/`
- Owner: Editing · Shared seams: none
- Not in this slice: the `window.confirm` prompts in `content/store.ts`
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 5: A failed conflict action shows a toast

- Tracker: #223
- Depends on: none
- Flow: Designer resolves or abandons in the conflict view and it fails → sees an error toast; the conflict view stays as it was
- Acceptance criteria:
  - F3.1: Given resolving or abandoning in the conflict view fails, then an error toast shows the reason and the conflict view stays as it was.
- End-to-end test: `e2e/specs/changes/conflicts.spec.ts` (or the existing conflict spec there): fail the resolve request, see the error toast and the conflict still open.
- Unit tests: F3.1 in `changes/store.test.ts` and `ConflictView.test.ts`. Three of the four `conflictError` paths are actions and toast: choosing a file's side, finishing, and abandoning. The fourth, opening the conflict (`openConflict`), is a load: it keeps `conflictError` and the inline line, and a test proves it.
- Touches: `web/src/modules/changes/store.ts`, `ConflictView.vue`, their tests, `e2e/specs/changes/`
- Owner: Tasks & publishing · Shared seams: none
- Not in this slice: the preview-frame errors in the conflict view (they stay inline)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 6: A failed approve or send-back shows a toast

- Tracker: #224
- Depends on: none
- Flow: Designer approves or sends back a task and it fails → sees an error toast
- Acceptance criteria:
  - F3.4: Given approving or sending back a task fails with the dialog closed, then an error toast shows the reason. Given the failure is "This task was updated since you opened it", then it stays inline. With the dialog open, the error stays in the dialog.
- End-to-end test: `e2e/specs/review/` (name the existing spec it joins): fail the approve request and see the error toast; make the task move on and see "This task was updated since you opened it" inline.
- Unit tests: F3.4 in `ReviewChange.test.ts` (and `queries.test.ts` if the store changes). `decide()` in `review/queries.ts` does not know whether the dialog is open (`sendingBack` is a component ref), so the component decides: on a failed `decide` with `!sendingBack` and not `head_moved`, `ReviewChange.vue` toasts; `decideError` stays set for the dialog and for the `head_moved` line. Three tests: toast with the dialog closed, `head_moved` inline, dialog-open error in the dialog.
- Touches: `web/src/modules/review/ReviewChange.vue`, `queries.ts` only if needed, their tests, `e2e/specs/review/`
- Owner: Review & collaboration · Shared seams: none
- Not in this slice: the screenshot queue error (stays inline)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Deployment

Merge only (⚠️ confirm the Deployment rule): these are web UI changes in the app, and merging ships them with the next release. No slice needs a manual step.
