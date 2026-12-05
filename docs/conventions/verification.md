<!-- repo-conventions v2 -->
# Verification

Run these before opening a PR. A PR isn't ready until every **Must pass** command passes. CI (`.github/workflows/ci.yml`) runs the same checks; this file is so an agent runs them first.

| Check | Command | Must pass |
|---|---|---|
| Everything below at once (after `pnpm -C web install --frozen-lockfile`) | `just test` | yes |
| Format (daemon) | `cargo fmt --check` | yes |
| Lint (daemon) | `cargo clippy --all-targets --locked -- -D warnings` | yes |
| Tests (daemon) | `cargo test --locked` | yes |
| Format (desktop) | `cargo fmt --check --manifest-path src-tauri/Cargo.toml` | yes |
| Lint (desktop) | `cargo clippy --manifest-path src-tauri/Cargo.toml --all-targets --locked -- -D warnings` | yes |
| Tests (desktop) | `cargo test --manifest-path src-tauri/Cargo.toml --locked` | yes |
| Web typecheck and build | `pnpm -C web build` | yes |
| Web tests | `pnpm -C web test` | yes |
| Starter template tests | `npm --prefix templates/astro-starter test` | yes |
| Astro package tests | `npm --prefix packages/astro test` | yes |
| Plugins API Worker tests | `npm --prefix services/plugins-api test` | yes |
| E2E (Playwright) | `just e2e` | no |

- Run a subset for a small change: `cargo test --test <name>`, or `pnpm -C web test -- <file>.test.ts`.
- CI runs only the tests a change affects ([testing.md](testing.md#which-tests-ci-runs)). See its pick with `node .github/scripts/ci-select.mjs origin/main HEAD`. The commands above still run everything locally.
- After structural changes: `cargo test --test architecture` and `pnpm -C web test src/architecture.test.ts`.
- Known flaky: `snapshot_build::tests::build_removes_worktree_after_timeout` can fail under full-suite load; rerun it alone (`cargo test build_removes_worktree_after_timeout`) before treating it as a failure.
- Needs before running: `pnpm -C web install --frozen-lockfile`, `npm --prefix packages/astro ci`, `npm --prefix templates/astro-starter ci` and `npm --prefix services/plugins-api ci` (`just test` does these).
