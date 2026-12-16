# Web infrastructure — daemon clients (legacy path)

`api.ts` typed REST client, `socket.ts` events WS, `daemon.ts`, `config.ts`, `types.ts` wire contract (domain by classification). Keep the wire contract in sync with `wails/server/` + `wails/platform/error.go`.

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
