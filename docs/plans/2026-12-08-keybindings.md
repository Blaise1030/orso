# Keybindings: slice plan

- Status: approved (2026-12-08)
- Spec: docs/specs/2026-12-08-keybindings.md
- Parent: #233
- Deploy item: #239

The registry goes in first and serves defaults only. Slices 3 and 4 both depend on slice 2 and run in parallel; they share no file in `web/src/lib/` (slice 1 owns `keybindings.ts` and `keybindingDispatch.ts`, slice 4 adds `keybindingOverrides.ts`). Slice 5 comes last because it needs the editor to have something to save. Each slice is one flow; none is a layer on its own. The plan adds no layer or port, so `docs/architecture.md` is not touched.

Criteria coverage (31 of 31, each in one slice): F1.1–F1.7 → 1 · F2.1–F2.6 → 2 · F3.1–F3.3 → 3 · F4.1–F4.9 and F4.15 → 4 · F4.10–F4.14 → 5.

## Slice 1: Existing shortcuts run from one registry

- Tracker: #234
- Depends on: none
- Flow: Designer presses ⌘K, ⌘,, ⇧⌘O or, on App settings, ⌘F → sees what they saw before
- Acceptance criteria:
  - F1.1: Given the registry holds its defaults, when the designer presses Mod+K, Mod+, or Mod+Shift+O, then the palette opens, App settings opens, or the Projects page opens as today.
  - F1.2: Given the designer is on App settings, when they press Mod+F, then the settings search box is focused and the browser's own find does not open. Given they are on another page, the app does not handle Mod+F and the browser's find works as normal.
  - F1.3: Given the code editor or terminal has focus, when the designer presses Mod+K, then the palette still opens.
  - F1.4: Given the desktop app, when the designer opens the orso menu, then Projects and Settings… are still there and still open their pages when clicked (they dispatch the same events as today), and they show no accelerator (a Rust test checks the menu table carries none). The web registry handles the keys, so a rebound key is not shadowed by the native menu. If the webview isn't focused, the key does nothing and the menu click still works.
  - F1.5: Given an action has no binding, when the designer presses its old key, then nothing happens.
  - F1.6: Given the designer holds a bound key down, then the action runs once, not on every key repeat. Given an input method (IME) is composing text, then no action runs.
  - F1.7: Given a key has no handler mounted (for example Mod+N on the Projects page), then the app does not cancel the key, so the browser's own behaviour is unchanged.
- End-to-end test: e2e/specs/settings/keybindings-registry.spec.ts: open App settings with Mod+, then press Mod+F and see the settings search focused; press Mod+K and see the palette; press Mod+Shift+O and land on Projects.
- Unit tests: vitest beside the source for F1.1–F1.3 and F1.5–F1.7, and a Rust test beside `APP_MENU_ITEMS` in `src-tauri/src/main.rs` for F1.4 (its click-through is the unchanged event dispatch)
- Touches: `web/src/lib/keybindings.ts` (pure: action table, defaults, key string parse/format/match, in-memory override API `setBinding`/`clearBinding`/`resetBinding`, binding lookup and hint formatter), `web/src/lib/keybindingDispatch.ts` (Vue-bound: one capture-phase `useEventListener` dispatcher, handler registration where the last registered handler wins, ignores key repeat and IME, cancels a key only when a handler ran), `lib/desktop.ts` (`isMacPlatform()`), `App.vue`, `CommandPalette.vue`, `AppSettingsPage.vue`, `src-tauri/src/main.rs` (`APP_MENU_ITEMS` drops its accelerator field, plus a Rust test that it carries none), one line in `web/src/lib/AGENTS.md`
- Owner: Sites & onboarding (settings page), Platform  ·  Shared seams: `web/src/lib/` (new registry), `src-tauri/` (Platform review needed)
- Not in this slice: New project shortcuts (slice 2), hints (slice 3), saving overrides and the editor (slices 4, 5). The override API here is in memory only, so F1.5 is proved by unbinding in a unit test. This is the walking skeleton.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 2: Switch around a project from the keyboard

- Tracker: #235
- Depends on: 1
- Flow: Designer presses Mod+1, Mod+N, Mod+J or Mod+Shift+R inside a project → sees the tab, new-task dialog, chat or view change
- Acceptance criteria:
  - F2.1: Given a project is open in My work, when the designer presses Mod+1 … Mod+6, then Preview, Content, Design, Code, Plugins or Project settings opens.
  - F2.2: Given a project is open (in My work or Reviews), when the designer presses Mod+N, then the New task dialog opens.
  - F2.3: Given a project is open and the chat is available (the docked chat toggle or the floating chat button is on screen), when the designer presses Mod+J, then the chat shows if it was hidden and hides if it was shown. Given the chat is not available (the project needs setup, the view is Reviews, or the tab has no chat), then nothing happens.
  - F2.4: Given a project is open, when the designer presses Mod+Shift+R, then the view switches between My work and Reviews.
  - F2.5: Given no project is open (the Projects page or App settings), when the designer presses a project shortcut (F2.1 to F2.4), then nothing happens.
  - F2.6: Given the project is in Reviews, when the designer presses a "Go to" key, then nothing happens.
- End-to-end test: e2e/specs/preview/project-shortcuts.spec.ts: open a project, press Mod+2 and see Content, Mod+N and see the New task dialog, Mod+J twice and see the chat hide then show, Mod+Shift+R and see Reviews, then Mod+1 in Reviews and see no change; on the Projects page, Mod+N does nothing.
- Unit tests: vitest beside the source for each criterion
- Touches: `ProjectPage.vue` (registers the handlers while mounted), `ProjectRail.vue`, `web/src/modules/changes/` (`index.ts` exports one shared New task open state, used by `TaskActions.vue` and by the palette in `CommandPalette.vue`), `web/src/lib/keybindings.ts` (new action ids and defaults; the six tab actions come from `DEFAULT_TAB_ORDER`/`HIDDEN_TABS`)
- Owner: Sites & onboarding, Tasks & publishing, Platform  ·  Shared seams: `web/src/lib/` (Platform review needed)
- Not in this slice: Hints (slice 3). The editor (slice 4). The chat panel's own New task dialog stays as it is.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, the help articles are checked with `finding-help-docs-drift`, and the PR links this item

## Slice 3: See a key where the action is

- Tracker: #236
- Depends on: 2
- Flow: Designer hovers a tab or a header control, or opens the palette → sees the key
- Acceptance criteria:
  - F3.1: Given an action has a binding, when the designer hovers a control that runs it (a rail tab other than the active one, which has no tooltip today; the New task button, shown on the live site; the chat toggle; the My work/Reviews switch), then its tooltip or title shows the binding (⌘1, ⇧⌘R; Ctrl+1 and so on outside macOS).
  - F3.2: Given the palette lists an action that has a binding, then the row shows the binding.
  - F3.3: Given the designer changes a binding, then tooltips and palette rows show the new one without a reload. An action with no binding shows none.
- End-to-end test: e2e/specs/preview/shortcut-hints.spec.ts: hover the Content tab while another tab is active and see ⌘2 in its tooltip; open the palette and see New task's key on its row.
- Unit tests: vitest and component tests, one per criterion
- Touches: `ProjectRail.vue` (tab tooltips; the My work/Reviews `SegmentedControl` gets a `title`), `ProjectPage.vue` (chat toggle tooltip), `TaskActions.vue` (New task tooltip), `CommandPalette.vue` (row suffix by action id, via `UKbd`)
- Owner: Sites & onboarding, Tasks & publishing  ·  Shared seams: none (Platform review needed)
- Not in this slice: Changing a binding from Settings (slice 4). F3.3 is proved by calling the registry's `setBinding` from slice 1.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 4: Edit keybindings in Settings

- Tracker: #237
- Depends on: 2
- Flow: Designer opens App settings → Keybindings, picks an action, presses a new key → sees it saved and working
- Acceptance criteria:
  - F4.1: Given App settings, then a Keybindings section lists every action in the table above. Each row shows the action's label and binding, with Change, Clear and Reset buttons; Reset is enabled only when the binding differs from the default. A Reset all button sits at the top of the section.
  - F4.2: Given the designer chooses Change on an action, when they press a key combination that is allowed, then that is its binding, it is saved, and it works at once.
  - F4.3: Given the designer is recording a key, when they press Esc, then recording stops and the binding is unchanged.
  - F4.4: Given the designer is recording and presses a refused combination (no Mod, Ctrl or Alt, or a reserved key), then it is refused with a short reason and recording continues.
  - F4.5: Given the new key is already another action's binding (in any scope), then Settings names that action and offers Replace or Cancel. Replace gives the key to this action and sets the other to none. Cancel changes nothing.
  - F4.6: Given the designer chooses Clear, then the action has no binding.
  - F4.7: Given the designer chooses Reset on an action, or Reset all, then the default returns. If another action now holds that default key, Reset behaves as Replace: it names that action and asks first, and Replace sets the other to none. Reset all asks nothing: every action returns to its default.
  - F4.8: Given overrides are saved, when the app starts, then the bindings are as saved. A saved value that is no longer valid (an unknown action, an unreadable key string, or a refused key) is ignored and that action uses its default. If two saved actions hold the same key, the one earlier in the table above keeps it and the other has none.
  - F4.9: Given a key is being recorded, then no action runs from that key press, including the one being rebound.
  - F4.15: Given the designer records Alt+K or Mod+Shift+1, then it is shown as ⌥K or ⇧⌘1 (Alt+K or Ctrl+Shift+1 off macOS), is saved, and works by that key.
- End-to-end test: e2e/specs/settings/keybindings-editor.spec.ts: open Keybindings, Change New task, press Mod+Shift+K and see it listed and working in a project; Change Projects to Mod+K and see the Replace prompt naming the palette, choose Replace; Reset all and see the defaults. Read back after a reload from local storage.
- Unit tests: vitest beside the source, one per criterion; help articles checked with `finding-help-docs-drift`
- Touches: `web/src/modules/settings/` (Keybindings section, recorder, validation, conflict logic, `index.ts`), `AppSettingsPage.vue`, `web/src/lib/keybindingOverrides.ts` (parse saved overrides with the F4.8 rules, local cache via `readPref`/`writePref`), `lib/keybindingDispatch.ts` (a `suspend` flag the recorder sets so F4.9 holds)
- Owner: Sites & onboarding (settings), Platform  ·  Shared seams: `web/src/lib/` (Platform review needed)
- Not in this slice: Surviving a desktop relaunch and the daemon (slice 5). Slice 4 alone resets on every desktop launch, so it must not be released without slice 5 (see Deployment).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, the help articles are checked with `finding-help-docs-drift`, and the PR links this item

## Slice 5: Keep keybindings across desktop launches

- Tracker: #238
- Depends on: 4
- Flow: Designer relaunches the desktop app → sees their keybindings still in place
- Acceptance criteria:
  - F4.10: Given the desktop app is relaunched (a new origin, so empty local storage), when it starts, then the bindings are the saved overrides from the daemon, not the defaults.
  - F4.11: Given the daemon can't be reached to load or save, then the bindings stay as the local copy and a failed save shows an error toast ([web/src/lib/AGENTS.md](../../web/src/lib/AGENTS.md) rule: a result of an action is a toast).
  - F4.12: Given local overrides exist and the daemon has none (a launch after an earlier failed save), when the app starts, then the local overrides are sent to the daemon. Given the daemon has overrides, they replace the local copy.
  - F4.13: Given the designer changes a binding before the daemon's copy has loaded, then their change is kept and saved, and the later load does not overwrite it.
  - F4.14: Given the daemon is sent overrides that are not a map of action id → key string or `null`, or hold more than 100 entries, or exceed 8 KB, then it answers 400 and keeps the saved file.
- End-to-end test: e2e/specs/settings/keybindings-persist.spec.ts: rebind New task, clear local storage (a new origin), reload, and see the rebound key still work; make the save fail and see an error toast.
- Unit tests: vitest for the client load/push/race (F4.10–F4.13), Rust integration tests in `tests/settings/` for the route (F4.14), and Rust unit tests beside `setup_prefs.rs`
- Touches: `src/setup_prefs.rs` (a reader and writer for a JSON map beside the list ones), `src/settings/http/setup.rs` (`GET`/`PUT /api/setup/keybindings` with the F4.14 checks), `src/http/mod.rs` (route), `tests/settings/` (integration test: empty file, round trip, malformed body → 400) and a route row in `docs/conventions/testing.md`, `web/src/core/api.ts` and `core/types.ts`, `web/src/lib/keybindingOverrides.ts` (load at start, push local up when the daemon is empty, a change made before the load wins, as `connectTabOrder` does for the rail), the Keybindings section (error toast on a failed save)
- Owner: Sites & onboarding (handlers), Platform (`http/mod.rs`, `api.ts`, `setup_prefs.rs`)  ·  Shared seams: `web/src/core/api.ts`, `src/setup_prefs.rs`, `src/http/mod.rs` (Platform review needed)
- Not in this slice: Nothing else; this closes the spec.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Deployment

Merging ships the web UI inside the daemon and the desktop app with the next release. There is no migration, flag or config; the daemon creates the preference file on the first save and a missing file reads as "no overrides". One rule orders the release:

1. [ ] Release only when slices 4 and 5 are both merged (the Keybindings editor from slice 4 would lose its bindings on every desktop launch without slice 5's daemon copy). The slice 4 PR's `Deploy:` section says so.
2. [ ] Check after the release: in the desktop app, rebind New task, quit and reopen, and the binding is still there. To roll back, revert the release; the preference file is ignored by older builds.
