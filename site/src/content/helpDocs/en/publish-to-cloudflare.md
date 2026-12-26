---
title: Publish your site to Cloudflare
description: Connect the Astro template's deploy workflow to your Cloudflare account.
category: new-site
order: 3
---

The Astro template deploys to Cloudflare Workers with GitHub Actions. The other templates don't come with a deploy workflow; see [Using another host](#using-another-host). Every push to `main` goes live, and every pull request gets its own preview link.

You only set this up once per site.

## 1. Get your Cloudflare details

1. Sign in to the Cloudflare dashboard.
2. Copy your **Account ID**. You can find it on the account home page.
3. Create an API token with the **Workers Scripts: Edit** permission.

## 2. Add them to your GitHub repo

In your site's repo on GitHub, go to **Settings → Secrets and variables → Actions** and add:

| Type | Name | Value |
| --- | --- | --- |
| Secret | `CLOUDFLARE_API_TOKEN` | The API token |
| Secret | `CLOUDFLARE_ACCOUNT_ID` | Your account ID |
| Variable (optional) | `CLOUDFLARE_WORKER_NAME` | The Worker's name. Defaults to `astro-starter` |

If you renamed the Worker, for example by changing `name` in `wrangler.toml`, set `CLOUDFLARE_WORKER_NAME` to the new name. Otherwise the workflow deploys to a Worker called `astro-starter`.

Until both secrets are there, nothing is built or deployed. The workflow still passes on GitHub, with a notice that says which secret is missing. When you publish a draft, orso says **Published, but this site isn't connected to a host yet.**

Sites made with an older version of the template still show a failed workflow until the secrets are there.

## 3. Deploy

[Publish a draft](/help/publish-your-changes/), or re-run the **Deploy Cloudflare Workers** workflow from the repo's **Actions** tab. When it finishes, your site's address is on the repo's **Deployments** page on GitHub.

## How orso finds your links

The workflow records each deploy as a GitHub deployment with its URL. orso reads those deployments to show each draft's preview link, and the live site next to the preview in **Reviews**. If the links are missing, check that the workflow ran successfully. To use your own domain, see [Connect a custom domain](/help/connect-a-custom-domain/).

![The draft's menu with Open deployed preview marked](../../../assets/helpDocs/publish-to-cloudflare/deployed-preview.webp)

## Using another host

Any host works as long as it deploys from `main`. For orso to show preview and live links, the deploy has to record GitHub deployments with an `environment_url`.
