---
name: porting-rust-module-to-go
description: Use when porting an orso daemon module from Rust (src/<module>) to the Go daemon in wails/, or continuing a partial port listed in a wails/<module>/PORT.md.
---

# Porting a Rust module to Go

## Overview
Same HTTP contract, same behavior, proven by the module's own Rust tests ported to Go. A port that passes its ported tests is done for what it covers. Everything else is listed in PORT.md, never silently dropped.

## Layout (wails/ Go module)
| Rust | Go |
|---|---|
| `src/error.rs`, `src/git.rs`, project registry | `wails/platform` (`Error`, `Reply`, `Run`/`Git`, `Lock`, `Checkpoint*`, `Projects`) |
| `src/<module>/` | `wails/<module>/` (one package) |
| `tests/<module>/*.rs` + `#[cfg(test)]` | `wails/<module>/*_test.go` |
| `src/application/ports.rs` seams | small interfaces declared in the consuming package |
| route wiring in `src/http/mod.rs` | `func Register(mux *http.ServeMux, ...)` in the package |

Read `wails/changes` and `wails/design` first: they are the reference ports.

## Steps
1. Read `src/<module>/AGENTS.md`, its source, and its tests. List every route and public function in `wails/<module>/PORT.md` with a status column (ported / not yet / blocked on X).
2. Port in the order the web app calls things (`web/src/modules/<module>/`, `web/src/core/api.ts`).
3. For each piece: port its Rust tests, then the code, then `go vet ./<module> && go test -count=1 ./<module>`.
4. Another module you need (settings, github, chat…): declare the narrowest Go interface you need in your package and use a fake in tests. Never import a package someone else is writing.
5. Update PORT.md. Unported parts get a `shortcut: <limit>, <when to upgrade>` comment where the gap is.

## Go traps that broke earlier ports
- **Map order:** Go maps reorder keys. JSON/YAML whose key order is user-visible needs `yaml.Node` or `json.Decoder` tokens (see `design.tokensJSON`).
- **Errors:** return `error`, build them with `platform.BadReq/Conflict/…` so status, `code`, `reason`, `details` match the Rust envelope. Check them with `errors.As(err, &*platform.Error)`.
- **Required JSON fields:** serde rejects missing fields; decode into pointer fields and reject nil.
- **Percent-encoded path params** (`content%2Fx`): Go 1.22 `{name}` wildcards match escaped segments and `PathValue` unescapes; keep that.
- **Generic `must(t, f())` does not compile** with a multi-value call; make `must(v, err)` panic.
- **Test caching:** `go test` reuses results when the compiled package is unchanged; use `-count=1`.
- **Never point a mutating test or default at a real checkout.** Tests use `t.TempDir()` git repos.
- **`go:embed` can't reach outside `wails/`** (RustEmbed of `templates/`, `web/dist`): take an `fs.FS` from the caller.
- **`encoding/json` matches field names case-insensitively** where serde is exact; note it in PORT.md if a test depends on it.
- **ServeMux redirects dot segments** (`/api/x/..`) with 3xx where axum answers 404; assert "nothing happened", not the status.

## Boundaries (parallel ports share one tree)
- Write only inside `wails/<module>/`. Do not edit `wails/platform`, `wails/main.go`, `wails/daemon.go`, `go.mod`/`go.sum` or another package; list what you would need there in PORT.md under "Needs from platform".
- Standard library plus existing deps (`gopkg.in/yaml.v3`, `golang.org/x/net`) only. A new dependency goes in PORT.md, not `go get`.
- Do not edit `src/`, `web/`, or anything outside `wails/<module>/`. Never commit.

## Done means
`go vet` and `go test -count=1 ./<module>` pass, PORT.md is current, and the report lists: routes ported, Rust tests ported vs total, what is left and why.
