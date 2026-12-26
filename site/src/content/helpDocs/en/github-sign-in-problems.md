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

![The GitHub settings with a Sign in with GitHub button](../../../assets/helpDocs/sign-in-with-github/sign-in.webp)

## orso signed you out after an update

orso now asks GitHub for access to only the repositories you choose. If you signed in with an older version, orso signs you out once and says why. Choose **Sign in with GitHub** again and pick your repositories on GitHub. Then remove the old orso app: on GitHub, open **Settings → Applications → Authorized OAuth Apps**.

## A repo is missing from the list

- The list shows five repos at a time, the most recently pushed first. Type part of the name in the search box to find others.
- You need write access to the repo to share changes, and **Connect to GitHub** lists only repos you can write to. Ask its owner to add you.
- orso may only see the repos you chose for it on GitHub. If orso shows **Choose repositories on GitHub** or **Manage repository access**, choose it, add the repo on GitHub, then come back to orso: the list updates by itself.
- For organisation repos, an organisation owner may need to approve **orso** the first time (on GitHub: the organisation's **Settings**, under **Third-party access** or **GitHub Apps**). Until then, its repos don't appear.

![Your repositories, with a search box above the list](../../../assets/helpDocs/github-sign-in-problems/repo-list.webp)

## orso needs your permission to upload a deploy workflow

Some sites, such as those made from the Astro starter, include a deploy workflow: a file that tells GitHub how to publish the site. GitHub accepts it from orso only after you approve that permission.

1. In the message, choose **Approve on GitHub** and accept orso's new permissions.
2. Come back to orso. In **Connect to GitHub**, choose **Retry**. For a draft, choose **Share preview** or **Publish** again.

![The Connect to GitHub dialog saying orso needs your permission, with Approve on GitHub and Retry](../../../assets/helpDocs/github-sign-in-problems/approve-on-github.webp)

Your site stays linked to its repo in the meantime. If there's no **Approve on GitHub** button, or nothing to approve, ask whoever set up orso's GitHub access.

If you sign in with the GitHub CLI, orso shows GitHub's own message instead. Run `gh auth refresh --scopes workflow` in Terminal, then try again.

## Pushing or opening pull requests fails

Check that you still have write access, and that your sign-in hasn't been revoked on GitHub. Signing out and choosing **Sign in with GitHub** again usually fixes it.
