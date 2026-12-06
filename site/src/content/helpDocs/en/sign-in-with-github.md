---
title: Sign in with GitHub
description: Connect orso to GitHub so it can open your repos and create pull requests.
category: getting-started
order: 3
---

orso uses GitHub to clone your site, push your changes and open pull requests. There are two ways to sign in. If something goes wrong, see [GitHub sign-in fails or repos are missing](/help/github-sign-in-problems/).

## Easiest: the GitHub CLI

1. Install the GitHub CLI: `brew install gh`, or download it from cli.github.com.
2. Run `gh auth login` once and follow the prompts.
3. Open the Orso app.

Your avatar and name appear in the top-right, and **Open a project** lists your repos.

orso never stores your token in this mode. It asks `gh` whenever it needs GitHub. To sign out, run `gh auth logout`.

Orso looks for `gh` in the usual places: Homebrew (`/opt/homebrew/bin` or `/usr/local/bin`) and the system folders. If you installed `gh` somewhere else, reinstall it with Homebrew.

## Without the GitHub CLI

An organisation admin can set up in-app sign-in once:

1. On GitHub, go to **Settings → Developer settings → OAuth Apps → New OAuth App**. For an organisation, use the organisation's settings.
2. Name it `orso`. Any homepage URL and callback URL you control will do.
3. Tick **Enable Device Flow** and copy the **Client ID**. You don't need a secret.
4. If your organisation restricts OAuth apps, approve orso under **Third-party access**.

Everyone then gives Orso that client ID. Run this once in Terminal, then quit and reopen Orso:

```sh
launchctl setenv ORSO_GITHUB_CLIENT_ID <client-id>
```

The setting lasts until you restart your Mac. Run it again after a restart, or add it to a login script.

Choose **Sign in with GitHub** in the top-right and enter the code GitHub shows you. orso asks for the `repo` scope (to clone and push) and `read:user` (to put your name on commits).

## Who your commits are from

Commits use your global Git name and email when they are set (`git config --global user.name` and `user.email`). Otherwise they use your GitHub name and its noreply address.

Pages CMS's `settings.commit.identity` (`app` or `user`) is accepted in `orso.yml` for compatibility and ignored: orso always commits as the signed-in user above, never as a GitHub App.

## You need write access

To edit a site that already lives on GitHub, you need write access to its repo.
