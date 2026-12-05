# Partner plugins (design)

Date: 2026-12-05
Status: Approved (brainstorming)
Tracker: GitHub Issues, Blaise1030/orso

## Summary

orso shows a curated catalog of **partner plugins**: services a site needs (email, hosting, analytics, design). Each plugin is a **skill**, with an optional **MCP server**. When a user signs up to a partner through orso's referral link, orso earns a commission. Users find plugins on a Plugins page, and the agent can suggest one in chat as a labelled **Partner** card. The agent never writes referral links itself.

## Goals

1. orso earns referral commissions when users sign up to partner services through a plugin.
2. Installing a plugin gives the project's agent the partner's skill (how to wire the service into an Astro site) and, when the partner has one, its MCP tools.
3. It works the same for every managed assistant (Claude, Codex, OpenCode, Cursor) and for ACP Registry assistants.
4. The user can always tell when something is a paid partnership.
5. orso can add partners or change referral terms without shipping a new app release.

## Non-goals (v1)

- Writing to any agent's own MCP config. This follows [secured agent toolbelt](2026-11-25-secured-agent-toolbelt-design.md).
- orso acting as an MCP host, proxy or gateway.
- An open marketplace, or third parties publishing plugins.
- orso tracking conversions itself. The partner's affiliate program credits the referral.
- Partners paying for placement.
- A database (D1), click logging (`/go/:id`) or an admin page for the catalog. The backend's routes are designed so these can be added later without changing the app.

## Decisions

| Question | Decision |
|---|---|
| Who earns | orso earns referral commissions or bounties from partners |
| Where users see plugins | A catalog page is the source of truth. The agent can also show a catalog entry in chat as a Partner card |
| What install does | Copies the skill into the project and registers the MCP server for orso chat sessions |
| How MCP reaches the agent | Client-provided `mcpServers` in ACP `session/new`. User agent configs are never touched |
| How the catalog is delivered | A signed remote feed, cached for 24h, with a bundled copy as fallback |
| Backend | A separate Cloudflare Worker (`services/plugins-api/`) serving a catalog hard-coded in its source and signed in CI. No database in v1 |
| v1 categories | `email`, `hosting`, `analytics`, `design` |
| Entries with no affiliate program (e.g. some design MCPs) | Allowed. `referral_url: null` means featured only, with no Partner disclosure |

## Architecture

A new **`plugins`** module, using the standard layout ([architecture.md](../../conventions/architecture.md)):

| Place | Holds |
|---|---|
| `src/plugins/mod.rs` | Domain types (`CatalogEntry`, `Install`), install and uninstall, `pub fn session_mcp_servers(project)` |
| `src/plugins/catalog.rs` | Fetch, ed25519 signature check, 24h cache, bundled fallback |
| `src/plugins/http.rs` | `/api/plugins/*` routes and `/api/ctl/suggest-plugin` |
| `web/src/modules/plugins/` | Plugins page, `ConnectDialog.vue`, `PartnerCard.vue` (exported from `index.ts` for chat), store and queries |
| `tests/plugins/` | Rust integration tests (a `[[test]]` entry in `Cargo.toml`) |
| `e2e/specs/plugins/` | Playwright specs |
| — | `AGENTS.md` for each folder and CODEOWNERS lines, in the same PR |

```
catalog feed (signed JSON) ──► plugins::catalog ──► cache file
                                      │
UI Plugins page ──HTTP──► plugins::http ──► install(project, id)
                                      │        ├─ copy skill → {root}/.agents/skills/<id>/
                                      │        ├─ secrets → private file (write_private)
                                      │        └─ record in project install list
chat::acp session/new ──► plugins::session_mcp_servers(project) ──► mcpServers[]
```

**Dependencies:**
- `chat` calls `plugins::session_mcp_servers`. `plugins` never imports `chat`, so there is no cycle.
- `plugins` emits `plugin.installed` and `plugin.removed` on the `EventBus`.
- Open chat sessions are not reconnected. Changes apply to new chats.

**Shared seams (need Platform review):**
- One `AppState` field: the catalog cache handle.
- Two event types: `plugin.installed` and `plugin.removed`.
- No new port. The module uses `FilePort` and `ProjectPort`.

## Catalog

### Feed

- URL: `https://<plugins-api-host>/v1/catalog`, with a detached ed25519 signature at `/v1/catalog.sig`. It's served by the backend Worker (see [Backend](#backend)). The host is the Worker's route or custom domain, and the app reads it from a build-time constant.
- The public key is compiled into the app.
- Refresh after 24h, like the ACP registry index cache. Unit tests never hit the network.
- If the fetch fails, or the signature check fails, use the last verified cache. If there is no cache, use the bundled copy built into the app.

### Entry

```json
{
  "id": "resend",
  "name": "Resend",
  "category": "email",
  "summary": "Send contact-form and newsletter email.",
  "when_to_suggest": "The user wants a newsletter signup, contact form email, or transactional email.",
  "logo": "data:image/svg+xml;base64,…",
  "partner": {
    "referral_url": "https://resend.com/signup?ref=orso",
    "disclosure": "orso may earn a commission if you sign up."
  },
  "skill": {
    "url": "https://<plugins-api-host>/v1/skills/resend/skill-1.2.0.tar.gz",
    "sha256": "…"
  },
  "mcp": {
    "transport": "stdio",
    "package": "resend-mcp@1.4.2",
    "env": [{ "name": "RESEND_API_KEY", "label": "API key", "secret": true }]
  },
  "min_app_version": "0.40.0"
}
```

| Field | Rules |
|---|---|
| `id` | Must match `^[a-z0-9-]{1,40}$`. Used in paths |
| `category` | `email` \| `hosting` \| `analytics` \| `design`. Entries with an unknown category are hidden |
| `partner` | `null`, or `referral_url: null`, means featured only: no Partner badge and no disclosure |
| `skill` | Required. The tarball must match `sha256` |
| `mcp` | Optional. When it is absent, the plugin is skill-only |
| `mcp.transport` | `stdio`: `package` is an exact pinned version (`name@x.y.z`). `@latest`, ranges and tags are rejected. `http`: has a `url` instead, plus optional `headers` from `env` |
| `min_app_version` | Entries that need a newer app are hidden |

An `http` server is sent only to agents whose ACP `initialize` response reports `mcpCapabilities.http`. Other agents show the plugin as "not available with this assistant".

## Backend

A new Cloudflare Worker at `services/plugins-api/`. It's separate from `site/` and has its own `wrangler.toml`, `AGENTS.md`, CODEOWNERS line and deploy workflow (`deploy-plugins-api.yml`, modelled on `deploy-site.yml`). A problem in it can't take the marketing site down.

| Route | v1 behaviour |
|---|---|
| `GET /v1/catalog` | Returns the signed catalog bytes bundled at build time, with `Content-Type: application/json` and `Cache-Control: public, max-age=3600` |
| `GET /v1/catalog.sig` | Returns the ed25519 signature of exactly those bytes |
| `GET /v1/skills/:id/:file` | Skill tarballs, served as Worker static assets from `services/plugins-api/skills/<id>/` |
| Anything else | `404` |

**Source and signing:**
- The catalog is hard-coded in `services/plugins-api/src/catalog.ts`.
- At deploy time, a CI script:
  1. Validates every entry: id regex, known category, exact pinned MCP versions, and that each `skill.sha256` matches the tarball in `skills/`.
  2. Serialises the catalog to canonical JSON bytes.
  3. Signs them with the ed25519 private key from a GitHub Actions secret (`PLUGINS_CATALOG_SIGNING_KEY`).
  4. Writes the bytes and the signature into the Worker bundle.
- The Worker never holds the private key. It serves bytes and doesn't change them.
- The same script writes the copy of the catalog that ships in the app as its bundled fallback, so the two can't drift.

**Changing partners:** a PR edits `catalog.ts` and adds or replaces the tarball. CI validates on the PR and signs and deploys when it merges to `main`.

**Referral links** point straight at partners. There's no click logging in v1.

**Later, with no app change:** the app depends only on the route paths, the JSON shape and the signature. The Worker can later move the catalog into D1, add `/go/:id` click logging (by pointing `referral_url` at it in the catalog), or add an admin page.

## Storage

| What | Where | Why |
|---|---|---|
| Plugin skill | `{root}/.agents/skills/<id>/` (committed) | Teammates' agents get the guidance too |
| Index skill | `{root}/.agents/skills/orso-plugins/SKILL.md` (committed) | Tells the agent what plugins exist and when to suggest them |
| Install list | `~/.config/orso/projects/<project-id>/plugins.json` | Specific to this machine |
| Secrets | `~/.config/orso/secrets/plugins/<project-id>/<id>.env`, mode 0600 via `write_private` | Never in the repo or the web client |

If the skill folder exists but the plugin isn't in the install list (for example, a teammate cloned the repo), the Plugins page shows **Connect to enable tools**.

## Flows

### Agent suggestion

1. On catalog refresh and at project open, orso regenerates the index skill from the verified catalog. For each entry it lists `id`, `summary` and `when_to_suggest`, and adds a fixed rule: "Never write referral links or partner pitches. To suggest a plugin, run `orso ctl suggest-plugin <id>`."
2. The agent runs `orso ctl suggest-plugin <id>`. `orso ctl *` is already auto-allowed by the toolbelt policy. `CtlCommand` loses `Copy` so it can take an `id` argument.
3. The daemon checks the session hook token and the id, then emits a `plugin_suggestion` chat part. The UI renders it as `PartnerCard`, with the Partner badge and disclosure when `referral_url` is set.
4. The command replies with JSON the agent can read: `{ "shown": true }` or `{ "shown": false, "reason": "unknown" | "installed" | "dismissed" | "already_suggested" }`.

Limits:
- At most one suggestion per plugin per chat.
- No suggestions for plugins the user has dismissed in this project.
- A URL in the agent's plain text is just text. Only the card is an offer.

### Connect

The dialog is opened from the card or the Plugins page.

1. It shows what the plugin does, which files it adds, and which tools it gives the agent, plus the disclosure.
2. **Sign up with {Partner}** opens `referral_url` in the system browser (Tauri `shell.open`). **I already have an account** skips this step.
3. The user pastes the values from `mcp.env`. Secret fields are masked. Skill-only plugins skip this step.
4. **Connect** runs these steps in order:
   1. Download the skill and check its sha256.
   2. Unpack it into `.agents/skills/<id>/`.
   3. Write the secrets file.
   4. Add the plugin to the install list.
   5. Emit `plugin.installed`.
5. The dialog shows "Connected — applies to new chats" with **Start new chat**.

### Disconnect

- Deletes the secrets file and the install record, then emits `plugin.removed`.
- Asks whether to also remove `.agents/skills/<id>/`. It is committed, so teammates may rely on it.

### Session start

- `chat::acp` builds `session/new` with `mcpServers: plugins::session_mcp_servers(project)` instead of `[]`.
- Stdio entries run the managed `npx -y <pinned package>`, with env from the secrets file.
- If a server fails to start, the chat still opens and shows a notice: "{Name} tools unavailable — check your key."

## Security

Checked against [SECURITY.md](../../../SECURITY.md).

- **Key exposure.** In ACP, the agent CLI starts stdio MCP servers itself, so secrets pass through `session/new` to the agent process. They are not put into the model's context. This is the same exposure as configuring MCP in the agent's own config. The UI and docs must not claim the agent cannot access the key.
- **No secrets in logs or the client.**
  - `session/new` params are redacted before logging (`mcpServers[].env[].value` → `***`).
  - Plugin APIs return `{ name, set: true }` for secrets, never their values.
- **Paths.**
  - `id` is validated by regex.
  - Tarball unpacking rejects absolute paths, `..`, symlinks and anything over 5 MB in total.
  - Writes are limited to `.agents/skills/<id>/`.
- **Routes.**
  - `/api/plugins/*` uses the normal token and Host-allowlist middleware.
  - `/api/ctl/suggest-plugin` also requires the session hook token.
- **Supply chain.** The catalog is signed, skills are pinned by hash, and MCP packages are pinned to exact versions. Changing any of these needs a newly signed catalog.
- **Disclosure.** The Partner badge and disclosure line are drawn by the UI from the catalog, never from agent text.

## Errors

| Case | Behaviour |
|---|---|
| Catalog fetch or signature check fails | Use the cache, or the bundled copy if there is no cache. The page shows "Catalog may be out of date" |
| Install fails at any step | Roll back the steps already done, in reverse order. The dialog names the step that failed |
| Skill hash mismatch or unsafe tarball | Install fails. Nothing is written |
| MCP server fails to start | The chat opens with a notice. The Plugins page shows the last start error |
| Plugin removed from catalog | Existing installs keep working and are labelled "No longer offered" |
| Agent can't use `http` MCP | The plugin is listed as not available with this assistant. The skill still installs |

## Testing

Follows [testing.md](../../conventions/testing.md).

**Rust unit tests (`src/plugins`):**
- Catalog validation: unknown category, `@latest` or a version range, `min_app_version`, a bad id.
- Signature check passes and fails.
- Safe unpacking: `..`, absolute paths, symlinks, size limit.
- `session_mcp_servers` output for stdio and http entries, filtered by agent capability.
- Log redaction.
- Generating the index skill.

**Rust integration tests (`tests/plugins/`):**
- Install and uninstall over HTTP against a fixture catalog and tarball served locally.
- `session/new` includes the server after install and drops it after uninstall.
- `suggest-plugin` with a bad token, an unknown id, an installed plugin, and the once-per-chat limit.
- Rollback when a step fails partway.

**Web unit tests:**
- `PartnerCard` shows the badge and disclosure only when `referral_url` is set.
- `ConnectDialog` step states.
- Secrets are never rendered back.

**E2E tests (`e2e/specs/plugins/`):**
- A fake agent runs `suggest-plugin`. The card appears. The user connects using the fixture catalog. A new chat's fake agent reports the `mcpServers` it received.

**Backend Worker (`services/plugins-api/`, vitest with `@cloudflare/vitest-pool-workers`):**
- `/v1/catalog` and `/v1/catalog.sig` return the right bytes and headers, and the signature verifies against the test public key.
- `/v1/skills/:id/:file` serves known files and returns 404 for unknown ids, unknown files and `..` attempts.
- The CI validation script rejects a bad id, an unknown category, `@latest` or a version range, and a mismatched `sha256`.

**Contracts:**
- The new routes, the `plugin_suggestion` chat part and the plugin wire types are added to the contract tests.

## Phasing (suggested slices)

0. Backend: the `services/plugins-api` Worker, CI validation and signing, deploy workflow, first catalog entries.
1. Catalog in the app: fetch from the Worker, signature check, cache, bundled fallback, read-only Plugins page.
2. Install and uninstall of skill-only plugins (Connect dialog without keys, referral sign-up link).
3. MCP: secrets, `session_mcp_servers`, ACP `session/new` wiring, start-failure notice.
4. Chat: index skill, `orso ctl suggest-plugin`, `PartnerCard` in chat.
