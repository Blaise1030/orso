<!-- repo-conventions v2 -->
# Branching

The rules skills follow when they create a branch or open a PR in this repo. Long procedures live in their own docs, linked under Detail.

- Long-lived branches: `main`, plus a feature's integration branch while the feature is in flight, if its plan names one. It merges into `main` when the feature is done. There are no other flight branches.
- Start from: `main` for all work, hotfixes included.
- Branch names: `feat/`, `fix/`, `ui/`, `ci/`, `hotfix/` + a short name, for people and agents. `content/*` branches are made by the orso app when editing `site/`; `release/next` is kept by the release workflow. Don't create either by hand.
- PRs go into: `main`, for every kind of work. Never push to `main` directly.
- Slices of a feature: one branch and one PR per slice, named `feat/<feature-slug>-<issue>-<short>` (`fix/` for a fix).
  - Base it on the trunk once its dependencies are merged. The trunk is `main`, or the feature's integration branch when its plan names one (for example `features/pages-cms-parity`).
  - If a dependency's PR is still open, stack on it with GitHub stacked PRs (below) instead of waiting.
  - A slice with two unmerged dependencies waits until one of them merges: a stack is a single chain.
- Stacked PRs: use `gh stack` (`gh extension install github/gh-stack`), not hand-retargeted bases.
  - Start: `gh stack init --base <trunk> <lower-branch>` adopts the open dependency's branch (or `gh stack checkout <its PR>` if a stack exists), then `gh stack add <your-branch>` puts your branch on top.
  - Open PRs: `gh stack submit --auto`. It pushes every layer and opens the PRs as drafts, each based on the layer below. Then set each new PR's title and body with `gh pr edit` ([git.md](git.md)); `--auto` titles don't follow the commit format.
  - After a lower layer changes or merges: `gh stack sync` (fetch, cascade rebase, push with `--force-with-lease`). Don't merge the trunk into an upper layer by hand.
  - One layer, one slice: keep each PR reviewable on its own, and fix a lower layer's bug in that layer, not above it.
  - Merging: a human merges, bottom first. `gh stack merge <PR> --squash` merges everything up to that PR in one all-or-nothing step; each layer needs its local verification done first ([verification.md](verification.md)). `gh stack merge` checks nothing itself.
- Releases: `.github/workflows/release-pr.yml` keeps a `release/next` PR (`chore(release): vX.Y.Z`) open; merging it runs `release.yml`, which also builds the macOS app (`desktop-release.yml`). Write each release up once in `.github/release-notes.md` (in any PR to main): the release PR moves it, plus thanks for outside bug reporters, into the version's `CHANGELOG.md` section, which is the GitHub Release note and the site's `/changelog` entry; `node .github/scripts/release-notes.mjs social` prints the social post (also shown in the release PR). `deploy-site.yml` deploys `site/` to Cloudflare, with PR previews.
- Worktrees are temporary: remove after merge/push/PR (`git worktree remove` + `prune`) unless it has uncommitted changes — then ask.
- Worktree build cache: each worktree keeps its own `target/`. Don't share `CARGO_TARGET_DIR` across worktrees: parallel slices would block on cargo's lock and overwrite each other's `debug/orso`, which e2e runs. Compiled crates are shared through `sccache` instead (`brew install sccache`). To enable it, add an untracked `.cargo/config.toml` with `[build] rustc-wrapper = "<path to sccache>"` in a folder above your worktrees, so cargo finds it when it searches parent folders: the main checkout (excluded through `.git/info/exclude`) and the folder that holds your harness's worktrees (for T3, `~/.t3/worktrees/cms/`). The manual CI workflow doesn't use it. `sccache --show-stats` shows hits.
- Detail: [docs/branch-protection.md](../branch-protection.md) (protecting `main`), [docs/desktop-release.md](../desktop-release.md) (desktop app builds and releases).
