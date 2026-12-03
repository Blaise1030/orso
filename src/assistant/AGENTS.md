# Module — assistant

Owns the coding assistants orso runs, on the daemon side:

- `providers.rs`: the provider registry (which coding CLIs the daemon can launch, read from `agents.json`) and each one's turn-end hook.
- `runtime/`: managed runtimes. Downloads, verifies and resolves pinned Node and agent CLIs, managed copy first, then the login-shell PATH. It has its own `AGENTS.md`.

`lib.rs` re-exports both as `orso::providers` and `orso::runtime` for the tests; new code uses `crate::assistant::...`. The chat (agent processes, history, `/api/chat/*`) is the `chat` module, and the assistant setup routes are in `src/settings/http/setup.rs`. The web side is `web/src/modules/assistant/`.

## Autonomous workflow
1. Read this file, `mod.rs` and the file you're changing, plus its tests.
2. State the change in one sentence; keep it inside this module. Use other modules only through their `pub` items, never their internals.
3. Reproduce first (failing test or command), make the smallest fix, then verify.
4. Never commit, push, or open a PR unless the user asked in this session. Leave unrelated/untracked files alone.

## Verify
```sh
cargo test --lib assistant      # this module's unit tests (providers, runtime)
cargo test --test setup         # assistant setup over HTTP
cargo test --test architecture
```
