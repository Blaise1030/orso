---
title: Connect GitHub
description: Connect orso to GitHub so it can open your repos and share your changes.
category: getting-started
order: 3
---

orso uses GitHub to open your site, push your changes and open pull requests. You sign in from inside orso: there's nothing to install. If something goes wrong, see [GitHub sign-in fails or repos are missing](/help/github-sign-in-problems/).

## Connect GitHub

1. Choose **Connect GitHub** in the top-right. This opens **Settings → GitHub**. (The setup screen shows the same step.)
2. Choose **Sign in with GitHub**. orso shows a one-time code, with a button to copy it.
3. Choose **Open GitHub**, enter the code, and approve **orso**.
4. Back in orso, the step finishes by itself.

There's no Git step: Git comes with the site builder download, which orso starts by itself the first time you open it.

When you're connected, your avatar appears in the top-right, and **Clone…** on the Projects screen lists your repos. See [Open or clone a project](/help/open-a-project/). If orso shows **Choose repositories on GitHub** or **Manage repository access**, use it to pick which repos orso can use. Until you do, the list can be empty.

orso keeps your GitHub sign-in in `.orso/github.json` inside your projects folder (`~/orso-projects` unless you changed it), readable only by your Mac user account. To sign out, choose your avatar, then **Sign out**.

### Already use the GitHub CLI?

If you're signed in to the GitHub CLI (`gh`), orso uses that sign-in and stores nothing of its own. Sign out of it with `gh auth logout` in Terminal.

## Who your commits are from

Commits use your Git name and email when they are set (`git config user.name` and `user.email`, for example with `--global`). Otherwise they use your GitHub name and its noreply address. If you aren't signed in to GitHub either, they're from **orso** (`orso@localhost`).

Pages CMS's `settings.commit.identity` (`app` or `user`) is accepted in `orso.yml` for compatibility and ignored: orso always commits as the signed-in user above, never as a GitHub App.

## You need write access

To edit a site that already lives on GitHub, you need write access to its repo.
