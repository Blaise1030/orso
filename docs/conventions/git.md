<!-- repo-conventions v2 -->
# Git and pull requests

How commits and PRs are written in this repo. Agents creating a PR with an explicit body (`gh pr create --body` or `--body-file`) skip the PR template, so the rules live here too. Branch names and merge targets are in [branching.md](branching.md).

- Tracker: GitHub Issues, `Blaise1030/orso`. Branch/PR only when asked.

## Commits

- Format: `<type>(<scope>): <subject>`, conventional commits, imperative mood.
- Types: `feat`, `fix`, `perf`, `revert`, `test`, `ci`, `chore`, `docs`, `refactor`, `build`, `style`. `ui` is not a type: UI work is `feat(ui)` or `fix(ui)` (or another type with a UI scope).
- Scopes: free; common ones are `chat`, `content`, `changes`, `ci`, `e2e`, `ui`.
- `feat`, `fix`, `perf` and `revert` go into the CHANGELOG (`changelog.config.json`, changelogen); the other types don't.
- PRs are squash-merged, so the PR title becomes the commit on `main`.

## Pull requests

- Title: same as a commit, `<type>(<scope>): <summary>`.
- Exempt: PRs the orso app opens from `content/*` branches when editing `site/` (plain titles such as "Update landing page"), and the release bot's `chore(release): vX.Y.Z` PR from `release/next`.
- Description: follow the top-level headings of [`.github/pull_request_template.md`](../../.github/pull_request_template.md) even when passing the body yourself; a skill's own sections go under these headings.
- Evidence: a PR that changes UI embeds a demo video recorded with `/demokit` inline under **Evidence**: reference it in the body (`![demo](./docs/demos/<issue>-<slug>.mp4)`) and upload it with `gh pr create --attach <file>` or `gh pr edit <N> --attach <file>` (gh 2.105+), which rewrites the reference to the hosted video. Don't commit the video.
- Linking: GitHub closing keywords, `Fixes #<issue>`.
- Open as a draft until [verification](verification.md) passes.
- Mark ready only when CI is green on the PR's latest commit: wait for every CI job to finish (`gh pr checks <N> --watch`), and don't mark it ready while one is failing, pending or cancelled, or while a test you ran locally is failing or was killed before it finished. Crowdin's `pr-sync` fails on every PR (not available on the account's plan) and doesn't count. If CI fails after the PR is marked ready, move it back to draft (`gh pr ready <N> --undo`) and remove the `review` label until it's green again.
- Request review: mark the PR ready, then add the `review` label.
