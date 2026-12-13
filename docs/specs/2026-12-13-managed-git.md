# Managed git on macOS

- Status: approved (2026-12-13; re-approved with F2.6 and the spike results)
- Tracker: #291
- Cost: unknown · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-13

| Area | Change | Owner (Platform reviews seams) |
|---|---|---|
| `agent-runtime.lock.json`, `src/assistant/runtime/` | git becomes a managed runtime (macOS) | Assistant |
| `src/git.rs` | one lookup for the git binary; `git_not_ready` check | Tasks & publishing (shared file) · Platform reviews |
| 14 other git call sites in `src/changes/`, `src/preview/`, `src/github/`, `src/projects/`, `src/content/`, `src/review/` | use `src/git.rs`'s binary | each module |
| `src/domain/error.rs` | new code `git_not_ready` | Platform |
| startup (`src/lib.rs` / `src/composition.rs`) | start the git download on macOS | Platform |
| `src/chat/http.rs` | `ORSO_REAL_GIT` = managed git | Assistant |
| `tests/architecture.rs` | no git process outside `src/git.rs` | Platform |
| `src/terminal/mod.rs` | drop `xcode-select --install` from the allowlist | Assistant · Platform reviews |
| `src/settings/http/setup.rs`, `web/src/core/types.ts` | `git` runtime status on the wire | Sites & onboarding · Platform reviews |
| `web/src/app/SetupCheck.vue`, `web/src/modules/github/`, `web/src/modules/assistant/` | Site builder card waits for git; Git row and `xcode-select` step removed; "Downloading Git…" state | Sites & onboarding, Review & collaboration, Assistant |

## Problem

On a Mac without Apple's developer tools, orso can't run git, and nearly everything in orso needs git: opening a site, tasks, syncing, publishing, preview builds and the assistant.

- Onboarding step 3 asks the user to run `xcode-select --install` (`web/src/modules/github/guide.ts:6`). That opens a separate macOS dialog and downloads several gigabytes of Apple developer tools, often taking 10 to 30 minutes, only to get `git`.
- Until they do, `/usr/bin/git` is a stand-in that pops up macOS's install offer the first time anything runs it. orso detects the stand-in for the setup screen (`src/settings/http/setup.rs:960`), but the daemon still runs plain `"git"` in 25 places, and the git shim hands the assistant's git calls to the first `git` on `PATH` (`src/chat/http.rs:267`). So the popup can appear at any moment.
- orso already downloads Node itself as "the site builder" (onboarding step 2), pinned with checksums in `agent-runtime.lock.json`. Git is the last developer tool a Mac user must install by hand, apart from the GitHub CLI, which a separate spec removes (see Out of scope).

## Terms

- **Managed git:** the portable git build orso downloads into its runtimes folder, the way it downloads Node. Source: GitHub Desktop's `dugite-native` releases (v2.56.1: 63 MB on Apple silicon, 67 MB on Intel).
- **Site builder:** what onboarding step 2 calls orso's managed tools: Node today; Node and git after this spec.
- **Git stand-in:** macOS's `/usr/bin/git` on a Mac without the developer tools.
- **Assistant:** orso's chat agent (Claude Code, OpenCode, Codex or Cursor).
- **Git shim:** `src/git_shim.rs`. A `git` launcher placed first on the assistant's `PATH`; it allows some git commands and passes them to the git named by `ORSO_REAL_GIT`.
- **Runtime events:** the daemon's existing `setup.runtime` events, which tell the UI a managed runtime's download progress and readiness.

## Flows

### F1: A new Mac user sets up orso without developer tools
`New user on a Mac with no developer tools opens orso → git is already downloading → in step 2 clicks Download on "Site builder" → sees one progress bar → sees Ready → step 3 shows no Git row and no xcode-select command`

Acceptance criteria:
- F1.1: Given macOS and managed git not installed, when the daemon starts, then it starts downloading managed git without any user action.
- F1.2: Given step 2, then the "Site builder" card shows one size: the download size of whatever is still missing (Node, git, or both).
- F1.3: Given the user clicks Download, then Node downloads, and the card shows one progress bar covering Node and git together. It shows Ready only when both are installed and their checksums match `agent-runtime.lock.json`.
- F1.4: Given git is already installed and Node isn't, then the card shows Node's size only.
- F1.5: Given either download fails, then the card shows the error and a Retry button, and Retry downloads only what is missing.
- F1.6: Given macOS, when the user reaches step 3, then there is no Git row and no `xcode-select --install` command, and the terminal allowlist no longer contains `xcode-select --install`.
- F1.7: Given a Mac with no developer tools, set up with the `qa-onboarding-sandbox` skill, when a new user completes onboarding, opens the starter site and asks the assistant to make and commit a change, then `/usr/bin/git` never runs and no macOS install dialog appears.

### F2: orso runs its own git for everything
`orso does any git operation → it runs managed git, never the system git`

Acceptance criteria:
- F2.1: Given macOS and managed git installed, when the daemon runs any git command, then it runs the managed git binary.
- F2.2: `tests/architecture.rs` fails when any file in `src/` other than `src/git.rs` starts a process named `git`, written as `Command::new("git")` with or without a module path (`std::process::`, `tokio::process::`). Test code (`#[cfg(test)]`) is exempt. The git shim's `exec` of `ORSO_REAL_GIT` is the one listed exception.
- F2.3: Given macOS and managed git not installed, when an API action needs git, then the API answers `503` with the code `git_not_ready` and runs no git.
- F2.4: Given Linux, then the daemon runs the system `git` as today and downloads no git.
- F2.5: Given the user's `~/.gitconfig` sets a value orso doesn't override (for example `core.excludesFile`), when managed git runs, then that value applies, as it does with the system git today.
- F2.6: Given macOS and managed git not installed, when background work needs git (a preview snapshot build, a conflict preview, the project scan), then it records no failure (nothing cached as "not a repo" or "failed") and logs it at most once, and it runs again when git is ready.

### F3: Using orso while git downloads
`Mac user (new, or upgrading from an older orso) does something that needs git while git downloads → sees "Downloading Git…" with progress → it continues on its own when git is ready`

Acceptance criteria:
- F3.1: Given git is downloading, when the user opens a project, then the project screen shows "Downloading Git…" with progress (from runtime events), and opens the project when git is ready, with no click and no restart.
- F3.2: Given git is downloading and a project is open, then controls that need git (new task, sync, publish, start a chat) are disabled with the label "Downloading Git…", and they turn on when runtime events report git ready.
- F3.3: Given an API call still returns `git_not_ready` (a race), then the UI shows "Downloading Git…", not a generic error.
- F3.4: Given the download fails, then the UI shows the error with a Retry button, and the daemon does not retry in a loop.
- F3.5: Given the lock pins a newer git than the one installed, then git shows "Update available" as Node does (`RuntimePhaseKind::UpdateAvailable`).

### F4: The assistant uses managed git
`Assistant runs git in a chat → the shim runs managed git`

Acceptance criteria:
- F4.1: Given macOS, when a chat starts, then `ORSO_REAL_GIT` in the assistant's environment is the managed git path, not the first `git` on `PATH`.
- F4.2: Given macOS, when a chat, the built-in terminal, an `npm` install or a dev server starts, then its `PATH` has the managed git folder before `/usr/bin`, with the shim folder still first for chats.
- F4.3: Given the assistant runs `git status` or `git commit`, then the shim runs managed git and the command succeeds.

**Test levels:** Rust unit tests for F2.1, F2.3, F2.4, F2.6 and F4.1–F4.2; `tests/architecture.rs` for F2.2; integration tests in `tests/` for the `git_not_ready` code and the `git` wire field; web component tests for F1.2–F1.6 and F3.1–F3.3; e2e for F1.7. The plan assigns each one.

## Approach

orso adds git as a managed runtime beside Node and, on macOS, starts downloading it as soon as the daemon starts, for new and existing users alike. Every git process (the daemon's, the assistant's, and those of tools orso starts) runs that git. The onboarding Site builder card waits for both Node and git. Linux keeps the system git.

Rejected:
- **Bundle git inside `orso.app`:** the installer grows from about 20 MB to about 83 MB, and git would need its own update path. The managed runtime already has checksums, progress and "Update available".
- **gix or libgit2 in the daemon:** gix can't push, libgit2 is a rewrite of every git call, and the assistant still needs a git program.
- **Keep the system git and show a banner offering the developer tools:** the user still downloads several gigabytes from Apple.
- **Use the system git when present, managed git otherwise:** two gits behave differently; the owner chose one git everywhere.
- **Download git only when the user clicks the Site builder button:** existing users would need a second path; starting at launch covers everyone with one path.

Shapes:

```jsonc
// agent-runtime.lock.json (CHANGED): a "git" runtime, macOS targets only
"git": {
  "version": "2.56.1",
  "artifacts": {
    "darwin-arm64": { "asset": "dugite-native-v2.56.1-238326e-macOS-arm64.tar.gz",
                      "url": "https://github.com/desktop/dugite-native/releases/download/v2.56.1/…",
                      "assetSha256": "…", "downloadBytes": 63505330,
                      "executable": "bin/git", "format": "tar.gz" },
    "darwin-x64":   { … }
  }
}
```

```rust
// src/assistant/runtime/descriptors.rs (CHANGED)
pub enum RuntimeId { Node, Git /* NEW: not a chat provider, macOS only */, OpenCode, Claude, Codex, Cursor }

// The install step writes a launcher, <root>/orso-bin/git, that finds its own folder,
// sets GIT_EXEC_PATH, GIT_TEMPLATE_DIR and GIT_CONFIG_SYSTEM, and execs <root>/bin/git
// (the spike showed dugite-native's git needs these three to run from any folder).

// src/git.rs (CHANGED): the binary is looked up here, so the git helpers keep taking only `dir`.
// Startup sets it; a subscriber to runtime events updates it when a git install or update finishes.
pub enum GitBin { System /* Linux, and unit tests that set nothing */, NotReady, Managed(PathBuf /* the launcher */) } // NEW
pub fn set_git_bin(bin: GitBin);                      // NEW
pub(crate) fn git_bin() -> Result<PathBuf, ApiError>; // NEW: Managed → launcher; NotReady → Err(git_not_ready); System → "git"
pub(crate) fn command() -> Result<tokio::process::Command, ApiError>; // NEW: every git process starts here
// run, run_env, run_with_index (CHANGED) use command(); the 14 call sites outside git.rs move to it.

// src/domain/error.rs (CHANGED)
ErrorCode::GitNotReady // "git_not_ready", HTTP 503

// src/chat/http.rs (CHANGED): ORSO_REAL_GIT = git_bin() on macOS
// startup (CHANGED): on macOS, start downloading RuntimeId::Git when it is missing
```

`child_path()` (`src/assistant/runtime/resolve.rs:410`) adds every managed runtime's bin folder to `PATH`; for git it adds `orso-bin` (the launcher), never `bin`, which can't run HTTPS on its own.

```ts
// web/src/core/types.ts (CHANGED): GET /api/setup/runtimes
interface SetupSnapshot { node: RuntimeStatus | null; git: RuntimeStatus | null /* NEW; null on Linux */; providers: … }
// SetupStatus.git keeps its meaning ("git can run"); on macOS it is true only once managed git is installed.
```

The UI keeps git's status from `GET /api/setup/runtimes` and runtime events in the existing runtime store, and every "Downloading Git…" state in F3 reads from it.

**Spike results (2026-12-13):**
1. **It doesn't run from any folder on its own.** It needs `GIT_EXEC_PATH`, `GIT_TEMPLATE_DIR` and `GIT_CONFIG_SYSTEM`. With them, init, commit, HTTPS clone and git-lfs all work. Hence the launcher.
2. **Its own config is harmless.** It only includes `/etc/gitconfig` and sets one Azure DevOps option. It has no keychain credential helper; orso supplies credentials per command.
3. **macOS runs it.** It's ad-hoc signed and nothing blocked it. It takes 150 MB once unpacked.

## Out of scope

- Linux and Windows managed git.
- gix or libgit2.
- An in-app updater. Until there is one, a git security fix reaches users only when they install a new orso release (follow-up issue).
- Safety settings such as turning off hooks for every git call or refusing submodules: a separate issue, because it could break sites that use pre-commit hooks.
- **GitHub sign-in without the GitHub CLI** (device flow, removing `brew install gh` from onboarding): a separate spec, written after this one. Removing `git fetch` from the assistant's allowlist moves there too, because the reason for it is sign-in: without the GitHub CLI's credential helper, the assistant's `fetch` on a private repo has no credentials.
- npm packages that compile native code (`node-gyp`) still need Apple's compilers. The starter's packages don't.

## Open questions

None. Decisions from the interview:
- Q: One spec or two? → A: Two; managed git first, GitHub sign-in second.
- Q: How does git appear in onboarding? → A: Inside the existing "Site builder" card: one button, one progress bar.
- Q: What happens for existing users? → A: Download in the background without asking; git features wait with "Downloading Git…".
- Q: Which platforms? → A: macOS only; Linux keeps the system git.

## Release notes

orso no longer needs Apple's developer tools on a Mac: it downloads its own copy of Git, so setting up a new Mac takes one download instead of a 30-minute Xcode install.
