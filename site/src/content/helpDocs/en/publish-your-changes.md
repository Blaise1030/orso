---
title: Publish your changes
description: Merge your task and send it to your live site.
category: review-publish
order: 3
---

## Publish

Open the task's menu at the bottom of the window and choose **Publish**. orso merges the pull request into the live site. Your deploy then builds the site and puts it live.

You don't have to wait for a review, unless your site requires one. A task that is still a draft is fine too: Publish marks it ready for you.

With the template's [Cloudflare workflow](/help/publish-to-cloudflare/), the live site usually updates within a few minutes. Choose **Open live site** to check it.

## After publishing

Start a **New task** for your next piece of work. Keeping each task small and focused makes it easier to review and quicker to publish.

## If Publish isn't available

When **Publish** is greyed out, the menu says why under it.

- **Make an edit first: there's nothing in this task to publish yet.**
- **A reviewer sent this task back.** Fix what they asked for, then [share it again](/help/share-a-preview/). See [Review a task](/help/review-a-change/).
- **This task was closed without publishing.** Start a **New task**.
- **This task can't be published yet.** One of these is usually the reason:
  - The task still needs an approval, because the live site is protected. See [Protect your main branch](/help/protect-your-main-branch/).
  - Checks on the pull request failed. The task's menu says **Checks failing**; choose **View on GitHub** to see why.
  - The live site has moved on since you started. Choose **Sync with live site** first. See [Sync with the live site](/help/get-latest-and-resolve-conflicts/).
