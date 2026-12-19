# orso — autonomous agent guide

Local site-builder daemon: Go daemon (`wails/`, binary `orso` from `wails/cmd/orso`) with embedded Vue UI (`web/`), the Mac app (`wails/main.go`, a Wails window running the daemon in-process), preview bridge (`packages/bridge/`, embedded in the daemon) and starter templates (`templates/`, one folder per `Templates` entry in `wails/projects/templates.go`).

**Read the nearest `AGENTS.md` before editing a directory.** Root rules here; each module directory has its own.

## Clean architecture (enforced by tests)
Moved to [docs/conventions/architecture.md](docs/conventions/architecture.md).

## Commands
| Task | Command |
|---|---|
| Dev (daemon :7800 + Vite :5173) | `just dev` |
| Full build | `just build` |
| The PR gate: CI on your pushed branch, loop until green | `gh workflow run ci.yml --ref <branch>` ([verification.md](docs/conventions/verification.md)) |
| All tests (before a PR when shared code changed) | `just test` |
| Go tests | `go test ./...` in `wails/` |
| Web tests | `pnpm -C web test` |
| E2E, whole suite (Playwright) | `just e2e` |

What must pass before a PR: [docs/conventions/verification.md](docs/conventions/verification.md).

## Repo rules
- Tracker and commit/PR rules: [docs/conventions/git.md](docs/conventions/git.md).
- Contracts (routes, wire types, error envelope): [docs/conventions/testing.md](docs/conventions/testing.md).
- Worktrees and branches: [docs/conventions/branching.md](docs/conventions/branching.md).
- Do not edit `web/dist`, `target/`, or generated lockfiles by hand.

## Conventions
<!-- repo-conventions v2 -->

- Code review: [REVIEW.md](REVIEW.md). Read before reviewing a change.
- Security: [SECURITY.md](SECURITY.md). Read before reviewing a change for security, or changing auth, permissions or how user input is handled.
- Code owners: [.github/CODEOWNERS](.github/CODEOWNERS). Who reviews each path.
- Pull requests: [.github/pull_request_template.md](.github/pull_request_template.md). Fill every section when opening a PR.
- Git: [docs/conventions/git.md](docs/conventions/git.md). Read before committing or opening a PR, especially when passing the PR body yourself.
- Branching: [docs/conventions/branching.md](docs/conventions/branching.md). Read before creating a branch or opening a PR.
- Verification: [docs/conventions/verification.md](docs/conventions/verification.md). Run before opening a PR.
- Testing: [docs/conventions/testing.md](docs/conventions/testing.md). Read before writing or changing tests.
- Architecture: [docs/conventions/architecture.md](docs/conventions/architecture.md). Read before adding a file or module.
- AI SDLC: [docs/conventions/ai-sdlc.md](docs/conventions/ai-sdlc.md). Steps and human gates from spec to release; read before starting feature work.
- Ownership: [docs/conventions/ownership.md](docs/conventions/ownership.md). Which team owns each part of the product, and the shared seams Platform reviews.

## Claude Code

Moved word for word from the old `CLAUDE.md` (headings demoted two levels to sit under this one).

Tracker: GitHub Issues, Blaise1030/orso

### context-mode — MANDATORY routing rules

You have context-mode MCP tools available. These rules are NOT optional — they protect your context window from flooding. A single unrouted command can dump 56 KB into context and waste the entire session.

#### BLOCKED commands — do NOT attempt these

##### curl / wget — BLOCKED
Any Bash command containing `curl` or `wget` is intercepted and replaced with an error message. Do NOT retry.
Instead use:
- `ctx_fetch_and_index(url, source)` to fetch and index web pages
- `ctx_execute(language: "javascript", code: "const r = await fetch(...)")` to run HTTP calls in sandbox

##### Inline HTTP — BLOCKED
Any Bash command containing `fetch('http`, `requests.get(`, `requests.post(`, `http.get(`, or `http.request(` is intercepted and replaced with an error message. Do NOT retry with Bash.
Instead use:
- `ctx_execute(language, code)` to run HTTP calls in sandbox — only stdout enters context

##### WebFetch — BLOCKED
WebFetch calls are denied entirely. The URL is extracted and you are told to use `ctx_fetch_and_index` instead.
Instead use:
- `ctx_fetch_and_index(url, source)` then `ctx_search(queries)` to query the indexed content

#### REDIRECTED tools — use sandbox equivalents

##### Bash (>20 lines output)
Bash is ONLY for: `git`, `mkdir`, `rm`, `mv`, `cd`, `ls`, `npm install`, `pip install`, and other short-output commands.
For everything else, use:
- `ctx_batch_execute(commands, queries)` — run multiple commands + search in ONE call
- `ctx_execute(language: "shell", code: "...")` — run in sandbox, only stdout enters context

##### Read (for analysis)
If you are reading a file to **Edit** it → Read is correct (Edit needs content in context).
If you are reading to **analyze, explore, or summarize** → use `ctx_execute_file(path, language, code)` instead. Only your printed summary enters context. The raw file content stays in the sandbox.

##### Grep (large results)
Grep results can flood context. Use `ctx_execute(language: "shell", code: "grep ...")` to run searches in sandbox. Only your printed summary enters context.

#### Tool selection hierarchy

1. **GATHER**: `ctx_batch_execute(commands, queries)` — Primary tool. Runs all commands, auto-indexes output, returns search results. ONE call replaces 30+ individual calls.
2. **FOLLOW-UP**: `ctx_search(queries: ["q1", "q2", ...])` — Query indexed content. Pass ALL questions as array in ONE call.
3. **PROCESSING**: `ctx_execute(language, code)` | `ctx_execute_file(path, language, code)` — Sandbox execution. Only stdout enters context.
4. **WEB**: `ctx_fetch_and_index(url, source)` then `ctx_search(queries)` — Fetch, chunk, index, query. Raw HTML never enters context.
5. **INDEX**: `ctx_index(content, source)` — Store content in FTS5 knowledge base for later search.

#### Subagent routing

When spawning subagents (Agent/Task tool), the routing block is automatically injected into their prompt. Bash-type subagents are upgraded to general-purpose so they have access to MCP tools. You do NOT need to manually instruct subagents about context-mode.

#### Output constraints

- Keep responses under 500 words.
- Write artifacts (code, configs, PRDs) to FILES — never return them as inline text. Return only: file path + 1-line description.
- When indexing content, use descriptive source labels so others can `ctx_search(source: "label")` later.

#### ctx commands

| Command | Action |
|---------|--------|
| `ctx stats` | Call the `ctx_stats` MCP tool and display the full output verbatim |
| `ctx doctor` | Call the `ctx_doctor` MCP tool, run the returned shell command, display as checklist |
| `ctx upgrade` | Call the `ctx_upgrade` MCP tool, run the returned shell command, display as checklist |
