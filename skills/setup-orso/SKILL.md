---
name: setup-orso
description: >-
  Use when preparing an existing site (Astro, Next.js, Nuxt or another Node site) for orso,
  when orso preview fails to load, when the Content tab is empty after opening a GitHub repo,
  or when asked to write or fix orso.yml.
---

# Set up a site for orso

For day-to-day editing inside orso after this, use `working-in-orso`.

orso runs a site's own dev server behind a proxy, builds the Content tab from `orso.yml`, and
publishes through GitHub pull requests. The site needs no orso code: no integration, no
package, no config change. Work through the phases in order, tell the user what you found in
plain words, and **stop to ask before anything destructive** (rewriting a working deploy
workflow, renaming a branch, deleting files).

Talk to the user about pages, content, preview and publishing. Use git and build terms only
when they ask.

## Phase 1 — Check

Read `package.json`, `.gitignore`, `.github/workflows/*`, any `orso.yml` or `orso.json`, and
find where the site's content lives (Markdown, MDX, JSON, YAML, TOML or CSV files). Report each
item as ✓, ✗ or n/a.

| # | Requirement | If missing |
|---|---|---|
| 1 | Default branch is `main` (orso hardcodes it for changes, sync and publish) | Ask the user to rename it on GitHub (Settings → Branches). Do not do it yourself. |
| 2 | `package.json` has a `dev` script that starts the dev server | Add one. |
| 3 | Install works with the repo's package manager (orso runs `npm install` unless `orso.yml` says otherwise) | pnpm/yarn/bun: set `install` and `dev` in `orso.yml` (Phase 2). |
| 4 | `orso.yml` at the repo root with `content` | Phase 2. |
| 5 | `.gitignore` covers `node_modules/`, `dist/` and `.env` | Add the missing lines. |
| 6 | Deploy workflow records GitHub Deployments with `environment_url` | Phase 3. |
| 7 | `DESIGN.md` at the repo root (Design tab) | Offer to add one. |

## Phase 2 — Write `orso.yml`

Make these edits on a new branch, one commit per step.

1. From the site root run `orso init` (or `orso init path/to/site`). It adds the bundled agent
   skills and writes a starter `orso.yml` when none exists. If `orso` is not on `PATH`, write
   `orso.yml` yourself.
2. Write `content`: one node per collection of files the user wants to edit (`path`, `pattern`,
   `fields`, and `preview` when entries have a page), and `type: file` for a single settings
   file. Replace the starter `posts` collection with the site's real content, or remove it.
   Without `content` the Content tab is empty. Every key is in the help article
   https://projectorso.cc/help/orso-yml-content/.

```yaml
content:
  - name: posts
    label: Posts
    path: src/content/posts
    pattern: "*.md"
    preview: /posts/{slug}/
    fields:
      - { name: title, type: string }
      - { name: body, type: rich-text }
```

3. Add `dev` only when the defaults don't fit. With `dev` unset, orso picks the command from
   `package.json`: Next.js gets `npm run dev -- --port {port} --hostname {host}`, Nuxt
   `npm run dev -- --port {port} --host {host}`, and anything else
   `npm run dev -- --port {port} --host {host} --ignore-lock`. A `dev` you set must contain `{port}`
   (and `{host}` is replaced with `127.0.0.1`). Also set `install` for pnpm/yarn/bun, and `root` when
   the site is in a subfolder (the folder holding its `package.json`); `installDir` is where
   the install runs. All keys are optional:

```yaml
root: site
install: pnpm install
dev: pnpm dev --port {port} --host {host}
```

4. Optional: `DESIGN.md` at the repo root: YAML front matter for colours, fonts and spacing,
   then a short Markdown description of the look. With Tailwind v4, keep the same values in an
   `@theme` block; orso's Design tab asks the assistant to keep the two in sync.
5. Only if asked and the repo has no `AGENTS.md`: add a short one with the file map and these
   orso rules. The dev server is managed by orso; don't start, stop or build. After editing,
   check `"$ORSO_HOOK_EXE" ctl preview-status`, and if it is `crashed` run
   `"$ORSO_HOOK_EXE" ctl restart-preview` once. After adding or renaming content, run
   `"$ORSO_HOOK_EXE" ctl refresh-content`, then `"$ORSO_HOOK_EXE" ctl refresh-preview`.

orso previews the site at the root of its own address, so leave root-relative links
(`/about`, `src="/logo.svg"`) alone. If the live site needs a `base`, keep it and tell the
user to type the base path in the preview's address bar.

**Don't** add `orso()`, `orsoGlob` or an `integrations/orso/` folder, and don't edit the
site's framework config or content loaders for orso. If the repo already has them (or an
`orso-astro` dependency), remove them and the scripts that sync them, and move what they
declared into `orso.yml` `content`. Ask first if the repo has changes of its own in them.

## Phase 3 — Preview and live links (check, then ask)

Check whether the deploy already records GitHub Deployments and report it. Change or add
a workflow only when the user asks.

orso shows **Preview** for a change and **Open live site** for `main` from GitHub
Deployments: the newest status must be `success` with an http(s) `environment_url`, recorded
for the PR head commit (preview) and for `main` (live).

- **Already deploying through GitHub Actions** (Pages, Cloudflare, Netlify CLI, Vercel CLI,
  Fly…): add steps that create a deployment and set its status with `environment_url`, using
  `actions/github-script` and `permissions: deployments: write`. Keep the existing deploy
  steps. Show the user the diff before committing.
- **Deploying through a hosting provider's GitHub app** (Vercel, Netlify): those already
  create GitHub Deployments with URLs; check one in the repo's Environments page.
- **No deploy yet:** offer orso's Cloudflare Workers workflow
  (`templates/astro-starter/.github/workflows/deploy.yml` and
  `.github/scripts/preview-alias.sh` in Blaise1030/orso, plus a `wrangler.toml`). The user
  sets secrets `CLOUDFLARE_API_TOKEN` (Workers Scripts: Edit) and `CLOUDFLARE_ACCOUNT_ID`,
  and optionally the variable `CLOUDFLARE_WORKER_NAME`.

Recommend protecting `main` so publishing needs a review (orso shows a hint until it is).

## Phase 4 — Verify

1. Install with the repo's package manager.
2. Start the dev server with the command orso uses (the `dev` you set, or the one it picks in
   Phase 2 step 3), with `{port}` as `4399` and `{host}` as `127.0.0.1`. Confirm the home page
   loads at `/`, then stop it.
3. Re-read `orso.yml`: every `path` exists, and `dev` contains `{port}`.
4. `npm run build` passes.

## Report

Finish with a short summary for the user:

- What now works in orso (Preview, Content with which collections, Design, Preview/live links).
- What they must do themselves (rename the branch, add secrets, protect `main`).
- Anything left as is, and why.
- How to open it: in orso, **New project → pick the repo from GitHub**, or re-open it if it
  is already there.

## Do not

- Never add `orso()`, `orsoGlob` or `integrations/orso/`
- Rewrite the site to match the orso marketing template, or add its sample content
- Add or replace deploy workflows or `AGENTS.md` unless asked
- Push to `main`, force-push, or commit secrets

## Humans: install this skill

```bash
npx skills add Blaise1030/orso --skill setup-orso
```
