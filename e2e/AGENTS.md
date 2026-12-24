# Playwright E2E

Smoke tests against the real built daemon (embeds `web/dist`). The whole suite runs via `just e2e`, on the Go daemon `just build` writes (`target/go/orso`); never weaken an assertion to make a run green — fix the app or report.

Agents: e2e is part of the PR gate, through CI. Locally, `just test-affected --e2e` builds the Go daemon (`target/go/orso`) and runs the specs your change can break; run a spec you add or change alone first (`pnpm -C e2e e2e specs/<module>/<file>.spec.ts`, after `just build`). See [verification.md](../docs/conventions/verification.md).

## Autonomous workflow
1. Smallest change that satisfies the request; reproduce/verify with the command named above.
2. Never commit/push/PR unless asked in this session.

Timeouts: keep the default test timeout (3 minutes) and the 30-second `actionTimeout` from `playwright.config.ts`. Don't raise a whole describe block's timeout to cover one slow step; give that step its own wait (`expect(...).toBeVisible({ timeout })` or `toPass({ timeout })`). A long blanket timeout turns a missing element into a 15-minute hang per attempt on CI.
