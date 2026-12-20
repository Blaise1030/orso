# Protect `main` so merges need review

orso publishes every change as a draft pull request into `main`. Without a branch
protection rule, anyone with push access can merge that pull request (or push to `main`
directly) without a review. orso never sets protection for you; a repository admin
does it once in GitHub.

## When orso shows the hint

After **Share preview**, orso asks GitHub about `main` in two ways at once: the branch's
`protected` flag (`GET /repos/{owner}/{repo}/branches/main`) and repository rulesets
(`GET /repos/{owner}/{repo}/rules/branches/main`). Neither needs admin access.

| GitHub answers | Meaning | Hint |
|----------------|---------|------|
| `protected: true`, or a ruleset with a "require a pull request" rule | `main` is protected | hidden |
| `protected: false`, and no ruleset requires a pull request | `main` is unprotected | shown |
| any error, or no answer within 3 seconds | GitHub did not say | hidden |

GitHub sets `protected` for a classic protection rule and for any ruleset on `main`, even
one that doesn't require a pull request.

**Dismiss** hides the hint for that project for good. orso remembers it in the
project registry (`{projects-dir}/.orso/projects.json`), so it stays hidden after a
reload or restart. Other projects still show it.

## Add the rule

1. Open the hint's **Branch settings** link, or on GitHub go to the repository →
   **Settings** → **Branches** (or **Rules** → **Rulesets**).
2. **Add branch protection rule** (or **New branch ruleset**) for `main`.
3. Tick **Require a pull request before merging** and **Require approvals** (1 or more).
4. Optional: **Do not allow bypassing the above settings**, so admins also go through review.
5. Save.

The next **Share preview** on this repository will not show the hint.
