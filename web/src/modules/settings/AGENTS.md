# web module: settings

App + project settings pages (appearance, assistants, GitHub, about).
Project Settings edits `orso.json` as JSON text (`SettingsJsonEditor.vue`, CodeMirror). `orsoSchema.ts`
mirrors `schemas/orso.schema.json` in zod; `settingsLint.ts` turns syntax, schema and daemon problems
into inline diagnostics. Keep `orsoSchema.ts` in step with the JSON Schema and `src/settings.rs`.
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
