---
title: Connect GitHub
description: Connect orso to GitHub so it can open your repos and share your changes.
category: getting-started
order: 3
---

orso uses GitHub to open your site, push your changes and open pull requests. It doesn't have a GitHub sign-in of its own. Instead, it uses the GitHub CLI (`gh`), which you install and sign in to once in Terminal. If something goes wrong, see [GitHub sign-in fails or repos are missing](/help/github-sign-in-problems/).

## Connect GitHub

1. Choose **Connect GitHub** in the top-right. This opens **Settings → GitHub**.
2. Follow the steps shown there. Each one shows a command, ready to copy or run in Terminal:
   - **Install Git**, if your Mac doesn't have it yet: `xcode-select --install`. This step only appears when Git is missing.
   - **Install the GitHub tools**: `brew install gh`. No Homebrew? Download the installer from cli.github.com.
   - **Sign in to GitHub**: `gh auth login --web`. It shows a one-time code. Press Enter to open GitHub in your browser, then paste the code there.
3. orso checks every few seconds and ticks off each step when it's done. Choose **Check again** if you don't want to wait.

When you're connected, your avatar appears in the top-right and **Open a project** lists your repos.

orso never stores your GitHub token. It asks `gh` whenever it needs GitHub. To sign out, run `gh auth logout` in Terminal.

## Who your commits are from

Commits use your global Git name and email when they are set (`git config --global user.name` and `user.email`). Otherwise they use your GitHub name and its noreply address.

Pages CMS's `settings.commit.identity` (`app` or `user`) is accepted in `orso.yml` for compatibility and ignored: orso always commits as the signed-in user above, never as a GitHub App.

## You need write access

To edit a site that already lives on GitHub, you need write access to its repo.
