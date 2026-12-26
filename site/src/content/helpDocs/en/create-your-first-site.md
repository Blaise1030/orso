---
title: "Create your first site"
description: "Start a new site from one of orso's framework templates."
category: "new-site"
order: 1
---
The quickest way to start is one of orso's templates. Each one comes with a home page and Markdown blog posts, set up for orso. Pick the framework you know, or the one your team uses:

- **Astro**: a blog-ready Astro site.
- **Next.js**, **Nuxt**, **11ty**, **SvelteKit**, **Remix (React Router)** and **TanStack Start**: a minimal site in that framework.

## Create the project

1. Open orso. On the Projects screen, choose **New project…**. Under **Create from a template**, each framework has its own row with its logo.
2. Choose **Create** on the template you want.
3. Give your site a name.
4. If you're signed in to GitHub, **Also create a private GitHub repository** is ticked. Leave it ticked to upload the site to a new private repository in your GitHub account. Untick it to keep the site on your Mac only.
5. Choose **Create project**.

![Create from a template, with a Create button for each framework](../../../assets/helpDocs/create-your-first-site/templates.webp)

orso downloads the template, installs the site's dependencies, puts the site on GitHub if you left the box ticked, then opens it and starts the live preview. The first time can take a minute.

![The New Astro site dialog, with a name and Also create a private GitHub repository ticked](../../../assets/helpDocs/create-your-first-site/name-your-site.webp)

New to orso? The last step of the setup, **Your first site**, offers the same templates. Choose **Start from a template** there instead.

### If the site was created but isn't on GitHub

The dialog stays open and says why. Your site is safe on your Mac.

- Choose **Retry** to go on from the step that failed. orso doesn't create a second site or repository.
- If orso needs your permission, choose **Approve on GitHub**, accept orso's new permissions there, then come back and choose **Retry**. If there's no **Approve on GitHub** button, ask whoever set up orso's GitHub access.
- If your GitHub sign-in has ended, sign in again in the dialog, then choose **Retry**.
- If orso asks you to **Confirm**, GitHub created the repository in another account than the one shown. Check the name, then choose **Confirm** to upload your site there.
- If you already have a repository with the site's name, choose **Open site**. Then put it on GitHub under another name, or in that repository, as described below.
- Choose **Open site** to go on without GitHub for now. If the upload was the step that failed, the site is already linked to its new repository: make an edit, then choose **Share preview** to try the upload again.

## Put a site on GitHub later

A project that isn't on GitHub lives on your Mac only, so you can't share a preview of it or publish it from orso yet.

To put it on GitHub, open the project's **⋮** menu on the Projects screen and choose **Connect to GitHub**. Sign in to GitHub if orso asks. Then put the site in a new repository or in one you already have.

![A project's ⋮ menu on the Projects screen, with Connect to GitHub marked](../../../assets/helpDocs/open-a-project/project-menu.webp)

**A new repository.** orso suggests a name based on the project's and makes the repository private. Change either if you like, then choose **Create repository** and **Confirm**. orso creates the repository in your GitHub account and uploads your site to it. If you already have a repository with that name, choose another name or pick the existing one in the list.

![The Connect to GitHub dialog: a new repository at the top and your repositories, each with a Use button, below](../../../assets/helpDocs/create-your-first-site/connect-to-github.webp)

If orso says it needs your permission to create repositories, choose **Approve on GitHub** and accept orso's new permissions there, or install orso if you haven't. Then come back and choose **Retry**. If there's no **Approve on GitHub** button, or nothing to approve, ask whoever set up orso's GitHub access.

**A repository in an organisation.** Choose **Create on GitHub**, under the list: GitHub's own form opens with the name filled in. Choose the organisation as the owner and create it without a README, so it starts empty, then give orso access to it (use the **Choose repositories on GitHub** or **Manage repository access** link in the dialog). Back in orso, the repository shows in the list.

**A repository you already have.** Choose **Use** next to it in the list, then **Confirm**. orso links the site to it and, when the repository is empty, uploads your site. If your site already deploys from GitHub, this also puts your live site online. The Astro template deploys only after you [connect Cloudflare](/help/publish-to-cloudflare/). A repository that already has other files can't be used; create a new one instead.

If connecting or uploading fails, the dialog says why: choose **Retry** to try again. A site that was linked before the upload failed stays linked. Once it's done, the project shows its GitHub repository on the Projects screen.

## What you get

- **Pages**: a home page and a blog.
- **A content collection**: sample blog posts you can edit in the **Content** tab. See [Edit blog posts and other collections](/help/edit-blog-posts-and-collections/).
- **Design settings** in `DESIGN.md`, editable in the **Design** tab. See [Change colours and fonts](/help/change-colours-and-fonts/).
- **A deploy workflow** for Cloudflare Workers, in `.github/workflows/deploy.yml`. Only the Astro template has one so far.

## Next steps

- [Edit your first page](/help/edit-your-first-page/) to make a change.
- [Publish your site to Cloudflare](/help/publish-to-cloudflare/) so it goes live.
