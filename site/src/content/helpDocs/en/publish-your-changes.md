---
title: Publish your changes
description: Merge your task and send it to your live site.
category: review-publish
order: 3
---

## Publish

Open the task's menu at the bottom of the window and choose **Publish**. orso merges the pull request into the live site. Your deploy then builds the site and puts it live. If you haven't shared the task yet, orso asks for the pull request's title first.

You don't have to wait for a review, unless your site requires one. A task that is still a draft is fine too: Publish marks it ready for you.

With the Astro template's [Cloudflare workflow](/help/publish-to-cloudflare/), the live site usually updates within a few minutes. orso says **It's live.** when the deploy has finished. Then open your site's address in your browser to check it. If orso says **Published, but this site isn't connected to a host yet.**, your changes are on GitHub but nothing went live: choose **How to connect it**.

## After publishing

Start a **New task** for your next piece of work. Keeping each task small and focused makes it easier to review and quicker to publish.

## If Publish isn't available

If **Publish** isn't in the menu at all, the site isn't on GitHub yet: choose **Share preview** to connect it.

When **Publish** is greyed out, the menu says why under it.

- **Make an edit first: there's nothing in this task to publish yet.**
- **A reviewer sent this task back.** Fix what they asked for, choose **Update preview**, then ask that reviewer to look again. The task stays sent back until they approve it or their review is dismissed on GitHub. See [Review a task](/help/review-a-change/).
- **This task was closed without publishing.** Start a **New task**.
- **Needs approval.** The live site is protected, so a reviewer has to approve the task first. See [Protect your main branch](/help/protect-your-main-branch/).
- **This task can't be published yet.** One of these is usually the reason:
  - Checks on the pull request failed. The task's menu says **Checks failing**; choose **View on GitHub** to see why.
  - The live site has moved on since you started. Choose **Sync with live site** first. See [Sync with the live site](/help/get-latest-and-resolve-conflicts/).
