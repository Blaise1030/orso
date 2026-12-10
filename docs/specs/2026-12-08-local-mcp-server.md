# Local MCP server

- Status: draft
- Tracker: none yet (created at the plan's Track step)
- Areas: new module `mcp` (`src/mcp/`, `tests/mcp/`, `e2e/specs/mcp/`), `src/auth.rs`, `src/config.rs`, `src/composition.rs` and `src/state.rs` (wiring, one new `AppState` field), `src/lib.rs` (startup), `src/main.rs` (CLI), `src/http/mod.rs` (router), `web/src/modules/settings/` and the wire types in `web/src/core/types.ts` / `api.ts`. Auth, startup, wiring, router and wire types are Platform seams ([ownership.md](../conventions/ownership.md#shared-seams)).
- Owner: Platform owns the `mcp` module (it is mostly auth and startup). Assistant reviews the chat tools.

## Problem

A person who builds their site with orso and also uses Claude Code or Codex on the same machine can't let that agent work with orso. The agent can't list their changes, edit content, read a review, publish, or ask orso's assistant to do something, so they switch to the orso window or copy things by hand. orso's API already does all of this, but the desktop app picks a new random port and token on every launch, so an outside agent has no stable way to find it.

## Terms

- **Daemon:** the `orso serve` process that holds the REST API. The desktop app starts one as a sidecar; `just dev` and `orso serve` start one too.
- **Outside agent:** Claude Code or Codex, running on the same machine. **Assistant:** orso's own chat agent inside the app. The spec never uses "agent" alone.
- **Change:** a task on its own git branch. **Project:** one site folder.
- **`orso ctl`:** the existing CLI that the assistant uses inside a chat, authenticated by a per-chat hook token in its environment. An outside agent has neither, so it can't reuse it.
- **MCP token:** a second random token, made new at each daemon start, accepted only on the routes that have a tool.

## How it works

```
Outside agent ──stdio──► orso mcp ──REST + MCP token──► running daemon
                            │                                ▲
                            └── reads discovery file ────────┘ (written at daemon start)
```

- `orso mcp` is a new subcommand. The outside agent starts it as its MCP server over stdio. It exposes **tools only**, using an existing Rust MCP crate (candidate: `rmcp`; the plan confirms it) rather than hand-written framing.
- **One registry is the single source of truth:** `src/mcp/tools.rs` lists every tool as (name, method, path, hint, input schema). `orso mcp` builds its tool list from it, and the daemon builds the MCP-token allowlist from it. A route with no entry is unreachable with the MCP token, including routes added later.
- At startup the daemon writes a **discovery file**: URL, MCP token, pid, version. It lives in the per-user app data directory, found by one function in `config.rs` that the daemon and `orso mcp` both call (independent of `--runtime-dir`). `orso mcp` reads it on **every tool call**, so a daemon restart (new port, new token) needs no reconnect.
- Each tool is one daemon route, except `chat_send` (F5), which is the one composite.
- Threat model, added to `SECURITY.md`: the MCP token limits what an over-eager or prompt-injected outside agent can reach *through orso*. It does not protect against another process of the same user, which can read the file and the project folder anyway.

## Flows

### F1: Connect an outside agent
`User opens Settings → Connect your agent → copies a command → runs it in a terminal → asks Claude Code or Codex to list their orso changes → sees the list`

Acceptance criteria:
- F1.1: Given the app is running, when the user opens Settings, then a "Connect your agent" section shows a `claude mcp add` command and a `codex mcp add` command, each with a copy button. Each runs this daemon's own `orso` binary (`Config::hook_exe_path`) with `mcp`, quoted so a path with spaces works. The commands come from a new UI-only route `GET /api/mcp/connect`, which the MCP token can't reach.
- F1.2: Given the user ran the command, when the outside agent calls `changes_list`, then it gets the same changes the UI shows for that project.
- F1.3: The app never writes to the user's Claude Code or Codex config.

### F2: Find the daemon, and fail clearly
`Outside agent calls a tool → orso mcp finds the running daemon, or says what is wrong`

Acceptance criteria:
- F2.1: Given a daemon is running, when a tool is called, then `orso mcp` reads the discovery file and reaches that daemon, whatever port it picked.
- F2.2: Given a daemon restarts between two calls, then the second call reaches the new daemon with no reconnect.
- F2.3: Given the daemon starts, then it writes the file atomically, mode `0600`, in a directory with mode `0700`. A graceful shutdown deletes it, only if the pid in it is still its own.
- F2.4: Given no file exists or `/api/health` doesn't answer, when a tool is called, then the tool returns an error saying orso isn't running and to open the app. The MCP session stays up and the next call works once orso is running.
- F2.5: Given two daemons ran (for example the desktop app and `just dev`), then the last one to start owns the file. This is best effort.
- F2.6: Given the daemon runs with `--no-auth`, then no MCP token is made, tools work, and the allowlist does not apply: in this mode any local client already reaches every route. The Settings section says so.

### F3: Read what the user can read
`Outside agent calls a read tool → gets the data the UI shows`

Acceptance criteria:
- F3.1: Every GET route in the registry has a read tool with `readOnlyHint`.
- F3.2: Given an unknown project or change, then the tool result is an MCP error carrying the daemon's error code and message.
- F3.3: Given a file path outside the project, then the daemon's existing path check rejects it and the tool returns that error.
- F3.4: `project` is the project id from `projects_list`. Every tool that needs one documents that in its schema.

### F4: Do what the user can do
`Outside agent calls an action tool → orso does it, and the UI shows the result`

Acceptance criteria:
- F4.1: Every non-GET route in the registry has an action tool. Tools that delete or overwrite data, or send work out of the machine (discard, remove, restore, publish, share, deploy, decide, clone), carry `destructiveHint`. Hints are advisory; the client may or may not prompt. The allowlist, not the hint, is the security control.
- F4.2: Given the outside agent creates a change and edits a content entry, then the open UI shows both through its event stream with no reload.
- F4.3: Given invalid input, then the daemon's validation error comes back unchanged.

### F5: Ask the assistant to do something
`Outside agent calls chat_send with a prompt → waits → gets the assistant's reply`

Acceptance criteria:
- F5.1: Given a chat, when `chat_send` is called, then it posts the message and polls the chat until the turn ends, then returns `{status: "done", text, changes: [...]}` (the assistant's final text, and the files and tool calls of the turn).
- F5.2: Given the turn is still running after `timeout_s` (default 120, so it fits common client tool timeouts), then it returns `{status: "running", chatId}` and leaves the turn running. `chat_get` returns the result later; `chat_stop` stops it.
- F5.3: Given the assistant asks for permission to run something, then `chat_send` and `chat_get` return `{status: "needs_approval", request}`. **There is no tool to answer it.** The user answers in the app, so a person always approves commands.
- F5.4: `chat_send` runs the assistant in the permission mode the user set in the app. The outside agent cannot change that mode (see F6.2).

### F6: Limit what the MCP token reaches
`Anything holding the MCP token calls a route with no tool → daemon refuses`

Acceptance criteria:
- F6.1: Given the MCP token, when a request hits a route that has no registry entry, then the daemon answers 403 and runs nothing. This covers the terminal routes, machine setup, GitHub sign-in and sign-out, and the hook-token `ctl` routes.
- F6.2: **The MCP token can never cause a command to run without a person approving it.** No registry entry exists for any route that sets or runs a command: `PUT /api/settings` (holds the `dev` and `install` commands), `PATCH /api/projects/{id}` (holds `autoApprove`), plugin install and uninstall, assistant approvals, agent and runtime setup, and the terminal. A test fails if the registry names one.
- F6.3: Every route the router defines is either in the registry or on an explicit "not for MCP" list. A test fails on a new route that is in neither, so the team that adds it must classify it.
- F6.4: The Host-header allowlist still applies to MCP-token requests.
- F6.5: The MCP token is never in a URL, a log line or the web bundle, and the daemon token never appears in the discovery file.
- F6.6: `SECURITY.md` gets the invariant from F6.2, the threat model above, and "every route needs a token" reworded for two tokens.

## Tool surface

Tool names are `<group>_<verb>`, defined by the registry. Every route in the router is a tool except the Out of scope list, UI-only routes (order prefs, tours, dismissals, event stream, preview redirects and assets) and the five `orso ctl` routes.

| Group | Tools |
|---|---|
| projects | list, create, remove, init, clone from GitHub, list GitHub repos, GitHub status |
| changes | list, active, create, switch, leave, update (pull the latest from `main`), discard, share, status, edits (unsaved edits), branch diff, ready, draft, publish, cleanup, live, sync status / start / end, conflicts list / get / choose / finish / abandon |
| content | collections, entries, entry get / create / update / delete, rename, impact (what links to an entry), create translation, history list / version, media list, preview path |
| design | get, put |
| files | tree, file |
| preview | state, restart, pins list / create / update / delete |
| review | list, detail, diff, conversation, comment, decide (approve or send back) |
| chat | providers, models, set model, list, create, get, delete, send, stop |
| checkpoints | list, diff, restore |
| plugins | catalog, installed |
| deploy | deploy, deploy URL |

Settings get is a tool; settings put is not (F6.2).

## Also required in the same work

`src/mcp/AGENTS.md`, CODEOWNERS lines for each new folder, an update to `docs/architecture.md` and `src/AGENTS.md` (the CLI list), `.github/scripts/ci-select.mjs` entries for the module's dependencies, and a help article (run `finding-help-docs-drift`).

## Out of scope

- **Anything that sets or runs a command** (F6.2), machine setup (`/api/setup/*`), the terminal and GitHub sign-in and sign-out. The outside agent already has a shell; these would let the MCP token run commands through orso.
- Renaming a project, and changing a project's auto-approve mode, from an outside agent (both are in `PATCH /api/projects/{id}`).
- Binary uploads: media upload and chat attachments.
- MCP resources, prompts and the event stream. Tools return results directly.
- An HTTP MCP endpoint, remote or multi-user access, OAuth, and Windows.
- An on/off switch for MCP access. The user has to set the outside agent up on purpose, and the token lives for one daemon run.
- Detecting a version mismatch between `orso mcp` and the daemon.
- Editing the user's agent config for them.

## Open questions

- **Q1. Which commands may an outside agent trigger?** You asked for everything the user can do. Four of those routes also let the MCP token run any command on the machine: changing `orso.json` (`dev` runs through a shell), turning on `autoApprove` (the assistant then skips every permission prompt), installing a plugin, and answering the assistant's own permission prompt. I left them out (F6.2) so a person always approves a command. **Recommended: keep them out.** The alternative is to include them and say plainly in `SECURITY.md` that the MCP token equals a shell. Then the narrower token adds little, and I would use the daemon token and drop F6.
- Once the plan exists, it builds the tools in groups, `changes`, `content`, `review` and `chat` first. You asked for full coverage, so the spec keeps all of it. The roughly 90 tools cost the outside agent context in every session, and the plan will say how to keep names short.

## Release notes

Connect Claude Code or Codex to orso. Add orso as an MCP server from Settings, and your agent can list and edit changes and content, read reviews, publish, and ask orso's assistant for help, while the app is running. Anything that runs a command still needs your approval in the app.
