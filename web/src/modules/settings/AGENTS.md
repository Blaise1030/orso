# web module: settings

App + project settings pages (appearance, assistants, GitHub, keybindings, about).
Project Settings edits `orso.yml` (or an older `orso.json`) through a form generated from the zod
schema in `orsoSchema.ts` (`schemaForm.ts` + `SchemaField.vue`), with a YAML/JSON text view
(`SettingsEditor.vue`, CodeMirror) one click away. The form knows no setting by name: labels,
help text, placeholders and hidden keys come from each schema node's `.meta()`
(`title`, `description`, `default`, `examples`, `hidden`). To add or change a setting, change
`orsoSchema.ts` (with its `.meta()`), `schemas/orso.schema.json` and `wails/settings/settings.go` together;
`schemaForm.test.ts` fails when the zod keys or help text drift from the JSON Schema.
`settingsLint.ts` turns syntax, schema and daemon problems into inline diagnostics.
Keybindings (`KeybindingSettings.vue`) edits the registry in `@/lib/keybindings`; the recording, refusal and conflict rules are in `keybindingEditor.ts`, and it pauses the dispatcher (`setDispatchSuspended`) while a key is recorded.
State lives in the colocated `store.ts` (Pinia) where present; components render store state and dispatch actions — no direct daemon calls (use `@/infrastructure`). Colocated `*.test.ts` files are the contract.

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
