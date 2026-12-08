# Web support library

Small framework-free helpers (theme, toast, tab order, sounds). Pure where possible; each helper has a colocated test.

## Keyboard shortcuts
`keybindings.ts` is the registry of actions (label, default key, current binding; pure). `keybindingDispatch.ts` runs them: a component calls `useActionHandler(id, fn)` while mounted, and the one capture-phase listener runs the handler of the pressed action. Never add a `keydown` listener for a shortcut; add an action. Keys that belong to one component (Mod+Enter to send, Esc, arrows) stay local. To show an action's key, read it from the registry (`bindingKbds(id)` for a tooltip's `kbds`, `bindingHint(id)` for a `title`); never type a key into a label, or it goes stale when the designer rebinds. `keybindingOverrides.ts` checks a key (`refusalOf`), reads saved overrides (`sanitizeOverrides`) and keeps the local copy and the daemon's (`connectKeybindingOverrides()` runs from `App.vue`; a failed save is a toast); `loadKeybindingOverrides()` runs once from `main.ts`. Settings → Keybindings (`modules/settings/`) is the only editor.

## Toast or inline?
Is it about something the designer just did, and it is over? Toast (`toast.success/error`, one `<module>-<action>` id so a repeat replaces it). Does it stay true, or sit where they must fix or retry? Inline.
- Toast: the result of an action, such as "Connected" or "Couldn't save settings", shown by the code that owns the action.
- Inline: field errors, errors in an open dialog or composer, a state that stays true (read-only, a conflict, daemon unreachable), and a panel that failed to load (keep its Retry).

## Autonomous workflow
1. Read this file and the module's store/entry component first.
2. Keep daemon access behind `@/infrastructure` (core/api, core/socket); UI never calls raw `fetch`.
3. Reproduce with a failing vitest, make the smallest change, then verify.
4. Never commit, push, or open a PR unless the user asked in this session.

## Verify
```sh
pnpm -C web test -- <file>.test.ts
pnpm -C web build   # vue-tsc + vite, when types/components change
```
