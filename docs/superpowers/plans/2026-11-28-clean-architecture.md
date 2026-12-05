# Clean Architecture Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Layer orso daemon + web UI into domain/application/infrastructure/interfaces with ports & adapters, behaviour-preserving.

**Architecture:** Strangler-fig: new layer modules own the canonical paths; existing modules classified as infrastructure/interfaces and re-exported via shims; conformance tests ban inward-violating imports.

**Tech Stack:** Rust 2021 (axum/tokio), Vue 3 + TypeScript (vite/vitest).

**Spec:** [2026-11-28-clean-architecture-design.md](/Users/blaise/Developer/cms/docs/superpowers/specs/2026-11-28-clean-architecture-design.md)

## Global Constraints

- No route, wire, or error-envelope change; `tests/` integration tests pass unmodified.
- Domain: no tokio/axum/reqwest/std::fs/std::process.
- Application never imports infrastructure or interfaces.

## Review Focus

- Empty/missing project id still maps to ENOENT via ports.
- Adapter delegation preserves git/fs error codes exactly.
- Web UI components must not gain new direct `fetch` calls.

---

### Task 1: Rust domain layer
Files: create `src/domain/{mod,ids,error}.rs`; modify `src/lib.rs`, `src/error.rs` (shim).
- [ ] Domain value objects `ProjectId`, `ChatId`, `ChangeBranch` with invariant tests; re-export `ErrorCode` from domain.

### Task 2: Rust application ports + use-cases
Files: create `src/application/{mod,ports,use_cases}.rs`.
- [ ] Port traits `GitPort`, `FilePort`, `GithubPort`, `EventPort`; use-case `GetProjectDir` exercised against a fake port in unit tests.

### Task 3: Rust infrastructure adapters + composition + interfaces facade
Files: create `src/infrastructure/{mod,git,filesystem,github,events}.rs`, `src/composition.rs`, `src/interfaces/{mod,http}.rs`.
- [ ] Adapters delegate to `crate::git`, `crate::fs`, `crate::github`, `EventBus`; `composition::build_router(state)` is the router entry.

### Task 4: Web layers
Files: create `web/src/domain/index.ts`, `web/src/application/index.ts`, `web/src/infrastructure/index.ts`, `web/src/ui/index.ts`.
- [ ] Barrels classify existing `core/` as infrastructure, `modules|app|components` as ui; domain re-exports wire types + pure rules.

### Task 5: Conformance + docs + verification
Files: create `tests/architecture.rs`, `web/src/architecture.test.ts`, `docs/architecture.md`.
- [ ] Run `cargo test` and `pnpm --dir web test` + `vue-tsc` build check.
