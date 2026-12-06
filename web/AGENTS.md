# Web UI (`web/`)

Vue 3 + Vite + Pinia + Nuxt UI SPA, embedded in the daemon. Layers under `src/`: `domain/ application/ infrastructure/ ui/` (index in `src/AGENTS.md`); legacy `core/` = infrastructure, `app/ modules/ components/` = UI. Dev: `pnpm dev` (:5173, proxies to daemon :7800).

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
