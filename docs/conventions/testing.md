<!-- repo-conventions v2 -->
# Testing

- Where tests live: Rust unit tests inline in the module (`#[cfg(test)]`); Rust integration tests in `tests/`; web tests as `*.test.ts` next to the source file in `web/src/`; Playwright e2e in `e2e/`.
- Frameworks: `cargo test` (unit and integration), vitest (web), Playwright (e2e, owned by the repo owner).
- Which level a change needs:

  | Change | Tests |
  |---|---|
  | Domain rule or use-case (Rust) | Unit test in the module |
  | Route, wire type or error envelope | Integration test in `tests/` |
  | Web store, use-case or component | vitest `*.test.ts` next to the file |
  | Layer boundaries | `tests/architecture.rs` / `web/src/architecture.test.ts` |
  | A user flow across daemon and UI | Playwright in `e2e/` |

- Behaviour-preserving by default: routes, wire types, and the `{error:{code,message}}` envelope are contracts — integration tests in `tests/` assert them unmodified.
- Bug fixes start with a failing test that reproduces the bug.
- Tests assert behaviour, not implementation: they would fail if the code were wrong.
- Don't: edit the contract tests in `tests/` to fit a refactor (change the code; see [tests/AGENTS.md](../../tests/AGENTS.md)), or weaken an e2e assertion to make a run green (see [e2e/AGENTS.md](../../e2e/AGENTS.md)).
