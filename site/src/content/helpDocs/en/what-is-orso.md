---
title: What is orso?
description: A Mac app for editing your site, which stays in your own Git repo.
category: getting-started
order: 1
---

orso is a Mac app for editing your website. You edit pages in a visual editor, ask a coding agent to make changes, check everything in a live preview, and publish through an ordinary GitHub pull request.

## How it works

- **Your site is an ordinary web project, with no orso code in it.** It lives in a Git repo on GitHub that you own. If you stop using orso, the site still builds and deploys without it.
- **orso runs on your Mac.** Your repo, its preview and the assistant all run on your own computer. orso hosts nothing.
- **Every edit happens on a draft.** A draft is a Git branch with a readable title, such as "Update pricing page". Your live site never changes until you publish.
- **Publishing is a pull request.** You [share a preview](/help/share-a-preview/), a teammate [reviews it](/help/review-a-change/) and approves it, and [publishing](/help/publish-your-changes/) merges it into your repo's default branch, usually `main`, which deploys your live site.

![orso with a site open on the Preview tab and the assistant at the bottom right](../../../assets/helpDocs/tour-of-the-workspace/preview-tab.webp)

## What you need

- A Mac with macOS 13 or later, on Apple Silicon or Intel. Windows and Linux are not supported.
- A GitHub account, to open your sites and share changes. You sign in from inside orso. See [Connect GitHub](/help/sign-in-with-github/).
- An assistant, such as Claude Code. You can use your existing Claude Code subscription. See [Choose an assistant](/help/choose-an-assistant/).

orso downloads the site builder (Node and Git) for you. The assistant is installed with a Terminal command that orso shows you.

## Where to go next

- [Install orso](/help/install-orso/) to get set up.
- [Create your first site](/help/create-your-first-site/) if you are starting from scratch.
- [Is my site compatible?](/help/is-my-site-compatible/) if you already have a site.

orso is free and open source under the MIT licence.
