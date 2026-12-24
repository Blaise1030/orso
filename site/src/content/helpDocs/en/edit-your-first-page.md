---
title: Edit your first page
description: Start a task, make an edit, check the preview and share it.
category: new-site
order: 2
---

## Start a task

orso never edits your live site directly. Every edit goes on a task: a Git branch with a readable title.

1. Move the pointer to the bottom edge of the window, choose the name of the live site's branch, such as **main**, then **New task**. Or press `⌘N`.
2. Give it a title that says what you are doing, such as "Rewrite the home page headline". Add a description if it helps your reviewer.
3. Choose **Create task**.

orso names the task's branch after its title, so until you share it the task shows the branch name made readable: "Rewrite the home page headline" stays as it is, but capitals after the first letter and punctuation drop out, and a leading "New post:" or "New page:" is left off. Once you [share it](/help/share-a-preview/), the task takes its pull request's title. Rename the pull request on GitHub and orso shows the new title.

If you start editing while you're on the live site, orso opens the same **New task** form when you save.

To switch to another task, or go back to the live site, choose the current task at the bottom of the window, then **Switch task…**.

### Pick up a teammate's task

The Tasks menu also lists open pull requests that carry your project's label (`prLabels` in `orso.yml`, `orso` by default), including drafts and pull requests opened by teammates. One you don't have on this computer yet shows a **Remote** badge. Choose it, and orso fetches its branch from GitHub and switches to it, so you can keep editing and sharing on the same pull request. You need to be signed in to GitHub for these to show.

A labelled pull request can be on any branch, not only one orso started. On a task picked up from such a branch, **Delete** and **Sync with live site** aren't offered.

## Make an edit

You can edit in three ways:

- **In the Content tab.** Open a blog post or other entry, edit its fields and body, then choose **Save**. The preview updates after you save. See [Edit blog posts and other collections](/help/edit-blog-posts-and-collections/).
- **With the assistant.** Describe what you want, such as "make the hero headline shorter and friendlier", and the agent edits the files for you. See [Write good requests](/help/write-good-requests/).
- **In the Code tab.** Edit the files directly if you are comfortable with code. The tab is off at first: turn it on in **App settings** → **Appearance** → **Project tabs** → **Code**.

## Check the preview

The **Preview** tab shows your site with your task's edits applied. Click through the pages you touched, and check them in both light and dark mode if your site has both.

## See what you changed

Edits in the **Content** and **Design** tabs aren't saved automatically: choose **Save** when you're done. Choose **Changes** in the task's menu to see every file the task changed and what was added and removed. To go back to an earlier version of a post or page, see [Restore earlier versions](/help/history-and-restoring/).

## When you are happy

Choose **Share preview** to push the task and open a pull request. See [Share a preview](/help/share-a-preview/) for what happens next.
