---
title: A tour of the workspace
description: What each tab does and where to find things.
category: getting-started
order: 4
---

When you open a project, the tabs are in the rail on the left. The first time, a short tour points out the parts that matter most. Choose **Next** to step through it, or **Skip tour**.

![The orso workspace: the tab rail on the left, the Preview tab showing the site in the middle, and the assistant on the right](../../../assets/helpDocs/tour-of-the-workspace/preview-tab.png)

## Reviews and My work

The switch at the top of the rail has two sides. The side you're on shows its name; the other shows only its icon:

- **My work** holds your own tasks and the editing tabs below.
- **Reviews** lists tasks your teammates have sent you to review. A number on it shows how many are waiting for you. See [Review a task](/help/review-a-change/).

## The tabs

- **Preview.** Your site running live, open on the page you are viewing. Click around just as a visitor would, or switch to the **Canvas** to see Desktop, Tablet and Mobile side by side and pin comments to the page ([Comment on the preview canvas](/help/comment-on-the-preview/)). If it doesn't load, see [The preview is blank or broken](/help/preview-not-loading/).
- **Content.** Blog posts, help articles and your other content collections. Each entry has a form for its fields, a rich-text editor for the body and a **History** of its earlier versions. See [Edit blog posts and other collections](/help/edit-blog-posts-and-collections/).
- **Design.** Colours, fonts and other design settings that apply to the whole site. See [Change colours and fonts](/help/change-colours-and-fonts/).
- **Code.** The project's files, for when you want to look under the hood. It's hidden until you turn it on in **App settings** → **Appearance** → **Project tabs** → **Code**.
- **Plugins.** Add-ons that teach your assistant new skills, such as adding a contact form. Plugins are experimental, so this tab is hidden until you turn it on in **App settings** → **Experimental**. See [Plugins](/help/plugins/).
- **Settings.** Settings for the project. Orso's own settings, such as **About**, are in the app menu. Its **Appearance** section sets Light, Dark or Auto, and a **Typing sound** for the content editor: Off, or one of 23 keyboard switches. Choose **Play sample** to hear one.

## Tasks

The header shows the task you are working on. A task is a Git branch with a readable title, such as "Update pricing page". A shared task shows its pull request's title; one not shared yet shows its branch name, made readable. Choose it to switch to another task, pick up a teammate's open task, or go back to the live site.

The live site can't be edited directly. To start something new, choose **New task**, give it a title and, if you like, a description. If you try to save while you're on the live site, orso asks you to create a task first.

Everything you edit, and everything the assistant edits, goes onto the current task. To work on something unrelated, start another task so the two can be reviewed and published separately.

Next to the task, its status button shows where it is in review: **Draft** (not shared yet, or shared as a draft), **Waiting for review**, **Greenlit**, **Sent back** or **Published**. Its menu has the links to the deployed preview and to GitHub, **Ask for review**, and **Publish**. The **Changes** button beside it shows how many lines the task adds and removes. Choose it to see every changed file and what changed in each one.

## The assistant

The assistant floats over the workspace. Choose its button to describe a change in plain words and let a coding agent make it. Drag the button to any edge of the window to move it out of your way. To keep the chat open beside your work instead, choose **Move to sidebar** in its header; **Pop out** floats it again. See [Choose an assistant](/help/choose-an-assistant/).
