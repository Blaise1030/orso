---
title: "orso.yml: project settings"
description: Tell orso where your site lives and how to install and run it, with root, installDir, install and dev.
category: orso-yml
order: 8
---

These keys tell orso where your site is and how to start it. You only need them when the defaults don't fit: your site is in a subfolder, or you use pnpm, yarn or bun. For the rest of the file, see the [orso.yml overview](/help/orso-yml-overview/).

| Key | Type | Default | What it does |
| --- | --- | --- | --- |
| `root` | string | `.` | The folder that holds the site's `package.json`, from the repo root |
| `installDir` | string | `.` | The folder the install command runs in, from the repo root |
| `install` | string | `npm install --no-audit --no-fund --no-progress` | The command that installs your site's packages |
| `dev` | string | Picked from your `package.json` (see below) | The command that starts your site's dev server. It must contain `{port}` |

An empty value, such as `install: ""`, means the default.

## `root`

Set `root` when your site is in a subfolder, as in a monorepo. orso runs the `dev` command in this folder, and reads each `path` in `content` from inside it.

```yaml
root: site
```

`root` must:

- be a relative path, such as `site` or `apps/web`;
- name a folder that exists inside the repo;
- contain the site's `package.json`.

`orso.yml` itself stays at the repo root. `installDir` and the `input` folder of `media` are still read from the repo root, not from `root`.

## `installDir`

`installDir` doesn't follow `root`: without it, the install command runs at the repo root. That suits a monorepo with its lockfile there. When your site's folder has its own lockfile, set `installDir` to that folder too.

```yaml
root: site
installDir: site
```

`installDir` must be a relative path to a folder that exists inside the repo.

## `install`

orso runs the install command in `installDir` before it first starts your site, and again when `package.json`, the lockfile or `orso.yml` changes, such as after you sync with the live site.

```yaml
install: pnpm install --frozen-lockfile
```

## `dev`

orso runs the dev command in `root` to show your site in the preview. It must contain `{port}`, or orso refuses the file.

| Placeholder | Becomes |
| --- | --- |
| `{port}` | The port orso picked for the preview |
| `{host}` | `127.0.0.1` |

```yaml
dev: pnpm dev --port {port} --host {host}
```

Use whatever flags your package manager needs to pass these through. With npm, put `--` before them, as the default does.

When `dev` is not set, orso picks the command from your `package.json`: a Next.js site gets `npm run dev -- --port {port} --hostname {host}`, a Nuxt site gets `npm run dev -- --port {port} --host {host}`, and any other site gets `npm run dev -- --port {port} --host {host} --ignore-lock`. Set `dev` only when the one orso picks doesn't fit.

## A monorepo example

```yaml
# yaml-language-server: $schema=./schemas/orso.schema.json
root: apps/site
installDir: .
install: pnpm install
dev: pnpm --filter site dev --port {port} --host {host}
```

## When something is wrong

If `root`, `installDir` or `dev` is wrong, **Settings** shows the problem at that key, and a banner says the dev server won't start until it is fixed. The preview names the file and the key, such as `orso.yml: dev must contain {port}`.

![The Settings form with a banner saying orso.yml has errors, and the dev command marked in red](../../../assets/helpDocs/orso-yml-project/when-something-is-wrong.webp)
