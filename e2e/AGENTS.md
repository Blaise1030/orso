# Playwright E2E

Smoke tests against the real built daemon (embeds `web/dist`). Run via `just e2e`; never weaken an assertion to make a run green — fix the app or report.

Agents: locally, run only the spec files your change adds or changes (`pnpm -C e2e e2e specs/<module>/<file>.spec.ts` after one `pnpm -C web build && cargo build --release`), not the whole suite; CI runs the rest. See [verification.md](../docs/conventions/verification.md).

## Autonomous workflow
1. Smallest change that satisfies the request; reproduce/verify with the command named above.
2. Never commit/push/PR unless asked in this session.
