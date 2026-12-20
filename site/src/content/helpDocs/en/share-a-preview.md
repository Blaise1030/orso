---
title: Share a preview
description: Push your task and open a pull request others can review.
category: review-publish
order: 1
---

When your task is ready for others to see, choose **Share preview** in the header. On a narrow window it's in the **⋯** menu at the right of the header. If there's nothing in the task yet, make an edit first.

If the site isn't on GitHub yet, **Share preview** opens **Connect to GitHub** instead (see [Create your first site](/help/create-your-first-site/)). Connecting doesn't share your task: choose **Share preview** again when it's done. The same happens if a site was linked but its upload failed, and the dialog offers **Retry**. **Publish** does the same in that case.

## What happens

1. orso pushes your task's branch to GitHub.
2. It opens a draft pull request into `main`, the live site's branch, with the task's title. From then on the task shows the pull request's title, so renaming the pull request on GitHub renames the task in orso.
3. If your site uses the template's deploy workflow ([set it up](/help/publish-to-cloudflare/)), the pull request gets its own deployed preview. Once the deploy finishes, **Open deployed preview** appears in the task's status menu.

Send the preview link to anyone who needs to see the task. They don't need orso to open it.

## Keep working

You can keep editing after you share. Once a task is shared, the button reads **Update preview**. Choose it to push your latest work to the same pull request, and the preview updates.

## Ask for review

A new pull request starts as a draft. When you are finished, open the task's status menu and choose **Ask for review**. The task then shows up in your reviewers' **Reviews** inbox. See [Review a task](/help/review-a-change/).

Changed your mind? Choose **Back to draft** in the same menu.

## Labels

orso adds the `orso` label to its pull requests so reviewers can filter them. You can change this with `prLabels` in `orso.yml`. See [Configure orso.yml](/help/configure-orso-yml/).

## A hint about protecting main

If anyone with access can merge into `main` without a review, orso shows a hint after you share. See [Protect your main branch](/help/protect-your-main-branch/).
