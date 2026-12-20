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
3. Give your site a name, then choose **Create project**.

orso downloads the template, installs the site's dependencies and starts the live preview. The first time can take a minute.

New to orso? The last step of the setup, **Your first site**, offers the same templates. Choose **Start from a template** there instead.

## Where your project lives

The new project lives on your Mac only, so you can't share a preview of it or publish it from orso yet.

To put it on GitHub, open the project's **⋯** menu on the Projects screen and choose **Connect to GitHub**. Sign in to GitHub if orso asks, pick a name for the new repository (it's private unless you untick **Private**), then choose **Continue** and **Confirm**. orso creates the repository under your GitHub account and uploads your site to it. If your site deploys from GitHub, as the Astro template does, this also puts your live site online. Once it's done, the project shows its GitHub repository on the Projects screen.

## What you get

- **Pages**: a home page and a blog.
- **A content collection**: sample blog posts you can edit in the **Content** tab. See [Edit blog posts and other collections](/help/edit-blog-posts-and-collections/).
- **Design settings** in `DESIGN.md`, editable in the **Design** tab. See [Change colours and fonts](/help/change-colours-and-fonts/).
- **A deploy workflow** for Cloudflare Workers, in `.github/workflows/deploy.yml`. Only the Astro template has one so far.

## Next steps

- [Edit your first page](/help/edit-your-first-page/) to make a change.
- [Publish your site to Cloudflare](/help/publish-to-cloudflare/) so it goes live.
