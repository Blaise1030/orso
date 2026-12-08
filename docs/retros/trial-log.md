# /shipkit trial log

One line per event: `YYYY-MM-DD · phase · issue/PR · what happened`.

2026-12-05 · init · #166 · audit ran on a stale local main; origin/main already had ai-sdlc.md, so only rule 3 (artifact paths) changed
2026-12-06 · build · #144 · slice agent's `git fetch` hung on the git-remote-entire helper for minutes; orchestrator told it to use the already-fetched shared ref.
2026-12-06 · build · #140 #144 #148 · three parallel slices each compiled the Rust workspace cold in their own target/; added sccache through machine-local .cargo/config.toml above the main checkout and the T3 worktrees.
2026-12-06 · review · #141 / PR #189 · Web CI: schemaForm help-text drift + DesignTokensForm missing Pinia; fixed and pushed b3c3d759
2026-12-06 · review · #194 / PR #202 · macOS daemon CI failed on conflict_preview::each_snapshot_is_served_at_the_root_of_its_own_origin (port-free timing, unrelated module); passed on rerun. Local verification used a debug binary copied to target/release/orso to run e2e and record the demo.
2026-12-07 · build · #197 / PR #207 · machine load average above 300 from parallel agents made full web vitest time out in 38 tests (all passed with --testTimeout=60000 --maxWorkers=2) and one e2e teardown hit 'orso did not exit within 10s of SIGTERM' once in three runs; just test-affected stops at 3 setup_status tests because a Cursor CLI is installed locally (same as #206).
2026-12-07 · review · #198 / PR #214 · `just test-affected` against origin/main picks the whole stack's Rust tests and 8 content tests fail locally for lack of packages/astro node_modules (use the lower layer as base); site `npm test` has 2 failures outside the slice (design-tokens: DownloadButton.vue hex colours; manifest); `pr-sync` fails on a Crowdin plan permission once site/ English sources change.
2026-12-08 · review · #222 / PR #228 · Desktop (macOS) CI job was cancelled with no steps (runner), reran; e2e not run locally (no warm target/release/orso), CI ran it.
2026-12-08 · build · keybindings (no issue) · Stopped at the size check: 'keybindings across the project, editable in settings' is several shippable outcomes plus open product decisions (which actions, default keys, where overrides are stored); sent to /shipkit.
2026-12-08 · spec · keybindings (no issue) · I proposed local-storage overrides ('no daemon change') and the user accepted; the goldfish review found the desktop UI's origin changes every launch (--port 0), so they would reset each time. Spec now proposes a daemon-held pref like the rail order; needs the user's decision.
2026-12-08 · plan · keybindings (no issue) · plan goldfish review found spec gaps (Mod+N/Mod+J outside the live site and chat-less views, key repeat/IME, Alt/Shift key matching, daemon load race) so the approved spec was amended (+6 criteria, 25→31) and goes back to its gate together with the plan.
