---
title: Review a draft
description: Find drafts waiting for you, check them and approve or send them back.
category: review-publish
order: 2
---

Reviews happen on the draft's pull request, so reviewers can use orso or GitHub. In orso, they all come together in **Reviews**.

## Find drafts to review

Switch to **Reviews** at the top left of the window. The number on it shows how many drafts are waiting for you.

The inbox lists open drafts with their author, status and checks. Use the filters to narrow it down, such as drafts that need your review or drafts made by you, and the search box to find a draft by title or person.

![The Reviews inbox: three open drafts, with filters for person, tag and status](../../../assets/helpDocs/review-a-change/reviews-inbox.webp)

## Check a draft

Open a draft from the inbox. It has two tabs:

- **Conversation**: the description and everyone's comments.
- **Review**: the draft itself. A switch at the top right changes what it shows:
  - **Preview** shows the draft's deployed preview, the site as it will look once published, next to the live site.
  - **What changed** shows each changed file, with additions and removals highlighted.

![A draft's Conversation tab, with its description and comments, and its checks on the right](../../../assets/helpDocs/review-a-change/conversation.webp)

![A draft's Review tab on What changed, with added lines in green](../../../assets/helpDocs/review-a-change/what-changed.webp)

To share the draft, choose the link icon next to its title, then **Copy preview link** or **Copy GitHub link**.

## Approve or send back

- **Approve** when it looks right. The author can then [publish it](/help/publish-your-changes/).
- **Send back** when something needs fixing. Say which page, what's wrong and what you expected. The author sees your note and the draft shows **Sent back**.

![The Send back and Approve buttons at the top right of a draft](../../../assets/helpDocs/review-a-change/approve-or-send-back.webp)

![The Send back dialog, with a note saying what needs to change](../../../assets/helpDocs/review-a-change/send-back.webp)

Choose the back arrow (**Back to inbox**) to move on to the next one.

## Screenshots in comments

orso can attach screenshots to review comments. It stores the images on a branch called `orso-review-assets` in your repo, and deletes the branch when no open draft needs it. You can also delete it yourself at any time.

For this to work, you need push access to the repo.

![A comment being written, with the image button marked](../../../assets/helpDocs/review-a-change/comment-with-screenshot.webp)

## As the author

Read each comment and fix what's needed, yourself or with the assistant. Choose **Update preview** to send your latest work to the pull request, then tell your reviewer it's ready for another look: orso has no button for that. The draft shows as needing their review again, but stays **Sent back** until they approve it.

![A sent-back draft's menu, with the reviewer's note at the bottom](../../../assets/helpDocs/review-a-change/sent-back.webp)
