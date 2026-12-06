# Playwright E2E

Smoke tests against the real built daemon (embeds `web/dist`). Run via `just e2e`; never weaken an assertion to make a run green — fix the app or report.

Agents: locally, e2e is optional — only the specs your change adds or changes, and only with a warm `target/release/orso` (`pnpm -C e2e e2e specs/<module>/<file>.spec.ts`). Don't start a cold `cargo build --release` for this; CI runs the suite. See [verification.md](../docs/conventions/verification.md).

## Autonomous workflow
1. Smallest change that satisfies the request; reproduce/verify with the command named above.
2. Never commit/push/PR unless asked in this session.

Timeouts: keep the default test timeout (3 minutes) and the 30-second `actionTimeout` from `playwright.config.ts`. Don't raise a whole describe block's timeout to cover one slow step; give that step its own wait (`expect(...).toBeVisible({ timeout })` or `toPass({ timeout })`). A long blanket timeout turns a missing element into a 15-minute hang per attempt on CI.
