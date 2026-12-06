<!-- repo-conventions v2 -->
# Verification

Run these before opening a PR. A PR isn't ready until every **Must pass** command passes. CI (`.github/workflows/ci.yml`) runs the same checks; this file is so an agent runs them first.

**Test only what the change affects.** `just test-affected` runs the tests CI would pick for your checkout, including uncommitted changes ([testing.md](testing.md#which-tests-ci-runs)). It runs the full suite only when the change touches shared code. Don't run the full suite locally otherwise: it takes 5–10 minutes on a quiet machine and much longer next to other builds, and CI runs everything the change can break. This overrides any skill, plan or brief that says to run the full test suite locally.

| Check | Command | Must pass |
|---|---|---|
| Tests the change affects (Rust, web; add `--e2e` for its Playwright specs) | `just test-affected` | yes |
| Everything below at once (after `pnpm -C web install --frozen-lockfile`) | `just test` | no: CI runs it |
| Format (daemon) | `cargo fmt --check` | yes |
| Lint (daemon) | `cargo clippy --all-targets --locked -- -D warnings` | yes |
| Tests (daemon) | `cargo test --locked` | no: `just test-affected` picks them |
| Format (desktop) | `cargo fmt --check --manifest-path src-tauri/Cargo.toml` | yes |
| Lint (desktop) | `cargo clippy --manifest-path src-tauri/Cargo.toml --all-targets --locked -- -D warnings` | yes |
| Tests (desktop) | `cargo test --manifest-path src-tauri/Cargo.toml --locked` | yes |
| Web typecheck and build | `pnpm -C web build` | yes |
| Web tests | `pnpm -C web test` | no: `just test-affected` picks them |
| Starter template tests | `npm --prefix templates/astro-starter test` | yes |
| Astro package tests | `npm --prefix packages/astro test` | yes |
| Plugins API Worker tests | `npm --prefix services/plugins-api test` | yes |
| E2E (Playwright) | `just e2e` | no: run the specs you touched (below); CI runs the rest |

- Type errors while iterating: `cargo check` (or `cargo clippy`), not `cargo build` or a test run. It skips codegen and linking, so it answers in seconds; run tests once the change compiles.
- Test runner: `just test` and `just test-affected` use [cargo-nextest](https://nexte.st) when it is installed (`brew install cargo-nextest`), and `cargo test` otherwise. It runs the 40-odd test binaries in parallel: about 2x faster than `cargo test` here, with the same tests. The crate has no doctests, so nothing is skipped. CI still uses `cargo test`.
- Narrower still while iterating: `cargo test --test <name>`, `cargo test --lib -- <module>::`, or `pnpm -C web exec vitest related --run <file>`. Run `just test-affected` once before the PR.
- **E2E locally: only the specs your change adds or changes.** Build once (`pnpm -C web build && cargo build --release`), then run those files: `pnpm -C e2e e2e specs/<module>/<file>.spec.ts`, or `-g "<test name>"` for one test. Rerun only the spec that failed after a fix, and don't rebuild unless `src/` or `web/` changed since the last build. Don't run `just e2e`, the whole `pnpm -C e2e e2e`, or `just test-affected --e2e` when its pick is everything (shared code): each full run takes about 10 minutes, and CI's e2e job runs the full set the change can break. If CI's e2e fails, reproduce that spec alone from the CI log.
- Run tests in the foreground with a long enough timeout. Don't move them to the background and poll with `sleep` loops: the wait is the same, and the polling adds more.
- Parallel agents in separate worktrees each compile the daemon from cold. Don't run several full suites or release builds at once; the machine slows every one of them down.
- After structural changes: `cargo test --test architecture` and `pnpm -C web test src/architecture.test.ts`.
- Known flaky: `snapshot_build::tests::build_removes_worktree_after_timeout` can fail under full-suite load; rerun it alone (`cargo test build_removes_worktree_after_timeout`) before treating it as a failure.
- Needs before running: `pnpm -C web install --frozen-lockfile`, `npm --prefix packages/astro ci`, `npm --prefix templates/astro-starter ci` and `npm --prefix services/plugins-api ci` (`just test` does these).
