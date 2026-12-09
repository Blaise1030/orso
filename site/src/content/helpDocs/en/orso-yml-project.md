---
title: "orso.yml: project settings"
description: Tell orso where your site lives and how to install and run it, with root, installDir, install and dev.
category: orso-yml
order: 8
---

These keys tell orso where your site is and how to start it. You only need them when the defaults don't fit: your site is in a subfolder, or you use pnpm, yarn or bun. For the rest of the file, see the [orso.yml overview](/help/orso-yml-overview/).

| Key | Type | Default | What it does |
| --- | --- | --- | --- |
| `root` | string | `.` | The folder that holds `astro.config.*`, from the repo root |
| `installDir` | string | `.` | The folder the install command runs in, from the repo root |
| `install` | string | `npm install --no-audit --no-fund --no-progress` | The command that installs your site's packages |
| `dev` | string | `npm run dev -- --port {port} --host {host} --ignore-lock` | The command that starts your site's dev server. It must contain `{port}` |

An empty value, such as `install: ""`, means the default.

## `root`

Set `root` when your Astro site is in a subfolder, as in a monorepo. orso runs the `dev` command in this folder, and reads the paths in `content` from inside it.

```yaml
root: site
```

`root` must:

- be a relative path, such as `site` or `apps/web`;
- name a folder that exists inside the repo;
- contain an `astro.config.*` file.

`orso.yml` itself stays at the repo root. `installDir` and the `input` folder of `media` are still read from the repo root, not from `root`.

## `installDir`

Set `installDir` when your packages are installed in a different folder from `root`. In a monorepo that is often the repo root, where the lockfile is.

```yaml
root: apps/web
installDir: .
```

`installDir` must be a relative path to a folder that exists inside the repo.

## `install`

orso runs the install command in `installDir` before it starts your site, and again when your packages change, such as after you sync with the live site.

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

## A monorepo example

```yaml
# yaml-language-server: $schema=./schemas/orso.schema.json
root: apps/site
installDir: .
install: pnpm install
dev: pnpm --filter site dev --port {port} --host {host}
```

## When something is wrong

If `root`, `installDir` or `dev` is wrong, **Settings** shows the problem at that key, and a banner says the dev server won't start until it is fixed. The message names the file and the key, such as `orso.yml: dev must contain {port}`.
