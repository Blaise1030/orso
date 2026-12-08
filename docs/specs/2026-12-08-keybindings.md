# Keybindings

- Status: approved (2026-12-08)
- Tracker: #233
- Areas: `web/src/lib/` (new registry and binding lookup), `web/src/app/` (`App.vue`, `CommandPalette.vue`, `ProjectRail.vue`, `ProjectPage.vue`), `web/src/modules/settings/` (new Keybindings section, with the recording and conflict logic), `web/src/modules/changes/` (a shared New task open state), `web/src/core/api.ts`, `src/setup_prefs.rs`, `src/settings/http/setup.rs`, `src/http/mod.rs` and `tests/settings/` (saving overrides, see "Where overrides are saved"), `src-tauri/src/main.rs` (native menu accelerators), `e2e/specs/settings/` and `e2e/specs/preview/`. No layer or port is added, so `docs/architecture.md` is not touched; `web/src/lib/AGENTS.md` gets one line for the registry.
- Platform review needed: `web/src/lib/` (shared), `web/src/core/api.ts`, `src/setup_prefs.rs`. Owners: [ownership.md](../conventions/ownership.md).

## Problem

The designer can do most things by mouse only. The few shortcuts that exist (⌘K, ⌘,, ⇧⌘O, ⌘F in Settings) are hand-written `keydown` listeners in three files, so they can't be listed, changed or kept from clashing. A designer who lives on the keyboard has no way to switch tabs or start a task, and no way to change a key that clashes with their other tools.

## Words used here

| Term | Means |
|---|---|
| Action | A named thing a shortcut does, such as "New task". Each has an id, a label, and a default key |
| Binding | The key combination an action has now: its default, the designer's override, or none |
| Mod | ⌘ on macOS, Ctrl elsewhere |
| Override | A binding the designer chose in Settings. Stored as a JSON map of action id → key string (for example `"Mod+Shift+O"`) or `null` for none. Letters and digits are matched on `KeyboardEvent.code` (so Alt or Shift doesn't change the key: Alt+K is K, not "˚"); other keys such as `,` are matched on `KeyboardEvent.key` |
| Task | What the UI calls a change: the unit of work the designer edits on and sends for review ("New task" button) |
| My work / Reviews | The two views of a project, switched by the control in the project header. My work holds the editing tabs; Reviews holds the review queue |
| Rail | The row of project tabs (Preview, Content, Design, Code, Plugins, Project settings). The designer can reorder it. Review and History exist as pages but are not rail tabs (`HIDDEN_TABS` in `web/src/lib/tabOrder.ts`) |
| Chat | The agent chat panel, docked or floating |
| Palette | The command palette that ⌘K opens |
| Daemon | The orso background process the UI talks to; it keeps app-wide preferences on disk |
| Fixed key | A key that belongs to one component and is not in the registry: Mod+Enter to send, Esc to close, arrow-key list navigation, Alt+↑/↓ to reorder lists, and the Preview comment keys (bare letters) |

## Actions and default keys

| Action | Default (Mac / other) | Where it works |
|---|---|---|
| Command palette | ⌘K / Ctrl+K | everywhere |
| App settings | ⌘, / Ctrl+, | everywhere |
| Projects | ⇧⌘O / Ctrl+Shift+O | everywhere |
| Search settings | ⌘F / Ctrl+F | on the App settings page |
| New task | ⌘N / Ctrl+N | inside a project |
| Show or hide chat | ⌘J / Ctrl+J | inside a project |
| Switch between My work and Reviews | ⇧⌘R / Ctrl+Shift+R | inside a project |
| Go to Preview, Content, Design, Code, Plugins, Project settings | ⌘1 to ⌘6 / Ctrl+1 to Ctrl+6, in the rail's default order | inside a project, in My work |

How scope works: the registry holds the actions, labels and bindings. A component handles an action by registering a handler for its id while it is mounted. An action with no handler mounted does nothing. That is all "where it works" means, so there is no separate scope list to keep.

"Go to …" is one action per tab, so a binding follows the tab, not its place when the designer reorders the rail. The numbers are only the defaults, assigned in the rail's default order.

All of these work while the cursor is in a text box, code editor or terminal, as ⌘K already does. On Ctrl platforms that takes Ctrl+N, Ctrl+J, Ctrl+F and Ctrl+K from a focused terminal or editor. The desktop app ships for macOS, where these are ⌘ keys and clash with nothing; non-macOS use is a browser, where the designer can rebind.

A binding needs at least one of Mod, Ctrl or Alt, so a bare letter never fires while someone types. These are also refused as reserved: Mod+Enter and Alt+↑/↓ (fixed keys), and the standard app-menu and editing keys Mod+Q, W, H, M, C, V, X, Z, A.

## Reuse

The plan builds on what is there: one `useEventListener(window, "keydown", …, { capture: true })` dispatcher (as `CommandPalette.vue` does today, so the editor and terminal can't swallow a key), `UKbd` for key hints (as App settings uses for ⌘F), `readPref`/`writePref` for the local copy, a new `isMacPlatform()` beside `isMacDesktop()` in `lib/desktop.ts` (the palette's own `navigator.platform` check today; `isMacDesktop()` stays, as it means the Tauri shell), and `DEFAULT_TAB_ORDER`/`HIDDEN_TABS` from `lib/tabOrder.ts` for the tab actions. The palette keeps its own item list and looks up each item's binding by action id; it does not own actions. New task's open state lives in three places today (the palette, the header button in `TaskActions.vue`, the chat panel). The `changes` module exports one shared open state that the palette and the header button use, and `ProjectPage` handles the New task action by opening it, so ⌘N works anywhere in a project and nowhere else. The chat panel's own dialog is left alone.

## Where overrides are saved

The desktop app starts the daemon on a new port each launch, so the UI's origin, and with it local storage, changes on every launch. That is why the rail order is kept by the daemon (`/api/setup/rail-order`, `src/setup_prefs.rs`) with local storage only as the synchronous copy (`lib/tabOrder.ts`). Overrides follow the same pattern: the daemon keeps them, local storage caches them so a key works from the first paint, and the app loads the daemon's copy at start.

This adds one preference route and one file in the daemon; there is no `orso.yml` or schema change. The editing logic (recording, validating, conflicts) lives in `web/src/modules/settings/`; the registry and lookup live in `web/src/lib/`, and the settings module imports from `lib`, not the reverse.

## Flows

### F1: One registry runs the existing shortcuts
`Designer presses ⌘K, ⌘,, ⇧⌘O or, on App settings, ⌘F → sees what they saw before`

- F1.1: Given the registry holds its defaults, when the designer presses Mod+K, Mod+, or Mod+Shift+O, then the palette opens, App settings opens, or the Projects page opens as today.
- F1.2: Given the designer is on App settings, when they press Mod+F, then the settings search box is focused and the browser's own find does not open. Given they are on another page, the app does not handle Mod+F and the browser's find works as normal.
- F1.3: Given the code editor or terminal has focus, when the designer presses Mod+K, then the palette still opens.
- F1.4: Given the desktop app, when the designer opens the orso menu, then Projects and Settings… are still there and still open their pages when clicked (they dispatch the same events as today), and they show no accelerator (a Rust test checks the menu table carries none). The web registry handles the keys, so a rebound key is not shadowed by the native menu. If the webview isn't focused, the key does nothing and the menu click still works.
- F1.5: Given an action has no binding, when the designer presses its old key, then nothing happens.
- F1.6: Given the designer holds a bound key down, then the action runs once, not on every key repeat. Given an input method (IME) is composing text, then no action runs.
- F1.7: Given a key has no handler mounted (for example Mod+N on the Projects page), then the app does not cancel the key, so the browser's own behaviour is unchanged.

### F2: Switch around a project from the keyboard
`Designer presses Mod+1, Mod+N, Mod+J or Mod+Shift+R inside a project → sees the tab, new-task dialog, chat or view change`

- F2.1: Given a project is open in My work, when the designer presses Mod+1 … Mod+6, then Preview, Content, Design, Code, Plugins or Project settings opens.
- F2.2: Given a project is open (in My work or Reviews), when the designer presses Mod+N, then the New task dialog opens.
- F2.3: Given a project is open and the chat is available (the docked chat toggle or the floating chat button is on screen), when the designer presses Mod+J, then the chat shows if it was hidden and hides if it was shown. Given the chat is not available (the project needs setup, the view is Reviews, or the tab has no chat), then nothing happens.
- F2.4: Given a project is open, when the designer presses Mod+Shift+R, then the view switches between My work and Reviews.
- F2.5: Given no project is open (the Projects page or App settings), when the designer presses a project shortcut (F2.1 to F2.4), then nothing happens.
- F2.6: Given the project is in Reviews, when the designer presses a "Go to" key, then nothing happens.

### F3: See a key where the action is
`Designer hovers a tab or a header control, or opens the palette → sees the key`

- F3.1: Given an action has a binding, when the designer hovers a control that runs it (a rail tab other than the active one, which has no tooltip today; the New task button, shown on the live site; the chat toggle; the My work/Reviews switch), then its tooltip or title shows the binding (⌘1, ⇧⌘R; Ctrl+1 and so on outside macOS).
- F3.2: Given the palette lists an action that has a binding, then the row shows the binding.
- F3.3: Given the designer changes a binding, then tooltips and palette rows show the new one without a reload. An action with no binding shows none.

### F4: Edit keybindings in Settings
`Designer opens App settings → Keybindings, picks an action, presses a new key → sees it saved and working`

- F4.1: Given App settings, then a Keybindings section lists every action in the table above. Each row shows the action's label and binding, with Change, Clear and Reset buttons; Reset is enabled only when the binding differs from the default. A Reset all button sits at the top of the section.
- F4.2: Given the designer chooses Change on an action, when they press a key combination that is allowed, then that is its binding, it is saved, and it works at once.
- F4.3: Given the designer is recording a key, when they press Esc, then recording stops and the binding is unchanged.
- F4.4: Given the designer is recording and presses a refused combination (no Mod, Ctrl or Alt, or a reserved key), then it is refused with a short reason and recording continues.
- F4.5: Given the new key is already another action's binding (in any scope), then Settings names that action and offers Replace or Cancel. Replace gives the key to this action and sets the other to none. Cancel changes nothing.
- F4.6: Given the designer chooses Clear, then the action has no binding.
- F4.7: Given the designer chooses Reset on an action, or Reset all, then the default returns. If another action now holds that default key, Reset behaves as Replace: it names that action and asks first, and Replace sets the other to none. Reset all asks nothing: every action returns to its default.
- F4.8: Given overrides are saved, when the app starts, then the bindings are as saved. A saved value that is no longer valid (an unknown action, an unreadable key string, or a refused key) is ignored and that action uses its default. If two saved actions hold the same key, the one earlier in the table above keeps it and the other has none.
- F4.9: Given a key is being recorded, then no action runs from that key press, including the one being rebound.
- F4.10: Given the desktop app is relaunched (a new origin, so empty local storage), when it starts, then the bindings are the saved overrides from the daemon, not the defaults.
- F4.11: Given the daemon can't be reached to load or save, then the bindings stay as the local copy and a failed save shows an error toast ([web/src/lib/AGENTS.md](../../web/src/lib/AGENTS.md) rule: a result of an action is a toast).
- F4.12: Given local overrides exist and the daemon has none (a launch after an earlier failed save), when the app starts, then the local overrides are sent to the daemon. Given the daemon has overrides, they replace the local copy.
- F4.13: Given the designer changes a binding before the daemon's copy has loaded, then their change is kept and saved, and the later load does not overwrite it.
- F4.14: Given the daemon is sent overrides that are not a map of action id → key string or `null`, or hold more than 100 entries, or exceed 8 KB, then it answers 400 and keeps the saved file.
- F4.15: Given the designer records Alt+K or Mod+Shift+1, then it is shown as ⌥K or ⇧⌘1 (Alt+K or Ctrl+Shift+1 off macOS), is saved, and works by that key.

## Tests

Registry, conflict and key-validation logic: vitest beside the source. Palette and rail hints: component tests. The flows F1 to F4: Playwright in `e2e/specs/settings/`. The route and pref file: Rust tests beside `setup_prefs.rs`. The `src-tauri` menu change has no test level in [testing.md](../conventions/testing.md); the plan decides how it is checked.

## Considered, and not done

- **Local storage only, no daemon change.** Simpler, but every desktop launch would start from the defaults, so the Keybindings page would not work for the main user. This was the first answer; the review found the problem and the daemon-held option below was chosen.
- **Per-project bindings, or bindings in `orso.yml`.** Keys belong to the designer, not the project.
- **Native menu accelerators that follow the overrides.** Too much native code for two items. They show no key (F1.4).
- **A smaller editor (no Clear, no Reset all, refuse instead of Replace).** The reviewer proposed it. The designer chose Replace, per-action Reset and Reset all when asked, so they stay.
- **Alt-based defaults on non-macOS.** They would avoid some browser-reserved keys (Ctrl+Shift+R reloads a plain browser tab) but the desktop app is macOS, and bindings are editable. Left as Mod-based.

## Out of scope

- Fixed keys (see the Words table).
- Chord sequences (press ⌘K then another key) and bare-key bindings.
- A "Go to" action for History and Review, and actions that don't exist yet (publish, approve).
- A plain browser tab can keep some keys for itself (⌘N, ⌘1 to ⌘9, ⌘J). The designer can rebind them.
- Non-US layouts for punctuation keys (letters and digits match on physical position; `,` and similar match on the character).

## Open questions

- None. Overrides are saved by the daemon with a local cache (decided 2026-12-08).

## Release notes

Orso now has keyboard shortcuts for switching tabs, starting a task and showing the chat, and you can change any of them in Settings → Keybindings.
