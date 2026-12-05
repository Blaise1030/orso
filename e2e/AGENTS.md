# Playwright E2E

Smoke tests against the real built daemon (embeds `web/dist`). Run via `just e2e`; never weaken an assertion to make a run green — fix the app or report.

## Autonomous workflow
1. Smallest change that satisfies the request; reproduce/verify with the command named above.
2. Never commit/push/PR unless asked in this session.
