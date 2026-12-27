# orso

A Mac app that turns your GitHub repo into an AI-native CMS for your site. Edit pages with forms
and a live preview, ask your coding agent to change things, and publish through a normal GitHub
pull request.

Your site stays a plain project in a Git repo, so nothing locks you in. Use your existing
Claude Code subscription for the agent: orso adds no AI charges.

Free and open source under the [MIT licence](LICENSE).

## What you need

- **A Mac** with macOS 13 or later, Apple Silicon or Intel. Windows is not supported yet.
- **A GitHub account.** orso signs you in with GitHub's device flow and opens pull requests for
  you. If your site already lives on GitHub, you need write access to that repo.
- **A coding agent**, only if you want the assistant: Claude Code, Codex, Cursor or OpenCode. orso
  shows you the command that installs it. OpenCode's free models need no account.

## Install

1. Download the DMG for your Mac from the
   [latest release](https://github.com/Blaise1030/orso/releases/latest):
   [Apple Silicon](https://github.com/Blaise1030/orso/releases/latest/download/orso-aarch64-apple-darwin.dmg)
   or [Intel](https://github.com/Blaise1030/orso/releases/latest/download/orso-x86_64-apple-darwin.dmg).
2. Open the DMG and drag orso to Applications.
3. Open orso from Applications.

The app is signed and notarized by Apple. It downloads new versions itself and asks before installing them.

The app runs everything locally: its daemon only listens on `127.0.0.1`.

## Getting started

1. **Create or open a project.** Choose **New project**, then start from a template
   (Astro, Next.js, Nuxt, 11ty, SvelteKit, Remix or TanStack Start) or pick an existing repo from
   GitHub. Sign in to GitHub when asked.
2. **Look around.** The left rail has the project tabs:
   - **Preview**: your site running live, with the page you are on.
   - **Content**: blog posts, docs and other content collections, with a form for each entry's
     fields and a rich-text editor for the body. Images can be pasted, dropped or uploaded.
   - **Design**: site-wide colours, fonts and other design tokens.
   - **Code**: the project's files.
   - **History**: saved versions, and what changed in each.
   - **Settings**: project settings.
3. **Make a change.** Edits happen on a *change*, a Git branch with a readable title, never
   directly on the live site. orso asks you to start one the first time you edit.
4. **Ask the agent** (optional). Open the assistant and describe what you want ("add an FAQ
   section to the pricing page"). It edits the project on your current change, using your existing
   Claude Code subscription. Codex and Cursor work too, and **OpenCode** runs free models with no
   account.
5. **Share and review.** **Share preview** pushes your change and opens a pull request. Mark it
   ready for review when you are done. With the template's deploy workflow, every pull request
   gets its own preview URL.
6. **Publish.** Once the pull request is approved, publish from orso. That merges it to `main`,
   which deploys the live site. **Get latest** pulls in what others have published. If someone
   edited the same lines, orso shows the conflict and can hand it to the agent to resolve.

## Use orso with an existing site

orso works best with sites started from its templates, but an existing site works too
once it meets these requirements:

| Needs | For |
| --- | --- |
| Default branch `main` | Changes, sync and publishing |
| A `dev` script in `package.json`, or a `dev` command in `orso.yml` ([which one you need](https://projectorso.cc/help/orso-yml-project/)) | Live preview |
| An `orso.yml` at the repo root describing the content (`orso init` writes a starter `orso.json`) | Content tab |
| `DESIGN.md` at the root | Design tab |
| A deploy that records GitHub Deployments with an `environment_url` | Preview and Open live site links |
| `orso.json` when you use pnpm/yarn or the site isn't at the repo root | Install and dev commands |
| `orso.json` `prLabels` (optional, default `["orso"]`, `[]` for none) | Labels on the PRs orso opens, so reviewers can filter them |
| `orso.json` `mergeMethod` (optional, `"squash"` by default or `"merge"`) | How Publish merges the PR. Squash keeps orso's per-turn checkpoints off `main`; a repo that disallows squash falls back to a merge commit |
| Push access to create the `orso-review-assets` branch (optional) | Screenshot comments and images on review comments; orso keeps them on that branch, deletes it when no open change needs it, and it can be deleted any time |

Or from the site root, with the Orso binary on your `PATH`:

```sh
orso init          # starter orso.json
```

Let your coding agent do the rest. Install the skills, then ask it to "set up this site for orso":

```sh
npx skills add Blaise1030/orso --skill setup-orso       # adopt or update orso in a repo
npx skills add Blaise1030/orso --skill working-in-orso  # day-to-day editing rules
npx skills add Blaise1030/orso --skill send-orso-feedback  # report orso bugs and ideas
```

The skill checks the repo, runs `orso init` when needed, wires `orso.yml` on a
branch, removes any old `orso()` integration code, and verifies the dev server
and `orso.yml` before it reports.

## Publishing your site

The built-in template deploys to **Cloudflare Workers** through GitHub Actions
(`.github/workflows/deploy.yml` in the new project). Pushes to `main` go live, and each pull
request gets a stable preview URL. One-time setup in the repo's **Settings → Secrets and
variables → Actions**:

- secret `CLOUDFLARE_API_TOKEN`: an API token with *Workers Scripts: Edit*
- secret `CLOUDFLARE_ACCOUNT_ID`
- variable `CLOUDFLARE_WORKER_NAME` (optional; defaults to the name in `wrangler.toml`)

orso reads the resulting GitHub deployments to show **Open live site** and the preview link.
Any other host works as long as it deploys from `main`.

Before you share previews with others, protect `main` so merges need a review. See
[docs/branch-protection.md](docs/branch-protection.md).

## Troubleshooting

- **The app says the daemon is unreachable.** Quit orso and open it again from Applications.
- **GitHub sign-in fails or repos are missing.** See [docs/github-setup.md](docs/github-setup.md).
  Make sure you have write access to the repo.
- **The assistant won't start.** Open the assistant setup screen and reinstall the provider.
  orso keeps its tools under `~/Library/Application Support/orso/runtimes` (macOS) or your XDG
  data dir (Linux). See [docs/agent-runtimes.md](docs/agent-runtimes.md).
- **Anything else:** [open an issue](https://github.com/Blaise1030/orso/issues) with your
  `orso --version` and what you clicked.

## Development

### Layout

| Path | Role |
| --- | --- |
| `wails/` | Go daemon (`orso` binary, `wails/cmd/orso`): API, preview, agents, publish, sync; and the Mac app (`wails/main.go`, [docs/desktop-release.md](docs/desktop-release.md)) |
| `web/` | Vue SPA (embedded in release builds; Vite in dev), built on Nuxt UI |
| `packages/bridge/` | The preview bridge (`bridge.js`, `capture.js`) the daemon injects into every preview page |
| `e2e/` | Playwright tests against the built Go daemon |
| `templates/` | Starter site templates |
| `scripts/install.sh` | Installer for GitHub Release tarballs |

### Prerequisites

- [`just`](https://github.com/casey/just)
- Go (the version in `wails/go.mod`)
- Node.js with `npm` and `pnpm`
- GitHub CLI (`gh`) for GitHub sign-in in development

### Run it

```sh
just setup   # first time: install web and template dependencies
just dev     # daemon on :7800, Vite on :5173
```

Open **http://localhost:5173**. Vite proxies `/api`, `/ws` and `/preview` to the daemon. Port
`:7800` serves the embedded `web/dist` build (no HMR). Ctrl-C stops both.

In this dev UI the preview frame loads the project's dev server directly (`127.0.0.1:<port>`),
so Astro islands hydrate. The daemon-served build frames the proxied preview instead. Because the
direct frame is cross-origin, the element picker and appearance controls use a small
`postMessage` bridge. The daemon's preview proxy adds it to every page it serves; a directly
framed dev server has it only when the site serves it itself. The page-error overlay and address-bar
history still need the proxied preview.

Without `just`:

```sh
pnpm -C web build && (cd wails && go generate ./static && go run ./cmd/orso serve --ui-url http://localhost:5173 --open)
pnpm -C web dev
```

### Agent providers

The assistant runs a coding CLI through the daemon over ACP. Built-in providers: OpenCode,
Claude (`claude`), Codex (`codex`) and Cursor CLI (`cursor-agent`). orso installs and pins its own
Node, provider CLIs and Claude/Codex ACP adapters, verified and staged under the runtimes
directory above. A CLI you installed yourself is used as a fallback. Override providers in
`~/.config/orso/agents.json`, or pass `--agents-config`.

### Build and test

```sh
just build   # SPA (+ PWA check), then the Go daemon (target/go/orso) that embeds web/dist
just test    # web build, Go tests, web unit tests, preview bridge and template tests
just e2e     # Playwright (rebuilds the Go daemon with the embedded UI)
```

### Releases

GitHub Releases ship the Mac app as DMGs (`orso-v*-{target}.dmg` + sha256) for Apple Silicon and
Intel, plus versionless aliases (`orso-{target}.dmg`) that `releases/latest/download` can serve.
The same workflow also publishes daemon tarballs (`orso-v*-{target}.tar.gz`) for macOS and Linux
and updates the Homebrew formula; these are for development and are not the supported install.

## Licence

[MIT](LICENSE) © 2026 Blaise Tiong
