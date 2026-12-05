# web module: plugins

Plugins tab: signed partner catalog cards, Connect dialog (skill install) and Disconnect.
Server state lives in `queries.ts` (TanStack Query); components render it — no direct daemon calls (use `@/infrastructure`). Colocated `*.test.ts` files are the contract. Partner badge and disclosure come from catalog data only.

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
