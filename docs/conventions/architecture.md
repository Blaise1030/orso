<!-- repo-conventions v2 -->
# Architecture

Where new code goes and what may depend on what. The full picture, with layer tables for `src/` and `web/src/`, is in [docs/architecture.md](../architecture.md).

- Layers: `domain -> application (ports/use-cases) -> {infrastructure adapters, interfaces}`; wiring only in `src/composition.rs` (Rust) / `web/src/main.ts` (web). See [architecture](../architecture.md). Run `cargo test --test architecture` and `pnpm -C web test src/architecture.test.ts` after structural changes.
- Dependencies: domain has no I/O; application imports no infrastructure or interfaces. Both architecture tests above enforce this, in `src/` and `web/src/`.
- New code: imports the layer paths, not the legacy re-export shims (`orso::error`, `orso::http`, `orso::git`, ...). UI code reaches the daemon only through `@/infrastructure`, never raw `fetch`.
- Shared code: the Astro integration in `packages/astro/`, the starter in `templates/astro-starter/`.
- Skills: none own placement in this repo. Read the nearest `AGENTS.md` before editing a directory.
- Update [docs/architecture.md](../architecture.md) when layers or ports change.
