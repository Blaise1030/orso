---
title: GitHub sign-in fails or repos are missing
description: Fix sign-in problems and missing repositories.
category: troubleshooting
order: 2
---

For the setup steps, see [Connect GitHub](/help/sign-in-with-github/).

## orso doesn't see your sign-in

- Open **Settings → GitHub** and check which steps still need doing.
- Run `gh auth status` in Terminal. If you aren't signed in, run `gh auth login --web`.
- orso looks for `gh` in Homebrew's folders and the system folders. If you installed `gh` somewhere else, reinstall it with Homebrew (`brew install gh`).
- After signing in with `gh`, wait a few seconds, or choose **Check again**.

## A repo is missing from the list

- You need write access to the repo. Ask its owner to add you.
- For organisation repos, the organisation may need to approve the GitHub CLI's access.

## Pushing or opening pull requests fails

Check that you still have write access, and that your sign-in hasn't expired. Running `gh auth login --web` again usually fixes it.
