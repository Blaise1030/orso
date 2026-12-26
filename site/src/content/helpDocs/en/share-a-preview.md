---
title: Share a preview
description: Push your draft and open a pull request others can review.
category: review-publish
order: 1
---

When your draft is ready for others to see, move the pointer to the bottom edge of the window, choose the draft's name to open its menu, then **Share preview**. If there's nothing in the draft yet, make an edit first.

![The draft's menu with Share preview marked](../../../assets/helpDocs/share-a-preview/share-preview.webp)

If the site isn't on GitHub yet, **Share preview** opens **Connect to GitHub** instead (see [Create your first site](/help/create-your-first-site/)). Connecting doesn't share your draft: choose **Share preview** again when it's done. The same happens if a site was linked but its upload failed, and the dialog offers **Retry**. **Publish** does the same in that case.

## What happens

1. orso pushes your draft's branch to GitHub.
2. It opens a draft pull request into `main`, the live site's branch, titled with the draft's name. Renaming the pull request on GitHub doesn't rename the draft in orso.
3. If your site uses the Astro template's deploy workflow ([set it up](/help/publish-to-cloudflare/)), the pull request gets its own deployed preview. Once the deploy finishes, **Open deployed preview** appears in the draft's menu.

![The draft's menu with Open deployed preview marked](../../../assets/helpDocs/publish-to-cloudflare/deployed-preview.webp)

Send the preview link to anyone who needs to see the draft. They don't need orso to open it.

## Keep working

You can keep editing after you share. Once a draft is shared, the menu item reads **Update preview**. Choose it to push your latest work to the same pull request, and the preview updates.

![A shared draft's menu with Update preview marked](../../../assets/helpDocs/share-a-preview/update-preview.webp)

## If your draft changes a GitHub workflow

Files in `.github/workflows` tell GitHub what to run, and they can use your repository's secrets, such as the keys that deploy your site. If your draft, or the assistant working on it, changed one, **Share preview**, **Send for review** and **Publish** first show **This draft changes what GitHub runs** with the files' names. Nothing is sent until you confirm. If you didn't expect the change, choose **Cancel** and look at the files under **Changes** in the draft's menu.

![The warning "This draft changes what GitHub runs", naming the workflow file, with Cancel and Send to GitHub](../../../assets/helpDocs/share-a-preview/workflow-warning.webp)

orso doesn't send such a draft by itself after you [resolve a conflict](/help/get-latest-and-resolve-conflicts/) either: choose **Update preview** when you're ready.

## Send for review

A new pull request starts as a draft on GitHub. When you are finished, open the draft's menu and choose **Send for review**. The draft then shows up in your reviewers' **Reviews** inbox. See [Review a draft](/help/review-a-change/).

![The draft's menu with Send for review marked](../../../assets/helpDocs/share-a-preview/send-for-review.webp)

Changed your mind? orso can't undo this. Choose **View on GitHub** and convert the pull request back to a draft there.

## Labels

orso adds the `orso` label to its pull requests so reviewers can filter them. You can change this with `prLabels` in `orso.yml`. See [Configure orso.yml](/help/configure-orso-yml/).

## A hint about protecting main

If anyone with access can merge into `main` without a review, orso shows a hint after you share. See [Protect your main branch](/help/protect-your-main-branch/).

![The hint "Protect main so merges need review", with Branch settings and How to links](../../../assets/helpDocs/protect-your-main-branch/orsos-hint.webp)
