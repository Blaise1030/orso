---
title: Connect a custom domain
description: Serve your Cloudflare-hosted site from your own domain.
category: new-site
order: 4
---

Your site first goes live on a `workers.dev` address (see [Publish your site to Cloudflare](/help/publish-to-cloudflare/)). To use your own domain:

1. Add the domain to your Cloudflare account, if it isn't there already, and follow Cloudflare's steps to point its nameservers at Cloudflare.
2. In the Cloudflare dashboard, open **Workers & Pages** and choose your site's Worker.
3. Go to **Settings → Domains & Routes** and choose **Add → Custom domain**.
4. Enter your domain, such as `www.example.com`, and confirm.

Cloudflare creates the DNS record and certificate for you. It can take a few minutes before the domain works.

## Update the site address

Set your site's public address so links, the sitemap and social cards use the new domain. In the Astro template, that is the `url` in `src/site.ts`. You can ask the assistant to "change the site URL to https://www.example.com".

To have orso show the new address too, add a variable called `PUBLIC_SITE_URL` with the same address in your GitHub repo's **Settings → Secrets and variables → Actions**. The template's workflow reports it as the live site, and it overrides `url` in the build. Without it, orso keeps using the `workers.dev` address.

[Publish the draft](/help/publish-your-changes/). The new address is used from the next deploy.
