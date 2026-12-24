---
title: A tour of the workspace
description: What each tab does and where to find things.
category: getting-started
order: 4
---

When you open a project, the tabs are in the rail on the left. The first time, a short tour takes you through the work step by step: find a page, start a task, ask for a change, send it for review and publish. Choose **Next** to step through it, or **Skip tour**. To see it again, press `⌘K` and choose **Show me around**, or turn on **Show the tour again** in **Settings → About** and open a project.

![The orso workspace: the tab rail on the left, the Preview tab showing the site in the middle, and the assistant on the right](../../../assets/helpDocs/tour-of-the-workspace/preview-tab.png)

## Reviews and My work

The switch at the top left has two icons. Hover over one to see its name:

- **My work** (the wrench) holds your own tasks and the editing tabs below.
- **Reviews** (the clipboard) lists tasks your teammates have sent you to review. A number on it shows how many are waiting for you. See [Review a task](/help/review-a-change/).

## The tabs

- **Preview.** Your site running live, open on the page you are viewing. Click around just as a visitor would, or switch to the **Canvas** to see Desktop, Tablet and Mobile side by side. If it doesn't load, see [The preview is blank or broken](/help/preview-not-loading/).
- **Content.** Blog posts, help articles and your other content collections. Each entry has a form for its fields, a rich-text editor for the body and a **History** of its earlier versions. See [Edit blog posts and other collections](/help/edit-blog-posts-and-collections/).
- **Design.** Colours, fonts and other design settings that apply to the whole site. See [Change colours and fonts](/help/change-colours-and-fonts/).
- **Code.** The project's files, for when you want to look under the hood. It's hidden until you turn it on in **App settings** → **Appearance** → **Project tabs** → **Code**.
- **Plugins.** Add-ons that teach your assistant new skills, such as adding a contact form. Plugins are experimental, so this tab is hidden until you turn it on in **App settings** → **Experimental**. See [Plugins](/help/plugins/).
- **Settings.** Settings for the project. Orso's own settings, such as **About**, are in the app menu. Its **Appearance** section sets Light, Dark or Auto, and a **Typing sound** for the content editor: Off, or one of 23 keyboard switches. Choose **Play sample** to hear one.

## Tasks

The task you are working on sits at the bottom centre of the window, half tucked under the edge. Move the pointer to it and it slides up. A task is a Git branch with a readable title, such as "Update pricing page". A shared task shows its pull request's title; one not shared yet shows its branch name, made readable. Choose it, then **Switch task…**, to switch to another task, pick up a teammate's open task, or go back to the live site.

The live site can't be edited directly. To start something new, choose **New task** in the same list or press `⌘N`, give it a title and, if you like, a description. If you try to save while you're on the live site, orso asks you to create a task first.

Everything you edit, and everything the assistant edits, goes onto the current task. To work on something unrelated, start another task so the two can be reviewed and published separately.

Next to the task's name you see where it is in review: **Draft** (not shared yet, or shared as a draft), **Waiting for review**, **Greenlit**, **Sent back** or **Published**. Once you've asked for review, it says instead whether the task could go live as it stands: **Ready**, **Conflicts**, **Behind** (the live site has moved on) or **Blocked** (a review or check is still needed). The review state is then in the task's menu. The same menu has **Share preview**, **Sync with live site**, the links to the deployed preview and to GitHub, **Ask for review**, and **Publish**. **Changes** in it shows how many lines the task adds and removes. Choose it to see every changed file and what changed in each one.

## The assistant

The assistant floats over the workspace as a message box. Describe a change in plain words and let a coding agent make it. Sending a message opens the whole chat; the arrow at its top left opens it too, and takes it back to the message box. Drag the handle in the middle to move it anywhere in the window, or choose the sidebar icon on the right to dock it beside the page. See [Choose an assistant](/help/choose-an-assistant/).
