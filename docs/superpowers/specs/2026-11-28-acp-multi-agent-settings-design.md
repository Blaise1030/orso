# ACP multi-agent via Settings — design

Status: approved in chat 2026-11-28; Phase 1 implementation planned and in progress
(`docs/superpowers/plans/2026-11-28-acp-multi-agent-settings.md`).
Scope: Phase 1 implements Settings-first ACP Registry + local ACP agents.
Phase 2 (orchestration) is specified here only — not built in this effort.

## Intent

**Who:** orso users who want coding agents beyond the four managed assistants
(Cursor, Claude, Codex, OpenCode), configured from App settings like today.

**Success (Phase 1):**
- From **Settings → Assistants**, add an agent from the official ACP Registry
  (with license/terms review) or a local ACP command.
- The agent appears in the chat provider picker; a new chat runs it over ACP
  (one long-lived process per chat, as today).
- Built-ins stay first-class; drag order still picks the default.
- No T3 Code branding; compliance with ACP Registry auth/license expectations
  and user responsibility for third-party agent terms.

**Out of scope (Phase 1):**
- Cross-provider `delegate_task` / child-thread orchestration (Phase 2 stub only)
- Mid-chat provider switch
- Multiple instances of the same registry agent (work vs personal)
- Full env-var editor beyond existing install/sign-in guides
- Permission-mode settings in App settings (remain on the chat thread)

**Constraints:**
- Browser never speaks ACP; daemon only.
- Prefer extending `agents.json`, setup APIs, and `AssistantSettings.vue` over
  a parallel catalog file.
- Wire envelope stays `{error:{code,message}}`; additive provider fields only.
- Registry installs verify SHA-256 when provided; npx/uvx packages are version-pinned
  (never `@latest`).
- Patterns may learn from t3code; do not copy T3 trademarks or imply affiliation.

## Decisions

| Question | Choice |
|---|---|
| Persistence | Extend `~/.config/orso/agents.json` (Approach A) |
| UI home | Settings → Assistants (`AssistantSettings.vue`) |
| Discovery | Daemon fetches ACP Registry; UI calls orso APIs only |
| Auth | Reuse `/api/setup/providers/{id}/sign-in*` (Agent / Terminal) |
| Process model | Unchanged: one ACP child per `(project_id, chat_id)` |
| Orchestration | Phase 2 stub only |
| Duplicate instances | Deferred past Phase 1 |

## Phase 1 — Data model

Built-in overrides remain valid:

```json
{
  "claude": {
    "command": ["claude"],
    "acp": ["npx", "--yes", "@agentclientprotocol/claude-agent-acp"]
  }
}
```

User-added entries may include metadata:

```json
{
  "copilot": {
    "command": ["copilot"],
    "acp": ["copilot", "acp"],
    "displayName": "GitHub Copilot",
    "source": "registry",
    "registryId": "github-copilot",
    "version": "1.2.3",
    "license": "MIT",
    "licenseUrl": "https://…/LICENSE",
    "repository": "https://github.com/…",
    "acceptedLicenseAt": "2026-11-28T12:00:00Z"
  },
  "dsh": {
    "command": ["dsh"],
    "acp": ["dsh", "--profile", "acp"],
    "displayName": "DeepSeek Harness",
    "source": "local"
  }
}
```

### Rules

| Rule | Detail |
|---|---|
| Ids | lowercase + hyphens; colliding with a built-in id means override |
| `acp` | required, non-empty for any chat-selectable agent |
| `source` | `builtin` (implicit) · `local` · `registry` |
| Registry add | require `licenseUrl` when the registry entry has one (DimCode exemption); user ack sets `acceptedLicenseAt` |
| Install root | `runtimes/acp-registry/<id>/<version>/` under the managed runtime store, with install metadata |
| Order | existing `assistant-order.json`; new ids append; Settings drag-reorder wins |
| List API | `GET /api/chat/providers` may add `displayName`, `source`, `licenseUrl`, `version` (additive) |

## Phase 1 — Daemon APIs

### Additive reads

| Route | Change |
|---|---|
| `GET /api/chat/providers` | Optional `displayName`, `source`, `licenseUrl`, `version` per provider |
| `GET /api/setup/status` | Include user-added agents in assistant rows (ready when ACP argv resolves and auth probe allows chat) |

### Registry

| Route | Contract |
|---|---|
| `GET /api/setup/acp-registry` | `{ agents: [{ id, name, description, version, license, licenseUrl, repository, platforms }] }` from the official registry CDN index, cached, filtered to the host platform |
| `POST /api/setup/acp-registry/{id}/add` | Body `{ acceptLicense: true }`. Install binary (verify SHA-256 when present) or pinned npx/uvx; append `agents.json`; return provider status. **400** if license ack missing when `licenseUrl` is required |
| `DELETE /api/setup/agents/{id}` | Remove a user-added entry; optionally uninstall registry artifacts. Reject built-in ids |

### Local ACP

| Route | Contract |
|---|---|
| `POST /api/setup/agents/local` | `{ id, displayName, acp: string[] }` — literal argv, no shell expansion. Unique id, non-empty `acp` → write `agents.json` → verify spawn (same idea as `POST /api/setup/providers/{id}/verify`) |

### Auth

Reuse existing:

- `POST` / `GET /api/setup/providers/{id}/sign-in`
- `POST .../sign-in/code`, `.../cancel`, `.../sign-out`

Env-variable-only agents use guide copy in Phase 1 (no new auth method type).

### Failure behavior

- Registry unreachable: serve a still-fresh cache, else a clear error.
- Binary without `sha256`: prefer npx/uvx pin when available; otherwise install with an explicit status warning.
- Reject any proposed package argv that uses `@latest` or unpinned ranges.

## Phase 1 — Settings UX

Surface: `web/src/modules/settings/AssistantSettings.vue` (+ assistant store / rows).

- Built-in rows unchanged (download, sign-in, guide, Default).
- User-added rows: `displayName`, **Local** / **Registry** badge, **Remove**.
- Drag / Alt+Up/Down order unchanged; Recheck covers all rows.
- **Add assistant** dialog:
  1. **Local command** — id, display name, ACP args (one per row) → `POST /api/setup/agents/local`.
  2. **ACP Registry** — search cached index; detail shows description, version, license link, repository; checkbox “I have reviewed this agent’s license/terms” required when `licenseUrl` is present → `POST .../acp-registry/{id}/add`.
- Copy: registry agents are third-party; review license before adding. Label the catalog “ACP Registry” (link agentclientprotocol.com). No T3 naming.
- After add, if not chat-ready: reuse `CliGuide` / `SetupTerminal` via existing sign-in routes; otherwise generic Sign in / Recheck.

## Phase 1 — Chat picker

- `web/src/modules/chat/providers.ts` and composer picker consume the extended provider list.
- Show `displayName` when set; else id.
- New chats still bind one provider for that chat’s life.
- No mid-chat provider switch in this effort.
- Models: existing `GET /api/chat/providers/{provider}/models` when reported; empty → current default / free-text behavior.

## Phase 2 — Orchestration (spec only)

Not implemented in Phase 1. Follow-on design intent:

| Idea | Intent |
|---|---|
| Child chats | Parent turn may spawn linked chats (`parentChatId`), each with its own ACP process |
| Explicit delegate | Tool/MCP “run on provider X”; never a silent mid-thread provider swap |
| Lineage UI | Collapsible child cards under the parent; related to Appearance “Show assistant steps” |
| Permissions | Children inherit the thread permission mode; agents cannot self-approve |
| Compliance | Delegate only to agents the user already added and license-accepted in Settings |

## Architecture sketch

```text
Settings → Assistants
    │
    ├─ built-ins ──► runtime manager (existing)
    ├─ local add ──► agents.json
    └─ registry add ► CDN index → install under runtimes/acp-registry/ → agents.json
                                              │
GET /api/chat/providers ◄─────────────────────┘
                                              │
New chat → ChatManager.start(acp argv) ──► one ACP stdio process per chat
```

## Testing

- Rust: parse/write extended `agents.json`; reject `@latest`; license ack required; delete built-in rejected; registry cache/filter unit tests with fixtures (no live CDN in CI).
- Web: AssistantSettings Add dialog (local + registry license checkbox); Remove; order with mixed built-in/user rows; provider picker shows `displayName`.
- Architecture tests unchanged unless new cross-layer imports appear — keep daemon access behind `@/infrastructure`.

## References

- ACP Registry: https://agentclientprotocol.com/get-started/registry  
- Registry format / `license_url` / auth: agentclientprotocol/registry `FORMAT.md`, `AUTHENTICATION.md`  
- Prior orso ACP chat: `docs/superpowers/specs/2026-10-24-acp-chat-remove-terminal-design.md`  
- Managed runtimes: `docs/agent-runtimes.md`  
- Inspirational UX (not a dependency): t3code Settings → Providers + ACP docs — MIT source patterns only; no T3 branding
