---
title: Publish your changes
description: Merge your draft and send it to your live site.
category: review-publish
order: 3
---

## Publish

Open the draft's menu at the bottom of the window and choose **Publish**. orso merges the pull request into the live site. Your deploy then builds the site and puts it live. If you haven't shared the draft yet, orso asks for the pull request's title first.

![An approved draft's menu with Publish marked](../../../assets/helpDocs/publish-your-changes/publish.webp)

You don't have to wait for a review, unless your site requires one. A pull request that GitHub still shows as a draft is fine too: Publish marks it ready for you.

With the Astro template's [Cloudflare workflow](/help/publish-to-cloudflare/), the live site usually updates within a few minutes. orso says **It's live.** when the deploy has finished. Then open your site's address in your browser to check it. If orso says **Published, but this site isn't connected to a host yet.**, your changes are on GitHub but nothing went live: choose **How to connect it**.

## After publishing

orso takes you back to the live site. Your next edit starts a new draft. Keeping each draft small and focused makes it easier to review and quicker to publish.

## If Publish isn't available

If **Publish** isn't in the menu at all, the site isn't on GitHub yet: choose **Share preview** to connect it.

When **Publish** is greyed out, the menu says why under it.

![The draft's menu with Publish greyed out and the reason under it: make an edit first](../../../assets/helpDocs/publish-your-changes/publish-not-available.webp)

- **Make an edit first: there's nothing in this draft to publish yet.**
- **A reviewer sent this draft back.** Fix what they asked for, choose **Update preview**, then ask that reviewer to look again. The draft stays sent back until they approve it or their review is dismissed on GitHub. See [Review a draft](/help/review-a-change/).
- **This draft was closed without publishing.** Start a **New draft**.
- **Needs approval.** The live site is protected, so a reviewer has to approve the draft first. See [Protect your main branch](/help/protect-your-main-branch/).
- **This draft can't be published yet.** One of these is usually the reason:
  - Checks on the pull request failed. The draft's menu says **Checks failing**; choose **View on GitHub** to see why.
  - The live site has moved on since you started. Choose **Sync with live site** first. See [Sync with the live site](/help/get-latest-and-resolve-conflicts/).
