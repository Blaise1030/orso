# Clean Architecture Design

**Goal:** Restructure orso (Rust daemon `src/` + web UI `web/src/`) into strict
ports & adapters (clean architecture), behaviour-preserving.

## Layers (dependencies point inward only)

```
interfaces -> application -> domain
infrastructure -> application (implements ports) -> domain
composition root wires infrastructure adapters into application
```

| Layer | Rust (`src/`) | Web (`web/src/`) | May depend on |
|---|---|---|---|
| domain | `domain/` pure value objects, invariants, `ErrorCode` | `domain/` wire types, pure rules | std / language only |
| application | `application/` use-cases + port traits | `application/` use-case helpers over ports | domain |
| infrastructure | `infrastructure/` git, fs, GitHub, process, events adapters | `infrastructure/` daemon API + socket clients | application ports, domain, external crates |
| interfaces | `interfaces/` axum router/handlers, CLI, ctl | `ui/` Vue app, modules, components | application, domain |
| composition | `composition.rs` / `AppState::new` | `main.ts` | all (wiring only) |

## Rules

1. `domain` has no I/O: no `tokio`, `axum`, `reqwest`, `std::fs`, `std::process`.
2. `application` defines ports (traits / TS interfaces); it never imports
   `infrastructure` or `interfaces`.
3. `infrastructure` implements ports by delegating to existing subsystem
   modules (`git`, `fs`, `github`, `events`, runtime, chat) during the
   strangler migration; those modules are infrastructure by classification.
4. `interfaces` only translates transport <-> application: HTTP handlers parse,
   call, map `ApiError` to the `{error:{code,message}}` envelope; Vue
   components render and dispatch, never fetch directly (they go through
   `infrastructure` clients via stores/application).
5. Existing public paths (`orso::git`, `orso::http`, `@/core/api`, ...) remain
   as deprecated re-export shims until callers migrate; integration tests
   must pass unmodified.
6. Conformance is enforced by tests, not review: `tests/architecture.rs`
   (Rust source scan) and `web/src/architecture.test.ts` (import scan).

## Migration (strangler-fig)

- Phase 1 (this change): layer skeleton, domain value objects extracted,
  port traits + adapters over existing subsystems, composition root,
  interfaces facade, web layer barrels, conformance tests, docs.
- Phase 2: move handlers in `http/` behind application use-cases one
  vertical slice at a time (changes, content, chat), deleting shims.
- Phase 3: split `github.rs` (7.3k lines) behind `GithubPort`; shrink
  `AppState` to a wiring struct of `Arc<dyn Port>`.

## Non-goals

No behaviour, route, wire-format, or error-envelope change. No new crates
or npm packages. No test rewrites except added conformance tests.
