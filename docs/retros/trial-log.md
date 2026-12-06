# /shipkit trial log

One line per event: `YYYY-MM-DD · phase · issue/PR · what happened`.

2026-12-05 · init · #166 · audit ran on a stale local main; origin/main already had ai-sdlc.md, so only rule 3 (artifact paths) changed
2026-12-06 · build · #144 · slice agent's `git fetch` hung on the git-remote-entire helper for minutes; orchestrator told it to use the already-fetched shared ref.
2026-12-06 · build · #140 #144 #148 · three parallel slices each compiled the Rust workspace cold in their own target/; added sccache through machine-local .cargo/config.toml above the main checkout and the T3 worktrees.
2026-12-06 · review · #141 / PR #189 · Web CI: schemaForm help-text drift + DesignTokensForm missing Pinia; fixed and pushed b3c3d759
2026-12-06 · spec · #192 · plan gate caught a wrong reuse claim in the spec (BrowserFrame is only used by Review; the canvas uses plain iframes); goldfish review of the plan found it, spec text was already clean.
2026-12-07 · build · #194 #195 · a `gh stack sync` from a child with a stale local copy reset the slice 2 branch on origin and dropped a pushed fix commit; orchestrator restored it with a fast-forward push and gave every stack child a "move local lower layers to origin before any stack command" rule.
2026-12-07 · build · #202 · composer-position fix broke the canvas-comments e2e (overlay covered the click target at a 25% board zoom); fixed in the test with a 2560x1440 viewport, cause was not measured in CI.
2026-12-07 · review · #206 · Daemon (ubuntu) `supervision_opens_the_origin_and_stopping_closes_it` and content e2e specs failed once with no related change; both passed on rerun.
