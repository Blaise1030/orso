# Web source (`web/src/`)

Entry: `main.ts` (composition root) -> `App.vue` + `router.ts`. Layer barrels: `domain/`, `application/`, `infrastructure/`, `ui/` — each has its own `AGENTS.md`, as do `core/ app/ components/ lib/ test/` and every `modules/*/` feature.

## Feature modules (`modules/`)
Each module's `index.ts` is its public API: code outside `modules/<m>/` imports `@/modules/<m>` only, never a file inside it (`architecture.test.ts` enforces this; `vi.mock` paths in tests are exempt). Route pages are exported as lazy loaders.
- `assistant/` — Assistant/agent setup dialog, provider rows, install & CLI guides.
- `changes/` — Change (branch) picker, create/switch/cleanup dialogs, conflict files UI, branch changes page.
- `chat/` — Chat panel: composer, attachments, checkpoints, provider models, floating host.
- `checkpoints/` — Checkpoint history panel, changed-files tree, diff view.
- `content/` — Content collections editor: panel, entry forms, history, image handling.
- `content-schema/` — Content schema builder: field, view and preview-link editors.
- `design/` — Design tokens panel/form syncing `DESIGN.md`.
- `files/` — Project file tree, CodeMirror viewer/editor (language detection is shared, in `@/lib/codeLanguage`).
- `github/` — GitHub sign-in/account UI, `gh` guide, repo browser support.
- `preview/` — Site preview frame: fit, element picker, conflict highlight, checks.
- `projects/` — Project grid, new-project/clone dialogs, repo browser, invites.
- `review/` — Review inbox: feed, detail, comments, screenshot attachments.
- `settings/` — App + project settings pages (appearance, assistants, GitHub, about).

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
