---
title: Edit your first page
description: Make an edit, check the preview and share it.
category: new-site
order: 2
---

## Your edits go on a draft

Once your site is on GitHub, orso never edits the live site directly. Every edit goes on a draft: a Git branch with a readable name.

You don't have to set one up. When you save an edit or message the assistant while you're on the live site, orso starts a draft and names it after what you did, such as the entry you saved or the first words of your message.

To start an empty draft yourself, move the pointer to the bottom edge of the window, choose the name of the live site's branch, such as **main**, then **New draft**. Or press `⌘N`. It's called "New draft" until your first save names it.

To switch to another draft, or go back to the live site, choose the current draft at the bottom of the window, then **Switch draft…**.

### Rename a draft

In the same list, choose the pencil next to a draft and type a new name. Its branch keeps its name, and so does a pull request that is already open. Renaming the pull request on GitHub doesn't rename the draft in orso.

### Pick up a teammate's draft

The **Drafts** list that **Switch draft…** opens also has open pull requests that carry your project's label (`prLabels` in `orso.yml`, `orso` by default) or are on a `content/` branch, including draft pull requests and ones opened by teammates. One you don't have on this computer yet shows a **Remote** badge. Choose it, and orso fetches its branch from GitHub and switches to it, so you can keep editing and sharing on the same pull request. You need to be signed in to GitHub for these to show.

A labelled pull request can be on any branch, not only one orso started. On a draft picked up from such a branch, **Delete** and **Sync with live site** aren't offered.

## Make an edit

You can edit in three ways:

- **In the Content tab.** Open a blog post or other entry, edit its fields and body, then choose **Save**. The preview updates after you save. See [Edit blog posts and other collections](/help/edit-blog-posts-and-collections/).
- **With the assistant.** Describe what you want, such as "make the hero headline shorter and friendlier", and the agent edits the files for you. See [Write good requests](/help/write-good-requests/).
- **In the Design tab.** Change the site's colours, fonts and other design settings, then choose **Save**. See [Change colours and fonts](/help/change-colours-and-fonts/).

## Check the preview

The **Preview** tab shows your site with your draft's edits applied. Click through the pages you touched, and check them in both light and dark mode if your site has both.

## See what you changed

Edits in the **Content** and **Design** tabs aren't saved automatically: choose **Save** when you're done. Choose **Changes** in the draft's menu to see every file the draft changed and what was added and removed. To go back to an earlier version of a post or page, see [Restore earlier versions](/help/history-and-restoring/).

## When you are happy

Choose **Share preview** to push the draft and open a pull request. See [Share a preview](/help/share-a-preview/) for what happens next.
