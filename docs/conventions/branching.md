<!-- repo-conventions v2 -->
# Branching

The rules skills follow when they create a branch or open a PR in this repo. Long procedures live in their own docs, linked under Detail.

- Long-lived branches: `main` only. There are no flight branches.
- Start from: `main` for all work, hotfixes included.
- Branch names: `feat/`, `fix/`, `ui/`, `ci/`, `hotfix/` + a short name, for people and agents. `content/*` branches are made by the orso app when editing `site/`; `release/next` is kept by the release workflow. Don't create either by hand.
- PRs go into: `main`, for every kind of work. Never push to `main` directly.
- Slices of a feature (`/shipkit`): one branch and one PR per slice, named `feat/<feature-slug>-<issue>-<short>` (`fix/` for a fix).
  - Base it on `main` once its dependencies are merged.
  - If a dependency's PR is still open, branch from that PR's head and point the PR at that branch. When the dependency merges, retarget it to `main` (`gh pr edit <n> --base main`) and rebase.
  - A slice with two unmerged dependencies waits until one of them merges.
- Releases: `.github/workflows/release-pr.yml` keeps a `release/next` PR (`chore(release): vX.Y.Z`) open; merging it runs `release.yml`, which also builds the macOS app (`desktop-release.yml`). `deploy-site.yml` deploys `site/` to Cloudflare, with PR previews.
- Worktrees are temporary: remove after merge/push/PR (`git worktree remove` + `prune`) unless it has uncommitted changes — then ask.
- Detail: [docs/branch-protection.md](../branch-protection.md) (protecting `main`), [docs/desktop-release.md](../desktop-release.md) (desktop app builds and releases).
