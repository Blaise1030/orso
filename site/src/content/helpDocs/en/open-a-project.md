---
title: Open or clone a project
description: Open a site already on your Mac, or clone one from GitHub, from the Projects screen.
category: existing-site
order: 3.5
---
The Projects screen is where orso starts. Under the orso logo are three buttons: **Open project…**, **New project…** and **Clone…**. Below them are your **Recent projects**, the five you added last; choose **Open** on one to go back to it. To open an older one, press ⌘K and type its name.

![The Projects screen: Open project, New project and Clone buttons above the recent projects](../../../assets/helpDocs/install-orso/open-orso.webp)

## Open a folder on your Mac

Use **Open project…** when the site is already a Git repository on your Mac.

1. Choose **Open project…**.
2. Pick the site's folder, the one that holds `.git`. In the Mac app this is a folder picker. In a browser, type the folder's full path under **Open a folder**, then choose **Open**.

![Open a folder in a browser, with the folder's full path typed in](../../../assets/helpDocs/open-a-project/open-a-folder.webp)

orso opens the site where it is. It doesn't move or copy the folder. orso won't open your home folder, the disk's root, or its own projects folder.

To stop using it, open the project's **⋮** menu and choose **Remove from orso**. orso forgets the project, and the folder and its files stay where they are.

## Clone a site from GitHub

1. [Connect GitHub](/help/sign-in-with-github/) first.
2. Choose **Clone…**. Type the repo as `owner/name` or paste its GitHub address, then choose **Clone**. Or pick it from **Your repositories**.

![Clone a repository, with a box for its address and your repositories below](../../../assets/helpDocs/open-a-project/clone.webp)

orso clones it into your projects folder. Deleting a cloned project from its **⋮** menu removes its files from your Mac, so push anything you want to keep first.

## If orso asks to set up the project

A site without an `orso.yml` shows **Set up this project?** when you open or clone it. Choose **Set up**: orso adds an `orso.yml`, its schema file and some agent skills to the site, then starts the preview.

![Set up this project?, with a Set up button](../../../assets/helpDocs/open-a-project/set-up-this-project.webp)

## Which GitHub repo a project uses

orso reads the GitHub repo from the project's `origin` remote each time it opens the project. If you add or change `origin` outside orso, for example with `git remote add origin …`, orso uses the new repo without a restart. HTTPS and SSH addresses both work, including a host alias from your `~/.ssh/config`.

A project with no `origin` works on your Mac only until you put it on GitHub: choose **Connect to GitHub** in its **⋮** menu, or **Share preview** in a draft's menu, which opens the same dialog. A project whose `origin` isn't a GitHub repo can be edited, but you can't share a preview or publish from orso. See [Is my site compatible?](/help/is-my-site-compatible/).

![A project's ⋮ menu, with Connect to GitHub marked](../../../assets/helpDocs/open-a-project/project-menu.webp)
