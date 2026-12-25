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

## Check a draft

Open a draft from the inbox. It has two tabs:

- **Conversation**: the description and everyone's comments.
- **Review**: the draft itself. A switch at the top right changes what it shows:
  - **Preview** shows the draft's deployed preview, the site as it will look once published, next to the live site.
  - **What changed** shows each changed file, with additions and removals highlighted.

To share the draft, choose the link icon next to its title, then **Copy preview link** or **Copy GitHub link**.

## Approve or send back

- **Approve** when it looks right. The author can then [publish it](/help/publish-your-changes/).
- **Send back** when something needs fixing. Say which page, what's wrong and what you expected. The author sees your note and the draft shows **Sent back**.

Choose the back arrow (**Back to inbox**) to move on to the next one.

## Screenshots in comments

orso can attach screenshots to review comments. It stores the images on a branch called `orso-review-assets` in your repo, and deletes the branch when no open draft needs it. You can also delete it yourself at any time.

For this to work, you need push access to the repo.

## As the author

Read each comment and fix what's needed, yourself or with the assistant. Choose **Update preview** to send your latest work to the pull request, then tell your reviewer it's ready for another look: orso has no button for that. The draft shows as needing their review again, but stays **Sent back** until they approve it.
