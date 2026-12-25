---
title: Share a preview
description: Push your task and open a pull request others can review.
category: review-publish
order: 1
---

When your task is ready for others to see, move the pointer to the bottom edge of the window, choose the task's name to open its menu, then **Share preview**. If there's nothing in the task yet, make an edit first.

If the site isn't on GitHub yet, **Share preview** opens **Connect to GitHub** instead (see [Create your first site](/help/create-your-first-site/)). Connecting doesn't share your task: choose **Share preview** again when it's done. The same happens if a site was linked but its upload failed, and the dialog offers **Retry**. **Publish** does the same in that case.

## What happens

1. orso pushes your task's branch to GitHub.
2. It opens a draft pull request into `main`, the live site's branch, with the task's title. Renaming the pull request on GitHub doesn't rename the task in orso.
3. If your site uses the Astro template's deploy workflow ([set it up](/help/publish-to-cloudflare/)), the pull request gets its own deployed preview. Once the deploy finishes, **Open deployed preview** appears in the task's menu.

Send the preview link to anyone who needs to see the task. They don't need orso to open it.

## Keep working

You can keep editing after you share. Once a task is shared, the menu item reads **Update preview**. Choose it to push your latest work to the same pull request, and the preview updates.

## If your task changes a GitHub workflow

Files in `.github/workflows` tell GitHub what to run, and they can use your repository's secrets, such as the keys that deploy your site. If your task, or the assistant working on it, changed one, **Share preview**, **Send for review** and **Publish** first show **This draft changes what GitHub runs** with the files' names. Nothing is sent until you confirm. If you didn't expect the change, choose **Cancel** and look at the files under **Changes** in the task's menu.

orso doesn't send such a task by itself after you [resolve a conflict](/help/get-latest-and-resolve-conflicts/) either: choose **Update preview** when you're ready.

## Send for review

A new pull request starts as a draft. When you are finished, open the task's menu and choose **Send for review**. The task then shows up in your reviewers' **Reviews** inbox. See [Review a task](/help/review-a-change/).

Changed your mind? orso can't undo this. Choose **View on GitHub** and convert the pull request back to a draft there.

## Labels

orso adds the `orso` label to its pull requests so reviewers can filter them. You can change this with `prLabels` in `orso.yml`. See [Configure orso.yml](/help/configure-orso-yml/).

## A hint about protecting main

If anyone with access can merge into `main` without a review, orso shows a hint after you share. See [Protect your main branch](/help/protect-your-main-branch/).
