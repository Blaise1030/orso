# Architecture — clean architecture (ports & adapters)

orso is layered so dependencies point inward only. Transport and external
systems can change without touching domain rules or use-cases.

```
            ┌─────────────┐   ┌──────────────────┐
            │ interfaces  │   │ infrastructure   │
            │ http, CLI,  │   │ git, fs, GitHub, │
            │ ctl, Vue UI │   │ process, events  │
            └──────┬──────┘   └────────┬─────────┘
                   │                   │ implements ports
                   ▼                   ▼
            ┌─────────────────────────────────┐
            │ application: use-cases + ports  │
            └────────────────┬────────────────┘
                             ▼
            ┌─────────────────────────────────┐
            │ domain: pure types + invariants │
            └─────────────────────────────────┘
        composition root wires adapters -> use-cases -> interfaces
```

## Rust daemon (`src/`)

| Layer | Location | Contents |
|---|---|---|
| domain | [domain/mod.rs](/Users/blaise/Developer/cms/src/domain/mod.rs) | `ErrorCode`, `ProjectId`, `ChatId`, `ChangeBranch` + invariants. No I/O. |
| application | [application/mod.rs](/Users/blaise/Developer/cms/src/application/mod.rs) | Port traits (`GitPort`, `FilePort`, `ProjectPort`, `GithubPort`, `EventPort`) and use-cases over them. |
| infrastructure | [infrastructure/mod.rs](/Users/blaise/Developer/cms/src/infrastructure/mod.rs) | Adapters (`GitAdapter`, `FileAdapter`, `ProjectAdapter`, `GithubAdapter`, `EventAdapter`) over the existing subsystem modules (`git`, `fs`, `github`, `projects`, `events`, `runtime`, `chat`, `devserver`, `watch`, `terminal`), which are infrastructure by classification. `image_type` tells what image some bytes are (`review` and `preview` share it). |
| interfaces | [interfaces/mod.rs](/Users/blaise/Developer/cms/src/interfaces/mod.rs) | HTTP (`http/mod.rs` router + middleware; each module's handlers in `src/<module>/http.rs`), CLI (`main.rs`), ctl. Only transport translation. |
| composition | [composition.rs](/Users/blaise/Developer/cms/src/composition.rs) | `build_router`, `use_cases`: the one place adapters meet use-cases. `AppState` is the runtime registry it wires. `AppState.plugins` (`Arc<PluginCatalog>`, a Platform seam) holds the signed partner-plugin catalog source: remote (the configured value is the full catalog URL; the signature is at `<url>.sig`), 24h cache, bundled fallback. `AppState.screenshots` (`Arc<preview::screenshots::Screenshots>`, a Platform seam) is the one slot per project for the screenshot an agent asked for: `orso ctl screenshot` emits the `preview.capture` event (`{projectId, requestId, path, device}`) on the events socket, an open app window answers `POST /api/projects/{id}/screenshots/{requestId}`, and the waiting command gets the saved path. |

Legacy paths (`orso::error`, `orso::http`, `orso::git`, ...) remain as
re-export shims; new code imports the layer paths.

Product modules (`assistant`, `changes`, `chat`, `checkpoints`, `content`, `design`, `files`,
`github`, `preview`, `projects`, `review`, `settings`, `terminal`) each live in `src/<module>/`,
with their route handlers in `http.rs` ([conventions/architecture.md](conventions/architecture.md#modules)).
A few moved files keep a crate-root re-export for the tests (`orso::init`, `orso::devserver`,
`orso::snapshot_build`, `orso::watch`, `orso::conflict_preview`, `orso::providers`, `orso::runtime`).

## Web UI (`web/src/`)

| Layer | Location | Contents |
|---|---|---|
| domain | [domain/index.ts](/Users/blaise/Developer/cms/web/src/domain/index.ts) | Wire types + pure rules (canonical defs in `core/types` during migration). |
| application | [application/index.ts](/Users/blaise/Developer/cms/web/src/application/index.ts) | `DaemonPort` + use-cases taking the port as an argument. |
| infrastructure | [infrastructure/index.ts](/Users/blaise/Developer/cms/web/src/infrastructure/index.ts) | Daemon REST/WS clients (`core/api`, `core/socket`, `core/daemon`). |
| ui (interfaces) | [ui/index.ts](/Users/blaise/Developer/cms/web/src/ui/index.ts) | Vue shell (`app/`), feature views/stores (`modules/`), primitives (`components/`). No direct `fetch`. |

## Rules (enforced by tests)

- [tests/architecture.rs](/Users/blaise/Developer/cms/tests/architecture.rs): domain has no tokio/axum/reqwest/fs/process; application imports no infrastructure/interfaces; the router is built via the composition root; `ErrorCode` is owned by domain.
- [architecture.test.ts](/Users/blaise/Developer/cms/web/src/architecture.test.ts): same checks for the web layers, plus use-cases proven against a fake port; every web module has an `index.ts`, and modules import each other only through it.

Run: `cargo test --test architecture` and `pnpm --dir web test src/architecture.test.ts`.

## Migration roadmap

1. **Done (strangler skeleton):** layers, ports, adapters, composition root, conformance tests.
2. Move `http/` handlers behind application use-cases slice by slice (changes, content, chat); delete shims as callers migrate.
3. Split `github/mod.rs` behind `GithubPort`; shrink `AppState` to `Arc<dyn Port>` fields.
