---
title: Sync with the live site
description: Bring in what others have published and sort out conflicts.
category: review-publish
order: 4
---

When other people publish to the same site, your draft can fall behind the live site. **Sync with live site** brings their published work into your draft.

## When you open a project

When you open a site that's on GitHub, orso brings the live site into your drafts by itself and says **Updated with the latest site changes**. Choose **Undo** in that note to put your drafts back as they were; orso then leaves them until something new is published.

![The note "Updated with the latest site changes", with an Undo button](../../../assets/helpDocs/get-latest-and-resolve-conflicts/updated-on-open.webp)

Some drafts are left for you to sync yourself: one that clashes with the live site, one you've sent for review, and the open one if it has unsaved edits or the assistant is working on it.

## Sync your draft

Move the pointer to the bottom edge of the window and choose the draft's name to open its menu, then **Sync with live site**. On the live site it's the sync icon button in the same place. orso brings in everything published to the live site since you started your draft. Most of the time this happens without any questions. The button isn't shown on a draft you picked up from a pull request on a branch orso didn't start; see [Pick up a teammate's draft](/help/edit-your-first-page/#pick-up-a-teammates-draft).

![The draft's menu with Sync with live site marked](../../../assets/helpDocs/get-latest-and-resolve-conflicts/sync-with-live-site.webp)

If it's greyed out and says **Up to date with live site** (**Already up to date** on the live site), there is nothing new to bring in.

Sync before you [share a preview](/help/share-a-preview/), and before you [publish](/help/publish-your-changes/), so you are testing your draft against the current site.

If you sync while the assistant is working, orso updates your other drafts but leaves the one the assistant is working on as it is. When the assistant has finished, choose **Sync with live site** again to bring the latest into that draft too. orso doesn't do this for you.

## When you and a teammate changed the same thing

If someone else edited the same part of a page you did, orso opens a chat with your assistant. The assistant keeps both changes, then checks that the site still builds. When it's done, it says your changes and the latest site are combined.

![A chat named Combining Home, where the assistant is combining both changes beside the preview](../../../assets/helpDocs/get-latest-and-resolve-conflicts/assistant-combines.webp)

The same happens when you choose **Share preview**, **Update preview** or **Publish** and a teammate has pushed to the same draft since you last did.

If the assistant can't finish, choose **Pick the changes myself** to decide by hand, or **Combine again** to let the assistant try once more. These appear once the assistant's combine has ended. To stop one that is still running, choose **End sync** at the top of the chat.

![The ended combine, with Pick the changes myself marked and Combine again below it](../../../assets/helpDocs/get-latest-and-resolve-conflicts/pick-myself-button.webp)

If you quit orso, or your Mac restarts, while the assistant is combining, orso keeps the combine and opens its chat again. If the assistant doesn't carry on by itself, tell it to continue. A combine ends by itself after an hour. If you were picking the changes yourself, your choices are kept: open the combine's chat again and choose **Pick the changes myself**.

### After combining a shared draft

If the draft was already shared, orso pushes the combined draft to its pull request as soon as the combine finishes. If you picked the changes yourself, it says **Combined and shared.** The preview updates as usual.

The exception is a draft that changes a GitHub workflow file. orso doesn't push it by itself: choose **Update preview**, which [asks you first](/help/share-a-preview/).

orso never publishes after a combine, even when **Publish** started it. Check the preview, then choose **Publish** again.

## Pick the changes yourself

orso shows each page that both of you changed. For each one, choose:

- **Keep your version** to keep what you wrote.
- **Use the live site's version** to take what your teammate published.
- **Keep both** to keep both changes. It is greyed out for images and other binary files, and when one side deleted the file.

![Resolve changes: one page, with the choices Keep both, Keep your version and Use the live site's version](../../../assets/helpDocs/get-latest-and-resolve-conflicts/pick-the-changes.webp)

When every page has a choice, choose **Save and continue**. Check the preview, then carry on.

Changed your mind? Choose **Cancel**, then **Yes, stop**. Your draft stays as it was.

## Avoiding conflicts

- Keep drafts small and publish them often.
- Let teammates know when you are reworking a page that others edit too.
