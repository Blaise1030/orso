---
title: A tour of the workspace
description: What each tab does and where to find things.
category: getting-started
order: 4
---

When you open a project, the bar across the top has a menu, named after the tab you're on, that lists the tabs. The first time, a short tour takes you through the work step by step: find a page, see where your edits go, ask for a change, send it for review and publish. Choose **Next** to step through it, or **Skip tour**. To see it again, press `⌘K` and choose **Show me around**, or turn on **Show the tour again** in **App settings → About** (`⌘,`) and open a project.

![A project open on the Preview tab, with the assistant floating at the bottom right](../../../assets/helpDocs/tour-of-the-workspace/preview-tab.webp)

## Reviews and Drafts

The switch at the top left has two icons. Hover over one to see its name:

- **Reviews** (the clipboard) lists drafts your teammates have sent you to review. A number on it shows how many are waiting for you. See [Review a draft](/help/review-a-change/).
- **Drafts** (the wrench) holds your own drafts and the editing tabs below.

![The switch at the top left, with Reviews marked and three drafts waiting](../../../assets/helpDocs/tour-of-the-workspace/reviews-and-drafts.webp)

## The tabs

- **Preview.** Your site running live, open on the page you are viewing. Click around just as a visitor would, or switch to the **Canvas** to see Desktop, Tablet and Mobile side by side. If it doesn't load, see [The preview is blank or broken](/help/preview-not-loading/).
- **Content.** Blog posts, help articles and your other content collections. Each entry has a form for its fields, a rich-text editor for the body and a **History** of its earlier versions. See [Edit blog posts and other collections](/help/edit-blog-posts-and-collections/).
- **Design.** Colours, fonts and other design settings that apply to the whole site. See [Change colours and fonts](/help/change-colours-and-fonts/).
- **Code.** The project's files, to read but not edit, for when you want to look under the hood. It's hidden until you turn it on in **App settings** → **Appearance** → **Project tabs** → **Code**.
- **Plugins.** Add-ons that teach your assistant new skills, such as adding a contact form. Plugins are experimental, so this tab is hidden until you turn it on in **App settings** → **Experimental**. See [Plugins](/help/plugins/).
- **Settings.** Settings for the project. Orso's own settings, such as **About**, are in the app menu. Its **Appearance** section sets Light, Dark or Auto, and a **Typing sound** for the content editor: Off, or one of 23 keyboard switches. Choose **Play sample** to hear one.

![The tab menu, with Preview, Content, Design and Settings and their shortcuts](../../../assets/helpDocs/tour-of-the-workspace/tabs-menu.webp)

## Drafts

The draft you are working on sits at the bottom centre of the window, half tucked under the edge. Move the pointer to it and it slides up. A draft is a Git branch with a readable name, such as "Update pricing page". Choose it, then **Switch draft…**, to switch to another draft, pick up a teammate's, or go back to the live site. The pencil next to a draft in that list renames it.

![The draft's button marked at the bottom centre of the window](../../../assets/helpDocs/tour-of-the-workspace/draft-button.webp)

Once your site is on GitHub, the live site can't be edited directly. When you save an edit or message the assistant while you're on the live site, orso starts a draft for it and names it after what you did. To start an empty one yourself, choose **New draft** in the same list or press `⌘N`.

Everything you edit, and everything the assistant edits, goes onto the current draft. To work on something unrelated, start another draft so the two can be reviewed and published separately.

Next to the draft's name you see where it is in review: **Draft** (not shared yet), **Preview shared** (shared, but nobody has been asked to review it), **Waiting for review**, **Greenlit**, **Sent back** or **Published**. Once you've asked for review, it says instead whether the draft could go live as it stands: **Ready**, **Conflicts**, **Behind** (the live site has moved on) or **Blocked** (a review or check is still needed). The review state is then in the draft's menu. The same menu has **Share preview**, **Sync with live site**, the links to the deployed preview and to GitHub, **Send for review**, and **Publish**. **Changes** in it shows how many lines the draft adds and removes. Choose it to see every changed file and what changed in each one.

## The assistant

The assistant floats over the workspace as a message box. Describe a change in plain words and let a coding agent make it. Sending a message opens the whole chat; the arrow at its top left opens it too, and takes it back to the message box. Drag the handle in the middle to move it anywhere in the window, or choose the sidebar icon on the right to dock it beside the page. See [Choose an assistant](/help/choose-an-assistant/).

![The assistant docked beside the page, with a few suggested requests](../../../assets/helpDocs/tour-of-the-workspace/assistant-docked.webp)
