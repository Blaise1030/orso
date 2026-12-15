---
title: GitHub sign-in fails or repos are missing
description: Fix sign-in problems and missing repositories.
category: troubleshooting
order: 2
---

For the setup steps, see [Connect GitHub](/help/sign-in-with-github/).

## orso doesn't see your sign-in

- Open **Settings → GitHub** and choose **Sign in with GitHub** again.
- If the code expired, or you cancelled on GitHub, start again: each code works for about 15 minutes.
- Signed in with the GitHub CLI instead? Run `gh auth status` in Terminal. If you aren't signed in, run `gh auth login --web`.

## A repo is missing from the list

- You need write access to the repo. Ask its owner to add you.
- For organisation repos, an organisation owner may need to approve **orso** the first time (on GitHub: the organisation's **Settings → Third-party access**). Until then, its repos don't appear.

## Pushing or opening pull requests fails

Check that you still have write access, and that your sign-in hasn't been revoked on GitHub. Signing out and choosing **Sign in with GitHub** again usually fixes it.
