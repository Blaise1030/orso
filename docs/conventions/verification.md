<!-- repo-conventions v2 -->
# Verification

Run these on your own machine before opening a PR. **Local verification is the gate**: no CI run is required and nothing waits on GitHub. A PR isn't ready until every **Must pass** command passes locally, and the PR's **How it was tested** section lists the commands you ran and their results. `.github/workflows/ci.yml` is manual-only (Actions → Run workflow): use it for a clean-machine or Linux check, not as a gate.

**Test what the change affects, then the e2e specs it can break.** `just test-affected --e2e` runs the tests the selector would pick for your checkout, including uncommitted changes ([testing.md](testing.md#which-tests-are-picked)), and the Playwright specs of every affected module. It runs everything only when the change touches shared code; that run is slow (5–10 minutes on a quiet machine), but nothing else will catch what it catches, so don't skip it. This overrides any skill, plan or brief that says to leave tests to CI.

**E2E runs the debug daemon.** The Playwright fixtures start `target/debug/orso`, and `just test-affected --e2e` builds it first (`pnpm -C web build`, then `cargo build`). A debug build is incremental: after a Rust edit it takes about 20 seconds, where `cargo build --release` takes 3–6 minutes on a busy machine. To run a spec on your own, build the same way and run `pnpm -C e2e e2e specs/<module>/<file>.spec.ts`. Only `just e2e` (the whole suite, run at release) and the manual CI e2e job build and test `target/release/orso`, the binary that ships. To run any spec against another build, set `ORSO_BIN` (for example `ORSO_BIN=target/release/orso`).

| Check | Command | Must pass |
|---|---|---|
| Tests the change affects, with e2e (Rust, web, Playwright) | `just test-affected --e2e` | yes |
| Everything at once (after `pnpm -C web install --frozen-lockfile`) | `just test` | yes when `just test-affected` picks everything (shared code); else no |
| Format (daemon) | `cargo fmt --check` | yes |
| Lint (daemon) | `cargo clippy --all-targets --locked -- -D warnings` | yes |
| Tests (daemon) | `cargo test --locked` | no: `just test-affected` picks them |
| Format (desktop) | `cargo fmt --check --manifest-path src-tauri/Cargo.toml` | yes when `src-tauri/` changed |
| Lint (desktop) | `cargo clippy --manifest-path src-tauri/Cargo.toml --all-targets --locked -- -D warnings` | yes when `src-tauri/` changed |
| Tests (desktop) | `cargo test --manifest-path src-tauri/Cargo.toml --locked` | yes when `src-tauri/` changed |
| Web typecheck and build | `pnpm -C web build` | yes |
| Web tests | `pnpm -C web test` | no: `just test-affected` picks them |
| Starter template tests | `npm --prefix templates/astro-starter test` | yes when that tree changed |
| Astro package tests | `npm --prefix packages/astro test` | yes when that tree changed |
| Plugins API Worker tests | `npm --prefix services/plugins-api test` | yes when that tree changed |
| E2E, whole suite, release daemon | `just e2e` | yes at release ([ai-sdlc.md](ai-sdlc.md#release)); else only when shared code changed |
| Workflow or selector change | `node --test .github/scripts/ci-select.test.mjs` | yes when `.github/scripts/ci-select*` changed |

- Type errors while iterating: `cargo check` (or `cargo clippy`), not `cargo build` or a test run. It skips codegen and linking, so it answers in seconds; run tests once the change compiles.
- Test runner: `just test` and `just test-affected` use [cargo-nextest](https://nexte.st) when it is installed (`brew install cargo-nextest`), and `cargo test` otherwise. It runs the 40-odd test binaries in parallel: about 2x faster than `cargo test` here, with the same tests. The crate has no doctests, so nothing is skipped. The manual CI workflow uses nextest too.
- Narrower still while iterating: `cargo test --test <name>`, `cargo test --lib -- <module>::`, or `pnpm -C web exec vitest related --run <file>`. Run `just test-affected` once before the PR.
- **E2E is part of the gate.** `just test-affected --e2e` runs the specs the change can break. When you add or change a spec, run it alone first: `pnpm -C e2e e2e specs/<module>/<file>.spec.ts` (or `-g "<test name>"`). Never weaken an assertion to get a pass ([e2e/AGENTS.md](../../e2e/AGENTS.md)).
- Run tests in the foreground with a long enough timeout. Don't move them to the background and poll with `sleep` loops: the wait is the same, and the polling adds more.
- Parallel agents in separate worktrees each compile the daemon from cold. Don't run several full suites or release builds at once; the machine slows every one of them down. Stagger the full runs: while other slices are compiling, iterate with `cargo check` and narrow tests, then run the gate when the machine is quiet. Sharing compiled crates through `sccache` ([branching.md](branching.md)) cuts the cold builds. Playwright runs queue on their own: each takes a machine-wide lock first, so a second `just e2e` or `--e2e` gate waits for the one running ([e2e/README.md](../../e2e/README.md#one-run-at-a-time-per-machine)). The lock is taken after the daemon build, so builds still need staggering.
- After structural changes: `cargo test --test architecture` and `pnpm -C web test src/architecture.test.ts`.
- Known flaky: `snapshot_build::tests::build_removes_worktree_after_timeout` can fail under full-suite load; rerun it alone (`cargo test build_removes_worktree_after_timeout`) before treating it as a failure.
- Needs before running: `pnpm -C web install --frozen-lockfile`, and the matching `npm --prefix … ci` only for packages whose tests you run (`just test` does these).
