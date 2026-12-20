---
title: Set up your site with the agent skill
description: Let a coding agent check your repo and write orso.yml for you.
category: existing-site
order: 2
---

orso ships a skill that teaches coding agents how to set up a site for orso. This is the recommended way to bring an existing site in.

## 1. Install the skills

In your site's repo, run:

```sh
npx skills add Blaise1030/orso --skill setup-orso       # adopt or update orso in a repo
npx skills add Blaise1030/orso --skill working-in-orso  # day-to-day editing rules
```

## 2. Ask your agent

Open your coding agent (such as Claude Code, Codex or Cursor) in the repo and ask:

> Set up this site for orso.

## What the skill does

1. **Checks the repo** against every requirement in [Is my site compatible?](/help/is-my-site-compatible/) and reports each one as passing, failing or not applicable.
2. **Writes `orso.yml` on a new branch,** with a separate commit for each step so you can review them:
   - `content`, describing the collections and files you want to edit ([see how](/help/make-collections-editable/))
   - `dev`, `install` or `root`, only when the defaults don't fit
   - `DESIGN.md`, if you want one

   It doesn't add code to your site. If your site has code from an older orso (an `orso-astro` package, or orso's integration in your config and content loaders), the skill removes it and moves your collections into `content`.
3. **Verifies** that the dev server starts and the build passes before it reports back.

## 3. Review and merge

Read through the branch, open a pull request and merge it into `main`. Then open it in orso: **Open project…** if the repo is already on your Mac, or **Clone…** to fetch it from GitHub. See [Open or clone a project](/help/open-a-project/).

## Updating later

Run the same request again to update `orso.yml` when your site changes.
