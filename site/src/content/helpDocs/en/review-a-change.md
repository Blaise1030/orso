---
title: Review a task
description: Find tasks waiting for you, check them and approve or send them back.
category: review-publish
order: 2
---

Reviews happen on the task's pull request, so reviewers can use orso or GitHub. In orso, they all come together in **Reviews**.

## Find tasks to review

Switch to **Reviews** at the top of the rail. The number on it shows how many tasks are waiting for you.

The inbox lists open tasks with their author, status and checks. Use the filters to narrow it down, such as tasks that need your review or tasks made by you, and the search box to find a task by title or person.

## Check a task

Open a task from the inbox. It has two tabs:

- **Conversation**: the description and everyone's comments.
- **Review**: the task itself. A switch at the top right changes what it shows:
  - **Preview** shows the task's deployed preview, the site as it will look once published, next to the live site.
  - **What changed** shows each changed file, with additions and removals highlighted.

To share the task, choose the link icon next to its title, then **Copy preview link** or **Copy GitHub link**.

## Approve or send back

- **Approve** when it looks right. The author can then [publish it](/help/publish-your-changes/).
- **Send back** when something needs fixing. Say which page, what's wrong and what you expected. The author sees your note and the task shows **Sent back**.

Choose the back arrow (**Back to inbox**) to move on to the next one.

## Screenshots in comments

orso can attach screenshots to review comments. It stores the images on a branch called `orso-review-assets` in your repo, and deletes the branch when no open task needs it. You can also delete it yourself at any time.

For this to work, you need push access to the repo. If the site's preview builds set `ORSO_PREVIEW=1`, orso can take the screenshots without asking to share your screen. Never set it for production builds.

## As the author

Read each comment and fix what's needed, yourself or with the assistant. Choose **Update preview** to send your latest work to the pull request, then choose **Ask for review** so your reviewer knows it's ready for another look.
