<!-- repo-conventions v2 -->
# Code review

What every review of this repo checks, before the PR (`review-loop`) and on it (the code review agent).

## Lenses

One reviewer per lens. Correctness and Tests are in every repo; the rest are this repo's own.

- Correctness: logic, edge cases, error paths; the acceptance criteria are met.
- Tests: they assert real behaviour and would fail if the code were wrong.
- Clean architecture layers: dependencies point inward only (Go: `platform <- modules <- composers`, wiring only in `wails/server/` and `wails/cmd/orso/`; web: `domain -> application -> {infrastructure, interfaces}`, wiring only in `web/src/main.ts`); see [docs/conventions/architecture.md](docs/conventions/architecture.md).
- Contracts: routes, wire types and the `{error:{code,message}}` envelope stay unchanged unless the PR says why; see [docs/conventions/testing.md](docs/conventions/testing.md).
- Verification: the PR ran `just test-affected` (not necessarily the full suite); see [docs/conventions/verification.md](docs/conventions/verification.md).
- CI test selection: a new dependency that isn't an import (a test reading a file outside its module, a new event subscriber, a new Platform package in `wails/`, a new web test config file) is registered in `.github/scripts/ci-select.mjs`, so `just test-affected` still runs the tests it can break; see [docs/conventions/testing.md](docs/conventions/testing.md#which-tests-are-picked).
- Agent sandbox and security: token auth, the Host allowlist and the agent `git` allowlist still hold; see [SECURITY.md](SECURITY.md).

## Fresh eyes

The agent that wrote a spec, plan or PR reviews it last, not first. Review a slice's tests against the spec without reading the code, with a read-only reviewer that sees only the artifact, never the author's reasoning. A finding is never resolved by weakening a test. Its findings and their resolutions go in the PR's Review section.

## Ignore

- Build output and generated lockfiles: `web/dist`, `target/`, lockfiles.
- Crowdin-written translations (`site/src/i18n/messages/zh.json`, `ms.json`, and `site/src/content/<collection>/zh|ms/`).
- Generated Orso integration sources in `site/integrations/orso/`.

## Escalate to a human

The agent never approves these; it hands them to a person.

- `wails/platform/auth.go` (token auth and Host-header allowlist).
- `wails/gitshim/` (the agent `git` allowlist).
- `.github/workflows/**` (CI, release and deploy).
- Changes to the route contract tests (`wails/server/routes_test.go` and the tests listed under [Route contracts](docs/conventions/testing.md#route-contracts)).

## Limits

- At most 5 review rounds.
- Critical and important findings block the PR; nits don't.
