# Managed git on macOS: slice plan

- Status: approved (2026-12-13)
- Spec: [docs/specs/2026-12-13-managed-git.md](../specs/2026-12-13-managed-git.md)
- Parent: #291
- Integration branch: `features/managed-git`, made from `main`. Slice PRs target it, and it merges into `main` once slices 1–6 are in. That way no release ships a partial feature, such as the background download without the waiting states.
- Cost: unknown · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-13

```mermaid
graph LR
  S1[1 · orso downloads and uses its own git] --> S2[2 · every git call goes through it]
  S1 --> S3[3 · assistant and child processes use it]
  S1 --> S4[4 · Site builder card includes git]
  S1 --> S5[5 · Downloading Git… while waiting]
  S2 --> S6[6 · clean Mac end to end]
  S3 --> S6
  S4 --> S6
```

Slices 2–5 run in parallel once slice 1 is merged into `features/managed-git`. Branches follow [branching.md](../conventions/branching.md): `feat/managed-git-<issue>-<short>`, based on `features/managed-git`, and stacked with `gh stack` on slice 1 if it isn't merged yet.

## How the pieces fit (from the spike; see the spec's Spike results)

- **One definition of git's environment.** The install step writes `<root>/orso-bin/git`, a launcher that finds its own folder (`$0`, so it still works after the staging folder is renamed into place) and sets `GIT_EXEC_PATH`, `GIT_TEMPLATE_DIR` and `GIT_CONFIG_SYSTEM`. Then it `exec`s `<root>/bin/git`. Everything uses the launcher:
  - the daemon, through `git_bin()`;
  - the shim's `ORSO_REAL_GIT`;
  - `PATH`, through `child_path()`, which adds `orso-bin` for git and never `bin`.

  The launcher adds a few milliseconds per git call.
- **The git binary in tests.** `GitBin` is held process-wide and set by startup. When nothing sets it, as in unit tests, it's `System`, which is today's behaviour. `command()` (tokio) and `std_command()` (blocking; for the calls in `Drop` and `spawn_blocking`) both read it.

  Tests that need the fake git take `git::test_override(GitBin)`, a guard that also holds a test-only lock, so those tests run one at a time. Because the value is process-wide, it carries into `tokio::spawn`, `spawn_blocking` and `Drop`. The fake git logs `$PWD` and its arguments, so each test checks only the log lines for its own temporary repo. A stray call from another test can't make it pass.
- **Reacting to "git is ready".** Slice 1 adds a `GIT_READY` constant to `src/events.rs` and one subscriber in `composition::start_subscribers` on `runtimes.subscribe()`. When git becomes ready or updates, it calls `set_git_bin` and `refresh_site_paths` (the `PATH` for npm and the dev server), then publishes `GIT_READY`. Each module that skipped background work (F2.6) subscribes to `GIT_READY` itself and re-runs its own work, as architecture.md says for reacting to another part of the system.
- **Test seam.** Two environment variables, `ORSO_RUNTIME_LOCK` (into the existing `config.runtime_lock`) and `ORSO_RUNTIME_TARGET` (forces the managed-runtime target), let tests on any OS, Linux CI included, use a fake lock with a fake git archive for the host. The fake git is a shell script that logs its calls and then runs the system git. E2E runs locally per [verification.md](../conventions/verification.md); with the seam, the specs don't depend on macOS.

## Slice 1: orso downloads its own git and uses it for its git work

- Tracker: #293
- Depends on: none
- Flow: Mac user launches orso → managed git downloads by itself → orso's git helpers run it; on Linux nothing changes
- Acceptance criteria:
  - F1.1: Given macOS and managed git not installed, when the daemon starts, then it starts downloading managed git without any user action.
  - F2.3: Given macOS and managed git not installed, when an API action needs git, then the API answers `503` with the code `git_not_ready` and runs no git.
  - F2.4: Given Linux, then the daemon runs the system `git` as today and downloads no git.
  - F2.5: Given the user's `~/.gitconfig` sets a value orso doesn't override (for example `core.excludesFile`), when managed git runs, then that value applies, as it does with the system git today.
  - F3.5: Given the lock pins a newer git than the one installed, then git shows "Update available" as Node does (`RuntimePhaseKind::UpdateAvailable`).
- End-to-end test: `tests/settings/managed_git.rs` (with its `[[test]]` entry in `Cargo.toml`), reusing the fake-archive server and test lock in `tests/settings/setup.rs`, steps:
  1. Start the daemon with git missing.
  2. An action that needs git answers `git_not_ready`.
  3. Wait for the `setup.runtime` event saying git is ready.
  4. The same action succeeds, and the fake git's log shows the launcher ran it.
- Unit tests:
  - F1.1: startup starts `RuntimeId::Git` only when the target is macOS and git is missing.
  - F2.3: `git_bin()` gives `git_not_ready` while `NotReady`.
  - F2.4: with no managed target, `git_bin()` is `git` and no download starts.
  - F2.5: a commit through the launcher respects `core.excludesFile` from a temporary `HOME`.
  - F3.5: git's phase is `UpdateAvailable` when the lock's version is newer.
  - Plus a contract test in `tests/settings/` for `git` in `GET /api/setup/runtimes` and `SetupStatus.git`, and a unit test that the launcher still works after its folder is moved.
- Touches: `agent-runtime.lock.json`, `src/assistant/runtime/{descriptors,manager,resolve}.rs`, `src/git.rs` (its own `run`, `run_env`, `run_with_index`), `src/domain/error.rs`, `src/events.rs`, `src/config.rs` and `src/main.rs` (test seam), `src/composition.rs` (subscriber and startup), `src/settings/http/setup.rs`, `web/src/core/types.ts`, `web/src/modules/assistant/store.ts` (the `gitReady` / `gitProgress` getter that slices 4 and 5 both read), `tests/settings/`, `e2e/fixtures/daemon.ts` (fake git archive and seam, for slices 3–6).
- Builds:
  - the lock entry, with real checksums for `darwin-arm64` and `darwin-x64`;
  - `RuntimeId::Git`, and the launcher written at install;
  - `GitBin`, `set_git_bin`, `git_bin`, `command()`, `std_command()` and `test_override()`;
  - `ErrorCode::GitNotReady`;
  - the `GIT_READY` event;
  - the startup download and the "git ready" subscriber;
  - `child_path()` adding `orso-bin` for git;
  - the test seam;
  - `git` in `SetupSnapshot` and `SetupStatus`, and the runtime store's `gitReady` / `gitProgress`.
- Owner: Assistant (runtime) · Shared seams: `src/git.rs`, `src/domain/error.rs`, `src/events.rs`, `src/composition.rs`, `src/config.rs`, `web/src/core/types.ts`, `e2e/fixtures/` → `Platform review needed`.
- Not in this slice: the 14 git calls outside `src/git.rs` (slice 2), the assistant and child processes (3), and the UI (4, 5).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item.

## Slice 2: every git call orso makes goes through managed git

- Tracker: #294
- Depends on: 1
- Flow: orso does any git operation (sync, publish, preview build, conflict preview, GitHub clone, project scan) → it runs managed git; while git isn't ready, background work waits instead of failing
- Acceptance criteria:
  - F2.1: Given macOS and managed git installed, when the daemon runs any git command, then it runs the managed git binary.
  - F2.2: `tests/architecture.rs` fails when any file in `src/` other than `src/git.rs` starts a process named `git`, written as `Command::new("git")` with or without a module path (`std::process::`, `tokio::process::`). Test code (`#[cfg(test)]`) is exempt. The git shim's `exec` of `ORSO_REAL_GIT` is the one listed exception.
  - F2.6: Given macOS and managed git not installed, when background work needs git (a preview snapshot build, a conflict preview, the project scan), then it records no failure (nothing cached as "not a repo" or "failed") and logs it at most once, and it runs again when git is ready.
- End-to-end test: `tests/changes/managed_git.rs` (a sync and a conflict preview) and `tests/preview/managed_git.rs` (a preview snapshot build), each with the seam, a fake git that logs its calls, and a tripwire system `git` first on the daemon's `PATH`. Against a temporary repo, every git call is in the fake's log for that repo, and the tripwire's log is empty.
- Unit tests:
  - F2.1: each moved call site's existing tests run under `git::test_override` with the fake git, and check the fake's log, not only the result.
  - F2.2: the architecture test, plus a fixture showing it catches `std::process::Command::new("git")`.
  - F2.6: for the snapshot build, the conflict preview and the project scan, `git_not_ready` caches nothing, logs once, and the module's `GIT_READY` subscriber re-runs the work.
- Touches: the 14 production call sites: `src/projects/mod.rs` (1), `src/changes/mod.rs` (3), `src/changes/sync_chat.rs` (2), `src/changes/conflicts.rs` (1), `src/changes/conflict_preview.rs` (1), `src/content/catalog.rs` (1), `src/github/mod.rs` (1), `src/preview/snapshot_build.rs` (4). The `Drop` and `spawn_blocking` calls (`snapshot_build.rs:242,252`, `sync_chat.rs:1002,1030`) use `std_command()`. Plus each module's `GIT_READY` subscriber (`projects`, `preview`, `changes`), and `tests/architecture.rs`.
- Builds: moves the call sites onto `git::command()`, and adds the `git_not_ready` handling for background work.
- Owner: Tasks & publishing (most call sites) · Shared seams: `tests/architecture.rs` → `Platform review needed`.
- Not in this slice: the assistant's git (slice 3).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item.

## Slice 3: the assistant and the processes orso starts use managed git

- Tracker: #295
- Depends on: 1
- Flow: assistant runs `git status` or `git commit` in a chat → the shim runs managed git; npm, dev servers and the terminal find managed git first
- Acceptance criteria:
  - F4.1: Given macOS, when a chat starts, then `ORSO_REAL_GIT` in the assistant's environment is the managed git path, not the first `git` on `PATH`.
  - F4.2: Given macOS, when a chat, the built-in terminal, an `npm` install or a dev server starts, then its `PATH` has the managed git folder before `/usr/bin`, with the shim folder still first for chats.
  - F4.3: Given the assistant runs `git status` or `git commit`, then the shim runs managed git and the command succeeds.
- End-to-end test: `tests/git_shim.rs` (the existing shared shim test). The real shim launcher gets `ORSO_REAL_GIT` from `agent_env` with the seam's fake git. Run `git status` and `git commit` in a temporary repo: both succeed, and both are in the fake's log.
- Unit tests:
  - F4.1: `agent_env` sets `ORSO_REAL_GIT` to the `orso-bin/git` launcher.
  - F4.2: `child_path()` and the npm and dev-server environments put `orso-bin` before `/usr/bin`, with the shim first for chats. The terminal's `-lic` command line puts `orso-bin` first inside the shell line, the way `shell::exec_line_with_shim` does, because macOS's login `path_helper` would otherwise put `/usr/bin` back in front.
  - F4.3: the shim `exec`s the launcher.
- Touches: `src/chat/http.rs`, `src/git_shim.rs` (reads `ORSO_REAL_GIT` only; no allowlist change), `src/terminal/pty.rs`, `src/shell.rs`.
- Builds: uses the slice 1 launcher and `child_path()`; no new shapes.
- Owner: Assistant · Shared seams: `git_shim.rs`, `shell.rs`, `src/terminal/` → `Platform review needed`.
- Not in this slice: taking `fetch` away from the assistant (the GitHub sign-in spec).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item.

## Slice 4: the Site builder card includes git, and the Xcode step goes

- Tracker: #296
- Depends on: 1
- Flow: new Mac user in onboarding step 2 → sees one Site builder card with one size and one progress bar → Ready → step 3 has no Git row and no xcode-select
- Acceptance criteria:
  - F1.2: Given step 2, then the "Site builder" card shows one size: the download size of whatever is still missing (Node, git, or both).
  - F1.3: Given the user clicks Download, then Node downloads, and the card shows one progress bar covering Node and git together. It shows Ready only when both are installed and their checksums match `agent-runtime.lock.json`.
  - F1.4: Given git is already installed and Node isn't, then the card shows Node's size only.
  - F1.5: Given either download fails, then the card shows the error and a Retry button, and Retry downloads only what is missing.
  - F1.6: Given macOS, when the user reaches step 3, then there is no Git row and no `xcode-select --install` command, and the terminal allowlist no longer contains `xcode-select --install`.
- End-to-end test: `e2e/specs/settings/onboarding-site-builder.spec.ts`, with the seam's fake Node and git archives, both missing and git served slowly. Step 2 shows the summed size. Clicking Download joins git's running download and starts Node's, and one progress bar runs to Ready. Step 3 has no Git row and no `xcode-select` text.
- Unit tests:
  - F1.2: the size shown is what is missing.
  - F1.3: progress is combined, and Ready shows only when both are installed. Clicking while git's startup download runs starts only Node; the daemon's `Busy` for git counts as joined, not as an error.
  - F1.4: Node's size only.
  - F1.5: Retry fetches only what is missing.
  - F1.2–F1.5 go in `web/src/app/SetupCheck.test.ts`.
  - F1.6: the `SetupCheck` and `GhGuide` tests, plus a Rust test that `ALLOWED` has no `xcode-select`.
- Touches: `web/src/app/SetupCheck.vue`, `web/src/modules/assistant/rows.ts` (reads slice 1's `gitReady` / `gitProgress`; no change to `store.ts`), `web/src/modules/github/{guide.ts,GhGuide.vue}`, `web/src/app/freshSetup.ts`, `src/terminal/mod.rs`.
- Builds: the combined Site builder card. Removes `GH_COMMANDS.git` and the Git row.
- Owner: Sites & onboarding · Shared seams: `web/src/app/`, `src/terminal/` → `Platform review needed`. Demo recorded with `e2e/landing/demokit/`.
- Not in this slice: the waiting states outside onboarding (slice 5).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item.

## Slice 5: "Downloading Git…" while git isn't ready

- Tracker: #297
- Depends on: 1
- Flow: Mac user opens a project while git downloads → sees "Downloading Git…" with progress → the project opens on its own
- Acceptance criteria:
  - F3.1: Given git is downloading, when the user opens a project, then the project screen shows "Downloading Git…" with progress (from runtime events), and opens the project when git is ready, with no click and no restart.
  - F3.2: Given git is downloading and a project is open, then controls that need git (new task, sync, publish, start a chat) are disabled with the label "Downloading Git…", and they turn on when runtime events report git ready.
  - F3.3: Given an API call still returns `git_not_ready` (a race), then the UI shows "Downloading Git…", not a generic error.
  - F3.4: Given the download fails, then the UI shows the error with a Retry button, and the daemon does not retry in a loop.
- End-to-end test: `e2e/specs/projects/git-downloading.spec.ts`, with the seam's fake git archive served slowly.
  1. Open a project and see "Downloading Git…" with progress.
  2. When the archive finishes, the project opens without a click.
  3. A second run serves a broken archive: the error and Retry show, and Retry succeeds.
- Unit tests:
  - F3.1: the project screen's waiting state, driven by the runtime store.
  - F3.2: each listed control is disabled with the label.
  - F3.3: the API error handler maps `git_not_ready` to the waiting message.
  - F3.4: the Rust manager doesn't retry after a failure, and the UI shows Retry.
- Touches: `web/src/modules/projects/`, `web/src/modules/changes/`, `web/src/modules/chat/`, `web/src/core/api.ts` (error mapping), `src/assistant/runtime/manager.rs`.
- Builds: the waiting states, all reading slice 1's `gitReady` / `gitProgress`.
- Owner: Sites & onboarding (project screen); Tasks & publishing and Assistant review their controls · Shared seams: `web/src/core/api.ts` → `Platform review needed`.
- Not in this slice: onboarding's card (slice 4).
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item.

## Slice 6: a clean Mac goes from install to an assistant commit with no popup

- Tracker: #298
- Depends on: 2, 3, 4
- Flow: new user on a Mac with no developer tools completes onboarding → opens the starter site → asks the assistant for a change and a commit → no macOS dialog at any point
- Acceptance criteria:
  - F1.7: Given a Mac with no developer tools, set up with the `qa-onboarding-sandbox` skill, when a new user completes onboarding, opens the starter site and asks the assistant to make and commit a change, then `/usr/bin/git` never runs and no macOS install dialog appears.
- End-to-end test:
  - **Automated:** `e2e/specs/settings/no-system-git.spec.ts`, with the seam and a tripwire `git` first on the daemon's `PATH` that logs any call. Run onboarding, open the starter, and have the stub assistant commit. The tripwire log is empty.
  - **On a real clean Mac:** a `qa-onboarding-sandbox` run, recorded as the PR's demo. It skips onboarding's GitHub step, which still offers `brew install gh` (Homebrew needs Apple's developer tools) until the GitHub sign-in spec removes it.
- Unit tests: none beyond slices 2–4; this slice proves them together.
- Touches: `e2e/specs/settings/`.
- Builds: nothing in production code.
- Owner: Sites & onboarding · Shared seams: none.
- Not in this slice: Linux.
- Done when: the criterion above has a passing test, the end-to-end test passes, the required checks are green, the sandbox recording is in the PR, and the PR links this item.

## Criteria coverage

| Criterion | Slice | Criterion | Slice | Criterion | Slice |
|---|---|---|---|---|---|
| F1.1 | 1 | F2.1 | 2 | F3.1 | 5 |
| F1.2 | 4 | F2.2 | 2 | F3.2 | 5 |
| F1.3 | 4 | F2.3 | 1 | F3.3 | 5 |
| F1.4 | 4 | F2.4 | 1 | F3.4 | 5 |
| F1.5 | 4 | F2.5 | 1 | F3.5 | 1 |
| F1.6 | 4 | F2.6 | 2 | F4.1 | 3 |
| F1.7 | 6 | | | F4.2 | 3 |
| | | | | F4.3 | 3 |

All 21 criteria have exactly one slice.

## Deployment

Merge only: when slices 1–6 are in, `features/managed-git` merges into `main`, and the feature ships in the next release through the `release/next` PR and its checklist ([ai-sdlc.md § Release](../conventions/ai-sdlc.md#release)). There's no server, config or data step: the git download is pinned in `agent-runtime.lock.json`, which is compiled into the daemon. ⚠️ Confirm the Deployment rule: `ai-sdlc.md` has a Release checklist but no Deployment rule.
